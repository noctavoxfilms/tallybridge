// La ruta del IFB para Talent, como en el diseño aprobado (17 dic 2026): apagado, publicando, falla de la
// entrada, el menú de entradas y la guía del audio sin la voz del Talent. Los medidores van en dBFS, con la
// misma escala para el programa y el Cue (−60 a 0, zona naranja desde −6).

import AppKit
import IFBDSP
import SwiftUI

struct IFBColumn: View {
    @Bindable private var ifb = IFBController.shared
    @Environment(\.tbCompact) private var compact

    var body: some View {
        VStack(spacing: 0) {
            if compact {
                // Ventana angosta: la franja y el desplazamiento los pone MainView.
                content
            } else {
                stripe
                // Ventana baja: si no entra, la columna se desplaza; si entra, los botones quedan abajo.
                ViewThatFits(in: .vertical) {
                    content
                    ScrollView { content }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: compact ? nil : .infinity, alignment: .topLeading)
        .background(TB.bg)
        .onAppear { ifb.setMeterVisible(true) }
        .onDisappear { ifb.setMeterVisible(false) }
        .sheet(isPresented: $ifb.showGuide) { IFBGuide() }
    }

    // MARK: Franja

    @ViewBuilder var stripe: some View {
        switch ifb.problem {
        case .inputLost:
            IFBStripe(text: t("ui.ifbInputLostStripe")) {
                OnOrangeButton(title: t("ui.ifbPickOther")) { ifb.showInputs = true }
                OnOrangeButton(title: t("ui.retry")) { ifb.retryInput() }
            }
        case .connectionLost(let at):
            IFBStripe(text: at.map { t("ui.ifbLostStripe", ["time": clockFormatter.string(from: $0)]) } ?? t("ui.ifbUnreachableStripe")) {
                OnOrangeButton(title: t("ui.retryNow")) { ifb.retryNow() }
            }
        case .eventEnded:
            IFBStripe(text: t("ui.ifbEventEndedStripe")) { EmptyView() }
        case .micDenied:
            IFBStripe(text: t("ui.ifbMicDeniedStripe")) {
                OnOrangeButton(title: t("ui.openSettings")) { NSWorkspace.shared.open(IFBColumn.micSettings) }
                OnOrangeButton(title: t("ui.retry")) { ifb.retryInput() }
            }
        case .failed(let msg):
            IFBStripe(text: msg) {
                if msg == t("ui.ifbMicDenied") {
                    OnOrangeButton(title: t("ui.openSettings")) { NSWorkspace.shared.open(IFBColumn.micSettings) }
                }
                OnOrangeButton(title: t("ui.retry")) { ifb.start() }
            }
        case nil:
            EmptyView()
        }
    }

    var content: some View {
        VStack(alignment: .leading, spacing: compact ? 16 : 18) {
            header
            if !ifb.running {
                Text(t("ui.ifbIntro")).font(.system(size: 15)).foregroundStyle(Color(hex: 0xDDDDDD))
                    .lineSpacing(3).fixedSize(horizontal: false, vertical: true)
            }
            picker
            meters
            if ifb.publishing { listenersList } else if !ifb.running { offFooter }
            Spacer(minLength: 0)
            buttons
        }
        .padding(.horizontal, compact ? 18 : 24)
        .padding(.vertical, compact ? 16 : 20)
    }

    static let micSettings = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone")!

    // MARK: Cabecera

    var header: some View {
        HStack(spacing: 12) {
            Text("IFB").font(TB.title(26, .heavy)).tracking(1)
            Spacer()
            switch ifb.phase {
            case .off: Text(t("ui.ifbOff")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            case .authorizing: Text(t("ui.ifbStepAuthorizing")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            case .connecting: Text(t("ui.ifbStepConnecting")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            case .opening: Text(t("ui.ifbStepOpening")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            case .publishing: Light(text: t("ui.ifbPublishing"), bg: TB.voice, fg: .black)
            case .reconnecting: Light(text: t("ui.ifbReconnectingBlock"), bg: TB.orange, fg: .black)
            case .retrying:
                if ifb.waitingForEvent {
                    Text(t("ui.ifbWaitingEvent")).font(.system(size: 14)).foregroundStyle(TB.voiceText)
                } else {
                    Light(text: t("ui.ifbReconnectingBlock"), bg: TB.orange, fg: .black)
                }
            }
        }
        .frame(height: 30)
    }

    // MARK: Entrada

    var picker: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(t("ui.ifbProgramAudio")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            Button { ifb.refreshInputs(); ifb.showInputs.toggle() } label: {
                HStack(spacing: 10) {
                    VStack(alignment: .leading, spacing: 1) {
                        Text(ifb.choice?.name ?? t("ui.ifbNoInputChosen")).font(.system(size: 15, weight: .semibold))
                            .foregroundStyle(.white).lineLimit(1)
                        Text(pickerSubtitle.text).font(.system(size: 13)).foregroundStyle(pickerSubtitle.color).lineLimit(1)
                    }
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.down").font(.system(size: 11, weight: .bold)).foregroundStyle(TB.txt2)
                }
                .padding(.horizontal, 12)
                .frame(height: 48)
                .background(TB.s1, in: RoundedRectangle(cornerRadius: 3))
                .overlay(RoundedRectangle(cornerRadius: 3).stroke(pickerAlert ? TB.orange : TB.b1, lineWidth: 1))
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(t("ui.ifbProgramAudio"))
            .accessibilityValue("\(ifb.choice?.name ?? t("ui.ifbNoInputChosen")), \(pickerSubtitle.text)")
            .popover(isPresented: $ifb.showInputs, arrowEdge: .bottom) { InputsPopover() }
        }
    }

    var pickerAlert: Bool {
        if case .inputLost = ifb.problem { return true }
        return ifb.choiceMissing
    }

    var pickerSubtitle: (text: String, color: Color) {
        if case .inputLost(let at) = ifb.problem {
            return (t("ui.ifbDisconnectedAt", ["time": clockFormatter.string(from: at)]), TB.orange)
        }
        if ifb.choiceMissing { return (t("ui.ifbInputGone"), TB.orange) }
        if let o = ifb.currentOption { return (o.subtitle.isEmpty ? " " : o.subtitle, TB.txt2) }
        return (t("ui.ifbChooseInput"), TB.txt2)
    }

    // MARK: Medidores

    var meters: some View {
        VStack(alignment: .leading, spacing: 14) {
            programMeter
            if ifb.publishing { cueMeter }
            MeterScale()
        }
    }

    var inputLost: Bool { if case .inputLost = ifb.problem { return true }; return false }

    var programMeter: some View {
        let live = ifb.publishing
        let db = live ? ifb.levels.programDb : ifb.input.rmsDb
        let peak = live ? ifb.peaks.program : ifb.peaks.input
        let ghost: Float? = live && ifb.levels.ducked ? ifb.levels.programUnduckedDb : nil
        return VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text(t("ui.ifbProgram")).font(.system(size: 15, weight: .semibold))
                Spacer()
                if ifb.choice == nil {
                    Text(t("ui.ifbProgramNotSent")).foregroundStyle(TB.txt2)
                } else if inputLost || (ifb.choiceMissing && !live) {
                    Text(t("ui.ifbNoSignal")).foregroundStyle(TB.orange).fontWeight(.semibold)
                } else {
                    Text(dbText(db))
                    if ghost != nil { Text(t("ui.ifbDucked")).foregroundStyle(TB.voiceText).fontWeight(.semibold) }
                }
            }
            .font(.system(size: 14).monospacedDigit())
            MeterBar(db: inputLost || ifb.choice == nil ? -120 : db, peak: inputLost || ifb.choice == nil ? -120 : peak, ghost: ghost)
                .accessibilityElement()
                .accessibilityLabel(t("ui.ifbProgram"))
                .accessibilityValue(ifb.choice == nil ? t("ui.ifbProgramNotSent") : inputLost ? t("ui.ifbNoSignal") : dbText(db))
        }
    }

    var cueMeter: some View {
        let db = ifb.levels.cueDb
        return VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text(t("ui.ifbCue")).font(.system(size: 15, weight: .semibold))
                Spacer()
                switch ifb.cueStatus {
                case .speaking(let n):
                    Text(t("ui.ifbCueSpeaking", ["name": n])).foregroundStyle(TB.voiceText).fontWeight(.semibold)
                    Text(dbText(db))
                case .connected(let n):
                    Text(t("ui.ifbCueConnected", ["name": n])).foregroundStyle(TB.txt2)
                case .directorConnecting(let n):
                    Text(t("ui.ifbCueDirectorConnecting", ["name": n])).foregroundStyle(TB.txt2)
                case .standby:
                    Text(t("ui.ifbCueStandby")).foregroundStyle(TB.txt2)
                case .paused:
                    Text(t("ui.ifbCuePaused")).foregroundStyle(.white).fontWeight(.semibold)
                case .connecting:
                    Text(t("ui.ifbCueConnecting")).foregroundStyle(TB.txt2)
                case .unavailable:
                    Text(t("ui.ifbCueUnavailable")).foregroundStyle(TB.orange).fontWeight(.semibold)
                case .off:
                    Text(t("ui.ifbCueOff")).foregroundStyle(TB.txt3)
                }
            }
            .font(.system(size: 14).monospacedDigit())
            MeterBar(db: db, peak: ifb.peaks.cue, ghost: nil)
                .accessibilityElement()
                .accessibilityLabel(t("ui.ifbCue"))
                .accessibilityValue(dbText(db))
        }
    }

    func dbText(_ db: Float) -> String {
        if db < -60 { return t("ui.ifbSilent") }
        return "\(Int(db.rounded()))".replacingOccurrences(of: "-", with: "−") + " dBFS"
    }

    // MARK: Abajo

    var listenersList: some View {
        VStack(alignment: .leading, spacing: 8) {
            if ifb.listeners.isEmpty {
                Text(t("ui.ifbNobodyListening")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            } else {
                Text(t("ui.ifbListening", ["n": ifb.listeners.count])).font(.system(size: 14)).foregroundStyle(TB.txt2)
                VStack(spacing: 0) {
                    ForEach(ifb.listeners, id: \.self) { n in
                        Text(n).font(.system(size: 15)).frame(maxWidth: .infinity, minHeight: 36, alignment: .leading)
                            .overlay(alignment: .bottom) { Rectangle().fill(TB.s2).frame(height: 1) }
                    }
                }
                .overlay(alignment: .top) { Rectangle().fill(TB.s2).frame(height: 1) }
            }
        }
    }

    var offFooter: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(t("ui.ifbLiveOnly")).font(.system(size: 14)).foregroundStyle(Color(hex: 0xDDDDDD))
            Toggle(isOn: $ifb.autoStart) { Text(t("ui.ifbAutoStart")).font(.system(size: 15)) }
                .toggleStyle(.checkbox)
            if ifb.waitingForEvent {
                Text(t("ui.ifbWaitingEvent")).font(.system(size: 14)).foregroundStyle(TB.voiceText)
            }
        }
    }

    @ViewBuilder var buttons: some View {
        if ifb.running {
            HStack(spacing: 10) {
                Button { ifb.toggleListening() } label: {
                    Label(ifb.listening ? t("ui.ifbListenStop") : t("ui.ifbListen"), systemImage: "headphones")
                        .font(.system(size: 15, weight: .semibold))
                        .frame(maxWidth: .infinity).frame(height: 42)
                        .background(ifb.listening ? TB.voice.opacity(0.25) : TB.s2, in: RoundedRectangle(cornerRadius: 3))
                        .overlay(RoundedRectangle(cornerRadius: 3).stroke(ifb.listening ? TB.voice : TB.b1, lineWidth: 1))
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(ifb.listening ? t("ui.ifbListenStop") : t("ui.ifbListen"))
                .disabled(!ifb.publishing)
                Button { ifb.stop() } label: {
                    Text(t("ui.ifbStop")).font(.system(size: 15, weight: .semibold)).foregroundStyle(Color(hex: 0xFF6B6B))
                        .frame(maxWidth: .infinity).frame(height: 42)
                        .overlay(RoundedRectangle(cornerRadius: 3).stroke(TB.red.opacity(0.65), lineWidth: 1))
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(t("ui.ifbStop"))
            }
        } else {
            let ready = Bridge.shared.hasEvent
            Button { ifb.start() } label: {
                Text(t("ui.ifbStart")).font(.system(size: 15, weight: .semibold)).frame(maxWidth: .infinity).frame(height: 30)
            }
            .tbProminent()
            .controlSize(.large)
            .accessibilityLabel(t("ui.ifbStart"))
            .accessibilityHint(ready ? "" : t("ui.ifbNeedEvent"))
            .disabled(!ready)
            .help(ready ? "" : t("ui.ifbNeedEvent"))
        }
    }
}

/// La franja del IFB: el texto arriba y los botones abajo (la columna es angosta).
struct IFBStripe<Buttons: View>: View {
    let text: String
    @ViewBuilder var buttons: Buttons

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(text).font(.system(size: 14, weight: .semibold)).foregroundStyle(.black)
                .lineSpacing(2).fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 8) { buttons }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, 12)
        .padding(.horizontal, 24)
        .background(TB.orange)
        .accessibilityElement(children: .contain)
    }
}

