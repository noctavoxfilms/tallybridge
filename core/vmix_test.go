package core

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

func newVmixSim(t *testing.T) *sim.Vmix {
	t.Helper()
	s, err := sim.NewVmix()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func connectVmix(t *testing.T, e *Engine, sw *sim.Vmix) {
	t.Helper()
	c := e.testConfig()
	c.Switcher = "vmix"
	c.VmixHost = "127.0.0.1"
	c.VmixPort = flexInt(sw.Port)
	if err := e.Connect(c); err != nil {
		t.Fatal(err)
	}
}

func vmixHas(cmds []string, want string) bool {
	for _, c := range cmds {
		if c == want {
			return true
		}
	}
	return false
}

// Conectar: lista genérica de 8 mapeada sola, suscripción, el tally actual y los títulos de vMix.
// Después cortes, overlays, el preview a negro y DESCONECTAR.
func TestVmixConnectAndTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newVmixSim(t)
	e := newTestEngine(t, tc.URL)
	drainEvents(e)
	connectVmix(t, e, sw)

	// Como la 1.5: input_1..input_8 quedan en las cámaras 1..8.
	m := e.mappingCopy()
	for i := 1; i <= 8; i++ {
		if m["input_"+strconv.Itoa(i)] != i {
			t.Fatalf("mapeo: %v", m)
		}
	}
	tc.waitPosts(t, "program [1]", "preview [2]")
	// La lista sigue a las entradas de vMix (4) con sus títulos; las claves no cambian.
	waitFor(t, "títulos", func() bool {
		return strings.Join(ovSceneKeys(e), ",") == "input_1=Cam A,input_2=Cam B,input_3=Cam C,input_4=Slides"
	})
	waitFor(t, "equipo", func() bool { return e.Status()["device"] == "vMix 4K 27.0.0.49" })
	if c := sw.Commands(); len(c) < 3 || c[0] != "SUBSCRIBE TALLY" || c[1] != "TALLY" || c[2] != "XML" {
		t.Fatalf("comandos: %q", c)
	}
	time.Sleep(50 * time.Millisecond)
	logs := ovLogs(drainEvents(e))
	target := "127.0.0.1:" + strconv.Itoa(sw.Port)
	if l := ovFindLog(t, logs, "Conectando a vMix en "+target+"…"); l.Key != "logConnecting" ||
		l.Params["name"] != "vMix" || l.Params["target"] != target {
		t.Fatalf("línea de conexión: %+v", l)
	}
	if l := ovFindLog(t, logs, "Conectado a vMix ✓"); l.Key != "logConnected" || l.Params["name"] != "vMix" {
		t.Fatalf("conectado: %+v", l)
	}
	if l := ovFindLog(t, logs, "Auto-mapeados 8 inputs → cámaras"); l.Key != "logAutoMapped" || l.Type != "success" ||
		l.Params["n"] != float64(8) {
		t.Fatalf("auto-mapeo: %+v", l)
	}
	if l := ovFindLog(t, logs, "vMix: suscripción a tally activa ✓"); l.Key != "logVmixSubscribed" || l.Type != "success" {
		t.Fatalf("suscripción: %+v", l)
	}

	// Un corte.
	tc.reset()
	sw.SetTally("2100")
	tc.waitPosts(t, "program [2]", "preview [1]")

	// Overlay: la entrada 3 está dentro de la 1, las dos al aire.
	tc.reset()
	sw.SetTally("1012")
	tc.waitPosts(t, "program [1 3]", "preview [4]")

	// El preview pasa a nada: TallyComm ignora un preview vacío, así que se apaga el que salió.
	tc.reset()
	sw.SetTally("1000")
	tc.waitPosts(t, "program [1]", "clear [4]")

	// DESCONECTAR: apaga lo encendido, avisa a vMix y corta.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [1]")
	waitFor(t, "UNSUBSCRIBE", func() bool { return vmixHas(sw.Commands(), "UNSUBSCRIBE TALLY") })
	waitFor(t, "vMix sin clientes", func() bool { return sw.Clients() == 0 })
}

// La lista crece y se achica con las entradas de vMix. Las nuevas no se mapean solas.
func TestVmixInputsChange(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newVmixSim(t)
	e := newTestEngine(t, tc.URL)
	connectVmix(t, e, sw)
	tc.waitPosts(t, "program [1]", "preview [2]")
	waitFor(t, "4 entradas", func() bool { return len(ovSceneKeys(e)) == 4 })

	var titles []string
	for i := 1; i <= 10; i++ {
		titles = append(titles, fmt.Sprintf("Fuente %d", i))
	}
	sw.SetInputs(titles)
	sw.SetTally("1200000000")
	waitFor(t, "10 entradas con título", func() bool {
		k := ovSceneKeys(e)
		return len(k) == 10 && k[9] == "input_10=Fuente 10" && k[0] == "input_1=Fuente 1"
	})
	if m := e.mappingCopy(); m["input_9"] != 0 || m["input_10"] != 0 || m["input_8"] != 8 {
		t.Fatalf("mapeo: %v", m)
	}
	sw.SetInputs(titles[:3])
	sw.SetTally("120")
	waitFor(t, "3 entradas", func() bool { return len(ovSceneKeys(e)) == 3 })
	// Las mismas cámaras al aire: nada nuevo para TallyComm.
	tc.quiet(t, 200*time.Millisecond)
	if len(tc.got()) != 2 {
		t.Fatalf("pedidos de más: %v", tc.got())
	}
}

