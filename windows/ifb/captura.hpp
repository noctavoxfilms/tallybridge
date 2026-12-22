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
    std::string bus;         // por dónde está conectada: "usb", "hdaudio", "bthhfenum", "root" (virtual)…
    bool microphone = false; // Windows la tiene como micrófono o auricular (y no como entrada de línea)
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

/// Mientras vive, avisa (desde su hilo) cuando se conecta o se quita un dispositivo de audio.
class InputWatch {
public:
    virtual ~InputWatch() = default;
};

std::vector<InputInfo> listInputs(bool withOutputs);
std::unique_ptr<Capture> openCapture(const CaptureConfig&, OnAudio, OnLost);
std::unique_ptr<InputWatch> watchInputs(std::function<void()>);
std::unique_ptr<Capture> openTone(double hz, double db, double rate, OnAudio);

// Las del sistema (captura_wasapi.cpp). Las de arriba usan estas, o las de mentira si se piden (captura_prueba.cpp).
std::vector<InputInfo> systemInputs(bool withOutputs);
std::unique_ptr<Capture> systemCapture(const CaptureConfig&, OnAudio, OnLost);
std::unique_ptr<InputWatch> systemWatch(std::function<void()>);

} // namespace ifb
