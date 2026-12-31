package core

// Blackmagic ATEM: protocolo propio por UDP 9910, solo lectura.
//
// La 1.5 usaba atem-connection 3.9.0 (la librería de Companion). En Go no hay una madura, así que acá
// está solo la parte que hace falta para el tally, copiada de esa librería
// (node_modules/atem-connection/dist en TallyComm-Bridge):
//
//   - el transporte: lib/atemSocketChild.js (saludo, acuses, orden de los paquetes, sesión, silencio);
//   - cómo se separan los comandos: lib/atemSocket.js (_parseCommands);
//   - cada comando: commands/**/<Comando>.js (deserialize y applyToState);
//   - cuándo hay 'connected' y 'stateChanged': atem.js (_mutateState).
//
// La lógica del tally es la de _atemBuses de la 1.5.15 (bridge.js); la conexión, la de atemConnect.
//
// Paquete UDP (atemSocketChild.js):
//
//	[0..1]   banderas<<11 | largo (11 bits; tiene que ser igual al tamaño del datagrama)
//	[2..3]   sesión
//	[4..5]   número que se acusa (bandera AckReply)
//	[6..7]   desde qué número reenviar (bandera RetransmitRequest)
//	[10..11] número de este paquete
//	[12..]   comandos
//
// Comando (atemSocket.js, _parseCommands): <largo:u16><2 bytes><nombre: 4 letras ASCII><cuerpo>; el
// largo cuenta la cabecera de 8 bytes. Todos los números van en big endian.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"
)

func init() { registerDriver("atem", func() Driver { return &atem{} }) }

// Variables y no constantes: las pruebas las cambian.
var (
	atemPort = newInt(9910) // DEFAULT_PORT de atem.js; la 1.5 no lo dejaba cambiar
	// Límite para conectar (la 1.5: connTimeout de 10 s, con el texto «Timeout al conectar a ATEM (10s)»).
	atemConnTimeout = newDur(10 * time.Second)
	// atemSocketChild.js: CONNECTION_TIMEOUT (5 s sin ningún paquete = conexión perdida), revisado cada
	// CONNECTION_RETRY_INTERVAL (1 s). La ATEM manda paquetes todo el tiempo aunque nada cambie, así que
	// el silencio sí prueba que se cortó.
	atemRxTimeout  = newDur(5 * time.Second)
	atemCheckEvery = newDur(time.Second)
)

const (
	// atemSocketChild.js: un acuse a los 5 ms del primer paquete sin acusar, o enseguida al juntar 16
	// (MAX_PACKET_PER_ACK).
	atemAckDelay = 5 * time.Millisecond
	atemAckEvery = 16
	// MAX_PACKET_ID: la ATEM usa 15 bits para el número de paquete.
	atemMaxPacketID = 1 << 15

	// PacketFlag de atemSocketChild.js (van en los 5 bits altos del primer byte).
	atemPktAckRequest   = 0x01
	atemPktNewSession   = 0x02
	atemPktRetransmitRq = 0x08
	atemPktAckReply     = 0x10

	// ProtocolVersion.V7_2 de enums/index.js: la versión con la que arranca el lector de comandos
	// (CommandParser) hasta que llega _ver.
	atemProtoV7_2 = 0x00020016
)

// COMMAND_CONNECT_HELLO de atemSocketChild.js: pide una sesión nueva (bandera NewSessionId, largo 20).
var atemConnectHello = []byte{
	0x10, 0x14, 0x53, 0xab, 0x00, 0x00, 0x00, 0x00, 0x00, 0x3a, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00,
}

