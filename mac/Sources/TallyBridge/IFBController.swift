// La ruta IFB para Talent (inventario parte C): Program-Minus de la consola + Cue privado del Director,
// publicados en una sola pista en la sala aislada `<sala>-ifb-return`. Independiente del tally (IFB-01, IFB-02).
//
// Cambios respecto de la 1.5.15, pedidos por el inventario (Anexo D):
// - D-01: si se desenchufa la entrada, se avisa («El Talent no recibe programa») y se reabre sola al volver.
// - D-03: el Cue se conecta solo con la ruta activa (no gasta minutos de LiveKit con el IFB apagado).
// - D-04: el sondeo del lease va de a un pedido por vez.
// - D-05, D-06, D-24: los errores dicen qué pasó, en el idioma de la app.
// - D-16: la entrada se recuerda por su UID; si no está conectada, no se elige otra.
// - D-17: «RECONECTANDO» mientras LiveKit reintenta; el fin del evento se distingue de una caída (D-18).
// - D-19 (Javier, 17 dic 2026): la lista de Talent se pide sola, sin botón: cuando entra uno desconocido
//   y cada 30 s, así que uno quitado del evento deja de oír en ese plazo. Si el pedido falla, va al registro.
// - D-29 (Javier, 17 dic 2026): el programa es opcional; sin entrada, o sin permiso de micrófono, sale el Cue.

import AppKit
import Foundation
import IFBDSP
import LiveKit
import Observation

/// Una forma de tomar audio de una entrada: el dispositivo y, si tiene varios canales, el par.
struct InputOption: Identifiable, Hashable {
    let choice: InputChoice
    let title: String
    let subtitle: String
    var id: String { "\(choice.uid)#\(choice.firstChannel)" }
}

@MainActor @Observable
final class IFBController {
    static let shared = IFBController()

    /// `reconnecting`: LiveKit reconecta la misma sala. `retrying`: la sala se cayó (o nunca conectó) y
    /// TallyBridge vuelve a iniciar cada 5 s mientras el operador no detenga el IFB (D-17).
    enum Phase: Equatable { case off, authorizing, connecting, opening, publishing, reconnecting, retrying }
    enum Problem: Equatable {
        case inputLost(Date)          // la ruta sigue; el Talent oye silencio y el Cue
        case connectionLost(Date?)    // se cayó la sala (a esa hora) o no se pudo conectar; se reintenta
        case eventEnded               // TallyComm borró la sala al terminar el evento
        case failed(String)           // no pudo iniciar
        case micDenied                // sin permiso de micrófono: la ruta sigue, el Talent oye solo el Cue
    }
    /// IFBST-28 a IFBST-30 y CUE-06: conectando a la sala del Cue, sondeo fallido, en espera, Director
    /// eligido pero su pista todavía no llega, conectado, hablando.
    enum CueStatus: Equatable {
        case off, connecting, unavailable, paused, standby, directorConnecting(String), connected(String), speaking(String)
    }

    private(set) var phase: Phase = .off
    private(set) var problem: Problem?
    private(set) var options: [InputOption] = []
    private(set) var choice: InputChoice?
    private(set) var levels = IFBLevels()
    private(set) var input = InputMeter()
    /// Picos sostenidos 1,5 s para la marca blanca de los medidores.
    struct Peaks { var program: Float = -120, cue: Float = -120, input: Float = -120 }
    private(set) var peaks = Peaks()
    @ObservationIgnored private var peakAt: [Date] = [.distantPast, .distantPast, .distantPast]
    private(set) var listeners: [String] = []
    private(set) var cueStatus: CueStatus = .off
    private(set) var waitingForEvent = false
    private(set) var listening = false
    var showInputs = false
    var showGuide = false
    var autoStart: Bool {
        didSet {
            UserDefaults.standard.set(autoStart, forKey: "ifbAutoStart")
            if autoStart { scheduleRetry(now: true) } else if !wantOn { autoTask?.cancel(); waitingForEvent = false }
        }
    }

    var running: Bool { phase != .off }
    var publishing: Bool { phase == .publishing || phase == .reconnecting }

