# Procedure de Test — Visibilite forcee d'un teammate, carte TEAM (#455)

**Version** : 8.4.0
**Date** : 2026-12-26
**Testeur** : QA (scenarios AUTO/AGENT) ; utilisateur (scenario 4)

Reference : `contracts/desktop-dispatch.md` « v8.4.0 — visibilite forcee », `contracts/tmux-options.md`, maquette retenue M1 B « Force visible seul » `docs/mockup/v8.4.0/ui/team_card__visibilite_forcee.html`.

## Prerequis

- [ ] Environnement : QUALIF — fenetre native, navigateur et coque tmux
- [ ] Donnees : projet factice avec une team d'au moins 4 teammates (faux `claude`), dont un inactif ; `TEAM_HIDE_IDLE=30` (defaut), `10` conseille pour accelerer
- [ ] Acces : le launcher a la main sur le projet (`@cl_owner`)

## Scenarios

### Scenario 1 — Cycle normal → force visible → normal

**Execution** : AUTO — **Issues** : #455

**Objectif** : double-clic sans entree → `s` ; avec entree → retrait ; `h` jamais pose. Equivalents automatises : `core/v840_forcedvis455_test.go` (`TestTogglePane455Cycle`, `TestDecidePaneVis455HIgnored`, `TestTeamLines455Forced`), `ui/desktop/v840_forced455_test.go` (`TestTeamToggleForcedCycle455`, `TestTeamRowForcedJSON455`).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Teammate inactif visible : double-clic | `@cl_panevis` = `%id:s`, `cards.team[].forced` = `visible` | | |
| 2 | Attendre au-dela de `TEAM_HIDE_IDLE` | Le pane reste visible | | |
| 3 | Double-clic de nouveau | `@cl_panevis` vide, `forced` = `""`, la regle automatique reprend (cache apres le delai) | | |
| 4 | Teammate cache par le delai : double-clic | Pane ramene (`s`), meme `%id` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Entree `h` heritee ignoree et retiree

**Execution** : AUTO — **Issues** : #455

**Objectif** : une entree `h` posee avant la mise a jour n'a plus d'effet. Equivalent automatise : `TestLegacyHEntry455`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `tmux set-option -w -t <fenetre> @cl_panevis '%id:h'` sur un inactif recent | Pas de masquage manuel ; entree retiree au tour suivant | | |
| 2 | Double-clic sur ce teammate | Traite comme « pas d'entree » : `%id:s` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Coque tmux : marque ◉ et etat « force visible »

**Execution** : AGENT — **Outils** : shell (tmux, `capture-pane`) — **Prerequis** : coque tmux lancee sur un projet de test avec team ; launcher a la main — **Issues** : #455

**Objectif** : la ligne du teammate force porte `◉` avant le nom et « force visible » en fin de ligne (plus de « fixe »). Equivalent automatise : `ui/tmux/v840_forced455_test.go`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Poser `@cl_panevis` = `%id:s` sur un inactif, `tmux capture-pane -p -t <pane carte>` | Ligne : `◉ dev-… … force visible` ; aucune autre ligne avec `◉` | | |
| 2 | Retirer l'entree, capturer | Plus de `◉` ni de « force visible » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Rendu de l'œil et infobulle (fenetre native et navigateur)

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison a la maquette M1 B) — **Issues** : #455

**Objectif** : l'interface correspond a la maquette retenue.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Carte Team, teammate inactif : double-clic | Œil ouvert entre la pastille et le nom ; colonne alignee avec les autres lignes ; aucun œil sur les autres | | |
| 2 | Survoler l'œil | Infobulle « force visible — double-clic : reprendre l'etat normal (<etat calcule>) » | | |
| 3 | Double-clic de nouveau | Œil disparu, ligne normale ; pas d'etat « cache a la main » | | |
| 4 | Comparer avec la maquette (fenetre native puis navigateur) | Rendu conforme (lisibilite, alignement, theme clair et sombre) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Refus conserves (P3)

**Execution** : AGENT — **Outils** : shell (tmux, `capture-pane`) — **Prerequis** : coque tmux sur un projet de test ; launcher a la main — **Issues** : #455

**Objectif** : forcer est refuse pour un actif, le leader, le cdp et quand le masquage est desactive ; lever un forçage n'est jamais refuse. Equivalent automatise partiel : `TestTogglePane455Refusals`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Double-clic (ou `Entree` selon la coque) sur un actif, le leader, le cdp | Message de refus affiche, `@cl_panevis` inchange | | |
| 2 | Desactiver le masquage du projet (`TEAM_HIDE_IDLE_ENABLED=0` / « no hide »), double-clic sur un inactif | Message de refus (masquage desactive), aucune entree posee | | |
| 3 | Avec une entree `s` deja posee, double-clic | Retrait accepte | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Cycle normal → force visible → normal sans jamais poser `h`
- [ ] Œil, infobulle et coque tmux conformes a M1 B
- [ ] Aucune regression sur le masquage automatique (#136) ni le masquage desactive (#188)

## Notes QA

