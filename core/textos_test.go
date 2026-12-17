package core

// Ningún texto del motor que ve el operador queda sin traducir (I18N-06, C1-20). La app muestra las
// líneas del registro por su clave del catálogo, y los errores (de una llamada o el «error» del estado)
// buscando la clave cuyo texto en español es ese, con {nombre} en lo que cambia. Esta prueba lee el
// código del motor y falla si:
//   - una línea del registro (e.log / Sink.Log) no tiene clave, o su clave no está en los dos idiomas;
//   - un texto de error (errors.New, fmt.Errorf, obsVmixErr, httpSwitcherErr, ProbeResult.Error, el
//     error de tb_call) no coincide con ningún texto en español del catálogo. Lo que el código arma
//     (%s, %d, %v, %w…, o un valor sumado) coincide con un {nombre} del catálogo.
// Los textos que no llegan al operador, o que no tienen nada que traducir, van en sinTraducir, cada uno
// con el motivo.

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// Lo que el código arma se escribe «{}».
var sinTraducir = map[string]string{
	// Llamadas que solo hace la app; si llegan, es un error de programación de la app.
	"método desconocido: {}": "nombre de método mal escrito en la app",
	// Códigos y nombres técnicos: iguales en los dos idiomas.
	"HTTP {}": "código HTTP, igual en inglés",
	"timeout": "palabra técnica: se muestra dentro de otro texto que sí se traduce (logTricasterFail)",
}

// pieza: un pedazo de texto fijo o algo que arma el código.
type pieza struct {
	lit  string
	wild bool
}

func piezasTexto(ps []pieza) string {
	var b strings.Builder
	for _, p := range ps {
		if p.wild {
			b.WriteString("{}")
		} else {
			b.WriteString(p.lit)
		}
	}
	return b.String()
}

func tieneLetras(ps []pieza) bool {
	for _, p := range ps {
		if !p.wild && strings.IndexFunc(p.lit, unicode.IsLetter) >= 0 {
			return true
		}
	}
	return false
}

// piezasFormato: un formato de fmt. %% es «%»; cualquier otro verbo es algo que arma el código.
func piezasFormato(f string) []pieza {
	var out []pieza
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			out = append(out, pieza{lit: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(f); i++ {
		if f[i] != '%' {
			lit.WriteByte(f[i])
			continue
		}
		if i+1 < len(f) && f[i+1] == '%' {
			lit.WriteByte('%')
			i++
			continue
		}
		i++
		for i < len(f) && strings.ContainsRune("+-# 0123456789.*[]", rune(f[i])) {
			i++
		}
		flush()
		out = append(out, pieza{wild: true})
	}
	flush()
	return out
}

func esLlamada(e ast.Expr, pkg, fn string) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != fn {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// piezasDe: el texto de una expresión: literales, sumas, fmt.Sprintf y fmt.Sprint.
func piezasDe(e ast.Expr) []pieza {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return piezasDe(x.X)
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			if err == nil {
				return []pieza{{lit: s}}
			}
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return append(piezasDe(x.X), piezasDe(x.Y)...)
		}
	case *ast.CallExpr:
		if esLlamada(x, "fmt", "Sprintf") && len(x.Args) > 0 {
			if l, ok := x.Args[0].(*ast.BasicLit); ok && l.Kind == token.STRING {
				s, _ := strconv.Unquote(l.Value)
				return piezasFormato(s)
			}
		}
		if esLlamada(x, "fmt", "Sprint") {
			var out []pieza
			for _, a := range x.Args {
				out = append(out, piezasDe(a)...)
			}
			return out
		}
	}
	return []pieza{{wild: true}}
}

type textoMotor struct {
	pos  string
	tipo string // "error", "registro sin clave", "clave", "clave no literal", "clave escrita"
	ps   []pieza
	key  string
	keys int // "clave no literal": cuántas claves escritas hay en la misma función
}

// pareceClave: un texto con forma de clave del catálogo del motor.
var pareceClave = regexp.MustCompile(`^(log|ifbErr)[A-Z][A-Za-z0-9]*$`)

// clavesEscritas: los textos con forma de clave dentro de n.
func clavesEscritas(n ast.Node) []*ast.BasicLit {
	var out []*ast.BasicLit
	ast.Inspect(n, func(n ast.Node) bool {
		if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
			if s, err := strconv.Unquote(l.Value); err == nil && pareceClave.MatchString(s) {
				out = append(out, l)
			}
		}
		return true
	})
	return out
}