    // Audio
    @ObservationIgnored private var graph: IFBAudioGraph?
    @ObservationIgnored private var capture: AudioCapture?
    /// Cuántas vistas muestran el medidor (la ventana y, al cambiar de idioma, la vista nueva antes de
    /// que se vaya la vieja): un contador, para que el orden de onAppear/onDisappear no importe.
    @ObservationIgnored private var meterViewers = 0
    private var meterVisible: Bool { meterViewers > 0 }
    /// La entrada se abre si el medidor está a la vista o si la ruta está encendida (aunque la ventana esté
    /// cerrada: arranque solo, reintentos).
    private var needsCapture: Bool { meterVisible || phase != .off }
    @ObservationIgnored private var levelTimer: Timer?
    @ObservationIgnored private var deviceWatcher: AudioDeviceWatcher?
    @ObservationIgnored private var monitorOut: MonitorOutput?

    // Retorno
    @ObservationIgnored private var room: Room?
    @ObservationIgnored private var roomEvents: RoomEvents?
    @ObservationIgnored private var publication: LocalTrackPublication?
    @ObservationIgnored private var allowed: Set<String> = []
    @ObservationIgnored private var stopping = false
    @ObservationIgnored private var lastTalentRefresh = Date.distantPast
    /// D-19 (Javier, 17 dic 2026): la lista de Talent se vuelve a pedir sola cada 30 s, sin botón.
    @ObservationIgnored private var talentTask: Task<Void, Never>?
    @ObservationIgnored private var talentRefreshFailed = false
    @ObservationIgnored private var cueUnavailableLogged = false
    @ObservationIgnored private var activity: NSObjectProtocol?
    @ObservationIgnored private var autoTask: Task<Void, Never>?
    @ObservationIgnored private var generation = 0
    /// El operador quiere el IFB encendido (lo inició él o el arranque solo): si se corta, se reintenta.
    @ObservationIgnored private var wantOn = false
    /// El primer fallo de una serie de reintentos va al registro; los siguientes no, para no llenarlo.
    @ObservationIgnored private var retryLogged = false

    // Cue
    @ObservationIgnored private var cue: CueLink?

    private init() {
        autoStart = UserDefaults.standard.bool(forKey: "ifbAutoStart")
        if let d = UserDefaults.standard.data(forKey: "ifbInput"), let c = try? JSONDecoder().decode(InputChoice.self, from: d) {
            choice = c
        }
        refreshInputs()
        deviceWatcher = AudioDeviceWatcher { [weak self] in self?.devicesChanged() }
        if autoStart { scheduleRetry(now: false) }
    }

    // MARK: - Entradas (IFB-09 a IFB-17)

    func refreshInputs() {
        var out: [InputOption] = []
        for d in CoreAudioQuery.inputs() {
            let kind = d.looksLikeSwitcher ? t("ui.ifbSwitcherUsb")
                : d.isVirtual ? t("ui.ifbVirtual")
                : d.isPersonalMic ? t("ui.ifbBuiltInMic") : ""
            if d.channels <= 2 {
                let c = InputChoice(uid: d.uid, name: d.name, firstChannel: 1, stereo: d.channels == 2)
                out.append(InputOption(choice: c, title: d.name, subtitle: kind))
            } else {
                // Interfaces de varios canales: de a pares (Entrada 1-2, 3-4…); si sobra uno, solo.
                var ch = 1
                while ch <= d.channels {
                    let pair = ch + 1 <= d.channels
                    let c = InputChoice(uid: d.uid, name: d.name, firstChannel: ch, stereo: pair)
                    let sub = pair ? t("ui.ifbChannelPair", ["a": ch, "b": ch + 1]) : t("ui.ifbChannelOne", ["a": ch])
                    out.append(InputOption(choice: c, title: d.name, subtitle: sub))
                    ch += 2
                }
            }
        }
        options = out
    }

    var currentOption: InputOption? {
        guard let c = choice else { return nil }
        return options.first { $0.choice.uid == c.uid && $0.choice.firstChannel == c.firstChannel }
    }

    /// La entrada elegida ya no está conectada (se recuerda por UID, D-16).
    var choiceMissing: Bool { choice != nil && currentOption == nil }

    /// Sin audio de programa: el retorno lleva solo el Cue del Director (Javier, 17 dic 2026: el programa
    /// es opcional, depende del uso). Con la ruta activa, el programa sale de la mezcla al instante.
    func clearInput() {
        choice = nil
        UserDefaults.standard.removeObject(forKey: "ifbInput")
        showInputs = false
        if case .failed = problem { problem = nil }
        if case .inputLost = problem { problem = nil }
        if case .micDenied = problem { problem = nil }
        stopCapture()
        graph?.program.reset()
    }

