// QA hotfix #387 : « Éditer en YAML » indisponible = message, jamais d'exception ; suppressions de backend/pool = confirmation intégrée (aucun confirm natif).
// settings.js RÉEL sous node (extraction à accolades, indépendante des fins de ligne). Usage : node yaml_confirm_hotfix.js settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf((src.includes('async function ' + name + '(') ? 'async function ' : 'function ') + name + '('); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end); };
const log = [];
const ctx = { ST: { project: 'k8s/p/x', page: 'backends' }, stDirty: () => false, confirm: () => { log.push('confirm natif'); return true; }, flash: (m) => log.push('flash:' + m), stErrText: (e) => e.message,
  stClose: () => log.push('close'), configEditor: async () => { log.push('editor'); if (ctx.editorFails) throw new Error('lecture impossible'); }, openSettings: async (p, pg) => { log.push('reopen:' + p + ':' + pg); }, CE: {}, accDialog: (t, b) => { const ok = []; b({ body: { appendChild() {} }, ok: (l, c, f) => ok.push(f) }); log.push('dialog:' + t); ctx.__ok = ok[0]; }, el: () => ({}) };
let refuse = true; ctx.call = async () => { if (refuse) throw new Error('configFiles : indisponible dans votre espace'); return []; };
vm.createContext(ctx);
vm.runInContext(grab('stText') + grab('stAsk') + '\nglobalThis.f = { stText, stAsk };', ctx);
let ko = 0; const check = async (n, f) => { try { await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
(async () => {
  await check('YAML indisponible : message, fenêtre gardée, éditeur non ouvert, aucune exception', async () => { log.length = 0; await ctx.f.stText('backends.yaml'); assert.deepStrictEqual(log, ['flash:⚠ Éditeur YAML : configFiles : indisponible dans votre espace']); });
  await check('YAML disponible : fenêtre fermée puis éditeur', async () => { refuse = false; log.length = 0; await ctx.f.stText('backends.yaml'); assert.deepStrictEqual(log, ['close', 'editor']); });
  await check('échec de configEditor : message et fenêtre des réglages rouverte', async () => { ctx.editorFails = true; log.length = 0; await ctx.f.stText('backends.yaml'); ctx.editorFails = false; assert.deepStrictEqual(log, ['close', 'editor', 'flash:⚠ Éditeur YAML : lecture impossible', 'reopen:k8s/p/x:backends']); });
  await check('stAsk : l\'échec de l\'action remonte à la boîte (accDialog l\'affiche) et la promesse est attendue', async () => { log.length = 0; let done = false; ctx.f.stAsk('S ?', 'Supprimer', async () => { await null; done = true; throw new Error('refusé'); }); let msg = ''; try { await ctx.__ok(); } catch (e) { msg = e.message; } assert.ok(done && msg === 'refusé'); });
  await check('stAsk : fenêtre intégrée, action exécutée au clic, aucun confirm natif', async () => { log.length = 0; let ran = 0; ctx.f.stAsk('Supprimer ?', 'Supprimer', () => ran++); assert.deepStrictEqual(log, ['dialog:Confirmation']); assert.strictEqual(ran, 0); await ctx.__ok(); assert.strictEqual(ran, 1); });
  await check('suppressions backend / kubeconfig / TLS / ssh / pool : plus de confirm()', () => { const m = src.split('\n').filter((l) => /confirm\(/.test(l) && /Supprimer (le|la|les) /.test(l)); assert.deepStrictEqual(m, []); });
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
})();
