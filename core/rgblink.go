package core

// RGBlink mini: UDP, puerto 1000 del equipo (se puede cambiar). Protocolo del módulo rgblink-mini de
// Companion (Bitfocus), igual que en la 1.5.15:
//
//	comando   = "<T" + ADDR + SN + CMD + DAT1 + DAT2 + DAT3 + DAT4 + CS + ">"   (19 caracteres ASCII)
//	ADDR      = "00"; SN = número de secuencia en hex (00..FF, después vuelve a 00)
//	CS        = suma de los 7 bytes hex anteriores, módulo 256, en hex de 2 cifras en mayúsculas
//	respuesta = "<F" + lo mismo + ">" (19 caracteres)
//	tally     = paquete binario de 22 bytes: byte 0 = PVW y byte 2 = PGM, contados desde 0 (0 = Input 1)
//
// Al abrir se manda el saludo 68 66 01 00 00 y después se pide el estado cada 1 s con F1 40 01 00 00
// (el «estado especial» de 22 bytes). Las entradas son 4 fijas: input_1 … input_4. Va por la ruta de
// una clave (TallySingle), como en la 1.5.
//
// Nuevo en la 2.0 (Anexo C, C1-7): la 1.5 se daba por conectada a los 4 s aunque el equipo no hubiera
// contestado nada, y nunca se enteraba de que el equipo se iba (el tally quedaba congelado). Ahora la
// conexión queda lista recién cuando el equipo contesta algo; si en 4 s no contesta, CONECTAR falla con
// un error claro. Ya conectada, si deja de contestar por 12 s se da por perdida y el motor apaga el
// tally y reconecta, como con las demás marcas.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

func init() { registerDriver("rgblink", func() Driver { return &rgblink{} }) }

const (
	rgblinkDefaultPort = 1000 // puerto oficial de la RGBlink mini
	rgblinkDefaultHost = "192.168.0.99"
	rgblinkInputs      = 4
)

// Variables y no constantes: las pruebas las cambian.
var (
	// Cuánto se espera la primera respuesta (en la 1.5, lo que tardaba en darse por conectada igual).
	rgblinkConnWait = newDur(4 * time.Second)
	// Cada cuánto se pide el estado del tally (1 s en la 1.5).
	rgblinkPoll = newDur(time.Second)
	// Nuevo en la 2.0: silencio que da el equipo por perdido. Se pregunta cada 1 s, así que son 12
	// preguntas sin respuesta (lo mismo que la AVMatrix, que también pregunta cada 1 s).
	rgblinkRxTimeout = newDur(12 * time.Second)
)

type rgblink struct {
	mu       sync.Mutex
	conn     *net.UDPConn
	dst      *net.UDPAddr
	s        *Sink
	sn       int       // próximo número de secuencia (rgbNextSn)
	rxAt     time.Time // última vez que contestó el equipo
	answered bool      // el equipo ya contestó algo
	gaveUp   bool      // CONECTAR ya se rindió: lo que llegue tarde no cuenta
	ready    chan struct{}
	fail     chan error
	stop     chan struct{}
	closed   bool
}

// rgblinkChecksum: suma de los 7 campos hex, módulo 256, en hex de 2 cifras en mayúsculas
// (rgblinkCalcChecksum). Los campos son siempre 2 cifras hex que arma este archivo.
func rgblinkChecksum(fields ...string) string {
	sum := 0
	for _, f := range fields {
		v, _ := strconv.ParseUint(f, 16, 8)
		sum += int(v)
	}
	return fmt.Sprintf("%02X", sum%256)
}

// command arma un comando con el número de secuencia siguiente (rgblinkCommand).
func (r *rgblink) command(cmd, d1, d2, d3, d4 string) string {
	r.mu.Lock()
	sn := fmt.Sprintf("%02X", r.sn)
	r.sn = (r.sn + 1) % 256
	r.mu.Unlock()
	const addr = "00"
	cs := rgblinkChecksum(addr, sn, cmd, d1, d2, d3, d4)
	return "<T" + addr + sn + cmd + d1 + d2 + d3 + d4 + cs + ">"
}

// send manda un comando (rgblinkSend). Devuelve el error para que CONECTAR pueda fallar en el acto.
func (r *rgblink) send(cmd string) error {
	r.mu.Lock()
	conn, dst := r.conn, r.dst
	r.mu.Unlock()
	if conn == nil || dst == nil {
		return nil
	}
	_, err := conn.WriteToUDP([]byte(cmd), dst)
	if err != nil {
		r.s.Log("RGBlink send error: "+err.Error(), "warn", "logSendError", map[string]any{"name": "RGBlink", "error": err.Error()})
	}
	// La 1.5 registraba además cada comando («RGBlink → …») si el archivo de configuración traía a
	// mano la clave oculta logCommands. La 2.0 no la lee: Config no tiene ese campo.
	return err
}

