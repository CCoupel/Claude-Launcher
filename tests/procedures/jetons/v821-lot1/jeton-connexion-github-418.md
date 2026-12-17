# Procedure de Test — Jeton GitHub de la connexion en PROD (#418)

**Version** : 8.2.1
**Date** : 2026-12-17
**Testeur** : utilisateur (action cluster)

## Prerequis

- [ ] Environnement : PROD (`claude-prod`), acces `helm` et `kubectl`
- [ ] Donnees : identite `github-<id>` de l'utilisateur, connectee par la connexion GitHub
- [ ] Acces : droits `helm upgrade` sur `claude-prod` ; App GitHub : permissions contents / issues / pull requests / metadata, organisation en lecture ; noter le reglage « Expire user authorization tokens »

## Scenarios

### Scenario 1 — Activation de `auth.passAccessToken` et jeton recupere

**Execution** : HUMAIN — **Motif** : action PROD / cluster (aucun agent n'y a droit) — **QA Chrome** : non — **Issues** : #418

**Objectif** : verifier que la plateforme transmet le jeton de la connexion et que le launcher le recupere.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Poser `auth.passAccessToken: true` dans `PRIVATE/PROD2/values-local.yaml`, puis `helm upgrade` de `claude-prod` | Upgrade reussi, pods relances | | |
| 2 | `helm get values claude-prod` | La cle `auth.passAccessToken: true` apparait | | |
| 3 | `kubectl exec` dans le pod launcher : `env \| grep CL_AUTH_PASS_ACCESS_TOKEN` | `CL_AUTH_PASS_ACCESS_TOKEN=1` | | |
| 4 | Se reconnecter dans le navigateur, ouvrir Reglages › GitHub, choisir le mode « jeton de la connexion » | Mode accepte (plus de refus « non transmis par la plateforme ») ; jeton present, date de reception affichee | | |
| 5 | Ouvrir un projet et lancer `gh auth status` dans son terminal | `gh` authentifie, aucune note « jeton de la connexion absent » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Message et expiration justes

**Execution** : HUMAIN — **Motif** : action PROD / cluster et compte reel GitHub — **QA Chrome** : non — **Issues** : #418

**Objectif** : verifier que « expire » n'est affiche que sur preuve, et que les libelles sont corrects.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Laisser la session ouverte plus de 8 h (ou noter l'heure de reception), jeton toujours valide | Aucun bandeau « jeton de la connexion expire » ; le jeton fonctionne (`gh api user`) | | |
| 2 | Revoquer le jeton cote GitHub (Settings › Applications › revoquer), puis recharger la page et ouvrir un projet | Message d'expiration ou de rejet affiche (preuve : 401 de `GET /user`) | | |
| 3 | (Option) repasser `auth.passAccessToken: false` + `helm upgrade`, ouvrir Reglages › GitHub | Libelle « non transmis par la plateforme » (jamais « absent ») | | |
| 4 | Reposer `auth.passAccessToken: true` + `helm upgrade` | Etat de l'etape 4 du scenario 1 retabli | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Une identite `github-<id>` obtient son jeton une fois la cle posee
- [ ] Aucune expiration affichee sans preuve
- [ ] Libelles « non transmis par la plateforme » / « absent » distincts et justes
- [ ] Aucun jeton visible dans les journaux ni dans l'interface

## Notes QA

(espace pour observations)
