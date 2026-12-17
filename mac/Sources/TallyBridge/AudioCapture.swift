// Abre la entrada elegida para el IFB con la unidad de audio de Core Audio (AUHAL), sin pasar por la entrada
// por defecto del sistema ni por el procesamiento de voz (C-01, C-03). Toma exactamente el par de canales
// elegido (C-04: con un mapa de canales) y lo baja a mono como WebRTC, (L+R)/2. Corre a la frecuencia del
// dispositivo: no se le cambia nada a la interfaz de la consola, que puede estar usando otra app.
// Avisa cuando la entrada desaparece (D-01).

import AVFoundation
import AudioToolbox
import CoreAudio
import Foundation
import IFBDSP

enum CaptureError: Error {
    case notFound, denied, failed(String)

    var detail: String {
        switch self {
        case .notFound: return t("ui.ifbInputGone")
        case .denied: return t("ui.ifbMicDenied")
        case .failed(let s): return s
        }
    }
}

/// Medidor de la entrada sola, sin el duck ni el Cue: la barra clara del programa y el medidor con el IFB apagado.
struct InputMeter {
    var rmsDb: Float = -120
    var peakDb: Float = -120
}

final class AudioCapture: @unchecked Sendable {
    let choice: InputChoice
    private(set) var deviceID: AudioDeviceID = 0
    private(set) var sampleRate: Double = 0
    private var unit: AudioUnit?
    private var bufL: UnsafeMutablePointer<Float>?, bufR: UnsafeMutablePointer<Float>?
    private var mono: UnsafeMutablePointer<Float>?
    private let capacity = 8192
    private var channels = 1
    private var listListener: AudioObjectPropertyListenerBlock?
    private var aliveListener: AudioObjectPropertyListenerBlock?
    private var lost = false

    private let meterLock = os_unfair_lock_t.allocate(capacity: 1)
    private var sumSq: Double = 0, count = 0
    private var peak: Float = 0

    /// Lo que llega, en mono y a `sampleRate`. Lo llama el hilo de audio: no puede esperar ni reservar memoria.
    var onAudio: ((UnsafePointer<Float>, Int, Double) -> Void)?
    /// La entrada desapareció (desenchufada o apagada). En el hilo principal.
    var onLost: (@MainActor () -> Void)?

    init(choice: InputChoice) {
        self.choice = choice
        meterLock.initialize(to: os_unfair_lock())
    }

    deinit {
        stop()
        meterLock.deallocate()
    }

    static var permission: AVAuthorizationStatus { AVCaptureDevice.authorizationStatus(for: .audio) }

    /// Pide el permiso del micrófono si todavía no se decidió (IFB-18). Con el permiso negado macOS entrega
    /// silencio en vez de un error (C-02), así que hay que mirarlo antes de abrir.
    static func ensurePermission() async -> Bool {
        switch permission {
        case .authorized: return true
        case .notDetermined: return await AVCaptureDevice.requestAccess(for: .audio)
        default: return false
        }
    }

