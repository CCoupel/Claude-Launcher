// #328 (LOT-4) : format unique des paquets et « Délais du démarrage » — exécute le settings.js RÉEL. Usage : node packages_timeouts328.js settings.js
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
  whoSpace: { admin: false, login: 'alice', backends: [] },
  ENV_LOCK_MSG: 'verrou', pjRenderMerged() {}, envLock: (row, k, src) => ({ locked: !!(src && src.envLocked) || !!(row && row.open), why: 'verrou' }), stRender() {}, stRenderFoot() {}, stRenderPage() {}, stPoll() {},
  call: async (m, a) => {
    calls.push([m, a]);
    if (m === 'userBackendAdd') return { ok: true, backend: { name: a.backend.name, type: a.backend.type }, warnings: [] };
    if (m === 'configModel') return { exists: true, path: 'backends.yaml', mtime: 'm1', problems: [], model: { backends: [{ name: 'k8s-maison', type: 'k8s', namespace: 'claude-alice', pvc: 'projets-alice', kubeconfig: true }], pools: [], defaults: {}, images: [] } };
    return {};
  },
};
N.prototype.querySelectorAll = function (sel) { const tags = sel.split(',').map((x) => x.trim()), out = []; walk(this, (n) => { if (n !== this && tags.includes(n.tag)) out.push(n); }); return out; }; // sélecteur de balises seulement
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, docDraftOf, docChanges, stPageEnv, stPageProjet, pjEnvChanges, tmValue, TM_FIELDS, pjFoot, docFoot, stEdited, pjSave };', ctx);
const { pjFoot, TM_FIELDS, ST, docDraftOf, docChanges, stPageEnv, stPageProjet, pjEnvChanges } = ctx.__t;
let ko = 0;
const pending = [];
const check = (name, fn) => { try { const r = fn(); if (r && r.then) pending.push(r.catch((e) => { ko++; console.log('KO', name, '—', e.message); })); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
const mk = (m) => { const d = docDraftOf('env', m); ST.docs = { env: { d, o: JSON.parse(JSON.stringify(d)), loading: false, exists: true } }; return ST.docs.env; };
const txt = (n) => { let s = ''; walk(n, (x) => { s += ' ' + (x._tc || ''); if (x.tag === '#t') s += x.text(); }); return s; };
const fmt = (ch) => JSON.stringify(ch);
check('onglet Conteneurs utilisateur : pas de « Paquets par gestionnaire », 3 délais, aides', () => {
  ctx.whoSpace = { admin: false, login: 'a', backends: [] }; mk({ packages: ['gh'], setup: [], on_start: [], timeouts: { packages: 600 } });
  const p = new N('div'); stPageEnv(p); const x = p.text();
  assert.ok(!/par gestionnaire/.test(x), 'ancien champ'); assert.ok(/Délais du démarrage/.test(x) && /Installation des paquets/.test(x) && /Setup en entier/.test(x));
  assert.ok(/Une entrée = un paquet/.test(x) && /apt:gh/.test(x) && /en root/.test(x) && /global puis projet/.test(x));
});
check('v8 parité : l\'admin voit les délais et l\'aide « en root » comme l\'utilisateur', () => {
  ctx.whoSpace = ADMIN; mk({ packages: [], setup: [], on_start: [] }); const p = new N('div'); stPageEnv(p); const x = p.text();
  assert.ok(/Délais du démarrage/.test(x) && /en root/.test(x));
});
check('note de conversion affichée ; enregistrer réécrit packages + supprime l\'ancienne clé', () => {
  ctx.whoSpace = ADMIN; const D = mk({ packages: ['apt:gh'], setup: [], on_start: [], packages_note: 'converti depuis packages_by_manager (obsolète)' });
  const p = new N('div'); stPageEnv(p); assert.ok(/converti depuis packages_by_manager/.test(p.text()));
  D.d.txt.setup = 'make';
  assert.strictEqual(fmt(docChanges('env')), fmt([{ op: 'set', at: ['setup'], value: ['make'] }, { op: 'set', at: ['packages'], value: ['apt:gh'] }, { op: 'delete', at: ['packages_by_manager'] }]));
});
check('#345 : sans note, aucun delete de packages_by_manager ; avec timeouts invalides le refus du serveur est atteignable', () => {
  ctx.whoSpace = { admin: false, login: 'a', backends: [] }; const D = mk({ packages: ['gh'], timeouts: {} }); D.d.txt.t_packages = '20';
  const ch = docChanges('env'); assert.ok(!ch.some((c) => c.at[0] === 'packages_by_manager'), fmt(ch)); assert.strictEqual(fmt(ch), fmt([{ op: 'set', at: ['timeouts'], value: { packages: 20 } }]));
});
check('#345 : note de conversion + « Paquets » vidé → set packages [] (jamais delete packages) ; sans note, delete seulement si la clé était montrée', () => {
  ctx.whoSpace = ADMIN; const D = mk({ packages: ['apt:gh'], setup: [], on_start: [], packages_note: 'converti depuis packages_by_manager (obsolète)' });
  D.d.txt.packages = '';
  assert.strictEqual(fmt(docChanges('env')), fmt([{ op: 'set', at: ['packages'], value: [] }, { op: 'delete', at: ['packages_by_manager'] }]));
  const D2 = mk({ packages: ['gh'], setup: [], on_start: [] }); D2.d.txt.packages = '';
  assert.strictEqual(fmt(docChanges('env')), fmt([{ op: 'delete', at: ['packages'] }]), 'clé montrée écrite : delete');
  // réglages du projet
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: 'converti', txt: { packages: 'apt:gh', mounts: '', vars: '' } } };
  ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: { backend: 'd' }, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] };
  ST.pj.d.env.txt.packages = '';
  assert.strictEqual(fmt(pjEnvChanges()), fmt([{ op: 'set', at: ['packages'], value: [] }, { op: 'delete', at: ['packages_by_manager'] }]));
});
check('#346 : après un refus, modifier un champ efface l\'erreur du serveur et réactive Enregistrer (document et projet) ; un conflit reste', () => {
  ctx.whoSpace = { admin: false, login: 'a', backends: [] }; ST.page = 'conteneurs';
  const D = mk({ packages: ['gh'], timeouts: {} }); D.d.txt.t_packages = '5'; D.res = { refused: true, problems: [{ severity: 'error', message: '`timeouts.packages` : entre 30 et 1800 secondes' }] };
  const saveOf = (fn) => { const f = new N('div'); fn(f); let sv = null; walk(f, (n) => { if (n.id === 'stsave') sv = n; }); return sv; };
  assert.strictEqual(saveOf((f) => ctx.__t.docFoot(f, 'env')).disabled, true, 'refus affiché : Enregistrer grisé');
  D.d.txt.t_packages = '60'; ctx.__t.stEdited(); // la saisie
  assert.strictEqual(D.res, null, 'erreur du serveur effacée');
  assert.strictEqual(saveOf((f) => ctx.__t.docFoot(f, 'env')).disabled, false, 'Enregistrer réactivé');
  D.res = { conflict: true, mtime: 'm' }; ctx.__t.stEdited(); assert.ok(D.res && D.res.conflict, 'conflit conservé');
  // projet
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '' } } };
  ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: { backend: 'd' }, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] };
  ST.pj.d.env.txt.t_packages = '5'; ST.pj.res = { problems: [{ severity: 'error', message: 'x' }] };
  assert.strictEqual(saveOf((f) => ctx.__t.pjFoot(f)).disabled, true);
  ST.pj.d.env.txt.t_packages = '60'; ctx.__t.stEdited();
  assert.strictEqual(ST.pj.res, null); assert.strictEqual(saveOf((f) => ctx.__t.pjFoot(f)).disabled, false, 'projet : Enregistrer réactivé');
  // admin : même comportement (« pas de différence de traitement ») ; le reste de stEdited (ST.result, champ fautif) reste d'origine
  ctx.whoSpace = ADMIN; ST.page = 'conteneurs'; ST.pj.d.env.txt.packages = 'gh\nvim'; ST.pj.res = { problems: [{ severity: 'error', message: 'x' }] };
  assert.strictEqual(saveOf((f) => ctx.__t.pjFoot(f)).disabled, true); ST.pj.d.env.txt.packages = 'gh\njq'; ctx.__t.stEdited();
  assert.strictEqual(ST.pj.res, null, 'admin : refus effacé'); assert.strictEqual(saveOf((f) => ctx.__t.pjFoot(f)).disabled, false, 'admin : Enregistrer réactivé');
  const Da = mk({ packages: ['gh'] }); Da.d.txt.packages = 'gh\njq'; Da.res = { refused: true, problems: [{ severity: 'error', message: 'x' }] };
  assert.strictEqual(saveOf((f) => ctx.__t.docFoot(f, 'env')).disabled, true); ctx.__t.stEdited();
  assert.strictEqual(Da.res, null); assert.strictEqual(saveOf((f) => ctx.__t.docFoot(f, 'env')).disabled, false, 'admin document : Enregistrer réactivé');
  ST.result = { refused: true, problems: [{ message: 'x' }] }; ctx.__t.stEdited(); assert.ok(!ST.result, 'admin : ST.result effacé (parité)');
});
check('#347 : aperçu fusionné — le commun de l\'utilisateur est libellé « commun » et stylé (mg-common) ; l\'admin garde « launcher »', () => {
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '' } } };
  const mkp = (space) => { ctx.whoSpace = space; const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: true, options: null };
    ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [{ from: 'common', text: 'packages: [jq]' }, { from: 'template', text: 'setup: x' }, { from: 'project', text: 'on_start: y' }] };
    ST.page = 'pj-env'; const p = new N('div'); stPageProjet(p); return p; }; // #343 : l'aperçu fusionné est sur la page Environnement du rail
  let p = mkp({ admin: false, login: 'a', backends: [] }); assert.ok(/commun \(Mes paramètres/.test(p.text()) && !/ajouté par le launcher/.test(p.text()));
  p = mkp(ADMIN); assert.ok(/commun \(Mes paramètres/.test(p.text()) && !/ajouté par le launcher/.test(p.text()), 'admin : même libellé');
  const cs = fs.readFileSync(process.argv[2].replace('settings.js', 'style.css'), 'utf8'); assert.ok(/\.mg-common\s*\{/.test(cs), 'style mg-common');
});
check('aucun changement : rien n\'est envoyé', () => { ctx.whoSpace = ADMIN; mk({ packages: ['gh'] }); assert.strictEqual(docChanges('env').length, 0); });
check('délais utilisateur : set, clés renseignées seulement, delete si tout vide', () => {
  ctx.whoSpace = { admin: false, login: 'a', backends: [] }; const D = mk({ packages: [], timeouts: {} });
  D.d.txt.packages = 'jq'; D.d.txt.t_setup_command = '120'; D.d.txt.t_setup = '';
  const ch = docChanges('env'); assert.strictEqual(fmt(ch.find((c) => c.at[0] === 'timeouts')), fmt({ op: 'set', at: ['timeouts'], value: { setup_command: 120 } }));
  const D2 = mk({ packages: [], timeouts: { setup: 900 } }); D2.d.txt.t_setup = '';
  assert.strictEqual(fmt(docChanges('env').find((c) => c.at[0] === 'timeouts')), fmt({ op: 'delete', at: ['timeouts'] }));
});
check('v8 parité : délais envoyés par l\'admin comme par l\'utilisateur', () => {
  ctx.whoSpace = ADMIN; const D = mk({ packages: [], timeouts: {} }); D.d.txt.t_setup = '500'; D.d.txt.packages = 'jq';
  assert.ok(docChanges('env').some((c) => c.at[0] === 'timeouts'));
});
check('réglages du projet : délais présents, pas d\'ancien champ, changements', () => {
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '', packages_x: '' } } };
  const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
  ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] };
  ST.page = 'pj-env'; ctx.whoSpace = ADMIN; const pa = new N('div'); stPageProjet(pa); assert.ok(/Délais du démarrage/.test(pa.text()), 'projet admin : délais présents (parité)');
  ST.pj.d.env.txt.t_setup = '700'; assert.ok(pjEnvChanges().some((c) => c.at[0] === 'timeouts'), 'admin : délais envoyés (parité)'); ST.pj.d.env.txt.t_setup = '';
  ctx.whoSpace = { admin: false, login: 'a', backends: [] };
  const p = new N('div'); stPageProjet(p); const x = p.text(); assert.ok(/Délais du démarrage/.test(x) && !/par gestionnaire/.test(x));
  assert.strictEqual(pjEnvChanges().length, 0);
  ST.pj.d.env.txt.packages = 'gh\napk:jq'; ST.pj.d.env.txt.t_setup = '700';
  assert.strictEqual(fmt(pjEnvChanges()), fmt([{ op: 'set', at: ['packages'], value: ['gh', 'apk:jq'] }, { op: 'set', at: ['timeouts'], value: { setup: 700 } }]), 'clé absente (pas de note) : aucun delete');
  ST.pj.orig.env.note = 'converti'; ST.pj.d.env.note = 'converti'; assert.ok(pjEnvChanges().some((c) => c.op === 'delete' && c.at[0] === 'packages_by_manager'), 'clé présente (note) : delete');
});
check('projet OUVERT : éditable pour l\'utilisateur (sauf envLocked serveur), verrouillé pour l\'admin ; aide « toujours installés » ; attente affichée', () => {
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '' } } };
  const mkr = (extra) => Object.assign({ backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: true, hasTemplate: false, options: null }, extra);
  const draw = (r, space) => { ctx.whoSpace = space; ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] }; ST.page = 'pj-env'; const p = new N('div'); stPageProjet(p); return p.text(); };
  const usr = { admin: false, login: 'a', backends: [] };
  let x = draw(mkr({}), usr); assert.ok(!/🔒/.test(x), 'utilisateur, projet ouvert : pas de lecture seule'); assert.ok(/toujours installés/.test(x) && /gh et sudo/.test(x));
  x = draw(mkr({ envLocked: true, envLockReason: 'autre launcher' }), usr); assert.ok(/🔒/.test(x), 'envLocked du serveur respecté');
  x = draw(mkr({}), ADMIN); assert.ok(!/🔒/.test(x), 'admin : comme l\'utilisateur (parité)'); assert.ok(/toujours installés/.test(x));
  x = draw(mkr({ envLocked: true, envLockReason: 'autre launcher' }), ADMIN); assert.ok(/🔒/.test(x), 'admin : envLocked du serveur respecté (code commun, #216)');
  ctx.whoSpace = usr; ST.pj = { path: 'p', loading: true }; const q = new N('div'); stPageProjet(q); assert.ok(/Chargement…/.test(q.text()) && !/démarre au besoin/.test(q.text()), 'chargement sans promesse de démarrage');
});
check('#339 : projet fermé — couleur et mise en page enregistrables avec l\'environnement', () => {
  ctx.whoSpace = { admin: false, login: 'a', backends: [] };
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '' } } };
  const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], ctrState: 'stopped', envLocked: true, envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
  ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] };
  ST.pj.d.color = '75'; ST.pj.d.env.txt.packages = 'gh\njq'; // l'env éventuellement modifié en mémoire n'est jamais envoyé
  assert.ok(pjEnvChanges().length > 0, 'projet fermé (#353) : l\'environnement s\'enregistre aussi');
  const f = new N('div'); pjFoot(f); let save = null; walk(f, (n) => { if (n.id === 'stsave') save = n; });
  assert.ok(save && save.disabled === false, 'Enregistrer actif pour la couleur d\'un projet arrêté');
});
check('#353/#372 : projet fermé — progression courte, plus d\'état d\'attente « fichiers » ; échec = cause + Réessayer ; plus de bouton « fichiers seulement » ; image éditable', () => {
  const usr = { admin: false, login: 'a', backends: [] }; ctx.whoSpace = usr;
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '' } } };
  ctx.rowOf = () => ({ stopped: true });
  ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: true };
  let p = new N('div'); stPageProjet(p); let x = p.text();
  assert.ok(/Chargement…/.test(x) && !/Lecture des fichiers|⏳/.test(x), 'progression courte seulement, plus d\'état d\'attente « fichiers » (#372)');
  ctx.rowOf = () => ({ stopped: false }); p = new N('div'); stPageProjet(p); assert.ok(!/Lecture des fichiers/.test(p.text()), 'projet ouvert : pas de message de lecture');
  ctx.rowOf = () => ({ stopped: true });
  ST.pj = { path: 'd/cat/proj', loading: false, err: 'le conteneur ne démarre pas' }; p = new N('div'); stPageProjet(p); x = p.text(); let rt = null; walk(p, (n) => { if (n.id === 'pjf-retry') rt = n; });
  assert.ok(/Lecture impossible : le conteneur ne démarre pas/.test(x) && rt, 'cause + Réessayer'); assert.ok(!/YAML/.test(x), 'pas d\'édition YAML pour l\'utilisateur');
  const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
  ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] };
  ST.page = 'pj-exe'; p = new N('div'); stPageProjet(p); x = p.text(); let img = null; walk(p, (n) => { if (n.id === 'pjf-image') img = n; });
  assert.ok(!/Démarrer \(fichiers seulement\)|Projet arrêté : l/.test(x), 'plus de bouton ni de bandeau'); assert.ok(img && img.disabled === false, 'image éditable d\'emblée');
  // écriture : message et champs grisés ; footer
  ST.page = 'pj-env'; ST.pj.saving = true; p = new N('div'); stPageProjet(p); let en2 = 0; walk(p, (n) => { if (n.tag === 'textarea' && !n.disabled) en2++; }); assert.strictEqual(en2, 0, 'champs grisés pendant l\'écriture');
  const f = new N('div'); pjFoot(f); assert.ok(/Enregistrement…/.test(f.text()) && !/Écriture dans le projet|⏳/.test(f.text()), 'progression courte (#372)');
  ST.pj.saving = false; ST.pj.d.env.txt.packages = 'gh\njq'; assert.ok(pjEnvChanges().length > 0, 'env enregistrable projet fermé');
  delete ctx.rowOf;
});
check('#353 : pjSave d\'un projet fermé — « Appliqué à la prochaine ouverture » ; champs dégrisés après un refus', async () => {
  ctx.whoSpace = { admin: false, login: 'a', backends: [] };
  const base = { backend: 'd', image: 'i', color: '', layout: '', env: { image: '', prefer: '', note: '', txt: { packages: 'gh', mounts: '', vars: '' } } };
  const r = { backend: 'd', backends: ['d'], image: 'i', images: ['i'], palette: ['75'], layouts: [], envExists: true, envPath: '/e/env.yaml', open: false, hasTemplate: false, options: null };
  const mkp = () => { ST.project = 'd/cat/proj'; ST.pj = { path: 'd/cat/proj', loading: false, data: r, opt: null, orig: JSON.parse(JSON.stringify(base)), d: JSON.parse(JSON.stringify(base)), merged: [] }; ST.pj.d.env.txt.packages = 'gh\njq'; };
  const saved = ctx.call; let phase = '';
  ctx.call = async (m, a) => { if (m === 'projectApply') { phase = 'apply:' + (ST.pj && ST.pj.saving); return { ok: true, env: { saved: true, mtime: 'm2' } }; } if (m === 'projectSettings') return Object.assign({}, r); return saved(m, a); };
  mkp(); await ctx.__t.pjSave(); assert.strictEqual(phase, 'apply:true', 'saving posé pendant l\'appel');
  assert.ok(ST.pj.res && ST.pj.res.saved && /prochaine ouverture/.test(ST.pj.res.note), JSON.stringify(ST.pj.res));
  ctx.call = async (m) => (m === 'projectApply' ? { ok: false, msg: 'refusé' } : saved(m));
  mkp(); await ctx.__t.pjSave(); assert.ok(!ST.pj.saving && ST.pj.res && ST.pj.res.msg, 'refus : saving retombé, message');
  ctx.call = saved;
});
if (process.argv[3] === 'fields') { console.log(JSON.stringify(TM_FIELDS)); process.exit(0); }
Promise.all(pending).then(() => { if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('OK'); });
