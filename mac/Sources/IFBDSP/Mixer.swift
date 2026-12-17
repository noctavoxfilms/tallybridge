// La mezcla del IFB, sin LiveKit: programa con duck, suma del Cue, limitador y medidores. Mismos valores
// que la 1.5.15 (inventario AUD-02 a AUD-08), con dos cambios pedidos por el inventario:
// - El detector de voz y los medidores corren en el hilo del audio y miden todo el audio, por tiempo y
//   no por cuadros de pantalla (C-12, D-02): el duck no se congela con la ventana cerrada.
// - Los medidores dan dBFS (el diseño aprobado), no el «%» de la 1.5.

import Foundation
import os

/// Lo que muestran los medidores, en dBFS (−120 = silencio).
public struct IFBLevels: Sendable, Equatable {
    public var programDb: Float = -120        // el programa que se manda, con el duck
    public var programPeakDb: Float = -120
    public var programUnduckedDb: Float = -120 // el mismo programa sin el duck (la barra clara)
    public var cueDb: Float = -120
    public var cuePeakDb: Float = -120
    public var outputDb: Float = -120         // lo que recibe el Talent: programa + Cue, limitado
    public var outputPeakDb: Float = -120
    public var reductionDb: Float = 0         // lo que bajó el limitador (0 o negativo)
    public var ducked = false                 // el Director habla y el programa va a −12 dB
    public var cueVoice = false
    public init() {}
}

public enum IFBTuning {
    public static let duckGain: Float = 0.2511886432   // −12 dB
    public static let duckDownTau: Float = 0.018
    public static let duckUpTau: Float = 0.075
    public static let voiceRMS: Float = 0.0063          // ≈ −44 dBFS
    public static let voiceOn: Double = 0.030           // la 1.5: 2 cuadros a 60 Hz
    public static let voiceOff: Double = 0.250          // la 1.5: 15 cuadros a 60 Hz
}

@inline(__always) func toDb(_ x: Float) -> Float { x > 1e-6 ? 20 * log10f(x) : -120 }

/// Un lock que el hilo del audio puede intentar sin esperar.
final class Lock: @unchecked Sendable {
    private let l = UnsafeMutablePointer<os_unfair_lock>.allocate(capacity: 1)
    init() { l.initialize(to: os_unfair_lock()) }
    deinit { l.deallocate() }
    func with<T>(_ f: () -> T) -> T { os_unfair_lock_lock(l); defer { os_unfair_lock_unlock(l) }; return f() }
    func tryWith(_ f: () -> Void) { if os_unfair_lock_trylock(l) { f(); os_unfair_lock_unlock(l) } }
}

/// Medidor por ventanas: suma lo que pasa entre dos lecturas.
struct Window {
    var sumSq: Double = 0
    var count = 0
    var peak: Float = 0
    mutating func add(_ s: Float) { sumSq += Double(s * s); count += 1; peak = max(peak, abs(s)) }
    mutating func take() -> (rmsDb: Float, peakDb: Float) {
        defer { self = Window() }
        guard count > 0 else { return (-120, -120) }
        return (toDb(Float((sumSq / Double(count)).squareRoot())), toDb(peak))
    }
}

/// Buffer entre dos relojes: se escribe a la frecuencia de quien llega y se lee a `outRate`, con interpolación
/// lineal. Sirve para el Cue (llega de LiveKit en bloques sueltos) y para la entrada de la consola (su reloj no
/// es el de LiveKit). Para que no se acumule retraso ni se vacíe (C-11), la lectura acelera o frena hasta un
/// 0,2 % según cuánto haya guardado respecto de `target` (un cambio de tono que no se oye). Espera a tener
/// `target` antes de sonar; si se vacía, vuelve a esperar; si junta más de `maxFill`, tira lo viejo.
public final class DriftRing: @unchecked Sendable {
    public let outRate: Double
    private let lock = Lock()
    private var buf: [Float]
    private var r = 0, fill = 0     // en muestras de entrada
    private var frac = 0.0          // posición entre buf[r] y buf[r+1]
    private var inRate = 0.0
    private var priming = true
    private var smoothFill = 0.0
    private let targetSec: Double, maxSec: Double

