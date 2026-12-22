// Prueba de la caída del motor (Motor.cs y Puente.cs de la app de Windows) con el motor de verdad, una Osee
// simulada (core/cmd/simular, con CAM 1 en PGM y CAM 2 en PVW) y un TallyComm de mentira que lleva la cuenta
// de lo que quedó encendido. Mata el proceso del motor en distintos momentos y mira qué ve el operador y
// cómo quedan los teléfonos.
//
//	caida <carpeta temporal>     sale con 0 si todo pasó
//
// tallybridge-motor.exe tiene que estar junto a este programa y «simular» corriendo con -cada 1h.
using System.Collections.Concurrent;
using System.Diagnostics;
using System.Net;
using System.Text.Json.Nodes;

namespace TallyBridge;

/// El hilo de la ventana, sin ventana: todo lo de Puente corre acá, como con DispatcherQueue.
sealed class Bucle : SynchronizationContext
{
    private readonly BlockingCollection<Action> _cola = new();
    public override void Post(SendOrPostCallback d, object? state) => _cola.Add(() => d(state));
    public void Encolar(Action a) => _cola.Add(a);

    public void Correr(Func<Task> principal)
    {
        SetSynchronizationContext(this);
        var t = principal();
        t.ContinueWith(_ => _cola.CompleteAdding(), TaskScheduler.Default);
        foreach (var a in _cola.GetConsumingEnumerable()) a();
        t.GetAwaiter().GetResult();
    }
}

/// POST /api/tally con las reglas del servidor (index.js).
sealed class TallyCommFalso
{
    private readonly HttpListener _l = new();
    private readonly object _c = new();
    private readonly List<string> _pedidos = new();
    private readonly SortedSet<int> _pgm = new(), _pvw = new();
    public string Url { get; }

    public TallyCommFalso(int puerto)
    {
        Url = $"http://127.0.0.1:{puerto}";
        _l.Prefixes.Add(Url + "/");
        _l.Start();
        _ = Task.Run(async () =>
        {
            while (true)
            {
                var x = await _l.GetContextAsync();
                var n = JsonNode.Parse(await new StreamReader(x.Request.InputStream).ReadToEndAsync())!;
                var bus = J.Str(n["bus"])!;
                var cams = n["camera"] is JsonNode una ? new List<int> { J.Int(una)!.Value } : J.Ints(n["cameras"]);
                lock (_c)
                {
                    _pedidos.Add($"{bus} {string.Join("+", cams)}");
                    if (bus == "program") { _pgm.Clear(); _pgm.UnionWith(cams); _pvw.ExceptWith(cams); }
                    else if (bus == "preview") { var w = cams.Except(_pgm).ToList(); if (w.Count > 0) { _pvw.Clear(); _pvw.UnionWith(w); } }
                    else { _pgm.ExceptWith(cams); _pvw.ExceptWith(cams); }
                }
                x.Response.StatusCode = 200;
                x.Response.OutputStream.Write("{\"ok\":true}"u8);
                x.Response.Close();
            }
        });
    }

    /// Cómo están los teléfonos: «PGM 1 PVW 2».
    public string Estado { get { lock (_c) return $"PGM {string.Join("+", _pgm)} PVW {string.Join("+", _pvw)}"; } }
    public string Pedidos { get { lock (_c) return string.Join(", ", _pedidos); } }
    public void Olvidar() { lock (_c) _pedidos.Clear(); }
}

static class Programa
{
    const string Encendido = "PGM 1 PVW 2", Apagado = "PGM  PVW ";
    static readonly Bucle Hilo = new();
    static readonly TallyCommFalso Tc = new(4799);
    static readonly string Exe = Path.Combine(AppContext.BaseDirectory, "tallybridge-motor.exe");
    static int _fallas;

