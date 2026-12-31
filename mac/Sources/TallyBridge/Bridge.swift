// Estado de la app, tal como lo manda el motor (eventos status, scenes, log y tally), y las acciones
// de la ventana. Equivale al estado y las rutas que usaba bridge-ui.html en la 1.5.

import AppKit
import Foundation
import Observation

struct SceneItem: Identifiable, Hashable {
    let key: String
    let name: String
    var id: String { key }
}

struct LogLine: Identifiable {
    let id = UUID()
    let msg: String
    let type: String
    let date: Date
    let key: String?
    let params: [String: Any]
}

struct FoundSwitcher: Identifiable, Hashable {
    let brand: Brand
    let host: String
    let port: Int?
    let label: String?
    let password: Bool
    let otherNet: Bool
    var id: String { "\(brand.rawValue)|\(host)|\(port ?? 0)" }
}

/// Resultado de PROBAR.
struct ProbeOutcome {
    let ok: Bool
    let device: String?
    let sources: Int
    let error: String?
    let localNetwork: Bool
}

enum Brand: String, CaseIterable, Identifiable {
    case obs, vmix, atem, tricaster, roland, osee, rgblink, avmatrix
    var id: String { rawValue }

    var name: String {
        switch self {
        case .obs: "OBS Studio"
        case .vmix: "vMix"
        case .atem: "Blackmagic ATEM"
        case .tricaster: "TriCaster"
        case .roland: "Roland"
        case .osee: "Osee GoStream"
        case .rgblink: "RGBlink mini"
        case .avmatrix: "AVMatrix"
        }
    }

    /// Prefijo de las claves de la guía en el catálogo (la 1.5 usa «rgb» para RGBlink).
    var keyPrefix: String { self == .rgblink ? "rgb" : rawValue }
    var guideSteps: Int { [.obs, .tricaster].contains(self) ? 6 : 5 }

    var hostField: String { rawValue + "Host" }
    var portField: String? { [.obs, .vmix, .rgblink, .roland, .tricaster].contains(self) ? rawValue + "Port" : nil }
    var inputsField: String? { [.roland, .tricaster, .avmatrix].contains(self) ? rawValue + "Inputs" : nil }
    var inputOptions: [Int] {
        switch self {
        case .avmatrix: [4, 6, 8, 13]
        case .tricaster: [4, 6, 8, 12, 16]
        case .roland: [4, 6, 8, 12, 20]
        default: []
        }
    }
    var isSoftware: Bool { self == .obs || self == .vmix }

    /// SWU-03: los modelos de cada marca bajo su logo (la 1.5: «Mini / SDI / TV Studio»…).
    var models: String {
        switch self {
        case .obs, .vmix: t("ui.streamingSoftware")
        case .atem: "Mini / SDI / TV Studio"
        case .tricaster: "TC1 / TC2 Elite / Mini"
        case .roland: "V-60HD / V-160HD / VR"
        case .osee: "GoStream Deck / Duet"
        case .rgblink: "mini / mini-pro"
        case .avmatrix: "HVS / PVS / VS / MVS"
        }
    }

    /// SWU-07 a SWU-14 y MAPU-02: las ayudas de la 1.5, por marca. Nil si la marca no tiene esa ayuda.
    var hostHint: String { t("hint.\(rawValue).host") }
    var portHint: String? { [.vmix, .rgblink, .roland, .tricaster].contains(self) ? t("hint.\(rawValue).port") : nil }
    var inputsHint: String? { inputsField == nil ? nil : t("hint.\(rawValue).inputs") }
    var mapHint: String { t("hint.\(rawValue).map") }

    var logo: NSImage? {
        guard let url = Bundle.main.url(forResource: rawValue, withExtension: "png", subdirectory: "brand") else { return nil }
        return NSImage(contentsOf: url)
    }
}

@MainActor
@Observable
final class Bridge {
    static let shared = Bridge()

    // Lo que manda el motor en `status`.
    var connected = false
    var connecting = false
    var reconnecting = false
    var engineError: String?
    var brand: Brand = .obs
    var device: String?
    var obsVersion: String?
    var pgmCams: [Int] = []
    var pvwCams: [Int] = []
    var pgmScenes: [String] = []
    var pvwScenes: [String] = []
    var version = ""
    var config: [String: Any] = [:]
    var history: [String: [String]] = [:]
    var statusLoaded = false

    // `scenes`
    var scenes: [SceneItem] = []
    var mapping: [String: Int] = [:]

    // `log` (hasta 500 líneas; la 1.5 guardaba 200 en la ventana)
    var log: [LogLine] = []
    // `tally`: Nuevo en la 2.0, un envío que falla se ve (en la 1.5 solo quedaba en el registro).
    var tallyFailure: String?
    var flashPgm = false
    var flashPvw = false

