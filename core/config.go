package core

// Configuración guardada. Es el mismo archivo que usa la 1.5.x
// (~/.tallybridge/tallybridge-config.json en la Mac, %APPDATA%\.tallybridge\ en Windows), con las mismas
// claves: la 2.0 toma la configuración de la 1.5 sin pasos, y se puede volver a la 1.5 sin perder nada.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Máximo número de cámara que acepta TallyComm (CFG.CAM_MAX del servidor). Una cámara mayor hace que
// TallyComm rechace el pedido entero, así que no se mapea ni se envía.
const MaxCam = 12

// Hasta qué cámara se asigna sola al conectar. De la 9 en adelante se elige a mano: en un switcher de 8, lo que sigue son las
// imágenes fijas y el color, no cámaras.
const AutoCam = 8

// Cuántas direcciones que conectaron se recuerdan por switcher (la más nueva primero).
const historyMax = 6

// Las ocho marcas, en el orden de la 1.5.
var Switchers = []string{"obs", "vmix", "atem", "tricaster", "roland", "osee", "rgblink", "avmatrix"}

func validSwitcher(s string) bool {
	for _, x := range Switchers {
		if x == s {
			return true
		}
	}
	return false
}

// flexInt acepta un número o un texto con un número: la 1.5 guardaba lo que venía del formulario.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	var n float64
	if err := json.Unmarshal(b, &n); err == nil {
		*f = flexInt(int(n))
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		v, _ := strconv.Atoi(strings.TrimSpace(s)) // como parseInt: lo que no es número queda en 0
		*f = flexInt(v)
		return nil
	}
	*f = 0
	return nil
}

// Config: cada campo con el nombre de la 1.5.
type Config struct {
	Switcher        string  `json:"switcher"`
	ObsHost         string  `json:"obsHost"`
	ObsPort         flexInt `json:"obsPort"`
	ObsPassword     string  `json:"obsPassword"`
	RgblinkHost     string  `json:"rgblinkHost"`
	RgblinkPort     flexInt `json:"rgblinkPort"`
	AtemHost        string  `json:"atemHost"`
	VmixHost        string  `json:"vmixHost"`
	VmixPort        flexInt `json:"vmixPort"`
	OseeHost        string  `json:"oseeHost"`
	RolandHost      string  `json:"rolandHost"`
	RolandPort      flexInt `json:"rolandPort"`
	RolandInputs    flexInt `json:"rolandInputs"`
	TricasterHost   string  `json:"tricasterHost"`
	TricasterPort   flexInt `json:"tricasterPort"`
	TricasterInputs flexInt `json:"tricasterInputs"`
	AvmatrixHost    string  `json:"avmatrixHost"`
	AvmatrixInputs  flexInt `json:"avmatrixInputs"`
	TallyURL        string  `json:"tallyUrl"`
	TallyRoom       string  `json:"tallyRoom"`
	TallyAPIKey     string  `json:"tallyApiKey"`
	// El IFB tiene sus propias credenciales, aparte de la switcher: se puede mandar el Program-Minus sin
	// tener una switcher conectada.
	IfbRoom   string `json:"ifbRoom"`
	IfbAPIKey string `json:"ifbApiKey"`
}

// DefaultConfig: los valores de fábrica de la 1.5 (bridge.js, state.config).
func DefaultConfig() Config {
	return Config{
		Switcher:        "obs",
		ObsHost:         "127.0.0.1",
		ObsPort:         4455,
		RgblinkHost:     "192.168.0.99",
		RgblinkPort:     1000,
		AtemHost:        "192.168.10.240",
		VmixHost:        "127.0.0.1",
		VmixPort:        8099,
		OseeHost:        "192.168.1.100",
		RolandHost:      "192.168.0.1",
		RolandPort:      80,
		RolandInputs:    8,
		TricasterHost:   "192.168.1.10",
		TricasterPort:   80,
		TricasterInputs: 8,
		AvmatrixHost:    "192.168.1.110",
		AvmatrixInputs:  4,
		TallyURL:        "https://tallycomm.com",
	}
}

