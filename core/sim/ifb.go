package sim

// IFB de mentira: las tres rutas que usa TallyBridge (`/api/ifb/bridge-token`, `/api/ifb/cue-bridge-token` y
// `/api/ifb/cue-state`), con las mismas respuestas que index.js de TallyComm, y tokens firmados para un
// servidor LiveKit local (`livekit-server --dev`: clave devkey, secreto secret). Así se prueba la ruta
// completa sin tocar el LiveKit de producción.
//
// Para las pruebas: `POST /sim/ifb` cambia el evento ({"started":true,"paused":false,"talent":[…],"lease":"…"}) y
// `GET /sim/ifb/token?room=&identity=&publish=1&subscribe=1` da un token para un Talent o un Director de prueba.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type IFB struct {
	LivekitURL string // ws://127.0.0.1:7880
	APIKey     string // devkey
	Secret     string // secret
	Key        string // la clave del evento (x-tallycomm-key)

	mu      sync.Mutex
	started bool
	paused  bool // D-18: el evento en pausa (el retorno sigue; el Cue no)
	talent  []string
	lease   string
	told    string // lo último que se le contestó al Bridge en cue-state
	Calls   map[string]int
	// Hold: como TallyComm desde el 24 dic 2026, retiene cue-state hasta que el turno cambie. 0: contesta al instante.
	Hold time.Duration
}

func NewIFB(key string) *IFB {
	return &IFB{LivekitURL: "ws://127.0.0.1:7880", APIKey: "devkey", Secret: "secret", Key: key, Calls: map[string]int{}}
}

// Token firma un JWT de LiveKit (HS256), como AccessToken de livekit-server-sdk.
func (f *IFB) Token(room, identity string, publish, subscribe bool, ttl time.Duration) string {
	enc := base64.RawURLEncoding
	head := enc.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	now := time.Now().Unix()
	claims, _ := json.Marshal(map[string]any{
		"iss": f.APIKey, "sub": identity, "jti": identity, "nbf": now - 10, "exp": now + int64(ttl.Seconds()),
		"video": map[string]any{"room": room, "roomJoin": true, "canPublish": publish, "canSubscribe": subscribe, "canPublishData": false},
	})
	body := head + "." + enc.EncodeToString(claims)
	m := hmac.New(sha256.New, []byte(f.Secret))
	m.Write([]byte(body))
	return body + "." + enc.EncodeToString(m.Sum(nil))
}

func (f *IFB) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/ifb/bridge-token", f.bridgeToken)
	mux.HandleFunc("/api/ifb/cue-bridge-token", f.cueBridgeToken)
	mux.HandleFunc("/api/ifb/cue-state", f.cueState)
	mux.HandleFunc("/sim/ifb", f.control)
	mux.HandleFunc("/sim/ifb/token", f.testToken)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// check: la key y el evento iniciado, como el servidor. Devuelve la sala del pedido.
func (f *IFB) check(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	var b struct{ Room string }
	json.NewDecoder(r.Body).Decode(&b)
	f.mu.Lock()
	f.Calls[name]++
	started := f.started
	f.mu.Unlock()
	if r.Header.Get("x-tallycomm-key") != f.Key {
		reply(w, 401, map[string]any{"error": "Unauthorized — revisa la API Key del evento"})
		return "", false
	}
	if !started && name != "cue-state" {
		reply(w, 403, map[string]any{"error": "EVENT_NOT_STARTED", "message": "El evento no está activo"})
		return "", false
	}
	return b.Room, true
}

func (f *IFB) leaseView() map[string]any {
	if f.started && f.paused {
		return map[string]any{"active": false, "paused": true}
	}
	if f.lease == "" || !f.started {
		return map[string]any{"active": false}
	}
	return map[string]any{"active": true, "identity": f.lease, "expiresAt": time.Now().Add(4500 * time.Millisecond).UnixMilli()}
}

func (f *IFB) bridgeToken(w http.ResponseWriter, r *http.Request) {
	room, ok := f.check(w, r, "bridge-token")
	if !ok {
		return
	}
	f.mu.Lock()
	talent := append([]string{}, f.talent...)
	f.mu.Unlock()
	reply(w, 200, map[string]any{
		"token": f.Token(room+"-ifb-return", "tallybridge-ifb-return", true, false, 6*time.Hour), "livekitUrl": f.LivekitURL,
		"room": room + "-ifb-return", "identity": "tallybridge-ifb-return", "trackName": "ifb-program-minus", "talentIdentities": talent,
	})
}

func (f *IFB) cueBridgeToken(w http.ResponseWriter, r *http.Request) {
	room, ok := f.check(w, r, "cue-bridge-token")
	if !ok {
		return
	}
	f.mu.Lock()
	cue := f.leaseView()
	f.mu.Unlock()
	reply(w, 200, map[string]any{
		"token": f.Token(room+"-ifb-cue", "tallybridge-ifb-cue", false, true, 10*time.Minute), "livekitUrl": f.LivekitURL,
		"room": room + "-ifb-cue", "identity": "tallybridge-ifb-cue", "trackName": "ifb-director-cue", "cue": cue,
	})
}

func (f *IFB) cueState(w http.ResponseWriter, r *http.Request) {
	if _, ok := f.check(w, r, "cue-state"); !ok {
		return
	}
	key := func(v map[string]any) string {
		id, _ := v["identity"].(string)
		p, _ := v["paused"].(bool)
		return fmt.Sprint(id, p)
	}
	f.mu.Lock()
	hold, v := f.Hold, f.leaseView()
	wait := hold > 0 && f.told != "" && f.told == key(v)
	f.mu.Unlock()
	for fin := time.Now().Add(hold); wait && time.Now().Before(fin); {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
		f.mu.Lock()
		v = f.leaseView()
		wait = f.told == key(v)
		f.mu.Unlock()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	v = f.leaseView()
	f.told = key(v)
	if hold > 0 {
		v["hold"] = hold.Milliseconds()
	}
	reply(w, 200, v)
}

func (f *IFB) control(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Started *bool     `json:"started"`
		Paused  *bool     `json:"paused"`
		Talent  *[]string `json:"talent"`
		Lease   *string   `json:"lease"`
		Hold    *int      `json:"hold"` // milisegundos
	}
	json.NewDecoder(r.Body).Decode(&b)
	f.mu.Lock()
	defer f.mu.Unlock()
	if b.Started != nil {
		f.started = *b.Started
	}
	if b.Paused != nil {
		f.paused = *b.Paused
	}
	if b.Talent != nil {
		f.talent = *b.Talent
	}
	if b.Lease != nil {
		f.lease = *b.Lease
	}
	if b.Hold != nil {
		f.Hold = time.Duration(*b.Hold) * time.Millisecond
	}
	reply(w, 200, map[string]any{"started": f.started, "paused": f.paused, "talent": f.talent, "lease": f.lease, "calls": f.Calls})
}

func (f *IFB) testToken(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	reply(w, 200, map[string]any{
		"url":   f.LivekitURL,
		"token": f.Token(q.Get("room"), q.Get("identity"), q.Get("publish") == "1", q.Get("subscribe") == "1", 2*time.Hour),
	})
}
