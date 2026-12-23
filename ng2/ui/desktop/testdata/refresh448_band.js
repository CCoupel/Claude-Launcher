// #448 (review LOT-3, M1 et M2) : le bandeau d'étapes du ⟳ n'est pas effacé quand une étape finit en err. onRefresh et refreshProject de app.js RÉELS sous node.
// M1 : ok:true + warning (étapes err) → le bandeau reste ; ok:true sans erreur → il est retiré.
// M2 : refus ok:false après un évènement `done` avec err (backend injoignable) → le bandeau reçu (msg, readAt) reste ; un refus « recent » rend le bandeau précédent.
// Usage : node refresh448_band.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name, kw) => { const at = src.indexOf((kw || 'function ') + name + '('); assert.ok(at >= 0, 'fonction ' + name + ' absente'); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end) + '\n'; };
const PATH = 'd/cat/proj';
let onCall = null; // réponse (et évènements émis pendant l'appel) du prochain `call`
const base = {
  console, assert, Set, Map, Object, Array, Date, Math, String, Number, JSON, Promise, Error, parseInt, isNaN, undefined, setTimeout,
  S: { cursor: '', snap: { rows: [] } }, refreshBands: {}, refreshUntil: {}, cardsCache: {}, REFRESH_IDS: ['ctr', 'git', 'github', 'resume', 'claude', 'display'],
  onIdentity: () => true, rowOf: () => ({ name: 'proj', path: PATH, stopped: false }), projBlocked: () => '', refreshLeft: () => 0, limitRefusal: () => null,
  flashBrief() {}, projFlash() {}, refreshTick() {}, renderCards() {}, showLimitRefusal() {}, onSelectReply() {}, takeCards() {},
  call: async (m) => (m === 'refreshProject' ? onCall() : {}),
};
const ctx = new Proxy(base, { has: () => true, get: (t, k) => (k in t ? t[k] : undefined), set: (t, k, v) => { t[k] = v; return true; } });
vm.createContext(ctx);
let onRefresh, refreshProject;
try { ({ onRefresh, refreshProject } = vm.runInContext('(function () {\n' + grab('onRefresh') + grab('refreshProject', 'async function ') + 'return { onRefresh, refreshProject };\n})()', ctx)); } catch (e) { console.log('KO chargement —', e.message.split('\n')[0]); process.exit(1); }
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
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
