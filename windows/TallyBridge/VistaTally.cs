using Microsoft.UI;
using Microsoft.UI.Text;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Windows.UI;

namespace TallyBridge;

// La ruta del tally: sin switcher, buscar en la red o elegir la marca; conectada, la tira de las 8
// cámaras (el lenguaje de la grilla del director de TallyComm) y las entradas con su cámara.
// Es la pantalla de mac/Sources/TallyBridge/TallyColumn.swift. Se arma en código (sin enlaces de datos,
// que piden reflexión) y se actualiza en el lugar: la tira y las luces de cada entrada cambian sin volver
// a armar la lista, así un corte rápido no cierra un menú abierto.
public sealed class VistaTally
{
    private readonly Puente _p;
    private readonly Ventanas _ventanas;

    /// Las franjas de falla (arriba, fijas) y el contenido (con desplazamiento).
    public StackPanel Franjas { get; } = new();
    public StackPanel Contenido { get; } = new() { Spacing = 18 };

    public bool Compacta { get; set; }

    private string _modo = "";
    private string _firmaFranjas = "\u0000";
    private string _firmaArmado = "\u0000";
    private string _firmaFilas = "\u0000";

    // Conectada: lo que se actualiza en el lugar.
    private TextBlock? _estadoEquipo, _nombreEquipo, _destinoEquipo;
    private readonly List<(Border celda, TextBlock numero, Border estado, TextBlock fuentes)> _celdas = new();
    private Grid? _tira;
    private StackPanel? _filasPanel;
    private readonly List<(EscenaItem escena, Grid fila, Border luz)> _filas = new();
    // Las filas ya hechas y las columnas donde están: al cambiar el ancho se mudan de columna, no se hacen de nuevo.
    private readonly List<FrameworkElement> _hechas = new();
    private readonly List<StackPanel> _columnas = new();
    private string _firmaHechas = "\u0000";

    public VistaTally(Puente p, Ventanas ventanas)
    {
        _p = p;
        _ventanas = ventanas;
    }

    /// Vuelve a armar todo (cambio de idioma o de tamaño).
    public void Rearmar()
    {
        _modo = "";
        _firmaFranjas = "\u0000";
        Actualizar();
    }

    public void Actualizar()
    {
        ActualizarFranjas();
        var modo = (_p.Operando ? "op|" + _p.MarcaActual.Id : "setup") + (Compacta ? "|c" : "|a");
        if (modo != _modo)
        {
            _modo = modo;
            _firmaArmado = "\u0000";
            _firmaFilas = "\u0000";
            Contenido.Children.Clear();
            Contenido.Padding = Compacta ? new Thickness(18, 16, 18, 16) : new Thickness(24, 20, 24, 20);
            if (_p.Operando) ArmarOperacion();
        }
        if (_p.Operando) ActualizarOperacion();
        else ArmarPreparacion();
    }

    // MARK: Franjas

    private void ActualizarFranjas()
    {
        string firma;
        if (_p.Salud != Salud.Bien)
            firma = $"motor|{_p.Salud}|{_p.Operando}|{_p.FallaMotorA}|{_p.ErrorAlAbrir}|{_p.QuedoEncendida}|{_p.ErrorConexion}";
        else if (_p.Operando && !_p.Conectada) firma = "cortada|" + _p.NombreEquipo + "|" + _p.CortadaA;
        else if (_p.Operando && _p.FallaTally is string f) firma = "falla|" + f;
        else if (_p.Operando && !_p.HayEvento) firma = "sinevento";
        else firma = "";
        if (firma == _firmaFranjas) return;
        _firmaFranjas = firma;
        Franjas.Children.Clear();
        if (_p.Salud != Salud.Bien)
        {
            // El motor se cerró solo. Va antes que las demás: sin motor no hay tally de ninguna switcher.
            if (FranjaMotor() is { } f1) Franjas.Children.Add(f1);
        }
        else if (_p.Operando && !_p.Conectada)
        {
            // Se cortó la switcher: queda la pantalla de operación, a oscuras, con esta franja.
            var cuando = _p.CortadaA is DateTime d ? TB.Hora(d) : "—";
            Franjas.Children.Add(TB.Franja(L.T("ui.lostStripe", ("name", _p.NombreEquipo), ("time", cuando)),
                (L.T("ui.retryNow"), _p.ReconectarYa),
                (L.T("ui.searchNetwork"), () => _p.Buscar(_p.MarcaActual))));
        }
        else if (_p.Operando && _p.FallaTally is string falla)
        {
            Franjas.Children.Add(TB.Franja(L.T("ui.tallyFailing", ("error", L.Motor(falla))),
                (L.T("ui.checkEvent"), _ventanas.Evento)));
        }
        else if (_p.Operando && !_p.HayEvento)
        {
            Franjas.Children.Add(TB.Franja(L.T("ui.noEventStripe"), (L.T("ui.connectEvent"), _ventanas.Evento)));
        }
    }

