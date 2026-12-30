// marcas: un equipo de mentira de cada marca en 127.0.0.1, en su puerto de fábrica, y un TallyComm de mentira en
// 127.0.0.1:4788 que anota lo que recibe. Para recorrer las marcas desde la ventana de la app sin tener los equipos:
//
//	marcas -marca vmix [-cada 3s]
//
// «Iniciar IFB» recibe siempre la respuesta de un plan sin IFB: sirve para ver ese aviso con el tally andando.
//
// Va de a una: Roland y TriCaster usan los dos el puerto 80.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

// Los cortes: program y preview, contados desde 1.
var cuts = [][2]int{{1, 2}, {2, 3}, {3, 1}}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	brand := flag.String("marca", "obs", "obs, vmix, atem, tricaster, roland, rgblink o avmatrix")
	every := flag.Duration("cada", 3*time.Second, "cada cuánto cambia la toma")
	pass := flag.String("clave", "", "OBS: la contraseña que pide")
	flag.Parse()

	// El IFB, como lo contesta TallyComm a un evento cuyo plan no lo incluye.
	http.HandleFunc("/api/ifb/bridge-token", func(w http.ResponseWriter, r *http.Request) {
		log.Print("TallyComm recibió: pedido del IFB (plan sin IFB)")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		fmt.Fprint(w, `{"error":"IFB y retorno de programa no están incluidos en el plan de este evento.","reason":"PLAN_NO_IFB","plan":"free"}`)
	})
	http.HandleFunc("/api/tally", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		log.Printf("TallyComm recibió: %s", b)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	})
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:4788", nil)) }()

	var cut func(pgm, pvw int)
	switch *brand {
	case "obs":
		sim.UsePort(4455)
		o, err := sim.NewOBS()
		must(err)
		o.Password = *pass
		cut = func(p, v int) { o.SetProgram(o.Scenes[p-1]); o.SetPreview(o.Scenes[v-1]) }
	case "vmix":
		sim.UsePort(8099)
		x, err := sim.NewVmix()
		must(err)
		cut = func(p, v int) {
			t := []byte("0000")
			t[p-1], t[v-1] = '1', '2'
			x.SetTally(string(t))
		}
	case "atem":
		sim.UsePort(9910)
		a, err := sim.NewAtem()
		must(err)
		cut = a.Cut
	case "tricaster":
		sim.UsePort(80)
		t, err := sim.NewTricaster(8)
		must(err)
		cut = func(p, v int) { t.SetTally([]int{p}, []int{v}) }
	case "roland":
		sim.UsePort(80)
		r, err := sim.NewRoland(8)
		must(err)
		cut = func(p, v int) {
			for i := 1; i <= 8; i++ {
				s := "unselected"
				if i == p {
					s = "onair"
				} else if i == v {
					s = "selected"
				}
				r.Set(i, s)
			}
		}
	case "rgblink":
		sim.UsePort(1000)
		r, err := sim.NewRGBlink()
		must(err)
		cut = r.SetTally
	case "avmatrix":
		sim.UsePort(19523)
		a, err := sim.NewAVMatrix(19522)
		must(err)
		cut = func(p, v int) { a.SetPgm(byte(p)); a.SetPvw(byte(v)) }
	default:
		log.Fatalf("no conozco la marca %q", *brand)
	}
	log.Printf("%s de mentira lista; TallyComm de mentira en 127.0.0.1:4788", *brand)
	for i := 0; ; i++ {
		c := cuts[i%len(cuts)]
		cut(c[0], c[1])
		log.Printf("%s: PGM %d, PVW %d", *brand, c[0], c[1])
		time.Sleep(*every)
	}
}
