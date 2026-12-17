package core

// AVMatrix (HVS0402U, HVS0403U, PVS0403U y su familia): UDP. El puente manda al puerto 19523 del
// equipo y escucha en el 19522, donde el equipo contesta (los dos fijos). Protocolo del módulo
// lygilygi/companion-module-avmatrix (MIT, sacado del software PC Control oficial), igual que en la
// 1.5.15. La trama es la misma de ida y de vuelta:
//
//	[0]    5A                  inicio
//	[1-2]  largo total (uint16 LE, con la suma y el DD)
//	[3]    00 tipo de equipo
//	[4]    00 id del equipo
//	[5]    00 reservado
//	[6]    largo de datos = 1 + carga
//	[7]    comando
//	[8…]   carga
//	[N-2]  suma de todos los bytes anteriores & FF
//	[N-1]  DD                  fin
//
// Lo que importa para el tally: 12 = PGM (carga[0]), 13 = PVW (carga[0]), 11 con carga[0] = 03 =
// fundido a negro (FTB) prendido o apagado. FE [01] pide que el equipo vuelque todo su estado y FF [01]
// es un ping. Las entradas son input_1 … input_N (avmatrixInputs, 1 a 16). Va por la ruta de una clave
// (TallySingle), como en la 1.5.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

func init() { registerDriver("avmatrix", func() Driver { return &avmatrix{} }) }

const avmatrixDefaultHost = "192.168.1.110"

// Variables y no constantes: las pruebas las cambian.
var (
	avmatrixTxPort    = newInt(19523)            // puerto del equipo
	avmatrixRxPort    = newInt(19522)            // donde contesta el equipo (el puente escucha acá)
	avmatrixConnWait  = newDur(5 * time.Second)  // UDP no avisa si el equipo no existe
	avmatrixKeepalive = newDur(time.Second)      // sincronía + ping
	avmatrixRxTimeout = newDur(12 * time.Second) // silencio que lo da por perdido
)

type avmatrix struct {
	mu       sync.Mutex
	conn     *net.UDPConn
	dst      *net.UDPAddr
	s        *Sink
	inputs   int
	rxAt     time.Time
	answered bool // llegó la primera trama válida del equipo
	gaveUp   bool // CONECTAR ya se rindió
	invalid  int  // paquetes del equipo que no se pudieron leer, antes de conectar
	ready    chan struct{}
	fail     chan error
	stop     chan struct{}
	closed   bool

	// Lo que dice el equipo de cada bus (clave o "") y si el FTB está prendido. Ver ftbReport.
	pgm, pvw string
	ftb      bool
}

// avmatrixPack arma una trama (avmatrixPack de la 1.5).
func avmatrixPack(cmd byte, payload ...byte) []byte {
	total := 7 + 1 + len(payload) + 1 + 1
	b := make([]byte, total)
	b[0] = 0x5A
	binary.LittleEndian.PutUint16(b[1:3], uint16(total))
	// b[3], b[4], b[5]: tipo, id y reservado, en 0.
	b[6] = byte(1 + len(payload))
	b[7] = cmd
	copy(b[8:], payload)
	var sum byte
	for _, x := range b[:total-2] {
		sum += x
	}
	b[total-2] = sum
	b[total-1] = 0xDD
	return b
}

// avmatrixFrame valida una trama recibida como la 1.5 (al menos 10 bytes, 5A al principio, DD al
// final, largo declarado = largo real, suma correcta) y devuelve el comando y la carga.
func avmatrixFrame(b []byte) (cmd byte, payload []byte, ok bool) {
	if len(b) < 10 || b[0] != 0x5A || b[len(b)-1] != 0xDD {
		return 0, nil, false
	}
	total := int(binary.LittleEndian.Uint16(b[1:3]))
	if total != len(b) {
		return 0, nil, false
	}
	var sum byte
	for _, x := range b[:total-2] {
		sum += x
	}
	if b[total-2] != sum {
		return 0, nil, false
	}
	return b[7], b[8 : total-2], true
}

func (a *avmatrix) send(buf []byte) error {
	a.mu.Lock()
	conn, dst := a.conn, a.dst
	a.mu.Unlock()
	if conn == nil || dst == nil {
		return nil
	}
	_, err := conn.WriteToUDP(buf, dst)
	if err != nil {
		a.s.Log("AVMatrix send error: "+err.Error(), "warn", "logSendError", map[string]any{"name": "AVMatrix", "error": err.Error()})
	}
	return err
}