    private FrameworkElement? FranjaMotor()
    {
        switch (_p.Salud)
        {
            case Salud.SinMotor:
                var texto = _p.ErrorAlAbrir.Length > 0
                    ? L.T("ui.engineWontOpen", ("error", _p.ErrorAlAbrir))
                    : L.T("ui.engineGaveUp");
                if (_p.QuedoEncendida) texto += " " + L.T("ui.engineCamsLit");
                return TB.Franja(texto, (L.T("ui.retryNow"), _p.ReabrirMotor));
            case Salud.Detenido:
                return TB.Franja(_p.ErrorConexion is string e
                    ? L.T("ui.connectFailed", ("error", L.Motor(e)))
                    : L.T("ui.enginePaused"), (L.T("ui.reconnect"), _p.ReconectarYa));
            default:
                // Sin nada conectado se arregla en un instante y no hay tally que se haya perdido.
                if (!_p.Operando) return null;
                return TB.Franja(L.T("ui.engineRecovering", ("time", _p.FallaMotorA is DateTime d ? TB.Hora(d) : "—")));
        }
    }

    // MARK: Conectada

    private void ArmarOperacion()
    {
        // Encabezado: TALLY, el logo, el equipo con su estado y la dirección, y DESCONECTAR.
        var enc = new Grid { ColumnSpacing = 14 };
        enc.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        enc.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        enc.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        enc.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        var titulo = TB.TextoTitulo("TALLY", 26, TB.Peso.ExtraBold, null, 1);
        titulo.VerticalAlignment = VerticalAlignment.Center;
        enc.Children.Add(titulo);
        if (TB.Logo(_p.MarcaActual, 64, 22) is Image logo)
        {
            logo.VerticalAlignment = VerticalAlignment.Center;
            AutomationProperties.SetAccessibilityView(logo, Microsoft.UI.Xaml.Automation.Peers.AccessibilityView.Raw);
            Grid.SetColumn(logo, 1);
            enc.Children.Add(logo);
        }
        var info = new StackPanel { Spacing = 1, VerticalAlignment = VerticalAlignment.Center };
        _nombreEquipo = TB.Texto("", 15, null, FontWeights.SemiBold);
        var linea = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 10 };
        _estadoEquipo = TB.Texto("", 13);
        _destinoEquipo = TB.TextoMono("", 13, TB.Txt2);
        _destinoEquipo.VerticalAlignment = VerticalAlignment.Center;
        linea.Children.Add(_estadoEquipo);
        linea.Children.Add(_destinoEquipo);
        info.Children.Add(_nombreEquipo);
        info.Children.Add(linea);
        Grid.SetColumn(info, 2);
        enc.Children.Add(info);
        var desconectar = TB.Boton(L.T("ui.disconnect"), _p.Desconectar, chico: true);
        desconectar.VerticalAlignment = VerticalAlignment.Center;
        Grid.SetColumn(desconectar, 3);
        enc.Children.Add(desconectar);
        Contenido.Children.Add(enc);

        ArmarTira();
        Contenido.Children.Add(_tira);

