// Entradas de mentira, para probar la app sin equipos (y en la sesión remota de Windows, que no ve las del equipo):
// si la variable TALLYBRIDGE_IFB_ENTRADAS nombra un archivo, la lista sale de ahí, una entrada por línea:
//
//     id|nombre|canales|bus|micrófono (0/1)|nivel en dBFS   o   denied / failed en lugar del nivel
//
// Suenan con un tono de 440 Hz. Borrar la línea es desenchufarla. Sin la variable no cambia nada.
#include <atomic>
#include <chrono>
#include <cstdlib>
#include <fstream>
#include <mutex>
#include <sstream>
#include <thread>

#include "captura.hpp"

namespace ifb {
namespace {

const char* file() {
    static const char* f = std::getenv("TALLYBRIDGE_IFB_ENTRADAS");
    return f && *f ? f : nullptr;
}

struct Fake { InputInfo info; std::string level; };

std::vector<Fake> read() {
    std::vector<Fake> out;
    std::ifstream in(file());
    for (std::string l; std::getline(in, l);) {
        if (!l.empty() && l.back() == '\r') l.pop_back();
        std::vector<std::string> p;
        std::stringstream ss(l);
        for (std::string x; std::getline(ss, x, '|');) p.push_back(x);
        if (p.size() < 6) continue;
        Fake f;
        f.info.id = p[0];
        f.info.name = p[1];
        f.info.channels = std::atoi(p[2].c_str());
        f.info.rate = 48000;
        f.info.bus = p[3];
        f.info.microphone = p[4] == "1";
        f.level = p[5];
        out.push_back(f);
    }
    return out;
}

bool has(const std::vector<Fake>& l, const std::string& id) {
    for (auto& f : l) if (f.info.id == id) return true;
    return false;
}

/// Mira el archivo cada 100 ms y avisa si `f` lo pide.
class Poll {
public:
    explicit Poll(std::function<bool()> f) : thread_([this, f = std::move(f)] {
        while (!stop_) { std::this_thread::sleep_for(std::chrono::milliseconds(100)); if (!stop_ && !f()) return; }
    }) {}
    ~Poll() { stop_ = true; thread_.join(); }

private:
    std::atomic<bool> stop_{false};
    std::thread thread_;
};

class FakeCapture : public Capture {
public:
    FakeCapture(const Fake& f, OnAudio a, OnLost lost)
        : channels_(f.info.channels),
          tone_(openTone(440, std::atof(f.level.c_str()), 48000, [this, a = std::move(a)](const float* b, int n, double rate) { if (!gone_) a(b, n, rate); })),
          poll_([this, id = f.info.id, lost = std::move(lost)] {
              if (has(read(), id)) return true;
              gone_ = true; // desenchufada: no entrega nada más, como una de verdad
              lost("quitada");
              return false;
          }) {}
    double rate() const override { return 48000; }
    int channels() const override { return channels_; }

private:
    int channels_;
    std::atomic<bool> gone_{false};
    std::unique_ptr<Capture> tone_;
    Poll poll_;
};

class FakeWatch : public InputWatch {
public:
    explicit FakeWatch(std::function<void()> f) : poll_([f = std::move(f), last = list()]() mutable {
        if (auto now = list(); now != last) { last = now; f(); }
        return true;
    }) {}

private:
    static std::string list() { std::string s; for (auto& f : read()) s += f.info.id + "|" + f.level + "\n"; return s; }
    Poll poll_;
};

} // namespace

std::vector<InputInfo> listInputs(bool withOutputs) {
    if (!file()) return systemInputs(withOutputs);
    std::vector<InputInfo> l;
    for (auto& f : read()) l.push_back(f.info);
    return l;
}

std::unique_ptr<Capture> openCapture(const CaptureConfig& c, OnAudio a, OnLost l) {
    if (!file()) return systemCapture(c, std::move(a), std::move(l));
    for (auto& f : read()) {
        if (f.info.id != c.id) continue;
        if (f.level == "denied" || f.level == "failed") throw CaptureError(f.level, "de prueba");
        return std::make_unique<FakeCapture>(f, std::move(a), std::move(l));
    }
    throw CaptureError("notFound", "de prueba");
}

std::unique_ptr<InputWatch> watchInputs(std::function<void()> f) {
    if (!file()) return systemWatch(std::move(f));
    return std::make_unique<FakeWatch>(std::move(f));
}

} // namespace ifb
