#include "retorno.hpp"

#include <cstdio>
#include <cstdlib>

#include "reloj.hpp"

namespace ifb {

// MARK: cola de tareas

TaskQueue::TaskQueue() {
    thread_ = std::thread([this] {
        std::unique_lock l(m_);
        for (;;) {
            cv_.wait(l, [this] { return stop_ || !q_.empty(); });
            if (q_.empty()) return; // al cerrar, primero termina lo que quedó
            auto f = std::move(q_.front());
            q_.pop_front();
            l.unlock();
            try { f(); } catch (const std::exception& e) { std::fprintf(stderr, "tarea: %s\n", e.what()); }
            f = nullptr;
            l.lock();
        }
    });
}
TaskQueue::~TaskQueue() {
    { std::lock_guard l(m_); stop_ = true; }
    cv_.notify_all();
    thread_.join();
}
void TaskQueue::post(std::function<void()> f) {
    { std::lock_guard l(m_); q_.push_back(std::move(f)); }
    cv_.notify_one();
}

// MARK: el SDK

namespace {
std::mutex errM;
std::string lastErr;
}

std::string lastSdkError() { std::lock_guard l(errM); return lastErr; }

void startSdk() {
    // El registro interno (Rust y WebRTC) escribe mucho por la salida de errores: solo lo grave.
    if (!std::getenv("RUST_LOG")) {
#ifdef _WIN32
        _putenv_s("RUST_LOG", "error,libwebrtc=off");
#else
        setenv("RUST_LOG", "error,libwebrtc=off", 1);
#endif
    }
    livekit::initialize(livekit::LogLevel::Warn);
    livekit::setLogCallback([](livekit::LogLevel level, const std::string&, const std::string& msg) {
        if (level >= livekit::LogLevel::Error) { std::lock_guard l(errM); lastErr = msg; }
        std::fprintf(stderr, "livekit: %s\n", msg.c_str());
    });
}

// MARK: el hilo de la mezcla

MixLoop::MixLoop() { thread_ = std::thread([this] { run(); }); }
MixLoop::~MixLoop() { stop_ = true; thread_.join(); }

void MixLoop::setSource(std::shared_ptr<livekit::AudioSource> s) {
    std::lock_guard l(m_);
    source_ = std::move(s);
}

MixLoop::Health MixLoop::takeHealth() {
    std::lock_guard l(m_);
    auto h = health_;
    health_ = {};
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
        { std::lock_guard l(m_); source = source_; }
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

namespace {

const char* reasonName(livekit::DisconnectReason r) {
    using D = livekit::DisconnectReason;
    switch (r) {
    case D::ClientInitiated: return "clientInitiated";
    case D::DuplicateIdentity: return "duplicateIdentity";
    case D::ServerShutdown: return "serverShutdown";
    case D::ParticipantRemoved: return "participantRemoved";
    case D::RoomDeleted: return "roomDeleted";
    case D::RoomClosed: return "roomClosed";
    case D::StateMismatch: return "stateMismatch";
    case D::JoinFailure: return "joinFailure";
    case D::SignalClose: return "signalClose";
    case D::ConnectionTimeout: return "connectionTimeout";
    case D::MediaFailure: return "mediaFailure";
    default: return "unknown";
    }
}

} // namespace

struct Return::Session : livekit::RoomDelegate, std::enable_shared_from_this<Return::Session> {
    Return* owner = nullptr;
    std::unique_ptr<livekit::Room> room = std::make_unique<livekit::Room>();
    std::shared_ptr<livekit::AudioSource> source;
    std::shared_ptr<livekit::LocalAudioTrack> track;
    std::atomic<bool> live{false}; // publicada y todavía de la app

    /// Lo que pide el aviso, fuera del hilo del SDK y solo si esta sala sigue siendo la actual.
    void later(std::function<void(Return&, const std::shared_ptr<Session>&)> f) {
        auto w = weak_from_this();
        owner->queue_.post([w, o = owner, f = std::move(f)] {
            if (auto s = w.lock(); s && s->live && o->current() == s) f(*o, s);
        });
    }
    void participants() {
        later([](Return& r, const std::shared_ptr<Session>& s) {
            std::vector<std::string> ids;
            for (auto& w : s->room->remoteParticipants())
                if (auto p = w.lock()) ids.push_back(p->identity());
            if (r.events_.onParticipants) r.events_.onParticipants(ids);
        });
    }
    void state(const char* st, const char* reason = "") {
        later([st, reason](Return& r, const std::shared_ptr<Session>&) { if (r.events_.onState) r.events_.onState(st, reason); });
    }

    void onParticipantConnected(livekit::Room&, const livekit::ParticipantConnectedEvent&) override { participants(); }
    void onParticipantDisconnected(livekit::Room&, const livekit::ParticipantDisconnectedEvent&) override { participants(); }
    void onReconnecting(livekit::Room&, const livekit::ReconnectingEvent&) override { state("reconnecting"); }
    void onReconnected(livekit::Room&, const livekit::ReconnectedEvent&) override {
        // Tras una reconexión completa el servidor no recuerda quién podía escuchar.
        later([](Return& r, const std::shared_ptr<Session>& s) { r.applyPermissions(s); });
        state("reconnected");
        participants();
    }
    void onDisconnected(livekit::Room&, const livekit::DisconnectedEvent& e) override {
        const char* reason = reasonName(e.reason);
        later([reason](Return& r, const std::shared_ptr<Session>& s) {
            { std::lock_guard l(r.m_); if (r.session_ == s) r.session_.reset(); }
            r.end(s);
            if (r.events_.onState) r.events_.onState("disconnected", reason);
        });
    }
};

Return::Return(MixLoop& l, ReturnEvents e) : loop_(l), events_(std::move(e)) {}
Return::~Return() { close(); }

std::shared_ptr<Return::Session> Return::current() { std::lock_guard l(m_); return session_; }

void Return::publish(const std::string& url, const std::string& token, const std::string& name, const std::vector<std::string>& talent) {
    close();
    auto s = std::make_shared<Session>();
    s->owner = this;
    long gen;
    { std::lock_guard l(m_); gen = ++gen_; talent_ = talent; session_ = s; }
    auto stale = [&] { std::lock_guard l(m_); return gen != gen_; };
    try {
        s->room->setDelegate(s.get());
        livekit::RoomOptions o;
        o.auto_subscribe = false;
        o.connect_timeout = std::chrono::seconds(15);
        o.join_retries = 1; // de reintentar se encarga la app, con un token nuevo
        if (!s->room->connect(url, token, o)) {
            auto why = lastSdkError();
            throw std::runtime_error(why.empty() ? "connect" : why);
        }
        if (stale()) throw std::runtime_error("cancelled");
        applyPermissions(s); // antes de publicar: nadie sin permiso llega a oír nada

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
        if (stale()) throw std::runtime_error("cancelled");
        loop_.setSource(s->source);
        s->live = true;
        s->state("published");
        s->participants();
    } catch (...) {
        { std::lock_guard l(m_); if (session_ == s) session_.reset(); }
        end(s);
        throw;
    }
}

void Return::setTalent(const std::vector<std::string>& t) {
    std::shared_ptr<Session> s;
    { std::lock_guard l(m_); talent_ = t; s = session_; }
    if (s && s->live) applyPermissions(s);
}

/// Solo los Talent de la lista pueden suscribirse; los demás, aunque entren a la sala, no oyen.
void Return::applyPermissions(const std::shared_ptr<Session>& s) {
    std::vector<livekit::ParticipantTrackPermission> perms;
    {
        std::lock_guard l(m_);
        for (auto& id : talent_) perms.push_back({id, true, {}});
    }
    if (auto me = s->room->localParticipant().lock()) me->setTrackSubscriptionPermissions(false, perms);
}

void Return::end(std::shared_ptr<Session> s) {
    s->live = false;
    loop_.setSource(nullptr);
    try { s->room->disconnect(); } catch (const std::exception& e) { std::fprintf(stderr, "disconnect: %s\n", e.what()); }
    s->room->setDelegate(nullptr);
}

void Return::close() {
    std::shared_ptr<Session> s;
    { std::lock_guard l(m_); ++gen_; s = std::move(session_); session_.reset(); }
    if (s && s->live) end(s); // una que todavía conecta la cierra su propio publish, que ve que ya no es la actual
}

} // namespace ifb
