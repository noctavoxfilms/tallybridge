package core

// Roland Smart Tally (V-60HD, V-1HD, V-1SDI, V-160HD, VR-1HD, VR-3EX, VR-4HD, VR-50HD MKII, VR-120HD,
// P-20HD, serie XS y otros): HTTP sin clave, puerto 80 por defecto.
//
//	GET /tally/<entrada>/status  →  "onair" | "selected" | "unselected"
//
// Referencias de la 1.5: el PDF de Smart Tally del V-60HD y RolandV60HDConnector de wifi-tally. El
// equipo no avisa los cambios: se pregunta por cada entrada cada 250 ms. Cada entrada contesta por sí
// misma, así que varias pueden estar al aire a la vez (PinP, split): por eso va por la ruta de varias
// claves (TallyMulti), como en la 1.5. Sin probar con un equipo real.
//
// Nuevo en la 2.0:
//   - Un ciclo a la vez: el siguiente empieza 250 ms después de que empezó el anterior o, si el
//     anterior tardó más, apenas termina. En la 1.5 se superponían (cada 250 ms, con pedidos de hasta
//     1,5 s: con 20 entradas, hasta 80 pedidos por segundo).
//   - Una entrada que no contesta conserva su último estado mientras las demás contestan (hasta 5
//     ciclos seguidos; después se toma como apagada). En la 1.5 perdía el rojo ese ciclo: parpadeo.
//   - DESCONECTAR corta el sondeo y los pedidos en vuelo. En la 1.5 los pedidos en vuelo terminaban
//     después y volvían a encender cámaras (el Sink de una conexión vieja ya no tiene efecto).
//   - PROBAR dice «Roland Smart Tally» como equipo (el mismo nombre que muestra BUSCAR). En la 1.5
//     no decía nada.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

func init() { registerDriver("roland", func() Driver { return &roland{} }) }

// Variables y no constantes: las pruebas las cambian.
var (
	rolandPoll    = newDur(250 * time.Millisecond)  // cada cuánto empieza un ciclo (ROLAND_POLL_MS)
	rolandReqWait = newDur(1500 * time.Millisecond) // límite de cada pedido del sondeo
	rolandHello   = newDur(4 * time.Second)         // límite del saludo
)

const (
	rolandFailThreshold = 5  // ciclos seguidos sin ninguna respuesta: la switcher se dio por perdida
	rolandMaxInputs     = 20 // entradas que se pueden configurar (1 a 20)
)

type roland struct {
	mu     sync.Mutex
	s      *Sink
	base   string // http://host:puerto
	n      int    // entradas
	hc     *http.Client
	ctx    context.Context
	cancel context.CancelFunc
	stop   chan struct{}
	closed bool

	// Solo los toca el ciclo del sondeo (una goroutine).
	fails  int      // ciclos seguidos sin ninguna respuesta
	last   []string // último estado que contestó cada entrada ("" = ninguno)
	missed []int    // ciclos seguidos en que esa entrada no contestó
}

func (r *roland) Connect(ctx context.Context, cfg Config, s *Sink) error {
	// Los mismos valores por defecto que rolandConnect de la 1.5.
	host := cfg.RolandHost
	if host == "" {
		host = "192.168.0.1"
	}
	port := int(cfg.RolandPort)
	if port == 0 {
		port = 80
	}
	n := int(cfg.RolandInputs)
	if n == 0 {
		n = 8
	}
	n = max(1, min(n, rolandMaxInputs))

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return errors.New("Conexión cerrada")
	}
	r.s = s
	r.ctx, r.cancel = context.WithCancel(ctx)
	r.hc = newSwitcherHTTP(rolandMaxInputs)
	r.base = "http://" + net.JoinHostPort(host, strconv.Itoa(port))
	r.n = n
	r.last = make([]string, n+1)
	r.missed = make([]int, n+1)
	r.stop = make(chan struct{})
	r.mu.Unlock()

	target := host + ":" + strconv.Itoa(port)
	s.Log(fmt.Sprintf("Conectando a Roland Smart Tally en %s (%d entradas)…", target, n), "info", "logConnecting",
		map[string]any{"name": "Roland Smart Tally", "target": target})

	// El saludo: un pedido a la entrada 1 confirma que el servidor HTTP del equipo contesta y que
	// Smart Tally está habilitado.
	status, err := r.fetch(1, rolandHello.get())
	if err != nil {
		return httpSwitcherConnectErr(s, "Roland", err)
	}
	s.Log(fmt.Sprintf("Roland respondió input 1 → %s ✓", status), "success", "logRolandAnswered", map[string]any{"state": status})
	s.Device("Roland Smart Tally") // Nuevo en la 2.0: PROBAR dice qué es (el nombre que usa BUSCAR)

	scenes := make([]Scene, n)
	keys := make([]string, n)
	for i := range n {
		k := "input_" + strconv.Itoa(i+1)
		scenes[i] = Scene{Key: k, Name: "Input " + strconv.Itoa(i+1)}
		keys[i] = k
	}
	if m := s.Scenes(scenes, keys); m > 0 {
		s.Log(fmt.Sprintf("Auto-mapeados %d inputs → cámaras", m), "success", "logAutoMapped", map[string]any{"n": m})
	}

	go r.loop() // el primer ciclo sale en el acto, sin esperar el intervalo
	return nil
}

