package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

// ── Ayudas de las pruebas de Roland y TriCaster ─────────────────

// triRolLogs junta las líneas del registro del motor (los eventos se consumen al leerlos).
type triRolLogs struct {
	e   *Engine
	got []LogEntry
}

func (b *triRolLogs) pull() {
	for _, ev := range drainEvents(b.e) {
		if ev.Type != "log" {
			continue
		}
		var l LogEntry
		_ = json.Unmarshal(ev.Data.(json.RawMessage), &l)
		b.got = append(b.got, l)
	}
}

// wait espera una línea con este texto y la devuelve.
func (b *triRolLogs) wait(t *testing.T, msg string) LogEntry {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		b.pull()
		for _, l := range b.got {
			if l.Msg == msg {
				return l
			}
		}
		if time.Now().After(deadline) {
			var all []string
			for _, l := range b.got {
				all = append(all, l.Msg)
			}
			t.Fatalf("no apareció en el registro: %q\n  registro: %q", msg, all)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// count: cuántas líneas con este texto hay hasta ahora.
func (b *triRolLogs) count(msg string) int {
	b.pull()
	n := 0
	for _, l := range b.got {
		if l.Msg == msg {
			n++
		}
	}
	return n
}

// triRolCheckLog compara la clave y los parámetros de una línea (sin clave = sin parámetros).
func triRolCheckLog(t *testing.T, l LogEntry, typ, key string, params map[string]any) {
	t.Helper()
	if l.Type != typ || l.Key != key {
		t.Fatalf("línea %q: tipo %q clave %q; esperaba %q %q", l.Msg, l.Type, l.Key, typ, key)
	}
	if fmt.Sprint(l.Params) != fmt.Sprint(params) {
		t.Fatalf("línea %q: parámetros %v; esperaba %v", l.Msg, l.Params, params)
	}
}

// ── Roland ──────────────────────────────────────────────────────

func newRolandSim(t *testing.T, inputs int) *sim.Roland {
	t.Helper()
	s, err := sim.NewRoland(inputs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	t.Cleanup(rolandPoll.set(20 * time.Millisecond))
	return s
}

func rolandConfig(e *Engine, sw *sim.Roland, inputs int) Config {
	c := e.testConfig()
	c.Switcher = "roland"
	c.RolandHost = "127.0.0.1"
	c.RolandPort = flexInt(sw.Port)
	c.RolandInputs = flexInt(inputs)
	return c
}

func connectRoland(t *testing.T, e *Engine, sw *sim.Roland, inputs int) {
	t.Helper()
	if err := e.Connect(rolandConfig(e, sw, inputs)); err != nil {
		t.Fatal(err)
	}
}

// Conectar: saluda a la entrada 1, arma la lista, mapea solo y sigue el tally. Varias entradas pueden
// estar al aire a la vez. Cada cambio toca una sola entrada: así un ciclo ve el cambio entero o nada.
func TestRolandConnectAndTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 8)
	sw.Set(1, "onair")
	sw.Set(2, "selected")
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectRoland(t, e, sw, 8)

	target := fmt.Sprintf("127.0.0.1:%d", sw.Port)
	triRolCheckLog(t, logs.wait(t, "Conectando a Roland Smart Tally en "+target+" (8 entradas)…"), "info", "logConnecting",
		map[string]any{"name": "Roland Smart Tally", "target": target})
	triRolCheckLog(t, logs.wait(t, "Roland respondió input 1 → onair ✓"), "success", "logRolandAnswered",
		map[string]any{"state": "onair"})
	triRolCheckLog(t, logs.wait(t, "Auto-mapeados 8 inputs → cámaras"), "success", "logAutoMapped", map[string]any{"n": 8})

	st := e.Status()
	scenes := st["scenes"].([]Scene)
	if len(scenes) != 8 || scenes[0] != (Scene{"input_1", "Input 1"}) || scenes[7] != (Scene{"input_8", "Input 8"}) {
		t.Fatalf("entradas: %v", scenes)
	}
	m := e.mappingCopy()
	for i := 1; i <= 8; i++ {
		if m[fmt.Sprintf("input_%d", i)] != i {
			t.Fatalf("mapeo: %v", m)
		}
	}
	tc.waitPosts(t, "program [1]", "preview [2]")

	// La 2 también al aire (PinP o transición): las dos en rojo; el PVW queda vacío y no se apaga
	// nada, porque la que estaba en PVW pasó a PGM.
	tc.reset()
	sw.Set(2, "onair")
	tc.waitPosts(t, "program [1 2]")
	tc.reset()
	sw.Set(1, "unselected")
	tc.waitPosts(t, "program [2]")
	tc.reset()
	sw.Set(3, "selected")
	tc.waitPosts(t, "program [2]", "preview [3]")
	// PVW a nada (negro, barras): se apaga la que estaba en verde.
	tc.reset()
	sw.Set(3, "unselected")
	tc.waitPosts(t, "program [2]", "clear [3]")

	// DESCONECTAR apaga lo encendido en un solo pedido y después no llega nada más.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [2]")
	sw.Set(4, "onair")
	tc.quiet(t, 200*time.Millisecond)
	if e.IsConnected() {
		t.Fatal("sigue conectado")
	}
}

// DESCONECTAR con un ciclo en vuelo: el sondeo para, los pedidos en vuelo se cortan y su resultado no
// vuelve a encender nada (en la 1.5 sí).
func TestRolandDisconnectStopsPolling(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 4)
	sw.Set(1, "onair")
	sw.SetDelay(60 * time.Millisecond) // casi siempre hay un ciclo en vuelo
	e := newTestEngine(t, tc.URL)
	connectRoland(t, e, sw, 4)
	tc.waitPosts(t, "program [1]")
	time.Sleep(30 * time.Millisecond)
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1]")
	waitFor(t, "pedidos en vuelo cortados", func() bool { return sw.InFlight() == 0 })
	time.Sleep(50 * time.Millisecond) // un pedido que ya había salido puede llegar un poco después
	before := sw.Requests()
	tc.quiet(t, 250*time.Millisecond)
	if after := sw.Requests(); after != before {
		t.Fatalf("el sondeo siguió después de desconectar: %d pedidos más", after-before)
	}
}

