# Procedure de Test — Ne pas transmettre de jeton claude à un projet (hotfix v8.2.3)

**Version** : 8.2.3.x — **Date** : 2026-12-21 — **Testeur** : QA (agent) puis utilisateur pour la connexion réelle

Référence : `contracts/user-backends.md` (« Jeton claude propre à un projet »), `contracts/desktop-dispatch.md` (`projectClaudeNoTokenSet`).
Tests Go : `cd ng2 && go test ./core ./ui/desktop -run Hotfix823 -count=1`.

> Types : `AUTO` = test Go/node ; `AGENT` = rejoué par `qa` ; `HUMAIN` = personne indispensable.

## Prerequis

- [ ] Environnement : QUALIF, version 8.2.3.x ; projet **factice** `cat/proj-notoken` d'une identité ayant un jeton claude collé (Mes paramètres)
- [ ] Acces : Chrome connecté en utilisateur de test ; extension Chrome « Claude » installée pour le scénario 3 ; jamais d'affichage d'une valeur de jeton

## Scenarios

### Scenario 1 — Résolution, propagation, cycle de vie (automatisé)

**Execution** : AUTO — **Issues** : hotfix-8.2.3

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes ci-dessus | PASS : session ouverte sans `CLAUDE_CODE_OAUTH_TOKEN` malgré un jeton d'utilisateur, autre projet inchangé, retrait/pose sur session ouverte, exclusion mutuelle avec le jeton propre, marqueur suivi au déplacement et supprimé avec le projet, statut sans valeur, case de la boîte (settings.js) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Case cochée : plus de jeton dans la session (relance de claude)

**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté en utilisateur de test ; `kubectl` sur le contexte QUALIF — **Issues** : hotfix-8.2.3

**Objectif** : cocher « Ne pas transmettre de jeton à claude (forcer /login) » retire `CLAUDE_CODE_OAUTH_TOKEN` de l'environnement de la session après relance de claude.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Réglages › projet › Exécution › « Connexion claude » : cocher la case | Message : relancer claude (`/exit` puis `claude`) puis `/login` ; saisie d'un jeton propre grisée ; source « aucun (connexion /login) » | | |
| 2 | Dans le terminal du projet : `/exit`, puis `env \| grep -c CLAUDE_CODE_OAUTH_TOKEN` | `0` (aucune valeur affichée) | | |
| 3 | Sur un autre projet de la même identité : même commande | `1` : le jeton de l'utilisateur y est toujours transmis | | |
| 4 | Décocher la case, relancer le shell du projet, même commande | `1` | | |
| 5 | Cocher, puis saisir un jeton propre au projet | La case se décoche (exclusion mutuelle) ; source « ce projet » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — `/login` proposé et extension Chrome connectée

**Execution** : HUMAIN — **Motif** : compte réel (connexion claude.ai) — **Issues** : hotfix-8.2.3

**Objectif** : sans jeton transmis, claude propose `/login` et l'extension Chrome peut se connecter.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Case cochée (scénario 2), relancer claude dans le projet | Pas de jeton en environnement ; claude démarre sans connexion du jeton | | |
| 2 | Taper `/login` et suivre la connexion claude.ai | La connexion aboutit ; identifiants conservés (`/space/.claude/.credentials.json`) | | |
| 3 | Utiliser l'extension Chrome avec cette session claude | L'extension se connecte (plus d'échec « connexion claude.ai exigée ») | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Aucun jeton dans la session d'un projet coché ; les autres projets inchangés
- [ ] Aucune valeur de jeton affichée ni journalisée

## Notes QA

Le claude déjà lancé garde son environnement : relancer claude pour voir l'effet.
