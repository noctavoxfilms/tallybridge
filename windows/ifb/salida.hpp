// «Escuchar»: lo que recibe el Talent, por la salida de audio predeterminada del equipo. Solo existe mientras el
// operador escucha. En Windows, WASAPI (salida_wasapi.cpp); en otros sistemas, una salida muda para las pruebas.
#pragma once

#include <functional>
#include <memory>
#include <string>

#include "mezcla.hpp"

namespace ifb {

class Output {
public:
    virtual ~Output() = default; // para el audio y espera a su hilo
    /// La mezcla deja acá lo que sale; la salida lo toma a su propio ritmo.
    virtual std::shared_ptr<DriftRing> ring() const = 0;
};

/// `onLost`: la salida desapareció. Desde su hilo: no destruirla ahí adentro. Lanza CaptureError si no abre.
std::unique_ptr<Output> openOutput(std::function<void(const std::string&)> onLost);

} // namespace ifb
