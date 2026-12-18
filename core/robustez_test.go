package core

// Fallas internas (C1-15), el orden de CONECTAR, el reenvío del tally después de una falla, la clave
// del evento en cada pedido, el IFB que avisa que publica, el mapeo de una escena al aire (C1-4) y las
// claves del archivo de configuración que el motor no usa (CFG-03).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeDriver: una switcher de mentira con las escenas A, B y C, que arranca con A en PGM y B en PVW.
type fakeDriver struct {
	mu           sync.Mutex
	s            *Sink
	connects     int
	connectPanic bool
}

func (d *fakeDriver) Connect(ctx context.Context, cfg Config, s *Sink) error {
	d.mu.Lock()
	d.s = s
	d.connects++
	p := d.connectPanic
	d.mu.Unlock()
	if p {
		var m map[string]int
		m["x"] = 1 // un error de programación de verdad
	}
	s.Scenes([]Scene{{Key: "A", Name: "A"}, {Key: "B", Name: "B"}, {Key: "C", Name: "C"}}, nil)
	s.TallySingle("A", "B")
	return nil
}

func (d *fakeDriver) Close() {}

func (d *fakeDriver) sink() *Sink {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s
}

func (d *fakeDriver) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.connects
}

// crash: lo que pasa cuando una goroutine del driver tiene un error de programación.
//
// Es un panic común con el texto de un puntero nulo, no un puntero nulo de verdad. Go 1.26.12 y 1.27.5
// abortan en Windows al recuperar una falla de hardware en máquinas con Xeon con AMX (golang/go#81238;
// los runners de GitHub a veces lo son): «exception dispatched below goroutine stack bottom». El camino
// que se prueba (Recover → panicked) es el mismo para los dos.
func (d *fakeDriver) crash(s *Sink, where string) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer s.Recover(where)
		panic(errors.New("runtime error: invalid memory address or nil pointer dereference"))
	}()
	<-done
}

// installFake pone el driver de mentira en lugar del de OBS mientras dura la prueba.
func installFake(t *testing.T) *fakeDriver {
	t.Helper()
	d := &fakeDriver{}
	old := driverFactory["obs"]
	driverFactory["obs"] = func() Driver { return d }
	t.Cleanup(func() { driverFactory["obs"] = old })
	return d
}

// connectFake: A → cámara 1, B → 2, C → 3, conectado con A en PGM y B en PVW.
func connectFake(t *testing.T, e *Engine, tc *fakeTallyComm) {
	t.Helper()
	for i, k := range []string{"A", "B", "C"} {
		if err := e.SetMapping(k, i+1); err != nil {
			t.Fatal(err)
		}
	}
	c := e.testConfig()
	c.Switcher = "obs"
	if err := e.Connect(c); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	tc.reset()
}

// findKey busca la primera línea del registro con esa clave.
func findKey(evs []Event, key string) (LogEntry, bool) {
	for _, l := range ovLogs(evs) {
		if l.Key == key {
			return l, true
		}
	}
	return LogEntry{}, false
}

func waitKey(t *testing.T, e *Engine, key string) LogEntry {
	t.Helper()
	var got LogEntry
	waitFor(t, "la línea "+key, func() bool {
		l, ok := findKey(drainEvents(e), key)
		got = l
		return ok
	})
	return got
}

// Un panic en una goroutine del driver: se anota, se apaga lo que estaba al aire, queda desconectada
// con el error a la vista y no se reconecta sola. Después se puede volver a conectar.
func TestPanicInDriverGoroutine(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	drainEvents(e)

	d.crash(d.sink(), "obs.read")
	tc.waitPosts(t, "clear [1 2]")
	l := waitKey(t, e, "logInternalError")
	if l.Params["where"] != "obs.read" || !strings.Contains(l.Params["err"].(string), "nil pointer") || l.Type != "error" {
		t.Fatalf("línea: %+v", l)
	}
	st := e.Status()
	if st["connected"] != false || st["connecting"] != false || !strings.HasPrefix(st["error"].(string), "Error interno en obs.read: ") {
		t.Fatalf("estado: connected=%v connecting=%v error=%v", st["connected"], st["connecting"], st["error"])
	}
	if len(st["pgmCams"].([]int)) != 0 || len(st["pvwCams"].([]int)) != 0 {
		t.Fatalf("quedó algo al aire: %v %v", st["pgmCams"], st["pvwCams"])
	}
	// Sin reconexión (reconnectBase es 200 ms en las pruebas): un panic se repetiría.
	tc.quiet(t, 700*time.Millisecond)
	if d.count() != 1 || e.IsConnected() {
		t.Fatalf("se reconectó sola: %d conexiones", d.count())
	}
	// El motor sigue sano: CONECTAR otra vez anda.
	c := e.testConfig()
	if err := e.Connect(c); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "clear [1 2]", "program 1", "preview 2")
}