// atemCmdMin: los comandos que se leen y cuántos bytes de cuerpo hacen falta para leer lo que se usa.
// La librería lee más campos y tira error si el cuerpo es más corto que todos ellos; acá solo se exige
// lo que se usa (ver commands y applyLocked).
var atemCmdMin = map[string]int{
	"_ver": 4,  // DeviceProfile/versionCommand.js: versión u32 @0
	"_pin": 0,  // DeviceProfile/productIdentifierCommand.js: nombre @0..40 (terminado en 0)
	"_top": 3,  // DeviceProfile/topologyCommand.js: M/E @0, keyers downstream @2
	"_MeC": 2,  // DeviceProfile/mixEffectBlockConfigCommand.js: M/E @0, keyers upstream @1
	"InPr": 33, // Inputs/InputPropertiesCommand.js: id u16 @0, nombre largo @2..22, internalPortType @32
	"PrgI": 4,  // MixEffects/ProgramInputCommand.js: M/E @0, fuente u16 @2
	"PrvI": 4,  // MixEffects/PreviewInputCommand.js: M/E @0, fuente u16 @2
	"TrPs": 2,  // MixEffects/Transition/TransitionPositionCommand.js: M/E @0, inTransition @1
	"KeOn": 3,  // MixEffects/Key/MixEffectKeyOnAirCommand.js: M/E @0, keyer @1, onAir @2
	"KeBP": 8,  // MixEffects/Key/MixEffectKeyPropertiesGetCommand.js: M/E @0, keyer @1, fillSource u16 @6
	"DskS": 2,  // DownstreamKey/DownstreamKeyStateCommand.js: keyer @0, onAir @1 (igual en las dos versiones)
	"DskB": 4,  // DownstreamKey/DownstreamKeySourcesCommand.js: keyer @0, fillSource u16 @2
	"DskP": 1,  // DownstreamKey/DownstreamKeyPropertiesCommand.js: keyer @0
	"InCm": 0,  // InitCompleteCommand.js: sin datos; termina el volcado inicial
	// Los demás comandos de un keyer upstream: no cambian el tally, pero en la 1.5 tocaban la ruta
	// video.mixEffects.0.upstreamKeyers y hacían recalcular (MixEffects/Key/*.js; M/E @0, keyer @1).
	"KeLm": 2, "KACC": 2, "KePt": 2, "KeFS": 2, "KKFP": 2, "KeCk": 2, "KACk": 2, "KeDV": 2,
}

type atem struct {
	mu     sync.Mutex
	s      *Sink
	host   string
	port   int
	conn   *net.UDPConn
	stop   chan struct{}
	closed bool
	lost   bool

	// Transporte (atemSocketChild.js).
	established bool
	session     uint16
	lastRemote  uint16 // _lastReceivedPacketId
	rxAt        time.Time
	unacked     int
	ackTimer    *time.Timer
	ackGen      int

	// Conexión. done avisa a Connect una sola vez. ready: llegó el primer InCm (en la 1.5, 'resolved').
	// libReady: lo que la librería llama _status CONNECTED (InCm después del último _ver); solo así
	// avisaba los cambios ('stateChanged').
	done     chan error
	doneOnce sync.Once
	ready    bool
	libReady bool

	ver uint32 // versión del protocolo (_ver)
	st  atemState
}

// atemState: lo que de AtemState usa _atemBuses, más lo que hace falta para validar como la librería.
type atemState struct {
	product  string
	caps     bool // llegó _top (state.info.capabilities)
	mes      int  // capabilities.mixEffects
	dsks     int  // capabilities.downstreamKeyers
	keyCount map[int]int
	inputs   map[int]atemInput
	me0      bool // existe state.video.mixEffects[0]
	pgm, pvw int
	inTrans  bool
	usk      map[int]*atemUSK
	dsk      map[int]*atemDSK
}

type atemInput struct {
	long     string
	internal byte
}

type atemUSK struct {
	onAir bool
	fill  int // 0 hasta que llega KeBP (getUpstreamKeyer de state/util.js)
}

type atemDSK struct {
	onAir bool
	fill  *int // nil hasta que llega DskB (sources sin definir)
}

func (a *atem) resetStateLocked() {
	a.st = atemState{keyCount: map[int]int{}, inputs: map[int]atemInput{}, usk: map[int]*atemUSK{},
		dsk: map[int]*atemDSK{}}
}

