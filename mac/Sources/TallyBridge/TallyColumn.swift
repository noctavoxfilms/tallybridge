// La ruta del tally: sin switcher, buscar en la red o elegir la marca; conectada, la tira de las 8
// cámaras (el lenguaje de la grilla del director de TallyComm) y las entradas con su cámara.

import SwiftUI

struct TallyColumn: View {
    private var bridge: Bridge { .shared }
    @Environment(\.tbCompact) private var compact

    var body: some View {
        VStack(spacing: 0) {
            // En la ventana angosta las franjas y el desplazamiento los pone MainView.
            if compact { content } else {
                stripes
                ScrollView { content }
            }
        }
        .background(TB.bg)
    }

    var content: some View {
        VStack(alignment: .leading, spacing: 18) {
            if bridge.operating { OperatingTally() } else { SetupTally() }
        }
        .padding(.horizontal, compact ? 18 : 24)
        .padding(.vertical, compact ? 16 : 20)
    }

    @ViewBuilder var stripes: some View {
        if bridge.operating && !bridge.connected {
            // Se cortó la switcher: queda la pantalla de operación, a oscuras, con esta franja.
            Stripe(text: lostText) {
                OnOrangeButton(title: t("ui.retryNow")) { bridge.reconnectNow() }
                OnOrangeButton(title: t("ui.searchNetwork")) { bridge.search(only: bridge.brand) }
            }
        } else if bridge.operating, let f = bridge.tallyFailure {
            Stripe(text: t("ui.tallyFailing", ["error": tEngine(f)])) {
                OnOrangeButton(title: t("ui.checkEvent")) { bridge.showEvent = true }
            }
        } else if bridge.operating && !bridge.hasEvent {
            Stripe(text: t("ui.noEventStripe")) {
                OnOrangeButton(title: t("ui.connectEvent")) { bridge.showEvent = true }
            }
        }
        if bridge.searchBlocked || (bridge.probe?.localNetwork ?? false) {
            Stripe(text: t("ui.lnBlocked")) {
                OnOrangeButton(title: t("ui.openSettings")) { NSWorkspace.shared.open(Bridge.localNetworkSettings) }
            }
        }
    }

    var lostText: String {
        let when = bridge.lostAt.map { clockFormatter.string(from: $0) } ?? "—"
        return t("ui.lostStripe", ["name": bridge.deviceLabel, "time": when])
    }
}

// MARK: Conectada

struct OperatingTally: View {
    private var bridge: Bridge { .shared }

    var body: some View {
        header
        CameraStrip(dim: !bridge.connected)
        InputsList()
    }

    var header: some View {
        HStack(spacing: 14) {
            Text("TALLY").font(TB.title(26, .heavy)).tracking(1)
            Spacer()
            if let img = bridge.brand.logo {
                Image(nsImage: img).resizable().scaledToFit().frame(width: 64, height: 22).accessibilityHidden(true)
            }
            VStack(alignment: .leading, spacing: 1) {
                Text(bridge.deviceLabel).font(.system(size: 15, weight: .semibold))
                HStack(spacing: 10) {
                    if bridge.connected {
                        Text(t("ui.connectedShort")).foregroundStyle(.white)
                    } else if bridge.connecting {
                        Text(t("ui.reconnecting")).foregroundStyle(TB.orange).fontWeight(.semibold)
                    } else {
                        Text(t("ui.noAnswer")).foregroundStyle(TB.orange).fontWeight(.semibold)
                    }
                    Text(bridge.target).font(TB.mono(13)).foregroundStyle(TB.txt2)
                }
                .font(.system(size: 13))
            }
            Button(t("ui.disconnect")) { bridge.disconnect() }.controlSize(.small)
        }
    }
}

struct CameraStrip: View {
    var dim = false
    private var bridge: Bridge { .shared }
    @Environment(\.tbCompact) private var compact

    var body: some View {
        HStack(spacing: 1) {
            ForEach(1...bridge.cells, id: \.self) { cam in cell(cam) }
        }
        .background(TB.b1)
        .clipShape(RoundedRectangle(cornerRadius: 3))
        .overlay(RoundedRectangle(cornerRadius: 3).stroke(TB.b1, lineWidth: 1))
        .opacity(dim ? 0.45 : (bridge.flashPgm || bridge.flashPvw ? 0.85 : 1))
        .animation(.easeOut(duration: 0.2), value: bridge.flashPgm || bridge.flashPvw)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(t("ui.stripLabel"))
    }

