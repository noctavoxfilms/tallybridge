package sim

// AVMatrix: una switcher AVMatrix (HVS0402U y familia) por UDP en 127.0.0.1. Armada a partir de la
// 1.5.15, de docs/TALLYBRIDGE.md y del módulo lygilygi/companion-module-avmatrix, no del código del
// puente:
//
//   - escucha en un puerto libre (el 19523 del equipo real) y contesta a la IP que le habló, en el
//     puerto ReplyPort (el 19522 fijo del equipo real; 0 = al puerto de origen);
//   - trama: 5A, largo total (uint16 LE), 00 00 00, largo de datos (1 + carga), comando, carga, suma de
//     los bytes anteriores (& FF), DD. Una trama con la suma mal se ignora;
//   - FE [01] (sincronía): vuelca el estado: 12 [PGM], 13 [PVW], 11 [05 mute], y, si DumpFTB, 11 [03 FTB];
//     FF [01] (ping): contesta FF [01];
//   - los cambios (un corte, el FTB) se empujan solos, como hace el equipo.
//
// Si el volcado del equipo real incluye el estado del FTB no se sabe (Anexo C, C3-1): se prueban los dos.

import (
	"encoding/binary"
	"net"
	"sync"
)

type AVMatrix struct {
	Addr string
	Port int

	// wmu ordena lo que sale: un volcado y un cambio empujado no se mezclan, y lo que dice cada trama
	// es el estado del momento en que sale (el equipo real atiende de a uno).
	wmu         sync.Mutex
	mu          sync.Mutex
	conn        *net.UDPConn
	replyPort   int
	peer        *net.UDPAddr
	pgm, pvw    byte
	ftb         bool
	dumpFTB     bool
	silent      bool
	badChecksum bool
	received    [][]byte
}

// NewAVMatrix: replyPort es adonde contesta (0 = al puerto de origen de cada pedido).
func NewAVMatrix(replyPort int) (*AVMatrix, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: nextPort()})
	if err != nil {
		return nil, err
	}
	a := &AVMatrix{conn: c, replyPort: replyPort, Port: c.LocalAddr().(*net.UDPAddr).Port, pgm: 1, pvw: 2}
	a.Addr = c.LocalAddr().String()
	go a.serve()
	return a, nil
}

func (a *AVMatrix) Close() { a.conn.Close() }

// avmFrame arma una trama del equipo. bad = suma mal a propósito.
func avmFrame(cmd byte, payload []byte, bad bool) []byte {
	n := 10 + len(payload)
	f := make([]byte, 0, n)
	f = append(f, 0x5A)
	f = binary.LittleEndian.AppendUint16(f, uint16(n))
	f = append(f, 0x00, 0x00, 0x00, byte(len(payload)+1), cmd)
	f = append(f, payload...)
	sum := 0
	for _, b := range f {
		sum += int(b)
	}
	cs := byte(sum & 0xFF)
	if bad {
		cs++
	}
	return append(f, cs, 0xDD)
}

// avmCheck: lo que el equipo acepta (inicio, fin, largo y suma).
func avmCheck(f []byte) (cmd byte, payload []byte, ok bool) {
	if len(f) < 10 || f[0] != 0x5A || f[len(f)-1] != 0xDD || int(binary.LittleEndian.Uint16(f[1:3])) != len(f) {
		return 0, nil, false
	}
	sum := 0
	for _, b := range f[:len(f)-2] {
		sum += int(b)
	}
	if byte(sum&0xFF) != f[len(f)-2] {
		return 0, nil, false
	}
	dl := int(f[6])
	if dl < 1 || 8+dl-1 > len(f)-2 {
		return 0, nil, false
	}
	return f[7], f[8 : 8+dl-1], true
}