    // Lo que hace la ventana
    var probing = false
    var probe: ProbeOutcome?
    var discovering = false
    var searched = false
    var searchBrand: Brand?
    var found: [FoundSwitcher] = []
    var searchNetworks: [String] = []
    var searchMs = 0
    var searchBlocked = false
    var searchNotes: [String] = []
    var searchError: String?
    var busy = false
    var connectError: String?
    var lostAt: Date?
    var showEvent = false
    var showLog = false
    var setupBrand: Brand?
    /// Lo que trae un resultado de la búsqueda para la hoja de su marca.
    var prefill: (brand: Brand, host: String, port: Int?)?
    /// La contraseña de OBS: solo en memoria, como en la 1.5 (nunca va al archivo).
    var obsPassword = ""

    // MARK: Arranque

    private var started = false

    func start(version: String) {
        guard !started else { return }
        started = true
        Engine.shared.open(version: version)
        if let cat = try? Engine.shared.callSync("catalog") { Lang.shared.load(cat) }
        if let st = try? Engine.shared.callSync("status") as? [String: Any] {
            applyStatus(st)
            if let sc = st["scenes"] { applyScenes(["scenes": sc, "mapping": st["mapping"] ?? [:]]) }
        }
        Engine.shared.startEvents { [weak self] type, data in self?.handle(type, data) }
        // Como la 1.5: no conecta solo al abrir; ofrece la última sesión.
        addLocal("ui.started", ["v": version], "info")
    }

    private func handle(_ type: String, _ data: Any) {
        switch type {
        case "status": if let d = data as? [String: Any] { applyStatus(d) }
        case "scenes": if let d = data as? [String: Any] { applyScenes(d) }
        case "log": if let d = data as? [String: Any] { applyLog(d) }
        case "tally": if let d = data as? [String: Any] { applyTally(d) }
        default: break
        }
    }

    private func applyStatus(_ d: [String: Any]) {
        let wasConnected = connected
        connected = d["connected"] as? Bool ?? false
        connecting = d["connecting"] as? Bool ?? false
        reconnecting = d["reconnecting"] as? Bool ?? false
        engineError = d["error"] as? String
        device = d["device"] as? String
        obsVersion = d["obsVersion"] as? String
        pgmCams = ints(d["pgmCams"])
        pvwCams = ints(d["pvwCams"])
        pgmScenes = d["pgmScenes"] as? [String] ?? []
        pvwScenes = d["pvwScenes"] as? [String] ?? []
        version = d["version"] as? String ?? version
        config = d["config"] as? [String: Any] ?? config
        history = d["history"] as? [String: [String]] ?? history
        if let s = config["switcher"] as? String, let b = Brand(rawValue: s) { brand = b }
        // Se cortó sola (no la desconectó el operador): la pantalla de operación sigue, con la franja.
        // Lo de «a mano» lo dice el motor: un estado viejo que llega tarde no puede deshacerlo.
        let manual = d["manual"] as? Bool ?? false
        if wasConnected && !connected && !manual { lostAt = Date() }
        if connected || manual { lostAt = nil }
        if connected { connectError = nil }
        statusLoaded = true
    }

    private func applyScenes(_ d: [String: Any]) {
        let list = d["scenes"] as? [[String: Any]] ?? []
        scenes = list.compactMap { s in
            guard let k = s["sceneName"] as? String else { return nil }
            return SceneItem(key: k, name: (s["displayName"] as? String) ?? k)
        }
        var m: [String: Int] = [:]
        for (k, v) in d["mapping"] as? [String: Any] ?? [:] { m[k] = (v as? NSNumber)?.intValue ?? 0 }
        mapping = m
    }

    private func applyLog(_ d: [String: Any]) {
        let ts = (d["ts"] as? NSNumber)?.doubleValue ?? Date().timeIntervalSince1970 * 1000
        log.append(LogLine(msg: d["msg"] as? String ?? "", type: d["type"] as? String ?? "info",
                           date: Date(timeIntervalSince1970: ts / 1000), key: d["key"] as? String,
                           params: d["params"] as? [String: Any] ?? [:]))
        if log.count > 500 { log.removeFirst(log.count - 500) }
    }

    private func applyTally(_ d: [String: Any]) {
        let ok = d["ok"] as? Bool ?? false
        let bus = d["bus"] as? String ?? ""
        if ok {
            tallyFailure = nil
        } else {
            let err = (d["error"] as? String) ?? "HTTP \(plain(d["status"] ?? ""))"
            tallyFailure = err == "invalid_api_key_chars" ? t("logBadApiKey") : err
        }
        // El destello de la 1.5, solo con PGM y PVW (un clear no destella).
        if bus == "program" { flash(\.flashPgm) } else if bus == "preview" { flash(\.flashPvw) }
    }

