package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

func newTricasterSim(t *testing.T, inputs int) *sim.Tricaster {
	t.Helper()
	s, err := sim.NewTricaster(inputs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func tricasterConfig(e *Engine, sw *sim.Tricaster, inputs int) Config {
	c := e.testConfig()
	c.Switcher = "tricaster"
	c.TricasterHost = "127.0.0.1"
	c.TricasterPort = flexInt(sw.Port)
	c.TricasterInputs = flexInt(inputs)
	return c
}

func connectTricaster(t *testing.T, e *Engine, sw *sim.Tricaster, inputs int) {
	t.Helper()
	if err := e.Connect(tricasterConfig(e, sw, inputs)); err != nil {
		t.Fatal(err)
	}
}

// Conectar: saluda, arma la lista, mapea solo, lee el tally (diccionario `tally`) y abre el WebSocket
// de avisos. Cada aviso trae el estado nuevo; varias entradas pueden estar al aire.
func TestTricasterConnectAndTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, []int{2})
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectTricaster(t, e, sw, 8)

	target := fmt.Sprintf("127.0.0.1:%d", sw.Port)
	triRolCheckLog(t, logs.wait(t, "Conectando a TriCaster en "+target+" (8 entradas)…"), "info", "logConnecting",
		map[string]any{"name": "TriCaster", "target": target})
	triRolCheckLog(t, logs.wait(t, "TriCaster 8-2 ✓"), "success", "logTricasterVersion", map[string]any{"version": "8-2"})
	triRolCheckLog(t, logs.wait(t, "Auto-mapeados 8 inputs → cámaras"), "success", "logAutoMapped", map[string]any{"n": 8})
	triRolCheckLog(t, logs.wait(t, "TriCaster change_notifications WS conectado ✓"), "success", "logTricasterWsUp", nil)

	scenes := e.Status()["scenes"].([]Scene)
	if len(scenes) != 8 || scenes[0] != (Scene{"input_1", "Input 1"}) {
		t.Fatalf("entradas: %v", scenes)
	}
	if m := e.mappingCopy(); m["input_1"] != 1 || m["input_8"] != 8 {
		t.Fatalf("mapeo: %v", m)
	}
	tc.waitPosts(t, "program [1]", "preview [2]")
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })

	tc.reset()
	sw.SetTally([]int{2}, []int{3})
	tc.waitPosts(t, "program [2]", "preview [3]")
	tc.reset()
	sw.SetTally([]int{1, 3}, []int{2}) // PiP: dos al aire
	tc.waitPosts(t, "program [1 3]", "preview [2]")
	tc.reset()
	sw.SetTally([]int{1, 3}, nil) // PVW a un DDR: se apaga la que estaba en verde
	tc.waitPosts(t, "program [1 3]", "clear [2]")
	if n := sw.Requests("shortcut_states"); n != 0 {
		t.Fatalf("leyó shortcut_states con el diccionario tally andando: %d", n)
	}

	// DESCONECTAR: un solo clear, el WebSocket se cierra y no se lee más.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1 3]")
	waitFor(t, "WebSocket cerrado", func() bool { return sw.WSClients() == 0 })
	before := sw.Requests("tally")
	sw.SetTally([]int{4}, nil)
	tc.quiet(t, 200*time.Millisecond)
	if after := sw.Requests("tally"); after != before {
		t.Fatalf("siguió leyendo después de desconectar: %d", after-before)
	}
}