func (a *AVMatrix) serve() {
	buf := make([]byte, 2048)
	for {
		n, from, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		f := append([]byte(nil), buf[:n]...)
		a.wmu.Lock()
		a.mu.Lock()
		a.received = append(a.received, f)
		a.peer = from
		silent, bad := a.silent, a.badChecksum
		pgm, pvw, ftb, dumpFTB := a.pgm, a.pvw, a.ftb, a.dumpFTB
		a.mu.Unlock()
		if silent {
			a.wmu.Unlock()
			continue
		}
		cmd, payload, ok := avmCheck(f)
		if !ok {
			a.wmu.Unlock()
			continue
		}
		var out [][]byte
		switch {
		case cmd == 0xFE && len(payload) == 1 && payload[0] == 0x01:
			out = append(out, avmFrame(0x12, []byte{pgm}, bad), avmFrame(0x13, []byte{pvw}, bad),
				avmFrame(0x11, []byte{0x05, 0x00}, bad)) // mute apagado: no es del tally
			if dumpFTB {
				out = append(out, avmFrame(0x11, []byte{0x03, avmBool(ftb)}, bad))
			}
		case cmd == 0xFF:
			out = append(out, avmFrame(0xFF, []byte{0x01}, bad))
		}
		for _, p := range out {
			a.write(p)
		}
		a.wmu.Unlock()
	}
}

func avmBool(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// write manda al puente: a la IP que habló, en el puerto de respuesta.
func (a *AVMatrix) write(p []byte) {
	a.mu.Lock()
	peer, port := a.peer, a.replyPort
	a.mu.Unlock()
	if peer == nil {
		return
	}
	to := &net.UDPAddr{IP: peer.IP, Port: peer.Port}
	if port != 0 {
		to.Port = port
	}
	_, _ = a.conn.WriteToUDP(p, to)
}

// change cambia el estado y lo empuja, sin mezclarse con un volcado en curso.
func (a *AVMatrix) change(set func(), cmd byte, payload ...byte) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	a.mu.Lock()
	set()
	silent, bad := a.silent, a.badChecksum
	a.mu.Unlock()
	if !silent {
		a.write(avmFrame(cmd, payload, bad))
	}
}

// SetPgm: un corte (el equipo empuja 12 [n]).
func (a *AVMatrix) SetPgm(n byte) { a.change(func() { a.pgm = n }, 0x12, n) }

// SetPvw: cambia el preview (13 [n]).
func (a *AVMatrix) SetPvw(n byte) { a.change(func() { a.pvw = n }, 0x13, n) }

// SetFTB: prende o apaga el fundido a negro (11 [03 1/0]).
func (a *AVMatrix) SetFTB(on bool) { a.change(func() { a.ftb = on }, 0x11, 0x03, avmBool(on)) }

// SetState cambia el estado sin empujarlo (llega con la próxima sincronía).
func (a *AVMatrix) SetState(pgm, pvw byte) {
	a.mu.Lock()
	a.pgm, a.pvw = pgm, pvw
	a.mu.Unlock()
}

// SetDumpFTB: si el volcado de la sincronía incluye el estado del FTB.
func (a *AVMatrix) SetDumpFTB(v bool) {
	a.mu.Lock()
	a.dumpFTB = v
	a.mu.Unlock()
}

// SetSilent: deja de contestar (apagada, cable desenchufado).
func (a *AVMatrix) SetSilent(v bool) {
	a.mu.Lock()
	a.silent = v
	a.mu.Unlock()
}

// SetBadChecksum: contesta con la suma mal (un modelo que el puente no sabe leer).
func (a *AVMatrix) SetBadChecksum(v bool) {
	a.mu.Lock()
	a.badChecksum = v
	a.mu.Unlock()
}

// Received: las tramas recibidas, en orden.
func (a *AVMatrix) Received() [][]byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([][]byte, len(a.received))
	copy(out, a.received)
	return out
}

// SendRaw manda bytes sueltos al puente.
func (a *AVMatrix) SendRaw(p []byte) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	a.write(p)
}