// withDefaults aplica lo que hacía /api/connect: un campo vacío o en 0 toma el valor de fábrica
// (`x || defecto`, `parseInt(x) || defecto`). Las credenciales del IFB no se tocan.
func (c Config) withDefaults() Config {
	d := DefaultConfig()
	str := func(v *string, def string) {
		if *v == "" {
			*v = def
		}
	}
	num := func(v *flexInt, def flexInt) {
		if *v == 0 {
			*v = def
		}
	}
	str(&c.Switcher, d.Switcher)
	str(&c.ObsHost, d.ObsHost)
	num(&c.ObsPort, d.ObsPort)
	str(&c.RgblinkHost, d.RgblinkHost)
	num(&c.RgblinkPort, d.RgblinkPort)
	str(&c.AtemHost, d.AtemHost)
	str(&c.VmixHost, d.VmixHost)
	num(&c.VmixPort, d.VmixPort)
	str(&c.OseeHost, d.OseeHost)
	str(&c.RolandHost, d.RolandHost)
	num(&c.RolandPort, d.RolandPort)
	num(&c.RolandInputs, d.RolandInputs)
	str(&c.TricasterHost, d.TricasterHost)
	num(&c.TricasterPort, d.TricasterPort)
	num(&c.TricasterInputs, d.TricasterInputs)
	str(&c.AvmatrixHost, d.AvmatrixHost)
	num(&c.AvmatrixInputs, d.AvmatrixInputs)
	str(&c.TallyURL, d.TallyURL)
	return c
}

// hostField: qué campo guarda la dirección de cada switcher (HOST_FIELD de la 1.5).
func (c *Config) hostField(sw string) *string {
	switch sw {
	case "obs":
		return &c.ObsHost
	case "vmix":
		return &c.VmixHost
	case "atem":
		return &c.AtemHost
	case "rgblink":
		return &c.RgblinkHost
	case "osee":
		return &c.OseeHost
	case "roland":
		return &c.RolandHost
	case "tricaster":
		return &c.TricasterHost
	case "avmatrix":
		return &c.AvmatrixHost
	}
	return nil
}

// portField: las marcas cuyo puerto se puede elegir al probar (el resto usa un puerto fijo).
func (c *Config) portField(sw string) *flexInt {
	switch sw {
	case "obs":
		return &c.ObsPort
	case "vmix":
		return &c.VmixPort
	case "rgblink":
		return &c.RgblinkPort
	case "roland":
		return &c.RolandPort
	case "tricaster":
		return &c.TricasterPort
	}
	return nil
}

// saved: el archivo completo.
type saved struct {
	Config  Config              `json:"config"`
	Mapping map[string]int      `json:"mapping"`
	History map[string][]string `json:"history"`
	// Nuevo en la 2.0 (CFG-03): lo que el archivo trae y este motor no usa se devuelve tal cual al
	// guardar, como hace la 1.5 con Object.assign (la opción escondida logCommands, o lo que escriba una
	// versión más nueva). extra: claves de arriba fuera de config, mapping y history; extraConfig: claves
	// de config que no son campos de Config.
	extra, extraConfig map[string]json.RawMessage
}

// configKeys: las claves de Config, en minúsculas (encoding/json las empareja sin distinguir mayúsculas).
var configKeys = func() map[string]bool {
	var m map[string]json.RawMessage
	b, _ := json.Marshal(Config{})
	_ = json.Unmarshal(b, &m)
	out := map[string]bool{}
	for k := range m {
		out[strings.ToLower(k)] = true
	}
	return out
}()

// unknownKeys: las claves del objeto JSON b que no están en known (en minúsculas), con su valor.
// skip: claves que se descartan a propósito.
func unknownKeys(b []byte, known map[string]bool, skip ...string) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	var out map[string]json.RawMessage
	for k, v := range m {
		lk := strings.ToLower(k)
		if known[lk] || slices.Contains(skip, lk) {
			continue
		}
		if out == nil {
			out = map[string]json.RawMessage{}
		}
		out[k] = v
	}
	return out
}

