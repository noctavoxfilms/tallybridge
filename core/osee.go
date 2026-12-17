package core

// Osee GoStream (Duet, Duet 8 ISO y demás): protocolo GSP por TCP 19010, solo lectura.
//
//	trama = EB A6 00 <largo:uint16 LE> <JSON utf-8> <crc16/modbus:uint16 LE>, largo = total - 5
//	JSON  = {"id":"<actionId>","type":"get"|"set"|"pus"|"res","value":[...]}
//
// El armado de tramas viene del Switcher Bridge (noctavox-bridge/gsp.go, verificado byte a byte contra
// el módulo MIT de Companion y contra la Duet 8 real); la lógica del tally es la de la 1.5.15.
//
// Los sourceID no son 1..N seguidos y cambian según el modelo: la Duet 8 ISO informa 1,2,3,4 y
// 4001..4004. Por eso se le pide la lista (inputList) en vez de suponerla.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

func init() { registerDriver("osee", func() Driver { return &osee{} }) }

// Variables y no constantes: las pruebas las cambian.
var (
	oseePort      = newInt(19010)
	oseeKeepalive = newDur(5 * time.Second)
	oseeRxTimeout = newDur(15 * time.Second)
)

const (
	oseeConnTimeout = 5 * time.Second
	// La switcher solo empuja cuando algo cambia: el silencio es normal y no prueba que la conexión
	// murió. Cambiar IO Settings > Input Connection Assignment reinicia sus entradas y no siempre cierra
	// el TCP: sin este sondeo el socket quedaba medio abierto y el puente decía «conectado» para
	// siempre. Se pregunta algo barato cada 5 s y se da por perdida a los 15 s sin respuesta
	// (oseeKeepalive y oseeRxTimeout, arriba).
	oseeMultiSource = 5001
	gspMaxFrame     = 48 << 10
)

// Nombres conocidos de los sourceID (especificación de Osee + módulo de Companion). Los que no están
// funcionan igual: se muestran como su número. Si la switcher contesta shortName, manda lo suyo.
var oseeSrcNames = map[int]string{
	0: "Black", 1: "IN1", 2: "IN2", 3: "IN3", 4: "IN4",
	1000: "ColorBar", 1301: "MIC1", 1302: "MIC2",
	2001: "Color", 2002: "Color2", 2301: "Headphone",
	3010: "MP", 3011: "MPK", 3020: "MP2", 3021: "MP2K",
	4001: "AUX1", 4002: "AUX2", 4003: "AUX3", 4004: "AUX4",
	5001: "MultiSource", 9001: "Multiview", 10010: "PGM", 10011: "PVW",
	20001: "SDIOutput", 21001: "HDMIOutput", 21002: "HDMIOutput2",
	22001: "USBOutput", 25001: "StreamingOutput",
}

// Asignación de entradas de los modelos de 8 (IO Settings > Input Connection Assignment). Los sourceID
// no cambian en ningún modo (verificado en el equipo), pero sí qué cámara física hay detrás de cada
// uno: se anota en el registro para poder explicar «por qué la cámara 3 aparece como la 5».
var oseeInputModes = map[int]string{
	0: "4 puertos físicos", 1: "8 puertos físicos (1)", 2: "8 puertos físicos (2)", 3: "8 puertos físicos (3)",
}

type osee struct {
	mu      sync.Mutex
	conn    net.Conn
	s       *Sink
	rxAt    time.Time
	sources []int
	names   map[int]string
	// Ventanas del MultiSource: índice → fuente y si está encendida, para traducir el compuesto a las
	// cámaras que muestra.
	msWin map[int]*oseeWindow
	// pgmTally/pvwTally: todo lo que está al aire (en una transición, los dos lados; con el compuesto
	// al aire, ya expandido). pgmIndex/pvwIndex: una sola fuente, para firmwares que no contestan
	// pgmTally. nil = sin dato.
	pgmTally, pvwTally   []int
	pgmSource, pvwSource *int
	stop                 chan struct{}
	closed               bool
}

type oseeWindow struct {
	source  int
	enabled bool
}

type gspCmd struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Value any    `json:"value,omitempty"`
}

