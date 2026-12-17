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
    /// Textos con valores («Error de OBS: {detail}»): para reconocer un error del motor que trae datos.
    @ObservationIgnored private var templates: [(key: String, re: NSRegularExpression, names: [String])] = []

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
        templates = Self.buildTemplates(es)
    }

    /// Cada texto con `{valor}` se vuelve una expresión; primero los de más texto fijo (los más precisos).
    /// Se saltean los que casi no tienen texto fijo («{detail}», «HTTP {status}»): reconocerían cualquier cosa.
    static func buildTemplates(_ es: [String: String]) -> [(key: String, re: NSRegularExpression, names: [String])] {
        let ph = try! NSRegularExpression(pattern: #"\{([A-Za-z0-9_]+)\}"#)
        var out: [(key: String, re: NSRegularExpression, names: [String], fixed: Int)] = []
        for (k, v) in es.sorted(by: { $0.key < $1.key }) {
            let ns = v as NSString
            let ms = ph.matches(in: v, range: NSRange(location: 0, length: ns.length))
            guard !ms.isEmpty else { continue }
            var pattern = "^", names: [String] = [], last = 0, fixed = 0
            for m in ms {
                let lit = ns.substring(with: NSRange(location: last, length: m.range.location - last))
                fixed += lit.count
                pattern += NSRegularExpression.escapedPattern(for: lit) + "(.+?)"
                names.append(ns.substring(with: m.range(at: 1)))
                last = m.range.location + m.range.length
            }
            let tail = ns.substring(from: last)
            fixed += tail.count
            pattern += NSRegularExpression.escapedPattern(for: tail) + "$"
            guard fixed >= 8, let re = try? NSRegularExpression(pattern: pattern, options: [.dotMatchesLineSeparators]) else { continue }
            out.append((k, re, names, fixed))
        }
        return out.sorted { $0.fixed > $1.fixed }.map { ($0.key, $0.re, $0.names) }
    }

    /// La clave y los valores de un texto del motor que coincide con una plantilla del catálogo.
    func match(spanish s: String) -> (key: String, params: [String: Any])? {
        let r = NSRange(location: 0, length: (s as NSString).length)
        for tpl in templates {
            guard let m = tpl.re.firstMatch(in: s, range: r) else { continue }
            var p: [String: Any] = [:]
            for (i, n) in tpl.names.enumerated() {
                if let rr = Range(m.range(at: i + 1), in: s) { p[n] = String(s[rr]) }
            }
            return (tpl.key, p)
        }
        return nil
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
func tEngine(_ spanish: String, depth: Int = 0) -> String {
    if let k = Lang.shared.key(forSpanish: spanish) { return t(k) }
    // Con valores adentro («Error de OBS: Tiempo agotado»): la plantilla, y sus valores también traducidos.
    guard depth < 2, let m = Lang.shared.match(spanish: spanish) else { return spanish }
    let p = m.params.mapValues { v -> Any in (v as? String).map { tEngine($0, depth: depth + 1) } ?? v }
    return t(m.key, p)
}

/// Una línea del registro en el idioma elegido. Nuevo en la 2.0: si a la plantilla le falta un valor,
/// se muestra el texto del motor (la 1.5 dejaba «{name}» escrito).
func logText(_ e: LogLine) -> String {
    guard let key = e.key, Lang.shared.text(key) != nil else { return e.msg }
    var p = e.params
    // C-16: un modo que el catálogo no conoce se muestra con su número, no con la clave.
    if key == "logInputMode", let n = p["n"] { p["mode"] = Lang.shared.text("oseeMode\(plain(n))") ?? plain(n) }
    // El motor nombra la marca por su clave («osee»): en pantalla va su nombre.
    if let n = p["name"] as? String, let b = Brand(rawValue: n) { p["name"] = b.name }
    // Los errores que van adentro de una línea llegan del motor en español.
    for k in ["error", "err", "detail", "reason"] {
        if let v = p[k] as? String { p[k] = tEngine(v) }
    }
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
