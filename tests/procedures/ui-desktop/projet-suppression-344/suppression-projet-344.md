# Procedure de Test — LOT-5B : suppression d'un projet (#344)

**Version** : 7.1.1 (QUALIF a renseigner au deploiement)
**Date** : 2026-12-05
**Testeur** : `qa` dans Chrome (scenarios `QA Chrome : oui`), puis HUMAIN (utilisateur)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/`, connexion GitHub faite.
- [ ] Projets **factices uniquement**, jetables : un depot git **propre** (tout commite, remote configure, a jour), un depot **sale** (fichier modifie, fichier non suivi, commit non pousse), un dossier **sans .git**. Un compte admin et un compte utilisateur.
- [ ] Jamais de projet reel. Contrat : `contracts/project-delete.md` §2 ; handoff `_work/handoff/dev-backend-344.md`.

## Scenarios

### Scenario 36 — Zone repliee, depliage, lecture, « Verifier a nouveau »

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344

**Objectif** : la zone est repliee par defaut, se deplie en lancant la verification et peut etre rejouee.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Reglages du projet propre › page **Execution**, bas de page (et non Environnement : la page Environnement ne porte plus la zone) | Zone « 🗑 Supprimer le projet » **repliee**, bouton « Deplier ▾ » (`#pjf-del-toggle`), une phrase d'explication | | |
| 2 | Deplier | (projet ferme en conteneur : message « Lecture des fichiers du projet… ») puis resultat de verification | | |
| 3 | Cliquer « ↻ Verifier a nouveau » (`#pjf-del-recheck`) | Nouvelle lecture ; la mention « dernier etat connu, sans reseau » reste affichee | | |
| 4 | Replier (« Replier ▴ ») | Zone repliee, rien n'est supprime | | |
| 5 | Verifier qu'aucune entree « Supprimer » n'existe dans le menu contextuel | Aucune | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 37 — Projet propre : listes Supprime / Conserve, confirmation simple

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344

**Objectif** : un depot propre affiche « ✓ Tout est commite et pousse » et ne demande que la case de confirmation.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Deplier sur le depot propre | Encadre « ✓ Tout est commite et pousse » + mention « dernier fetch : <date ou jamais> » ; **pas** de case « malgre ce qui n'est pas pousse » | | |
| 2 | Lire `#pjf-del-lists` | « Supprime » : objet d'execution, entrees du launcher ; « Conserve » : dossier du projet (« reutilise si tu recrees un projet du meme nom »), stockage/PVC, `.claude`, coffre et jetons | | |
| 3 | Etat du bouton « Supprimer le projet » (`#pjf-del-go`) | **Desactive** tant que « Je confirme la suppression… » n'est pas cochee | | |
| 4 | Verifier la case « Supprimer aussi le dossier du projet » (`#pjf-del-storage`) | **Non cochee par defaut** | | |
| 5 | Cocher cette case | Le dossier passe de « Conserve » a « Supprime » dans les listes ; **aucun champ nom** (projet propre) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 38 — Projet sale ou non verifiable : validations renforcees

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344

**Objectif** : ce qui n'est pas pousse, ou impossible a verifier, exige un accord explicite ; le dossier exige en plus le nom.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Deplier sur le depot **sale** | « ⚠ Tout n'est pas pousse » : fichiers modifies/non suivis (20 noms au plus), branche(s) en avance, sans suivi distant, stash, « aucun remote » selon le cas | | |
| 2 | Cocher « Je confirme… » seulement | « Supprimer » reste desactive | | |
| 3 | Cocher aussi « Je supprime malgre ce qui n'est pas pousse » (`#pjf-del-accept`) | « Supprimer » active (dossier non coche) | | |
| 4 | Cocher « Supprimer aussi le dossier » | Champ « Tape le nom du projet » (`#pjf-del-name`) apparait ; bouton **desactive** | | |
| 5 | Saisir un nom faux, puis le nom exact | Desactive avec le faux nom, active avec le nom exact (sensible a la casse) | | |
| 6 | Deplier sur le dossier **sans .git** | « Vérification impossible » + raison « pas un depot git » ; case « Je supprime sans verification » exigee | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 39 — Session ouverte : refus

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344

