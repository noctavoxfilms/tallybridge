// Prueba de la ruta del IFB de la app de Windows (Ifb.cs), sin ventana: el motor y el programa de audio de verdad, un
// LiveKit local, el TallyComm simulado (core/cmd/simular -ifb clave-prueba) y otras dos copias del programa de audio que
// hacen de Talent y de Director. Las entradas de audio son de mentira (TALLYBRIDGE_IFB_ENTRADAS, ver captura_prueba.cpp).
//
//	ruta-ifb <carpeta temporal> <livekit-server> [caso…]     sale con 0 si todo pasó
//
// tallybridge-motor.exe y tallybridge-ifb.exe tienen que estar junto a este programa.
using System.Diagnostics;
using System.Globalization;
using System.Net.Http.Headers;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json.Nodes;

namespace TallyBridge;

static class Programa
{
    const string Clave = "clave-prueba", Tc = "http://127.0.0.1:4788", Lk = "http://127.0.0.1:7880";
    const string Consola = "usb-1|Consola USB (4 canales)|4|usb|0|-10", Micro = "hda-1|Micrófono (Realtek Audio)|1|hdaudio|1|-30",
        Osee = "usb-2|GoStream USB|2|usb|1|-10", Cable = "root-1|CABLE Output (VB-Audio)|2|root|1|-10";
    static readonly Bucle Hilo = new();
    static readonly HttpClient Web = new() { Timeout = TimeSpan.FromSeconds(5) };
    static readonly Stopwatch Reloj = Stopwatch.StartNew();
    static string _entradas = "", _servidor = "";
    static Process? _lk;
    static int _fallas;

    static Puente P = null!;
    static Ifb I = null!;

    static int Main(string[] args)
    {
        var tmp = Path.GetFullPath(args[0]);
        _servidor = args[1];
        // Nada de esto toca la configuración ni los ajustes de verdad.
        Environment.SetEnvironmentVariable("APPDATA", tmp);
        Ajustes.Archivo = Path.Combine(tmp, "ajustes.txt");
        Ajustes.Guardar("idioma", "es");
        _entradas = Path.Combine(tmp, "entradas.txt");
        Environment.SetEnvironmentVariable("TALLYBRIDGE_IFB_ENTRADAS", _entradas);
        Entradas(Consola, Micro, Osee, Cable);
        Web.DefaultRequestHeaders.Add("x-tallycomm-key", Clave);
        Servidor();
        try
        {
            Hilo.Correr(async () =>
            {
                await Esperar(async () => (await Pedir(Lk)) is not null);
                (string, Func<Task>)[] casos =
                {
                    ("apagado: entradas y medidor", Apagado), ("espera el evento y empieza solo", EsperaEvento),
                    ("al aire: el Talent y el Director", AlAire), ("la entrada se va y vuelve", EntradaVuelve),
                    ("sin permiso de micrófono", SinPermiso), ("se cierra el programa de audio", CaeAudio),
                    ("se cierra el motor con el IFB al aire", CaeMotor), ("se cae LiveKit", CaeLiveKit),
                    ("termina el evento", TerminaEvento), ("termina el evento y la sala queda abierta", TerminaSinAviso),
                    ("cambia la sala con el IFB encendido", CambiaSala),
                    ("otro TallyBridge toma el retorno", OtroPuente), ("clave equivocada", ClaveMala),
                    ("se detiene mientras conecta", DetieneConectando), ("salir al aire", SalirAlAire),
                };
                foreach (var (n, f) in casos)
                    if (args.Length < 3 || args.Skip(2).Any(n.Contains)) await Caso(n, f);
            });
        }
        finally
        {
            _lk?.Kill();
        }
        Console.WriteLine($"{Reloj.Elapsed.TotalSeconds:0} s. " + (_fallas == 0 ? "TODO PASÓ" : $"FALLARON {_fallas} COMPROBACIONES"));
        return _fallas == 0 ? 0 : 1;
    }

    // MARK: Lo de alrededor

    static void Entradas(params string[] lineas)
    {
        File.WriteAllLines(_entradas + ".n", lineas);
        // De una vez: nunca se lee a medio escribir. En Windows no se puede mientras el programa lo tiene abierto.
        for (var i = 0; ; i++)
        {
            try { File.Move(_entradas + ".n", _entradas, true); return; }
            catch (Exception ex) when (i < 50 && ex is IOException or UnauthorizedAccessException) { Thread.Sleep(5); }
        }
    }