/// Barra de nivel: −60 a 0 dBFS en línea recta, zona naranja desde −6, la marca blanca del pico y, con el
/// duck, el nivel que tendría el programa sin bajar (barra clara).
struct MeterBar: View {
    let db: Float
    let peak: Float
    let ghost: Float?

    static func x(_ db: Float) -> CGFloat { CGFloat(max(0, min(1, (db + 60) / 60))) }

    var body: some View {
        GeometryReader { g in
            let w = g.size.width
            ZStack(alignment: .leading) {
                Rectangle().fill(TB.s1)
                Rectangle().fill(TB.orange.opacity(0.28)).frame(width: w * 0.1).offset(x: w * 0.9)
                if let gh = ghost { Rectangle().fill(TB.voice.opacity(0.22)).frame(width: w * Self.x(gh)) }
                Rectangle().fill(TB.voice).frame(width: w * Self.x(db))
                if peak > -60 { Rectangle().fill(.white).frame(width: 2).offset(x: min(w - 2, w * Self.x(peak))) }
            }
        }
        .frame(height: 12)
        .clipShape(RoundedRectangle(cornerRadius: 2))
    }
}

struct MeterScale: View {
    private let marks: [(db: Int, anchor: CGFloat)] = [(-60, 0), (-40, 0.5), (-20, 0.5), (-10, 0.5), (-6, 0.3), (0, 1)]

