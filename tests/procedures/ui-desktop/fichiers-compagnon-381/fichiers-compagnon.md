# Procedure de Test — Fichiers par le compagnon, /files, déplacement (#381, #298)

**Version** : 8.0.x — **Testeur** : QA

## Prerequis

- [ ] Environnement : QUALIF (serveur) et un poste (hub ou exe Windows, backend LOCAL `host`)
- [ ] Donnees : deux identités (admin GitHub, utilisateur) avec un projet chacune, un projet fermé, un fichier image et un gros fichier dans l'un d'eux
- [ ] Acces : navigateur Chrome

## Scenarios

### Scenario 1 — Gardes de l'adaptateur LOCAL et de l'interface fichiers (automatisé)

**Validation** : AUTO — **Issues** : #381

Tests : `cd ng2 && go test ./specs/files13 && go test ./ui/desktop -run Files13`.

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
