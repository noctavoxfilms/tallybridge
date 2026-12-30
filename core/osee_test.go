package core

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

func newOseeSim(t *testing.T) *sim.Osee {
	t.Helper()
	s, err := sim.NewOsee()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	t.Cleanup(oseePort.set(s.Port))
	return s
}

func connectOsee(t *testing.T, e *Engine) {
	t.Helper()
	c := e.testConfig()
	c.Switcher = "osee"
	c.OseeHost = "127.0.0.1"
	if err := e.Connect(c); err != nil {
		t.Fatal(err)
	}
}

// Conectar: pide la lista de fuentes, mapea las 8 primeras solas y manda el estado de los buses.
func TestOseeConnectAndTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Pgm, sw.Pvw = []int{1}, []int{2}
	e := newTestEngine(t, tc.URL)
	connectOsee(t, e)

	// La switcher manda pgmTally y después pvwTally: desde la 2.0.1 cada bus sale solo si cambió (la 1.5
	// y la 2.0.0 repetían el program).
	// Las 8 primeras fuentes (IN1..IN4 y 4001..4004) quedan en las cámaras 1..8.
	waitFor(t, "mapeo automático", func() bool { return e.mappingCopy()["src_4004"] == 8 })
	m := e.mappingCopy()
	if m["src_1"] != 1 || m["src_4001"] != 5 || m["src_3010"] != 0 {
		t.Fatalf("mapeo: %v", m)
	}
	tc.waitPosts(t, "program [1]", "preview [2]")

	// Un corte: IN2 a PGM, IN3 a PVW. La switcher empuja los dos buses en tramas separadas.
	tc.reset()
	sw.SetTally([]int{2}, []int{3})
	tc.waitPosts(t, "program [2]", "preview [3]")

	// Una transición: los dos lados al aire; el PVW queda en negro (0): se apaga el que salió.
	tc.reset()
	sw.SetTally([]int{2, 3}, []int{0})
	tc.waitPosts(t, "program [2 3]")
	tc.reset()
	sw.SetTally([]int{3}, []int{0})
	tc.waitPosts(t, "program [3]")

	// IN8 (4004) también es una cámara: en la 1.5.0 las entradas 5-8 apagaban el tally.
	tc.reset()
	sw.SetTally([]int{4004}, []int{4001})
	tc.waitPosts(t, "program [8]", "preview [5]")

	// DESCONECTAR apaga todo lo que encendió, en un solo pedido.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [5 8]")
	if e.IsConnected() {
		t.Fatal("sigue conectado")
	}
}

// El compuesto (MultiSource) se traduce a las ventanas encendidas.
func TestOseeMultiSource(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Windows = map[int][2]int{0: {1, 1}, 1: {2, 1}, 2: {3, 0}}
	sw.Pgm, sw.Pvw = []int{5001}, []int{}
	e := newTestEngine(t, tc.URL)
	connectOsee(t, e)
	waitFor(t, "compuesto expandido", func() bool {
		g := tc.got()
		return len(g) > 0 && g[len(g)-1] == "program [1 2]"
	})
	// El director enciende la ventana 3: la cámara 3 pasa al aire.
	tc.reset()
	sw.SetWindow(2, 3, true)
	tc.waitPosts(t, "program [1 2 3]")
}

// Firmware sin pgmTally: se usa pgmIndex.
func TestOseeOldFirmware(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.NoTally = true
	sw.PgmSource, sw.PvwSource = 3, 4
	e := newTestEngine(t, tc.URL)
	connectOsee(t, e)
	waitFor(t, "tally por pgmIndex", func() bool {
		g := tc.got()
		return len(g) >= 2 && g[len(g)-2] == "program [3]" && g[len(g)-1] == "preview [4]"
	})
}

