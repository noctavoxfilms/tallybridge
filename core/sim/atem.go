package sim

// Atem: una ATEM simulada para probar el driver sin equipo. Habla el protocolo UDP de Blackmagic del
// lado de la switcher. Todo se arma a partir de atem-connection 3.9.0 (la librería que usaba la 1.5,
// node_modules/atem-connection/dist), no del driver:
//
//   - transporte: lib/atemSocketChild.js, mirado desde el otro lado (lo que la librería espera recibir);
//   - comandos: el deserialize de cada uno (commands/**/*.js), escrito al revés.

import (
	"bytes"
	"encoding/binary"
	"net"
	"strconv"
	"sync"
	"time"
)

// Versiones del protocolo (ProtocolVersion de enums/index.js).
const (
	AtemV7_2   = 0x00020016 // 131094: la más vieja que soporta la librería
	AtemV8_0_1 = 0x0002001D // 131101: DskS gana un byte (isTowardsOnAir)
	AtemV8_1_1 = 0x0002001E // 131102: _top gana un byte (multiviewers)
)

// Banderas (PacketFlag de atemSocketChild.js), en los 5 bits altos del primer byte.
const (
	atemSimAckRequest = 0x01
	atemSimNewSession = 0x02
	atemSimRetransmit = 0x04
	atemSimAckReply   = 0x10
	atemSimMaxID      = 1 << 15
)

// El saludo que manda atem-connection (COMMAND_CONNECT_HELLO). Solo se acepta este.
var atemSimHello = []byte{0x10, 0x14, 0x53, 0xab, 0x00, 0x00, 0x00, 0x00, 0x00, 0x3a, 0x00, 0x00, 0x01,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}

// AtemInput: una entrada (InPr). Internal es internalPortType (enums InternalPortType): 0 = externa.
type AtemInput struct {
	ID       int
	Long     string
	Short    string
	Internal int
}

// AtemKey: un keyer (upstream o downstream) y su relleno.
type AtemKey struct {
	OnAir bool
	Fill  int
}

// Atem: los campos exportados son el estado de la switcher. Cambiarlos con Set (antes de conectar) o con
// los métodos que empujan el cambio a los clientes.
type Atem struct {
	Addr string
	Port int

	mu     sync.Mutex
	pc     *net.UDPConn
	closed bool
	stop   chan struct{}

	Product    string
	Model      int
	Version    uint32
	MEs        int
	Keyers     int // keyers upstream por M/E (_MeC)
	DSKs       int
	Inputs     []AtemInput
	Pgm, Pvw   int // M/E 1
	Pgm2, Pvw2 int // M/E 2
	InTrans    bool
	Position   int
	Keys       map[int]AtemKey // keyers upstream de la M/E 1
	Dsk        map[int]AtemKey
	Extra      [][]byte     // comandos crudos que van al volcado, antes de InCm
	PerPacket  int          // comandos por paquete en el volcado
	LoseOnce   map[int]bool // números de paquete que «se pierden» la primera vez (prueba de reenvíos)
	Heartbeat  time.Duration
	Resend     time.Duration // reenvía lo que no se acusó después de esto
	Silent     bool          // no contesta ni manda nada (cable desenchufado o equipo apagado)

	hellos, resent int
	sessions       map[string]*atemSimSession
	nextSession    uint16
}

type atemSimSession struct {
	addr        *net.UDPAddr
	helloSess   uint16
	id          uint16
	established bool
	helloAt     time.Time
	helloTries  int
	nextID      uint16
	inflight    []*atemSimPkt
	lastRx      time.Time
	lastBeat    time.Time
}

type atemSimPkt struct {
	id     uint16
	data   []byte
	sentAt time.Time
	tries  int
}

