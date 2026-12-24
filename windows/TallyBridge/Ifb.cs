using System.Text.Json.Nodes;

namespace TallyBridge;

/// `Reconectando`: LiveKit reconecta la misma sala. `Reintentando`: la sala se cayó (o nunca conectó) y TallyBridge
/// vuelve a iniciar cada 5 s mientras el operador no detenga el IFB (D-17).
public enum FaseIfb { Apagado, Autorizando, Conectando, Abriendo, Publicando, Reconectando, Reintentando }

public enum FallaIfb
{
    /// La ruta sigue; el Talent oye silencio y el Cue.
    EntradaPerdida,
    /// Se cayó la sala (a esa hora) o no se pudo conectar; se reintenta.
    ConexionPerdida,
    /// TallyComm borró la sala al terminar el evento.
    EventoTerminado,
    /// Sin permiso de micrófono en Windows: la ruta sigue, el Talent oye solo el Cue.
    SinPermiso,
    /// No pudo iniciar, y necesita a una persona (clave, cuenta, el programa de audio que no abre).
    NoInicia,
}

public enum EstadoCue { Nada, Conectando, NoDisponible, Pausa, Espera, DirectorConectando, Conectado, Hablando }

/// Un texto del catálogo con sus valores, o uno suelto del motor. Se traduce al mostrarlo: cambia con el idioma.
public sealed class Mensaje
{
    private readonly string? _clave;
    private readonly string _suelto = "";
    private readonly Dictionary<string, string> _valores = new();

    public Mensaje(string clave, params (string nombre, string valor)[] valores)
    {
        _clave = clave;
        foreach (var (n, v) in valores) _valores[n] = v;
    }

    private Mensaje(string? clave, string suelto, Dictionary<string, string> valores) => (_clave, _suelto, _valores) = (clave, suelto, valores);

    public static Mensaje Suelto(string texto) => new(null, texto, new());

    /// El error de un pedido del IFB: `key`, `params` y `detail` (core/ifb.go).
    public static Mensaje De(JsonNode? d)
    {
        if (J.Str(d?["key"]) is not { Length: > 0 } clave) return new Mensaje("ifbErrBadResponse");
        var v = new Dictionary<string, string> { ["detail"] = J.Str(d!["detail"]) ?? "" };
        if (d["params"] is JsonObject p)
            foreach (var (k, x) in p) v[k] = J.PlanoJson(x);
        return new Mensaje(clave, "", v);
    }

    public string Texto => _clave is null ? L.Motor(_suelto) : L.T(_clave, _valores);
}

public sealed record ProblemaIfb(FallaIfb Falla, DateTime? Hora = null, Mensaje? Texto = null);

/// Qué parte de una entrada se usa: los canales `Canal` y `Canal`+1, o uno solo.
public sealed record EntradaElegida(string Id, string Nombre, int Canal, bool Estereo);

/// Una fila del menú de entradas. `Personal`: el micrófono del equipo o un auricular, que no llevan el programa.
public sealed record OpcionEntrada(EntradaElegida Entrada, Mensaje? Detalle, bool Personal);

/// Lo que muestran los medidores, en dBFS (−120 = silencio). Los picos se sostienen 1,5 s.
public struct NivelesIfb
{
    public NivelesIfb() { }
    public double Programa = -120, PicoPrograma = -120, SinBajar = -120, Cue = -120, PicoCue = -120, Salida = -120, PicoSalida = -120;
    public bool Bajado, Voz;
}

/// La ruta IFB para Talent: Program-Minus de la consola + Cue privado del Director, en una sola pista de la sala
/// aislada `<sala>-ifb-return`. Independiente del tally. Es la misma lógica que mac/Sources/TallyBridge/
/// IFBController.swift y CueLink.swift (ahí está el porqué de cada decisión, D-01 a D-29), con el audio y LiveKit en un
/// programa aparte (tallybridge-ifb.exe, windows/ifb): si se cierra solo se abre otro, y el tally ni se entera.
///
/// Todo corre en el hilo de la ventana, pero nada usa WinUI: windows/pruebas/ruta-ifb la prueba sin ventana.
public sealed class Ifb
{
    private const string SufijoTalent = "-talent-ifb", SufijoDirector = "-director-ifb-cue";

    private readonly Puente _p;
    private readonly Action<Action> _enCola;
    private Motor? _audio;
    private bool _cerrado, _empezado;

    /// Cambió el estado (fase, franja, entradas, quién escucha, el Cue).
    public event Action? Cambio;
    /// Solo se movieron los medidores.
    public event Action? CambioNiveles;

    public FaseIfb Fase { get; private set; }
    public ProblemaIfb? Problema { get; private set; }
    public List<OpcionEntrada> Opciones { get; private set; } = new();
    public EntradaElegida? Eleccion { get; private set; }
    public List<string> Escuchas { get; private set; } = new();
    public EstadoCue Cue { get; private set; }
    /// El Director que tiene el Cue, como se muestra («Ana Maria»).
    public string DirectorCue { get; private set; } = "";
    public bool EsperandoEvento { get; private set; }
    public bool Escuchando { get; private set; }
    public NivelesIfb Niveles { get; private set; } = new();

    public bool Encendido => Fase != FaseIfb.Apagado;
    public bool Publicando => Fase is FaseIfb.Publicando or FaseIfb.Reconectando;
    /// El proceso del audio (para las pruebas).
    public int? PidAudio => _audio?.Pid;

