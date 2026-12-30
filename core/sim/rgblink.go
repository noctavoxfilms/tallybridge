package sim

// RGBlink: una RGBlink mini por UDP en 127.0.0.1 y un puerto libre. Armado a partir de la 1.5.15, de
// docs/TALLYBRIDGE.md y del módulo rgblink-mini de Companion (Bitfocus), no del código del puente:
//
//   - recibe comandos de 19 caracteres «<T» ADDR SN CMD DAT1 DAT2 DAT3 DAT4 CS «>»; si la suma no da,
//     el comando se ignora (así una suma mal armada en el puente hace fallar la prueba);
//   - contesta cada comando con «<F» y los mismos campos (y su suma). Al saludo 68 66 01 contesta
//     «<F…686601…>» (el ejemplo del módulo de Companion es «<F00006866010000CF>»);
//   - al pedido del estado especial (F1 40 01) contesta «<F…F140011600…>» y después el paquete binario
//     de 22 bytes del tally: byte 0 = PVW, byte 2 = PGM, contados desde 0 (0 = Input 1).
//
// No empuja nada por su cuenta: el tally solo se entera al sondear, como con el equipo.

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
)

type RGBlink struct {
	Addr string
	Port int

	mu       sync.Mutex
	conn     *net.UDPConn
	peer     *net.UDPAddr
	pgmRaw   byte // byte 2 del paquete de tally
	pvwRaw   byte // byte 0
	silent   bool
	noHello  bool
	received []string
}

func NewRGBlink() (*RGBlink, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: nextPort()})
	if err != nil {
		return nil, err
	}
	r := &RGBlink{conn: c, Port: c.LocalAddr().(*net.UDPAddr).Port}
	r.Addr = c.LocalAddr().String()
	go r.serve()
	return r, nil
}

func (r *RGBlink) Close() { r.conn.Close() }

// SetTally pone las entradas en PGM y PVW, contadas desde 1 (0 = un valor fuera de rango, 0xFF).
func (r *RGBlink) SetTally(pgm, pvw int) {
	raw := func(n int) byte {
		if n < 1 {
			return 0xFF
		}
		return byte(n - 1)
	}
	r.SetRaw(raw(pgm), raw(pvw))
}

// SetRaw pone los bytes tal cual (para probar valores fuera de 0..3).
func (r *RGBlink) SetRaw(pgm, pvw byte) {
	r.mu.Lock()
	r.pgmRaw, r.pvwRaw = pgm, pvw
	r.mu.Unlock()
}

// SetSilent: el equipo deja de contestar (apagado, cable desenchufado).
func (r *RGBlink) SetSilent(v bool) {
	r.mu.Lock()
	r.silent = v
	r.mu.Unlock()
}

// SetNoHello: no contesta el saludo, solo el sondeo.
func (r *RGBlink) SetNoHello(v bool) {
	r.mu.Lock()
	r.noHello = v
	r.mu.Unlock()
}

// Received: los comandos recibidos, en orden (también los que tenían la suma mal).
func (r *RGBlink) Received() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.received...)
}

// SendRaw manda bytes sueltos al último que habló con el equipo.
func (r *RGBlink) SendRaw(b []byte) {
	r.mu.Lock()
	peer := r.peer
	r.mu.Unlock()
	if peer != nil {
		_, _ = r.conn.WriteToUDP(b, peer)
	}
}

// rgbSum: la suma de los campos hex de dos cifras, módulo 256, en dos cifras hex mayúsculas.
func rgbSum(fields []string) string {
	total := 0
	for _, f := range fields {
		v, err := strconv.ParseUint(f, 16, 8)
		if err != nil {
			return "??"
		}
		total += int(v)
	}
	return fmt.Sprintf("%02X", total%256)
}

func (r *RGBlink) serve() {
	buf := make([]byte, 2048)
	for {
		n, from, err := r.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		cmd := string(buf[:n])
		r.mu.Lock()
		r.received = append(r.received, cmd)
		r.peer = from
		silent, noHello := r.silent, r.noHello
		pgm, pvw := r.pgmRaw, r.pvwRaw
		r.mu.Unlock()
		if silent || len(cmd) != 19 || !strings.HasPrefix(cmd, "<T") || cmd[18] != '>' {
			continue
		}
		// ADDR SN CMD DAT1 DAT2 DAT3 DAT4 CS, de a dos caracteres desde la posición 2.
		f := make([]string, 8)
		for i := range f {
			f[i] = cmd[2+2*i : 4+2*i]
		}
		if rgbSum(f[:7]) != f[7] {
			continue // suma mal: el equipo no contesta
		}
		addr, sn, c, d1, d2, d3, d4 := f[0], f[1], f[2], f[3], f[4], f[5], f[6]
		var replies [][]byte
		switch {
		case c == "68" && d1 == "66" && d2 == "01":
			if noHello {
				continue
			}
		case c == "F1" && d1 == "40" && d2 == "01":
			d3, d4 = "16", "00" // «F140011600»: estado leído, 22 bytes
		}
		fields := []string{addr, sn, c, d1, d2, d3, d4}
		resp := "<F" + strings.Join(fields, "") + rgbSum(fields) + ">"
		replies = append(replies, []byte(resp))
		if c == "F1" && d1 == "40" && d2 == "01" {
			pkt := make([]byte, 22)
			for i := range pkt {
				pkt[i] = 0x10 + byte(i) // relleno: el puente solo mira los bytes 0 y 2
			}
			pkt[0], pkt[2] = pvw, pgm
			replies = append(replies, pkt)
		}
		for _, p := range replies {
			_, _ = r.conn.WriteToUDP(p, from)
		}
	}
}