    func select(_ c: InputChoice) {
        choice = c
        if let d = try? JSONEncoder().encode(c) { UserDefaults.standard.set(d, forKey: "ifbInput") }
        showInputs = false
        if case .failed = problem { problem = nil }
        if case .inputLost = problem { problem = nil }
        restartCapture()
    }

    private func devicesChanged() {
        refreshInputs()
        // D-01: si volvió la entrada perdida, se reabre sola.
        if case .inputLost = problem, currentOption != nil {
            Bridge.shared.addLocal("logIfbInputBack", ["input": choice?.name ?? ""], "success")
            problem = nil
            restartCapture()
        } else if capture == nil, needsCapture {
            restartCapture()
        }
    }

    /// La columna del IFB está a la vista: el medidor de programa se mueve aunque el IFB esté apagado.
    func setMeterVisible(_ v: Bool) {
        meterViewers = max(0, meterViewers + (v ? 1 : -1))
        // Con la ruta al aire la entrada ya está abierta: no se reabre (cortaría el programa un instante).
        if meterVisible { if capture == nil { restartCapture() } } else if !needsCapture { stopCapture() }
        updateTimer()
    }

    private func restartCapture() {
        stopCapture()
        guard let c = choice, currentOption != nil, needsCapture else { return }
        guard AudioCapture.permission == .authorized else {
            if AudioCapture.permission == .notDetermined && needsCapture {
                Task { if await AudioCapture.ensurePermission() { self.restartCapture() } }
            }
            return
        }
        let cap = AudioCapture(choice: c)
        if let g = graph { cap.onAudio = { p, n, r in g.feed(p, n, r) } }
        cap.onLost = { [weak self] in self?.inputLost() }
        do {
            try cap.start()
            capture = cap
        } catch let e as CaptureError {
            if publishing { inputLost() } else if meterVisible { Bridge.shared.addLocal("ifbErrInput", ["detail": e.detail], "error") }
        } catch {}
    }

    private func stopCapture() {
        capture?.stop()
        capture = nil
        input = InputMeter()
    }

    private func inputLost() {
        stopCapture()
        refreshInputs()
        graph?.program.reset()
        guard publishing else { return }
        if case .inputLost = problem { return }
        problem = .inputLost(Date())
        Bridge.shared.addLocal("logIfbInputLost", ["input": choice?.name ?? ""], "warn")
    }

    func retryInput() {
        if case .micDenied = problem {
            guard AudioCapture.permission == .authorized else { NSWorkspace.shared.open(IFBColumn.micSettings); return }
            problem = nil
            restartCapture()
            return
        }
        refreshInputs()
        if case .inputLost = problem, currentOption == nil { showInputs = true; return }
        if case .inputLost = problem { problem = nil }
        restartCapture()
    }

    // MARK: - Medidores

    private func updateTimer() {
        let want = meterVisible || publishing
        if want, levelTimer == nil {
            levelTimer = Timer.scheduledTimer(withTimeInterval: 1.0 / 30, repeats: true) { [weak self] _ in
                MainActor.assumeIsolated { self?.readLevels() }
            }
        } else if !want {
            levelTimer?.invalidate(); levelTimer = nil
        }
    }

    private func readLevels() {
        if let c = capture { input = c.takeMeter() } else { input = InputMeter() }
        if let g = graph, publishing { levels = g.mixer.takeLevels() } else { levels = IFBLevels() }
        var pk = peaks
        hold(&pk.program, 0, levels.programPeakDb)
        hold(&pk.cue, 1, levels.cuePeakDb)
        hold(&pk.input, 2, input.peakDb)
        if pk.program != peaks.program || pk.cue != peaks.cue || pk.input != peaks.input { peaks = pk }
        sendLevels()
        updateCueStatus()
    }

    // Al Talent le llega una sola mezcla, y de ahí no se puede separar el programa de la voz del Director. Mientras el
    // Director habla, la app le muestra los dos niveles por separado (Javier, 31 dic 2026) con lo que mide esta mezcla:
    // tres bytes, 15 veces por segundo, solo en ese rato. Versión, pico del programa (ya bajado) y pico de la voz, en dB
    // por debajo de 0. Quien no conoce el tema `ifb-levels` lo ignora.
    @ObservationIgnored private var levelTick = false
    @ObservationIgnored private var levelMax: (program: Float, cue: Float) = (-127, -127)

