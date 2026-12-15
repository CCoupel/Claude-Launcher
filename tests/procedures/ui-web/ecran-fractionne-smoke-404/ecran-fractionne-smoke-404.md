# Procedure de Test — v8.2.0 LOT-3 : Ctrl+clic sur 2 onglets = 2 vues côte à côte (#404) — scénario SMOKE

**Version** : 8.2.0
**Date** : 2026-12-15
**Testeur** : `qa`

Référence : plan-8.2.0 LOT-3, maquette M1 v2 `docs/mockup/v8.2.0/ui/project_split__ecran_fractionne_v2.html`, `docs/mockup/DECISIONS.md` « project_split ». Lot isolé (`smoke`).

## Prerequis

- [ ] QUALIF 8.2.0.x déployée ; `chrome` connecté au launcher (navigateur du hub), fenêtre large (≥ 1500 px : `resize_window` 1600×900).
- [ ] Au moins 2 projets ouverts (onglets) en plus de Teamleaders, sans état « ouverture en cours ».

## Scenarios

### Scenario 1 — Ctrl+clic sur un 2e onglet : deux projets côte à côte

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : QUALIF 8.2.0.x, 2 projets ouverts, fenêtre ≥ 1500 px — **QA Chrome** : oui — **Issues** : #404

**Objectif** : un Ctrl+clic sur un 2e onglet de projet affiche 2 colonnes pleine hauteur de largeurs égales, dans l'ordre des onglets.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Cliquer l'onglet du projet A (vue seule) ; capture | Une seule vue ; aucun cadre de groupe | | |
| 2 | Ctrl+clic sur l'onglet du projet B ; capture | Deux vues **côte à côte** : A à gauche, B à droite ; même hauteur (pleine zone) ; largeurs égales (± 2 px, `javascript_tool` : `getBoundingClientRect()` des 2 vues) ; un séparateur vertical entre elles | | |
| 3 | Lire la barre d'onglets (`read_page`) | A et B encadrés comme un groupe ; bouton « ⧉ Séparer » ; l'onglet du focus est souligné | | |
| 4 | Cliquer « ⧉ Séparer » | Retour à la vue seule ; onglets simples | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Le scénario passe sans erreur console (`read_console_messages`).
