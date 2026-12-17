package core

// Búsqueda de switchers en la red (BUSCAR): la versión en Go de discover.js de la 1.5.15.
//
// Cada marca se reconoce por su propio protocolo y no por un puerto abierto: un 80 abierto es
// cualquier cosa, un /tally/1/status que contesta «onair» es un Roland. Todo es de solo lectura:
// ningún paquete cambia nada en un equipo (son los mismos saludos y consultas que usa la conexión).
//
// Se recorre la subred de cada interfaz con IP privada, nunca más de 254 direcciones por interfaz, y
// este mismo equipo (127.0.0.1) para OBS y vMix. Los ATEM además se buscan por Bonjour, que los
// encuentra aunque tengan una IP de otra subred (el caso típico: un ATEM recién sacado de la caja,
// con su 192.168.10.240 de fábrica, en una red 192.168.0.x).
//
// macOS (15 o más nuevo) pide el permiso de «Red local» la primera vez. Si está denegado, cada
// conexión a la red local falla al instante con EHOSTUNREACH, mientras que un equipo apagado
// simplemente no contesta y se agota el tiempo: eso se cuenta y vuelve como Blocked.
//
// Lo que depende del equipo real se dejó igual que en la 1.5 (qué respuesta cuenta como un ATEM, un
// RGBlink o una AVMatrix, las pistas del TriCaster, la consulta de Bonjour). Los cambios a propósito
// están marcados con «Nuevo en la 2.0».

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"net"
	"net/http"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

// Found: una switcher encontrada. Los campos y sus nombres JSON son los de la 1.5.
type Found struct {
	Switcher string `json:"switcher"`
	Host     string `json:"host"`
	// Port: solo en las marcas a las que la 1.5 se lo ponía (vMix, OBS, Roland, TriCaster, RGBlink).
	Port  int    `json:"port,omitempty"`
	Label string `json:"label,omitempty"`
	// Password: el equipo pide contraseña (OBS con autenticación, TriCaster que contesta 401/403).
	Password bool `json:"password,omitempty"`
	// OtherSubnet: está fuera de las redes de esta computadora (un ATEM visto solo por Bonjour). La
	// ventana muestra el aviso y no deja usarlo.
	OtherSubnet bool `json:"otherSubnet,omitempty"`
	// bonjour: vino por Bonjour (su nombre gana al «ATEM» genérico). No sale en el JSON.
	bonjour bool
}

type DiscoverOptions struct {
	// Brands: las marcas a buscar. Vacío = todas. Una marca que no existe se ignora (si todas son así,
	// no se busca nada, como en la 1.5).
	Brands []string
	// Para las pruebas: direcciones fijas en vez de la red local. Con Hosts (aunque sea una lista
	// vacía) no se prueba 127.0.0.1 aparte, no se consulta Bonjour y no se marca OtherSubnet.
	Hosts []string
	// Para las pruebas: puertos de cada marca («osee», «atem»…) en vez de los de fábrica.
	Ports map[string]int
	// AVMatrix contesta a un puerto UDP fijo (19522); en las pruebas se cambia. 0 = el de fábrica.
	AvmatrixRxPort int
}

type DiscoverResult struct {
	Found []Found `json:"found"`
	// Networks: las redes recorridas, como «192.168.0.0/24».
	Networks []string `json:"networks"`
	// Hosts: cuántas direcciones se probaron.
	Hosts int `json:"hosts"`
	// Blocked: casi todo se rechazó al instante: es macOS (permiso de Red local), no la red.
	Blocked bool `json:"blocked"`
	// Notes: avisos para la ventana. Hoy solo «avmatrix-port-busy» (el puerto 19522 ya está en uso).
	Notes []string `json:"notes"`
	Ms    int64    `json:"ms"`
}

// El orden de la lista de resultados (el de la 1.5). No es el orden de Switchers.
var discBrands = []string{"osee", "atem", "vmix", "obs", "roland", "tricaster", "rgblink", "avmatrix"}

// Los puertos de fábrica de cada marca.
var discPorts = map[string]int{
	"osee": 19010, "vmix": 8099, "obs": 4455, "roland": 80, "tricaster": 80,
	"atem": 9910, "rgblink": 1000, "avmatrix": 19523,
}

const (
	discAvmatrixRxPort = 19522
	discMDNSGroup      = "224.0.0.251:5353"
	discLocalHost      = "127.0.0.1"
	discTCPMaxBuf      = 65536                  // más que esto no es un saludo: se decide con lo que hay
	discHTTPMaxBody    = 8192                   // del cuerpo HTTP se miran los primeros 8 KiB
	discUDPBatch       = 32                     // saludos UDP por tanda
	discUDPBatchPause  = 5 * time.Millisecond   // pausa entre tandas
	discMDNSResend     = 400 * time.Millisecond // la consulta de Bonjour se repite una vez
	discMDNSExtra      = 500 * time.Millisecond // Bonjour espera esto más que los barridos UDP
	discFastRefusal    = 200 * time.Millisecond // un rechazo en menos de esto es macOS, no la red
	discBlockedMinTry  = 20                     // con menos intentos no se decide que macOS bloquea
	discBlockedShare   = 0.8                    // y tienen que ser rechazos rápidos el 80 % o más
)