    private func sendLevels() {
        guard publishing, cue?.mixed == true, let r = room else { levelTick = false; levelMax = (-127, -127); return }
        levelMax = (max(levelMax.program, levels.programPeakDb), max(levelMax.cue, levels.cuePeakDb))
        levelTick.toggle()
        guard !levelTick else { return }
        let byte = { (db: Float) in UInt8(min(127, max(0, -db.rounded()))) }
        let data = Data([1, byte(levelMax.program), byte(levelMax.cue)])
        levelMax = (-127, -127)
        Task { try? await r.localParticipant.publish(data: data, options: DataPublishOptions(topic: "ifb-levels", reliable: false)) }
    }

    private func hold(_ v: inout Float, _ i: Int, _ new: Float) {
        let now = Date()
        if new >= v || now.timeIntervalSince(peakAt[i]) > 1.5 { v = new; peakAt[i] = now }
    }

    // MARK: - Iniciar (IFB-20 a IFB-29)

    func start(auto: Bool = false) {
        guard phase == .off || phase == .retrying else { return }
        // El programa es opcional: sin entrada, el retorno lleva solo el Cue del Director.
        let c = choice
        guard Bridge.shared.hasEvent else { problem = .failed(t("ui.ifbNeedEvent")); return }
        generation += 1
        let gen = generation
        if !auto { wantOn = true; retryLogged = false }
        if phase != .retrying { problem = nil; phase = .authorizing }
        Task { await run(c, gen: gen, auto: auto) }
    }

    /// Los pasos del arranque se muestran solo la primera vez; al reintentar queda «RECONECTANDO».
    private func step(_ p: Phase) { if phase != .retrying { phase = p } }

    /// Un fallo que se arregla solo (red, servidor, evento sin empezar): reintenta en 5 s si el operador
    /// quiere el IFB encendido o marcó el arranque solo; si no, queda como error.
    private func retryLater(_ msg: String, _ gen: Int, waiting: Bool = false) {
        guard gen == generation else { return }
        guard wantOn || autoStart else { return fail(msg, gen) }
        if !retryLogged && !waiting { Bridge.shared.addLocal("logIfbFailed", ["detail": msg], "warn"); retryLogged = true }
        // Solo el arranque solo (sin que nadie lo haya encendido): queda apagado, esperando.
        phase = wantOn ? .retrying : .off
        waitingForEvent = waiting
        if waiting {
            if case .connectionLost = problem { problem = nil }
        } else if case .connectionLost = problem {
        } else {
            problem = .connectionLost(nil)
        }
        Task {
            await release(keep: true)
            guard gen == generation else { return }
            scheduleRetry(now: false)
        }
    }

