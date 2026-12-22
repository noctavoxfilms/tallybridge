#include <atomic>
#include <cmath>
#include <thread>
#include <vector>

#include "captura.hpp"
#include "reloj.hpp"

namespace ifb {
namespace {

class Tone : public Capture {
public:
    Tone(double hz, double db, double rate, OnAudio f) : rate_(rate) {
        thread_ = std::thread([=, this] {
            const int n = int(rate / 100);
            const double amp = std::pow(10, db / 20), step = 2 * 3.14159265358979 * hz / rate;
            double phase = 0;
            std::vector<float> b(n);
            Metronome m;
            while (!stop_) {
                for (auto& s : b) { s = float(amp * std::sin(phase)); phase += step; }
                phase = std::fmod(phase, 2 * 3.14159265358979);
                f(b.data(), n, rate);
                m.wait();
            }
        });
    }
    ~Tone() override { stop_ = true; thread_.join(); }
    double rate() const override { return rate_; }
    int channels() const override { return 1; }

private:
    double rate_;
    std::atomic<bool> stop_{false};
    std::thread thread_;
};

} // namespace

std::unique_ptr<Capture> openTone(double hz, double db, double rate, OnAudio f) {
    return std::make_unique<Tone>(hz, db, rate, std::move(f));
}

#ifndef _WIN32
// Fuera de Windows el programa solo se usa para probar, con el tono.
std::vector<InputInfo> systemInputs(bool) { return {}; }
std::unique_ptr<InputWatch> systemWatch(std::function<void()>) { return nullptr; }
std::unique_ptr<Capture> systemCapture(const CaptureConfig&, OnAudio, OnLost) {
    throw CaptureError("notFound", "sin entradas de audio en este sistema");
}
#endif

} // namespace ifb
