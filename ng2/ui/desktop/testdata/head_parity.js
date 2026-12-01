// Parité (#281, J6b) : le bandeau d'alertes, la consommation Claude (usage / usageMsg / stale) et la connexion claude.ai (login / loginBad) sont rendus
// par le MÊME renderHead pour l'admin et pour l'utilisateur — mêmes champs, même DOM ; alertes « github-… » non masquables.
// app.js RÉEL sous node. Usage : node head_parity.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const at = src.indexOf('function renderHead()'); let d = 0, end = -1;
for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
const fn = src.slice(at, end);
if (/whoSpace|stUserSpace|admin/.test(fn)) { console.log('KO : renderHead teste l\'espace (admin/utilisateur) : le rendu doit être commun'); process.exit(1); }
class N { constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this.style = {}; this.classList = { add: (c) => { this.className += ' ' + c; }, toggle: () => {}, contains: () => false }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', s: x, children: [] } : x); } appendChild(x) { this.append(x); return x; }
  set textContent(v) { this._tc = v; if (v === '') this.children = []; } get textContent() { return this._tc; }
  dump() { return '<' + this.tag + ' ' + this.className.trim() + '>' + this._tc + this.children.map((c) => (c.s != null ? c.s : c.dump())).join('') + '</' + this.tag + '>'; } }
function run(space, snap) {
  const ids = {}; const $ = (id) => (ids[id] = ids[id] || new N(id));
  const ctx = { S: { snap, filter: '', quit: 0 }, $, el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; }, call: () => {}, quitText: () => '', diagBox() {},
    whoSpace: space, window: {}, console };
  vm.createContext(ctx); vm.runInContext(fn + '\nrenderHead();', ctx);
  return ['alerts', 'usage', 'login', 'msg'].map((i) => ids[i] ? ids[i].dump() : '').join('|');
}
const base = { version: 'Claude-Launcher-X', tpl: 't', rows: [], tabs: [], status: '', alerts: [] };
const snaps = {
  'consommation': Object.assign({}, base, { usage: [{ label: 'session', pct: 42, tone: 'blue', reset: 'dans 2 h', resetLevel: 'green' }, { label: 'semaine', pct: 90, tone: 'red', reset: 'ven.', alert: '⚠ épuisé ~14:00', resetLevel: 'red' }], stale: 'données de 12:03' }),
  'chargement': Object.assign({}, base, { usage: [], usageMsg: 'chargement…' }),
  'connexion à faire': Object.assign({}, base, { usage: [], usageMsg: 'indisponible', login: 'connexion claude.ai à faire', loginBad: false }),
  'connexion expirée': Object.assign({}, base, { usage: [], login: 'connexion claude.ai expirée', loginBad: true }),
  'alertes': Object.assign({}, base, { usage: [], alerts: [{ kind: 'github-gh', color: 'orange', text: '⚠ gh absent de l\'image', click: false }] }),
};
let ko = 0;
for (const [n, s] of Object.entries(snaps)) {
  try { const a = run(null, s), u = run({ admin: false, login: 'alice' }, s); assert.strictEqual(a, u, 'rendu différent admin / utilisateur'); assert.ok(a.length > 20); } catch (e) { ko++; console.log('KO', n, '—', e.message); }
}
try { // #291 : ligne qui limite mise en avant + infobulle (seuil franchi), alerte rouge (limite atteinte) / orange (avertissement), identiques admin / utilisateur
  const lim = Object.assign({}, base, { usage: [{ label: 'Session (5 h)', pct: 40, tone: 'blue', reset: 'dans 2 h' }, { label: 'Semaine (7 j)', pct: 80, tone: 'yellow', reset: 'ven.', limiting: true, tip: 'seuil de 75 % dépassé' }] });
  const a1 = run(null, lim), u1 = run({ admin: false, login: 'alice' }, lim); assert.strictEqual(a1, u1, 'ligne qui limite : rendu différent admin / utilisateur');
  assert.ok(/lab lim/.test(a1) && /◂ Semaine \(7 j\)/.test(a1) && !/◂ Session/.test(a1), 'fenêtre qui limite non mise en avant : ' + a1.slice(0, 200));
  for (const [color, text] of [['orange', '⚠ consommation claude : seuil d\'avertissement atteint (semaine)'], ['red', '⚠ limite claude atteinte jusqu\'à 14:00']]) { const o = run({ admin: false }, Object.assign({}, base, { usage: [], alerts: [{ kind: 'claude-conso', color, text, click: false }] })); assert.ok(!/✕/.test(o) && o.includes(color), color + ' : masquable ou mauvaise couleur'); }
} catch (e) { ko++; console.log('KO usage 5h/7d —', e.message); }
try { // #259 : alerte backend-<nom> (injoignable depuis 5 min, identifiants à renouveler, droits insuffisants) : orange, non masquable
  for (const t of ['⚠ backend nas injoignable depuis 5 min', '⚠ backend nas : identifiants à renouveler', '⚠ backend nas : droits insuffisants']) { const o = run({ admin: false }, Object.assign({}, base, { usage: [], alerts: [{ kind: 'backend-nas', color: 'orange', text: t, click: false }] })); assert.ok(!/✕/.test(o) && /orange/.test(o), t + ' masquable ou non orange'); }
} catch (e) { ko++; console.log('KO alertes backend —', e.message); }
try { // #286 : alertes claude-… (sans jeton, refusé / expiré, 11 mois) : orange, non masquables (dismiss indisponible côté utilisateur)
  for (const k of ['claude-absent', 'claude-refuse', 'claude-11mois']) { const o = run({ admin: false }, Object.assign({}, base, { usage: [], alerts: [{ kind: k, color: 'orange', text: '⚠ jeton claude', click: false }] })); assert.ok(!/✕/.test(o) && /orange/.test(o), k + ' masquable ou non orange : ' + o); }
} catch (e) { ko++; console.log('KO alertes claude —', e.message); }
try { // alerte github-… : pas de ✕ ; autres alertes : ✕
  const gh = run({ admin: false }, snaps['alertes']); assert.ok(!/✕/.test(gh), 'alerte github-… masquable');
  const other = run({ admin: false }, Object.assign({}, base, { usage: [], alerts: [{ kind: 'template', color: 'orange', text: 't' }] })); assert.ok(/✕/.test(other));
} catch (e) { ko++; console.log('KO alertes —', e.message); }
if (ko) { console.log(ko + ' KO'); process.exit(1); }
console.log('ok');
