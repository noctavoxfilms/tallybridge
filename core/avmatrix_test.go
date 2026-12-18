package core

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

// newAVMatrixSim: el puerto de escucha del puente (fijo en el equipo real, 19522) pasa a uno libre, y
// el simulador contesta ahí, como hace el equipo.
func newAVMatrixSim(t *testing.T) (*sim.AVMatrix, int) {
	t.Helper()
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	rx := l.LocalAddr().(*net.UDPAddr).Port
	l.Close()
	s, err := sim.NewAVMatrix(rx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	t.Cleanup(avmatrixRxPort.set(rx))
	t.Cleanup(avmatrixTxPort.set(s.Port))
	return s, rx
}

func avmatrixCfg(e *Engine, inputs int) Config {
	c := e.testConfig()
	c.Switcher = "avmatrix"
	c.AvmatrixHost = "127.0.0.1"
	c.AvmatrixInputs = flexInt(inputs)
	return c
}

// Las tramas exactas que manda el puente (sumas calculadas a mano).
var (
	avmSyncFrame = []byte{0x5A, 0x0B, 0x00, 0x00, 0x00, 0x00, 0x02, 0xFE, 0x01, 0x66, 0xDD}
	avmPingFrame = []byte{0x5A, 0x0B, 0x00, 0x00, 0x00, 0x00, 0x02, 0xFF, 0x01, 0x67, 0xDD}
)

// Conectar: sincronía, 4 entradas mapeadas solas, el volcado da el tally inicial y los cortes que
// empuja el equipo pasan por la ruta de una clave.
func TestAVMatrixConnectAndTally(t *testing.T) {
	t.Cleanup(avmatrixKeepalive.set(50 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw, rx := newAVMatrixSim(t)
	e := newTestEngine(t, tc.URL)
	// El mapeo es uno solo para todas las marcas, y ATEM y vMix también usan input_N: queda un
	// input_5 → 5 de otra sesión.
	e.SetMapping("input_5", 5)
	if err := e.Connect(avmatrixCfg(e, 0)); err != nil { // 0 = 4 entradas, como la 1.5
		t.Fatal(err)
	}
	if !e.IsConnected() {
		t.Fatal("no quedó conectado")
	}
	m := e.mappingCopy()
	if len(m) != 5 || m["input_1"] != 1 || m["input_4"] != 4 {
		t.Fatalf("mapeo: %v", m)
	}
	// Volcado: 12 [1] (PGM) y después 13 [2] (PVW). La ruta de una clave manda el program cada vez.
	tc.waitPosts(t, "program 1", "preview 2")
	// Los volcados siguientes traen lo mismo: no se manda nada.
	tc.quiet(t, 200*time.Millisecond)

	// Lo que salió del puente: la sincronía al conectar, después sincronía + ping cada 1 s.
	rec := sw.Received()
	if len(rec) < 5 || !bytes.Equal(rec[0], avmSyncFrame) || !bytes.Equal(rec[1], avmSyncFrame) ||
		!bytes.Equal(rec[2], avmPingFrame) || !bytes.Equal(rec[3], avmSyncFrame) || !bytes.Equal(rec[4], avmPingFrame) {
		t.Fatalf("tramas: % X", rec)
	}

	logs := rgbAvmLogs(drainEvents(e))
	target := fmt.Sprintf("127.0.0.1:%d", sw.Port)
	l := rgbAvmFindLog(t, logs, fmt.Sprintf("Conectando a AVMatrix en %s (4 entradas)…", target))
	if l.Key != "logConnecting" || rgbAvmParams(l) != `{"name":"AVMatrix","target":"`+target+`"}` {
		t.Fatalf("línea de conexión: %+v", l)
	}
	// El texto de cada línea es el de la 1.5; la clave es nueva en la 2.0 (I18N-06: en la 1.5 estas
	// líneas no tenían clave y se veían en español con la ventana en inglés).
	if l := rgbAvmFindLog(t, logs, fmt.Sprintf("AVMatrix UDP socket bound to :%d", rx)); l.Key != "logUdpBound" ||
		rgbAvmParams(l) != fmt.Sprintf(`{"name":"AVMatrix","port":%d}`, rx) {
		t.Fatalf("socket: %+v", l)
	}
	if l := rgbAvmFindLog(t, logs, "AVMatrix respondió ✓"); l.Type != "success" || l.Key != "logDeviceAnswered" ||
		rgbAvmParams(l) != `{"name":"AVMatrix"}` {
		t.Fatalf("respondió: %+v", l)
	}
	if l := rgbAvmFindLog(t, logs, "Auto-mapeados 4 inputs → cámaras"); l.Key != "logAutoMapped" || l.Type != "success" ||
		rgbAvmParams(l) != `{"n":4}` {
		t.Fatalf("auto-mapeo: %+v", l)
	}

	// Corte: IN2 a PGM (el PVW sigue en IN2: la 2 no se apaga) y después IN3 a PVW.
	tc.reset()
	sw.SetPgm(2)
	tc.waitPosts(t, "program 2")
	sw.SetPvw(3)
	tc.waitPosts(t, "program 2", "preview 3")

	// Nuevo en la 2.0: con 4 entradas, la 5 (en la HVS0402U, el generador de patrones) es «nada»,
	// aunque input_5 tenga cámara por otra marca (la 1.5 encendía la 5).
	tc.reset()
	sw.SetPgm(5)
	tc.waitPosts(t, "clear 2")
	tc.quiet(t, 200*time.Millisecond)

	// DESCONECTAR apaga lo que encendió en un solo pedido y suelta el puerto.
	tc.reset()
	e.Disconnect()
	tc.waitPosts(t, "clear [3]")
	if e.IsConnected() {
		t.Fatal("sigue conectado")
	}
	l2, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: rx})
	if err != nil {
		t.Fatalf("el puerto quedó tomado: %v", err)
	}
	l2.Close()
}

// FTB: apaga todo y queda apagado mientras dure, aunque los volcados de cada segundo traigan PGM y
// PVW. Al apagarlo vuelve lo que está al aire en ese momento. Se prueba con un volcado que incluye el
// estado del FTB y con uno que no (no se sabe cuál hace el equipo real).
func TestAVMatrixFTB(t *testing.T) {
	for _, dump := range []bool{false, true} {
		t.Run(fmt.Sprintf("volcado con FTB=%v", dump), func(t *testing.T) {
			t.Cleanup(avmatrixKeepalive.set(40 * time.Millisecond))
			tc := newFakeTallyComm(t)
			sw, _ := newAVMatrixSim(t)
			sw.SetDumpFTB(dump)
			e := newTestEngine(t, tc.URL)
			if err := e.Connect(avmatrixCfg(e, 4)); err != nil {
				t.Fatal(err)
			}
			tc.waitPosts(t, "program 1", "preview 2")
			tc.reset()
			sw.SetFTB(true)
			tc.waitPosts(t, "clear 1", "clear 2")
			// En la 1.5 el volcado siguiente volvía a encender la 1 en menos de 1 s.
			tc.quiet(t, 300*time.Millisecond)
			// Un corte durante el FTB se recuerda sin encender nada.
			sw.SetPgm(3)
			tc.quiet(t, 200*time.Millisecond)
			sw.SetFTB(false)
			tc.waitPosts(t, "clear 1", "clear 2", "program 3", "preview 2")
			tc.quiet(t, 200*time.Millisecond)
		})
	}
}

// Al apagar el FTB se pide la sincronía: lo que cambió sin avisar llega en el momento.
func TestAVMatrixFTBResync(t *testing.T) {
	t.Cleanup(avmatrixKeepalive.set(time.Hour)) // sin sincronías periódicas
	tc := newFakeTallyComm(t)
	sw, _ := newAVMatrixSim(t)
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(avmatrixCfg(e, 4)); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	sw.SetFTB(true)
	tc.waitPosts(t, "program 1", "preview 2", "clear 1", "clear 2")
	tc.reset()
	sw.SetState(3, 4) // cambia sin empujar
	sw.SetFTB(false)
	// Primero vuelve lo último que se sabía (1 y 2); la sincronía trae 3 y 4.
	tc.waitPosts(t, "program 1", "preview 2", "program 3", "preview 4")
	n := 0
	for _, f := range sw.Received() {
		if bytes.Equal(f, avmSyncFrame) {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("sincronías: %d, esperaba 2 (al conectar y al salir del FTB)", n)
	}
}

// Sin respuesta en el tiempo límite: el error de la 1.5, nada conectado y el puerto libre.
func TestAVMatrixNoAnswer(t *testing.T) {
	t.Cleanup(avmatrixConnWait.set(300 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw, rx := newAVMatrixSim(t)
	sw.SetSilent(true)
	e := newTestEngine(t, tc.URL)
	err := e.Connect(avmatrixCfg(e, 4))
	want := fmt.Sprintf("Timeout — el switcher no respondió en :%d. Verifica IP y conectividad LAN.", rx)
	if err == nil || err.Error() != want {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
	l, lerr := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: rx})
	if lerr != nil {
		t.Fatalf("el puerto quedó tomado: %v", lerr)
	}
	l.Close()
	if len(tc.got()) != 0 {
		t.Fatalf("mandó tally: %v", tc.got())
	}
}

// Nuevo en la 2.0: el equipo contesta, pero con tramas que no se pueden leer: no queda «conectado»
// (la 1.5 se daba por conectada con cualquier paquete y el tally no andaba nunca).
func TestAVMatrixBadFrames(t *testing.T) {
	t.Cleanup(avmatrixConnWait.set(300 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw, _ := newAVMatrixSim(t)
	sw.SetBadChecksum(true)
	e := newTestEngine(t, tc.URL)
	err := e.Connect(avmatrixCfg(e, 4))
	if err == nil || !strings.Contains(err.Error(), "ninguna trama fue válida (3 paquetes)") {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
}

// Sin RX por el tiempo límite: falla a oscuras y reconecta solo.
func TestAVMatrixLostAndReconnect(t *testing.T) {
	t.Cleanup(avmatrixKeepalive.set(30 * time.Millisecond))
	t.Cleanup(avmatrixRxTimeout.set(200 * time.Millisecond))
	t.Cleanup(avmatrixConnWait.set(300 * time.Millisecond))
	tc := newFakeTallyComm(t)
	sw, _ := newAVMatrixSim(t)
	e := newTestEngine(t, tc.URL)
	if err := e.Connect(avmatrixCfg(e, 4)); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "program 1", "preview 2")
	tc.reset()
	// En un runner cargado (Windows en el CI) el corte por silencio puede llegar antes de SetSilent: la línea
	// se busca en todo lo que salió desde acá.
	antes := drainEvents(e)
	sw.SetSilent(true)
	tc.waitPosts(t, "clear [1 2]")
	waitFor(t, "desconectado", func() bool { return !e.IsConnected() })
	l := rgbAvmFindLog(t, rgbAvmLogs(append(antes, drainEvents(e)...)), "AVMatrix: sin RX por 12s — desconectando")
	if l.Type != "warn" || l.Key != "logNoAnswer" || rgbAvmParams(l) != `{"name":"AVMatrix","secs":12}` {
		t.Fatalf("línea de silencio: %+v", l)
	}
	sw.SetSilent(false)
	waitFor(t, "reconectado", e.IsConnected)
	tc.waitPosts(t, "clear [1 2]", "program 1", "preview 2")
}

// PROBAR: contesta con las entradas configuradas, no queda conectado, no manda nada a TallyComm,
// suelta el puerto y no cambia la configuración.
func TestAVMatrixProbe(t *testing.T) {
	tc := newFakeTallyComm(t)
	_, rx := newAVMatrixSim(t)
	e := newTestEngine(t, tc.URL)
	r := e.Probe("avmatrix", "127.0.0.1", 0, nil)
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
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: rx})
	if err != nil {
		t.Fatalf("la prueba dejó el puerto tomado: %v", err)
	}
	l.Close()
	if c := e.testConfig(); c.Switcher != "obs" || c.AvmatrixHost != "192.168.1.110" {
		t.Fatalf("la prueba cambió la configuración: %s %s", c.Switcher, c.AvmatrixHost)
	}
}

// addrInUse: el error del puerto ocupado. Windows lo dice con otras palabras (WSAEADDRINUSE, 10048).
func addrInUse(err error) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && (errno == syscall.EADDRINUSE || (runtime.GOOS == "windows" && errno == 10048)) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "address already in use") || strings.Contains(msg, "Only one usage of each socket address")
}

// El puerto de escucha ocupado: CONECTAR falla con ese error.
func TestAVMatrixPortBusy(t *testing.T) {
	tc := newFakeTallyComm(t)
	_, rx := newAVMatrixSim(t)
	busy, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: rx})
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	e := newTestEngine(t, tc.URL)
	err = e.Connect(avmatrixCfg(e, 4))
	if !addrInUse(err) {
		t.Fatalf("error: %v", err)
	}
	if e.IsConnected() {
		t.Fatal("quedó conectado")
	}
}

