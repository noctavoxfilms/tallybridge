package core

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// todosLosEstados: cada reparto de las cámaras 1..n entre program, preview y nada. Con single, a lo sumo
// una por bus (las switchers de una escena por bus).
func todosLosEstados(n int, single bool) []busState {
	var out []busState
	total := 1
	for i := 0; i < n; i++ {
		total *= 3
	}
	for code := 0; code < total; code++ {
		st := busState{pgm: []int{}, pvw: []int{}}
		c := code
		for cam := 1; cam <= n; cam++ {
			switch c % 3 {
			case 1:
				st.pgm = append(st.pgm, cam)
			case 2:
				st.pvw = append(st.pvw, cam)
			}
			c /= 3
		}
		if single && (len(st.pgm) > 1 || len(st.pvw) > 1) {
			continue
		}
		out = append(out, st)
	}
	return out
}

// tallyOps lleva TallyComm de cualquier estado a cualquier otro (con las reglas del servidor), y sin
// force no manda nada si no hay cambio.
func TestTallyOpsTodosLosCasos(t *testing.T) {
	for _, single := range []bool{false, true} {
		estados := todosLosEstados(3, single)
		for _, from := range estados {
			for _, to := range estados {
				for _, force := range []bool{false, true} {
					ops := tallyOps(from, to, single, force)
					st := busState{pgm: append([]int{}, from.pgm...), pvw: append([]int{}, from.pvw...)}
					for _, op := range ops {
						if single && len(op.cams) == 0 {
							t.Fatalf("single con un pedido sin cámaras: %v → %v: %v", from, to, ops)
						}
						applyServer(&st, op.bus, op.cams)
					}
					if !sameCams(st.pgm, to.pgm) || !sameCams(st.pvw, to.pvw) {
						t.Fatalf("single=%v force=%v: %v → %v con %v dejó %v", single, force, from, to, ops, st)
					}
					if !force && sameCams(from.pgm, to.pgm) && sameCams(from.pvw, to.pvw) && len(ops) > 0 {
						t.Fatalf("sin cambios y mandó %v", ops)
					}
					// El program, si sale, va antes que el preview y que el clear del preview que se apaga.
					for i, op := range ops {
						if op.bus == "program" && i > 1 {
							t.Fatalf("program tarde: %v", ops)
						}
					}
				}
			}
		}
	}
}

// Una seguidilla de cortes mientras el servidor tarda: el cambio que todavía no salió se reemplaza y los
// estados intermedios no llegan a TallyComm.
func TestTallyCoalesceCuts(t *testing.T) {
	tc := newFakeTallyComm(t)
	tc.delay = 150 * time.Millisecond
	e := newTestEngine(t, tc.URL)

	e.mu.Lock()
	e.transitionLocked([]int{1}, []int{2}, false)
	e.mu.Unlock()
	// El primero ya está saliendo: ese no se toca.
	waitFor(t, "el primer pedido en camino", func() bool {
		e.tq.mu.Lock()
		defer e.tq.mu.Unlock()
		return len(e.tq.items) == 1
	})
	e.mu.Lock()
	e.transitionLocked([]int{3}, []int{2}, false)
	e.transitionLocked([]int{3}, []int{4}, false)
	e.transitionLocked([]int{5}, []int{4}, false)
	e.transitionLocked([]int{5}, []int{6}, false)
	e.mu.Unlock()
	tc.waitPosts(t, "program [1]", "preview [2]", "program [5]", "preview [6]")
	if st := tc.serverState(); !sameCams(st.pgm, []int{5}) || !sameCams(st.pvw, []int{6}) {
		t.Fatalf("TallyComm quedó en %v", st)
	}
	tc.quiet(t, 300*time.Millisecond)
}

// Un corte que vuelve a donde estaba antes de que el anterior salga: no se manda nada.
func TestTallyCoalesceBackAndForth(t *testing.T) {
	tc := newFakeTallyComm(t)
	tc.delay = 150 * time.Millisecond
	e := newTestEngine(t, tc.URL)
	e.mu.Lock()
	e.transitionLocked([]int{1}, []int{2}, false)
	e.mu.Unlock()
	waitFor(t, "el primer pedido en camino", func() bool {
		e.tq.mu.Lock()
		defer e.tq.mu.Unlock()
		return len(e.tq.items) == 1
	})
	e.mu.Lock()
	e.transitionLocked([]int{2}, []int{1}, false)
	e.transitionLocked([]int{1}, []int{2}, false)
	e.mu.Unlock()
	tc.waitPosts(t, "program [1]", "preview [2]")
	tc.quiet(t, 400*time.Millisecond)
}

// 200 cambios al azar (varias o una cámara por bus, de 1 a 8) con un servidor lento: TallyComm termina
// con lo mismo que la switcher, y nunca con más pedidos que cambios.
func TestTallyCoalesceRandom(t *testing.T) {
	for seed := int64(1); seed <= 4; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			tc := newFakeTallyComm(t)
			tc.delay = 15 * time.Millisecond
			e := newTestEngine(t, tc.URL)
			r := rand.New(rand.NewSource(seed))
			for i := 0; i < 200; i++ {
				single := r.Intn(2) == 0
				pgm, pvw := []int{}, []int{}
				for cam := 1; cam <= 8; cam++ {
					switch r.Intn(5) {
					case 0:
						if !single || len(pgm) == 0 {
							pgm = append(pgm, cam)
						}
					case 1:
						if !single || len(pvw) == 0 {
							pvw = append(pvw, cam)
						}
					}
				}
				e.mu.Lock()
				e.transitionLocked(pgm, pvw, single)
				e.mu.Unlock()
				time.Sleep(time.Duration(r.Intn(8)) * time.Millisecond)
			}
			waitFor(t, "la fila vacía", func() bool { return e.tq.empty() })
			time.Sleep(100 * time.Millisecond) // el último en camino
			e.mu.Lock()
			want := busState{pgm: e.onAirPgm, pvw: e.onAirPvw}
			e.mu.Unlock()
			if st := tc.serverState(); !sameCams(st.pgm, want.pgm) || !sameCams(st.pvw, want.pvw) {
				t.Fatalf("TallyComm quedó en %v, la switcher en %v", st, want)
			}
			t.Logf("%d pedidos para 200 cambios", len(tc.got()))
		})
	}
}