    static void Servidor()
    {
        var psi = new ProcessStartInfo(_servidor, "--dev --bind 127.0.0.1") { RedirectStandardOutput = true, RedirectStandardError = true };
        _lk = Process.Start(psi)!;
        _lk.OutputDataReceived += (_, _) => { };
        _lk.ErrorDataReceived += (_, _) => { };
        _lk.BeginOutputReadLine();
        _lk.BeginErrorReadLine();
    }

    static async Task<string?> Pedir(string url)
    {
        try { return await Web.GetStringAsync(url); } catch { return null; }
    }

    static async Task Evento(JsonObject d) =>
        (await Web.PostAsync(Tc + "/sim/ifb", new StringContent(d.ToJsonString()))).EnsureSuccessStatusCode();

    /// Una llamada de administrador a LiveKit, como las que hace TallyComm (borrar la sala al terminar el evento).
    static async Task<JsonNode?> Administrar(string metodo, string sala)
    {
        static string B64(byte[] b) => Convert.ToBase64String(b).TrimEnd('=').Replace('+', '-').Replace('/', '_');
        var ahora = DateTimeOffset.UtcNow.ToUnixTimeSeconds();
        var cuerpo = B64("{\"alg\":\"HS256\",\"typ\":\"JWT\"}"u8.ToArray()) + "." + B64(Encoding.UTF8.GetBytes(new JsonObject
        {
            ["iss"] = "devkey", ["nbf"] = ahora - 10, ["exp"] = ahora + 60,
            ["video"] = new JsonObject { ["roomCreate"] = true, ["roomAdmin"] = true, ["room"] = sala },
        }.ToJsonString()));
        var token = cuerpo + "." + B64(HMACSHA256.HashData("secret"u8, Encoding.UTF8.GetBytes(cuerpo)));
        var m = new HttpRequestMessage(HttpMethod.Post, $"{Lk}/twirp/livekit.RoomService/{metodo}")
        {
            Content = new StringContent(new JsonObject { ["room"] = sala }.ToJsonString(), Encoding.UTF8, "application/json"),
        };
        m.Headers.Authorization = new AuthenticationHeaderValue("Bearer", token);
        var r = await Web.SendAsync(m);
        return r.IsSuccessStatusCode ? JsonNode.Parse(await r.Content.ReadAsStringAsync()) : null;
    }

    static async Task<int> EnSala(string sala) =>
        (await Administrar("ListParticipants", sala))?["participants"] is JsonArray a ? a.Count : 0;

    /// Otra copia del programa de audio, que hace de Talent, de Director o de otro TallyBridge.
    sealed class Copia : IDisposable
    {
        private readonly Motor _m = new(Motor.Audio);
        public Copia() => _m.Escuchar();
        public Task<JsonNode?> Llamar(string metodo, JsonObject? a = null) => _m.Llamar(metodo, a);

        private static async Task<JsonObject> Permiso(string sala, string id, bool publica)
        {
            var d = JsonNode.Parse((await Pedir($"{Tc}/sim/ifb/token?room={sala}&identity={id}&{(publica ? "publish" : "subscribe")}=1"))!)!;
            return new JsonObject { ["livekitUrl"] = J.Str(d["url"]), ["token"] = J.Str(d["token"]) };
        }

        public async Task Oir(string sala, string id)
        {
            var a = await Permiso(sala + "-ifb-return", id, false);
            a["trackName"] = "ifb-program-minus";
            a["director"] = "tallybridge-ifb-return";
            await Llamar("cueConnect", a);
        }

        public async Task Hablar(string sala, string id, string pista, string para)
        {
            var a = await Permiso(sala, id, true);
            a["trackName"] = pista;
            a["talent"] = new JsonArray(JsonValue.Create(para));
            await Llamar("publish", a);
        }

        public Task Tono(double? db) => Llamar("capture", db is null ? null : new JsonObject { ["tone"] = 300, ["db"] = db });

