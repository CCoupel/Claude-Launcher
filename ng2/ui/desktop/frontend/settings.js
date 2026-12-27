// ── Fenêtre « Réglages » (#118, LOT-3.1) ────────────────────────────────────
// Configuration structurée du launcher, selon la maquette
// docs/mockup/v6.1.0/ui/config_ui__interface_structuree.html (A : fenêtre
// modale large à rubriques). Rubriques Backends, Pools, Défauts (backends.json)
// lues par configModel et écrites par configApply (liste de changements : les
// commentaires du fichier sont conservés côté Go) ; les autres rubriques
// renvoient pour l'instant à l'éditeur JSON (« Éditer en JSON »).
// Chargé après app.js : utilise ses globales (el, $, call, flash, openModal,
// closeModal, configEditor, prefs, setFontSize, S).
const ST = {
  on: false, page: 'backends', space: 'me', project: '', model: null, orig: null, path: '', mtime: '', exists: true,
  loadProblems: [], draft: null, sel: { backend: 0, pool: 0 }, states: {}, load: {}, timer: null,
  result: null,        // dernier résultat d'enregistrement : {kind, problems, note, mtime}
  test: null,          // {name, running, steps}
};

const ST_TYPES = ['host', 'podman', 'docker', 'ssh', 'k8s'];
const ST_TYPES_USER = ['podman', 'docker', 'k8s']; // espace utilisateur : ni host ni ssh (#257, P13)
const stTypes = () => (!stAdmin() ? ST_TYPES_USER : ST_TYPES); // v8 : types selon les capacités de l'identité (host / ssh : identités admin), jamais selon une branche « plateforme »
// Fenêtre de réglages en deux ESPACES (#285, maquette M1 A) : « Mes paramètres » (admin ET utilisateur : chaque page lit les fichiers de l'espace de la
// personne connectée) et « Administration » (admin seul, jamais rendu pour un utilisateur : plateforme, poste, maquettes, web).
const ST_SPACES = [['me', '👤 Mes paramètres'], ['admin', '🛡 Administration']];
const ST_RAIL = {
  me: [['Mes paramètres', [['backends', 'Backends'], ['pools', 'Pools'], ['defauts', 'Défauts'], ['launcher', 'Launcher'], ['conteneurs', 'Conteneurs']]]],
  // #343 (maquette M1 A) : 3e espace « 📁 <projet> », présent seulement si un projet est sélectionné (stSpacesShown) ; les ancres pjf-* ciblent la bonne page (stPjPageOf)
  projet: [['Projet', [['pj-aff', 'Affichage'], ['pj-exe', 'Exécution'], ['pj-env', 'Environnement']]]],
  admin: [['Administration 🛡', [['plateforme', 'Plateforme'], ['comptes', 'Comptes'], ['poste', 'Ce poste'], ['maquettes', 'Serveur de maquettes'], ['web', 'Interface web']]]],
};
const ST_IDENTITY_RE = /^(github-[1-9][0-9]{0,18}|local-[a-z0-9][a-z0-9-]{0,40})$/; // identité du poste (core.identityRE)
const ST_ADMIN_PAGES = ['plateforme', 'comptes', 'poste', 'maquettes', 'web'];
const stIsPj = (page) => typeof page === 'string' && page.startsWith('pj-');
const stSpaceOf = (page) => (stIsPj(page) ? 'projet' : ST_ADMIN_PAGES.includes(page) ? 'admin' : 'me');
const stPjName = () => (ST.project ? ST.project.split(/[\\/]/).filter(Boolean).pop() : '');
const stSpacesShown = () => (!stAdmin() ? [ST_SPACES[0]] : ST_SPACES).concat(ST.project && ST.project !== 'new' ? [['projet', '📁 ' + stPjName()]] : []);
// page « projet » demandée (menu, lien env.yaml d'une carte) → page du rail selon l'ancre : le champ visé reste atteignable (#343)
const PJ_ANCHOR_PAGE = { 'pjf-env': 'pj-env', 'pjf-trustreview': 'pj-env', 'pjf-backend': 'pj-exe', 'pjf-delete': 'pj-exe', 'pjf-image': 'pj-exe', 'pjf-image-other': 'pj-exe', 'pjf-color': 'pj-aff', 'pjf-layout': 'pj-aff' };
const stPjPageOf = (focus) => PJ_ANCHOR_PAGE[focus] || (/^pjopt/.test(focus || '') ? 'pj-exe' : 'pj-aff');
// Clés de config.conf communes (page « Mes paramètres › Launcher », identiques pour l'admin et l'utilisateur — liste blanche serveur, contrat §7 bis) ;
// les autres sont réservées : « Administration › Plateforme ».
const ST_COMMON_KEYS = new Set(['LAYOUT_MODE', 'LAYOUT_LEFT_LEADER_PCT', 'CLAUDE_OPTIONS', 'CLAUDE_MODEL', 'CLAUDE_EFFORT', 'CLAUDE_DISABLE_MOUSE', 'CLAUDE_EXPERIMENTAL_TEAMS', 'EXTRA_ENVS', 'RESUME_MODE', 'RESUME_MAX_AGE_H',
  'ATTENTION_NOTIFY', 'TEAM_HIDE_IDLE_ENABLED', 'TEAM_HIDE_IDLE', 'LAYOUT_2ROW_LEADER_PCT', 'LAYOUT_3ROW_LEADER_NUM', 'LAYOUT_3ROW_MID_NUM', 'LAYOUT_3ROW_DEN', 'CTR_STOP_ON_EXIT', 'USAGE_REFRESH_SEC']); // IDENTITY : clé de POSTE (page Administration › Plateforme), jamais commune
const ST_KIND = { backends: 'backends.yaml', pools: 'backends.yaml', defauts: 'backends.yaml', launcher: 'config.conf', plateforme: 'config.conf', comptes: 'registry.json', conteneurs: 'env.yaml', poste: 'backends.yaml', maquettes: 'backends.yaml', web: 'backends.yaml', projet: 'project-env' };
const ST_FILE = { backends: 'backends.json', pools: 'backends.json', defauts: 'backends.json', launcher: 'config.conf (réglages communs)', plateforme: 'config.conf (réservé à la plateforme)', comptes: 'users/registry.json (registre des comptes)', conteneurs: 'env.json (launcher)', poste: 'backends.json → hubs.<machine> ; desktop-ui.json', maquettes: 'backends.json → hubs.<machine>.browser_server, browser_paths, browser_device', web: 'backends.json → hubs.<machine>.desktop_web', 'pj-aff': 'config.conf · projects.json', 'pj-exe': 'projects.json · objet du projet', 'pj-env': '.claude-launcher/env.json du projet' };

const stClone = (o) => JSON.parse(JSON.stringify(o));
// Toute modification du brouillon efface un refus d'enregistrement : le serveur rejugera au prochain essai. Sans cela les
// erreurs du refus restaient et « Enregistrer » restait grisé après correction (#257, B6/B9).
// Secrets collés d'un brouillon : gardés en mémoire de la page seulement tant que SA fiche est ouverte (#257). Effacés dès que
// l'on change de backend, à l'annulation et à la fermeture.
function stWipe(keep) {
  if (ST.draft) for (const b of ST.draft.backends) if (b !== keep && b._secrets) delete b._secrets;
  stKeepClear();
}
function stEdited() {
  // #346 : le refus ou l'enregistrement d'avant (document env.yaml, config.conf, réglages du projet), pour l'admin comme pour l'utilisateur ne vaut plus ; sans cela son erreur de serveur restait affichée et « Enregistrer » grisé.
  // Un conflit de version reste (il demande un choix) ; les erreurs locales sont recalculées à chaque rendu, l'aperçu du projet revalide côté serveur.
  const D = ST.docs && ST.docs[docOfPage()]; if (D && D.res && !D.res.conflict) D.res = null;
  if (ST.pj && ST.pj.res && !ST.pj.res.conflict) ST.pj.res = null;
  if (ST.result && (ST.result.refused || ST.result.saved)) ST.result = null; // un message d'avant la modification ne vaut plus
  if (ST.fieldErr) { ST.fieldErr = null; document.querySelectorAll('#stpg .bad').forEach((x) => x.classList.remove('bad')); document.querySelectorAll('#stpg .fielderr').forEach((x) => x.remove()); }
}
const stLines = (s) => String(s || '').split('\n').map((x) => x.trim()).filter(Boolean);

// Espace d'un utilisateur (mode serveur, `space` présent et non admin, #255) : seule la rubrique Backends (backends.yaml
// de son espace) est utilisable ; ni config.conf, env.yaml, poste, ni projet sélectionné.
const stUserSpace = () => typeof whoSpace !== 'undefined' && !!whoSpace; // pile commune (v8) : pages et chemins de l'identité, admin comprise
const stAdmin = () => typeof adminCaps === 'function' && adminCaps(); // + onglet Administration
// rubriques de l'espace utilisateur : Backends, Défauts (SES images proposées et SES défauts backend/image) et le Projet sélectionné
const accProxy = () => typeof whoAccess !== 'undefined' && !!(whoAccess && whoAccess.mode === 'proxy'); // page Comptes : mode serveur (proxy) seulement
const stUserPageAllowed = (page, project) => (stAdmin() && ST_ADMIN_PAGES.includes(page) && (page !== 'comptes' || accProxy())) || page === 'backends' || page === 'pools' || page === 'defauts' || page === 'launcher' || page === 'conteneurs' || ((page === 'projet' || stIsPj(page)) && !!project && project !== 'new');

// Entrée dans les réglages d'un utilisateur : comme l'admin, le projet pointé reste sélectionné (rubrique « Projet » au rail) quel que soit le
// bouton / raccourci d'ouverture ; seule une rubrique interdite est ramenée à Backends. (#281 : « config » masquait l'onglet du projet en cours.)
function stUserEntry(project, page, cur) {
  const proj = project && project !== 'new' ? project : '';
  const pg = page || cur;
  return { project: proj, page: stUserPageAllowed(pg, proj) ? page : 'backends' };
}
async function openSettings(project, page, focus) {
  const wantBackend = ST.wantBackend || ''; ST.wantBackend = ''; // « Voir le backend » : demande de CETTE ouverture seulement (jamais reportée sur une ouverture suivante, même si la fenêtre est fermée avant la fin du chargement)
  ({ project, page } = stUserEntry(project, page, ST.page));
  ST.project = project || '';
  if (page) ST.page = page === 'projet' ? stPjPageOf(focus) : page; // #343 : « projet » = l'espace 📁, page choisie d'après l'ancre
  if (stIsPj(ST.page) && (!ST.project || ST.project === 'new')) ST.page = 'backends'; // pas de projet sélectionné : pas d'onglet
  if (!stAdmin() && ST_ADMIN_PAGES.includes(ST.page)) ST.page = 'backends'; // jamais d'espace Administration sans la capacité
  ST.space = stSpaceOf(ST.page);
  ST.result = null; ST.test = null;
  ST.gh = null; ST.cl = null; ST.pjcl = null; ST.pjgh = null; ST.tls = null; ST.fieldErr = null; ST.pj = null; ST.docs = {}; ST.draft = null; ST.loading = true; ST.states = {}; ST.load = {}; // fenêtre affichée tout de suite, données ensuite
  openModal((b) => {
    b.classList.add('wide');
    b.innerHTML = '';
    const head = el('div', 'cehead');
    const ttl = el('h2', '', 'Réglages'); const path = el('span', 'cepath'); path.id = 'stpath';
    const who = el('span', 'dim stwho', whoUser && whoUser.login ? '— ' + whoUser.login + (!stAdmin() ? ' (utilisateur)' : '') : '');
    const x = el('button', 'btn sm', '✕'); x.onclick = () => stClose();
    head.append(ttl, who, path, el('span', 'sp'), x);
    const spaces = el('div', 'stspaces'); spaces.id = 'stspaces';
    const body = el('div', 'stbody');
    const rail = el('div', 'strail'); rail.id = 'strail';
    const pg = el('div', 'stpg'); pg.id = 'stpg';
    body.append(rail, pg);
    const foot = el('div', 'stfoot'); foot.id = 'stfoot';
    b.append(head, spaces, body, foot);
  });
  ST.on = true;
  stRender();
  stLoad().then(() => {
    if (!ST.on) return; ST.loading = false;
    accRefresh(); // pastille « en attente » du rail (mode serveur, admin)
    if (wantBackend) { const i = ((ST.draft && ST.draft.backends) || []).findIndex((b) => b.name === wantBackend); if (i >= 0) ST.sel.backend = i; } // « Voir le backend » : par nom exact
    // lecture impossible dans l'espace de l'utilisateur : repli direct sur l'éditeur JSON (pas d'impasse)
    if (!ST.draft) { stText('backends.yaml'); return; }
    stRender();
  });
  for (const id of Object.keys(DOCS)) if (stAdmin() || (id !== 'hub' && id !== 'plat')) docLoad(id); // chargements en parallèle, sans bloquer l'affichage ; utilisateur : config.conf et env.yaml filtrés par le serveur (§7 bis)
  stPoll(); // états des backends : appel séparé, ne retarde jamais l'affichage
  if (ST.project && ST.project !== 'new') { await pjLoad(); if (!ST.on) return; if (ST.pj && focus) ST.pj.focus = focus; stRenderPage(); stRenderFoot(); }
}

async function stLoad() {
  try {
    const r = await call('configModel', { kind: 'backends.yaml' });
    ST.model = r.model; ST.orig = stClone(r.model); ST.draft = stClone(r.model);
    ST.path = r.path; ST.mtime = r.mtime; ST.exists = r.exists; ST.loadProblems = r.problems || [];
    ST.secretsMissing = (r.secretsMissing && typeof r.secretsMissing === 'object') ? r.secretsMissing : {}; // backends déclarés dont le secret manque (kubeconfig, certificats)
    for (const b of ST.draft.backends || []) b._orig = b.name;
    for (const p of ST.draft.pools || []) p._orig = p.name;
    ST.draft.backends = ST.draft.backends || []; ST.draft.pools = ST.draft.pools || [];
    ST.draft.images = ST.draft.images || []; ST.draft.defaults = ST.draft.defaults || {};
  } catch (e) { ST.draft = null; ST.loadProblems = [{ severity: 'error', message: e.message }]; }
}

// états des backends et charge des pools : depuis le cache du diagnostic ; « pending » : relire plus tard
function stPoll() {
  clearTimeout(ST.timer);
  if (!ST.on) return;
  call('backendStates').then((r) => {
    if (!ST.on) return;
    ST.states = r.states || {}; ST.load = r.load || {};
    accRefresh(true);
    if (ST.page === 'backends' || ST.page === 'pools') stRenderPage(true);
    const pend = Object.values(ST.states).some((s) => s.pending || (s.companion && s.companion.state === 'starting')); // compagnon en démarrage : relire vite
    ST.timer = setTimeout(stPoll, pend ? 3000 : 30000);
  }).catch(() => { ST.timer = setTimeout(stPoll, 30000); });
}

// ── Changements = différence entre le brouillon et le fichier lu ────────────
function stBackendValue(b) {
  const v = {};
  for (const k of ['type', 'context', 'host', 'pool', 'engine', 'engine_host', 'namespace', 'volume', 'pvc']) if (b[k]) v[k] = b[k];
  if (b.tls && typeof b.tls === 'object') v.tls = { enabled: !!b.tls.enabled, verify: b.tls.verify !== false }; // #257
  if (b.hosts && b.hosts.length) v.hosts = b.hosts;
  if (b.shared && b.shared.length) v.shared = b.shared;
  if (b.volumes && Object.keys(b.volumes).length) v.volumes = b.volumes;
  if (b.kubeconfig) v.kubeconfig = b.kubeconfig; // true (coffre) ou chemin (#193)
  if (b.spread != null) v.spread = !!b.spread;
  if (b.paused === true) v.paused = true; // backend mis en pause par l'utilisateur (#259) : plus de sondage, d'alerte ni de tentative de terminal
  if (b.pod && Object.keys(b.pod).length) v.pod = b.pod;
  return v;
}
// Renommages d'une section : ordonnés pour qu'aucun ne vise un nom encore pris
// (A→B pendant que B→C : B→C d'abord) ; un échange ou un cycle passe par un nom
// temporaire. Rend des changements « rename » sur le chemin [section, nom].
function stOrderRenames(section, pairs, existing) {
  const out = [], names = new Set(existing), todo = pairs.map((x) => ({ from: x.from, to: x.to }));
  let tmp = 0;
  while (todo.length) {
    const i = todo.findIndex((x) => !names.has(x.to));
    if (i >= 0) {
      const x = todo.splice(i, 1)[0];
      out.push({ op: 'rename', at: [section, x.from], value: x.to });
      names.delete(x.from); names.add(x.to);
    } else {
      // cycle : le premier passe par un nom temporaire, son renommage final reste à faire
      const x = todo[0]; let t;
      do { t = '__renommage_' + (++tmp); } while (names.has(t));
      out.push({ op: 'rename', at: [section, x.from], value: t });
      names.delete(x.from); names.add(t); x.from = t;
    }
  }
  return out;
}

function stBuildChanges() {
  const d = ST.draft, o = ST.orig;
  if (!d) return [];
  const del = [], ren = { backends: [], pools: [] }, set = [];
  const live = new Set(d.backends.map((b) => b._orig).filter(Boolean));
  for (const ob of o.backends) if (!ob.implicit && !live.has(ob.name)) del.push({ op: 'delete', at: ['backends', ob.name] });
  for (const b of d.backends) {
    if (b.implicit) continue;
    const ob = b._orig ? o.backends.find((x) => x.name === b._orig) : null;
    const val = stBackendValue(b);
    if (!ob) { set.push({ op: 'set', at: ['backends', b.name], value: val }); continue; }
    if (b.name !== ob.name) ren.backends.push({ from: ob.name, to: b.name });
    if (JSON.stringify(val) !== JSON.stringify(stBackendValue(ob))) set.push({ op: 'set', at: ['backends', b.name], value: val });
  }
  const livep = new Set(d.pools.map((p) => p._orig).filter(Boolean));
  for (const op of o.pools) if (!livep.has(op.name)) del.push({ op: 'delete', at: ['pools', op.name] });
  for (const p of d.pools) {
    const op = p._orig ? o.pools.find((x) => x.name === p._orig) : null;
    const val = { hosts: p.hosts || [] }; if (p.drain && p.drain.length) val.drain = p.drain;
    if (!op) { set.push({ op: 'set', at: ['pools', p.name], value: val }); continue; }
    if (p.name !== op.name) ren.pools.push({ from: op.name, to: p.name });
    const same = JSON.stringify(val) === JSON.stringify({ hosts: op.hosts || [], ...(op.drain && op.drain.length ? { drain: op.drain } : {}) });
    if (!same) set.push({ op: 'set', at: ['pools', p.name], value: val });
  }
  for (const k of ['backend', 'image']) {
    const a = d.defaults[k] || '', b = (o.defaults || {})[k] || '';
    if (a !== b) set.push(a ? { op: 'set', at: ['defaults', k], value: a } : { op: 'delete', at: ['defaults', k] });
  }
  { const dn = urNorm(d.defaults), on = urNorm(o.defaults || {}); // #438 : ressources et utilisateur hérités (Mes paramètres)
    for (const k of ['resources', 'run_as']) if (JSON.stringify(dn[k] || null) !== JSON.stringify(on[k] || null)) set.push(dn[k] ? { op: 'set', at: ['defaults', k], value: dn[k] } : { op: 'delete', at: ['defaults', k] }); }
  if (JSON.stringify(d.images) !== JSON.stringify(o.images || [])) {
    set.push(d.images.length ? { op: 'set', at: ['images'], value: d.images } : { op: 'delete', at: ['images'] });
  }
  // suppressions, puis renommages ordonnés (noms libérés par les suppressions), puis créations et valeurs
  const delNames = (sec) => new Set(del.filter((c) => c.at[0] === sec).map((c) => c.at[1]));
  const exist = (sec) => (o[sec] || []).filter((x) => !x.implicit && !delNames(sec).has(x.name)).map((x) => x.name);
  return del.concat(stOrderRenames('backends', ren.backends, exist('backends')), stOrderRenames('pools', ren.pools, exist('pools')), set);
}

// problèmes locaux, avant tout envoi : nom vide ou en double, JSON du pod invalide
function stLocalProblems() {
  const ps = [], d = ST.draft;
  if (!d) return ps;
  for (const m of urProblems(d.defaults)) ps.push({ severity: 'error', message: m });
  const seen = new Set();
  for (const b of d.backends) {
    if (!b.name) ps.push({ severity: 'error', message: 'un backend n\'a pas de nom' });
    else if (seen.has(b.name)) ps.push({ severity: 'error', message: 'backend « ' + b.name + ' » en double' });
    seen.add(b.name);
    if (b._podErr) ps.push({ severity: 'error', message: 'backend « ' + b.name + ' » : options du pod : ' + b._podErr });
    if (!b._orig && b.name && !b.implicit) { // brouillon : les secrets partent avec la fiche (#257) ; raison visible
      const sc = b._secrets || {}, pre = 'backend « ' + b.name + ' » : ';
      if (b.type === 'k8s' && !String(sc.kubeconfig || '').trim()) ps.push({ severity: 'error', message: pre + 'colle le kubeconfig pour enregistrer un backend k8s' });
      if ((b.type === 'docker' || b.type === 'podman') && b.tls && b.tls.enabled) {
        if (!String(sc.cert || '').trim() || !String(sc.key || '').trim()) ps.push({ severity: 'error', message: pre + 'colle le certificat et la clé client pour activer TLS (ou décoche « activer TLS »)' });
        if (b.tls.verify !== false && !String(sc.ca || '').trim()) ps.push({ severity: 'error', message: pre + 'colle la CA du serveur (ou décoche « vérifier le certificat du serveur »)' });
      }
    }
  }
  const sp = new Set();
  for (const p of d.pools) {
    if (!p.name) ps.push({ severity: 'error', message: 'un pool n\'a pas de nom' });
    else if (sp.has(p.name)) ps.push({ severity: 'error', message: 'pool « ' + p.name + ' » en double' });
    sp.add(p.name);
  }
  return ps;
}

// ── Cadre : rubriques, pied (problèmes, boutons) ────────────────────────────
// Chaque étape du rendu est isolée : une exception dans une page (ou dans le pied) ne doit JAMAIS figer la navigation (rail et onglets d'espace restent
// vivants) ; l'erreur est dite dans la page et dans la console (#285 : « plus rien ne change » après l'onglet Administration).
function stSafe(what, fn) {
  try { fn(); return true; } catch (e) {
    try { console.error('[réglages] ' + what + ' :', e); } catch (e2) { /* console absente */ }
    const p = what === 'page' && typeof $ === 'function' ? $('stpg') : null;
    if (p) p.appendChild(el('div', 't-red', '⚠ Cette rubrique n\'a pas pu être affichée : ' + (e && e.message ? e.message : e) + ' — changer de rubrique ou rouvrir les réglages.'));
    return false;
  }
}
function stRender() { stTrace('rendu espace=' + ST.space + ' page=' + ST.page); stSafe('rail', stRenderRail); stSafe('page', stRenderPage); stSafe('pied', stRenderFoot); }

function stRenderSpaces() {
  const t = $('stspaces'); if (!t) return;
  t.textContent = '';
  for (const [k, label] of stSpacesShown()) {
    const b = el('span', 'stsp' + (k === ST.space ? ' on' : '') + (k === 'admin' ? ' adm' : ''), label);
    b.onclick = () => { if (k === ST.space) return; ST.spacePage = ST.spacePage || {}; ST.spacePage[ST.space] = ST.page; stKeepClear(); ST.space = k; ST.page = (ST.spacePage[k]) || ST_RAIL[k][0][1][0][0]; ST.test = null; stRender(); };
    t.appendChild(b);
  }
}
function stRenderRail() {
  stRenderSpaces();
  const r = $('strail'); if (!r) return;
  r.textContent = '';
  for (const [g, items0] of ST_RAIL[ST.space] || ST_RAIL.me) {
    const items = items0.filter(([k]) => stUserPageAllowed(k, ST.project));
    if (!items.length) continue;
    r.appendChild(el('div', 'rg', ST.space === 'projet' ? 'Projet « ' + stPjName() + ' »' : g));
    for (const [k, t] of items) {
      const it = el('div', 'ri' + (k === ST.page ? ' on' : ''), t);
      if (k === 'comptes' && accPending() > 0) { const pl = el('span', 'pill', String(accPending())); pl.title = accPending() + ' demande(s) en attente'; it.appendChild(pl); }
      it.onclick = () => { stKeepClear(); ST.page = k; ST.test = null; stRender(); if (stIsPj(k)) pjRefreshOnEnter(); };
      r.appendChild(it);
    }
  }
  $('stpath').textContent = stIsPj(ST.page) ? 'options du projet' : ST.page === 'launcher' ? 'config.json › conf + coffre' : ST.page === 'conteneurs' ? 'env.json (ton espace)' : (ST_FILE[ST.page] || '');
}

function stRenderFoot() {
  const f = $('stfoot'); if (!f) return;
  f.textContent = '';
  if (stIsPj(ST.page)) return pjFoot(f);
  if (ST.page === 'comptes') return accFoot(f);
  if (docOfPage()) return docFoot(f, docOfPage());
  const ch = stBuildChanges(), local = stLocalProblems();
  const res = ST.result;
  const probs = local.concat(res && res.problems ? res.problems : [], res ? [] : ST.loadProblems);
  const errs = probs.filter((p) => p.severity === 'error' && !(res && res.retry && res.problems && res.problems.includes(p))).length;
  const left = el('div', 'stmsg');
  if (res && res.conflict) {
    left.append(el('span', 't-orange', 'Le fichier a changé sur le disque depuis son ouverture. '));
    const rel = el('button', 'btn sm', 'Recharger (perdre mes modifications)'); rel.onclick = async () => { ST.result = null; await stLoad(); stRender(); };
    const ow = el('button', 'btn sm danger', 'Écraser avec ma version'); ow.onclick = () => { ST.mtime = res.mtime; ST.result = null; stSave(); };
    left.append(rel, ow);
  } else if (probs.length) {
    for (const p of probs) left.appendChild(el('div', 'ceprob ' + (p.severity === 'error' ? 't-red' : 't-yellow'),
      (p.severity === 'error' ? '✗ ' : '⚠ ') + (p.line ? 'ligne ' + p.line + ' : ' : '') + p.message));
  } else if (res && res.saved) {
    left.appendChild(el('span', 't-green', '✓ Enregistré (version précédente gardée en .bak).' + savedNote(res.note)));
    if (res.warn) left.appendChild(el('span', 't-orange', ' ⚠ ' + res.warn)); // enregistré avec avertissement (ex. backend injoignable)
    const rb = urRestartBanner(res.restart); if (rb) left.appendChild(rb); // #438 : projets en marche concernés ; action proposée, jamais lancée d'office
  } else if (ST.loading) {
    left.appendChild(el('span', 'dim', 'Chargement…'));
  } else {
    left.appendChild(el('span', 't-green', '✓ valide'));
    if (!ch.length) left.appendChild(el('span', 'dim', ' · aucun changement à enregistrer')); // espace utilisateur : jamais de bouton grisé sans raison affichée
    if (ST.page === 'defauts' && docChanges('conf').length) left.appendChild(el('span', 't-orange', ' · modèle / effort par défaut modifiés : les enregistrer dans leur boîte (autre fichier : config.conf)')); // #451 : deux documents sur la page
  }
  const txt = el('button', 'btn', 'Éditer en JSON'); txt.onclick = () => stText(ST_KIND[ST.page], (DOCS[docOfPage()] || {}).space);
  const cancel = el('button', 'btn', 'Annuler'); cancel.onclick = () => stClose();
  const save = el('button', 'btn pri', 'Enregistrer'); save.id = 'stsave';
  save.disabled = !ch.length || errs > 0 || !ST.draft || !stEditable();
  save.title = errs ? 'Corriger les erreurs avant d\'enregistrer' : !ch.length ? 'aucun changement' : '';
  save.onclick = () => stSave();
  f.append(left, el('span', 'sp'), txt, cancel, save);
}

const stEditable = () => ST.page === 'backends' || ST.page === 'pools' || ST.page === 'defauts';
const stDirty = () => stBuildChanges().length > 0 || pjDirty() || docDirty();

// Enregistrement dans l'espace d'un utilisateur : les champs des backends existants par configApply, puis chaque NOUVEAU
// backend avec ses secrets collés, en une seule requête `userBackendAdd` (tout ou rien côté serveur, #257).
async function stSaveUser() {
  const d = ST.draft; if (!d) return;
  const news = d.backends.filter((b) => !b._orig && !b.implicit);
  const isNew = new Set(news.map((b) => b.name));
  const all = stBuildChanges().filter((c) => !(c.op === 'set' && c.at && c.at[0] === 'backends' && isNew.has(c.at[1])));
  // suppression d'un backend existant : `userBackendRemove` (déclaration, coffre et traces ; rien chez l'utilisateur)
  const rm = all.filter((c) => c.op === 'delete' && c.at && c.at[0] === 'backends').map((c) => c.at[1]);
  const ch = all.filter((c) => !(c.op === 'delete' && c.at && c.at[0] === 'backends'));
  let restart = [];
  const reload = async (rest) => { const pg = ST.page; await stLoad(); ST.page = pg; if (ST.draft) for (const b of rest) ST.draft.backends.push(b); };
  const refuse = async (b, r, added) => {
    if (added.length) await reload(news.filter((x) => !added.includes(x)));
    const cur = (ST.draft || d).backends;
    const i = cur.indexOf(b);
    if (i >= 0) ST.sel.backend = i;
    ST.fieldErr = r.field && i >= 0 ? { ref: b, field: r.field, msg: r.msg || 'refusé' } : null;
    ST.result = { problems: [{ severity: 'error', message: (b ? 'backend « ' + b.name + ' » : ' : '') + (r.msg || 'refusé') }], refused: true, retry: !r.field }; // refus sans champ (limite, débit, version) : on peut réessayer tel quel
    stRender();
  };
  const fresh = async () => { try { const m = await call('configModel', { kind: 'backends.yaml' }); ST.mtime = m.mtime; ST.exists = m.exists; } catch (e) { /* relu au rechargement */ } };
  for (const name of rm) {
    let r;
    try { r = await call('userBackendRemove', { name }); }
    catch (e) { ST.result = { problems: [{ severity: 'error', message: stErrText(e) }], refused: true }; stRenderFoot(); return; }
    if (!r || r.ok === false) { ST.result = { problems: [{ severity: 'error', message: 'backend « ' + name + ' » : ' + ((r && r.msg) || 'suppression refusée') }], refused: true }; stRenderFoot(); return; }
    await fresh();
  }
  if (!ch.length && !news.length && rm.length) { const pg = ST.page; await stLoad(); ST.page = pg; ST.result = { saved: true, note: '', warn: '', problems: [] }; stRender(); stPoll(); return; }
  if (ch.length) {
    let r;
    try { r = await call('configApply', { kind: 'backends.yaml', path: '', mtime: ST.mtime, changes: ch }); }
    catch (e) { ST.result = { problems: [{ severity: 'error', message: stErrText(e) }], refused: true }; stRenderFoot(); return; }
    if (r.conflict) { ST.result = { conflict: true, mtime: r.mtime }; stRenderFoot(); return; }
    if (r.invalid) { ST.result = { problems: r.problems || [], refused: true }; stRenderFoot(); return; }
    restart = Array.isArray(r.restart) ? r.restart : []; // #438 : projets en marche concernés (user-resources.md §5)
    await reload(news);
  }
  const added = [], warns = [];
  for (const b of news) {
    const v = stBackendValue(b); v.name = b.name;
    const sc = b._secrets || {}, secrets = {};
    if (b.type === 'k8s') secrets.kubeconfig = sc.kubeconfig || '';
    else if (b.tls && b.tls.enabled) secrets.tls = { ca: sc.ca || '', cert: sc.cert || '', key: sc.key || '' };
    let r;
    try { r = await call('userBackendAdd', { backend: v, secrets, mtime: ST.exists ? ST.mtime : '' }); }
    catch (e) { await refuse(b, { msg: stErrText(e) }, added); return; }
    if (!r || r.ok === false) { await refuse(b, r || {}, added); return; }
    added.push(b); for (const w of r.warnings || []) warns.push(w);
    await fresh();
  }
  const pg = ST.page; await stLoad(); ST.page = pg; ST.fieldErr = null;
  ST.result = { saved: true, note: '', warn: warns.join(' · '), problems: [], restart };
  ST.ur = null; stRender(); stPoll();
}

async function stSave() {
  if (stIsPj(ST.page)) return pjSave();
  if (docOfPage()) return docSave(docOfPage());
  if (urUidChanged() && ST.ur) return urConfirm(() => stSaveUser()); // #438 : changement d'uid : confirmation (backends, projets en marche, durée)
  return stSaveUser();
  const ch = stBuildChanges();
  if (!ch.length) return;
  let r;
  try { r = await call('configApply', { kind: 'backends.yaml', path: '', mtime: ST.mtime, changes: ch }); } catch (e) { return; }
  if (r.conflict) { ST.result = { conflict: true, mtime: r.mtime }; stRenderFoot(); return; }
  if (r.invalid) { ST.result = { problems: r.problems || [] }; stRenderFoot(); return; }
  const keep = { page: ST.page };
  await stLoad();
  ST.page = keep.page;
  ST.result = { saved: true, note: r.note || '', warn: r.warn || '', problems: (r.problems || []).filter((p) => p.severity !== 'error') };
  stRender();
  stPoll();
}

async function stText(kind, space) {
  if (stDirty() && !confirm('Abandonner les modifications non enregistrées de cette fenêtre ?')) return;
  const project = ST.project, from = ST.page;
  // l'éditeur peut être indisponible dans cet espace : message propre dans la fenêtre des réglages, jamais d'exception ni de fenêtre perdue
  try { await call('configFiles', { path: project || '' }); } catch (e) { flash('⚠ Éditeur JSON : ' + stErrText(e)); return; }
  stClose(true);
  try { await configEditor(project, kind || '', space); } catch (e) { flash('⚠ Éditeur JSON : ' + stErrText(e)); await openSettings(project, from); return; } // fenêtre des réglages rouverte : jamais perdue
  CE.fromPage = from; // retour « ← Réglages » sur la rubrique d'où l'on vient
}

// confirmation intégrée à la fenêtre des réglages (composant accDialog) : jamais de confirm() natif, qui bloque la page
function stAsk(text, okLabel, fn) {
  accDialog('Confirmation', (c) => { c.body.appendChild(el('p', '', text)); c.ok(okLabel || 'Supprimer', 'danger', async () => fn()); }); // la promesse de l'action est attendue : boîte ouverte pendant l'action, erreur affichée dans la boîte (accDialog)
}
// Saisies en cours des encadrés ssh / kubeconfig : mémoire de la page seulement (ni ST, ni prefs, ni journal), le
// temps que la fiche soit reconstruite (stPoll) ; effacées à l'envoi (finally), à Annuler et à la fermeture.
const STKEEP = new Map();
function stKeep(key, ta) {
  if (STKEEP.has(key)) ta.value = STKEEP.get(key);
  ta.addEventListener('input', () => { if (ta.value) STKEEP.set(key, ta.value); else STKEEP.delete(key); });
  return ta;
}
function stKeepClear(prefix) { for (const k of [...STKEEP.keys()]) if (!prefix || k.startsWith(prefix)) STKEEP.delete(k); }
function stClose(force) {
  stKeepClear();
  if (!force && stDirty() && !confirm('Fermer sans enregistrer ? Les modifications seront perdues.')) return;
  stWipe(null); ST.draft = null; ST.orig = null; ST.model = null; ST.tls = null; ST.fieldErr = null; ST.result = null; ST.pj = null; ST.docs = {}; // plus aucun secret collé en mémoire
  ST.on = false; ST.ur = null; clearTimeout(ST.timer);
  $('modalbox').classList.remove('wide');
  $('modalbox').querySelectorAll('textarea,input').forEach((x) => { x.value = ''; }); // aucun texte collé ne reste dans la page masquée
  $('modalbox').textContent = '';
  closeModal();
}

// ── Petits éléments de formulaire ──────────────────────────────────────────
function stInput(val, on, ph, cls) {
  const i = el('input', 'stin' + (cls ? ' ' + cls : '')); i.type = 'text'; i.value = val == null ? '' : val; i.spellcheck = false;
  if (ph) i.placeholder = ph;
  i.addEventListener('input', () => { on(i.value); stEdited(); stRenderFoot(); });
  return i;
}
function stSelect(val, opts, on) {
  const s = el('select', 'stin');
  for (const [v, t] of opts) { const o = el('option', '', t); o.value = v; s.appendChild(o); }
  s.value = val || ''; s.addEventListener('change', () => { on(s.value); stEdited(); stRenderFoot(); });
  return s;
}
function stCheck(on, text, fn) {
  const l = el('label', 'stchk'); const c = el('input'); c.type = 'checkbox'; c.checked = !!on;
  c.addEventListener('change', () => { stEdited(); fn(c.checked); });
  l.append(c, el('span', '', text)); return l;
}
function stArea(val, on, rows, ph) {
  const t = el('textarea', 'stin stta'); t.rows = rows || 3; t.value = val || ''; t.spellcheck = false;
  if (ph) t.placeholder = ph;
  t.addEventListener('input', () => { on(t.value); stEdited(); stRenderFoot(); });
  return t;
}
// fmap : libellé de ligne → champ du contrat (`field` d'un refus) ; le champ fautif est mis en évidence avec son message (#257)
const ST_FIELDS = { Nom: 'name', Type: 'type', Adresse: 'host', Volume: 'volume', Namespace: 'namespace', PVC: 'pvc', 'Options du pod': 'pod' };
function stForm(rows, fmap) {
  const f = el('div', 'stform'), fe = ST.fieldErr, cur = ST.draft && ST.draft.backends[ST.sel.backend];
  for (const [label, node, hint] of rows) {
    f.appendChild(el('label', '', label));
    f.appendChild(node);
    const bad = !!(fe && fmap && fmap[label] && fe.field === fmap[label] && fe.ref === cur);
    if (bad) { node.classList.add('bad'); f.appendChild(el('span')); f.appendChild(el('span', 'hint t-red fielderr', '✗ ' + fe.msg)); }
    if (hint) { f.appendChild(el('span')); f.appendChild(el('span', 'hint', hint)); }
  }
  return f;
}
function stBox(title, body, extra) {
  const b = el('div', 'stbox'); const h = el('div', 'bh'); h.append(el('span', '', title), el('span', 'sp'));
  if (extra) h.append(extra);
  b.append(h, body); body.classList.add('bb'); return b;
}
const stBtn = (t, fn, cls, r1) => { const b = el('button', 'btn sm' + (cls ? ' ' + cls : ''), t); b.onclick = fn; return r1 ? r1Gate(b, r1) : b; };

function stRenderPage(soft) {
  const p = $('stpg'); if (!p) return;
  // rafraîchissement doux (états reçus) : ne pas écraser une saisie en cours
  if (soft && p.contains(document.activeElement) && /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName)) return;
  const top = p.scrollTop;
  if (soft && typeof eyesShown === 'function' && eyesShown()) return; // valeur révélée : rafraîchissement doux ignoré
  if (typeof eyesHide === 'function') eyesHide(); // #227 : changement de rubrique / nouveau rendu = valeurs re-masquées
  p.textContent = '';
  if (ST.loading && stEditable()) { p.appendChild(el('p', 'dim', 'Chargement…')); return; }
  if (!ST.draft && stEditable()) { p.appendChild(el('div', 't-red', 'Lecture impossible : ' + ((ST.loadProblems[0] || {}).message || 'erreur') + ' — utiliser « Éditer en JSON ».')); return; }
  const fn = { backends: stPageBackends, pools: stPagePools, defauts: stPageDefaults, launcher: stPageConf, plateforme: stPageConf, comptes: stPageComptes, conteneurs: stPageEnv, poste: stPageHub, maquettes: stPageMaq, web: stPageWeb, 'pj-aff': stPageProjet, 'pj-exe': stPageProjet, 'pj-env': stPageProjet }[ST.page];
  fn(p);
  p.scrollTop = top;
}

// ── Backends ───────────────────────────────────────────────────────────────
// États d'un backend (#259, contrat §10) : texte et ton par état, d'après `state` ; sans `state` (admin, ancien serveur) : ok / text comme avant.
const ST_STATE_VIEW = {
  unreachable: (s) => ['t-yellow', '⊘ injoignable' + (s.since ? stDepuis(s.since) : '')],
  forbidden: () => ['t-yellow', '⚠ identifiants à renouveler'],
  degraded: (s) => ['t-yellow', '⚠ ' + (s.reason || 'droits insuffisants')],
  refused: (s) => ['t-yellow', s.reason === 'shared' ? '⚠ volume non partagé' : '⚠ ' + (s.reason || 'ssh interdit en mode serveur')], // v7.2.0 : pool au volume non partagé (§10)
  paused: () => ['t-dim', '⏸ en pause'],
};
// ── Compagnon de fichiers (v7.2.0, #363 ; contrat §4 bis ; maquette M1 B) ──
const stCompanionOn = (s) => !!(s && s.companion && s.companion.state === 'running');
const stCompanionCrash = (s) => !!(s && s.companion && s.companion.state === 'error' && s.companion.kind === 'crashloop'); // tué / redémarré en boucle (OOMKilled…)
function stCompanionDot(s) {
  if (stCompanionOn(s)) { const d = el('span', 't-green', ' 📂'); d.title = 'compagnon de fichiers en marche'; return d; }
  if (stCompanionCrash(s)) { const d = el('span', 't-red', ' 📂'); d.title = s.companion.msg || 'compagnon de fichiers en erreur'; return d; }
  return null;
}
function stCompanionRow(b) {
  const st = ST.states[b._orig] || {}, c = st.companion, box = el('div');
  if (st.state === 'refused' && st.reason === 'shared') { box.appendChild(el('span', 'dim', '— non créé (backend refusé)')); return box; }
  if (!c || c.state === 'absent') { box.appendChild(el('span', 'dim', '— pas encore créé (au premier projet)')); return box; }
  const img = (c.image ? ' ' + c.image : '') + (c.machine ? ' · machine ' + c.machine : ''), gitMissing = (c.missing || []).includes('git');
  let tone = 't-green', txt = '● en marche', extra = '';
  if (c.state === 'starting') {
    tone = 'dim'; txt = c.phase === 'tools' ? '⏳ installation des outils standard…' : '⏳ démarrage…'; extra = img + (c.phase === 'tools' ? ' · tmux git curl sudo gh · même installation que le démarrage des projets' : '');
    if (c.msg) { tone = 't-yellow'; extra += ' · ' + c.msg; } // ex. état du pod illisible : vérifie le droit « get pods »
  }
  else if (c.state === 'paused') { tone = 'dim'; txt = '⏸ en pause'; extra = img; }
  else if (c.state === 'error') {
    tone = 't-yellow';
    // « outils » : outils standard absents (missing : git, tmux…) ≠ prérequis d'image absent (missing vide, msg « outils manquants : setpriv ») ; jamais de doublon avec msg
    txt = c.kind === 'tools' ? '⚠ ' + ((c.missing || []).length ? 'outils standard non installés : ' + c.missing.join(', ') : (c.msg || 'outils manquants')) : '✗ ' + (c.msg || 'compagnon en erreur');
    const rin = c.retryAt ? Math.max(1, Math.round((Date.parse(c.retryAt) - Date.now()) / 60000)) : 0; // minutes avant le nouvel essai des outils
    extra = (rin && !isNaN(rin) ? ' · nouvel essai dans ' + rin + ' min' : '') + (gitMissing ? ' · réglages possibles ; suppression des projets refusée tant que git manque' : '');
  } else extra = img + ((c.missing || []).length ? ' · manque : ' + c.missing.join(', ') : ' · git ✓') + (c.since && stDepuis(c.since) ? ' ·' + stDepuis(c.since) : '');
  box.appendChild(el('span', tone, txt));
  if (extra) box.appendChild(el('span', 'dim', ' ' + extra));
  const rb = stBtn('↻ Recréer', () => stCompanionRecreate(b, rb), 'sm');
  rb.title = 'drain des opérations en cours, puis recréation du compagnon ; le stockage n\'est pas touché';
  box.append(' ', rb);
  return box;
}
async function stCompanionRecreate(b, btn) {
  btn.disabled = true; btn.textContent = '↻ Recréation…';
  let r; try { r = await call('backendCompanionRecreate', { backend: b._orig }); } catch (e) { r = { ok: false, msg: stErrText(e) }; }
  if (r && r.ok === false) flash('⚠ ' + (r.msg || 'recréation refusée'));
  try { const q = await call('backendStates'); ST.states = q.states || ST.states; } catch (e) { /* le prochain sondage relira */ }
  if (ST.on) stRenderPage();
}
// « depuis … » : jamais pendu (date illisible → rien) ni « depuis à l'instant » (moins de 2 min → « depuis moins de 2 min »)
function stDepuis(iso) {
  const a = fmtAge(iso); if (!a) return '';
  return a === 'à l\'instant' ? ' depuis moins de 2 min' : ' depuis ' + a.replace('il y a ', '');
}
function stStateCell(name) {
  const s = ST.states[name];
  if (!s) return el('span', 'dim', '…');
  if (s.pending) return el('span', 'dim', '… test en cours');
  const view = s.state && s.code !== 'secret_missing' && ST_STATE_VIEW[s.state]; // un secret manquant garde son texte nommé (kubeconfig / certificats à coller), même classé « forbidden »
  if (view) {
    const [tone, txt] = view(s), c = el('span', tone, txt);
    { const pd = stCompanionDot(s); if (pd) c.appendChild(pd); } // M1 B
    c.title = [s.reason === 'shared' ? s.text : s.reason, (s.machines || []).map((m) => m.name + ' : ' + (m.state || '') + (m.reason ? ' (' + m.reason + ')' : '')).join(' ; ')].filter(Boolean).join(' — ') || txt;
    return c;
  }
  // espace utilisateur : l'état « ok » n'a pas de champ ok/text (contrat §10) ; jamais une cellule « ⚠ » vide : la cause (texte, raison, compagnon) ou l'état
  const good = s.ok === true || s.state === 'ok', why = s.text || s.reason || (s.companion && s.companion.msg) || '';
  const c = el('span', good ? 't-green' : 't-yellow', (good ? '● ' : '⚠ ') + (s.text || (good ? 'ok' : (why || s.state || 'état inconnu'))));
  c.title = why || (good ? 'ok' : (s.state || '')); // texte complet en infobulle (la cellule le coupe par « … »)
  { const pd = stCompanionDot(s); if (pd) c.appendChild(pd); } // M1 B
  return c;
}
function stAddr(b) { return b.host || (b.hosts && b.hosts.length ? b.hosts.join(', ') : '') || (b.type === 'k8s' ? ([b.context, b.namespace].filter(Boolean).join(' / ') || (ST.model && ST.model.inCluster ? '(pod du launcher)' : '')) : (b.type === 'host' ? '' : '(local)')); }

function stPageBackends(p) {
  const d = ST.draft;
  p.append(el('h4', '', 'Backends'), el('p', 'ex', 'Où s\'exécutent les projets : sur l\'hôte, dans un conteneur local ou distant, ou dans un pod Kubernetes.'));
  const split = el('div', 'stsplit'); p.appendChild(split);
  const left = el('div', 'stleft'); split.appendChild(left);
  const t = el('table', 'sttable'); const hr = el('tr');
  for (const h of ['Nom', 'Type', 'Adresse', 'Pool', 'État']) hr.appendChild(el('th', '', h));
  t.appendChild(hr);
  if (ST.sel.backend >= d.backends.length) ST.sel.backend = Math.max(0, d.backends.length - 1);
  d.backends.forEach((b, i) => {
    const r = el('tr', i === ST.sel.backend ? 'on' : '');
    const n = el('td', 'm', b.name || '(sans nom)');
    if (d.defaults.backend && d.defaults.backend === b.name) n.appendChild(el('span', 'pill', 'défaut'));
    r.append(n, el('td', '', b.type), (() => { const c = el('td', 'm sta', stAddr(b)); c.title = stAddr(b); return c; })(), el('td', 'm', b.pool || ''), el('td'));
    r.lastChild.className = 'stst'; r.lastChild.appendChild(b._orig ? stStateCell(b._orig) : el('span', 'dim', 'nouveau'));
    r.onclick = () => { stKeepClear(); ST.sel.backend = i; stWipe(d.backends[i]); ST.fieldErr = null; ST.test = null; stRenderPage(); };
    t.appendChild(r);
  });
  left.appendChild(t);
  const bar = el('div', 'stbar');
  bar.append(stBtn('+ Ajouter', () => { stEdited(); d.backends.push({ name: stUniqueName('nouveau', d.backends), type: 'docker' }); ST.sel.backend = d.backends.length - 1; stWipe(d.backends[ST.sel.backend]); ST.test = null; stRenderPage(); stRenderFoot(); }),
    stBtn('Dupliquer', () => {
      const b = d.backends[ST.sel.backend]; if (!b || b.implicit) return;
      stEdited();
      const c = stClone(b); delete c._orig; delete c.implicit; delete c._secrets; c.name = stUniqueName(b.name + '-copie', d.backends);
      d.backends.push(c); ST.sel.backend = d.backends.length - 1; ST.test = null; stRenderPage(); stRenderFoot();
    }),
    stBtn('Supprimer', () => {
      const b = d.backends[ST.sel.backend]; if (!b || b.implicit) return;
      const isDef = !!b.name && d.defaults.backend === b.name;
      stAsk('Supprimer le backend « ' + b.name + ' » ?' + (isDef ? ' C\'est le backend par défaut : il sera retiré des défauts dans le même enregistrement.' : ''), 'Supprimer', () => {
        stEdited();
        if (isDef) d.defaults.backend = '';
        d.backends.splice(ST.sel.backend, 1); ST.test = null; stRenderPage(); stRenderFoot();
      });
    }, 'dg'));
  left.appendChild(bar);
  const b = d.backends[ST.sel.backend];
  if (b) split.appendChild(stBackendForm(b));
}

function stUniqueName(base, list) {
  let n = base, i = 2;
  while (list.some((x) => x.name === n)) n = base + '-' + i++;
  return n;
}

// champ R1 de backends.yaml (grisé quand le serveur l'indique : access.backendsAdminFields)
const r1Adm = (x) => { if (r1Admin()) { x.disabled = true; x.classList.add('r1off'); x.title = R1_TIP; } return x; };
function stBackendForm(b) {
  const d = ST.draft;
  const body = el('div');
  if (b.implicit) { body.appendChild(el('p', 'note', 'Backend « host » implicite (Windows) : exécution directe sur le poste, rien à régler.')); return stBox(b.name, body); }
  const rename = (v) => {
    const old = b.name;
    b.name = v;
    if (d.defaults.backend === old) d.defaults.backend = v;
  };
  const rows = [['Nom', stInput(b.name, rename)]];
  const typeSel = stSelect(b.type, stTypes().map((x) => [x, x]), (v) => { b.type = v; ST.test = null; stRenderPage(); });
  if (r1Admin()) { const oh = [...typeSel.options].find((o) => o.value === 'host'); if (oh && b.type !== 'host') { oh.disabled = true; oh.title = R1_TIP; } else if (b.type === 'host') { typeSel.disabled = true; typeSel.title = R1_TIP; } }
  // espace utilisateur : le type d'un backend ENREGISTRÉ ne change pas (un kubeconfig ou des certificats ne se déposent que sur un backend
  // déjà du bon type, et un k8s sans kubeconfig est refusé : c'était l'impasse « enregistrer d'abord / déposer d'abord ») ; on ajoute un nouveau backend
  if (b._orig) { typeSel.disabled = true; typeSel.title = 'le type d\'un backend enregistré ne change pas : ajoute un nouveau backend'; }
  const typeRow = ['Type', typeSel, b._orig ? 'le type d\'un backend enregistré ne change pas : « + Ajouter » pour en créer un d\'un autre type (kubeconfig ou TLS collés avec la fiche)' : ''];
  rows.push(typeRow);
  // « En pause » (#259, espace utilisateur) : backend éteint volontairement — plus de sondage, de découverte, d'alerte ni de reprise de terminal ; rien n'est arrêté ni supprimé
  rows.push(['En pause', stCheck(b.paused === true, 'mettre ce backend en pause', (v) => { stEdited(); b.paused = v ? true : false; stRenderPage(); stRenderFoot(); }), b.paused ? 'backend en pause : aucun sondage ni alerte ; reprends-le en décochant, un sondage repart aussitôt' : 'à cocher quand tu éteins ce backend volontairement : évite l\'alerte « injoignable » ; rien n\'est arrêté ni supprimé']);
  const t = b.type;
  const adm = stAdmin(); // UNE fiche : les champs ci-dessous marqués `adm` sont des CAPACITÉS en plus (ssh, groupe de serveurs, contexte, stockage partagé, volumes, répartition), jamais un chemin parallèle
  const podOpts = (x) => (adm ? r1Adm(x) : x);
  if (t === 'podman' || t === 'docker' || t === 'ssh') {
    // une adresse, un POOL (#285 : l'adresse est alors un modèle dont « {} » est la machine) ; capacité admin : + groupe de serveurs et ssh
    const mode = b.pool ? 'pool' : (adm && b.hosts && b.hosts.length) ? 'groupe' : 'adresse';
    const m = el('span', 'stmode');
    for (const [v, txt] of [['adresse', 'une adresse']].concat(adm ? [['groupe', 'groupe']] : [], [['pool', 'pool']])) {
      const l = el('label', 'stchk'); const r = el('input'); r.type = 'radio'; r.name = 'stmode'; r.checked = mode === v;
      r.onchange = () => {
        stEdited();
        if (v === 'adresse') { if (adm) b.hosts = []; b.pool = ''; }
        else if (v === 'groupe') { b.host = ''; b.pool = ''; if (!b.hosts || !b.hosts.length) b.hosts = ['']; }
        else { if (adm) b.host = ''; b.hosts = []; if (!b.pool) b.pool = (d.pools[0] || {}).name || ''; }
        stRenderPage(); stRenderFoot();
      };
      l.append(r, el('span', '', txt)); m.appendChild(l);
    }
    rows.push(['Serveurs', m]);
    if (mode === 'groupe') rows.push(['Serveurs du groupe', stArea((b.hosts || []).join('\n'), (v) => { b.hosts = stLines(v); }, 3), 'un par ligne ; le moins chargé reçoit le conteneur']);
    else if (mode === 'pool') {
      rows.push(['Pool', stSelect(b.pool, d.pools.map((x) => [x.name, x.name]), (v) => { b.pool = v; }), adm ? 'machines du pool : voir la rubrique Pools' : (d.pools.length ? 'machines du pool : voir la rubrique Pools' : 'aucun pool : crée-en un dans la rubrique Pools')]);
      if (!adm) rows.push(['Adresse (modèle)', stInput(b.host, (v) => { b.host = v; }, 'tcp://{}:2376'), '« {} » = la machine du pool ; mêmes certificats TLS et même volume sur chaque machine']);
    } else if (adm) rows.push([t === 'ssh' ? 'Destination' : 'Adresse', stInput(b.host, (v) => { b.host = v; }, t === 'ssh' ? 'utilisateur@hôte' : 'tcp://hôte:port ou ssh://utilisateur@hôte'),
      t === 'ssh' ? 'utilisateur@hôte' : 'tcp://hôte:port ou ssh://utilisateur@hôte ; vide : démon local']);
    else rows.push(['Adresse', stInput(b.host, (v) => { b.host = v; }, 'tcp://hôte:port'), 'tcp://hôte:port (Internet public) ; ssh et unix:// sont interdits en mode serveur']);
    if (adm && t === 'ssh') {
      rows.push(['Moteur', stSelect(b.engine || 'podman', [['podman', 'podman'], ['docker', 'docker']], (v) => { b.engine = v; })]);
      rows.push(['Adresse du démon', stInput(b.engine_host, (v) => { b.engine_host = v; }), 'adresse du démon vu depuis le serveur ; facultatif']);
    } else if (adm) rows.push(['Contexte ' + t, stInput(b.context, (v) => { b.context = v; }, '(aucun)')]);
    if (adm) rows.push(['Stockage partagé', stArea((b.shared || []).join('\n'), (v) => { b.shared = stLines(v); }, 2), 'racines vues à l\'identique par le launcher et le serveur ; une par ligne']);
    else rows.push(['Volume', stInput(b.volume, (v) => { b.volume = v; }, 'projets-alice'), 'volume existant de l\'hôte ; un dossier par projet, .claude partagé']);
  } else if (t === 'k8s') {
    // launcher dans un pod (#168) : sans contexte, le ServiceAccount du pod ; sans namespace, celui du pod
    const ic = !!(ST.model && ST.model.inCluster), pns = (ST.model && ST.model.podNamespace) || '';
    if (adm) rows.push(['Contexte', r1Adm(stInput(b.context, (v) => { b.context = v; }, ic ? 'ServiceAccount du pod' : '')), ic ? 'vide : le launcher utilise le ServiceAccount de son pod (pas de kubeconfig)' : '']);
    if (adm) rows.push(['Namespace', r1Adm(stInput(b.namespace, (v) => { b.namespace = v; }, ic ? (pns ? 'namespace du pod : ' + pns : 'namespace du pod') : '')), ic ? 'vide : namespace du pod du launcher (et non « default »)' : '']);
    else rows.push(['Namespace', stInput(b.namespace, (v) => { b.namespace = v; }, 'claude-alice'), 'obligatoire : le namespace de ton cluster où tourneront les projets']);
    rows.push(['PVC', stInput(b.pvc, (v) => { b.pvc = v; }, 'projets-alice'), adm ? 'PVC existant du namespace (RWX), monté en sous-dossiers par projet ; facultatif pour l\'admin (voir Volumes)' : 'PVC existant du namespace, en RWX ; un dossier par projet, .claude partagé']);
    if (adm) {
      rows.push(['Volumes', r1Adm(stArea(Object.entries(b.volumes || {}).map(([k, v]) => k + '=' + v).join('\n'), (v) => {
        const o = {}; for (const l of stLines(v)) { const i = l.indexOf('='); if (i > 0) o[l.slice(0, i).trim()] = l.slice(i + 1).trim(); }
        b.volumes = o;
      }, 3)), 'racine=PVC, une par ligne']);
      rows.push(['Répartition', stCheck(b.spread, 'répartir les pods sur les nœuds', (v) => { b.spread = v; stRenderFoot(); })]);
    }
    rows.push(['Options du pod', podOpts(stArea(b.pod && Object.keys(b.pod).length ? JSON.stringify(b.pod, null, 2) : '', (v) => {
      b._podErr = '';
      if (!v.trim()) { b.pod = {}; return; }
      try { const o = JSON.parse(v); if (typeof o !== 'object' || Array.isArray(o)) throw new Error('un objet est attendu'); b.pod = o; } catch (e) { b._podErr = e.message; }
    }, 5, '{ "nodeSelector": { … } }')), adm ? 'objet JSON (nodeSelector, tolerations, resources…)' : 'objet JSON : resources, nodeSelector, affinity']);
  }
  if (b._orig && (t === 'k8s' || t === 'podman' || t === 'docker')) rows.push(['Compagnon', stCompanionRow(b), 'lit et écrit les fichiers des projets (réglages), vérifie (git) et supprime leurs dossiers ; jamais de démarrage du projet']);
  rows.push(['', stCheck(d.defaults.backend === b.name && !!b.name, 'backend par défaut', (v) => { if (v) d.defaults.backend = b.name; else if (d.defaults.backend === b.name) d.defaults.backend = ''; stRenderFoot(); })]);
  body.appendChild(stForm(rows, ST_FIELDS));
  { const rs = b._orig && ST.states[b._orig]; if (rs && rs.state === 'refused' && rs.reason === 'shared') body.appendChild(el('div', 'stwarn', '✗ Backend refusé' + (rs.since ? stDepuis(rs.since) : '') + ' : ' + (rs.text || 'volume non partagé') + ' Ses projets restent intacts (rien n\'est arrêté ni supprimé) ; seul « Fermer » reste permis. Ouvrir, réglages, création et suppression sont refusés. Après correction, « Tester » lève le refus.')); }
  { const sm = b._orig && ST.secretsMissing && ST.secretsMissing[b._orig]; if (sm) body.appendChild(el('div', 'stwarn', '⚠ ' + String(sm))); } // secret manquant : dit clairement, avec où le déposer
  // identifiants (#194, #193) : juste sous les champs de connexion ; le coffre exige un backend déjà déclaré
  if (!b._orig && (t === 'k8s' || t === 'podman' || t === 'docker')) { // création atomique : secrets collés dans la fiche (#257)
    body.appendChild(stDraftSecrets(b));
    if (t !== 'k8s') for (const w of stWarns(b)) body.appendChild(el('div', 'stwarn', '⚠ ' + w));
  } else if (t === 'podman' || t === 'docker') {
    body.appendChild(b.name && b._orig ? stTlsBox(b) : stSecretWait(b, 'tls'));
    for (const w of stWarns(b)) body.appendChild(el('div', 'stwarn', '⚠ ' + w));
  } else if (t === 'ssh' || t === 'k8s') body.appendChild(b.name && b._orig ? (t === 'ssh' ? stSshBox(b) : stKubeBox(b)) : stSecretWait(b, t));
  // test par étapes (jusqu'à 45 s : état « en cours »)
  const test = el('button', 'btn sm pri', ST.test && ST.test.running && ST.test.name === b.name ? 'Test en cours…' : 'Tester');
  test.disabled = !!(ST.test && ST.test.running);
  const draftUser = !b._orig; // brouillon : rien à tester avant l'enregistrement (la raison est affichée)
  if (draftUser) { test.disabled = true; test.title = 'Enregistre le backend pour pouvoir le tester'; }
  test.onclick = () => stTest(b);
  const out = el('div', 'sttests'); out.id = 'sttests';
  stFillTests(out, b);
  if (draftUser) { out.classList.remove('hidden'); out.appendChild(el('div', 'dim', 'Enregistre le backend pour pouvoir le tester.')); }
  body.appendChild(out);
  return stBox(b.name || '(sans nom)', body, test);
}

function stSecretWait(b, t) {
  const box = el('div', 'stbox stssh'); const h = el('div', 'bh');
  h.append(el('span', '', t === 'ssh' ? '🔑 Identifiants ssh' : t === 'tls' ? '🔐 TLS' : '🔑 Kubeconfig'));
  const bb = el('div', 'bb', b.name ? 'Enregistrez d\'abord le backend (bouton Enregistrer en bas de la fenêtre) : le coffre n\'accepte que les backends déclarés.' : 'Nommez puis enregistrez d\'abord le backend : le coffre n\'accepte que les backends déclarés.');
  box.append(h, bb); return box;
}
// L'encadré est reconstruit par stRenderPage (stPoll, saisies) : les appels asynchrones ne gardent jamais une
// boîte en main, ils retrouvent la boîte courante (id) et le backend sélectionné.
function stSecretRefresh(kind) {
  const box = $('st' + kind + 'box'), b = ST.draft && ST.draft.backends[ST.sel.backend];
  if (!box || !b || !ST[kind] || ST[kind].name !== b.name) return;
  ({ ssh: stSshFill, kube: stKubeFill, tls: stTlsFill })[kind](b, box);
}

// ── Identifiants ssh d'un backend (#194) : clé et empreinte de l'hôte, coffre du launcher ──
// État propre à l'encadré (ST.ssh), reconstruit seul : une saisie en cours n'est jamais écrasée.
// La clé privée n'est jamais affichée ni relue ; son champ est vidé après l'enregistrement.
function stSshBox(b) {
  const box = el('div', 'stbox stssh'); box.id = 'stsshbox';
  if (!ST.ssh || ST.ssh.name !== b.name) { ST.ssh = { name: b.name, info: null, edit: false, scan: null, msg: '', err: '', busy: false, loading: true }; stSshLoad(b); }
  stSshFill(b, box);
  return box;
}
async function stSshLoad(b) {
  const S2 = ST.ssh;
  try { S2.info = await call('backendSecretGet', { backend: b.name }); } catch (e) { S2.err = e.message; }
  S2.loading = false;
  if (ST.ssh === S2) stSecretRefresh('ssh');
}
// ── Kubeconfig d'un backend k8s (#193) : même principe que l'encadré ssh ──
// Contenu jamais affiché ni relu ; champ vidé après l'envoi. Le choix « kubeconfig: true » et du contexte
// passe par le brouillon (enregistré avec le reste de la fiche).
function stKubeBox(b) {
  const box = el('div', 'stbox stssh'); box.id = 'stkubebox';
  if (!ST.kube || ST.kube.name !== b.name) { ST.kube = { name: b.name, info: null, edit: false, msg: '', err: '', busy: false, loading: true }; stKubeLoad(b); }
  stKubeFill(b, box);
  return box;
}
async function stKubeLoad(b) {
  const K = ST.kube;
  try { K.info = await call('backendSecretGet', { backend: b.name }); } catch (e) { K.err = e.message; }
  K.loading = false;
  if (ST.kube === K) stSecretRefresh('kube');
}
function stKubeFill(b, box) {
  const K = ST.kube, i = K.info || {};
  box.textContent = '';
  const h = el('div', 'bh'); h.append(el('span', '', '🔑 Kubeconfig'), el('span', 'dim', ' — coffre du launcher, hors partage'));
  const bb = el('div', 'bb');
  const redo = () => stSecretRefresh('kube');
  const act = async (fn) => {
    if (K.busy) return; K.busy = true; K.err = ''; K.msg = ''; K.warns = []; redo();
    try { await fn(); } catch (e) { K.err = e.message; }
    K.busy = false;
    try { K.info = await call('backendSecretGet', { backend: b.name }); } catch (e) { /* conservé */ }
    if (ST.kube === K) { redo(); stRenderFoot(); }
  };
  const isPath = typeof b.kubeconfig === 'string';
  const when = (t) => (t ? ' · modifié le ' + new Date(t).toLocaleString('fr-FR') + ' (source non vérifiée : adresse transmise par l\'ingress, X-Forwarded-For)' : '');
  if (K.loading) bb.appendChild(el('div', 'dim', 'lecture du coffre…'));
  else {
    const st = el('div');
    if (isPath) st.append(el('span', 'm', 'chemin : ' + b.kubeconfig), el('span', 'dim', '  (fichier du poste, jamais relu ici)'));
    else if (i.hasKubeconfig) st.append(el('span', 't-green', 'déposé'), el('span', 'dim', ' (contenu jamais affiché)' + when(i.kubeconfigModified)), b.kubeconfig ? el('span') : el('span', 't-orange', ' · non activé : enregistrer la fiche'));
    else if (!stAdmin()) st.append(el('span', 't-orange', 'obligatoire : colle le kubeconfig de ton cluster (jamais le ServiceAccount du launcher)'));
    else st.append(el('span', 'dim', 'aucun : kubectl utilise le contexte du poste ou le ServiceAccount du pod'));
    bb.appendChild(st);
    const ctxs = i.kubeContexts || [];
    if (ctxs.length && i.hasKubeconfig && !isPath) {
      bb.appendChild(stForm([['Contexte', r1Adm(stSelect(b.context || '', [['', '(contexte courant du fichier)']].concat(ctxs.map((c) => [c, c])), (v) => { b.context = v; })), 'contextes du kubeconfig déposé']]));
    }
    if (!K.edit) {
      const bar = el('div', 'stbar');
      bar.append(stBtn(i.hasKubeconfig || isPath ? 'Remplacer' : 'Déposer un kubeconfig', () => { K.edit = true; K.msg = ''; redo(); }, '', 'backendSecretSet'));
      if (i.hasKubeconfig) bar.append(stBtn('Supprimer', () => { stAsk('Supprimer le kubeconfig du backend « ' + b.name + ' » ?', 'Supprimer', () => act(async () => { await call('backendSecretDelete', { backend: b.name, what: 'kubeconfig' }); if (b.kubeconfig === true) { delete b.kubeconfig; b.context = ''; } K.msg = 'kubeconfig supprimé : enregistrer la fiche'; })); }, 'dg', 'backendSecretDelete'));
      bb.appendChild(bar);
    } else {
      const ta = el('textarea', 'stin stta'); ta.rows = 6; ta.spellcheck = false; ta.autocomplete = 'off'; ta.placeholder = 'apiVersion: v1\nkind: Config\n…'; stKeep('kube:' + b.name, ta);
      const file = el('input'); file.type = 'file';
      file.onchange = () => { const f = file.files[0]; if (f) f.text().then((t) => { ta.value = t; }); };
      const hintKc = 'formes *-data seulement (pas d\'exec, de chemins de fichiers ni de auth-provider) ; jamais relu après l\'envoi';
      if (!stAdmin()) { ta.rows = 10; ta.placeholder = 'apiVersion: v1\nkind: Config\n…   (colle le contenu ; formes *-data seulement, pas d\'exec ni de chemins)'; bb.appendChild(stForm([['Contenu', ta, hintKc + ' ; 64 Kio au plus']])); } // collage seulement : aucun chemin local (#257)
      else bb.appendChild(stForm([['Fichier', file, 'ou coller le contenu ci-dessous'], ['Contenu', ta, hintKc]]));
      const bar = el('div', 'stbar');
      bar.append(stBtn('Enregistrer', () => act(async () => {
        let r;
        try { r = await call('backendSecretSet', { backend: b.name, kubeconfig: ta.value }); }
        finally { ta.value = ''; file.value = ''; stKeepClear('kube:' + b.name); }
        if (r.ok) { K.warns = r.warnings || []; K.edit = false; b.kubeconfig = true; K.msg = 'kubeconfig enregistré ' + (r.fingerprint || '') + ' — enregistrer la fiche pour l\'activer'; } else K.err = r.msg || 'dépôt refusé';
      }), 'pri', 'backendSecretSet'), stBtn('Annuler', () => { stKeepClear('kube:' + b.name); K.edit = false; redo(); }));
      bb.appendChild(bar);
    }
  }
  if (K.busy) bb.appendChild(el('div', 'dim', 'en cours…'));
  if (K.msg) bb.appendChild(el('div', 't-green', K.msg));
  for (const w of K.warns || []) bb.appendChild(el('div', 't-orange', '⚠ ' + w));
  if (K.err) bb.appendChild(el('div', 't-red', '⚠ ' + K.err));
  box.append(h, bb);
}
// ── TLS docker/podman (#257, maquette M1 proposition A) : CA, certificat client et clé COLLÉS ─────────────────
// Trois zones empilées, état PEM sous chaque zone ; une fois enregistré : « enregistré · sujet · empreinte · expire »
// (la clé : « enregistrée », sans détail). Rien n'est jamais relu ni réaffiché ; zones vidées après l'envoi.
const TLS_PARTS = [
  ['ca', 'CA du serveur', 'ca.pem', 'exigée si le certificat du serveur est vérifié', /-----BEGIN CERTIFICATE-----[\s\S]+-----END CERTIFICATE-----/],
  ['cert', 'Certificat client', 'cert.pem', 'certificat présenté au serveur', /-----BEGIN CERTIFICATE-----[\s\S]+-----END CERTIFICATE-----/],
  ['key', 'Clé client', 'key.pem', 'clé privée non chiffrée, qui correspond au certificat', /-----BEGIN (RSA |EC )?PRIVATE KEY-----[\s\S]+-----END (RSA |EC )?PRIVATE KEY-----/],
];
// contrôle local léger (le serveur reste seul juge) : texte affiché sous la zone
function stPemHint(part, v) {
  v = String(v || '').trim();
  if (!v) return null;
  if (/ENCRYPTED/.test(v)) return { ok: false, t: 'clé chiffrée par mot de passe : colle la clé déchiffrée (openssl pkey -in key.pem)' };
  if (v.length > 65536) return { ok: false, t: 'trop long (64 Kio au plus)' };
  const re = TLS_PARTS.find((x) => x[0] === part)[4];
  if (!re.test(v)) return { ok: false, t: part === 'key' ? 'illisible : bloc « PRIVATE KEY » attendu' : 'illisible : bloc « CERTIFICATE » attendu' };
  if (part !== 'key' && (v.match(/-----BEGIN CERTIFICATE-----/g) || []).length > 1) return { ok: false, t: 'un seul certificat attendu' };
  return { ok: true, t: part === 'key' ? 'bloc de clé reconnu' : 'bloc certificat reconnu' };
}
function stWarns(b) { // avertissements permanents de la fiche (#257)
  const w = [];
  if ((b.type === 'docker' || b.type === 'podman') && b.host && (!b.tls || !b.tls.enabled || b.tls.verify === false)) w.push('Accès docker sans TLS vérifié : quiconque atteint ce port est root sur l\'hôte. À réserver à un réseau de confiance.');
  return w;
}
// ── Brouillon d'un backend d'utilisateur (« + Ajouter ») : kubeconfig ou TLS COLLÉS dans la fiche, envoyés avec elle ──
// Le contenu collé reste dans l'objet brouillon (mémoire de la page seulement, jamais stocké ni journalisé), conservé après
// un refus pour corriger et réenvoyer ; il disparaît avec le brouillon, une fois l'enregistrement accepté.
function stDraftArea(b, k, rows, ph, hintKey) {
  const ta = el('textarea', 'stin stta'); ta.rows = rows; ta.spellcheck = false; ta.autocomplete = 'off'; ta.placeholder = ph;
  ta.value = b._secrets[k] || '';
  const hs = el('div', 'hint');
  const upd = () => { const r = hintKey ? stPemHint(hintKey, ta.value) : null; hs.textContent = r ? (r.ok ? '✓ ' : '✗ ') + r.t : ''; hs.className = 'hint ' + (r ? (r.ok ? 't-green' : 't-red') : ''); };
  ta.addEventListener('input', () => { b._secrets[k] = ta.value; stEdited(); upd(); stRenderFoot(); });
  upd();
  return [ta, hs];
}
function stDraftSecrets(b) {
  b._secrets = b._secrets || {};
  const fe = ST.fieldErr, bad = (f) => !!(fe && fe.ref === b && fe.field === f);
  const box = el('div', 'stbox stssh'); box.id = 'stdraftbox';
  const h = el('div', 'bh'), bb = el('div', 'bb');
  const errLine = (f) => (bad(f) ? el('div', 't-red fielderr', '✗ ' + fe.msg) : null);
  if (b.type === 'k8s') {
    h.append(el('span', '', '🔑 Kubeconfig'), el('span', 'dim', ' — enregistré avec le backend, dans le coffre du launcher (en clair)'));
    const [ta, hs] = stDraftArea(b, 'kubeconfig', 10, 'apiVersion: v1\nkind: Config\n…   (colle le contenu ; formes *-data seulement, pas d\'exec ni de chemins)');
    if (bad('kubeconfig')) ta.classList.add('bad');
    bb.append(stForm([['Contenu', ta, 'obligatoire pour un backend k8s ; 64 Kio au plus ; jamais relu après l\'envoi']]));
    const e = errLine('kubeconfig'); if (e) bb.appendChild(e);
  } else {
    h.append(el('span', '', '🔐 TLS'), el('span', 'dim', ' — enregistré avec le backend, dans le coffre du launcher (en clair)'));
    const tl = b.tls || {}, on = !!tl.enabled, verify = tl.verify !== false;
    const chk = el('div', 'stchks');
    chk.append(stCheck(on, 'activer TLS', (v) => { b.tls = { enabled: v, verify: v ? (b.tls ? b.tls.verify !== false : true) : true }; stRenderPage(); stRenderFoot(); }));
    if (on) chk.append(stCheck(verify, 'vérifier le certificat du serveur', (v) => { b.tls = { enabled: true, verify: v }; stRenderPage(); stRenderFoot(); }));
    bb.appendChild(chk);
    { const e = errLine('tls'); if (e) bb.appendChild(e); }
    if (on) {
      const rows = [];
      for (const [k, label, file, hint] of TLS_PARTS) {
        const [ta, hs] = stDraftArea(b, k, k === 'key' ? 4 : 5, k === 'key' ? 'Colle ici le contenu « -----BEGIN PRIVATE KEY----- … »' : 'Colle ici le contenu « -----BEGIN CERTIFICATE----- … »', k);
        if (bad('tls.' + k)) ta.classList.add('bad');
        const c = el('div'); c.append(ta, hs); const e = errLine('tls.' + k); if (e) c.appendChild(e);
        rows.push([label + ' (' + file + ')', c, k === 'ca' ? hint + ' ; exigée si le certificat du serveur est vérifié' : hint]);
      }
      bb.appendChild(stForm(rows));
      bb.appendChild(el('div', 'dim', 'procédure côté hôte : docs.docker.com › Protect the Docker daemon socket'));
    }
  }
  box.append(h, bb);
  return box;
}
function stTlsBox(b) {
  const box = el('div', 'stbox stssh'); box.id = 'sttlsbox';
  if (!ST.tls || ST.tls.name !== b.name) { ST.tls = { name: b.name, info: null, edit: {}, msg: '', err: '', errs: {}, warns: [], busy: false, loading: true }; stTlsLoad(b); }
  stTlsFill(b, box);
  return box;
}
async function stTlsLoad(b) {
  const T = ST.tls;
  try { T.info = await call('backendSecretGet', { backend: b.name }); } catch (e) { T.err = stErrText(e); }
  T.loading = false;
  if (ST.tls === T) stSecretRefresh('tls');
}
function stTlsFill(b, box) {
  const T = ST.tls, gi = T.info || {}, info = { ca: (gi.tls && gi.tls.ca) || null, cert: (gi.tls && gi.tls.cert) || null, key: !!gi.hasTlsKey };
  box.textContent = '';
  const h = el('div', 'bh'); h.append(el('span', '', '🔐 TLS'), el('span', 'dim', ' — coffre du launcher (en clair), jamais réaffiché'));
  const bb = el('div', 'bb');
  const redo = () => stSecretRefresh('tls');
  const tl = b.tls || {};
  const on = !!tl.enabled, verify = tl.verify !== false;
  const chk = el('div', 'stchks');
  chk.append(stCheck(on, 'activer TLS', (v) => { b.tls = { enabled: v, verify: v ? (b.tls ? b.tls.verify !== false : true) : true }; stRenderPage(); stRenderFoot(); }));
  if (on) chk.append(stCheck(verify, 'vérifier le certificat du serveur', (v) => { b.tls = { enabled: true, verify: v }; stRenderPage(); stRenderFoot(); }));
  bb.appendChild(chk);
  if (on) {
    if (T.loading) bb.appendChild(el('div', 'dim', 'lecture du coffre…'));
    else {
      const rows = [], inputs = {};
      const exp = (c) => (c && (c.notAfter || c.expires)) ? el('span', 'dim', ' · expire le ' + new Date(c.notAfter || c.expires).toLocaleDateString('fr-FR')) : null;
      const certState = (c) => [c.subject ? el('span', 'm', ' · ' + c.subject) : null, c.fingerprint ? el('span', 'dim', ' · ' + c.fingerprint) : null, exp(c)].filter(Boolean);
      // zone de collage d'une pièce : état PEM local sous la zone (le serveur reste seul juge)
      const zone = (k) => {
        const cell = el('div');
        const ta = el('textarea', 'stin stta'); ta.rows = k === 'key' ? 4 : 5; ta.spellcheck = false; ta.autocomplete = 'off';
        ta.placeholder = k === 'key' ? 'Colle ici le contenu « -----BEGIN PRIVATE KEY----- … »' : 'Colle ici le contenu « -----BEGIN CERTIFICATE----- … »';
        stKeep('tls:' + b.name + ':' + k, ta); inputs[k] = ta;
        const hs = el('div', 'hint'); hs.id = 'pem-' + k;
        const upd = () => { const r = stPemHint(k, ta.value); hs.textContent = r ? (r.ok ? '✓ ' : '✗ ') + r.t : ''; hs.className = 'hint ' + (r ? (r.ok ? 't-green' : 't-red') : ''); };
        ta.addEventListener('input', upd); upd();
        cell.append(ta, hs);
        return cell;
      };
      const cancelBtn = (k) => stBtn('Annuler', () => { for (const x of k) { delete T.edit[x]; stKeepClear('tls:' + b.name + ':' + x); } redo(); });
      // CA du serveur (facultative, exigée si le certificat du serveur est vérifié)
      if (info.ca && !T.edit.ca) {
        const c = el('div'); const st = el('div', 'pemst'); st.append(el('span', 't-green', 'enregistrée'), ...certState(info.ca));
        c.append(st, stBtn('Remplacer', () => { T.edit.ca = true; T.msg = ''; redo(); }, '', 'backendSecretSet'));
        rows.push(['CA du serveur (ca.pem)', c, 'exigée si le certificat du serveur est vérifié']);
      } else { const c = zone('ca'); if (T.edit.ca) c.appendChild(cancelBtn(['ca'])); rows.push(['CA du serveur (ca.pem)', c, 'exigée si le certificat du serveur est vérifié']); }
      // certificat et clé client : déposés ensemble (la clé doit correspondre au certificat)
      if (info.cert && info.key && !T.edit.pair) {
        const c = el('div'); const st = el('div', 'pemst'); st.append(el('span', 't-green', 'enregistré'), ...certState(info.cert));
        const st2 = el('div', 'pemst'); st2.append(el('span', 't-green', 'clé enregistrée'), el('span', 'dim', ' (jamais affichée)'));
        c.append(st, st2, stBtn('Remplacer la paire', () => { T.edit.pair = true; T.msg = ''; redo(); }, '', 'backendSecretSet'));
        rows.push(['Certificat et clé client', c, 'certificat présenté au serveur et sa clé']);
      } else {
        const c1 = zone('cert'), c2 = zone('key'); if (T.edit.pair) c2.appendChild(cancelBtn(['cert', 'key']));
        rows.push(['Certificat client (cert.pem)', c1, 'certificat présenté au serveur ; se dépose avec sa clé']);
        rows.push(['Clé client (key.pem)', c2, 'clé privée non chiffrée, qui correspond au certificat']);
      }
      bb.appendChild(stForm(rows));
      const bar = el('div', 'stbar');
      bar.append(stBtn('Enregistrer les certificats', () => stTlsAct(b, async () => {
        const args = { backend: b.name };
        for (const k of Object.keys(inputs)) if (inputs[k].value.trim()) args[k] = inputs[k].value;
        if (Object.keys(args).length === 1) { T.err = 'rien à enregistrer : colle au moins une zone'; return; }
        if ((args.cert && !args.key) || (args.key && !args.cert)) { T.err = 'le certificat et la clé client se déposent ensemble'; return; }
        let r;
        try { r = await call('backendSecretSet', args); }
        finally { for (const k of Object.keys(inputs)) { inputs[k].value = ''; stKeepClear('tls:' + b.name + ':' + k); } }
        if (r.ok) { T.warns = r.warnings || []; T.edit = {}; T.msg = 'certificats enregistrés'; }
        else T.err = r.msg || 'dépôt refusé';
      }), 'pri', 'backendSecretSet'));
      if (info.ca || info.cert || info.key) bar.append(stBtn('Supprimer les certificats', () => { stAsk('Supprimer les certificats TLS du backend « ' + b.name + ' » ?', 'Supprimer', () => stTlsAct(b, async () => { const r = await call('backendSecretDelete', { backend: b.name, what: 'tls' }); if (r && r.ok === false) T.err = r.msg || 'suppression refusée'; else { T.msg = 'certificats supprimés'; T.edit = {}; } })); }, 'dg', 'backendSecretDelete'));
      bar.append(el('span', 'dim', ' procédure côté hôte : docs.docker.com › Protect the Docker daemon socket'));
      bb.appendChild(bar);
    }
  }
  if (T.busy) bb.appendChild(el('div', 'dim', 'en cours…'));
  if (T.msg) bb.appendChild(el('div', 't-green', T.msg));
  for (const w of T.warns || []) bb.appendChild(el('div', 't-orange', '⚠ ' + w));
  if (T.err) bb.appendChild(el('div', 't-red', '⚠ ' + T.err));
  box.append(h, bb);
}
async function stTlsAct(b, fn) {
  const T = ST.tls; if (!T || T.busy) return;
  T.busy = true; T.err = ''; T.msg = ''; T.warns = []; T.errs = {}; stSecretRefresh('tls');
  try { await fn(); } catch (e) { T.err = stErrText(e); }
  T.busy = false;
  try { T.info = await call('backendSecretGet', { backend: b.name }); } catch (e) { /* conservé */ }
  if (ST.tls === T) { stSecretRefresh('tls'); stRenderFoot(); }
}
function stSshFill(b, box) {
  const S2 = ST.ssh, i = S2.info || {};
  box.textContent = '';
  const h = el('div', 'bh'); h.append(el('span', '', '🔑 Identifiants ssh'), el('span', 'dim', ' — coffre du launcher, hors partage'));
  const bb = el('div', 'bb');
  const redo = () => stSecretRefresh('ssh');
  const act = async (fn) => {
    if (S2.busy) return; S2.busy = true; S2.err = ''; S2.msg = ''; redo();
    try { await fn(); } catch (e) { S2.err = e.message; }
    S2.busy = false;
    try { S2.info = await call('backendSecretGet', { backend: b.name }); } catch (e) { /* conservé */ }
    if (ST.ssh === S2) redo();
  };
  const when = (t) => (t ? ' · modifié le ' + new Date(t).toLocaleString('fr-FR') + ' (source non vérifiée : adresse transmise par l\'ingress, X-Forwarded-For)' : '');
  if (S2.loading) bb.appendChild(el('div', 'dim', 'lecture du coffre…'));
  else if (i.hasKey && !S2.edit) {
    const l = el('div'); l.append(el('span', 't-green', 'enregistrée'), el('span', 'm', '  ' + (i.fingerprint || '')), el('span', 'dim', '  (clé privée jamais affichée)' + when(i.keyModified)));
    bb.append(el('div', '', 'Clé privée : '), l);
    bb.append(el('div', 'dim', 'Clé publique (à mettre dans ~/.ssh/authorized_keys de l\'hôte) :'));
    const pk = el('textarea', 'stin stta'); pk.rows = 2; pk.readOnly = true; pk.value = i.publicKey || ''; bb.appendChild(pk);
    const bar = el('div', 'stbar');
    bar.append(stBtn('Copier', async () => { const r = await clipWrite(i.publicKey || ''); S2.msg = r.ok ? 'clé publique copiée' : (r.msg || 'copie impossible'); redo(); }),
      stBtn('Remplacer la paire', () => { S2.edit = true; S2.msg = ''; redo(); }, '', 'backendSecretSet'),
      stBtn('Supprimer', () => { stAsk('Supprimer la clé ssh du backend « ' + b.name + ' » ?', 'Supprimer', () => act(async () => { await call('backendSecretDelete', { backend: b.name, what: 'key' }); })); }, 'dg', 'backendSecretDelete'));
    bb.appendChild(bar);
  } else {
    bb.appendChild(el('div', 'dim', i.hasKey ? 'Remplacement de la paire :' : 'Aucune clé enregistrée : ssh utilisera l\'agent ssh du poste. Collez une paire, ou faites-en générer une.'));
    const priv = el('textarea', 'stin stta'); priv.rows = 4; priv.spellcheck = false; priv.autocomplete = 'off'; priv.placeholder = '-----BEGIN OPENSSH PRIVATE KEY-----'; stKeep('ssh:priv:' + b.name, priv);
    const pub = el('textarea', 'stin stta'); pub.rows = 2; pub.spellcheck = false; pub.placeholder = 'ssh-ed25519 AAAA…'; stKeep('ssh:pub:' + b.name, pub);
    if (r1Denied('backendSecretSet')) { priv.disabled = true; pub.disabled = true; }
    bb.appendChild(stForm([['Clé privée', priv, 'jamais relue ni affichée après l\'enregistrement ; sans phrase de passe'], ['Clé publique', pub]]));
    const bar = el('div', 'stbar');
    const save = stBtn('Enregistrer', () => act(async () => {
      let r;
      try { r = await call('backendSecretSet', { backend: b.name, privateKey: priv.value, publicKey: pub.value }); }
      finally { priv.value = ''; pub.value = ''; stKeepClear('ssh:priv:' + b.name); stKeepClear('ssh:pub:' + b.name); }
      if (r.ok) { S2.edit = false; S2.msg = 'clé enregistrée ' + (r.fingerprint || ''); } else S2.err = r.msg || 'enregistrement refusé';
    }), 'pri', 'backendSecretSet');
    const gen = stBtn('Générer une paire à la place', () => act(async () => {
      let r;
      try { r = await call('backendSecretSet', { backend: b.name, generate: true }); } finally { stKeepClear('ssh:priv:'); stKeepClear('ssh:pub:'); }
      if (r.ok) { S2.edit = false; S2.msg = 'paire générée ' + (r.fingerprint || '') + ' — copier la clé publique vers l\'hôte'; } else S2.err = r.msg || 'génération refusée';
    }), '', 'backendSecretSet');
    bar.append(save, gen);
    if (i.hasKey) bar.append(stBtn('Annuler', () => { stKeepClear('ssh:priv:'); stKeepClear('ssh:pub:'); S2.edit = false; redo(); }));
    bb.appendChild(bar);
  }
  // empreinte de l'hôte
  const host = b.host || (b.hosts && b.hosts[0]) || '';
  bb.appendChild(el('hr', 'sthr'));
  const kh = i.knownHosts || [];
  const hl = el('div');
  hl.append(el('span', '', 'Hôte ' + (host ? host.replace(/^.*@/, '') : '(aucun)') + ' : '));
  if (kh.length) { hl.append(el('span', 't-green', 'empreinte connue')); for (const k of kh) hl.append(el('div', 'm', k.type + ' ' + k.fingerprint)); if (i.knownHostsModified) hl.append(el('div', 'dim', 'modifié le ' + new Date(i.knownHostsModified).toLocaleString('fr-FR') + ' (source non vérifiée)')); }
  else hl.append(el('span', 't-orange', 'empreinte inconnue'));
  bb.appendChild(hl);
  const bar2 = el('div', 'stbar');
  bar2.append(stBtn(kh.length ? 'Relever de nouveau' : 'Relever l\'empreinte', () => act(async () => {
    const r = await call('backendHostScan', { backend: b.name, host });
    if (r.ok) S2.scan = r.keys || []; else { S2.scan = null; S2.err = r.msg || 'relevé impossible'; }
  })));
  if (kh.length) bar2.append(stBtn('Supprimer l\'empreinte', () => act(async () => { await call('backendSecretDelete', { backend: b.name, what: 'known_hosts' }); }), 'dg', 'backendSecretDelete'));
  bb.appendChild(bar2);
  if (S2.scan) {
    const sc = el('div', 'stscan');
    for (const k of S2.scan) sc.appendChild(el('div', 'm', k.type + ' ' + k.fingerprint));
    sc.appendChild(el('div', 'dim', 'Comparer avec l\'empreinte de l\'hôte avant de confirmer.'));
    const b3 = el('div', 'stbar');
    b3.append(stBtn('Je confirme que c\'est bien l\'hôte', () => act(async () => {
      const r = await call('backendKnownHostsSet', { backend: b.name, lines: S2.scan.map((k) => k.line) });
      if (r.ok) { S2.scan = null; S2.msg = 'empreinte enregistrée'; } else S2.err = r.msg || 'enregistrement refusé';
    }), 'pri', 'backendKnownHostsSet'), stBtn('Annuler', () => { S2.scan = null; redo(); }));
    sc.appendChild(b3); bb.appendChild(sc);
  }
  const paste = el('details', 'stpaste'); paste.append(el('summary', 'dim', 'ou coller des lignes known_hosts'));
  const ta = el('textarea', 'stin stta'); ta.rows = 2; ta.spellcheck = false; ta.placeholder = 'hôte ssh-ed25519 AAAA…'; stKeep('ssh:kh:' + b.name, ta);
  paste.append(ta, stBtn('Enregistrer les lignes', () => act(async () => {
    let r;
    try { r = await call('backendKnownHostsSet', { backend: b.name, lines: ta.value }); } finally { ta.value = ''; stKeepClear('ssh:kh:' + b.name); }
    if (r.ok) S2.msg = 'lignes known_hosts enregistrées'; else S2.err = r.msg || 'lignes refusées';
  }), '', 'backendKnownHostsSet'));
  bb.appendChild(paste);
  if (S2.busy) bb.appendChild(el('div', 'dim', 'en cours…'));
  if (S2.msg) bb.appendChild(el('div', 't-green', S2.msg));
  if (S2.err) bb.appendChild(el('div', 't-red', '⚠ ' + S2.err));
  box.append(h, bb);
}

function stFillTests(out, b) {
  out.textContent = '';
  const t = ST.test;
  if (!t || t.name !== b.name) { out.classList.add('hidden'); return; }
  out.classList.remove('hidden');
  if (t.running) { out.appendChild(el('div', 'dim', 'test en cours… (jusqu\'à 45 s)')); return; }
  for (const s of t.steps || []) {
    const r = el('div'); r.append(el('span', s.ok ? 't-green' : (s.warn ? 't-yellow' : 't-red'), s.ok ? '✓ ' : (s.warn ? '⚠ ' : '✗ ')), el('span', '', s.label + (s.detail ? ' : ' + s.detail : '')));
    out.appendChild(r);
    if (!s.ok && s.fix) {
      if ((/^Role minimale/.test(String(s.fix)) || String(s.fix).includes('\n'))) { // Role minimale suggérée : bloc repliable, texte seulement
        const d = el('details', 'strole'); d.append(el('summary', '', 'Role minimale suggérée'), el('pre', 'm', String(s.fix)));
        out.appendChild(d);
      } else out.appendChild(el('div', 'dim', '   → ' + s.fix));
    }
  }
  if (t.err) out.appendChild(el('div', 't-red', t.err));
  if (t.role) { // Role minimale suggérée (compte k8s trop puissant, ou droits manquants) : texte seulement, jamais de HTML
    const d = el('details', 'strole'); d.append(el('summary', '', 'Role minimale suggérée'), el('pre', 'm', String(t.role)));
    out.appendChild(d);
  }
}
// messages d'erreur lisibles d'un appel d'utilisateur (limites, refus d'hôte)
function stErrText(e) {
  const m = String((e && e.message) || e || '');
  if (/429|trop de tests|too many/i.test(m)) return 'Trop de tests : un seul à la fois, 6 par minute au plus. Réessaie dans une minute.';
  return m;
}

async function stTest(b) {
  const f = stBackendValue(b); f.name = b.name;
  ST.test = { name: b.name, running: true, steps: [] };
  stRenderPage();
  try {
    const r = await call('backendTest', { backend: f });
    if (r && r.ok === false) ST.test = { name: b.name, running: false, steps: [], err: stErrText({ message: (r.status ? r.status + ' ' : '') + (r.msg || 'test refusé') }) };
    else ST.test = { name: b.name, running: false, steps: (r && r.steps) || [], role: (r && r.role) || '' };
  } catch (e) { ST.test = { name: b.name, running: false, steps: [], err: stErrText(e) }; }
  if (ST.on) stRenderPage();
}

// ── Pools ──────────────────────────────────────────────────────────────────
function stPagePools(p) {
  const d = ST.draft;
  p.append(el('h4', '', 'Pools de machines'), el('p', 'ex', 'Un pool est une liste de machines que plusieurs backends se partagent ; un nouveau conteneur va sur la machine la moins chargée, hors drain.'));
  const split = el('div', 'stsplit'); p.appendChild(split);
  const left = el('div'); split.appendChild(left);
  const t = el('table', 'sttable'); const hr = el('tr');
  for (const h of ['Pool', 'Machines', 'Utilisé par']) hr.appendChild(el('th', '', h));
  t.appendChild(hr);
  if (ST.sel.pool >= d.pools.length) ST.sel.pool = Math.max(0, d.pools.length - 1);
  d.pools.forEach((pl, i) => {
    const used = d.backends.filter((b) => b.pool && b.pool === pl.name).map((b) => b.name);
    const r = el('tr', i === ST.sel.pool ? 'on' : '');
    r.append(el('td', 'm', pl.name || '(sans nom)'), el('td', '', (pl.hosts || []).length + ((pl.drain || []).length ? ' · ' + pl.drain.length + ' en drain' : '')),
      el('td', 'm' + (used.length ? '' : ' dim'), used.length ? used.join(', ') : '(aucun backend)'));
    r.onclick = () => { ST.sel.pool = i; stRenderPage(); };
    t.appendChild(r);
  });
  left.appendChild(t);
  left.appendChild(el('div', 'stbar')).append(
    stBtn('+ Ajouter', () => { d.pools.push({ name: stUniqueName('pool', d.pools), hosts: [], drain: [] }); ST.sel.pool = d.pools.length - 1; stRenderPage(); stRenderFoot(); }),
    stBtn('Supprimer', () => {
      const pl = d.pools[ST.sel.pool]; if (!pl) return;
      stAsk('Supprimer le pool « ' + pl.name + ' » ?', 'Supprimer', () => { d.pools.splice(ST.sel.pool, 1); stRenderPage(); stRenderFoot(); });
    }, 'dg'));
  const pl = d.pools[ST.sel.pool];
  if (!pl) return;
  const body = el('div');
  body.appendChild(stForm([['Nom', stInput(pl.name, (v) => {
    const old = pl.name; pl.name = v;
    for (const b of d.backends) if (b.pool === old) b.pool = v; // les backends qui citent ce pool suivent
  })]]));
  const mt = el('table', 'sttable'); const mh = el('tr');
  for (const h of ['Machine', 'Drain', 'Charge commune', '']) mh.appendChild(el('th', '', h));
  mt.appendChild(mh);
  const load = ST.load[pl._orig || pl.name] || {};
  (pl.hosts || []).forEach((m, i) => {
    const r = el('tr');
    const dr = (pl.drain || []).includes(m);
    r.append(el('td', 'm', m), el('td'), el('td', 'm' + (load[m] ? '' : ' dim'), load[m] ? load[m] + ' conteneur' + (load[m] > 1 ? 's' : '') : '—'), el('td'));
    r.children[1].appendChild(stCheck(dr, '', (v) => { pl.drain = (pl.drain || []).filter((x) => x !== m); if (v) pl.drain.push(m); stRenderPage(); stRenderFoot(); }));
    r.children[3].appendChild(stBtn('✕', () => { pl.hosts.splice(i, 1); pl.drain = (pl.drain || []).filter((x) => x !== m); stRenderPage(); stRenderFoot(); }, 'dg'));
    mt.appendChild(r);
  });
  body.appendChild(mt);
  const add = el('div', 'stbar'); const ni = stInput('', () => {}, 'nom d\'hôte ou IP', 'w');
  const doAdd = () => { const v = ni.value.trim(); if (!v || (pl.hosts || []).includes(v)) return; pl.hosts = (pl.hosts || []).concat(v); stRenderPage(); stRenderFoot(); };
  ni.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); doAdd(); } });
  add.append(ni, stBtn('+ Ajouter', doAdd));
  body.append(add, el('p', 'note', 'Drain : la machine ne reçoit plus de nouveau conteneur ; ceux en cours continuent. La charge compte les conteneurs de tous les backends du pool.'));
  body.appendChild(el('p', 'note', 'Adresse d\'une machine = modèle du backend, « {} » = la machine (ex. tcp://{}:2376). Mêmes certificats TLS et même volume nommé sur chaque machine. Contrôlée à l\'enregistrement et avant chaque appel. Pas de ssh.'));
  split.appendChild(stBox(pl.name || '(sans nom)', body));
}

// ── Défauts ────────────────────────────────────────────────────────────────
// ── Ressources et utilisateur des conteneurs, hérités de Mes paramètres (#438, M1 A ; contrat user-resources.md) ─────────────────────────────────────
// Boîte de la page Défauts : `defaults.resources` (pod.requests/limits ; container.cpus…) et `defaults.run_as` du backends.json de l'identité. Champ vide =
// suit la plateforme. L'uid/gid s'applique à tous les backends (plateforme comprise) et n'est jamais propre à un projet. Le serveur reste seul juge des valeurs.
const UR_POD = [['requests.cpu', 'CPU demandé'], ['requests.memory', 'Mémoire demandée'], ['limits.cpu', 'CPU limite'], ['limits.memory', 'Mémoire limite'], ['limits.ephemeral-storage', 'Stockage éphémère']];
const UR_CTR = [['cpus', 'CPU (cpus)'], ['memory', 'Mémoire (memory)'], ['pids_limit', 'Processus (pids_limit)'], ['shm_size', 'Mémoire partagée (shm_size)'], ['gpus', 'GPU (gpus)']];
const URC = (g, k) => (g === 'pod' ? ['pod'].concat(k.split('.')) : ['container', k]); // chemin d'un champ dans defaults.resources
function urGet(dft, g, k) { let v = dft && dft.resources; for (const x of URC(g, k)) { v = v && typeof v === 'object' ? v[x] : undefined; } return v == null ? '' : String(v); }
function urSet(dft, g, k, val) { // pose ou retire un champ du brouillon (les niveaux vides sont élagués à l'envoi par urNorm)
  dft.resources = dft.resources && typeof dft.resources === 'object' ? dft.resources : {};
  let o = dft.resources; const path = URC(g, k);
  for (const x of path.slice(0, -1)) { o[x] = o[x] && typeof o[x] === 'object' ? o[x] : {}; o = o[x]; }
  o[path[path.length - 1]] = val;
}
const urUidOK = (v) => /^\d+$/.test(String(v)) && Number(v) >= 1 && Number(v) <= 4294967294;
// valeur normalisée à envoyer : seulement les champs renseignés ; { resources?, run_as? }
function urNorm(dft) {
  const out = {}, res = {};
  for (const g of ['pod', 'container']) {
    const src = dft && dft.resources && dft.resources[g]; if (!src || typeof src !== 'object') continue;
    const keys = g === 'pod' ? UR_POD : UR_CTR, o = {};
    for (const [k] of keys) { const v = urGet(dft, g, k).trim(); if (v === '') continue; const path = URC(g, k); let t = o; for (const x of path.slice(1, -1)) { t[x] = t[x] || {}; t = t[x]; } t[path[path.length - 1]] = v; }
    if (Object.keys(o).length) res[g] = o;
  }
  if (Object.keys(res).length) out.resources = res;
  const ra = dft && dft.run_as;
  if (ra && (String(ra.uid == null ? '' : ra.uid).trim() !== '' || String(ra.gid == null ? '' : ra.gid).trim() !== '')) out.run_as = { uid: Number(ra.uid) || 0, gid: Number(ra.gid) || 0 };
  return out;
}
function urProblems(dft) { // locaux : uid et gid ensemble, entiers de 1 à 4294967294 (jamais 0)
  const ra = dft && dft.run_as; if (!ra) return [];
  const u = String(ra.uid == null ? '' : ra.uid).trim(), g = String(ra.gid == null ? '' : ra.gid).trim();
  if (u === '' && g === '') return [];
  const ps = [];
  if (u === '' || g === '') ps.push('Utilisateur des conteneurs : renseigner l\'uid et le gid ensemble (ou les deux vides)');
  for (const [n, v] of [['uid', u], ['gid', g]]) if (v !== '' && !urUidOK(v)) ps.push('Utilisateur des conteneurs : ' + n + ' = entier de 1 à 4294967294 (jamais 0)');
  return ps;
}
const urRunAs = (dft) => { const n = urNorm(dft); return n.run_as ? n.run_as.uid + ':' + n.run_as.gid : ''; };
const urUidChanged = () => !!(ST.draft && ST.orig && urRunAs(ST.draft.defaults) !== urRunAs(ST.orig.defaults || {}));
async function urLoad() { // userResourcesInfo : colonne « plateforme », exceptions, projets en marche ; indisponible = boîte sans ces indications
  if (ST.urBusy) return; ST.urBusy = true;
  let r = null; try { r = await call('userResourcesInfo'); } catch (e) { r = null; }
  ST.urBusy = false; if (!ST.on) return;
  ST.ur = r && typeof r === 'object' ? r : { unavailable: true };
  if (ST.page === 'defauts') { stRenderPage(true); stRenderFoot(); }
}
const UR_SRC = { platform: ['p', 'plateforme'], user: ['u', 'Mes paramètres'], backend: ['bk', 'fiche du backend'], project: ['j', 'propre au projet'] };
const urSrc = (from) => { const x = UR_SRC[from]; if (!x) return null; const b = el('span', 'src ' + x[0], x[1]); return b; };
function urPlat(g, k) { // valeur du niveau plateforme (userResourcesInfo.platform) ; '' = aucune
  const pl = ST.ur && ST.ur.platform; if (!pl) return null;
  let v = pl[g]; for (const x of (g === 'pod' ? k.split('.') : [k])) v = v && typeof v === 'object' ? v[x] : undefined;
  return v == null || v === '' ? '' : String(v);
}
function urBox() {
  const d = ST.draft, dft = d.defaults, body = el('div');
  if (!ST.ur && !ST.urBusy) urLoad();
  const ur = ST.ur && !ST.ur.unavailable ? ST.ur : null;
  const hub = !!(ur && ur.runAsLocked === 'hub'); // local-admin en mode serveur : uid figé (P7)
  const edit = () => { stEdited(); stRenderFoot(); };
  const table = (title, hint, g, keys) => {
    const w = el('div'); w.append(el('b', '', title), el('span', 'dim', ' ' + hint));
    const t = el('table', 'sttable'); const hr = el('tr'); for (const h of ['option', 'Mes paramètres', 'plateforme']) hr.appendChild(el('th', '', h)); t.appendChild(hr);
    for (const [k, label] of keys) {
      const pv = urPlat(g, k), tr = el('tr');
      const i = stInput(urGet(dft, g, k), (v) => { urSet(dft, g, k, v); }, pv ? pv : (g === 'pod' ? 'aucun' : ''), 'sm'); i.dataset.urfield = g + '.' + k;
      if (g === 'container' && k === 'gpus') i.title = 'sans effet avec podman';
      const td = el('td'); td.appendChild(i);
      tr.append(el('td', '', label), td, el('td', 'm dim', pv == null ? '—' : pv === '' ? 'aucun' : pv));
      t.appendChild(tr);
    }
    w.appendChild(t); return w;
  };
  const split = el('div', 'stsplit');
  split.append(table('Kubernetes', '(backends k8s)', 'pod', UR_POD), table('docker / podman', '', 'container', UR_CTR));
  body.appendChild(split);
  // utilisateur
  const ra = dft.run_as && typeof dft.run_as === 'object' ? dft.run_as : (dft.run_as = {});
  const pr = ur && ur.platform && ur.platform.run_as;
  const uidNode = el('div');
  if (hub) {
    uidNode.append(el('span', 'm', (pr ? pr.uid + ':' + pr.gid : urRunAs(dft) || '2000:2000')), ' ', urSrc('platform') || '', el('div', 'hint', 'Identité du hub de la racine partagée : son uid est celui du chart (le hub lit ce stockage sous un compte de l\'hôte). Pour le changer : procédure de la documentation (arrêt du hub, chown, relance sous le nouveau compte).'));
  } else {
    const ui = stInput(ra.uid == null ? '' : ra.uid, (v) => { ra.uid = v; }, pr ? String(pr.uid) : '2000', 'sm'), gi = stInput(ra.gid == null ? '' : ra.gid, (v) => { ra.gid = v; }, pr ? String(pr.gid) : '2000', 'sm');
    ui.dataset.urfield = 'run_as.uid'; gi.dataset.urfield = 'run_as.gid';
    const line = el('div'); line.append(ui, ' : ', gi, el('span', 'hint', '  plateforme : ' + (pr ? pr.uid + ':' + pr.gid : '2000:2000') + ' · jamais 0'));
    uidNode.append(line, el('div', 'hint', 'Vaut pour tous tes backends, ceux de la plateforme compris. Même utilisateur pour tous les projets d\'un backend : ils partagent .claude. Jamais propre à un projet.'));
  }
  body.appendChild(stForm([['Utilisateur (uid : gid)', uidNode]]));
  body.appendChild(el('p', 'note', 'Champ vide = suit la plateforme. Pas de plafond : tu es responsable de la consommation sur chaque backend.'));
  // exceptions : backends et projets avec leur propre valeur
  if (ur) {
    const own = (ur.backends || []).filter((b) => b.override && ((b.override.run_as) || (b.override.resources)));
    const prj = (ur.backends || []).flatMap((b) => (b.overriding || []).map((x) => ({ b: b.name, project: x.project, fields: x.fields || [] })));
    if (own.length || prj.length) {
      const inf = el('div', 'urinfo'); inf.appendChild(el('span', '', 'Ont leur propre valeur (non concernés par ce réglage) : '));
      own.forEach((b, i) => {
        if (i) inf.append(' · ');
        const o = b.override, what = [].concat(o.run_as ? ['utilisateur ' + o.run_as.uid + ':' + o.run_as.gid] : [], o.resources ? ['ressources'] : []).join(', ');
        const a = el('a', 'lnk', 'fiche du backend'); a.href = '#'; a.onclick = (ev) => { ev.preventDefault(); const ix = d.backends.findIndex((x) => x.name === b.name); if (ix >= 0) ST.sel.backend = ix; stKeepClear(); ST.page = 'backends'; stRender(); };
        inf.append('backend ', el('span', 'm', b.name), ' — ' + what + ' (', a, ')');
      });
      if (own.length && prj.length) inf.append(' · ');
      prj.forEach((x, i) => { if (i) inf.append(' · '); inf.append('projet ', el('span', 'm', x.project), ' (' + x.fields.map(restartField).join(', ') + ')'); });
      body.appendChild(inf);
    }
  }
  body.appendChild(el('p', 'note', 'S\'applique aux nouveaux projets et, à leur prochain démarrage, aux projets existants sans valeur propre. Un projet en marche garde ses valeurs et affiche « ⟳ à redémarrer » jusqu\'à ce qu\'il soit arrêté puis rouvert.'));
  const all = stBtn('↺ tout à la plateforme', () => { delete dft.resources; delete dft.run_as; edit(); stRenderPage(); });
  const nn = urNorm(dft); all.disabled = !nn.resources && !nn.run_as; all.title = all.disabled ? 'rien à réinitialiser : tout suit déjà la plateforme' : 'retire tes valeurs (ressources et utilisateur)';
  return stBox('Ressources et utilisateur des conteneurs', body, all);
}
// confirmation d'un changement d'uid (§7) : avant → après, backends concernés (plateforme comprise) et projets en marche, fichiers, durée
function urConfirm(next) {
  const ur = ST.ur, nw = urRunAs(ST.draft.defaults), old = urRunAs(ST.orig.defaults || {}) || (ur && ur.platform && ur.platform.run_as ? ur.platform.run_as.uid + ':' + ur.platform.run_as.gid : '2000:2000');
  const bks = (ur && ur.backends) || [], hit = bks.filter((b) => !(b.runAs && b.runAs.from === 'backend')), out = bks.filter((b) => b.runAs && b.runAs.from === 'backend');
  const running = hit.flatMap((b) => (b.running || []).map((x) => x.project));
  accDialog('Changer l\'utilisateur de tes conteneurs ?', (c) => {
    const f = el('div', 'stform');
    f.append(el('label', '', 'Avant → après'), el('div', 'm', old + ' → ' + (nw || 'plateforme')));
    const bn = el('div'); hit.forEach((b) => { const l = el('div'); l.append(el('span', 'm', b.name), ' ' + (b.platform ? '(plateforme) ' : '') + '— ' + (b.projects || 0) + ' projet' + ((b.projects || 0) > 1 ? 's' : '') + ', dont ', el('b', '', (b.running || []).length + ' en marche'), (b.running || []).length ? ' (' + b.running.map((x) => x.project).join(', ') + ')' : ''); bn.appendChild(l); });
    if (!hit.length) bn.appendChild(el('span', 'dim', 'aucun backend'));
    if (out.length) bn.appendChild(el('div', 'hint', 'non concerné : ' + out.map((b) => b.name).join(', ') + ' (utilisateur propre au backend)'));
    f.append(el('label', '', 'Backends concernés'), bn);
    f.append(el('label', '', 'Fichiers existants'), el('div', '', 'Au prochain démarrage de chaque projet, ses fichiers appartenant à ' + old + ' passent à ' + (nw || 'l\'utilisateur de la plateforme') + ' (et .claude au premier projet de chaque backend). Les fichiers d\'un autre propriétaire ne sont jamais modifiés.'));
    f.append(el('label', '', 'Durée'), el('div', 'hint', 'Proportionnelle au nombre de fichiers : quelques secondes pour un petit projet, plusieurs minutes pour des centaines de milliers de fichiers (node_modules) sur un stockage réseau. Le démarrage affiche l\'avancement ; interrompu après 15 min, il reprend au démarrage suivant.'));
    c.body.appendChild(f);
    if (running.length) c.body.appendChild(el('div', 'stwarn', '⚠ Les ' + running.length + ' projet' + (running.length > 1 ? 's' : '') + ' en marche gardent ' + old + ' et afficheront « ⟳ à redémarrer ». Tant que l\'un d\'eux tourne, les autres projets de son backend ne peuvent pas démarrer avec ' + (nw || 'le nouvel utilisateur') + ' (ils partagent .claude).'));
    c.ok('Enregistrer', 'pri', async () => { await next(); });
  });
}
// bandeau de résultat après l'enregistrement : projets en marche concernés (config_ui H6 : action proposée, jamais lancée d'office) ; aucun : pas de liste
function urRestartBanner(list) {
  const l = Array.isArray(list) ? list.filter((x) => x && x.project) : []; if (!l.length) return null;
  const b = el('div', 'rbanner');
  b.append(el('b', '', l.length + ' projet' + (l.length > 1 ? 's' : '') + ' en marche'), ' garde' + (l.length > 1 ? 'nt' : '') + ' ses anciennes valeurs jusqu\'à son redémarrage : ', l.map((x) => x.project + (x.backend ? ' (' + x.backend + ')' : '')).join(' · '), '. Pour appliquer : Arrêter puis Ouvrir chacun.');
  return b;
}

// #451 : boîte « Modèle et effort par défaut » de la page Défauts. Édite CLAUDE_MODEL / CLAUDE_EFFORT du COMPTE dans le MÊME document que « Mes paramètres › Launcher »
// (ST.docs.conf, configModel/configApply config.conf space:"me") : un seul état, les deux écrans lisent et écrivent la même valeur. Entrée vide = « Défaut de Claude Code ».
// Efforts non acceptés par le modèle choisi : grisés (table #250 de la carte Team ouverte, sinon aucun grisage). Enregistre le document conf (bouton propre : cette page enregistre backends.json).
// état d'enregistrement d'un document, pour une page qui n'a pas docFoot (Défauts) : succès, conflit de version (recharger / écraser), refus du serveur, erreur réseau
function stDocStatus(id, idle) {
  const D = ST.docs[id] || {}, res = D.res, w = el('span', 'stmsg');
  const probs = (res && res.problems) || [];
  if (res && res.conflict) {
    w.append(el('span', 't-orange', 'Le fichier a changé sur le disque depuis son ouverture. '));
    const rel = el('button', 'btn sm', 'Recharger (perdre mes modifications)'); rel.onclick = async () => { await docLoad(id); stRender(); };
    const ow = el('button', 'btn sm danger', 'Écraser avec ma version'); ow.onclick = () => { D.mtime = res.mtime; D.res = null; docSave(id); };
    w.append(rel, ow);
  } else if (probs.length) {
    for (const p of probs) w.appendChild(el('div', 'ceprob ' + (p.severity === 'error' ? 't-red' : 't-yellow'), (p.severity === 'error' ? '✗ ' : '⚠ ') + (p.line ? 'ligne ' + p.line + ' : ' : '') + (p.message || '')));
    if (res && res.saved) w.appendChild(el('span', 't-green', '✓ Enregistré'));
  } else if (res && res.saved) {
    w.appendChild(el('span', 't-green', '✓ Enregistré · rouvrir le projet pour appliquer' + (res.warn ? '' : '')));
    if (res.warn) w.appendChild(el('span', 't-orange', ' ⚠ ' + res.warn));
  } else w.appendChild(el('span', 'dim', idle || ''));
  return w;
}
function stClaudeDefaultsBox() {
  const D = ST.docs && ST.docs.conf;
  const box = (body, extra) => stBox('Modèle et effort par défaut', body, extra);
  if (!D || D.loading) return box(el('span', 'dim', 'Chargement…'));
  if (D.err || !D.model) return box(el('span', 'dim', 'Lecture impossible : ' + (D.err || 'modèle absent') + '.'));
  const mx = (D.model.settings || []).find((x) => x.key === 'CLAUDE_MODEL'), ex = (D.model.settings || []).find((x) => x.key === 'CLAUDE_EFFORT');
  if (!mx || !ex) return null; // serveur plus ancien : rien à proposer
  const mf = confField(D, mx), ef = confField(D, ex);
  const table = (typeof S !== 'undefined' && S.cards && S.cards.teamHead && S.cards.teamHead.modelEfforts) || null;
  const effNote = el('div', 'dim');
  const refresh = () => {
    const m = D.d.v.CLAUDE_MODEL || '';
    const ok = typeof teamEffortsFor === 'function' && m && table ? teamEffortsFor(table, m) : null;
    if (ef.options) for (const o of Array.from(ef.options)) { const bad = !!ok && o.value !== '' && ok.indexOf(o.value) < 0; o.disabled = bad; o.title = bad ? 'non pris en charge par ' + m : ''; }
    effNote.textContent = 'Effectif au prochain lancement d\'un projet sans surcharge : ' + (m || 'défaut de Claude Code') + ' · ' + (D.d.v.CLAUDE_EFFORT || 'défaut de Claude Code') + ' (Mes paramètres) — les options de claude, la surcharge du projet et le settings.json du projet restent prioritaires.';
  };
  for (const n of [mf, ef]) if (n.addEventListener) n.addEventListener('change', () => { refresh(); const sv = box.save; if (sv) sv.disabled = !docChanges('conf').length; });
  refresh();
  const save = stBtn('Enregistrer le modèle et l\'effort', () => docSave('conf'));
  save.id = 'stclaudedef-save'; save.disabled = !docChanges('conf').length;
  box.save = save;
  const st = stDocStatus('conf', 'effet : réouverture du projet');
  const bar = el('div', 'stbar'); bar.append(save, st, stBtn('Voir dans Launcher › Claude Code', () => { stKeepClear(); ST.page = 'launcher'; ST.test = null; stRender(); }), el('span', 'dim', 'Par projet : Réglages du projet › Affichage.'));
  const body = el('div'); body.append(stForm([['Modèle', mf, mx.help || ''], ['Effort', ef, ex.help || '']]), effNote, bar);
  return box(body);
}
function stPageDefaults(p) {
  const d = ST.draft;
  p.append(el('h4', '', 'Défauts'), el('p', 'ex', 'Valeurs proposées à la création d\'un projet et à la première ouverture d\'un projet non configuré.'));
  const g = el('div', 'stsplit'); p.appendChild(g);
  const a = el('div');
  const bopts = [['', '(aucun)']].concat(d.backends.filter((b) => b.name).map((b) => [b.name, b.name]));
  const iopts = [['', '(aucune)']].concat(d.images.map((i) => [i, i]));
  if (d.defaults.image && !d.images.includes(d.defaults.image)) iopts.push([d.defaults.image, d.defaults.image]);
  a.appendChild(stForm([['Backend par défaut', stSelect(d.defaults.backend, bopts, (v) => { d.defaults.backend = v; })],
    ['Image par défaut', stSelect(d.defaults.image, iopts, (v) => { d.defaults.image = v; })]]));
  a.appendChild(el('p', 'stsub', 'Images proposées'));
  const t = el('table', 'sttable');
  d.images.forEach((im, i) => {
    const r = el('tr'); r.append(el('td', 'm', im), el('td'));
    r.lastChild.appendChild(stBtn('✕', () => { d.images.splice(i, 1); if (d.defaults.image === im) d.defaults.image = ''; stRenderPage(); stRenderFoot(); }, 'dg'));
    t.appendChild(r);
  });
  a.appendChild(t);
  const add = el('div', 'stbar'); const ni = stInput('', () => {}, 'image:tag', 'w');
  const doAdd = () => { const v = ni.value.trim(); if (!v || d.images.includes(v)) return; d.images.push(v); stRenderPage(); stRenderFoot(); };
  ni.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); doAdd(); } });
  add.append(ni, stBtn('+ Ajouter', doAdd)); a.appendChild(add);
  g.appendChild(stBox('Exécution', a));
  { const cb = stClaudeDefaultsBox(); if (cb) p.appendChild(cb); } // #451 (décision CDP, option A) : modèle et effort par défaut du COMPTE, aussi ici
  p.appendChild(urBox());
  // navigateur : affiché, modifiable en JSON (rubrique « Ce poste » au sous-lot suivant)
  const n = el('div');
  const bs = (d.defaults.browser_server) || null, bp = (d.defaults.browser_paths) || [];
  n.appendChild(el('p', 'note', 'Défaut de tous les postes, utilisé quand « Ce poste » ne définit rien. Modifiable pour l\'instant par « Éditer en JSON ».'));
  n.appendChild(stForm([['Serveur web', el('span', 'm', bs && bs.listen ? bs.listen : '(défaut)')], ['URL publiée', el('span', 'm', bs && bs.url ? bs.url : '(déduite)')]]));
  n.appendChild(el('p', 'stsub', 'Chemins pour le navigateur'));
  if (bp.length) {
    const t2 = el('table', 'sttable'); const h2 = el('tr'); for (const h of ['Vu par claude', 'Vu par le navigateur', 'Forme']) h2.appendChild(el('th', '', h)); t2.appendChild(h2);
    for (const x of bp) { const r = el('tr'); r.append(el('td', 'm', x.container || ''), el('td', 'm', x.host || ''), el('td', '', x.os || '')); t2.appendChild(r); }
    n.appendChild(t2);
  } else n.appendChild(el('div', 'dim', '(aucun)'));
}

// ── Rubriques des sous-lots suivants : renvoi à l'éditeur de texte ──────────
// ── Launcher, Conteneurs, Ce poste (#149, LOT-3.3) ──────────────────────────
// Trois documents lus par configModel (config.conf, env.yaml du launcher, hub =
// hubs.<machine> de backends.yaml) et écrits par configApply, chacun avec son
// brouillon, sa date, son résultat : même comportement que backends.yaml.
// #450 : deux documents config.conf. `conf` (« Mes paramètres › Launcher ») = le `conf` de l'identité, pour l'admin comme pour l'utilisateur (règle
// unique) : `space: 'me'`. `plat` (« Administration › Plateforme ») = le config.conf de la plateforme : aucun `space` (contrat desktop-dispatch, v8.4.0).
const DOCS = { conf: { kind: 'config.conf', space: 'me', pages: ['launcher'] }, plat: { kind: 'config.conf', pages: ['plateforme'] }, env: { kind: 'env.yaml', space: 'me', pages: ['conteneurs'] }, hub: { kind: 'hub', pages: ['poste', 'maquettes', 'web'] } };
const HUB_EFF = ['browser_paths', 'browser_server', 'browser_device', 'desktop_web']; // clés des rubriques « Serveur de maquettes » / « Interface web » : résolues par le Go (model.resolved)
const docArgs = (id) => (DOCS[id].space ? { kind: DOCS[id].kind, space: DOCS[id].space } : { kind: DOCS[id].kind });
const isConfDoc = (id) => !!DOCS[id] && DOCS[id].kind === 'config.conf';
const docOfPage = () => Object.keys(DOCS).find((k) => DOCS[k].pages.includes(ST.page)) || '';

// Format unique des paquets et délais du démarrage (#328) : une entrée = un paquet `[gestionnaire:]nom` ; délais réglables, espace utilisateur et projet seulement
const TM_FIELDS = [
  { key: 'packages', label: 'Installation des paquets', def: 300, min: 30, max: 1800 },
  { key: 'setup_command', label: 'Une étape de setup', def: 300, min: 10, max: 1800 },
  { key: 'setup', label: 'Setup en entier', def: 900, min: 30, max: 3600 },
];
const tmText = (m) => { const o = {}; for (const f of TM_FIELDS) o['t_' + f.key] = m && m[f.key] != null ? String(m[f.key]) : ''; return o; }; // préfixe t_ : les clés des délais ne doivent pas écraser celles des listes
function tmValue(t) { const o = {}; for (const f of TM_FIELDS) { const v = String((t && t['t_' + f.key]) || '').trim(); if (v !== '') o[f.key] = /^\d+$/.test(v) ? Number(v) : v; } return o; }
function tmChange(nt, ot, ch) { // brouillon texte → changement configApply ; rien si inchangé
  const nv = tmValue(nt), ov = tmValue(ot);
  if (JSON.stringify(nv) === JSON.stringify(ov)) return;
  ch.push(Object.keys(nv).length ? { op: 'set', at: ['timeouts'], value: nv } : { op: 'delete', at: ['timeouts'] });
}
function tmRows(t, onInput) { // trois champs numériques, construits avec stInput
  return TM_FIELDS.map((f) => {
    const i = stInput(t['t_' + f.key] || '', (v) => { t['t_' + f.key] = v; onInput(); }, String(f.def), 'w');
    i.inputMode = 'numeric'; i.title = 'de ' + f.min + ' à ' + f.max + ' s ; vide = ' + f.def + ' s';
    const w = el('span', 'stfont'); w.append(i, el('span', 'dim', 's'));
    return [f.label, w, 'de ' + f.min + ' à ' + f.max + ' s ; vide : ' + f.def + ' s'];
  });
}
const PKG_HINT = 'un paquet par ligne — « gh », ou préfixé pour une distribution : « apt:gh », « apk:github-cli », « dnf:gh ». Sans préfixe : toutes les images ; une ligne d\'un autre gestionnaire que celui de l\'image est ignorée. Une entrée = un paquet.';
const PKG_HINT_ROOT = PKG_HINT + ' Installés en root au démarrage du conteneur, avant l\'ouverture.';
const PKG_ALWAYS = ' tmux, git, curl, gh et sudo sont toujours installés : inutile de les déclarer.'; // conteneurs d\'utilisateur seulement
const pkgHint = () => PKG_HINT_ROOT + PKG_ALWAYS;
// ── Étapes setup / on_start : « une étape = un shell » (#437, M2 B ; contrat env-steps.md §7.1) ────────────────────────────────────────────────────────────
// Éditeur à blocs : seules les lignes « ## » séparent les étapes. Texte jamais stocké : construit depuis le tableau (stepsToText), relu à l'enregistrement
// (textToSteps). Fonctions pures (testées sous node). Élément d'étape : chaîne (une ou plusieurs lignes) | { name, run: [commandes] }.
const STEP_NAME_MAX = 80;
const stepHdr = (s) => /^##[ \t]*$/.test(s) || /^## [ \t]*\S/.test(s); // en-tête nommé (« ## nom ») ou sans nom (« ## » seul)
const stepBlank = (s) => /^\s*$/.test(s);
const stepEsc = (l, edge) => { const r = l.replace(/^\\+/, ''); return (stepHdr(r) || stepBlank(r)) && (l !== r || stepHdr(r) || edge) ? '\\' + l : l; };
function stepsToText(steps) {
  const out = []; let first = true;
  for (const s of Array.isArray(steps) ? steps : []) {
    let head = null, lines;
    if (typeof s === 'string') { if (stepBlank(s)) continue; lines = s.split('\n'); if (!first) head = '##'; }
    else if (s && typeof s === 'object') { head = '## ' + String(s.name == null ? '' : s.name); lines = []; for (const r of Array.isArray(s.run) ? s.run : []) lines.push(...String(r).split('\n')); }
    else continue;
    if (!first) out.push('');
    if (head != null) out.push(head);
    lines.forEach((l, i) => out.push(stepEsc(l, i === 0 || i === lines.length - 1)));
    first = false;
  }
  return out.join('\n');
}
// → { steps, errors: [{ line, msg }] } ; `list` = nom de la liste pour les refus (« setup, ligne 3 : … »)
function textToSteps(text, list) {
  const segs = [{ kind: 'pre', line: 1, lines: [] }], errors = [];
  String(text == null ? '' : text).split('\n').forEach((raw, i) => {
    const l = raw.replace(/\r$/, '');
    if (/^##[ \t]*$/.test(l)) segs.push({ kind: 'str', line: i + 1, lines: [] });
    else if (/^## [ \t]*\S/.test(l)) segs.push({ kind: 'named', line: i + 1, name: l.slice(3).trim(), lines: [] });
    else segs[segs.length - 1].lines.push(l);
  });
  const steps = [];
  for (const sg of segs) {
    let a = 0, b = sg.lines.length; while (a < b && stepBlank(sg.lines[a])) a++; while (b > a && stepBlank(sg.lines[b - 1])) b--;
    const ls = sg.lines.slice(a, b).map((l) => { const m = /^(\\+)(.*)$/.exec(l); return m && (stepHdr(m[2]) || stepBlank(m[2])) ? l.slice(1) : l; });
    if (sg.kind !== 'named') { const t = ls.join('\n'); if (!stepBlank(t)) steps.push(t); continue; }
    const where = list + ', ligne ' + sg.line + ' : ';
    if ([...sg.name].length > STEP_NAME_MAX) errors.push({ line: sg.line, msg: where + 'nom de l\'étape trop long (' + STEP_NAME_MAX + ' caractères au plus)' });
    else if (/[\u0000-\u001f\u007f-\u009f]/.test(sg.name)) errors.push({ line: sg.line, msg: where + 'nom de l\'étape : caractère de contrôle interdit' });
    else if (!ls.some((x) => !stepBlank(x))) errors.push({ line: sg.line, msg: where + 'l\'étape « ' + sg.name + ' » n\'a aucune commande' });
    else steps.push({ name: sg.name, run: ls });
  }
  return { steps, errors };
}
// libellé d'une étape (contrat §2) : `name`, sinon la première ligne non vide
const stepLabel = (s) => (s && typeof s === 'object' ? String(s.name || '') : (String(s).split('\n').find((x) => !stepBlank(x)) || '').trim());
const stepText = (s) => (s && typeof s === 'object' ? (Array.isArray(s.run) ? s.run : []).join('\n') : String(s));
function stepsSummary(res) {
  const n = res.steps.length; if (res.errors.length) return '';
  if (!n) return 'Lecture : aucune étape.';
  const cut = (t) => (t.length > 40 ? t.slice(0, 40) + '…' : t);
  const parts = res.steps.map((s, i) => { const t = stepText(s).split('\n'); return (i + 1) + ' « ' + cut(stepLabel(s)) + ' » (' + (typeof s === 'object' ? 'nommée, ' + t.length + ' commande' + (t.length > 1 ? 's' : '') : 'chaîne' + (t.length > 1 ? ', ' + t.length + ' lignes' : '')) + ')'; });
  const one = n === 1 && stepText(res.steps[0]).includes('\n') ? ' — un seul shell : une variable posée sur une ligne reste visible aux suivantes' : '';
  return 'Lecture : ' + n + ' étape' + (n > 1 ? 's' : '') + ' — ' + parts.join(', ') + one + '. Pour séparer des étapes, écris « ## » ou « ## nom » au-dessus de chacune.';
}
// zone de texte à blocs + résumé « Lecture : … » en direct (aucun avertissement, aucun blocage) ; `on(v)` reçoit le texte
function stepsArea(val, on, rows, list) {
  const box = el('div', 'stepsbox'), info = el('div', 'hint stepsinfo');
  const t = stArea(val, (v) => { on(v); upd(v); }, rows);
  const upd = (v) => { info.textContent = stepsSummary(textToSteps(v, list)); };
  upd(val); box.append(t, info); return box;
}
// changement d'une liste d'étapes : null = rien à écrire (texte inchangé, ou relu égal à l'original, ou refus : voir stepsErrors) ; sinon { empty, value }
function stepsChange(nt, ot, list) {
  if (nt === ot) return null;
  const n = textToSteps(nt, list); if (n.errors.length) return null;
  if (JSON.stringify(n.steps) === JSON.stringify(textToSteps(ot, list).steps)) return null;
  return { empty: !n.steps.length, value: n.steps };
}
const stepsErrors = (txt, keys) => { const ps = []; for (const k of keys) for (const e of textToSteps(txt[k], k).errors) ps.push({ severity: 'error', message: e.msg }); return ps; };
const STEPS_RULE = 'Seules les lignes « ## » séparent les étapes : le texte avant le premier « ## » est une étape ; « ## nom » ouvre une étape nommée, « ## » seul une étape sans nom. Une étape = un shell (bash -e, sinon sh -e), démarré dans le dossier du projet. Une ligne qui est « ## » ou commence par « ## » s\'écrit « \\## ».';
const SETUP_HINT = 'jouée sous ton uid (sudo possible) une fois tous les paquets installés, à la création ; le setup global passe avant celui du projet. ' + STEPS_RULE;
const ONSTART_HINT = 'jouée à chaque démarrage, une fois le projet prêt (après les paquets et le setup) ; global puis projet. ' + STEPS_RULE;
const PKG_NOTE = (n) => (n ? el('p', 'note warn', '⚠ ' + n) : null);

function docDraftOf(id, m) {
  const d = {};
  if (isConfDoc(id)) {
    d.v = {}; d.reset = {}; d.token = ''; d.tokenDel = false;
    for (const x of m.settings || []) d.v[x.key] = confDisplay(x, x.value);
  } else if (id === 'env') {
    d.txt = Object.assign({ packages: (m.packages || []).join('\n'), setup: stepsToText(m.setup), on_start: stepsToText(m.on_start) }, tmText(m.timeouts));
    d.note = m.packages_note || '';
  } else {
    // valeur EFFECTIVE de ce poste et de ce système (#183) : model.resolved, calculée par le Go champ par champ
    const s = Object.assign({}, m.settings || {}), rs = m.resolved || {};
    for (const k of HUB_EFF) if (rs[k] !== undefined) s[k] = rs[k];
    d.txt = {
      paths: (s.paths || []).map((x) => x.local + ' => ' + x.remote).join('\n'),
      browser_paths: (s.browser_paths || []).map((x) => x.container + ' => ' + x.host + (x.os ? ' | ' + x.os : '')).join('\n'),
      allow: ((s.browser_server || {}).allow || []).join('\n'),
    };
    const bs = s.browser_server || {}, ru = s.remote_user || {};
    d.f = { listen: bs.listen || '', url: bs.url || '', uid: ru.uid == null ? '' : String(ru.uid), gid: ru.gid == null ? '' : String(ru.gid), name: ru.name || '', home: ru.home || '', hub_cache: s.hub_cache || '', browser_device: s.browser_device || '', dweb: (s.desktop_web || {}).listen || '', dweb_lan: !!(s.desktop_web || {}).allow_lan, dweb_en: (s.desktop_web || {}).enabled == null ? null : !!(s.desktop_web || {}).enabled, dweb_url: (s.desktop_web || {}).url || '' };
  }
  return d;
}
function confDisplay(x, v) {
  switch (x.type) {
    case 'bool': return !!v && v !== '0' && v !== 0;
    case 'int': return v == null ? '' : String(v);
    case 'list': return (v || []).join('\n');
    case 'intlist': return (v || []).join(' ');
    default: return v == null ? '' : String(v);
  }
}
function confValue(x, v) {
  switch (x.type) {
    case 'bool': return !!v;
    case 'int': return Number(v);
    case 'list': return stLines(v);
    case 'intlist': return String(v).split(/[\s,]+/).filter(Boolean); // tableau de chaînes (contrat)
    default: return String(v);
  }
}

// Trace de diagnostic (#285) : console.warn horodaté « [réglages] » à chaque étape d'ouverture / de navigation (lue par F12 si une rubrique « fige »).
function stTrace(what, extra) { try { console.warn('[réglages] ' + new Date().toISOString().slice(11, 23) + ' ' + what, extra === undefined ? '' : extra); } catch (e) { /* console absente */ } }
// Délai de chargement d'un document / modèle : jamais d'attente sans fin — au-delà, la rubrique le dit (« chargement de … impossible »).
const stTimeout = (pr, ms, what) => Promise.race([pr, new Promise((_, rej) => setTimeout(() => rej(new Error('chargement de ' + what + ' impossible : pas de réponse en ' + Math.round(ms / 1000) + ' s')), ms))]);
async function docLoad(id, keep) {
  const dd = DOCS[id];
  if (!keep || !ST.docs[id]) ST.docs[id] = { loading: true };
  const seq = (dd.seq = (dd.seq || 0) + 1), t0 = Date.now(); // seule la DERNIÈRE lecture de ce document est prise en compte
  stTrace('docLoad ' + id + ' (' + dd.kind + ') : demandé');
  try {
    const r = await stTimeout(call('configModel', docArgs(id)), ST.loadMs || 10000, dd.kind);
    if (!ST.on || seq !== dd.seq) return;
    const old = ST.docs[id];
    ST.docs[id] = { loading: false, model: r.model, path: r.path, mtime: r.mtime, exists: r.exists, problems: r.problems || [], d: docDraftOf(id, r.model), o: docDraftOf(id, r.model), res: keep && old ? old.res : null };
    stTrace('docLoad ' + id + ' : reçu en ' + (Date.now() - t0) + ' ms');
  } catch (e) { if (seq !== dd.seq) return; ST.docs[id] = { loading: false, err: e.message }; stTrace('docLoad ' + id + ' : ÉCHEC ' + e.message); }
  if (ST.on && dd.pages.includes(ST.page)) { stSafe('page', () => stRenderPage(true)); stSafe('pied', stRenderFoot); }
}

function docChanges(id) {
  const D = ST.docs[id]; if (!D || !D.d) return [];
  const d = D.d, o = D.o, ch = [], put = (at, nv, ov, empty) => {
    if (JSON.stringify(nv) === JSON.stringify(ov)) return;
    ch.push(empty ? { op: 'delete', at } : { op: 'set', at, value: nv });
  };
  if (isConfDoc(id)) {
    for (const x of D.model.settings || []) {
      if (!x.editable) continue;
      if (x.type === 'secret') {
        if (d.tokenDel && x.set) ch.push({ op: 'delete', at: [x.key] });
        else if (d.token) ch.push({ op: 'set', at: [x.key], value: d.token });
        continue;
      }
      if (d.reset[x.key] && x.set) { ch.push({ op: 'delete', at: [x.key] }); continue; }
      if (d.v[x.key] !== o.v[x.key]) {
        const val = confValue(x, d.v[x.key]);
        if (!(x.type === 'int' && isNaN(val))) ch.push({ op: 'set', at: [x.key], value: val });
      }
    }
  } else if (id === 'env') {
    put(['packages'], stLines(d.txt.packages), stLines(o.txt.packages), !stLines(d.txt.packages).length);
    for (const k of ['setup', 'on_start']) { const c = stepsChange(d.txt[k], o.txt[k], k); if (c) ch.push(c.empty ? { op: 'delete', at: [k] } : { op: 'set', at: [k], value: c.value }); } // #437 : étapes, liste non modifiée = aucun set
    tmChange(d.txt, o.txt, ch);
    if (ch.length && D.d.note) { // le fichier portait encore packages_by_manager (`packages_note`) : retiré à l'enregistrement, ses entrées (déjà converties dans « Paquets ») sont réécrites. Jamais de delete d'une clé absente (#345 : le serveur le refuse)
      for (const c of ch) if (c.op === 'delete' && c.at.length === 1 && c.at[0] === 'packages') { c.op = 'set'; c.value = []; } // `packages` peut être absent du fichier (seul packages_by_manager) : set [] plutôt qu'un delete refusé
      if (!ch.some((c) => c.at[0] === 'packages' && c.op === 'set')) ch.push({ op: 'set', at: ['packages'], value: stLines(d.txt.packages) });
      ch.push({ op: 'delete', at: ['packages_by_manager'] });
    }
  } else {
    const pa = (t) => stLines(t).map((l) => { const [a, b] = l.split('=>'); return { local: (a || '').trim(), remote: (b || '').trim() }; });
    const bp = (t) => stLines(t).map((l) => { const [a, rest] = l.split('=>'); const [h, os] = (rest || '').split('|'); const r = { container: (a || '').trim(), host: (h || '').trim() }; if (os && os.trim()) r.os = os.trim(); return r; });
    put(['paths'], pa(d.txt.paths), pa(o.txt.paths), !pa(d.txt.paths).length);
    put(['browser_paths'], bp(d.txt.browser_paths), bp(o.txt.browser_paths), !bp(d.txt.browser_paths).length);
    // objets entiers : le Go fusionne clé à clé et retire les clés vides ou absentes ; delete seulement si le fichier avait des clés
    const str = (v) => (v.trim() ? v.trim() : undefined), num = (v) => (v === '' ? undefined : Number(v));
    const clean = (o2) => { const r = {}; for (const k of Object.keys(o2)) if (o2[k] !== undefined) r[k] = o2[k]; return r; };
    const al = (t) => { const a = stLines(t); return a.length ? a : undefined; };
    const bsv = (D2) => clean({ listen: str(D2.f.listen), url: str(D2.f.url), allow: al(D2.txt.allow) });
    const ruv = (f) => clean({ uid: num(f.uid), gid: num(f.gid), name: str(f.name), home: str(f.home) });
    put(['browser_server'], bsv(d), bsv(o), !Object.keys(bsv(d)).length);
    const dwv = (D2) => clean({ enabled: D2.f.dweb_en == null ? undefined : D2.f.dweb_en, listen: str(D2.f.dweb || ''), allow_lan: D2.f.dweb_lan ? true : undefined, url: str(D2.f.dweb_url || '') });
    put(['desktop_web'], dwv(d), dwv(o), !Object.keys(dwv(d)).length);
    put(['remote_user'], ruv(d.f), ruv(o.f), !Object.keys(ruv(d.f)).length);
    put(['hub_cache'], d.f.hub_cache.trim(), o.f.hub_cache.trim(), !d.f.hub_cache.trim());
    put(['browser_device'], d.f.browser_device.trim(), o.f.browser_device.trim(), !d.f.browser_device.trim());
  }
  return ch;
}
// adresse d'écoute normalisée : '' pour off/vide, port seul = boucle locale
function dwNorm(v) {
  v = (v || '').trim();
  if (!v || v.toLowerCase() === 'off') return '';
  return /^\d+$/.test(v) ? '127.0.0.1:' + v : v;
}
// l'interface web est allumée : `enabled` explicite, sinon déduit de l'adresse d'écoute (règle v6.2.0)
const dwOn = (f) => (f.dweb_en != null ? f.dweb_en : dwNorm(f.dweb) !== '');
const DW_DEFAULT = '127.0.0.1:8787'; // adresse proposée à l'allumage sans adresse
function dwLoopback(a) {
  const h = a.replace(/:\d+$/, '').replace(/^\[|\]$/g, '');
  return h === 'localhost' || h === '::1' || /^127\./.test(h);
}
function docLocalProblems(id) {
  const D = ST.docs[id], ps = [];
  if (!D || !D.d) return ps;
  if (id === 'env') ps.push(...stepsErrors(D.d.txt, ['setup', 'on_start'])); // #437 : refus nommés avec numéro de ligne
  if (isConfDoc(id)) {
    for (const x of D.model.settings || []) {
      if (x.key === 'IDENTITY' && x.editable && !D.d.reset[x.key]) { // #299 (mode B) : forme du contrat §1.1, comme le serveur (core.ValidIdentity) ; vide = mode A
        const v = String(D.d.v[x.key] == null ? '' : D.d.v[x.key]).trim();
        if (v && !ST_IDENTITY_RE.test(v)) ps.push({ severity: 'error', message: 'IDENTITY : identité invalide (config.conf) : « ' + v + ' » — github-<id numérique> ou local-<nom> attendu' });
      }
      if (!x.editable || x.type !== 'int' || D.d.reset[x.key]) continue;
      const v = D.d.v[x.key], n = Number(v);
      if (v === '' || isNaN(n) || !Number.isInteger(n) || (x.min != null && n < x.min) || (x.max != null && n > x.max))
        ps.push({ severity: 'error', message: x.label + ' : entier' + (x.min != null ? ' ≥ ' + x.min : '') + (x.max != null ? ' ≤ ' + x.max : '') + ' attendu' });
    }
  } else if (id === 'hub') {
    // Interface web (#163, #183) : éteinte, ses adresses ne sont pas contrôlées ; allumée sans adresse = erreur de réglage
    const dw = dwNorm(D.d.f.dweb);
    if (dwOn(D.d.f)) {
      if (!dw) ps.push({ severity: 'error', message: 'Interface web activée sans adresse d\'écoute' });
      else if (dw === dwNorm(D.d.f.listen || '127.0.0.1:8765')) ps.push({ severity: 'error', message: 'Interface web : même adresse que le serveur de maquettes (' + dw + ') — deux serveurs distincts, choisir un autre port' });
      else if (!dwLoopback(dw)) {
        if (!D.d.f.dweb_lan) ps.push({ severity: 'error', message: 'Interface web : écoute hors de la boucle locale (' + dw + ') — cocher « Autoriser l\'accès depuis le réseau » pour la confirmer' });
        else ps.push({ severity: 'warning', message: '⚠ Interface web ouverte au réseau (' + dw + ') : ' + (dwNoToken() ? 'sans jeton, toute machine qui atteint cette adresse pilote ce poste (terminaux, projets). Garder l\'écoute sur la boucle locale ou derrière une adresse publique en https.' : 'le jeton circule en clair en HTTP et toute machine qui l\'obtient pilote ce poste (terminaux, projets). Préférer un tunnel SSH ou TLS et garder l\'écoute sur la boucle locale.') });
      }
    }
    // adresse publique (#171) : http(s)://hôte[:port], sans chemin, paramètres ni identifiants
    const pu = (D.d.f.dweb_url || '').trim();
    if (pu && !/^https?:\/\/[^\/?#@\s]+$/i.test(pu)) ps.push({ severity: 'error', message: 'Interface web : adresse publique « ' + pu + ' » invalide — forme http(s)://hôte[:port], sans chemin, paramètres ni identifiants' });
    for (const k of ['uid', 'gid']) if (D.d.f[k] !== '' && !/^\d+$/.test(D.d.f[k])) ps.push({ severity: 'error', message: 'utilisateur distant : ' + k + ' numérique attendu' });
  }
  return ps;
}
const docDirty = () => Object.keys(DOCS).some((id) => docChanges(id).length > 0);

async function docSave(id) {
  const D = ST.docs[id]; const ch = docChanges(id); if (!D || !ch.length) return;
  let r;
  try { r = await call('configApply', Object.assign(docArgs(id), { path: '', mtime: D.mtime, changes: ch })); } catch (e) { D.res = { problems: [{ severity: 'error', message: 'enregistrement impossible : ' + stErrText(e) }] }; stRender(); return; } // jamais un échec muet (#451)
  if (r && r.ok === false && !r.conflict && !r.invalid) { D.res = { problems: [{ severity: 'error', message: r.msg || 'refusé' }] }; stRender(); return; }
  if (r.conflict) { D.res = { conflict: true, mtime: r.mtime }; stRender(); return; } // stRender (page + pied) : la page Défauts n'a pas docFoot, sa boîte doit être redessinée (#451)
  if (r.invalid) { D.res = { problems: r.problems || [] }; stRender(); return; }
  const warn = (r.problems || []).filter((p) => p.severity !== 'error');
  if (typeof layoutDrop === 'function') { layoutDrop(); if (typeof paintLayoutButton === 'function') paintLayoutButton(); } // LAYOUT_MODE global peut avoir changé
  await docLoad(id);
  if (ST.docs[id]) ST.docs[id].res = { saved: true, note: r.note || '', warn: r.warn || '', problems: warn, apply: r.apply || null };
  stRender();
}

function docFoot(f, id) {
  const D = ST.docs[id] || { loading: true };
  const left = el('div', 'stmsg');
  const res = D.res;
  const probs = docLocalProblems(id).concat(res && res.problems ? res.problems : [], res ? [] : D.problems || []);
  const errs = probs.filter((p) => p.severity === 'error').length;
  if (res && res.conflict) {
    left.append(el('span', 't-orange', 'Le fichier a changé sur le disque depuis son ouverture. '));
    const rel = el('button', 'btn sm', 'Recharger (perdre mes modifications)'); rel.onclick = async () => { await docLoad(id); stRender(); };
    const ow = el('button', 'btn sm danger', 'Écraser avec ma version'); ow.onclick = () => { D.mtime = res.mtime; D.res = null; docSave(id); };
    left.append(rel, ow);
  } else if (probs.length) {
    for (const p of probs) left.appendChild(el('div', 'ceprob ' + (p.severity === 'error' ? 't-red' : 't-yellow'), (p.severity === 'error' ? '✗ ' : '⚠ ') + (p.line ? 'ligne ' + p.line + ' : ' : '') + p.message));
  } else if (res && res.saved) {
    left.appendChild(el('span', 't-green', '✓ Enregistré (version précédente gardée en .bak).' + savedNote(res.note)));
    if (res.warn) left.appendChild(el('span', 't-orange', ' ⚠ ' + res.warn)); // enregistré avec avertissement (ex. backend injoignable)
  } else if (D.loading) left.appendChild(el('span', 'dim', 'Chargement…'));
  else left.appendChild(el('span', 't-green', '✓ valide'));
  const txt = el('button', 'btn', 'Éditer en JSON'); txt.onclick = () => stText(ST_KIND[ST.page], (DOCS[docOfPage()] || {}).space);
  const cancel = el('button', 'btn', 'Annuler'); cancel.onclick = () => stClose();
  const save = el('button', 'btn pri', 'Enregistrer'); save.id = 'stsave';
  const n = docChanges(id).length;
  save.disabled = !n || errs > 0 || !D.d;
  save.title = errs ? 'Corriger les erreurs avant d\'enregistrer' : !n ? 'aucun changement' : '';
  save.onclick = () => docSave(id);
  f.append(left, el('span', 'sp'), txt, cancel, save);
}

// page d'un document : en-tête, état de chargement ou d'erreur
function docPage(p, id, title, intro, build) {
  const D = ST.docs[id];
  p.append(el('h4', '', title), el('p', 'ex', intro));
  if (!D || D.loading) { p.appendChild(el('p', 'dim', 'Chargement…')); return; }
  if (D.err) { p.appendChild(el('div', 't-red', 'Lecture impossible : ' + D.err + ' — utiliser « Éditer en JSON ».')); return; }
  build(D);
}

function confField(D, x) {
  const d = D.d;
  const touch = (v) => { d.v[x.key] = v; d.reset[x.key] = false; };
  let node;
  if (!x.editable) {
    node = el('span', 'dim', 'forme non reconnue' + (x.why ? ' (' + x.why + ')' : '') + ' : à modifier par « Éditer en JSON »');
    return node;
  }
  if (x.type === 'secret') {
    const w = el('span', 'stfont secwrap');
    // œil (#227) : valeur demandée au clic, affichée dans un <span> en lecture seule (jamais un champ), re-masquée après 30 s
    const disp = el('span', 'secdisp'); disp.setAttribute('aria-live', 'polite');
    const tx = el('span', 'sectxt'); const hint = el('span', 'mut');
    const eb = el('button', 'eye'); eb.type = 'button'; eb.textContent = '👁';
    const off = !canReveal(x); // accès distant (reveal:false) ou serveur sans révélation : œil grisé
    const eye = createEye(() => call('secretReveal', Object.assign(docArgs(platform ? 'plat' : 'conf'), { key: x.key })), (st) => {
      tx.textContent = st.shown ? st.value : (x.set ? '••••••••••••••••' : '');
      hint.textContent = st.shown ? 'masqué dans ' + st.left + ' s' : st.busy ? '…' : (x.set ? '(défini)' : '(non défini)');
      disp.classList.toggle('rev', st.shown);
      eb.textContent = st.shown ? '◡' : '👁'; eb.title = st.shown ? 'Masquer' : 'Afficher';
      if (st.msg) { msgEl.textContent = st.msg; } else msgEl.textContent = '';
    });
    const msgEl = el('div', 'fe err');
    disp.append(tx, hint, eb);
    if (off) { eb.disabled = true; eb.title = 'indisponible à distance — afficher depuis la fenêtre native ou l\'accès local'; }
    else eb.onclick = () => eye.toggle();
    tx.textContent = x.set ? '••••••••••••••••' : ''; hint.textContent = x.set ? '(défini)' : '(non défini)'; eb.title = 'Afficher';
    if (!x.set) eb.disabled = true;
    const i = el('input', 'stin'); i.type = 'password'; i.autocomplete = 'off'; i.placeholder = x.set ? 'saisir pour remplacer' : '(non défini)';
    i.addEventListener('input', () => { d.token = i.value; d.tokenDel = false; stRenderFoot(); });
    w.append(disp, msgEl, i);
    if (off && x.set) w.appendChild(el('div', 'mut', '👁 indisponible à distance — afficher depuis la fenêtre native ou l\'accès local'));
    if (x.set) w.appendChild(stBtn('Retirer', () => { d.tokenDel = true; d.token = ''; i.value = ''; i.placeholder = 'sera retiré à l\'enregistrement'; stRenderFoot(); }));
    return w;
  }
  if (x.type === 'bool') node = stCheck(d.v[x.key], 'activé', (c) => { touch(c); stRenderFoot(); });
  else if (x.type === 'enum') node = stSelect(d.v[x.key], (x.options || []).map((o) => [o, (x.key === 'LAYOUT_MODE' && LAYOUT_LABELS[o]) || (o === '' && (x.key === 'CLAUDE_MODEL' || x.key === 'CLAUDE_EFFORT') ? 'Défaut de Claude Code' : o)]), (v) => touch(v));
  else if (x.type === 'list') node = stArea(d.v[x.key], (v) => touch(v), 2);
  else if (x.type === 'int') { node = stInput(d.v[x.key], (v) => touch(v), '', 'w'); node.inputMode = 'numeric'; }
  else node = stInput(d.v[x.key], (v) => touch(v), x.type === 'intlist' ? 'nombres séparés par des espaces' : '');
  return node;
}

// pastille d'effet (#226) : bulle au survol, au focus clavier ou à l'appui ; fermée par Échap, en quittant, ou par un second appui
function effBadge(x) {
  const ops = ((S.snap && S.snap.rows) || []).filter((r) => r.open && r.kind === 'project').map((r) => ({ name: r.name, path: r.path }));
  const b = effectBubble(x, ops); if (!b) return null;
  const wrap = el('span', 'effwrap');
  const badge = el('button', 'eff ' + b.meta.cls, b.meta.label); badge.type = 'button'; badge.setAttribute('aria-haspopup', 'true');
  const bub = el('div', 'effbub hidden'); bub.setAttribute('role', 'tooltip');
  bub.append(el('div', 'effh ' + b.meta.cls, b.meta.label), el('div', '', ''));
  bub.lastChild.append(el('b', '', b.title + ' : '), document.createTextNode(b.why));
  if (b.doText) bub.append(el('div', '', b.doText));
  if (b.shell) bub.append(el('div', 'mut', 'Coque Linux : ' + b.shell));
  if (b.link) { const lk = el('button', 'link', b.link.text); lk.type = 'button'; lk.onclick = () => { runEffectLink(b.link); bub.classList.add('hidden'); }; bub.append(lk); }
  let pin = false, tm = null;
  const open = () => { clearTimeout(tm); bub.classList.remove('hidden'); };
  const close = () => { pin = false; bub.classList.add('hidden'); };
  wrap.addEventListener('mouseenter', open);
  wrap.addEventListener('mouseleave', () => { if (!pin) { tm = setTimeout(close, 150); } });
  wrap.addEventListener('focusin', open);
  wrap.addEventListener('focusout', (e) => { if (!wrap.contains(e.relatedTarget) && !pin) close(); });
  badge.onclick = (e) => { e.preventDefault(); if (pin) close(); else { pin = true; open(); } }; // appui (tactile) : ouvre, un second appui ferme
  wrap.addEventListener('keydown', (e) => { if (e.key === 'Escape' && !bub.classList.contains('hidden')) { e.stopPropagation(); e.preventDefault(); close(); badge.focus(); } });
  wrap.append(badge, bub);
  return wrap;
}
// rappel d'après enregistrement (#226) : seulement les options modifiées, actions proposées (jamais automatiques)
function applyBar(p, D) {
  const rem = D.res && D.res.apply ? applyReminder(D.res.apply, (k) => { const s = (D.model.settings || []).find((y) => y.key === k); return s ? s.label : k; }) : null;
  if (!rem) return;
  const bar = el('div', 'applybar');
  const txt = el('div', 'at'); txt.append(el('b', 't-green', '✓ Enregistré'), document.createTextNode(' — ' + rem.lines.join(' · ')));
  bar.appendChild(txt);
  for (const a of rem.actions) { const bt = el('button', 'btn sm', a.text); bt.onclick = () => runEffectLink(a); bar.appendChild(bt); }
  const x = el('button', 'btn sm', '✕'); x.title = 'Masquer'; x.onclick = () => { D.res.apply = null; bar.remove(); }; bar.appendChild(x);
  p.appendChild(bar);
}
// Deux pages, un seul composant (#285, Q1 « scinder ») : « Mes paramètres › Launcher » = clés communes (admin et utilisateur), « Administration › Plateforme »
// = clés réservées (Projets, Couleurs, CLAUDE_CONFIG_DIR, GITHUB_TOKEN…). Les valeurs ne bougent pas : seule la page change.
function stPageConf(p) {
  const platform = ST.page === 'plateforme';
  const inScope = (x) => (platform ? !ST_COMMON_KEYS.has(x.key) : ST_COMMON_KEYS.has(x.key));
  docPage(p, platform ? 'plat' : 'conf', platform ? 'Plateforme' : 'Launcher', platform ? 'Réglages réservés à l\'administrateur de la plateforme (dossiers de projets, couleurs, compte Claude, jeton GitHub).' : 'Réglages généraux du launcher, communs aux interfaces Linux et Windows.', (D) => {
    const bySet = {};
    for (const x of (D.model.settings || []).filter(inScope)) (bySet[x.group] = bySet[x.group] || []).push(x);
    applyBar(p, D);
    if (platform && stAdmin() && !accProxy()) p.appendChild(csBox()); // #436 : mode poste, bandeau des droits des conteneurs
    // Mise en page des panes (#153) : boîte dédiée en tête de page (LAYOUT_MODE, LAYOUT_LEFT_LEADER_PCT), pas noyée dans « Teams et panes »
    const layKeys = ['LAYOUT_MODE', 'LAYOUT_LEFT_LEADER_PCT'], layLabels = { LAYOUT_MODE: 'Mise en page des panes', LAYOUT_LEFT_LEADER_PCT: 'Largeur du leader (leader à gauche, %)' };
    const confRow = (x, label) => {
      const hint = [x.help, x.set ? '' : 'défaut : ' + confShow(x)].filter(Boolean).join(' · ');
      const cell = el('div', 'effcell'); cell.appendChild(confField(D, x)); const eb0 = effBadge(x); if (eb0) cell.appendChild(eb0);
      if (x.editable && x.set) {
        const rb = stBtn('↺ défaut', () => { D.d.v[x.key] = confDisplay(x, x.default); D.d.reset[x.key] = true; stRenderPage(); stRenderFoot(); }, 'dim');
        rb.title = 'retirer la ligne du fichier (valeur par défaut : ' + confShow(x) + ')'; cell.appendChild(rb);
      }
      return [label || x.label, cell, hint];
    };
    const layRows = (D.model.settings || []).filter((x) => inScope(x) && layKeys.includes(x.key)).sort((a, b) => layKeys.indexOf(a.key) - layKeys.indexOf(b.key)).map((x) => confRow(x, layLabels[x.key]));
    if (layRows.length) {
      layRows.push(['', el('span'), 'Chaque projet peut avoir la sienne : Réglages du projet › Mise en page des panes, ou le bouton à droite de la barre d\'onglets.']);
      p.appendChild(stBox('Mise en page des panes', stForm(layRows)));
    }
    let ghDone = false, clDone = false;
    for (const g of D.model.groups || []) {
      const rows = [];
      const hideOn = (bySet[g.id] || []).find((x) => x.key === 'TEAM_HIDE_IDLE_ENABLED'), hideDelay = (bySet[g.id] || []).find((x) => x.key === 'TEAM_HIDE_IDLE');
      if (hideOn && hideDelay && hideOn.editable && hideDelay.editable) rows.push(stHideIdleRow(D, hideOn, hideDelay)); // variante A (#188) : commutateur et délai sur une ligne
      for (const x of bySet[g.id] || []) {
        if (layKeys.includes(x.key)) continue;
        if (hideOn && hideDelay && hideOn.editable && hideDelay.editable && (x.key === 'TEAM_HIDE_IDLE_ENABLED' || x.key === 'TEAM_HIDE_IDLE')) continue;
        const insecure = x.key === 'ATTENTION_NOTIFY' && isWebClient() && window.isSecureContext === false ? 'cette page n\'est pas en contexte sécurisé (https ou localhost) : pas de notification dans ce navigateur, badge seul' : '';
        const hint = [x.help, insecure, x.set ? '' : 'défaut : ' + (x.type === 'secret' ? '(aucun)' : confShow(x))].filter(Boolean).join(' · ');
        const cell = el('div', 'effcell'); cell.appendChild(confField(D, x)); const eb1 = effBadge(x); if (eb1) cell.appendChild(eb1);
        if (x.editable && x.type !== 'secret' && x.set) {
          const r = stBtn('↺ défaut', () => { D.d.v[x.key] = confDisplay(x, x.default); D.d.reset[x.key] = true; stRenderPage(); stRenderFoot(); }, 'dim');
          r.title = 'retirer la ligne du fichier (valeur par défaut : ' + confShow(x) + ')'; cell.appendChild(r);
        }
        rows.push([x.label, cell, hint]);
      }
      if (rows.length) p.appendChild(stBox(g.label, stForm(rows)));
      if (g.id === 'conso' && !platform) { stPageClaudeUser(p); clDone = true; } // admin ET utilisateur (parité, D6) // jeton claude (setup-token) : boîte « Claude » sous « Consommation » (#286)
      if (!rows.length && g.id === 'github' && !platform) { stPageGithubUser(p); ghDone = true; } // groupe sans clé : boîte §8 (PAT / jeton de la connexion)
    }
    if (!platform && !ghDone) stPageGithubUser(p);
    if (!platform && !clDone) stPageClaudeUser(p);
    if (platform && (D.model.unrecognized || []).length) {
      const b = el('div');
      b.append(el('p', 'note', 'Variables de config.conf écrites sous une forme non reconnue (boucle, eval, +=, valeur composée…) : elles sont conservées telles quelles et ne se modifient que dans l\'éditeur JSON.'), el('p', 'm', D.model.unrecognized.join(', ')));
      b.appendChild(stBtn('Éditer en JSON', () => stText('config.conf')));
      p.appendChild(stBox('Non modifiables ici', b));
    }
  });
}
// masquage des teammates inactifs (#188, variante A) : « [commutateur] Masquer après [30] s » ; désactivé, le délai reste affiché, grisé
function stHideIdleRow(D, on, delay) {
  const d = D.d, enabled = !!d.v[on.key];
  const w = el('span', 'stfont');
  const l = el('label', 'stsw' + (enabled ? ' on' : ''));
  const c = el('input'); c.type = 'checkbox'; c.checked = enabled;
  c.addEventListener('change', () => {
    d.v[on.key] = c.checked; d.reset[on.key] = false;
    if (c.checked && (String(d.v[delay.key]).trim() === '' || Number(d.v[delay.key]) === 0)) { d.v[delay.key] = '30'; d.reset[delay.key] = false; } // délai à 0 : on propose 30 s
    stRenderPage(); stRenderFoot();
  });
  l.append(c, el('span', 'knob'), el('span', 'lbl', 'Masquer après'));
  const i = stInput(d.v[delay.key], (v) => { d.v[delay.key] = v; d.reset[delay.key] = false; }, '', 'w');
  i.inputMode = 'numeric'; i.disabled = !enabled;
  w.append(l, i, el('span', enabled ? '' : 'dim', 's'));
  const eb2 = effBadge(on); if (eb2) w.appendChild(eb2);
  const hint = enabled ? 'teammates inactifs depuis ce délai : panes cachés ; 0 = jamais ; le leader et les actifs restent visibles' : 'masquage désactivé : aucun teammate n\'est caché (y compris ceux cachés à la main), le double-clic de masquage est indisponible ; délai conservé pour le rallumage';
  return ['Masquage des inactifs', w, hint];
}
function confShow(x) {
  const v = x.default;
  if (x.type === 'bool') return v && v !== '0' ? 'activé' : 'désactivé';
  if (Array.isArray(v)) return v.length ? v.join(' ') : '(vide)';
  return v == null || v === '' ? '(vide)' : String(v);
}

function stPageEnv(p) {
  docPage(p, 'env', 'Conteneurs — ajouts communs', 'Ajouté à l\'environnement de chaque conteneur, avant ce que demandent le template et le projet.', (D) => {
    const t = D.d.txt, f = [];
    f.push(['Paquets', stArea(t.packages, (v) => { t.packages = v; }, 4), pkgHint()]);
    f.push(['setup', stepsArea(t.setup, (v) => { t.setup = v; }, 6, 'setup'), SETUP_HINT]);
    f.push(['on_start', stepsArea(t.on_start, (v) => { t.on_start = v; }, 4, 'on_start'), ONSTART_HINT]);
    const nt = PKG_NOTE(D.d.note), box = el('div');
    if (nt) box.appendChild(nt);
    box.appendChild(stForm(f));
    p.appendChild(stBox('Outillage du launcher', box, el('span', 'dim', 'env.json (launcher)')));
    { const ff = tmRows(t, () => stRenderFoot()); p.appendChild(stBox('Délais du démarrage', stForm(ff), el('span', 'dim', 'secondes'))); }
  });
}

// ── Rubriques « Serveur de maquettes » (browser_server) et « Interface web » (desktop_web) — #183, maquette C' ──
// Deux réglages distincts, deux pages. Lecture seule depuis un client web (#163) ; verrouillée en mode serveur
// (`desktop --web` : webUI.server, l'interface est le processus lui-même).
const DW_RO = 'lecture seule depuis un navigateur : à modifier dans la fenêtre native du poste';
const DW_SRV = 'mode serveur : réglage verrouillé, fixé au lancement du processus';
const dwSnap = () => (S.snap && S.snap.webUI) || { state: 'off' };
const dwServer = () => !!dwSnap().server;
const dwNoToken = () => dwSnap().access === 'none'; // mode d'accès effectif (webUI.access, LOT-4.4) : sans jeton ni session
const dwLocked = () => isWebClient() || dwServer(); // webUI : commutateur, adresses, jeton
function dwRo(c) { if (isWebClient()) { c.readOnly = true; c.title = DW_RO; } return c; }
function dwLock(c) { // champ de l'interface web : lecture seule (client web ou mode serveur)
  if (dwLocked()) { c.readOnly = true; c.title = dwServer() ? DW_SRV : DW_RO; c.classList.add('ro'); }
  return c;
}
const dwBandeau = () => (isWebClient() ? el('p', 'stband ro', '🔒 ' + DW_RO + '.')
  : dwServer() ? el('p', 'stband srv', '🔒 ' + DW_SRV + ' (adresse ' + (dwNoToken() ? '' : 'et jeton ') + 'propres au processus).') : null);

// commutateur (case en forme d'interrupteur) : à l'allumage sans adresse, propose 127.0.0.1:8787
function dwSwitch(f) {
  const on = dwServer() ? true : dwOn(f);
  const l = el('label', 'stsw' + (on ? ' on' : '') + (dwLocked() ? ' ro' : ''));
  const c = el('input'); c.type = 'checkbox'; c.checked = on; c.disabled = dwLocked();
  c.addEventListener('change', () => {
    f.dweb_en = c.checked;
    if (c.checked && !dwNorm(f.dweb)) f.dweb = DW_DEFAULT;
    stRenderPage(); stRenderFoot();
  });
  l.append(c, el('span', 'knob'), el('span', 'lbl', dwServer() ? 'Activée — mode serveur' : isWebClient() ? (on ? 'Activée — lecture seule' : 'Désactivée — lecture seule') : on ? 'Activée' : 'Désactivée'));
  if (dwLocked()) l.title = dwServer() ? DW_SRV : DW_RO;
  return l;
}

// état courant de l'interface web (instantané `webUI`), ouverture dans le navigateur et régénération du jeton
// (fenêtre native seulement) ; rafraîchi à chaque instantané tant que la page est ouverte (dwRefresh)
function dwFill(box) {
  box.textContent = '';
  const w = dwSnap();
  const txt = w.state === 'on' ? '● active sur ' + w.listen + (w.lan ? ' — ouverte au réseau' : '') + (w.msg ? ' — ' + w.msg : '') : w.state === 'error' ? '✕ ' + (w.msg || 'erreur') : '○ désactivée';
  box.append(el('span', w.state === 'on' ? (w.lan ? 't-orange' : 't-green') : w.state === 'error' ? 't-red' : 'dim', txt));
  if (w.state === 'on' && w.url) box.append(el('span', 'dim', 'atteinte par ' + w.url));
  if (w.state === 'on' && !dwLocked()) {
    box.append(stBtn('Ouvrir dans le navigateur', async () => {
      try { const r = await call('webUIOpen', {}); if (r && r.ok === false) flash('⚠ ' + (r.msg || 'ouverture impossible')); } catch (e) { /* signalé par call */ }
    }, '', 'webUIOpen'));
  } else if (w.state === 'on' && isWebClient()) box.append(el('span', 'dim', '(ouverture et jeton : fenêtre native seulement)'));
}
function dwStatus() { const b = el('span', 'stfont'); b.id = 'dwstatus'; dwFill(b); return b; }
function dwRefresh() { const b = document.getElementById('dwstatus'); if (b && b.isConnected) dwFill(b); }

async function dwRegen() {
  try { const r = await call('webUIRegen', {}); flash(r && r.ok === false ? '⚠ ' + (r.msg || 'régénération impossible') : (r && r.msg) || 'jeton régénéré : les navigateurs déjà ouverts doivent repasser par « Ouvrir dans le navigateur »'); } catch (e) { /* signalé par call */ }
}

// surcharges propres au système : indication par clé (même règle que « Ce poste »)
// provenance d'un réglage résolu : champs `reglage.champ` de model.resolved.sources ; rien quand la valeur est celle de la machine ou absente
function hubSrc(m, reglage, champs) {
  const src = (m.resolved && m.resolved.sources) || {}, out = [];
  for (const c of champs) { const o = src[c ? reglage + '.' + c : reglage]; if (o && o !== 'hub' && !out.includes(o)) out.push(o); }
  return out.length ? '⚠ valeur ' + out.map((o) => (o === 'defaults' ? 'des défauts' : 'propre à ' + o)).join(' et ') + ' : modifiée à cet endroit' : '';
}
const hubOv = (m) => ({ hint: (k) => hubSrc(m, k, ['']) });

function stPageWeb(p) {
  const D0 = ST.docs.hub;
  docPage(p, 'hub', 'Interface web' + (D0 && D0.model ? ' — ' + D0.model.hub : ''), (dwNoToken() ? 'Le launcher complet dans un navigateur, sans jeton : l\'accès est limité par le réseau. ' : 'Le launcher complet dans un navigateur, protégé par un jeton. ') + 'Réglage propre à cette machine.', (D) => {
    const f = D.d.f, ov = hubSrc(D.model, 'desktop_web', ['listen', 'allow_lan', 'enabled', 'url']), off = !dwServer() && !dwOn(f);
    const bd = dwBandeau(); if (bd) p.appendChild(bd);
    // Activation
    const act = el('div');
    act.appendChild(dwStatus());
    p.appendChild(stBox('Activation', act, dwSwitch(f)));
    // Adresses
    const ec = el('span', 'stfont');
    ec.append(dwLock(stInput(dwServer() ? (dwSnap().listen || '') : f.dweb, (v) => { f.dweb = v; }, DW_DEFAULT)),
      (() => {
        const c = stCheck(dwServer() ? !!dwSnap().lan : f.dweb_lan, 'Autoriser l\'accès depuis le réseau', (v) => { f.dweb_lan = v; stRenderFoot(); });
        if (dwLocked()) { const k = c.querySelector('input'); if (k) { k.disabled = true; c.title = dwServer() ? DW_SRV : DW_RO; } }
        return c;
      })());
    // adresse publique (#171) : affichée ; le champ éditable arrive au LOT-2.2
    const pub = dwLock(stInput(dwServer() ? (dwSnap().url || '') : f.dweb_url, (v) => { f.dweb_url = v; }, '(aucune — accès direct)'));
    const ad = stForm([
      ['Écoute', ec, (dwLocked() ? (dwServer() ? DW_SRV : DW_RO) + ' · ' : 'off, un port (boucle locale) ou hôte:port · différente du serveur de maquettes · hors boucle locale : la case est obligatoire ; ' + (dwNoToken() ? 'sans jeton, toute machine qui atteint cette adresse pilote ce poste' : 'le jeton circule en HTTP, préférer un tunnel SSH/TLS') + ' ') + ov],
      ['Adresse publique', pub, (dwServer() ? 'fixée au lancement (--url, CL_WEB_URL) · ' : '') + 'http(s)://hôte[:port], sans chemin · derrière un proxy inverse en HTTPS : ce nom est admis, le cookie de session devient sécurisé · ' + hubSrc(D.model, 'desktop_web', ['url'])],
    ]);
    if (off) ad.classList.add('gris');
    p.appendChild(stBox('Adresses', ad));
    // Jeton
    const tk = el('div', 'stfont');
    tk.append(el('span', dwNoToken() ? 't-yellow' : 'dim', dwNoToken() ? 'Accès sans jeton : le réseau seul protège l\'interface, il n\'y a aucun jeton à régénérer.' : 'Un jeton par poste, jamais affiché ici.'));
    const rg = stBtn('Régénérer le jeton', dwRegen, '', 'webUIRegen');
    if (dwLocked() || dwNoToken() || dwSnap().state !== 'on') { rg.disabled = true; rg.title = dwNoToken() ? 'accès sans jeton : aucun jeton à régénérer' : dwLocked() ? 'fenêtre native seulement' : 'interface web éteinte'; }
    tk.append(rg);
    const tb = stBox('Jeton d\'accès', tk); if (off || dwNoToken()) tb.classList.add('gris');
    p.appendChild(tb);
  });
}

function stPageMaq(p) {
  const D0 = ST.docs.hub;
  docPage(p, 'hub', 'Serveur de maquettes' + (D0 && D0.model ? ' — ' + D0.model.hub : ''), 'Sert les fichiers des projets au navigateur de ce poste, en lecture seule et sans jeton : maquettes, procédures de tests. Réglage propre à cette machine.', (D) => {
    const m = D.model, f = D.d.f, t = D.d.txt, h = hubOv(m).hint;
    if (isWebClient()) p.appendChild(el('p', 'stband ro', '🔒 ' + DW_RO + '.'));
    const ln = dwNorm(f.listen);
    const ec = stForm([
      ['Écoute', dwRo(stInput(f.listen, (v) => { f.listen = v; }, '127.0.0.1:8765')), (isWebClient() ? DW_RO : 'hôte:port, port seul, ou « off » pour l\'arrêter · différente de l\'interface web') + ' ' + hubSrc(m, 'browser_server', ['listen'])],
      ['URL publiée', dwRo(stInput(f.url, (v) => { f.url = v; }, 'http://…')), 'adresse vue du navigateur ' + hubSrc(m, 'browser_server', ['url'])],
      ['Accès autorisés', dwRo(stArea(t.allow, (v) => { t.allow = v; }, 2)), 'une adresse par ligne ' + hubSrc(m, 'browser_server', ['allow'])],
    ]);
    p.appendChild(stBox('Écoute', ec, el('span', ln ? 'dim' : 'dim', ln ? 'configuré sur ' + ln : '○ arrêté')));
    p.appendChild(stBox('Chemins pour le navigateur', stForm([['Chemins', dwRo(stArea(t.browser_paths, (v) => { t.browser_paths = v; }, 3)), (isWebClient() ? DW_RO + ' · ' : '') + 'un par ligne : chemin du conteneur => chemin de ce poste [| système] ' + h('browser_paths')]])));
    p.appendChild(stBox('Navigateur apparié', stForm([['Navigateur', dwRo(stInput(f.browser_device, (v) => { f.browser_device = v; }, 'identifiant du navigateur')), 'le Chrome de ce poste, reconnu par les sessions claude ' + h('browser_device')]])));
  });
}

function stPageHub(p) {
  const D0 = ST.docs.hub;
  const title = 'Ce poste' + (D0 && D0.model ? ' — ' + D0.model.hub : '');
  docPage(p, 'hub', title, 'Réglages propres à cette machine. Les autres postes ne sont pas touchés.', (D) => {
    const m = D.model, d = D.d, t = d.txt, f = d.f;
    if (!m.present) p.appendChild(el('p', 'note', 'Aucune section pour ce poste dans backends.json : elle sera créée à l\'enregistrement.'));
    const eff = m.effective || {}, over = Object.keys(eff).filter((k) => eff[k] && !HUB_EFF.includes(k));
    if (over.length) p.appendChild(el('p', 't-yellow', '⚠ Surcharges propres au système (' + m.goos + ') : ' + over.map((k) => k + ' (' + eff[k] + ')').join(', ') + ' — la valeur commune ci-dessous est ignorée sur ce poste pour ces clés ; la surcharge se modifie par « Éditer en JSON ».'));
    const ovHint = (k) => (eff[k] ? '⚠ surchargé par le système ' + eff[k] : '');
    // affichage
    const inp = el('input', 'stin w'); inp.type = 'number'; inp.min = MIN_FONT; inp.max = MAX_FONT; inp.value = FONT_SIZE;
    inp.addEventListener('change', () => { setFontSize(inp.value); inp.value = FONT_SIZE; });
    const row = el('span', 'stfont');
    row.append(stBtn('−', () => { setFontSize(FONT_SIZE - 1); inp.value = FONT_SIZE; }), inp, stBtn('+', () => { setFontSize(FONT_SIZE + 1); inp.value = FONT_SIZE; }),
      el('span', 'dim', 'terminaux seulement · défaut ' + FONT_DEFAULT + ' · aussi par Ctrl+molette'));
    const zoneRow = (z, def, hint) => {
      const zi = el('input', 'stin w'); zi.type = 'number'; zi.min = MIN_FONT; zi.max = MAX_FONT; zi.value = zoneSize(z);
      const set = (n) => { setZoneSize(z, n); zi.value = zoneSize(z); };
      zi.addEventListener('change', () => set(zi.value));
      const r = el('span', 'stfont');
      r.append(stBtn('−', () => set(zoneSize(z) - 1)), zi, stBtn('+', () => set(zoneSize(z) + 1)), el('span', 'dim', hint + ' · défaut ' + def + ' · aussi par Ctrl+molette'));
      return r;
    };
    p.appendChild(stBox('Affichage', stForm([
      ['Taille des caractères', row, 'mémorisée sur ce poste (desktop-ui.json), appliquée tout de suite, sans « Enregistrer »'],
      ['Taille de l\'arbre', zoneRow('tree', TREE_DEFAULT, 'navigateur : arbre, filtre, pied'), 'mémorisée sur ce poste, appliquée tout de suite'],
      ['Taille des cartes', zoneRow('cards', CARDS_DEFAULT, 'cartes ◈ État'), 'mémorisée sur ce poste, appliquée tout de suite'],
    ])));
    // correspondance de chemins
    p.appendChild(stBox('Correspondance de chemins', stForm([['Chemins', stArea(t.paths, (v) => { t.paths = v; }, 3), 'un par ligne : chemin local => chemin dans le conteneur ' + ovHint('paths')]])));
    // utilisateur distant, cache
    const ru = stForm([
      ['uid', stInput(f.uid, (v) => { f.uid = v; }, '', 'w'), ovHint('remote_user')], ['gid', stInput(f.gid, (v) => { f.gid = v; }, '', 'w')],
      ['Nom', stInput(f.name, (v) => { f.name = v; })], ['Dossier personnel', stInput(f.home, (v) => { f.home = v; })],
      ['Cache du hub', stInput(f.hub_cache, (v) => { f.hub_cache = v; }, '(par défaut)'), 'dossier du cache de ce poste ' + ovHint('hub_cache')],
    ]);
    p.appendChild(stBox('Utilisateur distant et cache', ru));
    const ovs = Object.keys(m.overrides || {});
    if (ovs.length) {
      const b = el('div');
      for (const os of ovs) b.appendChild(el('p', 'm', os + ' : ' + ((m.overrides[os].keys) || []).join(', ')));
      b.appendChild(el('p', 'note', 'Surcharges propres à un système : lecture seule ici, à modifier par « Éditer en JSON ».'));
      p.appendChild(stBox('Surcharges par système', b));
    }
  });
}

const LAYOUT_LABELS = { top: 'Leader en haut', left: 'Leader à gauche' }; // #153

// ── Projet (#148, LOT-3.2) : projectSettings / projectApply ─────────────────
// Projet fermé (v7.2.0, #372) : les fichiers sont lus et écrits par le compagnon de fichiers du backend, immédiatement, sans démarrer le projet : plus d'état d'attente « fichiers » sur la page
// Environnement (progression courte « Chargement… » / « Enregistrement… » seulement) ; idem zone « Supprimer » (#373).
const PJ_NEXT_OPEN = 'Appliqué à la prochaine ouverture.';
const pjRowStopped = (path) => { try { const r = typeof rowOf === 'function' ? rowOf(path) : null; return !!(r && r.stopped); } catch (e) { return false; } };
const PJ_LISTS = ['packages', 'setup', 'on_start', 'watch', 'local'];
const PJ_LABEL = { packages: 'Paquets', setup: 'setup', on_start: 'on_start', watch: 'watch', local: 'Dossiers local' };
const PJ_HINT = {
  packages: PKG_HINT_ROOT, setup: SETUP_HINT, on_start: ONSTART_HINT,
  watch: 'un chemin par ligne', local: 'un dossier du projet par ligne, gardé dans le conteneur (non partagé)',
};

function pjColorCss(n) { // indice tmux 256 → couleur CSS
  n = parseInt(n, 10);
  if (isNaN(n) || n < 0 || n > 255) return 'transparent';
  if (n < 16) return ['#000', '#800000', '#008000', '#808000', '#000080', '#800080', '#008080', '#c0c0c0', '#808080', '#f00', '#0f0', '#ff0', '#00f', '#f0f', '#0ff', '#fff'][n];
  if (n >= 232) { const g = 8 + (n - 232) * 10; return 'rgb(' + g + ',' + g + ',' + g + ')'; }
  const m = n - 16, c = (v) => (v ? 55 + v * 40 : 0);
  return 'rgb(' + c(Math.floor(m / 36)) + ',' + c(Math.floor(m / 6) % 6) + ',' + c(m % 6) + ')';
}
// Variables d'environnement du projet (#285, `env:` de l'env.yaml) : une ligne NOM=valeur ; le projet l'emporte sur EXTRA_ENVS (Launcher › Claude Code).
const pjVarsText = (m) => Object.keys(m || {}).sort().map((k) => k + '=' + m[k]).join('\n');
function pjParseVars(t) { const o = {}; for (const l of stLines(t)) { const i = l.indexOf('='); if (i > 0) o[l.slice(0, i).trim()] = l.slice(i + 1); } return o; }
const pjMountsText = (a) => (a || []).map((x) => x.path + (x.ro === false ? ':rw' : '')).join('\n');
function pjParseMounts(t) {
  return stLines(t).map((l) => (/:rw$/.test(l) ? { path: l.replace(/:rw$/, ''), ro: false } : { path: l.replace(/:ro$/, '') }));
}

async function pjLoad(keepDraft) {
  const path = ST.project;
  if (!path || path === 'new') { ST.pj = null; return; }
  const kept = ST.pj && ST.pj.path === path && ST.pj.del ? ST.pj.del : null; // #361 : l'état de la zone « Supprimer le projet » (dépliée, cases) survit à une relecture
  if (!keepDraft) ST.pj = { loading: true, path, del: kept };
  try {
    const r = await call('projectSettings', { path });
    if (!ST.on || !ST.pj || ST.pj.path !== path) return;
    const e = r.env || {};
    const txt = {};
    for (const k of PJ_LISTS) txt[k] = k === 'setup' || k === 'on_start' ? stepsToText(e[k]) : (e[k] || []).join('\n');
    Object.assign(txt, tmText(e.timeouts)); txt.mounts = pjMountsText(e.mounts); txt.vars = pjVarsText(e.env);
    ST.pj = { del: kept, path, loading: false, data: r, opt: pjOptInit(r.options, r.warnings), orig: { backend: r.backend || '', image: r.image || '', color: r.colorAuto ? '' : String(r.color || ''), layout: r.layoutAuto ? '' : String(r.layout || ''), model: r.model || 'inherit', effort: r.effort || 'inherit', env: { image: e.image || '', prefer: e.prefer || '', note: e.packages_note || '', txt: stClone(txt) } },
      d: { backend: r.backend || '', image: r.image || '', color: r.colorAuto ? '' : String(r.color || ''), layout: r.layoutAuto ? '' : String(r.layout || ''), model: r.model || 'inherit', effort: r.effort || 'inherit', env: { image: e.image || '', prefer: e.prefer || '', txt } },
      merged: r.merged || [], mergedProblems: null, result: null, mtime: r.envMtime || '' };
  } catch (e) { ST.pj = { path, loading: false, err: e.message, del: kept }; }
}

// #358 : revenir sur la page du projet relit les fichiers (env.yaml modifié entre-temps) — sauf saisie en cours ou écriture en cours (jamais de brouillon perdu)
async function pjRefreshOnEnter() {
  const p = ST.pj;
  if (!ST.on || !ST.project || ST.project === 'new' || (p && (p.loading || p.saving || pjDirty()))) return;
  await pjLoad(true);
  if (ST.on && stIsPj(ST.page)) stRender();
}

// changements d'env.yaml du projet (même forme que configApply)
function pjEnvChanges() {
  const p = ST.pj; if (!p || !p.d) return [];
  const o = p.orig.env, n = p.d.env, ch = [];
  const put = (k, nv, ov, empty) => {
    if (JSON.stringify(nv) === JSON.stringify(ov)) return;
    ch.push(empty ? { op: 'delete', at: [k] } : { op: 'set', at: [k], value: nv });
  };
  for (const k of ['image', 'prefer']) put(k, n[k].trim(), o[k], !n[k].trim());
  for (const k of PJ_LISTS) {
    if (k === 'setup' || k === 'on_start') { const c = stepsChange(n.txt[k], o.txt[k], k); if (c) ch.push(c.empty ? { op: 'delete', at: [k] } : { op: 'set', at: [k], value: c.value }); continue; } // #437
    put(k, stLines(n.txt[k]), stLines(o.txt[k]), !stLines(n.txt[k]).length);
  }
  tmChange(n.txt, o.txt, ch);
  const nmo = pjParseMounts(n.txt.mounts), omo = pjParseMounts(o.txt.mounts);
  put('mounts', nmo, omo, !nmo.length);
  const nv = pjParseVars(n.txt.vars), ov = pjParseVars(o.txt.vars); // une variable = une entrée d'`env:` (le serveur valide : noms réservés, `$`, tailles)
  for (const k of Object.keys(nv)) if (!(k in ov) || ov[k] !== nv[k]) ch.push({ op: 'set', at: ['env', k], value: nv[k] });
  for (const k of Object.keys(ov)) if (!(k in nv)) ch.push({ op: 'delete', at: ['env', k] });
  if (ch.length && o.note) { // le fichier portait encore packages_by_manager (`packages_note`) : retiré à l'enregistrement ; jamais de delete d'une clé absente (#345)
    for (const c of ch) if (c.op === 'delete' && c.at.length === 1 && c.at[0] === 'packages') { c.op = 'set'; c.value = []; } // idem : set [] plutôt qu'un delete d'une clé peut-être absente
    if (!ch.some((c) => c.at[0] === 'packages' && c.op === 'set')) ch.push({ op: 'set', at: ['packages'], value: stLines(n.txt.packages) });
    ch.push({ op: 'delete', at: ['packages_by_manager'] });
  }
  return ch;
}
function pjExecChanged() { const p = ST.pj; return !!(p && p.d && (p.d.backend !== p.orig.backend || p.d.image !== p.orig.image)); }
const pjColorChanged = () => !!(ST.pj && ST.pj.d && ST.pj.d.color !== ST.pj.orig.color);
const pjLayoutChanged = () => !!(ST.pj && ST.pj.d && ST.pj.d.layout !== ST.pj.orig.layout);
const pjModelChanged = () => !!(ST.pj && ST.pj.d && ST.pj.d.model !== ST.pj.orig.model);
const pjEffortChanged = () => !!(ST.pj && ST.pj.d && ST.pj.d.effort !== ST.pj.orig.effort);
const pjDirty = () => !!(ST.pj && ST.pj.d && (pjEnvChanges().length || pjExecChanged() || pjColorChanged() || pjLayoutChanged() || pjModelChanged() || pjEffortChanged() || pjOptChanged()));

// aperçu fusionné en direct : le Go fusionne, rien n'est écrit
function pjPreview() {
  const p = ST.pj; if (!p || !p.d) return;
  clearTimeout(p.pvTimer);
  p.pvTimer = setTimeout(async () => {
    const ch = pjEnvChanges();
    try {
      const r = await call('projectSettings', { path: p.path, changes: ch.length ? ch : undefined });
      if (ST.pj !== p || !ST.on) return;
      p.merged = r.merged || []; p.mergedProblems = ch.length ? (r.problems || []) : null;
      pjRenderMerged(); stRenderFoot();
    } catch (e) { /* l'aperçu reste celui d'avant */ }
  }, 300);
}
function pjRenderMerged() {
  const m = $('pjmerged'); if (!m || !ST.pj) return;
  m.textContent = '';
  for (const l of ST.pj.merged) m.appendChild(el('div', 'mg mg-' + (l.from || 'none'), l.text || ' '));
}

function pjArea(key, rows) {
  const d = ST.pj.d.env.txt;
  if (key === 'setup' || key === 'on_start') return stepsArea(d[key], (v) => { d[key] = v; pjPreview(); }, key === 'setup' ? 6 : 4, key); // #437
  return stArea(d[key], (v) => { d[key] = v; pjPreview(); }, rows);
}

function stPageProjet(p) {
  const pj = ST.pj;
  const name = ST.project ? ST.project.split(/[\\/]/).filter(Boolean).pop() : '';
  if (!ST.project || ST.project === 'new') {
    p.append(el('h4', '', 'Projet'), el('p', 'note', 'Sélectionnez d\'abord un projet dans le navigateur (ou clic droit sur un projet → « ⚙ Réglages du projet… »).'));
    return;
  }
  const h = el('h4', '', 'Projet — ' + name);
  if (pj && pj.data) h.appendChild(el('span', 'pill', pj.data.open ? 'ouvert' : 'fermé'));
  p.append(h, el('p', 'ex', 'Ce qui est propre à ce projet. Le reste vient du template (violet) et du launcher (bleu).'));
  if (!pj || pj.loading) { p.appendChild(el('p', 'dim', 'Chargement…')); return; } // projet ouvert ou fermé : lecture immédiate (compagnon), progression courte seulement
  if (pj.err) { // échec : cause nommée et « Réessayer » (pas d'édition YAML dans l'espace utilisateur)
    p.appendChild(el('div', 't-red', 'Lecture impossible : ' + pj.err));
    { const rt = el('button', 'btn sm', 'Réessayer'); rt.id = 'pjf-retry'; rt.onclick = async () => { await pjLoad(); stRender(); }; p.appendChild(rt); }
    return;
  }
  const r = pj.data, d = pj.d, open = r.open;
  const S = { 'pj-aff': el('div'), 'pj-exe': el('div'), 'pj-env': el('div') }; // une page du rail à la fois (#343) ; ids et logique inchangés
  const eopen = false; // projet d'utilisateur : env.yaml éditable ouvert ou fermé ; seul `envLocked` du serveur grise
  // Exécution
  const be = el('select', 'stin'); be.id = 'pjf-backend';
  const names = (r.backends || []).slice(); if (d.backend && !names.includes(d.backend)) names.push(d.backend);
  if (!d.backend) be.appendChild(Object.assign(el('option', '', '(non configuré)'), { value: '' }));
  for (const n of names) be.appendChild(Object.assign(el('option', '', n === 'host' ? 'host (hôte local)' : n), { value: n }));
  be.value = d.backend; be.disabled = true; // lecture seule pour tous (admin = utilisateur) : un projet garde son backend ; changer = créer un nouveau projet puis supprimer l'ancien (hors périmètre)
  be.addEventListener('change', () => { d.backend = be.value; stRenderFoot(); });
  // #234 : select de la liste complète (backends.yaml ∪ défauts ∪ image courante), indépendante de la valeur pré-remplie ; « Autre… » = saisie libre
  const im = el('select', 'stin w'); im.id = 'pjf-image'; im.disabled = open;
  const imgs = (r.images || []).slice(); if (d.image && !imgs.includes(d.image)) imgs.push(d.image);
  im.appendChild(Object.assign(el('option', '', '(aucune)'), { value: '' }));
  for (const i of imgs) im.appendChild(Object.assign(el('option', '', i), { value: i }));
  im.appendChild(Object.assign(el('option', '', 'Autre…'), { value: '\u0000other' }));
  im.value = d.image || '';
  const imo = stInput('', (v) => { d.image = v.trim() || pj.orig.image; }, 'image de base', 'w'); imo.id = 'pjf-image-other'; imo.disabled = open; imo.style.display = 'none';
  im.addEventListener('change', () => {
    const other = im.value === '\u0000other';
    imo.style.display = other ? '' : 'none';
    // « Autre… » : rien saisi → ancienne valeur conservée
    if (other) { imo.value = ''; d.image = pj.orig.image; imo.focus(); } else d.image = im.value;
    stRenderFoot();
  });
  const imBox = el('span'); imBox.append(im, imo);
  const rows = [['Backend', be, 'Un projet garde son backend. Pour en changer, créez un nouveau projet puis supprimez l\'ancien.'],
    ['Image de base', imBox, 'ignorée pour le backend host']];
  { const cr = csProjectRow(r.containerSecurity); if (cr) rows.push(cr); } // #436 (§8) : droits du conteneur, ligne statique
  const sw = el('span', 'pjcolors'); sw.id = 'pjf-color';
  const mk = (val, label, css) => {
    const c = el('span', 'pjsw' + (d.color === val ? ' on' : '')); c.title = label; if (css) c.style.background = css; else c.textContent = 'auto';
    c.onclick = () => { d.color = val; for (const x of sw.children) x.classList.remove('on'); c.classList.add('on'); stRenderFoot(); };
    sw.appendChild(c);
  };
  mk('', 'couleur automatique', '');
  for (const c of r.palette || []) mk(String(c), 'couleur ' + c, pjColorCss(c));
  const colRow = ['Couleur', sw, r.colorAuto && !d.color ? 'automatique (aucune couleur fixée)' : '']; // même composant pour l'admin et l'utilisateur (réglage d'affichage par projet) ; page Affichage (#343)
  // Mise en page (#153) : « Comme le réglage global » retire l'exception du projet (PROJECT_LAYOUTS)
  const lays = r.layouts || [{ id: 'top', label: 'Leader en haut' }, { id: 'left', label: 'Leader à gauche' }];
  const eff = (lays.find((l) => l.id === r.layout) || {}).label || r.layout || '';
  const ls = el('select', 'stin'); ls.id = 'pjf-layout';
  ls.appendChild(Object.assign(el('option', '', 'Comme le réglage global' + (r.layoutAuto && eff ? ' (' + eff + ')' : '')), { value: '' }));
  for (const l of lays) ls.appendChild(Object.assign(el('option', '', l.label), { value: l.id }));
  ls.value = d.layout || '';
  ls.addEventListener('change', () => { d.layout = ls.value; stRenderFoot(); });
  const layBox = stBox('Affichage', stForm([colRow, ['Mise en page des panes', ls, 'appliquée aux fenêtres ouvertes sans relance']]), el('span', 'dim', ''));
  // #451 (M2 A) : deux listes fermées « Hérité du compte (…) » + valeurs ; effort incompatible avec le modèle grisé (table #250) ; valeur effective sous les champs
  const eff2 = r.effective || {};
  const pjMs = pjModelEffortSelects(pj, d, r, eff2);
  const mdlBox = (stBox('Modèle et effort', stForm([['Modèle', pjMs.model, 'réouverture du projet'], ['Effort', pjMs.effort, 'réouverture du projet']]), pjMs.eff));
  const ex = stForm(rows);
  S['pj-aff'].appendChild(layBox); // mise en page des panes : même composant pour l'admin et l'utilisateur
  S['pj-aff'].appendChild(mdlBox); // #451 (M2 A)
  S['pj-exe'].appendChild(stBox('Exécution', ex, el('span', 'dim', '')));
  S['pj-exe'].appendChild(pjClaudeBox()); // #287 (M4 A) : boîte « Connexion claude » du projet
  S['pj-exe'].appendChild(pjGithubBox()); // hotfix v8.2.3 : boîte « Jeton GitHub du projet »
  if (pj.imgRc && pj.imgRc.recreate) S['pj-exe'].appendChild(stBox('Image de base', pjRecreateBox(pj, pj.imgRc))); // #419 : changement d'image = recréation confirmée (même boîte que les options)
  { const ob = pjOptBox(pj); if (ob) S['pj-exe'].appendChild(ob); } // options du pod / conteneur (#275, M4)
  S['pj-exe'].appendChild(pjDelBox(pj, name)); // #344 : seul point d'entrée de la suppression (zone repliée, en bas de la page Exécution — GATE LOT-5)
  if (r.envTrust) { // #215 : environnement d'un dépôt cloné — état et « Revoir »
    const et = r.envTrust, box = el('div');
    const lbl = { pending: 'à approuver (la question vient à la prochaine ouverture en conteneur)', none: 'aucun fichier d\'environnement dans ce dépôt', accepted: 'accepté', ignored: 'ignoré — seul le socle choisi à la création est utilisé' }[et.state] || et.state;
    box.append(el('div', '', 'Environnement du dépôt : ' + lbl));
    if (et.source) box.append(el('div', 'dim', 'Cloné depuis ' + et.source + (et.at ? ' · ' + et.at.slice(0, 10) : '')));
    if (et.state !== 'pending' && et.state !== 'none') {
      const rv = el('button', 'btn sm', 'Revoir'); rv.id = 'pjf-trustreview'; rv.disabled = open;
      rv.title = open ? 'Fermez le projet pour revoir l\'approbation' : 'remet la question à la prochaine ouverture';
      rv.onclick = async () => {
        try { const rr = await call('projectApply', { path: pj.path, envTrust: 'review' }); if (rr && rr.ok === false) { flash('⚠ ' + (rr.msg || 'refusé')); return; } } catch (e) { return; }
        await pjLoad(); stRender();
      };
      box.append(rv);
    }
    S['pj-env'].appendChild(stBox('Environnement du dépôt', box, el('span', 'dim', 'trust.json')));
  }
  // Environnement
  const env = el('div');
  const f2 = [['Image', stInput(d.env.image, (v) => { d.env.image = v; pjPreview(); }, 'image du projet (surcharge le template)')]];
  for (const k of PJ_LISTS) f2.push([PJ_LABEL[k], pjArea(k, k === 'packages' ? 4 : 3), k === 'packages' ? pkgHint() : PJ_HINT[k]]);
  { // contrat §7 bis : `timeouts` : conteneurs de toute identité
    f2.push(['Délais du démarrage', el('span', 'dim', 'en secondes ; vide = valeur par défaut'), 'attente du démarrage d\'un conteneur d\'utilisateur ; le plus précis l\'emporte (projet > espace utilisateur)']);
    for (const row of tmRows(d.env.txt, () => { pjPreview(); stRenderFoot(); })) f2.push(row);
  }
  f2.push(['Montages', stArea(d.env.txt.mounts, (v) => { d.env.txt.mounts = v; pjPreview(); }, 3), 'un chemin par ligne, lecture seule ; « :rw » en fin de ligne pour écrire']);
  f2.push(['Variables', stArea(d.env.txt.vars || '', (v) => { d.env.txt.vars = v; pjPreview(); }, 3), 'NOM=valeur, une par ligne ; l\'emporte sur le réglage global EXTRA_ENVS · pas de secret ici : le fichier est versionné avec le dépôt, utilise EXTRA_ENVS (Launcher › Claude Code) pour un secret']);
  const pnote = PKG_NOTE(d.env.note); if (pnote) env.appendChild(pnote);
  env.appendChild(stForm(f2)); env.id = 'pjf-env';
  const lk = envLock({ open: eopen }, 'project-env', r); // #216 : env.yaml en lecture seule (autre launcher, environnement illisible : serveur)
  if (pj.saving) env.querySelectorAll('input, textarea, select, button').forEach((x) => { x.disabled = true; }); // écriture en cours : champs grisés
  if (lk.locked) {
    const ln = el('p', 'note warn', '🔒 ' + lk.why + ' (lecture seule).'); ln.id = 'pjf-env-lock';
    env.prepend(ln);
    env.querySelectorAll('input, textarea, select, button').forEach((x) => { x.disabled = true; x.title = lk.why; });
    if (r.envUnreadable === true && (r.envBackend || r.backend)) { // v7.2.0 (contrat §6) : lecture impossible (compagnon indisponible) → lien vers la fiche du backend, même mécanisme que la zone Supprimer ; ajouté APRÈS le grisage (reste actif)
      const see = el('button', 'btn sm', 'Voir le backend'); see.id = 'pjf-env-backend'; see.onclick = () => pjSeeBackend(r.envBackend || r.backend);
      ln.append(' ', see);
    }
  }
  const envRight = el('span', 'dim', r.envPath ? r.envPath.split(/[\\/]/).slice(-2).join('/') + (r.envExists || r.envUnreadable === true ? '' : ' (absent : créé à l\'enregistrement)') : '');
  if (stAdmin()) { const txt = el('button', 'btn sm', 'Éditer en JSON'); txt.id = 'pjf-yaml'; txt.onclick = () => stText('project-env'); envRight.append(' ', txt); } // capacité admin (v7.2.0 : « admin seul »), web et fenêtre native ; ex-bouton du pied et ex-entrée du menu (#343)
  S['pj-env'].appendChild(stBox('Environnement du conteneur', env, envRight));
  // Aperçu fusionné
  const mg = el('div', 'pjmerged'); mg.id = 'pjmerged';
  const leg = el('p', 'note', ''); leg.append(el('span', 'mg-template', '■ apporté par env-template'), ' (non modifiable ici) · ', el('span', 'mg-common', '■ commun (Mes paramètres › Conteneurs)'), ' · le reste vient du projet.' + (r.hasTemplate ? '' : ' (aucun env-template.yaml pour ce projet)'));
  const box = el('div'); box.append(mg, leg);
  S['pj-env'].appendChild(stBox('Environnement fusionné — aperçu en lecture seule', box));
  p.appendChild(S[stIsPj(ST.page) ? ST.page : 'pj-aff']); // attaché avant le rendu de l'aperçu et le focus
  pjRenderMerged();
  if (pj.focus) { const t = $(pj.focus); pj.focus = ''; if (t) { t.scrollIntoView({ block: 'center' }); const f = t.matches('input,select,textarea') ? t : t.querySelector('input,select,textarea'); if (f && !f.disabled) f.focus(); } }
}

// ── #344 : « Supprimer le projet » — zone repliée en bas de la page Environnement (M2 A) ; même zone pour tout rôle et tout backend ──
// contrat : contracts/project-delete.md — projectDeleteInfo {path} -> {state, session, storage, git, keep[], remove[], token} ; projectDelete {path, token, deleteStorage, acceptUnverified, confirmName?}
const PJ_DEL_STALE = (g) => '⚠ Comparaison avec le dernier état connu du remote (dernier fetch : ' + ((g && g.fetchedAt) ? String(g.fetchedAt).replace('T', ' ').slice(0, 16) : 'jamais') + ') : un push fait ailleurs depuis n\'est pas vu.';
// « propre » = vérifié et rien à signaler (calculé ici : le serveur renvoie les compteurs)
const pjDelClean = (g) => !!(g && g.checked && !g.dirtyCount && !g.untrackedCount && !(g.unpushed || []).length && !(g.noUpstream || []).length && !g.stash && g.remote === 'ok');
function pjDelState(pj) { if (!pj.del) pj.del = { open: false, info: null, loading: false, busy: false, res: null, storage: false, confirm: false, accept: false, name: '', err: '' }; return pj.del; }
function pjDelNeedsAccept(info) { return !pjDelClean(info && info.git); }
function pjDelOk(pj, d, name) {
  const info = d.info; if (!info || d.loading || d.busy || info.session || !d.confirm) return false;
  const acc = pjDelNeedsAccept(info); if (acc && !d.accept) return false;
  if (d.storage && acc && d.name !== name) return false;
  return !!info.token;
}
// #361 : la réponse d'un appel de la zone est destinée à SON état `d`, pas à l'objet ST.pj qui l'a lancée (pjLoad remplace ST.pj à chaque relecture,
// l'état de la zone lui survit : comparer ST.pj à l'objet d'origine abandonnait la réponse et laissait « Chargement… » / « Suppression en cours… » figés)
const pjDelLive = (d) => !!(ST.pj && ST.pj.del === d);
async function pjDelLoad(pj, silent) { // lecture immédiate par le compagnon (sans démarrer le projet) ; silent : relecture d'arrière-plan (état changé), sans écran d'attente ni perte des cases cochées
  const d = pjDelState(pj); d.err = '';
  if (!silent) { d.loading = true; d.info = null; d.confirm = d.accept = false; d.name = ''; stRender(); }
  try { const r = await call('projectDeleteInfo', { path: pj.path }); if (!pjDelLive(d)) return; d.info = r || null; d.rowStopped = pjRowStopped(pj.path); if (r && r.ok === false) d.err = r.msg || 'vérification impossible'; }
  catch (e) { if (!pjDelLive(d)) return; d.err = e.message; }
  d.loading = false; if (ST.on) stRender();
}
// #344 (GATE LOT-5) : la pastille et la garde suivent l'état en direct de l'arbre (stopped ↔ running).
// Un changement d'état met l'écran à jour SANS nouvel appel (le jeton déjà obtenu reste valable : le serveur re-vérifie tout à la suppression) ;
// seule la sortie d'un état « session ouverte » (ni git ni jeton) impose une relecture. Appelée à chaque instantané ; la lecture elle-même ne change pas l'état (compagnon, sans démarrage) : pas de boucle.
function pjDelOnState() {
  const pj = ST.pj, d = pj && pj.del;
  if (!ST.on || !pj || !d || !d.open || !d.info || d.loading || d.busy || !pj.path) return;
  const r = typeof rowOf === 'function' ? rowOf(pj.path) : null; if (!r) return;
  const stopped = !!r.stopped; if (d.rowStopped === stopped) return;
  const first = d.rowStopped === undefined; d.rowStopped = stopped; if (first) return;
  const info = d.info; if (info.state === 'host') return;
  if (stopped) {
    if (info.session || !info.token) { pjDelLoad(pj, true); return; }
    info.state = 'stopped';
  } else { info.state = 'running'; info.session = true; }
  if (ST.page === 'pj-exe') stRender();
}
async function pjDelRun(pj, name) {
  const d = pjDelState(pj); if (!pjDelOk(pj, d, name)) return;
  d.busy = true; d.res = null; d.err = ''; stRender();
  let r; try { r = await call('projectDelete', { path: pj.path, token: d.info.token, deleteStorage: d.storage, acceptUnverified: pjDelNeedsAccept(d.info) ? d.accept : false, confirmName: d.storage && pjDelNeedsAccept(d.info) ? d.name : undefined }); } catch (e) { r = { ok: false, msg: e.message }; }
  if (r && r.ok === true) flash('✓ Projet supprimé : ' + name); // même si la fenêtre a été fermée entre-temps
  if (!pjDelLive(d)) return;
  d.busy = false; d.res = r || { ok: false, msg: 'réponse vide' };
  if (d.res.ok === true) { stClose(true); return; }
  d.info = d.res.token ? Object.assign({}, d.info, { token: d.res.token }) : Object.assign({}, d.info, { token: '' }); // jeton à usage unique : « Vérifier à nouveau » avant de relancer
  if (ST.on) stRender();
}
function pjDelLists(info, storage, name) { // remove[]/keep[] = {key, label, optional?} ; `optional` (dossier) : supprimé seulement si la case est cochée, sinon conservé
  const mk = (cls, t, items) => { const c = el('div', 'col ' + cls); c.appendChild(el('h5', '', t)); const u = el('ul'); for (const x of items) u.appendChild(el('li', '', x)); c.appendChild(u); return c; };
  const rm = [], kp = [];
  for (const x of info.remove || []) { if (x.optional && !storage) kp.push(x.label + ' — réutilisé si tu recrées un projet du même nom'); else rm.push(x.label); }
  for (const x of info.keep || []) kp.push(x.label);
  const row = el('div', 'pjdel-lists'); row.append(mk('rm', 'Supprimé', rm), mk('kp', 'Conservé', kp)); return row;
}
function pjDelGit(info) {
  const g = info.git || {}, b = el('div', 'pjdel-git');
  if (!g.checked) { b.classList.add('na'); b.append(el('h4', '', 'Vérification impossible'), el('div', '', g.reason || 'raison inconnue')); return b; }
  if (pjDelClean(g)) { b.classList.add('ok'); b.append(el('h4', '', '✓ Tout est commité et poussé'), el('div', 'stale', 'vérifié par le compagnon (git, sous l\'uid du projet), sans réseau ni démarrage du projet · dernier fetch : ' + (g.fetchedAt ? (fmtAge(g.fetchedAt) || 'date illisible') : 'jamais'))); return b; }
  b.classList.add('ko'); b.appendChild(el('h4', '', '⚠ Tout n\'est pas poussé'));
  const u = el('ul'), li = (t) => u.appendChild(el('li', '', t));
  if (g.dirtyCount || g.untrackedCount) li((g.dirtyCount || 0) + ' fichier(s) modifié(s)' + (g.untrackedCount ? ', ' + g.untrackedCount + ' non suivi(s)' : '') + ((g.dirty || []).length ? ' : ' + g.dirty.join(', ') : ''));
  for (const x of g.unpushed || []) li('branche ' + x.branch + ' : ' + x.ahead + ' commit(s) non poussé(s)');
  if ((g.noUpstream || []).length) li('branche(s) sans suivi distant : ' + g.noUpstream.join(', '));
  if (g.stash) li(g.stash + ' entrée(s) de stash');
  if (g.remote === 'none') li('aucun remote configuré');
  b.append(u, el('div', 'stale', PJ_DEL_STALE(g))); return b;
}
// état d'exécution (serveur : running | stopped | host) ; le mode « fichiers » n'existe plus (v7.2.0, #373 : compagnon)
function pjDelStateTag(info) {
  const m = { running: ['● en marche', 'state run'], stopped: ['○ arrêté', 'state stop'], host: ['hôte', 'state stop'] }[info && info.state];
  return m ? el('span', 'pjdel-state ' + m[1], m[0]) : el('span');
}
// v7.2.0 (#373, maquette M2 A écrans 2-3) : compagnon indisponible ou git absent → blocage COMPLET (ni jeton ni « j'accepte »), rien n'est supprimé ; renvoi vers la fiche du backend
// `blockKind` (serveur, project-delete.md §2.1) : « companion » (compagnon indisponible : écran 2) | « git » (git absent du compagnon : écran 3) ; absent = autre refus (« projet introuvable »…)
const pjDelBlockKind = (info) => (info && (info.blockKind === 'companion' || info.blockKind === 'git')) ? info.blockKind : '';
const PJ_DEL_STATIC = {
  remove: ['L\'objet d\'exécution du projet (StatefulSet)', 'Le dossier du projet et ses fichiers', 'Les entrées du launcher'].map((label) => ({ label })),
  keep: ['Le stockage lui-même (PVC)', 'L\'historique des sessions claude (.claude)', 'Les autres projets'].map((label) => ({ label })),
};
// openSettings ne ATTEND PAS la lecture du modèle (stLoad().then) : à son retour ST.draft est encore nul. Le backend voulu est donc mémorisé (ST.wantBackend) et sélectionné par NOM (égalité stricte)
// dès que le modèle est chargé (openSettings) ; sans cela la sélection restait sur le premier backend de la liste (QA Chrome 7.2.0.5).
async function pjSeeBackend(name) { // « Voir le backend » : la fiche du backend dans Mes paramètres › Backends
  ST.wantBackend = name || '';
  await openSettings('', 'backends');
}
function pjDelBlocked(pj, name, body, msg, kind) {
  const w = el('div', 'stwarn pjdel-blocked'); w.id = 'pjf-del-blocked';
  w.appendChild(el('span', 't-red', '✗ Suppression indisponible : ' + msg + ' Rien n\'a été supprimé. '));
  const see = el('button', 'btn sm', 'Voir le backend'); see.id = 'pjf-del-backend'; see.onclick = () => pjSeeBackend(pj.data && pj.data.backend);
  const rt = el('button', 'btn sm', '↻ Vérifier à nouveau'); rt.id = 'pjf-del-recheck'; rt.onclick = () => pjDelLoad(pj);
  w.append(see, ' ', rt); body.appendChild(w);
  const dim = el('div'); dim.id = 'pjf-del-dim'; dim.style.opacity = '.45';
  const ck = el('input'); ck.type = 'checkbox'; ck.checked = true; ck.disabled = true; const l = el('label', 'stchk'); l.append(ck, el('span', '', 'supprimer aussi le dossier du projet'));
  dim.appendChild(l);
  if (kind === 'companion') { // écran 2 de la maquette : « j'accepte » et le nom du projet, visibles mais grisés (rien n'est actionnable) ; écran 3 (git absent) : ni l'un ni l'autre
    const ak = el('input'); ak.type = 'checkbox'; ak.checked = true; ak.disabled = true; ak.id = 'pjf-del-accept-off';
    const al = el('label', 'stchk'); al.append(ak, el('span', '', 'j\'accepte de perdre ce qui n\'a pas pu être vérifié')); dim.appendChild(al);
    const nm = el('div'); nm.id = 'pjf-del-name-off'; const ni = el('input', 'stin'); ni.type = 'text'; ni.value = name; ni.disabled = true;
    nm.append(el('span', '', 'Nom du projet : '), ni); dim.appendChild(nm);
  }
  dim.appendChild(pjDelLists(PJ_DEL_STATIC, true, name));
  const go = el('button', 'btn danger', 'Supprimer le projet'); go.id = 'pjf-del-go'; go.disabled = true; dim.appendChild(go);
  body.appendChild(dim);
}
// étapes de la suppression, dans l'ordre du serveur : verification, objet, dossier, entrees
const PJ_DEL_STEP = { verification: 'vérification', objet: 'objet', dossier: 'dossier', entrees: 'entrées du launcher' };
function pjDelSteps(steps) {
  const u = el('div', 'dim'); u.id = 'pjf-del-steps';
  for (const x of steps) if (x && x.name) u.appendChild(el('div', x.ok ? 't-green' : 't-red', (x.ok ? '✓ ' : '✗ ') + (PJ_DEL_STEP[x.name] || x.name) + (x.detail ? ' : ' + x.detail : '')));
  return u;
}
function pjDelBox(pj, name) {
  const d = pjDelState(pj), info = d.info;
  const body = el('div'); body.id = 'pjf-delete';
  const head = el('span'); head.appendChild(pjDelStateTag(info)); head.append(' '); const tg = el('button', 'btn sm', d.open ? 'Replier ▴' : 'Déplier ▾'); tg.id = 'pjf-del-toggle';
  tg.onclick = () => { d.open = !d.open; if (d.open && !d.info && !d.loading) pjDelLoad(pj); else stRender(); };
  head.appendChild(tg);
  const box = stBox('🗑 Supprimer le projet', body, head); box.classList.add('pjdel');
  if (!d.open) { body.appendChild(el('div', 'dim', 'Supprime l\'objet du projet, son dossier (par le compagnon, sur option) et ses entrées du launcher. Vérification git avant.')); return box; }
  if (d.loading) { body.appendChild(el('div', 'pjdel-git', 'Chargement…')); return box; } // ouverture immédiate : le projet n'est plus démarré pour lire ses fichiers
  if (d.busy) { body.appendChild(el('div', 'pjdel-git', '◐ Suppression en cours…')); return box; }
  if (info && info.ok === false) d.err = info.msg || d.err || 'projet introuvable';
  if (d.err && info && info.ok === false && pjDelBlockKind(info)) { pjDelBlocked(pj, name, body, d.err, pjDelBlockKind(info)); return box; }
  if (d.err && (!info || info.ok === false)) { body.appendChild(el('div', 't-red', 'Vérification impossible : ' + d.err)); const rt = el('button', 'btn sm', '↻ Vérifier à nouveau'); rt.id = 'pjf-del-recheck'; rt.onclick = () => pjDelLoad(pj); body.appendChild(rt); return box; }
  if (!info) return box;
  const sto = el('label', 'stchk'); const sc = el('input'); sc.type = 'checkbox'; sc.checked = d.storage; sc.id = 'pjf-del-storage';
  sto.append(sc, el('span', '', 'supprimer aussi le dossier du projet'));
  const rc = el('div'); const rb = el('button', 'btn sm', '↻ Vérifier à nouveau'); rb.id = 'pjf-del-recheck'; rb.onclick = () => pjDelLoad(pj); rc.append(rb, ' ', el('span', 'dim', 'dernier état connu, sans réseau'));
  body.append(sto, rc);
  if (info.session) { body.appendChild(el('div', 't-red', 'Ferme le projet avant de le supprimer.')); } // le serveur ne renvoie alors ni git ni jeton
  else body.appendChild(pjDelGit(info));
  if (info.note) body.appendChild(el('div', 'dim', info.note));
  const lists = el('div'); lists.id = 'pjf-del-lists'; body.appendChild(lists);
  const acc = pjDelNeedsAccept(info), mkCk = (id, on, text, fn) => { const l = el('label', 'stchk'); const c = el('input'); c.type = 'checkbox'; c.id = id; c.checked = on; c.addEventListener('change', () => fn(c.checked)); l.append(c, el('span', '', text)); return l; };
  const go = el('button', 'btn danger', 'Supprimer le projet'); go.id = 'pjf-del-go';
  const nb = el('div'); nb.id = 'pjf-del-namebox'; const ni = el('input', 'stin'); ni.type = 'text'; ni.id = 'pjf-del-name'; ni.placeholder = name; ni.value = d.name; ni.spellcheck = false;
  nb.append(el('span', '', 'Tape le nom du projet pour supprimer aussi son dossier : '), ni);
  const upd = () => { nb.style.display = d.storage && acc ? '' : 'none'; go.disabled = !pjDelOk(pj, d, name); lists.textContent = ''; lists.appendChild(pjDelLists(info, d.storage, name)); };
  sc.addEventListener('change', () => { d.storage = sc.checked; upd(); });
  ni.addEventListener('input', () => { d.name = ni.value; upd(); });
  body.appendChild(mkCk('pjf-del-confirm', d.confirm, 'Je confirme la suppression du projet « ' + name + ' »', (v) => { d.confirm = v; upd(); }));
  if (acc) body.appendChild(mkCk('pjf-del-accept', d.accept, (info.git && info.git.checked) ? 'Je supprime malgré ce qui n\'est pas poussé' : 'Je supprime sans vérification', (v) => { d.accept = v; upd(); }));
  body.append(nb, go);
  go.onclick = () => pjDelRun(pj, name);
  if (d.res && d.res.ok === false) { const e = el('div', 't-red', (d.res.msg || 'suppression refusée') + (d.res.token === undefined ? ' — vérifie à nouveau le projet avant de relancer.' : '')); e.id = 'pjf-del-err'; if (Array.isArray(d.res.steps) && d.res.steps.length) e.appendChild(pjDelSteps(d.res.steps)); body.appendChild(e); }
  upd();
  return box;
}

function pjFoot(f) {
  const pj = ST.pj;
  const left = el('div', 'stmsg');
  const dirty = pjDirty();
  const probs = (pj && pj.res && pj.res.problems ? pj.res.problems : (pj && pj.mergedProblems ? pj.mergedProblems : (pj && pj.data ? pj.data.problems || [] : []))).concat(pjOptProblems(), pj && pj.d ? stepsErrors(pj.d.env.txt, ['setup', 'on_start']) : []);
  const errs = probs.filter((x) => x.severity === 'error').length;
  const res = pj && pj.res;
  if (res && res.conflict) {
    left.append(el('span', 't-orange', 'env.json a changé sur le disque depuis son ouverture. '));
    const rel = el('button', 'btn sm', 'Recharger (perdre mes modifications)'); rel.onclick = async () => { await pjLoad(); stRender(); };
    const ow = el('button', 'btn sm danger', 'Écraser avec ma version'); ow.onclick = () => { pj.mtime = res.mtime; pj.res = null; pjSave(); };
    left.append(rel, ow);
  } else if (res && res.msg) {
    left.appendChild(el('span', 't-red', '✗ ' + res.msg));
  } else if (probs.length) {
    for (const x of probs) left.appendChild(el('div', 'ceprob ' + (x.severity === 'error' ? 't-red' : 't-yellow'), (x.severity === 'error' ? '✗ ' : '⚠ ') + (x.line ? 'ligne ' + x.line + ' : ' : '') + x.message));
  } else if (res && res.saved) {
    left.appendChild(el('span', 't-green', '✓ Enregistré.' + savedNote(res.note)));
    if (res.warn) left.appendChild(el('span', 't-orange', ' ⚠ ' + res.warn)); // enregistré avec avertissement (ex. backend injoignable)
  } else if (!pj || pj.loading) {
    left.appendChild(el('span', 'dim', 'Chargement…'));
  } else if (pj.saving) {
    left.appendChild(el('span', 'dim', 'Enregistrement…'));
  } else left.appendChild(el('span', 't-green', '✓ valide'));
  const cancel = el('button', 'btn', 'Annuler'); cancel.onclick = () => stClose();
  const save = el('button', 'btn pri', 'Enregistrer'); save.id = 'stsave';
  save.disabled = !dirty || errs > 0 || !(pj && pj.d) || !!pj.saving;
  save.title = errs ? 'Corriger les erreurs avant d\'enregistrer' : !dirty ? 'aucun changement' : '';
  if (!dirty && !errs) left.appendChild(el('span', 'dim', ' · aucun changement à enregistrer')); // espace utilisateur : jamais de bouton grisé muet
  save.onclick = () => pjSave();
  f.append(left, el('span', 'sp'), cancel, save); // « Éditer en JSON » : dans la boîte Environnement du conteneur (admin), #343
}

// #451 : listes Modèle / Effort du projet. `inherit` = hérite du compte ; la liste des valeurs est celle de #250 (TEAM_MODELS / TEAM_EFFORTS, app.js)
const PJ_MODELS = ['opus', 'sonnet', 'haiku', 'fable'], PJ_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max']; // = TEAM_MODELS / TEAM_EFFORTS d'app.js (settings.js doit rester autonome sous les simulations node)
function pjModelEffortSelects(pj, d, r, eff) {
  const srcTxt = { options: 'options de claude', project: 'ce projet', settings: '.claude/settings.json du projet', account: 'Mes paramètres', none: 'défaut de Claude Code' };
  const table = (typeof S !== 'undefined' && S.cards && S.cards.path === pj.path && S.cards.teamHead && S.cards.teamHead.modelEfforts) || null;
  const mk = (kind, vals) => {
    const sel = el('select', 'stin'); sel.id = 'pjf-' + kind;
    const acc = eff[kind + 'Src'] === 'account' && eff[kind] ? ' (' + eff[kind] + ')' : '';
    sel.appendChild(Object.assign(el('option', '', 'Hérité du compte' + acc), { value: 'inherit' }));
    sel.appendChild(Object.assign(el('option', '', 'Défaut de Claude Code'), { value: 'default' })); // le projet n'impose rien et ignore le compte
    for (const v of vals) sel.appendChild(Object.assign(el('option', '', v), { value: v }));
    sel.value = d[kind] || 'inherit';
    return sel;
  };
  const model = mk('model', PJ_MODELS), effort = mk('effort', PJ_EFFORTS);
  const refresh = () => { // efforts non acceptés par le modèle choisi : grisés avec le motif
    const m = d.model === 'default' ? '' : d.model !== 'inherit' ? d.model : (eff.model || '');
    const ok = typeof teamEffortsFor === 'function' && m ? teamEffortsFor(table, m) : PJ_EFFORTS;
    for (const o of Array.from(effort.options || [])) { const bad = o.value !== 'inherit' && ok.indexOf(o.value) < 0; o.disabled = bad; o.title = bad ? 'non pris en charge par ' + m : ''; }
  };
  const note = el('div', 'dim');
  const paint = () => {
    const pick = (k) => (d[k] === 'default' ? '' : d[k] !== 'inherit' ? d[k] : eff[k]);
    const mv = pick('model'), ev = pick('effort');
    const ms = d.model !== 'inherit' ? 'project' : eff.modelSrc, es = d.effort !== 'inherit' ? 'project' : eff.effortSrc;
    note.textContent = 'Effectif au prochain lancement : ' + (mv || 'défaut de Claude Code') + ' · ' + (ev || 'défaut de Claude Code') + ' — modèle : ' + (srcTxt[ms] || '?') + ', effort : ' + (srcTxt[es] || '?');
  };
  model.addEventListener('change', () => { d.model = model.value; refresh(); paint(); stRenderFoot(); });
  effort.addEventListener('change', () => { d.effort = effort.value; paint(); stRenderFoot(); });
  refresh(); paint();
  return { model, effort, eff: note };
}

async function pjSave() {
  const pj = ST.pj; if (!pj || !pj.d) return;
  const arg = { path: pj.path };
  if (pjExecChanged()) { arg.backend = pj.d.backend; if (pj.d.backend !== 'host') arg.image = pj.d.image; }
  if (pjColorChanged()) arg.color = pj.d.color;
  if (pjLayoutChanged()) { arg.layout = pj.d.layout; if (typeof layoutDrop === 'function') layoutDrop(pj.path); } // '' : retire l'exception
  if (pjModelChanged()) arg.model = pj.d.model; // #451 : valeur de la liste, ou « inherit » (retire la surcharge)
  if (pjEffortChanged()) arg.effort = pj.d.effort;
  const ch = pjEnvChanges();
  if (ch.length) arg.env = { mtime: pj.mtime, changes: ch };
  if (pjOptChanged()) arg.options = pjOptArg();
  let r;
  pj.saving = true; pj.res = null; stRender(); // attente visible (champs grisés) : écriture par le compagnon, sans démarrer le projet
  try { r = await call('projectApply', arg); } catch (e) { pj.saving = false; pj.res = { msg: stErrText(e) }; stRender(); return; }
  pj.saving = false;
  if (r && r.recreate && arg.image && !arg.options) { pj.imgRc = { recreate: r.recreate, arg: Object.assign({}, arg), busy: false, err: '' }; stRender(); return; } // image : confirmation de recréation (#419)
  if (pjOptHandle(r, arg)) return; // options : refus par champ / recréation à confirmer
  if (!r.ok && ((r.env && r.env.saved) || r.colorSaved)) { // résultat partiel : env.yaml et/ou couleur écrits, la suite a échoué — relire (nouvelle date) et dire quoi
    const done = [(r.env && r.env.saved) ? 'env.json' : '', r.colorSaved ? 'config.conf (couleur / mise en page)' : ''].filter(Boolean).join(' et ');
    const msg = (r.msg || 'refusé') + ' — ' + done + ' enregistré' + (done.includes(' et ') ? 's' : '') + '.';
    await pjLoad();
    if (ST.pj) ST.pj.res = { msg };
    stRender(); return;
  }
  if (!r.ok && (r.applied === 'image-rolled-back' || r.applied === 'image-restore-failed')) { await pjLoad(); if (ST.pj) ST.pj.res = { msg: pjRolledBackMsg(r) }; stRender(); return; } // #419
  if (!r.ok) {
    pj.res = r.env ? (r.env.conflict ? { conflict: true, mtime: r.env.mtime } : { problems: r.env.problems || [] }) : { msg: (r.field === 'env' ? envRefusal(r) : r.msg) || 'refusé' }; // field env : refus serveur (blockers)
    stRender(); return; // champs dégrisés + message du refus
  }
  const keep = pj.focus;
  if (typeof layoutDrop === 'function') { layoutDrop(pj.path); if (typeof paintLayoutButton === 'function') paintLayoutButton(); } // relecture après écriture
  await pjLoad();
  const nextOpen = arg.env && !(pj.data && pj.data.open) ? PJ_NEXT_OPEN : ''; // projet fermé : l'environnement s'applique à la prochaine ouverture (#353)
  if (ST.pj) ST.pj.res = { saved: true, note: r.note || pjAppliedNote(r.applied) || nextOpen, warn: r.warn || '' };
  stRender();
}
// #419 : échec de l'image, ancienne image remise en place ; restoreFailed = env.json / sceau non restaurés (message distinct)
const pjRolledBackMsg = (r) => r.applied === 'image-restore-failed' ? '✗ Ancienne image non rétablie' + (r.msg ? ' — ' + r.msg : '') + ' : env.json est restauré mais le pod (StatefulSet) peut rester sur la nouvelle image — vérifier l\'état du projet.' : 'Image non appliquée : retour à l\'ancienne image' + (r.msg ? ' — ' + r.msg : '') + '.' + (r.restoreFailed ? ' ⚠ La restauration de env.json et du sceau a échoué : vérifier l\'environnement du projet.' : '');
const pjAppliedNote = (a) => ({ hot: 'options appliquées à chaud', 'next-start': 'options appliquées au prochain démarrage du pod', recreated: 'conteneur recréé avec les nouvelles options' }[a] || '');

$('cfgbtn').title = 'Réglages (Ctrl+,)';

// ── Options du pod (k8s) ou du conteneur (docker/podman) d'un projet — M4 « A simplifiée » (#275, contrat §5 bis) ──────────
// Champs simples avec le défaut du backend en regard et ↺ ; zone JSON « Spécification du pod » (k8s) préremplie ; refus nommés
// par champ / chemin JSON, listés ensemble ; changement de shm_size / gpus : recréation du conteneur après confirmation (P27).
// Le serveur reste seul juge : l'interface ne garde aucune liste de champs autorisés hors des libellés.
// [clé de valeur, libellé, note, nom de champ du serveur dans un refus (`field`)]
const PJ_OPT_K8S = [['cpuRequest', 'CPU demandé', '', 'pod.requests.cpu'], ['memRequest', 'Mémoire demandée', '', 'pod.requests.memory'], ['cpuLimit', 'CPU limite', '', 'pod.limits.cpu'], ['memLimit', 'Mémoire limite', '', 'pod.limits.memory'], ['ephemeral', 'Stockage éphémère (limite)', '', 'pod.limits.ephemeral-storage']];
const PJ_OPT_CTR = [['cpus', 'CPU (cpus)', 'appliqué à chaud (docker update), sans redémarrage', 'container.cpus'], ['memory', 'Mémoire (memory)', 'appliquée à chaud', 'container.memory'],
  ['pids_limit', 'Processus (pids_limit)', 'appliqué à chaud', 'container.pids_limit'], ['shm_size', 'Mémoire partagée (shm_size)', 'recrée le conteneur après confirmation', 'container.shm_size'], ['gpus', 'GPU (gpus)', 'recrée le conteneur après confirmation', 'container.gpus']];
function pjOptInit(o, warnings) {
  if (!o || !o.kind) return null;
  const cur = { values: Object.assign({}, o.values || {}), podJson: o.podJson || '' }; // #438 : l'uid/gid n'est plus propre au projet (Mes paramètres ou fiche du backend)
  return { o, cur, orig: stClone(cur), problems: [], jsonErr: '', recreate: null, busy: false, warnings: Array.isArray(warnings) ? warnings.map(String) : [] };
}
const pjOptFields = (op) => (op.o.kind === 'k8s' ? PJ_OPT_K8S : PJ_OPT_CTR);
function pjOptChanged() { const op = ST.pj && ST.pj.opt; return !!(op && JSON.stringify(op.cur) !== JSON.stringify(op.orig)); }
// seuls les champs modifiés partent ; chaîne vide = le champ hérite (#438)
function pjOptArg() {
  const op = ST.pj.opt, a = { values: {} };
  for (const k of Object.keys(op.cur.values)) if ((op.cur.values[k] || '') !== (op.orig.values[k] || '')) a.values[k] = op.cur.values[k] || '';
  if (op.cur.podJson !== op.orig.podJson) a.podJson = op.cur.podJson;
  return a;
}
// problèmes affichés au pied : locaux (JSON, uid/gid) puis ceux du serveur, avec chemin JSON ou champ
function pjOptProblems() {
  const op = ST.pj && ST.pj.opt; if (!op) return [];
  const ps = [];
  if (op.jsonErr) ps.push({ severity: 'error', message: 'Spécification du pod : ' + op.jsonErr });
  for (const x of op.problems) ps.push({ severity: 'error', message: (x.path ? x.path + ' : ' : (x.field ? x.field + ' : ' : '')) + (x.msg || 'refusé') });
  return ps;
}
function pjOptEdited() {
  const op = ST.pj && ST.pj.opt; if (op) { op.problems = []; clearTimeout(op.timer); op.timer = setTimeout(pjOptLive, 450); }
  if (ST.pj) ST.pj.res = null;
}
// validation en direct par le serveur (même code que l'enregistrement, rien n'est écrit) : refus nommés par champ / chemin JSON
async function pjOptLive() {
  const pj = ST.pj, op = pj && pj.opt; if (!op || !ST.on || op.jsonErr || !pjOptChanged()) return;
  const seq = op.seq = (op.seq || 0) + 1;
  let r; try { r = await call('projectApply', { path: pj.path, options: pjOptArg(), dryRun: true }); } catch (e) { return; }
  if (!ST.on || ST.pj !== pj || op.seq !== seq) return;
  op.problems = r && r.ok === false ? ((r.problems && r.problems.length) ? r.problems : [{ field: r.field, path: r.path, code: r.code, msg: r.msg }]) : [];
  if (r && r.recreate) op.recreateNote = true; // la confirmation viendra à l'enregistrement
  const a = document.activeElement;
  if (a && a.id === 'pjopt-json') { stRenderFoot(); pjOptPaintJsonProblems(); } else { stRenderPage(); stRenderFoot(); }
}
function pjOptPaintJsonProblems(el0) {
  const op = ST.pj && ST.pj.opt, box = el0 || $('pjopt-jsonprobs'); if (!op || !box) return;
  box.textContent = '';
  for (const x of op.problems.filter((q) => q.path || q.field === 'pod.spec')) box.appendChild(el('div', 't-red', '✗ ' + (x.path ? x.path + ' : ' : '') + x.msg));
}
function pjOptCheckJson(v) {
  const op = ST.pj.opt; op.jsonErr = '';
  if (!v.trim()) return;
  if (v.length > 16384) { op.jsonErr = 'trop long (16 Kio au plus)'; return; }
  try { const o = JSON.parse(v); if (!o || typeof o !== 'object' || Array.isArray(o)) op.jsonErr = 'un objet JSON est attendu'; } catch (e) { op.jsonErr = 'JSON illisible : ' + e.message; }
}
function pjOptBox(pj) {
  const op = pj.opt; if (!op) return null;
  const o = op.o, k8s = o.kind === 'k8s', def = o.defaults || {}, inh = o.inherited && typeof o.inherited === 'object' ? o.inherited : null;
  const rs = pj.data && pj.data.restart && typeof pj.data.restart === 'object' ? pj.data.restart : null;
  const body = el('div');
  { const nb = pjRestartBanner(rs); if (nb) body.appendChild(nb); } // #438 : notice « ⟳ à redémarrer », en tête de la boîte
  if (op.recreate) { body.appendChild(pjRecreateBox(pj)); return stBox(k8s ? 'Ressources et placement du pod' : 'Ressources du conteneur', body); }
  const bad = (f) => op.problems.filter((x) => x.field === f && !x.path);
  const t = el('table', 'sttable pjopt'); const hr = el('tr');
  for (const h of ['option', 'valeur du projet', 'hérité (si vide)', '']) hr.appendChild(el('th', '', h));
  t.appendChild(hr);
  for (const [key, label, note, fld] of pjOptFields(op)) {
    const nogpu = key === 'gpus' && o.backendType === 'podman'; // podman : pas de --gpus (refusé nommément)
    const tr = el('tr');
    const ih = inh && inh[key], ihv = ih ? (ih.value == null || ih.value === '' ? '' : String(ih.value)) : (def[key] ? String(def[key]) : '');
    const inp = stInput(op.cur.values[key] || '', (v) => { op.cur.values[key] = v; pjOptEdited(); }, ihv || '(aucun)');
    inp.classList.add('sm'); if (nogpu) { inp.disabled = true; inp.title = 'podman ne gère pas --gpus'; }
    const tdv = el('td'); tdv.appendChild(inp);
    if (note && !k8s) tdv.appendChild(el('div', 'hint', nogpu ? 'non disponible avec podman' : note));
    for (const b of bad(fld)) { inp.classList.add('bad'); tdv.appendChild(el('div', 't-red hint fielderr', '✗ ' + b.msg)); }
    const rb = stBtn('↺', () => { op.cur.values[key] = ''; pjOptEdited(); stRenderPage(); stRenderFoot(); }, '');
    rb.title = 'retirer la valeur du projet : il suit de nouveau l\'héritage'; rb.disabled = nogpu || !(op.cur.values[key] || '');
    if (op.cur.values[key]) tdv.appendChild(el('span', 'src j', 'propre au projet'));
    const tdh = el('td', 'm dim', ihv || 'aucun'); const sb = ih && urSrc(ih.from); if (sb) { tdh.append(' ', sb); }
    const ch = rs && Array.isArray(rs.changes) ? rs.changes.find((c) => c && c.field === key) : null; if (ch) tdh.appendChild(el('span', 't-orange hint', ' (en place : ' + (ch.from == null || ch.from === '' ? 'aucun' : ch.from) + ')'));
    tr.append(el('td', '', label), tdv, tdh, Object.assign(el('td'), {}));
    tr.lastChild.appendChild(rb);
    t.appendChild(tr);
  }
  const allDef = stBtn('↺ tout hériter', () => { for (const [key] of pjOptFields(op)) op.cur.values[key] = ''; if (k8s) op.cur.podJson = o.podJsonDefault || ''; pjOptCheckJson(op.cur.podJson); pjOptEdited(); stRenderPage(); stRenderFoot(); });
  allDef.disabled = !pjOptChanged() && pjOptFields(op).every(([key]) => !(op.cur.values[key] || ''));
  allDef.title = allDef.disabled ? 'rien à retirer : tout est déjà hérité' : 'retire les valeurs du projet (champs) et remet la zone JSON par défaut';
  const head = el('div', 'stbar'); head.append(el('span', 'dim', k8s ? 'Les options du pod sont appliquées au prochain démarrage du pod. Champ vide = suit la valeur héritée (et ses changements futurs).' : 'cpus, memory, pids_limit : à chaud. shm_size et gpus : recréent le conteneur après confirmation.'), el('span', 'sp'), allDef);
  body.append(head, t);
  if (k8s) { // zone JSON « Spécification du pod » : avancé
    const ta = stArea(op.cur.podJson, (v) => { op.cur.podJson = v; pjOptCheckJson(v); pjOptEdited(); const m = $('pjopt-jsonmsg'); if (m) m.textContent = op.jsonErr ? '✗ ' + op.jsonErr : ''; }, 9, '{}');
    ta.id = 'pjopt-json';
    const jh = el('div', 'stbar'); jh.append(el('b', '', 'Spécification du pod'), el('span', 'dim', ' (avancé : ressources étendues, nodeSelector, tolerations, affinity — JSON)'), el('span', 'sp'),
      stBtn('↺ défauts du backend', () => { op.cur.podJson = o.podJsonDefault || ''; pjOptCheckJson(op.cur.podJson); pjOptEdited(); stRenderPage(); stRenderFoot(); }));
    const jm = el('div', 't-red'); jm.id = 'pjopt-jsonmsg'; if (op.jsonErr) jm.textContent = '✗ ' + op.jsonErr;
    body.append(jh, ta, jm);
    const jp = el('div'); jp.id = 'pjopt-jsonprobs'; body.appendChild(jp); pjOptPaintJsonProblems(jp);
    body.appendChild(el('p', 'note', 'Défaut du backend pour cette zone : ' + (o.podJsonDefault || '{}') + '. CPU et mémoire se règlent dans les champs ci-dessus. Pas de plafond : tu es responsable de la consommation sur ton cluster ; privileged, capacités, securityContext, hostPath, hostNetwork, volumes, serviceAccountName… sont refusés nommément.'));
  } else body.appendChild(el('p', 'note', 'Pas de plafond : tu es responsable de la consommation sur ton hôte.'));
  // utilisateur : lecture seule (#438, P2) — même uid pour tous les projets d'un backend (ils partagent .claude) ; se règle dans Mes paramètres ou la fiche du backend
  { const ra = o.runAs || o.runAsDefault || null, v = el('div');
    if (ra) { v.append(el('span', 'm', (ra.uid || '') + ':' + (ra.gid || '')), ' ', (o.runAs && urSrc(o.runAs.from)) || ''); }
    else v.appendChild(el('span', 'dim', 'défaut de la plateforme'));
    const a = el('a', 'lnk', 'Mes paramètres › Défauts'); a.href = '#'; a.onclick = (ev) => { ev.preventDefault(); stKeepClear(); ST.page = 'defauts'; ST.test = null; stRender(); };
    v.append(el('span', 'hint', ' — même utilisateur pour tous les projets d\'un backend (ils partagent .claude) : se règle dans '), a, el('span', 'hint', ' ou dans la fiche du backend'));
    body.appendChild(stForm([['Utilisateur (uid : gid)', v]])); }
  for (const w of op.warnings) body.appendChild(el('div', 'stwarn', '⚠ ' + w)); // avertissements du serveur (textContent)
  if (o.shared && !op.warnings.some((w) => /partag/i.test(w))) body.appendChild(el('div', 'stwarn', '⚠ Si ce backend est partagé avec d\'autres utilisateurs, leurs projets ne sont pas isolés des vôtres (un autre compte peut créer un objet qui imite les vôtres).'));
  return stBox(k8s ? 'Ressources et placement du pod' : 'Ressources du conteneur', body, el('span', 'dim', 'objet du projet'));
}
// notice « à redémarrer » de la page du projet (#438, user-resources.md §5) : changements, causes, action ; `blocks` = projets du backend bloqués par un changement d'uid
function pjRestartBanner(rs) {
  if (!rs) return null;
  const ch = restartChanges(rs), cs = Array.isArray(rs.causes) ? rs.causes : [];
  const b = el('div', 'rbanner'); b.append('⟳ ', el('b', '', 'À redémarrer'), ' — ce projet tourne avec d\'anciennes valeurs' + (ch.length ? ' : ' + ch.map((c) => c.text + (c.cause ? ' (' + c.cause + ')' : '')).join(' ; ') : '') + (!ch.length && cs.length ? ' (' + cs.map(restartCause).join(', ') + ')' : '') + '. Elles s\'appliquent à son prochain démarrage : ', el('b', '', 'Arrêter'), ' puis ', el('b', '', 'Ouvrir'), ' le projet.');
  if (cs.includes('owner') && Array.isArray(rs.blocks) && rs.blocks.length) b.append(' Tant qu\'il tourne, les autres projets du backend (' + rs.blocks.join(', ') + ') ne peuvent pas démarrer avec le nouvel utilisateur.');
  return b;
}
// confirmation de recréation (P27) : perdu / gardé, fermeture annoncée, jeton à usage unique renvoyé à la confirmation
function pjRecreateBox(pj, st) {
  const op = st || pj.opt, rc = op.recreate, name = pj.path.split(/[\\/]/).filter(Boolean).pop();
  const b = el('div', 'pjrecreate');
  b.appendChild(el('h4', '', 'Recréer le conteneur de ' + name + ' ?'));
  const g = el('div', 'stform');
  g.append(el('label', 't-red', 'Perdu'), el('div', '', (rc.lost && rc.lost.length ? rc.lost : ['tout ce qui a été installé dans le conteneur (paquets, outils)', 'les fichiers hors du volume (hors /space)']).join(' · ')));
  g.append(el('label', 't-green', 'Gardé'), el('div', '', (rc.kept && rc.kept.length ? rc.kept : ['le dossier du projet', 'la connexion claude.ai (.claude)', 'l\'état et l\'approbation (.claude-launcher/)']).join(' · ')));
  b.appendChild(g);
  if (rc.sessionOpen) b.appendChild(el('p', 't-orange', 'Une session claude est en cours : le projet sera d\'abord fermé.'));
  if (rc.changes && rc.changes.length) b.appendChild(el('p', 'note', 'Nouvelles options : ' + rc.changes.map((c) => c.key + ' ' + (c.to || '(défaut)') + (c.from ? ' (au lieu de ' + c.from + ')' : '')).join(', ') + '. En cas d\'échec, l\'ancien conteneur est remis en place.'));
  if (op.err) b.appendChild(el('p', 't-red', '✗ ' + op.err));
  const bar = el('div', 'stbar');
  bar.append(stBtn('Annuler', () => { op.recreate = null; op.err = ''; if (op.arg) pj.imgRc = null; stRender(); }),
    stBtn(rc.sessionOpen ? 'Fermer et recréer' : 'Recréer', async () => {
      if (op.busy) return; op.busy = true; op.err = ''; stRenderPage();
      let r; try { r = await call('projectApply', op.arg ? Object.assign({}, op.arg, { confirm: rc.token }) : { path: pj.path, options: pjOptArg(), confirm: rc.token }); } catch (e) { r = { ok: false, msg: stErrText(e) }; }
      op.busy = false;
      if (r && r.ok) { op.recreate = null; pj.imgRc = null; await pjLoad(); if (ST.pj) ST.pj.res = { saved: true, note: pjAppliedNote(r.applied), warn: r.warn || '' }; stRender(); return; }
      if (r && r.recreate) { op.recreate = r.recreate; op.err = 'nouvelle confirmation nécessaire'; stRender(); return; }
      if (r && (r.applied === 'image-rolled-back' || r.applied === 'image-restore-failed')) { op.recreate = null; pj.imgRc = null; await pjLoad(); if (ST.pj) ST.pj.res = { msg: pjRolledBackMsg(r) }; stRender(); return; }
      op.err = (r && (r.msg || (r.problems && r.problems[0] && r.problems[0].msg))) || 'recréation refusée';
      stRender();
    }, 'pri'));
  if (op.busy) b.appendChild(el('p', 'dim', 'recréation en cours…'));
  b.appendChild(bar);
  return b;
}
// réponse de projectApply pour la part « options » : true si traitée (refus par champ, recréation à confirmer)
function pjOptHandle(r, arg) {
  const pj = ST.pj, op = pj && pj.opt;
  if (!op || !arg.options || !r) return false;
  if (r.recreate) { op.recreate = r.recreate; op.err = ''; stRender(); return true; }
  if (r.ok === false && (r.problems || r.field)) {
    op.problems = (r.problems && r.problems.length) ? r.problems : [{ field: r.field, path: r.path, code: r.code, msg: r.msg }];
    stRender(); return true;
  }
  return false;
}


// ── Jeton GitHub de l'utilisateur (#281, maquette M1 A) : page « Launcher » réduite à la boîte GitHub ──────────────────────────
// Contrat user-backends.md §8 / §11 : githubTokenStatus, githubTokenMode, githubPatSet, githubPatDelete. Le PAT n'est jamais renvoyé ni
// réaffiché : l'état est une empreinte, un compte, une expiration ; le champ est vidé après l'envoi. Les actions sont immédiates.
const GH_OAUTH_WARN_MIN = 30; // bandeau orange à 30 min de l'échéance du jeton de la connexion
function ghTime(v) { // ISO 8601 ou époque (s / ms) -> Date, null si absent
  if (v == null || v === '' || v === 0) return null;
  const d = typeof v === 'number' ? new Date(v < 1e12 ? v * 1000 : v) : new Date(v);
  return isNaN(d.getTime()) ? null : d;
}
const ghDay = (d) => d.toISOString().slice(0, 10);
const ghHour = (d) => String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
async function ghLoad() {
  const G = ST.gh;
  try { G.st = await call('githubTokenStatus'); G.err = ''; } catch (e) { G.err = e.message; }
  G.loading = false;
  if (ST.gh === G && ST.page === 'launcher') { stRenderPage(true); stRenderFoot(); }
}
async function ghAct(fn) { // action immédiate : relit l'état ensuite
  const G = ST.gh; if (G.busy) return; G.busy = true; stRenderPage();
  try { await fn(G); } catch (e) { G.res = { err: e.message }; }
  G.busy = false;
  try { G.st = await call('githubTokenStatus'); } catch (e) { G.err = e.message; }
  if (ST.gh === G) { stRenderPage(); stRenderFoot(); }
}
function stPageGithubUser(p) {
  if (!ST.gh) { ST.gh = { st: null, loading: true, busy: false, err: '', res: null, effect: false }; ghLoad(); }
  const G = ST.gh, st = G.st || {}, pat = st.pat || {}, oa = st.oauth || {};
  if (G.loading) { p.appendChild(el('p', 'dim', 'Chargement de la boîte GitHub…')); return; }
  if (!G.st) { p.appendChild(el('div', 't-red', 'Lecture impossible : ' + (G.err || 'erreur'))); return; }
  const mode = st.mode === 'oauth' ? 'oauth' : 'pat';
  const body = el('div', 'ghuser'), rows = [];
  const modeBtn = (m, label) => {
    const b = stBtn((mode === m ? '● ' : '○ ') + label, () => { if (mode === m) return; ghAct(async (g) => { const r = await call('githubTokenMode', { mode: m }); g.res = r && r.ok === false ? { err: r.msg || 'choix refusé' } : { ok: 'Source du jeton : ' + (m === 'oauth' ? 'jeton de la connexion' : 'PAT collé'), effect: true }; if (!(r && r.ok === false)) g.effect = true; }); }, mode === m ? 'pri' : '');
    return b;
  };
  const choice = el('div', 'ghmode');
  const oBtn = modeBtn('oauth', 'Jeton de la connexion');
  if (oa.available === false) { oBtn.disabled = true; oBtn.title = oa.reason || 'la plateforme ne transmet pas le jeton de connexion'; }
  choice.append(modeBtn('pat', 'PAT collé'), oBtn);
  if (oa.available === false) choice.appendChild(el('span', 'dim', ' — indisponible : ' + (oa.reason || 'la plateforme ne transmet pas le jeton de connexion (demande à l\'administrateur)')));
  rows.push(['Source du jeton', choice, mode === 'pat' ? 'PAT : tu le crées sur github.com (droits à sélectionner : voir « Droits du jeton » ci-dessous). Conseillé pour les sessions longues.' : '']);
  if (mode === 'pat') {
    const w = el('span', 'stfont secwrap');
    const i = el('input', 'stin'); i.type = 'password'; i.autocomplete = 'off'; i.spellcheck = false;
    i.placeholder = pat.set ? 'saisir pour remplacer' : 'colle ton jeton GitHub (PAT)';
    const eye = el('button', 'eye'); eye.type = 'button'; eye.textContent = '👁'; eye.disabled = true; eye.title = 'révélation refusée depuis un accès web distant';
    const send = stBtn('Enregistrer le jeton', () => {
      const v = i.value.trim(); if (!v) return;
      i.value = ''; // vidé dès l'envoi, jamais réaffiché
      ghAct(async (g) => {
        const r = await call('githubPatSet', { token: v });
        if (!r || r.ok === false) { g.res = { err: (r && r.msg) || 'jeton refusé : rien n\'a été enregistré' }; return; }
        const me = (whoSpace && whoSpace.login) || '';
        g.res = { ok: 'Jeton enregistré pour le compte ' + (r.login || '?') + '.', warn: r.warning || (r.login && me && r.login.toLowerCase() !== me.toLowerCase() ? 'ce PAT appartient au compte ' + r.login + ', pas à ' + me + ' : tes sessions agiront au nom de ce compte' : '') };
        g.effect = true;
      });
    }, 'pri');
    send.disabled = !!G.busy;
    i.addEventListener('keydown', (e) => { if (e.key === 'Enter') send.click(); });
    w.append(el('span', 'ghfield'), i, send);
    w.firstChild.append(eye);
    const exp = ghTime(pat.expires);
    const hint = el('span', '');
    if (pat.set) {
      hint.append('enregistré · empreinte SHA256 ' + (pat.sha256 || '?') + ' · compte ', el('b', '', pat.login || '?'),
        exp ? ' · expire le ' + ghDay(exp) : ' · sans expiration connue', ' — jamais réaffiché : colle un nouveau jeton pour le remplacer · ');
      hint.appendChild(stBtn('Supprimer', () => ghAct(async (g) => { const r = await call('githubPatDelete'); g.res = r && r.ok === false ? { err: r.msg || 'suppression refusée' } : { ok: 'Jeton supprimé.' }; if (!(r && r.ok === false)) g.effect = true; }), 'danger'));
      if (exp && exp.getTime() < Date.now()) hint.append(el('span', 't-red', ' · expiré'));
    } else hint.textContent = 'aucun jeton enregistré — colle un PAT : il est vérifié auprès de GitHub avant d\'être gardé dans ton coffre, jamais réaffiché.';
    rows.push(['Jeton GitHub', w, '']);
    rows.push(['', hint, '']);
    rows.push(['Droits du jeton', ghRightsHelp(), '']); // hotfix v8.2.3 : quoi cocher à la création du jeton
  } else {
    const since = ghTime(oa.since), exp = ghTime(oa.expires), st2 = el('span', 'm');
    if (oa.present) {
      const left = exp ? (exp.getTime() - Date.now()) / 60000 : null;
      st2.append(el('span', 't-green', '● présent'), since ? ' · reçu à ' + ghHour(since) + ' · ' : ' · ');
      st2.append(el('span', left != null && left <= 0 ? 't-red' : left != null && left <= GH_OAUTH_WARN_MIN ? 't-orange' : 't-yellow', exp ? (left <= 0 ? 'expiré depuis ' + ghHour(exp) : 'expire vers ' + ghHour(exp) + ' (8 h)') : 'expiration inconnue'));
    } else st2.append(el('span', 't-orange', '○ absent'));
    rows.push(['État', st2, 'Jamais écrit (ni disque, ni journal) : gardé en mémoire et passé à tes sessions à l\'ouverture. Une session claude ouverte plus de 8 h perd l\'accès git : rouvre le projet après t\'être reconnecté, ou choisis un PAT.']);
  }
  const f = stForm(rows); f.classList.add('ghform');
  body.appendChild(f);
  if (mode === 'oauth') {
    if (!oa.present) body.appendChild(el('div', 'fe err', 'jeton de la connexion absent : gh, git et milestones sans accès GitHub — choisis un PAT ou demande l\'activation à l\'administrateur'));
    body.appendChild(el('div', 'fe warn', 'L\'application GitHub du launcher doit être installée sur ton compte ou ton organisation pour que ce jeton accède à tes dépôts.'));
  }
  if (G.res) body.appendChild(el('div', 'fe ' + (G.res.err ? 'err' : 'ok'), (G.res.err ? '✗ ' : '✓ ') + (G.res.err || G.res.ok)));
  if (G.res && G.res.warn) body.appendChild(el('div', 'fe warn', '⚠ ' + G.res.warn));
  if (G.err) body.appendChild(el('div', 'fe err', '✗ ' + G.err));
  const extra = G.effect ? el('span', 't-orange', '⟳ sessions claude : pris à la prochaine ouverture d\'un projet') : el('span', 'dim', 'milestones des cartes, gh et git dans tes sessions claude');
  p.appendChild(stBox('GitHub', body, extra));
}

// ── Jeton claude de l'utilisateur (#286, LOT-4) : boîte « Claude (consommation) » sous « Consommation », MÊME composant que la boîte GitHub ─────────────
// Contrat user-backends.md §4 / §11 : claudeTokenStatus {set, sha256, since, usage:{ok, err?}}, claudeTokenSet {token} -> {ok, since} | {ok:false, msg}, claudeTokenDelete.
// Le jeton (claude setup-token) n'est JAMAIS réaffiché : champ vidé dès l'envoi, œil grisé ; la vérification (401/403 refusés, « non vérifié » si injoignable) est celle du serveur.
// Forme d'un jeton `claude setup-token` : sk-ant-oat01-… (contrat §4). Une clé API est refusée nommément, un autre préfixe aussi.
function clFormCheck(v) {
  if (/^sk-ant-api/.test(v)) return 'c\'est une clé API, pas un jeton claude setup-token';
  if (!/^sk-ant-oat01-/.test(v)) return 'forme inattendue : attendu sk-ant-oat01-…';
  if (!/^[A-Za-z0-9_-]{1,512}$/.test(v)) return 'jeton invalide : 1 à 512 caractères [A-Za-z0-9_-] attendus';
  return '';
}
const CL_REFRESH_MS = 60000; // « Rafraîchir » : au plus une relecture par minute
const CL_OLD_MONTHS = 11; // alerte « à renouveler » (jeton valable environ 1 an)
function clMonthsSince(d) { const n = new Date(); return Math.max(0, (n.getFullYear() - d.getFullYear()) * 12 + (n.getMonth() - d.getMonth()) - (n.getDate() < d.getDate() ? 1 : 0)); }
const clAgo = (m) => (m < 1 ? 'il y a moins d\'un mois' : 'il y a ' + m + ' mois');
async function clLoad() {
  const C = ST.cl;
  try { C.st = await call('claudeTokenStatus'); C.err = ''; } catch (e) { C.err = e.message; }
  C.loading = false;
  if (ST.cl === C && ST.page === 'launcher') { stSafe('page', () => stRenderPage(true)); }
}
async function clAct(fn) {
  const C = ST.cl; if (C.busy) return; C.busy = true; stRenderPage();
  try { await fn(C); } catch (e) { C.res = { err: e.message }; }
  C.busy = false;
  try { C.st = await call('claudeTokenStatus'); C.err = ''; } catch (e) { C.err = e.message; }
  if (ST.cl === C) { stRenderPage(); stRenderFoot(); }
}
function stPageClaudeUser(p) {
  if (!ST.cl) { ST.cl = { st: null, loading: true, busy: false, err: '', res: null }; clLoad(); }
  const C = ST.cl, st = C.st || {};
  if (C.loading) { p.appendChild(el('p', 'dim', 'Chargement de la boîte Claude…')); return; }
  if (!C.st) { p.appendChild(el('div', 't-red', 'Jeton claude : lecture impossible : ' + (C.err || 'erreur'))); return; }
  const since = st.since ? new Date(st.since) : null, valid = since && !isNaN(since.getTime());
  const months = valid ? clMonthsSince(since) : 0, old = months >= CL_OLD_MONTHS;
  const body = el('div', 'ghuser clbox');
  const w = el('span', 'stfont secwrap');
  const i = el('input', 'stin'); i.type = 'password'; i.autocomplete = 'off'; i.spellcheck = false;
  i.placeholder = st.set ? 'saisir pour remplacer' : 'colle ton jeton (claude setup-token)';
  const eye = el('button', 'eye'); eye.type = 'button'; eye.textContent = '👁'; eye.disabled = true; eye.title = 'révélation refusée : un jeton claude n\'est jamais réaffiché';
  const send = stBtn('Enregistrer le jeton', () => {
    const v = i.value.trim(); if (!v) return;
    i.value = ''; // vidé dès l'envoi, jamais réaffiché
    const bad = clFormCheck(v); // contrôle de forme AVANT l'envoi : une clé API n'est jamais transmise (messages du contrat §4 ; le serveur reste l'autorité)
    if (bad) { C.res = { err: bad }; stRenderPage(); return; }
    clAct(async (c) => {
      const r = await call('claudeTokenSet', { token: v });
      c.res = !r || r.ok === false ? { err: (r && r.msg) || 'jeton refusé : rien n\'a été enregistré' } : { ok: 'Jeton claude enregistré' + (r.usageReadable === false ? '.' : ' : ta consommation est relue avec lui.'), warn: r.warning || (r.usageReadable === false ? 'jeton enregistré, mais la consommation reste illisible avec lui' : '') };
    });
  }, 'pri');
  send.disabled = !!C.busy;
  i.addEventListener('keydown', (e) => { if (e.key === 'Enter') send.click(); });
  w.append(el('span', 'ghfield'), i, send); w.firstChild.append(eye);
  // `usageSource` (admin) = source EFFECTIVE de la consommation affichée ; sinon `source` (jeton collé / identifiants du hub / aucune) ; ancien serveur : déduit de `set`
  const source = st.usageSource || st.source || (st.set ? 'token' : 'none');
  const hint = el('span', '');
  if (st.set) {
    hint.append('enregistré · empreinte SHA256 ' + (st.sha256 || '?') + (valid ? ' · collé le ' + ghDay(since) + ' (' + clAgo(months) + ')' : '') + ' · valable environ 1 an — jamais réaffiché : colle un nouveau jeton pour le remplacer · ');
    hint.appendChild(stBtn('Supprimer', () => clAct(async (c) => { const r = await call('claudeTokenDelete'); c.res = r && r.ok === false ? { err: r.msg || 'suppression refusée' } : { ok: 'Jeton claude supprimé.' }; }), 'danger'));
    if (old) hint.append(el('span', 't-orange', ' · à renouveler : créé ' + clAgo(months)));
  } else hint.textContent = source === 'hub' ? 'aucun jeton collé : la consommation et les sessions utilisent les identifiants du hub (/login) ; colle un jeton pour le préférer.' : 'aucun jeton enregistré : sans lui, la consommation reste vide et claude demandera /login dans chaque projet.';
  const srcTxt = source === 'token' ? 'jeton collé' + (st.sha256 ? ' · empreinte ' + st.sha256 : '') + (valid ? ' · ' + ghDay(since) : '') : source === 'hub' ? 'identifiants du hub (/login)' : 'aucune (consommation vide)';
  const renew = !!(st.usage && st.usage.renew); // 401/403 : jeton refusé ou révoqué (un nouveau jeton révoque l'ancien)
  const left = Math.max(0, CL_REFRESH_MS - (Date.now() - (C.refreshedAt || 0)));
  const rb = stBtn(left > 0 ? 'Rafraîchir (' + Math.ceil(left / 1000) + ' s)' : 'Rafraîchir', () => clAct(async (c) => {
    c.refreshedAt = Date.now();
    const r = await call('claudeUsageRefresh');
    if (r && r.ok === false) { if (r.retryIn) c.refreshedAt = Date.now() - CL_REFRESH_MS + r.retryIn * 1000; c.res = { err: r.msg || 'relecture refusée' }; } else c.res = { ok: 'Consommation relue.' };
  }));
  rb.disabled = !!C.busy || left > 0 || !st.set; rb.title = !st.set ? 'colle d\'abord un jeton' : left > 0 ? 'au plus une relecture par minute' : 'relit la consommation maintenant (au plus une fois par minute)';
  const rows = [['Source de la consommation', (() => { const w2 = el('span', ''); w2.append(el('span', source === 'none' || renew ? 't-orange' : 't-green', srcTxt + (renew ? ' — à renouveler' : '')), ' ', rb); return w2; })(), 'le jeton collé est préféré aux identifiants du hub'],
    ...(st.usageNote ? [['', el('span', 't-orange', st.usageNote), '']] : []), /* usageNote : texte du serveur tel quel */ ['Jeton claude', w, ''], ['', hint, ''],
    ['', el('span', 'dim', 'Sur ton poste : claude setup-token, puis colle le jeton (sk-ant-oat01-…). Il vaut environ 1 an. Regénérer un jeton révoque le précédent : colle alors le nouveau ici. Il sert à lire ta consommation et il est fourni à toutes tes sessions de projet (jamais aux backends) ; stocké en clair dans ton coffre (#279).'), '']];
  if (renew) rows.push(['', el('span', 't-orange', '⚠ à renouveler : jeton claude refusé ou révoqué (un nouveau jeton révoque l\'ancien) — recrée-le avec claude setup-token et colle-le ici.'), '']);
  const f = stForm(rows); f.classList.add('ghform'); body.appendChild(f);
  if (st.set && st.usage && st.usage.ok === false) body.appendChild(el('div', 'fe err', '✗ ' + (st.usage.unreadable ? 'jeton enregistré, consommation illisible : ' : 'dernière lecture de la consommation : ') + (st.usage.err || 'échec')));
  if (C.res) body.appendChild(el('div', 'fe ' + (C.res.err ? 'err' : 'ok'), (C.res.err ? '✗ ' : '✓ ') + (C.res.err || C.res.ok)));
  if (C.res && C.res.warn) body.appendChild(el('div', 'fe warn', '⚠ ' + C.res.warn));
  if (C.err) body.appendChild(el('div', 'fe err', '✗ ' + C.err));
  p.appendChild(stBox('Claude (consommation)', body, el('span', 'dim', 'claude setup-token · coffre')));
}

// ── Administration › Comptes (#278, maquette M1 C ; contrat contracts/accounts.md §5-§9) ──────────────────────────────────────
// Mode serveur (proxy) seulement, admin seul. Toutes les décisions s'enregistrent tout de suite (méthodes R1 account*) ; message et motif sont
// du texte brut, toujours posés en textContent.
const ACC_FILTERS = [['all', 'Tous'], ['pending', 'En attente'], ['active', 'Actifs'], ['suspended', 'Suspendus'], ['rejected', 'Refusés'], ['revoked', 'Révoqués']];
const ACC_STATE = { pending: ['en attente', 't-yellow'], active: ['actif', 't-green'], suspended: ['suspendu', 't-orange'], rejected: ['refusé', 't-red'], revoked: ['révoqué', 't-red'] };
const ACC_ERR = {
  transition: 'transition impossible depuis l\'état actuel du compte', self: 'ton propre compte : état et rôle modifiables par un autre administrateur seulement',
  helm: 'compte géré par Helm : état et rôle figés par le chart', 'last-admin': 'dernier administrateur : nomme d\'abord un autre admin',
  invalid: 'valeur refusée', registry: 'registre des comptes illisible', busy: 'registre occupé, réessaie', mode: 'réservé au mode serveur', unknown: 'compte introuvable', conflict: 'réglage modifié entre-temps : relu, recommence', store: 'fichier des droits illisible',
};
const accSt = () => (ST.acc = ST.acc || { list: [], counts: {}, filter: 'all', loaded: false, err: '', stop: null, defaults: {}, maxPending: 0, registration: false });
const accPending = () => (accProxy() && stAdmin() && ST.acc && ST.acc.counts && ST.acc.counts.pending) || 0;
const accName = (a) => a.login || (a.managed === 'local' ? 'admin@local' : a.id || '?');
const accMsg = (r, dflt) => (r && (r.msg || ACC_ERR[r.code])) || dflt;
function accDate(iso, full) {
  const d = iso ? new Date(iso) : null; if (!d || isNaN(d)) return '—';
  const p = (n) => String(n).padStart(2, '0');
  return full ? p(d.getDate()) + '/' + p(d.getMonth() + 1) + '/' + d.getFullYear() + ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) : p(d.getMonth() + 1) + '-' + p(d.getDate());
}
// relit le registre (mode serveur, admin) ; silencieux : l'échec garde la liste précédente
async function accRefresh(soft) {
  if (!ST.on || !accProxy() || !stAdmin()) return;
  const A = accSt();
  try {
    const r = await transport.call('accountList', { state: 'all' });
    if (!ST.on || !r) return;
    A.list = Array.isArray(r.accounts) ? r.accounts : []; A.counts = r.counts || {}; A.defaults = r.defaults || {}; A.allowPrivateGlobal = r.allowPrivateGlobal === true; // accountList.allowPrivateGlobal (racine) = users.allowPrivateNetworks
    A.maxPending = r.maxPending || 0;
    A.registration = !!r.registration; A.err = r.error || ''; A.loaded = true;
  } catch (e) { A.err = A.loaded ? A.err : String((e && e.message) || e); A.loaded = true; }
  if (!ST.on) return;
  stSafe('rail', stRenderRail);
  if (ST.page === 'comptes') { stSafe('page', () => stRenderPage(!!soft)); stRenderFoot(); }
}
function accFoot(f) {
  const close = el('button', 'btn', 'Fermer'); close.onclick = () => stClose();
  f.append(el('span', 'dim', 'Les décisions s\'enregistrent tout de suite.'), el('span', 'sp'), close);
}
// administrateurs effectifs (accès actif de rôle admin, comptes Helm et local compris) : sert à griser les actions du dernier
const accAdmins = () => accSt().list.filter((a) => (a.managed ? a.role === 'admin' : a.state === 'active' && a.role === 'admin')).length;
const accSelf = (a) => !!(whoUser && a.login && whoUser.login === a.login);

// boîte de dialogue dans la fenêtre de réglages (ne remplace pas la fenêtre, contrairement à openModal)
function accDialog(title, build) {
  accDialogClose();
  const veil = el('div', 'acveil'); veil.id = 'acveil';
  const d = el('div', 'acdlg'); d.setAttribute('role', 'dialog');
  const h = el('h3', '', title); d.appendChild(h);
  const err = el('div', 'acerr t-red hidden'); err.id = 'acerr';
  const end = el('div', 'acend');
  const cancel = el('button', 'btn', 'Annuler'); cancel.onclick = accDialogClose;
  const ctl = { body: d, end, err, cancel, busy: false, close: accDialogClose };
  ctl.ok = (label, cls, fn) => {
    const b = el('button', 'btn ' + (cls || 'pri'), label);
    b.onclick = async () => {
      if (ctl.busy) return; ctl.busy = true; b.disabled = true; err.classList.add('hidden');
      try { const keep = await fn(); if (keep !== false) accDialogClose(); }
      catch (e) { err.textContent = '✗ ' + stErrText(e); err.classList.remove('hidden'); }
      ctl.busy = false; b.disabled = false;
    };
    end.append(cancel, b); return b;
  };
  build(ctl);
  if (!end.children.length) { cancel.textContent = 'Fermer'; end.appendChild(cancel); }
  d.append(err, end); veil.appendChild(d);
  veil.addEventListener('mousedown', (e) => { if (e.target === veil) accDialogClose(); });
  veil.addEventListener('keydown', (e) => { if (e.key === 'Escape') { e.stopPropagation(); accDialogClose(); } });
  $('modalbox').appendChild(veil);
  const f = d.querySelector('input,textarea,.btn.pri,.btn'); if (f) f.focus();
  return ctl;
}
function accDialogClose() { const v = $('acveil'); if (v) v.remove(); }
const accRow = (d, label, node) => { d.append(el('label', '', label), node); };
const accIn = (val, ph) => { const i = el('input', 'stin w'); i.type = 'number'; i.min = 1; i.max = 1000; i.value = val == null ? '' : val; i.placeholder = ph; return i; };
// valeur d'un champ de limite : vide = défaut global (null), sinon entier 1..1000
function accLim(i, what) {
  const t = i.value.trim(); if (!t) return null;
  const n = Number(t); if (!Number.isInteger(n) || n < 1 || n > 1000) throw new Error(what + ' : entier de 1 à 1000, ou vide pour le défaut global');
  return n;
}
// appel d'une méthode de décision : ok:false → message de la boîte (rien n'est fermé), succès → liste relue
async function accCall(method, args) {
  const r = await transport.call(method, args);
  if (!r || r.ok === false) throw new Error(accMsg(r, 'refusé'));
  return r;
}
async function accDone(r, A) {
  if (r && Array.isArray(r.stopped)) A.stop = { id: r.account && r.account.id, name: r.account && accName(r.account), stopped: r.stopped, at: Date.now() };
  await accRefresh();
}

function accFilterBar(A) {
  const bar = el('div', 'acchips');
  for (const [k, t] of ACC_FILTERS) {
    const n = k === 'all' ? A.list.length : (A.counts[k] != null ? A.counts[k] : A.list.filter((a) => a.state === k).length);
    const c = el('span', 'chip' + (A.filter === k ? ' on' : ''), t + ' ' + n); c.onclick = () => { A.filter = k; stRenderPage(); };
    bar.appendChild(c);
  }
  bar.appendChild(el('span', 'sp'));
  if (A.maxPending) bar.appendChild(el('span', 'hint', 'plafond des demandes : ' + (A.counts.pending || 0) + ' / ' + A.maxPending));
  return bar;
}
function accStopBanner(A) {
  const S = A.stop; if (!S) return null;
  const bad = S.stopped.filter((x) => !x.ok), box = el('div', 'acstop ' + (bad.length ? 'bad' : 'ok'));
  const head = el('div', 'acstoph');
  head.append(el('b', '', 'Arrêt des projets de ' + (S.name || 'ce compte') + ' : '), document.createTextNode(S.stopped.length ? (S.stopped.length - bad.length) + ' arrêté(s)' + (bad.length ? ', ' + bad.length + ' en échec' : '') : 'aucun projet en marche'));
  head.appendChild(el('span', 'sp'));
  if (bad.length && S.id) { const re = stBtn('Relancer l\'arrêt', async () => { try { const r = await accCall('accountStopProjects', { id: S.id }); A.stop = { id: S.id, name: S.name, stopped: r.stopped || [], at: Date.now() }; } catch (e) { A.stop.err = e.message; } stRenderPage(); }, 'danger', 'accountStopProjects'); head.appendChild(re); }
  const x = stBtn('✕', () => { A.stop = null; stRenderPage(); }); head.appendChild(x);
  box.appendChild(head);
  if (S.stopped.length) { const ul = el('ul', 'acrun'); for (const s of S.stopped) { const li = el('li', s.ok ? '' : 't-red'); li.append(document.createTextNode((s.ok ? '✓ ' : '✗ ') + s.project), el('span', 'm', ' · ' + (s.backend || '')), s.ok ? document.createTextNode('') : el('span', 'm', ' — ' + (s.err || 'échec'))); ul.appendChild(li); } box.appendChild(ul); }
  if (S.err) box.appendChild(el('div', 't-red', '✗ ' + S.err));
  return box;
}

function stPageComptes(p) {
  const A = accSt();
  p.appendChild(el('h4', '', 'Comptes'));
  p.appendChild(el('p', 'ex', 'Comptes GitHub admis sur ce serveur. Une décision s\'applique à la requête suivante du compte ; elle est journalisée. Les comptes listés dans les valeurs Helm (auth.admins, auth.users) sont actifs d\'office et gérés par Helm : leur état et leur rôle ne se changent pas ici, leurs limites si.'));
  if (!A.loaded) { p.appendChild(el('p', 'dim', 'Chargement…')); return; }
  if (A.err) p.appendChild(el('div', 't-red', '⚠ ' + A.err));
  if (!A.registration) p.appendChild(el('p', 'note', 'Inscription fermée (auth.registration.enabled: false) : seuls les logins des listes Helm franchissent le proxy ; le registre ne sert alors qu\'aux limites.'));
  const stop = accStopBanner(A); if (stop) p.appendChild(stop);
  if (stAdmin()) p.appendChild(csBox()); // #436 : droits des conteneurs (défaut)
  p.appendChild(accFilterBar(A));
  const rows = A.list.filter((a) => A.filter === 'all' || a.state === A.filter);
  if (!rows.length) { p.appendChild(el('p', 'dim', A.filter === 'all' ? 'Aucun compte pour le moment.' : 'Aucun compte dans cet état.')); return; }
  const t = el('table', 'sttable acctable');
  const hr = el('tr'); for (const h of ['Compte', 'État', 'Rôle', 'Projets', 'En marche', 'Demandé', 'Décidé par / le', 'Réseaux privés', 'Conteneurs', 'Actions']) { const th = el('th', '', h); if (h === 'Réseaux privés') th.title = 'adresses privées admises dans les backends et URLs de ce compte (users.allowPrivateNetworks ou option du compte)'; hr.appendChild(th); }
  t.appendChild(hr);
  for (const a of rows) t.appendChild(accRowOf(a, A));
  p.appendChild(t);
  p.appendChild(el('div', 'hint acnote', 'Clic sur une ligne : historique du compte. Comptes gérés par Helm (🔒) : état et rôle figés par le chart, limites modifiables. Les administrateurs sont limités comme tout compte.'));
}
const ACC_MANAGED = { 'helm-admin': ['🔒 admin de secours (Helm)', 'auth.admins'], 'helm-user': ['🔒 utilisateur Helm', 'auth.users'], local: ['🔒 local de secours', ''] };
function accRowOf(a, A) {
  const tr = el('tr', a.state === 'pending' ? 'hl' : '');
  tr.onclick = (e) => { if (!e.target.closest('button')) accHistory(a); };
  const who = el('td'); who.appendChild(document.createTextNode(accName(a)));
  const self = accSelf(a); if (self) who.appendChild(el('span', 'actag', 'vous'));
  const mg = a.managed && ACC_MANAGED[a.managed]; const helmTip = mg ? (mg[1] ? 'géré par Helm (' + mg[1] + ') : modifier les valeurs du chart' : 'compte local de secours : état et rôle non modifiables') : '';
  if (mg) { const g = el('span', 'actag', mg[0]); g.title = helmTip; who.appendChild(g); }
  if (a.id) who.appendChild(el('div', 'acid', a.id));
  const sv = ACC_STATE[a.state] || [a.state, 'dim'];
  const hasRole = a.state === 'active' || a.state === 'suspended' || a.state === 'revoked' || !!a.managed;
  const usage = (n, max) => (n == null ? '—' : max ? n + ' / ' + max : String(n));
  const lim = a.limits || {}, u = a.usage;
  const live = a.state === 'active' || a.state === 'suspended' || a.state === 'revoked' || !!a.managed;
  const decided = a.managed ? el('td', 'm', a.managed === 'local' ? '—' : 'Helm ' + (ACC_MANAGED[a.managed] || ['', ''])[1]) : el('td', a.decidedAt ? '' : 'dim', a.decidedAt ? (a.decidedByLogin || a.decidedBy || '?') + ' · ' + accDate(a.decidedAt) : '—');
  const role = el('td'); if (hasRole && a.role) role.appendChild(el('span', 'acrole' + (a.role === 'admin' ? ' adm' : ''), a.role)); else role.className = 'dim', role.textContent = '—';
  const stCell = el('td'); stCell.appendChild(el('span', 'acst ' + sv[1], a.managed ? 'actif' : sv[0]));
  tr.append(who, stCell, role,
    el('td', live && u ? '' : 'dim', live && u ? usage(u.projects, lim.maxProjects) : '—'),
    el('td', live && u ? '' : 'dim', live && u ? usage(u.running, lim.maxRunning) : '—'),
    el('td', a.requestedAt ? '' : 'dim', a.requestedAt ? accDate(a.requestedAt) : '—'), decided, accPrivCell(a, A), csCell(a));
  const act = el('td', 'acacts');
  const mkBtn = (t, fn, cls, r1, why) => { const b = stBtn(t, (e) => { e.stopPropagation(); fn(); }, cls, r1); if (why) { b.disabled = true; b.classList.add('off'); b.title = why; } return b; };
  const lastAdm = a.role === 'admin' && (a.state === 'active' || a.managed) && accAdmins() <= 1;
  const frozen = mg ? helmTip : self ? 'ton propre compte : état et rôle modifiables par un autre administrateur seulement' : lastAdm ? 'Dernier administrateur : nomme d\'abord un autre admin' : '';
  const limBtn = () => { const fr = document.createDocumentFragment(); fr.append(mkBtn('Limites…', () => accLimits(a), '', 'accountSetLimits', a.id ? '' : 'identité GitHub pas encore résolue : limites non réglables'), csRightsBtn(a, mkBtn)); return fr; };
  if (a.state === 'pending' && !a.managed) act.append(mkBtn('Accepter…', () => accAccept(a), 'pri', 'accountDecide'), mkBtn('Refuser…', () => accReject(a), 'danger', 'accountDecide'));
  else if (a.managed) act.append(mkBtn('Rôle…', () => {}, '', '', frozen), limBtn(), mkBtn('Suspendre…', () => {}, '', '', frozen), mkBtn('Révoquer…', () => {}, '', '', frozen));
  else if (a.state === 'active') act.append(mkBtn('Rôle…', () => accRole(a), '', 'accountSetRole', frozen), limBtn(), mkBtn('Suspendre…', () => accStopFlow(a, 'suspend'), '', 'accountSetState', frozen), mkBtn('Révoquer…', () => accStopFlow(a, 'revoke'), 'danger', 'accountRevoke', frozen));
  else if (a.state === 'suspended') act.append(mkBtn('Réactiver', () => accReactivate(a), 'pri', 'accountSetState', self ? frozen : ''), limBtn(), mkBtn('Révoquer…', () => accStopFlow(a, 'revoke'), 'danger', 'accountRevoke', self ? frozen : ''));
  else if (a.state === 'rejected') act.append(mkBtn('Motif', () => accHistory(a), ''), mkBtn('Oublier le refus', () => accForget(a, 'Oublier le refus de'), 'danger', 'accountForget'));
  else if (a.state === 'revoked') act.append(mkBtn('Effacer la trace…', () => accForget(a, 'Effacer la trace de'), 'danger', 'accountForget'));
  if (a.message) { const m = el('button', 'btn sm', '💬'); m.title = a.message; m.onclick = (e) => { e.stopPropagation(); accHistory(a); }; act.appendChild(m); }
  tr.appendChild(act);
  return tr;
}

// #387 : « réseaux privés autorisés » par compte (admin seul : la page Comptes l'est). Valeur du compte = `allowPrivate` ; le global `allowPrivateGlobal` (users.allowPrivateNetworks)
// (`allowPrivateGlobal` de accountList) vaut pour tous (case cochée et grisée) ; effectif = global OU compte. Méthode R1 accountSetAllowPrivate {id, allow: true|null (null = suit le global)} ; jamais modifiable par l'utilisateur lui-même.
function accPrivState(a, A) {
  const glob = !!A.allowPrivateGlobal, own = a.allowPrivate === true; // allowPrivate absent = le compte suit le global (non coché)
  return { glob, own, checked: glob || own, editable: !!a.id && !glob && !(a.state === 'pending' || a.state === 'rejected' || a.state === 'revoked'), applies: a.managed || a.state === 'active' || a.state === 'suspended' };
}
function accPrivCell(a, A) {
  const td = el('td', 'acpriv'), v = accPrivState(a, A);
  if (!v.applies) { td.className += ' dim'; td.textContent = '—'; return td; }
  const cb = el('input'); cb.type = 'checkbox'; cb.checked = v.checked; cb.disabled = !v.editable;
  cb.setAttribute('aria-label', 'Réseaux privés autorisés pour ' + accName(a));
  cb.title = v.glob ? 'autorisé pour tous les comptes par le réglage global (users.allowPrivateNetworks)' : !a.id ? 'identité GitHub pas encore résolue : option non réglable' : v.own ? 'adresses privées admises pour ce compte' : 'adresses privées refusées (suit le réglage global, désactivé)';
  cb.onclick = (e) => e.stopPropagation();
  cb.onchange = async () => {
    const want = cb.checked; cb.disabled = true;
    try { await accDone(await accCall('accountSetAllowPrivate', { id: a.id, allow: want ? true : null }), accSt()); }
    catch (err) { cb.checked = !want; cb.disabled = false; flash('⚠ ' + (err && err.message ? err.message : 'refusé')); }
  };
  td.appendChild(cb); if (v.glob) td.appendChild(el('span', 'hint', ' global'));
  return td;
}
function accHistory(a) {
  accDialog('Historique — ' + accName(a), (c) => {
    if (a.id) c.body.appendChild(el('div', 'acid', a.id));
    if (a.message) { c.body.append(el('div', 'aclbl', 'Message du demandeur'), el('div', 'acmsg', a.message)); }
    if (a.reason) c.body.append(el('div', 'aclbl', 'Motif de la dernière décision'), el('div', 'acmsg', a.reason));
    const h = el('div', 'achist'); const hist = (a.history || []).slice().reverse();
    if (!hist.length) h.appendChild(el('div', 'dim', 'Aucune entrée d\'historique.'));
    const ACT = { request: 'demande d\'accès', accept: 'accepté', reject: 'refusé', role: 'rôle modifié', suspend: 'suspendu', reactivate: 'réactivé', revoke: 'révoqué', limits: 'limites modifiées' };
    for (const e of hist) { const d = el('div'); d.append(el('span', 'm', accDate(e.at, true) + ' '), document.createTextNode((e.by || '?') + ' — ' + (ACT[e.action] || e.action)), e.reason ? el('i', '', ' · « ' + e.reason + ' »') : document.createTextNode('')); h.appendChild(d); }
    c.body.appendChild(h);
  });
}

function accAccept(a) {
  accDialog('Accepter la demande de ' + accName(a), (c) => {
    const f = el('div', 'stform'); const D = accSt().defaults || {};
    accRow(f, 'Identité', el('div', '', (a.id || '?') + ' · demandé le ' + accDate(a.requestedAt, true)));
    if (a.message) accRow(f, 'Message', el('div', 'acmsg', a.message));
    const role = { v: 'user' }; const rr = el('div', 'acrad');
    for (const r of ['user', 'admin']) { const l = el('label'); const i = el('input'); i.type = 'radio'; i.name = 'acrole'; i.checked = r === 'user'; i.onchange = () => { role.v = r; }; l.append(i, document.createTextNode(' ' + r)); rr.appendChild(l); }
    accRow(f, 'Rôle', rr);
    const mp = accIn('', D.maxProjects != null ? String(D.maxProjects) : 'défaut'), mr = accIn('', D.maxRunning != null ? String(D.maxRunning) : 'défaut');
    accRow(f, 'Projets max', el('div', '', '')); f.lastChild.append(mp, el('span', 'hint', ' vide = défaut global (tous backends)'));
    accRow(f, 'En marche max', el('div', '')); f.lastChild.append(mr, el('span', 'hint', ' vide = défaut global'));
    f.append(el('span'), el('span', 'hint', 'Les limites s\'appliquent aussi au rôle admin.'));
    c.body.appendChild(f);
    c.ok('✓ Accepter', 'pri', async () => {
      const limits = {}; const p1 = accLim(mp, 'Projets max'), p2 = accLim(mr, 'En marche max');
      if (p1 != null) limits.maxProjects = p1; if (p2 != null) limits.maxRunning = p2;
      await accDone(await accCall('accountDecide', { id: a.id, decision: 'accept', role: role.v, limits }), accSt());
    });
  });
}
function accReject(a) {
  accDialog('Refuser la demande de ' + accName(a), (c) => {
    const f = el('div', 'stform'); const ta = el('textarea', 'stin'); ta.maxLength = 280; ta.rows = 3; ta.placeholder = 'affiché au demandeur ; refus mémorisé';
    accRow(f, 'Motif (facultatif)', ta); c.body.appendChild(f);
    c.ok('✗ Refuser', 'danger', async () => { await accDone(await accCall('accountDecide', { id: a.id, decision: 'reject', reason: ta.value.trim() }), accSt()); });
  });
}
function accRole(a) {
  accDialog('Rôle de ' + accName(a), (c) => {
    const f = el('div', 'stform'); const sel = el('select', 'stin w'); for (const r of ['user', 'admin']) { const o = el('option', '', r); o.value = r; sel.appendChild(o); } sel.value = a.role || 'user';
    accRow(f, 'Rôle', sel); c.body.appendChild(f);
    c.body.appendChild(el('div', 'acinfo', 'Effectif à la requête suivante du compte (capacités selon le rôle).'));
    c.ok('Enregistrer', 'pri', async () => { if (sel.value === a.role) return true; await accDone(await accCall('accountSetRole', { id: a.id, role: sel.value }), accSt()); });
  });
}
function accLimits(a) {
  accDialog('Limites de ' + accName(a), (c) => {
    const f = el('div', 'stform'); const D = accSt().defaults || {}, L = a.limits || {}, cu = L.custom || {}, u = a.usage || {};
    const mp = accIn(cu.maxProjects ? L.maxProjects : '', D.maxProjects != null ? String(D.maxProjects) : 'défaut'), mr = accIn(cu.maxRunning ? L.maxRunning : '', D.maxRunning != null ? String(D.maxRunning) : 'défaut');
    accRow(f, 'Projets max', el('div')); f.lastChild.append(mp, el('span', 'hint', (u.projects != null ? ' ' + u.projects + ' créé(s) · ' : ' ') + (cu.maxProjects ? 'valeur propre' : 'défaut global') + ' · vide = défaut'));
    accRow(f, 'En marche max', el('div')); f.lastChild.append(mr, el('span', 'hint', (u.running != null ? ' ' + u.running + ' en marche · ' : ' ') + (cu.maxRunning ? 'valeur propre' : 'défaut global') + ' · une limite abaissée n\'arrête rien, elle refuse les nouveaux'));
    c.body.appendChild(f);
    if (a.managed && a.managed !== 'local') c.body.appendChild(el('div', 'acinfo', 'Compte géré par Helm : seuls l\'état et le rôle sont figés par le chart ; les limites se modifient ici.'));
    c.ok('Enregistrer', 'pri', async () => { await accDone(await accCall('accountSetLimits', { id: a.id, maxProjects: accLim(mp, 'Projets max'), maxRunning: accLim(mr, 'En marche max') }), accSt()); });
  });
}
// suspension / révocation : l'état change d'abord, puis les projets en marche s'arrêtent (P2) ; résultat par projet affiché ensuite
function accStopFlow(a, kind) {
  const rev = kind === 'revoke', run = a.usage && a.usage.running != null ? a.usage.running : null;
  accDialog((rev ? 'Révoquer ' : 'Suspendre ') + accName(a) + ' ?', (c) => {
    c.body.appendChild(el('div', '', rev ? 'Accès coupé à la requête suivante (flux fermés, instance libérée) ; le compte passe à l\'état « révoqué », conservé dans le registre.' : 'Accès coupé à la requête suivante ; le compte passe à l\'état « suspendu » (réactivable).'));
    c.body.appendChild(el('div', 'acwarn', run === 0 ? 'Aucun projet en marche à arrêter.' : (run == null ? 'Les projets en marche de ce compte seront arrêtés (tous backends).' : run + ' projet(s) en marche seront arrêtés (tous backends) : le résultat par projet s\'affiche ensuite.')));
    c.body.appendChild(el('div', 'acinfo', 'Projets et données conservés' + (a.usage && a.usage.projects != null ? ' (' + a.usage.projects + ' projet(s))' : '') + '. Une réactivation ne redémarre aucun projet.'));
    const f = el('div', 'stform'); const ta = el('input', 'stin'); ta.type = 'text'; ta.maxLength = 280; ta.placeholder = 'journalisé' ;
    accRow(f, 'Motif (facultatif)', ta); c.body.appendChild(f);
    c.ok(rev ? 'Révoquer' : '⏸ Suspendre', rev ? 'danger' : 'pri', async () => {
      const reason = ta.value.trim();
      const r = rev ? await accCall('accountRevoke', { id: a.id, reason }) : await accCall('accountSetState', { id: a.id, state: 'suspended', reason });
      if (r.account == null) r.account = a;
      await accDone(r, accSt());
    });
  });
}
async function accReactivate(a) {
  try { await accDone(await accCall('accountSetState', { id: a.id, state: 'active' }), accSt()); }
  catch (e) { flash('⚠ ' + e.message); }
}
function accForget(a, verb) {
  accDialog(verb + ' ' + accName(a) + ' ?', (c) => {
    c.body.appendChild(el('div', '', a.state === 'rejected' ? 'Le refus est retiré du registre : le login redevient inconnu et peut refaire une demande d\'accès.' : 'Le compte révoqué est retiré du registre : le login redevient inconnu et peut refaire une demande d\'accès (la trace « révoqué » ne sert qu\'à empêcher une nouvelle demande).'));
    c.body.appendChild(el('div', 'acinfo', 'Ses projets et ses données restent conservés. Décision journalisée.'));
    c.ok(a.state === 'rejected' ? 'Oublier le refus' : 'Effacer la trace', 'danger', async () => { await accDone(await accCall('accountForget', { id: a.id }), accSt()); });
  });
}

// ── Jeton claude propre à un projet (#287, M4 A) : boîte « Connexion claude » de l'onglet Exécution ──────────────────────────────────────
// Contrat user-backends.md §8 / §11 : projectClaudeTokenStatus {path} -> {set, sha256, since, source: project|user|hub|none, unreadable?} ; projectClaudeTokenSet {path, token}
// -> {ok, since} | {ok:false, msg} ; projectClaudeTokenDelete {path}. Même composant que la boîte « Claude » de Mes paramètres (clFormCheck, champ masqué vidé
// dès l'envoi, œil grisé, jamais réaffiché). La valeur du jeton n'est jamais lue ni renvoyée ; texte seul (aucun innerHTML).
const PJCL_SRC = { project: ['ce projet', 't-green'], user: ['ton jeton (Mes paramètres)', 't-green'], hub: ['poste (identifiants du hub)', 't-green'], none: ['aucun', 't-orange'] };
function pjclView(st) {
  st = st || {};
  const src = PJCL_SRC[st.source] ? st.source : (st.set ? 'project' : 'none');
  const since = st.since ? new Date(st.since) : null, valid = !!since && !isNaN(since.getTime());
  return { noToken: !!st.noToken, src, label: st.noToken ? 'aucun (connexion /login)' : PJCL_SRC[src][0], tone: st.noToken ? 't-orange' : PJCL_SRC[src][1], set: !!st.set, unreadable: !!st.unreadable, sha: st.sha256 || '', since: valid ? since : null };
}
async function pjclLoad() {
  const C = ST.pjcl, path = C.path;
  try { C.st = await call('projectClaudeTokenStatus', { path }); C.err = ''; } catch (e) { C.err = e.message; }
  await pjclUser(C);
  C.loading = false;
  if (ST.pjcl === C && ST.page === 'pj-exe') stSafe('page', () => stRenderPage(true));
}
// source « ton jeton » : empreinte et date du jeton de l'utilisateur (claudeTokenStatus, jamais sa valeur) pour la ligne « Jeton utilisé » ; échec : ligne sans détail
async function pjclUser(C) {
  C.user = null;
  if (!C.st || C.st.source !== 'user') return;
  try { const u = await call('claudeTokenStatus'); if (u && u.set) C.user = { sha: u.sha256 || '', since: u.since ? new Date(u.since) : null }; } catch (e) { /* détail facultatif */ }
}
async function pjclAct(fn) {
  const C = ST.pjcl; if (!C || C.busy) return; C.busy = true; stRenderPage();
  try { await fn(C); } catch (e) { C.res = { err: e.message }; }
  C.busy = false;
  try { C.st = await call('projectClaudeTokenStatus', { path: C.path }); C.err = ''; } catch (e) { C.err = e.message; }
  await pjclUser(C);
  if (ST.pjcl === C) { stRenderPage(); stRenderFoot(); }
}
// ── Droits du jeton GitHub à sélectionner (hotfix v8.2.3) : même descriptif dans la saisie du jeton de l'utilisateur et dans celle d'un projet ─────────────────────────
const GH_TOKEN_URL = 'https://github.com/settings/personal-access-tokens/new';
function ghRightsHelp() {
  const d = el('div', 'hint ghrights');
  d.appendChild(el('b', '', 'Droits à sélectionner à la création du jeton'));
  const ul = el('ul', '');
  for (const t of [
    'Type : jeton « fine-grained » (recommandé) — Resource owner : le compte ou l\'organisation du dépôt ; Repository access : les dépôts concernés.',
    'Repository permissions — Read and write : Contents, Issues, Pull requests, Actions, Workflows (Workflows : nécessaire pour pousser .github/workflows/**).',
    'Repository permissions — Read-only : Metadata (obligatoire, ajouté automatiquement) ; Commit statuses (facultatif : gh pr checks).',
    'Jeton classique (« classic ») : cocher repo et workflow.',
    'Facultatif : read:org (classique) ou Members : Read (organisation), seulement si vos agents listent une organisation avec gh.',
  ]) ul.appendChild(el('li', '', t));
  d.appendChild(ul);
  const p = el('div', '');
  p.append('Créer le jeton : ');
  const a = el('a', '', GH_TOKEN_URL); a.href = GH_TOKEN_URL; a.target = '_blank'; a.rel = 'noopener noreferrer';
  p.appendChild(a);
  d.appendChild(p);
  return d;
}

// ── Jeton GitHub PROPRE à un projet (hotfix v8.2.3) : boîte de l'onglet Exécution, sur le modèle de « Connexion claude » (#287) ─────────────────────────────────────
// Contrat user-backends.md §8 / §11 : projectGithubTokenStatus {path} -> {set, sha256, login, expires, source: project|user|none, unreadable?} ; projectGithubTokenSet {path, token}
// -> {ok, login, expires} | {ok:false, msg} ; projectGithubTokenDelete {path}. Résolution : projet > jeton de l'utilisateur > aucun. La valeur n'est jamais lue ni renvoyée ; texte seul.
const PJGH_SRC = { project: ['ce projet', 't-green'], user: ['ton jeton (Mes paramètres)', 't-green'], none: ['aucun', 't-orange'] };
async function pjghLoad() {
  const C = ST.pjgh;
  try { C.st = await call('projectGithubTokenStatus', { path: C.path }); C.err = ''; } catch (e) { C.err = e.message; }
  C.loading = false;
  if (ST.pjgh === C && ST.page === 'pj-exe') stSafe('page', () => stRenderPage(true));
}
async function pjghAct(fn) {
  const C = ST.pjgh; if (!C || C.busy) return; C.busy = true; stRenderPage();
  try { await fn(C); } catch (e) { C.res = { err: e.message }; }
  C.busy = false;
  try { C.st = await call('projectGithubTokenStatus', { path: C.path }); C.err = ''; } catch (e) { C.err = e.message; }
  if (ST.pjgh === C) { stRenderPage(); stRenderFoot(); }
}
function pjGithubBox() {
  if (!ST.pjgh || ST.pjgh.path !== ST.project) { ST.pjgh = { path: ST.project, st: null, loading: true, busy: false, err: '', res: null }; pjghLoad(); }
  const C = ST.pjgh, body = el('div', 'ghuser');
  const pastille = el('span', 'pill', '◆ sessions du projet');
  pastille.title = 'appliqué aux sessions ouvertes de ce projet (propagation automatique) ; un claude déjà lancé le prend à sa relance.';
  const hd = el('span', ''); hd.append(pastille, el('span', 'dim', ' PAT GitHub · coffre'));
  const box = () => stBox('Jeton GitHub du projet', body, hd);
  if (C.loading) { body.appendChild(el('p', 'dim', 'Chargement…')); return box(); }
  if (!C.st) { body.appendChild(el('div', 'fe err', '✗ Jeton GitHub du projet : lecture impossible : ' + (C.err || 'erreur'))); return box(); }
  if (C.st.ok === false) { body.appendChild(el('div', 'fe err', '✗ Jeton GitHub du projet : ' + String(C.st.msg || 'lecture refusée'))); return box(); }
  const st = C.st, src = PJGH_SRC[st.source] ? st.source : (st.set ? 'project' : 'none');
  const onHost = !!st.host || String(C.path).startsWith('host/'); // projet de l'hôte : le jeton propre n'est pas appliqué (hotfix v8.2.3)
  if (onHost) body.appendChild(el('div', 'fe err pjgh-host', 'Sans effet pour un projet de l\'hôte : ses sessions ne reçoivent pas ce jeton (utilise un projet de conteneur, ou le jeton de Mes paramètres).'));
  const w = el('span', 'stfont secwrap');
  const i = el('input', 'stin'); i.id = 'pjf-github-token'; i.type = 'password'; i.autocomplete = 'off'; i.spellcheck = false;
  i.placeholder = st.set ? 'saisir pour remplacer' : 'colle un jeton GitHub propre à ce projet';
  const eye = el('button', 'eye'); eye.type = 'button'; eye.textContent = '👁'; eye.disabled = true; eye.title = 'révélation refusée : un jeton n\'est jamais réaffiché';
  const send = stBtn('Enregistrer le jeton', () => {
    const t = i.value.trim(); if (!t) return;
    i.value = ''; // vidé dès l'envoi, jamais réaffiché
    pjghAct(async (c) => {
      const r = await call('projectGithubTokenSet', { path: c.path, token: t });
      c.res = !r || r.ok === false ? { err: (r && r.msg) || 'jeton refusé : rien n\'a été enregistré' } : { ok: 'Jeton GitHub du projet enregistré (compte ' + (r.login || '?') + ') : pris à la prochaine ouverture, ou par les nouveaux panes des sessions ouvertes.' };
    });
  }, 'pri');
  send.disabled = !!C.busy;
  i.addEventListener('keydown', (e) => { if (e.key === 'Enter') send.click(); });
  w.append(el('span', 'ghfield'), i, send); w.firstChild.append(eye);
  const used = el('span', ''); used.append(el('span', PJGH_SRC[src][1], PJGH_SRC[src][0]));
  const hint = el('span', '');
  if (st.set) {
    hint.append('enregistré · empreinte SHA256 ' + (st.sha256 || '?') + ' · compte ', el('b', '', st.login || '?'), st.expires ? ' · expire le ' + String(st.expires).slice(0, 10) : ' · sans expiration connue', ' — jamais réaffiché : colle un nouveau jeton pour le remplacer · ');
    hint.appendChild(stBtn('Supprimer', () => pjghAct(async (c) => { const r = await call('projectGithubTokenDelete', { path: c.path }); c.res = r && r.ok === false ? { err: r.msg || 'suppression refusée' } : { ok: 'Jeton GitHub du projet supprimé (retour à ton jeton de Mes paramètres).' }; }), 'danger'));
  } else if (st.error) hint.textContent = 'état du jeton du projet inconnu : lecture du coffre en échec (voir ci-dessous).';
  else hint.textContent = 'aucun jeton propre : les sessions de ce projet utilisent ' + (src === 'user' ? 'ton jeton (Mes paramètres)' : 'aucun jeton GitHub') + '.';
  const f = stForm([['Jeton utilisé', used, 'ordre : ce projet › ton jeton (Mes paramètres) › aucun'], ['Jeton GitHub du projet', w, ''], ['', hint, ''], ['Droits du jeton', ghRightsHelp(), '']]);
  f.classList.add('ghform'); body.appendChild(f);
  if (st.unreadable) body.appendChild(el('div', 'fe err', '✗ jeton du projet illisible : ressaisis-le (repli sur ton jeton en attendant).'));
  if (C.res) body.appendChild(el('div', 'fe ' + (C.res.err ? 'err' : 'ok'), (C.res.err ? '✗ ' : '✓ ') + (C.res.err || C.res.ok)));
  if (C.err) body.appendChild(el('div', 'fe err', '✗ ' + C.err));
  body.appendChild(el('div', 'hint', 'Prioritaire sur ton jeton pour ce projet seulement ; supprimé avec le projet, déplacé avec lui ; stocké chiffré dans ton coffre.'));
  return box();
}

function pjClaudeBox() {
  if (!ST.pjcl || ST.pjcl.path !== ST.project) { ST.pjcl = { path: ST.project, st: null, loading: true, busy: false, err: '', res: null }; pjclLoad(); }
  const C = ST.pjcl, body = el('div', 'ghuser clbox');
  const pastille = el('span', 'pill', '◆ sessions claude'); // M4 A : la bulle dit quand le jeton est pris
  pastille.title = 'sessions claude : appliqué aux sessions ouvertes de ce projet (sa propagation est automatique) ; un claude déjà lancé le prend à sa relance (/exit puis claude, ou « Rafraîchir » la carte).';
  const hd = el('span', ''); hd.append(pastille, el('span', 'dim', ' claude setup-token · coffre'));
  const box = () => stBox('Connexion claude', body, hd);
  if (C.loading) { body.appendChild(el('p', 'dim', 'Chargement…')); return box(); }
  if (!C.st) { body.appendChild(el('div', 'fe err', '✗ Jeton claude du projet : lecture impossible : ' + (C.err || 'erreur'))); return box(); }
  if (C.st.ok === false) { body.appendChild(el('div', 'fe err', '✗ Jeton claude du projet : ' + String(C.st.msg || 'lecture refusée') + (C.st.code ? ' (' + C.st.code + ')' : ''))); return box(); } // refus nommé du serveur (projet introuvable, chemin invalide) : jamais présenté comme « aucun jeton »
  const v = pjclView(C.st);
  const w = el('span', 'stfont secwrap');
  const i = el('input', 'stin'); i.id = 'pjf-claude-token'; i.type = 'password'; i.autocomplete = 'off'; i.spellcheck = false;
  i.placeholder = v.set ? 'saisir pour remplacer' : 'colle un jeton propre à ce projet (claude setup-token)';
  const eye = el('button', 'eye'); eye.type = 'button'; eye.textContent = '👁'; eye.disabled = true; eye.title = 'révélation refusée : un jeton claude n\'est jamais réaffiché';
  const send = stBtn('Enregistrer le jeton', () => {
    const t = i.value.trim(); if (!t) return;
    i.value = ''; // vidé dès l'envoi, jamais réaffiché
    const bad = clFormCheck(t); // une clé API n'est jamais transmise ; le serveur reste l'autorité
    if (bad) { C.res = { err: bad }; stRenderPage(); return; }
    pjclAct(async (c) => {
      const r = await call('projectClaudeTokenSet', { path: c.path, token: t });
      c.res = !r || r.ok === false ? { err: (r && r.msg) || 'jeton refusé : rien n\'a été enregistré' } : { ok: 'Jeton claude du projet enregistré : pris à la prochaine ouverture, ou à la relance de claude dans les sessions ouvertes de ce projet.' };
    });
  }, 'pri');
  send.disabled = !!C.busy;
  i.addEventListener('keydown', (e) => { if (e.key === 'Enter') send.click(); });
  w.append(el('span', 'ghfield'), i, send); w.firstChild.append(eye);
  i.disabled = v.noToken; send.disabled = send.disabled || v.noToken;
  const used = el('span', ''); used.append(el('span', v.tone, v.label));
  if (v.src === 'project' && v.sha) used.append(' · empreinte ' + v.sha + (v.since ? ' · enregistré le ' + ghDay(v.since) : ''));
  else if (v.src === 'user' && C.user && C.user.sha) used.append(' · empreinte ' + C.user.sha + (C.user.since && !isNaN(C.user.since.getTime()) ? ' · collé le ' + ghDay(C.user.since) : ''));
  const hint = el('span', '');
  if (v.set) {
    hint.append('enregistré · empreinte SHA256 ' + (v.sha || '?') + (v.since ? ' · collé le ' + ghDay(v.since) + ' (' + clAgo(clMonthsSince(v.since)) + ')' : '') + ' · valable environ 1 an — jamais réaffiché : colle un nouveau jeton pour le remplacer · ');
    hint.appendChild(stBtn('Supprimer', () => pjclAct(async (c) => { const r = await call('projectClaudeTokenDelete', { path: c.path }); c.res = r && r.ok === false ? { err: r.msg || 'suppression refusée' } : { ok: 'Jeton claude du projet supprimé (retour à ton jeton de Mes paramètres).' }; }), 'danger'));
  } else if (C.st.error) hint.textContent = 'état du jeton du projet inconnu : lecture du coffre en échec (voir ci-dessous).';
  else hint.textContent = 'aucun jeton propre : les sessions de ce projet utilisent ' + (v.src === 'user' ? 'ton jeton (Mes paramètres)' : v.src === 'hub' ? 'les identifiants du poste (hub)' : 'aucun jeton : claude demandera /login') + '.';
  const nt = el('input'); nt.type = 'checkbox'; nt.id = 'pjf-claude-notoken'; nt.checked = v.noToken; nt.disabled = !!C.busy;
  nt.addEventListener('change', () => { const on = nt.checked; pjclAct(async (c) => { const r = await call('projectClaudeNoTokenSet', { path: c.path, on }); c.res = !r || r.ok === false ? { err: (r && r.msg) || 'réglage refusé' } : { ok: on ? 'Aucun jeton claude transmis à ce projet : relance claude (/exit puis claude) puis tape /login. Son jeton propre éventuel a été supprimé.' : 'Jeton claude de nouveau transmis à ce projet (à la relance de claude).' }; }); });
  const ntLab = el('label', ''); ntLab.append(nt, ' Ne pas transmettre de jeton à claude (forcer /login)');
  const f = stForm([['Jeton utilisé', used, 'ordre : ce projet › ton jeton (Mes paramètres) › poste (identifiants du hub) › aucun'], ['Jeton claude du projet', w, ''], ['', hint, ''], ['Connexion', ntLab, 'pour l\'extension Chrome, qui exige /login ; supprime le jeton propre du projet et lui retire aussi ton jeton'],
    ['', el('span', 'dim', 'Sur ton poste : claude setup-token, puis colle le jeton (sk-ant-oat01-…). Il vaut environ 1 an ; regénérer un jeton révoque le précédent. Prioritaire sur ton jeton pour ce projet seulement ; supprimé avec le projet, déplacé avec lui ; stocké chiffré dans ton coffre (#279).'), '']]);
  f.classList.add('ghform'); body.appendChild(f);
  if (C.st.error) body.appendChild(el('div', 'fe err', '✗ lecture du jeton du projet impossible : ' + String(C.st.error))); // texte du serveur, jamais une valeur
  if (v.unreadable) body.appendChild(el('div', 'fe err', '✗ jeton du projet illisible : ressaisis-le (repli sur ton jeton en attendant).'));
  if (C.res) body.appendChild(el('div', 'fe ' + (C.res.err ? 'err' : 'ok'), (C.res.err ? '✗ ' : '✓ ') + (C.res.err || C.res.ok)));
  if (C.err) body.appendChild(el('div', 'fe err', '✗ ' + C.err));
  body.appendChild(el('div', 'hint', 'Le jeton s\'enregistre par son bouton, tout de suite ; « Enregistrer » ne vaut que pour les autres champs.'));
  return box();
}

// ── Droits des conteneurs (#436, M1 B) : bandeau du défaut, colonne « Conteneurs », dialogues « Droits… » et « Modifier le défaut… » ────────────────────────────
// Contrat container-security.md §9-§10 : containerSecurityGet / SetDefault {profile, rev} / SetIdentity {id, profile|null, rev} (capacité `server`, R1). Texte seul (aucun innerHTML).
// Mode serveur : page Comptes ; mode poste : bandeau dans la page Plateforme. Le profil d'un compte S'AJOUTE au défaut (union, P3) ; application au prochain démarrage (P2) :
// aucune liste de projets en marche.
const CS_HINT = { SYS_ADMIN: 'mount, unshare (buildah)', SYS_CHROOT: 'isolation chroot (buildah RUN)', SETFCAP: 'couches avec capacités de fichier', MKNOD: 'nœuds de périphériques', FSETID: 'bits setuid/setgid (buildah RUN)', KILL: 'signaux entre uid (buildah RUN)', NET_BIND_SERVICE: 'ports < 1024 (buildah RUN)', SETPCAP: 'capacités des processus RUN (buildah)', NET_ADMIN: 'ip, iptables du conteneur', NET_RAW: 'ping, tcpdump' };
const CS_BASELINE_OK = new Set(['FSETID', 'KILL', 'MKNOD', 'NET_BIND_SERVICE', 'SETFCAP', 'SETPCAP', 'SYS_CHROOT']); // §2.3 : le reste exige « privileged »
const CS_BASE_CAPS = ['CHOWN', 'DAC_OVERRIDE', 'FOWNER', 'SETUID', 'SETGID'];
const CS_RISK = 'SYS_ADMIN et un seccomp ou un AppArmor désactivés affaiblissent fortement l\'isolation : avec sudo, une session peut monter des systèmes de fichiers, créer des espaces de noms et exploiter plus facilement une faille du noyau pour atteindre le nœud ou l\'hôte. À réserver aux comptes de confiance.';
const CS_RANK = { restricted: 0, baseline: 1, privileged: 2 };
const csSt = () => (ST.cs = ST.cs || { loaded: false, loading: false, err: '', d: null });
const csProf = (p) => ({ caps: Array.isArray(p && p.caps) ? p.caps.slice().sort() : [], seccomp: (p && p.seccomp) || 'RuntimeDefault', apparmor: (p && p.apparmor) || 'RuntimeDefault' });
const csSame = (a, b) => { a = csProf(a); b = csProf(b); return a.seccomp === b.seccomp && a.apparmor === b.apparmor && a.caps.join() === b.caps.join(); };
const csUnion = (a, b) => { a = csProf(a); b = csProf(b); return { caps: [...new Set([...a.caps, ...b.caps])].sort(), seccomp: a.seccomp === 'Unconfined' || b.seccomp === 'Unconfined' ? 'Unconfined' : 'RuntimeDefault', apparmor: a.apparmor === 'Unconfined' || b.apparmor === 'Unconfined' ? 'Unconfined' : 'RuntimeDefault' }; };
const csEmpty = (p) => { p = csProf(p); return !p.caps.length && p.seccomp === 'RuntimeDefault' && p.apparmor === 'RuntimeDefault'; };
const csPsaOf = (p) => { p = csProf(p); return p.caps.every((c) => CS_BASELINE_OK.has(c)) && p.seccomp === 'RuntimeDefault' && p.apparmor === 'RuntimeDefault' ? 'baseline' : 'privileged'; };
// vrai si `after` accorde un droit que `before` n'accordait pas (confirmation demandée)
function csAdds(before, after) {
  const b = csProf(before), a = csProf(after);
  return a.caps.some((c) => !b.caps.includes(c)) || (a.seccomp === 'Unconfined' && b.seccomp !== 'Unconfined') || (a.apparmor === 'Unconfined' && b.apparmor !== 'Unconfined');
}
function csPresetOf(p) { const d = csSt().d; const m = d && (d.presets || []).find((x) => csSame(x.profile, p)); return m || null; }
function csLabel(p) { const m = csPresetOf(p); return m ? m.label : 'Personnalisé'; }
function csDetail(p, none) {
  p = csProf(p); const t = [];
  t.push(p.caps.length ? p.caps.join(', ') : (none || 'aucune capacité en plus'));
  t.push('seccomp ' + p.seccomp); t.push('AppArmor/SELinux ' + (p.apparmor === 'Unconfined' ? 'désactivé' : 'par défaut'));
  return t.join(' · ');
}
function csPsaTag(level) { return el('span', 'cspsa ' + (level === 'privileged' ? 'p' : 'b'), level === 'privileged' ? 'PSA privileged' : 'PSA baseline'); }
const csErr = (e) => String((e && e.message) || e || 'refusé');
async function csLoad(force) {
  const S = csSt(); if (S.loading || (S.loaded && !force) || !ST.on || !stAdmin()) return;
  S.loading = true;
  try {
    const r = await transport.call('containerSecurityGet', {});
    if (!r || r.ok === false) { S.err = (r && (r.msg || r.error)) || 'lecture impossible'; S.d = null; } else { S.d = r; S.err = r.error || ''; }
  } catch (e) { S.err = csErr(e); S.d = null; }
  S.loading = false; S.loaded = true;
  if (!ST.on) return;
  if (ST.page === 'comptes' || ST.page === 'plateforme') stSafe('page', () => stRenderPage(true));
}
// écriture : conflit de révision → relecture et message ; autre refus → message de la boîte
async function csCall(method, args) {
  const S = csSt(); const r = await transport.call(method, Object.assign({ rev: S.d ? S.d.rev : 0 }, args));
  if (!r || r.ok === false) {
    if (r && r.code === 'conflict') { await csLoad(true); throw new Error('réglage modifié entre-temps par un autre administrateur : les droits ont été relus, recommence'); }
    throw new Error((r && (r.msg || ACC_ERR[r.code])) || 'refusé');
  }
  await csLoad(true); if (typeof accRefresh === 'function' && accProxy()) accRefresh(true);
  return r;
}
// namespaces k8s dont la PSA lue refuse le niveau requis
function csNsRefusing(level) { const d = csSt().d; return ((d && d.namespaces) || []).filter((n) => n.readable && CS_RANK[n.enforce] != null && CS_RANK[n.enforce] < CS_RANK[level]); }
function csNsLines(level, who) {
  const d = csSt().d, out = []; for (const n of (d && d.namespaces) || []) {
    const l = el('div', 'hint'); l.append('Namespace ', el('span', 'm', n.namespace), ' ' + (n.backend ? '(' + n.backend + ') ' : ''));
    if (!n.readable || !n.enforce) l.append(n.readable ? 'sans PSA imposée' : 'PSA non lisible');
    else { l.appendChild(csPsaTag(n.enforce === 'privileged' ? 'privileged' : 'baseline')); if (n.enforce === 'restricted') l.append(' restricted'); if (level) l.append(CS_RANK[n.enforce] >= CS_RANK[level] ? ' ✓ admet ce profil' : ' ⚠ refusera ' + (who || 'ce profil')); }
    out.push(l);
  }
  return out;
}
const csPrivAccounts = () => { const d = csSt().d; return ((d && d.overrides) || []).filter((o) => o.psa === 'privileged').map((o) => o.login || o.id); };

// bandeau du défaut (page Comptes en mode serveur, page Plateforme en mode poste)
function csBox() {
  const S = csSt(), poste = !accProxy();
  if (!S.loaded && !S.loading) csLoad();
  const title = poste ? 'Droits des conteneurs des projets' : 'Droits des conteneurs — défaut pour tous les comptes';
  const body = el('div'); const d = S.d;
  if (!d) { body.appendChild(el(S.err ? 'div' : 'p', S.err ? 't-red' : 'dim', S.err ? '⚠ ' + S.err : 'Chargement…')); return stBox(title, body, S.err ? stBtn('Réessayer', () => { S.err = ''; csLoad(true); stRenderPage(true); }) : el('span')); }
  const pr = el('span', 'cspr', csLabel(d.default)); const psa = csPsaTag(d.defaultPSA || csPsaOf(d.default));
  const btn = stBtn(poste ? 'Modifier…' : 'Modifier le défaut…', () => csEditDefault(), 'pri', 'containerSecuritySetDefault');
  const head = el('span', 'csh'); head.append(pr, psa, btn);
  const p = csProf(d.default);
  const t = el('div', 'hint'); t.append('Base (' + CS_BASE_CAPS.join(', ') + ' — toujours présentes)' + (p.caps.length ? ' + ' : ''), p.caps.length ? el('b', 'm', p.caps.join(', ')) : '', ' · seccomp ' + p.seccomp + ' · AppArmor/SELinux ' + (p.apparmor === 'Unconfined' ? 'désactivé' : 'par défaut') + '. ' + (poste ? 'Mode poste : une seule identité, pas de réglage par compte. ' : 'Acquis par tous les comptes ; le réglage d\'un compte ne peut qu\'y ajouter des droits. ') + 'Un changement s\'applique au prochain démarrage de chaque conteneur.');
  body.appendChild(t);
  if (S.err) body.appendChild(el('div', 't-orange', '⚠ ' + S.err));
  const ns = csNsLines(d.defaultPSA, 'ce défaut'); ns.forEach((l) => body.appendChild(l));
  if (!poste && d.defaultPSA === 'baseline') { const refuse = csNsRefusing('privileged').length ? csPrivAccounts() : []; if (refuse.length) body.appendChild(el('div', 'hint t-orange', '⚠ un namespace baseline refusera les comptes en privileged (' + refuse.join(', ') + ')')); }
  return stBox(title, body, head);
}
// cellule « Conteneurs » du tableau des comptes
function csCell(a) {
  const td = el('td', 'cscell'), d = csSt().d;
  const live = a.managed || a.state === 'active' || a.state === 'suspended';
  if (!live) { td.className += ' dim'; td.textContent = '—'; return td; }
  if (!d) { td.className += ' dim'; td.textContent = csSt().err ? '?' : '…'; return td; }
  const o = (d.overrides || []).find((x) => x.id === a.id);
  const own = o && !csEmpty(o.profile) ? csProf(o.profile) : null;
  td.appendChild(el('span', 'cspr df', 'défaut'));
  if (own) {
    td.append(' + ', el('span', 'm', own.caps.join(', ')));
    const x = []; if (own.seccomp === 'Unconfined') x.push('seccomp'); if (own.apparmor === 'Unconfined') x.push('AppArmor'); if (x.length) td.append((own.caps.length ? ', ' : '') + x.join(' et ') + ' désactivé' + (x.length > 1 ? 's' : ''));
    const eff = csUnion(d.default, own), pm = csPresetOf(eff);
    const l = el('div'); if (pm) l.append(el('span', 'cspr bd', '= ' + pm.label), ' '); l.appendChild(csPsaTag(o.psa || csPsaOf(eff))); td.appendChild(l);
  } else td.append(' ', csPsaTag(d.defaultPSA || csPsaOf(d.default)));
  return td;
}
function csRightsBtn(a, mkBtn) {
  const why = !a.id ? 'identité GitHub pas encore résolue : droits non réglables' : '';
  const b = mkBtn('Droits…', () => csEditIdentity(a), '', 'containerSecuritySetIdentity', why);
  if (a.managed && !why) b.title = 'Les droits des conteneurs restent réglables ici, même pour un compte géré par Helm';
  return b;
}

// éditeur commun. acq = profil déjà acquis (défaut, pour un compte ; null pour le défaut lui-même) ; init = profil à éditer ; save(profile) enregistre
function csEditor(o) {
  const d = csSt().d; if (!d) { flash('⚠ droits des conteneurs non chargés'); return; }
  const acq = o.acq ? csProf(o.acq) : null, sel = csProf(o.init);
  const allowed = (d.allowed && d.allowed.caps) || Object.keys(CS_HINT);
  let ctl;
  accDialog(o.title, (c) => {
    ctl = c; c.body.style.width = 'min(640px, 94vw)';
    if (acq) c.body.appendChild(el('div', 'acinfo', 'Acquis par le défaut : ' + csDetail(acq, 'aucune capacité en plus') + '. Cochez ce que ce compte reçoit en plus du défaut ; on ne peut pas lui en retirer (modifier le défaut pour cela).'));
    const f = el('div', 'stform'), chips = el('div', 'acchips'), caps = el('div', 'cscaps'), eff = el('div', 'cseff'), warn = el('div', 'acwarn'), radS = el('div', 'acrad'), radA = el('div', 'acrad');
    const effOf = () => (acq ? csUnion(acq, sel) : csProf(sel));
    const redraw = () => {
      chips.textContent = '';
      const opts = [[acq ? 'Défaut seul' : 'Base (comportement actuel)', () => { sel.caps = []; sel.seccomp = 'RuntimeDefault'; sel.apparmor = 'RuntimeDefault'; }, acq ? csEmpty(sel) : csSame(sel, { caps: [] })]];
      for (const pm of (d.presets || []).filter((x) => x.id !== 'base')) opts.push([pm.label, () => { const pp = csProf(pm.profile); sel.caps = pp.caps.filter((x) => !acq || !acq.caps.includes(x)); sel.seccomp = pp.seccomp; sel.apparmor = pp.apparmor; }, csSame(acq ? csUnion(acq, sel) : sel, pm.profile)]);
      const known = opts.some((x) => x[2]);
      for (const [t, fn, on] of opts) { const ch = el('span', 'chip' + (on ? ' on' : ''), t); ch.onclick = () => { fn(); redraw(); }; chips.appendChild(ch); }
      chips.appendChild(el('span', 'chip' + (known ? '' : ' on'), 'Personnalisé'));
      caps.textContent = '';
      for (const cap of allowed) {
        const inAcq = !!acq && acq.caps.includes(cap), l = el('label', 'cscap' + (inAcq ? ' acq' : '')), i = el('input'); i.type = 'checkbox'; i.checked = inAcq || sel.caps.includes(cap); i.disabled = inAcq;
        i.onchange = () => { sel.caps = i.checked ? [...new Set([...sel.caps, cap])].sort() : sel.caps.filter((x) => x !== cap); redraw(); };
        const s = el('span'); s.append(cap, ' ');
        if (!CS_BASELINE_OK.has(cap)) s.appendChild(csPsaTag('privileged'));
        if (inAcq) s.appendChild(el('span', 'acqt', ' acquis par le défaut')); else if (CS_HINT[cap]) s.appendChild(el('small', '', CS_HINT[cap]));
        l.append(i, s); caps.appendChild(l);
      }
      const radios = (box, key, name, dflt, off) => {
        box.textContent = '';
        const locked = !!acq && acq[key] === 'Unconfined';
        for (const [v, t] of [['RuntimeDefault', acq ? 'comme le défaut (' + dflt + ')' : dflt], ['Unconfined', off]]) {
          const l = el('label'), i = el('input'); i.type = 'radio'; i.name = name; i.checked = locked ? v === 'Unconfined' : sel[key] === v; i.disabled = locked;
          i.onchange = () => { sel[key] = v; redraw(); }; l.append(i, ' ' + t + ' ');
          if (v === 'Unconfined') l.appendChild(locked ? el('span', 'acqt', 'acquis par le défaut') : csPsaTag('privileged'));
          box.appendChild(l);
        }
      };
      radios(radS, 'seccomp', 'csseccomp', 'RuntimeDefault', 'Unconfined');
      radios(radA, 'apparmor', 'csapparmor', 'par défaut', 'désactivé');
      const e = effOf(), lvl = csPsaOf(e);
      eff.textContent = ''; eff.append(el('b', '', acq ? 'Droits effectifs (défaut + ce compte) : ' : 'Profil enregistré : '), el('span', 'm', csDetail(e, 'aucune capacité en plus')), ' = ', el('span', 'cspr bd', csLabel(e)), ' · PSA requise ', csPsaTag(lvl));
      const risky = csAdds({ caps: [] }, e);
      warn.textContent = ''; warn.classList.toggle('hidden', !risky);
      if (risky) { warn.append('⚠ ' + CS_RISK + (acq ? '' : ' Ce défaut s\'applique à tous les comptes.')); const r = csNsRefusing(lvl); for (const n of r) warn.append(' Namespace ' + n.namespace + ' (' + n.enforce + ') : refusera ces conteneurs.'); }
    };
    f.append(el('label', '', 'Préréglage'), chips, el('label', '', acq ? 'Capacités en plus du défaut' : 'Capacités ajoutées'), caps, el('label', '', acq ? 'Seccomp en plus du défaut' : 'Seccomp'), radS, el('label', '', acq ? 'AppArmor / SELinux en plus du défaut' : 'AppArmor / SELinux'), radA);
    c.body.append(f, eff, warn); redraw();
    if (o.follow) { const fb = el('button', 'btn', 'Suivre le défaut (retirer les droits en plus)'); fb.onclick = async () => { if (ctl.busy) return; ctl.busy = true; try { await o.follow(); accDialogClose(); } catch (e) { ctl.err.textContent = '✗ ' + csErr(e); ctl.err.classList.remove('hidden'); } ctl.busy = false; }; if (!o.canFollow) { fb.disabled = true; fb.title = 'aucun droit en plus à retirer'; } ctl.end.appendChild(fb); ctl.end.appendChild(el('span', 'sp')); }
    c.ok('Enregistrer…', 'pri', async () => {
      const after = { caps: sel.caps.filter((x) => !acq || !acq.caps.includes(x)), seccomp: sel.seccomp, apparmor: sel.apparmor };
      if (o.noop && o.noop(after)) return true;
      const before = o.before, aft = effOf();
      if (!csAdds(before, aft)) { await o.save(after); return true; }
      csConfirm({ title: o.confirmTitle, before, after: aft, who: o.who, level: csPsaOf(aft), save: () => o.save(after), back: () => csEditor(Object.assign({}, o, { init: after })) });
      return false;
    });
  });
}
// confirmation d'un profil qui ajoute des droits : avant → après, comptes concernés, PSA ; AUCUNE liste de projets en marche (P2)
function csConfirm(o) {
  accDialog(o.title, (c) => {
    const f = el('div', 'stform');
    accRow(f, 'Avant', el('div', 'm', csLabel(o.before) + ' — ' + csDetail(o.before, 'base seule')));
    accRow(f, 'Après', el('div', 'm', csLabel(o.after) + ' — ' + csDetail(o.after, 'base seule')));
    accRow(f, 'Comptes concernés', el('div', '', o.who));
    c.body.appendChild(f);
    const ref = csNsRefusing(o.level), w = el('div', 'acwarn');
    w.append('⚠ Ajoute des droits : ' + CS_RISK + ' PSA requise ', csPsaTag(o.level), '.');
    for (const n of ref) w.append(' Le namespace ' + n.namespace + ' (' + n.enforce + ') refusera ces conteneurs.');
    c.body.appendChild(w);
    c.body.appendChild(el('div', 'acinfo', 'S\'applique au prochain démarrage de chaque conteneur concerné ; les conteneurs en marche ne sont pas modifiés.'));
    c.cancel.onclick = () => { accDialogClose(); o.back(); };
    c.ok('Enregistrer', 'pri', async () => { await o.save(); });
  });
}
function csEditDefault() {
  const d = csSt().d; if (!d) return; const poste = !accProxy(), n = accSt().list.length;
  csEditor({ title: poste ? 'Droits des conteneurs des projets' : 'Droits des conteneurs — défaut pour tous les comptes', acq: null, init: d.default, before: d.default,
    who: poste ? 'ce poste (une seule identité)' : 'tous' + (n ? ' (' + n + ')' : '') + ' ; les droits ajoutés à un compte s\'y ajoutent toujours', confirmTitle: 'Enregistrer le défaut des conteneurs ?',
    noop: (p) => csSame(p, d.default), save: (p) => csCall('containerSecuritySetDefault', { profile: p }) });
}
function csEditIdentity(a) {
  const d = csSt().d; if (!d) { flash('⚠ droits des conteneurs non chargés'); return; }
  const o = (d.overrides || []).find((x) => x.id === a.id), own = o ? csProf(o.profile) : csProf(null), cur = csUnion(d.default, own);
  csEditor({ title: 'Droits des conteneurs de ' + accName(a), acq: d.default, init: own, before: cur, who: accName(a) + ' (son profil s\'ajoute au défaut)', confirmTitle: 'Enregistrer les droits de ' + accName(a) + ' ?',
    noop: (p) => csEmpty(p) === csEmpty(own) && csSame(p, own), canFollow: !!o && !csEmpty(own),
    follow: () => csCall('containerSecuritySetIdentity', { id: a.id, profile: null }),
    save: (p) => csCall('containerSecuritySetIdentity', { id: a.id, profile: csEmpty(p) ? null : p }) });
}
// Page du projet › Exécution (§8) : ligne statique, jamais modifiable
function csProjectRow(cs) {
  if (!cs) return null;
  const lab = cs.preset === 'base' ? 'Base (comportement actuel)' : cs.preset === 'buildah' ? 'Construction d\'images (buildah)' : 'Personnalisé';
  const v = el('span', 'cspjv', lab); v.title = csDetail(cs, 'base seule') + (cs.psa ? ' · PSA ' + cs.psa : '');
  return ['Droits du conteneur', v, 'fixés par l\'administrateur, appliqués au démarrage du projet'];
}
