# Procedure de Test — LOT-2.1 v7.2.0 : compagnon de fichiers, exclusion, reconciliation, volume partage des pools (#371)

**Version** : 7.2.0 (QUALIF pour les scenarios HUMAIN ; les AUTO ne demandent aucune installation)
**Date** : 2026-12-07
**Testeur** : `qa` (AUTO et HUMAIN « QA Chrome : oui » pre-joues), utilisateur (HUMAIN : jugement final)

Reference : `contracts/user-backends.md` §4 bis, §3 « Pools », §10 ; `_work/reports/plan-v7.2.0.md` (LOT-2.1, « Concurrence et cycle de vie ») ;
`_work/handoff/test-writer-lot2-1-api.md` (API testee). Tests colocalises : `ng2/core/*371*_test.go` (faux docker : `companion371_fakes_test.go`).

## Prerequis

- [ ] Branche `milestone/v7.2.0`, arbre propre, `go` avec `-race` (gcc). Aucun vrai projet ni vrai `claude` : faux docker sur le PATH (fait par les tests).
- [ ] HUMAIN : QUALIF en 7.2.0.x ; backends de test (k8s RWX, docker 1 hote, pool de 2 machines a volume partage ET a volume local) ; image `debian:12` en cache.
- [ ] Limites connues du lot : l'ecriture/lecture des fichiers par le compagnon (condense, `env.yaml`) est testee au LOT-2.2 ; la suppression (ordre objet puis dossier) au LOT-2.3.

**Aide `gt` (à coller une fois dans le terminal, depuis la racine du dépôt)** — lance les tests d'un motif ET échoue si le motif ne trouve plus assez de tests (un motif périmé après un renommage ne passe plus silencieusement) :

```bash
gt() { ( cd ng2 || exit 1; pkg=$1; min=$2; pat=$3; shift 3; n=$(go test "$pkg" -list "$pat" | grep -c '^Test'); [ "$n" -ge "$min" ] || { echo "MOTIF PÉRIMÉ : $n test(s) trouvé(s) < $min attendus"; return 1; }; go test "$pkg" -run "$pat" "$@" ); }
```

## Scenarios

### Scenario 1 — Definition, argv, manifeste, empreintes (unitaire)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

**Objectif** : nom `cl-<h8>-files`, labels (jamais `cl.launcher=ng2`), aucun port, volume en sous-chemin `PROJETS` (jamais `.claude`), repli « moteur ancien », manifeste k8s, empreinte independante de la liste des projets, `UserBootstrapScript` inchange (empreinte) et `UserToolsEssential` inclus a l'octet pres.

```bash
gt ./core 9 'TestCompanionNom|TestCompanionIsCompanionObject|TestCompanionArgv|TestCompanionManifestK8s|TestCompanionDef|TestUserBootstrapScriptEmpreinteInchangee|TestCompanionScriptInclut' -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` ; 0 echec ; aucun test saute sauf `TestCompanionManifestK8s` si le backend k8s de test est indisponible (a signaler) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Exclusion : le compagnon n'est ni projet, ni trace, ni compte

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

```bash
gt ./core 4 'TestCompanionAbsentDeLaDecouverte|TestCompanionUserProjectFromRefuse|TestCompanionNonCompteQuotaNiCharge|TestCompanionSupprimeAvecLeBackend' -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : seul le projet est decouvert ; `maxProjects` et `userLoad` ne comptent pas le compagnon ; suppression du backend = suppression du seul compagnon | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Gardes : uid, lien, dossier absent, `/space/.claude` (meme en repli)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

```bash
gt ./core 8 'TestGuardCompanionPathTable|TestCompanionPathConstruit|TestCompanionExec' -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc (les exec du faux docker executent le vrai script, `/space` reecrit) | `ok` : exec sous `-u <uid>:<gid>` du projet (jamais root) ; dossier absent refuse **sans creation** ; autre uid refuse ; lien (dossier ou categorie) refuse ; lien vers `.claude` refuse en repli, secret jamais lu ; segments invalides refuses **avant tout appel docker** | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Reconciliation, singleton, schema, cycle de vie

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

