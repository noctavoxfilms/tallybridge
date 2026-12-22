using System.Globalization;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace TallyBridge;

// Idioma de la app: español o inglés, como la 1.5. Los textos están en el catálogo del motor
// (core/i18n/catalogo.json), uno solo para el motor y las apps de Mac y Windows. Es la misma lógica que
// mac/Sources/TallyBridge/Lang.swift. El cambio es en vivo: la ventana se vuelve a armar.
public static class Idioma
{
    /// "es" o "en".
    public static string Codigo { get; private set; } = Inicial();

    public static event Action? Cambio;

    /// Ya llegó el catálogo del motor.
    public static bool Cargado => _es.Count > 0;

    private static Dictionary<string, string> _es = new();
    private static Dictionary<string, string> _en = new();
    private static Dictionary<string, string> _claveDeEspanol = new();
    /// Textos con valores («Error de OBS: {detail}»): para reconocer un error del motor que trae datos.
    private static List<(string clave, Regex re, string[] nombres)> _plantillas = new();

    private static string Inicial()
    {
        // El elegido antes; si no, el de Windows.
        var guardado = Ajustes.Leer("idioma");
        if (guardado is "es" or "en") return guardado;
        return CultureInfo.CurrentUICulture.TwoLetterISOLanguageName == "es" ? "es" : "en";
    }

    public static void Cargar(JsonNode? catalogo)
    {
        _es = Diccionario(catalogo?["es"]);
        _en = Diccionario(catalogo?["en"]);
        var inverso = new Dictionary<string, string>();
        foreach (var (k, v) in _es.OrderBy(p => p.Key, StringComparer.Ordinal))
            inverso.TryAdd(v, k);
        _claveDeEspanol = inverso;
        _plantillas = ArmarPlantillas(_es);
    }

    private static Dictionary<string, string> Diccionario(JsonNode? n)
    {
        var d = new Dictionary<string, string>();
        if (n is JsonObject o)
            foreach (var (k, v) in o)
                if (J.Str(v) is string s) d[k] = s;
        return d;
    }

    /// Cada texto con `{valor}` se vuelve una expresión; primero los de más texto fijo (los más precisos).
    /// Se saltean los que casi no tienen texto fijo («{detail}», «HTTP {status}»): reconocerían cualquier cosa.
    private static List<(string, Regex, string[])> ArmarPlantillas(Dictionary<string, string> es)
    {
        var marcador = new Regex(@"\{([A-Za-z0-9_]+)\}");
        var salida = new List<(string clave, Regex re, string[] nombres, int fijo)>();
        foreach (var (k, v) in es.OrderBy(p => p.Key, StringComparer.Ordinal))
        {
            var ms = marcador.Matches(v);
            if (ms.Count == 0) continue;
            var patron = "^";
            var nombres = new List<string>();
            int ultimo = 0, fijo = 0;
            foreach (Match m in ms)
            {
                var lit = v[ultimo..m.Index];
                fijo += lit.Length;
                patron += Regex.Escape(lit) + "(.+?)";
                nombres.Add(m.Groups[1].Value);
                ultimo = m.Index + m.Length;
            }
            var cola = v[ultimo..];
            fijo += cola.Length;
            patron += Regex.Escape(cola) + "$";
            if (fijo < 8) continue;
            salida.Add((k, new Regex(patron, RegexOptions.Singleline), nombres.ToArray(), fijo));
        }
        return salida.OrderByDescending(p => p.fijo).Select(p => (p.clave, p.re, p.nombres)).ToList();
    }

    /// La clave y los valores de un texto del motor que coincide con una plantilla del catálogo.
    public static (string clave, Dictionary<string, string> valores)? Coincidencia(string s)
    {
        foreach (var (clave, re, nombres) in _plantillas)
        {
            var m = re.Match(s);
            if (!m.Success) continue;
            var p = new Dictionary<string, string>();
            for (var i = 0; i < nombres.Length; i++) p[nombres[i]] = m.Groups[i + 1].Value;
            return (clave, p);
        }
        return null;
    }

    public static void Poner(string c)
    {
        var nuevo = c == "es" ? "es" : "en";
        if (nuevo == Codigo) return;
        Codigo = nuevo;
        Ajustes.Guardar("idioma", Codigo);
        Cambio?.Invoke();
    }

    /// Si el texto nombra la Mac, el catálogo trae otro para Windows con la misma clave y «.win».
    public static string? Texto(string clave)
    {
        var d = Codigo == "es" ? _es : _en;
        if (d.TryGetValue(clave + ".win", out var w)) return w;
        if (d.TryGetValue(clave, out var v)) return v;
        return _es.TryGetValue(clave, out var e) ? e : null;
    }

    public static string? ClaveDeEspanol(string s) => _claveDeEspanol.TryGetValue(s, out var k) ? k : null;
}

public static class L
{
    /// Texto del catálogo. `{nombre}` se reemplaza con el valor de ese nombre.
    public static string T(string clave, params (string nombre, object? valor)[] valores)
    {
        var s = Idioma.Texto(clave) ?? clave;
        foreach (var (n, v) in valores) s = s.Replace("{" + n + "}", J.Plano(v));
        return s;
    }

