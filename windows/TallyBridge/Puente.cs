using System.ComponentModel;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace TallyBridge;

public sealed record EscenaItem(string Clave, string Nombre);

public sealed record LineaRegistro(string Mensaje, string Tipo, DateTime Fecha, string? Clave, Dictionary<string, string> Valores);

public sealed record Encontrada(Marca Marca, string Host, int? Puerto, string? Etiqueta, bool Contrasena, bool OtraRed)
{
    public string Id => $"{Marca.Id}|{Host}|{Puerto ?? 0}";
}

/// Resultado de PROBAR.
public sealed record ResultadoPrueba(bool Ok, string? Equipo, int Fuentes, string? Error, bool RedLocal);

/// Una marca de switcher, como `Brand` en la app de Mac.
public sealed class Marca
{
    public string Id { get; }
    public string Nombre { get; }

    private Marca(string id, string nombre)
    {
        Id = id;
        Nombre = nombre;
    }

    public static readonly Marca[] Todas =
    {
        new("obs", "OBS Studio"), new("vmix", "vMix"), new("atem", "Blackmagic ATEM"), new("tricaster", "TriCaster"),
        new("roland", "Roland"), new("osee", "Osee GoStream"), new("rgblink", "RGBlink mini"), new("avmatrix", "AVMatrix"),
    };

    public static Marca? De(string? id) => Todas.FirstOrDefault(m => m.Id == id);

    /// Prefijo de las claves de la guía en el catálogo (la 1.5 usa «rgb» para RGBlink).
    public string PrefijoClave => Id == "rgblink" ? "rgb" : Id;
    public int PasosGuia => Id is "obs" or "tricaster" ? 6 : 5;
    public string CampoHost => Id + "Host";
    public string? CampoPuerto => Id is "obs" or "vmix" or "rgblink" or "roland" or "tricaster" ? Id + "Port" : null;
    public string? CampoEntradas => Id is "roland" or "tricaster" or "avmatrix" ? Id + "Inputs" : null;

    public int[] OpcionesEntradas => Id switch
    {
        "avmatrix" => new[] { 4, 6, 8, 13 },
        "tricaster" => new[] { 4, 6, 8, 12, 16 },
        "roland" => new[] { 4, 6, 8, 12, 20 },
        _ => Array.Empty<int>(),
    };

    /// Los modelos de cada marca bajo su logo (como la 1.5).
    public string Modelos => Id switch
    {
        "obs" or "vmix" => L.T("ui.streamingSoftware"),
        "atem" => "Mini / SDI / TV Studio",
        "tricaster" => "TC1 / TC2 Elite / Mini",
        "roland" => "V-60HD / V-160HD / VR",
        "osee" => "GoStream Deck / Duet",
        "rgblink" => "mini / mini-pro",
        _ => "HVS / PVS / VS / MVS",
    };

    public string AyudaHost => L.T($"hint.{Id}.host");
    public string? AyudaPuerto => Id is "vmix" or "rgblink" or "roland" or "tricaster" ? L.T($"hint.{Id}.port") : null;
    public string? AyudaEntradas => CampoEntradas is null ? null : L.T($"hint.{Id}.inputs");
    public string AyudaMapa => L.T($"hint.{Id}.map");
}

public enum Aspecto { Pgm, Pvw, Libre, Nada }

/// Cómo está el motor, que en Windows es un programa aparte y puede terminar solo.
public enum Salud
{
    Bien,
    /// Se cerró solo: se abre otro, que apaga lo que quedó encendido y vuelve a conectar.
    Recuperando,
    /// Se cerró varias veces seguidas: hay motor y las cámaras se apagaron, pero no reconecta solo.
    Detenido,
    /// No se puede abrir: no hay tally, y alguna cámara puede seguir encendida en los teléfonos.
    SinMotor,
}

/// Estado de la app, tal como lo manda el motor (eventos status, scenes, log y tally), y las acciones
/// de la ventana. Es la misma lógica que mac/Sources/TallyBridge/Bridge.swift, más la recuperación del
/// motor si se cierra solo. No usa nada de WinUI: windows/pruebas/caida la prueba sin ventana.
public sealed class Puente
{
    private readonly Action<Action> _enCola;
    private Motor? _motor;

