// La entrada de audio del programa (Program-Minus). En Windows, WASAPI (captura_wasapi.cpp). El tono es para probar
// sin equipos, en cualquier sistema.
#pragma once

#include <functional>
#include <memory>
#include <stdexcept>
#include <string>
#include <vector>

namespace ifb {

struct InputInfo {
    std::string id, name; // UTF-8
    int channels = 0;
    double rate = 0;
    bool isDefault = false;
    bool output = false; // una salida, que se puede escuchar «de vuelta» (solo para pruebas)
};

struct CaptureConfig {
    std::string id;
    int firstChannel = 1; // desde 1, como en la Mac
    bool stereo = false;  // toma también el siguiente y los junta, (L+R)/2
};

/// kind: "notFound", "denied" o "failed".
struct CaptureError : std::runtime_error {
    std::string kind;
    CaptureError(std::string k, const std::string& detail) : std::runtime_error(detail), kind(std::move(k)) {}
};

/// Lo que llega, en mono y a la frecuencia del dispositivo. Lo llama el hilo de la captura.
using OnAudio = std::function<void(const float*, int, double)>;
/// La entrada desapareció o cambió. Desde el hilo de la captura: no destruir la captura ahí adentro.
using OnLost = std::function<void(const std::string&)>;

class Capture {
public:
    virtual ~Capture() = default; // para la captura y espera a su hilo
    virtual double rate() const = 0;
    virtual int channels() const = 0;
};

std::vector<InputInfo> listInputs(bool withOutputs);
std::unique_ptr<Capture> openCapture(const CaptureConfig&, OnAudio, OnLost);
std::unique_ptr<Capture> openTone(double hz, double db, double rate, OnAudio);

} // namespace ifb