func (a *avmatrix) Connect(ctx context.Context, cfg Config, s *Sink) error {
	// Los canales se crean con el lock: el motor puede cerrar este driver mientras conecta.
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return errors.New("Conexión cerrada")
	}
	a.s = s
	a.ready = make(chan struct{})
	a.fail = make(chan error, 1)
	a.stop = make(chan struct{})
	a.mu.Unlock()
	host := cfg.AvmatrixHost
	if host == "" {
		host = avmatrixDefaultHost
	}
	port := avmatrixTxPort.get()
	rxPort := avmatrixRxPort.get()
	n := int(cfg.AvmatrixInputs) // parseInt(x) || 4, entre 1 y 16
	if n == 0 {
		n = 4
	}
	n = max(1, min(n, 16))
	a.inputs = n
	target := fmt.Sprintf("%s:%d", host, port)
	s.Log(fmt.Sprintf("Conectando a AVMatrix en %s (%d entradas)…", target, n), "info", "logConnecting",
		map[string]any{"name": "AVMatrix", "target": target})

	// El puerto de escucha es fijo: si está ocupado (otra app, otra conexión), CONECTAR falla con ese error.
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: rxPort})
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		conn.Close()
		return errors.New("Conexión cerrada")
	}
	a.conn = conn
	a.mu.Unlock()
	go a.read(conn)
	s.Log(fmt.Sprintf("AVMatrix UDP socket bound to :%d", rxPort), "info", "logUdpBound", map[string]any{"name": "AVMatrix", "port": rxPort})

	// Nuevo en la 2.0: si la dirección no existe o el pedido no sale (por ejemplo, macOS sin permiso de
	// Red local da EHOSTUNREACH en el acto), CONECTAR falla ya con ese error. En la 1.5 quedaba en el
	// registro y fallaba a los 5 s por tiempo. Así PROBAR también puede avisar del permiso.
	dst, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		s.Log("AVMatrix send error: "+err.Error(), "warn", "logSendError", map[string]any{"name": "AVMatrix", "error": err.Error()})
		a.Close()
		return err
	}
	a.mu.Lock()
	a.dst = dst
	a.mu.Unlock()
	// Pedido de sincronía: el equipo vuelca todo su estado, PGM y PVW incluidos.
	if err := a.send(avmatrixPack(0xFE, 0x01)); err != nil {
		a.Close()
		return err
	}

	timer := time.NewTimer(avmatrixConnWait.get())
	defer timer.Stop()
	select {
	case <-a.ready:
		go a.keepalive()
		return nil
	case err := <-a.fail:
		a.Close()
		return err
	case <-ctx.Done():
		a.Close()
		return ctx.Err()
	case <-a.stop:
		return errors.New("Conexión cerrada")
	case <-timer.C:
	}
	a.mu.Lock()
	if a.answered { // contestó justo ahora
		a.mu.Unlock()
		select {
		case <-a.ready:
			go a.keepalive()
			return nil
		case <-a.stop:
			return errors.New("Conexión cerrada")
		}
	}
	a.gaveUp = true
	bad := a.invalid
	a.mu.Unlock()
	a.Close()
	if bad > 0 {
		// Nuevo en la 2.0: el equipo contestó, pero nada se pudo leer (en la 1.5 se daba por conectado
		// igual y el tally no andaba nunca).
		return fmt.Errorf("AVMatrix respondió, pero ninguna trama fue válida (%d paquetes). Verifica que el equipo sea compatible.", bad)
	}
	return fmt.Errorf("Timeout — el switcher no respondió en :%d. Verifica IP y conectividad LAN.", rxPort)
}

// keepalive: cada 1 s pide la sincronía y manda un ping; si no llegó nada en 12 s, lo da por perdido.
func (a *avmatrix) keepalive() {
	defer a.s.Recover("avmatrix.keepalive")
	t := time.NewTicker(avmatrixKeepalive.get())
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
		}
		_ = a.send(avmatrixPack(0xFE, 0x01)) // sincronía
		_ = a.send(avmatrixPack(0xFF, 0x01)) // ping
		a.mu.Lock()
		silent := time.Since(a.rxAt)
		a.mu.Unlock()
		if silent > avmatrixRxTimeout.get() {
			a.s.Log("AVMatrix: sin RX por 12s — desconectando", "warn", "logNoAnswer",
				map[string]any{"name": "AVMatrix", "secs": 12})
			a.Close()
			a.s.Lost()
			return
		}
	}
}

// fromDevice: Nuevo en la 2.0 (Anexo C, C1-23): solo cuenta lo que llega de la dirección configurada.
// La 1.5 aceptaba cualquier paquete en el 19522 (y con cualquiera, aunque la trama fuera inválida, se
// daba por conectada).
func (a *avmatrix) fromDevice(from *net.UDPAddr) bool {
	a.mu.Lock()
	dst := a.dst
	a.mu.Unlock()
	return dst != nil && from != nil && from.IP.Equal(dst.IP)
}

