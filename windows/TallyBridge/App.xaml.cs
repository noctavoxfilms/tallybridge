using Microsoft.UI.Xaml;

namespace TallyBridge;

public partial class App : Application
{
    private Window? _window;
    // Una sola copia de la app (ELE-01): con dos, las dos mandarían el tally de la misma switcher.
    private static Mutex? _unica;

    public App()
    {
        InitializeComponent();
        UnhandledException += (_, e) => Prueba.Anotar("Error sin atrapar: " + e.Exception);
    }

    protected override void OnLaunched(LaunchActivatedEventArgs args)
    {
        _unica = new Mutex(true, @"Local\TallyBridge-2", out var primera);
        if (!primera)
        {
            // Ya hay una abierta (puede estar en la bandeja): se la trae al frente y esta se cierra. Le
            // pasamos el permiso de ponerse al frente, que tiene la copia que abrió la persona.
            Prueba.Anotar("ya había una copia abierta: se muestra esa");
            Nativo.AllowSetForegroundWindow(Nativo.ASFW_ANY);
            Nativo.PostMessage(Nativo.HWND_BROADCAST, Bandeja.MensajeMostrar, 0, 0);
            Exit();
            return;
        }
        // Al apagar o cerrar la sesión, Windows avisa a esta app antes de cerrar el motor (que queda en 0x280):
        // así la app alcanza a pedirle que apague el tally.
        Nativo.SetProcessShutdownParameters(0x300, 0);
        _window = new MainWindow();
        _window.Activate();
    }
}
