# Contrat — v8.0.0 « Règle unique et isolation par identité (parité v6) »

> **[v8.1.0]** Addendum en fin de fichier (§12) : rôle tiré des listes Helm puis du registre des comptes
> (`accounts.md`), limites pour toutes les identités en mode serveur, clé du coffre en mode poste, `migrate --check`
> relève l'état du coffre, état d'interface par navigateur.

> Issues : #295 (V0), #296 (V1), #297 (V2, absorbe #288 et #289), #298 (V3), #299 (V4), #300 (V5), #301 (V6), #262,
> #316, #381. Plan : `.claude/workflow/plan-v8.0.0.md` (validé au GATE 2 du 2026-12-10). Décision : `docs/adr/0003-regle-unique.md`.
> Analyse : `.claude/workflow/analyse-unification-admin-utilisateur.md` (révisions 1 à 4, restaurée).
>
> **[BREAKING]** par rapport au contrat v7 :
> - `user-backends.md` §1 H1 « racine de l'admin inchangée » est retiré, et l'espace `_admin` est supprimé ;
> - une seule pile de gestion de projet pour toutes les identités ;
> - arborescence `<stockage>/<identité>/PROJETS/<catégorie>/<projet>` ;
> - **l'ancien format n'est pas lu** ;
> - uid 2000 pour toutes les identités en mode serveur ;
> - `/files/_admin/…` → `404` ;
> - repli « moteur ancien » du compagnon supprimé.
>
> Décisions de l'utilisateur :
> - 2026-12-01 : règle unique, identité `<auth>-<id>`, `local-admin`, vérification à blanc ;
> - 2026-12-10 : fusion complète ; LOCAL = `host` par adaptateur ; `/files` par le compagnon ; Q1 à Q4 ; P1 à P5.
>
> Ce contrat **prévaut** sur `user-backends.md`, `project-delete.md`, `web-server.md`, `desktop-dispatch.md`,
> `launcher-env.md`, `auth.md` et `helm-values.md` partout où ils distinguent l'admin de l'utilisateur. Ces contrats
> portent un renvoi en tête.

## 1. Identité et capacités

### 1.1 Identité

| Forme | Qui | Obtenue par |
|---|---|---|
| `github-<id>` | compte GitHub (utilisateur **ou** admin), `<id>` = identifiant numérique GitHub | mode serveur : login de l'en-tête oauth2-proxy → id (`ResolveUID`, inchangé) ; mode poste : `IDENTITY` déclarée (§7) |
| `local-admin` | compte local de secours `admin@local` (mode serveur) ; projets de l'ancien espace admin après migration (§8) | mode serveur : connexion `admin@local` ; mode poste : `IDENTITY=local-admin` |
| `local-<utilisateur>` | identité implicite d'un poste (mode poste A sans dossier `<auth>-<id>`) | déduite (§7) |

- Forme vérifiée : `^(github-[1-9][0-9]{0,18}|local-[a-z0-9][a-z0-9-]{0,40})$`. Toute autre valeur est refusée.
  - Mode serveur : `401` et audit.
  - Mode poste : refus de démarrer, avec un message qui nomme la valeur et sa source.
- `_admin` n'existe plus : ce n'est plus une identité, ni un dossier, ni un segment `/files`.
- Les `github-<id>` sont stables : un login GitHub renommé garde son identité (règle v7.1 `ForgetUserLogin` inchangée).

### 1.2 Capacités (droits en plus, jamais une autre pile)

Une identité a des **capacités**. Le rôle `admin` (`CL_AUTH_ADMINS`, `admin@local`) donne les capacités admin. Le code
de gestion de projet est **le même** pour toutes les identités : une capacité **autorise un champ ou une méthode**, elle
ne choisit jamais une autre implémentation.

| Capacité | Admin | Utilisateur | Effet |
|---|---|---|---|
| `server` (méthodes R1 : Plateforme, `userList`, `ForgetUserLogin`…) | oui | non | `auth.md` §4, inchangé |
| `platform-backends` (backends de la plateforme, `<config>/backends.yaml`, ServiceAccount du pod) | oui | non | en plus de ses propres backends (§4) |
| `lan` (réseau privé pour un backend) | oui | `users.allowPrivateNetworks` | `user-backends.md` §3, inchangé |
| `host-path` (stockage `path:` = bind d'un dossier de l'hôte, §4) | oui | non | backends docker/podman de la plateforme et mode poste |
| `host` (backend LOCAL, §5.3) | mode poste seulement | mode poste seulement | refusé en mode serveur pour toutes les identités (`CL_ALLOW_HOST_BACKEND` : essai) |
| `ssh` | mode poste seulement | mode poste seulement | refusé en mode serveur pour toutes les identités (P13, inchangé) |

### 1.3 Une instance par identité

- En mode serveur, chaque identité, admin comprise, a **sa** instance d'état d'interface : l'ancien `userSpace`, créé
  à la première requête et libéré 10 min après le dernier client (`user-backends.md` §9).
