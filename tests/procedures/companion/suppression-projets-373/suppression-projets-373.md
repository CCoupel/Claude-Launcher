# Procedure de Test — LOT-2.3 v7.2.0 : suppression d'un projet par le compagnon, retrait du mode fichiers (#373, #363)

**Version** : 7.2.0 (QUALIF pour les scenarios HUMAIN ; les AUTO n'ont besoin d'aucune installation)
**Date** : 2026-12-08
**Testeur** : `qa` (AUTO et HUMAIN « QA Chrome : oui » pre-joues), utilisateur (HUMAIN : jugement final)

Reference : `contracts/project-delete.md` §2.1, §2.2, §2.5, §2.6, §4 regle 8 ; `contracts/user-backends.md` §4 bis « Suppression d'un projet par le compagnon » ; `_work/tasks/lot-2-3-v7.2.0.md`.
Tests Go colocalises : `ng2/core/projectdelete373_test.go`, `migratefiles373_test.go`, `projectdelete_test.go`, `projectdelete361_test.go` ; `ng2/ui/desktop/projectdelete373_test.go`, `projectdelete344_test.go`.

## Prerequis

- [ ] Branche `milestone/v7.2.0`, arbre propre, `go` avec `-race` (gcc), `git` installe. Faux docker/kubectl installes par les tests ; aucun vrai projet n'est supprime.
- [ ] HUMAIN : QUALIF en 7.2.0.x, compagnon « en marche » sur un backend docker et sur un backend k8s, **un projet factice** ferme sur chacun (depot git propre et pousse, un second avec un commit non pousse). Ne jamais supprimer un vrai projet.

**Aide `gt` (à coller une fois dans le terminal, depuis la racine du dépôt)** — lance les tests d'un motif ET échoue si le motif ne trouve plus assez de tests (un motif périmé après un renommage ne passe plus silencieusement) :

```bash
gt() { ( cd ng2 || exit 1; pkg=$1; min=$2; pat=$3; shift 3; n=$(go test "$pkg" -list "$pat" | grep -c '^Test'); [ "$n" -ge "$min" ] || { echo "MOTIF PÉRIMÉ : $n test(s) trouvé(s) < $min attendus"; return 1; }; go test "$pkg" -run "$pat" "$@" ); }
```

## Scenarios

### Scenario 1 — Le compagnon supprime le dossier ENTIER, jamais hors du projet

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #373

```bash
gt ./core 6 'TestCompanionDeleteFS' -race -count=3
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok`, 0 data race : dossier supprime entierement (dotfiles compris, plus de « dossier vide, conserve »), dossier de la categorie intact ; dossier deja absent = succes ; refus de tout chemin autre que `/space/PROJETS/<cat>/<proj>` (autre projet, categorie, racine, `.claude`, `..`) sans rien supprimer ; liens jamais suivis (cible survit), dossier du projet en lien refuse ; `find -delete` tue au milieu = erreur, dossier garde, la reprise termine ; compagnon absent = refus | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Ordre verification → objet → dossier → entrees, refus avant toute suppression, reprise sur trace

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #373

```bash
gt ./core 4 'TestDeleteRefusAvantTout|TestDeleteOrdreObjetAvantDossier|TestDeleteFlow344|TestDeleteDirFailureKeepsObject344' -race -count=3
gt ./ui/desktop 5 'TestSuppression373' -race -count=1 -timeout 15m
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer les deux blocs | `ok` : etapes dans l'ordre `verification,objet,dossier,entrees` ; l'objet part AVANT le dossier (exec du compagnon `-delete` apres le `rm` de l'objet) ; sans `deleteStorage` le dossier reste ; compagnon absent OU git absent du compagnon : `projectDeleteInfo` sans jeton avec la cause nommee, `projectDelete` refuse « rien n'a ete supprime », aucune commande `stop`/`rm`/`-delete`, aucun chemin « j'accepte » ; echec ou interruption sur le dossier : objet supprime, dossier et trace gardes, la relance saute l'objet absent et finit le dossier, trace purgee en dernier ; aucun `start`/`cp`/`CL_START_MODE`/`sudo`/`rm -v`/`volume` ; exec du compagnon sous l'uid du projet | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Suppression ⟂ operation de fichiers du meme projet

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #373

```bash
gt ./ui/desktop 1 'TestSuppression373VerrouFichiersTenuRefusNommeImmediat' -race -count=3
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : verrou de fichiers du projet tenu → refus nomme IMMEDIAT « une operation sur les fichiers du projet est en cours », aucune commande de suppression ; verrou libere → la suppression passe | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Plus de mode « fichiers » (filesOp, KeptEmpty, ramasse-miettes)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #373 #363

