// #309 (M1 B, pastille de cause) et #320 nit 6 sur le app.js RÉEL : (1) projFlash échappe « \ » ET « " » dans le sélecteur de ligne (nit 6) ; (2) la ligne du projet arrêté porte la pastille « ⚠ <cause courte> »
// (infobulle = message complet, texte posé par textContent / title : jamais innerHTML) et la carte ÉTAT la ligne « ⚠ dernier échec : … ». Usage : node cause_arret309.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (re) => { const i = src.search(re); assert.ok(i >= 0, 'absent : ' + re); const one = src.slice(i, src.indexOf('\n', i)); if (/^(const|let) /.test(one) && /;\s*(\/\/.*)?$/.test(one)) return one; let d = 0; for (let k = src.indexOf('{', i); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(i, k + 1); } };
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };

check('nit 6 : le sélecteur de ligne échappe « \\ » avant « " »', () => {
  const sels = [];
  const ctx = { $: () => ({ textContent: '', dataset: {}, classList: { add() {}, remove() {} } }), S: { snap: { rows: [] } }, renderTree() {}, setTimeout() { return 0; }, clearTimeout() {}, console,
    document: { querySelector: (q) => { sels.push(q); return null; } }, projLabel: (p) => String(p), flash() {} };
  vm.createContext(ctx);
  vm.runInContext(grab(/function projFlash\(/) + '\nglobalThis.projFlash = projFlash;', ctx);
  ctx.projFlash('nas/ca\\t/pr"oj', 'x');
  const q = sels.find((s) => /data-path/.test(s));
  assert.ok(q, 'aucun sélecteur data-path : ' + JSON.stringify(sels));
  assert.ok(q.includes('ca\\\\t'), 'backslash non échappé (attendu « \\\\ ») : ' + q);
  assert.ok(q.includes('pr\\"oj'), 'guillemet non échappé : ' + q);
});

check('pastille de cause : libellés courts, infobulle = message complet, aucun innerHTML', () => {
  for (const l of ['outils manquants', 'stockage refusé', 'privilèges', 'démarrage trop long', 'échec du démarrage']) assert.ok(src.includes(l), 'libellé absent : ' + l);
  assert.ok(/failKind/.test(src) && /failMsg/.test(src) && /failAt/.test(src), 'champs failKind / failMsg / failAt non lus');
  assert.ok(/\.title\s*=[^;\n]*failMsg/.test(src), 'infobulle (title) du message complet absente');
  assert.ok(!/innerHTML[^;\n]*fail(Msg|Kind)/.test(src) && !/fail(Msg|Kind)[^;\n]*innerHTML/.test(src), 'cause injectée par innerHTML (échappement)');
  assert.ok(/⚠ ' ?\+|'⚠ |`⚠ |"⚠ /.test(src), 'texte « ⚠ <cause> » absent');
});

check('la ligne garde « arrêté » ; la pastille ne remplace pas l\'état', () => {
  assert.ok(/arrêté/.test(src), 'libellé « arrêté » absent');
  const i = src.search(/r\.failKind/);
  assert.ok(i >= 0, 'r.failKind non lu dans renderTree');
  assert.ok(!/stlabel[^\n]*failKind|failKind[^\n]*stlabel/.test(src.slice(Math.max(0, i - 200), i + 400)), 'la cause remplace le libellé d\'état');
});

check('carte ÉTAT : ligne « ⚠ dernier échec : <message> »', () => {
  assert.ok(/dernier échec/.test(src), 'ligne « dernier échec » absente');
  const j = src.search(/dernier échec/);
  assert.ok(/failMsg/.test(src.slice(Math.max(0, j - 400), j + 400)), 'le message complet n\'est pas rendu sur cette ligne');
});

if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0);
