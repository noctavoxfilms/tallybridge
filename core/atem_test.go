package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

// newAtemSim: una ATEM simulada en un puerto libre. El silencio se acorta para que las pruebas de
// pérdida no esperen 5 s; la ATEM simulada manda un latido cada 50 ms.
func newAtemSim(t *testing.T) *sim.Atem {
	t.Helper()
	s, err := sim.NewAtem()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	t.Cleanup(atemPort.set(s.Port))
	t.Cleanup(atemRxTimeout.set(400 * time.Millisecond))
	t.Cleanup(atemCheckEvery.set(50 * time.Millisecond))
	return s
}

func atemConfig(e *Engine) Config {
	c := e.testConfig()
	c.Switcher = "atem"
	c.AtemHost = "127.0.0.1"
	return c
}

func connectAtem(t *testing.T, e *Engine) {
	t.Helper()
	if err := e.Connect(atemConfig(e)); err != nil {
		t.Fatal(err)
	}
}

func atemHasLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

func atemHasPrefix(lines []string, prefix string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

// Conectar: modelo, entradas externas con su nombre, mapeo automático y el tally inicial; después un
// corte, la M/E 2 (no da tally), una fuente interna al aire y DESCONECTAR.
func TestAtemConnectAndTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	e := newTestEngine(t, tc.URL)
	drainEvents(e)
	connectAtem(t, e)

	// Al conectar ya calcula los buses y los manda (un solo cálculo con el volcado entero).
	tc.waitPosts(t, "program [1]", "preview [2]")

	lines := logLines(drainEvents(e))
	for _, want := range []string{
		fmt.Sprintf("Conectando a ATEM en 127.0.0.1:%d…", sw.Port),
		"Conectado a ATEM SIM HD8 ✓",
		"Auto-mapeados 8 inputs → cámaras",
	} {
		if !atemHasLine(lines, want) {
			t.Fatalf("falta %q en el registro: %q", want, lines)
		}
	}

	// Solo las entradas externas, ordenadas, con el nombre del equipo o «Input N».
	scenes := e.Status()["scenes"].([]Scene)
	if len(scenes) != 10 {
		t.Fatalf("entradas: %v", scenes)
	}
	for i, want := range map[int]Scene{0: {"input_1", "CAM A"}, 1: {"input_2", "CAM B"},
		3: {"input_4", "Input 4"}, 9: {"input_10", "Camera 10"}} {
		if scenes[i] != want {
			t.Fatalf("entrada %d: %+v, esperaba %+v", i, scenes[i], want)
		}
	}
	// Entrada N → cámara N, hasta la 8.
	m := e.mappingCopy()
	for n := 1; n <= 8; n++ {
		if m[fmt.Sprintf("input_%d", n)] != n {
			t.Fatalf("mapeo: %v", m)
		}
	}
	if _, ok := m["input_9"]; ok {
		t.Fatalf("la entrada 9 no debería mapearse: %v", m)
	}

	// Un corte.
	tc.reset()
	sw.Cut(3, 4)
	tc.waitPosts(t, "program [3]", "preview [4]")

	// La M/E 2 no da tally (la 1.5 solo mira la M/E 1).
	tc.reset()
	sw.CutME2(7, 8)
	tc.quiet(t, 250*time.Millisecond)

	// Un reproductor al aire: ninguna cámara en PGM, pero la clave queda en el estado, como en la 1.5.
	tc.reset()
	sw.Cut(3010, 1)
	tc.waitPosts(t, "program []", "preview [1]")
	if got := e.Status()["pgmScenes"]; !reflect.DeepEqual(got, []string{"input_3010"}) {
		t.Fatalf("pgmScenes: %v", got)
	}

	// DESCONECTAR apaga lo que encendió, en un solo pedido, y suelta la ATEM.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1]")
	if e.IsConnected() {
		t.Fatal("sigue conectado")
	}
	waitFor(t, "la ATEM ya no tiene cliente", func() bool { return sw.Clients() == 0 })
}

// El auto-mapeo no pisa lo que puso el operador.
func TestAtemAutoMapKeepsOperator(t *testing.T) {
	tc := newFakeTallyComm(t)
	newAtemSim(t)
	e := newTestEngine(t, tc.URL)
	e.SetMapping("input_2", 5)
	drainEvents(e)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1]", "preview [5]")
	if !atemHasLine(logLines(drainEvents(e)), "Auto-mapeados 7 inputs → cámaras") {
		t.Fatal("falta la línea del auto-mapeo")
	}
	if m := e.mappingCopy(); m["input_2"] != 5 || m["input_3"] != 3 {
		t.Fatalf("mapeo: %v", m)
	}
}

