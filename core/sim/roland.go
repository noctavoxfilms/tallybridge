package sim

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Roland: un equipo con Smart Tally (como el V-60HD). Contesta GET /tally/<n>/status con «onair»,
// «selected» o «unselected» en texto plano; una entrada que no existe da 404. Deja cambiar el estado
// de cada entrada y simular fallas: que no conteste nada, que tarde, o que una entrada dé error.
type Roland struct {
	Addr string // host:puerto donde escucha
	Port int

	srv  *http.Server
	ln   net.Listener
	quit chan struct{}
	once sync.Once

	mu          sync.Mutex
	inputs      int
	state       map[int]string
	delay       time.Duration
	silent      bool
	broken      map[int]int // entrada → pedidos que contestan 500 (-1 = todos)
	requests    int
	perInput    map[int]int
	inFlight    int
	maxInFlight int
}

// NewRoland arranca un equipo con esta cantidad de entradas, todas en «unselected».
func NewRoland(inputs int) (*Roland, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(nextPort()))
	if err != nil {
		return nil, err
	}
	r := &Roland{quit: make(chan struct{}), inputs: inputs, state: map[int]string{},
		broken: map[int]int{}, perInput: map[int]int{}}
	r.ln = ln
	r.Addr = ln.Addr().String()
	_, p, _ := net.SplitHostPort(r.Addr)
	r.Port, _ = strconv.Atoi(p)
	r.srv = &http.Server{Handler: http.HandlerFunc(r.serve), ErrorLog: log.New(io.Discard, "", 0)}
	go r.srv.Serve(ln)
	return r, nil
}

// Close apaga el equipo: lo que llegue después da «conexión rechazada».
func (r *Roland) Close() {
	r.once.Do(func() { close(r.quit) })
	r.ln.Close() // srv.Close no lo cierra si Serve todavía no arrancó
	r.srv.Close()
}

func (r *Roland) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	r.requests++
	r.inFlight++
	r.maxInFlight = max(r.maxInFlight, r.inFlight)
	silent, delay := r.silent, r.delay
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.inFlight--
		r.mu.Unlock()
	}()
	if silent { // no contesta: el pedido queda colgado hasta que el cliente se canse
		select {
		case <-req.Context().Done():
		case <-r.quit:
		}
		return
	}
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-req.Context().Done():
			return
		case <-r.quit:
			return
		}
	}
	var n int
	if _, err := fmt.Sscanf(req.URL.Path, "/tally/%d/status", &n); err != nil || req.URL.Path != fmt.Sprintf("/tally/%d/status", n) ||
		req.Method != http.MethodGet {
		http.NotFound(w, req)
		return
	}
	r.mu.Lock()
	r.perInput[n]++
	if n < 1 || n > r.inputs {
		r.mu.Unlock()
		http.NotFound(w, req)
		return
	}
	if b := r.broken[n]; b != 0 {
		if b > 0 {
			r.broken[n] = b - 1
		}
		r.mu.Unlock()
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	st := r.state[n]
	r.mu.Unlock()
	if st == "" {
		st = "unselected"
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = io.WriteString(w, st+"\r\n") // con fin de línea: el puente lo recorta
}

// Set cambia el estado de una entrada: "onair", "selected" o "unselected".
func (r *Roland) Set(input int, status string) {
	r.mu.Lock()
	r.state[input] = status
	r.mu.Unlock()
}

// SetSilent: el equipo deja de contestar (los pedidos quedan colgados).
func (r *Roland) SetSilent(v bool) {
	r.mu.Lock()
	r.silent = v
	r.mu.Unlock()
}

// SetDelay: cada respuesta tarda esto.
func (r *Roland) SetDelay(d time.Duration) {
	r.mu.Lock()
	r.delay = d
	r.mu.Unlock()
}

// Break: los próximos n pedidos de esa entrada contestan 500 (-1 = todos; 0 = arreglada).
func (r *Roland) Break(input, n int) {
	r.mu.Lock()
	r.broken[input] = n
	r.mu.Unlock()
}

// Requests: cuántos pedidos llegaron en total.
func (r *Roland) Requests() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.requests
}

// InputRequests: cuántos pedidos llegaron para esa entrada.
func (r *Roland) InputRequests(input int) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.perInput[input]
}

// InFlight: pedidos que todavía no se contestaron.
func (r *Roland) InFlight() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inFlight
}

// MaxInFlight: el máximo de pedidos sin contestar al mismo tiempo.
func (r *Roland) MaxInFlight() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maxInFlight
}
