// #260 (P9) : la sélection est celle du client (navigateur) ; l'onglet qui revient au premier plan ré-affirme la sienne ; rien n'est lu d'un autre client.
// app.js RÉEL sous node. Usage : node selection_client260.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf('function ' + name + '('); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end); };
const calls = []; const flashes = []; const ctx = { S: { cursor: 'k8s-perso/perso/site', snap: { rows: [{ kind: 'project', path: 'k8s-perso/perso/site' }, { kind: 'cat', path: 'k8s-perso/perso' }] } }, document: { visibilityState: 'visible' }, takeCards(c) { ctx.taken.push(c); }, taken: [], flash: (m) => flashes.push(m), Date, call: (m, a) => { calls.push([m, a]); return Promise.resolve({ path: a.path }); } };
vm.createContext(ctx); vm.runInContext(grab('selectionToAssert') + grab('reassertSelection') + grab('selectRefusal') + grab('onSelectReply') + '\nlet reassertAt = 0;\nglobalThis.f = { selectionToAssert, reassertSelection, selectRefusal, onSelectReply };', ctx);
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const { selectionToAssert, reassertSelection, selectRefusal, onSelectReply } = ctx.f;
check('projet sélectionné : ré-affirmé', () => assert.strictEqual(selectionToAssert('k8s-perso/perso/site', ctx.S.snap.rows), 'k8s-perso/perso/site'));
check('« new », catégorie, ligne disparue : rien', () => { for (const c of ['new', 'k8s-perso/perso', 'x/y/z', '', null]) assert.strictEqual(selectionToAssert(c, ctx.S.snap.rows), ''); });
check('retour au premier plan : un select {path}', () => { calls.length = 0; reassertSelection(); assert.strictEqual(JSON.stringify(calls), JSON.stringify([['select', { path: 'k8s-perso/perso/site' }]])); });
check('limité à un appel par 2 s', () => { calls.length = 0; reassertSelection(); assert.strictEqual(calls.length, 0); });
check('onglet masqué : aucun appel', () => { calls.length = 0; ctx.document.visibilityState = 'hidden'; reassertSelection(); assert.strictEqual(calls.length, 0); });
// forme réelle du backend (userprojects.go : refusal("", "client", msg))
const REFUS = { ok: false, code: 'client', msg: 'cookie du navigateur refusé : la sélection est suivie par navigateur, autorise le cookie cl_client du launcher' };
check('refus « client » : message du serveur en bandeau, aucune carte prise', () => { ctx.S.clientRefused = false; ctx.taken.length = 0; flashes.length = 0; onSelectReply(REFUS); assert.strictEqual(flashes.length, 1); assert.ok(/^⚠ cookie du navigateur refusé/.test(flashes[0])); assert.strictEqual(ctx.taken.length, 0); assert.strictEqual(ctx.S.clientRefused, true); });
check('refus « client » : pas de ré-affirmation automatique (aucune boucle)', () => { ctx.document.visibilityState = 'visible'; calls.length = 0; reassertSelection(); assert.strictEqual(calls.length, 0); });
check('autre refus (limit-…) : pas pris pour un refus « client »', () => { assert.strictEqual(selectRefusal({ ok: false, code: 'limit-running', msg: 'x' }), ''); assert.strictEqual(selectRefusal({ path: 'a' }), ''); assert.strictEqual(selectRefusal(null), ''); });
check('une sélection qui réussit lève l\'arrêt et prend la carte', () => { ctx.taken.length = 0; onSelectReply({ path: 'k8s-perso/perso/site', name: 'site' }); assert.strictEqual(ctx.S.clientRefused, false); assert.strictEqual(ctx.taken.length, 1); });
check('la sélection locale n\'est remplacée par `selected` que si sa ligne a disparu', () => assert.ok(/if \(!S\.cursor \|\| \(S\.cursor !== 'new' && !s\.rows\.find\(\(r\) => r\.path === S\.cursor\)\)\) S\.cursor = s\.selected/.test(src) && /if \(c\.path === S\.cursor\) \{ S\.cards = c;/.test(src)));
check('aucune sélection en localStorage', () => assert.ok(!/(prefs|store)\.set\('(cursor|selected|sel)/.test(src)));
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
