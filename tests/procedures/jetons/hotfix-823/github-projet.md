# Procedure de Test — Jeton GitHub propre à un projet et descriptif des droits (hotfix v8.2.3, partie 2)

**Version** : 8.2.3.x — **Date** : 2026-12-21 — **Testeur** : QA (agent)

Référence : `contracts/user-backends.md` (jeton GitHub par projet), `contracts/desktop-dispatch.md` (`projectGithubToken*`).
Tests : `cd ng2 && go test ./core ./ui/desktop -run Hotfix823 -count=1`.

## Prerequis

- [ ] Environnement : QUALIF, version 8.2.3.x ; projet **factice** ; jamais d'affichage d'une valeur de jeton
- [ ] Acces : Chrome connecté en utilisateur de test

## Scenarios

### Scenario 1 — Coffre, résolution, propagation, suivi du projet (automatisé)

**Execution** : AUTO — **Issues** : hotfix-8.2.3

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes ci-dessus | PASS : jeton chiffré `CLV1` sous `_github/projects/<pid>/`, résolution projet > identité, autre projet inchangé, statut sans valeur, suppression avec repli et propagation, déplacement suivi, formes refusées sans écriture | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Descriptif des droits dans la saisie du jeton GitHub

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté en utilisateur de test — **Issues** : hotfix-8.2.3

**Objectif** : la boîte GitHub du projet (Réglages › projet › Exécution) et la saisie du jeton GitHub de l'utilisateur (Réglages › Launcher) affichent le descriptif des droits.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir la boîte « Jeton GitHub » du projet, lire le texte | Jeton fine-grained ; Contents, Issues, Pull requests, Actions en Read and write ; Metadata en Read-only ; lien https://github.com/settings/personal-access-tokens/new ; jeton classique : repo + workflow | | |
| 2 | Même lecture dans la saisie utilisateur (Launcher › GitHub, mode PAT) | Même descriptif | | |
| 3 | Dans la boîte du projet, saisir un jeton invalide (ex. `a b`) | Refus lisible, rien enregistré, champ vidé | | |

**Verdict** : [ ] PASS  [ ] FAIL
