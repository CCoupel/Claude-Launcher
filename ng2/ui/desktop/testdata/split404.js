// Simulation (node) de l'écran fractionné des onglets de projets (#404, v8.2.0) — fonctions pures d'app.js (bloc « Écran fractionné (#404) »).
// Usage : node split404.js app.js
// Contrat (plan-8.2.0 LOT-3 tâche 1, maquette project_split__ecran_fractionne_v2.html, DECISIONS.md « project_split », signatures de dev-frontend) :
//   splitToggle(state, path, max = 4) → { group, refused } ; state = { group: [chemins] } ; refused = '' | 'leaders' | 'max'
//        ajout à la FIN du groupe, ou retrait si path en fait partie ; un retrait qui laisse < 2 projets vide le groupe (vue seule) ;
//        'leaders' (Teamleaders) jamais dans un groupe ; au-delà de max : groupe inchangé + refused 'max' ; entrée jamais mutée.
//        L'appelant (clic) amorce le groupe avec la vue affichée et affiche « écran fractionné : 4 projets au plus ».
//   splitPrune(state, openPaths) → { group } : retire les projets fermés ou détachés ; < 2 restants → [] (vue seule)
//   splitGather(order, group) → ordre : membres contigus à la place du premier, dans l'ordre des onglets ; < 2 membres → ordre inchangé
//   splitMinHeight(cell) = ceil(9 × cell.h + 8 + 22), cell = { w, h }
//   splitRects(n, w, h, cell, ratios, force) → null | [{x,y,w,h}…] dans l'ordre du groupe ; séparateurs de 6 px non retournés (déduits) ;
//        n = 2 : 2 colonnes pleine hauteur ; n = 3 : 2 en haut + 1 pleine largeur en bas ; n = 4 : 2 × 2 ; ratios { c, r } clampés [0,1 ; 0,9] ;
//        null si n ∉ 2..4, w ou h ≤ 0, colonne < 420 px ou hauteur < splitMinHeight(cell) ; force = true ignore les minimums
const fs = require('fs'), vm = require('vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(name) {
  const at = src.indexOf('function ' + name + '(');
  if (at < 0) { console.log('KO : function ' + name + '( absente de app.js'); process.exit(1); }
  let d = 0, end = -1;
  for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
  return src.slice(at, end);
}
const cst = src.match(/const SPLIT_MAX[^\n]*\n/);
if (!cst) { console.log('KO : constantes SPLIT_* absentes de app.js'); process.exit(1); }
const names = ['splitToggle', 'splitPrune', 'splitGather', 'splitMinHeight', 'splitRects'];
const ctx = { console, JSON, Math, Set };
vm.createContext(ctx);
vm.runInContext(cst[0] + names.map(grab).join('\n') + '\nglobalThis.F = { ' + names.join(', ') + ' };', ctx);
const F = ctx.F;
let ko = 0;
const eq = (name, got, want) => { const g = JSON.stringify(got), w = JSON.stringify(want); if (g !== w) { console.log(`KO ${name} : ${g}, attendu ${w}`); ko++; } else console.log('OK ' + name); };
const ok = (name, cond, info) => { if (!cond) { console.log(`KO ${name}${info ? ' : ' + info : ''}`); ko++; } else console.log('OK ' + name); };
const near = (a, b) => Math.abs(a - b) <= 1;
const G = (group) => ({ group });

