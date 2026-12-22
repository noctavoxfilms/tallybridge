// El Cue privado del Director (CueLink.swift en la Mac): entra a `<sala>-ifb-cue`, se suscribe a una sola pista, la del
// Director que tiene el lease, y la pasa a la mezcla. Nunca suena en este equipo. El lease lo consulta la app, con el
// motor, y acá solo llega quién es el Director.
#pragma once

#include <map>

#include "mezcla.hpp"
#include "sala.hpp"

namespace ifb {

class Cue {
public:
    /// `state`: "connected", "mixed" (el Director está en la mezcla), "unmixed", "reconnecting", "reconnected" o "disconnected".
    using OnState = std::function<void(const std::string& state, const std::string& reason)>;

    Cue(Mixer&, OnState);
    ~Cue();

    /// Bloquea hasta 15 s. Lanza std::runtime_error con el motivo.
    void connect(const std::string& url, const std::string& token, const std::string& track, const std::string& director);
    /// Vacío: nadie tiene el Cue.
    void setDirector(const std::string&);
    void close();

private:
    struct Session;
    struct Reader;
    void reconcile(Session&);
    void watch(Session&, std::chrono::milliseconds);
    void attach(const std::shared_ptr<livekit::Track>&);
    void detach();

    Mixer& mixer_;
    OnState onState_;
    std::mutex m_; // session_ y gen_
    std::shared_ptr<Session> session_;
    long gen_ = 0;
    // Solo desde la cola:
    std::string director_, trackName_;
    std::unique_ptr<Reader> reader_;
    TaskQueue queue_; // al final: se cierra primero, con lo demás todavía en pie
};

} // namespace ifb
