// tallybridge-ifb: el audio del IFB de la 2.0 para Windows, como programa aparte. La app (WinUI 3) lo abre y le habla
// igual que al motor (core/cmd/motor): una línea JSON por mensaje por la entrada y la salida estándar. Así una falla
// del audio no se lleva la ventana ni el tally. Los tokens los pide el motor (core/ifb.go); acá solo llegan.
//
//   app → ifb   {"id":1,"method":"publish","args":{…}}
//   ifb → app   {"id":1,"ok":true,"result":…}   o   {"id":1,"ok":false,"error":"…","kind":"…"}
//   ifb → app   {"event":{"type":"return","data":{…}}}
//
// Si la app se cierra (la entrada se acaba), sale de la sala y termina.
#include <cstdio>
#include <iostream>
#include <map>
#include <string>

#include <nlohmann/json.hpp>

#include "captura.hpp"
#include "cue.hpp"
#include "reloj.hpp"
#include "retorno.hpp"
#include "salida.hpp"

#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#endif

using json = nlohmann::json;
using namespace ifb;

namespace {

std::mutex outM;
void send(const json& j) {
    // Los nombres de los dispositivos podrían traer algo que no es UTF-8: se reemplaza en vez de fallar.
    auto s = j.dump(-1, ' ', false, json::error_handler_t::replace) + "\n";
    std::lock_guard l(outM);
    std::fwrite(s.data(), 1, s.size(), stdout);
    std::fflush(stdout);
}
void event(const char* type, json data) { send({{"event", {{"type", type}, {"data", std::move(data)}}}}); }

class App {
public:
    App() : ret_(loop_, {
        [](const std::string& st, const std::string& why) { event("return", {{"state", st}, {"reason", why}}); },
        [](const std::vector<std::string>& ids) { event("participants", {{"identities", ids}}); }}),
        cue_(loop_.mixer, [](const std::string& st, const std::string& why) { event("cue", {{"state", st}, {"reason", why}}); }) {}

    json call(const std::string& m, const json& a) {
        if (m == "inputs") {
            json l = json::array();
            for (auto& i : listInputs(a.value("outputs", false)))
                l.push_back({{"id", i.id}, {"name", i.name}, {"channels", i.channels}, {"rate", i.rate}, {"default", i.isDefault}, {"output", i.output},
                             {"bus", i.bus}, {"microphone", i.microphone}});
            return l;
        }
        if (m == "capture") return capture(a);
        if (m == "publish") {
            ret_.publish(a.at("livekitUrl"), a.at("token"), a.value("trackName", "ifb-program-minus"), a.value("talent", std::vector<std::string>{}));
            return nullptr;
        }
        if (m == "talent") { ret_.setTalent(a.at("talent")); return nullptr; }
        if (m == "unpublish") { ret_.close(); return nullptr; }
        if (m == "cueConnect") { cue_.connect(a.at("livekitUrl"), a.at("token"), a.value("trackName", "ifb-director-cue"), a.value("director", "")); return nullptr; }
        if (m == "cueDirector") { cue_.setDirector(a.value("director", "")); return nullptr; }
        if (m == "cueClose") { cue_.close(); return nullptr; }
        if (m == "monitor") return monitor(a.value("on", false));
        if (m == "levels") {
            auto v = loop_.mixer.takeLevels();
            auto h = loop_.takeHealth();
            return {{"program", v.programDb}, {"programPeak", v.programPeakDb}, {"programUnducked", v.programUnduckedDb},
                    {"cue", v.cueDb}, {"cuePeak", v.cuePeakDb}, {"output", v.outputDb}, {"outputPeak", v.outputPeakDb},
                    {"reduction", v.reductionDb}, {"ducked", v.ducked}, {"voice", v.cueVoice},
                    {"buffered", loop_.program.bufferedSeconds()},
                    {"health", {{"blocks", h.blocks}, {"late", h.late}, {"failed", h.failed}, {"programCuts", h.programCuts}, {"cueCuts", h.cueCuts}, {"maxLateMs", h.maxLateMs}, {"maxSendMs", h.maxSendMs}}}};
        }
        throw std::runtime_error("método desconocido: " + m);
    }