// Variables y no constantes: las pruebas las acortan.
var (
	discConnectTimeout = newDur(800 * time.Millisecond)  // en una red local un equipo contesta en milisegundos
	discReplyTimeout   = newDur(1200 * time.Millisecond) // después de conectar, para que conteste al saludo
	discUDPWait        = newDur(1500 * time.Millisecond) // después del último saludo UDP
	discHostsAtOnce    = newInt(30)                      // hasta 5 conexiones por equipo: unas 150 a la vez
)

// discDial abre una conexión TCP. Las pruebas la cambian para simular el rechazo de macOS; la búsqueda
// no deja nada corriendo al volver, así que cambiarla entre búsquedas es seguro.
var discDial = func(network, addr string, timeout time.Duration) (net.Conn, error) {
	return (&net.Dialer{Timeout: timeout}).Dial(network, addr)
}

// discEnv: lo que la búsqueda toma de la computadora. Las pruebas pasan uno armado a mano.
type discEnv struct {
	lan discLAN
	// scanLAN: se recorre la red de verdad (no hay Hosts): se prueba 127.0.0.1, se consulta Bonjour y
	// se marca OtherSubnet.
	scanLAN  bool
	mdnsAddr string // adonde va la consulta de Bonjour
}

func discover(opts DiscoverOptions) (DiscoverResult, error) {
	lan, err := discLocalNetworks()
	if err != nil {
		return DiscoverResult{Found: []Found{}, Networks: []string{}, Notes: []string{}},
			fmt.Errorf("No se pudieron leer las interfaces de red: %w", err)
	}
	return discoverWith(opts, discEnv{lan: lan, scanLAN: opts.Hosts == nil, mdnsAddr: discMDNSGroup}), nil
}

func discoverWith(opts DiscoverOptions, env discEnv) DiscoverResult {
	t0 := time.Now()
	brands := discPickBrands(opts.Brands)
	has := func(b string) bool { return brands[b] }
	ports := make(map[string]int, len(discPorts))
	for k, v := range discPorts {
		ports[k] = v
	}
	for k, v := range opts.Ports {
		ports[k] = v
	}
	hosts := env.lan.hosts
	if opts.Hosts != nil {
		hosts = discUnique(opts.Hosts)
	}
	st := &discStats{}
	col := &discCollector{}
	var notes []string
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer discRecover()
			f()
		}()
	}

	// TCP y HTTP: cada dirección, hasta 30 a la vez.
	if has("osee") || has("vmix") || has("obs") || has("roland") || has("tricaster") {
		run(func() {
			discPool(hosts, discHostsAtOnce.get(), func(host string) {
				discProbeHost(host, has, ports, st, col)
			})
		})
	}

	// OBS y vMix suelen correr en esta misma computadora. No cuentan para Blocked (127.0.0.1 no es la
	// red local).
	if env.scanLAN {
		local := &discStats{}
		if has("obs") {
			run(func() {
				if h := discTCPTalk(discLocalHost, ports["obs"], discObsHello(discLocalHost, ports["obs"]), discReadObs, local); h != nil {
					col.add(Found{Switcher: "obs", Host: discLocalHost, Port: ports["obs"], Label: h.label, Password: h.password})
				}
			})
		}
		if has("vmix") {
			run(func() {
				if h := discTCPTalk(discLocalHost, ports["vmix"], []byte("VERSION\r\n"), discReadVmix, local); h != nil {
					col.add(Found{Switcher: "vmix", Host: discLocalHost, Port: ports["vmix"], Label: h.label})
				}
			})
		}
	}

	// UDP: se manda el saludo a cada dirección y se juntan las respuestas.
	if has("atem") {
		atemPort := ports["atem"]
		run(func() {
			list, _ := discUDPSweep(hosts, atemPort, discATEMHello, 0, func(m []byte, from *net.UDPAddr) string {
				if from.Port == atemPort && len(m) >= 12 {
					return "ATEM"
				}
				return ""
			})
			for _, f := range list {
				col.add(Found{Switcher: "atem", Host: f.Host, Label: f.Label})
			}
		})
		if env.scanLAN {
			run(func() { col.add(discBonjour(env.mdnsAddr)...) })
		}
	}
	if has("rgblink") {
		rgbPort := ports["rgblink"]
		run(func() {
			list, _ := discUDPSweep(hosts, rgbPort, discRGBlinkHello(), 0, func(m []byte, from *net.UDPAddr) string {
				if from.Port == rgbPort && len(m) >= 4 {
					return "RGBlink mini"
				}
				return ""
			})
			for _, f := range list {
				col.add(Found{Switcher: "rgblink", Host: f.Host, Port: rgbPort, Label: f.Label})
			}
		})
	}
	if has("avmatrix") {
		rx := opts.AvmatrixRxPort
		if rx == 0 {
			rx = discAvmatrixRxPort
		}
		run(func() {
			// La AVMatrix contesta a un puerto fijo y desde cualquier puerto: no se mira el de origen.
			list, code := discUDPSweep(hosts, ports["avmatrix"], discAvmatrixSync(), rx, func(m []byte, _ *net.UDPAddr) string {
				if discIsAvmatrixFrame(m) {
					return "AVMatrix"
				}
				return ""
			})
			if code == "EADDRINUSE" {
				notes = append(notes, "avmatrix-port-busy") // solo esta goroutine escribe notes
			}
			for _, f := range list {
				col.add(Found{Switcher: "avmatrix", Host: f.Host, Label: f.Label})
			}
		})
	}

	wg.Wait()

	if notes == nil {
		notes = []string{}
	}
	networks := make([]string, 0, len(env.lan.nets))
	for _, n := range env.lan.nets {
		networks = append(networks, n.cidr())
	}
	return DiscoverResult{
		Found:    discFinish(col.list, env.lan.nets, env.scanLAN),
		Networks: networks,
		Hosts:    len(hosts),
		Blocked:  st.blocked(),
		Notes:    notes,
		Ms:       time.Since(t0).Milliseconds(),
	}
}

