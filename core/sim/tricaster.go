package sim

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Tricaster: un TriCaster con la API «v1». Contesta /v1/version, /v1/dictionary?key=tally (una columna
// por entrada con on_pgm / on_prev) y ?key=shortcut_states (program_tally / preview_tally separados
// por «|»), y avisa los cambios por el WebSocket /v1/change_notifications con el nombre de lo que
// cambió. Deja simular fallas: contraseña de LivePanel, firmware sin diccionario `tally`, errores
// HTTP, pedidos que no contestan, WebSocket caído o rechazado.
type Tricaster struct {
	Addr string
	Port int

	srv  *http.Server
	ln   net.Listener
	quit chan struct{}
	once sync.Once

	mu          sync.Mutex
	inputs      int
	pgm, pvw    []int
	rawPgm      *string // program_tally tal cual (con BFR, DDR…); nil = armado con pgm
	rawPvw      *string
	versionCode int
	versionBody string
	dict        int // DictOK, DictMissing o DictNoColumns
	dictCode    int // si no es 0, las dos claves del diccionario contestan este código
	delay       time.Duration
	hang        bool
	noWS        bool
	notify      []string
	ws          map[*websocket.Conn]bool
	reqs        map[string]int
	inFlight    int
	maxInFlight int
}

// Cómo contesta el diccionario `tally`.
const (
	DictOK        = iota
	DictMissing   // 404: firmware sin ese diccionario
	DictNoColumns // 200 sin columnas
)

// NewTricaster arranca un TriCaster con esta cantidad de entradas, nada al aire.
func NewTricaster(inputs int) (*Tricaster, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(nextPort()))
	if err != nil {
		return nil, err
	}
	t := &Tricaster{quit: make(chan struct{}), inputs: inputs, versionCode: 200,
		versionBody: "<version>8-2</version>", notify: []string{"shortcut_states"},
		ws: map[*websocket.Conn]bool{}, reqs: map[string]int{}}
	t.ln = ln
	t.Addr = ln.Addr().String()
	_, p, _ := net.SplitHostPort(t.Addr)
	t.Port, _ = strconv.Atoi(p)
	t.srv = &http.Server{Handler: http.HandlerFunc(t.serve), ErrorLog: log.New(io.Discard, "", 0)}
	go t.srv.Serve(ln)
	return t, nil
}

// Close apaga el equipo (también los WebSocket abiertos).
func (t *Tricaster) Close() {
	t.once.Do(func() { close(t.quit) })
	t.DropWS()
	t.ln.Close() // srv.Close no lo cierra si Serve todavía no arrancó
	t.srv.Close()
}

func (t *Tricaster) serve(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/v1/change_notifications" {
		t.serveWS(w, req)
		return
	}
	t.mu.Lock()
	hang, delay := t.hang, t.delay
	t.mu.Unlock()
	if hang { // no contesta: queda colgado hasta que el cliente se canse
		select {
		case <-req.Context().Done():
		case <-t.quit:
		}
		return
	}
	switch req.URL.Path {
	case "/v1/version":
		t.mu.Lock()
		t.reqs["version"]++
		code, body := t.versionCode, t.versionBody
		t.mu.Unlock()
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	case "/v1/dictionary":
		key := req.URL.Query().Get("key")
		t.mu.Lock()
		t.reqs[key]++
		t.inFlight++
		t.maxInFlight = max(t.maxInFlight, t.inFlight)
		t.mu.Unlock()
		defer func() {
			t.mu.Lock()
			t.inFlight--
			t.mu.Unlock()
		}()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-req.Context().Done():
				return
			case <-t.quit:
				return
			}
		}
		t.mu.Lock()
		code, body := t.dictionaryLocked(key)
		t.mu.Unlock()
		w.Header().Set("Content-Type", "text/xml")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	default:
		http.NotFound(w, req)
	}
}

func (t *Tricaster) dictionaryLocked(key string) (int, string) {
	if t.dictCode != 0 && (key == "tally" || key == "shortcut_states") {
		return t.dictCode, "error"
	}
	switch key {
	case "tally":
		switch t.dict {
		case DictMissing:
			return 404, "not found"
		case DictNoColumns:
			return 200, "<tally />"
		}
		var b strings.Builder
		b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<tally>\n")
		for i := 1; i <= t.inputs; i++ {
			fmt.Fprintf(&b, "  <column index=\"%d\" name=\"INPUT%d\" on_pgm=\"%t\" on_prev=\"%t\" />\n",
				i-1, i, slices.Contains(t.pgm, i), slices.Contains(t.pvw, i))
		}
		// Otras fuentes que no son cámaras.
		fmt.Fprintf(&b, "  <column index=\"%d\" name=\"DDR1\" on_pgm=\"false\" on_prev=\"false\" />\n", t.inputs)
		b.WriteString("</tally>\n")
		return 200, b.String()
	case "shortcut_states":
		pgm, pvw := joinInputs(t.pgm), joinInputs(t.pvw)
		if t.rawPgm != nil {
			pgm = *t.rawPgm
		}
		if t.rawPvw != nil {
			pvw = *t.rawPvw
		}
		return 200, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<shortcut_states>\n" +
			"  <shortcut_state name=\"record_toggle\" value=\"0\" type=\"\" sender=\"\" />\n" +
			"  <shortcut_state name=\"program_tally\" value=\"" + pgm + "\" type=\"\" sender=\"\" />\n" +
			"  <shortcut_state name=\"preview_tally\" value=\"" + pvw + "\" type=\"\" sender=\"\" />\n" +
			"</shortcut_states>\n"
	}
	return 404, "not found"
}

