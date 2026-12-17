import CoreAudio
func prop<T>(_ id: AudioObjectID, _ sel: AudioObjectPropertySelector, _ scope: AudioObjectPropertyScope = kAudioObjectPropertyScopeGlobal, _ v: T) -> T {
    var a = AudioObjectPropertyAddress(mSelector: sel, mScope: scope, mElement: kAudioObjectPropertyElementMain)
    var val = v; var size = UInt32(MemoryLayout<T>.size)
    AudioObjectGetPropertyData(id, &a, 0, nil, &size, &val); return val
}
func chans(_ id: AudioObjectID, _ scope: AudioObjectPropertyScope) -> Int {
    var a = AudioObjectPropertyAddress(mSelector: kAudioDevicePropertyStreamConfiguration, mScope: scope, mElement: kAudioObjectPropertyElementMain)
    var size: UInt32 = 0; AudioObjectGetPropertyDataSize(id, &a, 0, nil, &size)
    let p = UnsafeMutableRawPointer.allocate(byteCount: Int(size), alignment: 16); defer { p.deallocate() }
    AudioObjectGetPropertyData(id, &a, 0, nil, &size, p)
    let l = UnsafeMutableAudioBufferListPointer(p.assumingMemoryBound(to: AudioBufferList.self))
    return l.reduce(0) { $0 + Int($1.mNumberChannels) }
}
var a = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
var size: UInt32 = 0; AudioObjectGetPropertyDataSize(AudioObjectID(kAudioObjectSystemObject), &a, 0, nil, &size)
var ids = [AudioObjectID](repeating: 0, count: Int(size)/4)
AudioObjectGetPropertyData(AudioObjectID(kAudioObjectSystemObject), &a, 0, nil, &size, &ids)
for id in ids {
    let name = prop(id, kAudioObjectPropertyName, kAudioObjectPropertyScopeGlobal, "" as CFString) as String
    let uid = prop(id, kAudioDevicePropertyDeviceUID, kAudioObjectPropertyScopeGlobal, "" as CFString) as String
    let rate = prop(id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, Float64(0))
    print("\(name) | uid=\(uid) | in=\(chans(id, kAudioObjectPropertyScopeInput)) out=\(chans(id, kAudioObjectPropertyScopeOutput)) | \(Int(rate)) Hz")
}