type gspMsg struct {
	ID    string          `json:"id"`
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

func crc16Modbus(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, c := range b {
		crc ^= uint16(c)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// gspPack arma una trama. El JSON va sin escapar HTML (como JSON.stringify).
func gspPack(c gspCmd) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(c)
	payload := bytes.TrimRight(buf.Bytes(), "\n")
	total := len(payload) + 7
	f := make([]byte, 0, total)
	f = append(f, 0xEB, 0xA6, 0x00)
	f = binary.LittleEndian.AppendUint16(f, uint16(total-5))
	f = append(f, payload...)
	return binary.LittleEndian.AppendUint16(f, crc16Modbus(f))
}

// gspUnpack saca las tramas completas y devuelve el resto. Varias tramas pueden llegar juntas y una
// puede llegar partida. Una cabecera dañada no traba el lector: se resincroniza dos bytes más adelante.
func gspUnpack(buf []byte) ([]gspMsg, []byte) {
	var out []gspMsg
	for {
		i := bytes.Index(buf, []byte{0xEB, 0xA6})
		if i < 0 {
			if len(buf) > 1 { // conservar el último byte por si es un EB suelto
				buf = buf[len(buf)-1:]
			}
			return out, buf
		}
		if len(buf)-i < 7 {
			return out, buf[i:]
		}
		total := int(binary.LittleEndian.Uint16(buf[i+3:i+5])) + 5
		if total < 7 || total > gspMaxFrame {
			buf = buf[i+2:]
			continue
		}
		if len(buf)-i < total {
			return out, buf[i:]
		}
		var m gspMsg
		if err := json.Unmarshal(buf[i+5:i+total-2], &m); err != nil {
			buf = buf[i+2:]
			continue
		}
		// El CRC no se exige (la 1.5 tampoco): el enlace es TCP.
		out = append(out, m)
		buf = buf[i+total:]
	}
}

func (o *osee) send(c gspCmd) {
	o.mu.Lock()
	conn := o.conn
	o.mu.Unlock()
	if conn == nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(gspPack(c)); err != nil {
		o.s.Log("Osee send error: "+err.Error(), "warn", "logSendError", map[string]any{"name": "Osee", "error": err.Error()})
	}
}

func (o *osee) Connect(ctx context.Context, cfg Config, s *Sink) error {
	o.s = s
	o.stop = make(chan struct{})
	host := cfg.OseeHost
	if host == "" {
		host = "192.168.1.100"
	}
	target := net.JoinHostPort(host, strconv.Itoa(oseePort.get()))
	s.Log(fmt.Sprintf("Conectando a Osee GoStream en %s…", target), "info", "logConnecting",
		map[string]any{"name": "Osee GoStream", "target": target})
	d := net.Dialer{Timeout: oseeConnTimeout, KeepAlive: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return fmt.Errorf("Timeout al conectar a Osee GoStream (5s): %w", err)
		}
		return err
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		conn.Close()
		return errors.New("Conexión cerrada")
	}
	o.conn = conn
	o.rxAt = time.Now()
	o.sources = nil
	o.names = map[int]string{}
	o.msWin = map[int]*oseeWindow{}
	o.mu.Unlock()
	s.Log("Conectado a Osee GoStream ✓", "success", "logConnected", map[string]any{"name": "Osee GoStream"})

	go o.read(conn)
	go o.keepalive()

	// Qué es y qué fuentes tiene; después el estado de los buses. Contesta cada una con 'res' y empuja
	// 'pus' en cada cambio posterior. pgmTally/pvwTally son la API de tally documentada y traen todo lo
	// que está al aire; pgmIndex/pvwIndex, de respaldo para firmwares viejos.
	for _, id := range []string{"deviceName", "inputMode", "inputList", "multiSourceWindowCount",
		"pgmTally", "pvwTally", "pgmIndex", "pvwIndex"} {
		o.send(gspCmd{ID: id, Type: "get"})
	}
	return nil
}

func (o *osee) keepalive() {
	defer o.s.Recover("osee.keepalive")
	t := time.NewTicker(oseeKeepalive.get())
	defer t.Stop()
	for {
		select {
		case <-o.stop:
			return
		case <-t.C:
		}
		o.mu.Lock()
		silent := time.Since(o.rxAt)
		o.mu.Unlock()
		if silent > oseeRxTimeout.get() {
			o.s.Log("Osee: sin respuesta por 15s — reconectando", "warn", "logNoAnswer",
				map[string]any{"name": "Osee", "secs": 15})
			o.Close()
			o.s.Lost()
			return
		}
		o.send(gspCmd{ID: "pgmTally", Type: "get"}) // barato, y vuelve a sincronizar el bus PGM entero
		// Nuevo en la 2.0: también el PVW (la 1.5 solo volvía a pedir el PGM).
		o.send(gspCmd{ID: "pvwTally", Type: "get"})
	}
}

func (o *osee) read(conn net.Conn) {
	defer o.s.Recover("osee.read")
	r := bufio.NewReaderSize(conn, 16<<10)
	chunk := make([]byte, 16<<10)
	var buf []byte
	for {
		n, err := r.Read(chunk)
		if n > 0 {
			o.mu.Lock()
			o.rxAt = time.Now() // prueba de vida para el sondeo
			o.mu.Unlock()
			buf = append(buf, chunk[:n]...)
			if len(buf) > 64<<10 { // búfer desbocado: quedarse con lo último
				buf = append([]byte(nil), buf[len(buf)-8<<10:]...)
			}
			var msgs []gspMsg
			msgs, buf = gspUnpack(buf)
			for _, m := range msgs {
				o.handle(m)
			}
		}
		if err != nil {
			o.mu.Lock()
			closed := o.closed
			o.mu.Unlock()
			if closed {
				return
			}
			if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
				o.s.Log("Osee error: "+err.Error(), "warn", "logDeviceError", map[string]any{"name": "Osee", "error": err.Error()})
			}
			o.s.Log("Osee GoStream desconectado", "warn", "logDisconnected", map[string]any{"name": "Osee GoStream"})
			o.Close()
			o.s.Lost()
			return
		}
	}
}

