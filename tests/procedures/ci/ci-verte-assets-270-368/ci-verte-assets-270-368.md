# Procedure de Test — LOT-1 v7.2.0 : CI verte apres la PR #273 (#270) et assets de release inchanges (#368)

**Version** : 7.2.0 (sous-lot CI, QUALIF non concernee)
**Date** : 2026-12-07
**Testeur** : `qa` (tous les scenarios sont `AUTO`, aucune validation humaine)

Reference : `_work/reports/plan-v7.2.0.md` (LOT-1, points 2 et 3), `.github/workflows/{ng2-tests,ci-branch,release}.yml`.

## Prerequis

- [ ] Branche `milestone/v7.2.0` contenant la fusion de `fix/tests-attentes-270` (`2a86aa5`), poussee sur GitHub ; arbre propre.
- [ ] Outils : `gh` authentifie, `git`, `go`, `sha256sum`, `grep`, `actionlint` (si absent : signaler, scenario 2 etape 4 = N/T).
- [ ] Aucune release ni tag n'est cree : le scenario 3 rejoue la compilation en local, sans publier.

## Scenarios

### Scenario 1 — #270 : 3 CI completes successives vertes (ubuntu + Windows), sans rerun

**Validation** : AUTO — **Issues** : #270

**Objectif** : apres la fusion de la PR #273, trois executions successives de la CI sur la branche du milestone passent entierement (jobs ubuntu **et** Windows), chacune sur un run distinct (pas de « Re-run »).

```bash
BR=milestone/v7.2.0
git merge-base --is-ancestor 2a86aa5 origin/$BR && echo "273 integree" || echo "273 ABSENTE"
# Declencher 3 runs successifs (commits vides ou workflow_dispatch), attendre chacun avant le suivant
for i in 1 2 3; do
  gh workflow run ng2-tests.yml --ref $BR 2>/dev/null || git commit --allow-empty -m "ci: passe $i (#270)" && git push origin $BR
  sleep 20
  RUN=$(gh run list --branch $BR --limit 1 --json databaseId -q '.[0].databaseId')
  gh run watch "$RUN" --exit-status && echo "passe $i OK"
  gh run view "$RUN" --json jobs,attempt -q '{attempt, jobs: [.jobs[] | {name, conclusion}]}'
done
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Verifier que `2a86aa5` est ancetre de la branche du milestone | `273 integree` | | |
| 2 | Run 1 | `conclusion: success` pour chaque job, dont le job Windows ; `attempt` = 1 | | |
| 3 | Run 2 (apres la fin du run 1) | idem, `attempt` = 1 | | |
| 4 | Run 3 (apres la fin du run 2) | idem, `attempt` = 1 | | |
| 5 | Verifier que les 3 runs sont distincts et sur le meme `HEAD` ou des SHA successifs sans correctif de test entre eux | 3 identifiants differents, aucun `cancelled`/`skipped` sur un job | | |

**Verdict** : [ ] PASS  [ ] FAIL — un seul job rouge ou un `attempt` > 1 = FAIL (joindre le nom du test, 10 lignes utiles au plus).

---

### Scenario 2 — #368 : l'etape « Build exe Windows » est visible, ordre et ldflags conserves

**Validation** : AUTO — **Issues** : #368

**Objectif** : `release.yml`, job `release-ng2`, a une etape distincte « Build exe Windows » ; `SHA256SUMS` est calcule apres les deux etapes ; noms de sortie et `ldflags` identiques a ceux d'avant.

```bash
F=.github/workflows/release.yml
grep -n "name: Build Claude-Launcher-NG2\|name: Build exe Windows\|sha256sum claude-launcher-ng2" $F
grep -n -- '-ldflags' $F | grep ng2
grep -n -- '-o ../dist/claude-launcher-ng2' $F
actionlint $F && echo ACTIONLINT_OK
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lister les etapes et la ligne `sha256sum` | l'etape `Build exe Windows` existe, **apres** `Build Claude-Launcher-NG2`, et la ligne `sha256sum` est **apres** les deux | | |
| 2 | Etape « Build Claude-Launcher-NG2 » | ne compile plus que `linux/amd64 linux/arm64 darwin/amd64 darwin/arm64`, plus de ligne `GOOS=windows` | | |
| 3 | `ldflags` | linux/darwin : `-s -w -X claude-launcher-ng2/core.NgVersion=${GITHUB_REF_NAME}` ; Windows : `-s -w -H windowsgui -X claude-launcher-ng2/core.NgVersion=${GITHUB_REF_NAME}`, `-tags desktop,production`, `-trimpath`, `CGO_ENABLED=0`, `GOOS=windows GOARCH=amd64` | | |
| 4 | `actionlint` | `ACTIONLINT_OK`, aucune alerte | | |
| 5 | Etape de publication (`files:`) | liste toujours `dist/claude-launcher-ng2-*`, `dist/claude-launcher-ng2.exe`, `dist/SHA256SUMS` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — #368 : assets et `SHA256SUMS` identiques a ceux d'avant (rejeu local)

