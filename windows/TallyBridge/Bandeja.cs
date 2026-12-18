using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace TallyBridge;

public enum EstadoBandeja { Libre, Conectada, Aire, Falla }

// El ícono de TallyBridge junto al reloj (ELE-12), el equivalente de la barra de menús de la Mac: un punto
// del color del estado (gris sin switcher, verde conectada, rojo con una cámara al aire, naranja si se
// cortó). Clic, Enter o el botón derecho abren el menú (MenuBandeja). Cerrar la ventana no corta nada:
// la app sigue acá con el tally (ELE-10, como en la Mac).
//
// Los mensajes del ícono llegan a la ventana principal (que sigue existiendo aunque esté oculta). Además:
// «TaskbarCreated» (el Explorador se reinició: el ícono se vuelve a poner) y «TallyBridge-Mostrar» (otra
// copia de la app se abrió: esta vuelve al frente y aquella se cierra, ELE-01).
internal sealed unsafe class Bandeja : IDisposable
{
    private const uint Id = 1;
    private const uint MensajeIcono = Nativo.WM_APP + 1;
    private static readonly uint MensajeTaskbar = Nativo.RegisterWindowMessage("TaskbarCreated");
    public static readonly uint MensajeMostrar = Nativo.RegisterWindowMessage("TallyBridge-Mostrar");
    /// Abre el menú de la bandeja como si se hubiera hecho clic en el ícono (para las pruebas en la laptop).
    public static readonly uint MensajeMenu = Nativo.RegisterWindowMessage("TallyBridge-MenuBandeja");

    private static Bandeja? _activa;

    private readonly nint _ventana;
    private readonly Action<int, int> _abrirMenu;
    private readonly Action _mostrar;
    private readonly Dictionary<EstadoBandeja, nint> _iconos = new();
    private EstadoBandeja _estado = EstadoBandeja.Libre;
    private string _ayuda = "TallyBridge";
    private bool _puesto;
    private bool _sinAyuda;

    /// Windows cierra la sesión o se apaga (WM_ENDSESSION). Corre en el mismo mensaje: al volver, Windows puede
    /// terminar el proceso, así que lo que haga tiene que estar hecho (apagar el tally, ELE-13).
    public Action? TerminaSesion { get; set; }

    /// abrirMenu recibe dónde se hizo clic (en píxeles de pantalla).
    public Bandeja(nint ventana, Action<int, int> abrirMenu, Action mostrar)
    {
        _ventana = ventana;
        _abrirMenu = abrirMenu;
        _mostrar = mostrar;
        _activa = this;
        Nativo.SetWindowSubclass(_ventana, &Proc, 1, 0);
        Poner();
    }

    private nint Icono(EstadoBandeja e)
    {
        if (_iconos.TryGetValue(e, out var h)) return h;
        var archivo = e switch
        {
            EstadoBandeja.Conectada => "bandeja-conectada.ico",
            EstadoBandeja.Aire => "bandeja-aire.ico",
            EstadoBandeja.Falla => "bandeja-falla.ico",
            _ => "bandeja-libre.ico",
        };
        // El tamaño chico de los íconos según los ppp de la pantalla (16 px al 100 %, 24 al 150 %…).
        var lado = Nativo.GetSystemMetricsForDpi(Nativo.SM_CXSMICON, Nativo.GetDpiForWindow(_ventana));
        if (lado <= 0) lado = 16;
        h = Nativo.LoadImage(0, Path.Combine(AppContext.BaseDirectory, "Assets", archivo), Nativo.IMAGE_ICON, lado, lado,
            Nativo.LR_LOADFROMFILE);
        if (h != 0) _iconos[e] = h;
        return h;
    }

    private Nativo.NOTIFYICONDATAW Datos(uint banderas)
    {
        var d = new Nativo.NOTIFYICONDATAW
        {
            cbSize = (uint)sizeof(Nativo.NOTIFYICONDATAW),
            hWnd = _ventana,
            uID = Id,
            uFlags = banderas,
            uCallbackMessage = MensajeIcono,
            hIcon = Icono(_estado),
        };
        Nativo.Copiar(d.szTip, 128, _sinAyuda ? "" : _ayuda);
        return d;
    }

    private void Poner()
    {
        var d = Datos(Nativo.NIF_MESSAGE | Nativo.NIF_ICON | Nativo.NIF_TIP | Nativo.NIF_SHOWTIP);
        _puesto = Nativo.Shell_NotifyIcon(Nativo.NIM_ADD, &d);
        d.uVersion = Nativo.NOTIFYICON_VERSION_4;
        Nativo.Shell_NotifyIcon(Nativo.NIM_SETVERSION, &d);
        Prueba.Anotar(_puesto ? "ícono en la bandeja" : "no se pudo poner el ícono en la bandeja");
    }