// ── Valores al estilo de JavaScript ─────────────────────────────
// La 1.5 leía los valores con Number() y String(); se replica para no cambiar el comportamiento con
// los firmwares que ya funcionan.

func jsValue(raw json.RawMessage) any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e == nil {
				parts[i] = ""
			} else {
				parts[i] = jsString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(v)
}

// jsNumber: Number(v). NaN si no es un número.
func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return 0
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	case []any:
		if len(x) == 0 {
			return 0
		}
		if len(x) == 1 {
			return jsNumber(x[0])
		}
	}
	return math.NaN()
}

func isInt(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) && f == math.Trunc(f) }

// first: value[0] si es una lista, o el valor.
func first(v any) any {
	if a, ok := v.([]any); ok {
		if len(a) == 0 {
			return nil
		}
		return a[0]
	}
	return v
}

func (o *osee) handle(m gspMsg) {
	if m.Type != "res" && m.Type != "pus" && m.Type != "get" {
		return
	}
	v := jsValue(m.Value)
	switch m.ID {
	case "deviceName":
		label := jsString(first(v))
		o.s.Device(label)
		o.s.Log("Osee: "+label, "info", "logOseeDevice", map[string]any{"device": label})

	case "inputMode":
		mode := jsNumber(first(v))
		name, ok := oseeInputModes[int(mode)]
		if !ok || !isInt(mode) {
			name = "modo " + jsString(first(v))
		}
		o.s.Log("Osee: asignación de entradas = "+name, "info", "logInputMode", map[string]any{"n": mode})

	case "inputList":
		var srcs []int
		for _, p := range strings.Split(jsString(v), ",") {
			if f := jsNumber(p); isInt(f) {
				srcs = append(srcs, int(f))
			}
		}
		o.mu.Lock()
		o.sources = srcs
		o.mu.Unlock()
		scenes, keys := o.scenes()
		n := o.s.Scenes(scenes, keys)
		names := make([]string, len(srcs))
		for i, id := range srcs {
			names[i] = o.defaultName(id)
		}
		list := strings.Join(names, ", ")
		o.s.Log(fmt.Sprintf("Osee expone %d fuentes: %s", len(srcs), list), "success", "logSources",
			map[string]any{"n": len(srcs), "list": list})
		if n > 0 {
			o.s.Log(fmt.Sprintf("Auto-mapeadas %d fuentes → cámaras", n), "success", "logAutoMapped", map[string]any{"n": n})
		}
		// Nuevo en la 2.0: el nombre que tiene cada fuente en la switcher (shortName, verificado en la
		// Duet 8). Solo lectura.
		for _, id := range srcs {
			o.send(gspCmd{ID: "shortName", Type: "get", Value: []int{id}})
		}
		// Nuevo en la 2.0: si el estado de los buses llegó antes que la lista, se recalcula (la 1.5 lo
		// dejaba vacío hasta el próximo cambio). Si todavía no llegó, no se manda nada: un «program []»
		// al conectar apagaría la sala sin motivo.
		o.mu.Lock()
		known := o.pgmTally != nil || o.pgmSource != nil || o.pvwTally != nil || o.pvwSource != nil
		o.mu.Unlock()
		if known {
			o.refresh()
		}

	case "shortName":
		a, ok := v.([]any)
		if !ok || len(a) < 2 {
			return
		}
		id := jsNumber(a[0])
		name := strings.TrimSpace(jsString(a[1]))
		if !isInt(id) || name == "" {
			return
		}
		o.mu.Lock()
		known := false
		for _, s := range o.sources {
			if s == int(id) {
				known = true
			}
		}
		if known {
			o.names[int(id)] = name
		}
		o.mu.Unlock()
		if known {
			scenes, _ := o.scenes()
			o.s.Scenes(scenes, nil)
		}

	case "multiSourceWindowCount":
		f := jsNumber(first(v))
		count := 0
		if isInt(f) {
			count = int(f)
		}
		for i := 0; i < count && i < 64; i++ {
			o.send(gspCmd{ID: "multiSourceWindowEnable", Type: "get", Value: []int{i}})
			o.send(gspCmd{ID: "multiSourceWindowSource", Type: "get", Value: []int{i}})
		}

	case "multiSourceWindowEnable", "multiSourceWindowSource":
		// Llegan como [ventana, valor] y se empujan en cada cambio: el compuesto se mantiene al día
		// mientras el director lo rearma en vivo.
		a, ok := v.([]any)
		if !ok || len(a) < 1 {
			return
		}
		idx := jsNumber(a[0])
		if !isInt(idx) {
			return
		}
		var val float64 = math.NaN()
		if len(a) > 1 {
			val = jsNumber(a[1])
		}
		o.mu.Lock()
		w := o.msWin[int(idx)]
		if w == nil {
			w = &oseeWindow{}
			o.msWin[int(idx)] = w
		}
		if m.ID == "multiSourceWindowEnable" {
			w.enabled = val != 0 && !math.IsNaN(val)
		} else if isInt(val) {
			w.source = int(val)
		} else {
			w.source = -1
		}
		o.mu.Unlock()
		o.refresh()

	case "pgmTally", "pvwTally":
		var ids []int
		if a, ok := v.([]any); ok {
			for _, x := range a {
				f := jsNumber(x)
				if isInt(f) {
					ids = append(ids, int(f))
				} else {
					ids = append(ids, -1)
				}
			}
		} else {
			f := jsNumber(v)
			if isInt(f) {
				ids = []int{int(f)}
			} else {
				ids = []int{-1}
			}
		}
		if ids == nil {
			ids = []int{}
		}
		o.mu.Lock()
		if m.ID == "pgmTally" {
			o.pgmTally = ids
		} else {
			o.pvwTally = ids
		}
		o.mu.Unlock()
		o.refresh()

	case "pgmIndex", "pvwIndex":
		f := jsNumber(first(v))
		id := -1
		if isInt(f) {
			id = int(f)
		}
		o.mu.Lock()
		if m.ID == "pgmIndex" {
			o.pgmSource = &id
		} else {
			o.pvwSource = &id
		}
		o.mu.Unlock()
		o.refresh()
	}
}

