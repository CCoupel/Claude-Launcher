// Non-régression (#275, GATE LOT-3.2) : l'utilisateur crée un backend k8s EN UNE FOIS — namespace, PVC ET kubeconfig collé dans la même fiche,
// un seul envoi `userBackendAdd` — sans enregistrement préalable ; et le type d'un backend ENREGISTRÉ ne change pas (impasse « enregistrer
// d'abord / déposer d'abord »). Exécute le settings.js RÉEL. Usage : node user_k8s_draft.js settings.js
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
const calls = [];
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, r1Admin: () => false, r1Denied: () => false, R1_TIP: '', flash() {}, openModal() {}, closeModal() {},
  whoSpace: { admin: false, login: 'alice', backends: [] }, adminCaps: () => !!(ctx.whoSpace && ctx.whoSpace.administration),
  call: async (m, a) => {
    calls.push([m, a]);
    if (m === 'userBackendAdd') return { ok: true, backend: { name: a.backend.name, type: a.backend.type }, warnings: [] };
    if (m === 'configModel') return { exists: true, path: 'backends.yaml', mtime: 'm1', problems: [], model: { backends: [{ name: 'k8s-maison', type: 'k8s', namespace: 'claude-alice', pvc: 'projets-alice', kubeconfig: true }], pools: [], defaults: {}, images: [] } };
    return {};
  },
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stLocalProblems, stSaveUser, stBackendForm, stUserSpace, stUserPageAllowed, stPageDefaults, stPageProjet, stEdited, stTest, stFillTests, stSave, stPageGithubUser, stUserEntry, stPagePools, stBuildChanges, pjEnvChanges };', ctx);
const { ST, stLocalProblems, stSaveUser, stBackendForm, stUserSpace, stUserPageAllowed, stPageDefaults, stPageProjet, stEdited, stTest, stFillTests, stSave, stPageGithubUser, stUserEntry, stPagePools, stBuildChanges, pjEnvChanges } = ctx.__t;
ctx.stRender = () => {}; ctx.stRenderFoot = () => {}; ctx.stRenderPage = () => {}; ctx.stPoll = () => {};
let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message, process.env.DBG ? e.stack : ''); } };
(async () => {
  ST.on = true; ST.exists = false; ST.mtime = ''; ST.page = 'backends'; ST.sel = { backend: 0, pool: 0 }; ST.orig = { backends: [], pools: [], defaults: {}, images: [] };
  const draft = { name: 'k8s-maison', type: 'k8s', namespace: 'claude-alice', pvc: 'projets-alice' }; // « + Ajouter » : pas de _orig
  ST.draft = { backends: [draft], pools: [], defaults: {}, images: [] };
  check('espace utilisateur détecté', () => assert.strictEqual(stUserSpace(), true));
  // 1. la fiche k8s d'un nouveau backend contient la zone du kubeconfig : jamais « enregistre d'abord »
  let box = stBackendForm(draft), txt = box.text(), hasArea = false;
  walk(box, (n) => { if (n.id === 'stdraftbox') walk(n, (m) => { if (m.tag === 'textarea') hasArea = true; }); });
  check('zone kubeconfig dans la fiche de création', () => assert.ok(hasArea, 'textarea du kubeconfig absente de la fiche'));
  check('aucun « enregistrez d\'abord »', () => assert.ok(!/Enregistrez d'abord|enregistrez d'abord/.test(txt), 'message d\'impasse présent : ' + txt.slice(0, 120)));
  // 2. sans kubeconfig : la RAISON est affichée (jamais un bouton grisé muet) ; avec : plus aucune erreur
  check('raison sans kubeconfig', () => assert.ok(stLocalProblems().some((p) => /colle le kubeconfig/.test(p.message)), 'raison absente'));
  draft._secrets = { kubeconfig: 'apiVersion: v1\nkind: Config\n' };
  check('formulaire complet sans erreur', () => assert.strictEqual(stLocalProblems().filter((p) => p.severity === 'error').length, 0, 'erreurs locales restantes'));
  // 3. UN seul envoi, avec la déclaration ET le kubeconfig, sans dépôt ni enregistrement préalable
  await stSaveUser();
  const adds = calls.filter((c) => c[0] === 'userBackendAdd');
  check('un seul userBackendAdd', () => assert.strictEqual(adds.length, 1, 'envois : ' + calls.map((c) => c[0]).join(',')));
  check('kubeconfig joint à la déclaration', () => { const a = adds[0][1]; assert.strictEqual(a.backend.name, 'k8s-maison'); assert.strictEqual(a.backend.namespace, 'claude-alice'); assert.strictEqual(a.backend.pvc, 'projets-alice'); assert.ok(/apiVersion/.test(a.secrets.kubeconfig)); });
  check('aucun dépôt séparé ni configApply préalable', () => assert.ok(!calls.some((c) => c[0] === 'backendSecretSet' || c[0] === 'configApply'), calls.map((c) => c[0]).join(',')));
  // 4. backend ENREGISTRÉ : le type ne change pas (sinon impasse : dépôt refusé « ne concerne que les k8s », enregistrement refusé « kubeconfig obligatoire »)
  const saved = { name: 'nas', type: 'docker', host: 'tcp://93.184.216.34:2376', _orig: 'nas' };
  ST.draft = { backends: [saved], pools: [], defaults: {}, images: [] }; ST.sel = { backend: 0, pool: 0 };
  box = stBackendForm(saved); let sel = null;
  walk(box, (n) => { if (n.tag === 'select' && !sel) sel = n; });
  check('type d\'un backend enregistré verrouillé avec sa raison', () => { assert.ok(sel && sel.disabled === true, 'select du type non verrouillé'); assert.ok(/ne change pas/.test(box.text()), 'raison absente'); });
  // 5. secret manquant sur un backend enregistré : la raison du serveur est affichée sur sa fiche
  ST.secretsMissing = { nas: 'kubeconfig manquant — colle-le dans Réglages → Backends (carte du backend « nas »)' };
  check('secret manquant affiché', () => assert.ok(/kubeconfig manquant/.test(stBackendForm(saved).text()), 'message absent'));
  // 6. rubriques de l'espace utilisateur : Backends, Défauts (SES socles), Launcher (#281 : la SEULE boîte GitHub), Projet sélectionné — ni Pools, poste, maquettes, web ; Launcher et Conteneurs : composants de l'admin filtrés par le serveur
  check('Défauts et Pools ouverts à l\'utilisateur (#285)', () => { assert.strictEqual(stUserPageAllowed('pools', ''), true); assert.strictEqual(stUserPageAllowed('defauts', ''), true); assert.strictEqual(stUserPageAllowed('backends', ''), true); });
  check('Projet seulement avec un projet', () => { assert.strictEqual(stUserPageAllowed('projet', ''), false); assert.strictEqual(stUserPageAllowed('projet', 'd/cat/p'), true); });
  check('rubriques de la plateforme fermées', () => { for (const k of ['plateforme', 'poste', 'maquettes', 'web']) assert.strictEqual(stUserPageAllowed(k, 'd/cat/p'), false, k); });
  check('Launcher et Conteneurs ouvertes ; la boîte GitHub ne porte aucun réglage de plateforme (#281)', () => {
    assert.strictEqual(stUserPageAllowed('launcher', ''), true); assert.strictEqual(stUserPageAllowed('conteneurs', ''), true);
    ST.gh = { st: { mode: 'pat', pat: { set: false }, oauth: { available: true } }, loading: false, busy: false, err: '', res: null, effect: false };
    const p = new N('div'); stPageGithubUser(p); const x = p.text(); let boxes = 0; walk(p, (n) => { if ((n.className || '').split(' ').includes('stbox')) boxes++; });
    assert.strictEqual(boxes, 1, 'la boîte GitHub de l\'utilisateur ne porte qu\'une boîte : ' + boxes);
    assert.ok(/GitHub/.test(x), 'boîte GitHub absente');
    assert.ok(!/Mise en page|Largeur du leader|Navigateur|Serveur web|config\.conf|GITHUB_TOKEN|TEAM_|ATTENTION|LAYOUT_|Teams et panes/.test(x), 'réglage de plateforme présent : ' + x.slice(0, 300));
  });
  // #281 : « config » (bouton, Ctrl+,) avec un projet pointé : le projet reste sélectionné (rubrique « Projet » au rail), comme l'admin
  check('config : le projet pointé reste sélectionné', () => {
    assert.strictEqual(JSON.stringify(stUserEntry('d/cat/p', undefined, 'backends')), JSON.stringify({ project: 'd/cat/p', page: undefined }));
    assert.strictEqual(JSON.stringify(stUserEntry('d/cat/p', undefined, 'launcher')), JSON.stringify({ project: 'd/cat/p', page: undefined }));
    assert.strictEqual(JSON.stringify(stUserEntry('d/cat/p', 'projet', 'backends')), JSON.stringify({ project: 'd/cat/p', page: 'projet' })); // clic droit : inchangé
    assert.strictEqual(JSON.stringify(stUserEntry('d/cat/p', 'defauts', 'projet')), JSON.stringify({ project: 'd/cat/p', page: 'defauts' }));
  });
  check('config sans projet / rubrique interdite : Backends', () => {
    assert.strictEqual(JSON.stringify(stUserEntry('', undefined, 'projet')), JSON.stringify({ project: '', page: 'backends' }));
    assert.strictEqual(JSON.stringify(stUserEntry('new', undefined, 'backends')), JSON.stringify({ project: '', page: undefined }));
    assert.strictEqual(JSON.stringify(stUserEntry('d/cat/p', 'poste', 'backends')), JSON.stringify({ project: 'd/cat/p', page: 'backends' }));
  });
  // #285 : Pools de l'utilisateur = composant de l'admin ; un backend docker/podman choisit « pool » (adresse = modèle avec {}), ni groupe ni ssh
  check('page Pools de l\'utilisateur : machines, drain, note du modèle {}', () => {
    ST.page = 'pools'; ST.load = {}; ST.sel = { backend: 0, pool: 0 };
    ST.draft = { backends: [{ name: 'docker-lab', type: 'docker', pool: 'lab', host: 'tcp://{}:2376', _orig: 'docker-lab' }], pools: [{ name: 'lab', hosts: ['lab1.example.net', 'lab2.example.net'], drain: ['lab2.example.net'], _orig: 'lab' }], defaults: {}, images: [] };
    const p = new N('div'); stPagePools(p); const x = p.text();
    assert.ok(/Pools de machines/.test(x) && /lab1\.example\.net/.test(x) && /docker-lab/.test(x) && /1 en drain/.test(x), x.slice(0, 300));
    assert.ok(/tcp:\/\/\{\}:2376/.test(x) && /Pas de ssh/.test(x), 'note du modèle {} absente');
  });
  check('backend sur un pool : choix une adresse / pool, jamais groupe ; adresse = modèle', () => {
    ST.page = 'backends'; const b = { name: 'docker-lab', type: 'docker', pool: 'lab', host: 'tcp://{}:2376', _orig: 'docker-lab' };
    ST.draft = { backends: [b], pools: [{ name: 'lab', hosts: ['m1.example.net'], drain: [] }], defaults: {}, images: [] };
    const x = stBackendForm(b).text();
    assert.ok(/une adresse/.test(x) && /pool/.test(x) && /Adresse \(modèle\)/.test(x), x.slice(0, 300)); assert.ok(!/groupe/.test(x) && !/ssh :/.test(x), 'groupe de serveurs / ssh proposés à l\'utilisateur');
  });
  check('changements : pool + backend sur ce pool envoyés par configApply', () => {
    ST.orig = { backends: [], pools: [], defaults: {}, images: [] };
    ST.draft = { backends: [{ name: 'docker-lab', type: 'docker', pool: 'lab', host: 'tcp://{}:2376' }], pools: [{ name: 'lab', hosts: ['m1.example.net'], drain: [] }], defaults: {}, images: [] };
    const ch = stBuildChanges(); assert.ok(ch.some((c) => c.op === 'set' && c.at[0] === 'pools' && c.at[1] === 'lab' && JSON.stringify(c.value.hosts) === '["m1.example.net"]'), JSON.stringify(ch));
  });
  // 7. page Défauts de l'utilisateur : SES images proposées et SES défauts ; rien de propre à la plateforme (serveur de maquettes, chemins du navigateur)
  check('page Défauts de l\'utilisateur', () => {
    ST.draft = { backends: [{ name: 'nouveau', type: 'docker' }], pools: [], images: ['docker.io/library/debian:12'], defaults: { backend: 'nouveau', image: 'docker.io/library/debian:12' } };
    const p = new N('div'); stPageDefaults(p); const x = p.text();
    assert.ok(/Images proposées/.test(x) && /Image par défaut/.test(x) && /Backend par défaut/.test(x), 'rubrique incomplète : ' + x.slice(0, 200));
    assert.ok(!/Navigateur|Serveur web|Chemins pour le navigateur/.test(x), 'zone « Navigateur » (plateforme) présente');
  });
  // 8. Réglages › Projet d'un utilisateur = la page de l'ADMIN : image modifiable, env.yaml et aperçu fusionné présents ; couleur et mise en page y sont aussi (même composant, parité avec l'admin)
  // #343 : la page du projet est répartie en 3 pages du rail (Affichage, Exécution, Environnement) : on les rend toutes
  const pjAll = () => { const p = new N('div'); for (const pg of ['pj-aff', 'pj-exe', 'pj-env']) { ST.page = pg; stPageProjet(p); } return p; };
  check('Réglages projet de l\'utilisateur = page admin', () => {
    ctx.envLock = () => ({ locked: true, why: 'projet arrêté : le démarrer (F5) pour lire et modifier son environnement' }); ctx.pjRenderMerged = () => {}; ctx.ENV_LOCK_MSG = 'verrouillé';
    const r = { backend: 'd', backends: ['d'], image: 'docker.io/library/debian:12', images: ['docker.io/library/debian:12'], palette: ['75', '160', '34'], layouts: [], envExists: false, envPath: '/space/PROJETS/cat/proj/env.yaml', open: false, hasTemplate: false, options: null };
    ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: { image: r.image, backend: 'd' }, d: { backend: 'd', image: r.image, color: '', layout: '', env: { image: '', prefer: '', txt: { packages: '', note: '', mounts: '' } } }, merged: [] };
    const p = pjAll(); const x = p.text();
    assert.ok(/Environnement du conteneur/.test(x) && /Environnement fusionné/.test(x), 'env.yaml / aperçu absents : ' + x.slice(0, 160));
    assert.ok(/Couleur/.test(x) && /Mise en page des panes/.test(x), 'couleur / mise en page absentes de la page de l\'utilisateur');
    const sw = (n0) => { let k = 0; walk(n0, (n) => { if (/\bpjsw\b/.test(n.className || '')) k++; }); return k; };
    assert.strictEqual(sw(p), 4, 'pastilles : « auto » + 3 couleurs attendues, ' + sw(p));
    assert.ok(!/Réglages › Launcher/.test(x), 'renvoi à une page réservée à l\'admin');
    ctx.whoSpace = ADMIN; const pa = pjAll(); ctx.whoSpace = { admin: false, login: 'alice', backends: [] };
    assert.strictEqual(sw(pa), sw(p), 'même composant que l\'admin : mêmes pastilles');
    let img = null; walk(p, (n) => { if (n.id === 'pjf-image') img = n; });
    assert.ok(img && img.disabled === false, 'image non modifiable');
  });
  // #285 : ligne « Variables » (env: de l'env.yaml du projet), même composant pour l'admin et l'utilisateur ; aide « pas de secret »
  check('ligne Variables : présente, aide « pas de secret », changements en entrées d\'env:', () => {
    const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', txt: { packages: '', note: '', mounts: '', vars: 'A=1\nB=2' } } };
    const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
    ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] };
    for (const space of [{ admin: false, login: 'alice', backends: [] }, ADMIN]) { ctx.whoSpace = space; const p = pjAll(); const x = p.text(); assert.ok(/Variables/.test(x) && /pas de secret/.test(x) && /EXTRA_ENVS/.test(x), 'ligne Variables : ' + x.slice(0, 160)); }
    ctx.whoSpace = { admin: false, login: 'alice', backends: [] };
    ST.pj.d.env.txt.vars = 'A=1\nB=3\nC=x=y'; // B modifiée, C ajoutée, A gardée
    const ch = pjEnvChanges().map((c) => c.op + ':' + c.at.join('.') + '=' + (c.value === undefined ? '' : c.value));
    assert.strictEqual(JSON.stringify(ch), JSON.stringify(['set:env.B=3', 'set:env.C=x=y'])); // #345 : pas de delete d'une clé absente
    ST.pj.d.env.txt.vars = 'A=1'; const del = pjEnvChanges().map((c) => c.op + ':' + c.at.join('.'));
    assert.strictEqual(JSON.stringify(del), JSON.stringify(['delete:env.B']));
  });
  // 9. v8 (règle unique) : l'admin est une identité comme les autres ; ses écrans suivent ceux de l'utilisateur (plus de comportement « admin d'origine »)
  ctx.whoSpace = ADMIN;
  check('admin = utilisateur : stEdited efface le message d\'un refus', () => { ST.result = { refused: true, problems: [] }; stEdited(); assert.strictEqual(ST.result, null); });
  await (async () => {
    const saved = ctx.call;
    ctx.call = async () => ({ steps: [{ label: 'ok', ok: true }], role: 'ROLE-SECRETE' });
    ST.draft = { backends: [], pools: [], defaults: {}, images: [] };
    await stTest({ name: 'a', type: 'docker' });
    check('admin = utilisateur : backendTest rend la Role minimale', () => assert.ok('role' in ST.test, 'role absent pour l\'admin'));
    ctx.call = saved;
  })();
  // chemin COMMUN (utilisateur ET admin) : équivalents des 3 anciens checks « admin brut » (erreur de backendTest, fix multiligne, exception de configApply)
  for (const [who, space] of [['utilisateur', { admin: false, login: 'alice', backends: [] }], ['admin', ADMIN]]) {
    ctx.whoSpace = space;
    const saved = ctx.call;
    ST.draft = { backends: [], pools: [], defaults: {}, images: [] };
    ctx.call = async () => { throw new Error('429 : limite atteinte'); };
    await stTest({ name: 'a', type: 'docker' });
    check(who + ' : erreur 429 de backendTest dite en clair', () => assert.ok(/Trop de tests/.test(ST.test.err), ST.test.err));
    check(who + ' : « fix » multiligne en bloc repliable', () => {
      ST.test = { name: 'a', running: false, steps: [{ label: 'y', ok: false, warn: true, fix: 'Role minimale a\nb' }] };
      const o = new N('div'); stFillTests(o, { name: 'a' }); let det = false; walk(o, (n) => { if (n.tag === 'details') det = true; });
      assert.ok(det, 'bloc repliable absent');
    });
    ST.page = 'backends'; ST.result = null; ST.draft = { backends: [{ name: 'z', type: 'docker', host: 'tcp://h:1' }], pools: [], defaults: {}, images: [] }; ST.orig = { backends: [], pools: [], defaults: {}, images: [] };
    ctx.call = async () => { throw new Error('réseau'); }; try { await stSave(); } catch (e) { /* l'exception ne sort pas de stSave */ }
    check(who + ' : une exception de l\'enregistrement ne reste pas silencieuse', () => assert.ok(ST.result || ST.fieldErr || (ST.test && ST.test.err), 'aucun message (ST.result null)'));
    ctx.call = saved;
  }
  ctx.whoSpace = { admin: false, login: 'alice', backends: [] };
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