        /// El nivel que le llega, medido durante 400 ms.
        public async Task<double> Nivel()
        {
            await Llamar("levels");
            await Task.Delay(400);
            return J.Num((await Llamar("levels"))?["cue"]) ?? -120;
        }

        public void Dispose() => _m.Dispose();
    }

    static async Task Caso(string nombre, Func<Task> f)
    {
        Console.WriteLine($"== {nombre}  ({Reloj.Elapsed.TotalSeconds:0.0} s)");
        Entradas(Consola, Micro, Osee, Cable);
        await Evento(new() { ["started"] = true, ["paused"] = false, ["talent"] = new JsonArray("ana-maria-talent-ifb"), ["lease"] = "" });
        P = new Puente(Hilo.Encolar);
        await P.Empezar("prueba");
        await P.GuardarEvento(Tc, "PRUEBA", Clave);
        await Esperar(() => P.HayEvento);
        I = new Ifb(P, Hilo.Encolar);
        I.Empezar();
        try { await f(); }
        catch (Exception ex) { _fallas++; Console.WriteLine("   ERROR " + ex); }
        I.AutoInicio = false;
        I.QuitarEntrada();
        I.Terminar();
        P.Cerrar();
    }

    static void Ver(string que, bool ok, object? detalle = null)
    {
        if (!ok) _fallas++;
        var d = detalle switch { null => "", double x => x.ToString("0.0", CultureInfo.InvariantCulture), _ => detalle.ToString() };
        Console.WriteLine($"   {(ok ? "ok   " : "FALLA")} {que}{(d!.Length > 0 ? "  [" + d + "]" : "")}");
        if (!ok) Console.WriteLine($"         {Estado}\n         " + string.Join("\n         ", P.Registro.TakeLast(8).Select(l => l.Tipo + ": " + L.Registro(l))));
    }

    static string Estado => $"{I.Fase}, {I.Problema?.Falla.ToString() ?? "sin falla"}, {I.Cue}, espera {I.EsperandoEvento}, escuchan {string.Join("+", I.Escuchas)}";

    static async Task<bool> Esperar(Func<bool> f, int ms = 9000)
    {
        var r = Stopwatch.StartNew();
        while (!f())
        {
            if (r.ElapsedMilliseconds > ms) return false;
            await Task.Delay(20);
        }
        return true;
    }

    static async Task<bool> Esperar(Func<Task<bool>> f, int ms = 9000)
    {
        var r = Stopwatch.StartNew();
        while (!await f())
        {
            if (r.ElapsedMilliseconds > ms) return false;
            await Task.Delay(50);
        }
        return true;
    }

    static int Lineas(string clave) => P.Registro.Count(l => l.Clave == clave);
    static bool Cerca(double a, double b, double tol = 0.8) => Math.Abs(a - b) <= tol;
    static EntradaElegida Opcion(string id, int canal = 1) => I.Opciones.First(o => o.Entrada.Id == id && o.Entrada.Canal == canal).Entrada;

    /// Con la consola elegida y publicando.
    static async Task AlAireYa(string id = "usb-1")
    {
        await Esperar(() => I.Opciones.Count > 0);
        I.Elegir(Opcion(id));
        I.Iniciar();
        Ver("publica", await Esperar(() => I.Fase == FaseIfb.Publicando), $"{I.Fase}");
    }

    // MARK: Casos

    static async Task Apagado()
    {
        Ver("lista las entradas, la de 4 canales de a pares", await Esperar(() => I.Opciones.Count == 5), I.Opciones.Count);
        Ver("dice qué es cada una", string.Join("|", I.Opciones.Select(o => o.Detalle?.Texto)) ==
            "Entrada 1-2|Entrada 3-4|No lleva el programa|Audio USB de la switcher|Audio virtual (OBS y otras apps)",
            string.Join("|", I.Opciones.Select(o => o.Detalle?.Texto)));
        Ver("no elige ninguna sola", I.Eleccion is null && !I.SinSenal);
        I.Elegir(Opcion("usb-1", 3));
        await Task.Delay(300);
        Ver("con la ventana oculta no abre la entrada", I.Niveles.SinBajar < -119, I.Niveles.SinBajar);
        I.Visible = true;
        Ver("a la vista, el medidor se mueve apagado", await Esperar(() => Cerca(I.Niveles.SinBajar, -13)), I.Niveles.SinBajar);
        I.Visible = false;
        Ver("y al ocultarla se suelta", await Esperar(() => I.Niveles.SinBajar < -119));
        // Se recuerda al volver a abrir la app; si no está enchufada, no se elige otra.
        Entradas(Micro);
        var otra = new Ifb(P, Hilo.Encolar);
        otra.Empezar();
        Ver("recuerda la entrada, y dice que falta", otra.Eleccion == I.Eleccion && await Esperar(() => otra.FaltaEntrada), otra.Eleccion);
        otra.Terminar();
        Ver("los textos son los de Windows", !L.T("ui.ifbInputsTitle").Contains("Mac") && !L.T("ui.ifbMicDeniedStripe").Contains("macOS"));
    }

