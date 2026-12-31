package core

// OBS Studio por obs-websocket 5 (viene adentro de OBS desde la 28). Mensajes JSON por WebSocket:
//
//	op 0 Hello (OBS saluda)      op 1 Identify (contraseña y qué eventos se quieren)
//	op 2 Identified              op 5 Event
//	op 6 Request                 op 7 RequestResponse
//
// La lógica es la de la 1.5.15 (bridge.js: obsConnect, obsCall, handleEvent). La clave de cada escena
// en el mapeo es su nombre, igual que en la 1.5, así el mapeo guardado sigue valiendo. OBS usa la ruta
// de una escena por bus (TallySingle): no ve transiciones ni escenas anidadas.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

func init() { registerDriver("obs", func() Driver { return &obs{} }) }

// Variables y no constantes: las pruebas las cambian.
var (
	// Hasta el saludo de OBS (5 s en la 1.5). Nuevo en la 2.0: después corre otro igual hasta que OBS
	// confirma la identificación; en la 1.5 el límite se apagaba con el saludo y, si OBS nunca
	// confirmaba, la conexión quedaba colgada para siempre.
	obsHandshakeTimeout = newDur(5 * time.Second)
	obsCallTimeout      = newDur(5 * time.Second)        // cada pedido (5 s en la 1.5)
	obsPvwRecheck       = newDur(120 * time.Millisecond) // relectura del preview después de un corte
	// Nuevo en la 2.0: latido. OBS solo habla cuando algo cambia, así que el silencio no prueba nada;
	// un TCP medio abierto (cable cortado, Wi-Fi caído) dejaba «conectado» para siempre. Cada 5 s se
	// manda un ping de WebSocket (OBS contesta solo) y a los 15 s sin recibir nada se da por perdido.
	obsKeepalive = newDur(5 * time.Second)
	obsRxTimeout = newDur(15 * time.Second)
)

const (
	obsRPCVersion = 1
	// Categorías de eventos. La 1.5 pedía solo «escenas» (4). Nuevo en la 2.0: también «interfaz»
	// (1024), para enterarse cuando se apaga o se prende el modo estudio.
	obsEventsScenes = 1 << 2
	obsEventsUI     = 1 << 10
	// Código con que OBS cierra la conexión cuando la contraseña no sirve.
	obsCloseAuthFailed websocket.StatusCode = 4009
	obsReadLimit                            = 16 << 20
)

var errObsNotConnected = errors.New("No conectado a OBS")

// La conexión va directo a OBS, nunca por un proxy del sistema (la 1.5 tampoco usaba uno).
var obsHTTP = &http.Client{Transport: &http.Transport{
	Proxy:       nil,
	DialContext: (&net.Dialer{KeepAlive: 10 * time.Second}).DialContext,
}}

type obs struct {
	mu      sync.Mutex
	conn    *websocket.Conn
	s       *Sink
	stop    chan struct{}
	closed  bool
	seq     int
	pending map[string]chan obsReply
	rxAt    time.Time

	// Nuevo en la 2.0: los eventos que llegan antes de aplicar el estado inicial esperan acá y se
	// aplican después, en orden. En la 1.5 un corte que llegaba mientras se leía el estado inicial
	// podía quedar pisado por la lectura, que era más vieja.
	evMu    sync.Mutex
	events  []obsEvent
	evWake  chan struct{}
	evStart sync.Once

	// Leer la escena actual y aplicar el cambio sin que otro cambio se meta en el medio (en la 1.5
	// todo corría en un solo hilo).
	tallyMu sync.Mutex
	listMu  sync.Mutex // una relectura de la lista de escenas a la vez
}

type obsReply struct {
	data json.RawMessage
	err  error
}

type obsMsg struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

type obsEvent struct {
	EventType string          `json:"eventType"`
	EventData json.RawMessage `json:"eventData"`
}

// obsVmixErr: un error con el texto exacto de la 1.5 que conserva la causa (para errors.Is).
type obsVmixErr struct {
	msg string
	err error
}