    public static string T(string clave, Dictionary<string, string> valores)
    {
        var s = Idioma.Texto(clave) ?? clave;
        foreach (var (n, v) in valores) s = s.Replace("{" + n + "}", v);
        return s;
    }

    /// Un texto que el motor manda en español sin clave (errores de conexión): se traduce si está en el
    /// catálogo; si no, queda como llegó.
    public static string Motor(string espanol, int nivel = 0)
    {
        if (Idioma.ClaveDeEspanol(espanol) is string k) return T(k);
        // Con valores adentro («Error de OBS: Tiempo agotado»): la plantilla, y sus valores también traducidos.
        if (nivel >= 2 || Idioma.Coincidencia(espanol) is not { } m) return espanol;
        var p = m.valores.ToDictionary(kv => kv.Key, kv => Motor(kv.Value, nivel + 1));
        return T(m.clave, p);
    }

    private static readonly Regex Sobrante = new(@"\{[A-Za-z]+\}");

    /// Una línea del registro en el idioma elegido. Si a la plantilla le falta un valor, se muestra el
    /// texto del motor (la 1.5 dejaba «{name}» escrito).
    public static string Registro(LineaRegistro e)
    {
        if (e.Clave is not string clave || Idioma.Texto(clave) is null) return e.Mensaje;
        var p = new Dictionary<string, string>(e.Valores);
        // Un modo que el catálogo no conoce se muestra con su número, no con la clave.
        if (clave == "logInputMode" && p.TryGetValue("n", out var n))
            p["mode"] = Idioma.Texto("oseeMode" + n) ?? n;
        // El motor nombra la marca por su clave («osee»): en pantalla va su nombre.
        if (p.TryGetValue("name", out var nombre) && Marca.De(nombre) is Marca m) p["name"] = m.Nombre;
        // Los errores que van adentro de una línea llegan del motor en español.
        foreach (var k in new[] { "error", "err", "detail", "reason" })
            if (p.TryGetValue(k, out var v)) p[k] = Motor(v);
        var s = T(clave, p);
        return Sobrante.IsMatch(s) ? e.Mensaje : s;
    }
}

/// Lectura de los JSON del motor sin reflexión (la app va compilada a código nativo).
public static class J
{
    public static string? Str(JsonNode? n) =>
        n is JsonValue v && v.TryGetValue<string>(out var s) ? s : null;

    public static bool Bool(JsonNode? n) =>
        n is JsonValue v && v.TryGetValue<bool>(out var b) && b;

    public static double? Num(JsonNode? n) =>
        n is JsonValue v && v.TryGetValue<double>(out var d) ? d : null;

    public static int? Int(JsonNode? n) => Num(n) is double d ? (int)d : null;

    public static List<int> Ints(JsonNode? n)
    {
        var l = new List<int>();
        if (n is JsonArray a)
            foreach (var x in a)
                if (Int(x) is int i) l.Add(i);
        return l;
    }

    public static List<string> Strs(JsonNode? n)
    {
        var l = new List<string>();
        if (n is JsonArray a)
            foreach (var x in a)
                if (Str(x) is string s) l.Add(s);
        return l;
    }

    /// Un valor como texto: 4 y no 4.0.
    public static string Plano(object? v) => v switch
    {
        null => "",
        string s => s,
        int i => i.ToString(CultureInfo.InvariantCulture),
        long l => l.ToString(CultureInfo.InvariantCulture),
        double d when d == Math.Round(d) && Math.Abs(d) < 1e15 => ((long)d).ToString(CultureInfo.InvariantCulture),
        double d => d.ToString(CultureInfo.InvariantCulture),
        bool b => b ? "true" : "false",
        JsonNode n => PlanoJson(n),
        _ => v.ToString() ?? "",
    };

    public static string PlanoJson(JsonNode? n)
    {
        if (n is null) return "";
        if (Str(n) is string s) return s;
        if (Num(n) is double d) return Plano(d);
        if (n is JsonValue v && v.TryGetValue<bool>(out var b)) return b ? "true" : "false";
        return n.ToJsonString();
    }
}

/// Lo poco que guarda la app de Windows además de la configuración del motor (el idioma), en
/// %LOCALAPPDATA%\TallyBridge\ajustes.txt, una línea «clave=valor» por ajuste.
public static class Ajustes
{
    /// Las pruebas lo cambian para no tocar los ajustes de nadie.
    public static string Archivo = Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "TallyBridge", "ajustes.txt");

    private static Dictionary<string, string> Todos()
    {
        var d = new Dictionary<string, string>();
        try
        {
            foreach (var linea in File.ReadAllLines(Archivo))
            {
                var i = linea.IndexOf('=');
                if (i > 0) d[linea[..i]] = linea[(i + 1)..];
            }
        }
        catch
        {
        }
        return d;
    }

    public static string? Leer(string clave) => Todos().TryGetValue(clave, out var v) ? v : null;

    public static void Guardar(string clave, string valor)
    {
        try
        {
            var d = Todos();
            d[clave] = valor;
            Directory.CreateDirectory(Path.GetDirectoryName(Archivo)!);
            File.WriteAllLines(Archivo, d.Select(p => p.Key + "=" + p.Value));
        }
        catch
        {
        }
    }
}
