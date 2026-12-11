// #259 (LOT-5, R3) : états d'un backend dans l'interface — colonne État (§10), case « En pause », arbre (⏸ / ⊘), onglet déconnecté puis rattaché, alerte backend-<nom> non masquable.
// settings.js et app.js RÉELS sous node, minuteries STRICTES. Usage : node backend_ui259.js settings.js [app.js]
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
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stStateCell, stBackendValue, stBackendForm, stBuildChanges, docLocalProblems };', ctx);
const { ST, stStateCell, stBackendValue, stBackendForm, stBuildChanges, docLocalProblems } = ctx.__t, A = ctx.__a;
ctx.stRender = () => {}; ctx.stRenderFoot = () => {}; ctx.stRenderPage = () => {};
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message, process.env.DBG ? e.stack : ''); } };
const ago = (min) => new Date(Date.now() - min * 60000).toISOString();
const cell = (s) => { ST.states = { b: s }; const c = stStateCell('b'); return { text: c.text(), cls: c.className, title: c.title }; };
check('colonne État : un texte par état (§10)', () => {
  assert.ok(/injoignable depuis 7 min/.test(cell({ state: 'unreachable', since: ago(7), reason: 'délai dépassé' }).text));
  assert.ok(/identifiants à renouveler/.test(cell({ state: 'forbidden', since: ago(1) }).text));
  assert.ok(/droits insuffisants/.test(cell({ state: 'degraded', reason: 'droits insuffisants : get statefulsets' }).text) && /get statefulsets/.test(cell({ state: 'degraded', reason: 'droits insuffisants : get statefulsets' }).text));
  assert.ok(/PVC projets absent/.test(cell({ state: 'degraded', reason: 'PVC projets absent' }).text));
  assert.ok(/ssh interdit en mode serveur/.test(cell({ state: 'refused' }).text));
  assert.ok(/⏸ en pause/.test(cell({ state: 'paused' }).text));
  assert.ok(/^t-green/.test(cell({ ok: true, text: 'ok' }).cls));
});
check('secret manquant (code secret_missing, state forbidden) : le texte nommé du serveur reste affiché', () => {
  const c = cell({ ok: false, state: 'forbidden', code: 'secret_missing', text: 'kubeconfig manquant — colle-le dans Réglages → Backends' }); assert.ok(/kubeconfig manquant/.test(c.text) && !/identifiants à renouveler/.test(c.text), c.text);
});
check('unreachable sans since (série de 3 échecs incomplète) : pas de « depuis »', () => { assert.ok(!/depuis/.test(cell({ state: 'unreachable' }).text)); });
check('colonne État : pool = infobulle par machine', () => {
  const c = cell({ state: 'unreachable', since: ago(3), reason: 'injoignable (peut-être sur m1, m2)', machines: [{ name: 'm1', state: 'unreachable' }, { name: 'm2', state: 'ok' }] });
  assert.ok(/m1 : unreachable/.test(c.title) && /m2 : ok/.test(c.title), c.title);
});
check('admin inchangé : sans `state`, ok / text comme avant', () => { assert.ok(/● ok/.test(cell({ ok: true, text: 'ok' }).text)); assert.ok(/⚠ /.test(cell({ ok: false, text: 'refusé' }).text)); });
check('fiche : case « En pause » (toutes identités) ; écrite paused:true, retirée si décochée', () => {
  const b = { name: 'docker-lab', type: 'docker', host: 'tcp://1.2.3.4:2376', _orig: 'docker-lab' };
  ST.draft = { backends: [b], pools: [], defaults: {}, images: [] }; ST.orig = { backends: [{ name: 'docker-lab', type: 'docker', host: 'tcp://1.2.3.4:2376' }], pools: [], defaults: {}, images: [] };
  assert.ok(/En pause/.test(stBackendForm(b).text()), 'case absente pour l\'utilisateur');
  b.paused = true; assert.strictEqual(stBackendValue(b).paused, true); assert.ok(stBuildChanges().some((c) => c.op === 'set' && c.at[1] === 'docker-lab' && c.value.paused === true));
  b.paused = false; assert.ok(!('paused' in stBackendValue(b)));
  ctx.whoSpace = ADMIN; assert.ok(/En pause/.test(stBackendForm({ name: 'x', type: 'docker', host: 'tcp://1.2.3.4:2376' }).text()), 'case absente pour l\'admin (parité)'); ctx.whoSpace = { admin: false, login: 'alice', backends: [] };
});
check('#381 : fiche du backend identique pour l\'admin (même composant, ligne « Compagnon » comprise) ; aucun lien /files/_admin', () => {
  const b = { name: 'docker-lab', type: 'docker', host: 'tcp://1.2.3.4:2376', _orig: 'docker-lab' };
  ST.draft = { backends: [b], pools: [], defaults: {}, images: [] }; ST.orig = ST.draft; ST.states = { 'docker-lab': { state: 'ok', companion: { state: 'running', image: 'debian:12' } } };
  const user = stBackendForm(b).text();
  ctx.whoSpace = { admin: false, login: 'ccoupel', backends: [], administration: true }; ctx.whoUser = { login: 'ccoupel', role: 'admin' };
  try { const adm = stBackendForm(b).text(); assert.ok(/Compagnon/.test(adm), 'ligne Compagnon absente pour l\'admin'); assert.strictEqual(adm, user, 'fiche différente entre admin et utilisateur'); }
  finally { ctx.whoSpace = { admin: false, login: 'alice', backends: [] }; delete ctx.whoUser; }
  for (const src of [appSrc, fs.readFileSync(process.argv[2], 'utf8')]) assert.ok(!/\/files\/_admin|['"]_admin['"]/.test(src), 'segment _admin dans le frontend');
});
check('#299 : IDENTITY (mode B) — forme vérifiée avant enregistrement, message nommé ; vide = mode A', () => {
  const mk = (v) => ({ model: { settings: [{ key: 'IDENTITY', editable: true, type: 'string', label: 'Identité du poste' }] }, d: { v: { IDENTITY: v }, reset: {} } });
  const probs = (v) => { ST.docs = { conf: mk(v) }; return docLocalProblems('conf'); };
  for (const ok of ['', 'github-6', 'github-123456789', 'local-admin', 'local-bob-2']) assert.strictEqual(probs(ok).length, 0, ok);
  for (const bad of ['_admin', 'github-0', 'github-abc', 'Local-x', 'local-', 'a/b', 'local-' + 'x'.repeat(42)]) { const p = probs(bad); assert.strictEqual(p.length, 1, bad); assert.ok(/IDENTITY : identité invalide/.test(p[0].message) && p[0].message.includes(bad), p[0].message); }
  assert.ok(!vm.runInContext("ST_COMMON_KEYS.has('IDENTITY')", ctx), 'IDENTITY est une clé de poste, pas commune');
});
check('#299 option B : types de backend selon les capacités de l\'identité (admin : host et ssh ; utilisateur : sans)', () => {
  const types = () => { const sel = stBackendForm({ name: 'x', type: 'docker', host: 'tcp://1.2.3.4:2376' }); let out = []; walk(sel, (n) => { if (n.tag === 'select' && n.children.some((o) => o.value === 'k8s')) out = n.children.map((o) => o.value); }); return out; };
  const usr = types(); assert.ok(!usr.includes('host') && !usr.includes('ssh'), 'utilisateur : ' + usr);
  ctx.whoSpace = { admin: false, login: 'ccoupel', backends: [], administration: true }; ctx.adminCaps = () => true; // adminCaps vient d'app.js (hors de ce contexte)
  try { const adm = types(); assert.ok(adm.includes('host') && adm.includes('ssh'), 'admin : ' + adm); } finally { ctx.whoSpace = { admin: false, login: 'alice', backends: [] }; delete ctx.adminCaps; }
});
check('arbre : projet de la trace — pause ⏸, injoignable ⊘, identifiants / droits ⊘ jaune', () => {
  const st = (state) => A.projState({ unreachable: { backend: 'nas', state, since: ago(10), reason: 'x' } });
  assert.strictEqual(st('paused').icon, '⏸'); assert.ok(/en pause/.test(st('paused').title));
  assert.strictEqual(st('unreachable').icon, '⊘'); assert.ok(/injoignable depuis/.test(st('unreachable').title));
  assert.ok(/identifiants à renouveler/.test(st('forbidden').title) && /droits insuffisants/.test(st('degraded').title));
  assert.strictEqual(st('unreachable').kind, 'unreach');
});
check('onglet déconnecté puis rattaché : termSync demandé, une fois', () => {
  const prev = { tabs: [{ path: 'a', state: 'disconnected' }, { path: 'b', state: 'ready' }] };
  assert.strictEqual(JSON.stringify(A.reattachedTabs(prev, { tabs: [{ path: 'a', state: 'ready' }, { path: 'b', state: 'ready' }] })), '["a"]');
  assert.strictEqual(A.reattachedTabs(prev, { tabs: [{ path: 'a', state: 'disconnected' }] }).length, 0);
  assert.strictEqual(A.reattachedTabs({ tabs: [{ path: 'a', state: 'ready' }] }, { tabs: [{ path: 'a', state: 'ready' }] }).length, 0);
});
check('app.js : onglet « ⊘ déconnecté » et alerte backend-<nom> non masquable', () => {
  assert.ok(/t\.state === 'disconnected'/.test(appSrc) && /déconnecté/.test(appSrc));
  assert.ok(/\^\(github\|claude\|backend-\)/.test(appSrc), 'alertes backend-* masquables');
});
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0);
