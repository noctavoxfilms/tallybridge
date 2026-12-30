package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSayNetErr(t *testing.T) {
	addr := &net.TCPAddr{IP: net.IPv4(192, 168, 1, 5), Port: 9910}
	dial := func(e error) error { return &net.OpError{Op: "dial", Net: "tcp", Addr: addr, Err: e} }
	sys := func(e syscall.Errno) error { return dial(os.NewSyscallError("connect", e)) }
	_, real := net.DialTimeout("tcp", "127.0.0.1:1", time.Second)
	_, viaHTTP := http.Get("http://127.0.0.1:1/v1/version")
	_, dns := net.DefaultResolver.LookupHost(context.Background(), "no-existe.invalid")
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"de verdad":   {real, "La dirección 127.0.0.1:1 rechazó la conexión. "},
		"con marca":   {fmt.Errorf("TriCaster: %w", viaHTTP), "TriCaster: La dirección 127.0.0.1:1 rechazó la conexión. "},
		"no se llega": {sys(syscall.EHOSTUNREACH), "No se llega a 192.168.1.5:9910. "},
		"apagada":     {sys(syscall.EHOSTDOWN), "No se llega a 192.168.1.5:9910. "},
		"sin red":     {sys(syscall.ENETUNREACH), "Esta computadora no tiene red para llegar a 192.168.1.5:9910. "},
		"no contesta": {dial(os.ErrDeadlineExceeded), "La dirección 192.168.1.5:9910 no contestó. "},
		"sin nombre":  {&net.OpError{Op: "dial", Net: "tcp", Err: dns}, "No se encontró no-existe.invalid en la red. "},
	} {
		got := sayNetErr(c.err)
		if !strings.HasPrefix(got.Error(), c.want) || strings.Contains(got.Error(), "dial") {
			t.Errorf("%s: %q", name, got)
		}
		if !errors.Is(got, c.err) {
			t.Errorf("%s: perdió la causa", name)
		}
	}
	for _, e := range []error{nil, errors.New("Contraseña de OBS incorrecta")} {
		if sayNetErr(e) != e {
			t.Errorf("tocó %v", e)
		}
	}
}
