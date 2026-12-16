# Contrat — variables d'environnement et options du launcher (v6.3.0)

> **[CHANGED v8.2.0, #408]** Les fichiers `backends.yaml` / `env.yaml` cités ici sont désormais des fichiers **logiques** : écrits en JSON (`backends.json`, `env.json`), lus en JSON, sinon convertis depuis le YAML. Règles : `config-json.md`.

> **[v8.0.0 — PRÉVAUT]** `contracts/v8-regle-unique.md` remplace toute distinction admin / utilisateur de ce contrat :
> une seule pile pour toutes les identités (`github-<id>`, `local-admin`, `local-<utilisateur>`), l'admin = identité +
> capacités, `_admin` supprimé. Nouveau réglage d'identité du launcher natif : `IDENTITY` (`config.conf`),
> `CL_IDENTITY`, `--identity` (§7 du contrat v8) ; `CL_K8S_VOLUMES` n'est plus lu (backend de la plateforme `pvc:`).

> v6.4.0 : `CL_SECRETS_DIR` (coffre des secrets) — voir `contracts/backends-remote.md` ; route `/files` et version du serveur — voir `contracts/web-server.md` (aucune nouvelle variable d'authentification).

> Interface entre le launcher (`ng2`), l'image de conteneur (`deploy/image/`), le chart Helm (`deploy/helm/`) et les
> procédures de déploiement. Ce fichier ne décrit que ce qui est ajouté ou modifié à partir de v6.3.0.
> Le backend peut ajuster un détail pour une contrainte technique, en le notant dans `contracts/CHANGELOG.md`.
> Règle générale : **sans aucune de ces variables, le comportement est celui de la v6.2.0** (hub Linux et exe Windows).

## Racine de base (#165)

| Élément | Valeur |
|---------|--------|
| Variable | `CL_ROOT_BASE=<dossier absolu>` |
| Option | `--root-base <dossier>` ou `--root-base=<dossier>`, acceptée à n'importe quelle position des arguments |
| Priorité entre les deux | l'option l'emporte sur la variable |

- L'option est retirée des arguments avant l'analyse de la sous-commande, puis reportée dans `CL_ROOT_BASE` du
  processus : toute relance (mise à jour, `relaunch`) la conserve.
- Les sous-commandes lancées **par tmux** (`nav`, `state`, `ctr-attach`, `layout-watch`, `mirror`, `relayout`)
  reçoivent `CL_ROOT_BASE` dans leur préfixe de commande, comme `CL_HUB` aujourd'hui (elles héritent de
  l'environnement du serveur tmux, pas de celui du launcher).

**Dossier de configuration — ordre de priorité**

1. `CL_CONFIG_DIR` (inchangé) ;
2. `<root_base>/.config/claude-launcher-ng2` — retenu **même si `config.conf` n'y existe pas encore** ;
3. `<dossier du binaire>/.config/claude-launcher-ng2` s'il contient un `config.conf` (mode portable, inchangé) ;
4. dossier personnel (inchangé).

**`config.conf` créé sous `root_base`** (première exécution) : la racine de projets et `CLAUDE_CONFIG_DIR` y sont
proposés relativement à `root_base` (`<root_base>/PROJETS`, `<root_base>/.claude`), jamais en `$HOME/GITHUB`.

**Chemins relatifs à la racine (revue LOT-4.1 M4)** : le `config.conf` créé sous une racine de base n'écrit AUCUN
chemin absolu : `GITHUB_DIR="${CL_ROOT_BASE}/PROJETS"` et `CLAUDE_CONFIG_DIR="${CL_ROOT_BASE}/.claude"`. Le fichier est
partagé par le hub Linux, l'exe Windows et le pod ; chacun développe `${CL_ROOT_BASE}` avec SA forme de la racine
(bash pour Linux, la lecture intégrée `confLite` pour Windows), donc un fichier créé par l'exe Windows reste correct
pour Linux et inversement. Le fichier n'est lu correctement que par un launcher dont `CL_ROOT_BASE` est posée (cas des
processus lancés par tmux et du pod, qui la reçoivent).

**Repli quand `CL_ROOT_BASE` est absente (revue LOT-4.1 M5)** : si `config.conf` utilise `${CL_ROOT_BASE}` et que la
variable n'est pas dans l'environnement du launcher (exe Windows, hub en mode portable dont le binaire est à la
racine), la racine est déduite de l'emplacement du fichier quand il est
`<racine>/.config/claude-launcher-ng2/config.conf` ; elle sert à développer `${CL_ROOT_BASE}` **pour cette lecture
seulement** (sous-processus bash de `LoadConfig` et `confLite`) : la variable n'est pas exportée et `RootBase()`
(donc « Racine de base » de `backends`, l'ordre du dossier de configuration, les valeurs par défaut) ne change pas.
Quand la forme ne correspond pas, les chemins qui en dérivent sont **écartés** et `backends` affiche « ⚠ config.conf
utilise ${CL_ROOT_BASE}, non résolue… » : jamais un « /PROJETS » silencieux. Limite : ne pas mélanger des launchers
antérieurs à v6.3.0 sur une racine neuve dont le `config.conf` a été créé par v6.3.0 (ils ne développeraient pas la
variable).

**`CLAUDE_CONFIG_DIR` sous la racine** : sans valeur dans `config.conf` (fichier neuf **ou existant** qui ne le pose
pas), `CLAUDE_CONFIG_DIR` vaut `<root_base>/.claude` (choix assumé : la configuration de claude suit la racine).
Une valeur posée dans `config.conf`, ou un `CLAUDE_CONFIG_DIR` déjà défini au lancement, l'emporte. La racine est
nettoyée (barre oblique finale, `.` et `..` retirés) avant tout usage.

**Option sans valeur** : `--root-base` sans argument, `--root-base=` ou `--root-base ""` est une erreur explicite
(« --root-base : valeur manquante »), code de sortie non nul, rien créé ; la variable n'est pas effacée en silence.

**Création au démarrage de `desktop`** : avec une racine de base posée, `desktop` (fenêtre et `--web`, pod compris)
crée `config.conf` sous la racine dès le premier lancement (création exclusive : aucun écrasement d'un fichier existant ni
d'un fichier créé au même instant par un autre launcher). Sans racine de base : comportement de la v6.2.0
(le fichier est créé par la coque tmux ou par `configure`).

**Racine invalide** (absente, pas un dossier, illisible) : message d'erreur nommant le chemin et sa source
(`CL_ROOT_BASE` ou `--root-base`), code de sortie non nul. Aucune configuration n'est créée ailleurs.

**`claude-launcher-ng2 backends`** — nouvelle section en tête :

```
Racine de base : /data/cl (CL_ROOT_BASE)        # ou « (--root-base) », ou « aucune »
  configuration   : /data/cl/.config/claude-launcher-ng2
  cache           : /data/cl/.cache/claude-launcher-ng2/cluster     (CL_CACHE_DIR)
  config de claude: /data/cl/.claude
  projets         : /data/cl/PROJETS
```

## Identité et état (#169)

| Variable | Rôle | Défaut |
|----------|------|--------|
| `CL_HUB_NAME` | Nom du launcher, à la place du nom de la machine : clé `hubs.<nom>` de `backends.yaml`, identité de propriétaire des sessions (`LauncherID`), hôte admis des serveurs web | nom de la machine |
| `CL_CACHE_DIR` | Dossier de cache du launcher, utilisé tel quel (jetons, préférences, navigateur apparié, état par projet, cache des milestones) | `$XDG_CACHE_HOME` ou `~/.cache`, suivi de `claude-launcher-ng2` (inchangé) |

- `CL_HUB_NAME` : `^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`. Valeur invalide : erreur au démarrage.
- Deux launchers qui partagent une racine doivent porter des noms différents (#176). **Garde** : avec `CL_HUB_NAME`
  posé, un témoin `hub-<nom>.presence` est tenu dans le dossier d'état (`CL_CACHE_DIR`, renouvelé toutes les 3 s,
  repris après 10 s ou si son processus est mort sur la même machine) ; un second launcher du même nom refuse de
  démarrer (`desktop`), message nommant le launcher déjà actif, code 1. Sans `CL_HUB_NAME`, aucun contrôle.
  Contenu du témoin : `<nom réel de la machine> <pid> <date> <identifiant de la prise> <identifiant du processus>`.
  Reprise : (1) pid de la même machine qui n'existe plus : tout de suite ; (2) témoin sans battement depuis 10 s :
  repris ; (3) **pod recréé sous le même nom** (même machine, **même pid** 1, autre identifiant de processus, ou
  sans identifiant : ancien format 6.3.0.x) : repris seulement quand son battement est silencieux depuis 6 s — un
  prédécesseur encore vivant (nœud isolé, pod forcé) bat toutes les 3 s et n'est jamais écrasé. Dans ce cas le
  démarrage **attend dans le processus** (15 s au plus, sans sortie en code 1, donc sans redémarrage du pod), puis
  refuse en nommant le prédécesseur. Le même processus et un autre processus vivant sont refusés tout de suite. Au
  `SIGTERM`, la place est rendue dès le début de l'arrêt.
- Le nom réel de la machine reste celui des espaces de PID des teams (écrits par Claude Code) ; `CL_HUB_NAME` ne
  change que l'identité du launcher.
- **Cache par défaut sous une racine de base** : il reste sous le dossier personnel (`$XDG_CACHE_HOME` ou
  `~/.cache`) — c'est un état par launcher, jamais partagé. Seul `CL_CACHE_DIR` le déplace. La section « Racine de
  base » de `backends` affiche la ligne « cache » avec sa source (`CL_CACHE_DIR` ou « défaut »).
- **Écritures partagées (#176)** : `projects.json`, le `settings.json` de `CLAUDE_CONFIG_DIR`, l'`env.yaml` d'un
  projet sont modifiés sous un verrou court (`<fichier>.lock`, création exclusive, repris après 20 s) puis écrits
  atomiquement (temporaire à nom unique puis renommage) ; `config.conf` et `env.yaml` neufs sont créés en
  exclusivité.
  Précisions (revue cycle 1) : le verrou porte un identifiant unique (pid + aléa) et sa libération ne supprime que
  le verrou qui le contient ; un verrou périmé (60 s) est repris sous un petit verrou de reprise
  (`<fichier>.reclaim`) après revérification, jamais un verrou vivant ; la péremption se mesure sur la date du
  fichier vue par le serveur de fichiers : des écarts d'horloge entre launchers doivent rester très inférieurs à
  60 s. Même schéma pour le témoin de présence (battement qui recrée un témoin supprimé et signale une place
  prise). Sous Windows, le renommage atomique est réessayé (violation de partage) et `ProcessAlive` rend toujours
  vrai : après un plantage, le témoin n'est repris qu'une fois périmé (10 s).
- **`settings.json`** : la liste des clés posées par le launcher est tenue **par launcher**
  (`claude-launcher/settings-env-<nom>.json` avec `CL_HUB_NAME`, `settings-env.json` sans, comme en v6.2.0) : un
  launcher ne retire que les clés qu'il a posées. Même clé posée par deux launchers avec des valeurs différentes :
  le dernier écrivain gagne.
- `CL_CACHE_DIR` : créé s'il manque. Tous les chemins de cache passent par lui, `milestones-v2.json` compris.
- Convention du chart : `CL_CACHE_DIR=<rootBase>/.cache/claude-launcher-ng2/<hubName>` (état sur le volume partagé,
  un dossier par nom de hub).

## Launcher dans un cluster (#168, #169)

| Variable | Rôle |
|----------|------|
| `CL_IN_CLUSTER` | `1` ou `0` : force la détection. Absente : détection automatique |
| `CL_ALLOW_HOST_BACKEND` | `1` : autorise le backend `host` dans un launcher en cluster (refusé par défaut) |
| `CL_K8S_VOLUMES` | `<racine>=<pvc>[,<racine>=<pvc>…]` : volumes du backend k8s **implicite** (sans `backends.yaml`) |

**Détection automatique** : `KUBERNETES_SERVICE_HOST` non vide **et**
`/var/run/secrets/kubernetes.io/serviceaccount/token` lisible. Les tests fixent `CL_IN_CLUSTER=0` dans leur bac à
sable : le conteneur de développement est lui-même un pod.

**Effets quand le launcher est en cluster**

- Backend k8s : **le `context` est ignoré** (même s'il est renseigné : il désigne un kubeconfig que le pod n'a pas) ;
  `kubectl` est appelé sans `--context` et sans `KUBECONFIG` (`env -u KUBECONFIG` si la variable est posée) et utilise
  le ServiceAccount du pod. Un même `backends.yaml` sert donc le hub (contexte) et le pod sans modification ; le
  diagnostic en cluster le dit : « contexte « k8s » ignoré : ServiceAccount du pod ». Hors cluster : inchangé.
- Backend k8s **sans `namespace`** : namespace du pod (fichier
  `/var/run/secrets/kubernetes.io/serviceaccount/namespace`), et non plus `default`.
- **Sans `backends.yaml`** : un backend implicite `k8s` (type `k8s`, namespace du pod, volumes de `CL_K8S_VOLUMES`)
  est proposé, comme podman et docker détectés aujourd'hui.
- Backend `host` : refusé, message « backend host refusé dans le pod du launcher (claude n'y est pas installé) »,
  sauf `CL_ALLOW_HOST_BACKEND=1`. Aucun outil n'est réclamé pour un backend indisponible.
- Jeton de l'interface en `desktop --web`, **en mode d'accès `token` seulement** (`CL_WEB_ACCESS`, ci-dessous ; en
  mode `none` il n'y a aucun jeton) : `CL_DESKTOP_TOKEN` s'il est fourni, sinon le jeton **conservé** dans
  `<cache>/desktop-web-token` (créé au premier démarrage, 0600). Il ne change plus à chaque redémarrage du pod.
  Hors cluster, `desktop --web` tire toujours un nouveau jeton (inchangé).

**Diagnostic et « Tester » d'un backend k8s en cluster** — étapes, dans l'ordre :

| # | Étape | Échec affiché |
|---|-------|---------------|
| 1 | `kubectl` présent | inchangé |
| 2 | API joignable avec le ServiceAccount du pod | « cluster injoignable (ServiceAccount du pod) : … » — plus de « contexte « » » |
| 3 | Droits, un par un (`kubectl auth can-i`) : `statefulsets` (get, list, create, patch, delete), `statefulsets/scale` (patch, update), `pods` (get, list, delete), `pods/exec` (create), `pods/log` (get) **[20261204]**, `events` (list), `persistentvolumeclaims` (get) | « droit manquant : <verbe> <ressource> » + conseil « mettre à jour le Role du chart (`helm upgrade`) » ; les sous-ressources (`statefulsets/scale`, `pods/exec`) sont contrôlées par `--subresource` (jamais la forme `TYPE/NOM`, lue comme un nom) ; erreur de l'appel (réseau, API) : « droit non vérifiable », sans ce conseil |
| 4 | Volumes déclarés | inchangé |
| 5 | Chaque PVC : présent, `Bound`, `ReadWriteMany` | inchangé |
| 6 | Chaque PVC est monté **dans le pod du launcher** au chemin déclaré dans `volumes` | « volume <pvc> non monté dans le pod du launcher à <racine> » |

L'étape `get namespace` n'est pas jouée en cluster : elle exigerait un ClusterRole.

## Mise à jour (#167)

| Variable | Valeur | Effet |
|----------|--------|-------|
| `CL_UPDATE_MODE` | `auto` (défaut) | comportement de la v6.2.0 |
| | `notify` | la nouvelle version est annoncée, sans téléchargement ni bouton d'installation ; texte « ↑ NG vX disponible · mise à jour par l'image » |

`CL_NO_UPDATE=1` et `--no-update` restent inchangés (pas d'installation au lancement). L'image fixe
`CL_UPDATE_MODE=notify`.

## Mode serveur : options de `desktop --web` (#167, #171)

| Option | Variable | Rôle |
|--------|----------|------|
| `--addr HÔTE:PORT` | — | inchangé |
| `--no-open` | — | inchangé |
| `--url <adresse publique>` | `CL_WEB_URL` | adresse publique derrière un proxy inverse — voir `contracts/desktop-web.md` |
| — | `CL_WEB_ACCESS` | **NEW** (LOT-4.4) — mode d'accès de l'interface web : `token` (défaut) ou `none` (sans jeton, ni cookie, ni session). L'emporte sur `desktop_web.access`. `none` exige une écoute en boucle locale ou une adresse publique en `https` — voir `contracts/desktop-web.md` « Mode d'accès » |
| — | `CL_WEB_ACCESS=proxy` | **NEW** (v7.0.0) — launcher de cluster derrière oauth2-proxy : identité par `X-Forwarded-User`, écoute en boucle locale exigée — `contracts/auth.md` §2 |
| — | `CL_WEB_ADDR` | **NEW** (v7.0.0) — adresse d'écoute lue par `entrypoint.sh` (défaut `0.0.0.0:8080`) |
| — | `CL_HEALTH_ADDR` | **NEW** (v7.0.0) — écoute séparée des sondes `/healthz` `/readyz` (vide : aucune) |
| — | `CL_WEB_ALT_URLS` | **NEW** (v7.0.0) — autres adresses publiques https admises (virgules) |
| — | `CL_AUTH_ADMINS`, `CL_AUTH_USERS` | **NEW** (v7.0.0) — logins GitHub des rôles `admin` et `user` (mode `proxy`) |

**Sortie de démarrage en cluster** (`CL_IN_CLUSTER` ou détection automatique) : la sortie standard part dans les
journaux du pod (`pods/log`, collecte) : **le jeton n'y est jamais imprimé**. Le lancement affiche l'adresse sans
jeton, l'endroit où lire le jeton (`<cache>/desktop-web-token`, ou « fourni par `CL_DESKTOP_TOKEN` ») et le message
d'arrêt du mode serveur (« Arrêt par SIGTERM… ») à la place de « Ctrl+C pour arrêter ». L'avertissement
« écoute hors de la boucle locale sans allow_lan » (`--addr 0.0.0.0` derrière l'Ingress) n'est pas affiché. Hors
cluster : sortie inchangée (lien d'amorçage avec jeton, Ctrl+C, avertissement). En mode d'accès `none` (LOT-4.4) :
l'adresse et la ligne « accès sans jeton », sans mention du fichier du jeton.

Arrêt : `SIGTERM` et `SIGINT` déclenchent un arrêt propre (serveur fermé, terminaux détachés, code 0). Les projets
restent ouverts dans leurs pods, comme à la fermeture de la fenêtre.

## Image de conteneur (#167)

| Élément | Valeur |
|---------|--------|
| Nom | `ghcr.io/ccoupel/claude-launcher` (paquet public) |
| Tags | `vX.Y.Z` (release, construit par la CI sur le tag) ; `vX.Y.Z.a` (version candidate, QUALIF) |
| Fichiers | `deploy/image/Dockerfile`, `deploy/image/entrypoint.sh`, `.dockerignore` |
| Contenu | binaire statique `claude-launcher-ng2`, `bash`, `git`, `gh`, `kubectl`, certificats racine. Pas de `claude`, pas de `tmux` |
| Utilisateur | non root, uid:gid `1000:1000` par défaut, remplaçables par le chart (`runAsUser`, `runAsGroup`) |
| Point d'entrée | `entrypoint.sh` : refuse de démarrer sans `CL_ROOT_BASE`, puis `exec claude-launcher-ng2 desktop --web --addr ${CL_WEB_ADDR:-0.0.0.0:8080} --no-open` (+ `--url` si `CL_WEB_URL`) — **[CHANGED]** v7.0.0 |
| Variables fixées | `CL_UPDATE_MODE=notify`, `HOME=/home/launcher` (dossier inscriptible, non persistant) |
| Port | `8080` |
| Version | `claude-launcher-ng2 version` rend le tag de l'image |

## v8.1.0 — comptes, limites, clé du coffre **[NEW]** (#261, #278, #246, #279)

> Décisions du GATE 2 (2026-12-12) P1, P4, P5, P6. Contrats liés : `accounts.md`, `auth.md` §10, `helm-values.md`
> (v8.1.0), `user-backends.md` §7. Sans aucune de ces variables, le comportement de la v8.0.0 est conservé, sauf
> deux points : le chiffrement des jetons du coffre (clé locale créée au premier usage, ci-dessous) et le compte des
> projets sur tous les backends.

| Variable | Valeurs | Défaut | Lue par | Effet |
|---|---|---|---|---|
| `CL_AUTH_REGISTRATION` | `1` ou absente | absente | mode `proxy` | `1` : inscription ouverte (page `/access-request`, `accounts.md` §6). Toute autre valeur non vide : refus de démarrer, « CL_AUTH_REGISTRATION : seule la valeur 1 est admise ». Ignorée hors mode `proxy`. |
| `CL_AUTH_MAX_PENDING` | entier 1–1000 | `20` | mode `proxy` | plafond des demandes `pending`. Invalide : refus de démarrer avec un message nommé. |
| `CL_USERS_MAX_PROJECTS` | entier 1–1000 | `30` | mode serveur | **[CHANGED]** compté sur tous les backends, admins compris (`accounts.md` §9). |
| `CL_USERS_MAX_RUNNING_PROJECTS` | entier 1–1000 | `5` | mode serveur | **[NEW]** projets en marche par compte (`accounts.md` §9). Invalide : refus de démarrer. |
| `CL_VAULT_KEY_FILE` | chemin absolu | (voir ci-dessous) | tous les modes | **[NEW]** fichier de la clé maîtresse du coffre. **Prime sur toute autre source.** |

Toutes sont réservées dans le chart (`$reservedEnv`). Les limites ne s'appliquent pas en mode poste.

## v8.1.1 — réseaux privés (#387)

| Variable | Valeurs | Défaut | Lue par | Effet |
|---|---|---|---|---|
| `CL_USERS_ALLOW_PRIVATE` | `true` ou `false` | `false` | mode serveur | **[NEW]** pose le global `users.allowPrivateNetworks` (Helm, `helm-values.md`) : plages privées et noms internes admis pour les backends des utilisateurs. Combinée en « OU » avec l'option `allowPrivate` du compte (`accounts.md` §10). Loopback, link-local et métadonnées restent refusés. Réservée dans le chart. |

### Clé maîtresse du coffre (P5) — source, chemin, format

**Ordre de recherche** (première source présente) :

| Mode | Source | Chemin | Création |
|---|---|---|---|
| tous | `CL_VAULT_KEY_FILE` | chemin donné | jamais créée par le launcher : absente ou illisible → refus de démarrer, « clé du coffre introuvable : <chemin> » |
| serveur (cluster) | Secret monté par le chart | `/var/run/claude-launcher/vault/vault-key` (posé dans `CL_VAULT_KEY_FILE`) | par le chart (`helm-values.md` v8.1.0) |
| hub Linux, mode poste Linux et macOS | fichier hors de la racine partagée | `$XDG_CONFIG_HOME/claude-launcher-ng2-key/vault.key`, sinon `~/.config/claude-launcher-ng2-key/vault.key` | au premier besoin (premier jeton écrit ou migration) |
| exe Windows | fichier protégé par DPAPI | `%LOCALAPPDATA%\claude-launcher-ng2-key\vault.key.dpapi` | au premier besoin |

- **Hors de la racine des données** :
  - le dossier de la clé n'est jamais sous `CL_ROOT_BASE`, `Ng2ConfigDir()` ni `%APPDATA%\claude-launcher-ng2` ;
  - un chemin résolu (liens suivis) sous la racine de base est refusé : « la clé du coffre ne doit pas être sur le
    stockage partagé » ;
  - en mode serveur, `CL_ROOT_BASE` est le PVC, et le montage du Secret est en dehors.
- **Format** (fichier en clair : `CL_VAULT_KEY_FILE`, Secret, hub Linux) :
  - texte ASCII imprimable `0x21`–`0x7E` ; les espaces et fins de ligne finaux sont retirés ;
  - 32 à 1024 octets après ce retrait ; hors format → refus de démarrer, avec un message nommé qui ne montre jamais la
    valeur ;
  - clé créée par le launcher : 64 caractères `[A-Za-z0-9]` tirés de `crypto/rand`, suivis d'un `\n`.
- **Droits** :
  - fichier créé par le launcher (hub, poste) : dossier `0700`, fichier `0600`, propriétaire = uid du processus,
    écriture atomique (`O_EXCL` puis renommage). À la lecture, un lien symbolique, des droits plus larges que `0600`
    ou un autre propriétaire font refuser la clé, avec un message nommé ;
  - fichier donné par `CL_VAULT_KEY_FILE` : les liens sont suivis (un Secret Kubernetes est un lien vers `..data/`).
    La cible doit être un fichier régulier ; `0444` est admis (montage du chart). Aucune exigence de propriétaire.
- **Windows (DPAPI)** :
  - `vault.key.dpapi` contient la sortie de `CryptProtectData` (portée utilisateur, sans `CRYPTPROTECT_LOCAL_MACHINE`,
    entropie fixe `claude-launcher-ng2 vault v1`, sans invite) appliquée à la clé au format ci-dessus ;
  - la lecture passe par `CryptUnprotectData` ;
  - droits NTFS : ceux de `%LOCALAPPDATA%` (profil de l'utilisateur) ;
  - code : `ng2/platform/dpapi_windows.go`, avec `dpapi_other.go` qui rend « non disponible » hors Windows ;
  - profil Windows réinitialisé ou autre compte → clé illisible (même cas que la perte de clé).
- **Identifiant de clé** (`kid`) : les 8 premiers octets de `SHA-256("claude-launcher-ng2 vault kid v1" ‖ clé)`,
  écrits dans l'en-tête de chaque fichier chiffré (`user-backends.md` §7). Il permet de reconnaître une clé changée
  sans rien déchiffrer.
- **Clé changée ou perdue**, avec des jetons chiffrés présents (`kid` différent) :
  - la clé n'est jamais régénérée par-dessus ;
  - les jetons concernés sont signalés « jeton illisible (clé du coffre changée) : ressaisis-le » ;
  - leur écrasement n'a lieu que par une ressaisie explicite de l'utilisateur (`claudeTokenSet`, `githubPatSet`…).
  - Clé absente en mode poste avec des fichiers `CLV1` présents : une nouvelle clé est créée seulement à la première
    ressaisie, avec un avertissement unique (audit `vault.key.created`).
- La clé n'est jamais journalisée, jamais dans `argv`, jamais transmise à un backend, un conteneur ou un pod.

### Sous-commande `migrate vault`

| Commande | Effet |
|---|---|
| `claude-launcher-ng2 migrate --check` | **[CHANGED]** relève aussi l'état du coffre : nombre de jetons en clair, chiffrés, illisibles (`kid` différent) ; clé trouvée ou non (`v8-regle-unique.md` §8) |
| `claude-launcher-ng2 migrate vault --decrypt [--identity <id>]` | **[NEW]** retour arrière vers la 8.0.0 : déchiffre en place les jetons de la liste fermée (`user-backends.md` §7), sous le verrou du coffre. Lancement launcher arrêté seulement (le verrou d'instance tenu → refus). Idempotent. |
| `claude-launcher-ng2 migrate vault --encrypt` | **[NEW]** chiffrement immédiat, sans attendre le démarrage (même traitement que la migration automatique) |
