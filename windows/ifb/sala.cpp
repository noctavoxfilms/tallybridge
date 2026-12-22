#include "sala.hpp"

#include <cstdio>
#include <cstdlib>

namespace ifb {

// MARK: cola de tareas

TaskQueue::TaskQueue() {
    thread_ = std::thread([this] {
        std::unique_lock l(m_);
        for (;;) {
            while (!timed_.empty() && timed_.begin()->first <= Clock::now()) {
                q_.push_back(std::move(timed_.begin()->second));
                timed_.erase(timed_.begin());
            }
            if (q_.empty()) {
                if (stop_) return; // al cerrar, primero termina lo que quedó
                if (timed_.empty()) cv_.wait(l);
                else cv_.wait_until(l, Clock::time_point(timed_.begin()->first));
                continue;
            }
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
void TaskQueue::post(std::function<void()> f, std::chrono::milliseconds delay) {
    {
        std::lock_guard l(m_);
        if (delay.count() > 0) timed_.emplace(Clock::now() + delay, std::move(f));
        else q_.push_back(std::move(f));
    }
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

void RoomSession::later(std::function<void()> f, std::chrono::milliseconds delay) {
    auto w = weak_from_this();
    queue_.post([w, f = std::move(f)] {
        if (auto s = w.lock(); s && s->live) f();
    }, delay);
}

void RoomSession::connect(const std::string& url, const std::string& token) {
    room->setDelegate(this);
    livekit::RoomOptions o;
    o.auto_subscribe = false;
    o.connect_timeout = std::chrono::seconds(15);
    o.join_retries = 1; // de reintentar se encarga la app, con un token nuevo
    if (room->connect(url, token, o)) return;
    auto why = lastSdkError();
    throw std::runtime_error(why.empty() ? "connect" : why);
}

void RoomSession::disconnect() {
    live = false;
    try { room->disconnect(); } catch (const std::exception& e) { std::fprintf(stderr, "disconnect: %s\n", e.what()); }
    room->setDelegate(nullptr);
}

} // namespace ifb