    func cell(_ cam: Int) -> some View {
        let look = dim ? .free : bridge.look(cam)
        let (bg, num): (Color, Color) = switch look {
        case .pgm: (TB.redBg, TB.red)
        case .pvw: (TB.previewBg, TB.preview)
        case .free: (Color(hex: 0x161616), Color(hex: 0x9A9A9A))
        case .none: (TB.bg, Color(hex: 0x4A4A4A))
        }
        return VStack(spacing: 8) {
            Text("\(cam)").font(TB.title(bridge.cells > 8 ? (compact ? 40 : 58) : (compact ? 60 : 88))).lineLimit(1).foregroundStyle(num).minimumScaleFactor(0.5)
            switch look {
            case .pgm: Light(text: t("ui.onAir"), bg: TB.red, fg: .white, size: 13)
            case .pvw: Light(text: t("ui.preview"), bg: TB.preview, fg: Color(hex: 0x111111), size: 13)
            case .free: Text(t("ui.free")).font(TB.title(13, .bold)).tracking(0.8).foregroundStyle(TB.txt3).frame(height: 25)
            case .none: Text(t("ui.noInput")).font(TB.title(12, .bold)).tracking(bridge.cells > 8 ? 0 : 0.5).foregroundStyle(TB.txt3)
                .lineLimit(1).minimumScaleFactor(0.6).padding(.horizontal, 5).frame(height: 25)      // con doce casillas entra justo
            }
            Text(bridge.sources(of: cam)).font(TB.title(14, .semibold)).foregroundStyle(TB.txt3)
                .lineLimit(1).frame(height: 17)
        }
        .frame(maxWidth: .infinity)
        .frame(height: compact ? 140 : 200)
        .background(bg)
    }
}

struct InputsList: View {
    private var bridge: Bridge { .shared }
    @Environment(\.tbCompact) private var compact

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(bridge.brand == .obs ? t("ui.obsScenes") : t("ui.inputs")).font(.system(size: 16, weight: .semibold))
                Spacer()
                if bridge.brand == .obs && !bridge.scenes.isEmpty {
                    Button(t("ui.autoDetect")) { bridge.autoDetectOBS() }.controlSize(.small)
                }
            }
            Text(bridge.brand.mapHint).font(.system(size: 13)).foregroundStyle(TB.txt2)
                .fixedSize(horizontal: false, vertical: true)
            if bridge.scenes.isEmpty {
                Text(t("ui.waitingSwitcher")).font(.system(size: 14)).foregroundStyle(TB.txt2).padding(.vertical, 12)
            } else if compact {
                // MAPU-03: una sola columna en la ventana angosta, como la 1.5 bajo 900 px.
                column(bridge.scenes, from: 0)
            } else {
                let half = (bridge.scenes.count + 1) / 2
                HStack(alignment: .top, spacing: 32) {
                    column(Array(bridge.scenes.prefix(half)), from: 0)
                    column(Array(bridge.scenes.dropFirst(half)), from: half)
                }
            }
        }
    }

    func column(_ list: [SceneItem], from: Int) -> some View {
        VStack(spacing: 0) {
            ForEach(Array(list.enumerated()), id: \.element.id) { i, s in row(s, index: from + i) }
        }
        .overlay(alignment: .top) { Rectangle().fill(TB.s2).frame(height: 1) }
        .frame(maxWidth: .infinity, alignment: .top)
        .accessibilityElement(children: .contain) // VoiceOver lee una columna entera y después la otra
    }

    func row(_ s: SceneItem, index: Int) -> some View {
        let cam = bridge.mapping[s.key] ?? 0
        let inPgm = bridge.pgmScenes.contains(s.key)
        let inPvw = !inPgm && bridge.pvwScenes.contains(s.key)
        return HStack(spacing: 12) {
            Text("\(index + 1)").font(TB.title(15, .semibold)).foregroundStyle(TB.txt3).frame(width: 26, alignment: .leading)
            Text(s.name).font(.system(size: 15)).lineLimit(1).truncationMode(.tail)
                .frame(maxWidth: .infinity, alignment: .leading)
            if inPgm { Light(text: "PGM", bg: TB.red, fg: .white, size: 11) }
            if inPvw { Light(text: "PVW", bg: TB.preview, fg: Color(hex: 0x111111), size: 11) }
            Picker(t("ui.cameraFor", ["name": s.name]), selection: Binding(
                get: { cam },
                set: { bridge.setMapping(s.key, $0) })) {
                Text(t("ui.noCamera")).tag(0)
                ForEach(1...Bridge.maxCam, id: \.self) { Text("CAM \($0)").tag($0) }
            }
            .labelsHidden()
            .pickerStyle(.menu)
            .frame(width: 118)
        }
        .frame(height: 44)
        .background(inPgm ? TB.redBg : (inPvw ? TB.previewBg : .clear))
        .overlay(alignment: .bottom) { Rectangle().fill(TB.s2).frame(height: 1) }
    }
}