// withExtras agrega a un objeto JSON compacto las claves de extra, en orden alfabético.
func withExtras(obj []byte, extra map[string]json.RawMessage) []byte {
	if len(extra) == 0 || len(obj) < 2 || obj[len(obj)-1] != '}' {
		return obj
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := append([]byte(nil), obj[:len(obj)-1]...)
	empty := len(bytes.TrimSpace(out)) == 1 // «{»
	for _, k := range keys {
		v := extra[k]
		if !json.Valid(v) {
			continue
		}
		kb, _ := json.Marshal(k)
		if !empty {
			out = append(out, ',')
		}
		empty = false
		out = append(out, kb...)
		out = append(out, ':')
		out = append(out, v...)
	}
	return append(out, '}')
}

// ConfigPath: dónde vive el archivo de la 1.5 empaquetada (Electron): $APPDATA o $HOME, más .tallybridge.
func ConfigPath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	return filepath.Join(base, ".tallybridge", "tallybridge-config.json")
}

// loadSaved lee el archivo. Si no existe devuelve los valores de fábrica sin error.
func loadSaved(path string) (saved, error) {
	s := saved{Config: DefaultConfig(), Mapping: map[string]int{}, History: map[string][]string{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var raw struct {
		Config  json.RawMessage     `json:"config"`
		Mapping map[string]flexInt  `json:"mapping"`
		History map[string][]string `json:"history"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return s, err
	}
	s.extra = unknownKeys(b, map[string]bool{"config": true, "mapping": true, "history": true})
	// Object.assign: lo que trae el archivo pisa los valores de fábrica; lo que falta los conserva.
	if len(raw.Config) > 0 {
		if err := json.Unmarshal(raw.Config, &s.Config); err != nil {
			return s, err
		}
		// ifbUrl se descarta como en la 1.5 (loadSaved de bridge.js): una vista previa vieja la
		// guardaba, y era un segundo destino arbitrario para la clave del evento.
		s.extraConfig = unknownKeys(raw.Config, configKeys, "ifburl")
	}
	for k, v := range raw.Mapping {
		s.Mapping[k] = int(v)
	}
	for k, v := range raw.History {
		s.History[k] = v
	}
	// La contraseña de OBS nunca se guarda (la 1.5 la escribe vacía); si un archivo viejo la trae, se
	// usa en memoria y se borra al guardar.
	return s, nil
}

// save escribe el archivo con permisos 0600 (lleva la clave del evento). La contraseña de OBS se
// guarda vacía, como en la 1.5. Se escribe en un temporal y se renombra: si la app se cierra a mitad
// de camino, el archivo anterior queda entero.
func (s saved) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	out := s
	out.Config.ObsPassword = ""
	if out.Mapping == nil {
		out.Mapping = map[string]int{}
	}
	if out.History == nil {
		out.History = map[string][]string{}
	}
	cfg, err := json.Marshal(out.Config)
	if err != nil {
		return err
	}
	top, err := json.Marshal(struct {
		Config  json.RawMessage     `json:"config"`
		Mapping map[string]int      `json:"mapping"`
		History map[string][]string `json:"history"`
	}{withExtras(cfg, s.extraConfig), out.Mapping, out.History})
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, withExtras(top, s.extra), "", "  "); err != nil {
		return err
	}
	b := buf.Bytes()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	_ = os.Chmod(path, 0o600) // versiones viejas lo escribían 0644
	return nil
}

// isByteStringSafe: una cabecera HTTP solo admite caracteres 0-255. La 1.5 lo comprueba porque una
// vez pegaron una línea del registro («…», «✗») en el campo de la clave y el envío fallaba con un
// error ilegible.
func isByteStringSafe(s string) bool {
	for _, r := range s {
		if r > 255 {
			return false
		}
	}
	return true
}
