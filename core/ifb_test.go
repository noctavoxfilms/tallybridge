package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeIFB: un TallyComm que solo atiende las rutas del IFB y responde lo que le digan.
type fakeIFB struct {
	mu    sync.Mutex
	reply map[string]func(w http.ResponseWriter)
	seen  []string // ruta, sala y clave de cada pedido
	// onBody: si está, recibe el cuerpo entero de cada pedido.
	onBody func(path string, body map[string]any)
}

func newFakeIFB(t *testing.T) (*fakeIFB, string) {
	f := &fakeIFB{reply: map[string]func(http.ResponseWriter){}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var all map[string]any
		_ = json.NewDecoder(r.Body).Decode(&all)
		room, _ := all["room"].(string)
		f.mu.Lock()
		f.seen = append(f.seen, r.URL.Path+" "+room+" "+r.Header.Get("x-tallycomm-key"))
		h := f.reply[r.URL.Path]
		onBody := f.onBody
		f.mu.Unlock()
		if onBody != nil {
			onBody(r.URL.Path, all)
		}
		if h == nil {
			w.WriteHeader(404)
			return
		}
		h(w)
	}))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeIFB) on(path string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reply[path] = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

const goodToken = "eyJhbGciOiJIUzI1NiJ9.prueba.firma-de-mentira"

func returnBody(talent string) string {
	return `{"token":"` + goodToken + `","livekitUrl":"wss://lk.example","room":"PRUEBA-ifb-return",` +
		`"identity":"tallybridge-ifb-return","trackName":"ifb-program-minus","talentIdentities":` + talent + `}`
}

func TestIFBReturnGrantOK(t *testing.T) {
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	f.on("/api/ifb/bridge-token", 200, returnBody(`["ana-talent-ifb","luis-talent-ifb"]`))
	g := e.IFBReturnGrant(false)
	if !g.OK || g.Token != goodToken || g.LivekitURL != "wss://lk.example" || strings.Join(g.Talent, ",") != "ana-talent-ifb,luis-talent-ifb" {
		t.Fatalf("grant: %+v", g)
	}
	if got := f.seen[0]; got != "/api/ifb/bridge-token PRUEBA tk_prueba" {
		t.Fatalf("pedido: %q", got)
	}
	// El token nunca va al registro.
	for _, l := range logLines(drainEvents(e)) {
		if strings.Contains(l, goodToken) {
			t.Fatalf("el token salió en el registro: %q", l)
		}
	}
}

func TestIFBReturnGrantValidation(t *testing.T) {
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	cases := []struct {
		name, body, key string
		refresh         bool
	}{
		{"sin Talent al iniciar (D-05)", returnBody(`[]`), "ifbErrNoTalent", false},
		{"sin Talent al actualizar vale", returnBody(`[]`), "", true},
		{"identity ajena", strings.Replace(returnBody(`["a"]`), "tallybridge-ifb-return", "otro", 1), "ifbErrBadResponse", false},
		{"pista ajena", strings.Replace(returnBody(`["a"]`), "ifb-program-minus", "otra", 1), "ifbErrBadResponse", false},
		{"url que no es ws", strings.Replace(returnBody(`["a"]`), "wss://", "https://", 1), "ifbErrBadResponse", false},
		{"token corto", strings.Replace(returnBody(`["a"]`), goodToken, "corto", 1), "ifbErrBadResponse", false},
		{"Talent con espacios", returnBody(`["ana maría"]`), "ifbErrBadResponse", false},
		{"Talent que no es texto", returnBody(`[7]`), "ifbErrBadResponse", false},
		{"sin lista", strings.Replace(returnBody(`[]`), `,"talentIdentities":[]`, "", 1), "ifbErrBadResponse", false},
		{"no es JSON", "hola", "ifbErrBadResponse", false},
	}
	for _, c := range cases {
		f.on("/api/ifb/bridge-token", 200, c.body)
		g := e.IFBReturnGrant(c.refresh)
		if g.Key != c.key || g.OK != (c.key == "") {
			t.Errorf("%s: ok=%v key=%q, esperaba %q", c.name, g.OK, g.Key, c.key)
		}
	}
}

func TestIFBErrorsByCode(t *testing.T) {
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	cases := []struct {
		status int
		body   string
		key    string
	}{
		{401, `{"error":"Unauthorized — revisa la API Key del evento"}`, "ifbErrUnauthorized"},
		{402, `{"error":"La cuenta dueña de este evento está expirada.","reason":"ACCOUNT_EXPIRED"}`, "ifbErrExpired"},
		{402, `{"error":"Cuota mensual alcanzada (1000 min).","reason":"MONTHLY_QUOTA_EXCEEDED","cap":1000}`, "ifbErrQuota"},
		{402, `{"error":"IFB y retorno de programa no están incluidos en el plan de este evento.","reason":"PLAN_NO_IFB","plan":"free"}`, "ifbErrPlan"},
		{403, `{"error":"EVENT_NOT_STARTED","message":"El evento no está activo"}`, "ifbErrNotStarted"},
		{429, `{"error":"Too many requests"}`, "ifbErrRateLimited"},
		{500, `{"error":"IFB bridge token error"}`, "ifbErrServer"},
		{502, `<html>bad gateway</html>`, "ifbErrServer"},
	}
	for _, c := range cases {
		f.on("/api/ifb/bridge-token", c.status, c.body)
		g := e.IFBReturnGrant(false)
		if g.OK || g.Key != c.key || g.Status != c.status {
			t.Errorf("%d %s: %+v", c.status, c.body, g.IFBError)
		}
	}
	f.on("/api/ifb/bridge-token", 402, `{"reason":"MONTHLY_QUOTA_EXCEEDED","cap":1000}`)
	if g := e.IFBReturnGrant(false); g.Params["cap"] != float64(1000) {
		t.Errorf("cuota sin el tope: %+v", g.Params)
	}
	f.on("/api/ifb/bridge-token", 500, `no json`)
	if g := e.IFBReturnGrant(false); g.Params["detail"] != "HTTP 500" {
		t.Errorf("detalle: %+v", g.Params)
	}
	// La espera del evento se registra una vez (TOK-12) y en palabras; lo demás lo anota la app.
	waits := func() (n int) {
		for _, ev := range drainEvents(e) {
			if ev.Type != "log" {
				continue
			}
			var l LogEntry
			_ = json.Unmarshal(ev.Data.(json.RawMessage), &l)
			if l.Key != "ifbErrNotStarted" {
				t.Errorf("registro inesperado: %+v", l)
			}
			n++
		}
		return
	}
	if n := waits(); n != 1 {
		t.Errorf("la espera del evento se anotó %d veces", n)
	}
	for i := 0; i < 3; i++ {
		f.on("/api/ifb/bridge-token", 403, `{"error":"EVENT_NOT_STARTED"}`)
		e.IFBReturnGrant(false)
	}
	if n := waits(); n != 1 {
		t.Errorf("esperando, se anotó %d veces en tres reintentos", n)
	}
}

func TestIFBLocalChecks(t *testing.T) {
	_, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	set := func(room, key, u string) {
		e.mu.Lock()
		e.cfg.TallyRoom, e.cfg.TallyAPIKey, e.cfg.TallyURL = room, key, u
		e.cfg.IfbRoom, e.cfg.IfbAPIKey = "", ""
		e.mu.Unlock()
	}
	set("", "k", url)
	if g := e.IFBReturnGrant(false); g.Key != "ifbErrNoRoom" {
		t.Errorf("sin sala: %q", g.Key)
	}
	set("S", "", url)
	if g := e.IFBCueGrant(); g.Key != "ifbErrNoKey" {
		t.Errorf("sin clave: %q", g.Key)
	}
	set("S", "clave…", url)
	if l := e.IFBCueLease(); l.Key != "ifbErrBadKey" {
		t.Errorf("clave con «…»: %q", l.Key)
	}
	set("S", "k", "ftp://x")
	if g := e.IFBReturnGrant(false); g.Key != "ifbErrBadURL" {
		t.Errorf("url: %q", g.Key)
	}
	set("S", "k", "http://127.0.0.1:1")
	if g := e.IFBReturnGrant(false); g.Key != "ifbErrNetwork" {
		t.Errorf("sin servidor: %q", g.Key)
	}
}

func TestIFBTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("tarda 8 s")
	}
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	f.mu.Lock()
	f.reply["/api/ifb/cue-state"] = func(w http.ResponseWriter) { time.Sleep(9 * time.Second) }
	f.mu.Unlock()
	start := time.Now()
	if l := e.IFBCueLease(); l.Key != "ifbErrTimeout" {
		t.Errorf("esperaba tiempo agotado: %+v", l)
	}
	if d := time.Since(start); d < 7*time.Second || d > 9*time.Second {
		t.Errorf("el límite no fue de 8 s: %v", d)
	}
}