// Nuevo en la 2.0: un ciclo a la vez. Con respuestas lentas, nunca hay más pedidos en vuelo que
// entradas (en la 1.5 se apilaban: un ciclo cada 250 ms con pedidos de hasta 1,5 s).
func TestRolandNoOverlap(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 4)
	t.Cleanup(rolandPoll.set(5 * time.Millisecond))
	sw.SetDelay(50 * time.Millisecond)
	e := newTestEngine(t, tc.URL)
	connectRoland(t, e, sw, 4)
	time.Sleep(400 * time.Millisecond)
	if m := sw.MaxInFlight(); m > 4 {
		t.Fatalf("ciclos superpuestos: %d pedidos a la vez con 4 entradas", m)
	}
	if n := sw.InputRequests(2); n < 4 {
		t.Fatalf("el sondeo no siguió: %d ciclos", n)
	}
}

// Nuevo en la 2.0: una entrada cuyo pedido falla conserva su último estado (en la 1.5 se apagaba ese
// ciclo: parpadeo). Si no contesta 5 ciclos seguidos, se toma como apagada.
func TestRolandInputFailsOneCycle(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 4)
	sw.Set(1, "onair")
	sw.Set(2, "selected")
	e := newTestEngine(t, tc.URL)
	connectRoland(t, e, sw, 4)
	tc.waitPosts(t, "program [1]", "preview [2]")

	tc.reset()
	before := sw.InputRequests(1)
	sw.Break(1, 2) // dos pedidos de la entrada 1 dan error
	waitFor(t, "los dos pedidos fallidos", func() bool { return sw.InputRequests(1) >= before+3 })
	tc.quiet(t, 100*time.Millisecond)
	if g := tc.got(); len(g) != 0 {
		t.Fatalf("una falla de un ciclo cambió el tally: %q", g)
	}

	// Sin respuesta de esa entrada por 5 ciclos seguidos: se apaga.
	sw.Break(1, -1)
	tc.waitPosts(t, "program []", "preview [2]")
	tc.reset()
	sw.Break(1, 0)
	tc.waitPosts(t, "program [1]", "preview [2]")
}

// El equipo deja de contestar: a los 5 ciclos sin ninguna respuesta se apaga el tally y se reconecta.
func TestRolandLostAndReconnect(t *testing.T) {
	t.Cleanup(rolandReqWait.set(60 * time.Millisecond))
	t.Cleanup(rolandHello.set(100 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 4)
	sw.Set(1, "onair")
	sw.Set(2, "selected")
	e := newTestEngine(t, tc.URL)
	logs := &triRolLogs{e: e}
	connectRoland(t, e, sw, 4)
	tc.waitPosts(t, "program [1]", "preview [2]")

	tc.reset()
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1 2]")
	triRolCheckLog(t, logs.wait(t, "Roland: 5 ciclos sin respuesta — desconectado"), "warn", "logRolandNoAnswer",
		map[string]any{"n": 5})
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	// Mientras no contesta, cada reintento falla por tiempo.
	logs.wait(t, "Reconexión fallida: Roland: timeout")

	sw.SetSilent(false)
	waitFor(t, "reconectado", e.IsConnected)
	tc.waitPosts(t, "clear [1 2]", "program [1]", "preview [2]")
}

