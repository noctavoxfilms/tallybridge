// La mezcla del IFB en C++: la misma de la Mac (mac/Sources/IFBDSP), número por número. Programa con duck, suma
// del Cue, limitador y medidores; sin LiveKit ni Windows, así se prueba en cualquier sistema (pruebas.cpp).
// Si se cambia un valor acá, se cambia también en la Mac.
//
// ChromiumCompressor: el limitador es el compresor de Chromium (DynamicsCompressorKernel, de WebKit/Blink,
// licencia tipo BSD), para que el retorno suene igual que en la 1.5.
//
// Copyright (C) 2011 Google Inc. All rights reserved. (algoritmo original)
// Redistribution and use in source and binary forms, with or without modification, are permitted
// provided that the following conditions are met: (1) Redistributions of source code must retain the
// above copyright notice, this list of conditions and the following disclaimer. (2) Redistributions in
// binary form must reproduce the above copyright notice, this list of conditions and the following
// disclaimer in the documentation and/or other materials provided with the distribution. (3) Neither
// the name of Apple Computer, Inc. ("Apple") nor the names of its contributors may be used to endorse or
// promote products derived from this software without specific prior written permission.
// THIS SOFTWARE IS PROVIDED BY APPLE AND ITS CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES,
// INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR
// PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL APPLE OR ITS CONTRIBUTORS BE LIABLE FOR ANY DIRECT,
// INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO,
// PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
// HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
// (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED
// OF THE POSSIBILITY OF SUCH DAMAGE.
#pragma once

#include <algorithm>
#include <array>
#include <cmath>
#include <functional>
#include <mutex>
#include <vector>

namespace ifb {

inline constexpr float kPi = 3.14159265358979323846f;

inline float dbToLinear(float db) { return std::pow(10.0f, 0.05f * db); }
inline float linearToDb(float x) { return 20 * std::log10(x); }
inline float toDb(float x) { return x > 1e-6f ? 20 * std::log10(x) : -120.0f; }
inline bool finito(float x) { return std::isfinite(x); }

struct CompressorSettings {
    float thresholdDb = -3, kneeDb = 6, ratio = 12, attack = 0.003f, release = 0.25f, preDelay = 0.006f, postGainDb = 0;
    // Liberación adaptativa: fracción de la liberación con −15, −10, −5 y 0 dB de compresión.
    std::array<float, 4> releaseZones{0.09f, 0.16f, 0.42f, 0.98f};
};

/// Compresor de Chromium, mono. Lo usa solo el hilo del audio.
class ChromiumCompressor {
public:
    explicit ChromiumCompressor(float sampleRate, CompressorSettings s = {}) : settings_(s) {
        int pre = std::clamp(int(s.preDelay * sampleRate), 0, kDelay - 1);
        read_ = (write_ - pre) & kMask;
        attackFrames_ = std::max(0.001f, s.attack) * sampleRate;
        satReleaseFrames_ = 0.0025f * sampleRate;
        float rf = sampleRate * s.release;
        float y1 = rf * s.releaseZones[0], y2 = rf * s.releaseZones[1], y3 = rf * s.releaseZones[2], y4 = rf * s.releaseZones[3];
        // Polinomio de 4.º grado que pasa por (0,y1) (1,y2) (2,y3) (3,y4), como en Chromium.
        kA_ = 0.9999999999999998f * y1 + 1.8432219684323923e-16f * y2 - 1.9373394351676423e-16f * y3 + 8.824516011816245e-18f * y4;
        kB_ = -1.5788320352845888f * y1 + 2.3305837032074286f * y2 - 0.9141194204840429f * y3 + 0.1623677525612032f * y4;
        kC_ = 0.5334142869106424f * y1 - 1.272736789213631f * y2 + 0.9258856042207512f * y3 - 0.18656310191776226f * y4;
        kD_ = 0.08783463138207234f * y1 - 0.1694162967925622f * y2 + 0.08588057951595272f * y3 - 0.00429891410546283f * y4;
        kE_ = -0.042416883008123074f * y1 + 0.1115693827987602f * y2 - 0.09764676325265872f * y3 + 0.028494263462021576f * y4;

        linearThreshold_ = dbToLinear(s.thresholdDb);
        slope_ = 1 / s.ratio;
        k_ = kAtSlope(slope_);
        kneeThresholdDb_ = s.thresholdDb + s.kneeDb;
        kneeThreshold_ = dbToLinear(kneeThresholdDb_);
        yKneeThresholdDb_ = linearToDb(kneeCurve(kneeThreshold_, k_));
        // Ganancia de compensación: 1 / curva(1), suavizada con ^0,6 (afinación de Chromium).
        makeup_ = dbToLinear(s.postGainDb) * std::pow(1 / saturate(1), 0.6f);
    }