    public event Action? Cambio;

    /// enCola: pasa el trabajo al hilo de la ventana. Todo lo de esta clase corre en ese hilo.
    public Puente(Action<Action> enCola) => _enCola = enCola;

    // Lo que manda el motor en `status`.
    public bool Conectada, Conectando, Reconectando, EstadoCargado;
    public string? ErrorMotor, Equipo, VersionObs;
    public Marca MarcaActual = Marca.Todas[0];
    public List<int> CamsPgm = new(), CamsPvw = new();
    public List<string> EscenasPgm = new(), EscenasPvw = new();
    public string Version = "";
    public JsonObject Config = new();
    public Dictionary<string, List<string>> Historial = new();

    // `scenes`
    public List<EscenaItem> Escenas = new();
    public Dictionary<string, int> Mapeo = new();

    // `log` (hasta 500 líneas)
    public List<LineaRegistro> Registro = new();
    // `tally`: un envío que falla se ve (en la 1.5 solo quedaba en el registro).
    public string? FallaTally;
    public bool DestelloPgm, DestelloPvw;

    // Lo que hace la ventana
    public bool Probando;
    public ResultadoPrueba? Prueba;
    public bool Buscando, Busco;
    public Marca? MarcaBuscada;
    public List<Encontrada> Encontradas = new();
    public List<string> RedesBuscadas = new();
    public int MsBusqueda;
    public List<string> NotasBusqueda = new();
    public string? ErrorBusqueda;
    public bool Ocupado;
    public string? ErrorConexion;
    public DateTime? CortadaA;
    /// La contraseña de OBS: solo en memoria, como en la 1.5 (nunca va al archivo).
    public string ContrasenaObs = "";

    private void Avisar() => Cambio?.Invoke();

    public void LimpiarRegistro()
    {
        Registro.Clear();
        Avisar(); // el botón «Registro (n)» muestra la cuenta
    }

    // MARK: Arranque

    private string _versionApp = "";
    private bool _cerrado;

    /// Abre el motor y pide el catálogo y el estado. Si no se puede abrir queda en Salud.SinMotor.
    public async Task Empezar(string version)
    {
        _versionApp = version;
        Motor motor;
        try
        {
            motor = AbrirMotor();
        }
        catch (Exception ex)
        {
            TallyBridge.Prueba.Anotar("el motor no abre: " + ex.Message);
            _motor = null;
            ErrorAlAbrir = TextoDeSistema(ex);
            Salud = Salud.SinMotor;
            Avisar();
            return;
        }
        try { Idioma.Cargar(await motor.Llamar("catalog")); } catch (Exception ex) { TallyBridge.Prueba.Anotar("catálogo: " + ex.Message); }
        try
        {
            var st = await motor.Llamar("status");
            AplicarEstado(st);
            if (st?["scenes"] is JsonNode sc) AplicarEscenas(sc, st["mapping"]);
        }
        catch (Exception ex)
        {
            TallyBridge.Prueba.Anotar("estado: " + ex.Message);
        }
        // Como la 1.5: no conecta solo al abrir; ofrece la última sesión.
        AgregarLocal("ui.started", "info", ("v", version));
        Avisar();
    }

    private Motor AbrirMotor()
    {
        var motor = new Motor(Motor.Principal, "-version", _versionApp);
        _motor = motor;
        motor.Evento += ev => _enCola(() =>
        {
            if (motor == _motor) Manejar(ev); // lo que llegue tarde de un motor que ya no está no cuenta
        });
        motor.Cerrado += codigo => _enCola(() => AlCerrarse(motor, codigo));
        motor.Escuchar();
        TallyBridge.Prueba.Anotar($"motor abierto (proceso {motor.Pid})");
        return motor;
    }

    /// Al salir de la app: el motor apaga las cámaras que encendió y termina (ELE-13). Bloquea hasta 4 s.
    public void Cerrar()
    {
        if (_cerrado) return;
        _cerrado = true;
        if (_motor is null && _encendidas.Count > 0)
        {
            // Se sale justo cuando el motor se había caído: se abre otro solo para apagar lo que quedó.
            try { _ = AbrirMotor().Llamar("resume", ArgumentosRetomar(false)); }
            catch (Exception ex) { TallyBridge.Prueba.Anotar("al salir: " + ex.Message); }
        }
        _motor?.Dispose();
        _motor = null;
    }

