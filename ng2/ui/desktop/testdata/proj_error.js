// Erreur liée à un projet (#259, retour QUALIF .41) : le message NOMME le projet (« ⚠ cat/proj : erreur »), il est cliquable (sélection, dépliage des catégories repliées, visibilité),
// le projet est signalé dans l'arbre (errproj) un temps ; alerte serveur avec `project` cliquable ; parité admin / utilisateur. app.js RÉEL, minuteries strictes. Usage : node proj_error.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (re) => { const i = src.search(re); assert.ok(i >= 0, 'absent : ' + re); const one = src.slice(i, src.indexOf('\n', i)); if (/^(const|let) /.test(one) && /;\s*(\/\/.*)?$/.test(one)) return one; let d = 0; for (let k = src.indexOf('{', i); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(i, k + 1); } };
function strictT(fn) { return function () { 'use strict'; if (this !== undefined) throw new TypeError('Illegal invocation'); return fn.apply(undefined, arguments); }; }
function world(space) {
  const msg = { textContent: '', dataset: {}, title: '', classList: { add(c) { msg.cls.add(c); }, remove(c) { msg.cls.delete(c); } }, cls: new Set() };
  const rows = space === 'user'
    ? [{ kind: 'root', path: 'PROJETS', name: 'Mes projets', depth: -1 }, { kind: 'category', path: 'PROJETS/cat', name: 'cat', depth: 0 }, { kind: 'project', path: 'nas/cat/proj', name: 'proj', depth: 1 }]
    : [{ kind: 'root', path: '/r', name: 'r', depth: -1 }, { kind: 'category', path: '/r/cat', name: 'cat', depth: 0 }, { kind: 'project', path: '/r/cat/proj', name: 'proj', depth: 1 }];
  const st = { collapsed: [], selected: [], scrolled: [], renders: 0 };
  const ctx = { $: (id) => (id === 'msg' ? msg : { textContent: '' }), S: { snap: { rows }, treeShift: 0, cursor: '' }, levelOf: (r, sh) => (r.kind === 'root' ? 0 : r.depth + 1 - (sh || 0)),
    isCollapsed: (p) => st.collapsed.includes(p), setCollapsed: (p, on) => { st.collapsed = st.collapsed.filter((x) => x !== p); if (on) st.collapsed.push(p); }, select: (p) => st.selected.push(p),
    renderTree: () => { st.renders++; }, rowOf: (p) => rows.find((r) => r.path === p), transport: { call: async () => { throw new Error('tmux : session introuvable'); } },
    document: { querySelector: (q) => ({ scrollIntoView: (o) => st.scrolled.push([q, o.block]) }) },
    setTimeout: strictT(setTimeout), clearTimeout: strictT(clearTimeout), console };
  vm.createContext(ctx);
  vm.runInContext([/function flash\(/, /function projLabel\(/, /function projFlash\(/, /const isErrProj\b/, /function focusProject\(/, /const level = /, /const callP = /].map(grab).join('\n') + '\nglobalThis.F = { flash, projLabel, projFlash, isErrProj, focusProject, callP };', ctx);
  return { ctx, msg, st, rows, F: ctx.F };
}
let ko = 0; const check = async (n, f) => { try { await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message, process.env.DBG ? e.stack : ''); } };
(async () => {
  for (const [space, path] of [['admin', '/r/cat/proj'], ['utilisateur', 'nas/cat/proj']]) {
    await check(space + ' : le message nomme « cat/proj », cliquable ; projet signalé dans l\'arbre', async () => {
      const w = world(space === 'admin' ? 'admin' : 'user'); w.F.projFlash(path, 'ouverture impossible');
      assert.strictEqual(w.msg.textContent, '⚠ cat/proj : ouverture impossible'); assert.strictEqual(w.msg.dataset.path, path); assert.ok(w.msg.cls.has('link'));
      assert.ok(w.F.isErrProj(path) && !w.F.isErrProj('autre')); assert.ok(w.st.renders >= 1); assert.ok(w.st.scrolled.length >= 1, 'projet non rendu visible');
    });
    await check(space + ' : clic = projet sélectionné, catégories repliées dépliées, ligne visible', async () => {
      const w = world(space === 'admin' ? 'admin' : 'user'); w.st.collapsed = [w.rows[0].path, w.rows[1].path]; w.F.focusProject(path);
      assert.deepStrictEqual(w.st.collapsed, []); assert.deepStrictEqual(w.st.selected, [path]); assert.ok(w.st.scrolled.some((s) => s[1] === 'center'));
    });
  }
  await check('flash sans projet : message ordinaire, plus cliquable (le lien précédent est retiré)', async () => { const w = world('user'); w.F.projFlash('nas/cat/proj', 'x'); w.F.flash('⚠ autre'); assert.ok(!w.msg.dataset.path && !w.msg.cls.has('link')); });
  await check('exception d\'un appel lié à un projet : dite avec le projet, puis relancée', async () => {
    const w = world('user'); let thrown = false; try { await w.F.callP('nas/cat/proj', 'open', { path: 'nas/cat/proj' }); } catch (e) { thrown = true; }
    assert.ok(thrown && w.msg.textContent === '⚠ cat/proj : tmux : session introuvable');
  });
  await check('app.js : clic sur le message, alerte serveur avec `project` cliquable, ligne errproj dans l\'arbre', async () => {
    assert.ok(/\$\('msg'\)\.addEventListener\('click'/.test(src)); assert.ok(/else if \(a\.project\)/.test(src) && /focusProject\(a\.project\)/.test(src)); assert.ok(/classList\.add\('errproj'\)/.test(src));
  });
  await check('projets bloqués / ouverture / rafraîchissement : erreurs par projFlash', async () => { assert.ok(/projFlash\(path, why\)/.test(src) && /callP\(path, 'open'/.test(src) && /projFlash\(path, r\.msg \|\| 'rafraîchissement impossible'\)/.test(src)); });
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0);
})();
