// Œil du masquage des teammates (#188, #209) sur la carte Team d'un projet d'UTILISATEUR : la carte porte teamHead.hideIdle (usercards.go), l'œil existe comme chez l'admin et le clic écrit
// l'état du PROJET par projectApply {hideIdle} (méthode servie à l'utilisateur) ; app.js RÉEL, minuteries strictes. Usage : node hide_eye_user.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const grab = (re) => { const i = src.search(re); assert.ok(i >= 0, 'absent : ' + re); const one = src.slice(i, src.indexOf('\n', i)); if (/^(const|let) /.test(one) && /;\s*(\/\/.*)?$/.test(one)) return one; let d = 0; for (let k = src.indexOf('{', i); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) return src.slice(i, k + 1); } };
function strictT(fn) { return function () { 'use strict'; if (this !== undefined) throw new TypeError('Illegal invocation'); return fn.apply(undefined, arguments); }; }
class N { constructor(t) { this.tag = t; this.className = ''; this.style = {}; this.children = []; this.classList = { add: (c) => { this.className += ' ' + c; } }; this.listeners = {}; }
  setAttribute() {} addEventListener(n, f) { this.listeners[n] = f; } getBoundingClientRect() { return { left: 0, bottom: 0 }; } appendChild(x) { this.children.push(x); return x; } append(...a) { this.children.push(...a); } }
const calls = [];
const ctx = { el: (t, c) => { const n = new N(t); if (c) n.className = c; return n; }, EYE_OPEN: '<o>', EYE_SHUT: '<s>', hideBusy: {}, whoSpace: { admin: false, login: 'alice', backends: [] },
  call: async (m, a) => { calls.push([m, a]); return { ok: true }; }, flash() {}, flashBrief() {}, renderCards() {}, takeCards() {}, cardsCache: {}, S: { cursor: '' }, closeCtx() {}, hideOver: {},
  setTimeout: strictT(setTimeout), clearTimeout: strictT(clearTimeout), console };
vm.createContext(ctx);
const wanted = [/function hideEyeNext\(/, /function hideEyeView\(/, /function hideEyeApply\(/, /const hideG\b/, /const hideIcon\b/, /function hideEye\(/, /async function setHideIdle\(/, /function hideOverlay\(/];
vm.runInContext(wanted.map((re) => grab(re)).join('\n') + '\nglobalThis.F = { hideEye, hideEyeView };', ctx);
let ko = 0; const check = async (n, f) => { try { await f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
(async () => {
  const card = { path: 'd/cat/p', teamHead: { hideIdle: { mode: 'default', enabled: false, delay: 0, global: true } } }; // forme servie par usercards.go
  await check('la carte d\'un projet d\'utilisateur donne un œil cliquable (état « default »)', async () => {
    const hi = card.teamHead.hideIdle; assert.ok(hi && hi.mode, 'teamHead.hideIdle absent : pas d\'œil');
    const e = ctx.F.hideEye(card.path, hi); assert.ok(e && typeof e.onclick === 'function' && /st-default/.test(e.className));
    e.onclick({ stopPropagation() {} }); await new Promise((r) => setTimeout(r, 10));
    assert.ok(calls.some((c) => c[0] === 'projectApply' && c[1].path === card.path && c[1].hideIdle === 'auto'), JSON.stringify(calls));
  });
  await check('app.js : l\'œil n\'est affiché que si teamHead.hideIdle.mode existe (condition commune admin / utilisateur)', async () => assert.ok(/const hi = th\.hideIdle;\s*card\('Team', sub, tb, hi && hi\.mode \? hideEye\(c\.path, hi\) : null\)/.test(src)));
  if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok'); process.exit(0);
})();
