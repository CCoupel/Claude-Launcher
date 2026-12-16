# Procedure de Test — v8.2.0 LOT-2 : configuration en JSON, repli YAML (#408)

**Version** : 8.2.0 (scénarios `AGENT` sur QUALIF 8.2.0.x ; `AUTO` sans installation)
**Date** : 2026-12-15
**Testeur** : `qa`

Référence : `contracts/config-json.md` (P5 tous les fichiers, P6 conversion à la première lecture, P7 le JSON fait foi sans message, P8 éditeur en JSON, P9 règle générique) ;
`.claude/workflow/plan-8.2.0.md` (LOT-2, « Tests Requis » #408). Tests Go : `ng2/core/conf408_test.go`, `ng2/core/conf408_audit_test.go`, `ng2/ui/desktop/conf408_test.go`
(fichiers réels, aucun sommeil fixe, `-race`). Scénario critique isolé : `tests/procedures/config/config-json-critique-408/`.

## Prerequis

- [ ] Branche `milestone/v8.2.0`, arbre propre, `go` avec `-race` (gcc), `node` (contrôle de syntaxe de `settings.js`).
- [ ] `AGENT` : QUALIF 8.2.0.x ; **copie réelle d'une racine de configuration 8.1.x** (`backends.yaml`, `env.yaml`, `users/<id>/backends.yaml`, `users/<id>/env.yaml`, au moins un projet avec `.claude-launcher/env.yaml` et `env-template.yaml`) faite AVANT `/deploy qualif` dans `_work/tmp/conf408-8.1.x/` (jamais sur la racine de production) ; compte de test utilisateur ; `chrome` connecté au launcher QUALIF.
- [ ] Ne jamais faire tourner une 8.1.x et une 8.2.0 sur la même racine (contrat §6).

## Scenarios

### Scenario 1 — Lecture, conversion, sauvegardes, échecs (core)

**Execution** : AUTO — **Issues** : #408

```bash
cd ng2 && go test -race -count=1 -run 'TestConf408(Lecture|JSONFaitFoi|RetirerLeJSON|Conversion|Droits|Sauvegarde|YAMLInvalide|LectureSeule)' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok`, 0 échec, aucun test sauté : JSON seul / YAML seul / rien ; JSON + YAML = JSON fait foi, YAML intact, aucune erreur même YAML invalide ; conversion (JSON indenté 2 espaces, droits du YAML, sauvegarde `.back_<AAAAMMJJ>` octet pour octet, suffixes `-2`, `-3`, idempotence) ; YAML invalide : rien d'écrit ; dossier en lecture seule : repli en mémoire puis conversion retentée | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Équivalence par champ, environnements, règle générique, écriture (core)

**Execution** : AUTO — **Issues** : #408

```bash
cd ng2 && go test -race -count=1 -run 'TestConf408(Equivalence|RegleGenerique|Ecriture)' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : configuration effective identique avant/après (backends k8s/docker TLS/pool/`run_as`/`pod`/`kubeconfig`/`paused`, entier 2^53+1 conservé, env du launcher, env commun, env et env-template de projet) ; **l'empreinte du bootstrap (`EnvSpec.hash`) ne change pas** (aucun rejeu des installations) ; projets au template ancien, récent ou sans template tous convertis ; écriture = JSON seul, `.bak`, conflit de date refusé, erreur JSON avec sa ligne | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Concurrence, verrou périmé, deux processus (-race)

**Execution** : AUTO — **Issues** : #408

```bash
cd ng2 && go test -race -count=1 -run 'TestConf408(Concurrence|Verrou|DeuxProcessus|Interruption)' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : 10 lecteurs et 3 processus = un JSON, une sauvegarde, même configuration ; verrou récent d'un autre : YAML lu en mémoire sans attente ; verrou de plus de 30 s repris ; à mi-conversion JSON complet et YAML intact | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Approbation #215, YAML qui réapparaît, audit, accroche #405

**Execution** : AUTO — **Issues** : #408

```bash
cd ng2 && go test -race -count=1 -run 'TestConf408(Approbation215|DeplacementDeProjet|Audit|Accroche)' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : environnement approuvé reste approuvé (audit `env.trust.converted`), jamais approuvé par une conversion (YAML falsifié, en attente) ; déplacement de projet garde le sceau ; YAML réapparu ignoré (empreinte et état inchangés), audit `config.yaml.ignored` une fois ; audit sans contenu ; la conversion ne déclenche pas l'accroche #405, l'écriture JSON la déclenche | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Éditeur, identités JSON, `migrate --check` (ui/desktop + core)

**Execution** : AUTO — **Issues** : #408

```bash
cd ng2 && go test -race -count=1 -run 'Conf408' ./ui/desktop/ && go test -race -count=1 -run 'TestConf408(IdentiteEnJSON|MigrateCheck)' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer les deux commandes | `ok` : ouverture de l'éditeur = conversion, `kind` inchangé, `path` = fichier réel, texte = JSON stocké, erreur avec sa ligne ; `companionIdentities` reconnaît `backends.json` seul ; `migrate --check` lit les deux formats et liste les `.back_<date>` ; `settings.js` : « Éditer en JSON », `node --check` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — QUALIF : copie réelle 8.1.x convertie sans perte

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : copie 8.1.x dans `_work/tmp/conf408-8.1.x/` (voir Prérequis) ; QUALIF 8.2.0.x déployée avec cette racine de test — **Issues** : #408

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `find _work/tmp/conf408-8.1.x -name '*.yaml' -o -name '*.json' | sort > avant.txt` ; `sha256sum` des YAML | Inventaire et empreintes notés | | |
| 2 | Lancer le launcher 8.2.0 sur la copie (`CL_CONFIG_DIR=<copie>`), ouvrir `chrome` : page Backends puis un projet puis Réglages | Pages affichées, aucun message « YAML », aucune erreur | | |
| 3 | Relister : `find ... | sort > apres.txt` ; `diff avant.txt apres.txt` | Chaque `x.yaml` lu est devenu `x.json` + `x.yaml.back_<date du jour>` ; les `.back_*` ont la même empreinte qu'à l'étape 1 | | |
| 4 | `python3 -c "import json,sys;[json.load(open(f)) for f in sys.argv[1:]]" $(find ... -name '*.json')` | Tous les JSON sont valides | | |
| 5 | `chrome` : comparer la page Backends avec les captures prises sur 8.1.x (mêmes backends, mêmes champs) | Aucune perte (backends, TLS, pool, kubeconfig) | | |
| 6 | Relancer le launcher 2 fois | Aucun nouveau fichier ni nouvelle sauvegarde (idempotence) | | |
| 7 | `chrome` : un projet cloné approuvé avant la conversion | Toujours approuvé, aucune question d'approbation nouvelle | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — QUALIF : YAML qui réapparaît, éditeur JSON, retour arrière

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : état de fin du scénario 6 — **Issues** : #408

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Recopier `backends.yaml.back_<date>` en `backends.yaml` (simule un template ou une restauration), recharger la page Backends | Aucun message ; le contenu affiché est celui du JSON ; `backends.yaml` intact, non déplacé | | |
| 2 | `chrome` : page Backends → « Éditer en JSON » ; saisir un JSON invalide (virgule en trop) | Erreur avec la **ligne** ; rien n'est écrit (`sha256sum backends.json` inchangé) | | |
| 3 | `chrome` : corriger et enregistrer | Enregistré ; `backends.json.bak` créé ; aucun YAML écrit | | |
| 4 | `chrome` : la fiche d'un backend dont on modifie le placement (si k8s) — compagnon relancé (LOT-1) | Relance automatique sans « Recréer » | | |
| 5 | Retour arrière (contrat §6) : pour chaque fichier converti, `cp x.yaml.back_<date> x.yaml` et `rm x.json` ; `migrate --check` | `migrate --check` liste les fichiers et leurs sauvegardes ; un launcher 8.1.x relit la copie sans perte (comparer aux empreintes de l'étape 1 du scénario 6) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénarios 1 à 5 en `PASS` sans test sauté ; `go test -race -count=1 ./...` complet vert et `GOOS=windows go vet ./...` (QA).
- [ ] Scénarios 6 et 7 joués par `qa` (`AGENT`) avec captures ; un `N/T` motivé est remonté.
- [ ] Aucune écriture YAML par le launcher (`find -newer` sur les `*.yaml` : aucun).

## Notes QA

Aucun scénario `HUMAIN` : tout est jouable par un agent (aucun jugement visuel subjectif, aucun secret saisi). Labels : `VALID-HUMAINE` non requis ; `QA-CHROME` : les scénarios 6 et 7 utilisent `chrome` (étapes lisibles en texte et captures).
