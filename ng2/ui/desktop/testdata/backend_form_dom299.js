// #299 : non-régression du DOM de la fiche d'un backend (stBackendForm) — utilisateur ET admin, par type. Référence : backend_form_dom299.golden.json
// settings.js RÉEL sous node. Usage : node backend_form_dom299.js settings.js ; GOLDEN=1 pour régénérer la référence.
// (backend_state259.js est le test du test-writer : alerte et ligne de la trace sur app.js.)
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const ADMIN = { admin: false, login: 'ccoupel', backends: [], administration: true }; // v8 : l'admin est une identité à capacités (plus de `space` absent)
const byId = {};
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._id = ''; this._tc = ''; this.disabled = false; this.value = ''; this.style = {}; this.dataset = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove: () => {}, toggle: () => {}, contains: (c) => this.className.split(' ').includes(c) }; }
  set id(v) { this._id = v; byId[v] = this; } get id() { return this._id; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  appendChild(x) { this.append(x); return x; }
  prepend(...a) { for (const x of a.reverse()) this.children.unshift(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  get lastChild() { return this.children[this.children.length - 1]; } get firstChild() { return this.children[0]; }
  addEventListener() {} contains() { return false; } focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
function strictT(fn) { return function () { 'use strict'; if (this !== undefined) throw new TypeError('Illegal invocation'); return fn.apply(undefined, arguments); }; }
const appSrc = fs.readFileSync(process.argv[3] || require('path').join(__dirname, '..', 'frontend', 'app.js'), 'utf8');
const grab = (re) => { const i = appSrc.search(re); assert.ok(i >= 0, 'absent d\'app.js : ' + re); let d = 0; for (let k = appSrc.indexOf('{', i); k < appSrc.length; k++) { if (appSrc[k] === '{') d++; else if (appSrc[k] === '}' && --d === 0) return appSrc.slice(i, k + 1); } };
const termSync = [];
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout: strictT(setTimeout), setInterval: strictT(() => 0), clearTimeout: strictT(clearTimeout), clearInterval: strictT(() => {}), confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'), r1Gate: (x) => x, r1Admin: () => false, r1Denied: () => false, R1_TIP: '', flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, effectBubble: () => null, isWebClient: () => true, canReveal: () => false,
  whoSpace: { admin: false, login: 'alice', backends: [] }, call: async (m, a) => { if (m === 'termSync') termSync.push(a.path); return {}; },
};
vm.createContext(ctx);
vm.runInContext(grab(/function fmtAge\(/) + '\n' + grab(/function projState\(/) + '\n' + grab(/function reattachedTabs\(/) + '\nglobalThis.__a = { fmtAge, projState, reattachedTabs };', ctx);

vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stBackendForm };', ctx);
const { ST, stBackendForm } = ctx.__t;
ctx.stRender = () => {}; ctx.stRenderFoot = () => {}; ctx.stRenderPage = () => {};
const USER = { admin: false, login: 'alice', backends: [] };
ctx.adminCaps = () => !!(ctx.whoSpace && ctx.whoSpace.administration);
const ser = (n) => {
  if (n == null || typeof n !== 'object') return n;
  if (n.tag === '#t') return n.text();
  const o = { tag: n.tag };
  for (const k of Object.keys(n)) { if (['tag', 'children', 'classList', 'dataset', 'style', '_id', '_tc'].includes(k) || typeof n[k] === 'function') continue; if (n[k] !== '' && n[k] !== false && n[k] != null) o[k] = n[k]; }
  if (n._tc) o.tc = n._tc;
  if (n._id) o.id = n._id;
  o.c = (n.children || []).map(ser);
  return o;
};
const cases = {
  'podman-adresse': { name: 'p1', type: 'podman', host: 'tcp://h:2376', _orig: 'p1' },
  'podman-brouillon': { name: 'p2', type: 'podman', host: '' },
  'docker-pool': { name: 'd1', type: 'docker', pool: 'pl', host: 'tcp://{}:2376', _orig: 'd1', volume: 'v' },
  'docker-groupe': { name: 'd2', type: 'docker', hosts: ['a', 'b'], _orig: 'd2', shared: ['/x'] },
  'ssh': { name: 's1', type: 'ssh', host: 'u@h', engine: 'docker', engine_host: 'unix:///x', _orig: 's1', shared: ['/y'] },
  'k8s': { name: 'k1', type: 'k8s', namespace: 'ns', pvc: 'pvc', _orig: 'k1', pod: { nodeSelector: { a: 'b' } }, volumes: { '/r': 'pv' }, spread: true, context: 'cx' },
  'k8s-brouillon': { name: 'k2', type: 'k8s' },
  'host': { name: 'h1', type: 'host', _orig: 'h1' },
  'pause': { name: 'p3', type: 'docker', host: 'tcp://h:1', paused: true, _orig: 'p3' },
};
const out = {};
for (const [who, space] of [['utilisateur', USER], ['admin', ADMIN]]) for (const incl of [false, true]) {
  ctx.whoSpace = space;
  for (const [cn, b0] of Object.entries(cases)) {
    if (who === 'utilisateur' && cn === 'ssh') continue; // type refusé à un utilisateur (UserSSHRefused, P13) : aucune fiche à comparer
    const b = JSON.parse(JSON.stringify(b0));
    ST.model = { inCluster: incl, podNamespace: 'pn' };
    ST.draft = { backends: [b], pools: [{ name: 'pl', hosts: ['a'] }], defaults: {}, images: [] }; ST.orig = ST.draft; ST.secretsMissing = {}; ST.test = null;
    ST.states = { [b._orig]: { state: 'ok', companion: { state: 'running', image: 'i' } } };
    out[who + '/' + (incl ? 'cluster' : 'poste') + '/' + cn] = ser(stBackendForm(b));
  }
}
const gp = require('path').join(__dirname, 'backend_form_dom299.golden.json'), cur = JSON.stringify(out, null, 1);
if (process.env.GOLDEN) { fs.writeFileSync(gp, cur + '\n'); console.log('référence écrite'); process.exit(0); }
const ref = JSON.parse(fs.readFileSync(gp, 'utf8'));
let ko = 0;
for (const k of Object.keys(ref)) if (JSON.stringify(ref[k]) !== JSON.stringify(out[k])) { ko++; console.log('KO DOM de la fiche différent :', k); }
if (ko) process.exit(1);
console.log('ok', Object.keys(ref).length, 'fiches identiques');