// ---------- splitToggle ----------
let r = F.splitToggle(G(['a']), 'b');
eq('Ctrl+clic : ajout à la fin du groupe amorcé', r.group, ['a', 'b']);
eq('sans refus', r.refused, '');
eq('ajout du 3e à la fin', F.splitToggle(G(['a', 'b']), 'c').group, ['a', 'b', 'c']);
eq('4 projets acceptés', F.splitToggle(G(['a', 'b', 'c']), 'd').group, ['a', 'b', 'c', 'd']);
r = F.splitToggle(G(['a', 'b', 'c', 'd']), 'e');
eq('5e refusé : groupe inchangé', r.group, ['a', 'b', 'c', 'd']);
eq('5e refusé : refused = max', r.refused, 'max');
r = F.splitToggle(G(['a', 'b']), 'c', 2);
eq('max paramétrable (2) : 3e refusé', [r.group, r.refused], [['a', 'b'], 'max']);
r = F.splitToggle(G(['a', 'b']), 'leaders');
eq('Teamleaders ignoré : groupe inchangé', [r.group, r.refused], [['a', 'b'], 'leaders']);
eq('Teamleaders ignoré aussi sur un groupe vide', F.splitToggle(G([]), 'leaders').group, []);
eq('retrait d\'un membre : 4 → 3, ordre gardé', F.splitToggle(G(['a', 'b', 'c', 'd']), 'b').group, ['a', 'c', 'd']);
eq('retrait du 1er : 3 → 2', F.splitToggle(G(['a', 'c', 'd']), 'a').group, ['c', 'd']);
eq('retrait à 2 → 1 restant : vue seule (groupe vide)', F.splitToggle(G(['c', 'd']), 'c').group, []);
eq('retrait : refused vide', F.splitToggle(G(['c', 'd']), 'c').refused, '');
const t1 = F.splitToggle(F.splitToggle(G(['a', 'b', 'c']), 'a'), 'a');
eq('retrait puis ré-ajout : le projet va à la fin', F.splitToggle(G(F.splitToggle(G(['a', 'b', 'c']), 'a').group), 'a').group, ['b', 'c', 'a']);
const fz = G(['a', 'b']); const sn = JSON.stringify(fz);
F.splitToggle(fz, 'c'); F.splitToggle(fz, 'a'); F.splitToggle(fz, 'leaders');
eq('entrée jamais mutée', JSON.stringify(fz), sn);
eq('état absent : tolérance (groupe vide)', F.splitToggle(undefined, 'a').group, ['a']);
const dup = F.splitToggle(G(['a', 'b']), 'c').group;
eq('aucun doublon', new Set(dup).size, dup.length);

// ---------- splitPrune ----------
eq('prune : rien à retirer', F.splitPrune(G(['a', 'b', 'c']), ['a', 'b', 'c', 'z']).group, ['a', 'b', 'c']);
eq('prune : un projet fermé sort, ordre gardé', F.splitPrune(G(['a', 'b', 'c', 'd']), ['a', 'c', 'd']).group, ['a', 'c', 'd']);
eq('prune 3 → 2', F.splitPrune(G(['a', 'b', 'c']), ['a', 'c']).group, ['a', 'c']);
eq('prune : 1 restant → vue seule', F.splitPrune(G(['a', 'b']), ['a']).group, []);
eq('prune : plus aucun projet ouvert', F.splitPrune(G(['a', 'b']), []).group, []);
eq('prune : groupe vide inchangé', F.splitPrune(G([]), ['a']).group, []);
const fz2 = G(['a', 'b', 'c']); const sn2 = JSON.stringify(fz2);
F.splitPrune(fz2, ['a']);
eq('prune : entrée non mutée', JSON.stringify(fz2), sn2);

// ---------- splitGather ----------
eq('gather : membres contigus à la place du premier, ordre des onglets', F.splitGather(['x', 'a', 'y', 'b', 'c', 'z'], ['b', 'a']), ['x', 'a', 'b', 'y', 'c', 'z']);
eq('gather : déjà contigus', F.splitGather(['a', 'b', 'c'], ['a', 'b']), ['a', 'b', 'c']);
eq('gather : < 2 membres → ordre inchangé', F.splitGather(['a', 'b', 'c'], ['b']), ['a', 'b', 'c']);
eq('gather : groupe vide → ordre inchangé', F.splitGather(['a', 'b'], []), ['a', 'b']);
eq('gather : chemin inconnu du groupe ignoré', F.splitGather(['a', 'b', 'c'], ['a', 'c', 'zzz']), ['a', 'c', 'b']);

