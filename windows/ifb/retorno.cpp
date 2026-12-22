#include "retorno.hpp"

#include "reloj.hpp"

namespace ifb {

// MARK: el hilo de la mezcla

MixLoop::MixLoop() { thread_ = std::thread([this] { run(); }); }
MixLoop::~MixLoop() { stop_ = true; thread_.join(); }

void MixLoop::setSource(std::shared_ptr<livekit::AudioSource> s) {
    std::lock_guard l(m_);
    source_ = std::move(s);
}

void MixLoop::setMonitor(std::shared_ptr<DriftRing> r) {
    std::lock_guard l(m_);
    monitor_ = std::move(r);
}

MixLoop::Health MixLoop::takeHealth() {
    std::lock_guard l(m_);
    auto h = health_;
    health_ = {};
    h.programCuts = program.takeCuts();
    h.cueCuts = mixer.cue.takeCuts();
    return h;
}

void MixLoop::run() {
    Metronome metronome;
    std::vector<float> x(kFrames);
    using ms = std::chrono::duration<double, std::milli>;
    while (!stop_) {
        double late = ms(metronome.wait()).count();
        program.read(x.data(), kFrames);
        mixer.process(x.data(), kFrames);
        std::shared_ptr<livekit::AudioSource> source;
        std::shared_ptr<DriftRing> monitor;
        { std::lock_guard l(m_); source = source_; monitor = monitor_; }
        if (monitor) monitor->write(x.data(), kFrames, kRate);
        double sent = 0;
        bool failed = false;
        if (source) {
            std::vector<std::int16_t> pcm(kFrames);
            for (int i = 0; i < kFrames; i++) pcm[i] = std::int16_t(std::lround(std::clamp(x[i], -1.0f, 32767 / 32768.0f) * 32768));
            auto t = Clock::now();
            try {
                source->captureFrame(livekit::AudioFrame(std::move(pcm), kRate, 1, kFrames), 100);
            } catch (const std::exception&) {
                failed = true; // la sala se está cerrando o reconectando: el próximo bloque vuelve a probar
            }
            sent = ms(Clock::now() - t).count();
        }
        std::lock_guard l(m_);
        health_.blocks++;
        if (late > 10) health_.late++;
        if (failed) health_.failed++;
        health_.maxLateMs = std::max(health_.maxLateMs, late);
        health_.maxSendMs = std::max(health_.maxSendMs, sent);
    }
}

// MARK: la sala

struct Return::Session : RoomSession {
    Session(Return& r) : RoomSession(r.queue_), owner(r) {}
    Return& owner;
    std::shared_ptr<livekit::AudioSource> source;
    std::shared_ptr<livekit::LocalAudioTrack> track;

    void state(const char* st, const char* reason = "") {
        later([this, st, reason] { if (owner.events_.onState) owner.events_.onState(st, reason); });
    }
    void participants() {
        later([this] {
            std::vector<std::string> ids;
            for (auto& w : room->remoteParticipants())
                if (auto p = w.lock()) ids.push_back(p->identity());
            if (owner.events_.onParticipants) owner.events_.onParticipants(ids);
        });
    }

    void onParticipantConnected(livekit::Room&, const livekit::ParticipantConnectedEvent&) override { participants(); }
    void onParticipantDisconnected(livekit::Room&, const livekit::ParticipantDisconnectedEvent&) override { participants(); }
    void onReconnecting(livekit::Room&, const livekit::ReconnectingEvent&) override { state("reconnecting"); }
    void onReconnected(livekit::Room&, const livekit::ReconnectedEvent&) override {
        // Tras una reconexión completa el servidor no recuerda quién podía escuchar.
        later([this] { owner.applyPermissions(*this); });
        state("reconnected");
        participants();
    }
    void onDisconnected(livekit::Room&, const livekit::DisconnectedEvent& e) override {
        later([this, reason = reasonName(e.reason)] {
            { std::lock_guard l(owner.m_); if (owner.session_.get() == this) owner.session_.reset(); }
            owner.end(*this);
            if (owner.events_.onState) owner.events_.onState("disconnected", reason);
        });
    }
};

Return::Return(MixLoop& l, ReturnEvents e) : loop_(l), events_(std::move(e)) {}
Return::~Return() { close(); }

void Return::publish(const std::string& url, const std::string& token, const std::string& name, const std::vector<std::string>& talent) {
    close();
    auto s = std::make_shared<Session>(*this);
    long gen;
    { std::lock_guard l(m_); gen = ++gen_; talent_ = talent; session_ = s; }
    auto stale = [&] { std::lock_guard l(m_); return gen != gen_; };
    try {
        s->connect(url, token);
        if (stale()) throw std::runtime_error("cancelled");
        applyPermissions(*s); // antes de publicar: nadie sin permiso llega a oír nada

        s->source = std::make_shared<livekit::AudioSource>(MixLoop::kRate, 1, 0);
        s->track = livekit::LocalAudioTrack::createLocalAudioTrack(name, s->source);
        livekit::TrackPublishOptions p;
        p.audio_encoding = livekit::AudioEncodingOptions{48000};
        p.dtx = false; // con DTX se cortan los pasajes muy suaves del programa (D-13)
        p.red = true;
        p.source = livekit::TrackSource::SOURCE_MICROPHONE;
        auto me = s->room->localParticipant().lock();
        if (!me) throw std::runtime_error("sala cerrada");
        me->publishTrack(s->track, p);
        {
            // Con el mismo candado que close(): o esta sala queda en uso, o se entera de que la cancelaron.
            std::lock_guard l(m_);
            if (gen != gen_) throw std::runtime_error("cancelled");
            loop_.setSource(s->source);
            s->live = true;
        }
        s->state("published");
        s->participants();
    } catch (...) {
        { std::lock_guard l(m_); if (session_ == s) session_.reset(); }
        s->disconnect();
        throw;
    }
}

void Return::setTalent(const std::vector<std::string>& t) {
    std::shared_ptr<Session> s;
    { std::lock_guard l(m_); talent_ = t; s = session_; }
    if (s && s->live) applyPermissions(*s);
}

/// Solo los Talent de la lista pueden suscribirse; los demás, aunque entren a la sala, no oyen.
void Return::applyPermissions(Session& s) {
    std::vector<livekit::ParticipantTrackPermission> perms;
    {
        std::lock_guard l(m_);
        for (auto& id : talent_) perms.push_back({id, true, {}});
    }
    if (auto me = s.room->localParticipant().lock()) me->setTrackSubscriptionPermissions(false, perms);
}

void Return::end(Session& s) {
    loop_.setSource(nullptr);
    s.disconnect();
}

void Return::close() {
    std::shared_ptr<Session> s;
    { std::lock_guard l(m_); ++gen_; s = std::move(session_); session_.reset(); }
    if (s && s->live) end(*s); // una que todavía conecta la cierra su propio publish, que ve que ya no es la actual
}

} // namespace ifb
