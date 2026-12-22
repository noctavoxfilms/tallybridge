// La entrada elegida, con WASAPI en modo compartido: a la frecuencia y los canales del dispositivo, sin cambiarle nada
// (la interfaz de la consola puede estar usándola otro programa). Toma exactamente el par de canales elegido y lo
// baja a mono como WebRTC, (L+R)/2. Sin procesamiento de voz: se pide el audio «crudo» si el dispositivo lo permite.
#ifdef _WIN32

#include <atomic>
#include <cstdio>
#include <thread>

#include "captura.hpp"
#include "reloj.hpp"

#include <initguid.h> // las PKEY_… quedan definidas acá
#include <audioclient.h>
#include <mmdeviceapi.h>
#include <functiondiscoverykeys_devpkey.h>
#include <propkey.h>
#include <ksmedia.h>
#include <wrl/client.h>

using Microsoft::WRL::ComPtr;

namespace ifb {
namespace {

std::string utf8(const wchar_t* w) {
    if (!w || !*w) return {};
    int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, nullptr, 0, nullptr, nullptr);
    std::string s(n > 0 ? n - 1 : 0, 0);
    if (n > 1) WideCharToMultiByte(CP_UTF8, 0, w, -1, s.data(), n, nullptr, nullptr);
    return s;
}

std::wstring wide(const std::string& s) {
    int n = MultiByteToWideChar(CP_UTF8, 0, s.c_str(), -1, nullptr, 0);
    std::wstring w(n > 0 ? n - 1 : 0, 0);
    if (n > 1) MultiByteToWideChar(CP_UTF8, 0, s.c_str(), -1, w.data(), n);
    return w;
}

struct Com {
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    ~Com() { if (SUCCEEDED(hr)) CoUninitialize(); }
};

std::string code(const char* what, HRESULT hr) {
    char b[96];
    std::snprintf(b, sizeof b, "%s (0x%08lX)", what, static_cast<unsigned long>(hr));
    return b;
}

void check(HRESULT hr, const char* what) {
    if (SUCCEEDED(hr)) return;
    // Configuración → Privacidad → Micrófono apagado para las apps de escritorio.
    if (hr == E_ACCESSDENIED) throw CaptureError("denied", code(what, hr));
    if (hr == AUDCLNT_E_DEVICE_INVALIDATED || hr == HRESULT_FROM_WIN32(ERROR_NOT_FOUND)) throw CaptureError("notFound", code(what, hr));
    throw CaptureError("failed", code(what, hr));
}

ComPtr<IMMDeviceEnumerator> enumerator() {
    ComPtr<IMMDeviceEnumerator> e;
    check(CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_ALL, IID_PPV_ARGS(&e)), "MMDeviceEnumerator");
    return e;
}

std::string deviceId(IMMDevice* d) {
    LPWSTR id = nullptr;
    if (FAILED(d->GetId(&id))) return {};
    auto s = utf8(id);
    CoTaskMemFree(id);
    return s;
}

struct Format { WAVEFORMATEX* f = nullptr; ~Format() { CoTaskMemFree(f); } };

/// Cómo vienen las muestras: el motor de audio de Windows da casi siempre float de 32 bits.
enum class Kind { f32, i16, i24, i32, other };

