// Non-régression (#281, LOT-3.3 J6a) : boîte GitHub de l'utilisateur (page Launcher, M1 A) — settings.js RÉEL sous node.
// PAT jamais réaffiché, champ vidé après l'envoi, état = empreinte/compte/expiration, avertissement P2, bandeau P1, œil refusé.
// Usage : node user_github.js settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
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
const calls = []; let status, patReply;
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, effectBubble: () => null, isWebClient: () => true, canReveal: () => false,
  whoSpace: { admin: false, login: 'alice', backends: [] },
  call: async (m, a) => {
    calls.push([m, a]);
    if (m === 'githubTokenStatus') return status;
    if (m === 'githubPatSet') return patReply;
    return { ok: true };
  },
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stPageGithubUser, stPageConf, stUserPageAllowed };', ctx);
const { ST, stPageGithubUser, stPageConf, stUserPageAllowed } = ctx.__t;
ctx.stRender = () => {}; ctx.stRenderFoot = () => {}; ctx.stRenderPage = () => {};
let ko = 0;
const check = async (name, fn) => { try { await fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message, process.env.DBG ? e.stack : ''); } };
const render = async () => { ST.page = 'launcher'; ST.gh = null; const p = new N('div'); stPageGithubUser(p); await new Promise((r) => setTimeout(r, 5)); const p2 = new N('div'); stPageGithubUser(p2); return p2; };
const find = (n, f) => { let r = null; walk(n, (x) => { if (!r && f(x)) r = x; }); return r; };
(async () => {
  status = { mode: 'pat', pat: { set: true, sha256: '3f9a1b2c…c21e', login: 'ccoupel', expires: '2027-02-27T10:00:00Z' }, oauth: { available: true, present: false } };
  await check('page Launcher autorisée pour l\'utilisateur', () => assert.strictEqual(stUserPageAllowed('launcher', ''), true));
  // la page Launcher de l'utilisateur est celle de l'admin (stPageConf) : rubriques du modèle filtré ; groupe « github » sans clé -> boîte §8 ; rubrique vide non rendue
  await check('page Launcher = composant admin : rubriques du modèle + boîte GitHub, rubrique vide absente', async () => {
    const mk = (key, label, group) => ({ key, label, group, type: 'bool', editable: true, set: false, value: '', default: '', help: '' });
    ST.docs = { conf: { loading: false, model: { groups: [{ id: 'claude', label: 'Claude Code' }, { id: 'github', label: 'GitHub' }, { id: 'vide', label: 'Rubrique vide' }], settings: [mk('CLAUDE_DISABLE_MOUSE', 'Souris', 'claude')], unrecognized: [] },
      exists: false, d: { v: { CLAUDE_DISABLE_MOUSE: false }, reset: {}, token: '', tokenDel: false }, o: { v: { CLAUDE_DISABLE_MOUSE: false } } } };
    ST.gh = null; const p = new N('div'); stPageGithubUser(new N('div')); await new Promise((r) => setTimeout(r, 5)); ST.page = 'launcher'; stPageConf(p);
    const t = p.text(); assert.ok(/Claude Code/.test(t) && /Souris/.test(t), t.slice(0, 300)); assert.ok(/GitHub/.test(t) && /Source du jeton/.test(t), 'boîte GitHub absente'); assert.ok(!/Rubrique vide/.test(t), 'rubrique vide rendue');
    assert.ok(!/config\.conf n'existe pas/.test(t), 'note admin affichée à l\'utilisateur');
  });
  await check('état : empreinte, compte, expiration, jamais de valeur', async () => {
    const p = await render(), t = p.text();
    assert.ok(/3f9a1b2c…c21e/.test(t) && /ccoupel/.test(t) && /2027-02-27/.test(t), t);
    assert.ok(/jamais réaffiché/.test(t));
    assert.ok(!calls.some((c) => c[0] === 'secretReveal'));
  });
  await check('œil refusé (grisé)', async () => { const eye = find(await render(), (n) => (n.className || '').includes('eye')); assert.ok(eye && eye.disabled); });
  await check('envoi : githubPatSet, champ vidé', async () => {
    patReply = { ok: true, login: 'ccoupel', expires: '2027-02-27T10:00:00Z' }; calls.length = 0;
    const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
    inp.value = 'ghp_SECRET123'; btn.onclick(); await new Promise((r) => setTimeout(r, 10));
    assert.strictEqual(inp.value, '', 'champ non vidé');
    const set = calls.find((c) => c[0] === 'githubPatSet'); assert.ok(set && set[1].token === 'ghp_SECRET123');
  });
  await check('P2 : PAT d\'un autre compte -> avertissement', async () => {
    patReply = { ok: true, login: 'bob' }; const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
    inp.value = 'ghp_x'; btn.onclick(); await new Promise((r) => setTimeout(r, 10));
    const G = ST.gh; assert.ok(G.res && /bob/.test(G.res.warn || '') && /alice/.test(G.res.warn || ''), JSON.stringify(G.res));
  });
  await check('refus du serveur : message, rien d\'enregistré', async () => {
    patReply = { ok: false, msg: 'PAT refusé par GitHub (401)' }; const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
    inp.value = 'ghp_x'; btn.onclick(); await new Promise((r) => setTimeout(r, 10));
    assert.ok(/401/.test(ST.gh.res.err));
  });
  await check('Supprimer : githubPatDelete', async () => {
    calls.length = 0; const p = await render(), b = find(p, (n) => n.tag === 'button' && n.text().trim() === 'Supprimer'); assert.ok(b); b.onclick(); await new Promise((r) => setTimeout(r, 10));
    assert.ok(calls.some((c) => c[0] === 'githubPatDelete'));
  });
  await check('connexion indisponible : option grisée avec sa raison', async () => {
    status = { mode: 'pat', pat: { set: false }, oauth: { available: false } }; const p = await render();
    const b = find(p, (n) => n.tag === 'button' && /Jeton de la connexion/.test(n.text())); assert.ok(b && b.disabled);
    assert.ok(/ne transmet pas/.test(p.text()));
  });
  await check('P1 : mode connexion sans jeton -> bandeau nommé, pas de repli', async () => {
    status = { mode: 'oauth', pat: { set: true, sha256: 'x', login: 'a' }, oauth: { available: true, present: false } }; const t = (await render()).text();
    assert.ok(/jeton de la connexion absent/.test(t) && /choisis un PAT/.test(t)); assert.ok(/application GitHub du launcher/.test(t));
  });
  await check('connexion : expiration à 20 min -> orange', async () => {
    const exp = new Date(Date.now() + 20 * 60000).toISOString(); status = { mode: 'oauth', oauth: { available: true, present: true, since: new Date().toISOString(), expires: exp } };
    const p = await render(), o = find(p, (n) => /t-orange/.test(n.className) && /expire vers/.test(n.text())); assert.ok(o, p.text());
  });
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