    /// La compensación fija que aplica a todo, en dB (≈ +0,68 con los valores de la 1.5).
    float makeupDb() const { return linearToDb(makeup_); }
    /// Lo que redujo la última vez, en dB (0 o negativo).
    float reductionDb() const { return reductionDb_; }
    /// La curva estática (sin envolvente), con la compensación.
    float staticCurveDb(float inputDb) const { return linearToDb(saturate(dbToLinear(inputDb)) * makeup_); }

    void process(float* x, int frames) {
        float minGain = 1;
        for (int f = 0; f < frames; f++) {
            if (division_ == 0) startDivision();
            division_ = (division_ + 1) % 32;

            float s = x[f];
            delay_[write_] = s;
            float peak = std::fabs(s);
            float attenuation = peak <= 0.0001f ? 1 : saturate(peak) / peak;
            float attenuationDb = std::max(2.0f, -linearToDb(attenuation));
            float satReleaseRate = dbToLinear(attenuationDb / satReleaseFrames_) - 1;
            float rate = attenuation > detector_ ? satReleaseRate : 1;
            detector_ += (attenuation - detector_) * rate;
            detector_ = std::min(1.0f, detector_);
            if (!finito(detector_)) detector_ = 1;

            if (envelopeRate_ < 1) gain_ += (scaledDesired_ - gain_) * envelopeRate_;
            else gain_ = std::min(1.0f, gain_ * envelopeRate_);
            float warped = std::sin(kPi / 2 * gain_);
            minGain = std::min(minGain, warped);
            x[f] = delay_[read_] * (makeup_ * warped);
            read_ = (read_ + 1) & kMask;
            write_ = (write_ + 1) & kMask;
        }
        if (std::fabs(detector_) < 1e-30f) detector_ = 0;
        if (std::fabs(gain_) < 1e-30f) gain_ = 0;
        reductionDb_ = linearToDb(minGain);
    }

private:
    static constexpr int kDelay = 1024, kMask = kDelay - 1;

    float kneeCurve(float x, float k) const {
        if (x < linearThreshold_) return x;
        return linearThreshold_ + (1 - std::exp(-k * (x - linearThreshold_))) / k;
    }
    float saturate(float x) const {
        if (x < kneeThreshold_) return kneeCurve(x, k_);
        return dbToLinear(yKneeThresholdDb_ + slope_ * (linearToDb(x) - kneeThresholdDb_));
    }
    float slopeAt(float x, float k) const {
        if (x < linearThreshold_) return 1;
        float x2 = x * 1.001f;
        return (linearToDb(kneeCurve(x2, k)) - linearToDb(kneeCurve(x, k))) / (linearToDb(x2) - linearToDb(x));
    }
    float kAtSlope(float desired) const {
        float x = dbToLinear(settings_.thresholdDb + settings_.kneeDb), minK = 0.1f, maxK = 10000, k = 5;
        for (int i = 0; i < 15; i++) {
            if (slopeAt(x, k) < desired) maxK = k; else minK = k;
            k = std::sqrt(minK * maxK);
        }
        return k;
    }
    void startDivision() {
        if (!finito(detector_)) detector_ = 1;
        scaledDesired_ = std::asin(detector_) / (kPi / 2);
        float diffDb = linearToDb(gain_ / scaledDesired_);
        if (scaledDesired_ > gain_) { // liberando
            maxAttackDiffDb_ = -1;
            if (!finito(diffDb)) diffDb = -1;
            float x = 0.25f * (std::min(0.0f, std::max(-12.0f, diffDb)) + 12);
            float x2 = x * x, x3 = x2 * x, x4 = x2 * x2;
            envelopeRate_ = dbToLinear(5 / (kA_ + kB_ * x + kC_ * x2 + kD_ * x3 + kE_ * x4));
        } else {
            if (!finito(diffDb)) diffDb = 1;
            if (maxAttackDiffDb_ == -1 || maxAttackDiffDb_ < diffDb) maxAttackDiffDb_ = diffDb;
            float eff = std::max(0.5f, maxAttackDiffDb_);
            envelopeRate_ = 1 - std::pow(0.25f / eff, 1 / attackFrames_);
        }
    }

