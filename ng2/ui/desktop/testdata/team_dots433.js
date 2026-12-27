// Hotfix v8.2.3 partie 4 (#433) : pastille d'état de chaque teammate dans la carte « Team » — trois états, sur les pastilles EXISTANTES, sans libellé :
//   déclaré (dans la config, aucun pane ni processus) : « ○ » grise (t-dim) ; spawné (pane vivant, au repos) : « ● » pleine (ni grise ni verte) ; actif (en travail) : « ● » pleine verte (t-green).
// renderCardsBase de app.js RÉEL sous node. Usage : node team_dots433.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf('function ' + name + '('); assert.ok(at >= 0, name + ' absent'); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end) + '\n'; };
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this.title = ''; this.style = {}; this.dataset = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove() {}, toggle() {}, contains: (c) => this.className.split(' ').includes(c) }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', className: '', children: [], text: () => x } : x); }
  appendChild(x) { this.append(x); return x; } insertBefore(x) { this.append(x); return x; }
  get firstChild() { return this.children[0]; } get lastChild() { return this.children[this.children.length - 1]; } prepend(...a) { this.children.unshift(...a); } closest() { return null; } querySelector() { return null; } querySelectorAll() { return []; }
  addEventListener() {} setAttribute() {} getBoundingClientRect() { return { left: 0, bottom: 0 }; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(''); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const find = (n, f) => { const o = []; walk(n, (x) => { if (f(x)) o.push(x); }); return o; };
const box = new N('div');
const stub = () => new Proxy(function () {}, { get: (_, k) => (k === Symbol.toPrimitive ? () => '' : stub()), apply: () => stub() });
const base = {
  console, assert, Set, Map, Object, Array, Date, Math, String, Number, JSON, Promise, Error, TypeError, RegExp, Boolean, Symbol, parseInt, parseFloat, isNaN, encodeURIComponent, decodeURIComponent, setTimeout, clearTimeout, undefined,
  S: { cards: null, snap: { rows: [] }, cursor: '' },
  $: () => box, el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  prefs: { get: (k, d) => d, set() {} }, clientRemote: false, teamClick: { key: null, at: 0 }, teamBusy: {},
  refreshBand: () => null, onIdentity: () => false, tone: () => '', call: async () => ({}), flash() {}, renderCards() {}, setCardsHidden() {},
};
const ctx = new Proxy(base, { has: () => true, get: (t, k) => (k in t ? t[k] : (typeof k === 'symbol' ? undefined : stub())), set: (t, k, v) => { t[k] = v; return true; } });
vm.createContext(ctx);
const render = vm.runInContext('(function () {\n' + grab('renderCardsBase') + grab('teamCell') + grab('teamCellView') + grab('teamLaunchOn') + grab('teamMaskedFoot') + 'return renderCardsBase;\n})()', ctx);
const T = (name, extra) => ({ name, agent: name, started: false, active: false, ...extra });
const dots = (team) => {
  box.children = []; base.S.cards = { path: 'k8s/perso/p', name: 'p', loaded: true, isRepo: true, open: true, team, teamHead: {} };
  try { render(); } catch (e) { console.log('THROW', e.stack.split('\n').slice(0, 3).join(' / ').slice(0, 300)); }
  const rows = find(box, (n) => n.className && /\btr\b/.test(n.className));
  const out = {};
  for (const r of rows) { const mark = r.children[0]; out[r.children.find((c) => /\bn\b/.test(c.className)).text().replace(/^\+ /, '')] = { ch: mark.text(), cls: mark.className }; }
  return out;
};
const kind = (d) => (d.ch === '○' ? (/t-dim/.test(d.cls) ? 'declared' : 'bad-hollow') : d.ch === '●' ? (/t-green/.test(d.cls) ? 'active' : /t-dim/.test(d.cls) ? 'bad-grey-full' : 'spawned') : 'bad:' + d.ch);
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
check('trois états distincts : déclaré ○ gris, spawné ● plein, actif ● plein vert', () => {
  const d = dots([T('leader', { started: true, pane: '%1' }), T('declare'), T('spawne', { started: true, pane: '%2' }), T('actif', { started: true, active: true, pane: '%3' })]);
  assert.deepStrictEqual([kind(d.declare), kind(d.spawne), kind(d.actif)], ['declared', 'spawned', 'active'], JSON.stringify(d));
});
check('un teammate à jour du template (tplState ok) n\'est PAS vert s\'il est seulement spawné (la couleur dit l\'activité, plus la version)', () => {
  const d = dots([T('a', { started: true, pane: '%2', tplState: 'ok' }), T('b', { started: true, active: true, pane: '%3', tplState: 'late' })]);
  assert.strictEqual(kind(d.a), 'spawned', JSON.stringify(d.a)); assert.strictEqual(kind(d.b), 'active', JSON.stringify(d.b));
});
check('teammate déclaré à jour du template : reste ○ gris', () => assert.strictEqual(kind(dots([T('a', { tplState: 'ok' })]).a), 'declared'));
check('claude lancé sans drapeau started : compté spawné (pastille pleine)', () => assert.strictEqual(kind(dots([T('a', { claude: '2.1.0' })]).a), 'spawned'));
check('transitions déclaré → spawné → actif → spawné : la pastille suit', () => {
  const seq = [T('x'), T('x', { started: true, pane: '%2' }), T('x', { started: true, active: true, pane: '%2' }), T('x', { started: true, pane: '%2' })];
  assert.deepStrictEqual(seq.map((m) => kind(dots([m]).x)), ['declared', 'spawned', 'active', 'spawned']);
});
check('aucun libellé exigé : la pastille est le seul indicateur (un caractère)', () => { const d = dots([T('a', { started: true, active: true, pane: '%2' })]); assert.strictEqual(d.a.ch.length, 1); });
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
