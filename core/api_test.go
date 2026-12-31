package core

import (
	"net"
	"testing"
)

// Conectar una marca no borra lo guardado de las otras (en la 1.5 sí).
func TestCallConnectKeepsOtherBrands(t *testing.T) {
	tc := newFakeTallyComm(t)
	e := newTestEngine(t, tc.URL)
	e.mu.Lock()
	e.cfg.AtemHost = "10.0.0.7"
	e.cfg.VmixHost = "10.0.0.8"
	e.mu.Unlock()
	// Una Osee que no contesta: falla, pero la configuración nueva ya se aplicó sobre la de antes.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	t.Cleanup(oseePort.set(port))
	r, err := e.Call("connect", []byte(`{"switcher":"osee","oseeHost":"127.0.0.1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if m := r.(map[string]any); m["ok"] != false {
		t.Fatalf("tendría que fallar: %v", m)
	}
	e.Disconnect()
	c := e.configCopy()
	if c.Switcher != "osee" || c.OseeHost != "127.0.0.1" {
		t.Fatalf("no se aplicó lo nuevo: %q %q", c.Switcher, c.OseeHost)
	}
	if c.AtemHost != "10.0.0.7" || c.VmixHost != "10.0.0.8" {
		t.Fatalf("se perdió lo guardado: atem=%q vmix=%q", c.AtemHost, c.VmixHost)
	}
}

func TestCallMappingValidates(t *testing.T) {
	tc := newFakeTallyComm(t)
	e := newTestEngine(t, tc.URL)
	for _, a := range []string{`{"sceneName":"","cameraNumber":2}`, `{"sceneName":"x","cameraNumber":13}`, `{"sceneName":"x","cameraNumber":-1}`} {
		r, _ := e.Call("mapping", []byte(a))
		if m := r.(map[string]any); m["ok"] != false {
			t.Fatalf("%s: tendría que fallar, dio %v", a, m)
		}
	}
	r, _ := e.Call("mapping", []byte(`{"sceneName":"x","cameraNumber":"3"}`))
	if m := r.(map[string]any); m["ok"] != true || m["mapping"].(map[string]int)["x"] != 3 {
		t.Fatalf("mapeo: %v", m)
	}
	if _, err := e.Call("nada", nil); err == nil {
		t.Fatal("un método desconocido tendría que dar error")
	}
}

// Cambiar de evento con cámaras encendidas: se apagan en la sala vieja y se encienden en la nueva.
func TestSetEventMovesTally(t *testing.T) {
	tc := newFakeTallyComm(t)
	e := newTestEngine(t, tc.URL)
	e.mu.Lock()
	e.connected = true
	e.pgmScenes, e.pvwScenes = []string{"a"}, []string{"b"}
	e.mapping["a"], e.mapping["b"] = 2, 5
	e.retallyLocked()
	e.mu.Unlock()
	tc.waitPosts(t, "program [2]", "preview [5]")
	tc.reset()
	if err := e.SetEvent(tc.URL, "OTRA", "tk_otra"); err != nil {
		t.Fatal(err)
	}
	tc.waitPosts(t, "clear [2 5]", "program [2]", "preview [5]")
	rooms := tc.rooms()
	if len(rooms) != 3 || rooms[0] != "PRUEBA" || rooms[1] != "OTRA" || rooms[2] != "OTRA" {
		t.Fatalf("salas: %v", rooms)
	}
	if err := e.SetEvent("ftp://x", "OTRA", ""); err == nil {
		t.Fatal("una URL que no es http tendría que fallar")
	}
}

func (f *fakeTallyComm) rooms() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.posts))
	for i, p := range f.posts {
		out[i] = p.Room
	}
	return out
}