// Un panic de una conexión vieja no toca la de ahora.
func TestPanicFromOldConnection(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	old := d.sink()
	if err := e.Connect(e.testConfig()); err != nil { // otra conexión, el mismo estado
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	tc.reset()
	drainEvents(e)

	d.crash(old, "obs.keepalive")
	if _, ok := findKey(drainEvents(e), "logInternalError"); !ok {
		t.Fatal("no se anotó")
	}
	tc.quiet(t, 200*time.Millisecond)
	if !e.IsConnected() {
		t.Fatal("la conexión de ahora se cayó por una vieja")
	}
}

// Un panic adentro de Connect vuelve como error y deja todo como para volver a intentar.
func TestPanicInConnect(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	d.connectPanic = true
	e := newTestEngine(t, tc.URL)
	c := e.testConfig()
	c.Switcher = "obs"
	err := e.Connect(c)
	if err == nil || !strings.HasPrefix(err.Error(), "Error interno en obs.connect: ") {
		t.Fatalf("error: %v", err)
	}
	if st := e.Status(); st["connected"] != false || st["connecting"] != false || st["error"] != err.Error() {
		t.Fatalf("estado: %v %v %v", st["connected"], st["connecting"], st["error"])
	}
	if l, ok := findKey(drainEvents(e), "logInternalError"); !ok || l.Params["where"] != "obs.connect" {
		t.Fatalf("línea: %+v", l)
	}
	// PROBAR también: vuelve con el error y no queda «probando».
	if r := e.Probe("obs", "127.0.0.1", 0, nil); r.OK || !strings.HasPrefix(r.Error, "Error interno en obs.connect: ") {
		t.Fatalf("prueba: %+v", r)
	}
	d.mu.Lock()
	d.connectPanic = false
	d.mu.Unlock()
	for i, k := range []string{"A", "B"} {
		_ = e.SetMapping(k, i+1)
	}
	if err := e.Connect(c); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
}

// Un panic adentro de una llamada de la app (tb_call) vuelve como error y apaga el tally.
func TestPanicInCall(t *testing.T) {
	tc := newFakeTallyComm(t)
	installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	callTestHook = func(m string) {
		if m == "status" {
			panic("algo raro")
		}
	}
	t.Cleanup(func() { callTestHook = nil })
	_, err := e.Call("status", nil)
	if err == nil || err.Error() != "Error interno en call:status: algo raro" {
		t.Fatalf("error: %v", err)
	}
	tc.waitPosts(t, "clear [1 2]")
	if e.IsConnected() {
		t.Fatal("sigue conectada")
	}
	// Las demás llamadas siguen andando.
	if _, err := e.Call("catalog", nil); err != nil {
		t.Fatal(err)
	}
}

// panicTransport: un http.RoundTripper que falla con un panic cuando se le pide.
type panicTransport struct{ on atomic.Bool }

func (p *panicTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if p.on.Load() {
		panic("transporte roto")
	}
	return http.DefaultTransport.RoundTrip(r)
}

// Un panic al enviar el tally no frena la cola: se anota, la conexión queda desconectada y lo que
// sigue se envía igual.
func TestPanicInTallySender(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, tc.URL)
	rt := &panicTransport{}
	e.httpc = &http.Client{Transport: rt}
	connectFake(t, e, tc)
	drainEvents(e)

	rt.on.Store(true)
	d.sink().TallySingle("C", "B") // clear 1, program 3
	l := waitKey(t, e, "logInternalError")
	if l.Params["where"] != "tally" || l.Params["err"] != "transporte roto" {
		t.Fatalf("línea: %+v", l)
	}
	waitFor(t, "desconectada", func() bool { return !e.IsConnected() })
	time.Sleep(200 * time.Millisecond) // que la cola termine con lo que tenía
	rt.on.Store(false)
	tc.reset()
	if err := e.Connect(e.testConfig()); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
}

// Un CONECTAR con una switcher inválida, con otra conexión al aire, no toca nada (antes apagaba el
// tally de la conexión que seguía andando).
func TestConnectInvalidSwitcherKeepsTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	c := e.testConfig()
	c.Switcher = "nada"
	if err := e.Connect(c); err == nil || err.Error() != "Switcher inválido" {
		t.Fatalf("error: %v", err)
	}
	tc.quiet(t, 200*time.Millisecond)
	st := e.Status()
	if !e.IsConnected() || !intsEqual(st["pgmCams"].([]int), []int{1}) || !intsEqual(st["pvwCams"].([]int), []int{2}) {
		t.Fatalf("estado: %v %v %v", st["connected"], st["pgmCams"], st["pvwCams"])
	}
	if e.testConfig().Switcher != "obs" {
		t.Fatal("cambió la configuración")
	}
}