    CompressorSettings settings_;
    float linearThreshold_ = 0, slope_ = 0, kneeThresholdDb_ = 0, kneeThreshold_ = 0, yKneeThresholdDb_ = 0, k_ = 0;
    float detector_ = 0, gain_ = 1, maxAttackDiffDb_ = -1, envelopeRate_ = 1, scaledDesired_ = 1;
    float attackFrames_ = 0, satReleaseFrames_ = 0, kA_ = 0, kB_ = 0, kC_ = 0, kD_ = 0, kE_ = 0;
    float makeup_ = 1, reductionDb_ = 0;
    int division_ = 0, read_ = 0, write_ = 0;
    std::array<float, kDelay> delay_{};
};

namespace tuning {
inline constexpr float duckGain = 0.2511886432f; // −12 dB
inline constexpr float duckDownTau = 0.018f;
inline constexpr float duckUpTau = 0.075f;
inline constexpr float voiceRMS = 0.0063f;  // ≈ −44 dBFS
inline constexpr double voiceOn = 0.030;    // la 1.5: 2 cuadros a 60 Hz
inline constexpr double voiceOff = 0.250;   // la 1.5: 15 cuadros a 60 Hz
}

/// Medidor por ventanas: suma lo que pasa entre dos lecturas.
struct Window {
    double sumSq = 0;
    long count = 0;
    float peak = 0;
    void add(float s) { sumSq += double(s) * s; count++; peak = std::max(peak, std::fabs(s)); }
    void merge(const Window& b) { sumSq += b.sumSq; count += b.count; peak = std::max(peak, b.peak); }
    void take(float& rmsDb, float& peakDb) {
        rmsDb = count ? toDb(float(std::sqrt(sumSq / double(count)))) : -120;
        peakDb = count ? toDb(peak) : -120;
        *this = Window();
    }
};

/// Buffer entre dos relojes: se escribe a la frecuencia de quien llega y se lee a `outRate`, con interpolación
/// lineal. Sirve para el Cue (llega de LiveKit en bloques sueltos) y para la entrada de la consola (su reloj no
/// es el de la mezcla). La lectura acelera o frena hasta un 0,2 % según cuánto haya guardado respecto de `target`.
/// Espera a tener `target` antes de sonar; si se vacía, vuelve a esperar; si junta más de `maxFill`, tira lo viejo.
class DriftRing {
public:
    explicit DriftRing(double outRate, double target = 0.040, double maxFill = 0.200)
        : outRate_(outRate), target_(target), max_(maxFill), buf_(1 << 17) {}

    void reset() { std::lock_guard l(m_); clear(); }

    double bufferedSeconds() const { std::lock_guard l(m_); return inRate_ > 0 ? fill_ / inRate_ : 0; }

    void write(const float* p, int count, double rate) {
        if (count <= 0 || rate <= 0) return;
        std::lock_guard l(m_);
        if (rate != inRate_) { clear(); inRate_ = rate; } // cambió el formato: empezar de nuevo
        const int cap = int(buf_.size());
        int n = std::min(count, cap), w = (r_ + fill_) & (cap - 1);
        for (int i = count - n; i < count; i++) { buf_[w] = p[i]; w = (w + 1) & (cap - 1); }
        fill_ += n;
        if (fill_ > cap) { r_ = (r_ + fill_ - cap) & (cap - 1); fill_ = cap; }
        if (fill_ > max_ * inRate_) { // se juntó demasiado: quedarse con los últimos `target`
            int keep = int(target_ * inRate_);
            r_ = (r_ + fill_ - keep) & (cap - 1);
            fill_ = keep; frac_ = 0; smooth_ = target_;
        }
    }

    /// Llena `count` muestras; lo que falta va en silencio. Devuelve cuántas eran audio de verdad.
    int read(float* out, int count) {
        std::lock_guard l(m_);
        if (inRate_ <= 0) { std::fill_n(out, count, 0.0f); return 0; }
        double sec = fill_ / inRate_;
        if (priming_) {
            if (sec < target_) { std::fill_n(out, count, 0.0f); return 0; }
            priming_ = false;
            smooth_ = sec;
        }
        // Corrección por deriva, con el nivel suavizado (~1 s) para que los bloques no muevan el tono.
        smooth_ += (sec - smooth_) * std::min(1.0, count / outRate_);
        double err = (smooth_ - target_) / target_;
        double step = inRate_ / outRate_ * (1 + std::clamp(err * 0.002, -0.002, 0.002));
        const int cap = int(buf_.size());
        int i = 0;
        while (i < count) {
            if (fill_ < 2) break;
            float a = buf_[r_], b = buf_[(r_ + 1) & (cap - 1)];
            out[i++] = a + (b - a) * float(frac_);
            frac_ += step;
            while (frac_ >= 1 && fill_ >= 2) { frac_ -= 1; r_ = (r_ + 1) & (cap - 1); fill_--; }
        }
        if (i < count) { std::fill(out + i, out + count, 0.0f); priming_ = true; cuts_++; } // se vació: esperar otra vez `target`
        return i;
    }

    /// Cuántas veces se quedó sin audio desde la última consulta (para el registro).
    int takeCuts() { std::lock_guard l(m_); int c = cuts_; cuts_ = 0; return c; }

private:
    void clear() { r_ = 0; fill_ = 0; frac_ = 0; priming_ = true; smooth_ = 0; }

