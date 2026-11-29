// Simulation (node) — #275 GATE : copier-coller dans un terminal d'un projet d'utilisateur. app.js RÉEL : terminalKey, clipPaste, clipCopy,
// clipRead, clipWrite. Le serveur de l'utilisateur répond « unavailable » (comme l'admin en navigateur) ET, par défense, une erreur : dans
// les deux cas le presse-papiers du NAVIGATEUR prend le relais (Ctrl+V colle, Ctrl+Maj+C copie).
// Usage : node clipboard_user.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
function grab(sig) {
  const at = src.indexOf(sig); if (at < 0) { console.log('KO : ' + sig + ' absente'); process.exit(1); }
  const open = src.indexOf('{', src.indexOf(')', at)); let d = 0;
  for (let k = open; k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(at, k + 1); }
}
const code = ['async function clipCall', 'async function clipWrite', 'async function clipRead', 'async function clipCopy', 'async function clipPaste', 'function terminalKey']
  .map((s) => grab(s + '(')).join('\n');
let ko = 0; const check = async (n, f) => { try { await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
function world(serverMode) {
  const w = { flashes: [], pasted: [], written: [], S: { prefix: false, view: 'p' }, window: { isSecureContext: true } };
  w.transport = { call: async (m) => { if (serverMode === 'error') throw new Error(m + ' : indisponible dans votre espace'); return { ok: false, unavailable: true }; } };
  w.navigator = { clipboard: { readText: async () => 'texte du navigateur', writeText: async (t) => { w.written.push(t); } } };
  w.flashBrief = (m) => w.flashes.push(m);
  w.$ = () => ({ classList: { contains: () => true } }); // boîte modale fermée
  w.cycleTab = () => {}; w.detachTab = () => {}; w.helpBox = () => {};
  vm.createContext(w); vm.runInContext(code, w);
  return w;
}
const key = (o) => Object.assign({ type: 'keydown', ctrlKey: false, shiftKey: false, altKey: false, key: '', prevented: false, preventDefault() { this.prevented = true; } }, o);
(async () => {
  for (const mode of ['unavailable', 'error']) {
    await check(mode + ' : Ctrl+V colle le texte du presse-papiers', async () => {
      const w = world(mode), clip = { term: { paste: (t) => w.pasted.push(t), hasSelection: () => true, getSelection: () => 'sél' }, readOnly: () => false };
      const ev = key({ ctrlKey: true, key: 'v' });
      assert.strictEqual(w.terminalKey(ev, clip), false); assert.ok(ev.prevented);
      await new Promise((r) => setTimeout(r, 20));
      assert.deepStrictEqual(w.pasted, ['texte du navigateur'], 'collé : ' + JSON.stringify(w.pasted) + ' messages ' + w.flashes);
    });
    await check(mode + ' : Ctrl+Maj+C copie la sélection', async () => {
      const w = world(mode), clip = { term: { paste: () => {}, hasSelection: () => true, getSelection: () => 'sél' }, readOnly: () => false };
      assert.strictEqual(w.terminalKey(key({ ctrlKey: true, shiftKey: true, key: 'C' }), clip), false);
      await new Promise((r) => setTimeout(r, 20));
      assert.deepStrictEqual(w.written, ['sél'], 'copié : ' + JSON.stringify(w.written) + ' messages ' + w.flashes);
    });
  }
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