    void close() { watch_.reset(); cue_.close(); ret_.close(); monitor(false); std::lock_guard l(m_); capture_.reset(); }

private:
    /// {} la cierra; {"id","channel","stereo"} abre una entrada; {"tone":hz,"db":…,"rate":…} es para probar.
    json capture(const json& a) {
        std::lock_guard l(m_);
        capture_.reset();
        loop_.program.reset();
        auto audio = [this](const float* p, int n, double rate) { loop_.program.write(p, n, rate); };
        if (a.contains("tone")) capture_ = openTone(a["tone"], a.value("db", -20.0), a.value("rate", 48000.0), audio);
        else if (a.contains("id")) {
            CaptureConfig c{a["id"], a.value("channel", 1), a.value("stereo", false)};
            capture_ = openCapture(c, audio, [id = c.id](const std::string& why) { event("inputLost", {{"id", id}, {"detail", why}}); });
        } else return nullptr;
        return {{"rate", capture_->rate()}, {"channels", capture_->channels()}};
    }

    /// «Escuchar»: lo que recibe el Talent, por la salida predeterminada.
    json monitor(bool on) {
        std::lock_guard l(monitorM_);
        loop_.setMonitor(nullptr);
        output_.reset();
        if (!on) return nullptr;
        output_ = openOutput([](const std::string& why) { event("monitorLost", {{"detail", why}}); });
        loop_.setMonitor(output_->ring());
        return nullptr;
    }

    MixLoop loop_;
    std::mutex m_, monitorM_;
    std::unique_ptr<Capture> capture_;
    std::unique_ptr<Output> output_;
    std::unique_ptr<InputWatch> watch_ = watchInputs([] { event("inputsChanged", json::object()); });
    Return ret_;
    Cue cue_;
};

} // namespace

int main() {
#ifdef _WIN32
    _setmode(_fileno(stdin), _O_BINARY);
    _setmode(_fileno(stdout), _O_BINARY);
    // Windows baja el ritmo de los programas sin ventana al frente, y con eso el reloj de la mezcla: este no.
    PROCESS_POWER_THROTTLING_STATE p{PROCESS_POWER_THROTTLING_CURRENT_VERSION,
        PROCESS_POWER_THROTTLING_EXECUTION_SPEED | PROCESS_POWER_THROTTLING_IGNORE_TIMER_RESOLUTION, 0};
    SetProcessInformation(GetCurrentProcess(), ProcessPowerThrottling, &p, sizeof p);
#endif
    startSdk();
    {
        App app;
        std::mutex m;
        std::condition_variable cv;
        int busy = 0;
        std::string line;
        while (std::getline(std::cin, line)) {
            if (line.find_first_not_of(" \r\t") == std::string::npos) continue;
            json req = json::parse(line, nullptr, false);
            if (req.is_discarded() || !req.is_object() || !req.contains("method")) { send({{"id", 0}, {"ok", false}, {"error", "pedido inválido"}}); continue; }
            { std::lock_guard l(m); busy++; }
            // Cada llamada aparte, como el motor: publish bloquea hasta 15 s y mientras tanto se puede cancelar.
            std::thread([&, req = std::move(req)] {
                json id = req.value("id", 0);
                try {
                    json r = app.call(req["method"], req.value("args", json::object()));
                    send({{"id", id}, {"ok", true}, {"result", std::move(r)}});
                } catch (const CaptureError& e) {
                    send({{"id", id}, {"ok", false}, {"error", e.what()}, {"kind", e.kind}});
                } catch (const std::exception& e) {
                    send({{"id", id}, {"ok", false}, {"error", e.what()}});
                }
                std::lock_guard l(m);
                busy--;
                cv.notify_all();
            }).detach();
        }
        // La app se cerró: salir de la sala, sin quedarse esperando si algo no contesta.
        std::thread([] { std::this_thread::sleep_for(std::chrono::seconds(4)); std::_Exit(3); }).detach();
        app.close();
        std::unique_lock l(m);
        cv.wait(l, [&] { return busy == 0; });
    }
    livekit::shutdown();
    std::fflush(stdout);
    std::_Exit(0); // sin esperar a los hilos del SDK
}