- Toutes les méthodes de projet passent par elle. L'application (fenêtre, hub, serveur web) ne garde que la coque et
  les méthodes `server`.
- En mode poste, il n'y a qu'une instance, celle de l'identité du poste (§7).
- Deux admins ne partagent plus rien : chacun ne voit que **ses** projets, plus les écrans d'administration.
- **`users.enabled` / `CL_USERS_ENABLED` SUPPRIMÉ [BREAKING]**.
  - En v7.1, `false` faisait servir tout compte authentifié par l'instance de l'admin (espace commun v7.0.0, aucun
    `users/` lu). Ce mode contredit la règle unique : il n'y a plus d'instance de l'admin ni d'espace commun.
  - En v8, toute identité, admin comprise, a toujours son instance.
  - Restreindre **qui** se connecte reste le rôle de l'authentification, inchangée : un compte GitHub absent de
    `CL_AUTH_USERS` et de `CL_AUTH_ADMINS` est refusé (`auth.md`).
  - Valeur résiduelle :
    - chart : `users.enabled` posé dans les valeurs → échec du rendu, avec le message « `users.enabled` n'existe plus
      en v8 : chaque compte a son espace ; restreindre l'accès : `auth.users` » ;
    - launcher : `CL_USERS_ENABLED=false` présent dans l'environnement → refus de démarrer, avec le même message.
      Aucun repli silencieux vers un espace commun.
  - La PROD n'est pas touchée : elle ne pose pas `users.enabled` et reste sur le défaut `true`.

## 2. Arborescence par identité

```
<stockage>/                         (PVC, volume, ou dossier de l'hôte : §4)
└── <identité>/                     « racine d'identité » : même forme que la racine v7 (RootBase), un niveau plus bas
    ├── PROJETS/<catégorie>/<projet>/
    └── .claude/                    configuration claude de l'identité (identifiants, historique, settings.json)
```

- **Profondeur fixe** : `<catégorie>/<projet>`, chaque segment de la forme `^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`
  (`userSegRE`). Une catégorie imbriquée (v7 admin) n'est pas lue. `migrate --check` la signale (§8).
- **`.claude` par identité** : jamais partagé entre identités, même sur un stockage commun. Il n'est monté que dans les
  conteneurs des projets de cette identité, jamais dans un compagnon (§5).
