// #448 (review LOT-3, M1 et M2) : le bandeau d'étapes du ⟳ n'est pas effacé quand une étape finit en err. onRefresh et refreshProject de app.js RÉELS sous node.
// M1 : ok:true + warning (étapes err) → le bandeau reste ; ok:true sans erreur → il est retiré.
// M2 : refus ok:false après un évènement `done` avec err (backend injoignable) → le bandeau reçu (msg, readAt) reste ; un refus « recent » rend le bandeau précédent.
// Usage : node refresh448_band.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name, kw) => { const at = src.indexOf((kw || 'function ') + name + '('); assert.ok(at >= 0, 'fonction ' + name + ' absente'); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end) + '\n'; };
const PATH = 'd/cat/proj';
let clock = 1800000000000; // horloge locale simulée (ms) : le test la décale à volonté, le décompte ne doit pas en dépendre
const FakeDate = { now: () => clock };
let onCall = null; // réponse (et évènements émis pendant l'appel) du prochain `call`
const base = {
  console, assert, Set, Map, Object, Array, Date: FakeDate, Math, String, Number, JSON, Promise, Error, parseInt, isNaN, undefined, setTimeout,
  S: { cursor: '', snap: { rows: [] }, views: {}, split: {} }, refreshBands: {}, refreshUntil: {}, cardsCache: {}, REFRESH_IDS: ['ctr', 'git', 'github', 'resume', 'claude', 'display'],
  onIdentity: () => true, rowOf: () => ({ name: 'proj', path: PATH, stopped: false }), projBlocked: () => '', refreshLeft: () => 0, limitRefusal: () => null,
  detaching: new Map(), notifyChanges() {}, reattachedTabs: () => [], treeShift: () => 0, attnSync() {}, flashBrief() {}, projFlash() {}, refreshTick() {}, renderCards() {}, showLimitRefusal() {}, onSelectReply() {}, takeCards() {},
  call: async (m) => (m === 'refreshProject' ? onCall() : {}),
};
const ctx = new Proxy(base, { has: () => true, get: (t, k) => (k in t ? t[k] : undefined), set: (t, k, v) => { t[k] = v; return true; } });
vm.createContext(ctx);
let onRefresh, refreshProject, refreshLeft, applyState;
try { ({ onRefresh, refreshProject, refreshLeft, applyState } = vm.runInContext('(function () {\n' + grab('onRefresh') + grab('refreshProject', 'async function ') + grab('refreshLeft') + grab('applyState') + 'return { onRefresh, refreshProject, refreshLeft, applyState };\n})()', ctx)); } catch (e) { console.log('KO chargement —', e.message.split('\n')[0]); process.exit(1); }
let ko = 0;
const check = async (n, f) => { try { base.refreshBands = {}; base.refreshUntil = {}; await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message.split('\n')[0]); } };
const STEPS = (ctr, rest) => ['start', 'ctr', 'git', 'github', 'resume', 'claude', 'display'].map((id) => ({ id, state: id === 'ctr' ? ctr : (rest || 'ok'), ...(id === 'ctr' && ctr === 'err' ? { msg: 'backend injoignable', readAt: 1800000000 } : {}) }));
const evDone = (steps, msg) => ({ path: PATH, steps, done: true, msg: msg || '' });

