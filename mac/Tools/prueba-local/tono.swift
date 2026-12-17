// tono <uid-salida> <hz> <dBFS> <seg-encendido> <seg-apagado> <segundos>: tono senoidal a un dispositivo.
import AVFoundation
import AudioToolbox
let a = CommandLine.arguments
let uid = a[1], hz = Double(a[2])!, db = Double(a[3])!, on = Double(a[4])!, off = Double(a[5])!, total = Double(a[6])!
func deviceID(_ uid: String) -> AudioDeviceID? {
    var a = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
    var size: UInt32 = 0; AudioObjectGetPropertyDataSize(AudioObjectID(kAudioObjectSystemObject), &a, 0, nil, &size)
    var ids = [AudioObjectID](repeating: 0, count: Int(size)/4)
    AudioObjectGetPropertyData(AudioObjectID(kAudioObjectSystemObject), &a, 0, nil, &size, &ids)
    for id in ids {
        var u = AudioObjectPropertyAddress(mSelector: kAudioDevicePropertyDeviceUID, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
        var s: CFString = "" as CFString; var sz = UInt32(MemoryLayout<CFString>.size)
        AudioObjectGetPropertyData(id, &u, 0, nil, &sz, &s)
        if (s as String) == uid { return id }
    }
    return nil
}
guard var dev = deviceID(uid) else { print("no existe \(uid)"); exit(1) }
let engine = AVAudioEngine()
let au = engine.outputNode.audioUnit!
let st = AudioUnitSetProperty(au, kAudioOutputUnitProperty_CurrentDevice, kAudioUnitScope_Global, 0, &dev, UInt32(MemoryLayout<AudioDeviceID>.size))
if st != noErr { print("no pude elegir la salida: \(st)"); exit(1) }
let rate = engine.outputNode.outputFormat(forBus: 0).sampleRate
let fmt = AVAudioFormat(standardFormatWithSampleRate: rate, channels: 1)!
let amp = Float(pow(10, db / 20) * sqrt(2.0))   // RMS de la senoidal = db
var phase = 0.0, t = 0.0
let src = AVAudioSourceNode(format: fmt) { _, _, frames, abl in
    let buf = UnsafeMutableAudioBufferListPointer(abl)
    let p = buf[0].mData!.assumingMemoryBound(to: Float.self)
    for i in 0..<Int(frames) {
        let cyc = (on + off) > 0 ? t.truncatingRemainder(dividingBy: on + off) : 0
        p[i] = (off == 0 || cyc < on) ? amp * Float(sin(phase)) : 0
        phase += 2 * .pi * hz / rate; if phase > 2 * .pi { phase -= 2 * .pi }
        t += 1 / rate
    }
    for j in 1..<buf.count { memcpy(buf[j].mData, buf[0].mData, Int(buf[j].mDataByteSize)) }
    return noErr
}
engine.attach(src)
engine.connect(src, to: engine.mainMixerNode, format: fmt)
engine.mainMixerNode.outputVolume = 1
do { try engine.start() } catch { print("no arrancó: \(error)"); exit(1) }
print("tono \(hz) Hz a \(db) dBFS en \(uid) (\(Int(rate)) Hz)")
Thread.sleep(forTimeInterval: total)
engine.stop()
