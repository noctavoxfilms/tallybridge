using System.Collections.Concurrent;
using System.Diagnostics;
using System.Text;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace TallyBridge;

// El motor de la 2.0 (core/cmd/motor) como programa aparte, una línea JSON por mensaje. En Windows no
// va como DLL: el Control inteligente de aplicaciones bloquea las DLL sin firma. Los mensajes se arman
// con JsonNode (sin reflexión), porque la app va compilada a código nativo.
//
// El audio del IFB (windows/ifb, tallybridge-ifb.exe) es otro programa con el mismo protocolo: también se abre con
// esta clase.
//
// Si el programa termina solo (una falla que Go no puede recuperar, el antivirus), se avisa con Cerrado:
// Puente abre otro y sigue. Al cerrarlo la app (Dispose) no se avisa.
public sealed class Motor : IDisposable
{
    public const string Principal = "tallybridge-motor.exe", Audio = "tallybridge-ifb.exe";

    private readonly Process _proceso;
    private readonly string _nombre;
    private readonly ConcurrentDictionary<long, TaskCompletionSource<JsonNode?>> _pendientes = new();
    private readonly object _escribir = new();
    private long _siguiente;
    private volatile bool _cerrando;
    private volatile bool _muerto;

    public event Action<JsonNode>? Evento;
    /// El motor terminó sin que se lo pidieran, con su código de salida (null si no se sabe).
    public event Action<int?>? Cerrado;

    public Motor(string archivo, params string[] argumentos)
    {
        _nombre = archivo == Audio ? "audio" : "motor";
        var exe = Path.Combine(AppContext.BaseDirectory, archivo);
        var psi = new ProcessStartInfo(exe)
        {
            UseShellExecute = false,
            RedirectStandardInput = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            CreateNoWindow = true,
            StandardOutputEncoding = Encoding.UTF8,
            StandardErrorEncoding = Encoding.UTF8,
            StandardInputEncoding = new UTF8Encoding(false),
        };
        foreach (var a in argumentos) psi.ArgumentList.Add(a);
        _proceso = Process.Start(psi) ?? throw new InvalidOperationException(archivo);
    }

    /// Empieza a leer lo que manda el motor. Aparte del constructor: así Evento y Cerrado ya tienen quien los
    /// atienda y no se pierde lo primero que dice (que no pudo leer la configuración, por ejemplo).
    public void Escuchar()
    {
        _ = Task.Run(LeerRespuestas);
        _ = Task.Run(async () =>
        {
            while (await _proceso.StandardError.ReadLineAsync() is string linea)
                Prueba.Anotar($"{_nombre} (stderr): {SinToken(linea)}");
        });
    }

    public int Pid => _proceso.Id;

    /// LiveKit escribe la dirección completa en algunos errores, con el permiso de la sala: no va a ningún registro.
    private static string SinToken(string s) => Token.Replace(s, "access_token=…");
    private static readonly Regex Token = new(@"access_token=[^&\s""']+");

    private async Task LeerRespuestas()
    {
        try
        {
            await Leer();
        }
        catch (Exception ex)
        {
            Prueba.Anotar($"{_nombre}: lectura cortada: {ex.Message}");
        }
        // Se acabó la salida del motor: terminó. Primero la marca y después las llamadas que esperaban, así
        // ninguna queda esperando para siempre (Llamar mira la marca después de anotarse).
        _muerto = true;
        foreach (var id in _pendientes.Keys)
            if (_pendientes.TryRemove(id, out var t)) t.TrySetException(new MotorException(MotorException.Falla));
        if (_cerrando) return;
        int? codigo = null;
        try
        {
            if (!_proceso.WaitForExit(2000)) _proceso.Kill(); // sin su salida no sirve: que no quede suelto
            else codigo = _proceso.ExitCode;
        }
        catch
        {
        }
        if (_cerrando) return;
        Prueba.Anotar($"{_nombre}: se cerró solo (código {codigo?.ToString() ?? "?"})");
        Cerrado?.Invoke(codigo);
    }

    private async Task Leer()
    {
        while (await _proceso.StandardOutput.ReadLineAsync() is string linea)
        {
            JsonNode? n;
            try { n = JsonNode.Parse(linea); } catch { continue; }
            if (n is null) continue;
            if (n["event"] is JsonNode ev)
            {
                // Al salir la ventana ya no está: lo que hace el motor (apagar el tally) queda en el registro
                // de prueba. Sus mensajes nunca llevan la clave de la API.
                if (_cerrando && ev["type"]?.GetValue<string>() == "log")
                    Prueba.Anotar("motor al salir: " + ev["data"]?["msg"]?.GetValue<string>());
                Evento?.Invoke(ev);
                continue;
            }
            var id = n["id"]?.GetValue<long>() ?? 0;
            if (!_pendientes.TryRemove(id, out var tcs)) continue;
            if (n["ok"]?.GetValue<bool>() == true) tcs.TrySetResult(n["result"]);
            else tcs.TrySetException(new MotorException(SinToken(J.Str(n["error"]) ?? "Error del motor"), J.Str(n["kind"])));
        }
    }

    public Task<JsonNode?> Llamar(string metodo, JsonObject? args = null)
    {
        var id = Interlocked.Increment(ref _siguiente);
        var tcs = new TaskCompletionSource<JsonNode?>(TaskCreationOptions.RunContinuationsAsynchronously);
        _pendientes[id] = tcs;
        var pedido = new JsonObject { ["id"] = id, ["method"] = metodo };
        if (args is not null) pedido["args"] = args;
        var linea = pedido.ToJsonString();
        try
        {
            if (_muerto) throw new MotorException(MotorException.Falla);
            lock (_escribir)
            {
                _proceso.StandardInput.WriteLine(linea);
                _proceso.StandardInput.Flush();
            }
        }
        catch (Exception)
        {
            // El motor acaba de terminar (la tubería está rota): Cerrado llega enseguida.
            _pendientes.TryRemove(id, out _);
            throw new MotorException(MotorException.Falla);
        }
        if (_muerto && _pendientes.TryRemove(id, out _)) throw new MotorException(MotorException.Falla);
        return tcs.Task;
    }

    /// Le avisa que termine, sin esperarlo: al salir, el motor y el audio cierran a la vez.
    public void Soltar()
    {
        _cerrando = true;
        try { _proceso.StandardInput.Close(); } catch { }
    }

    public void Dispose()
    {
        try
        {
            Soltar(); // el motor apaga el tally y sale
            if (!_proceso.WaitForExit(4000)) _proceso.Kill();
            Prueba.Anotar($"{_nombre} cerrado (código {(_proceso.HasExited ? _proceso.ExitCode : -1)})");
        }
        catch
        {
        }
    }
}

public sealed class MotorException(string mensaje, string? tipo = null) : Exception(mensaje)
{
    /// Qué clase de error es, si el programa lo dice (las entradas de audio: notFound, denied o failed).
    public string? Tipo => tipo;

    /// El motor no está o se cerró a mitad de la llamada. En español: L.Motor lo traduce con el catálogo.
    public const string Falla = "TallyBridge tuvo una falla interna";
}
