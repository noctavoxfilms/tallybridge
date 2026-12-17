package core

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

func newObsSim(t *testing.T) *sim.OBS {
	t.Helper()
	s, err := sim.NewOBS()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func obsConfig(e *Engine, sw *sim.OBS, password string) Config {
	c := e.testConfig()
	c.Switcher = "obs"
	c.ObsHost = "127.0.0.1"
	c.ObsPort = flexInt(sw.Port)
	c.ObsPassword = password
	return c
}

// obsMapCams mapea «Cam 1», «Cam 2» y «Cam 3» a sus cámaras (OBS no se mapea solo).
func obsMapCams(e *Engine) {
	for i, n := range []string{"Cam 1", "Cam 2", "Cam 3"} {
		e.SetMapping(n, i+1)
	}
}

// ovLogs: las líneas del registro entre los eventos, con su clave y sus parámetros.
func ovLogs(evs []Event) []LogEntry {
	var out []LogEntry
	for _, ev := range evs {
		if ev.Type != "log" {
			continue
		}
		var l LogEntry
		_ = json.Unmarshal(ev.Data.(json.RawMessage), &l)
		out = append(out, l)
	}
	return out
}

// ovFindLog busca la línea con ese texto y falla si no está.
func ovFindLog(t *testing.T, logs []LogEntry, msg string) LogEntry {
	t.Helper()
	for _, l := range logs {
		if l.Msg == msg {
			return l
		}
	}
	var all []string
	for _, l := range logs {
		all = append(all, l.Msg)
	}
	t.Fatalf("falta la línea %q en el registro:\n  %s", msg, strings.Join(all, "\n  "))
	return LogEntry{}
}

func ovSceneKeys(e *Engine) []string {
	var out []string
	for _, s := range e.Status()["scenes"].([]Scene) {
		out = append(out, s.Key+"="+s.Name)
	}
	return out
}

// Conectar con contraseña: la lista de escenas en el orden de OBS, el tally inicial, cortes, modo
// estudio y DESCONECTAR.
func TestObsConnectAndTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	sw.Password = "secreta"
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	drainEvents(e)
	if err := e.Connect(obsConfig(e, sw, "secreta")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")

	// La lista en el orden de la ventana de OBS, con el nombre como clave. OBS no se mapea solo.
	if got := strings.Join(ovSceneKeys(e), ","); got != "Cam 1=Cam 1,Cam 2=Cam 2,Cam 3=Cam 3,Wide=Wide" {
		t.Fatalf("escenas: %s", got)
	}
	if m := e.mappingCopy(); len(m) != 3 || m["Wide"] != 0 {
		t.Fatalf("mapeo: %v", m)
	}
	st := e.Status()
	if st["obsVersion"] != "30.2.3" || st["device"] != "OBS Studio 30.2.3" {
		t.Fatalf("versión: %v / %v", st["obsVersion"], st["device"])
	}
	if !intsEqual(st["pgmCams"].([]int), []int{1}) || !intsEqual(st["pvwCams"].([]int), []int{2}) {
		t.Fatalf("buses: %v %v", st["pgmCams"], st["pvwCams"])
	}
	logs := ovLogs(drainEvents(e))
	target := "ws://127.0.0.1:" + strconv.Itoa(sw.Port)
	l := ovFindLog(t, logs, "Conectando a OBS en "+target+"…")
	if l.Key != "logConnecting" || l.Params["name"] != "OBS" || l.Params["target"] != target {
		t.Fatalf("línea de conexión: %+v", l)
	}
	if l := ovFindLog(t, logs, "OBS WebSocket v5.5.2 detectado"); l.Key != "logObsDetected" || l.Params["version"] != "5.5.2" {
		t.Fatalf("versión: %+v", l)
	}
	if l := ovFindLog(t, logs, "Conectado a OBS ✓"); l.Key != "logConnected" || l.Params["name"] != "OBS" {
		t.Fatalf("conectado: %+v", l)
	}
	if l := ovFindLog(t, logs, "4 escenas detectadas"); l.Key != "logScenes" || l.Params["n"] != float64(4) {
		t.Fatalf("escenas: %+v", l)
	}
	// Escenas e interfaz (para el modo estudio).
	if s := sw.Subscriptions(); len(s) != 1 || s[0] != 4|1024 {
		t.Fatalf("suscripción: %v", s)
	}

	// Un corte: la cámara que salió se apaga y el preview se vuelve a mandar (como la 1.5).
	tc.reset()
	sw.SetProgram("Cam 3")
	tc.waitPosts(t, "clear 1", "program 3", "preview 2")

	// El preview pasa a una escena sin cámara.
	tc.reset()
	sw.SetPreview("Wide")
	tc.waitPosts(t, "clear 2", "program 3")

	// Transición que intercambia program y preview y solo avisa el program: el preview nuevo se lee a
	// los 120 ms.
	tc.reset()
	sw.CutSwap()
	tc.waitPosts(t, "clear 3", "preview 3")

	// DESCONECTAR apaga lo que está encendido, en un solo pedido, y corta.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [3]")
	waitFor(t, "OBS sin clientes", func() bool { return sw.Clients() == 0 })
	if e.IsConnected() {
		t.Fatal("sigue conectado")
	}
}

func intsEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// El tally del arranque pasa por la ruta normal: queda anotado (DESCONECTAR lo apaga) y no manda una
// cámara mayor que 8. En la 1.5 salía directo y quedaba en rojo.
func TestObsInitialTallyIsTracked(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	e := newTestEngine(t, tc.URL)
	e.SetMapping("Cam 1", 1)
	e.SetMapping("Cam 2", 9) // TallyComm rechaza el pedido entero con una cámara mayor que 8
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1")
	tc.quiet(t, 200*time.Millisecond)
	if !intsEqual(e.Status()["pgmCams"].([]int), []int{1}) {
		t.Fatalf("pgmCams: %v", e.Status()["pgmCams"])
	}
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1]")
}

