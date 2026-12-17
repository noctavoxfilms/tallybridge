// El limitador del IFB: el compresor de Chromium (DynamicsCompressorKernel, de WebKit/Blink, licencia
// tipo BSD) llevado a Swift, para que el retorno suene igual que en la 1.5.15 (Anexo C, C-06 del
// inventario). Mismos valores que la 1.5: umbral −3 dB, rodilla 6 dB, relación 12:1, ataque 3 ms,
// liberación 250 ms, 6 ms de anticipación y la liberación que se adapta al material.
//
// Copyright (C) 2011 Google Inc. All rights reserved. (algoritmo original)
// Redistribution and use in source and binary forms, with or without modification, are permitted
// provided that the following conditions are met: (1) Redistributions of source code must retain the
// above copyright notice, this list of conditions and the following disclaimer. (2) Redistributions in
// binary form must reproduce the above copyright notice, this list of conditions and the following
// disclaimer in the documentation and/or other materials provided with the distribution. (3) Neither
// the name of Apple Computer, Inc. ("Apple") nor the names of its contributors may be used to endorse or
// promote products derived from this software without specific prior written permission.
// THIS SOFTWARE IS PROVIDED BY APPLE AND ITS CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES,
// INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR
// PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL APPLE OR ITS CONTRIBUTORS BE LIABLE FOR ANY DIRECT,
// INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO,
// PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
// HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
// (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED
// OF THE POSSIBILITY OF SUCH DAMAGE.

import Foundation

public struct CompressorSettings: Sendable, Equatable {
    public var thresholdDb: Float = -3
    public var kneeDb: Float = 6
    public var ratio: Float = 12
    public var attack: Float = 0.003
    public var release: Float = 0.25
    public var preDelay: Float = 0.006
    public var postGainDb: Float = 0
    // Liberación adaptativa: fracción de la liberación con −15, −10, −5 y 0 dB de compresión.
    public var releaseZones: (Float, Float, Float, Float) = (0.09, 0.16, 0.42, 0.98)
    public init() {}
    public static func == (a: Self, b: Self) -> Bool {
        a.thresholdDb == b.thresholdDb && a.kneeDb == b.kneeDb && a.ratio == b.ratio && a.attack == b.attack
            && a.release == b.release && a.preDelay == b.preDelay && a.postGainDb == b.postGainDb
            && a.releaseZones == b.releaseZones
    }
}

@inline(__always) func dbToLinear(_ db: Float) -> Float { powf(10, 0.05 * db) }
@inline(__always) func linearToDb(_ x: Float) -> Float { 20 * log10f(x) }

/// Compresor de Chromium. No es seguro para usar desde dos hilos: lo usa solo el hilo del audio.
public final class ChromiumCompressor {
    public let sampleRate: Float
    public let settings: CompressorSettings
    private let channels: Int

    // Curva estática
    private var linearThreshold: Float = 0
    private var slope: Float = 0
    private var kneeThresholdDb: Float = 0
    private var kneeThreshold: Float = 0
    private var ykneeThresholdDb: Float = 0
    private var k: Float = 0

    // Envolvente
    private var detectorAverage: Float = 0
    private var compressorGain: Float = 1
    private var maxAttackCompressionDiffDb: Float = -1
    private var envelopeRate: Float = 1
    private var scaledDesiredGain: Float = 1
    private var divisionPos = 0
    private static let divisionFrames = 32

    // Liberación
    private let attackFrames: Float
    private let satReleaseFrames: Float
    private let kA, kB, kC, kD, kE: Float

    // Anticipación
    private static let maxPreDelayFrames = 1024
    private static let mask = maxPreDelayFrames - 1
    private var delay: [[Float]]
    private var readIndex = 0
    private var writeIndex = 0

    /// Lo que redujo la última vez, en dB (0 o negativo). Solo informativo.
    public private(set) var reductionDb: Float = 0