    static async Task EsperaEvento()
    {
        await Evento(new() { ["started"] = false });
        I.Iniciar();
        Ver("encendido antes de tiempo, espera", await Esperar(() => I.Fase == FaseIfb.Reintentando && I.EsperandoEvento && I.Problema is null));
        I.Detener();
        Ver("se puede detener", await Esperar(() => I.Fase == FaseIfb.Apagado && !I.EsperandoEvento));
        I.AutoInicio = true;
        Ver("con el arranque solo queda apagado, esperando", await Esperar(() => I.EsperandoEvento && I.Fase == FaseIfb.Apagado));
        var parpadeo = false;
        I.Cambio += () => parpadeo |= I.Fase != FaseIfb.Apagado;
        await Task.Delay(5500);
        Ver("sin parpadear mientras pregunta", !parpadeo && I.EsperandoEvento);
        await Evento(new() { ["started"] = true });
        Ver("empieza el evento y se enciende solo", await Esperar(() => I.Fase == FaseIfb.Publicando));
        Ver("sin entrada elegida sale solo el Cue", Lineas("logIfbStartedCueOnly") == 1);
        I.Detener();
        await Task.Delay(5500);
        Ver("si el operador lo detiene, no vuelve solo", I.Fase == FaseIfb.Apagado);
    }

