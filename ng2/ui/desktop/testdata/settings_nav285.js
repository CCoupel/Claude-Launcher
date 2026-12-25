// #285 (GATE cycle 3) : navigation de la fenêtre de réglages — onglets d'espace et rubriques du rail : le contenu change à chaque clic, aucune exception, admin ET utilisateur. settings.js RÉEL.
// Usage : node settings_nav285.js settings.js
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
  addEventListener() {} contains() { return false; } focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; } setAttribute() {}
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
// Minuteries « strictes » comme Chrome : appelées comme méthode d'un objet (this !== undefined) -> TypeError « Illegal invocation » (node, lui, le tolère : c'est pourquoi le gel n'a jamais été vu)
function strictT(fn) { return function () { 'use strict'; if (this !== undefined) throw new TypeError('Illegal invocation'); return fn.apply(undefined, arguments); }; }
const appSrc = fs.readFileSync(process.argv[3] || require('path').join(__dirname, '..', 'frontend', 'app.js'), 'utf8');
const grabApp = (re) => { const i = appSrc.search(re); let d = 0; for (let k = appSrc.indexOf('{', i); k < appSrc.length; k++) { if (appSrc[k] === '{') d++; else if (appSrc[k] === '}' && --d === 0) return appSrc.slice(i, k + 1); } };
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [], getElementById: () => null }, console, window: { isSecureContext: true }, setTimeout: strictT(setTimeout), setInterval: strictT(() => 0), clearTimeout: strictT(clearTimeout), clearInterval: strictT(() => {}), confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, flash() {}, openModal(fn) { const b = new N('div'); b.classList.add = () => {}; b.innerHTML = ''; fn(b); const w = (n) => { if (n.id) byId[n.id] = n; for (const c of n.children || []) w(c); }; w(b); }, closeModal() {}, S: { snap: { rows: [], webUI: { state: 'on', server: true, enabled: true, access: 'proxy', listen: '0.0.0.0:8080', lan: true } } }, effectBubble: () => null, isWebClient: () => true, canReveal: () => false,
  whoSpace: ADMIN, adminCaps: () => !!(ctx.whoSpace && ctx.whoSpace.administration), whoUser: { login: 'admin@local' }, call: async (m, a) => { if (m === 'configModel') return a.kind === 'hub' ? REAL.hub : a.kind === 'config.conf' ? REAL.conf : a.kind === 'env.yaml' ? REAL.env : { exists: false, path: 'backends.yaml', mtime: '', problems: [], model: { backends: [], pools: [], defaults: {}, images: [] } }; if (m === 'backendStates') return { states: {}, load: {} }; return {}; }, FONT_SIZE: 14, MIN_FONT: 8, MAX_FONT: 32, setFontSize() {}, prefs: { get: () => false }, applyBar() {}, pjLoad: async () => {}, savedNote: () => '',
  layoutDrop() {}, paintLayoutButton() {}, DW_DEFAULT: '', FONT_DEFAULT: 14, CARDS_DEFAULT: 14, zoneSize: () => 14, zoneStep() {}, zoneDefault: () => 14, TREE_DEFAULT: 14,
};
vm.createContext(ctx);
// VRAI œil d'app.js (createEye / eyesHide / eyesShown), minuteries strictes
vm.runInContext('const EYES = new Set();\n' + grabApp(/function createEye\(/) + '\n' + grabApp(/function eyesHide\(/) + '\nconst eyesShown = () => [...EYES].some((e) => e.state().shown);', ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { openSettings, ST, ST_RAIL, stRender, stRenderPage, stRenderRail, stRenderFoot, stSpaceOf, docDraftOf };', ctx);
const { openSettings, ST, ST_RAIL, stRender, stSpaceOf, docDraftOf } = ctx.__t;
let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message, process.env.DBG ? e.stack : ''); } };
const REAL = JSON.parse(fs.readFileSync(require('path').join(__dirname, 'config_models_admin.json'), 'utf8')); // modèles RÉELS d'un launcher admin (configModel hub / config.conf / env.yaml)
const hubModel_unused = { hub: 'PC1', present: true, goos: 'linux', effective: {}, settings: { paths: [], browser_paths: [], browser_server: {}, remote_user: {}, desktop_web: {} }, resolved: {} };
const confModel = { groups: [{ id: 'claude', label: 'Claude Code' }, { id: 'projets', label: 'Projets' }], unrecognized: [], settings: [
  { key: 'CLAUDE_DISABLE_MOUSE', label: 'Souris', group: 'claude', type: 'bool', editable: true, set: false, value: '', default: '', help: '' },
  { key: 'GITHUB_DIR', label: 'Dossier des projets', group: 'projets', type: 'string', editable: true, set: false, value: '', default: '', help: '' }] };