// NewAtem: una ATEM con 2 M/E, 4 keyers por M/E, 2 DSK y 10 entradas externas, más las internas de
// siempre. PGM 1, PVW 2 en la M/E 1; 5 y 6 en la M/E 2.
func NewAtem() (*Atem, error) {
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: nextPort()})
	if err != nil {
		return nil, err
	}
	a := &Atem{pc: pc, stop: make(chan struct{}), Product: "ATEM SIM HD8", Model: 27, Version: AtemV8_1_1,
		MEs: 2, Keyers: 4, DSKs: 2, Pgm: 1, Pvw: 2, Pgm2: 5, Pvw2: 6,
		Keys: map[int]AtemKey{}, Dsk: map[int]AtemKey{}, PerPacket: 3,
		Heartbeat: 50 * time.Millisecond, Resend: 80 * time.Millisecond,
		sessions: map[string]*atemSimSession{}, nextSession: 1}
	for i := 1; i <= 10; i++ {
		name := "Camera " + strconv.Itoa(i)
		switch i {
		case 1:
			name = "CAM A"
		case 2:
			name = "CAM B"
		case 4:
			name = "" // sin nombre: la 1.5 lo muestra como «Input 4»
		}
		a.Inputs = append(a.Inputs, AtemInput{ID: i, Long: name, Short: "C" + strconv.Itoa(i), Internal: 0})
	}
	a.Inputs = append(a.Inputs,
		AtemInput{ID: 0, Long: "Black", Short: "BLK", Internal: 1},
		AtemInput{ID: 1000, Long: "Color Bars", Short: "BARS", Internal: 2},
		AtemInput{ID: 2001, Long: "Color 1", Short: "COL1", Internal: 3},
		AtemInput{ID: 3010, Long: "Media Player 1", Short: "MP1", Internal: 4},
		AtemInput{ID: 3011, Long: "Media Player 1 Key", Short: "MP1K", Internal: 5},
		AtemInput{ID: 6000, Long: "Super Source", Short: "SSRC", Internal: 6},
		AtemInput{ID: 10010, Long: "Program", Short: "PGM", Internal: 128},
		AtemInput{ID: 10011, Long: "Preview", Short: "PVW", Internal: 128},
	)
	a.Addr = pc.LocalAddr().String()
	a.Port = pc.LocalAddr().(*net.UDPAddr).Port
	go a.serve()
	go a.tick()
	return a, nil
}

func (a *Atem) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	close(a.stop)
	a.pc.Close()
}

// Set cambia el estado con el lock tomado (para preparar el volcado antes de conectar).
func (a *Atem) Set(f func(a *Atem)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(a)
}

func (a *Atem) SetSilent(v bool) {
	a.mu.Lock()
	a.Silent = v
	a.mu.Unlock()
}

// Hellos: cuántos saludos llegaron (también estando callada).
func (a *Atem) Hellos() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hellos
}

// Resent: cuántos paquetes se reenviaron por falta de acuse.
func (a *Atem) Resent() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.resent
}

// Clients: las sesiones vivas (que acusaron algo hace poco). La ATEM manda un paquete cada Heartbeat,
// así que un cliente vivo acusa todo el tiempo.
func (a *Atem) Clients() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	window := 3*a.Heartbeat + 150*time.Millisecond
	n := 0
	for _, s := range a.sessions {
		if s.established && time.Since(s.lastRx) < window {
			n++
		}
	}
	return n
}

// ── Transporte ─────────────────────────────────────────────────

// atemSimPacket arma un paquete: banderas<<11 | largo, sesión, acuse, número (atemSocketChild.js).
func atemSimPacket(flags byte, session, ack, id uint16, payload []byte) []byte {
	p := make([]byte, 12+len(payload))
	binary.BigEndian.PutUint16(p[0:], uint16(flags)<<11|uint16(len(p)))
	binary.BigEndian.PutUint16(p[2:], session)
	binary.BigEndian.PutUint16(p[4:], ack)
	binary.BigEndian.PutUint16(p[10:], id)
	copy(p[12:], payload)
	return p
}

