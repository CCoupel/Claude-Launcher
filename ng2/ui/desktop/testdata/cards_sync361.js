// #361 : les cartes (panneau État) suivent l'arbre — projet supprimé, état arrêté/en marche changé. Usage : node cards_sync361.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(sig) {
  const at = src.indexOf(sig); if (at < 0) { console.log('KO : ' + sig + ' absente'); process.exit(1); }
  const open = src.indexOf('{', src.indexOf(')', at)); let d = 0;
  for (let k = open; k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
const ctx = { S: { cards: null } }; vm.createContext(ctx);
vm.runInContext('const cardsCache = {}; const cardsStamp = {}, cardsPending = new Set();\n' + grab('function cardsSync(') + '\nglobalThis.t = { cardsSync, cardsCache, cardsStamp };', ctx);
const { cardsSync, cardsCache, cardsStamp } = ctx.t;
let ko = 0; const check = (n, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const row = (path, stopped) => ({ path, stopped: !!stopped });
check('projet supprimé : cache et cartes affichées retirés', () => {
  cardsCache.a = { path: 'a' }; cardsCache.b = { path: 'b' }; ctx.S.cards = cardsCache.a;
  cardsSync([row('a'), row('b')], 'a'); assert.ok(ctx.S.cards && ctx.S.cards.path === 'a');
  cardsSync([row('b')], 'b'); assert.ok(!('a' in cardsCache), 'cache purgé'); assert.strictEqual(ctx.S.cards, null, 'cartes du projet supprimé retirées'); assert.ok('b' in cardsCache);
});
check('état arrêté ↔ en marche changé : cache invalidé, projet sélectionné à relire ; sans changement : rien', () => {
  cardsCache.c = { path: 'c' }; ctx.S.cards = cardsCache.c;
  assert.strictEqual(cardsSync([row('c', true)], 'c'), '', 'premier instantané : référence posée'); assert.strictEqual(cardsSync([row('c', true)], 'c'), '', 'inchangé'); assert.ok('c' in cardsCache);
  assert.strictEqual(cardsSync([row('c', false)], 'c'), 'c', 'passé en marche : relire'); assert.ok(!('c' in cardsCache));
  cardsCache.d = { path: 'd' }; cardsSync([row('d', false)], 'c'); assert.strictEqual(cardsSync([row('d', true)], 'c'), '', 'autre projet que le sélectionné : cache vidé, rien à relire maintenant'); assert.ok(!('d' in cardsCache));
});
check('câblage : appelé à chaque instantané, une lecture à la fois', () => { for (const re of [/cardsSync\(s\.rows, S\.cursor\)/, /!cardsPending\.has\(p\)/, /call\('cardsFor', \{ path: p \}\)/]) assert.ok(re.test(src), String(re)); });
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