// MARK: Sin switcher

struct SetupTally: View {
    private var bridge: Bridge { .shared }

    var body: some View {
        HStack(spacing: 16) {
            Text("TALLY").font(TB.title(26, .heavy)).tracking(1)
            Spacer()
            Text(bridge.connecting ? t("ui.connecting") : t("ui.noSwitcher")).font(.system(size: 14)).foregroundStyle(TB.txt2)
        }
        if let err = bridge.connectError {
            Text(t("ui.connectFailed", ["error": tEngine(err)]))
                .font(.system(size: 14, weight: .semibold)).foregroundStyle(TB.orange)
                .fixedSize(horizontal: false, vertical: true)
        }
        if let last = bridge.lastSession {
            HStack(spacing: 16) {
                if let img = last.brand.logo {
                    Image(nsImage: img).resizable().scaledToFit().frame(width: 84, height: 24).accessibilityHidden(true)
                }
                VStack(alignment: .leading, spacing: 1) {
                    Text(t("ui.lastSession", ["name": last.brand.name])).font(.system(size: 15, weight: .semibold))
                    Text(bridge.target).font(TB.mono(13)).foregroundStyle(TB.txt2)
                }
                Spacer()
                Button(t("ui.reconnect")) { bridge.reconnectNow() }.tbProminent().disabled(bridge.busy)
            }
            .padding(.vertical, 8)
        }
        found
        VStack(alignment: .leading, spacing: 10) {
            Text(t("ui.pickBrand")).font(.system(size: 16, weight: .semibold))
            BrandGrid()
        }
        Text(t("ui.searchReadOnly")).font(.system(size: 14)).foregroundStyle(TB.txt2)
    }