Kind kindOf(const WAVEFORMATEX* f) {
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

float sample(const BYTE* p, Kind k) {
    switch (k) {
    case Kind::f32: { float v; memcpy(&v, p, 4); return v; }
    case Kind::i16: { int16_t v; memcpy(&v, p, 2); return v / 32768.0f; }
    case Kind::i24: { int32_t v = (p[0] << 8) | (p[1] << 16) | (int32_t(int8_t(p[2])) << 24); return v / 2147483648.0f; }
    case Kind::i32: { int32_t v; memcpy(&v, p, 4); return v / 2147483648.0f; }
    default: return 0;
    }
}

class Wasapi : public Capture {
public:
    Wasapi(const CaptureConfig& c, OnAudio audio, OnLost lost) : cfg_(c), audio_(std::move(audio)), lost_(std::move(lost)) {
        ready_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        quit_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        thread_ = std::thread([this] { run(); });
        WaitForSingleObject(ready_, INFINITE);
        if (error_) { thread_.join(); CloseHandle(ready_); CloseHandle(quit_); std::rethrow_exception(error_); }
    }
    ~Wasapi() override {
        SetEvent(quit_);
        thread_.join();
        CloseHandle(ready_);
        CloseHandle(quit_);
    }
    double rate() const override { return rate_; }
    int channels() const override { return channels_; }

private:
    void run() {
        Com com;
        HANDLE ev = CreateEventW(nullptr, FALSE, FALSE, nullptr);
        ComPtr<IAudioClient> client;
        bool open = false;
        try {
            ComPtr<IMMDevice> dev;
            HRESULT got = enumerator()->GetDevice(wide(cfg_.id).c_str(), &dev);
            if (got == E_INVALIDARG) got = HRESULT_FROM_WIN32(ERROR_NOT_FOUND); // un id que no es de Windows
            check(got, "GetDevice");
            ComPtr<IMMEndpoint> ep;
            EDataFlow flow = eCapture;
            if (SUCCEEDED(dev.As(&ep))) ep->GetDataFlow(&flow);
            DWORD state = 0;
            dev->GetState(&state);
            if (state != DEVICE_STATE_ACTIVE) throw CaptureError("notFound", "la entrada no está activa");
            check(dev->Activate(__uuidof(IAudioClient), CLSCTX_ALL, nullptr, &client), "Activate");
            if (ComPtr<IAudioClient2> c2; SUCCEEDED(client.As(&c2))) {
                AudioClientProperties p{};
                p.cbSize = sizeof p;
                p.eCategory = AudioCategory_Other;
                BOOL raw = FALSE;
                ComPtr<IPropertyStore> st;
                if (flow == eCapture && SUCCEEDED(dev->OpenPropertyStore(STGM_READ, &st))) {
                    PROPVARIANT v;
                    PropVariantInit(&v);
                    if (SUCCEEDED(st->GetValue(PKEY_Devices_AudioDevice_RawProcessingSupported, &v)) && v.vt == VT_BOOL) raw = v.boolVal != 0;
                    PropVariantClear(&v);
                }
                if (raw) p.Options = AUDCLNT_STREAMOPTIONS_RAW;
                c2->SetClientProperties(&p); // si no lo acepta, sigue con lo normal
            }
            Format mix;
            check(client->GetMixFormat(&mix.f), "GetMixFormat");
            kind_ = kindOf(mix.f);
            if (kind_ == Kind::other) throw CaptureError("failed", "formato de audio desconocido");
            if (mix.f->nChannels < cfg_.firstChannel) throw CaptureError("notFound", "la entrada ya no tiene ese canal");
            channels_ = mix.f->nChannels;
            rate_ = mix.f->nSamplesPerSec;
            stride_ = mix.f->nBlockAlign;
            width_ = mix.f->wBitsPerSample / 8;
            DWORD flags = AUDCLNT_STREAMFLAGS_EVENTCALLBACK | (flow == eRender ? AUDCLNT_STREAMFLAGS_LOOPBACK : 0);
            check(client->Initialize(AUDCLNT_SHAREMODE_SHARED, flags, 100 * 10000, 0, mix.f, nullptr), "Initialize");
            check(client->SetEventHandle(ev), "SetEventHandle");
            ComPtr<IAudioCaptureClient> cap;
            check(client->GetService(IID_PPV_ARGS(&cap)), "GetService");
            check(client->Start(), "Start");
            open = true;
            SetEvent(ready_);

            DWORD task = 0;
            HANDLE mm = AvSetMmThreadCharacteristicsW(L"Pro Audio", &task);
            HANDLE hs[2] = {quit_, ev};
            HRESULT hr = S_OK;
            while (SUCCEEDED(hr)) {
                // Sin aviso en 500 ms se pregunta igual: así se nota una entrada que desapareció sin decirlo.
                if (WaitForMultipleObjects(2, hs, FALSE, 500) == WAIT_OBJECT_0) break;
                UINT32 n = 0;
                while (SUCCEEDED(hr = cap->GetNextPacketSize(&n)) && n > 0) {
                    BYTE* data = nullptr;
                    DWORD fl = 0;
                    if (FAILED(hr = cap->GetBuffer(&data, &n, &fl, nullptr, nullptr)) || hr == AUDCLNT_S_BUFFER_EMPTY) break;
                    deliver(data, int(n), (fl & AUDCLNT_BUFFERFLAGS_SILENT) != 0);
                    hr = cap->ReleaseBuffer(n);
                    if (FAILED(hr)) break;
                }
            }
            if (mm) AvRevertMmThreadCharacteristics(mm);
            client->Stop();
            if (FAILED(hr)) lost_(code("captura", hr));
        } catch (...) {
            if (!open) { error_ = std::current_exception(); SetEvent(ready_); }
            else lost_("captura");
        }
        client.Reset();
        CloseHandle(ev);
    }

    void deliver(const BYTE* p, int n, bool silent) {
        if (int(mono_.size()) < n) mono_.resize(n);
        const int a = (cfg_.firstChannel - 1) * width_;
        const bool two = cfg_.stereo && channels_ >= cfg_.firstChannel + 1;
        for (int i = 0; i < n; i++, p += stride_) {
            if (silent) mono_[i] = 0;
            else if (two) mono_[i] = (sample(p + a, kind_) + sample(p + a + width_, kind_)) * 0.5f;
            else mono_[i] = sample(p + a, kind_);
        }
        audio_(mono_.data(), n, rate_);
    }

    CaptureConfig cfg_;
    OnAudio audio_;
    OnLost lost_;
    HANDLE ready_ = nullptr, quit_ = nullptr;
    std::exception_ptr error_;
    double rate_ = 0;
    int channels_ = 0, stride_ = 0, width_ = 0;
    Kind kind_ = Kind::other;
    std::vector<float> mono_;
    std::thread thread_;
};

} // namespace

