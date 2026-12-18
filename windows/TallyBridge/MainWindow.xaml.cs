using System.Text.Json.Nodes;
using Microsoft.UI.Xaml;
using Windows.Graphics;

namespace TallyBridge;

// Prueba mínima de la 2.0 en Windows: que Windows deje abrir la ventana y el motor (Control inteligente
// de aplicaciones), que hablen entre sí y que la búsqueda encuentre switchers. No conecta nada.
public sealed partial class MainWindow : Window
{
    private Motor? _motor;
    private bool _empezo;

    public MainWindow()
    {
        InitializeComponent();
        AppWindow.Resize(new SizeInt32(900, 640));
        Activated += (_, _) =>
        {
            if (_empezo) return;
            _empezo = true;
            _ = Empezar();
        };
        Closed += (_, _) =>
        {
            Prueba.Anotar("ventana cerrada");
            _motor?.Dispose();
        };
    }

    private async Task Empezar()
    {
        Prueba.Anotar($"ventana abierta (.NET {Environment.Version}, {System.Runtime.InteropServices.RuntimeInformation.OSDescription})");
        try
        {
            _motor = new Motor("2.0.0-prueba-windows");
            _motor.Evento += ev => DispatcherQueue.TryEnqueue(() => MostrarEvento(ev));
            Prueba.Anotar($"motor abierto (proceso {_motor.Pid})");
            var st = await _motor.Llamar("status");
            var cfg = st?["config"];
            var resumen = $"Motor de la 2.0 funcionando. Switcher guardado: {cfg?["switcher"]}, sala: {cfg?["tallyRoom"]}, " +
                          $"conectado: {st?["connected"]}.";
            Estado.Text = resumen;
            Prueba.Anotar(resumen);
            Buscar.IsEnabled = true;
            await BuscarSwitchers();
        }
        catch (Exception ex)
        {
            Estado.Text = "Falló: " + ex.Message;
            Prueba.Anotar("falló: " + ex);
        }
    }

    private async void Buscar_Click(object sender, RoutedEventArgs e) => await BuscarSwitchers();

    private async Task BuscarSwitchers()
    {
        if (_motor is null) return;
        Buscar.IsEnabled = false;
        try
        {
            var r = await _motor.Llamar("discover");
            var encontrados = r?["found"]?.AsArray() ?? new JsonArray();
            var texto = $"Búsqueda: {encontrados.Count} en {r?["ms"]} ms";
            foreach (var f in encontrados) texto += $" · {f?["switcher"]} {f?["label"]} {f?["host"]}";
            Registro.Items.Insert(0, texto);
            Prueba.Anotar(texto);
        }
        catch (Exception ex)
        {
            Prueba.Anotar("búsqueda falló: " + ex.Message);
        }
        finally
        {
            Buscar.IsEnabled = true;
        }
    }

    private void MostrarEvento(JsonNode ev)
    {
        if (ev["type"]?.GetValue<string>() != "log") return;
        var msg = ev["data"]?["msg"]?.GetValue<string>() ?? "";
        Registro.Items.Insert(0, msg);
        Prueba.Anotar("registro: " + msg);
    }
}
