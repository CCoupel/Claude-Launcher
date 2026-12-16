// #275 (« fermeture 15 s ») : COMPORTEMENT, app.js RÉEL — un onglet fermé / détaché reste caché tant que le serveur le liste (pas de vue « ⏳ » ressuscitée), est rétabli si le serveur
// refuse, et Ouvrir lève le masquage AVANT l'appel serveur. Minuteries strictes. Usage : node detach_behavior.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8').replace(/\r/g, ''); // checkout Windows en CRLF : `.` de JS exclut \r, les regex d'une ligne ne se terminaient jamais
const grab = (re) => { const i = src.search(re); assert.ok(i >= 0, 'absent : ' + re); const one = src.slice(i, src.indexOf('\n', i)); if (/^(const|let) /.test(one) && /;\s*(\/\/.*)?$/.test(one)) return one; let d = 0; for (let k = src.indexOf('{', i); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(i, k + 1); } };
function strictT(fn) { return function () { 'use strict'; if (this !== undefined) throw new TypeError('Illegal invocation'); return fn.apply(undefined, arguments); }; }
const log = []; let reply = { ok: true }, snap = { tabs: [] }, view = 'leaders';
const ctx = {
  Date, Map, Set, S: { split: { group: [] }, get snap() { return snap; }, get view() { return view; }, set view(v) { view = v; } }, console,
  tabOrder: (paths) => paths, savedTabOrder: () => [], dropView: (p) => log.push('dropView ' + p), showView: (p) => { view = p; log.push('showView ' + p); }, renderTabs() {}, applyState: (s) => log.push('applyState'),
  projBlocked: () => '', rowOf: () => ({ name: 'p' }), execChoice() {}, envTrustBox() {}, newProject() {}, projFlash() {},
  call: async (m, a) => { log.push('call ' + m + ' detaching=' + ctx.F.detaching.has(a.path)); return m === 'closeConfirm' || m === 'forceCloseConfirm' ? reply : { tab: a.path }; },
  limitRefusal: () => null,
  callP: async (p, m, a) => { log.push('callP ' + m + ' detaching=' + ctx.F.detaching.has(p)); return { tab: p }; },
  setTimeout: strictT(setTimeout), clearTimeout: strictT(clearTimeout),
};
vm.createContext(ctx);
vm.runInContext([/const detaching = /, /const isDetaching = /, /function displayedTabs\(/, /function afterDrop\(/, /function detachTab0\(/, /async function closeHiding\(/, /function detachTab\(/, /async function openProject\(/].map(grab).join('\n') + '\nglobalThis.F = { detaching, isDetaching, displayedTabs, detachTab0, closeHiding, detachTab, openProject };', ctx);
const F = ctx.F;
let ko = 0; const check = async (n, f) => { try { log.length = 0; await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message, JSON.stringify(log)); } };
(async () => {
  await check('onglet fermé (×) : caché dès le clic, tant que le serveur le liste encore', async () => {
    snap = { tabs: [{ path: 'a' }, { path: 'b' }] }; F.detachTab('a');
    assert.strictEqual(JSON.stringify(F.displayedTabs().map((t) => t.path)), '["b"]', 'onglet a encore affiché'); assert.ok(F.isDetaching('a'));
    snap = { tabs: [{ path: 'a' }, { path: 'b' }] }; assert.ok(!F.displayedTabs().some((t) => t.path === 'a'), 'onglet ressuscité par un instantané');
  });
  await check('Ouvrir : le masquage est levé AVANT l\'appel serveur', async () => {
    F.detaching.set('a', Date.now() + 60000); await F.openProject('a');
    assert.ok(log.some((l) => l === 'callP open detaching=false'), 'masquage encore actif pendant open : ' + JSON.stringify(log)); assert.ok(!F.isDetaching('a'));
  });
  await check('Fermer confirmé : masqué tout de suite ; le serveur refuse (ok:false) → onglet rétabli', async () => {
    snap = { tabs: [{ path: 'a' }] }; reply = { ok: false, msg: 'refusé' }; await F.closeHiding('closeConfirm', 'a');
    assert.ok(!F.isDetaching('a'), 'onglet resté masqué après un refus'); assert.ok(log.includes('applyState'), 'état non réappliqué'); assert.ok(F.displayedTabs().some((t) => t.path === 'a'));
  });
  await check('Fermer confirmé accepté : reste masqué jusqu\'à la disparition côté serveur', async () => {
    snap = { tabs: [{ path: 'a' }] }; reply = { ok: true }; await F.closeHiding('forceCloseConfirm', 'a'); assert.ok(F.isDetaching('a') && !F.displayedTabs().length);
  });
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0);
})();
