package core

// Catálogo de textos (español e inglés), uno solo para el motor y las apps de Mac y Windows. Las claves
// del registro son las de la 1.5.15 (el motor manda `key` y `params` en cada línea, y la app la arma en
// el idioma elegido); los textos nuevos de la 2.0 se agregan con su clave. core/i18n/revisar.py avisa si
// a una clave le falta un idioma o si el código usa una que no está.

import (
	_ "embed"
	"encoding/json"
)

//go:embed i18n/catalogo.json
var catalogJSON []byte

// Catalog devuelve el catálogo tal cual: {"es": {clave: texto}, "en": {clave: texto}}.
func Catalog() json.RawMessage { return json.RawMessage(catalogJSON) }