const mkDoc = (id, src) => { const r = REAL[src || id]; return { loading: false, model: r.model, path: r.path, mtime: r.mtime, exists: r.exists, problems: r.problems || [], d: docDraftOf(id, r.model), o: docDraftOf(id, r.model), res: null }; };
// état d'une fenêtre admin ouverte : documents chargés, modèle de backends relu
const setup = (admin) => {
  ctx.whoSpace = admin ? ADMIN : { admin: false, login: 'alice', backends: [] };
  Object.assign(ST, { on: true, loading: false, page: 'backends', space: 'me', project: '', docs: { conf: mkDoc('conf'), plat: mkDoc('plat', 'conf'), env: mkDoc('env'), hub: mkDoc('hub') },
    draft: { backends: [], pools: [], defaults: {}, images: [] }, orig: { backends: [], pools: [], defaults: {}, images: [] }, sel: { backend: 0, pool: 0 }, states: {}, load: {}, loadProblems: [], result: null });
  byId.strail = new N('div'); byId.stspaces = new N('div'); byId.stpg = new N('div'); byId.stfoot = new N('div'); byId.stpath = new N('span');
};
const tabs = () => byId.stspaces.children, rail = () => byId.strail.children.filter((c) => /\bri\b/.test(c.className || ''));
const clickTab = (label) => { const t = tabs().find((x) => x.text().includes(label)); assert.ok(t, 'onglet « ' + label + ' » absent'); t.onclick(); };
const clickRail = (label) => { const r = rail().find((x) => x.text().trim() === label); assert.ok(r, 'rubrique « ' + label + ' » absente du rail : ' + rail().map((x) => x.text().trim())); r.onclick(); };
const content = () => byId.stpg.text();
const walkThrough = (admin) => {
  setup(admin); stRender();
  const seen = new Set();
  const visit = (label, mark) => { clickRail(label); const c = content(); assert.ok(/./.test(c), label + ' : contenu vide'); assert.ok(c.includes(mark), label + ' : le contenu n\'a pas changé (attendu « ' + mark + ' ») : ' + c.slice(0, 80)); assert.ok(byId.strail.children.some((x) => /\bri on\b/.test(x.className || '') && x.text().trim() === label), label + ' : rubrique non sélectionnée dans le rail'); };
  if (admin) {
    clickTab('Administration'); assert.ok(content().includes('Plateforme'), 'Plateforme attendue : ' + content().slice(0, 80));
    visit('Ce poste', 'Ce poste'); visit('Serveur de maquettes', 'Serveur de maquettes'); visit('Interface web', 'Interface web'); visit('Plateforme', 'Plateforme');
    clickTab('Mes paramètres');
  }
  visit('Backends', 'Backends'); visit('Pools', 'Pools de machines'); visit('Défauts', 'Défauts'); visit('Launcher', 'Launcher'); visit('Conteneurs', 'Conteneurs');
  if (admin) { clickTab('Administration'); assert.ok(content().includes('Plateforme') || content().length > 0); clickTab('Mes paramètres'); visit('Pools', 'Pools de machines'); }
};
check('admin : Administration → 4 rubriques → Mes paramètres → 5 rubriques', () => walkThrough(true));
check('œil de la page Plateforme (minuteries strictes) : Plateforme → Ce poste → Mes paramètres › Backends : le contenu change à chaque clic', () => {
  setup(true); stRender(); clickTab('Administration'); assert.ok(content().includes('Plateforme'));
  let eyes = 0; walk(byId.stpg, (n) => { if (/\beye\b/.test(n.className || '')) eyes++; }); assert.ok(eyes > 0, 'aucun œil sur la page Plateforme (le cas du gel)');
  clickRail('Ce poste'); assert.ok(content().includes('Ce poste'), 'figé après la page Plateforme : ' + content().slice(0, 80));
  clickTab('Mes paramètres'); clickRail('Backends'); assert.ok(content().includes('Backends'), 'figé au retour sur Mes paramètres');
});
check('une page qui lève une exception ne fige ni le rail ni les onglets (admin)', () => {
  setup(true); stRender(); const orig = ctx.stPageHub; ctx.stPageHub = () => { throw new Error('boum'); }; const err = console.error; let logged = 0; ctx.console = { error() { logged++; }, log() {} };
  try {
    clickTab('Administration'); clickRail('Ce poste');
    assert.ok(/n'a pas pu être affichée.*boum/.test(content()), 'erreur non dite dans la page : ' + content().slice(0, 100)); assert.ok(logged > 0, 'rien dans la console');
    clickRail('Serveur de maquettes'); assert.ok(content().includes('Serveur de maquettes'), 'navigation figée après l\'exception');
    clickTab('Mes paramètres'); clickRail('Launcher'); assert.ok(content().includes('Launcher'), 'retour sur Mes paramètres figé');
  } finally { ctx.stPageHub = orig; ctx.console = console; }
});
check('utilisateur : 5 rubriques de Mes paramètres', () => walkThrough(false));
// un configModel hub qui ne répond JAMAIS : les clics suivants rendent quand même ; au délai, la rubrique le dit (jamais d'attente sans fin)
const hubMuet = async () => {
  try {
    const realCall = ctx.call; ctx.call = (m, a) => (m === 'configModel' && a.kind === 'hub' ? new Promise(() => {}) : realCall(m, a));
    ctx.whoSpace = ADMIN; byId.strail = byId.stspaces = byId.stpg = byId.stfoot = byId.stpath = undefined; ctx.__t.ST.loadMs = 60;
    await openSettings('', 'backends'); await new Promise((r) => setTimeout(r, 20));
    const tab = (label) => { const t = byId.stspaces.children.find((x) => x.text().includes(label)); t.onclick(); };
    const go = (label) => { const r = byId.strail.children.find((x) => /\bri\b/.test(x.className || '') && x.text().trim() === label); r.onclick(); };
    tab('Administration'); go('Ce poste'); assert.ok(/Chargement/.test(byId.stpg.text()), 'attente non dite : ' + byId.stpg.text().slice(0, 80));
    go('Plateforme'); assert.ok(byId.stpg.text().includes('Plateforme'), 'Plateforme ne rend pas pendant que le hub charge');
    tab('Mes paramètres'); go('Pools'); assert.ok(byId.stpg.text().includes('Pools de machines'), 'Mes paramètres figé pendant le chargement du hub');
    tab('Administration'); go('Ce poste'); await new Promise((r) => setTimeout(r, 150));
    assert.ok(/impossible : pas de réponse/.test(byId.stpg.text()), 'pas de message de délai : ' + byId.stpg.text().slice(0, 120));
    tab('Mes paramètres'); go('Launcher'); assert.ok(byId.stpg.text().includes('Launcher'));
    ctx.call = realCall;
  } catch (e) { ko++; console.log('KO hub muet —', e.message); }
};
// vrai openSettings (admin) : documents chargés en asynchrone, puis navigation complète sans geler
const vraiOpenSettings = async () => {
  try {
    ctx.whoSpace = ADMIN; byId.strail = byId.stspaces = byId.stpg = byId.stfoot = byId.stpath = undefined;
    await openSettings('', 'backends'); await new Promise((r) => setTimeout(r, 50));
    const labelsOf = () => (byId.strail.children || []).filter((c) => /\bri\b/.test(c.className || '')).map((c) => c.text().trim());
    const go = (label) => { const r = (byId.strail.children || []).find((x) => /\bri\b/.test(x.className || '') && x.text().trim() === label); assert.ok(r, label + ' absente : ' + labelsOf()); r.onclick(); };
    const tab = (label) => { const t = byId.stspaces.children.find((x) => x.text().includes(label)); assert.ok(t, label); t.onclick(); };
    const seen = []; const sig = () => byId.stpg.text().slice(0, 60);
    tab('Administration'); await new Promise((r) => setTimeout(r, 20)); seen.push(sig());
    for (const l of ['Ce poste', 'Serveur de maquettes', 'Interface web', 'Plateforme']) { go(l); await new Promise((r) => setTimeout(r, 20)); seen.push(sig()); }
    tab('Mes paramètres'); await new Promise((r) => setTimeout(r, 20)); seen.push(sig());
    for (const l of ['Pools', 'Défauts', 'Launcher', 'Conteneurs', 'Backends']) { go(l); await new Promise((r) => setTimeout(r, 20)); seen.push(sig()); }
    assert.ok(new Set(seen).size >= 8, 'contenu figé : ' + JSON.stringify(seen));
  } catch (e) { ko++; console.log('KO vrai openSettings (admin) —', e.message, process.env.DBG ? e.stack : ''); }
};
(async () => { await vraiOpenSettings(); await hubMuet(); if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0); /* stPoll garde une minuterie de 30 s */ })();