    private func run(_ c: InputChoice?, gen: Int, auto: Bool) async {
        // El permiso de micrófono solo hace falta para leer una entrada de programa. Sin él, el IFB sale
        // igual con el Cue (D-29) y una franja lo explica.
        var micDenied = false
        if c != nil, !(await AudioCapture.ensurePermission()) { micDenied = true }
        guard gen == generation else { return }

        // 1. Token del retorno (TOK-04 a TOK-06).
        guard let grant = await grantReturn(refresh: false), gen == generation else { return }
        if !grant.ok {
            if grant.key == "ifbErrNotStarted" && (auto || wantOn) { return retryLater(grant.message, gen, waiting: true) }
            if ["ifbErrTimeout", "ifbErrNetwork", "ifbErrServer", "ifbErrRateLimited", "ifbErrBadResponse"].contains(grant.key) {
                return retryLater(grant.message, gen)
            }
            return fail(grant.message, gen)
        }
        waitingForEvent = false
        allowed = Set(grant.talent)

        // 2. Audio: LiveKit sin dispositivos (render manual) y nuestro nodo.
        let g = graph ?? IFBAudioGraph()
        graph = g
        do {
            try AudioManager.shared.setManualRenderingMode(true)
            AudioManager.shared.set(engineObservers: [g])
        } catch { return fail(t("ifbErrLiveKit", ["detail": error.localizedDescription]), gen) }

        // 3. Sala del retorno (IFB-23, IFB-24).
        step(.connecting)
        let events = RoomEvents()
        let r = Room(delegate: events)
        roomEvents = events
        room = r
        wire(events, gen: gen)
        do {
            try await r.connect(url: grant.url, token: grant.token,
                                connectOptions: IFBNames.connectOptions,
                                roomOptions: RoomOptions(defaultAudioCaptureOptions: .noProcessing, adaptiveStream: false, dynacast: false))
        } catch {
            return retryLater(t("ifbErrLiveKit", ["detail": error.localizedDescription]), gen)
        }
        guard gen == generation else { return }
        await applyPermissions()
        guard gen == generation else { return }

        // 4. La entrada (IFB-25).
        step(.opening)
        g.program.reset()
        restartCapture()

        // 5. Publicar (IFB-27, IFB-28): Opus 48 kbps, mono, con RED como la 1.5. Sin DTX (D-13, Javier
        // 18 dic 2026): con DTX Opus deja de mandar sonido en los pasajes muy suaves del programa (música
        // baja, aplausos lejanos) y el Talent oye ruido de confort.
        do {
            let track = await LocalAudioTrack.createTrack(name: grant.trackName, options: .noProcessing)
            publication = try await r.localParticipant.publish(
                audioTrack: track,
                options: AudioPublishOptions(name: grant.trackName, encoding: AudioEncoding(maxBitrate: 48000), dtx: false, red: true))
        } catch {
            return retryLater(t("ifbErrLiveKit", ["detail": error.localizedDescription]), gen)
        }
        guard gen == generation else { return }
        let wasRetrying = phase == .retrying
        phase = .publishing
        problem = nil
        wantOn = true
        retryLogged = false
        if wasRetrying { Bridge.shared.addLocal("logIfbReconnected", [:], "success") }
        activity = ProcessInfo.processInfo.beginActivity(options: [.userInitiated, .latencyCritical], reason: "IFB para Talent")
        updateTimer()
        updateListeners()
        startTalentRefresh(gen: gen)
        if let c, micDenied {
            problem = .micDenied
            Bridge.shared.addLocal("logIfbMicDenied", ["input": c.name], "warn")
        } else if let c {
            Bridge.shared.addLocal("logIfbStarted", ["input": c.name], "success")
            // La entrada elegida no abrió (desenchufada o con error): el Cue sigue llegando, y la entrada
            // se reabre sola cuando vuelva (D-01).
            if capture == nil {
                problem = .inputLost(Date())
                Bridge.shared.addLocal("logIfbInputLost", ["input": c.name], "warn")
            }
        } else {
            Bridge.shared.addLocal("logIfbStartedCueOnly", [:], "success")
        }

        // 6. El Cue del Director (D-03: solo con la ruta activa).
        let link = CueLink(mixer: g.mixer)
        cue = link
        link.start()
    }

    private struct Grant {
        var ok = false, token = "", url = "", trackName = "", talent: [String] = []
        var key = "", message = ""
    }

    private func grantReturn(refresh: Bool) async -> Grant? {
        let raw = try? await Engine.shared.call("ifbReturnGrant", ["refresh": refresh])
        guard let d = raw as? [String: Any] else { return Grant(message: t("ifbErrBadResponse")) }
        var g = Grant()
        g.ok = d["ok"] as? Bool ?? false
        g.token = d["token"] as? String ?? ""
        g.url = d["livekitUrl"] as? String ?? ""
        g.trackName = d["trackName"] as? String ?? IFBNames.returnTrack
        g.talent = d["talent"] as? [String] ?? []
        g.key = d["key"] as? String ?? ""
        g.message = g.key.isEmpty ? "" : t(g.key, (d["params"] as? [String: Any] ?? [:]).merging(["detail": d["detail"] ?? ""]) { a, _ in a })
        return g
    }

    /// Un error que necesita a una persona (clave, cuenta, permiso, entrada): deja de insistir.
    private func fail(_ msg: String, _ gen: Int) {
        guard gen == generation else { return }
        wantOn = false
        waitingForEvent = false
        Bridge.shared.addLocal("logIfbFailed", ["detail": msg], "error")
        Task { await release() }
        problem = .failed(msg)
    }

    // MARK: - Reintentos y arranque solo («Encender el IFB apenas empiece el evento»)

