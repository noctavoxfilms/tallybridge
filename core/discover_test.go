package core

// Pruebas de la búsqueda (BUSCAR). Los equipos falsos contestan en 127.0.0.1 y están escritos a partir
// de discover.js de la 1.5.15 y de cada protocolo, no del código de discover.go: las tramas y los
// saludos esperados están armados a mano acá. Ninguna prueba usa la red real (con Hosts no se consulta
// Bonjour ni se recorre la red; la prueba de Bonjour le pregunta a un equipo falso).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// ── Ayudas ──────────────────────────────────────────────────────

// discTShort acorta las esperas para que las pruebas sean rápidas.
func discTShort(t *testing.T, connect, reply, udp time.Duration) {
	t.Helper()
	t.Cleanup(discConnectTimeout.set(connect))
	t.Cleanup(discReplyTimeout.set(reply))
	t.Cleanup(discUDPWait.set(udp))
}

// discTTCP: un servidor TCP en 127.0.0.1 que atiende cada conexión con handle. count dice cuántas hubo.
type discTTCP struct {
	port  int
	mu    sync.Mutex
	n     int
	conns []net.Conn
}

func (s *discTTCP) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

func discTServeTCP(t *testing.T, handle func(c net.Conn)) *discTTCP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &discTTCP{port: ln.Addr().(*net.TCPAddr).Port}
	var wg sync.WaitGroup
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.n++
			s.conns = append(s.conns, c)
			s.mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				handle(c)
			}()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		s.mu.Lock()
		for _, c := range s.conns {
			_ = c.Close()
		}
		s.mu.Unlock()
		wg.Wait()
	})
	return s
}

// discTReadUntil lee hasta que done diga que ya está todo, o hasta que el otro lado corte.
func discTReadUntil(c net.Conn, done func([]byte) bool) []byte {
	var buf []byte
	tmp := make([]byte, 1024)
	for !done(buf) {
		n, err := c.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			break
		}
	}
	return buf
}

// discTUDP: un equipo UDP en 127.0.0.1. Anota lo que recibe y contesta con handle.
type discTUDP struct {
	conn *net.UDPConn
	port int
	mu   sync.Mutex
	got  [][]byte
}

func (s *discTUDP) received() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]byte(nil), s.got...)
}

func discTServeUDP(t *testing.T, handle func(s *discTUDP, msg []byte, from *net.UDPAddr)) *discTUDP {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s := &discTUDP{conn: c, port: c.LocalAddr().(*net.UDPAddr).Port}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 65536)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			msg := append([]byte(nil), buf[:n]...)
			s.mu.Lock()
			s.got = append(s.got, msg)
			s.mu.Unlock()
			if handle != nil {
				handle(s, msg, from)
			}
		}
	}()
	t.Cleanup(func() { _ = c.Close(); <-done })
	return s
}

// discTHTTP: un servidor HTTP. got anota «MÉTODO ruta» de cada pedido y si pidió cerrar la conexión.
type discTHTTP struct {
	port int
	mu   sync.Mutex
	got  []string
}

func (s *discTHTTP) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.got...)
}

func discTServeHTTP(t *testing.T, h http.HandlerFunc) *discTHTTP {
	t.Helper()
	s := &discTHTTP{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.got = append(s.got, fmt.Sprintf("%s %s close=%v host=%s ua=%q enc=%q", r.Method, r.URL.Path, r.Close, r.Host,
			r.Header.Get("User-Agent"), r.Header.Get("Accept-Encoding")))
		s.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	s.port, _ = strconv.Atoi(u.Port())
	return s
}

// discTClosedPort: un puerto TCP donde no escucha nadie.
func discTClosedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return p
}

// discTFreeUDPPort: un puerto UDP libre (para el que escucha las respuestas de la AVMatrix).
func discTFreeUDPPort(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	p := c.LocalAddr().(*net.UDPAddr).Port
	_ = c.Close()
	return p
}

// discTCRC: CRC-16/MODBUS (polinomio 0xA001 reflejado, valor inicial 0xFFFF).
func discTCRC(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, c := range b {
		crc ^= uint16(c)
		for i := 0; i < 8; i++ {
			lsb := crc & 1
			crc >>= 1
			if lsb == 1 {
				crc ^= 0xA001
			}
		}
	}
	return crc
}

// discTGSP: una trama de la Osee: EB A6 00 <largo = JSON + 2, LE> <JSON> <CRC LE>.
func discTGSP(js string) []byte {
	n := len(js) + 2
	b := []byte{0xEB, 0xA6, 0x00, byte(n), byte(n >> 8)}
	b = append(b, js...)
	crc := discTCRC(b)
	return append(b, byte(crc), byte(crc>>8))
}

// discTWSText: un mensaje de texto WebSocket del servidor (sin máscara).
func discTWSText(payload string) []byte {
	b := []byte{0x81}
	if len(payload) < 126 {
		b = append(b, byte(len(payload)))
	} else {
		b = append(b, 126, byte(len(payload)>>8), byte(len(payload)))
	}
	return append(b, payload...)
}

func discTHeaderEnd(b []byte) bool { return bytes.Contains(b, []byte("\r\n\r\n")) }

