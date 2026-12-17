package core

// vMix por su API TCP (puerto 8099), texto plano sin contraseña. Cada línea termina en \r\n:
//
//	SUBSCRIBE TALLY  → SUBSCRIBE OK TALLY, y después vMix empuja «TALLY OK <estado>» en cada cambio
//	TALLY            → TALLY OK <estado>
//	XML              → XML <largo>\r\n y <largo> bytes con el estado completo (entradas con su título)
//
// <estado> tiene un carácter por entrada: 0 libre, 1 al aire, 2 preview. La lógica es la de la 1.5.15
// (bridge.js: vmixConnect, _processVmixBuffer, _handleVmixTally, vmixDisconnect). Las claves del mapeo
// son «input_N» (N = número de entrada en vMix), igual que en la 1.5. vMix usa la ruta de varias
// claves por bus (TallyMulti): todas las entradas marcadas al aire, también las de overlays y PiP.

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

func init() { registerDriver("vmix", func() Driver { return &vmix{} }) }

// Variables y no constantes: las pruebas las cambian.
var (
	// Nuevo en la 2.0: latido. Sin cortes vMix no manda nada, así que el silencio no prueba nada; un
	// TCP medio abierto dejaba «conectado» para siempre. Cada 5 s se pide el tally (barato, y además
	// vuelve a sincronizarlo) y a los 15 s sin recibir nada se da por perdido.
	vmixKeepalive = newDur(5 * time.Second)
	vmixRxTimeout = newDur(15 * time.Second)
)

const (
	vmixConnTimeout = 5 * time.Second
	vmixFirstInputs = 8     // la lista genérica con que arranca la 1.5
	vmixBufMax      = 10240 // contra datos sin fin de línea: pasado esto…
	vmixBufKeep     = 2048  // …se queda con lo último (como la 1.5)
	vmixXMLMax      = 16 << 20
)

type vmix struct {
	mu     sync.Mutex
	conn   net.Conn
	s      *Sink
	stop   chan struct{}
	closed bool
	rxAt   time.Time

	// La lista de entradas: cuántas hay y el título de cada una (de XML).
	count   int
	names   map[int]string
	last    []Scene // la última lista publicada
	version string
	edition string
	device  string

	// Solo los usa la goroutine que lee.
	buf     []byte
	xmlLeft int // bytes de XML que faltan llegar
	xmlKeep bool
	xmlBuf  []byte
}

func (v *vmix) Connect(ctx context.Context, cfg Config, s *Sink) error {
	v.s = s
	v.stop = make(chan struct{})
	// Como la 1.5: dirección vacía → 127.0.0.1, puerto vacío → 8099.
	host := cfg.VmixHost
	if host == "" {
		host = "127.0.0.1"
	}
	port := int(cfg.VmixPort)
	if port == 0 {
		port = 8099
	}
	target := fmt.Sprintf("%s:%d", host, port) // el texto de la 1.5
	s.Log(fmt.Sprintf("Conectando a vMix en %s…", target), "info", "logConnecting",
		map[string]any{"name": "vMix", "target": target})
	d := net.Dialer{Timeout: vmixConnTimeout, KeepAlive: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return &obsVmixErr{"Timeout al conectar a vMix (5s)", err}
		}
		return err
	}
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		conn.Close()
		return errors.New("Conexión cerrada")
	}
	v.conn = conn
	v.rxAt = time.Now()
	v.count = vmixFirstInputs
	v.names = map[int]string{}
	v.mu.Unlock()
	s.Log("Conectado a vMix ✓", "success", "logConnected", map[string]any{"name": "vMix"})

	// Como la 1.5: una lista genérica de 8 entradas, mapeadas solas a las cámaras 1 a 8 (sin pisar lo
	// que puso el operador).
	list := v.list()
	keys := make([]string, len(list))
	for i, sc := range list {
		keys[i] = sc.Key
	}
	if n := s.Scenes(list, keys); n > 0 {
		s.Log(fmt.Sprintf("Auto-mapeados %d inputs → cámaras", n), "success", "logAutoMapped", map[string]any{"n": n})
	}
	v.mu.Lock()
	v.last = list
	v.mu.Unlock()

	go v.read(conn)
	go v.keepalive()
	v.send("SUBSCRIBE TALLY\r\n")
	// Nuevo en la 2.0: el tally actual en el acto (la suscripción avisa los cambios; la 1.5 podía
	// quedar sin tally hasta el primer corte) y los títulos de las entradas (la 1.5 mostraba
	// «Input 1», «Input 2»…).
	v.send("TALLY\r\n")
	v.send("XML\r\n")
	return nil
}

