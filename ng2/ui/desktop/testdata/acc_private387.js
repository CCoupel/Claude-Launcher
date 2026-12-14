// #387 : case « Réseaux privés autorisés » par compte (page Comptes, admin seul). settings.js RÉEL sous node ; formes d'Account de contracts/accounts.md §5.
// Usage : node acc_private387.js settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this.disabled = false; this.checked = false; this.type = ''; this.title = ''; this.attrs = {}; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  appendChild(x) { this.append(x); return x; } setAttribute(k, v) { this.attrs[k] = v; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const calls = [], flashes = [];
let reply = { ok: true };
const ctx = { document: { createElement: (t) => new N(t) }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {},
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; }, $: () => new N('x'), flash: (m) => flashes.push(m), r1Gate: (x) => x,
  whoSpace: { administration: true }, adminCaps: () => true, whoUser: { login: 'alice' }, whoAccess: { mode: 'proxy' },
  transport: { call: async (m, a) => { calls.push([m, a]); return reply; } }, call: async () => ({}) };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { accPrivState, accPrivCell, accSt, accRefresh, ST };', ctx);
const { accPrivState, accPrivCell, accSt, accRefresh, ST } = ctx.__t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const box = (td) => td.children.find((c) => c.tag === 'input');
const acc = (o) => Object.assign({ id: 'github-7720154', login: 'bob42', state: 'active', role: 'user', limits: {}, history: [] }, o);
const A = (g) => ({ defaults: { maxProjects: 30, maxRunning: 5 }, allowPrivateGlobal: g }); // accountList.allowPrivateGlobal (racine) ; allowPrivate ABSENT = suit le global
check('compte actif, global faux, option fausse : case décochée et modifiable', () => { const b = box(accPrivCell(acc({ allowPrivate: false }), A(false))); assert.ok(b && b.type === 'checkbox' && !b.checked && !b.disabled); });
check('option du compte vraie : cochée', () => assert.ok(box(accPrivCell(acc({ allowPrivate: true }), A(false))).checked));
check('global vrai : cochée et grisée, « global » dit', () => { const td = accPrivCell(acc({ allowPrivate: false }), A(true)); const b = box(td); assert.ok(b.checked && b.disabled && /global/.test(td.text()) && /users\.allowPrivateNetworks/.test(b.title)); });
check('compte Helm : modifiable (comme les limites)', () => assert.ok(!box(accPrivCell(acc({ managed: 'helm-user' }), A(false))).disabled));
check('identité non résolue (id vide) : grisée', () => assert.ok(box(accPrivCell(acc({ managed: 'helm-user', id: '' }), A(false))).disabled));
check('en attente / refusé / révoqué : pas de case', () => { for (const st of ['pending', 'rejected', 'revoked']) assert.strictEqual(box(accPrivCell(acc({ state: st }), A(false))), undefined, st); });
check('allowPrivate absent : non coché', () => { const a = acc({}); assert.ok(!('allowPrivate' in a)); assert.ok(!box(accPrivCell(a, A(false))).checked); });
check('pastille : une case pour un compte suspendu', () => assert.ok(box(accPrivCell(acc({ state: 'suspended' }), A(false)))));
(async () => {
  // accRefresh lit tout le contrat d'accountList : plafond de demandes ET global réseaux privés (régression : une ligne avalée par un commentaire)
  ST.on = true; ST.page = 'x'; reply = { accounts: [], counts: { pending: 2 }, defaults: { maxProjects: 30 }, maxPending: 20, allowPrivateGlobal: true, registration: true };
  await accRefresh();
  try { assert.strictEqual(accSt().maxPending, 20); assert.strictEqual(accSt().allowPrivateGlobal, true); assert.strictEqual(accSt().registration, true); } catch (e) { ko++; console.log('KO accRefresh —', e.message); }
  calls.length = 0; reply = { ok: true, account: acc({ allowPrivate: true }) }; accSt().list = [];
  const td = accPrivCell(acc({ allowPrivate: false }), A(false)), b = box(td); b.checked = true; await b.onchange();
  try { assert.strictEqual(JSON.stringify(calls[0]), JSON.stringify(['accountSetAllowPrivate', { id: 'github-7720154', allow: true }])); } catch (e) { ko++; console.log('KO appel —', e.message); }
  calls.length = 0; reply = { ok: true }; const td3 = accPrivCell(acc({ allowPrivate: true }), A(false)), b3 = box(td3); b3.checked = false; await b3.onchange();
  try { assert.strictEqual(JSON.stringify(calls[0]), JSON.stringify(['accountSetAllowPrivate', { id: 'github-7720154', allow: null }])); } catch (e) { ko++; console.log('KO décocher = null —', e.message); }
  calls.length = 0; flashes.length = 0; reply = { ok: false, code: 'registry', msg: 'registre des comptes illisible' };
  const td2 = accPrivCell(acc({ allowPrivate: false }), A(false)), b2 = box(td2); b2.checked = true; await b2.onchange();
  try { assert.ok(b2.checked === false && !b2.disabled && /illisible/.test(flashes[0])); } catch (e) { ko++; console.log('KO refus : case rétablie et message —', e.message); }
  const src = fs.readFileSync(process.argv[2], 'utf8'); const at = src.indexOf('function accPrivCell('); let end = -1, d = 0; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } // accolades (indépendant des fins de ligne CRLF d'un poste Windows)
  try { assert.ok(!/innerHTML/.test(src.slice(at, end))); } catch (e) { ko++; console.log('KO innerHTML'); }
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
