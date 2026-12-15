// Simulation (node) de l'écran fractionné des onglets de projets (#404, v8.2.0) — fonctions pures d'app.js.
// Usage : node split404.js app.js
// Contrat (plan-8.2.0 LOT-3 tâche 1, maquette project_split__ecran_fractionne_v2.html, DECISIONS.md « project_split ») :
//   splitToggle(state, path, max = 4) → { state, error }
//        state = { group: [paths…], active: path } ; group vide = vue seule ; l'entrée n'est jamais mutée
//        Ctrl+clic sur path ≠ active avec groupe vide → group = [active, path] ; sinon ajout à la FIN du groupe ;
//        path déjà dans le groupe → retiré ; il reste 1 projet → group = [] (vue seule) ;
//        'leaders' (Teamleaders) jamais dans un groupe (state inchangé + error) ; au-delà de max → state inchangé + error
//        « écran fractionné : 4 projets au plus » ; sans erreur : error = null
//   splitRects(n, w, h, cell, ratios) → null | { rects: [{x,y,w,h}…], seps: [{x,y,w,h,dir:'v'|'h'}…] }
//        cell = { h: px par ligne de terminal, head: px d'en-tête d'une vue } ; séparateurs de 6 px ;
//        n = 2 : 2 colonnes pleine hauteur égales ; n = 3 : 2 en haut + 1 pleine largeur en bas ; n = 4 : 2 × 2 ;
//        null si une colonne < 420 px, si une vue < 8 lignes (8 × cell.h + cell.head) ou n hors 2..4 ;
//        ratios optionnel { col, row } ∈ ]0,1[ (défaut 0,5 : glissement de séparateur non conservé)
//   splitPrune(state, openPaths) → state sans les projets fermés ou détachés ; il reste 1 projet → group = []
const fs = require('fs'), vm = require('vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(name) {
  const at = src.indexOf('function ' + name + '(');
  if (at < 0) { console.log('KO : function ' + name + '( absente de app.js'); process.exit(1); }
  let d = 0, end = -1;
  for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
  return src.slice(at, end);
}
const names = ['splitToggle', 'splitRects', 'splitPrune'];
const ctx = { console, JSON, Math };
vm.createContext(ctx);
vm.runInContext(names.map(grab).join('\n') + '\nglobalThis.F = { ' + names.join(', ') + ' };', ctx);
const F = ctx.F;
let ko = 0;
const eq = (name, got, want) => { const g = JSON.stringify(got), w = JSON.stringify(want); if (g !== w) { console.log(`KO ${name} : ${g}, attendu ${w}`); ko++; } else console.log('OK ' + name); };
const ok = (name, cond, info) => { if (!cond) { console.log(`KO ${name}${info ? ' : ' + info : ''}`); ko++; } else console.log('OK ' + name); };
const near = (a, b) => Math.abs(a - b) <= 1;
const S = (group, active) => ({ group, active });

// ---------- splitToggle ----------
let r = F.splitToggle(S([], 'a'), 'b');
eq('1er Ctrl+clic : groupe = [onglet actif, onglet cliqué]', r.state.group, ['a', 'b']);
eq('sans erreur', r.error, null);
r = F.splitToggle(S(['a', 'b'], 'b'), 'c');
eq('Ctrl+clic suivant : ajout à la fin du groupe', r.state.group, ['a', 'b', 'c']);
r = F.splitToggle(S(['a', 'b', 'c'], 'c'), 'd');
eq('4 projets acceptés', r.state.group, ['a', 'b', 'c', 'd']);
const g4 = S(['a', 'b', 'c', 'd'], 'd');
r = F.splitToggle(g4, 'e');
eq('5e refusé : état inchangé', r.state, g4);
ok('5e refusé : message « 4 projets au plus »', /4 projets au plus/.test(String(r.error)), String(r.error));
r = F.splitToggle(g4, 'e', 4);
eq('max explicite 4 identique', r.state, g4);
r = F.splitToggle(S(['a', 'b'], 'b'), 'c', 2);
eq('max paramétrable (2) : 3e refusé', [r.state.group, !!r.error], [['a', 'b'], true]);
r = F.splitToggle(S(['a', 'b'], 'b'), 'leaders');
eq('Teamleaders refusé : état inchangé', r.state.group, ['a', 'b']);
ok('Teamleaders refusé : erreur', !!r.error);
r = F.splitToggle(S([], 'a'), 'leaders');
eq('Teamleaders refusé aussi pour entrer en écran fractionné', [r.state.group, !!r.error], [[], true]);
r = F.splitToggle(S([], 'leaders'), 'a');
eq('onglet actif = Teamleaders : pas de groupe', r.state.group.includes('leaders'), false);
r = F.splitToggle(S(['a', 'b', 'c', 'd'], 'd'), 'b');
eq('retrait d\'un membre : 4 → 3, ordre gardé', r.state.group, ['a', 'c', 'd']);
r = F.splitToggle(S(['a', 'c', 'd'], 'd'), 'a');
eq('retrait du 1er : 3 → 2', r.state.group, ['c', 'd']);
r = F.splitToggle(S(['c', 'd'], 'd'), 'c');
eq('retrait à 2 → 1 restant : retour vue seule (groupe vide)', r.state.group, []);
r = F.splitToggle(S(['a', 'b'], 'a'), 'b');
eq('retrait du cliqué : l\'autre n\'est pas gardé seul', r.state.group, []);
r = F.splitToggle(S([], 'a'), 'a');
eq('Ctrl+clic sur l\'onglet actif sans groupe : rien', [r.state.group, r.error], [[], null]);
r = F.splitToggle(S(['a', 'b'], 'b'), 'c');
eq('un retrait puis un ajout : le nouveau va à la fin', F.splitToggle(F.splitToggle(r.state, 'a').state, 'a').state.group, ['b', 'c', 'a']);
const frozen = S(['a', 'b'], 'b'); const snap = JSON.stringify(frozen);
F.splitToggle(frozen, 'c'); F.splitToggle(frozen, 'a');
eq('l\'état passé en entrée n\'est jamais muté', JSON.stringify(frozen), snap);
const dup = F.splitToggle(S(['a', 'b'], 'b'), 'c').state.group;
eq('aucun doublon dans le groupe', new Set(dup).size, dup.length);