// D-11: un solo evento. Lo guardado solo para el IFB (de la 1.5) no le gana al evento del tally.
func TestIFBUsesTheEvent(t *testing.T) {
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	e.mu.Lock()
	e.cfg.IfbRoom, e.cfg.IfbAPIKey = "VIEJA", "k_vieja"
	e.mu.Unlock()
	f.on("/api/ifb/cue-state", 200, `{"active":false}`)
	e.IFBCueLease()
	if got := f.seen[0]; got != "/api/ifb/cue-state PRUEBA tk_prueba" {
		t.Fatalf("usó %q", got)
	}
	// Sin evento del tally, lo de la 1.5 sirve.
	e.mu.Lock()
	e.cfg.TallyRoom, e.cfg.TallyAPIKey = "", ""
	e.mu.Unlock()
	e.IFBCueLease()
	if got := f.seen[1]; got != "/api/ifb/cue-state VIEJA k_vieja" {
		t.Fatalf("usó %q", got)
	}
	// Al elegir un evento, el IFB guardado pasa a ser el mismo.
	if err := e.SetEvent(url, "NUEVA", "k_nueva"); err != nil {
		t.Fatal(err)
	}
	c := e.testConfig()
	if c.IfbRoom != "NUEVA" || c.IfbAPIKey != "k_nueva" {
		t.Fatalf("IFB guardado: %q", c.IfbRoom)
	}
}