    /// El operador quiere el IFB encendido (lo inició él o el arranque solo): si se corta, se reintenta.
    private bool _quiere;
    /// El primer fallo de una serie de reintentos va al registro; los siguientes no, para no llenarlo.
    private bool _fallaAnotada;
    /// Cada arranque, corte o detención lo sube: lo que venga de antes no cuenta.
    private int _gen;
    private Task _liberar = Task.CompletedTask;
    /// La sala se cortó mientras todavía se estaba entrando.
    private string? _cortadoAlEntrar;
    /// La sala y la clave con las que se inició.
    private string _evento = "";
    private List<string> _permitidos = new();
    private List<string> _presentes = new();
    private long _refrescoTalent = long.MinValue / 2;
    private bool _fallaTalent;

    public Ifb(Puente p, Action<Action> enCola)
    {
        _p = p;
        _enCola = enCola;
        _autoInicio = Ajustes.Leer("ifbAuto") == "1";
        if (Ajustes.Leer("ifbEntradaId") is { Length: > 0 } id)
            Eleccion = new EntradaElegida(id, Ajustes.Leer("ifbEntradaNombre") ?? "",
                int.TryParse(Ajustes.Leer("ifbEntradaCanal"), out var c) ? c : 1, Ajustes.Leer("ifbEntradaEstereo") == "1");
    }

    /// Abre el programa de audio y lista las entradas. Después de Puente.Empezar: usa sus textos.
    public void Empezar()
    {
        if (_cerrado || _empezado) return;
        _empezado = true;
        _evento = EventoActual;
        _p.Cambio += AlCambiarPuente;
        AbrirAudio();
        if (_autoInicio) ProgramarReintento(false);
        Avisar();
    }

    private void Avisar() => Cambio?.Invoke();

    // MARK: El programa de audio

    private const int CaidasMaximas = 4;
    private const long VentanaCaidas = 120_000;
    private readonly List<long> _caidas = new();
    private string _errorAudio = "";

    private bool AbrirAudio()
    {
        Motor a;
        try
        {
            a = new Motor(Motor.Audio);
        }
        catch (Exception ex)
        {
            _errorAudio = Puente.TextoDeSistema(ex);
            Prueba.Anotar("el audio no abre: " + ex.Message);
            return false;
        }
        _audio = a;
        a.Evento += ev => _enCola(() =>
        {
            if (a == _audio) Manejar(J.Str(ev["type"]), ev["data"]);
        });
        a.Cerrado += codigo => _enCola(() => AlCerrarse(a, codigo));
        a.Escuchar();
        Prueba.Anotar($"audio abierto (proceso {a.Pid})");
        _ = RevisarEntradas();
        return true;
    }

    private async Task<JsonNode?> Audio(string metodo, JsonObject? args = null)
    {
        if (_audio is null) throw new MotorException(MotorException.Falla);
        return await _audio.Llamar(metodo, args);
    }

    private void AlCerrarse(Motor a, int? codigo)
    {
        if (a != _audio || _cerrado) return;
        _audio = null;
        var ahora = Environment.TickCount64;
        _caidas.RemoveAll(t => ahora - t > VentanaCaidas);
        _caidas.Add(ahora);
        _gen++;
        _genReintento++;
        Olvidar();
        _abierta = null;
        Niveles = new();
        _p.AgregarLocal("ui.ifbEngineCrashed", "error", ("code", codigo?.ToString() ?? "?"));
        var seguir = Encendido;
        if (_caidas.Count >= CaidasMaximas || !AbrirAudio())
        {
            _quiere = false;
            EsperandoEvento = false;
            Fase = FaseIfb.Apagado;
            var m = _audio is null && _caidas.Count < CaidasMaximas
                ? new Mensaje("ui.ifbEngineWontOpen", ("error", _errorAudio))
                : new Mensaje("ui.ifbEngineGaveUp");
            if (seguir) _p.AgregarLocal("logIfbFailed", "error", ("detail", m.Texto));
            Problema = new(FallaIfb.NoInicia, null, m);
        }
        else if (seguir)
        {
            // Estaba al aire: vuelve enseguida.
            if (Problema?.Falla != FallaIfb.ConexionPerdida) Problema = new(FallaIfb.ConexionPerdida, DateTime.Now);
            Fase = FaseIfb.Reintentando;
            Iniciar(true);
        }
        else if (_autoInicio)
        {
            ProgramarReintento(false);
        }
        Avisar();
    }

    private void Manejar(string? tipo, JsonNode? d)
    {
        switch (tipo)
        {
            case "return": AlCambiarRetorno(J.Str(d?["state"]), J.Str(d?["reason"]) ?? ""); break;
            case "cue": AlCambiarCue(J.Str(d?["state"])); break;
            case "participants":
                _presentes = J.Strs(d?["identities"]);
                AlCambiarPresentes();
                break;
            case "inputLost":
                if (_abierta is null || _abierta.Id != J.Str(d?["id"])) return; // de una que ya se cambió
                Prueba.Anotar("entrada perdida: " + J.Str(d?["detail"]));
                PerderEntrada();
                _ = Reabrir();
                break;
            case "inputsChanged": _ = Reabrir(0); break;
            case "monitorLost":
                Escuchando = false;
                _p.AgregarLocal("ui.ifbListenFailed", "warn", ("detail", J.Str(d?["detail"]) ?? ""));
                break;
            default: return;
        }
        Avisar();
    }

    // MARK: Entradas

