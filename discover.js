'use strict'
// Busca switchers en la red local. Sin dependencias.
//
// Cada marca se reconoce por su propio protocolo y no por un puerto abierto: un 80 abierto es
// cualquier cosa, un /tally/1/status que contesta «onair» es un Roland. Todo es de solo lectura:
// ningún paquete cambia nada en un equipo (los mismos saludos y consultas que usa la conexión).
//
// Se recorre la subred de cada interfaz con IP privada, nunca más de 254 direcciones por
// interfaz, y este mismo equipo para OBS y vMix. Los ATEM además se buscan por Bonjour, que
// los encuentra aunque tengan una IP de otra subred (el caso típico: un ATEM recién sacado de
// la caja, con su 192.168.10.240 de fábrica, en una red 192.168.0.x).
//
// macOS (15 o más nuevo) pide el permiso de «Red local» la primera vez. Si está denegado,
// cada conexión a la red local falla al instante con EHOSTUNREACH, mientras que un equipo
// apagado simplemente no contesta y se agota el tiempo: eso se cuenta y vuelve como `blocked`.

const net = require('net')
const dgram = require('dgram')
const http = require('http')
const os = require('os')

const BRANDS = ['osee', 'atem', 'vmix', 'obs', 'roland', 'tricaster', 'rgblink', 'avmatrix']
const PORTS = { osee: 19010, vmix: 8099, obs: 4455, roland: 80, tricaster: 80, atem: 9910, rgblink: 1000, avmatrix: 19523 }
const AVMATRIX_RX_PORT = 19522
const CONNECT_MS = 800      // en una red local un equipo contesta en milisegundos
const REPLY_MS = 1200       // después de conectar, para que conteste al saludo
const UDP_WAIT_MS = 1500
const HOSTS_AT_ONCE = 30    // hasta 4 conexiones por equipo: unas 120 a la vez

const ip2n = ip => ip.split('.').reduce((a, b) => a * 256 + Number(b), 0)
const n2ip = n => [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.')
// 10/8, 172.16/12 y 192.168/16
const isPrivate = n => (n >>> 24) === 10 || (n >>> 20) === 0xAC1 || (n >>> 16) === 0xC0A8

function localNetworks() {
  const mine = new Set(), nets = []
  for (const addrs of Object.values(os.networkInterfaces())) {
    for (const a of addrs || []) {
      if ((a.family !== 'IPv4' && a.family !== 4) || a.internal) continue
      const self = ip2n(a.address)
      if (!isPrivate(self)) continue
      mine.add(a.address)
      let mask = ip2n(a.netmask || '255.255.255.0')
      if (mask < 0xFFFFFF00) mask = 0xFFFFFF00
      const base = (self & mask) >>> 0
      const last = (base | (~mask >>> 0)) >>> 0
      if (!nets.some(x => x.base === base)) nets.push({ base, last, cidr: `${n2ip(base)}/${32 - Math.log2(last - base + 1)}` })
    }
  }
  const hosts = []
  for (const { base, last } of nets) {
    for (let n = base + 1; n < last; n++) { const ip = n2ip(n); if (!mine.has(ip)) hosts.push(ip) }
  }
  return { hosts, nets, mine }
}

function inNetworks(ip, nets) {
  const n = ip2n(ip)
  return nets.some(x => n > x.base && n < x.last)
}

// Cuenta las conexiones que macOS rechaza al instante (permiso de Red local denegado).
function newStats() {
  return { tries: 0, refusedFast: 0, note(err, ms) { if (err && err.code === 'EHOSTUNREACH' && ms < 200) this.refusedFast++ } }
}

function tcpTalk(host, port, hello, read, stats) {
  return new Promise(resolve => {
    const t0 = Date.now()
    let buf = Buffer.alloc(0), done = false, timer
    stats.tries++
    const sock = net.connect({ host, port })
    const end = v => { if (done) return; done = true; clearTimeout(timer); sock.destroy(); resolve(v) }
    timer = setTimeout(() => end(read(buf, true)), CONNECT_MS)
    sock.on('connect', () => {
      clearTimeout(timer)
      timer = setTimeout(() => end(read(buf, true)), REPLY_MS)
      if (hello) sock.write(hello)
    })
    sock.on('data', d => {
      buf = Buffer.concat([buf, d])
      if (buf.length > 65536) return end(read(buf, true))
      const v = read(buf, false)
      if (v) end(v)
    })
    sock.on('error', e => { stats.note(e, Date.now() - t0); end(null) })
    sock.on('close', () => end(read(buf, true)))
  })
}

function httpGet(host, port, path, stats) {
  return new Promise(resolve => {
    const t0 = Date.now()
    stats.tries++
    const req = http.request({ host, port, path, method: 'GET', timeout: CONNECT_MS, headers: { Connection: 'close' } }, res => {
      let body = ''
      res.setEncoding('utf8')
      res.on('data', d => { if (body.length < 8192) body += d })
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, body }))
      res.on('error', () => resolve(null))
    })
    req.on('timeout', () => req.destroy(new Error('timeout')))
    req.on('error', e => { stats.note(e, Date.now() - t0); resolve(null) })
    req.end()
  })
}