// vMix se cae: el tally se apaga y el motor reconecta solo y vuelve a mandar el estado.
func TestVmixLostAndReconnect(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newVmixSim(t)
	e := newTestEngine(t, tc.URL)
	connectVmix(t, e, sw)
	tc.waitPosts(t, "program [1]", "preview [2]")
	drainEvents(e)
	tc.reset()
	sw.Drop()
	tc.waitPosts(t, "clear [1 2]", "program [1]", "preview [2]")
	waitFor(t, "reconectado", e.IsConnected)
	l := ovFindLog(t, ovLogs(drainEvents(e)), "vMix desconectado")
	if l.Key != "logDisconnected" || l.Params["name"] != "vMix" {
		t.Fatalf("línea: %+v", l)
	}
}

// Conexión medio abierta: vMix deja de contestar. A los 15 s (acá, 250 ms) se da por perdida, se apaga
// el tally y, cuando vuelve, se reconecta y se manda el estado.
func TestVmixKeepalive(t *testing.T) {
	t.Cleanup(vmixKeepalive.set(50 * time.Millisecond))
	t.Cleanup(vmixRxTimeout.set(250 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newVmixSim(t)
	e := newTestEngine(t, tc.URL)
	connectVmix(t, e, sw)
	tc.waitPosts(t, "program [1]", "preview [2]")
	// Con vMix contestando, el latido no corta nada ni manda tally repetido.
	time.Sleep(500 * time.Millisecond)
	if !e.IsConnected() || len(tc.got()) != 2 {
		t.Fatalf("conectado %v, pedidos %v", e.IsConnected(), tc.got())
	}
	if n := strings.Count(strings.Join(sw.Commands(), "\n"), "TALLY\n"); n < 3 {
		t.Fatalf("el latido no pidió el tally: %q", sw.Commands())
	}
	drainEvents(e)
	tc.reset()
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1 2]")
	time.Sleep(50 * time.Millisecond)
	l := ovFindLog(t, ovLogs(drainEvents(e)), "vMix: sin respuesta por 15s — reconectando")
	if l.Key != "logNoAnswer" || l.Params["name"] != "vMix" || l.Params["secs"] != float64(15) {
		t.Fatalf("línea: %+v", l)
	}
	sw.SetSilent(false)
	tc.waitPosts(t, "clear [1 2]", "program [1]", "preview [2]")
	waitFor(t, "reconectado", e.IsConnected)
}

// PROBAR: dice qué es y cuántas entradas tiene, no queda conectado y no manda nada a TallyComm.
func TestVmixProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newVmixSim(t)
	e := newTestEngine(t, tc.URL)
	r := e.Probe("vmix", "127.0.0.1", sw.Port, nil)
	if !r.OK || r.Device != "vMix 4K 27.0.0.49" || r.Sources != 4 {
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
	if c := e.testConfig(); c.Switcher != "obs" || c.VmixHost != "127.0.0.1" || c.VmixPort != 8099 {
		t.Fatalf("la prueba cambió la configuración: %s %s %d", c.Switcher, c.VmixHost, c.VmixPort)
	}
}

// Nada escucha en el puerto: el error vuelve y no queda nada conectado.
func TestVmixConnectRefused(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newVmixSim(t)
	sw.Close()
	e := newTestEngine(t, tc.URL)
	c := e.testConfig()
	c.Switcher, c.VmixHost, c.VmixPort = "vmix", "127.0.0.1", flexInt(sw.Port)
	err := e.Connect(c)
	if err == nil || !strings.Contains(err.Error(), "rechazó la conexión") {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("conectado sin vMix")
	}
}

// El lector: líneas partidas, el XML con y sin el \r\n final en su largo, y basura sin fin de línea.
func TestVmixReader(t *testing.T) {
	v := &vmix{count: 8, names: map[int]string{}}
	feed := func(s string, step int) {
		for len(s) > 0 {
			k := min(step, len(s))
			v.feed([]byte(s[:k]))
			s = s[k:]
		}
	}
	feed("VERSION OK 26.0\r\nTALLY OK 120\r\n", 3)
	if v.count != 3 || v.device != "vMix 26.0" {
		t.Fatalf("cantidad %d, equipo %q", v.count, v.device)
	}

	doc := `<vmix><version>26.0.0.1</version><edition>HD</edition><inputs>` +
		`<input number="1" title="Uno" shortTitle="1">Uno</input><input number="2" title="Dos &amp; Tres"/>` +
		`</inputs></vmix>` + "\r\n"
	feed(fmt.Sprintf("XML %d\r\n%sTALLY OK 12\r\n", len(doc), doc), 7)
	if v.count != 2 || v.names[1] != "Uno" || v.names[2] != "Dos & Tres" || v.device != "vMix HD 26.0.0.1" {
		t.Fatalf("cantidad %d, nombres %v, equipo %q", v.count, v.names, v.device)
	}

	doc = `<vmix><inputs><input number="1" title="Solo"/></inputs></vmix>`
	feed(fmt.Sprintf("XML %d\r\n%s\r\nTALLY OK 1\r\n", len(doc), doc), 1000)
	if v.count != 1 || v.names[1] != "Solo" {
		t.Fatalf("cantidad %d, nombres %v", v.count, v.names)
	}

	// Basura sin fin de línea: no crece sin límite y lo que viene después se lee bien.
	v.feed(bytes.Repeat([]byte("x"), 20000))
	if len(v.buf) > vmixBufMax {
		t.Fatalf("búfer de %d bytes", len(v.buf))
	}
	v.feed([]byte("\r\nTALLY OK 1200\r\n"))
	if v.count != 4 {
		t.Fatalf("cantidad %d", v.count)
	}
}