// ---------- splitRects ----------
const cell = { h: 18, head: 24 };
const W = 1200, H = 800;
let q = F.splitRects(2, W, H, cell);
ok('n=2 : 2 rectangles', q && q.rects.length === 2);
if (q) {
  const [a, b] = q.rects;
  ok('n=2 : côte à côte (même y, même hauteur pleine)', a.y === 0 && b.y === 0 && a.h === H && b.h === H, JSON.stringify(q.rects));
  ok('n=2 : largeurs égales (±1 px)', near(a.w, b.w), `${a.w} / ${b.w}`);
  ok('n=2 : 1 séparateur vertical de 6 px entre les deux', q.seps.length === 1 && q.seps[0].dir === 'v' && q.seps[0].w === 6 && q.seps[0].h === H, JSON.stringify(q.seps));
  ok('n=2 : a.w + 6 + b.w = largeur', a.w + 6 + b.w === W, `${a.w}+6+${b.w}`);
  ok('n=2 : b à droite de a', b.x === a.x + a.w + 6, JSON.stringify(q.rects));
}
q = F.splitRects(3, W, H, cell);
ok('n=3 : 3 rectangles', q && q.rects.length === 3);
if (q) {
  const [a, b, c] = q.rects;
  ok('n=3 : 2 en haut côte à côte', a.y === 0 && b.y === 0 && near(a.w, b.w) && a.h === b.h, JSON.stringify(q.rects));
  ok('n=3 : le 3e en bas, pleine largeur', c.x === 0 && c.w === W && c.y === a.y + a.h + 6, JSON.stringify(c));
  ok('n=3 : rangées égales (±1 px)', near(a.h, c.h), `${a.h} / ${c.h}`);
  ok('n=3 : 2 séparateurs (1 vertical en haut, 1 horizontal)', q.seps.length === 2 && q.seps.filter((s) => s.dir === 'v').length === 1 && q.seps.filter((s) => s.dir === 'h').length === 1, JSON.stringify(q.seps));
  ok('n=3 : tout dans la zone', q.rects.every((x) => x.x >= 0 && x.y >= 0 && x.x + x.w <= W && x.y + x.h <= H));
}
q = F.splitRects(4, W, H, cell);
ok('n=4 : 4 rectangles en 2 × 2', q && q.rects.length === 4);
if (q) {
  const [a, b, c, d] = q.rects;
  ok('n=4 : ordre gauche→droite, haut→bas', a.x === c.x && b.x === d.x && a.y === b.y && c.y === d.y && b.x > a.x && c.y > a.y, JSON.stringify(q.rects));
  ok('n=4 : cellules égales (±1 px)', near(a.w, d.w) && near(a.h, d.h) && near(b.w, c.w), JSON.stringify(q.rects));
  ok('n=4 : 3 séparateurs de 6 px', q.seps.length === 3 && q.seps.every((s) => (s.dir === 'v' ? s.w : s.h) === 6), JSON.stringify(q.seps));
}
// les deux premiers gardent leur place de 2 à 4 (passage 2 → 3 : une rangée s'ajoute en bas sans déplacer les deux colonnes)
const r2 = F.splitRects(2, W, H, cell), r3 = F.splitRects(3, W, H, cell), r4 = F.splitRects(4, W, H, cell);
ok('colonnes conservées de 2 à 3 et 4 (x des 2 premières vues)', r2 && r3 && r4 && r2.rects[0].x === r3.rects[0].x && r2.rects[1].x === r3.rects[1].x && r3.rects[0].x === r4.rects[0].x && r3.rects[1].x === r4.rects[1].x);
ok('2 → 3 : les deux premières vues sont en haut', r3 && r3.rects[0].y === 0 && r3.rects[1].y === 0);
// minimums
ok('n=2 : colonne de 419 px refusée (null)', F.splitRects(2, 419 * 2 + 6, H, cell) === null);
ok('n=2 : colonne de 420 px acceptée', F.splitRects(2, 420 * 2 + 6, H, cell) !== null);
ok('n=3 : colonne < 420 px refusée', F.splitRects(3, 419 * 2 + 6, H, cell) === null);
ok('n=4 : colonne < 420 px refusée', F.splitRects(4, 419 * 2 + 6, H, cell) === null);
const minH = 8 * cell.h + cell.head;
ok('n=2 : vue de 8 lignes acceptée (hauteur = 8 × cell.h + en-tête)', F.splitRects(2, W, minH, cell) !== null);
ok('n=2 : vue < 8 lignes refusée', F.splitRects(2, W, minH - 1, cell) === null);
ok('n=4 : 2 rangées de 8 lignes + séparateur acceptées', F.splitRects(4, W, 2 * minH + 6, cell) !== null);
ok('n=4 : rangées < 8 lignes refusées', F.splitRects(4, W, 2 * minH + 5, cell) === null);
ok('n=3 : rangées < 8 lignes refusées', F.splitRects(3, W, 2 * minH + 5, cell) === null);
ok('n = 1 refusé (vue seule : pas de fractionnement)', F.splitRects(1, W, H, cell) === null);
ok('n = 5 refusé', F.splitRects(5, W, H, cell) === null);
ok('n = 0 refusé', F.splitRects(0, W, H, cell) === null);
// ratios
const WL = 1800;
q = F.splitRects(2, WL, H, cell, { col: 0.3 });
ok('ratio de colonne 0,3 : 1re colonne ≈ 30 % de (w − 6)', q && Math.abs(q.rects[0].w - (WL - 6) * 0.3) <= 1, q && String(q.rects[0].w));
ok('ratio de colonne : la 2e colonne prend le reste', q && q.rects[0].w + 6 + q.rects[1].w === WL);
q = F.splitRects(4, WL, H, cell, { col: 0.4, row: 0.6 });
ok('ratio de rangée 0,6 : 1re rangée ≈ 60 % de (h − 6)', q && Math.abs(q.rects[0].h - (H - 6) * 0.6) <= 1, q && String(q.rects[0].h));
ok('ratio de rangée : 2e rangée = reste', q && q.rects[0].h + 6 + q.rects[2].h === H);
ok('ratio qui violerait un minimum : refus (null) plutôt que réduction silencieuse', F.splitRects(2, 900, H, cell, { col: 0.1 }) === null);
ok('sans ratios = 0,5', JSON.stringify(F.splitRects(2, W, H, cell)) === JSON.stringify(F.splitRects(2, W, H, cell, { col: 0.5, row: 0.5 })));
ok('fonction pure : deux appels identiques', JSON.stringify(F.splitRects(3, W, H, cell)) === JSON.stringify(F.splitRects(3, W, H, cell)));