    func start() throws {
        guard Self.permission == .authorized else { throw CaptureError.denied }
        guard let dev = CoreAudioQuery.device(uid: choice.uid) else { throw CaptureError.notFound }
        deviceID = dev
        let devChannels = CoreAudioQuery.inputChannels(dev)
        guard devChannels >= choice.firstChannel else { throw CaptureError.notFound }
        channels = (choice.stereo && devChannels >= choice.firstChannel + 1) ? 2 : 1

        var desc = AudioComponentDescription(componentType: kAudioUnitType_Output, componentSubType: kAudioUnitSubType_HALOutput,
                                             componentManufacturer: kAudioUnitManufacturer_Apple, componentFlags: 0, componentFlagsMask: 0)
        guard let comp = AudioComponentFindNext(nil, &desc) else { throw CaptureError.failed("AUHAL") }
        var u: AudioUnit?
        try check(AudioComponentInstanceNew(comp, &u), "AudioComponentInstanceNew")
        guard let u else { throw CaptureError.failed("AUHAL") }
        unit = u

        var on: UInt32 = 1, off: UInt32 = 0
        try check(AudioUnitSetProperty(u, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Input, 1, &on, 4), "EnableIO in")
        try check(AudioUnitSetProperty(u, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Output, 0, &off, 4), "EnableIO out")
        var d = dev
        try check(AudioUnitSetProperty(u, kAudioOutputUnitProperty_CurrentDevice, kAudioUnitScope_Global, 0, &d,
                                       UInt32(MemoryLayout<AudioDeviceID>.size)), "CurrentDevice")

        // La frecuencia del dispositivo: AUHAL no la convierte en la entrada.
        var devFormat = AudioStreamBasicDescription()
        var size = UInt32(MemoryLayout<AudioStreamBasicDescription>.size)
        try check(AudioUnitGetProperty(u, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Input, 1, &devFormat, &size), "device format")
        sampleRate = devFormat.mSampleRate > 0 ? devFormat.mSampleRate : 48000

        var fmt = AudioStreamBasicDescription(mSampleRate: sampleRate, mFormatID: kAudioFormatLinearPCM,
                                              mFormatFlags: kAudioFormatFlagsNativeFloatPacked | kAudioFormatFlagIsNonInterleaved,
                                              mBytesPerPacket: 4, mFramesPerPacket: 1, mBytesPerFrame: 4,
                                              mChannelsPerFrame: UInt32(channels), mBitsPerChannel: 32, mReserved: 0)
        try check(AudioUnitSetProperty(u, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Output, 1, &fmt,
                                       UInt32(MemoryLayout<AudioStreamBasicDescription>.size)), "client format")
        // Canal 1 de la app = canal elegido del dispositivo (desde 0); canal 2 = el siguiente.
        var map: [Int32] = (0..<channels).map { Int32(choice.firstChannel - 1 + $0) }
        try check(AudioUnitSetProperty(u, kAudioOutputUnitProperty_ChannelMap, kAudioUnitScope_Output, 1, &map,
                                       UInt32(map.count * MemoryLayout<Int32>.size)), "ChannelMap")
        var maxFrames = UInt32(capacity)
        AudioUnitSetProperty(u, kAudioUnitProperty_MaximumFramesPerSlice, kAudioUnitScope_Global, 0, &maxFrames, 4)

        bufL = .allocate(capacity: capacity)
        bufR = .allocate(capacity: capacity)
        mono = .allocate(capacity: capacity)

        var cb = AURenderCallbackStruct(inputProc: { ref, flags, ts, bus, frames, _ in
            Unmanaged<AudioCapture>.fromOpaque(ref).takeUnretainedValue().render(flags, ts, bus, frames)
        }, inputProcRefCon: Unmanaged.passUnretained(self).toOpaque())
        try check(AudioUnitSetProperty(u, kAudioOutputUnitProperty_SetInputCallback, kAudioUnitScope_Global, 0, &cb,
                                       UInt32(MemoryLayout<AURenderCallbackStruct>.size)), "input callback")
        try check(AudioUnitInitialize(u), "AudioUnitInitialize")
        watch(dev)
        try check(AudioOutputUnitStart(u), "AudioOutputUnitStart")
    }

    func stop() {
        unwatch()
        if let u = unit {
            AudioOutputUnitStop(u)
            AudioUnitUninitialize(u)
            AudioComponentInstanceDispose(u)
            unit = nil
        }
        bufL?.deallocate(); bufR?.deallocate(); mono?.deallocate()
        bufL = nil; bufR = nil; mono = nil
    }

    private func check(_ st: OSStatus, _ what: String) throws {
        if st != noErr { stop(); throw CaptureError.failed("\(what) (\(st))") }
    }

