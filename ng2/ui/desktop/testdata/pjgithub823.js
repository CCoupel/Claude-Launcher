// Hotfix v8.2.3 partie 2 : descriptif des droits du jeton GitHub (boîte du projet ET saisie utilisateur) et boîte du jeton GitHub du projet. settings.js RÉEL sous node.
// Usage : node pjgithub823.js settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const byId = {};
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._id = ''; this._tc = ''; this.disabled = false; this.value = ''; this.style = {}; this.dataset = {}; this.type = ''; this.listeners = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove: () => {}, toggle: () => {}, contains: (c) => this.className.split(' ').includes(c) }; }
  set id(v) { this._id = v; byId[v] = this; } get id() { return this._id; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  appendChild(x) { this.append(x); return x; }
  get firstChild() { return this.children[0]; } get lastChild() { return this.children[this.children.length - 1]; }
  addEventListener(e, f) { this.listeners[e] = f; } contains() { return false; } focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; } setAttribute() {}
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const find = (n, f) => { const o = []; walk(n, (x) => { if (f(x)) o.push(x); }); return o; };
const calls = [];
let reply = {};
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; }, $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, isWebClient: () => true, canReveal: () => false, whoSpace: { administration: false }, adminCaps: () => false, whoUser: { login: 'alice' },
  call: async (m, a) => { calls.push([m, a]); return reply[m] === undefined ? {} : (typeof reply[m] === 'function' ? reply[m](a) : reply[m]); },
};
vm.createContext(ctx);
vm.createContext(ctx);
const src = fs.readFileSync(process.argv[2], 'utf8');
vm.runInContext(src + '\nglobalThis.__t = { ST, stPageGithubUser, pjGithubBox: typeof pjGithubBox === "function" ? pjGithubBox : null };', ctx);
const { ST, stPageGithubUser, pjGithubBox } = ctx.__t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const P = 'k8s-perso/perso/mon-projet';
// Descriptif imposé : fine-grained, dépôt(s), Contents/Issues/Pull requests/Actions = Read and write, Metadata = Read-only, lien de création, jeton classique repo + workflow.
const droits = (t) => {
  assert.ok(/fine-grained/i.test(t), 'jeton fine-grained');
  assert.ok(/Contents/.test(t) && /Issues/.test(t) && /Pull requests/.test(t) && /Actions/.test(t), 'Contents, Issues, Pull requests, Actions');
  assert.ok(/Workflows/.test(t) && /\.github\/workflows/.test(t), 'Workflows en Read and write (poussée de .github/workflows)');
  assert.ok(/read:org/.test(t) && /facultatif/i.test(t), 'read:org mentionné comme facultatif');
  assert.ok(/Read and write/i.test(t), 'Read and write');
  assert.ok(/Metadata/.test(t) && /Read-only/i.test(t), 'Metadata en Read-only');
  assert.ok(/https:\/\/github\.com\/settings\/personal-access-tokens\/new/.test(t), 'lien de création du jeton');
  assert.ok(/repo/.test(t) && /workflow/.test(t) && /class/i.test(t), 'jeton classique : repo + workflow');
};
check('saisie du jeton GitHub de l\'utilisateur (PAT) : descriptif des droits', () => {
  ST.gh = { st: { mode: 'pat', pat: { set: false }, oauth: { available: false, present: false } }, loading: false, busy: false, err: '', res: null, effect: false };
  const p = new N('div'); stPageGithubUser(p); droits(p.text());
});
check('boîte GitHub du projet : présente (pjGithubBox)', () => assert.ok(pjGithubBox, 'fonction pjGithubBox absente de settings.js'));
if (pjGithubBox) {
  const mk = (st) => { ST.project = P; ST.pjgh = { path: P, st, user: null, loading: false, busy: false, err: '', res: null }; return pjGithubBox(); };
  check('boîte du projet : descriptif des droits, jeton non posé', () => droits(mk({ set: false, source: 'none' }).text()));
  check('boîte du projet : descriptif aussi avec un jeton propre posé', () => droits(mk({ set: true, source: 'project', sha256: 'ab12…ef9', since: '2026-12-20T10:00:00Z', login: 'projbot' }).text()));
  check('source dite : ce projet / ton jeton GitHub, jamais de valeur', () => { const t = mk({ set: true, source: 'project', sha256: 'ab12…ef9', login: 'projbot' }).text(); assert.ok(/ce projet/.test(t) && /ab12/.test(t) && !/ghp_[A-Za-z0-9]/.test(t)); assert.ok(/ton jeton|identité|Mes paramètres/i.test(mk({ set: false, source: 'user' }).text())); });
  check('champ mot de passe, jamais réaffiché', () => { const b = mk({ set: true, source: 'project', sha256: 'ab' }); const i = find(b, (n) => n.tag === 'input' && n.type === 'password')[0]; assert.ok(i, 'champ absent'); assert.ok(!i.value); });
  check('texte seul : aucun innerHTML dans la boîte', () => { const at = src.indexOf('function pjGithubBox('); let end = -1, d = 0; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } assert.ok(!/innerHTML/.test(src.slice(at, end))); });
  check('projet de l\'hôte : mention « sans effet » ; projet de conteneur : aucune', () => {
    const mkp = (path, st) => { ST.project = path; ST.pjgh = { path, st, user: null, loading: false, busy: false, err: '', res: null }; return pjGithubBox(); };
    assert.ok(/sans effet/i.test(mkp('host/mon-projet', { set: false, source: 'none', host: true }).text()), 'mention absente pour un projet de l\'hôte');
    assert.ok(!/sans effet/i.test(mkp(P, { set: false, source: 'none' }).text()), 'mention affichée à tort pour un projet de conteneur');
  });
}
(async () => {
  if (pjGithubBox) {
    const mk = (st) => { ST.project = P; ST.pjgh = { path: P, st, user: null, loading: false, busy: false, err: '', res: null }; return pjGithubBox(); };
    calls.length = 0; reply.projectGithubTokenSet = { ok: true, login: 'projbot', since: '2026-12-21T09:00:00Z' }; reply.projectGithubTokenStatus = { set: true, source: 'project' };
    const b = mk({ set: false, source: 'none' }); const i = find(b, (n) => n.tag === 'input' && n.type === 'password')[0]; if (i) i.value = 'ghp_abcDEF123';
    const send = find(b, (n) => n.tag === 'button' && /Enregistrer/.test(n.text()))[0]; if (send && send.onclick) send.onclick(); await new Promise((r) => setTimeout(r, 20));
    try { const s = calls.find((c) => c[0] === 'projectGithubTokenSet'); assert.ok(s && s[1].path === P && s[1].token === 'ghp_abcDEF123' && i.value === '', 'envoi {path, token}, champ vidé'); assert.ok(calls.some((c) => c[0] === 'projectGithubTokenStatus' && c[1].path === P), 'statut relu'); } catch (e) { ko++; console.log('KO envoi —', e.message); }
    calls.length = 0; reply.projectGithubTokenDelete = { ok: true };
    const b2 = mk({ set: true, source: 'project', sha256: 'ab' }); const del = find(b2, (n) => n.tag === 'button' && n.text().trim() === 'Supprimer')[0]; if (del && del.onclick) del.onclick(); await new Promise((r) => setTimeout(r, 20));
    try { assert.ok(calls.some((c) => c[0] === 'projectGithubTokenDelete' && c[1].path === P), 'suppression non envoyée'); } catch (e) { ko++; console.log('KO suppression —', e.message); }
  }
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
