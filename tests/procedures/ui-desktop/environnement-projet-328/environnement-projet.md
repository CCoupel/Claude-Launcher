# Procedure de Test — demarrage complet avec l'environnement du projet (#328)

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

### Scenario 1 — #328 : « pret » seulement apres les paquets et le setup (k8s puis docker)

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : un projet neuf dont l'environnement declare des paquets et un `setup` n'est ouvert qu'une fois tout installe ; le terminal trouve deja les outils.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Backend k8s : creer `cat/env1` avec un `env.yaml` : `packages: [jq, tree]`, `setup: ["echo installe > /space/.claude/home/setup-ok.txt"]` (le setup tourne sous ton uid). | L'ouverture affiche une progression par phase (« installation des paquets… », puis « setup 1/1 : … »), puis le terminal s'ouvre. | | |
| 2 | Dans le terminal : `jq --version`, `tree --version`, `cat ~/setup-ok.txt`. | Les deux outils repondent ; le fichier contient « installe ». | | |
| 3 | Dans le terminal : `id -u`. | L'uid du traitement (pas 0) : la session n'est pas root. | | |
| 4 | Repeter 1 a 3 sur le backend docker/podman (`cat/env2`). | Memes resultats. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — #328 : fusion commun → template → projet, phase par phase

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : les trois niveaux s'additionnent ; tous les paquets sont installes avant la premiere ligne de `setup` ; les lignes de `setup` s'executent dans l'ordre commun, template, projet.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes parametres › Conteneurs : `packages: [tree]`, `setup: ["echo commun >> ~/ordre.txt; tree --version >> ~/ordre.txt"]` ; enregistrer. | Enregistre sans avertissement « non installes ». | | |
| 2 | Creer un projet neuf dont l'`env.yaml` declare `packages: [jq]` et `setup: ["echo projet >> ~/ordre.txt"]`. Ouvrir. | Ouverture sans erreur (la ligne du commun s'appuie sur `tree`, declare au commun, et le setup du projet vient apres). | | |
| 3 | Terminal : `cat ~/ordre.txt`, `jq --version`. | « commun », la version de `tree`, puis « projet » (dans cet ordre) ; `jq` repond. | | |
| 4 | Retirer `tree` du commun, enregistrer, rouvrir un **autre** projet neuf sans paquet propre. | `tree` absent de ce projet (la fusion est additive, rien d'autre ne l'ajoute). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — #328 : paquet impossible a installer = refus nomme, projet conserve arrete

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : un paquet qui n'existe pas bloque l'ouverture avec un message qui le nomme ; le projet reste arrete (et la cause apparait sur sa ligne, #309) ; corriger la liste puis rouvrir reussit.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Creer `cat/env3` avec `packages: [jq, paquet-qui-nexiste-pas-328]`. Ouvrir. | Refus nomme : « paquets non installes : paquet-qui-nexiste-pas-328 » (sans `jq`), renvoi vers le journal ; le projet est conserve **arrete**. | | |
| 2 | Regarder la ligne du projet. | « ○ arrete » avec la pastille de cause orange (comme #309). | | |
| 3 | Retirer le paquet fautif de l'`env.yaml`, rouvrir. | Ouverture reussie ; `jq` repond dans le terminal. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — #328 : echec ou depassement du setup

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : une commande de `setup` en echec ou trop longue arrete la suite, le refus la nomme, le projet reste arrete ; les delais reglables (`timeouts`) sont tenus.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet neuf, `setup: ["echo un > ~/s1.txt", "exit 3", "echo trois > ~/s3.txt"]`. Ouvrir. | Refus nomme « setup en echec : exit 3 (code 3) » ; projet arrete. | | |
| 2 | Corriger en `setup: ["echo un > ~/s1.txt", "sleep 60"]` et `timeouts: {setup_command: 10, setup: 30}` (projet neuf). Ouvrir. | Au bout d'une dizaine de secondes (pas 5 minutes) : refus nomme qui cite `sleep 60` ; projet arrete. | | |
| 3 | Mettre `setup: ["echo ok > ~/ok.txt"]` sans `timeouts`, rouvrir. | Ouverture reussie. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — #328 : changement d'environnement sur un projet ouvert (redemarrage)

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : modifier l'environnement (paquets, setup, watch, timeouts) d'un projet dont le conteneur est « pret » avec un autre environnement le **redemarre** (k8s : le pod est supprime puis recree par le StatefulSet ; docker/podman : `restart`) pour rejouer le demarrage ; avec une session ouverte, la question `[o/N]` est posee ; le stockage est conserve. Le conteneur est de definition `cl.boot=4` (marque `DISABLE_AUTOUPDATER=1`) : un projet cree avant ce lot est mis a niveau par le meme redemarrage (contrat §5 bis).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet ouvert avec une session en cours ; creer `~/temoin.txt` dans le terminal. Ajouter `tree` aux paquets du projet, ouvrir de nouveau. | Question de redemarrage `[o/N]` (une session existe). | | |
| 2 | Repondre `N`. | Rien n'est redemarre, la session continue, un bandeau dit que le changement n'est pas applique. | | |
| 3 | Rouvrir et repondre `o`. | Conteneur/pod redemarre (la session precedente disparait) ; ouverture reussie ; `tree` repond ; `~/temoin.txt` toujours present (stockage conserve). | | |
| 4 | Modifier seulement `timeouts.packages` (ex. 600), rouvrir (sans session ouverte). | Redemarrage **sans question** (aucune session a perdre), puis ouverture reussie. | | |
| 5 | Terminal : `echo $DISABLE_AUTOUPDATER` (ou inspecter le conteneur : label `cl.boot=4`). | `1` ; definition a jour. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — #328 : migration de `packages_by_manager`

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : un ancien `env.yaml` est lu sans erreur ; l'avertissement « obsolete » n'apparait que dans les reglages (jamais en bandeau d'ouverture) ; rien n'est reecrit sans enregistrement ; l'enregistrement ecrit la forme unique.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet dont l'`env.yaml` porte `packages_by_manager: {apt: [jq]}` (a poser par fichier). Ouvrir. | Ouverture reussie, `jq` installe ; **aucun bandeau** sur `packages_by_manager`. | | |
| 2 | Reglages du projet. | Avertissement « `packages_by_manager` est obsolete : utilise `packages: [apt:gh, apk:github-cli, …]` » ; `jq` apparait dans « Paquets » avec la note « converti depuis packages_by_manager (obsolete) — enregistrer ecrit la forme unique » ; plus de champ « Paquets par gestionnaire ». | | |
| 3 | Verifier le fichier sans enregistrer. | Fichier inchange. | | |
| 4 | Enregistrer depuis les reglages, relire le fichier. | `packages: [apt:jq]`, plus de `packages_by_manager`. | | |
| 5 | Rouvrir le projet. | Ni recreation ni re-jeu du `setup` (la conversion ne change pas l'empreinte). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — #328 : onglet Conteneurs (champs et refus de saisie)

**Validation** : QA-CHROME — **Issues** : #328

**Objectif** : l'onglet n'a plus de champ « Paquets par gestionnaire », porte « Delais du demarrage », et refuse une valeur hors bornes sans rien ecrire.
**URL** : `{QUALIF_URL}/` › Mes parametres › Conteneurs
**Prerequis** : session connectee d'un **utilisateur** (pas l'admin : le champ « Delais du demarrage » n'est rendu que dans un espace d'utilisateur ; sinon la QA le dit N/T et le teamleader repasse le scenario en HUMAIN). Saisie non secrete, refus avant ecriture : aucune donnee de l'utilisateur n'est modifiee.

| Etape | Action (Chrome) | Assertion observable |
|-------|-----------------|---------------------|
| 1 | Aller a Mes parametres › Conteneurs. | Le texte « Paquets par gestionnaire » est **absent** de la page ; le champ « Paquets » est present. | 
| 2 | Lire les champs de la section. | Le texte « Delais du demarrage » est present avec trois champs numeriques (paquets, commande de setup, setup). | 
| 3 | Lire l'aide du champ `setup`. | L'aide contient `sudo <commande>`. | 
| 4 | Saisir `5` dans le delai des paquets, cliquer sur Enregistrer. | Un message d'erreur contient « entre 30 et 1800 secondes » ; la page n'affiche pas « Enregistre ». | 
| 5 | Recharger la page. | La valeur saisie `5` n'est plus presente (rien n'a ete ecrit). | 

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — #328 : format des paquets, fusion, delais, phases, admin (tests automatises)

**Validation** : AUTO — **Issues** : #328

**Objectif** : joue par `qa` (tests Go, jamais de reseau ni de vrai projet) ; aucun jugement humain.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `go test ./core -run 'ParsePackages328|Merge328|OpenUserEnv328|ValidateUserEnv328|ValidateConfig328|UserHooksNotes328'` | Format unique (deux profils, alias, 64 entrees, conversion deterministe), fusion additive, refus nommes, aucun bandeau d'ouverture. | | |
| 2 | `go test ./core -run 'Timeouts328|UserScript328'` | Bornes et fusion cle par cle, plafond 1530 s ; script : resolution des prefixes, revalidation de chaque mot, phases paquets → setup → pret, echec nomme, environnement du setup propre, CL_* retirees du pid1, delais tenus. | | |
| 3 | `go test ./core -run 'AdminBootstrap328|Transport328|Fingerprint328'` | bootstrap.sh de l'admin par gestionnaire avec la seule variable CL_PKGS ; aucune valeur dans l'argv ni le manifeste ; empreinte stable a la conversion. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 9 — #328 (GATE LOT-4) : environnement du projet editable arrete ou demarre, enregistrement sans nouvelle question

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : les `packages` (et le reste de l'environnement) du projet se voient et se modifient projet arrete OU demarre, sans lecture seule ni message « le projet doit etre demarre » ; un enregistrement par l'interface ne redemande pas l'approbation a l'ouverture.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice ouvert (session en cours) : Reglages du projet › Environnement. | Les champs (Paquets, Setup, Delais…) sont editables, aucune mention « lecture seule » ni « demarrer le projet ». | | |
| 2 | Ajouter le paquet `vim`, enregistrer. | Enregistre ; aucun message d'erreur ; pas de question d'approbation. | | |
| 3 | Fermer le projet (arrete). Rouvrir Reglages du projet › Environnement. | `vim` est affiche dans « Paquets » ; champs editables ; aucun message « doit etre demarre ». | | |
| 4 | Projet arrete : ajouter `tree`, enregistrer. | Enregistre sans erreur ; `tree` apparait apres relecture. | | |
| 5 | Ouvrir le projet. | Aucun ecran d'approbation (l'enregistrement par l'interface a re-scelle l'approbation) ; redemarrage selon [o/N] si une session existe ; `vim` et `tree` repondent dans le terminal. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 10 — #328 (GATE LOT-4) : `.claude-launcher/env.yaml` ecrit a la main

**Validation** : HUMAIN — **Issues** : #328

**Objectif** : un fichier d'environnement ecrit hors interface (editeur, `git pull`) est relu par l'interface, soumis a approbation, puis applique au demarrage.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice arrete. Dans son dossier, creer `.claude-launcher/env.yaml` : `packages: [vim]` (a la main, en gardant la ligne `image:` existante). | — | | |
| 2 | Reglages du projet › Environnement. | `vim` apparait dans « Paquets » ; l'etat d'approbation est « a approuver ». | | |
| 3 | Ouvrir le projet. | Ecran d'approbation qui montre `vim` ; rien n'est demarre avant la reponse. | | |
| 4 | Accepter. | Ouverture reussie ; progression « installation des paquets… » ; `vim --version` repond dans le terminal. | | |
| 5 | Fermer, modifier a nouveau le fichier a la main (ajouter `tree`), rouvrir. | Nouvelle approbation demandee (fichier modifie hors interface) ; apres accord, `tree` repond. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Un projet neuf n'est « pret » qu'apres ses paquets et son setup (scenarios 1-2).
- [ ] Un paquet ou un setup en echec est nomme et laisse le projet arrete (scenarios 3-4).
- [ ] Un changement d'environnement est applique a la reouverture, avec accord, sans perdre le stockage (scenario 5).
- [ ] L'ancien format est lu et converti sans bandeau ni reecriture automatique (scenario 6).
- [ ] L'environnement du projet est editable arrete comme demarre, sans nouvelle approbation apres un enregistrement par l'interface (scenario 9).
- [ ] Un `.claude-launcher/env.yaml` ecrit a la main est relu, approuve puis applique (scenario 10).

## Notes QA

[Espace pour observations]
