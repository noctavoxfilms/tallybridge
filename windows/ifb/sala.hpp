// Lo común de las dos salas de LiveKit del IFB (el retorno y el Cue): la conexión y cómo se atienden sus avisos.
#pragma once

#include <atomic>
#include <chrono>
#include <condition_variable>
#include <deque>
#include <functional>
#include <map>
#include <memory>
#include <mutex>
#include <string>
#include <thread>

#include <livekit/livekit.h>

namespace ifb {

/// Hace las tareas de a una, en su hilo. Los avisos de LiveKit llegan en un hilo del SDK donde no se puede esperar (el SDK
/// advierte que una llamada que espera respuesta se traba ahí adentro): se anotan acá y se atienden aparte.
class TaskQueue {
public:
    TaskQueue();
    ~TaskQueue();
    /// Con `delay`, no antes de ese tiempo (al cerrar, lo que todavía espera no se hace).
    void post(std::function<void()>, std::chrono::milliseconds delay = {});

private:
    using Clock = std::chrono::steady_clock;
    std::mutex m_;
    std::condition_variable cv_;
    std::deque<std::function<void()>> q_;
    std::multimap<Clock::time_point, std::function<void()>> timed_;
    bool stop_ = false;
    std::thread thread_;
};

/// Una entrada a una sala. No se reutiliza: para volver a entrar se arma otra, con un token nuevo.
class RoomSession : public livekit::RoomDelegate, public std::enable_shared_from_this<RoomSession> {
public:
    explicit RoomSession(TaskQueue& q) : queue_(q) {}

    std::unique_ptr<livekit::Room> room = std::make_unique<livekit::Room>();
    std::atomic<bool> live{false}; // en uso: sus avisos cuentan

    /// Entra sin suscribirse a nadie. Bloquea hasta 15 s; lanza std::runtime_error con el motivo.
    void connect(const std::string& url, const std::string& token);
    void disconnect();
    /// Atiende un aviso del SDK en la cola, si para entonces la sala sigue en uso.
    void later(std::function<void()>, std::chrono::milliseconds delay = {});

private:
    TaskQueue& queue_;
};

const char* reasonName(livekit::DisconnectReason);
/// El último error que escribió LiveKit: `connect` solo dice que no pudo.
std::string lastSdkError();
void startSdk();

} // namespace ifb