func (a *Atem) serve() {
	buf := make([]byte, 2048)
	for {
		n, addr, err := a.pc.ReadFromUDP(buf)
		if err != nil {
			a.mu.Lock()
			closed := a.closed
			a.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		a.handle(addr, append([]byte(nil), buf[:n]...))
	}
}

func (a *Atem) handle(addr *net.UDPAddr, p []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(p) < 12 || int(binary.BigEndian.Uint16(p[0:2])&0x07ff) != len(p) {
		return
	}
	flags := p[0] >> 3
	key := addr.String()
	if flags&atemSimNewSession != 0 {
		if !bytes.Equal(p, atemSimHello) {
			return
		}
		a.hellos++
		if a.Silent {
			return
		}
		s := &atemSimSession{addr: addr, helloSess: binary.BigEndian.Uint16(p[2:4]), nextID: 1}
		a.sessions[key] = s
		a.sendHelloReplyLocked(s)
		return
	}
	if a.Silent {
		return
	}
	s := a.sessions[key]
	if s == nil || flags&atemSimAckReply == 0 {
		return
	}
	session := binary.BigEndian.Uint16(p[2:4])
	ack := binary.BigEndian.Uint16(p[4:6])
	if !s.established {
		// El cliente acusa la respuesta al saludo (número 0) con la sesión del saludo. Recién ahí
		// la ATEM asigna la sesión de verdad y manda el volcado del estado.
		if session == s.helloSess && ack == 0 {
			s.established = true
			s.lastRx = time.Now()
			s.id = 0x8000 | a.nextSession
			a.nextSession++
			a.sendDumpLocked(s)
		}
		return
	}
	if session != s.id {
		return // un acuse con otra sesión no vale
	}
	s.lastRx = time.Now()
	keep := s.inflight[:0]
	for _, pk := range s.inflight {
		if !atemSimCovered(ack, pk.id) {
			keep = append(keep, pk)
		}
	}
	s.inflight = keep
}

func atemSimCovered(ack, id uint16) bool {
	return (int(ack)-int(id)+atemSimMaxID)%atemSimMaxID < atemSimMaxID/2
}

// La respuesta al saludo: bandera NewSessionId, la sesión que propuso el cliente, número 0. El byte 12
// (2 = aceptado) la librería no lo lee.
func (a *Atem) sendHelloReplyLocked(s *atemSimSession) {
	payload := []byte{0x02, 0, 0, 0, 0, 0, 0, 0}
	_, _ = a.pc.WriteToUDP(atemSimPacket(atemSimNewSession, s.helloSess, 0, 0, payload), s.addr)
	s.helloAt = time.Now()
	s.helloTries++
}

func (a *Atem) sendReliableLocked(s *atemSimSession, payload []byte) {
	id := s.nextID
	s.nextID = (s.nextID + 1) % atemSimMaxID
	pk := &atemSimPkt{id: id, data: atemSimPacket(atemSimAckRequest, s.id, 0, id, payload), sentAt: time.Now()}
	s.inflight = append(s.inflight, pk)
	if a.LoseOnce[int(id)] {
		delete(a.LoseOnce, int(id)) // se «pierde»: sigue en vuelo y sale en el reenvío
		return
	}
	_, _ = a.pc.WriteToUDP(pk.data, s.addr)
}

// tick: reenvíos y latido, como hace la ATEM.
func (a *Atem) tick() {
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
		}
		a.mu.Lock()
		now := time.Now()
		for k, s := range a.sessions {
			if a.Silent {
				break // callada: ni reenvíos ni latidos
			}
			if !s.established {
				if now.Sub(s.helloAt) > 200*time.Millisecond {
					if s.helloTries >= 10 {
						delete(a.sessions, k)
						continue
					}
					a.sendHelloReplyLocked(s)
				}
				continue
			}
			if len(s.inflight) > 0 && now.Sub(s.inflight[0].sentAt) > a.Resend {
				if s.inflight[0].tries >= 40 {
					delete(a.sessions, k) // el cliente ya no está
					continue
				}
				// Se reenvía desde el más viejo sin acuse, en orden, con la bandera IsRetransmit.
				for _, pk := range s.inflight {
					pk.data[0] |= atemSimRetransmit << 3
					_, _ = a.pc.WriteToUDP(pk.data, s.addr)
					pk.sentAt = now
					pk.tries++
					a.resent++
				}
			}
			if now.Sub(s.lastBeat) >= a.Heartbeat {
				s.lastBeat = now
				a.sendReliableLocked(s, nil) // latido: un paquete vacío que pide acuse
			}
		}
		a.mu.Unlock()
	}
}

// ── Comandos (el deserialize de atem-connection, escrito al revés) ──

// AtemCommand arma un comando: <largo:u16><0:u16><nombre><cuerpo>, con el largo contando la cabecera
// de 8 bytes (lib/atemSocket.js, _parseCommands).
func AtemCommand(name string, body []byte) []byte {
	c := make([]byte, 8+len(body))
	binary.BigEndian.PutUint16(c[0:], uint16(len(c)))
	copy(c[4:8], name)
	copy(c[8:], body)
	return c
}

func atemBE16(b []byte, off, v int) { binary.BigEndian.PutUint16(b[off:], uint16(v)) }

