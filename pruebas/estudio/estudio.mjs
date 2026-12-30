// Un evento completo sin tocar nada: el TallyComm de verdad (index.js y sus páginas) corriendo en esta Mac, un LiveKit
// local, el Director y el Talent en navegadores, y el IFB de TallyBridge mandando audio.
//
// `--ifb` puede ser también un guion que lo abra en otro equipo (por ssh en la laptop con Windows): solo usa su entrada y salida.
//
//   node estudio.mjs --ifb <tallybridge-ifb> [--talent mac|android] [--serie <adb>] [--mantener]
//   node estudio.mjs --app ./app-laptop.sh …   con TallyBridge entero (la app de la laptop) en vez de solo su audio
//
// Usa una copia temporal de TallyComm con una cuenta de prueba: no toca el servidor real ni los datos del repo.
// Con --talent android, el Talent es el Chrome del teléfono (por adb). Sin dependencias: Node 22 o posterior y Chrome.
import { spawn, execFile, execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import readline from 'node:readline'

const arg = (n, d) => { const i = process.argv.indexOf('--' + n); return i < 0 ? d : (process.argv[i + 1]?.startsWith('--') ?? true) ? true : process.argv[i + 1] }
const IFB = arg('ifb'), TALENT = arg('talent', 'mac'), MANTENER = arg('mantener', false), APP = arg('app'), TIENDA = arg('tienda')
const TC = arg('tallycomm', path.join(os.homedir(), 'Documents/TallyComm'))
const CHROME = arg('chrome', '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome')
const ADB = arg('adb', path.join(os.homedir(), 'Library/Android/sdk/platform-tools/adb'))
const PUERTO = 3100, LK = 7880, WEB = `http://localhost:${PUERTO}`
const IP = Object.values(os.networkInterfaces()).flat().find(x => x.family === 'IPv4' && !x.internal && x.address.startsWith('192.168.'))?.address ?? '127.0.0.1'
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), 'estudio-'))
const T0 = Date.now(), fallas = [], cerrar = []
const espera = ms => new Promise(r => setTimeout(r, ms))
const linea = s => console.log(((Date.now() - T0) / 1000).toFixed(2).padStart(6), s)
/// Lo que sin eso no tiene sentido seguir: corta ahí.
const exigir = async (ok, que, p) => { if (!revisar(ok, que)) throw new Error(`${que}: ${p ? await p.js(`location.href.split('?')[0]+' '+document.readyState+' '+document.body?.innerText.slice(0,200)`) : ''} ${p?.quejas.join(' | ')}`) }
const revisar = (ok, que, detalle = '') => { linea(`${ok ? 'bien ' : 'FALLÓ'} ${que}  ${detalle}`); if (!ok) fallas.push(que); return ok }
async function hasta(f, ms = 10000, cada = 100) {
  const fin = Date.now() + ms
  for (;;) { let v; try { v = await f() } catch { v = null } if (v) return v; if (Date.now() > fin) return null; await espera(cada) }
}
function abrir(nombre, cmd, args, opts = {}) {
  const log = fs.openSync(path.join(TMP, nombre + '.log'), 'w')
  const p = spawn(cmd, args, { stdio: ['ignore', log, log], ...opts })
  cerrar.push(() => p.kill())
  return p
}