    /// La que el programa tiene abierta ahora.
    private EntradaElegida? _abierta;
    private Task _captura = Task.CompletedTask;
    /// Por qué no abrió la elegida: "denied", "notFound" o "failed".
    private string? _errorEntrada;
    private string _errorAnotado = "";

    public OpcionEntrada? OpcionActual => Eleccion is { } e
        ? Opciones.FirstOrDefault(o => o.Entrada.Id == e.Id && o.Entrada.Canal == e.Canal)
        : null;

    /// La entrada elegida ya no está conectada: se recuerda, y no se elige otra (D-16).
    public bool FaltaEntrada => _listadas && Eleccion is not null && OpcionActual is null;
    /// Hay una entrada elegida, pero de ella no llega nada.
    public bool SinSenal => Eleccion is not null && (FaltaEntrada || _errorEntrada is not null || Problema?.Falla == FallaIfb.EntradaPerdida);
    private bool _listadas;

    private bool _visible;

    /// La columna del IFB está a la vista: el medidor de programa se mueve aunque el IFB esté apagado.
    public bool Visible
    {
        get => _visible;
        set
        {
            if (value == _visible) return;
            _visible = value;
            _ = AjustarCaptura();
        }
    }

    private static readonly string[] Switchers = { "osee", "gostream", "atem", "blackmagic", "rgblink", "avmatrix", "roland", "tricaster" };
    private static readonly string[] Virtuales = { "virtual", "cable output", "vb-audio", "voicemeeter", "ndi", "vmix", "obs" };

    public async Task RevisarEntradas()
    {
        JsonNode? r;
        try { r = await Audio("inputs"); }
        catch (Exception ex) { Prueba.Anotar("entradas: " + ex.Message); return; }
        var l = new List<OpcionEntrada>();
        foreach (var d in r as JsonArray ?? new JsonArray())
        {
            if (J.Str(d?["id"]) is not { Length: > 0 } id) continue;
            var nombre = J.Str(d!["name"]) ?? id;
            var bajo = nombre.ToLowerInvariant();
            var bus = J.Str(d["bus"]) ?? "";
            var canales = J.Int(d["channels"]) ?? 2;
            // La placa del equipo o Bluetooth, y además un micrófono: no lleva el programa.
            var personal = bus.StartsWith("bth") || J.Bool(d["microphone"]) && bus is "hdaudio" or "intelaudio" or "soundwire";
            Mensaje? clase = null;
            if (Switchers.Any(bajo.Contains)) (clase, personal) = (new Mensaje("ui.ifbSwitcherUsb"), false);
            else if (bus == "root" || Virtuales.Any(bajo.Contains)) (clase, personal) = (new Mensaje("ui.ifbVirtual"), false);
            else if (personal) clase = new Mensaje("ui.ifbBuiltInMic");
            if (canales <= 2)
            {
                l.Add(new(new(id, nombre, 1, canales == 2), clase, personal));
                continue;
            }
            // Interfaces de varios canales: de a pares (Entrada 1-2, 3-4…); si sobra uno, solo.
            for (var c = 1; c <= canales; c += 2)
            {
                var par = c + 1 <= canales;
                l.Add(new(new(id, nombre, c, par), par
                    ? new Mensaje("ui.ifbChannelPair", ("a", c.ToString()), ("b", (c + 1).ToString()))
                    : new Mensaje("ui.ifbChannelOne", ("a", c.ToString())), personal));
            }
        }
        Opciones = l;
        _listadas = true;
        if (_abierta is not null && FaltaEntrada) PerderEntrada();
        await AjustarCaptura();
        Avisar();
    }

    /// Sin audio de programa: el retorno lleva solo el Cue del Director (D-29). Con la ruta activa, el programa sale
    /// de la mezcla al instante.
    public void QuitarEntrada() => Elegir(null);

    public void Elegir(EntradaElegida? e)
    {
        Eleccion = e;
        Ajustes.Guardar("ifbEntradaId", e?.Id ?? "");
        Ajustes.Guardar("ifbEntradaNombre", e?.Nombre ?? "");
        Ajustes.Guardar("ifbEntradaCanal", (e?.Canal ?? 1).ToString());
        Ajustes.Guardar("ifbEntradaEstereo", e?.Estereo == true ? "1" : "0");
        _errorEntrada = null;
        _errorAnotado = "";
        if (Problema?.Falla is FallaIfb.EntradaPerdida or FallaIfb.SinPermiso) Problema = null;
        _ = AjustarCaptura();
        Avisar();
    }

    /// Deja abierta la entrada que corresponde, de a un cambio por vez. Se abre si el medidor está a la vista o si la
    /// ruta está encendida (aunque la ventana esté oculta).
    private Task AjustarCaptura() => _captura = Ajustar(_captura);

    private async Task Ajustar(Task antes)
    {
        await antes;
        var quiero = !_cerrado && (_visible || Encendido) && OpcionActual is not null ? Eleccion : null;
        if (quiero == _abierta || _audio is null) return;
        _abierta = null;
        try
        {
            if (quiero is null)
            {
                await Audio("capture");
                Medir();
                return;
            }
            await Audio("capture", new JsonObject { ["id"] = quiero.Id, ["channel"] = quiero.Canal, ["stereo"] = quiero.Estereo });
        }
        catch (MotorException ex)
        {
            if (quiero == Eleccion && ex.Message != MotorException.Falla) NoAbrio(ex);
            return;
        }
        _abierta = quiero;
        Medir();
        if (quiero != Eleccion) return; // cambió mientras abría: el ajuste que sigue abre la otra
        _errorEntrada = null;
        _errorAnotado = "";
        if (Problema?.Falla is FallaIfb.EntradaPerdida or FallaIfb.SinPermiso)
        {
            // D-01: volvió la entrada perdida, y se reabrió sola.
            Problema = null;
            _p.AgregarLocal("logIfbInputBack", "success", ("input", quiero.Nombre));
        }
        Avisar();
    }

