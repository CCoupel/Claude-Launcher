# Procedure de Test — LOT-4C : Rafraichir un projet et bandeau d'avancement (#337, #342)

**Version** : 7.1.1
**Date** : 2026-12-03
**Testeur** : HUMAIN (utilisateur) pour les scenarios HUMAIN ; `qa` dans Chrome pour le scenario QA-CHROME ; `qa` (tests Go) pour les AUTO — rejouee sur QUALIF apres le DEPLOY du LOT-4
**Contrat** : `contracts/user-backends.md` §5 bis (etapes 4 bis paquets en root, 4 ter `setup` sous l'uid, 5 « pret »), §7 bis (« Ordre de fusion et d'execution », « Format des paquets », `timeouts`, migration de `packages_by_manager`)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/` (espace utilisateur), connexion GitHub deja faite.
- [ ] Deux backends d'utilisateur : un **k8s** et un **docker** (ou podman), depots de la distribution joignables, image Debian/Ubuntu (apt).
- [ ] Projets **factices uniquement**. Projets **NEUFS** (le demarrage complet ne vaut que pour un conteneur ou un pod cree apres ce lot).
- [ ] Paquets de test : `jq` et `tree` (presents dans les depots, absents de l'image de base).

## Scenarios

### Scenario 14 — #337 : Rafraichir un projet arrete, bandeau d'avancement jusqu'a la fin

**Validation** : HUMAIN — **Issues** : #337

**Objectif** : « Rafraichir » (F5) d'un projet arrete demarre le conteneur, l'attend, relit l'etat ; le bandeau d'avancement reste affiche jusqu'a la fin ; un echec est nomme avec sa phase.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet factice **arrete** : menu du projet › Rafraichir. | Le bandeau montre les etapes (demarrage, conteneur, etat) et NE disparait PAS avant la fin ; la ligne finit « en marche » (sans session). | | |
| 2 | Backend k8s (pod lent a creer) : meme action. | Le bandeau reste tant que le pod ne repond pas ; aucune erreur muette ; etat relu a la fin. | | |
| 3 | Provoquer un echec (backend injoignable pendant l'attente, ou delai de 90 s depasse). | Echec nomme avec la phase (demarrage ou etat), message conserve a l'ecran (pas efface par un rafraichissement). | | |
| 4 | Projet **en marche** : Rafraichir. | Rafraichissement simple et rapide, sans demarrage ni bandeau d'attente du conteneur. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] #337 : Rafraichir un projet arrete, bandeau d'avancement jusqu'a la fin (scenario 14).

## Notes QA

[Espace pour observations]
