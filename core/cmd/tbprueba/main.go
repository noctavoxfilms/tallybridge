// tbprueba: el motor de la 2.0 en una consola, para probarlo en una computadora con equipos reales
// (sobre todo Windows, que todavía no tiene la app nativa). Busca switchers en la red y, con -osee,
// -atem, etc., se conecta y muestra el tally. Solo lee la switcher. El tally va a un TallyComm de
// mentira dentro del mismo programa (nunca a un evento real) y la configuración es temporal.
//
//	GOOS=windows GOARCH=amd64 go build -o tbprueba.exe ./cmd/tbprueba
//	tbprueba.exe -buscar
//	tbprueba.exe -osee 192.168.0.62 -segundos 60
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tb "github.com/noctavoxfilms/tallybridge/core"
)

func main() {
	buscar := flag.Bool("buscar", false, "buscar switchers en la red (todas las marcas)")
	osee := flag.String("osee", "", "IP de una Osee para conectarse")
	atem := flag.String("atem", "", "IP de un ATEM para conectarse")
	vmix := flag.String("vmix", "", "IP de vMix para conectarse")
	obs := flag.String("obs", "", "IP de OBS para conectarse (sin contraseña)")
	segundos := flag.Int("segundos", 45, "cuánto tiempo mostrar el tally antes de desconectar")
	flag.Parse()

	fmt.Printf("tbprueba: motor de TallyBridge 2.0 en %s/%s\n", runtime.GOOS, runtime.GOARCH)

	// TallyComm de mentira: muestra lo que el motor mandaría.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("no pude abrir el TallyComm de mentira:", err)
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tally", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		fmt.Printf("%s  TallyComm de mentira recibió: %s\n", time.Now().Format("15:04:05"), strings.TrimSpace(string(b)))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	})
	go http.Serve(ln, mux)
	falso := "http://" + ln.Addr().String()

	dir, _ := os.MkdirTemp("", "tbprueba-")
	defer os.RemoveAll(dir)
	e := tb.New(filepath.Join(dir, "config.json"), "prueba")
	defer e.Shutdown("quit")

	go func() { // eventos del motor: estado y registro
		for {
			b := e.NextEvent(time.Second)
			if b == nil {
				continue
			}
			var ev struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			}
			if json.Unmarshal(b, &ev) != nil {
				continue
			}
			switch ev.Type {
			case "log":
				var l struct{ Msg, Type string }
				json.Unmarshal(ev.Data, &l)
				fmt.Printf("%s  [%s] %s\n", time.Now().Format("15:04:05"), l.Type, l.Msg)
			case "status":
				var s struct {
					Connected, Connecting bool
					Device                *string
					Error                 *string
				}
				json.Unmarshal(ev.Data, &s)
				d, er := "", ""
				if s.Device != nil {
					d = " equipo=" + *s.Device
				}
				if s.Error != nil {
					er = " error=" + *s.Error
				}
				fmt.Printf("%s  estado: conectado=%v conectando=%v%s%s\n", time.Now().Format("15:04:05"), s.Connected, s.Connecting, d, er)
			}
		}
	}()

	if *buscar {
		fmt.Println("buscando switchers en la red…")
		r, err := e.Discover(nil)
		if err != nil {
			fmt.Println("error al buscar:", err)
		}
		fmt.Printf("redes %v, %d direcciones, %d ms, bloqueado=%v, notas=%v\n", r.Networks, r.Hosts, r.Ms, r.Blocked, r.Notes)
		for _, f := range r.Found {
			fmt.Printf("  encontrado: %-9s %s:%d %s\n", f.Switcher, f.Host, f.Port, f.Label)
		}
		if len(r.Found) == 0 {
			fmt.Println("  no encontró ninguna")
		}
	}

	c := tb.DefaultConfig()
	c.TallyURL, c.TallyRoom, c.TallyAPIKey = falso, "PRUEBA", "clave-de-prueba"
	switch {
	case *osee != "":
		c.Switcher, c.OseeHost = "osee", *osee
	case *atem != "":
		c.Switcher, c.AtemHost = "atem", *atem
	case *vmix != "":
		c.Switcher, c.VmixHost = "vmix", *vmix
	case *obs != "":
		c.Switcher, c.ObsHost = "obs", *obs
	default:
		return
	}
	fmt.Printf("conectando a %s…\n", c.Switcher)
	if err := e.Connect(c); err != nil {
		fmt.Println("no se pudo conectar:", err)
		time.Sleep(time.Second)
		return
	}
	fmt.Printf("conectado; mostrando el tally %d s (cambia de toma en la switcher)\n", *segundos)
	time.Sleep(time.Duration(*segundos) * time.Second)
	e.Disconnect()
	time.Sleep(1500 * time.Millisecond)
	fmt.Println("desconectado")
}