// discPickBrands: las marcas pedidas que existen; todas si no se pidió ninguna.
func discPickBrands(want []string) map[string]bool {
	out := map[string]bool{}
	if len(want) == 0 {
		want = discBrands
	}
	for _, b := range want {
		for _, x := range discBrands {
			if b == x {
				out[b] = true
			}
		}
	}
	return out
}

// discUnique quita las direcciones repetidas y conserva el orden.
//
// Nuevo en la 2.0: en la 1.5, dos interfaces en redes que se pisan (10.0.0.5/24 y 10.0.0.130/25)
// hacían probar dos veces las mismas direcciones (y contarlas dos veces en Hosts y en Blocked).
func discUnique(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, h := range list {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

// discProbeHost: los sondeos TCP y HTTP de una dirección, todos a la vez.
func discProbeHost(host string, has func(string) bool, ports map[string]int, st *discStats, col *discCollector) {
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer discRecover()
			f()
		}()
	}
	if has("osee") {
		run(func() {
			hello := gspPack(gspCmd{ID: "deviceName", Type: "get"})
			if h := discTCPTalk(host, ports["osee"], hello, discReadOsee, st); h != nil {
				col.add(Found{Switcher: "osee", Host: host, Label: h.label}) // sin puerto, como la 1.5
			}
		})
	}
	if has("vmix") {
		run(func() {
			if h := discTCPTalk(host, ports["vmix"], []byte("VERSION\r\n"), discReadVmix, st); h != nil {
				col.add(Found{Switcher: "vmix", Host: host, Port: ports["vmix"], Label: h.label})
			}
		})
	}
	if has("obs") {
		run(func() {
			if h := discTCPTalk(host, ports["obs"], discObsHello(host, ports["obs"]), discReadObs, st); h != nil {
				col.add(Found{Switcher: "obs", Host: host, Port: ports["obs"], Label: h.label, Password: h.password})
			}
		})
	}
	if has("roland") {
		run(func() {
			if f, ok := discCheckRoland(host, ports["roland"], st); ok {
				col.add(f)
			}
		})
	}
	if has("tricaster") {
		run(func() {
			if f, ok := discCheckTriCaster(host, ports["tricaster"], st); ok {
				col.add(f)
			}
		})
	}
	wg.Wait()
}

// discPool corre fn sobre cada elemento, n a la vez. Un error en uno no frena a los demás (la 1.5
// también los ignoraba).
func discPool(items []string, n int, fn func(string)) {
	if n < 1 {
		n = 1
	}
	if n > len(items) {
		n = len(items)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(items) {
					return
				}
				func() {
					defer discRecover()
					fn(items[i])
				}()
			}
		}()
	}
	wg.Wait()
}

type discCollector struct {
	mu   sync.Mutex
	list []Found
}

func (c *discCollector) add(f ...Found) {
	c.mu.Lock()
	c.list = append(c.list, f...)
	c.mu.Unlock()
}

// discPanics: Nuevo en la 2.0 (C1-15). Un panic en una goroutine de la búsqueda no cierra la app ni
// frena a los demás sondeos (como un error de conexión, en discPool): se anota acá y Engine.Discover lo
// pasa al registro. La búsqueda es una a la vez (Engine.discovering).
var discPanics struct {
	sync.Mutex
	list []string
}

// discRecover: con defer al empezar cada goroutine de la búsqueda.
func discRecover() {
	if r := recover(); r != nil {
		discPanics.Lock()
		discPanics.list = append(discPanics.list, fmt.Sprint(r))
		discPanics.Unlock()
	}
}

// discTakePanics devuelve los panics anotados y vacía la lista.
func discTakePanics() []string {
	discPanics.Lock()
	defer discPanics.Unlock()
	out := discPanics.list
	discPanics.list = nil
	return out
}