    /// Cambia el color y el texto de ayuda (solo si cambiaron).
    public void Actualizar(EstadoBandeja estado, string ayuda)
    {
        if (estado == _estado && ayuda == _ayuda) return;
        _estado = estado;
        _ayuda = ayuda;
        var d = Datos(Nativo.NIF_ICON | Nativo.NIF_TIP | (_sinAyuda ? 0u : Nativo.NIF_SHOWTIP));
        Nativo.Shell_NotifyIcon(Nativo.NIM_MODIFY, &d);
    }

    /// Con el menú abierto el texto de ayuda se apaga: si no, Windows lo pone encima del menú.
    public void MostrarAyuda(bool mostrar)
    {
        if (_sinAyuda == !mostrar) return;
        _sinAyuda = !mostrar;
        var d = Datos(Nativo.NIF_TIP | (mostrar ? Nativo.NIF_SHOWTIP : 0u));
        Nativo.Shell_NotifyIcon(Nativo.NIM_MODIFY, &d);
    }

    /// Una notificación del ícono (Windows 11 la muestra como las de cualquier app).
    public void Avisar(string titulo, string texto)
    {
        var d = Datos(Nativo.NIF_INFO);
        Nativo.Copiar(d.szInfoTitle, 64, titulo);
        Nativo.Copiar(d.szInfo, 256, texto);
        d.dwInfoFlags = Nativo.NIIF_NONE | Nativo.NIIF_RESPECT_QUIET_TIME;
        Nativo.Shell_NotifyIcon(Nativo.NIM_MODIFY, &d);
    }

    /// Dónde está el ícono en la pantalla (para abrir el menú justo encima). Null si Windows no lo dice.
    public Nativo.RECT? Lugar()
    {
        var id = new Nativo.NOTIFYICONIDENTIFIER { cbSize = (uint)sizeof(Nativo.NOTIFYICONIDENTIFIER), hWnd = _ventana, uID = Id };
        Nativo.RECT r;
        return Nativo.Shell_NotifyIconGetRect(&id, &r) == 0 ? r : null;
    }

    [UnmanagedCallersOnly(CallConvs = new[] { typeof(CallConvStdcall) })]
    private static nint Proc(nint hwnd, uint msg, nint wParam, nint lParam, nuint idSub, nuint datos)
    {
        var b = _activa;
        try
        {
            if (b is not null)
            {
                if (msg == MensajeIcono)
                {
                    var evento = (uint)Nativo.Bajo(lParam);
                    if (evento is Nativo.NIN_SELECT or Nativo.NIN_KEYSELECT or Nativo.WM_CONTEXTMENU)
                    {
                        // Con la versión 4, wParam trae dónde se hizo clic.
                        b._abrirMenu(Nativo.X(wParam), Nativo.Y(wParam));
                        return 0;
                    }
                }
                else if (msg == MensajeTaskbar && MensajeTaskbar != 0)
                {
                    b.Poner();
                }
                else if (msg == Nativo.WM_ENDSESSION && wParam != 0)
                {
                    b.TerminaSesion?.Invoke();
                    return 0;
                }
                else if (msg == MensajeMostrar && MensajeMostrar != 0)
                {
                    b._mostrar();
                    return 0;
                }
                else if (msg == MensajeMenu && MensajeMenu != 0)
                {
                    var r = b.Lugar();
                    if (r is { } l) b._abrirMenu((l.Left + l.Right) / 2, (l.Top + l.Bottom) / 2);
                    else
                    {
                        Nativo.POINT p;
                        Nativo.GetCursorPos(&p);
                        b._abrirMenu(p.X, p.Y);
                    }
                    return 0;
                }
            }
        }
        catch (Exception ex)
        {
            Prueba.Anotar("bandeja: " + ex.Message);
        }
        return Nativo.DefSubclassProc(hwnd, msg, wParam, lParam);
    }

    public void Dispose()
    {
        if (_puesto)
        {
            var d = Datos(0);
            Nativo.Shell_NotifyIcon(Nativo.NIM_DELETE, &d);
            _puesto = false;
        }
        Nativo.RemoveWindowSubclass(_ventana, &Proc, 1);
        foreach (var h in _iconos.Values) Nativo.DestroyIcon(h);
        _iconos.Clear();
        if (_activa == this) _activa = null;
    }
}