func atemBool(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// _ver (DeviceProfile/versionCommand.js): readUInt32BE(0).
func atemVer(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return AtemCommand("_ver", b)
}

// _pin (DeviceProfile/productIdentifierCommand.js): nombre terminado en 0 en los bytes 0..40, modelo @40.
func atemPin(name string, model int) []byte {
	b := make([]byte, 44)
	copy(b[0:39], name)
	b[40] = byte(model)
	return AtemCommand("_pin", b)
}

// _top (DeviceProfile/topologyCommand.js): M/E @0, fuentes @1, DSK @2, aux @3, mix minus @4,
// reproductores @5; con versión > V8_0_1 hay un byte de multiviewers en el 6 y lo demás se corre uno.
// 24 bytes: la librería lee hasta el 22+corrimiento cuando el cuerpo pasa de 20.
func atemTop(version uint32, mes, dsks int) []byte {
	off := 0
	b := make([]byte, 24)
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(mes), 40, byte(dsks), 1, 0, 2
	if version > AtemV8_0_1 {
		off = 1
		b[6] = 1 // multiviewers
	}
	b[6+off] = 1  // puertos serie
	b[7+off] = 4  // hyperdecks
	b[8+off] = 1  // DVE
	b[9+off] = 1  // stingers
	b[12+off] = 2 // talkback
	b[17+off] = 1 // control de cámaras
	return AtemCommand("_top", b)
}

// _MeC (DeviceProfile/mixEffectBlockConfigCommand.js): M/E @0, keyers @1.
func atemMeC(me, keys int) []byte {
	return AtemCommand("_MeC", []byte{byte(me), byte(keys), 0, 0})
}

// InPr (Inputs/InputPropertiesCommand.js): id u16 @0, nombre largo @2 (20), corto @22 (4),
// areNamesDefault @26, externalPorts u16 @28, externalPortType u16 @30, internalPortType @32,
// sourceAvailability @34, meAvailability @35.
func atemInPr(in AtemInput) []byte {
	b := make([]byte, 36)
	atemBE16(b, 0, in.ID)
	copy(b[2:22], in.Long)
	copy(b[22:26], in.Short)
	atemBE16(b, 28, 1)
	atemBE16(b, 30, 1)
	b[32] = byte(in.Internal)
	b[34], b[35] = 0x1f, 0x03
	return AtemCommand("InPr", b)
}

// PrgI / PrvI (MixEffects/ProgramInputCommand.js, PreviewInputCommand.js): M/E @0, fuente u16 @2.
func atemPrgI(me, src int) []byte {
	b := make([]byte, 4)
	b[0] = byte(me)
	atemBE16(b, 2, src)
	return AtemCommand("PrgI", b)
}

func atemPrvI(me, src int) []byte {
	b := make([]byte, 8)
	b[0] = byte(me)
	atemBE16(b, 2, src)
	return AtemCommand("PrvI", b)
}

// TrPs (MixEffects/Transition/TransitionPositionCommand.js): M/E @0, inTransition @1 (1 = sí),
// cuadros restantes @2, posición u16 @4.
func atemTrPs(me int, in bool, pos int) []byte {
	b := make([]byte, 8)
	b[0], b[1], b[2] = byte(me), atemBool(in), 25
	atemBE16(b, 4, pos)
	return AtemCommand("TrPs", b)
}

// KeOn (MixEffects/Key/MixEffectKeyOnAirCommand.js): M/E @0, keyer @1, al aire @2 (1 = sí).
func atemKeOn(me, k int, on bool) []byte {
	return AtemCommand("KeOn", []byte{byte(me), byte(k), atemBool(on), 0})
}

// KeBP (MixEffects/Key/MixEffectKeyPropertiesGetCommand.js): M/E @0, keyer @1, tipo @2, canFly @4,
// flyEnabled @5, fill u16 @6, cut u16 @8, máscara @10..20.
func atemKeBP(me, k, fill int) []byte {
	b := make([]byte, 20)
	b[0], b[1], b[2], b[4] = byte(me), byte(k), 0, 1
	atemBE16(b, 6, fill)
	atemBE16(b, 8, fill+1)
	return AtemCommand("KeBP", b)
}

// DskB (DownstreamKey/DownstreamKeySourcesCommand.js): keyer @0, fill u16 @2, cut u16 @4.
func atemDskB(id, fill int) []byte {
	b := make([]byte, 8)
	b[0] = byte(id)
	atemBE16(b, 2, fill)
	atemBE16(b, 4, fill+1)
	return AtemCommand("DskB", b)
}

// DskS (DownstreamKey/DownstreamKeyStateCommand.js): keyer @0, al aire @1, en transición @2, auto @3,
// cuadros restantes @4. Desde V8_0_1 (DownstreamKeyStateV8Command): isTowardsOnAir @4 y cuadros @5.
func atemDskS(version uint32, id int, on bool) []byte {
	b := make([]byte, 8)
	b[0], b[1] = byte(id), atemBool(on)
	if version >= AtemV8_0_1 {
		b[4], b[5] = 0, 25
	} else {
		b[4] = 25
	}
	return AtemCommand("DskS", b)
}

// InCm (InitCompleteCommand.js): fin del volcado. La librería no lee el cuerpo, pero tiene que haber
// algo: solo separa comandos mientras quedan más de 8 bytes.
func atemInCm() []byte { return AtemCommand("InCm", []byte{1, 0, 0, 0}) }

// sendDumpLocked: el estado entero al abrir la sesión, en varios paquetes, como la ATEM.
func (a *Atem) sendDumpLocked(s *atemSimSession) {
	cmds := [][]byte{atemVer(a.Version), atemPin(a.Product, a.Model), atemTop(a.Version, a.MEs, a.DSKs)}
	for me := 0; me < a.MEs; me++ {
		cmds = append(cmds, atemMeC(me, a.Keyers))
	}
	for _, in := range a.Inputs {
		cmds = append(cmds, atemInPr(in))
	}
	for me := 0; me < a.MEs; me++ {
		pgm, pvw := a.Pgm, a.Pvw
		if me == 1 {
			pgm, pvw = a.Pgm2, a.Pvw2
		}
		cmds = append(cmds, atemPrgI(me, pgm), atemPrvI(me, pvw), atemTrPs(me, me == 0 && a.InTrans, a.Position))
		for k := 0; k < a.Keyers; k++ {
			key := AtemKey{}
			if me == 0 {
				key = a.Keys[k]
			}
			cmds = append(cmds, atemKeBP(me, k, key.Fill), atemKeOn(me, k, key.OnAir))
		}
	}
	for id := 0; id < a.DSKs; id++ {
		d := a.Dsk[id]
		cmds = append(cmds, atemDskB(id, d.Fill), atemDskS(a.Version, id, d.OnAir))
	}
	cmds = append(cmds, a.Extra...)
	cmds = append(cmds, atemInCm())
	per := a.PerPacket
	if per < 1 {
		per = 1
	}
	for i := 0; i < len(cmds); i += per {
		end := i + per
		if end > len(cmds) {
			end = len(cmds)
		}
		a.sendReliableLocked(s, bytes.Join(cmds[i:end], nil))
	}
}

// push manda un paquete con estos comandos a cada cliente.
func (a *Atem) pushLocked(cmds ...[]byte) {
	if a.Silent {
		return
	}
	payload := bytes.Join(cmds, nil)
	for _, s := range a.sessions {
		if s.established {
			a.sendReliableLocked(s, payload)
		}
	}
}

// Cut: corte en la M/E 1 (PrgI y PrvI en el mismo paquete).
func (a *Atem) Cut(pgm, pvw int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Pgm, a.Pvw = pgm, pvw
	a.pushLocked(atemPrgI(0, pgm), atemPrvI(0, pvw))
}

// CutME2: corte en la M/E 2 (no tiene que dar tally).
func (a *Atem) CutME2(pgm, pvw int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Pgm2, a.Pvw2 = pgm, pvw
	a.pushLocked(atemPrgI(1, pgm), atemPrvI(1, pvw))
}

// Transition: la palanca de la M/E 1 en movimiento (un TrPs por cuadro).
func (a *Atem) Transition(in bool, pos int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.InTrans, a.Position = in, pos
	a.pushLocked(atemTrPs(0, in, pos))
}

// EndTransition: termina la transición; los buses ya intercambiados.
func (a *Atem) EndTransition(pgm, pvw int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Pgm, a.Pvw, a.InTrans, a.Position = pgm, pvw, false, 0
	a.pushLocked(atemPrgI(0, pgm), atemPrvI(0, pvw), atemTrPs(0, false, 0))
}

// Key: un keyer upstream de la M/E 1 (su relleno y si está al aire).
func (a *Atem) Key(k int, on bool, fill int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Keys[k] = AtemKey{OnAir: on, Fill: fill}
	a.pushLocked(atemKeBP(0, k, fill), atemKeOn(0, k, on))
}

// DSK: un keyer downstream.
func (a *Atem) DSK(id int, on bool, fill int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Dsk[id] = AtemKey{OnAir: on, Fill: fill}
	a.pushLocked(atemDskB(id, fill), atemDskS(a.Version, id, on))
}