    // MARK: El motor se cerró solo

    /// Cuántas caídas dentro de VentanaCaidas se aguantan: hasta la segunda se abre otro motor y reconecta;
    /// en la tercera se abre pero no reconecta (lo que lo tumba puede ser la switcher); en la cuarta se deja.
    private const int CaidasSinReconectar = 3, CaidasMaximas = 4;
    private const long VentanaCaidas = 120_000;
    private readonly List<long> _caidas = new();
    /// Lo que un motor que ya no está dejó encendido en TallyComm, hasta que otro lo apague.
    private readonly SortedSet<int> _encendidas = new();
    /// Estaba en operación cuando se cayó: el motor nuevo vuelve a conectar.
    private bool _operaba;

    public Salud Salud { get; private set; }
    /// Desde cuándo falla (para la franja).
    public DateTime? FallaMotorA { get; private set; }
    /// Por qué no abre (el texto de Windows), con Salud.SinMotor. Vacío si abre pero se vuelve a cerrar.
    public string ErrorAlAbrir { get; private set; } = "";
    /// Con SinMotor: nadie pudo apagar lo que quedó encendido en los teléfonos.
    public bool QuedoEncendida => _encendidas.Count > 0;
    /// El proceso del motor (para las pruebas).
    public int? PidMotor => _motor?.Pid;

    private void AlCerrarse(Motor motor, int? codigo)
    {
        if (motor != _motor || _cerrado) return;
        _motor = null;
        AnotarCaida();
        foreach (var c in CamsPgm.Concat(CamsPvw)) _encendidas.Add(c);
        if (Operando) _operaba = true;
        // Falla a oscuras: sin motor no se sabe qué está al aire, así que la ventana no muestra nada como al aire.
        Conectada = Conectando = Reconectando = false;
        ErrorMotor = null;
        FallaTally = null;
        CamsPgm = new();
        CamsPvw = new();
        EscenasPgm = new();
        EscenasPvw = new();
        FallaMotorA ??= DateTime.Now;
        if (_operaba) CortadaA ??= DateTime.Now;
        Salud = Salud.Recuperando;
        AgregarLocal("ui.engineCrashed", "error", ("code", codigo?.ToString() ?? "?"));
        _ = Recuperar();
    }

    /// Solo lo que dice Windows («El sistema no puede encontrar el archivo especificado»): el mensaje de .NET
    /// trae además las rutas completas y no entra en la franja.
    public static string TextoDeSistema(Exception ex) =>
        (ex is Win32Exception w ? new Win32Exception(w.NativeErrorCode).Message : ex.Message).Trim().TrimEnd('.');

    private void AnotarCaida()
    {
        var ahora = Environment.TickCount64;
        _caidas.RemoveAll(t => ahora - t > VentanaCaidas);
        _caidas.Add(ahora);
    }

    private async Task Recuperar()
    {
        ErrorAlAbrir = "";
        while (!_cerrado)
        {
            if (_caidas.Count >= CaidasMaximas)
            {
                Salud = Salud.SinMotor;
                AgregarLocal("ui.engineGaveUp", "error");
                return;
            }
            // La primera vez, enseguida: cada segundo es tally que falta.
            if (_caidas.Count > 1) await Task.Delay(1000);
            if (_cerrado) return;
            Motor motor;
            try
            {
                motor = AbrirMotor();
            }
            catch (Exception ex)
            {
                TallyBridge.Prueba.Anotar("el motor no abre: " + ex.Message);
                ErrorAlAbrir = TextoDeSistema(ex);
                _motor = null;
                AnotarCaida();
                continue;
            }
            await Retomar(motor);
            return;
        }
    }

