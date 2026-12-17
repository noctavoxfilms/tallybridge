package core

// Cada marca de switcher es un Driver. El motor crea uno por conexión y le da un Sink atado a esa
// conexión: cuando la conexión se reemplaza (DESCONECTAR, otra switcher, una reconexión), el Sink viejo
// deja de tener efecto. Así un aviso tardío de una conexión vieja (un 'close' que llega después, una
// respuesta en vuelo) no puede tocar el estado de la nueva. En la 1.5 eso no estaba resuelto
// (pendiente «id de conexión» de la revisión del 4 dic).

import (
	"context"
)

// Scene es una entrada de la switcher (escena en OBS, input en vMix y ATEM, fuente en la Osee).
// Key es lo que se guarda en el mapeo; Name lo que ve el operador.
type Scene struct {
	Key  string `json:"sceneName"`
	Name string `json:"displayName"`
}

// Driver: una marca. Connect bloquea hasta que la conexión está lista o falla (con su propio límite de
// tiempo, el de la 1.5 para esa marca). Después de conectar, el driver sigue solo y avisa por el Sink.
// Close corta todo y puede llamarse más de una vez.
type Driver interface {
	Connect(ctx context.Context, cfg Config, s *Sink) error
	Close()
}

// Hilos: el Sink se puede llamar desde cualquier goroutine del driver.
type Sink struct {
	e  *Engine
	id uint64
}

func (s *Sink) live() bool { return s != nil && s.e != nil && s.e.isCurrent(s.id) }

// Recover: con defer al empezar cada goroutine del driver (where: marca y goroutine, «obs.read»).
// Nuevo en la 2.0 (C1-15): un panic ahí ya no cierra la app. Se anota, se apaga el tally de esta
// conexión y queda desconectada con el error (recover.go). De una conexión vieja solo se anota.
func (s *Sink) Recover(where string) {
	if r := recover(); r != nil && s != nil && s.e != nil {
		s.e.panicked(where, r, s.id)
	}
}

// Mapping devuelve una copia del mapeo actual (escena → cámara).
func (s *Sink) Mapping() map[string]int {
	if !s.live() {
		return map[string]int{}
	}
	return s.e.mappingCopy()
}

// Scenes publica la lista de entradas. autoMap: las claves que hay que mapear solas a la cámara
// índice+1 si no tienen mapeo (solo hasta la cámara 8); una clave vacía salta esa cámara (una ATEM
// sin la entrada 3 mapea igual la 4 a la cámara 4). Devuelve cuántas se mapearon.
func (s *Sink) Scenes(list []Scene, autoMap []string) int {
	if !s.live() {
		return 0
	}
	return s.e.setScenes(s.id, list, autoMap)
}

// Device: lo que el equipo dice ser (para el resultado de PROBAR).
func (s *Sink) Device(label string) {
	if s.live() {
		s.e.setDevice(s.id, label)
	}
}

// ObsVersion: la versión de OBS (se muestra en la ventana).
func (s *Sink) ObsVersion(v string) {
	if s.live() {
		s.e.setObsVersion(s.id, v)
	}
}

// TallySingle: una escena en cada bus (OBS, RGBlink, AVMatrix…). Envía a TallyComm cámara por cámara,
// como updateTallyState de la 1.5. "" = nada en ese bus.
func (s *Sink) TallySingle(pgm, pvw string) {
	if s.live() {
		s.e.updateSingle(s.id, pgm, pvw)
	}
}

// TallyMulti: el bus completo (compuestos, transiciones en curso, keys). Envía el conjunto entero,
// como updateTallyStateMulti de la 1.5.
func (s *Sink) TallyMulti(pgm, pvw []string) {
	if s.live() {
		s.e.updateMulti(s.id, pgm, pvw)
	}
}

// Current devuelve la escena en cada bus que el motor tiene registrada (state.pgmScene/pvwScene).
func (s *Sink) Current() (pgm, pvw string) {
	if !s.live() {
		return "", ""
	}
	return s.e.currentScenes()
}

// Log: una línea del registro de actividad. typ: info, success, warn, error. key y params permiten
// mostrarla en el idioma elegido (las mismas claves que la 1.5). Sin key se muestra el texto tal cual.
func (s *Sink) Log(msg, typ, key string, params map[string]any) {
	if s.live() {
		s.e.log(msg, typ, key, params)
	}
}

// Lost: la switcher se perdió después de haber conectado. El motor apaga el tally (falla a oscuras),
// marca desconectado y programa la reconexión si el operador no desconectó a mano.
func (s *Sink) Lost() {
	if s.live() {
		s.e.lost(s.id)
	}
}

// Connected marca la conexión como lista (algunas marcas lo hacen al recibir la primera respuesta).
func (s *Sink) Connected() {
	if s.live() {
		s.e.markConnected(s.id)
	}
}

// Probing: true mientras PROBAR tiene una conexión de prueba (nada sale hacia TallyComm).
func (s *Sink) Probing() bool {
	if !s.live() {
		return false
	}
	return s.e.isProbing()
}

// newDriver crea el driver de una marca.
var driverFactory = map[string]func() Driver{}

func registerDriver(name string, f func() Driver) { driverFactory[name] = f }

func newDriver(sw string) Driver {
	if f, ok := driverFactory[sw]; ok {
		return f()
	}
	if f, ok := driverFactory["obs"]; ok { // como la 1.5: lo desconocido es OBS
		return f()
	}
	return nil
}