**Validation** : AUTO — **Issues** : #368

**Objectif** : construire les **deux versions du workflow** (celle d'avant #368 et celle d'apres) sur **la meme source** (HEAD), avec le meme tag : les noms, `SHA256SUMS` et empreintes doivent etre identiques. Aucune dependance Python/yq : les scripts `run:` des etapes de build/somme du job `release-ng2` sont extraits par `awk`.

```bash
set -e
ROOT=$(git rev-parse --show-toplevel)
mkdir -p "$ROOT/_work/tmp"; OUT=$(mktemp -d -p "$ROOT/_work/tmp" ci368-XXXX); OUT=$(cd "$OUT" && pwd -P)   # chemin ABSOLU
export GITHUB_REF_NAME=v0.0.0-ci368 CGO_ENABLED=0
C368=$(git log --format=%H -1 -S'name: Build exe Windows' -- .github/workflows/release.yml)   # commit de #368
# extraction : pour chaque etape "Build ..." / "Sommes de controle ..." du job release-ng2 -> ( cd <working-directory> ; <run> )
extract() { awk '
  /^  [a-z0-9-]+:/ { job=$1 }
  job!="release-ng2:" { next }
  /^      - / { if (keep) print "cd \"$SRC/" wd "\"\n" body "cd \"$SRC\""; keep=0; wd="."; body=""; inrun=0 }
  /^      - name: (Build|Sommes)/ { keep=1 }
  keep && /^        working-directory:/ { wd=$2 }
  keep && inrun { if ($0 ~ /^          /) { sub(/^          /,""); body=body $0 "\n"; next } else inrun=0 }
  keep && /^        run: \|/ { inrun=1 }
  END { if (keep) print "cd \"$SRC/" wd "\"\n" body "cd \"$SRC\"" }' ; }
W=$(mktemp -d -p "$OUT" src-XXXX); git worktree add --detach "$W/src" HEAD >/dev/null
for side in avant apres; do
  if [ $side = avant ]; then git show "$C368^:.github/workflows/release.yml" > "$OUT/$side.yml"; else git show HEAD:.github/workflows/release.yml > "$OUT/$side.yml"; fi
  extract < "$OUT/$side.yml" > "$OUT/$side.sh"; test -s "$OUT/$side.sh"
  rm -rf "$W/src/dist"; (SRC="$W/src" bash -e "$OUT/$side.sh"); mv "$W/src/dist" "$OUT/$side"
done
git worktree remove --force "$W/src"
(cd "$OUT/avant" && ls | sort) > "$OUT/avant.txt"; (cd "$OUT/apres" && ls | sort) > "$OUT/apres.txt"
diff "$OUT/avant.txt" "$OUT/apres.txt" && echo NOMS_IDENTIQUES
diff "$OUT/avant/SHA256SUMS" "$OUT/apres/SHA256SUMS" && echo SHA256SUMS_IDENTIQUES
strings "$OUT/apres/claude-launcher-ng2.exe" | grep -m1 -o 'v0.0.0-ci368' && echo VERSION_EMBARQUEE
wc -l < "$OUT/apres/SHA256SUMS"
rm -rf "$OUT"
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc ci-dessus (deux versions du workflow, meme source HEAD) | 5 binaires dans chaque `dist/` : `claude-launcher-ng2-{linux,darwin}-{amd64,arm64}` + `claude-launcher-ng2.exe`, plus `SHA256SUMS` | | |
| 2 | Comparer les listes | `NOMS_IDENTIQUES` | | |
| 3 | Comparer `SHA256SUMS` | `SHA256SUMS_IDENTIQUES` (meme source, meme tag, `-trimpath`, `CGO_ENABLED=0` : build reproductible) | | |
| 4 | `strings` de l'exe | `VERSION_EMBARQUEE` (`v0.0.0-ci368` presente) ; les drapeaux `-H windowsgui` / `-tags` sont verifies au scenario 2 etape 3 | | |
| 5 | Dernier `wc -l` | `5` : `SHA256SUMS` couvre les 5 binaires, exe compris ; `claude-launcher-ng2.exe` presente | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Les 3 CI successives sont vertes, ubuntu et Windows, sans rerun (#270)
- [ ] `release.yml` expose « Build exe Windows », `SHA256SUMS` calcule apres, `actionlint` vert (#368)
- [ ] Noms, `ldflags` et `SHA256SUMS` des assets inchanges (#368)

## Notes QA

[Espace pour observations]
