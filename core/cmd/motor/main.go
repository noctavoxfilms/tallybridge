// tallybridge-motor: el motor de la 2.0 como programa aparte, para la app de Windows.
//
// En Windows el motor no va como DLL: el Control inteligente de aplicaciones de Windows 11 bloquea las
// DLL sin firma (así dejó de arrancar la 1.5.16; un .exe de Go sin firma sí corre). La app lo abre y
// le habla por la entrada y la salida estándar, una línea JSON por mensaje (la misma API que la
// interfaz en C de la Mac, capi/main.go):
//
//	app → motor   {"id":1,"method":"connect","args":{…}}
//	motor → app   {"id":1,"ok":true,"result":…}   o   {"id":1,"ok":false,"error":"…"}
//	motor → app   {"event":{…}}                     (lo que da NextEvent: status, scenes, log, tally)
//
// Cada llamada corre aparte (connect y discover bloquean), así que las respuestas pueden llegar en otro
// orden: la app las empareja por id. Si la app se cierra (la entrada se acaba), el motor apaga el tally
// y termina.
//
//	tallybridge-motor.exe [-config <archivo>] [-version 2.0.1]
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	core "github.com/noctavoxfilms/tallybridge/core"
)

type request struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args,omitempty"`
}

type response struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type writer struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func (w *writer) send(v any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.enc.Encode(v) // si la app ya no lee, no hay a quién avisar
}

func main() {
	config := flag.String("config", "", "archivo de configuración (por defecto el de la 1.5)")
	version := flag.String("version", "2.0.0", "versión de la app, para el registro y TallyComm")
	flag.Parse()

	e := core.New(*config, *version)
	out := &writer{enc: json.NewEncoder(os.Stdout)}

	go func() {
		for {
			if b := e.NextEvent(time.Second); b != nil {
				out.send(struct {
					Event json.RawMessage `json:"event"`
				}{b})
			}
		}
	}()

	// Lo que este puente encendió se apaga antes de salir, una sola vez.
	var once sync.Once
	apagar := func() {
		once.Do(func() {
			done := make(chan struct{})
			go func() { _, _ = e.Call("shutdown", []byte(`{"reason":"exit"}`)); close(done) }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
		})
	}

	// Si el sistema cierra el motor (en Windows, cerrar la consola, la sesión o apagar llegan como SIGTERM y Go
	// espera a que el programa termine), también se apaga el tally. Lo normal es que la app cierre la entrada.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		apagar()
		os.Exit(0)
	}()

	run(e, os.Stdin, out)

	// La app se cerró.
	apagar()
}

func run(e *core.Engine, in io.Reader, out *writer) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	var wg sync.WaitGroup
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil || req.Method == "" {
			out.send(response{ID: req.ID, Error: fmt.Sprintf("pedido inválido: %v", err)})
			continue
		}
		wg.Add(1)
		go func(req request) {
			defer wg.Done()
			res, err := e.Call(req.Method, req.Args)
			if err != nil {
				out.send(response{ID: req.ID, Error: err.Error()})
				return
			}
			out.send(response{ID: req.ID, OK: true, Result: res})
		}(req)
	}
	wg.Wait()
}