func (v *vmix) send(line string) {
	v.mu.Lock()
	conn := v.conn
	v.mu.Unlock()
	if conn == nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, _ = conn.Write([]byte(line)) // como la 1.5: un error de escritura lo maneja la lectura
}

// list: las entradas 1..count, con el título que dio vMix o «Input N».
func (v *vmix) list() []Scene {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]Scene, v.count)
	for i := range out {
		n := i + 1
		name := v.names[n]
		if name == "" {
			name = "Input " + strconv.Itoa(n)
		}
		out[i] = Scene{Key: "input_" + strconv.Itoa(n), Name: name}
	}
	return out
}

// publish manda la lista si cambió. Las entradas que aparecen después de conectar no se mapean solas
// (como la 1.5): las 8 primeras ya se mapearon al conectar y TallyComm no acepta cámaras mayores.
func (v *vmix) publish() {
	list := v.list()
	v.mu.Lock()
	same := len(list) == len(v.last)
	for i := 0; same && i < len(list); i++ {
		same = list[i] == v.last[i]
	}
	if !same {
		v.last = list
	}
	v.mu.Unlock()
	if !same {
		v.s.Scenes(list, nil)
	}
}

func (v *vmix) touch() {
	v.mu.Lock()
	v.rxAt = time.Now()
	v.mu.Unlock()
}

func (v *vmix) isClosed() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.closed
}

func (v *vmix) read(conn net.Conn) {
	defer v.s.Recover("vmix.read")
	chunk := make([]byte, 32<<10)
	for {
		n, err := conn.Read(chunk)
		if n > 0 {
			v.touch()
			v.feed(chunk[:n])
		}
		if err != nil {
			if v.isClosed() {
				return
			}
			// Como la 1.5: el error se anota y el cierre se encarga (apagar el tally y reconectar).
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				v.s.Log("vMix error: "+err.Error(), "warn", "logDeviceError", map[string]any{"name": "vMix", "error": err.Error()})
			}
			v.s.Log("vMix desconectado", "warn", "logDisconnected", map[string]any{"name": "vMix"})
			v.shutdown(false)
			v.s.Lost()
			return
		}
	}
}

// feed separa las líneas (\r\n) y, después de una línea «XML <largo>», junta ese largo en bytes.
func (v *vmix) feed(p []byte) {
	v.buf = append(v.buf, p...)
	for len(v.buf) > 0 {
		if v.xmlLeft > 0 {
			k := min(len(v.buf), v.xmlLeft)
			if v.xmlKeep {
				v.xmlBuf = append(v.xmlBuf, v.buf[:k]...)
			}
			v.buf = v.buf[k:]
			v.xmlLeft -= k
			if v.xmlLeft == 0 && v.xmlKeep {
				doc := v.xmlBuf
				v.xmlBuf = nil
				v.handleXML(doc)
			}
			continue
		}
		i := bytes.Index(v.buf, []byte("\r\n"))
		if i < 0 {
			break
		}
		line := string(v.buf[:i])
		v.buf = v.buf[i+2:]
		v.handleLine(line)
	}
	if len(v.buf) == 0 {
		v.buf = nil
	}
	// Contra datos malformados: más de 10 240 caracteres sin fin de línea → quedan los últimos 2048,
	// como en la 1.5. Nuevo en la 2.0: el límite se aplica a lo que queda sin procesar, así un bloque
	// grande con líneas completas (o el XML) no pierde nada.
	if v.xmlLeft == 0 && len(v.buf) > vmixBufMax {
		v.buf = append([]byte(nil), v.buf[len(v.buf)-vmixBufKeep:]...)
	}
}

func (v *vmix) handleLine(line string) {
	switch {
	case strings.HasPrefix(line, "TALLY OK "):
		v.handleTally(line[len("TALLY OK "):])
	case strings.HasPrefix(line, "SUBSCRIBE OK"):
		v.s.Log("vMix: suscripción a tally activa ✓", "success", "logVmixSubscribed", nil)
	case strings.HasPrefix(line, "VERSION OK "):
		// Nuevo en la 2.0: vMix dice su versión al conectar; sirve para el resultado de PROBAR (la 1.5
		// devolvía el equipo vacío).
		v.mu.Lock()
		v.version = strings.TrimSpace(line[len("VERSION OK "):])
		v.mu.Unlock()
		v.updateDevice()
	case strings.HasPrefix(line, "XML "):
		n, err := strconv.Atoi(strings.TrimSpace(line[len("XML "):]))
		if err == nil && n > 0 {
			v.xmlLeft = n
			v.xmlKeep = n <= vmixXMLMax // uno enorme se descarta sin guardarlo
			v.xmlBuf = nil
		}
	}
}

