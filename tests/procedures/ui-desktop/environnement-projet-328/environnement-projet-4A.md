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

### Scenario 11 — #353 : projet ferme, chaque lecture et chaque enregistrement demarrent puis referment

**Validation** : HUMAIN — **Issues** : #353 #340 #339

**Objectif** : aucun bouton ; la lecture et l'ecriture des fichiers du projet se font dans un conteneur minimal demarre puis referme par le serveur, a chaque action.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Réglages du projet fermé › Environnement (page qui s’affiche) | La page affiche « ⏳ Lecture des fichiers du projet… », champs grisés, puis éditables. Aucun bouton « fichiers seulement », aucun bandeau « Démarre-le » | | |
| 2 | Pendant la lecture, relever les processus : docker exec <conteneur> ps -eo user,args (k8s : kubectl -n <ns> exec <pod> -- ps -eo user,args) | Aucun processus root ; ni tmux, ni claude, ni installation d’outils ; un sleep sous l’uid du projet | | |
| 3 | Une fois la page affichée : état du conteneur (docker ps -a ; k8s : kubectl -n <ns> get statefulset <nom> -o jsonpath='{.spec.replicas} {.spec.template.spec.containers[0].env}') | Refermé : conteneur arrêté (k8s : 0 réplique et pas de CL_START_MODE). La ligne du projet est revenue à « fermé » | | |
| 4 | Ajouter vim dans l’environnement, Enregistrer | « ⏳ Écriture dans le projet… », champs grisés, puis « Enregistré : appliqué à la prochaine ouverture » ; aucune question ; le conteneur est de nouveau refermé | | |
| 5 | Attendre 2 minutes (sondage), sans rien faire | Le projet reste fermé : ni relancé, ni compté en échec, ni conteneur resté en marche | | |
| 6 | « Ouvrir » | Démarrage complet sans question : paquets installés, ouverture réussie, vim --version répond | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 13 — #353 : actions rapprochees, « Ouvrir » ou « Fermer » pendant une action

**Validation** : HUMAIN — **Issues** : #353

**Objectif** : les actions sur un projet ferme sont serialisees ; 2 au plus par personne ; « Ouvrir » attend la fin de l'action puis demarre sans question.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Afficher la page Environnement du projet fermé, puis, sans attendre la fin, recliquer sur Enregistrer (deux actions rapprochées) | Les deux actions sont sérialisées : l’une après l’autre, jamais deux démarrages en même temps. Preuve : docker events (ou kubectl get pods -w) montre un démarrage, un arrêt, puis un 2ᵉ démarrage et un 2ᵉ arrêt | | |
| 2 | Lancer rapidement trois actions de la même personne sur des projets différents (ex. 3 pages Environnement de 3 projets fermés) | Les deux premières s’exécutent ; la troisième est refusée avec un message nommé et rien n’est démarré pour elle | | |
| 3 | Pendant une écriture (« ◐ écriture… » sur la ligne), cliquer « Ouvrir » sur ce projet | « Ouvrir » attend la fin de l’écriture, puis démarre complètement sans question ; l’enregistrement n’est pas perdu | | |
| 4 | Pendant une lecture, cliquer « Fermer » sur ce projet | « Fermer » attend la fin de l’action ; le projet est fermé ensuite | | |
| 5 | Fermer l’onglet/le navigateur pendant une action | Le serveur referme le projet quand même : la ligne revient à « fermé », aucun conteneur ne reste démarré (au besoin attendre 1 minute : ramasse-miettes) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 15 — #340 : conteneur ancien (cl.boot=4), mise a niveau refusee

**Validation** : HUMAIN — **Issues** : #340

**Objectif** : refuser la mise a niveau d'un conteneur cl.boot=4 ne pose jamais de 2e question et ne redemarre rien ; l'environnement modifie est dit non applique.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Modifier l’environnement par l’interface (Enregistrer dans les réglages du projet), ouvrir, répondre « n » à la mise à niveau | Une seule question ; session intacte ; bandeau « environnement modifié non appliqué : ouvre le projet après la mise à niveau du conteneur » | | |
| 2 | Même projet, environnement inchangé ; ouvrir ; refuser la mise à niveau | Aucun bandeau d’environnement | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 19 — #353 : la ligne du projet affiche « ◐ lecture… » / « ◐ ecriture… » puis « ferme »

**Validation** : HUMAIN — **Issues** : #353

**Objectif** : etat visible sur la ligne de l'arbre pendant une action ; aucune trace du mode « fichiers seulement ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir la page Environnement du projet fermé en regardant sa ligne dans l’arbre | La ligne affiche « ◐ lecture… » pendant l’action puis revient à « fermé » | | |
| 2 | Enregistrer une modification en regardant la ligne | « ◐ écriture… » puis « fermé » | | |
| 3 | Provoquer un échec pendant l’action (ex. backend injoignable en cours de lecture) | Cause nommée dans la page avec « Réessayer » ; la ligne est à « fermé » ; le projet n’est pas resté démarré | | |
| 4 | Aucun bouton « Démarrer (fichiers seulement) » ni aide associée, nulle part dans l’interface | Aucun bouton, aucune aide, aucun état « fichiers seulement » persistant | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 20 — #352 / #353 : k8s, « Ouvrir » juste apres un enregistrement reussit

**Validation** : HUMAIN — **Issues** : #352 #353