func joinInputs(a []int) string {
	parts := make([]string, len(a))
	for i, n := range a {
		parts[i] = "INPUT" + strconv.Itoa(n)
	}
	return strings.Join(parts, "|")
}

func (t *Tricaster) serveWS(w http.ResponseWriter, req *http.Request) {
	t.mu.Lock()
	t.reqs["ws"]++
	no := t.noWS
	t.mu.Unlock()
	if no {
		http.NotFound(w, req)
		return
	}
	c, err := websocket.Accept(w, req, nil)
	if err != nil {
		return
	}
	ctx := c.CloseRead(context.Background()) // contesta pings y cierres; termina cuando se cierra
	t.mu.Lock()
	t.ws[c] = true
	t.mu.Unlock()
	select {
	case <-ctx.Done():
	case <-t.quit:
	}
	t.mu.Lock()
	delete(t.ws, c)
	t.mu.Unlock()
	c.CloseNow()
}

// SetTally cambia los buses y lo avisa por el WebSocket, como el equipo en un corte.
func (t *Tricaster) SetTally(pgm, pvw []int) {
	t.mu.Lock()
	t.pgm, t.pvw = append([]int(nil), pgm...), append([]int(nil), pvw...)
	t.rawPgm, t.rawPvw = nil, nil
	t.mu.Unlock()
	t.Notify()
}

// SetTallyQuiet cambia los buses sin avisar.
func (t *Tricaster) SetTallyQuiet(pgm, pvw []int) {
	t.mu.Lock()
	t.pgm, t.pvw = append([]int(nil), pgm...), append([]int(nil), pvw...)
	t.rawPgm, t.rawPvw = nil, nil
	t.mu.Unlock()
}

// SetShortcut pone program_tally y preview_tally tal cual (con BFR, DDR, VIRTUAL…), sin avisar.
func (t *Tricaster) SetShortcut(pgm, pvw string) {
	t.mu.Lock()
	t.rawPgm, t.rawPvw = &pgm, &pvw
	t.mu.Unlock()
}

// Notify manda los avisos configurados a cada WebSocket abierto.
func (t *Tricaster) Notify() {
	t.mu.Lock()
	names := append([]string(nil), t.notify...)
	var cs []*websocket.Conn
	for c := range t.ws {
		cs = append(cs, c)
	}
	t.mu.Unlock()
	for _, c := range cs {
		for _, n := range names {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = c.Write(ctx, websocket.MessageText, []byte(n))
			cancel()
		}
	}
}

// SetNotify: qué nombres manda el WebSocket en cada cambio (por defecto «shortcut_states»).
func (t *Tricaster) SetNotify(names ...string) {
	t.mu.Lock()
	t.notify = names
	t.mu.Unlock()
}

// SetVersion: lo que contesta /v1/version.
func (t *Tricaster) SetVersion(code int, body string) {
	t.mu.Lock()
	t.versionCode, t.versionBody = code, body
	t.mu.Unlock()
}

// SetDict: cómo contesta el diccionario `tally` (DictOK, DictMissing, DictNoColumns).
func (t *Tricaster) SetDict(mode int) {
	t.mu.Lock()
	t.dict = mode
	t.mu.Unlock()
}

// SetDictStatus: las lecturas del diccionario contestan este código (0 = normal).
func (t *Tricaster) SetDictStatus(code int) {
	t.mu.Lock()
	t.dictCode = code
	t.mu.Unlock()
}

// SetDelay: cada lectura del diccionario tarda esto (el estado se toma al final).
func (t *Tricaster) SetDelay(d time.Duration) {
	t.mu.Lock()
	t.delay = d
	t.mu.Unlock()
}

// SetHang: los pedidos HTTP no contestan; los WebSocket abiertos siguen abiertos (medio abiertos).
func (t *Tricaster) SetHang(v bool) {
	t.mu.Lock()
	t.hang = v
	t.mu.Unlock()
}

// SetNoWS: el WebSocket de avisos se rechaza (404).
func (t *Tricaster) SetNoWS(v bool) {
	t.mu.Lock()
	t.noWS = v
	t.mu.Unlock()
}

// DropWS corta los WebSocket abiertos.
func (t *Tricaster) DropWS() {
	t.mu.Lock()
	var cs []*websocket.Conn
	for c := range t.ws {
		cs = append(cs, c)
	}
	t.mu.Unlock()
	for _, c := range cs {
		c.CloseNow()
	}
}

// WSClients: cuántos WebSocket hay abiertos.
func (t *Tricaster) WSClients() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.ws)
}

// Requests: cuántos pedidos llegaron de cada clase: "version", "tally", "shortcut_states" o "ws".
func (t *Tricaster) Requests(kind string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reqs[kind]
}

// MaxReadsInFlight: el máximo de lecturas del diccionario sin contestar al mismo tiempo.
func (t *Tricaster) MaxReadsInFlight() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.maxInFlight
}
