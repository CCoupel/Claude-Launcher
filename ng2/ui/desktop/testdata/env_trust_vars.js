// #285 : boîte d'approbation de l'environnement — section « Variables d'environnement » (nom, valeur, origine, « refusée ») et compteur dans le résumé de risque
// (jamais « 0 commande » trompeur) ; même fonction pour l'admin et l'utilisateur. app.js RÉEL. Usage : node env_trust_vars.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (sig) => { const at = src.indexOf(sig); let d = 0; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); } };
const code = [grab('function safeText('), grab('function trustRows('), src.slice(src.indexOf('const trustNote'), src.indexOf('};', src.indexOf('const trustNote')) + 2)].join('\n');
const ctx = {}; vm.createContext(ctx); vm.runInContext(code + '\nglobalThis.F = { trustRows, trustNote };', ctx);
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const info = { spec: { env: [{ name: 'FOO', value: 'bar', from: 'projet' }, { name: 'MODE', value: 'x', from: 'template' }, { name: 'NODE_OPTIONS', value: '--inspect', from: 'projet', refused: 'liste sensible' }] }, risk: { env: 3 } };
check('section Variables : nom, valeur, origine, refusée', () => {
  const r = ctx.F.trustRows(info).find((x) => x.label === 'Variables d\'environnement'); assert.ok(r, 'section absente');
  assert.strictEqual(JSON.stringify(r.items), JSON.stringify(['FOO=bar (projet)', 'MODE=x (template)', 'NODE_OPTIONS=--inspect (projet) — refusée : liste sensible']));
  assert.strictEqual(r.tone, 'err');
});
check('sans refus : ton d\'avertissement', () => { const r = ctx.F.trustRows({ spec: { env: [{ name: 'A', value: '1', from: 'projet' }] } }).find((x) => x.label === 'Variables d\'environnement'); assert.strictEqual(r.tone, 'warn'); });
check('valeur d\'un secret reconnu : jamais affichée (nom seulement)', () => { const r = ctx.F.trustRows({ spec: { env: [{ name: 'TOKEN', from: 'projet', refused: 'ressemble à un secret' }] } }).find((x) => x.label === 'Variables d\'environnement'); assert.strictEqual(r.items[0], 'TOKEN (projet) — refusée : ressemble à un secret'); });
check('compteur de risque : « 3 variables d\'environnement », jamais rien', () => { assert.ok(/3 variables d'environnement/.test(ctx.F.trustNote(info))); assert.ok(/1 variable d'environnement/.test(ctx.F.trustNote({ risk: { env: 1 } }))); assert.strictEqual(ctx.F.trustNote({ risk: {} }), ''); });
check('texte nettoyé (caractères de contrôle)', () => { const r = ctx.F.trustRows({ spec: { env: [{ name: 'A', value: 'x\u001b[31m', from: 'projet' }] } }).find((x) => x.label === 'Variables d\'environnement'); assert.ok(!/\u001b/.test(r.items[0])); });
check('sans variables : aucune section', () => assert.ok(!ctx.F.trustRows({ spec: {} }).some((x) => x.label === 'Variables d\'environnement')));
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
