// #372 (reportés LOT-2.1) : « depuis » jamais pendu ni « à l'instant », « nouvel essai » seulement en erreur, cellule État jamais « ⚠ » vide. settings.js RÉEL sous node.
// Usage : node companion_cosmetic372.js settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this.title = ''; this.disabled = false; this.style = {}; this.dataset = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove() {}, toggle() {}, contains: () => false }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  appendChild(x) { this.append(x); return x; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(''); }
}
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: () => new N('x'), r1Gate: (x) => x, flash() {}, call: async () => ({}), whoSpace: { admin: false, login: 'alice', backends: [] }, whoUser: { login: 'alice' },
  fmtAge(iso) { // copie de app.js
    const t = Date.parse(iso || ''); if (isNaN(t)) return '';
    const m = Math.max(0, Math.round((Date.now() - t) / 60000));
    if (m < 2) return 'à l\'instant'; if (m < 60) return 'il y a ' + m + ' min'; const h = Math.round(m / 60); if (h < 48) return 'il y a ' + h + ' h'; return 'il y a ' + Math.round(h / 24) + ' j';
  },
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stDepuis, stCompanionRow, stStateCell };', ctx);
const { ST, stDepuis, stCompanionRow, stStateCell } = ctx.__t;
let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
const ago = (ms) => new Date(Date.now() - ms).toISOString(), inMs = (ms) => new Date(Date.now() + ms).toISOString();
const row = (companion) => { ST.states = { b1: { state: 'ok', companion } }; return stCompanionRow({ _orig: 'b1' }).text(); };
check('stDepuis : moins de 2 min, date illisible, jours', () => {
  assert.strictEqual(stDepuis(ago(30e3)), ' depuis moins de 2 min');
  assert.ok(!/à l'instant/.test(stDepuis(ago(30e3))));
  assert.strictEqual(stDepuis('pas une date'), ''); assert.strictEqual(stDepuis(''), ''); assert.strictEqual(stDepuis(undefined), '');
  assert.strictEqual(stDepuis(ago(3 * 86400e3)), ' depuis 3 j');
});
check('ligne Compagnon en marche : « depuis » correct, jamais pendu', () => {
  assert.ok(/en marche.*depuis 3 j/.test(row({ state: 'running', image: 'debian:12', since: ago(3 * 86400e3) })));
  assert.ok(/depuis moins de 2 min/.test(row({ state: 'running', image: 'debian:12', since: ago(10e3) })));
  const t = row({ state: 'running', image: 'debian:12', since: 'illisible' }); assert.ok(!/depuis/.test(t), t); assert.ok(!/·\s*$/.test(t.replace(/↻ Recréer.*/, '').trim()), 'point médian pendu : ' + t);
});
check('« nouvel essai » seulement en erreur avec retryAt', () => {
  assert.ok(/nouvel essai dans 4 min/.test(row({ state: 'error', kind: 'tools', missing: ['git'], retryAt: inMs(4 * 60e3) })));
  assert.ok(!/nouvel essai/.test(row({ state: 'running', image: 'i', retryAt: inMs(4 * 60e3) })), 'en marche');
  assert.ok(!/nouvel essai/.test(row({ state: 'error', kind: 'crashloop', msg: 'tué en boucle' })), 'crashloop sans retryAt');
});
check('cellule État jamais « ⚠ » vide ; « ● ok » pour un état ok', () => {
  const cell = (s) => { ST.states = { b1: s }; return stStateCell('b1'); };
  let c = cell({ state: 'ok' }); assert.ok(/● ok/.test(c.text()), c.text()); assert.ok(/t-green/.test(c.className));
  c = cell({ state: 'mystere' }); assert.ok(!/^⚠\s*$/.test(c.text().trim()), 'vide'); assert.ok(/mystere/.test(c.text()), c.text()); assert.ok(c.title, 'infobulle');
  c = cell({ state: 'nouveau', reason: 'cause nommée' }); assert.ok(/cause nommée/.test(c.text()), c.text());
  c = cell({ ok: false, text: 'texte du serveur' }); assert.ok(/⚠ texte du serveur/.test(c.text()));
});
if (ko) process.exit(1);
console.log('ok');
