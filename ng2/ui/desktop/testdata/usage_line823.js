// Hotfix v8.2.3 partie 3 : la ligne « données de … » de la boîte Consommation est TOUJOURS rendue, AVANT les barres, une seule fois, quel que soit l'état
// (donnée connue, inconnue, chargement, périmée) — elle ne s'ajoute ni ne se retire plus, donc les cartes ne bougent plus. renderHead de app.js RÉEL sous node.
// Usage : node usage_line823.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (name) => { const at = src.indexOf('function ' + name + '('); assert.ok(at >= 0, name + ' absent'); let d = 0, end = -1; for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } } return src.slice(at, end) + '\n'; };
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._tc = ''; this.title = ''; this.style = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove: () => {}, toggle: () => {}, contains: (c) => this.className.split(' ').includes(c) }; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', className: '', children: [], text: () => x } : x); }
  appendChild(x) { this.append(x); return x; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const byId = {};
const ctx = { console, S: { snap: null, filter: '', cursor: '' }, quitText: () => '', call: async () => ({}), focusProject() {}, diagBox() {},
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => (byId[id] = byId[id] || new N('x')) };
vm.createContext(ctx);
vm.runInContext(grab('renderHead') + '\nglobalThis.renderHead = renderHead;', ctx);
const bars = [{ label: '5 h', pct: 40, tone: 'blue', reset: '14:00', resetLevel: 'green' }, { label: '7 j', pct: 85, tone: 'yellow', reset: 'lun 08:00', limiting: true }];
const base = { version: 'Claude-Launcher-8.2.3', tpl: '5.24', alerts: [], login: '', status: '', msg: '' };
const STATES = {
  'donnée connue': { ...base, usage: bars, usageAt: '10:42' },
  'donnée inconnue (aucune heure)': { ...base, usage: bars },
  'chargement (ni barres ni heure)': { ...base, usage: [], usageMsg: '' },
  'chargement avec message': { ...base, usage: [], usageMsg: 'lecture en cours' },
  'donnée périmée avec cause': { ...base, usage: bars, stale: '⚠ données de 09:12 — HTTP 429' },
  'donnée périmée sans barres': { ...base, usage: [], stale: '⚠ données de 09:12' },
};
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
const render = (snap) => { ctx.S.snap = snap; ctx.renderHead(); return byId.usage; };
const dataLines = (u) => u.children.filter((c) => /\busage-data\b/.test(c.className || ''));
for (const [name, snap] of Object.entries(STATES)) {
  check(name + ' : une seule ligne « données de », en PREMIER, non vide', () => {
    const u = render(snap), dl = dataLines(u);
    assert.strictEqual(dl.length, 1, dl.length + ' ligne(s) « données de » (une attendue)');
    assert.strictEqual(u.children[0], dl[0], 'la ligne n\'est pas avant les barres / le message');
    assert.ok(dl[0].text().trim().length > 0 && /données de/.test(dl[0].text()), 'texte : ' + dl[0].text());
  });
  check(name + ' : aucun doublon de la cause hors de la ligne (plus d\'élément ajouté après les barres)', () => {
    const u = render(snap);
    if (snap.stale) assert.strictEqual(u.children.filter((c) => c.text && c.text().includes(snap.stale)).length, 1, 'la cause périmée apparaît ' + u.children.filter((c) => c.text && c.text().includes(snap.stale)).length + ' fois');
  });
}
check('donnée connue : l\'heure est affichée', () => assert.ok(/10:42/.test(dataLines(render(STATES['donnée connue']))[0].text())));
check('donnée inconnue : texte neutre (pas de ligne vide ni de retrait)', () => assert.ok(/—|…/.test(dataLines(render(STATES['donnée inconnue (aucune heure)']))[0].text())));
check('périmée : ligne en jaune, avec la cause', () => { const d = dataLines(render(STATES['donnée périmée avec cause']))[0]; assert.ok(/t-yellow/.test(d.className) && /429/.test(d.text())); });
check('structure stable : même nombre d\'éléments avant les barres dans tous les états avec barres', () => {
  const counts = ['donnée connue', 'donnée inconnue (aucune heure)', 'donnée périmée avec cause'].map((k) => { const u = render(STATES[k]); return u.children.length; });
  assert.ok(counts.every((c) => c === counts[0]), 'nombre d\'enfants du bloc par état : ' + counts.join(', '));
});
check('transition connue → périmée → connue : le nombre d\'éléments du bloc ne change pas', () => {
  const a = render(STATES['donnée connue']).children.length, b = render(STATES['donnée périmée avec cause']).children.length, c = render(STATES['donnée connue']).children.length;
  assert.ok(a === b && b === c, [a, b, c].join(' → '));
});
check('la ligne tient sur une seule ligne (CSS : pas de repli ni de masquage)', () => {
  const css = fs.readFileSync(process.argv[2].replace(/app\.js$/, 'style.css'), 'utf8');
  const m = css.match(/#usage \.usage-data\s*\{([^}]*)\}/); assert.ok(m, 'règle #usage .usage-data absente');
  assert.ok(/nowrap/.test(m[1]) && /min-height/.test(m[1]) && !/display\s*:\s*none/.test(m[1]), m[1]);
});
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