    public init(sampleRate: Float, channels: Int, settings: CompressorSettings = .init()) {
        self.sampleRate = sampleRate
        self.settings = settings
        self.channels = max(1, channels)
        delay = Array(repeating: Array(repeating: 0, count: Self.maxPreDelayFrames), count: self.channels)
        var preFrames = Int(settings.preDelay * sampleRate)
        preFrames = min(max(preFrames, 0), Self.maxPreDelayFrames - 1)
        readIndex = (writeIndex - preFrames) & Self.mask

        attackFrames = max(0.001, settings.attack) * sampleRate
        satReleaseFrames = 0.0025 * sampleRate
        let releaseFrames = sampleRate * settings.release
        let y1 = releaseFrames * settings.releaseZones.0
        let y2 = releaseFrames * settings.releaseZones.1
        let y3 = releaseFrames * settings.releaseZones.2
        let y4 = releaseFrames * settings.releaseZones.3
        // Polinomio de 4.º grado que pasa por (0,y1) (1,y2) (2,y3) (3,y4), como en Chromium.
        kA = 0.9999999999999998 * y1 + 1.8432219684323923e-16 * y2 - 1.9373394351676423e-16 * y3 + 8.824516011816245e-18 * y4
        kB = -1.5788320352845888 * y1 + 2.3305837032074286 * y2 - 0.9141194204840429 * y3 + 0.1623677525612032 * y4
        kC = 0.5334142869106424 * y1 - 1.272736789213631 * y2 + 0.9258856042207512 * y3 - 0.18656310191776226 * y4
        kD = 0.08783463138207234 * y1 - 0.1694162967925622 * y2 + 0.08588057951595272 * y3 - 0.00429891410546283 * y4
        kE = -0.042416883008123074 * y1 + 0.1115693827987602 * y2 - 0.09764676325265872 * y3 + 0.028494263462021576 * y4

        setupCurve()
        // Ganancia de compensación: 1 / curva(1), suavizada con ^0,6 (afinación de Chromium).
        let fullRangeGain = saturate(1)
        let makeup = powf(1 / fullRangeGain, 0.6)
        mlg = dbToLinear(settings.postGainDb) * makeup
    }
    private var mlg: Float = 1
    /// La compensación fija que aplica a todo, en dB (≈ +0,68 con los valores de la 1.5).
    public var makeupDb: Float { linearToDb(mlg) }

    // MARK: curva estática

    private func kneeCurve(_ x: Float, _ k: Float) -> Float {
        if x < linearThreshold { return x }
        return linearThreshold + (1 - expf(-k * (x - linearThreshold))) / k
    }

    private func saturate(_ x: Float) -> Float {
        if x < kneeThreshold { return kneeCurve(x, k) }
        let xDb = linearToDb(x)
        let yDb = ykneeThresholdDb + slope * (xDb - kneeThresholdDb)
        return dbToLinear(yDb)
    }

    private func slopeAt(_ x: Float, _ k: Float) -> Float {
        if x < linearThreshold { return 1 }
        let x2 = x * 1.001
        let xDb = linearToDb(x), x2Db = linearToDb(x2)
        let yDb = linearToDb(kneeCurve(x, k)), y2Db = linearToDb(kneeCurve(x2, k))
        return (y2Db - yDb) / (x2Db - xDb)
    }

    private func kAtSlope(_ desired: Float) -> Float {
        let x = dbToLinear(settings.thresholdDb + settings.kneeDb)
        var minK: Float = 0.1, maxK: Float = 10000, k: Float = 5
        for _ in 0..<15 {
            if slopeAt(x, k) < desired { maxK = k } else { minK = k }
            k = sqrtf(minK * maxK)
        }
        return k
    }

    private func setupCurve() {
        linearThreshold = dbToLinear(settings.thresholdDb)
        slope = 1 / settings.ratio
        k = kAtSlope(slope)
        kneeThresholdDb = settings.thresholdDb + settings.kneeDb
        kneeThreshold = dbToLinear(kneeThresholdDb)
        ykneeThresholdDb = linearToDb(kneeCurve(kneeThreshold, k))
    }

