// #344 (maquette M2 A) : zone « Supprimer le projet » — settings.js RÉEL sous node. (harnais de pj_tab343.js)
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
  addEventListener(ev, fn) { (this.h = this.h || {})[ev] = fn; } contains() { return false; } focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; } setAttribute() {}
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, effectBubble: () => null, isWebClient: () => true, canReveal: () => false,
  whoSpace: ADMIN, adminCaps: () => !!(ctx.whoSpace && ctx.whoSpace.administration), stRender() { ctx.renders = (ctx.renders || 0) + 1; }, stClose() { ctx.closed = true; }, whoUser: { login: 'admin@local' }, call: async () => ({}),
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { pjDelLoad, pjDelRun, pjLoad, pjDelLoad, pjDelRun, pjDelBox, pjDelState, pjDelNeedsAccept, pjDelOnState, ST, stSpaceOf, stRenderRail, stPageProjet, stPjPageOf, stSpacesShown, pjEnvChanges, pjFoot };', ctx);
const { pjDelLoad, pjDelRun, pjLoad, pjDelBox, pjDelState, pjDelNeedsAccept, pjDelOnState, ST, stSpaceOf, stRenderRail, stPageProjet, stPjPageOf, stSpacesShown, pjEnvChanges, pjFoot } = ctx.__t;
let ko = 0;
let chain = Promise.resolve(); const pend = [];
const check = (name, fn) => { chain = chain.then(async () => { try { await fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } }); pend.push(chain); }; // séquentiel : les essais asynchrones partagent ctx.call
ctx.fmtAge = () => 'il y a 2 h'; ctx.stRender = () => {}; ctx.stClose = () => { ctx.closed = true; }; ctx.flash = () => {};
const labels = (root, cls) => { const o = []; walk(root, (n) => { if (new RegExp('\\b' + cls + '\\b').test(n.className || '')) o.push(n.text().trim()); }); return o; };
ctx.envLock = () => ({ locked: false, why: '' }); ctx.pjRenderMerged = () => {}; ctx.ENV_LOCK_MSG = 'verrouillé';
const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
const base = () => ({ backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: '', mounts: '', vars: '' } } });
const setPj = () => { ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: base(), d: base(), merged: [] }; return ST.pj; };
ctx.envLock = () => ({ locked: false, why: '' }); ctx.pjRenderMerged = () => {}; ctx.ENV_LOCK_MSG = 'verrouillé';
const find = (root, id) => { let f = null; walk(root, (n) => { if (n.id === id) f = n; }); return f; };
const fire = (n, ev, props) => { Object.assign(n, props || {}); n.h[ev](); };
const gitDirty = { checked: true, dirtyCount: 2, untrackedCount: 0, dirty: ['M a'], unpushed: [{ branch: 'main', ahead: 1 }], noUpstream: [], stash: 0, remote: 'ok', fetchedAt: '2026-12-01T10:00:00Z' };
const gitClean = { checked: true, dirtyCount: 0, untrackedCount: 0, dirty: [], unpushed: [], noUpstream: [], stash: 0, remote: 'ok', fetchedAt: '2026-12-04T08:12:00Z' };
const mkInfo = (git, extra) => Object.assign({ state: 'stopped', session: false, remove: [{ key: 'object', label: 'Objet du projet' }, { key: 'dir', label: 'Le dossier du projet et ses fichiers', optional: true }], keep: [{ key: 'storage', label: 'PVC ou volume' }], git, token: 'tok' }, extra);
check('présente sur la page Exécution seulement, repliée, pour l\'admin et l\'utilisateur ; aucun texte propre à un rôle', () => {
  for (const admin of [true, false]) {
    const pj = setPj(); ctx.whoSpace = admin ? ADMIN : { admin: false, login: 'a', backends: [] }; ST.page = 'pj-exe';
    const p = new N('div'); stPageProjet(p); const x = p.text();
    assert.ok(find(p, 'pjf-delete') && find(p, 'pjf-del-toggle'), 'zone'); assert.ok(/Supprimer le projet/.test(x) && !/Supprimer le projet\s+Je confirme/.test(x));
    assert.ok(!find(p, 'pjf-del-go'), 'repliée : pas de bouton');
    ST.page = 'pj-env'; const q = new N('div'); stPageProjet(q); assert.ok(!find(q, 'pjf-delete'), 'pas sur Environnement');
    assert.strictEqual(pj.del && pj.del.open, undefined === pj.del ? undefined : false);
  }
  const a = (() => { ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; setPj(); const p = new N('div'); stPageProjet(p); return find(p, 'pjf-delete').text(); })();
  const u = (() => { ctx.whoSpace = { admin: false, login: 'a', backends: [] }; setPj(); const p = new N('div'); stPageProjet(p); return find(p, 'pjf-delete').text(); })();
  assert.strictEqual(a, u, 'même zone admin et utilisateur');
});
check('dépliée, propre : confirmation seule, dossier non coché par défaut', () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.info = mkInfo(gitClean);
  const p = new N('div'); stPageProjet(p); const x = p.text();
  assert.strictEqual(find(p, 'pjf-del-storage').checked, false); assert.ok(/Tout est commité et poussé/.test(x) && /vérifié par le compagnon/.test(x) && /dernier fetch : il y a 2 h/.test(x) && !/Lecture des fichiers/.test(x));
  assert.ok(!find(p, 'pjf-del-accept'), 'pas de case « malgré »'); assert.strictEqual(find(p, 'pjf-del-go').disabled, true);
  fire(find(p, 'pjf-del-confirm'), 'change', { checked: true }); assert.strictEqual(find(p, 'pjf-del-go').disabled, false);
});
check('non poussé : détail, case « malgré » ; nom exigé seulement si dossier supprimé', () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.info = mkInfo(gitDirty);
  const p = new N('div'); stPageProjet(p); const x = p.text(); const go = find(p, 'pjf-del-go');
  assert.ok(/Tout n'est pas poussé/.test(x) && /branche main : 1 commit/.test(x) && /M a/.test(x));
  const ck = (id, v) => fire(find(p, id), 'change', { checked: v });
  ck('pjf-del-confirm', true); assert.strictEqual(go.disabled, true, 'accept requis'); ck('pjf-del-accept', true); assert.strictEqual(go.disabled, false);
  ck('pjf-del-storage', true); assert.strictEqual(go.disabled, true, 'nom requis'); assert.notStrictEqual(find(p, 'pjf-del-namebox').style.display, 'none');
  const ni = find(p, 'pjf-del-name'); fire(ni, 'input', { value: 'x' }); assert.strictEqual(go.disabled, true); fire(ni, 'input', { value: 'proj' }); assert.strictEqual(go.disabled, false);
  assert.ok(/Le dossier du projet et ses fichiers/.test(find(p, 'pjf-del-lists').text()) && !/réutilisé/.test(find(p, 'pjf-del-lists').text()), 'dossier dans « Supprimé »');
  ck('pjf-del-storage', false); assert.ok(/réutilisé si tu recrées/.test(find(p, 'pjf-del-lists').text()), 'dossier dans « Conservé »');
});
check('vérification impossible : raison + « sans vérification » ; session : refus affiché, bouton grisé', () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.info = mkInfo({ checked: false, reason: 'git absent', remote: '' });
  let p = new N('div'); stPageProjet(p); assert.ok(/Vérification impossible/.test(p.text()) && /git absent/.test(p.text()) && /sans vérification/.test(p.text()));
  d.info = mkInfo(null, { session: true, token: '' }); d.confirm = true; p = new N('div'); stPageProjet(p);
  assert.ok(/Ferme le projet avant de le supprimer/.test(p.text()) && !/Tout est commité/.test(p.text()) && find(p, 'pjf-del-go').disabled === true);
});
check('projet propre mais sans remote : traité comme non poussé', () => { assert.ok(pjDelNeedsAccept(mkInfo(Object.assign({}, gitClean, { remote: 'none' })))); assert.ok(!pjDelNeedsAccept(mkInfo(gitClean))); });
check('état affiché : en marche / arrêté ; l\'état n\'est jamais déduit de la présence du pod (plus de « fichiers seulement », #373)', () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true;
  const txt = (st) => { d.info = mkInfo(gitClean, { state: st }); const p = new N('div'); stPageProjet(p); return p.text(); };
  assert.ok(/en marche/.test(txt('running')), 'running'); assert.ok(/arrêté/.test(txt('stopped')), 'stopped');
});
check('l\'état suit l\'arbre : running → arrêté sans nouvel appel (jeton gardé) ; session → relecture silencieuse ; pas de boucle', async () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.on = true; const d = pjDelState(pj); d.open = true; d.info = mkInfo(gitClean, { state: 'running' }); d.rowStopped = false;
  const calls = []; ctx.call = async (m) => { calls.push(m); return mkInfo(gitClean, { state: 'files' }); }; ctx.rowOf = () => ({ stopped: false });
  pjDelOnState(); assert.strictEqual(calls.length, 0, 'pas de changement : rien');
  ctx.rowOf = () => ({ stopped: true }); pjDelOnState(); assert.strictEqual(d.info.state, 'stopped'); assert.strictEqual(d.info.token, 'tok', 'jeton gardé'); assert.strictEqual(calls.length, 0, 'aucun appel');
  pjDelOnState(); assert.strictEqual(calls.length, 0, 'même état : aucun appel');
  ctx.rowOf = () => ({ stopped: false }); pjDelOnState(); assert.strictEqual(d.info.state, 'running'); assert.strictEqual(d.info.session, true);
  ctx.rowOf = () => ({ stopped: true }); pjDelOnState(); await new Promise((r) => setTimeout(r, 5)); // session levée : plus de jeton → relecture silencieuse
  assert.deepStrictEqual(calls, ['projectDeleteInfo']); assert.strictEqual(d.info.state, 'files'); assert.strictEqual(d.info.token, 'tok'); assert.strictEqual(d.loading, false);
  pjDelOnState(); assert.strictEqual(calls.length, 1, 'la lecture ne relance pas une lecture');
  delete ctx.rowOf; ST.on = false;
});
check('#361 : la zone Supprimer reste dépliée après une relecture des réglages (pjLoad), cases comprises', async () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.on = true; const d = pjDelState(pj); d.open = true; d.confirm = true; d.storage = true; d.info = mkInfo(gitClean);
  ctx.call = async () => ({ backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: [], layouts: [], env: {}, merged: [], open: false });
  await pjLoad(true); assert.ok(ST.pj !== pj, 'objet remplacé'); assert.strictEqual(ST.pj.del, d, 'même état de zone'); assert.ok(ST.pj.del.open && ST.pj.del.confirm && ST.pj.del.storage && ST.pj.del.info);
  await pjLoad(false); assert.strictEqual(ST.pj.del, d, 'relecture complète : conservé aussi');
  ST.project = 'd/cat/autre'; ctx.call = async () => ({ backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: [], layouts: [], env: {}, merged: [] }); await pjLoad(false); assert.ok(!ST.pj.del, 'autre projet : état de zone neuf'); ST.on = false;
});
check('#361 R1 : une relecture des réglages PENDANT l\'appel ne fige pas la zone — la réponse repeint, l\'état dépliée reste', async () => {
  ctx.whoSpace = ADMIN; ST.on = true; ST.page = 'pj-exe'; const pj0 = setPj(); const d = pjDelState(pj0); d.open = true;
  const settings = () => ({ backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: [], layouts: [], env: {}, merged: [], open: false });
  let release; let renders = 0; ctx.stRender = () => { renders++; };
  ctx.call = (m) => (m === 'projectSettings' ? Promise.resolve(settings()) : new Promise((res) => { release = () => res(mkInfo(gitClean, { state: 'stopped' })); }));
  const p = pjDelLoad(pj0); assert.strictEqual(d.loading, true, 'attente affichée');
  await pjLoad(true); assert.ok(ST.pj !== pj0 && ST.pj.del === d, 'ST.pj remplacé pendant l\'attente, zone conservée');
  const before = renders; release(); await p;
  assert.strictEqual(d.loading, false, 'plus figée'); assert.ok(d.info && d.info.token === 'tok', 'info reçue'); assert.ok(renders > before, 'repeint'); assert.strictEqual(ST.pj.del.open, true, 'toujours dépliée');
  // suppression : réponse après une relecture d'arbre
  d.confirm = true; d.accept = false; d.info = mkInfo(gitClean); const pj1 = ST.pj; let relRun;
  ctx.call = (m) => (m === 'projectSettings' ? Promise.resolve(settings()) : new Promise((res) => { relRun = () => res({ ok: false, msg: 'dossier non supprimé', steps: [{ name: 'verification', ok: true }] }); }));
  const q = pjDelRun(pj1, 'proj'); assert.strictEqual(d.busy, true); await pjLoad(true); assert.ok(ST.pj !== pj1);
  relRun(); await q; assert.strictEqual(d.busy, false, 'plus figée sur « Suppression en cours… »'); assert.strictEqual(d.res.ok, false); assert.strictEqual(ST.pj.del.open, true);
  // succès pendant une relecture : l\'onglet se ferme
  d.confirm = true; d.info = mkInfo(gitClean); ctx.closed = false; const pj2 = ST.pj; let okRun;
  ctx.call = (m) => (m === 'projectSettings' ? Promise.resolve(settings()) : new Promise((res) => { okRun = () => res({ ok: true, steps: [] }); }));
  const w = pjDelRun(pj2, 'proj'); await pjLoad(true); okRun(); await w; assert.ok(ctx.closed, 'succès : fenêtre fermée');
  ctx.stRender = () => {}; ctx.closed = false; ST.on = false;
});
check('chargement : message court (plus de « Lecture des fichiers »), aucun bouton ; échec : cause + Vérifier à nouveau', () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.loading = true;
  let p = new N('div'); stPageProjet(p); assert.ok(/Chargement…/.test(p.text()) && !/Lecture des fichiers/.test(p.text()) && !find(p, 'pjf-del-go'));
  d.loading = false; d.err = 'conteneur injoignable'; p = new N('div'); stPageProjet(p); assert.ok(/conteneur injoignable/.test(p.text()) && find(p, 'pjf-del-recheck'));
});
check('projectDelete : arguments du contrat ; succès ferme l\'onglet ; refus garde la zone et exige une nouvelle vérification', async () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.info = mkInfo(gitDirty); d.confirm = true; d.accept = true; d.storage = true; d.name = 'proj';
  const calls = []; ctx.call = async (m, a) => { calls.push([m, a]); return { ok: true, steps: [{ name: 'verification', ok: true }] }; };
  await ctx.pjDelRun(pj, 'proj');
  assert.strictEqual(JSON.stringify(calls), JSON.stringify([['projectDelete', { path: 'd/cat/proj', token: 'tok', deleteStorage: true, acceptUnverified: true, confirmName: 'proj' }]]));
  assert.ok(ctx.closed, 'onglet fermé');
  ctx.closed = false; d.info = mkInfo(gitDirty); ctx.call = async () => ({ ok: false, msg: 'l\'état du projet a changé : vérifie à nouveau' });
  await ctx.pjDelRun(pj, 'proj'); assert.ok(!ctx.closed && d.res.ok === false && d.info.token === '', 'jeton consommé');
  const p = new N('div'); stPageProjet(p); assert.ok(/l'état du projet a changé/.test(find(p, 'pjf-del-err').text()) && find(p, 'pjf-del-go').disabled === true);
});
// ── #373 (maquette M2 A écrans 2-3, v7.2.0) : compagnon indisponible / git absent = blocage complet ; étapes dans l'ordre ; plus de mode « fichiers » ──
const blockedBox = (msg, blockKind) => { const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.loading = false; d.info = { ok: false, code: 'invalid', msg, blockKind }; d.err = msg; const p = new N('div'); stPageProjet(p); return { pj, d, p }; };
check('#373 écran 2 : compagnon indisponible — bandeau, Voir le backend, Vérifier à nouveau, tout grisé, aucun « j\'accepte »', () => {
  const m = 'compagnon de fichiers du backend « d » : ne répond pas (image introuvable)';
  const { p } = blockedBox(m, 'companion'); const x = p.text();
  assert.ok(/Suppression indisponible : compagnon de fichiers du backend « d »/.test(x) && /Rien n'a été supprimé/.test(x), x);
  assert.ok(find(p, 'pjf-del-backend') && find(p, 'pjf-del-recheck'), 'boutons');
  assert.strictEqual(find(p, 'pjf-del-go').disabled, true); assert.ok(!find(p, 'pjf-del-accept') && !find(p, 'pjf-del-confirm') && !find(p, 'pjf-del-namebox'), 'aucun contrôle actif');
  const ak = find(p, 'pjf-del-accept-off'), nm = find(p, 'pjf-del-name-off'); assert.ok(ak && ak.disabled === true && /j'accepte de perdre/.test(find(p, 'pjf-del-dim').text()), 'j\'accepte visible mais grisé (maquette écran 2)');
  assert.ok(nm && /Nom du projet/.test(nm.text()) && nm.children[1].disabled === true && nm.children[1].value === 'proj', 'nom visible mais grisé');
  assert.strictEqual(find(p, 'pjf-del-dim').style.opacity, '.45'); assert.ok(/StatefulSet/.test(x) && /\.claude/.test(x), 'listes de la maquette');
});
check('#373 écran 3 : git absent — même blocage, cause nommée', () => {
  const { p } = blockedBox('compagnon de fichiers du backend « d » : git absent du compagnon (dépôts de paquets injoignables)', 'git');
  assert.ok(/git absent du compagnon/.test(p.text()) && find(p, 'pjf-del-go').disabled === true && !find(p, 'pjf-del-accept') && !find(p, 'pjf-del-accept-off') && !find(p, 'pjf-del-name-off'), 'écran 3 : ni accepte ni nom');
});
check('#373 : une autre erreur de lecture garde « Vérification impossible » (sans bandeau compagnon)', () => {
  const { p } = blockedBox('projet introuvable'); assert.ok(/Vérification impossible : projet introuvable/.test(p.text()) && !find(p, 'pjf-del-blocked'));
  const q = blockedBox('compagnon de fichiers : texte sans blockKind').p; assert.ok(!find(q, 'pjf-del-blocked'), 'le texte ne décide plus : seul blockKind');
});
check('#373 : « Voir le backend » (zone Supprimer) présélectionne le backend du projet par nom exact, flux réel d\'openSettings', async () => {
  const pj = setPj(); pj.data = Object.assign({}, r, { backend: 'nouveau-2' }); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.loading = false; d.info = { ok: false, code: 'invalid', msg: 'compagnon de fichiers du backend « nouveau-2 » : absent', blockKind: 'companion' }; d.err = d.info.msg;
  const p = new N('div'); stPageProjet(p);
  const model = { backends: [{ name: 'nouveau', type: 'docker' }, { name: 'nouveau-2', type: 'k8s' }], pools: [], images: [], defaults: {} };
  ctx.call = async (m) => (m === 'configModel' ? { model, path: '', mtime: '', exists: true, problems: [] } : {}); ctx.stRenderPage = () => {}; ST.sel.backend = 0;
  find(p, 'pjf-del-backend').onclick(); await new Promise((res) => setTimeout(res, 30));
  assert.strictEqual(ST.page, 'backends'); assert.strictEqual(ST.sel.backend, 1, 'nouveau-2'); ctx.call = async () => ({}); ctx.stRenderPage = undefined; ST.on = false; clearTimeout(ST.timer); // le vrai openSettings arme stPoll (setTimeout) : sans cela node ne se termine pas
});
check('#373 : échec du dossier — étapes dans l\'ordre vérification, objet, dossier ; projet relançable', async () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.info = mkInfo(gitClean); d.confirm = true;
  ctx.call = async () => ({ ok: false, msg: 'dossier non supprimé : l\'objet est supprimé : relance la suppression', steps: [{ name: 'verification', ok: true }, { name: 'objet', ok: true }, { name: 'dossier', ok: false, detail: 'refusé' }] });
  await ctx.pjDelRun(pj, 'proj'); const p = new N('div'); stPageProjet(p); const st = find(p, 'pjf-del-steps'); assert.ok(st, 'étapes');
  assert.ok(/✓ vérification[\s\S]*✓ objet[\s\S]*✗ dossier : refusé/.test(st.text()), st.text()); assert.ok(/relance la suppression/.test(find(p, 'pjf-del-err').text()));
  assert.ok(!/dossier vidé|conservé, vide/.test(p.text()), 'plus de « dossier vidé, conservé »');
});
check('#373 : plus d\'état « fichiers seulement » dans la zone', () => {
  const pj = setPj(); ctx.whoSpace = ADMIN; ST.page = 'pj-exe'; const d = pjDelState(pj); d.open = true; d.info = mkInfo(gitClean, { state: 'files' });
  const p = new N('div'); stPageProjet(p); assert.ok(!/fichiers seulement/.test(p.text()));
});
Promise.all(pend).then(() => { if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0); }); // le vrai openSettings arme des minuteurs de sondage : sortie explicite