// ---------- splitPrune ----------
let p = F.splitPrune(S(['a', 'b', 'c'], 'c'), ['a', 'b', 'c', 'z']);
eq('prune : rien à retirer, état identique', p, S(['a', 'b', 'c'], 'c'));
p = F.splitPrune(S(['a', 'b', 'c', 'd'], 'd'), ['a', 'c', 'd']);
eq('prune : un projet fermé sort du groupe, ordre gardé', p.group, ['a', 'c', 'd']);
p = F.splitPrune(S(['a', 'b', 'c'], 'c'), ['a', 'c']);
eq('prune 3 → 2', p.group, ['a', 'c']);
p = F.splitPrune(S(['a', 'b'], 'b'), ['a']);
eq('prune : il ne reste qu\'un projet → vue seule (groupe vide)', p.group, []);
p = F.splitPrune(S(['a', 'b'], 'b'), []);
eq('prune : plus aucun projet → groupe vide', p.group, []);
p = F.splitPrune(S([], 'a'), ['a', 'b']);
eq('prune : groupe vide inchangé', p.group, []);
const fz = S(['a', 'b', 'c'], 'c'); const fs0 = JSON.stringify(fz);
F.splitPrune(fz, ['a']);
eq('prune : entrée non mutée', JSON.stringify(fz), fs0);
p = F.splitPrune(S(['a', 'leaders', 'b'], 'b'), ['a', 'leaders', 'b']);
eq('prune : Teamleaders n\'est jamais conservé dans un groupe', p.group.includes('leaders'), false);

if (ko) { console.log(ko + ' échec(s)'); process.exit(1); }
console.log('OK split404');
