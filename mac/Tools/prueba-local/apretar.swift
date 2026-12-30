// apretar <pid> <texto con que empieza>: aprieta un botón sin traer la app al frente (`pulsar.sh` sí la trae).
import ApplicationServices
let app = AXUIElementCreateApplication(pid_t(CommandLine.arguments[1])!), texto = CommandLine.arguments[2]
func leer(_ e: AXUIElement, _ a: String) -> CFTypeRef? { var v: CFTypeRef?; return AXUIElementCopyAttributeValue(e, a as CFString, &v) == .success ? v : nil }
func buscar(_ e: AXUIElement, _ hondo: Int = 0) -> AXUIElement? {
    if hondo > 40 { return nil }
    if let r = leer(e, kAXRoleAttribute) as? String, r == "AXButton" || r == "AXCheckBox" {
        for a in [kAXTitleAttribute, kAXDescriptionAttribute, kAXValueAttribute] { if let t = leer(e, a) as? String, t.hasPrefix(texto) { return e } }
    }
    for h in leer(e, kAXChildrenAttribute) as? [AXUIElement] ?? [] { if let x = buscar(h, hondo + 1) { return x } }
    return nil
}
for v in leer(app, kAXWindowsAttribute) as? [AXUIElement] ?? [] {
    if let b = buscar(v) { print(AXUIElementPerformAction(b, kAXPressAction as CFString) == .success ? "apretado: \(texto)" : "no se pudo: \(texto)"); exit(0) }
}
print("no encontrado: \(texto)"); exit(1)