    static int Main(string[] args)
    {
        // Nada de esto toca la configuración de verdad: el motor la busca en APPDATA.
        var tmp = Path.GetFullPath(args[0]);
        Environment.SetEnvironmentVariable("APPDATA", tmp);
        Hilo.Correr(async () =>
        {
            await Caso("se cae una vez al aire", UnaVez);
            await Caso("se cae varias veces seguidas", VariasVeces);
            await Caso("no se puede volver a abrir", NoAbre);
            await Caso("se cae sin switcher y con una búsqueda en curso", SinSwitcher);
            await Caso("se sale con el motor caído", SalirCaido);
            await Caso("el operador desconecta mientras se recupera", DesconectaEnMedio);
            await Caso("no abre al arrancar la app", NoAbreAlArrancar);
        });
        Console.WriteLine(_fallas == 0 ? "TODO PASÓ" : $"FALLARON {_fallas} COMPROBACIONES");
        return _fallas == 0 ? 0 : 1;
    }

    static async Task Caso(string nombre, Func<Task> f)
    {
        Console.WriteLine("== " + nombre);
        try { await f(); }
        catch (Exception ex) { _fallas++; Console.WriteLine("   ERROR " + ex); }
        await Task.Delay(300);
        Tc.Olvidar();
    }

    static void Ver(string que, bool ok, string detalle = "")
    {
        if (!ok) _fallas++;
        Console.WriteLine($"   {(ok ? "ok   " : "FALLA")} {que}{(detalle.Length > 0 ? "  [" + detalle + "]" : "")}");
    }

    static async Task<bool> Esperar(Func<bool> f, int ms = 8000)
    {
        var r = Stopwatch.StartNew();
        while (!f())
        {
            if (r.ElapsedMilliseconds > ms) return false;
            await Task.Delay(10);
        }
        return true;
    }

    static async Task<Puente> Abierto(bool conectar)
    {
        var p = new Puente(Hilo.Encolar);
        await p.Empezar("prueba");
        if (!conectar) return p;
        await p.GuardarEvento(Tc.Url, "PRUEBA", "tk_prueba");
        p.Conectar(Marca.De("osee")!, "127.0.0.1", null, null);
        Ver("conecta y enciende los teléfonos", await Esperar(() => p.Conectada && Tc.Estado == Encendido), Tc.Estado);
        Tc.Olvidar();
        return p;
    }

    static void Matar(Puente p) => Process.GetProcessById(p.PidMotor!.Value).Kill();

    static int Lineas(Puente p, string clave) => p.Registro.Count(l => l.Clave == clave);

    static async Task UnaVez()
    {
        var p = await Abierto(true);
        var pid = p.PidMotor;
        var r = Stopwatch.StartNew();
        Matar(p);
        Ver("se entera de la caída", await Esperar(() => p.Salud == Salud.Recuperando), $"{r.ElapsedMilliseconds} ms");
        Ver("no muestra nada al aire y sigue en operación", p.CamsPgm.Count == 0 && p.CamsPvw.Count == 0 && !p.Conectada && p.Operando);
        Ver("vuelve sola", await Esperar(() => p.Conectada && p.Salud == Salud.Bien && Tc.Estado == Encendido), $"{r.ElapsedMilliseconds} ms");
        Ver("apagó primero y después encendió lo de ahora", Tc.Pedidos == "clear 1+2, program 1, preview 2", Tc.Pedidos);
        Ver("es otro proceso", p.PidMotor is int n && n != pid);
        Ver("queda en el registro", Lineas(p, "ui.engineCrashed") == 1 && Lineas(p, "ui.engineBack") == 1);
        Ver("las entradas siguen", p.Escenas.Count > 0 && p.CamsPgm.SequenceEqual(new[] { 1 }));
        Tc.Olvidar();
        p.Cerrar();
        Ver("al salir apaga", Tc.Estado == Apagado, Tc.Pedidos);
    }

    static async Task VariasVeces()
    {
        var p = await Abierto(true);
        for (var i = 1; i <= 2; i++)
        {
            Matar(p);
            await Esperar(() => !p.Conectada);
            Ver($"caída {i}: vuelve sola", await Esperar(() => p.Conectada && p.Salud == Salud.Bien && Tc.Estado == Encendido));
        }
        Matar(p);
        Ver("caída 3: deja de reconectar", await Esperar(() => p.Salud == Salud.Detenido));
        Ver("y las cámaras quedan libres", await Esperar(() => Tc.Estado == Apagado), Tc.Pedidos);
        await Task.Delay(1500);
        Ver("sigue detenida, en la pantalla de operación", p.Salud == Salud.Detenido && !p.Conectada && p.Operando && Tc.Estado == Apagado);
        p.ReconectarYa();
        Ver("«Reconectar» la recupera", await Esperar(() => p.Conectada && p.Salud == Salud.Bien && Tc.Estado == Encendido), Tc.Estado);
        Matar(p);
        await Esperar(() => !p.Conectada);
        Ver("y la cuenta empezó de nuevo", await Esperar(() => p.Conectada && p.Salud == Salud.Bien));
        p.Cerrar();
    }