// textosMotor recorre un archivo y junta lo que puede llegar al operador.
func textosMotor(fset *token.FileSet, f *ast.File) []textoMotor {
	var out []textoMotor
	add := func(n ast.Node, tipo string, ps []pieza, key string) {
		out = append(out, textoMotor{pos: fset.Position(n.Pos()).String(), tipo: tipo, ps: ps, key: key})
	}
	// Cada clave escrita en el código tiene que estar en el catálogo, se use como se use.
	for _, l := range clavesEscritas(f) {
		k, _ := strconv.Unquote(l.Value)
		add(l, "clave escrita", nil, k)
	}
	// Las claves escritas de la función, para las líneas que eligen la clave en una variable.
	clavesFunc := 0
	tipoDe := func(e ast.Expr) string {
		if u, ok := e.(*ast.UnaryExpr); ok {
			e = u.X
		}
		if s, ok := e.(*ast.StarExpr); ok {
			e = s.X
		}
		if id, ok := e.(*ast.Ident); ok {
			return id.Name
		}
		return ""
	}
	inspect := func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			// El texto de un tipo de error: func (e *x) Error() string { return … }.
			if x.Recv != nil && x.Name.Name == "Error" && x.Body != nil {
				for _, st := range x.Body.List {
					if r, ok := st.(*ast.ReturnStmt); ok && len(r.Results) == 1 {
						add(r, "error", piezasDe(r.Results[0]), "")
					}
				}
			}
		case *ast.CallExpr:
			// La respuesta de error de tb_call: copyOut([]byte(texto), …).
			if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "copyOut" && len(x.Args) > 0 {
				if c, ok := x.Args[0].(*ast.CallExpr); ok && len(c.Args) == 1 {
					if _, ok := c.Fun.(*ast.ArrayType); ok {
						add(x, "error", piezasDe(c.Args[0]), "")
					}
				}
			}
			switch {
			case esLlamada(x, "errors", "New") && len(x.Args) == 1:
				add(x, "error", piezasDe(x.Args[0]), "")
			case esLlamada(x, "fmt", "Errorf") && len(x.Args) > 0:
				if l, ok := x.Args[0].(*ast.BasicLit); ok && l.Kind == token.STRING {
					s, _ := strconv.Unquote(l.Value)
					add(x, "error", piezasFormato(s), "")
				}
			default:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "log" && sel.Sel.Name != "Log") || len(x.Args) != 4 {
					break
				}
				l, ok := x.Args[2].(*ast.BasicLit)
				if !ok || l.Kind != token.STRING {
					add(x, "clave no literal", piezasDe(x.Args[0]), "")
					out[len(out)-1].keys = clavesFunc
					break
				}
				key, _ := strconv.Unquote(l.Value)
				if key == "" {
					add(x, "registro sin clave", piezasDe(x.Args[0]), "")
				} else {
					add(x, "clave", piezasDe(x.Args[0]), key)
				}
			}
		case *ast.CompositeLit:
			switch tipoDe(x.Type) {
			case "obsVmixErr", "httpSwitcherErr", "panicError":
				for i, el := range x.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "msg" {
							add(x, "error", piezasDe(kv.Value), "")
						}
					} else if i == 0 {
						add(x, "error", piezasDe(el), "")
					}
				}
			case "ProbeResult":
				for _, el := range x.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Error" {
							add(x, "error", piezasDe(kv.Value), "")
						}
					}
				}
			}
		}
		return true
	}
	for _, d := range f.Decls {
		clavesFunc = len(clavesEscritas(d))
		ast.Inspect(d, inspect)
	}
	return out
}

// plantillasCatalogo: cada texto en español con letras fijas, como expresión regular ({x} = lo que sea).
func plantillasCatalogo(es map[string]string) map[string]*regexp.Regexp {
	ph := regexp.MustCompile(`\{[A-Za-z]+\}`)
	out := map[string]*regexp.Regexp{}
	for k, v := range es {
		fijo := ph.ReplaceAllString(v, "")
		if strings.IndexFunc(fijo, unicode.IsLetter) < 0 {
			continue // «{detail}» solo coincidiría con todo
		}
		var re strings.Builder
		re.WriteString(`(?s)^`)
		last := 0
		for _, m := range ph.FindAllStringIndex(v, -1) {
			re.WriteString(regexp.QuoteMeta(v[last:m[0]]))
			re.WriteString(`(.*)`)
			last = m[1]
		}
		re.WriteString(regexp.QuoteMeta(v[last:]) + `$`)
		out[k] = regexp.MustCompile(re.String())
	}
	return out
}

func leerCatalogo(t *testing.T) (es, en map[string]string) {
	t.Helper()
	var c map[string]map[string]string
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		t.Fatal(err)
	}
	return c["es"], c["en"]
}