    private func scheduleRetry(now: Bool) {
        autoTask?.cancel()
        guard autoStart || wantOn else { waitingForEvent = false; return }
        autoTask = Task { [weak self] in
            if !now { try? await Task.sleep(for: .seconds(5)) }
            guard !Task.isCancelled, let self, self.autoStart || self.wantOn else { return }
            guard self.phase == .off || self.phase == .retrying else { return }
            if case .failed = self.problem { return } // un error de verdad (clave, cuenta): no insistir
            self.start(auto: true)
        }
    }

    /// «Reintentar ahora» en la franja.
    func retryNow() {
        if phase == .retrying { scheduleRetry(now: true) } else { start() }
    }

    // MARK: - Detener (IFB-34, IFB-35)

    func stop() {
        guard phase != .off else { return }
        generation += 1
        autoTask?.cancel()
        wantOn = false
        waitingForEvent = false
        switch problem {
        case .connectionLost, .inputLost, .micDenied: problem = nil
        default: break
        }
        Task {
            await release()
            Bridge.shared.addLocal("logIfbStopped", [:], "info")
        }
    }

    /// Liberación ordenada: primero todo marcado como apagado, después la sala y la entrada.
    /// `keep`: no tocar la fase (al reintentar ya quedó en `retrying`).
    private func release(keep: Bool = false) async {
        stopping = true
        if !keep { phase = .off }
        setListening(false)
        talentTask?.cancel(); talentTask = nil
        let r = room, link = cue
        room = nil; roomEvents = nil; publication = nil; cue = nil; allowed = []
        listeners = []
        link?.stop()
        graph?.mixer.setCueConnected(false)
        if let r { await r.disconnect() }
        if let a = activity { ProcessInfo.processInfo.endActivity(a); activity = nil }
        stopCapture()
        if meterVisible { restartCapture() }
        cueStatus = .off
        updateTimer()
        stopping = false
    }

    /// Al salir de la app (IFB-38, C-16): despublicar y desconectar antes de terminar.
    func shutdown() async {
        generation += 1
        autoTask?.cancel()
        wantOn = false
        await release()
    }

    // MARK: - La sala del retorno

    private func wire(_ ev: RoomEvents, gen: Int) {
        ev.onState = { [weak self] state, old in
            guard let self, gen == self.generation, self.room != nil else { return }
            if state == .reconnecting, self.phase == .publishing {
                self.phase = .reconnecting
                Bridge.shared.addLocal("logIfbReconnecting", [:], "warn")
            } else if state == .connected, self.phase == .reconnecting {
                self.phase = .publishing
                Bridge.shared.addLocal("logIfbReconnected", [:], "success")
                // Si el evento terminó durante el corte, se nota acá y no en el próximo repaso.
                Task { await self.refreshTalent() }
            }
        }
        ev.onDisconnect = { [weak self] err in
            guard let self, gen == self.generation, !self.stopping, self.room != nil else { return }
            if err?.type == .roomDeleted { return self.eventEnded() }
            self.generation += 1
            // Una sola línea con el motivo: antes salía además «El IFB no pudo iniciar», que confundía (ya estaba al aire).
            if let e = err {
                Bridge.shared.addLocal("logIfbLostDetail", ["detail": e.localizedDescription], "error")
            } else {
                Bridge.shared.addLocal("logIfbLost", [:], "error")
            }
            let gen2 = self.generation
            self.problem = .connectionLost(Date())
            self.phase = .retrying
            self.retryLogged = true
            Task {
                await self.release(keep: true)
                guard gen2 == self.generation else { return }
                self.scheduleRetry(now: false)
            }
        }
        ev.onParticipants = { [weak self] in
            guard let self, gen == self.generation else { return }
            Task { await self.participantsChanged() }
        }
    }

    /// El evento terminó: no insistir; con el arranque solo, esperar el próximo.
    private func eventEnded() {
        generation += 1
        let gen = generation
        Bridge.shared.addLocal("ui.ifbEventEndedStripe", [:], "info")
        wantOn = false
        problem = .eventEnded
        waitingForEvent = autoStart
        Task {
            await self.release(keep: false)
            guard gen == self.generation else { return }
            self.scheduleRetry(now: false)
        }
    }