    mutable std::mutex m_;
    double outRate_, target_, max_;
    std::vector<float> buf_;
    int r_ = 0, fill_ = 0, cuts_ = 0;
    double frac_ = 0, inRate_ = 0, smooth_ = 0;
    bool priming_ = true;
};

/// Lo que muestran los medidores, en dBFS (−120 = silencio).
struct Levels {
    float programDb = -120, programPeakDb = -120; // el programa que se manda, con el duck
    float programUnduckedDb = -120;               // el mismo sin el duck (la barra clara)
    float cueDb = -120, cuePeakDb = -120;
    float outputDb = -120, outputPeakDb = -120;   // lo que recibe el Talent: programa + Cue, limitado
    float reductionDb = 0;                        // lo que bajó el limitador (0 o negativo)
    bool ducked = false, cueVoice = false;
};

/// La cadena: programa × duck → + Cue → limitador, en mono. Un solo hilo llama a `process`.
class Mixer {
public:
    explicit Mixer(float sampleRate, CompressorSettings s = {})
        : cue(sampleRate), rate_(sampleRate), limiter_(sampleRate, s),
          down_(1 - std::exp(-1 / (tuning::duckDownTau * sampleRate))),
          up_(1 - std::exp(-1 / (tuning::duckUpTau * sampleRate))), cueBlock_(4096) {}

    DriftRing cue;
    /// Avisa, en el hilo del audio, cuando cambia la voz del Director.
    std::function<void(bool)> onVoiceChange;

    float makeupDb() const { return limiter_.makeupDb(); }

    /// Hay o no una pista del Director mezclada. Al sacarla: sin duck y el Cue en cero.
    void setCueConnected(bool on) {
        { std::lock_guard l(m_); cueOn_ = on; }
        if (!on) cue.reset();
    }

    void process(float* x, int frames) {
        if (frames <= 0) return;
        bool on;
        { std::lock_guard l(m_); on = cueOn_; }
        if (int(cueBlock_.size()) < frames) cueBlock_.resize(frames);
        float cueSq = 0;
        if (on) {
            cue.read(cueBlock_.data(), frames);
            for (int i = 0; i < frames; i++) cueSq += cueBlock_[i] * cueBlock_[i];
        }

        // Detector de voz, por tiempo.
        double dt = frames / double(rate_);
        float rms = on ? std::sqrt(cueSq / frames) : 0;
        bool voice = voice_;
        if (on && rms >= tuning::voiceRMS) {
            signal_ += dt; silence_ = 0;
            if (signal_ >= tuning::voiceOn - 1e-6) voice = true;
        } else {
            signal_ = 0; silence_ += dt;
            if (silence_ >= tuning::voiceOff - 1e-6 || !on) voice = false;
        }
        if (voice != voice_) { voice_ = voice; if (onVoiceChange) onVoiceChange(voice); }
        float target = voice_ ? tuning::duckGain : 1;

        Window wP, wU, wC, wO;
        for (int f = 0; f < frames; f++) {
            gain_ += (target - gain_) * (target < gain_ ? down_ : up_); // como setTargetAtTime
            float c = on ? cueBlock_[f] : 0, s = x[f];
            wC.add(c); wU.add(s); wP.add(s * gain_);
            x[f] = s * gain_ + c;
        }
        limiter_.process(x, frames);
        for (int f = 0; f < frames; f++) wO.add(x[f]);

        std::lock_guard l(m_);
        program_.merge(wP); unducked_.merge(wU); cueW_.merge(wC); out_.merge(wO);
        reduction_ = std::min(reduction_, limiter_.reductionDb());
        ducked_ = target < 1;
        voiceSeen_ = voice_;
    }

    /// Lee y reinicia los medidores.
    Levels takeLevels() {
        std::lock_guard l(m_);
        Levels v;
        float nada;
        program_.take(v.programDb, v.programPeakDb);
        unducked_.take(v.programUnduckedDb, nada);
        cueW_.take(v.cueDb, v.cuePeakDb);
        out_.take(v.outputDb, v.outputPeakDb);
        v.reductionDb = reduction_;
        reduction_ = 0;
        v.ducked = ducked_;
        v.cueVoice = voiceSeen_;
        return v;
    }

private:
    float rate_;
    ChromiumCompressor limiter_;
    float down_, up_, gain_ = 1;
    double signal_ = 0, silence_ = 0;
    bool voice_ = false;
    std::vector<float> cueBlock_;
    std::mutex m_;
    bool cueOn_ = false, ducked_ = false, voiceSeen_ = false;
    Window program_, unducked_, cueW_, out_;
    float reduction_ = 0;
};

} // namespace ifb
