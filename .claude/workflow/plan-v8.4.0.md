# Plan d'Implementation : milestone v8.4.0 (ex-v8.3.1, 7 issues)

> **Version validée au GATE 2 (2026-12-24)** : milestone renommé **v8.4.0** (P1), branche `milestone/v8.4.0`, version `8.4.0.0`
> (renommage par `deployer`). Ordre initial : `_work/tasks/plan-v8.3.1.md`. Décisions : section « Décisions du GATE 2 ».

## Résumé

7 issues réparties en 5 lots, dans cet ordre : fiabilité de la validation, souris de la coque web, robustesse du
script de démarrage, puis les deux évolutions (#455, #451). Les corrections passent en premier : si le milestone doit
être écourté, on livre les lots 1 à 3 et on reporte les deux évolutions sans rien défaire.

- **Écart de version (P1, tranché : v8.4.0)** : #451 et #455 sont de vraies évolutions (nouveaux réglages, nouveau comportement, contrats
  `[NEW]`). Elles relèvent d'une version mineure, pas d'un patch. #440 et #453 portent `enhancement` mais sont de nature
  correctif / configuration, donc compatibles avec un patch.
  - Décision : milestone renommé en **v8.4.0**.
- **Bloquant CI** : `deploy/helm/claude-launcher/Chart.yaml` est encore en `8.3.0`. `scripts/ci.sh`
  (`check_chart_version`) échoue sur la branche milestone. Tâche T1 en Batch 0 du LOT-1 : `8.4.0` / `v8.4.0`.