func (a *avmatrix) read(conn *net.UDPConn) {
	defer a.s.Recover("avmatrix.read")
	buf := make([]byte, 64<<10)
	for {
		nr, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			a.mu.Lock()
			closed, answered := a.closed, a.answered
			a.mu.Unlock()
			if closed {
				return
			}
			if !answered {
				select {
				case a.fail <- err:
				default:
				}
				return
			}
			// Nuevo en la 2.0: la 1.5 ignoraba los errores del socket después de conectar (y la vigilancia
			// lo daba por perdido a los 12 s). Un socket UDP que falla al leer no se recupera.
			a.s.Log("AVMatrix error: "+err.Error(), "warn", "logDeviceError", map[string]any{"name": "AVMatrix", "error": err.Error()})
			a.Close()
			a.s.Lost()
			return
		}
		if !a.fromDevice(from) {
			continue
		}
		msg := append([]byte(nil), buf[:nr]...)
		_, _, valid := avmatrixFrame(msg)
		a.mu.Lock()
		if a.gaveUp || a.closed {
			a.mu.Unlock()
			return
		}
		// Cualquier paquete del equipo (válido o no) es señal de vida, como en la 1.5.
		a.rxAt = time.Now()
		first := false
		if !a.answered {
			if valid {
				a.answered, first = true, true
			} else {
				a.invalid++
			}
		}
		answered := a.answered
		a.mu.Unlock()
		if !answered {
			continue
		}
		if first {
			a.s.Log("AVMatrix respondió ✓", "success", "logDeviceAnswered", map[string]any{"name": "AVMatrix"})
			a.initScenes()
			close(a.ready)
		}
		a.handle(msg)
	}
}

func (a *avmatrix) initScenes() {
	list := make([]Scene, a.inputs)
	keys := make([]string, a.inputs)
	for i := range list {
		list[i] = Scene{Key: fmt.Sprintf("input_%d", i+1), Name: fmt.Sprintf("Input %d", i+1)}
		keys[i] = list[i].Key
	}
	// El motor mapea solo hasta la cámara 8 (TallyComm no acepta más); la 1.5 mapeaba las 16, pero
	// las cámaras 9 a 16 nunca salían.
	if n := a.s.Scenes(list, keys); n > 0 {
		a.s.Log(fmt.Sprintf("Auto-mapeados %d inputs → cámaras", n), "success", "logAutoMapped", map[string]any{"n": n})
	}
}

// key: la entrada n como clave. Nuevo en la 2.0 (Anexo C, C1-23): solo las entradas configuradas (la
// 1.5 aceptaba 1 a 16 aunque se hubieran configurado menos; en la HVS0402U, por ejemplo, la 5 es el
// generador de patrones).
func (a *avmatrix) key(n byte) string {
	if n >= 1 && int(n) <= a.inputs {
		return "input_" + strconv.Itoa(int(n))
	}
	return ""
}

// handle: handleAvmatrixMessage de la 1.5. Lo que no es una trama válida se descarta.
func (a *avmatrix) handle(buf []byte) {
	cmd, payload, ok := avmatrixFrame(buf)
	if !ok {
		return
	}
	switch {
	case cmd == 0x12 && len(payload) >= 1:
		a.mu.Lock()
		a.pgm = a.key(payload[0])
		a.mu.Unlock()
		a.report()
	case cmd == 0x13 && len(payload) >= 1:
		a.mu.Lock()
		a.pvw = a.key(payload[0])
		a.mu.Unlock()
		a.report()
	case cmd == 0x11 && len(payload) >= 2 && payload[0] == 0x03:
		// Fundido a negro (FTB): mientras está prendido no hay nadie al aire.
		//
		// Nuevo en la 2.0 (Anexo C, C1-5): la 1.5 apagaba todo al llegar el FTB y no recordaba que
		// seguía prendido. La vigilancia pide la sincronía cada 1 s y el equipo vuelve a mandar PGM y
		// PVW, así que en menos de 1 s las cámaras volvían a encenderse con la pantalla en negro; y al
		// apagar el FTB no se volvía a mandar nada. Ahora el FTB se recuerda: mientras está prendido,
		// los cambios de PGM y PVW se guardan sin encender nada, y al apagarlo se encienden los de ese
		// momento y se pide la sincronía.
		on := payload[1] != 0
		a.mu.Lock()
		was := a.ftb
		a.ftb = on
		a.mu.Unlock()
		if on {
			a.report()
		} else if was {
			a.report()
			_ = a.send(avmatrixPack(0xFE, 0x01))
		}
	}
	// Lo demás (acuse de la sincronía, respuesta al ping, audio, keys…) no importa para el tally.
}

// report: lo que está al aire, con el FTB aplicado. En la 1.5 el FTB llamaba a clearAllTally: un solo
// clear con todas las cámaras encendidas. El Sink no ofrece eso, así que acá se dice «nada en PGM ni en
// PVW», que apaga las mismas cámaras con un clear por cámara (la ruta de una clave). Si el motor suma un
// Sink.ClearAll (clearAllLocked), el FTB prendido puede usarlo y queda igual que la 1.5.
func (a *avmatrix) report() {
	a.mu.Lock()
	pgm, pvw, ftb := a.pgm, a.pvw, a.ftb
	a.mu.Unlock()
	if ftb {
		pgm, pvw = "", ""
	}
	a.s.TallySingle(pgm, pvw)
}

func (a *avmatrix) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	if a.stop != nil {
		close(a.stop)
	}
	if a.conn != nil {
		a.conn.Close()
		a.conn = nil
	}
}
