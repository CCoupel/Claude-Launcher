# Procedure de Test — Demarrage de pods neufs : gh, changement d'image, annulation de creation (#304, #312, #319)

**Version** : 7.1.1
**Date** : 2026-12-02
**Testeur** : HUMAIN (utilisateur) — rejouee sur QUALIF apres le DEPLOY du LOT-1
**Contrat** : `contracts/user-backends.md` §5 bis (etapes 0, 4, 5, 6 : marqueur `cl-boot`, marqueurs du conteneur, attente annulable, `gh` apres « pret »), §8 (installation de `gh`)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif` (espace utilisateur) ; un backend d'utilisateur **docker ou k8s** declare, avec **depots de la distribution joignables** (les depots Ubuntu etaient indisponibles le 2026-12-01 : sinon utiliser une image debian — le dire dans les notes).
- [ ] Version deployee : 7.1.1.x (verifier dans l'en-tete de l'interface) ; **pods neufs** : aucun projet cree avant ce deploiement n'est utilise ici (leurs conteneurs gardent l'ancien script).
- [ ] Acces : lecture, sur le backend, du conteneur du projet **en root** (`docker exec -u 0 <conteneur> …` ; k8s : `kubectl exec` sans `setpriv`) — le journal de `gh` est lisible par root seul.
- [ ] Nom des projets de test : `cat/neuf1`, `cat/neuf2`, `cat/annule` (a supprimer apres).

## Scenarios

### Scenario 1 — Projet neuf : `gh` installe, aucun bandeau « gh absent »

**Validation** : HUMAIN — **Issues** : #304

**Objectif** : Verifier qu'un projet cree apres la v7.1.1 dispose de `gh` sans intervention, que son installation (en arriere-plan, apres « pret ») se termine sans erreur et que l'interface ne signale pas d'absence.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Creer le projet `cat/neuf1` (source vide, image par defaut). | Creation terminee, projet ouvrable ; aucun message d'outils manquants. | | |
| 2 | Ouvrir le projet ; attendre ~1 minute (installation de `gh` en arriere-plan). | Le terminal s'ouvre sans attendre la fin de l'installation de `gh`. | | |
| 3 | Dans le terminal du projet : `command -v gh`. | Un chemin est affiche (ex. `/usr/bin/gh`). | | |
| 4 | Sur le backend, en root : `cat /var/log/cl-gh-install.log` dans le conteneur. | Journal sans ligne d'erreur (`E:`, `Unable to`, `failed`) ; installation de `gh` terminee. | | |
| 5 | Observer l'interface (carte du projet, bandeaux). | **Pas** de bandeau « gh absent » ni « installation echouee ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Changer l'image d'un projet en marche

**Validation** : HUMAIN — **Issues** : #312

**Objectif** : Verifier que le changement d'image d'un projet ouvert recree le pod sans message d'ecriture impossible dans le stockage.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir `cat/neuf1` (en marche, session tmux ouverte). | Terminal ouvert. | | |
| 2 | Menu contextuel du projet › reglages › changer l'image (une autre image autorisee de ta liste) ; valider. | Confirmation demandee puis operation lancee. | | |
| 3 | Suivre l'operation jusqu'a la fin. | Aucun message du type « impossible d'ecrire », « read-only », « Permission denied » ; le projet est recree (**nouveau pod / nouveau conteneur**, identifiant different). | | |
| 4 | Rouvrir le projet. | Ouverture normale ; fichiers du projet intacts ; aucune erreur de configuration tmux. | | |
| 5 | Verifier l'image effective sur le backend (`docker inspect` / `kubectl get pod -o jsonpath`). | L'image choisie. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Annuler la creation d'un projet pendant l'attente du demarrage

**Validation** : HUMAIN — **Issues** : #319

**Objectif** : Verifier, sur un backend reel, que l'annulation pendant l'attente rend la main en moins de 2 s et ne laisse aucun objet orphelin.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer la creation de `cat/annule` avec une image **non encore tiree** sur le backend (demarrage long : tirage + installation des outils). | Barre / phase « demarrage » affichee. | | |
| 2 | Pendant la phase « demarrage » (avant « pret »), cliquer **Annuler** ; chronometrer. | L'interface rend la main en **moins de 2 s** ; message d'annulation (pas d'erreur technique). | | |
| 3 | Sur le backend : lister les objets du projet (`docker ps -a` / `kubectl get statefulset,pod,pvc`). | **Aucun** objet `…-cat-annule` (ni arrete, ni en cours). | | |
| 4 | Verifier l'arbre des projets et le stockage. | `cat/annule` absent ; aucun dossier cree dans le stockage. | | |
| 5 | Recreer `cat/annule` (sans annuler). | Creation normale jusqu'au bout : le nom n'est pas reste « pris ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Rappel automatique (joue par QA, aucune action utilisateur)

**Validation** : AUTO — **Issues** : #317 #318 #313 #314 #315

**Objectif** : Rappel des controles automatises du lot (`cd ng2 && go test ./core -run '317|318|313|314|315'`).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | #317 : `TestPickBootRefusalAfterLastMarker317`, `TestBootstrapRefusalDocker…317`, `TestBootstrapRefusalK8s…317`. | Ancien refus puis demarrage reussi : aucun refus, conteneur conserve. | | |
| 2 | #318 : `TestReadyMarkerIsPerContainer318`, `TestToolsMissingMarkerIsPerContainer318`, `TestHooksMarkerDirIsContainerScoped318`. | Marqueurs et hooks propres au conteneur. | | |
| 3 | #313 / #314 : `TestBootstrap…313`, `TestBootstrapSlowFind…314`. | Aucun `chown -R` sur un stockage d'un autre uid ; controle borne, `ready` pose dans le delai. | | |
| 4 | #315 / #319 : `TestSweepEnvFiles…315`, `TestWaitUserReady…319`, `TestCreateCancelledDuringWait…319`. | Seuil d'age de 2 min ; annulation < 2 s sans orphelin. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scenarios 1 a 3 : PASS sur un backend reel (pods neufs de la 7.1.1)
- [ ] Aucun secret (jeton, kubeconfig) affiche dans les messages ou les journaux consultes
- [ ] Aucune regression : ouverture d'un projet existant d'avant la 7.1.1 (conteneur sans label `cl.boot=2`) toujours possible

## Notes QA

Si les depots de la distribution sont injoignables : noter l'image utilisee ; la validation de #304 / #312 peut etre reportee (decision au GATE LOT).
