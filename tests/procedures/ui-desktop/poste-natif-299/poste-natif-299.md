# Procedure de Test — Launcher natif sur la pile commune : identité du poste, hub, fenêtre, exe Windows (#299)

**Version** : 8.0.x — **Testeur** : QA

## Prerequis

- [ ] Environnement : un poste Linux avec hub tmux, un poste Windows avec l'exe (fenêtre native), le serveur QUALIF pour la forme SaaS
- [ ] Donnees : une racine de base vide, une racine nommée `github-<id>`, un projet par identité
- [ ] Acces : navigateur Chrome (rubrique Launcher du serveur web), terminal du hub

## Scenarios

### Scenario 1 — Identité du poste : modes A et B, refus (automatisé)

**Validation** : AUTO — **Issues** : #299

Tests : `cd ng2 && go test ./core -run 'Station|Sceau14|Deplacement14' && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS, identité déduite du dossier (mode A) ou déclarée (mode B), valeur invalide refusée avec sa source | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — Mode A au poste : l'identité se déduit, les projets sont ceux de l'identité

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #299

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Démarrer le hub avec `CL_ROOT_BASE` = dossier nommé `github-<id>`, sans `IDENTITY` | Le hub démarre ; l'arbre montre les projets de ce dossier | | |
| 2 | Démarrer sans racine de base | Identité `local-<utilisateur>` ; l'arbre montre les projets du dossier personnel | | |
| 3 | Sur Windows, lancer l'exe (fenêtre native) | Même arbre et mêmes cartes que le hub, aucune différence de comportement | | |
| 4 | Ouvrir un projet, le fermer, le déplacer, le renommer | Même comportement qu'avant v8 pour l'utilisateur ; approbation conservée après déplacement | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 3 — Mode B : identité déclarée, refus de démarrer sur une valeur invalide

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #299

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Démarrer avec `--identity local-admin` et une racine de base | Racine d'identité = `<racine de base>/local-admin` ; l'option l'emporte sur `CL_IDENTITY` et `IDENTITY` | | |
| 2 | Démarrer avec `CL_IDENTITY=Alice` (casse invalide) | Le hub refuse de démarrer ; le message nomme la valeur ET la source (`CL_IDENTITY`) | | |
| 3 | Déclarer une identité sans racine de base | Refus nommé demandant `CL_ROOT_BASE` | | |
| 4 | Poser une racine de projets hors de la racine d'identité dans `config.conf` | Refus au démarrage, la racine fautive est nommée | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 4 — Rubrique Launcher : champ IDENTITY

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #299

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir Réglages › Launcher dans Chrome | Le champ `IDENTITY` est présent avec son aide (formes `github-<id>` et `local-<nom>`) | | |
| 2 | Saisir `Alice!` | Refus avec un message nommé, rien n'est enregistré | | |
| 3 | Saisir `local-admin`, enregistrer, recharger | Valeur conservée ; la prise en compte demande un redémarrage (dit à l'écran) | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 5 — Consommation et jeton GitHub par identité

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #299

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Poser `GITHUB_TOKEN` dans `config.conf` et dans l'environnement du hub, aucun jeton dans le coffre de l'identité | Le hub n'utilise aucun de ces jetons (pas de liste GitHub) | | |
| 2 | Enregistrer un jeton dans Réglages › GitHub de l'identité | Le hub l'utilise ; la consommation affichée est celle de cette identité | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 6 — /files d'un poste en mode B : forme SaaS

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #299 #381

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir `/files/<identité>/<cat>/<projet>/<fichier>` pour une maquette du projet | Le fichier est servi, projet ouvert ou fermé | | |
| 2 | Ouvrir un dossier sans « / » final | Redirection vers le dossier avec « / », liste lisible | | |
| 3 | Ouvrir l'adresse avec une autre identité, puis avec `_admin` | 403 « partage non disponible » pour l'autre identité ; 404 pour `_admin` | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 7 — Page « Backends » : éditeur unique des backends de l'identité

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #299

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Se connecter en admin, ouvrir Réglages › Backends | Un seul éditeur : les backends de SON identité (mêmes écrans que pour un utilisateur) ; aucun éditeur des backends de la plateforme | | |
| 2 | Ajouter puis modifier un backend, enregistrer, recharger | Le backend est conservé dans le fichier de l'identité de l'admin | | |
| 3 | Comparer à un utilisateur simple | Mêmes écrans, mêmes refus nommés ; seule la liste diffère | | |
| 4 | Ouvrir la liste de choix de backend d'un nouveau projet (admin) | Les backends de la plateforme restent proposés (découverte en lecture) | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Les modes A et B donnent la même interface qu'avant pour l'utilisateur
- [ ] Une valeur d'identité invalide empêche toujours le démarrage, avec la valeur et la source dans le message
- [ ] Aucune régression sur le déplacement, l'approbation et les fichiers

## Notes QA

[Espace pour observations]
