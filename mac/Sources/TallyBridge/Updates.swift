// Actualizaciones con Sparkle (ELE-14; 18 dic 2026), con la misma idea que el aviso de la 1.5: TallyBridge
// nunca se reinicia sola en medio de un show.
//
// - Busca en el feed de su Info.plist (SUFeedURL: tallycomm.com/updates/tallybridge/appcast.xml) al abrir y
//   cada SUScheduledCheckInterval, pero no en segundo plano mientras hay un switcher conectado o el IFB está
//   encendido (como la 1.5, que esperaba a que no hubiera switcher). Buscar a mano siempre se puede.
// - Si hay una versión nueva, Sparkle muestra sus notas y pregunta. No la baja ni la instala sola
//   (SUAllowsAutomaticUpdates en NO en build.sh): el operador elige cuándo.
// - Al instalar, Sparkle cierra la app por la vía normal, que apaga el tally y el IFB (ELE-13, C-16).
//   Comprueba la firma EdDSA (SUPublicEDKey) y la de Apple antes de reemplazarla.
//
// Sin SUFeedURL (la app corrida con `swift run`, sin armar) no hay actualizador.

import AppKit
import Sparkle
import SwiftUI

@MainActor
@Observable
final class Updates {
    static let shared = Updates()

    /// false mientras Sparkle está buscando o instalando (el botón se apaga).
    private(set) var canCheck = false
    @ObservationIgnored private let controller: SPUStandardUpdaterController?
    @ObservationIgnored private let delegate = UpdaterDelegate() // Sparkle lo guarda débil
    @ObservationIgnored private var observation: NSKeyValueObservation?

    var available: Bool { controller != nil }

    var automaticChecks: Bool {
        get { controller?.updater.automaticallyChecksForUpdates ?? false }
        set { controller?.updater.automaticallyChecksForUpdates = newValue }
    }

    var lastCheck: Date? { controller?.updater.lastUpdateCheckDate }

    /// Hay un show en curso: un switcher conectado (o conectándose) o el IFB encendido.
    static var busy: Bool {
        let b = Bridge.shared
        return b.connected || b.connecting || IFBController.shared.running
    }

    private init() {
        guard Bundle.main.object(forInfoDictionaryKey: "SUFeedURL") != nil else {
            controller = nil
            return
        }
        let c = SPUStandardUpdaterController(startingUpdater: true, updaterDelegate: delegate, userDriverDelegate: nil)
        controller = c
        observation = c.updater.observe(\.canCheckForUpdates, options: [.initial, .new]) { [weak self] u, _ in
            let can = u.canCheckForUpdates
            Task { @MainActor in self?.canCheck = can }
        }
    }

    func check() { controller?.checkForUpdates(nil) }
}

private final class UpdaterDelegate: NSObject, SPUUpdaterDelegate {
    /// En segundo plano, solo sin show en curso; el próximo intento llega con el intervalo de Sparkle.
    func updater(_ updater: SPUUpdater, mayPerform updateCheck: SPUUpdateCheck) throws {
        guard updateCheck == .updatesInBackground else { return }
        let busy = MainActor.assumeIsolated { Updates.busy }
        if busy {
            throw NSError(domain: "TallyBridge", code: 1,
                          userInfo: [NSLocalizedDescriptionKey: "Switcher connected or IFB on air: background update check skipped"])
        }
    }

    /// Sparkle cierra la app para instalar. Con una hoja abierta macOS no deja salir: se cierran antes
    /// (AppQuit), y la salida normal apaga el tally y el IFB. Si a los 4 s la app sigue abierta, se apaga
    /// el tally y sale igual, para que la instalación no quede esperando.
    func updaterWillRelaunchApplication(_ updater: SPUUpdater) {
        MainActor.assumeIsolated { AppQuit.closeSheets() }
        DispatchQueue.main.asyncAfter(deadline: .now() + 4) {
            _ = try? Engine.shared.callSync("shutdown", ["reason": "exit"])
            UserDefaults.standard.synchronize()
            exit(0)
        }
    }
}

/// Ajustes → Actualizaciones.
struct UpdatesSection: View {
    @State private var updates = Updates.shared
    @State private var auto = Updates.shared.automaticChecks

    var body: some View {
        Section(t("ui.updates")) {
            LabeledContent(t("ui.version")) { Text(verbatim: Bridge.shared.version).monospacedDigit() }
            if updates.available {
                Toggle(t("ui.updatesAuto"), isOn: $auto)
                    .onChange(of: auto) { updates.automaticChecks = auto }
                Text(t("ui.updatesNote")).font(.caption).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                HStack {
                    if let d = updates.lastCheck {
                        Text(t("ui.updatesLast", ["date": d.formatted(date: .abbreviated, time: .shortened)]))
                            .font(.caption).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button(t("ui.updatesCheckNow")) { updates.check() }.disabled(!updates.canCheck)
                }
            }
        }
    }
}
