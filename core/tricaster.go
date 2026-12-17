package core

// NewTek/Vizrt TriCaster (TC1, TC2 Elite, TC Mini, VMC1, 410 Plus, 8000, Vectar con firmware Advanced
// Edition 8.x): la API «v1» por HTTP y WebSocket en el puerto 80. Requiere la contraseña de LivePanel
// deshabilitada (Admin Tools → LivePanel). Sin probar con un equipo real.
//
//	GET /v1/version                       saludo (401/403 = contraseña de LivePanel puesta)
//	GET /v1/dictionary?key=tally          una columna por entrada con on_pgm / on_prev (Companion)
//	GET /v1/dictionary?key=shortcut_states program_tally / preview_tally, listas separadas por «|»
//	ws://<host>:<puerto>/v1/change_notifications  avisa el nombre de lo que cambió
//
// Referencias de la 1.5: Live Production Automation Guide v8-5 de NewTek y el módulo de Companion
// bitfocus/companion-module-newtek-tricaster. El tally de fuentes dentro de capas M/E no sale por esta
// API (limitación documentada por Vizrt): solo las INPUTn de primer nivel. Ruta de varias claves
// (TallyMulti), como en la 1.5.
//
// Nuevo en la 2.0 (Anexo C del inventario, C1-8, C1-9 y C1-19):
//   - La lectura del diccionario tiene un límite de 2 s de verdad: si se pasa, cuenta como una falla
//     («timeout»). En la 1.5 el límite estaba declarado sin manejarlo y un pedido colgado no terminaba.
//   - Al pasar de `tally` a `shortcut_states` se vuelve a leer en el acto (en la 1.5 el tally quedaba
//     viejo hasta el próximo aviso).
//   - Los avisos del WebSocket que nombran `tally` también disparan una lectura (la 1.5 solo reaccionaba
//     a `shortcut_states`, aunque leyera el diccionario `tally`).
//   - Si el WebSocket se cae, se vuelve a abrir cada 5 s; mientras tanto sigue el sondeo de respaldo
//     de la 1.5 (cada 1,5 s). En la 1.5 nunca se volvía a abrir. Abrirlo tiene un límite de 5 s (en
//     la 1.5, ninguno). Un reintento que falla con el mismo error no repite la línea del registro.
//   - Latido: con el WebSocket abierto se lee el tally cada 3 s. Un WebSocket medio abierto ya no deja
//     el puente «conectado» para siempre: las lecturas fallan y a las 5 seguidas se da por perdida.
//     También corrige un aviso que no llegó.
//   - Las lecturas no se superponen: una a la vez y, si llegó un aviso mientras tanto, otra al
//     terminar. En la 1.5 podían ir varias a la vez y una respuesta vieja que llegaba última dejaba el
//     tally viejo.
//   - DESCONECTAR corta las lecturas en vuelo (el Sink de una conexión vieja ya no tiene efecto).
//   - PROBAR dice el modelo (<product_name> de /v1/version, como BUSCAR) o «TriCaster».
//   - shortcut_states con los atributos en otro orden también se entiende (C3-4).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

func init() { registerDriver("tricaster", func() Driver { return &tricaster{} }) }

// Variables y no constantes: las pruebas las cambian.
var (
	tricasterHello     = newDur(4 * time.Second)         // límite del saludo (/v1/version)
	tricasterReadWait  = newDur(2 * time.Second)         // límite de cada lectura del diccionario
	tricasterFallback  = newDur(1500 * time.Millisecond) // sondeo de respaldo sin WebSocket
	tricasterKeepalive = newDur(3 * time.Second)         // Nuevo: lectura de latido con el WebSocket abierto
	tricasterWsRetry   = newDur(5 * time.Second)         // Nuevo: espera antes de volver a abrir el WebSocket
	tricasterWsDial    = newDur(5 * time.Second)         // Nuevo: límite para abrir el WebSocket
)

const (
	tricasterFailThreshold = 5  // fallas seguidas de lectura: la switcher se dio por perdida
	tricasterMaxInputs     = 16 // entradas que se pueden configurar (1 a 16)
)

// Estado del WebSocket de avisos.
const (
	tricasterWsOpening = iota // abriéndose por primera vez: sin sondeo (como la 1.5)
	tricasterWsUp             // abierto: latido
	tricasterWsDown           // caído: sondeo de respaldo y reintentos
)

