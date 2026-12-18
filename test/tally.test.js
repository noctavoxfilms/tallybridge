// Tally queue of TallyBridge 1.5 (bridge.js), against a fake TallyComm that applies
// the same rules as the server (index.js, POST /api/tally). Run: node --test test/
'use strict'
const test = require('node:test')
const assert = require('node:assert')
const http = require('node:http')
const os = require('node:os')
const fs = require('node:fs')
const path = require('node:path')

// bridge.js listens on a port, reads its config from HOME and, outside Electron,
// opens the browser: a temporary HOME, a free port and no browser.
process.env.HOME = fs.mkdtempSync(path.join(os.tmpdir(), 'tb-prueba-'))
delete process.env.APPDATA
process.env.TALLYBRIDGE_PORT = String(40000 + Math.floor(Math.random() * 20000))
require('child_process').execSync = () => {}
const { _pruebas: tb, shutdownTally } = require('../bridge.js')

// ── Fake TallyComm ──────────────────────────────────────────────
const posts = []
let delay = 0
const fail = []   // status codes for the next requests
const minus = (a, b) => a.filter(x => !b.includes(x))
function applyServer (st, bus, cams) {
  if (bus === 'program') { st.pgm = cams.slice(); st.pvw = minus(st.pvw, cams) }
  else if (bus === 'preview') { const w = minus(cams, st.pgm); if (w.length) st.pvw = w }
  else { st.pgm = minus(st.pgm, cams); st.pvw = minus(st.pvw, cams) }
}
const server = http.createServer((req, res) => {
  let b = ''
  req.on('data', d => { b += d })
  req.on('end', () => setTimeout(() => {
    const code = fail.length ? fail.shift() : 200
    if (code === 200) posts.push(JSON.parse(b))
    res.writeHead(code, { 'Content-Type': 'application/json' }).end('{"ok":true}')
  }, delay))
})
const shown = () => posts.map(p => p.camera !== undefined ? `${p.bus} ${p.camera}` : `${p.bus} [${p.cameras.join(' ')}]`)
function serverState () {
  const st = { pgm: [], pvw: [] }
  for (const p of posts) applyServer(st, p.bus, p.camera !== undefined ? [p.camera] : p.cameras)
  return st
}
const same = (a, b) => JSON.stringify([...a].sort((x, y) => x - y)) === JSON.stringify([...b].sort((x, y) => x - y))
const sleep = ms => new Promise(r => setTimeout(r, ms))
async function waitFor (msg, cond, ms = 5000) {
  const end = Date.now() + ms
  while (!cond()) { if (Date.now() > end) throw new Error('no pasó: ' + msg); await sleep(10) }
}
// A fresh start: everything this bridge lit goes off and the fake forgets it.
async function reset () {
  delay = 0
  await waitFor('la fila vacía', tb.idle)
  await tb.clearAllTally()
  posts.length = 0
}

test.before(async () => {
  await new Promise(r => server.listen(0, '127.0.0.1', r))
  Object.assign(tb.state.config, { tallyUrl: `http://127.0.0.1:${server.address().port}`, tallyRoom: 'PRUEBA', tallyApiKey: 'tk_prueba' })
  for (let i = 1; i <= 8; i++) tb.state.mapping['s' + i] = i
})
test.after(async () => { await shutdownTally('test'); server.close(); setTimeout(() => process.exit(0), 50) })

test('_tallyOps lleva TallyComm de cualquier estado a cualquier otro', () => {
  for (const single of [false, true]) {
    const states = []
    for (let code = 0; code < 27; code++) {
      const st = { pgm: [], pvw: [] }
      for (let cam = 1, c = code; cam <= 3; cam++, c = Math.floor(c / 3)) {
        if (c % 3 === 1) st.pgm.push(cam); else if (c % 3 === 2) st.pvw.push(cam)
      }
      if (!single || (st.pgm.length <= 1 && st.pvw.length <= 1)) states.push(st)
    }
    for (const from of states) for (const to of states) for (const force of [false, true]) {
      const ops = tb._tallyOps(from, to, single, force)
      const st = { pgm: from.pgm.slice(), pvw: from.pvw.slice() }
      for (const op of ops) {
        assert.ok(!(single && !op.cams.length), 'single sin cámaras')
        applyServer(st, op.bus, op.cams)
      }
      assert.ok(same(st.pgm, to.pgm) && same(st.pvw, to.pvw), `${JSON.stringify({ single, force, from, to, ops, st })}`)
      if (!force && same(from.pgm, to.pgm) && same(from.pvw, to.pvw)) assert.strictEqual(ops.length, 0)
    }
  }
})

