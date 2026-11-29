// Simulation (node) — #275 : menu contextuel d'un projet. L'utilisateur n'a PAS « Changer de backend… » (déplacement entre backends hors périmètre) ;
// l'admin l'a, et tout le reste du menu est identique. showProjectMenu RÉEL de app.js. Usage : node project_menu.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(name) {
  const at = src.indexOf('function ' + name + '('); if (at < 0) { console.log('KO : ' + name + ' absente'); process.exit(1); }
  let d = 0;
  for (let k = src.indexOf('{', src.indexOf(')', at)); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
class N { constructor(t) { this.tag = t; this.children = []; this.className = ''; this.style = {}; this.offsetWidth = 10; this.offsetHeight = 10; this.id = ''; this.txt = ''; }
  append(...a) { for (const x of a) this.children.push(x); } appendChild(x) { this.children.push(x); return x; } remove() { menus.length = 0; } }
const menus = [];
const ctx = { console, Math, window: { innerWidth: 1000, innerHeight: 800 }, S: { snap: { rows: [{ path: 'd/cat/p', kind: 'project', open: false, dot: { icon: '○' } }] } },
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.txt = String(x); return n; },
  $: (id) => (id === 'ctxmenu' ? menus[0] : null), projBlocked: () => '', moveMenuState: () => ({ disabled: false, why: '' }),
  document: { body: { appendChild: (n) => { if (n.id === 'ctxmenu') menus.push(n); } } },
  openProject() {}, askClose() {}, refreshProject() {}, askForceClose() {}, moveBox() {}, openSettings() {}, purgeProject() {}, configEditor() {}, whoSpace: null };
vm.createContext(ctx);
vm.runInContext(grab('closeCtx') + '\n' + grab('showProjectMenu'), ctx);
const labels = (space) => { menus.length = 0; ctx.whoSpace = space; ctx.showProjectMenu('d/cat/p', 5, 5); return menus[0].children.map((c) => c.txt).filter(Boolean); };
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const adm = labels(null), usr = labels({ admin: false, login: 'alice', backends: [] });
check('admin : « Changer de backend… » présent', () => assert.ok(adm.includes('Changer de backend…'), adm.join(' | ')));
check('utilisateur : « Changer de backend… » absent', () => assert.ok(!usr.includes('Changer de backend…'), usr.join(' | ')));
check('utilisateur : le reste du menu = admin (hors env.yaml YAML)', () => assert.deepStrictEqual(usr, adm.filter((l) => l !== 'Changer de backend…' && l !== 'Éditer env.yaml en YAML')));
if (ko) { console.log(ko + ' KO'); process.exit(1); }
console.log('ok');
