using Microsoft.UI;
using Microsoft.UI.Text;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Documents;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Imaging;
using Windows.UI;
using Windows.UI.Text;

namespace TallyBridge;

// Colores y letras de TallyComm (CLAUDE.md §19, diseño aprobado el 17 dic 2026), los mismos de la app de
// Mac (mac/Sources/TallyBridge/Theme.swift). El contenido va sólido en estos colores; lo propio de
// Windows (Fluent, el fondo Mica) queda en la barra de título, los botones del sistema y los diálogos.
public static class TB
{
    /// Desde este ancho la ventana usa la tira grande y las entradas en dos columnas (como la Mac).
    public const double AnchoAmplio = 960;

    public static readonly Color Bg = Hex(0x111111);
    public static readonly Color S1 = Hex(0x1E1E1E);
    public static readonly Color S2 = Hex(0x2A2A2A);
    public static readonly Color B1 = Hex(0x3A3A3A);
    public static readonly Color Txt = Colors.White;
    public static readonly Color Txt2 = Hex(0xBBBBBB);
    public static readonly Color Txt3 = Hex(0x888888);
    public static readonly Color Red = Hex(0xFF3B3B);
    public static readonly Color RedBg = Hex(0x2D0808);
    // Cada color dice una sola cosa, igual que en TallyComm (Javier, 30 dic 2026): rojo al aire, verde previa, blanco lo que
    // está bien o conectado, amarillo un aviso y naranja una falla.
    public static readonly Color Preview = Hex(0x00D94F);
    public static readonly Color PreviewBg = Hex(0x002A11);
    public static readonly Color Yellow = Hex(0xFFCC00);
    /// La voz y los niveles, en blanco (Javier, 31 dic 2026: nada de azul).
    public static readonly Color Voz = Colors.White;
    /// Detener el IFB: sólido, más oscuro que el rojo del aire (el de «Terminar» en TallyComm).
    public static readonly Color Detener = Hex(0xC4161C);
    public static readonly Color Orange = Hex(0xFF8C00);
    public static readonly Color Celda = Hex(0x161616);
    public static readonly Color Barra = Hex(0x1A1A1A);

    public static Color Hex(uint h) => ColorHelper.FromArgb(255, (byte)(h >> 16), (byte)(h >> 8), (byte)h);
    public static SolidColorBrush P(Color c) => new(c);

    // Barlow Condensed y Share Tech Mono (licencia OFL) van en Assets\Fonts; si no cargan, Bahnschrift
    // (la condensada de Windows) y Consolas.
    private const string Letras = "ms-appx:///Assets/Fonts/";

    public enum Peso { Black, ExtraBold, Bold, SemiBold }

    private static readonly Dictionary<Peso, FontFamily> Titulos = new();

    /// Títulos: Barlow Condensed (Black por defecto).
    public static FontFamily Titulo(Peso p = Peso.Black)
    {
        if (Titulos.TryGetValue(p, out var f)) return f;
        var archivo = p switch
        {
            Peso.Black => "BarlowCondensed-Black.ttf",
            Peso.ExtraBold => "BarlowCondensed-ExtraBold.ttf",
            Peso.Bold => "BarlowCondensed-Bold.ttf",
            _ => "BarlowCondensed-SemiBold.ttf",
        };
        f = new FontFamily($"{Letras}{archivo}#Barlow Condensed, Bahnschrift");
        Titulos[p] = f;
        return f;
    }

    public static FontWeight PesoDe(Peso p) => p switch
    {
        Peso.Black => FontWeights.Black,
        Peso.ExtraBold => FontWeights.ExtraBold,
        Peso.Bold => FontWeights.Bold,
        _ => FontWeights.SemiBold,
    };

    private static FontFamily? _mono;

    /// Solo para datos: sala, IP, clave.
    public static FontFamily Mono => _mono ??= new FontFamily($"{Letras}ShareTechMono-Regular.ttf#Share Tech Mono, Consolas");

    /// Espaciado entre letras de la Mac (en puntos) a la unidad de WinUI (milésimas de la letra).
    public static int Espaciado(double puntos, double tamano) => (int)Math.Round(puntos / tamano * 1000);

    public static TextBlock Texto(string s, double tamano = 14, Color? color = null, FontWeight? peso = null)
    {
        var t = new TextBlock { Text = s, FontSize = tamano, TextWrapping = TextWrapping.Wrap };
        if (color is Color c) t.Foreground = P(c);
        if (peso is FontWeight w) t.FontWeight = w;
        return t;
    }

    public static TextBlock TextoTitulo(string s, double tamano, Peso p = Peso.Black, Color? color = null, double espaciado = 0)
    {
        var t = new TextBlock
        {
            Text = s,
            FontSize = tamano,
            FontFamily = Titulo(p),
            FontWeight = PesoDe(p),
            TextWrapping = TextWrapping.NoWrap,
        };
        if (espaciado > 0) t.CharacterSpacing = Espaciado(espaciado, tamano);
        if (color is Color c) t.Foreground = P(c);
        return t;
    }

    public static TextBlock TextoMono(string s, double tamano, Color? color = null)
    {
        var t = new TextBlock { Text = s, FontSize = tamano, FontFamily = Mono };
        if (color is Color c) t.Foreground = P(c);
        return t;
    }

