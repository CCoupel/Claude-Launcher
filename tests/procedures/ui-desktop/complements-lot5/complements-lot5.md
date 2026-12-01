# Procedure de Test — Complements LOT-5 : projet disparu (#282), carte Team (#283), stockage et partage (#293, #294), git (#292), securite, jeton neuf (#291/#290)

**Version** : 7.1.0
**Date** : 2026-12-01
**Testeur** : HUMAIN (utilisateur) — rejouee sur QUALIF
**Contrat** : `contracts/user-backends.md` §5 (disparition, P18), §4/§8 (jeton, reprise), I1/I2 (bootstrap, partage), §10 (rattachement)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif`, compte utilisateur (non admin) sur un backend k8s ET un backend docker de test.
- [ ] `kubectl` du cluster de test (droit de supprimer un StatefulSet du namespace de l'utilisateur) et `docker` du dind de test.
- [ ] Un projet avec une **team** (leader + au moins 2 teammates) pour le scenario 2.
- [ ] Pour le scenario 7 : un **jeton neuf** `claude setup-token` regenere par l'utilisateur (`sk-ant-oat01-…`), jamais colle dans le chat ni dans un commentaire.

## Scenarios

### Scenario 1 — Projet disparu : supprimer le StatefulSet (et non le pod), puis Purger (#282)

**Validation** : HUMAIN — **Issues** : #282

**Objectif** : un projet dont l'objet a disparu est dit « disparu » ; Purger n'efface que la trace.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | k8s : `kubectl -n <namespace> delete statefulset <objet du projet>` (**le StatefulSet, pas le pod** : un pod supprime est recree par son StatefulSet). docker/podman : `docker rm -f <conteneur>`. | L'objet disparait du backend. | | |
| 2 | Attendre le prochain sondage, observer l'arbre. | « ⊘ projet disparu » (introuvable sur <backend>, date de derniere observation) ; actions desactivees. | | |
| 3 | Cliquer Purger. | La trace seule est effacee. **Aucune commande n'est envoyee au backend** (journal `kubectl`/`docker` : rien de nouveau) ; le projet quitte l'arbre ; les **fichiers du volume restent** (verifier avec `kubectl exec` dans un autre projet ou `ls` du volume). | | |
| 4 | Recreer un projet du meme nom. | Possible ; retrouve les fichiers du volume (P18). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Carte Team d'un projet d'utilisateur (#283)

**Validation** : HUMAIN — **Issues** : #283

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir un projet d'utilisateur avec une team (leader + 2 teammates actifs), ouvrir la carte Team. | Titre « Team · N … » ; une ligne par membre (marque ●/○, nom, modele · effort, etat). | | |
| 2 | Comparer avec la meme carte chez l'admin (meme type de team). | Meme composant, meme disposition, memes etats (en attente, actif, inactif). | | |
| 3 | Mettre un teammate en attente (question) puis le repondre. | L'etat de la ligne suit, l'alerte « Attention » apparait puis disparait. | | |
| 4 | Fermer le projet. | La carte se vide sans erreur. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Stockage d'un autre uid : bootstrap refuse, remede `run_as` (I1, #293)

**Validation** : HUMAIN — **Issues** : #293

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Preparer un volume/PVC **non vide** dont les fichiers appartiennent a un autre uid (ex. `chown 1000:1000` d'un fichier du volume), declare comme stockage d'un backend sans `run_as`. | — | | |
| 2 | Ouvrir un projet sur ce backend. | **Refus nomme** : « Le stockage contient deja des fichiers appartenant a un autre utilisateur (uid:gid) : le launcher ne change jamais le proprietaire d'un dossier existant non vide. Pour le partager, declare dans le backend `run_as: {uid: …, gid: …}` » ; **aucun `chown -R` n'a eu lieu** (verifier les proprietaires des fichiers). | | |
| 3 | Declarer `run_as {uid, gid}` du proprietaire des fichiers ; rouvrir. | Demarre **sans chown** ; les fichiers existants sont lisibles et inscriptibles ; proprietaires inchanges. | | |
| 4 | Volume vide / a l'uid 2000 (cas normal). | Demarre comme avant (chown unique du premier demarrage, puis idempotent). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Backend sur le stockage de la plateforme : avertissement, jamais un refus (I2, #294)

**Validation** : HUMAIN — **Issues** : #294

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Declarer (Mes parametres › Backends) un backend k8s sur le **namespace et/ou le PVC** d'un backend de l'admin, ou un backend docker sur le **volume** d'un backend de l'admin ; enregistrer. | **Enregistre** avec un avertissement nomme « partage avec la plateforme » (jamais un refus) ; aucune valeur secrete dans le texte. | | |
| 2 | « Tester » ce backend. | Meme avertissement dans le resultat du test ; le test reussit. | | |
| 3 | Backend sans rapport avec la plateforme. | Aucun avertissement. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — git dans la session : pas de bandeau parasite, retrait du helper (#292)

**Validation** : HUMAIN — **Issues** : #292

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir un projet (PAT ou jeton de connexion enregistre, image avec `gh`). | **Aucun** bandeau « configuration git impossible : exit status 2 ». | | |
| 2 | `git config --global --get-regexp credential` dans le projet. | Le helper `gh auth git-credential` pour github.com et gist.github.com ; la valeur du jeton n'est jamais dans le fichier. | | |
| 3 | Ajouter un helper a soi (`git config --global credential.https://example.org.helper store`) puis supprimer le PAT ; fermer/rouvrir. | Les entrees du helper `gh` du launcher sont retirees ; **ton helper (example.org) reste**. | | |
| 4 | Rouvrir deux fois de suite avec un jeton. | Aucun doublon d'entree. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Securite : rattachement, limite affichee, fichiers orphelins (b1, a1, a2)

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Terminal deconnecte par une coupure de backend (voir `backend-injoignable-259`), puis objet remplace par un conteneur d'un **autre proprietaire** (label `cl.user` different) ou dont la date de creation est inconnue. | **Aucun rattachement** : message nomme, ouverture manuelle seulement. | | |
| 2 | Provoquer une limite de consommation atteinte (429 de limite) si possible. | La limite est **affichee** (consommation avec la limite atteinte) et non « indisponible ». N/T si non provocable. | | |
| 3 | Deposer dans le repertoire tmpfs des variables (`/dev/shm`) du pod un fichier `.cl-env.*` orphelin (0600, meme uid) puis redemarrer le launcher. | Au demarrage le fichier orphelin est **supprime** ; les autres fichiers de `/dev/shm` restent. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Jeton claude NEUF saisi par l'utilisateur (#291, #290)