// Entradas: 1 a 16 (40 → 16, -3 → 1). El auto-mapeo llega solo hasta la cámara 8.
func TestAVMatrixInputs(t *testing.T) {
	for _, c := range []struct{ cfg, want, mapped int }{{16, 16, 8}, {40, 16, 8}, {-3, 1, 1}, {6, 6, 6}} {
		t.Run(fmt.Sprint(c.cfg), func(t *testing.T) {
			tc := newFakeTallyComm(t)
			sw, _ := newAVMatrixSim(t)
			e := newTestEngine(t, tc.URL)
			if err := e.Connect(avmatrixCfg(e, c.cfg)); err != nil {
				t.Fatal(err)
			}
			st := e.Status()
			if n := len(st["scenes"].([]Scene)); n != c.want {
				t.Fatalf("entradas: %d", n)
			}
			m := e.mappingCopy()
			if len(m) != c.mapped || (c.mapped == 8 && (m["input_8"] != 8 || m["input_9"] != 0)) {
				t.Fatalf("mapeo: %v", m)
			}
			rgbAvmFindLog(t, rgbAvmLogs(drainEvents(e)), fmt.Sprintf("Auto-mapeados %d inputs → cámaras", c.mapped))
			if c.want == 16 {
				// La 9 existe pero no tiene cámara: al pasar a PGM se apaga la 1 y no se enciende nada.
				tc.waitPosts(t, "program 1", "preview 2")
				tc.reset()
				sw.SetPgm(9)
				tc.waitPosts(t, "clear 1")
			}
		})
	}
}

