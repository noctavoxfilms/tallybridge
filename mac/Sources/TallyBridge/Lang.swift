// Idioma de la app: español o inglés, como la 1.5. Los textos están en el catálogo del motor
// (core/i18n/catalogo.json), uno solo para el motor y las apps de Mac y Windows. Las claves del
// registro son las de la 1.5; los textos nuevos de la 2.0 empiezan con «ui.».
//
// El cambio es en vivo: toda vista que llama a `t()` lee `Lang.shared.code` y SwiftUI la vuelve a
// dibujar. Los menús propios de macOS (Edición, Ventana…) cambian la próxima vez que se abre la app.

import Foundation
import Observation

@Observable
final class Lang {
    static let shared = Lang()

    /// "es" o "en".
    private(set) var code: String
    @ObservationIgnored private var es: [String: String] = [:]
    @ObservationIgnored private var en: [String: String] = [:]
    @ObservationIgnored private var keyOfSpanish: [String: String] = [:]

    private init() {
        // El elegido antes (la 1.5 lo guardaba como «tb-lang»); si no, el de la Mac.
        if let saved = UserDefaults.standard.string(forKey: "tb-lang"), saved == "es" || saved == "en" {
            code = saved
        } else {
            code = (Locale.preferredLanguages.first ?? "en").hasPrefix("es") ? "es" : "en"
        }
    }

    func load(_ catalog: Any) {
        guard let c = catalog as? [String: Any] else { return }
        es = c["es"] as? [String: String] ?? [:]
        en = c["en"] as? [String: String] ?? [:]
        var rev: [String: String] = [:]
        for (k, v) in es where rev[v] == nil { rev[v] = k }
        keyOfSpanish = rev
    }

    func set(_ c: String) {
        code = c == "es" ? "es" : "en"
        UserDefaults.standard.set(code, forKey: "tb-lang")
        // El mismo ajuste que el idioma por app de macOS: los menús del sistema salen en este idioma
        // desde la próxima vez que se abre la app.
        UserDefaults.standard.set([code], forKey: "AppleLanguages")
    }

    func text(_ key: String) -> String? {
        let v = code == "es" ? es[key] : en[key]
        return v ?? es[key]
    }

    func key(forSpanish s: String) -> String? { keyOfSpanish[s] }
}

/// Texto del catálogo. `{nombre}` se reemplaza con `params["nombre"]`.
func t(_ key: String, _ params: [String: Any] = [:]) -> String {
    var s = Lang.shared.text(key) ?? key
    for (k, v) in params {
        s = s.replacingOccurrences(of: "{\(k)}", with: plain(v))
    }
    return s
}

/// Un texto que el motor manda en español sin clave (errores de conexión): se traduce si está en el
/// catálogo; si no, queda como llegó.
func tEngine(_ spanish: String) -> String {
    guard let k = Lang.shared.key(forSpanish: spanish) else { return spanish }
    return t(k)
}

/// Una línea del registro en el idioma elegido. Nuevo en la 2.0: si a la plantilla le falta un valor,
/// se muestra el texto del motor (la 1.5 dejaba «{name}» escrito).
func logText(_ e: LogLine) -> String {
    guard let key = e.key, Lang.shared.text(key) != nil else { return e.msg }
    var p = e.params
    if key == "logInputMode", let n = p["n"] { p["mode"] = t("oseeMode\(n)") }
    // El motor nombra la marca por su clave («osee»): en pantalla va su nombre.
    if let n = p["name"] as? String, let b = Brand(rawValue: n) { p["name"] = b.name }
    let s = t(key, p)
    if s.range(of: #"\{[A-Za-z]+\}"#, options: .regularExpression) != nil { return e.msg }
    return s
}

/// Un valor del JSON como texto: 4 y no 4.0.
func plain(_ v: Any) -> String {
    if let d = v as? Double, d == d.rounded(), abs(d) < 1e15 { return String(Int(d)) }
    if let n = v as? NSNumber, CFGetTypeID(n) != CFBooleanGetTypeID() {
        let d = n.doubleValue
        if d == d.rounded(), abs(d) < 1e15 { return String(Int(d)) }
        return String(d)
    }
    return "\(v)"
}
