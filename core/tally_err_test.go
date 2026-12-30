package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// La franja «El tally no llega a TallyComm: …» dice la causa en palabras, sin el detalle técnico de Go.
func TestTallyErrorEnPalabras(t *testing.T) {
	_, noNet := http.Post("http://127.0.0.1:1/api/tally", "application/json", nil)
	_, noDNS := http.Post("http://no-existe.invalid/api/tally", "application/json", nil)
	tlsSrv := httptest.NewTLSServer(http.NotFoundHandler())
	defer tlsSrv.Close()
	_, badCert := http.Post(tlsSrv.URL, "application/json", nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, tlsSrv.URL, nil)
	_, slow := http.DefaultClient.Do(req)
	for name, c := range map[string]struct {
		got  error
		want string
	}{
		"rechazada":   {tallyNetErr(noNet), "no hay conexión"},
		"sin DNS":     {tallyNetErr(noDNS), "no hay conexión"},
		"certificado": {tallyNetErr(badCert), "conexión segura"},
		"lento":       {tallyNetErr(slow), "a tiempo"},
		"401":         {tallyHTTPErr(401), "clave de la switcher"},
		"402":         {tallyHTTPErr(402), "vencida"},
		"429":         {tallyHTTPErr(429), "esperar"},
		"503":         {tallyHTTPErr(503), "HTTP 503"},
	} {
		if s := c.got.Error(); !strings.Contains(s, c.want) || strings.Contains(s, "dial") || strings.Contains(s, "127.0.0.1") {
			t.Errorf("%s: %q, se esperaba «%s»", name, s, c.want)
		}
	}
}
