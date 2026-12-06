// #351 (LOT-6.2) : transport.call — réponses non JSON classées AVANT json() ; jamais « Unexpected token '<' ». app.js RÉEL (le bloc `transport`) sous node.
// Usage : node transport351.js app.js
const fs = require('fs'), vm = require('vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
let a = src.indexOf('// ── Réponses de /api/call'); const tp = src.indexOf('const transport = (() => {'); if (a < 0 || a > tp) a = tp; // les aides de classement précèdent le bloc transport
const b = src.indexOf('\n})();', tp);
if (tp < 0 || b < 0) { console.log('KO bloc transport introuvable dans app.js'); process.exit(1); }
const block = src.slice(a, b + 6);
const SESSION_MSG = 'session expirée — rouvrir le lien d\'accès', DENIED_MSG = 'accès refusé';
const log = { lost: 0, denied: 0, tree: 0, fetches: 0 };
const mk = (status, ct, body, extra) => ({ status, ok: status >= 200 && status < 300, redirected: false, headers: { get: (k) => (k.toLowerCase() === 'content-type' ? ct : (extra && extra[k]) || null) },
  json: async () => JSON.parse(body), text: async () => body, ...(extra && extra.res) });
let next;
const ctx = { window: {}, fetch: async () => { log.fetches++; return log.fetches > 1 ? mk(200, 'application/json', '{"result":{}}') : next; }, applyInit() {}, SESSION_MSG, DENIED_MSG, sessionLost: () => { log.lost++; }, accessDenied: () => { log.denied++; },
  refreshTree: () => { log.tree++; }, startFlow() {}, flowEnv() {}, console };
vm.createContext(ctx);
vm.runInContext(block + '\nglobalThis.__call = transport.call;', ctx);
const MSG5 = (n) => 'Le serveur n\'a pas répondu à temps (HTTP ' + n + '). L\'action a peut-être abouti : vérifie avant de réessayer.';
const MSGX = (n) => 'Réponse inattendue du serveur (HTTP ' + n + ') : réessaie ; si cela continue, recharge la page.';
let ko = 0;
const t = async (name, res, want, wantLost, relire) => {
  log.lost = 0; log.fetches = 0; next = res; let got = null;
  try { got = { ok: await ctx.__call('m', {}) }; } catch (e) { got = { err: e.message }; }
  const fails = [];
  if (want && want.err !== undefined && got.err !== want.err) fails.push('message ' + JSON.stringify(got) + ' ≠ ' + JSON.stringify(want.err));
  if (want && want.ok !== undefined && got.ok !== want.ok) fails.push('résultat ' + JSON.stringify(got));
  if (got.err && /Unexpected token|JSON/.test(got.err)) fails.push('erreur d\'analyse JSON affichée : ' + got.err);
  await new Promise((r) => setTimeout(r, 10));
  if (relire !== undefined && (log.fetches > 1) !== relire) fails.push('arbre ' + (log.fetches > 1 ? 'relu' : 'non relu') + ' (appels fetch : ' + log.fetches + ')');
  if (wantLost !== undefined && (log.lost > 0) !== wantLost) fails.push('sessionLost ' + (log.lost > 0 ? 'appelé' : 'non appelé'));
  if (fails.length) { ko++; console.log('KO', name, '—', fails.join(' ; ')); }
};
(async () => {
  await t('json ok', mk(200, 'application/json; charset=utf-8', '{"result":42}'), { ok: 42 }, false);
  await t('json error', mk(200, 'application/json', '{"error":"boum"}'), { err: 'boum' }, false);
  await t('401', mk(401, 'application/json', '{}'), { err: SESSION_MSG }, true);
  await t('HTML 200 (page de connexion du proxy)', mk(200, 'text/html; charset=utf-8', '<!doctype html><html>login</html>'), { err: SESSION_MSG }, true);
  const red = mk(200, 'text/html', '<html>login</html>'); red.redirected = true;
  await t('redirection suivie', red, { err: SESSION_MSG }, true);
  for (const n of [502, 503, 504]) await t('HTTP ' + n + ' HTML', mk(n, 'text/html', '<html>Gateway Time-out</html>'), { err: MSG5(n) }, false, true);
  await t('HTTP 504 corps vide', mk(504, '', ''), { err: MSG5(504) }, false, true);
  await t('HTTP 500 HTML', mk(500, 'text/html', '<html>oops</html>'), { err: MSGX(500) }, false, false);
  await t('HTTP 404 texte', mk(404, 'text/plain', 'not found'), { err: MSGX(404) }, false);
  await t('200 texte brut', mk(200, 'text/plain', 'ok'), { err: MSGX(200) }, false);
  if (ko) process.exit(1);
  console.log('OK');
})();
