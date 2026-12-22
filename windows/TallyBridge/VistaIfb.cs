using Microsoft.UI;
using Microsoft.UI.Text;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Automation.Peers;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Controls.Primitives;
using Microsoft.UI.Xaml.Documents;
using Microsoft.UI.Xaml.Input;
using Microsoft.UI.Xaml.Media;
using Windows.UI;

namespace TallyBridge;

// La ruta del IFB para Talent, a la derecha del tally: apagado, publicando, las fallas, el menú de entradas y los
// medidores en dBFS. Es la pantalla de mac/Sources/TallyBridge/IFBColumn.swift. Los controles se arman una sola vez (y
// al cambiar de idioma o de tamaño) y se actualizan en el lugar: así no se pierde el foco del teclado ni se cierra el
// menú de entradas cuando cambia algo, y los medidores no vuelven a armar nada.
public sealed class VistaIfb
{
    private readonly Ifb _i;
    private readonly Puente _p;
    private readonly Ventanas _ventanas;

    /// Las franjas de falla (arriba, fijas), el contenido (con desplazamiento) y los botones (abajo, siempre a la vista).
    public StackPanel Franjas { get; } = new();
    public StackPanel Contenido { get; } = new();
    public Grid Botones { get; } = new() { ColumnSpacing = 10 };

    /// La ventana angosta solo cambia los márgenes. No se vuelve a armar: se perderían el foco y el menú abierto, y
    /// cada pantalla armada de nuevo deja unos 2 MB sin soltar (medido con pruebas/estres.ps1).
    public bool Compacta
    {
        get => _compacta;
        set
        {
            if (_compacta == value) return;
            _compacta = value;
            Margenes();
            _firmaFranjas = "\u0000";
            if (_armada) Actualizar();
        }
    }

    private bool _compacta;

    private string _firmaFranjas = "\u0000", _firmaEstado = "\u0000", _firmaEscuchas = "\u0000", _firmaMenu = "\u0000";

    private readonly Border _estado = new() { VerticalAlignment = VerticalAlignment.Center, HorizontalAlignment = HorizontalAlignment.Right };
    private TextBlock _intro = null!, _entrada = null!, _detalle = null!, _esperando = null!, _sinEvento = null!;
    private Rotulo _programaNota = null!, _programaDb = null!, _cueNota = null!, _cueDb = null!;
    private Button _selector = null!, _iniciar = null!, _detener = null!;
    private ToggleButton _escuchar = null!;
    private StackPanel _cue = null!, _escuchas = null!, _apagado = null!;
    private CheckBox _auto = null!;
    private Medidor _barraPrograma = null!, _barraCue = null!;
    private Grid? _cabeza;
    private Flyout? _menu;
    private StackPanel? _opciones;
    private bool _armada;

    public VistaIfb(Ifb i, Puente p, Ventanas ventanas)
    {
        _i = i;
        _p = p;
        _ventanas = ventanas;
        _i.CambioNiveles += ActualizarNiveles;
    }

    private void Margenes()
    {
        Contenido.Spacing = Compacta ? 16 : 18;
        Contenido.Padding = Compacta ? new Thickness(18, 16, 18, 16) : new Thickness(24, 20, 24, 20);
        Botones.Padding = Compacta ? new Thickness(18, 0, 18, 16) : new Thickness(24, 12, 24, 20);
    }

    /// Vuelve a armar todo (al abrir y al cambiar de idioma).
    public void Rearmar()
    {
        _menu?.Hide();
        Armar();
        _armada = true;
        _firmaFranjas = _firmaEstado = _firmaEscuchas = "\u0000";
        Actualizar();
    }

    // MARK: Armar