// fetch pide el estado de una entrada: el texto recortado y en minúsculas.
func (r *roland) fetch(input int, wait time.Duration) (string, error) {
	code, body, err := switcherGet(r.ctx, r.hc, r.base+"/tally/"+strconv.Itoa(input)+"/status", wait, 64<<10)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", code)
	}
	return strings.ToLower(strings.TrimSpace(body)), nil
}

func (r *roland) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// loop: el sondeo. Nuevo en la 2.0: un ciclo a la vez; el próximo empieza 250 ms después de que
// empezó el anterior, o apenas termina si tardó más (en la 1.5, setInterval los superponía).
func (r *roland) loop() {
	defer r.s.Recover("roland.loop")
	defer r.hc.CloseIdleConnections()
	for {
		start := time.Now()
		if !r.cycle() {
			return
		}
		wait := max(rolandPoll.get()-time.Since(start), 0)
		select {
		case <-r.stop:
			return
		case <-time.After(wait):
		}
	}
}

// cycle pide todas las entradas a la vez y, cuando contestaron todas, calcula los dos buses de una
// sola vez (si cada respuesta actualizara por su cuenta, la deduplicación del motor se desarmaba).
// Devuelve false si la conexión terminó.
func (r *roland) cycle() bool {
	type answer struct {
		status string
		ok     bool
	}
	out := make([]answer, r.n+1)
	wait := rolandReqWait.get()
	var wg sync.WaitGroup
	for i := 1; i <= r.n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer r.s.Recover("roland.fetch")
			if st, err := r.fetch(i, wait); err == nil {
				out[i] = answer{st, true}
			}
		}(i)
	}
	wg.Wait()
	if r.isClosed() {
		return false
	}

	okCount := 0
	for i := 1; i <= r.n; i++ {
		if out[i].ok {
			okCount++
		}
	}
	if okCount == 0 {
		r.fails++
		if r.fails == rolandFailThreshold {
			r.s.Log(fmt.Sprintf("Roland: %d ciclos sin respuesta — desconectado", rolandFailThreshold), "warn", "logRolandNoAnswer",
				map[string]any{"n": rolandFailThreshold})
			r.Close()
			r.s.Lost()
			return false
		}
		return true
	}
	r.fails = 0

	pgm, pvw := []string{}, []string{}
	for i := 1; i <= r.n; i++ {
		st := out[i].status
		if out[i].ok {
			r.last[i], r.missed[i] = st, 0
		} else {
			// Nuevo en la 2.0: un pedido que falló no apaga la entrada; conserva lo último que dijo.
			// Si sigue sin contestar 5 ciclos seguidos, se toma como apagada (falla a oscuras).
			r.missed[i]++
			if r.missed[i] < rolandFailThreshold {
				st = r.last[i]
			} else {
				st, r.last[i] = "", ""
			}
		}
		key := "input_" + strconv.Itoa(i)
		switch st {
		case "onair":
			pgm = append(pgm, key)
		case "selected":
			pvw = append(pvw, key)
		}
	}
	r.s.TallyMulti(pgm, pvw)
	return true
}

func (r *roland) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.stop != nil {
		close(r.stop)
	}
	if r.cancel != nil {
		r.cancel() // Nuevo en la 2.0: corta los pedidos en vuelo
	}
	if r.hc != nil {
		r.hc.CloseIdleConnections()
	}
}

// ── HTTP de las switchers (Roland y TriCaster) ──────────────────

// errSwitcherTimeout: el texto que mostraba la 1.5 cuando un pedido se pasaba del tiempo.
var errSwitcherTimeout = errors.New("timeout")

// newSwitcherHTTP: un cliente para hablar con una switcher de la red local. Como http.request de
// Node en la 1.5: sin proxy, sin seguir redirecciones (un 302 es «HTTP 302») y sin pedir gzip.
func newSwitcherHTTP(conns int) *http.Client {
	tr := &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		MaxIdleConns:        conns,
		MaxIdleConnsPerHost: conns,
		IdleConnTimeout:     30 * time.Second,
		DisableCompression:  true,
	}
	return &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// switcherGet hace un GET con un límite de tiempo y devuelve el código y el cuerpo. Si se pasa del
// tiempo, el error es «timeout»; si falla la conexión, el error de la red sin la URL delante (lo más
// parecido al err.message de Node).
func switcherGet(ctx context.Context, hc *http.Client, rawURL string, wait time.Duration, limit int64) (int, string, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "") // Node no manda User-Agent
	res, err := hc.Do(req)
	if err != nil {
		return 0, "", switcherHTTPErr(ctx, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return 0, "", switcherHTTPErr(ctx, err)
	}
	return res.StatusCode, string(b), nil
}

func switcherHTTPErr(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errSwitcherTimeout
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// httpSwitcherErr: el error de conectar, con el texto elegido y el error original adentro (así
// PROBAR sigue reconociendo EHOSTUNREACH, el permiso de Red local de macOS).
type httpSwitcherErr struct {
	msg string
	err error
}

func (e *httpSwitcherErr) Error() string { return e.msg }
func (e *httpSwitcherErr) Unwrap() error { return e.err }

// httpSwitcherConnectErr: la 1.5 guardaba «Roland: <error>» (o «TriCaster: <error>») en el estado
// que ve el operador, pero PROBAR mostraba el error solo. El motor usa un único texto para los dos
// casos, así que se elige según quién conecta.
func httpSwitcherConnectErr(s *Sink, brand string, err error) error {
	if s.Probing() {
		return err
	}
	return &httpSwitcherErr{msg: brand + ": " + err.Error(), err: err}
}