    private void NoAbrio(MotorException ex)
    {
        _errorEntrada = ex.Tipo ?? "failed";
        // El motivo, una vez por serie (se vuelve a probar cada 3 s). Sin permiso o desenchufada ya lo dice la franja.
        if (_errorEntrada == "failed" && _errorAnotado != ex.Message)
        {
            _errorAnotado = ex.Message;
            _p.AgregarLocal("ifbErrInput", "warn", ("detail", ex.Message));
        }
        if (Publicando) FallaDeEntrada();
        Avisar();
    }

    /// Al aire y sin entrada: qué franja va.
    private void FallaDeEntrada()
    {
        var permiso = _errorEntrada == "denied";
        // Si quitan el permiso con la entrada abierta, primero se corta (perdida) y al reabrirla dice por qué: la
        // franja pasa a la del permiso, que ofrece abrir los Ajustes.
        if (Eleccion is not { } e || Problema?.Falla == FallaIfb.SinPermiso || Problema?.Falla == FallaIfb.EntradaPerdida && !permiso) return;
        Problema = new(permiso ? FallaIfb.SinPermiso : FallaIfb.EntradaPerdida, DateTime.Now);
        _p.AgregarLocal(permiso ? "logIfbMicDenied" : "logIfbInputLost", "warn", ("input", e.Nombre));
    }

    private void PerderEntrada()
    {
        _abierta = null;
        if (Publicando) FallaDeEntrada();
        Avisar();
    }

    /// Una entrada que cambió de formato o que se volvió a enchufar tarda un momento en estar lista.
    private async Task Reabrir(int ms = 700)
    {
        if (ms > 0) await Task.Delay(ms);
        if (!_cerrado) await RevisarEntradas();
    }

    /// «Reintentar» en la franja. Falso: la entrada sigue sin estar, hay que elegir otra.
    public async Task<bool> ReintentarEntrada()
    {
        await RevisarEntradas();
        return !FaltaEntrada;
    }

    // MARK: Medidores

    private bool _midiendo;
    private readonly long[] _picoA = new long[3];

    /// Con el menú de la bandeja abierto los medidores van a su ritmo aunque la ventana esté oculta.
    public bool MenuAbierto { get; set; }

    /// 30 veces por segundo si se ven; si no, 4 (solo para el registro del Cue).
    private async void Medir()
    {
        if (_midiendo) return;
        _midiendo = true;
        try
        {
            while (!_cerrado && _audio is not null && (Publicando || _visible && _abierta is not null))
            {
                AplicarNiveles(await Audio("levels"));
                await Task.Delay(_visible || MenuAbierto ? 33 : 250);
            }
        }
        catch (MotorException)
        {
        }
        finally
        {
            _midiendo = false;
        }
        Niveles = new();
        CambioNiveles?.Invoke();
    }

    private void AplicarNiveles(JsonNode? d)
    {
        double V(string k) => J.Num(d?[k]) ?? -120;
        var antes = Niveles;
        Niveles = new NivelesIfb
        {
            Programa = V("program"), SinBajar = V("programUnducked"), Cue = V("cue"), Salida = V("output"),
            PicoPrograma = Pico(0, antes.PicoPrograma, V("programPeak")), PicoCue = Pico(1, antes.PicoCue, V("cuePeak")),
            PicoSalida = Pico(2, antes.PicoSalida, V("outputPeak")),
            Bajado = J.Bool(d?["ducked"]), Voz = J.Bool(d?["voice"]),
        };
        CambioNiveles?.Invoke();
        ActualizarCue();
    }

    private double Pico(int i, double viejo, double nuevo)
    {
        var ahora = Environment.TickCount64;
        if (nuevo < viejo && ahora - _picoA[i] <= 1500) return viejo;
        _picoA[i] = ahora;
        return nuevo;
    }

    // MARK: Iniciar

    private string EventoActual => $"{_p.Servidor}\n{_p.Sala}\n{_p.Clave}";

    public void Iniciar() => Iniciar(false);

    private void Iniciar(bool solo)
    {
        if (_cerrado || Fase is not (FaseIfb.Apagado or FaseIfb.Reintentando)) return;
        if (!_p.HayEvento)
        {
            if (!solo) Problema = new(FallaIfb.NoInicia, null, new Mensaje("ui.ifbNeedEvent"));
            Avisar();
            return;
        }
        if (_audio is null)
        {
            _caidas.Clear(); // lo pide el operador: la cuenta empieza de nuevo
            if (!AbrirAudio())
            {
                Problema = new(FallaIfb.NoInicia, null, new Mensaje("ui.ifbEngineWontOpen", ("error", _errorAudio)));
                Avisar();
                return;
            }
        }
        var gen = ++_gen;
        _genReintento++;
        _evento = EventoActual;
        if (!solo)
        {
            _quiere = true;
            _fallaAnotada = false;
        }
        // El arranque solo que espera el evento pregunta cada 5 s sin que la pantalla cambie.
        if (Fase != FaseIfb.Reintentando && !solo)
        {
            Problema = null;
            EsperandoEvento = false;
            Fase = FaseIfb.Autorizando;
        }
        _ = Correr(gen);
        Avisar();
    }

