package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/noctavoxfilms/tallybridge/core"
)

// Cada pedido recibe su respuesta con el mismo id, aunque haya líneas inválidas o métodos que no existen.
func TestProtocolo(t *testing.T) {
	e := core.New(filepath.Join(t.TempDir(), "c.json"), "prueba")
	var buf bytes.Buffer
	out := &writer{enc: json.NewEncoder(&buf)}
	run(e, strings.NewReader("{\"id\":1,\"method\":\"status\"}\r\nno es json\n\n{\"id\":2,\"method\":\"nada\"}\n{\"id\":3,\"method\":\"catalog\"}\n"), out)

	got := map[int64]response{}
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var r response
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("respuesta que no es JSON: %q", l)
		}
		got[r.ID] = r
	}
	if !got[1].OK || got[1].Result == nil {
		t.Fatalf("status: %+v", got[1])
	}
	if got[0].OK || !strings.Contains(got[0].Error, "pedido inválido") {
		t.Fatalf("línea inválida: %+v", got[0])
	}
	if got[2].OK || got[2].Error == "" {
		t.Fatalf("método desconocido: %+v", got[2])
	}
	if !got[3].OK {
		t.Fatalf("catalog: %+v", got[3])
	}
}