    private void Armar()
    {
        Contenido.Children.Clear();
        Margenes();

        // Cabecera: el título y el estado de la ruta.
        var cabeza = new Grid { MinHeight = 30, ColumnSpacing = 12 };
        cabeza.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        cabeza.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var titulo = TB.TextoTitulo("IFB TALENT", 26, TB.Peso.ExtraBold, null, 1);
        titulo.VerticalAlignment = VerticalAlignment.Center;
        cabeza.Children.Add(titulo);
        _cabeza?.Children.Remove(_estado); // un control tiene un solo lugar
        _cabeza = cabeza;
        Grid.SetColumn(_estado, 1);
        cabeza.Children.Add(_estado);
        Contenido.Children.Add(cabeza);

        _intro = TB.Texto(L.T("ui.ifbIntro"), 15, TB.Hex(0xDDDDDD));
        Contenido.Children.Add(_intro);

        // Audio de programa: la entrada elegida, que abre el menú.
        var programa = new StackPanel { Spacing = 8 };
        programa.Children.Add(TB.Texto(L.T("ui.ifbProgramAudio"), 14, TB.Txt2));
        _entrada = UnaLinea("", 15, Colors.White, FontWeights.SemiBold);
        _detalle = UnaLinea("", 13, TB.Txt2);
        _detalle.TextWrapping = TextWrapping.Wrap;
        _detalle.MaxLines = 2;
        var textos = new StackPanel { Spacing = 1, VerticalAlignment = VerticalAlignment.Center };
        textos.Children.Add(_entrada);
        textos.Children.Add(_detalle);
        var fila = new Grid { ColumnSpacing = 10 };
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        fila.Children.Add(textos);
        var flecha = new FontIcon { Glyph = "\uE70D", FontSize = 11, Foreground = TB.P(TB.Txt2) };
        Grid.SetColumn(flecha, 1);
        fila.Children.Add(flecha);
        _selector = new Button
        {
            Content = fila,
            MinHeight = 50,
            Padding = new Thickness(12, 4, 12, 4),
            CornerRadius = new CornerRadius(3),
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Stretch,
        };
        TB.Colores(_selector, "Button", TB.S1, TB.S2, TB.B1, Colors.White);
        _selector.Click += (_, _) => AbrirMenu();
        programa.Children.Add(_selector);
        Contenido.Children.Add(programa);

        // Medidores: programa y, con la ruta al aire, el Cue. La misma escala para los dos.
        var medidores = new StackPanel { Spacing = 14 };
        _barraPrograma = new Medidor();
        _barraCue = new Medidor();
        medidores.Children.Add(FilaMedidor(L.T("ui.ifbProgram"), _barraPrograma, out _programaNota, out _programaDb));
        _cue = FilaMedidor(L.T("ui.ifbCue"), _barraCue, out _cueNota, out _cueDb);
        medidores.Children.Add(_cue);
        medidores.Children.Add(Medidor.Escala());
        Contenido.Children.Add(medidores);

        // Quién escucha (al aire) o cuándo suena (apagado).
        _escuchas = new StackPanel { Spacing = 8 };
        Contenido.Children.Add(_escuchas);
        _apagado = new StackPanel { Spacing = 8 };
        _apagado.Children.Add(TB.Texto(L.T("ui.ifbLiveOnly"), 14, TB.Hex(0xDDDDDD)));
        _auto = new CheckBox { Content = TB.Texto(L.T("ui.ifbAutoStart"), 15) };
        AutomationProperties.SetName(_auto, L.T("ui.ifbAutoStart"));
        _auto.Click += (_, _) => _i.AutoInicio = _auto.IsChecked == true;
        _apagado.Children.Add(_auto);
        _esperando = TB.Texto(L.T("ui.ifbWaitingEvent"), 14, TB.BlueText);
        _apagado.Children.Add(_esperando);
        Contenido.Children.Add(_apagado);

        ArmarBotones();
    }

