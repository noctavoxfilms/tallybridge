// La ventana: barra de herramientas (vidrio), las dos rutas, Tally e IFB, una al lado de la otra, y
// la barra de actividad abajo. Diseño aprobado el 17 dic 2026 («TallyBridge 2.0: diseño de la
// pantalla principal»).

import SwiftUI

struct MainView: View {
    @Bindable private var bridge = Bridge.shared
    private var lang: Lang { .shared }

    var body: some View {
        GeometryReader { g in
            if g.size.width >= TB.wideLayout {
                VStack(spacing: 0) {
                    HStack(spacing: 1) {
                        TallyColumn()
                            .frame(minWidth: 540, maxWidth: .infinity, maxHeight: .infinity)
                        IFBColumn()
                            .frame(width: 400)
                            .frame(maxHeight: .infinity)
                    }
                    .background(TB.s2)
                    ActivityBar()
                }
            } else {
                // Angosta: las franjas de las dos rutas quedan fijas arriba (una caída del IFB no se esconde
                // debajo del desplazamiento) y las rutas, una debajo de la otra.
                VStack(spacing: 0) {
                    TallyColumn().stripes
                    IFBColumn().stripe
                    ScrollView {
                        VStack(spacing: 1) {
                            TallyColumn()
                            IFBColumn()
                        }
                        .background(TB.s2)
                    }
                    ActivityBar(entries: 1)
                }
                .environment(\.tbCompact, true)
            }
        }
        .background(TB.bg)
        .modifier(MainToolbar())
        .hiddenWindowTitle()
        .sheet(isPresented: $bridge.showEvent) { EventSheet() }
        .sheet(item: $bridge.setupBrand) { BrandSheet(brand: $0) }
        .sheet(isPresented: $bridge.showLog) { LogView() }
        .id(lang.code) // cambiar de idioma vuelve a dibujar todo, también lo que no lee `t()` en el cuerpo
    }
}

/// La marca a la izquierda; el evento y los ajustes a la derecha.
struct MainToolbar: ViewModifier {
    func body(content: Content) -> some View {
        if #available(macOS 26.0, *) {
            content.toolbar {
                ToolbarItem(placement: .navigation) { BrandMark() }
                    .sharedBackgroundVisibility(.hidden)
                ToolbarSpacer(.flexible)
                ToolbarItem { EventButton() }
                ToolbarItem { settings }
            }
        } else {
            content.toolbar {
                ToolbarItem(placement: .navigation) { BrandMark() }
                ToolbarItem { Spacer() }
                ToolbarItem { EventButton() }
                ToolbarItem { settings }
            }
        }
    }

    var settings: some View {
        SettingsLink { Image(systemName: "gearshape") }.help(t("ui.settings"))
    }
}

private extension View {
    @ViewBuilder func hiddenWindowTitle() -> some View {
        if #available(macOS 15.0, *) {
            self.toolbar(removing: .title)
        } else {
            self
        }
    }
}

/// TALLY en blanco y BRIDGE en rojo, como la marca de la 1.5.
struct BrandMark: View {
    var size: CGFloat = 21
    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            (Text("TALLY").foregroundStyle(.white) + Text("BRIDGE").foregroundStyle(TB.red))
                .font(TB.title(size))
                .tracking(size * 0.08)
                .accessibilityLabel("TallyBridge")
            Text(Bridge.shared.version).font(.system(size: 12)).foregroundStyle(TB.txt2)
                .accessibilityLabel(t("ui.versionLabel", ["v": Bridge.shared.version]))
        }
        .padding(.horizontal, 6)
    }
}

/// El evento de TallyComm, arriba: la sala, o «Sin evento». Abre la hoja del evento.
struct EventButton: View {
    private var bridge: Bridge { .shared }
    var body: some View {
        Button { bridge.showEvent = true } label: {
            if bridge.room.isEmpty {
                Text(t("ui.noEvent"))
            } else {
                HStack(spacing: 8) {
                    Text(t("ui.room")).foregroundStyle(TB.txt2)
                    Text(bridge.room).font(TB.mono(15))
                }
            }
        }
        .help(t("ui.eventHelp"))
    }
}

// MARK: Actividad

struct ActivityBar: View {
    /// Cuántas líneas del registro entran (una en la ventana angosta).
    var entries = 2
    private var bridge: Bridge { .shared }
    var body: some View {
        HStack(spacing: 10) {
            ForEach(bridge.log.suffix(entries).reversed()) { l in
                Text(clockFormatter.string(from: l.date)).monospacedDigit().foregroundStyle(TB.txt2)
                Text(logText(l)).lineLimit(1).foregroundStyle(color(l.type)).padding(.trailing, 18)
            }
            Spacer(minLength: 0)
            Button(t("ui.logButton", ["n": bridge.log.count])) { bridge.showLog = true }
                .controlSize(.small)
        }
        .font(.system(size: 14))
        .padding(.leading, 20)
        .padding(.trailing, 14)
        .frame(height: 38)
        .background(Color(hex: 0x1A1A1A))
        .overlay(alignment: .top) { Rectangle().fill(TB.s2).frame(height: 1) }
    }