func (a *atem) Connect(ctx context.Context, cfg Config, s *Sink) error {
	host := cfg.AtemHost
	if host == "" {
		host = "192.168.10.240"
	}
	port := atemPort.get()
	target := host + ":" + strconv.Itoa(port)

	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return errors.New("Conexión cerrada")
	}
	a.s, a.host, a.port = s, host, port
	a.stop = make(chan struct{})
	a.done = make(chan error, 1)
	a.ver = atemProtoV7_2
	a.resetStateLocked()
	a.rxAt = time.Now() // la librería arranca a contar el silencio al crear el socket
	a.mu.Unlock()

	s.Log(fmt.Sprintf("Conectando a ATEM en %s…", target), "info", "logConnecting",
		map[string]any{"name": "ATEM", "target": target})

	a.mu.Lock()
	err := a.restartLocked(true)
	a.mu.Unlock()
	if err != nil {
		a.Close()
		return err
	}
	go a.watch()

	t := time.NewTimer(atemConnTimeout.get())
	defer t.Stop()
	select {
	case err := <-a.done:
		if err != nil {
			a.Close()
		}
		return err
	case <-t.C:
		a.Close()
		return errors.New("Timeout al conectar a ATEM (10s)")
	case <-a.stop:
		return errors.New("Conexión cerrada")
	case <-ctx.Done():
		a.Close()
		return ctx.Err()
	}
}

// finish avisa a Connect (una sola vez).
func (a *atem) finish(err error) {
	a.doneOnce.Do(func() { a.done <- err })
}

// restartLocked: restartConnection de atemSocketChild.js. Si había sesión, el socket se cambia por uno
// nuevo (otro puerto local: para la ATEM es otro cliente). Después manda el saludo.
//
// Nuevo en la 2.0: si al primer intento macOS dice EHOSTUNREACH (permiso de Red local denegado), el
// error sale en el acto, como en las otras marcas, y PROBAR muestra el aviso de Red local. En la 1.5 el
// error de envío no se veía y se esperaban los 10 s.
func (a *atem) restartLocked(first bool) error {
	a.stopAckLocked()
	a.unacked = 0
	if a.established && a.conn != nil {
		a.conn.Close()
		a.conn = nil
	}
	a.established = false
	a.session = 0
	var err error
	if a.conn == nil {
		err = a.dialLocked()
	}
	if a.conn != nil {
		// Como la librería, un error al enviar no corta nada: el vigilante vuelve a saludar.
		if _, werr := a.conn.Write(atemConnectHello); err == nil {
			err = werr
		}
	}
	if first && err != nil && errors.Is(err, syscall.EHOSTUNREACH) {
		return err
	}
	return nil
}

// dialLocked abre el socket. Solo IPv4, como createSocket('udp4') de la librería. Un nombre que no
// resuelve no es un error inmediato: se reintenta en el próximo saludo (en la 1.5 terminaba en el límite
// de 10 s). El socket conectado solo deja pasar lo que manda la ATEM.
func (a *atem) dialLocked() error {
	raddr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(a.host, strconv.Itoa(a.port)))
	if err != nil {
		return err
	}
	c, err := net.DialUDP("udp4", nil, raddr)
	if err != nil {
		return err
	}
	a.conn = c
	go a.read(c)
	return nil
}

// watch: el temporizador de reconexión de atemSocketChild.js (startTimers). Cada atemCheckEvery mira si
// llegó algo en los últimos atemRxTimeout. Antes de conectar vuelve a saludar (la librería hace lo mismo,
// así que el saludo se repite cada 1 s a partir de los 5 s).
//
// Nuevo en la 2.0: después de conectar, el silencio no hace que el driver reconecte solo. En la 1.5 la
// librería volvía a conectar cada 1 s y además el puente creaba otra conexión sin cerrar la vieja:
// quedaban dos conexiones manejando el tally (Anexo C1-3). Ahora el driver avisa la pérdida y el motor
// crea un driver nuevo: hay una sola conexión.
func (a *atem) watch() {
	defer a.s.Recover("atem.watch")
	t := time.NewTicker(atemCheckEvery.get())
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
		}
		a.mu.Lock()
		if a.closed {
			a.mu.Unlock()
			return
		}
		if time.Since(a.rxAt) < atemRxTimeout.get() {
			a.mu.Unlock()
			continue
		}
		if a.ready {
			a.mu.Unlock()
			a.lose()
			return
		}
		_ = a.restartLocked(false)
		a.mu.Unlock()
	}
}

