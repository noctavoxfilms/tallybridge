#include "cue.hpp"

#include <cstdio>
#include <future>

namespace ifb {

/// Lee la pista del Director y la deja en el buffer del Cue, en mono.
struct Cue::Reader {
    std::shared_ptr<livekit::Track> track;
    std::shared_ptr<livekit::AudioStream> stream;
    std::thread thread;

    Reader(std::shared_ptr<livekit::Track> t, DriftRing& ring) : track(std::move(t)) {
        livekit::AudioStream::Options o;
        o.capacity = 20; // 200 ms, lo mismo que guarda el buffer
        stream = livekit::AudioStream::fromTrack(track, o);
        thread = std::thread([s = stream, &ring] {
            livekit::AudioFrameEvent e;
            std::vector<float> mono;
            while (s->read(e)) {
                const auto& d = e.frame.data();
                const int ch = std::max(1, e.frame.numChannels()), n = int(d.size()) / ch;
                mono.resize(n);
                for (int f = 0; f < n; f++) {
                    float v = 0;
                    for (int c = 0; c < ch; c++) v += d[f * ch + c];
                    mono[f] = v / 32768 / float(ch);
                }
                ring.write(mono.data(), n, e.frame.sampleRate());
            }
        });
    }
    ~Reader() { stream->close(); thread.join(); }
};

struct Cue::Session : RoomSession {
    explicit Session(Cue& c) : RoomSession(c.queue_), owner(c) {}
    Cue& owner;
    struct Pub { std::string identity; std::shared_ptr<livekit::RemoteTrackPublication> pub; };
    std::map<std::string, Pub> pubs; // por SID; solo desde la cola
    bool watching = false;           // hay una revisión pendiente; solo desde la cola

    // Desde la 2.0.3 se recibe de antemano la pista de Cue de cada Director que está en la sala (la app nativa entra
    // antes de hablar, con la pista silenciada) y al llegar el lease solo se la pasa a la mezcla: suscribirse recién
    // ahí eran 0,25 s más de espera en cada pulsación. A la sala solo entra quien el servidor autoriza como Director.
    bool receives(const Pub& x) const { return x.pub->name() == owner.trackName_; }
    /// A la mezcla, solo la pista del Director que tiene el lease.
    bool mixes(const Pub& x) const {
        return !owner.director_.empty() && x.identity == owner.director_ && receives(x);
    }

    void add(livekit::RemoteParticipant* p, std::shared_ptr<livekit::RemoteTrackPublication> pub) {
        if (!p || !pub || pub->kind() != livekit::TrackKind::KIND_AUDIO) return;
        later([this, id = p->identity(), pub] { pubs[pub->sid()] = {id, pub}; owner.reconcile(*this); });
    }
    void state(const char* st, const char* reason = "") { later([this, st, reason] { owner.onState_(st, reason); }); }

