using Microsoft.UI;
using Microsoft.UI.Text;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Controls;
using Windows.UI;

namespace TallyBridge;

// Los diálogos de la ventana: el evento de TallyComm, una marca (su guía, PROBAR y CONECTAR), el
// registro y los ajustes. En la Mac son hojas (EventSheet, BrandSheet, LogView, Settings); acá son
// ContentDialog de Fluent. WinUI deja abrir uno a la vez.
public sealed class Ventanas
{
    private readonly Puente _p;
    private readonly FrameworkElement _raiz;
    private readonly string _version;
    private bool _abierto;

    /// «Salir de TallyBridge» desde los ajustes (en Windows el ícono de la bandeja suele quedar escondido).
    public Action? Salir { get; init; }

    public Ventanas(Puente p, FrameworkElement raiz, string version)
    {
        _p = p;
        _raiz = raiz;
        _version = version;
    }

    private ContentDialog Nuevo(double ancho)
    {
        var d = new ContentDialog
        {
            XamlRoot = _raiz.XamlRoot,
            RequestedTheme = ElementTheme.Dark,
            DefaultButton = ContentDialogButton.Primary,
        };
        if (Application.Current.Resources.TryGetValue("DefaultContentDialogStyle", out var st) && st is Style s) d.Style = s;
        d.Resources["ContentDialogMaxWidth"] = ancho;
        // El botón principal blanco con letra negra, como en el diseño aprobado.
        d.Resources["AccentButtonBackground"] = TB.P(Colors.White);
        d.Resources["AccentButtonBackgroundPointerOver"] = TB.P(TB.Hex(0xE6E6E6));
        d.Resources["AccentButtonBackgroundPressed"] = TB.P(TB.Hex(0xCCCCCC));
        d.Resources["AccentButtonBackgroundDisabled"] = TB.P(TB.B1);
        d.Resources["AccentButtonForeground"] = TB.P(Colors.Black);
        d.Resources["AccentButtonForegroundPointerOver"] = TB.P(Colors.Black);
        d.Resources["AccentButtonForegroundPressed"] = TB.P(Colors.Black);
        d.Resources["AccentButtonForegroundDisabled"] = TB.P(TB.Txt3);
        d.Resources["AccentButtonBorderBrush"] = TB.P(Colors.White);
        d.Resources["AccentButtonBorderBrushPointerOver"] = TB.P(TB.Hex(0xE6E6E6));
        d.Resources["AccentButtonBorderBrushPressed"] = TB.P(TB.Hex(0xCCCCCC));
        return d;
    }

    private async Task Mostrar(ContentDialog d)
    {
        if (_abierto || _raiz.XamlRoot is null || !Idioma.Cargado) return;
        _abierto = true;
        try { await d.ShowAsync(); }
        catch (Exception ex) { Prueba.Anotar("diálogo: " + ex.Message); }
        finally { _abierto = false; }
    }

    private static TextBlock Etiqueta(string s) => TB.Texto(s, 14, TB.Txt2);

    private static TextBox Campo(string texto, string ayuda, double tamano, bool mono = true)
    {
        var t = new TextBox
        {
            Text = texto,
            PlaceholderText = ayuda,
            FontSize = tamano,
            IsSpellCheckEnabled = false,
            IsTextPredictionEnabled = false,
        };
        if (mono) t.FontFamily = TB.Mono;
        return t;
    }

    // MARK: Evento

