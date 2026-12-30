package sim

// Vmix: un vMix con su API TCP (texto, líneas terminadas en \r\n). Al conectar dice su versión
// («VERSION OK …»), contesta SUBSCRIBE/UNSUBSCRIBE TALLY, TALLY y XML, y a los suscriptos les empuja
// «TALLY OK <estado>» en cada cambio.

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
)

type Vmix struct {
	Addr string
	Port int

	mu       sync.Mutex
	ln       net.Listener
	conns    map[net.Conn]*vmixClient
	Inputs   []string // título de cada entrada; hay tantas entradas como títulos
	Tally    string   // un carácter por entrada: 0 libre, 1 al aire, 2 preview
	Version  string
	Edition  string
	Silent   bool // no contesta nada (conexión medio abierta)
	Received []string
}

type vmixClient struct{ subscribed bool }

func NewVmix() (*Vmix, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(nextPort()))
	if err != nil {
		return nil, err
	}
	v := &Vmix{ln: ln, conns: map[net.Conn]*vmixClient{},
		Inputs: []string{"Cam A", "Cam B", "Cam C", "Slides"}, Tally: "1200",
		Version: "27.0.0.49", Edition: "4K"}
	v.Addr = ln.Addr().String()
	_, p, _ := net.SplitHostPort(v.Addr)
	v.Port, _ = strconv.Atoi(p)
	go v.accept()
	return v, nil
}

func (v *Vmix) Close() {
	v.ln.Close()
	v.Drop()
}

// Drop corta las conexiones abiertas (vMix se cierra).
func (v *Vmix) Drop() {
	v.mu.Lock()
	for c := range v.conns {
		c.Close()
		delete(v.conns, c)
	}
	v.mu.Unlock()
}

func (v *Vmix) Clients() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.conns)
}

func (v *Vmix) SetSilent(b bool) {
	v.mu.Lock()
	v.Silent = b
	v.mu.Unlock()
}

// Commands: los comandos recibidos, en orden y sin el \r\n.
func (v *Vmix) Commands() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.Received...)
}

func (v *Vmix) accept() {
	for {
		c, err := v.ln.Accept()
		if err != nil {
			return
		}
		v.mu.Lock()
		v.conns[c] = &vmixClient{}
		hello := !v.Silent
		ver := v.Version
		v.mu.Unlock()
		if hello {
			_, _ = c.Write([]byte("VERSION OK " + ver + "\r\n"))
		}
		go v.serve(c)
	}
}

func (v *Vmix) serve(c net.Conn) {
	defer func() {
		c.Close()
		v.mu.Lock()
		delete(v.conns, c)
		v.mu.Unlock()
	}()
	r := bufio.NewReader(c)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimRight(line, "\r\n")
		v.mu.Lock()
		v.Received = append(v.Received, cmd)
		cl := v.conns[c]
		silent := v.Silent
		var out string
		if !silent && cl != nil {
			switch cmd {
			case "SUBSCRIBE TALLY":
				cl.subscribed = true
				out = "SUBSCRIBE OK TALLY\r\n"
			case "UNSUBSCRIBE TALLY":
				cl.subscribed = false
				out = "UNSUBSCRIBE OK TALLY\r\n"
			case "TALLY":
				out = "TALLY OK " + v.Tally + "\r\n"
			case "XML":
				// El largo cuenta los bytes del XML con su \r\n final.
				doc := v.xmlLocked() + "\r\n"
				out = fmt.Sprintf("XML %d\r\n%s", len(doc), doc)
			}
		}
		v.mu.Unlock()
		if out != "" {
			_, _ = c.Write([]byte(out))
		}
	}
}

func (v *Vmix) xmlLocked() string {
	var b bytes.Buffer
	esc := func(s string) string {
		var e bytes.Buffer
		_ = xml.EscapeText(&e, []byte(s))
		return strings.ReplaceAll(e.String(), `"`, "&#34;")
	}
	fmt.Fprintf(&b, "<vmix><version>%s</version><edition>%s</edition><inputs>", esc(v.Version), esc(v.Edition))
	for i, t := range v.Inputs {
		fmt.Fprintf(&b, `<input key="k%d" number="%d" type="Capture" title="%s" shortTitle="%s" state="Running">%s</input>`,
			i+1, i+1, esc(t), esc(t), esc(t))
	}
	b.WriteString("</inputs><overlays><overlay number=\"1\"/></overlays><preview>2</preview><active>1</active></vmix>")
	return b.String()
}

// SetInputs cambia las entradas (sin avisar: vMix lo dice en el próximo tally).
func (v *Vmix) SetInputs(titles []string) {
	v.mu.Lock()
	v.Inputs = append([]string(nil), titles...)
	v.mu.Unlock()
}

// SetTally cambia el estado y lo empuja a los suscriptos, como vMix en un corte.
func (v *Vmix) SetTally(t string) {
	v.mu.Lock()
	v.Tally = t
	var cs []net.Conn
	if !v.Silent {
		for c, cl := range v.conns {
			if cl.subscribed {
				cs = append(cs, c)
			}
		}
	}
	v.mu.Unlock()
	for _, c := range cs {
		_, _ = c.Write([]byte("TALLY OK " + t + "\r\n"))
	}
}