type tricaster struct {
	mu     sync.Mutex
	s      *Sink
	base   string // http://host:puerto
	wsURL  string
	hc     *http.Client
	ctx    context.Context
	cancel context.CancelFunc
	stop   chan struct{}
	wake   chan struct{} // cambió el estado del WebSocket: recalcular la espera del sondeo
	closed bool

	key     string // diccionario que se lee: "tally" o "shortcut_states"
	fails   int    // lecturas seguidas que fallaron
	reading bool   // hay una lectura en curso
	again   bool   // pidieron otra lectura mientras tanto
	ws      *websocket.Conn
	wsState int
}

func (t *tricaster) Connect(ctx context.Context, cfg Config, s *Sink) error {
	// Los mismos valores por defecto que tricasterConnect de la 1.5.
	host := cfg.TricasterHost
	if host == "" {
		host = "192.168.1.10"
	}
	port := int(cfg.TricasterPort)
	if port == 0 {
		port = 80
	}
	n := int(cfg.TricasterInputs)
	if n == 0 {
		n = 8
	}
	n = max(1, min(n, tricasterMaxInputs))

	hp := net.JoinHostPort(host, strconv.Itoa(port))
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return errors.New("Conexión cerrada")
	}
	t.s = s
	t.ctx, t.cancel = context.WithCancel(ctx)
	t.hc = newSwitcherHTTP(4)
	t.base = "http://" + hp
	t.wsURL = "ws://" + hp + "/v1/change_notifications"
	t.stop = make(chan struct{})
	t.wake = make(chan struct{}, 1)
	t.key = "tally" // cada conexión vuelve a probar `tally`: puede ser otro equipo
	t.wsState = tricasterWsOpening
	t.mu.Unlock()

	target := host + ":" + strconv.Itoa(port)
	s.Log(fmt.Sprintf("Conectando a TriCaster en %s (%d entradas)…", target, n), "info", "logConnecting",
		map[string]any{"name": "TriCaster", "target": target})

	version, device, err := t.fetchVersion()
	if err != nil {
		return httpSwitcherConnectErr(s, "TriCaster", err)
	}
	if version == "" {
		version = "v1 API"
	}
	s.Log("TriCaster "+version+" ✓", "success", "logTricasterVersion", map[string]any{"version": version})
	s.Device(device)

	scenes := make([]Scene, n)
	keys := make([]string, n)
	for i := range n {
		k := "input_" + strconv.Itoa(i+1)
		scenes[i] = Scene{Key: k, Name: "Input " + strconv.Itoa(i+1)}
		keys[i] = k
	}
	if m := s.Scenes(scenes, keys); m > 0 {
		s.Log(fmt.Sprintf("Auto-mapeados %d inputs → cámaras", m), "success", "logAutoMapped", map[string]any{"n": m})
	}

	t.refresh()
	go t.wsLoop()
	go t.pollLoop()
	return nil
}

var (
	tricasterVersionRe = regexp.MustCompile(`(?i)<version[^>]*>([^<]+)</version>`)
	tricasterProductRe = regexp.MustCompile(`(?i)<product_name>([^<]+)<`)
)

// fetchVersion: el saludo. Devuelve el texto de la versión (como la 1.5: el contenido de <version> o
// el cuerpo entero, recortado a 80 caracteres) y el nombre del equipo para PROBAR.
func (t *tricaster) fetchVersion() (string, string, error) {
	code, body, err := switcherGet(t.ctx, t.hc, t.base+"/v1/version", tricasterHello.get(), 1<<20)
	if err != nil {
		return "", "", err
	}
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return "", "", errors.New("LivePanel password está habilitado. Deshabilítalo en Admin Tools.")
	case code == http.StatusNotFound:
		// Firmware viejo sin /v1/version: se acepta; la prueba de verdad es la lectura del tally.
		return "v1 API", "TriCaster", nil
	case code != http.StatusOK:
		return "", "", fmt.Errorf("HTTP %d", code)
	}
	v := body
	if m := tricasterVersionRe.FindStringSubmatch(body); m != nil {
		v = m[1]
	}
	v = strings.TrimSpace(v)
	if r := []rune(v); len(r) > 80 {
		v = string(r[:80])
	}
	// Nuevo en la 2.0: el nombre del equipo para PROBAR (en la 1.5 no había).
	device := "TriCaster"
	if m := tricasterProductRe.FindStringSubmatch(body); m != nil {
		if name := strings.TrimSpace(m[1]); name != "" {
			device = name
		}
	}
	return v, device, nil
}

