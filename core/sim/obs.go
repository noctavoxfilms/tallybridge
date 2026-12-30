package sim

// OBS: un OBS Studio con obs-websocket 5 (JSON por WebSocket). Contesta el saludo con contraseña
// (desafío SHA-256), los pedidos que usa el motor (GetSceneList, GetCurrentProgramScene,
// GetCurrentPreviewScene, GetVersion) y manda los eventos de escenas y de modo estudio, solo a los
// clientes que se suscribieron a esa categoría, como OBS.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Categorías de eventos de obs-websocket.
const (
	obsSubScenes = 1 << 2
	obsSubUI     = 1 << 10
)

type OBS struct {
	Addr string
	Port int

	mu        sync.Mutex
	ln        net.Listener
	srv       *http.Server
	clients   map[*obsClient]bool
	Password  string   // "" = sin contraseña
	Scenes    []string // en el orden de la ventana de OBS (de arriba hacia abajo)
	Program   string
	Preview   string // solo en modo estudio
	Studio    bool
	Version   string // versión de OBS
	WSVersion string // versión de obs-websocket
	Silent    bool   // no contesta nada, ni los ping (conexión medio abierta)
	NoHello   bool   // nunca saluda (para probar el límite de tiempo)
	NoIdent   bool   // nunca confirma la identificación
	Received  []string
	Subs      []int // eventSubscriptions que pidió cada cliente
	// Hook se llama antes de contestar cada pedido, sin el lock (para meter un evento en el medio).
	Hook func(requestType string)
}

type obsClient struct {
	c     *websocket.Conn
	ready bool
	subs  int
}

func NewOBS() (*OBS, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(nextPort()))
	if err != nil {
		return nil, err
	}
	o := &OBS{ln: ln, clients: map[*obsClient]bool{},
		Scenes:  []string{"Cam 1", "Cam 2", "Cam 3", "Wide"},
		Program: "Cam 1", Preview: "Cam 2", Studio: true,
		Version: "30.2.3", WSVersion: "5.5.2"}
	o.Addr = ln.Addr().String()
	_, p, _ := net.SplitHostPort(o.Addr)
	o.Port, _ = strconv.Atoi(p)
	o.srv = &http.Server{Handler: http.HandlerFunc(o.handle)}
	go o.srv.Serve(ln)
	return o, nil
}

func (o *OBS) Close() {
	o.srv.Close()
	o.Drop()
}

// Drop corta las conexiones abiertas sin despedirse (OBS se cierra o se cuelga).
func (o *OBS) Drop() {
	o.mu.Lock()
	var cs []*obsClient
	for c := range o.clients {
		cs = append(cs, c)
		delete(o.clients, c)
	}
	o.mu.Unlock()
	for _, c := range cs {
		c.c.CloseNow()
	}
}

func (o *OBS) Clients() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.clients)
}

func (o *OBS) SetSilent(v bool) {
	o.mu.Lock()
	o.Silent = v
	o.mu.Unlock()
}

func (o *OBS) silent() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.Silent
}

// Requests: los pedidos recibidos, en orden.
func (o *OBS) Requests() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.Received...)
}

func (o *OBS) Subscriptions() []int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]int(nil), o.Subs...)
}

func obsRandom() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func obsSend(c *websocket.Conn, op int, d any) {
	b, _ := json.Marshal(map[string]any{"op": op, "d": d})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = c.Write(ctx, websocket.MessageText, b)
}