// lose: la ATEM se perdió después de conectar. Mismo texto que el evento 'disconnected' de la 1.5.
func (a *atem) lose() {
	a.mu.Lock()
	if a.closed || a.lost {
		a.mu.Unlock()
		return
	}
	a.lost = true
	a.mu.Unlock()
	a.s.Log("ATEM desconectado", "warn", "logDisconnected", map[string]any{"name": "ATEM"})
	a.Close()
	a.s.Lost()
}

func (a *atem) read(c *net.UDPConn) {
	defer a.s.Recover("atem.read")
	buf := make([]byte, 2048) // el largo del paquete tiene 11 bits
	for {
		n, err := c.Read(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// Un ICMP «puerto inalcanzable» llega como error de lectura en un socket conectado. La
			// librería no los ve: decide el vigilante, por el silencio.
			a.mu.Lock()
			gone := a.closed || a.conn != c
			a.mu.Unlock()
			if gone {
				return
			}
			time.Sleep(5 * time.Millisecond)
			continue
		}
		a.receive(c, buf[:n])
	}
}

// receive: _receivePacket de atemSocketChild.js.
func (a *atem) receive(c *net.UDPConn, pkt []byte) {
	a.mu.Lock()
	if a.closed || a.conn != c {
		a.mu.Unlock()
		return
	}
	a.rxAt = time.Now() // cualquier datagrama cuenta como señal de vida, también uno inválido
	if len(pkt) < 12 {
		a.mu.Unlock()
		return
	}
	length := int(binary.BigEndian.Uint16(pkt[0:2]) & 0x07ff)
	if length != len(pkt) {
		a.mu.Unlock()
		return
	}
	flags := pkt[0] >> 3
	a.session = binary.BigEndian.Uint16(pkt[2:4])
	remote := binary.BigEndian.Uint16(pkt[10:12])

	// Respuesta al saludo: la sesión queda abierta y se acusa enseguida.
	if flags&atemPktNewSession != 0 {
		a.established = true
		a.lastRemote = remote
		failed := a.sendAckLocked(remote)
		a.mu.Unlock()
		if failed {
			a.restart()
		}
		return
	}
	if !a.established {
		a.mu.Unlock()
		return
	}
	// La ATEM pide reenviar algo nuestro. Este driver nunca manda paquetes que pidan acuse, así que no
	// hay nada que reenviar: la librería, en ese caso, reinicia la conexión (_retransmitFrom).
	if flags&atemPktRetransmitRq != 0 {
		a.mu.Unlock()
		a.restart()
		return
	}
	var payload []byte
	failed := false
	if flags&atemPktAckRequest != 0 {
		if remote == (a.lastRemote+1)%atemMaxPacketID {
			// El que sigue: se acusa y se leen sus comandos.
			a.lastRemote = remote
			failed = a.queueAckLocked()
			if length > 12 {
				payload = append([]byte(nil), pkt[12:]...)
			}
		} else if atemCovered(a.lastRemote, remote) {
			// Un reenvío de algo ya leído: se vuelve a acusar y no se lee otra vez.
			failed = a.queueAckLocked()
		}
		// Si se saltó alguno, se descarta sin acusar: la ATEM los reenvía en orden.
	}
	// AckReply: acusa paquetes nuestros; no hay ninguno en vuelo.
	a.mu.Unlock()
	if payload != nil {
		a.commands(c, payload)
	}
	if failed {
		a.restart()
	}
}

// atemDeserializeErr: un comando más corto de lo que pide su tipo. El comienzo es el texto de la
// librería (en inglés también en la 1.5); el resto, y la traducción, van en el catálogo.
type atemDeserializeErr struct {
	name      string
	got, need int
}

func (e *atemDeserializeErr) Error() string {
	return fmt.Sprintf("Failed to deserialize command: %s: el cuerpo tiene %d bytes y hacen falta %d", e.name, e.got, e.need)
}

// restart: restartConnection fuera del vigilante. Después de conectar es una pérdida.
func (a *atem) restart() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	if a.ready {
		a.mu.Unlock()
		a.lose()
		return
	}
	_ = a.restartLocked(false)
	a.mu.Unlock()
}