    /// IFB-24 y D-19: solo los Talent autorizados pueden suscribirse. LiveKit pide el SID de cada uno, así
    /// que la lista se vuelve a mandar cada vez que entra alguien.
    private func applyPermissions() async {
        guard let r = room else { return }
        let sids = r.remoteParticipants.values.compactMap { p -> String? in
            guard let id = p.identity?.stringValue, allowed.contains(id) else { return nil }
            return p.sid?.stringValue
        }
        let perms = sids.map { ParticipantTrackPermission(participantSid: $0, allTracksAllowed: true) }
        try? await r.localParticipant.setTrackSubscriptionPermissions(allParticipantsAllowed: false, trackPermissions: perms)
    }

    private func participantsChanged() async {
        guard let r = room else { return }
        // Entró alguien que parece Talent y no está en la lista: puede que lo hayan agregado después de iniciar.
        let unknown = r.remoteParticipants.values.contains { p in
            guard let id = p.identity?.stringValue else { return false }
            return id.hasSuffix(IFBNames.talentSuffix) && !allowed.contains(id)
        }
        if unknown, Date().timeIntervalSince(lastTalentRefresh) > 10 {
            await refreshTalent()
        } else {
            await applyPermissions()
            updateListeners()
        }
    }

    /// D-19: cada 30 s mientras la ruta está al aire. Un Talent quitado del evento deja de oír en ese plazo
    /// (LiveKit le retira el permiso); uno agregado puede oír sin esperar.
    private func startTalentRefresh(gen: Int) {
        talentTask?.cancel()
        talentRefreshFailed = false
        talentTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(30))
                guard let self, !Task.isCancelled, gen == self.generation, self.publishing else { return }
                await self.refreshTalent()
            }
        }
    }

    private func refreshTalent() async {
        lastTalentRefresh = Date()
        let gen = generation
        guard var g = await grantReturn(refresh: true), gen == generation, room != nil else { return }
        // El evento terminó y la sala sigue abierta: TallyComm la borra, pero si LiveKit estaba reconectando la vuelve a
        // crear y nadie avisa (visto en el CI de Windows el 22 dic 2026). Se pregunta tres veces más antes de apagar:
        // recién reiniciado, TallyComm contesta lo mismo unos segundos aunque el evento siga.
        var asked = 0
        while !g.ok, g.key == "ifbErrNotStarted" {
            if asked == 3 { return eventEnded() }
            asked += 1
            try? await Task.sleep(for: .seconds(5))
            guard !Task.isCancelled, gen == generation, room != nil,
                  let again = await grantReturn(refresh: true), gen == generation, room != nil else { return }
            g = again
        }
        if g.ok {
            allowed = Set(g.talent)
            if talentRefreshFailed { talentRefreshFailed = false; Bridge.shared.addLocal("logIfbTalentRefreshOk", [:], "success") }
        } else if !talentRefreshFailed {
            // IFBST-17: la falla se ve en el registro (una vez por serie, para no llenarlo).
            talentRefreshFailed = true
            Bridge.shared.addLocal("logIfbTalentRefreshFail", ["detail": g.message], "warn")
        }
        await applyPermissions()
        updateListeners()
    }

    private func updateListeners() {
        guard let r = room else { listeners = []; return }
        let before = Set(listeners)
        listeners = r.remoteParticipants.values.compactMap { p -> String? in
            guard let id = p.identity?.stringValue, allowed.contains(id) else { return nil }
            return IFBNames.display(id, suffix: IFBNames.talentSuffix)
        }.sorted()
        let now = Set(listeners)
        for n in now.subtracting(before) { Bridge.shared.addLocal("logIfbTalentJoined", ["name": n], "info") }
        for n in before.subtracting(now) { Bridge.shared.addLocal("logIfbTalentLeft", ["name": n], "info") }
    }

    // MARK: - Cue

    private func updateCueStatus() {
        guard publishing, let link = cue else { cueStatus = .off; return }
        let new: CueStatus
        if let err = link.leaseError { new = .unavailable; logCueUnavailable(err) }
        else if !link.connected { new = .connecting }
        else if link.eventPaused { new = .paused }
        else if let d = link.director {
            let name = IFBNames.display(d, suffix: IFBNames.directorSuffix)
            new = link.mixed ? (levels.cueVoice ? .speaking(name) : .connected(name)) : .directorConnecting(name)
        } else { new = .standby }
        if link.leaseError == nil, cueUnavailableLogged {
            cueUnavailableLogged = false
            Bridge.shared.addLocal("logIfbCueBack", [:], "success")
        }
        if new != cueStatus {
            // D-18: la pausa y la vuelta quedan en el registro (el programa nunca se corta).
            if new == .paused { Bridge.shared.addLocal("logIfbEventPaused", [:], "warn") }
            else if cueStatus == .paused, link.connected { Bridge.shared.addLocal("logIfbEventResumed", [:], "success") }
            if case .directorConnecting(let n) = new, cueStatus == .standby {
                Bridge.shared.addLocal("logIfbCueDirector", ["name": n], "info")
            } else if case .connected(let n) = new, cueStatus == .standby {
                Bridge.shared.addLocal("logIfbCueDirector", ["name": n], "info")
            }
            cueStatus = new
        }
    }

    /// CUE-06: el sondeo del lease falló; una vez por serie en el registro.
    private func logCueUnavailable(_ detail: String) {
        guard !cueUnavailableLogged else { return }
        cueUnavailableLogged = true
        Bridge.shared.addLocal("logIfbCueUnavailable", ["detail": detail], "warn")
    }

    // MARK: - Escuchar

    func toggleListening() { setListening(!listening) }

    private func setListening(_ on: Bool) {
        guard on != listening else { return }
        if on {
            guard let g = graph, publishing else { return }
            g.monitor.reset()
            let out = MonitorOutput(ring: g.monitor)
            do { try out.start(); monitorOut = out; g.monitoring = true; listening = true } catch {}
        } else {
            graph?.monitoring = false
            monitorOut?.stop(); monitorOut = nil
            listening = false
        }
    }
}

