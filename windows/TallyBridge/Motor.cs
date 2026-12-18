using System.Collections.Concurrent;
using System.Diagnostics;
using System.Text;
using System.Text.Json.Nodes;

namespace TallyBridge;

// El motor de la 2.0 (core/cmd/motor) como programa aparte, una línea JSON por mensaje. En Windows no
// va como DLL: el Control inteligente de aplicaciones bloquea las DLL sin firma. Los mensajes se arman
// con JsonNode (sin reflexión), porque la app va compilada a código nativo.
public sealed class Motor : IDisposable
{
    private readonly Process _proceso;
    private readonly ConcurrentDictionary<long, TaskCompletionSource<JsonNode?>> _pendientes = new();
    private readonly object _escribir = new();
    private long _siguiente;
    private volatile bool _cerrando;

    public event Action<JsonNode>? Evento;

    public Motor(string version)
    {
        var exe = Path.Combine(AppContext.BaseDirectory, "tallybridge-motor.exe");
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
        psi.ArgumentList.Add("-version");
        psi.ArgumentList.Add(version);
        _proceso = Process.Start(psi) ?? throw new InvalidOperationException("No se pudo abrir el motor");
        _ = Task.Run(LeerRespuestas);
        _ = Task.Run(async () =>
        {
            while (await _proceso.StandardError.ReadLineAsync() is string linea)
                Prueba.Anotar("motor (stderr): " + linea);
        });
    }

    public int Pid => _proceso.Id;

    private async Task LeerRespuestas()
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
            else tcs.TrySetException(new MotorException(n["error"]?.GetValue<string>() ?? "Error del motor"));
        }
        foreach (var t in _pendientes.Values) t.TrySetException(new MotorException("El motor se cerró"));
    }

    public Task<JsonNode?> Llamar(string metodo, JsonObject? args = null)
    {
        var id = Interlocked.Increment(ref _siguiente);
        var tcs = new TaskCompletionSource<JsonNode?>(TaskCreationOptions.RunContinuationsAsynchronously);
        _pendientes[id] = tcs;
        var pedido = new JsonObject { ["id"] = id, ["method"] = metodo };
        if (args is not null) pedido["args"] = args;
        var linea = pedido.ToJsonString();
        lock (_escribir)
        {
            _proceso.StandardInput.WriteLine(linea);
            _proceso.StandardInput.Flush();
        }
        return tcs.Task;
    }

    public void Dispose()
    {
        try
        {
            _cerrando = true;
            _proceso.StandardInput.Close(); // el motor apaga el tally y sale
            if (!_proceso.WaitForExit(4000)) _proceso.Kill();
            Prueba.Anotar($"motor cerrado (código {(_proceso.HasExited ? _proceso.ExitCode : -1)})");
        }
        catch
        {
        }
    }
}

public sealed class MotorException(string mensaje) : Exception(mensaje);