// atemCovered: _isPacketCoveredByAck de atemSocketChild.js (números de 15 bits que dan la vuelta).
func atemCovered(ackID, packetID uint16) bool {
	ack, pkt := int(ackID), int(packetID)
	tol := atemMaxPacketID / 2
	shortlyBefore := pkt < ack && pkt+tol > ack
	shortlyAfter := pkt > ack && pkt < ack+tol
	beforeWrap := pkt > ack+tol
	return pkt == ack || ((shortlyBefore || beforeWrap) && !shortlyAfter)
}

// sendAckLocked: _sendAck. 12 bytes: AckReply<<11 | 12, la sesión y el número acusado.
// Devuelve true si el envío falló: con la sesión abierta, la librería reinicia la conexión ante un
// 'error' del socket (_createSocket). Un ECONNREFUSED no cuenta: es el aviso ICMP de un envío anterior,
// que el socket sin conectar de la librería nunca veía.
func (a *atem) sendAckLocked(id uint16) bool {
	if a.conn == nil {
		return false
	}
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b[0:2], atemPktAckReply<<11|12)
	binary.BigEndian.PutUint16(b[2:4], a.session)
	binary.BigEndian.PutUint16(b[4:6], id)
	_, err := a.conn.Write(b)
	return err != nil && !errors.Is(err, syscall.ECONNREFUSED)
}

// queueAckLocked: _sendOrQueueAck. Un acuse cubre todos los anteriores. Devuelve true si el envío falló.
func (a *atem) queueAckLocked() bool {
	a.unacked++
	if a.unacked >= atemAckEvery {
		a.unacked = 0
		a.stopAckLocked()
		return a.sendAckLocked(a.lastRemote)
	}
	if a.ackTimer != nil {
		return false
	}
	c, gen := a.conn, a.ackGen
	a.ackTimer = time.AfterFunc(atemAckDelay, func() {
		defer a.s.Recover("atem.ack")
		a.mu.Lock()
		if a.closed || a.conn != c || a.ackGen != gen {
			a.mu.Unlock()
			return
		}
		a.ackTimer = nil
		a.unacked = 0
		failed := a.sendAckLocked(a.lastRemote)
		a.mu.Unlock()
		if failed {
			a.restart()
		}
	})
	return false
}

func (a *atem) stopAckLocked() {
	a.ackGen++
	if a.ackTimer != nil {
		a.ackTimer.Stop()
		a.ackTimer = nil
	}
}

// commands: _parseCommands de atemSocket.js y _mutateState de atem.js, con los manejadores 'connected'
// y 'stateChanged' de la 1.5.
func (a *atem) commands(c *net.UDPConn, payload []byte) {
	type cmd struct {
		name string
		body []byte
	}
	a.mu.Lock()
	if a.closed || a.conn != c {
		a.mu.Unlock()
		return
	}
	var cmds []cmd
	var errs []error
	// Igual que la librería: «> 8», así que un comando de 8 bytes justo al final no se lee.
	for len(payload) > 8 {
		size := int(binary.BigEndian.Uint16(payload[0:2]))
		name := string(payload[4:8])
		if size < 8 {
			break
		}
		end := size
		if end > len(payload) {
			end = len(payload) // Buffer.slice corta sin error
		}
		body := payload[8:end]
		payload = payload[end:]
		need, known := atemCmdMin[name]
		if !known {
			continue // la librería no lo conoce o este driver no lo usa
		}
		if len(body) < need {
			// La librería tira RangeError al leer fuera del cuerpo y lo avisa como 'error'.
			errs = append(errs, &atemDeserializeErr{name, len(body), need})
			continue
		}
		if name == "_ver" {
			// La versión vale para los comandos que siguen, también en el mismo paquete.
			a.ver = binary.BigEndian.Uint32(body[0:4])
		}
		cmds = append(cmds, cmd{name, body})
	}

	var failErr error
	if len(errs) > 0 && !a.ready {
		// En la 1.5, un 'error' antes de conectar rechazaba la conexión con ese texto.
		failErr = errs[0]
	}

	// Un _ver es el comienzo de una sesión: estado nuevo y sin avisos hasta el próximo InCm.
	for _, x := range cmds {
		if x.name == "_ver" {
			a.resetStateLocked()
			a.libReady = false
			break
		}
	}
	touched, initDone := false, false
	if failErr == nil {
		for _, x := range cmds {
			t, i := a.applyLocked(x.name, x.body)
			touched = touched || t
			initDone = initDone || i
		}
	}

	first, changed := false, false
	if initDone {
		a.libReady = true
		if !a.ready {
			a.ready = true
			first = true
		}
	} else if a.libReady && touched && a.st.me0 {
		changed = true
	}
	var pgm, pvw []string
	if first || changed {
		pgm, pvw = a.st.buses()
	}
	var scenes []Scene
	var autoMap []string
	model := "ATEM"
	hasME := a.st.me0
	if first {
		scenes, autoMap = a.st.scenes()
		if a.st.product != "" {
			model = a.st.product
		}
	}
	a.mu.Unlock()

	for _, e := range errs {
		d := e.(*atemDeserializeErr)
		a.s.Log("ATEM error: "+e.Error(), "error", "logAtemDeserialize",
			map[string]any{"cmd": d.name, "got": d.got, "need": d.need})
	}
	if failErr != nil {
		a.finish(failErr)
		return
	}
	if first {
		a.s.Log(fmt.Sprintf("Conectado a %s ✓", model), "success", "logConnected", map[string]any{"name": model})
		// Nuevo en la 2.0: el modelo queda como nombre del equipo, así PROBAR dice qué ATEM contestó
		// (en la 1.5 devolvía device: null; Anexo C1-19).
		a.s.Device(model)
		if n := a.s.Scenes(scenes, autoMap); n > 0 {
			a.s.Log(fmt.Sprintf("Auto-mapeados %d inputs → cámaras", n), "success", "logAutoMapped", map[string]any{"n": n})
		}
		if hasME {
			a.s.TallyMulti(pgm, pvw)
		}
		a.finish(nil)
		return
	}
	if changed {
		a.s.TallyMulti(pgm, pvw)
	}
}