// Sin contraseña, y con la contraseña equivocada (OBS cierra con 4009).
func TestObsPassword(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	sw.Password = "secreta"
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err == nil || err.Error() != "OBS requiere contraseña" {
		t.Fatalf("sin contraseña: %v", err)
	}
	err := e.Connect(obsConfig(e, sw, "mala"))
	if err == nil || err.Error() != "Contraseña de OBS incorrecta" {
		t.Fatalf("contraseña mala: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("conectado con la contraseña mala")
	}
	if st := e.Status(); st["error"] != "Contraseña de OBS incorrecta" {
		t.Fatalf("error en el estado: %v", st["error"])
	}
	if len(tc.got()) != 0 {
		t.Fatalf("mandó tally: %v", tc.got())
	}
}

// OBS acepta la conexión pero no saluda, o no confirma la identificación: 5 s y error.
func TestObsHandshakeTimeout(t *testing.T) {
	t.Cleanup(obsHandshakeTimeout.set(200 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	sw.NoHello = true
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(obsConfig(e, sw, "")); err == nil || err.Error() != "Timeout al conectar a OBS (5s)" {
		t.Fatalf("sin saludo: %v", err)
	}
	// Nuevo en la 2.0: el límite sigue hasta la identificación (en la 1.5 quedaba colgado).
	sw.Update(func(o *sim.OBS) { o.NoHello, o.NoIdent = false, true })
	start := time.Now()
	if err := e.Connect(obsConfig(e, sw, "")); err == nil || err.Error() != "Timeout al conectar a OBS (5s)" {
		t.Fatalf("sin identificación: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("tardó demasiado")
	}
}

// Modo estudio: sin él no hay preview; al prenderlo se lee el preview; al apagarlo se apaga el verde.
func TestObsStudioMode(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	sw.Studio = false
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1")

	// Al prender el modo estudio OBS pone el program en el preview (la misma cámara: nada en verde).
	tc.reset()
	sw.SetStudio(true)
	tc.waitPosts(t, "program 1")
	tc.reset()
	sw.SetPreview("Cam 2")
	tc.waitPosts(t, "program 1", "preview 2")

	// Al apagarlo el preview desaparece: la cámara 2 se apaga (en la 1.5 quedaba en verde).
	tc.reset()
	sw.SetStudio(false)
	tc.waitPosts(t, "clear 2", "program 1")
	if st := e.Status(); st["pvwScene"] != nil {
		t.Fatalf("preview: %v", st["pvwScene"])
	}
}

// Un corte que llega mientras se lee el estado inicial se aplica después, en orden. En la 1.5 la
// lectura (más vieja) podía pisarlo.
func TestObsEventDuringInitialState(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	var once sync.Once
	sw.Hook = func(req string) {
		if req == "GetCurrentPreviewScene" {
			// El corte sale antes de la respuesta, y la respuesta tarda un poco.
			once.Do(func() { sw.SetProgram("Cam 3"); time.Sleep(100 * time.Millisecond) })
		}
	}
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2", "clear 1", "program 3", "preview 2")
	if st := e.Status(); st["pgmScene"] != "Cam 3" {
		t.Fatalf("program: %v", st["pgmScene"])
	}
}

// Lista nueva y escena renombrada: se relee la lista; si la escena tenía cámara, se avisa.
func TestObsSceneListAndRename(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	drainEvents(e)

	sw.SetScenes([]string{"Cam 1", "Cam 2", "Cam 3", "Cam 4", "Wide"})
	waitFor(t, "lista nueva", func() bool { return len(ovSceneKeys(e)) == 5 })
	if got := strings.Join(ovSceneKeys(e), ","); got != "Cam 1=Cam 1,Cam 2=Cam 2,Cam 3=Cam 3,Cam 4=Cam 4,Wide=Wide" {
		t.Fatalf("escenas: %s", got)
	}
	time.Sleep(50 * time.Millisecond)
	l := ovFindLog(t, ovLogs(drainEvents(e)), "Lista de escenas actualizada (5)")
	if l.Key != "logScenesUpdated" || l.Params["n"] != float64(5) {
		t.Fatalf("línea: %+v", l)
	}

	sw.RenameScene("Cam 2", "Cámara 2")
	waitFor(t, "nombre nuevo", func() bool { return strings.Contains(strings.Join(ovSceneKeys(e), ","), "Cámara 2=Cámara 2") })
	time.Sleep(50 * time.Millisecond)
	l = ovFindLog(t, ovLogs(drainEvents(e)),
		"OBS: la escena «Cam 2» (cámara 2) ahora se llama «Cámara 2»: hay que volver a asignarle la cámara")
	if l.Key != "logObsSceneRenamed" || l.Params["old"] != "Cam 2" || l.Params["new"] != "Cámara 2" || l.Params["cam"] != float64(2) {
		t.Fatalf("línea: %+v", l)
	}
	// Renombrar no cambia el tally: la cámara 2 sigue en preview hasta el próximo cambio.
	tc.quiet(t, 200*time.Millisecond)
	if len(tc.got()) != 2 {
		t.Fatalf("pedidos de más: %v", tc.got())
	}
}

// OBS se cae: el tally se apaga y el motor reconecta solo y vuelve a mandar el estado.
func TestObsLostAndReconnect(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	drainEvents(e)
	tc.reset()
	sw.Drop()
	tc.waitPosts(t, "clear [1 2]", "program 1", "preview 2")
	waitFor(t, "reconectado", e.IsConnected)
	l := ovFindLog(t, ovLogs(drainEvents(e)), "OBS desconectado")
	if l.Key != "logDisconnected" || l.Params["name"] != "OBS" {
		t.Fatalf("línea: %+v", l)
	}
}

// Conexión medio abierta: OBS deja de contestar (ni los ping). A los 15 s (acá, 250 ms) se da por
// perdida, se apaga el tally y se reconecta cuando vuelve.
func TestObsKeepalive(t *testing.T) {
	t.Cleanup(obsKeepalive.set(50 * time.Millisecond))
	t.Cleanup(obsRxTimeout.set(250 * time.Millisecond))
	t.Cleanup(obsHandshakeTimeout.set(300 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	// Con OBS contestando los ping, el silencio no corta nada.
	time.Sleep(500 * time.Millisecond)
	if !e.IsConnected() {
		t.Fatal("se cortó con OBS vivo")
	}
	drainEvents(e)
	tc.reset()
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1 2]")
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	l := ovFindLog(t, ovLogs(drainEvents(e)), "OBS: sin respuesta por 15s — reconectando")
	if l.Key != "logNoAnswer" || l.Params["name"] != "OBS" || l.Params["secs"] != float64(15) {
		t.Fatalf("línea: %+v", l)
	}
	sw.SetSilent(false)
	waitFor(t, "reconectado", e.IsConnected)
	tc.waitPosts(t, "clear [1 2]", "program 1", "preview 2")
}

// Al cortar, un pedido que esperaba respuesta termina en el acto (en la 1.5 esperaba sus 5 s).
func TestObsPendingClearedOnClose(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(obsConfig(e, sw, "")); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	d, _ := e.drv.(*obs)
	e.mu.Unlock()
	if d == nil {
		t.Fatal("no hay driver de OBS")
	}
	sw.SetSilent(true)
	done := make(chan error, 1)
	go func() {
		_, err := d.call("GetSceneList")
		done <- err
	}()
	waitFor(t, "pedido en espera", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return len(d.pending) == 1
	})
	start := time.Now()
	e.Disconnect()
	select {
	case err := <-done:
		if err == nil || err.Error() != "No conectado a OBS" {
			t.Fatalf("error: %v", err)
		}
		if time.Since(start) > time.Second {
			t.Fatal("tardó demasiado")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("el pedido quedó colgado")
	}
}

// PROBAR: dice qué es y cuántas escenas tiene, usa la contraseña escrita solo para la prueba, no queda
// conectado y no manda nada a TallyComm.
func TestObsProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	sw.Password = "secreta"
	e := newTestEngine(t, tc.URL)
	obsMapCams(e)
	pw := "secreta"
	r := e.Probe("obs", "127.0.0.1", sw.Port, &pw)
	if !r.OK || r.Device != "OBS Studio 30.2.3" || r.Sources != 4 {
		t.Fatalf("prueba: %+v", r)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
	tc.quiet(t, 300*time.Millisecond)
	if len(tc.got()) != 0 {
		t.Fatalf("la prueba mandó tally: %v", tc.got())
	}
	waitFor(t, "la prueba cierra la conexión", func() bool { return sw.Clients() == 0 })
	if c := e.testConfig(); c.Switcher != "obs" || c.ObsPort != 4455 || c.ObsPassword != "" {
		t.Fatalf("la prueba cambió la configuración: %s %d %q", c.Switcher, c.ObsPort, c.ObsPassword)
	}
	bad := "mala"
	if r := e.Probe("obs", "127.0.0.1", sw.Port, &bad); r.OK || r.Error != "Contraseña de OBS incorrecta" {
		t.Fatalf("prueba con la contraseña mala: %+v", r)
	}
}

// Nada escucha en el puerto: el error vuelve y no queda nada conectado.
func TestObsConnectRefused(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newObsSim(t)
	sw.Close()
	e := newTestEngine(t, tc.URL)
	err := e.Connect(obsConfig(e, sw, ""))
	// Con -race y pruebas en paralelo, otra prueba puede tomar ese puerto libre y contestar con
	// «reset by peer» en vez de «refused»: lo que importa es que falle y no quede conectado.
	if err == nil {
		t.Fatal("conectó sin OBS")
	}
	if e.IsConnected() {
		t.Fatal("conectado sin OBS")
	}
}

// AUTO-DETECTAR: la misma expresión que la ventana de la 1.5.
func TestObsAutoDetect(t *testing.T) {
	var scenes []Scene
	for _, n := range []string{"CAM 1", "Camera-2", "cámara #3", "CÁMARA_4", "Wide", "cam 9", "Cam 0",
		"PiP cam5 + cam6", "cam\u00a07", "Cam 007", "Escena"} {
		scenes = append(scenes, Scene{Key: n, Name: n})
	}
	got := ObsAutoDetect(scenes)
	want := map[string]int{"CAM 1": 1, "Camera-2": 2, "cámara #3": 3, "CÁMARA_4": 4, "PiP cam5 + cam6": 5,
		"cam\u00a07": 7, "Cam 007": 7}
	if len(got) != len(want) {
		t.Fatalf("detectadas: %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%q: %d, esperaba %d (%v)", k, got[k], v, got)
		}
	}
}