func (t *tricaster) isClosed() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.closed
}

// refresh pide una lectura del tally. Nuevo en la 2.0: si ya hay una en curso, se anota y se hace
// otra al terminar (nunca dos a la vez).
func (t *tricaster) refresh() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	if t.reading {
		t.again = true
		t.mu.Unlock()
		return
	}
	t.reading = true
	t.mu.Unlock()
	go t.readLoop()
}

func (t *tricaster) readLoop() {
	defer t.s.Recover("tricaster.ws")
	for {
		t.readOnce()
		t.mu.Lock()
		if t.closed || !t.again {
			t.reading = false
			t.mu.Unlock()
			return
		}
		t.again = false
		t.mu.Unlock()
	}
}

// readOnce: tricasterRefreshTally de la 1.5. Primero el diccionario `tally` (una columna por entrada,
// lo que usa Companion) y, ante cualquier respuesta inesperada, `shortcut_states`, así los firmwares
// viejos siguen andando.
func (t *tricaster) readOnce() {
	t.mu.Lock()
	key := t.key
	t.mu.Unlock()
	// Nuevo en la 2.0: el límite de 2 s se cumple; si se pasa, la lectura falla con «timeout» y cuenta
	// como una falla (en la 1.5 el pedido colgado no terminaba nunca).
	code, body, err := switcherGet(t.ctx, t.hc, t.base+"/v1/dictionary?key="+key, tricasterReadWait.get(), 4<<20)
	if t.isClosed() {
		return
	}
	if err != nil {
		t.fail(err.Error())
		return
	}
	if code != http.StatusOK {
		if key == "tally" {
			t.s.Log("TriCaster: sin diccionario `tally` — usando shortcut_states", "warn", "logTricasterNoTally", nil)
			t.useShortcutStates()
			return
		}
		t.fail("HTTP " + strconv.Itoa(code))
		return
	}
	t.mu.Lock()
	t.fails = 0
	t.mu.Unlock()
	var pgm, pvw []int
	ok := false
	if key == "tally" {
		pgm, pvw, ok = parseTricasterTallyDict(body)
	}
	if !ok {
		if key == "tally" {
			t.s.Log("TriCaster: el diccionario `tally` no trae columnas — usando shortcut_states", "warn", "logTricasterNoColumns", nil)
			t.useShortcutStates()
			return
		}
		pgm, pvw = parseTricasterTally(body)
	}
	t.s.TallyMulti(tricasterKeys(pgm), tricasterKeys(pvw))
}

// useShortcutStates cambia de diccionario. Nuevo en la 2.0: y vuelve a leer en el acto.
func (t *tricaster) useShortcutStates() {
	t.mu.Lock()
	t.key = "shortcut_states"
	t.again = true
	t.mu.Unlock()
}

// fail suma una lectura fallida; a las 5 seguidas la switcher se da por perdida.
func (t *tricaster) fail(reason string) {
	t.mu.Lock()
	t.fails++
	down := t.fails >= tricasterFailThreshold
	t.mu.Unlock()
	if down {
		t.s.Log(fmt.Sprintf("TriCaster: %s — desconectando", reason), "warn", "logTricasterFail", map[string]any{"reason": reason})
		t.Close()
		t.s.Lost()
	}
}

func tricasterKeys(inputs []int) []string {
	out := make([]string, len(inputs))
	for i, n := range inputs {
		out[i] = "input_" + strconv.Itoa(n)
	}
	return out
}

// ── Lectura del XML ─────────────────────────────────────────────
// Las mismas expresiones que la 1.5 (sin distinguir mayúsculas).

