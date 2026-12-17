package core

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

func newRGBlinkSim(t *testing.T) *sim.RGBlink {
	t.Helper()
	s, err := sim.NewRGBlink()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func rgblinkCfg(e *Engine, sw *sim.RGBlink) Config {
	c := e.testConfig()
	c.Switcher = "rgblink"
	c.RgblinkHost = "127.0.0.1"
	c.RgblinkPort = flexInt(sw.Port)
	return c
}

// rgbAvmLogs: las líneas del registro completas (texto, tipo, clave y parámetros).
func rgbAvmLogs(evs []Event) []LogEntry {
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

// rgbAvmFindLog: la primera línea con ese texto, o falla.
func rgbAvmFindLog(t *testing.T, logs []LogEntry, msg string) LogEntry {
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

// rgbStopsSending: el driver dejó de mandar. Un sondeo que salió justo antes de cerrar el socket puede
// llegar al simulador después de contar (el test fallaba de a ratos por eso): primero se espera un
// rato sin paquetes, tres intervalos de sondeo, y después se confirma que no llega nada más. Si siguiera
// sondeando, nunca habría tres intervalos en silencio.
func rgbStopsSending(t *testing.T, sw *sim.RGBlink, what string) {
	t.Helper()
	window := 3 * rgblinkPoll.get()
	deadline := time.Now().Add(2 * time.Second)
	n := len(sw.Received())
	for {
		time.Sleep(window)
		m := len(sw.Received())
		if m == n {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		n = m
	}
	time.Sleep(200 * time.Millisecond)
	if len(sw.Received()) != n {
		t.Fatal(what)
	}
}

func rgbAvmParams(l LogEntry) string {
	if l.Params == nil {
		return ""
	}
	b, _ := json.Marshal(l.Params)
	return string(b)
}

// Conectar: saludo, sondeo cada 1 s, 4 entradas mapeadas solas y el tally por la ruta de una clave.
func TestRGBlinkConnectAndTally(t *testing.T) {
	t.Cleanup(rgblinkPoll.set(50 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRGBlinkSim(t)
	sw.SetTally(1, 2)
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(rgblinkCfg(e, sw)); err != nil {
		t.Fatal(err)
	}
	if !e.IsConnected() {
		t.Fatal("no quedó conectado")
	}
	// Los comandos exactos (sumas calculadas a mano): el saludo con SN 00 y el sondeo con SN 01, 02…
	waitFor(t, "dos sondeos", func() bool { return len(sw.Received()) >= 3 })
	got := sw.Received()[:3]
	want := []string{"<T00006866010000CF>", "<T0001F14001000033>", "<T0002F14001000034>"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("comandos: %q, esperaba %q", got, want)
	}
	m := e.mappingCopy()
	if m["input_1"] != 1 || m["input_2"] != 2 || m["input_3"] != 3 || m["input_4"] != 4 || len(m) != 4 {
		t.Fatalf("mapeo: %v", m)
	}
	st := e.Status()
	if sc := st["scenes"].([]Scene); len(sc) != 4 || sc[3] != (Scene{Key: "input_4", Name: "Input 4"}) {
		t.Fatalf("entradas: %v", sc)
	}
	// Una clave por bus: {camera, bus}.
	tc.waitPosts(t, "program 1", "preview 2")

	logs := rgbAvmLogs(drainEvents(e))
	target := fmt.Sprintf("127.0.0.1:%d", sw.Port)
	l := rgbAvmFindLog(t, logs, "Conectando a RGBlink mini en "+target+"…")
	if l.Key != "logConnecting" || rgbAvmParams(l) != `{"name":"RGBlink mini","target":"`+target+`"}` {
		t.Fatalf("línea de conexión: %+v", l)
	}
	if l := rgbAvmFindLog(t, logs, "UDP socket abierto"); l.Key != "logUdpOpen" {
		t.Fatalf("socket: %+v", l)
	}
	if l := rgbAvmFindLog(t, logs, "Handshake → <T00006866010000CF>"); l.Key != "logHandshake" ||
		rgbAvmParams(l) != `{"cmd":"\u003cT00006866010000CF\u003e"}` {
		t.Fatalf("saludo: %+v %s", l, rgbAvmParams(l))
	}
	if l := rgbAvmFindLog(t, logs, "RGBlink mini respondió desde "+target+" ✓"); l.Type != "success" || l.Key != "logAnsweredFrom" ||
		rgbAvmParams(l) != `{"from":"`+target+`","name":"RGBlink mini"}` {
		t.Fatalf("respondió: %+v", l)
	}
	if l := rgbAvmFindLog(t, logs, "Auto-mapeados 4 inputs → cámaras"); l.Key != "logAutoMapped" || rgbAvmParams(l) != `{"n":4}` {
		t.Fatalf("auto-mapeo: %+v", l)
	}
	if l := rgbAvmFindLog(t, logs, "RGBlink: dispositivo conectado ✓"); l.Key != "logConnected" || rgbAvmParams(l) != `{"name":"RGBlink mini"}` {
		t.Fatalf("saludo contestado: %+v", l)
	}

	// Un corte: IN2 a PGM, IN3 a PVW. Se apaga la 1 (la 2 pasa de PVW a PGM y no se apaga).
	tc.reset()
	sw.SetTally(2, 3)
	tc.waitPosts(t, "clear 1", "program 2", "preview 3")

	// Un PGM fuera de 0..3 es «nada en PGM»: se apaga la 2; la 3 sale de PVW y entra la 1.
	tc.reset()
	sw.SetRaw(7, 0)
	tc.waitPosts(t, "clear 2", "clear 3", "preview 1")
	tc.quiet(t, 200*time.Millisecond) // el mismo estado en cada sondeo no manda nada

	// Un paquete de otro largo se ignora con un aviso.
	drainEvents(e)
	sw.SendRaw(make([]byte, 10))
	waitFor(t, "aviso de largo inesperado", func() bool {
		for _, l := range rgbAvmLogs(drainEvents(e)) {
			if l.Msg == "RGBlink: paquete de longitud inesperada (10 bytes) — ignorado" && l.Type == "warn" {
				return true
			}
		}
		return false
	})

	// DESCONECTAR apaga lo que encendió, en un solo pedido, y deja de sondear.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1]")
	if e.IsConnected() {
		t.Fatal("sigue conectado")
	}
	rgbStopsSending(t, sw, "sigue sondeando después de desconectar")
}

// Nuevo en la 2.0: sin respuesta del equipo no queda «conectado» (la 1.5 sí, a los 4 s).
func TestRGBlinkNoAnswer(t *testing.T) {
	t.Cleanup(rgblinkConnWait.set(300 * time.Millisecond))
	t.Cleanup(rgblinkPoll.set(50 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRGBlinkSim(t)
	sw.SetSilent(true)
	e := newTestEngine(t, tc.URL)
	err := e.Connect(rgblinkCfg(e, sw))
	want := "Timeout — RGBlink mini no respondió en 4s. Verifica IP, puerto y conectividad LAN."
	if err == nil || err.Error() != want {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado sin respuesta")
	}
	if st := e.Status(); st["error"] != want || st["connecting"] != false {
		t.Fatalf("estado: error=%v connecting=%v", st["error"], st["connecting"])
	}
	// El socket se cerró: no sigue sondeando.
	rgbStopsSending(t, sw, "sigue sondeando después de fallar")
	if len(tc.got()) != 0 {
		t.Fatalf("mandó tally: %v", tc.got())
	}
}

// Un equipo que no contesta el saludo pero sí el sondeo también se conecta.
func TestRGBlinkPollOnly(t *testing.T) {
	t.Cleanup(rgblinkPoll.set(50 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRGBlinkSim(t)
	sw.SetNoHello(true)
	sw.SetTally(1, 2)
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(rgblinkCfg(e, sw)); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
}

// El auto-mapeo no pisa lo que puso el operador.
func TestRGBlinkKeepsMapping(t *testing.T) {
	t.Cleanup(rgblinkPoll.set(50 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRGBlinkSim(t)
	sw.SetTally(1, 4)
	e := newTestEngine(t, tc.URL)
	e.SetMapping("input_1", 6)
	if err := e.Connect(rgblinkCfg(e, sw)); err != nil {
		t.Fatal(err)
	}
	if m := e.mappingCopy(); m["input_1"] != 6 || m["input_2"] != 2 || m["input_4"] != 4 {
		t.Fatalf("mapeo: %v", m)
	}
	tc.waitPosts(t, "program 6", "preview 4")
	rgbAvmFindLog(t, rgbAvmLogs(drainEvents(e)), "Auto-mapeados 3 inputs → cámaras")
}

// Nuevo en la 2.0: el equipo deja de contestar → el tally se apaga y el motor reconecta solo.
func TestRGBlinkLostAndReconnect(t *testing.T) {
	t.Cleanup(rgblinkPoll.set(30 * time.Millisecond))
	t.Cleanup(rgblinkRxTimeout.set(200 * time.Millisecond))
	t.Cleanup(rgblinkConnWait.set(300 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRGBlinkSim(t)
	sw.SetTally(1, 2)
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(rgblinkCfg(e, sw)); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	tc.reset()
	drainEvents(e)
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1 2]")
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	l := rgbAvmFindLog(t, rgbAvmLogs(drainEvents(e)), "RGBlink mini: sin respuesta por 12s — reconectando")
	if l.Type != "warn" || l.Key != "logNoAnswer" || rgbAvmParams(l) != `{"name":"RGBlink mini","secs":12}` {
		t.Fatalf("línea de silencio: %+v", l)
	}
	sw.SetSilent(false)
	waitFor(t, "reconectado", e.IsConnected)
	tc.waitPosts(t, "clear [1 2]", "program 1", "preview 2")
}

// PROBAR: contesta, no queda conectado, no manda nada a TallyComm y no cambia la configuración.
// Nuevo en la 2.0: un equipo que no contesta da error (la 1.5 siempre daba OK a los 4 s).
func TestRGBlinkProbe(t *testing.T) {
	t.Cleanup(rgblinkPoll.set(50 * time.Millisecond))
	t.Cleanup(rgblinkConnWait.set(300 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newRGBlinkSim(t)
	sw.SetTally(1, 2)
	e := newTestEngine(t, tc.URL)
	r := e.Probe("rgblink", "127.0.0.1", sw.Port, nil)
	if !r.OK || r.Device != nil || r.Sources != 4 {
		t.Fatalf("prueba: %+v", r)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
	tc.quiet(t, 300*time.Millisecond)
	if len(tc.got()) != 0 {
		t.Fatalf("la prueba mandó tally: %v", tc.got())
	}
	n := len(sw.Received())
	time.Sleep(150 * time.Millisecond)
	if len(sw.Received()) != n {
		t.Fatal("la prueba dejó el sondeo andando")
	}
	if c := e.testConfig(); c.Switcher != "obs" || c.RgblinkHost != "192.168.0.99" || c.RgblinkPort != 1000 {
		t.Fatalf("la prueba cambió la configuración: %s %s %d", c.Switcher, c.RgblinkHost, c.RgblinkPort)
	}

	sw.SetSilent(true)
	r = e.Probe("rgblink", "127.0.0.1", sw.Port, nil)
	if r.OK || !strings.Contains(r.Error, "no respondió") {
		t.Fatalf("prueba sin respuesta: %+v", r)
	}
}

// El número de secuencia va de 00 a FF y vuelve a 00; la suma es módulo 256.
func TestRGBlinkCommand(t *testing.T) {
	r := &rgblink{sn: 255}
	if c := r.command("F1", "40", "01", "00", "00"); c != "<T00FFF14001000031>" {
		t.Fatalf("SN FF: %s", c)
	}
	if c := r.command("F1", "40", "01", "00", "00"); c != "<T0000F14001000032>" {
		t.Fatalf("SN 00: %s", c)
	}
	if c := r.command("68", "66", "01", "00", "00"); c != "<T00016866010000D0>" {
		t.Fatalf("saludo SN 01: %s", c)
	}
}

// Nuevo en la 2.0: solo cuenta lo que llega de la dirección configurada (cualquier puerto).
func TestRGBlinkOnlyFromDevice(t *testing.T) {
	r := &rgblink{dst: &net.UDPAddr{IP: net.IPv4(192, 168, 0, 99), Port: 1000}}
	if !r.fromDevice(&net.UDPAddr{IP: net.ParseIP("192.168.0.99"), Port: 5555}) {
		t.Fatal("rechazó al equipo")
	}
	if r.fromDevice(&net.UDPAddr{IP: net.ParseIP("192.168.0.98"), Port: 1000}) {
		t.Fatal("aceptó otra dirección")
	}
}