func (o *OBS) handle(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
		// Callado no contesta los ping: así se ve una conexión medio abierta.
		OnPingReceived: func(context.Context, []byte) bool { return !o.silent() },
	})
	if err != nil {
		return
	}
	c.SetReadLimit(1 << 20)
	cl := &obsClient{c: c}
	o.mu.Lock()
	o.clients[cl] = true
	noHello := o.NoHello || o.Silent
	pw := o.Password
	wsv := o.WSVersion
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		delete(o.clients, cl)
		o.mu.Unlock()
		c.CloseNow()
	}()

	salt, challenge := obsRandom(), obsRandom()
	if !noHello {
		hello := map[string]any{"obsWebSocketVersion": wsv, "rpcVersion": 1}
		if pw != "" {
			hello["authentication"] = map[string]string{"challenge": challenge, "salt": salt}
		}
		obsSend(c, 0, hello)
	}
	for {
		_, b, err := c.Read(context.Background())
		if err != nil {
			return
		}
		if o.silent() {
			continue
		}
		var m struct {
			Op int             `json:"op"`
			D  json.RawMessage `json:"d"`
		}
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Op {
		case 1:
			var id struct {
				Authentication     string `json:"authentication"`
				EventSubscriptions *int   `json:"eventSubscriptions"`
			}
			_ = json.Unmarshal(m.D, &id)
			if pw != "" {
				s := sha256.Sum256([]byte(pw + salt))
				a := sha256.Sum256([]byte(base64.StdEncoding.EncodeToString(s[:]) + challenge))
				if id.Authentication != base64.StdEncoding.EncodeToString(a[:]) {
					_ = c.Close(4009, "Authentication failed.")
					return
				}
			}
			subs := 0x7FF // lo que usa OBS si no se pide nada (todas las de bajo volumen)
			if id.EventSubscriptions != nil {
				subs = *id.EventSubscriptions
			}
			o.mu.Lock()
			cl.ready, cl.subs = true, subs
			o.Subs = append(o.Subs, subs)
			noIdent := o.NoIdent
			o.mu.Unlock()
			if !noIdent {
				obsSend(c, 2, map[string]any{"negotiatedRpcVersion": 1})
			}
		case 6:
			var req struct {
				RequestType string `json:"requestType"`
				RequestID   string `json:"requestId"`
			}
			_ = json.Unmarshal(m.D, &req)
			o.mu.Lock()
			ready := cl.ready
			o.Received = append(o.Received, req.RequestType)
			hook := o.Hook
			o.mu.Unlock()
			if !ready {
				continue
			}
			if hook != nil {
				hook(req.RequestType)
			}
			o.answer(c, req.RequestType, req.RequestID)
		}
	}
}

func obsUUID(name string) string { return "uuid-" + name }

func (o *OBS) answer(c *websocket.Conn, typ, id string) {
	o.mu.Lock()
	ok, code, comment := true, 100, ""
	var data any
	switch typ {
	case "GetSceneList":
		// obs-websocket da la lista de abajo hacia arriba (índice 0 = la última de la ventana).
		list := []map[string]any{}
		for i := len(o.Scenes) - 1; i >= 0; i-- {
			n := o.Scenes[i]
			list = append(list, map[string]any{"sceneIndex": len(o.Scenes) - 1 - i, "sceneName": n, "sceneUuid": obsUUID(n)})
		}
		var pvw any
		if o.Studio {
			pvw = o.Preview
		}
		data = map[string]any{"currentProgramSceneName": o.Program, "currentProgramSceneUuid": obsUUID(o.Program),
			"currentPreviewSceneName": pvw, "scenes": list}
	case "GetCurrentProgramScene":
		data = map[string]any{"currentProgramSceneName": o.Program, "currentProgramSceneUuid": obsUUID(o.Program),
			"sceneName": o.Program, "sceneUuid": obsUUID(o.Program)}
	case "GetCurrentPreviewScene":
		if !o.Studio {
			ok, code, comment = false, 506, "Studio mode is not active."
		} else {
			data = map[string]any{"currentPreviewSceneName": o.Preview, "currentPreviewSceneUuid": obsUUID(o.Preview),
				"sceneName": o.Preview, "sceneUuid": obsUUID(o.Preview)}
		}
	case "GetVersion":
		data = map[string]any{"obsVersion": o.Version, "obsWebSocketVersion": o.WSVersion, "rpcVersion": 1,
			"availableRequests":     []string{"GetVersion", "GetSceneList", "GetCurrentProgramScene", "GetCurrentPreviewScene"},
			"supportedImageFormats": []string{"png"}, "platform": "macos", "platformDescription": "simulador"}
	default:
		ok, code, comment = false, 204, "Your request type is not valid."
	}
	o.mu.Unlock()
	status := map[string]any{"result": ok, "code": code}
	if comment != "" {
		status["comment"] = comment
	}
	d := map[string]any{"requestType": typ, "requestId": id, "requestStatus": status}
	if data != nil {
		d["responseData"] = data
	}
	obsSend(c, 7, d)
}