```bash
gt ./core 5 'TestCompanionSingleton|TestCompanionCreationIdempotente|TestCompanionSchemaPlusRecent|TestCompanionReconciliation|TestCompanionNouveauProjetAucuneRecreation' -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : 20 appels concurrents = 1 creation ; « existe deja » = succes ; schema plus recent = aucune suppression ni creation ; absent cree, arrete demarre, obsolete recree (rm avant run, volume intact), pause arrete, backend supprime = compagnon supprime, sans projet = rien ; nouveau projet = ni recreation ni montage | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Concurrence : drain 2 min, attente 30 s, operations en parallele (`-race`, sans sommeil fixe)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

```bash
gt ./core 4 'TestCompanionOperationsEnParallele|TestCompanionDrain|TestCompanionOperationPendantRecreation' -race -count=5
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` sur 5 executions, 0 data race : N exec simultanes (verrou partage) ; drain depasse = recreation automatique reportee, aucun `rm` ; « Recreer » attend la fin de l'operation, contenu ecrit complet ; operation pendant une recreation = refus nomme (« recreation », « reessaie ») apres l'attente bornee | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Pools : volume partage exige (repere), refus nomme, injoignable, un seul compagnon

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

```bash
gt ./core 6 'TestPoolShared|TestPoolCompagnon' -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : repere = jeton 32 hex ecrit sur la 1re machine, lu en lecture seule ailleurs (`--rm`, `--network none`) ; volume local = `refused` avec message nomme (pool, volume, machine) et remede ; machine injoignable = `unreachable` (jamais un faux refus) ; une machine = conforme sans appel docker ; pool refuse = `ErrCompanionRefused` et aucun compagnon cree ; pool conforme = un seul compagnon ; machine du compagnon injoignable = recree ailleurs | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Verifications de compilation et d'ensemble (Windows, course)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #371

```bash
cd ng2 && GOOS=windows go vet ./... && go vet ./... && go test ./core -race -count=1
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | 0 alerte `vet` (Linux et Windows) ; suite `core` verte sous `-race` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — Page Backends : ligne « Compagnon » et « Recreer » (docker et k8s reels)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #371

**Objectif** : sur QUALIF, la fiche d'un backend d'utilisateur montre l'etat du compagnon (en marche, image, phase « ⏳ installation des outils standard… » au demarrage), la pastille 📂 dans la liste ; « ↻ Recreer » recree sans toucher aux projets ni au stockage (maquette `v7.2.0/ui/backend_settings__compagnon.html`, M1 B).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir Reglages → Backends, backend docker (1 hote) ayant un projet | ligne « Compagnon » : etat « en marche », image du backend ; pastille 📂 dans la liste | | |
| 2 | Idem backend k8s | idem | | |
| 3 | Cliquer « ↻ Recreer » | etat repasse par « en demarrage » puis « en marche » ; projets et fichiers intacts ; aucun projet ne demarre | | |
| 4 | Verifier l'arbre des projets | le compagnon n'apparait jamais comme projet ; compteur de projets inchange | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 9 — Pool a volume local refuse, pool partage accepte (page Backends)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #371

**Objectif** : l'enregistrement et « Tester » d'un pool refusent un volume non partage avec le message nomme et le remede ; un pool a volume partage est accepte avec l'etape « volume partage entre les machines » verte.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Enregistrer le pool de 2 machines a volume **local** | refus ; message « le volume … n'est pas partage entre les machines (… ne voit pas le repere ecrit sur …) » et remede (volume partage NFS, MooseFS…) ; rien n'est enregistre | | |
| 2 | Enregistrer le pool a volume **partage** | accepte ; « Tester » : etape « volume partage entre les machines » verte | | |
| 3 | Arreter l'une des machines puis « Tester » | etat « injoignable », jamais « non partage » | | |
| 4 | Pool deja enregistre devenu non conforme (si disponible) | etat « refuse » (volume non partage), projets intacts, seul « Fermer » permis | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 10 — Outils standard du compagnon et repli « moteur ancien »

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #371

**Objectif** : sur image reelle, le compagnon installe `tmux git curl sudo gh` (message « ⏳ installation des outils standard… » visible un instant) ; `alpine:3.20` (sans `setpriv`/`find -printf`) donne « outils manquants » ; sur un moteur docker < 26 (ou podman < 5) le compagnon monte le volume entier et la fiche affiche « ℹ `.claude` visible ». Etapes non observables par Chrome (phase brieve, moteur ancien dedie).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Backend sur `debian:12`, supprimer le compagnon puis laisser la reconciliation le recreer ; observer la fiche | phase « installation des outils standard » puis « en marche » ; `git --version` dans le compagnon repond | | |
| 2 | Image `alpine:3.20` | compagnon en erreur « outils manquants : … » nomme | | |
| 3 | Moteur sans sous-chemin de volume | compagnon cree malgre tout ; fiche « ℹ `.claude` visible » ; entree d'audit `backend.companion.fallback` | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scenarios 1 a 7 (AUTO) verts, jamais rejoues avec un sommeil fixe ni un rerun
- [ ] Scenarios 8 a 10 (HUMAIN) joues : le compagnon n'est jamais un projet, « Recreer » ne touche pas aux projets, un pool a volume local est refuse et nomme
- [ ] Aucun projet demarre par ces scenarios

## Notes QA

[Espace pour observations]
