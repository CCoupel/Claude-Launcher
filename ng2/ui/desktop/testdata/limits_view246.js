// #246 (M3 B) : compteurs, bouton grisé et refus de limite. Fonctions pures de app.js RÉEL sous node.
// Usage : node limits_view246.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf('function ' + name + '('); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end); };
const ctx = {}; vm.createContext(ctx);
vm.runInContext(grab('limitsView') + grab('limitRefusal') + grab('limitRunRow') + '\nglobalThis.f = { limitsView, limitRefusal, limitRunRow };', ctx);
const { limitsView, limitRefusal, limitRunRow } = ctx.f;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
check('mode poste : pas de compteurs', () => { assert.strictEqual(limitsView(undefined), null); assert.strictEqual(limitsView({}), null); });
check('12/30 et 2/2 : en marche à la limite', () => { const v = limitsView({ projects: 12, maxProjects: 30, running: 2, maxRunning: 2 }); assert.strictEqual(v.projects.text, 'Projets 12/30'); assert.strictEqual(v.projects.full, false); assert.strictEqual(v.running.text, 'En marche 2/2'); assert.strictEqual(v.running.full, true); assert.strictEqual(v.createBlocked, false); });
check('30/30 : création bloquée', () => { const v = limitsView({ projects: 30, maxProjects: 30, running: 1, maxRunning: 2 }); assert.strictEqual(v.createBlocked, true); assert.strictEqual(v.projects.full, true); });
check('refus limit-running avec la liste', () => { const r = limitRefusal({ ok: false, code: 'limit-running', msg: '2 en marche', limit: { used: 2, max: 2 }, running: [{ project: 'a', backend: 'k8s' }, null] }, 'open'); assert.strictEqual(r.code, 'limit-running'); assert.strictEqual(r.running.length, 1); assert.strictEqual(r.what, 'open'); });
check('jamais déduit du texte', () => { assert.strictEqual(limitRefusal({ ok: false, msg: 'limite de projets atteinte' }, 'open'), null); assert.strictEqual(limitRefusal({ ok: true }, 'open'), null); assert.strictEqual(limitRefusal({ ok: false, code: 'other' }, 'open'), null); });
check('« Arrêter » : égalité stricte sur l\'id complet backend/catégorie/nom', () => {
  const rows = [{ kind: 'project', name: 'site', path: 'k8s-perso/perso/site' }, { kind: 'project', name: 'mysite', path: 'k8s-perso/perso/mysite' }, { kind: 'project', name: 'site', path: 'podman-maison/travail/site' }, { kind: 'cat', name: 'site', path: 'k8s-perso/site' }];
  const run = { project: 'podman-maison/travail/site', backend: 'podman-maison' }; // forme réelle de running[] (userlimits.go : Project = UserProjectID)
  assert.strictEqual(limitRunRow(rows, run).path, 'podman-maison/travail/site');
  assert.strictEqual(limitRunRow(rows, { project: 'k8s-perso/perso/site', backend: 'k8s-perso' }).path, 'k8s-perso/perso/site');
  assert.strictEqual(limitRunRow(rows, { project: 'site' }), null); // nom nu : aucune correspondance
  assert.strictEqual(limitRunRow(rows, { project: 'perso/site' }), null); // suffixe : jamais
  assert.strictEqual(limitRunRow(rows, { project: 'k8s-perso/site' }), null); // une catégorie n'est pas un projet
});
check('branché : open, refresh, nouveau projet, cartes', () => {
  assert.ok(/limitRefusal\(r, 'open'\)/.test(src) && /limitRefusal\(r, 'refresh'\)/.test(src) && /renderLimits\(\);/.test(src) && /renderCardsBase\(\);/.test(src) && /createBlocked\) \{ const l = S\.snap\.limits/.test(src));
});
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