// handleTally: un carácter por entrada. Se toman TODAS las entradas en 1 (vMix marca también las que
// están en overlays de la que está al aire; antes de la 1.5 se tomaba solo la primera y los demás de
// un PiP salían sin tally) y todas las 2.
func (v *vmix) handleTally(t string) {
	pgm, pvw := []string{}, []string{}
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '1':
			pgm = append(pgm, "input_"+strconv.Itoa(i+1))
		case '2':
			pvw = append(pvw, "input_"+strconv.Itoa(i+1))
		}
	}
	// La lista sigue a la cantidad de entradas. La 1.5 solo la agrandaba; nuevo en la 2.0: también la
	// achica (con 4 entradas en vMix ya no se muestran 8) y pide los títulos de nuevo.
	v.mu.Lock()
	changed := len(t) != v.count
	if changed {
		v.count = len(t)
	}
	v.mu.Unlock()
	if changed {
		v.publish()
		v.send("XML\r\n")
	}
	v.s.TallyMulti(pgm, pvw)
}

type vmixDoc struct {
	Version string `xml:"version"`
	Edition string `xml:"edition"`
	Inputs  []struct {
		Number     string `xml:"number,attr"`
		Title      string `xml:"title,attr"`
		ShortTitle string `xml:"shortTitle,attr"`
	} `xml:"inputs>input"`
}

// handleXML: nuevo en la 2.0. Los títulos de las entradas (el nombre que tienen en vMix) y la versión.
// Las claves no cambian (input_N), así el mapeo guardado sigue valiendo. Si el XML no se entiende, la
// lista queda como estaba.
func (v *vmix) handleXML(b []byte) {
	var doc vmixDoc
	if err := xml.Unmarshal(bytes.TrimSpace(b), &doc); err != nil {
		return
	}
	names := map[int]string{}
	for _, in := range doc.Inputs {
		n, err := strconv.Atoi(strings.TrimSpace(in.Number))
		if err != nil || n < 1 {
			continue
		}
		title := strings.TrimSpace(in.Title)
		if title == "" {
			title = strings.TrimSpace(in.ShortTitle)
		}
		if title != "" {
			names[n] = title
		}
	}
	// La cantidad de entradas la sigue dando el tally (un carácter por entrada): si la dieran los dos,
	// una diferencia entre ellos pediría el XML una y otra vez.
	v.mu.Lock()
	v.names = names
	if s := strings.TrimSpace(doc.Version); s != "" {
		v.version = s
	}
	v.edition = strings.TrimSpace(doc.Edition)
	v.mu.Unlock()
	v.publish()
	v.updateDevice()
}

// updateDevice: «vMix 4K 27.0.0.49» para el resultado de PROBAR.
func (v *vmix) updateDevice() {
	v.mu.Lock()
	label := "vMix"
	if v.edition != "" {
		label += " " + v.edition
	}
	if v.version != "" {
		label += " " + v.version
	}
	changed := label != "vMix" && label != v.device
	if changed {
		v.device = label
	}
	v.mu.Unlock()
	if changed {
		v.s.Device(label)
	}
}

func (v *vmix) keepalive() {
	defer v.s.Recover("vmix.keepalive")
	t := time.NewTicker(vmixKeepalive.get())
	defer t.Stop()
	for {
		select {
		case <-v.stop:
			return
		case <-t.C:
		}
		v.mu.Lock()
		silent := time.Since(v.rxAt)
		v.mu.Unlock()
		if silent > vmixRxTimeout.get() {
			v.s.Log("vMix: sin respuesta por 15s — reconectando", "warn", "logNoAnswer",
				map[string]any{"name": "vMix", "secs": 15})
			v.shutdown(false)
			v.s.Lost()
			return
		}
		v.send("TALLY\r\n")
	}
}

// Close: como vmixDisconnect de la 1.5, primero UNSUBSCRIBE TALLY y después cortar.
func (v *vmix) Close() { v.shutdown(true) }

// shutdown corta la conexión. unsubscribe: avisar a vMix antes (no cuando la conexión ya se perdió).
func (v *vmix) shutdown(unsubscribe bool) {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return
	}
	v.closed = true
	if v.stop != nil {
		close(v.stop)
	}
	conn := v.conn
	v.conn = nil
	v.mu.Unlock()
	if conn == nil {
		return
	}
	if unsubscribe {
		_ = conn.SetWriteDeadline(time.Now().Add(300 * time.Millisecond))
		_, _ = conn.Write([]byte("UNSUBSCRIBE TALLY\r\n"))
	}
	conn.Close()
}
