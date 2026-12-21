// #436 : interface des droits des conteneurs (contracts/container-security.md §8-§10), settings.js RÉEL sous node.
// Usage : node cs436_ui.js settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._id = ''; this._tc = ''; this.disabled = false; this.checked = false; this.value = ''; this.style = {}; this.dataset = {}; this.type = ''; this.title = ''; this.name = '';
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove: () => {}, toggle: () => {}, contains: (c) => this.className.split(' ').includes(c) }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  appendChild(x) { this.append(x); return x; }
  get firstChild() { return this.children[0]; } get lastChild() { return this.children[this.children.length - 1]; }
  addEventListener() {} contains() { return false; } focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; } setAttribute() {}
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const find = (n, f) => { const o = []; walk(n, (x) => { if (f(x)) o.push(x); }); return o; };
const calls = []; let reply = {};
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [], getElementById: () => null }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; }, $: () => new N('x'),
  r1Gate: (b, m) => { b.r1 = m; return b; }, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, isWebClient: () => true, canReveal: () => false,
  whoSpace: { administration: true }, adminCaps: () => true, whoUser: { login: 'boss' }, whoAccess: { mode: 'proxy' },
  transport: { call: async (m, a) => { calls.push([m, a]); return reply[m] === undefined ? {} : (typeof reply[m] === 'function' ? reply[m](a) : reply[m]); } },
};
vm.createContext(ctx);
const src = fs.readFileSync(process.argv[2], 'utf8');
vm.runInContext(src + '\nglobalThis.__t = { ST, csBox: typeof csBox === "function" ? csBox : null, csCell: typeof csCell === "function" ? csCell : null, csProjectRow: typeof csProjectRow === "function" ? csProjectRow : null, csEditDefault: typeof csEditDefault === "function" ? csEditDefault : null, csEditIdentity: typeof csEditIdentity === "function" ? csEditIdentity : null, csLoad: typeof csLoad === "function" ? csLoad : null, csRightsBtn: typeof csRightsBtn === "function" ? csRightsBtn : null };', ctx);
const T = ctx.__t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const buildah = { caps: ['FSETID', 'KILL', 'MKNOD', 'NET_BIND_SERVICE', 'SETFCAP', 'SETPCAP', 'SYS_ADMIN', 'SYS_CHROOT'], seccomp: 'Unconfined', apparmor: 'Unconfined' };
const base = { caps: [], seccomp: 'RuntimeDefault', apparmor: 'RuntimeDefault' };
const ALL = ['FSETID', 'KILL', 'MKNOD', 'NET_ADMIN', 'NET_BIND_SERVICE', 'NET_RAW', 'SETFCAP', 'SETPCAP', 'SYS_ADMIN', 'SYS_CHROOT'];
const model = (over) => Object.assign({ ok: true, mode: 'server', rev: 3, allowed: { caps: ALL, seccomp: ['RuntimeDefault', 'Unconfined'], apparmor: ['RuntimeDefault', 'Unconfined'] }, base: { caps: ['CHOWN', 'DAC_OVERRIDE', 'FOWNER', 'SETUID', 'SETGID'] },
  presets: [{ id: 'base', label: 'Base (comportement actuel)', profile: base, psa: 'baseline' }, { id: 'buildah', label: 'Construction d\'images (buildah)', profile: buildah, psa: 'privileged' }],
  default: base, defaultPSA: 'baseline', overrides: [] }, over || {});
const setModel = (m) => { T.ST.cs = { loaded: true, loading: false, err: '', d: m }; };
for (const f of ['csBox', 'csCell', 'csProjectRow', 'csEditDefault', 'csEditIdentity']) check('fonction ' + f + ' présente', () => assert.ok(T[f], f + ' absente de settings.js'));