```bash
gt ./ui/desktop 2 'TestRetraitModeFichiers373|TestGate353MigrationFichiers' -count=1
gt ./core 5 'TestCompanionDeleteCanaris373|TestMigrateFilesMode' -race -count=3
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer les deux blocs | `ok` : plus de `filesOp`, `WithFilesAction`, `ForceFilesAction`, `FilesMode`, `KeptEmpty`, « dossier vide, conserve », `holdFilesSlot`/`WaitFilesAction` dans les sources ; fichiers `userfiles_action.go`, `userfilesonly.go` absents ; le serveur web lance la migration unique (pas de ramasse-miettes periodique) ; migration : pod en mode fichiers sans session refermee (action `stop`), gabarit nettoye d'un projet ferme (`template`), jamais un projet ouvert ni un doute (session presente / etat illisible), 2e passe sans action, rien de supprime ou vide | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Supprimer un projet factice depuis l'interface (dossier supprime)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #373

**Objectif** : la zone « Supprimer » du projet factice propre supprime l'objet puis le dossier entier, lisiblement, sans demarrer le projet.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice ferme (depot propre et pousse) : ouvrir la zone « Supprimer » | Etat « arrete », verification git « propre », listes « supprime / conserve », aucun demarrage du projet | | |
| 2 | Cocher « supprimer aussi le dossier », valider | Etapes lisibles : verification, objet, dossier, entrees, toutes OK ; plus de mention « dossier vide, conserve » | | |
| 3 | Sur le backend, lister `/space/PROJETS/<cat>/` | Le dossier du projet n'existe plus (entierement supprime) ; les autres projets de la categorie sont intacts | | |
| 4 | Revenir a la liste des projets | Le projet n'apparait plus | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Projet avec commit non pousse, compagnon indisponible, reprise (jugement du message)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #373

**Objectif** : les refus et avertissements sont comprehensibles et rien n'est supprime tant que l'utilisateur n'a pas accepte ou que le compagnon manque.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice avec commit non pousse : zone « Supprimer » | Avertissement clair sur ce qui n'est pas pousse ; saisie du nom exact exigee pour supprimer le dossier | | |
| 2 | Arreter le compagnon (backend de test) puis rouvrir la zone « Supprimer » | Refus lisible qui nomme le compagnon (aucun bouton « j'accepte »), rien n'est supprime | | |
| 3 | Relancer le compagnon, ouvrir la zone, supprimer avec acceptation | Suppression complete comme au scenario 5 | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Une panne n'est jamais « absent » ; reprise seulement avec la preuve de propriete (revue LOT-2.3, M-A / M-B)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #373

```bash
gt ./core 8 'TestCompanionDeleteFSLstat|TestDeleteCompagnonKOPendant|TestDeleteProjectObject|TestCompanionDeleteFSRunRefuse' -race -count=3
gt ./ui/desktop 3 'TestSuppression373Reprise|TestSuppression373ExecInterrompu' -race -count=1 -timeout 15m
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer les deux blocs | `ok` : compagnon KO ou en recreation = erreur nommee (jamais « dossier absent »), etape dossier en echec, trace NON purgee, dossier intact, relance possible ; erreur reseau / autorisation / « no such host » / « not found in $PATH » / « permission denied » jamais lue « objet absent » (aucun stop/rm/delete), « No such object », NotFound et liste filtree vide = objet absent legitime ; `Run` du compagnon refuse `rm`, `sh -c`, `find -delete`, `sudo` ; reprise sur trace : dossier remplace par celui d'un autre (autre identite) ou trace sans identite = refus « reprise impossible : le dossier n'est pas celui du projet supprime », rien supprime, trace gardee | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scenarios 1 a 4 et 7 (AUTO) : `ok`, 0 data race, aucun motif perime
- [ ] Scenarios 5 et 6 (HUMAIN) : jugement de lisibilite valide par l'utilisateur
- [ ] Aucune suppression hors `/space/PROJETS/<cat>/<proj>` ; `.claude` jamais touche

## Notes QA

Les AUTO du lot demandent `git` dans le PATH ; ils sautent sinon. Aucun test ne touche a un vrai projet.
