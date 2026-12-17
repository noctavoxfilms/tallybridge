package core

// Envío del tally a TallyComm (POST /api/tally), igual que la 1.5:
//   - de a un pedido, en el orden en que los generó la switcher (antes salían en paralelo y en un corte
//     el preview podía llegar antes que el program y perderse);
//   - cada pedido con 4 s de límite, así una red caída demora la cola pero no la traba;
//   - la sala, el servidor y la clave se toman al generar el pedido, no al enviarlo: un clear encolado
//     antes de cambiar de evento va al evento cuyas cámaras encendió;
//   - mientras PROBAR tiene una conexión de prueba no sale nada.
//
// Nuevo en la 2.0 (pendiente «reintento ante 429 o red caída» de la revisión del 4 dic): si un pedido
// no llega (sin red, tiempo agotado, 429 o 5xx), el motor vuelve a mandar el estado completo de lo
// que está al aire, con esperas crecientes, hasta que TallyComm lo acepte. No reenvía pedidos viejos
// uno por uno (eso podría volver a encender una cámara que ya salió): manda lo que hay ahora.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const tallyTimeout = 4 * time.Second

type dest struct{ room, url, key string }

type tallyReq struct {
	cams   []int // cámaras del pedido
	single bool  // {camera, bus} en vez de {cameras, bus}
	bus    string
	label  string
	dest   dest
	retry  bool // es parte de un reenvío
	done   chan struct{}
}

type tallyQueue struct {
	mu    sync.Mutex
	items []*tallyReq
	wake  chan struct{}
}

func newTallyQueue() *tallyQueue { return &tallyQueue{wake: make(chan struct{}, 1)} }

func (q *tallyQueue) push(r *tallyReq) {
	q.mu.Lock()
	q.items = append(q.items, r)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *tallyQueue) pop(ctx context.Context) *tallyReq {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			r := q.items[0]
			q.items = q.items[1:]
			q.mu.Unlock()
			return r
		}
		q.mu.Unlock()
		select {
		case <-q.wake:
		case <-ctx.Done():
			return nil
		}
	}
}

func (q *tallyQueue) empty() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items) == 0
}

// runTally: el único que envía. Corre mientras viva el motor.
func (e *Engine) runTally(ctx context.Context) {
	for {
		r := e.tq.pop(ctx)
		if r == nil {
			return
		}
		e.postSafe(r)
		close(r.done)
	}
}

// postSafe: un panic al enviar no frena la cola (C1-15): se anota, se apaga el tally y la conexión
// queda desconectada con el error (recover.go). Los pedidos que siguen se envían igual.
func (e *Engine) postSafe(r *tallyReq) {
	defer e.guard("tally")
	e.postNow(r)
}

// resyncSafe: resync desde su temporizador, con la misma protección.
func (e *Engine) resyncSafe() {
	defer e.guard("tally.resync")
	e.resync()
}

// enqueue arma el pedido con el destino de ahora. Con el lock del motor tomado.
func (e *Engine) enqueueLocked(cams []int, single bool, bus, label string) <-chan struct{} {
	done := make(chan struct{})
	if e.probing {
		close(done)
		return done
	}
	r := &tallyReq{cams: append([]int(nil), cams...), single: single, bus: bus, label: label,
		dest: dest{room: e.cfg.TallyRoom, url: e.cfg.TallyURL, key: e.cfg.TallyAPIKey}, done: done}
	e.tq.push(r)
	return done
}

// sendDirect: una cámara, reemplaza el bus (sendTallyDirect).
func (e *Engine) sendDirectLocked(cam int, bus string) <-chan struct{} {
	return e.enqueueLocked([]int{cam}, true, bus, fmt.Sprintf("cam%d %s", cam, strings.ToUpper(bus)))
}

// sendCameras: un bus entero (sendTallyCameras). Una lista vacía significa que no hay nada en ese bus
// y se envía igual, salvo un clear vacío, que no hace nada.
func (e *Engine) sendCamerasLocked(cams []int, bus string) <-chan struct{} {
	if bus == "clear" && len(cams) == 0 {
		done := make(chan struct{})
		close(done)
		return done
	}
	return e.enqueueLocked(cams, false, bus, camsLabel(cams)+" "+strings.ToUpper(bus))
}

func camsLabel(cams []int) string { return camsLabelOr(cams, "ninguna") }

// camsLabelOr: con otra palabra para «ninguna». El registro traducido usa «—» (el texto del motor
// sigue siendo el de la 1.5).
func camsLabelOr(cams []int, none string) string {
	if len(cams) == 0 {
		return none
	}
	parts := make([]string, len(cams))
	for i, c := range cams {
		parts[i] = strconv.Itoa(c)
	}
	return "cam" + strings.Join(parts, "+")
}

