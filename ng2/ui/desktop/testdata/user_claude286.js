// #286 (LOT-4, D4) : boîte « Claude (consommation) » de l'utilisateur (jeton setup-token), utilisateur ET admin (parité D6) — settings.js RÉEL sous node, minuteries STRICTES (Chrome : jamais une fonction native appelée comme méthode d'objet).
// Jeton jamais réaffiché, champ vidé à l'envoi, œil grisé, refus nommé, état = empreinte + date + « il y a N mois » (alerte 11 mois), Supprimer, aide #279 ; source de la consommation (jeton collé / identifiants du hub / aucune).
// Usage : node user_claude286.js settings.js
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
const calls = []; let status, setReply;
function strictT(fn) { return function () { 'use strict'; if (this !== undefined) throw new TypeError('Illegal invocation'); return fn.apply(undefined, arguments); }; }
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout: strictT(setTimeout), setInterval: strictT(() => 0), clearTimeout: strictT(clearTimeout), clearInterval: strictT(() => {}), confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, effectBubble: () => null, isWebClient: () => true, canReveal: () => false,
  whoSpace: { admin: false, login: 'alice', backends: [] },
  call: async (m, a) => { calls.push([m, a]); if (m === 'claudeTokenStatus') return status; if (m === 'claudeTokenSet') return setReply; return { ok: true }; },
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, stPageClaudeUser, stPageConf };', ctx);
const { ST, stPageClaudeUser, stPageConf } = ctx.__t;
ctx.stRender = () => {}; ctx.stRenderFoot = () => {};
let ko = 0;
const check = async (name, fn) => { try { await fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message, process.env.DBG ? e.stack : ''); } };
const find = (n, f) => { let r = null; walk(n, (x) => { if (!r && f(x)) r = x; }); return r; };
const wait = (ms) => new Promise((r) => setTimeout(r, ms || 5));
const render = async () => { ST.page = 'launcher'; ST.cl = null; ctx.stRenderPage = () => {}; stPageClaudeUser(new N('div')); await wait(); const p = new N('div'); stPageClaudeUser(p); return p; };
const ago = (months) => { const d = new Date(); d.setMonth(d.getMonth() - months); d.setDate(d.getDate() - 2); return d.toISOString(); };
(async () => {
  status = { set: true, sha256: 'ab12cd34…ef56', since: ago(3), usage: { ok: true } };
  await check('boîte « Claude (consommation) » : empreinte, date, il y a 3 mois, aide #279, jamais de valeur', async () => {
    const t = (await render()).text();
    assert.ok(/Claude \(consommation\)/.test(t) && /ab12cd34…ef56/.test(t) && /il y a 3 mois/.test(t) && /collé le/.test(t) && /valable environ 1 an/.test(t), t.slice(0, 300));
    assert.ok(/claude setup-token/.test(t) && /jamais aux backends/.test(t) && /#279/.test(t) && /jamais réaffiché/.test(t), 'aide absente');
    assert.ok(!/orange/.test(t) && !/à renouveler/.test(t), 'alerte de 11 mois à 3 mois');
  });
  await check('œil grisé', async () => { const eye = find(await render(), (n) => (n.className || '').includes('eye')); assert.ok(eye && eye.disabled); });
  await check('envoi : claudeTokenSet, champ vidé, message de succès', async () => {
    setReply = { ok: true, since: new Date().toISOString() }; calls.length = 0;
    const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
    inp.value = 'sk-ant-oat01-SECRET'; btn.onclick(); await wait(20);
    assert.strictEqual(inp.value, '', 'champ non vidé');
    const set = calls.find((c) => c[0] === 'claudeTokenSet'); assert.ok(set && set[1].token === 'sk-ant-oat01-SECRET'); assert.ok(/enregistré/.test(ST.cl.res.ok || ''), JSON.stringify(ST.cl.res));
  });
  for (const [label, msg] of [['refus 401/403', 'jeton claude refusé : recrée-le avec claude setup-token'], ['non vérifié', 'non vérifié, rien n\'a été enregistré']]) {
    await check(label + ' : message nommé du serveur', async () => {
      setReply = { ok: false, msg }; const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
      inp.value = 'sk-ant-oat01-ok'; btn.onclick(); await wait(20); assert.strictEqual(ST.cl.res.err, msg); assert.strictEqual(inp.value, '');
    });
  }
  await check('Supprimer : claudeTokenDelete', async () => { calls.length = 0; const b = find(await render(), (n) => n.tag === 'button' && n.text().trim() === 'Supprimer'); assert.ok(b); b.onclick(); await wait(20); assert.ok(calls.some((c) => c[0] === 'claudeTokenDelete')); });
  await check('alerte à 11 mois : « à renouveler »', async () => { status = { set: true, sha256: 'x', since: ago(11), usage: { ok: true } }; const t = (await render()).text(); assert.ok(/à renouveler/.test(t) && /il y a 11 mois/.test(t), t.slice(0, 300)); });
  await check('sans jeton : aide et aucune empreinte', async () => { status = { set: false, usage: { ok: false, err: 'jeton claude absent' } }; const t = (await render()).text(); assert.ok(/aucun jeton enregistré/.test(t) && !/empreinte/.test(t) && !/dernière lecture/.test(t), t.slice(0, 200)); });
  await check('jeton posé mais lecture de consommation en échec : dit', async () => { status = { set: true, sha256: 'x', since: ago(1), usage: { ok: false, err: 'jeton claude refusé ou expiré' } }; const t = (await render()).text(); assert.ok(/dernière lecture de la consommation : jeton claude refusé ou expiré/.test(t), t.slice(0, 300)); });
  await check('jeton enregistré mais consommation illisible : avertissement et état dits', async () => {
    setReply = { ok: true, since: new Date().toISOString(), usageReadable: false, warning: 'consommation illisible avec ce jeton' };
    const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
    inp.value = 'sk-ant-oat01-ok'; btn.onclick(); await wait(20); assert.strictEqual(ST.cl.res.warn, 'consommation illisible avec ce jeton');
    status = { set: true, sha256: 'x', since: ago(1), source: 'token', usage: { ok: false, unreadable: true, err: 'point injoignable' } };
    const t = (await render()).text(); assert.ok(/jeton enregistré, consommation illisible : point injoignable/.test(t), t.slice(0, 300));
  });
  // #291 : procédure, forme du jeton (contrôle AVANT envoi), « à renouveler », « Rafraîchir » (≤ 1/min)
  await check('procédure affichée : claude setup-token, sk-ant-oat01-, ~1 an, regénérer révoque le précédent', async () => {
    status = { set: false, usage: { ok: true } }; const t = (await render()).text();
    assert.ok(/claude setup-token/.test(t) && /sk-ant-oat01-/.test(t) && /environ 1 an/.test(t) && /Regénérer un jeton révoque le précédent/.test(t), t.slice(0, 500));
  });
  for (const [label, tok, re] of [['clé API', 'sk-ant-api03-ABC', /c'est une clé API, pas un jeton claude setup-token/], ['autre préfixe', 'ghp_XYZ', /forme inattendue : attendu sk-ant-oat01-…/]]) {
    await check('forme du jeton : ' + label + ' refusé nommément, JAMAIS envoyé, champ vidé', async () => {
      status = { set: false, usage: { ok: true } }; calls.length = 0;
      const p = await render(), inp = find(p, (n) => n.tag === 'input'), btn = find(p, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()));
      inp.value = tok; btn.onclick(); await wait(20);
      assert.ok(re.test(ST.cl.res.err || ''), JSON.stringify(ST.cl.res)); assert.ok(!calls.some((c) => c[0] === 'claudeTokenSet'), 'jeton transmis au serveur'); assert.strictEqual(inp.value, '');
    });
  }
  await check('401/403 : « à renouveler » (jeton refusé ou révoqué, un nouveau révoque l\'ancien)', async () => {
    status = { set: true, sha256: 'x', since: ago(1), source: 'token', usage: { ok: false, renew: true, err: 'jeton claude refusé ou révoqué' } };
    const t = (await render()).text(); assert.ok(/à renouveler/.test(t) && /refusé ou révoqué/.test(t) && /un nouveau jeton révoque l'ancien/.test(t), t.slice(0, 500));
  });
  await check('« Rafraîchir » : claudeUsageRefresh, puis grisé 60 s ; refus serveur retryIn respecté ; absent de sens sans jeton', async () => {
    status = { set: true, sha256: 'x', since: ago(1), source: 'token', usage: { ok: true } }; calls.length = 0;
    let p = await render(), b = find(p, (n) => n.tag === 'button' && /^Rafraîchir/.test(n.text().trim())); assert.ok(b && !b.disabled, 'bouton Rafraîchir absent ou grisé');
    b.onclick(); await wait(20); assert.ok(calls.some((c) => c[0] === 'claudeUsageRefresh'));
    const p2 = new N('div'); stPageClaudeUser(p2); const b2 = find(p2, (n) => n.tag === 'button' && /^Rafraîchir/.test(n.text().trim())); assert.ok(b2.disabled && /\(\d+ s\)/.test(b2.text()), 'pas grisé après relecture : ' + b2.text());
    status = { set: false, usage: { ok: true } }; const p3 = await render(); assert.ok(find(p3, (n) => n.tag === 'button' && /^Rafraîchir/.test(n.text().trim())).disabled, 'actif sans jeton');
  });
  await check('page Launcher : boîte Claude sous « Consommation », utilisateur seulement', async () => {
    status = { set: false, usage: { ok: true } };
    const mk = (key, label, group) => ({ key, label, group, type: 'int', editable: true, set: false, value: 300, default: 300, help: '' });
    const model = { groups: [{ id: 'claude', label: 'Claude Code' }, { id: 'conso', label: 'Consommation' }], unrecognized: [], settings: [mk('USAGE_REFRESH_SEC', 'Relevé', 'conso')] };
    ST.docs = { conf: { loading: false, model, exists: true, d: { v: { USAGE_REFRESH_SEC: '300' }, reset: {}, token: '', tokenDel: false }, o: { v: {} } } };
    ST.page = 'launcher'; ST.cl = null; ST.gh = null; ctx.stRenderPage = () => {};
    stPageConf(new N('div')); await wait(); const p = new N('div'); stPageConf(p); const t = p.text();
    assert.ok(t.indexOf('Consommation') >= 0 && t.indexOf('Claude (consommation)') > t.indexOf('Consommation'), 'boîte Claude absente ou avant Consommation : ' + t.slice(0, 200));
  });
  await check('PARITÉ : l\'admin voit la même boîte Claude, mêmes textes, sous Consommation', async () => {
    const mk = (key, label, group) => ({ key, label, group, type: 'int', editable: true, set: false, value: 60, default: 60, help: '' });
    const model = { groups: [{ id: 'conso', label: 'Consommation' }], unrecognized: [], settings: [mk('USAGE_REFRESH_SEC', 'Relevé', 'conso')] };
    status = { set: true, sha256: 'ab12cd34…ef56', since: ago(3), source: 'token', usage: { ok: true } };
    const page = async (admin) => { ctx.whoSpace = admin ? null : { admin: false, login: 'alice', backends: [] }; ST.docs = { conf: { loading: false, model, exists: true, d: { v: { USAGE_REFRESH_SEC: '60' }, reset: {}, token: '', tokenDel: false }, o: { v: {} } } }; ST.page = 'launcher'; ST.cl = null; ST.gh = null; ctx.stRenderPage = () => {}; stPageConf(new N('div')); await wait(); const p = new N('div'); stPageConf(p); return p; };
    const pu = await page(false), pa = await page(true);
    const box = (p) => { let t = ''; walk(p, (n) => { if (!t && /Claude \(consommation\)/.test(n.text()) && /\bstbox\b/.test(n.className || '')) t = n.text(); }); return t; };
    assert.ok(box(pa) && box(pa) === box(pu), 'boîte différente ou absente chez l\'admin');
    ctx.whoSpace = { admin: false, login: 'alice', backends: [] };
  });
  for (const [src, st0, re] of [['token', { set: true, sha256: 'ab12cd34…ef56', since: ago(2) }, /Source de la consommation.*jeton collé · empreinte ab12cd34…ef56/], ['hub', { set: false }, /identifiants du hub \(\/login\)/], ['none', { set: false }, /aucune \(consommation vide\)/]]) {
    await check('source de la consommation : ' + src, async () => { status = Object.assign({ source: src, usage: { ok: true } }, st0); const t = (await render()).text(); assert.ok(re.test(t), t.slice(0, 400)); });
  }
  await check('admin : usageSource « hub » + usageNote affichés tels quels, jeton collé distinct', async () => {
    const note = 'consommation actuellement lue avec les identifiants du hub ; ton jeton collé sera utilisé pour la consommation dans une prochaine version (v7.2.0)';
    status = { set: true, tokenSet: true, sha256: 'ab12cd34…ef56', since: ago(2), source: 'token', usageSource: 'hub', usageNote: note, usage: { ok: true } };
    const t = (await render()).text(); assert.ok(/identifiants du hub \(\/login\)/.test(t) && t.includes(note) && /empreinte SHA256 ab12cd34…ef56/.test(t), t.slice(0, 500));
    assert.ok(/Source de la consommation\s+identifiants du hub \(\/login\)(?:\s+Rafraîchir(?: \(\d+ s\))?)?\s+le jeton collé est préféré/.test(t), 'source de consommation autre que le hub : ' + t.slice(0, 300));
  });
  await check('source absente (ancien serveur) : déduite de set', async () => { status = { set: true, sha256: 'x', since: ago(1), usage: { ok: true } }; assert.ok(/jeton collé/.test((await render()).text())); status = { set: false, usage: { ok: true } }; assert.ok(/aucune/.test((await render()).text())); });
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok'); process.exit(0);
})();