func (e *obsVmixErr) Error() string { return e.msg }
func (e *obsVmixErr) Unwrap() error { return e.err }

// obsAuth: la respuesta al desafío de OBS. secret = base64(sha256(contraseña + salt)),
// auth = base64(sha256(secret + challenge)).
func obsAuth(password, salt, challenge string) string {
	s := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(s[:])
	a := sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(a[:])
}

// obsNetCause: de un error de la librería, el error de red de adentro (el mismo texto que dan las otras
// marcas, «dial tcp …: connection refused»). errors.Is sigue funcionando.
func obsNetCause(err error) error {
	var op *net.OpError
	if errors.As(err, &op) {
		return op
	}
	return err
}

func (o *obs) Connect(ctx context.Context, cfg Config, s *Sink) error {
	o.s = s
	o.stop = make(chan struct{})
	o.pending = map[string]chan obsReply{}
	o.evWake = make(chan struct{}, 1)

	// Vacíos solo si el archivo de configuración los trae así (CONECTAR ya pone los de fábrica).
	host := cfg.ObsHost
	if host == "" {
		host = "127.0.0.1"
	}
	port := int(cfg.ObsPort)
	if port == 0 {
		port = 4455
	}
	url := fmt.Sprintf("ws://%s:%d", host, port) // el texto de la 1.5
	s.Log(fmt.Sprintf("Conectando a OBS en %s…", url), "info", "logConnecting",
		map[string]any{"name": "OBS", "target": url})

	hctx, cancel := context.WithTimeout(ctx, obsHandshakeTimeout.get())
	defer cancel()
	conn, _, err := websocket.Dial(hctx, "ws://"+net.JoinHostPort(host, strconv.Itoa(port)), &websocket.DialOptions{
		HTTPClient:     obsHTTP,
		OnPongReceived: func(context.Context, []byte) { o.touch() },
	})
	if err != nil {
		if errors.Is(hctx.Err(), context.DeadlineExceeded) {
			return &obsVmixErr{"Timeout al conectar a OBS (5s)", err}
		}
		return obsNetCause(err)
	}
	conn.SetReadLimit(obsReadLimit)
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		conn.CloseNow()
		return errors.New("Conexión cerrada")
	}
	o.conn = conn
	o.rxAt = time.Now()
	o.mu.Unlock()

	// 1. El saludo.
	raw, err := o.handshake(hctx, conn, 0)
	if err != nil {
		return err
	}
	var hello struct {
		ObsWebSocketVersion string `json:"obsWebSocketVersion"`
		Authentication      *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	_ = json.Unmarshal(raw, &hello)
	ver := hello.ObsWebSocketVersion
	if ver == "" {
		ver = "?"
	}
	s.Log(fmt.Sprintf("OBS WebSocket v%s detectado", ver), "info", "logObsDetected", map[string]any{"version": ver})
	ident := map[string]any{"rpcVersion": obsRPCVersion, "eventSubscriptions": obsEventsScenes | obsEventsUI}
	if hello.Authentication != nil {
		if cfg.ObsPassword == "" {
			return errors.New("OBS requiere contraseña")
		}
		ident["authentication"] = obsAuth(cfg.ObsPassword, hello.Authentication.Salt, hello.Authentication.Challenge)
	}
	if err := o.write(map[string]any{"op": 1, "d": ident}); err != nil {
		return obsNetCause(err)
	}

	// 2. Identificado.
	ictx, cancel2 := context.WithTimeout(ctx, obsHandshakeTimeout.get())
	defer cancel2()
	raw, err = o.handshake(ictx, conn, 2)
	if err != nil {
		return err
	}
	var ided struct {
		Rpc any `json:"negotiatedRpcVersion"`
	}
	_ = json.Unmarshal(raw, &ided)
	rpc := jsString(ided.Rpc)
	s.Log("Conectado a OBS ✓", "success", "logConnected", map[string]any{"name": "OBS"})
	s.Connected() // como la 1.5: conectado al quedar identificado, antes de leer el estado

	go o.read(conn)
	go o.keepalive(conn)

	// 3. El estado inicial: los tres pedidos de la 1.5 a la vez y, nuevo en la 2.0, la versión de OBS.
	scP, scErr := o.start("GetSceneList")
	pgP, pgErr := o.start("GetCurrentProgramScene")
	pvP, pvErr := o.start("GetCurrentPreviewScene")
	vrP, vrErr := o.start("GetVersion")

	err = o.initialState(scP, scErr, pgP, pgErr, pvP, pvErr)
	if err != nil {
		s.Log("Error leyendo estado inicial: "+err.Error(), "warn", "logInitialStateFail", map[string]any{"error": err.Error()})
	}
	o.startEvents()

	// Nuevo en la 2.0: la versión de OBS de verdad. La 1.5 mostraba la del protocolo («OBS WebSocket
	// v1»), que es la misma en todos los OBS; queda como respaldo si OBS no contesta.
	label, version := "OBS WebSocket v"+rpc, rpc
	if data, err := o.wait(vrP, vrErr); err == nil {
		var v struct {
			ObsVersion string `json:"obsVersion"`
		}
		if json.Unmarshal(data, &v) == nil && v.ObsVersion != "" {
			label, version = "OBS Studio "+v.ObsVersion, v.ObsVersion
		}
	}
	s.Device(label)
	s.ObsVersion(version)
	return nil
}