    static async Task NoAbre()
    {
        var p = await Abierto(true);
        var pid = p.PidMotor!.Value;
        File.Move(Exe, Exe + ".fuera");
        try
        {
            Process.GetProcessById(pid).Kill();
            Ver("avisa que no hay tally", await Esperar(() => p.Salud == Salud.SinMotor), p.ErrorAlAbrir);
            Ver("dice que puede haber quedado una cámara encendida", p.QuedoEncendida && Tc.Estado == Encendido && p.ErrorAlAbrir.Length > 0);
            p.ReconectarYa();
            Ver("apretar algo no la cuelga", await Esperar(() => !p.Ocupado && p.ErrorConexion == MotorException.Falla), p.ErrorConexion ?? "");
        }
        finally { File.Move(Exe + ".fuera", Exe); }
        Tc.Olvidar();
        p.ReabrirMotor();
        Ver("«Reintentar» la recupera", await Esperar(() => p.Conectada && p.Salud == Salud.Bien && Tc.Estado == Encendido));
        Ver("apagando antes lo que quedó", Tc.Pedidos.StartsWith("clear 1+2"), Tc.Pedidos);
        p.Cerrar();
    }

    static async Task SinSwitcher()
    {
        var p = await Abierto(false);
        p.Buscar();
        await Task.Delay(200);
        Ver("está buscando", p.Buscando);
        Matar(p);
        Ver("la búsqueda termina con el error", await Esperar(() => !p.Buscando && p.ErrorBusqueda == MotorException.Falla), p.ErrorBusqueda ?? "");
        Ver("se recupera", await Esperar(() => p.Salud == Salud.Bien && p.PidMotor is not null));
        await Task.Delay(1200);
        Ver("sin conectar nada por su cuenta", !p.Conectada && !p.Operando && Tc.Pedidos == "", Tc.Pedidos);
        p.Cerrar();
    }

    static async Task SalirCaido()
    {
        var p = await Abierto(true);
        Matar(p);
        await Esperar(() => !p.Conectada);
        await Esperar(() => p.Conectada && Tc.Estado == Encendido);
        Tc.Olvidar();
        Matar(p); // la segunda vez espera 1 s antes de abrir otro
        Ver("no hay motor abierto", await Esperar(() => p.PidMotor is null) && Tc.Estado == Encendido);
        p.Cerrar();
        Ver("igual apaga antes de salir", Tc.Estado == Apagado && Tc.Pedidos == "clear 1+2", Tc.Pedidos);
    }

    static async Task DesconectaEnMedio()
    {
        var p = await Abierto(true);
        Matar(p);
        await Esperar(() => !p.Conectada);
        await Esperar(() => p.Conectada && Tc.Estado == Encendido);
        Matar(p);
        await Esperar(() => p.PidMotor is null);
        p.Desconectar();
        Ver("se recupera", await Esperar(() => p.Salud == Salud.Bien && p.PidMotor is not null));
        await Task.Delay(1200);
        Ver("respeta la desconexión y apaga", !p.Conectada && !p.Operando && Tc.Estado == Apagado, Tc.Estado);
        p.Cerrar();
    }

    static async Task NoAbreAlArrancar()
    {
        File.Move(Exe, Exe + ".fuera");
        var p = new Puente(Hilo.Encolar);
        try
        {
            await p.Empezar("prueba");
            Ver("lo dice", p.Salud == Salud.SinMotor && p.ErrorAlAbrir.Length > 0, p.ErrorAlAbrir);
        }
        finally { File.Move(Exe + ".fuera", Exe); }
        p.ReabrirMotor();
        Ver("«Reintentar» la abre", await Esperar(() => p.Salud == Salud.Bien && Idioma.Cargado && p.PidMotor is not null));
        p.Cerrar();
    }
}