// ── Osee GoStream: GSP en TCP 19010, se pide el nombre del equipo ──
function crc16modbus(buf) {
  let crc = 0xFFFF
  for (const b of buf) {
    crc ^= b
    for (let i = 0; i < 8; i++) crc = (crc & 1) ? (crc >>> 1) ^ 0xA001 : crc >>> 1
  }
  return crc
}
function gspPack(obj) {
  const json = Buffer.from(JSON.stringify(obj), 'utf8')
  const body = Buffer.alloc(5 + json.length)
  body[0] = 0xEB; body[1] = 0xA6; body[2] = 0x00
  body.writeUInt16LE(json.length + 2, 3)
  json.copy(body, 5)
  const crc = Buffer.alloc(2)
  crc.writeUInt16LE(crc16modbus(body), 0)
  return Buffer.concat([body, crc])
}
function readOsee(buf, final) {
  let seen = false
  for (let i = 0; i + 5 <= buf.length; i++) {
    if (buf[i] !== 0xEB || buf[i + 1] !== 0xA6) continue
    const len = buf.readUInt16LE(i + 3)
    if (i + 5 + len > buf.length) break
    try {
      const m = JSON.parse(buf.slice(i + 5, i + 5 + len - 2).toString('utf8'))
      seen = true
      if (m.id === 'deviceName' && Array.isArray(m.value) && m.value[0]) return { label: String(m.value[0]) }
    } catch {}
    i += 4 + len
  }
  return final && seen ? { label: 'GoStream' } : null
}

// ── vMix: API TCP 8099 ──
function readVmix(buf) {
  const m = buf.toString('latin1').match(/VERSION OK ([^\r\n]+)/)
  return m ? { label: 'vMix ' + m[1].trim() } : null
}

// ── OBS: obs-websocket 5 en el 4455; el saludo (op 0) dice la versión y si pide contraseña ──
function obsHello(host, port) {
  return `GET / HTTP/1.1\r\nHost: ${host}:${port}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n` +
    'Sec-WebSocket-Key: VGFsbHlCcmlkZ2UgYnVzY2E=\r\nSec-WebSocket-Version: 13\r\n' +
    'Sec-WebSocket-Protocol: obswebsocket.json\r\n\r\n'
}
function readObs(buf) {
  const s = buf.toString('latin1')
  if (!/^HTTP\/1\.1 101/.test(s)) return null
  const m = s.match(/"obsWebSocketVersion"\s*:\s*"([^"]+)"/)
  return m ? { label: 'OBS · WebSocket ' + m[1], password: /"authentication"/.test(s) } : null
}

