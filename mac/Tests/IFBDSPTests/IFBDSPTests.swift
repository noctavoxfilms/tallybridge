import Foundation
import Testing
@testable import IFBDSP

private let sr: Float = 48000

/// Un seno de `db` dBFS (de pico) y `hz`, `n` muestras, desde la fase `start`.
private func sine(_ db: Float, _ n: Int, hz: Float = 440, start: Int = 0, rate: Float = sr) -> [Float] {
    let a = powf(10, db / 20)
    return (0..<n).map { a * sinf(2 * .pi * hz * Float($0 + start) / rate) }
}

private func rmsDb(_ x: ArraySlice<Float>) -> Float {
    let s = x.reduce(Float(0)) { $0 + $1 * $1 }
    return 20 * log10f((s / Float(x.count)).squareRoot())
}

private func peakDb(_ x: ArraySlice<Float>) -> Float { 20 * log10f(x.map(abs).max() ?? 0) }

/// Pasa `x` (mono) por el compresor en bloques de 10 ms.
private func compress(_ x: [Float], _ c: ChromiumCompressor, block: Int = 480, scale: Float = 1) -> [Float] {
    var y = x.map { $0 * scale }
    var i = 0
    while i < y.count {
        let n = min(block, y.count - i)
        y.withUnsafeMutableBufferPointer { b in c.process([b.baseAddress! + i], frames: n, scale: scale) }
        i += n
    }
    return y.map { $0 / scale }
}

@Suite struct Limitador {
    // Anexo A del inventario: la curva calculada con el algoritmo de Chromium.
    @Test(arguments: [
        (Float(-40), Float(-39.3)), (-20, -19.3), (-10, -9.3), (-6, -5.3), (-3, -2.3),
        (0, -0.45), (3, 0.1), (6, 0.4), (12, 0.9),
    ])
    func curvaEstatica(entrada: Float, salida: Float) {
        let c = ChromiumCompressor(sampleRate: sr, channels: 1)
        #expect(abs(c.staticCurveDb(entrada) - salida) < 0.15, "\(entrada) dB → \(c.staticCurveDb(entrada))")
    }

    @Test func compensacion() {
        let c = ChromiumCompressor(sampleRate: sr, channels: 1)
        #expect(abs(c.makeupDb - 0.68) < 0.05, "\(c.makeupDb)")
    }