// Firmware sin el diccionario `tally` (404): pasa a shortcut_states y, nuevo en la 2.0, vuelve a leer
// en el acto (sin esperar un aviso). De program_tally se toman todas las INPUTn, sin repetidas.
func TestTricasterShortcutStates(t *testing.T) {
	t.Cleanup(tricasterKeepalive.set(time.Hour)) // que solo lea por el cambio de diccionario
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetDict(sim.DictMissing)
	sw.SetShortcut("INPUT2|DDR1|BFR3|input1|INPUT2|ME1", "VIRTUAL1|INPUT10")
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectTricaster(t, e, sw, 8)
	triRolCheckLog(t, logs.wait(t, "TriCaster: sin diccionario `tally` — usando shortcut_states"), "warn", "logTricasterNoTally", nil)
	// INPUT10 no tiene cámara: el PVW queda vacío y no hay nada que apagar.
	tc.waitPosts(t, "program [1 2]")
	if sw.Requests("tally") != 1 {
		t.Fatalf("lecturas de tally: %d", sw.Requests("tally"))
	}
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })
	// Los avisos siguen funcionando con shortcut_states.
	tc.reset()
	sw.SetTally([]int{3}, []int{4})
	tc.waitPosts(t, "program [3]", "preview [4]")
}

// El diccionario `tally` contesta sin columnas: también pasa a shortcut_states y vuelve a leer.
func TestTricasterTallyNoColumns(t *testing.T) {
	t.Cleanup(tricasterKeepalive.set(time.Hour))
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetDict(sim.DictNoColumns)
	sw.SetTallyQuiet([]int{5}, []int{6})
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectTricaster(t, e, sw, 8)
	logs.wait(t, "TriCaster: el diccionario `tally` no trae columnas — usando shortcut_states")
	tc.waitPosts(t, "program [5]", "preview [6]")
}

// Nuevo en la 2.0: un aviso que nombra `tally` (y no shortcut_states) también dispara la lectura.
func TestTricasterNotifyTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetNotify("tally")
	sw.SetTallyQuiet([]int{1}, nil)
	e := newTestEngine(t, tc.URL)
	connectTricaster(t, e, sw, 8)
	tc.waitPosts(t, "program [1]")
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })
	tc.reset()
	sw.SetTally([]int{2}, nil)
	tc.waitPosts(t, "program [2]")
}

// El WebSocket se cae: sondeo de respaldo (como la 1.5) y, nuevo en la 2.0, se vuelve a abrir; al
// volver, el sondeo de respaldo para.
func TestTricasterWebSocketFallbackAndReopen(t *testing.T) {
	t.Cleanup(tricasterFallback.set(30 * time.Millisecond))
	t.Cleanup(tricasterWsRetry.set(150 * time.Millisecond))
	t.Cleanup(tricasterKeepalive.set(time.Hour))
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, []int{2})
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectTricaster(t, e, sw, 8)
	tc.waitPosts(t, "program [1]", "preview [2]")
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })

	sw.SetNoWS(true)
	sw.DropWS()
	triRolCheckLog(t, logs.wait(t, "TriCaster WS cerrado — fallback a polling"), "warn", "logTricasterWsDown", nil)
	// Sin avisos: el cambio llega por el sondeo.
	tc.reset()
	sw.SetTallyQuiet([]int{2}, []int{3})
	tc.waitPosts(t, "program [2]", "preview [3]")
	// Los reintentos que fallan igual no repiten la línea del error.
	waitFor(t, "reintentos", func() bool { return sw.Requests("ws") >= 4 })
	if n := logs.count("TriCaster WS cerrado — fallback a polling"); n != 1 {
		t.Fatalf("«cerrado» %d veces", n)
	}

	sw.SetNoWS(false)
	waitFor(t, "WebSocket abierto de nuevo", func() bool { return sw.WSClients() == 1 })
	waitFor(t, "línea de reapertura", func() bool {
		return logs.count("TriCaster change_notifications WS conectado ✓") == 2
	})
	time.Sleep(50 * time.Millisecond)
	reads := sw.Requests("tally")
	time.Sleep(200 * time.Millisecond)
	if n := sw.Requests("tally") - reads; n > 0 {
		t.Fatalf("el sondeo de respaldo siguió con el WebSocket abierto: %d lecturas", n)
	}
	tc.reset()
	sw.SetTally([]int{4}, nil)
	tc.waitPosts(t, "program [4]", "clear [3]")
}

