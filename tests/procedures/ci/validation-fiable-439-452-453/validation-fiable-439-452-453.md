# Procedure de Test — LOT-1 v8.4.0 : validation fiable (#439, #452, #453)

**Version** : 8.4.0.x
**Date** : 2026-12-24
**Testeur** : `qa`

Reference : `.claude/workflow/plan-v8.4.0.md` (LOT-1). Aucun test Go ecrit ici : `dev-backend` corrige les tests existants ; cette procedure les rejoue.

## Prerequis

- [ ] Conteneur de developpement, branche `milestone/v8.4.0`, arbre propre.
- [ ] Scenarios 1-4 : `go` ; aucun reseau sortant requis.
- [ ] Scenarios 5-6 : QUALIF deploye en 8.4.0.x, `QUALIF_KUBECONFIG` (voir `.claude/agents/environments/qualif.env`), backends.json de l'admin et de `ccoupel` mis a jour par `infra`.

## Scenarios

### Scenario 1 — #439 : `TestKubeconfigManquant275` sans reseau, moins de 5 s

**Execution** : AGENT — **Outils** : shell — **Prerequis** : aucun — **Issues** : #439

**Objectif** : le test n'ouvre plus de connexion vers `93.184.216.34` et termine en moins de 5 s, meme sans reseau sortant.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `grep -rn "93.184.216.34" ng2/ui/desktop/` | Aucune occurrence | | |
| 2 | `cd ng2 && go test -count=1 -v -run '^TestKubeconfigManquant275$' ./ui/desktop/` | `PASS`, duree du test `< 5s` | | |
| 3 | Meme commande dans un espace de noms reseau sans sortie : `unshare -rn sh -c "cd ng2 && go test -count=1 -run '^TestKubeconfigManquant275$' ./ui/desktop/"` (si `unshare` indisponible : `N/T` motive, l'etape 1 suffit) | `ok`, `< 5s` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — #439 : timeout des suites a 30 min

**Execution** : AGENT — **Outils** : shell, fichiers — **Prerequis** : aucun — **Issues** : #439

**Objectif** : `commands.test` porte `-timeout 30m` et la doc le rappelle.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `grep -n '"test"' .claude/project-config.json` | `cd ng2 && go test -timeout 30m ./...` | | |
| 2 | `grep -n "30 *m\|45 *m" ng2/docs/tests.md` | Rappel 30 min sans `-race`, 45 min avec | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — #452 : `TestCertify246HolderAdmitted` stable en repetition

**Execution** : AGENT — **Outils** : shell — **Prerequis** : aucun — **Issues** : #452

**Objectif** : le test ne depend plus d'un etat amorce par un autre test.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test -run '^TestCertify246HolderAdmitted$' -count=10 ./ui/desktop/` | `ok`, 10 executions, 0 echec | | |
| 2 | `cd ng2 && go test -run '^TestCertify246HolderAdmitted$' -count=1 -v ./ui/desktop/ \| grep -c SKIP` | `0` (pas de quarantaine `t.Skip`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — #452 : ordre aleatoire du paquet `./ui/desktop`

**Execution** : AGENT — **Outils** : shell — **Prerequis** : aucun — **Issues** : #452

**Objectif** : aucune dependance d'ordre ne fait echouer le paquet.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test -timeout 30m -shuffle=on -count=3 ./ui/desktop/` | `ok`, 0 echec sur 3 passes (noter les graines `-test.shuffle` affichees) | | |
| 2 | Si echec : rejouer avec la graine affichee, `-shuffle=<graine> -count=1` | Echec reproduit ou non, graine jointe au rapport (10 lignes utiles au plus) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — #453 : plus de WARN au demarrage QUALIF (admin)

**Execution** : AGENT — **Outils** : shell (`kubectl`) — **Prerequis** : `kubectl` sur le contexte QUALIF (`QUALIF_KUBECONFIG`), namespace `claude-qualif` — **Issues** : #453

**Objectif** : apres redemarrage, le backend k8s de l'admin ne declenche plus `backend.companion.error`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `KUBECONFIG=$QUALIF_KUBECONFIG kubectl -n claude-qualif rollout restart statefulset/claude-launcher-qualif && KUBECONFIG=$QUALIF_KUBECONFIG kubectl -n claude-qualif rollout status statefulset/claude-launcher-qualif --timeout=5m` | Pod `Ready` | | |
| 2 | `KUBECONFIG=$QUALIF_KUBECONFIG kubectl -n claude-qualif logs statefulset/claude-launcher-qualif --since=10m \| grep -c "namespace et pvc obligatoires"` | `0` | | |
| 3 | Meme logs, `grep "backend.companion.error"` | Aucune ligne pour ce motif (ou aucune du tout) | | |
| 4 | `backends.json` de l'admin : `pvc` = `claude-projects-qualif` | Present ; sauvegarde prealable dans `PRIVATE/QUALIF/` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — #453 : plus de WARN au demarrage QUALIF (`ccoupel`)

**Execution** : AGENT — **Outils** : shell (`kubectl`) — **Prerequis** : idem scenario 5, apres son redemarrage — **Issues** : #453

**Objectif** : meme resultat pour le compte `ccoupel` (decision #445 : admin compris).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `backends.json` de `ccoupel` : `pvc` = `claude-projects-qualif` | Present ; sauvegarde prealable dans `PRIVATE/QUALIF/` | | |
| 2 | Logs du demarrage du scenario 5, filtrer sur `ccoupel` et `backend.companion.error` | Aucun WARN « namespace et pvc obligatoires » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scenarios 1 a 6 PASS (tous `AGENT`, aucune validation humaine)
- [ ] Aucune regression : `cd ng2 && go test -timeout 30m ./...` vert

## Notes QA

Aucun scenario `HUMAIN` : la verification QUALIF est lisible dans les logs.