// ── Roland Smart Tally y TriCaster: HTTP ──
async function checkHttp(host, brands, ports, stats) {
  const out = []
  const tests = []
  if (brands.includes('roland')) tests.push(httpGet(host, ports.roland, '/tally/1/status', stats).then(r => {
    if (r && r.status === 200 && /^(onair|selected|unselected)$/.test(r.body.trim().toLowerCase()))
      out.push({ switcher: 'roland', host, port: ports.roland, label: 'Roland Smart Tally' })
  }))
  if (brands.includes('tricaster')) tests.push(httpGet(host, ports.tricaster, '/v1/version', stats).then(r => {
    if (!r) return
    const auth = String(r.headers['www-authenticate'] || '')
    const name = (r.body.match(/<product_name>([^<]+)</i) || [])[1]
    if (r.status === 200 && (/<version[\s>]/i.test(r.body) || /tricaster|newtek|vizrt/i.test(r.body)))
      out.push({ switcher: 'tricaster', host, port: ports.tricaster, label: (name || 'TriCaster').trim() })
    else if ((r.status === 401 || r.status === 403) && /tricaster|newtek|vizrt|livepanel/i.test(auth))
      out.push({ switcher: 'tricaster', host, port: ports.tricaster, label: 'TriCaster', password: true })
  }))
  await Promise.all(tests)
  return out
}

// ── UDP: se manda el saludo a cada dirección y se juntan las respuestas ──
function udpSweep(hosts, port, packet, accept, bindPort) {
  return new Promise(resolve => {
    const found = new Map()
    const sock = dgram.createSocket('udp4')
    let finished = false
    const finish = err => {
      if (finished) return
      finished = true
      try { sock.close() } catch {}
      resolve({ found: [...found.values()], error: err ? (err.code || err.message) : null })
    }
    sock.on('error', finish)
    sock.on('message', (msg, rinfo) => {
      const v = accept(msg, rinfo)
      if (v && !found.has(rinfo.address)) found.set(rinfo.address, { host: rinfo.address, ...v })
    })
    sock.bind(bindPort || 0, () => {
      let i = 0
      const next = () => {
        if (finished) return
        for (let k = 0; k < 32 && i < hosts.length; k++, i++) {
          try { sock.send(packet, port, hosts[i], () => {}) } catch {}
        }
        if (i < hosts.length) setTimeout(next, 5)
        else setTimeout(() => finish(null), UDP_WAIT_MS)
      }
      next()
    })
  })
}

// El mismo saludo que usa atem-connection para abrir una sesión.
const ATEM_HELLO = Buffer.from([0x10, 0x14, 0x53, 0xab, 0x00, 0x00, 0x00, 0x00, 0x00, 0x3a, 0x00, 0x00,
  0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00])

function rgblinkHello() {
  // <T ADDR SN CMD DAT1..DAT4 CS>: el mismo 68/66/01 con que se conecta el driver
  const parts = ['00', '00', '68', '66', '01', '00', '00']
  const cs = (parts.reduce((a, b) => a + parseInt(b, 16), 0) % 256).toString(16).toUpperCase().padStart(2, '0')
  return Buffer.from(`<T${parts.join('')}${cs}>`, 'utf8')
}

function avmatrixSync() {
  const buf = Buffer.from([0x5A, 11, 0, 0, 0, 0, 2, 0xFE, 0x01, 0, 0xDD])
  let sum = 0
  for (let i = 0; i < buf.length - 2; i++) sum = (sum + buf[i]) & 0xff
  buf[buf.length - 2] = sum
  return buf
}
function isAvmatrixFrame(b) {
  return b.length >= 10 && b[0] === 0x5A && b[b.length - 1] === 0xDD && b.readUInt16LE(1) === b.length
}