// discFinish deja una entrada por marca y dirección, marca lo que está fuera de las redes locales y
// ordena por marca (el orden de la 1.5) y por dirección.
//
// Un mismo equipo puede aparecer dos veces (un ATEM por el saludo y por Bonjour): queda el primero,
// salvo que el que llega después venga de Bonjour y el que estaba diga solo «ATEM»: entonces gana el
// nombre de Bonjour. Así el resultado es el mismo llegue primero quien llegue.
func discFinish(found []Found, nets []discNet, markOther bool) []Found {
	out := make([]Found, 0, len(found))
	at := map[string]int{}
	for _, f := range found {
		k := f.Switcher + "|" + f.Host
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			out = append(out, f)
			continue
		}
		if f.bonjour && out[i].Label == "ATEM" {
			out[i] = discMerge(out[i], f)
		}
	}
	for i := range out {
		out[i].bonjour = false
		if markOther && out[i].Host != discLocalHost && !discInNets(out[i].Host, nets) {
			out[i].OtherSubnet = true
		}
	}
	rank := func(sw string) int {
		for i, b := range discBrands {
			if b == sw {
				return i
			}
		}
		return -1
	}
	sort.SliceStable(out, func(a, b int) bool {
		ra, rb := rank(out[a].Switcher), rank(out[b].Switcher)
		if ra != rb {
			return ra < rb
		}
		na, _ := discIP(out[a].Host)
		nb, _ := discIP(out[b].Host)
		return na < nb
	})
	return out
}

// discMerge: {...prev, ...f} de la 1.5. Lo que f no trae (puerto, contraseña) queda del anterior.
func discMerge(prev, f Found) Found {
	m := f
	if m.Port == 0 {
		m.Port = prev.Port
	}
	if !m.Password {
		m.Password = prev.Password
	}
	return m
}

// ── Redes locales ───────────────────────────────────────────────

type discNet struct{ base, last uint32 }

func (n discNet) cidr() string {
	return fmt.Sprintf("%s/%d", discIPString(n.base), 32-bits.Len32(n.last-n.base))
}

type discLAN struct {
	hosts []string
	nets  []discNet
}

// discIfAddr: una dirección IPv4 de una interfaz. internal = la interfaz de loopback.
type discIfAddr struct {
	ip       net.IP
	mask     net.IPMask
	internal bool
}

// discLocalNetworks lee las interfaces encendidas y conectadas (las mismas que veía Node).
func discLocalNetworks() (discLAN, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return discLAN{}, err
	}
	var addrs []discIfAddr
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagRunning == 0 {
			continue
		}
		list, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range list {
			switch v := a.(type) {
			case *net.IPNet:
				addrs = append(addrs, discIfAddr{ip: v.IP, mask: v.Mask, internal: ifc.Flags&net.FlagLoopback != 0})
			case *net.IPAddr:
				addrs = append(addrs, discIfAddr{ip: v.IP, internal: ifc.Flags&net.FlagLoopback != 0})
			}
		}
	}
	return discNetworksFrom(addrs), nil
}

// discNetworksFrom arma las redes a recorrer: solo IPv4 privadas (10/8, 172.16/12 y 192.168/16), una
// red más grande que /24 se recorta a la /24 de la propia dirección, y las direcciones propias no se
// prueban.
func discNetworksFrom(addrs []discIfAddr) discLAN {
	mine := map[uint32]bool{}
	var nets []discNet
	for _, a := range addrs {
		ip4 := a.ip.To4()
		if ip4 == nil || a.internal {
			continue
		}
		self := binary.BigEndian.Uint32(ip4)
		if !discPrivate(self) {
			continue
		}
		mine[self] = true
		mask := uint32(0xFFFFFF00) // sin máscara: /24, como la 1.5
		switch len(a.mask) {
		case 4:
			mask = binary.BigEndian.Uint32(a.mask)
		case 16:
			mask = binary.BigEndian.Uint32(a.mask[12:])
		}
		if mask < 0xFFFFFF00 {
			mask = 0xFFFFFF00
		}
		base := self & mask
		last := base | ^mask
		dup := false
		for _, n := range nets {
			if n.base == base {
				dup = true
				break
			}
		}
		if !dup {
			nets = append(nets, discNet{base: base, last: last})
		}
	}
	var hosts []string
	seen := map[uint32]bool{}
	for _, n := range nets {
		for x := n.base + 1; x < n.last; x++ {
			if !mine[x] && !seen[x] { // seen: ver discUnique
				seen[x] = true
				hosts = append(hosts, discIPString(x))
			}
		}
	}
	return discLAN{hosts: hosts, nets: nets}
}

func discPrivate(n uint32) bool { return n>>24 == 10 || n>>20 == 0xAC1 || n>>16 == 0xC0A8 }

// discInNets: la dirección está dentro de alguna red (sin contar la de red ni la de difusión).
func discInNets(host string, nets []discNet) bool {
	n, ok := discIP(host)
	if !ok {
		return false
	}
	for _, x := range nets {
		if n > x.base && n < x.last {
			return true
		}
	}
	return false
}

