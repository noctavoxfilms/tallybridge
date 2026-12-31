using Microsoft.UI;
using Microsoft.UI.Text;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Documents;
using Microsoft.UI.Xaml.Media;
using Windows.Graphics;
using Windows.System;
using Windows.UI;

namespace TallyBridge;

// El menú del ícono de la bandeja: lo mismo que el de la barra de menús de la Mac (MenuBar.swift). La
// marca y la sala, la tira de las 8 cámaras en chico y Abrir TallyBridge, Desconectar la switcher,
// Ajustes… y Salir. Es una ventana chica sin barra de título, con el vidrio de los menús de Windows 11
// (acrílico), encima de todo y justo arriba del ícono. Se cierra al hacer clic afuera o con Esc.
internal sealed class MenuBandeja
{
    private const double Ancho = 320;
    private readonly Puente _p;
    private readonly Ifb _ifb;
    private readonly Action _abrir, _ajustes, _salir;
    private Window? _w;
    private nint _hwnd;
    private StackPanel? _raiz;
    private DateTime _cerrado = DateTime.MinValue;
    private string _firma = "";
    private double _alto;
    private Medidor? _barraIfb;
    private Button? _primero;
    private bool _destruyendo;
    private DateTime _abierto = DateTime.MinValue;
    private bool _reactivado;

    public MenuBandeja(Puente p, Ifb ifb, Action abrir, Action ajustes, Action salir)
    {
        _p = p;
        _abrir = abrir;
        _ajustes = ajustes;
        _salir = salir;
        _ifb = ifb;
        _p.Cambio += AlCambiar;
        _ifb.Cambio += AlCambiar;
        _ifb.CambioNiveles += () =>
        {
            if (Visible) _barraIfb?.Poner(_ifb.Niveles.Salida, _ifb.Niveles.PicoSalida, null);
        };
    }

    private void AlCambiar()
    {
        if (Visible) Rearmar();
    }

    public bool Visible => _w is not null && _w.AppWindow.IsVisible;

    /// Avisa cuando el menú se abre (true) o se cierra (false).
    public event Action<bool>? CambioVisible;

    private void Crear()
    {
        _raiz = new StackPanel { Padding = new Thickness(12) };
        var fondo = new Grid { RequestedTheme = ElementTheme.Dark };
        fondo.Children.Add(_raiz);
        fondo.KeyDown += (_, e) =>
        {
            if (e.Key == VirtualKey.Escape) Cerrar();
        };
        _w = new Window
        {
            Title = "TallyBridge",
            Content = fondo,
            SystemBackdrop = new DesktopAcrylicBackdrop(),
        };
        var aw = _w.AppWindow;
        aw.IsShownInSwitchers = false;
        // Creado acá y no convertido de aw.Presenter: ver MainWindow._marco.
        var marco = OverlappedPresenter.Create();
        marco.SetBorderAndTitleBar(true, false);
        marco.IsResizable = false;
        marco.IsMaximizable = false;
        marco.IsMinimizable = false;
        marco.IsAlwaysOnTop = true;
        aw.SetPresenter(marco);
        _hwnd = WinRT.Interop.WindowNative.GetWindowHandle(_w);
        unsafe
        {
            var esquinas = Nativo.DWMWCP_ROUND;
            Nativo.DwmSetWindowAttribute(_hwnd, Nativo.DWMWA_WINDOW_CORNER_PREFERENCE, &esquinas, sizeof(int));
        }
        _w.Activated += (_, e) =>
        {
            Prueba.Anotar($"menú: {e.WindowActivationState} a los {(DateTime.Now - _abierto).TotalMilliseconds:0} ms; al frente {Nativo.ClaseAlFrente()}");
            if (e.WindowActivationState != WindowActivationState.Deactivated) return;
            // Con el ícono entre los ocultos, Windows cierra su panel justo después del clic y le saca el
            // foco al menú recién abierto: la primera vez se recupera en lugar de cerrarse.
            if (!_reactivado && (DateTime.Now - _abierto).TotalMilliseconds < 600)
            {
                _reactivado = true;
                _w.DispatcherQueue.TryEnqueue(() =>
                {
                    if (!Visible) return;
                    _w.Activate();
                    Nativo.SetForegroundWindow(_hwnd);
                });
                return;
            }
            Cerrar();
        };
        aw.Closing += (_, e) =>
        {
            // Alt+F4 sobre el menú: se oculta, como los menús de Windows.
            if (_destruyendo) return;
            e.Cancel = true;
            Cerrar();
        };
    }

