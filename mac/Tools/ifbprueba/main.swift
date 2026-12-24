// ifbprueba: un Talent y un Director de prueba para la ruta IFB, contra un LiveKit local (livekit-server --dev
// y `simular -ifb`). LiveKit en modo de render manual: no suena nada en la Mac.
//
//   ifbprueba talent   <url> <token> <segundos>
//       Escucha y escribe cada 100 ms: nivel (dBFS RMS) y frecuencia (por cruces por cero) de lo que llega.
//       Con IFB_VENTANA_MS=10 escribe cada 10 ms (para medir esperas), con la hora del reloj en milisegundos.
//   ifbprueba director <url> <token> <hz> <dBFS> <seg-encendido> <seg-apagado> <segundos>
//       Publica `ifb-director-cue` con un tono que se prende y se apaga.

import AVFoundation
import Foundation
import LiveKit

final class Meter: NSObject, AudioRenderer, @unchecked Sendable {
    let start = Date()
    let ventana = Double(ProcessInfo.processInfo.environment["IFB_VENTANA_MS"] ?? "") ?? 100
    var sumSq = 0.0, n = 0, zc = 0, last: Float = 0, rate = 48000.0
    func render(pcmBuffer b: AVAudioPCMBuffer) {
        rate = b.format.sampleRate
        let ch = Int(b.format.channelCount), inter = b.format.isInterleaved
        for f in 0..<Int(b.frameLength) {
            var s: Float = 0
            if let i = b.int16ChannelData { for c in 0..<ch { s += Float(inter ? i[0][f * ch + c] : i[c][f]) / 32768 } }
            else if let fl = b.floatChannelData { for c in 0..<ch { s += inter ? fl[0][f * ch + c] : fl[c][f] } }
            s /= Float(ch)
            sumSq += Double(s * s); n += 1
            if (s < 0) != (last < 0) { zc += 1 }
            last = s
            if n >= Int(rate * ventana / 1000) {
                let db = sumSq > 0 ? 10 * log10(sumSq / Double(n)) : -120
                if ventana < 100 { print(String(format: "ms=%.0f rms=%6.1f", Date().timeIntervalSince1970 * 1000, db)) }
                else { print(String(format: "t=%6.2f rms=%6.1f hz=%5.0f", Date().timeIntervalSince(start), db, Double(zc) * rate / Double(n) / 2)) }
                fflush(stdout)
                sumSq = 0; n = 0; zc = 0
            }
        }
    }
}

final class Events: NSObject, RoomDelegate, @unchecked Sendable {
    let meter = Meter()
    func room(_ room: Room, participant: RemoteParticipant, didSubscribeTrack publication: RemoteTrackPublication) {
        print("suscrito: \(participant.identity?.stringValue ?? "?") / \(publication.name)"); fflush(stdout)
        (publication.track as? RemoteAudioTrack)?.add(audioRenderer: meter)
    }
    func room(_ room: Room, participant: RemoteParticipant, trackPublication: RemoteTrackPublication, didUpdateIsSubscriptionAllowed allowed: Bool) {
        print("permiso de suscripción: \(allowed)"); fflush(stdout)
    }
    func room(_ room: Room, didDisconnectWithError error: LiveKitError?) {
        print("desconectado: \(String(describing: error?.type))"); fflush(stdout)
    }
}

final class Tone: AudioEngineObserver, @unchecked Sendable {
    var next: (any AudioEngineObserver)?
    let node: AVAudioSourceNode
    init(hz: Double, db: Double, on: Double, off: Double) {
        let fmt = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 1)!
        var phase = 0.0, t = 0.0
        let amp = Float(pow(10, db / 20))
        node = AVAudioSourceNode(format: fmt) { _, _, frames, abl in
            let p = UnsafeMutableAudioBufferListPointer(abl)[0].mData!.assumingMemoryBound(to: Float.self)
            for i in 0..<Int(frames) {
                let lit = t.truncatingRemainder(dividingBy: on + off) < on
                p[i] = lit ? amp * Float(sin(phase)) : 0
                phase += 2 * .pi * hz / 48000; t += 1 / 48000
            }
            return noErr
        }
    }
    func engineDidCreate(_ e: AVAudioEngine) -> Int { e.attach(node); return 0 }
    func engineWillRelease(_ e: AVAudioEngine) -> Int { e.detach(node); return 0 }
    func engineWillConnectInput(_ e: AVAudioEngine, src: AVAudioNode?, dst: AVAudioNode, format: AVAudioFormat, context: [AnyHashable: Any]) -> Int {
        e.connect(node, to: dst, format: AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 1)); return 0
    }
}

let a = CommandLine.arguments
guard a.count >= 5 else { print("uso: ifbprueba talent|director <url> <token> …"); exit(2) }
try AudioManager.shared.setManualRenderingMode(true)
let ev = Events()
let room = Room(delegate: ev)
Task {
    do {
        if a[1] == "talent" {
            try await room.connect(url: a[2], token: a[3], connectOptions: ConnectOptions(autoSubscribe: true))
            print("talent conectado"); fflush(stdout)
            try await Task.sleep(for: .seconds(Double(a[4]) ?? 10))
        } else {
            let tone = Tone(hz: Double(a[4]) ?? 300, db: Double(a[5]) ?? -20, on: Double(a[6]) ?? 2, off: Double(a[7]) ?? 2)
            AudioManager.shared.set(engineObservers: [tone])
            try await room.connect(url: a[2], token: a[3], connectOptions: ConnectOptions(autoSubscribe: false))
            let track = await LocalAudioTrack.createTrack(name: "ifb-director-cue", options: .noProcessing)
            _ = try await room.localParticipant.publish(audioTrack: track, options: AudioPublishOptions(name: "ifb-director-cue"))
            print("director publicando"); fflush(stdout)
            try await Task.sleep(for: .seconds(Double(a[8]) ?? 10))
        }
    } catch { print("error: \(error)") }
    await room.disconnect()
    exit(0)
}
RunLoop.main.run()
