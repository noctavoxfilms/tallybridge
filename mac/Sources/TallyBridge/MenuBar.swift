// TallyBridge en la barra de menús (ELE-12): la tira de cámaras en chico, el evento y lo de siempre.
// Cerrar la ventana no corta nada: la app sigue acá con el tally.

import AppKit
import SwiftUI

struct MenuBarLabel: View {
    private var bridge: Bridge { .shared }
    var body: some View {
        Image(nsImage: Self.dot(color))
            .accessibilityLabel("TallyBridge")
    }

    var color: NSColor {
        if bridge.operating && !bridge.connected { return NSColor(TB.orange) }
        if bridge.connected && !bridge.pgmCams.isEmpty { return NSColor(TB.red) }
        if bridge.connected { return .labelColor }
        return .secondaryLabelColor
    }

    /// Un punto de color (la barra de menús pinta las imágenes en blanco y negro si son plantilla).
    static func dot(_ c: NSColor) -> NSImage {
        let img = NSImage(size: NSSize(width: 14, height: 14), flipped: false) { r in
            c.setFill()
            NSBezierPath(ovalIn: r.insetBy(dx: 3, dy: 3)).fill()
            return true
        }
        img.isTemplate = false
        return img
    }
}

struct MenuBarView: View {
    private var bridge: Bridge { .shared }
    private var ifb: IFBController { .shared }
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                BrandMark(size: 17)
                Spacer()
                if !bridge.room.isEmpty { Text(bridge.room).font(TB.mono(14)) }
            }
            mini
            if ifb.running { ifbRow }
            VStack(alignment: .leading, spacing: 2) {
                item(t("ui.openApp")) { open() }
                if ifb.running { item(t("ui.ifbStop")) { ifb.stop() } }
                if bridge.operating { item(t("ui.disconnectSwitcher")) { bridge.disconnect() } }
                SettingsLink { Text(t("ui.settingsMenu")).frame(maxWidth: .infinity, alignment: .leading) }
                    .buttonStyle(.plain).padding(.horizontal, 10).frame(height: 30)
                Divider().padding(.vertical, 4)
                item(t("ui.quit")) { AppQuit.now() }
            }
        }
        .padding(12)
        .frame(width: 320)
    }

    var mini: some View {
        HStack(spacing: 1) {
            ForEach(1...bridge.cells, id: \.self) { cam in
                let look = bridge.connected ? bridge.look(cam) : .none
                let (bg, fg): (Color, Color) = switch look {
                case .pgm: (TB.redBg, TB.red)
                case .pvw: (TB.previewBg, TB.preview)
                case .free: (Color(hex: 0x161616), Color(hex: 0x9A9A9A))
                case .none: (TB.bg, Color(hex: 0x4A4A4A))
                }
                Text("\(cam)").font(TB.title(bridge.cells > 8 ? 17 : 22)).foregroundStyle(fg)
                    .frame(maxWidth: .infinity).frame(height: 40).background(bg)
            }
        }
        .background(TB.b1)
        .clipShape(RoundedRectangle(cornerRadius: 3))
        .accessibilityElement(children: .combine)
        .accessibilityLabel(t("ui.stripLabel"))
    }

    /// El IFB en chico: su estado, cuántos Talent escuchan y lo que reciben.
    var ifbRow: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Text("IFB").font(TB.title(16, .heavy)).tracking(0.6)
                switch ifb.phase {
                case .publishing: Light(text: t("ui.ifbPublishing"), bg: TB.voice, fg: .black, size: 12)
                case .reconnecting, .retrying: Light(text: t("ui.ifbReconnectingBlock"), bg: TB.orange, fg: .black, size: 12)
                default: Light(text: t("ui.ifbStartingBlock"), bg: TB.s2, fg: TB.txt2, size: 12)
                }
                Spacer()
                if ifb.publishing {
                    Text(t("ui.ifbListeningCount", ["n": ifb.listeners.count])).font(.system(size: 13)).foregroundStyle(TB.txt2)
                }
            }
            if ifb.publishing { MeterBar(db: ifb.levels.outputDb, peak: ifb.levels.outputPeakDb, ghost: nil) }
        }
        .accessibilityElement(children: .combine)
    }

    func item(_ title: String, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title).frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 10)
        .frame(height: 30)
    }

    func open() {
        openWindow(id: "main")
        NSApp.activate(ignoringOtherApps: true)
    }
}
