// #435 (v8.2.4) : compteur « Nom (ouverts/total) » après le nom de chaque catégorie de la carte des projets. renderTree et catCounts de app.js RÉELS sous node.
// Usage : node cat_counts435.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf('function ' + name + '('); assert.ok(at >= 0, 'function ' + name + ' absente (compteur non implémenté)'); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end) + '\n'; };
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this._ih = ''; this.title = ''; this.style = { setProperty() {} }; this.dataset = {}; this.attrs = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove() {}, toggle() {}, contains: (c) => this.className.split(/\s+/).includes(c) }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', className: '', children: [], text: () => x } : x); }
  appendChild(x) { this.append(x); return x; } insertBefore(x) { this.append(x); return x; }
  setAttribute(k, v) { this.attrs[k] = v; } addEventListener() {} focus() {} scrollIntoView() {} querySelector() { return null; } querySelectorAll() { return []; } closest() { return null; }
  set innerHTML(v) { this._ih = v; } get innerHTML() { return this._ih; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(''); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const find = (n, f) => { const o = []; walk(n, (x) => { if (f(x)) o.push(x); }); return o; };
const tree = new N('div'), stub = () => new Proxy(function () {}, { get: (_, k) => (k === Symbol.toPrimitive ? () => '' : stub()), apply: () => stub() });
let visible = null; // lignes visibles (arbre replié / filtre) : null = toutes
const base = {
  console, assert, Set, Map, Object, Array, Date, Math, String, Number, JSON, Promise, Error, TypeError, RegExp, Boolean, Symbol, parseInt, isNaN, undefined,
  S: { snap: { rows: [] }, cursor: '', filter: '' }, $: (id) => (id === 'tree' ? tree : new N('x')),
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  onIdentity: () => true, visibleRows: () => visible || base.S.snap.rows.filter((r) => r.kind !== 'root'), level: (r) => r.depth || 0, isCollapsed: () => false,
  projState: () => ({ kind: '' }), tone: () => '', noBackend: () => false,
};
const ctx = new Proxy(base, { has: () => true, get: (t, k) => (k in t ? t[k] : (typeof k === 'symbol' ? undefined : stub())), set: (t, k, v) => { t[k] = v; return true; } });
vm.createContext(ctx);
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message.split('\n')[0]); } };
let renderTree, catCounts, unlistedView;
try { ({ renderTree, catCounts, unlistedView } = vm.runInContext('(function () {\n' + grab('treeRowsOf') + grab('catCounts') + grab('unlistedView') + grab('renderTree') + 'return { renderTree, catCounts, unlistedView };\n})()', ctx)); } catch (e) { console.log('KO chargement —', e.message.split('\n')[0]); process.exit(1); }
const P = (path, depth, open) => ({ kind: 'project', name: path.split('/').pop(), path, depth, open: !!open });
const C = (path, depth) => ({ kind: 'cat', name: path.split('/').pop(), path, depth });
const ROWS = (openSet) => [
  { kind: 'root', name: 'hote', path: 'hote', depth: 0 },
  C('b/alpha', 1), P('b/alpha/p1', 2, openSet.has('p1')), P('b/alpha/p2', 2, openSet.has('p2')), P('b/alpha/p3', 2, openSet.has('p3')),
  C('b/beta', 1), P('b/beta/q1', 2, openSet.has('q1')), P('b/beta/q2', 2, openSet.has('q2')),
  C('b/vide', 1),
  C('b/mere', 1), C('b/mere/fille', 2), P('b/mere/fille/r1', 3, openSet.has('r1')), P('b/mere/r2', 2, openSet.has('r2')),
];
const draw = (openSet) => { base.S.snap = { rows: ROWS(openSet) }; visible = null; renderTree(); };
const catRow = (name) => find(tree, (n) => /\brow\b/.test(n.className) && /\bcat\b/.test(n.className) && n.children.some((c) => c.className === 'name' && c.text() === name))[0];
const counter = (name) => { const r = catRow(name); assert.ok(r, 'ligne de catégorie ' + name + ' absente'); const c = find(r, (n) => /\bcatcount\b/.test(n.className || ''))[0]; return c ? c.text().trim() : null; };
check('plusieurs catégories : (ouverts/total) correct', () => { draw(new Set(['p1', 'p3', 'q1'])); assert.strictEqual(counter('alpha'), '(2/3)'); assert.strictEqual(counter('beta'), '(1/2)'); });
check('catégorie sans projet ouvert : (0/t)', () => { draw(new Set()); assert.strictEqual(counter('alpha'), '(0/3)'); assert.strictEqual(counter('beta'), '(0/2)'); });
check('catégorie sans aucun projet : (0/0), toujours affiché', () => { draw(new Set()); assert.strictEqual(counter('vide'), '(0/0)'); });
check('tous ouverts : (t/t)', () => { draw(new Set(['q1', 'q2'])); assert.strictEqual(counter('beta'), '(2/2)'); });
check('mise à jour en direct : un projet s\'ouvre puis se ferme', () => { draw(new Set(['p1'])); assert.strictEqual(counter('alpha'), '(1/3)'); draw(new Set(['p1', 'p2'])); assert.strictEqual(counter('alpha'), '(2/3)'); draw(new Set(['p2'])); assert.strictEqual(counter('alpha'), '(1/3)'); draw(new Set()); assert.strictEqual(counter('alpha'), '(0/3)'); });
check('l\'ouverture d\'un projet ne change que le compteur de SA catégorie', () => { draw(new Set()); const before = counter('beta'); draw(new Set(['p1'])); assert.strictEqual(counter('beta'), before); });
check('catégorie imbriquée : la mère compte ses descendants, la fille les siens', () => { draw(new Set(['r1', 'r2'])); assert.strictEqual(counter('fille'), '(1/1)'); assert.strictEqual(counter('mere'), '(2/2)'); draw(new Set(['r1'])); assert.strictEqual(counter('mere'), '(1/2)'); });
check('masquage / repli : le compteur est calculé sur TOUTES les lignes, pas sur les lignes visibles', () => {
  base.S.snap = { rows: ROWS(new Set(['p1', 'p2'])) }; visible = base.S.snap.rows.filter((r) => r.kind === 'cat'); renderTree(); // catégories repliées : aucun projet visible
  assert.strictEqual(counter('alpha'), '(2/3)'); assert.strictEqual(counter('beta'), '(0/2)');
  visible = [base.S.snap.rows.find((r) => r.path === 'b/alpha'), base.S.snap.rows.find((r) => r.path === 'b/alpha/p1')]; renderTree(); // filtre : un seul projet visible
  assert.strictEqual(counter('alpha'), '(2/3)');
});
check('les projets n\'ont pas de compteur ; la ligne « root » (admin) non plus', () => { draw(new Set(['p1'])); assert.strictEqual(find(tree, (n) => /\bcatcount\b/.test(n.className || '')).length, 5, 'un compteur par catégorie (5)'); assert.ok(!find(tree, (n) => /\bproject\b/.test(n.className || '') && find(n, (x) => /\bcatcount\b/.test(x.className || '')).length).length); });
check('compteur grisé (classe dim) et séparé du nom : le nom reste seul dans son élément', () => { draw(new Set(['p1'])); const r = catRow('alpha'); const c = find(r, (n) => /\bcatcount\b/.test(n.className || ''))[0]; assert.ok(/\bdim\b/.test(c.className), 'classe dim absente'); assert.strictEqual(r.children.find((x) => x.className === 'name').text(), 'alpha'); });
check('format « Nom (o/t) » : espace avant la parenthèse, aucune autre ponctuation', () => { draw(new Set(['p1'])); const c = find(catRow('alpha'), (n) => /\bcatcount\b/.test(n.className || ''))[0]; assert.ok(/^ \(\d+\/\d+\)$/.test(c.text()), JSON.stringify(c.text())); });
check('catCounts : fonction pure, mêmes résultats sur deux appels', () => { const rows = ROWS(new Set(['p1'])); assert.strictEqual(JSON.stringify(catCounts(rows)), JSON.stringify(catCounts(rows))); assert.strictEqual(JSON.stringify(catCounts(rows)['b/alpha']), JSON.stringify({ o: 1, t: 3 })); });
check('placement : le compteur suit IMMÉDIATEMENT le nom, dans la même ligne (rien entre les deux)', () => {
  draw(new Set(['p1']));
  for (const n of ['alpha', 'beta', 'vide', 'mere', 'fille']) {
    const r = catRow(n), i = r.children.findIndex((x) => x.className === 'name');
    assert.ok(i >= 0, n + ' : nom absent');
    assert.ok(/\bcatcount\b/.test(r.children[i + 1].className || ''), n + ' : le compteur ne suit pas le nom (voisin : ' + (r.children[i + 1] && r.children[i + 1].className) + ')');
  }
});
check('placement : une seule occurrence par ligne et le compteur est après le chevron et le nom, jamais avant', () => {
  draw(new Set(['p1'])); const r = catRow('alpha'); const kinds = r.children.map((x) => (/\bcatcount\b/.test(x.className || '') ? 'count' : x.className === 'name' ? 'name' : /\bchev\b/.test(x.className || '') ? 'chev' : '?'));
  assert.strictEqual(kinds.filter((k) => k === 'count').length, 1); assert.ok(kinds.indexOf('chev') < kinds.indexOf('name') && kinds.indexOf('name') < kinds.indexOf('count'), kinds.join(','));
});
check('CSS : le nom de catégorie ne grandit plus (flex 0 1 auto) ; le compteur ne grandit pas et repousse la suite (margin-right:auto)', () => {
  const css = fs.readFileSync(process.argv[2].replace(/app\.js$/, 'style.css'), 'utf8');
  const nmAll = [...css.matchAll(/\.row\.cat \.name\s*\{([^}]*)\}/g)].map((m) => m[1]).join(' '), nm = nmAll ? [0, nmAll] : null, ct = css.match(/\.row \.catcount\s*\{([^}]*)\}/);
  assert.ok(nm && /flex\s*:\s*0\s+1\s+auto/.test(nm[1]), 'règle « .row.cat .name » (flex: 0 1 auto) absente');
  assert.ok(ct && /flex\s*:\s*none/.test(ct[1]) && /margin-right\s*:\s*auto/.test(ct[1]) && /white-space\s*:\s*pre/.test(ct[1]), 'règle « .row .catcount » : ' + (ct && ct[1]));
});
check('noms spéciaux « __proto__ », « constructor », « toString » : comptés comme les autres, sans polluer les objets', () => {
  const rows = [C('b/__proto__', 1), P('b/__proto__/a', 2, true), P('b/__proto__/b', 2, false), C('__proto__', 1), P('__proto__/x', 2, true), C('constructor', 1), P('constructor/y', 2, false), C('toString', 1), P('toString/z', 2, true)];
  base.S.snap = { rows }; visible = null; renderTree();
  assert.strictEqual(counter('__proto__'), '(1/2)', 'première ligne nommée « __proto__ » (b/__proto__ : 1 ouvert sur 2)');
  assert.strictEqual(counter('constructor'), '(0/1)'); assert.strictEqual(counter('toString'), '(1/1)');
  const c = catCounts(rows); assert.strictEqual(JSON.stringify(c['__proto__']), JSON.stringify({ o: 1, t: 1 }), 'clé « __proto__ » ordinaire');
  assert.strictEqual(JSON.stringify(c['b/__proto__']), JSON.stringify({ o: 1, t: 2 }));
  assert.ok(Object.keys(c).includes('__proto__'), 'la clé « __proto__ » doit être une clé propre de l\'index'); assert.ok(c.o === undefined && c.t === undefined, 'l\'index hérite des compteurs d\'une catégorie « __proto__ »');
  assert.strictEqual(({}).t, undefined); assert.strictEqual(({}).o, undefined); assert.strictEqual(Object.prototype.t, undefined, 'prototype d\'Object pollué');
});
check('chemin « __proto__ » seul : pas d\'exception (la catégorie existe avant ses projets)', () => { assert.doesNotThrow(() => catCounts([C('__proto__', 0), P('__proto__/p', 1, true)])); });
// #463 : le décompte suit `running` (même ensemble que limits.running) ; un projet démarré mais non ouvert compte ; sans `running` : repli sur `open`
check('#463 : projet démarré non ouvert (running:true, open:false) compté dans sa catégorie', () => {
  const rows = [{ kind: 'root', name: 'k', path: 'k', depth: 0 }, C('k/claude', 1), { kind: 'project', name: 'a', path: 'k/claude/a', depth: 2, open: true, running: true }, { kind: 'project', name: 'b', path: 'k/claude/b', depth: 2, open: false, running: true }, C('k/infra', 1), { kind: 'project', name: 'c', path: 'k/infra/c', depth: 2, open: false, running: true }];
  const c = catCounts(rows); assert.strictEqual(JSON.stringify([c['k/claude'], c['k/infra']]), JSON.stringify([{ o: 2, t: 2 }, { o: 1, t: 1 }]));
  assert.strictEqual(c['k/claude'].o + c['k/infra'].o, rows.filter((r) => r.running).length, 'total = somme des catégories');
});
check('#463 : running:false même si open (non compté), repli sur open sans champ running', () => {
  const rows = [C('k/x', 0), { kind: 'project', name: 'a', path: 'k/x/a', depth: 1, open: true, running: false }, { kind: 'project', name: 'b', path: 'k/x/b', depth: 1, open: true }];
  assert.strictEqual(JSON.stringify(catCounts(rows)['k/x']), JSON.stringify({ o: 1, t: 2 }));
});
// #463 « Hors liste » : la somme des lignes = total « en marche » dans tous les cas
const unl = () => find(tree, (n) => /\bunlisted\b/.test(n.className || ''));
check('#463 : limits.unlisted = 0 ou absent → aucune ligne « Hors liste »', () => { for (const l of [undefined, {}, { unlisted: 0 }]) { base.S.snap = { rows: ROWS(new Set()), limits: l }; renderTree(); assert.strictEqual(unl().length, 0); } });
check('#463 : limits.unlisted = 2 → ligne « Hors liste (2/2) », même style que les catégories, non sélectionnable', () => {
  base.S.snap = { rows: ROWS(new Set()), limits: { running: 2, maxRunning: 5, unlisted: 2 } }; renderTree();
  const u = unl(); assert.strictEqual(u.length, 1); assert.ok(/\bcat\b/.test(u[0].className)); assert.strictEqual(u[0].dataset.path, undefined);
  assert.strictEqual(u[0].text().trim(), 'Hors liste (2/2)');
});
check('#463 : total = Σ rows[].running + limits.unlisted', () => {
  const rows = [{ kind: 'root', name: 'k', path: 'k', depth: 0 }, C('k/a', 1), { kind: 'project', name: 'x', path: 'k/a/x', depth: 2, open: false, running: true }, { kind: 'project', name: 'y', path: 'k/a/y', depth: 2, open: true, running: true }];
  const limits = { running: 3, unlisted: 1 };
  const sum = Object.values(catCounts(rows)).reduce((t, c) => t + c.o, 0) + unlistedView(limits).n;
  assert.strictEqual(sum, limits.running);
});
// #463 « Hors liste » (test-writer) : cas complémentaires
check('#463 : unlistedView — absent, 0, négatif, NaN, texte : null ; nombre valide : { n, text } (entier, « (n/n) »)', () => {
  for (const l of [undefined, null, {}, { unlisted: 0 }, { unlisted: -3 }, { unlisted: NaN }, { unlisted: 'x' }, { unlisted: null }]) assert.strictEqual(unlistedView(l), null, JSON.stringify(l));
  assert.strictEqual(JSON.stringify(unlistedView({ unlisted: 3 })), JSON.stringify({ n: 3, text: ' (3/3)' }));
  assert.strictEqual(unlistedView({ unlisted: 2.7 }).n, 2, 'entier');
  assert.strictEqual(unlistedView({ unlisted: '4' }).n, 4);
});
check('#463 : filtre actif → ligne « Hors liste » masquée ; filtre vidé → de retour', () => {
  base.S.snap = { rows: ROWS(new Set()), limits: { unlisted: 2 } }; base.S.filter = 'alpha'; renderTree(); assert.strictEqual(unl().length, 0, 'visible sous filtre');
  base.S.filter = ''; renderTree(); assert.strictEqual(unl().length, 1);
});
check('#463 : la ligne « Hors liste » est la dernière de l\'arbre, sans chemin ni chevron actif, avec son infobulle', () => {
  base.S.snap = { rows: ROWS(new Set(['p1'])), limits: { unlisted: 1 } }; renderTree();
  const u = unl()[0]; assert.strictEqual(tree.children[tree.children.length - 1], u, 'dernière ligne');
  assert.strictEqual(u.dataset.path, undefined); assert.ok(find(u, (n) => /\bchev\b/.test(n.className) && /\bnone\b/.test(n.className)).length === 1, 'chevron inactif');
  const ct = find(u, (n) => /\bcatcount\b/.test(n.className || ''))[0];
  assert.strictEqual(ct.title, 'projets démarrés ou réservés sans ligne dans l\'arbre (non découverts ou backend illisible)');
  assert.strictEqual(u.children.find((x) => x.className === 'name').text(), 'Hors liste');
});
check('#463 : « Hors liste » ne change pas le compteur des catégories ni leur nombre', () => {
  base.S.snap = { rows: ROWS(new Set(['p1'])), limits: { unlisted: 5 } }; renderTree();
  assert.strictEqual(counter('alpha'), '(1/3)'); assert.strictEqual(find(tree, (n) => /\bcatcount\b/.test(n.className || '')).length, 6, '5 catégories + Hors liste');
});
check('#463 : mode poste (lignes sans champ running) : catCounts retombe sur open, total = Σ open', () => {
  const rows = [C('h/x', 0), P('h/x/a', 1, true), P('h/x/b', 1, false), C('h/y', 0), P('h/y/c', 1, true)];
  const c = catCounts(rows); assert.strictEqual(c['h/x'].o + c['h/y'].o, 2);
});
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