// ── Bonjour: los equipos Blackmagic se anuncian como _blackmagic._tcp ──
function mdnsQuery(name) {
  const labels = name.split('.').map(l => { const b = Buffer.from(l, 'utf8'); return Buffer.concat([Buffer.from([b.length]), b]) })
  const head = Buffer.from([0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0])
  return Buffer.concat([head, ...labels, Buffer.from([0, 0, 12, 0, 1])])   // PTR, IN
}
function skipName(b, o) {
  while (o < b.length) {
    const l = b[o]
    if (l === 0) return o + 1
    if ((l & 0xC0) === 0xC0) return o + 2
    o += l + 1
  }
  return o
}
// Junta los textos TXT de una respuesta: name=…, class=… (ATEM: class=AtemSwitcher).
function mdnsTxt(b) {
  const out = {}
  try {
    const qd = b.readUInt16BE(4), rr = b.readUInt16BE(6) + b.readUInt16BE(8) + b.readUInt16BE(10)
    let o = 12
    for (let i = 0; i < qd; i++) o = skipName(b, o) + 4
    for (let i = 0; i < rr && o + 10 <= b.length; i++) {
      o = skipName(b, o)
      const type = b.readUInt16BE(o), len = b.readUInt16BE(o + 8)
      const data = o + 10
      if (type === 16) {
        for (let p = data; p < data + len;) {
          const l = b[p]
          const kv = b.slice(p + 1, p + 1 + l).toString('utf8')
          const eq = kv.indexOf('=')
          if (eq > 0) out[kv.slice(0, eq).toLowerCase()] = kv.slice(eq + 1)
          p += l + 1
        }
      }
      o = data + len
    }
  } catch {}
  return out
}
function mdnsBlackmagic() {
  return new Promise(resolve => {
    const found = new Map()
    const sock = dgram.createSocket({ type: 'udp4', reuseAddr: true })
    let finished = false
    const finish = () => { if (finished) return; finished = true; try { sock.close() } catch {}; resolve([...found.values()]) }
    sock.on('error', finish)
    sock.on('message', (msg, rinfo) => {
      const txt = mdnsTxt(msg)
      if (!/atem/i.test(txt.class || '')) return
      if (!found.has(rinfo.address)) found.set(rinfo.address, { switcher: 'atem', host: rinfo.address, label: txt.name || 'ATEM', bonjour: true })
    })
    sock.bind(0, () => {
      const q = mdnsQuery('_blackmagic._tcp.local')
      // Puerto de origen distinto del 5353: los equipos contestan directo a esta dirección.
      try { sock.send(q, 5353, '224.0.0.251', () => {}) } catch {}
      setTimeout(() => { try { sock.send(q, 5353, '224.0.0.251', () => {}) } catch {} }, 400)
      setTimeout(finish, UDP_WAIT_MS + 500)
    })
  })
}

async function pool(items, n, fn) {
  let i = 0
  const worker = async () => { while (i < items.length) { const it = items[i++]; try { await fn(it) } catch {} } }
  await Promise.all(Array.from({ length: Math.min(n, items.length) }, worker))
}

