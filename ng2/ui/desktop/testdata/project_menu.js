// Simulation (node) — #275 puis #342 : menu contextuel d'un projet. Depuis #342, admin et utilisateur ont le MÊME menu : Ouvrir, Fermer, Rafraîchir, Forcer la fermeture…,
// Déplacer, Réglages (changer de backend et l'édition YAML restent dans Réglages du projet). showProjectMenu RÉEL de app.js. Usage : node project_menu.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(name) {
  const at = src.indexOf('function ' + name + '('); if (at < 0) { console.log('KO : ' + name + ' absente'); process.exit(1); }
  let d = 0;
  for (let k = src.indexOf('{', src.indexOf(')', at)); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
class N { constructor(t) { this.tag = t; this.children = []; this.className = ''; this.style = {}; this.offsetWidth = 10; this.offsetHeight = 10; this.id = ''; this.txt = ''; this.dataset = {}; }
  append(...a) { for (const x of a) this.children.push(x); } appendChild(x) { this.children.push(x); return x; } remove() { menus.length = 0; } }
const menus = [];
const ctx = { console, Math, window: { innerWidth: 1000, innerHeight: 800 }, S: { snap: { rows: [{ path: 'd/cat/p', kind: 'project', open: false, dot: { icon: '○' } }] } },
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.txt = String(x); return n; },
  $: (id) => (id === 'ctxmenu' ? menus[0] : null), projBlocked: () => '', moveMenuState: () => ({ disabled: false, why: '' }),
  document: { body: { appendChild: (n) => { if (n.id === 'ctxmenu') menus.push(n); } } },
  refreshUntil: {}, // échéance du décompte ⟳ (const de app.js, hors des fonctions chargées) : vide = ⟳ permis
  openProject() {}, askClose() {}, refreshProject() {}, askForceClose() {}, moveBox() {}, openSettings() {}, purgeProject() {}, configEditor() {}, whoSpace: null };
vm.createContext(ctx);
vm.runInContext(grab('closeCtx') + '\n' + grab('refreshLeft') + '\n' + grab('showProjectMenu'), ctx); // refreshLeft RÉELLE (#448) : showProjectMenu l'appelle pour griser « Rafraîchir »
const labels = (space) => { menus.length = 0; ctx.whoSpace = space; ctx.showProjectMenu('d/cat/p', 5, 5); return menus[0].children.map((c) => c.txt).filter(Boolean); };
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const adm = labels(null), usr = labels({ admin: false, login: 'alice', backends: [] });
const WANT = ['Ouvrir', 'Fermer', '⟳ Rafraîchir', 'Forcer la fermeture…', '⇄ Déplacer / renommer…', '⚙ Réglages du projet…'];
check('admin : liste figée des entrées', () => assert.deepStrictEqual(adm, WANT));
check('utilisateur : liste figée des entrées', () => assert.deepStrictEqual(usr, WANT));
check('plus de « Changer de backend… », « Éditer env.yaml en YAML », « Couleur… », « Environnement du conteneur… »', () => { for (const bad of ['Changer de backend…', 'Éditer env.yaml en YAML', 'Couleur…', 'Environnement du conteneur…']) assert.ok(!adm.includes(bad) && !usr.includes(bad), bad); });
check('#448 : pendant le délai de 30 s, « Rafraîchir » est grisé avec son décompte ; hors délai, il est actif', () => {
  const item = () => { menus.length = 0; ctx.whoSpace = null; ctx.showProjectMenu('d/cat/p', 5, 5); return menus[0].children.find((c) => c.dataset && c.dataset.refresh); };
  ctx.refreshUntil['d/cat/p'] = Date.now() + 12000; const it1 = item(); assert.ok(it1, 'entrée Rafraîchir absente'); assert.ok(/\(dans 1[12] s\)/.test(it1.txt), it1.txt);
  ctx.refreshUntil['d/cat/p'] = 0; assert.strictEqual(item().txt, '⟳ Rafraîchir');
});
if (ko) { console.log(ko + ' KO'); process.exit(1); }
console.log('ok');