**Objectif** : sur k8s, ouvrir aussitot apres un enregistrement ne rencontre plus de pod termine.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Réglages du projet fermé › Environnement : modifier (ex. ajouter tree), Enregistrer, attendre « Enregistré » | « Enregistré : appliqué à la prochaine ouverture » ; le projet est de nouveau fermé | | |
| 2 | Aussitôt après, cliquer « Ouvrir » | L’ouverture réussit (plus d’échec « pod terminé / StatefulSet ») ; aucun pod n’est recréé pour sortir d’un mode ; kubectl get statefulset <nom> -o yaml \| grep CL_START_MODE : absent | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 21 — #357 : projet en erreur, Fermer / « Forcer la fermeture » remet le compteur a zero

**Validation** : QA-CHROME — **Issues** : #357

**Objectif** : apres un refus de paquet, fermer (ou forcer la fermeture) puis relancer repart de zero : plus de « trop d'actions en cours », plus de « Demarrage du conteneur… » fige.
**URL** : `{QUALIF_URL}/` › projet factice `toto/qualif-factice-1` (k8s) › Mes parametres › Conteneurs
**Prerequis** : session connectee de l'utilisateur ; projet factice uniquement ; aucun secret.

| Etape | Action (Chrome) | Assertion observable |
|-------|-----------------|---------------------|
| 1 | Packages `[jq, paquet-qui-nexiste-pas-328]`, Ouvrir. | Le terminal affiche « paquets introuvables dans les depots (nom exact) : paquet-qui-nexiste-pas-328 » ; etat stable 30 s, pas de boucle. |
| 2 | Retirer le paquet fautif, Fermer, lire les reglages du projet. | Champs lisibles et enregistrables ; aucun message « trop d'actions en cours ». |
| 3 | Relancer l'ouverture. | « demarrage du conteneur en cours » avec compteur remis a zero, puis session atteinte. |
| 4 | Si Fermer est refuse : « Forcer la fermeture… » puis relance. | Carte « arrete » + « ⚠ dernier echec : paquets introuvables… » ; la relance repart de zero. |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 22 — #348 : setup en echec, projet conserve arrete

**Validation** : QA-CHROME — **Issues** : #348

**Objectif** : un `setup` qui echoue est nomme et le projet est conserve arrete.
**URL** : `{QUALIF_URL}/` › projet factice `toto/qualif-factice-1`
**Prerequis** : session connectee ; projet factice ; saisie non secrete.

| Etape | Action (Chrome) | Assertion observable |
|-------|-----------------|---------------------|
| 1 | `setup: [false]`, Enregistrer, Ouvrir. | « setup en echec : false (code 1) — voir le journal /var/log/cl-install.log ; le projet est conserve arrete ; corrige le setup ou rouvre pour reessayer ». |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 23 — #354 : double-clic rapide sur « Ouvrir » = une seule session

**Validation** : QA-CHROME — **Issues** : #354

**Objectif** : deux ouvertures rapprochees ne creent qu'une session, sans erreur « duplicate session ».
**URL** : `{QUALIF_URL}/` › projet factice `toto/qualif-factice-1`
**Prerequis** : session connectee ; projet factice.

| Etape | Action (Chrome) | Assertion observable |
|-------|-----------------|---------------------|
| 1 | Double-cliquer deux fois de suite, rapidement, sur Ouvrir. | Un seul onglet « qualif-factice-1 », une session ; le texte « duplicate session » est absent. |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 24 — #349 / #357 : apres un refus, la ligne du projet reste « ouvert ici ▲ »

**Validation** : HUMAIN — **Issues** : #349 #357

**Objectif** : trancher si la ligne du projet qui reste « ouvert ici ▲ » apres un refus (paquet absent, setup en echec), jusqu'a Fermer / Forcer, est acceptable.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Provoquer un refus (paquet inexistant), regarder la ligne du projet dans l'arbre et sa carte | Ligne « ouvert ici ▲ » avec un onglet en erreur ; carte « conteneur en marche » ; Fermer ou Forcer la remet « arrete ». **Acceptable : OK ; sinon KO + commentaire** | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Un projet neuf n'est « pret » qu'apres ses paquets et son setup (scenarios 1-2).
- [ ] Un paquet ou un setup en echec est nomme et laisse le projet arrete (scenarios 3-4).
- [ ] Un changement d'environnement est applique a la reouverture, avec accord, sans perdre le stockage (scenario 5).
- [ ] L'ancien format est lu et converti sans bandeau ni reecriture automatique (scenario 6).
- [ ] Onglet Conteneurs : champs et refus de saisie (scenario 7).
- [ ] #338 : l'`env.yaml` du projet est lu et ecrit dans `.claude-launcher/` ; un fichier a la racine est deplace a l'ouverture (scenario 9).
- [ ] #353 : projet ferme = lecture/ecriture par un conteneur minimal demarre puis referme, actions serialisees, « Ouvrir » apres l'action, ligne « ◐ lecture… / ecriture… » (scenarios 11, 13, 19, 20).
- [ ] #340 : conteneur cl.boot=4, mise a niveau refusee (scenario 15).
- [ ] #357 / #348 / #354 : fermeture apres refus sans « trop d'actions », setup en echec nomme, double ouverture = une session (scenarios 21-23, QA-CHROME) ; ligne « ouvert ici ▲ » apres refus a trancher (scenario 24).

## Notes QA

[Espace pour observations]
