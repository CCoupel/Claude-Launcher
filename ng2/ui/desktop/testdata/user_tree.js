// Simulation (node) — #275 : l'arbre d'un UTILISATEUR n'a aucun niveau « backend » (le backend est un attribut du projet) ; l'arbre de l'ADMIN est inchangé.
// Usage : node user_tree.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(sig) {
  const at = src.indexOf(sig); if (at < 0) { console.log('KO : ' + sig + ' absente'); process.exit(1); }
  const open = src.indexOf('{', src.indexOf(')', at)); let d = 0;
  for (let k = open; k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
const ctx = {}; vm.createContext(ctx);
vm.runInContext(['treeShift', 'treeRowsOf', 'levelOf'].map((n) => grab('function ' + n + '(')).join('\n') + '\nglobalThis.t = { treeShift, treeRowsOf, levelOf };', ctx);
const { treeShift, treeRowsOf, levelOf } = ctx.t;
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
// forme actuelle du serveur (root = backend), puis forme cible (UNE racine virtuelle)
const forms = {
  'root par backend': [{ kind: 'root', name: 'nouveau', path: 'nouveau', depth: 0 }, { kind: 'cat', name: 'web', path: 'nouveau/web', depth: 1 }, { kind: 'project', name: 'blog', path: 'nouveau/web/blog', depth: 2, backend: 'nouveau' },
    { kind: 'root', name: 'nouveau-2', path: 'nouveau-2', depth: 0 }, { kind: 'cat', name: 'perso', path: 'nouveau-2/perso', depth: 1 }, { kind: 'project', name: 'notes', path: 'nouveau-2/perso/notes', depth: 2, backend: 'nouveau-2' }],
  'racine virtuelle': [{ kind: 'root', name: 'Mes projets', path: 'projets', depth: -1 }, { kind: 'cat', name: 'web', path: 'web', depth: 0 }, { kind: 'project', name: 'blog', path: 'nouveau/web/blog', depth: 1, backend: 'nouveau' }],
};
for (const [nom, rows] of Object.entries(forms)) {
  check(nom + ' : aucune racine rendue', () => assert.strictEqual(treeRowsOf(rows, true).filter((r) => r.kind === 'root').length, 0));
  const shift = treeShift(rows, true), vis = treeRowsOf(rows, true);
  check(nom + ' : catégories au niveau 0', () => assert.ok(vis.filter((r) => r.kind === 'cat').every((r) => levelOf(r, shift) === 0), 'niveaux ' + vis.map((r) => levelOf(r, shift))));
  check(nom + ' : projets au niveau 1', () => assert.ok(vis.filter((r) => r.kind === 'project').every((r) => levelOf(r, shift) === 1)));
  check(nom + ' : le backend reste un attribut du projet', () => assert.ok(vis.filter((r) => r.kind === 'project').every((r) => !!r.backend)));
}
// admin : inchangé (racines rendues, niveaux d'origine)
const adm = [{ kind: 'root', name: 'PROJETS', path: '/p', depth: -1 }, { kind: 'cat', name: 'WEB', path: '/p/WEB', depth: 0 }, { kind: 'project', name: 'a', path: '/p/WEB/a', depth: 1 }];
check('admin : racines conservées', () => assert.strictEqual(treeRowsOf(adm, false).length, 3));
check('admin : niveaux d\'origine', () => assert.deepStrictEqual(adm.map((r) => levelOf(r, treeShift(adm, false))), [0, 1, 2]));
if (ko) { console.log(ko + ' KO'); process.exit(1); }
console.log('ok');