    private void ArmarBotones()
    {
        Botones.Children.Clear();
        Botones.ColumnDefinitions.Clear();
        Botones.RowDefinitions.Clear();
        Botones.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        Botones.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        Botones.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        Botones.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });

        // El motivo por el que no se puede iniciar va escrito: Windows no muestra la ayuda de un botón apagado.
        _sinEvento = TB.Texto(L.T("ui.ifbNeedEvent"), 14, TB.Txt2);
        _sinEvento.Margin = new Thickness(0, 0, 0, 10);
        Grid.SetColumnSpan(_sinEvento, 2);
        Botones.Children.Add(_sinEvento);

        _iniciar = TB.BotonPrincipal(L.T("ui.ifbStart"), _i.Iniciar);
        Ancho(_iniciar);
        Grid.SetColumnSpan(_iniciar, 2);
        Botones.Children.Add(_iniciar);

        var dentro = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
        dentro.Children.Add(new FontIcon { Glyph = "\uE7F6", FontSize = 16 });
        dentro.Children.Add(new TextBlock { Text = L.T("ui.ifbListen"), FontSize = 15 });
        _escuchar = new ToggleButton { Content = dentro };
        foreach (var e in new[] { "", "PointerOver", "Pressed" })
        {
            _escuchar.Resources["ToggleButtonBackgroundChecked" + e] = TB.P(Color.FromArgb(0x40, TB.Blue.R, TB.Blue.G, TB.Blue.B));
            _escuchar.Resources["ToggleButtonForegroundChecked" + e] = TB.P(Colors.White);
            _escuchar.Resources["ToggleButtonBorderBrushChecked" + e] = TB.P(TB.Blue);
        }
        _escuchar.Click += (_, _) =>
        {
            _i.AlternarEscuchar();
            _escuchar.IsChecked = _i.Escuchando; // cambia cuando la salida de audio abrió de verdad
        };
        Ancho(_escuchar);
        Botones.Children.Add(_escuchar);

        _detener = TB.Boton(L.T("ui.ifbStop"), _i.Detener);
        var rojo = TB.Hex(0xFF6B6B);
        TB.Colores(_detener, "Button", Colors.Transparent, Color.FromArgb(0x26, 0xFF, 0x3B, 0x3B), Color.FromArgb(0x40, 0xFF, 0x3B, 0x3B), rojo);
        foreach (var e in new[] { "", "PointerOver", "Pressed" })
            _detener.Resources["ButtonBorderBrush" + e] = TB.P(Color.FromArgb(0xA6, 0xFF, 0x3B, 0x3B));
        Ancho(_detener);
        Grid.SetColumn(_detener, 1);
        Botones.Children.Add(_detener);
    }

    private static void Ancho(ButtonBase b)
    {
        b.Height = 42;
        b.FontSize = 15;
        b.FontWeight = FontWeights.SemiBold;
        b.CornerRadius = new CornerRadius(3);
        b.HorizontalAlignment = HorizontalAlignment.Stretch;
        Grid.SetRow(b, 1);
    }

    private static TextBlock UnaLinea(string s, double tamano, Color c, Windows.UI.Text.FontWeight? peso = null)
    {
        var t = TB.Texto(s, tamano, c, peso);
        t.TextWrapping = TextWrapping.NoWrap;
        t.TextTrimming = TextTrimming.CharacterEllipsis;
        return t;
    }

    private static StackPanel FilaMedidor(string nombre, Medidor barra, out Rotulo nota, out Rotulo db)
    {
        var linea = new Grid();
        linea.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        linea.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        linea.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        linea.Children.Add(TB.Texto(nombre, 15, null, FontWeights.SemiBold));
        nota = new Rotulo(UnaLinea("", 14, TB.Txt2));
        nota.Vista.HorizontalAlignment = HorizontalAlignment.Right;
        nota.Vista.VerticalAlignment = VerticalAlignment.Bottom;
        Grid.SetColumn(nota.Vista, 1);
        linea.Children.Add(nota.Vista);
        db = new Rotulo(UnaLinea("", 14, TB.Txt2));
        db.Vista.VerticalAlignment = VerticalAlignment.Bottom;
        Typography.SetNumeralAlignment(db.Vista, FontNumeralAlignment.Tabular);
        Grid.SetColumn(db.Vista, 2);
        linea.Children.Add(db.Vista);
        var pila = new StackPanel { Spacing = 6 };
        pila.Children.Add(linea);
        pila.Children.Add(barra.Vista);
        return pila;
    }

    // MARK: Actualizar

    public void Actualizar()
    {
        if (!_armada) return;
        ActualizarFranjas();
        ActualizarEstado();

        Ver(_intro, !_i.Encendido);
        Ver(_apagado, !_i.Encendido);
        Ver(_esperando, _i.EsperandoEvento);
        Ver(_cue, _i.Publicando);
        Ver(_escuchas, _i.Publicando);
        if (_auto.IsChecked != _i.AutoInicio) _auto.IsChecked = _i.AutoInicio;

        // La entrada elegida.
        _entrada.Text = _i.Eleccion?.Nombre ?? L.T("ui.ifbNoInputChosen");
        var (texto, alerta) = Detalle();
        _detalle.Text = texto;
        _detalle.Foreground = TB.P(alerta ? TB.Orange : TB.Txt2);
        Ver(_detalle, texto.Length > 0);
        _selector.BorderBrush = TB.P(alerta ? TB.Orange : TB.B1);
        AutomationProperties.SetName(_selector, $"{L.T("ui.ifbProgramAudio")}: {_entrada.Text}. {texto}");
        LlenarMenu();

        ActualizarEscuchas();
        ActualizarBotones();
        ActualizarCue();
        ActualizarNiveles();
    }

    private static void Ver(UIElement e, bool si) => e.Visibility = si ? Visibility.Visible : Visibility.Collapsed;

    private (string texto, bool alerta) Detalle()
    {
        if (_i.Problema is { Falla: FallaIfb.EntradaPerdida, Hora: DateTime h } && _i.FaltaEntrada)
            return (L.T("ui.ifbDisconnectedAt", ("time", TB.Hora(h))), true);
        if (_i.FaltaEntrada) return (L.T("ui.ifbInputGone"), true);
        if (_i.Eleccion is null) return (L.T("ui.ifbChooseInput"), false);
        return (_i.OpcionActual?.Detalle?.Texto ?? "", _i.SinSenal);
    }

    private void ActualizarBotones()
    {
        var encendido = _i.Encendido;
        // El foco pasa del botón que se va al que aparece en su lugar.
        var conFoco = _iniciar.FocusState != FocusState.Unfocused || _detener.FocusState != FocusState.Unfocused;
        var cambia = _iniciar.Visibility == Visibility.Visible == encendido;
        Ver(_iniciar, !encendido);
        Ver(_escuchar, encendido);
        Ver(_detener, encendido);
        Ver(_sinEvento, !encendido && !_p.HayEvento);
        _iniciar.IsEnabled = _p.HayEvento;
        _escuchar.IsEnabled = _i.Publicando;
        if (_escuchar.IsChecked != _i.Escuchando) _escuchar.IsChecked = _i.Escuchando;
        AutomationProperties.SetName(_escuchar, L.T("ui.ifbListen"));
        if (cambia && conFoco) (encendido ? _detener : _iniciar).Focus(FocusState.Programmatic);
    }

    private void ActualizarEstado()
    {
        var firma = $"{_i.Fase}|{_i.EsperandoEvento}";
        if (firma == _firmaEstado) return;
        var primera = _firmaEstado == "\u0000";
        _firmaEstado = firma;
        var clave = _i.Fase switch
        {
            FaseIfb.Apagado => "ui.ifbOff",
            FaseIfb.Autorizando => "ui.ifbStepAuthorizing",
            FaseIfb.Conectando => "ui.ifbStepConnecting",
            FaseIfb.Abriendo => "ui.ifbStepOpening",
            FaseIfb.Publicando => "ui.ifbPublishing",
            FaseIfb.Reintentando when _i.EsperandoEvento => "ui.ifbWaitingEvent",
            _ => "ui.ifbReconnectingBlock",
        };
        _estado.Child = clave switch
        {
            "ui.ifbPublishing" => TB.Luz(L.T(clave), TB.Blue, Colors.Black),
            "ui.ifbReconnectingBlock" => TB.Luz(L.T(clave), TB.Orange, Colors.Black),
            "ui.ifbWaitingEvent" => Paso(clave, TB.BlueText),
            _ => Paso(clave),
        };
        if (!primera) Anunciar("IFB: " + L.T(clave));
    }

    /// Un lector de pantalla lo dice en el momento, esté donde esté el foco.
    private void Anunciar(string texto) => FrameworkElementAutomationPeer.CreatePeerForElement(_selector)?.RaiseNotificationEvent(
        AutomationNotificationKind.Other, AutomationNotificationProcessing.All, texto, "ifb");

    private static TextBlock Paso(string clave, Color? c = null)
    {
        var t = TB.Texto(L.T(clave), 14, c ?? TB.Txt2);
        t.TextAlignment = TextAlignment.Right;
        return t;
    }

    private void ActualizarEscuchas()
    {
        var firma = string.Join("\u0001", _i.Escuchas);
        if (firma == _firmaEscuchas) return;
        _firmaEscuchas = firma;
        _escuchas.Children.Clear();
        if (_i.Escuchas.Count == 0)
        {
            _escuchas.Children.Add(TB.Texto(L.T("ui.ifbNobodyListening"), 14, TB.Txt2));
            return;
        }
        _escuchas.Children.Add(TB.Texto(L.T("ui.ifbListening", ("n", _i.Escuchas.Count)), 14, TB.Txt2));
        var lista = new StackPanel();
        lista.Children.Add(TB.Linea());
        foreach (var n in _i.Escuchas)
        {
            var t = UnaLinea(n, 15, Colors.White);
            t.Margin = new Thickness(0, 8, 0, 8);
            lista.Children.Add(t);
            lista.Children.Add(TB.Linea());
        }
        _escuchas.Children.Add(lista);
    }

    // MARK: Franja de falla

    /// Lo que dice la franja; nulo si no hay ninguna falla.
    public static string? TextoFranja(ProblemaIfb? p) => p?.Falla switch
    {
        FallaIfb.EntradaPerdida => L.T("ui.ifbInputLostStripe"),
        FallaIfb.ConexionPerdida => p.Hora is DateTime h ? L.T("ui.ifbLostStripe", ("time", TB.Hora(h))) : L.T("ui.ifbUnreachableStripe"),
        FallaIfb.EventoTerminado => L.T("ui.ifbEventEndedStripe"),
        FallaIfb.SinPermiso => L.T("ui.ifbMicDeniedStripe"),
        FallaIfb.NoInicia => p.Texto?.Texto ?? "",
        _ => null,
    };

    private void ActualizarFranjas()
    {
        var texto = TextoFranja(_i.Problema);
        var firma = _i.Problema?.Falla + "|" + texto;
        if (firma == _firmaFranjas) return;
        var primera = _firmaFranjas == "\u0000";
        _firmaFranjas = firma;
        Franjas.Children.Clear();
        if (texto is null) return;
        if (!primera) Anunciar(texto);
        (string, Action)[] botones = _i.Problema!.Falla switch
        {
            FallaIfb.EntradaPerdida => new (string, Action)[] { (L.T("ui.ifbPickOther"), AbrirMenu), (L.T("ui.retry"), ReintentarEntrada) },
            FallaIfb.ConexionPerdida => new (string, Action)[] { (L.T("ui.retryNow"), _i.ReintentarYa) },
            FallaIfb.SinPermiso => new (string, Action)[] { (L.T("ui.openSettings"), AbrirPermiso), (L.T("ui.retry"), ReintentarEntrada) },
            FallaIfb.NoInicia => new (string, Action)[] { (L.T("ui.retry"), _i.Iniciar) },
            _ => Array.Empty<(string, Action)>(),
        };
        // La columna es angosta: el texto arriba y los botones abajo.
        var pila = new StackPanel
        {
            Background = TB.P(TB.Orange),
            Padding = new Thickness(Compacta ? 18 : 24, 12, Compacta ? 18 : 24, 12),
            Spacing = 10,
        };
        pila.Children.Add(TB.Texto(texto, 14, Colors.Black, FontWeights.SemiBold));
        if (botones.Length > 0)
        {
            var fila = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
            foreach (var (titulo, accion) in botones) fila.Children.Add(TB.BotonSobreNaranja(titulo, accion));
            pila.Children.Add(fila);
        }
        // Con las dos rutas apiladas, dos franjas seguidas se leerían como una sola.
        if (Compacta) pila.BorderThickness = new Thickness(0, 1, 0, 0);
        pila.BorderBrush = TB.P(TB.Bg);
        Franjas.Children.Add(pila);
    }

    private async void ReintentarEntrada()
    {
        if (!await _i.ReintentarEntrada()) AbrirMenu();
    }

    private static async void AbrirPermiso()
    {
        try { await Windows.System.Launcher.LaunchUriAsync(new Uri("ms-settings:privacy-microphone")); }
        catch (Exception ex) { Prueba.Anotar("configuración: " + ex.Message); }
    }

    // MARK: Niveles

    private void ActualizarNiveles()
    {
        if (!_armada) return;
        var n = _i.Niveles;
        var vivo = _i.Publicando;
        if (_i.Eleccion is null || _i.SinSenal)
        {
            var sin = _i.Eleccion is not null;
            _programaNota.Poner(L.T(sin ? "ui.ifbNoSignal" : "ui.ifbProgramNotSent"), sin ? TB.Orange : TB.Txt2, sin);
            _programaDb.Poner("", Colors.White);
            _barraPrograma.Poner(-120, -120, null);
        }
        else
        {
            var db = vivo ? n.Programa : n.SinBajar;
            var bajado = vivo && n.Bajado;
            _programaNota.Poner(bajado ? L.T("ui.ifbDucked") : "", TB.BlueText, true);
            _programaDb.Poner(Db(db), Colors.White);
            _barraPrograma.Poner(db, n.PicoPrograma, bajado ? n.SinBajar : null);
        }
        if (!vivo) return;
        _cueDb.Poner(_i.Cue == EstadoCue.Hablando ? Db(n.Cue) : "", Colors.White);
        _barraCue.Poner(n.Cue, n.PicoCue, null);
    }

    private void ActualizarCue()
    {
        var quien = ("name", (object)_i.DirectorCue);
        var (texto, color, fuerte) = _i.Cue switch
        {
            EstadoCue.Hablando => (L.T("ui.ifbCueSpeaking", quien), TB.BlueText, true),
            EstadoCue.Conectado => (L.T("ui.ifbCueConnected", quien), TB.Txt2, false),
            EstadoCue.DirectorConectando => (L.T("ui.ifbCueDirectorConnecting", quien), TB.Txt2, false),
            EstadoCue.Espera => (L.T("ui.ifbCueStandby"), TB.Txt2, false),
            EstadoCue.Pausa => (L.T("ui.ifbCuePaused"), Colors.White, true),
            EstadoCue.Conectando => (L.T("ui.ifbCueConnecting"), TB.Txt2, false),
            EstadoCue.NoDisponible => (L.T("ui.ifbCueUnavailable"), TB.Orange, true),
            _ => (L.T("ui.ifbCueOff"), TB.Txt3, false),
        };
        _cueNota.Poner(texto, color, fuerte);
    }

    private static string Db(double db) => db < -60 ? L.T("ui.ifbSilent")
        : Math.Round(db) is var r && r < 0 ? $"\u2212{-r:0} dBFS" : $"{r:0} dBFS";

    // MARK: El menú de entradas

    private void AbrirMenu()
    {
        _ = _i.RevisarEntradas();
        if (_menu is null)
        {
            var estilo = new Style(typeof(FlyoutPresenter));
            estilo.Setters.Add(new Setter(Control.PaddingProperty, new Thickness(0)));
            estilo.Setters.Add(new Setter(Control.BackgroundProperty, TB.P(TB.S1)));
            estilo.Setters.Add(new Setter(Control.CornerRadiusProperty, new CornerRadius(4)));
            estilo.Setters.Add(new Setter(FrameworkElement.MaxWidthProperty, 420.0));
            estilo.Setters.Add(new Setter(FrameworkElement.RequestedThemeProperty, ElementTheme.Dark));
            _menu = new Flyout
            {
                Placement = FlyoutPlacementMode.BottomEdgeAlignedLeft,
                FlyoutPresenterStyle = estilo,
                ShouldConstrainToRootBounds = false,
            };
            _menu.Closed += (_, _) => _opciones = null;
        }
        var contenido = new StackPanel { Width = Math.Clamp(_selector.ActualWidth, 300, 418) };
        var titulo = TB.Texto(L.T("ui.ifbInputsTitle"), 13, TB.Txt2);
        titulo.Margin = new Thickness(14, 10, 14, 10);
        contenido.Children.Add(titulo);
        contenido.Children.Add(TB.Linea(TB.B1));
        _opciones = new StackPanel { XYFocusKeyboardNavigation = XYFocusKeyboardNavigationMode.Enabled };
        contenido.Children.Add(new ScrollViewer { Content = _opciones, MaxHeight = 360, HorizontalScrollMode = ScrollMode.Disabled });
        contenido.Children.Add(FilaMenu(TB.Texto(L.T("ui.ifbWhereFrom"), 14, TB.BlueText, FontWeights.SemiBold), L.T("ui.ifbWhereFrom"), 44, () =>
        {
            _menu.Hide();
            _ventanas.GuiaIfb();
        }));
        _menu.Content = contenido;
        _firmaMenu = "\u0000";
        LlenarMenu();
        _selector.StartBringIntoView();
        _menu.ShowAt(_selector);
    }

    /// Con el menú abierto, la lista se actualiza sola al enchufar o quitar algo.
    private void LlenarMenu()
    {
        if (_opciones is null) return;
        var actual = _i.Eleccion;
        var firma = $"{actual?.Id}/{actual?.Canal}|" + string.Join("\u0001", _i.Opciones.Select(o => $"{o.Entrada}{o.Detalle?.Texto}"));
        if (firma == _firmaMenu) return;
        _firmaMenu = firma;
        _opciones.Children.Clear();
        // Primera opción: sin audio de programa, solo el Cue del Director.
        _opciones.Children.Add(Opcion(L.T("ui.ifbNoInputChosen"), L.T("ui.ifbCueOnly"), actual is null, false, _i.QuitarEntrada));
        foreach (var o in _i.Opciones)
        {
            var e = o.Entrada;
            _opciones.Children.Add(Opcion(e.Nombre, o.Detalle?.Texto ?? "", actual?.Id == e.Id && actual.Canal == e.Canal, o.Personal, () => _i.Elegir(e)));
        }
        if (_i.Opciones.Count > 0) return;
        var nada = TB.Texto(L.T("ui.ifbNoInputs"), 14, TB.Txt2);
        nada.Margin = new Thickness(14, 12, 14, 12);
        _opciones.Children.Add(nada);
    }

    private FrameworkElement Opcion(string nombre, string detalle, bool elegida, bool gris, Action accion)
    {
        var fila = new Grid { ColumnSpacing = 10 };
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(16) });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        if (elegida) fila.Children.Add(new FontIcon { Glyph = "\uE73E", FontSize = 13, Foreground = TB.P(TB.BlueText) });
        var textos = new StackPanel { Spacing = 1, VerticalAlignment = VerticalAlignment.Center };
        textos.Children.Add(UnaLinea(nombre, 15, gris ? TB.Txt3 : Colors.White, FontWeights.SemiBold));
        if (detalle.Length > 0) textos.Children.Add(UnaLinea(detalle, 13, TB.Txt2));
        Grid.SetColumn(textos, 1);
        fila.Children.Add(textos);
        var b = FilaMenu(fila, detalle.Length > 0 ? $"{nombre}, {detalle}" : nombre, 50, () =>
        {
            _menu?.Hide();
            accion();
        });
        if (elegida) AutomationProperties.SetItemStatus(b, "✓");
        var envoltura = new StackPanel();
        envoltura.Children.Add(b);
        envoltura.Children.Add(TB.Linea());
        return envoltura;
    }

    private static Button FilaMenu(FrameworkElement contenido, string nombre, double alto, Action accion)
    {
        var b = new Button
        {
            Content = contenido,
            MinHeight = alto,
            Padding = new Thickness(14, 4, 14, 4),
            CornerRadius = new CornerRadius(0),
            BorderThickness = new Thickness(0),
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Stretch,
        };
        TB.Colores(b, "Button", TB.S1, TB.S2, TB.B1, Colors.White);
        AutomationProperties.SetName(b, nombre);
        b.Click += (_, _) => accion();
        return b;
    }
}

