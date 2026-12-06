# Procedure de Test — LOT-6.2 : creation suivie (#351) et progression d'ouverture en groupes (#335)

**Version** : 7.1.1 (QUALIF a renseigner au deploiement)
**Date** : 2026-12-06
**Testeur** : `qa` dans Chrome (scenarios `QA Chrome : oui`), puis HUMAIN (utilisateur)

Maquettes : M1 `_work/mockup/v7.1.1/ui/project_open__progression_phases.html` (version retenue A revisee),
M2 `_work/mockup/v7.1.1/ui/new_project__creation_suivie.html`. Contrats : `contracts/desktop-dispatch.md`
(« v7.1.1 — LOT-6.2 »), `contracts/user-backends.md` §5 bis « Groupes Commun / Projet » et « Progression affichee ».

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/`, connexion GitHub faite.
- [ ] Projets **factices uniquement** (jamais un projet reel), noms `factice-351-*`, a supprimer en fin de procedure.
- [ ] Un backend **k8s** (creation lente, > 30 s) et un backend docker/podman. Un compte utilisateur ; un compte admin pour le scenario 55.
- [ ] Pour M1 : environnement **commun** (Reglages › Mes parametres › Conteneurs : au moins 1 paquet et 1 setup, ex. paquet `jq`, setup `echo commun`) et environnement **du projet** (env.yaml : 1 paquet, ex. `tree`, et 2 setups `echo p1` / `echo p2`).

## Scenarios

### Scenario 51 — Creation reussie suivie dans la boite (source vide, k8s)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #351

**Objectif** : « Creer et ouvrir » repond tout de suite, la boite suit les etapes, puis ferme et ouvre l'onglet ; aucune erreur brute.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | « Nouveau projet », source **Vide**, nom `factice-351-a`, backend k8s, « Creer et ouvrir » | Le formulaire est remplace **immediatement** par « Creation de <cat>/factice-351-a… » avec les etapes preparation · creation du conteneur · demarrage · git init | | |
| 2 | Observer pendant 30 a 90 s | Chaque etape passe de ○ a ◌ (avec secondes) puis ✓ ; l'etape « demarrage » affiche la phase en cours (« commun : installation des outils… », « projet : paquets du projet… ») ; la mention « La creation continue si cette boite est fermee » est presente | | |
| 3 | Attendre la fin | Boite fermee, onglet du projet ouvert, projet dans l'arbre ; **aucun** message « Unexpected token » ni 504 | | |
| 4 | Memes etapes avec la source **Template** (`factice-351-b`) | Meme comportement, meme boite | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 52 — Une creation a la fois, annulation

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #351

**Objectif** : la place est reservee ; « Annuler la creation » defait tout.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer une creation k8s (`factice-351-c`) ; pendant qu'elle tourne, ouvrir un 2e « Nouveau projet » et valider | Refus nomme « creation en cours : attends sa fin ou annule-la » ; aucun 2e projet cree | | |
| 2 | Fermer la boite pendant la creation (« Fermer ») | La creation continue ; le projet apparait dans l'arbre a la fin | | |
| 3 | Lancer `factice-351-d`, cliquer « Annuler la creation » pendant l'etape « demarrage » | Arret en moins de ~2 s ; message d'annulation ; **aucun** projet `factice-351-d` dans l'arbre, ni StatefulSet/conteneur, ni dossier cree par cet appel | | |
| 4 | Relancer la creation de `factice-351-d` | Reussit (la place est liberee) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 53 — Session expiree : message lisible et reconnexion

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #351

**Objectif** : une page de connexion (HTML) ou un 401 ne donne jamais « Unexpected token '<' ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Boite « Nouveau projet » ouverte ; invalider la session (supprimer le cookie de session du site dans les outils du navigateur) ; « Creer et ouvrir » | Message « Ta session a expire. Reconnecte-toi puis verifie l'arbre : la creation a pu aboutir cote serveur. » avec **Fermer** et **Se reconnecter** | | |
| 2 | « Se reconnecter » | La page se recharge sur la connexion ; apres connexion l'arbre est coherent | | |
| 3 | Rouvrir le formulaire apres une session perdue (si « Revenir au formulaire » est propose) | Le formulaire est **tel qu'il etait**, non vide | | |
| 4 | Hors boite : provoquer le meme cas sur une action quelconque (ex. « Rafraichir ») | Bandeau de session existant, jamais une erreur d'analyse JSON | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 54 — Delai du proxy (504) et erreurs de transport

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #351

**Objectif** : un 502/503/504 est dit clairement, l'arbre est relu ; la creation n'en depend plus. (Non rejouable par QA : exige de couper ou ralentir l'ingress.)

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Pendant une creation, interrompre brievement l'ingress (ou bloquer `api/call` cote reseau) puis recharger | Message « Le serveur n'a pas repondu a temps (HTTP 504). L'action a peut-etre abouti : verifie avant de reessayer. » ; jamais « Unexpected token » | | |
| 2 | Retablir le reseau | L'arbre se met a jour ; le projet cree est la ; la boite de creation est coherente (en cours ou terminee) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 55 — Meme comportement en espace admin

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #351

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Admin : « Nouveau projet » (vide) sur un projet hote ou conteneur | Meme boite de suivi (preparation · git init pour un projet hote), meme refus « creation en cours », meme annulation | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 56 — Ouverture : groupes Commun / Projet titres, compteur par groupe

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #335

**Objectif** : conforme a M1 (version retenue A revisee) : deux groupes titres, une ligne par phase, ✓ vert / ✗ rouge avec la duree.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **arrete** avec les environnements du prerequis ; « Ouvrir » ; lire le terminal | En-tete « ⬡ <cat>/<nom> — <backend> », puis le titre **Commun** (« socle et Mes parametres › Conteneurs ») avec : installation des outils · configuration de sudo · transmission de l'environnement · paquets communs (n) : noms · setup commun 1/1 : commande | | |
| 2 | Lire la suite | Titre **Projet** (« <cat>/<nom> (env-template.yaml + env.yaml) ») avec : paquets du projet (n) : noms · setup du projet 1/2 : commande · setup du projet 2/2 : commande | | |
| 3 | Observer une phase longue | La ligne en cours est **reecrite sur place** avec « ◌ N s » (jaune), puis fermee par **✓** vert et la duree (« ✓ 11 s ») ; **aucune** ligne « demarrage du conteneur en cours (N s) » | | |
| 4 | Verifier les compteurs | Le setup commun est numerote `1/1`, le setup du projet `1/2`, `2/2` (un compteur par groupe, jamais 1/3, 2/3, 3/3 melanges) | | |
| 5 | Verifier qu'un paquet declare dans le commun et dans le projet n'apparait que dans **Commun** | Pas de doublon dans « paquets du projet » | | |
| 6 | Verifier l'ordre d'execution | Paquets communs → setup commun → paquets du projet → setup du projet (le setup du projet voit tous les paquets) ; `claude` demarre ensuite | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 57 — Groupe vide, commande affichee, redemarrage « une fois par empreinte »

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #335

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet **sans** paquet ni setup commun (vider Mes parametres › Conteneurs) ; « Ouvrir » | Le groupe Commun s'arrete a « transmission de l'environnement » ; **aucun titre** pour un groupe vide ni ligne pour une phase sans objet | | |
| 2 | Projet sans aucun paquet ni setup | Ni titre « Projet » ni lignes de paquets/setup ; ouverture normale | | |
| 3 | Une commande de setup tres longue (> 60 caracteres) ou avec caracteres de controle (`echo ok; printf '\033[31m'`) | Commande **coupee a 60 caracteres avec une seule ellipse** (« … », jamais « …… » ni ellipse apres une coupe deja nette), sans couleur ni effet de terminal parasite (seuls les ✓/✗ et le gris/jaune du launcher) | | |
| 4 | **docker/podman** : arreter puis rouvrir un projet deja prepare (setup deja joue, fichiers du conteneur gardes a l'arret) | Les setups deja joues pour la meme empreinte ne sont **pas rejoues** (pas de ligne setup) | | |
| 5 | **k8s** : arreter puis rouvrir le meme projet | Pod neuf (marqueurs `setup-<empreinte>` dans le systeme de fichiers du conteneur, hors volume) : paquets perdus et setup **rejoue** (le setup doit etre idempotent) : les lignes setup reapparaissent | | |
| 6 | Modifier le setup **commun** puis rouvrir | Les deux groupes rejoues | | |
| 7 | Modifier seulement le setup **du projet** puis rouvrir | Seul le groupe Projet rejoue (docker/podman) ; sur k8s les deux groupes sont rejoues de toute facon (pod neuf) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 58 — Echec : ✗ rouge, ligne fermee, cause nommee

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #335 #351

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet dont le setup du projet echoue (`false`) ; « Ouvrir » | Le setup en echec marque **✗** rouge **sa propre ligne** (« setup du projet 1/n : false… ✗ <duree> ») et la phase **precedente** reste **✓** (jamais le ✗ sur la phase d'avant) ; message existant « setup en echec : `false` (code 1) … » ; projet conserve arrete | | |
| 2 | Echec d'une action commune (paquet inexistant `paquet-inexistant-351` dans Mes parametres › Conteneurs) | ✗ dans le groupe **Commun** ; le groupe Projet n'est pas demarre ; message « paquets non installes : … » | | |
| 3 | Creation (scenario 51) avec ce meme echec | La boite de creation affiche l'etape « demarrage » en ✗ avec la cause ; « le projet est conserve (arrete) » ; boutons **Fermer** / **Revenir au formulaire** (formulaire intact) | | |
| 4 | Fermer un onglet en cours d'ouverture (annulation) | La ligne ouverte est fermee (✗) avant tout autre texte | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 59 — Conteneur ancien (`cl.boot` 5) encore en marche, mise a niveau

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #335

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Garder un projet ouvert depuis **avant** le deploiement (ancienne definition) ; observer l'affichage a la prochaine ouverture sans redemarrage du conteneur | Phases « paquets… » / « setup i/n » **sans titre de groupe** ; le conteneur continue de fonctionner | | |
| 2 | Arreter puis rouvrir ce projet | Mise a niveau **sans question** ; affichage en groupes Commun / Projet | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 60 — Tests automatises de reference

**Validation** : AUTO — **Issues** : #351 #335

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test ./ui/desktop -run '351\|Transport'` | PASS (create asynchrone empty/template/git, busy, refus synchrones, transport non JSON) | | |
| 2 | `cd ng2 && go test ./core -run '335'` | PASS (un setup en echec marque ✗ sa propre ligne et la phase precedente ✓ — TestProgressEchecDeSetupMarqueLaBonneLigne335 ; coupe a 60 caracteres avec une seule ellipse — TestPhaseDetailCoupeProprement335 ; script version 6 et ordre des phases, titres Commun/Projet, ✓/✗, ANSI limite, ancienne definition) | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Tous les scenarios passent ; aucun projet reel touche ; projets `factice-351-*` supprimes
- [ ] Aucune erreur « Unexpected token » visible, nulle part
- [ ] Textes des maquettes M1 et M2 reproduits fidelement (titres, libelles, ✓/✗)

## Notes QA