// Nuevo en la 2.0: el equipo deja de contestar con el WebSocket medio abierto. El latido lee el tally,
// cada lectura vence a los 2 s («timeout», en la 1.5 quedaba colgada) y a las 5 seguidas se apaga el
// tally y se reconecta.
func TestTricasterKeepaliveAndTimeout(t *testing.T) {
	t.Cleanup(tricasterReadWait.set(50 * time.Millisecond))
	t.Cleanup(tricasterKeepalive.set(30 * time.Millisecond))
	t.Cleanup(tricasterHello.set(100 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, []int{2})
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectTricaster(t, e, sw, 8)
	tc.waitPosts(t, "program [1]", "preview [2]")
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })

	tc.reset()
	sw.SetHang(true)
	tc.waitPosts(t, "clear [1 2]")
	triRolCheckLog(t, logs.wait(t, "TriCaster: timeout — desconectando"), "warn", "logTricasterFail",
		map[string]any{"reason": "timeout"})
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	waitFor(t, "WebSocket viejo cerrado", func() bool { return sw.WSClients() == 0 })
	logs.wait(t, "Reconexión fallida: TriCaster: timeout")

	sw.SetHang(false)
	waitFor(t, "reconectado", e.IsConnected)
	tc.waitPosts(t, "clear [1 2]", "program [1]", "preview [2]")
}

// Errores HTTP del diccionario: `tally` con error pasa a shortcut_states; shortcut_states con error
// suma fallas y a las 5 se da por perdida («HTTP 500»).
func TestTricasterHTTPErrors(t *testing.T) {
	t.Cleanup(tricasterKeepalive.set(20 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, nil)
	e := newTestEngine(t, tc.URL)
	e.mu.Lock()
	e.reconnectBase = 600 * time.Millisecond // tiempo para arreglar el equipo antes de que reconecte
	e.mu.Unlock()
	logs := &triRolLogs{e: e}
	connectTricaster(t, e, sw, 8)
	tc.waitPosts(t, "program [1]")
	tc.reset()
	sw.SetDictStatus(500)
	logs.wait(t, "TriCaster: sin diccionario `tally` — usando shortcut_states")
	triRolCheckLog(t, logs.wait(t, "TriCaster: HTTP 500 — desconectando"), "warn", "logTricasterFail",
		map[string]any{"reason": "HTTP 500"})
	tc.waitPosts(t, "clear [1]")
	// Al reconectar vuelve a probar `tally`.
	sw.SetDictStatus(0)
	waitFor(t, "reconectado", e.IsConnected)
	tc.waitPosts(t, "clear [1]", "program [1]")
	if n := logs.count("TriCaster: sin diccionario `tally` — usando shortcut_states"); n != 1 {
		t.Fatalf("cambió de diccionario %d veces", n)
	}
}

// Nuevo en la 2.0: las lecturas no se superponen. Una ráfaga de avisos hace una lectura a la vez y la
// última ve el estado final.
func TestTricasterReadsDoNotOverlap(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, nil)
	e := newTestEngine(t, tc.URL)
	connectTricaster(t, e, sw, 8)
	tc.waitPosts(t, "program [1]")
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })
	sw.SetDelay(100 * time.Millisecond)
	tc.reset()
	for _, c := range []int{2, 3, 4, 5, 6} {
		sw.SetTally([]int{c}, nil)
	}
	tc.waitPosts(t, "program [6]")
	tc.quiet(t, 300*time.Millisecond)
	if m := sw.MaxReadsInFlight(); m != 1 {
		t.Fatalf("%d lecturas a la vez", m)
	}
}

