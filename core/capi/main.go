// Interfaz en C del motor (ver tallybridge.h).
package main

/*
#include <stdint.h>
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"sync"
	"time"
	"unsafe"

	core "github.com/noctavoxfilms/tallybridge/core"
)

var (
	mu     sync.Mutex
	engine *core.Engine
)

func get() *core.Engine {
	mu.Lock()
	defer mu.Unlock()
	return engine
}

func copyOut(b []byte, out **C.char, outLen *C.int32_t) {
	p := C.CBytes(append(b, 0))
	*out = (*C.char)(p)
	*outLen = C.int32_t(len(b))
}

//export tb_open
func tb_open(configPath, version *C.char) C.int32_t {
	mu.Lock()
	defer mu.Unlock()
	if engine == nil {
		engine = core.New(C.GoString(configPath), C.GoString(version))
	}
	return 0
}

//export tb_call
func tb_call(method, args *C.char, out **C.char, outLen *C.int32_t) C.int32_t {
	e := get()
	if e == nil {
		copyOut([]byte("motor sin abrir"), out, outLen)
		return 1
	}
	var a []byte
	if args != nil {
		a = []byte(C.GoString(args))
	}
	r, err := e.Call(C.GoString(method), a)
	if err != nil {
		copyOut([]byte(err.Error()), out, outLen)
		return 1
	}
	b, err := json.Marshal(r)
	if err != nil {
		copyOut([]byte(err.Error()), out, outLen)
		return 1
	}
	copyOut(b, out, outLen)
	return 0
}

//export tb_next_event
func tb_next_event(out **C.char, outLen *C.int32_t, timeoutMs C.int32_t) C.int32_t {
	e := get()
	if e == nil {
		time.Sleep(time.Duration(timeoutMs) * time.Millisecond)
		return 0
	}
	b := e.NextEvent(time.Duration(timeoutMs) * time.Millisecond)
	if b == nil {
		return 0
	}
	copyOut(b, out, outLen)
	return 1
}

//export tb_free
func tb_free(p *C.char) { C.free(unsafe.Pointer(p)) }

func main() {}
