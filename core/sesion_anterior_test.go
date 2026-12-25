package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// El aviso «Sesión anterior disponible» sale solo cuando la ventana ofrece retomarla: con un switcher guardado que
// alguna vez conectó (tiene una dirección en el historial). Con un switcher elegido que nunca conectó, la ventana no
// muestra «Última sesión», y el aviso anunciaba un botón que no estaba (25 dic 2026).
func TestAvisoDeSesionAnterior(t *testing.T) {
	abrir := func(historial string) bool {
		path := filepath.Join(t.TempDir(), "tallybridge-config.json")
		cfg := `{"config":{"switcher":"osee","oseeHost":"127.0.0.1","tallyUrl":"http://127.0.0.1:1","tallyRoom":"PRUEBA","tallyApiKey":"tk"},"mapping":{},"history":` + historial + `}`
		if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
		e := New(path, "test")
		defer e.Shutdown("test")
		for {
			b := e.NextEvent(50 * time.Millisecond)
			if b == nil {
				return false
			}
			if strings.Contains(string(b), "logPrevSession") {
				return true
			}
		}
	}
	if !abrir(`{"osee":["127.0.0.1"]}`) {
		t.Error("con un switcher que ya conectó, falta el aviso de sesión anterior")
	}
	if abrir(`{}`) {
		t.Error("con un switcher que nunca conectó, el aviso anuncia una sesión que la ventana no ofrece")
	}
}