// DESCONECTAR con una lectura en vuelo: su resultado no llega a TallyComm.
func TestTricasterDisconnectDuringRead(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, nil)
	e := newTestEngine(t, tc.URL)
	connectTricaster(t, e, sw, 8)
	tc.waitPosts(t, "program [1]")
	waitFor(t, "WebSocket abierto", func() bool { return sw.WSClients() == 1 })
	sw.SetDelay(150 * time.Millisecond)
	before := sw.Requests("tally")
	sw.SetTally([]int{2}, nil)
	waitFor(t, "lectura en vuelo", func() bool { return sw.Requests("tally") > before })
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1]")
	tc.quiet(t, 300*time.Millisecond)
}

// Saludo: contraseña de LivePanel (401/403), firmware sin /v1/version (404 se acepta) y otros códigos.
func TestTricasterHello(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}

	sw.SetVersion(401, "")
	err := e.Connect(tricasterConfig(e, sw, 8))
	want := "TriCaster: LivePanel password está habilitado. Deshabilítalo en Admin Tools."
	if err == nil || err.Error() != want {
		t.Fatalf("error: %v", err)
	}
	if st := e.Status(); st["error"] != want {
		t.Fatalf("estado: %v", st["error"])
	}
	r := e.Probe("tricaster", "127.0.0.1", sw.Port, nil)
	if r.OK || r.Error != "LivePanel password está habilitado. Deshabilítalo en Admin Tools." {
		t.Fatalf("prueba: %+v", r)
	}
	sw.SetVersion(403, "")
	if err := e.Connect(tricasterConfig(e, sw, 8)); err == nil || err.Error() != want {
		t.Fatalf("error 403: %v", err)
	}
	sw.SetVersion(500, "")
	if err := e.Connect(tricasterConfig(e, sw, 8)); err == nil || err.Error() != "TriCaster: HTTP 500" {
		t.Fatalf("error 500: %v", err)
	}

	sw.SetVersion(404, "")
	connectTricaster(t, e, sw, 8)
	logs.wait(t, "TriCaster v1 API ✓")
	e.Disconnect()

	// /v1/version anidado (como lo espera BUSCAR): la línea es la de la 1.5 (el cuerpo recortado a 80
	// caracteres) y el equipo para PROBAR sale de <product_name>.
	body := "<version><product_name>TriCaster TC1</product_name><product_version>8-2-1</product_version></version>"
	sw.SetVersion(200, body)
	r = e.Probe("tricaster", "127.0.0.1", sw.Port, nil)
	if !r.OK || r.Device != "TriCaster TC1" || r.Sources != 8 {
		t.Fatalf("prueba: %+v", r)
	}
	logs.wait(t, "TriCaster "+body[:80]+" ✓")
}

// PROBAR: dice el equipo y las entradas, no queda conectado, no manda tally, cierra el WebSocket y no
// sigue leyendo. La dirección y el puerto probados no quedan en la configuración.
func TestTricasterProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.SetTallyQuiet([]int{1}, []int{2})
	e := newTestEngine(t, tc.URL)
	r := e.Probe("tricaster", "127.0.0.1", sw.Port, nil)
	if !r.OK || r.Device != "TriCaster" || r.Sources != 8 {
		t.Fatalf("prueba: %+v", r)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
	waitFor(t, "WebSocket cerrado", func() bool { return sw.WSClients() == 0 })
	before := sw.Requests("tally")
	sw.SetTally([]int{3}, nil)
	tc.quiet(t, 250*time.Millisecond)
	if len(tc.got()) != 0 {
		t.Fatalf("la prueba mandó tally: %v", tc.got())
	}
	if after := sw.Requests("tally"); after != before {
		t.Fatalf("siguió leyendo después de la prueba: %d", after-before)
	}
	if c := e.testConfig(); c.Switcher != "obs" || c.TricasterHost != "192.168.1.10" || c.TricasterPort != 80 {
		t.Fatalf("la prueba cambió la configuración: %s %s %d", c.Switcher, c.TricasterHost, c.TricasterPort)
	}
}