    /// Lo que está al aire: un bloque sólido, como una luz de tally (sin píldoras ni puntitos).
    public static Border Luz(string texto, Color fondo, Color letra, double tamano = 14, double margen = 9)
    {
        var t = TextoTitulo(texto, tamano, Peso.ExtraBold, letra, tamano * 0.06);
        t.VerticalAlignment = VerticalAlignment.Center;
        return new Border
        {
            Background = P(fondo),
            CornerRadius = new CornerRadius(2),
            Padding = new Thickness(margen, 0, margen, 0),
            Height = tamano + 12,
            HorizontalAlignment = HorizontalAlignment.Center,
            Child = t,
        };
    }

    /// Una falla: franja naranja sólida arriba de la ruta afectada, como en un multiviewer.
    public static FrameworkElement Franja(string texto, params (string titulo, Action accion)[] botones)
    {
        var g = new Grid { Background = P(Orange), Padding = new Thickness(24, 10, 16, 10), ColumnSpacing = 12 };
        g.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var t = Texto(texto, 14, Colors.Black, FontWeights.SemiBold);
        t.VerticalAlignment = VerticalAlignment.Center;
        g.Children.Add(t);
        var col = 1;
        foreach (var (titulo, accion) in botones)
        {
            g.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            var b = BotonSobreNaranja(titulo, accion);
            Grid.SetColumn(b, col++);
            g.Children.Add(b);
        }
        return g;
    }

    /// Botón sobre la franja naranja: negro, para que se lea.
    public static Button BotonSobreNaranja(string titulo, Action accion)
    {
        var b = new Button
        {
            Content = Texto(titulo, 13, Colors.White, FontWeights.SemiBold),
            Height = 28,
            Padding = new Thickness(12, 0, 12, 0),
            CornerRadius = new CornerRadius(3),
            VerticalAlignment = VerticalAlignment.Center,
        };
        Colores(b, "Button", Hex(0x000000), Hex(0x222222), Hex(0x333333), Colors.White);
        b.Click += (_, _) => accion();
        return b;
    }

    /// Botón principal: fondo blanco y letra negra, como en el diseño aprobado.
    public static Button BotonPrincipal(string titulo, Action accion)
    {
        var b = new Button { Content = titulo, Padding = new Thickness(14, 5, 14, 6) };
        Colores(b, "Button", Colors.White, Hex(0xE6E6E6), Hex(0xCCCCCC), Colors.Black);
        b.Resources["ButtonBackgroundDisabled"] = P(B1);
        b.Resources["ButtonForegroundDisabled"] = P(Txt3);
        b.Resources["ButtonBorderBrushDisabled"] = P(B1);
        b.Click += (_, _) => accion();
        return b;
    }

    public static Button Boton(string titulo, Action accion, bool chico = false)
    {
        var b = new Button { Content = titulo };
        if (chico)
        {
            b.FontSize = 13;
            b.Padding = new Thickness(10, 3, 10, 4);
        }
        b.Click += (_, _) => accion();
        return b;
    }

    /// Los colores de un botón en reposo, con el puntero encima y apretado (estilo liviano de WinUI).
    public static void Colores(Control c, string prefijo, Color fondo, Color encima, Color apretado, Color letra)
    {
        c.Resources[prefijo + "Background"] = P(fondo);
        c.Resources[prefijo + "BackgroundPointerOver"] = P(encima);
        c.Resources[prefijo + "BackgroundPressed"] = P(apretado);
        c.Resources[prefijo + "Foreground"] = P(letra);
        c.Resources[prefijo + "ForegroundPointerOver"] = P(letra);
        c.Resources[prefijo + "ForegroundPressed"] = P(letra);
        c.Resources[prefijo + "BorderBrush"] = P(fondo);
        c.Resources[prefijo + "BorderBrushPointerOver"] = P(encima);
        c.Resources[prefijo + "BorderBrushPressed"] = P(apretado);
    }

    /// Una línea fina (las listas van con líneas, no con tarjetas).
    public static Border Linea(Color? c = null) => new() { Height = 1, Background = P(c ?? S2) };

    public static Image? Logo(Marca m, double ancho, double alto)
    {
        try
        {
            return new Image
            {
                Source = new BitmapImage(new Uri($"ms-appx:///Assets/brand/{m.Id}.png")),
                Width = ancho,
                Height = alto,
                Stretch = Stretch.Uniform,
            };
        }
        catch
        {
            return null;
        }
    }

    /// Los pasos de la guía traen **negrita** (el mismo texto de la 1.5).
    public static TextBlock ConNegrita(string s, double tamano)
    {
        // Las guías del catálogo marcan **negrita** y `datos` (puertos, menús); los datos van en letra mono.
        var t = new TextBlock { FontSize = tamano, TextWrapping = TextWrapping.Wrap };
        var negrita = false;
        var codigo = false;
        var trozo = new System.Text.StringBuilder();
        void Cerrar()
        {
            if (trozo.Length == 0) return;
            var run = new Run { Text = trozo.ToString() };
            trozo.Clear();
            if (codigo) run.FontFamily = Mono;
            if (negrita)
            {
                var b = new Bold();
                b.Inlines.Add(run);
                t.Inlines.Add(b);
            }
            else
            {
                t.Inlines.Add(run);
            }
        }
        for (var i = 0; i < s.Length; i++)
        {
            if (s[i] == '*' && i + 1 < s.Length && s[i + 1] == '*')
            {
                Cerrar();
                negrita = !negrita;
                i++;
            }
            else if (s[i] == '`')
            {
                Cerrar();
                codigo = !codigo;
            }
            else
            {
                trozo.Append(s[i]);
            }
        }
        Cerrar();
        return t;
    }

    /// La hora del registro: 24 h.
    public static string Hora(DateTime d) => d.ToString("HH:mm:ss", System.Globalization.CultureInfo.InvariantCulture);
}