    public init(outRate: Double, target: Double = 0.040, maxFill: Double = 0.200) {
        self.outRate = outRate
        targetSec = target
        maxSec = maxFill
        buf = Array(repeating: 0, count: 1 << 17) // 2,7 s a 48 kHz
    }

    public func reset() { lock.with { clear() } }

    private func clear() { r = 0; fill = 0; frac = 0; priming = true; smoothFill = 0 }

    /// Segundos guardados.
    public var bufferedSeconds: Double { lock.with { inRate > 0 ? Double(fill) / inRate : 0 } }

    public func write(_ p: UnsafePointer<Float>, count: Int, rate: Double) {
        guard count > 0, rate > 0 else { return }
        lock.with {
            if rate != inRate { clear(); inRate = rate } // cambió el formato: empezar de nuevo
            let cap = buf.count
            let n = min(count, cap)
            var w = (r + fill) % cap
            for i in (count - n)..<count { buf[w] = p[i]; w = (w + 1) & (cap - 1) }
            fill += n
            if fill > cap { r = (r + fill - cap) & (cap - 1); fill = cap }
            if Double(fill) > maxSec * inRate { // se juntó demasiado: quedarse con los últimos `target`
                let keep = Int(targetSec * inRate)
                r = (r + fill - keep) & (cap - 1); fill = keep; frac = 0
                smoothFill = targetSec
            }
        }
    }

    /// Llena `count` muestras; lo que falta va en silencio. Devuelve cuántas eran audio de verdad.
    @discardableResult
    public func read(into out: UnsafeMutablePointer<Float>, count: Int) -> Int {
        lock.with {
            guard inRate > 0 else { out.update(repeating: 0, count: count); return 0 }
            let fillSec = Double(fill) / inRate
            if priming {
                if fillSec < targetSec { out.update(repeating: 0, count: count); return 0 }
                priming = false
                smoothFill = fillSec
            }
            // Corrección por deriva, con el nivel suavizado (~1 s) para que los bloques no muevan el tono.
            smoothFill += (fillSec - smoothFill) * min(1, Double(count) / outRate)
            let err = (smoothFill - targetSec) / targetSec
            let step = inRate / outRate * (1 + max(-0.002, min(0.002, err * 0.002)))
            let cap = buf.count
            var i = 0
            while i < count {
                if fill < 2 { break }
                let a = buf[r], b = buf[(r + 1) & (cap - 1)]
                out[i] = a + (b - a) * Float(frac)
                i += 1
                frac += step
                while frac >= 1 && fill >= 2 { frac -= 1; r = (r + 1) & (cap - 1); fill -= 1 }
            }
            if i < count {
                (out + i).update(repeating: 0, count: count - i)
                priming = true // se vació: esperar otra vez `target`
            }
            return i
        }
    }
}

/// La cadena: programa × duck → + Cue → limitador. Un solo hilo llama a `process`.
public final class IFBMixer: @unchecked Sendable {
    public let sampleRate: Float
    public let channels: Int
    public let cue: DriftRing
    private let limiter: ChromiumCompressor

    private var gain: Float = 1      // ganancia de programa (1,0 = 0 dB, AUD-02) con el duck
    private var duckTarget: Float = 1
    private let downA: Float, upA: Float
    private var signalTime = 0.0, silenceTime = 0.0
    private var voice = false
    private var cueOn = false

    private var cueBlock: [Float]
    private let lock = Lock()
    private var wProgram = Window(), wUnducked = Window(), wCue = Window(), wOut = Window()
    private var reduction: Float = 0
    private var pendingCueOff = false

    /// Avisa en el hilo del audio cuando cambia la voz del Director (para el texto de la línea del Cue).
    public var onVoiceChange: (@Sendable (Bool) -> Void)?