- **#453** : config QUALIF, aucun code (P2), conforme à la décision #445 (« admin compris »).
- **#450** : la cause n'est pas prouvée. Le lot commence par un diagnostic sur une instance réelle, puis le correctif.
- **Infra** : rien de nouveau à préparer. QUALIF a des accès `ok`. Seul #453 touche l'environnement, et c'est de la
  configuration (pas d'appel `PLANNER NEED INFRA` : périmètre connu, traité en tâche `infra` dans le LOT-1).
- Contrats ajustés aux décisions du GATE 2 (sections « v8.4.0 »), **non commités** :
  - `contracts/desktop-dispatch.md` (2 sections v8.4.0) ;
  - `contracts/tmux-options.md` ;
  - `contracts/user-backends.md` (ligne « Claude Code » du §7 bis) ;
  - `contracts/CHANGELOG.md` : aucun BREAKING.

## Contrats API

- [x] `contracts/desktop-dispatch.md` — « v8.4.0 — visibilité forcée » (`teamToggle` : `s` ou retrait, plus de `h` ; `cards.team[].forced` `""|visible`) ;
  « v8.4.0 — modèle et effort » (`CLAUDE_MODEL`/`CLAUDE_EFFORT`, `projectSettings`/`projectApply` `model`/`effort`/`effective`,
  lancement `--model`/`--effort`, `teamHead.launch`)
- [x] `contracts/tmux-options.md` — `@cl_panevis` : le double-clic pose `s` ou retire l'entrée ; `h` n'est plus posé (ignoré s'il existe)
- [x] `contracts/user-backends.md` §7 bis — nouvelles clés rangées dans « Claude Code »
- [x] `contracts/CHANGELOG.md` — entrée `[20261224b]` : 3 CHANGED, 3 NEW, **aucun BREAKING**
- [x] T15 (#451, déblocage du réglage modèle/effort des teammates en accès web, décisions P6/P7 du 2026-12-26) — contrats
  réalignés, entrée `[20261226]` du `CHANGELOG.md` : 3 CHANGED, **aucun BREAKING** (un refus est levé) :
  - `desktop-dispatch.md` — nouvelle section « v8.4.0 — réglage modèle/effort des teammates en accès web » ; sections
    v6.9.0 `clientInfo` / `teamAgentSet` annotées « remplacé » ;
  - `auth.md` — §2 (accès distant en mode `proxy`) et §4 (classement : `teamAgentSet` passe de « Refusé en mode
    `proxy` » à « Projets et backends ») ;
  - `v8-regle-unique.md` §11 — `teamAgentSet` commune **sans refus distant**.

## Maquette

### M1 — #455 visibilité forcée (carte Team) — **retenue : B « Forcé visible seul »**
- Identifiant : M1
- Type : ui
- Version retenue : `_work/mockup/v8.4.0/ui/team_card__visibilite_forcee.html`
- Brouillon (historique) : `_work/mockup/v8.3.1/ui/team_card__visibilite_forcee.propositions.html`
- Propositions :
  - A — Bascule forcée, œil ouvert/fermé (recommandée au plan) : le double-clic fige l'inverse de l'état affiché, un second
    double-clic revient à la normale ; œil ouvert = forcé visible, œil fermé = forcé caché.
  - B — Forcé visible seul : une seule icône ; on perd le « caché à la main ».
  - C — Bascule, œil unique + cadre pointillé : un seul dessin d'œil ; l'état forcé se lit au fond de la ligne.
- Le choix de l'onglet tranche aussi le **sens du forçage**, demandé dans l'issue (« à préciser au plan ») : pas de
  question P séparée.
- Pendant coque tmux montré dans chaque proposition. Persistance inchangée (`@cl_panevis`) : survit au rechargement et
  vaut sur tous les postes, perdue à la fermeture du projet.
- Format : HTML
- Complète : `v6.9.0/ui/team_card__modele_effort.html`, `v6.5.0/ui/team_card__masquage_par_projet_v2.html`
- Contraintes `DECISIONS.md` appliquées (team_card) :
  - œil du titre (3 états) toujours dernier élément, à droite, inchangé ;
  - « modèle · effort » sur chaque ligne ;
  - ⚠ orange en bout de ligne ;
  - versions seulement dans le titre ;
  - coque : pas d'œil graphique, marques texte.
  - Le nouvel œil de ligne est distinct de celui du titre : bleu accent sans fond, contre un bouton plein pour le titre.

### M2 — #451 modèle et effort par défaut — **retenue : A « Deux listes, effectif sur la ligne leader »**
- Identifiant : M2
- Type : ui
- Version retenue : `_work/mockup/v8.4.0/ui/config_ui__modele_effort_defaut.html`
- Brouillon (historique) : `_work/mockup/v8.3.1/ui/config_ui__modele_effort_defaut.propositions.html`
- Propositions présentées :
  - A — Deux listes, effectif sur la ligne leader (recommandée au plan) : listes fermées (table `modelefforts.go` de #250) ; la
    valeur effective et sa source sont affichées dans les réglages du projet et sur la ligne leader de la carte Team.
  - B — Menu combiné « modèle · effort » (même menu que #250) : valeur effective visible seulement dans les réglages.
  - C — Saisie libre validée du modèle : accepte un identifiant épinglé, au prix de fautes de frappe possibles.
- Format : HTML
- Complète : `v8.1.0/ui/project_settings__jeton_claude.html`, `v8.2.4/ui/user_resources__heritage_ressources_uid.html`
- Contraintes `DECISIONS.md` appliquées :
  - config_ui : pastille d'effet à droite du champ (« réouverture du projet »), pas de colonne ;
  - team_card : « modèle · effort » sur chaque ligne ; menu modèle/effort avec entrée « Défaut » en tête (reprise en B).

Pas de maquette pour #439, #452, #440, #453 (aucun effet visible) ni pour #450 (bug : rétablir le comportement attendu,
sans nouvelle interface).

## Décisions du GATE 2 (2026-12-24)

- **P1** — renommer le milestone en **v8.4.0** (branche `milestone/v8.4.0`, version `8.4.0.0`, `Chart.yaml` `8.4.0`/`v8.4.0`) ; renommage par `deployer`.
- **P2** — #453 : **config QUALIF, aucun code** (`pvc: claude-projects-qualif` dans le `backends.json` de l'admin et de `ccoupel`).
- **P3** — #455 : **refus conservé** — pas de forçage sur un projet au masquage désactivé (« no hide », ou « default » avec le global désactivé) ; lever un forçage n'est jamais refusé.
- **P4** — #451 : priorité `CLAUDE_OPTIONS` > surcharge projet > `.claude/settings.json` du projet > compte > rien.
- **P5** — #450 : « les deux / vue réduite » → diagnostic des deux chemins de bordure (colonne libre et en-tête) et de `fixScaledMouse`.
- **M1** — **B « Forcé visible seul »** retenue (aucun commentaire) : le double-clic force visible / lève le forçage ; plus de « caché à la main ».
- **M2** — **A « Deux listes, effectif sur la ligne leader »** retenue (aucun commentaire).

### Décisions complémentaires (2026-12-26, analyse `_work/reports/lot5-model-effort-teammate.md`)

Le réglage modèle/effort des teammates depuis la carte Team (#250, v6.9.0) existe. Il reste grisé dans tout navigateur
via le proxy, alors que depuis la v8.0.0 (`0d734c71`) le serveur l'accepte : migration v8 restée à moitié, et contrats
contradictoires.
- **P6** — #451 / T15 : **lever le refus distant de `teamAgentSet` partout** (proxy, et web hors boucle locale en
  `none`/`token`). Même classe que `projectApply` (« Projets et backends »).
- **P7** — #451 / T15 : ligne leader de la carte Team = **valeur effective de M2 A** (`teamHead.launch`, source en
  infobulle). Le menu #250 du leader est **conservé** : quand une source prioritaire masque `settings.json`, son pied
  porte « masqué par : surcharge du projet » ou « masqué par : options de claude ». **Pas de nouvelle maquette** : une
  ligne de texte en pied de menu (état cliquable déjà dessiné par `docs/mockup/v6.9.0/ui/team_card__modele_effort.html`).

## Critères d'Acceptation

- [ ] #439 : `TestKubeconfigManquant275` sans réseau sortant, en moins de 5 s ; `commands.test` porte `-timeout 30m` ;
  la suite `ui/desktop` ne tombe plus au timeout par défaut.
- [ ] #452 : `go test ./ui/desktop -run TestCertify246HolderAdmitted -count=10` et
  `go test ./ui/desktop -shuffle=on -count=3` verts.
- [ ] #453 : plus de WARN `backend.companion.error` « namespace et pvc obligatoires » au démarrage du launcher QUALIF
  (admin et `ccoupel`).
- [ ] #450 :
  - clic, sélection et molette fonctionnent dans tous les panes de la coque web (leader et teammates), case
    « désactiver la souris » décochée ;
  - case cochée : la souris reste coupée dans claude ;
  - toutes les bordures se redimensionnent ;
  - un redimensionnement manuel n'est pas défait au tour suivant tant que l'organisation ne change pas.
- [ ] #440 :
  - marqueur de migration écrit en temporaire puis `mv` (jamais perdu sur disque plein) ;
  - échec d'écriture de `phase` signalé sur stderr ;
  - effet masquant de `execUIDFallbackForTests` documenté dans le test I1.
- [ ] #455 (M1 B) :
  - double-clic sur un teammate inactif sans choix manuel → forcé visible, œil ouvert entre la pastille et le nom ;
  - second double-clic → état normal (calculé), œil retiré ;
  - le double-clic ne cache plus jamais un teammate ; un choix `h` déjà posé est lu comme normal ;
  - refus sur un projet au masquage désactivé et sur un teammate actif (P3) ; lever un forçage n'est jamais refusé ;
  - seul le teammate double-cliqué est concerné ; simple clic inchangé ; coque tmux : `◉` + « forcé visible ».
- [ ] #451 :
  - défaut du compte et surcharge par projet appliqués au lancement suivant ;
  - sans réglage, la commande de claude est identique à aujourd'hui (aucun `--model`/`--effort`) ;
  - valeurs effectives et leur source visibles (M2) ;
  - mode poste et mode serveur ;
  - T15 (P6) : via `coupel.net` (mode `proxy`), un **admin comme un utilisateur** ouvre le menu « modèle · effort »
    d'un teammate depuis la carte Team. Le choix est écrit dans le compagnon du projet de l'identité et appliqué au
    prochain spawn (⟳ tant que le teammate tourne) ;
  - T15 : `access.deny` ne contient plus `teamAgentSet` ; plus d'infobulle « réglage réservé à la fenêtre native » ;
  - T15 : projet du poste ouvert : les efforts incompatibles avec le modèle sont grisés (`teamHead.modelEfforts` rempli) ;
  - T15 (P7) : ligne leader = valeur effective (M2 A). Avec une surcharge projet ou un `--model`/`--effort` dans
    `CLAUDE_OPTIONS`, le menu du leader porte en pied « masqué par : … » ; sans source prioritaire, pas de mention.

## Composants Impactés

- **Backend (Go)** :
  - `core` : `panevis.go`, `team.go`, `start.go`, `userctr.go`, `userresume.go`, `userconf.go`, `confmodel.go`,
    `effect.go`, `config.go`/`conflite.go`, `projectsettings.go`, `userdiscover.go`, `userbootstrap.go`,
    `userghinject.go` (selon le diagnostic de #450) ;
  - `ui/desktop` : `projterm.go`, `userterm.go`, `cards.go`, `usercards.go`, `app.go`, `userprojects.go`, tests ;
  - `ui/tmux/state.go`.
- **Frontend** : `ng2/ui/desktop/frontend/app.js` (carte Team, `borders`/`paneBorder`), `settings.js` (Mes paramètres,
  réglages du projet).
- **Config / infra** :
  - `deploy/helm/claude-launcher/Chart.yaml` (version) ;
  - `.claude/project-config.json` `commands.test` ;
  - `backends.json` admin/`ccoupel` sur QUALIF (#453).
- **Database** : aucune.

## Tâches

### LOT-1 : Validation fiable (NR stable, QUALIF sans refus de backend)
1. [ ] Version du chart alignée sur le milestone (prérequis CI)
   - Fichier(s) : `deploy/helm/claude-launcher/Chart.yaml`
   - `version: 8.4.0` / `appVersion: "v8.4.0"` ; `scripts/ci.sh` vert sur `milestone/v8.4.0` (après le renommage par `deployer`).
2. [ ] #439 — test sans réseau et timeout des suites
   - Fichier(s) : `ng2/ui/desktop/secretmissing275_dev_test.go` (et `userbackend_s257_test.go` si `ub257Kube` évolue),
     `.claude/project-config.json` (`commands.test` → `cd ng2 && go test -timeout 30m ./...`),
     `ng2/docs/tests.md` (rappel 30 m sans `-race`, 45 m avec)
   - Remplacer `https://93.184.216.34:6443` par une adresse locale refusée (`127.0.0.1`, port fermé obtenu par écoute
     puis fermeture) ; vérifier que le test exerce toujours « kubeconfig manquant » (le refus doit précéder toute
     connexion).
   - CI : C12, la CI ne lance pas `go test`. Rien à changer dans les workflows ; le noter dans le rapport.
3. [ ] #452 — `TestCertify246HolderAdmitted` indépendant de l'ordre
   - Fichier(s) : `ng2/ui/desktop/certify246_test.go` (+ `newS261Web` si l'état partagé vient de là)
   - Trouver l'état amorcé par un test précédent (index des logins, cache d'identité, variable de paquet), l'isoler dans
     `newCert246` ; quarantaine (`t.Skip` avec renvoi à #452) seulement si le correctif n'aboutit pas dans le lot.
4. [ ] #453 — backend k8s admin QUALIF (P2 : config, aucun code)
   - Fichier(s) : `backends.json` de l'admin et de `ccoupel` sur QUALIF (hors dépôt)
   - Ajouter `pvc: claude-projects-qualif` (sauvegarde dans `PRIVATE/QUALIF/` avant modification) ; vérification
     au redémarrage du launcher QUALIF : plus de WARN.

### LOT-3 : Souris opérante dans la coque web
5. [ ] #450 — diagnostic sur instance réelle (QUALIF ou poste)
   - Relever pour le pane leader et un teammate :
     - `tmux show-environment` (session et global) : présence de `CLAUDE_CODE_DISABLE_MOUSE` ;
     - `display -p '#{mouse_any_flag} #{mouse_sgr_flag} #{mouse_button_flag}'` ;
     - environnement du processus claude (`/proc/<pid>/environ`) ;
     - organisation (`LAYOUT_MODE`) et zoom.
   - Hypothèses (rapport d'exploration) :
     - H1 : `CLAUDE_CODE_DISABLE_MOUSE=1` resté dans l'environnement tmux du conteneur. `userSetSessionEnv` pose mais ne
       retire jamais ; le défaut est vrai ; claude ne demande alors pas le suivi souris.
     - H2 : `fixScaledMouse` en vue réduite.
     - H3 : chemin de détection de la bordure leader↔teammate (`.panes` contre `.phead` selon l'organisation).
     - H4 : `arrange()` réimpose `select-layout` à chaque changement d'activité et défait le redimensionnement.
   - Livrable : cause prouvée dans le handoff, avant correctif.
6. [ ] #450 — correctif environnement (si H1)
   - Fichier(s) : `ng2/core/userghinject.go`, `ng2/core/userctr.go` (`userSetSessionEnv`), parité avec
     `SyncSettingsEnv` (`settingsenv.go`) : `set-environment -r` des variables du launcher abandonnées ; tests
     `userconf281_merge_test.go`, `userterm_t4_test.go`.
7. [ ] #450 — correctif bordures et souris côté web
   - Fichier(s) : `ng2/ui/desktop/frontend/app.js` (`borders` 2194-2227, `paneBorder` 2390-2403, `fixScaledMouse`
     378-401), `ng2/ui/desktop/projterm.go` (déclencheurs d'`arrange` 1084-1133 : ne pas réimposer le layout sur simple
     changement d'activité après un redimensionnement manuel, ou mémoriser la taille choisie)
   - Tests : `seed_test.go` (`TestPaneBorderDragAndMouse` : couvrir les deux organisations).

### LOT-2 : Script de démarrage robuste
8. [ ] #440 — 3 mineurs
   - Fichier(s) : `ng2/core/userbootstrap.go` (l.65 et l.129 : écrire `"$M.tmp"` puis `mv -f` ; l.122 `clphase` : en
     cas d'échec, une ligne sur stderr, sans `2>/dev/null` muet), `ng2/core/main_env_test.go` (commentaire du test I1 sur
     `execUIDFallbackForTests`, pas de `t.Parallel()`)
   - Les infos sécurité I3, I4, I5 et les résidus de l'annexe restent sans action (hors périmètre, rappel dans le handoff).

### LOT-4 : Visibilité forcée d'un teammate (carte Team)
9. [ ] #455 backend — cycle normal → forcé visible → normal et champ `forced`
   - Fichier(s) : `ng2/core/panevis.go` (`ToggleChoice`/`TogglePane` : entrée présente → retrait, sinon `s` ; `h` jamais posé, entrée `h` existante ignorée et retirée ; `DecidePaneVis` ignore `h`), `ng2/core/team.go`
     (`TeamLine.Forced`), `ng2/ui/desktop/cards.go`, `usercards.go`, `app.go` (JSON `forced`), `projterm.go:1226`,
     `userprojects.go:708` (refus P3 conservé pour poser `s`)
   - Contrat : `desktop-dispatch.md` « v8.4.0 — visibilité forcée », `tmux-options.md`.
10. [ ] #455 coque tmux
    - Fichier(s) : `ng2/ui/tmux/state.go` (`teamState` : « forcé visible » en fin de ligne, marque `◉` avant le nom — M1 B)
11. [ ] #455 frontend — œil de ligne
    - Fichier(s) : `ng2/ui/desktop/frontend/app.js` (lignes 1099-1124 : colonne œil entre `mark` et `n`, `EYE_OPEN` seul,
      infobulle « forcé visible — double-clic : reprendre l'état normal (…) »), `style.css` (grille `.tr`)
    - Selon `_work/mockup/v8.4.0/ui/team_card__visibilite_forcee.html`.

### LOT-5 : Modèle et effort de Claude par défaut (compte, projet)
12. [ ] #451 backend — réglages et calcul de la valeur effective
    - Fichier(s) :
      - `ng2/core/userconf.go` (liste blanche, mapping) ;
      - `confmodel.go` (champs, validation par liste fermée) ;
      - `effect.go` (`project`) ;
      - `config.go`/`conflite.go` (clés admin `CLAUDE_MODEL`, `CLAUDE_EFFORT`, `PROJECT_MODELS`, `PROJECT_EFFORTS`) ;
      - `projectsettings.go` (`setProjectArray`) ;
      - `userdiscover.go` (`ProjectMeta.Model`/`Effort`) ;
      - `modelefforts.go` (réutilisé) ;
      - nouvelle fonction `core.EffectiveLaunch(cfg, proj, settingsJSON, claudeOptions)` → `{model, modelSrc, effort,
        effortSrc}`, unique pour les deux modes.
    - `projectSettings`/`projectApply` (`ui/desktop/spaces.go`, `userprojects.go`) : `model`, `effort`, `effective`.
13. [ ] #451 backend — application au lancement
    - Fichier(s) : `ng2/core/start.go:84`, `userctr.go:575` (`UserStartCommandWith`), `userresume.go:111`,
      `ui/desktop/userhost.go:584`
    - Ajout de `--model`/`--effort` seulement pour les sources `project`/`account` ; détection d'un `--model`/`--effort`
      déjà présent dans `CLAUDE_OPTIONS` (formes `--model x` et `--model=x`) ;
    - lecture de `.claude/settings.json` du projet (`model`, `effortLevel`) : sur le poste en direct, en serveur via le
      compagnon (instantané existant si disponible) ;
    - `teamHead.launch` dans les cartes.
14. [ ] #451 frontend — écrans
    - Fichier(s) : `ng2/ui/desktop/frontend/settings.js` (`ST_COMMON_KEYS`, page Launcher l.1736, réglages du projet),
      `app.js` (ligne leader de la carte Team et infobulle de la source — M2 A)
    - Selon `_work/mockup/v8.4.0/ui/config_ui__modele_effort_defaut.html` ; efforts incompatibles grisés (table #250).
15. [ ] #451 — déblocage du réglage modèle/effort des teammates en accès web (#250 ; P6, P7)
    - Contexte : `_work/reports/lot5-model-effort-teammate.md`. Le serveur accepte déjà `teamAgentSet` à distance
      (`ui/desktop/userprojects.go:717`, `teamAgentSetUser`), mais le client grise la cellule et `access.deny` liste
      encore la méthode.
    - Backend (dev-backend) :
      - `ng2/core/auth.go:265` : `teamAgentSet` passe de `ClassProxyDenied` à `ClassProject` (ajout à la liste
        l. 251-255) ; `access.deny` ne le contient plus en mode `proxy` ;
      - `ng2/ui/desktop/usercards.go:43` : `TeamHead.ModelEfforts` = `core.ModelEffortsTable()` au lieu de `{}`.
        Projet `host` ouvert (l. 99-100, `pushTeamNow` l. 141-143) : la table est conservée ;
      - `teamHead.launch` (T13) doit être disponible pour la ligne leader. `teamAgentSet` sur `teamleader` : la
        réponse porte `masked: {model: "options"|"project"|"", effort: …}` quand la source effective du lancement
        (`EffectiveLaunch`) est prioritaire sur `settings`, et la `note` le dit ;
      - aucun contrôle `c.Remote` ajouté dans `teamAgentSetUser` (P6).
    - Frontend (dev-frontend) :
      - `ng2/ui/desktop/frontend/app.js` `teamCellView` : branche `remote` supprimée ; la cellule n'est non cliquable
        que si `r1Denied('teamAgentSet')` (piloté par `access.deny`) ou si `editable` est faux. `TEAM_REMOTE_TIP`
        retiré ; `clientRemote` ne sert plus à la carte Team (`clientInfo.remote` reste servi) ;
      - ligne leader (P7) : texte = `teamHead.launch` si `modelSrc`/`effortSrc` ≠ `none` (sinon valeur résolue
        actuelle), infobulle = source (M2 A) ; `teamMenuView` du leader : ligne de pied « masqué par : surcharge du
        projet » ou « masqué par : options de claude » si `teamHead.launch.*Src` ∈ {`project`, `options`} ;
      - `ng2/ui/desktop/testdata/team_menu.js` aligné (fonctions pures extraites par le test node).
    - Tests (test-writer, puis dev) :
      - `ui/desktop/team250_web_test.go` : les cas distants (LAN, hôte public, en-têtes de proxy, mode `proxy`)
        passent de « refusé `remote:true` » à « écrit » ; `clientInfo.remote` reste vrai ;
      - `ui/desktop/auth172_test.go` / `auth172_web_test.go` / `core/auth172_test.go` : liste `deny` du mode
        `proxy` sans `teamAgentSet`, classement `ClassProject` ;
      - `ui/desktop/team250_test.go` : `teamHead.modelEfforts` non vide pour un projet `host` ouvert ;
      - test node `team_menu.js` : `teamCellView` cliquable en distant, non cliquable si `deny` contient
        `teamAgentSet` ; pied « masqué par » du leader selon `launch.*Src` ;
      - procédure QA (QUALIF, `coupel.net`) : admin et utilisateur règlent un teammate, compagnon écrit dans le
        projet de l'identité, ⟳ affiché ; leader avec surcharge projet → « masqué par ».
    - Contrats : `[CHANGED]` non BREAKING, déjà rédigés (section « Contrats API », entrée `[20261226]`).

## Arbre d'Exécution DEV

> Un lot à la fois, dans l'ordre (verrou CDP). Dans chaque lot, les batches s'enchaînent ; dans un batch, les ordres
> partent dans le même tour.

### LOT-1
#### Batch 0 — avant tout
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| infra | T1 version du chart `8.4.0` ; T4 `pvc` du backend admin/`ccoupel` QUALIF | `deploy/helm/claude-launcher/Chart.yaml`, `backends.json` QUALIF |
#### Batch 1 — parallèle
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| dev-backend | T2 #439 (test sans réseau, `commands.test`, doc) puis T3 #452 (isolation de `newCert246`) | `ui/desktop/secretmissing275_dev_test.go`, `certify246_test.go`, `.claude/project-config.json`, `docs/tests.md` |
| test-writer | Procédure QA : commandes de vérification de #439 et #452 (`-count=10`, `-shuffle=on -count=3`), contrôle de l'absence de WARN #453 au démarrage QUALIF | `tests/procedures/` |

### LOT-3
#### Batch 1 — diagnostic + tests
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| dev-backend | T5 diagnostic sur instance réelle, **deux organisations (leader à gauche et en haut) et vue réduite** (P5) → cause prouvée (handoff) | — |
| test-writer | Scénarios souris (clic, sélection, molette, leader/teammates, case cochée/décochée) et bordures (deux organisations, persistance après changement d'activité), à partir des critères d'acceptation | `tests/procedures/`, `ui/desktop/seed_test.go` |
#### Batch 2 — correctifs (déblocage : cause prouvée)
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| dev-backend | T6 (si H1) + partie Go de T7 (`arrange`) | `core/userghinject.go`, `core/userctr.go`, `ui/desktop/projterm.go` |
| dev-frontend | Partie JS de T7 (`borders`, `paneBorder`, `fixScaledMouse`) | `ui/desktop/frontend/app.js` |

### LOT-2
#### Batch 1 — parallèle
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| dev-backend | T8 #440 | `core/userbootstrap.go`, `core/main_env_test.go` |
| test-writer | Test du marqueur (écriture temporaire puis `mv`, échec simulé) et de la ligne stderr de `clphase` | `core/` (tests) |

### LOT-4
#### Batch 1 — parallèle (le contrat fixe l'interface ; le frontend peut partir sur `forced`)
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| dev-backend | T9 + T10 | `core/panevis.go`, `core/team.go`, `ui/desktop/cards.go`, `usercards.go`, `ui/tmux/state.go` |
| dev-frontend | T11 (M1 B) | `ui/desktop/frontend/app.js`, `style.css` |
| test-writer | Tests du cycle (`core`), du JSON `forced`, de la coque ; scénarios QA depuis M1 | `core/`, `ui/desktop/`, `ui/tmux/`, `tests/procedures/` |

### LOT-5
#### Batch 1 — parallèle
| Agent | Tâche | Fichiers clés |
|-------|-------|--------------|
| dev-backend | T12 puis T13, puis partie Go de T15 (`auth.go`, `usercards.go`, `masked` de `teamAgentSet`) | `core/userconf.go`, `confmodel.go`, `config.go`, `projectsettings.go`, `userdiscover.go`, `start.go`, `userctr.go`, `userresume.go`, `core/auth.go`, `ui/desktop/usercards.go`, `ui/desktop/userprojects.go` |
| dev-frontend | T14 (M2 A) puis T15 (cellule cliquable en distant, ligne leader, pied « masqué par »), sur le contrat | `ui/desktop/frontend/settings.js`, `app.js`, `ui/desktop/testdata/team_menu.js` |
| test-writer | Tests de priorité (table des 5 sources × modèle/effort), de validation (valeur hors liste, injection dans la commande), « sans réglage = commande inchangée » ; T15 : cas distants de `teamAgentSet` (refus → écriture), liste `deny` du mode `proxy`, `modelEfforts` d'un projet `host` ouvert ; scénarios QA depuis M2 et T15 | `core/`, `ui/desktop/`, `tests/procedures/` |

## Lots

| Lot | Issues | Objectif | Dépend de |
|-----|--------|----------|-----------|
| LOT-1 | #439, #452, #453 | Validation fiable : NR stable, QUALIF sans refus de backend | aucun |
| LOT-2 | #440 | Script de démarrage robuste | aucun |
| LOT-3 | #450 | Souris opérante dans la coque web | aucun |
| LOT-4 | #455 | Visibilité forcée d'un teammate (carte Team) | aucun |
| LOT-5 | #451 | Modèle et effort de Claude par défaut (compte, projet) | aucun |

- Aucune dépendance fonctionnelle entre lots. L'ordre suit la valeur et l'urgence.
  - LOT-1 d'abord : la NR fiable sert à tous les lots suivants, et la CI est débloquée par le chart.
  - Les évolutions sont en dernier : elles se reportent sans rien défaire si l'on doit écourter le milestone.
- LOT-1 réunit #453 (configuration) et deux corrections de tests sous un seul sujet, « environnement de validation
  fiable ». Alternative possible : #453 seul en LOT-1 bis. Non retenue : un cycle QUALIF de plus pour une ligne de
  config.
- Validation humaine (`VALID-HUMAINE`) recommandée sur #450, #455, #451 (effets visibles). LOT-1 et LOT-2 sont
  techniques : GATE LOT sans test utilisateur.

## Tests Requis

> Plan de tests : `context/TEST_PLAN.md` section 15. Écrits par test-writer (nature `feature`).

- [ ] Tests unitaires :
  - cycle `@cl_panevis` (#455) ;
  - `EffectiveLaunch` (priorités, sources, validation) et construction de commande (#451) ;
  - marqueur et `clphase` (#440).
- [ ] Tests d'intégration :
  - `teamToggle` et `cards.team[].forced` (poste et serveur) ;
  - `projectSettings`/`projectApply` `model`/`effort` ;
  - retrait des variables d'environnement abandonnées de la session tmux (#450, si H1) ;
  - `resizePane` dans les deux organisations.
- [ ] Tests E2E / procédures QA :
  - souris et bordures dans la coque web (#450, QUALIF, manuel) ;
  - carte Team (#455) ;
  - réglages modèle et effort, puis lancement réel d'un projet et vérification de la commande de claude (#451).
- Composants touchés (`testing.components`) : `core`, `ui-desktop`, `ui-tmux`.
- Tests `smoke` / `critical` à prévoir : `critical` = « sans réglage, la commande de claude est inchangée » (#451)
  et « la case souris cochée coupe la souris » (#450).
- `test_scopes` optionnels :
  - `security` sur le **LOT-5** : une valeur de réglage est tapée dans le shell du projet (`--model`/`--effort`).
    Préoccupation `remote-access` : un utilisateur serveur ne doit pas injecter d'argument. T15 : `teamAgentSet`
    désormais permis à distance (P6) — vérifier le confinement de l'écriture (registre, nom, lien symbolique, projet de
    l'identité). L'audit complet du milestone reste automatique à la dernière unité.
  - Pas de `perf`.

## Risques et Mitigations

| Risque | Probabilité | Impact | Mitigation |
|--------|-------------|--------|------------|
| Cause de #450 non reproduite hors de l'instance de l'utilisateur | Moyen | Élevé | Diagnostic en tête du LOT-3 sur instance réelle (QUALIF), deux organisations et vue réduite (P5) ; pas de correctif « à l'aveugle » |
| Le correctif `arrange` (#450) casse l'organisation automatique (layout153, layout_left) | Moyen | Moyen | Tests `layout153_test.go`, `layout_left_tmux_test.go` en NR ; réimposition conservée sur changement d'organisation ou de taille |
| #451 : `--model` du launcher écrase un réglage du dépôt | Faible | Moyen | Priorité P4 : `settings.json` du projet avant le compte ; source affichée |
| #451 : injection d'argument via la valeur tapée dans le shell | Faible | Élevé | Liste fermée (`[a-z]`), validation avant écriture et au lancement ; scope `security` |
| #451 : lecture de `settings.json` du projet en mode serveur coûteuse (exec compagnon) | Moyen | Faible | Réutiliser l'instantané compagnon existant ; à défaut, source `settings` lue au lancement seulement |
| T15 : le refus distant de `teamAgentSet` levé ouvre une écriture à un client web hors boucle locale (mode `none`/`token` sur un LAN) | Faible | Moyen | Décision P6 : même classe que `projectApply`, déjà permis à distance. L'écriture reste confinée à `.claude/agents/` et `settings.json` du projet de l'identité (registre, motif de nom, lien symbolique refusé, inchangés). Scope `security` du LOT-5 étendu à `teamAgentSet` |
| T15 : choix du menu du leader sans effet (source prioritaire) | Moyen | Faible | Décision P7 : valeur effective sur la ligne, « masqué par : … » en pied de menu et dans la `note` de la réponse |
| #452 : état partagé introuvable rapidement | Faible | Faible | Quarantaine `t.Skip` + issue gardée ouverte (prévu par l'issue) |
| Chart.yaml non aligné → CI rouge dès le premier push | Certain si oublié | Moyen | T1 en Batch 0 du LOT-1 |
| Renommage du milestone (P1) mal propagé (branche, milestone GitHub, version, chart) | Faible | Moyen | Fait par `deployer` avant tout ordre DEV ; T1 contrôle le chart |
| #455 : un utilisateur habitué au « caché à la main » par double-clic le perd | Moyen | Faible | Décision M1 B assumée ; dite dans le CHANGELOG et les release notes |

## Cadrage du milestone

> Règles : `context/MILESTONE_CADRAGE.md`. Intensité de départ reçue : complet — plus de 5 issues.

| Option | Valeur | Justification |
|--------|--------|-----------------------------|
| intensite | complet | 7 issues, 2 évolutions avec contrats `[NEW]` et changement de la commande de lancement |
| test_writer | true | Contrats modifiés (`teamToggle`, `projectSettings`/`projectApply`, `cards`) et nouvelles clés de configuration |
| review | true | #451 touche la ligne de commande tapée dans le shell du projet (risque d'injection) et la configuration partagée poste/serveur ; #450 touche l'environnement des sessions |
| qualif | true | QUALIF disponible ; #450 et #453 ne se vérifient que sur une instance réelle |
| doc | agent | CHANGELOG, release notes, `docs/tests.md`, aide des nouveaux réglages |

- Team :
  - `dev-backend` : toutes les tâches Go, dont le diagnostic #450 ;
  - `dev-frontend` : `app.js` et `settings.js` (#450 bordures, #455, #451) ;
  - `test-writer` ;
  - `code-reviewer` ;
  - `qa` ;
  - `doc-updater`.
  - Ponctuels : `infra` pour le LOT-1 Batch 0 (chart, `backends.json` QUALIF) ; `security` pour le scope du LOT-5.

## Parallélisation Review/QA

- qa_parallelizable: true
- Justification : lots de taille modeste et sans architecture partagée. Seul LOT-5 touche une zone sensible
  (commande de lancement) ; pour lui, on peut passer à `false` au moment du dispatch si la review relève un risque.

## Estimation

- Complexité : Moyenne (LOT-1 et LOT-2 faibles ; LOT-3 incertain, faute de cause prouvée ; LOT-5 le plus large)
- Nombre de fichiers : ~40 (dont ~18 de tests) — T15 ajoute ~½ journée au LOT-5

## Notes

- Règle CLAUDE.md « jamais de commit après un tag de release » : aucun commit prévu sur `v8.3.0` ; tout part de la
  branche milestone.
- #439 et #440 portent déjà `PLANNING` : le label `LOT-N` s'ajoute.
- Contrats non commités ; maquettes retenues dans `_work/mockup/v8.4.0/ui/` (le teamleader les commite dans
  `docs/mockup/v8.4.0/ui/` et met à jour `INDEX.md` / `DECISIONS.md`).
- Teammates et `--model` (#451) : le défaut ne s'applique qu'à la session du teamleader. Les teammates gardent le
  modèle de leur frontmatter (#250) ou l'héritage propre à Claude Code. À dire dans l'aide du réglage.