// emit manda un evento a los clientes identificados que pidieron esa categoría.
func (o *OBS) emit(category int, typ string, data any) {
	o.mu.Lock()
	if o.Silent {
		o.mu.Unlock()
		return
	}
	var cs []*websocket.Conn
	for c := range o.clients {
		if c.ready && c.subs&category != 0 {
			cs = append(cs, c.c)
		}
	}
	o.mu.Unlock()
	for _, c := range cs {
		obsSend(c, 5, map[string]any{"eventType": typ, "eventIntent": category, "eventData": data})
	}
}

// SetProgram: un corte (CurrentProgramSceneChanged).
func (o *OBS) SetProgram(name string) {
	o.mu.Lock()
	o.Program = name
	o.mu.Unlock()
	o.emit(obsSubScenes, "CurrentProgramSceneChanged", map[string]any{"sceneName": name, "sceneUuid": obsUUID(name)})
}

// SetPreview: otra escena en el preview (CurrentPreviewSceneChanged).
func (o *OBS) SetPreview(name string) {
	o.mu.Lock()
	o.Preview = name
	o.mu.Unlock()
	o.emit(obsSubScenes, "CurrentPreviewSceneChanged", map[string]any{"sceneName": name, "sceneUuid": obsUUID(name)})
}

// CutSwap: una transición en modo estudio que intercambia program y preview, avisando solo el cambio
// de program. Es el caso que cubre la relectura del preview a los 120 ms.
func (o *OBS) CutSwap() {
	o.mu.Lock()
	o.Program, o.Preview = o.Preview, o.Program
	pgm := o.Program
	o.mu.Unlock()
	o.emit(obsSubScenes, "CurrentProgramSceneChanged", map[string]any{"sceneName": pgm, "sceneUuid": obsUUID(pgm)})
}

// SetStudio prende o apaga el modo estudio. Al prenderlo OBS pone en el preview la escena del program.
func (o *OBS) SetStudio(on bool) {
	o.mu.Lock()
	o.Studio = on
	if on {
		o.Preview = o.Program
	}
	o.mu.Unlock()
	o.emit(obsSubUI, "StudioModeStateChanged", map[string]any{"studioModeEnabled": on})
}

// RenameScene cambia el nombre de una escena (SceneNameChanged).
func (o *OBS) RenameScene(old, name string) {
	o.mu.Lock()
	for i, s := range o.Scenes {
		if s == old {
			o.Scenes[i] = name
		}
	}
	if o.Program == old {
		o.Program = name
	}
	if o.Preview == old {
		o.Preview = name
	}
	o.mu.Unlock()
	o.emit(obsSubScenes, "SceneNameChanged", map[string]any{"sceneUuid": obsUUID(name), "oldSceneName": old, "sceneName": name})
}

// SetScenes cambia la lista (SceneListChanged).
func (o *OBS) SetScenes(names []string) {
	o.mu.Lock()
	o.Scenes = append([]string(nil), names...)
	list := []map[string]any{}
	for i := len(names) - 1; i >= 0; i-- {
		list = append(list, map[string]any{"sceneIndex": len(names) - 1 - i, "sceneName": names[i], "sceneUuid": obsUUID(names[i])})
	}
	o.mu.Unlock()
	o.emit(obsSubScenes, "SceneListChanged", map[string]any{"scenes": list})
}

// Update cambia campos del simulador con el lock tomado (para cambiarlos mientras sirve).
func (o *OBS) Update(f func(o *OBS)) {
	o.mu.Lock()
	f(o)
	o.mu.Unlock()
}
