// Toma el diccionario de la ventana de la 1.5.15 (bridge-ui.html, `var _i`) y arma el catálogo de la 2.0
// (catalogo.json: {"es": {clave: texto}, "en": {clave: texto}}). Se corrió una vez, el 17 dic 2026; desde
// entonces el catálogo se edita a mano. <strong> → **, <code> → `, <br> → salto de línea.
const fs = require('fs'), path = require('path'), vm = require('vm')
const repo = path.join(__dirname, '..', '..')
const html = fs.readFileSync(path.join(repo, 'bridge-ui.html'), 'utf8')
const start = html.indexOf('var _i = {'), end = html.indexOf('\n}\n', start)
const dict = vm.runInNewContext(html.slice(start, end + 2).replace(/^var _i = /, '(') + ')')
const md = s => String(s).replace(/<\/?strong>/g, '**').replace(/<\/?code>/g, '`').replace(/<br\s*\/?>/g, '\n')
const out = { es: {}, en: {} }
for (const k of Object.keys(dict)) { out.es[k] = md(dict[k].es); out.en[k] = md(dict[k].en) }
fs.writeFileSync(path.join(__dirname, 'catalogo.json'), JSON.stringify(out, null, 1) + '\n')
console.log(Object.keys(dict).length + ' claves')