// initialState aplica lo que se leyó al conectar. Si falla GetSceneList o GetCurrentProgramScene no se
// aplica nada (como Promise.all en la 1.5); sin modo estudio GetCurrentPreviewScene falla y el preview
// queda vacío.
func (o *obs) initialState(scP *obsPending, scErr error, pgP *obsPending, pgErr error, pvP *obsPending, pvErr error) error {
	scData, err := o.wait(scP, scErr)
	if err != nil {
		return err
	}
	pgData, err := o.wait(pgP, pgErr)
	if err != nil {
		return err
	}
	pgm := obsSceneField(pgData, "currentProgramSceneName")
	pvw := ""
	if pvData, err := o.wait(pvP, pvErr); err == nil {
		pvw = obsSceneField(pvData, "currentPreviewSceneName")
	}
	list := obsSceneList(scData)
	o.tallyMu.Lock()
	defer o.tallyMu.Unlock()
	o.s.Log(fmt.Sprintf("%d escenas detectadas", len(list)), "success", "logScenes", map[string]any{"n": len(list)})
	// OBS no se mapea solo (la 1.5 tampoco): la ventana ofrece AUTO-DETECTAR (ObsAutoDetect).
	o.s.Scenes(list, nil)
	// Nuevo en la 2.0: el tally del arranque pasa por la misma ruta que los cortes. En la 1.5 salía
	// directo: no quedaba anotado como encendido (DESCONECTAR o perder OBS antes del primer corte
	// dejaba esa cámara en rojo), no filtraba cámaras mayores que 8 y la ventana no la mostraba.
	o.s.TallySingle(pgm, pvw)
	return nil
}

// obsSceneField lee el nombre de una escena de una respuesta. Primero el campo que usaba la 1.5. Nuevo
// en la 2.0: si falta, el nombre nuevo (sceneName), por si una versión futura de OBS quita los campos
// viejos.
func obsSceneField(data json.RawMessage, old string) string {
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	if s, ok := m[old].(string); ok && s != "" {
		return s
	}
	if s, ok := m["sceneName"].(string); ok {
		return s
	}
	return ""
}

// obsSceneList: la lista de GetSceneList, dada vuelta (OBS la da de abajo hacia arriba; así queda en
// el orden de la ventana de OBS, como en la 1.5).
func obsSceneList(data json.RawMessage) []Scene {
	var r struct {
		Scenes []struct {
			SceneName string `json:"sceneName"`
		} `json:"scenes"`
	}
	_ = json.Unmarshal(data, &r)
	out := []Scene{}
	for i := len(r.Scenes) - 1; i >= 0; i-- {
		if n := r.Scenes[i].SceneName; n != "" {
			out = append(out, Scene{Key: n, Name: n})
		}
	}
	return out
}

