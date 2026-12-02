# TEST_PLAN — adaptations projet (Claude-Launcher)

> Compagnon de `TEST_PLAN.template.md` (convention `COMMON.md` §13) : le complète, ne le remplace pas. Règle projet en
> attendant le template. Détail des rôles : compagnons `agents/qa.md`, `agents/test-writer.md`, `agents/cdp.md`.

## 15.2 Qui lance quoi, quand — ligne ajoutée

| Étape | Agent | Ce qui est exécuté |
|-------|-------|--------------------|
| QA QUALIF-CHROME | `qa` | Après le DEPLOY QUALIF du lot, avant le GATE LOT / l'auto-validation : scénarios `**Validation** : QA-CHROME` des procédures du lot, joués dans le Chrome du hub sur la QUALIF (scope `qa-chrome`, rapport `_work/reports/qa-chrome-<lot>.md`) |

La ligne « GATE 4 | utilisateur » ne concerne que les scénarios `HUMAIN` (et les `QA-CHROME` pré-validés, qu'il peut
contester).

## 15.2b Plan de test HTML — section « Pré-validés par la QA »

- Par lot, après les scénarios `HUMAIN` et avant le commentaire du lot : section **« Pré-validés par la QA »** listant
  les scénarios `QA-CHROME` `PASS` du rapport `qa-chrome-<lot>.md` — même tableau `# / Action / Résultat attendu /
  Type` (type `QA-CHROME`), **OK présélectionné**, commentaire initial = commentaire de la QA, boutons OK / KO / N/T
  et zone de commentaire actifs.
- Le rapport (`Copier le rapport`, `window.__planTestReport()`) reprend ces lignes sous « Pré-validés par la QA » ;
  la « Décision proposée » les compte comme les scénarios `HUMAIN` (un KO → REFUS).
- Modèle : `templates/test-plan/plan-de-test.exemple.html` inchangé ; la section se construit avec les mêmes lignes
  `tr.sc` que les scénarios `HUMAIN` (bouton `on-ok` posé au chargement), pour que `__planTestReport()` les lise sans
  autre changement.
