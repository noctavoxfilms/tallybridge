#!/usr/bin/env python3
"""El IFB de Windows de punta a punta, sin equipos: LiveKit local, TallyComm de mentira y tres copias de tallybridge-ifb
(el puente, un Talent y un Director), con tonos en vez de entradas de audio. Corre en Windows (CI) y en la Mac.

    prueba.py <tallybridge-ifb> <simular> <livekit-server>

No toca la sala real ni el servidor de producción. VECES=40 repite muchas veces el caso de quitar y devolver a un Talent
(por omisión, 4): el SDK puede mandar en desorden dos pedidos seguidos de suscripción.
"""
import itertools, json, math, os, subprocess, sys, tempfile, threading, time, urllib.request

IFB, SIM, LK = sys.argv[1:4]
B, KEY, T0 = "http://127.0.0.1:4788", "clave-prueba", time.time()
fallas = []


def revisar(ok, que, detalle=""):
    print(f"{time.time()-T0:6.2f} {'bien ' if ok else 'FALLÓ'} {que}  {detalle}", flush=True)
    if not ok:
        fallas.append(que)


def http(path, data=None):
    r = urllib.request.Request(B + path, None if data is None else json.dumps(data).encode(),
                               {"Content-Type": "application/json", "x-tallycomm-key": KEY})
    return json.load(urllib.request.urlopen(r, timeout=5))


class Ifb:
    """Una copia del programa, con el mismo protocolo que usa la app."""

    def __init__(self, nombre):
        self.nombre, self.w, self.ids, self.eventos, self.cv = nombre, {}, itertools.count(1), [], threading.Condition()
        self.err = open(os.path.join(TMP, nombre + ".err"), "w+b")
        self.p = subprocess.Popen([IFB], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.err)
        threading.Thread(target=self.leer, daemon=True).start()

    def leer(self):
        for l in self.p.stdout:
            d = json.loads(l.decode("utf-8"))
            with self.cv:
                if "event" in d:
                    e = d["event"]
                    self.eventos.append((time.time(), e["type"], e["data"]))
                    print(f"{time.time()-T0:6.2f}       · {self.nombre}: {e['type']} {json.dumps(e['data'], ensure_ascii=False)}", flush=True)
                else:
                    self.w[d["id"]] = d
                self.cv.notify_all()

    def mandar(self, m, a=None):
        i = next(self.ids)
        self.p.stdin.write((json.dumps({"id": i, "method": m, "args": a or {}}) + "\n").encode())
        self.p.stdin.flush()
        return i

    def esperar(self, i, seg=25):
        with self.cv:
            self.cv.wait_for(lambda: i in self.w or self.p.poll() is not None, seg)
            return self.w.pop(i, {"ok": False, "error": "sin respuesta"})

    def __call__(self, m, **a):
        return self.esperar(self.mandar(m, a))

    def evento(self, tipo, estado, desde=0.0, seg=8.0):
        """Espera un aviso y devuelve cuándo llegó (None si no llegó)."""
        def hay():
            return next((t for t, y, d in self.eventos if y == tipo and d.get("state") == estado and t >= desde), None)
        with self.cv:
            self.cv.wait_for(lambda: hay() is not None, seg)
            return hay()

    def niveles(self, seg=1.0):
        self("levels")
        time.sleep(seg)
        return self("levels")["result"]

    def cerrar(self):
        t = time.time()
        self.p.stdin.close()
        try:
            c = self.p.wait(8)
        except subprocess.TimeoutExpired:
            self.p.kill()
            c = "no cerró"
        return c, time.time() - t


def grant(sala, identidad, publica):
    d = http(f"/sim/ifb/token?room=PRUEBA-ifb-{sala}&identity={identidad}&{'publish' if publica else 'subscribe'}=1")
    return {"livekitUrl": d["url"], "token": d["token"]}


def retorno():
    d = http("/api/ifb/bridge-token", {"room": "PRUEBA"})
    return {"livekitUrl": d["livekitUrl"], "token": d["token"], "trackName": d["trackName"], "talent": d["talentIdentities"]}


