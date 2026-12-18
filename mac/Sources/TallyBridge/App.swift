// TallyBridge 2.0 para Mac: ventana, barra de menús y ajustes. Cerrar la ventana la oculta y el tally
// sigue (ELE-10); salir apaga el tally antes (ELE-13).

import AppKit
import SwiftUI

@main
struct TallyBridgeApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    private var lang: Lang { .shared }

    init() {
        TB.registerFonts()
        let v = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "2.0.0"
        Bridge.shared.start(version: v)
        // El IFB arranca solo al empezar el evento aunque la ventana no se haya abierto todavía.
        _ = IFBController.shared
        // Sparkle busca al abrir y cada 4 h, nunca en medio de un show (Updates.swift).
        _ = Updates.shared
    }

    var body: some Scene {
        Window("TallyBridge", id: "main") {
            MainView()
                // UI-13 (Javier, 18 dic 2026): también sirve chica; bajo 960 de ancho las rutas se apilan.
                .frame(minWidth: 600, minHeight: 460)
                .preferredColorScheme(.dark)
        }
        .defaultSize(width: 1200, height: 760)
        .windowToolbarStyle(.unified)
        .commands {
            CommandGroup(replacing: .newItem) {}
            CommandGroup(after: .appInfo) {
                if Updates.shared.available {
                    Button(t("ui.updatesCheck")) { Updates.shared.check() }
                        .disabled(!Updates.shared.canCheck)
                }
            }
            CommandGroup(after: .appSettings) {
                Button(t("ui.eventMenu")) { Bridge.shared.showEvent = true }
                    .keyboardShortcut("e")
            }
            CommandGroup(before: .toolbar) {
                // Cambia en vivo; los menús propios de macOS, al reabrir la app.
                Picker(t("ui.language"), selection: Binding(get: { Lang.shared.code }, set: { Lang.shared.set($0) })) {
                    Text(verbatim: "Español").tag("es")
                    Text(verbatim: "English").tag("en")
                }
                Button(t("ui.showLog")) { Bridge.shared.showLog = true }
                    .keyboardShortcut("l", modifiers: [.command, .shift])
                Divider()
            }
        }

        Settings {
            SettingsView().preferredColorScheme(.dark)
        }

        MenuBarExtra {
            MenuBarView().preferredColorScheme(.dark)
        } label: {
            MenuBarLabel()
        }
        .menuBarExtraStyle(.window)
    }
}

/// Salir de verdad (SIGTERM y «Salir» del menú de la barra). Se encontraron dos trabas en la prueba del 17 dic:
/// - con una hoja abierta (registro, evento, marca, guía) AppKit cancela el cierre
///   («App termination blocked by modal sheet»): primero se cierran las hojas;
/// - `terminate:` llamado desde un bloque de la cola principal (el manejador de SIGTERM) dejaba la app
///   trabada con el IFB al aire: AppKit espera la respuesta de `.terminateLater` en un bucle anidado,
///   la cola principal sigue ocupada con ese bloque y el apagado del IFB (MainActor) no corre nunca.
///   Se llama desde el run loop (`perform(_:afterDelay:)`), fuera de la cola.
@MainActor enum AppQuit {
    static func now() {
        closeSheets()
        NSApp.perform(#selector(NSApplication.terminate(_:)), with: nil, afterDelay: 0.3)
    }

    /// También antes de que Sparkle cierre la app para instalar una versión nueva.
    static func closeSheets() {
        let b = Bridge.shared, ifb = IFBController.shared
        b.showEvent = false; b.showLog = false; b.setupBrand = nil
        ifb.showGuide = false; ifb.showInputs = false
        for w in NSApp.windows { if let sheet = w.attachedSheet { w.endSheet(sheet) } }
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var sigterm: DispatchSourceSignal?
    private var terminateReplied = true

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Como la 1.5 con SIGTERM: salir por la vía normal, que apaga el tally.
        signal(SIGTERM, SIG_IGN)
        let s = DispatchSource.makeSignalSource(signal: SIGTERM, queue: .main)
        s.setEventHandler { MainActor.assumeIsolated { AppQuit.now() } }
        s.resume()
        sigterm = s
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    /// ELE-13: antes de salir se apagan las cámaras que encendió TallyBridge (hasta 2 s), para que
    /// ningún teléfono quede en rojo sin nadie switcheando.
    /// Se espera acá mismo (el motor corta a los 2 s): con .terminateLater y una respuesta desde otra
    /// cola, la app apagaba el tally pero no terminaba de salir.
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        // C-16: con el IFB al aire, primero despublicar y salir de las salas (hasta 2 s), así el Talent
        // ve que se detuvo en vez de quedarse esperando audio.
        if IFBController.shared.running {
            // Responde lo que llegue primero: el IFB apagado o los 2 s. Antes se esperaba la tarea
            // del apagado aunque se cancelara, y si la desconexión de LiveKit no volvía, no salía nunca.
            terminateReplied = false
            Task { await IFBController.shared.shutdown(); self.finishTerminate() }
            Task { try? await Task.sleep(for: .seconds(2)); self.finishTerminate() }
            return .terminateLater
        }
        _ = try? Engine.shared.callSync("shutdown", ["reason": "exit"])
        return .terminateNow
    }

    private func finishTerminate() {
        guard !terminateReplied else { return }
        terminateReplied = true
        _ = try? Engine.shared.callSync("shutdown", ["reason": "exit"])
        NSApp.reply(toApplicationShouldTerminate: true)
    }
}

struct SettingsView: View {
    var body: some View {
        Form {
            Picker(t("ui.language"), selection: Binding(get: { Lang.shared.code }, set: { Lang.shared.set($0) })) {
                Text(verbatim: "Español").tag("es")
                Text(verbatim: "English").tag("en")
            }
            LabeledContent(t("ui.event")) {
                Button(t("ui.eventMenu")) { Bridge.shared.showEvent = true }
            }
            LabeledContent(t("ui.configFile")) {
                Text("~/.tallybridge/tallybridge-config.json").font(TB.mono(12)).textSelection(.enabled)
            }
            UpdatesSection()
        }
        .formStyle(.grouped)
        .frame(width: 460)
        .padding(.vertical, 8)
    }
}
