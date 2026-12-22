// Lo común de la captura y la salida con WASAPI. Solo para los .cpp que la usan.
#pragma once

#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>

#include "captura.hpp"
#include "reloj.hpp"

#include <audioclient.h>
#include <mmdeviceapi.h>
#include <ksmedia.h>
#include <wrl/client.h>

namespace ifb {

using Microsoft::WRL::ComPtr;

struct Com {
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    ~Com() { if (SUCCEEDED(hr)) CoUninitialize(); }
};

inline std::string code(const char* what, HRESULT hr) {
    char b[96];
    std::snprintf(b, sizeof b, "%s (0x%08lX)", what, static_cast<unsigned long>(hr));
    return b;
}

inline void check(HRESULT hr, const char* what) {
    if (SUCCEEDED(hr)) return;
    // Configuración → Privacidad → Micrófono apagado para las apps de escritorio.
    if (hr == E_ACCESSDENIED) throw CaptureError("denied", code(what, hr));
    if (hr == AUDCLNT_E_DEVICE_INVALIDATED || hr == HRESULT_FROM_WIN32(ERROR_NOT_FOUND)) throw CaptureError("notFound", code(what, hr));
    throw CaptureError("failed", code(what, hr));
}

inline ComPtr<IMMDeviceEnumerator> enumerator() {
    ComPtr<IMMDeviceEnumerator> e;
    check(CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_ALL, IID_PPV_ARGS(&e)), "MMDeviceEnumerator");
    return e;
}

struct Format { WAVEFORMATEX* f = nullptr; ~Format() { CoTaskMemFree(f); } };

/// Cómo vienen las muestras: el motor de audio de Windows da casi siempre float de 32 bits.
enum class Kind { f32, i16, i24, i32, other };

inline Kind kindOf(const WAVEFORMATEX* f) {
    WORD tag = f->wFormatTag;
    if (tag == WAVE_FORMAT_EXTENSIBLE) {
        auto* x = reinterpret_cast<const WAVEFORMATEXTENSIBLE*>(f);
        tag = x->SubFormat == KSDATAFORMAT_SUBTYPE_IEEE_FLOAT ? WAVE_FORMAT_IEEE_FLOAT
            : x->SubFormat == KSDATAFORMAT_SUBTYPE_PCM        ? WAVE_FORMAT_PCM : 0;
    }
    if (tag == WAVE_FORMAT_IEEE_FLOAT && f->wBitsPerSample == 32) return Kind::f32;
    if (tag == WAVE_FORMAT_PCM) {
        if (f->wBitsPerSample == 16) return Kind::i16;
        if (f->wBitsPerSample == 24) return Kind::i24;
        if (f->wBitsPerSample == 32) return Kind::i32;
    }
    return Kind::other;
}

} // namespace ifb
