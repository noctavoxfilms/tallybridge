package core

// IFB de la 2.0: los pedidos a TallyComm del retorno Program-Minus y del Cue del Director, ya revisados
// y con cada error traducido a una clave del catálogo. El audio y las salas de LiveKit viven en cada app
// (SDK de LiveKit para Swift en Mac; para C++ en Windows): acá solo lo que las dos comparten.
//
// Las llamadas de la 1.5 (ifbToken, ifbCueToken, ifbCueState, que devolvían la respuesta cruda con
// textos en español) se quitaron el 17 dic 2026: ninguna app las usaba.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Nombres fijos del contrato con Talent y con el Director (TOK-10): cambiarlos rompe esos paneles.
const (
	IFBReturnIdentity = "tallybridge-ifb-return"
	IFBReturnTrack    = "ifb-program-minus"
	IFBCueIdentity    = "tallybridge-ifb-cue"
	IFBCueTrack       = "ifb-director-cue"
)

var talentIdentRe = regexp.MustCompile(`^[a-zA-Z0-9-]{1,128}$`)

// IFBGrant: el permiso de entrar a una sala de LiveKit, o por qué no se pudo.
type IFBGrant struct {
	OK         bool      `json:"ok"`
	Token      string    `json:"token,omitempty"`
	LivekitURL string    `json:"livekitUrl,omitempty"`
	Room       string    `json:"room,omitempty"`
	Identity   string    `json:"identity,omitempty"`
	TrackName  string    `json:"trackName,omitempty"`
	Talent     []string  `json:"talent,omitempty"` // solo el retorno: quién puede escuchar
	Lease      *IFBLease `json:"lease,omitempty"`  // solo el Cue
	IFBError
}

// IFBLease: qué Director tiene el Cue (lo decide el servidor, CUE-13).
type IFBLease struct {
	OK       bool   `json:"ok"`
	Active   bool   `json:"active"`
	Identity string `json:"identity,omitempty"`
	// Paused: el evento está en pausa (D-18, Javier 18 dic 2026). El retorno sigue; el Cue no.
	Paused bool `json:"paused,omitempty"`
	// Hold: el servidor retiene esta respuesta hasta que el turno cambie, como mucho estos milisegundos (TallyComm
	// desde el 24 dic 2026). Con eso la app vuelve a preguntar enseguida, sin esperar un segundo, y se entera del
	// turno en el momento. 0: un servidor anterior, que contesta siempre al instante; ahí se sondea cada segundo.
	Hold int `json:"hold,omitempty"`
	IFBError
}

// IFBError: la clave del catálogo, sus datos y lo que dijo el servidor (para el registro).
type IFBError struct {
	Key    string         `json:"key,omitempty"`
	Params map[string]any `json:"params,omitempty"`
	Status int            `json:"status,omitempty"`
	Detail string         `json:"detail,omitempty"`
}

func ifbFail(key string, status int, detail string, params map[string]any) IFBError {
	return IFBError{Key: key, Status: status, Detail: detail, Params: params}
}

// ifbErrorFor traduce una respuesta que no es 2xx (D-06: la 1.5 mostraba «EVENT_NOT_STARTED» tal cual
// y todo en castellano).
func ifbErrorFor(status int, body []byte) IFBError {
	var d struct {
		Error  string `json:"error"`
		Reason string `json:"reason"`
		Cap    any    `json:"cap"`
	}
	_ = json.Unmarshal(body, &d)
	switch {
	case status == 401:
		return ifbFail("ifbErrUnauthorized", status, d.Error, nil)
	case status == 402 && d.Reason == "MONTHLY_QUOTA_EXCEEDED":
		return ifbFail("ifbErrQuota", status, d.Error, map[string]any{"cap": d.Cap})
	case status == 402 && d.Reason == "PLAN_NO_IFB":
		return ifbFail("ifbErrPlan", status, d.Error, nil)
	case status == 402:
		return ifbFail("ifbErrExpired", status, d.Error, nil)
	case status == 403 && d.Error == "EVENT_NOT_STARTED":
		return ifbFail("ifbErrNotStarted", status, d.Error, nil)
	case status == 429:
		return ifbFail("ifbErrRateLimited", status, d.Error, nil)
	}
	detail := d.Error
	if detail == "" {
		detail = fmt.Sprintf("HTTP %d", status)
	}
	return ifbFail("ifbErrServer", status, detail, map[string]any{"detail": detail})
}

// ifbRequest: valida lo local y hace el pedido. Devuelve el cuerpo si fue 2xx.
func (e *Engine) ifbRequest(path string) ([]byte, IFBError) {
	room, apiKey, base := e.ifbCreds("", "")
	switch {
	case room == "":
		return nil, ifbFail("ifbErrNoRoom", 0, "", nil)
	case apiKey == "":
		return nil, ifbFail("ifbErrNoKey", 0, "", nil)
	case !isByteStringSafe(apiKey):
		return nil, ifbFail("ifbErrBadKey", 0, "", nil)
	case !validBase(base):
		return nil, ifbFail("ifbErrBadURL", 0, "", nil)
	}
	r, timeout, err := e.postJSON(base+path, apiKey, room)
	if err != nil {
		if timeout {
			return nil, ifbFail("ifbErrTimeout", 0, err.Error(), nil)
		}
		return nil, ifbFail("ifbErrNetwork", 0, err.Error(), nil)
	}
	if r.Status < 200 || r.Status >= 300 {
		return nil, ifbErrorFor(r.Status, r.Body)
	}
	return r.Body, IFBError{}
}

