package core

// El motor de TallyBridge: lo que en la 1.5 era bridge.js sin la ventana. Las funciones públicas son las
// rutas de la API local de la 1.5 (/api/connect, /api/disconnect, /api/mapping, /api/probe,
// /api/discover, /api/ifb/*, /api/status) y los eventos son los mismos que mandaba por SSE (status,
// scenes, log, tally). La app de Mac (Swift) y la de Windows lo usan por la interfaz en C (capi/).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Engine struct {
	mu      sync.Mutex
	path    string
	version string
	cfg     Config
	mapping map[string]int
	history map[string][]string

	connID     uint64 // conexión vigente; los Sink de otras conexiones no tienen efecto
	drv        Driver
	connected  bool
	connecting bool
	errMsg     *string
	obsVersion *string
	device     string
	scenes     []Scene
	pgmScene   string
	pvwScene   string
	pgmScenes  []string
	pvwScenes  []string

	// Lo último que este puente encendió en TallyComm (_onAir). Para apagarlo todo en un solo clear
	// al desconectar, al perder la switcher o al salir.
	onAirPgm, onAirPvw         []int
	lastMultiPgm, lastMultiPvw *string

	manualDisconnect bool
	reconnectTimer   *time.Timer
	// retrying: la switcher se perdió y el motor reintenta solo (Nuevo en la 2.0: la ventana lo usa
	// para seguir mostrando la operación con la franja de «se cortó», en vez de volver a configurar).
	retrying     bool
	probing      bool
	discovering  bool
	shuttingDown bool
	closed       bool

	tq          *tallyQueue
	uncertain   map[dest]map[int]bool
	resyncTimer *time.Timer
	resyncDelay time.Duration

	ev     *eventQueue
	httpc  *http.Client
	cancel context.CancelFunc

	// Para las pruebas: cuánto espera PROBAR las respuestas (900 ms en la 1.5) y la primera espera
	// antes de reconectar (4 s en la 1.5).
	probeWait     time.Duration
	reconnectBase time.Duration
}

// New abre el motor con el archivo de configuración de la 1.5 (path vacío = ConfigPath()).
// version es la de la app (se muestra en la ventana).
func New(path, version string) *Engine {
	if path == "" {
		path = ConfigPath()
	}
	e := &Engine{path: path, version: version, tq: newTallyQueue(), ev: newEventQueue(),
		httpc: &http.Client{}, probeWait: 900 * time.Millisecond, reconnectBase: 4 * time.Second}
	s, err := loadSaved(path)
	e.cfg, e.mapping, e.history = s.Config, s.Mapping, s.History
	delete(e.mapping, "") // por si acaso
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	go e.runTally(ctx)
	if err != nil {
		e.log("No se pudo cargar la configuración: "+err.Error(), "warn", "logConfigLoadFail", map[string]any{"err": err.Error()})
	}
	// Como la 1.5: no conecta sola al abrir. La ventana ofrece la sesión anterior con un clic.
	if e.cfg.Switcher != "" && strings.TrimSpace(e.cfg.TallyRoom) != "" {
		e.log("Sesión anterior disponible: "+e.cfg.Switcher, "info", "logPrevSession", map[string]any{"name": e.cfg.Switcher})
	}
	return e
}

// ── Eventos ─────────────────────────────────────────────────────

type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// eventQueue: los eventos esperan hasta que la app los lea. Si la app no lee (ventana cerrada mucho
// tiempo), se tiran los más viejos: el estado siempre se puede volver a pedir con Status.
type eventQueue struct {
	mu    sync.Mutex
	items [][]byte
	wake  chan struct{}
}

const eventMax = 2000

func newEventQueue() *eventQueue { return &eventQueue{wake: make(chan struct{}, 1)} }

