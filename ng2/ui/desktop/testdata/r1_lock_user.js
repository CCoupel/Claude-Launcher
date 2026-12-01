// #281 GATE cycle 2 : « non modifiable par l'utilisateur ». r1Lock (app.js) désactive tous les contrôles de #stpg / #stfoot d'une page de document (config.conf, env.yaml)
// dès que access.deny contient configSave|configApply:<kind>. Le serveur d'un UTILISATEUR (userAccess) doit donc retirer ces entrées pour les kinds qu'il sert (§7 bis) ;
// quand il le fait, la page Launcher (GitHub, Reprise, CTR_STOP_ON_EXIT…) et Conteneurs restent éditables ; hub reste verrouillé. app.js RÉEL. Usage : node r1_lock_user.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (sig) => { const at = src.indexOf(sig); let d = 0; for (let k = src.indexOf('{', src.indexOf(')', at)); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); } };
const code = grab('function r1Lock(') + '\n' + src.slice(src.indexOf('const r1Denied'), src.indexOf('\n', src.indexOf('const r1Denied')));
function run(deny, page) {
  const ctrls = [{ disabled: false, classList: { add() {} } }, { disabled: false, classList: { add() {} } }];
  const ctx = { whoAccess: { deny }, ST: { on: true }, DOCS: { conf: { kind: 'config.conf' }, env: { kind: 'env.yaml' }, hub: { kind: 'hub' } }, docOfPage: () => page, R1_TIP: 't',
    el: () => ({}) }; ctx.window = ctx;
  vm.createContext(ctx); vm.runInContext(code, ctx);
  ctx.r1Lock({ querySelectorAll: () => ctrls, querySelector: () => null });
  return ctrls.every((c) => c.disabled);
}
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const adminDeny = ['configSave:config.conf', 'configApply:config.conf', 'configSave:env.yaml', 'configApply:env.yaml', 'configSave:hub', 'configApply:hub'];
check('deny brut d\'un non-admin : tout est verrouillé (cause du KO)', () => assert.strictEqual(run(adminDeny, 'conf'), true));
const userDeny = ['configSave:hub', 'configApply:hub']; // ce que userAccess doit servir : config.conf et env.yaml retirés (servis hors R1)
check('utilisateur : page Launcher non verrouillée', () => assert.strictEqual(run(userDeny, 'conf'), false));
check('utilisateur : page Conteneurs non verrouillée', () => assert.strictEqual(run(userDeny, 'env'), false));
check('hub reste verrouillé', () => assert.strictEqual(run(userDeny, 'hub'), true));
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