var (
	tricasterPgmRe   = regexp.MustCompile(`(?i)name="program_tally"\s+value="([^"]*)"`)
	tricasterPvwRe   = regexp.MustCompile(`(?i)name="preview_tally"\s+value="([^"]*)"`)
	tricasterPgmTag  = regexp.MustCompile(`(?i)<[^>]*\bname="program_tally"[^>]*>`)
	tricasterPvwTag  = regexp.MustCompile(`(?i)<[^>]*\bname="preview_tally"[^>]*>`)
	tricasterValueRe = regexp.MustCompile(`(?i)\bvalue="([^"]*)"`)
	tricasterInputRe = regexp.MustCompile(`(?i)^INPUT(\d+)$`)
	tricasterColRe   = regexp.MustCompile(`(?i)<column\b([^>]*)>`)
	tricasterNameRe  = regexp.MustCompile(`(?i)name="([^"]*)"`)
	tricasterOnPgmRe = regexp.MustCompile(`(?i)on_pgm="([^"]*)"`)
	tricasterOnPvwRe = regexp.MustCompile(`(?i)on_prev="([^"]*)"`)
)

// tricasterInput: el número de una INPUTn (0 si no es una entrada, o es INPUT0).
func tricasterInput(token string) int {
	m := tricasterInputRe.FindStringSubmatch(token)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// parseTricasterTally lee shortcut_states: program_tally y preview_tally son listas separadas por «|»
// (un PiP o un DSK ponen varias entradas al aire). Se toman todas las INPUTn, sin repetidas y
// ordenadas; BFR, DDR, VIRTUAL y M/E se descartan.
//
// Nuevo en la 2.0 (Anexo C, C3-4): la 1.5 solo entendía value justo después de name. Si esa forma no
// aparece, se busca la etiqueta con ese name y su value en cualquier lugar (otro orden de atributos u
// otro atributo en el medio). Cuando la forma de la 1.5 aparece, el resultado es el mismo.
func parseTricasterTally(xml string) (pgm, pvw []int) {
	inputs := func(re, tag *regexp.Regexp) []int {
		out := []int{}
		m := re.FindStringSubmatch(xml)
		if m == nil {
			if tg := tag.FindString(xml); tg != "" {
				m = tricasterValueRe.FindStringSubmatch(tg)
			}
		}
		if m == nil || m[1] == "" {
			return out
		}
		for _, tok := range strings.Split(m[1], "|") {
			if n := tricasterInput(tok); n != 0 && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
		slices.Sort(out)
		return out
	}
	return inputs(tricasterPgmRe, tricasterPgmTag), inputs(tricasterPvwRe, tricasterPvwTag)
}

// parseTricasterTallyDict lee el diccionario `tally`: <column name="INPUT3" on_pgm="1" on_prev="0"/>
// (los atributos en cualquier orden). Vale «1» o «true». ok = false si no trae ninguna entrada al aire
// ni en preview: la 1.5 lo toma como «no es este formato» y pasa a shortcut_states.
func parseTricasterTallyDict(xml string) (pgm, pvw []int, ok bool) {
	pgm, pvw = []int{}, []int{}
	on := func(re *regexp.Regexp, attrs string) bool {
		m := re.FindStringSubmatch(attrs)
		return m != nil && (m[1] == "1" || m[1] == "true")
	}
	for _, m := range tricasterColRe.FindAllStringSubmatch(xml, -1) {
		attrs := m[1]
		name := ""
		if nm := tricasterNameRe.FindStringSubmatch(attrs); nm != nil {
			name = nm[1]
		}
		nm := tricasterInputRe.FindStringSubmatch(name)
		if nm == nil {
			continue
		}
		n, err := strconv.Atoi(nm[1])
		if err != nil {
			continue
		}
		if on(tricasterOnPgmRe, attrs) && !slices.Contains(pgm, n) {
			pgm = append(pgm, n)
		}
		if on(tricasterOnPvwRe, attrs) && !slices.Contains(pvw, n) {
			pvw = append(pvw, n)
		}
	}
	if len(pgm) == 0 && len(pvw) == 0 {
		return nil, nil, false
	}
	slices.Sort(pgm)
	slices.Sort(pvw)
	return pgm, pvw, true
}

// ── WebSocket de avisos y sondeo ────────────────────────────────

// setWS cambia el estado del WebSocket y despierta al sondeo. Devuelve true si cambió.
func (t *tricaster) setWS(st int) bool {
	t.mu.Lock()
	changed := t.wsState != st
	t.wsState = st
	t.mu.Unlock()
	if changed {
		select {
		case t.wake <- struct{}{}:
		default:
		}
	}
	return changed
}

// pollLoop: con el WebSocket abierto, el latido (Nuevo en la 2.0); caído, el sondeo de respaldo de
// la 1.5. Mientras se abre por primera vez no lee nada, como la 1.5.
func (t *tricaster) pollLoop() {
	defer t.s.Recover("tricaster.poll")
	for {
		t.mu.Lock()
		st := t.wsState
		t.mu.Unlock()
		var tick <-chan time.Time
		switch st {
		case tricasterWsUp:
			tick = time.After(tricasterKeepalive.get())
		case tricasterWsDown:
			tick = time.After(tricasterFallback.get())
		}
		select {
		case <-t.stop:
			return
		case <-t.wake:
		case <-tick:
			t.refresh()
		}
	}
}

// wsLoop abre el WebSocket de avisos y lo vuelve a abrir si se cae (Nuevo en la 2.0).
func (t *tricaster) wsLoop() {
	defer t.s.Recover("tricaster.wsLoop")
	defer t.hc.CloseIdleConnections()
	lastErr := "" // un reintento que falla igual que el anterior no repite la línea
	for {
		dctx, cancel := context.WithTimeout(t.ctx, tricasterWsDial.get())
		c, _, err := websocket.Dial(dctx, t.wsURL, &websocket.DialOptions{HTTPClient: t.hc})
		cancel()
		if t.isClosed() {
			if c != nil {
				c.CloseNow()
			}
			return
		}
		if err != nil {
			if msg := err.Error(); msg != lastErr {
				lastErr = msg
				t.s.Log("TriCaster WS error: "+msg, "warn", "logTricasterWsError", map[string]any{"error": msg})
			}
		} else {
			lastErr = ""
			t.mu.Lock()
			if t.closed {
				t.mu.Unlock()
				c.CloseNow()
				return
			}
			t.ws = c
			t.mu.Unlock()
			t.s.Log("TriCaster change_notifications WS conectado ✓", "success", "logTricasterWsUp", nil)
			t.setWS(tricasterWsUp)
			err = t.wsRead(c)
			t.mu.Lock()
			t.ws = nil
			closed := t.closed
			t.mu.Unlock()
			c.CloseNow()
			if closed {
				return
			}
			if !tricasterQuietClose(err) {
				t.s.Log("TriCaster WS error: "+err.Error(), "warn", "logTricasterWsError", map[string]any{"error": err.Error()})
			}
		}
		// Como la 1.5: durante PROBAR (sin reconexiones) no se sigue.
		if t.s.Probing() {
			return
		}
		if t.setWS(tricasterWsDown) {
			t.s.Log("TriCaster WS cerrado — fallback a polling", "warn", "logTricasterWsDown", nil)
		}
		select {
		case <-t.stop:
			return
		case <-time.After(tricasterWsRetry.get()):
		}
	}
}

// wsRead lee los avisos hasta que el WebSocket se cierra.
func (t *tricaster) wsRead(c *websocket.Conn) error {
	c.SetReadLimit(1 << 20)
	for {
		_, data, err := c.Read(t.ctx)
		if err != nil {
			return err
		}
		low := strings.ToLower(string(data))
		// La 1.5 solo leía con avisos de shortcut_states. Nuevo en la 2.0: también con los que nombran
		// tally (no se sabe con qué nombre avisa el equipo un cambio del diccionario `tally`).
		if strings.Contains(low, "shortcut_states") || strings.Contains(low, "tally") {
			t.refresh()
		}
	}
}

// tricasterQuietClose: un cierre normal (el equipo cerró, o se cortó la conexión) no es un error que
// valga la pena mostrar; el «cerrado — fallback» ya lo dice.
func tricasterQuietClose(err error) bool {
	return err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, context.Canceled) || websocket.CloseStatus(err) != -1
}

func (t *tricaster) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	if t.stop != nil {
		close(t.stop)
	}
	if t.cancel != nil {
		t.cancel() // Nuevo en la 2.0: corta las lecturas en vuelo
	}
	ws, hc := t.ws, t.hc
	t.ws = nil
	t.mu.Unlock()
	if ws != nil {
		ws.CloseNow() // como terminate() en la 1.5
	}
	if hc != nil {
		hc.CloseIdleConnections()
	}
}