    @Test func nivelBajoPasaConLaCompensacionY6msDeRetardo() {
        let c = ChromiumCompressor(sampleRate: sr, channels: 1)
        let x = sine(-20, 48000)
        let y = compress(x, c)
        #expect(abs(rmsDb(y[24000...]) - (rmsDb(x[24000...]) + c.makeupDb)) < 0.1)
        // 6 ms = 288 muestras de anticipación: la salida es la entrada corrida.
        let g = powf(10, c.makeupDb / 20)
        for i in 30000..<30010 { #expect(abs(y[i] - x[i - 288] * g) < 1e-4) }
    }

    @Test func nivelAltoQuedaCercaDeCero() {
        let c = ChromiumCompressor(sampleRate: sr, channels: 1)
        let y = compress(sine(6, 48000), c)
        let p = peakDb(y[24000...])
        #expect(p < 1.5 && p > -3, "pico \(p) dBFS con +6 de entrada")
    }

    @Test func escala16BitsDaLoMismo() {
        let a = compress(sine(3, 9600), ChromiumCompressor(sampleRate: sr, channels: 1))
        let b = compress(sine(3, 9600), ChromiumCompressor(sampleRate: sr, channels: 1), scale: 32768)
        for i in stride(from: 0, to: 9600, by: 97) { #expect(abs(a[i] - b[i]) < 1e-4) }
    }

    @Test func bloquesDeCualquierLargo() {
        // 441 muestras (10 ms a 44,1 kHz) no es múltiplo de 32: debe dar lo mismo que de a 32.
        let x = sine(6, 44100, rate: 44100)
        let a = compress(x, ChromiumCompressor(sampleRate: 44100, channels: 1), block: 441)
        let b = compress(x, ChromiumCompressor(sampleRate: 44100, channels: 1), block: 32)
        for i in stride(from: 0, to: 44100, by: 101) { #expect(abs(a[i] - b[i]) < 1e-5) }
    }
}

/// Mezcla `seconds` de programa (seno de −20 dBFS) con un Cue que escribe `cue(t)` cada 10 ms.
private func run(_ m: IFBMixer, seconds: Double, cue: ((Double) -> [Float]?)? = nil,
                 every: ((Double, IFBLevels) -> Void)? = nil) {
    var t = 0.0, start = 0
    while t < seconds {
        if let c = cue?(t) { c.withUnsafeBufferPointer { m.cue.write($0.baseAddress!, count: $0.count, rate: 48000) } }
        var x = sine(-20, 480, start: start)
        x.withUnsafeMutableBufferPointer { m.process([$0.baseAddress!], frames: 480) }
        start += 480
        t += 0.01
        every?(t, m.takeLevels())
    }
}

@Suite struct Mezcla {
    @Test func sinCueElProgramaVaA0dB() {
        let m = IFBMixer(sampleRate: sr, channels: 1)
        var last = IFBLevels()
        run(m, seconds: 0.5, every: { _, l in last = l })
        #expect(abs(last.programDb - (-23.01)) < 0.1, "\(last.programDb)") // RMS de un seno de −20 de pico
        #expect(!last.ducked && last.cueDb == -120)
    }

    @Test func elDirectorHablaYElProgramaBaja12dB() {
        let m = IFBMixer(sampleRate: sr, channels: 1)
        m.setCueConnected(true)
        var duckAt: Double?, releaseAt: Double?, ducked = IFBLevels(), back = IFBLevels()
        var cueStart = 0
        run(m, seconds: 2.0, cue: { t in
            guard t < 1.0 else { return nil } // habla un segundo
            defer { cueStart += 480 }
            return sine(-20, 480, hz: 300, start: cueStart)
        }, every: { t, l in
            if l.ducked && duckAt == nil { duckAt = t }
            if t > 0.4 && t < 0.9 { ducked = l }
            if duckAt != nil && !l.ducked && releaseAt == nil && t > 1 { releaseAt = t }
            if t > 1.9 { back = l }
        })
        // 40 ms de espera del buffer + 30 ms de voz seguida.
        #expect(duckAt != nil && duckAt! >= 0.06 && duckAt! <= 0.09, "duck a los \(duckAt ?? -1) s")
        #expect(abs(ducked.programDb - ducked.programUnduckedDb + 12) < 0.2, "\(ducked.programDb) vs \(ducked.programUnduckedDb)")
        #expect(ducked.cueVoice && ducked.cueDb > -30)
        // Suelta 250 ms después de que se acaba la voz (más lo que quedaba en el buffer).
        #expect(releaseAt != nil && releaseAt! >= 1.25 && releaseAt! <= 1.35, "suelta a los \(releaseAt ?? -1) s")
        #expect(abs(back.programDb - back.programUnduckedDb) < 0.05)
    }

    @Test func unCueMudoNoBajaElPrograma() {
        let m = IFBMixer(sampleRate: sr, channels: 1)
        m.setCueConnected(true)
        var any = false, s = 0
        run(m, seconds: 1.0, cue: { _ in defer { s += 480 }; return sine(-50, 480, start: s) }) { _, l in any = any || l.ducked }
        #expect(!any) // −50 dBFS de pico queda bajo los −44 dBFS RMS
    }

    @Test func sacarElCueVuelveSinDuck() {
        let m = IFBMixer(sampleRate: sr, channels: 1)
        m.setCueConnected(true)
        var s = 0
        run(m, seconds: 0.3, cue: { _ in defer { s += 480 }; return sine(-10, 480, start: s) })
        m.setCueConnected(false)
        var last = IFBLevels()
        run(m, seconds: 0.5, every: { _, l in last = l })
        #expect(!last.ducked && !last.cueVoice && last.cueDb == -120)
        #expect(abs(last.programDb - last.programUnduckedDb) < 0.05)
    }

    @Test func avisaCuandoCambiaLaVoz() {
        let m = IFBMixer(sampleRate: sr, channels: 1)
        final class Box: @unchecked Sendable { var v: [Bool] = [] }
        let box = Box()
        m.onVoiceChange = { box.v.append($0) }
        m.setCueConnected(true)
        var s = 0
        run(m, seconds: 1.0, cue: { t in guard t < 0.4 else { return nil }; defer { s += 480 }; return sine(-20, 480, start: s) })
        #expect(box.v == [true, false])
    }
}

@Suite struct BufferEntreRelojes {
    private func block(_ v: Float, _ n: Int = 480) -> [Float] { [Float](repeating: v, count: n) }

    @Test func esperaSeVaciaYTiraLoViejo() {
        let r = DriftRing(outRate: 48000)
        var out = [Float](repeating: 1, count: 480)
        block(0.5).withUnsafeBufferPointer { r.write($0.baseAddress!, count: 480, rate: 48000) }
        #expect(r.read(into: &out, count: 480) == 0) // 10 ms < 40 ms: todavía espera
        #expect(out.allSatisfy { $0 == 0 })
        for _ in 0..<3 { block(0.5).withUnsafeBufferPointer { r.write($0.baseAddress!, count: 480, rate: 48000) } }
        #expect(r.read(into: &out, count: 480) == 480)
        #expect(out.allSatisfy { abs($0 - 0.5) < 1e-6 })
        // Nunca junta más de 200 ms: tira lo viejo y se queda con 40.
        for _ in 0..<100 { block(0.5).withUnsafeBufferPointer { r.write($0.baseAddress!, count: 480, rate: 48000) } }
        #expect(r.bufferedSeconds <= 0.2001)
        // Se queda sin audio a mitad de un bloque: vuelve a esperar 40 ms.
        while r.bufferedSeconds > 0.001 { r.read(into: &out, count: 480) }
        #expect(r.read(into: &out, count: 480) == 0)
        block(0.5).withUnsafeBufferPointer { r.write($0.baseAddress!, count: 480, rate: 48000) }
        #expect(r.read(into: &out, count: 480) == 0)
    }

    @Test(arguments: [(44100.0, 48000.0), (48000.0, 44100.0), (96000.0, 48000.0)])
    func cambiaLaFrecuencia(entrada: Double, salida: Double) {
        let r = DriftRing(outRate: salida)
        let inBlock = Int(entrada / 100), outBlock = Int(salida / 100)
        let x = sine(-6, inBlock * 100, hz: 1000, rate: Float(entrada))
        var y: [Float] = []
        var out = [Float](repeating: 0, count: outBlock)
        for k in 0..<100 {
            x[(k * inBlock)..<((k + 1) * inBlock)].withUnsafeBufferPointer { r.write($0.baseAddress!, count: inBlock, rate: entrada) }
            if r.read(into: &out, count: outBlock) == outBlock { y += out }
        }
        // 1000 Hz: 2000 cruces por cero por segundo, a la frecuencia de salida.
        var z = 0
        for i in 1..<y.count where (y[i - 1] < 0) != (y[i] < 0) { z += 1 }
        let expected = Double(y.count) / salida * 2000
        #expect(y.count > outBlock * 90)
        #expect(abs(Double(z) - expected) <= 3, "\(z) cruces, esperaba \(expected)")
    }

    /// Dos relojes que no coinciden por `ppm`: el buffer no se vacía ni se llena durante 10 minutos.
    @Test(arguments: [500.0, -500.0, 80.0])
    func corrigeLaDeriva(ppm: Double) {
        let r = DriftRing(outRate: 48000)
        let writeRate = 48000 * (1 + ppm / 1e6) // muestras que llegan por segundo de reloj de lectura
        var written = 0.0, writtenInt = 0
        var out = [Float](repeating: 0, count: 480)
        var lows = 0, minFill = 1.0, maxFill = 0.0
        let chunk = [Float](repeating: 0.25, count: 600)
        for tick in 0..<60000 { // 10 ms por vuelta
            written += writeRate / 100
            let n = Int(written) - writtenInt
            writtenInt += n
            chunk.withUnsafeBufferPointer { r.write($0.baseAddress!, count: n, rate: 48000) }
            let got = r.read(into: &out, count: 480)
            if tick > 10 {
                if got < 480 { lows += 1 }
                minFill = min(minFill, r.bufferedSeconds); maxFill = max(maxFill, r.bufferedSeconds)
            }
        }
        #expect(lows == 0, "se vació \(lows) veces")
        #expect(minFill > 0.015 && maxFill < 0.090, "entre \(minFill) y \(maxFill) s")
    }
}