    /// Los pasos del arranque se muestran solo la primera vez; al reintentar queda «RECONECTANDO».
    private void Paso(FaseIfb f)
    {
        if (Fase != FaseIfb.Reintentando) Fase = f;
        Avisar();
    }

    private static readonly string[] SeArreglanSolos =
        { "ifbErrTimeout", "ifbErrNetwork", "ifbErrServer", "ifbErrRateLimited", "ifbErrBadResponse", "motor" };

    private async Task Correr(int gen)
    {
        await _liberar;
        if (gen != _gen) return;

        // 1. El permiso del retorno.
        var g = await Pedir("ifbReturnGrant", new JsonObject { ["refresh"] = false });
        if (gen != _gen) return;
        if (!g.Ok)
        {
            if (g.Clave == "ifbErrNotStarted") ReintentarLuego(g.Error, gen, true);
            else if (SeArreglanSolos.Contains(g.Clave)) ReintentarLuego(g.Error, gen);
            else Fallar(g.Error, gen);
            return;
        }
        EsperandoEvento = false;
        if (Problema?.Falla == FallaIfb.EventoTerminado) Problema = null;
        _permitidos = g.Talent;

        // 2. La entrada se va abriendo mientras se entra a la sala: el programa de audio ya mezcla.
        Paso(FaseIfb.Conectando);
        var entrada = AjustarCaptura();
        _cortadoAlEntrar = null;
        try
        {
            await Audio("publish", new JsonObject
            {
                ["livekitUrl"] = g.Url, ["token"] = g.Token, ["trackName"] = g.Pista, ["talent"] = Lista(g.Talent),
            });
        }
        catch (MotorException ex)
        {
            ReintentarLuego(new Mensaje("ifbErrLiveKit", ("detail", ex.Message)), gen);
            return;
        }
        if (gen != _gen)
        {
            // Lo detuvieron justo al terminar de entrar: que no quede una sala abierta.
            if (Fase == FaseIfb.Apagado) await Intentar("unpublish");
            return;
        }
        if (!entrada.IsCompleted) Paso(FaseIfb.Abriendo);
        await entrada;
        if (gen != _gen) return;

        var reintentaba = Fase == FaseIfb.Reintentando;
        Fase = FaseIfb.Publicando;
        Problema = null;
        _quiere = true;
        _fallaAnotada = false;
        if (reintentaba) _p.AgregarLocal("logIfbReconnected", "success");
        if (_cortadoAlEntrar is string motivo)
        {
            AlCortarse(motivo);
            return;
        }
        if (Eleccion is not { } e) _p.AgregarLocal("logIfbStartedCueOnly", "success");
        else
        {
            if (_errorEntrada != "denied") _p.AgregarLocal("logIfbStarted", "success", ("input", e.Nombre));
            // La elegida no abrió: el Cue sale igual, y la entrada se reabre sola cuando vuelva (D-01).
            if (_abierta is null) FallaDeEntrada();
        }
        ActualizarEscuchas();
        Medir();
        _ = Vigilar(gen);
        _ = SeguirCue(++_genCue);
        Avisar();
    }

    /// Cada cuántos segundos se repasa la lista de Talent y cuánto se espera (ms) entre las preguntas que confirman que el
    /// evento terminó. Las pruebas los acortan.
    public static int Repaso = 30, PausaFin = 5000;

    /// Mientras la ruta está al aire: la lista de Talent cada 30 s (D-19) y, si falta la entrada, probar cada 3 s.
    private async Task Vigilar(int gen)
    {
        _fallaTalent = false;
        for (var s = 3; ; s += 3)
        {
            await Task.Delay(3000);
            if (gen != _gen || !Publicando) return;
            if (Problema?.Falla is FallaIfb.EntradaPerdida or FallaIfb.SinPermiso) await RevisarEntradas();
            if (s % Repaso == 0) await RefrescarTalent();
        }
    }

    private sealed record Permiso(bool Ok, string Clave, Mensaje Error, string Token, string Url, string Pista, List<string> Talent, JsonNode? Turno);

    private async Task<Permiso> Pedir(string metodo, JsonObject? args = null)
    {
        JsonNode? d;
        try { d = await _p.PedirIfb(metodo, args); }
        catch (MotorException ex) { return new(false, "motor", Mensaje.Suelto(ex.Message), "", "", "", new(), null); }
        return new(J.Bool(d?["ok"]), J.Str(d?["key"]) ?? "ifbErrBadResponse", Mensaje.De(d), J.Str(d?["token"]) ?? "",
            J.Str(d?["livekitUrl"]) ?? "", J.Str(d?["trackName"]) ?? "", J.Strs(d?["talent"]), d?["lease"]);
    }

    private static JsonArray Lista(IEnumerable<string> l)
    {
        var a = new JsonArray();
        foreach (var s in l) a.Add((JsonNode?)JsonValue.Create(s)); // la versión genérica de Add no sirve con Native AOT
        return a;
    }

    /// Un error que necesita a una persona: deja de insistir.
    private void Fallar(Mensaje m, int gen)
    {
        if (gen != _gen) return;
        _quiere = false;
        EsperandoEvento = false;
        _p.AgregarLocal("logIfbFailed", "error", ("detail", m.Texto));
        Problema = new(FallaIfb.NoInicia, null, m);
        _ = Liberar();
    }

    // MARK: Reintentos y arranque solo

    private int _genReintento;
    private bool _autoInicio;

