# Procedure de Test — Fichiers par le compagnon, /files, déplacement, cartes et arbre (#381, #298)

**Version** : 8.0.x — **Testeur** : QA

## Prerequis

- [ ] Environnement : QUALIF (serveur) et un poste (hub ou exe Windows, backend LOCAL `host`)
- [ ] Donnees : deux identités (admin GitHub, utilisateur) avec un projet chacune, un projet fermé, un fichier image et un gros fichier dans l'un d'eux
- [ ] Acces : navigateur Chrome

## Scenarios

### Scenario 1 — Gardes de l'adaptateur LOCAL et de l'interface fichiers (automatisé)

**Validation** : AUTO — **Issues** : #381 #298

Tests : `cd ng2 && go test ./specs/files13 ./specs/read13 ./specs/move13 && go test ./core -run 'Compagnon' && go test ./ui/desktop -run 'Files13|NoRoot298'`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — /files sert un projet fermé, par l'identité

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #381

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Fermer le projet, ouvrir `/files/<segment>/<cat>/<projet>/<image>` dans Chrome | L'image s'affiche (projet arrêté servi) | | |
| 2 | Ouvrir le gros fichier ; lire une plage (lecteur vidéo ou `Range`) | Lecture progressive, pas de contenu partiel silencieux | | |
| 3 | Ouvrir `/files/_admin/<cat>/<projet>/<fichier>` | Page 404, pas de redirection | | |
| 4 | Ouvrir l'adresse d'un projet de l'autre identité | Refus (aucun contenu) | | |
| 5 | Arrêter le compagnon du backend, recharger | Page 503 courte nommant la cause | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 3 — Déplacement d'un projet par le compagnon, approbation conservée

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #381

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet avec `env.yaml` approuvé ; le fermer | | | |
| 2 | Déplacer vers une autre catégorie / un autre nom | Déplacement réussi, historique et projet retrouvés | | |
| 3 | Ouvrir le projet déplacé | Aucune question d'approbation (le sceau suit le projet) | | |
| 4 | Provoquer un échec (droits) puis reprendre / annuler | Reprise ou annulation réelle, état initial exact en cas d'annulation | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 4 — Cartes, équipe et arbre lus par le compagnon, identiques pour toutes les identités

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #298 #381

**Objectif** : en mode serveur, la carte d'un projet (branche, modifications, avance/retard, dernier message, équipe) et l'arbre sont les mêmes pour l'admin et l'utilisateur, projet ouvert ou fermé.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Admin puis utilisateur : sélectionner un projet fermé qui est un dépôt git modifié | Carte : branche, point de modification, dernier message, fichiers de 1er niveau ; même présentation pour les deux | | |
| 2 | Ouvrir l'onglet équipe du projet | Teammates, modèle et effort résolus (compagnon > template) | | |
| 3 | Créer un projet, puis le supprimer | L'arbre se met à jour (catégorie/projet), aucun projet de l'autre identité | | |
| 4 | Arrêter le compagnon du backend, rafraîchir la carte | Refus nommé (compagnon indisponible), aucun contenu partiel | | |

**Verdict** : [ ] PASS  [ ] FAIL
