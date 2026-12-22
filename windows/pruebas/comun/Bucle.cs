using System.Collections.Concurrent;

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