// handshake lee hasta el op pedido. Los textos de error son los de la 1.5, salvo la contraseña.
func (o *obs) handshake(ctx context.Context, conn *websocket.Conn, op int) (json.RawMessage, error) {
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &obsVmixErr{"Timeout al conectar a OBS (5s)", err}
			}
			// Nuevo en la 2.0: con la contraseña equivocada OBS cierra con el código 4009. La 1.5
			// decía «Conexión cerrada inesperadamente» y el operador no sabía qué arreglar.
			if websocket.CloseStatus(err) == obsCloseAuthFailed {
				return nil, &obsVmixErr{"Contraseña de OBS incorrecta", err}
			}
			var opErr *net.OpError
			if errors.As(err, &opErr) {
				return nil, opErr
			}
			return nil, &obsVmixErr{"Conexión cerrada inesperadamente", err}
		}
		o.touch()
		var m obsMsg
		if json.Unmarshal(b, &m) == nil && m.Op == op {
			return m.D, nil
		}
	}
}

func (o *obs) touch() {
	o.mu.Lock()
	o.rxAt = time.Now()
	o.mu.Unlock()
}

func (o *obs) isClosed() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.closed
}

func (o *obs) write(v any) error {
	o.mu.Lock()
	conn, closed := o.conn, o.closed
	o.mu.Unlock()
	if conn == nil || closed {
		return errObsNotConnected
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, b)
}

// ── Pedidos (obsCall) ───────────────────────────────────────────

type obsPending struct {
	id, typ string
	ch      chan obsReply
	at      time.Time
}

// start manda un pedido sin esperar la respuesta. Id «r<n>», como la 1.5.
func (o *obs) start(typ string) (*obsPending, error) {
	o.mu.Lock()
	if o.closed || o.conn == nil {
		o.mu.Unlock()
		return nil, errObsNotConnected
	}
	o.seq++
	p := &obsPending{id: "r" + strconv.Itoa(o.seq), typ: typ, ch: make(chan obsReply, 1), at: time.Now()}
	o.pending[p.id] = p.ch
	o.mu.Unlock()
	err := o.write(map[string]any{"op": 6, "d": map[string]any{
		"requestType": typ, "requestId": p.id, "requestData": map[string]any{}}})
	if err != nil {
		o.mu.Lock()
		delete(o.pending, p.id)
		o.mu.Unlock()
		return nil, err
	}
	return p, nil
}

// wait espera la respuesta: 5 s desde que salió el pedido, «Timeout en <pedido>».
func (o *obs) wait(p *obsPending, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	t := time.NewTimer(obsCallTimeout.get() - time.Since(p.at))
	defer t.Stop()
	select {
	case r := <-p.ch:
		return r.data, r.err
	case <-t.C:
		o.mu.Lock()
		delete(o.pending, p.id)
		o.mu.Unlock()
		return nil, fmt.Errorf("Timeout en %s", p.typ)
	}
}

func (o *obs) call(typ string) (json.RawMessage, error) {
	p, err := o.start(typ)
	return o.wait(p, err)
}

