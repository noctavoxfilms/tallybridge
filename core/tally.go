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
//
// Desde la 2.0.1 (prueba con la Osee real del 18 dic 2026: 10 cortes en 9 s generaron 22 pedidos y el
// tally llegó a ir 1 s atrasado; la 1.5, hasta 2,5 s):
//   - cada cambio manda solo el bus que cambió (tallyOps);
//   - si el cambio anterior todavía espera en la fila sin haber salido, el nuevo lo reemplaza: se
//     recalcula desde lo que había antes de ese cambio, y los estados intermedios no se envían
//     (tallyBatch). Lo que ya empezó a salir no se toca.

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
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
	// batch: el cambio de estado del que salió este pedido (nil en un clear general o un reenvío,
	// que no se reemplazan).
	batch *tallyBatch
	// extra: lo que esperaba a pedidos que se reemplazaron; se avisa cuando sale este, el último del
	// cambio que los reemplazó.
	extra []chan struct{}
	// marca: no se envía nada; avisa cuando ya salió todo lo que tenía delante (flush).
	marca bool
}

// busState: las cámaras de cada bus. Los dos buses nunca comparten cámaras.
type busState struct{ pgm, pvw []int }

// tallyBatch: los pedidos de un cambio de estado. Mientras ninguno salió, el cambio siguiente hacia el
// mismo destino lo reemplaza: se recalcula desde from (lo que había antes de este cambio) hasta el
// estado nuevo, y los intermedios no llegan a TallyComm.
type tallyBatch struct {
	dest    dest
	from    busState
	force   bool
	started bool // ya salió el primero (lo marca pop, con el lock de la cola)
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
			if r.batch != nil {
				r.batch.started = true
			}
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

// takeTail saca del final de la fila el cambio que todavía no empezó a salir, si va al destino d.
// Devuelve el cambio y sus pedidos, o nil si no hay ninguno que se pueda reemplazar.
func (q *tallyQueue) takeTail(d dest) (*tallyBatch, []*tallyReq) {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(q.items)
	if n == 0 {
		return nil, nil
	}
	b := q.items[n-1].batch
	if b == nil || b.started || b.dest != d {
		return nil, nil
	}
	i := n
	for i > 0 && q.items[i-1].batch == b {
		i--
	}
	taken := append([]*tallyReq(nil), q.items[i:]...)
	q.items = q.items[:i]
	return b, taken
}

// flush: avisa cuando salió (o falló) todo lo que hay ahora en la fila.
func (q *tallyQueue) flush() <-chan struct{} {
	done := make(chan struct{})
	q.push(&tallyReq{marca: true, done: done})
	return done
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
		if !r.marca {
			e.postSafe(r)
		}
		close(r.done)
		for _, c := range r.extra {
			close(c)
		}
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

// tallyOp: un pedido por hacer, antes de elegir la forma ({camera} o {cameras}).
type tallyOp struct {
	cams []int
	bus  string
}

// tallyOps: los pedidos que llevan TallyComm de from a to, con sus reglas (index.js, POST /api/tally):
// program reemplaza el bus y saca esas cámaras del preview; preview reemplaza el bus, salvo que todas
// sus cámaras estén en program (entonces lo ignora); clear saca las cámaras de los dos buses.
//   - Solo se manda el bus que cambió.
//   - Un preview que queda vacío se apaga con clear, después del program: TallyComm ignora un preview
//     vacío, y el rojo sale primero.
//   - Un program que queda vacío se manda como «program []»; con single (la forma {camera}, que no
//     puede decir «nada»), con un clear de sus cámaras. Va antes que el preview: una cámara que pasa
//     de program a preview no se puede poner en preview mientras siga en program (con single, en la
//     1.5 y en la 2.0.0 quedaba en rojo si el program pasaba a una escena sin cámara).
//   - force (lo primero después de conectar, de cambiar de evento o de un clear general): program se
//     manda aunque no haya cambiado, vacío incluido, y preview si tiene cámaras, por si TallyComm
//     quedó con algo de antes.
//
// Vale para cualquier from y to, no solo para dos estados seguidos: así se puede reemplazar un cambio
// que todavía no salió.
func tallyOps(from, to busState, single, force bool) []tallyOp {
	inPgm := map[int]bool{}
	for _, c := range to.pgm {
		inPgm[c] = true
	}
	// Antes del program: con single, las de un program que queda vacío.
	var before, after []int
	if len(to.pgm) == 0 && single {
		before = append(before, from.pgm...)
	}
	// Después del program y del preview (el rojo sale primero): las de un preview que queda vacío.
	if len(to.pvw) == 0 {
		for _, c := range from.pvw {
			if !inPgm[c] {
				after = append(after, c)
			}
		}
	}
	var mid []tallyOp
	if (len(to.pgm) > 0 && (force || !sameCams(from.pgm, to.pgm))) ||
		(len(to.pgm) == 0 && !single && (force || len(from.pgm) > 0)) {
		mid = append(mid, tallyOp{cams: append([]int{}, to.pgm...), bus: "program"})
	}
	if len(to.pvw) > 0 && (force || !sameCams(from.pvw, to.pvw)) {
		mid = append(mid, tallyOp{cams: append([]int{}, to.pvw...), bus: "preview"})
	}
	if len(mid) == 0 { // sin nada en medio, un solo clear
		before, after = append(before, after...), nil
	}
	var ops []tallyOp
	if len(before) > 0 {
		sort.Ints(before)
		ops = append(ops, tallyOp{cams: before, bus: "clear"})
	}
	ops = append(ops, mid...)
	if len(after) > 0 {
		sort.Ints(after)
		ops = append(ops, tallyOp{cams: after, bus: "clear"})
	}
	return ops
}

// sameCams: las mismas cámaras, sin importar el orden.
func sameCams(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := append([]int{}, a...), append([]int{}, b...)
	sort.Ints(x)
	sort.Ints(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// transitionLocked lleva el tally de lo que está al aire a pgm/pvw (las de pvw no están en pgm). Si el
// cambio anterior hacia el mismo evento todavía espera en la fila, lo reemplaza (ver tallyBatch).
// single: la forma {camera} de la 1.5 para las switchers de una escena por bus (OBS, vMix…); el
// servidor la trata igual que {cameras} con una sola.
func (e *Engine) transitionLocked(pgm, pvw []int, single bool) {
	to := busState{pgm: append([]int{}, pgm...), pvw: append([]int{}, pvw...)}
	from := busState{pgm: e.onAirPgm, pvw: e.onAirPvw}
	force := e.fresh
	e.onAirPgm, e.onAirPvw = to.pgm, to.pvw
	e.fresh = false
	if e.probing {
		return
	}
	d := dest{room: e.cfg.TallyRoom, url: e.cfg.TallyURL, key: e.cfg.TallyAPIKey}
	var waiting []chan struct{}
	if b, old := e.tq.takeTail(d); b != nil {
		from, force = b.from, b.force
		for _, r := range old {
			waiting = append(waiting, r.done)
			waiting = append(waiting, r.extra...)
		}
	}
	b := &tallyBatch{dest: d, from: from, force: force}
	var last *tallyReq
	push := func(cams []int, one bool, bus string) {
		label := camsLabel(cams) + " " + strings.ToUpper(bus)
		if one {
			label = fmt.Sprintf("cam%d %s", cams[0], strings.ToUpper(bus))
		}
		last = &tallyReq{cams: cams, single: one, bus: bus, label: label, dest: d, batch: b, done: make(chan struct{})}
		e.tq.push(last)
	}
	for _, op := range tallyOps(from, to, single, force) {
		switch {
		case single && len(op.cams) == 1:
			push(op.cams, true, op.bus)
		case single && op.bus == "clear":
			for _, c := range op.cams {
				push([]int{c}, true, "clear")
			}
		default:
			push(op.cams, false, op.bus)
		}
	}
	if last == nil {
		for _, c := range waiting {
			close(c)
		}
		return
	}
	last.extra = waiting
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
		why := tallyNetErr(err).Error()
		params["error"] = why
		e.log(fmt.Sprintf("TALLY %s → %s", label, err.Error()), "error", key("logTallyNetFail", "logTallyRetryNetFail"), params)
		e.emit("tally", withFields(body, map[string]any{"ok": false, "error": why}))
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
	out := map[string]any{"ok": ok, "status": res.StatusCode}
	if !ok {
		out["error"] = tallyHTTPErr(res.StatusCode).Error()
	}
	e.emit("tally", withFields(body, out))
}

// tallyNetErr: por qué no llegó el tally, en palabras para el operador (la app lo muestra en una franja). El detalle
// técnico («dial tcp…») queda solo en el texto del registro del motor.
func tallyNetErr(err error) error {
	var cert *tls.CertificateVerificationError
	switch {
	case isTimeout(err) || errors.Is(err, context.DeadlineExceeded):
		return errors.New("el servidor no respondió a tiempo. Se vuelve a intentar solo.")
	case errors.As(err, &cert):
		return errors.New("la conexión segura falló. Revisa la fecha y la hora de este equipo.")
	}
	return errors.New("no hay conexión con el servidor. Revisa el internet de este equipo.")
}

// tallyHTTPErr: lo mismo cuando el servidor contestó, pero no aceptó el pedido.
func tallyHTTPErr(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return errors.New("la clave de la switcher no es la de este evento.")
	case http.StatusPaymentRequired:
		return errors.New("la cuenta del evento está vencida o llegó a su tope.")
	case http.StatusTooManyRequests:
		return errors.New("el servidor pidió esperar un momento. Se vuelve a intentar solo.")
	}
	return fmt.Errorf("el servidor respondió con un error (HTTP %d).", status)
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
	// Un pedido de un cambio también puede haber dejado encendidas las cámaras de antes (un «program []»
	// que no llegó no tiene cámaras propias): quedan en duda, y el reenvío apaga las que ya no están.
	if r.batch != nil {
		for _, c := range append(append([]int{}, r.batch.from.pgm...), r.batch.from.pvw...) {
			set[c] = true
		}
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
