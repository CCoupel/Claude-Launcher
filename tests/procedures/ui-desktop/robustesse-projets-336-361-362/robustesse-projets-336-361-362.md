# Procedure de Test — LOT-6.3 : robustesse des projets fermes et de la suppression (#336, #361, #362)

**Version** : 7.1.1 (QUALIF a renseigner au deploiement)
**Date** : 2026-12-06
**Testeur** : `qa` dans Chrome (scenarios `QA Chrome : oui`), puis HUMAIN (utilisateur)

Contrats : `contracts/user-backends.md` §6 (« Filtrage », « Taille », cause relue datee), `contracts/project-delete.md`
§2.5 (dossier vide garde, profondeur 2) et §2.6 bis (arbres et caches apres suppression). Plan : `.claude/workflow/plan-lot-6.md` (LOT-6.3).

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/`, connexion GitHub faite.
- [ ] Projets **factices uniquement** (`factice-363-*`), jetables ; un backend **k8s**, un backend **docker/podman** ; un compte utilisateur et un compte admin.
- [ ] Pour #336 : un projet dont le setup du projet (env.yaml) echoue, avec une commande contenant des caracteres parasites : `printf 'ok\302\205\342\200\256x\n'; false` (C1 U+0085 et bidi U+202E).

## Scenarios

### Scenario 61 — #336 : cause d'arret sans caractere parasite

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #336

**Objectif** : la cause d'un arret est filtree (C0, C1, bidi, balises) avant d'etre affichee ou rangee.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir le projet dont le setup echoue avec la commande du prerequis | Ouverture refusee, projet conserve arrete ; cause « setup en echec : … » affichee (pastille et detail) | | |
| 2 | Lire la cause affichee | Aucun caractere de controle ni inversion du sens du texte (le texte apres la commande reste dans l'ordre normal) ; aucune balise | | |
| 3 | Fermer / rouvrir la page, relancer le launcher si possible | La cause relue est identique, toujours sans caractere parasite | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 62 — #336 : cause d'un conteneur docker deja sorti, datee

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #336

**Objectif** : sur docker/podman, un conteneur arrete sans cause rangee affiche la cause relue au journal avec la date de **sa sortie**.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice docker/podman dont le demarrage a echoue ; le conteneur est sorti (verifier `docker inspect -f '{{.State.FinishedAt}}'`) ; retirer la cause rangee (supprimer `state.json` du projet) | — | | |
| 2 | Relancer le launcher (ou rafraichir) et lire la cause du projet arrete | Cause relue au journal du conteneur ; la date affichee est celle de **sortie du conteneur** (FinishedAt), pas celle de la lecture | | |
| 3 | Conteneur sans date de sortie lisible | La cause est affichee **sans date** | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 63 — #336 : une cause n'est jamais perdue pour une question de taille

**Validation** : AUTO — **Issues** : #336

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test ./core -run '336' -count=1` | PASS : filtre C1/bidi par champ, reduction d'un etat > 4 Kio dans l'ordre (cause a 120 caracteres, puis equipe videe), cause relue datee (`TestStoppedFailDateeParFinishedAt336`, `TestReductionDabordLaCausePuisLEquipe336`, `TestEtatRefuseC1EtBidiDansChaqueChamp336`, `TestStoppedFailSansDateSiSortieAbsente336`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 64 — #361 : suppression k8s, dossier vide conserve dit clairement

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #361

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet k8s factice arrete ; page Execution › zone « Supprimer le projet » › dossier **coche**, confirmer, Supprimer | Succes ; l'etape « dossier » dit **« dossier vide, conserve »** (point de montage du PVC) ; StatefulSet supprime ; PVC garde | | |
| 2 | Verifier avec `ls -A` du dossier du projet (stockage) | Absent ou vide, jamais « Device or resource busy » | | |
| 3 | Un chemin de dossier qui n'est pas a la profondeur `<racine>/<categorie>/<nom>` (ex. la categorie entiere) | Jamais supprime : refus nomme (verification par les tests, scenario 70) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 65 — #361 : la zone « Supprimer » garde son etat deplie

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #361

**Objectif** : l'ecran qui se rafraichit ne replie pas la zone et ne vide pas les cases.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Reglages du projet › Execution, deplier « Supprimer le projet », cocher « Je confirme… » et la case dossier | Zone depliee, cases cochees | | |
| 2 | Attendre un rafraichissement de l'arbre (changement d'etat du projet, ~5-10 s) ou changer de page du rail puis revenir | La zone **reste depliee**, cases conservees ; aucun repli tout seul | | |
| 3 | Rouvrir les reglages (fermer puis rouvrir l'onglet projet) | Etat reinitialise (zone repliee) : c'est normal | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 66 — #361 : le panneau Etat est vide quand le projet disparait

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #361

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice selectionne, panneau Etat (cartes) affiche | Cartes du projet visibles | | |
| 2 | Supprimer le projet (scenario 64 ou 67) | A la disparition du projet, les cartes **disparaissent** : aucune carte d'un projet supprime ni etat perime | | |
| 3 | Changer l'etat (arreter / demarrer) d'un projet selectionne | Les cartes suivent (relues) sans rechargement de page | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 67 — #362 : aucun projet fantome apres suppression et « Rafraichir »

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #362

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Utilisateur : supprimer `factice-363-a` (dossier coche) | Le projet quitte l'arbre utilisateur | | |
| 2 | Admin : ouvrir l'arbre admin (scan des racines) | `factice-363-a` n'y figure pas non plus | | |
| 3 | « ⟳ Rafraichir » (plusieurs fois), puis recharger la page | Le projet ne reapparait pas | | |
| 4 | Meme verification apres suppression **par l'admin** d'un projet de son espace | Idem dans les deux arbres | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 68 — #362 : aucun projet fantome apres relance du launcher

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #362

**Objectif** : le cache `desktop-tree.json` est reecrit sans le projet ; un cache perime ne fait jamais foi contre le scan.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Supprimer un projet factice ; relancer le launcher (hub QUALIF) | Au redemarrage le projet n'apparait ni dans l'arbre admin ni dans l'arbre utilisateur | | |
| 2 | Si possible : remettre a la main le projet dans `desktop-tree.json` (copie d'avant suppression) puis relancer | Le premier scan corrige le cache et l'arbre : le projet n'est pas affiche | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 69 — #362 : dossier vide garde non liste, recreation du meme nom

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #362 #361

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Apres la suppression k8s du scenario 64 (dossier vide conserve), ouvrir l'arbre admin | Le dossier vide n'est **pas** liste comme projet (ni fichier ni `.claude-launcher/`) | | |
| 2 | Recreer un projet du meme nom (meme categorie) | Creation reussie ; le dossier vide est reutilise (regle « orphelin ») | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 70 — Tests automatises de reference

**Validation** : AUTO — **Issues** : #336 #361 #362

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test ./core -run '336\|361' -count=1` | PASS (cause, taille, profondeur 2 de `GuardDeleteDir`, dossier vide dit) | | |
| 2 | `cd ng2 && go test ./ui/desktop -run '362\|361\|Delete344' -count=1` | PASS (arbre et cache apres suppression, cache perime corrige par le scan, redemarrage sans fantome, dossier vide non liste, zone Supprimer et panneau Etat) | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Aucun projet reel touche ; projets `factice-363-*` supprimes en fin de procedure
- [ ] Aucune cause d'arret avec caractere parasite ; aucun projet fantome ; la zone Supprimer ne se replie pas seule

## Notes QA

