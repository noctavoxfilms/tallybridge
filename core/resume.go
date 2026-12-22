package core

// Retomar: seguir donde quedó otro motor que se cerró solo. En Windows el motor es un programa aparte
// (cmd/motor): una falla que Go no puede recuperar (o el antivirus) lo termina sin que alcance a apagar
// el tally. La app abre otro y le pasa lo que sabía: la configuración en uso, las cámaras que el anterior
// dejó encendidas y si estaba en operación. En la Mac no hace falta: el motor va adentro de la app.
//
// Sin esto, el motor nuevo no sabría que hay cámaras encendidas: quedarían en rojo en los teléfonos
// hasta que la switcher las volviera a usar.

import (
	"errors"
	"sort"
	"time"
)

// Cuánto espera antes de reconectar un motor que retoma: alcanza para que salga primero el clear. Los
// intentos siguientes esperan el doble cada vez, como cualquier reconexión.
const resumeDelay = 500 * time.Millisecond

// Resume apaga onAir (en la sala de c) y, con reconnect, vuelve a conectar la switcher de c. Solo vale en
// un motor recién abierto: con una conexión en marcha devuelve un error y no toca nada.
func (e *Engine) Resume(c Config, onAir []int, reconnect bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.shuttingDown {
		return errors.New("TallyBridge se está cerrando")
	}
	if e.probing || e.connected || e.connecting || e.retrying {
		return errors.New("Ya hay una conexión activa")
	}
	if c.Switcher != "" && !validSwitcher(c.Switcher) {
		return errors.New("Switcher inválido")
	}
	e.cfg = c.withDefaults()
	// Lo encendido va entero como program: para apagarlo da igual en qué bus estaba.
	seen := map[int]bool{}
	cams := []int{}
	for _, cam := range onAir {
		if cam >= 1 && cam <= MaxCam && !seen[cam] {
			seen[cam] = true
			cams = append(cams, cam)
		}
	}
	sort.Ints(cams)
	e.onAirPgm, e.onAirPvw = cams, []int{}
	e.manualDisconnect = false
	if reconnect {
		e.scheduleReconnectLocked(min(e.reconnectBase, resumeDelay)) // apaga primero
	} else {
		e.clearAllLocked()
	}
	e.emitStatusLocked()
	return nil
}
