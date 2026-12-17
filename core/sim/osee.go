// Package sim tiene switchers simulados para probar el motor sin equipos. Cada simulador habla el
// protocolo real de su marca (el que lee el motor) en 127.0.0.1 y un puerto libre. No importa el
// paquete core: el armado de tramas se repite acá a propósito, así una prueba no puede pasar por usar
// el mismo código de los dos lados sin querer.
package sim

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync"
)

// Osee: una GoStream que contesta los get del tally y empuja los cambios.
type Osee struct {
	Addr string // host:puerto donde escucha
	Port int

	mu        sync.Mutex
	ln        net.Listener
	conns     map[net.Conn]bool
	Name      string
	Sources   []int
	Short     map[int]string // shortName de cada fuente (nil = no contesta shortName)
	Pgm, Pvw  []int
	Windows   map[int][2]int // ventana → {fuente, encendida 0/1}
	Silent    bool           // deja de contestar (para probar el sondeo)
	Received  []string       // actionId de cada pedido recibido, en orden
	NoTally   bool           // firmware viejo: no contesta pgmTally/pvwTally
	PgmSource int            // para pgmIndex/pvwIndex
	PvwSource int
}

func NewOsee() (*Osee, error) { return NewOseeAt("127.0.0.1:0") }

// NewOseeAt escucha en una dirección fija (para probar la app, que usa el puerto real 19010).
func NewOseeAt(addr string) (*Osee, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	o := &Osee{ln: ln, conns: map[net.Conn]bool{}, Name: "GoStream_SIM",
		Sources: []int{1, 2, 3, 4, 4001, 4002, 4003, 4004, 3010, 3020, 5001},
		Windows: map[int][2]int{}}
	o.Addr = ln.Addr().String()
	_, p, _ := net.SplitHostPort(o.Addr)
	o.Port, _ = strconv.Atoi(p)
	go o.accept()
	return o, nil
}

func (o *Osee) Close() {
	o.ln.Close()
	o.mu.Lock()
	for c := range o.conns {
		c.Close()
	}
	o.mu.Unlock()
}

// Drop corta las conexiones abiertas (la switcher se reinicia).
func (o *Osee) Drop() {
	o.mu.Lock()
	for c := range o.conns {
		c.Close()
		delete(o.conns, c)
	}
	o.mu.Unlock()
}

func (o *Osee) Clients() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.conns)
}

func (o *Osee) accept() {
	for {
		c, err := o.ln.Accept()
		if err != nil {
			return
		}
		o.mu.Lock()
		o.conns[c] = true
		o.mu.Unlock()
		go o.serve(c)
	}
}

func oseePack(id, typ string, value any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"id": id, "type": typ, "value": value})
	payload := bytes.TrimRight(buf.Bytes(), "\n")
	f := []byte{0xEB, 0xA6, 0x00}
	f = binary.LittleEndian.AppendUint16(f, uint16(len(payload)+2))
	f = append(f, payload...)
	crc := uint16(0xFFFF)
	for _, b := range f {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return binary.LittleEndian.AppendUint16(f, crc)
}

func (o *Osee) serve(c net.Conn) {
	defer func() {
		c.Close()
		o.mu.Lock()
		delete(o.conns, c)
		o.mu.Unlock()
	}()
	buf := make([]byte, 0, 4096)
	chunk := make([]byte, 4096)
	for {
		n, err := c.Read(chunk)
		if err != nil {
			return
		}
		buf = append(buf, chunk[:n]...)
		for len(buf) >= 7 {
			i := bytes.Index(buf, []byte{0xEB, 0xA6})
			if i < 0 {
				buf = buf[:0]
				break
			}
			buf = buf[i:]
			if len(buf) < 5 {
				break
			}
			total := int(binary.LittleEndian.Uint16(buf[3:5])) + 5
			if len(buf) < total {
				break
			}
			var m struct {
				ID    string `json:"id"`
				Type  string `json:"type"`
				Value []any  `json:"value"`
			}
			_ = json.Unmarshal(buf[5:total-2], &m)
			buf = buf[total:]
			o.answer(c, m.ID, m.Value)
		}
	}
}

func (o *Osee) answer(c net.Conn, id string, value []any) {
	o.mu.Lock()
	o.Received = append(o.Received, id)
	if o.Silent {
		o.mu.Unlock()
		return
	}
	var out []byte
	switch id {
	case "deviceName":
		out = oseePack(id, "res", []any{o.Name})
	case "inputMode":
		out = oseePack(id, "res", []any{1})
	case "inputList":
		parts := make([]string, len(o.Sources))
		for i, s := range o.Sources {
			parts[i] = strconv.Itoa(s)
		}
		out = oseePack(id, "res", strings.Join(parts, ","))
	case "shortName":
		if o.Short != nil && len(value) > 0 {
			src := int(value[0].(float64))
			if n, ok := o.Short[src]; ok {
				out = oseePack(id, "res", []any{src, n})
			}
		}
	case "multiSourceWindowCount":
		out = oseePack(id, "res", []any{4})
	case "multiSourceWindowEnable", "multiSourceWindowSource":
		if len(value) > 0 {
			w := int(value[0].(float64))
			st := o.Windows[w]
			v := st[1]
			if id == "multiSourceWindowSource" {
				v = st[0]
			}
			out = oseePack(id, "res", []any{w, v})
		}
	case "pgmTally":
		if !o.NoTally {
			out = oseePack(id, "res", ints(o.Pgm))
		}
	case "pvwTally":
		if !o.NoTally {
			out = oseePack(id, "res", ints(o.Pvw))
		}
	case "pgmIndex":
		out = oseePack(id, "res", []any{o.PgmSource})
	case "pvwIndex":
		out = oseePack(id, "res", []any{o.PvwSource})
	}
	o.mu.Unlock()
	if out != nil {
		_, _ = c.Write(out)
	}
}

func ints(a []int) []any {
	out := make([]any, len(a))
	for i, v := range a {
		out[i] = v
	}
	return out
}

// SetTally cambia los buses y lo empuja a los clientes (pus), como la switcher en un corte.
func (o *Osee) SetTally(pgm, pvw []int) {
	o.mu.Lock()
	o.Pgm, o.Pvw = pgm, pvw
	var cs []net.Conn
	for c := range o.conns {
		cs = append(cs, c)
	}
	o.mu.Unlock()
	for _, c := range cs {
		_, _ = c.Write(append(oseePack("pgmTally", "pus", ints(pgm)), oseePack("pvwTally", "pus", ints(pvw))...))
	}
}

// SetWindow cambia una ventana del MultiSource y lo empuja.
func (o *Osee) SetWindow(w, source int, enabled bool) {
	e := 0
	if enabled {
		e = 1
	}
	o.mu.Lock()
	o.Windows[w] = [2]int{source, e}
	var cs []net.Conn
	for c := range o.conns {
		cs = append(cs, c)
	}
	o.mu.Unlock()
	for _, c := range cs {
		_, _ = c.Write(append(oseePack("multiSourceWindowSource", "pus", []any{w, source}),
			oseePack("multiSourceWindowEnable", "pus", []any{w, e})...))
	}
}

func (o *Osee) SetSilent(v bool) {
	o.mu.Lock()
	o.Silent = v
	o.mu.Unlock()
}
