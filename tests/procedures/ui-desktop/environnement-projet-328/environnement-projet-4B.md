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

### Scenario 7 — #328 : onglet Conteneurs (champs et refus de saisie)

**Validation** : QA-CHROME — **Issues** : #328

**Objectif** : l'onglet n'a plus de champ « Paquets par gestionnaire », porte « Delais du demarrage », et refuse une valeur hors bornes sans rien ecrire.
**URL** : `{QUALIF_URL}/` › Mes parametres › Conteneurs
**Prerequis** : session connectee d'un **utilisateur** (pas l'admin : le champ « Delais du demarrage » n'est rendu que dans un espace d'utilisateur ; sinon la QA le dit N/T et le teamleader repasse le scenario en HUMAIN). Saisie non secrete, refus avant ecriture : aucune donnee de l'utilisateur n'est modifiee.

| Etape | Action (Chrome) | Assertion observable |
|-------|-----------------|---------------------|
| 1 | Aller a Mes parametres › Conteneurs. | Le texte « Paquets par gestionnaire » est **absent** de la page ; le champ « Paquets » est present. | 
| 2 | Lire les champs de la section. | Le texte « Delais du demarrage » est present avec trois champs numeriques (paquets, commande de setup, setup). | 
| 3 | Lire l'aide du champ `setup`. | L'aide contient « sudo possible » (le texte `sudo <commande>` n'existe que dans le message de refus de validation). | 
| 4 | Saisir `5` dans le delai des paquets, cliquer sur Enregistrer. | Un message d'erreur contient « entre 30 et 1800 secondes » ; la page n'affiche pas « Enregistre ». | 
| 5 | Recharger la page. | La valeur saisie `5` n'est plus presente (rien n'a ete ecrit). | 

**Verdict** : [ ] PASS  [ ] FAIL

---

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

## Criteres de Validation

- [ ] Onglet Conteneurs : champs et refus de saisie (scenario 7).
- [ ] #339 : environnement editable des que le conteneur tourne, message unique projet arrete, enregistrement sans nouvelle question, fichier ecrit a la main (scenarios 10 et 12).
- [ ] #345/#346 : erreur de validation corrigee, Enregistrer reactive, global ET projet (scenario 16).

## Notes QA

[Espace pour observations]
