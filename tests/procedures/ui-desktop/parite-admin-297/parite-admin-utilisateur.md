# Procedure de Test — Parité admin = utilisateur (#297)

**Version** : 8.0.x — **Testeur** : QA

## Prerequis

- [ ] Environnement : QUALIF (serveur, mode proxy)
- [ ] Donnees : un compte admin (GitHub) et un compte utilisateur, chacun avec au moins un projet sur un backend ; `admin@local` disponible
- [ ] Acces : navigateur Chrome

## Scenarios

### Scenario 1 — Une seule pile de gestion de projet (automatisé)

**Validation** : AUTO — **Issues** : #297

**Objectif** : aucune implémentation admin des méthodes de projet ; identité `admin@local` = `local-admin` ; coffre unique ; registre d'approbation commun non lu ;
constructeur et découverte communs. Tests : `cd ng2 && go test ./core -run Identite297 && go test ./ui/desktop -run Parite297`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les deux commandes | PASS | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — Les écrans de l'admin sont identiques à ceux de l'utilisateur

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #297

**Objectif** : à droits égaux sur la gestion de projet, l'admin voit les mêmes écrans et les mêmes comportements que l'utilisateur ; seuls les écrans d'administration en plus.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Se connecter en utilisateur ; noter l'arbre, les cartes d'un projet, Réglages du projet, état du compagnon | Écrans de référence | | |
| 2 | Se connecter en admin (compte GitHub) ; ouvrir les mêmes écrans | Mêmes écrans, mêmes libellés, mêmes boutons ; ne voit que SES projets | | |
| 3 | Se connecter en `admin@local` | Même gestion de projet ; espace distinct de l'admin GitHub | | |
| 4 | Ouvrir un projet de l'admin | Conteneur ouvert, chemin `/space/PROJETS/<cat>/<proj>`, aucun processus en root | | |
| 5 | Vérifier la présence des écrans d'administration (Plateforme, utilisateurs) | Présents pour l'admin seulement | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Aucun écran nouveau, aucune différence de comportement hors capacités serveur
