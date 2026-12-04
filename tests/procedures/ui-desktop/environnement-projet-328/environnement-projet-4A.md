# Procedure de Test — LOT-4A : demarrage complet avec l'environnement du projet (#328, #338, #340)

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

### Scenario 5 — #328 / #349 : changement d'environnement sur un projet ouvert — (A) par l'interface, (B) a la main

**Validation** : HUMAIN — **Issues** : #328 #349

**Objectif** : modifier l'environnement d'un projet dont le conteneur est « pret » le **redemarre** (k8s : pod supprime puis recree ; docker/podman : `restart`) ; avec une session ouverte, la question `[o/N]` est posee ; le stockage est conserve. **Deux facons de modifier, deux comportements** : (A) par l'interface (re-sceau, pas d'ecran d'approbation) ; (B) a la main dans le fichier (ecran d'approbation AVANT la question).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | **(A)** Projet ouvert avec session ; creer `~/temoin.txt`. Reglages du projet › environnement : ajouter `tree`, **Enregistrer**. | Enregistrement reussi, **aucun ecran d'approbation** (re-sceau). | | |
| 2 | (A) Ouvrir de nouveau le projet. | Question `[o/N]` (une session existe). | | |
| 3 | (A) Repondre `N` (ou Entree). | Rien n'est redemarre, session continue ; **bandeau** « environnement modifie non applique ». **Preuve** : `~/temoin.txt` present, `tree` absent. | | |
| 4 | (A) Rouvrir, repondre `o`. | Redemarrage (session disparait), ouverture reussie, `tree` repond, `~/temoin.txt` present. | | |
| 5 | (A) Modifier seulement `timeouts.packages` (ex. 600) par l'interface, rouvrir **sans** session. | Redemarrage **sans question**, puis ouverture reussie. | | |
| 6 | Terminal : `echo $DISABLE_AUTOUPDATER` (ou label `cl.boot=4`). | `1` ; definition a jour. | | |
| 7 | **(B)** Projet ouvert avec session ; dans un terminal, editer `.claude-launcher/env.yaml` (ajouter `tree`) **sans passer par l'interface**, puis ouvrir de nouveau. | **Ecran d'approbation d'abord** : l'onglet ne s'ouvre pas tant que tu n'as pas decide ; **ni question [o/N] ni bandeau « modifie » a ce stade** (normal). **Preuve** : l'ecran liste le changement. | | |
| 8 | (B) **Approuver**. | L'ouverture continue : question `[o/N]` ; `N` → bandeau « environnement modifie non applique », session intacte. | | |
| 9 | (B) Refaire l'edition a la main, ouvrir, **Refuser** l'approbation. | Rien n'est applique, conteneur et session intacts, aucune question de redemarrage. | | |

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

### Scenario 13 — #340 / #350 : « Demarrer (fichiers seulement) » — un clic, deux clics rapides, double-clic sur la carte, k8s

**Validation** : HUMAIN — **Issues** : #340 #350

**Objectif** : le mode « fichiers seulement » ne se lance que par le **bouton** ; deux clics rapides sur le bouton ne demarrent qu'une fois ; un double-clic sur la **carte** du projet ouvre le projet (comportement normal). Projets **factices arretes**. Etapes 1-3 : docker/podman ; 4-6 : k8s.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Reglages du projet › environnement. Cliquer **une seule fois** sur « Demarrer (fichiers seulement) ». | Le libelle du bouton ne change pas pendant l'attente, « Ouvrir » est grise ; a la fin « fichiers seulement — Ouvrir pour demarrer completement », champs editables. **Preuve** : `docker ps` montre le conteneur en marche ; `docker exec <conteneur> cat /var/lib/claude-launcher/phase` repond `files` (jamais `ready`). | | |
| 2 | Fermer le projet, puis cliquer **deux fois tres vite** sur le bouton (deux clics sur le meme bouton). | Un seul demarrage, le 2e clic est ignore. **Preuve** : `docker inspect -f '{{.State.StartedAt}}' <conteneur>` releve apres le 1er puis le 2e clic : meme valeur ; etat final « fichiers seulement ». | | |
| 3 | **Double-clic sur la carte/ligne du projet** (pas sur le bouton), projet arrete. | Ouvre le projet normalement (demarrage complet, onglet du projet) — ce n'est PAS le mode fichiers. **Preuve** : phase `ready`, session presente. | | |
| 4 | k8s, projet arrete : un clic sur « Demarrer (fichiers seulement) ». | **Preuve** : `kubectl -n <ns> get statefulset <nom> -o jsonpath='{.spec.template.spec.containers[0].env}'` contient `CL_START_MODE=files` ; le pod passe Running. | | |
| 5 | k8s, pendant que le pod demarre : rafraichir les reglages du projet. | Etat « demarre (fichiers seulement) », jamais « arrete ». | | |
| 6 | k8s : « Ouvrir ». | Demarrage complet sans question ; `CL_START_MODE` retire du StatefulSet ; un message d'erreur eventuel ne contient ni adresse du cluster ni namespace. | | |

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

## Criteres de Validation

- [ ] Un projet neuf n'est « pret » qu'apres ses paquets et son setup (scenarios 1-2).
- [ ] Un paquet ou un setup en echec est nomme et laisse le projet arrete (scenarios 3-4).
- [ ] Un changement d'environnement est applique a la reouverture, avec accord, sans perdre le stockage (scenario 5).
- [ ] L'ancien format est lu et converti sans bandeau ni reecriture automatique (scenario 6).
- [ ] Onglet Conteneurs : champs et refus de saisie (scenario 7).
- [ ] #338 : l'`env.yaml` du projet est lu et ecrit dans `.claude-launcher/` ; un fichier a la racine est deplace a l'ouverture (scenario 9).
- [ ] #340 : demarrage « fichiers seulement » sur action explicite, jamais de demarrage complet par un reglage ; k8s sur le gabarit ; conteneur cl.boot=4 (scenarios 11, 13, 15).

## Notes QA

[Espace pour observations]
