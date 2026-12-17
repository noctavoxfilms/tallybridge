// El Cue privado del Director (inventario CUE-01 a CUE-19): sala `<sala>-ifb-cue`, una sola pista
// suscrita (la del Director que tiene el lease) y nunca reproducida en la Mac: va directo a la mezcla.

import Foundation
import IFBDSP
import LiveKit

@MainActor
final class CueLink {
    private(set) var connected = false
    private(set) var director: String?
    private(set) var mixed = false

    private let mixer: IFBMixer
    private let renderer: CueRenderer
    private var room: Room?
    private var events: RoomEvents?
    private var trackName = IFBNames.cueTrack
    private var running = false
    private var gen = 0
    private var task: Task<Void, Never>?
    private var track: RemoteAudioTrack?

    init(mixer: IFBMixer) {
        self.mixer = mixer
        renderer = CueRenderer(ring: mixer.cue)
    }

    func start() {
        guard !running else { return }
        running = true
        connectSoon(after: 0)
    }

    /// CUE-19: para el sondeo y el reintento, saca el Cue y se desconecta.
    func stop() {
        running = false
        gen += 1
        task?.cancel(); task = nil
        detach()
        director = nil
        connected = false
        let r = room
        room = nil; events = nil
        if let r { Task { await r.disconnect() } }
    }

    private func connectSoon(after seconds: Double) {
        gen += 1
        let g = gen
        task?.cancel()
        task = Task { [weak self] in
            if seconds > 0 { try? await Task.sleep(for: .seconds(seconds)) }
            guard let self, !Task.isCancelled, self.running, g == self.gen else { return }
            await self.connect(g)
        }
    }

    private func connect(_ g: Int) async {
        // CUE-03: token del Bridge y la sala del Cue.
        let raw = try? await Engine.shared.call("ifbCueGrant")
        guard g == gen, running else { return }
        guard let d = raw as? [String: Any], d["ok"] as? Bool == true,
              let token = d["token"] as? String, let url = d["livekitUrl"] as? String else {
            return connectSoon(after: 5) // CUE-04: reintenta en 5 s
        }
        trackName = d["trackName"] as? String ?? IFBNames.cueTrack
        let ev = RoomEvents()
        let r = Room(delegate: ev)
        events = ev
        room = r
        wire(ev, g)
        do {
            try await r.connect(url: url, token: token, connectOptions: ConnectOptions(autoSubscribe: false),
                                roomOptions: RoomOptions(adaptiveStream: false, dynacast: false))
        } catch {
            guard g == gen else { return }
            room = nil; events = nil
            return connectSoon(after: 5)
        }
        guard g == gen, running else { await r.disconnect(); return }
        connected = true
        apply(Self.leaseIdentity(d["lease"]))
        // CUE-05 y D-04: sondeo cada segundo, de a un pedido por vez.
        while running, g == gen, !Task.isCancelled {
            try? await Task.sleep(for: .seconds(1))
            guard running, g == gen else { return }
            let l = try? await Engine.shared.call("ifbCueLease")
            guard running, g == gen else { return }
            if let l = l as? [String: Any], l["ok"] as? Bool == true {
                apply(Self.leaseIdentity(l))
            } else {
                apply(nil) // CUE-06: sin lease conocido, el programa vuelve sin duck
            }
        }
    }

    private static func leaseIdentity(_ v: Any?) -> String? {
        guard let l = v as? [String: Any], l["active"] as? Bool == true, let id = l["identity"] as? String, !id.isEmpty else { return nil }
        return id
    }

    private func wire(_ ev: RoomEvents, _ g: Int) {
        ev.onTracks = { [weak self] in if let self, g == self.gen { self.reconcile() } }
        ev.onParticipants = { [weak self] in
            guard let self, g == self.gen else { return }
            // CUE-11: si salió el Director elegido, el próximo sondeo lo vuelve a elegir si su lease sigue.
            if let d = self.director, self.room?.remoteParticipants.keys.contains(where: { $0.stringValue == d }) != true {
                self.detach()
            }
            self.reconcile()
        }
        ev.onSubscribed = { [weak self] p, pub in
            guard let self, g == self.gen, self.wanted(p, pub), let t = pub.track as? RemoteAudioTrack else { return }
            self.attach(t)
        }
        ev.onUnsubscribed = { [weak self] _, pub in
            guard let self, g == self.gen, let t = self.track, pub.track === t || pub.track == nil else { return }
            self.detach() // CUE-10
        }
        ev.onDisconnect = { [weak self] _ in
            guard let self, g == self.gen, self.running else { return }
            // CUE-12: se cortó; reintenta en 5 s con un token nuevo (también al terminar el evento).
            self.detach()
            self.director = nil
            self.connected = false
            self.room = nil; self.events = nil
            self.connectSoon(after: 5)
        }
    }

    /// CUE-07: aplica el lease.
    private func apply(_ identity: String?) {
        if identity != director {
            director = identity
            detach()
        }
        reconcile()
    }

    /// CUE-08: solo la pista del Director del lease, con el nombre del token y de audio.
    private func wanted(_ p: RemoteParticipant, _ pub: RemoteTrackPublication) -> Bool {
        guard let d = director else { return false }
        return p.identity?.stringValue == d && pub.name == trackName && pub.kind == .audio
    }

    private func reconcile() {
        guard let r = room else { return }
        for p in r.remoteParticipants.values {
            for case let pub as RemoteTrackPublication in p.trackPublications.values {
                let want = wanted(p, pub)
                if want != pub.isSubscribed { Task { try? await pub.set(subscribed: want) } }
                if want, let t = pub.track as? RemoteAudioTrack, track !== t { attach(t) }
            }
        }
    }

    private func attach(_ t: RemoteAudioTrack) {
        guard track !== t else { return }
        detach()
        track = t
        t.add(audioRenderer: renderer)
        mixer.setCueConnected(true)
        mixed = true
    }

    /// CUE-17: saca el Cue de la mezcla; el programa vuelve sin duck.
    private func detach() {
        track?.remove(audioRenderer: renderer)
        track = nil
        if mixed { mixer.setCueConnected(false) }
        mixed = false
    }
}