// Una transición: mientras dura, los dos lados al aire. La palanca manda un TrPs por cuadro y solo
// salen los cambios reales.
func TestAtemTransition(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	e := newTestEngine(t, tc.URL)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1]", "preview [2]")

	tc.reset()
	sw.Transition(true, 2500)
	tc.waitPosts(t, "program [1 2]")

	sw.Transition(true, 5000)
	sw.Transition(true, 7500)
	tc.quiet(t, 250*time.Millisecond)

	tc.reset()
	sw.EndTransition(2, 1)
	tc.waitPosts(t, "program [2]", "preview [1]")
}

// Keyers upstream y downstream al aire suman su relleno al PGM. PGM gana sobre PVW. Un keyer que la
// ATEM no tiene se descarta.
func TestAtemKeys(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	e := newTestEngine(t, tc.URL)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1]", "preview [2]")

	steps := []struct {
		do   func()
		want []string
	}{
		{func() { sw.Key(0, true, 3) }, []string{"program [1 3]", "preview [2]"}},
		{func() { sw.DSK(1, true, 4) }, []string{"program [1 3 4]", "preview [2]"}},
		{func() { sw.Key(0, false, 3) }, []string{"program [1 4]", "preview [2]"}},
		{func() { sw.DSK(1, false, 4) }, []string{"program [1]", "preview [2]"}},
		// El relleno es la cámara del preview: pasa a rojo y deja de estar en verde (no hace falta
		// un clear: la cámara sigue encendida, en PGM).
		{func() { sw.Key(1, true, 2) }, []string{"program [1 2]"}},
		{func() { sw.Key(1, false, 2) }, []string{"program [1]", "preview [2]"}},
	}
	for i, st := range steps {
		tc.reset()
		st.do()
		t.Logf("paso %d", i)
		tc.waitPosts(t, st.want...)
	}

	// La M/E tiene 4 keyers (_MeC) y la ATEM 2 DSK (_top): lo demás no existe.
	tc.reset()
	sw.Key(6, true, 5)
	sw.DSK(3, true, 6)
	tc.quiet(t, 250*time.Millisecond)
}

// Protocolo viejo (7.2): DskS sin el byte isTowardsOnAir y _top sin multiviewers. Un DSK que ya está al
// aire al conectar entra en el tally inicial.
func TestAtemOldProtocol(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	sw.Set(func(a *sim.Atem) {
		a.Version = sim.AtemV7_2
		a.Dsk[0] = sim.AtemKey{OnAir: true, Fill: 3}
	})
	e := newTestEngine(t, tc.URL)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1 3]", "preview [2]")
	tc.reset()
	sw.DSK(0, false, 3)
	tc.waitPosts(t, "program [1]", "preview [2]")
}

// Paquetes perdidos en el volcado: la ATEM los reenvía en orden y el driver no lee nada salteado.
func TestAtemRetransmit(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	sw.Set(func(a *sim.Atem) {
		a.LoseOnce = map[int]bool{2: true, 5: true}
		a.Dsk[1] = sim.AtemKey{OnAir: true, Fill: 6}
	})
	e := newTestEngine(t, tc.URL)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1 6]", "preview [2]")
	if sw.Resent() == 0 {
		t.Fatal("la ATEM no tuvo que reenviar nada")
	}
	if n := len(e.Status()["scenes"].([]Scene)); n != 10 {
		t.Fatalf("entradas: %d", n)
	}
}

// La ATEM deja de contestar: se apaga el tally (falla a oscuras) y el motor reconecta con un driver
// nuevo. Queda una sola conexión viva (en la 1.5 quedaban dos).
func TestAtemLostAndReconnect(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	e := newTestEngine(t, tc.URL)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1]", "preview [2]")
	waitFor(t, "un cliente", func() bool { return sw.Clients() == 1 })

	tc.reset()
	drainEvents(e)
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1 2]")
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	lines := logLines(drainEvents(e))
	if !atemHasLine(lines, "ATEM desconectado") || !atemHasPrefix(lines, "Reconectando a atem en ") {
		t.Fatalf("registro: %q", lines)
	}

	sw.SetSilent(false)
	tc.waitPosts(t, "clear [1 2]", "program [1]", "preview [2]")
	waitFor(t, "reconectado", e.IsConnected)

	// La sesión vieja ya no acusa nada: pasado el margen solo queda la nueva.
	time.Sleep(450 * time.Millisecond)
	if n := sw.Clients(); n != 1 {
		t.Fatalf("conexiones vivas con la ATEM: %d", n)
	}
	tc.reset()
	sw.Cut(3, 4)
	tc.waitPosts(t, "program [3]", "preview [4]")
}

