// #351 (M2 A) : étapes de la création suivie dans la boîte « Nouveau projet ». Usage : node new_job351.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(sig) {
  const at = src.indexOf(sig); if (at < 0) { console.log('KO : ' + sig + ' absente'); process.exit(1); }
  const open = src.indexOf('{', src.indexOf(')', at)); let d = 0;
  for (let k = open; k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
const ctx = {}; vm.createContext(ctx);
vm.runInContext(src.split('\n').filter((l) => /^const JOB_MARK = /.test(l)).join('\n') + '\n' + grab('function jobSteps(') + '\n' + grab('function jobCancelled(') + '\n' + grab('function jobKeptNote(') + '\n' + grab('function jobView(') + '\nconst jobIcon = (src) => (src === \'git\' ? \'⎇\' : src === \'template\' ? \'◇\' : \'▢\');\nglobalThis.t = { jobCancelled, jobKeptNote, jobSteps, jobIcon, jobView };', ctx);
const { jobSteps, jobIcon, jobView, jobKeptNote, jobCancelled } = ctx.t;
let ko = 0; const check = (n, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const J = { id: 'j1', name: 'toto/demo', source: 'empty', step: 'démarrage', pct: 38, state: 'running', steps: [
  { name: 'préparation', state: 'done', s: 1 }, { name: 'création du conteneur', state: 'done', s: 4 },
  { name: 'démarrage', state: 'running', s: 34.4, phase: 'commun : installation des outils (tmux, git, curl, sudo, gh)…' }, { name: 'git init', state: 'todo' }] };
check('étapes : ✓ ✓ ◌ ○, temps et phase seulement sur l\'étape en cours', () => {
  const v = jobSteps(J); assert.deepStrictEqual(v.map((x) => x.mark), ['✓', '✓', '◌', '○']);
  assert.strictEqual(v[2].s, 34); assert.ok(/^commun : installation des outils/.test(v[2].phase)); assert.strictEqual(v[0].s, null); assert.strictEqual(v[3].phase, '');
});
check('#335 : la phase du serveur « <groupe> : <texte> » est affichée telle quelle (aucune réécriture ni HTML) sur l\'étape en cours seulement', () => {
  for (const ph of ['commun : installation des outils (tmux, git, curl, sudo, gh)…', 'projet : setup du projet 1/2 : pnpm install…', 'projet : paquets du projet (2) : <b>x</b> …']) assert.strictEqual(jobSteps({ steps: [{ name: 'démarrage', state: 'running', s: 1, phase: ph }] })[0].phase, ph);
  assert.strictEqual(jobSteps({ steps: [{ name: 'démarrage', state: 'done', phase: 'commun : x' }] })[0].phase, '', 'étape terminée : plus de phase');
  assert.ok(/el\('span', 'jn', x\.name \+ \(x\.phase \? ' — ' \+ x\.phase : ''\)\)/.test(src), 'texte posé par el() (textContent)');
});
check('échec : ✗ sur l\'étape en défaut', () => { const v = jobSteps({ steps: [{ name: 'préparation', state: 'done' }, { name: 'démarrage', state: 'failed' }] }); assert.deepStrictEqual(v.map((x) => x.mark), ['✓', '✗']); });
check('sans étapes (ancien serveur) : liste vide, jobView inchangé', () => { assert.strictEqual(jobSteps({ pct: 3 }).length, 0); assert.strictEqual(jobSteps(null).length, 0); assert.strictEqual(jobView({ pct: 3 }).label, 'clonage — 3 %'); });
check('icône par source', () => { assert.strictEqual(['empty', 'template', 'git'].map(jobIcon).join(''), '▢◇⎇'); });
check('kept : projet conservé arrêté annoncé (sans doublon si le message le dit déjà)', () => {
  assert.ok(/conservé \(arrêté\)/.test(jobKeptNote({ kept: true, msg: 'outils manquants : gh' })));
  assert.strictEqual(jobKeptNote({ kept: true, msg: 'outils manquants — le projet est conservé (arrêté)' }), ''); assert.strictEqual(jobKeptNote({ kept: false, msg: 'x' }), ''); assert.strictEqual(jobKeptNote({ msg: 'x' }), '');
});
check('annulation voulue ≠ échec : titre « annulée », pas d\'erreur rouge, pas de note « conservé »', () => {
  assert.strictEqual(jobCancelled({ state: 'failed', msg: 'annulée — projet défait' }, false), true);
  assert.strictEqual(jobCancelled({ state: 'failed', msg: 'outils manquants : gh' }, true), false, 'un vrai échec reste un échec même après un clic sur Annuler');
  assert.strictEqual(jobCancelled({ state: 'running', msg: '' }, true), false); assert.strictEqual(jobCancelled({ state: 'failed', msg: 'git : annulée par erreur' }, false), false);
  for (const re of [/' annulée' : ' échouée'/, /cancelled \? 'dim' : 'err'/, /const kept = cancelled \? '' : jobKeptNote\(j\)/, /cancelAsked = true/]) assert.ok(re.test(src), String(re));
});
check('M2 3b : échec avec projet conservé → « Fermer » + « Revenir au formulaire » (le formulaire refuse un nom pris), note conservé gardée', () => {
  assert.ok(/prog\.lastChild\.append\(close, back\); return;/.test(src), 'les deux boutons'); assert.ok(!/j\.kept === true && !cancelled\) prog\.lastChild\.append\(close\)/.test(src), 'pas de variante sans retour');
  assert.ok(!/Ouvrir le projet conservé/.test(src), 'pas de bouton « Ouvrir le projet conservé »'); assert.ok(/jobKeptNote\(j\)/.test(src));
});
check('câblage de la boîte : annulation, fermeture sans arrêt, session expirée, onglet à la fin', () => {
  for (const re of [/call\('createCancel', \{ job: id \}\)/, /Annuler la création/, /La création continue si cette boîte est fermée/, /e\.transport === 'session'/, /Se reconnecter/, /location\.reload\(\)/, /if \(j\.tab\) showView\(j\.tab, true\)/, /if \(r && r\.job\) \{ watchJob\(r\.job\)/]) assert.ok(re.test(src), String(re));
  assert.ok(!/innerHTML/.test(grab('function jobSteps(')), 'jamais innerHTML');
});
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