// Tramas: armado y validación como la 1.5.
func TestAVMatrixFrames(t *testing.T) {
	if f := avmatrixPack(0xFE, 0x01); !bytes.Equal(f, avmSyncFrame) {
		t.Fatalf("sincronía: % X", f)
	}
	if f := avmatrixPack(0xFF, 0x01); !bytes.Equal(f, avmPingFrame) {
		t.Fatalf("ping: % X", f)
	}
	// 12 [03]: largo 11, suma 5A+0B+02+12+03 = 0x7C.
	pgm3 := []byte{0x5A, 0x0B, 0x00, 0x00, 0x00, 0x00, 0x02, 0x12, 0x03, 0x7C, 0xDD}
	if cmd, p, ok := avmatrixFrame(pgm3); !ok || cmd != 0x12 || !bytes.Equal(p, []byte{3}) {
		t.Fatalf("12 [03]: %x %x %v", cmd, p, ok)
	}
	bad := func(i int, v byte) []byte {
		f := append([]byte(nil), pgm3...)
		f[i] = v
		return f
	}
	for name, f := range map[string][]byte{
		"suma":   bad(9, 0x7D),
		"inicio": bad(0, 0x5B),
		"fin":    bad(10, 0xDC),
		"largo":  bad(1, 0x0C),
		"corta":  pgm3[:9],
	} {
		if _, _, ok := avmatrixFrame(f); ok {
			t.Fatalf("aceptó una trama con %s mal", name)
		}
	}
}

// Nuevo en la 2.0: solo cuenta lo que llega de la dirección configurada.
func TestAVMatrixOnlyFromDevice(t *testing.T) {
	a := &avmatrix{dst: &net.UDPAddr{IP: net.IPv4(192, 168, 1, 110), Port: 19523}}
	if !a.fromDevice(&net.UDPAddr{IP: net.ParseIP("192.168.1.110"), Port: 19523}) {
		t.Fatal("rechazó al equipo")
	}
	if a.fromDevice(&net.UDPAddr{IP: net.ParseIP("192.168.1.111"), Port: 19523}) {
		t.Fatal("aceptó otra dirección")
	}
}