// PROBAR: dice el modelo y cuántas entradas tiene, no queda conectado y no manda nada a TallyComm.
func TestAtemProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	e := newTestEngine(t, tc.URL)
	r := e.Probe("atem", "127.0.0.1", 0, nil)
	if !r.OK || r.Device != "ATEM SIM HD8" || r.Sources != 10 {
		t.Fatalf("prueba: %+v", r)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
	tc.quiet(t, 300*time.Millisecond)
	if len(tc.got()) != 0 {
		t.Fatalf("la prueba mandó tally: %v", tc.got())
	}
	waitFor(t, "la prueba suelta la ATEM", func() bool { return sw.Clients() == 0 })
	if c := e.testConfig(); c.Switcher != "obs" || c.AtemHost != "192.168.10.240" {
		t.Fatalf("la prueba cambió la configuración: %s %s", c.Switcher, c.AtemHost)
	}
}

// Una ATEM apagada no contesta: se repite el saludo y al límite sale el error de la 1.5.
func TestAtemTimeout(t *testing.T) {
	t.Cleanup(atemConnTimeout.set(800 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	sw.SetSilent(true)
	e := newTestEngine(t, tc.URL)
	start := time.Now()
	err := e.Connect(atemConfig(e))
	if err == nil || err.Error() != "Timeout al conectar a ATEM (10s)" {
		t.Fatalf("error: %v", err)
	}
	if d := time.Since(start); d < 700*time.Millisecond {
		t.Fatalf("salió antes del límite: %v", d)
	}
	if n := sw.Hellos(); n < 2 {
		t.Fatalf("saludos: %d (la librería vuelve a saludar mientras no contesta)", n)
	}
	if e.IsConnected() {
		t.Fatal("conectado sin ATEM")
	}
	if got := e.Status()["error"]; got != "Timeout al conectar a ATEM (10s)" {
		t.Fatalf("error en el estado: %v", got)
	}
	if len(tc.got()) != 0 {
		t.Fatalf("pedidos: %v", tc.got())
	}
}

// Nada escucha en el puerto (el equipo contesta con ICMP): igual se espera al límite, como la 1.5.
func TestAtemTimeoutNoListener(t *testing.T) {
	t.Cleanup(atemConnTimeout.set(500 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	sw.Close()
	e := newTestEngine(t, tc.URL)
	err := e.Connect(atemConfig(e))
	if err == nil || err.Error() != "Timeout al conectar a ATEM (10s)" {
		t.Fatalf("error: %v", err)
	}
}

// Un comando que no se puede leer antes de terminar el volcado: como en la 1.5, «ATEM error: …» en el
// registro y la conexión falla con ese texto.
func TestAtemBadCommand(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newAtemSim(t)
	sw.Set(func(a *sim.Atem) { a.Extra = [][]byte{sim.AtemCommand("PrgI", []byte{0, 0})} })
	e := newTestEngine(t, tc.URL)
	drainEvents(e)
	err := e.Connect(atemConfig(e))
	if err == nil || !strings.HasPrefix(err.Error(), "Failed to deserialize command: PrgI") {
		t.Fatalf("error: %v", err)
	}
	found := false
	for _, l := range ovLogs(drainEvents(e)) {
		if strings.HasPrefix(l.Msg, "ATEM error: Failed to deserialize command: PrgI") {
			found = true
			// Nuevo en la 2.0: con clave, para verla traducida (en la 1.5, el texto de la librería).
			if l.Key != "logAtemDeserialize" || l.Params["cmd"] != "PrgI" || l.Params["got"] != float64(2) {
				t.Fatalf("línea: %+v", l)
			}
		}
	}
	if !found {
		t.Fatal("falta «ATEM error» en el registro")
	}
	if e.IsConnected() {
		t.Fatal("conectado")
	}
	tc.quiet(t, 200*time.Millisecond)
	if len(tc.got()) != 0 {
		t.Fatalf("pedidos: %v", tc.got())
	}
}

// Nuevo en la 2.0 (sobre la primera versión del puerto): una ATEM sin la entrada 3 mapea igual la 4
// a la cámara 4, como la 1.5 (entrada N → cámara N); la cámara 3 queda sin nada.
func TestAtemAutoMapGap(t *testing.T) {
	tc := newFakeTallyComm(t)
	s := newAtemSim(t)
	s.Set(func(a *sim.Atem) {
		var keep []sim.AtemInput
		for _, in := range a.Inputs {
			if in.ID != 3 {
				keep = append(keep, in)
			}
		}
		a.Inputs = keep
	})
	e := newTestEngine(t, tc.URL)
	connectAtem(t, e)
	tc.waitPosts(t, "program [1]", "preview [2]")
	m := e.mappingCopy()
	if _, ok := m["input_3"]; ok {
		t.Fatalf("input_3 no existe y quedó mapeada: %v", m)
	}
	if m["input_4"] != 4 || m["input_2"] != 2 {
		t.Fatalf("mapeo: %v", m)
	}
	for k, v := range m {
		if v == 3 {
			t.Fatalf("la cámara 3 quedó en %s", k)
		}
	}
}