    func color(_ type: String) -> Color {
        switch type {
        case "error": TB.red
        case "warn": TB.yellow
        default: .white
        }
    }
}

struct LogView: View {
    @Environment(\.dismiss) private var dismiss
    private var bridge: Bridge { .shared }
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(t("ui.activityLog")).font(.title2.weight(.bold))
            ScrollViewReader { proxy in
                List(bridge.log) { l in
                    HStack(alignment: .firstTextBaseline, spacing: 10) {
                        Text(clockFormatter.string(from: l.date)).monospacedDigit().foregroundStyle(TB.txt2)
                        Image(systemName: icon(l.type)).foregroundStyle(color(l.type))
                            .accessibilityLabel(l.type)
                        Text(logText(l)).textSelection(.enabled)
                    }
                    .font(.system(size: 13))
                    .id(l.id)
                }
                .onAppear { if let last = bridge.log.last { proxy.scrollTo(last.id, anchor: .bottom) } }
                .onChange(of: bridge.log.count) { if let last = bridge.log.last { proxy.scrollTo(last.id, anchor: .bottom) } }
            }
            HStack {
                Button(t("ui.clearLog")) { bridge.log.removeAll() }
                Spacer()
                Button(t("ui.close")) { dismiss() }.keyboardShortcut(.defaultAction)
            }
        }
        .padding(24)
        .frame(width: 680, height: 520)
    }

    func icon(_ type: String) -> String {
        switch type {
        case "success": "checkmark"
        case "error": "xmark"
        case "warn": "exclamationmark.triangle"
        default: "circle.fill"
        }
    }

    func color(_ type: String) -> Color {
        switch type {
        case "success": TB.green
        case "error": TB.red
        case "warn": TB.yellow
        default: TB.txt3
        }
    }
}

// MARK: Evento

/// «Conecta tu evento»: sala y clave de la switcher (la «SWITCHER API KEY» del evento en
/// tallycomm.com). Se guarda sin tocar la switcher; si hay cámaras encendidas, pasan a la sala nueva.
struct EventSheet: View {
    @Environment(\.dismiss) private var dismiss
    private var bridge: Bridge { .shared }
    @State private var room = ""
    @State private var key = ""
    @State private var url = ""
    @State private var showKey = false
    @State private var advanced = false
    @State private var error: String?
    @State private var saving = false

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(t("ui.eventTitle")).font(.system(size: 22, weight: .bold))
            Text(t("ui.eventText")).font(.system(size: 15)).foregroundStyle(Color(hex: 0xDDDDDD))
                .fixedSize(horizontal: false, vertical: true)
            VStack(alignment: .leading, spacing: 6) {
                Text(t("ui.room")).font(.system(size: 14)).foregroundStyle(TB.txt2)
                TextField(t("ui.roomPlaceholder"), text: $room)
                    .font(TB.mono(17))
                    .textFieldStyle(.roundedBorder)
                    .autocorrectionDisabled()
                Text(t("hint.room")).font(.system(size: 13)).foregroundStyle(TB.txt2)
            }
            VStack(alignment: .leading, spacing: 6) {
                Text(t("ui.switcherKey")).font(.system(size: 14)).foregroundStyle(TB.txt2)
                HStack(spacing: 8) {
                    Group {
                        if showKey { TextField(t("ui.apiKeyPlaceholder"), text: $key) } else { SecureField(t("ui.apiKeyPlaceholder"), text: $key) }
                    }
                    .font(TB.mono(17))
                    .textFieldStyle(.roundedBorder)
                    .autocorrectionDisabled()
                    Button(showKey ? t("ui.hide") : t("ui.show")) { showKey.toggle() }
                }
                Text(t("ui.apiKeyHint")).font(.system(size: 13)).foregroundStyle(TB.txt2)
            }
            DisclosureGroup(t("ui.advanced"), isExpanded: $advanced) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(t("ui.serverUrl")).font(.system(size: 14)).foregroundStyle(TB.txt2)
                    TextField("https://tallycomm.com", text: $url).textFieldStyle(.roundedBorder).font(TB.mono(14))
                    Text(t("hint.serverUrl")).font(.system(size: 13)).foregroundStyle(TB.txt2)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.top, 6)
            }
            if let error {
                Text(tEngine(error)).font(.system(size: 14, weight: .semibold)).foregroundStyle(TB.orange)
            }
            HStack(spacing: 10) {
                Spacer()
                Button(t("ui.cancel")) { dismiss() }.keyboardShortcut(.cancelAction)
                Button(t("ui.save")) { save() }
                    .tbProminent()
                    .keyboardShortcut(.defaultAction)
                    .disabled(saving || room.trimmingCharacters(in: .whitespaces).isEmpty || key.isEmpty)
            }
        }
        .padding(28)
        .frame(width: 520)
        .onAppear {
            room = bridge.room
            key = bridge.apiKey
            url = bridge.serverURL
        }
    }

    func save() {
        saving = true
        Task {
            error = await bridge.saveEvent(url: url, room: room, key: key)
            saving = false
            if error == nil { dismiss() }
        }
    }
}
