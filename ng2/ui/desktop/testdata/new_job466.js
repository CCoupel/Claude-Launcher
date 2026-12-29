// #466 (M1 A, desktop-dispatch.md v8.5.0) : liste à coches de la boîte de création — jobSteps / jobItems (fonctions pures) + câblage statique. Usage : node new_job466.js app.js style.css
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8'), css = fs.readFileSync(process.argv[3], 'utf8');
function grab(sig) {
  const at = src.indexOf(sig); if (at < 0) { console.log('KO : ' + sig + ' absente'); process.exit(1); }
  const open = src.indexOf('{', src.indexOf(')', at)); let d = 0;
  for (let k = open; k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
const ctx = {}; vm.createContext(ctx);
vm.runInContext(src.split('\n').filter((l) => /^const JOB_MARK = /.test(l) || /^const JOB_GROUPS = /.test(l)).join('\n') + '\n' + grab('function jobItems(') + '\n' + grab('function jobSteps(') + '\nglobalThis.t = { jobItems, jobSteps };', ctx);
const { jobItems, jobSteps } = ctx.t;
let ko = 0; const deq = (a, b, m) => assert.strictEqual(JSON.stringify(a), JSON.stringify(b), m); // objets d'un autre contexte vm : comparaison par JSON
const check = (n, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const J = (x) => JSON.stringify(x);
// exemple du contrat (desktop-dispatch.md v8.5.0)
const ITEMS = [
  { g: 'commun', k: 'phase', n: 'installation des outils (tmux, git, curl, sudo, gh)', st: 'done' },
  { g: 'commun', k: 'pkg', n: 'jq', st: 'done' },
  { g: 'commun', k: 'setup', n: '1/2 git config --global pull.rebase true', st: 'done' },
  { g: 'projet', k: 'pkg', n: 'make', st: 'done', note: 'déjà présent' },
  { g: 'projet', k: 'pkg', n: 'imagemagick', st: 'running' },
  { g: 'projet', k: 'pkg', n: 'zz', st: 'failed', note: 'non installé' },
  { g: 'projet', k: 'setup', n: '1/3 Dépendances', st: 'todo' }];
const job = (items, st) => ({ steps: [{ name: 'préparation', state: 'done' }, { name: 'démarrage', state: st || 'running', s: 34, phase: 'projet : paquets du projet (5)…', items }, { name: 'git init', state: 'todo' }] });

check('groupes Commun puis Projet, rubriques phases / paquets / setup', () => {
  const g = jobItems({ items: ITEMS });
  deq(g.map((x) => x.title), ['Commun', 'Projet']);
  deq(g.map((x) => [x.phases.length, x.pkgs.length, x.setup.length]), [[1, 1, 1], [0, 3, 1]]);
  deq(g[1].pkgs.map((e) => e.n), ['make', 'imagemagick', 'zz'], 'ordre d\'exécution conservé');
});
check('compteurs PAR groupe et par rubrique (jamais un n/m mêlant les groupes)', () => {
  const g = jobItems({ items: ITEMS });
  deq(g.map((x) => [x.pkgDone, x.setupDone]), [[1, 1], [1, 0]]);
});
check('✓ ◌ ○ ✗ par état, note conservée, état inconnu → ○', () => {
  const p = jobItems({ items: ITEMS })[1].pkgs;
  deq(p.map((e) => e.mark), ['✓', '◌', '✗']); assert.strictEqual(p[0].note, 'déjà présent'); assert.strictEqual(p[1].note, '');
  assert.strictEqual(jobItems({ items: [{ g: 'projet', k: 'pkg', n: 'x', st: 'bizarre' }] })[0].pkgs[0].mark, '○');
  assert.strictEqual(jobItems({ items: [{ g: 'projet', k: 'pkg', n: 'x' }] })[0].pkgs[0].st, 'todo', 'st absent → todo');
});
check('conteneur cl.boot 5 : g vide = une seule liste sans titre de groupe', () => {
  const g = jobItems({ items: [{ g: '', k: 'pkg', n: 'jq', st: 'running' }, { g: '', k: 'setup', n: '1/1 a', st: 'todo' }] });
  assert.strictEqual(g.length, 1); assert.strictEqual(g[0].title, ''); assert.strictEqual(g[0].pkgs.length + g[0].setup.length, 2);
});
check('items absent, vide, ou mal formé : repli sur phase (liste vide), aucune exception', () => {
  for (const x of [undefined, null, {}, { items: null }, { items: [] }, { items: 'oops' }, { items: {} }]) deq(jobItems(x), []);
  assert.doesNotThrow(() => jobItems({ items: [null, 3, 'x', { g: 5, k: {}, n: null, st: [] }] }));
});
check('ancien serveur : jobSteps sans items → items [] et phase affichée comme avant', () => {
  const v = jobSteps({ steps: [{ name: 'démarrage', state: 'running', s: 3, phase: 'commun : x…' }] });
  deq(v[0].items, []); assert.strictEqual(v[0].phase, 'commun : x…');
});
check('jobSteps : items portés par l\'étape démarrage, y compris à done / failed (le ✗ reste lisible)', () => {
  for (const st of ['running', 'done', 'failed']) {
    const v = jobSteps(job(ITEMS, st)); const d = v.find((x) => x.name === 'démarrage');
    assert.strictEqual(d.items.length, 2, st); assert.strictEqual(v.find((x) => x.name === 'préparation').items.length, 0);
  }
  assert.strictEqual(jobSteps(job(ITEMS, 'failed')).find((x) => x.name === 'démarrage').items[1].pkgs[2].mark, '✗');
});
check('textes du serveur : conservés tels quels (le client les met en textContent, jamais interprétés)', () => {
  const e = jobItems({ items: [{ g: 'projet', k: 'pkg', n: '<img src=x onerror=alert(1)>', st: 'todo', note: '<b>n</b>' }] })[0].pkgs[0];
  assert.strictEqual(e.n, '<img src=x onerror=alert(1)>'); assert.strictEqual(e.note, '<b>n</b>');
  assert.strictEqual(jobItems({ items: [{ g: 'projet', k: 'pkg', n: 42, st: 'todo' }] })[0].pkgs[0].n, '42', 'n numérique → texte');
});
check('câblage : jamais innerHTML dans la liste à coches, textContent / nœuds texte seulement', () => {
  const start = src.indexOf('function jobItems('), end = src.indexOf('function jobCancelled(');
  assert.ok(start > 0 && end > start); assert.ok(!/innerHTML|insertAdjacentHTML|outerHTML/.test(src.slice(start, end)));
  const w = src.indexOf('const itemRow ='), w2 = src.indexOf('const stepsBox =');
  assert.ok(w > 0 && w2 > w, 'itemRow / itemsBox / stepsBox présents'); const zone = src.slice(w, w2 + 400);
  assert.ok(!/innerHTML|insertAdjacentHTML/.test(zone), 'zone de rendu sans innerHTML'); assert.ok(/createTextNode\(' ' \+ e\.n\)/.test(zone), 'nom en nœud texte');
  assert.ok(/el\('span', 'ck', e\.mark\)/.test(zone), 'coche dans son span (couleur par état)');
  assert.ok(/itemsBox\(x\.items\)/.test(src), 'stepsBox rend items sous l\'étape');
});
check('CSS : grille de paquets (150 px minimum, autant de colonnes que la largeur permet), zone défilante de 320 px, couleurs par état', () => {
  assert.ok(/\.chk ul\.grid \{[^}]*repeat\(auto-fill, minmax\(150px, 1fr\)\)/.test(css), 'grille auto-fill 150 px');
  assert.ok(/\.chk \{[^}]*max-height: 320px[^}]*overflow: auto/.test(css), 'zone défilante 320 px');
  for (const st of ['done', 'failed', 'running']) assert.ok(new RegExp('\\.chk \\.' + st + ' \\.ck').test(css), 'couleur ' + st);
});
console.log(ko ? ko + ' KO' : 'OK'); process.exit(ko ? 1 : 0);