        // Las entradas con su cámara.
        var entradas = new StackPanel { Spacing = 10 };
        var cab = new Grid();
        cab.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        cab.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        cab.Children.Add(TB.Texto(_p.MarcaActual.Id == "obs" ? L.T("ui.obsScenes") : L.T("ui.inputs"), 16, null, FontWeights.SemiBold));
        if (_p.MarcaActual.Id == "obs")
        {
            var auto = TB.Boton(L.T("ui.autoDetect"), _p.AutoDetectarObs, chico: true);
            Grid.SetColumn(auto, 1);
            cab.Children.Add(auto);
        }
        entradas.Children.Add(cab);
        entradas.Children.Add(TB.Texto(_p.MarcaActual.AyudaMapa, 13, TB.Txt2));
        _filasPanel = new StackPanel();
        entradas.Children.Add(_filasPanel);
        Contenido.Children.Add(entradas);
    }

    private void ArmarTira()
    {
        _celdas.Clear();
        _tira = new Grid
        {
            ColumnSpacing = 1,
            Background = TB.P(TB.B1),
            BorderBrush = TB.P(TB.B1),
            BorderThickness = new Thickness(1),
            CornerRadius = new CornerRadius(3),
        };
        AutomationProperties.SetName(_tira, L.T("ui.stripLabel"));
        var casillas = _p.Casillas;
        for (var cam = 1; cam <= casillas; cam++)
        {
            _tira.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            var numero = TB.TextoTitulo(cam.ToString(), casillas > 8 ? (Compacta ? 36 : 54) : Compacta ? 60 : 88, TB.Peso.Black);
            numero.HorizontalAlignment = HorizontalAlignment.Center;
            numero.TextLineBounds = TextLineBounds.Tight;
            var estado = new Border { Height = 25, HorizontalAlignment = HorizontalAlignment.Center };
            var fuentes = TB.TextoTitulo("", 14, TB.Peso.SemiBold, TB.Txt3);
            fuentes.HorizontalAlignment = HorizontalAlignment.Center;
            fuentes.TextTrimming = TextTrimming.CharacterEllipsis;
            fuentes.Height = 17;
            fuentes.MaxLines = 1;
            var pila = new StackPanel { Spacing = 8, VerticalAlignment = VerticalAlignment.Center };
            pila.Children.Add(numero);
            pila.Children.Add(estado);
            pila.Children.Add(fuentes);
            var celda = new Border { Height = Compacta ? 140 : 200, Child = pila, Padding = Compacta ? new Thickness(1, 0, 1, 0) : new Thickness(4, 0, 4, 0) };
            Grid.SetColumn(celda, cam - 1);
            _tira.Children.Add(celda);
            _celdas.Add((celda, numero, estado, fuentes));
        }
    }

    private void ActualizarOperacion()
    {
        if (_nombreEquipo is null || _estadoEquipo is null || _destinoEquipo is null || _tira is null) return;
        _nombreEquipo.Text = _p.NombreEquipo;
        _destinoEquipo.Text = _p.Destino;
        if (_p.Conectada)
        {
            _estadoEquipo.Text = L.T("ui.connectedShort");
            _estadoEquipo.Foreground = TB.P(Colors.White);
            _estadoEquipo.FontWeight = FontWeights.Normal;
        }
        else
        {
            // Con el motor caído la switcher puede estar bien: no se dice «sin respuesta».
            _estadoEquipo.Text = _p.Salud is Salud.Detenido or Salud.SinMotor ? L.T("ui.tallyStopped")
                : _p.Conectando || _p.Salud == Salud.Recuperando ? L.T("ui.reconnecting") : L.T("ui.noAnswer");
            _estadoEquipo.Foreground = TB.P(TB.Orange);
            _estadoEquipo.FontWeight = FontWeights.SemiBold;
        }

        // La tira: a oscuras si se cortó; el destello de la 1.5 en cada envío de PGM o PVW.
        if (_celdas.Count != _p.Casillas)      // se asignó o se quitó una cámara de la 9 en adelante
        {
            var donde = Contenido.Children.IndexOf(_tira);
            ArmarTira();
            if (donde >= 0) Contenido.Children[donde] = _tira;
        }
        var oscura = !_p.Conectada;
        _tira.Opacity = oscura ? 0.45 : (_p.DestelloPgm || _p.DestelloPvw ? 0.85 : 1);
        for (var i = 0; i < _celdas.Count; i++)
        {
            var cam = i + 1;
            var (celda, numero, estado, fuentes) = _celdas[i];
            var aspecto = oscura ? Aspecto.Libre : _p.Ver(cam);
            var (fondo, num) = aspecto switch
            {
                Aspecto.Pgm => (TB.RedBg, TB.Red),
                Aspecto.Pvw => (TB.PreviewBg, TB.Preview),
                Aspecto.Libre => (TB.Celda, TB.Hex(0x9A9A9A)),
                _ => (TB.Bg, TB.Hex(0x4A4A4A)),
            };
            celda.Background = TB.P(fondo);
            numero.Foreground = TB.P(num);
            var marca = aspecto.ToString();
            if (estado.Tag as string != marca + Idioma.Codigo)
            {
                estado.Tag = marca + Idioma.Codigo;
                estado.Child = aspecto switch
                {
                    Aspecto.Pgm => TB.Luz(L.T("ui.onAir"), TB.Red, Colors.White, 13, Compacta ? 5 : 9),
                    Aspecto.Pvw => TB.Luz(L.T("ui.preview"), TB.Preview, TB.Hex(0x111111), 13, Compacta ? 5 : 9),
                    Aspecto.Libre => Centrado(TB.TextoTitulo(L.T("ui.free"), 13, TB.Peso.Bold, TB.Txt3, 0.8)),
                    _ => Centrado(TB.TextoTitulo(L.T("ui.noInput"), _p.Casillas > 8 ? 10 : 12, TB.Peso.Bold, TB.Txt3, _p.Casillas > 8 ? 0 : 0.5)),
                };
            }
            fuentes.Text = _p.FuentesDe(cam);
            AutomationProperties.SetName(celda, $"CAM {cam}: {EstadoLeido(aspecto)}");
        }

        // Las entradas: la lista se vuelve a armar solo si cambian las entradas o sus cámaras.
        var firma = string.Join("\u0001", _p.Escenas.Select(s =>
            s.Clave + "\u0002" + s.Nombre + "\u0002" + (_p.Mapeo.TryGetValue(s.Clave, out var c) ? c : 0)));
        if (firma != _firmaFilas)
        {
            _firmaFilas = firma;
            ArmarFilas();
        }
        foreach (var (escena, fila, luz) in _filas)
        {
            var pgm = _p.EscenasPgm.Contains(escena.Clave);
            var pvw = !pgm && _p.EscenasPvw.Contains(escena.Clave);
            fila.Background = pgm ? TB.P(TB.RedBg) : pvw ? TB.P(TB.PreviewBg) : null;
            var marca = pgm ? "pgm" : pvw ? "pvw" : "";
            if (luz.Tag as string == marca) continue;
            luz.Tag = marca;
            luz.Child = pgm ? TB.Luz("PGM", TB.Red, Colors.White, 11) : pvw ? TB.Luz("PVW", TB.Preview, TB.Hex(0x111111), 11) : null;
        }
    }

    private static string EstadoLeido(Aspecto a) => a switch
    {
        Aspecto.Pgm => L.T("ui.onAir"),
        Aspecto.Pvw => L.T("ui.preview"),
        Aspecto.Libre => L.T("ui.free"),
        _ => L.T("ui.noInput"),
    };

    private static Border Centrado(TextBlock t)
    {
        t.VerticalAlignment = VerticalAlignment.Center;
        return new Border { Height = 25, Child = t };
    }

    private void ArmarFilas()
    {
        if (_filasPanel is null) return;
        _filasPanel.Children.Clear();
        foreach (var c in _columnas) c.Children.Clear();
        _columnas.Clear();
        // Cada juego de filas (con sus menús de cámara) que se tira deja unos 3 MB sin soltar (pruebas/estres.ps1).
        var firma = _firmaFilas + "\u0001" + Idioma.Codigo;
        if (firma != _firmaHechas)
        {
            _firmaHechas = firma;
            _filas.Clear();
            _hechas.Clear();
            for (var i = 0; i < _p.Escenas.Count; i++) _hechas.Add(Fila(_p.Escenas[i], i));
        }
        if (_p.Escenas.Count == 0)
        {
            var espera = TB.Texto(L.T("ui.waitingSwitcher"), 14, TB.Txt2);
            espera.Margin = new Thickness(0, 12, 0, 12);
            _filasPanel.Children.Add(espera);
            return;
        }
        if (Compacta)
        {
            // Una sola columna en la ventana angosta, como la 1.5 bajo 900 px.
            _filasPanel.Children.Add(Columna(_hechas));
            return;
        }
        var mitad = (_p.Escenas.Count + 1) / 2;
        var dos = new Grid { ColumnSpacing = 32 };
        dos.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        dos.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var a = Columna(_hechas.Take(mitad));
        var b = Columna(_hechas.Skip(mitad));
        Grid.SetColumn(b, 1);
        dos.Children.Add(a);
        dos.Children.Add(b);
        _filasPanel.Children.Add(dos);
    }

    private StackPanel Columna(IEnumerable<FrameworkElement> filas)
    {
        var col = new StackPanel { VerticalAlignment = VerticalAlignment.Top };
        foreach (var f in filas)
        {
            if (col.Children.Count == 0) col.Children.Add(TB.Linea());
            col.Children.Add(f);
        }
        _columnas.Add(col);
        return col;
    }

    private FrameworkElement Fila(EscenaItem s, int indice)
    {
        var cam = _p.Mapeo.TryGetValue(s.Clave, out var c) ? c : 0;
        var fila = new Grid { Height = 44, ColumnSpacing = 12, Padding = new Thickness(4, 0, 4, 0) };
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(26) });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(118) });
        var num = TB.TextoTitulo((indice + 1).ToString(), 15, TB.Peso.SemiBold, TB.Txt3);
        num.VerticalAlignment = VerticalAlignment.Center;
        fila.Children.Add(num);
        var nombre = TB.Texto(s.Nombre, 15);
        nombre.TextWrapping = TextWrapping.NoWrap;
        nombre.TextTrimming = TextTrimming.CharacterEllipsis;
        nombre.VerticalAlignment = VerticalAlignment.Center;
        Grid.SetColumn(nombre, 1);
        fila.Children.Add(nombre);
        var luz = new Border { VerticalAlignment = VerticalAlignment.Center };
        Grid.SetColumn(luz, 2);
        fila.Children.Add(luz);

        var menu = new ComboBox { HorizontalAlignment = HorizontalAlignment.Stretch, VerticalAlignment = VerticalAlignment.Center };
        menu.Items.Add(L.T("ui.noCamera"));
        for (var n = 1; n <= Puente.MaxCam; n++) menu.Items.Add("CAM " + n);
        menu.SelectedIndex = cam is >= 0 and <= Puente.MaxCam ? cam : 0;
        AutomationProperties.SetName(menu, L.T("ui.cameraFor", ("name", s.Nombre)));
        menu.SelectionChanged += (_, _) =>
        {
            if (menu.SelectedIndex >= 0 && menu.SelectedIndex != cam) _p.Mapear(s.Clave, menu.SelectedIndex);
        };
        Grid.SetColumn(menu, 3);
        fila.Children.Add(menu);

        var envoltura = new StackPanel();
        envoltura.Children.Add(fila);
        envoltura.Children.Add(TB.Linea());
        _filas.Add((s, fila, luz));
        return envoltura;
    }

    // MARK: Sin switcher

    private void ArmarPreparacion()
    {
        var ult = _p.UltimaSesion;
        var firma = string.Join("|", _p.Conectando, _p.ErrorConexion, ult?.marca.Id, ult?.host, _p.Destino, _p.Ocupado,
            _p.Buscando, _p.Busco, _p.ErrorBusqueda, _p.MsBusqueda, _p.MarcaBuscada?.Id, string.Join(",", _p.RedesBuscadas),
            string.Join(",", _p.NotasBusqueda), string.Join(",", _p.Encontradas.Select(f => f.Id + f.Etiqueta + f.Contrasena + f.OtraRed)));
        if (firma == _firmaArmado) return;
        _firmaArmado = firma;
        Contenido.Children.Clear();

        var enc = new Grid();
        enc.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        enc.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        enc.Children.Add(TB.TextoTitulo("TALLY", 26, TB.Peso.ExtraBold, null, 1));
        var estado = TB.Texto(_p.Conectando ? L.T("ui.connecting") : L.T("ui.noSwitcher"), 14, TB.Txt2);
        estado.VerticalAlignment = VerticalAlignment.Center;
        Grid.SetColumn(estado, 1);
        enc.Children.Add(estado);
        Contenido.Children.Add(enc);

        if (_p.ErrorConexion is string err)
            Contenido.Children.Add(TB.Texto(L.T("ui.connectFailed", ("error", L.Motor(err))), 14, TB.Orange, FontWeights.SemiBold));

        if (ult is { } u)
        {
            var marca = u.marca;
            var fila = new Grid { ColumnSpacing = 16, Padding = new Thickness(0, 8, 0, 8) };
            fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            if (TB.Logo(marca, 84, 24) is Image logo)
            {
                logo.VerticalAlignment = VerticalAlignment.Center;
                fila.Children.Add(logo);
            }
            var info = new StackPanel { Spacing = 1, VerticalAlignment = VerticalAlignment.Center };
            info.Children.Add(TB.Texto(L.T("ui.lastSession", ("name", marca.Nombre)), 15, null, FontWeights.SemiBold));
            info.Children.Add(TB.TextoMono(_p.Destino, 13, TB.Txt2));
            Grid.SetColumn(info, 1);
            fila.Children.Add(info);
            var reconectar = TB.BotonPrincipal(L.T("ui.reconnect"), _p.ReconectarYa);
            reconectar.IsEnabled = !_p.Ocupado;
            reconectar.VerticalAlignment = VerticalAlignment.Center;
            Grid.SetColumn(reconectar, 2);
            fila.Children.Add(reconectar);
            Contenido.Children.Add(fila);
        }

        Contenido.Children.Add(Encontradas());

        var marcas = new StackPanel { Spacing = 10 };
        marcas.Children.Add(TB.Texto(L.T("ui.pickBrand"), 16, null, FontWeights.SemiBold));
        marcas.Children.Add(GrillaMarcas());
        Contenido.Children.Add(marcas);
        Contenido.Children.Add(TB.Texto(L.T("ui.searchReadOnly"), 14, TB.Txt2));
    }

    private FrameworkElement Encontradas()
    {
        var panel = new StackPanel { Spacing = 8 };
        var cab = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 12 };
        var cabGrid = new Grid();
        cabGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        cabGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        cab.Children.Add(TB.Texto(L.T("ui.onThisNetwork"), 16, null, FontWeights.SemiBold));
        if (_p.Busco && !_p.Buscando)
        {
            var cuenta = TB.Texto(L.T(_p.Encontradas.Count == 1 ? "ui.foundOne" : "ui.foundCount", ("n", _p.Encontradas.Count)), 14, TB.Txt2);
            cuenta.VerticalAlignment = VerticalAlignment.Center;
            cab.Children.Add(cuenta);
        }
        cabGrid.Children.Add(cab);
        FrameworkElement derecha;
        if (_p.Buscando)
        {
            var b = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
            b.Children.Add(new ProgressRing { IsActive = true, Width = 16, Height = 16 });
            b.Children.Add(TB.Texto(L.T("ui.searching"), 13, TB.Txt2));
            derecha = b;
        }
        else
        {
            derecha = TB.Boton(_p.Busco ? L.T("ui.searchAgain") : L.T("ui.search"), () => _p.Buscar(), chico: true);
        }
        derecha.VerticalAlignment = VerticalAlignment.Center;
        Grid.SetColumn(derecha, 1);
        cabGrid.Children.Add(derecha);
        panel.Children.Add(cabGrid);

        if (_p.Busco && !_p.Buscando)
        {
            if (_p.ErrorBusqueda is string e)
            {
                panel.Children.Add(TB.Texto(L.Motor(e), 14, TB.Orange));
            }
            else if (_p.Encontradas.Count == 0)
            {
                var redes = _p.RedesBuscadas.Count == 0 ? "—" : string.Join(", ", _p.RedesBuscadas);
                panel.Children.Add(TB.Texto(_p.MarcaBuscada is Marca mb
                    ? L.T("discNoneBrand", ("name", mb.Nombre), ("nets", redes))
                    : L.T("discNone", ("nets", redes)), 14, TB.Txt2));
            }
            else
            {
                var lista = new StackPanel();
                lista.Children.Add(TB.Linea());
                foreach (var f in _p.Encontradas) lista.Children.Add(FilaEncontrada(f));
                panel.Children.Add(lista);
                if (_p.RedesBuscadas.Count > 0)
                    panel.Children.Add(TB.Texto(L.T("ui.searchedNets", ("nets", string.Join(", ", _p.RedesBuscadas)),
                        ("s", (_p.MsBusqueda / 1000.0).ToString("0.0", System.Globalization.CultureInfo.InvariantCulture))), 13, TB.Txt3));
            }
            // El puerto de AVMatrix ocupado también se avisa cuando no se encontró nada.
            if (_p.ErrorBusqueda is null && _p.NotasBusqueda.Contains("avmatrix-port-busy"))
                panel.Children.Add(TB.Texto(L.T("discAvmBusy"), 13, TB.Yellow));
        }
        return panel;
    }

    private FrameworkElement FilaEncontrada(Encontrada f)
    {
        var fila = new Grid { ColumnSpacing = 16, Height = 60 };
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        fila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        if (TB.Logo(f.Marca, 84, 24) is Image logo)
        {
            logo.VerticalAlignment = VerticalAlignment.Center;
            fila.Children.Add(logo);
        }
        var info = new StackPanel { Spacing = 1, VerticalAlignment = VerticalAlignment.Center };
        var nombre = TB.Texto(f.Etiqueta ?? f.Marca.Nombre, 15, null, FontWeights.SemiBold);
        nombre.TextWrapping = TextWrapping.NoWrap;
        nombre.TextTrimming = TextTrimming.CharacterEllipsis;
        info.Children.Add(nombre);
        var datos = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 10 };
        var dir = TB.TextoMono(f.Puerto is int p ? $"{f.Host}:{p}" : f.Host, 13, TB.Txt2);
        dir.VerticalAlignment = VerticalAlignment.Center;
        datos.Children.Add(dir);
        if (f.Host == "127.0.0.1") datos.Children.Add(TB.Texto(L.T("discThisMac"), 13, TB.Txt2));
        if (f.Contrasena) datos.Children.Add(TB.Texto(L.T("discPassword"), 13, TB.Yellow));
        if (f.OtraRed)
        {
            var otra = TB.Texto(L.T("discOtherNet"), 13, TB.Orange);
            ToolTipService.SetToolTip(otra, L.T("discOtherNetTip", ("nets", string.Join(", ", _p.RedesBuscadas))));
            datos.Children.Add(otra);
        }
        info.Children.Add(datos);
        Grid.SetColumn(info, 1);
        fila.Children.Add(info);
        // Un equipo de otra red no se puede usar hasta cambiarle la IP (como en la 1.5).
        var usar = TB.BotonPrincipal(L.T("ui.connect"), () => Usar(f));
        usar.IsEnabled = !_p.Ocupado && !f.OtraRed;
        usar.VerticalAlignment = VerticalAlignment.Center;
        Grid.SetColumn(usar, 2);
        fila.Children.Add(usar);
        var envoltura = new StackPanel();
        envoltura.Children.Add(fila);
        envoltura.Children.Add(TB.Linea());
        return envoltura;
    }

    /// Conectar en un clic desde la búsqueda (la 1.5 pedía USAR, PROBAR y CONECTAR). Si pide contraseña
    /// (OBS) o hay que elegir cuántas entradas tiene, se abre su diálogo.
    private void Usar(Encontrada f)
    {
        if (f.Contrasena || f.Marca.CampoEntradas is not null) _ventanas.Marca(f.Marca, (f.Host, f.Puerto));
        else _p.Conectar(f.Marca, f.Host, f.Puerto, null);
    }

    private FrameworkElement GrillaMarcas()
    {
        var g = new Grid
        {
            ColumnSpacing = 1,
            RowSpacing = 1,
            Background = TB.P(TB.S2),
            BorderBrush = TB.P(TB.S2),
            BorderThickness = new Thickness(1),
            CornerRadius = new CornerRadius(3),
        };
        for (var i = 0; i < 4; i++) g.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        g.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        g.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        for (var i = 0; i < Marca.Todas.Length; i++)
        {
            var m = Marca.Todas[i];
            var pila = new StackPanel { Spacing = 6, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center };
            if (TB.Logo(m, 110, 24) is Image logo) pila.Children.Add(logo);
            var nombre = TB.Texto(m.Nombre, 14, null, FontWeights.SemiBold);
            nombre.HorizontalAlignment = HorizontalAlignment.Center;
            nombre.TextWrapping = TextWrapping.NoWrap;
            var modelos = TB.Texto(m.Modelos, 12, TB.Txt2);
            modelos.HorizontalAlignment = HorizontalAlignment.Center;
            modelos.TextWrapping = TextWrapping.NoWrap;
            modelos.TextTrimming = TextTrimming.CharacterEllipsis;
            pila.Children.Add(nombre);
            pila.Children.Add(modelos);
            var boton = new Button
            {
                Content = pila,
                Height = 84,
                HorizontalAlignment = HorizontalAlignment.Stretch,
                HorizontalContentAlignment = HorizontalAlignment.Stretch,
                CornerRadius = new CornerRadius(0),
                BorderThickness = new Thickness(0),
            };
            TB.Colores(boton, "Button", TB.Celda, TB.S1, TB.S2, TB.Txt);
            AutomationProperties.SetName(boton, m.Nombre);
            boton.Click += (_, _) => _ventanas.Marca(m, null);
            Grid.SetColumn(boton, i % 4);
            Grid.SetRow(boton, i / 4);
            g.Children.Add(boton);
        }
        return g;
    }
}