/// Un texto que cambia seguido: solo se toca si cambió (los medidores pasan por acá 30 veces por segundo).
internal sealed class Rotulo
{
    private readonly TextBlock _vista;
    private string _texto = "";
    private Color _color = TB.Txt2;
    private bool _fuerte;

    public TextBlock Vista => _vista;

    public Rotulo(TextBlock t)
    {
        _vista = t;
        t.Margin = new Thickness(10, 0, 0, 0);
        t.Visibility = Visibility.Collapsed;
    }

    public void Poner(string texto, Color color, bool fuerte = false)
    {
        if (texto != _texto)
        {
            _vista.Text = _texto = texto;
            _vista.Visibility = texto.Length > 0 ? Visibility.Visible : Visibility.Collapsed; // vacío no ocupa lugar
        }
        if (color != _color) _vista.Foreground = TB.P(_color = color);
        if (fuerte == _fuerte) return;
        _fuerte = fuerte;
        _vista.FontWeight = fuerte ? FontWeights.SemiBold : FontWeights.Normal;
    }
}

/// Barra de nivel: −60 a 0 dBFS en línea recta, zona naranja desde −6, la marca blanca del pico y, con el programa
/// bajado por el Cue, el nivel que tendría sin bajar (barra clara). Se mueve con transformaciones: no vuelve a medir la
/// ventana en cada cuadro.
internal sealed class Medidor
{
    private readonly ScaleTransform _nivel = new() { ScaleX = 0 }, _claro = new() { ScaleX = 0 };
    private readonly TranslateTransform _lugarPico = new();
    private readonly Border _pico = new() { Width = 2, HorizontalAlignment = HorizontalAlignment.Left, Background = TB.P(Colors.White), Opacity = 0 };
    private double _x = -1, _xClaro = -1, _dbPico = -120;