    private JsonObject ArgumentosRetomar(bool conectar)
    {
        // La configuración en uso, no solo la guardada. El estado no trae la contraseña de OBS: la que se
        // escribió en la ventana está en memoria.
        var c = (JsonObject)Config.DeepClone();
        c.Remove("obsPassword");
        if (ContrasenaObs.Length > 0) c["obsPassword"] = ContrasenaObs;
        var encendidas = new JsonArray();
        foreach (var cam in _encendidas) encendidas.Add((JsonNode?)JsonValue.Create(cam));
        return new JsonObject { ["config"] = c, ["onAir"] = encendidas, ["reconnect"] = conectar };
    }

    private async Task Retomar(Motor motor)
    {
        bool conectar;
        JsonNode? r;
        try
        {
            // Si se cayó al abrir la app, todavía no había textos.
            if (!Idioma.Cargado) Idioma.Cargar(await motor.Llamar("catalog"));
            conectar = _operaba && _caidas.Count < CaidasSinReconectar;
            r = await motor.Llamar("resume", ArgumentosRetomar(conectar));
        }
        catch (Exception ex)
        {
            // Se cerró otra vez: lo atiende AlCerrarse.
            TallyBridge.Prueba.Anotar("retomar: " + ex.Message);
            return;
        }
        if (motor != _motor || _cerrado) return;
        if (!J.Bool(r?["ok"]))
        {
            TallyBridge.Prueba.Anotar("retomar: " + J.Str(r?["error"]));
            conectar = false;
        }
        AgregarLocal("ui.engineBack", "success");
        // Si estaba en operación, la franja sigue hasta que la switcher conteste (AplicarEstado).
        if (!_operaba) MotorBien();
        else if (!conectar) Salud = Salud.Detenido;
        Avisar();
    }

    private void MotorBien()
    {
        Salud = Salud.Bien;
        FallaMotorA = null;
        _operaba = false;
    }

    /// «Reintentar ahora» cuando el motor no abre: empieza la cuenta de nuevo.
    public void ReabrirMotor()
    {
        if (Salud != Salud.SinMotor || _cerrado) return;
        _caidas.Clear();
        Salud = Salud.Recuperando;
        Avisar();
        _ = Recuperar();
    }

    private void Manejar(JsonNode ev)
    {
        var datos = ev["data"];
        switch (J.Str(ev["type"]))
        {
            case "status": AplicarEstado(datos); break;
            case "scenes": AplicarEscenas(datos?["scenes"], datos?["mapping"]); break;
            case "log": AplicarRegistro(datos); break;
            case "tally": AplicarTally(datos); break;
            default: return;
        }
        Avisar();
    }

    private void AplicarEstado(JsonNode? d)
    {
        if (d is null) return;
        var estabaConectada = Conectada;
        Conectada = J.Bool(d["connected"]);
        Conectando = J.Bool(d["connecting"]);
        Reconectando = J.Bool(d["reconnecting"]);
        ErrorMotor = J.Str(d["error"]);
        Equipo = J.Str(d["device"]);
        VersionObs = J.Str(d["obsVersion"]);
        CamsPgm = J.Ints(d["pgmCams"]);
        CamsPvw = J.Ints(d["pvwCams"]);
        EscenasPgm = J.Strs(d["pgmScenes"]);
        EscenasPvw = J.Strs(d["pvwScenes"]);
        Version = J.Str(d["version"]) ?? Version;
        if (d["config"] is JsonObject c) Config = (JsonObject)c.DeepClone();
        if (d["history"] is JsonObject h)
        {
            var nuevo = new Dictionary<string, List<string>>();
            foreach (var (k, v) in h) nuevo[k] = J.Strs(v);
            Historial = nuevo;
        }
        if (Marca.De(J.Str(Config["switcher"])) is Marca m) MarcaActual = m;
        // Se cortó sola (no la desconectó el operador): la pantalla de operación sigue, con la franja.
        // Lo de «a mano» lo dice el motor: un estado viejo que llega tarde no puede deshacerlo.
        var manual = J.Bool(d["manual"]);
        if (estabaConectada && !Conectada && !manual) CortadaA = DateTime.Now;
        if (Conectada || manual) CortadaA = null;
        // Después de una caída del motor: conectó, la desconectó el operador, o la switcher no contesta (eso
        // ya es la franja de siempre).
        if (Salud is Salud.Recuperando or Salud.Detenido && (Conectada || manual)) MotorBien();
        else if (Salud == Salud.Recuperando && ErrorMotor is not null) MotorBien();
        if (Conectada) ErrorConexion = null;
        EstadoCargado = true;
    }