// discIP convierte «192.168.0.5» en un número. ok = false si no es una IPv4 (entonces ordena como 0).
func discIP(s string) (uint32, bool) {
	ip := net.ParseIP(s).To4()
	if ip == nil {
		return 0, false
	}
	return binary.BigEndian.Uint32(ip), true
}

func discIPString(n uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", n>>24, n>>16&255, n>>8&255, n&255)
}

// ── Rechazos de macOS ───────────────────────────────────────────

// discStats cuenta los intentos TCP y HTTP y los que macOS rechazó al instante.
type discStats struct {
	tries, refusedFast atomic.Int64
}

// note anota un error de conexión: cuenta si es EHOSTUNREACH y llegó en menos de 200 ms.
func (s *discStats) note(err error, took time.Duration) {
	if took < discFastRefusal && discHostUnreachable(err) {
		s.refusedFast.Add(1)
	}
}

// blocked: 20 intentos o más y el 80 % o más rechazados al instante: es macOS, no la red.
func (s *discStats) blocked() bool {
	t := s.tries.Load()
	return t >= discBlockedMinTry && float64(s.refusedFast.Load()) >= float64(t)*discBlockedShare
}

func discHostUnreachable(err error) bool {
	var en syscall.Errno
	if !errors.As(err, &en) {
		return false
	}
	// En Windows el código es WSAEHOSTUNREACH (10065); Node lo llamaba EHOSTUNREACH igual.
	return en == syscall.EHOSTUNREACH || (runtime.GOOS == "windows" && en == 10065)
}

// discErrCode: el nombre del error como lo daba Node («EADDRINUSE»), o su texto.
func discErrCode(err error) string {
	var en syscall.Errno
	if errors.As(err, &en) && (en == syscall.EADDRINUSE || (runtime.GOOS == "windows" && en == 10048)) {
		return "EADDRINUSE"
	}
	return err.Error()
}

func discIsTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// ── TCP: un saludo y lo que conteste ────────────────────────────

// discHit: lo que un sondeo sacó del equipo.
type discHit struct {
	label    string
	password bool
}

// discReader mira lo que llegó. final = no va a llegar más (se cortó o se agotó el tiempo).
type discReader func(buf []byte, final bool) *discHit

// discTCPTalk conecta (hasta 800 ms), manda el saludo y lee hasta que el lector reconoce la respuesta,
// el equipo corta o pasan 1,2 s desde que conectó.
func discTCPTalk(host string, port int, hello []byte, read discReader, st *discStats) *discHit {
	st.tries.Add(1)
	t0 := time.Now()
	conn, err := discDial("tcp", net.JoinHostPort(host, strconv.Itoa(port)), discConnectTimeout.get())
	if err != nil {
		if discIsTimeout(err) {
			return read(nil, true)
		}
		st.note(err, time.Since(t0))
		return nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(discReplyTimeout.get()))
	if len(hello) > 0 {
		if _, err := conn.Write(hello); err != nil {
			if discIsTimeout(err) {
				return read(nil, true)
			}
			st.note(err, time.Since(t0))
			return nil
		}
	}
	var buf []byte
	chunk := make([]byte, 4096)
	for {
		n, err := conn.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			if len(buf) > discTCPMaxBuf {
				return read(buf, true)
			}
			if h := read(buf, false); h != nil {
				return h
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) || discIsTimeout(err) {
				return read(buf, true)
			}
			// Un corte con error (RST) no da por buena la respuesta, como en la 1.5.
			st.note(err, time.Since(t0))
			return nil
		}
	}
}

// ── Osee GoStream: GSP en TCP 19010, se pide el nombre del equipo ──

// discReadOsee busca la respuesta a deviceName. Si llegaron tramas GSP válidas pero ninguna con el
// nombre, al final es una GoStream sin nombre.
func discReadOsee(buf []byte, final bool) *discHit {
	seen := false
	for i := 0; i+5 <= len(buf); i++ {
		if buf[i] != 0xEB || buf[i+1] != 0xA6 {
			continue
		}
		n := int(binary.LittleEndian.Uint16(buf[i+3:]))
		if i+5+n > len(buf) {
			break
		}
		if end := i + 5 + n - 2; end >= i+5 {
			payload := buf[i+5 : end]
			// Cualquier JSON cuenta como una trama de la Osee (la 1.5 usaba JSON.parse).
			if json.Valid(payload) {
				seen = true
				if name, ok := discOseeName(payload); ok {
					return &discHit{label: name}
				}
			}
		}
		i += 4 + n
	}
	if final && seen {
		return &discHit{label: "GoStream"}
	}
	return nil
}