// ── TallyComm y LiveKit ───────────────────────────────────────
async function servidores() {
  const d = path.join(TMP, 'tallycomm'), ahora = Date.now()
  fs.mkdirSync(d)
  for (const f of ['index.js', 'package.json', 'public']) fs.cpSync(path.join(TC, f), path.join(d, f), { recursive: true })
  fs.symlinkSync(path.join(TC, 'node_modules'), path.join(d, 'node_modules'))
  const cuenta = randomBytes(16).toString('hex')
  fs.writeFileSync(path.join(d, 'accounts.json'), JSON.stringify({ prueba: { id: 'prueba', email: 'prueba@example.test', name: 'Prueba', lang: 'es',
    tier: 'pro', trialStartedAt: null, monthlyMinutesCap: null, currentMonthMinutesUsed: 0, currentMonthStartedAt: ahora, createdAt: ahora, lastLoginAt: ahora } }))
  fs.writeFileSync(path.join(d, 'account-sessions.json'), JSON.stringify({ [cuenta]: { type: 'session', accountId: 'prueba', createdAt: ahora, expiresAt: ahora + 864e5 } }))
  abrir('livekit', 'livekit-server', ['--dev', '--bind', '0.0.0.0', '--node-ip', IP])
  abrir('tallycomm', process.execPath, ['index.js'], { cwd: d, env: { PATH: process.env.PATH, HOME: TMP, PORT: String(PUERTO), HOST: '::',
    LIVEKIT_API_KEY: 'devkey', LIVEKIT_API_SECRET: 'secret', LIVEKIT_URL: `ws://${IP}:${LK}` } })
  await hasta(async () => (await fetch(`${WEB}/health`)).ok && (await fetch(`http://${IP}:${LK}`)).ok) ?? (() => { throw new Error('no abrieron los servidores: ' + TMP) })()
  return cuenta
}
async function api(ruta, datos, cab = {}) {
  const r = await fetch(WEB + ruta, { method: datos ? 'POST' : 'GET', headers: { 'Content-Type': 'application/json', ...cab }, body: datos && JSON.stringify(datos) })
  return { status: r.status, ...(await r.json().catch(() => ({}))) }
}