// shortName: los nombres de la switcher reemplazan a los de fábrica.
func TestOseeShortNames(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Short = map[int]string{1: "CAM A", 4001: "Corresponsal"}
	e := newTestEngine(t, tc.URL)
	connectOsee(t, e)
	waitFor(t, "nombres", func() bool {
		st := e.Status()
		for _, s := range st["scenes"].([]Scene) {
			if s.Key == "src_4001" && s.Name == "Corresponsal" {
				return true
			}
		}
		return false
	})
}

// La switcher se cae: el tally se apaga (falla a oscuras) y el motor reconecta solo.
func TestOseeLostAndReconnect(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Pgm, sw.Pvw = []int{1}, []int{2}
	e := newTestEngine(t, tc.URL)
	connectOsee(t, e)
	tc.waitPosts(t, "program [1]", "preview [2]")
	tc.reset()
	sw.Drop()
	// clear de lo encendido; al reconectar vuelve el estado.
	tc.waitPosts(t, "clear [1 2]", "program [1]", "preview [2]")
	waitFor(t, "reconectado", e.IsConnected)
}

// Sin respuesta por el tiempo límite (socket medio abierto): se da por perdida y se reconecta.
func TestOseeKeepalive(t *testing.T) {
	t.Cleanup(oseeKeepalive.set(50 * time.Millisecond))
	t.Cleanup(oseeRxTimeout.set(200 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Pgm = []int{1}
	e := newTestEngine(t, tc.URL)
	connectOsee(t, e)
	tc.waitPosts(t, "program [1]")
	tc.reset()
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1]")
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	sw.SetSilent(false)
	waitFor(t, "reconectado", e.IsConnected)
}

// PROBAR: dice qué es y cuántas fuentes tiene, no queda conectado y no manda nada a TallyComm.
func TestOseeProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Pgm = []int{1}
	e := newTestEngine(t, tc.URL)
	r := e.Probe("osee", "127.0.0.1", 0, nil)
	if !r.OK || r.Device != "GoStream_SIM" || r.Sources != 11 {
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
	// La dirección probada no queda guardada.
	if c := e.testConfig(); c.Switcher != "obs" || c.OseeHost != "192.168.1.100" {
		t.Fatalf("la prueba cambió la configuración: %s %s", c.Switcher, c.OseeHost)
	}
}

// Nada escucha en el puerto: el error vuelve y no queda nada conectado.
func TestOseeConnectRefused(t *testing.T) {
	tc := newFakeTallyComm(t)
	sw := newOseeSim(t)
	sw.Close()
	e := newTestEngine(t, tc.URL)
	c := e.testConfig()
	c.Switcher, c.OseeHost = "osee", "127.0.0.1"
	err := e.Connect(c)
	if err == nil || !strings.Contains(err.Error(), "rechazó la conexión") {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("conectado sin switcher")
	}
}

// La configuración se guarda con permisos 0600, sin la contraseña de OBS, y la dirección que conectó
// queda en el historial.
func TestOseeSavesConfig(t *testing.T) {
	tc := newFakeTallyComm(t)
	newOseeSim(t)
	e := newTestEngine(t, tc.URL)
	c := e.testConfig()
	c.ObsPassword = "secreta"
	c.Switcher, c.OseeHost = "osee", "127.0.0.1"
	if err := e.Connect(c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(e.path)
	if err != nil {
		t.Fatal(err)
	}
	// En Windows no hay permisos de dueño en el archivo (Go solo maneja «solo lectura»): lo protege la
	// carpeta del usuario (%APPDATA%), que los demás usuarios no pueden leer.
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("permisos %v", fi.Mode().Perm())
	}
	b, _ := os.ReadFile(e.path)
	if strings.Contains(string(b), "secreta") {
		t.Fatal("la contraseña de OBS quedó en el archivo")
	}
	s, _ := loadSaved(e.path)
	if s.Config.Switcher != "osee" || len(s.History["osee"]) != 1 || s.History["osee"][0] != "127.0.0.1" {
		t.Fatalf("guardado: %+v %v", s.Config.Switcher, s.History)
	}
}