// discOseeName: {"id":"deviceName","value":[<nombre>]} con un nombre que JavaScript tome por verdadero.
func discOseeName(payload []byte) (string, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(payload, &m) != nil {
		return "", false
	}
	var id string
	if json.Unmarshal(m["id"], &id) != nil || id != "deviceName" {
		return "", false
	}
	var value []json.RawMessage
	if json.Unmarshal(m["value"], &value) != nil || len(value) == 0 {
		return "", false
	}
	v := jsValue(value[0])
	if !discTruthy(v) {
		return "", false
	}
	if _, isObj := v.(map[string]any); isObj {
		return "[object Object]", true // String({}) en JavaScript
	}
	return jsString(v), true
}

func discTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true // listas y objetos, aunque estén vacíos
}

// ── vMix: API TCP 8099 ──

var discVmixRe = regexp.MustCompile(`VERSION OK ([^\r\n]+)`)

func discReadVmix(buf []byte, _ bool) *discHit {
	m := discVmixRe.FindStringSubmatch(discLatin1(buf))
	if m == nil {
		return nil
	}
	return &discHit{label: "vMix " + discJSTrim(m[1])}
}

// ── OBS: obs-websocket 5 en el 4455; el saludo (op 0) dice la versión y si pide contraseña ──

func discObsHello(host string, port int) []byte {
	return []byte("GET / HTTP/1.1\r\nHost: " + host + ":" + strconv.Itoa(port) + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: VGFsbHlCcmlkZ2UgYnVzY2E=\r\nSec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Protocol: obswebsocket.json\r\n\r\n")
}

// Los espacios de \s y de trim() en JavaScript (el \s de Go no tiene \v ni los de Unicode).
const discJSSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var discObsVersionRe = regexp.MustCompile(`"obsWebSocketVersion"[` + discJSSpace + `]*:[` + discJSSpace + `]*"([^"]+)"`)

func discReadObs(buf []byte, _ bool) *discHit {
	s := discLatin1(buf)
	if !strings.HasPrefix(s, "HTTP/1.1 101") {
		return nil
	}
	m := discObsVersionRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	return &discHit{label: "OBS · WebSocket " + m[1], password: strings.Contains(s, `"authentication"`)}
}

// ── Roland Smart Tally y TriCaster: HTTP ──

func discCheckRoland(host string, port int, st *discStats) (Found, bool) {
	r := discHTTPGet(host, port, "/tally/1/status", st)
	if r == nil || r.status != 200 {
		return Found{}, false
	}
	switch strings.ToLower(discJSTrim(r.body)) {
	case "onair", "selected", "unselected":
		return Found{Switcher: "roland", Host: host, Port: port, Label: "Roland Smart Tally"}, true
	}
	return Found{}, false
}

var (
	discTriNameRe    = regexp.MustCompile(`(?i)<product_name>([^<]+)<`)
	discTriVersionRe = regexp.MustCompile(`(?i)<version[` + discJSSpace + `>]`)
	discTriBodyRe    = regexp.MustCompile(`(?i)tricaster|newtek|vizrt`)
	discTriAuthRe    = regexp.MustCompile(`(?i)tricaster|newtek|vizrt|livepanel`)
)

func discCheckTriCaster(host string, port int, st *discStats) (Found, bool) {
	r := discHTTPGet(host, port, "/v1/version", st)
	if r == nil {
		return Found{}, false
	}
	if r.status == 200 && (discTriVersionRe.MatchString(r.body) || discTriBodyRe.MatchString(r.body)) {
		label := "TriCaster"
		if m := discTriNameRe.FindStringSubmatch(r.body); m != nil {
			// Nuevo en la 2.0: un product_name de puros espacios quedaba como etiqueta vacía.
			if name := discJSTrim(m[1]); name != "" {
				label = name
			}
		}
		return Found{Switcher: "tricaster", Host: host, Port: port, Label: label}, true
	}
	if (r.status == 401 || r.status == 403) && discTriAuthRe.MatchString(r.auth) {
		return Found{Switcher: "tricaster", Host: host, Port: port, Label: "TriCaster", Password: true}, true
	}
	return Found{}, false
}

type discHTTPResp struct {
	status int
	auth   string // WWW-Authenticate (si viene varias veces, unidas con «, » como Node)
	body   string // los primeros 8 KiB
}

// discHTTPGet: un GET con «Connection: close», como http.request de Node: sin proxy, sin seguir
// redirecciones, sin pedir compresión y con 800 ms como máximo sin recibir nada.
//
// Nuevo en la 2.0: además, todo el pedido tiene un tope de 2 s (conectar + contestar, lo mismo que
// el sondeo TCP). En la 1.5 un equipo que mandaba un cuerpo sin fin (una cámara IP con video en el
// puerto 80) dejaba la búsqueda colgada para siempre y BUSCAR quedaba ocupado.
func discHTTPGet(host string, port int, path string, st *discStats) *discHTTPResp {
	st.tries.Add(1)
	t0 := time.Now()
	idle := discConnectTimeout.get()
	end := t0.Add(discConnectTimeout.get() + discReplyTimeout.get())
	conn, err := discDial("tcp", net.JoinHostPort(host, strconv.Itoa(port)), idle)
	if err != nil {
		st.note(err, time.Since(t0))
		return nil
	}
	defer conn.Close()
	hostHdr := host
	if port != 80 { // Node no pone el puerto de fábrica
		hostHdr += ":" + strconv.Itoa(port)
	}
	_ = conn.SetWriteDeadline(discEarlier(time.Now().Add(idle), end))
	if _, err := io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nConnection: close\r\nHost: "+hostHdr+"\r\n\r\n"); err != nil {
		st.note(err, time.Since(t0))
		return nil
	}
	br := bufio.NewReader(&discIdleReader{c: conn, idle: idle, end: end})
	var resp *http.Response
	for {
		resp, err = http.ReadResponse(br, nil)
		if err != nil {
			return nil
		}
		// Node salta las respuestas informativas (100 Continue) y espera la de verdad.
		if resp.StatusCode >= 100 && resp.StatusCode < 200 && resp.StatusCode != 101 {
			continue
		}
		break
	}
	defer resp.Body.Close()
	var body []byte
	chunk := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(chunk)
		if n > 0 && len(body) < discHTTPMaxBody {
			body = append(body, chunk[:n]...)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil // corte antes de terminar o tiempo agotado
		}
	}
	if len(body) > discHTTPMaxBody {
		body = body[:discHTTPMaxBody]
	}
	return &discHTTPResp{
		status: resp.StatusCode,
		auth:   strings.Join(resp.Header.Values("Www-Authenticate"), ", "),
		body:   strings.ToValidUTF8(string(body), "\uFFFD"),
	}
}