    /// «Conecta tu evento»: sala y clave de la switcher (la «SWITCHER API KEY» del evento en tallycomm.com).
    /// Se guarda sin tocar la switcher; si hay cámaras encendidas, pasan a la sala nueva.
    public async void Evento()
    {
        if (_abierto) return;
        var d = Nuevo(560);
        d.Title = L.T("ui.eventTitle");
        var panel = new StackPanel { Spacing = 16 };
        panel.Children.Add(TB.Texto(L.T("ui.eventText"), 15, TB.Hex(0xDDDDDD)));

        var sala = Campo(_p.Sala, L.T("ui.roomPlaceholder"), 17);
        AutomationProperties.SetName(sala, L.T("ui.room"));
        var salaPanel = new StackPanel { Spacing = 6 };
        salaPanel.Children.Add(Etiqueta(L.T("ui.room")));
        salaPanel.Children.Add(sala);
        salaPanel.Children.Add(TB.Texto(L.T("hint.room"), 13, TB.Txt2));
        panel.Children.Add(salaPanel);

        var clave = new PasswordBox
        {
            Password = _p.Clave,
            PlaceholderText = L.T("ui.apiKeyPlaceholder"),
            FontSize = 17,
            PasswordRevealMode = PasswordRevealMode.Peek,
        };
        AutomationProperties.SetName(clave, L.T("ui.switcherKey"));
        var clavePanel = new StackPanel { Spacing = 6 };
        clavePanel.Children.Add(Etiqueta(L.T("ui.switcherKey")));
        clavePanel.Children.Add(clave);
        clavePanel.Children.Add(TB.Texto(L.T("ui.apiKeyHint"), 13, TB.Txt2));
        panel.Children.Add(clavePanel);

        var url = Campo(_p.Servidor, "https://tallycomm.com", 14);
        AutomationProperties.SetName(url, L.T("ui.serverUrl"));
        var urlPanel = new StackPanel { Spacing = 6 };
        urlPanel.Children.Add(Etiqueta(L.T("ui.serverUrl")));
        urlPanel.Children.Add(url);
        urlPanel.Children.Add(TB.Texto(L.T("hint.serverUrl"), 13, TB.Txt2));
        panel.Children.Add(new Expander
        {
            Header = L.T("ui.advanced"),
            Content = urlPanel,
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Stretch,
        });

        var error = TB.Texto("", 14, TB.Orange, FontWeights.SemiBold);
        error.Visibility = Visibility.Collapsed;
        panel.Children.Add(error);
        d.Content = panel;
        d.PrimaryButtonText = L.T("ui.save");
        d.CloseButtonText = L.T("ui.cancel");

        void Habilitar() => d.IsPrimaryButtonEnabled = sala.Text.Trim().Length > 0 && clave.Password.Length > 0;
        sala.TextChanged += (_, _) => Habilitar();
        clave.PasswordChanged += (_, _) => Habilitar();
        Habilitar();

        d.PrimaryButtonClick += async (_, args) =>
        {
            var espera = args.GetDeferral();
            try
            {
                var e = await _p.GuardarEvento(url.Text.Trim(), sala.Text.Trim(), clave.Password);
                if (e is not null)
                {
                    args.Cancel = true;
                    error.Text = L.Motor(e);
                    error.Visibility = Visibility.Visible;
                }
            }
            finally
            {
                espera.Complete();
            }
        };
        await Mostrar(d);
    }

    // MARK: Una marca

    /// La marca elegida a mano o desde la búsqueda: su guía, sus campos, PROBAR y CONECTAR.
    public async void Marca(Marca m, (string host, int? puerto)? previo)
    {
        if (_abierto) return;
        _p.Prueba = null;
        _p.ErrorConexion = null;
        var d = Nuevo(640);

        var titulo = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 14 };
        if (TB.Logo(m, 96, 28) is Image logo) titulo.Children.Add(logo);
        var nombre = TB.Texto(m.Nombre, 22, null, FontWeights.Bold);
        nombre.VerticalAlignment = VerticalAlignment.Center;
        titulo.Children.Add(nombre);
        d.Title = titulo;

        var panel = new StackPanel { Spacing = 16 };

