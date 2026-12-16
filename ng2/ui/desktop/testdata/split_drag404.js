// #404 : le glisser d'un séparateur de l'écran fractionné se termine sur pointerup, pointercancel ET perte de focus (blur) :
// aucun écouteur ni curseur « pdrag » laissé. Usage : node split_drag404.js app.js
const fs = require('fs'), vm = require('vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
const at = src.indexOf('function splitDrag(');
if (at < 0) { console.log('KO : splitDrag absente de app.js'); process.exit(1); }
let d = 0, end = -1;
for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
let ko = 0; const eq = (n, g, w) => { if (JSON.stringify(g) !== JSON.stringify(w)) { console.log(`KO ${n} : ${JSON.stringify(g)}, attendu ${JSON.stringify(w)}`); ko++; } else console.log('OK ' + n); };
for (const evt of ['pointerup', 'pointercancel', 'blur']) {
  const L = {}, cls = new Set(); let fit = 0;
  const ctx = {
    SPLIT_GAP: 6, cell: { w: 9, h: 17 }, Object, scheduleFit: () => { fit++; }, splitLayout() {}, splitRects: () => [1],
    splitZone: () => ({ w: 1400, h: 800 }), visiblePaths: () => ['a', 'b'], S: { split: { ratios: { c: 0.5, r: 0.5 } } },
    $: () => ({ getBoundingClientRect: () => ({ left: 0, top: 0 }) }),
    document: { body: { classList: { add: (c) => cls.add(c), remove: (c) => cls.delete(c) } } },
    window: { addEventListener: (t, f) => { (L[t] = L[t] || new Set()).add(f); }, removeEventListener: (t, f) => { L[t] && L[t].delete(f); } },
  };
  vm.createContext(ctx);
  vm.runInContext(src.slice(at, end) + '\nglobalThis.splitDrag = splitDrag;', ctx);
  ctx.splitDrag({ preventDefault() {} }, 'c');
  const during = Object.values(L).reduce((n, s) => n + s.size, 0) + (cls.has('pdrag') ? 1 : 0);
  for (const f of [...(L[evt] || [])]) f({});
  const after = Object.values(L).reduce((n, s) => n + s.size, 0);
  eq(evt + ' : écouteurs posés', during, 5); eq(evt + ' : aucun écouteur ni pdrag restant', [after, cls.has('pdrag')], [0, false]); eq(evt + ' : tailles envoyées une fois', fit, 1);
}
process.exit(ko ? 1 : 0);