// ── Navegadores (protocolo de DevTools) ───────────────────────
class Pagina {
  static async abrir(wsUrl) {
    const p = new Pagina(); p.n = 0; p.quejas = []; p.w = new Map(); p.ws = new WebSocket(wsUrl)
    await new Promise((r, x) => { p.ws.onopen = r; p.ws.onerror = () => x(new Error('no se pudo abrir ' + wsUrl)) })
    p.ws.onmessage = e => {
      const m = JSON.parse(e.data)
      if (m.id) { p.w.get(m.id)?.(m); p.w.delete(m.id) }
      else if (m.method === 'Runtime.exceptionThrown') p.quejas.push((m.params.exceptionDetails.exception?.description ?? m.params.exceptionDetails.text).split('\n')[0])
      else if (m.method === 'Network.loadingFailed') p.quejas.push(m.params.errorText)
      else if (m.method === 'Page.javascriptDialogOpening') p.cdp('Page.handleJavaScriptDialog', { accept: true })
    }
    for (const d of ['Page', 'Runtime', 'Network']) await p.cdp(d + '.enable'); return p
  }
  cdp(method, params = {}) { const id = ++this.n; this.ws.send(JSON.stringify({ id, method, params })); return new Promise((r, x) => this.w.set(id, m => m.error ? x(new Error(m.error.message)) : r(m.result))) }
  async js(expression) {
    const r = await this.cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true, userGesture: false })
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text)
    return r.result.value
  }
  texto(sel) { return this.js(`document.querySelector(${JSON.stringify(sel)})?.textContent.trim()`) }
  async donde(sel) { return this.js(`(()=>{const e=document.querySelector(${JSON.stringify(sel)});if(!e)return null;e.scrollIntoView({block:'center'});const r=e.getBoundingClientRect();return r.width?{x:r.x+r.width/2,y:r.y+r.height/2}:null})()`) }
  /// Aprieta en `sel`, o suelta donde apretó (el botón puede haberse ido: el audio se activa apenas toca el dedo).
  async raton(type, sel) {
    if (type === 'mousePressed') this.p = await hasta(() => this.donde(sel), 5000)
    if (!this.p) throw new Error('no se ve ' + sel)
    await this.cdp('Input.dispatchMouseEvent', { type, ...this.p, button: 'left', buttons: type === 'mousePressed' ? 1 : 0, clickCount: 1 })
  }
  async tocar(sel) { await this.raton('mousePressed', sel); await espera(60); await this.raton('mouseReleased', sel) }
  async foto(archivo) { const r = await this.cdp('Page.captureScreenshot', { format: 'png' }); fs.writeFileSync(archivo, Buffer.from(r.data, 'base64')) }
}
async function chrome(nombre, url, wav) {
  const perfil = path.join(TMP, 'chrome-' + nombre)
  abrir('chrome-' + nombre, CHROME, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${perfil}`, '--no-first-run', '--no-default-browser-check', '--mute-audio', '--accept-lang=es-CR',
    '--window-size=430,900', '--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', ...(wav ? [`--use-file-for-fake-audio-capture=${wav}`, '--disable-features=AudioServiceSandbox'] : []), 'about:blank'])
  const puerto = await hasta(() => fs.readFileSync(path.join(perfil, 'DevToolsActivePort'), 'utf8').split('\n')[0], 15000)
  const t = await hasta(async () => (await (await fetch(`http://127.0.0.1:${puerto}/json`)).json()).find(x => x.type === 'page'))
  const p = await Pagina.abrir(t.webSocketDebuggerUrl); await p.cdp('Page.navigate', { url }); return p
}
const adb = (...a) => execFileSync(ADB, [...(arg('serie') ? ['-s', arg('serie')] : []), ...a], { encoding: 'utf8' }).trim()
async function chromeAndroid(url) {
  adb('reverse', `tcp:${PUERTO}`, `tcp:${PUERTO}`); cerrar.push(() => adb('reverse', '--remove', `tcp:${PUERTO}`))
  // Que no se bloquee en medio de la prueba; al final queda como estaba.
  const antes = adb('shell', 'settings get system screen_off_timeout')
  adb('shell', 'settings put system screen_off_timeout 600000'); cerrar.push(() => adb('shell', `settings put system screen_off_timeout ${antes}`))
  adb('shell', 'input keyevent KEYCODE_WAKEUP; wm dismiss-keyguard')
  adb('shell', `am start -n com.android.chrome/com.google.android.apps.chrome.Main -a android.intent.action.VIEW -d '${url}'`)
  const puerto = adb('forward', 'tcp:0', 'localabstract:chrome_devtools_remote'); cerrar.push(() => adb('forward', '--remove', `tcp:${puerto}`))
  const t = await hasta(async () => (await (await fetch(`http://127.0.0.1:${puerto}/json`)).json()).find(x => x.type === 'page' && x.url.startsWith(WEB)), 15000)
  if (!t) throw new Error('el Chrome del teléfono no abrió la página (¿pantalla bloqueada?)')
  cerrar.push(() => fetch(`http://127.0.0.1:${puerto}/json/close/${t.id}`).catch(() => {}))
  return Pagina.abrir(t.webSocketDebuggerUrl)
}
/// Lo que de verdad suena en el Talent: nivel y tono de la pista recibida, y lo que cuenta WebRTC en ese rato.
const MEDIR = ms => `(async()=>{
  const tr=ifbAttachedTrack; if(!tr) return null; const c=new AudioContext(), a=c.createAnalyser(); a.fftSize=16384; a.smoothingTimeConstant=0;
  c.createMediaStreamSource(new MediaStream([tr.mediaStreamTrack])).connect(a);
  const st=async()=>{let o=null;(await tr.receiver.getStats()).forEach(s=>{if(s.type==='inbound-rtp')o=s});return o};
  const s0=await st(), t0=ifbAudio.currentTime; await new Promise(r=>setTimeout(r,${ms}));
  const d=new Float32Array(a.fftSize), f=new Float32Array(a.frequencyBinCount); a.getFloatTimeDomainData(d); a.getFloatFrequencyData(f);
  let s=0; for(const x of d)s+=x*x; let k=0; for(let i=1;i<f.length;i++)if(f[i]>f[k])k=i; const s1=await st(), estado=c.state, hz=k*c.sampleRate/a.fftSize; c.close();
  const n=s1.jitterBufferEmittedCount-s0.jitterBufferEmittedCount;
  return {db:20*Math.log10(Math.sqrt(s/d.length)+1e-9),hz,estado,suena:!ifbAudio.paused&&!ifbAudio.muted&&ifbAudio.currentTime>t0,
    espera:n?1000*(s1.jitterBufferDelay-s0.jitterBufferDelay)/n:null,perdidos:s1.packetsLost-s0.packetsLost,rellenos:s1.concealedSamples-s0.concealedSamples,total:s1.totalSamplesReceived-s0.totalSamplesReceived}})()`
const dB = m => m ? `${m.db.toFixed(1)} dBFS, ${m.hz.toFixed(0)} Hz, espera ${m.espera?.toFixed(0)} ms, ${m.perdidos} paquetes perdidos, relleno ${(100 * m.rellenos / m.total).toFixed(1)} %` : 'sin pista'

// ── TallyBridge: tallybridge-ifb y lo mínimo del controlador ──
function puente() {
  const p = spawn(IFB, [], { stdio: ['pipe', 'pipe', fs.openSync(path.join(TMP, 'ifb.log'), 'w')] }), w = new Map(); let n = 0
  cerrar.push(() => p.stdin.end())
  readline.createInterface({ input: p.stdout }).on('line', l => { const d = JSON.parse(l); if (d.event) linea(`      · puente: ${d.event.type} ${JSON.stringify(d.event.data)}`); else { w.get(d.id)?.(d); w.delete(d.id) } })
  return (method, args = {}) => new Promise(r => { const id = ++n; w.set(id, r); p.stdin.write(JSON.stringify({ id, method, args }) + '\n') })
}

async function correr() {
  const cuenta = await servidores(), SALA = TIENDA ? 'SHOW2026' : 'ESTUDIO'
  const ev = await api('/api/event', { name: 'Estudio', code: SALA, members: [{ name: 'Dani', role: 'director' }, { name: 'Tali', role: 'talent', tallyCams: [1] }] }, { Authorization: 'Bearer ' + cuenta })
  revisar(ev.ok, 'crea el evento', ev.error)
  const llave = { 'x-tallycomm-key': ev.tallyKey }
  const entrar = async rol => { const s = await api('/api/auth', { code: SALA, pin: ev.members.find(m => m.role === rol).pin })
    return `${WEB}/${rol}.html?` + // en el servidor real, nginx quita el .html
      new URLSearchParams({ room: SALA, sessionToken: s.token, name: s.name, role: rol, event: SALA, tallyCams: (s.tallyCams ?? []).join(',') }) }
  const voz = path.join(TMP, 'voz.wav')
  execFileSync('say', ['-o', voz, '--data-format=LEI16@48000', 'Atención, talento. Quedan diez segundos para volver al aire. Prepárate para presentar el siguiente bloque.'])

  const dir = await chrome('director', await entrar('director'), voz)
  const tal = TALENT === 'android' ? await chromeAndroid(await entrar('talent')) : await chrome('talent', await entrar('talent'))
  await exigir(await hasta(() => tal.js(`ws&&ws.readyState===1`)), `entra el Talent (${TALENT})`, tal)
  await exigir(await hasta(() => dir.js(`ws&&ws.readyState===1`)), 'entra el Director', dir)
  revisar((await api('/api/ifb/bridge-token', { room: SALA }, llave)).error === 'EVENT_NOT_STARTED', 'sin evento iniciado, el IFB no puede publicar')

  if (TIENDA) return conTienda(dir, tal, SALA, ev.tallyKey)
  if (APP) return conApp(dir, tal, SALA, ev.tallyKey)

  await dir.tocar('.ec-start')
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='waiting-source'`), 15000), 'el Director inicia el evento y el Talent espera el audio', await tal.texto('#tal-state'))
  revisar((await dir.js('ifbBridgeReady')) === false, 'sin TallyBridge, el Director no puede dar Cue', await dir.texto('#talent-cue-btn'))

  const b = puente(), g = await api('/api/ifb/bridge-token', { room: SALA }, llave)
  await b('capture', { tone: 440, db: -20 })
  const pub = await b('publish', { livekitUrl: g.livekitUrl, token: g.token, trackName: g.trackName, talent: g.talentIdentities })
  revisar(pub.ok, 'TallyBridge publica el programa', pub.error)
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='receiving'`)), 'el Talent dice que recibe', await tal.texto('#tal-state'))
  await espera(500)
  if (await tal.js(`document.getElementById('audio-permission').classList.contains('show')`)) { linea('      · el Talent toca «Activar audio»'); await tal.tocar('#return-enable') }
  await espera(1000)
  let m = await tal.js(MEDIR(3000))
  revisar(m?.suena && m.estado === 'running', 'el sonido está corriendo en el Talent')
  revisar(m && Math.abs(m.db + 22.3) < 1.5 && Math.abs(m.hz - 440) < 5, 'le llega el programa', dB(m))
  revisar(m && m.rellenos / m.total < 0.02, 'sin huecos')

  // El controlador: avisa cada segundo que está al aire y sigue el lease del Director.
  const c = await api('/api/ifb/cue-bridge-token', { room: SALA }, llave); let vivo = true, dirige = ''
  const cc = await b('cueConnect', { livekitUrl: c.livekitUrl, token: c.token, trackName: c.trackName, director: '' })
  revisar(cc.ok, 'TallyBridge entra a la sala del Cue', cc.error)
  const sondeo = (async () => { while (vivo) { const s = await api('/api/ifb/cue-state', { room: SALA, publishing: true }, llave).catch(() => ({})); const q = s.active ? (s.identity ?? s.director ?? '') : ''
    if (q !== dirige) { dirige = q; linea(`      · lease: ${JSON.stringify(s)}`); await b('cueDirector', { director: q }) } await espera(dirige ? 300 : 1000) } })()
  cerrar.push(() => { vivo = false })
  revisar(await hasta(() => dir.js('ifbBridgeReady')), 'el Director ya puede dar Cue', await dir.texto('#talent-cue-btn'))

  const t = Date.now(); await dir.raton('mousePressed', '#talent-cue-btn')
  revisar(await hasta(() => dir.js('talentCueActive'), 12000), 'el Director mantiene apretado y manda Cue', `${Date.now() - t} ms, ${await dir.texto('#talent-cue-state')}`)
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='cue-active'`), 5000), 'el Talent ve que habla el Director', await tal.texto('#tal-state'))
  const niveles = []; for (let i = 0; i < 12; i++) { await espera(300); niveles.push((await b('levels')).result) }
  const vozAlta = Math.max(...niveles.map(x => x.cuePeak)), bajo = niveles.filter(x => x.ducked)
  revisar(vozAlta > -40, 'la voz del Director llega a TallyBridge', `pico ${vozAlta.toFixed(1)} dBFS`)
  revisar(bajo.length > 0, 'el programa baja mientras habla', bajo.length ? `${Math.min(...bajo.map(x => x.program)).toFixed(1)} de ${bajo[0].programUnducked.toFixed(1)} dBFS` : '')
  await dir.raton('mouseReleased', '#talent-cue-btn')
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='receiving'`), 6000), 'suelta y el Talent vuelve al programa')
  await espera(1500); m = await tal.js(MEDIR(1500))
  revisar(m && Math.abs(m.db + 22.3) < 1.5, 'el programa vuelve a su nivel', dB(m))

  await dir.tocar('#ec-pause-btn')
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='paused'`)), 'en pausa, el Talent lo ve', await tal.texto('#tal-state'))
  await hasta(() => dir.js('tcEvent.paused')) // el botón dice «Reanudar» recién cuando el Director recibe la pausa
  await dir.tocar('#ec-pause-btn')
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='receiving'`), 15000), 'al reanudar, vuelve a recibir')
  await espera(1500); m = await tal.js(MEDIR(1500))
  revisar(m?.suena && Math.abs(m.db + 22.3) < 1.5, 'después de la pausa suena de verdad', dB(m))
  revisar(!(await tal.texto('#ifb-db')).startsWith('-∞'), 'y el medidor del Talent se mueve', `${await tal.texto('#ifb-db')}, medidor ${await tal.js('ifbAudioCtx?.state')}`)
  if (arg('fotos')) { await tal.foto(path.join(arg('fotos'), `talent-${TALENT}.png`)); await dir.foto(path.join(arg('fotos'), 'director.png')) }
  if (MANTENER) { linea(`abierto: ${WEB} (Ctrl+C para cerrar)`); await new Promise(r => process.once('SIGINT', r)) }

  vivo = false; await sondeo; await b('cueClose'); await b('unpublish')
  revisar(await hasta(() => dir.js('!ifbBridgeReady'), 8000), 'TallyBridge se va y el Director lo sabe')
  await dir.tocar('.ec-end')
  revisar(await hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='waiting-connection'`)), 'termina el evento', await tal.texto('#tal-state'))
}

/// El mismo evento con la app entera: el guion de `--app` la maneja y devuelve los textos de su columna del IFB.
async function conApp(dir, tal, SALA, CLAVE) {
  const app = (m, ...quiero) => new Promise((r, x) => execFile(APP, [m], { encoding: 'utf8', timeout: 60000,
    env: { ...process.env, URL: `http://${IP}:${PUERTO}`, SALA, CLAVE, FOTOS: arg('fotos', '') } }, (e, texto) => {
    if (e) return x(new Error(`app ${m}: ${e.message}`))
    const faltan = quiero.filter(q => !texto.includes(q))
    revisar(!faltan.length, `app, ${m}: ${quiero.join(' + ')}`, faltan.length ? `falta «${faltan.join('», «')}» en: ${texto.trim()}` : ''); r(texto) }))
  const estado = (e, ms) => hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='${e}'`), ms)
  const programa = async que => { const m = await tal.js(MEDIR(1500)); revisar(m?.suena && Math.abs(m.db + 20.3) < 2 && Math.abs(m.hz - 440) < 5, que, dB(m)) }
  let cerrada = false; const cerrarApp = async () => { if (!cerrada) { cerrada = true; await app('cerrar') } }; cerrar.push(cerrarApp)

  await app('abrir', 'Esperando que empiece el evento')
  if (fallas.length) throw new Error('la app no abrió lista para el evento: no se sigue')
  await dir.tocar('.ec-start')
  const t = Date.now(); revisar(await estado('receiving', 20000), 'el Director inicia el evento y la app empieza sola a publicar', `${Date.now() - t} ms`)
  await espera(500); if (await tal.js(`document.getElementById('audio-permission').classList.contains('show')`)) await tal.tocar('#return-enable')
  await espera(1000); await programa('al Talent le llega el programa')
  revisar(await hasta(() => dir.js('ifbBridgeReady')), 'el Director ya puede dar Cue')
  await app('aire', 'PUBLICANDO', 'Escuchando el retorno: 1', 'Tali')
  await app('angosta', 'PUBLICANDO', 'Escuchando el retorno: 1', 'Detener IFB')

  await dir.raton('mousePressed', '#talent-cue-btn')
  revisar(await hasta(() => dir.js('talentCueActive'), 12000), 'el Director manda Cue'); revisar(await estado('cue-active', 5000), 'el Talent ve que habla el Director')
  await app('cue', 'Dani hablando', 'bajado 12 dB')
  await dir.raton('mouseReleased', '#talent-cue-btn'); revisar(await estado('receiving', 6000), 'suelta y el Talent vuelve al programa')

  await dir.tocar('#ec-pause-btn'); await hasta(() => dir.js('tcEvent.paused')); await espera(1500)
  await app('pausa', 'evento en pausa'); await dir.tocar('#ec-pause-btn'); revisar(await estado('receiving', 15000), 'al reanudar, vuelve a recibir')

  await app('sin-entrada', 'PUBLICANDO', 'Desconectada a las', 'El talento no recibe programa', 'Elegir otra entrada')
  const m = await tal.js(MEDIR(1000)); revisar(m && m.db < -80, 'sin la entrada, el Talent queda en silencio', dB(m))
  await app('sin-permiso', 'PUBLICANDO', 'no deja que TallyBridge use', 'Abrir Configuración')
  await app('con-entrada', 'PUBLICANDO'); await programa('la entrada vuelve y el programa también')
  await app('oculta', 'aviso: ', 'PUBLICANDO'); await programa('con la ventana oculta y de vuelta, sigue sonando')
  await app('bandeja', 'Detener IFB'); revisar(await estado('waiting-source', 8000), 'se detiene el IFB desde la bandeja y el Talent lo ve')
  await app('otra-vez', 'PUBLICANDO'); revisar(await estado('receiving', 10000), 'y se vuelve a iniciar')
  await app('se-cae-el-audio'); await espera(1500); revisar(await estado('receiving', 20000), 'el audio se cae y la app lo levanta sola')
  await espera(1500); await programa('y vuelve a sonar')

  await dir.tocar('.ec-end'); revisar(await estado('waiting-connection'), 'termina el evento'); await espera(1500)
  await app('fin', 'El evento terminó')

  await hasta(() => dir.donde('.ec-start'), 8000); await dir.tocar('.ec-start'); await app('de-nuevo', 'PUBLICANDO', 'no se manda')
  revisar(await estado('receiving', 20000), 'otro evento, solo con el Cue: se inicia el IFB de nuevo')
  await hasta(() => dir.js('ifbBridgeReady')); await app('salir', 'cerrada')
  revisar(await estado('waiting-source', 8000), 'se sale de la app al aire y el Talent lo ve', await tal.texto('#tal-state'))
  revisar(await hasta(() => dir.js('!ifbBridgeReady'), 8000), 'y el Director ya no puede dar Cue'); await cerrarApp()
}

/// Las capturas de la Microsoft Store en `--tienda <carpeta>`, en los dos idiomas: una Osee simulada en esta Mac y el evento local.
async function conTienda(dir, tal, SALA, CLAVE) {
  const guion = path.join(import.meta.dirname, '../../windows/tienda/capturas.sh'), sim = path.join(TMP, 'simular')
  execFileSync('go', ['build', '-o', sim, './cmd/simular'], { cwd: path.join(import.meta.dirname, '../../core') })
  abrir('simular', sim, ['-cada', '1h', '-osee', `${IP}:19010`, '-nombre', 'GoStream Duet', '-entradas', 'HOST,WIDE,GUEST,JIB,SLIDES,VIDEO,IN7,IN8'])
  const app = (m, id) => new Promise((r, x) => execFile(guion, [m, id, TIENDA], { encoding: 'utf8', timeout: 60000,
    env: { ...process.env, URL: `http://${IP}:${PUERTO}`, SALA, CLAVE, OSEE: IP } }, (e, texto) => { linea(`${m} ${id}: ${texto.trim()}`); e ? x(e) : r(texto) }))
  const estado = e => hasta(() => tal.js(`document.getElementById('ifb-hero').dataset.state==='${e}'`), 15000)
  cerrar.push(() => app('cerrar', 'es'))
  for (const id of ['es', 'en']) {
    await app('abrir', id); await hasta(() => dir.donde('.ec-start')); await dir.tocar('.ec-start')
    revisar(await estado('receiving'), `${id}: el Talent recibe`); await espera(1500); await app('aire', id)
    await hasta(() => dir.js('ifbBridgeReady')); await dir.raton('mousePressed', '#talent-cue-btn'); revisar(await estado('cue-active'), `${id}: el Director habla`)
    await app('cue', id); await dir.raton('mouseReleased', '#talent-cue-btn'); await espera(500); await dir.tocar('.ec-end'); await espera(1000)
  }
}

let error = null
try { await correr() } catch (e) { error = e; console.error(e) }
for (const f of cerrar.reverse()) try { await f() } catch {}
await espera(500)
if (error || fallas.length) { console.log(`\nFALLÓ: ${error?.message ?? fallas.join('; ')}\nregistros en ${TMP}`); process.exit(1) }
fs.rmSync(TMP, { recursive: true, force: true }); console.log('\nTODO PASÓ'); process.exit(0)
