// El retorno del IFB: la entrada del programa pasa por la mezcla y sale a la sala `<sala>-ifb-return` de LiveKit, que
// solo escuchan los Talent autorizados. Mismos parámetros que la Mac (IFBController.swift): 48 kHz mono, Opus a
// 48 kbps, con RED y sin DTX, sin suscribirse a nadie.
#pragma once

#include <string>
#include <vector>

#include "mezcla.hpp"
#include "sala.hpp"

namespace ifb {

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

    /// «Escuchar»: además, lo mezclado va a este buffer (nulo: a ninguno).
    void setMonitor(std::shared_ptr<DriftRing>);

    struct Health { long blocks = 0, late = 0, failed = 0, programCuts = 0, cueCuts = 0; double maxLateMs = 0, maxSendMs = 0; };
    Health takeHealth(); // y la reinicia

private:
    void run();
    std::mutex m_;
    std::shared_ptr<livekit::AudioSource> source_;
    std::shared_ptr<DriftRing> monitor_;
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
    void applyPermissions(Session&);
    void end(Session&);

    MixLoop& loop_;
    ReturnEvents events_;
    std::mutex m_;
    std::shared_ptr<Session> session_;
    std::vector<std::string> talent_;
    long gen_ = 0;
    TaskQueue queue_; // al final: se cierra primero, con lo demás todavía en pie
};

} // namespace ifb
