# Procedure de Test — LOT-2.2 v7.2.0 : fichiers des projets lus et ecrits par le compagnon (#372)

**Version** : 7.2.0 (QUALIF pour les scenarios HUMAIN ; les AUTO n'ont besoin d'aucune installation)
**Date** : 2026-12-08
**Testeur** : `qa` (AUTO et HUMAIN « QA Chrome : oui » pre-joues), utilisateur (HUMAIN : jugement final)

Reference : `contracts/user-backends.md` §4 bis « Execution des operations » et « Atomicite », §5 bis ; `_work/tasks/lot-2-2-v7.2.0.md` ; `_work/handoff/test-writer-reportes-lot22-23.md`.
Tests Go colocalises : `ng2/core/usercompanion_files372_test.go`, `usertmuxconf372_test.go`, `usercompanion_k8sstate371_test.go` ; `ng2/ui/desktop/usercompanion372_test.go`.

## Prerequis

- [ ] Branche `milestone/v7.2.0`, arbre propre, `go` avec `-race` (gcc). Faux docker/kubectl installes par les tests ; aucun vrai projet.
- [ ] HUMAIN : QUALIF en 7.2.0.x, compagnon « en marche » sur un backend docker et sur un backend k8s, un projet **ferme** sur chacun, `debian:12` en cache.
- [ ] Hors lot : la suppression d'un projet par le compagnon et le retrait du mode fichiers (LOT-2.3).

**Aide `gt` (à coller une fois dans le terminal, depuis la racine du dépôt)** — lance les tests d'un motif ET échoue si le motif ne trouve plus assez de tests (un motif périmé après un renommage ne passe plus silencieusement) :

```bash
gt() { ( cd ng2 || exit 1; pkg=$1; min=$2; pat=$3; shift 3; n=$(go test "$pkg" -list "$pat" | grep -c '^Test'); [ "$n" -ge "$min" ] || { echo "MOTIF PÉRIMÉ : $n test(s) trouvé(s) < $min attendus"; return 1; }; go test "$pkg" -run "$pat" "$@" ); }
```

## Scenarios

### Scenario 1 — Ecriture atomique, condense attendu, aucun lien, aucune creation de dossier

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #372

```bash
gt ./core 8 'TestCompanionWrite|TestCompanionReadFile' -race -count=3
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok`, 0 data race : ecriture avec le bon condense ; condense perime = `ErrCompanionStale` « modifie depuis l'affichage », fichier intact ; cible ou sous-dossier qui est un lien refuse, rien ecrit hors du projet ; chemins `..`/absolus/>64 Kio refuses avant tout exec ; dossier du projet jamais cree ; ecriture interrompue (disque plein) = ancien fichier intact ; temporaires `.cl-tmp.*` de plus de 10 min nettoyes, recents conserves ; 8 ecritures concurrentes = jamais de contenu melange | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Verrou d'operations de fichiers par projet

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #372

```bash
gt ./core 6 'TestProjectFileKey|TestTryLockProjectFiles|TestLockProjectFiles|TestVerrouEcritureEtSuppression|TestCompanionWriteVerrouDuProjet|TestCompanionRecreerEtReconcilier' -race -count=3
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : cle distincte par utilisateur, backend, categorie, projet ; refus immediat quand le verrou est tenu ; attente bornee et contexte annule respectes ; ecriture et suppression exclusives du meme projet ; sous le verrou, exactement 1 ecriture sur 8 passe ; Recreer + Ensure + Reconcile + exec en parallele ne s'interbloquent pas | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — `cl-tmux.conf` hors du volume du projet

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #372

```bash
gt ./core 3 'TestUserTmuxConf|TestUserExecArgvTmux|TestAucuneSourceNeReference' -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : `/tmp/cl-tmux.conf`, plus jamais `/space/.claude/cl-tmux.conf` ni `/etc` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Etat k8s apres creation : pas de faux message « get pods »

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #372

```bash
gt ./core 9 'TestCompanionK8s' -race -count=3
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : pod pas encore cree (liste vide) = « en demarrage » sans message de droit ; `Forbidden` = « en demarrage » avec « get pods » nomme ; boucle OOMKilled/CrashLoop et seuils inchanges | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Reglages d'un projet ferme : jamais de demarrage, reponse en moins de 5 s

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #372

```bash
gt ./ui/desktop 17 'TestProjetFermeExistantSansCompagnon|TestGate353|TestGate358|TestPrepDonePoseAvantPublication367' -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` (17 tests) : projet ferme EXISTANT sans compagnon : `projectSettings` et `projectApply` refusent aussitot en citant le compagnon, sans `start`/`stop`/`restart`/`cp`/`scale` ; avec compagnon : lecture et ecriture d'un projet ferme par le compagnon, jamais de demarrage, ligne de l'arbre sans `filesOp`, reglages relus sans cycle, ouverture = un seul demarrage sans question ; `prepDone` lu sans verrou sans course | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Environnement d'un projet ferme : afficher et enregistrer sans demarrer (docker et k8s reels)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #372

**Objectif** : sur QUALIF, la page Environnement d'un projet **ferme** s'affiche vite et s'enregistre sans que le projet ne demarre ; le projet reste « ferme » dans l'arbre.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet docker **ferme** : ouvrir ses reglages, onglet Environnement | contenu de `env.yaml` affiche en moins de 5 s ; le projet reste « ferme » (aucun demarrage, aucune barre de progression « demarrage ») | | |
| 2 | Modifier un champ puis enregistrer | message « enregistre » ; l'approbation sera redemandee a l'ouverture ; le projet reste ferme | | |
| 3 | Rouvrir les reglages | la valeur enregistree est la; aucun ancien etat d'attente du mode fichiers | | |
| 4 | Memes etapes 1 a 3 sur un projet k8s ferme | idem ; aucun pod du projet n'apparait | | |
| 5 | Arreter le compagnon (backend en pause ou « Recreer » en cours), rouvrir les reglages d'un projet ferme | refus avec la cause nommee (« compagnon … ») et un lien vers la fiche du backend, jamais un blocage | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Fichier modifie ailleurs : refus au lieu d'ecraser

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #372

**Objectif** : si `env.yaml` est modifie hors interface entre l'affichage et l'enregistrement, l'enregistrement est refuse (« modifie depuis l'affichage : recharge ») et rien n'est ecrase. La modification hors interface demande un terminal dans le projet (non pilotable par Chrome).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir les reglages d'un projet ferme | `env.yaml` affiche | | |
| 2 | Dans un terminal, modifier `env.yaml` du projet (`echo "# x" >> …/env.yaml`) | — | | |
| 3 | Enregistrer depuis l'interface | refus « env.yaml modifie depuis son ouverture : rouvrir les reglages » ; la modification faite au terminal est conservee | | |
| 4 | Rouvrir les reglages puis enregistrer | enregistre | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scenarios 1 a 5 (AUTO) verts, sans rerun ni sommeil fixe
- [ ] Scenarios 6 et 7 (HUMAIN) joues : un reglage de projet ferme ne demarre jamais le projet ; un fichier modifie ailleurs n'est jamais ecrase
- [ ] Aucun fichier du launcher dans `PROJETS/<cat>/<proj>/.claude/` (`cl-tmux.conf` est dans `/tmp`)

## Notes QA

[Espace pour observations]