    /// La curva estática (sin envolvente), para las pruebas: entrada → salida en dB, con la compensación.
    public func staticCurveDb(_ inputDb: Float) -> Float {
        let x = dbToLinear(inputDb)
        return linearToDb(saturate(x) * mlg)
    }

    // MARK: envolvente

    private func startDivision() {
        if detectorAverage.isNaN || detectorAverage.isInfinite { detectorAverage = 1 }
        let desiredGain = detectorAverage
        scaledDesiredGain = asinf(desiredGain) / (Float.pi / 2)
        let isReleasing = scaledDesiredGain > compressorGain
        var diffDb = linearToDb(compressorGain / scaledDesiredGain)
        if isReleasing {
            maxAttackCompressionDiffDb = -1
            if diffDb.isNaN || diffDb.isInfinite { diffDb = -1 }
            var x = min(0, max(-12, diffDb))
            x = 0.25 * (x + 12)
            let x2 = x * x, x3 = x2 * x, x4 = x2 * x2
            let releaseFrames = kA + kB * x + kC * x2 + kD * x3 + kE * x4
            envelopeRate = dbToLinear(5 / releaseFrames)
        } else {
            if diffDb.isNaN || diffDb.isInfinite { diffDb = 1 }
            if maxAttackCompressionDiffDb == -1 || maxAttackCompressionDiffDb < diffDb {
                maxAttackCompressionDiffDb = diffDb
            }
            let eff = max(0.5, maxAttackCompressionDiffDb)
            envelopeRate = 1 - powf(0.25 / eff, 1 / attackFrames)
        }
    }

    /// Procesa en el lugar. `channelData[c]` apunta a `frames` muestras del canal c. `scale` es el valor
    /// del fondo de escala (1 para muestras de −1 a 1; 32768 si vienen en la escala de 16 bits).
    public func process(_ channelData: [UnsafeMutablePointer<Float>], frames: Int, scale: Float = 1) {
        let n = min(channelData.count, channels)
        let inv = 1 / scale
        var minGain: Float = 1
        for f in 0..<frames {
            if divisionPos == 0 { startDivision() }
            divisionPos = (divisionPos + 1) % Self.divisionFrames

            var peak: Float = 0
            for c in 0..<n {
                let s = channelData[c][f] * inv
                delay[c][writeIndex] = s
                peak = max(peak, abs(s))
            }
            let shaped = saturate(peak)
            let attenuation: Float = peak <= 0.0001 ? 1 : shaped / peak
            let attenuationDb = max(2, -linearToDb(attenuation))
            let satReleaseRate = dbToLinear(attenuationDb / satReleaseFrames) - 1
            let rate: Float = attenuation > detectorAverage ? satReleaseRate : 1
            detectorAverage += (attenuation - detectorAverage) * rate
            detectorAverage = min(1, detectorAverage)
            if detectorAverage.isNaN || detectorAverage.isInfinite { detectorAverage = 1 }

            if envelopeRate < 1 {
                compressorGain += (scaledDesiredGain - compressorGain) * envelopeRate
            } else {
                compressorGain = min(1, compressorGain * envelopeRate)
            }
            let warped = sinf(Float.pi / 2 * compressorGain)
            minGain = min(minGain, warped)
            let total = mlg * warped
            for c in 0..<n {
                channelData[c][f] = delay[c][readIndex] * total * scale
            }
            readIndex = (readIndex + 1) & Self.mask
            writeIndex = (writeIndex + 1) & Self.mask
        }
        if abs(detectorAverage) < 1e-30 { detectorAverage = 0 }
        if abs(compressorGain) < 1e-30 { compressorGain = 0 }
        reductionDb = linearToDb(minGain)
    }
}
