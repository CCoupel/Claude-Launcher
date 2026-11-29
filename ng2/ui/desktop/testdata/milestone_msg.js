// #281 (J3) : la carte Milestone d'un projet d'utilisateur affiche milestoneMsg (jeton absent, 401/404…) à la place de la carte absente ; texte seul. app.js RÉEL.
// Usage : node milestone_msg.js app.js
const fs = require('fs'), vm = require('vm'), assert = require('assert');
const src = fs.readFileSync(process.argv[2], 'utf8');
const at = src.indexOf('function milestoneMsgBody('); let d = 0, end = -1;
for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
class N { constructor(t) { this.tag = t; this.children = []; this.className = ''; } append(...a) { for (const x of a) this.children.push(x); } appendChild(x) { this.append(x); return x; } text() { return this.children.map((c) => (typeof c === 'string' ? c : c.text())).join(''); } }
const ctx = { el: (t, c, x) => { const n = new N(t); if (c) n.className = c; if (x != null) n.append(String(x)); return n; } };
vm.createContext(ctx); vm.runInContext(src.slice(at, end) + '\nglobalThis.f = milestoneMsgBody;', ctx);
let ko = 0; const check = (n, f) => { try { f(); } catch (e) { ko++; console.log('KO', n, '—', e.message); } };
check('message jeton absent', () => { const b = ctx.f('milestones : jeton GitHub absent'); assert.ok(/jeton GitHub absent/.test(b.text()) && /t-orange/.test(b.children[0].className)); });
check('texte seul (pas de HTML)', () => { const b = ctx.f('<img src=x onerror=1>'); assert.ok(b.children[0].children[0] === '⚑ <img src=x onerror=1>'); });
check('branché dans renderCards, après la carte Milestone', () => assert.ok(/else if \(c\.milestoneMsg\) card\('Milestone', '', milestoneMsgBody\(c\.milestoneMsg\)\)/.test(src)));
if (ko) { console.log(ko + ' KO'); process.exit(1); } console.log('ok');
