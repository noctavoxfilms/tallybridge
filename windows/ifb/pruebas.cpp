// Las pruebas de la mezcla: las mismas de la Mac (mac/Tests/IFBDSPTests). Sin argumentos las corre; con «volcar» escribe
// la salida de una mezcla fija, para compararla muestra por muestra con la de la Mac (comparar-mac.sh).
#include <cstdio>
#include <cstring>
#include <optional>

#include "mezcla.hpp"

using namespace ifb;

static int fallas = 0, hechas = 0;
#define ESPERAR(c, ...) do { hechas++; if (!(c)) { fallas++; std::printf("FALLÓ línea %d: %s  ", __LINE__, #c); std::printf(__VA_ARGS__); std::printf("\n"); } } while (0)

static std::vector<float> seno(float db, int n, float hz = 440, int start = 0, float rate = 48000) {
    double a = std::pow(10.0, double(db) / 20);
    std::vector<float> x(n);
    for (int i = 0; i < n; i++) x[i] = float(a * std::sin(2 * 3.14159265358979323846 * hz * (i + start) / rate));
    return x;
}
static float rmsDb(const std::vector<float>& x, size_t from) {
    float s = 0;
    for (size_t i = from; i < x.size(); i++) s += x[i] * x[i];
    return 20 * std::log10(std::sqrt(s / float(x.size() - from)));
}
static float picoDb(const std::vector<float>& x, size_t from) {
    float p = 0;
    for (size_t i = from; i < x.size(); i++) p = std::max(p, std::fabs(x[i]));
    return 20 * std::log10(p);
}
static std::vector<float> comprimir(std::vector<float> x, ChromiumCompressor& c, int block = 480) {
    for (size_t i = 0; i < x.size(); i += block) c.process(x.data() + i, int(std::min<size_t>(block, x.size() - i)));
    return x;
}

static void limitador() {
    const float curva[][2] = {{-40, -39.3f}, {-20, -19.3f}, {-10, -9.3f}, {-6, -5.3f}, {-3, -2.3f}, {0, -0.45f}, {3, 0.1f}, {6, 0.4f}, {12, 0.9f}};
    ChromiumCompressor c(48000);
    for (auto& p : curva) ESPERAR(std::fabs(c.staticCurveDb(p[0]) - p[1]) < 0.15f, "%g dB → %g", p[0], c.staticCurveDb(p[0]));
    ESPERAR(std::fabs(c.makeupDb() - 0.68f) < 0.05f, "%g", c.makeupDb());
    {
        auto x = seno(-20, 48000);
        auto y = comprimir(x, c);
        ESPERAR(std::fabs(rmsDb(y, 24000) - (rmsDb(x, 24000) + c.makeupDb())) < 0.1f, "%g", rmsDb(y, 24000));
        float g = std::pow(10.0f, c.makeupDb() / 20);
        for (int i = 30000; i < 30010; i++) ESPERAR(std::fabs(y[i] - x[i - 288] * g) < 1e-4f, "muestra %d", i); // 6 ms de anticipación
    }
    {
        ChromiumCompressor d(48000);
        float p = picoDb(comprimir(seno(6, 48000), d), 24000);
        ESPERAR(p < 1.5f && p > -3, "pico %g dBFS con +6 de entrada", p);
    }
    {
        ChromiumCompressor a(44100), b(44100);
        auto x = seno(6, 44100, 440, 0, 44100);
        auto ya = comprimir(x, a, 441), yb = comprimir(x, b, 32);
        for (int i = 0; i < 44100; i += 101) ESPERAR(std::fabs(ya[i] - yb[i]) < 1e-5f, "muestra %d", i);
    }
}

using Cue = std::function<std::optional<std::vector<float>>(double)>;
static void correr(Mixer& m, double seconds, Cue cue, std::function<void(double, const Levels&)> cada = {}) {
    double t = 0;
    int start = 0;
    while (t < seconds) {
        if (cue) if (auto c = cue(t)) m.cue.write(c->data(), int(c->size()), 48000);
        auto x = seno(-20, 480, 440, start);
        m.process(x.data(), 480);
        start += 480;
        t += 0.01;
        auto l = m.takeLevels();
        if (cada) cada(t, l);
    }
}