// tallyKeys: la clave del evento de cada pedido aceptado.
func (f *fakeTallyComm) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, p := range f.posts {
		out = append(out, p.Key)
	}
	return out
}

// Un 503 deja en duda las cámaras del cambio: al segundo se manda el clear de lo que salió y el estado
// de ahora, con «(reintento)» en el registro. Cada pedido lleva la clave del evento.
// Desde la 2.0.1 el corte es un solo «program 3» (el preview no cambia, y program reemplaza al 1): si
// ese no llega, el 1 queda encendido en TallyComm, y el reenvío lo apaga.
func TestTallyResendAfterFailure(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	drainEvents(e)

	tc.failNext(503) // el «program 3» del corte
	d.sink().TallySingle("C", "B")
	tc.waitPosts(t, "clear [1]", "program [3]", "preview [2]")
	for _, k := range tc.keys() {
		if k != "tk_prueba" {
			t.Fatalf("clave del evento: %q", tc.keys())
		}
	}
	evs := drainEvents(e)
	if l, ok := findKey(evs, "logTallyHttp"); !ok || l.Params["label"] != "cam3 PROGRAM" || l.Params["status"] != float64(503) ||
		l.Msg != "TALLY cam3 PROGRAM → Error HTTP 503" {
		t.Fatalf("falla: %+v", l)
	}
	if l, ok := findKey(evs, "logTallyRetryOk"); !ok || l.Params["label"] != "cam1 CLEAR" || l.Msg != "TALLY cam1 CLEAR (reintento) → ✓ OK" {
		t.Fatalf("reintento: %+v", l)
	}
	tc.quiet(t, 300*time.Millisecond)
}

// Un 400 o un 401 no se arreglan reintentando: no hay reenvío.
func TestTallyNoResendOnClientError(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	drainEvents(e)

	tc.failNext(401)
	d.sink().TallySingle("C", "B")
	tc.quiet(t, 1500*time.Millisecond)
	if g := tc.got(); len(g) != 0 {
		t.Fatalf("hubo reenvío: %q", g)
	}
	if l, ok := findKey(drainEvents(e), "logTallyUnauthorized"); !ok || l.Params["label"] != "cam3 PROGRAM" {
		t.Fatalf("401: %+v", l)
	}
}

// Sin sala no sale nada (logNoRoom). Una clave con caracteres que no van en una cabecera tampoco
// (logBadApiKey), y la ventana se entera por el evento «tally».
func TestTallyNoRoomAndBadKey(t *testing.T) {
	tc := newFakeTallyComm(t)
	e := newTestEngine(t, tc.URL)
	drainEvents(e)
	e.mu.Lock()
	e.cfg.TallyRoom = "  "
	done := e.sendDirectLocked(1, "program")
	e.mu.Unlock()
	<-done
	if _, ok := findKey(drainEvents(e), "logNoRoom"); !ok {
		t.Fatal("falta logNoRoom")
	}

	e.mu.Lock()
	e.cfg.TallyRoom = "PRUEBA"
	e.cfg.TallyAPIKey = "tk_✗"
	done = e.sendCamerasLocked([]int{}, "program")
	e.mu.Unlock()
	<-done
	evs := drainEvents(e)
	if l, ok := findKey(evs, "logBadApiKey"); !ok || l.Type != "error" {
		t.Fatalf("falta logBadApiKey: %+v", l)
	}
	found := false
	for _, ev := range evs {
		if ev.Type == "tally" {
			var d map[string]any
			_ = json.Unmarshal(ev.Data.(json.RawMessage), &d)
			found = d["ok"] == false && d["error"] == "invalid_api_key_chars"
		}
	}
	if !found {
		t.Fatal("falta el evento tally con invalid_api_key_chars")
	}
	tc.quiet(t, 100*time.Millisecond)

	// Una lista vacía: en el registro traducido va «—» (el texto del motor dice «ninguna», como la 1.5).
	e.mu.Lock()
	e.cfg.TallyAPIKey = "tk_prueba"
	done = e.sendCamerasLocked([]int{}, "program")
	e.mu.Unlock()
	<-done
	tc.waitPosts(t, "program []")
	if l, ok := findKey(drainEvents(e), "logTallyOk"); !ok || l.Params["label"] != "— PROGRAM" || l.Msg != "TALLY ninguna PROGRAM → ✓ OK" {
		t.Fatalf("lista vacía: %+v", l)
	}
}

