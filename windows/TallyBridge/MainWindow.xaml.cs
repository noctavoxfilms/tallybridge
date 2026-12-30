using System.Runtime.InteropServices;
using Microsoft.UI;
using Microsoft.UI.Text;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Automation.Peers;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Documents;
using Microsoft.UI.Xaml.Input;
using Windows.Graphics;
using Windows.System;

namespace TallyBridge;

// La ventana: barra de título (con el fondo Mica de Windows), la ruta del tally, la del IFB a la derecha y la barra de
// actividad abajo. Diseño aprobado el 17 dic 2026 («TallyBridge 2.0: diseño de la pantalla principal»), igual que la
// ventana de la Mac (MainView.swift).
public sealed partial class MainWindow : Window
{
    private readonly Puente _p;
    private readonly Ventanas _ventanas;
    private readonly VistaTally _tally;
    private readonly Ifb _ifb;
    private readonly VistaIfb _vistaIfb;
    private readonly Grid _rutas = new() { Background = TB.P(TB.Bg) };
    private FallaIfb? _ifbAvisado;
    private readonly string _version;
    private bool _armada;
    private Salud _saludAvisada = Salud.Bien;
    private bool _compacta;
    private readonly nint _hwnd;
    private Bandeja? _bandeja;
    private readonly MenuBandeja _menu;
    private bool _saliendo;

    private readonly Grid _arrastre = new() { Background = TB.P(Colors.Transparent) };
    private readonly ColumnDefinition _margenBotones = new() { Width = new GridLength(140) };
    private readonly Button _botonEvento = new() { VerticalAlignment = VerticalAlignment.Center, Margin = new Thickness(0, 0, 6, 0) };
    private readonly Button _botonAjustes = new() { VerticalAlignment = VerticalAlignment.Center, Padding = new Thickness(9, 7, 9, 7) };
    private readonly StackPanel _lineas = new() { Orientation = Orientation.Horizontal, Spacing = 10, VerticalAlignment = VerticalAlignment.Center };
    private readonly Grid _actividad = new();
    private readonly Button _botonRegistro = new() { VerticalAlignment = VerticalAlignment.Center, FontSize = 13, Padding = new Thickness(10, 3, 10, 4) };
    private string _firmaEvento = "\u0000";
    private string _firmaActividad = "\u0000";

    public MainWindow()
    {
        InitializeComponent();
        var v = typeof(App).Assembly.GetName().Version;
        _version = v is null ? "2.0.0" : $"{v.Major}.{v.Minor}.{v.Build}";
        _p = new Puente(accion => DispatcherQueue.TryEnqueue(() => accion()));
        _ventanas = new Ventanas(_p, Raiz, _version) { Salir = Salir };
        _tally = new VistaTally(_p, _ventanas);
        _ifb = new Ifb(_p, accion => DispatcherQueue.TryEnqueue(() => accion()));
        _vistaIfb = new VistaIfb(_ifb, _p, _ventanas);
        _hwnd = WinRT.Interop.WindowNative.GetWindowHandle(this);
        Armar();
        PrepararVentana();
        _menu = new MenuBandeja(_p, _ifb, Mostrar, () =>
        {
            Mostrar();
            _ventanas.Ajustes();
        }, Salir);
        // Los mensajes del ícono llegan en medio del bucle de Windows: lo que hacen va a la cola de la ventana.
        _bandeja = new Bandeja(_hwnd,
            (x, y) => DispatcherQueue.TryEnqueue(() =>
            {
                // Sin motor no hay textos para el menú: se muestra la ventana, que dice qué pasa.
                if (Listo) _menu.Abrir(x, y, _bandeja?.Lugar());
                else Mostrar();
            }),
            () => DispatcherQueue.TryEnqueue(Mostrar));
        _menu.CambioVisible += abierto =>
        {
            _bandeja?.MostrarAyuda(!abierto);
            _ifb.MenuAbierto = abierto;
        };
        _bandeja.TerminaSesion = () =>
        {
            // Windows se apaga o cierra la sesión con la app abierta: se apaga el tally antes de que la termine.
            Prueba.Anotar("Windows cierra la sesión");
            _saliendo = true;
            GuardarLugar();
            CerrarProgramas();
        };
        _p.Cambio += Actualizar;
        _ifb.Cambio += ActualizarIfb;
        Idioma.Cambio += Rearmar;
        Raiz.SizeChanged += (_, e) => AlCambiarTamano(e.NewSize.Width);
        AppWindow.Closing += (_, e) =>
        {
            if (_saliendo) return;
            // Cerrar la ventana no corta nada (ELE-10, como en la Mac): el tally sigue y la app queda en la
            // bandeja. Para salir: «Salir de TallyBridge» en el menú del ícono.
            e.Cancel = true;
            // Si el motor no abrió ni una vez no hay nada que siga: la X cierra la app.
            if (Listo) Ocultar();
            else DispatcherQueue.TryEnqueue(Salir);
        };
        Closed += (_, _) =>
        {
            Prueba.Anotar("ventana cerrada");
            _bandeja?.Dispose();
            _bandeja = null;
            CerrarProgramas();
        };
        _ = Empezar();
    }

