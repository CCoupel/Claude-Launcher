// #285 (C8, maquette M1 A) : onglets d'espace et rail de la fenêtre de réglages par rôle ; Launcher scindé (communs / Plateforme). settings.js RÉEL sous node.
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
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, ST_RAIL, stSpaceOf, stRenderRail, stRenderSpaces, stUserPageAllowed, stPageConf, stUserEntry, DOCS, docLoad, docSave };', ctx);
const { ST, stSpaceOf, stRenderRail, stUserPageAllowed, stPageConf, docLoad, docSave } = ctx.__t;
let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
const find = (n, f, out = []) => { walk(n, (x) => { if (f(x)) out.push(x); }); return out; };
const labels = (root, cls) => find(root, (n) => new RegExp('\\b' + cls + '\\b').test(n.className || '')).map((n) => n.text().trim());
const draw = (admin, page, project) => {
  ctx.whoSpace = admin ? ADMIN : { admin: false, login: 'alice', backends: [] }; ST.project = project || ''; ST.page = page; ST.space = stSpaceOf(page);
  const rail = new N('div'), tabs = new N('div'); byId.strail = rail; byId.stspaces = tabs; byId.stpath = new N('span'); stRenderRail();
  return { tabs: labels(tabs, 'stsp'), rail: labels(rail, 'ri'), groups: labels(rail, 'rg') };
};
check('utilisateur : un seul espace « Mes paramètres », Pools ouvert, pas d\'Administration', () => {
  const r = draw(false, 'pools', 'cat/p');
  assert.strictEqual(JSON.stringify(r.tabs), JSON.stringify(['👤 Mes paramètres', '📁 p'])); // #343 : l'espace 📁 apparaît avec un projet sélectionné
  assert.strictEqual(JSON.stringify(r.rail), JSON.stringify(['Backends', 'Pools', 'Défauts', 'Launcher', 'Conteneurs']));
  for (const p of ['plateforme', 'poste', 'maquettes', 'web']) assert.strictEqual(stUserPageAllowed(p, 'cat/p'), false, p);
});
check('utilisateur : page d\'administration demandée -> Mes paramètres', () => { assert.strictEqual(ctx.__t.stUserEntry('', 'poste', 'backends').page, 'backends'); });
check('admin : deux espaces ; Mes paramètres = mêmes pages que l\'utilisateur', () => {
  const r = draw(true, 'launcher', '');
  assert.strictEqual(JSON.stringify(r.tabs), JSON.stringify(['👤 Mes paramètres', '🛡 Administration']));
  assert.strictEqual(JSON.stringify(r.rail), JSON.stringify(['Backends', 'Pools', 'Défauts', 'Launcher', 'Conteneurs']));
});
check('admin : espace Administration = Plateforme, Ce poste, Serveur de maquettes, Interface web', () => {
  const r = draw(true, 'poste', '');
  assert.strictEqual(JSON.stringify(r.rail), JSON.stringify(['Plateforme', 'Ce poste', 'Serveur de maquettes', 'Interface web']));
  assert.ok(labels(new N('x'), 'x').length === 0);
});
check('page → espace', () => { assert.strictEqual(stSpaceOf('plateforme'), 'admin'); assert.strictEqual(stSpaceOf('launcher'), 'me'); assert.strictEqual(stSpaceOf('pools'), 'me'); });
// Launcher scindé : clés communes / Plateforme (admin), mêmes valeurs
const mk = (key, label, group) => ({ key, label, group, type: 'bool', editable: true, set: false, value: '', default: '', help: '' });
const model = { groups: [{ id: 'layout', label: 'Mise en page' }, { id: 'projets', label: 'Projets' }, { id: 'github', label: 'GitHub' }], unrecognized: [],
  settings: [mk('CLAUDE_DISABLE_MOUSE', 'Souris', 'layout'), mk('GITHUB_DIR', 'Dossier des projets', 'projets'), mk('GITHUB_TOKEN', 'Jeton GitHub (admin)', 'github')] };
const confText = (page) => { ctx.whoSpace = ADMIN; ST.page = page; const dc = () => ({ loading: false, model, exists: true, d: { v: {}, reset: {}, token: '', tokenDel: false }, o: { v: {} } }); ST.docs = { conf: dc(), plat: dc() }; const p = new N('div'); stPageConf(p); return p.text(); };
check('Launcher admin : clés communes seulement, pas de boîte GitHub utilisateur', () => { const t = confText('launcher'); assert.ok(/Souris/.test(t) && !/Dossier des projets/.test(t) && !/Jeton GitHub \(admin\)/.test(t) && !/Source du jeton/.test(t), t.slice(0, 300)); });
check('Plateforme admin : clés réservées seulement', () => { const t = confText('plateforme'); assert.ok(/Dossier des projets/.test(t) && /Jeton GitHub \(admin\)/.test(t) && !/Souris/.test(t), t.slice(0, 300)); });
// #450 : la page personnelle « Launcher » (et « Conteneurs ») envoie `space:"me"` : l'admin est servi par l'instance de son identité ; la page « Plateforme » n'envoie
// pas `space` (config.conf de la plateforme). Contrat desktop-dispatch, section « v8.4.0 — réglages personnels d'un compte admin ».
(async () => {
  const calls = [];
  ctx.call = async (m, a) => { calls.push({ m, a }); if (m === 'configModel') return { model, path: '', mtime: 'm', exists: true, problems: [] }; return { ok: true }; };
  ST.on = true; ST.page = 'backends'; ST.docs = {};
  for (const id of ['conf', 'plat', 'env']) { try { await docLoad(id); } catch (e) { /* le rendu n'est pas simulé */ } }
  const model1 = (kind, i) => calls.filter((c) => c.m === 'configModel' && c.a.kind === kind)[i];
  check('configModel : page Launcher envoie space:me', () => { const c = calls.find((x) => x.m === 'configModel' && x.a.kind === 'config.conf' && x.a.space); assert.ok(c && c.a.space === 'me', JSON.stringify(calls.map((x) => x.a))); });
  check('configModel : page Plateforme n\'envoie pas space', () => { const c = calls.filter((x) => x.m === 'configModel' && x.a.kind === 'config.conf'); assert.strictEqual(c.length, 2); assert.strictEqual(c.filter((x) => 'space' in x.a).length, 1, JSON.stringify(c.map((x) => x.a))); });
  check('configModel : page Conteneurs envoie space:me', () => { const c = calls.find((x) => x.m === 'configModel' && x.a.kind === 'env.yaml'); assert.ok(c && c.a.space === 'me'); });
  calls.length = 0;
  for (const id of ['conf', 'plat']) { ST.docs[id] = { loading: false, model, mtime: 'm', exists: true, d: { v: { CLAUDE_DISABLE_MOUSE: true }, reset: {}, token: '', tokenDel: false }, o: { v: { CLAUDE_DISABLE_MOUSE: false } } }; try { await docSave(id); } catch (e) { /* rendu non simulé */ } }
  check('configApply : Launcher space:me, Plateforme sans space', () => {
    const c = calls.filter((x) => x.m === 'configApply'); assert.strictEqual(c.length, 2, JSON.stringify(c));
    assert.strictEqual(c[0].a.space, 'me'); assert.ok(!('space' in c[1].a), JSON.stringify(c[1].a));
  });
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();