    /// «Encender el IFB apenas empiece el evento».
    public bool AutoInicio
    {
        get => _autoInicio;
        set
        {
            if (value == _autoInicio) return;
            _autoInicio = value;
            Ajustes.Guardar("ifbAuto", value ? "1" : "0");
            if (value)
            {
                if (Problema?.Falla == FallaIfb.NoInicia) Problema = null;
                ProgramarReintento(true);
            }
            else if (!_quiere)
            {
                _genReintento++;
                EsperandoEvento = false;
                // Un pedido que ya salió no puede encenderlo después de desmarcar.
                if (Fase == FaseIfb.Apagado) _gen++;
            }
            Avisar();
        }
    }

    /// Un fallo que se arregla solo (red, servidor, evento sin empezar): reintenta en 5 s si el operador quiere el IFB
    /// encendido o marcó el arranque solo; si no, queda como error.
    private async void ReintentarLuego(Mensaje m, int gen, bool esperando = false)
    {
        if (gen != _gen) return;
        if (!_quiere && !_autoInicio)
        {
            Fallar(m, gen);
            return;
        }
        if (!_fallaAnotada && !esperando)
        {
            _fallaAnotada = true;
            _p.AgregarLocal("logIfbFailed", "warn", ("detail", m.Texto));
        }
        // Solo el arranque solo (sin que nadie lo haya encendido): queda apagado, esperando.
        Fase = _quiere ? FaseIfb.Reintentando : FaseIfb.Apagado;
        EsperandoEvento = esperando;
        if (esperando)
        {
            if (Problema?.Falla == FallaIfb.ConexionPerdida) Problema = null;
        }
        else if (Problema?.Falla != FallaIfb.ConexionPerdida)
        {
            Problema = new(FallaIfb.ConexionPerdida);
        }
        await Liberar(true);
        if (gen == _gen) ProgramarReintento(false);
    }

    private async void ProgramarReintento(bool ya)
    {
        var g = ++_genReintento;
        if (!_autoInicio && !_quiere)
        {
            EsperandoEvento = false;
            return;
        }
        if (!ya) await Task.Delay(5000);
        if (g != _genReintento || _cerrado || !_autoInicio && !_quiere) return;
        if (Problema?.Falla == FallaIfb.NoInicia) return; // un error de verdad (clave, cuenta): no insistir
        Iniciar(true);
    }

    /// «Reintentar ahora» en la franja.
    public void ReintentarYa()
    {
        if (Fase == FaseIfb.Reintentando) ProgramarReintento(true);
        else Iniciar();
    }

    /// Cambió la sala o la clave con el IFB encendido: se apaga y vuelve a empezar con el evento nuevo.
    private void AlCambiarPuente()
    {
        if (_cerrado || EventoActual == _evento) return;
        _evento = EventoActual;
        if (Encendido)
        {
            _gen++;
            _genReintento++;
            Problema = null;
            _ = Liberar();
            if (_p.HayEvento) Iniciar();
            else _quiere = false;
        }
        else
        {
            if (Problema?.Falla is FallaIfb.NoInicia or FallaIfb.EventoTerminado) Problema = null;
            if (_autoInicio) ProgramarReintento(true);
        }
        Avisar();
    }

    // MARK: Detener

    public async void Detener()
    {
        if (!Encendido) return;
        _gen++;
        _genReintento++;
        _quiere = false;
        EsperandoEvento = false;
        if (Problema?.Falla is FallaIfb.ConexionPerdida or FallaIfb.EntradaPerdida or FallaIfb.SinPermiso) Problema = null;
        await Liberar();
        _p.AgregarLocal("logIfbStopped", "info");
    }

    /// Todo lo de la sala, sin tocar la fase.
    private void Olvidar()
    {
        _genCue++;
        _cueConectado = _cueMezclado = _cuePausa = false;
        _director = "";
        _errorCue = null;
        _permitidos = new();
        _presentes = new();
        Escuchas = new();
        Escuchando = false;
        ActualizarCue();
    }

    /// Liberación ordenada: primero todo marcado como apagado, después las salas y la entrada.
    /// `mantener`: no tocar la fase (al reintentar ya quedó puesta).
    private Task Liberar(bool mantener = false)
    {
        if (!mantener) Fase = FaseIfb.Apagado;
        Olvidar();
        Avisar();
        return _liberar = Soltar(_liberar);
    }

    private async Task Soltar(Task antes)
    {
        await antes;
        await _escucha;
        await Intentar("monitor");
        await Intentar("cueClose");
        await Intentar("unpublish");
        await AjustarCaptura();
    }

    private async Task Intentar(string metodo)
    {
        try { await Audio(metodo); } catch (MotorException) { }
    }

    /// Al salir de la app: primero SoltarAudio (sale de las salas), después el motor, y Terminar espera a que cierre.
    public void SoltarAudio()
    {
        if (_cerrado) return;
        _cerrado = true;
        _gen++;
        _genCue++;
        _genReintento++;
        _p.Cambio -= AlCambiarPuente;
        _audio?.Soltar();
    }

    public void Terminar()
    {
        SoltarAudio();
        _audio?.Dispose();
        _audio = null;
    }

    // MARK: La sala del retorno

    private void AlCambiarRetorno(string? estado, string motivo)
    {
        if (estado == "reconnecting" && Fase == FaseIfb.Publicando)
        {
            Fase = FaseIfb.Reconectando;
            _p.AgregarLocal("logIfbReconnecting", "warn");
        }
        else if (estado == "reconnected" && Fase == FaseIfb.Reconectando)
        {
            Fase = FaseIfb.Publicando;
            _p.AgregarLocal("logIfbReconnected", "success");
            _ = RefrescarTalent(); // si el evento terminó durante el corte, se nota acá y no en el próximo repaso
        }
        else if (estado == "disconnected")
        {
            if (Publicando) AlCortarse(motivo);
            else _cortadoAlEntrar = motivo;
        }
    }

