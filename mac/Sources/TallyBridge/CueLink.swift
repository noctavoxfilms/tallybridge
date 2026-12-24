// El Cue privado del Director (inventario CUE-01 a CUE-19): sala `<sala>-ifb-cue`. A la mezcla va una sola pista, la
// del Director que tiene el lease, y nunca se reproduce en la Mac.
//
// Desde la 2.0.3 el Bridge recibe de antemano la pista de cada Director que está en la sala (la app nativa entra
// antes de hablar, con la pista silenciada) y al llegar el lease solo la pasa a la mezcla. Antes se suscribía recién
// ahí, y eso eran 0,25 s más de espera en cada pulsación (medido el 24 dic 2026). A esa sala solo entra quien el
// servidor autoriza como Director, y solo a publicar.

import Foundation
import IFBDSP
import LiveKit

@MainActor
final class CueLink {
    private(set) var connected = false
    private(set) var director: String?
    private(set) var mixed = false
    /// CUE-06: el último sondeo del lease falló (con el motivo, traducido). Nil si respondió bien.
    private(set) var leaseError: String?
    /// D-18 (Javier, 18 dic 2026): el evento está en pausa. El retorno sigue y el servidor no da el Cue.
    private(set) var eventPaused = false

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
        leaseError = nil
        eventPaused = false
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
            leaseError = Self.errorText(raw as? [String: Any]) // D-24: el motivo se ve y queda en el registro
            return connectSoon(after: 5) // CUE-04: reintenta en 5 s
        }
        trackName = d["trackName"] as? String ?? IFBNames.cueTrack
        let ev = RoomEvents()
        let r = Room(delegate: ev)
        events = ev
        room = r
        wire(ev, g)
        do {
            try await r.connect(url: url, token: token, connectOptions: IFBNames.connectOptions,
                                roomOptions: RoomOptions(adaptiveStream: false, dynacast: false))
        } catch {
            guard g == gen else { return }
            room = nil; events = nil
            leaseError = t("ifbErrLiveKit", ["detail": error.localizedDescription])
            return connectSoon(after: 5)
        }
        guard g == gen, running else { await r.disconnect(); return }
        connected = true
        leaseError = nil
        eventPaused = Self.paused(d["lease"])
        apply(Self.leaseIdentity(d["lease"]))
        // CUE-05 y D-04: de a un pedido por vez. Con un servidor que retiene la respuesta hasta que el turno cambie
        // (`hold`, TallyComm desde el 24 dic 2026) se vuelve a preguntar enseguida: así el Bridge se entera en el
        // momento en que el Director aprieta, y no hasta un segundo después. Con uno anterior, cada segundo.
        var espera = Duration.seconds(1)
        while running, g == gen, !Task.isCancelled {
            try? await Task.sleep(for: espera)
            guard running, g == gen else { return }
            let desde = ContinuousClock.now
            let l = try? await Engine.shared.call("ifbCueLease")
            guard running, g == gen else { return }
            espera = .seconds(1)
            if let l = l as? [String: Any], l["ok"] as? Bool == true {
                leaseError = nil
                eventPaused = Self.paused(l)
                apply(Self.leaseIdentity(l))
                // Nunca más de 20 pedidos por segundo, aunque el servidor conteste al instante.
                if (l["hold"] as? Int ?? 0) > 0 { espera = max(.zero, .milliseconds(50) - (ContinuousClock.now - desde)) }
            } else {
                // CUE-06: sin lease conocido, el programa vuelve sin duck, y la línea dice «no disponible».
                leaseError = Self.errorText(l as? [String: Any])
                apply(nil)
            }
        }
    }

    /// D-24: el motivo del motor (clave del catálogo) en el idioma elegido.
    private static func errorText(_ d: [String: Any]?) -> String {
        guard let d, let key = d["key"] as? String, !key.isEmpty else { return t("ifbErrBadResponse") }
        var p = d["params"] as? [String: Any] ?? [:]
        if p["detail"] == nil { p["detail"] = d["detail"] ?? "" }
        return t(key, p)
    }

    private static func paused(_ v: Any?) -> Bool { (v as? [String: Any])?["paused"] as? Bool == true }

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
            guard let self, g == self.gen, self.mixes(p, pub), let t = pub.track as? RemoteAudioTrack else { return }
            self.attach(t)
        }
        ev.onUnsubscribed = { [weak self] p, pub in
            guard let self, g == self.gen, let t = self.track else { return }
            // CUE-10: solo si es la pista del Director elegido (sin pista, por su nombre y su dueño).
            let ours = pub.track === t || (pub.track == nil && p.identity?.stringValue == self.director && pub.name == self.trackName)
            if ours { self.detach() }
        }
        ev.onDisconnect = { [weak self] _ in
            guard let self, g == self.gen, self.running else { return }
            // CUE-12: se cortó; reintenta en 5 s con un token nuevo (también al terminar el evento).
            self.detach()
            self.director = nil
            self.connected = false
            self.leaseError = nil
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

    /// Se recibe toda pista de Cue de la sala (de audio y con el nombre del token), tenga o no el lease su dueño.
    private func receives(_ pub: RemoteTrackPublication) -> Bool {
        pub.name == trackName && pub.kind == .audio
    }

    /// CUE-08: a la mezcla, solo la pista del Director del lease.
    private func mixes(_ p: RemoteParticipant, _ pub: RemoteTrackPublication) -> Bool {
        guard let d = director else { return false }
        return p.identity?.stringValue == d && receives(pub)
    }

    private func reconcile() {
        guard let r = room else { return }
        for p in r.remoteParticipants.values {
            for case let pub as RemoteTrackPublication in p.trackPublications.values {
                let want = receives(pub)
                if want != pub.isSubscribed { Task { try? await pub.set(subscribed: want) } }
                if mixes(p, pub), let t = pub.track as? RemoteAudioTrack, track !== t { attach(t) }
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