// ---------- splitMinHeight ----------
const cell = { w: 8, h: 16 };
eq('hauteur minimale = ceil(9 × h + 8 + 22)', F.splitMinHeight(cell), Math.ceil(9 * 16 + 8 + 22));
ok('hauteur minimale croît avec la ligne', F.splitMinHeight({ w: 8, h: 20 }) > F.splitMinHeight(cell));
ok('hauteur minimale ≥ 8 lignes + en-tête', F.splitMinHeight(cell) >= 8 * cell.h);

// ---------- splitRects ----------
const W = 1200, H = 800, GAP = 6, minH = F.splitMinHeight(cell);
let q = F.splitRects(2, W, H, cell);
ok('n=2 : 2 rectangles', Array.isArray(q) && q.length === 2);
if (q) {
  const [a, b] = q;
  ok('n=2 : côte à côte, pleine hauteur', a.y === 0 && b.y === 0 && a.h === H && b.h === H, JSON.stringify(q));
  ok('n=2 : largeurs égales (± 1 px)', near(a.w, b.w), `${a.w} / ${b.w}`);
  ok('n=2 : a.w + 6 + b.w = largeur (séparateur de 6 px)', a.w + GAP + b.w === W, `${a.w}+6+${b.w}`);
  ok('n=2 : b à droite de a après le séparateur', a.x === 0 && b.x === a.w + GAP, JSON.stringify(q));
}
q = F.splitRects(2, 1400, H, cell);
eq('n=2 à 1400 px : 697 + 6 + 697', q && [q[0].w, q[1].w], [697, 697]);
q = F.splitRects(3, W, H, cell);
ok('n=3 : 3 rectangles', Array.isArray(q) && q.length === 3);
if (q) {
  const [a, b, c] = q;
  ok('n=3 : 2 en haut côte à côte, même hauteur', a.y === 0 && b.y === 0 && a.h === b.h && near(a.w, b.w), JSON.stringify(q));
  ok('n=3 : le 3e en bas, pleine largeur', c.x === 0 && c.w === W && c.y === a.h + GAP, JSON.stringify(c));
  ok('n=3 : rangées égales (± 1 px)', near(a.h, c.h), `${a.h} / ${c.h}`);
  ok('n=3 : a.h + 6 + c.h = hauteur', a.h + GAP + c.h === H);
  ok('n=3 : tout dans la zone', q.every((x) => x.x >= 0 && x.y >= 0 && x.x + x.w <= W && x.y + x.h <= H));
}
q = F.splitRects(4, W, H, cell);
ok('n=4 : 4 rectangles', Array.isArray(q) && q.length === 4);
if (q) {
  const [a, b, c, d] = q;
  ok('n=4 : ordre gauche → droite, haut → bas', a.x === c.x && b.x === d.x && a.y === b.y && c.y === d.y && b.x > a.x && c.y > a.y, JSON.stringify(q));
  ok('n=4 : cellules égales (± 1 px)', near(a.w, d.w) && near(a.h, d.h) && near(b.w, c.w), JSON.stringify(q));
  ok('n=4 : séparateurs de 6 px', b.x === a.w + GAP && c.y === a.h + GAP && d.x === c.w + GAP && d.y === b.h + GAP, JSON.stringify(q));
  ok('n=4 : tout dans la zone, sans chevauchement', q.every((x) => x.x + x.w <= W && x.y + x.h <= H) && a.x + a.w < b.x && a.y + a.h < c.y);
}
const r2 = F.splitRects(2, W, H, cell), r3 = F.splitRects(3, W, H, cell), r4 = F.splitRects(4, W, H, cell);
ok('colonnes conservées de 2 à 4 (x et largeur des 2 premières vues)', r2 && r3 && r4 && r2[0].x === r3[0].x && r2[1].x === r3[1].x && r3[0].x === r4[0].x && r3[1].x === r4[1].x && r2[0].w === r3[0].w && r3[0].w === r4[0].w);
ok('2 → 3 : les deux premières vues passent en haut (une rangée s\'ajoute en bas)', r3 && r3[0].y === 0 && r3[1].y === 0 && r3[2].y > 0);
// minimums
ok('colonne de 419 px refusée (n=2)', F.splitRects(2, 845, H, cell) === null);
ok('colonne de 420 px acceptée (n=2)', F.splitRects(2, 846, H, cell) !== null);
ok('colonne < 420 px refusée (n=3)', F.splitRects(3, 845, H, cell) === null);
ok('colonne < 420 px refusée (n=4)', F.splitRects(4, 845, H, cell) === null);
ok('n=2 : vue de 8 lignes acceptée (hauteur = splitMinHeight)', F.splitRects(2, W, minH, cell) !== null);
ok('n=2 : vue < 8 lignes refusée', F.splitRects(2, W, minH - 1, cell) === null);
ok('n=4 : 2 rangées de la hauteur minimale + séparateur acceptées', F.splitRects(4, W, 2 * minH + GAP, cell) !== null);
ok('n=4 : rangées sous le minimum refusées', F.splitRects(4, W, 2 * minH + GAP - 1, cell) === null);
ok('n=3 : rangées sous le minimum refusées', F.splitRects(3, W, 2 * minH + GAP - 1, cell) === null);
ok('une ligne plus haute exige une vue plus haute', F.splitRects(2, W, minH, { w: 8, h: 20 }) === null);
ok('n = 1 refusé', F.splitRects(1, W, H, cell) === null);
ok('n = 5 refusé', F.splitRects(5, W, H, cell) === null);
ok('n = 0 refusé', F.splitRects(0, W, H, cell) === null);
ok('largeur ≤ 0 refusée', F.splitRects(2, 0, H, cell) === null);
ok('hauteur ≤ 0 refusée', F.splitRects(2, W, 0, cell) === null);
// force
ok('force ignore les minimums (n=2)', F.splitRects(2, 100, 50, cell, null, true) !== null);
ok('force : n hors 2..4 toujours refusé', F.splitRects(5, 100, 50, cell, null, true) === null);
// ratios
const WL = 1800;
q = F.splitRects(2, WL, H, cell, { c: 0.3 });
ok('ratio de colonne 0,3 : 1re colonne ≈ 30 % de (w − 6)', q && Math.abs(q[0].w - (WL - GAP) * 0.3) <= 1, q && String(q[0].w));
ok('ratio de colonne : la 2e colonne prend le reste', q && q[0].w + GAP + q[1].w === WL);
q = F.splitRects(4, WL, H, cell, { c: 0.4, r: 0.6 });
ok('ratio de rangée 0,6 : 1re rangée ≈ 60 % de (h − 6)', q && Math.abs(q[0].h - (H - GAP) * 0.6) <= 1, q && String(q[0].h));
ok('ratio de rangée : 2e rangée = reste', q && q[0].h + GAP + q[2].h === H);
ok('ratio qui violerait un minimum : refus (null), pas de réduction silencieuse', F.splitRects(2, 900, H, cell, { c: 0.1 }) === null);
q = F.splitRects(2, WL, H, cell, { c: 0.01 });
ok('ratio clampé à 0,1 minimum (aucun rectangle de largeur 0)', q === null || q[0].w >= Math.round((WL - GAP) * 0.1));
ok('sans ratios = 0,5', JSON.stringify(F.splitRects(2, W, H, cell)) === JSON.stringify(F.splitRects(2, W, H, cell, { c: 0.5, r: 0.5 })));
ok('fonction pure : deux appels identiques', JSON.stringify(F.splitRects(3, W, H, cell)) === JSON.stringify(F.splitRects(3, W, H, cell)));

if (ko) { console.log(ko + ' échec(s)'); process.exit(1); }
console.log('OK split404');
