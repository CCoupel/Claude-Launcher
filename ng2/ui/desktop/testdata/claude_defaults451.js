// #451 (C8, maquette M1 A) : onglets d'espace et rail de la fenêtre de réglages par rôle ; Launcher scindé (communs / Plateforme). settings.js RÉEL sous node.
// Usage : node settings_spaces285.js settings.js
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
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, effectBubble: () => null, isWebClient: () => true, canReveal: () => false,
  whoSpace: ADMIN, adminCaps: () => !!(ctx.whoSpace && ctx.whoSpace.administration), whoUser: { login: 'admin@local' }, call: async () => ({}),
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stPageConf, stClaudeDefaultsBox, DOCS, docSave };', ctx);
const { ST, stPageConf, stClaudeDefaultsBox, docSave } = ctx.__t;

let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
// #451 (décision CDP, option A) : la page « Défauts » porte aussi « Modèle et effort par défaut » du COMPTE, sur le MÊME document que Launcher (ST.docs.conf).
// Usage : node claude_defaults451.js settings.js
const find2 = (n, f, out = []) => { walk(n, (x) => { if (f(x)) out.push(x); }); return out; };
const enm = (key, label, opts) => ({ key, label, group: 'claude', type: 'enum', options: opts, editable: true, set: false, value: '', default: '', help: '' });
const model = { groups: [{ id: 'claude', label: 'Claude Code' }], unrecognized: [], settings: [enm('CLAUDE_MODEL', 'Modèle de claude par défaut', ['', 'opus', 'sonnet']), enm('CLAUDE_EFFORT', 'Effort de claude par défaut', ['', 'low', 'high'])] };
const mkDoc = () => ({ loading: false, model, exists: true, mtime: 'm', d: { v: { CLAUDE_MODEL: '', CLAUDE_EFFORT: '' }, reset: {}, token: '', tokenDel: false }, o: { v: { CLAUDE_MODEL: '', CLAUDE_EFFORT: '' } } });
check('Défauts : boîte « Modèle et effort par défaut » avec les deux listes, « Défaut de Claude Code » en tête', () => {
  ctx.whoSpace = ADMIN; ST.docs = { conf: mkDoc(), plat: mkDoc() };
  const b = stClaudeDefaultsBox(); assert.ok(b, 'boîte absente');
  const t = b.text(); assert.ok(/Modèle et effort par défaut/.test(t) && /Modèle/.test(t) && /Effort/.test(t), t);
  assert.ok((t.match(/Défaut de Claude Code/g) || []).length >= 2, t);
});
check('Défauts : même état que Launcher (ST.docs.conf) — une valeur posée ici est lue par stPageConf', () => {
  ctx.whoSpace = ADMIN; ST.docs = { conf: mkDoc(), plat: mkDoc() }; ST.page = 'launcher';
  ST.docs.conf.d.v.CLAUDE_MODEL = 'opus';
  const b = stClaudeDefaultsBox(); const sel = find2(b, (n) => n.tag === 'select')[0];
  assert.ok(sel && sel.value === 'opus', 'la liste ne reflète pas la valeur du document : ' + (sel && sel.value));
  const p = new N('div'); stPageConf(p); const s2 = find2(p, (n) => n.tag === 'select').find((n) => (n.children || []).some((o) => o.value === 'sonnet'));
  assert.ok(s2 && s2.value === 'opus', 'Launcher ne lit pas la même valeur');
});
check('Défauts : enregistrement désactivé sans changement, activé après un changement du document conf', () => {
  ctx.whoSpace = ADMIN; ST.docs = { conf: mkDoc(), plat: mkDoc() };
  let b = stClaudeDefaultsBox(); let sv = find2(b, (n) => n.id === 'stclaudedef-save')[0]; assert.ok(sv && sv.disabled === true);
  ST.docs.conf.d.v.CLAUDE_EFFORT = 'high'; b = stClaudeDefaultsBox(); sv = find2(b, (n) => n.id === 'stclaudedef-save')[0]; assert.strictEqual(sv.disabled, false);
});
check('Défauts : modèle absent du serveur (ancien) → pas de boîte ; chargement → message', () => {
  ctx.whoSpace = ADMIN; const d = mkDoc(); d.model = { groups: [], settings: [] }; ST.docs = { conf: d, plat: mkDoc() }; assert.strictEqual(stClaudeDefaultsBox(), null);
  ST.docs = { conf: { loading: true }, plat: mkDoc() }; assert.ok(/Chargement/.test(stClaudeDefaultsBox().text()));
});
check('stPageDefaults appelle la boîte', () => { const src = fs.readFileSync(process.argv[2], 'utf8'); const at = src.indexOf('function stPageDefaults('); assert.ok(at >= 0 && src.slice(at, at + 3000).includes('stClaudeDefaultsBox()'), 'boîte non branchée sur la page Défauts'); });
// échecs d'enregistrement visibles dans la boîte : docSave doit REDESSINER la page (stRender), pas seulement le pied (stRenderFoot) — la page Défauts n'a pas docFoot.
// Chemin réel : docSave → stRender (espionné) ; l'état est lu ensuite dans le résultat du rendu de la boîte, sans rappel manuel avant le rendu.
const dirty = () => { const d = mkDoc(); d.d.v.CLAUDE_MODEL = 'opus'; return d; };
const saveWith = async (impl) => {
  ctx.whoSpace = ADMIN; ST.docs = { conf: dirty(), plat: mkDoc() }; ST.page = 'defauts';
  const old = { call: ctx.call, stRender: ctx.stRender, stRenderFoot: ctx.stRenderFoot }; let page = null, foot = 0, shown = '';
  ctx.call = impl; ctx.stRenderFoot = () => { foot++; };
  ctx.stRender = () => { page = (page || 0) + 1; shown = stClaudeDefaultsBox().text(); }; // le rendu de la page Défauts redessine la boîte
  try { await docSave('conf'); } finally { Object.assign(ctx, old); }
  return { redrawn: page, foot, shown };
};
(async () => {
  const net = await saveWith(async () => { throw new Error('réseau coupé'); });
  check('erreur réseau : page redessinée, message visible', () => assert.ok(net.redrawn === 1 && /enregistrement impossible/.test(net.shown) && /réseau coupé/.test(net.shown), JSON.stringify(net)));
  const refus = await saveWith(async () => ({ ok: false, msg: 'refusé : compte limité' }));
  check('refus du serveur : page redessinée, message visible', () => assert.ok(refus.redrawn === 1 && /refusé : compte limité/.test(refus.shown), JSON.stringify(refus)));
  const conf = await saveWith(async () => ({ conflict: true, mtime: 'm2' }));
  check('conflit de version : page redessinée (stRender, pas seulement le pied), « Recharger » et « Écraser » proposés', () => assert.ok(conf.redrawn === 1 && /a changé sur le disque/.test(conf.shown) && /Recharger/.test(conf.shown) && /Écraser/.test(conf.shown), JSON.stringify(conf)));
  const inv = await saveWith(async () => ({ invalid: true, problems: [{ severity: 'error', message: 'valeur hors liste' }] }));
  check('refus de validation : page redessinée, problèmes listés', () => assert.ok(inv.redrawn === 1 && /valeur hors liste/.test(inv.shown), JSON.stringify(inv)));
  check('conf modifié : le pied de la page Défauts le dit', () => { const src = fs.readFileSync(process.argv[2], 'utf8'); assert.ok(/ST\.page === 'defauts' && docChanges\('conf'\)\.length/.test(src)); });
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