// ── colonne « Conteneurs » ──
if (T.csCell) {
  const acc = (o) => Object.assign({ id: 'github-1111', login: 'alice', state: 'active', role: 'user' }, o || {});
  check('sans surcharge : « défaut » et la PSA du défaut', () => { setModel(model()); const t = T.csCell(acc()).text(); assert.ok(/défaut/.test(t) && /baseline/.test(t) && !/\+/.test(t), t); });
  check('surcharge : « défaut + <droits> » et PSA effective', () => {
    setModel(model({ overrides: [{ id: 'github-1111', login: 'alice', profile: { caps: ['SYS_ADMIN'], seccomp: 'Unconfined', apparmor: 'RuntimeDefault' }, effective: { caps: ['SYS_ADMIN'], seccomp: 'Unconfined', apparmor: 'RuntimeDefault' }, psa: 'privileged' }] }));
    const t = T.csCell(acc()).text(); assert.ok(/défaut/.test(t) && /\+/.test(t) && /SYS_ADMIN/.test(t) && /seccomp/.test(t) && /privileged/.test(t), t);
  });
  check('surcharge vide ≡ « défaut »', () => { setModel(model({ overrides: [{ id: 'github-1111', profile: base, effective: base, psa: 'baseline' }] })); assert.ok(!/\+/.test(T.csCell(acc()).text())); });
  check('compte Helm : colonne renseignée comme les autres', () => { setModel(model()); assert.ok(/défaut/.test(T.csCell(acc({ id: 'github-2222', login: 'bob', managed: 'helm' })).text())); });
  check('compte en attente ou rejeté : pas de droits', () => { setModel(model()); assert.ok(!/défaut/.test(T.csCell(acc({ state: 'pending' })).text())); });
}
// ── bandeau du défaut ──
if (T.csBox) {
  check('mode serveur : bandeau « défaut pour tous les comptes », PSA, bouton réservé aux admins (méthode R1)', () => {
    ctx.whoAccess = { mode: 'proxy' }; setModel(model()); const b = T.csBox(); const t = b.text();
    assert.ok(/défaut pour tous les comptes/.test(t) && /baseline/.test(t) && /Base/.test(t), t);
    const btn = find(b, (n) => n.tag === 'button' && /Modifier le défaut/.test(n.text()))[0]; assert.ok(btn, 'bouton « Modifier le défaut… »'); assert.strictEqual(btn.r1, 'containerSecuritySetDefault');
  });
  check('mode poste : bandeau dans Plateforme, pas de surcharge ni de colonne', () => {
    ctx.whoAccess = { mode: 'desktop' }; setModel(model({ mode: 'poste' })); const t = T.csBox().text(); assert.ok(/Droits des conteneurs/.test(t) && !/tous les comptes/.test(t), t); ctx.whoAccess = { mode: 'proxy' };
  });
  check('namespaces lus : PSA affichée et avertissement du défaut', () => {
    setModel(model({ default: buildah, defaultPSA: 'privileged', namespaces: [{ backend: 'k', namespace: 'claude-qualif', enforce: 'baseline', readable: true }] }));
    const t = T.csBox().text(); assert.ok(/claude-qualif/.test(t) && /refusera/.test(t), t);
  });
  check('fichier illisible : erreur visible dans le bandeau', () => { setModel(model({ error: 'fichier illisible : version inconnue' })); T.ST.cs.err = 'fichier illisible : version inconnue'; assert.ok(/illisible/.test(T.csBox().text())); });
}
// ── ligne statique de la page du projet ──
if (T.csProjectRow) {
  check('ligne Exécution : libellé du profil, « fixés par l\'administrateur », aucun contrôle ni « à appliquer »', () => {
    const r = T.csProjectRow({ preset: 'buildah', caps: buildah.caps, seccomp: 'Unconfined', apparmor: 'Unconfined', psa: 'privileged' });
    assert.ok(Array.isArray(r) && /Droits du conteneur/.test(r[0]), JSON.stringify(r && r[0]));
    const t = (r[1].text ? r[1].text() : String(r[1])) + ' ' + r[2]; assert.ok(/buildah/i.test(t) && /administrateur/.test(t) && /démarrage/.test(t), t); assert.ok(!/à appliquer|appliqu[ée] au prochain|redémarr/i.test(t.replace(/appliqués au démarrage/, '')), t);
    assert.ok(!(r[1].tag === 'input' || r[1].tag === 'button'));
  });
  check('absent : aucune ligne (projet hôte)', () => assert.strictEqual(T.csProjectRow(undefined), null));
  check('profil de base libellé « Base »', () => assert.ok(/Base/.test(String(T.csProjectRow({ preset: 'base', caps: [], seccomp: 'RuntimeDefault', apparmor: 'RuntimeDefault', psa: 'baseline' })[1].text()))));
}
// ── éditeurs (accDialog simulé) ──
let dlg = null;
ctx.accDialog = (title, build) => { const c = { body: new N('div'), end: new N('div'), cancel: new N('button'), err: new N('div'), saves: [], ok(label, cls, fn) { this.saves.push([label, fn]); } }; build(c); dlg = { title, c }; };
ctx.accDialogClose = () => { dlg = null; }; ctx.accRow = (f, l, v) => { f.append(l, v); }; ctx.accRefresh = () => {}; ctx.stRenderPage = () => {}; ctx.stSafe = (n, f) => f(); ctx.accSt = () => ({ list: [{}, {}] });
const checkboxes = () => find(dlg.c.body, (n) => n.tag === 'input' && n.type === 'checkbox');
const radios = () => find(dlg.c.body, (n) => n.tag === 'input' && n.type === 'radio');
(async () => {
  if (T.csEditDefault) {
    ST_ = T.ST;
    setModel(model()); T.csEditDefault();
    check('défaut : 10 cases (liste blanche), aucune désactivée, titre du défaut', () => { assert.ok(dlg && /défaut pour tous/.test(dlg.title)); const cb = checkboxes(); assert.strictEqual(cb.length, 10); assert.ok(cb.every((c) => !c.disabled)); });
    check('défaut : préréglages base / buildah proposés', () => { const t = dlg.c.body.text(); assert.ok(/Base/.test(t) && /buildah/.test(t), t); });
    check('texte de risque + « s\'applique à tous les comptes » dès que le profil dépasse la base', () => {
      setModel(model({ default: buildah, defaultPSA: 'privileged' })); T.csEditDefault(); const t = dlg.c.body.text(); assert.ok(/affaiblissent fortement l'isolation/.test(t) && /tous les comptes/.test(t) && /privileged/.test(t), t);
    });
    check('profil à la base : pas de texte de risque', () => { setModel(model()); T.csEditDefault(); assert.ok(!/affaiblissent fortement/.test(dlg.c.body.text())); });
    check('confirmation : avant → après, comptes concernés, « prochain démarrage », AUCUNE liste de projets en marche', async () => {});
    {
      setModel(model({ default: base })); T.csEditDefault();
      const cb = checkboxes().find((c) => /SYS_CHROOT/.test((c.parentNode && c.parentNode.text && c.parentNode.text()) || ''));
      // le test déclenche l'enregistrement d'un profil qui ajoute des droits via le dernier bouton OK
      const chips = find(dlg.c.body, (n) => n.tag === 'span' && /buildah/.test(n.text()) && /chip/.test(n.className)); if (chips[0] && chips[0].onclick) chips[0].onclick();
      const [, fn] = dlg.c.saves[dlg.c.saves.length - 1]; const r = await fn();
      check('enregistrer un profil qui ajoute des droits ouvre la confirmation (sans appel avant confirmation)', () => { assert.strictEqual(r, false); assert.ok(!calls.some((c) => c[0] === 'containerSecuritySetDefault'), 'écriture avant confirmation'); assert.ok(dlg && /Enregistrer le défaut/.test(dlg.title)); });
      check('confirmation : contenu', () => { const t = dlg.c.body.text(); assert.ok(/Avant/.test(t) && /Après/.test(t) && /Comptes concernés/.test(t) && /prochain démarrage/.test(t), t); assert.ok(!/projets en marche\s*:|en marche\s*\(/i.test(t.replace('les conteneurs en marche ne sont pas modifiés', '')), 'liste de projets en marche (P2)'); });
      calls.length = 0; reply.containerSecuritySetDefault = { ok: true, rev: 4, default: buildah, defaultPSA: 'privileged' }; reply.containerSecurityGet = model({ rev: 4, default: buildah, defaultPSA: 'privileged' });
      await dlg.c.saves[dlg.c.saves.length - 1][1]();
      check('après confirmation : containerSecuritySetDefault {profile, rev} envoyé', () => { const s = calls.find((c) => c[0] === 'containerSecuritySetDefault'); assert.ok(s, 'appel absent'); assert.strictEqual(s[1].rev, 3); assert.deepStrictEqual([...s[1].profile.caps].sort(), buildah.caps); assert.strictEqual(s[1].profile.seccomp, 'Unconfined'); assert.strictEqual(s[1].profile.apparmor, 'Unconfined'); });
    }
  }
  if (T.csEditIdentity) {
    const alice = { id: 'github-1111', login: 'alice', state: 'active' };
    const defCh = { caps: ['SYS_CHROOT'], seccomp: 'RuntimeDefault', apparmor: 'RuntimeDefault' };
    setModel(model({ default: { caps: ['SYS_CHROOT'], seccomp: 'Unconfined', apparmor: 'RuntimeDefault' }, defaultPSA: 'privileged', overrides: [{ id: 'github-1111', login: 'alice', profile: { caps: ['KILL'], seccomp: 'RuntimeDefault', apparmor: 'RuntimeDefault' }, effective: { caps: ['KILL', 'SYS_CHROOT'], seccomp: 'Unconfined', apparmor: 'RuntimeDefault' }, psa: 'privileged' }] }));
    T.csEditIdentity(alice);
    check('« Droits… » : droits du défaut cochés ET désactivés (acquis), les autres libres', () => {
      assert.ok(/alice/.test(dlg.title)); const cb = checkboxes();
      const lab = (c) => (c.parentNode && c.parentNode.text) ? c.parentNode.text() : '';
      const acq = cb.filter((c) => c.checked && c.disabled); assert.strictEqual(acq.length, 1, 'acquis : ' + acq.length);
      assert.ok(cb.filter((c) => !c.disabled).length === 9 && cb.filter((c) => c.checked && !c.disabled).length === 1, 'KILL coché et libre, 8 décochées');
    });
    check('seccomp verrouillé à Unconfined quand le défaut l\'a (radio désactivé et coché)', () => { const r = radios(); const seccomp = r.filter((x) => x.name === 'csseccomp'); assert.strictEqual(seccomp.length, 2); assert.ok(seccomp.every((x) => x.disabled), 'verrou'); assert.ok(seccomp.find((x) => x.checked && x !== seccomp[0]) || seccomp[1].checked, 'Unconfined coché'); });
    check('AppArmor libre (le défaut ne le désactive pas)', () => { const aa = radios().filter((x) => x.name === 'csapparmor'); assert.ok(aa.length === 2 && aa.every((x) => !x.disabled)); });
    check('droits effectifs et PSA affichés en direct (union)', () => { const t = dlg.c.body.text(); assert.ok(/Droits effectifs/.test(t) && /KILL/.test(t) && /SYS_CHROOT/.test(t) && /privileged/.test(t), t); });
    const fol = () => find(dlg.c.end, (n) => n.tag === 'button' && /Suivre le défaut/.test(n.text()));
    check('« Suivre le défaut » actif quand une surcharge existe', () => assert.ok(fol().length === 1 && !fol()[0].disabled));
    const follow = find(dlg.c.end, (n) => n.tag === 'button' && /Suivre le défaut/.test(n.text()))[0];
    calls.length = 0; reply.containerSecuritySetIdentity = { ok: true, rev: 4 }; reply.containerSecurityGet = model({ rev: 4 });
    if (follow && follow.onclick) { await follow.onclick(); await new Promise((r) => setTimeout(r, 20)); }
    check('« Suivre le défaut » → containerSecuritySetIdentity {id, profile: null, rev}', () => { const s = calls.find((c) => c[0] === 'containerSecuritySetIdentity'); assert.ok(s, 'appel absent'); assert.strictEqual(s[1].id, 'github-1111'); assert.strictEqual(s[1].profile, null); assert.strictEqual(typeof s[1].rev, 'number'); });
    check('compte sans surcharge : « Suivre le défaut » inactif (rien à retirer)', () => { setModel(model()); T.csEditIdentity(alice); const b = fol(); assert.ok(b.length === 0 || b[0].disabled); });
    check('bouton « Droits… » : réservé aux admins (méthode R1), actif pour un compte Helm', () => {
      if (!T.csRightsBtn) return; const mk = (t, fn, cls, r1, why) => { const b = ctx.el('button', 'btn', t); b.r1 = r1; b.disabled = !!why; return b; };
      const b = T.csRightsBtn({ id: 'github-2222', login: 'bob', managed: 'helm' }, mk); assert.strictEqual(b.r1, 'containerSecuritySetIdentity'); assert.ok(!b.disabled);
    });
  }
  check('csLoad : aucun appel pour un non-admin (R1)', async () => {});
  { ctx.adminCaps = () => false; T.ST.cs = { loaded: false, loading: false, err: '', d: null }; calls.length = 0; if (T.csLoad) await T.csLoad(true); check('csLoad non-admin : aucun appel containerSecurityGet', () => assert.ok(!calls.some((c) => c[0] === 'containerSecurityGet'))); ctx.adminCaps = () => true; }
  check('texte seul : aucun innerHTML dans les fonctions cs*', () => { const a = src.indexOf('const CS_BASELINE_OK'), b = src.indexOf('function csProjectRow'); assert.ok(a > 0 && b > a); assert.ok(!/innerHTML/.test(src.slice(a, b + 600))); });
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