    @ViewBuilder var found: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 12) {
                Text(t("ui.onThisNetwork")).font(.system(size: 16, weight: .semibold))
                if bridge.searched && !bridge.discovering {
                    Text(t(bridge.found.count == 1 ? "ui.foundOne" : "ui.foundCount", ["n": bridge.found.count])).font(.system(size: 14)).foregroundStyle(TB.txt2)
                }
                Spacer()
                if bridge.discovering {
                    ProgressView().controlSize(.small)
                    Text(t("ui.searching")).font(.system(size: 13)).foregroundStyle(TB.txt2)
                } else {
                    Button(bridge.searched ? t("ui.searchAgain") : t("ui.search")) { bridge.search() }.controlSize(.small)
                }
            }
            if bridge.searched && !bridge.discovering {
                if let e = bridge.searchError {
                    Text(tEngine(e)).font(.system(size: 14)).foregroundStyle(TB.orange)
                } else if bridge.found.isEmpty {
                    Text(emptyText).font(.system(size: 14)).foregroundStyle(TB.txt2)
                } else {
                    VStack(spacing: 0) { ForEach(bridge.found) { FoundRow(f: $0) } }
                        .overlay(alignment: .top) { Rectangle().fill(TB.s2).frame(height: 1) }
                    if !bridge.searchNetworks.isEmpty {
                        Text(t("ui.searchedNets", ["nets": bridge.searchNetworks.joined(separator: ", "),
                                                   "s": String(format: "%.1f", Double(bridge.searchMs) / 1000)]))
                            .font(.system(size: 13)).foregroundStyle(TB.txt3)
                    }
                }
                // DSC-03: el puerto de AVMatrix ocupado también se avisa cuando no se encontró nada.
                if bridge.searchError == nil, bridge.searchNotes.contains("avmatrix-port-busy") {
                    Text(t("discAvmBusy")).font(.system(size: 13)).foregroundStyle(TB.yellow)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    var emptyText: String {
        let nets = bridge.searchNetworks.isEmpty ? "—" : bridge.searchNetworks.joined(separator: ", ")
        if let b = bridge.searchBrand { return t("discNoneBrand", ["name": b.name, "nets": nets]) }
        return t("discNone", ["nets": nets])
    }
}

struct FoundRow: View {
    let f: FoundSwitcher
    private var bridge: Bridge { .shared }

    var body: some View {
        HStack(spacing: 16) {
            if let img = f.brand.logo {
                Image(nsImage: img).resizable().scaledToFit().frame(width: 84, height: 24).accessibilityHidden(true)
            }
            VStack(alignment: .leading, spacing: 1) {
                Text(f.label ?? f.brand.name).font(.system(size: 15, weight: .semibold)).lineLimit(1)
                HStack(spacing: 10) {
                    Text(f.port.map { "\(f.host):\($0)" } ?? f.host).font(TB.mono(13)).foregroundStyle(TB.txt2)
                    if f.host == "127.0.0.1" { Text(t("discThisMac")).foregroundStyle(TB.txt2) }
                    if f.password { Text(t("discPassword")).foregroundStyle(TB.yellow) }
                    if f.otherNet { Text(t("discOtherNet")).foregroundStyle(TB.orange).help(t("discOtherNetTip", ["nets": bridge.searchNetworks.joined(separator: ", ")])) }
                }
                .font(.system(size: 13))
            }
            Spacer()
            // Un equipo de otra red no se puede usar hasta cambiarle la IP (como en la 1.5).
            Button(t("ui.connect")) { use() }.tbProminent().disabled(bridge.busy || f.otherNet)
        }
        .frame(height: 60)
        .overlay(alignment: .bottom) { Rectangle().fill(TB.s2).frame(height: 1) }
    }

    /// Nuevo en la 2.0: conectar en un clic desde la búsqueda (la 1.5 pedía USAR, PROBAR y CONECTAR).
    /// Si pide contraseña (OBS) o hay que elegir cuántas entradas tiene, se abre su hoja.
    func use() {
        if f.password || f.brand.inputsField != nil {
            bridge.prefill = (f.brand, f.host, f.port)
            bridge.setupBrand = f.brand
        } else {
            bridge.connect(f.brand, host: f.host, port: f.port, inputs: nil)
        }
    }
}

struct BrandGrid: View {
    private var bridge: Bridge { .shared }
    private let cols = Array(repeating: GridItem(.flexible(), spacing: 1), count: 4)

    var body: some View {
        LazyVGrid(columns: cols, spacing: 1) {
            ForEach(Brand.allCases) { b in
                Button { bridge.prefill = nil; bridge.setupBrand = b } label: {
                    VStack(spacing: 6) {
                        if let img = b.logo {
                            Image(nsImage: img).resizable().scaledToFit().frame(width: 110, height: 24).accessibilityHidden(true)
                        }
                        VStack(spacing: 1) {
                            Text(b.name).font(.system(size: 14, weight: .semibold))
                            Text(b.models).font(.system(size: 12)).foregroundStyle(TB.txt2).lineLimit(1)
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .frame(height: 84)
                    .background(Color(hex: 0x161616))
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
        .background(TB.s2)
        .clipShape(RoundedRectangle(cornerRadius: 3))
        .overlay(RoundedRectangle(cornerRadius: 3).stroke(TB.s2, lineWidth: 1))
    }
}

// MARK: Una marca

/// La marca elegida a mano: su guía, sus campos, PROBAR y CONECTAR.
struct BrandSheet: View {
    let brand: Brand
    @Environment(\.dismiss) private var dismiss
    @Bindable private var bridge = Bridge.shared
    @State private var host = ""
    @State private var port = ""
    @State private var inputs = 8

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 14) {
                if let img = brand.logo { Image(nsImage: img).resizable().scaledToFit().frame(width: 96, height: 28) }
                Text(brand.name).font(.system(size: 22, weight: .bold))
            }
            guide
            fields
            probeResult
            if let err = bridge.connectError {
                Text(t("ui.connectFailed", ["error": tEngine(err)])).font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(TB.orange).fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 10) {
                Button(bridge.probing ? t("ui.probing") : t("ui.probe")) { bridge.runProbe(brand, host: host, port: Int(port)) }
                    .disabled(bridge.probing || host.trimmingCharacters(in: .whitespaces).isEmpty)
                Spacer()
                Button(t("ui.cancel")) { dismiss() }.keyboardShortcut(.cancelAction)
                Button(bridge.busy ? t("ui.connectingBtn") : t("ui.connect")) {
                    bridge.connect(brand, host: host, port: Int(port), inputs: brand.inputsField == nil ? nil : inputs)
                }
                .tbProminent()
                .keyboardShortcut(.defaultAction)
                .disabled(bridge.busy || host.trimmingCharacters(in: .whitespaces).isEmpty)
            }
        }
        .padding(28)
        .frame(width: 600)
        .onAppear(perform: load)
        .onChange(of: bridge.connected) { if bridge.connected { dismiss() } }
    }

    var guide: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(t(brand.keyPrefix + "Guide")).font(.system(size: 14, weight: .semibold)).foregroundStyle(TB.txt2)
            ForEach(1...brand.guideSteps, id: \.self) { i in
                HStack(alignment: .firstTextBaseline, spacing: 10) {
                    Text("\(i)").font(TB.title(16, .heavy)).foregroundStyle(TB.voice).frame(width: 16)
                    Text(markdown(t(brand.keyPrefix + "Step\(i)"))).font(.system(size: 14))
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(TB.s1, in: RoundedRectangle(cornerRadius: 3))
    }

    var fields: some View {
        Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 12, verticalSpacing: 10) {
            GridRow {
                Text(t("ui.address")).foregroundStyle(TB.txt2)
                HStack(spacing: 6) {
                    TextField("192.168.0.10", text: $host).font(TB.mono(15)).textFieldStyle(.roundedBorder)
                        .autocorrectionDisabled()
                        .onChange(of: host) { bridge.probe = nil } // C-05: el resultado era de otra dirección
                    let past = bridge.history[brand.rawValue] ?? []
                    if !past.isEmpty {
                        Menu {
                            ForEach(past, id: \.self) { h in Button(h) { host = h } }
                        } label: { Image(systemName: "clock.arrow.circlepath") }
                        .menuStyle(.borderlessButton)
                        .fixedSize()
                        .help(t("ui.pastAddresses"))
                    }
                }
            }
            GridRow {
                Color.clear.gridCellUnsizedAxes([.horizontal, .vertical])
                hint(brand.hostHint)
            }
            if brand.portField != nil {
                GridRow {
                    Text(t("ui.port")).foregroundStyle(TB.txt2)
                    TextField("", text: $port).font(TB.mono(15)).textFieldStyle(.roundedBorder).frame(width: 110)
                        .onChange(of: port) { bridge.probe = nil }
                }
                if let h = brand.portHint {
                    GridRow {
                        Color.clear.gridCellUnsizedAxes([.horizontal, .vertical])
                        hint(h)
                    }
                }
            }
            if brand.inputsField != nil {
                GridRow {
                    Text(t("ui.inputCount")).foregroundStyle(TB.txt2)
                    Picker("", selection: $inputs) {
                        ForEach(brand.inputOptions, id: \.self) { Text("\($0)").tag($0) }
                    }
                    .labelsHidden().pickerStyle(.menu).frame(width: 110)
                }
                if let h = brand.inputsHint {
                    GridRow {
                        Color.clear.gridCellUnsizedAxes([.horizontal, .vertical])
                        hint(h)
                    }
                }
            }
            if brand == .obs {
                GridRow {
                    Text(t("ui.password")).foregroundStyle(TB.txt2)
                    VStack(alignment: .leading, spacing: 4) {
                        SecureField("", text: $bridge.obsPassword).textFieldStyle(.roundedBorder)
                        Text(t("ui.passwordHint")).font(.system(size: 12)).foregroundStyle(TB.txt3)
                    }
                }
            }
        }
        .font(.system(size: 14))
    }

    @ViewBuilder var probeResult: some View {
        if let p = bridge.probe {
            if p.ok {
                HStack(spacing: 8) {
                    Image(systemName: "checkmark").foregroundStyle(.white)
                    Text(probeOK(p)).foregroundStyle(.white)
                }
                .font(.system(size: 14, weight: .semibold))
            } else if !p.localNetwork {
                Text(t("ui.probeFailed", ["error": tEngine(p.error ?? "?")]))
                    .font(.system(size: 14, weight: .semibold)).foregroundStyle(TB.orange)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    func hint(_ s: String) -> some View {
        Text(s).font(.system(size: 12)).foregroundStyle(TB.txt2).fixedSize(horizontal: false, vertical: true)
    }

    func probeOK(_ p: ProbeOutcome) -> String {
        let who = p.device ?? brand.name
        return p.sources > 0 ? t("ui.probeOkSources", ["name": who, "n": p.sources]) : t("ui.probeOk", ["name": who])
    }

    func load() {
        bridge.probe = nil
        bridge.connectError = nil
        if let pf = bridge.prefill, pf.brand == brand {
            host = pf.host
            port = pf.port.map(String.init) ?? bridge.port(brand).map(String.init) ?? ""
        } else {
            host = bridge.host(brand)
            port = bridge.port(brand).map(String.init) ?? ""
        }
        inputs = bridge.inputs(brand) ?? brand.inputOptions.first(where: { $0 == 8 }) ?? brand.inputOptions.first ?? 8
        if !brand.inputOptions.contains(inputs) { inputs = brand.inputOptions.first ?? 8 }
    }

    func markdown(_ s: String) -> AttributedString {
        (try? AttributedString(markdown: s, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(s)
    }
}
