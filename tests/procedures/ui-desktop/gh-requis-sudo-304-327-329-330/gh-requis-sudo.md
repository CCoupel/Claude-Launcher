# Procedure de Test — gh requis, sudo dans le conteneur, mise a niveau des conteneurs anterieurs (#304, #330, #327, #329, #333, #334)

**Version** : 7.1.1
**Date** : 2026-12-02
**Testeur** : HUMAIN (utilisateur) — rejouee sur QUALIF apres le DEPLOY du LOT-2
**Contrat** : `contracts/user-backends.md` §5 bis (etapes 4 a 7 : `gh` et `sudo` outils requis, `gh:norepo`, journal `/var/log/cl-install.log`), §8 (« Conteneur a definition anterieure », « Risque accepte : sudo »)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/` (espace utilisateur), connexion GitHub deja faite.
- [ ] Deux backends d'utilisateur : un **k8s** et un **docker** (ou podman), depots de la distribution joignables.
- [ ] Projets **factices uniquement** (jamais un vrai projet). Projets **NEUFS** pour les scenarios 1 a 4 (les projets crees avant ce lot tournent avec l'ancien demarrage : ils servent au scenario 5).
- [ ] Un depot GitHub de test a toi, sans importance (scenario 1), et une image dont les depots n'ont pas `gh` autorisee dans ta liste d'images (scenario 2).

## Scenarios

### Scenario 1 — Projet neuf : `gh` present des le premier terminal, `git push` sans mot de passe

**Validation** : HUMAIN — **Issues** : #304

**Objectif** : `gh` est installe par le demarrage, avant « pret » : le premier terminal l'a, sans attente ni bandeau.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Creer le projet `cat/gh1` sur le backend **k8s** (image par defaut), l'ouvrir. | Ouverture jusqu'au terminal ; la phase « installation de gh… » peut s'afficher pendant l'attente ; aucun bandeau « gh absent ». | | |
| 2 | Dans le premier terminal : `gh --version`. | Une version est affichee. | | |
| 3 | Cloner ton depot de test, modifier un fichier, `git push`. | Le push aboutit **sans** demande de mot de passe. | | |
| 4 | Lire le journal du demarrage : `cat /var/log/cl-install.log`. | Lisible par ton uid (pas de « Permission denied »), sans ligne d'erreur. | | |
| 5 | Repeter les etapes 1 a 3 sur le backend **docker** (`cat/gh2`). | Memes resultats. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Image dont les depots n'ont pas `gh` : refus nomme

**Validation** : HUMAIN — **Issues** : #304

**Objectif** : un refus lisible, avec le remede, et le projet conserve arrete.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Creer `cat/norepo` avec l'image sans `gh` dans ses depots. | Echec de l'ouverture avec le message « gh n'est pas disponible dans les depots de l'image … Choisis une image dont les depots proposent gh … ; le projet est conserve arrete ». | | |
| 2 | Observer l'arbre des projets. | `cat/norepo` est present, **arrete** (non supprime). | | |
| 3 | Changer l'image du projet pour l'image par defaut, rouvrir. | Ouverture normale avec `gh`. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — `sudo` sans mot de passe dans un conteneur NEUF (pod k8s puis conteneur docker)

**Validation** : HUMAIN — **Issues** : #330

**Objectif** : l'uid du traitement a `sudo` sans mot de passe, sans etre root par defaut. Risque accepte le 2026-12-02 (contrat §8, ADR 0001).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Dans le terminal de `cat/gh1` (pod k8s neuf) : `id -u`. | L'uid du traitement (2000 par defaut), **pas** 0. | | |
| 2 | `sudo -n true ; echo $?`. | `0` (aucun mot de passe demande). | | |
| 3 | `sudo -n id -u`. | `0`. | | |
| 4 | `sudo apt-get install -y cowsay` (ou `sudo apk add cowsay` sous Alpine), puis `command -v cowsay`. | L'installation reussit ; le chemin est affiche. | | |
| 5 | `grep NoNewPrivs /proc/self/status`. | `NoNewPrivs: 0`. | | |
| 6 | Repeter 1 a 5 dans le terminal de `cat/gh2` (conteneur docker neuf). | Memes resultats. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Mise a niveau d'un projet cree par une version anterieure du demarrage

**Validation** : HUMAIN — **Issues** : #330 (flux de #327)

**Objectif** : un projet existant (ancien demarrage : ni `gh` ni `sudo`) est mis a niveau a l'ouverture, avec question si une session existe. Utiliser un projet factice cree avant ce deploiement (ex. `qualif-factice-1` sur docker, `qualif-factice-2` sur k8s).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet **sans session**, ferme : l'ouvrir. | Ligne « conteneur cree par une version anterieure du demarrage : mise a niveau », **sans question** ; ouverture ensuite ; `command -v gh` et `sudo -n true` reussissent. | | |
| 2 | Fichiers du projet. | Intacts (meme volume). | | |
| 3 | Autre projet ancien **avec une session ouverte** : l'ouvrir depuis un autre terminal et repondre `n` a la question « Le mettre a niveau maintenant ? La session en cours sera fermee. [o/N] ». | Ouverture sans rien changer ; bandeau « gh absent : Ferme puis Ouvre le projet pour terminer son demarrage » ; la session n'est pas fermee. | | |
| 4 | Rouvrir le meme projet et repondre `o`. | Mise a niveau ; la session precedente est fermee ; nouvel etat avec `gh` et `sudo`. | | |
| 5 | Ouvrir de nouveau le projet mis a niveau. | Aucune question ni mise a niveau (definition a jour). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — sudo et PAM : l'uid a une ligne /etc/shadow (image par defaut ubuntu:26.10)

**Validation** : HUMAIN — **Issues** : #333

**Objectif** : sans ligne shadow, PAM refuse `sudo` (« Account validation failure ») meme avec un sudoers correct ; le demarrage la pose.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Creer `cat/shadow1` (image par defaut), l'ouvrir ; `sudo -n true ; echo $?` ; `sudo -n id -u`. | Ouverture sans refus « sudo inutilisable » ; `0` ; `0`. Aucun « Account validation failure ». | | |
| 2 | Rouvrir `toto/test2` (arrete, conserve apres l'echec). `sudo -n true ; echo $?`. | Ouverture reussie ; `0`. | | |
| 3 | (si un refus sudo peut etre provoque) lire le message de refus. | Il contient la sortie reelle de `sudo -n true` ; projet conserve arrete. Sinon N/T + motif. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Une confirmation fermee ne vole plus les touches de la fenetre de configuration

**Validation** : HUMAIN — **Issues** : #334

**Objectif** : le gestionnaire de touches d'une confirmation O/N ne reste pas actif sur les boites suivantes.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir une confirmation O/N (Suppr sur un projet factice, ou « Relancer le launcher »), la fermer (Annuler / Echap). | Confirmation fermee. | | |
| 2 | Ouvrir la config (touche `,` ou env.yaml), presser `n` (puis `o`, `y` dans un champ). | La fenetre reste ouverte ; la lettre est saisie. | | |
| 3 | Controle : dans une confirmation, `O` ou `Y` puis (autre confirmation) `N`. | `O`/`Y` confirment, `N` ferme. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Rappel automatique (joue par QA, aucune action utilisateur)

**Validation** : AUTO — **Issues** : #304 #327 #329 #330 #333

**Objectif** : controles automatises du lot (`cd ng2 && go test ./core -run '304|327|329|330'`).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | #304 : `TestBootstrap…304`, `TestWaitReadyGh…304`. | gh installe avant « pret », `gh:norepo`, journal 0644 borne, aucun arriere-plan ni `gh-install-tried`. | | |
| 2 | #330 : `Test…330`. | `allowPrivilegeEscalation: true`, plus de `no-new-privileges`, `setpriv` sans `--no-new-privs`, passwd/group, sudoers `0440` + `visudo -cf`, admin inchange. | | |
| 3 | #327 : `Test…327`. | Version 3, marqueurs lus selon le label, patch k8s, recreation docker, question `[o/N]`. | | |
| 4 | #333 : `Test…333`. | Ligne shadow de l'uid posee (creation, uid existant, inchangee si presente, absente = rien), droits 0640, faux sudo refusant comme PAM. | | |
| 5 | #329 : `Test…329`. | Avertissement `setup`/`on_start` sans `sudo`, texte du bandeau `packages`. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scenarios 1 a 4 : PASS sur un backend reel
- [ ] Aucun secret (jeton, kubeconfig) affiche dans un message ou un journal consulte
- [ ] Aucune regression : ouverture d'un projet deja a jour, creation et annulation (LOT-1)

## Notes QA

Si `sudo` echoue avec « unable to send audit message » : noter l'image ; l'ajout de la capacite AUDIT_WRITE est une decision nouvelle, jamais automatique (contrat §8).
