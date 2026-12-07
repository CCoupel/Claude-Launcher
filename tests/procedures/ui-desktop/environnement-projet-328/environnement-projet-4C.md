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

### Scenario 17 — #342 : menu du projet reduit

**Validation** : QA-CHROME (rejouable par `qa` dans Chrome, puis pre-valide au plan) — **Issues** : #342

**Objectif** : le menu du projet ne propose que les actions retenues, identique pour l'utilisateur et l'admin. Projets **factices**.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Menu d'un projet **ouvert**. | Ouvrir · Fermer · Rafraichir · Forcer la fermeture… · Deplacer / renommer… · Reglages (dans cet ordre). | | |
| 2 | Menu d'un projet **ferme**. | « Fermer » grise (non ouvert) ; « Forcer la fermeture… » grise sans `canForce`. | | |
| 3 | Chercher les entrees retirees. | Aucune entree Couleur, Environnement du conteneur, Supprimer, ni entree d'administration. | | |
| 4 | Menu d'un projet dont l'objet a disparu (menu degrade). | « Ouvrir » et « Rafraichir » grises ; « Purger… » propose ; memes absences. | | |
| 5 | Meme menu en session admin. | Identique (entrees, ordre, grises). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] #337 : Rafraichir un projet arrete, bandeau d'avancement jusqu'a la fin (scenario 14).
- [ ] #342 : menu du projet reduit, identique admin/utilisateur, menu degrade (scenario 17).

## Notes QA

[Espace pour observations]