func (r *rgblink) Connect(ctx context.Context, cfg Config, s *Sink) error {
	// Los canales se crean con el lock: el motor puede cerrar este driver mientras conecta.
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return errors.New("Conexión cerrada")
	}
	r.s = s
	r.ready = make(chan struct{})
	r.fail = make(chan error, 1)
	r.stop = make(chan struct{})
	r.mu.Unlock()
	port := int(cfg.RgblinkPort)
	if port == 0 {
		port = rgblinkDefaultPort
	}
	host := cfg.RgblinkHost
	if host == "" {
		host = rgblinkDefaultHost
	}
	target := fmt.Sprintf("%s:%d", host, port)
	s.Log(fmt.Sprintf("Conectando a RGBlink mini en %s…", target), "info", "logConnecting",
		map[string]any{"name": "RGBlink mini", "target": target})

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return err
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		conn.Close()
		return errors.New("Conexión cerrada")
	}
	r.conn = conn
	r.sn = 0
	r.mu.Unlock()
	go r.read(conn)
	s.Log("UDP socket abierto", "info", "logUdpOpen", nil)

	// Saludo: comando de conexión 68/66/01. Se registra antes de mandarlo; en la 1.5 el error de envío
	// llegaba después, así que el orden del registro es el mismo.
	hello := r.command("68", "66", "01", "00", "00")
	s.Log("Handshake → "+hello, "info", "logHandshake", map[string]any{"cmd": hello})
	// Nuevo en la 2.0: si la dirección no existe o el saludo no sale (por ejemplo, macOS sin permiso
	// de Red local da EHOSTUNREACH en el acto), CONECTAR falla ya con ese error. En la 1.5 solo quedaba
	// en el registro («RGBlink send error: …») y a los 4 s se daba por conectada igual. Así PROBAR
	// también puede avisar del permiso de Red local.
	dst, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		s.Log("RGBlink send error: "+err.Error(), "warn", "logSendError", map[string]any{"name": "RGBlink", "error": err.Error()})
		r.Close()
		return err
	}
	r.mu.Lock()
	r.dst = dst
	r.mu.Unlock()
	if err := r.send(hello); err != nil {
		r.Close()
		return err
	}

	// El sondeo arranca ya. En la 1.5 arrancaba al conectar (a los 4 s si el equipo no contestaba el
	// saludo); ahora la conexión espera una respuesta, y así un equipo que no contesta el saludo pero sí
	// el sondeo también se conecta (el módulo de Companion también sondea sin esperar el saludo).
	go r.poll()

	timer := time.NewTimer(rgblinkConnWait.get())
	defer timer.Stop()
	select {
	case <-r.ready:
		return nil
	case err := <-r.fail:
		r.Close()
		return err
	case <-ctx.Done():
		r.Close()
		return ctx.Err()
	case <-r.stop:
		return errors.New("Conexión cerrada")
	case <-timer.C:
	}
	r.mu.Lock()
	if r.answered { // contestó justo ahora: esperar a que termine de armar las entradas
		r.mu.Unlock()
		select {
		case <-r.ready:
			return nil
		case <-r.stop:
			return errors.New("Conexión cerrada")
		}
	}
	r.gaveUp = true
	r.mu.Unlock()
	r.Close()
	return errors.New("Timeout — RGBlink mini no respondió en 4s. Verifica IP, puerto y conectividad LAN.")
}

// poll pide el estado del tally cada 1 s y vigila el silencio.
func (r *rgblink) poll() {
	defer r.s.Recover("rgblink.poll")
	t := time.NewTicker(rgblinkPoll.get())
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
		}
		r.mu.Lock()
		answered := r.answered
		silent := time.Since(r.rxAt)
		r.mu.Unlock()
		// Nuevo en la 2.0: el equipo que deja de contestar se da por perdido.
		if answered && silent > rgblinkRxTimeout.get() {
			r.s.Log("RGBlink mini: sin respuesta por 12s — reconectando", "warn", "logNoAnswer",
				map[string]any{"name": "RGBlink mini", "secs": 12})
			r.Close()
			r.s.Lost()
			return
		}
		// Comando F1/40/01 = pide el estado especial de 22 bytes.
		_ = r.send(r.command("F1", "40", "01", "00", "00"))
	}
}