**Validation** : HUMAIN — **Issues** : #291, #290

**Objectif** : rejouer la saisie avec un jeton **regenere** (jamais copie dans le chat).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sur le poste : `claude setup-token` (regenere : revoque l'ancien). | Nouveau jeton `sk-ant-oat01-…`. | | |
| 2 | Coller dans Mes parametres › Launcher › Consommation. | Enregistre ; consommation 5 h / 7 j affichee ; champ vide ensuite. | | |
| 3 | Ouvrir un projet : `printenv CLAUDE_CODE_OAUTH_TOKEN | head -c 12` (debut seulement, jamais note). | Variable presente ; `claude` demarre sans `/login`. | | |
| 4 | Verifier le serveur tmux (`for p in $(pgrep tmux); do tr '\0' ' ' < /proc/$p/cmdline; echo; done | grep -Ei 'token|sk-ant|oauth'`). | Sortie vide. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Projet disparu et Purger : trace seule, aucune commande vers le backend, fichiers conserves
- [ ] Carte Team identique a celle de l'admin
- [ ] Stockage d'un autre uid : refus nomme avec `run_as`, jamais de chown ; avec `run_as` : demarre
- [ ] Partage avec la plateforme : avertissement, jamais un refus
- [ ] git : pas de bandeau parasite ; helper du launcher retire sans toucher aux autres
- [ ] Rattachement fail-closed, limite affichee, fichiers orphelins nettoyes
- [ ] Jeton neuf : saisie, consommation, session, aucune trace dans tmux

## Notes QA

[Espace pour observations]