// discIdleReader corta si pasa el tiempo sin recibir nada (como el timeout de Node) o al llegar al tope.
type discIdleReader struct {
	c    net.Conn
	idle time.Duration
	end  time.Time
}

func (r *discIdleReader) Read(p []byte) (int, error) {
	_ = r.c.SetReadDeadline(discEarlier(time.Now().Add(r.idle), r.end))
	return r.c.Read(p)
}

func discEarlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// ── UDP: se manda el saludo a cada dirección y se juntan las respuestas ──

// discUDPSweep manda packet a cada dirección (de a 32, con 5 ms entre tandas) desde un socket en
// bindPort (0 = cualquiera) y espera 1,5 s después del último. accept devuelve la etiqueta de una
// respuesta válida o "". Queda la primera respuesta válida de cada dirección. code: el error del
// socket («EADDRINUSE» si el puerto ya estaba tomado).
func discUDPSweep(hosts []string, port int, packet []byte, bindPort int, accept func([]byte, *net.UDPAddr) string) (found []Found, code string) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: bindPort})
	if err != nil {
		return nil, discErrCode(err)
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	done := make(chan struct{}) // se cierra si el socket falla: se termina antes, como en la 1.5
	go func() {
		defer close(done)
		defer discRecover()
		buf := make([]byte, 65536)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				if !errors.Is(err, net.ErrClosed) {
					mu.Lock()
					code = discErrCode(err)
					mu.Unlock()
				}
				return
			}
			if label := accept(buf[:n], from); label != "" {
				ip := from.IP.String()
				mu.Lock()
				if !seen[ip] {
					seen[ip] = true
					found = append(found, Found{Host: ip, Label: label})
				}
				mu.Unlock()
			}
		}
	}()
	discUDPSend(conn, hosts, port, packet, done)
	select {
	case <-time.After(discUDPWait.get()):
	case <-done:
	}
	_ = conn.Close()
	<-done
	mu.Lock()
	defer mu.Unlock()
	return found, code
}

func discUDPSend(conn *net.UDPConn, hosts []string, port int, packet []byte, done <-chan struct{}) {
	for i := 0; i < len(hosts); {
		for k := 0; k < discUDPBatch && i < len(hosts); k, i = k+1, i+1 {
			// Los errores de envío se ignoran (la 1.5 también): un equipo que no existe no contesta.
			if a, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(hosts[i], strconv.Itoa(port))); err == nil {
				_, _ = conn.WriteToUDP(packet, a)
			}
		}
		if i < len(hosts) {
			select {
			case <-time.After(discUDPBatchPause):
			case <-done:
				return
			}
		}
	}
}

// El mismo saludo que usa atem-connection para abrir una sesión.
var discATEMHello = []byte{0x10, 0x14, 0x53, 0xab, 0x00, 0x00, 0x00, 0x00, 0x00, 0x3a, 0x00, 0x00,
	0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}

// discRGBlinkHello: <T ADDR SN CMD DAT1..DAT4 CS>, el mismo 68/66/01 con que se conecta el driver.
func discRGBlinkHello() []byte {
	parts := []string{"00", "00", "68", "66", "01", "00", "00"}
	sum := 0
	for _, p := range parts {
		v, _ := strconv.ParseUint(p, 16, 8)
		sum += int(v)
	}
	return []byte(fmt.Sprintf("<T%s%02X>", strings.Join(parts, ""), sum%256))
}

