// #446 : carte Milestone (arbre) — fonctions RÉELLES de app.js extraites sous node.
const fs = require('fs'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const body = src.slice(src.indexOf('const msOpen'), src.indexOf('// Corps de la carte Milestone quand'));
class N { constructor(t){this.tag=t;this.children=[];this.className='';this.style={};this.text='';this.title='';}
  append(...a){for(const x of a){ if(x&&x.isFrag){this.children.push(...x.children);} else this.children.push(typeof x==='string'?{text:x,children:[],className:''}:x);} }
  appendChild(x){this.append(x);} }
const el = (tag, cls, txt) => { const n = new N(tag); n.className = cls || ''; n.text = txt || ''; return n; };
const document = { createDocumentFragment: () => { const n = new N('frag'); n.isFrag = true; return n; } };
let rendered = 0; const renderCards = () => { rendered++; };
const M = new Function('el', 'document', 'renderCards', body + ';return {msStateLabel,msHex,msTone,msParentId,msShortSub,msPct,msDefaultOpen,msIsOpen,msTree,msOpen};')(el, document, renderCards);

const flat = (n, out = []) => { out.push(n); for (const c of n.children || []) flat(c, out); return out; };
const txt = (n) => flat(n).map(x => x.text || '').join('|');
const rows = (n) => flat(n).filter(x => /\bmsrow\b/.test(x.className));
const ids = (n) => rows(n).map(r => txt(r));

// helpers purs
assert.strictEqual(M.msStateLabel('SANS PHASE'), 'SANS ÉTAT'); assert.strictEqual(M.msStateLabel('FERMÉE'), 'FERMÉE'); assert.strictEqual(M.msStateLabel('EN COURS'), 'EN COURS');
assert.strictEqual(M.msHex({ a: 'A1b2C3' }, 'a'), '#A1b2C3');
for (const bad of ['red', '#fff', '12345', '12345g', 'url(javascript:1)', '', undefined]) assert.strictEqual(M.msHex({ a: bad }, 'a'), '', 'couleur invalide : ' + bad);
assert.strictEqual(M.msHex(undefined, 'a'), ''); assert.strictEqual(M.msHex({}, 'a'), '');
assert.strictEqual(M.msParentId('LOT-2.1'), 'LOT-2'); assert.strictEqual(M.msParentId('LOT-2'), ''); assert.strictEqual(M.msParentId(''), '');
assert.strictEqual(M.msShortSub('LOT-2.1'), '2.1');
assert.strictEqual(M.msPct(1, 4), 25); assert.strictEqual(M.msPct(0, 0), 0); assert.strictEqual(M.msPct(3, 3), 100);
assert.strictEqual(M.msTone('EN COURS'), 't-yellow'); assert.strictEqual(M.msTone('INCONNU'), 't-blue');

// dépliage par défaut
assert.strictEqual(M.msDefaultOpen('ms', null, {}), false, 'milestones repliés par défaut');
const ctx = { cur: true, curId: 'LOT-2.2' };
assert.strictEqual(M.msDefaultOpen('lot', ctx, { id: 'LOT-2.2', status: 'à venir', current: true }), true, 'unité en cours');
assert.strictEqual(M.msDefaultOpen('lot', ctx, { id: 'LOT-2', status: 'à venir' }), true, 'parent de l\'unité en cours');
assert.strictEqual(M.msDefaultOpen('lot', ctx, { id: 'LOT-1', status: 'livré' }), false, 'lot livré replié');
assert.strictEqual(M.msDefaultOpen('lot', ctx, { id: 'LOT-3', status: 'à venir' }), false, 'lot à venir replié');
assert.strictEqual(M.msDefaultOpen('lot', ctx, { id: 'LOT-4', status: 'en cours' }), true);
assert.strictEqual(M.msDefaultOpen('lot', ctx, { id: 'LOT-5', status: 'à valider' }), true);
assert.strictEqual(M.msDefaultOpen('lot', { cur: false, curId: '' }, { id: 'LOT-2', status: 'à venir' }), false, 'milestone non en cours : rien déplié d\'office');
for (const s of ['EN COURS', 'EN REVIEW', 'LOT A VALIDER', 'A PUBLIER']) assert.strictEqual(M.msDefaultOpen('grp', null, { state: s }), true, s);
for (const s of ['SANS PHASE', 'VALIDE', 'FERMÉE', 'DONE']) assert.strictEqual(M.msDefaultOpen('grp', null, { state: s }), false, s);

// arbre : milestones repliés par défaut
const card = () => ({
  colors: { 'LOT-1': 'ff0000', 'EN COURS': 'zzz' },
  list: [
    { title: 'v8.3.0', current: true, open: 2, closed: 1, lots: [
      { id: 'LOT-1', status: 'livré', total: 1, done: 1, bar: [{ state: 'FERMÉE', n: 1 }], groups: [{ state: 'FERMÉE', n: 1, issues: [{ number: 10, title: 'fermée' }] }] },
      { id: 'LOT-2', status: 'en cours', total: 2, done: 0, bar: [], subs: [
        { id: 'LOT-2.1', status: 'livré', total: 1, bar: [], groups: [{ state: 'FERMÉE', n: 1, issues: [{ number: 21, title: 'sub1' }] }] },
        { id: 'LOT-2.2', status: 'en cours', current: true, total: 1, bar: [], groups: [{ state: 'EN COURS', n: 1, issues: [{ number: 22, title: 'sub2', blocked: true }] }] } ] },
      { id: 'LOT-3', status: 'à venir', total: 1, bar: [], groups: [{ state: 'SANS PHASE', n: 1, issues: [{ number: 3, title: 'lot3' }] }] } ] },
    { title: 'v8.4.0', open: 1, closed: 0, groups: [{ state: 'SANS PHASE', n: 1, issues: [{ number: 500, title: 'x' }] }] },
  ] });
let tree = M.msTree('p1', card());
let t = txt(tree);
assert.strictEqual(rows(tree).filter(r => / ms\b/.test(' ' + r.className)).length, 2, 'deux milestones');
assert.ok(t.includes('v8.3.0') && t.includes('v8.4.0'));
assert.ok(!t.includes('LOT-2') && !t.includes('#22'), 'milestones repliés : aucun lot visible : ' + t);
assert.ok(t.includes('en cours') && t.includes('⚑'), 'le milestone en cours est marqué');

// déplié : seule l'unité en cours (et son parent) est dépliée
M.msOpen.p1 = { 'ms:v8.3.0': true };
tree = M.msTree('p1', card()); t = txt(tree);
for (const id of ['LOT-1', 'LOT-2', 'LOT-3', '2.1', '2.2']) assert.ok(t.includes(id), 'lot ' + id + ' absent : ' + t);
assert.ok(t.includes('sub2') && t.includes('#22'), 'issues de l\'unité en cours visibles');
assert.ok(t.includes('⛔'), 'issue bloquée signalée');
assert.ok(!t.includes('lot3') && !t.includes('fermée') && !t.includes('sub1'), 'lots livrés / à venir repliés : ' + t);
assert.ok(t.includes('SANS ÉTAT') === false, 'groupe SANS PHASE non affiché tant que son lot est replié');
assert.ok(!t.includes('v8.4.0') === false, 'v8.4.0 toujours listé');
assert.ok(!t.includes('#500'), 'v8.4.0 resté replié');

// couleur GitHub du label : appliquée si valide ; repli sur le thème sinon
const lot1 = flat(tree).find(n => n.text === 'LOT-1');
assert.ok(lot1 && lot1.style.color === '#ff0000', 'couleur du label LOT-1');
const grp = flat(tree).find(n => n.text === 'EN COURS');
assert.ok(grp && !grp.style.color && /t-yellow/.test(grp.className), 'couleur invalide : repli sur le thème');

// milestone sans lots : groupes d'état directs ; clic = bascule via msToggle
M.msOpen.p1['ms:v8.4.0'] = true;
tree = M.msTree('p1', card()); t = txt(tree);
assert.ok(t.includes('SANS ÉTAT') && !t.includes('SANS PHASE'), 'libellé SANS ÉTAT : ' + t);
const r84 = rows(tree).find(r => txt(r).includes('v8.4.0'));
const before = rendered; r84.onclick({ stopPropagation() {} });
assert.strictEqual(rendered, before + 1, 'clic : rerendu'); assert.strictEqual(M.msOpen.p1['ms:v8.4.0'], false, 'clic : bascule');

// l'état d'ouverture est par chemin (projet) : un autre projet reste replié
assert.ok(!txt(M.msTree('p2', card())).includes('LOT-2'), 'état d\'ouverture d\'un autre projet');
console.log('ok');
