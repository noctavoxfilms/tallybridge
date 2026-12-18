using System.Collections.Concurrent;
using System.Diagnostics;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.Json.Serialization;

namespace TallyBridge;

// El motor de la 2.0 (core/cmd/motor) como programa aparte, una línea JSON por mensaje. En Windows no
// va como DLL: el Control inteligente de aplicaciones bloquea las DLL sin firma.
public sealed class Motor : IDisposable
{
    private static readonly JsonSerializerOptions Opciones = new() { DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull };
    private readonly Process _proceso;
    private readonly ConcurrentDictionary<long, TaskCompletionSource<JsonNode?>> _pendientes = new();
    private readonly object _escribir = new();
    private long _siguiente;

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

    public Task<JsonNode?> Llamar(string metodo, object? args = null)
    {
        var id = Interlocked.Increment(ref _siguiente);
        var tcs = new TaskCompletionSource<JsonNode?>(TaskCreationOptions.RunContinuationsAsynchronously);
        _pendientes[id] = tcs;
        var linea = JsonSerializer.Serialize(new Pedido(id, metodo, args), Opciones);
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
            _proceso.StandardInput.Close(); // el motor apaga el tally y sale
            if (!_proceso.WaitForExit(4000)) _proceso.Kill();
        }
        catch
        {
        }
    }

    private sealed record Pedido(
        [property: JsonPropertyName("id")] long Id,
        [property: JsonPropertyName("method")] string Method,
        [property: JsonPropertyName("args")] object? Args);
}

public sealed class MotorException(string mensaje) : Exception(mensaje);
