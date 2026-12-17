// El audio del IFB dentro de LiveKit. El SDK trabaja en modo de render manual: no abre ningún micrófono ni
// parlante de la Mac. Así el Cue nunca suena acá (AUD-09, C-11) y la entrada la abre TallyBridge con su
// propio par de canales (AudioCapture). Un nodo propio entrega a LiveKit, 10 ms por vez:
//
//   consola (reloj de la interfaz) → buffer con corrección de deriva → programa × duck + Cue → limitador → LiveKit
//
// El Cue llega de LiveKit con el reloj del mismo render, así que se suma sin otra conversión que su buffer.

import AVFoundation
import IFBDSP
import LiveKit

final class IFBAudioGraph: AudioEngineObserver, @unchecked Sendable {
    var next: (any AudioEngineObserver)?

    static let rate: Double = 48000
    let mixer = IFBMixer(sampleRate: Float(IFBAudioGraph.rate), channels: 1)
    let program = DriftRing(outRate: IFBAudioGraph.rate)
    /// Para «Escuchar»: lo que recibe el Talent, en el reloj de LiveKit.
    let monitor = DriftRing(outRate: IFBAudioGraph.rate, target: 0.060, maxFill: 0.250)
    var monitoring = false

    private(set) var node: AVAudioSourceNode!

    init() {
        let format = AVAudioFormat(standardFormatWithSampleRate: Self.rate, channels: 1)!
        node = AVAudioSourceNode(format: format) { [unowned self] _, _, frames, abl in
            let list = UnsafeMutableAudioBufferListPointer(abl)
            guard let first = list.first, let p = first.mData?.assumingMemoryBound(to: Float.self) else { return noErr }
            let n = Int(frames)
            self.program.read(into: p, count: n)
            self.mixer.process([p], frames: n)
            for b in list.dropFirst() { b.mData?.copyMemory(from: p, byteCount: n * 4) }
            if self.monitoring { self.monitor.write(p, count: n, rate: Self.rate) }
            return noErr
        }
    }

    /// Lo que entra de la consola, en su propio reloj.
    func feed(_ p: UnsafePointer<Float>, _ n: Int, _ rate: Double) { program.write(p, count: n, rate: rate) }

    func engineDidCreate(_ engine: AVAudioEngine) -> Int {
        engine.attach(node)
        return next?.engineDidCreate(engine) ?? 0
    }

    func engineWillRelease(_ engine: AVAudioEngine) -> Int {
        engine.detach(node)
        return next?.engineWillRelease(engine) ?? 0
    }

    func engineWillConnectInput(_ engine: AVAudioEngine, src: AVAudioNode?, dst: AVAudioNode, format: AVAudioFormat,
                                context: [AnyHashable: Any]) -> Int {
        // El mezclador de entrada del SDK convierte al formato interno de WebRTC.
        engine.connect(node, to: dst, format: AVAudioFormat(standardFormatWithSampleRate: Self.rate, channels: 1))
        return 0
    }
}

/// Recibe la pista del Director (Int16 de WebRTC, 1 o 2 canales) y la pasa al buffer del Cue en mono.
/// LiveKit la llama en una cola propia de la pista, no en el hilo de audio.
final class CueRenderer: NSObject, AudioRenderer, @unchecked Sendable {
    private let ring: DriftRing
    private var scratch = [Float](repeating: 0, count: 4800)
    private(set) var blocks = 0

    init(ring: DriftRing) { self.ring = ring }

    func render(pcmBuffer: AVAudioPCMBuffer) {
        let n = Int(pcmBuffer.frameLength)
        guard n > 0 else { return }
        if scratch.count < n { scratch = [Float](repeating: 0, count: n) }
        let ch = Int(pcmBuffer.format.channelCount)
        let inter = pcmBuffer.format.isInterleaved
        scratch.withUnsafeMutableBufferPointer { out in
            if let i16 = pcmBuffer.int16ChannelData {
                let k: Float = 1 / 32768
                for f in 0..<n {
                    var s: Float = 0
                    for c in 0..<ch { s += Float(inter ? i16[0][f * ch + c] : i16[c][f]) }
                    out[f] = s * k / Float(ch)
                }
            } else if let fl = pcmBuffer.floatChannelData {
                for f in 0..<n {
                    var s: Float = 0
                    for c in 0..<ch { s += inter ? fl[0][f * ch + c] : fl[c][f] }
                    out[f] = s / Float(ch)
                }
            } else { return }
            ring.write(out.baseAddress!, count: n, rate: pcmBuffer.format.sampleRate)
        }
        blocks += 1
    }
}

/// «Escuchar»: lo que recibe el Talent, por la salida de audio de la Mac. Es un motor aparte del de LiveKit
/// (que no abre ningún parlante) y solo existe mientras el operador escucha.
final class MonitorOutput {
    private let engine = AVAudioEngine()
    private let node: AVAudioSourceNode

    init(ring: DriftRing) {
        let format = AVAudioFormat(standardFormatWithSampleRate: ring.outRate, channels: 1)!
        node = AVAudioSourceNode(format: format) { _, _, frames, abl in
            let list = UnsafeMutableAudioBufferListPointer(abl)
            guard let p = list.first?.mData?.assumingMemoryBound(to: Float.self) else { return noErr }
            ring.read(into: p, count: Int(frames))
            for b in list.dropFirst() { b.mData?.copyMemory(from: p, byteCount: Int(frames) * 4) }
            return noErr
        }
        engine.attach(node)
        engine.connect(node, to: engine.mainMixerNode, format: format)
    }

    func start() throws { try engine.start() }
    func stop() { engine.stop() }
}
