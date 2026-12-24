# Tests

> Autres guides : [Installation et lancement](installation.md) · [Configuration et projets en conteneur](configuration.md) · [Launcher Windows natif](windows.md) · [Déploiement dans un cluster Kubernetes](kubernetes.md) · [Interface](interface.md) · [Versions, mises à jour et template](versions.md) · [Architecture](architecture.md) · [Dépannage](depannage.md). Vue d'ensemble : [README](../README.md).

**Sommaire**

- [Tests](#tests)

---

## Tests

`go test ./...` : comparaison de versions, resynchronisation de `init-project.md`, mise en page
(géométrie, somme de contrôle, ordre MRU, teintes comparées au bash v3), reprise après crash
(encodage des chemins, dernière conversation, team, teams épargnées), et une sonde
`inotify` qui s'ignore sur `9p`. Variables de test : `CL_ROOTS` (racines factices),
`CL_CLAUDE_BIN` (faux `claude`), `CL_HUB`, `CL_INNER_SOCKET`, `CL_OUTER_SOCKET`, `CL_SCRIPT`,
`CL_RAW_BASE` (serveur de fichiers bruts), `CL_API_BASE` (API GitHub), `CL_RELEASE_BASE`
(fichiers de release), `CL_FAKE_LATEST_TPL`, `CL_FAKE_LATEST_LAUNCHER`, `CL_FAKE_TPL_RELEASED`,
`XDG_CACHE_HOME`.

`scripts/ci.sh` (la CI) lance `go test -race ./...` sous Linux : il exige un compilateur C (`gcc`, cgo) et s'arrête avec un
message explicite s'il manque (`apt install gcc` / `dnf install gcc`). Il contrôle aussi la syntaxe du JS du frontend
(`node --check` sur `ng2/ui/desktop/frontend/*.js`, node requis). Il isole tmux : il crée un dossier dédié et court sous `/tmp` (en dur, `mktemp -d /tmp/clci.XXXXXX`,
indépendamment de `$TMPDIR` ; limite `sun_path` de 108 octets : le dossier du projet est trop long), et les tests
reçoivent ce dossier comme `TMUX_TMPDIR` et `TMPDIR`. Le script échoue si un socket de test `cl-*` reste dans ce dossier,
ou si un socket de test tombe dans `/tmp/tmux-<uid>` (garde limitée aux préfixes produits par les tests seulement :
`cl-test-*`, `cl-e2e-*`, `cl-ansible-secagent-*`, `cl-desk-{test,paste,seed,size,vis,r158}-*` ; les sessions du launcher
réel `cl`, `cl-hidden` et le serveur `claude-desk-ng2` sont ignorés), ou si un `index.lock` subsiste dans le dépôt après les tests (un git concurrent bref est toléré ; le verrou est celui de
`git rev-parse --git-path index.lock`, valable en worktree). Les lectures git du launcher ne prennent plus de verrou (`GIT_OPTIONAL_LOCKS=0`) et n'exécutent plus
`git describe --dirty` : le suffixe `-dirty` vient de `git status --porcelain`.

Tests de la v7.1.0 D6 (parité admin du jeton claude, #286) : coffre par compte admin (`admins/<compte>/vault/_claude/`), source
(jeton collé, puis identifiants du hub, puis rien), plafonds de vérification 6/min par compte et 30/min global (429 nommé sans
appel), `USAGE_REFRESH_SEC` ≥ 60 s, injection `CLAUDE_CODE_OAUTH_TOKEN` par stdin dans les sessions conteneur de l'admin seulement.

Tests de la v7.1.0 LOT-4 (#284, #286) : `/files/<identité>/…` (exact puis sans casse, ambiguïté `404`, autre espace `403`, `_admin`,
anciennes formes en `301` construites par le launcher, segment `__` refusé, traversée refusée) ; hook `SessionStart` fusionné sans
écraser les réglages ; jeton `setup-token` (vérification 200/401/403, coffre `0600`, canari sur toutes les sorties) ; consommation
par utilisateur (cache, recul sur 429, ancien jeton, bandeaux, plafond des dépôts) ; `CLAUDE_CODE_OAUTH_TOKEN` par stdin.

Tests de la v7.1.0 LOT-3.3 cycle 3 (#281, #285) : espaces « Mes paramètres » / « Administration » (onglet absent pour un utilisateur,
rail par rôle, Launcher scindé coïncidant avec la liste blanche du serveur) ; pools de l'utilisateur (isolement, unicité, question,
trace, refus de bout en bout, plafonds 10 et 5, quota) ; `env:` du projet (priorité, refus, stdin, export quoté, aperçu d'origine) ;
`gh` du bootstrap (échec et nouvel essai après 15 min) ; `access.deny` de l'administrateur inchangé. Les tests sont rouges d'abord.

Tests de la v7.1.0 LOT-3.3 cycle 2 (#281) : configuration filtrée (clés hors liste refusées, rubriques réservées absentes, client
test sur la page Launcher et Conteneurs), isolement (aucun chemin de l'utilisateur ne lit la configuration de l'administrateur),
cohérence des niveaux (image retirée, `defaults.backend`, bornes), `EXTRA_ENVS` (stdin, noms réservés, `$`), `CLAUDE_OPTIONS`
(caractères admis), reprise de session (cas hostiles et limites), repli tmux, `CTR_STOP_ON_EXIT` sur absence de session certaine.

Tests de la v7.1.0 LOT-3.3 (#281) : canari du jeton OAuth (absent de l'arbre `users/`, de l'audit, des journaux, de `argv`,
des URL factices et des réponses HTTP ; présent seulement dans le stdin de l'exec) ; capture de `X-Forwarded-Access-Token`
(6 cas : drapeau off, hors proxy, deux valeurs, admin, `admin@local`, utilisateur) ; PAT contre un GitHub factice (200, 401,
expiration, coffre `0600`, lien refusé) ; `setup-git` (idempotence, marqueur, retrait ciblé, `gh` absent, `.gitconfig` sans
canari) ; milestones REST factices ; connexion et consommation (exec factice). Rendu du chart `auth.passAccessToken` à
`true` et à `false`. Les tests partagent des compteurs de faux serveur et des cadences lues en atomique : la course entre un
test et la boucle d'un test précédent est corrigée (`go test -race` vert).

Bornes de charge de `scripts/ci.sh` (pour un pod de CI à mémoire limitée) : `CI_GOMAXPROCS` (défaut 6, `GOMAXPROCS` du
script), `GOMEMLIMIT` (défaut 2GiB) et `CI_TEST_P` (défaut 3, entier ≥ 1, parallélisme des tests ; valeur invalide = échec immédiat).

Durée de la CI : `scripts/ci.sh` tient en moins de 60 s hors étape image (moyenne de trois passes : 56 s
sur le conteneur de développement, contre 119 s avant les attentes sur évènement de `ui/desktop`). Le chemin critique est
`go test -race` de `ui/desktop` (~48 s) ; `go vet`, la compilation croisée Windows et `govulncheck` prennent quelques secondes
chacun. L'étape image (LOT-4) aura son propre budget. Procédure de mesure par étape :
`tests/procedures/ci/ci-60s-179/mesure-ci-60s.md`. Marge faible (~4 s) : une machine plus chargée peut dépasser 60 s.

Interface native (`ui/desktop`) : décodeur du mode contrôle de tmux (séquence réelle de tmux 3.6,
`%output` en octal, layouts, UTF-8 coupé), état et légende des cartes, appels, et un projet sur
l'hôte dans un tmux de test (ouverture, saisie, team de 7 rangée en 3 lignes, teintes,
détachement) ; `CL_DESK_SOCKET` choisit le tmux local de test, `CL_DESKTOP_TOKEN` fixe le jeton du
mode web. Bout en bout sur un vrai backend avec les variables des e2e de `core` :
`CL_E2E_POOL=<racine>,tcp://…` (docker, premier serveur) et `CL_E2E_K8S=…` (`TestE2EDesktopContainer` :
ouverture en conteneur, attache en mode contrôle, saisie dans le leader, fermeture).

`docs/maquette.html` est la maquette interactive d'origine de l'interface.

### Règles d'écriture des tests (RETEX v7.0.0 à v7.2.0)

- **Windows** : un test réservé à Unix porte `unixOnly`. Les chemins de test se construisent avec `filepath.Join` (séparateurs
  natifs) ; les chemins **dans un pod** restent POSIX (`path`, pas `filepath`).
- **Racine temporaire** : canonisée (`EvalSymlinks` ; le nom court 8.3 de Windows est résolu). Une erreur d'`EvalSymlinks`
  fait échouer le test (`Fatalf`), jamais un `Skip`.
- **Attentes** : sur un événement, ou à échéance avec le dernier état dans le message d'échec. **Aucun `sleep` fixe.**
- **Avant tout DONE dev** : dans `ng2/`, `GOOS=windows go vet ./...` puis `go test -race -count=1 ./...` complets (pas
  seulement les paquets touchés). La CI Windows ne se voit pas en local : ce contrôle est le seul filet avant la CI.
- **Délai des suites lourdes** : la suite `ui/desktop` dépasse 10 min (défaut de `go test`) ; lancer avec `-timeout 30m` sans
  `-race` (c'est `commands.test`) et `-timeout 45m` avec `-race` (RETEX v8.3.0, #439), sinon le run est tué sans résultat.
- **RED séparé** : un test écrit avant le code est vu rouge, avec son message d'échec, avant le correctif. Certains lots
  de la v8.2.1 n'avaient pas ce RED séparé (RETEX v8.2.1).
- **Sonde discriminante** : une sonde doit échouer sur le comportement fautif avant le correctif. En v8.2.1, des sondes
  ne discriminaient pas et ont dû être renforcées après coup.
- **QA Chrome et QUALIF** : une QA Chrome exige un projet template dans l'espace testé, sinon elle est N/T (RETEX v8.2.1).
  Une QUALIF peut masquer un bug d'état : l'espace de test doit avoir des projets et un `backends.yaml` plateforme comme
  la PROD (RETEX v8.1.x : le bug d'un flux admin n'apparaissait pas en QUALIF).
- **Aucun test n'atteint un service externe réel** (garde CI `DisableExternalNetworkForTests`) ; les serveurs tmux de test
  sont tués et leur socket supprimé ; chemins de socket courts.
- **Garde de `scripts/ci.sh` fail-closed avec canari** : un contrôle qui ne voit rien doit échouer, pas passer. Limites
  connues : formes YAML en flux, `.json` / `.md`, fichiers non suivis par git (confort, pas garantie).