(async () => {
  await check('M1 : ok:true + warning, étape resume en err : le bandeau d\'erreur reste affiché', async () => {
    const steps = STEPS('ok'); steps[4] = { id: 'resume', state: 'err', msg: 'lecture impossible', readAt: 1800000000 };
    onCall = () => { onRefresh(evDone(steps)); return { ok: true, started: false, steps: ['state'], warning: 'certaines méta-données n\'ont pas pu être relues' }; };
    await refreshProject(PATH);
    const b = base.refreshBands[PATH];
    assert.ok(b, 'bandeau supprimé : la cause de l\'étape en err n\'est plus visible');
    assert.ok(b.steps.some((s) => s.state === 'err' && s.id === 'resume' && s.msg), 'étape err sans sa cause');
  });
  await check('M1 : ok:true sans aucune erreur : le bandeau est retiré', async () => {
    onCall = () => { onRefresh(evDone(STEPS('ok'))); return { ok: true, started: false, steps: ['state'] }; };
    await refreshProject(PATH);
    assert.ok(!base.refreshBands[PATH], 'bandeau resté alors que tout est ok');
  });
  await check('M2 : refus ok:false après un évènement done avec ctr en err : le bandeau reçu (msg, readAt) est conservé', async () => {
    const steps = STEPS('err', 'err');
    onCall = () => { onRefresh(evDone(steps, 'backend injoignable')); return { ok: false, msg: 'backend injoignable' }; };
    await refreshProject(PATH);
    const b = base.refreshBands[PATH];
    assert.ok(b && b.done, 'bandeau supprimé ou recréé non terminé');
    const c = b.steps.find((s) => s.id === 'ctr');
    assert.strictEqual(c && c.state, 'err'); assert.strictEqual(c.msg, 'backend injoignable', 'msg perdu'); assert.strictEqual(c.readAt, 1800000000, 'readAt perdu');
    assert.strictEqual(b.steps.length, 7, 'bandeau recréé à ' + b.steps.length + ' étapes');
  });
  await check('M2 : refus ok:false sans évènement (recent) : le bandeau précédent est rendu, le décompte posé', async () => {
    base.refreshBands[PATH] = { name: 'proj', steps: STEPS('ok'), done: true, msg: '' };
    const prev = base.refreshBands[PATH];
    onCall = () => ({ ok: false, code: 'recent', retryIn: 12, msg: 'relu il y a 18 s — à nouveau dans 12 s' });
    await refreshProject(PATH);
    assert.strictEqual(base.refreshBands[PATH], prev);
    assert.ok(base.refreshUntil[PATH] > Date.now(), 'décompte non posé');
  });
  await check('M2 : refus ok:false sans évènement ni bandeau précédent : aucun bandeau résiduel', async () => {
    onCall = () => ({ ok: false, msg: 'projet introuvable' });
    await refreshProject(PATH);
    assert.ok(!base.refreshBands[PATH]);
  });

  // ── décompte du ⟳ : part du `retryIn` reçu (ligne du projet ou réponse « recent »), jamais d'une comparaison de `refreshedAt` avec l'horloge du client ──
  const state = (rows) => { try { applyState({ rows, tabs: [] }); } catch (e) { /* la suite de applyState (rendu) n'est pas simulée : seule la pose de l'échéance est testée */ } };
  for (const [nom, t0] of [['horloge locale normale', 1800000000000], ['horloge locale en retard de 3 h', 1800000000000 - 3 * 3600 * 1000], ['horloge locale en avance de 2 j', 1800000000000 + 2 * 86400 * 1000]]) {
    await check('décompte (' + nom + ') : ligne retryIn:18 → 18 s, puis 8 s, puis 0 (⟳ redevenu actif)', async () => {
      clock = t0; state([{ path: PATH, retryIn: 18, refreshedAt: 1800000000 - 12 }]);
      assert.strictEqual(refreshLeft(PATH), 18);
      clock = t0 + 10000; assert.strictEqual(refreshLeft(PATH), 8);
      clock = t0 + 18000; assert.strictEqual(refreshLeft(PATH), 0, 'le bouton doit redevenir actif à 0');
      clock = t0 + 40000; assert.strictEqual(refreshLeft(PATH), 0);
    });
  }
  await check('décompte : une ligne avec seulement refreshedAt (récent ou non) et sans retryIn → 0', async () => {
    clock = 1800000000000; state([{ path: PATH, refreshedAt: 1800000000 - 1 }]); assert.strictEqual(refreshLeft(PATH), 0);
    state([{ path: PATH, refreshedAt: 1800000000 + 3600 }]); assert.strictEqual(refreshLeft(PATH), 0, 'refreshedAt ne doit jamais être comparé à Date.now()');
    state([{ path: PATH, retryIn: 0, refreshedAt: 1800000000 }]); assert.strictEqual(refreshLeft(PATH), 0);
  });
  await check('décompte : l\'instantané suivant sans retryIn ne remet pas à 18 ni à 0 — l\'échéance posée court jusqu\'à 0', async () => {
    clock = 1800000000000; state([{ path: PATH, retryIn: 18 }]);
    clock += 5000; state([{ path: PATH, refreshedAt: 1800000000 }]); assert.strictEqual(refreshLeft(PATH), 13);
    clock += 13000; state([{ path: PATH }]); assert.strictEqual(refreshLeft(PATH), 0);
  });
  await check('décompte : un autre projet n\'est pas grisé par le délai du premier', async () => {
    clock = 1800000000000; state([{ path: PATH, retryIn: 18 }, { path: 'd/cat/autre' }]);
    assert.strictEqual(refreshLeft(PATH), 18); assert.strictEqual(refreshLeft('d/cat/autre'), 0);
  });
  await check('décompte : réponse « recent » (retryIn:12) → 12 s depuis la réception, indépendant de l\'horloge', async () => {
    clock = 1800000000000 - 7 * 3600 * 1000; base.refreshBands[PATH] = { name: 'proj', steps: STEPS('ok'), done: true, msg: '' };
    onCall = () => ({ ok: false, code: 'recent', retryIn: 12, msg: 'relu il y a 18 s — à nouveau dans 12 s' });
    await refreshProject(PATH);
    assert.strictEqual(refreshLeft(PATH), 12); clock += 12000; assert.strictEqual(refreshLeft(PATH), 0);
  });
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