    static async Task AlAire()
    {
        await AlAireYa();
        using var talent = new Copia();
        using var director = new Copia();
        await Task.WhenAll(talent.Oir("PRUEBA", "ana-maria-talent-ifb"),
            director.Hablar("PRUEBA-ifb-cue", "leo-director-ifb-cue", "ifb-director-cue", "tallybridge-ifb-cue"));
        Ver("se ve quién escucha", await Esperar(() => string.Join("", I.Escuchas) == "Ana Maria"));
        await Task.Delay(500);
        var n = await talent.Nivel();
        Ver("el Talent oye el programa", Cerca(n, -12.3), n);
        Ver("el Cue queda en espera", await Esperar(() => I.Cue == EstadoCue.Espera));
        I.Visible = true;
        await director.Tono(-20);
        await Evento(new() { ["lease"] = "leo-director-ifb-cue" });
        Ver("el Director habla", await Esperar(() => I.Cue == EstadoCue.Hablando && I.DirectorCue == "Leo"), I.DirectorCue);
        await Task.Delay(500);
        Ver("y el programa baja 12 dB", I.Niveles.Bajado && Cerca(I.Niveles.Programa - I.Niveles.SinBajar, -12, 0.5), I.Niveles.Programa);
        await director.Tono(null);
        Ver("calla: conectado, sin hablar", await Esperar(() => I.Cue == EstadoCue.Conectado && !I.Niveles.Bajado));
        await Evento(new() { ["paused"] = true });
        Ver("evento en pausa", await Esperar(() => I.Cue == EstadoCue.Pausa) && I.Fase == FaseIfb.Publicando);
        // «Bajado» se apaga al empezar a subir, y el programa tarda un cuarto de segundo en volver del todo. Desde que
        // el Bridge se entera de la pausa al instante (`hold`), medir enseguida agarraba esa subida (−13,4 en vez de
        // −12,3, una vez en GitHub el 24 dic 2026).
        await Task.Delay(500);
        n = await talent.Nivel();
        Ver("el programa sigue en la pausa", Cerca(n, -12.3), n);
        await Evento(new() { ["paused"] = false, ["lease"] = "" });
        Ver("y vuelve", await Esperar(() => I.Cue == EstadoCue.Espera) && Lineas("logIfbEventPaused") == 1 && Lineas("logIfbEventResumed") == 1);
        // En las máquinas de GitHub no hay salida de audio: ahí tiene que decirlo y quedar apagado.
        I.AlternarEscuchar();
        Ver("«Escuchar» se enciende, o dice por qué no", await Esperar(() => I.Escuchando || Lineas("ui.ifbListenFailed") == 1), I.Escuchando ? "encendido" : "sin salida de audio");
        if (I.Escuchando) I.AlternarEscuchar();
        Ver("y queda apagado", await Esperar(() => !I.Escuchando) && I.Fase == FaseIfb.Publicando);
        // Quitar el programa y elegir otra entrada, al aire.
        I.QuitarEntrada();
        Ver("quitar la entrada la saca de la mezcla", await Esperar(async () => await talent.Nivel() < -100) && I.Problema is null);
        I.Elegir(Opcion("usb-2"));
        Ver("elegir otra la pone", await Esperar(async () => Cerca(await talent.Nivel(), -12.3)));
        // Un Talent agregado al evento después de iniciar entra sin esperar los 30 s.
        using var otro = new Copia();
        await Evento(new() { ["talent"] = new JsonArray("ana-maria-talent-ifb", "beto-talent-ifb") });
        await otro.Oir("PRUEBA", "beto-talent-ifb");
        Ver("un Talent nuevo entra enseguida", await Esperar(() => I.Escuchas.Count == 2) && await Esperar(async () => Cerca(await otro.Nivel(), -12.3)));
        I.Detener();
        Ver("se detiene y sale de las dos salas", await Esperar(async () => I.Fase == FaseIfb.Apagado &&
            await EnSala("PRUEBA-ifb-return") == 2 && await EnSala("PRUEBA-ifb-cue") == 1), $"{await EnSala("PRUEBA-ifb-return")} y {await EnSala("PRUEBA-ifb-cue")}");
        Ver("con el medidor de la entrada en marcha", await Esperar(() => Cerca(I.Niveles.SinBajar, -13)), I.Niveles.SinBajar);
    }

    static async Task EntradaVuelve()
    {
        await AlAireYa();
        Entradas(Micro, Osee, Cable);
        Ver("avisa que se desconectó", await Esperar(() => I.Problema?.Falla == FallaIfb.EntradaPerdida && I.FaltaEntrada && I.SinSenal));
        Ver("la ruta sigue", I.Fase == FaseIfb.Publicando && I.Eleccion?.Id == "usb-1");
        Ver("«Reintentar» dice que no está", !await I.ReintentarEntrada());
        Entradas(Consola, Micro, Osee, Cable);
        Ver("vuelve sola", await Esperar(() => I.Problema is null && !I.SinSenal && Lineas("logIfbInputBack") == 1));
        I.Detener();
        await Esperar(() => I.Fase == FaseIfb.Apagado);
        Entradas(Micro);
        await Esperar(() => I.FaltaEntrada);
        I.Iniciar();
        Ver("sin la entrada elegida, inicia igual y lo avisa", await Esperar(() => I.Problema?.Falla == FallaIfb.EntradaPerdida && I.Fase == FaseIfb.Publicando));
    }

    static async Task SinPermiso()
    {
        Entradas(Consola.Replace("-10", "denied"), Micro);
        await AlAireYa();
        Ver("lo dice una franja", await Esperar(() => I.Problema?.Falla == FallaIfb.SinPermiso) && Lineas("logIfbMicDenied") == 1);
        Ver("el Cue sale igual", await Esperar(() => I.Cue == EstadoCue.Espera));
        Entradas(Consola, Micro);
        Ver("al darlo, se arregla solo", await Esperar(() => I.Problema is null));
        Entradas(Consola.Replace("-10", "failed"), Micro);
        await I.ReintentarEntrada();
        I.Elegir(Opcion("hda-1"));
        await Task.Delay(200);
        I.Elegir(Opcion("usb-1"));
        Ver("una entrada que no abre: dice el motivo", await Esperar(() => I.Problema?.Falla == FallaIfb.EntradaPerdida) && Lineas("ifbErrInput") == 1, Lineas("ifbErrInput"));
        await Task.Delay(3500);
        Ver("una sola vez", Lineas("ifbErrInput") == 1 && Lineas("logIfbInputLost") == 1);
    }