    private func render(_ flags: UnsafeMutablePointer<AudioUnitRenderActionFlags>, _ ts: UnsafePointer<AudioTimeStamp>,
                        _ bus: UInt32, _ frames: UInt32) -> OSStatus {
        guard let u = unit, let l = bufL, let r = bufR, let m = mono, Int(frames) <= capacity else { return noErr }
        let n = Int(frames)
        let ablSize = MemoryLayout<AudioBufferList>.size + MemoryLayout<AudioBuffer>.size
        return withUnsafeTemporaryAllocation(byteCount: ablSize, alignment: MemoryLayout<AudioBufferList>.alignment) { raw in
            let abl = UnsafeMutableAudioBufferListPointer(raw.baseAddress!.assumingMemoryBound(to: AudioBufferList.self))
            abl.count = channels
            abl[0] = AudioBuffer(mNumberChannels: 1, mDataByteSize: frames * 4, mData: l)
            if channels == 2 { abl[1] = AudioBuffer(mNumberChannels: 1, mDataByteSize: frames * 4, mData: r) }
            let st = AudioUnitRender(u, flags, ts, bus, frames, abl.unsafeMutablePointer)
            guard st == noErr else { return st }
            var s2: Double = 0
            var pk: Float = 0
            if channels == 2 {
                for i in 0..<n { m[i] = (l[i] + r[i]) * 0.5 }
            } else {
                m.update(from: l, count: n)
            }
            for i in 0..<n { let v = m[i]; s2 += Double(v * v); pk = max(pk, abs(v)) }
            if os_unfair_lock_trylock(meterLock) {
                sumSq += s2; count += n; peak = max(peak, pk)
                os_unfair_lock_unlock(meterLock)
            }
            onAudio?(m, n, sampleRate)
            return noErr
        }
    }

    /// Lee y reinicia el medidor de la entrada.
    func takeMeter() -> InputMeter {
        os_unfair_lock_lock(meterLock)
        defer { sumSq = 0; count = 0; peak = 0; os_unfair_lock_unlock(meterLock) }
        guard count > 0 else { return InputMeter() }
        func db(_ x: Float) -> Float { x > 1e-6 ? 20 * log10f(x) : -120 }
        return InputMeter(rmsDb: db(Float((sumSq / Double(count)).squareRoot())), peakDb: db(peak))
    }

    // MARK: - Pérdida de la entrada (D-01)

    private func watch(_ dev: AudioDeviceID) {
        let gone: @Sendable () -> Void = { [weak self] in
            DispatchQueue.main.async {
                guard let self, !self.lost else { return }
                let alive = CoreAudioQuery.device(uid: self.choice.uid) != nil && CoreAudioQuery.isAlive(self.deviceID)
                if !alive { self.lost = true; MainActor.assumeIsolated { self.onLost?() } }
            }
        }
        let a: AudioObjectPropertyListenerBlock = { _, _ in gone() }
        let b: AudioObjectPropertyListenerBlock = { _, _ in gone() }
        var aliveAddr = AudioObjectPropertyAddress(mSelector: kAudioDevicePropertyDeviceIsAlive, mScope: kAudioObjectPropertyScopeGlobal,
                                                   mElement: kAudioObjectPropertyElementMain)
        var listAddr = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal,
                                                  mElement: kAudioObjectPropertyElementMain)
        AudioObjectAddPropertyListenerBlock(dev, &aliveAddr, nil, a)
        AudioObjectAddPropertyListenerBlock(AudioObjectID(kAudioObjectSystemObject), &listAddr, nil, b)
        aliveListener = a
        listListener = b
    }

    private func unwatch() {
        var aliveAddr = AudioObjectPropertyAddress(mSelector: kAudioDevicePropertyDeviceIsAlive, mScope: kAudioObjectPropertyScopeGlobal,
                                                   mElement: kAudioObjectPropertyElementMain)
        var listAddr = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal,
                                                  mElement: kAudioObjectPropertyElementMain)
        if let a = aliveListener { AudioObjectRemovePropertyListenerBlock(deviceID, &aliveAddr, nil, a) }
        if let b = listListener { AudioObjectRemovePropertyListenerBlock(AudioObjectID(kAudioObjectSystemObject), &listAddr, nil, b) }
        aliveListener = nil; listListener = nil
    }
}