// postNow: el pedido HTTP (_postTallyNow). Sin el lock del motor.
func (e *Engine) postNow(r *tallyReq) {
	room := strings.TrimSpace(r.dest.room)
	if room == "" {
		e.log("Sin sala configurada — tally ignorado", "warn", "logNoRoom", nil)
		return
	}
	body := map[string]any{"bus": r.bus, "room": room}
	if r.single {
		body["camera"] = r.cams[0]
	} else {
		body["cameras"] = r.cams
	}
	url := strings.TrimRight(r.dest.url, "/") + "/api/tally"
	if r.dest.key != "" && !isByteStringSafe(r.dest.key) {
		e.log("API Key inválida (contiene caracteres no válidos) — copia la clave desde SWITCHER API KEY en el dashboard del evento, no otro texto",
			"error", "logBadApiKey", nil)
		e.emit("tally", withFields(body, map[string]any{"ok": false, "error": "invalid_api_key_chars"}))
		return
	}
	js, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(context.Background(), tallyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(js))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		if r.dest.key != "" {
			req.Header.Set("x-tallycomm-key", r.dest.key)
		}
	}
	var res *http.Response
	if err == nil {
		res, err = e.httpc.Do(req)
	}
	label := r.label
	// La clave del registro: una por resultado, con «(reintento)» aparte para traducirlo.
	key := func(first, retry string) string {
		if r.retry {
			return retry
		}
		return first
	}
	params := map[string]any{"label": r.paramLabel()}
	if r.retry {
		label += " (reintento)"
	}
	if err != nil {
		params["error"] = err.Error()
		e.log(fmt.Sprintf("TALLY %s → %s", label, err.Error()), "error", key("logTallyNetFail", "logTallyRetryNetFail"), params)
		e.emit("tally", withFields(body, map[string]any{"ok": false, "error": err.Error()}))
		e.tallyFailed(r)
		return
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()
	ok := res.StatusCode >= 200 && res.StatusCode < 300
	if ok {
		e.log(fmt.Sprintf("TALLY %s → ✓ OK", label), "success", key("logTallyOk", "logTallyRetryOk"), params)
		e.tallyOK(r)
	} else {
		st, k := fmt.Sprintf("HTTP %d", res.StatusCode), key("logTallyHttp", "logTallyRetryHttp")
		if res.StatusCode == 401 {
			st, k = "401 UNAUTHORIZED — revisa API Key", key("logTallyUnauthorized", "logTallyRetryUnauthorized")
		}
		params["status"] = res.StatusCode
		e.log(fmt.Sprintf("TALLY %s → Error %s", label, st), "error", k, params)
		// 429 y 5xx son pasajeros: se reintenta. 400/401/403/404 no se arreglan reintentando.
		if res.StatusCode == 429 || res.StatusCode >= 500 {
			e.tallyFailed(r)
		}
	}
	e.emit("tally", withFields(body, map[string]any{"ok": ok, "status": res.StatusCode}))
}

// paramLabel: el pedido para el registro traducido («cam1+2 PROGRAM», o «— PROGRAM» sin cámaras).
func (r *tallyReq) paramLabel() string {
	if r.single || len(r.cams) > 0 {
		return r.label
	}
	return camsLabelOr(nil, "—") + " " + strings.ToUpper(r.bus)
}

func withFields(a, b map[string]any) map[string]any {
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// ── Reenvío del estado después de una falla ─────────────────────

// tallyFailed: las cámaras del pedido quedan en duda y se programa un reenvío.
func (e *Engine) tallyFailed(r *tallyReq) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.uncertain == nil {
		e.uncertain = map[dest]map[int]bool{}
	}
	set := e.uncertain[r.dest]
	if set == nil {
		set = map[int]bool{}
		e.uncertain[r.dest] = set
	}
	for _, c := range r.cams {
		set[c] = true
	}
	if e.resyncTimer != nil {
		return
	}
	if e.resyncDelay == 0 {
		e.resyncDelay = time.Second
	} else {
		e.resyncDelay *= 2
		if e.resyncDelay > 15*time.Second {
			e.resyncDelay = 15 * time.Second
		}
	}
	e.resyncTimer = time.AfterFunc(e.resyncDelay, e.resyncSafe)
}

// tallyOK: un reenvío que llegó borra la duda de ese destino.
func (e *Engine) tallyOK(r *tallyReq) {
	if !r.retry {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.resyncTimer == nil && e.tq.empty() {
		delete(e.uncertain, r.dest)
		if len(e.uncertain) == 0 {
			e.resyncDelay = 0
		}
	}
}

// resync manda, para cada destino con dudas: clear de las cámaras en duda que ya no están al aire, y
// el program y el preview de ahora (solo al destino que el puente usa hoy).
func (e *Engine) resync() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.resyncTimer = nil
	if e.probing || e.closed {
		return
	}
	if !e.tq.empty() { // hay pedidos en camino: esperar a que terminen
		e.resyncTimer = time.AfterFunc(time.Second, e.resyncSafe)
		return
	}
	cur := dest{room: e.cfg.TallyRoom, url: e.cfg.TallyURL, key: e.cfg.TallyAPIKey}
	for d, set := range e.uncertain {
		onAir := map[int]bool{}
		if d == cur {
			for _, c := range e.onAirPgm {
				onAir[c] = true
			}
			for _, c := range e.onAirPvw {
				onAir[c] = true
			}
		}
		var clear []int
		for c := range set {
			if !onAir[c] {
				clear = append(clear, c)
			}
		}
		sort.Ints(clear)
		push := func(cams []int, bus string) {
			e.tq.push(&tallyReq{cams: cams, bus: bus, label: camsLabel(cams) + " " + strings.ToUpper(bus),
				dest: d, retry: true, done: make(chan struct{})})
		}
		if len(clear) > 0 {
			push(clear, "clear")
		}
		if d == cur {
			if len(e.onAirPgm) > 0 {
				push(append([]int(nil), e.onAirPgm...), "program")
			}
			if len(e.onAirPvw) > 0 {
				push(append([]int(nil), e.onAirPvw...), "preview")
			}
		}
		// Si este reenvío también falla, tallyFailed vuelve a marcar las cámaras; si llega, tallyOK
		// borra la duda. Se borra ahora para no duplicar el siguiente reenvío.
		delete(e.uncertain, d)
	}
}