    // El SDK (1.13.2 y 1.15.0) manda este aviso sin la publicación: la mueve antes de copiarla (room.cpp). Se toma del
    // participante, acá mismo, en el hilo que la acaba de anotar.
    void onTrackPublished(livekit::Room&, const livekit::TrackPublishedEvent& e) override {
        if (e.participant)
            for (auto& x : e.participant->trackPublications()) add(e.participant, x.second);
    }
    void onTrackUnpublished(livekit::Room&, const livekit::TrackUnpublishedEvent& e) override {
        if (e.publication) later([this, sid = e.publication->sid()] { drop(sid); });
    }
    void onTrackSubscribed(livekit::Room&, const livekit::TrackSubscribedEvent& e) override {
        if (!e.participant || !e.publication || !e.track) return;
        later([this, id = e.participant->identity(), name = e.publication->name(), t = e.track] {
            // Si no es la del Director elegido, queda recibida y sin mezclar.
            if (!owner.director_.empty() && id == owner.director_ && name == owner.trackName_) owner.attach(t);
        });
    }
    void onTrackUnsubscribed(livekit::Room&, const livekit::TrackUnsubscribedEvent& e) override {
        // Al avisar, el SDK además le dice al servidor que ya no quiere la pista (setSubscribed(false)). Si el Director
        // sigue siendo el elegido (una reconexión, o le quitaron y le devolvieron el permiso), hay que pedirla otra vez,
        // pero no enseguida: ver watch().
        later([this, t = e.track] {
            if (t && owner.reader_ && owner.reader_->track == t) owner.detach();
            owner.watch(*this, std::chrono::milliseconds(200));
        });
    }
    void onParticipantDisconnected(livekit::Room&, const livekit::ParticipantDisconnectedEvent& e) override {
        if (!e.participant) return;
        later([this, id = e.participant->identity()] {
            std::erase_if(pubs, [&](auto& x) { return x.second.identity == id; });
            if (id == owner.director_) owner.detach(); // si su lease sigue y vuelve a entrar, se lo toma otra vez
        });
    }
    void onReconnecting(livekit::Room&, const livekit::ReconnectingEvent&) override { state("reconnecting"); }
    void onReconnected(livekit::Room&, const livekit::ReconnectedEvent&) override { state("reconnected"); }
    void onDisconnected(livekit::Room&, const livekit::DisconnectedEvent& e) override {
        later([this, reason = reasonName(e.reason)] {
            { std::lock_guard l(owner.m_); if (owner.session_.get() == this) owner.session_.reset(); }
            owner.detach();
            disconnect();
            owner.onState_("disconnected", reason);
        });
    }
    void drop(const std::string& sid) {
        pubs.erase(sid);
        if (owner.reader_ && owner.reader_->track->sid() == sid) owner.detach();
    }
};

Cue::Cue(Mixer& m, OnState f) : mixer_(m), onState_(std::move(f)) {}
Cue::~Cue() { close(); }

void Cue::connect(const std::string& url, const std::string& token, const std::string& track, const std::string& director) {
    close();
    auto s = std::make_shared<Session>(*this);
    long gen;
    { std::lock_guard l(m_); gen = ++gen_; session_ = s; }
    try {
        s->connect(url, token);
        // Los que ya estaban en la sala no se avisan: se anotan ahora.
        std::map<std::string, Session::Pub> now;
        for (auto& w : s->room->remoteParticipants())
            if (auto p = w.lock())
                for (auto& [sid, pub] : p->trackPublications())
                    if (pub && pub->kind() == livekit::TrackKind::KIND_AUDIO) now[sid] = {p->identity(), pub};
        std::lock_guard l(m_);
        if (gen != gen_) throw std::runtime_error("cancelled");
        s->live = true;
        s->later([this, p = s.get(), now, track, director] {
            for (auto& x : now) p->pubs.insert(x);
            trackName_ = track;
            director_ = director;
            onState_("connected", "");
            reconcile(*p);
        });
    } catch (...) {
        { std::lock_guard l(m_); if (session_ == s) session_.reset(); }
        s->disconnect();
        throw;
    }
}

void Cue::setDirector(const std::string& id) {
    std::shared_ptr<Session> s;
    { std::lock_guard l(m_); s = session_; }
    if (!s) return;
    s->later([this, p = s.get(), id] {
        if (id != director_) { detach(); director_ = id; }
        reconcile(*p);
    });
}

/// Suscrito a las pistas de Cue de la sala; a la mezcla, solo la del Director elegido.
void Cue::reconcile(Session& s) {
    for (auto& [sid, x] : s.pubs) {
        const bool want = s.receives(x), mix = s.mixes(x);
        if (want != x.pub->subscribed()) {
            try { x.pub->setSubscribed(want); } catch (const std::exception& e) { std::fprintf(stderr, "setSubscribed: %s\n", e.what()); }
        }
        if (mix && x.pub->track() && !(reader_ && reader_->track->sid() == x.pub->track()->sid())) attach(x.pub->track());
        if (mix && !reader_) watch(s, std::chrono::seconds(1));
    }
}

/// Insiste hasta que la pista del Director elegido llega. El SDK manda cada pedido de suscripción en una tarea suelta: dos
/// seguidos («no la quiero», «la quiero») pueden llegar al servidor al revés, y la pista no llega nunca aunque acá figure
/// pedida (3 de cada 30 veces, 22 dic 2026). Por eso se deja pasar un momento y se vuelve a pedir aunque ya esté pedida.
void Cue::watch(Session& s, std::chrono::milliseconds delay) {
    if (s.watching) return;
    s.watching = true;
    s.later([this, p = &s] {
        p->watching = false;
        if (reader_) return;
        for (auto& [sid, x] : p->pubs) {
            if (!p->mixes(x)) continue;
            try { x.pub->setSubscribed(true); } catch (const std::exception& e) { std::fprintf(stderr, "setSubscribed: %s\n", e.what()); }
            watch(*p, std::chrono::seconds(1));
        }
    }, delay);
}

void Cue::attach(const std::shared_ptr<livekit::Track>& t) {
    if (reader_ && reader_->track->sid() == t->sid()) return;
    detach();
    mixer_.setCueConnected(true);
    reader_ = std::make_unique<Reader>(t, mixer_.cue);
    onState_("mixed", "");
}

/// Saca el Cue de la mezcla: el programa vuelve sin duck.
void Cue::detach() {
    if (!reader_) return;
    reader_.reset();
    mixer_.setCueConnected(false);
    onState_("unmixed", "");
}

void Cue::close() {
    std::shared_ptr<Session> s;
    { std::lock_guard l(m_); ++gen_; s = std::move(session_); session_.reset(); }
    if (!s || !s->live) return; // una que todavía conecta la cierra su propio connect
    s->live = false;
    std::promise<void> done;
    queue_.post([&] { detach(); director_.clear(); done.set_value(); });
    done.get_future().wait();
    s->disconnect();
}

} // namespace ifb
