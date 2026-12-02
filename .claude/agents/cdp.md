# CDP — adaptations projet (Claude-Launcher)

> Compagnon de `cdp.template.md` : le complète, ne le remplace pas ; lu par le teamleader avec le template (convention
> `COMMON.md` §13). Règle projet en attendant le template. Mêmes règles dans `qa.md`, `test-writer.md` et
> `commands/context/TEST_PLAN.md` (compagnons).

## État de scénario `QA-CHROME` (étend « Validation humaine ou automatique (label `VALID-HUMAINE`) — définition unique »)

- Trois marquages de scénario : `AUTO` (QA automatisée), `QA-CHROME` (joué par `qa` dans Chrome sur la QUALIF,
  `qa.md`), `HUMAIN` (utilisateur).
- **Définition de `VALID-HUMAINE` inchangée** : une issue le porte si au moins un de ses scénarios est `HUMAIN` (ou
  rien n'est marqué). Une issue dont tous les scénarios sont `AUTO` / `QA-CHROME` ne le porte **pas**. Le contrôle
  bloquant avant GATE LOT reste fondé sur les seuls scénarios `HUMAIN`.
- `TEST-WRITER DONE` porte en plus `Validation QA-CHROME : <#… | aucune>` ; absente alors que des procédures du lot ont
  des scénarios `QA-CHROME` → rapport invalide, renvoyé.

## Étape « QA QUALIF-CHROME » (étend Phase 5 de `CDP_PHASES_RELEASE.md` et « GATE de validation par tests »)

Position : **après `DEPLOY QUALIF` DONE** du lot (ou du milestone sans lots), **avant** l'ordre `PLAN DE TEST`, la
question du GATE LOT ou l'auto-validation du lot. Seulement si le lot a au moins un scénario `QA-CHROME`.
1. Ordre à `qa` : `QA CHROME : <LOT-N> — version <X.Y.Z.a> — URL <URL QUALIF> — procédures : <chemins>`.
2. Attendre `QA DONE` avec `Scope : qa-chrome` (mot-clé documenté à l'identique dans `qa.md`). Pendant ce temps, le
   teamleader n'ouvre aucun onglet Chrome (un seul pilote du navigateur à la fois).
3. Selon le verdict :
   - **Tous `PASS`** → suite normale : GATE LOT si une issue du lot porte `VALID-HUMAINE`, sinon auto-validation
     consignée « Lot LOT-N auto-validé (aucun scénario HUMAIN ; n scénarios QA-CHROME PASS) ».
   - **`FAIL` à cause claire** (comportement contredit) → **Cas A** : retour DEV avec le rapport
     `_work/reports/qa-chrome-<lot>.md`, puis cycle normal (QA, nouveau DEPLOY QUALIF, nouvelle QA QUALIF-CHROME).
   - **`FAIL` à cause ambiguë ou `NON JOUABLE`** (environnement, assertion discutable, accès) → décision du CDP : le
     scénario **repasse `HUMAIN`** — ordre au `test-writer` (marquage et procédure mis à jour, commit), puis
     `VALID-HUMAINE` posé sur l'issue via `deployer` (`GITHUB.md` §9.13) : le lot passe au GATE LOT classique.
   - **`QA BLOQUE`** (Chrome du hub déconnecté, session QUALIF non connectée) → `AskUserQuestion` : réessayer après
     action de l'utilisateur (Recommandé) / repasser les scénarios `QA-CHROME` du lot en `HUMAIN`.
4. Cadrage `qualif: false` (pas de QUALIF) : pas d'étape QA QUALIF-CHROME ; les scénarios `QA-CHROME` du lot sont joués
   par l'utilisateur (traités comme `HUMAIN` au GATE, issue `VALID-HUMAINE`).

## Plan de test et GATE (étend « GATE de validation par tests » et « Validation finale du milestone »)

- Ordre `PLAN DE TEST` : ajouter `QA-CHROME : _work/reports/qa-chrome-<lot>.md`. Le plan HTML montre une section
  « Pré-validés par la QA » (OK présélectionné, commentaire de la QA) ; l'utilisateur peut les passer en KO / N/T.
- Lecture du rapport utilisateur : un scénario pré-validé repassé **KO** est traité comme un KO `HUMAIN` (seconde
  question : retour DEV recommandé) ; N/T idem.
- Synthèse de la question du GATE LOT : une ligne « Pré-validés par la QA : n scénarios (rapport `<chemin>`) ».
- **GATE 4** : le récapitulatif du milestone cite, par lot, les scénarios `QA-CHROME` (`PASS`, chemin du rapport), y
  compris pour les lots auto-validés.
