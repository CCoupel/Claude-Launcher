# Contrat — méthodes `Dispatch` de l'interface native

> **[CHANGED v8.2.0, #408]** Les fichiers `backends.yaml` / `env.yaml` cités ici sont désormais des fichiers **logiques** : écrits en JSON (`backends.json`, `env.json`), lus en JSON, sinon convertis depuis le YAML. Règles : `config-json.md`.

> **[v8.1.0]** Section « v8.1.0 » en fin de fichier : état d'interface **par navigateur** (cookie `cl_client`, #260),
> compteurs `limits` (#246), méthodes `account*` et `projectClaudeToken*` (renvois vers `accounts.md` et
> `user-backends.md`).

> **[v8.0.0 — PRÉVAUT]** `contracts/v8-regle-unique.md` remplace toute distinction admin / utilisateur de ce contrat :
> une seule pile pour toutes les identités (`github-<id>`, `local-admin`, `local-<utilisateur>`), l'admin = identité +
> capacités, `_admin` supprimé. Méthodes de projet : une implémentation commune (formes de réponse de
> l'utilisateur v7.2.0) ; `teamAgentSet` devient commune ; `execApply` est retirée ; `backendStates.companion` et
> `backendCompanionRecreate` pour toutes les identités ; `claudeVisible` retiré (§5.1, §11 du contrat v8).

> Liaison frontend ↔ Go de `ng2/ui/desktop` : `App.Dispatch(method, args JSON) (résultat JSON, erreur)`, appelée par
> Wails (`Bridge.Call`) et par le mode `--web` (`POST /api/call`). Ce fichier ne décrit que les méthodes ajoutées ou
> modifiées à partir de v6.1.0. Le backend peut ajuster un champ pour une contrainte technique, en le notant dans
> `contracts/CHANGELOG.md`.

## v6.1.0 — LOT-2 : carte TEAM et panes cachés (#136)

### `cards` (évènement et réponse existants) — champ `team` **[CHANGED]**

Une ligne par teammate : chaque instance lancée, puis les teammates du template non démarrés.

```json
{ "name": "dev-backend", "tag": "v5.9.2", "companion": false, "model": "sonnet", "effort": "medium",
  "claude": "2.1.87", "pane": "%7", "started": true, "active": false, "hidden": true, "pinned": false,
  "idleLeft": 0 }
```

- `pane` : identifiant tmux, vide si non démarré. `hidden` : pane caché (mis de côté). `pinned` : visible fixé à la main.
- `idleLeft` : secondes avant masquage automatique (0 si sans objet).
- `count` est retiré (plus de regroupement par type).
- **[cycle 4] État du template** (ajoute à la ligne) : `"tplState": "ok"|"late"|""`, `"tplTarget": "v5.9.2"`,
  `"companionFile": "dev-backend.md"`. `tag` reste la version enregistrée de l'agent
  (`agents.registry[].tag`). `tplState` : `ok` = `tag` égal à `tplTarget` (● vert), `late` = différent (▲ orange),
  `""` = neutre (projet sans registre d'agents, `tag` ou cible inconnus). `tplTarget` : version cible (tag du
  template adopté par le launcher, `.template-version`), vide si inconnue (infobulle « version cible inconnue »).
  `companionFile` : fichier compagnon existant (`<nom>.md`, `generic.<nom>.md` pour une instance générique),
  vide s'il n'y en a pas ; `companion` (existant) vaut vrai dès qu'il y en a un (« + » devant le nom). Les
  teammates non démarrés portent les mêmes champs.

### `teamToggle` **[NEW]**

Arguments : `{ "path": "<projet>", "pane": "%7" }`.
Résultat : `{ "ok": true }` ou `{ "ok": false, "msg": "<raison affichée en pied de volet>" }` (teammate actif,
leader, lecture seule, projet fermé).

### Évènement `term` / `layout` **[inchangé]**

Un pane caché n'est plus dans la fenêtre : il disparaît de `layout.panes` (son terminal est libéré côté interface)
et y revient au retour (contenu recapturé).

## v6.1.0 — LOT-3.1 : configuration structurée, global (#118)

### `configModel` **[NEW]**

Arguments : `{ "kind": "backends.yaml" }` (plus tard `config.conf`, `env.yaml`, `project-env` avec `path`).
Résultat : `{ "path", "mtime", "exists", "problems": [ConfigProblem], "model": { … } }`.
`model` pour `backends.yaml` : `backends` (liste ordonnée : `name`, `type`, `context`, `host`, `hosts`, `pool`,
`engine`, `engine_host`, `shared`, `namespace`, `volumes`, `spread`, `pod`, `implicit`), `pools`
(`name`, `hosts`, `drain`, `usedBy`), `defaults` (`backend`, `image`, `browser_paths`, `browser_server`), `images`.

### `configApply` **[NEW]**

Arguments : `{ "kind", "path", "mtime", "changes": [ { "op": "set"|"delete"|"rename", "at": ["backends","srv1"],
"value": … } ] }`.
Effet : les changements sont appliqués au texte du fichier **en conservant commentaires et ordre**, puis le texte
passe par `ValidateConfig` et `SaveConfig` (mêmes règles, même contrôle de conflit, même copie `.bak`).
Résultat : identique à `configSave` — `{ "saved", "problems", "note", "mtime" }`, `{ "conflict", "mtime" }` ou
`{ "invalid", "problems" }`.

### `backendTest` **[NEW]**

Arguments : `{ "backend": { …champs du formulaire… } }` (backend non encore enregistré accepté).
Résultat : `{ "steps": [ { "label": "outil requis : docker", "ok": true, "detail": "…", "fix": "" } ] }`.
Étapes : outil requis, moteur joignable (mêmes contrôles que le diagnostic existant), stockage partagé ; pour
`k8s` : namespace, droits, PVC.

### Précisions d'implémentation (LOT-3.1)

- `configModel` : `kind` seulement `backends.yaml` pour l'instant (autre : erreur d'appel). Fichier absent :
  `exists: false`, modèle vide (l'exemple commenté du modèle n'est pas lu). `model.backends` et `model.pools` sont
  dans l'ordre du fichier ; `pools[].usedBy` liste les backends qui citent le pool ; `defaults.browser_paths` /
  `browser_server` absents quand non déclarés.
- `configApply` : `changes[].op` = `set` (crée ou remplace la valeur au chemin `at` ; un objet est fusionné clé à
  clé, les clés absentes de la valeur sont retirées, les valeurs vides omises), `delete`, `rename` (`value` : nouveau
  nom de la dernière clé). Un changement impossible (chemin inconnu, nom pris…) rend `{ "invalid": true,
  "problems": [...] }` comme une erreur de validation. Les changements sont appliqués au contenu **sur disque** ; un
  fichier modifié depuis `mtime` rend `{ "conflict": true, "mtime" }`.
- `backendTest` : `backend` porte les champs du formulaire (`name`, `type`, `context`, `host`, `hosts`, `pool`,
  `engine`, `engine_host`, `shared`, `namespace`, `volumes`, `spread`, `pod`) ; ses pools sont ceux du fichier. Une
  forme invalide rend une seule étape en échec. Délai global 45 s (étape « délai »). Étapes : `outil requis : <outil>`
  (arrêt s'il manque), `moteur joignable`, `stockage partagé` ; k8s : `cluster joignable, namespace …`, `droits dans
  …`, `volumes partagés`, `PVC … (<racine>)`. Pool : étapes préfixées par le serveur.
- `backendStates` : `pending: true` = diagnostic jamais fait ou expiré, lancé en tâche de fond (relire quelques
  secondes plus tard) ; `load` : conteneurs en marche par machine de chaque pool, tous backends du pool confondus.

### `backendStates` **[NEW]**

Arguments : aucun. Résultat : `{ "states": { "<backend>": { "ok": true, "text": "joignable", "pending": false } },
"load": { "<pool>": { "<machine>": 3 } } }` — depuis le cache du diagnostic, sans bloquer l'affichage.

## v6.1.0 — LOT-3.2 : réglages d'un projet (issue fille de #118)

### `projectSettings` **[NEW]**

Arguments : `{ "path", "changes"?: [ …mêmes changements que configApply… ] }`. `changes` (facultatif) donne l'aperçu
fusionné d'un `env.yaml` MODIFIÉ, sans rien écrire (aperçu en direct du formulaire).

Résultat :
```json
{ "open": false, "assigned": true, "backend": "srv1-docker", "backends": ["srv1-docker", "lab"],
  "image": "docker.io/library/debian:12", "images": ["docker.io/library/debian:12"],
  "color": "53", "colorAuto": true, "palette": ["17", "52"],
  "env": { "image": "", "packages": [], "packages_by_manager": {}, "setup": [], "watch": [], "on_start": [],
           "local": [], "mounts": [ { "path": "/data", "ro": true } ], "prefer": "" },
  "envPath": "<projet>/.claude-launcher/env.yaml", "envMtime": "", "envExists": false,
  "templatePath": "<projet>/.claude-launcher/env-template.yaml", "hasTemplate": true,
  "merged": [ { "text": "image: debian:12", "from": "project" }, { "text": "packages:", "from": "" },
              { "text": "  - gh", "from": "launcher" } ],
  "problems": [] }
```
- `backend` : nom du backend attribué (`host` : sur l'hôte ; vide : jamais configuré) ; `backends` : backends à
  conteneurs, plus `host` quand il n'est pas refusé sur ce système. `assigned` : un backend a été choisi pour ce projet.
- `image` : socle de l'environnement fusionné (vide : aucun) ; `images` : socles proposés (celui du projet inclus).
- `color` : couleur effective (indice tmux 256 sous forme de texte) ; `colorAuto` vrai tant qu'aucune couleur n'est
  fixée dans `PROJECT_COLORS` ; `palette` : couleurs proposées (`COLOR_PALETTE`).
- `env` : champs de l'`env.yaml` du PROJET seul (pas du template ni du launcher), `mounts[].ro` absent = lecture
  seule par défaut. `envMtime` vide tant que le fichier n'existe pas.
- `merged` : environnement fusionné, ligne par ligne, avec la provenance de chaque ÉLÉMENT : `template`
  (`env-template.yaml`), `launcher` (`env.yaml` du launcher : `packages`, `packages_by_manager`, `setup`, `on_start`,
  placés avant le reste comme au bootstrap) ou `project` ; les lignes d'intitulé (`packages:`) ont `from` vide.
  Même fusion que le démarrage d'un conteneur (listes réunies sans doublon, étapes du launcher puis du template puis
  du projet, `image` et `prefer` du projet l'emportent, `mounts` réunis par chemin).
- `problems` : validation de l'`env.yaml` du projet (même code que le chargement réel).

### `projectApply` **[NEW]**

Arguments : `{ "path", "backend"?, "image"?, "color"?, "env"?: { "mtime", "changes": [...] } }` — chaque partie est
facultative et indépendante.
- `backend` / `image` : refusés si le projet est ouvert (`{ "ok": false, "msg": "projet ouvert — le fermer avant de
  changer de backend" }`, comme `execApply`). `backend: "host"` : exécution sur l'hôte (l'image est ignorée) ; sinon
  `image` est le socle (par défaut celui de l'environnement actuel ; sans image connue : refus) et le backend doit être
  un backend à conteneurs connu.
- `color` : indice de la palette (`"0"`–`"255"`) ; chaîne vide : couleur automatique (clé retirée de `PROJECT_COLORS`).
  Seule cette clé de `config.conf` est écrite (les autres lignes, commentaires compris, sont conservés ; même
  validation, copie `.bak`).
- `env.changes` : mêmes opérations que `configApply` (`set` / `delete` / `rename`), appliquées à l'`env.yaml` du
  projet (commentaires et ordre conservés, reformatage accepté) ; `env.mtime` : date à l'ouverture
  (`envMtime`), conflit si le fichier a changé depuis.
- **Règles figées** :
  1. un montage sans `ro` est en lecture seule (le modèle ne rend `ro` que s'il est écrit dans le fichier) ;
  2. `color: ""` = couleur automatique (l'entrée est retirée de `PROJECT_COLORS`), `color` absent = inchangé ;
  3. `backend: "host"` : l'image est ignorée ; backend conteneur sans `image` : l'image de l'environnement actuel
     est reprise, et s'il n'y en a pas, refus `{ "ok": false, "msg": "image de base à choisir pour un backend
     conteneur" }`. `image` seule (sans `backend`) garde le backend actuel (refus « backend à choisir avec l'image »
     s'il n'y en a pas ou s'il est `host`).
- Ordre : contrôles sans écriture (refus projet ouvert, backend, image, couleur), puis `env`, puis `color`, puis
  `backend`/`image`. Un échec de `env` (invalide, conflit) arrête tout avant toute autre écriture.

**Résultat partiel** : si une étape POSTÉRIEURE à l'écriture d'`env.yaml` échoue (couleur, backend/image), la
réponse est `{ "ok": false, "msg": "…", "env": { "saved": true, "problems": [], "mtime": "<nouveau mtime>" },
"colorSaved": true? }` : `env` dit ce qui est écrit (l'interface rafraîchit son modèle et reprend `env.mtime`,
sinon son enregistrement suivant serait en conflit avec le sien) ; `colorSaved` vaut vrai quand `config.conf` a
été écrite. Un échec AVANT toute écriture n'a ni `env` ni `colorSaved`.
`colorSaved` s'applique aussi SANS changement d'env : `{ "ok": false, "msg": "…", "colorSaved": true }` (couleur
écrite puis backend/image en échec : l'interface recharge, sans `env`).
La vérification « projet ouvert par un autre launcher » est bornée à 5 s ; au délai, backend/image sont refusés :
`{ "ok": false, "msg": "impossible de vérifier si le projet est ouvert ailleurs (backend injoignable)" }` (couleur et
`env.yaml` ne passent pas par cette vérification).
L'image demandée entre dans les changements d'`env.yaml` : le fichier n'est écrit qu'une fois.
**Chemin** : `path` doit être un projet de l'arbre (sous les racines) ; sinon l'appel échoue (`projet inconnu`),
comme `configFiles` / `configOpen` / `configValidate` / `configSave` quand ils visent un projet. `open` (et le refus
backend/image) vaut vrai aussi quand un autre launcher a la session du projet vivante dans son conteneur.
**Couleur** : `PROJECT_COLORS` est modifié dans toutes ses formes bash d'affectation (littéral de tableau avec ou sans
`declare`/`typeset`/`-gA`, `+=`, affectations d'éléments, déclaration seule) sans toucher aux autres couleurs ; une
forme non reconnue (boucle, `eval`, `unset`…) est refusée avec un message. Limite : la couleur d'un projet déjà
ouvert n'est prise qu'à sa prochaine ouverture.

Résultat : `{ "ok": true, "note": "…", "env": { "saved": true, "problems": [], "mtime": "…" } }` (`env` seulement s'il
y avait des changements) ; refus : `{ "ok": false, "msg": "…" }` ; `env` invalide ou en conflit :
`{ "ok": false, "env": { "invalid": true, "problems": [...] } }` ou `{ "ok": false, "env": { "conflict": true, "mtime": "…" } }`.

## v6.1.0 — LOT-3.3 : ce poste, launcher, conteneurs (issue fille de #118)

`configModel` et `configApply` (LOT-3.1) acceptent trois `kind` de plus ; mêmes résultats que pour `backends.yaml`
(`{ path, mtime, exists, problems, model }` / `{ saved, problems, note, mtime }` | `{ conflict, mtime }` |
`{ invalid, problems }`), même validation que le chargement réel, même contrôle de conflit, copie `.bak`. Aucun chemin
ni nom de projet n'est fourni par le client : les fichiers sont ceux du poste.

### `kind: "config.conf"` — réglages du launcher

`model` : `{ "groups": [ { "id": "teams", "label": "Teams et panes" } ], "settings": [ … ], "unrecognized": [ "KEY" ] }`.
Chaque réglage :
```json
{ "key": "TEAM_HIDE_IDLE", "group": "teams", "label": "Cacher les teammates inactifs après (s)",
  "help": "0 = jamais", "type": "int", "value": 30, "default": 30, "set": false, "editable": true,
  "min": 0, "max": null, "options": [] }
```
- `type` : `string`, `path`, `int`, `bool` (fichier : `1`/`0`), `enum` (`options`), `list` (valeur : tableau de
  chaînes), `intlist` (`COLOR_PALETTE`), `secret` (`GITHUB_TOKEN`).
- `value` : valeur écrite dans le fichier telle quelle (`$HOME/GITHUB` n'est pas développé), sinon la valeur par défaut ;
  `set` : le fichier l'écrit. `editable: false` (+ `why`) : forme bash non reconnue (boucle, `eval`, `+=`, valeur
  composée…) → champ en lecture seule avec renvoi à « Éditer en YAML ». `unrecognized` : leurs clés.
- **`GITHUB_TOKEN` n'est jamais renvoyé** : `{ "key": "GITHUB_TOKEN", "type": "secret", "set": true }` sans `value`.
  Il n'est écrit que par un `set` explicite avec la nouvelle valeur ; `delete` le retire. Aucun message de
  problème ne le contient (remplacé par `***`).
- Réglages : `GITHUB_DIR`, `GITHUB_DIRS`, `GITHUB_TOKEN`, `CLAUDE_OPTIONS`, `CLAUDE_DISABLE_MOUSE`,
  `CLAUDE_EXPERIMENTAL_TEAMS`, `CLAUDE_CONFIG_DIR`, `EXTRA_ENVS`, `RESUME_MODE`, `RESUME_MAX_AGE_H`, `TEAM_HIDE_IDLE`,
  `TEAM_HIDE_IDLE_ENABLED` (v6.3.0, #188),
  `LAYOUT_2ROW_LEADER_PCT`, `LAYOUT_3ROW_LEADER_NUM`, `LAYOUT_3ROW_MID_NUM`, `LAYOUT_3ROW_DEN`,
  `PANE_ACTIVE_BRIGHTEN_STEP`, `PANE_INACTIVE_DARKEN_STEP`, `COLOR_PALETTE`, `CTR_STOP_ON_EXIT`, `USAGE_REFRESH_SEC`.
  `PROJECT_COLORS` est réglé par projet (`projectApply`).

`configApply` : `changes` = `{ "op": "set", "at": ["KEY"], "value": … }` (valeur typée : nombre, booléen, chaîne ou
tableau) ou `{ "op": "delete", "at": ["KEY"] }` (retour à la valeur par défaut : l'affectation est retirée). La
valeur est contrôlée avant toute écriture (type, bornes, cohérence de la mise en page des teams, syntaxe d'une
variable) ; une valeur refusée rend `{ "invalid": true, "problems": [ … ] }`. Seule la ligne de la clé est réécrite :
commentaires et autres lignes conservés ; clé absente : ajoutée sous son exemple commenté, sinon en fin de fichier.
Les valeurs ne peuvent contenir ni `"`, ni antislash, ni guillemet inverse, ni `$(`, ni retour à la ligne ; `$NOM` et
`${NOM}` restent permis. Le fichier est écrit en `0600`. `config.conf` absent (Windows) : créé depuis le modèle par
défaut à l'enregistrement.

### `kind: "env.yaml"` — outillage ajouté à tous les conteneurs

`model` : `{ "packages": [], "packages_by_manager": {}, "setup": [], "on_start": [] }` (seules clés du fichier du
launcher). `configApply` : mêmes `changes` que `projectApply.env` (`set` / `delete` / `rename` par chemin, par
`yaml.v3` Node : commentaires et ordre conservés).

### `kind: "hub"` — ce poste (`hubs.<machine>` de `backends.yaml`)

`model` :
```json
{ "hub": "MON-PC", "present": true, "goos": "windows",
  "settings": { "paths": [ { "local": "…", "remote": "…" } ], "browser_paths": [ { "container": "…", "host": "…", "os": "…" } ],
                "browser_server": { "listen": "", "url": "", "allow": [] },
                "remote_user": { "uid": null, "gid": null, "name": "", "home": "" },
                "hub_cache": "", "browser_device": "" },
  "overrides": { "windows": { "keys": ["paths"], "settings": { … } }, "linux": …, "darwin": … },
  "effective": { "paths": "windows" },
  "termFontSize": 13 }
```
- `hub` : nom de la machine résolu (clé existante du fichier, insensible à la casse et au domaine, sinon le nom de
  l'ordinateur) ; `present` faux : la section n'existe pas encore (créée au premier `set`).
- `settings` : réglages communs ; `overrides.<système>` : surcharges propres à un système (clé à clé, `keys` les
  nomme) — celle du système courant (`goos`) prime : `effective` dit, par clé, quelle source s'applique (`""` :
  réglage commun, sinon le système). Une surcharge se modifie par `at` : `["windows", "paths"]`.
- `termFontSize` : préférence d'affichage par poste (`desktop-ui.json`), lue ici pour l'écran ; elle s'écrit par
  `setPrefs` (inchangé).
`configApply` : `at` est relatif à la section de la machine (`["paths"]`, `["windows", "hub_cache"]`) ; mêmes
opérations et résultat que pour `backends.yaml` (fichier, validation et conflit communs : `mtime` est celui de
`backends.yaml`).

### Règles figées (LOT-3.3)

1. **Formes des valeurs envoyées** (config.conf) : `int` en nombre, `bool` en booléen, `string`/`path`/`enum` en
   chaîne, `list` en tableau de chaînes, `intlist` (`COLOR_PALETTE`) en tableau de nombres OU de chaînes numériques
   (le modèle les rend en chaînes `["17","52"]`).
2. **Valeur vide = `delete`** : pour retirer un réglage, envoyer `{ "op": "delete", "at": [clé] }` (config.conf :
   retour au défaut, sans effet si la clé n'est pas écrite). Pour `hub`, `env.yaml` et `backends.yaml`, un `delete`
   d'une clé ABSENTE est une erreur (`invalid`, « introuvable ») : ne le demander que si le modèle la montre écrite.
3. **Objets entiers** : `browser_server` (`{ listen, url, allow }`) et `remote_user` (`{ uid, gid, name, home }`) sont
   envoyés en un seul `set` d'objet ; il est fusionné clé à clé (les clés absentes ou vides sont retirées, `uid` et
   `gid` en nombres). `paths` : `[ { local, remote } ]` ; `browser_paths` : `[ { container, host, os? } ]` ; les listes
   sont remplacées en bloc.
4. **env.yaml du launcher** : `at` = `["packages"]`, `["setup"]`, `["on_start"]` ou `["packages_by_manager"]` (toute
   autre clé est refusée par la validation).

### Sécurité (LOT-3.3, audit)

- **Éditeur de texte et jeton** : `configOpen` d'un `config.conf` remplace la valeur de `GITHUB_TOKEN` par le marqueur
  `__GARDER__` (`GITHUB_TOKEN="__GARDER__"`) ; à l'enregistrement (`configSave`), une ligne qui vaut encore le marqueur
  reprend le jeton actuel (le jeton ne quitte jamais le poste) ; une nouvelle valeur le remplace, une valeur vide le
  retire ; sans jeton actuel, le marqueur n'est jamais écrit. L'interface peut l'indiquer : « jeton masqué : laisser
  `__GARDER__` le conserve ». Les messages de problème (`configOpen`, `configValidate`, `configSave`, `configApply`)
  ne contiennent jamais le jeton (un jeton de moins de 8 caractères remplace le message entier).
- **Chemins** : `configApply` (comme `projectSettings` / `projectApply` / `config*` visant un projet) n'accepte qu'un
  projet de l'arbre ; sinon `projet inconnu`.
- **Valeurs de `config.conf`** : `$NOM` / `${NOM}` ne développent que `HOME`, `USER`, `LOGNAME`, `PWD`, `XDG_*`,
  `GITHUB_DIR`, `CLAUDE_CONFIG_DIR` (jamais un secret) ; `EXTRA_ENVS` refuse `LD_*`, `DYLD_*`, `PATH`, `BASH_ENV`, `ENV`,
  `IFS`, `PS4`, `PROMPT_COMMAND`, `SHELLOPTS`, `BASHOPTS`, `GIT_SSH*`, `GIT_EXEC_PATH`, `NODE_OPTIONS`, `NODE_PATH`,
  `PYTHONSTARTUP`, `PYTHONPATH`, `PERL5OPT`, `RUBYOPT`.
- **backends.yaml** : `namespace` (DNS-1123), noms de PVC et `context` k8s validés ; `ssh://` dont la destination
  commence par « - » refusé (`host`, `hosts`, `engine_host`). `backendTest` : deux tests à la fois au plus ; au-delà de
  3 s d'attente : une étape `{ "label": "test refusé", "ok": false }`.
- **Mode `--web`** : l'en-tête `Host` doit désigner la boucle locale (`127.0.0.1`, `localhost`, `[::1]`, et le port
  d'écoute) quand le serveur écoute sur la boucle locale ; le jeton de l'URL n'est accepté que par la page
  d'amorçage (puis cookie) — `/api/call` et `/api/events` n'acceptent que le cookie ; en-têtes `Referrer-Policy:
  no-referrer`, `X-Content-Type-Options`, `X-Frame-Options`, `Content-Security-Policy: frame-ancestors 'none'`.
- **Droits** : `config.conf.bak` préexistant plus ouvert que `0600` est resserré ; un `.bak` qui est un lien est remplacé.

### Sécurité — compléments (contrôle LOT-3.3)

- **`/api/call` (mode `--web`)** exige `Content-Type: application/json` (sinon `415` : une requête « simple » n'a pas de
  pré-requête CORS) et refuse (`403`) un appel dont l'en-tête `Origin`, s'il est présent, n'est pas exactement
  `http://<Host servi>` (même schéma, hôte et port) : une autre page de la machine — même sur `127.0.0.1` — ne peut pas
  émettre d'appel avec le cookie. Même contrôle d'`Origin` pour `/api/events`. L'interface envoie du JSON (vérifié par test).
- **Éditeur de texte et jeton** : le jeton est masqué (`__GARDER__`) partout où il figure — commentaire, tableau, autre
  clé comprise — pour un jeton d'au moins 8 caractères. À l'enregistrement le marqueur ne se restaure que dans
  `GITHUB_TOKEN` : laissé dans un commentaire il y reste (le commentaire perd l'ancien jeton) ; dans toute autre
  instruction l'enregistrement est refusé (`invalid`, « le marqueur __GARDER__ ne convient que pour GITHUB_TOKEN »).
  Un jeton actuel de forme dangereuse (écrit à la main avec `$`, `` ` `` ou `"`) n'est pas réécrit : refus explicite.
- **`EXTRA_ENVS`** refuse en plus : `GIT_CONFIG*`, `GIT_PROXY*`, `*_ASKPASS`, `*_PROXY` (`HTTP_PROXY`, `ALL_PROXY`…),
  `*PAGER`, `*_EDITOR`, `EDITOR`, `VISUAL`, `BROWSER`, `SHELL`, `HOME`, `BASH_FUNC_*`, `ANTHROPIC_*`, `PYTHONHOME`,
  `PERL5LIB`, `RUBYLIB`, `JAVA_TOOL_OPTIONS`, `_JAVA_OPTIONS`, `LUA_INIT`, `NODE_EXTRA_CA_CERTS`, `CURL_HOME`,
  `OPENSSL_CONF`. La liste reste une barrière partielle : le champ garde la portée de « code au lancement » pour qui
  édite le fichier en texte (« Éditer en YAML »), qui accepte toutes les variables, `ANTHROPIC_API_KEY` comprise.
- **Revue (LOT-3.3)** : `set GITHUB_TOKEN` refuse le marqueur `__GARDER__` (il écraserait le jeton actuel) ; le jeton
  recopié dans une autre valeur (`EXTRA_ENVS`, `CLAUDE_OPTIONS`…) ne sort pas de `configModel` : valeur masquée (`***`),
  `editable: false` (« contient le jeton GitHub »), clé dans `unrecognized` ; un ancien jeton de forme `ghp_…` /
  `github_pat_…` laissé en commentaire est masqué par `__GARDER__` dans l'éditeur de texte ; la cohérence de la mise en
  page des teams n'est contrôlée que si l'une des trois clés `LAYOUT_3ROW_*` change (une combinaison déjà invalide ne
  bloque pas les autres réglages) ; la copie `.bak` est recréée en `0600` d'emblée (l'ancienne est supprimée avant).
- **`EXTRA_ENVS` existant (M6)** : la liste de refus ne vise que les éléments NOUVEAUX ou MODIFIÉS (chaîne `NOM=valeur`
  différente de celle du fichier) ; un élément déjà écrit tel quel (`HTTPS_PROXY`, `ANTHROPIC_BASE_URL`…) ne bloque pas
  l'édition du reste de la liste, et peut être retiré. Les ajouts restent refusés ; « Éditer en YAML » reste la voie.

## v6.1.0 — LOT-4 : presse-papiers et collage dans les terminaux (#155)

### `clipboardWrite` **[NEW]**

Arguments : `{ "text": "…" }`. Copie `text` dans le presse-papiers du poste.
Résultat :
- `{ "ok": true }` ;
- `{ "ok": false, "unavailable": true, "msg": "…" }` : pas de presse-papiers côté Go (mode `--web`, ou binaire sans
  Wails) — le frontend prend alors `navigator.clipboard` du navigateur (contexte sécurisé : `localhost` convient ; en
  `http` sur une autre adresse il est indisponible : afficher le `msg`) ;
- `{ "ok": false, "msg": "…" }` : refus ou échec (texte de plus de 8 Mo, erreur du système) — à afficher tel quel.

### `clipboardRead` **[NEW]**

Arguments : aucun. Résultat : `{ "ok": true, "text": "…" }` (chaîne vide si le presse-papiers ne contient pas de texte),
`{ "ok": false, "unavailable": true, "msg": "…" }` (comme ci-dessus) ou `{ "ok": false, "msg": "…" }` (échec, ou
contenu de plus de 4 Mo : taille maximale d'un collage).

- **Fenêtre native Wails** (Windows) : presse-papiers du poste lu et écrit par le runtime Wails, côté Go — pas d'invite
  d'autorisation de WebView2.
- **Mode `--web` et binaire sans Wails** : les deux méthodes répondent toujours `unavailable` ; le presse-papiers de la
  machine qui héberge le serveur n'est **jamais** lu ni écrit pour un client web (même si le serveur tourne sur un poste
  qui en a un).
- Aucune dépendance au projet ni à l'état de lecture seule : copier est toujours permis, y compris dans un onglet en
  lecture seule (le collage, lui, est refusé par `termInput`).

### `termInput` **[CHANGED]**

Retour (auparavant toujours vide) : vide quand la saisie est partie ; sinon `{ "ok": false, "reason": "readonly" |
"toobig", "msg": "…" }` :
- `readonly` : le projet est piloté par un autre launcher (lecture seule) — la saisie n'est plus ignorée en silence : le
  message est renvoyé ET affiché en pied de volet (au plus une fois par seconde par onglet) ;
- `toobig` : `data` dépasse 4 Mo (taille maximale d'un collage), rien n'est envoyé.
Un collage volumineux (milliers de lignes) est envoyé en commandes `send-keys -H` de 256 octets au plus, dans l'ordre,
sans perte ; le frontend applique le collage entre crochets (`term.paste`) avant d'appeler `termInput`.

## v6.2.0 — LOT-1 : taille des caractères par zone (#150)

### Préférences `treeFontSize`, `cardsFontSize` **[NEW]**

Deux clés de `desktop-ui.json`, écrites par `setPrefs` (inchangé) et rendues par `init` avec les autres préférences.
Nombres entiers, mêmes bornes que `termFontSize` (8 à 28). Absentes : tailles actuelles (arbre 12,5 px, cartes 12 px),
ce qui correspond à la valeur 13 pour l'arbre et 12 pour les cartes. `termFontSize` est inchangée.

- `treeFontSize` : zone du navigateur (en-tête, filtre, arbre, « Nouveau projet », pied de volet).
- `cardsFontSize` : zone des cartes ◈ État.
- `configModel` `kind: "hub"` rend aussi `treeFontSize` et `cardsFontSize` à côté de `termFontSize` (lecture pour
  l'écran « Ce poste » ; écriture par `setPrefs`).

## v6.2.0 — LOT-2 : carte TEAM, en-têtes de panes, onglet Teamleaders (#151, #152, #162)

### `cards` — champ `teamHead` **[NEW]** et `team[].odd` **[NEW]** (#151)

```json
"teamHead": { "tpl": "v5.9.4", "claude": "2.1.87", "odd": 2 }
```

- `tpl` : version cible du template du projet (`tplTarget`), vide si inconnue. `claude` : version de claude du
  leader, vide si le projet est fermé. `odd` : nombre de teammates non conformes.
- Chaque ligne de `team` reçoit `"odd": ["tpl", "claude"]` (liste vide ou absente si conforme) : `tpl` quand son
  `tag` diffère de `teamHead.tpl` (les deux connus), `claude` quand il est démarré et que sa version diffère de
  `teamHead.claude` (les deux connues). Les champs existants (`tag`, `claude`, `tplState`, `tplTarget`…) sont
  conservés pour l'infobulle.
- Calcul dans `core` (même résultat pour la carte de la coque Linux).

### Évènement `term` / `layout` — `panes[].state` **[NEW]** (#152)

`"state": "lead" | "active" | "idle" | ""` — `lead` : leader ou agent `cdp` ; `active` / `idle` : teammate selon
`isActive` ; `""` : pane sans agent. `role` (texte affiché) et `active` (pane qui a le clavier) sont inchangés.
Le frontend ne déduit plus l'état du texte de `role`. Rendu de l'en-tête : maquette retenue
(`docs/mockup/v6.2.0/ui/pane_header__etat_activite.html`).

### Onglet Teamleaders (#162)

Aucun changement de contrat : `tabs` ne contient toujours que les projets ; la vue `leaders` reste côté frontend.
Si la maquette retenue affiche un compteur : il se déduit de `tabs` (`busy`, longueur).

## v6.2.0 — LOT-3 : rafraîchissement d'un projet et fermeture forcée (#158)

### `refreshProject` **[NEW]**

Arguments : `{ "path": "<projet>" }`. Résultat immédiat : `{ "ok": true }`, ou `{ "ok": false, "msg": "…" }` si un
rafraîchissement de ce projet est déjà en cours. Le travail se fait en arrière-plan ; l'avancement arrive par
l'évènement `refresh` :

```json
{ "path": "<projet>", "steps": [ { "id": "ctr", "state": "ok" }, { "id": "git", "state": "run" } ],
  "done": false, "msg": "" }
```

- Étapes (`id`), dans l'ordre : `ctr` (existence et état du conteneur ou du pod, diagnostic du backend), `session`
  (session tmux, propriétaire, reprise en attente), `git`, `github` (milestone et issues), `tpl` (version du
  template, registre des agents, team), `usage` (consommation). `state` : `wait` | `run` | `ok` | `err`.
- Chaque étape ignore son cache (diagnostic 60 s, template 60 s, registre 60 s, team 10 s, état direct 30 s,
  milestones) et réécrit le cache avec la valeur relue. `usage` respecte le délai minimal entre deux appels à l'API
  (`usageMinBackoff`) : dans ce délai, l'étape rend `ok` avec la valeur en cache.
- Dernier évènement : `done: true`, toujours émis (y compris sur erreur ou dépassement de délai — 30 s au total) ;
  `msg` résume (« pod absent — projet fermé », « GitHub non relu : délai dépassé »). Étape `github` : gh absent ou non connecté, dépôt hors GitHub = cas légitime (`ok`, raison dans `msg`) ; « dubious ownership » (projet d'un autre compte sur un partage, git refuse malgré le `safe.directory` posé par appel) = `err` avec la commande d'aide `git config --global --add safe.directory '<projet>'`. Un instantané (`snapshot`) et
  les cartes à jour suivent.
- Un onglet dont la session ou le conteneur n'existe plus est retiré ; la ligne du projet reprend l'état relu.
- La ligne du projet porte `"refreshing": true` dans l'instantané pendant l'opération.
- `refresh` (F5, global) est inchangé ; le frontend appelle en plus `refreshProject` sur le projet sélectionné.

### `refreshProject` — réalignement **[CHANGED]** (v8.3.0, #448)

Remplace la liste d'étapes et la règle de cache ci-dessus (arguments, évènement `refresh`, `done`, `refreshing` inchangés).

- **Règle** : un rafraîchissement relit **toutes** les méta-données du projet. Chaque étape finit `ok` (relue) ou `err`
  (`msg` = cause, `readAt` = dernière lecture réussie, secondes Unix). Jamais `ok` sur une valeur en cache.
  Sur échec de relecture la dernière valeur reste affichée, avec son heure.
- **Étapes**, dans cet ordre, mêmes `id` en mode poste, serveur, conteneur et hôte : `start` (hôte : `ok`), `ctr` (conteneur
  ou pod prêt + sonde immédiate du backend), `git` (instantané du projet seul + état git rangé), `github` (milestones, PR
  ouvertes, dernière release), `resume` (dernière conversation), `claude` (connexion claude du backend), `display`
  (réglages d'affichage et cause du dernier échec ; k8s et hôte : `ok`). `session`, `tpl` et `usage` sont **retirés** ;
  un client ignore un `id` inconnu. La consommation claude n'est plus relue ici (son bouton propre).
  Chaque élément de `steps` : `{ "id", "state", "msg"?, "readAt"? }`.
- **Fréquence (P6)** : un ⟳ du même projet moins de **30 s** après la fin du précédent rend, sans aucune lecture :
  `{ "ok": false, "code": "recent", "retryIn": <s>, "readAt": <s>, "msg": "relu il y a N s — à nouveau dans M s" }`.
  Pendant un ⟳ en cours : `{ "ok": false, "msg": "rafraîchissement déjà en cours" }` (inchangé). Le délai vaut **par
  projet** et pour toutes les étapes ; les relectures à cadence (fond) ne sont pas concernées.
- La ligne du projet de l'instantané porte `refreshedAt` (secondes Unix, fin du dernier ⟳, absent sinon) : le frontend grise
  le bouton ⟳ et l'entrée de menu pendant 30 s et affiche le décompte.
  Elle porte aussi `retryIn` (secondes restantes avant un nouveau ⟳, durée **relative** : le client décompte depuis la réception de
  l'instantané, sans comparer son horloge à celle du serveur ; absent ou 0 une fois le délai écoulé). `refreshedAt` est conservé.
- **Délai imposé par GitHub** (403/429 de quota, `Retry-After` / `X-RateLimit-Reset`) : `github` = `err`, `msg`
  « quota GitHub : nouvel essai possible vers HH:MM ».
- Délai total toujours 30 s ; étape non finie à l'échéance → `err` daté.
- **Réponse du dispatch** : `{ok:true, started, steps}` ; si au moins une étape a fini `err` (le projet est relu et démarré),
  `ok:true` porte en plus `warning: "certaines méta-données n'ont pas pu être relues"`. Le détail par étape est dans l'évènement
  `refresh` (`msg`, `readAt`) ; le client ne doit pas effacer les étapes `err` à la réception de la réponse. Sur `hostRefresh`, l'échec
  de l'étape `git` seule garde le warning « état git non relu ».
- **Backend injoignable** (lecture du backend en échec, ≠ projet absent) : l'évènement `refresh` est émis quand même — `ctr` en `err`
  (`msg` : « backend injoignable : le projet n'a pas pu être relu », `readAt` = dernière lecture réussie de `ctr`, absent si le projet
  n'a jamais été relu), les étapes suivantes en `err` (`msg` : « non relu : <cause> »), puis `done: true`. Aucune étape ne reste
  `wait` ou `run` au dernier évènement : chacune finit `ok` ou `err`. La réponse du dispatch est un refus `{ok:false, msg}`.
- **`refresh` (F5 global)** : `refreshProject` sur le projet sélectionné (même règle de 30 s) ; les autres projets suivent leur cadence.

### `forceClose` **[NEW]** et `forceCloseConfirm` **[NEW]**

`forceClose` — arguments `{ "path" }`. Résultat : `{ "question": "…", "why": "son pod k8s n'existe plus",
"items": ["onglet", "session tmux locale", …] }` (`why` : raison affichée dans la boîte de confirmation ; `items` : ce
qui sera nettoyé), ou `{ "msg": "…" }` si l'action est refusée ou sans objet.
`forceCloseConfirm` — arguments `{ "path" }`. Résultat : `{ "ok": true, "msg": "…" }` ou `{ "ok": false, "msg": "…" }`.

- Proposée (ligne du projet : `"canForce": true`) quand le projet est affiché ouvert ou en erreur — onglet présent,
  ou pastille `✕`, `▲`, `●` orange — alors que son conteneur, son pod ou sa session n'existe plus ou ne répond pas.
  `refreshProject` recalcule `canForce`.
- Backend qui ne répond pas (lecture des conteneurs non aboutie : `Errs`, `Down` ou `Diag`) : « absent » n'est pas
  prouvé. La fermeture forcée est quand même **proposée, avec avertissement** : `why` =
  « backend injoignable : le projet tourne peut-être encore », `items` sans arrêt ni kill côté backend (onglet,
  marque de sortie propre, nettoyage de l'état local). La confirmation ne fait que ce nettoyage local : aucun
  `Engine.Stop`, aucune session tuée côté backend. `refreshProject` ne retire **jamais** l'onglet si la lecture a
  échoué (état inconnu : la raison est dans l'étape `ctr` / `session`).
- Re-vérification à la confirmation : l'état est relu juste avant d'agir ; si le projet a revécu depuis la question
  (session locale ou de conteneur de nouveau vivante, conteneur de nouveau en marche) → `{ "ok": false, "msg": "… rien
  n'a été fermé" }`. Un conteneur en marche et sain n'est jamais arrêté par la fermeture forcée. Une question
  non confirmée au bout de 2 minutes est abandonnée.
- Refusée si un autre launcher vivant pilote le projet (`SessElse`, `SessReadOnly`) : message « prendre la main
  d'abord ».
- Effet, sans `/exit` ni attente : onglet retiré ; session tmux locale tuée (projet sur l'hôte : `p-<nom>`) ; panes
  cachés du projet tués ; marque de sortie propre posée (la reprise `↺` est abandonnée, la conversation reste dans
  `/resume`) ; verrou de création `<projet>/.claude-launcher/.lock` supprimé s'il est périmé ou posé par ce
  launcher ; fichier d'ordre des panes supprimé ; arrêt du conteneur demandé s'il existe encore (`Engine.Stop`,
  erreur ignorée et rapportée dans `msg`).
- `projects.json` (attribution du backend) n'est **pas** modifié : il ne porte aucun état d'ouverture.
- `close` / `closeConfirm` sont inchangés.

## v6.2.0 — LOT-4 : interface web servie par la fenêtre native (#163)

### Réglage `desktop_web` **[NEW]** (`backends.yaml`)

Même emplacement et même priorité que `browser_server` : `hubs.<machine>.<système>.desktop_web` >
`hubs.<machine>.desktop_web` > `defaults.desktop_web` > défaut (`listen: off`).

```yaml
hubs:
  MON-PC:
    desktop_web: { listen: "127.0.0.1:8770" }   # « 8770 » = 127.0.0.1:8770 ; off = désactivé (défaut)
```

- `listen` : `off`, un port seul (boucle locale) ou `hôte:port`. Un `listen` identique à celui de `browser_server`
  est refusé à la validation (deux serveurs distincts : fichiers en lecture seule sans jeton / interface complète
  avec jeton).
- Fenêtre native : le serveur de l'interface démarre **dans le même processus**, sur la même `App` ; réglage relu à
  chaud (démarrage, arrêt, changement de port). `desktop --web` sans `--addr` utilise ce `listen` s'il est fixé
  (sinon `127.0.0.1:0`, inchangé) ; `--addr` l'emporte.
- `configModel` `kind: "hub"` : `settings.desktop_web: { "listen": "" }` (et dans `overrides.<système>`).
- Sécurité : toutes les règles du mode `--web` s'appliquent (jeton accepté par la page d'amorçage seule,
  `/api/call` en JSON et même origine, en-têtes), avec ces précisions (audit sécurité LOT-4) :
  - **Session** : la page d'amorçage échange le jeton de l'URL contre un **identifiant de session aléatoire, gardé
    en mémoire** ; le cookie (`cl_session_<port>`, `HttpOnly`, `SameSite=Strict`) porte cet identifiant, **jamais le
    jeton**. Les sessions sont révoquées à l'arrêt du serveur, au changement d'adresse d'écoute et à la
    régénération du jeton ; un navigateur doit alors repasser par l'URL d'amorçage (`webUIOpen`). Dans
    `desktop --web` (processus seul), la relance après une mise à jour révoque aussi les sessions.
  - **Jeton** : tiré une fois par poste et conservé (`CacheDir()/desktop-web-token`, créé `O_EXCL`, `0600`) ; **renouvelé
    à chaque changement d'adresse d'écoute** ; action `webUIRegen` (fenêtre native seulement) : fichier
    supprimé, nouveau tirage, sessions et flux révoqués. Une erreur d'écriture du fichier est dite dans `webUI.msg`
    (le jeton tiré reste valable jusqu'à l'arrêt).
  - **Écoute hors boucle locale** : refusée tant que `desktop_web.allow_lan: true` n'est pas posé (résolution,
    validation de `backends.yaml` et modèle « Ce poste » : `settings.desktop_web.allow_lan`). Acceptée, elle applique le
    contrôle de `Host` (hôte d'écoute, nom de la machine, `localhost`, sur le port — aussi dans `desktop --web`) et
    `webUI.lan` vaut vrai et `webUI.warn` porte l'avertissement (HTTP en clair, jeton seul) ; accès par le nom de la machine ; sur une écoute
    joker (`0.0.0.0`, `::`) l'adresse IP est refusée par le contrôle de `Host`.
  - **Sessions** : 64 au plus (la plus ancienne est évincée), expirées après 8 h d'inactivité. **Flux d'évènements** :
    émission sans attente (un client dont le tampon est plein est abandonné et se reconnecte), verrou distinct de
    l'authentification.
  - Un flux d'évènements est fermé avec sa session (expiration — un flux ouvert n'est pas une activité —, éviction,
    révocation) ; chaque envoi a une échéance d'écriture de 10 s (connexion figée = flux fermé) et un gestionnaire compte dans
    le plafond de 32 flux jusqu'à sa vraie sortie.
  - **Jeton persisté** : la régénération est réécrite atomiquement sur disque ; la dernière adresse d'écoute est gardée
    (`desktop-web-listen`) : un changement d'adresse entre deux lancements renouvelle aussi le jeton. Un échec d'écriture
    est dit dans `webUI.msg`.
  - `desktop --web --addr <hors boucle locale>` reste permis (choix explicite de la ligne de commande) mais avertit si
    `allow_lan` n'est pas posé.
  - Serveur HTTP : délais d'en-têtes (10 s) et d'inactivité (2 min), en-têtes limités à 64 Ko, 32 flux d'évènements au plus
    (503 au-delà).

### Instantané — champ `webUI` **[NEW]**

`"webUI": { "state": "off" | "on" | "error", "listen": "127.0.0.1:8770", "lan": false, "warn": "", "msg": "" }` — jamais
le jeton. `lan` : écoute hors de la boucle locale active (confirmée par `allow_lan`) ; `warn` : texte de l'avertissement
qui l'accompagne (bannière) ; `msg` : erreur (écoute impossible, réglage refusé, jeton non conservé).

### `webUIRegen` **[NEW]**

Sans argument ; fenêtre native seulement. Régénère le jeton de l'interface web : l'ancien lien meurt, les sessions et
flux des navigateurs sont révoqués. Résultat : `{ "ok": true, "msg": "…" }` (`msg` : le fichier n'a pas pu être écrit, sinon vide).

### `webUIOpen` **[NEW]**

Sans argument ; fenêtre native seulement (refusé pour un client web). Ouvre l'interface dans le navigateur par
défaut du poste, avec l'adresse d'amorçage (jeton) construite côté Go. Résultat : `{ "ok": true }` ou
`{ "ok": false, "msg": "…" }`.

### Appels d'un client web dans le processus de la fenêtre native

- Chaque appel porte son origine (fenêtre ou web) : `clipboardRead` / `clipboardWrite` répondent `unavailable` à un
  client web (règle du LOT-4 de la v6.1.0, appliquée par appel et non plus par processus) ; `quit`, `setTheme`,
  `webUIOpen` sont refusés à un client web, ainsi que `webUIRegen` et toute modification des réglages
  `desktop_web` **et `browser_server`** (serveur de fichiers : mêmes garde et empreinte, fail-closed) (`configSave` / `configApply` sur `backends.yaml` ou le modèle « Ce poste » : refus
  `{ "invalid": true }` avec la raison) — un navigateur ne rouvre pas l'interface sur le réseau. Mise à jour du
  binaire, autres réglages, fermeture forcée : permis (le binaire installé vient toujours de la release officielle :
  le client ne fournit que le type d'annonce).
- Les évènements sont émis aux deux interfaces. La sélection, les onglets et l'état des projets sont communs.
- Taille des terminaux : `termResize` du dernier client qui a redimensionné ou pris le clavier s'applique ; l'autre
  affiche la géométrie reçue (`layout.cols`, `layout.rows`) sans renvoyer la sienne tant qu'il n'a pas le clavier.

## v6.2.0 — LOT-5 : organisations de la fenêtre d'un projet (#153)

Choix du 2026-11-15 : deux organisations, réglage global avec exception par projet, pas de mise en page libre.
Maquette : `docs/mockup/v6.2.0/ui/project_layout__organisations.html`.

### Valeurs

| Valeur | Libellé | Disposition des panes **visibles** |
|---|---|---|
| `top` (défaut) | Leader en haut | Règle actuelle, inchangée : leader en haut ; teammates dessous, une ligne jusqu'à 5, deux au-delà (`LAYOUT_2ROW_*`, `LAYOUT_3ROW_*`) |
| `left` | Leader à gauche | Leader à gauche sur toute la hauteur (`LAYOUT_LEFT_LEADER_PCT` % de la largeur, défaut 46) ; teammates à droite, une colonne jusqu'à 4, deux colonnes égales à partir de 5 (la première reçoit ⌈n/2⌉ teammates) |

Sans teammate visible : le leader occupe toute la fenêtre, dans les deux cas. Les panes du haut de `Classify`
(leader, puis agents `cdp`) forment la zone du leader : en `left`, ils s'empilent dans la colonne de gauche.
L'ordre des teammates (`Classify`) est le même pour les deux valeurs ; en `left`, il se lit de haut en bas, colonne
après colonne.

### Clés de `config.conf` **[NEW]**

- `LAYOUT_MODE` : `top` | `left` (défaut `top`). Valeur inconnue : `top`, avec un problème de validation.
- `LAYOUT_LEFT_LEADER_PCT` : entier 20 à 80 (défaut 46).
- `PROJECT_LAYOUTS` : tableau associatif `["<nom du projet>"]="top|left"`, mêmes formes d'écriture et mêmes règles
  que `PROJECT_COLORS` (seule cette clé est écrite, commentaires conservés, forme non reconnue refusée).
- Lues par bash (`loadConfigScript`) et par `confLite` ; présentes dans `defaultConfig` (en commentaire pour
  `PROJECT_LAYOUTS`) et dans le modèle `kind: "config.conf"` (`LAYOUT_MODE` : `enum`, groupe de la mise en page).
- Organisation effective d'un projet : `PROJECT_LAYOUTS[nom]` si présent et valide, sinon `LAYOUT_MODE`. Une seule
  fonction de `core`, appelée par la coque Linux et par l'interface native.
- Prise en compte : au tour suivant du surveillant de mise en page de chaque projet ouvert (relecture de la
  configuration quand le fichier change), sans relance ; `relayout` (Ctrl+B R) l'applique tout de suite.

### `projectSettings` — champs **[NEW]**

`"layout": "left"`, `"layoutAuto": false`, `"layouts": [ { "id": "top", "label": "Leader en haut" },
{ "id": "left", "label": "Leader à gauche" } ]` — `layout` : organisation effective ; `layoutAuto` vrai tant
qu'aucune entrée n'existe dans `PROJECT_LAYOUTS` (le projet suit le réglage global).

### `projectApply` — argument `layout` **[NEW]**

`"layout": "top" | "left"` : écrit l'entrée de `PROJECT_LAYOUTS` ; `"layout": ""` : retire l'entrée (« Comme le
réglage global ») ; absent : inchangé. Permis sur un projet ouvert (appliqué au tour suivant). Écrit dans la même
passe que `color` (un seul enregistrement de `config.conf`) ; `colorSaved` devient vrai dès que `config.conf` a été
écrite, pour la couleur ou pour l'organisation. Valeur inconnue : `{ "ok": false, "msg": "…" }` avant toute écriture.

### Plusieurs launchers

L'organisation est appliquée par le launcher qui a la main, avec **sa** configuration ; un launcher en lecture seule
affiche la disposition reçue. Aucune option tmux nouvelle.

## v6.3.0 — LOT-5 : commutateur du masquage des teammates inactifs (#188)

### Réglage `TEAM_HIDE_IDLE_ENABLED` de `config.conf` **[NEW]**

```json
{ "key": "TEAM_HIDE_IDLE_ENABLED", "group": "teams", "label": "Cacher les teammates inactifs",
  "type": "bool", "value": true, "default": true, "set": false, "editable": true }
```

- Fichier : `1` / `0`. Absent : activé (comportement de la v6.2.0).
- `TEAM_HIDE_IDLE` garde le délai, en secondes ; il n'est pas modifié quand le commutateur est éteint.
- Le commutateur ne se trouve que dans les Réglages (page « Launcher », groupe « teams »). La carte TEAM affiche
  l'état, sans action.
- Quand l'utilisateur allume le commutateur alors que le délai vaut `0`, l'interface propose `30`.
- Pris en compte sans relance : `config.conf` est relu à l'enregistrement. Règle appliquée :
  `contracts/tmux-options.md` « Masquage désactivé ».

### `cards` — champ `teamHead.hideIdle` **[NEW]**

```json
"teamHead": { "tpl": "v5.9.4", "claude": "2.1.87", "odd": 2, "hideIdle": { "enabled": true, "delay": 30 } }
```

- `enabled` : valeur effective de `TEAM_HIDE_IDLE_ENABLED`. `delay` : `TEAM_HIDE_IDLE`, en secondes, conservé même
  quand `enabled` est faux.
- Masquage effectif : `enabled` vrai **et** `delay > 0`.
- Calcul dans `core` (même résultat pour la carte de la coque Linux).

### `cards.team[]` quand le masquage est désactivé **[CHANGED]**

`hidden` vaut toujours faux et `idleLeft` vaut `0`. `pinned` garde son sens.

### `teamToggle` **[CHANGED]**

Nouveau cas de refus : la bascule qui cacherait un teammate alors que le masquage est désactivé rend
`{ "ok": false, "msg": "masquage désactivé : l'activer dans les Réglages" }`. Les autres cas sont inchangés.

## v6.5.0 — masquage des teammates inactifs par projet (#209)

### Clé `PROJECT_HIDE_IDLE` de `config.conf` **[NEW]**

- Tableau associatif `["<nom du projet>"]="auto|none"`, mêmes formes d'écriture et mêmes règles que `PROJECT_LAYOUTS`
  (seule cette clé est écrite, commentaires conservés, forme non reconnue refusée). Absente pour un projet = `default`.
- Lue par bash (`loadConfigScript`) et par `confLite` ; en commentaire dans `defaultConfig`.
- Masquage effectif d'un projet (une seule fonction de `core`, coque Linux et interface native) :
  `auto` → activé ; `none` → désactivé ; absent (`default`) → `TEAM_HIDE_IDLE_ENABLED` (#188). Le délai est toujours
  `TEAM_HIDE_IDLE`. **Délai `0`** : le masquage **automatique** est désactivé dans tous les cas (`teamHead.hideIdle.enabled` vaut faux), mais le masquage **manuel** reste permis — un projet `auto` ou `default` activé avec un délai `0` n'est jamais masqué tout seul, et `teamToggle` n'est pas refusé (comme #188) ; seul le mode `none` (ou `default` avec le global désactivé) refuse la bascule.
- Changer `TEAM_HIDE_IDLE_ENABLED` ne modifie pas `PROJECT_HIDE_IDLE` : seuls les projets en `default` suivent.
- Prise en compte sans relance, au tour suivant du surveillant du projet.

### `cards` — champ `teamHead.hideIdle.mode` **[NEW]**

```json
"hideIdle": { "enabled": false, "delay": 30, "mode": "none", "global": true }
```

- `mode` : `auto` | `default` | `none` (choix du projet). `enabled` devient la valeur **effective pour le projet**
  (**[CHANGED]**, rétrocompatible : identique à v6.3.0 pour un projet en `default`). `global` : valeur de
  `TEAM_HIDE_IDLE_ENABLED` (infobulle).

### `projectApply` — argument `hideIdle` **[NEW]**

`"hideIdle": "auto" | "none"` : écrit l'entrée de `PROJECT_HIDE_IDLE` ; `"hideIdle": "default"` : retire l'entrée ;
absent : inchangé. Permis sur un projet ouvert. Même passe d'écriture que `color` / `layout`. Valeur inconnue :
`{ "ok": false, "msg": "…" }` avant toute écriture. `projectSettings` gagne `"hideIdle": "auto|default|none"`.

### `teamToggle` **[CHANGED]**

Refus quand le masquage effectif du projet est désactivé : message
`masquage désactivé pour ce projet : choisir « auto hide » dans le titre de la carte TEAM`.

## v6.6.0 — Gestion des projets (#214 à #219)

> Mêmes méthodes pour la fenêtre native (Wails) et l'interface web (`POST /api/call`). La coque tmux appelle les
> mêmes fonctions de `core` (pas de Dispatch). **Toute** méthode qui reçoit une base, une catégorie ou un nom les
> repasse par `core.ResolveProjectPath` (ci-dessous) : aucun chemin produit hors des bases configurées, même par un
> appel forgé.

### Règle commune — `core.ResolveProjectPath(base, category, name)` **[NEW]**

- `base` : doit être **égale** (après `filepath.Clean`) à l'une des racines `LoadConfig().Roots` ; sinon
  `base inconnue`. Une racine absente du disque (montage perdu) : `base inaccessible`.
- `category` : chemin **relatif** à la base, segments séparés par `/` (catégories imbriquées admises, profondeur
  `maxScanDepth`), vide = directement sous la base. Chaque segment : non vide après `TrimSpace`, ni `.` ni `..`, ni
  `\`, ni caractère de contrôle, ne commence pas par `.`. Chemin absolu refusé.
- `name` : `ValidProjectName` (inchangé) + pas de `..`.
- **Portabilité** (les bases en partage 9P / SMB sont lues par Windows) : sont refusés, sur toutes les plateformes, les
  caractères `: * ? " < > |`, un point ou un espace final, et les noms réservés de Windows — `CON`, `PRN`, `AUX`, `NUL`,
  `CONIN$`, `CONOUT$`, `COM0`–`COM9`, `LPT0`–`LPT9` et leurs variantes en exposant (`COM¹ ²  ³`, `LPT¹ ²  ³`), avec ou sans
  extension, insensible à la casse. Cette règle ne vaut que pour les segments **créés par l'appel** (le nom du
  projet, une nouvelle catégorie) : une catégorie **existante** aux caractères non portables reste listée
  (`projectCategories`) et utilisable si elle passe les contrôles de sécurité (traversée, liens, dossier caché).
- Résultat `<base>/<category>/<name>` ; contrôle final après `filepath.EvalSymlinks` du **parent existant le plus
  profond** : il doit rester sous `EvalSymlinks(base)` (un lien symbolique de catégorie qui sort de la base est
  refusé : `chemin hors des bases`).
- Erreur → `{ "ok": false, "field": "base"|"category"|"name", "msg": "<raison affichée sous le champ>" }`, jamais
  d'écriture disque.

### `projectBases` **[NEW]**

Arguments : `{}`. Résultat :
```json
{ "bases": [ { "path": "/share/MFS/ROOT/CLAUDE_PROJETS/PROJETS", "missing": false } ], "default": "/share/MFS/ROOT/CLAUDE_PROJETS/PROJETS" }
```
`bases` = racines configurées, dans l'ordre de `config.conf`. `default` = la seule base s'il n'y en a qu'une
accessible, sinon la base du projet sélectionné dans l'arbre, sinon `""`.

### `projectCategories` **[NEW]**

Arguments : `{ "base": "<base>" }`. Résultat :
```json
{ "categories": [ { "path": "INFRA", "projects": 4 }, { "path": "PRO/CLIENT_A", "projects": 0 } ] }
```
Sous-dossiers réels de la base **qui ne sont pas des projets** (`isProjectDir` faux), récursivement jusqu'à
`maxScanDepth`, dossiers cachés (`.`) exclus, triés. Une catégorie vide (0 projet) est listée. Base invalide :
erreur de la règle commune.

### `categoryCreate` **[NEW]**

Arguments : `{ "base", "category" }`. Effet : `MkdirAll(<base>/<category>, 0755)` après la règle commune.
Résultat : `{ "ok": true, "path": "INFRA", "existed": false }` — une catégorie existante (même nom, casse comprise)
n'est pas une erreur : `existed: true` (fusion). Un fichier de ce nom : `{ "ok": false, "field": "category", … }`.
L'interface ne l'appelle **qu'à la validation** du dialogue (pas à la frappe) : `create` accepte aussi une catégorie
nouvelle et la crée lui-même (champ `newCategory`).

### `newInfo` **[CHANGED]**

Ajoute : `"bases"` et `"default"` (comme `projectBases`), `"auth": { "token": true, "sshKey": { "<backend>": true } }`
(présence seulement — jamais la valeur du jeton ni la clé), `"template": "v5.11.1"` (tag du template adopté, vide
si inconnu). `roots` reste (alias de `bases[].path`, retiré en v7).

### `create` **[CHANGED]**

Arguments :
```json
{ "base": "<base>", "category": "INFRA", "newCategory": false, "name": "supervision-k8s",
  "source": "empty" | "git" | "template",
  "remote": "git@github.com:moi/projet.git",
  "url": "https://github.com/CCoupel/supervision-k8s.git",
  "image": "…", "backend": "…" }
```
- `base` + `category` + `name` passent par la règle commune ; `base` **n'est plus** un dossier quelconque (avant :
  catégorie ou racine passée telle quelle) — un ancien appel `{base: "<racine>/INFRA"}` est refusé (`base inconnue`) :
  l'interface et le backend sont livrés ensemble.
- `source` (défaut `empty`) :
  - `empty` — « Projet brut » : dossier, `git init`, `remote` `origin` s'il est fourni ; **ni** marqueur
    `init-proposed`, **ni** `/init-project`, **ni** CLAUDE.md minimal. **[CHANGED]** l'interface n'émet plus `raw` (un
    `raw` reçu est ignoré).
  - `template` : `git init` + `remote` facultatif ; marqueur `init-proposed` ; à la **première ouverture**,
    `/init-project` est **proposé** (évènement `initProposal`), jamais lancé d'office.
  - `git` : `url` requise (`https://…` ou `git@…:…` / `ssh://…` ; `file://`, chemin local et options `-…` refusés) ;
    `git clone --` dans le dossier final. Authentification : HTTPS → jeton `GITHUB_TOKEN` de `config.conf` passé par
    `GIT_ASKPASS` (jamais dans l'URL, ni dans `.git/config`, ni dans un journal) ; ssh → clé et `known_hosts` du
    coffre pour `backend` (ou `host`), `GIT_SSH_COMMAND` avec `IdentitiesOnly=yes`, `StrictHostKeyChecking=yes`.
    Exécuté par le processus qui sert l'interface (hub, exe, pod). `remote` ignoré (l'origine est `url`).
- **Asynchrone** pour `git` : résultat immédiat `{ "job": "<id>" }` ; avancement par l'instantané (`newJob`,
  ci-dessous) ; à la fin : projet ouvert comme pour les autres sources. `empty`/`template` : résultat `{ "tab" }`
  comme avant.
- **Échec** (toute source, toute étape) : suppression du dossier du projet **créé par cet appel**, et de la
  catégorie si `newCategory` l'a créée et qu'elle est vide ; rien n'est écrit dans `projects.json`. Le message
  dit ce qui a été nettoyé.

### Instantané — champ `newJob` **[NEW]**

```json
"newJob": { "id": "…", "name": "supervision-k8s", "step": "réception", "pct": 34, "state": "running"|"done"|"failed",
            "msg": "authentification refusée (HTTPS, jeton) — dossier supprimé" }
```
Absent sans création en cours ; une création terminée (`done`/`failed`) reste dans l'instantané 30 s (ou jusqu'à
`createCancel` sur son id, qui la retire). Une création à la fois par launcher (deuxième `create` git : refus
`création en cours`, la place est réservée avant toute écriture).

**`step`** — libellés EXACTS émis (texte affichable, minuscules, accentués) et `pct` global (0–100) :

| `step` | `pct` | quand |
|---|---|---|
| `préparation` | 0 | démarrage, comptage / énumération / compression côté serveur |
| `réception` | 0 → 80 | `Receiving objects` (téléchargement) |
| `résolution des deltas` | 80 → 95 | `Resolving deltas` |
| `extraction` | 95 → 100 | `Updating files` / `Checking out files` |
| `terminé` | 100 | `state: "done"` (projet ouvert) |

`state: "failed"` conserve le dernier `step` et porte `msg` (raison courte, jamais le jeton, + ce qui a été nettoyé).
Un clonage réussi dont l'**ouverture** du projet échoue est `failed` (`msg` : « cloné, mais ouverture impossible : … »),
le dépôt cloné restant en place. En cas d'échec ou d'annulation, **aucune** entrée n'est laissée dans `projects.json`
(l'affectation du backend n'est écrite qu'après un clonage réussi).

### `createCancel` **[NEW]**

Arguments : `{ "job": "<id>" }`. Arrête le clonage (processus tué) puis nettoie comme un échec.

### Évènement `initProposal` **[NEW]** et `initProposalAnswer` **[NEW]**

À la première ouverture d'un projet créé en `template` : `{ "path" }`. Réponse `initProposalAnswer
{ "path", "run": true|false }` : `true` tape `/init-project` dans le leader (refusé sans retirer le marqueur tant que le
leader n'est pas prêt) ; `false` (« Plus tard ») ne le tape pas. Le marqueur `.claude-launcher/init-proposed` (exclu de
git par `.git/info/exclude`, jamais commité) reste tant que `/init-project` n'a pas été lancé : « Plus tard » ⇒
reproposé au lancement suivant du launcher (une fois par processus). Seul un projet connu portant le marqueur est
accepté. Coque tmux : même marqueur, même règle (question `[o/N]` à l'ouverture, retiré sur `o`).

### `projectMoveInfo` **[NEW]** (complété 2026-11-21)

Arguments : `{ "path" }`, et facultativement la destination envisagée `{ "base", "category", "newCategory", "name" }`
(appelée à la frappe par le dialogue, maquette B « ce qui change », sans rien écrire). Résultat :
```json
{ "base": "…", "category": "INFRA", "name": "supervision-k8s", "key": "infra-supervision-k8s",
  "open": false, "blockers": [ "projet ouvert dans ce launcher" ],
  "dest": { "ok": true, "path": "/srv/projets/INFRA/supervision-k8s", "key": "infra-supervision-k8s",
            "keyChanged": false, "crossDevice": true, "exists": false, "field": "", "msg": "",
            "impacts": [ { "what": "dir", "from": "…", "to": "…" }, { "what": "ctr", "from": "infra-supervision-k8s", "to": "" },
                         { "what": "assign", "value": "srv1-docker" }, { "what": "conf", "keys": ["PROJECT_COLORS"] },
                         { "what": "history", "from": "…", "to": "…" },
                         { "what": "trust", "label": "Approbation de l'environnement : conservée" } ] },
  "pending": { "id": "m-20261121-0943-1", "from": "…/INFRA/supervision-k8s", "to": "…/MONITORING/supervision",
               "fromKey": "infra-supervision-k8s", "toKey": "monitoring-supervision",
               "step": "trust", "done": ["dir", "assign", "conf", "history"], "msg": "…", "at": "2026-11-21T09:43:00Z" } }
```
- `key` : clé actuelle (`CtrName`, nom tmux / pod / `/files/<clé>`). `dest` : absent sans destination ; `dest.key` =
  clé **recalculée** pour la destination (`CtrName` du nouveau chemin), `keyChanged` si elle diffère ; `crossDevice` :
  la destination est sur un autre système de fichiers (copie puis suppression) ; `exists` : la destination existe
  déjà (`ok: false`) ; erreur de la règle commune → `ok: false`, `field`, `msg`. `impacts` : lignes du tableau « ce
  qui change ». Champ `label` (texte affiché tel quel) : sur la ligne `trust`, toujours (cette ligne n'existe que si
  le projet a une entrée dans `trust.json`) ; sur la ligne `conf`, seulement quand la clé (nom du dossier) est
  partagée avec un autre projet de même nom. Seules les étapes qui changent quelque chose ont une ligne : `conf` absent si la clé ne change pas et qu'aucune
  entrée n'existe, `ctr` absent sans conteneur ni StatefulSet).
- `blockers` : projet ouvert ici (fenêtre tmux, onglet), ouvert par un autre launcher (présence #176), conteneur ou
  pod **en cours d'exécution**, déplacement inachevé (`pending`). Vide = déplaçable.
- `pending` : entrée de `moves.json` dont `from` **ou** `to` est `path` (le projet peut déjà être sous sa
  destination si l'étape `dir` est faite) ; absent sinon. `done` : étapes terminées et non annulées, dans l'ordre ; `step` : la première étape non faite — celle d'où « Reprendre » rejoue.

### `projectMove` **[NEW]**

Arguments : `{ "path", "base", "category", "newCategory": false, "name" }`. Reprise et annulation d'un déplacement
inachevé : `projectMoveResume` / `projectMoveAbort` (ci-dessous).
- Refus si `blockers` non vide (`{ "ok": false, "msg" }`), destination identique, destination existante, ou règle
  commune KO. Pas de fermeture implicite : l'interface propose « Fermer le projet » (`close` existant) avant.
- Étapes, dans l'ordre, consignées dans le journal `moves.json` (dossier de config, sous verrou `WithFileLock`) :
  1. `dir` : `os.Rename` ; si `EXDEV` (autre système de fichiers) → copie complète vers `<dest>.moving-<id>`,
     fsync des fichiers et dossiers, contrôle du contenu (entrées, tailles et **SHA-256 de chaque fichier**, liens,
     aucune entrée en trop), jalon `copy-done` au journal, rename en `<dest>`, puis suppression de la source ;
  2. `assign` : clé de `projects.json` (chemin) reportée ;
  3. `conf` : entrées de `config.conf` du projet (`PROJECT_COLORS`, organisation, `PROJECT_HIDE_IDLE`) reportées
     si la clé change (une seule écriture, `SaveConfig`) ;
  4. `history` : dossier `projects/<chemin encodé>` de la config de claude (`ProjectDirName`) renommé ;
  5. `trust` : la clé `RemotePath` du projet dans `trust.json` suit (état et empreinte conservés — un projet cloné
     approuvé ne redemande rien ; sous verrou, `.bak` avant écriture ; `trust.json` illisible : l'étape échoue
     **seulement** si le projet porte un environnement (`env.yaml` / `env-template.yaml`), sinon elle est sans objet) ;
  6. `ctr` : ancien conteneur / StatefulSet + pod `<ancienne clé>` (arrêtés) supprimés — recréés au nouveau nom à
     la prochaine ouverture.
  Nom tmux, URL `/files/<clé>/…` et `CL_BROWSER_PATH_MAP` dérivent du chemin : rien à écrire.
- **Exclusion et sûreté** : un verrou par projet (source ET destination) est tenu de la vérification des blockers à la
  fin (refus « un déplacement est déjà en cours pour ce projet » ; reprise et annulation comprises) ; les blockers sont
  revérifiés juste avant `dir` et avant `ctr` (jamais de suppression d'un conteneur démarré entre-temps : échec propre et
  retour arrière). La copie entre systèmes de fichiers est durable (fsync des fichiers et dossiers) et contrôlée sur le
  contenu (SHA-256) avant toute suppression de la source ; dates et liens symboliques (relatifs et absolus) sont
  recopiés tels quels. `moves.json` illisible : tout déplacement refusé (« restaurez moves.json.bak ou supprimez
  moves.json »), jamais réécrit. `trust.json` illisible : ne bloque que les projets portant un environnement.
- Échec à l'étape N : étapes N-1…1 annulées dans l'ordre inverse (l'étape `ctr`, non réversible, est la dernière). Étapes : `dir`, `assign`, `conf`, `history`, `trust`, `ctr`.
  Résultat `{ "ok": false, "step": "ctr", "msg", "rolledBack": true }`. Retour arrière lui-même en échec :
  `{ "ok": false, "rolledBack": false, "state": "partial", "done": ["dir","assign"], "msg" }` ; l'entrée du journal
  reste, le projet porte le blocker « déplacement inachevé » et l'action propose « Reprendre » (rejoue depuis
  l'étape en échec) ou « Annuler » (retour arrière).
- Succès : `{ "ok": true, "path": "<nouveau chemin>", "key": "<nouvelle clé>" }`, arbre relu, sélection suivie.

### `projectMoveResume` **[NEW]** et `projectMoveAbort` **[NEW]** (2026-11-21)

Arguments : `{ "id" }` (`pending.id` de `projectMoveInfo`). Sous le verrou du journal **et** le verrou par projet
(source et destination de l'entrée, cf. « Exclusion et sûreté ») ; entrée relue sous ces verrous ; l'entrée doit exister (sinon
`{ "ok": false, "msg": "aucun déplacement inachevé" }`) et le projet ne doit avoir **aucun autre** blocker (ouvert,
conteneur actif).
- `projectMoveResume` (« Reprendre ») : rejoue les étapes restantes à partir de `pending.step` (les étapes de
  `done` ne sont pas refaites ; chaque étape est idempotente : `dir` déjà à destination, entrée déjà reportée, ancien
  conteneur déjà absent = succès). Résultat comme `projectMove` : succès `{ "ok": true, "path", "key" }` (entrée
  retirée du journal) ; nouvel échec → retour arrière comme `projectMove` (`rolledBack: true`, entrée retirée) ou
  `state: "partial"` (entrée mise à jour : `step`, `done`, `msg`).
- `projectMoveAbort` (« Annuler ») : annule les étapes de `done` dans l'ordre inverse (l'étape `ctr`, si faite, ne
  s'annule pas : l'ancien conteneur est recréé à la prochaine ouverture). **`config.conf`** (étape `conf`, ici comme dans le
  retour arrière de `projectMove`) est rétabli à l'**équivalent sémantique** de l'état initial — mêmes clés, mêmes
  valeurs pour le projet, reste du fichier (autres projets, commentaires) inchangé — **pas à l'identique octet** :
  l'entrée réécrite peut changer de place (fin du littéral), prendre la forme `["clé"]="valeur"` (équivalente pour
  bash à `[clé]=valeur`), et un commentaire de fin de ligne de l'entrée retirée reste seul sur sa ligne. Les autres
  étapes (`dir`, `assign`, `history`) rétablissent l'état exact. Succès `{ "ok": true, "path": "<chemin
  d'origine>", "key": "<clé d'origine>", "rolledBack": true }` (entrée retirée) ; échec `{ "ok": false, "state":
  "partial", "done", "msg" }` (entrée mise à jour).
- Les deux relisent l'arbre et suivent la sélection. Aucun traitement automatique au démarrage : l'entrée reste en
  `pending` jusqu'au choix de l'utilisateur (blocker « déplacement inachevé » affiché sur le projet).
- Coque tmux : même choix depuis F2 → « déplacer / renommer » sur un projet en `pending` (touches `r` reprendre,
  `a` annuler).

### `launcherInfo` **[NEW]** (#219)

Arguments : `{}`. Résultat :
```json
{ "running": "v6.5.0", "installed": "v6.6.0", "binChanged": true, "mode": "shell" | "desktop" | "web" | "pod" }
```
- `binChanged` : le fichier de `SelfExe()` n'est plus celui du démarrage (inode/date/taille, ou `(deleted)`).
- `installed` : version du binaire sur disque (`<exe> version`, délai 3 s ; vide si illisible).
- Instantané : `launcher` reprend `running`, `installed`, `binChanged` pour le bandeau (une seule branche : « vX
  installée — Relancer »). **[révision GATE 2]** pas de champ `stale` ni de branche « processus anciens » dans
  l'interface web / native : les processus `mirror` / `layout-watch` n'existent que dans la coque, qui a sa propre
  annonce (ci-dessous). Pas de champ `backup` (aucun retour arrière dans l'interface).

### Processus anciens de la coque — `core.FindStaleProcs` (#219)

Coque Linux seulement (hors Linux : liste vide, pas de parcours de `/proc`). Retient un processus de `/proc` si :
- `argv[0]` a pour **nom de fichier le nom du binaire courant** (`claude-launcher-ng2`) et `argv[1]` ∈ {`mirror`,
  `layout-watch`} — un processus d'un autre programme portant ces arguments n'est jamais retenu ;
- son `CL_INNER_SOCKET` (environnement, défaut `claude-ng2`) est celui de ce launcher (pas d'action sur le serveur
  tmux d'un autre launcher ou d'un test) ;
- son `/proc/<pid>/exe` n'est **pas** le binaire courant (`os.SameFile`).

### Coque — touche `ctrl+r` contextuelle **[CHANGED]** (#219)

- Annonce affichée (binaire changé, ou processus anciens restants) : `ctrl+r` demande la confirmation (« Relancer ?
  … sessions gardées (o/y) ») puis relance comme `relaunch` en mode `shell`. Un clic sur l'annonce fait de même.
- Sans annonce : `ctrl+r` garde son rôle actuel (rescan).

### `relaunch` **[NEW]** (#219)

Arguments : `{ "confirm": true }` (sans `confirm` : refus — la confirmation est faite par l'interface).
Effet selon `mode` :
- `desktop` / `web` : `restartApp` (binaire installé relancé, `CL_NO_UPDATE=1`, port libéré, ancien processus
  quitté).
- `shell` : panes de la coque (`@cl` nav, cartes, état) relancés par `respawn-pane -k` avec le binaire installé ;
  vignettes `mirror` relancées par `respawn-pane -k` ; `layout-watch` anciens (`FindStaleProcs`) arrêtés (`SIGTERM`,
  puis `SIGKILL` après 2 s) et relancés par `run-shell -b` pour leur fenêtre. **Jamais** de `kill-session` ni de
  `kill-server` de `claude-hub` : sessions et panes des projets intacts.
- `pod` : sortie du processus (code 0) — le conteneur du launcher est redémarré par Kubernetes ; les pods des
  projets ne sont pas touchés.
Résultat : `{ "ok": true }` avant la relance (l'interface se reconnecte), ou `{ "ok": false, "msg" }`.

### ~~`rollback`~~ **[RETIRÉ]** (#218, révision GATE 2)

Aucun retour arrière dans l'interface (ni Dispatch, ni bandeau, ni touche de coque). Le retour à la version
précédente est une **procédure manuelle documentée** (guide `ng2/docs/`, section mise à jour) : quitter le
launcher, renommer `<exe>.bak-v<précédente>` en `<exe>`, relancer ; l'exe sauvegardé (v6.6.0) peut être gardé à côté.

### Sauvegarde avant mise à jour (#218) **[CHANGED]**

`InstallBinary` / `ReplaceExecutable` : avant remplacement, le binaire courant devient
`<exe>.bak-v<version courante>` (Windows : renommage de l'exe en cours d'exécution ; Linux : copie atomique, le
renommage par-dessus restant le mécanisme de remplacement). **Une seule** sauvegarde gardée : les autres
`<exe>.bak-v*` sont supprimées après une installation réussie (une sauvegarde verrouillée est retentée au démarrage).
Même convention que la sauvegarde du hub par `deployer` (`claude-launcher-ng2.bak-v<précédente>`). Échec de
l'écriture du nouveau binaire : l'exe d'origine est remis en place (comportement `swapRunningExe` conservé). Pas de
version « écartée » (`update-skip` retiré avec le retour arrière).

### Écriture de `config.conf` (#217) **[CHANGED]**

`SaveConfig` (et donc `ApplyProjectConf*`, `configApply`, `projectApply`), `EnsureConfig` : temporaire
`.config.conf.tmp-*` du même dossier, `0600`, `fsync`, `rename`, puis `fsync` du dossier (Unix). Windows : rename
retenté (5 essais, attentes 50/100/200/400 ms) sur `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION`, puis erreur explicite
(`config.conf verrouillé par un autre programme`) ; l'ancien fichier reste intact. La copie `.bak` est écrite de
la même façon. `EnsureConfig` : création exclusive par temporaire + lien/rename sans écrasement. Au démarrage, les
`.config.conf.tmp-*` de plus de 10 min du dossier de config sont supprimés. Aucun changement d'API.

### Approbation de l'environnement d'un projet cloné (#215, amendement audit LOT-2.2) **[NEW]**

Un dépôt cloné n'est pas de confiance : son `.claude-launcher/env.yaml` et son `env-template.yaml` (image, paquets,
`setup`, `on_start`, `watch`, `mounts`, `local`, `prefer`) ne sont **jamais appliqués sans accord**.

**Registre `trust.json`** (dossier de config **partagé** `<CL_ROOT_BASE>/.config/claude-launcher-ng2/`, à côté de
`projects.json`, comme le coffre des secrets #201 : l'exe Windows, le hub et le pod partagent les approbations ;
`CL_CONFIG_DIR` l'emporte, sans racine de base : dossier de config du launcher ; **jamais dans le projet**, qu'un
dépôt pourrait fournir) — clés = chemin du projet vu des backends (`RemotePath`, comme `projects.json`), écriture
atomique sous `WithFileLock`, **copie `trust.json.bak` avant chaque écriture** :
```json
{ "/share/…/INFRA/supervision-k8s": { "state": "pending" | "accepted" | "ignored" | "none", "sha": "<sha256>",
  "source": "https://github.com/CCoupel/supervision-k8s.git", "image": "debian:12", "at": "2026-11-20T10:00:00Z" } }
```
- `sha` : SHA-256 du contenu de `env-template.yaml` puis `env.yaml` (absent = vide). **Comparé à chaque ouverture.**
- `image` : socle choisi à la création (gardé par « Ouvrir sans »).
- **TOUT projet cloné est enregistré** : l'entrée `pending` est posée **avant** le clonage (un clone interrompu ne devient
  jamais de confiance ; retirée par l'annulation de la création si le clonage échoue), puis, à la fin d'un clonage
  réussi, elle reste `pending` si le dépôt porte `env.yaml` / `env-template.yaml`, ou devient **`none`** (aucun
  environnement ; `sha` des fichiers absents). Pas d'entrée = projet de confiance (projets existants, `empty`, `template`).
- **Re-demande sur changement d'empreinte (décision utilisateur, remplace « choix définitif »)** : état effectif =
  `pending` dès que `sha` ≠ empreinte actuelle des fichiers, pour `accepted`, `ignored` **et `none`** (un `env.yaml`
  qui apparaît après un `git pull` est redemandé). **Aucune différence n'est affichée** : la question présente
  l'environnement courant (`changed: true` dit seulement « a changé depuis l'approbation »). Les écritures de
  `env.yaml` **faites par le launcher lui-même** (F2, réglages du projet) mettent `sha` à jour — sauf si les fichiers
  avaient déjà été modifiés par le dépôt avant l'écriture (jamais béni). « Revoir » remet l'entrée à `pending`.
- **Migration** : au démarrage (`shell`, `desktop`), un `trust.json` resté dans le dossier de config LOCAL du poste (et
  absent du registre partagé) est **fusionné** dans le registre partagé : jamais de perte — une entrée absente est
  ajoutée ; en cas de désaccord, l'état le plus **RESTRICTIF** l'emporte (`pending` > `ignored` > `accepted` = `none` ;
  même sévérité mais empreintes différentes, ou `accepted` face à `none` → `pending`) — le registre partagé peut donc
  être resserré par un registre local plus strict, jamais assoupli. Écart journalisé, `trust.json.bak` avant l'écriture,
  l'ancien fichier est conservé. Registre partagé illisible : rien n'est réécrit (échec fermé ci-dessous).
- **Échec fermé** : `trust.json` présent mais vide ou illisible → tout projet portant un environnement est `pending`
  (`ErrTrustBroken`, qui est aussi `ErrEnvNotApproved`), le fichier n'est **jamais réécrit** (toute écriture est
  refusée) ; restaurer `trust.json.bak` ou supprimer le fichier. Un projet sans environnement n'est pas concerné.
  **Message de reprise** (fenêtre native, web et coque — erreur de `LoadEnv`, réponse de `envTrustAnswer`, champ
  `broken` d'`envTrustInfo` / de l'évènement `envTrust`, ligne rouge de l'écran de la coque) : « registre d'approbation
  illisible (<chemin de trust.json>) : restaurez trust.json.bak ou supprimez trust.json pour repartir de zéro ».
  Supprimer `trust.json` repart de zéro : les projets déjà clonés n'ont plus d'entrée (de confiance) ; restaurer
  `trust.json.bak` rend l'état précédent la dernière écriture.

**`core.EnvTrust(path)`** → état effectif : `trusted` (pas d'entrée) | `pending` | `accepted` | `ignored` | `none`.
**`LoadEnv`** : `pending` → refus (`ErrEnvNotApproved` ; `ErrEnvChanged` quand l'empreinte a changé) pour toute
préparation de conteneur ; `ignored` (empreinte à jour) → `EnvSpec{Image: entrée.image}` seul (rien d'autre du dépôt).
Projet affecté à l'**hôte** : aucune question (env.yaml inutilisé) ; elle vient au premier passage en conteneur (F2) ou
à l'ouverture en conteneur.

### `open` **[CHANGED]** — garde d'approbation

Projet en conteneur et `EnvTrust` = `pending` : rien n'est démarré, résultat
`{ "needTrust": true, "path" }` et évènement `envTrust` (ci-dessous). Les autres cas : inchangés.

### Évènement `envTrust` **[NEW]** et `envTrustInfo` **[NEW]**

`envTrustInfo { "path" }` (et charge utile de l'évènement) :
```json
{ "path": "…", "state": "pending", "source": "https://github.com/…", "sha": "<sha courant>",
  "chosenImage": "debian:12",
  "spec": { "image": "…", "packages": [], "packagesByManager": {}, "setup": [], "onStart": [], "watch": [],
            "mounts": [ { "path": "/var/run/docker.sock", "ro": false } ], "local": [], "prefer": "" },
  "files": { "env.yaml": "<texte>", "env-template.yaml": "" },
  "changed": false, "broken": "",
  "risk": { "exec": 3, "hostMounts": 1, "packages": 4, "watch": 1, "local": 1, "scripts": ["./scripts/install.sh"] },
  "scriptNote": "ce script n'est pas couvert par l'approbation : sa version courante sera exécutée" }
```
`risk.exec` = nombre de commandes `setup` + `on_start`, `risk.hostMounts` = montages hors du projet, `risk.packages` =
paquets installés (`packages` + `packages_by_manager`), `risk.watch` / `risk.local` = entrées `watch` / `local`. `risk.scripts` = scripts **du dépôt** que `setup` / `on_start`
appellent (jetons de chemin relatif — `./x`, `../x`, `dir/x` — ou d'extension de script `.sh` `.py` `.ps1`…, hors URL,
option, chemin absolu ; heuristique qui signale) ; `scriptNote` (non vide s'ils existent) : « ce script n'est pas couvert
par l'approbation : sa version courante sera exécutée » — seuls `env.yaml` / `env-template.yaml` sont couverts par
l'empreinte, jamais les scripts qu'ils appellent.
`broken` : message de reprise quand le registre est illisible (vide sinon). `changed` : la question revient parce que les fichiers ont changé depuis l'approbation (message « l'environnement du
dépôt a changé depuis l'approbation », sans différences). Textes affichés tels quels, échappés (jamais interprétés en
HTML ; en terminal : ESC, C0, C1, DEL **et caractères invisibles ou bidirectionnels** U+200B–200F, U+202A–202E,
U+2066–2069, U+061C, U+FEFF remplacés par `·`, texte retourné à la ligne, jamais tronqué : une commande exécutée se lit
en entier).

### `envTrustAnswer` **[NEW]**

Arguments : `{ "path", "choice": "accept" | "ignore" | "cancel", "sha": "<sha de envTrustInfo>" }`.
- `sha` différent du contenu actuel (fichier modifié pendant la question) : `{ "ok": false, "msg": "l'environnement a
  encore changé", "retry": true }` — l'interface recharge `envTrustInfo`.
- `accept` → `state: accepted` (empreinte courante), puis ouverture ; `ignore` → `state: ignored`, ouverture avec le seul
  socle `image` ; `cancel` → rien n'est écrit, rien n'est ouvert.
- Résultat : comme `open` (`{ "tab" }`) ou `{ "ok": true }` pour `cancel`.

### `projectSettings` / `projectApply` — `envTrust` **[NEW]**

`projectSettings` gagne `"envTrust": { "state", "source", "at" }` (absent pour un projet de confiance).
`projectApply { "envTrust": "review" }` remet l'entrée à `pending` (« Revoir » : la question revient à la prochaine
ouverture). Permis projet fermé seulement.

### Coque tmux

Même garde à l'ouverture : écran de la question (image, paquets, commandes, montages),
touches `a` accepter, `s` ouvrir sans, `Échap` annuler, `v` fichiers bruts (maquette retenue A,
`docs/mockup/v6.6.0/ui/clone_trust__approbation_env.html`).

### `env.yaml` d'un projet refusé tant que le projet ou son conteneur tourne (#216, complément LOT-3, décision 2026-11-21) **[CHANGED]**

Comme déplacer / renommer et backend / image : toute **écriture de l'`env.yaml` d'un projet** (paquets, setup,
on_start, watch, mounts, local, prefer, image de l'env) est refusée tant qu'un **blocker** de #216 s'applique.

- **Blockers** : ceux de `projectMoveInfo` (`core.MoveBlockers`, hors « déplacement inachevé ») — projet ouvert dans
  ce launcher (fenêtre tmux, onglet), ouvert par un autre launcher (présence #176), conteneur ou pod du projet **en
  cours d'exécution** (ici ou ailleurs). Contrôle **côté core**, en deux temps à chaque écriture (60ae84f) :
  1. **contrôle complet**, hors verrous, au moment de l'enregistrement : interroge les moteurs (conteneur / pod listé,
     présence des autres launchers) — c'est lui qui attrape un conteneur démarré **après l'ouverture de la page** ;
  2. **revérification rapide sous le verrou d'`env.yaml`**, juste avant l'écriture : porte sur l'**état mémorisé**
     (onglet ouvert, session tmux vivante, conteneur vu actif par le contrôle 1), **sans** re-lister les moteurs.
  Limite admise : un conteneur démarré dans la fenêtre courte entre le contrôle 1 et l'écriture n'est pas vu ; le
  changement d'`env.yaml` s'applique alors à sa prochaine ouverture (pas de recréation du conteneur en cours).
- **Projet sans backend conteneur** (sur l'hôte) : jamais « non vérifiable » — seuls l'onglet / la session tmux
  comptent ; un échec d'un moteur conteneur ne le concerne pas.
- **Backend injoignable (décision utilisateur, 2026-11-21)** : si l'état du conteneur ou la présence d'un autre
  launcher **ne peuvent pas être vérifiés** (backend injoignable) et que le projet **n'est pas ouvert ici**, l'écriture
  est **autorisée** : `projectApply` → `{ "ok": true, "warn": "état du conteneur inconnu (backend injoignable) :
  s'appliquera à la prochaine ouverture" }`, `configSave` / `configApply` → `{ "saved": true, …, "warn": "…" }`. Refus
  **seulement** sur blocker **confirmé** (ouvert ici, autre launcher confirmé, conteneur actif confirmé). Le
  déplacement / renommage (#216) reste fail-closed (backend injoignable → refus).
- **Backend / image : fail-closed**, comme le déplacement — changement plus risqué (conteneur recréé, sessions
  perdues si le projet tourne ailleurs) : état non vérifiable → **refus** `{ "ok": false, "field": "env", "msg":
  "état du conteneur inconnu (backend injoignable) : changement de backend / image refusé", "blockers" }`, jamais
  l'avertissement d'`env.yaml`.
- **« Non vérifiable »** couvre **le délai dépassé ET l'échec rapide** du backend (moteur absent, connexion refusée,
  erreur d'authentification, réponse illisible) : dans tous ces cas l'état est inconnu — `env.yaml` : autorisé avec
  `warn` ; backend / image et déplacement : refus.
  Seul compte le **moteur du projet** (backend affecté au projet dans `projects.json`) : l'échec d'un **autre**
  backend configuré est ignoré et ne rend pas le projet « non vérifiable ».
- **Méthodes concernées** :
  - `projectApply` avec `env` : refus **avant toute écriture** (même ordre que backend/image : contrôles sans écriture
    d'abord) — `{ "ok": false, "field": "env", "msg": "<raison>", "blockers": ["…"] }` ; les autres parties de la même
    demande ne sont pas écrites non plus (couleur, organisation, masquage envoyés **seuls** restent permis projet
    ouvert : ils ne passent pas par cette garde).
  - `configSave`, `configApply`, `configValidate` sur `kind: "project-env"` (éditeur YAML / formulaire de l'env du
    projet, `path`) : `configSave` / `configApply` → même refus `{ "ok": false, "field": "env", "msg", "blockers" }` ;
    `configValidate` reste permis (lecture) ; `configOpen` ajoute `"readOnly": true` et `"readOnlyReason"`
    (**écart d'implémentation accepté** : `configModel` n'a pas de modèle structuré pour `project-env`, il n'en reçoit
    donc pas).
  - `ApplyExec` / `execApply` / `projectApply.image|backend` : refus inchangé (déjà en place), même forme
    `{ "ok": false, "field": "env", "msg", "blockers" }` pour un projet ouvert ici.
- **`msg`** (une raison, la première blocker) : « projet ouvert — fermez le projet pour modifier son environnement »,
  « projet ouvert par un autre launcher (<hôte>) — … », « conteneur du projet en cours d'exécution — … ».
- **`projectSettings`** gagne `"envLocked": true|false` et `"envLockReason": "<msg>"`, calculés **sans interroger les
  moteurs** (ouvert ici, session vivante vue, conteneur actif vu à la dernière lecture) — indicatif ; le contrôle
  complet est fait à l'écriture. L'interface grise les sections
  `env.yaml` du formulaire et l'éditeur YAML (lecture seule) avec cette mention ; un refus serveur (autre launcher,
  conteneur démarré depuis l'ouverture de la page, vu par le contrôle complet à l'écriture) affiche `msg`.
- **Coque tmux** : F2 → entrées d'environnement grisées et mention « fermez le projet pour modifier son
  environnement » ; écriture refusée par le même contrôle core.
- **Exceptions (jamais bloquées)** : écritures du launcher lui-même liées à la création et à l'approbation — fin de
  `create` (clone / `ApplyExec` de création, projet pas encore ouvert), `envTrustAnswer` (`accept` / `ignore`, appelé
  **avant** le démarrage du conteneur, `open` étant suspendu par `needTrust`), étape `trust` de `projectMove`. Ces
  chemins n'appellent pas la garde (testés).
- Couleur, organisation, masquage des inactifs (`config.conf`) : inchangés, à chaud.

## v6.6.0 — LOT-4 : config à chaud, effet des options, éléments cachés (#225, #226, #227)

### Prise en compte à chaud de `config.conf` (#225) **[CHANGED]** (pas de nouvelle méthode)

- **Relecture par date** : `App.conf()` relit `config.conf` si son `mtime` (ou sa taille) a changé depuis la dernière
  lecture, au plus une fois par seconde (pas de surveillance de fichier : 9P / MooseFS). Cette relecture passe
  **avant** toute recopie dans `settings.json` (`SyncLauncherEnv`) et toute action qui dépend de la config : ouverture
  d'un projet (`prepare`), création, `refreshProject`, lecture des milestones, `relaunch`. Un `config.conf` invalide
  garde la dernière copie valide et le signale (message de pied, comme le chargement).
- **Recopie dans `settings.json`** : `configApply`, `configSave` (éditeur) et `configReload` appellent
  `SyncLauncherEnv` avec la config relue. Résultat de `configApply` / `configSave` : champ `sync`
  (`{ "ok": true }` ou `{ "ok": false, "msg" }`).
- **Jamais de valeur plus ancienne** : `SyncLauncherEnv` compare le `mtime` de la config utilisée à celui de
  `config.conf` et relit si besoin avant d'écrire (garde contre une copie mémoire périmée).
- **Coque tmux** : le `nav` relit `config.conf` par date (même règle, à chaque tour) sans être relancé ; les
  réglages lus seulement au démarrage (`Roots`, `CLAUDE_CONFIG_DIR`) restent à « relance du launcher » (#226).
- `Roots` (racines) et `CLAUDE_CONFIG_DIR` ne sont **pas** appliqués à chaud (effet `launcher`).

### `configModel` — champ `effect` par option **[NEW]** (#226)

Chaque entrée de `settings[]` (kind `config.conf`, puis `backends.yaml`, `hub`, `env.yaml`) gagne :
```json
{ "key": "CLAUDE_DISABLE_MOUSE", "effect": "claude", "effectHelp": "recopié dans settings.json à l'enregistrement ; lu par claude à son démarrage" }
```
- `effect` ∈ `immediate` (appliqué dès l'enregistrement) | `project` (à la prochaine ouverture d'un projet) |
  `claude` (relance des sessions claude déjà ouvertes ; les nouvelles l'ont) | `launcher` (relance du launcher, #219).
- Valeur **pour l'interface qui appelle** (H5, défaut retenu) (fenêtre native / web : un tableau ; coque : un autre quand il diffère) —
  table unique dans `core` (`OptionEffect(key, iface)`), tirée du diagnostic
  `_work/reports/dev-frontend-diag-config-a-chaud-20261121.md` corrigé par #225 (ex. `CLAUDE_DISABLE_MOUSE`,
  `CLAUDE_EXPERIMENTAL_TEAMS`, `EXTRA_ENVS`, `GITHUB_TOKEN` → `claude` ; `CLAUDE_OPTIONS`, `RESUME_*` → `project` ;
  `GITHUB_DIR(S)`, `CLAUDE_CONFIG_DIR` → `launcher` ; `TEAM_HIDE_IDLE*`, `LAYOUT_*`, `USAGE_REFRESH_SEC`,
  `COLOR_PALETTE` → `immediate`). Clé inconnue : `effect` absent (pas de pastille).
- `effectHelp` : **[CHANGED — maquette retenue A révisée]** remplacé par `effectHow`, contenu de la **bulle** affichée au
  survol, au focus clavier ou à l'appui de la pastille :
  ```json
  "effectHow": { "why": "recopiée dans settings.json dès l'enregistrement ; lue par claude à son démarrage",
                 "do": "Rafraîchir chaque projet ouvert ; les nouvelles sessions l'ont déjà",
                 "shell": "F5 sur le projet",
                 "action": "refresh" | "relaunch" | "reopen" | "" }
  ```
  `why` : pourquoi cet effet ; `do` : quoi faire (fenêtre native / web) ; `shell` : procédure dans la coque Linux
  (ex. `relaunch` → « ctrl+r quand l'annonce de relance est affichée, sinon Échap puis l puis relancer
  claude-launcher-ng2 ») ; `action` : lien d'action de la bulle — `relaunch` → `relaunch` (#219), `refresh` →
  `refreshProject` des projets ouverts concernés (#158), `reopen` → aucun appel (texte seul), `""` pour `immediate`.
  Textes en français, produits par `core` (même table que `effect`).

### `configApply` / `configSave` — champ `apply` **[NEW]** (#226)

Après un enregistrement réussi :
```json
"apply": { "changed": [ { "key": "CLAUDE_DISABLE_MOUSE", "effect": "claude" } ],
           "relaunch": false,
           "projects": [ { "path": "…/Claude-Launcher", "name": "Claude-Launcher", "for": ["claude"] } ] }
```
- `changed` : options dont la **valeur effective** a changé (pas les commentaires), avec leur effet.
- `relaunch` : vrai si une option `launcher` a changé (l'interface propose « Relancer le launcher », `relaunch` #219).
- `projects` : projets **ouverts** concernés par une option `claude` ou `project` (« Rafraîchir », `refreshProject`
  #158). Aucune action automatique (H6, décision utilisateur) : bandeau de rappel limité aux options modifiées, actions
  proposées seulement (maquette retenue `docs/mockup/v6.6.0/ui/config_ui__effet_des_options.html`).
- `note` (texte global produit par `core`, `ConfigReloadNote`) **par type** (correction revue LOT-4.2) :
  - `config.conf` : **retiré** au profit de `effect` / `apply` (absent de la réponse) ;
  - `backends.yaml`, `hub` (« Ce poste »), `env.yaml` du launcher et `project-env` : **conservé** (textes actuels :
    « relu : backends, pools… », « pris en compte à la prochaine ouverture du projet… ») tant que ces types n'ont pas
    leurs pastilles d'effet — l'interface l'affiche après l'enregistrement. Pastilles de ces types : hors LOT-4.2.

### `secretReveal` **[NEW]** (#227)

Arguments : `{ "kind": "config.conf", "key": "GITHUB_TOKEN" }` (plus tard : toute entrée `type: "secret"` d'un
`configModel`). Résultat : `{ "ok": true, "value": "<valeur>" }` ou `{ "ok": false, "msg" }`.
- **Seules** les clés de type `secret` du modèle sont admises (liste fermée côté `core`) ; autre clé : refus.
- La valeur n'est **jamais** dans `configModel`, un instantané, un évènement, un message d'erreur ni un journal ;
  le journal des écritures de secrets consigne seulement « révélé : clé, interface, heure » (jamais la valeur, ni
  longueur, ni empreinte).
- **Accès web** (H7, décision utilisateur) : refusé (`msg: "indisponible depuis un accès distant"`) quand la requête vient de l'adresse
  publique (`url` de `desktop_web`, #171) ou d'un hôte autre que la boucle locale ; admis depuis la fenêtre native
  et l'accès web local (`127.0.0.1` / `::1`, session valide, `Origin` contrôlée comme les autres appels).
  Réponse HTTP `Cache-Control: no-store`. Au plus 10 révélations par minute et par session.
- Côté interface (maquette retenue A, œil dans le champ, `docs/mockup/v6.6.0/ui/config_ui__element_cache.html` —
  **même composant pour tous les éléments cachés**) : valeur gardée en mémoire le temps de l'affichage seulement
  (re-masquage, H8 : clic, 30 s, changement de rubrique, fermeture), jamais écrite dans le DOM d'un champ éditable ni dans le stockage du navigateur.
- `configModel` : entrée secrète gagne `"reveal": true|false`, **toujours présent** pour une entrée `type: "secret"`
  (jamais omis : `false` est envoyé explicitement pour un accès distant — l'œil est grisé ; absent seulement pour une
  entrée non secrète).

## v6.7.0 — Fiabilisation, /start-session, teamleaders en attente (#220, #221, #222, #223, #231)

### Écriture bornée de `config.conf` (#220) **[CHANGED]**

- Nouvelle option `config.conf` `SHARE_WRITE_TIMEOUT` (`int`, secondes, défaut `10`, bornes 2–120, rubrique
  « Projets », libellé « Délai d'écriture sur le partage (s) », `effect: immediate`).
- `core` : la séquence lecture-modification-écriture de `config.conf` déclenchée par un clic (`ApplyProjectConf*` :
  bascule d'organisation `applyLayoutFirst`, œil de masquage, couleur via `projectApply`) passe par une attente bornée
  (`core.WithinShare(d, fn)`) : au-delà du délai, réponse rendue tout de suite, l'écriture continue en tâche de fond
  (un appel système bloqué ne s'interrompt pas). **Une seule** écriture abandonnée à la fois par fichier : tant
  qu'elle est bloquée, les écritures suivantes du même fichier échouent tout de suite (même message), sans nouvelle
  goroutine. Aucun verrou (`layoutJob.writeMu`, `confMu`, verrou fichier `.lock` #176) n'est tenu par l'appelant au-delà
  du délai ; le `.lock` éventuellement posé par l'écriture abandonnée est retiré par elle à son retour (ou repris comme
  périmé, règle #176).
- Réponse (`projectApply`, bascule d'organisation) en cas de délai dépassé :
  `{ "ok": false, "timeout": true, "msg": "partage injoignable : config.conf non écrit après 10 s — <suite>" }`.
  `<suite>` = « retour à l'organisation précédente » (décision GATE 2) : l'organisation précédente revient ; si l'écriture abandonnée aboutit plus tard, la relecture de `config.conf` applique ce qui a
  été écrit (le fichier fait foi).
- Reprise automatique : dès que l'écriture abandonnée rend la main (partage revenu), les clics suivants écrivent
  normalement, sans relance.
- Coque tmux : mêmes écritures, même borne, message en pied du navigateur.

### Message de repli « leader en haut » (#222) **[CHANGED]**

- « ⚠ <projet> : leader à gauche refusé par tmux — mise en page « leader en haut » appliquée » : **une fois par
  projet et par cause** (pas à chaque remise en page). État remis à zéro quand une mise en page « leader à gauche »
  réussit ou que le projet ne demande plus « left » ; le message de pied (`msg`) est alors effacé s'il est encore
  celui-là. Coque : `display-message` une fois par fenêtre et par cause, même remise à zéro.

### Arrêt de l'interface (#221) **[CHANGED]** (pas de nouvelle méthode)

- `App.Stop` : **échéance unique de 25 s** fixée à l'entrée ; chaque attente (tâches de fond, relevé de conso,
  ouvertures, terminaux) prend `min(sa borne, temps restant)` — la somme actuelle (2 + 2 + 20 + 5 s) ne dépasse plus.
- Terminaux : `detach` puis **attente de leur fin** : goroutines `flusher`, `watcher` et lecture du client tmux
  terminées, processus du client (`tmux -C`, `wsl.exe`, `kubectl exec`, `podman exec`) sorti. Au bout de `detachWait` (5 s, plafonné à échéance − 1 s) :
  arrêt forcé de l'arbre de processus (`platform.KillTree`), puis attente brève de la goroutine de lecture.
- Après `Stop` : plus aucune écriture vers un terminal (`termIn` refusé : `{ ok:false, msg:"interface arrêtée" }`), aucune
  goroutine de terminal ni processus enfant restant (test `-race` : arrêt pendant une écriture dans un terminal).
- Les sessions des projets continuent dans tmux (inchangé).

### Proposition de `/start-session` (#231) **[NEW]** (décision GATE 2 du 2026-11-22)

- `core.StartCommands` (commun coque, fenêtre native, `--web`, conteneurs, pods) : au **lancement neuf** de claude
  (`LaunchNormal`) d'un projet **géré** (`.claude/commands/start-session.md` présent) **dont la team n'existe pas**,
  question dans le terminal du projet, juste avant claude :
  `session non démarrée — lancer /start-session ? [O/n] ` ; `o`/Entrée → `claude <options> /start-session`.
- **Team existante = reprise** → aucune proposition. Team du projet : `<CLAUDE_CONFIG_DIR>/teams/<team_name>/config.json`,
  `team_name` lu dans `<projet>/.claude/project-config.json` ; `team_name` absent ou illisible : une team dont le
  premier membre a pour `cwd` le projet (`ClaudePath`, règle de `teamMembers`). Constat fait par le launcher en Go à la
  génération du script (dossier partagé, aucun `wsl.exe` / `kubectl exec`) : `core.TeamExists(projet) bool`.
- Ordre : la question `/init-project` (template en retard ou manquant) est **toujours posée d'abord** ; acceptée →
  claude part sur `/init-project` (un seul argument possible), pas de question `/start-session` ; refusée → question
  `/start-session` si les conditions ci-dessus sont réunies.
- Aucune question : projet non géré, team existante, reprise de conversation choisie, création depuis le launcher
  (`LaunchNew*`), rattachement à une session tmux vivante (le script de démarrage n'est pas rejoué).
- Refus : pas de relance pendant cette ouverture (la question n'est posée qu'une fois par lancement de claude).
- Repli par `cwd` : seulement si `team_name` est absent, illisible ou invalide ; `team_name` lu mais sa team manquante = pas de team (aucun balayage de `teams/*`).
- Limite connue : le constat se fait dans le `CLAUDE_CONFIG_DIR` du launcher (`ClaudeDir()`, config `CLAUDE_CONFIG_DIR` / racine de base). Le launcher ne connaît pas de répertoire de config propre à un projet ou à un conteneur : si claude en utilise un autre, la team n'y est pas vue et la question est posée à tort (inoffensif : refusable, `/start-session` détecte lui-même une reprise).

### Teamleader en attente (#223) **[NEW]**

Voir `contracts/attention.md` : hooks, `CL_ATTENTION_DIR`, champs `Row.attention` / `TabInfo.attention`, évènements
`attention` / `attentionEnd`, option `ATTENTION_NOTIFY`.

## v6.9.0 — Modèle et effort des teammates depuis la carte TEAM (#250)

> Règle du template : `.claude/agents/context/MODEL_EFFORT.template.md` §7 (résolution compagnon > template, effet au
> spawn). Décisions du GATE 2 du 2026-11-25 intégrées (P1 à P6 ; P6 = A, table de la documentation de l'API, plus
> l'entrée « Défaut (template) » des menus).
> Maquettes retenues : `team_card__modele_effort.html` (fenêtre native, navigateur), `team_card__modele_effort_coque.html` (coque).

### Table de compatibilité modèle → efforts **[NEW]** (P2)

`core.ModelEfforts(model string) (efforts []string, known bool)` — une seule table, dans le launcher, utilisée par les
trois interfaces et par `teamAgentSet` :

| Modèle (valeur du frontmatter) | Efforts acceptés |
|---|---|
| `opus`, `sonnet`, `haiku`, `fable` (alias, génération courante) | `low`, `medium`, `high`, `xhigh`, `max` |
| identifiant complet `claude-opus-4-6`, `claude-sonnet-4-6` | `low`, `medium`, `high`, `max` |
| identifiant complet `claude-opus-4-5` | `low`, `medium`, `high` |
| identifiant complet `claude-haiku-4-5`, `claude-sonnet-4-5` et plus anciens | aucun (menu Effort grisé : « effort non pris en charge par ce modèle ») |
| autre identifiant complet `claude-<famille>-<version>` de génération ≥ 4.7, ou modèle inconnu | tous (`known` = faux) ; l'effort courant est conservé tel quel |

- Exposée aux clients web et natif par `teamHead.modelEfforts` : `{ "opus": ["low",…], …, "*": [ … ] }` (`*` = repli
  pour un modèle inconnu), pour filtrer le menu sans aller-retour.
- Un effort non accepté par le modèle est **grisé** dans les menus (infobulle « non pris en charge par <modèle> »), jamais
  masqué. L'entrée « Défaut (template) » n'est **jamais** grisée.

### `cards` — champ `team` (`TeamRow`) **[CHANGED]**

Ajoute à chaque ligne (teammates démarrés et non démarrés) :

```json
{ "name": "dev-backend", "agent": "dev-backend", "model": "opus", "effort": "high",
  "modelSrc": "companion", "effortSrc": "companion", "tplModel": "sonnet", "tplEffort": "medium",
  "running": { "model": "sonnet" }, "editable": true }
```

- `agent` : entrée du registre du template (`deploy` pour `deployer`, `implementation-planner` pour `planner`,
  `teamleader` pour `leader`), déjà calculée par `core.TeamLine.Agent` ; désormais exposée.
- `model`, `effort` **[CHANGED]** (P3) : **valeur résolue** (compagnon > template ; instance générique :
  `generic.<nom>.md` > `generic.md` > `generic.template.md`), pour tous les teammates, démarrés ou non. (Avant : modèle
  réel du spawn pour un teammate démarré.)
- `modelSrc`, `effortSrc` : `"companion"` (clé présente dans le compagnon) ou `"template"` (clé absente : état « Défaut »,
  coché dans les menus) ; `""` si inconnu. Une clé égale à la référence n'est jamais écrite : `template` ⇔ « Défaut ».
- `tplModel`, `tplEffort` : valeurs de référence (celles du template ; instance : `generic.md` s'il fixe la clé, sinon
  `generic.template.md`).
- `running` : présent seulement pour un teammate **démarré** dont ce qui tourne diffère de la valeur résolue — ce qui
  tourne jusqu'à son prochain spawn (⟳ sur la ligne, infobulle « en cours : … — … au prochain spawn »). `running.model` :
  modèle réel (`config.json` de la team, `members[].model`) s'il diffère. `running.effort` : seulement si l'effort du spawn
  est connu (empreinte relevée au spawn, R2 du plan) ; sinon absent.
- `inRegistry` **[NEW v8.4.0]** (bool, ligne de teammate) : l'agent est une entrée du registre du projet ; faux pour un type hors registre (ex. `claude`, `general-purpose`) — la carte dit alors « agent lancé hors registre (type …) ». Le leader (`teamleader`) est toujours dans le registre pour le réglage, même si le projet ne le déclare pas (compagnon et `settings.json` créés à la volée) ; son affichage sans aucune source est « Défaut de Claude Code ».
- `editable` **[CHANGED v8.4.0]** : vrai pour tout agent du registre (ou instance générique), même sans `model:`/`effort:` ni fichier template : `teamAgentSet`
  crée le compagnon `.claude/agents/<agent>.md` à la volée (frontmatter `model:`/`effort:` seulement). Faux pour `cdp` (pas un teammate) et un agent
  hors registre (lancé sans entrée). Ne dépend pas du client (la carte est diffusée à tous les clients).

### `clientInfo` **[NEW]** (P1)

> **[REMPLACÉ v8.4.0, T15 #451]** Le client ne grise plus le réglage d'après `remote` : voir « v8.4.0 — réglage
> modèle/effort des teammates en accès web ». `remote` reste servi.

Arguments : `{}`. Résultat : `{ "remote": true|false }` — `true` pour une requête web hors boucle locale directe (même
règle que `reveal.go` : `remoteAccess`), `false` pour la fenêtre native et le navigateur en boucle locale. Appelée une fois
au démarrage par le client ; un client `remote` affiche « modèle · effort » non cliquable, infobulle « réglage réservé à la
fenêtre native ». Le serveur reste seul juge (`teamAgentSet` refusé ci-dessous).

### `teamAgentSet` **[NEW]**

> **[CHANGED v8.4.0, T15 #451]** Le refus distant (P1 ci-dessous) est **levé** ; champ `masked` ajouté pour le
> teamleader. Voir « v8.4.0 — réglage modèle/effort des teammates en accès web ». Le reste de la section est inchangé.

Arguments : `{ "path": "<projet>", "agent": "<entrée du registre>", "model": "opus"|…|"default", "effort": "high"|…|"default" }`.

- **Accès distant refusé** (P1) : requête web hors boucle locale →
  `{ "ok": false, "remote": true, "msg": "réglage réservé à la fenêtre native" }`, rien n'est lu ni écrit.
- `agent` : **nom d'entrée du registre** du projet (`agents.registry[].name`, instance `agents.generic[].name`), jamais
  un chemin. Refus si le nom ne figure pas dans le registre (ou, sans registre, s'il n'existe pas de
  `<agent>.template.md`), s'il ne correspond pas à `^[a-z0-9][a-z0-9._-]{0,63}$`, s'il contient `..`, ou si l'entrée n'est
  pas `editable`.
- `model` : `opus` | `sonnet` | `haiku` | `fable` | `default` ; `effort` : `low` | `medium` | `high` | `xhigh` | `max` |
  `default`. Une clé absente de la requête n'est pas modifiée. **`"default"` = entrée « Défaut (template) »** : la clé est
  retirée du compagnon. Choisir explicitement la valeur égale à la référence du template a **le même effet** (règle de
  l'issue : pas de surcharge égale au template) — les deux comportements fusionnent, aucun état « valeur figée égale au
  template » n'existe. Toute autre valeur (dont `""` et `null`) : refus.
- **Compatibilité** (P2) : `default` n'est jamais refusé par la table. Effort **explicite** non accepté par le modèle résultant → refus (« effort <e> non pris en charge par
  <m> »). Modèle seul changé et effort courant non accepté par le nouveau modèle → l'effort passe à la valeur du template
  s'il est accepté, sinon au plus haut effort accepté (aucun : clé retirée) ; le résultat porte `effortAdjusted: true`.
- Effet sur le compagnon (`core.SetAgentOverride`) — seul fichier écrit, sauf teamleader :
  - fichier `<projet>/.claude/agents/<agent>.md` (instance générique : `generic.<nom>.md`) ;
  - valeur égale à la référence du template → la clé est **retirée** ; sinon elle est écrite (`model: opus`) ;
  - frontmatter existant (`---` en première ligne) : les lignes `model:` / `effort:` sont remplacées ou retirées à leur
    place ; les autres lignes du frontmatter et **tout le reste du fichier sont conservés octet pour octet**
    (fins de ligne CRLF comprises) ; frontmatter devenu vide → le bloc `---`/`---` est retiré ;
  - pas de frontmatter et une surcharge à écrire → `---\nmodel: …\neffort: …\n---\n` ajouté en tête, le contenu existant
    suit inchangé ;
  - compagnon absent → créé avec ce seul frontmatter ; **compagnon dont il ne reste rien → supprimé** (P5) ;
  - jamais d'écriture dans `<agent>.template.md` ;
  - confinement : chemin final sous `<projet>/.claude/agents/` (contrôle après nettoyage), compagnon qui est un lien
    symbolique → refus.
- **Teamleader** (`agent` = `teamleader`, P4) : en plus du compagnon `teamleader.md`, écrit `<projet>/.claude/settings.json` :
  - clés `model` et `effortLevel` de **premier niveau** seulement, aux **valeurs résolues** après l'écriture du compagnon
    (compagnon > template). Retour aux valeurs du template → `settings.json` reçoit les valeurs du template (la clé n'est
    **pas** retirée : `/init-project` écrit toujours les valeurs résolues ; sans clé, la session prendrait le modèle par
    défaut du compte, pas celui du template) ;
  - réécriture **textuelle minimale** : seule la valeur de chaque clé change ; clé absente → insérée en tête de l'objet
    racine avec l'indentation détectée ; tout le reste du fichier (autres clés, ordre, espaces, fin de ligne finale) est
    conservé octet pour octet ; fichier absent → créé (`{\n  "model": "…",\n  "effortLevel": "…"\n}\n`) ;
  - `settings.json` invalide (JSON illisible, racine non objet, clé en double) → **rien n'est écrit** (ni compagnon, ni
    `settings.json`), `{ "ok": false, "msg": "settings.json illisible : <raison>" }` ;
  - `.claude/settings.local.json` et le `settings.json` de `CLAUDE_CONFIG_DIR` ne sont jamais touchés ;
  - ordre : tous les nouveaux contenus sont calculés et validés d'abord ; puis compagnon, puis `settings.json`. Échec du
    second (délai, disque) → `{ "ok": false, "partial": "companion", "msg": "…" }` : le compagnon (source durable, relue par
    `/init-project`) est écrit, `settings.json` sera réaligné au prochain `/init-project` ou par un nouvel essai.
- Écriture de chaque fichier : atomique (`core.WriteFileAtomic`, mode conservé, défaut `0644`), sous le verrou fichier
  `.lock` (#176), dans l'attente bornée `core.WithinShare` (`SHARE_WRITE_TIMEOUT`, #220).
- Résultat :
  `{ "ok": true, "model": "opus", "effort": "max", "modelSrc": "template", "effortSrc": "companion",
  "file": "implementation-planner.md", "removed": false, "effortAdjusted": false, "nextSpawn": true,
  "note": "appliqué au prochain spawn" }`.
  - `removed` : vrai si le compagnon a été supprimé (P5).
  - `nextSpawn` : vrai si le teammate tourne (il garde son modèle jusqu'à son prochain spawn).
  - Teamleader : `"settings": { "file": ".claude/settings.json", "model": "opus", "effortLevel": "medium" }` (valeurs
    écrites) et `note` = « teamleader.md et settings.json écrits — la session en cours garde son modèle (/model, /effort) ».
  - Délai : `{ "ok": false, "timeout": true, "msg": "partage injoignable : <fichier> non écrit après N s" }`.
- La carte TEAM du projet est renvoyée tout de suite après l'écriture (évènement `cards`, comme `teamToggle`).

### Coque tmux — carte TEAM **[CHANGED]**

- Même écriture que `teamAgentSet` (la coque est locale : pas de refus distant), par la sous-commande
  `claude-launcher-ng2 team-set <projet> <agent> [model=<m>|model=default] [effort=<e>|effort=default]` (sortie : la ligne `note`,
  code 0 ; refus : message sur stderr, code 2), lancée par le menu `display-menu` de la carte (maquette retenue A) et
  utilisée par les tests.

## v7.0.0 — identité et règle R1 (#251, #252)

Contrat complet : `contracts/auth.md` §3 à §5. Résumé pour le client :

### `init`, `clientInfo` **[CHANGED]**

- Champ `user = {login, role, logout}` en mode `proxy` seulement (absent ailleurs). `clientInfo` rend
  `{ "remote": true, "user": {…} }`.

### Méthodes R1 **[CHANGED]**

**[addendum 2]** Classement complet : `contracts/auth.md` §4 (R1 = `configSave`/`configApply` sur config globale ou
champs R1 de `backends.yaml`, `backendSecretSet`, `backendSecretDelete`, `backendKnownHostsSet`, `relaunch`, `login` ;
`quit` refusé en mode `proxy` ; méthode non classée = R1) : refus
`{ "ok": false, "forbidden": "admin", "msg": "réservé à un administrateur authentifié (règle R1)" }` (sans `error`)
pour un client web `proxy` de rôle `user` et pour tout client web en mode `none`. Le client grise ces actions quand
`user.role` vaut `user`, ou quand le mode d'accès (`webui.access`) vaut `none` en mode serveur.

### Réponse `401` **[NEW]**

En mode `proxy`, `/api/call` et `/api/events` peuvent répondre `401` (session oauth2-proxy expirée) : bandeau
« Session expirée — Se reconnecter » (rechargement de `/`), aucune nouvelle tentative automatique.

## v7.0.0 — estimation approximative des quotas (#268)

### `Snapshot.usage[]` (`UsageRow`) **[CHANGED]**

- `approx` (booléen, **NEW**) : estimation sur échantillon court (`contracts/usage-levels.md` « Calcul ») ; alors
  `resetLevel` et `alert` sont absents.
- `estimate` (chaîne, **NEW**) : `"≈ épuisement ~HH:MM"` (heure locale, `FormatReset`) quand `approx` est vrai et que
  l'épuisement projeté précède le renouvellement ; sinon absent. Affiché en gris (pas de couleur d'alerte), infobulle
  « estimation approximative : échantillon court ». Coque tmux : même texte, couleur atténuée.

### `init.access`, `user.session`, `user.kind` **[NEW addendum 2]**

Voir `contracts/auth.md` « Précisions client » : `access = {mode, role, deny[], backendsAdminFields}` dans tous les modes
du serveur web (absent dans la fenêtre native) — seule source du grisage côté client ; `configModel` marque les champs
R1 de `backends.yaml` par `adminOnly: true`. `user.session = {duration, refresh}`, `user.kind = github | local`.

## v7.1.1 — LOT-6.2 : création suivie et réponses non JSON (#351, #335)

### `create` **[CHANGED — BREAKING interne : forme de la réponse]** (#351)
- **Toutes les sources** (`empty`, `template`, `git`) sont **asynchrones**, dans l'espace utilisateur comme dans
  l'espace admin : réponse immédiate `{ "ok": true, "job": "<id>" }` ; aucun appel ne dure plus que la validation des
  arguments (cause du 504 du proxy et du message « Unexpected token '<' » de QUALIF 7.1.1.22–.24 : la création k8s
  synchrone durait plus de 30 s).
- Refus **avant** le job (arguments, nom pris, image hors liste, limite, `rate`) : inchangés,
  `{ "ok": false, "field"?, "code", "msg" }`, synchrones.
- **Une création à la fois** par identité (espace utilisateur) et par launcher (espace admin), toutes sources
  confondues : la place est réservée avant toute écriture ; deuxième `create` → `{ok:false, code:"busy", msg:"création
  en cours : attends sa fin ou annule-la"}`.
- Le client accepte encore une réponse `{ "tab" }` ou `{ "path" }` (compatibilité pendant un déploiement), mais le
  serveur n'en émet plus.

### Instantané — champ `newJob` **[CHANGED]**
```json
"newJob": { "id": "…", "name": "demo", "path": "<id du projet>", "source": "empty|template|git",
            "step": "démarrage", "pct": 38, "state": "running"|"done"|"failed",
            "steps": [ {"name": "préparation", "state": "done", "s": 1},
                       {"name": "création du conteneur", "state": "done", "s": 4},
                       {"name": "démarrage", "state": "running", "s": 34,
                        "phase": "commun : installation des outils (tmux, git, curl, sudo, gh)…"},
                       {"name": "git init", "state": "todo"} ],
            "tab": "<id d'onglet, state done>", "kept": false, "msg": "…" }
```
- `steps[]` : liste **fermée par source**, émise en entier dès le début (`todo` → `running` → `done` | `failed`),
  `s` = secondes écoulées (entier). Projet en conteneur (`empty`/`template`) : `préparation`, `création du conteneur`,
  `démarrage`, `git init` ; `git` dans l'espace utilisateur (clonage dans le conteneur, `CreateProjectFull`) :
  `préparation`, `création du conteneur`, `démarrage`, `clonage` ; `git` d'un projet hôte de l'admin : étapes du
  clonage local (`préparation`, `réception`, `résolution des deltas`, `extraction`) ; projet hôte de l'admin
  (`empty`/`template`) : `préparation`, `git init` (+ `démarrage` quand un backend conteneur est choisi).
- `phase` (étape `démarrage` seulement) : libellé de la phase du conteneur, **le même texte** que la ligne du terminal
  d'ouverture (`user-backends.md` §5 bis « Progression affichée », groupes `commun` / `projet`), préfixé du groupe ;
  texte déjà filtré par le serveur, affiché en `textContent`.
- `step` / `pct` : gardés (compatibilité) = étape en cours et avancement global.
- `state: "done"` : `path` et `tab` (onglet ouvert) ; le client ferme la boîte et montre l'onglet.
- `state: "failed"` : `msg` = cause nommée (filtrée) ; `kept: true` quand le projet est **conservé arrêté** (échec
  d'environnement, règle #302 : outils manquants, setup en échec, délai) — le message le dit ; `kept: false` quand
  tout ce que la création avait fait est défait.
- Fin du job (`done`/`failed`) : gardé 30 s dans l'instantané, ou jusqu'à `createCancel` sur son id.
- La perte de la session ou la fermeture de la boîte **n'arrêtent pas** le job ; seul `createCancel` l'arrête.

### `createCancel` **[CHANGED]**
Valable pour **toutes les sources** : arrête le job (clonage tué, attente de démarrage annulée en moins de 2 s) puis
défait la création comme un abandon (règle #302 : objet, dossier créé par cet appel et entrée retirés).
Projet hôte de l'admin : l'annulation n'est possible **que jusqu'au démarrage** ; une fois l'étape `démarrage` lancée, `createCancel` répond `{ok:false, msg:"annulation impossible : …"}` (le projet est créé ; le supprimer ensuite).

### Réponses de `/api/call` et erreurs de transport **[NEW]** (#351)
- Le serveur répond **toujours** en JSON : `{ "result": … }` ou `{ "error": "<message>" }` (statut 200), ou un refus
  `401`/`403` avec `X-Launcher-Refusal` (`auth.md`). Une réponse **non JSON** ne vient donc jamais du launcher : elle
  vient d'un intermédiaire (proxy de connexion, ingress).
- Le client vérifie le statut **et** l'en-tête `Content-Type` (`application/json`) **avant** de lire le corps ; il
  n'affiche **jamais** une erreur d'analyse JSON. Classement, dans cet ordre :

| Réponse reçue | Traitement | Message exact |
|---|---|---|
| `401` / `403` (avec ou sans `X-Launcher-Refusal`) | règle existante (`auth.md`) : `sessionLost()` ou `accessDenied()` | messages existants |
| redirection suivie (`res.redirected`) ou HTML en `200` (page de connexion du proxy) | comme un `401` de session : `sessionLost()` | bandeau existant (`SESSION_MSG`) |
| `502`, `503`, `504` | erreur de l'appel ; l'arbre est relu | « Le serveur n'a pas répondu à temps (HTTP <n>). L'action a peut-être abouti : vérifie avant de réessayer. » |
| autre statut ou autre corps non JSON | erreur de l'appel | « Réponse inattendue du serveur (HTTP <n>) : réessaie ; si cela continue, recharge la page. » |

- Fenêtre native (Wails) : non concernée (pas de HTTP).
- **Boîte « Nouveau projet »** (maquette M2 retenue, `new_project__creation_suivie`) : sur session perdue (les deux
  premières lignes du tableau), elle affiche « Ta session a expiré. Reconnecte-toi puis vérifie l'arbre : la création a
  pu aboutir côté serveur. » avec les boutons « Fermer » et « Se reconnecter » (recharge la page) ; sur `5xx`, le
  message de la 3e ligne. Jamais le formulaire vidé : « Revenir au formulaire » le rend tel qu'il était.

## v7.2.0 — LOT-2 : compagnon de fichiers (#363)

> Référence : `user-backends.md` §4 bis (compagnon), §3 « Pools » (volume partagé), §10 (`refused`) ;
> `project-delete.md` §2. Maquettes retenues : `v7.2.0/ui/backend_settings__compagnon.html` (M1 B),
> `v7.2.0/ui/project_delete__compagnon.html` (M2 A).

### Ligne de l'arbre (`tree`) — `filesOp` **[REMOVED, BREAKING]**
- Le champ de ligne `filesOp: "read" | "write"` (#353) et l'indicateur « ◐ lecture… / ◐ écriture… » sont retirés :
  un projet fermé n'est plus démarré pour lire ou écrire ses fichiers, sa ligne reste « fermé ».
- L'état interne `files` ne paraît plus dans l'état d'un projet (`LiveState`).
- **Le client natif et le serveur doivent être à la même version** : un client v7.1.1 ignore simplement l'absence du
  champ ; un client v7.2.0 face à un serveur v7.1.1 n'affiche plus l'indicateur (sans erreur).

### `backendStates` — champ `companion` et raison `shared` **[CHANGED]**
- Par backend, en plus des champs existants :
  `"companion": { "state": "running|starting|error|paused|absent", "phase": "tools", "kind": "tools|image|storage|shared|unreachable|newer|crashloop|engine", "msg": "…", "image": "debian:12", "missing": ["git"], "machine": "srv2", "since": "2026-12-07T10:00:00Z", "retryAt": "2026-12-07T10:04:00Z" }`
  (`phase` seulement en `starting`, `kind`/`msg` seulement en `error`, `missing` = outils standard absents après
  échec, ex. `["git"]` ou `["gh:norepo"]`  ; `claudeVisible` retiré en v8).
- Repli moteur ancien : ligne d'information « ℹ `.claude` visible (moteur sans sous-chemin de volume : mets à jour
  docker ≥ 26 / podman ≥ 5) » sous la ligne « Compagnon » (M1 B, écran 5), pastille 📂 inchangée (en marche).
- Pool à volume non partagé : `state: "refused"`, `reason: "shared"`, `text` = message nommé + remède
  (`user-backends.md` §10).
- Affichage (M1 B) : ligne « Compagnon » dans la fiche du backend (état, image, phase « ⏳ installation des outils
  standard… », cause, « ↻ Recréer ») ; pastille 📂 dans la liste des backends (verte en marche, orange en démarrage,
  jaune pour un outil manquant, rouge en erreur).

### `backendCompanionRecreate` **[NEW]**
Arguments : `{ "backend": "<nom>" }` (propriétaire du backend). Résultat : `{ "ok": true }` ou
`{ "ok": false, "msg": "…" }` (ex. « attente de 2 opérations en cours » au-delà du drain de 2 min, « backend refusé »).
Drain puis suppression et recréation du compagnon, sans toucher au stockage ; audit `backend.companion.recreate`.

### `projectSettings` / `projectApply` d'un projet fermé **[CHANGED]**
- `env.yaml` lu et écrit **par le compagnon**, sans démarrer le projet ; mêmes formes de réponse.
- Compagnon indisponible : `{ "ok": false, "field": "companion", "msg": "compagnon de fichiers du backend « <b> » : <cause>" }` ;
  la page Environnement l'affiche dans sa boîte avec un lien vers la fiche du backend.

### `projectDeleteInfo` / `projectDelete` **[CHANGED]**
- Formes inchangées (`project-delete.md` §2.1). Compagnon indisponible ou git absent du compagnon :
  `projectDeleteInfo` → `{ "ok": false, "msg": "…", "blockKind": "companion|git" }` sans `token` (`blockKind` : `companion` = compagnon indisponible, `git` = git absent du compagnon ; champ structuré, l'interface ne déduit jamais la cause du texte) ; `projectDelete` → refus avant toute étape,
  `steps` vide (M2 A).
- L'étape `dossier` ne rend plus jamais « dossier vidé, conservé (point de montage) ».

## v8.1.0 — état d'interface par navigateur, compteurs, comptes **[NEW / CHANGED]** (#260, #246, #261, #278, #287)

### Client = navigateur (décision P9) **[CHANGED]** (#260)

Jusqu'en 8.0.0, une identité a une seule sélection (`userTabs.sel`) : deux navigateurs de la même identité se
renvoient leur sélection, la carte rafraîchie et l'équipe. En 8.1.0, la sélection et ce qui en dépend appartiennent
au **client**.

- **Client** :
  - **web** : un navigateur, désigné par le cookie `cl_client` ;
  - **fenêtre native (Wails)** : un client unique, `native`.
  - Les onglets d'un même navigateur partagent le cookie, donc leur sélection : c'est voulu.
- **Cookie `cl_client`** :
  - valeur : 128 bits de `crypto/rand`, en hexadécimal ;
  - attributs : `HttpOnly`, `SameSite=Strict`, `Secure` en https, `Path` = préfixe public (`/` sans sous-chemin), sans
    `Max-Age` (cookie de session du navigateur) ;
  - nom : même règle que le cookie de session (`web.go`, `cookieName`). C'est `__Host-cl_client` en https sans
    sous-chemin, **`__Secure-cl_client` en https avec sous-chemin** (`__Host-` exige `Path=/`), sinon `cl_client_<port>`
    (ou `cl_client`) ;
  - posé à la première requête **authentifiée** sans cookie valide parmi les appels et le flux (`/api/call`, dont `clientInfo`, et `/api/events`) — jamais à la page `/` : les modes `none` et `proxy` servent la page sans aucun cookie (tests 184, 172) ;
  - valeur reçue mal formée (pas exactement 32 caractères hexadécimaux) → ignorée et remplacée ;
  - jamais journalisé, jamais renvoyé dans un corps ou un évènement.
- **Mode `token`** (hub, exe Windows en `--web`) : le cookie de session `cl_session[_<port>]` est déjà propre au
  navigateur. Le client = les 16 premiers caractères hexadécimaux de `SHA-256(valeur du cookie de session)`, et aucun
  cookie `cl_client` n'est posé. Mode `none` (boucle locale) et mode `proxy` : cookie `cl_client`.
- **Rattachement** :
  - le client est lu à chaque `POST /api/call` et à l'ouverture de `/api/events` ;
  - l'abonnement SSE porte l'identité **et** le client ;
  - une requête sans client lisible (cookie refusé par le navigateur) reçoit un client **éphémère, propre au flux** :
    comportement 8.0.0 au pire, chaque onglet a alors sa sélection.
- **Isolation** : un client n'est valable **que pour l'identité** qui l'a reçu. La table est indexée par
  (identité, client) ; un cookie copié vers une autre identité ne donne accès à rien de plus.

### État par client

| Élément | 8.0.0 (par identité) | 8.1.0 |
|---|---|---|
| sélection (projet sélectionné, `select`) | `userTabs.sel` / `a.sel` | par client (`native` pour la fenêtre) |
| carte du projet sélectionné (`cards`, rafraîchie par `cardLoop`) | envoyée à tous les flux de l'identité | calculée pour l'**union** des sélections des clients actifs ; l'évènement `cards` n'est envoyé qu'aux flux **du client** dont c'est la sélection |
| équipe (`team`, `teamHead`, `pushTeamNow`) | idem | idem, par client |
| onglets ouverts, terminaux, arbre, préférences (`setPrefs`), jobs (`newJob`), états des backends | par identité | **inchangé** (par identité, partagé entre clients) |

- **Nettoyage** : quand le dernier flux d'un client se ferme, son état de sélection est retiré après 60 s (un
  rechargement de page le retrouve). La carte n'est plus calculée pour une sélection qui n'a plus aucun client.
- Aucun champ ni appel nouveau côté frontend : `select` garde sa forme, le client est porté par le cookie.
- **Révocation d'une identité** (`accounts.md` §2) : tous les clients de l'identité sont retirés, avec ses flux.

### Compteurs `limits` dans l'instantané **[NEW]** (#246, maquette M3 B)

Mode serveur seulement. Champ de l'instantané (et de l'évènement qui le porte), relu avec l'arbre :

```json
"limits": { "projects": 6, "maxProjects": 30, "running": 2, "maxRunning": 5 }
```

- Absent en mode poste. `running` suit la définition de `accounts.md` §9.
- L'arbre affiche « projets 6/30 · en marche 2/5 » en tête ; chaque compteur passe en orange à la limite, et
  « + Nouveau projet » est grisé quand `projects >= maxProjects`.
- **Refus** :
  - `create`, `open`, `refresh` peuvent répondre `code: "limit-projects"` ou `"limit-running"`
    (`accounts.md` §9), avec `limit: {used, max}` ;
  - pour `limit-running`, la réponse porte aussi `running: [{project, backend, since?}]` ;
  - l'interface affiche le bandeau de refus de M3 B, avec un bouton « Arrêter » par projet de la liste ;
  - le client ne déduit jamais la cause du texte.

### Méthodes ajoutées (renvois)

| Méthode | Contrat |
|---|---|
| `accountList`, `accountDecide`, `accountSetRole`, `accountSetState`, `accountRevoke`, `accountStopProjects`, `accountForget`, `accountSetLimits`, `accountSetAllowPrivate` | `accounts.md` §5 (R1, mode serveur ; page « Administration › Comptes », M1 C) |
| `projectClaudeTokenStatus`, `projectClaudeTokenSet`, `projectClaudeTokenDelete` | `user-backends.md` §8 et §11 (onglet « Exécution », M4 A) |
| `projectGithubTokenStatus`, `projectGithubTokenSet`, `projectGithubTokenDelete` **[NEW v8.2.3]** | `user-backends.md` §8 « Jeton GitHub propre à un projet » et §11 (classe projet / lecture, comme les méthodes claude du projet) |
| `projectClaudeNoTokenSet` **[NEW v8.2.3]** | `user-backends.md` §8 « Aucun jeton pour ce projet » et §11 (classe projet, comme `projectClaudeTokenSet`) |
| `userList` **[REMOVED]** | remplacée par `accountList` |

- `clientInfo` : nouveau champ `accounts: {pending: n}`, pour un admin en mode serveur seulement (pastille « en
  attente » du rail). Relu par l'évènement `accounts` (`{pending}`), émis vers les flux des admins à chaque changement
  du registre.


### `projectApply` — changement d'image (projets de l'utilisateur) **[CHANGED]** (v8.2.1, #419)

Si l'image de `env.json` change : session ouverte → `{ok:false, recreate:{token, lost, kept, sessionOpen, changes:[{key:"image",from,to}]}}` (rien n'est écrit) ; rappel avec `confirm:<token>` → `{ok:true, applied:"recreated"}` ; échec de l'image → `{ok:false, applied:"image-rolled-back", msg[, restoreFailed:true]}` (ancien `env.json` et sceau restaurés). Projet fermé : sans jeton. Hors image : aucune recréation. Plus de refus `env.notApproved` : un ancien env non approuvé est écrit sans sceau. Détail : `user-card.md`, `CHANGELOG.md` [20261219].

Précisions (revue LOT-2.2) : image actuelle du StatefulSet illisible → refus avant tout changement ; retour arrière k8s dont le re-patch échoue → `{ok:false, applied:"image-restore-failed", restoreFailed:true, msg}` (jamais `applied:"image-rolled-back"`) ; projet docker arrêté dont le re-arrêt échoue → `{ok:true, applied:"recreated", warn:"…"}` ; délai d'attente du pod k8s 180 s (dit dans `msg`).

## v8.2.4 — droits des conteneurs de projets **[NEW]** (#436)

> Référence : `contracts/container-security.md` (modèle, stockage, application, audit). Rien n'est redéfini ici.

### Méthodes ajoutées (capacité `server`, R1 — `auth.md` §4)

| Méthode | Renvoi |
|---|---|
| `containerSecurityGet` | `container-security.md` §9 |
| `containerSecuritySetDefault` | `container-security.md` §9 |
| `containerSecuritySetIdentity` | `container-security.md` §9 (mode serveur seulement) |

- Identité sans la capacité `server` : refus R1 habituel ; le client grise la page (méthodes dans `deny`).

### `projectSettings` — champ `containerSecurity` **[NEW]**

Projet d'identité : `{preset, caps, seccomp, apparmor, psa}` en lecture seule, profil **effectif** de l'identité (union
du défaut et de sa surcharge, `container-security.md` §4 et §8). Additif ; aucun argument de `projectApply` ne le
modifie (clé inconnue refusée).

### `open` — démarrage d'un projet **[CHANGED]**

Projet arrêté dont l'objet porte une autre empreinte `cl.sec` que le profil effectif : le profil est appliqué au
démarrage (patch k8s, recréation docker/podman), sans notice. Projet en marche : rien n'est modifié ni signalé
(`container-security.md` §7.3). Refus PSA : erreur nommée (§7.4).

## v8.2.4 — ressources et utilisateur hérités de Mes paramètres **[NEW / CHANGED]** (#438)

> Référence : `contracts/user-resources.md` (niveaux, stockage, notice, prise en compte, migration). Rien n'est
> redéfini ici.

### Méthode ajoutée

| Méthode | Classe | Renvoi |
|---|---|---|
| `userResourcesInfo` | lecture, espace de l'identité (comme `configModel`) | `user-resources.md` §9 |

### Méthodes et champs modifiés

- `configApply` (`kind: backends`) : `defaults.resources` et `defaults.run_as` admis pour une identité sans la
  capacité `server` (`user-resources.md` §4.1) ; problèmes nommés par chemin ; réponse `restart` (projets en marche
  concernés) ; `local-admin` (mode serveur) : `defaults.run_as` refusé `code: hub` (P7 : uid figé au chart, `user-resources.md` §3.4).
- `projectSettings.options` : `inherited`, `override`, `runAs` (lecture seule, avec `from`) ; `runAsDefault` retiré ;
  `defaults` gardé pour les valeurs proposées de saisie.
- `projectSettings.restart` et ligne de projet du snapshot `restart` : notice « à redémarrer »
  (`user-resources.md` §5).
- `projectApply.options` : `values.<champ>: ""` retire la valeur propre ; `runAs` refusé nommément.

### `open` — démarrage d'un projet **[CHANGED]**

Projet arrêté : ressources et uid effectifs appliqués avant le démarrage (patch k8s ; `update` ou recréation
docker/podman), migration du propriétaire si l'uid change (phase « propriétaire » de la progression, groupe Commun).
Refus nommé si un autre projet du même backend tourne sous un autre uid. Projet en marche : rien n'est modifié ; notice
« à redémarrer » (`user-resources.md` §5, §6, §7).

## v8.2.4 — étapes `setup` / `on_start` : une étape = un shell **[CHANGED]** (#437)

> Référence : `contracts/env-steps.md`. Rien n'est redéfini ici.

- `projectSettings.env.setup` / `.on_start`, `kind: "env.yaml"` (`model.setup` / `model.on_start`), `envTrustInfo.spec.setup`
  / `.onStart` : tableaux d'éléments `string | { "name": string, "run": [string] }`, sous leur forme d'origine
  (`env-steps.md` §2, §7). Additif pour un client qui ne lit que des chaînes ; un client qui affiche les étapes doit
  rendre la forme objet.
- `configApply` / `projectApply` : `set` de `["setup"]` / `["on_start"]` accepte ce tableau ; refus nommés du §2
  (`invalid`, `field` = `setup[<i>]` ou `setup[<i>].run`).
- `merged` : une étape objet ou multi-lignes donne une ligne `  - <libellé>` puis ses commandes (`env-steps.md` §7).
- `envTrustInfo.risk.exec` : nombre d'étapes.
- Progression d'ouverture (`newJob.steps[].phase`, terminal de l'onglet) : `setup <i>/<n> : <libellé>`, `<n>` en étapes.

## v8.3.0 — LOT-4 : carte Milestone sur une source mutualisée (#446)

### Carte Milestone — `milestone.list` **[NEW]**, `readAgo` **[CHANGED]**
La carte Milestone (`cards.milestone`, objet `MsCard`) ajoute `list` : l'**arbre** des milestones, comme le panneau (maquette M1, `docs/mockup/v8.3.0/ui/milestone_card__milestones_issues.html`). Les champs existants (`kind`, `title`, `closed`, `total`, `phases`, `blocked`, `pending`, `more`, `doneAgo`) sont **inchangés**.
- `readAgo` : âge de la **donnée retenue** (relevé du launcher ou fichier du panneau), plus l'âge du cache mémoire.
- `source` (nouveau, optionnel) : `"launcher"` \| `"panel"` — producteur de la donnée retenue.
- `list` (absent si aucun milestone) : tableau, **milestone en cours d'abord**, puis les autres dans l'ordre du panneau (sans version `x` en dernier, avancement décroissant, version croissante) :
```json
{ "title": "v8.3.0", "current": true, "releasing": false, "open": 3, "closed": 2, "blocked": false,
  "lots": [ { "id": "LOT-2", "title": "Backends k8s cohérents", "status": "livré|à valider|en cours|à venir",
              "done": 2, "total": 3, "human": true, "agent": false,
              "bar": [ { "state": "DONE", "n": 2 }, { "state": "EN COURS", "n": 1 } ],
              "subs": [ { "id": "LOT-2.1", "title": "…", "status": "…", "done": 1, "total": 2, "human": false, "agent": true, "bar": [], "groups": [] } ],
              "groups": [ { "state": "EN COURS", "n": 1, "issues": [ { "number": 446, "title": "…", "blocked": false, "closed": false } ] } ] } ],
  "groups": [ ]  }
```
- **Règles du panneau** (`hooks/lib.ts` : `buildLotTree`, `lotStatus`, `finishedCount`) : `lots` dans l'ordre de livraison (`LOT-1`, `LOT-2.1`, `LOT-2.2`, `LOT-3`) puis un nœud `SANS LOT` (`id: "SANS LOT"`) ; un lot découpé porte ses sous-lots dans `subs` (ses `groups` agrègent alors tous ceux des sous-lots) ; `status` : `livré` (toutes fermées) > `à valider` (une issue `LOT A VALIDER`/`A PUBLIER`) > `en cours` (une issue ouverte hors `SANS PHASE`/`PLANNING`/`PLAN A VALIDER`/`PRET`) > `à venir` ; `total` = issues du lot, `done` = fermées ou en phase `LOT A VALIDER`/`VALIDE`/`A PUBLIER`/`DONE` ; `title` = description du label du lot (vide si absente ou générique « Lot du milestone ») ; `human` = une issue porte `VALID-HUMAINE`, `agent` = une issue porte `QA-AGENT`/`QA-CHROME` ; `bar` = répartition par état (phase) du lot.
- `groups` : issues groupées par état (`state` = phase du panneau, `SANS PHASE` pour aucune, `FERMÉE` pour une issue fermée), dans l'ordre `SANS PHASE`, `PLANNING` … `DONE`, `FERMÉE` ; `issues[]` : `number`, `title` (≤ 200), `blocked` (label `BLOQUE`, issue ouverte), `closed`. Sur un milestone **sans lot**, `lots` est vide et `groups` porte les états directement.
- **Milestone en cours** : issues ouvertes **et fermées** (un lot livré reste dans l'arbre). **Autres milestones** : issues **ouvertes** seulement.
- **Milestones ouverts seulement** (`state: "open"` du brut, comme le panneau).
- `current: true` (lot ou sous-lot, **milestone en cours seulement**) : l'unité de livraison en cours — règle `currentUnit` du panneau : la première unité (sous-lot, sinon lot ; hors `SANS LOT`) non livrée. L'interface la déplie d'office, avec son lot parent (déduit de l'`id`), en plus des unités `en cours` / `à valider`.
- `colors` (dans `MsCard`, une fois par carte, optionnel) : `{ "<label>": "rrggbb" }` — couleur GitHub des labels de phase et `LOT-*` (+ `BLOQUE`), ≤ 200 ; repli sur le thème côté interface (`FERMÉE`, `SANS PHASE` : couleurs propres de l'interface).
- Bornes : ≤ 500 issues par milestone, ≤ **100** milestones ouverts dans `list`.


## v8.4.0 — visibilité forcée d'un teammate **[CHANGED]** (#455, maquette M1 B)

> Validé au GATE 2 (2026-12-24) : M1 B « forcé visible seul », P3 « garder le refus ».

### `teamToggle` **[CHANGED]** — cycle normal → forcé visible → normal

- Le teammate **n'a pas d'entrée** dans `@cl_panevis` (état calculé, caché ou visible) : le double-clic pose `s`
  (forcé visible).
- Le teammate **a une entrée** : le double-clic la **retire** ; il reprend l'état calculé (avant : `s` → `h`).
- Le double-clic ne pose **plus jamais** `h` (« caché à la main » supprimé). Une entrée `h` déjà posée est ignorée
  (lue comme « pas d'entrée ») et retirée par le launcher qui a la main.
- Refus (pour poser `s`) : leader / agent cdp / pane sans agent (`p.Protected`), teammate actif (il est déjà visible),
  masquage effectif du projet désactivé (`none`, ou `default` avec le global désactivé) — mêmes messages qu'en v6.5.0.
  Retirer une entrée existante n'est jamais refusé.
- Coque tmux : même fonction de `core` (`ToggleChoice` remplacée : entrée présente → retrait, sinon `s`).

### `cards.team[]` — champ `forced` **[NEW]**

`"forced": "" | "visible"` — `visible` quand l'entrée `s` est posée. `pinned` est conservé (rétrocompatible, même
valeur). L'interface affiche un **œil ouvert** entre la pastille et le nom quand `forced == "visible"` ; infobulle
« forcé visible — double-clic : reprendre l'état normal (<état calculé>) ». Coque tmux : marque `◉` avant le nom et
état « forcé visible » en fin de ligne.

## v8.4.0 — modèle et effort de Claude par défaut **[NEW]** (#451, maquette M2 A)

> Validé au GATE 2 (2026-12-24) : M2 A, P4 (priorité ci-dessous).

### Réglages du compte — clés `CLAUDE_MODEL`, `CLAUDE_EFFORT` **[NEW]**

- Admin (poste) : `config.conf` ; utilisateur (serveur) : `users/<uid>/config.json › conf` (ajout à la liste blanche
  `userConfKeyList`, au modèle `configModel`, à `ST_COMMON_KEYS`). Effet : `project` (réouverture du projet).
- Valeurs : `""` (absent = défaut de Claude Code, rien n'est imposé) ; `CLAUDE_MODEL` ∈ `core.Models` ; `CLAUDE_EFFORT`
  ∈ `core.Efforts`. Toute autre valeur : refus nommé avant écriture. Liste fermée = alphabet `[a-z]`, jamais de guillemet
  ni d'espace : la valeur peut être tapée dans le shell du projet sans échappement.

### Réglages du projet — `projectSettings` / `projectApply` **[CHANGED]**

- Stockage : admin `PROJECT_MODELS` / `PROJECT_EFFORTS` (tableaux associatifs de `config.conf`, mêmes règles d'écriture
  que `PROJECT_HIDE_IDLE`) ; utilisateur `ProjectMeta.model` / `ProjectMeta.effort` (`cl.meta`, limite 4 Kio inchangée).
- `projectApply` : `"model"` / `"effort"` = valeur de la liste → écrite ; `"default"` (« Défaut de Claude Code », maquette M2 A) → le projet n'impose rien
  et **ignore le réglage du compte** (source `project` si une valeur reste, sinon `settings` ou `none` ; jamais `--model`/`--effort` ajouté) ; `"inherit"` → entrée retirée (hérite du compte) ;
  absent → inchangé. Valeur inconnue : `{ "ok": false, "msg": "…" }` avant toute écriture. Permis sur un projet ouvert
  (pris en compte au prochain lancement).
- `projectSettings` gagne :

```json
"model": "sonnet|inherit", "effort": "inherit",
"effective": { "model": "sonnet", "modelSrc": "project", "effort": "xhigh", "effortSrc": "account" }
```

  `*Src` ∈ `options` (`--model`/`--effort` de `CLAUDE_OPTIONS`) | `project` | `settings` (`.claude/settings.json` du
  projet, clés `model` / `effortLevel`) | `account` | `none` (défaut de Claude Code, valeur `""`).

### Lancement de claude **[CHANGED]**

- Priorité, par réglage (modèle et effort indépendants) : `CLAUDE_OPTIONS` > surcharge du projet > `.claude/settings.json`
  du projet > compte > rien.
- Le launcher n'ajoute `--model <m>` (resp. `--effort <e>`) à la commande de claude que si la source retenue est
  `project` ou `account` ; sources `options`, `settings` ou `none` : rien n'est ajouté (Claude Code lit lui-même ses options
  et son `settings.json`). Points d'application : `core.StartCommands` (poste), `UserStartCommandWith` et
  `UserStartCommandResume` (serveur). Jamais d'écriture dans `.claude/settings.json` du projet.
- Un projet ouvert n'est pas modifié à chaud.

### `cards` — `teamHead.launch` **[NEW]**

`"launch": { "model": "sonnet", "modelSrc": "project", "effort": "xhigh", "effortSrc": "account" }` (même calcul que
`projectSettings.effective`, valeurs au dernier lancement). La ligne `leader` de la carte Team affiche ces valeurs quand
`modelSrc`/`effortSrc` ≠ `none` ; l'infobulle nomme la source.

## v8.4.0 — réglage modèle/effort des teammates en accès web **[CHANGED]** (#451 T15, #250)

> Décisions du 2026-12-26 : P6 (refus distant levé partout), P7 (ligne leader = valeur effective, menu conservé avec
> « masqué par »). Analyse : `_work/reports/lot5-model-effort-teammate.md`. Aucun changement BREAKING : un refus est levé.
> Remplace, pour `teamAgentSet` et la carte Team, la règle P1 de la section « v6.9.0 » et la ligne `teamAgentSet` de
> `auth.md` §4 « Refusé en mode `proxy` ».

### `teamAgentSet` — accès distant **[CHANGED]**

- **Plus aucun refus distant** : fenêtre native, navigateur en boucle locale, navigateur hors boucle locale (modes
  `none` / `token`) et mode `proxy` (admin et utilisateur) sont servis de la même façon, par l'instance de l'identité
  (`v8-regle-unique.md` §11, écriture par l'interface fichiers). La réponse `{ "ok": false, "remote": true, … }` n'est
  plus jamais produite.
- Classe d'accès : **« Projets et backends »** (`auth.md` §4), comme `projectApply` ; `access.deny` ne contient plus
  `teamAgentSet`, dans aucun mode.
- Contrôles inchangés : nom d'entrée du registre, motif `^[a-z0-9][a-z0-9._-]{0,63}$`, `..` refusé, entrée `editable`,
  table de compatibilité, confinement sous `<projet>/.claude/agents/`, lien symbolique refusé, projet de l'identité.

### `teamAgentSet` sur le teamleader — champ `masked` **[NEW]** (P7)

- `agent` = `teamleader` : la réponse porte `"masked": { "model": "options"|"project"|"", "effort": "options"|"project"|"" }`.
  - Une valeur non vide signifie que la source effective du lancement (`EffectiveLaunch`, section « v8.4.0 — modèle et
    effort ») est **prioritaire** sur `settings` (`.claude/settings.json` écrit par ce réglage) : le choix n'aura pas
    d'effet au prochain lancement tant que cette source existe.
  - La `note` le dit : « masqué par : surcharge du projet » / « masqué par : options de claude ».
- `masked` est absent pour les autres agents (les teammates ne sont pas concernés par la priorité P4).

### `clientInfo.remote` **[CHANGED]**

- Toujours servi, valeur inchangée. Le client **ne s'en sert plus** pour la carte Team : la cellule « modèle · effort »
  n'est non cliquable que si `access.deny` contient `teamAgentSet` (cas qui ne se produit plus, gardé pour qu'un serveur
  puisse refuser) ou si la ligne n'est pas `editable`. L'infobulle « réglage réservé à la fenêtre native » disparaît.

### Carte Team — ligne leader et menu (P7)

- Texte de la ligne `leader` : `teamHead.launch` (section « v8.4.0 — modèle et effort ») quand `modelSrc` / `effortSrc`
  ≠ `none`, sinon la valeur résolue de `teamleader.md` (comportement #250) ; l'infobulle nomme la source.
- Le menu #250 du leader est conservé. Son pied ajoute « masqué par : surcharge du projet » si `teamHead.launch.*Src` =
  `project`, ou « masqué par : options de claude » si `*Src` = `options` (modèle et effort nommés séparément s'ils
  diffèrent). Sans source prioritaire : pas de ligne.

### `teamHead.modelEfforts` — projet du poste ouvert **[CHANGED]**

- Toujours la table complète `core.ModelEffortsTable()`, avec `*`, y compris pour un projet du backend `host` ouvert.
  Avant, la carte portait `{}` et le menu ne grisait aucun effort incompatible.

## v8.4.0 — décompte des projets en marche **[NEW]** (#463)

Cause du bug (card team « 3/5 » contre « 1/2 » dans une catégorie) : le total `limits.running` compte les projets **en marche** (conteneur ou pod
découvert en marche, onglet ouvert non en lecture seule, démarrage réservé), alors que le décompte par catégorie comptait `open` (onglet ouvert dans
ce launcher). Un projet démarré mais non ouvert (« infra-k8s ») était compté dans le total et pas dans sa catégorie.

- Définition unique : « en marche » = ce que compte `limits.running` (`usageOf`). Chaque ligne `kind:"project"` de l'arbre d'un espace serveur porte
  `"running": true|false` (même ensemble que `limits.running`) ; `open` et `stopped` sont inchangés.
- Le décompte d'une catégorie = projets descendants avec `running` / total. Un projet sans catégorie n'a pas de ligne de catégorie : il n'est compté
  que dans le total `limits.running`. **[CHANGED, décision utilisateur]** Un projet sans catégorie ne peut pas exister dans l'arbre d'un espace (identifiant
  `backend/catégorie/nom`, découverte qui exige une catégorie, dossiers du poste à deux niveaux) : aucune catégorie persistée ni fictive. Pour que
  « somme des lignes = total » vaille dans tous les cas, `limits.unlisted` (entier, absent si 0) compte les projets en marche **sans ligne** dans l'arbre
  (onglet ou démarrage réservé d'un projet pas encore découvert, backend illisible). Le client affiche une ligne « Hors liste » = `limits.unlisted`
  quand elle est > 0 ; total = Σ catégories (`rows[].running`) + `unlisted`.

## v8.4.0 — réglages personnels d'un compte admin : paramètre `space` (#450) **[CHANGED]**

Règle unique (ADR 0003, `v8-regle-unique.md`) : un compte admin est un compte utilisateur avec des capacités en plus ; sa souris, ses teams, ses réglages de
lancement se règlent comme ceux de tout utilisateur, dans **le `config.json › conf` de son identité** — celui que lisent ses projets.

- `configOpen` / `configValidate` / `configSave` / `configModel` / `configApply` acceptent un champ **`space`** : `"me"` ou absent.
  - `space: "me"` + `kind` `config.conf` ou `env.yaml` (« Mes paramètres › Launcher / Conteneurs ») : servis par **l'instance de l'identité**, pour un
    utilisateur comme pour un admin (même code, mêmes clés admises, §7 bis) ; le fichier édité est `config.json › conf` / `env.json` de l'identité.
  - `space` absent (page « Plateforme ») : inchangé — l'admin édite le `config.conf` / `env.yaml` de la **plateforme** par la coque ; un utilisateur reste toujours
    servi par son instance.
  - **Limite connue (hors périmètre v8.4.0)** : l'identité **du poste** (mode poste, hub tmux et fenêtre natifs) garde la coque pour `config.conf` : ses projets natifs lisent ce fichier ; écart à la règle unique, à traiter dans un milestone ultérieur.
  - `secretReveal` suit la même règle : avec `space:"me"` (`config.conf` / `env.yaml`), un admin est servi par l'instance de son identité, qui ne révèle aucune valeur (son jeton GitHub est dans son coffre, §8) : refus, jamais la valeur masquée de la plateforme. Sans `space` : coque, `GITHUB_TOKEN` de la plateforme, inchangé.
  - `kind` autre que `backends.yaml`, `config.conf`, `env.yaml` : `space` sans effet (coque).
- Un client qui n'envoie pas `space` garde l'ancien comportement : aucune rupture de la forme des appels. Le client web envoie `space: "me"` depuis les pages
  personnelles (dev-frontend).
- Migration : une valeur déjà écrite dans le `config.conf` de la plateforme par l'admin via l'ancien écran reste en place (elle vaut pour les autres usages de la plateforme) ;
  elle n'est **pas** recopiée dans le `conf` de l'identité.

## v8.5.0 — progression d'ouverture en liste à coches (#466)

### Instantané — `newJob.steps[].items` **[NEW]**
Étape `démarrage` seulement, à côté de `phase` (inchangé) : la liste à coches du démarrage du conteneur
(`user-backends.md` §5 bis « Liste à coches »), émise **en entier** à chaque changement.
```json
{"name": "démarrage", "state": "running", "s": 34,
 "phase": "projet : paquets du projet (5) : make, libpq-dev, postgresql-client…",
 "items": [ {"g": "commun", "k": "phase", "n": "installation des outils (tmux, git, curl, sudo, gh)", "st": "done"},
            {"g": "commun", "k": "pkg",   "n": "jq", "st": "done"},
            {"g": "commun", "k": "setup", "n": "1/2 git config --global pull.rebase true", "st": "done"},
            {"g": "projet", "k": "pkg",   "n": "make", "st": "done", "note": "déjà présent"},
            {"g": "projet", "k": "pkg",   "n": "imagemagick", "st": "running"},
            {"g": "projet", "k": "setup", "n": "1/3 Dépendances", "st": "todo"} ]}
```
- `g` : `commun` | `projet` | `""` (conteneur `cl.boot` 5 : pas de groupe) ; `k` : `phase` | `pkg` | `setup` ;
  `st` : `todo` | `running` | `done` | `failed` ; `note` facultatif (« déjà présent », « non installé »). Paquet d'un autre
  gestionnaire ou entrée refusée : absent de `items` (masqué).
- Rendu client (maquette M1 A) : plan complet groupé Commun / Projet, paquets en grille de colonnes (150 px minimum, autant
  qu'il en tient), étapes de setup une par ligne, zone défilante de 320 px de haut.
- `n` et `note` : textes **déjà filtrés** par le serveur (`phaseDetail` : secrets masqués, contrôles retirés, 60 caractères),
  affichés en `textContent`. Ordre = ordre d'exécution. Au plus 64 paquets par groupe + les étapes de setup.
- `items` absent : ancien serveur ou projet sans conteneur — le client affiche `phase` comme avant. Champ **additif**.
- Étape terminée (`done`/`failed`) : `items` conservé avec son dernier état (le ✗ nomme l'élément en échec).