    private void AplicarEscenas(JsonNode? escenas, JsonNode? mapeo)
    {
        var lista = new List<EscenaItem>();
        if (escenas is JsonArray a)
            foreach (var s in a)
                if (J.Str(s?["sceneName"]) is string k)
                    lista.Add(new EscenaItem(k, J.Str(s?["displayName"]) ?? k));
        Escenas = lista;
        var m = new Dictionary<string, int>();
        if (mapeo is JsonObject o)
            foreach (var (k, v) in o) m[k] = J.Int(v) ?? 0;
        Mapeo = m;
    }

    private void AplicarRegistro(JsonNode? d)
    {
        if (d is null) return;
        var ms = J.Num(d["ts"]) ?? DateTimeOffset.Now.ToUnixTimeMilliseconds();
        var valores = new Dictionary<string, string>();
        if (d["params"] is JsonObject p)
            foreach (var (k, v) in p) valores[k] = J.PlanoJson(v);
        Registro.Add(new LineaRegistro(J.Str(d["msg"]) ?? "", J.Str(d["type"]) ?? "info",
            DateTimeOffset.FromUnixTimeMilliseconds((long)ms).LocalDateTime, J.Str(d["key"]), valores));
        if (Registro.Count > 500) Registro.RemoveRange(0, Registro.Count - 500);
    }

    private void AplicarTally(JsonNode? d)
    {
        if (d is null) return;
        var bus = J.Str(d["bus"]) ?? "";
        if (J.Bool(d["ok"]))
        {
            FallaTally = null;
            _encendidas.Clear(); // lo primero que manda un motor que retoma es apagar lo que dejó el otro
        }
        else
        {
            var err = J.Str(d["error"]) ?? "HTTP " + J.PlanoJson(d["status"]);
            FallaTally = err == "invalid_api_key_chars" ? L.T("logBadApiKey") : err;
        }
        // El destello de la 1.5, solo con PGM y PVW (un clear no destella).
        if (bus == "program") _ = Destello(true);
        else if (bus == "preview") _ = Destello(false);
    }

    private async Task Destello(bool pgm)
    {
        if (pgm) DestelloPgm = true; else DestelloPvw = true;
        Avisar();
        await Task.Delay(80);
        if (pgm) DestelloPgm = false; else DestelloPvw = false;
        Avisar();
    }

    /// Una línea propia de la ventana. Se guarda la clave, así cambia de idioma con el resto.
    public void AgregarLocal(string clave, string tipo, params (string nombre, object? valor)[] valores)
    {
        var p = valores.ToDictionary(v => v.nombre, v => J.Plano(v.valor));
        Registro.Add(new LineaRegistro(L.T(clave, p), tipo, DateTime.Now, clave, p));
        Avisar();
    }

    // MARK: Lo que se ve

    /// En operación: conectada, o se cortó y reintenta sola. Si se corta, la pantalla de operación sigue
    /// con la franja naranja (la 1.5 volvía al formulario y se perdía el mapeo).
    public bool Operando => Conectada || Reconectando || CortadaA is not null;

    public string Sala => (J.Str(Config["tallyRoom"]) ?? "").Trim();
    public string Clave => J.Str(Config["tallyApiKey"]) ?? "";
    public string Servidor => J.Str(Config["tallyUrl"]) ?? "https://tallycomm.com";
    public bool HayEvento => Sala.Length > 0 && Clave.Length > 0;

    public string Host(Marca m) => J.Str(Config[m.CampoHost]) ?? "";
    public int? Puerto(Marca m) => m.CampoPuerto is string f ? J.Int(Config[f]) : null;
    public int? Entradas(Marca m) => m.CampoEntradas is string f ? J.Int(Config[f]) : null;

    /// Lo que se ve de la switcher: el nombre que da el equipo, o la marca.
    public string NombreEquipo
    {
        get
        {
            if (!string.IsNullOrEmpty(Equipo)) return Equipo;
            if (MarcaActual.Id == "obs" && VersionObs is string v) return "OBS · WebSocket " + v;
            return MarcaActual.Nombre;
        }
    }

