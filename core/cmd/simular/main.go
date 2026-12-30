// simular: una Osee de mentira en 127.0.0.1:19010 que cambia de toma cada pocos segundos, y un
// TallyComm de mentira en 127.0.0.1:4788 que muestra cada envío. Sirve para mirar la app sin equipos:
//
//	go run ./cmd/simular            (en otra terminal)
//	TALLYBRIDGE_CONFIG=/ruta/prueba.json open -n mac/dist.noindex/TallyBridge.app
//
// con tallyUrl http://127.0.0.1:4788 y oseeHost 127.0.0.1 en ese archivo de prueba. Con -ifb <clave> también
// contesta los pedidos del IFB (ver sim/ifb.go), con tokens para `livekit-server --dev`.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/noctavoxfilms/tallybridge/core/sim"
)

func main() {
	every := flag.Duration("cada", 4*time.Second, "cada cuánto cambia la toma")
	stopAfter := flag.Duration("callar", 0, "deja de contestar después de este tiempo (0 = nunca), para ver el corte")
	ifbKey := flag.String("ifb", "", "clave del evento para el IFB de mentira (con un livekit-server --dev local); vacío = sin IFB")
	where := flag.String("osee", "127.0.0.1:19010", "dónde escucha la Osee de mentira (0.0.0.0:19010 para que la vea otro equipo)")
	name := flag.String("nombre", "GoStream_SIM", "cómo se llama la Osee de mentira")
	inputs := flag.String("entradas", "CAM 1,CAM 2,CAM 3,CAM 4,IN5,IN6,IN7,IN8", "los nombres de sus ocho entradas")
	first := flag.Int("desde", 0, "con qué toma empieza (0: la 1 al aire y la 2 en previa; 1: la 2 al aire y la 3 en previa)")
	flag.Parse()

	if *ifbKey != "" {
		f := sim.NewIFB(*ifbKey)
		f.Register(http.DefaultServeMux)
		log.Printf("IFB de mentira con LiveKit en %s (POST /sim/ifb para iniciar el evento)", f.LivekitURL)
	}

	http.HandleFunc("/api/tally", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		log.Printf("TallyComm recibió: %s", b)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	})
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:4788", nil)) }()

	o, err := sim.NewOseeAt(*where)
	if err != nil {
		log.Fatal(err)
	}
	o.Name = *name
	o.Short = map[int]string{3010: "STILL1", 3020: "STILL2", 5001: "COLOR"}
	for i, n := range strings.Split(*inputs, ",") {
		if i < 8 {
			o.Short[[]int{1, 2, 3, 4, 4001, 4002, 4003, 4004}[i]] = n
		}
	}
	log.Printf("Osee de mentira en %s; TallyComm de mentira en 127.0.0.1:4788", o.Addr)
	cuts := [][2][]int{{{1}, {2}}, {{2}, {3}}, {{3}, {4001}}, {{4001}, {1}}, {{1, 4002}, {2}}}
	start := time.Now()
	for i := *first; ; i++ {
		c := cuts[i%len(cuts)]
		o.SetTally(c[0], c[1])
		log.Printf("Osee: PGM %v, PVW %v (clientes: %d)", c[0], c[1], o.Clients())
		time.Sleep(*every)
		if *stopAfter > 0 && time.Since(start) > *stopAfter {
			log.Printf("Osee: deja de contestar")
			o.SetSilent(true)
			o.Drop()
			o.Close()
			select {}
		}
	}
}