enum IFBNames {
    /// AnexoB-43: 15 s para la señalización y el enlace, como la 1.5 (el SDK de Swift trae 10 s).
    static var connectOptions: ConnectOptions {
        ConnectOptions(autoSubscribe: false, socketConnectTimeoutInterval: 15, primaryTransportConnectTimeout: 15,
                       publisherTransportConnectTimeout: 15)
    }
    static let returnTrack = "ifb-program-minus"
    static let cueTrack = "ifb-director-cue"
    static let talentSuffix = "-talent-ifb"
    static let directorSuffix = "-director-ifb-cue"

    /// «ana-maria-talent-ifb» → «Ana Maria».
    static func display(_ identity: String, suffix: String) -> String {
        var s = identity
        if s.hasSuffix(suffix) { s.removeLast(suffix.count) }
        return s.split(separator: "-").map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined(separator: " ")
    }
}

/// Los avisos de una sala de LiveKit, en el hilo principal.
final class RoomEvents: NSObject, RoomDelegate, @unchecked Sendable {
    var onState: (@MainActor (ConnectionState, ConnectionState) -> Void)?
    var onDisconnect: (@MainActor (LiveKitError?) -> Void)?
    var onParticipants: (@MainActor () -> Void)?
    var onTracks: (@MainActor () -> Void)?
    var onSubscribed: (@MainActor (RemoteParticipant, RemoteTrackPublication) -> Void)?
    var onUnsubscribed: (@MainActor (RemoteParticipant, RemoteTrackPublication) -> Void)?

    func room(_ room: Room, didUpdateConnectionState connectionState: ConnectionState, from oldConnectionState: ConnectionState) {
        Task { @MainActor in self.onState?(connectionState, oldConnectionState) }
    }

    func room(_ room: Room, didDisconnectWithError error: LiveKitError?) {
        Task { @MainActor in self.onDisconnect?(error) }
    }

    func room(_ room: Room, participantDidConnect participant: RemoteParticipant) {
        Task { @MainActor in self.onParticipants?() }
    }

    func room(_ room: Room, participantDidDisconnect participant: RemoteParticipant) {
        Task { @MainActor in self.onParticipants?() }
    }

    func room(_ room: Room, participant: RemoteParticipant, didPublishTrack publication: RemoteTrackPublication) {
        Task { @MainActor in self.onTracks?() }
    }

    func room(_ room: Room, participant: RemoteParticipant, didUnpublishTrack publication: RemoteTrackPublication) {
        Task { @MainActor in self.onTracks?() }
    }

    func room(_ room: Room, participant: RemoteParticipant, didSubscribeTrack publication: RemoteTrackPublication) {
        Task { @MainActor in self.onSubscribed?(participant, publication) }
    }

    func room(_ room: Room, participant: RemoteParticipant, didUnsubscribeTrack publication: RemoteTrackPublication) {
        Task { @MainActor in self.onUnsubscribed?(participant, publication) }
    }
}