static void mezcla() {
    {
        Mixer m(48000);
        Levels u;
        correr(m, 0.5, {}, [&](double, const Levels& l) { u = l; });
        ESPERAR(std::fabs(u.programDb + 23.01f) < 0.1f, "%g", u.programDb);
        ESPERAR(!u.ducked && u.cueDb == -120, "%g", u.cueDb);
    }
    {
        Mixer m(48000);
        m.setCueConnected(true);
        double duck = -1, suelta = -1;
        Levels bajo, vuelta;
        int s = 0;
        correr(m, 2.0, [&](double t) -> std::optional<std::vector<float>> {
            if (t >= 1.0) return {};
            auto x = seno(-20, 480, 300, s);
            s += 480;
            return x;
        }, [&](double t, const Levels& l) {
            if (l.ducked && duck < 0) duck = t;
            if (t > 0.4 && t < 0.9) bajo = l;
            if (duck >= 0 && !l.ducked && suelta < 0 && t > 1) suelta = t;
            if (t > 1.9) vuelta = l;
        });
        ESPERAR(duck >= 0.06 && duck <= 0.09, "duck a los %g s", duck);
        ESPERAR(std::fabs(bajo.programDb - bajo.programUnduckedDb + 12) < 0.2f, "%g vs %g", bajo.programDb, bajo.programUnduckedDb);
        ESPERAR(bajo.cueVoice && bajo.cueDb > -30, "%g", bajo.cueDb);
        ESPERAR(suelta >= 1.25 && suelta <= 1.35, "suelta a los %g s", suelta);
        ESPERAR(std::fabs(vuelta.programDb - vuelta.programUnduckedDb) < 0.05f, "%g", vuelta.programDb);
    }
    {
        Mixer m(48000);
        m.setCueConnected(true);
        bool alguno = false;
        int s = 0;
        correr(m, 1.0, [&](double) { auto x = seno(-50, 480, 440, s); s += 480; return std::optional(x); }, [&](double, const Levels& l) { alguno |= l.ducked; });
        ESPERAR(!alguno, "un Cue mudo bajó el programa");
    }
    {
        Mixer m(48000);
        std::vector<bool> avisos;
        m.onVoiceChange = [&](bool v) { avisos.push_back(v); };
        m.setCueConnected(true);
        int s = 0;
        correr(m, 0.3, [&](double) { auto x = seno(-10, 480, 440, s); s += 480; return std::optional(x); });
        m.setCueConnected(false);
        Levels u;
        correr(m, 0.5, {}, [&](double, const Levels& l) { u = l; });
        ESPERAR(!u.ducked && !u.cueVoice && u.cueDb == -120, "%g", u.cueDb);
        ESPERAR(std::fabs(u.programDb - u.programUnduckedDb) < 0.05f, "%g", u.programDb);
        ESPERAR(avisos == (std::vector<bool>{true, false}), "%zu avisos", avisos.size());
    }
}

static void buffer() {
    {
        DriftRing r(48000);
        std::vector<float> b(480, 0.5f), o(480, 1.0f);
        r.write(b.data(), 480, 48000);
        ESPERAR(r.read(o.data(), 480) == 0, "tenía que esperar");
        for (float v : o) ESPERAR(v == 0, "%g", v);
        for (int i = 0; i < 3; i++) r.write(b.data(), 480, 48000);
        ESPERAR(r.read(o.data(), 480) == 480, "a los 40 ms");
        for (float v : o) ESPERAR(std::fabs(v - 0.5f) < 1e-6f, "%g", v);
        for (int i = 0; i < 100; i++) r.write(b.data(), 480, 48000);
        ESPERAR(r.bufferedSeconds() <= 0.2001, "%g", r.bufferedSeconds());
        while (r.bufferedSeconds() > 0.001) r.read(o.data(), 480);
        ESPERAR(r.read(o.data(), 480) == 0, "vacío");
        r.write(b.data(), 480, 48000);
        ESPERAR(r.read(o.data(), 480) == 0, "vuelve a esperar");
    }
    for (auto [in, out] : {std::pair{44100.0, 48000.0}, {48000.0, 44100.0}, {96000.0, 48000.0}}) {
        DriftRing r(out);
        int ib = int(in / 100), ob = int(out / 100);
        auto x = seno(-6, ib * 100, 1000, 0, float(in));
        std::vector<float> y, o(ob);
        for (int k = 0; k < 100; k++) {
            r.write(x.data() + k * ib, ib, in);
            if (r.read(o.data(), ob) == ob) y.insert(y.end(), o.begin(), o.end());
        }
        int z = 0;
        for (size_t i = 1; i < y.size(); i++) z += (y[i - 1] < 0) != (y[i] < 0);
        double e = double(y.size()) / out * 2000;
        ESPERAR(y.size() > size_t(ob * 90) && std::fabs(z - e) <= 3, "%d cruces, esperaba %g", z, e);
    }
    for (double ppm : {500.0, -500.0, 80.0}) { // 10 minutos con dos relojes que no coinciden
        DriftRing r(48000);
        double w = 0, minF = 1, maxF = 0;
        int wi = 0, vacios = 0;
        std::vector<float> o(480), c(600, 0.25f);
        for (int t = 0; t < 60000; t++) {
            w += 480 * (1 + ppm / 1e6);
            int n = int(w) - wi;
            wi += n;
            r.write(c.data(), n, 48000);
            int got = r.read(o.data(), 480);
            if (t > 10) {
                vacios += got < 480;
                minF = std::min(minF, r.bufferedSeconds());
                maxF = std::max(maxF, r.bufferedSeconds());
            }
        }
        ESPERAR(vacios == 0, "se vació %d veces", vacios);
        ESPERAR(minF > 0.015 && maxF < 0.090, "entre %g y %g s", minF, maxF);
    }
}

/// 3 s de programa a +3 dBFS con un Cue de 1 s: pasa por el duck, la suma y el limitador a fondo.
static void volcar() {
    Mixer m(48000);
    m.setCueConnected(true);
    for (int k = 0; k < 300; k++) {
        if (k >= 100 && k < 200) { auto c = seno(-12, 480, 300, k * 480); m.cue.write(c.data(), 480, 48000); }
        auto x = seno(3, 480, 440, k * 480);
        m.process(x.data(), 480);
        for (int i = 0; i < 480; i += 48) std::printf("%.6f\n", x[i]);
    }
}

int main(int argc, char** argv) {
    if (argc > 1 && !std::strcmp(argv[1], "volcar")) { volcar(); return 0; }
    limitador();
    mezcla();
    buffer();
    std::printf("%d comprobaciones, %d fallas\n%s\n", hechas, fallas, fallas ? "FALLÓ" : "TODO PASÓ");
    return fallas ? 1 : 0;
}
