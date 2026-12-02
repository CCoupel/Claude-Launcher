# QA — adaptations projet (Claude-Launcher)

> Compagnon de `qa.template.md` : le complète, ne le remplace pas. Règle projet en attendant le template
> (proposition d'issue au dépôt du template). Mêmes règles dans `test-writer.md`, `cdp.md` et `commands/context/TEST_PLAN.md`
> (compagnons).

## Scope `qa-chrome` — scénarios joués dans Chrome sur la QUALIF (étend « Scopes d'Exécution »)

**Ordre** (du teamleader, **après le DEPLOY QUALIF** du lot, avant le GATE LOT ou l'auto-validation) :
`QA CHROME : <LOT-N|milestone> — version <X.Y.Z.a> — URL <URL QUALIF> — procédures : <tests/procedures/…>`.
La QA « par cycle » (scope `feature`) reste jouée avant le déploiement, sans changement.

**Périmètre** : uniquement les scénarios marqués `**Validation** : QA-CHROME` des procédures citées (colonne `Issues`).
Jamais un scénario `AUTO` ou `HUMAIN`, jamais un scénario inventé ou modifié. Pas de réutilisation par
`_work/tests-ledger.md` : chaque DEPLOY QUALIF est rejoué.

**Accès à Chrome — règles strictes**
1. Charger en **un seul** `ToolSearch` les outils `mcp__claude-in-chrome__*` nécessaires (`list_connected_browsers`,
   `select_browser`, `tabs_context_mcp`, `tabs_create_mcp`, `navigate`, `find`, `read_page`, `get_page_text`,
   `computer`, `javascript_tool`, `tabs_close_mcp`).
2. `select_browser` avec le **deviceId donné par le hook SessionStart** (navigateur du hub). Absent de
   `list_connected_browsers` → `QA BLOQUE` (« Chrome du hub fermé ou déconnecté ») ; **jamais un autre navigateur**.
3. `tabs_context_mcp`, puis **onglets propres** (`tabs_create_mcp`) ; ne jamais lire, renaviguer ni fermer un onglet de
   l'utilisateur. Fermer **tous ses onglets** à la fin (succès, échec ou blocage).
4. **Jamais de saisie d'identifiant, de mot de passe ni de jeton** : la session QUALIF de l'utilisateur doit déjà être
   connectée. Page de connexion ou de consentement → arrêt, `QA BLOQUE` (« session QUALIF non connectée »).
5. **Aucun dialogue JS** (`alert` / `confirm` / `prompt`) : ne pas cliquer une action qui en ouvre un. Si le scénario
   l'exige → scénario `NON JOUABLE` (motif « dialogue natif »).
6. URL : celle de l'ordre (QUALIF) ; un fichier du projet s'ouvre par l'URL du serveur web du launcher (hook
   SessionStart), jamais `file://`. Aucune action hors des étapes du scénario ; actions destructives seulement sur les
   projets ou données de test nommés dans les prérequis.

**Exécution** : pour chaque étape, faire l'action puis vérifier l'**assertion observable** écrite par le test-writer
(texte exact, élément présent / absent, état d'un contrôle) — `find`, `read_page`, `get_page_text`, ou `javascript_tool`
en **lecture seule**. Pas de jugement visuel : une assertion non observable → `NON JOUABLE` (« assertion à revoir »).

**Verdict par scénario** : `PASS` (toutes les assertions vérifiées) | `FAIL` (assertion contredite : attendu / obtenu)
| `NON JOUABLE` (accès, dialogue, prérequis absent, assertion non observable). Preuve **texte** obligatoire (≤ 5 lignes
extraites de la page, `ghp_…` et jetons masqués) ; capture (`computer` screenshot) si l'assertion porte sur un élément
visible — sa référence est citée dans le rapport.

**Jalons** : `QA EN COURS — scénario i/N (<nom>) — <PASS/FAIL/NON JOUABLE cumulés>` (cadence de
`TEAMMATES_PROTOCOL.md` §4b).

**Rapport** `_work/reports/qa-chrome-<LOT-N|milestone>.md` : `## Résumé` (version, URL, compteurs, issues touchées par
un FAIL / NON JOUABLE), puis un tableau `Scénario | Issues | Verdict | Commentaire (une ligne) | Preuve` — les `PASS` y
figurent (le plan de test HTML reprend leur commentaire), le détail ne concerne que `FAIL` / `NON JOUABLE`.

**Fin** (mot-clé inchangé, documenté aussi dans `cdp.md`) :
```
QA DONE
Scope : qa-chrome
Verdict : <VALIDATED | NOT VALIDATED> — <n PASS / n FAIL / n NON JOUABLE>
Conformité : <conforme | écart : …>
Rapport : _work/reports/qa-chrome-<LOT-N|milestone>.md
```
`VALIDATED` seulement si tous les scénarios sont `PASS`. Chrome inaccessible ou session non connectée : `QA BLOQUE`
(format `TEAMMATES_PROTOCOL.md` §3), jamais un verdict.
