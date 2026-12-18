package core

// Ayudas comunes de las pruebas: un TallyComm falso que anota cada pedido y un motor con un archivo de
// configuración temporal. Las pruebas de cada marca las usan.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// tallyPost: un pedido que llegó a /api/tally.
type tallyPost struct {
	Room    string `json:"room"`
	Bus     string `json:"bus"`
	Camera  *int   `json:"camera,omitempty"`
	Cameras []int  `json:"cameras,omitempty"`
	Key     string `json:"-"`
}

// String: «program [2 3]» o «clear 4» (una cámara sola, forma {camera}).
func (p tallyPost) String() string {
	if p.Camera != nil {
		return fmt.Sprintf("%s %d", p.Bus, *p.Camera)
	}
	return fmt.Sprintf("%s %v", p.Bus, p.Cameras)
}

type fakeTallyComm struct {
	*httptest.Server
	mu     sync.Mutex
	posts  []tallyPost
	status []int         // códigos a devolver, en orden (vacío = 200)
	delay  time.Duration // demora de cada respuesta (un servidor lejano)
}

func newFakeTallyComm(t *testing.T) *fakeTallyComm {
	f := &fakeTallyComm{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tally" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var p tallyPost
		_ = json.Unmarshal(b, &p)
		// Con «cameras: []» el campo llega vacío pero presente: se distingue de {camera}.
		if p.Camera == nil && p.Cameras == nil {
			p.Cameras = []int{}
		}
		p.Key = r.Header.Get("x-tallycomm-key")
		f.mu.Lock()
		delay := f.delay
		f.mu.Unlock()
		time.Sleep(delay)
		f.mu.Lock()
		code := 200
		if len(f.status) > 0 {
			code = f.status[0]
			f.status = f.status[1:]
		}
		if code == 200 {
			f.posts = append(f.posts, p)
		}
		f.mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(f.Close)
	return f
}

// failNext: los próximos pedidos responden con estos códigos.
func (f *fakeTallyComm) failNext(codes ...int) {
	f.mu.Lock()
	f.status = append(f.status, codes...)
	f.mu.Unlock()
}

// got: los pedidos aceptados hasta ahora, como texto.
func (f *fakeTallyComm) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.posts))
	for i, p := range f.posts {
		out[i] = p.String()
	}
	return out
}

// serverState: cómo quedaron los buses en TallyComm con los pedidos aceptados, con las reglas de
// index.js (POST /api/tally).
func (f *fakeTallyComm) serverState() busState {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := busState{pgm: []int{}, pvw: []int{}}
	for _, p := range f.posts {
		cams := p.Cameras
		if p.Camera != nil {
			cams = []int{*p.Camera}
		}
		applyServer(&st, p.Bus, cams)
	}
	return st
}

// applyServer: un pedido, con las reglas del servidor.
func applyServer(st *busState, bus string, cams []int) {
	minus := func(a, b []int) []int {
		out := []int{}
		for _, x := range a {
			if !containsInt(b, x) {
				out = append(out, x)
			}
		}
		return out
	}
	switch bus {
	case "program":
		st.pgm = append([]int{}, cams...)
		st.pvw = minus(st.pvw, cams)
	case "preview":
		if w := minus(cams, st.pgm); len(w) > 0 {
			st.pvw = w
		}
	case "clear":
		st.pgm, st.pvw = minus(st.pgm, cams), minus(st.pvw, cams)
	}
}

func containsInt(a []int, x int) bool {
	for _, y := range a {
		if y == x {
			return true
		}
	}
	return false
}

func (f *fakeTallyComm) reset() {
	f.mu.Lock()
	f.posts = nil
	f.mu.Unlock()
}

// waitPosts espera hasta que lleguen exactamente estos pedidos (en orden) o falla.
func (f *fakeTallyComm) waitPosts(t *testing.T, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		got := f.got()
		if strings.Join(got, " | ") == strings.Join(want, " | ") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pedidos a TallyComm:\n  llegaron: %q\n  esperaba: %q", got, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// quiet: comprueba que no llega nada más durante d.
func (f *fakeTallyComm) quiet(t *testing.T, d time.Duration) {
	t.Helper()
	before := f.got()
	time.Sleep(d)
	if after := f.got(); len(after) != len(before) {
		t.Fatalf("llegaron pedidos de más: %q", after[len(before):])
	}
}

// newTestEngine: un motor con la configuración en una carpeta temporal y TallyComm en url.
func newTestEngine(t *testing.T, url string) *Engine {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".tallybridge", "tallybridge-config.json")
	e := New(path, "test")
	e.probeWait = 150 * time.Millisecond
	e.reconnectBase = 200 * time.Millisecond
	e.mu.Lock()
	e.cfg.TallyURL = url
	e.cfg.TallyRoom = "PRUEBA"
	e.cfg.TallyAPIKey = "tk_prueba"
	e.mu.Unlock()
	t.Cleanup(func() { e.Shutdown("test") })
	return e
}

// testConfig: la configuración actual del motor, para pasarla a Connect con cambios.
func (e *Engine) testConfig() Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg
}

// waitFor espera hasta que cond sea cierta o falla con msg.
func waitFor(t *testing.T, msg string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("no pasó: " + msg)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// drainEvents junta los eventos que haya ahora.
func drainEvents(e *Engine) []Event {
	var out []Event
	for {
		b := e.NextEvent(10 * time.Millisecond)
		if b == nil {
			return out
		}
		var ev struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(b, &ev)
		out = append(out, Event{Type: ev.Type, Data: ev.Data})
	}
}

// logKeys: las claves (o los textos) de las líneas del registro entre los eventos.
func logLines(evs []Event) []string {
	var out []string
	for _, ev := range evs {
		if ev.Type != "log" {
			continue
		}
		var l LogEntry
		_ = json.Unmarshal(ev.Data.(json.RawMessage), &l)
		out = append(out, l.Msg)
	}
	return out
}
