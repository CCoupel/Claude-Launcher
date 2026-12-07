# Procedure de Test — LOT-6.1 : tests instables stabilises (#360, #331, #332, #364)

**Version** : 7.1.1 (QUALIF non concernee : sous-lot CI)
**Date** : 2026-12-06
**Testeur** : `qa` (tous les scenarios sont `AUTO`, aucune validation humaine)

Reference : `_work/reports/plan-lot6-20261206-141505.md` (LOT-6.1), `scripts/ci.sh`.

## Prerequis

- [ ] Environnement : conteneur de developpement, branche `milestone/v7.1.1` au SHA du sous-lot, arbre propre.
- [ ] Outils : `go` (avec `-race`, donc `gcc`), `nproc`, `yes`. Aucun vrai projet ni vrai `claude`.
- [ ] Charge : le script ci-dessous contraint le CPU (`GOMAXPROCS=2`) et lance des consommateurs de CPU en parallele ; il les arrete a la fin (`trap`).

## Critere

**0 echec sur N executions** de chaque test, avec `-race`, sous charge. N = 30 par defaut (`N=30`), 100 pour `TestPresenceSuccessionSamePid` si la duree le permet. Un seul echec = FAIL du scenario ; la sortie de l'echec est jointe au rapport (10 lignes utiles au plus).

## Scenarios

### Scenario 1 — #360 : `TestAdminDerriereLeProxyEtatEtFlux285` stable sous charge

**Validation** : AUTO — **Issues** : #360

**Objectif** : l'etat arrive sur le flux admin derriere le proxy, sans depasser la borne, sous `-race` et CPU contraint.

