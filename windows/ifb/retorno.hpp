// El retorno del IFB: la entrada del programa pasa por la mezcla y sale a la sala `<sala>-ifb-return` de LiveKit, que
// solo escuchan los Talent autorizados. Mismos parámetros que la Mac (IFBController.swift): 48 kHz mono, Opus a
// 48 kbps, con RED y sin DTX, sin suscribirse a nadie.
#pragma once

#include <atomic>
#include <condition_variable>
#include <deque>
#include <functional>
#include <memory>
#include <mutex>
#include <optional>
#include <string>
#include <thread>
#include <vector>

#include <livekit/livekit.h>

#include "captura.hpp"
#include "mezcla.hpp"

namespace ifb {

/// Hace las tareas de a una, en su hilo. Los avisos de LiveKit llegan en un hilo del SDK donde no se puede esperar
/// (un pedido hecho ahí adentro se traba): se anotan acá y se atienden aparte.
class TaskQueue {
public:
    TaskQueue();
    ~TaskQueue();
    void post(std::function<void()>);

private:
    std::mutex m_;
    std::condition_variable cv_;
    std::deque<std::function<void()>> q_;
    bool stop_ = false;
    std::thread thread_;
};

/// El hilo de la mezcla: cada 10 ms toma el programa, le suma el Cue, lo limita y lo entrega.
class MixLoop {
public:
    static constexpr int kRate = 48000, kFrames = 480;

    MixLoop();
    ~MixLoop();

    DriftRing program{double(kRate)};
    Mixer mixer{float(kRate)};

    /// A dónde va lo mezclado (nulo: a ningún lado, solo medidores).
    void setSource(std::shared_ptr<livekit::AudioSource>);

    struct Health { long blocks = 0, late = 0, failed = 0; double maxLateMs = 0, maxSendMs = 0; };
    Health takeHealth(); // y la reinicia

private:
    void run();
    std::mutex m_;
    std::shared_ptr<livekit::AudioSource> source_;
    Health health_;
    std::atomic<bool> stop_{false};
    std::thread thread_;
};

/// Avisos hacia la app. `state`: "published", "reconnecting", "reconnected" o "disconnected".
struct ReturnEvents {
    std::function<void(const std::string& state, const std::string& reason)> onState;
    std::function<void(const std::vector<std::string>& identities)> onParticipants; // quién está en la sala
};

class Return {
public:
    Return(MixLoop&, ReturnEvents);
    ~Return();

    /// Entra y publica. Bloquea hasta 15 s. Lanza std::runtime_error con el motivo.
    void publish(const std::string& url, const std::string& token, const std::string& track, const std::vector<std::string>& talent);
    void setTalent(const std::vector<std::string>&);
    void close();

private:
    struct Session;
    void applyPermissions(const std::shared_ptr<Session>&);
    std::shared_ptr<Session> current();
    void end(std::shared_ptr<Session>);

    MixLoop& loop_;
    ReturnEvents events_;
    std::mutex m_;
    std::shared_ptr<Session> session_;
    std::vector<std::string> talent_;
    long gen_ = 0;
    TaskQueue queue_;
};

/// El último error que escribió LiveKit: `connect` solo dice que no pudo.
std::string lastSdkError();
void startSdk();

} // namespace ifb