    private func flash(_ kp: ReferenceWritableKeyPath<Bridge, Bool>) {
        self[keyPath: kp] = true
        Task { try? await Task.sleep(for: .milliseconds(80)); self[keyPath: kp] = false }
    }

    /// Una línea propia de la ventana. Se guarda la clave, así cambia de idioma con el resto.
    func addLocal(_ key: String, _ params: [String: Any] = [:], _ type: String) {
        log.append(LogLine(msg: t(key, params), type: type, date: Date(), key: key, params: params))
    }

    private func ints(_ v: Any?) -> [Int] { (v as? [Any] ?? []).compactMap { ($0 as? NSNumber)?.intValue } }

    // MARK: Lo que se ve

    /// En operación: conectada, o se cortó y reintenta sola. Nuevo en la 2.0: si se corta, la pantalla
    /// de operación sigue con la franja naranja (la 1.5 volvía al formulario y se perdía el mapeo).
    var operating: Bool { connected || reconnecting || lostAt != nil }

    var room: String { (config["tallyRoom"] as? String ?? "").trimmingCharacters(in: .whitespaces) }
    var apiKey: String { config["tallyApiKey"] as? String ?? "" }
    var serverURL: String { config["tallyUrl"] as? String ?? "https://tallycomm.com" }
    var hasEvent: Bool { !room.isEmpty && !apiKey.isEmpty }

    func host(_ b: Brand) -> String { config[b.hostField] as? String ?? "" }
    func port(_ b: Brand) -> Int? { b.portField.flatMap { (config[$0] as? NSNumber)?.intValue } }
    func inputs(_ b: Brand) -> Int? { b.inputsField.flatMap { (config[$0] as? NSNumber)?.intValue } }

    /// Lo que se ve de la switcher: el nombre que da el equipo, o la marca.
    var deviceLabel: String {
        if let d = device, !d.isEmpty { return d }
        if brand == .obs, let v = obsVersion { return "OBS · WebSocket \(v)" }
        return brand.name
    }

    var target: String {
        let h = host(brand)
        if let p = port(brand), brand.portField != nil { return "\(h):\(p)" }
        return h
    }

    /// La última sesión (SWU-22): marca y dirección guardadas, sin conexión.
    var lastSession: (brand: Brand, host: String)? {
        guard !connected, !connecting, !reconnecting,
              let s = config["switcher"] as? String, let b = Brand(rawValue: s),
              !(history[s] ?? []).isEmpty else { return nil }
        return (b, host(b))
    }

    enum CamLook { case pgm, pvw, free, none }

    /// El máximo del motor (MaxCam en config.go).
    nonisolated static let maxCam = 12
    /// Cuántas casillas muestra la tira: ocho, o doce si hay una entrada puesta en la 9 o más.
    var cells: Int { scenes.contains { (mapping[$0.key] ?? 0) > 8 } || (pgmCams + pvwCams).contains { $0 > 8 } ? Bridge.maxCam : 8 }

    func look(_ cam: Int) -> CamLook {
        if pgmCams.contains(cam) { return .pgm }
        if pvwCams.contains(cam) { return .pvw }
        return mapping.values.contains(cam) && scenes.contains(where: { mapping[$0.key] == cam }) ? .free : .none
    }

    /// Las entradas asignadas a una cámara, para la tira.
    func sources(of cam: Int) -> String {
        let names = scenes.filter { mapping[$0.key] == cam }.map(\.name)
        return names.joined(separator: " + ")
    }

    // MARK: Acciones

    func connect(_ b: Brand, host: String, port: Int?, inputs: Int?) {
        guard !busy else { return }
        busy = true
        connectError = nil
        if b != brand { lostAt = nil }
        var args: [String: Any] = ["switcher": b.rawValue, b.hostField: host.trimmingCharacters(in: .whitespaces)]
        if let f = b.portField, let p = port { args[f] = p }
        if let f = b.inputsField, let n = inputs { args[f] = n }
        if b == .obs { args["obsPassword"] = obsPassword }
        Task {
            defer { busy = false }
            let r = try? await Engine.shared.call("connect", args) as? [String: Any]
            if r?["ok"] as? Bool != true {
                let err = r?["error"] as? String ?? "?"
                connectError = err
                // SWU-20: si no contestó, busca esa marca sola (un equipo que cambió de IP aparece).
                if Self.looksUnreachable(err) && !Self.looksBlocked(err) { search(only: b) }
            } else {
                setupBrand = nil
            }
        }
    }

    func reconnectNow() {
        connect(brand, host: host(brand), port: port(brand), inputs: inputs(brand))
    }