```bash
cd ng2
N=${N:-30}; LOAD=$(( $(nproc) > 1 ? $(nproc) : 1 ))
pids=""; trap 'kill $pids 2>/dev/null' EXIT
for i in $(seq "$LOAD"); do yes >/dev/null & pids="$pids $!"; done
GOMAXPROCS=2 go test -race -count="$N" -run '^TestAdminDerriereLeProxyEtatEtFlux285$' ./ui/desktop/ \
  && echo OK || echo ECHEC
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc ci-dessus | `ok` du paquet, affichage `OK`, **0 echec sur 30 executions** | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — #331 : `TestClaude286cVaultSymlinkAndPerms` stable sous charge

**Validation** : AUTO — **Issues** : #331

**Objectif** : le coffre (lien symbolique, permissions) ne produit plus d'echec intermittent ; en cas d'echec, le message d'erreur de l'onglet figure dans le diagnostic.

```bash
cd ng2
N=${N:-30}; LOAD=$(( $(nproc) > 1 ? $(nproc) : 1 ))
pids=""; trap 'kill $pids 2>/dev/null' EXIT
for i in $(seq "$LOAD"); do yes >/dev/null & pids="$pids $!"; done
GOMAXPROCS=2 go test -race -count="$N" -run '^TestClaude286cVaultSymlinkAndPerms$' ./ui/desktop/ \
  && echo OK || echo ECHEC
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc ci-dessus | `OK`, **0 echec sur 30 executions** | | |
| 2 | Si echec : relever le diagnostic | Le message d'erreur de l'onglet est present dans la sortie (`userterm_t4_test.go`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — #332 : `TestPresenceSuccessionSamePid` stable sous charge

**Validation** : AUTO — **Issues** : #332

**Objectif** : la succession de presence pour un meme PID (attente puis reprise, bornes 300 ms et 2 s) est stable sous `-race` et CPU contraint.

```bash
cd ng2
N=${N:-100}; LOAD=$(( $(nproc) > 1 ? $(nproc) : 1 ))
pids=""; trap 'kill $pids 2>/dev/null' EXIT
for i in $(seq "$LOAD"); do yes >/dev/null & pids="$pids $!"; done
GOMAXPROCS=2 go test -race -count="$N" -run '^TestPresenceSuccessionSamePid$' ./core/ \
  && echo OK || echo ECHEC
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc ci-dessus | `OK`, **0 echec sur 100 executions** (30 si la duree depasse le budget QA) | | |
| 2 | Verifier les seuls changements de production attendus | `git diff --stat <base>..HEAD -- ng2 ':!*_test.go'` : uniquement `ng2/core/presence.go` (6d6cda7 : `presencePoll`, pas d'attente reglable) et `ng2/ui/desktop/web.go` (28f628f : +1 ligne `app.changed()`, correctif #360) ; aucun autre fichier de production du sous-lot | | |
| 3 | Verifier la valeur par defaut du pas | `grep -n 'presencePoll *=' ng2/core/presence.go` : `tun.Of(250 * time.Millisecond)` (250 ms par defaut) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Les trois tests ensemble, deux passes consecutives

**Validation** : AUTO — **Issues** : #360 #331 #332

**Objectif** : pas d'interaction entre les trois tests quand ils tournent dans la meme passe de CI.

```bash
cd ng2
LOAD=$(( $(nproc) > 1 ? $(nproc) : 1 ))
pids=""; trap 'kill $pids 2>/dev/null' EXIT
for i in $(seq "$LOAD"); do yes >/dev/null & pids="$pids $!"; done
for pass in 1 2; do
  GOMAXPROCS=2 go test -race -count=10 -run '^(TestAdminDerriereLeProxyEtatEtFlux285|TestClaude286cVaultSymlinkAndPerms)$' ./ui/desktop/ || echo ECHEC
  GOMAXPROCS=2 go test -race -count=10 -run '^TestPresenceSuccessionSamePid$' ./core/ || echo ECHEC
done; echo FIN
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc ci-dessus | Aucun `ECHEC`, `FIN` affiche | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Trois CI vertes de suite, sans rerun

**Validation** : AUTO — **Issues** : #360 #331 #332 #364

**Objectif** : apres la livraison du sous-lot, trois executions consecutives de la CI sont vertes, sans relance manuelle (`attempt` = 1).

```bash
gh run list --branch milestone/v7.1.1 --limit 3 --json conclusion,attempt,headSha,databaseId \
  --jq '.[] | "\(.databaseId) \(.headSha[0:7]) \(.conclusion) attempt=\(.attempt)"'
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Pousser (ou laisser le teamleader pousser) le sous-lot ; attendre trois runs CI consecutifs apres le correctif | Les 3 runs : `success`, `attempt=1` | | |
| 2 | Aucun nom de test parmi les trois n'apparait dans un echec ni dans un `re-run` | Confirme dans les logs (`gh run view <id> --log-failed` vide) | | |

Si la CI distante n'est pas accessible a QA : rejouer `scripts/ci.sh` trois fois de suite (`for i in 1 2 3; do scripts/ci.sh || break; done`), 3 passes vertes.

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 6 — #364 : `TestWebAccessNoneKeepsHostOriginMethodAndJSONChecks` stable sous charge

**Validation** : AUTO — **Issues** : #364

**Objectif** : le test attend `/readyz` en 200 (echeance 30 s) avant d'interroger le serveur : plus d'echec intermittent sous `-race` et CPU contraint (correctif 14526ad).

```bash
cd ng2
N=${N:-30}; LOAD=$(( $(nproc) > 1 ? $(nproc) : 1 ))
pids=""; trap 'kill $pids 2>/dev/null' EXIT
for i in $(seq "$LOAD"); do yes >/dev/null & pids="$pids $!"; done
GOMAXPROCS=2 go test -race -count="$N" -run '^TestWebAccessNoneKeepsHostOriginMethodAndJSONChecks$' ./ui/desktop/ \
  && echo OK || echo ECHEC
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc ci-dessus | `OK`, **0 echec sur 30 executions** | | |
| 2 | Verifier le correctif | `grep -n 'readyz' ng2/ui/desktop/web184_test.go` : attente d'un 200 de `/readyz` avec echeance de 30 s avant les requetes | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scenarios 1 a 4 et 6 : 0 echec
- [ ] Scenario 5 : 3 CI vertes sans rerun (ou 3 passes locales de `scripts/ci.sh`)
- [ ] Aucun test existant modifie hors correction de stabilite (non-regression)

## Notes QA

