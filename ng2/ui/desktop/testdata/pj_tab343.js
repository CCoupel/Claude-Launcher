// #343 (maquette M1 A) : onglet « 📁 Projet » — espace, rail (Affichage · Exécution · Environnement), ancres, Backend préféré retiré, YAML dans la boîte. settings.js RÉEL sous node.
// Usage : node pj_tab343.js settings.js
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
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stSpaceOf, stRenderRail, stPageProjet, stPjPageOf, stSpacesShown, pjEnvChanges, pjFoot };', ctx);
const { ST, stSpaceOf, stRenderRail, stPageProjet, stPjPageOf, stSpacesShown, pjEnvChanges, pjFoot } = ctx.__t;
let ko = 0;
const sleep = (ms) => new Promise((res) => setTimeout(res, ms));
let chain = Promise.resolve(); const pend = [];
// séquentiel ET asynchrone : un check peut retourner une promesse (elle est ATTENDUE avant la sortie) ; l'ordre d'exécution reste celui du fichier
const check = (name, fn) => { chain = chain.then(async () => { try { await fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } }); pend.push(chain); };
const labels = (root, cls) => { const o = []; walk(root, (n) => { if (new RegExp('\\b' + cls + '\\b').test(n.className || '')) o.push(n.text().trim()); }); return o; };
ctx.envLock = () => ({ locked: false, why: '' }); ctx.pjRenderMerged = () => {}; ctx.ENV_LOCK_MSG = 'verrouillé';
const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
const base = () => ({ backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: 'poste-b', note: '', txt: { packages: '', mounts: '', vars: '' } } });
const setPj = () => { ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: base(), d: base(), merged: [] }; };
const page = (pg, admin) => { ctx.whoSpace = admin ? ADMIN : { admin: false, login: 'alice', backends: [] }; ST.page = pg; const p = new N('div'); stPageProjet(p); return p; };
check('espace 📁 seulement avec un projet sélectionné (admin et utilisateur)', () => {
  for (const admin of [true, false]) {
    ctx.whoSpace = admin ? ADMIN : { admin: false, login: 'alice', backends: [] };
    ST.project = ''; assert.ok(!stSpacesShown().some(([k]) => k === 'projet'), 'sans projet');
    ST.project = 'd/cat/proj'; assert.ok(stSpacesShown().some(([k, l]) => k === 'projet' && l === '📁 proj'), 'avec projet');
  }
});
check('rail du projet : Affichage · Exécution · Environnement ; « PROJET SÉLECTIONNÉ » retiré de Mes paramètres', () => {
  ctx.whoSpace = ADMIN; ST.project = 'd/cat/proj'; ST.page = 'pj-exe'; ST.space = stSpaceOf('pj-exe'); assert.strictEqual(ST.space, 'projet');
  const rail = new N('div'); byId.strail = rail; byId.stspaces = new N('div'); byId.stpath = new N('span'); stRenderRail();
  assert.strictEqual(JSON.stringify(labels(rail, 'ri')), JSON.stringify(['Affichage', 'Exécution', 'Environnement']));
  ST.page = 'launcher'; ST.space = 'me'; const rm = new N('div'); byId.strail = rm; stRenderRail();
  assert.ok(!labels(rm, 'rg').some((g) => /PROJET/.test(g)), 'rubrique retirée');
});
check('ancres pjf-* : la page du rail qui porte le champ', () => {
  const m = { 'pjf-env': 'pj-env', 'pjf-trustreview': 'pj-env', 'pjf-backend': 'pj-exe', 'pjf-image': 'pj-exe', 'pjf-color': 'pj-aff', 'pjf-layout': 'pj-aff', '': 'pj-aff', 'pjopt-json': 'pj-exe' };
  for (const k of Object.keys(m)) assert.strictEqual(stPjPageOf(k), m[k], k);
  setPj();
  const has = (pg, id) => { let f = false; walk(page(pg, true), (n) => { if (n.id === id) f = true; }); return f; };
  for (const [pg, id] of [['pj-aff', 'pjf-color'], ['pj-aff', 'pjf-layout'], ['pj-exe', 'pjf-backend'], ['pj-exe', 'pjf-image'], ['pj-env', 'pjf-env']]) assert.ok(has(pg, id), pg + ' ' + id);
  assert.ok(!has('pj-aff', 'pjf-env') && !has('pj-env', 'pjf-color'), 'une page à la fois');
});
check('Backend préféré retiré ; la clé prefer est conservée à l\'enregistrement', () => {
  setPj();
  assert.ok(!/Backend préféré/.test(page('pj-exe', true).text()));
  ST.pj.d.env.txt.packages = 'vim';
  const ch = pjEnvChanges(); assert.ok(!ch.some((c) => c.at[0] === 'prefer'), JSON.stringify(ch)); assert.ok(ch.some((c) => c.at[0] === 'packages'));
});
check('« Éditer en YAML » : capacité admin — dans la boîte Environnement pour l\'admin (web et natif), jamais pour l\'utilisateur ni dans le pied', () => {
  setPj();
  const btn = (p) => { let f = null; walk(p, (n) => { if (n.id === 'pjf-yaml') f = n; }); return f; };
  assert.ok(btn(page('pj-env', true)), 'admin'); assert.ok(!btn(page('pj-env', false)), 'utilisateur');
  const foot = new N('div'); ctx.whoSpace = ADMIN; pjFoot(foot); assert.ok(!/Éditer env\.yaml en YAML/.test(foot.text()), 'pied');
});
check('#pjf-backend : lecture seule pour l\'admin ET l\'utilisateur, ouvert ou fermé ; aide « Un projet garde son backend »', () => {
  for (const open of [false, true]) {
    r.open = open; setPj();
    for (const admin of [true, false]) {
      const p = page('pj-exe', admin); const be = byId['pjf-backend'];
      assert.ok(be && be.disabled === true, (admin ? 'admin' : 'utilisateur') + ' : select grisé'); assert.strictEqual(be.value, 'd', 'affiche le backend du projet');
      const x = p.text(); assert.ok(/Un projet garde son backend\. Pour en changer, créez un nouveau projet puis supprimez l'ancien\./.test(x), 'aide');
      assert.ok(!/modifiable projet fermé|prochain démarrage/.test(x), 'anciennes formulations retirées');
    }
  }
  r.open = false;
});
// ── v7.2.0 (contrat user-backends.md §6, QA Chrome 7.2.0.4) : env.yaml illisible (compagnon indisponible) ≠ « absent » : formulaire verrouillé, cause nommée, lien vers la fiche du backend ──
check('env illisible : formulaire verrouillé, cause affichée, jamais « absent », lien « Voir le backend » actif', async () => {
  const realLock = ctx.envLock; ctx.envLock = (row, kind, src) => { const s2 = src || {}, srv = s2.envLocked === true; return { locked: kind === 'project-env' && (srv || !!(row && row.open)), why: (srv && s2.envLockReason) || 'Fermez le projet pour modifier son environnement' }; }; // copie de app.js envLock (le harnais le neutralise)
  const save = { envLocked: r.envLocked, envLockReason: r.envLockReason, envUnreadable: r.envUnreadable, envBackend: r.envBackend, envExists: r.envExists };
  Object.assign(r, { envLocked: true, envLockReason: 'compagnon de fichiers du backend « d » : arrêté', envUnreadable: true, envBackend: 'd', envExists: false });
  try {
    setPj(); const p = page('pj-env', false); const x = p.text();
    assert.ok(/🔒 compagnon de fichiers du backend « d » : arrêté \(lecture seule\)/.test(x), x);
    assert.ok(!/absent : créé à l'enregistrement/.test(x), 'jamais « absent »');
    assert.ok(byId['pjf-env-lock'], 'bandeau de verrouillage (le grisage des champs passe par querySelectorAll, absent du harnais ; testé en Chrome)');
    const see = byId['pjf-env-backend']; assert.ok(see && see.disabled === false, 'lien actif');
    // flux RÉEL d'openSettings (le modèle n'est lu qu'APRÈS son retour) : deux backends « nouveau » et « nouveau-2 » → le bon est présélectionné (QA Chrome 7.2.0.5)
    const model = { backends: [{ name: 'nouveau', type: 'docker' }, { name: 'nouveau-2', type: 'k8s' }], pools: [], images: [], defaults: {} };
    ctx.call = async (m) => (m === 'configModel' ? { model, path: '', mtime: '', exists: true, problems: [] } : {}); ctx.stRenderPage = () => {}; ST.sel.backend = 0;
    r.envBackend = 'nouveau-2'; setPj(); const p2 = page('pj-env', false); const see2 = byId['pjf-env-backend']; assert.ok(see2, 'lien');
    see2.onclick(); await sleep(30);
    assert.strictEqual(ST.sel.backend, 1, 'nouveau-2 présélectionné (pas le premier, ni « nouveau » par préfixe)'); assert.strictEqual(ST.wantBackend || '', '', 'consommé');
    ST.on = false; clearTimeout(ST.timer);
  } finally { Object.assign(r, save); ctx.envLock = realLock; ctx.call = async () => ({}); }
});
check('« Voir le backend » : fenêtre fermée avant la fin du chargement → la demande n\'est pas reportée sur l\'ouverture suivante', async () => {
  const model = { backends: [{ name: 'nouveau', type: 'docker' }, { name: 'nouveau-2', type: 'k8s' }], pools: [], images: [], defaults: {} };
  ctx.whoSpace = { admin: false, login: 'alice', backends: [] }; ctx.stRenderPage = () => {};
  ctx.call = async (m) => { if (m === 'configModel') { await sleep(25); return { model, path: '', mtime: '', exists: true, problems: [] }; } return {}; };
  ST.sel.backend = 0; await ctx.pjSeeBackend('nouveau-2'); ST.on = false; // fermeture (stClose) avant la fin de stLoad
  await sleep(60); assert.strictEqual(ST.sel.backend, 0, 'la 1re ouverture, fermée, ne sélectionne rien'); assert.strictEqual(ST.wantBackend || '', '', 'demande vidée dès l\'ouverture');
  ctx.call = async (m) => (m === 'configModel' ? { model, path: '', mtime: '', exists: true, problems: [] } : {});
  await ctx.openSettings('', 'backends'); await sleep(40);
  assert.strictEqual(ST.sel.backend, 0, 'ouverture normale : aucune présélection héritée'); ST.on = false; clearTimeout(ST.timer); ctx.call = async () => ({});
});
check('env absent sur preuve (lisible) : mention « absent » conservée, pas de lien backend', () => {
  r.envExists = false; r.envUnreadable = false; r.envLocked = false; setPj(); byId['pjf-env-backend'] = undefined;
  const p = page('pj-env', false); assert.ok(/absent : créé à l'enregistrement/.test(p.text()) && !byId['pjf-env-backend']); r.envExists = true;
});
Promise.all(pend).then(() => { if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0); }); // sortie explicite : le vrai openSettings (tests « Voir le backend ») arme des minuteurs de sondage
