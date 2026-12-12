// LOT-3.3 cycle 2 C4 (#281), mis à jour cycle 3 C9 (#285) — l'espace de l'utilisateur voit la configuration de l'admin FILTRÉE (contracts/user-backends.md §7 bis) : le rail et les
// pages suivent le filtre. Exécute le settings.js RÉEL. ROUGE ATTENDU tant que C3 n'est pas livré. Complète (sans le remplacer) user_github.js :
// la boîte GitHub reste rendue sur la page Launcher, parmi les rubriques ouvertes.
// Usage : node user_conf_filter281.js settings.js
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
  r1Gate: (x) => x, r1Admin: () => false, r1Denied: () => false, R1_TIP: '', flash() {}, openModal() {}, closeModal() {},
  whoSpace: { admin: false, login: 'alice', backends: [] }, adminCaps: () => !!(ctx.whoSpace && ctx.whoSpace.administration),
  call: async () => ({}),
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stUserPageAllowed, ST_RAIL, stRenderRail, stSpaceOf: typeof stSpaceOf === "function" ? stSpaceOf : null };', ctx);
const { ST, stUserPageAllowed, ST_RAIL } = ctx.__t;
let ko = 0;
const check = async (name, fn) => { try { await fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
(async () => {
  // rubriques ouvertes : Backends, Défauts, Launcher (mise en page, Claude Code, GitHub, Teams et panes, Consommation, Conteneurs, Reprise), Conteneurs, Projet
  for (const p of ['backends', 'pools', 'defauts', 'launcher', 'conteneurs']) { // #285 : Pools ouvert à l'utilisateur (page de SON espace)
    await check('page « ' + p + ' » ouverte à l\'utilisateur', () => assert.strictEqual(stUserPageAllowed(p, ''), true, p));
  }
  await check('page « projet » ouverte avec un projet sélectionné', () => assert.strictEqual(stUserPageAllowed('projet', 'cat/p'), true));
  await check('page « projet » sans projet : fermée', () => assert.strictEqual(stUserPageAllowed('projet', ''), false));
  // omises / fermées : Pools, Poste, Maquettes, Web (la rubrique Projets de config.conf et Couleurs n'ont pas de page : absentes du modèle serveur)
  for (const p of ['plateforme', 'poste', 'maquettes', 'web']) { // #285 : espace « Administration » (admin seul)
    await check('page « ' + p + ' » fermée à l\'utilisateur', () => assert.strictEqual(stUserPageAllowed(p, 'cat/p'), false, p));
  }
  await check('rail : l\'utilisateur voit Backends, Pools, Défauts, Launcher et Conteneurs, rien d\'autre', () => {
    ctx.whoSpace.admin = false; ST.project = 'cat/p'; ST.page = 'launcher';
    const rail = new N('div'); byId.strail = rail; ctx.__t.stRenderRail();
    const labels = []; walk(rail, (n) => { if (/\bri\b/.test(n.className)) labels.push(n.text().trim()); });
    assert.strictEqual(JSON.stringify(labels.slice().sort()), JSON.stringify(['Backends', 'Conteneurs', 'Défauts', 'Launcher', 'Pools'].sort()), JSON.stringify(labels));
  });
  await check('admin : « Mes paramètres » = mêmes pages que l\'utilisateur ; « Administration » = Plateforme, Ce poste, Serveur de maquettes, Interface web', () => {
    const labelsOf = (page) => { ctx.whoSpace = ADMIN; ST.project = ''; ST.page = page; ST.space = ctx.__t.stSpaceOf ? ctx.__t.stSpaceOf(page) : ST.space;
      const rail = new N('div'); byId.strail = rail; byId.stspaces = new N('div'); byId.stpath = new N('span'); ctx.__t.stRenderRail();
      const l = []; walk(rail, (n) => { if (/\bri\b/.test(n.className)) l.push(n.text().trim()); }); return l; };
    assert.strictEqual(JSON.stringify(labelsOf('launcher')), JSON.stringify(['Backends', 'Pools', 'Défauts', 'Launcher', 'Conteneurs']));
    assert.strictEqual(JSON.stringify(labelsOf('poste')), JSON.stringify(['Plateforme', 'Ce poste', 'Serveur de maquettes', 'Interface web']));
    ctx.whoSpace = { admin: false, login: 'alice', backends: [] };
  });
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
