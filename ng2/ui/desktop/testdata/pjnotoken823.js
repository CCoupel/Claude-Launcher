// Hotfix v8.2.3 : case « Ne pas transmettre de jeton » de la boîte « Connexion claude » du projet (Exécution). settings.js RÉEL sous node.
// Usage : node pjnotoken823.js settings.js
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
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, pjClaudeBox };', ctx);
const { ST, pjClaudeBox } = ctx.__t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const P = 'k8s-perso/perso/mon-projet';
const mk = (st) => { ST.project = P; ST.pjcl = { path: P, st, user: null, loading: false, busy: false, err: '', res: null }; return pjClaudeBox(); };
const box = (b) => find(b, (n) => n.tag === 'input' && n.type === 'checkbox')[0];
const SET = { set: true, sha256: '7b1e0a9c…d09', since: '2026-12-12T10:00:00Z', source: 'project' };
const NOTOKEN = { set: false, source: 'none', noToken: true };
check('une case à cocher « Ne pas transmettre de jeton » est présente, décochée par défaut', () => { const b = mk({ set: false, source: 'user' }); assert.ok(box(b), 'case absente'); assert.strictEqual(!!box(b).checked, false); assert.ok(/Ne pas transmettre de jeton/.test(b.text())); });
check('statut noToken : case cochée, source dite « /login », jamais « ton jeton »', () => { const b = mk(NOTOKEN); assert.strictEqual(box(b).checked, true); const t = b.text(); assert.ok(/\/login/.test(t) && !/ton jeton \(Mes paramètres\)\s*$/.test(t)); });
check('statut noToken : la saisie d\'un jeton propre est grisée (exclusion mutuelle)', () => { const b = mk(NOTOKEN); const i = find(b, (n) => n.tag === 'input' && n.type === 'password')[0]; assert.ok(i && i.disabled); });
check('défaut : la saisie reste active', () => { const i = find(mk({ set: false, source: 'user' }), (n) => n.tag === 'input' && n.type === 'password')[0]; assert.ok(i && !i.disabled); });
check('texte seul : aucun innerHTML dans la boîte', () => { const src = fs.readFileSync(process.argv[2], 'utf8'); const at = src.indexOf('function pjClaudeBox('); let end = -1, d = 0; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } assert.ok(!/innerHTML/.test(src.slice(at, end))); });
(async () => {
  calls.length = 0; reply.projectClaudeNoTokenSet = { ok: true }; reply.projectClaudeTokenStatus = NOTOKEN;
  const b = mk({ set: false, source: 'user' }); const c = box(b); c.checked = true; const h = c.listeners.change || c.listeners.click; h && h({ target: c }); await new Promise((r) => setTimeout(r, 20));
  try { const s = calls.find((x) => x[0] === 'projectClaudeNoTokenSet'); assert.ok(s && s[1].path === P && s[1].on === true, 'appel absent ou mal formé'); assert.ok(calls.some((x) => x[0] === 'projectClaudeTokenStatus' && x[1].path === P), 'statut non relu'); } catch (e) { ko++; console.log('KO cochage —', e.message); }
  calls.length = 0; reply.projectClaudeTokenStatus = { set: false, source: 'user' };
  const b2 = mk(NOTOKEN); const c2 = box(b2); c2.checked = false; const h2 = c2.listeners.change || c2.listeners.click; h2 && h2({ target: c2 }); await new Promise((r) => setTimeout(r, 20));
  try { const s = calls.find((x) => x[0] === 'projectClaudeNoTokenSet'); assert.ok(s && s[1].path === P && s[1].on === false, 'décochage : appel absent'); } catch (e) { ko++; console.log('KO décochage —', e.message); }
  calls.length = 0; reply.projectClaudeNoTokenSet = { ok: false, msg: 'projet introuvable' };
  const b3 = mk({ set: false, source: 'user' }); const c3 = box(b3); c3.checked = true; const h3 = c3.listeners.change || c3.listeners.click; h3 && h3({ target: c3 }); await new Promise((r) => setTimeout(r, 20));
  try { assert.ok(ST.pjcl.res && /projet introuvable/.test(ST.pjcl.res.err || ''), 'refus non affiché'); } catch (e) { ko++; console.log('KO refus —', e.message); }
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
