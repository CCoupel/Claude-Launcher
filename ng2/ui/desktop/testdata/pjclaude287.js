// #287 (M4 A) : boîte « Connexion claude » du projet (Exécution). settings.js RÉEL sous node, réponses de la forme du contrat user-backends.md §8/§11
// ({set, sha256, since, source: project|user|hub|none, unreadable?}). Usage : node pjclaude287.js settings.js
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
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { ST, pjClaudeBox, pjclView, clFormCheck };', ctx);
const { ST, pjClaudeBox, pjclView } = ctx.__t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const mk = (st, user) => { ST.project = 'k8s-perso/perso/mon-projet'; ST.pjcl = { path: ST.project, st, user, loading: false, busy: false, err: '', res: null }; return pjClaudeBox(); };
const SET = { set: true, sha256: '7b1e0a9c…d09', since: '2026-12-12T10:00:00Z', source: 'project' };
check('source ce projet : empreinte et date, Supprimer', () => { const t = mk(SET).text(); assert.ok(/ce projet/.test(t) && /7b1e0a9c/.test(t) && /2026-12-12/.test(t) && /Supprimer/.test(t) && find(mk(SET), (n) => n.tag === 'input')[0].placeholder === 'saisir pour remplacer'); });
check('aucun jeton propre, source user : « ton jeton (Mes paramètres) »', () => { const t = mk({ set: false, source: 'user' }).text(); assert.ok(/ton jeton \(Mes paramètres\)/.test(t) && !/Supprimer/.test(t)); });
check('sources hub et none nommées', () => { assert.ok(/identifiants du poste/.test(mk({ set: false, source: 'hub' }).text())); assert.ok(/claude demandera \/login/.test(mk({ set: false, source: 'none' }).text())); });
check('jeton illisible : message nommé', () => assert.ok(/illisible : ressaisis-le/.test(mk({ set: true, sha256: 'ab', since: SET.since, source: 'user', unreadable: true }).text())));
check('champ mot de passe, œil grisé, jamais réaffiché', () => { const b = mk(SET); const i = find(b, (n) => n.tag === 'input')[0]; assert.strictEqual(i.type, 'password'); assert.ok(find(b, (n) => n.className === 'eye')[0].disabled); assert.ok(!/sk-ant-oat01-[A-Za-z0-9]/.test(b.text())); });
check('contrôle de forme avant envoi : clé API refusée sans appel', () => { calls.length = 0; const b = mk(SET); const i = find(b, (n) => n.tag === 'input')[0]; i.value = 'sk-ant-api03-xxx'; find(b, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()))[0].onclick(); assert.strictEqual(calls.filter((c) => c[0] === 'projectClaudeTokenSet').length, 0); assert.strictEqual(i.value, ''); assert.ok(/clé API/.test(ST.pjcl.res.err)); });
check('pjclView : source inconnue déduite de `set`', () => { assert.strictEqual(pjclView({ set: true }).src, 'project'); assert.strictEqual(pjclView({}).src, 'none'); assert.strictEqual(pjclView({ source: 'user' }).label, 'ton jeton (Mes paramètres)'); });
check('texte seul : aucun innerHTML dans la boîte', () => { const src = fs.readFileSync(process.argv[2], 'utf8'); const at = src.indexOf('function pjClaudeBox('); let end = -1, d = 0; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } assert.ok(!/innerHTML/.test(src.slice(at, end))); });
// formes RÉELLES du backend (userclaude.go projectClaudeStatus / refusal()) — cas de la QA LOT-4
check('R2 statut : error de lecture du coffre affiché, pas « aucun jeton propre »', () => { const t = mk({ set: false, source: 'none', error: 'lecture du coffre impossible' }).text(); assert.ok(/lecture du coffre impossible/.test(t) && !/aucun jeton propre/.test(t)); });
check('R3 statut : refus {ok:false, code, msg, field} affiché avec son motif, pas « claude demandera /login »', () => { const b = mk({ ok: false, code: 'invalid', msg: 'projet introuvable', field: 'path' }); const t = b.text(); assert.ok(/projet introuvable/.test(t) && /invalid/.test(t) && !/demandera \/login/.test(t) && find(b, (n) => n.tag === 'input').length === 0); });
check('R4 statut set:true sans since ni sha : pas de Invalid Date', () => { const t = mk({ set: true, source: 'project' }).text(); assert.ok(/ce projet/.test(t) && !/Invalid Date|NaN|undefined/.test(t)); });
check('source user : empreinte et date du jeton de l\'utilisateur (claudeTokenStatus)', () => { const t = mk({ set: false, source: 'user' }, { sha: '3f9a0c11…c21', since: new Date('2026-11-02T08:00:00Z') }).text(); assert.ok(/ton jeton \(Mes paramètres\)/.test(t) && /empreinte 3f9a0c11…c21/.test(t) && /collé le 2026-11-02/.test(t)); });
check('source user sans détail utilisateur : pas de « undefined »', () => { const t = mk({ set: false, source: 'user' }, null).text(); assert.ok(/ton jeton/.test(t) && !/undefined|Invalid Date/.test(t)); });
check('pastille « ◆ sessions claude » avec sa bulle', () => { const p = find(mk(SET), (n) => /pill/.test(n.className || ''))[0]; assert.ok(p && /◆ sessions claude/.test(p.text()) && /relance/.test(p.title)); });
(async () => {
  calls.length = 0; reply.projectClaudeTokenSet = { ok: true, since: '2026-12-13T09:00:00Z' }; reply.projectClaudeTokenStatus = SET;
  const b = mk({ set: false, source: 'user' }); const i = find(b, (n) => n.tag === 'input')[0]; i.value = 'sk-ant-oat01-abcDEF_123-xyz';
  find(b, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()))[0].onclick(); await new Promise((r) => setTimeout(r, 20));
  const s = calls.find((c) => c[0] === 'projectClaudeTokenSet'); try { assert.ok(s && s[1].path === 'k8s-perso/perso/mon-projet' && s[1].token === 'sk-ant-oat01-abcDEF_123-xyz' && i.value === ''); assert.ok(calls.some((c) => c[0] === 'projectClaudeTokenStatus' && c[1].path === 'k8s-perso/perso/mon-projet')); } catch (e) { ko++; console.log('KO envoi —', e.message); }
  calls.length = 0; reply.projectClaudeTokenSet = { ok: false, msg: 'jeton refusé (401) : rien n\'a été enregistré' };
  const b2 = mk({ set: false, source: 'user' }); find(b2, (n) => n.tag === 'input')[0].value = 'sk-ant-oat01-bad'; find(b2, (n) => n.tag === 'button' && /Enregistrer le jeton/.test(n.text()))[0].onclick(); await new Promise((r) => setTimeout(r, 20));
  try { assert.ok(/401/.test(ST.pjcl.res.err)); } catch (e) { ko++; console.log('KO refus par code —', e.message); }
  calls.length = 0; reply.projectClaudeTokenDelete = { ok: true };
  const b3 = mk(SET); find(b3, (n) => n.tag === 'button' && n.text().trim() === 'Supprimer')[0].onclick(); await new Promise((r) => setTimeout(r, 20));
  try { assert.ok(calls.some((c) => c[0] === 'projectClaudeTokenDelete' && c[1].path === 'k8s-perso/perso/mon-projet')); } catch (e) { ko++; console.log('KO suppression —', e.message); }
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