- **Propriétaire** : uid/gid **2000:2000** pour toutes les identités en mode serveur (`run_as` par défaut, modifiable
  par backend ; **[CHANGED v8.2.4, #438]** et par identité dans Mes paramètres, `user-resources.md` §3.3). Le dossier d'identité, `PROJETS/` et `.claude` sont créés à la première création d'un projet de
  l'identité, sous l'uid du backend, par le compagnon (`PROJETS/<cat>`) et par le bootstrap du projet (`.claude`).
  Un sous-chemin absent est créé par le moteur (kubelet, docker) en `root:root`. Le compagnon (pid 1 root) remet donc
  `<identité>` et `<identité>/PROJETS` au `run_as` **avant** d'annoncer `Ready`, et l'étape root du bootstrap fait de
  même pour `<identité>/.claude`.
- **État du launcher** (hors stockage des projets, inchangé en forme) :

```
<config>/                               (<CL_ROOT_BASE>/.config/claude-launcher-ng2, ou le dossier de config du poste)
├── backends.yaml, config.conf, env.yaml   PLATEFORME : backends de la plateforme et réglages réservés (capacité server)
└── users/<identité>/                   état de CHAQUE identité, admin et local-admin compris
    ├── backends.yaml                   ses propres backends (§4)
    ├── vault/                          ses secrets (kubeconfig, TLS, PAT GitHub, jeton claude `_claude/`, clé d'approbation)
    ├── config.json, env.yaml           ses réglages (§7 bis de user-backends.md)
    └── traces.json                     projets vus
```

- `<config>/admins/<compte>/` (coffre du jeton claude par compte admin, v7.1) est **fusionné** dans
  `<config>/users/<identité>/` (§8).
- `projects.json` (affectation projet → backend de l'admin) et le registre commun `trust.json` **ne sont plus lus**.

## 3. Objets d'exécution

- **Nom** : `cl-<h8>-<catégorie>-<projet>`, où `<h8>` = 8 hex de `sha256(<identité>)` (`UserObjName`, inchangé pour les
  utilisateurs v7). Compagnon : `cl-<h8>--files-<backend>` (§5).
- **Labels** (tous les objets du launcher, toutes identités) :
  - `cl.launcher=ng2` (projets seulement, jamais le compagnon) ;
  - `cl.user=<identité>`, `cl.backend`, `cl.category`, `cl.project` (le **nom**, jamais un chemin), `cl.ctr`.
- **Découverte** : une seule, par identité. Les objets `cl.launcher=ng2` **et** `cl.user=<identité>` d'un backend, plus
  les traces. Un objet d'une autre identité n'existe pas pour l'appelant, même sur un backend partagé.
- **Ancien format non lu** : objets nommés `<catégorie>-<projet>` ou `cl-<projet>-<h>`, objets sans `cl.user`, et
  annotation `cl.project` = chemin. Ils ne sont ni listés, ni ouverts, ni supprimés par le launcher.
  `migrate --check` les liste pour suppression manuelle (§8).
- **Constructeur unique** en liste blanche (`userManifest` / `userRunArgs`, `user-backends.md` §5 bis), pour toutes
  les identités. Les champs propres aux capacités (§1.2 : `host-path`, backends de la plateforme) sont ajoutés **par
  capacité**, jamais par une seconde fonction. `placePod`, `runArgs`, `withResources` et `CtrName` sont retirés comme
  constructeurs de projet.
- **Chemin vu depuis le conteneur** : `/space` = la racine d'identité, pour **tous** les conteneurs. Le projet est en
  `/space/PROJETS/<cat>/<proj>`, et `CLAUDE_CONFIG_DIR=/space/.claude`. Le backend `host` (§5.3) garde le chemin réel.
- **[CHANGED v8.2.4, #438, ADR 0004 proposé]** L'uid 2000:2000 devient le **défaut** de toutes les identités : chacune
  le change dans Mes paramètres (puis `run_as` d'un backend propre), backends de la plateforme compris ; migration du
  propriétaire au démarrage de chaque projet (`user-resources.md` §3.3, §7). Le texte ci-dessous reste vrai sans réglage.
- **uid** : `run_as` du backend, sinon **2000:2000** (toutes identités, mode serveur). Aucun conteneur de projet ne tourne
  en root après le démarrage (bootstrap v7 inchangé : pid 1 root le temps de l'étape root, puis l'uid du traitement).
- **Options par projet** (#289) : la zone d'options de pod/conteneur par projet (`user-backends.md` §5 bis) vaut pour
  toutes les identités.
- **Hostname, session tmux** : inchangés (`<proj>`, `CtrSession`).

## 4. Stockage d'un backend

| Déclaration | Backend | Identités | Montage du projet |
|---|---|---|---|
| `pvc: <nom>` (+ `namespace`) | k8s | toutes | `subPath: <identité>/PROJETS/<cat>/<proj>` sur `/space/PROJETS/<cat>/<proj>`, `subPath: <identité>/.claude` sur `/space/.claude` |
| `volume: <nom>` | docker, podman | toutes | sous-chemins `<identité>/PROJETS/<cat>/<proj>` et `<identité>/.claude` (docker ≥ 26 / podman ≥ 5) |
| `path: <dossier absolu>` | docker, podman de la **plateforme** ou du mode poste | capacité `host-path` | bind de `<dossier>/<identité>/PROJETS/<cat>/<proj>` et `<dossier>/<identité>/.claude` |
| (aucun) | `host` (mode poste) | toutes | chemin réel sous la racine d'identité du poste (§7) |

- **Backend de la plateforme** : k8s du namespace du launcher, `pvc:` = le PVC racine (PROD `claude-projets`, QUALIF
  `claude-projects-qualif`), ServiceAccount du pod. Il remplace `volumes:` et `CL_K8S_VOLUMES`, qui **ne sont plus lus**
  (refus nommé à la lecture de `backends.yaml` : « `volumes:` n'est plus lu en v8 : déclare `pvc:` »).
- Les backends de la plateforme sont visibles des identités qui ont la capacité `platform-backends`. Chaque identité y
  range ses projets sous **son** dossier.
- Un backend déclaré par une identité garde les règles v7 : liste blanche, TLS, droits vérifiés, refus ssh/`host`.

## 5. Compagnon de fichiers pour toutes les identités

> Remplace `user-backends.md` §4 bis là où il parle d'utilisateur. Inchangé ailleurs : exécution sous l'uid du projet,
> gardes, verrous, drain, atomicité, outils standard, état et interface.

### 5.1 Objet

- **Un par identité × backend** (pool : un pour le pool). Nom `cl-<h8(identité)>--files-<backend>`. Labels
  `cl.companion=files`, `cl.user=<identité>`, `cl.backend`, `cl.companion.def`.
  - Le schéma de définition est **relevé** en v8. Les compagnons 7.2.0 sont donc recréés : nouveau montage, aucun
    accès au stockage pendant la recréation.
- **Montage** : `<identité>/PROJETS` du stockage sur `/space/PROJETS`, en sous-chemin.
  - k8s : `subPath` ;
  - docker : `volume-subpath` ;
  - podman : `subpath` ;
  - `path:` : bind de `<dossier>/<identité>/PROJETS`.
  - Jamais `.claude`, jamais une autre identité, jamais la racine du stockage.
- **Repli « moteur ancien » SUPPRIMÉ (P5)** : docker < 26 ou podman < 5, ou un sous-chemin refusé par le moteur
  (détection par version puis essai, inchangée), donnent l'état `error{kind: engine}` avec le refus nommé « moteur trop
  ancien : docker ≥ 26 / podman ≥ 5 requis (sous-chemin de volume) — mets à jour le moteur du backend « <b> » ».
  - Aucun montage du volume entier.
  - `claudeVisible`, l'audit `backend.companion.fallback` et la ligne « ℹ `.claude` visible » sont **retirés**.
  - Le compagnon d'un tel backend reste absent. Les réglages, la création, la suppression, le déplacement et `/files`
    sont refusés avec cette cause. Ouvrir, Fermer, F5 et les sessions n'en dépendent pas.
- **uid des opérations** : uid/gid lus sur le dossier du projet (`stat`), égaux au `run_as` du backend (2000 par
  défaut). Une différence donne un refus nommé (code 13), comme en v7.2.0.

### 5.2 Réconciliation : toutes les identités (#381)

- Au **démarrage du serveur**, la réconciliation passe sur toutes les identités connues :
  - `users/*/` qui ont un `backends.yaml` ;
  - identités admin (backends de la plateforme), `local-admin` compris.
  - Ensuite, une passe par minute, pour chaque identité qui a au moins un projet (trace ou objet) sur le backend.
- La réconciliation **ne dépend plus** d'une requête du client (v7.2.0 : seulement dans `userSpace.dispatch`). Un
  serveur avec une seule identité admin et zéro utilisateur réconcilie le compagnon de chaque backend qui porte un
  projet de cette identité (critère d'acceptation de #381).
- `backendStates.companion` et `backendCompanionRecreate {backend}` sont **communs** à toutes les identités. Le
  propriétaire est l'identité. L'admin ne recrée pas le compagnon d'une autre identité (méthode R1 hors périmètre de
  la v8.0.0).
- L'ancien compagnon 7.2.0 d'un backend (même identité, même backend, ancienne définition) est remplacé par la
  réconciliation (règle de nommage v7.2.0 inchangée).

### 5.3 Backend LOCAL (`host`, mode poste) : adaptateur local

- Pas de conteneur. Le **launcher** exécute les opérations de fichiers derrière **la même interface** que le
  compagnon :
  - lire ;
  - écrire avec condensé attendu ;
  - vérifier git (durci : `gitHardEnv`, `-c` épinglés, liste noire de configuration) ;
  - supprimer le dossier ;
  - déplacer ;
  - servir `/files` ;
  - `Ready`.
- **Mêmes gardes que le compagnon** :
  - chemin construit par le launcher sous `<racine d'identité>/PROJETS/<cat>/<proj>` (profondeur 2) ;
  - `realpath` égal, aucun lien dans le chemin ;
  - propriétaire = uid courant du launcher ;
  - verrou par projet ;
  - écriture atomique.
- `backendStates.companion` vaut `{state: "running", local: true}` (toujours prêt).
- En mode serveur, `host` reste refusé (§1.2) : l'adaptateur local n'y sert jamais.

> Liens (suppression d'un projet) : la racine d'identité est résolue UNE fois ; les liens et jonctions sont refusés SOUS elle (catégorie, projet, y compris point d'analyse Windows). Un lien sur la racine elle-même (ou sur un de ses ascendants : jonction, nom 8.3, profil redirigé) est de la responsabilité de l'administrateur du poste.

#### Identifiant de projet du backend `host` (LOT-1.4b)

- Identifiant : `host/<cat>/<proj>`. Les dossiers du poste gardent leur **nom réel** (majuscules, `_`, espaces) : la règle stricte des
  projets d'utilisateur (minuscules, chiffres, tirets) ne s'applique **pas** à `host`, **en mode poste seulement**. En mode serveur
  (`InCluster`), `host` n'ouvre rien, pour aucune identité, et la règle stricte reste.
- Refusés : segment vide, séparateur (`/`, `\`), `.` / `..`, nom caché (préfixe `.`), `:`, caractère de contrôle ; et tout projet dont le
  chemin **réel** (après `EvalSymlinks`) sort de `<racine d'identité>/PROJETS` (lien vers une autre identité).
- Le nom **`host` est réservé** au backend local implicite : un backend déclaré `host` d'un autre type est refusé à la validation et au chargement,
  pour toute identité (la règle laxiste ne peut ainsi jamais s'appliquer à un backend d'utilisateur). Aucun cas existant dans les fixtures,
  la documentation ni les charts.

- **Compagnon d'agent sans clé** (retour au template, `teamAgentSet` « default ») : l'écriture d'un contenu vide d'un `.claude/agents/<n>.md` **supprime** le fichier sur le backend
  local ; sur un backend conteneur le script du compagnon écrit un fichier vide. Le résultat observable est le même pour toutes les identités : un fichier vide est lu comme **absent**
  (`Companion` faux, ligne en source « template ») — le script d'écriture du compagnon, sensible, n'est pas modifié pour cette seule différence de disque.

### 5.4 Chemin de fichiers unique

- **Tout** accès du launcher au contenu d'un projet passe par l'interface fichiers : compagnon pour les backends
  conteneur, adaptateur local pour `host`. Cela vaut pour toutes les identités et pour un projet ouvert ou fermé.
- Sont concernés : `env.yaml`, `env-template.yaml`, `trust.json` (scellé par projet, §6), `state.json`,
  `init-proposed`, `.git/info/exclude`, vérification git, suppression, **déplacement**, **`/files`**, **lecture des
  cartes et de l'arbre** (git, branche, équipe, milestones : V3, #298).
- **Retiré** :
  - toute lecture ou écriture directe de la racine par le processus du launcher, en mode serveur ;
  - le déplacement par `mv` dans le conteneur du projet (v7.1.1) ;
  - `/files` par exec dans le conteneur du projet (v7.1) ;
  - le repli de lecture dans le conteneur du projet (« exception à valider » de §4 bis) : **supprimé**, un compagnon
    indisponible donne un refus nommé.

## 6. Approbation de l'environnement

- Une seule règle pour toutes les identités : `trust.json` **scellé par projet** (HMAC, clé d'approbation du coffre de
  l'identité), écrit par le compagnon (`user-backends.md` §6 bis).
- Le registre commun `<config>/trust.json` de l'admin n'est plus lu. Les approbations des projets de `local-admin` sont
  **perdues** (décision P3) : chaque `env.yaml` est redemandé à la première ouverture.

## 7. Mode poste (launcher natif : hub tmux, fenêtre native, exe Windows)

> Reprend la section V4 du brouillon (révision 5, deux configurations) en l'adaptant à §2 : la racine d'identité contient
> `PROJETS/` et `.claude`.

### 7.1 Deux configurations

| Mode | Réglage | Identité | Racine d'identité | État du launcher |
|---|---|---|---|---|
| **A — dossier d'identité** | `IDENTITY` vide | **déduite** : nom du dossier de la racine de base (`CL_ROOT_BASE`) s'il est de la forme `<auth>-<id>`, sinon `local-<utilisateur du système>` (caractères hors `[a-z0-9-]` → `-`) | la racine de base (`CL_ROOT_BASE`), sinon le dossier personnel (comportement v7) | `<racine de base>/.config/claude-launcher-ng2` (v7) |
| **B — stockage + identité** | `IDENTITY=<identité>` (ou `CL_IDENTITY`, ou `--identity`) | déclarée, forme §1.1 | `<racine de base>/<identité>` | `<racine de base>/.config/claude-launcher-ng2` (**hors** du dossier d'identité, commun au stockage) |

- **Priorité** : `--identity` > `CL_IDENTITY` > `IDENTITY` (`config.conf`, rubrique Launcher). Une valeur invalide
  bloque le démarrage avec un message nommé.
- **Une seule identité** par launcher natif.
- `GITHUB_DIRS` reste lu : par défaut `<racine d'identité>/PROJETS`. Une racine hors de la racine d'identité est
  refusée en mode B.
- **Isolation** : l'arbre ne montre que les projets de l'identité, à profondeur fixe (§2). Les objets portent
  `cl.user=<identité>`, et la découverte ne retient que ceux-là, même sur un backend partagé.
- **Pas d'authentification** en mode poste : l'identité sert à ranger et isoler, elle n'est **pas** une frontière de
  sécurité. Un processus du poste peut lire le stockage. C'est documenté.
- **Consommation** : celle de l'identité, avec la même règle de source qu'en mode serveur. D'abord le jeton
  `setup-token` du coffre de l'identité, sinon `.credentials.json` du `.claude` de l'identité.
- **Fichiers dans le navigateur** :
  - serveur de maquettes du poste (8765) ;
  - `CL_BROWSER_PATH_MAP` calculée depuis la racine d'identité ;
  - en mode B, l'URL a la forme `…/files/<identité>/<cat>/<proj>/…`.
- **Jetons** : coffre de l'identité ; injection par le canal unique (`source-file` tmpfs, `user-backends.md` §8).

### 7.2 Hub de la racine partagée MooseFS

Le hub et la PROD partagent le stockage et l'état. Après migration, le hub tourne :
- en **mode B** : `CL_ROOT_BASE=<racine>`, `IDENTITY=local-admin` ;
- **sous un compte uid 2000** (§8).

Le mode A sur `<racine>/local-admin` est **à proscrire** : il déplacerait l'état du launcher dans le dossier
d'identité, séparé de celui de la PROD.

## 8. Migration v7 → v8 (V5, `ng2/docs/migration-v8.md`)

### 8.1 Principe

- **Périmètre : la PROD de l'utilisateur seulement** (décision du 2026-12-11). Il n'y a aucun autre déploiement à
  migrer, donc aucun effort de compatibilité générique au-delà de la documentation. `--check` relève la disposition
  réelle de cette PROD :
  - la racine `<racine>` de l'admin et le PVC `claude-projets` ;
  - les utilisateurs de `<config>/users/` ;
  - le hub de la racine partagée.
  Il n'y a pas de détection d'autres dispositions.
- **Aucun outil ne déplace ni ne modifie** : la migration est manuelle et documentée.
- `claude-launcher-ng2 migrate --check` est une **vérification à blanc**, en lecture seule, avec une sortie texte et
  une sortie JSON (`--json`).
  - Elle s'exécute hors ligne : launcher arrêté, binaire v8.
  - Codes de sortie : 0 (rien à faire), 1 (actions listées), 2 (bloquant : collision, profondeur, nom invalide).

### 8.2 Ce que `--check` relève (stockage de la PROD, par identité cible)

1. **Déplacements** (le `mv` d'un même système de fichiers est un renommage immédiat) :
   - projets de l'ancien espace admin : `<racine>/PROJETS/…` → `<racine>/local-admin/PROJETS/…` (décision P1) ;
   - `<racine>/.claude` → `<racine>/local-admin/.claude` ;
   - projets d'utilisateur 7.x : `<stockage>/PROJETS/…` → `<stockage>/<identité>/PROJETS/…` ;
   - `<stockage>/.claude` → `<stockage>/<identité>/.claude`.
2. **Bloquants** :
   - catégorie imbriquée (profondeur ≠ 2) ;
   - segment hors `userSegRE` ;
   - deux projets dont les noms d'objet coïncident (`dnsSlug`) ;
   - cible déjà existante.
3. **uid (2000)**, par cible :
   - nombre de fichiers hors `2000:2000` et durée estimée du `chown` ;
   - bits setuid/setgid qui seront perdus ;
   - liens qui sortent de la cible ;
   - processus attendus en 2000 (pod launcher, hub).
4. **Objets à supprimer** (ancien format, §3) et **compagnons 7.2.0** à recréer.
5. **Réparations** :
   - dépôts avec worktrees (`git worktree repair`) ;
   - dossiers d'historique `.claude/projects/<chemin encodé>` à renommer (ancien chemin réel → `/space/PROJETS/<cat>/<proj>`) ;
   - chemins absolus de l'ancienne racine trouvés dans les projets (hooks, `settings.json`, scripts), à corriger à la main.
6. **Configuration** :
   - `volumes:` / `CL_K8S_VOLUMES` → `pvc:` ;
   - `<config>/admins/<compte>/` → `<config>/users/<identité>/` ;
   - `projects.json` et `trust.json` ignorés ;
   - hub en mode B (§7.2).
7. Le **rattachement** d'un projet de `local-admin` à `github-<id>` (fermer, `mv`, supprimer l'objet de `local-admin`,
   réparations, ouvrir depuis le compte GitHub) est **documenté seulement**, dans `migration-v8.md`. `--check` ne le
   relève pas.

### 8.3 Bascule uid 2000 (Q2)

- `chown -R --no-dereference 2000:2000` sur :
  - les dossiers d'identité déplacés ;
  - `<config>` (état du launcher).
  - Jamais la racine entière, ni `PRIVATE/`, ni le binaire du hub.
- Exécution par un **Job ponctuel** (root ou `CAP_CHOWN`, PVC monté) préparé par `infra`. **Jamais par le launcher.**
  Valeurs : `helm-values.md` §v8.0.0 (`migration.chown`). L'instantané MooseFS est une action humaine (aucun outil côté
  pods).
- **Idempotent** : une interruption se reprend en relançant la même commande. Fin de l'opération : `find <cible> ! -uid
  2000 -o ! -gid 2000` vide.
- Pod launcher en `runAsUser/runAsGroup 2000` (valeurs Helm v8). Hub relancé sous un compte uid 2000.
- **Retour arrière** : instantané MooseFS (préféré) ; à défaut, `chown -R 1000:1000` des mêmes cibles et déplacements
  inverses, puis chart 7.2.0 et hub 7.2.0 sous le compte 1000.
- L'ordre complet de bascule (QUALIF puis PROD) est dans `migration-v8.md`. Il est repris du plan
  (« Plan de bascule uid 2000 »).

### 8.3 bis Hub serveur

- Le hub du serveur (pane tmux du pod) passe **lui aussi** par l'identité : mode B (`CL_ROOT_BASE=<racine>`,
  `IDENTITY=local-admin`). **Identité obligatoire** : sans identité résolue le hub refuse de démarrer, avec un message
  nommé, jamais de repli sur les conteneurs « path-based ».
- Une seule règle partout : ouverture, fermeture, rattachement et placement des projets conteneur par les moteurs de
  l'identité (`OpenUserProject`, `PlaceUser`) ; plus de choix d'exécution à la première ouverture ; l'affectation
  héritée (`projects.json`) n'est plus consommée qu'en **lecture** (migration #300, refus nommé §8.4).
- **Ordre de déploiement PROD** : migrer les projets path-based vers `local-admin` (#300), **puis** déployer le binaire.
  Avant la migration, le hub serveur de la PROD n'ouvre pas ses projets path-based.

### 8.4 Mode poste

- Il n'y a **aucune migration outillée** : la décision du 2026-12-11 limite la migration à la PROD.
- Le hub de la racine partagée suit la PROD (§7.2).
- **Poste Windows ou poste isolé** : il démarre en mode A sans déplacement, et ses conteneurs locaux sont recréés (nouveau
  nom, labels `cl.user`). Une note de `migration-v8.md` suffit.
- **Conteneurs path-based v7 résiduels** (nommés d'après le chemin du projet, sans `cl.user`) : à la **première
  ouverture** du projet, un ancien conteneur **arrêté ou sans session vivante** est supprimé (volumes gardés ; les
  données sont dans le dossier du projet, `claude` reprend par `/resume`) puis l'objet nommé d'après l'identité est
  créé. Un ancien conteneur **en marche avec une session vivante** est **refusé** (« ancien conteneur v7 en cours
  d'exécution : fermez le projet puis rouvrez ») sans rien casser.
  La règle vaut aussi pour le hub serveur (racine partagée) ; k8s : les StatefulSets path-based sont repris par la migration #300.
- **Pools** (backend de plusieurs machines : pools nommés, drain, charge commune) : le placement est UN seul, celui des
  moteurs d'identité (`PlaceUser`, calculé sur l'objet nommé d'identité) ; le placement par chemin de la v7 disparaît
  avec la pile native. Aucun refus du backend pool en mode poste.
- **Affectation héritée** (`projects.json`, `prefer` d'`env.yaml`) d'un projet du poste à un backend conteneur :
  **refusée tant que le projet n'est pas recréé sur un backend de l'identité** (« affectation v7 vers le backend <x> :
  recréez le projet sur un backend de l'identité »). La ligne du projet est marquée, le dossier et les données sont
  intacts, l'affectation n'est pas modifiée, et le projet ne s'exécute **jamais** sur l'hôte en silence.

## 9. Isolation (#316, #262)

- **Stockage (#316)** : par le launcher, une identité ne lit ni n'écrit jamais le dossier d'une autre identité, même sur
  un stockage commun.
  - Montages limités à `<identité>/…` (§3, §5).
  - `/files` limité au segment de la session (§10).
  - Compagnon par identité.
  - Limite assumée (inchangée) : une identité qui déclare elle-même un backend avec des accès au stockage d'autrui peut
    l'atteindre **hors du launcher** (avertissement I2 conservé).
- **Réseau (#262)** : sur le backend de la plateforme (namespace du launcher), une NetworkPolicy n'admet vers un pod de
  projet que :
  - les pods de **même** `cl.user` ;
  - le pod launcher (exec, sondes).
  - Les backends déclarés par une identité sont hors de portée (le launcher n'a pas le droit de poser des
    NetworkPolicies chez eux), ce qui est documenté.
  - Mise en œuvre : NetworkPolicy statique `<release>-projects` du chart. Elle refuse **toute** entrée vers les pods de
    projet et les compagnons, y compris entre projets d'une même identité ; l'`exec` passe par l'API, pas par le réseau.
    Une politique par identité (`networkPolicy.projects.allowSameIdentity`) est reportée : non implémentée en v8.0.0. Détail : `helm-values.md` §v8.0.0.
- **Pod launcher** : il ne monte que l'état `<racine>/.config` (`volume.mount: state`), et non plus la racine. Aucune
    lecture directe des projets n'est donc possible (§5.4).

## 10. `/files`

- **Forme** : `GET /files/<segment>/<catégorie>/<projet>/<chemin relatif>`. Segment :
  - mode serveur : le **login** d'une identité GitHub (inchangé pour les utilisateurs), `local-admin` pour
    `admin@local` ;
  - mode poste B : `<identité>`.
- **Accès** : le segment doit être celui de la session. Sinon `404`, jamais `403` (inchangé).
- **`/files/_admin/…` → `404`**, sans redirection (décision P4). Les adresses publiées (hook de session, consignes)
  sont recalculées depuis `CL_BROWSER_PATH_MAP`.
- **Servi par le compagnon** (§5.4) ou par l'adaptateur local, **projet ouvert ou fermé**.
  - Flux sous l'uid du projet, `Range` pris en charge.
  - Taille servie au plus 64 Mio, délai 60 s par requête, plafond d'exec `AcquireExec` de l'identité.
  - Cache court (ETag = taille + date de modification) ; listing de dossier limité à 2 000 entrées.
  - Compagnon indisponible : `503` avec la cause nommée (page HTML courte), jamais un contenu partiel.
- Fichiers cachés (`.git`, `.claude-launcher`, `.claude`) : règle v7.1 inchangée (refus).

## 11. Méthodes (dispatch)

- **Communes à toutes les identités** (une implémentation) : toutes les méthodes de projet et de backend de la liste
  `userMethods` v7.2.0, plus `projectMoveResume` et `projectMoveAbort` (journal commun, reprise réelle). Elles
  comprennent notamment :
  - `projectPurge`, `backendCompanionRecreate`, `projectDeleteInfo`, `projectDelete`, `projectMove` ;
  - `projectSettings`, `projectApply`, `create`, `backendStates` ;
  - **`teamAgentSet`** (modèle et effort d'un teammate) : réservée à l'admin en v7, elle devient commune. C'est une
    écriture dans le projet (`.claude/agents/<agent>.md`, `settings.json` du projet), faite par l'interface fichiers
    (§5.4). **[CHANGED v8.4.0, #451 T15]** Commune veut dire aussi **sans refus distant** : un utilisateur n'a que
    l'accès web. Le refus « réservé à la fenêtre native » (v6.9.0, P1) est levé partout, côté serveur, côté client et
    dans `access.deny` (`desktop-dispatch.md` « v8.4.0 — réglage modèle/effort des teammates en accès web »,
    `auth.md` §4).
- **`server`** (R1, admin) : inchangées (`auth.md` §4). Elles ne touchent jamais aux projets d'une identité.
- **Retirées** :
  - les implémentations admin de ces méthodes (`App.dispatch` pour les projets) ;
  - `execApply` (choix du backend et de l'image d'un projet par l'admin). Le backend d'un projet n'est plus modifiable
    depuis la v7.1.1 ; l'image passe par les options par projet (#289).
- **Formes de réponse** : celles de l'utilisateur v7.2.0, identiques pour l'admin (règle de parité,
  `feedback-ui-identique-multiuser`). Aucun écran nouveau.

## 12. Addendum v8.1.0 — comptes, limites, coffre chiffré **[CHANGED]** (#261, #278, #246, #279, #260)

### 12.1 Rôle et capacités (complète §1.2)

- Le **rôle** d'une identité GitHub vient, dans l'ordre :
  1. de `CL_AUTH_ADMINS` / `CL_AUTH_USERS`, prioritaires ;
  2. sinon du registre `users/registry.json` (compte `active`).
  `local-admin` reste admin sur les hôtes admis (`accounts.md` §3, §4).
- Les **capacités** du tableau §1.2 sont inchangées : elles suivent le rôle, quelle que soit sa source. Un changement de
  rôle dans le registre change les capacités à la requête suivante (instance relâchée, flux fermés).
- Capacité `server` : méthodes `account*` en plus, `userList` en moins (`auth.md` §10).
- **Limites** (`accounts.md` §9) : en mode serveur, elles valent pour **toutes** les identités, admins et
  `local-admin` compris (P4). C'est un droit en moins identique pour tous, jamais une autre pile de code. Aucune limite
  en mode poste.

### 12.2 Instance par identité (complète §1.3)

L'instance reste unique par identité. L'état de **sélection** (projet sélectionné, carte, équipe) y est tenu **par
client** (navigateur, ou `native` pour la fenêtre) : `desktop-dispatch.md` v8.1.0. Tout le reste reste par identité.

### 12.3 Mode poste : clé du coffre (complète §7.1)

- Les jetons du coffre de l'identité du poste sont chiffrés comme en mode serveur (`user-backends.md` §7).
- La clé maîtresse est hors de la racine de base : `~/.config/claude-launcher-ng2-key/vault.key` sous Linux et macOS,
  `%LOCALAPPDATA%\claude-launcher-ng2-key\vault.key.dpapi` (DPAPI) sous Windows. `CL_VAULT_KEY_FILE` prime
  (`launcher-env.md` v8.1.0).
- Mode B (plusieurs identités sur un même stockage, une par poste) : une clé par poste et par compte système. Le coffre
  d'une identité ouverte depuis deux postes exige la **même** clé sur les deux (copie manuelle de `vault.key`, ou
  `CL_VAULT_KEY_FILE`), sinon les jetons s'affichent « illisibles » sur le second. C'est documenté.
- Rappel §7.1 : en mode poste, l'identité n'est pas une frontière de sécurité. Le chiffrement protège les jetons sur le
  **stockage partagé** (MooseFS, instantanés), pas contre un processus du poste.

### 12.4 Hub de la racine partagée (complète §7.2)

La clé du hub est celle de son compte système (`~/.config/claude-launcher-ng2-key/vault.key`, hors MooseFS). La
sauvegarder vers `PRIVATE/GLOBAL/` est une action humaine, rappelée par la documentation.

### 12.5 `migrate --check` (complète §8.2)

Ajoute, par identité : nombre de jetons de la liste fermée en clair, chiffrés et illisibles (`kid` différent) ; clé
maîtresse trouvée ou non, avec sa source (`env`, `secret`, `file`, `dpapi`) mais jamais sa valeur. Ajoute aussi le
registre : lisible ou non, et les nombres par état. `migrate vault --decrypt` / `--encrypt` : `launcher-env.md` v8.1.0.
Le retour arrière vers la 8.0.0 exige `--decrypt` d'abord (`migration-v8.md`).

