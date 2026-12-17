// Las entradas de audio de la Mac para el IFB (inventario IFB-09 a IFB-17 y C-01), leídas de Core Audio:
// nombre, UID (el id estable: sobrevive a desenchufar y volver a enchufar), canales y tipo. Avisa cuando
// cambia la lista y cuando la entrada en uso desaparece (D-01: la 1.5 seguía «ACTIVA» publicando silencio).

import CoreAudio
import Foundation

struct AudioInput: Identifiable, Hashable {
    let uid: String
    let deviceID: AudioDeviceID
    let name: String
    let channels: Int
    let transport: UInt32
    var id: String { uid }

    var isVirtual: Bool { transport == kAudioDeviceTransportTypeVirtual || transport == kAudioDeviceTransportTypeAggregate }
    var isBuiltIn: Bool { transport == kAudioDeviceTransportTypeBuiltIn }
    /// Micrófonos de una persona: el de la Mac, el del iPhone (Continuidad) o unos audífonos Bluetooth.
    /// Ninguno lleva el programa.
    var isPersonalMic: Bool {
        isBuiltIn || transport == kAudioDeviceTransportTypeContinuityCaptureWired
            || transport == kAudioDeviceTransportTypeContinuityCaptureWireless
            || transport == kAudioDeviceTransportTypeBluetooth || transport == kAudioDeviceTransportTypeBluetoothLE
    }

    /// Si parece la salida USB de una switcher (por el nombre que da el fabricante).
    var looksLikeSwitcher: Bool {
        let n = name.lowercased()
        return ["osee", "gostream", "atem", "blackmagic", "rgblink", "avmatrix", "roland", "tricaster"].contains { n.contains($0) }
    }
}

/// Qué parte de una entrada se usa: los canales `first` y `first+1` (o uno solo si la entrada es mono).
struct InputChoice: Hashable, Codable {
    var uid: String
    var name: String
    var firstChannel: Int // desde 1
    var stereo: Bool
}

enum CoreAudioQuery {
    static func prop<T>(_ obj: AudioObjectID, _ sel: AudioObjectPropertySelector,
                        scope: AudioObjectPropertyScope = kAudioObjectPropertyScopeGlobal, _ empty: T) -> T? {
        var addr = AudioObjectPropertyAddress(mSelector: sel, mScope: scope, mElement: kAudioObjectPropertyElementMain)
        var size = UInt32(MemoryLayout<T>.size)
        var v = empty
        let st = withUnsafeMutablePointer(to: &v) { AudioObjectGetPropertyData(obj, &addr, 0, nil, &size, $0) }
        return st == noErr ? v : nil
    }

    static func string(_ obj: AudioObjectID, _ sel: AudioObjectPropertySelector) -> String? {
        var addr = AudioObjectPropertyAddress(mSelector: sel, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
        var size = UInt32(MemoryLayout<CFString?>.size)
        var s: Unmanaged<CFString>?
        let st = withUnsafeMutablePointer(to: &s) { AudioObjectGetPropertyData(obj, &addr, 0, nil, &size, $0) }
        guard st == noErr, let v = s?.takeRetainedValue() else { return nil }
        return v as String
    }

    static func inputChannels(_ dev: AudioDeviceID) -> Int {
        var addr = AudioObjectPropertyAddress(mSelector: kAudioDevicePropertyStreamConfiguration,
                                              mScope: kAudioDevicePropertyScopeInput, mElement: kAudioObjectPropertyElementMain)
        var size: UInt32 = 0
        guard AudioObjectGetPropertyDataSize(dev, &addr, 0, nil, &size) == noErr, size > 0 else { return 0 }
        let raw = UnsafeMutableRawPointer.allocate(byteCount: Int(size), alignment: MemoryLayout<AudioBufferList>.alignment)
        defer { raw.deallocate() }
        guard AudioObjectGetPropertyData(dev, &addr, 0, nil, &size, raw) == noErr else { return 0 }
        let list = UnsafeMutableAudioBufferListPointer(raw.assumingMemoryBound(to: AudioBufferList.self))
        return list.reduce(0) { $0 + Int($1.mNumberChannels) }
    }

    static func devices() -> [AudioDeviceID] {
        var addr = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
        var size: UInt32 = 0
        guard AudioObjectGetPropertyDataSize(AudioObjectID(kAudioObjectSystemObject), &addr, 0, nil, &size) == noErr else { return [] }
        var ids = [AudioDeviceID](repeating: 0, count: Int(size) / MemoryLayout<AudioDeviceID>.size)
        guard AudioObjectGetPropertyData(AudioObjectID(kAudioObjectSystemObject), &addr, 0, nil, &size, &ids) == noErr else { return [] }
        return ids
    }

    /// Todas las entradas, en el orden del sistema (IFB-09).
    static func inputs() -> [AudioInput] {
        devices().compactMap { id in
            let ch = inputChannels(id)
            guard ch > 0, let uid = string(id, kAudioDevicePropertyDeviceUID) else { return nil }
            let name = string(id, kAudioObjectPropertyName) ?? ""
            let transport: UInt32 = prop(id, kAudioDevicePropertyTransportType, 0) ?? 0
            return AudioInput(uid: uid, deviceID: id, name: name, channels: ch, transport: transport)
        }
    }

    static func device(uid: String) -> AudioDeviceID? { inputs().first { $0.uid == uid }?.deviceID }

    static func isAlive(_ dev: AudioDeviceID) -> Bool {
        let v: UInt32 = prop(dev, kAudioDevicePropertyDeviceIsAlive, 0) ?? 0
        return v != 0
    }
}

/// Mira la lista de dispositivos y avisa en el hilo principal cuando cambia.
final class AudioDeviceWatcher {
    private var block: AudioObjectPropertyListenerBlock?
    private var addr = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)

    init(_ onChange: @escaping @MainActor () -> Void) {
        let b: AudioObjectPropertyListenerBlock = { _, _ in Task { @MainActor in onChange() } }
        block = b
        AudioObjectAddPropertyListenerBlock(AudioObjectID(kAudioObjectSystemObject), &addr, DispatchQueue.main, b)
    }

    deinit {
        if let b = block { AudioObjectRemovePropertyListenerBlock(AudioObjectID(kAudioObjectSystemObject), &addr, DispatchQueue.main, b) }
    }
}
