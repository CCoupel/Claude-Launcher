# Procedure de Test — LOT-4D : environnement relu des projets fermes (#358) et `gh` dans les projets neufs (#359)

**Version** : 7.1.1 (QUALIF a renseigner au deploiement)
**Date** : 2026-12-05
**Testeur** : HUMAIN (utilisateur) ; `qa` dans Chrome pour le scenario QA-CHROME

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/`, connexion GitHub deja faite.
- [ ] Projets **factices uniquement**, un backend **k8s** et un **docker/podman**.
- [ ] Moyen de modifier un fichier hors interface (terminal d'un autre projet, `kubectl exec`, `docker exec`).

## Scenarios

### Scenario 25 — #358 : projet ferme, env.yaml modifie a la main, les reglages relisent la modification

**Validation** : HUMAIN — **Issues** : #358

**Objectif** : une modification faite hors interface sur un projet ferme est relue a chaque ouverture des reglages, y compris apres un changement d'onglet.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **ferme**. Hors interface (terminal d'un autre projet, `kubectl exec` ou `docker exec` sur le stockage du projet), ajouter `vim` aux `packages` de `.claude-launcher/env.yaml` | — | | |
| 2 | Ouvrir les reglages du projet › Environnement | `vim` est present dans « Paquets » (modification relue, pas la version precedente) | | |
| 3 | Changer d'onglet du rail (ex. « Fichiers »), puis revenir sur l'onglet « projet » | `vim` toujours present ; pas de valeur ancienne reaffichee | | |
| 4 | Modifier a nouveau le fichier a la main (ajouter `tree`), rouvrir les reglages | `tree` apparait aussi | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 26 — #358 : l'environnement relu s'applique au lancement, l'apercu de saisie n'est pas affecte

**Validation** : HUMAIN — **Issues** : #358

**Objectif** : l'environnement relu est celui qui s'applique, et ce qui est en cours de saisie n'est pas ecrase.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Dans les reglages (projet ferme), saisir un paquet sans enregistrer et observer l'apercu fusionne | L'apercu montre la saisie en cours ; la relecture n'ecrase pas la saisie | | |
| 2 | Ouvrir / lancer le projet (apres la modification a la main du scenario 25) | Approbation redemandee pour l'ajout fait a la main, puis demarrage ; `vim --version` et `tree --version` repondent dans le terminal | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 27 — #358 : projet ferme, cycle « ◐ lecture… » visible a chaque ouverture des reglages, retour « arrêté »

**Validation** : QA-CHROME — **Issues** : #358

**Objectif** : chaque ouverture des reglages d'un projet ferme demarre puis referme le conteneur, visible sur la ligne du projet.

**URL** : `{QUALIF_URL}/`
**Prerequis** : session connectee ; projet factice ferme ; aucune saisie secrete ni modification de donnee.

| Etape | Action (Chrome) | Assertion observable |
|-------|-----------------|---------------------|
| 1 | projet factice **ferme** ; ouvrir ses reglages › Environnement | La ligne du projet affiche « ◐ lecture… » pendant l'action |
| 2 | Attendre la fin de la lecture | La ligne revient à « arrêté » ; les champs sont editables |
| 3 | Changer d'onglet du rail puis revenir sur « projet » | La ligne affiche de nouveau « ◐ lecture… » puis revient à « arrêté » |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 28 — #359 : `gh` present dans un projet neuf (k8s puis docker/podman)

**Validation** : HUMAIN — **Issues** : #359

**Objectif** : `gh` est installe a la creation d'un projet neuf, sur les deux backends.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **neuf** sur le backend **k8s** ; ouvrir ; terminal : `gh --version` | La version de `gh` s'affiche | | |
| 2 | Meme chose sur le backend **docker/podman** (autre projet factice neuf) | Memes resultats : `gh --version` repond | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 29 — #359 : tmux, git, curl et sudo inchanges

**Validation** : HUMAIN — **Issues** : #359

**Objectif** : l'ajout de `gh` ne change pas le comportement des autres outils.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Dans un projet neuf : `tmux -V`, `git --version`, `curl --version`, `sudo -n true && echo ok` | Les quatre repondent ; `ok` pour sudo ; meme comportement qu'avant (ouverture, delais, aucune ligne d'erreur nouvelle) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 30 — #359 : `gh` introuvable dans les depots = refus nomme sans bloquer les autres outils

**Validation** : HUMAIN — **Issues** : #359

**Objectif** : sur une image ancienne (Alpine ou Debian ancienne) sans `gh` dans les depots, le refus est nomme et n'empeche pas les autres outils. **N/T** + motif si aucune image de ce type n'est disponible.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice neuf sur une image ancienne sans `gh` dans ses depots ; ouvrir | Refus nomme « gh introuvable dans les depots », renvoi vers le journal ; projet conserve arrete | | |
| 2 | Retirer l'image fautive ou ajouter `gh` a la main selon le cas, rouvrir | tmux, git, curl et sudo n'etaient pas bloques ; ouverture reussie une fois `gh` disponible | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] #358 : une modification a la main d'un projet ferme est relue, apres onglet aussi, et s'applique au lancement (scenarios 25-27).
- [ ] #359 : `gh` present, autres outils inchanges, refus nomme sans blocage (scenarios 28-30).

## Notes QA

[Espace pour observations]