    public init(sampleRate: Float, channels: Int, settings: CompressorSettings = .init()) {
        self.sampleRate = sampleRate
        self.channels = max(1, channels)
        cue = DriftRing(outRate: Double(sampleRate))
        limiter = ChromiumCompressor(sampleRate: sampleRate, channels: self.channels, settings: settings)
        downA = 1 - expf(-1 / (IFBTuning.duckDownTau * sampleRate))
        upA = 1 - expf(-1 / (IFBTuning.duckUpTau * sampleRate))
        cueBlock = Array(repeating: 0, count: 4096)
    }

    public var makeupDb: Float { limiter.makeupDb }

    /// Hay o no una pista del Director mezclada (CUE-15 a CUE-17). Al sacarla: sin duck y el Cue en cero.
    public func setCueConnected(_ on: Bool) {
        lock.with {
            if on { cueOn = true; pendingCueOff = false } else { pendingCueOff = true }
        }
        if !on { cue.reset() }
    }

    public func process(_ data: [UnsafeMutablePointer<Float>], frames: Int, scale: Float = 1) {
        guard frames > 0, !data.isEmpty else { return }
        let n = min(data.count, channels)
        let inv = 1 / scale
        let cueConnected: Bool = lock.with {
            if pendingCueOff { cueOn = false; pendingCueOff = false }
            return cueOn
        }

        if cueBlock.count < frames { cueBlock = Array(repeating: 0, count: frames) }
        var cueSumSq: Float = 0
        if cueConnected {
            cueBlock.withUnsafeMutableBufferPointer { b in
                cue.read(into: b.baseAddress!, count: frames)
                for i in 0..<frames { cueSumSq += b[i] * b[i] } // Cue a 1,0 (AUD-04)
            }
        }

        // Detector por tiempo (AUD-06 y C-12).
        let dt = Double(frames) / Double(sampleRate)
        let cueRms = cueConnected ? (cueSumSq / Float(frames)).squareRoot() : 0
        var newVoice = voice
        if cueConnected && cueRms >= IFBTuning.voiceRMS {
            signalTime += dt; silenceTime = 0
            if signalTime >= IFBTuning.voiceOn - 1e-6 { newVoice = true }
        } else {
            signalTime = 0; silenceTime += dt
            if silenceTime >= IFBTuning.voiceOff - 1e-6 || !cueConnected { newVoice = false }
        }
        if newVoice != voice {
            voice = newVoice
            onVoiceChange?(newVoice)
        }
        duckTarget = voice ? IFBTuning.duckGain : 1

        var wP = Window(), wU = Window(), wC = Window()
        for f in 0..<frames {
            gain += (duckTarget - gain) * (duckTarget < gain ? downA : upA) // como setTargetAtTime (C-05)
            let c = cueConnected ? cueBlock[f] : 0
            wC.add(c)
            for ch in 0..<n {
                let s = data[ch][f] * inv
                if ch == 0 { wU.add(s); wP.add(s * gain) }
                data[ch][f] = (s * gain + c) * scale
            }
        }
        limiter.process(data, frames: frames, scale: scale)
        var wO = Window()
        for f in 0..<frames { wO.add(data[0][f] * inv) }

        lock.tryWith {
            merge(&wProgram, wP); merge(&wUnducked, wU); merge(&wCue, wC); merge(&wOut, wO)
            reduction = min(reduction, limiter.reductionDb)
        }
    }

    private func merge(_ a: inout Window, _ b: Window) {
        a.sumSq += b.sumSq; a.count += b.count; a.peak = max(a.peak, b.peak)
    }

    /// Lee y reinicia los medidores. La pantalla la llama 30 veces por segundo.
    public func takeLevels() -> IFBLevels {
        lock.with {
            var l = IFBLevels()
            (l.programDb, l.programPeakDb) = wProgram.take()
            (l.programUnduckedDb, _) = wUnducked.take()
            (l.cueDb, l.cuePeakDb) = wCue.take()
            (l.outputDb, l.outputPeakDb) = wOut.take()
            l.reductionDb = reduction
            reduction = 0
            l.ducked = duckTarget < 1
            l.cueVoice = voice
            return l
        }
    }
}
