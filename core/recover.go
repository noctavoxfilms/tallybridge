package core

// Fallas internas (C1-15). Nuevo en la 2.0: un panic en una goroutine de un driver, en un bucle del
// motor o en una llamada de la app (tb_call) ya no cierra la app con el tally encendido. Se anota en el
// registro («Error interno en <dónde>: <qué>», logInternalError), se apaga lo que este puente encendió
// (falla a oscuras, el mismo camino que al desconectar) y la conexión queda desconectada con el error a
// la vista. No se reconecta sola: un panic es un error del programa y se repetiría.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"time"
)

// panicError: el error de una falla interna. Su texto está en el catálogo (logInternalError).
type panicError struct{ where, detail string }

func (p *panicError) Error() string { return fmt.Sprintf("Error interno en %s: %s", p.where, p.detail) }

func newPanicError(where string, r any) *panicError {
	return &panicError{where: where, detail: fmt.Sprint(r)}
}

func isPanicError(err error) bool {
	var p *panicError
	return errors.As(err, &p)
}

// logPanic escribe la línea del registro (y la pila, con TALLYBRIDGE_DEBUG).
func (e *Engine) logPanic(p *panicError) {
	e.log(p.Error(), "error", "logInternalError", map[string]any{"where": p.where, "err": p.detail})
	if os.Getenv("TALLYBRIDGE_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "%s\n", debug.Stack())
	}
}

// guard: con defer al empezar cada goroutine del motor (where: cuál). La falla afecta a la conexión
// vigente.
func (e *Engine) guard(where string) {
	if r := recover(); r != nil {
		e.panicked(where, r, 0)
	}
}

// panicked: lo que se hace con un panic ya recuperado. id: la conexión del driver que falló; 0 = la
// vigente (bucles del motor y llamadas de la app). Devuelve el error para quien tenga que contestar.
func (e *Engine) panicked(where string, r any, id uint64) error {
	p := newPanicError(where, r)
	e.logPanic(p)
	// Quien falló pudo dejar el lock tomado (un Unlock sin defer): entonces no se toca el estado, pero
	// tampoco se cuelga quien llama.
	if !e.lockWithin(2 * time.Second) {
		return p
	}
	if e.closed || (id != 0 && id != e.connID) {
		e.mu.Unlock() // una conexión vieja: lo que está al aire no es suyo
		return p
	}
	drv := e.drv
	e.drv = nil
	e.connID++ // lo que siga llegando de esa conexión ya no cuenta
	e.stopReconnectLocked()
	e.retrying = false
	e.connected, e.connecting = false, false
	if e.probing {
		// Una prueba que se cortó a mitad de camino: Probe puede no volver a limpiar. Nada de la prueba
		// llegó a TallyComm, así que lo que reportó se olvida sin mandar un clear.
		e.probing, e.manualDisconnect = false, false
		e.onAirPgm, e.onAirPvw = []int{}, []int{}
		e.lastMultiPgm, e.lastMultiPvw = nil, nil
		e.scenesResetLocked(false)
	} else {
		msg := p.Error()
		e.errMsg = &msg
		e.clearAllLocked()
	}
	e.emitStatusLocked()
	e.mu.Unlock()
	if drv != nil {
		go e.closeDriver(drv)
	}
	return p
}

// lockWithin toma el lock del motor si se libera antes de d.
func (e *Engine) lockWithin(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for !e.mu.TryLock() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}

// connectDriver: drv.Connect (CONECTAR, la reconexión y PROBAR). Un panic adentro vuelve como error:
// el que llama sigue su camino de error (y PROBAR limpia lo suyo).
func (e *Engine) connectDriver(drv Driver, cfg Config, s *Sink) (err error) {
	defer func() {
		if r := recover(); r != nil {
			p := newPanicError(cfg.Switcher+".connect", r)
			e.logPanic(p)
			err = p
		}
	}()
	return sayNetErr(drv.Connect(context.Background(), cfg, s))
}

// closeDriver cierra un driver. Un driver que ya falló puede volver a fallar al cerrarse: se anota y
// sigue.
func (e *Engine) closeDriver(d Driver) {
	if d == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			e.logPanic(newPanicError("close", r))
		}
	}()
	d.Close()
}