std::vector<InputInfo> listInputs(bool withOutputs) {
    Com com;
    std::vector<InputInfo> out;
    auto e = enumerator();
    for (EDataFlow flow : {eCapture, eRender}) {
        if (flow == eRender && !withOutputs) break;
        std::string def;
        if (ComPtr<IMMDevice> d; SUCCEEDED(e->GetDefaultAudioEndpoint(flow, eConsole, &d))) def = deviceId(d.Get());
        ComPtr<IMMDeviceCollection> c;
        check(e->EnumAudioEndpoints(flow, DEVICE_STATE_ACTIVE, &c), "EnumAudioEndpoints");
        UINT n = 0;
        c->GetCount(&n);
        for (UINT i = 0; i < n; i++) {
            ComPtr<IMMDevice> d;
            if (FAILED(c->Item(i, &d))) continue;
            InputInfo in;
            in.id = deviceId(d.Get());
            in.output = flow == eRender;
            in.isDefault = in.id == def;
            ComPtr<IPropertyStore> st;
            if (SUCCEEDED(d->OpenPropertyStore(STGM_READ, &st))) {
                PROPVARIANT v;
                PropVariantInit(&v);
                if (SUCCEEDED(st->GetValue(PKEY_Device_FriendlyName, &v)) && v.vt == VT_LPWSTR) in.name = utf8(v.pwszVal);
                PropVariantClear(&v);
                // El formato con que trabaja el dispositivo, sin abrirlo.
                if (SUCCEEDED(st->GetValue(PKEY_AudioEngine_DeviceFormat, &v)) && v.vt == VT_BLOB && v.blob.cbSize >= sizeof(PCMWAVEFORMAT)) {
                    auto* f = reinterpret_cast<const WAVEFORMATEX*>(v.blob.pBlobData);
                    in.channels = f->nChannels;
                    in.rate = f->nSamplesPerSec;
                }
                PropVariantClear(&v);
            }
            out.push_back(std::move(in));
        }
    }
    return out;
}

std::unique_ptr<Capture> openCapture(const CaptureConfig& c, OnAudio a, OnLost l) {
    return std::make_unique<Wasapi>(c, std::move(a), std::move(l));
}

} // namespace ifb

#endif