    public Grid Vista { get; } = new() { Height = 12, Background = TB.P(TB.S1), CornerRadius = new CornerRadius(2) };

    public Medidor()
    {
        var zona = new Grid();
        zona.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(9, GridUnitType.Star) });
        zona.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var naranja = new Border { Background = TB.P(Color.FromArgb(0x47, TB.Orange.R, TB.Orange.G, TB.Orange.B)) };
        Grid.SetColumn(naranja, 1);
        zona.Children.Add(naranja);
        Vista.Children.Add(zona);
        Vista.Children.Add(new Border { Background = TB.P(Color.FromArgb(0x38, TB.Blue.R, TB.Blue.G, TB.Blue.B)), RenderTransform = _claro });
        Vista.Children.Add(new Border { Background = TB.P(TB.Blue), RenderTransform = _nivel });
        _pico.RenderTransform = _lugarPico;
        Vista.Children.Add(_pico);
        Vista.SizeChanged += (_, _) => PonerPico();
        // El número ya se lee al lado del nombre.
        AutomationProperties.SetAccessibilityView(Vista, AccessibilityView.Raw);
    }

    private static double X(double db) => Math.Clamp((db + 60) / 60, 0, 1);

    public void Poner(double db, double pico, double? sinBajar)
    {
        if (X(db) is var x && x != _x) _nivel.ScaleX = _x = x;
        if ((sinBajar is double s ? X(s) : 0) is var c && c != _xClaro) _claro.ScaleX = _xClaro = c;
        if (pico == _dbPico) return;
        _dbPico = pico;
        PonerPico();
    }

    private void PonerPico()
    {
        _pico.Opacity = _dbPico > -60 ? 1 : 0;
        _lugarPico.X = Math.Max(0, Math.Min(Vista.ActualWidth - 2, Vista.ActualWidth * X(_dbPico)));
    }

    /// −60 −40 −20 −10 −6 0, debajo de las barras.
    public static FrameworkElement Escala()
    {
        var lienzo = new Canvas { Height = 16 };
        AutomationProperties.SetAccessibilityView(lienzo, AccessibilityView.Raw);
        (int db, double ancla)[] marcas = { (-60, 0), (-40, 0.5), (-20, 0.5), (-10, 0.5), (-6, 0.3), (0, 1) };
        foreach (var (db, ancla) in marcas)
        {
            var t = TB.Texto(db == 0 ? "0" : "\u2212" + -db, 12, TB.Txt3);
            t.TextWrapping = TextWrapping.NoWrap;
            AutomationProperties.SetAccessibilityView(t, AccessibilityView.Raw);
            void Lugar() => Canvas.SetLeft(t, lienzo.ActualWidth * X(db) - t.ActualWidth * ancla);
            lienzo.SizeChanged += (_, _) => Lugar();
            t.SizeChanged += (_, _) => Lugar();
            lienzo.Children.Add(t);
        }
        return lienzo;
    }
}