func (o *osee) defaultName(id int) string {
	if n, ok := oseeSrcNames[id]; ok {
		return n
	}
	return "ID " + strconv.Itoa(id)
}

// scenes: la lista para la ventana y las claves a mapear solas (las 8 primeras).
func (o *osee) scenes() ([]Scene, []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]Scene, len(o.sources))
	var keys []string
	for i, id := range o.sources {
		name := o.names[id]
		if name == "" {
			name = o.defaultName(id)
		}
		key := "src_" + strconv.Itoa(id)
		out[i] = Scene{Key: key, Name: name}
		// Nuevo en la 2.0: solo se mapean solas las entradas de video (1..999 y las de red o AUX,
		// 4001..4999). En la Duet 8 ISO da lo mismo que la 1.5 (IN1..IN4 y 4001..4004); en un modelo
		// con menos entradas, la 1.5 podía darle una cámara a un media player o al compuesto.
		if (id >= 1 && id <= 999) || (id >= 4001 && id <= 4999) {
			keys = append(keys, key)
		}
	}
	return out, keys
}

// expand: una fuente a sus escenas. El MultiSource se traduce a las ventanas encendidas.
func (o *osee) expandLocked(id int) []string {
	has := func(x int) bool {
		for _, s := range o.sources {
			if s == x {
				return true
			}
		}
		return false
	}
	if id != oseeMultiSource {
		if has(id) {
			return []string{"src_" + strconv.Itoa(id)}
		}
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for i := 0; i < 64; i++ {
		w := o.msWin[i]
		if w == nil || !w.enabled || !has(w.source) {
			continue
		}
		k := "src_" + strconv.Itoa(w.source)
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// busKeys: prefiere la lista de tally (todo lo que está al aire) y, si el firmware no la contesta, la
// fuente única. Cada entrada se expande, así un compuesto se resuelve a sus ventanas lo haya expandido
// ya la switcher o no; también quita los repetidos que pgmTally puede traer.
func (o *osee) busKeysLocked(tally []int, single *int) []string {
	ids := tally
	if ids == nil {
		if single == nil {
			ids = []int{-1}
		} else {
			ids = []int{*single}
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		for _, k := range o.expandLocked(id) {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

func (o *osee) refresh() {
	o.mu.Lock()
	pgm := o.busKeysLocked(o.pgmTally, o.pgmSource)
	pvw := o.busKeysLocked(o.pvwTally, o.pvwSource)
	o.mu.Unlock()
	o.s.TallyMulti(pgm, pvw)
}

func (o *osee) Close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return
	}
	o.closed = true
	if o.stop != nil {
		close(o.stop)
	}
	if o.conn != nil {
		o.conn.Close()
		o.conn = nil
	}
}
