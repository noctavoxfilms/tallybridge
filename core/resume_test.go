package core

// Un motor nuevo que sigue donde quedó otro que se cerró solo (resume.go), y el cierre que espera lo que
// ya estaba en la fila.

import (
	"encoding/json"
	"testing"
	"time"
)

// callOK: una llamada como la hace la app, por JSON.
func callOK(t *testing.T, e *Engine, method string, args any) {
	t.Helper()
	b, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Call(method, b)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	if m := r.(map[string]any); m["ok"] != true {
		t.Fatalf("%s: %v", method, m)
	}
}

// Estaba en operación con CAM 7 al aire: el motor nuevo la apaga, vuelve a conectar solo y manda lo que
// hay ahora en la switcher.
func TestResumeReconnects(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, "http://127.0.0.1:1") // lo guardado quedó atrás: vale lo que manda la app
	for i, k := range []string{"A", "B", "C"} {
		if err := e.SetMapping(k, i+1); err != nil {
			t.Fatal(err)
		}
	}
	c := e.testConfig()
	c.Switcher, c.TallyURL, c.TallyRoom = "obs", tc.URL, "SHOW"
	callOK(t, e, "resume", map[string]any{"config": c, "onAir": []int{7, 4, 7, 0, 99}, "reconnect": true})
	st := e.Status()
	if st["reconnecting"] != true || st["manual"] != false {
		t.Fatalf("estado: reconnecting=%v manual=%v", st["reconnecting"], st["manual"])
	}
	tc.waitPosts(t, "clear [4 7]", "program 1", "preview 2")
	tc.mu.Lock()
	for _, p := range tc.posts {
		if p.Room != "SHOW" {
			t.Errorf("%v fue a la sala %q", p, p.Room)
		}
	}
	tc.mu.Unlock()
	if d.count() != 1 {
		t.Fatalf("conectó %d veces", d.count())
	}
	if st := e.Status(); st["connected"] != true || st["reconnecting"] != false {
		t.Fatalf("estado: connected=%v reconnecting=%v", st["connected"], st["reconnecting"])
	}
}

// Sin reconectar (falló varias veces seguidas): solo apaga, y se puede conectar a mano.
func TestResumeOnlyClears(t *testing.T) {
	tc := newFakeTallyComm(t)
	d := installFake(t)
	e := newTestEngine(t, tc.URL)
	callOK(t, e, "resume", map[string]any{"onAir": []int{2, 4}, "reconnect": false})
	tc.waitPosts(t, "clear [2 4]")
	time.Sleep(400 * time.Millisecond) // más que reconnectBase
	if d.count() != 0 {
		t.Fatal("reconectó")
	}
	if st := e.Status(); st["reconnecting"] != false || st["connected"] != false {
		t.Fatalf("estado: %v %v", st["reconnecting"], st["connected"])
	}
	tc.reset()
	connectFake(t, e, tc)
}

// Si TallyComm no contesta justo entonces, el apagado se reintenta.
func TestResumeClearRetries(t *testing.T) {
	tc := newFakeTallyComm(t)
	tc.failNext(503)
	e := newTestEngine(t, tc.URL)
	callOK(t, e, "resume", map[string]any{"onAir": []int{3}})
	tc.waitPosts(t, "clear [3]")
}

// Con una conexión en marcha no toca nada.
func TestResumeWhileConnected(t *testing.T) {
	tc := newFakeTallyComm(t)
	installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	if err := e.Resume(e.testConfig(), []int{5}, true); err == nil {
		t.Fatal("aceptó retomar con una conexión activa")
	}
	tc.quiet(t, 150*time.Millisecond)
	if st := e.Status(); st["connected"] != true {
		t.Fatal("se desconectó")
	}
}

// «Desconectar» y enseguida «Salir», con TallyComm lento: el clear de la desconexión llega igual.
func TestShutdownWaitsForQueue(t *testing.T) {
	tc := newFakeTallyComm(t)
	installFake(t)
	e := newTestEngine(t, tc.URL)
	connectFake(t, e, tc)
	tc.mu.Lock()
	tc.delay = 300 * time.Millisecond
	tc.mu.Unlock()
	e.Disconnect()
	e.Shutdown("exit")
	if got := tc.got(); len(got) != 1 || got[0] != "clear [1 2]" {
		t.Fatalf("al terminar el cierre habían llegado %q", got)
	}
}
