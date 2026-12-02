# test-writer — adaptations projet (Claude-Launcher)

> Compagnon de `test-writer.template.md` : le complète, ne le remplace pas. Règle projet en attendant le template.
> Mêmes règles dans `qa.md`, `cdp.md` et `commands/context/TEST_PLAN.md` (compagnons).

## Troisième marquage `QA-CHROME` (étend « Marquage `Validation` »)

Format du scénario : `**Validation** : AUTO | HUMAIN | QA-CHROME — **Issues** : #…`

- `QA-CHROME` : scénario de l'**interface web déployée en QUALIF**, que `qa` joue dans Chrome après le DEPLOY QUALIF
  (`qa.md`, scope `qa-chrome`). Possible seulement si **toutes** les conditions sont réunies :
  - chaque étape est une action de navigateur (aller à une URL, cliquer, saisir une valeur **non secrète**, attendre) ;
  - chaque résultat attendu est une **assertion observable** : texte exact affiché, élément présent / absent (sélecteur
    CSS ou rôle + nom accessible), état d'un contrôle, URL atteinte ;
  - aucune saisie d'identifiant ni de jeton (la session QUALIF de l'utilisateur est déjà connectée) ;
  - aucun dialogue natif (`alert` / `confirm` / `prompt`) ;
  - aucun jugement : ni rendu visuel, ni comparaison à une maquette, ni lisibilité (→ `HUMAIN`).
- Dans le doute entre `QA-CHROME` et `HUMAIN` → `HUMAIN` (sens sûr inchangé).
- Un comportement vérifiable sans navigateur reste `AUTO` (test automatisé obligatoire) : `QA-CHROME` ne remplace pas
  un test automatisable.

Gabarit d'un scénario `QA-CHROME` (en plus des champs du template) :
- **URL** : `{QUALIF_URL}/…` (le teamleader donne l'URL réelle dans l'ordre `QA CHROME`) ;
- **Prérequis** : session connectée de l'utilisateur, projets / données de test nommés (jamais un vrai projet) ;
- tableau `Étape | Action (Chrome) | Assertion observable` — l'assertion cite le texte exact ou le sélecteur.

## Lignes du `TEST-WRITER DONE` (étend « Mode Teammates »)

- `Validation humaine : <#… | aucune>` — **inchangée** : seules les issues ayant au moins un scénario `HUMAIN`.
  Une issue dont tous les scénarios sont `AUTO` / `QA-CHROME` n'y figure pas (pas de `VALID-HUMAINE`).
- **Nouvelle ligne obligatoire** `Validation QA-CHROME : <#… | aucune>` — issues ayant au moins un scénario
  `QA-CHROME` ; le teamleader s'en sert pour commander la QA QUALIF-CHROME.

## Tâche PLAN DE TEST (étend « Tâche PLAN DE TEST »)

L'ordre `PLAN DE TEST` cite le rapport `_work/reports/qa-chrome-<lot>.md` quand le périmètre a des scénarios
`QA-CHROME`. Le plan HTML ajoute, par lot, une section **« Pré-validés par la QA »** (format :
`commands/context/TEST_PLAN.md` compagnon, §15.2b) :
- un scénario `QA-CHROME` `PASS` = une ligne avec **OK présélectionné** et le commentaire de la QA (rapport) en
  commentaire initial ; l'utilisateur peut choisir KO / N/T comme pour un scénario `HUMAIN` ;
- `window.__planTestReport()` les inclut (sous-titre « Pré-validés par la QA ») — ne pas retirer la fonction ;
- un scénario `QA-CHROME` repassé `HUMAIN` (décision du teamleader, procédure mise à jour) apparaît comme un `HUMAIN`.
Périmètre avec des scénarios `QA-CHROME` mais sans `HUMAIN` : pas de plan pour un GATE LOT (lot auto-validé) ; au
GATE 4, le plan (s'il est commandé) les reprend dans cette section.