    public string Destino
    {
        get
        {
            var h = Host(MarcaActual);
            return MarcaActual.CampoPuerto is not null && Puerto(MarcaActual) is int p ? $"{h}:{p}" : h;
        }
    }

    /// La última sesión: marca y dirección guardadas, sin conexión.
    public (Marca marca, string host)? UltimaSesion
    {
        get
        {
            if (Conectada || Conectando || Reconectando) return null;
            if (Marca.De(J.Str(Config["switcher"])) is not Marca m) return null;
            if (!Historial.TryGetValue(m.Id, out var h) || h.Count == 0) return null;
            return (m, Host(m));
        }
    }

    /// El máximo del motor (MaxCam en config.go).
    public const int MaxCam = 12;

    /// Cuántas casillas muestra la tira: ocho, o doce si hay una entrada puesta en la 9 o más.
    public int Casillas => Escenas.Any(s => Mapeo.TryGetValue(s.Clave, out var c) && c > 8) || CamsPgm.Any(c => c > 8) || CamsPvw.Any(c => c > 8) ? MaxCam : 8;

    public Aspecto Ver(int cam)
    {
        if (CamsPgm.Contains(cam)) return Aspecto.Pgm;
        if (CamsPvw.Contains(cam)) return Aspecto.Pvw;
        return Escenas.Any(s => Mapeo.TryGetValue(s.Clave, out var c) && c == cam) ? Aspecto.Libre : Aspecto.Nada;
    }

    /// Las entradas asignadas a una cámara, para la tira.
    public string FuentesDe(int cam) =>
        string.Join(" + ", Escenas.Where(s => Mapeo.TryGetValue(s.Clave, out var c) && c == cam).Select(s => s.Nombre));

    // MARK: Acciones

    private async Task<JsonNode?> Llamar(string metodo, JsonObject? args = null)
    {
        if (_motor is null) throw new MotorException(MotorException.Falla);
        return await _motor.Llamar(metodo, args);
    }

    /// Los pedidos del IFB a TallyComm los hace el motor (core/ifb.go); el resto es de Ifb.cs.
    public Task<JsonNode?> PedirIfb(string metodo, JsonObject? args = null) => Llamar(metodo, args);

    public async void Conectar(Marca m, string host, int? puerto, int? entradas)
    {
        if (Ocupado) return;
        Ocupado = true;
        ErrorConexion = null;
        if (m != MarcaActual) CortadaA = null;
        Avisar();
        var args = new JsonObject { ["switcher"] = m.Id, [m.CampoHost] = host.Trim() };
        if (m.CampoPuerto is string fp && puerto is int p) args[fp] = p;
        if (m.CampoEntradas is string fe && entradas is int n) args[fe] = n;
        if (m.Id == "obs") args["obsPassword"] = ContrasenaObs;
        try
        {
            var r = await Llamar("connect", args);
            if (!J.Bool(r?["ok"]))
            {
                var err = J.Str(r?["error"]) ?? "?";
                ErrorConexion = err;
                // Si no contestó, busca esa marca sola (un equipo que cambió de IP aparece).
                if (PareceSinRespuesta(err)) Buscar(m);
            }
        }
        catch (Exception ex)
        {
            ErrorConexion = ex.Message;
        }
        finally
        {
            Ocupado = false;
            Avisar();
        }
    }

    public void ReconectarYa()
    {
        if (Salud == Salud.Detenido) _caidas.Clear(); // lo pide el operador: la cuenta empieza de nuevo
        Conectar(MarcaActual, Host(MarcaActual), Puerto(MarcaActual), Entradas(MarcaActual));
    }

    public async void Desconectar()
    {
        CortadaA = null;
        _operaba = false;
        if (Salud == Salud.Detenido) MotorBien();
        Avisar();
        try { await Llamar("disconnect"); } catch { }
    }

    public async void Mapear(string escena, int cam)
    {
        try { await Llamar("mapping", new JsonObject { ["sceneName"] = escena, ["cameraNumber"] = cam }); } catch { }
    }