    private async void AlCortarse(string motivo)
    {
        var gen = ++_gen;
        var termino = motivo == "roomDeleted";
        var otro = motivo == "duplicateIdentity";
        if (termino)
        {
            // El evento terminó: no insistir; con el arranque solo, esperar el próximo.
            _quiere = false;
            _p.AgregarLocal("ui.ifbEventEndedStripe", "info");
            Problema = new(FallaIfb.EventoTerminado);
            EsperandoEvento = _autoInicio;
        }
        else if (otro)
        {
            // Dos TallyBridge con la misma sala se echarían uno al otro cada 5 s: queda el último que encendieron.
            _quiere = false;
            _p.AgregarLocal("ui.ifbTakenOver", "warn");
            Problema = new(FallaIfb.NoInicia, null, new Mensaje("ui.ifbTakenOver"));
        }
        else
        {
            if (motivo is "" or "unknown") _p.AgregarLocal("logIfbLost", "error");
            else _p.AgregarLocal("logIfbLostDetail", "error", ("detail", motivo));
            Problema = new(FallaIfb.ConexionPerdida, DateTime.Now);
            Fase = FaseIfb.Reintentando;
            _fallaAnotada = true;
        }
        await Liberar(!termino && !otro);
        if (gen == _gen && !otro) ProgramarReintento(false);
    }

    private void AlCambiarPresentes()
    {
        // Entró alguien que parece Talent y no está en la lista: puede que lo hayan agregado después de iniciar.
        if (Publicando && _presentes.Any(id => id.EndsWith(SufijoTalent) && !_permitidos.Contains(id)) &&
            Environment.TickCount64 - _refrescoTalent > 10_000)
            _ = RefrescarTalent();
        ActualizarEscuchas();
    }

    private async Task RefrescarTalent()
    {
        _refrescoTalent = Environment.TickCount64;
        var gen = _gen;
        var g = await Pedir("ifbReturnGrant", new JsonObject { ["refresh"] = true });
        if (gen != _gen || !Publicando) return;
        // El evento terminó y la sala sigue abierta: TallyComm la borra, pero si LiveKit estaba reconectando la vuelve a
        // crear y nadie avisa (visto en el CI el 22 dic 2026). Se pregunta tres veces más antes de apagar: recién
        // reiniciado, TallyComm contesta lo mismo unos segundos aunque el evento siga.
        for (var vez = 0; !g.Ok && g.Clave == "ifbErrNotStarted"; vez++)
        {
            if (vez == 3) { AlCortarse("roomDeleted"); return; }
            await Task.Delay(PausaFin);
            if (gen != _gen || !Publicando) return;
            g = await Pedir("ifbReturnGrant", new JsonObject { ["refresh"] = true });
            if (gen != _gen || !Publicando) return;
        }
        if (!g.Ok)
        {
            // La falla se ve en el registro, una vez por serie. Sigue la lista que había.
            if (!_fallaTalent) _p.AgregarLocal("logIfbTalentRefreshFail", "warn", ("detail", g.Error.Texto));
            _fallaTalent = true;
            return;
        }
        if (_fallaTalent) _p.AgregarLocal("logIfbTalentRefreshOk", "success");
        _fallaTalent = false;
        if (!_permitidos.ToHashSet().SetEquals(g.Talent))
        {
            _permitidos = g.Talent;
            try { await Audio("talent", new JsonObject { ["talent"] = Lista(g.Talent) }); } catch (MotorException) { return; }
        }
        ActualizarEscuchas();
        Avisar();
    }

    private void ActualizarEscuchas()
    {
        if (!Publicando) return;
        var antes = Escuchas;
        Escuchas = _presentes.Where(_permitidos.Contains).Select(id => Nombre(id, SufijoTalent)).Order(StringComparer.CurrentCulture).ToList();
        foreach (var n in Escuchas.Except(antes)) _p.AgregarLocal("logIfbTalentJoined", "info", ("name", n));
        foreach (var n in antes.Except(Escuchas)) _p.AgregarLocal("logIfbTalentLeft", "info", ("name", n));
    }

    /// «ana-maria-talent-ifb» → «Ana Maria».
    private static string Nombre(string id, string sufijo)
    {
        if (id.EndsWith(sufijo)) id = id[..^sufijo.Length];
        return string.Join(" ", id.Split('-', StringSplitOptions.RemoveEmptyEntries).Select(x => char.ToUpper(x[0]) + x[1..]));
    }

    // MARK: El Cue del Director (D-03: solo con la ruta al aire)

    private int _genCue;
    private bool _cueConectado, _cueMezclado, _cuePausa, _cueNoDisponibleAnotado;
    /// La identidad del Director que tiene el turno (vacía: nadie).
    private string _director = "";
    private Mensaje? _errorCue;

