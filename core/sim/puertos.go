package sim

import "sync/atomic"

// port: el puerto en que abre el próximo simulador. 0 (las pruebas) = uno libre cualquiera.
var port atomic.Int64

// UsePort fija el puerto de los simuladores que se abran después (cmd/marcas: el de fábrica de cada marca).
func UsePort(n int) { port.Store(int64(n)) }

func nextPort() int { return int(port.Load()) }
