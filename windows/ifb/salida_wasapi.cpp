#include "salida.hpp"

#include <atomic>
#include <thread>

#include "captura.hpp"
#include "reloj.hpp"

#ifdef _WIN32
#include "wasapi.hpp"
#endif

namespace ifb {

#ifdef _WIN32

namespace {

void store(BYTE* p, Kind k, float v) {
    v = std::clamp(v, -1.0f, 1.0f);
    switch (k) {
    case Kind::f32: memcpy(p, &v, 4); break;
    case Kind::i16: { auto s = int16_t(std::lround(v * 32767)); memcpy(p, &s, 2); break; }
    case Kind::i24: { auto s = int32_t(std::lround(v * 8388607)); p[0] = BYTE(s); p[1] = BYTE(s >> 8); p[2] = BYTE(s >> 16); break; }
    case Kind::i32: { auto s = int32_t(std::llround(double(v) * 2147483647)); memcpy(p, &s, 4); break; }
    default: break;
    }
}

class WasapiOutput : public Output {
public:
    explicit WasapiOutput(std::function<void(const std::string&)> lost) : lost_(std::move(lost)) {
        ready_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        quit_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        thread_ = std::thread([this] { run(); });
        WaitForSingleObject(ready_, INFINITE);
        if (error_) { thread_.join(); CloseHandle(ready_); CloseHandle(quit_); std::rethrow_exception(error_); }
    }
    ~WasapiOutput() override {
        SetEvent(quit_);
        thread_.join();
        CloseHandle(ready_);
        CloseHandle(quit_);
    }
    std::shared_ptr<DriftRing> ring() const override { return ring_; }

private:
    void run() {
        Com com;
        HANDLE ev = CreateEventW(nullptr, FALSE, FALSE, nullptr);
        ComPtr<IAudioClient> client;
        bool open = false;
        try {
            ComPtr<IMMDevice> dev;
            check(enumerator()->GetDefaultAudioEndpoint(eRender, eConsole, &dev), "GetDefaultAudioEndpoint");
            check(dev->Activate(__uuidof(IAudioClient), CLSCTX_ALL, nullptr, &client), "Activate");
            Format mix;
            check(client->GetMixFormat(&mix.f), "GetMixFormat");
            const Kind kind = kindOf(mix.f);
            if (kind == Kind::other) throw CaptureError("failed", "formato de audio desconocido");
            const int channels = mix.f->nChannels, stride = mix.f->nBlockAlign, width = mix.f->wBitsPerSample / 8;
            check(client->Initialize(AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_EVENTCALLBACK, 40 * 10000, 0, mix.f, nullptr), "Initialize");
            check(client->SetEventHandle(ev), "SetEventHandle");
            UINT32 size = 0;
            check(client->GetBufferSize(&size), "GetBufferSize");
            ComPtr<IAudioRenderClient> out;
            check(client->GetService(IID_PPV_ARGS(&out)), "GetService");
            ring_ = std::make_shared<DriftRing>(double(mix.f->nSamplesPerSec));
            check(client->Start(), "Start");
            open = true;
            SetEvent(ready_);

            DWORD task = 0;
            HANDLE mm = AvSetMmThreadCharacteristicsW(L"Pro Audio", &task);
            HANDLE hs[2] = {quit_, ev};
            std::vector<float> mono(size);
            HRESULT hr = S_OK;
            while (SUCCEEDED(hr)) {
                if (WaitForMultipleObjects(2, hs, FALSE, 500) == WAIT_OBJECT_0) break;
                UINT32 used = 0;
                BYTE* p = nullptr;
                if (FAILED(hr = client->GetCurrentPadding(&used)) || used >= size) continue;
                const UINT32 n = size - used;
                if (FAILED(hr = out->GetBuffer(n, &p))) break;
                ring_->read(mono.data(), int(n));
                memset(p, 0, size_t(n) * stride);
                // En los dos primeros canales (izquierdo y derecho); en una salida mono, en el que hay.
                for (UINT32 i = 0; i < n; i++, p += stride)
                    for (int c = 0; c < std::min(channels, 2); c++) store(p + c * width, kind, mono[i]);
                hr = out->ReleaseBuffer(n, 0);
            }
            if (mm) AvRevertMmThreadCharacteristics(mm);
            client->Stop();
            if (FAILED(hr)) lost_(code("salida", hr));
        } catch (...) {
            if (!open) { error_ = std::current_exception(); SetEvent(ready_); }
            else lost_("salida");
        }
        client.Reset();
        CloseHandle(ev);
    }

    std::function<void(const std::string&)> lost_;
    HANDLE ready_ = nullptr, quit_ = nullptr;
    std::exception_ptr error_;
    std::shared_ptr<DriftRing> ring_;
    std::thread thread_;
};

} // namespace

std::unique_ptr<Output> openOutput(std::function<void(const std::string&)> lost) { return std::make_unique<WasapiOutput>(std::move(lost)); }

#else

namespace {
/// Toma el audio al ritmo de una salida de verdad y lo tira.
class Mute : public Output {
public:
    Mute() {
        thread_ = std::thread([this] {
            std::vector<float> b(480);
            Metronome m;
            while (!stop_) { ring_->read(b.data(), 480); m.wait(); }
        });
    }
    ~Mute() override { stop_ = true; thread_.join(); }
    std::shared_ptr<DriftRing> ring() const override { return ring_; }

private:
    std::shared_ptr<DriftRing> ring_ = std::make_shared<DriftRing>(48000.0);
    std::atomic<bool> stop_{false};
    std::thread thread_;
};
} // namespace

std::unique_ptr<Output> openOutput(std::function<void(const std::string&)>) { return std::make_unique<Mute>(); }

#endif

} // namespace ifb
