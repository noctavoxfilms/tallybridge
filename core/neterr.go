package core

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"runtime"
	"strings"
	"syscall"
)

// netSayErr: un error de red dicho en palabras. Conserva la causa: errors.Is y errors.As siguen funcionando.
type netSayErr struct {
	msg string
	err error
}

func (e *netSayErr) Error() string { return e.msg }
func (e *netSayErr) Unwrap() error { return e.err }

// Los códigos de Windows (WSA…) no son los de syscall.E…, que ahí son inventados por Go.
func isErrno(err error, unix syscall.Errno, windows syscall.Errno) bool {
	var en syscall.Errno
	return errors.As(err, &en) && (en == unix || (runtime.GOOS == "windows" && en == windows))
}

// sayNetErr cambia el texto técnico de Go («dial tcp 192.168.1.5:9910: connect: connection refused») por uno para el
// operador, sin tocar lo que la marca le haya puesto delante («Roland: …»). Las apps reconocen estos textos para buscar
// la switcher solas y, en la Mac, para avisar del permiso de Red local («No se llega a …»): si cambian, cambiar
// PareceSinRespuesta (Puente.cs) y looksUnreachable / looksBlocked (Bridge.swift).
func sayNetErr(err error) error {
	var op *net.OpError
	if err == nil || !errors.As(err, &op) {
		return err
	}
	raw := op.Error()
	var ue *url.Error
	if errors.As(err, &ue) && strings.Contains(err.Error(), ue.Error()) {
		raw = ue.Error()
	}
	if !strings.Contains(err.Error(), raw) {
		return err
	}
	addr := ""
	if op.Addr != nil {
		addr = op.Addr.String()
	}
	var dns *net.DNSError
	var say error
	switch {
	case errors.As(err, &dns):
		say = fmt.Errorf("No se encontró %s en la red. Revisa la dirección.", dns.Name)
	case addr == "":
		return err
	case isErrno(err, syscall.ECONNREFUSED, 10061):
		say = fmt.Errorf("La dirección %s rechazó la conexión. Revisa el puerto y que el equipo o el programa esté abierto.", addr)
	case isErrno(err, syscall.EHOSTUNREACH, 10065), isErrno(err, syscall.EHOSTDOWN, 10064):
		say = fmt.Errorf("No se llega a %s. Revisa la dirección y que esté en la misma red que esta computadora.", addr)
	case isErrno(err, syscall.ENETUNREACH, 10051):
		say = fmt.Errorf("Esta computadora no tiene red para llegar a %s. Revisa el Wi-Fi o el cable.", addr)
	case isErrno(err, syscall.ETIMEDOUT, 10060) || op.Timeout():
		say = fmt.Errorf("La dirección %s no contestó. Revisa que sea la correcta y que el equipo esté encendido.", addr)
	default:
		return err
	}
	return &netSayErr{msg: strings.Replace(err.Error(), raw, say.Error(), 1), err: err}
}
