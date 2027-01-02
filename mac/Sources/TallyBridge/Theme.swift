// Colores y letras de TallyComm (CLAUDE.md §19, diseño aprobado el 17 dic 2026). El contenido va
// sólido en estos colores; el vidrio de Apple (Liquid Glass) queda en la capa de controles: barra de
// herramientas, botones del sistema, hojas y menús.

import AppKit
import CoreText
import SwiftUI

/// Ventana angosta (MainView): las dos rutas van una debajo de la otra, con un solo desplazamiento, y cada
/// una se arma más compacta (UI-13, MAPU-03; Javier, 18 dic 2026: la 2.0 también tiene que servir en una
/// ventana chica, p. ej. al costado de OBS o vMix).
private struct CompactKey: EnvironmentKey { static let defaultValue = false }
extension EnvironmentValues {
    var tbCompact: Bool {
        get { self[CompactKey.self] }
        set { self[CompactKey.self] = newValue }
    }
}

enum TB {
    /// Desde este ancho las dos rutas van lado a lado (540 el tally + 400 el IFB + márgenes).
    static let wideLayout: CGFloat = 960
    static let bg = Color(hex: 0x111111)
    static let s1 = Color(hex: 0x1E1E1E)
    static let s2 = Color(hex: 0x2A2A2A)
    static let b1 = Color(hex: 0x3A3A3A)
    static let txt2 = Color(hex: 0xBBBBBB)
    static let txt3 = Color(hex: 0x888888)
    static let red = Color(hex: 0xFF3B3B)
    static let redBg = Color(hex: 0x2D0808)
    // Cada color dice una sola cosa, igual que en TallyComm (Javier, 30 dic 2026): rojo al aire, verde previa, blanco lo que
    // está bien o conectado, amarillo un aviso y naranja una falla.
    static let preview = Color(hex: 0x00D94F)
    static let previewBg = Color(hex: 0x002A11)
    static let yellow = Color(hex: 0xFFCC00)
    static let voice = Color.white          // la voz y los niveles, en blanco (Javier, 31 dic 2026: nada de azul)
    static let voiceText = Color.white
    static let stop = Color(hex: 0xC4161C)  // detener el IFB: sólido, más oscuro que el rojo del aire (el de «Terminar» en TallyComm)
    static let orange = Color(hex: 0xFF8C00)

    /// Barlow Condensed y Share Tech Mono (licencia OFL) van en Resources/fonts si están; sin ellas,
    /// la letra del sistema en ancho condensado y la monoespaciada.
    static func registerFonts() {
        let urls = Bundle.main.urls(forResourcesWithExtension: "ttf", subdirectory: "fonts") ?? []
        for u in urls { CTFontManagerRegisterFontsForURL(u as CFURL, .process, nil) }
    }

    /// Títulos: Barlow Condensed (900 por defecto).
    static func title(_ size: CGFloat, _ weight: Font.Weight = .black) -> Font {
        let name: String
        switch weight {
        case .black: name = "BarlowCondensed-Black"
        case .heavy: name = "BarlowCondensed-ExtraBold"
        case .bold: name = "BarlowCondensed-Bold"
        default: name = "BarlowCondensed-SemiBold"
        }
        if NSFont(name: name, size: size) != nil { return .custom(name, size: size) }
        return .system(size: size, weight: weight).width(.condensed)
    }

    /// Solo para datos: sala, IP, clave.
    static func mono(_ size: CGFloat) -> Font {
        if NSFont(name: "ShareTechMono-Regular", size: size) != nil { return .custom("ShareTechMono-Regular", size: size) }
        return .system(size: size, design: .monospaced)
    }
}

extension Color {
    init(hex: UInt32) {
        self.init(red: Double((hex >> 16) & 0xFF) / 255, green: Double((hex >> 8) & 0xFF) / 255,
                  blue: Double(hex & 0xFF) / 255)
    }
}

/// Lo que está al aire: un bloque sólido, como una luz de tally (sin píldoras ni puntitos).
/// La hora del registro: 24 h, sin importar la preferencia del sistema.
let clockFormatter: DateFormatter = {
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX")
    f.dateFormat = "HH:mm:ss"
    return f
}()

struct Light: View {
    let text: String
    let bg: Color
    let fg: Color
    var size: CGFloat = 14

    var body: some View {
        Text(text)
            .font(TB.title(size, .heavy))
            .tracking(size * 0.06)
            .foregroundStyle(fg)
            .padding(.horizontal, 9)
            .frame(height: size + 12)
            .background(bg, in: RoundedRectangle(cornerRadius: 2))
    }
}

/// Una falla: franja naranja sólida arriba de la ruta afectada, como en un multiviewer.
struct Stripe<Buttons: View>: View {
    let text: String
    @ViewBuilder var buttons: Buttons

    var body: some View {
        HStack(spacing: 12) {
            Text(text)
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(.black)
                .frame(maxWidth: .infinity, alignment: .leading)
                .fixedSize(horizontal: false, vertical: true)
            buttons
        }
        .padding(.vertical, 10)
        .padding(.leading, 24)
        .padding(.trailing, 16)
        .background(TB.orange)
        .accessibilityElement(children: .contain)
        .accessibilityAddTraits(.isStaticText)
    }
}

/// Botón sobre la franja naranja: negro, para que se lea.
struct OnOrangeButton: View {
    let title: String
    let action: () -> Void
    var body: some View {
        Button(action: action) {
            Text(title).font(.system(size: 13, weight: .semibold)).foregroundStyle(.white)
                .padding(.horizontal, 12).frame(height: 28)
                .background(.black, in: RoundedRectangle(cornerRadius: 3))
        }
        .buttonStyle(.plain)
    }
}

extension View {
    /// Vidrio de Apple donde existe (macOS 26 o más); antes, el material del sistema.
    @ViewBuilder func tbGlass<S: Shape>(in shape: S) -> some View {
        if #available(macOS 26.0, *) {
            self.glassEffect(.regular, in: shape)
        } else {
            self.background(.regularMaterial, in: shape)
        }
    }

    /// Botón principal del sistema (en macOS 26, el de vidrio).
    @ViewBuilder func tbProminent() -> some View {
        // Como en el diseño aprobado: fondo blanco, letra negra.
        if #available(macOS 26.0, *) {
            self.buttonStyle(.glassProminent).tint(.white).foregroundStyle(.black)
        } else {
            self.buttonStyle(.borderedProminent).tint(.white).foregroundStyle(.black)
        }
    }

    @ViewBuilder func tbSecondary() -> some View {
        if #available(macOS 26.0, *) {
            self.buttonStyle(.glass)
        } else {
            self.buttonStyle(.bordered)
        }
    }
}
