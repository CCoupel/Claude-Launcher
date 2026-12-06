// #351 : classement des réponses de /api/call avant lecture du corps — jamais « Unexpected token '<' ». Usage : node transport351.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(sig) {
  const at = src.indexOf(sig); if (at < 0) { console.log('KO : ' + sig + ' absente'); process.exit(1); }
  const open = src.indexOf('{', src.indexOf(')', at)); let d = 0;
  for (let k = open; k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
const consts = src.split('\n').filter((l) => /^const (TIMEOUT_MSG|OTHER_MSG) = /.test(l)).join('\n');
let inits = 0; const ctx = { applyInit() {}, transport: { call() { inits++; return Promise.reject(new Error('504')); } } }; vm.createContext(ctx);
vm.runInContext('let treeRefreshing = false;\n' + grab('function refreshTreeQuietly(') + '\n' + consts + '\n' + grab('function classifyResponse(') + '\n' + grab('function transportError(') + '\nglobalThis.t = { refreshTreeQuietly, classifyResponse, transportError, TIMEOUT_MSG, OTHER_MSG };', ctx);
const { refreshTreeQuietly, classifyResponse: C, transportError, TIMEOUT_MSG, OTHER_MSG } = ctx.t;
let ko = 0, chain = Promise.resolve(); const check = (n, fn) => { chain = chain.then(async () => { try { await fn(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } }); };
check('JSON 200 : lu', () => assert.strictEqual(C(200, false, 'application/json; charset=utf-8').kind, 'ok'));
check('HTML en 200 (page de connexion) : session', () => assert.strictEqual(C(200, false, 'text/html; charset=utf-8').kind, 'session'));
check('redirection suivie : session', () => { assert.strictEqual(C(200, true, 'text/html').kind, 'session'); assert.strictEqual(C(200, true, 'application/json').kind, 'session'); });
check('502/503/504 : délai, message exact, même avec un corps HTML', () => { for (const n of [502, 503, 504]) { const c = C(n, false, 'text/html'); assert.strictEqual(c.kind, 'timeout'); assert.strictEqual(c.msg, "Le serveur n'a pas répondu à temps (HTTP " + n + "). L'action a peut-être abouti : vérifie avant de réessayer."); } });
check('autre statut non JSON : réponse inattendue', () => { const c = C(500, false, 'text/plain'); assert.strictEqual(c.kind, 'other'); assert.strictEqual(c.msg, 'Réponse inattendue du serveur (HTTP 500) : réessaie ; si cela continue, recharge la page.'); });
check('200 sans Content-Type : réponse inattendue', () => assert.strictEqual(C(200, false, null).kind, 'other'));
check('aucun message ne contient « Unexpected token » ni « JSON »', () => { for (const m of [TIMEOUT_MSG(504), OTHER_MSG(500)]) assert.ok(!/Unexpected|JSON|<!DOCTYPE/i.test(m)); });
check('erreur de transport étiquetée', () => assert.strictEqual(transportError('timeout', 'x').transport, 'timeout'));
check('relecture de l\'arbre : une à la fois, pas de boucle sur sa propre erreur (504 de init)', async () => {
  // l'erreur de la relecture ne la relance pas : simulation du chemin transport.call('init') -> 504 -> (method === 'init') pas de nouvelle relecture
  inits = 0; refreshTreeQuietly(); refreshTreeQuietly(); refreshTreeQuietly(); await new Promise((r) => setTimeout(r, 10));
  assert.strictEqual(inits, 1, 'trois demandes simultanées = une relecture'); refreshTreeQuietly(); await new Promise((r) => setTimeout(r, 10)); assert.strictEqual(inits, 2, 'libérée après la fin');
});
check('transport : la relecture « init » ne se relance pas elle-même', () => { assert.ok(/c\.kind === 'timeout' && method !== 'init'\) refreshTreeQuietly\(\)/.test(src)); });
chain.then(() => { if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); });
