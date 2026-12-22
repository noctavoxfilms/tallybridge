package core

// Call: la puerta única del motor para las apps (Mac y Windows), en JSON. Cada método es una ruta de
// la API local de la 1.5, con los mismos nombres de campos:
//
//	status                          → /api/status
//	connect     {config…}           → /api/connect      (bloquea hasta conectar o fallar)
//	event       {tallyUrl, tallyRoom, tallyApiKey} → guardar el evento sin tocar la switcher (nuevo)
//	disconnect                      → /api/disconnect
//	mapping     {sceneName, cameraNumber}  → /api/mapping
//	probe       {switcher, host, port?, password?} → /api/probe (bloquea ~1 s)
//	discover    {brands?}           → /api/discover     (bloquea unos segundos)
//	ifbConfig   {room, apiKey}      → /api/ifb/config
//	ifbReturnGrant {refresh?}       → token del retorno IFB (Program-Minus), errores con clave (ifb.go)
//	ifbCueGrant                     → token de la sala del Cue del Director (ifb.go)
//	ifbCueLease                     → qué Director tiene el Cue (ifb.go)
//	resume      {config, onAir, reconnect} → seguir donde quedó un motor que se cerró solo (resume.go)
//	shutdown    {reason?}           → apagar el tally antes de salir
//	catalog                         → los textos en español e inglés (i18n/catalogo.json)
//
// Los eventos (status, scenes, log, tally) se leen con NextEvent.
//
// Nuevo en la 2.0 (C1-15): un panic adentro de una llamada no cierra la app. Vuelve como error
// («Error interno en call:<método>: …»), se anota en el registro, se apaga el tally y la conexión queda
// desconectada (recover.go).

import (
	"encoding/json"
	"errors"
	"fmt"
)

func (e *Engine) Call(method string, args []byte) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, e.panicked("call:"+method, r, 0)
		}
	}()
	if callTestHook != nil {
		callTestHook(method)
	}
	return e.call(method, args)
}

// callTestHook: solo para las pruebas (una llamada que falla adentro). Siempre nil en la app.
var callTestHook func(method string)

func (e *Engine) call(method string, args []byte) (any, error) {
	if len(args) == 0 {
		args = []byte("{}")
	}
	switch method {
	case "status":
		return e.Status(), nil

	case "catalog":
		return Catalog(), nil

	case "connect":
		// Nuevo en la 2.0: lo que llega se aplica sobre la configuración de ahora. En la 1.5 la ventana
		// mandaba las ocho marcas y, de las que no estaban en pantalla, la IP de fábrica: conectar una
		// marca borraba lo guardado de las otras siete.
		c := e.configCopy()
		if err := json.Unmarshal(args, &c); err != nil {
			return nil, err
		}
		if err := e.Connect(c); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true}, nil

	case "event":
		var a struct {
			TallyURL    string `json:"tallyUrl"`
			TallyRoom   string `json:"tallyRoom"`
			TallyAPIKey string `json:"tallyApiKey"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		if err := e.SetEvent(a.TallyURL, a.TallyRoom, a.TallyAPIKey); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true}, nil

	case "disconnect":
		e.Disconnect()
		return map[string]any{"ok": true}, nil

	case "mapping":
		var a struct {
			SceneName    string  `json:"sceneName"`
			CameraNumber flexInt `json:"cameraNumber"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		if err := e.SetMapping(a.SceneName, int(a.CameraNumber)); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true, "mapping": e.mappingCopy()}, nil

	case "probe":
		var a struct {
			Switcher string  `json:"switcher"`
			Host     string  `json:"host"`
			Port     flexInt `json:"port"`
			Password *string `json:"password"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		return e.Probe(a.Switcher, a.Host, int(a.Port), a.Password), nil

	case "discover":
		var a struct {
			Brands []string `json:"brands"`
		}
		_ = json.Unmarshal(args, &a)
		r, err := e.Discover(a.Brands)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		out := map[string]any{"ok": true}
		b, _ := json.Marshal(r)
		_ = json.Unmarshal(b, &out)
		out["ok"] = true
		return out, nil

	case "ifbConfig":
		var a struct {
			Room      string `json:"room"`
			IfbRoom   string `json:"ifbRoom"`
			APIKey    string `json:"apiKey"`
			IfbAPIKey string `json:"ifbApiKey"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		room, key := a.Room, a.APIKey
		if room == "" {
			room = a.IfbRoom
		}
		if key == "" {
			key = a.IfbAPIKey
		}
		if err := e.SetIFBConfig(room, key); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true}, nil

	// IFB de la app nativa: pedidos ya revisados y errores con su clave del catálogo (ifb.go).
	case "ifbReturnGrant":
		var a struct {
			Refresh bool `json:"refresh"`
		}
		_ = json.Unmarshal(args, &a)
		return e.IFBReturnGrant(a.Refresh), nil
	case "ifbCueGrant":
		return e.IFBCueGrant(), nil
	case "ifbCueLease":
		return e.IFBCueLease(), nil

	case "resume":
		// config es la que tenía el motor anterior: se aplica sobre la guardada, que pudo quedar atrás.
		var a struct {
			Config    json.RawMessage `json:"config"`
			OnAir     []int           `json:"onAir"`
			Reconnect bool            `json:"reconnect"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		c := e.configCopy()
		if len(a.Config) > 0 {
			if err := json.Unmarshal(a.Config, &c); err != nil {
				return nil, err
			}
		}
		if err := e.Resume(c, a.OnAir, a.Reconnect); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true}, nil

	case "shutdown":
		var a struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(args, &a)
		if a.Reason == "" {
			a.Reason = "exit"
		}
		e.Shutdown(a.Reason)
		return map[string]any{"ok": true}, nil
	}
	return nil, errors.New(fmt.Sprint("método desconocido: ", method))
}

func (e *Engine) configCopy() Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg
}