    /// Abre el menú junto al ícono (x, y: dónde se hizo clic, en píxeles de pantalla). Si ya estaba abierto,
    /// o se acaba de cerrar con ese mismo clic, se cierra: el ícono hace de interruptor.
    public void Abrir(int x, int y, Nativo.RECT? icono)
    {
        if (Visible)
        {
            Cerrar();
            return;
        }
        if ((DateTime.Now - _cerrado).TotalMilliseconds < 300) return;
        if (_w is null) Crear();
        _firma = "";
        Rearmar();

        var escala = Nativo.DpiEn(x, y) / 96.0;
        var ancho = (int)Math.Round(Ancho * escala);
        var alto = (int)Math.Round(Alto() * escala);
        var area = DisplayArea.GetFromPoint(new PointInt32(x, y), DisplayAreaFallback.Nearest).WorkArea;
        var margen = (int)Math.Round(12 * escala);
        var centro = icono is { } r ? (r.Left + r.Right) / 2 : x;
        var px = Math.Clamp(centro - ancho / 2, area.X + margen, area.X + area.Width - ancho - margen);
        // La barra de tareas abajo (lo de siempre en Windows 11) o arriba.
        var arriba = icono is { } ri ? ri.Bottom <= area.Y + 1 : y < area.Y;
        var py = arriba ? area.Y + margen : area.Y + area.Height - alto - margen;
        _w!.AppWindow.MoveAndResize(new RectInt32(px, py, ancho, alto));
        _abierto = DateTime.Now;
        _reactivado = false;
        _w.AppWindow.Show();
        _w.Activate();
        var alFrente = Nativo.SetForegroundWindow(_hwnd);
        Prueba.Anotar($"menú mostrado (al frente: {alFrente}); al frente {Nativo.ClaseAlFrente()}");
        // El primer elemento con el foco: Enter abre TallyBridge y las flechas recorren el menú.
        _primero?.Focus(FocusState.Programmatic);
        Prueba.Anotar("menú de la bandeja abierto");
        CambioVisible?.Invoke(true);
    }

    public void Cerrar()
    {
        if (!Visible) return;
        _w!.AppWindow.Hide();
        _cerrado = DateTime.Now;
        CambioVisible?.Invoke(false);
    }

    /// Para salir de la app: la ventana del menú se cierra de verdad.
    public void Destruir()
    {
        if (_w is null) return;
        var w = _w;
        _w = null;
        _destruyendo = true;
        w.Close();
    }

    // Alto fijo, en DIP: margen 12 + marca 28 + 12 + tira 40 + 12 + la fila del IFB (24, y 18 más con su medidor) + 12 +
    // elementos de 32 + separador 9 + Salir 32 + 12.
    private double Alto()
    {
        var elementos = 2 + (_p.Operando ? 1 : 0) + (_ifb.Encendido ? 1 : 0);
        var ifb = !_ifb.Encendido ? 0 : 24 + (_ifb.Publicando ? 18 : 0) + 12;
        return 12 + 28 + 12 + 40 + 12 + ifb + elementos * 32 + 9 + 32 + 12;
    }

