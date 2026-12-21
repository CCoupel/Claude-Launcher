// #437 (M2 B, contracts/env-steps.md §7.1) — éditeur des étapes : stepsToText / textToSteps (fonctions pures) exécutés sur le settings.js RÉEL. Usage : node envsteps437_ui.js settings.js
// Règles ES10 : seules les lignes « ## » séparent les étapes ; texte sans « ## » = UNE étape chaîne ; échappement par « \ » ; aller-retour sans perte ; liste non modifiée = aucune écriture.
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const ADMIN = { admin: false, login: 'ccoupel', backends: [], administration: true }; // v8 : l'admin est une identité à capacités (plus de `space` absent)
const byId = {};
class N {
  constructor(t) { this.tag = t; this.children = []; this.className = ''; this._id = ''; this._tc = ''; this.disabled = false; this.value = ''; this.style = {}; this.dataset = {};
    this.classList = { add: (c) => { this.className += ' ' + c; }, remove: () => {}, toggle: () => {}, contains: (c) => this.className.split(' ').includes(c) }; }
  set id(v) { this._id = v; byId[v] = this; } get id() { return this._id; }
  append(...a) { for (const x of a) this.children.push(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  appendChild(x) { this.append(x); return x; }
  prepend(...a) { for (const x of a.reverse()) this.children.unshift(typeof x === 'string' ? { tag: '#t', text: () => x, children: [] } : x); }
  get lastChild() { return this.children[this.children.length - 1]; } get firstChild() { return this.children[0]; }
  addEventListener() {} contains() { return false; } focus() {} remove() {} querySelectorAll() { return []; } querySelector() { return null; }
  set textContent(v) { if (v === '') this.children = []; this._tc = v; } get textContent() { return this._tc; }
  text() { return this._tc + this.children.map((c) => (c.text ? c.text() : '')).join(' '); }
}
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const calls = [];
const ctx = {
  document: { createElement: (t) => new N(t), activeElement: null, querySelectorAll: () => [] }, console, window: {}, setTimeout, setInterval() {}, clearTimeout() {}, confirm: () => true,
  el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; },
  $: (id) => byId[id] || new N('x'),
  r1Gate: (x) => x, r1Admin: () => false, r1Denied: () => false, R1_TIP: '', flash() {}, openModal() {}, closeModal() {},
  whoSpace: { admin: false, login: 'alice', backends: [] },
  ENV_LOCK_MSG: 'verrou', pjRenderMerged() {}, envLock: (row, k, src) => ({ locked: !!(src && src.envLocked) || !!(row && row.open), why: 'verrou' }), stRender() {}, stRenderFoot() {}, stRenderPage() {}, stPoll() {},
  call: async (m, a) => {
    calls.push([m, a]);
    if (m === 'userBackendAdd') return { ok: true, backend: { name: a.backend.name, type: a.backend.type }, warnings: [] };
    if (m === 'configModel') return { exists: true, path: 'backends.yaml', mtime: 'm1', problems: [], model: { backends: [{ name: 'k8s-maison', type: 'k8s', namespace: 'claude-alice', pvc: 'projets-alice', kubeconfig: true }], pools: [], defaults: {}, images: [] } };
    return {};
  },
};
N.prototype.querySelectorAll = function (sel) { const tags = sel.split(',').map((x) => x.trim()), out = []; walk(this, (n) => { if (n !== this && tags.includes(n.tag)) out.push(n); }); return out; }; // sélecteur de balises seulement
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\nglobalThis.__t = { stepsToText, textToSteps, stepsChange, stepsErrors, stepsSummary };', ctx);
const { stepsToText, textToSteps, stepsChange, stepsErrors } = ctx.__t;
const J = (x) => JSON.stringify(x);
let ko = 0;
const check = (name, fn) => { try { fn(); } catch (e) { ko++; console.log('KO', name, '—', e.message); } };
const read = (t) => J(textToSteps(t, 'setup').steps);
const errs = (t) => textToSteps(t, 'setup').errors;

check('texte sans ## : UNE étape chaîne (même avec des lignes vides)', () => { assert.strictEqual(read('V=1\n\nif [ -n "$V" ]; then\n  echo $V\nfi'), J(['V=1\n\nif [ -n "$V" ]; then\n  echo $V\nfi'])); });
check('une seule ligne', () => { assert.strictEqual(read('npm ci'), J(['npm ci'])); });
check('texte vide ou blanc : aucune étape', () => { assert.strictEqual(read(''), '[]'); assert.strictEqual(read('  \n\n  '), '[]'); });
check('## nom ouvre une étape objet', () => { assert.strictEqual(read('## Go\nV=1\necho $V'), J([{ name: 'Go', run: ['V=1', 'echo $V'] }])); });
check('## seul ouvre une étape chaîne', () => { assert.strictEqual(read('a\n##\nb\nc'), J(['a', 'b\nc'])); });
check('texte avant le premier ## : première étape chaîne', () => { assert.strictEqual(read('avant\n## N\nx\n##\ny'), J(['avant', { name: 'N', run: ['x'] }, 'y'])); });
check('##x et #x sont des lignes ordinaires', () => { assert.strictEqual(read('##x\n#y\n### z'), J(['##x\n#y\n### z'])); });
check('lignes vides en bord retirées, intérieures gardées (objet : commande vide)', () => { assert.strictEqual(read('## N\n\na\n\nb\n\n'), J([{ name: 'N', run: ['a', '', 'b'] }])); });
check('nom : espaces de bord retirés', () => { assert.strictEqual(read('##   Mon nom  \nx'), J([{ name: 'Mon nom', run: ['x'] }])); });
check('fins de ligne CRLF', () => { assert.strictEqual(read('## N\r\na\r\n##\r\nb'), J([{ name: 'N', run: ['a'] }, 'b'])); });
// échappement
check('\\## titre → ligne « ## titre » (pas un en-tête)', () => { assert.strictEqual(read('echo\n\\## titre\nfin'), J(['echo\n## titre\nfin'])); });
check('\\\\## → \\## ; \\rm inchangé ; \\ seul → ligne vide gardée', () => { assert.strictEqual(read('\\\\## x\n\\rm\n\\\nb'), J(['\\## x\n\\rm\n\nb'])); });
// refus
check('étape nommée sans commande : refus avec le numéro de ligne', () => { const e = errs('a\n## Vide\n\n## Autre\nx'); assert.strictEqual(e.length, 1); assert.strictEqual(e[0].line, 2); assert.ok(/ligne 2/.test(e[0].msg) && /Vide/.test(e[0].msg), e[0].msg); });
check('nom de plus de 80 caractères : refus ; 80 : admis', () => { assert.strictEqual(errs('## ' + 'x'.repeat(81) + '\ncmd').length, 1); assert.strictEqual(errs('## ' + 'x'.repeat(80) + '\ncmd').length, 0); });
check('nom avec caractère de contrôle : refus', () => { assert.strictEqual(errs('## a\u0007b\ncmd').length, 1); });
check('refus : le texte n\'est jamais modifié ni réécrit ; stepsErrors les remonte en erreurs', () => { const ps = ctx.__t.stepsErrors({ setup: '## V\n' }, ['setup']); assert.strictEqual(ps.length, 1); assert.strictEqual(ps[0].severity, 'error'); });
// écriture
check('écriture : première étape chaîne sans en-tête, autres chaînes « ## », objet « ## nom », ligne vide avant chaque en-tête', () => { assert.strictEqual(stepsToText(['a', 'b\nc', { name: 'N', run: ['x', 'y'] }]), 'a\n\n##\nb\nc\n\n## N\nx\ny'); });
check('écriture : première étape objet', () => { assert.strictEqual(stepsToText([{ name: 'N', run: ['x'] }, 'z']), '## N\nx\n\n##\nz'); });
check('écriture : chaîne blanche ignorée ; liste vide / non tableau → vide', () => { assert.strictEqual(stepsToText(['  ', 'a']), 'a'); assert.strictEqual(stepsToText([]), ''); assert.strictEqual(stepsToText(undefined), ''); });
check('écriture : une ligne « ## … » d\'une commande est échappée', () => { assert.strictEqual(stepsToText(['echo', ]), 'echo'); assert.ok(stepsToText(['a\n## faux\nb']).includes('\\## faux')); });
// aller-retour
const arrays = [
  ['npm ci'], ['a\nb'], ['a', 'b'], ['a\n\nb'], [{ name: 'N', run: ['x'] }], [{ name: 'N', run: ['x', '', 'y'] }, 'z', { name: 'M', run: ['w'] }],
  ['a', { name: 'N', run: ['x'] }, 'c\nd'], ['echo\n## faux titre\nfin'], ['\\## déjà échappé'], ['\\\\\\## trois'], ['x\n\\\ny'], [{ name: 'N', run: ['## dans une commande', 'ok'] }],
  ['## commence par un titre'], ['\n## bord'], ['bord ##\n##x'],
];
arrays.forEach((a, i) => check('aller-retour #' + i + ' ' + J(a), () => { const r = textToSteps(stepsToText(a), 'setup'); assert.strictEqual(r.errors.length, 0); assert.strictEqual(J(r.steps), J(a)); }));
check('texte → tableau → texte : stable (écriture canonique)', () => { const t = stepsToText(textToSteps('a\n##\nb\n\n\n## N\nc', 'setup').steps); assert.strictEqual(stepsToText(textToSteps(t, 'setup').steps), t); });
// liste non modifiée → aucune écriture
check('stepsChange : texte identique → null', () => { const t = stepsToText(['a', { name: 'N', run: ['x'] }]); assert.strictEqual(stepsChange(t, t, 'setup'), null); });
check('stepsChange : même lecture, texte différent (espaces, lignes vides de bord) → null', () => { assert.strictEqual(stepsChange('a\n\n\n##\nb\n', 'a\n\n##\nb', 'setup'), null); });
check('stepsChange : modification réelle → { empty:false, value }', () => { const c = stepsChange('a\n##\nc', 'a\n##\nb', 'setup'); assert.strictEqual(J(c), J({ empty: false, value: ['a', 'c'] })); });
check('stepsChange : tout effacer → empty', () => { const c = stepsChange('', 'a', 'setup'); assert.strictEqual(c.empty, true); assert.strictEqual(J(c.value), '[]'); });
check('stepsChange : texte refusé → null (rien d\'envoyé)', () => { assert.strictEqual(stepsChange('## V\n', 'a', 'setup'), null); });
check('stepsChange : ne touche pas à la forme des étapes non modifiées (objet reste objet)', () => { const o = stepsToText([{ name: 'N', run: ['x'] }, 'b']); const c = stepsChange(o + '\ny', o, 'setup'); assert.strictEqual(J(c.value), J([{ name: 'N', run: ['x'] }, 'b\ny'])); });
if (ko) { console.log(ko + ' échec(s)'); process.exit(1); }
console.log('OK');