def servidor():
    f = open(os.path.join(TMP, "livekit.log"), "ab")
    return subprocess.Popen([LK, "--dev", "--bind", "127.0.0.1"], stdout=f, stderr=f)


def cerca(a, b, tol=0.6):
    return abs(a - b) <= tol


TMP = tempfile.mkdtemp(prefix="tb-ifb-")
procesos = [servidor(), subprocess.Popen([SIM, "-ifb", KEY], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)]
abiertos = []
try:
    for _ in range(50):
        try:
            http("/sim/ifb", {"started": True, "talent": ["ana-talent-ifb"], "lease": ""})
            urllib.request.urlopen("http://127.0.0.1:7880", timeout=1)
            break
        except OSError:
            time.sleep(0.2)
    puente, talent, intruso, director = abiertos = [Ifb(n) for n in ("puente", "talent", "intruso", "director")]
    oye = dict(trackName="ifb-program-minus", director="tallybridge-ifb-return")

    # 1. El retorno llega al Talent, con el nivel que sale; un desconocido en la sala no oye.
    revisar(puente("capture", tone=440, db=-10)["ok"], "abre el tono de programa")
    t = time.time()
    r = puente("publish", **retorno())
    revisar(r["ok"], "publica el retorno", f"{time.time()-t:.2f} s {r.get('error', '')}")
    a, b = talent.mandar("cueConnect", grant("return", "ana-talent-ifb", False) | oye), intruso.mandar("cueConnect", grant("return", "intruso-talent-ifb", False) | oye)
    revisar(talent.esperar(a)["ok"] and intruso.esperar(b)["ok"], "entran un Talent y un desconocido")
    revisar(talent.evento("cue", "mixed") is not None, "el Talent recibe la pista")
    time.sleep(0.5)
    talent("levels"); puente("levels"); time.sleep(3)
    n, p = talent("levels")["result"], puente("levels")["result"]
    revisar(cerca(p["output"], -12.3), "sale a −12,3 dBFS", f"{p['output']:.1f}")
    revisar(cerca(n["cue"], p["output"]), "al Talent le llega el mismo nivel", f"{n['cue']:.1f}")
    revisar(n["health"]["cueCuts"] == 0, "sin cortes en 3 s", str(n["health"]))
    h = p["health"]
    revisar(h["programCuts"] == 0 and h["failed"] == 0 and 290 <= h["blocks"] <= 312, "la mezcla lleva el ritmo", str(h))
    revisar(intruso("levels")["result"]["cue"] <= -119, "el desconocido no oye nada")

    # 2. El Director habla: entra a la mezcla y el programa baja 12 dB; calla y vuelve.
    c = http("/api/ifb/cue-bridge-token", {"room": "PRUEBA"})
    revisar(puente("cueConnect", livekitUrl=c["livekitUrl"], token=c["token"], trackName=c["trackName"], director="")["ok"], "entra a la sala del Cue")
    revisar(director("publish", **grant("cue", "leo-director-ifb-cue", True), trackName="ifb-director-cue", talent=["tallybridge-ifb-cue"])["ok"], "el Director publica")
    director("capture", tone=300, db=-20)
    time.sleep(1)
    n = puente.niveles(0.5)
    revisar(n["cue"] <= -119 and not n["ducked"], "sin el lease no se mezcla")
    t = time.time()
    puente("cueDirector", director="leo-director-ifb-cue")
    m = puente.evento("cue", "mixed", t)
    revisar(m is not None, "con el lease entra a la mezcla", f"{(m or t)-t:.2f} s")
    time.sleep(0.6)
    talent("levels")
    n = puente.niveles(1)
    o = talent("levels")["result"]
    revisar(n["ducked"] and cerca(n["program"] - n["programUnducked"], -12, 0.2), "el programa baja 12 dB", f"{n['program']:.1f} de {n['programUnducked']:.1f}")
    esperado = 10 * math.log10(10 ** (n["program"] / 10) + 10 ** (n["cue"] / 10)) + 0.68
    revisar(cerca(n["output"], esperado) and cerca(o["cue"], n["output"]), "el Talent oye programa y Director", f"{o['cue']:.1f}, esperaba {esperado:.1f}")
    director("capture")
    time.sleep(1)
    n = puente.niveles(0.5)
    revisar(not n["ducked"] and cerca(n["program"], n["programUnducked"], 0.1), "calla y el programa vuelve")
    t = time.time()
    puente("cueDirector", director="")
    revisar(puente.evento("cue", "unmixed", t) is not None, "sin el lease sale de la mezcla")

    # 3. Se quita a un Talent del evento: deja de oír sin reiniciar nada. Y vuelve.
    veces, sordo, tardo = int(os.environ.get("VECES", 4)), 0, 0.0
    for i in range(veces):
        puente("talent", talent=[])
        time.sleep(0.6)
        if i == 0:
            revisar(talent.niveles(0.5)["cue"] <= -119, "un Talent quitado deja de oír")
        t = time.time()
        puente("talent", talent=["ana-talent-ifb"])
        while (n := talent.niveles(0.1)["cue"]) < -13 and time.time() - t < 4:
            pass
        # Que además siga oyendo: un pedido atrasado lo podría cortar enseguida.
        time.sleep(0.3)
        n = talent.niveles(0.2)["cue"]
        sordo, tardo = sordo + (not cerca(n, -12.3)), max(tardo, time.time() - t - 0.5)
    revisar(sordo == 0, "agregado otra vez, oye", f"{veces - sordo} de {veces}, la más lenta en {tardo:.1f} s")

    # 4. Se cae el servidor: avisa. Con otro servidor, vuelve a publicar.
    t = time.time()
    procesos[0].kill(); procesos[0].wait()
    m = puente.evento("return", "reconnecting", t, 20)
    revisar(m is not None, "avisa que se cortó", f"{(m or t)-t:.1f} s")
    procesos[0] = servidor()
    time.sleep(1.5)
    r = puente("publish", **retorno())
    revisar(r["ok"], "publica de nuevo", r.get("error", ""))
    talent("cueClose")
    revisar(talent("cueConnect", **grant("return", "ana-talent-ifb", False), **oye)["ok"] and talent.evento("cue", "mixed", time.time() - 1) is not None, "el Talent vuelve")
    time.sleep(1)
    n = talent.niveles(1)
    revisar(cerca(n["cue"], -12.3), "y oye", f"{n['cue']:.1f}")

    # 5. Errores que la app tiene que poder mostrar.
    r = director("publish", livekitUrl="ws://127.0.0.1:7999", token="x" * 30, trackName="x", talent=[])
    revisar(not r["ok"] and r["error"], "sin servidor, dice por qué", r.get("error", ""))
    r = puente("capture", id="no-existe")
    revisar(not r["ok"] and r.get("kind") == "notFound", "una entrada que no existe", json.dumps(r, ensure_ascii=False))
    i = director.mandar("publish", {"livekitUrl": "ws://10.255.255.1:7880", "token": "x" * 30})  # no contesta: se cancela
    time.sleep(0.5)
    t = time.time()
    revisar(director("unpublish")["ok"] and time.time() - t < 0.5, "se puede cancelar mientras conecta", f"{time.time()-t:.2f} s")
finally:
    for x in abiertos:
        c, s = x.cerrar()
        # El que quedó conectando a un equipo que no contesta sale por el límite de 4 s (código 3).
        revisar(c == 0 or (x.nombre == "director" and c == 3), f"{x.nombre} cierra bien", f"código {c}, {s:.2f} s")
        x.err.seek(0)
        e = x.err.read().decode("utf-8", "replace").strip()
        if e:
            print(f"--- {x.nombre}, salida de errores:\n" + "\n".join(e.splitlines()[-6:]))
    for p in procesos:
        p.kill()
print("TODO PASÓ" if not fallas else f"FALLARON {len(fallas)}: " + "; ".join(fallas))
sys.exit(bool(fallas))