    static async Task CaeAudio()
    {
        await AlAireYa();
        using var talent = new Copia();
        await talent.Oir("PRUEBA", "ana-maria-talent-ifb");
        await Esperar(() => I.Escuchas.Count == 1);
        var r = Stopwatch.StartNew();
        Process.GetProcessById(I.PidAudio!.Value).Kill();
        Ver("se entera", await Esperar(() => I.Fase == FaseIfb.Reintentando && I.Problema?.Falla == FallaIfb.ConexionPerdida), $"{r.ElapsedMilliseconds} ms");
        Ver("vuelve sin que nadie toque nada", await Esperar(() => I.Fase == FaseIfb.Publicando && I.Problema is null), $"{r.ElapsedMilliseconds} ms");
        Ver("el Talent oye otra vez", await Esperar(async () => Cerca(await talent.Nivel(), -12.3)), $"{r.ElapsedMilliseconds} ms");
        Ver("con la misma entrada y su Talent", I.Eleccion?.Id == "usb-1" && await Esperar(() => I.Escuchas.Count == 1));
        for (var i = 0; i < 3; i++)
        {
            if (!await Esperar(() => I.PidAudio is not null)) break;
            var pid = I.PidAudio!.Value;
            Process.GetProcessById(pid).Kill();
            await Esperar(() => I.PidAudio != pid);
        }
        Ver("a la cuarta caída no insiste y lo dice", await Esperar(() => I.Fase == FaseIfb.Apagado && I.Problema?.Falla == FallaIfb.NoInicia), I.Problema?.Texto?.Texto);
        I.Iniciar();
        Ver("el operador lo puede volver a encender", await Esperar(() => I.Fase == FaseIfb.Publicando && I.Problema is null));
    }

    static async Task CaeMotor()
    {
        await AlAireYa();
        await Esperar(() => I.Cue == EstadoCue.Espera);
        using var talent = new Copia();
        await talent.Oir("PRUEBA", "ana-maria-talent-ifb");
        await Task.Delay(700);
        Process.GetProcessById(P.PidMotor!.Value).Kill();
        var n = await talent.Nivel();
        Ver("el Talent no se entera", Cerca(n, -12.3) && I.Fase == FaseIfb.Publicando, n);
        Ver("el motor vuelve y el Cue sigue disponible", await Esperar(() => P.Salud == Salud.Bien && I.Cue == EstadoCue.Espera));
    }

    static async Task CaeLiveKit()
    {
        await AlAireYa();
        _lk!.Kill();
        await _lk.WaitForExitAsync();
        Ver("avisa el corte", await Esperar(() => I.Fase is FaseIfb.Reconectando or FaseIfb.Reintentando, 15000));
        Servidor();
        Ver("vuelve solo", await Esperar(() => I.Fase == FaseIfb.Publicando, 25000));
        using var talent = new Copia();
        await talent.Oir("PRUEBA", "ana-maria-talent-ifb");
        Ver("y el Talent oye", await Esperar(async () => Cerca(await talent.Nivel(), -12.3)));
    }

    static async Task TerminaEvento()
    {
        await AlAireYa();
        await Evento(new() { ["started"] = false });
        await Administrar("DeleteRoom", "PRUEBA-ifb-return");
        // Casi siempre es al instante. Si LiveKit alcanzó a reconectar, la app lo confirma en 15 s.
        Ver("dice que terminó, y no reintenta", await Esperar(() => I.Fase == FaseIfb.Apagado && I.Problema?.Falla == FallaIfb.EventoTerminado, 20000) && !I.EsperandoEvento);
        I.AutoInicio = true;
        Ver("con el arranque solo, espera el próximo", await Esperar(() => I.EsperandoEvento));
        await Evento(new() { ["started"] = true });
        Ver("y sale con el próximo", await Esperar(() => I.Fase == FaseIfb.Publicando && I.Problema is null));
    }

