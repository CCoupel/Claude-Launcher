# Procedure de Test — LOT-3 v7.2.0 : mineurs de revue et d'audit (assainissements, état/cache, droits, gardes) (#365)

**Version** : 7.2.0 (aucune installation : tout est automatisable)
**Date** : 2026-12-08
**Testeur** : `qa`

Reference : `_work/tasks/lot-3-v7.2.0.md`, issue #365. Tests Go colocalises : `ng2/core/lot3sanit365_test.go`, `ng2/ui/desktop/lot3cache365_test.go` (+ gardes F2, I1, I3 ajoutes par `test-writer` au fil de l'implementation).

## Prerequis

- [ ] Branche `milestone/v7.2.0`, arbre propre, `go` avec `-race` (gcc). Aucun projet reel n'est touche.

**Aide `gt` (à coller une fois dans le terminal, depuis la racine du dépôt)** — échoue si le motif ne trouve plus assez de tests :

```bash
gt() { ( cd ng2 || exit 1; pkg=$1; min=$2; pat=$3; shift 3; n=$(go test "$pkg" -list "$pat" | grep -c '^Test'); [ "$n" -ge "$min" ] || { echo "MOTIF PÉRIMÉ : $n test(s) trouvé(s) < $min attendus"; return 1; }; go test "$pkg" -run "$pat" "$@" ); }
```

## Scenarios

### Scenario 1 — Caractères invisibles filtrés (point 31)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #365

```bash
gt ./core 3 'TestInvisiblesFiltres365|TestParseProjectStateRefuseInvisibles365|TestInvisiblesSupplementaires365' -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : U+2028/2029, U+200B–D et U+FEFF sont remplaces par des espaces dans les causes d'echec et les messages d'etat ; les voisins legitimes (U+2027, U+200A, accents, CJK) restent | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Secrets masques : options courtes -u/-p et noms F1 (pass, passphrase, pat, cred, sshpass -p, echo <secret> |)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #365

```bash
gt ./core 3 'TestMasqueSecretsOptionsCourtesEtNoms365|TestMasqueFormesEtFauxPositifs365|TestMasqueFuitesCommandesEnveloppees365' -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : la valeur secrete n'apparait ni dans le message d'etat, ni dans le detail d'une phase, pour chacune des formes ; un texte ordinaire reste intact | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Reduction de l'etat à 4 Kio et comparaison nil / [] (points 32 et 33)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #365

```bash
gt ./core 3 'TestReductionMetaCauseA60AvantEquipe365|TestReductionMetaEtapes365|TestMsStateNilEtVideEgauxApresJSON365' -race -count=1
gt ./ui/desktop 1 'TestRescanSansChangementNeReecritPasLeCache365' -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : au-delà de 4 Kio la cause est d'abord ramenee à 60 caracteres, l'equipe n'est videe qu'en dernier recours ; un etat de milestone relu du cache (nil) est egal à celui en memoire ([] vide) : plus de reecriture à chaque evenement | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Caches du poste en 0600 (I2)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #365

```bash
gt ./ui/desktop 2 'TestCachesDuPosteEn0600365|TestWriteJSONAncienTmp0644Resserre365' -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : `desktop-tree.json` et `desktop-git.json` sont ecrits en 0600, le mode est resserre à la reecriture d'un ancien fichier 0644 ; le cache reste relisible par son proprietaire | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Gardes de suppression et d'environnement livré (F2, I3, I1)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #365

```bash
gt ./core 3 'TestLocalRemoveAllRefuseLiens365|TestGardeSuppressionDepthRefuseCategorie365|TestEnvLivreRetireeSurToutesLesSorties365' -race -count=1
gt ./ui/desktop 1 'TestCibleSuppressionAdminPoseDepth365' -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer les blocs | `ok` : la suppression locale revérifie le dossier juste avant (lien ou chemin passant par un lien refusé, cible intacte) ; la garde avec Depth refuse une catégorie entière ; la cible admin pose Depth ; l'environnement livré est retiré à toute sortie de l'attente (annulation, délai) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Tous les scenarios passent, 0 data race
- [ ] Aucune regression : `go test -race ./...` vert

## Notes QA

Les tests `TestGardeSuppressionDepthRefuseCategorie365` et `TestRescanSansChangementNeReecritPasLeCache365` sont des garde-fous de non-regression (ils passent aussi sur l'ancien code : la garde Depth existait deja, et les nœuds de l'arbre n'ont aucun slice nil/[]).
