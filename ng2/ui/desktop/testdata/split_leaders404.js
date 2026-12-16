// #404 : Ctrl/⌘+clic sur Teamleaders est ignoré (jamais d'entrée dans le groupe, ni de bascule en vue Teamleaders). Usage : node split_leaders404.js app.js
const fs = require('fs'), vm = require('vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
const at = src.indexOf('function leadersClick(');
if (at < 0) { console.log('KO : leadersClick absente de app.js'); process.exit(1); }
let d = 0, end = -1;
for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
const ctx = {}; vm.createContext(ctx); vm.runInContext(src.slice(at, end) + '\nglobalThis.f = leadersClick;', ctx);
let ko = 0; const eq = (n, g, w) => { if (g !== w) { console.log(`KO ${n} : ${g}, attendu ${w}`); ko++; } else console.log('OK ' + n); };
eq('clic simple', ctx.f({}), 'show'); eq('Ctrl+clic', ctx.f({ ctrlKey: true }), 'ignore'); eq('⌘+clic', ctx.f({ metaKey: true }), 'ignore'); eq('sans évènement', ctx.f(undefined), 'show');
// câblage : la pastille passe par leadersClick
if (!/lt\.onclick = \(e\) => \{ if \(leadersClick\(e\) === 'show'\)/.test(src)) { console.log('KO : lt.onclick ne passe pas par leadersClick'); ko++; } else console.log('OK câblage lt.onclick');
process.exit(ko ? 1 : 0);