    var body: some View {
        GeometryReader { g in
            let w = g.size.width
            ZStack(alignment: .topLeading) {
                ForEach(marks, id: \.db) { mark in
                    Text(mark.db == 0 ? "0" : "−\(-mark.db)").font(.system(size: 12).monospacedDigit()).foregroundStyle(TB.txt3).fixedSize()
                        .alignmentGuide(.leading) { d in -(w * MeterBar.x(Float(mark.db))) + d.width * mark.anchor }
                }
            }
        }
        .frame(height: 14)
        .accessibilityHidden(true)
    }
}

/// El menú de «Audio de programa» (diseño «Elegir el audio de programa»).
struct InputsPopover: View {
    private var ifb: IFBController { .shared }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(t("ui.ifbInputsTitle")).font(.system(size: 13)).foregroundStyle(TB.txt2)
                .padding(.horizontal, 14).padding(.vertical, 10)
            Divider()
            if ifb.options.isEmpty {
                Text(t("ui.ifbNoInputs")).font(.system(size: 14)).foregroundStyle(TB.txt2).padding(14)
            }
            ScrollView {
                VStack(spacing: 0) {
                    noProgramRow
                    ForEach(ifb.options) { o in row(o) }
                }
            }
            .frame(maxHeight: 360)
            Button { ifb.showInputs = false; ifb.showGuide = true } label: {
                Text(t("ui.ifbWhereFrom")).font(.system(size: 14, weight: .semibold)).foregroundStyle(TB.voiceText)
                    .frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 14).padding(.vertical, 12)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
        }
        .frame(width: 352)
        .background(TB.s1)
    }

    /// Primera opción: sin audio de programa, solo el Cue del Director.
    var noProgramRow: some View {
        let selected = ifb.choice == nil
        return Button { ifb.clearInput() } label: {
            HStack(spacing: 10) {
                Image(systemName: "checkmark").font(.system(size: 12, weight: .bold)).foregroundStyle(TB.voiceText)
                    .opacity(selected ? 1 : 0).frame(width: 16)
                VStack(alignment: .leading, spacing: 1) {
                    Text(t("ui.ifbNoInputChosen")).font(.system(size: 15, weight: .semibold)).foregroundStyle(.white).lineLimit(1)
                    Text(t("ui.ifbCueOnly")).font(.system(size: 13)).foregroundStyle(TB.txt2).lineLimit(1)
                }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 14)
            .frame(height: 50)
            .overlay(alignment: .bottom) { Rectangle().fill(TB.s2).frame(height: 1) }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(t("ui.ifbNoInputChosen"))
        .accessibilityValue(t("ui.ifbCueOnly"))
        .accessibilityAddTraits(selected ? .isSelected : [])
        // IFBST-36: dentro del menú, los botones no exponían ninguna acción (VoiceOver no podía elegir).
        .accessibilityAction { ifb.clearInput() }
    }

    func row(_ o: InputOption) -> some View {
        let selected = ifb.choice?.uid == o.choice.uid && ifb.choice?.firstChannel == o.choice.firstChannel
        let muted = o.subtitle == t("ui.ifbBuiltInMic")
        return Button { ifb.select(o.choice) } label: {
            HStack(spacing: 10) {
                Image(systemName: "checkmark").font(.system(size: 12, weight: .bold)).foregroundStyle(TB.voiceText)
                    .opacity(selected ? 1 : 0).frame(width: 16)
                VStack(alignment: .leading, spacing: 1) {
                    Text(o.title).font(.system(size: 15, weight: .semibold)).foregroundStyle(muted ? TB.txt3 : .white).lineLimit(1)
                    if !o.subtitle.isEmpty { Text(o.subtitle).font(.system(size: 13)).foregroundStyle(TB.txt2).lineLimit(1) }
                }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 14)
            .frame(height: 50)
            .overlay(alignment: .bottom) { Rectangle().fill(TB.s2).frame(height: 1) }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(o.title)
        .accessibilityValue(o.subtitle)
        .accessibilityAddTraits(selected ? .isSelected : [])
        .accessibilityAction { ifb.select(o.choice) }
    }
}

/// «Audio de programa sin la voz del Talent»: tres caminos, que sirven con cualquier marca de switcher.
struct IFBGuide: View {
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .top, spacing: 16) {
                Text(t("ui.ifbGuideTitle")).font(.system(size: 22, weight: .bold))
                Spacer()
                Button { dismiss() } label: { Image(systemName: "xmark") }
                    .keyboardShortcut(.cancelAction)
                    .accessibilityLabel(t("ui.close"))
            }
            Text(t("ui.ifbGuideIntro")).font(.system(size: 15)).foregroundStyle(Color(hex: 0xDDDDDD)).lineSpacing(4)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 8).padding(.bottom, 14)
            ForEach(1...3, id: \.self) { i in
                HStack(alignment: .firstTextBaseline, spacing: 10) {
                    Text("\(i)").font(TB.title(20, .heavy)).foregroundStyle(TB.txt3).frame(width: 18, alignment: .leading)
                    VStack(alignment: .leading, spacing: 4) {
                        Text(t("ui.ifbGuide\(i)Title")).font(.system(size: 16, weight: .semibold))
                        Text(t("ui.ifbGuide\(i)")).font(.system(size: 14)).foregroundStyle(Color(hex: 0xDDDDDD)).lineSpacing(3)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                .padding(.vertical, 14)
                .overlay(alignment: .top) { Rectangle().fill(TB.b1).frame(height: 1) }
            }
        }
        .padding(.horizontal, 28)
        .padding(.top, 24)
        .padding(.bottom, 12)
        .frame(width: 700)
        .background(TB.s1)
    }
}
