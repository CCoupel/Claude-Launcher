// #408 D1 : ceFiles (app.js) — configFiles peut répondre un refus {ok:false,msg} (pas une exception) ; l'éditeur ne doit
// jamais itérer un non-tableau (« CE.files is not iterable »). Usage : node ce_files408.js app.js
const fs = require('fs'), vm = require('vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
const at = src.indexOf('async function ceFiles(');
if (at < 0) { console.log('KO : ceFiles absente de app.js'); process.exit(1); }
let d = 0, end = -1;
for (let k = src.indexOf('{', at); k < src.length; k++) { if (src[k] === '{') d++; else if (src[k] === '}' && --d === 0) { end = k + 1; break; } }
let ko = 0; const log = [];
const files = [{ kind: 'backends.yaml' }];
const refus = { ok: false, code: 'forbidden', msg: "projet de l'hôte réservé à l'identité du poste" };
async function run(handler) {
  log.length = 0;
  const ctx = { CE: { project: 'P' }, call: async (m, a) => { log.push(a.path); return handler(a); }, Error, Array };
  vm.createContext(ctx);
  vm.runInContext(src.slice(at, end) + '\nglobalThis.ceFiles = ceFiles;', ctx);
  let res, err;
  try { res = await ctx.ceFiles('P'); } catch (e) { err = e.message; }
  return { res, err, project: ctx.CE.project };
}
const eq = (n, g, w) => { if (JSON.stringify(g) !== JSON.stringify(w)) { console.log(`KO ${n} : ${JSON.stringify(g)}, attendu ${JSON.stringify(w)}`); ko++; } else console.log('OK ' + n); };
(async () => {
  let r = await run(() => files);
  eq('tableau direct', [r.res, log], [files, ['P']]);
  r = await run((a) => (a.path ? refus : files));
  eq('refus avec projet → repli sans projet', [r.res, log, r.project], [files, ['P', ''], '']);
  r = await run(() => refus);
  eq('refus total → erreur lisible, pas de non-tableau', [r.res, r.err], [undefined, refus.msg]);
  process.exit(ko ? 1 : 0);
})();