func (q *eventQueue) push(b []byte) {
	q.mu.Lock()
	if len(q.items) >= eventMax {
		q.items = q.items[len(q.items)-eventMax+1:]
	}
	q.items = append(q.items, b)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// NextEvent devuelve el próximo evento en JSON, o nil si no llegó ninguno en timeout.
func (e *Engine) NextEvent(timeout time.Duration) []byte {
	deadline := time.Now().Add(timeout)
	for {
		e.ev.mu.Lock()
		if len(e.ev.items) > 0 {
			b := e.ev.items[0]
			e.ev.items = e.ev.items[1:]
			e.ev.mu.Unlock()
			return b
		}
		e.ev.mu.Unlock()
		left := time.Until(deadline)
		if left <= 0 {
			return nil
		}
		select {
		case <-e.ev.wake:
		case <-time.After(left):
		}
	}
}

func (e *Engine) emit(typ string, data any) {
	b, err := json.Marshal(Event{Type: typ, Data: data})
	if err == nil {
		e.ev.push(b)
	}
}

// LogEntry: una línea del registro. Key y Params para mostrarla en el idioma elegido.
type LogEntry struct {
	Msg    string         `json:"msg"`
	Type   string         `json:"type"`
	Ts     int64          `json:"ts"`
	Key    string         `json:"key,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

func (e *Engine) log(msg, typ, key string, params map[string]any) {
	if typ == "" {
		typ = "info"
	}
	entry := LogEntry{Msg: msg, Type: typ, Ts: time.Now().UnixMilli(), Key: key}
	if key != "" && params != nil {
		entry.Params = params
	}
	if os.Getenv("TALLYBRIDGE_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "[%s] %s\n", strings.ToUpper(typ), msg)
	}
	e.emit("log", entry)
}

// ── Estado ──────────────────────────────────────────────────────

func (e *Engine) isCurrent(id uint64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return id != 0 && id == e.connID && !e.closed
}

func (e *Engine) isProbing() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.probing
}

func (e *Engine) mappingCopy() map[string]int {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := make(map[string]int, len(e.mapping))
	for k, v := range e.mapping {
		m[k] = v
	}
	return m
}

func (e *Engine) currentScenes() (string, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pgmScene, e.pvwScene
}

// camOf: la cámara de una escena, solo si TallyComm la acepta (1 a 8).
func (e *Engine) camOfLocked(key string) int {
	if key == "" {
		return 0
	}
	c := e.mapping[key]
	if c >= 1 && c <= MaxCam {
		return c
	}
	return 0
}

func (e *Engine) camsOfLocked(keys []string) []int {
	out := []int{}
	seen := map[int]bool{}
	for _, k := range keys {
		if c := e.camOfLocked(k); c != 0 && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Ints(out)
	return out
}

func busScenes(plural []string, single string) []string {
	if plural != nil {
		return plural
	}
	if single != "" {
		return []string{single}
	}
	return []string{}
}

func strPtrOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// statusLocked: lo que la 1.5 mandaba en el evento status.
func (e *Engine) statusLocked() map[string]any {
	pgmScenes := busScenes(e.pgmScenes, e.pgmScene)
	pvwScenes := busScenes(e.pvwScenes, e.pvwScene)
	var errv any
	if e.errMsg != nil && !e.probing {
		errv = *e.errMsg
	}
	var obsv any
	if e.obsVersion != nil {
		obsv = *e.obsVersion
	}
	cfg := e.cfg
	cfg.ObsPassword = "" // no hace falta en la ventana
	return map[string]any{
		// Una PRUEBA abre una conexión real por un segundo y no es una conexión: mostrarla como
		// conectada hacía parpadear la pantalla de conectado.
		"connected":    e.connected && !e.probing,
		"connecting":   e.connecting && !e.probing,
		"reconnecting": e.retrying && !e.connected,
		// Nuevo en la 2.0: la desconectó el operador (la ventana no muestra «se cortó»).
		"manual":     e.manualDisconnect && !e.probing,
		"error":      errv,
		"obsVersion": obsv,
		"pgmScene":   strPtrOrNil(e.pgmScene),
		"pvwScene":   strPtrOrNil(e.pvwScene),
		"pgmCam":     e.camOfLocked(e.pgmScene),
		"pvwCam":     e.camOfLocked(e.pvwScene),
		"pgmScenes":  pgmScenes,
		"pvwScenes":  pvwScenes,
		"pgmCams":    e.camsOfLocked(pgmScenes),
		"pvwCams":    e.camsOfLocked(pvwScenes),
		"version":    e.version,
		"config":     cfg,
		"history":    e.history,
		"device":     strPtrOrNil(e.device),
	}
}

func (e *Engine) emitStatusLocked() { e.emit("status", e.statusLocked()) }

func (e *Engine) emitScenesLocked() {
	scenes := e.scenes
	if scenes == nil {
		scenes = []Scene{}
	}
	e.emit("scenes", map[string]any{"scenes": scenes, "mapping": e.mapping})
}

// Status: /api/status (estado + la configuración guardada).
func (e *Engine) Status() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.statusLocked()
	c := e.cfg
	st["savedConfig"] = map[string]any{
		"obsHost": c.ObsHost, "obsPort": c.ObsPort, "rgblinkHost": c.RgblinkHost, "rgblinkPort": c.RgblinkPort,
		"atemHost": c.AtemHost, "vmixHost": c.VmixHost, "vmixPort": c.VmixPort, "oseeHost": c.OseeHost,
		"rolandHost": c.RolandHost, "rolandPort": c.RolandPort, "rolandInputs": c.RolandInputs,
		"tricasterHost": c.TricasterHost, "tricasterPort": c.TricasterPort, "tricasterInputs": c.TricasterInputs,
		"avmatrixHost": c.AvmatrixHost, "avmatrixInputs": c.AvmatrixInputs,
		"tallyUrl": c.TallyURL, "tallyRoom": c.TallyRoom, "tallyApiKey": c.TallyAPIKey, "switcher": c.Switcher,
	}
	scenes := e.scenes
	if scenes == nil {
		scenes = []Scene{}
	}
	st["scenes"] = scenes
	st["mapping"] = e.mapping
	return st
}

// ── Lo que avisan los drivers ───────────────────────────────────

func (e *Engine) setScenes(id uint64, list []Scene, autoMap []string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id != e.connID {
		return 0
	}
	e.scenes = append([]Scene(nil), list...)
	n := 0
	// El auto-mapeo no pisa lo que puso el operador. Nuevo en la 2.0: tampoco un «sin cámara» (0)
	// elegido a mano; en la 1.5 desmapear borraba la clave y la próxima conexión la volvía a mapear.
	for i, k := range autoMap {
		if i >= MaxCam {
			break
		}
		if k == "" {
			continue
		}
		if _, ok := e.mapping[k]; !ok {
			e.mapping[k] = i + 1
			n++
		}
	}
	e.emitScenesLocked()
	return n
}

func (e *Engine) setDevice(id uint64, label string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id == e.connID {
		e.device = label
	}
}

func (e *Engine) setObsVersion(id uint64, v string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id == e.connID {
		e.obsVersion = &v
		e.emitStatusLocked()
	}
}

func (e *Engine) markConnected(id uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id == e.connID && !e.connected {
		e.connected, e.connecting, e.retrying = true, false, false
		e.emitStatusLocked()
	}
}

// lost: la switcher se perdió. El driver ya escribió su línea en el registro.
func (e *Engine) lost(id uint64) {
	e.mu.Lock()
	if id != e.connID {
		e.mu.Unlock()
		return
	}
	drv := e.drv
	e.drv = nil
	e.connID++ // lo que llegue tarde de esta conexión ya no cuenta
	was := e.connected
	e.connected, e.connecting = false, false
	e.scenesResetLocked(false)
	if was {
		e.emitStatusLocked()
	}
	if !e.manualDisconnect {
		e.scheduleReconnectLocked(e.reconnectBase)
	} else {
		e.clearAllLocked()
	}
	e.mu.Unlock()
	if drv != nil {
		drv.Close()
	}
}

// scenesResetLocked borra lo que se sabía de los buses (sin enviar nada).
func (e *Engine) scenesResetLocked(alsoList bool) {
	if alsoList {
		e.scenes = nil
	}
	e.pgmScene, e.pvwScene = "", ""
	e.pgmScenes, e.pvwScenes = nil, nil
}

// ── Lógica del tally (updateTallyState / updateTallyStateMulti) ──

// updateSingle: una escena por bus. Apaga la cámara que salió (si no sigue en el otro bus) y enciende
// las nuevas, de a una.
func (e *Engine) updateSingle(id uint64, newPgm, newPvw string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id != e.connID {
		return
	}
	if newPgm == e.pgmScene && newPvw == e.pvwScene {
		return // sin cambios
	}
	nextPgmCam, nextPvwCam := e.camOfLocked(newPgm), e.camOfLocked(newPvw)
	// Se apaga lo que salió. Dos escenas pueden ser la misma cámara: entonces sigue encendida.
	// Nuevo en la 2.0: lo que salió se toma de lo que se envió (onAir), no del mapeo de ahora; en la 1.5,
	// si el operador cambiaba el mapeo de la escena al aire, el corte siguiente apagaba la cámara nueva
	// y la vieja quedaba en rojo.
	for _, c := range append(append([]int{}, e.onAirPgm...), e.onAirPvw...) {
		if c != nextPgmCam && c != nextPvwCam {
			e.sendDirectLocked(c, "clear")
		}
	}
	e.pgmScene, e.pvwScene = newPgm, newPvw
	e.pgmScenes, e.pvwScenes = []string{}, []string{}
	if newPgm != "" {
		e.pgmScenes = []string{newPgm}
	}
	if newPvw != "" {
		e.pvwScenes = []string{newPvw}
	}
	if nextPgmCam != 0 {
		e.sendDirectLocked(nextPgmCam, "program")
	}
	if nextPvwCam != 0 && nextPvwCam != nextPgmCam {
		e.sendDirectLocked(nextPvwCam, "preview")
	}
	e.onAirPgm, e.onAirPvw = []int{}, []int{}
	if nextPgmCam != 0 {
		e.onAirPgm = []int{nextPgmCam}
	}
	if nextPvwCam != 0 && nextPvwCam != nextPgmCam {
		e.onAirPvw = []int{nextPvwCam}
	}
	e.emitStatusLocked()
}

// updateMulti: los buses enteros. TallyComm reemplaza el bus, así que no hay que apagar de a una.
func (e *Engine) updateMulti(id uint64, pgmKeys, pvwKeys []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id != e.connID {
		return
	}
	pgm := e.camsOfLocked(pgmKeys)
	// Una cámara en PGM nunca se muestra también en PVW (lo mismo que impone el servidor).
	inPgm := map[int]bool{}
	for _, c := range pgm {
		inPgm[c] = true
	}
	pvw := []int{}
	for _, c := range e.camsOfLocked(pvwKeys) {
		if !inPgm[c] {
			pvw = append(pvw, c)
		}
	}
	pgmKey, pvwKey := joinInts(pgm), joinInts(pvw)
	if e.lastMultiPgm != nil && e.lastMultiPvw != nil && *e.lastMultiPgm == pgmKey && *e.lastMultiPvw == pvwKey {
		return
	}
	e.lastMultiPgm, e.lastMultiPvw = &pgmKey, &pvwKey

	e.pgmScenes = append([]string{}, pgmKeys...)
	e.pvwScenes = append([]string{}, pvwKeys...)
	e.pgmScene, e.pvwScene = "", ""
	if len(e.pgmScenes) > 0 {
		e.pgmScene = e.pgmScenes[0]
	}
	if len(e.pvwScenes) > 0 {
		e.pvwScene = e.pvwScenes[0]
	}
	e.sendCamerasLocked(pgm, "program")
	// TallyComm ignora un PREVIEW vacío (solo pone ese bus), así que un PVW en negro, barras o un
	// reproductor dejaba la última cámara en verde. Se apagan las que salieron.
	if len(pvw) > 0 {
		e.sendCamerasLocked(pvw, "preview")
	} else {
		var gone []int
		for _, c := range e.onAirPvw {
			if !inPgm[c] {
				gone = append(gone, c)
			}
		}
		if len(gone) > 0 {
			e.sendCamerasLocked(gone, "clear")
		}
	}
	e.onAirPgm, e.onAirPvw = pgm, pvw
	e.emitStatusLocked()
}

func joinInts(a []int) string {
	s := make([]string, len(a))
	for i, v := range a {
		s[i] = fmt.Sprint(v)
	}
	return strings.Join(s, ",")
}

// clearAllLocked: falla a oscuras. Todo lo que este puente encendió se apaga en un solo pedido.
// Se usa al desconectar, al perder la switcher y al salir.
func (e *Engine) clearAllLocked() <-chan struct{} {
	seen := map[int]bool{}
	var cams []int
	for _, c := range append(append([]int{}, e.onAirPgm...), e.onAirPvw...) {
		if !seen[c] {
			seen[c] = true
			cams = append(cams, c)
		}
	}
	sort.Ints(cams)
	e.onAirPgm, e.onAirPvw = []int{}, []int{}
	e.lastMultiPgm, e.lastMultiPvw = nil, nil
	changed := e.pgmScene != "" || e.pvwScene != "" || len(e.pgmScenes) > 0 || len(e.pvwScenes) > 0
	e.pgmScene, e.pvwScene = "", ""
	e.pgmScenes, e.pvwScenes = []string{}, []string{}
	if changed {
		e.emitStatusLocked()
	}
	return e.sendCamerasLocked(cams, "clear")
}

// ── Conectar y desconectar ──────────────────────────────────────

// newConnLocked cierra la conexión anterior (devuelve su driver para cerrarlo fuera del lock) y abre
// una nueva con su número.
func (e *Engine) newConnLocked(sw string) (Driver, uint64, Driver) {
	old := e.drv
	e.connID++
	d := newDriver(sw)
	e.drv = d
	return d, e.connID, old
}

func (e *Engine) stopReconnectLocked() {
	if e.reconnectTimer != nil {
		e.reconnectTimer.Stop()
		e.reconnectTimer = nil
	}
}

// closeAllLocked: corta la conexión que haya (disconnectAll de la 1.5). Devuelve el driver a cerrar.
func (e *Engine) closeAllLocked() Driver {
	e.stopReconnectLocked()
	e.retrying = false
	d := e.drv
	e.drv = nil
	e.connID++
	return d
}

func closeDriver(d Driver) {
	if d != nil {
		d.Close()
	}
}

// Connect: /api/connect. Bloquea hasta conectar o fallar (llamar fuera del hilo principal).
func (e *Engine) Connect(c Config) error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errors.New("TallyBridge se está cerrando")
	}
	if e.probing {
		e.mu.Unlock()
		return errors.New("Prueba en curso")
	}
	// Lo que encendió la conexión anterior se apaga primero, en SU sala: la configuración nueva puede
	// apuntar a otro evento.
	e.clearAllLocked()
	// El IFB tiene sus propias credenciales: reemplazar la configuración entera las borraba.
	c.IfbRoom, c.IfbAPIKey = e.cfg.IfbRoom, e.cfg.IfbAPIKey
	if c.Switcher == "" {
		c.Switcher = "obs"
	}
	if !validSwitcher(c.Switcher) { // la 1.5 conectaba a OBS y lo guardaba
		e.mu.Unlock()
		return errors.New("Switcher inválido")
	}
	e.cfg = c.withDefaults()
	e.manualDisconnect = false
	old := e.closeAllLocked()
	e.connected, e.connecting, e.errMsg = false, false, nil
	e.device, e.obsVersion = "", nil
	e.scenesResetLocked(true)
	drv, id, _ := e.newConnLocked(e.cfg.Switcher)
	cfg := e.cfg
	e.connecting = true
	e.emitStatusLocked()
	e.mu.Unlock()
	closeDriver(old)

	err := drv.Connect(context.Background(), cfg, &Sink{e: e, id: id})

	e.mu.Lock()
	defer e.mu.Unlock()
	if id != e.connID {
		go drv.Close()
		if err == nil {
			err = errors.New("Conexión reemplazada")
		}
		return err
	}
	if err != nil {
		e.drv = nil
		e.connID++
		e.connected, e.connecting = false, false
		msg := err.Error()
		e.errMsg = &msg
		e.emitStatusLocked()
		go drv.Close()
		return err
	}
	e.connected, e.connecting = true, false
	e.emitStatusLocked()
	e.rememberHostLocked(cfg.Switcher) // solo cuando conectó de verdad
	e.saveLocked()
	return nil
}

// Disconnect: /api/disconnect. Apaga las cámaras ANTES de cortar.
func (e *Engine) Disconnect() {
	e.mu.Lock()
	e.manualDisconnect = true
	e.clearAllLocked()
	old := e.closeAllLocked()
	e.connected, e.connecting = false, false
	e.scenesResetLocked(true)
	e.emitStatusLocked()
	e.log("Desconectado manualmente", "warn", "logManualDisconnect", nil)
	e.mu.Unlock()
	closeDriver(old)
}

func (e *Engine) rememberHostLocked(sw string) {
	f := e.cfg.hostField(sw)
	if f == nil {
		return
	}
	host := strings.TrimSpace(*f)
	if host == "" {
		return
	}
	next := []string{host}
	for _, h := range e.history[sw] {
		if h != host && len(next) < historyMax {
			next = append(next, h)
		}
	}
	e.history[sw] = next
}

func (e *Engine) saveLocked() {
	s := saved{Config: e.cfg, Mapping: e.mapping, History: e.history}
	if err := s.save(e.path); err != nil {
		e.log("No se pudo guardar la configuración: "+err.Error(), "warn", "logConfigSaveFail", map[string]any{"err": err.Error()})
	}
}

// scheduleReconnectLocked: la switcher se perdió. Primero se apaga el tally: sin la switcher no se
// sabe qué está al aire, y un sistema de tally tiene que fallar a oscuras. Después reintenta con
// esperas que se duplican hasta 30 s.
func (e *Engine) scheduleReconnectLocked(delay time.Duration) {
	e.clearAllLocked()
	if e.reconnectTimer != nil {
		return
	}
	// Nuevo en la 2.0: reintenta aunque falte la sala del evento (la 1.5 no reconectaba y no lo decía).
	// La ventana muestra el tally igual, y la sala se puede poner después sin tocar la switcher.
	e.retrying = true
	sw := e.cfg.Switcher
	if sw == "" {
		sw = "obs"
	}
	e.log(fmt.Sprintf("Reconectando a %s en %gs…", sw, delay.Seconds()), "warn", "logReconnecting",
		map[string]any{"name": sw, "s": delay.Seconds()})
	e.reconnectTimer = time.AfterFunc(delay, func() { e.reconnect(delay) })
}

func (e *Engine) reconnect(delay time.Duration) {
	e.mu.Lock()
	e.reconnectTimer = nil
	if e.connected || e.manualDisconnect || e.closed || e.probing {
		e.mu.Unlock()
		return
	}
	drv, id, old := e.newConnLocked(e.cfg.Switcher)
	cfg := e.cfg
	e.connecting, e.errMsg = true, nil
	e.emitStatusLocked()
	e.mu.Unlock()
	closeDriver(old)

	err := drv.Connect(context.Background(), cfg, &Sink{e: e, id: id})

	e.mu.Lock()
	defer e.mu.Unlock()
	if id != e.connID {
		go drv.Close()
		return
	}
	if err != nil {
		e.drv = nil
		e.connID++
		e.connected, e.connecting = false, false
		msg := err.Error()
		e.errMsg = &msg
		e.emitStatusLocked()
		go drv.Close()
		e.log("Reconexión fallida: "+msg, "warn", "logReconnectFail", map[string]any{"error": msg})
		next := delay * 2
		if next > 30*time.Second {
			next = 30 * time.Second
		}
		e.scheduleReconnectLocked(next)
		return
	}
	e.connected, e.connecting, e.retrying = true, false, false
	e.emitStatusLocked()
}

// SetEvent guarda el evento de TallyComm (servidor, sala y clave) sin tocar la switcher. Nuevo en la
// 2.0: en la 1.5 iban solo con CONECTAR. Si hay cámaras encendidas, se apagan en la sala vieja y se
// encienden en la nueva.
func (e *Engine) SetEvent(url, room, key string) error {
	url, room, key = strings.TrimSpace(url), strings.TrimSpace(room), strings.TrimSpace(key)
	if url == "" {
		url = DefaultConfig().TallyURL
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return errors.New("URL del servidor inválida")
	}
	if !isByteStringSafe(key) {
		return errors.New("API Key inválida")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if url == e.cfg.TallyURL && room == e.cfg.TallyRoom && key == e.cfg.TallyAPIKey {
		return nil
	}
	// clearAll también olvida qué está al aire: se guarda para volver a encenderlo en la sala nueva.
	pgmS, pvwS, pgm1, pvw1 := e.pgmScenes, e.pvwScenes, e.pgmScene, e.pvwScene
	e.clearAllLocked() // la cola toma la sala al encolar: esto va a la vieja
	e.cfg.TallyURL, e.cfg.TallyRoom, e.cfg.TallyAPIKey = url, room, key
	// El mismo evento para el IFB: si alguien vuelve a abrir la 1.5, usa esta sala y no una vieja.
	e.cfg.IfbRoom, e.cfg.IfbAPIKey = room, key
	e.saveLocked()
	if e.connected && !e.probing {
		e.pgmScenes, e.pvwScenes, e.pgmScene, e.pvwScene = pgmS, pvwS, pgm1, pvw1
		e.retallyLocked()
	}
	e.emitStatusLocked()
	return nil
}

// SetMapping: /api/mapping. Cámara 0 = sin cámara.
// Nuevo en la 2.0: valida el pedido (la 1.5 aceptaba NaN, negativos o una escena vacía), recuerda el
// «sin cámara» y, si la escena está al aire, corrige el tally en el momento (en la 1.5 la cámara vieja
// quedaba en rojo hasta desconectar).
func (e *Engine) SetMapping(scene string, cam int) error {
	if scene == "" {
		return errors.New("Falta la escena")
	}
	if cam < 0 || cam > MaxCam {
		return fmt.Errorf("Cámara inválida: %d (de 1 a %d, o 0 para ninguna)", cam, MaxCam)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.mapping[scene] = cam
	e.saveLocked()
	e.emitScenesLocked()
	if e.connected && !e.probing {
		e.retallyLocked()
	}
	return nil
}

// retallyLocked vuelve a calcular las cámaras de lo que está al aire con el mapeo de ahora y manda
// solo la diferencia: apaga las que ya no corresponden y enciende las nuevas.
func (e *Engine) retallyLocked() {
	pgm := e.camsOfLocked(busScenes(e.pgmScenes, e.pgmScene))
	inPgm := map[int]bool{}
	for _, c := range pgm {
		inPgm[c] = true
	}
	pvw := []int{}
	for _, c := range e.camsOfLocked(busScenes(e.pvwScenes, e.pvwScene)) {
		if !inPgm[c] {
			pvw = append(pvw, c)
		}
	}
	if joinInts(pgm) == joinInts(e.onAirPgm) && joinInts(pvw) == joinInts(e.onAirPvw) {
		return
	}
	keep := map[int]bool{}
	for _, c := range append(append([]int{}, pgm...), pvw...) {
		keep[c] = true
	}
	var gone []int
	for _, c := range append(append([]int{}, e.onAirPgm...), e.onAirPvw...) {
		if !keep[c] {
			gone = append(gone, c)
			keep[c] = true // una sola vez
		}
	}
	sort.Ints(gone)
	if len(gone) > 0 {
		e.sendCamerasLocked(gone, "clear")
	}
	if len(pgm) > 0 {
		e.sendCamerasLocked(pgm, "program")
	}
	if len(pvw) > 0 {
		e.sendCamerasLocked(pvw, "preview")
	}
	e.onAirPgm, e.onAirPvw = pgm, pvw
	pk, vk := joinInts(pgm), joinInts(pvw)
	e.lastMultiPgm, e.lastMultiPvw = &pk, &vk
	e.emitStatusLocked()
}

// ── Probar ──────────────────────────────────────────────────────

type ProbeResult struct {
	OK           bool   `json:"ok"`
	Device       any    `json:"device,omitempty"`
	Sources      int    `json:"sources"`
	Error        string `json:"error,omitempty"`
	LocalNetwork bool   `json:"localNetwork,omitempty"`
}

// Probe: /api/probe. Prueba la dirección antes de salir al aire, sin quedarse conectado y sin mandar
// nada a TallyComm.
func (e *Engine) Probe(sw, host string, port int, password *string) ProbeResult {
	e.mu.Lock()
	if e.connected {
		e.mu.Unlock()
		return ProbeResult{Error: "Ya hay una conexión activa"}
	}
	if e.probing {
		e.mu.Unlock()
		return ProbeResult{Error: "Prueba en curso"}
	}
	if e.connecting || e.reconnectTimer != nil {
		e.mu.Unlock()
		return ProbeResult{Error: "Hay una conexión en curso"}
	}
	if e.discovering { // una prueba de AVMatrix choca con la búsqueda en el puerto 19522
		e.mu.Unlock()
		return ProbeResult{Error: "Búsqueda en curso"}
	}
	host = strings.TrimSpace(host)
	if !validSwitcher(sw) {
		e.mu.Unlock()
		return ProbeResult{Error: "Switcher inválido"}
	}
	if host == "" {
		e.mu.Unlock()
		return ProbeResult{Error: "Falta la dirección IP"}
	}
	saved := e.cfg
	cfg := e.cfg
	*cfg.hostField(sw) = host
	cfg.Switcher = sw
	// OBS 28+ viene con contraseña: sin la que se escribió, PROBAR siempre fallaba.
	if sw == "obs" && password != nil {
		cfg.ObsPassword = *password
	}
	if port != 0 {
		if pf := cfg.portField(sw); pf != nil {
			*pf = flexInt(port)
		}
	}
	e.probing = true
	e.manualDisconnect = true // que una prueba no programe reconexiones
	drv, id, old := e.newConnLocked(sw)
	e.log(fmt.Sprintf("Probando %s en %s…", sw, host), "info", "logProbing", map[string]any{"name": sw, "target": host})
	e.mu.Unlock()
	closeDriver(old)

	start := time.Now()
	err := drv.Connect(context.Background(), cfg, &Sink{e: e, id: id})
	var res ProbeResult
	if err == nil {
		// Un momento para que la switcher conteste lo que se le preguntó al conectar.
		time.Sleep(e.probeWait)
		e.mu.Lock()
		res = ProbeResult{OK: true, Device: strPtrOrNil(e.device), Sources: len(e.scenes)}
		e.mu.Unlock()
		e.log(fmt.Sprintf("Prueba OK: %s responde", sw), "success", "logProbeOk", map[string]any{"name": sw})
	} else {
		// Con el permiso de Red local de macOS denegado, toda conexión a la LAN falla en el acto con
		// EHOSTUNREACH; una switcher apagada no contesta, o da EHOSTDOWN.
		ln := runtime.GOOS == "darwin" && errors.Is(err, syscall.EHOSTUNREACH) && time.Since(start) < 500*time.Millisecond
		res = ProbeResult{Error: err.Error(), LocalNetwork: ln}
		e.log("Prueba fallida: "+err.Error(), "warn", "logProbeFail", map[string]any{"error": err.Error()})
	}
	drv.Close()

	e.mu.Lock()
	if e.connID == id {
		e.drv = nil
		e.connID++
	}
	e.connected, e.connecting, e.errMsg = false, false, nil
	e.device = ""
	e.scenesResetLocked(true)
	e.cfg.Switcher = saved.Switcher
	*e.cfg.hostField(sw) = *saved.hostField(sw)
	if pf := e.cfg.portField(sw); pf != nil {
		*pf = *saved.portField(sw)
	}
	e.cfg.ObsPassword = saved.ObsPassword
	// Nada llegó a TallyComm durante la prueba: olvidar lo que reportó, o un clear posterior apagaría
	// cámaras que este puente nunca encendió.
	e.onAirPgm, e.onAirPvw = []int{}, []int{}
	e.lastMultiPgm, e.lastMultiPvw = nil, nil
	e.probing = false
	e.manualDisconnect = false
	e.emitStatusLocked()
	e.mu.Unlock()
	return res
}

// ── IFB: credenciales y tokens ──────────────────────────────────
// El IFB usa siempre el servidor de TallyComm ya configurado: no hay un segundo destino elegido por el
// usuario adonde pueda salir la clave del evento.

// SetIFBConfig: /api/ifb/config.
func (e *Engine) SetIFBConfig(room, apiKey string) error {
	room = strings.TrimSpace(room)
	if len([]rune(room)) > 64 {
		room = string([]rune(room)[:64])
	}
	apiKey = strings.TrimSpace(apiKey)
	if !isByteStringSafe(apiKey) {
		return errors.New("API Key inválida")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cfg.IfbRoom, e.cfg.IfbAPIKey = room, apiKey
	e.saveLocked()
	e.emitStatusLocked()
	return nil
}

// HTTPResult: la respuesta de TallyComm tal cual (código y JSON), para que la app la interprete como
// lo hacía la ventana de la 1.5.
type HTTPResult struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

func errResult(status int, msg string) HTTPResult {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return HTTPResult{Status: status, Body: b}
}

// ifbCreds: la sala y la clave del pedido, o las del evento, o las que dejó la 1.5 solo para el IFB.
// Cambio en la 2.0 (D-11): un solo evento para el tally y el IFB. La 1.5 prefería lo guardado del IFB,
// que podía ser de otro evento.
func (e *Engine) ifbCreds(room, apiKey string) (string, string, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if strings.TrimSpace(room) == "" {
		room = e.cfg.TallyRoom
		if room == "" {
			room = e.cfg.IfbRoom
		}
	}
	if strings.TrimSpace(apiKey) == "" {
		apiKey = e.cfg.TallyAPIKey
		if apiKey == "" {
			apiKey = e.cfg.IfbAPIKey
		}
	}
	base := strings.TrimSpace(e.cfg.TallyURL)
	if base == "" {
		base = "https://tallycomm.com"
	}
	return strings.TrimSpace(room), strings.TrimSpace(apiKey), strings.TrimRight(base, "/")
}

func validBase(base string) bool {
	l := strings.ToLower(base)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// IFBToken: /api/ifb/token → TallyComm /api/ifb/bridge-token.
func (e *Engine) IFBToken(room, apiKey string) HTTPResult {
	room, apiKey, base := e.ifbCreds(room, apiKey)
	if room == "" {
		return errResult(400, "Configurá la sala antes de iniciar el retorno IFB")
	}
	if apiKey == "" {
		return errResult(400, "Configurá la API Key del evento antes de iniciar el retorno IFB")
	}
	if !validBase(base) {
		return errResult(400, "Configurá una URL válida de TallyComm antes de iniciar el retorno IFB")
	}
	if !isByteStringSafe(apiKey) {
		return errResult(400, "API Key inválida")
	}
	r, timeout, err := e.postJSON(base+"/api/ifb/bridge-token", apiKey, room, "Respuesta IFB inválida de TallyComm")
	if err != nil {
		msg := "No se pudo conectar al servicio IFB"
		key := "logIfbTokenNetworkFail"
		if timeout {
			msg = "Tiempo agotado al pedir el retorno IFB"
			key = "logIfbTokenTimeout" // Nuevo en la 2.0: clave propia, para traducirlo
		}
		e.log(msg, "warn", key, nil)
		return errResult(502, msg)
	}
	if r.Status < 200 || r.Status >= 300 {
		var data struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(r.Body, &data)
		detail := data.Error
		if detail == "" {
			detail = fmt.Sprint(r.Status)
		}
		e.log("IFB return no disponible: "+detail, "warn", "logIfbTokenFail", map[string]any{"detail": detail})
	}
	return r
}

// IFBCue: /api/ifb/cue-token (kind "token") y /api/ifb/cue-state (kind "state").
func (e *Engine) IFBCue(kind, room, apiKey string) HTTPResult {
	path := "/api/ifb/cue-bridge-token"
	if kind == "state" {
		path = "/api/ifb/cue-state"
	}
	room, apiKey, base := e.ifbCreds(room, apiKey)
	if room == "" {
		return errResult(400, "Configurá la sala antes de usar cue IFB")
	}
	if apiKey == "" || !isByteStringSafe(apiKey) {
		return errResult(400, "Configurá una API Key válida antes de usar cue IFB")
	}
	if !validBase(base) {
		return errResult(400, "Configurá una URL válida de TallyComm antes de usar cue IFB")
	}
	r, timeout, err := e.postJSON(base+path, apiKey, room, "Respuesta cue IFB inválida de TallyComm")
	if err != nil {
		if timeout {
			return errResult(502, "Tiempo agotado al consultar cue IFB")
		}
		return errResult(502, "No se pudo conectar al servicio cue IFB")
	}
	return r
}

// postJSON: POST {room} con la clave del evento, 8 s de límite. Si la respuesta no es JSON, devuelve
// {"error": badJSON} con el mismo código.
func (e *Engine) postJSON(u, apiKey, room, badJSON string) (HTTPResult, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	body := map[string]any{"room": room}
	// El sondeo del Cue solo corre con el retorno publicado (D-03): se lo dice al servidor, que concede el
	// Cue al Director solo mientras un Bridge lleva el IFB. La 1.5 no lo manda y el servidor mira LiveKit.
	if strings.HasSuffix(u, "/api/ifb/cue-state") {
		body["publishing"] = true
	}
	js, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(string(js)))
	if err != nil {
		return HTTPResult{}, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tallycomm-key", apiKey)
	res, err := e.httpc.Do(req)
	if err != nil {
		return HTTPResult{}, errors.Is(err, context.DeadlineExceeded) || isTimeout(err), err
	}
	defer res.Body.Close()
	var raw json.RawMessage
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&raw); err != nil {
		b, _ := json.Marshal(map[string]string{"error": badJSON})
		raw = b
	}
	return HTTPResult{Status: res.StatusCode, Body: raw}, false, nil
}

func isTimeout(err error) bool {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Timeout() {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// ── Búsqueda en la red ──────────────────────────────────────────

// Discover: /api/discover. Una búsqueda a la vez; tarda unos segundos.
func (e *Engine) Discover(brands []string) (DiscoverResult, error) {
	e.mu.Lock()
	if e.discovering || e.probing {
		e.mu.Unlock()
		return DiscoverResult{}, errors.New("busy")
	}
	e.discovering = true
	var list []string
	for _, b := range brands {
		if validSwitcher(b) {
			list = append(list, b)
		}
	}
	if len(list) == 0 {
		list = append([]string{}, Switchers...)
	}
	// Una conexión a una AVMatrix ocupa el puerto UDP 19522, donde llegan sus respuestas.
	if e.connected && e.cfg.Switcher == "avmatrix" {
		var f []string
		for _, b := range list {
			if b != "avmatrix" {
				f = append(f, b)
			}
		}
		list = f
	}
	e.log("Buscando switchers en la red…", "info", "logDiscovering", nil)
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.discovering = false
		e.mu.Unlock()
	}()
	r, err := discover(DiscoverOptions{Brands: list})
	if err != nil {
		return r, err
	}
	if r.Blocked {
		e.log("macOS no deja que TallyBridge use la red local", "error", "logLocalNetworkBlocked", nil)
	} else {
		nets := strings.Join(r.Networks, ", ")
		if nets == "" {
			nets = "—"
		}
		e.log(fmt.Sprintf("Búsqueda: %d en %s (%.1f s)", len(r.Found), nets, float64(r.Ms)/1000), "info",
			"logDiscovered", map[string]any{"n": len(r.Found), "nets": nets})
	}
	return r, nil
}

// ── Cierre ──────────────────────────────────────────────────────

// Shutdown: antes de salir, apaga lo que este puente encendió (como mucho espera 2 s) y corta todo.
func (e *Engine) Shutdown(reason string) {
	e.mu.Lock()
	if e.shuttingDown {
		e.mu.Unlock()
		return
	}
	e.shuttingDown = true
	var done <-chan struct{}
	if len(e.onAirPgm) > 0 || len(e.onAirPvw) > 0 {
		e.log(fmt.Sprintf("Apagando tally antes de salir (%s)", reason), "warn", "logShutdownClear", map[string]any{"reason": reason})
		done = e.clearAllLocked()
	}
	e.manualDisconnect = true
	old := e.closeAllLocked()
	if e.resyncTimer != nil {
		e.resyncTimer.Stop()
		e.resyncTimer = nil
	}
	e.mu.Unlock()
	closeDriver(old)
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	e.cancel()
}

// IsConnected: para no mostrar avisos (como el de actualización) en medio de un show.
func (e *Engine) IsConnected() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.connected
}
