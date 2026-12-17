package core

// Valores que las pruebas cambian (puertos fijos de cada marca, tiempos de sondeo). Son atómicos: una
// conexión que todavía corre en segundo plano puede leerlos mientras la prueba los restaura.

import (
	"sync/atomic"
	"time"
)

type durKnob struct{ v atomic.Int64 }

func newDur(d time.Duration) *durKnob { k := &durKnob{}; k.v.Store(int64(d)); return k }
func (k *durKnob) get() time.Duration { return time.Duration(k.v.Load()) }

// set cambia el valor y devuelve cómo restaurarlo (para t.Cleanup).
func (k *durKnob) set(d time.Duration) func() {
	old := k.v.Swap(int64(d))
	return func() { k.v.Store(old) }
}

type intKnob struct{ v atomic.Int64 }

func newInt(n int) *intKnob { k := &intKnob{}; k.v.Store(int64(n)); return k }
func (k *intKnob) get() int { return int(k.v.Load()) }

func (k *intKnob) set(n int) func() {
	old := k.v.Swap(int64(n))
	return func() { k.v.Store(old) }
}