    private static readonly Regex CamaraEnNombre = new(@"(?:cam(?:era)?|cámara)[\s\-_#]*(\d+)", RegexOptions.IgnoreCase);

    /// AUTO-DETECTAR de OBS: «Camera 1», «CAM-2», «cámara #3».
    public void AutoDetectarObs()
    {
        var n = 0;
        foreach (var s in Escenas)
        {
            var m = CamaraEnNombre.Match(s.Nombre);
            if (m.Success && int.TryParse(m.Groups[1].Value, out var cam) && cam is >= 1 and <= MaxCam)
            {
                Mapear(s.Clave, cam);
                n++;
            }
        }
        if (n > 0) AgregarLocal("ui.obsAutoMsg", "success", ("n", n));
        else AgregarLocal("ui.obsAutoFail", "warn");
    }

    public async void Probar(Marca m, string host, int? puerto)
    {
        if (Probando || host.Trim().Length == 0) return;
        Probando = true;
        Prueba = null;
        Avisar();
        var args = new JsonObject { ["switcher"] = m.Id, ["host"] = host.Trim() };
        if (m.CampoPuerto is not null && puerto is int p) args["port"] = p;
        if (m.Id == "obs") args["password"] = ContrasenaObs;
        try
        {
            var r = await Llamar("probe", args);
            if (r is not null)
            {
                var o = new ResultadoPrueba(J.Bool(r["ok"]), J.Str(r["device"]), J.Int(r["sources"]) ?? 0, J.Str(r["error"]),
                    J.Bool(r["localNetwork"]));
                Prueba = o;
                if (!o.Ok && o.Error is string e && PareceSinRespuesta(e) && !o.RedLocal && !Conectada) Buscar(m);
            }
        }
        catch (Exception ex)
        {
            Prueba = new ResultadoPrueba(false, null, 0, ex.Message, false);
        }
        finally
        {
            Probando = false;
            Avisar();
        }
    }

    public async void Buscar(Marca? solo = null)
    {
        if (Buscando) return;
        Buscando = true;
        MarcaBuscada = solo;
        ErrorBusqueda = null;
        Avisar();
        try
        {
            var args = new JsonObject();
            if (solo is not null) args["brands"] = new JsonArray(JsonValue.Create(solo.Id));
            var r = await Llamar("discover", args);
            if (r?["ok"] is JsonNode ok && !J.Bool(ok))
            {
                ErrorBusqueda = J.Str(r["error"]);
                return;
            }
            RedesBuscadas = J.Strs(r?["networks"]);
            MsBusqueda = J.Int(r?["ms"]) ?? 0;
            NotasBusqueda = J.Strs(r?["notes"]);
            var lista = new List<Encontrada>();
            if (r?["found"] is JsonArray fs)
                foreach (var f in fs)
                {
                    if (Marca.De(J.Str(f?["switcher"])) is not Marca m || J.Str(f?["host"]) is not string h) continue;
                    lista.Add(new Encontrada(m, h, J.Int(f?["port"]), J.Str(f?["label"]), J.Bool(f?["password"]),
                        J.Bool(f?["otherSubnet"])));
                }
            Encontradas = lista;
        }
        catch (Exception ex)
        {
            ErrorBusqueda = ex.Message;
        }
        finally
        {
            Buscando = false;
            Busco = true;
            Avisar();
        }
    }

    public async Task<string?> GuardarEvento(string url, string sala, string clave)
    {
        try
        {
            var r = await Llamar("event", new JsonObject { ["tallyUrl"] = url, ["tallyRoom"] = sala, ["tallyApiKey"] = clave });
            return J.Bool(r?["ok"]) ? null : J.Str(r?["error"]) ?? "?";
        }
        catch (Exception ex)
        {
            return ex.Message;
        }
    }

    public static bool PareceSinRespuesta(string e)
    {
        var l = e.ToLowerInvariant();
        return new[]
        {
            "timeout", "tiempo", "ehostdown", "ehostunreach", "enetunreach", "econnrefused", "etimedout", "no respondi",
            "refused", "no route", "host is down", "unreachable", "actively refused", "failed to respond", "wsaetimedout",
            "rechazó la conexión", "no contestó", "no se llega a",
        }.Any(l.Contains);
    }
}
