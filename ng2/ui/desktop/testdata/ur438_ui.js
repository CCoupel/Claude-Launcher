// #438 (v8.2.4, LOT-3) : interface des ressources et de l'utilisateur hérités (contracts/user-resources.md §5, §9, M1 A). settings.js et le bloc « restart » d'app.js RÉELS sous node.
// Usage : node ur438_ui.js settings.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this._ih = ''; this.title = ''; this.style = {}; this.dataset = {}; this.disabled = false; this.value = '';
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove() {}, toggle() {}, contains: (c) => this.className.split(' ').includes(c) }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', children: [], text: () => x } : x); }
  appendChild(x) { this.append(x); return x; }
  addEventListener() {} focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; } setAttribute() {}
  set innerHTML(v) { this._ih = v; this.usedInner = true; } get innerHTML() { return this._ih; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(''); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const usesInner = (n) => { let u = false; walk(n, (x) => { if (x.usedInner) u = true; }); return u; };
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [], getElementById: () => null }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; }, $: () => new N('x'),
  r1Gate: (b, m) => { b.r1 = m; return b; }, flash() {}, openModal() {}, closeModal() {}, S: { snap: { rows: [] } }, isWebClient: () => true, canReveal: () => false,
  whoSpace: { administration: false }, adminCaps: () => false, whoUser: { login: 'alice' }, whoAccess: { mode: 'proxy' }, transport: { call: async () => ({}) },
};
vm.createContext(ctx);
const app = fs.readFileSync(process.argv[3], 'utf8');
const a = app.indexOf('const RESTART_CAUSES'), z = app.indexOf('// raison d\'un projet qu\'on ne peut ni ouvrir');
assert.ok(a > 0 && z > a, 'bloc « restart » absent de app.js (notice non implémentée)');
vm.runInContext(app.slice(a, z), ctx);
const names = ['ST', 'urNorm', 'urProblems', 'urRunAs', 'urUidChanged', 'urSet', 'urGet', 'urRestartBanner', 'pjRestartBanner', 'urUidOK'];
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = {' + names.map((n) => n + ': typeof ' + n + ' === "undefined" ? null : ' + n).join(',') + ', restartChanges, restartTitle };', ctx);
const T = ctx.__t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message.split('\n')[0]); } };
for (const n of names) check('fonction ' + n + ' présente', () => assert.ok(T[n], n + ' absente de settings.js'));

// ── notice : textes, causes, infobulle ──
const rs = { causes: ['user', 'owner'], changes: [{ field: 'memLimit', from: '4Gi', to: '8Gi' }, { field: 'runAs', from: '2000:2000', to: '1000:1000' }] };
check('changements « champ ancien → nouveau »', () => {
  const c = T.restartChanges(rs);
  assert.strictEqual(c[0].text, 'mémoire limite 4Gi → 8Gi');
  assert.strictEqual(c[1].text, 'utilisateur 2000:2000 → 1000:1000');
});
check('valeur vide = « aucun »', () => assert.strictEqual(T.restartChanges({ changes: [{ field: 'cpus', from: '', to: '4' }] })[0].text, 'CPU aucun → 4'));
check('infobulle : causes nommées et action', () => {
  const t = T.restartTitle(rs);
  for (const w of ['À redémarrer', 'Mes paramètres', 'changement d\'utilisateur', 'Arrêter puis Ouvrir']) assert.ok(t.includes(w), w + ' absent : ' + t);
});
check('notice absente = rien', () => { assert.strictEqual(T.restartChanges(null).length, 0); assert.strictEqual(T.restartChanges({}).length, 0); });
check('bandeau de la page du projet : null sans notice', () => assert.strictEqual(T.pjRestartBanner(null), null));
check('bandeau : changements, causes, action', () => {
  const b = T.pjRestartBanner(rs), t = b.text();
  for (const w of ['À redémarrer', 'mémoire limite 4Gi → 8Gi', 'Arrêter', 'Ouvrir']) assert.ok(t.includes(w), w + ' absent : ' + t);
});
check('bandeau : projets bloqués nommés seulement pour la cause owner', () => {
  const withB = T.pjRestartBanner({ causes: ['owner'], changes: [{ field: 'runAs', from: '2000:2000', to: '1000:1000' }], blocks: ['cat/autre'] }).text();
  assert.ok(withB.includes('cat/autre') && withB.includes('ne peuvent pas démarrer'), withB);
  const noB = T.pjRestartBanner({ causes: ['user'], changes: [{ field: 'memory', from: '4g', to: '8g' }], blocks: ['cat/autre'] }).text();
  assert.ok(!noB.includes('cat/autre'), noB);
});
check('aucune valeur du serveur injectée en HTML', () => {
  const evil = { causes: ['user'], changes: [{ field: 'memory', from: '<img src=x onerror=alert(1)>', to: '"><script>x</script>' }] };
  assert.ok(!usesInner(T.pjRestartBanner(evil)), 'innerHTML utilisé');
  assert.ok(T.restartTitle(evil).includes('<img'), 'la valeur est du texte (title)');
});
check('bandeau après enregistrement : liste, aucune liste vide', () => {
  assert.strictEqual(T.urRestartBanner([]), null);
  assert.strictEqual(T.urRestartBanner(undefined), null);
  const t = T.urRestartBanner([{ project: 'd/cat/p1', backend: 'd' }, { project: 'd/cat/p2' }]).text();
  assert.ok(t.includes('2 projets en marche') && t.includes('d/cat/p1 (d)') && t.includes('d/cat/p2') && t.includes('Arrêter puis Ouvrir'), t);
  assert.ok(T.urRestartBanner([{ project: 'x/y/z' }]).text().includes('1 projet en marche'));
});