// Nada escucha: el error vuelve con «TriCaster: » delante y no queda nada conectado.
func TestTricasterConnectRefused(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 8)
	sw.Close()
	e := newTestEngine(t, tc.URL)
	err := e.Connect(tricasterConfig(e, sw, 8))
	if err == nil || !strings.HasPrefix(err.Error(), "TriCaster: ") || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("conectado sin switcher")
	}
}

// La cantidad de entradas se acota a 1–16; una INPUTn más allá de la lista se acepta igual (sin
// cámara, no sale nada para ella).
func TestTricasterInputsRange(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newTricasterSim(t, 16)
	sw.SetTallyQuiet([]int{2}, nil)
	e := newTestEngine(t, tc.URL)
	connectTricaster(t, e, sw, 40)
	if scenes := e.Status()["scenes"].([]Scene); len(scenes) != 16 {
		t.Fatalf("entradas: %d", len(scenes))
	}
	tc.waitPosts(t, "program [2]")
	if m := e.mappingCopy(); m["input_8"] != 8 || m["input_9"] != 0 {
		t.Fatalf("mapeo: %v", m)
	}
}

// Las dos formas del XML, con las mismas reglas que la 1.5.
func TestTricasterParsers(t *testing.T) {
	pgm, pvw := parseTricasterTally(`<shortcut_states>
<shortcut_state name="preview_tally" value="INPUT4" type="" sender=""/>
<shortcut_state NAME="Program_Tally"  value="BFR1|INPUT3|input1|INPUT3|INPUT0|DDR2|INPUT 5| INPUT6" />
</shortcut_states>`)
	if !reflect.DeepEqual(pgm, []int{1, 3}) || !reflect.DeepEqual(pvw, []int{4}) {
		t.Fatalf("shortcut_states: %v %v", pgm, pvw)
	}
	// Nuevo en la 2.0: value antes de name, u otro atributo en el medio.
	pgm, pvw = parseTricasterTally(`<shortcut_states>
<shortcut_state value="INPUT2|INPUT5" name="program_tally"/>
<shortcut_state name="preview_tally" type="" value="INPUT7"/>
<shortcut_state name="program_tally_extra" value="INPUT8"/>
</shortcut_states>`)
	if !reflect.DeepEqual(pgm, []int{2, 5}) || !reflect.DeepEqual(pvw, []int{7}) {
		t.Fatalf("otro orden: %v %v", pgm, pvw)
	}
	pgm, pvw = parseTricasterTally(`<shortcut_states/>`)
	if len(pgm) != 0 || len(pvw) != 0 || pgm == nil {
		t.Fatalf("sin valores: %v %v", pgm, pvw)
	}

	pgm, pvw, ok := parseTricasterTallyDict(`<tally>
<column on_prev="1" name="INPUT2" on_pgm="0"/>
<COLUMN name="input7" ON_PGM="true" on_prev="false">
<column name="INPUT3" on_pgm="True" on_prev="0"/>
<column name="DDR1" on_pgm="1"/>
<column name="INPUT12" on_pgm="1" on_prev="1"/>
<columns name="INPUT9" on_pgm="1"/>
</tally>`)
	// «True» no vale (la 1.5 compara exacto); INPUT12 se acepta aunque no esté en la lista; DDR1 y la
	// etiqueta <columns> no cuentan.
	if !ok || !reflect.DeepEqual(pgm, []int{7, 12}) || !reflect.DeepEqual(pvw, []int{2, 12}) {
		t.Fatalf("tally: %v %v %v", pgm, pvw, ok)
	}
	// Columnas sin nada al aire: la 1.5 lo toma como «no es este formato».
	if _, _, ok := parseTricasterTallyDict(`<tally><column name="INPUT1" on_pgm="false" on_prev="false"/></tally>`); ok {
		t.Fatal("sin nada al aire debería pasar a shortcut_states")
	}
}