    func disconnect() {
        lostAt = nil
        Task { _ = try? await Engine.shared.call("disconnect") }
    }

    func setMapping(_ scene: String, _ cam: Int) {
        Task { _ = try? await Engine.shared.call("mapping", ["sceneName": scene, "cameraNumber": cam]) }
    }

    /// AUTO-DETECTAR de OBS (MAPU-07): «Camera 1», «CAM-2», «cámara #3».
    func autoDetectOBS() {
        var n = 0
        // La regla de la 1.5 (y de ObsAutoDetect en el motor): «cam», «camera» o «cámara» y un número.
        let re = try! NSRegularExpression(pattern: #"(?:cam(?:era)?|cámara)[\s\-_#]*(\d+)"#, options: [.caseInsensitive])
        for s in scenes {
            let r = NSRange(s.name.startIndex..., in: s.name)
            if let m = re.firstMatch(in: s.name, range: r), let rr = Range(m.range(at: 1), in: s.name),
               let cam = Int(s.name[rr]), (1...Bridge.maxCam).contains(cam) {
                setMapping(s.key, cam)
                n += 1
            }
        }
        if n > 0 { addLocal("ui.obsAutoMsg", ["n": n], "success") } else { addLocal("ui.obsAutoFail", [:], "warn") }
    }

    func runProbe(_ b: Brand, host: String, port: Int?) {
        guard !probing, !host.trimmingCharacters(in: .whitespaces).isEmpty else { return }
        probing = true
        probe = nil
        var args: [String: Any] = ["switcher": b.rawValue, "host": host.trimmingCharacters(in: .whitespaces)]
        if b.portField != nil, let p = port { args["port"] = p }
        if b == .obs { args["password"] = obsPassword }
        Task {
            defer { probing = false }
            guard let r = try? await Engine.shared.call("probe", args) as? [String: Any] else { return }
            let o = ProbeOutcome(ok: r["ok"] as? Bool ?? false, device: r["device"] as? String,
                                 sources: (r["sources"] as? NSNumber)?.intValue ?? 0, error: r["error"] as? String,
                                 localNetwork: r["localNetwork"] as? Bool ?? false)
            probe = o
            if !o.ok, let e = o.error, Self.looksUnreachable(e), !o.localNetwork, !connected { search(only: b) }
        }
    }

    func search(only b: Brand? = nil) {
        guard !discovering else { return }
        discovering = true
        searchBrand = b
        searchError = nil
        Task {
            defer { discovering = false; searched = true }
            var args: [String: Any] = [:]
            if let b { args["brands"] = [b.rawValue] }
            guard let r = try? await Engine.shared.call("discover", args) as? [String: Any] else { return }
            if r["ok"] as? Bool == false {
                searchError = r["error"] as? String
                return
            }
            searchNetworks = r["networks"] as? [String] ?? []
            searchMs = (r["ms"] as? NSNumber)?.intValue ?? 0
            searchBlocked = r["blocked"] as? Bool ?? false
            searchNotes = r["notes"] as? [String] ?? []
            found = (r["found"] as? [[String: Any]] ?? []).compactMap { f in
                guard let s = f["switcher"] as? String, let b = Brand(rawValue: s), let h = f["host"] as? String else { return nil }
                return FoundSwitcher(brand: b, host: h, port: (f["port"] as? NSNumber)?.intValue,
                                     label: f["label"] as? String, password: f["password"] as? Bool ?? false,
                                     otherNet: f["otherSubnet"] as? Bool ?? false)
            }
        }
    }

    func saveEvent(url: String, room: String, key: String) async -> String? {
        let r = try? await Engine.shared.call("event", ["tallyUrl": url, "tallyRoom": room, "tallyApiKey": key]) as? [String: Any]
        if r?["ok"] as? Bool == true { return nil }
        return r?["error"] as? String ?? "?"
    }

    /// Apagar el tally antes de salir (ELE-13): espera hasta 2 s.
    nonisolated func shutdown() {
        _ = try? Engine.shared.callSync("shutdown", ["reason": "exit"])
    }

    static func looksUnreachable(_ e: String) -> Bool {
        let l = e.lowercased()
        return ["timeout", "tiempo", "ehostdown", "ehostunreach", "enetunreach", "econnrefused", "etimedout",
                "no respondi", "refused", "no route", "host is down", "unreachable",
                "rechazó la conexión", "no contestó", "no se llega a"].contains { l.contains($0) }
    }

    static func looksBlocked(_ e: String) -> Bool { e.lowercased().contains("ehostunreach") || e.contains("no route to host") || e.contains("No se llega a ") }

    static let localNetworkSettings = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork")!
}