    private void Rearmar()
    {
        if (_raiz is null) return;
        var firma = string.Join("|", Idioma.Codigo, _p.Sala, _p.Conectada, _p.Operando, _ifb.Fase, _ifb.EsperandoEvento, _ifb.Escuchas.Count,
            string.Join(",", Enumerable.Range(1, 8).Select(c => _p.Conectada ? _p.Ver(c).ToString() : "-")));
        if (firma == _firma) return;
        var cambiaAlto = _firma.Length > 0 && Visible && _alto != Alto();
        _alto = Alto();
        _firma = firma;
        _raiz.Children.Clear();

        // La marca y la sala.
        var cabeza = new Grid { Height = 28 };
        var marca = new TextBlock
        {
            FontSize = 17,
            FontFamily = TB.Titulo(),
            FontWeight = FontWeights.Black,
            CharacterSpacing = TB.Espaciado(17 * 0.08, 17),
            VerticalAlignment = VerticalAlignment.Center,
        };
        marca.Inlines.Add(new Run { Text = "TALLY", Foreground = TB.P(Colors.White) });
        marca.Inlines.Add(new Run { Text = "BRIDGE", Foreground = TB.P(TB.Red) });
        AutomationProperties.SetName(marca, "TallyBridge");
        cabeza.Children.Add(marca);
        if (_p.Sala.Length > 0)
        {
            var sala = TB.TextoMono(_p.Sala, 14);
            sala.HorizontalAlignment = HorizontalAlignment.Right;
            sala.VerticalAlignment = VerticalAlignment.Center;
            cabeza.Children.Add(sala);
        }
        _raiz.Children.Add(cabeza);

        // La tira de las 8 cámaras.
        var tira = new Grid
        {
            Height = 40,
            Margin = new Thickness(0, 12, 0, 12),
            Background = TB.P(TB.B1),
            ColumnSpacing = 1,
            CornerRadius = new CornerRadius(3),
        };
        AutomationProperties.SetName(tira, L.T("ui.stripLabel"));
        for (var cam = 1; cam <= _p.Casillas; cam++)
        {
            tira.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            var aspecto = _p.Conectada ? _p.Ver(cam) : Aspecto.Nada;
            (Color fondo, Color letra) = aspecto switch
            {
                Aspecto.Pgm => (TB.RedBg, TB.Red),
                Aspecto.Pvw => (TB.PreviewBg, TB.Preview),
                Aspecto.Libre => (TB.Celda, TB.Hex(0x9A9A9A)),
                _ => (TB.Bg, TB.Hex(0x4A4A4A)),
            };
            var celda = new Border { Background = TB.P(fondo) };
            var numero = TB.TextoTitulo(cam.ToString(), 22, TB.Peso.Black, letra);
            numero.HorizontalAlignment = HorizontalAlignment.Center;
            numero.VerticalAlignment = VerticalAlignment.Center;
            celda.Child = numero;
            AutomationProperties.SetName(celda, $"CAM {cam}: " + aspecto switch
            {
                Aspecto.Pgm => L.T("ui.onAir"),
                Aspecto.Pvw => L.T("ui.preview"),
                Aspecto.Libre => L.T("ui.free"),
                _ => L.T("ui.noInput"),
            });
            Grid.SetColumn(celda, cam - 1);
            tira.Children.Add(celda);
        }
        _raiz.Children.Add(tira);

        _barraIfb = null;
        if (_ifb.Encendido) _raiz.Children.Add(FilaIfb());

        // Lo de siempre.
        var lista = new StackPanel();
        _primero = Elemento(L.T("ui.openApp"), () => { Cerrar(); _abrir(); });
        lista.Children.Add(_primero);
        if (_ifb.Encendido) lista.Children.Add(Elemento(L.T("ui.ifbStop"), () => { Cerrar(); _ifb.Detener(); }));
        if (_p.Operando) lista.Children.Add(Elemento(L.T("ui.disconnectSwitcher"), () => { Cerrar(); _p.Desconectar(); }));
        lista.Children.Add(Elemento(L.T("ui.settingsMenu"), () => { Cerrar(); _ajustes(); }));
        lista.Children.Add(new Border { Height = 1, Margin = new Thickness(0, 4, 0, 4), Background = TB.P(TB.B1) });
        lista.Children.Add(Elemento(L.T("ui.quit"), () => { Cerrar(); _salir(); }));
        _raiz.Children.Add(lista);

        if (cambiaAlto && _w is not null)
        {
            // Apareció o se fue «Desconectar» o el IFB: el menú cambia de alto sin moverse del borde de la barra.
            var escala = Nativo.GetDpiForWindow(_hwnd) / 96.0;
            var pos = _w.AppWindow.Position;
            var tam = _w.AppWindow.Size;
            var nuevo = (int)Math.Round(_alto * escala);
            _w.AppWindow.MoveAndResize(new RectInt32(pos.X, pos.Y + tam.Height - nuevo, tam.Width, nuevo));
        }
    }

    /// El IFB en chico: su estado, cuántos Talent escuchan y lo que reciben.
    private FrameworkElement FilaIfb()
    {
        var fila = new Grid { Height = 24, ColumnSpacing = 8 };
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var titulo = TB.TextoTitulo("IFB", 16, TB.Peso.ExtraBold, null, 0.6);
        titulo.VerticalAlignment = VerticalAlignment.Center;
        fila.Children.Add(titulo);
        var luz = _ifb.Fase switch
        {
            FaseIfb.Publicando => TB.Luz(L.T("ui.ifbPublishing"), TB.Blue, Colors.Black, 12),
            FaseIfb.Reconectando => TB.Luz(L.T("ui.ifbReconnectingBlock"), TB.Orange, Colors.Black, 12),
            FaseIfb.Reintentando when !_ifb.EsperandoEvento => TB.Luz(L.T("ui.ifbReconnectingBlock"), TB.Orange, Colors.Black, 12),
            _ => TB.Luz(L.T("ui.ifbStartingBlock"), TB.S2, TB.Txt2, 12),
        };
        Grid.SetColumn(luz, 1);
        fila.Children.Add(luz);
        var pila = new StackPanel { Spacing = 6, Margin = new Thickness(0, 0, 0, 12) };
        pila.Children.Add(fila);
        if (!_ifb.Publicando) return pila;
        var cuantos = TB.Texto(L.T("ui.ifbListeningCount", ("n", _ifb.Escuchas.Count)), 13, TB.Txt2);
        cuantos.HorizontalAlignment = HorizontalAlignment.Right;
        cuantos.VerticalAlignment = VerticalAlignment.Center;
        Grid.SetColumn(cuantos, 2);
        fila.Children.Add(cuantos);
        _barraIfb = new Medidor();
        pila.Children.Add(_barraIfb.Vista);
        return pila;
    }

    private static Button Elemento(string texto, Action accion)
    {
        var b = new Button
        {
            Content = TB.Texto(texto, 14),
            Height = 32,
            Padding = new Thickness(10, 0, 10, 0),
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Left,
            VerticalContentAlignment = VerticalAlignment.Center,
        };
        TB.Colores(b, "Button", Colors.Transparent, Color.FromArgb(0x26, 255, 255, 255), Color.FromArgb(0x40, 255, 255, 255),
            Colors.White);
        b.Click += (_, _) => accion();
        return b;
    }
}