    private void PrepararVentana()
    {
        ExtendsContentIntoTitleBar = true;
        SetTitleBar(_arrastre);
        AppWindow.Title = "TallyBridge";
        AppWindow.SetIcon(Path.Combine(AppContext.BaseDirectory, "Assets", "TallyBridge.ico"));
        var tb = AppWindow.TitleBar;
        tb.PreferredHeightOption = TitleBarHeightOption.Tall;
        tb.ButtonBackgroundColor = Colors.Transparent;
        tb.ButtonInactiveBackgroundColor = Colors.Transparent;
        tb.ButtonForegroundColor = Colors.White;
        tb.ButtonInactiveForegroundColor = TB.Txt3;
        tb.ButtonHoverBackgroundColor = TB.S2;
        tb.ButtonHoverForegroundColor = Colors.White;
        tb.ButtonPressedBackgroundColor = TB.B1;
        tb.ButtonPressedForegroundColor = Colors.White;

        // 1200 × 760 como en la Mac, sin pasarse de la pantalla; también sirve chica (600 × 460).
        var escala = Nativo.GetDpiForWindow(_hwnd) / 96.0;
        if (escala <= 0) escala = 1;
        var area = DisplayArea.GetFromWindowId(AppWindow.Id, DisplayAreaFallback.Primary).WorkArea;
        var ancho = Math.Min((int)(1200 * escala), (int)(area.Width * 0.94));
        var alto = Math.Min((int)(760 * escala), (int)(area.Height * 0.94));
        var lugar = new RectInt32(area.X + (area.Width - ancho) / 2, area.Y + (area.Height - alto) / 2, ancho, alto);
        AppWindow.MoveAndResize(LugarGuardado(escala) ?? lugar);
        _marco.PreferredMinimumWidth = (int)(600 * escala);
        _marco.PreferredMinimumHeight = (int)(460 * escala);
        AppWindow.SetPresenter(_marco);

        // Recuerda tamaño y posición (ELE-07): al mover o cambiar el tamaño (400 ms después), al ocultar y al salir.
        _guardarLugar = DispatcherQueue.CreateTimer();
        _guardarLugar.Interval = TimeSpan.FromMilliseconds(400);
        _guardarLugar.IsRepeating = false;
        _guardarLugar.Tick += (_, _) => GuardarLugar();
        AppWindow.Changed += (_, e) =>
        {
            if (e.DidPositionChange || e.DidSizeChange) _guardarLugar.Start();
            _ifb.Visible = SeVe;
        };
    }

    private Microsoft.UI.Dispatching.DispatcherQueueTimer? _guardarLugar;