func TestIFBCue(t *testing.T) {
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	f.on("/api/ifb/cue-bridge-token", 200, `{"token":"`+goodToken+`","livekitUrl":"wss://lk","room":"PRUEBA-ifb-cue",`+
		`"identity":"tallybridge-ifb-cue","trackName":"ifb-director-cue","cue":{"active":true,"identity":"javi-director-ifb-cue","expiresAt":1}}`)
	g := e.IFBCueGrant()
	if !g.OK || g.Lease == nil || !g.Lease.Active || g.Lease.Identity != "javi-director-ifb-cue" {
		t.Fatalf("cue: %+v lease %+v", g, g.Lease)
	}
	f.on("/api/ifb/cue-bridge-token", 200, `{"token":"`+goodToken+`","livekitUrl":"wss://lk","identity":"otro","trackName":"ifb-director-cue"}`)
	if g := e.IFBCueGrant(); g.Key != "ifbErrBadResponse" {
		t.Errorf("identity ajena: %+v", g)
	}
	for body, want := range map[string]string{
		`{"active":true,"identity":"d-director-ifb-cue","expiresAt":5}`: "d-director-ifb-cue",
		`{"active":false}`:                 "",
		`{"active":true}`:                  "", // sin identity no hay Director
		`{"active":"true","identity":"x"}`: "", // active tiene que ser verdadero de verdad
		`{"active":true,"identity":42}`:    "",
	} {
		f.on("/api/ifb/cue-state", 200, body)
		l := e.IFBCueLease()
		if !l.OK || l.Identity != want || l.Active != (want != "") {
			t.Errorf("%s: %+v", body, l)
		}
	}
	// El servidor avisa cuánto retiene la respuesta (24 dic 2026); sin eso, o con algo raro, se sondea cada segundo.
	for body, want := range map[string]int{
		`{"active":false,"hold":1500}`:               1500,
		`{"active":true,"identity":"d","hold":1500}`: 1500,
		`{"active":false}`:                           0,
		`{"active":false,"hold":"1500"}`:             0,
		`{"active":false,"hold":-5}`:                 0,
		`{"active":false,"hold":99999999}`:           0,
	} {
		f.on("/api/ifb/cue-state", 200, body)
		if l := e.IFBCueLease(); !l.OK || l.Hold != want {
			t.Errorf("%s: %+v", body, l)
		}
	}
	// D-18: el evento en pausa (el servidor lo dice desde el 18 dic 2026; antes era solo active:false).
	for body, want := range map[string]bool{
		`{"active":false,"paused":true}`: true,
		`{"active":false}`:               false,
		`{"active":false,"paused":"sí"}`: false,
	} {
		f.on("/api/ifb/cue-state", 200, body)
		if l := e.IFBCueLease(); !l.OK || l.Active || l.Paused != want {
			t.Errorf("%s: %+v", body, l)
		}
	}
	f.on("/api/ifb/cue-bridge-token", 200, `{"token":"`+goodToken+`","livekitUrl":"wss://lk","room":"PRUEBA-ifb-cue",`+
		`"identity":"tallybridge-ifb-cue","trackName":"ifb-director-cue","cue":{"active":false,"paused":true}}`)
	if g := e.IFBCueGrant(); !g.OK || g.Lease == nil || !g.Lease.Paused {
		t.Errorf("token en pausa: %+v lease %+v", g, g.Lease)
	}
	f.on("/api/ifb/cue-state", 401, `{"error":"Unauthorized"}`)
	if l := e.IFBCueLease(); l.OK || l.Key != "ifbErrUnauthorized" {
		t.Errorf("401: %+v", l)
	}
}

func TestIFBCallsThroughAPI(t *testing.T) {
	f, url := newFakeIFB(t)
	e := newTestEngine(t, url)
	f.on("/api/ifb/bridge-token", 200, returnBody(`[]`))
	out, err := e.Call("ifbReturnGrant", []byte(`{"refresh":true}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	if !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("refresh sin Talent: %s", b)
	}
	out, _ = e.Call("ifbReturnGrant", []byte(`{}`))
	b, _ = json.Marshal(out)
	if !strings.Contains(string(b), `"key":"ifbErrNoTalent"`) {
		t.Fatalf("inicio sin Talent: %s", b)
	}
}
