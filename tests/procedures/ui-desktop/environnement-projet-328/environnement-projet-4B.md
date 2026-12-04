# Procedure de Test — LOT-4B : edition de l'environnement et enregistrement du formulaire Conteneurs (#339, #345, #346)

**Version** : 7.1.1
**Date** : 2026-12-03
**Testeur** : HUMAIN (utilisateur) pour les scenarios HUMAIN ; `qa` dans Chrome pour le scenario QA-CHROME ; `qa` (tests Go) pour les AUTO — rejouee sur QUALIF apres le DEPLOY du LOT-4
**Contrat** : `contracts/user-backends.md` §5 bis (etapes 4 bis paquets en root, 4 ter `setup` sous l'uid, 5 « pret »), §7 bis (« Ordre de fusion et d'execution », « Format des paquets », `timeouts`, migration de `packages_by_manager`)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/` (espace utilisateur), connexion GitHub deja faite.
- [ ] Deux backends d'utilisateur : un **k8s** et un **docker** (ou podman), depots de la distribution joignables, image Debian/Ubuntu (apt).
- [ ] Projets **factices uniquement**. Projets **NEUFS** (le demarrage complet ne vaut que pour un conteneur ou un pod cree apres ce lot).
- [ ] Paquets de test : `jq` et `tree` (presents dans les depots, absents de l'image de base).

## Scenarios

### Scenario 10 — #339 (GATE LOT-4) : environnement editable des que le conteneur tourne, enregistrement sans nouvelle question

**Validation** : HUMAIN — **Issues** : #339

**Objectif** : avec le projet ouvert, avec ou sans session, les champs de l'environnement sont editables (pas de lecture seule) ; l'enregistrement par l'interface re-scelle l'approbation ; un conflit de version n'ecrase rien.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice ouvert (session en cours) : Reglages du projet › Environnement. | Champs editables, aucune mention « lecture seule » ; les entrees heritees (commun, template) sont montrees a part. | | |
| 2 | Ajouter `vim`, enregistrer. | Enregistre, aucune erreur, aucune question d'approbation ; aucun redemarrage ni demarrage declenche. | | |
| 3 | Modifier le fichier hors interface (terminal du projet, ajouter `tree`), puis, sans recharger les reglages, enregistrer une autre modification. | Message « env.yaml modifie depuis l'affichage : recharge » ; rien n'est ecrase (`tree` toujours la). | | |
| 4 | Fermer puis Ouvrir. | Aucun ecran d'approbation apres l'enregistrement par l'interface ; l'ajout fait hors interface (etape 3) redemande l'approbation. | | |
| 5 | Poser un `env-template.yaml` non approuve, enregistrer l'environnement du projet. | L'approbation reste « en attente » (le template doit etre approuve). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 12 — #339 : fichier `.claude-launcher/env.yaml` ecrit a la main

**Validation** : HUMAIN — **Issues** : #339, #338

**Objectif** : un fichier cree hors interface est relu, affiche, soumis a approbation a l'ouverture, puis applique (redemarrage `[o/N]` si une session existe).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **ouvert** : dans son terminal, creer `.claude-launcher/env.yaml` avec `packages: [vim]` (garder la ligne `image:`). | — | | |
| 2 | Reglages du projet › Environnement (recharger). | `vim` dans « Paquets » ; approbation « a approuver ». | | |
| 3 | Fermer, puis Ouvrir. | Ecran d'approbation montrant `vim` ; rien n'est demarre avant la reponse. | | |
| 4 | Accepter. | Progression « installation des paquets… » ; ouverture reussie ; `vim --version` repond. | | |
| 5 | Session ouverte : ajouter `tree` a la main, Ouvrir de nouveau. | Approbation redemandee, puis question `[o/N]` de redemarrage (session en cours) ; defaut non. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 16 — #346 : erreur de validation des delais, correction, enregistrement (global ET projet)

**Validation** : HUMAIN — **Issues** : #346 #345

**Objectif** : une valeur refusee affiche l'erreur ; la corriger la fait disparaitre, « Enregistrer » se reactive, l'enregistrement aboutit et la valeur est relue. Projet **factice** uniquement.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes parametres › Conteneurs (session utilisateur) : « Installation des paquets » = 5, Enregistrer. | Refus « entre 30 et 1800 secondes » ; Enregistrer grise tant que l'erreur est la. | | |
| 2 | Corriger la valeur en 60. | L'erreur disparait, Enregistrer se reactive ; enregistrer : succes. | | |
| 3 | Recharger les parametres. | 60 est relu. | | |
| 4 | Memes etapes 1 a 3 dans les reglages d'un projet **factice** (onglet environnement). | Memes resultats (refus, correction, enregistrement, valeur relue). | | |
| 5 | (cas c) Fichier env.yaml ne contenant que l'ancienne cle `packages_by_manager` : vider « Paquets », Enregistrer. | Enregistrement reussi, pas d'erreur « introuvable » ; fichier relu coherent. | | |
| 6 | (cas d-b) Reglages du projet factice : saisir une valeur valide (ex. delai 600, un paquet), Enregistrer. | Enregistrement reussi ; valeur relue apres rechargement. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 18 — #347 : apercu fusionne, le commun de l'utilisateur est libelle

**Validation** : HUMAIN — **Issues** : #347

**Objectif** : l'apercu fusionne d'un projet utilisateur suit l'ordre commun → template → projet et indique l'origine ; l'admin est inchange. Projet **factice**.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes parametres › Conteneurs : renseigner un paquet (`jq`), une ligne de setup, un delai (packages = 600) ; enregistrer. | Enregistrement reussi. | | |
| 2 | Reglages d'un projet factice › apercu fusionne. | Paquet, setup et bloc `timeouts:` avec l'origine « commun » (bleu, legende « commun (Mes parametres › Conteneurs) »), ordre commun → template → projet. | | |
| 3 | Ajouter au projet un paquet propre (`tree`), enregistrer. | Origine « projet » ; celui du commun reste « commun ». | | |
| 4 | Ajouter au projet le meme paquet que le commun (`jq`). | Un seul `jq` dans l'apercu (pas de doublon). | | |
| 5 | Session admin : apercu fusionne d'un projet. | Inchange : « ajoute par le launcher », aucune origine « commun ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] #339 : environnement editable des que le conteneur tourne, message unique projet arrete, enregistrement sans nouvelle question, fichier ecrit a la main (scenarios 10 et 12).
- [ ] #345/#346 : erreur de validation corrigee, Enregistrer reactive, global ET projet (scenario 16).
- [ ] #347 : apercu fusionne commun → template → projet avec origines, admin inchange (scenario 18).

## Notes QA

[Espace pour observations]
