// La puerta al motor en Go (core/capi/tallybridge.h). Todo va en JSON. Las llamadas que esperan a la
// red (conectar, probar, buscar) bloquean: se hacen fuera del hilo principal.

import CTallyBridge
import Foundation

struct EngineError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

final class Engine: @unchecked Sendable {
    static let shared = Engine()
    private let calls = DispatchQueue(label: "com.tallycomm.tallybridge.motor", qos: .userInitiated,
                                      attributes: .concurrent)

    /// Abre el motor con el archivo de configuración de la 1.5 (~/.tallybridge/tallybridge-config.json).
    /// Para probar sin tocar ese archivo: TALLYBRIDGE_CONFIG=/otra/ruta.json.
    func open(version: String) {
        let path = ProcessInfo.processInfo.environment["TALLYBRIDGE_CONFIG"] ?? ""
        _ = tb_open(path, version)
    }

    func callSync(_ method: String, _ args: [String: Any] = [:]) throws -> Any {
        let data = (try? JSONSerialization.data(withJSONObject: args)) ?? Data("{}".utf8)
        let json = String(decoding: data, as: UTF8.self)
        var out: UnsafeMutablePointer<CChar>? = nil
        var n: Int32 = 0
        let rc = tb_call(method, json, &out, &n)
        var bytes = Data()
        if let out {
            bytes = Data(bytes: out, count: Int(n))
            tb_free(out)
        }
        if rc != 0 { throw EngineError(message: String(decoding: bytes, as: UTF8.self)) }
        return try JSONSerialization.jsonObject(with: bytes, options: [.fragmentsAllowed])
    }

    func call(_ method: String, _ args: [String: Any] = [:]) async throws -> Any {
        try await withCheckedThrowingContinuation { cont in
            calls.async {
                do { cont.resume(returning: try self.callSync(method, args)) }
                catch { cont.resume(throwing: error) }
            }
        }
    }

    /// Lee los eventos del motor (status, scenes, log, tally) en un hilo propio y los entrega en el
    /// hilo principal, en orden.
    func startEvents(_ handler: @escaping @MainActor (String, Any) -> Void) {
        let thread = Thread {
            while true {
                var out: UnsafeMutablePointer<CChar>? = nil
                var n: Int32 = 0
                guard tb_next_event(&out, &n, 1000) == 1, let out else { continue }
                let data = Data(bytes: out, count: Int(n))
                tb_free(out)
                guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                      let type = obj["type"] as? String else { continue }
                let payload = obj["data"] ?? NSNull()
                DispatchQueue.main.async { MainActor.assumeIsolated { handler(type, payload) } }
            }
        }
        thread.name = "TallyBridge: eventos del motor"
        thread.qualityOfService = .userInitiated
        thread.start()
    }
}
