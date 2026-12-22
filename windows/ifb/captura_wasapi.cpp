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
#include "wasapi.hpp"
#include <devicetopology.h>
#include <functiondiscoverykeys_devpkey.h>
#include <propkey.h>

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

std::string deviceId(IMMDevice* d) {
    LPWSTR id = nullptr;
    if (FAILED(d->GetId(&id))) return {};
    auto s = utf8(id);
    CoTaskMemFree(id);
    return s;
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

/// Por dónde está conectada: "usb", "hdaudio" (la placa del equipo), "bthhfenum" (Bluetooth), "root" (virtual)…
/// El nombre del dispositivo al que está enchufada la entrada empieza así: {2}.\\\\?\\usb#vid_…
std::string busOf(IMMDevice* d) {
    ComPtr<IDeviceTopology> t;
    ComPtr<IConnector> c;
    LPWSTR w = nullptr;
    if (FAILED(d->Activate(__uuidof(IDeviceTopology), CLSCTX_ALL, nullptr, &t)) || FAILED(t->GetConnector(0, &c)) ||
        FAILED(c->GetDeviceIdConnectedTo(&w))) return {};
    auto s = utf8(w);
    CoTaskMemFree(w);
    auto a = s.find("\\\\?\\");
    if (a == std::string::npos) return {};
    s = s.substr(a + 4, s.find('#', a) - a - 4);
    for (auto& ch : s) ch = char(std::tolower(static_cast<unsigned char>(ch)));
    return s;
}

/// Avisa cuando se conecta, se quita o cambia un dispositivo de audio.
class Notifier : public IMMNotificationClient {
public:
    explicit Notifier(HANDLE ev) : ev_(ev) {}
    ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
    ULONG STDMETHODCALLTYPE Release() override { return --refs_; } // vive en el hilo que lo registra
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id, void** p) override {
        if (id != __uuidof(IUnknown) && id != __uuidof(IMMNotificationClient)) { *p = nullptr; return E_NOINTERFACE; }
        *p = static_cast<IMMNotificationClient*>(this);
        AddRef();
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE OnDeviceStateChanged(LPCWSTR, DWORD) override { return changed(); }
    HRESULT STDMETHODCALLTYPE OnDeviceAdded(LPCWSTR) override { return changed(); }
    HRESULT STDMETHODCALLTYPE OnDeviceRemoved(LPCWSTR) override { return changed(); }
    HRESULT STDMETHODCALLTYPE OnDefaultDeviceChanged(EDataFlow, ERole, LPCWSTR) override { return S_OK; }
    HRESULT STDMETHODCALLTYPE OnPropertyValueChanged(LPCWSTR, const PROPERTYKEY) override { return S_OK; }

private:
    HRESULT changed() { SetEvent(ev_); return S_OK; }
    HANDLE ev_;
    std::atomic<ULONG> refs_{1};
};

class Watch : public InputWatch {
public:
    explicit Watch(std::function<void()> f) : f_(std::move(f)) {
        quit_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        ev_ = CreateEventW(nullptr, FALSE, FALSE, nullptr);
        thread_ = std::thread([this] {
            Com com;
            Notifier n(ev_);
            ComPtr<IMMDeviceEnumerator> e;
            if (FAILED(CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_ALL, IID_PPV_ARGS(&e)))) return;
            if (FAILED(e->RegisterEndpointNotificationCallback(&n))) return;
            HANDLE hs[2] = {quit_, ev_};
            while (WaitForMultipleObjects(2, hs, FALSE, INFINITE) != WAIT_OBJECT_0) {
                // Enchufar una interfaz trae varios avisos seguidos: uno solo, cuando se calma.
                while (WaitForSingleObject(ev_, 250) == WAIT_OBJECT_0) {}
                if (WaitForSingleObject(quit_, 0) == WAIT_OBJECT_0) break;
                f_();
            }
            e->UnregisterEndpointNotificationCallback(&n);
        });
    }
    ~Watch() override {
        SetEvent(quit_);
        thread_.join();
        CloseHandle(quit_);
        CloseHandle(ev_);
    }

private:
    std::function<void()> f_;
    HANDLE quit_ = nullptr, ev_ = nullptr;
    std::thread thread_;
};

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

std::vector<InputInfo> systemInputs(bool withOutputs) {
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
                if (SUCCEEDED(st->GetValue(PKEY_AudioEndpoint_FormFactor, &v)) && v.vt == VT_UI4) in.microphone = v.ulVal == Microphone || v.ulVal == Headset || v.ulVal == Handset;
                PropVariantClear(&v);
            }
            in.bus = busOf(d.Get());
            out.push_back(std::move(in));
        }
    }
    return out;
}

std::unique_ptr<Capture> systemCapture(const CaptureConfig& c, OnAudio a, OnLost l) {
    return std::make_unique<Wasapi>(c, std::move(a), std::move(l));
}

std::unique_ptr<InputWatch> systemWatch(std::function<void()> f) { return std::make_unique<Watch>(std::move(f)); }

} // namespace ifb

#endif