    /// Lo que maneja el marco de la ventana (mínimo, minimizada, maximizada). Se crea acá: compilada con Native AOT,
    /// «AppWindow.Presenter is OverlappedPresenter» da falso, y sin aviso no había mínimo ni se sabía si estaba minimizada.
    private readonly OverlappedPresenter _marco = OverlappedPresenter.Create();

    /// El tamaño y la posición de la última vez, si todavía caen en alguna pantalla conectada (si se desconectó
    /// un monitor, la ventana no abre fuera de la vista). Nunca más grande que esa pantalla ni más chica que el mínimo.
    private RectInt32? LugarGuardado(double escala)
    {
        var partes = (Ajustes.Leer("ventana") ?? "").Split(',');
        if (partes.Length != 4 || !partes.All(x => int.TryParse(x, out _))) return null;
        var v = partes.Select(int.Parse).ToArray();
        RectInt32 r = new(v[0], v[1], v[2], v[3]);
        // Por índice: recorrer la lista de FindAll con foreach falla en algunas versiones del SDK.
        var pantallas = DisplayArea.FindAll();
        for (var i = 0; i < pantallas.Count; i++)
        {
            var a = pantallas[i].WorkArea;
            // Basta con que se vea un pedazo de la barra de título (100 × 40) en esa pantalla.
            var x1 = Math.Max(r.X, a.X); var x2 = Math.Min(r.X + r.Width, a.X + a.Width);
            var y1 = Math.Max(r.Y, a.Y); var y2 = Math.Min(r.Y + 40, a.Y + a.Height);
            if (x2 - x1 < 100 || y2 - y1 < 20) continue;
            var ancho = Math.Clamp(r.Width, (int)(600 * escala), a.Width);
            var alto = Math.Clamp(r.Height, (int)(460 * escala), a.Height);
            var x = Math.Clamp(r.X, a.X, a.X + a.Width - ancho);
            var y = Math.Clamp(r.Y, a.Y, a.Y + a.Height - alto);
            return new RectInt32(x, y, ancho, alto);
        }
        return null;
    }

    /// Guarda el tamaño normal: minimizada o maximizada no se guarda (como la 1.5).
    private void GuardarLugar()
    {
        if (!AppWindow.IsVisible) return;
        if (_marco.State != OverlappedPresenterState.Restored) return;
        var p = AppWindow.Position;
        var t = AppWindow.Size;
        if (t.Width <= 0 || t.Height <= 0) return;
        var valor = $"{p.X},{p.Y},{t.Width},{t.Height}";
        if (Ajustes.Leer("ventana") != valor) Ajustes.Guardar("ventana", valor);
    }