// applyLocked: applyToState de cada comando. Devuelve si tocó una ruta que la 1.5 miraba en
// 'stateChanged' (video.mixEffects.0.programInput, .previewInput, .upstreamKeyers,
// .transitionPosition y video.downstreamKeyers) y si es el fin del volcado inicial.
// Un id que el equipo no tiene se descarta sin aviso (InvalidIdError en la librería).
func (a *atem) applyLocked(name string, b []byte) (touched, initDone bool) {
	st := &a.st
	u16 := func(off int) int { return int(binary.BigEndian.Uint16(b[off : off+2])) }
	switch name {
	case "_pin":
		st.product = atemCString(b, 0, 40)
	case "_top":
		// Desde la versión 2.30 (V8_1_1) hay un byte más (multiviewers) en el 6; los dos que se leen
		// están antes y no se mueven.
		st.caps = true
		st.mes = int(b[0])
		st.dsks = int(b[2])
	case "_MeC":
		st.keyCount[int(b[0])] = int(b[1])
	case "InPr":
		st.inputs[u16(0)] = atemInput{long: atemCString(b, 2, 20), internal: b[32]}
	case "PrgI", "PrvI", "TrPs":
		me := int(b[0])
		if !st.caps || me >= st.mes || me != 0 {
			return false, false
		}
		st.me0 = true
		switch name {
		case "PrgI":
			st.pgm = u16(2)
		case "PrvI":
			st.pvw = u16(2)
		case "TrPs":
			st.inTrans = b[1] == 1
		}
		return true, false
	case "KeOn", "KeBP", "KeLm", "KACC", "KePt", "KeFS", "KKFP", "KeCk", "KACk", "KeDV":
		me, k := int(b[0]), int(b[1])
		if n, ok := st.keyCount[me]; !ok || k >= n || me != 0 {
			return false, false
		}
		st.me0 = true
		key := st.usk[k]
		if key == nil {
			key = &atemUSK{}
			st.usk[k] = key
		}
		switch name {
		case "KeOn":
			key.onAir = b[2] == 1
		case "KeBP":
			key.fill = u16(6)
		}
		return true, false
	case "DskS", "DskB", "DskP":
		id := int(b[0])
		if !st.caps || id >= st.dsks {
			return false, false
		}
		d := st.dsk[id]
		if d == nil {
			d = &atemDSK{}
			st.dsk[id] = d
		}
		switch name {
		case "DskS":
			d.onAir = b[1] == 1
		case "DskB":
			f := u16(2)
			d.fill = &f
		}
		return true, false
	case "InCm":
		return false, true
	}
	return false, false
}