// Solo el sondeo del Cue avisa que el retorno está publicado (D-03).
func TestIFBPublishingOnlyOnCueState(t *testing.T) {
	var mu sync.Mutex
	bodies := map[string]map[string]any{}
	f, url := newFakeIFB(t)
	f.mu.Lock()
	f.onBody = func(path string, b map[string]any) {
		mu.Lock()
		bodies[path] = b
		mu.Unlock()
	}
	f.mu.Unlock()
	e := newTestEngine(t, url)
	f.on("/api/ifb/bridge-token", 200, returnBody(`["a"]`))
	f.on("/api/ifb/cue-bridge-token", 200, `{}`)
	f.on("/api/ifb/cue-state", 200, `{"active":false}`)
	e.IFBReturnGrant(false)
	e.IFBCueGrant()
	e.IFBCueLease()
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{"/api/ifb/bridge-token", "/api/ifb/cue-bridge-token", "/api/ifb/cue-state"} {
		b, ok := bodies[p]
		if !ok || b["room"] != "PRUEBA" {
			t.Fatalf("%s: %v", p, b)
		}
		_, has := b["publishing"]
		if want := p == "/api/ifb/cue-state"; has != want || (want && b["publishing"] != true) {
			t.Fatalf("%s: publishing=%v", p, b["publishing"])
		}
	}
}

// C1-4: cambiar el mapeo de la escena que está al aire la mueve en el acto, y el corte siguiente apaga
// la cámara nueva (en la 1.5 apagaba la vieja y la nueva quedaba en rojo).
func TestObsRemapLiveScene(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")

	tc.reset()
	if err := e.SetMapping("Cam 1", 4); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program [4]")
	if st := e.Status(); !intsEqual(st["pgmCams"].([]int), []int{4}) {
		t.Fatalf("PGM: %v", st["pgmCams"])
	}

	tc.reset()
	sw.SetProgram("Cam 3")
	tc.waitPosts(t, "program 3")
}

// CFG-03: guardar no borra lo que el motor no usa (la opción escondida logCommands, lo que escriba
// otra versión). ifbUrl se descarta, como en la 1.5.
func TestConfigKeepsUnknownKeys(t *testing.T) {
	tc := newFakeTallyComm(t)
	e0 := newTestEngine(t, tc.URL)
	path := e0.path
	e0.Shutdown("test")
	file := `{
  "config": {"switcher": "vmix", "vmixHost": "10.0.0.5", "tallyRoom": "SALA", "logCommands": true,
             "ifbUrl": "https://otro.example", "futuro": {"a": [1, 2]}},
  "mapping": {"Input 1": 1},
  "history": {},
  "ventana": {"x": 10}
}`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(path, "test")
	t.Cleanup(func() { e.Shutdown("test") })
	if err := e.SetMapping("Input 2", 2); err != nil { // guarda
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Config  map[string]json.RawMessage `json:"config"`
		Mapping map[string]int             `json:"mapping"`
		Ventana map[string]int             `json:"ventana"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	compact := func(r json.RawMessage) string {
		var buf bytes.Buffer
		_ = json.Compact(&buf, r)
		return buf.String()
	}
	if compact(got.Config["logCommands"]) != "true" || compact(got.Config["futuro"]) != `{"a":[1,2]}` {
		t.Fatalf("config: %s", b)
	}
	if _, ok := got.Config["ifbUrl"]; ok {
		t.Fatalf("ifbUrl sigue: %s", b)
	}
	if string(got.Config["vmixHost"]) != `"10.0.0.5"` || got.Mapping["Input 1"] != 1 || got.Mapping["Input 2"] != 2 || got.Ventana["x"] != 10 {
		t.Fatalf("archivo: %s", b)
	}
	// Se vuelve a leer igual (otra vuelta no pierde ni duplica nada).
	e.Shutdown("test")
	e2 := New(path, "test")
	t.Cleanup(func() { e2.Shutdown("test") })
	if err := e2.SetMapping("Input 3", 3); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(path)
	if strings.Count(string(b2), "logCommands") != 1 || strings.Count(string(b2), "ventana") != 1 || !strings.Contains(string(b2), `"Input 3": 3`) {
		t.Fatalf("segunda vuelta: %s", b2)
	}
}

// Sin claves de más, el archivo sale igual que antes (el formato de la 1.5).
func TestConfigFormatUnchanged(t *testing.T) {
	dir := t.TempDir()
	s := saved{Config: DefaultConfig(), Mapping: map[string]int{"A": 1}, History: map[string][]string{"obs": {"1.2.3.4"}}}
	p := filepath.Join(dir, "c.json")
	if err := s.save(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := s
	want, _ := json.MarshalIndent(out, "", "  ")
	if string(b) != string(want) {
		t.Fatalf("formato:\n%s\nesperaba:\n%s", b, want)
	}
}