    /// LiveKit puede reconectar justo cuando TallyComm borra la sala, y la vuelve a crear: la app sigue publicando sin
    /// evento. Acá la sala no se borra nunca, que es como queda en ese caso.
    static async Task TerminaSinAviso()
    {
        var (repaso, pausa) = (Ifb.Repaso, Ifb.PausaFin);
        try
        {
            (Ifb.Repaso, Ifb.PausaFin) = (3, 1500);
            await AlAireYa();
            await Evento(new() { ["started"] = false });
            await Task.Delay(3200); // al menos una pregunta contestada «no iniciado», y menos de las cuatro que hacen falta
            await Evento(new() { ["started"] = true });
            await Task.Delay(2500);
            Ver("TallyComm se reinicia: sigue al aire", I.Fase == FaseIfb.Publicando && I.Problema is null, I.Fase);
            Ifb.PausaFin = 300;
            await Evento(new() { ["started"] = false });
            Ver("terminó de verdad: se apaga y lo dice", await Esperar(() => I.Fase == FaseIfb.Apagado && I.Problema?.Falla == FallaIfb.EventoTerminado) && !I.EsperandoEvento);
            Ver("y sale de la sala", await Esperar(async () => await EnSala("PRUEBA-ifb-return") == 0));
        }
        finally
        {
            (Ifb.Repaso, Ifb.PausaFin) = (repaso, pausa);
        }
    }

    static async Task CambiaSala()
    {
        await AlAireYa();
        await P.GuardarEvento(Tc, "OTRA", Clave);
        Ver("pasa a la sala nueva", await Esperar(async () => I.Fase == FaseIfb.Publicando && await EnSala("OTRA-ifb-return") == 1));
        Ver("y deja la anterior", await Esperar(async () => await EnSala("PRUEBA-ifb-return") == 0));
    }

    static async Task OtroPuente()
    {
        await AlAireYa();
        using var otro = new Copia();
        await otro.Hablar("PRUEBA-ifb-return", "tallybridge-ifb-return", "ifb-program-minus", "ana-maria-talent-ifb");
        Ver("se apaga y lo dice", await Esperar(() => I.Fase == FaseIfb.Apagado && I.Problema?.Falla == FallaIfb.NoInicia), I.Problema?.Texto?.Texto);
        await Task.Delay(5500);
        Ver("sin pelearse por la sala", I.Fase == FaseIfb.Apagado);
    }

    static async Task ClaveMala()
    {
        await P.GuardarEvento(Tc, "PRUEBA", "otra-clave");
        await Esperar(() => P.Clave == "otra-clave");
        I.Iniciar();
        Ver("dice qué pasa", await Esperar(() => I.Problema?.Falla == FallaIfb.NoInicia && I.Fase == FaseIfb.Apagado), I.Problema?.Texto?.Texto);
        await P.GuardarEvento(Tc, "PRUEBA", Clave);
        Ver("al corregirla, la franja se va", await Esperar(() => I.Problema is null));
        I.Iniciar();
        Ver("e inicia", await Esperar(() => I.Fase == FaseIfb.Publicando));
    }

    static async Task DetieneConectando()
    {
        foreach (var ms in new[] { 0, 15, 40, 90, 160 })
        {
            I.Iniciar();
            await Task.Delay(ms);
            I.Detener();
        }
        Ver("queda apagado", await Esperar(() => I.Fase == FaseIfb.Apagado && I.Problema is null));
        await Task.Delay(1500);
        var (a, b) = (await EnSala("PRUEBA-ifb-return"), await EnSala("PRUEBA-ifb-cue"));
        Ver("y ninguna sala queda abierta", I.Fase == FaseIfb.Apagado && a == 0 && b == 0, $"{a} y {b}");
    }

    static async Task SalirAlAire()
    {
        await AlAireYa();
        await Esperar(() => I.Cue == EstadoCue.Espera);
        var r = Stopwatch.StartNew();
        I.SoltarAudio();
        P.Cerrar();
        I.Terminar();
        Ver("cierra rápido", r.ElapsedMilliseconds < 2000, $"{r.ElapsedMilliseconds} ms");
        Ver("y sale de las salas", await Esperar(async () => await EnSala("PRUEBA-ifb-return") == 0 && await EnSala("PRUEBA-ifb-cue") == 0));
    }
}