// Close corta todo. Como disconnect() de la librería: se cierra el socket sin avisar a la ATEM (ella
// suelta la sesión cuando deja de recibir acuses).
func (a *atem) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	if a.stop != nil {
		close(a.stop)
	}
	a.stopAckLocked()
	if a.conn != nil {
		a.conn.Close()
		a.conn = nil
	}
}

// atemCString: bufToNullTerminatedString de lib/atemUtil.js.
func atemCString(b []byte, start, n int) string {
	if start >= len(b) {
		return ""
	}
	end := start + n
	if end > len(b) {
		end = len(b)
	}
	s := b[start:end]
	for i, c := range s {
		if c == 0 {
			return string(s[:i])
		}
	}
	return string(s)
}

// buses: _atemBuses de la 1.5.15. Todo lo que está al aire en la M/E 1: el programa; durante una
// transición también la entrada que entra; el relleno de cada keyer upstream al aire y el de cada
// downstream al aire. PGM gana siempre sobre PVW. Claves input_<n>; las fuentes internas (barras,
// reproductores) también van, sin cámara.
func (st *atemState) buses() (pgmKeys, pvwKeys []string) {
	pgmKeys, pvwKeys = []string{}, []string{}
	if !st.me0 {
		return
	}
	add := func(arr []int, n int) []int {
		if n <= 0 {
			return arr
		}
		for _, x := range arr {
			if x == n {
				return arr
			}
		}
		return append(arr, n)
	}
	var pgm, pvw []int
	pgm = add(pgm, st.pgm)
	pvw = add(pvw, st.pvw)
	if st.inTrans {
		pgm = add(pgm, st.pvw)
	}
	for _, k := range st.usk {
		if k.onAir {
			pgm = add(pgm, k.fill)
		}
	}
	for _, d := range st.dsk {
		if d.onAir && d.fill != nil {
			pgm = add(pgm, *d.fill)
		}
	}
	sort.Ints(pgm)
	sort.Ints(pvw)
	inPgm := map[int]bool{}
	for _, n := range pgm {
		inPgm[n] = true
		pgmKeys = append(pgmKeys, "input_"+strconv.Itoa(n))
	}
	for _, n := range pvw {
		if !inPgm[n] {
			pvwKeys = append(pvwKeys, "input_"+strconv.Itoa(n))
		}
	}
	return
}

// scenes: la lista de la 1.5 (solo las entradas externas, internalPortType 0, ordenadas por número;
// nombre largo del equipo o «Input N») y las claves que el motor mapea solas a la cámara índice+1.
//
// La 1.5 mapeaba la entrada N a la cámara N, sin tope. Las entradas externas de una ATEM son 1, 2, 3…
// seguidas, así que entrada N = posición N y alcanza con la regla del motor. Si faltara un número, se
// corta ahí: nunca se mapea una entrada a una cámara que no es la suya.
// Nuevo en la 2.0: solo hasta la cámara 8, como las demás marcas (Anexo C1-22); TallyComm no acepta más.
func (st *atemState) scenes() ([]Scene, []string) {
	var ids []int
	for id, in := range st.inputs {
		if in.internal == 0 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	list := make([]Scene, len(ids))
	ext := map[int]bool{}
	for i, id := range ids {
		ext[id] = true
		name := st.inputs[id].long
		if name == "" {
			name = "Input " + strconv.Itoa(id)
		}
		list[i] = Scene{Key: "input_" + strconv.Itoa(id), Name: name}
	}
	// Como la 1.5: la entrada N va a la cámara N. Una entrada que falta deja su cámara sin mapear.
	var auto []string
	last := 0
	for n := 1; n <= AutoCam; n++ {
		if ext[n] {
			last = n
		}
	}
	for n := 1; n <= last; n++ {
		k := ""
		if ext[n] {
			k = "input_" + strconv.Itoa(n)
		}
		auto = append(auto, k)
	}
	return list, auto
}