test('un corte manda solo el bus que cambió', async () => {
  await reset()
  tb.updateTallyStateMulti(['s1'], ['s2'])
  await waitFor('conectar', () => tb.idle() && posts.length === 2)
  assert.deepStrictEqual(shown(), ['program [1]', 'preview [2]'])
  posts.length = 0
  tb.updateTallyStateMulti(['s3'], ['s2'])   // solo el program
  tb.updateTallyStateMulti(['s3'], [])       // PVW a negro
  await waitFor('los cortes', () => tb.idle() && posts.length >= 2)
  assert.deepStrictEqual(shown(), ['program [3]', 'clear [2]'])
})

test('una seguidilla de cortes con el servidor lento no manda los intermedios', async () => {
  await reset()
  delay = 150
  tb.updateTallyStateMulti(['s1'], ['s2'])
  await sleep(30)   // el primero ya salió
  tb.updateTallyStateMulti(['s3'], ['s2'])
  tb.updateTallyStateMulti(['s3'], ['s4'])
  tb.updateTallyStateMulti(['s5'], ['s4'])
  tb.updateTallyStateMulti(['s5'], ['s6'])
  await waitFor('la fila vacía', () => tb.idle() && posts.length >= 4)
  await sleep(200)
  assert.deepStrictEqual(shown(), ['program [1]', 'preview [2]', 'program [5]', 'preview [6]'])
})

test('una sola escena por bus: un program a una escena sin cámara no deja el rojo', async () => {
  await reset()
  tb.state.pgmScene = undefined; tb.state.pvwScene = undefined
  tb.updateTallyState('s1', 's2')
  tb.updateTallyState('s9', 's1')   // s9 sin cámara: la 1 pasa a preview
  await waitFor('los cortes', () => tb.idle() && posts.length >= 3)
  const st = serverState()
  assert.ok(same(st.pgm, []) && same(st.pvw, [1]), JSON.stringify({ st, posts: shown() }))
})

test('un pedido que no llega se vuelve a mandar con el estado de ahora', async () => {
  await reset()
  tb.updateTallyStateMulti(['s1'], ['s2'])
  await waitFor('conectar', () => tb.idle() && posts.length === 2)
  posts.length = 0
  fail.push(503)   // el «program [3]» del corte
  tb.updateTallyStateMulti(['s3'], ['s2'])
  await waitFor('el reenvío', () => tb.idle() && posts.length >= 3, 6000)
  assert.deepStrictEqual(shown(), ['clear [1]', 'program [3]', 'preview [2]'])
})

test('200 cambios al azar con el servidor lento: TallyComm termina como la switcher', async () => {
  let seed = 7
  const rnd = n => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % n }
  for (let round = 0; round < 3; round++) {
    await reset()
    delay = 12
    let n = 0
    for (let i = 0; i < 200; i++) {
      const single = rnd(2) === 0
      const pgm = [], pvw = []
      for (let cam = 1; cam <= 8; cam++) {
        const r = rnd(5)
        if (r === 0 && (!single || !pgm.length)) pgm.push('s' + cam)
        else if (r === 1 && (!single || !pvw.length)) pvw.push('s' + cam)
      }
      if (single) tb.updateTallyState(pgm[0] || null, pvw[0] || null)
      else tb.updateTallyStateMulti(pgm, pvw)
      n++
      await sleep(rnd(8))
    }
    await waitFor('la fila vacía', tb.idle, 10000)
    const st = serverState(), want = tb.onAir()
    assert.ok(same(st.pgm, want.pgm) && same(st.pvw, want.pvw), JSON.stringify({ st, want }))
    console.log(`ronda ${round}: ${posts.length} pedidos para ${n} cambios`)
  }
})