        // La guía de la 1.5, paso por paso.
        var guia = new StackPanel { Spacing = 8 };
        guia.Children.Add(TB.Texto(L.T(m.PrefijoClave + "Guide"), 14, TB.Txt2, FontWeights.SemiBold));
        for (var i = 1; i <= m.PasosGuia; i++)
        {
            var paso = new Grid { ColumnSpacing = 10 };
            paso.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(16) });
            paso.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            paso.Children.Add(TB.TextoTitulo(i.ToString(), 16, TB.Peso.ExtraBold, TB.Blue));
            var texto = TB.ConNegrita(L.T(m.PrefijoClave + "Step" + i), 14);
            Grid.SetColumn(texto, 1);
            paso.Children.Add(texto);
            guia.Children.Add(paso);
        }
        panel.Children.Add(new Border
        {
            Background = TB.P(TB.S1),
            CornerRadius = new CornerRadius(3),
            Padding = new Thickness(16),
            Child = guia,
        });

        // Los campos.
        var campos = new Grid { ColumnSpacing = 12, RowSpacing = 6 };
        campos.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        campos.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var fila = 0;
        void Agregar(FrameworkElement? etiqueta, FrameworkElement control)
        {
            campos.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            if (etiqueta is not null)
            {
                etiqueta.VerticalAlignment = VerticalAlignment.Center;
                Grid.SetRow(etiqueta, fila);
                campos.Children.Add(etiqueta);
            }
            Grid.SetRow(control, fila);
            Grid.SetColumn(control, 1);
            campos.Children.Add(control);
            fila++;
        }

        string hostInicial, puertoInicial;
        if (previo is { } pv)
        {
            hostInicial = pv.host;
            puertoInicial = (pv.puerto ?? _p.Puerto(m))?.ToString() ?? "";
        }
        else
        {
            hostInicial = _p.Host(m);
            puertoInicial = _p.Puerto(m)?.ToString() ?? "";
        }

        var host = Campo(hostInicial, "192.168.0.10", 15);
        AutomationProperties.SetName(host, L.T("ui.address"));
        var hostFila = new Grid { ColumnSpacing = 6 };
        hostFila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        hostFila.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        hostFila.Children.Add(host);
        if (_p.Historial.TryGetValue(m.Id, out var pasadas) && pasadas.Count > 0)
        {
            var menu = new MenuFlyout();
            foreach (var h in pasadas)
            {
                var item = new MenuFlyoutItem { Text = h, FontFamily = TB.Mono };
                item.Click += (_, _) => host.Text = h;
                menu.Items.Add(item);
            }
            var historial = new DropDownButton { Content = new FontIcon { Glyph = "\uE81C", FontSize = 14 }, Flyout = menu };
            ToolTipService.SetToolTip(historial, L.T("ui.pastAddresses"));
            AutomationProperties.SetName(historial, L.T("ui.pastAddresses"));
            Grid.SetColumn(historial, 1);
            hostFila.Children.Add(historial);
        }
        Agregar(Etiqueta(L.T("ui.address")), hostFila);
        Agregar(null, TB.Texto(m.AyudaHost, 12, TB.Txt2));

        TextBox? puerto = null;
        if (m.CampoPuerto is not null)
        {
            puerto = Campo(puertoInicial, "", 15);
            puerto.Width = 110;
            puerto.HorizontalAlignment = HorizontalAlignment.Left;
            AutomationProperties.SetName(puerto, L.T("ui.port"));
            Agregar(Etiqueta(L.T("ui.port")), puerto);
            if (m.AyudaPuerto is string ap) Agregar(null, TB.Texto(ap, 12, TB.Txt2));
        }

        ComboBox? entradas = null;
        if (m.CampoEntradas is not null)
        {
            entradas = new ComboBox { Width = 110 };
            foreach (var n in m.OpcionesEntradas) entradas.Items.Add(n.ToString());
            var actual = _p.Entradas(m) ?? 8;
            var idx = Array.IndexOf(m.OpcionesEntradas, actual);
            if (idx < 0) idx = Array.IndexOf(m.OpcionesEntradas, 8);
            entradas.SelectedIndex = idx < 0 ? 0 : idx;
            AutomationProperties.SetName(entradas, L.T("ui.inputCount"));
            Agregar(Etiqueta(L.T("ui.inputCount")), entradas);
            if (m.AyudaEntradas is string ae) Agregar(null, TB.Texto(ae, 12, TB.Txt2));
        }

        if (m.Id == "obs")
        {
            var clave = new PasswordBox { Password = _p.ContrasenaObs };
            AutomationProperties.SetName(clave, L.T("ui.password"));
            clave.PasswordChanged += (_, _) => _p.ContrasenaObs = clave.Password;
            var cp = new StackPanel { Spacing = 4 };
            cp.Children.Add(clave);
            cp.Children.Add(TB.Texto(L.T("ui.passwordHint"), 12, TB.Txt3));
            Agregar(Etiqueta(L.T("ui.password")), cp);
        }
        panel.Children.Add(campos);

        var resultado = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
        var error = TB.Texto("", 14, TB.Orange, FontWeights.SemiBold);
        panel.Children.Add(resultado);
        panel.Children.Add(error);
        d.Content = panel;
        d.CloseButtonText = L.T("ui.cancel");

        int? Puerto() => puerto is not null && int.TryParse(puerto.Text.Trim(), out var n) ? n : null;
        int? Entradas() => entradas is not null && entradas.SelectedIndex >= 0 ? m.OpcionesEntradas[entradas.SelectedIndex] : null;

        void Refrescar()
        {
            var hayHost = host.Text.Trim().Length > 0;
            d.SecondaryButtonText = _p.Probando ? L.T("ui.probing") : L.T("ui.probe");
            d.IsSecondaryButtonEnabled = !_p.Probando && hayHost;
            d.PrimaryButtonText = _p.Ocupado ? L.T("ui.connectingBtn") : L.T("ui.connect");
            d.IsPrimaryButtonEnabled = !_p.Ocupado && hayHost;
            resultado.Children.Clear();
            if (_p.Prueba is { } pr)
            {
                if (pr.Ok)
                {
                    var quien = pr.Equipo ?? m.Nombre;
                    resultado.Children.Add(new FontIcon { Glyph = "\uE73E", FontSize = 14, Foreground = TB.P(Colors.White) });
                    resultado.Children.Add(TB.Texto(pr.Fuentes > 0
                        ? L.T("ui.probeOkSources", ("name", quien), ("n", pr.Fuentes))
                        : L.T("ui.probeOk", ("name", quien)), 14, Colors.White, FontWeights.SemiBold));
                }
                else if (!pr.RedLocal)
                {
                    resultado.Children.Add(TB.Texto(L.T("ui.probeFailed", ("error", L.Motor(pr.Error ?? "?"))), 14, TB.Orange,
                        FontWeights.SemiBold));
                }
            }
            error.Text = _p.ErrorConexion is string err ? L.T("ui.connectFailed", ("error", L.Motor(err))) : "";
            error.Visibility = error.Text.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
        }

        host.TextChanged += (_, _) =>
        {
            _p.Prueba = null; // el resultado era de otra dirección
            Refrescar();
        };
        if (puerto is not null) puerto.TextChanged += (_, _) => { _p.Prueba = null; Refrescar(); };

        d.SecondaryButtonClick += (_, args) =>
        {
            args.Cancel = true;
            _p.Probar(m, host.Text, Puerto());
        };
        d.PrimaryButtonClick += (_, args) =>
        {
            args.Cancel = true;
            _p.Conectar(m, host.Text, Puerto(), Entradas());
        };

        var probaba = _p.Probando;
        void AlCambiar()
        {
            Refrescar();
            if (_p.Conectada) d.Hide();
            // Al apretar PROBAR el foco pasa a ese botón y Windows le quita el blanco a CONECTAR (el botón
            // por omisión solo se marca si nadie más tiene el foco). Al terminar la prueba vuelve al campo.
            if (probaba && !_p.Probando) host.Focus(FocusState.Programmatic);
            probaba = _p.Probando;
        }
        _p.Cambio += AlCambiar;
        d.Closed += (_, _) => _p.Cambio -= AlCambiar;
        Refrescar();
        await Mostrar(d);
    }

    // MARK: Registro

    public async void Registro()
    {
        if (_abierto) return;
        var d = Nuevo(760);
        d.Title = L.T("ui.activityLog");
        var lista = new ListView { SelectionMode = ListViewSelectionMode.None, Height = 440 };
        LineaRegistro? ultima = null;

        void Llenar()
        {
            var desde = ultima is null ? -1 : _p.Registro.LastIndexOf(ultima);
            if (ultima is not null && desde < 0)
            {
                lista.Items.Clear();
                desde = -1;
            }
            for (var i = desde + 1; i < _p.Registro.Count; i++) lista.Items.Add(FilaRegistro(_p.Registro[i]));
            if (_p.Registro.Count == 0) lista.Items.Clear();
            ultima = _p.Registro.Count > 0 ? _p.Registro[^1] : null;
            if (lista.Items.Count > 0) lista.ScrollIntoView(lista.Items[lista.Items.Count - 1]);
        }

        d.Content = lista;
        d.SecondaryButtonText = L.T("ui.clearLog");
        d.CloseButtonText = L.T("ui.close");
        d.DefaultButton = ContentDialogButton.Close;
        d.SecondaryButtonClick += (_, args) =>
        {
            args.Cancel = true;
            _p.LimpiarRegistro();
            lista.Items.Clear();
            ultima = null;
        };
        void AlCambiar() => Llenar();
        _p.Cambio += AlCambiar;
        d.Closed += (_, _) => _p.Cambio -= AlCambiar;
        d.Opened += (_, _) => Llenar();
        await Mostrar(d);
    }

    private static FrameworkElement FilaRegistro(LineaRegistro l)
    {
        var g = new Grid { ColumnSpacing = 10, Padding = new Thickness(0, 3, 0, 3) };
        g.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        g.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        g.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        g.Children.Add(TB.Texto(TB.Hora(l.Fecha), 13, TB.Txt2));
        var (glifo, color) = l.Tipo switch
        {
            "success" => ("\uE73E", Colors.White),
            "error" => ("\uE711", TB.Red),
            "warn" => ("\uE7BA", TB.Yellow),
            _ => ("\uE946", TB.Txt3),
        };
        var icono = new FontIcon { Glyph = glifo, FontSize = 12, Foreground = TB.P(color), VerticalAlignment = VerticalAlignment.Center };
        AutomationProperties.SetName(icono, l.Tipo);
        Grid.SetColumn(icono, 1);
        g.Children.Add(icono);
        var texto = TB.Texto(L.Registro(l), 13);
        texto.IsTextSelectionEnabled = true;
        Grid.SetColumn(texto, 2);
        g.Children.Add(texto);
        return g;
    }

    // MARK: Guía del IFB

    /// «Audio de programa sin la voz del Talent»: tres caminos, que sirven con cualquier marca de switcher.
    public async void GuiaIfb()
    {
        if (_abierto) return;
        var d = Nuevo(700);
        d.Title = L.T("ui.ifbGuideTitle");
        d.CloseButtonText = L.T("ui.close");
        d.DefaultButton = ContentDialogButton.Close;
        var panel = new StackPanel();
        var intro = TB.Texto(L.T("ui.ifbGuideIntro"), 15, TB.Hex(0xDDDDDD));
        intro.Margin = new Thickness(0, 0, 0, 14);
        panel.Children.Add(intro);
        for (var i = 1; i <= 3; i++)
        {
            panel.Children.Add(TB.Linea(TB.B1));
            var fila = new Grid { ColumnSpacing = 10, Margin = new Thickness(0, 14, 0, 14) };
            fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(18) });
            fila.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            fila.Children.Add(TB.TextoTitulo(i.ToString(), 20, TB.Peso.ExtraBold, TB.Txt3));
            var textos = new StackPanel { Spacing = 4 };
            textos.Children.Add(TB.Texto(L.T($"ui.ifbGuide{i}Title"), 16, null, FontWeights.SemiBold));
            textos.Children.Add(TB.Texto(L.T($"ui.ifbGuide{i}"), 14, TB.Hex(0xDDDDDD)));
            Grid.SetColumn(textos, 1);
            fila.Children.Add(textos);
            panel.Children.Add(fila);
        }
        d.Content = new ScrollViewer { Content = panel, Padding = new Thickness(0, 0, 14, 0) };
        await Mostrar(d);
    }

    // MARK: Ajustes

    public async void Ajustes()
    {
        if (_abierto) return;
        var d = Nuevo(520);
        d.CloseButtonText = L.T("ui.close");
        d.DefaultButton = ContentDialogButton.Close;
        // Lo que se abre cuando este diálogo termina de cerrarse (WinUI deja uno a la vez).
        Action? despues = null;
        void Cerrar(Action? luego)
        {
            despues = luego;
            d.Hide();
        }

        void Armar()
        {
            d.Title = L.T("ui.settings");
            d.CloseButtonText = L.T("ui.close");
            var panel = new StackPanel { Spacing = 18 };

            var idioma = new ComboBox { Header = L.T("ui.language"), MinWidth = 200 };
            idioma.Items.Add("Español");
            idioma.Items.Add("English");
            idioma.SelectedIndex = Idioma.Codigo == "es" ? 0 : 1;
            idioma.SelectionChanged += (_, _) =>
            {
                Idioma.Poner(idioma.SelectedIndex == 0 ? "es" : "en");
                Armar();
            };
            panel.Children.Add(idioma);

            var evento = new StackPanel { Spacing = 6 };
            evento.Children.Add(Etiqueta(L.T("ui.event")));
            evento.Children.Add(TB.Boton(L.T("ui.eventMenu"), () => Cerrar(Evento)));
            panel.Children.Add(evento);

            var archivo = new StackPanel { Spacing = 6 };
            archivo.Children.Add(Etiqueta(L.T("ui.configFile")));
            var ruta = TB.TextoMono(RutaConfig(), 12);
            ruta.IsTextSelectionEnabled = true;
            ruta.TextWrapping = TextWrapping.Wrap;
            archivo.Children.Add(ruta);
            panel.Children.Add(archivo);

            panel.Children.Add(TB.Linea());
            var pie = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
            pie.Children.Add(TB.Boton(L.T("ui.about"), () => Cerrar(AcercaDe)));
            pie.Children.Add(TB.Boton(L.T("ui.quit"), () => Cerrar(Salir)));
            panel.Children.Add(pie);
            d.Content = panel;
        }

        Armar();
        await Mostrar(d);
        despues?.Invoke();
    }

    /// Dónde está de verdad la configuración. En el paquete de la Store, quien ya usaba la 1.5 sigue con su archivo de
    /// siempre; para los demás, Windows lo guarda en la carpeta propia del paquete, que se borra al desinstalar.
    private static string RutaConfig()
    {
        const string archivo = @".tallybridge\tallybridge-config.json";
        try
        {
            var propia = Path.Combine(Windows.Storage.ApplicationData.Current.LocalCacheFolder.Path, "Roaming", archivo);
            if (File.Exists(propia))
                return propia.Replace(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "%LOCALAPPDATA%");
        }
        catch { } // Sin paquete no hay carpeta propia.
        return @"%APPDATA%\" + archivo;
    }

    // MARK: Acerca de

    /// Versión, de quién es y las licencias de lo que lleva adentro (las letras y la biblioteca del motor
    /// piden que su aviso vaya con el programa).
    public async void AcercaDe()
    {
        if (_abierto) return;
        var d = Nuevo(560);
        d.Title = "TallyBridge";
        d.CloseButtonText = L.T("ui.close");
        d.DefaultButton = ContentDialogButton.Close;
        var panel = new StackPanel { Spacing = 14 };
        panel.Children.Add(TB.Texto(L.T("ui.versionLabel", ("v", _version)), 15));
        panel.Children.Add(TB.Texto(L.T("ui.aboutText"), 14, TB.Hex(0xDDDDDD)));
        panel.Children.Add(TB.Texto("Copyright © 2025 Noctavox", 14, TB.Txt2));
        panel.Children.Add(new HyperlinkButton
        {
            Content = "tallycomm.com",
            NavigateUri = new Uri("https://tallycomm.com"),
            Padding = new Thickness(0),
        });

        var licencias = new StackPanel { Spacing = 14 };
        licencias.Children.Add(TB.Texto(L.T("ui.aboutBrands"), 13, TB.Txt2));
        foreach (var (nombre, archivo) in new[]
                 {
                     ("Barlow Condensed", @"Assets\Fonts\OFL-BarlowCondensed.txt"),
                     ("Share Tech Mono", @"Assets\Fonts\OFL-ShareTechMono.txt"),
                     ("coder/websocket", @"Assets\licencia-websocket.txt"),
                     ("LiveKit, WebRTC, Chromium, JSON for Modern C++", @"Assets\licencias-audio.txt"),
                 })
        {
            string texto;
            try { texto = File.ReadAllText(Path.Combine(AppContext.BaseDirectory, archivo)).Trim(); }
            catch { continue; }
            var uno = new StackPanel { Spacing = 4 };
            uno.Children.Add(TB.Texto(nombre, 14, null, FontWeights.SemiBold));
            var t = TB.Texto(texto, 12, TB.Txt2);
            t.IsTextSelectionEnabled = true;
            uno.Children.Add(t);
            licencias.Children.Add(uno);
        }
        panel.Children.Add(new Expander
        {
            Header = L.T("ui.aboutLicenses"),
            Content = new ScrollViewer { Content = licencias, MaxHeight = 260, Padding = new Thickness(0, 0, 14, 0) },
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Stretch,
        });
        d.Content = panel;
        await Mostrar(d);
    }
}