// PROBAR: contesta, dice el equipo y las entradas, no queda conectado, no manda nada a TallyComm y
// el sondeo para.
func TestRolandProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 8)
	sw.Set(1, "onair")
	e := newTestEngine(t, tc.URL)
	r := e.Probe("roland", "127.0.0.1", sw.Port, nil)
	if !r.OK || r.Device != "Roland Smart Tally" || r.Sources != 8 {
		t.Fatalf("prueba: %+v", r)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
	waitFor(t, "pedidos en vuelo cortados", func() bool { return sw.InFlight() == 0 })
	time.Sleep(50 * time.Millisecond) // un pedido que ya había salido puede llegar un poco después
	before := sw.Requests()
	tc.quiet(t, 250*time.Millisecond)
	if len(tc.got()) != 0 {
		t.Fatalf("la prueba mandó tally: %v", tc.got())
	}
	if after := sw.Requests(); after != before {
		t.Fatalf("el sondeo siguió después de la prueba: %d pedidos más", after-before)
	}
	if c := e.testConfig(); c.Switcher != "obs" || c.RolandHost != "192.168.0.1" || c.RolandPort != 80 {
		t.Fatalf("la prueba cambió la configuración: %s %s %d", c.Switcher, c.RolandHost, c.RolandPort)
	}
}

// Nada escucha: CONECTAR falla con «Roland: <error>» (el texto del estado en la 1.5) y PROBAR con el
// error solo (el de la respuesta de la 1.5).
func TestRolandConnectRefused(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 8)
	sw.Close()
	e := newTestEngine(t, tc.URL)
	err := e.Connect(rolandConfig(e, sw, 8))
	if err == nil || !strings.HasPrefix(err.Error(), "Roland: ") || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("error: %v", err)
	}
	if st := e.Status(); st["error"] != err.Error() || st["connected"] != false {
		t.Fatalf("estado: %v %v", st["error"], st["connected"])
	}
	r := e.Probe("roland", "127.0.0.1", sw.Port, nil)
	if r.OK || strings.HasPrefix(r.Error, "Roland") || !strings.Contains(r.Error, "refused") {
		t.Fatalf("prueba: %+v", r)
	}
}

// El saludo a la entrada 1 da un código que no es 200: «HTTP <código>». También se pasa del tiempo.
func TestRolandHelloErrors(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 0) // sin entradas: /tally/1/status da 404
	e := newTestEngine(t, tc.URL)
	err := e.Connect(rolandConfig(e, sw, 8))
	if err == nil || err.Error() != "Roland: HTTP 404" {
		t.Fatalf("error: %v", err)
	}

	t.Cleanup(rolandHello.set(80 * time.Millisecond))
	sw2 := newRolandSim(t, 8)
	sw2.SetSilent(true)
	err = e.Connect(rolandConfig(e, sw2, 8))
	if err == nil || err.Error() != "Roland: timeout" || !errors.Is(err, errSwitcherTimeout) {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("conectado sin respuesta")
	}
}

// La cantidad de entradas se acota a 1–20, como en la 1.5. El motor auto-mapea solo hasta la cámara 8
// (en la 1.5 las entradas 9 a 20 quedaban mapeadas a cámaras que TallyComm no acepta).
func TestRolandInputsRange(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newRolandSim(t, 20)
	sw.Set(12, "onair")
	sw.Set(3, "selected")
	e := newTestEngine(t, tc.URL)
	connectRoland(t, e, sw, 30)
	st := e.Status()
	if scenes := st["scenes"].([]Scene); len(scenes) != 20 || scenes[19].Key != "input_20" {
		t.Fatalf("entradas: %v", scenes)
	}
	m := e.mappingCopy()
	if m["input_8"] != 8 || m["input_9"] != 0 {
		t.Fatalf("mapeo: %v", m)
	}
	// La entrada 12 al aire no tiene cámara: PGM vacío.
	tc.waitPosts(t, "program []", "preview [3]")
	e.Disconnect()

	sw1 := newRolandSim(t, 4)
	connectRoland(t, e, sw1, -3) // parseInt(-3) || 8 = -3 → al menos 1
	if scenes := e.Status()["scenes"].([]Scene); len(scenes) != 1 {
		t.Fatalf("entradas: %v", scenes)
	}
}
