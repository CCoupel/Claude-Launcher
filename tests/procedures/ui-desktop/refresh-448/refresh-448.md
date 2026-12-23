# Procedure de Test — ⟳ relit toutes les méta-données du projet (#448)

**Version** : 8.3.0.x (QUALIF) — **Lot** : LOT-3 v8.3.0
**Testeur** : QA / utilisateur

## Prerequis

- [ ] Environnement : QUALIF (`https://coupel.net/claude-qualif/`), session UI, projet GitHub existant `P` (milestone « en cours » avec due date, au moins une conversation claude) et un second projet `P2`
- [ ] Acces : droit d'écrire sur le dépôt GitHub de `P` (renommer un milestone) ; `kubectl` / `docker` sur le backend de `P`
- [ ] Referentiel : étapes du ⟳, dans l'ordre : `start, ctr, git, github, resume, claude, display` (plus de `session`, `tpl`, `usage`)

## Scenarios

### Scenario 1 — Tout modifier côté source puis ⟳ : tout est à jour

**Execution** : HUMAIN — **Motif** : jugement visuel (bandeau d'étapes, carte, couleur) et compte GitHub réel — **Issues** : #448

**Objectif** : chaque modification faite à la source est visible à la fin du ⟳, sans attendre l'expiration d'un cache.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Sur GitHub, renommer le milestone en cours de `P` ; dans le projet, ouvrir une nouvelle conversation claude puis la quitter ; changer la couleur du projet (`state.json`) | — | | |
| 2 | Cliquer ⟳ sur `P` (bouton ou menu) | Le bandeau montre les 7 étapes dans l'ordre, toutes `ok` à la fin | | |
| 3 | Observer la carte Milestone, l'entrée « reprendre », la couleur, la pastille de connexion claude | Nouveau titre de milestone, nouvelle conversation proposée, nouvelle couleur, état `/login` à jour — sans attendre 5 min | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — Second ⟳ avant 30 s : bouton grisé et décompte

**Execution** : HUMAIN — **Motif** : jugement visuel (grisé, décompte lisible) — **Issues** : #448

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Cliquer ⟳ sur `P`, attendre la fin | ⟳ terminé | | |
| 2 | Immédiatement après : regarder le bouton ⟳ et le menu du projet | Bouton et entrée de menu grisés, décompte visible (« relu il y a 12 s — à nouveau dans 18 s ») | | |
| 3 | Cliquer ⟳ de `P2` pendant le décompte de `P` | `P2` se rafraîchit normalement (délai par projet) | | |
| 4 | Attendre la fin du décompte, cliquer ⟳ sur `P` | Nouvelle relecture complète, étapes `ok` | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 3 — Compagnon / source arrêtée : étapes `err` avec heure

**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté à la QUALIF ; `kubectl` sur le contexte QUALIF — **Issues** : #448

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | ⟳ de `P` (référence) puis attendre 30 s | Étapes `ok` | | |
| 2 | `kubectl -n claude-qualif scale` du compagnon de l'identité à 0 (ou rendre le backend injoignable) ; ⟳ de `P` | Les étapes dépendantes finissent `err` : cause lisible + « non relu : … · relu il y a N » ; **aucune** en `ok` sur valeur en cache | | |
| 3 | Rétablir le compagnon ; attendre 30 s ; ⟳ | Toutes `ok` | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 4 — Quota GitHub : étape `github` en `err` datée

**Execution** : AGENT — **Outils** : shell, api — **Prerequis** : accès au test automatisé (jeu de réponses 403/429 simulé) — **Issues** : #448

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Jouer les tests `*448*` sur le lecteur GitHub simulé (403 avec `Retry-After` / `X-RateLimit-Reset`) | `github` = `err`, message « quota GitHub : nouvel essai possible vers HH:MM » ; valeur précédente gardée avec son heure | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 5 — La consommation ne fait plus partie du ⟳

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté à la QUALIF — **Issues** : #448

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | ⟳ de `P`, lire le bandeau d'étapes | Aucune étape « consommation » / `usage` ; le bouton propre de la consommation fonctionne séparément | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scénarios 1 et 2 PASS (HUMAIN) ; 3 à 5 PASS (AGENT)
- [ ] Aucune étape `ok` sur une valeur en cache
- [ ] Aucune régression : fermeture forcée, F5 global (projet sélectionné seulement)

## Notes QA

[Observations]