// discAvmatrixSync: el pedido de sincronización de la AVMatrix (5A … DD con suma de control).
func discAvmatrixSync() []byte {
	b := []byte{0x5A, 11, 0, 0, 0, 0, 2, 0xFE, 0x01, 0, 0xDD}
	var sum byte
	for _, c := range b[:len(b)-2] {
		sum += c
	}
	b[len(b)-2] = sum
	return b
}

// discIsAvmatrixFrame: 5A <largo:uint16 LE = todo el paquete> … DD.
func discIsAvmatrixFrame(b []byte) bool {
	return len(b) >= 10 && b[0] == 0x5A && b[len(b)-1] == 0xDD && int(binary.LittleEndian.Uint16(b[1:3])) == len(b)
}

// ── Bonjour: los equipos Blackmagic se anuncian como _blackmagic._tcp ──

// discMDNSQuery: una pregunta PTR (clase IN) por name.
func discMDNSQuery(name string) []byte {
	b := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range strings.Split(name, ".") {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0, 0, 12, 0, 1)
}

func discSkipName(b []byte, o int) int {
	for o < len(b) {
		l := b[o]
		if l == 0 {
			return o + 1
		}
		if l&0xC0 == 0xC0 {
			return o + 2
		}
		o += int(l) + 1
	}
	return o
}

// discMDNSTxt junta los textos TXT de una respuesta: name=…, class=… (ATEM: class=AtemSwitcher). Las
// claves van en minúsculas. Un paquete cortado devuelve lo que se alcanzó a leer.
func discMDNSTxt(b []byte) (out map[string]string) {
	out = map[string]string{}
	defer func() { _ = recover() }()
	if len(b) < 12 {
		return out
	}
	qd := int(binary.BigEndian.Uint16(b[4:]))
	rr := int(binary.BigEndian.Uint16(b[6:])) + int(binary.BigEndian.Uint16(b[8:])) + int(binary.BigEndian.Uint16(b[10:]))
	o := 12
	for i := 0; i < qd; i++ {
		o = discSkipName(b, o) + 4
	}
	for i := 0; i < rr && o+10 <= len(b); i++ {
		o = discSkipName(b, o)
		if o+10 > len(b) {
			return out
		}
		typ := binary.BigEndian.Uint16(b[o:])
		n := int(binary.BigEndian.Uint16(b[o+8:]))
		data := o + 10
		if typ == 16 {
			for p := data; p < data+n && p < len(b); {
				l := int(b[p])
				from, to := min(p+1, len(b)), min(p+1+l, len(b))
				kv := strings.ToValidUTF8(string(b[from:to]), "\uFFFD")
				if eq := strings.IndexByte(kv, '='); eq > 0 {
					out[strings.ToLower(kv[:eq])] = kv[eq+1:]
				}
				p += l + 1
			}
		}
		o = data + n
	}
	return out
}

var discAtemClassRe = regexp.MustCompile(`(?i)atem`)

// discBonjour pregunta por _blackmagic._tcp desde un puerto que no es el 5353: los equipos contestan
// directo a esta dirección. Se pregunta dos veces (al empezar y a los 400 ms) y se espera 2 s. Vale el
// equipo cuya clase dice «atem»; la dirección es la de quien contesta.
//
// Depende de la red real (igual que en la 1.5): la pregunta sale solo por la interfaz que elige el
// sistema para el multicast. Con dos interfaces (Wi-Fi con internet y un cable a la red de las
// switchers), un ATEM del lado del cable puede no contestar.
func discBonjour(addr string) []Found {
	dst, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return nil
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil
	}
	var mu sync.Mutex
	var found []Found
	seen := map[string]bool{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer discRecover()
		buf := make([]byte, 65536)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			txt := discMDNSTxt(buf[:n])
			if !discAtemClassRe.MatchString(txt["class"]) {
				continue
			}
			ip := from.IP.String()
			label := txt["name"]
			if label == "" {
				label = "ATEM"
			}
			mu.Lock()
			if !seen[ip] {
				seen[ip] = true
				found = append(found, Found{Switcher: "atem", Host: ip, Label: label, bonjour: true})
			}
			mu.Unlock()
		}
	}()
	q := discMDNSQuery("_blackmagic._tcp.local")
	total := time.NewTimer(discUDPWait.get() + discMDNSExtra)
	defer total.Stop()
	_, _ = conn.WriteToUDP(q, dst)
	select {
	case <-time.After(discMDNSResend):
		_, _ = conn.WriteToUDP(q, dst)
		select {
		case <-total.C:
		case <-done:
		}
	case <-total.C:
	case <-done:
	}
	_ = conn.Close()
	<-done
	mu.Lock()
	defer mu.Unlock()
	return found
}

// ── Textos al estilo de JavaScript ──────────────────────────────

// discLatin1: buf.toString('latin1'), cada byte es un carácter.
func discLatin1(b []byte) string {
	out := make([]byte, 0, len(b))
	for _, c := range b {
		out = utf8.AppendRune(out, rune(c))
	}
	return string(out)
}

// discJSTrim: String.prototype.trim().
func discJSTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
			return true
		}
		return r >= 0x2000 && r <= 0x200a
	})
}