// Los saludos de discover.js, copiados de ahí byte a byte.
var (
	discTOseeHello = discTGSP(`{"id":"deviceName","type":"get"}`)
	discTATEMHello = []byte{0x10, 0x14, 0x53, 0xab, 0x00, 0x00, 0x00, 0x00, 0x00, 0x3a, 0x00, 0x00,
		0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	discTRGBHello = []byte("<T00006866010000CF>")                                            // 0x68+0x66+0x01 = 0xCF
	discTAVMSync  = []byte{0x5A, 0x0B, 0x00, 0x00, 0x00, 0x00, 0x02, 0xFE, 0x01, 0x66, 0xDD} // suma de los 9 primeros = 0x166
)

func discTObsHello(port int) string {
	return "GET / HTTP/1.1\r\nHost: 127.0.0.1:" + strconv.Itoa(port) + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: VGFsbHlCcmlkZ2UgYnVzY2E=\r\nSec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Protocol: obswebsocket.json\r\n\r\n"
}

const discTObs101 = "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
	"Sec-WebSocket-Accept: x\r\nSec-WebSocket-Protocol: obswebsocket.json\r\n\r\n"

// Equipos falsos que sí contestan como la marca.

func discTOsee(t *testing.T, name string, got *[]byte, mu *sync.Mutex) *discTTCP {
	return discTServeTCP(t, func(c net.Conn) {
		req := discTReadUntil(c, func(b []byte) bool { return len(b) >= len(discTOseeHello) })
		mu.Lock()
		*got = req
		mu.Unlock()
		// Primero una trama de otra cosa; el nombre llega partido en dos envíos.
		_, _ = c.Write(discTGSP(`{"id":"pgmIndex","type":"pus","value":[1]}`))
		f := discTGSP(`{"id":"deviceName","type":"res","value":["` + name + `"]}`)
		_, _ = c.Write(f[:9])
		time.Sleep(20 * time.Millisecond)
		_, _ = c.Write(f[9:])
		discTReadUntil(c, func([]byte) bool { return false }) // hasta que corte
	})
}

func discTVmix(t *testing.T, reply []string, got *[]byte, mu *sync.Mutex) *discTTCP {
	return discTServeTCP(t, func(c net.Conn) {
		req := discTReadUntil(c, func(b []byte) bool { return bytes.HasSuffix(b, []byte("\r\n")) })
		mu.Lock()
		*got = req
		mu.Unlock()
		for _, r := range reply {
			_, _ = c.Write([]byte(r))
			time.Sleep(20 * time.Millisecond)
		}
		discTReadUntil(c, func([]byte) bool { return false })
	})
}

func discTObs(t *testing.T, version string, auth bool, got *[]string, mu *sync.Mutex) *discTTCP {
	return discTServeTCP(t, func(c net.Conn) {
		req := discTReadUntil(c, discTHeaderEnd)
		mu.Lock()
		*got = append(*got, string(req))
		mu.Unlock()
		d := `{"obsWebSocketVersion":"` + version + `","rpcVersion":1}`
		if auth {
			d = `{"obsWebSocketVersion": "` + version + `","rpcVersion":1,"authentication":{"challenge":"+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY=","salt":"lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI="}}`
		}
		_, _ = c.Write(append([]byte(discTObs101), discTWSText(`{"op":0,"d":`+d+`}`)...))
		discTReadUntil(c, func([]byte) bool { return false })
	})
}

// ── Encuentra cada marca ────────────────────────────────────────

func TestDiscoverFindsEachBrand(t *testing.T) {
	discTShort(t, 800*time.Millisecond, 1200*time.Millisecond, 300*time.Millisecond)
	var mu sync.Mutex
	var oseeGot, vmixGot []byte
	var obsGot []string
	osee := discTOsee(t, "Duet 8 ISO", &oseeGot, &mu)
	vmix := discTVmix(t, []string{"VERSION OK 27.0.0.49\r\n"}, &vmixGot, &mu)
	obs := discTObs(t, "5.5.2", true, &obsGot, &mu)
	roland := discTServeHTTP(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tally/1/status" {
			_, _ = io.WriteString(w, "onair")
			return
		}
		http.NotFound(w, r)
	})
	tri := discTServeHTTP(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/version" {
			w.Header().Set("Content-Type", "text/xml")
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><version><product_name> TriCaster Mini 4K </product_name><product_version>8-1</product_version></version>`)
			return
		}
		http.NotFound(w, r)
	})
	atem := discTServeUDP(t, func(s *discTUDP, m []byte, from *net.UDPAddr) {
		// Un ATEM contesta desde su puerto 9910 con un paquete de 20 bytes.
		_, _ = s.conn.WriteToUDP([]byte{0x10, 0x14, 0x7a, 0x1d, 0, 0, 0, 0, 0, 0x3a, 0, 0, 0x02, 0, 0, 0, 0, 0, 0, 0}, from)
	})
	rgb := discTServeUDP(t, func(s *discTUDP, m []byte, from *net.UDPAddr) {
		_, _ = s.conn.WriteToUDP([]byte("<F00006866010000CF>"), from)
	})
	rx := discTFreeUDPPort(t)
	avm := discTServeUDP(t, func(s *discTUDP, m []byte, from *net.UDPAddr) {
		// La AVMatrix contesta al puerto fijo de respuestas, no al de origen.
		frame := []byte{0x5A, 12, 0, 0, 0, 0, 2, 0xFE, 0x81, 0x01, 0xAA, 0xDD}
		_, _ = s.conn.WriteToUDP(frame, &net.UDPAddr{IP: from.IP, Port: rx})
	})

	ports := map[string]int{"osee": osee.port, "vmix": vmix.port, "obs": obs.port, "roland": roland.port,
		"tricaster": tri.port, "atem": atem.port, "rgblink": rgb.port, "avmatrix": avm.port}
	r, err := discover(DiscoverOptions{Hosts: []string{"127.0.0.1"}, Ports: ports, AvmatrixRxPort: rx})
	if err != nil {
		t.Fatal(err)
	}
	h := "127.0.0.1"
	want := []Found{
		{Switcher: "osee", Host: h, Label: "Duet 8 ISO"},
		{Switcher: "atem", Host: h, Label: "ATEM"},
		{Switcher: "vmix", Host: h, Port: vmix.port, Label: "vMix 27.0.0.49"},
		{Switcher: "obs", Host: h, Port: obs.port, Label: "OBS · WebSocket 5.5.2", Password: true},
		{Switcher: "roland", Host: h, Port: roland.port, Label: "Roland Smart Tally"},
		{Switcher: "tricaster", Host: h, Port: tri.port, Label: "TriCaster Mini 4K"},
		{Switcher: "rgblink", Host: h, Port: rgb.port, Label: "RGBlink mini"},
		{Switcher: "avmatrix", Host: h, Label: "AVMatrix"},
	}
	if !reflect.DeepEqual(r.Found, want) {
		t.Fatalf("encontrado:\n%+v\nesperado:\n%+v", r.Found, want)
	}
	if r.Hosts != 1 || r.Blocked || r.Notes == nil || len(r.Notes) != 0 || r.Networks == nil {
		t.Fatalf("resultado: hosts=%d blocked=%v notes=%v networks=%v", r.Hosts, r.Blocked, r.Notes, r.Networks)
	}

	// Cada equipo recibió solo el saludo de lectura de la 1.5, una vez.
	mu.Lock()
	if !bytes.Equal(oseeGot, discTOseeHello) {
		t.Errorf("osee recibió % x", oseeGot)
	}
	if string(vmixGot) != "VERSION\r\n" {
		t.Errorf("vmix recibió %q", vmixGot)
	}
	if len(obsGot) != 1 || obsGot[0] != discTObsHello(obs.port) {
		t.Errorf("obs recibió %q", obsGot)
	}
	mu.Unlock()
	if g := roland.requests(); len(g) != 1 || g[0] != fmt.Sprintf(`GET /tally/1/status close=true host=127.0.0.1:%d ua="" enc=""`, roland.port) {
		t.Errorf("roland recibió %q", g)
	}
	if g := tri.requests(); len(g) != 1 || g[0] != fmt.Sprintf(`GET /v1/version close=true host=127.0.0.1:%d ua="" enc=""`, tri.port) {
		t.Errorf("tricaster recibió %q", g)
	}
	for name, c := range map[string]struct {
		s    *discTUDP
		want []byte
	}{"atem": {atem, discTATEMHello}, "rgblink": {rgb, discTRGBHello}, "avmatrix": {avm, discTAVMSync}} {
		if g := c.s.received(); len(g) != 1 || !bytes.Equal(g[0], c.want) {
			t.Errorf("%s recibió % x", name, g)
		}
	}
	if osee.count() != 1 || vmix.count() != 1 || obs.count() != 1 {
		t.Errorf("conexiones: osee=%d vmix=%d obs=%d", osee.count(), vmix.count(), obs.count())
	}

	// El JSON tiene los nombres de la 1.5 (la ventana lee found, networks, blocked, notes, ms, password,
	// otherSubnet). Sin «port» en la Osee, el ATEM ni la AVMatrix; nada interno a la vista.
	b, _ := json.Marshal(r)
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"found", "networks", "hosts", "blocked", "notes", "ms"} {
		if _, ok := out[k]; !ok {
			t.Errorf("falta %q en %s", k, b)
		}
	}
	list := out["found"].([]any)
	first := list[0].(map[string]any)
	if _, ok := first["port"]; ok || first["switcher"] != "osee" {
		t.Errorf("osee: %v", first)
	}
	if o := list[3].(map[string]any); o["password"] != true || o["port"] != float64(obs.port) {
		t.Errorf("obs: %v", o)
	}
	if strings.Contains(string(b), "otherSubnet") || strings.Contains(string(b), "bonjour") {
		t.Errorf("JSON: %s", b)
	}
}

// Variantes que también cuentan: una Osee sin nombre, OBS sin contraseña, un Roland con espacios, un
// TriCaster con contraseña y un vMix que contesta en dos partes.
func TestDiscoverVariants(t *testing.T) {
	discTShort(t, 800*time.Millisecond, 1200*time.Millisecond, 300*time.Millisecond)
	var mu sync.Mutex
	var vmixGot []byte
	var obsGot []string
	osee := discTServeTCP(t, func(c net.Conn) {
		discTReadUntil(c, func(b []byte) bool { return len(b) >= len(discTOseeHello) })
		_, _ = c.Write(discTGSP(`{"id":"pgmIndex","type":"pus","value":[1]}`))
		_, _ = c.Write(discTGSP(`{"id":"deviceName","type":"res","value":[""]}`)) // nombre vacío: no vale
		// y corta: con tramas de la Osee pero sin nombre, es una GoStream.
	})
	vmix := discTVmix(t, []string{"VERSION O", "K 28.0.0.1 \r\n"}, &vmixGot, &mu)
	obs := discTObs(t, "5.4.2", false, &obsGot, &mu)
	roland := discTServeHTTP(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, " ONAIR \r\n")
	})
	tri := discTServeHTTP(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("WWW-Authenticate", `Digest realm="x"`)
		w.Header().Add("WWW-Authenticate", `Basic realm="LivePanel"`) // en el segundo, como lo une Node
		w.WriteHeader(401)
	})
	ports := map[string]int{"osee": osee.port, "vmix": vmix.port, "obs": obs.port, "roland": roland.port, "tricaster": tri.port}
	r, err := discover(DiscoverOptions{Brands: []string{"osee", "vmix", "obs", "roland", "tricaster"},
		Hosts: []string{"127.0.0.1"}, Ports: ports})
	if err != nil {
		t.Fatal(err)
	}
	h := "127.0.0.1"
	want := []Found{
		{Switcher: "osee", Host: h, Label: "GoStream"},
		{Switcher: "vmix", Host: h, Port: vmix.port, Label: "vMix 28.0.0.1"},
		{Switcher: "obs", Host: h, Port: obs.port, Label: "OBS · WebSocket 5.4.2"},
		{Switcher: "roland", Host: h, Port: roland.port, Label: "Roland Smart Tally"},
		{Switcher: "tricaster", Host: h, Port: tri.port, Label: "TriCaster", Password: true},
	}
	if !reflect.DeepEqual(r.Found, want) {
		t.Fatalf("encontrado:\n%+v\nesperado:\n%+v", r.Found, want)
	}
}

// ── Lo que no es una switcher no aparece ────────────────────────

func TestDiscoverIgnoresWhatIsNotASwitcher(t *testing.T) {
	discTShort(t, 300*time.Millisecond, 300*time.Millisecond, 300*time.Millisecond)
	type round struct {
		name           string
		osee, obs      func(c net.Conn)
		roland, tri    http.HandlerFunc
		atem, rgb, avm func(s *discTUDP, m []byte, from *net.UDPAddr)
		vmixClosed     bool
	}
	silent := func(c net.Conn) { discTReadUntil(c, func([]byte) bool { return false }) }
	rounds := []round{
		{
			name: "callados, cerrados y respuestas de otra cosa",
			osee: silent, // acepta y no contesta: se agota el tiempo
			obs: func(c net.Conn) {
				discTReadUntil(c, discTHeaderEnd)
				_, _ = io.WriteString(c, "HTTP/1.1 400 Bad Request\r\n\r\n")
			},
			roland: func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "hello") },
			tri: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("WWW-Authenticate", `Basic realm="router"`)
				w.WriteHeader(401)
			},
			// Un ATEM de verdad contesta 20 bytes: 8 no alcanzan.
			atem: func(s *discTUDP, m []byte, from *net.UDPAddr) { _, _ = s.conn.WriteToUDP(make([]byte, 8), from) },
			// Contesta desde otro puerto: no es el RGBlink al que se le preguntó.
			rgb: func(s *discTUDP, m []byte, from *net.UDPAddr) {
				o, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
				if err == nil {
					_, _ = o.WriteToUDP([]byte("<F00006866010000CF>"), from)
					_ = o.Close()
				}
			},
			// Largo equivocado: no es una trama de la AVMatrix.
			avm: func(s *discTUDP, m []byte, from *net.UDPAddr) {
				_, _ = s.conn.WriteToUDP([]byte{0x5A, 13, 0, 0, 0, 0, 2, 0xFE, 0x81, 0x01, 0xAA, 0xDD}, from)
			},
			vmixClosed: true,
		},
		{
			name: "casi",
			osee: func(c net.Conn) {
				discTReadUntil(c, func(b []byte) bool { return len(b) >= len(discTOseeHello) })
				_, _ = c.Write([]byte{0xEB, 0xA6, 0x00, 0x05, 0x00, 'h', 'o', 'l', 'a', 0x00}) // no es JSON
				_, _ = c.Write([]byte("basura"))
			},
			// 101 pero sin el saludo de obs-websocket.
			obs: func(c net.Conn) {
				discTReadUntil(c, discTHeaderEnd)
				_, _ = io.WriteString(c, discTObs101)
				discTReadUntil(c, func([]byte) bool { return false })
			},
			// Una redirección no se sigue (Node tampoco): quien la siguiera encontraría un «onair».
			roland: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/x" {
					_, _ = io.WriteString(w, "onair")
					return
				}
				http.Redirect(w, r, "/x", http.StatusFound)
			},
			tri:  func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "<html>ok</html>") },
			atem: func(s *discTUDP, m []byte, from *net.UDPAddr) {},
			rgb:  func(s *discTUDP, m []byte, from *net.UDPAddr) { _, _ = s.conn.WriteToUDP([]byte("<F>"), from) },
			avm: func(s *discTUDP, m []byte, from *net.UDPAddr) {
				_, _ = s.conn.WriteToUDP([]byte{0x5A, 12, 0, 0, 0, 0, 2, 0xFE, 0x81, 0x01, 0xAA, 0xDE}, from)
			},
		},
	}
	for _, rd := range rounds {
		t.Run(rd.name, func(t *testing.T) {
			osee := discTServeTCP(t, rd.osee)
			obs := discTServeTCP(t, rd.obs)
			vmixPort := discTClosedPort(t)
			if !rd.vmixClosed {
				vmixPort = discTServeTCP(t, func(c net.Conn) {
					discTReadUntil(c, func(b []byte) bool { return bytes.HasSuffix(b, []byte("\r\n")) })
					_, _ = io.WriteString(c, "VERSION ER no\r\n")
				}).port
			}
			roland := discTServeHTTP(t, rd.roland)
			tri := discTServeHTTP(t, rd.tri)
			atem := discTServeUDP(t, rd.atem)
			rgb := discTServeUDP(t, rd.rgb)
			avm := discTServeUDP(t, rd.avm)
			ports := map[string]int{"osee": osee.port, "vmix": vmixPort, "obs": obs.port, "roland": roland.port,
				"tricaster": tri.port, "atem": atem.port, "rgblink": rgb.port, "avmatrix": avm.port}
			r, err := discover(DiscoverOptions{Hosts: []string{"127.0.0.1"}, Ports: ports, AvmatrixRxPort: discTFreeUDPPort(t)})
			if err != nil {
				t.Fatal(err)
			}
			if r.Found == nil || len(r.Found) != 0 {
				t.Fatalf("no debía encontrar nada: %+v", r.Found)
			}
			// Se les preguntó a todos.
			if osee.count() != 1 || obs.count() != 1 || len(roland.requests()) != 1 || len(tri.requests()) != 1 ||
				len(atem.received()) != 1 || len(rgb.received()) != 1 || len(avm.received()) != 1 {
				t.Fatalf("no se les preguntó a todos")
			}
		})
	}
}

// ── Qué marcas se buscan ────────────────────────────────────────

func TestDiscoverBrandsFilter(t *testing.T) {
	discTShort(t, 300*time.Millisecond, 300*time.Millisecond, 200*time.Millisecond)
	var mu sync.Mutex
	var vmixGot, oseeGot []byte
	vmix := discTVmix(t, []string{"VERSION OK 27.0.0.49\r\n"}, &vmixGot, &mu)
	osee := discTOsee(t, "Duet", &oseeGot, &mu)
	atem := discTServeUDP(t, nil)
	ports := map[string]int{"vmix": vmix.port, "osee": osee.port, "atem": atem.port}

	// Solo vMix, y una dirección repetida se prueba una vez.
	r, _ := discover(DiscoverOptions{Brands: []string{"vmix"}, Hosts: []string{"127.0.0.1", "127.0.0.1"}, Ports: ports})
	if len(r.Found) != 1 || r.Found[0].Switcher != "vmix" || r.Hosts != 1 || vmix.count() != 1 {
		t.Fatalf("solo vmix: %+v hosts=%d conexiones=%d", r.Found, r.Hosts, vmix.count())
	}
	if osee.count() != 0 || len(atem.received()) != 0 {
		t.Fatal("se le preguntó a una marca que no se pidió")
	}

	// Una marca que no existe: no se busca nada (como en la 1.5).
	r, _ = discover(DiscoverOptions{Brands: []string{"nada"}, Hosts: []string{"127.0.0.1"}, Ports: ports})
	if len(r.Found) != 0 || vmix.count() != 1 || osee.count() != 0 || len(atem.received()) != 0 {
		t.Fatalf("marca inexistente: %+v", r.Found)
	}
}

// Con Hosts (aunque sea vacío) no se prueba 127.0.0.1 aparte ni se consulta Bonjour.
func TestDiscoverEmptyHostsSkipsThisComputer(t *testing.T) {
	discTShort(t, 300*time.Millisecond, 300*time.Millisecond, 100*time.Millisecond)
	var mu sync.Mutex
	var vmixGot []byte
	var obsGot []string
	vmix := discTVmix(t, []string{"VERSION OK 27.0.0.49\r\n"}, &vmixGot, &mu)
	obs := discTObs(t, "5.5.2", false, &obsGot, &mu)
	r, err := discover(DiscoverOptions{Hosts: []string{}, Ports: map[string]int{"vmix": vmix.port, "obs": obs.port},
		AvmatrixRxPort: discTFreeUDPPort(t)})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Found) != 0 || r.Hosts != 0 || vmix.count() != 0 || obs.count() != 0 {
		t.Fatalf("encontrado %+v, vmix=%d obs=%d", r.Found, vmix.count(), obs.count())
	}
}

// El puerto de respuestas de la AVMatrix ya está tomado: la búsqueda sigue y deja el aviso.
func TestDiscoverAvmatrixPortBusy(t *testing.T) {
	discTShort(t, 300*time.Millisecond, 300*time.Millisecond, 200*time.Millisecond)
	hold, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Close()
	avm := discTServeUDP(t, nil)
	r, _ := discover(DiscoverOptions{Brands: []string{"avmatrix"}, Hosts: []string{"127.0.0.1"},
		Ports: map[string]int{"avmatrix": avm.port}, AvmatrixRxPort: hold.LocalAddr().(*net.UDPAddr).Port})
	if !reflect.DeepEqual(r.Notes, []string{"avmatrix-port-busy"}) || len(r.Found) != 0 || len(avm.received()) != 0 {
		t.Fatalf("notes=%v found=%+v recibido=%d", r.Notes, r.Found, len(avm.received()))
	}
}

// Un equipo que manda un cuerpo HTTP sin fin no cuelga la búsqueda (en la 1.5 sí).
func TestDiscoverHTTPWithoutEnd(t *testing.T) {
	discTShort(t, 300*time.Millisecond, 400*time.Millisecond, 100*time.Millisecond)
	srv := discTServeTCP(t, func(c net.Conn) {
		discTReadUntil(c, discTHeaderEnd)
		if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\n\r\n"); err != nil {
			return
		}
		for i := 0; i < 200; i++ { // unos 10 s; nunca se queda callado 300 ms
			if _, err := io.WriteString(c, "tricaster "); err != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	t0 := time.Now()
	r, _ := discover(DiscoverOptions{Brands: []string{"tricaster"}, Hosts: []string{"127.0.0.1"},
		Ports: map[string]int{"tricaster": srv.port}})
	if took := time.Since(t0); took > 3*time.Second {
		t.Fatalf("tardó %v", took)
	}
	if len(r.Found) != 0 {
		t.Fatalf("encontrado %+v", r.Found)
	}
}

// ── Bonjour y esta computadora ──────────────────────────────────

// discTName: un nombre DNS sin comprimir.
func discTName(labels ...string) []byte {
	var b []byte
	for _, l := range labels {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0)
}

// discTMDNSAnswer: la respuesta de un equipo Blackmagic a la pregunta por _blackmagic._tcp.local: repite
// la pregunta, un PTR a «<instance>._blackmagic._tcp.local» y un TXT con los textos, con nombres
// comprimidos como los manda mDNSResponder.
func discTMDNSAnswer(instance string, txt ...string) []byte {
	b := []byte{0, 0, 0x84, 0, 0, 1, 0, 1, 0, 0, 0, 1}
	b = append(b, discTName("_blackmagic", "_tcp", "local")...) // en el byte 12
	b = append(b, 0, 12, 0, 1)
	b = append(b, 0xC0, 12, 0, 12, 0, 1, 0, 0, 0, 10) // PTR, TTL 10
	rdata := append([]byte{byte(len(instance))}, instance...)
	rdata = append(rdata, 0xC0, 12)
	inst := len(b) + 2
	b = append(b, byte(len(rdata)>>8), byte(len(rdata)))
	b = append(b, rdata...)
	b = append(b, 0xC0|byte(inst>>8), byte(inst), 0, 16, 0x80, 1, 0, 0, 0x11, 0x94) // TXT
	var td []byte
	for _, s := range txt {
		td = append(td, byte(len(s)))
		td = append(td, s...)
	}
	b = append(b, byte(len(td)>>8), byte(len(td)))
	return append(b, td...)
}

var discTMDNSQuery = append([]byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0},
	append(discTName("_blackmagic", "_tcp", "local"), 0, 12, 0, 1)...)

// Recorriendo la red: OBS y vMix se prueban también en 127.0.0.1 (si ya estaban en la lista quedan una
// vez), y el ATEM toma el nombre que da por Bonjour.
func TestDiscoverBonjourAndThisComputer(t *testing.T) {
	discTShort(t, 300*time.Millisecond, 600*time.Millisecond, 300*time.Millisecond)
	var mu sync.Mutex
	var vmixGot []byte
	var obsGot []string
	vmix := discTVmix(t, []string{"VERSION OK 27.0.0.49\r\n"}, &vmixGot, &mu)
	obs := discTObs(t, "5.5.2", false, &obsGot, &mu)
	atem := discTServeUDP(t, func(s *discTUDP, m []byte, from *net.UDPAddr) {
		_, _ = s.conn.WriteToUDP(make([]byte, 20), from)
	})
	bonjour := discTServeUDP(t, func(s *discTUDP, m []byte, from *net.UDPAddr) {
		// Primero un HyperDeck (no es un ATEM), después el ATEM. Las claves llegan con mayúsculas.
		_, _ = s.conn.WriteToUDP(discTMDNSAnswer("Deck", "txtvers=1", "Class=HyperDeck", "name=Deck"), from)
		_, _ = s.conn.WriteToUDP(discTMDNSAnswer("ATEM 2 ME", "txtvers=1", "Class=AtemSwitcher",
			"Name=ATEM 2 M/E Studio", "sin igual", "=vacío"), from)
	})
	env := discEnv{
		lan:      discLAN{hosts: []string{"127.0.0.1"}, nets: []discNet{{base: 0x0A630000, last: 0x0A6300FF}}},
		scanLAN:  true,
		mdnsAddr: "127.0.0.1:" + strconv.Itoa(bonjour.port),
	}
	r := discoverWith(DiscoverOptions{Brands: []string{"atem", "obs", "vmix"},
		Ports: map[string]int{"atem": atem.port, "obs": obs.port, "vmix": vmix.port}}, env)
	h := "127.0.0.1"
	want := []Found{
		{Switcher: "atem", Host: h, Label: "ATEM 2 M/E Studio"},
		{Switcher: "vmix", Host: h, Port: vmix.port, Label: "vMix 27.0.0.49"},
		{Switcher: "obs", Host: h, Port: obs.port, Label: "OBS · WebSocket 5.5.2"},
	}
	if !reflect.DeepEqual(r.Found, want) {
		t.Fatalf("encontrado:\n%+v\nesperado:\n%+v", r.Found, want)
	}
	if !reflect.DeepEqual(r.Networks, []string{"10.99.0.0/24"}) || r.Hosts != 1 {
		t.Fatalf("networks=%v hosts=%d", r.Networks, r.Hosts)
	}
	// Una conexión por la red y otra por «esta computadora».
	if obs.count() != 2 || vmix.count() != 2 {
		t.Fatalf("conexiones: obs=%d vmix=%d", obs.count(), vmix.count())
	}
	// Dos preguntas (al empezar y a los 400 ms), las dos iguales a la de la 1.5.
	q := bonjour.received()
	if len(q) != 2 || !bytes.Equal(q[0], discTMDNSQuery) || !bytes.Equal(q[1], discTMDNSQuery) {
		t.Fatalf("preguntas de Bonjour: % x", q)
	}
}

// ── Unir, marcar y ordenar ──────────────────────────────────────

func TestDiscoverFinish(t *testing.T) {
	in := []Found{
		{Switcher: "avmatrix", Host: "192.168.0.9", Label: "AVMatrix"},
		{Switcher: "osee", Host: "192.168.0.10", Label: "B"},
		{Switcher: "atem", Host: "192.168.0.200", Label: "ATEM"},
		{Switcher: "obs", Host: "192.168.0.5", Port: 4455, Label: "OBS · WebSocket 5.5.2", Password: true},
		{Switcher: "osee", Host: "192.168.0.9", Label: "A"},
		{Switcher: "atem", Host: "192.168.0.200", Label: "Estudio", bonjour: true}, // después: gana Bonjour
		{Switcher: "atem", Host: "192.168.10.240", Label: "ATEM de fábrica", bonjour: true},
		{Switcher: "atem", Host: "192.168.10.240", Label: "ATEM"}, // después de Bonjour: no lo pisa
		{Switcher: "obs", Host: "127.0.0.1", Port: 4455, Label: "OBS · WebSocket 5.4.0"},
		{Switcher: "obs", Host: "192.168.0.5", Port: 4455, Label: "otro"}, // repetido: queda el primero
		{Switcher: "vmix", Host: "192.168.0.100", Port: 8099, Label: "vMix 27"},
		{Switcher: "vmix", Host: "192.168.0.20", Port: 8099, Label: "vMix 26"},
		{Switcher: "tricaster", Host: "192.168.0.30", Port: 80, Label: "TriCaster"},
		{Switcher: "roland", Host: "192.168.0.30", Port: 80, Label: "Roland Smart Tally"},
		{Switcher: "rgblink", Host: "192.168.0.40", Port: 1000, Label: "RGBlink mini"},
		{Switcher: "atem", Host: "192.168.0.201", Label: "Mini", bonjour: true},
		{Switcher: "atem", Host: "192.168.0.201", Label: "Otro", bonjour: true}, // el primero no dice «ATEM»
	}
	nets := []discNet{{base: 0xC0A80000, last: 0xC0A800FF}}
	want := []Found{
		{Switcher: "osee", Host: "192.168.0.9", Label: "A"},
		{Switcher: "osee", Host: "192.168.0.10", Label: "B"},
		{Switcher: "atem", Host: "192.168.0.200", Label: "Estudio"},
		{Switcher: "atem", Host: "192.168.0.201", Label: "Mini"},
		{Switcher: "atem", Host: "192.168.10.240", Label: "ATEM de fábrica", OtherSubnet: true},
		{Switcher: "vmix", Host: "192.168.0.20", Port: 8099, Label: "vMix 26"},
		{Switcher: "vmix", Host: "192.168.0.100", Port: 8099, Label: "vMix 27"},
		{Switcher: "obs", Host: "127.0.0.1", Port: 4455, Label: "OBS · WebSocket 5.4.0"},
		{Switcher: "obs", Host: "192.168.0.5", Port: 4455, Label: "OBS · WebSocket 5.5.2", Password: true},
		{Switcher: "roland", Host: "192.168.0.30", Port: 80, Label: "Roland Smart Tally"},
		{Switcher: "tricaster", Host: "192.168.0.30", Port: 80, Label: "TriCaster"},
		{Switcher: "rgblink", Host: "192.168.0.40", Port: 1000, Label: "RGBlink mini"},
		{Switcher: "avmatrix", Host: "192.168.0.9", Label: "AVMatrix"},
	}
	if got := discFinish(in, nets, true); !reflect.DeepEqual(got, want) {
		t.Fatalf("recorriendo la red:\n%+v\nesperado:\n%+v", got, want)
	}
	// Con Hosts fijos no se marca nada como de otra red.
	want[4].OtherSubnet = false
	if got := discFinish(in, nets, false); !reflect.DeepEqual(got, want) {
		t.Fatalf("con Hosts:\n%+v", got)
	}
	if got := discFinish(nil, nil, true); got == nil || len(got) != 0 {
		t.Fatalf("vacío: %#v", got)
	}
}

// ── Las redes locales ───────────────────────────────────────────

func TestDiscoverNetworksFrom(t *testing.T) {
	m := func(s string) net.IPMask { return net.IPMask(net.ParseIP(s).To4()) }
	lan := discNetworksFrom([]discIfAddr{
		{ip: net.ParseIP("192.168.0.23"), mask: m("255.255.255.0")},
		{ip: net.ParseIP("192.168.0.40"), mask: m("255.255.255.0")},   // otra interfaz en la misma red
		{ip: net.ParseIP("10.1.2.3"), mask: m("255.255.0.0")},         // más grande que /24: su /24
		{ip: net.ParseIP("172.16.5.130"), mask: m("255.255.255.128")}, // más chica: se respeta
		{ip: net.ParseIP("172.32.0.1"), mask: m("255.255.255.0")},     // no es privada
		{ip: net.ParseIP("8.8.8.8"), mask: m("255.255.255.0")},
		{ip: net.ParseIP("127.0.0.1"), mask: m("255.0.0.0"), internal: true},
		{ip: net.ParseIP("fe80::1"), mask: net.CIDRMask(64, 128)},
		{ip: net.ParseIP("10.8.0.6"), mask: m("255.255.255.255")},       // VPN: la red aparece, sin direcciones
		{ip: net.ParseIP("192.168.1.5")},                                // sin máscara: /24
		{ip: net.ParseIP("172.16.5.200"), mask: net.CIDRMask(120, 128)}, // máscara de 16 bytes, /24 que pisa la /25
	})
	var cidrs []string
	for _, n := range lan.nets {
		cidrs = append(cidrs, n.cidr())
	}
	wantNets := []string{"192.168.0.0/24", "10.1.2.0/24", "172.16.5.128/25", "10.8.0.6/32", "192.168.1.0/24", "172.16.5.0/24"}
	if !reflect.DeepEqual(cidrs, wantNets) {
		t.Fatalf("redes: %v", cidrs)
	}
	seen := map[string]bool{}
	for _, h := range lan.hosts {
		if seen[h] {
			t.Fatalf("%s está dos veces", h)
		}
		seen[h] = true
	}
	// 252 + 253 + 124 + 0 + 253 + 128 (172.16.5.1-128; de la .129 a la .254 ya estaban).
	if len(lan.hosts) != 1010 {
		t.Fatalf("%d direcciones", len(lan.hosts))
	}
	for h, want := range map[string]bool{
		"192.168.0.1": true, "192.168.0.254": true, "192.168.0.0": false, "192.168.0.255": false,
		"192.168.0.23": false, "192.168.0.40": false, "10.1.2.1": true, "10.1.3.1": false,
		"172.16.5.129": true, "172.16.5.130": false, "172.16.5.200": false, "172.16.5.1": true,
		"10.8.0.6": false, "192.168.1.5": false, "192.168.1.6": true, "172.32.0.2": false, "8.8.8.9": false,
	} {
		if seen[h] != want {
			t.Errorf("%s: %v", h, seen[h])
		}
	}
	if lan.hosts[0] != "192.168.0.1" {
		t.Errorf("primera: %s", lan.hosts[0])
	}
	for h, want := range map[string]bool{"192.168.0.5": true, "192.168.0.0": false, "192.168.0.255": false,
		"192.168.10.240": false, "172.16.5.10": true, "un-nombre": false} {
		if discInNets(h, lan.nets) != want {
			t.Errorf("discInNets(%s) != %v", h, want)
		}
	}
	if l := discNetworksFrom(nil); l.hosts != nil || l.nets != nil {
		t.Fatalf("sin interfaces: %+v", l)
	}
}

// ── Rechazos de macOS ───────────────────────────────────────────

func discTUnreachable() error {
	return &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.EHOSTUNREACH)}
}

func TestDiscoverBlockedRule(t *testing.T) {
	var s discStats
	s.note(discTUnreachable(), 10*time.Millisecond)                                                           // cuenta
	s.note(discTUnreachable(), 250*time.Millisecond)                                                          // tarde: no
	s.note(&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.EHOSTDOWN)}, time.Millisecond) // apagado: no
	s.note(&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}, time.Millisecond)
	s.note(errors.New("EHOSTUNREACH"), time.Millisecond) // solo el texto: no
	if s.refusedFast.Load() != 1 {
		t.Fatalf("contados: %d", s.refusedFast.Load())
	}
	for _, c := range []struct {
		tries, refused int64
		want           bool
	}{{0, 0, false}, {19, 19, false}, {20, 16, true}, {20, 15, false}, {100, 80, true}, {100, 79, false}, {300, 300, true}} {
		var x discStats
		x.tries.Store(c.tries)
		x.refusedFast.Store(c.refused)
		if x.blocked() != c.want {
			t.Errorf("%d intentos, %d rechazos: %v", c.tries, c.refused, !c.want)
		}
	}
}

// De punta a punta: cada conexión TCP y HTTP cuenta, y con 20 o más casi todas rechazadas al instante
// la búsqueda dice Blocked.
func TestDiscoverBlockedByMacOS(t *testing.T) {
	tcpBrands := []string{"osee", "vmix", "obs", "roland", "tricaster"} // sin UDP: nada sale a la red
	hosts := func(n int) []string {
		var h []string
		for i := 0; i < n; i++ {
			h = append(h, fmt.Sprintf("127.0.0.%d", i+2))
		}
		return h
	}
	cases := []struct {
		name  string
		hosts int
		err   error
		delay time.Duration
		want  bool
	}{
		{"20 intentos rechazados al instante", 4, discTUnreachable(), 0, true},
		{"solo 15 intentos", 3, discTUnreachable(), 0, false},
		{"equipos apagados", 4, &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.EHOSTDOWN)}, 0, false},
		{"rechazos lentos", 4, discTUnreachable(), 250 * time.Millisecond, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var mu sync.Mutex
			calls := 0
			old := discDial
			discDial = func(network, addr string, timeout time.Duration) (net.Conn, error) {
				mu.Lock()
				calls++
				mu.Unlock()
				time.Sleep(c.delay)
				return nil, c.err
			}
			t.Cleanup(func() { discDial = old })
			r, _ := discover(DiscoverOptions{Brands: tcpBrands, Hosts: hosts(c.hosts)})
			if r.Blocked != c.want || calls != c.hosts*5 || len(r.Found) != 0 {
				t.Fatalf("blocked=%v intentos=%d encontrado=%+v", r.Blocked, calls, r.Found)
			}
		})
	}
}

// ── Lectores y paquetes ─────────────────────────────────────────

func TestDiscoverReadOsee(t *testing.T) {
	name := discTGSP(`{"id":"deviceName","type":"res","value":["GoStream Duet"]}`)
	cases := []struct {
		name  string
		buf   []byte
		final bool
		want  string // "" = nada
	}{
		{"nombre", name, false, "GoStream Duet"},
		{"tramas rotas antes", append([]byte{0xEB, 0xA6, 0, 0, 0, 0xEB, 0xA6, 0, 1, 0, 'x'}, name...), false, "GoStream Duet"},
		{"basura antes", append([]byte("xx\xEB"), name...), false, "GoStream Duet"},
		{"trama a medias", name[:len(name)-1], true, ""},
		{"null es JSON", discTGSP(`null`), false, ""},
		{"null al final", discTGSP(`null`), true, "GoStream"},
		{"nombre vacío", discTGSP(`{"id":"deviceName","value":[""]}`), true, "GoStream"},
		{"nombre numérico", discTGSP(`{"id":"deviceName","value":[42]}`), false, "42"},
		{"cero no vale", discTGSP(`{"id":"deviceName","value":[0]}`), false, ""},
		{"ID con mayúsculas", discTGSP(`{"ID":"deviceName","value":["x"]}`), false, ""},
		{"value sin lista", discTGSP(`{"id":"deviceName","value":"x"}`), false, ""},
		{"no es JSON", discTGSP(`{hola`), true, ""},
		{"vacío", nil, true, ""},
	}
	for _, c := range cases {
		h := discReadOsee(c.buf, c.final)
		got := ""
		if h != nil {
			got = h.label
		}
		if got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestDiscoverReadObsAndVmix(t *testing.T) {
	hello := discTWSText(`{"op":0,"d":{"obsWebSocketVersion"` + "\v:\xa0" + `"5.0.1","rpcVersion":1}}`)
	if h := discReadObs(append([]byte(discTObs101), hello...), false); h == nil || h.label != "OBS · WebSocket 5.0.1" || h.password {
		t.Errorf("obs: %+v", h)
	}
	if h := discReadObs(append([]byte("HTTP/1.0 101 x\r\n\r\n"), hello...), false); h != nil {
		t.Errorf("obs con HTTP/1.0: %+v", h)
	}
	if h := discReadVmix([]byte("VERSION OK 27.0.0.49\xa0\r\n"), false); h == nil || h.label != "vMix 27.0.0.49" {
		t.Errorf("vmix: %+v", h)
	}
	if h := discReadVmix([]byte("VERSION OK \r\n"), true); h != nil {
		t.Errorf("vmix sin versión: %+v", h)
	}
}

func TestDiscoverMDNS(t *testing.T) {
	if q := discMDNSQuery("_blackmagic._tcp.local"); !bytes.Equal(q, discTMDNSQuery) {
		t.Fatalf("pregunta: % x", q)
	}
	pkt := discTMDNSAnswer("ATEM Mini", "txtvers=1", "Class=AtemSwitcher", "name=ATEM Mini Pro ISO", "protocol version=2.30")
	want := map[string]string{"txtvers": "1", "class": "AtemSwitcher", "name": "ATEM Mini Pro ISO", "protocol version": "2.30"}
	if got := discMDNSTxt(pkt); !reflect.DeepEqual(got, want) {
		t.Fatalf("TXT: %v", got)
	}
	// Cortado en cualquier punto: no se cae y devuelve lo que alcanzó a leer.
	for i := 0; i < len(pkt); i++ {
		_ = discMDNSTxt(pkt[:i])
	}
	if got := discMDNSTxt(pkt[:len(pkt)-3]); got["class"] != "AtemSwitcher" {
		t.Fatalf("cortado al final: %v", got)
	}
	if got := discMDNSTxt([]byte{1, 2, 3}); len(got) != 0 {
		t.Fatalf("corto: %v", got)
	}
}
