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
    }

    var body: some Scene {
        Window("TallyBridge", id: "main") {
            MainView()
                .frame(minWidth: 980, minHeight: 640)
                .preferredColorScheme(.dark)
        }
        .defaultSize(width: 1200, height: 760)
        .windowToolbarStyle(.unified)
        .commands {
            CommandGroup(replacing: .newItem) {}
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

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var sigterm: DispatchSourceSignal?

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Como la 1.5 con SIGTERM: salir por la vía normal, que apaga el tally.
        signal(SIGTERM, SIG_IGN)
        let s = DispatchSource.makeSignalSource(signal: SIGTERM, queue: .main)
        s.setEventHandler { NSApp.terminate(nil) }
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
            Task { @MainActor in
                let done = Task { await IFBController.shared.shutdown() }
                let timeout = Task { try? await Task.sleep(for: .seconds(2)); done.cancel() }
                _ = await done.value
                timeout.cancel()
                _ = try? Engine.shared.callSync("shutdown", ["reason": "exit"])
                NSApp.reply(toApplicationShouldTerminate: true)
            }
            return .terminateLater
        }
        _ = try? Engine.shared.callSync("shutdown", ["reason": "exit"])
        return .terminateNow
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
        }
        .formStyle(.grouped)
        .frame(width: 460)
        .padding(.vertical, 8)
    }
}