    private async Task SeguirCue(int g)
    {
        while (g == _genCue)
        {
            var p = await Pedir("ifbCueGrant");
            if (g != _genCue) return;
            if (!p.Ok)
            {
                _errorCue = p.Error;
                ActualizarCue();
                await Task.Delay(5000);
                continue;
            }
            AplicarTurno(p.Turno);
            try
            {
                await Audio("cueConnect", new JsonObject { ["livekitUrl"] = p.Url, ["token"] = p.Token, ["trackName"] = p.Pista, ["director"] = _director });
            }
            catch (MotorException ex)
            {
                if (g != _genCue) return;
                _errorCue = new Mensaje("ifbErrLiveKit", ("detail", ex.Message));
                ActualizarCue();
                await Task.Delay(5000);
                continue;
            }
            if (g != _genCue)
            {
                if (!Publicando) await Intentar("cueClose"); // la detuvieron justo al entrar
                return;
            }
            _cueConectado = true;
            _errorCue = null;
            ActualizarCue();
            // Quién tiene el turno, de a un pedido por vez (D-04). Con un servidor que retiene la respuesta hasta que
            // el turno cambie (`hold`, TallyComm desde el 24 dic 2026) se vuelve a preguntar enseguida: así el Bridge
            // se entera en el momento en que el Director aprieta, y no hasta un segundo después. Con uno anterior,
            // cada segundo.
            var espera = 1000;
            while (_cueConectado)
            {
                if (espera > 0) await Task.Delay(espera);
                if (g != _genCue) return;
                if (!_cueConectado) break;
                var desde = Environment.TickCount64;
                var t = await PedirTurno();
                if (g != _genCue) return;
                // Nunca más de 20 pedidos por segundo, aunque el servidor conteste al instante.
                espera = (J.Int(t?["hold"]) ?? 0) > 0 ? (int)Math.Max(0, 50 - (Environment.TickCount64 - desde)) : 1000;
                var antes = _director;
                AplicarTurno(t);
                if (_director != antes)
                {
                    try { await Audio("cueDirector", new JsonObject { ["director"] = _director }); }
                    catch (MotorException) { return; }
                    if (g != _genCue) return;
                }
                ActualizarCue();
            }
            // Se cortó: otra vez en 5 s, con un permiso nuevo.
            _director = "";
            ActualizarCue();
            await Task.Delay(5000);
        }
    }

    /// Nulo si no contestó: sin turno conocido el programa vuelve a su nivel, y la línea dice «no disponible».
    private async Task<JsonNode?> PedirTurno()
    {
        try
        {
            var d = await _p.PedirIfb("ifbCueLease");
            _errorCue = J.Bool(d?["ok"]) ? null : Mensaje.De(d);
            return _errorCue is null ? d : null;
        }
        catch (MotorException ex)
        {
            _errorCue = Mensaje.Suelto(ex.Message);
            return null;
        }
    }

    private void AplicarTurno(JsonNode? t)
    {
        _cuePausa = J.Bool(t?["paused"]);
        _director = J.Bool(t?["active"]) ? J.Str(t?["identity"]) ?? "" : "";
    }

    private void AlCambiarCue(string? estado)
    {
        if (estado == "mixed") _cueMezclado = true;
        else if (estado == "unmixed") _cueMezclado = false;
        else if (estado == "disconnected") _cueConectado = _cueMezclado = false;
        else return;
        ActualizarCue();
    }

    private void ActualizarCue()
    {
        var nombre = Nombre(_director, SufijoDirector);
        var nuevo = !Publicando ? EstadoCue.Nada
            : _errorCue is not null ? EstadoCue.NoDisponible
            : !_cueConectado ? EstadoCue.Conectando
            : _cuePausa ? EstadoCue.Pausa
            : _director.Length == 0 ? EstadoCue.Espera
            : !_cueMezclado ? EstadoCue.DirectorConectando
            : Niveles.Voz ? EstadoCue.Hablando
            : EstadoCue.Conectado;
        if (nuevo == EstadoCue.NoDisponible && !_cueNoDisponibleAnotado)
        {
            _cueNoDisponibleAnotado = true;
            _p.AgregarLocal("logIfbCueUnavailable", "warn", ("detail", _errorCue!.Texto));
        }
        else if (_cueNoDisponibleAnotado && nuevo > EstadoCue.NoDisponible)
        {
            _cueNoDisponibleAnotado = false;
            _p.AgregarLocal("logIfbCueBack", "success");
        }
        if (nuevo == Cue && nombre == DirectorCue) return;
        // La pausa y la vuelta quedan en el registro (el programa nunca se corta, D-18).
        if (nuevo == EstadoCue.Pausa && Cue != nuevo) _p.AgregarLocal("logIfbEventPaused", "warn");
        else if (Cue == EstadoCue.Pausa && nuevo > EstadoCue.Pausa) _p.AgregarLocal("logIfbEventResumed", "success");
        if (Cue == EstadoCue.Espera && nuevo > EstadoCue.Espera) _p.AgregarLocal("logIfbCueDirector", "info", ("name", nombre));
        Cue = nuevo;
        DirectorCue = nombre;
        Avisar();
    }

    // MARK: Escuchar

    private Task _escucha = Task.CompletedTask;

    /// Lo que recibe el Talent, por la salida de audio de este equipo.
    public void AlternarEscuchar()
    {
        if (!_escucha.IsCompleted || !Publicando) return;
        _escucha = CambiarEscucha(!Escuchando);
    }

    private async Task CambiarEscucha(bool si)
    {
        var gen = _gen;
        try
        {
            await Audio("monitor", new JsonObject { ["on"] = si });
            if (gen == _gen) Escuchando = si;
        }
        catch (MotorException ex)
        {
            if (gen == _gen) Escuchando = false;
            _p.AgregarLocal("ui.ifbListenFailed", "error", ("detail", ex.Message));
        }
        Avisar();
    }
}