func (o *obs) reply(raw json.RawMessage) {
	var d struct {
		RequestID     string `json:"requestId"`
		RequestStatus struct {
			Result  bool   `json:"result"`
			Comment string `json:"comment"`
		} `json:"requestStatus"`
		ResponseData json.RawMessage `json:"responseData"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	o.mu.Lock()
	ch := o.pending[d.RequestID]
	delete(o.pending, d.RequestID)
	o.mu.Unlock()
	if ch == nil {
		return
	}
	if d.RequestStatus.Result {
		data := d.ResponseData
		if len(data) == 0 || string(data) == "null" {
			data = json.RawMessage("{}")
		}
		ch <- obsReply{data: data}
		return
	}
	msg := d.RequestStatus.Comment
	if msg == "" {
		msg = "OBS error"
	}
	ch <- obsReply{err: errors.New(msg)}
}

// ── Lectura, eventos y latido ───────────────────────────────────

func (o *obs) read(conn *websocket.Conn) {
	defer o.s.Recover("obs.read")
	for {
		_, b, err := conn.Read(context.Background())
		if err != nil {
			if o.isClosed() {
				return
			}
			o.s.Log("OBS desconectado", "warn", "logDisconnected", map[string]any{"name": "OBS"})
			o.Close()
			o.s.Lost()
			return
		}
		o.touch()
		var m obsMsg
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Op {
		case 5:
			var ev obsEvent
			if json.Unmarshal(m.D, &ev) == nil {
				o.queueEvent(ev)
			}
		case 7:
			o.reply(m.D)
		}
	}
}

func (o *obs) queueEvent(ev obsEvent) {
	o.evMu.Lock()
	o.events = append(o.events, ev)
	o.evMu.Unlock()
	select {
	case o.evWake <- struct{}{}:
	default:
	}
}

// startEvents empieza a aplicar los eventos (los que esperaban, primero).
func (o *obs) startEvents() { o.evStart.Do(func() { go o.runEvents() }) }

func (o *obs) runEvents() {
	defer o.s.Recover("obs.events")
	for {
		o.evMu.Lock()
		if len(o.events) == 0 {
			o.evMu.Unlock()
			select {
			case <-o.evWake:
				continue
			case <-o.stop:
				return
			}
		}
		ev := o.events[0]
		o.events = o.events[1:]
		o.evMu.Unlock()
		select {
		case <-o.stop:
			return
		default:
		}
		o.handleEvent(ev)
	}
}

func (o *obs) handleEvent(ev obsEvent) {
	var d struct {
		SceneName         string `json:"sceneName"`
		OldSceneName      string `json:"oldSceneName"`
		StudioModeEnabled bool   `json:"studioModeEnabled"`
	}
	_ = json.Unmarshal(ev.EventData, &d)
	switch ev.EventType {
	case "CurrentProgramSceneChanged":
		o.tallyMu.Lock()
		_, pvw := o.s.Current()
		o.s.TallySingle(d.SceneName, pvw)
		o.tallyMu.Unlock()
		// En modo estudio OBS puede mover el preview después del corte sin avisar: se vuelve a leer.
		time.AfterFunc(obsPvwRecheck.get(), o.recheckPreview)

	case "CurrentPreviewSceneChanged":
		o.tallyMu.Lock()
		pgm, _ := o.s.Current()
		o.s.TallySingle(pgm, d.SceneName)
		o.tallyMu.Unlock()

	case "SceneListChanged":
		go o.reloadScenes()

	case "SceneNameChanged":
		// Nuevo en la 2.0: la 1.5 no miraba este aviso y la lista seguía con el nombre viejo. La clave
		// del mapeo es el nombre, así que la escena renombrada queda sin cámara: se avisa y se relee la
		// lista para poder asignarla. La cámara que está al aire sigue encendida hasta el próximo
		// corte. (Pasar el mapeo al nombre nuevo solo necesita un cambio en el motor.)
		if cam := o.s.Mapping()[d.OldSceneName]; cam != 0 {
			o.s.Log(fmt.Sprintf("OBS: la escena «%s» (cámara %d) ahora se llama «%s»: hay que volver a asignarle la cámara",
				d.OldSceneName, cam, d.SceneName), "warn", "logObsSceneRenamed",
				map[string]any{"old": d.OldSceneName, "new": d.SceneName, "cam": cam})
		}
		go o.reloadScenes()

	case "StudioModeStateChanged":
		// Nuevo en la 2.0: al apagar el modo estudio ya no hay preview, y la 1.5 dejaba esa cámara en
		// verde para siempre. Al prenderlo se lee el preview nuevo.
		if d.StudioModeEnabled {
			go o.recheckPreview()
		} else {
			o.tallyMu.Lock()
			pgm, _ := o.s.Current()
			o.s.TallySingle(pgm, "")
			o.tallyMu.Unlock()
		}
	}
}

// recheckPreview: si el preview de OBS no es el que se conoce, se aplica. Sin modo estudio OBS
// contesta con un error y no se hace nada.
func (o *obs) recheckPreview() {
	defer o.s.Recover("obs.recheckPreview")
	if o.isClosed() {
		return
	}
	data, err := o.call("GetCurrentPreviewScene")
	if err != nil {
		return
	}
	pvw := obsSceneField(data, "currentPreviewSceneName")
	if pvw == "" {
		return
	}
	o.tallyMu.Lock()
	defer o.tallyMu.Unlock()
	pgm, cur := o.s.Current()
	if pvw != cur {
		o.s.TallySingle(pgm, pvw)
	}
}

func (o *obs) reloadScenes() {
	defer o.s.Recover("obs.reloadScenes")
	o.listMu.Lock()
	defer o.listMu.Unlock()
	data, err := o.call("GetSceneList")
	if err != nil {
		return // como la 1.5: se ignora
	}
	list := obsSceneList(data)
	o.s.Log(fmt.Sprintf("Lista de escenas actualizada (%d)", len(list)), "info", "logScenesUpdated",
		map[string]any{"n": len(list)})
	o.s.Scenes(list, nil)
}

func (o *obs) keepalive(conn *websocket.Conn) {
	defer o.s.Recover("obs.keepalive")
	t := time.NewTicker(obsKeepalive.get())
	defer t.Stop()
	for {
		select {
		case <-o.stop:
			return
		case <-t.C:
		}
		o.mu.Lock()
		silent := time.Since(o.rxAt)
		o.mu.Unlock()
		if silent > obsRxTimeout.get() {
			o.s.Log("OBS: sin respuesta por 15s — reconectando", "warn", "logNoAnswer",
				map[string]any{"name": "OBS", "secs": 15})
			o.Close()
			o.s.Lost()
			return
		}
		go func() {
			defer o.s.Recover("obs.ping")
			ctx, cancel := context.WithTimeout(context.Background(), obsKeepalive.get())
			defer cancel()
			_ = conn.Ping(ctx) // la respuesta (pong) la anota OnPongReceived
		}()
	}
}

// Close corta la conexión (terminate() en la 1.5). Nuevo en la 2.0: los pedidos que esperaban respuesta
// terminan en el acto con «No conectado a OBS»; en la 1.5 quedaban colgados hasta su límite de 5 s.
func (o *obs) Close() {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.closed = true
	if o.stop != nil {
		close(o.stop)
	}
	conn := o.conn
	o.conn = nil
	pending := o.pending
	o.pending = map[string]chan obsReply{}
	o.mu.Unlock()
	for _, ch := range pending {
		ch <- obsReply{err: errObsNotConnected}
	}
	if conn != nil {
		conn.CloseNow()
	}
}

// ── AUTO-DETECTAR ───────────────────────────────────────────────

// obsCamPattern es la expresión del botón AUTO-DETECTAR de la ventana de la 1.5
// (/(?:cam(?:era)?|cámara)[\s\-_#]*(\d+)/i). La clase de espacios copia la de JavaScript.
var obsCamPattern = regexp.MustCompile(`(?i)(?:cam(?:era)?|cámara)[\s\x{000B}\x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}_#-]*(\d+)`)

// ObsAutoDetect: lo que hacía AUTO-DETECTAR en la ventana de la 1.5 con las escenas de OBS. Una escena
// llamada «Cam 2», «Camera 3» o «Cámara 4» va a esa cámara (solo de 1 a 12). Devuelve escena → cámara;
// la app lo guarda con SetMapping, escena por escena, como la ventana.
func ObsAutoDetect(scenes []Scene) map[string]int {
	out := map[string]int{}
	for _, s := range scenes {
		m := obsCamPattern.FindStringSubmatch(s.Key)
		if m == nil {
			continue
		}
		cam, err := strconv.Atoi(m[1])
		if err == nil && cam >= 1 && cam <= MaxCam {
			out[s.Key] = cam
		}
	}
	return out
}