// logIFBWait anota que el IFB espera el evento, una vez y no en cada reintento. Las demás fallas las anota la app, que
// sabe si reintenta o si hace falta una persona, con el mismo texto que muestra.
func (e *Engine) logIFBWait(waiting bool) {
	e.mu.Lock()
	first := waiting && !e.ifbWaiting
	e.ifbWaiting = waiting
	e.mu.Unlock()
	if first {
		e.log("IFB: el evento todavía no empezó", "info", "ifbErrNotStarted", nil)
	}
}

// IFBReturnGrant pide el token del retorno (TOK-04 a TOK-06). Con refresh (ACTUALIZAR TALENT) la lista
// de Talent puede venir vacía; al iniciar no (D-05: la 1.5 decía «RESPUESTA IFB INVÁLIDA»).
func (e *Engine) IFBReturnGrant(refresh bool) IFBGrant {
	body, fe := e.ifbRequest("/api/ifb/bridge-token")
	if fe.Key != "" {
		if !refresh {
			e.logIFBWait(fe.Key == "ifbErrNotStarted")
		}
		return IFBGrant{IFBError: fe}
	}
	var d struct {
		Token            string `json:"token"`
		LivekitURL       string `json:"livekitUrl"`
		Room             string `json:"room"`
		Identity         string `json:"identity"`
		TrackName        string `json:"trackName"`
		TalentIdentities []any  `json:"talentIdentities"`
	}
	if json.Unmarshal(body, &d) != nil || !grantLooksValid(d.Token, d.LivekitURL) ||
		d.Identity != IFBReturnIdentity || d.TrackName != IFBReturnTrack || d.TalentIdentities == nil {
		return IFBGrant{IFBError: ifbFail("ifbErrBadResponse", 0, "", nil)}
	}
	talent := make([]string, 0, len(d.TalentIdentities))
	for _, v := range d.TalentIdentities {
		s, ok := v.(string)
		if !ok || !talentIdentRe.MatchString(s) {
			return IFBGrant{IFBError: ifbFail("ifbErrBadResponse", 0, "", nil)}
		}
		talent = append(talent, s)
	}
	e.logIFBWait(false)
	if len(talent) == 0 && !refresh {
		return IFBGrant{IFBError: ifbFail("ifbErrNoTalent", 0, "", nil)}
	}
	return IFBGrant{OK: true, Token: d.Token, LivekitURL: d.LivekitURL, Room: d.Room,
		Identity: d.Identity, TrackName: d.TrackName, Talent: talent}
}

// IFBCueGrant pide el token de la sala del Cue (TOK-08) con el lease de ese momento.
func (e *Engine) IFBCueGrant() IFBGrant {
	body, fe := e.ifbRequest("/api/ifb/cue-bridge-token")
	if fe.Key != "" {
		return IFBGrant{IFBError: fe}
	}
	var d struct {
		Token      string          `json:"token"`
		LivekitURL string          `json:"livekitUrl"`
		Room       string          `json:"room"`
		Identity   string          `json:"identity"`
		TrackName  string          `json:"trackName"`
		Cue        json.RawMessage `json:"cue"`
	}
	if json.Unmarshal(body, &d) != nil || !grantLooksValid(d.Token, d.LivekitURL) ||
		d.Identity != IFBCueIdentity || d.TrackName != IFBCueTrack {
		return IFBGrant{IFBError: ifbFail("ifbErrBadResponse", 0, "", nil)}
	}
	lease := parseLease(d.Cue)
	return IFBGrant{OK: true, Token: d.Token, LivekitURL: d.LivekitURL, Room: d.Room,
		Identity: d.Identity, TrackName: d.TrackName, Lease: &lease}
}

// IFBCueLease consulta quién tiene el Cue (TOK-09). La app hace un pedido a la vez (D-04).
func (e *Engine) IFBCueLease() IFBLease {
	body, fe := e.ifbRequest("/api/ifb/cue-state")
	if fe.Key != "" {
		return IFBLease{IFBError: fe}
	}
	return parseLease(body)
}

// parseLease: elegido = identity si active es verdadero y la identity es texto (CUE-07).
func parseLease(b []byte) IFBLease {
	var d struct {
		Active   any `json:"active"`
		Identity any `json:"identity"`
		Paused   any `json:"paused"`
		Hold     any `json:"hold"`
	}
	_ = json.Unmarshal(b, &d)
	l := IFBLease{OK: true}
	l.Paused, _ = d.Paused.(bool)
	if h, _ := d.Hold.(float64); h > 0 && h <= 10000 {
		l.Hold = int(h)
	}
	if a, _ := d.Active.(bool); a {
		if id, ok := d.Identity.(string); ok && id != "" {
			l.Active, l.Identity = true, id
		}
	}
	return l
}

func grantLooksValid(token, url string) bool {
	u := strings.ToLower(url)
	return len(token) > 20 && (strings.HasPrefix(u, "ws://") || strings.HasPrefix(u, "wss://"))
}
