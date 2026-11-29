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
const code = ['function clDbg', 'function clipFail', 'async function clipCall', 'async function clipWrite', 'async function clipRead', 'async function clipCopy', 'async function clipPaste', 'function terminalKey']
  .map((s) => grab(s + '(')).join('\n');
let ko = 0; const check = async (n, f) => { try { await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
function world(serverMode) {
  const w = { flashes: [], pasted: [], written: [], S: { prefix: false, view: 'p' }, window: { isSecureContext: true } };
  w.transport = { call: async (m) => { if (serverMode === 'error') throw new Error(m + ' : indisponible dans votre espace'); return { ok: false, unavailable: true }; } };
  w.navigator = { clipboard: { readText: async () => 'texte du navigateur', writeText: async (t) => { w.written.push(t); } } };
  w.flashBrief = (m) => w.flashes.push(m); w.flash = (m) => w.flashes.push(m); w.localStorage = { getItem: () => (w.debug ? '1' : null) }; w.console = { log: (...a) => w.logs.push(a.join(' ')) }; w.logs = [];
  w.$ = () => ({ classList: { contains: () => true } }); // boîte modale fermée
  w.isWebClient = () => true; w.cycleTab = () => {}; w.detachTab = () => {}; w.helpBox = () => {};
  vm.createContext(w); vm.runInContext(code, w);
  return w;
}
const key = (o) => Object.assign({ type: 'keydown', ctrlKey: false, shiftKey: false, altKey: false, key: '', prevented: false, preventDefault() { this.prevented = true; } }, o);
(async () => {
  for (const mode of ['unavailable', 'error']) {
    await check(mode + ' : clic droit (clipPaste) colle le texte du presse-papiers', async () => {
      const w = world(mode), clip = { term: { paste: (t) => w.pasted.push(t), hasSelection: () => true, getSelection: () => 'sél' }, readOnly: () => false };
      await w.clipPaste(clip); // chemin du clic droit (navigator.clipboard) : inchangé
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
  // échec : message PERSISTANT (flash, pas flashBrief) avec la cause ; diagnostic clDebug=1 : chaque étape journalisée
  await check('lecture refusée : message persistant avec la cause', async () => {
    const w = world('unavailable'); w.navigator.clipboard.readText = async () => { const e = new Error('Read permission denied.'); e.name = 'NotAllowedError'; throw e; };
    const clip = { term: { paste: () => w.pasted.push('x') }, readOnly: () => false };
    await w.clipPaste(clip); await new Promise((r) => setTimeout(r, 20));
    assert.ok(w.flashes.some((m) => /Collage impossible/.test(m) && /NotAllowedError/.test(m)), 'messages ' + JSON.stringify(w.flashes));
    assert.strictEqual(w.pasted.length, 0);
  });
  await check('clDebug=1 : étapes journalisées', async () => {
    const w = world('unavailable'); w.debug = true;
    const clip = { term: { paste: (t) => w.pasted.push(t) }, readOnly: () => false };
    w.terminalKey(key({ ctrlKey: true, key: 'v' }), clip); await w.clipPaste(clip); await new Promise((r) => setTimeout(r, 20));
    for (const step of ['keydown', 'collage : évènement natif paste', 'clipPaste', 'clipCall → clipboardRead', 'readText OK', 'term.paste']) assert.ok(w.logs.some((l) => l.includes(step)), 'étape absente : ' + step + ' / ' + JSON.stringify(w.logs));
  });
  await check('sans clDebug : aucune trace', async () => {
    const w = world('unavailable'); const clip = { term: { paste: () => {} }, readOnly: () => false };
    w.terminalKey(key({ ctrlKey: true, key: 'v' }), clip); await w.clipPaste(clip); await new Promise((r) => setTimeout(r, 20));
    assert.strictEqual(w.logs.length, 0);
  });
  // #275 cycle 2 : navigateur -> Ctrl+V / Maj+Inser laissent l'évènement natif « paste » (pas de preventDefault, pas de readText) ; fenêtre native -> chemin Go
  for (const k of [{ ctrlKey: true, key: 'v' }, { ctrlKey: true, shiftKey: true, key: 'V' }, { shiftKey: true, key: 'Insert' }]) {
    await check('navigateur : ' + JSON.stringify(k) + ' = évènement natif paste', async () => {
      const w = world('unavailable'), clip = { term: { paste: (t) => w.pasted.push(t) }, readOnly: () => false };
      const ev = key(k); assert.strictEqual(w.terminalKey(ev, clip), false); assert.ok(!ev.prevented, 'preventDefault bloquerait le paste natif');
      await new Promise((r) => setTimeout(r, 20)); assert.deepStrictEqual(w.pasted, [], 'readText ne doit pas être appelé');
    });
  }
  await check('fenêtre native : Ctrl+V reste pris par clipPaste', async () => {
    const w = world('unavailable'); w.isWebClient = () => false;
    const clip = { term: { paste: (t) => w.pasted.push(t) }, readOnly: () => false };
    const ev = key({ ctrlKey: true, key: 'v' }); assert.strictEqual(w.terminalKey(ev, clip), false); assert.ok(ev.prevented);
    await new Promise((r) => setTimeout(r, 20)); assert.deepStrictEqual(w.pasted, ['texte du navigateur']);
  });
  if (ko) { console.log(ko + ' KO'); process.exit(1); }
  console.log('ok');
})();