// ── brouillon des défauts : validation locale, normalisation, détection du changement d'uid ──
check('uid : jamais 0, borné, uid et gid ensemble', () => {
  const bad = (ra) => T.urProblems({ run_as: ra }).length;
  assert.ok(bad({ uid: '0', gid: '1000' }) > 0, 'uid 0'); assert.ok(bad({ uid: '1000', gid: '0' }) > 0, 'gid 0');
  assert.ok(bad({ uid: '4294967295', gid: '1' }) > 0, 'hors borne'); assert.ok(bad({ uid: 'abc', gid: '1' }) > 0, 'texte');
  assert.ok(bad({ uid: '1000', gid: '' }) > 0, 'gid manquant'); assert.ok(bad({ uid: '-5', gid: '1' }) > 0, 'négatif');
  assert.strictEqual(bad({ uid: '1000', gid: '1000' }), 0); assert.strictEqual(bad({ uid: '', gid: '' }), 0); assert.strictEqual(T.urProblems({}).length, 0);
});
check('normalisation : seuls les champs renseignés partent', () => {
  const d = { resources: {}, run_as: { uid: '', gid: '' } };
  T.urSet(d, 'container', 'memory', '8g'); T.urSet(d, 'container', 'cpus', '  ');
  assert.deepStrictEqual(JSON.parse(JSON.stringify(T.urNorm(d))), { resources: { container: { memory: '8g' } } });
  T.urSet(d, 'pod', 'limits.cpu', '4');
  assert.strictEqual(T.urNorm(d).resources.pod.limits.cpu, '4');
  assert.deepStrictEqual(JSON.parse(JSON.stringify(T.urNorm({}))), {});
  T.urSet(d, 'container', 'memory', ''); assert.ok(!T.urNorm(d).resources || !T.urNorm(d).resources.container, 'champ vidé : retiré');
});
check('changement d\'uid détecté (confirmation requise) seulement quand l\'uid change', () => {
  T.ST.orig = { defaults: { run_as: { uid: 1000, gid: 1000 } } }; T.ST.draft = { defaults: { run_as: { uid: '1000', gid: '1000' } } };
  assert.strictEqual(T.urUidChanged(), false);
  T.ST.draft = { defaults: { run_as: { uid: '1500', gid: '1000' } } }; assert.strictEqual(T.urUidChanged(), true);
  T.ST.draft = { defaults: {} }; assert.strictEqual(T.urUidChanged(), true, 'uid retiré = changement');
  T.ST.orig = { defaults: {} }; assert.strictEqual(T.urUidChanged(), false);
  T.ST.draft = { defaults: { resources: { container: { memory: '8g' } } } }; assert.strictEqual(T.urUidChanged(), false, 'la mémoire seule ne demande pas de confirmation d\'uid');
});
if (ko) { console.log(ko + ' KO'); process.exit(1); }
console.log('OK');