    private void Armar()
    {
        Raiz.RowDefinitions.Add(new RowDefinition { Height = new GridLength(48) });
        Raiz.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
        Raiz.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });

        // Barra de título: la marca (se arrastra la ventana desde ahí), el evento y los ajustes.
        var barra = new Grid();
        barra.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        barra.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        barra.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        barra.ColumnDefinitions.Add(_margenBotones);
        _arrastre.Children.Add(MarcaTallyBridge());
        barra.Children.Add(_arrastre);
        _botonEvento.Click += (_, _) => _ventanas.Evento();
        _botonEvento.KeyboardAccelerators.Add(new KeyboardAccelerator { Key = VirtualKey.E, Modifiers = VirtualKeyModifiers.Control });
        Grid.SetColumn(_botonEvento, 1);
        barra.Children.Add(_botonEvento);
        _botonAjustes.Content = new FontIcon { Glyph = "\uE713", FontSize = 16 };
        _botonAjustes.Click += (_, _) => _ventanas.Ajustes();
        Grid.SetColumn(_botonAjustes, 2);
        barra.Children.Add(_botonAjustes);
        Raiz.Children.Add(barra);

        // Una zona propia para los lectores de pantalla (y otra, la actividad): sin eso, al rearmar las rutas para la
        // ventana angosta, Windows perdía todo lo que viene después y «Registro» dejaba de existir para ellos.
        AutomationProperties.SetLandmarkType(_rutas, AutomationLandmarkType.Main);
        Grid.SetRow(_rutas, 1);
        Raiz.Children.Add(_rutas);
        ArmarRutas();

        // Actividad: las últimas líneas del registro y el botón del registro completo.
        var actividad = _actividad;
        actividad.Height = 38;
        actividad.Background = TB.P(TB.Barra);
        actividad.BorderBrush = TB.P(TB.S2);
        actividad.BorderThickness = new Thickness(0, 1, 0, 0);
        actividad.Padding = new Thickness(20, 0, 14, 0);
        actividad.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        actividad.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        actividad.Children.Add(_lineas);
        _botonRegistro.Click += (_, _) => _ventanas.Registro();
        _botonRegistro.KeyboardAccelerators.Add(new KeyboardAccelerator
        {
            Key = VirtualKey.L,
            Modifiers = VirtualKeyModifiers.Control | VirtualKeyModifiers.Shift,
        });
        Grid.SetColumn(_botonRegistro, 1);
        actividad.Children.Add(_botonRegistro);
        Grid.SetRow(actividad, 2);
        Raiz.Children.Add(actividad);
        VerBotones(false);
    }

    private readonly List<Panel> _cajas = new();
    private readonly List<ScrollViewer> _desplazables = new();

    /// Las dos rutas: lado a lado (el IFB, 400 px a la derecha) o, en la ventana angosta, una debajo de la otra. Las
    /// franjas de falla quedan siempre arriba, a la vista; lo demás se desplaza.
    private void ArmarRutas()
    {
        // Un control tiene un solo lugar: primero se sacan de donde estaban.
        foreach (var d in _desplazables) d.Content = null;
        foreach (var c in _cajas) c.Children.Clear();
        _desplazables.Clear();
        _cajas.Clear();
        _rutas.Children.Clear();
        _rutas.ColumnDefinitions.Clear();
        if (_compacta)
        {
            var franjas = Caja(new StackPanel(), _tally.Franjas, _vistaIfb.Franjas);
            var todo = Caja(new StackPanel(), _tally.Contenido, TB.Linea(), _vistaIfb.Contenido, _vistaIfb.Botones);
            _rutas.Children.Add(Ruta(franjas, todo, null));
            return;
        }
        _rutas.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        _rutas.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1) });
        _rutas.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(400) });
        _rutas.Children.Add(Ruta(_tally.Franjas, _tally.Contenido, null));
        var linea = new Border { Background = TB.P(TB.S2) };
        Grid.SetColumn(linea, 1);
        _rutas.Children.Add(linea);
        var ifb = Ruta(_vistaIfb.Franjas, _vistaIfb.Contenido, _vistaIfb.Botones);
        Grid.SetColumn(ifb, 2);
        _rutas.Children.Add(ifb);
    }

    private T Caja<T>(T caja, params UIElement[] hijos) where T : Panel
    {
        _cajas.Add(caja);
        foreach (var h in hijos) caja.Children.Add(h);
        return caja;
    }

    private Grid Ruta(FrameworkElement franjas, FrameworkElement contenido, FrameworkElement? pie)
    {
        var desplazar = new ScrollViewer { Content = contenido, HorizontalScrollMode = ScrollMode.Disabled };
        _desplazables.Add(desplazar);
        Grid.SetRow(franjas, 0);
        Grid.SetRow(desplazar, 1);
        var g = Caja(new Grid(), franjas, desplazar);
        g.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        g.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
        g.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        if (pie is null) return g;
        Grid.SetRow(pie, 2);
        g.Children.Add(pie);
        return g;
    }

    /// Los botones de la sala, los ajustes y el registro: aparecen con los textos, que manda el motor.
    private void VerBotones(bool ver)
    {
        foreach (var b in new[] { _botonEvento, _botonAjustes, _botonRegistro })
            b.Visibility = ver ? Visibility.Visible : Visibility.Collapsed;
    }

    /// TALLY en blanco y BRIDGE en rojo, como la marca de la 1.5, y la versión.
    private FrameworkElement MarcaTallyBridge()
    {
        var panel = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8, Margin = new Thickness(18, 0, 0, 0), VerticalAlignment = VerticalAlignment.Center };
        var marca = new TextBlock
        {
            FontSize = 21,
            FontFamily = TB.Titulo(),
            FontWeight = FontWeights.Black,
            CharacterSpacing = TB.Espaciado(21 * 0.08, 21),
            VerticalAlignment = VerticalAlignment.Center,
        };
        marca.Inlines.Add(new Run { Text = "TALLY", Foreground = TB.P(Colors.White) });
        marca.Inlines.Add(new Run { Text = "BRIDGE", Foreground = TB.P(TB.Red) });
        AutomationProperties.SetName(marca, "TallyBridge");
        panel.Children.Add(marca);
        var version = TB.Texto(_version, 12, TB.Txt2);
        version.VerticalAlignment = VerticalAlignment.Center;
        panel.Children.Add(version);
        return panel;
    }

    private async Task Empezar()
    {
        Prueba.Anotar($"ventana abierta (.NET {Environment.Version}, {RuntimeInformation.OSDescription})");
        try
        {
            await _p.Empezar(_version);
            Actualizar();
            Prueba.Anotar("pantalla lista: " + (_p.Operando ? "en operación, " + _p.MarcaActual.Id : "sin switcher") +
                          $", idioma {Idioma.Codigo}, compacta {_compacta}");
        }
        catch (Exception ex)
        {
            Prueba.Anotar("falló: " + ex);
            _tally.Contenido.Children.Clear();
            _tally.Contenido.Children.Add(TB.Texto("TallyBridge: " + ex.Message, 15, TB.Orange));
        }
    }

    /// Los textos vienen del motor: hasta que lleguen no hay ventana que armar.
    private static bool Listo => Idioma.Cargado;

    private void Actualizar()
    {
        if (!Listo)
        {
            if (_p.Salud == Salud.SinMotor) MostrarSinMotor();
            return;
        }
        if (!_armada)
        {
            Rearmar();
            _ifb.Visible = SeVe;
            _ifb.Empezar();
            return;
        }
        AvisarFalla();
        _tally.Actualizar();
        _vistaIfb.Actualizar();
        ActualizarEvento();
        ActualizarActividad();
        ActualizarBandeja();
    }

    private void ActualizarIfb()
    {
        if (!_armada) return;
        AvisarFallaIfb();
        _vistaIfb.Actualizar();
    }

    /// La ventana está a la vista: los medidores se mueven y se abre la entrada elegida aunque el IFB esté apagado.
    private bool SeVe => AppWindow.IsVisible && _marco.State != OverlappedPresenterState.Minimized;

    /// Al salir: el audio sale de sus salas y el motor apaga las cámaras que encendió TallyBridge (ELE-13), a la vez.
    private void CerrarProgramas()
    {
        _ifb.SoltarAudio();
        _p.Cerrar();
        _ifb.Terminar();
    }

    /// El motor no abrió ni una vez (falta el archivo o Windows lo bloquea): tampoco hay catálogo, así que
    /// estos textos van acá (ELE-04).
    private void MostrarSinMotor()
    {
        var es = Idioma.Codigo == "es";
        _tally.Contenido.Children.Clear();
        _tally.Contenido.Padding = new Thickness(24, 20, 24, 20);
        _tally.Contenido.Children.Add(TB.Texto(es ? "TallyBridge no pudo arrancar" : "TallyBridge couldn't start", 22, null, FontWeights.Bold));
        _tally.Contenido.Children.Add(TB.Texto(es
            ? "No se abrió tallybridge-motor.exe, el programa que habla con la switcher. Puede que el antivirus lo haya bloqueado o borrado. Si pasa otra vez, instala TallyBridge de nuevo."
            : "tallybridge-motor.exe, the program that talks to the switcher, didn't open. The antivirus may have blocked or deleted it. If it happens again, reinstall TallyBridge.", 15));
        _tally.Contenido.Children.Add(TB.Texto(_p.ErrorAlAbrir, 13, TB.Txt2));
        _tally.Contenido.Children.Add(TB.Boton(es ? "Reintentar" : "Try again", _p.ReabrirMotor));
    }

    // MARK: Bandeja

    /// Si el tally se detuvo con la ventana oculta o minimizada, una notificación: el color del ícono solo no
    /// alcanza (Windows 11 lo guarda entre los ocultos).
    private void AvisarFalla()
    {
        if (_p.Salud == _saludAvisada) return;
        _saludAvisada = _p.Salud;
        Prueba.Anotar("motor: " + _p.Salud);
        if (_p.Salud is not (Salud.Detenido or Salud.SinMotor)) return;
        if (!SeVe) _bandeja?.Avisar(L.T("ui.tallyStopped"), L.T("ui.tallyStoppedText"));
    }

    /// Lo mismo con el IFB: el Talent dejó de oír algo y nadie está mirando la ventana.
    private void AvisarFallaIfb()
    {
        var falla = _ifb.Problema?.Falla;
        if (falla == _ifbAvisado) return;
        _ifbAvisado = falla;
        if (falla is null or FallaIfb.EventoTerminado || SeVe) return;
        _bandeja?.Avisar("IFB", VistaIfb.TextoFranja(_ifb.Problema) ?? "");
    }

    /// El color del ícono y su texto de ayuda: estado de la switcher, lo que está al aire y la sala.
    private void ActualizarBandeja()
    {
        var detenido = _p.Salud is Salud.Detenido or Salud.SinMotor;
        var estado = detenido || _p.Operando && !_p.Conectada ? EstadoBandeja.Falla
            : _p.Conectada && _p.CamsPgm.Count > 0 ? EstadoBandeja.Aire
            : _p.Conectada ? EstadoBandeja.Conectada
            : EstadoBandeja.Libre;
        var lineas = new List<string>
        {
            "TallyBridge",
            estado switch
            {
                EstadoBandeja.Falla => L.T(detenido ? "ui.tallyStopped" : "ui.reconnecting"),
                EstadoBandeja.Libre => L.T("ui.noSwitcher"),
                _ => L.T("ui.connectedShort") + ": " + _p.NombreEquipo,
            },
        };
        if (estado == EstadoBandeja.Aire) lineas.Add(L.T("ui.onAir") + ": " + string.Join(", ", _p.CamsPgm.Select(c => "CAM " + c)));
        lineas.Add(_p.Sala.Length > 0 ? L.T("ui.room") + " " + _p.Sala : L.T("ui.noEvent"));
        _bandeja?.Actualizar(estado, string.Join("\n", lineas));
    }

    /// Oculta la ventana; la app sigue en la bandeja. La primera vez lo avisa.
    private void Ocultar()
    {
        GuardarLugar();
        AppWindow.Hide();
        Prueba.Anotar("ventana oculta en la bandeja");
        if (Ajustes.Leer("avisoBandeja") != "1" && Listo)
        {
            _bandeja?.Avisar(L.T("ui.trayRunningTitle"), L.T("ui.trayRunning"));
            Ajustes.Guardar("avisoBandeja", "1");
        }
    }

    /// Muestra la ventana y la trae al frente (desde la bandeja o al abrir otra copia de la app).
    private void Mostrar()
    {
        if (_saliendo) return;
        if (_marco.State == OverlappedPresenterState.Minimized) _marco.Restore();
        AppWindow.Show();
        Activate();
        Nativo.SetForegroundWindow(_hwnd);
        Prueba.Anotar("ventana al frente");
    }

    /// «Salir de TallyBridge»: el motor apaga las cámaras que encendió (ELE-13) y la app se cierra.
    private void Salir()
    {
        if (_saliendo) return;
        _saliendo = true;
        Prueba.Anotar("salir");
        GuardarLugar();
        _menu.Destruir();
        _bandeja?.Dispose();
        _bandeja = null;
        AppWindow.Hide();
        CerrarProgramas();
        Close();
        Application.Current.Exit();
    }

    private void Rearmar()
    {
        if (!Listo) return;
        _armada = true;
        VerBotones(true);
        _firmaEvento = "\u0000";
        _firmaActividad = "\u0000";
        _tally.Compacta = _compacta;
        _tally.Rearmar();
        _vistaIfb.Compacta = _compacta;
        _vistaIfb.Rearmar();
        ToolTipService.SetToolTip(_botonAjustes, L.T("ui.settings"));
        AutomationProperties.SetName(_botonAjustes, L.T("ui.settings"));
        AutomationProperties.SetName(_actividad, L.T("ui.activityLog"));
        ActualizarEvento();
        ActualizarActividad();
        ActualizarBandeja();
    }

    private void AlCambiarTamano(double ancho)
    {
        var escala = Raiz.XamlRoot?.RasterizationScale ?? 1;
        _margenBotones.Width = new GridLength(Math.Max(0, AppWindow.TitleBar.RightInset / escala));
        var compacta = ancho < TB.AnchoAmplio;
        if (compacta == _compacta) return;
        _compacta = compacta;
        ArmarRutas();
        if (!_armada) return;
        _tally.Compacta = _compacta;
        _tally.Rearmar();
        _vistaIfb.Compacta = _compacta;
        _firmaActividad = "\u0000"; // muestra una línea o dos
        ActualizarActividad();
    }

    /// El evento de TallyComm, arriba: la sala, o «Sin evento». Abre el diálogo del evento.
    private void ActualizarEvento()
    {
        var firma = _p.Sala + "|" + Idioma.Codigo;
        if (firma == _firmaEvento) return;
        _firmaEvento = firma;
        if (_p.Sala.Length == 0)
        {
            _botonEvento.Content = L.T("ui.noEvent");
        }
        else
        {
            var c = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
            var etiqueta = TB.Texto(L.T("ui.room"), 14, TB.Txt2);
            etiqueta.VerticalAlignment = VerticalAlignment.Center;
            c.Children.Add(etiqueta);
            var sala = TB.TextoMono(_p.Sala, 15);
            sala.VerticalAlignment = VerticalAlignment.Center;
            c.Children.Add(sala);
            _botonEvento.Content = c;
        }
        ToolTipService.SetToolTip(_botonEvento, L.T("ui.eventHelp"));
        AutomationProperties.SetName(_botonEvento, _p.Sala.Length == 0 ? L.T("ui.noEvent") : L.T("ui.room") + " " + _p.Sala);
    }

    private void ActualizarActividad()
    {
        var cuantas = _compacta ? 1 : 2;
        var ultimas = _p.Registro.Skip(Math.Max(0, _p.Registro.Count - cuantas)).Reverse().ToList();
        var firma = _p.Registro.Count + "|" + Idioma.Codigo + "|" + cuantas + "|" +
                    string.Join("|", ultimas.Select(l => l.Fecha.Ticks + l.Mensaje));
        if (firma == _firmaActividad) return;
        _firmaActividad = firma;
        _lineas.Children.Clear();
        foreach (var l in ultimas)
        {
            var hora = TB.Texto(TB.Hora(l.Fecha), 14, TB.Txt2);
            hora.TextWrapping = TextWrapping.NoWrap;
            _lineas.Children.Add(hora);
            var texto = TB.Texto(L.Registro(l), 14, l.Tipo switch { "error" => TB.Red, "warn" => TB.Yellow, _ => Colors.White });
            texto.TextWrapping = TextWrapping.NoWrap;
            texto.TextTrimming = TextTrimming.CharacterEllipsis;
            texto.MaxWidth = _compacta ? 360 : 420;
            texto.Margin = new Thickness(0, 0, 18, 0);
            _lineas.Children.Add(texto);
        }
        _botonRegistro.Content = L.T("ui.logButton", ("n", _p.Registro.Count));
    }
}