func TestTextosDelMotorEnElCatalogo(t *testing.T) {
	es, en := leerCatalogo(t)
	if len(es) != len(en) {
		t.Errorf("el catálogo tiene %d claves en español y %d en inglés", len(es), len(en))
	}
	for k := range es {
		if _, ok := en[k]; !ok {
			t.Errorf("%s: falta en inglés", k)
		}
	}
	for k := range en {
		if _, ok := es[k]; !ok {
			t.Errorf("%s: falta en español", k)
		}
	}
	plantillas := plantillasCatalogo(es)

	var files []string
	for _, pat := range []string{"*.go", "capi/*.go"} {
		m, _ := filepath.Glob(pat)
		files = append(files, m...)
	}
	fset := token.NewFileSet()
	usados := map[string]bool{}
	revisados := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, tx := range textosMotor(fset, f) {
			revisados++
			texto := piezasTexto(tx.ps)
			if _, ok := sinTraducir[texto]; ok {
				usados[texto] = true
				continue
			}
			switch tx.tipo {
			case "clave", "clave escrita":
				if _, ok := es[tx.key]; !ok {
					t.Errorf("%s: la clave %s no está en el catálogo", tx.pos, tx.key)
				} else if _, ok := en[tx.key]; !ok {
					t.Errorf("%s: la clave %s no está en inglés", tx.pos, tx.key)
				}
			case "registro sin clave":
				t.Errorf("%s: línea del registro sin clave: %q", tx.pos, texto)
			case "clave no literal":
				// Sink.Log y los que eligen la clave en una variable: las claves que se escriben en el
				// código se revisan abajo, todas.
				if tieneLetras(tx.ps) && tx.keys == 0 {
					t.Errorf("%s: la clave de la línea %q no se puede revisar (no es un texto fijo)", tx.pos, texto)
				}
			case "error":
				if !tieneLetras(tx.ps) {
					continue // solo lo que arma el código: se traduce donde se arma
				}
				// Lo que arma el código no puede coincidir con un texto fijo del catálogo.
				muestra := strings.ReplaceAll(texto, "{}", "\x00")
				ok := false
				for _, re := range plantillas {
					if re.MatchString(muestra) {
						ok = true
						break
					}
				}
				if !ok {
					t.Errorf("%s: el error %q no está en el catálogo", tx.pos, texto)
				}
			}
		}
	}
	if revisados < 100 {
		t.Fatalf("solo se encontraron %d textos: la búsqueda no está leyendo el código", revisados)
	}
	for k := range sinTraducir {
		if !usados[k] {
			t.Errorf("sinTraducir tiene %q, que ya no está en el código: quitarlo", k)
		}
	}
}

// La prueba de arriba encuentra lo que tiene que encontrar.
func TestTextosDelMotorDetecta(t *testing.T) {
	src := `package core
import ("errors"; "fmt")
func f(e *Engine, s *Sink, err error) error {
	e.log("Algo pasó", "info", "", nil)
	s.Log(fmt.Sprintf("Conectado a %s", "x"), "info", "logConnected", nil)
	_ = errors.New("Switcher inválido")
	_ = &obsVmixErr{"Timeout al conectar a OBS (5s)", err}
	_ = ProbeResult{Error: "Falta " + "la IP"}
	return fmt.Errorf("Timeout al conectar a Osee GoStream (5s): %w", err)
}
func g(e *Engine, k string) { e.log("Otra cosa", "info", k, nil) }
func (x *miErr) Error() string { return "Falló " + x.s }`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tx := range textosMotor(fset, f) {
		got = append(got, tx.tipo+"|"+piezasTexto(tx.ps)+"|"+tx.key)
	}
	want := []string{
		"clave escrita||logConnected",
		"registro sin clave|Algo pasó|",
		"clave|Conectado a {}|logConnected",
		"error|Switcher inválido|",
		"error|Timeout al conectar a OBS (5s)|",
		"error|Falta la IP|",
		"error|Timeout al conectar a Osee GoStream (5s): {}|",
		"clave no literal|Otra cosa|", // y sin claves escritas en g: falla
		"error|Falló {}|",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("encontró:\n%s\nesperaba:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	es := map[string]string{"a": "Timeout al conectar a Osee GoStream (5s): {err}", "b": "{detail}"}
	p := plantillasCatalogo(es)
	if _, ok := p["b"]; ok {
		t.Fatal("un texto sin letras fijas no sirve de plantilla")
	}
	if !p["a"].MatchString("Timeout al conectar a Osee GoStream (5s): \x00") {
		t.Fatal("la plantilla no coincide")
	}
	if p["a"].MatchString("Timeout al conectar a vMix (5s): \x00") {
		t.Fatal("la plantilla coincide de más")
	}
}