// fromDevice: Nuevo en la 2.0 (Anexo C, C1-23): solo cuenta lo que llega de la dirección configurada.
// La 1.5 aceptaba paquetes de cualquier IP en su puerto.
func (r *rgblink) fromDevice(from *net.UDPAddr) bool {
	r.mu.Lock()
	dst := r.dst
	r.mu.Unlock()
	return dst != nil && from != nil && from.IP.Equal(dst.IP)
}

func (r *rgblink) read(conn *net.UDPConn) {
	defer r.s.Recover("rgblink.read")
	buf := make([]byte, 64<<10)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			r.mu.Lock()
			closed, answered := r.closed, r.answered
			r.mu.Unlock()
			if closed {
				return
			}
			if !answered { // antes de conectar: CONECTAR falla con este error
				select {
				case r.fail <- err:
				default:
				}
				return
			}
			// Nuevo en la 2.0: la 1.5 ignoraba los errores del socket después de conectar. Un socket
			// UDP que falla al leer no se recupera, así que se da la conexión por perdida.
			r.s.Log("RGBlink error: "+err.Error(), "warn", "logDeviceError", map[string]any{"name": "RGBlink", "error": err.Error()})
			r.Close()
			r.s.Lost()
			return
		}
		if !r.fromDevice(from) {
			continue
		}
		msg := append([]byte(nil), buf[:n]...)
		r.mu.Lock()
		if r.gaveUp || r.closed {
			r.mu.Unlock()
			return
		}
		r.rxAt = time.Now()
		first := !r.answered
		r.answered = true
		r.mu.Unlock()
		if first {
			// Lo mismo que la 1.5 al recibir el primer paquete, y en el mismo orden: primero las
			// entradas y el mapeo, después el paquete (así el tally del primer paquete ya tiene cámaras).
			r.s.Log(fmt.Sprintf("RGBlink mini respondió desde %s:%d ✓", from.IP.String(), from.Port), "success", "logAnsweredFrom",
				map[string]any{"name": "RGBlink mini", "from": fmt.Sprintf("%s:%d", from.IP.String(), from.Port)})
			r.initScenes()
			close(r.ready)
		}
		r.handle(msg)
	}
}

// initScenes: las 4 entradas fijas y el auto-mapeo (_initRgblinkScenes).
func (r *rgblink) initScenes() {
	list := make([]Scene, rgblinkInputs)
	keys := make([]string, rgblinkInputs)
	for i := range list {
		list[i] = Scene{Key: fmt.Sprintf("input_%d", i+1), Name: fmt.Sprintf("Input %d", i+1)}
		keys[i] = list[i].Key
	}
	if n := r.s.Scenes(list, keys); n > 0 {
		r.s.Log(fmt.Sprintf("Auto-mapeados %d inputs → cámaras", n), "success", "logAutoMapped", map[string]any{"n": n})
	}
}

// rgblinkText: el paquete como lo leía la 1.5, buf.toString('utf8').toUpperCase(), en unidades UTF-16
// (los índices de JavaScript cuentan así). Con texto ASCII, que es lo que manda el equipo, cada byte es
// un carácter.
func rgblinkText(b []byte) []uint16 {
	return utf16.Encode([]rune(strings.ToUpper(string(b))))
}

// handle: handleRGBlinkMessage de la 1.5.
func (r *rgblink) handle(buf []byte) {
	switch len(buf) {
	case 19: // respuesta de texto «<F…>»
		u := rgblinkText(buf)
		if len(u) < 19 || u[0] != '<' || u[1] != 'F' || u[18] != '>' {
			return
		}
		sub := func(i int) string { return string(utf16.Decode(u[i : i+2])) } // str.substr(i, 2)
		cmd, d1, d2 := sub(6), sub(8), sub(10)
		// Respuesta al saludo (68 66 01).
		if cmd == "68" && d1 == "66" && d2 == "01" {
			r.s.Log("RGBlink: dispositivo conectado ✓", "success", "logConnected", map[string]any{"name": "RGBlink mini"})
		}
	case 22: // paquete de tally binario
		// byte 0 = PVW y byte 2 = PGM, contados desde 0 (0 = Input 1). Solo 0..3 son entradas.
		key := func(raw byte) string {
			if raw <= 3 {
				return fmt.Sprintf("input_%d", raw+1)
			}
			return ""
		}
		r.s.TallySingle(key(buf[2]), key(buf[0]))
	default:
		r.s.Log(fmt.Sprintf("RGBlink: paquete de longitud inesperada (%d bytes) — ignorado", len(buf)), "warn", "logRgblinkBadLength",
			map[string]any{"n": len(buf)})
	}
}

func (r *rgblink) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.stop != nil {
		close(r.stop)
	}
	if r.conn != nil {
		r.conn.Close()
		r.conn = nil
	}
}
