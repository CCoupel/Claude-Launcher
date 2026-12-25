# Procedure de Test — Souris dans la coque tmux en interface web (#450)

**Version** : 8.4.0.x
**Date** : 2026-12-25
**Testeur** : QA (AGENT) puis utilisateur (HUMAIN)

Critères : `gh issue view 450`. La cause n'est pas présumée (diagnostic dev-backend en cours) : les scénarios décrivent le comportement attendu.

## Prerequis

- [ ] Environnement : QUALIF (mode serveur, interface web dans Chrome) ou poste.
- [ ] Un projet ouvert avec un leader et au moins 2 teammates actifs (`teammateMode` = `tmux`).
- [ ] Réglage « désactiver la souris dans claude » : décoché sauf scénario 5.
- [ ] Organisation (réglages du projet) : scénarios 1 à 4 joués en « top » (leader en haut) PUIS en « left » (leader à gauche).

## Scenarios

### Scenario 1 — Souris transmise à claude (état tmux), case décochée

**Execution** : AGENT — **Outils** : shell, kubectl — **Prerequis** : `kubectl` sur QUALIF ou `tmux` du poste — **Issues** : #450

**Objectif** : chaque pane (leader et teammates) demande le suivi de la souris à tmux et aucune variable ne la coupe.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Pour chaque pane : `tmux display -p -t <pane> '#{mouse_any_flag} #{mouse_sgr_flag} #{mouse_button_flag}'` | Au moins un drapeau à 1 pour le leader et pour chaque teammate | | |
| 2 | `tmux show-environment -g` et `tmux show-environment` (session) | Pas de `CLAUDE_CODE_DISABLE_MOUSE=1` | | |
| 3 | `tmux show -gv mouse` | `on` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Clic, sélection et molette dans tous les panes

**Execution** : HUMAIN — **Issues** : #450 — **Motif** : jugement d'usage (souris réelle dans le navigateur, demandé par l'utilisateur)

**Objectif** : la souris agit dans le pane du leader comme dans ceux des teammates, case décochée.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Dans le pane du leader, clic sur une zone interactive de claude (liste, lien) | Le clic est pris en compte | | |
| 2 | Sélection de texte à la souris dans le leader | Texte surligné, copiable | | |
| 3 | Molette dans le leader | Le contenu défile | | |
| 4 | Les mêmes 3 actions dans chaque pane teammate | Mêmes effets | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Bordure leader ↔ teammate

**Execution** : HUMAIN — **Issues** : #450 — **Motif** : jugement d'usage (glisser réel à la souris)

**Objectif** : la bordure entre le leader et un teammate se redimensionne, dans les deux organisations.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Organisation « top » : glisser la bordure sous le leader | Le leader change de hauteur, tmux suit | | |
| 2 | Organisation « left » : glisser la bordure à droite du leader | Le leader change de largeur, tmux suit | | |
| 3 | Réduire la vue (fenêtre plus petite / zoom du navigateur) et refaire 1 et 2 | Même résultat (correction d'échelle de la souris) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Bordure teammate ↔ teammate et tenue du redimensionnement

**Execution** : HUMAIN — **Issues** : #450 — **Motif** : jugement d'usage (glisser réel, observation dans le temps)

**Objectif** : toutes les bordures se redimensionnent ; un redimensionnement manuel n'est pas défait tant que l'organisation ne change pas.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Glisser la bordure entre deux teammates | Les deux panes changent de taille | | |
| 2 | Après un redimensionnement, provoquer un changement d'activité (un teammate passe actif / inactif) et attendre 30 s | Les tailles choisies sont conservées | | |
| 3 | Changer l'organisation (top ↔ left) | Mise en page recalculée (attendu) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Case cochée : souris coupée dans claude

**Execution** : AGENT — **Outils** : shell, kubectl — **Prerequis** : accès au réglage (fichier de config ou `projectApply`) et `tmux` — **Issues** : #450

**Objectif** : case « désactiver la souris dans claude » cochée → claude ne reçoit plus la souris ; décochée → rétablie.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Cocher la case, rouvrir le projet, `tmux show-environment` dans le conteneur | `CLAUDE_CODE_DISABLE_MOUSE=1` présent pour les nouveaux panes | | |
| 2 | Décocher, rouvrir le projet complètement, relever l'environnement et les drapeaux du scénario 1 | Variable absente, drapeaux souris à 1 (aucun résidu de l'état coché) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Tests automatisés des bordures (deux organisations)

**Execution** : AUTO — **Issues** : #450

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test -count=1 -run TestPaneBorderDragAndMouse -v ./ui/desktop/` | Sous-tests `top` et `left` PASS | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scénarios 1 à 6 PASS, en « top » et en « left » pour 1 à 4
- [ ] Aucune régression sur le redimensionnement entre teammates

## Notes QA

Le diagnostic (H1 à H4 du plan) peut ajouter des étapes AGENT ; les scénarios HUMAIN restent à jouer par l'utilisateur.
