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
| 3 | Lire l'aide du champ `setup`. | L'aide contient « sudo possible » (le texte `sudo <commande>` n'existe que dans le message de refus de validation). | 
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

### Scenario 9 — #338 (GATE LOT-4) : chemin `.claude-launcher/env.yaml`, repli sur la racine, deplacement a l'ouverture

**Validation** : HUMAIN — **Issues** : #338

**Objectif** : l'environnement du projet vit dans `.claude-launcher/env.yaml` ; un fichier laisse a la racine par les versions anterieures est lu puis deplace a l'ouverture, sans redemander l'approbation.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice ouvert. Dans son terminal, a la racine du projet : `printf 'image: <image du projet>\npackages: [vim]\n' > env.yaml` (pas de `.claude-launcher/env.yaml` propre), puis fermer le projet. | — | | |
| 2 | Ouvrir le projet. | Une ligne signale le deplacement de `env.yaml` vers `.claude-launcher/` ; si le fichier etait deja approuve, aucune question d'approbation. | | |
| 3 | Terminal : `ls env.yaml .claude-launcher/env.yaml`. | `env.yaml` a la racine : absent ; `.claude-launcher/env.yaml` : present, meme contenu. | | |
| 4 | Recreer un `env.yaml` a la racine **et** garder `.claude-launcher/env.yaml`, fermer, ouvrir. | Ligne « env.yaml a la racine ignore : `.claude-launcher/env.yaml` fait foi » ; le fichier de `.claude-launcher/` est inchange. | | |
| 5 | Reglages du projet › Environnement : enregistrer une modification. | Le fichier modifie est `.claude-launcher/env.yaml` (jamais la racine). | | |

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

### Scenario 11 — #340 (GATE LOT-4) : projet arrete, demarrage « fichiers seulement »

**Validation** : HUMAIN — **Issues** : #340, #339

**Objectif** : sur un projet arrete, les reglages disent une seule chose et ne demarrent rien ; « Demarrer (fichiers seulement) » met en marche un conteneur minimal (sans outils, sans gh, sans session) dans lequel l'environnement s'edite ; « Ouvrir » le demarre completement sans question.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **arrete**. Reglages du projet › Environnement. | Message unique : « Projet arrete : l'environnement est un fichier du projet. Demarre-le pour le modifier. » ; champs non editables ; rien n'est demarre ; boutons « Demarrer (fichiers seulement) » et « Ouvrir ». | | |
| 2 | Cliquer « Demarrer (fichiers seulement) ». | Etat « demarre (fichiers seulement) — Ouvrir pour demarrer completement » ; pas de session, pas de « pret » ; les champs deviennent editables. | | |
| 3 | Backend docker/podman : `docker exec <conteneur> ps -eo user,args` ; k8s : `kubectl -n <ns> exec <pod> -- ps -eo user,args`. | Aucun processus root ; ni tmux, ni claude, ni installation d'outils ; un `sleep` sous l'uid du projet. | | |
| 4 | Ajouter `vim` dans les reglages, enregistrer. | Enregistre ; l'etat « fichiers seulement » demeure, rien n'est installe. | | |
| 5 | Attendre 2 minutes (sondage). | Le projet n'est ni relance ni compte en echec. | | |
| 6 | Cliquer « Ouvrir ». | Redemarrage complet **sans question** ; phase d'installation des paquets ; ouverture reussie ; `vim --version` repond. | | |
| 7 | Backend k8s : verifier `kubectl -n <ns> get statefulset <nom> -o yaml \| grep CL_START_MODE` apres l'ouverture. | Variable `CL_START_MODE` absente (retiree a l'ouverture complete). | | |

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

### Scenario 13 — #340 (k8s) : decision « fichiers seulement » lue sur le gabarit

**Validation** : HUMAIN — **Issues** : #340

**Objectif** : sur k8s, le mode « fichiers seulement » se decide d'apres `CL_START_MODE` du StatefulSet, meme quand le pod ne repond pas encore ; double clic sans double demarrage.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Backend k8s, projet arrete : cliquer deux fois vite sur « Demarrer (fichiers seulement) ». | Un seul demarrage ; le 2e clic rend « en marche » sans rien relancer. | | |
| 2 | `kubectl -n <ns> get statefulset <nom> -o jsonpath='{.spec.template.spec.containers[0].env}'`. | `CL_START_MODE=files` present. | | |
| 3 | Pendant le demarrage du pod (avant sa reponse), rafraichir les reglages du projet. | Etat « demarre (fichiers seulement) », pas « arrete ». | | |
| 4 | Cliquer « Ouvrir ». | Demarrage complet sans question ; `CL_START_MODE` retire du StatefulSet ; les messages d'erreur eventuels ne contiennent ni adresse du cluster ni namespace. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 14 — #337 : Rafraichir un projet arrete, bandeau d'avancement jusqu'a la fin

**Validation** : HUMAIN — **Issues** : #337

**Objectif** : « Rafraichir » (F5) d'un projet arrete demarre le conteneur, l'attend, relit l'etat ; le bandeau d'avancement reste affiche jusqu'a la fin ; un echec est nomme avec sa phase.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **arrete** : menu du projet › Rafraichir. | Le bandeau montre les etapes (demarrage, conteneur, etat) et NE disparait PAS avant la fin ; la ligne finit « en marche » (sans session). | | |
| 2 | Backend k8s (pod lent a creer) : meme action. | Le bandeau reste tant que le pod ne repond pas ; aucune erreur muette ; etat relu a la fin. | | |
| 3 | Provoquer un echec (backend injoignable pendant l'attente, ou delai de 90 s depasse). | Echec nomme avec la phase (demarrage ou etat), message conserve a l'ecran (pas efface par un rafraichissement). | | |
| 4 | Projet **en marche** : Rafraichir. | Rafraichissement simple et rapide, sans demarrage ni bandeau d'attente du conteneur. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 15 — #340 : conteneur ancien (cl.boot=4), mise a niveau refusee

**Validation** : HUMAIN — **Issues** : #340

**Objectif** : refuser la mise a niveau d'un conteneur cl.boot=4 ne pose jamais de 2e question et ne redemarre rien ; l'environnement modifie est dit non applique.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet cree par la version precedente (cl.boot=4), session ouverte ; modifier l'environnement ; Ouvrir ; repondre « n » a la mise a niveau. | Une seule question ; session intacte ; bandeau « environnement modifie non applique : ouvre le projet apres la mise a niveau du conteneur ». | | |
| 2 | Meme projet, environnement inchange ; Ouvrir ; refuser. | Aucun bandeau d'environnement. | | |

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

- [ ] Un projet neuf n'est « pret » qu'apres ses paquets et son setup (scenarios 1-2).
- [ ] Un paquet ou un setup en echec est nomme et laisse le projet arrete (scenarios 3-4).
- [ ] Un changement d'environnement est applique a la reouverture, avec accord, sans perdre le stockage (scenario 5).
- [ ] L'ancien format est lu et converti sans bandeau ni reecriture automatique (scenario 6).
- [ ] #338 : l'`env.yaml` du projet est lu et ecrit dans `.claude-launcher/` ; un fichier a la racine est deplace a l'ouverture (scenario 9).
- [ ] #339 : environnement editable des que le conteneur tourne, message unique projet arrete, enregistrement sans nouvelle question (scenarios 10 et 12).
- [ ] #340 : demarrage « fichiers seulement » sur action explicite, jamais de demarrage complet par un reglage (scenario 11).

## Notes QA

[Espace pour observations]
