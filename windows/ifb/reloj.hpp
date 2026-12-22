// Un latido cada 10 ms que no se atrasa: el de la mezcla y el del tono de prueba.
#pragma once

#include <chrono>
#include <thread>

#ifdef _WIN32
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <avrt.h>
#ifndef CREATE_WAITABLE_TIMER_HIGH_RESOLUTION
#define CREATE_WAITABLE_TIMER_HIGH_RESOLUTION 0x00000002
#endif
#endif

namespace ifb {

using Clock = std::chrono::steady_clock;

/// Se arma y se usa en un solo hilo. En Windows, ese hilo queda con la prioridad de audio del sistema.
class Metronome {
public:
    explicit Metronome(std::chrono::nanoseconds step = std::chrono::milliseconds(10)) : step_(step), next_(Clock::now()) {
#ifdef _WIN32
        // El reloj común de Windows salta de a 15,6 ms: hace falta el temporizador de alta resolución.
        timer_ = CreateWaitableTimerExW(nullptr, nullptr, CREATE_WAITABLE_TIMER_HIGH_RESOLUTION, TIMER_ALL_ACCESS);
        DWORD task = 0;
        mmcss_ = AvSetMmThreadCharacteristicsW(L"Pro Audio", &task);
#endif
    }
    ~Metronome() {
#ifdef _WIN32
        if (mmcss_) AvRevertMmThreadCharacteristics(mmcss_);
        if (timer_) CloseHandle(timer_);
#endif
    }
    Metronome(const Metronome&) = delete;
    Metronome& operator=(const Metronome&) = delete;

    /// Espera al próximo latido. Devuelve con cuánto atraso llegó. Si el equipo estuvo dormido (más de 200 ms),
    /// sigue desde ahora en vez de mandar todo junto.
    std::chrono::nanoseconds wait() {
        next_ += step_;
        auto now = Clock::now();
        if (next_ > now) {
#ifdef _WIN32
            LARGE_INTEGER due;
            due.QuadPart = -std::max<LONGLONG>(1, std::chrono::duration_cast<std::chrono::nanoseconds>(next_ - now).count() / 100);
            if (timer_ && SetWaitableTimer(timer_, &due, 0, nullptr, nullptr, FALSE)) WaitForSingleObject(timer_, INFINITE);
            else std::this_thread::sleep_until(next_);
#else
            std::this_thread::sleep_until(next_);
#endif
        }
        auto late = Clock::now() - next_;
        if (late > std::chrono::milliseconds(200)) next_ = Clock::now();
        return late;
    }

private:
    std::chrono::nanoseconds step_;
    Clock::time_point next_;
#ifdef _WIN32
    HANDLE timer_ = nullptr, mmcss_ = nullptr;
#endif
};

} // namespace ifb
