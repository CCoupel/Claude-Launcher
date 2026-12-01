// LOT-5 (#259), R4 — backend injoignable côté interface (contracts/user-backends.md §10) : alerte « backend-<nom> » orange et NON MASQUABLE (aucun ✕), mêmes DOM pour
// l'admin et l'utilisateur ; ligne d'un projet de la trace : état nommé et « depuis … ». app.js RÉEL sous node. ROUGE ATTENDU tant que R3 n'est pas livré.
// Usage : node backend_state259.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf('function ' + name + '('); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end); };
class N { constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this.style = {}; this.classList = { add: (c) => { this.className += ' ' + c; }, toggle: () => {}, contains: () => false }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', s: x, children: [] } : x); } appendChild(x) { this.append(x); return x; }
  set textContent(v) { this._tc = v; if (v === '') this.children = []; } get textContent() { return this._tc; }
  dump() { return '<' + this.tag + ' ' + this.className.trim() + '>' + this._tc + this.children.map((c) => (c.s != null ? c.s : c.dump())).join('') + '</' + this.tag + '>'; } }
const base = { version: 'Claude-Launcher-X', tpl: 't', rows: [], tabs: [], status: '', usage: [] };
function head(space, alerts) {
  const ids = {}; const $ = (id) => (ids[id] = ids[id] || new N(id));
  const ctx = { S: { snap: Object.assign({}, base, { alerts }), filter: '', quit: 0 }, $, el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; }, call: () => {}, quitText: () => '', diagBox() {}, whoSpace: space, window: {}, console };
  vm.createContext(ctx); vm.runInContext(grab('renderHead') + '\nrenderHead();', ctx);
  return ids.alerts ? ids.alerts.dump() : '';
}
let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
check('alerte backend-<nom> : orange, sans ✕, identique admin / utilisateur', () => {
  const al = [{ kind: 'backend-d', color: 'orange', text: '⚠ backend d injoignable depuis 5 min', click: false }];
  const u = head({ admin: false, login: 'alice' }, al), a = head(null, al);
  assert.ok(/orange/.test(u) && !/✕/.test(u), 'masquable ou non orange : ' + u);
  assert.strictEqual(u, a, 'DOM différent admin / utilisateur');
});
check('forbidden / degraded : même alerte non masquable', () => {
  for (const k of ['backend-d', 'backend-mon-k8s', 'backend-pool-1']) {
    const o = head({ admin: false }, [{ kind: k, color: 'orange', text: '⚠ identifiants à renouveler', click: false }]);
    assert.ok(!/✕/.test(o), k + ' masquable : ' + o);
  }
});
check('NR : une autre alerte reste masquable (✕)', () => { assert.ok(/✕/.test(head({ admin: false }, [{ kind: 'template', color: 'orange', text: 't' }]))); });
// ligne d'un projet de la trace : état nommé et « depuis … »
const fnState = grab('projState') + '\n' + grab('fmtAge');
const ctx2 = { fmtDate: (x) => String(x), Date, Math, isNaN, console };
vm.createContext(ctx2); vm.runInContext(fnState + '\nglobalThis.projState = projState;', ctx2);
const ago = (m) => new Date(Date.now() - m * 60000).toISOString();
check('projet de la trace : injoignable depuis …, état et raison dans l\'infobulle', () => {
  const st = ctx2.projState({ unreachable: { backend: 'd', state: 'unreachable', reason: 'refus de connexion', since: ago(12) } });
  assert.strictEqual(st.kind, 'unreach'); assert.ok(/depuis 12 min/.test(st.title) && /d/.test(st.title), st.title);
});
check('forbidden : « identifiants à renouveler » ; degraded : verbe nommé ; paused : en pause', () => {
  const f = ctx2.projState({ unreachable: { backend: 'd', state: 'forbidden', reason: 'identifiants à renouveler', since: ago(3) } });
  const g = ctx2.projState({ unreachable: { backend: 'd', state: 'degraded', reason: 'droits insuffisants : create statefulsets', since: ago(3) } });
  const p = ctx2.projState({ unreachable: { backend: 'd', state: 'paused', reason: 'backend en pause', since: ago(3) } });
  assert.ok(/identifiants à renouveler/.test(f.title), f.title); assert.ok(/create statefulsets/.test(g.title), g.title);
  assert.ok(/en pause/.test(p.title) && (p.icon === '⏸' || /⏸/.test(p.label + p.title)), JSON.stringify(p));
});
if (ko) { console.log(ko + ' KO'); process.exit(1); }
console.log('ok');