// brands: las marcas a buscar (todas si no se dice). hosts y ports solo para las pruebas.
async function discover(opts = {}) {
  const t0 = Date.now()
  const brands = (opts.brands && opts.brands.length ? opts.brands : BRANDS).filter(b => BRANDS.includes(b))
  const ports = { ...PORTS, ...(opts.ports || {}) }
  const lan = localNetworks()
  const hosts = opts.hosts || lan.hosts
  const stats = newStats()
  const found = []
  const notes = []

  const tcpBrands = brands.filter(b => ['osee', 'vmix', 'obs', 'roland', 'tricaster'].includes(b))
  const tcpJob = pool(hosts, HOSTS_AT_ONCE, async host => {
    const jobs = []
    if (tcpBrands.includes('osee')) jobs.push(tcpTalk(host, ports.osee, gspPack({ id: 'deviceName', type: 'get' }), readOsee, stats)
      .then(v => v && found.push({ switcher: 'osee', host, ...v })))
    if (tcpBrands.includes('vmix')) jobs.push(tcpTalk(host, ports.vmix, 'VERSION\r\n', readVmix, stats)
      .then(v => v && found.push({ switcher: 'vmix', host, port: ports.vmix, ...v })))
    if (tcpBrands.includes('obs')) jobs.push(tcpTalk(host, ports.obs, obsHello(host, ports.obs), readObs, stats)
      .then(v => v && found.push({ switcher: 'obs', host, port: ports.obs, ...v })))
    if (tcpBrands.includes('roland') || tcpBrands.includes('tricaster')) jobs.push(checkHttp(host, tcpBrands, ports, stats)
      .then(list => found.push(...list)))
    await Promise.all(jobs)
  })

  // OBS y vMix suelen correr en esta misma computadora.
  const localJob = opts.hosts ? Promise.resolve() : Promise.all([
    tcpBrands.includes('obs') && tcpTalk('127.0.0.1', ports.obs, obsHello('127.0.0.1', ports.obs), readObs, newStats())
      .then(v => v && found.push({ switcher: 'obs', host: '127.0.0.1', port: ports.obs, ...v })),
    tcpBrands.includes('vmix') && tcpTalk('127.0.0.1', ports.vmix, 'VERSION\r\n', readVmix, newStats())
      .then(v => v && found.push({ switcher: 'vmix', host: '127.0.0.1', port: ports.vmix, ...v }))
  ])

  const udpJobs = []
  if (brands.includes('atem')) {
    udpJobs.push(udpSweep(hosts, ports.atem, ATEM_HELLO, (m, r) => r.port === ports.atem && m.length >= 12 ? { label: 'ATEM' } : null)
      .then(r => r.found.forEach(x => found.push({ switcher: 'atem', ...x }))))
    if (!opts.hosts) udpJobs.push(mdnsBlackmagic().then(list => list.forEach(x => found.push(x))))
  }
  if (brands.includes('rgblink')) {
    udpJobs.push(udpSweep(hosts, ports.rgblink, rgblinkHello(), (m, r) => r.port === ports.rgblink && m.length >= 4 ? { label: 'RGBlink mini' } : null)
      .then(r => r.found.forEach(x => found.push({ switcher: 'rgblink', port: ports.rgblink, ...x }))))
  }
  if (brands.includes('avmatrix')) {
    udpJobs.push(udpSweep(hosts, ports.avmatrix, avmatrixSync(), m => isAvmatrixFrame(m) ? { label: 'AVMatrix' } : null,
      opts.avmatrixRxPort || AVMATRIX_RX_PORT)
      .then(r => {
        if (r.error === 'EADDRINUSE') notes.push('avmatrix-port-busy')
        r.found.forEach(x => found.push({ switcher: 'avmatrix', ...x }))
      }))
  }

  await Promise.all([tcpJob, localJob, ...udpJobs])

  // Un mismo equipo puede aparecer dos veces (ATEM por el saludo y por Bonjour): queda uno,
  // con el nombre de Bonjour si lo hay.
  const byKey = new Map()
  for (const f of found) {
    const k = f.switcher + '|' + f.host
    const prev = byKey.get(k)
    if (!prev || (f.bonjour && prev.label === 'ATEM')) byKey.set(k, { ...prev, ...f })
  }
  const list = [...byKey.values()].map(f => {
    const out = { ...f }
    delete out.bonjour
    if (!opts.hosts && f.host !== '127.0.0.1' && !inNetworks(f.host, lan.nets)) out.otherSubnet = true
    return out
  }).sort((a, b) => BRANDS.indexOf(a.switcher) - BRANDS.indexOf(b.switcher) || ip2n(a.host) - ip2n(b.host))

  return {
    found: list,
    networks: lan.nets.map(x => x.cidr),
    hosts: hosts.length,
    // Casi todo rechazado al instante: es macOS, no la red.
    blocked: stats.tries >= 20 && stats.refusedFast >= stats.tries * 0.8,
    notes,
    ms: Date.now() - t0
  }
}

module.exports = { discover, BRANDS, localNetworks, _test: { mdnsTxt, mdnsQuery, readOsee, readObs, gspPack } }