**Objectif** : un projet ouvert ne peut pas etre supprime, et rien n'est ferme d'office.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir le projet factice (onglet attache), ouvrir ses reglages › Execution, deplier la zone | Message « Ferme le projet avant de le supprimer. » ; **pas** d'encadre git ; « Supprimer » desactive | | |
| 2 | Verifier le projet apres | Toujours ouvert, session intacte | | |
| 3 | Fermer le projet, « ↻ Verifier a nouveau » | Verification git affichee, suppression possible | | |
| 4 | Projet **arrete** : deplier la zone (lecture en mode fichiers), puis observer la pastille du projet, l'etat dans les reglages et « ↻ Verifier a nouveau » plusieurs fois | Le projet n'est **jamais** presente « running » / en marche apres la lecture (le mode fichiers n'est pas un etat running) ; la zone se met a jour **toute seule** apres la lecture (pastille « arrete »), **sans** devoir cliquer « Verifier a nouveau » ; jamais « Ferme le projet avant de le supprimer. » pour un projet arrete ; la suppression reste possible | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 40 — Suppression reussie sans dossier, puis avec dossier

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344

**Objectif** : `ok:true` ferme l'onglet et le projet disparait ; le dossier n'est supprime que sur option.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet propre, dossier **non coche**, confirmer, « Supprimer le projet » | « ◐ Suppression en cours… » puis bandeau « ✓ Projet supprime : <nom> » ; l'onglet projet se ferme ; le projet disparait de l'arbre | | |
| 2 | Verifier le stockage (terminal d'un autre projet) | Le dossier du projet **existe encore** | | |
| 3 | Recreer un projet du meme nom | Il reutilise le dossier existant | | |
| 4 | Le supprimer a nouveau, dossier **coche**, confirmer | Projet supprime ; docker/podman : le dossier (non monte) a **disparu** du stockage ; k8s : dossier **absent ou vide** (voir ét. 5) ; les autres projets et la racine sont intacts | | |
| 5 | **Projet k8s** factice (pas de projet reel) : projet **arrete**, zone depliee (page Execution), dossier **coche**, confirmer, « Supprimer le projet » | Suppression complete : etapes verification, dossier, objet, entrees faites ; **plus de StatefulSet** (`kubectl get sts` n'en liste plus) ni de pod ; dossier **absent ou VIDE** (sur k8s le dossier est un point de montage, subPath du PVC : son contenu est vide, un dossier vide peut persister, PVC conserve) — verifier `ls -A` du dossier : rien ; **aucun** message « le dossier n'a pas ete supprime ; l'objet est garde » | | |
| 6 | Apres la suppression k8s, observer l'arbre | Le projet n'apparait plus, jamais en « running » pendant ni apres l'operation | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 41 — Jeton a usage unique et etat modifie

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344

**Objectif** : l'etat change apres l'affichage ou un jeton rejoue donne un refus clair ; il faut verifier a nouveau.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Deplier la zone sur un depot propre, cocher la confirmation (ne pas supprimer) | Pret a supprimer | | |
| 2 | Hors interface, creer un fichier non suivi dans le projet | — | | |
| 3 | Cliquer « Supprimer le projet » | Refus (`#pjf-del-err`) « l'etat du projet a change : verifie a nouveau » ; **rien n'est supprime** ; « Supprimer » desactive tant qu'on ne re-verifie pas | | |
| 4 | « ↻ Verifier a nouveau » | Le projet apparait maintenant comme sale ; nouvelles validations exigees | | |
| 5 | Rejouer un meme clic apres un refus de jeton | Refus « verifie a nouveau le projet » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 42 — Parite admin / utilisateur

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #344 #343

**Objectif** : une seule suppression, identique pour tous les roles ; chacun ne voit que ses projets.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Admin : deplier la zone sur un projet factice ; noter textes, cases, boutons | — | | |
| 2 | Utilisateur : meme zone sur un projet de son espace | Memes textes, cases, validations, listes ; aucun element propre a un role | | |
| 3 | Utilisateur : tenter d'acceder au projet d'un autre (liste, chemin) | Non visible / « projet introuvable » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 43 — Garde du dossier, git durci, audit (automatise)

**Validation** : AUTO — **Issues** : #344

**Objectif** : securite verifiable par script (contrat §4).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test ./core -run '344'` | PASS (garde du dossier, git durci/fsmonitor, jeton, canaris sans volume/pvc/sudo) | | |
| 2 | `cd ng2 && go test ./ui/desktop -run '344'` | PASS (methodes admin et utilisateur, parite, audit `project.delete` sans contenu, garde frontend `pj_delete344`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 44 — Lisibilite des messages de la zone (jugement)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #344

**Objectif** : l'utilisateur comprend ce qui sera supprime et conserve avant de confirmer.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Relire la zone (propre, sale, impossible) | Textes clairs, sans ambiguite sur le dossier conserve ; la mention « dernier etat connu du remote, un push fait ailleurs n'est pas vu » est comprehensible | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Aucun projet reel touche ; tous les projets de test sont factices
- [ ] Aucun volume/PVC supprime

## Notes QA

