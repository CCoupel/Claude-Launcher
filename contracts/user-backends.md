# Contrat — espace par utilisateur et backends de l'utilisateur, sans agent (v7.1.0)

> **[CHANGED v8.2.0, #408]** Les fichiers `backends.yaml` / `env.yaml` cités ici sont désormais des fichiers **logiques** : écrits en JSON (`backends.json`, `env.json`), lus en JSON, sinon convertis depuis le YAML. Règles : `config-json.md`.

> **[v8.0.0 — PRÉVAUT]** `contracts/v8-regle-unique.md` remplace toute distinction admin / utilisateur de ce contrat :
> une seule pile pour toutes les identités (`github-<id>`, `local-admin`, `local-<utilisateur>`), l'admin = identité +
> capacités, `_admin` supprimé. Sections touchées : §1 (H1 et « Espace de l'admin » retirés), §2 (état par identité,
> `users/<identité>/` pour tous), §3 (backend de la plateforme, `pvc:`), §4 bis (compagnon pour toutes les identités,
> repli « moteur ancien » **supprimé**, adaptateur LOCAL), §5 / §5 bis (constructeur unique, `/space`, uid 2000),
> §6 bis (`trust.json` scellé pour tous), §9 et §11 (instance et méthodes communes).

> Issues : #255 (réécrite : espace par utilisateur), #257 (réécrite : backends k8s et docker/podman de l'utilisateur),
> #259 (réécrite : backend injoignable), #275 (configuration par utilisateur), parapluie #249. #256 et #258 : fermées
> sans objet. Décisions utilisateur au GATE 2 (2026-11-26) :
> - **modèle sans agent** : rien n'est installé chez l'utilisateur. Le launcher découvre les projets qui existent sur les
>   backends, les démarre si besoin, et y accède comme aujourd'hui (exec, terminaux).
> - Le launcher **fournit une interface, ni stockage ni calcul** (P15).
> - Backends en mode serveur : **k8s, docker, podman** ; **ssh refusé pour tous** (P13).
>
> - **Les données projet restent chez l'utilisateur** (P18, principe) : le launcher ne garde par utilisateur que ses
>   backends, ses identifiants, ses réglages et une **trace** minimale des projets vus (§2) ; projets découverts sur le
>   backend, métadonnées lues dans le projet ou sur l'objet du backend.
> - Pas d'arrêt automatique (P17) ; relance seulement sur Ouvrir ou F5 (P20) ; compte k8s trop puissant = avertissement
>   (P19) ; approbation `env.yaml` dans le volume, scellée par le launcher (P21) ; chown du stockage par le bootstrap
>   root (P30). Aucun point ouvert. **Mode poste inchangé** (hub tmux Linux, exe Windows, fenêtre native : ssh compris).

## 1. Vocabulaire et règles

| Terme | Sens |
|---|---|
| **Mode serveur** | Le launcher de cluster (`desktop --web`, `CL_IN_CLUSTER=1`, `CL_WEB_ACCESS=proxy`). Les règles de ce contrat ne s'appliquent qu'à lui. |
| **Espace d'un utilisateur** | Ce que le launcher garde pour lui **dans son propre état** : ses backends, son coffre, ses réglages, la trace des projets vus (§2). **Aucune donnée projet** (ni fichier, ni métadonnée git) ; la liste des projets vient de ses backends (§5). |
| **Backend de l'utilisateur** | Un k8s (kubeconfig) ou un docker/podman (`tcp://`, TLS activable) **déclaré par l'utilisateur**, joint par le launcher en connexion **entrante** vers l'API du backend, avec les accès fournis par l'utilisateur. |
| **Stockage d'un backend** | Le PVC (k8s) ou le volume (docker/podman) **nommé par l'utilisateur** dans la déclaration du backend (§4). Le launcher ne crée ni ne nomme aucun stockage. |
| **Conteneur du projet** | Le pod/conteneur qui monte le dossier du projet ; **seul** processus qui lit ou exécute le contenu de l'utilisateur. |
| **Espace de l'admin** | **[REMOVED v8.0.0]** — l'admin est une identité comme les autres (`v8-regle-unique.md` §1). v7 : la racine actuelle (MooseFS) et ses backends existants, inchangés (H1). |

- **Règle n°1 (F2) maintenue pour les tiers** : le processus du launcher ne lit **jamais** le stockage d'un utilisateur
  autre que l'admin et n'y exécute rien (`git status`, `.git/config`, hooks). Tout passe par le conteneur du projet, **sur
  le backend de l'utilisateur**.
- **Règle n°2 (P15)** : la plateforme ne fournit ni stockage ni calcul. Un utilisateur qui veut utiliser le k8s de la
  plateforme le déclare comme n'importe quel backend, avec ses propres accès (namespace, ServiceAccount, PVC).
- **Règle n°3** : aucun contenu d'utilisateur tiers n'est écrit sur la racine de l'admin (seul l'état du launcher, §2).

## 2. État par utilisateur (pas de base de données)

```
<racine>/.config/claude-launcher-ng2/users/<uid>/     (0700 ; <uid> = "github-<id numérique>" — P2)
├── backends.yaml      backends de l'utilisateur (k8s, docker, podman), images et défauts — §3
├── vault/             identifiants des backends (vault/<backend>/), PAT GitHub (vault/_github/token, §8), clé d'approbation (§6 bis) : jetons et clé d'approbation **chiffrés** (`CLV1`, §7), identifiants des backends (kubeconfig, TLS) en clair 0600 (P6)
├── config.json        réglages **globaux** de l'utilisateur : affichage, choix du jeton GitHub (§8), section `conf` (§7 bis)
├── env.yaml           ajouts communs aux conteneurs de l'utilisateur (onglet Conteneurs, §7 bis)
└── traces.json        trace des projets vus (§5) — seul résidu lié aux projets
```

- **Règle de rangement** (décision utilisateur, GATE 2) : ce qui concerne **un projet** vit dans le stockage du projet ou
  sur son objet, **sur le backend** (état §6, approbation `env.yaml` scellée §6 bis) ; ce qui concerne **l'utilisateur
  globalement** vit dans le launcher (backends, identifiants, réglages). Seule exception : la trace ci-dessous.
- **Trace** (`traces.json`), une entrée par projet vu à la dernière découverte réussie :
  `{backend, kind (k8s|docker|podman), object (nom du StatefulSet ou du conteneur), project (cl.project),
  category (cl.category), first_seen, last_seen}`. **Rien d'autre** : ni branche, ni état git, ni chemin de fichier, ni
  dépôt. Rôle : afficher en erreur un projet dont l'objet ou le backend a disparu (§5). Durée : jusqu'à « Purger », ou
  jusqu'au retrait du backend par son propriétaire (traces purgées avec lui, après confirmation listant les projets).
  Pas d'expiration automatique.
- Écriture atomique + verrou (`core/lockfile.go`) ; aucune lecture croisée entre `<uid>`.
- **Admin** : son `<uid>` désigne l'espace actuel (`backends.yaml`, `projects.json`, coffre de la racine), sans migration ni
  changement de comportement. Compte local `admin@local` = l'admin.
- **Utilisateur sans backend** : espace vide → interface « Ajoute ton premier backend » (M1).
- Identifiant numérique : résolu depuis le login (`X-Forwarded-User`) par `GET https://api.github.com/users/<login>`,
  mis en cache (`users/index.json` : login → id, date ; nouvelle résolution après 24 h). Un login dont l'id change est
  refusé (`401` + audit) jusqu'à action de l'admin (`ForgetUserLogin`). API GitHub injoignable : dernier id connu ;
  sans id connu → `503`.

> **[CHANGED v8.3.0 #445] Règle k8s et refus en bloc.** Un backend `k8s` **propre** exige `namespace` **et** `pvc`, pour toute
> identité (admin comprise : même règle à l'enregistrement et à la lecture). À l'enregistrement : refus nommé du document.
> À la lecture d'un fichier déjà posé : **le fichier entier des backends propres est refusé** (aucun backend propre chargé,
> le fichier n'est jamais corrigé en silence) ; ceux de la **plateforme** restent chargés. Message, une fois par cause :
> `backend « <nom> » : <namespace|pvc> obligatoire (backend k8s) — backends propres désactivés jusqu'à correction`
> (pour `pvc`, **si le backend déclare `volumes`**, le message ajoute « `volumes` ne remplace pas pvc » : la liste `volumes` d'un backend k8s ne tient **jamais** lieu de `pvc`, un backend k8s propre
> avec `namespace` et `volumes` mais sans `pvc` est refusé en bloc.)
> (le même message pour toute autre invalidité d'un backend propre : nom du backend et du champ). Audit
> `backend.file.refused` (`backend`, `field`), une seule fois par cause ; aucun compagnon n'est tenté sur un fichier refusé.
> Le fichier est lu **une seule fois** par chargement (backends et niveau U `defaults` du même contenu).

## 3. Backends en mode serveur **[NEW / CHANGED]** (#257, P12, P13)

| Type | Connexion (entrante, depuis le pod launcher) | Identifiants (coffre) | Refus |
|---|---|---|---|
| `k8s` | API du cluster (URL du kubeconfig), `namespace` obligatoire | kubeconfig à jeton (ServiceAccount) ou certificat client | `exec:` / `auth-provider:` dans le kubeconfig (commande exécutée dans le launcher) ; namespace absent |
| `docker` | `host: tcp://hôte:port` | si `tls.enabled` : `ca.pem` (si `tls.verify`), `cert.pem`, `key.pem` | `unix://` et moteur local pour un utilisateur (calcul sur la plateforme, règle n°2) ; `ssh://` |
| `podman` | `host: tcp://hôte:port` (API compatible docker ; TLS via un proxy, podman n'en ayant pas) | idem docker | idem docker |
| `ssh` ; tout `host`/`engine_host` en `ssh://` ; pools d'hôtes ssh | — | — | **refusés pour tous en mode serveur** (P13) |
| `host` | — | — | refusé en mode serveur (déjà le cas derrière le proxy, v7.0.0) |

### Validation du `backends.yaml` d'un utilisateur : liste blanche, échec fermé (#255, revue LOT-2)

Tout ce qui n'est pas listé ici est **refusé** (« réservé à l'administrateur » ou « non autorisé en mode serveur ») ;
rien n'est écrit. YAML illisible, ancres / alias / fusion `<<`, clés en double (casse comprise) → refus.

| Niveau | Autorisé | Refusé (exemples, liste non limitative) |
|---|---|---|
| Rubriques | `backends:`, `pools:` (**[NEW #285]**, ci-dessous), `images:` (≤ 20) et `defaults: {backend, image}` (#275, LOT-3.2 ; **la liste blanche d'images d'un utilisateur est SA liste `images:`** ∪ l'image par défaut de la plateforme : seule elle est admise à la création et dans `env.yaml`) | `pools` (avant #285), `hubs`, `defaults`, `images` (avant LOT-3.2), `desktop_web`, `browser_server`, `browser_paths`, `browser_device`, toute autre |
| Tout backend | `type` (obligatoire) ∈ {`k8s`, `docker`, `podman`} | `type: host`, `type: ssh`, type absent ou autre |
| `docker` / `podman` | `host` **obligatoire**, de la forme `tcp://hôte:port` (`https://` **non admis** : docker et podman utilisent `tcp://` avec TLS) ; `volume` (LOT-3.2) ; `tls: {enabled, verify}` (LOT-3.1) ; `container:` = options **par défaut** des conteneurs de projet (LOT-3.2, §5 bis) ; `run_as: {uid, gid}` (non nuls, D3) ; `paused` (**[NEW #259]** booléen, §10) ; `pool` (**[NEW #285]** : nom d'un pool de **son** `pools:`, `host` est alors un modèle `tcp://{}:port`) | `host` absent ou vide (moteur local du launcher), `unix://`, `npipe://`, `fd://`, `ssh://`, chemin de socket ; `hosts` (passer par `pool`), `engine`, `engine_host`, `shared`, `volumes`, `context`, `kubeconfig`, `pod`, `spread` |
| `k8s` | `run_as: {uid, gid}` (non nuls, D3) ; `paused` (**[NEW #259]**, §10) ; `namespace` (obligatoire, nom DNS-1123) ; `pvc` (**obligatoire** **[CHANGED v8.3.0 #445]**, nom DNS-1123 ; **toute** identité, admin comprise) ; `kubeconfig: true` (**obligatoire** dès LOT-3.1, posé par l'envoi du kubeconfig collé ; jamais un chemin) ; `spread` ; `pod:` = options **par défaut** des pods de projet (§5 bis : `resources`, `nodeSelector`, `affinity`, `tolerations`) | `host`, `hosts`, `pool`, `context`, `volumes`, `kubeconfig` autre que `true`, toute autre clé de `pod` (dont les clés R1 de `auth.md` §4) |

- Le champ refusé est nommé dans le message (« `pool` : non autorisé pour un utilisateur »), sans recopier de valeur.
- Le `backends.yaml` de l'admin n'est pas concerné (règle R1 de `auth.md` §4, inchangée).

### Pools de machines de l'utilisateur **[NEW #285, LOT-3.3 cycle 3]**

- **Même modèle que l'admin** (#64, v5.3).
  - Forme : `pools: {<nom>: {hosts: [m1, m2], drain: [m2]}}`.
  - Un backend `docker` / `podman` qui cite `pool: <nom>` devient un groupe de serveurs : l'adresse de chaque machine est le
    modèle `host`, où `{}` est remplacé par la machine.
  - Les backends d'un même pool partagent la charge de chaque machine (`Mates`).
  - Les règles de forme de l'admin s'appliquent (`checkPools`, `usePool`) :
    - pool non vide, sans doublon ;
    - `drain` ⊂ `hosts` ;
    - `pool` ou `hosts`, jamais les deux ;
    - `host` avec `{}` obligatoire ;
    - pool inconnu → refus nommé.
- **Propres à l'utilisateur** :
  - nom de pool en DNS-1123 ;
  - **chaque adresse obtenue** (modèle + machine) passe le bornage des hôtes (§3, S1–S9, `users.allowPrivateNetworks`), à
    l'enregistrement **et** avant chaque appel, avec le message uniforme « adresse non autorisée pour un utilisateur » ;
  - ssh, `type: ssh` et pools cités par un backend k8s sont refusés (P13) ;
  - les identifiants (TLS) et le `volume` du backend valent pour **toutes** les machines du pool : mêmes certificats, et
    un volume du même nom à créer sur chaque machine.
- **Volume partagé exigé** **[BREAKING v7.2.0, #363 — décisions P2/P3 du 2026-12-07]** : le volume d'un backend sur
  un pool doit montrer **le même contenu** sur toutes les machines (NFS, MooseFS monté puis volume `local` en
  `o=bind`…). Un projet peut être placé sur n'importe quelle machine (§5 « Projet d'un utilisateur sur un pool »), et un
  seul compagnon de fichiers (§4 bis) sert tout le pool.
  - **Vérification par repère**, sans démarrer de projet :
    1. sur la 1re machine joignable hors drain, un conteneur éphémère (`--rm`, `--network none`, image générique, uid du
       backend) écrit `PROJETS/.cl-companion/id` (jeton aléatoire de 128 bits) ;
    2. sur chaque autre machine, un conteneur éphémère **en lecture seule** relit ce fichier ;
    3. même jeton partout → partagé.
  - **Où** : enregistrement (`configSave`, `userBackendAdd`) d'un backend de pool et toute modification de son pool
    (machine ajoutée) ; étape « volume partagé entre les machines » de `backendTest` (1 jeton du plafond par machine,
    comme les autres étapes) ; réconciliation au démarrage du launcher.
  - **Refus à l'enregistrement**, rien n'est écrit : « pool « `<p>` » : le volume « `<v>` » n'est pas partagé entre
    les machines (`<m2>` ne voit pas le repère écrit sur `<m1>`) : utilise un volume partagé (NFS, MooseFS…) visible à
    l'identique sur chaque machine ».
  - **Pool déjà enregistré non conforme** : backend **`refused`** (§10, raison `shared`), dès le premier constat ;
    voir §10 pour l'effet sur ses projets. Levée au premier test qui voit le repère partout.
  - **Machine injoignable** : l'état est « injoignable », **jamais** « non partagé » (pas de faux refus). **Pool d'une
    seule machine** : conforme d'office.
  - Le repère est le **seul** fichier écrit par le launcher hors `PROJETS/<cat>/<proj>/` (§12).
- **Plafonds des pools** **[CHANGED — décision utilisateur après l'audit sécurité du cycle 3, M1 ; remplace « pas de
  plafond propre » (Q2)]** :
  - **10 machines par pool** au plus. Au-delà → refus nommé « pool « `<p>` » : N machines, la limite est de M par
    pool ».
  - **5 pools par utilisateur** au plus. Au-delà → refus nommé « trop de pools : N déclarés, la limite est de M par
    utilisateur ».
  - **Trois niveaux de vérification** :
    1. **enregistrement** (`configSave`) : refus nommé, rien n'est écrit ;
    2. **liste blanche** du `backends.yaml` de l'utilisateur (validation et `configValidate`) : même refus ;
    3. **usage** : `Space.LoadBackends` refuse le fichier **entier**, en échec fermé (m5), par exemple pour un fichier
       modifié hors du launcher ou des plafonds abaissés par l'admin.
  - **paramétrables globalement par l'admin** : valeurs Helm `users.maxPoolHosts` et `users.maxPools` (`helm-values.md`),
    transmises par `CL_USERS_MAX_POOL_HOSTS` (1–100) et `CL_USERS_MAX_POOLS` (1–50), deux variables réservées. Il n'y a
    pas encore de clé par utilisateur.
  - plus tard, **par utilisateur** via son profil (issue #246 « Limites », v7.2.0). Hors v7.1.0.
- **Concurrence bornée** : un backend sur un pool de N machines coûte jusqu'à N appels par sondage et par découverte.
  Les valeurs ci-dessous sont des **constantes du code, non réglables**. Elles protègent le **pod du launcher**, partagé
  par tous (processus, descripteurs, mémoire, résolveur DNS), et non le quota d'un utilisateur. Les rendre réglables
  permettrait de relever la charge commune sans en mesurer l'effet. Seuls les plafonds de **déclaration** (pools,
  machines) sont des choix de plateforme, donc réglables.
  - **Plafond d'exec de l'utilisateur** : `AcquireExec`, 40 en vol, tous ses backends confondus.
  - **Sémaphores de pool** : au plus **6 processus docker de pool par utilisateur** et **48 au total** (tous les
    utilisateurs). Le reste attend son tour, sans dépasser le délai du sondage.
  - Un appel en vol au plus par machine ; attente croissante (10 s → 5 min) d'une machine injoignable (E3).
  - **Résolution DNS** des machines, à l'enregistrement : 8 noms au plus en parallèle, dans un budget de 5 s. Un nom
    non résolu dans le délai est refusé (échec fermé).
- `backendTest` d'un backend sur un pool : chaque machine est testée (joignable, TLS, volume), avec un diagnostic **par
  machine**. Les machines sont testées **3 à la fois**.
  - **Un jeton du plafond `users.backendTestsPerMinute` par machine testée** : un pool de 10 machines consomme 10 jetons.
  - S'il reste moins de jetons que de machines → `429` nommé « test du pool : N machines, M tests disponibles cette
    minute ». Aucune machine n'est testée partiellement.
- Page **Pools** de l'utilisateur : même composant que l'admin (maquette M1 A, #285), avec les colonnes Machines, Drain,
  Charge commune et « Utilisé par ». Renommer un pool renomme le `pool` des backends qui le citent, comme chez l'admin.

### Enregistrement : conflit de version

- L'éditeur envoie le `mtime` du fichier lu à l'ouverture. Sous verrou, le launcher refuse l'écriture si le fichier a
  changé depuis (`mtime` différent), **ou si le `mtime` est absent alors que le fichier existe**. Message : « Le fichier
  a changé depuis l'ouverture de l'éditeur : rouvre l'éditeur pour repartir de la dernière version. »
- Fichier absent et `mtime` absent : création. Écriture atomique `0600`, copie `.bak` de la version précédente.

### TLS docker/podman (P12)

```yaml
backends:
  nas:
    type: docker
    host: tcp://nas.lan:2376
    volume: projets-alice          # §4
    tls:
      enabled: true                # false : connexion en clair
      verify: true                 # false : certificat du serveur non vérifié (LAN, certificat auto-signé)
```

- Mise en place côté hôte : procédure officielle <https://docs.docker.com/engine/security/protect-access/> (TLS,
  `dockerd --tlsverify`), à reprendre dans `ng2/docs/backends-utilisateur.md`.
- **Avertissement affiché à l'enregistrement, et en permanence sur la carte du backend** quand TLS est désactivé ou non
  vérifié : « Accès docker sans TLS vérifié : quiconque atteint ce port est root sur l'hôte. À réserver à un réseau de
  confiance. » Le même texte vaut, sous une forme courte, pour tout accès docker distant : « un accès docker donne
  l'équivalent de root sur l'hôte ».
- Le backend `srv1-docker` existant de l'admin (`tcp://192.168.1.211:2375`, sans TLS) reste accepté, avec l'avertissement.

### Saisie des identifiants : par collage, jamais par fichier (éditeur de backends actuel)

- L'éditeur de backends actuel (Réglages › Backends, `settings.js`) est conservé. Pour un utilisateur en mode serveur :
  type limité à docker / podman / k8s ; champ `volume` (docker/podman) ou `pvc` (k8s) ; le bouton « Fichier » de
  l'encadré kubeconfig est **retiré** (collage seulement) ; nouvel encadré **TLS** pour docker/podman.
- **Encadré TLS** : `tls.enabled`, `tls.verify` ; **CA du serveur à coller** (`ca.pem`, exigée si `tls.verify`),
  certificat client (`cert.pem`) et clé client (`key.pem`) collés. Envoi par `backendSecretSet` (`ca`, `cert`, `key`),
  comme le kubeconfig et les clés ssh aujourd'hui.
- Aucun chemin local lu par le launcher pour un utilisateur : `kubeconfig.path`, `DOCKER_CERT_PATH`, `context` docker
  (fichier local du poste) refusés.
- Contrôles à la réception (refus avec message, rien n'est écrit) : taille ≤ 64 Kio par champ ; kubeconfig = YAML valide,
  formes `*-data` seulement, sans `exec` / `auth-provider` ; `ca` et `cert` = exactement un bloc `CERTIFICATE` valide
  (dates affichées, `ca` avec `CA:TRUE` ou auto-signé) ; `key` = un bloc de clé privée **non chiffrée**
  (`PRIVATE KEY`, `RSA PRIVATE KEY`, `EC PRIVATE KEY`), qui correspond au certificat client.
- Après l'envoi : champ vidé, contenu **jamais réaffiché** ; état affiché = « enregistré · empreinte SHA256 · sujet ·
  expiration » (clé : « enregistrée », sans détail). Remplacer / Supprimer comme l'encadré ssh actuel.

### Création d'un backend d'utilisateur : une seule action atomique **[NEW]** (GATE LOT-3.1 refusé, B9/B12/B13)

Un backend d'utilisateur se crée **avec ses identifiants, dans le même envoi**. Il n'y a plus de « crée d'abord, dépose
ensuite » : un backend k8s sans kubeconfig est refusé (S15), et il est impossible d'y joindre un kubeconfig avant qu'il
existe.

**Interface** : « + Ajouter » ouvre un brouillon de fiche (non enregistré) qui contient, selon le type :
- k8s : la zone de **kubeconfig collé** ;
- docker/podman : l'**encadré TLS** (activer, vérifier, CA, certificat, clé).

« Enregistrer » envoie **une** requête `userBackendAdd`.

**Requête** `userBackendAdd` :

```json
{ "backend": { "name": "k8s-maison", "type": "k8s", "namespace": "claude-alice", "pvc": "projets-alice",
               "pod": { "resources": {…}, "nodeSelector": {…}, "affinity": {…} } },
  "secrets": { "kubeconfig": "apiVersion: v1\n…" },
  "mtime": "<mtime du backends.yaml lu à l'ouverture de l'éditeur, ou vide si absent>" }
```

docker/podman : `"backend": {"name", "type", "host": "tcp://…", "volume", "tls": {"enabled", "verify"}}` et
`"secrets": {"tls": {"ca", "cert", "key"}}`. Les champs `kubeconfig: true` et la présence des fichiers TLS sont posés
par le serveur, jamais par le client.

**Validation complète avant toute écriture** (rien n'est écrit si une règle échoue) :
1. liste blanche de la déclaration (§3), nom DNS-1123, nom pas déjà pris (`conflict`) ;
2. bornage de l'hôte (`host`, et `server:` de tous les clusters du kubeconfig), DNS compris ;
3. secrets obligatoires selon le type :
   - k8s → `secrets.kubeconfig` **obligatoire** ;
   - docker/podman avec `tls.enabled` → `cert` et `key` obligatoires, plus `ca` si `tls.verify` ;
4. contrôles des secrets : kubeconfig durci, PEM, tailles (§3) ;
5. limites : 11ᵉ backend (`users.maxBackends`), débit des dépôts (60/min), conflit de version (`mtime`).

**Écriture tout ou rien** (sous le verrou de l'espace) :
1. le dossier `users/<uid>/vault/<nom>/` est écrit (fichiers `0600`, dossier `0700`). Un coffre **non déclaré**
   (orphelin : déclaration retirée par l'éditeur YAML, arrêt entre les deux étapes) est **repris** : supprimé puis
   recréé. Un nom **déclaré** dont le coffre existe déjà est refusé (`conflict`). Un lien symbolique au nom du coffre
   n'est jamais suivi (refus) ;
2. puis `backends.yaml` (écriture atomique, contrôle `mtime`, `.bak`) ;
3. si l'étape 2 échoue, le dossier du coffre créé à l'étape 1 est supprimé. Aucun backend sans ses secrets, aucun secret
   sans son backend. Tout se fait sous le verrou de `backends.yaml`.

**Retrait** (`userBackendRemove`, sous le même verrou) : la déclaration et le coffre sont supprimés ensemble.
- Nom non déclaré mais coffre présent : le coffre orphelin est purgé.
- Ni déclaration ni coffre : « backend inconnu ».
- Échec de la suppression du coffre : erreur claire, « le backend est retiré mais son coffre n'a pas pu être supprimé :
  réessaie » (un nouvel appel purge le coffre orphelin).
- Un lien symbolique au nom du coffre n'est jamais suivi.

Aucun test n'est lancé automatiquement : « Tester » reste une action séparée (plafond de 6 par minute).

**Réponses** :

| Cas | Réponse |
|---|---|
| Succès | `{ "ok": true, "backend": {"name", "type"}, "warnings": ["…"] }` (avertissements : compte trop puissant, TLS non vérifié, root sur l'hôte, certificat proche de l'expiration) |
| Refus de validation | `{ "ok": false, "field": "<champ>", "code": "<code>", "msg": "<raison en clair>" }` |
| Débit dépassé | HTTP `429`, même forme, `code: "rate"` |
| Règle R1 (admin) | forme R1 inchangée (`auth.md` §4) |

- `field` désigne l'élément du formulaire à corriger : `name`, `type`, `host`, `namespace`, `pvc`, `volume`, `pod`,
  `kubeconfig`, `tls.ca`, `tls.cert`, `tls.key`, ou absent pour une erreur globale (`limit`, `conflict`).
- Codes : `required`, `invalid`, `forbidden_address`, `forbidden_field`, `too_large`, `conflict`, `limit`, `rate`.
- Messages, exemples (jamais de contenu de secret ni d'IP résolue) :
  - « kubeconfig obligatoire pour un backend k8s » ;
  - « adresse non autorisée pour un utilisateur » ;
  - « kubeconfig refusé : commande exec interdite » ;
  - « clé privée chiffrée : colle la clé déchiffrée » ;
  - « nombre maximal de backends atteint (10) » ;
  - « un backend porte déjà ce nom » ;
  - « le fichier a changé depuis l'ouverture de l'éditeur : rouvre l'éditeur ».

**Comportement de l'éditeur** :
- Après un refus, la fiche reste ouverte et **modifiable**. Le brouillon est conservé, y compris le contenu collé, gardé
  en mémoire de la page seulement (jamais stocké ni journalisé). Le champ nommé par `field` est mis en évidence avec le
  message : on corrige et on réenvoie, sans passer par le YAML.
- **Jamais de bouton grisé muet** : un bouton désactivé affiche à côté la raison (« colle le kubeconfig pour enregistrer
  un backend k8s »).
- **Modification d'un backend existant** : les champs non secrets passent par `configApply` / `configSave` (comme en
  LOT-2). Le remplacement ou la suppression d'un secret reste possible séparément (`backendSecretSet` /
  `backendSecretDelete`, `auth.md` §4). Passer un backend existant en `type: k8s` sans kubeconfig déjà présent est
  refusé (`field: "kubeconfig"`, `code: "required"`).
- `configApply` / `configSave` qui **ajoutent** un backend k8s, ou docker/podman avec TLS, sans ses secrets sont refusés
  avec le même message, et renvoient vers « + Ajouter ».

### Droits vérifiés à l'enregistrement (`backendTest` étendu)

- k8s : `SelfSubjectAccessReview` sur les verbes requis dans le namespace : `statefulsets` (create, get, list, patch,
  delete), **`statefulsets/scale` (patch et update, les deux vérifiés)**, `pods` (get, list, watch, delete),
  `pods/exec` (create), **`pods/log` (get, lecture seule)** **[NEW 20261204, décision de l'utilisateur, #328/#348]**,
  `persistentvolumeclaims` (get), `events` (list).
  - **Contrôle** (`backendTest` de l'utilisateur, et contrôle du launcher côté admin) : chaque sous-ressource par
    `kubectl auth can-i <verbe> <ressource> --subresource=<sous-ressource>`, jamais « pods/log » écrit d'un bloc (lu
    comme « le pod nommé log »). Droit manquant nommé : « droit manquant : get pods/log » (admin), « droits
    manquants : … get pods/log … » (utilisateur), avec la Role minimale.
  - **Role minimale suggérée** (`MinimalRole`) : « apiGroups [apps] statefulsets (create get list patch delete) et
    statefulsets/scale (patch update) ; apiGroups [""] pods (get list watch delete), pods/exec (create), pods/log
    (get), persistentvolumeclaims (get), events (list) ». Même liste pour le Role du chart (`helm-values.md`).
  - **Usage de `pods/log`** : le **refus nommé du démarrage sur k8s** (#328, #348 : paquet introuvable, `setup` en
    échec ou dépassé…) est lu par `kubectl logs` (journal courant, puis `--previous` après un redémarrage du
    conteneur), borné et filtré par `ScrubMessage`. **Droit absent** : constatant que le conteneur est sorti puis
    relancé, le launcher **arrête le projet** et dit, en message fixe sans la cause : « démarrage du conteneur refusé :
    voir le journal du conteneur sur ton backend (le droit de lire ses journaux n'est peut-être pas accordé au
    compte) » (dev-backend d2d39c9, F16). Des droits **au-delà** du namespace (`*` sur `*`, ressources de cluster) donnent un **avertissement**
  (P19 tranché), sans refus : « Compte plus puissant que nécessaire. Le coffre est en clair : préfère un ServiceAccount
  limité au namespace » + la Role minimale suggérée. Risque documenté (`backends-utilisateur.md`). `insecure-skip-tls-verify` est accepté avec
  l'avertissement « certificat de l'API non vérifié » (même logique que `tls.verify: false`).
- docker/podman : `version`, `info` ; le volume déclaré doit exister (`volume inspect`), sinon refus.
- **Joignabilité et bornage des hôtes (décision 2026-11-27)** :
  - backend d'un **utilisateur** : **Internet public seulement**, sauf si l'admin pose **`users.allowPrivateNetworks: true`** (global) ou l'**option du compte** `allowPrivate` (`accounts.md` §10 : global OU compte)
    (Helm, défaut `false`, décision P25) : les plages privées `10/8`, `172.16/12`, `192.168/16` et les adresses IPv6 ULA
    `fc00::/7` sont alors admises, ainsi que les noms internes qui y mènent (`*.lan`, `*.local`, `*.internal`, `*.home.arpa`,
    `*.svc`, `*.cluster.local`, noms sans point). **Toujours refusés**, même avec le paramètre : loopback et `localhost*`,
    `0.0.0.0` / `::`, link-local et métadonnées, multicast, `100.64/10`, `192.0.0/24`, `198.18/15`, documentation, `240/4`,
    diffusion. Au démarrage, le launcher journalise « réseaux privés autorisés aux utilisateurs : un utilisateur peut
    viser le LAN de la plateforme ». Usage prévu : la QUALIF. **Booléen seul (D1)** : ni plages de la plateforme
    exclues, ni liste de CIDR. Texte de risque repris tel quel dans `values.yaml`, `NOTES.txt` et la documentation :
    « `users.allowPrivateNetworks: true` autorise **tout utilisateur authentifié** à faire joindre par le pod du launcher
    n'importe quelle adresse privée ou interne (réseau de l'infrastructure, services et API du cluster plateforme, DNS
    interne). Il peut ainsi **cartographier** ce réseau et envoyer des requêtes API docker/Kubernetes à des services
    internes. À réserver à un environnement de test ; **jamais en production partagée**. » Une NetworkPolicy de sortie du
    pod launcher reste recommandée ;
  - un **admin** n'a aucune contrainte : LAN permis, `backends.yaml` inchangé.
  - Pour un utilisateur, refus (échec fermé, message unique « adresse non autorisée pour un utilisateur ») de :
    - loopback, `0.0.0.0`, link-local et métadonnées (`169.254/16`, `fe80::/10`, `100.100.100.200`, `fd00:ec2::254`) ;
    - plages privées et réservées (`10/8`, `172.16/12`, `192.168/16`, `100.64/10`, `fc00::/7`, `192.0.0/24`, `198.18/15`, documentation, multicast, `240/4`, diffusion) ;
    - noms internes (sans point, `*.local`, `*.lan`, `*.internal`, `*.home.arpa`, `*.svc`, `*.cluster.local`, `localhost*`, `kubernetes.default`).
  - Hôte analysé strictement (`url.Parse` / `net/netip`) : formes numériques non canoniques, zone IPv6, userinfo, chemin, requête refusés ; IPv4-mappée, NAT64 et 6to4 déballées puis contrôlées ; port obligatoire 1–65535.
  - Appliqué au `host` docker/podman **et** au `server:` (en `https://`) de tous les clusters du kubeconfig.
  Pour le `server:` d'un kubeconfig, le **port est facultatif** (`https://hôte` ⇒ 443, comme kubectl ; décision de l'utilisateur, GATE
  LOT-3.2) : mêmes contrôles réseau avec le port effectif ; le `server:` stocké n'est jamais réécrit. Message de forme :
  « forme attendue du server: https://hôte[:port] » ; IP privée : « réseau privé non autorisé par l'administrateur
  (users.allowPrivateNetworks ou option du compte) » ; IP réservée : « adresse réservée … toujours refusée » ; nom refusé : texte sans distinction.
  - **Contrôle à l'enregistrement et avant chaque appel** : résolution DNS par le launcher, cache 30 s, une seule IP interdite parmi celles rendues suffit à refuser. **Résolution en erreur** (NXDOMAIN, délai, serveur injoignable) → même refus uniforme, **jamais mis en cache** (échec fermé).
  - Risque résiduel accepté : le CLI résout à nouveau (fenêtre de rebinding de quelques ms).
  - Un backend derrière un NAT sans redirection de port ni tunnel reste impossible (« injoignable depuis la plateforme »).
- **Backend k8s d'un utilisateur** : `kubeconfig: true` (kubeconfig collé dans son coffre) **obligatoire**. Sans lui, refus à la déclaration et à l'exécution : jamais le ServiceAccount du launcher, jamais `~/.kube/config`. Coffre : `users/<uid>/vault/<backend>/` uniquement.
- **Appels d'un utilisateur** : environnement nettoyé (`HTTP(S)_PROXY`, `ALL_PROXY`, `NO_PROXY`, `DOCKER_*`, `CONTAINER_HOST`, `KUBECONFIG` retirés ; `DOCKER_CONFIG` pointé vers un dossier vide privé, pour que la configuration docker du launcher ne s'applique jamais) ; certificats TLS passés à `docker` par les **chemins du coffre** (`--tlscacert`, `--tlscert`, `--tlskey` → `users/<uid>/vault/<backend>/…`), sans copie : seuls des chemins figurent dans `argv`, fichiers `0600` et dossiers `0700` vérifiés à l'usage (`Lstat`, pas de lien symbolique) ; erreurs filtrées (joignable / non joignable, sans corps de réponse ni secret) ; `proxy-url` refusé ; kubeconfig ≤ 64 Kio, sans alias ni ancre.
- **Limites (D5)** :
  - `users.maxBackends` backends par utilisateur (Helm, défaut 10) ;
  - `users.maxProjects` projets par utilisateur, tous backends confondus (Helm, défaut 30 ; objets `cl.user` existants comptés à la création) ; au-delà, refus nommé « nombre maximal de projets atteint (30) » (P26) ;
  - **aucun plafond de CPU ni de mémoire** imposé par le launcher : l'utilisateur est responsable de sa consommation sur ses backends (P26, risque accepté) ;
  - `backendTest` : `users.backendTestsPerMinute` par utilisateur (défaut 6) et un seul test à la fois (`429` au-delà) ;
  - `backendSecretSet`, `backendSecretDelete`, `userBackendAdd` et `userBackendRemove` : plafond commun de 10 × `users.backendTestsPerMinute` par minute et par utilisateur (60 par défaut), `429` au-delà ;
  - `configOpen`, `configModel`, `configValidate`, `configSave`, `configApply` (espace d'un utilisateur) : 60 par minute, `429` avec `code: "rate"` ;
  - sondage : un appel en vol par backend, attente croissante (10 s → 5 min) quand il est injoignable ;
  - audit `backend.call` de chaque appel sortant (utilisateur, backend, opération, résultat, durée ; sans secret ; agrégé par minute pour le sondage).
- Pools nommés, `hosts` multiples, `spread` : non proposés aux utilisateurs en v7.1.0.

### ssh en mode serveur : refus explicite, jamais silencieux (P13)

- **Chargement** de `backends.yaml` (admin compris) en mode serveur : un backend ssh (liste ci-dessus) est **écarté avec
  un diagnostic visible** sur sa carte et au démarrage : « backend `<nom>` ignoré : ssh est interdit en mode serveur ;
  utilise docker (TLS) ou k8s ». Ses projets apparaissent « backend refusé », sans aucune suppression. Le fichier reste
  lisible : le hub Linux et l'exe Windows, qui partagent la racine, continuent d'utiliser ces backends.
- **Enregistrement / validation** (`configValidate`, `configSave`, `userBackendAdd`) depuis le mode serveur : un backend
  ssh est **refusé** avec le même message.
- **Mode poste** (hub, exe Windows) : ssh **conservé**, sans changement.
- État constaté le 2026-11-26 : **aucun backend ssh** dans les `backends.yaml` de QUALIF ni de PROD (seulement `podman`
  local, `srv1-docker`, `k8s`) : migration nulle. Les backends ssh éventuels du hub restent en mode poste.

## 4. Stockage d'un backend **[NEW]** (P10, P11)

| Backend | Paramètre (nommé par l'utilisateur) | Montage dans le conteneur du projet |
|---|---|---|
| `k8s` | `pvc: <nom>` : PVC **existant** du namespace (RWX, pour que plusieurs projets ouverts le montent), créé par l'utilisateur | `subPath` `PROJETS/<catégorie>/<projet>` + `subPath` `.claude` sur `CLAUDE_CONFIG_DIR` (règle #253) |
| `docker` / `podman` | `volume: <nom>` : volume **existant** de l'hôte, créé par l'utilisateur | volume monté entier sur `/space` ; travail dans `/space/PROJETS/<catégorie>/<projet>` ; `CLAUDE_CONFIG_DIR=/space/.claude` |

- Le launcher ne crée ni ne supprime aucun PVC ni volume (règle n°2). Un PVC ou volume absent donne un refus à
  l'enregistrement et un diagnostic à l'usage.
- `.claude` = un par backend : la connexion claude.ai se fait **une fois par backend** (`claude /login` dans un terminal
  du premier projet), puis sert à tous les projets de ce backend.
  **[CHANGED LOT-4, #286]** Ce `/login` n'est plus nécessaire quand le jeton de l'utilisateur est fourni à la session
  (§8 « Connexion de claude dans la session »). Sans jeton, il reste possible.
- Le backend `k8s` de l'admin garde sa déclaration actuelle (`volumes:`), sans changement.

### Consommation claude de l'utilisateur et jeton `setup-token` **[CHANGED #286, LOT-4 — remplace « par backend » (LOT-3.3)]**

- **Décision utilisateur (N2)** : « la notion de consommation claude par backend n'a pas de sens ». Il y a **une
  consommation par utilisateur**, lue **par le launcher**.
  - **[CHANGED LOT-5, essai S0 réussi le 2026-12-01]** Elle n'est **plus** lue par `/api/oauth/usage`, qui refuse le
    jeton `setup-token`. Elle est lue dans les **en-têtes de limites** d'une requête minimale (ci-dessous).
  - Pas de `/login`, pas de relevé par backend.
  - Le relevé par backend du LOT-3.3 est **retiré** : script de relevé dans un conteneur, `usage.json` du `.claude` d'un
    backend, test `test -s .credentials.json`, ligne « connexion à faire pour le backend ».
- **Jeton claude de l'utilisateur** (créé par `claude setup-token` sur son poste) : boîte « Claude » de « Mes
  paramètres › Launcher › Consommation », avec le **composant de la boîte GitHub** (§8).
  - Il est collé : 1 à 512 caractères `[A-Za-z0-9_-]`, de la forme **`sk-ant-oat01-…`**.
    - Une **clé API** (`sk-ant-api…`) est refusée nommément : « c'est une clé API, pas un jeton `claude setup-token` ».
    - Un autre préfixe est refusé : « forme inattendue : attendu sk-ant-oat01-… ».
  - **Procédure affichée dans la boîte** : « Sur ton poste : `claude setup-token`, puis colle le jeton (sk-ant-oat01-…).
    Il vaut environ 1 an. **Regénérer un jeton révoque le précédent** : colle alors le nouveau ici. »
  - **Vérification** = une **lecture** (requête minimale, ci-dessous) :
    - `200` **avec** les en-têtes `anthropic-ratelimit-unified-*` → enregistré, et première consommation affichée ;
    - `200` **sans** ces en-têtes → refus « ce jeton authentifie claude mais ne donne pas la consommation » ;
    - `401/403` → refus nommé « jeton claude refusé ou révoqué : recrée-le avec `claude setup-token` », rien n'est
      écrit ;
    - injoignable → refus « non vérifié, rien n'a été enregistré ».
  - Ensuite, il n'est **jamais réaffiché**. État affiché : `{set, sha256 (8+4), since}` (« enregistré · empreinte ·
    collé le … · valable environ 1 an ») ; `claudeTokenDelete` le supprime.
  - Stockage : `vault/_claude/token` et `vault/_claude/meta.json` (date, empreinte), `0600`, pas de lien, lus avec
    `Lstat`. **[CHANGED v8.1.0, #279]** chiffrés au repos (`CLV1`, §7 « Chiffrement au repos des jetons »).
- **Lecture (requête minimale, résultat de l'essai S0)** :
  - **Requête** : `POST https://api.anthropic.com/v1/messages`.
    - En-têtes : `Authorization: Bearer <jeton>`, `anthropic-version: 2023-06-01`, `anthropic-beta: oauth-2025-04-20`.
    - Corps fixe : modèle le moins coûteux (`claude-haiku-4-5`, constante du code ; modèle inconnu → le suivant d'une
      liste fixe), `max_tokens: 1`, message fixe d'un mot, et le `system` exigé pour un jeton OAuth (« You are Claude
      Code, Anthropic's official CLI for Claude. »).
    - Délai de 10 s, aucune redirection.
    - **Le corps de la réponse est ignoré** : seuls les en-têtes sont lus.
    - `count_tokens` ne renvoie aucun en-tête de limite : il n'est pas utilisable.
  - **Coût** : environ 1 jeton généré, plus quelques jetons d'entrée, par lecture (sur le quota de l'utilisateur).
  - **Cadence** :
    - intervalle `USAGE_REFRESH_SEC` du compte, **≥ 300 s pour une lecture par jeton** (utilisateur, ou admin avec un
      jeton collé). C'est la borne de l'utilisateur, §7 bis ;
    - une seule lecture en vol par jeton ;
    - **lecture seulement si le compte est actif** : au moins un client web connecté **et** (un projet ouvert, **ou**
      dernière lecture de plus de 30 min) ;
    - sinon, la dernière valeur reste affichée et datée (`stale`) ;
    - une lecture immédiate à l'enregistrement du jeton et sur « Rafraîchir » (au plus une par minute).
  - **Recul** :
    - `429` → attente `retry-after` (sinon le double de l'intervalle, jusqu'à 1 h) ;
    - `401/403` → plus de lecture jusqu'à un nouveau jeton (état « à renouveler ») ;
    - `5xx`, réseau → nouvel essai à l'intervalle suivant, valeur datée.
  - **Cache** : en mémoire, **par empreinte du jeton**, partagé par les instances du même compte (aucun fichier : §12.10
    inchangé). Le jeton n'est en mémoire que le temps de l'appel.
- **Correspondance des en-têtes** (`anthropic-ratelimit-unified-*`) vers les champs affichés (`usage`, composant de
  l'admin) :

  | En-tête | Champ affiché |
  |---|---|
  | `5h-utilization` (0–1) | ligne « Session (5 h) », pourcentage = valeur × 100 |
  | `5h-reset` (horodatage Unix) | réinitialisation de la ligne Session |
  | `7d-utilization`, `7d-reset` | ligne « Semaine (7 j) » |
  | `5h-status` / `7d-status` | `allowed` → ton normal ; `allowed_warning` → **ton orange** ; `rejected` → **ton rouge** (« limite atteinte jusqu'à <reset> ») |
  | `7d-surpassed-threshold` | seuil franchi, dans l'infobulle (« seuil de 75 % dépassé ») |
  | `representative-claim` | fenêtre qui limite (`five_hour` / `seven_day`), ligne mise en avant |
  | `status`, `overage-status`, `fallback-percentage` | lus, non affichés en v7.1.0 (infobulle au plus) |
  - En-têtes absents ou illisibles → valeur précédente datée et `usageMsg` « consommation non lue (réponse sans
    limites) ».
- **Affichage** : composant `#usage` / `#login` de l'admin, mêmes champs (`usage`, `usageMsg`, `stale`, `login`,
  `loginBad`), consommation **de l'utilisateur**, quel que soit le projet sélectionné.
  - Jeton absent → `usageMsg` « jeton claude absent : colle un jeton (claude setup-token) dans Réglages › Launcher ›
    Consommation ».
  - `401/403` → `login` + `loginBad` « jeton claude refusé ou révoqué (un nouveau jeton révoque l'ancien) : recrée-le
    avec `claude setup-token` » ; la boîte affiche « à renouveler ».
  - `rejected` → alerte rouge « limite claude atteinte jusqu'à <reset> » (utile : donne la date de reprise).
  - **[CHANGED, retour du GATE LOT-5]** `allowed_warning` → **pas d'alerte** : le ton orange de la barre et l'infobulle
    « seuil de 75 % dépassé » suffisent. Le seuil est fixé par le **fournisseur** (statut `allowed_warning`, en-tête
    `surpassed-threshold`), pas par le launcher.
  - 11 mois après `since` → `login` « jeton claude créé il y a 11 mois : à renouveler ».
- **Jamais** : dans `argv`, l'URL, un journal, `audit.jsonl` (audit `user.vault.set {kind: claude}` sans valeur), le
  navigateur.
- **Fourni aux projets (N1)** : voir §8 « Connexion de claude dans la session » ; **jamais au backend** (ni manifeste, ni
  `docker create -e`, ni fichier du volume).
- **Admin : même mécanique que l'utilisateur** **[CHANGED — retour du GATE LOT-4 : « l'admin est un utilisateur comme
  un autre, avec plus de droits » ; remplace le défaut Q6 « admin inchangé »]**.
  - **Même boîte** « Claude » dans Mes paramètres › Launcher › Consommation, et même jeton `setup-token` : vérifié,
    jamais réaffiché, empreinte et date, suppression, plafond des dépôts, alerte à 11 mois.
  - **Jeton par compte admin (PA1, recommandation retenue en attendant la réponse)**, dans le coffre du compte :
    - `<config>/admins/<compte>/vault/_claude/`, où `<compte>` = `github-<id>` pour un login de `auth.admins`, ou
      `local-admin` pour `admin@local` ;
    - même forme de fichiers que `users/<uid>/vault/_claude/`, mêmes règles (`0600`, `Lstat`, chiffrés `CLV1` : #279) ;
    - les autres réglages de l'espace `_admin` restent communs (racine).
  - **Ce que l'admin a en plus** : les identifiants du hub (`.credentials.json` du `.claude` commun, obtenus par
    `/login`).
  - **Règle de source** (consommation **et** injection) :
    1. **jeton collé du compte**, s'il existe ;
    2. sinon les **identifiants du hub**, comme aujourd'hui ;
    3. sinon rien.
    - Pourquoi le jeton d'abord : c'est la règle de l'utilisateur, donc un admin qui colle un jeton obtient exactement le
      comportement d'un utilisateur. Les identifiants du hub restent le repli, ce qui ne casse aucune installation
      existante.
    - L'ordre inverse rendrait le jeton collé inopérant dès qu'un admin a fait `/login` une fois : c'est incompréhensible
      dans l'interface.
  - **Source affichée** : dans la boîte « Claude » (« jeton collé · empreinte · date » ou « identifiants du hub
    (/login) »), et dans l'infobulle de `#usage`.
  - **Livré en v7.1.0 (décision de l'utilisateur au GATE LOT-4 : « issue v7.2.0, boîte admin visible » ; `6877bc6`, `4677356`, `8756ff6`)** :
    l'instantané de l'interface de l'admin est **commun à tous ses clients**.
    - La consommation **affichée** chez l'admin est donc celle des **identifiants du hub**, même quand un jeton est
      collé.
    - Le jeton collé sert dès la v7.1.0 à l'**injection dans les sessions en conteneur** ouvertes par ce compte.
  - **Repli de l'admin conservé** : sans jeton collé, la consommation de l'admin est lue avec les **identifiants du hub**
    par `/api/oauth/usage` (gratuit, borne de 60 s), comme aujourd'hui.
  - **Reporté en v7.2.0, issue #290** (« instantané par client ») : la lecture de la consommation avec le jeton collé
    (**par les en-têtes de limites, même code que l'utilisateur**, borne de 300 s ; consommation par compte connecté,
    recul `429` par jeton), les bandeaux `claude-*` de l'admin et l'injection dans
    les sessions **sur l'hôte** (sans conteneur).
  - **Injection** : `CLAUDE_CODE_OAUTH_TOKEN` (jeton collé seulement) dans l'environnement de la session tmux des
    sessions de projet **en conteneur** ouvertes par ce compte (v7.1.0). Sessions sur l'hôte : v7.2.0 (#290).
    - Elle passe par l'entrée standard d'une commande tmux, **jamais dans `argv` ni dans le `settings.json`** du
      `.claude` commun (à la différence du `GH_TOKEN` de l'admin aujourd'hui, écrit dans ce `settings.json` par `core/settingsenv.go:37` : écart connu, hors #286).
    - Avec les identifiants du hub, rien n'est injecté : claude les lit lui-même dans le `.claude` commun.
    - **Ouvreur** **[CHANGED, audit sécurité]** :
      - il n'est enregistré qu'à la **création réelle** de la session (pas à un rattachement), et effacé à la
        fermeture de l'onglet ;
      - jamais pour un non-admin quand `users.enabled=false` (espace commun : aucun jeton de compte n'est injecté).
    - **Propagation** (pose ou retrait du jeton après `claudeTokenSet` / `claudeTokenDelete`) : elle ne vise que les
      sessions **créées par ce compte**. Une session existante reçoit le jeton courant (`set-environment`) ou le perd
      (`set-environment -r`).
    - **Échec d'injection** → avertissement nommé, ouverture poursuivie sans jeton.
    - Un autre admin qui s'attache à une session ouverte par un admin A utilise le jeton de A (espace partagé). C'est
      documenté.
  - **Bandeaux** `claude-*` : chez l'admin en v7.2.0 (#290). En v7.1.0, la boîte « Claude » affiche `usageNote` (source
    réelle de la consommation affichée).
  - **Hook et hint** : inchangés chez l'admin. Le hook est déjà posé par `SyncBrowserHook(ClaudeDir())`, et `/files/_admin/…`
    est commun aux admins.

## 4 bis. Compagnon de fichiers **[NEW v7.2.0, #363]**

Le **compagnon** est un conteneur permanent, sans session, **un par utilisateur × backend**. C'est **le seul chemin**
par lequel le launcher lit et écrit les fichiers des projets de ce backend (`env.yaml`, `trust.json`, `state.json`,
`init-proposed`, `.git/info/exclude`, migration de `env.yaml`), vérifie git et supprime un dossier, **projet ouvert ou
fermé** (P5). Il remplace l'état transitoire « fichiers » (§5 bis, **[REMOVED v7.2.0]**) : un réglage, un affichage ou
une suppression ne démarre plus jamais le conteneur d'un projet. Décision et argumentaire : `docs/adr/0002-conteneur-compagnon.md`.

### Objet

| Point | Règle |
|---|---|
| Granularité | 1 par utilisateur × backend. Pool docker/podman : **1 pour le pool**, sur une machine du pool (volume partagé exigé, §3 « Pools »). |
| Nom | **[CHANGED #371 cycle 2]** `cl-<h8>--files-<backend>` (lisible : utilisateur et backend). Le **double tiret** après `h8` est impossible pour un projet (`cl-<h8>-<cat>-<proj>`, catégorie non vide ne commençant pas par « - ») : aucune collision, quel que soit le projet. `<backend>` : le nom du backend s'il est déjà un label DNS de 24 caractères au plus, sinon son slug (17 car.) + `-` + 6 hex de son condensé (deux backends, deux noms) ; au plus 50 caractères, label DNS-1123, pod `-0` et hostname < 63. Labels `cl.companion` / `cl.user` / `cl.backend` inchangés (jamais `cl.launcher=ng2`). **Migration** : l'ancien nom `cl-<h8>-files` (QUALIF 7.2.0.1) est reconnu par ses labels ; à la réconciliation, un objet de ce backend à un autre nom, ou en double, est supprimé et remplacé (jamais deux compagnons pour un utilisateur × backend) ; le compagnon d'un autre backend n'est jamais touché. |
| Labels | `cl.companion=files`, `cl.user`, `cl.backend`, `cl.companion.def=<schéma>.<empreinte>` (image, version de la définition, montage, ressources, placement). **[CHANGED v8.2.5 #444]** l'uid/gid n'en fait **plus** partie : le compagnon opère sous l'uid de chaque projet (exec `setpriv`), un changement d'uid ne le recrée pas ; `CL_UID`/`CL_GID` sont figés à la création (propriétaire du dossier des marqueurs et de `PROJETS`). **Jamais `cl.launcher=ng2`** : le compagnon n'est **jamais** vu comme un projet, ni une trace, ni compté dans `users.maxProjects`, la charge d'un pool (`userLoad`) ou la purge. |
| k8s | StatefulSet, 1 réplique. Volume = PVC du backend (§4) en **`subPath: PROJETS`** sur `/space/PROJETS`, **+ `<identité>/.claude` en `subPath` `readOnly` sur `/space/.claude`** **[CHANGED v8.2.1 #416, P1]**. `securityContext` comme les projets (`drop ALL` + cinq capacités, `privileged: false`), `runAsUser: 0` pour le pid 1 et les exec. Aucun Service, aucun port, `automountServiceAccountToken: false`. Ressources `requests 10m/32Mi`, `limits 500m/512Mi` **[CHANGED #371 cycle 2]** (128 Mi était dépassé par l'installation des outils standard : OOMKilled en boucle, QUALIF 7.2.0.1) ; les ressources font partie de la définition (`cl.companion.def`) : les compagnons existants sont recréés. **Boucle de redémarrage** : au moins 3 redémarrages du conteneur ET (attente `CrashLoopBackOff` en cours, OU dernier arrêt `OOMKilled`/`Error` datant de 15 min au plus — `lastState.terminated.finishedAt` ; `restartCount` ne redescend jamais, un pod sain redémarré il y a longtemps reste `running`) (lecture `get pod`, droit `pods: get` déjà exigé et vérifié par `backendTest`, §3 « Droits vérifiés ») → état `error`, `kind: crashloop`, cause nommée (« tué en boucle : mémoire insuffisante (OOMKilled, N redémarrages) »), `since`, **sans `retryAt`** (aucune action automatique : seul « Recréer » agit) ; jamais « démarrage… » sans fin. Lecture du pod impossible (droit `get pods` manquant) : état `starting` avec `msg` « état du pod illisible : vérifie le droit « get pods » du backend (Tester) ». Nom de backend : un nom brut ne finit jamais par `-<6 hex>` (forme réservée aux noms réduits). docker/podman : aucune limite posée par le launcher, pas de OOM de son fait. **Aucun nouveau verbe RBAC** (la Role requise, §3 « Droits vérifiés », couvre `statefulsets` et `pods/exec`). |
| docker / podman | Conteneur `--restart unless-stopped`, réseau par défaut **sans port publié** (le réseau sortant sert seulement à l'installation des outils standard), capacités et options de sécurité des projets. Volume du backend en **sous-chemin `PROJETS`** (docker `--mount=type=volume,src=<volume>,dst=/space/PROJETS,volume-subpath=PROJETS` ; podman `subpath=PROJETS`), + `--mount …,dst=/space/.claude,<subpath>=<identité>/.claude,readonly` **[CHANGED v8.2.1 #416]**. **Repli « moteur ancien »** (risque accepté par l'utilisateur le 2026-12-07, ADR 0002) : moteur sans sous-chemin de volume → le compagnon monte le **volume entier sur `/space`** (mêmes chemins `/space/PROJETS/…`), **`.claude` visible** ; ce n'est pas une erreur bloquante (voir « Repli moteur ancien » ci-dessous). |
| Montage et nouveaux projets | Le compagnon monte **`PROJETS/` entier** : un nouveau projet est un sous-dossier visible immédiatement, **sans nouveau montage ni recréation**. La définition (`cl.companion.def`) ne dépend jamais de la liste des projets. |
| Image | `defaults.image` de l'utilisateur, sinon l'image par défaut de la plateforme (`DefaultImages`) ; **jamais l'image d'un projet**. Prérequis d'image, comme pour les projets : `sh`, coreutils (`test`, `head`, `tee`, `mktemp`, `mv`, `rm`, `mkdir`, `realpath`, `rmdir`, `ls`), `find` GNU (`-printf`, `-xdev`, `-delete`), `setpriv` (k8s). |

### Repli moteur ancien (docker / podman sans sous-chemin de volume) **[REMOVED v8.0.0, P5]**

> **v8.0.0** : repli supprimé. docker < 26 / podman < 5 → compagnon en `error{kind: engine}`, refus nommé « moteur trop
> ancien : docker ≥ 26 / podman ≥ 5 requis (sous-chemin de volume) » ; jamais de montage du volume entier ;
> `claudeVisible` et l'audit `backend.companion.fallback` retirés (`v8-regle-unique.md` §5.1). Texte v7.2.0 ci-dessous.


- **Détection**, à chaque création ou recréation du compagnon : version du moteur (`docker version` ≥ 26, `podman
  version` ≥ 5 → sous-chemin) ; version illisible ou inférieure → **essai** de création avec le sous-chemin ; refus de
  l'option par le moteur (erreur typée ou code de sortie de `create`, jamais un texte de sortie libre) → repli. Un
  moteur mis à jour repasse en sous-chemin à la recréation suivante (la définition `cl.companion.def` inclut le mode de
  montage).
- **Exposé** : `backendStates.companion.claudeVisible: true` ; ligne « Compagnon » de la fiche du backend (M1 B) :
  « ℹ `.claude` visible (moteur sans sous-chemin de volume : mets à jour docker ≥ 26 / podman ≥ 5) ».
- **Journalisé** : entrée d'audit `backend.companion.fallback {backend, engine, version}` à chaque création en repli,
  et ligne du journal du launcher.
- **Gardes inchangés, et renforcés en repli** :
  - toute opération passe à l'**uid du projet** (`exec -u`), jamais root sur le contenu ;
  - chemins **construits par le launcher**, limités à `/space/PROJETS/<cat>/<proj>` (profondeur 2) ; `realpath` égal
    exactement au chemin attendu ;
  - **refus explicite** de tout chemin dont le `realpath` est `/space/.claude` ou en dessous, et de tout chemin hors de
    `/space/PROJETS/`, **même en repli** (garde de chemin, avant toute commande) ;
  - **[CHANGED v8.2.1 #416]** `.claude` est monté en **lecture seule** ; aucune opération du launcher n'y écrit, et seules des opérations nommées y lisent (`ClaudeCredPresent` : oui/non sur `.credentials.json`, jamais le contenu) ; le pid 1 (`sleep`) ne lit rien.
- **Risque résiduel accepté** : un processus sous l'uid du backend dans le compagnon pourrait lire `.claude`
  (connexion claude, historique). Le compagnon n'exécute que les commandes fixes du launcher (pas de session, pas de
  code de l'utilisateur, git durci) ; l'accès au compagnon exige déjà les identifiants du backend, qui donnent le même
  accès au volume. Revue par `security` à l'audit de fin de lot.

### Démarrage

1. pid 1 **root** : vérification de `setpriv` (`setpriv … true`, comme l'étape 3 des projets) et des prérequis
   (`command -v`). Manquant → marqueur de cause `tools-missing:<outils>`, compagnon en erreur `tools` « outils
   manquants : … ».
2. **Jeu d'outils standard** des projets, `tmux git curl sudo gh` (`github-cli` sur apk), installé par la constante
   **`UserToolsEssential`** (§4 étape 4 des projets) **incluse à l'identique** : seulement ce qui manque, une
   transaction, `CL_PKG_TIMEOUT` (120 s), repli paquet par paquet (90 s), paquets des dépôts de l'image. Installation
   dans le système de fichiers **du compagnon**, jamais sous `PROJETS/`. Marqueurs `phase` (`tools`) et
   `tools-missing` (dont `gh:norepo`) dans un dossier de marqueurs **propre au compagnon** (hors `PROJETS/`), lus par
   les mêmes fonctions que les projets.
   - **Rien d'autre de l'étape 4** : ni sudoers ni règle `NOPASSWD` (`sudo` présent sans aucun droit), ni `gh auth`,
     ni `passwd`, ni phase `env`, ni paquets ou `setup` de l'utilisateur, ni session, ni `on_start`, ni jeton.
   - **Le script de démarrage des projets (`UserBootstrapScript`) n'est pas modifié** : `cl.boot` et son empreinte
     restent inchangés (test d'empreinte), aucune question de mise à niveau n'est posée aux projets existants.
3. pid 1 remplacé par `setpriv` vers l'**uid du backend** (`sleep`) : aucun processus root ne reste.

### Exécution des opérations

- Chaque opération est un **exec** dans le compagnon, qui entre en root puis passe **aussitôt à l'uid du projet**
  (docker/podman `exec -u <uid>:<gid>` ; k8s `setpriv --reuid=<uid> --regid=<gid> --clear-groups --inh-caps=-all`).
  uid/gid lus sur l'objet du projet (ou la trace). **Aucune commande en root sur le contenu** ; git toujours sous l'uid
  du projet, avec `gitHardEnv`.
- **Gardes** : chemin construit par le launcher sous `/space/PROJETS/<cat>/<proj>` ; le dossier doit **exister** (il
  n'est créé qu'à la création du projet) et appartenir à l'uid du projet ; aucun lien dans le chemin (`realpath`) ;
  `GuardDeleteDirDepth` (profondeur 2) pour la suppression ; aucune écriture hors `PROJETS/<cat>/<proj>/`.
- Écriture : `userWriteSrc` (contenu par stdin, ≤ 64 Kio, temporaire dans le même dossier puis `mv`), **condensé
  attendu** : fichier changé depuis la lecture → refus « modifié depuis l'affichage : recharge », rien n'est écrit.
- Les exec comptent dans `AcquireExec` (40 par utilisateur). Le registre « 2 actions par identité » de l'état
  transitoire disparaît avec lui.

### Routage des fichiers d'un projet **[NEW LOT-2.2, #372 / #363-b]**

- **Tout** fichier du dossier d'un projet (`/space/PROJETS/<cat>/<proj>/…` : `.claude-launcher/env.yaml`,
  `env-template.yaml`, `trust.json`, `state.json`, `init-proposed`, `.git/info/exclude`) est lu et écrit **par le
  compagnon** (exec sous l'uid du projet), projet **ouvert ou fermé** : plus de démarrage « fichiers », plus de lecture
  par exec dans le conteneur du projet. Le launcher ne crée jamais le dossier du projet (refus « dossier du projet
  absent »).
- **Hors routage** : `/space/.claude/…` (hook de `settings.json`, config de `gh`/git, P4), écrits par les chemins de
  l'ouverture ; `cl-tmux.conf` est écrit dans **`/tmp/cl-tmux.conf` du conteneur du projet** (plus dans le volume).
- **Compagnon absent ou pas prêt** : **refus nommé immédiat** « compagnon de fichiers du backend « <b> » : <cause> »
  (jamais d'attente) ; le launcher lance en tâche de fond la création/le démarrage du compagnon pour que le réessai
  aboutisse, sans démarrer le projet. **Exception explicite (à valider)** : projet **en marche**, **lecture seule** de repli par exec dans son
  conteneur (Ouvrir et F5 ne dépendent pas du compagnon) ; **jamais d'écriture** hors compagnon (refus nommé). L'attente (30 s) ne vaut que pour une opération arrivée
  pendant un drain/une recréation.
- **Écriture** `env.yaml` avec **condensé attendu** : `sha256` du contenu lu à l'ouverture, ou `absent` ; fichier changé
  depuis → refus « modifié depuis l'affichage : recharge » (`conflict`), rien n'est écrit. Les autres écritures (trust,
  state, marqueurs) sont sans condensé.
- **Verrou d'écriture par projet** (`ProjectFileKey` = utilisateur|backend|catégorie|projet) : les écritures d'un même
  projet sont sérialisées (attente 30 s au plus, puis refus nommé) ; la suppression (LOT-2.3) prendra le même verrou en
  `TryLock`. **Ordre des verrous** : cycle de vie (partagé) → verrou de projet ; la recréation prend toujours
  `flight` après le verrou de cycle de vie exclusif.

### Suppression d'un projet par le compagnon **[NEW LOT-2.3, #373 / #363-c]**

- Ordre (`project-delete.md` §2.6) : vérification (compagnon prêt, git présent, empreinte git, garde du dossier) →
  **objet** (conteneur / StatefulSet, jamais le volume) → **dossier entier supprimé par le compagnon** → entrées du
  launcher (la trace en dernier). Aucun démarrage du projet.
- **Suppression du dossier** : exec dans le compagnon sous l'uid du projet, garde `companionGuardSrc` (chemin
  `/space/PROJETS/<cat>/<proj>` exactement, dossier présent, propriétaire = uid, `realpath` égal, aucun lien), puis
  `find <dossier> -xdev -mindepth 1 -delete` et `rmdir` ; jamais `.claude`, jamais hors du dossier du projet (le
  chemin est reconstruit par le launcher et comparé, aucun repli). Délai long (15 min), reprise sûre : un `find`
  interrompu laisse un dossier partiel, la relance (trace gardée) le termine ; dossier déjà absent = étape sautée.
- **Masquage des secrets des phases (#365)** : en plus des noms de clés (`key`, `token`, `secret`, `password`, `pwd`,
  `credential`, `auth`), sont masqués les noms courts `pass`, `passphrase`, `pat`, `cred` (seuls ou en composant : `GH_PAT=`,
  `db_pass:` ; jamais « path » ; nom éventuellement entre guillemets : JSON), le secret de `echo|printf <secret> |` et de
  `<<<`, et la valeur des options courtes `-u` / `-p` (séparée, `=` ou collée) — **par défaut**. Les enveloppes (`sudo`, `doas`,
  `env`, `nohup`, `exec`, `time`, `nice`, `timeout`, `xargs`…) sont traversées (leurs options ignorées, la commande enveloppée
  évaluée) ; `su -c` / `sh -c` / `bash -c` : la chaîne interne est analysée. Liste blanche par **couple commande + option** :
  `mkdir -p`, `ls -p`, `cp -p`, `install -p`, `tar -p`, `git -p`, `ps -p/-u`, `useradd -u`, `usermod -u`, `id -u`, `mktemp -u`,
  `git -p/-u`, `find -p…/-u…`, `sort -u`, `python -u`, `pip -U`, `cd -P` (chemin absolu = même commande) ; `useradd -p` / `usermod -p` (mot de passe) sont masqués. Tout le reste :
  masqué (faux positifs cosmétiques acceptés, ex. `docker run -p`). Options longues à valeur secrète masquées (`=` ou séparée) : `--user`, `--proxy-user`, `--password`, `--passwd`, `--pass`, `--token`, `--secret`, `--api-key`, `--apikey`, `--auth`. **Normalisation AVANT masque** (`maskPhaseSecrets`, donc `SafeJobMessage`, `cl.meta`, `phaseDetail`, cause d'arrêt `NewProjectFail`) : invisibles et bidi retirés, espaces exotiques (U+00A0, U+2000–200A, U+202F, U+205F, U+3000) et C1 en espace, U+2028/2029 en retour à la ligne, ASCII pleine chasse (U+FF01–FF5E) ramené à l'ASCII ; valeurs `NOM=…` à guillemets mixtes ou à espace échappée (`PASS=a\ S`, `PASS="a"'S b'`) masquées en entier. **Limites connues** : la sortie est monoligne (ScrubMessage coupe au premier retour à la ligne : la ligne suivante n'est jamais affichée) et toute valeur entre guillemets qui n'est pas un simple nom est masquée (`mkdir -p "/a b"` → `mkdir -p "…"`, comportement préexistant) ; homoglyphes cyrillique/grec dans un nom de clé, et secrets sans clé reconnaissable (`htpasswd -b f u S`, ni jeton connu ni ≥ 40 caractères) non détectables ; un guillemet non fermé masque jusqu'à la fin de ligne (`PASS="abc S`, `token: "abc S`, `PASS "abc S`, `-p"abc S`) ; un segment qui commence par une option est évalué comme option ; marques combinantes (Mn/Me) retirées de la copie servant au masque seulement : si le masque ne change rien, le texte ORIGINAL est rendu tel quel ; un heredoc multi-lignes et `echo S > fichier` ne sont pas détectables ; les mots de passe passés en argument POSITIONNEL (ex. `htpasswd -b fichier user motdepasse`, `mysqladmin password X`, `passwd` par arguments) ne sont pas détectables par un masque sur chaîne : à fournir par variable d'environnement ou par fichier de secret, jamais en argument d'une commande de setup. Invisibles filtrés en plus : U+00AD, U+034F, U+180E,
  U+2060–2064, U+FFF9–FFFB, U+E0001–E007F.
- **État du projet (#365)** : dépassement des 4 Kio de `cl.meta` / `state.json` : la cause d'arrêt est d'abord ramenée à
  120 puis **60 caractères** ; l'équipe n'est vidée qu'en dernier recours.
- **Création d'un projet (revue LOT-2.3)** : le compagnon est garanti **prêt avant la moindre création** (aucun objet, aucun
  dossier) : créé s'il manque, puis attendu jusqu'à « running » (outils standard compris) — attente **bornée** (2 min),
  **annulable**, avec la progression « compagnon de fichiers » ; état terminal (erreur, pause, refus du pool) ou délai =
  erreur nommée « compagnon de fichiers du backend … » et **rien n'est créé** (jamais de projet à moitié créé, jamais d'objet
  de projet retiré faute de compagnon).
- **Identification du compagnon (revue LOT-2.3)** : jamais sur la foi du filtre du moteur — côté launcher, un objet n'est le
  compagnon que s'il porte `cl.companion=files` **et** `cl.user` = l'utilisateur **et** `cl.backend` = ce backend ; tout autre
  objet (projet, compagnon d'un autre utilisateur) n'est ni recréé ni supprimé, même si le moteur ignore les filtres.
- **Sondages et reprise** : « dossier absent » = réponse définitive du compagnon (code 3), jamais un échec d'exec ;
  la reprise sur trace exige l'identité du dossier enregistrée dans la trace avant la suppression de l'objet
  (`project-delete.md` §2.6) ; les lectures du compagnon pour la suppression sont limitées à une liste blanche de
  commandes fixes (`git`, `find`, `head`, `realpath`, `test`, `stat`).
- **Verrou par projet** : `deleteLocks` est le verrou d'opération de fichiers (`ProjectFileKey`) : la suppression le
  prend en `TryLock` (refus immédiat « une opération sur les fichiers du projet est en cours »), une écriture arrivée
  pendant la suppression est refusée de même ; jamais d'attente.
- **Compagnon indisponible ou git absent** : `projectDeleteInfo` → `{ok:false, msg}` sans jeton ; `projectDelete` →
  refus avant toute suppression.
- **Mode « fichiers » retiré** : plus de `filesOp`, de démarrage/arrêt « fichiers », de `KeptEmpty` ni de
  `CL_START_MODE` (nettoyage unique au premier démarrage, §« Migration »).

### État et interface

- **État** par backend : `running` | `starting{phase}` | `error{kind: tools | image | storage | shared | unreachable | newer | crashloop | loop,
  msg}` | `paused` | `absent`, lu par la réconciliation, en cache par backend, exposé par `backendStates` (champ
  `companion`).
- **Outils standard incomplets après échec** :
  - **git absent** → « ⚠ outils standard non installés : git (<cause>) » : **réglages possibles**, **suppression
    refusée avant toute action** (`project-delete.md` §2), sans chemin « j'accepte » pour cette cause ;
  - seuls `tmux`, `curl`, `sudo` ou `gh` absents → mention, **aucun refus** (le compagnon ne s'en sert pas) ;
  - nouvel essai à la réconciliation, attente croissante 1 min → 30 min, par **exec root de `UserToolsEssential` dans
    le compagnon en marche** (sans redémarrage), ou tout de suite par « Recréer ».
- **Compagnon indisponible** (`absent`, `starting`, `error` hors git seul, `unreachable`) : lectures, réglages,
  création et suppression refusés avec la cause nommée et un lien vers la fiche du backend. Ouvrir, Fermer, F5 et les
  sessions **ne dépendent pas** du compagnon.
- **Interface** (maquette `v7.2.0/ui/backend_settings__compagnon.html`, M1 B) : ligne « Compagnon » dans la fiche du
  backend (état, image, phase « ⏳ installation des outils standard… », cause, « ↻ Recréer ») et pastille 📂 dans la
  liste des backends.
- **« Recréer »** : méthode `backendCompanionRecreate {backend}` (§11), propriétaire seulement, auditée
  (`backend.companion.recreate`) ; drain puis suppression et recréation, **sans toucher au stockage**.

### Cycle de vie et concurrence

- **Réconciliation** : au démarrage du launcher, puis chaque minute, pour **chaque backend déclaré** **[CHANGED v8.2.0,
  #405, P1 — avant : seulement les backends ayant au moins un projet (trace ou objet)]** : créer si absent, démarrer si arrêté, recréer si `cl.companion.def` est obsolète ; backend en pause →
  arrêté ; backend supprimé → supprimé (après drain) ; backend `refused` → jamais créé. Remplace le ramasse-miettes du
  mode `files`.
- **Cas de recréation** : définition obsolète (version du launcher, `defaults.image`, uid, identifiants ou
  namespace), « Recréer », pool dont la machine du compagnon est injoignable (recréé sur une autre machine ; deux
  compagnons simultanés sont sans danger, l'ancien est supprimé à son retour). Redémarrages subis (éviction, OOM,
  redémarrage du moteur) : couverts par l'atomicité ci-dessous.
- **Superviseur unique** par utilisateur × backend dans le processus du launcher (création en vol unique).
- **Verrou de cycle de vie** (lecture/écriture) : chaque opération prend le verrou **partagé** (plusieurs projets en
  parallèle) ; recréation, arrêt et suppression prennent le verrou **exclusif** (**drain**) :
  - drain borné à **2 min** : au-delà, une recréation automatique est reportée à la réconciliation suivante ;
    « Recréer » affiche « attente de N opérations en cours » ;
  - une opération arrivée pendant une recréation attend **30 s** au plus, puis refus nommé « compagnon en cours de
    recréation : réessaie dans un instant ». Jamais de file illimitée.
- **Verrou par projet** (`TryLock`, refus immédiat) : suppression ⟂ écriture du même projet.
- **Plusieurs launchers sur la même racine** (mode poste) : création idempotente (nom fixe, « existe déjà » = succès) ;
  la définition porte une **version de schéma** : un launcher ne recrée **jamais** un compagnon d'un schéma plus
  récent (refus « compagnon d'une version plus récente du launcher »).
- **Atomicité** : la sûreté des données ne dépend pas des verrous. Écriture interrompue → ancien fichier intact (au
  pire un temporaire `.cl-tmp.*`, nettoyé à l'écriture suivante au-delà de 10 min) ; lecture ou vérification git
  interrompue → échec nommé, rien n'est engagé ; suppression du dossier interrompue → **reprise** par la trace
  (`project-delete.md` §2). Une recréation ne touche jamais le volume.

### Relance automatique après modification d'un backend **[NEW v8.2.0, #405]**

> Plan `_work/reports/planner-plan-v8.2.0-r2.md` — décisions du GATE 2 (2026-12-15) : P1 « dès l'ajout », P2
> « ancien compagnon supprimé automatiquement ».

Le compagnon suit la configuration du backend **sans clic sur « Recréer »** : toute écriture réussie du
`backends.yaml` d'une identité, ou d'un identifiant de backend de son coffre, déclenche **tout de suite** une passe de
réconciliation de cette identité (en plus de la passe de chaque minute, inchangée).

- **Déclencheurs** (identité concernée seulement) : `userBackendAdd`, `userBackendRemove`, `configSave` /
  `configApply` d'un `backends.yaml` (espace de l'utilisateur, identité du poste, plateforme), pause / reprise d'un
  backend, `backendSecretSet` / `backendSecretDelete`, `backendKnownHostsSet`. Le point d'accroche est l'écriture du
  fichier (ou du coffre) côté `core` : un nouveau chemin d'écriture est couvert sans code de plus.
- **Délai** : passe lancée au plus **2 s** après l'écriture (regroupement des écritures rapprochées : une seule passe),
  en tâche de fond. La réponse de la méthode appelante est **inchangée** et n'attend jamais le compagnon. Les états
  `starting` puis `running` (ou `error`) sont poussés aux clients (`backendStates.companion`) comme aujourd'hui.
- **Une passe à la fois par identité** : une passe déclenchée pendant une passe en cours (minute ou autre déclencheur)
  est rejouée à sa fin, jamais en parallèle (état `known` cohérent).
- **Ce qui relance le compagnon** (en plus des cas de recréation ci-dessus) :
  - **placement** : `pod.nodeSelector` et `pod.affinity` du backend (seules clés de `pod` reprises par le compagnon)
    entrent dans la définition `cl.companion.def` **seulement quand ils sont renseignés** — sans placement, l'empreinte
    est inchangée : **aucune recréation en masse** à la mise à jour du launcher ;
  - **emplacement** (« site » du compagnon) : type, `context`, `kubeconfig`, `namespace`, `host`, machines du pool
    (`hosts` / `pool`), `tls`. Site différent de celui de la passe précédente → l'**ancien compagnon est supprimé par
    l'ancienne configuration** (drain, meilleur effort, filtre `cl.companion` + `cl.user` + `cl.backend` : jamais un
    autre objet), puis le compagnon est créé sur le nouveau site. Machine retirée d'un pool : le
    compagnon qui s'y trouvait est supprimé de cette machine de la même façon. Échec de la suppression (ancien site
    injoignable) : journalisé et audité, la création sur le nouveau site n'est pas bloquée ;
  - **erreur en cours** : une modification du backend remet à zéro l'attente croissante (nouvel essai immédiat) ; un
    compagnon en `crashloop` dont la définition change est recréé ; à définition inchangée, la règle « seul Recréer
    agit » reste.
- **Ajout** d'un backend **[CHANGED, P1]** : le compagnon est créé **dès l'ajout**, même sans projet, par la passe
  déclenchée — en tâche de fond, **jamais dans la requête** : `userBackendAdd` répond comme avant, sans attendre le
  compagnon. La règle « sans projet, aucun compagnon, aucune commande vers le backend » est **supprimée** : tout backend
  déclaré, hors pause et hors pool `refused`, a son compagnon (conteneur ou pod permanent, même sans projet).
  - Backend mal configuré (adresse, identifiants, PVC, image…) : l'**ajout n'est jamais bloqué ni annulé** par le
    compagnon ; la fiche du backend montre l'état `error` (cause nommée, comme aujourd'hui) dès la première passe, avec
    les nouveaux essais habituels (attente croissante, « ↻ Recréer »).
  - Pool : la vérification du volume partagé (§3, « Volume partagé exigé ») est faite à l'ajout, sans attendre un
    premier projet ; pool `refused` → aucun compagnon (inchangé).
  - Mise à jour 8.1.x → 8.2.0 : les backends **déjà déclarés sans projet** reçoivent leur compagnon à la première passe
    (création, pas recréation : les compagnons existants ne bougent pas).
- **Suppression** : compagnon supprimé (drain) dans la passe déclenchée, sans
  attendre la minute suivante. **Renommage** = suppression + ajout.
- **Ne relance pas** : un changement sans effet sur le compagnon (réglages de projets, `spread`, `shared`, limites,
  ressources `pod` autres que le placement) ; la création ou la suppression d'un projet (inchangé).
- **Audit** : la recréation automatique garde l'évènement `backend.companion.recreate` avec le champ `cause`
  (`config` | `site` | `obsolete`) ; la suppression sur l'ancien site : `backend.companion.recreate` `cause: site`,
  `old: <site>` (jamais d'identifiant ni de chemin de coffre).
- **« ↻ Recréer »** reste disponible (repli manuel, inchangé). Aucune nouvelle méthode, aucun champ nouveau dans
  `backendStates`.
- **Limite connue** : le site précédent n'est connu que du processus en cours ; une modification faite launcher arrêté
  laisse l'ancien compagnon en place (à supprimer à la main, il ne porte aucune donnée).
- **Limite connue (kubeconfig)** : `kubeconfig: true` désigne le fichier du coffre ; remplacer son contenu par celui d'un **autre cluster** sans changer `context` ni `namespace` n'est pas vu comme un changement d'emplacement — l'ancien compagnon reste sur l'ancien cluster (à supprimer à la main, sans donnée), et le nouveau est créé sur le cluster désigné. Pour que l'ancien soit nettoyé, changer aussi le contexte ou le namespace.
- **Suppression sur l'ancien site en échec** : l'ancienne configuration est conservée par le launcher et la suppression est **retentée à chaque passe** (minute ou déclenchée) tant que le processus vit ; elle cesse si le backend revient à son ancien site.

### Migration v7.1.1 → v7.2.0

- **Nettoyage idempotent à chaque démarrage du launcher, tant que 7.2.x** (`MigrateFilesMode`, sans marqueur « déjà fait ») ; ne touche **jamais** un projet en phase `ready`, une session tmux existante ni un état illisible ; ne supprime ni ne vide rien ; chaque action réelle (patch du gabarit, `stop` / réplique 0) est tracée : audit `backend.migration.filesmode` (backend, objet, action) + ligne de journal. Détail : les projets
  restés en mode `files` (phase `files` ou `CL_START_MODE=files` avec réplique, sans session) sont **arrêtés**
  (`stop` / réplique 0) et `CL_START_MODE` est retirée du gabarit k8s ; **jamais** de suppression ni de vidage (aucun
  fichier, dossier, volume, objet ni entrée du launcher), un projet ouvert (phase `ready`) est ignoré ; un échec est
  journalisé, la passe continue et se rejoue au démarrage suivant. Marqueur `/etc/cl-files-only` : consommé par le
  script au prochain démarrage.
- La branche `files` du script de démarrage reste **dormante** (script inchangé, `cl.boot` et son empreinte inchangés) ; le
  launcher ne pose plus jamais `CL_START_MODE` ni `/etc/cl-files-only`.

## 5. Source de vérité et cycle de vie d'un projet

- **Source de vérité = le backend** : les projets d'un utilisateur sont les objets qui **existent** sur ses backends,
  découverts par le launcher en s'y connectant (`ReadCtrView` / `K8sList` actuels) :
  - k8s : StatefulSets `cl.launcher=ng2, cl.user=<uid>` du namespace ;
  - docker/podman : conteneurs (arrêtés compris, `ps -a`) aux mêmes labels.
  Sondage toutes les 10 s (cadence actuelle de `readCtr`). Chaque découverte réussie met à jour la trace (§2).
- Labels posés à la création (immuables), par le launcher seulement, jamais par la saisie, `env.yaml` ni le dépôt :
  `cl.launcher`, `cl.user`, `cl.project`, `cl.category`, `cl.backend`, `cl.created`, `cl.ctr` ; `cl.repo` (URL validée)
  en **annotation** k8s / label docker.
- **Nom d'objet avec un condensé d'uid** (D2, T9) : `cl-<h8>-<catégorie>-<projet>` (`h8` = 8 premiers caractères
  hexadécimaux du SHA-256 de l'uid, DNS-1123, ≤ 63). Deux utilisateurs sur le même hôte ou namespace n'entrent jamais en
  collision. Noms de projet et de catégorie : DNS-1123, motif `-old-<chiffres>` réservé (T14).
- **Vérification `cl.user` avant tout usage** (T10) : aucune opération (exec, ouverture, F5, suppression, `update`,
  patch, recréation) sur un objet sans label `cl.user` égal à l'uid de l'appelant, qu'il soit trouvé par label ou par nom.
- **Backend partagé entre utilisateurs** (D2) : non interdit, c'est l'utilisateur qui gère son backend. Une **alerte**
  figure dans les `warnings` de `userBackendAdd` et de `backendTest`, sur la carte du backend et dans la documentation :
  « Si ce backend est partagé avec d'autres utilisateurs, leurs projets ne sont pas isolés des vôtres (un autre compte
  peut créer un objet qui imite les vôtres). » Pas de signature d'objet (`cl.sig`) en v7.1.0.

### Projet d'un utilisateur sur un pool : règles de la v6, reprises telles quelles (Q4)

Ce sont les règles de l'admin (`core/pool.go`, #61 et #64), appliquées sans changement au projet d'un utilisateur :

1. **Aucun registre de placement.** Le conteneur est la seule source de vérité. La machine d'un projet est **celle où son
   conteneur est trouvé** (labels du launcher existants : `cl.user`, `cl.project`, `cl.category`…).
   - **Aucun label `cl.host`** n'est ajouté, et la trace (§2) ne change pas : pas de champ machine.
2. **Découverte et affichage** : le sondage interroge **chaque machine du pool en parallèle** (`ListPool`). Une machine qui
   ne répond pas est listée « injoignable » (`DownText`).
3. **Ouverture** : toutes les machines sont réinterrogées **sous un verrou par projet** (`Place`).
   - Conteneur trouvé → le projet **garde sa machine**.
   - Aucun conteneur → machine **joignable, hors drain, la moins chargée**. La charge est le nombre de conteneurs NG2 en
     marche de tous les backends du même pool sur cette machine. En cas d'égalité, l'ordre de `hosts` décide.
   - Toutes les machines en drain → refus « aucun serveur disponible (tous en drain) ».
   - Aucune machine ne répond → refus nommé, avec les machines en cause.
   - Une machine injoignable pendant le choix → la question de l'admin, posée dans le terminal d'ouverture : « ⚠ <machines>
     injoignable(s) : le projet y est peut-être. Démarrer quand même sur <machine> ? [o/N] ».
   - Conteneur trouvé sur **plusieurs** machines → la résolution des doublons de l'admin (`resolveDup`, question).
     **[CHANGED, revue cycle 3]** Choisir la machine à garder ne supprime rien. Une **seconde confirmation** est demandée
     avant la suppression : « supprimer le conteneur de <machines> (le projet reste sur <machine>) ? [o/N] ». Une réponse
     autre que oui → rien n'est supprimé, ouverture annulée (« doublon non résolu »).
   - **Quota de création** (`users.maxProjects`) : il compte les objets `cl.user` de **toutes les machines** de chaque
     pool, avec tous les backends de l'utilisateur, comme sans pool. Un pool n'ouvre aucun quota propre. Les backends d'un
     même pool ne partagent pas de quota séparé : le quota reste celui de l'utilisateur, non mutualisé entre backends.
4. **Drain** : plus aucun nouveau projet sur la machine, qui reste interrogée. Ses projets existants y restent.
5. **Volume partagé** **[CHANGED v7.2.0, BREAKING — remplace « volume local à chaque machine »]** :
   - comme chez l'admin, le stockage d'un pool est **partagé** : le volume du backend doit montrer le même contenu sur
     chaque machine (§3 « Pools », vérifié par repère) ;
   - un projet dont le conteneur a disparu repart donc sur la machine la moins chargée **avec son dossier** ;
   - un pool non conforme est **refusé** (§10) : aucun placement, donc jamais de démarrage sur un dossier vide ;
   - la recréation E1c (§5 bis) reste sur la même machine (moteur de la machine du conteneur).
6. **Trace et « injoignable »** : un projet de la trace qui n'est trouvé sur aucune machine joignable, alors qu'au moins une
   machine du pool est injoignable, est affiché « injoignable (peut-être sur <machines>) ». Il n'est pas en erreur §5.
   Purger reste disponible.

### Disparition (P18)

| Situation | Affichage | Action |
|---|---|---|
| Objet absent du backend joignable, trace présente | projet **visible en erreur** : « introuvable sur `<backend>` (vu le …) » | **Purger** : efface la trace seulement ; message « les fichiers éventuels restent dans `<PVC/volume>` » ; **aucune** suppression chez l'utilisateur |
| Backend retiré de la déclaration par l'utilisateur | — | confirmation listant les projets, puis traces purgées ; rien n'est supprimé sur le backend |
| Backend injoignable | projets de la trace visibles « backend injoignable » (§10) | aucune (attente du retour) ; Purger disponible |
| Dossier dans le stockage sans objet **et** sans trace | invisible (orphelin) | aucune en v7.1.0 ; documenté : recréer un projet du même nom réutilise les fichiers |

### Actions

| Action | Où | Détail |
|---|---|---|
| **Créer** | launcher → backend choisi | l'utilisateur choisit backend, catégorie et nom ; le launcher crée l'objet labellisé, monte le stockage déclaré (§4), le dossier est créé au premier démarrage |
| Cloner | conteneur du projet | création puis `git clone` lancé **dans** le conteneur (uid de session), URL validée (`ValidateCloneURL`) ; progression en job |
| Ouvrir | API + exec | démarre le conteneur s'il est arrêté, puis session et terminaux comme aujourd'hui (`Engine`, exec, `tmux -C`) |
| **F5** | API + exec | démarre le conteneur s'il est arrêté (sans session claude), relit l'état, met à jour `cl.meta` (k8s) |
| Fermer / Forcer fermer | API + exec | comme aujourd'hui (#269) : fin de session puis arrêt du conteneur. **Pas d'arrêt automatique** (P17). **Relance** : seulement sur action explicite (Ouvrir, F5), jamais par le sondage de 10 s **(P20 tranché)** |
| Déplacer / renommer | conteneur (démarré au besoin) | dans le **même** backend : déplacement du dossier + recréation de l'objet aux nouveaux labels ; vers un autre backend : refusé (hors v7.1.0) |
| Supprimer **[CHANGED #344, LOT-5 v7.1.1]** | onglet « 📁 Projet » seulement | vérification git (dernier état connu), dossier supprimé **seulement sur option**, puis objet et trace ; jamais le PVC ni le volume — **`project-delete.md`** |
| Purger | launcher | trace seulement (§2) |
| Approbation `env.yaml` (#215) | conteneur à la première ouverture | condensés lus dans le conteneur, approbation scellée (HMAC) écrite dans le volume du projet (§6 bis) |

## 5 bis. Options du pod ou du conteneur, par projet **[NEW]** (P26)

- Les options vivent **sur l'objet du projet** (règle de rangement) : spec du StatefulSet (k8s) ou configuration du
  conteneur (docker/podman, lue par `inspect`). Le `pod:` / `container:` du backend fournit les **valeurs par défaut** d'un
  nouveau projet.
- **Projet arrêté (LOT-2.2)** : les réglages d'un projet **fermé** sont acceptés sans le démarrer — « Couleur », mise en
  page et mode « masquer inactif » (état d'affichage `meta`) et `env.yaml` sont **écrits par le compagnon** (§4 bis
  « Routage des fichiers d'un projet », verrou par projet + condensé attendu) ; compagnon indisponible : refus nommé,
  jamais de démarrage ni d'écriture hors compagnon. Les options du pod/conteneur, elles, restent portées par l'objet.
- **Lecture impossible ≠ « absent » (QA Chrome 7.2.0.4, #372)** : si l'`env.yaml` d'un projet ne peut pas être lu (compagnon
  indisponible : arrêté, 0 réplica, pause, erreur…), `projectSettings` répond `envLocked: true`, `envLockReason: <cause nommant le
  compagnon>`, `envUnreadable: true` et `envBackend: <backend>` (l'interface renvoie à la fiche du backend) ; le formulaire n'affiche
  JAMAIS « absent : créé à l'enregistrement » et l'enregistrement est refusé côté serveur (la lecture préalable échoue : rien n'est
  écrit par-dessus le vrai fichier). « absent » n'est dit que sur preuve (sortie 20 du script de lecture du compagnon).
- **Échecs d'exec du compagnon nommés (QA Chrome, #373)** : jamais « exit status N » seul. Compagnon devenu indisponible → refus
  « compagnon de fichiers du backend « X » : <état> » (état relu) ; sinon code traduit : 1 « opération refusée ou exécution impossible dans le compagnon (code 1) : permission refusée, dossier non vide, fichier verrouillé ou pod injoignable » (kubectl exec sort aussi en 1), 126/127 « outil absent », 137/143 « interrompu », autre « opération
  en échec dans ton stockage (code N) ». Codes propres aux scripts (2, 4, 5, 6, 11–17, 20) traduits par leur appelant. Même traduction pour les lectures de la suppression (git, sondage `Lstat`, identité, lecture, chemin réel : « sondage du dossier impossible : compagnon de fichiers du backend « X » : … ») ; les codes 3 (« absent » prouvé par `ABSENT`) et 4 (ancêtre non traversable / lien) restent des preuves, jamais traduits.
- Édition dans l'interface (réglages du projet, maquette M4). Le launcher construit le manifeste ou l'`argv` sur une
  **liste blanche fermée** : aucun champ libre, aucun texte recopié tel quel.

| Backend | Champs simples (un champ chacun, défaut en regard) | Zone « Spécification du pod » (JSON, avancé) | Défauts proposés |
|---|---|---|---|
| k8s | `cpu` et `memory` en `requests` et `limits` ; `ephemeral-storage` en `limits` | objet JSON aux seules clés : `resources` (`requests` / `limits` de **ressources étendues** seulement : `<domaine>/<nom>` comme `nvidia.com/gpu`, `hugepages-<taille>`) ; `nodeSelector` (≤ 16 paires, format des labels) ; `tolerations` (≤ 16 ; `key`, `operator` ∈ {Equal, Exists}, `value`, `effect` ∈ {NoSchedule, PreferNoSchedule, NoExecute}, `tolerationSeconds`) ; `affinity` (`nodeAffinity`, `podAffinity`, `podAntiAffinity`, schéma k8s) | champs : requests `100m` / `256Mi`, limits `2` / `4Gi` ; zone : `{}` |
| docker/podman | `cpus` (décimal > 0), `memory` (quantité ≥ 64m), `pids_limit` (entier), `shm_size` (quantité), `gpus` (`all` ou entier) | aucune (cinq options plates) | `cpus 2`, `memory 4g`, `pids_limit 4096`, `shm_size 256m` |

- **Zone JSON** : ≤ 16 Kio, profondeur ≤ 20, clés en double refusées, préremplie avec les défauts du backend
  (`pod.spec` du backend), « ↺ défauts du backend ». `cpu`, `memory` ou `ephemeral-storage` saisis dans la zone →
  refus (« utilise les champs CPU / mémoire »). Le launcher **ne recopie jamais** l'objet : il en extrait les seuls
  champs listés et construit le manifeste lui-même.
- **Validation en direct** (`projectSettings` / `projectApply`, même code côté serveur) : chaque problème est rendu avec
  son **chemin JSON** : `{ok:false, field:"pod.spec", path:"$.tolerations[1].effect", code:"invalid", msg:"…"}` ;
  plusieurs problèmes → liste `problems: [{field, path, code, msg}]`. Exemples :
  - `$.hostNetwork` : « champ non autorisé » ;
  - `$.resources.limits.cpu` : « utilise le champ CPU » ;
  - `$.nodeSelector.<clé>` : « clé de label invalide » ;
  - `$.affinity.podAffinity.…namespaceSelector` : accepté (cluster de l'utilisateur).
- Champs simples : `field: "pod.limits.memory"` etc. ; incohérence `limits < requests` → refus nommé.
- Jamais de bouton grisé muet : l'enregistrement refusé affiche la liste des problèmes à côté.

- **Constructeur dédié** (T1, T2) : le manifeste et l'`argv` d'un projet d'utilisateur sont produits par un constructeur
  distinct (`userManifest` / `userRunArgs`). Jamais par `placePod`, `withResources` ni `runArgs` du mode admin, qui
  recopient des champs. Tout champ non listé est **absent** du résultat (test par instantané).
  **[CHANGED v8.2.4, #436]** Exception unique : le **profil de droits** de l'identité (capacités en liste blanche, seccomp,
  AppArmor), posé par l'administrateur et lu par le constructeur depuis `BackendConf` — `contracts/container-security.md`.
  La liste « Jamais » ci-dessous vaut toujours pour **la saisie de l'utilisateur**.
- **Jamais**, quelle que soit la saisie. Le champ est refusé nommément à la saisie et absent du résultat.
  - k8s : `serviceAccountName`, `nodeName`, `schedulerName`, `runtimeClassName`, `priorityClassName`, `priority`,
    `preemptionPolicy`, `imagePullSecrets`, `dnsPolicy`, `dnsConfig`, `hostAliases`, `hostNetwork`, `hostPID`, `hostIPC`,
    `hostUsers`, `shareProcessNamespace`, `initContainers`, `ephemeralContainers`, `env`, `envFrom`, `command`, `args`,
    `ports`, `lifecycle`, sondes (`livenessProbe`…), `resources.claims`, `securityContext` (tout niveau), `volumes` hors
    PVC déclaré et `emptyDir` du launcher, `hostPath`, `enableServiceLinks`, `restartPolicy`, `overhead`,
    `activeDeadlineSeconds`, `subdomain`, `setHostnameAsFQDN`, `os`, `topologySpreadConstraints` (posé par le launcher
    seulement).
  - docker/podman : `--privileged`, `--cap-add`, `--cap-drop`, `--security-opt`, `--ulimit`, `--sysctl`, `--userns`,
    `--pid`, `--ipc`, `--uts`, `--cgroup-parent`, `--cgroupns`, `--network`, `--net`, `--dns*`, `--add-host`, `-p` /
    `-P` / `--expose`, `--device*`, `--volumes-from`, `-v`, `--mount` hors gabarit, `--env` / `--env-file`, `--entrypoint`,
    `--user`, `--restart`, `--log-*`, `--label-file`, `--runtime`, `--storage-opt`, `--tmpfs`, `--init`, `--oom-*`,
    `--cpuset-*`, `--blkio-*`, `--read-only`, `--platform`, tous **venus du client**. **podman** : `gpus` refusé
    nommément (pas de `--gpus` ; CDI via `--device` interdit).
- **Gabarit docker/podman** : `create` puis `start` ; options `--opt=valeur`, jamais de shell :
  - `--name=cl-<h8>-<cat>-<proj>`, `--hostname=<proj>`, labels du launcher ;
  - `--mount=type=volume,src=<volume>,dst=/space` (jamais `type=bind` ni `-v`) ;
  - `--workdir`, `-e HOME=/space/.claude/home`, `-e CLAUDE_CONFIG_DIR=/space/.claude`, `XDG_CONFIG_HOME`, `LANG`, `DISABLE_AUTOUPDATER` ;
    (k8s : mêmes variables ; **[CHANGED v7.2.0]** plus jamais de `CL_START_MODE` ni de marqueur `/etc/cl-files-only`,
    l'état transitoire « fichiers » est retiré, §4 bis) ;
  - options du client (`--cpus` `--memory` `--pids-limit` `--shm-size` `--gpus`, valeurs par expression stricte) ;
  - capacités et options de sécurité fixées par le launcher (D3 révisée, ci-dessous) ;
  - image validée (jamais un `-` initial), puis la commande `pid1` fixe.
- **[CHANGED — sécurité, #NEW-D LOT-2 — P5' tranché le 2026-12-02] D3 « session sans root » abandonnée pour les
  utilisateurs.** L'uid du traitement reste l'identité de la session, du `setup`, de `on_start` et de claude (jamais
  root par défaut), mais il dispose de **`sudo` sans mot de passe**, pendant le démarrage et dans la session — modèle du
  conteneur de l'admin v7.0.0 (`bootstrap.sh:71`). `no_new_privs` est retiré du conteneur et de tous les `setpriv`.
  Risque accepté et conséquences : §8 « Risque accepté : sudo ». Le texte de D3 ci-dessous reste vrai pour le seul
  `pid1` : root pour le démarrage, puis passage définitif à l'uid.
- **Démarrage root, traitement standard sous l'uid (D3 révisée par P28, 2026-11-27 ; par P5', 2026-12-02)**. « Jamais root
  par défaut pour le traitement standard ; root pour le bootstrap, et par `sudo` à la demande de l'utilisateur (P5'). » Utilisateur du traitement : `uid 2000`, `gid 2000` par défaut,
  surchargeable avec un uid et un gid **non nuls**, dans cet ordre :
  1. Helm `users.runAs.uid` / `users.runAs.gid` ;
  2. `run_as: {uid, gid}` du backend ;
  3. champs « Utilisateur » du projet (M4).
  **[CHANGED v8.2.4, #438]** Ordre remplacé par `user-resources.md` §3.3 : chart → **Mes paramètres** (`defaults.run_as`)
  → `run_as` du backend propre ; sur un backend de la plateforme : chart → Mes paramètres (P4). **Aucun uid par projet**
  (les projets d'un backend partagent `.claude`) ; changement d'uid : migration du propriétaire au démarrage
  (`user-resources.md` §7).
  - **Bootstrap** (`pid1`, root) : installation des paquets système (`tmux`, `git`, `curl` et `gh`, puis les paquets demandés par l'utilisateur **[NEW #NEW-C]**, tous **avant** « prêt » — suivis du `setup` de l'utilisateur, **sous son uid**, toujours avant « prêt » **[NEW #NEW-C]** **[CHANGED #304, LOT-2 v7.1.1]**)
    par le gestionnaire de paquets de l'image, **sans** `sudo` ni création d'entrée `sudoers`, comme le démarrage actuel
    de l'admin. Ensuite, le `pid1` passe **définitivement** à l'utilisateur du traitement.
  - **Ordre du bootstrap** **[CHANGED #302, code `f03d19f`, `83d88ed`, `73af78d`]** :
    0. **[NEW #317, v7.1.1] marqueur de début de démarrage** : première ligne écrite sur la sortie d'erreur,
       `cl-boot <horodatage UTC>` (aucune valeur de l'utilisateur). Le launcher ne relit un refus du bootstrap
       (`bootstrapRefusal`) que **dans les lignes situées après le dernier marqueur** du journal (`--tail=50`, sorties
       standard **et** d'erreur du client `docker`/`podman`/`kubectl logs` fusionnées — le stderr du conteneur est rejoué
       sur le stderr du client —, seule la **fin** de 32 Kio est gardée) ; journal
       sans marqueur (conteneur créé avant la v7.1.1, ou marqueur sorti de la fenêtre lue) → **aucun refus rapporté**
       (jamais d'arrêt d'un conteneur sur une ligne périmée ; l'attente se termine par son délai). k8s : le journal
       `--previous` n'est lu que si le journal courant est vide ;
    1. **contrôles** : liens symboliques retirés (`.claude-launcher`, `.claude`, marqueur) ; refus d'un stockage étranger
       (I1, ci-dessous) ;
    2. **propriétaire** :
       - `chown -R` une seule fois (marqueur `.cl-owner`) ;
       - puis **`StorageWorkdirFix`** : sans récursion, le dossier de travail monté et ses parents jusqu'à `/space`, ainsi
         que `/space/.claude`, sont donnés à l'uid du traitement **seulement s'ils appartiennent à root** (le kubelet les
         crée en root) ;
       - un dossier d'un autre uid n'est jamais touché ;
    3. **abandon des privilèges** vérifié (`setpriv … true`), puis **inscriptibilité** sous l'uid du traitement : `/space`,
       le dossier de travail et `/space/.claude` (sinon refus nommé, sans démarrer de session) ;
    4. **outils essentiels** `tmux`, `git` et `curl` :
       - un seul `apt-get update` partagé ;
       - `apt` borné (`Acquire::ForceIPv4`, délais HTTP de 10 s, 1 nouvel essai) ;
       - délai global `timeout 120` s (`CL_PKG_TIMEOUT`) ;
       - `apk` / `dnf` sinon ;
       - un outil encore absent → marqueur `tools-missing` (`tools-missing:<outils>`) ; tout chemin de repli (écriture
         root en `O_EXCL`) retire aussi un `tools-missing` périmé (#320 nit 2) ;
       - **[BREAKING #304, LOT-2 v7.1.1 — décisions E1 et P2 du 2026-12-02]** **`gh` est un outil requis**, installé
         dans la même passe que `tmux git curl sudo`, avant « prêt » : une seule transaction `tmux git curl sudo gh`, un seul délai `CL_PKG_TIMEOUT` (**[CHANGED #359]** plus de délai ni d'appel séparé pour gh) ; repli paquet par paquet si la transaction échoue (gh absent des dépôts ne fait pas échouer tmux/git/curl/sudo, mais reste requis : refus `gh:norepo`). Règle de l'utilisateur : « si le
         bootstrap ne se termine pas en succès, le projet ne s'ouvre pas ». Paquet `gh` (apt, dnf) ou `github-cli`
         (apk) ; l'index `apt` déjà chargé est réutilisé ; délai unique de 120 s.
         gh encore absent → `tools-missing`, refus nommé, projet conservé arrêté (étape 5). Le script distingue :
         - **gh absent des dépôts de l'image** (`apt-cache show gh` / `apk search -x github-cli` / `dnf info gh` sans
           résultat après un index à jour) → `tools-missing:gh:norepo` ;
         - **installation échouée** (dépôt injoignable, délai) → `tools-missing:gh`.
         Plus de marqueur `gh-install-tried` ni de règle des 900 s (**[REMOVED]**) : chaque démarrage réessaie.
         **[NEW #328, GATE LOT-4]** Ces outils (`tmux git curl gh sudo`) sont **toujours installés** dans un conteneur
         d'utilisateur, par le démarrage et pas par « Paquets » : ils servent au launcher (terminal, git, connexion gh)
         et doivent exister même si l'environnement du projet est vide ou pas encore approuvé. L'utilisateur n'a pas à
         les déclarer et ne peut pas les retirer. Un doublon dans « Paquets » est sans effet (déjà présent).
         **[NEW #NEW-D, LOT-2, P5']** `sudo` rejoint les outils requis (`tmux git curl gh sudo`). Après les outils, le
         démarrage root détermine le **nom réel de l'entrée `passwd` de l'uid** (`getent passwd <uid>`, sinon lecture de
         `/etc/passwd`) **[CHANGED #330]** :
         - l'image a déjà une entrée pour cet uid (ex. `node` / 2000) → ce nom est utilisé tel quel, entrée non modifiée ;
         - sinon → entrée `cl` créée (`HOME` `/space/.claude/home`, shell `/bin/sh`), et groupe `cl` pour le gid s'il n'a
           pas de groupe ;
         - **[NEW #333]** dans les deux cas, **entrée `/etc/shadow`** du nom retenu posée si elle est absente, y compris
           quand l'uid existe déjà dans `passwd` sans `shadow`. Sans elle, PAM refuse `sudo` (« Account validation
           failure »). Le compte est **non verrouillé** et n'a **aucun mot de passe utilisable** : champ `*`. Jamais de
           champ vide, qui permettrait une connexion sans mot de passe, ni de `!`, qui verrouille le compte. Aucun
           vieillissement. Le fichier reste à root, `0640` ou `0600` selon l'image. Une entrée existante n'est jamais
           modifiée.
         Puis `/etc/sudoers.d/cl-user` : `<nom> ALL=(ALL) NOPASSWD: ALL`, `0440`, root, sans suivre de lien, vérifié par
         `visudo -cf` s'il existe. Le nom lu dans l'image est validé (`^[a-z_][a-z0-9_.-]{0,31}$`) avant d'être écrit :
         nom refusé ou `visudo` en échec → refus nommé « sudo inutilisable dans l'image ». **[NEW LOT-2, cycle 2]** Après
         l'écriture du sudoers, le démarrage vérifie `sudo -n true` **sous l'uid** ; un échec donne le même refus nommé
         et aucun `ready`. Le launcher affiche la phase (« installation des outils… ») ;
       - **[CHANGED #NEW-B, LOT-2 v7.1.1]** journal unique `/var/log/cl-install.log` (outils requis dont gh ; puis paquets
         et `setup` de l'utilisateur **[#NEW-C]**), ouvert par root hors volume, **borné** (fin de 1 Mio gardée à chaque
         démarrage) : la sortie des gestionnaires de paquets n'est plus jetée. **[CHANGED LOT-2, cycle 2]** En `0600`
         pendant l'installation. À la fin, les identifiants d'URL sont masqués (`://user:pass@` → `://***@`). Le journal
         passe ensuite en `0644`, **lisible par l'uid du traitement**. Remplace `/var/log/cl-gh-install.log` (root seul, illisible pour
         l'utilisateur à qui le bandeau le désignait) ;
       - **[CHANGED #318, v7.1.1 — P1 tranché au GATE 2]** les marqueurs du démarrage (`ready`, `tools-missing`,
         `gh-install-tried`) sont **liés au conteneur** (pas au projet), jamais communs aux projets d'un même volume :
         dossier `CL_MARK=/var/lib/claude-launcher/` du système de fichiers du conteneur (hors volume ; créé par le
         bootstrap root, donné à l'uid du traitement, écrit sous cet uid — jamais une écriture root qui suit un lien). Sous
         k8s c'était déjà le cas (`/space` n'y est pas un volume) ; sous docker/podman, `/space` est le volume entier,
         d'où le partage corrigé ici. Conteneur créé avant la v7.1.1 (sans label `cl.boot` ; `2` à `5` lisent le nouveau chemin) : le launcher lit encore
         l'ancien chemin `/space/.claude-launcher/` (comportement inchangé jusqu'à sa recréation). Les marqueurs des hooks
         `setup-<empreinte>` et le verrou `hooks.lock` suivent la même règle (P5 retenu) : un `setup` est donc rejoué
         une fois par conteneur (recréation comprise) ;
    **[NEW #NEW-C — décision de l'utilisateur du 2026-12-02 (amendements 1-2), LOT-4 v7.1.1 (P3)] L'environnement
    du projet fait partie du démarrage** : « prêt » n'est posé qu'une fois les outils, gh, les **paquets** puis le
    **`setup`** terminés ; l'ouverture n'a plus rien à rattraper ensuite (seul `on_start` reste par session). Numérotation
    de la page d'état des lieux : son étape 5 = étape 4 ci-dessus, son « 5 bis » = étapes 4 bis et 4 ter ci-dessous.
    Source : l'**environnement effectif** (fusion §7 bis : commun → template → projet), calculé par le launcher **après
    l'approbation** (§6 bis) et transmis dans la **définition du conteneur** — jamais lu par le script dans le volume
    (le script ne sait ni lire le YAML ni vérifier l'approbation scellée : un `env.yaml` cloné non approuvé n'atteint
    jamais le conteneur). Variables du conteneur : `CL_PKGS` (**une seule liste**, entrées `[gestionnaire:]nom` canoniques séparées par une
    espace, §7 bis « Format des paquets »),
    `CL_SETUP` (commandes fusionnées, base64, 32 Kio au plus avant encodage), `CL_WATCH` (chemins `watch`),
    **[CHANGED #335, LOT-6.2 — deux groupes, voir « Groupes Commun / Projet » ci-dessous]** : `CL_PKGS_COMMON` (paquets
    du groupe **commun**) et `CL_PKGS` (paquets du groupe **projet**, sans ceux déjà dans `CL_PKGS_COMMON`) ;
    `CL_SETUP_COMMON` (setup commun, base64) et `CL_SETUP` (setup du projet, base64) ; 32 Kio au plus pour les deux
    setups réunis, avant encodage ;
    `CL_TIMEOUT_PACKAGES`, `CL_TIMEOUT_SETUP`, `CL_TIMEOUT_SETUP_COMMAND` (délais effectifs, P6) ; empreinte
    `cl.env=<16 hex>` (annotation k8s / label docker : empreinte à la création, informative). **Transport [CHANGED #328, LOT-4 :
    réalisé ainsi]** : l'environnement du projet n'est connu qu'une fois les fichiers du projet lus dans le conteneur et
    l'approbation vérifiée ; le launcher le dépose donc par un exec **sous l'uid** (stdin) dans `<dossier des marqueurs>/env`,
    que le script attend (phase `env`, après gh et sudo) puis **lit sans l'exécuter** (liste fermée de noms, chaque valeur
    revalidée). Même canal pour k8s et docker/podman : jamais dans un `argv`, un spec, un label ni un `docker inspect` ;
    plus de `--env-file`. Le conteneur lancé par le launcher porte `DISABLE_AUTOUPDATER=1` (liste fermée existante) : c'est
    ce qui active l'attente. Un test fige ce couplage : la variable dans les deux définitions (k8s, docker/podman) **et**
    l'attente dans le script. Retirer la variable de la liste fermée sans changer le script ferait sauter les paquets et
    le `setup` sans erreur. Le script retire le fichier `env` d'un démarrage précédent **avant** d'annoncer la phase,
    puis attend **sans délai** (voir « Environnement du projet changé », démarrage hors ouverture). Le fichier est écrit
    sous l'uid : le root le lit ligne à ligne, ne garde que les noms de la liste fermée, revalide chaque valeur et ne
    l'exécute jamais. Cela ne donne rien de plus que le `sudo` de l'uid (§8). L'empreinte réelle du démarrage joué est le marqueur `env-fp` (sous l'uid), comparé à l'ouverture ;
    `userBootVersion` passe à `4` (le script change : conteneurs antérieurs mis à niveau par le flux #327).
    4 bis. **paquets de l'utilisateur, en root** (après gh) :
       - chaque mot de `CL_PKGS` est **revalidé par le script** (même expression que §7 bis, `set -f`, sans expansion) ;
         un mot refusé n'est jamais passé au gestionnaire ; le préfixe est résolu : `yum:` / `microdnf:` → `dnf:` ; une
         entrée **sans préfixe** ou dont le préfixe est le gestionnaire de l'image (`apt-get` → `apt`, `apk`,
         `dnf`/`yum`/`microdnf` → `dnf`) est gardée, **sans son préfixe** ; une entrée d'un autre gestionnaire est
         ignorée (ligne au journal) ; les noms gardés sont dédoublonnés ;
       - paquets déjà présents (`dpkg -s` / `apk info -e` / `rpm -q`) : rien n'est fait ;
       - une transaction, puis paquet par paquet si elle échoue (le journal nomme chaque paquet en échec) ;
         `apt` avec `--no-install-recommends` et un `policy-rc.d` qui refuse le démarrage de services pendant
         l'installation (retiré ensuite) ;
       - dépôts **configurés dans l'image** seulement : aucun ajout de dépôt, de clé, d'URL, de chemin ni de `.deb` ;
       - délai `timeouts.packages` (défaut 300 s, réglable, §7 bis, P6) pour l'ensemble ;
       - échec (**bloquant**, P4 décidé) : refus nommé « paquets non installés : `<liste>` — voir
         `/var/log/cl-install.log` ; corrige la liste (Mes paramètres › Conteneurs ou env.yaml du projet) ou rouvre le
         projet pour réessayer », `ready` non posé, projet **conservé arrêté** (#302), cause affichée (#309) ;
       - **dernière étape root du démarrage** : après elle, plus aucune action root ne lit un fichier que le `setup`
         ou la session ont pu modifier.
    4 ter. **`setup`, sous l'uid du traitement** (après les paquets, dans le dossier du projet) :
       - lancé par `setpriv` (même abandon de privilèges qu'à l'étape 7), environnement **propre** (`HOME`,
         `CLAUDE_CONFIG_DIR`, `XDG_CONFIG_HOME`, `LANG`, `PATH` seulement : ni `CL_*`, ni jeton — aucun jeton n'est
         jamais dans le `pid1`, §8 ; `sudo` ne les ajoute pas), descripteurs fermés sauf le journal (ajout seul) ;
       - **root dans `setup` : par `sudo`** (P5', §8 « Risque accepté : sudo ») — `setpriv` **sans** `--no-new-privs` ;
         une commande qui exige root écrit `sudo <commande>` (ex. `sudo apt-get install -y …`, `sudo tee /etc/…`) ;
       - une commande par ligne, dans l'ordre, `sh -c` ; délais `timeouts.setup_command` (défaut 300 s) par commande et
         `timeouts.setup` (défaut 900 s) pour l'ensemble, **réglables** (§7 bis, P6) ; la première commande en échec
         arrête la suite ;
         **[CHANGED v8.2.4, #437 — `cl.boot` 7]** : une **étape** par élément (chaîne d'une ou plusieurs lignes, ou objet
         `{name, run}`), exécutée par `bash -e -c` (repli `sh -e -c`) dans le dossier du projet ; `timeouts.setup_command`
         par étape ; `CL_SETUP` / `CL_SETUP_COMMON` transmettent une étape par jeton ; empreintes inchangées pour un
         environnement à chaînes seules ; échec « setup en échec : `<libellé>` — `<commande>` (code `<n>`) » ; progression
         `setup <i>/<n>` par étape — `contracts/env-steps.md` (remplace les mentions « ligne par ligne » de ce contrat) ;
       - **une fois par conteneur et par empreinte** : marqueur `setup-<empreinte>` (dossier des marqueurs du
         conteneur, sous l'uid) ; empreinte = `CL_SETUP` + contenu des fichiers `CL_WATCH` (lus sous l'uid). Rejoué à
         chaque nouveau conteneur ou pod (recréation, k8s : chaque démarrage, le système de fichiers du pod étant neuf) :
         un `setup` doit être **idempotent** ;
       - échec : refus nommé « setup en échec : `<commande>` (code `<n>`) — voir `/var/log/cl-install.log` ; le projet
         est conservé arrêté ; corrige le setup ou rouvre pour réessayer », `ready` non posé, projet conservé arrêté
         (#302), cause affichée (#309) ;
       - progression : marqueur `phase` (sous l'uid) — `tools` (gh inclus, #359), `packages`, `setup <i>/<n>` — rafraîchi à
         chaque étape ; le launcher l'affiche (« installation des paquets… », « setup 2/5 : `<commande>` »).
    **Groupes Commun / Projet [CHANGED #335, LOT-6.2 — maquette M1 retenue `project_open__progression_phases`, GATE 2
    du 2026-12-06 ; `cl.boot` `5` → `6`]** :
       - **origine** : groupe **commun** = étapes du launcher (`withLauncher`) + commun de l'utilisateur (Mes paramètres ›
         Conteneurs) ; groupe **projet** = `env-template.yaml` + `env.yaml` du projet. Le launcher calcule les deux
         groupes (il connaît l'origine de chaque entrée) ; un paquet présent dans les deux reste dans le groupe commun ;
       - **ordre d'exécution** (remplace « tous les paquets avant tout setup », §7 bis) : outils (`tools`) → `sudo` →
         phase `env` → paquets communs (`pkgs-common`, root) → setup commun (`setup-common <i>/<n>`, uid) → paquets du
         projet (`packages`, root) → setup du projet (`setup <i>/<n>`, uid) → `ready`. Un groupe vide est sauté (aucune
         phase écrite). Les règles des étapes 4 bis et 4 ter s'appliquent **à chaque groupe** (revalidation, transaction
         puis repli paquet par paquet, `sudo`, environnement propre, première commande en échec qui arrête tout) ; l'index
         du gestionnaire n'est mis à jour qu'une fois par démarrage ;
       - **délais** : `timeouts.packages` vaut pour les deux transactions réunies, `timeouts.setup` pour les deux setups
         réunis, `timeouts.setup_command` par commande ; plafond d'attente du launcher inchangé ;
       - **« une fois par empreinte », par groupe** : marqueurs `setup-common-<empreinte commune>` (empreinte =
         `CL_SETUP_COMMON`) et `setup-<empreinte projet>` (empreinte = `CL_SETUP_COMMON` + `CL_SETUP` + fichiers
         `CL_WATCH`) : un changement du setup commun rejoue les deux groupes ; un changement du projet ne rejoue que le
         groupe projet ;
       - **échecs** : messages inchangés (« paquets non installés : … », « setup en échec : `<commande>` (code `<n>`) … »),
         projet conservé arrêté (#302), cause affichée (#309) ;
       - **Progression affichée** (terminal de l'onglet pendant « Ouvrir », et `newJob.steps[].phase` de la création,
         `desktop-dispatch.md` v7.1.1) :
         - en-tête `⬡ <catégorie>/<nom> — <backend>` (inchangé), puis le titre **`Commun`** (« (socle et Mes paramètres ›
           Conteneurs) ») avant la première phase commune et le titre **`Projet`** (« <catégorie>/<nom>
           (env-template.yaml + env.yaml) ») avant la première phase du projet ; un groupe sans phase n'a pas de titre ;
         - une ligne par phase observée : `tools` « installation des outils (tmux, git, curl, sudo, gh)… », `sudo`
           « configuration de sudo… », `env` « transmission de l'environnement… », `pkgs-common` « paquets communs (<n>) :
           <noms>… », `setup-common i/n` « setup commun <i>/<n> : <commande>… », `packages` « paquets du projet (<n>) :
           <noms>… », `setup i/n` « setup du projet <i>/<n> : <commande>… » ; `<noms>` et `<commande>` viennent de
           l'environnement **transmis par le launcher** (jamais lus dans le conteneur), filtrés comme une cause d'arrêt
           (`SanitizeFailText` : contrôles C0/C1, bidi, balises) et coupés à 60 caractères (« … ») ;
         - la ligne en cours est réécrite sur place (`\r` + effacement de ligne) avec le temps écoulé (« ◌ 12 s », jaune),
           puis fermée par **`✓`** (vert, SGR 32) ou **`✗`** (rouge, SGR 31) suivi de la durée, au changement de phase, à
           « prêt », à la phase `env` rendue à l'appelant, au refus, au délai ou à l'annulation ; une ligne ouverte est
           toujours fermée avant tout autre texte écrit dans le terminal ; aucune autre séquence ANSI que SGR 0/1/2/31/32/33
           et l'effacement de ligne ;
         - les lignes « … démarrage du conteneur en cours (<n> s) » disparaissent ;
         - **conteneur `cl.boot` = `5`** (ancienne définition, encore en marche) : phases `packages` / `setup i/n` sur
           l'environnement fusionné, affichées sans titre de groupe (« paquets… », « setup <i>/<n> : <commande>… »).
         - **version `cl.boot` illisible ou absente** (lecture impossible, valeur non numérique) : traitée comme un ancien
           conteneur — l'environnement est livré **fusionné** dans `CL_PKGS` / `CL_SETUP` (le script courant lit aussi ces
           variables), jamais perdu en silence ; au pire les éléments communs s'affichent dans le groupe « Projet ».
         - **détail des phases affichées** (`phaseDetail`) : les secrets sont masqués avant la coupe à 60 caractères
           (identifiants d'URL, `Bearer`/`Basic`, `NOM=valeur`, options longues `--password` / `--token` / `--secret`…).
           **Limite connue (mineur 21)** : les options courtes (`-u`, `-p`, `--user` sans valeur secrète reconnaissable)
           ne sont **pas** masquées — une commande de setup ne doit pas porter de secret en argument ; passer par une
           variable d'environnement (masquée par son nom) ou un fichier.
       - **Liste à coches [NEW v8.5.0, #466 — maquette M1 `project_open__progression_coches` retenue A, GATE 2 du 2026-12-29]** :
         complète la « Progression affichée » ci-dessus ; **ni le script de démarrage ni `cl.boot` ne changent**
         (transaction des paquets inchangée, une par groupe).
         - **éléments** : par groupe, les **paquets** et les **étapes de setup** ; états `todo` ○ (en attente),
           `running` ◌ (en cours, jaune), `done` ✓ (vert), `failed` ✗ (rouge) ;
         - **liste affichable des paquets** (calculée par le launcher depuis l'environnement **transmis**, jamais lue dans
           le conteneur) : même filtrage que **le script** (`userEnvPkgsTpl`, qui fait foi) — préfixes acceptés `apt:` `apk:` `dnf:`
           `zypper:` `yum:` `microdnf:` (`yum:`/`microdnf:` → `dnf:`), tout autre préfixe refusé, **`apt-get:` compris**, nom revalidé (`^[A-Za-z0-9]([A-Za-z0-9+._-]{0,98}[A-Za-z0-9+])?$`, ni
           `.deb`/`.rpm`/`.apk`), dédoublonné, 64 au plus par groupe ; entrée d'un **autre gestionnaire** que celui de
           l'image, ou entrée refusée : **masquée** (P2) — ni affichée, ni comptée, ni sondée une fois le gestionnaire connu (le journal
           `/var/log/cl-install.log` la cite) ; noms affichés filtrés par `phaseDetail` ;
           **transitoire** : le gestionnaire de l'image n'est connu qu'à la **première sonde** (première phase de paquets) ;
           avant, une entrée à préfixe de gestionnaire valide (ex. `apk:foo`) est affichée ○ comme les autres, puis retirée
           de la liste (et de `items`) dès que la sonde donne le gestionnaire si ce n'est pas le sien (la première sonde
           porte les noms de toutes les entrées valides ; le résultat d'une entrée retirée est ignoré) ; `pm none` : toute
           entrée préfixée est retirée, seules les entrées sans préfixe restent (comme le script, qui ignore alors tout
           préfixe) ; une sonde en échec laisse la liste inchangée jusqu'à la suivante ;
         - **sonde** (pendant les phases `pkgs-common` / `packages` seulement) : **un exec par tour** de lecture de phase
           (toutes les 3 s, P3),
           sous l'uid (jamais root), argv `sh -c '<script constant>' cl-probe <noms…>` — script constant du launcher,
           seuls les noms de la liste affichable (déjà revalidés) en arguments positionnels, jamais d'autre valeur ;
           le script détecte le gestionnaire comme le démarrage (`apt-get` → `apt`, `apk`, `dnf`) puis écrit
           `pm <apt|apk|dnf|none>` et une ligne `<nom> <0|1>` par nom : `apt` = `dpkg-query -W -f='${Status}'` égal à
           `install ok installed` (un paquet seulement `unpacked` / `half-configured` reste ◌), `apk` = `apk info -e`,
           `dnf` = `rpm -q` ; sortie bornée (8 Kio), délai `userReadTimeout`, ligne d'un nom non envoyé ignorée ; un
           exec en échec ne change aucun état et n'est jamais une erreur de l'ouverture ;
         - **déduction des états** : à l'entrée d'une phase de paquets, sondé installé → ✓ (« déjà présent »), sinon ◌
           (une seule transaction : tous en cours ensemble) ; groupes non commencés → ○ ; chaque sonde passe à ✓ les
           paquets installés ; **toute phase suivante observée ou « prêt »** ⇒ éléments antérieurs encore ◌ / ○ → ✓ (le
           script n'avance qu'après succès ; un groupe sauté car déjà fait est ainsi coché) ; **refus** pendant une phase
           de paquets ⇒ une dernière sonde, puis non installé → ✗ ; les noms cités par le refus (« paquets non
           installés : … », « paquets introuvables … : … ») ne marquent ✗ que s'ils sont dans la liste affichable ;
           gestionnaire `none` ou sonde impossible : ◌ jusqu'à la fin de la phase, puis déduction ;
         - **setup** : **toutes** les étapes du groupe listées dès l'envoi de l'environnement (libellés `VisibleSteps`,
           `cl.boot` ≥ 7 ; lignes `StepsFlatLines` pour `cl.boot` 6), coches déduites du marqueur `setup[-common] i/n` :
           avant `i` ✓, `i` ◌, après ○ ; refus pendant l'étape `i` → `i` ✗, suivantes ○ ;
         - **`cl.boot` = 5 / illisible** : une seule liste sans titre de groupe (environnement fusionné), mêmes règles ;
         - **rendu (proposition A retenue)** — terminal de l'onglet et `newJob.steps[].items` (`desktop-dispatch.md` v8.5.0) :
           - **plan complet** dès l'envoi de l'environnement : toutes les phases, tous les paquets et toutes les étapes de
             setup des deux groupes (titres Commun / Projet inchangés), cochés au fur et à mesure ;
           - **paquets en colonnes** (ordre par colonne) : largeur de colonne `w` = plus long nom du groupe (28 au plus) + 4 ;
             colonnes = `(largeur − 3) / w`, au moins 1, **sans plafond** (P1', GATE 2) ; nom plus long que la colonne coupé (« … »), jamais renvoyé à
             la ligne ; une seule colonne possible → 1 colonne de la largeur du terminal ; **étapes de setup** : une par
             ligne, libellé coupé à la largeur (60 caractères au plus, `phaseDetail`) ;
           - **zone redessinée** = de la phase en cours à la fin du plan (phases terminées figées au-dessus), hauteur
             bornée à `lignes − 4` ; au-delà, replis successifs : (1) phases à venir en une ligne « ○ <phase> 0/<n> (<n>
             étapes|paquets) », (2) paquets ✓ de la phase en cours en « ✓ <N> installés », (3) paquets ◌ coupés par
             « … et <N> autres ◌ » ; un ✗ n'est jamais replié ;
           - taille : celle du terminal de l'onglet (colonnes × lignes), à défaut 80 × 24 ;
           - séquences ANSI : SGR 0/1/2/31/32/33, effacement de ligne et **remontée du curseur `ESC[<n>A`**, `n` ≤ hauteur
             de la zone redessinée ; la zone est toujours fermée (redessinée une dernière fois puis curseur sous elle)
             avant tout autre texte écrit dans le terminal.
       - **mise à niveau `5` → `6` sans question** : le script ne change que l'ordre et l'affichage ; un conteneur en marche
         garde sa définition jusqu'à son prochain démarrage ; un conteneur arrêté est mis à la définition courante avant
         d'être démarré (flux de mise à niveau #327).
    5. **« prêt »** : marqueur `ready` (dossier ci-dessus). Le launcher l'attend **360 s au plus** (`userReadyWait`,
       **[CHANGED #304]** : 60 s stockage + 120 s outils (gh inclus, #359) + marge (marge de repli de 90 s : le repli paquet par paquet rejoue l'index une seule fois et est borné à 90 s au total) ;
       **[NEW #NEW-C]** avec paquets et `setup` : l'attente suit le marqueur `phase` — elle dure tant que
       la phase change ou que son délai n'est pas écoulé, plafond = 60 (stockage) + 120 (outils, gh inclus) + 90 (marge de repli) +
       `timeouts.packages` + `timeouts.setup` + 60 de marge, soit **1 530 s** avec les défauts ; les délais effectifs sont
       connus du launcher, qui construit la définition, P6) ;
       l'attente est **annulable** (#319) : l'annulation de la création y met fin en moins de 2 s, puis la règle #302
       (abandon par l'utilisateur) s'applique. Ensuite, si
       le marqueur `tools-missing` existe (**[CHANGED LOT-2, cycle 2]** seuls `tmux`, `git`, `curl`, `gh`, `sudo` et
       `gh:norepo` y sont affichés ; tout autre mot du marqueur est ignoré) : refus nommé « outils manquants dans le
       conteneur : … — installation
       échouée (dépôts de la distribution injoignables ?) : le projet est conservé arrêté ; rouvre-le pour réessayer » ;
       **[NEW #304, P2]** variante `gh:norepo` : « gh n'est pas disponible dans les dépôts de l'image `<image>` (ex. Alpine
       sans le dépôt community, anciennes distributions) : le projet ne peut pas s'ouvrir sans gh. Choisis une image dont
       les dépôts proposent gh, ou qui le contient déjà (Mes paramètres › Images, puis l'image du projet) ; le projet est
       conservé arrêté » (#302
       ci-dessous). **Image générique** (décision de l'utilisateur, #308 non retenue) : aucune image avec les outils
       préinstallés n'est recommandée ; les outils sont installés au besoin par le bootstrap ;
    6. ~~`gh` après « prêt », en arrière-plan~~ **[REMOVED #304, LOT-2 v7.1.1 — décision E1]** : l'installation en
       arrière-plan après « prêt » est supprimée (l'ouverture testait `gh` pendant son installation : premier terminal
       sans `gh` ni `setup-git`, cause du refus de #304). gh est installé à l'étape 4 ;
    7. le `pid1` attend, sous l'uid du traitement.
    **[CHANGED #NEW-B, LOT-2 v7.1.1 — E6]** Les variables `CL_*` lues par le script (`CL_MARK`, `CL_FOREIGN_TIMEOUT`,
    `CL_PKG_TIMEOUT`, `CL_PKG_TIMEOUT_GH`, `ROOTU` ; `CL_GH_TRIED`, `CL_GH_RETRY` retirées avec le marqueur gh) sont des
    **crochets de test internes** : le launcher ne les pose jamais dans un conteneur et elles ne sont pas réglables par
    l'utilisateur ni par l'admin. Seules exceptions : `CL_PKGS` (paquets de l'utilisateur, une seule liste, §7 bis), `CL_SETUP`, `CL_WATCH`, `CL_TIMEOUT_*` **[NEW #NEW-C]**, `CL_PKGS_COMMON`, `CL_SETUP_COMMON` **[NEW #335]**, retirées de l'environnement du `pid1` avant
    l'`exec setpriv` final.
    `setpriv --reuid=<uid> --regid=<gid> --clear-groups --inh-caps=-all` (sans `--bounding-set` : le réduire exige
    `CAP_SETPCAP`, absente des cinq capacités ; le conteneur est déjà en `drop ALL` + cinq, le passage de l'uid 0 à l'uid du
    traitement vide les capacités permises et effectives). **[CHANGED #NEW-D LOT-2, P5']** `--no-new-privs` est retiré :
    il interdisait tout regain, y compris par `sudo` ; le regain de root se fait désormais **seulement** par `sudo`
    (§8 « Risque accepté : sudo »).
    claude est installé par l'utilisateur du traitement dans `$HOME` (`/space/.claude/home`, installeur natif, sans
    root) : il survit à la recréation du conteneur et se met à jour seul.
  - **Traitement standard** (sessions claude, serveur tmux, terminaux, lectures git/état/fichiers, `/files`) : toujours sous
    l'uid du traitement. Chaque `exec` du launcher passe par `setpriv` (k8s) ou `docker exec --user=<uid>:<gid>`
    (docker/podman) ; jamais un `exec` en root. **[CHANGED #NEW-D LOT-2, P5']** `sudo` est installé et utilisable sans
    mot de passe par l'uid (§8 « Risque accepté : sudo ») : la session n'est **jamais root par défaut**, root s'obtient
    à la demande par `sudo`.
  - **k8s** : `securityContext` du conteneur fixé par le launcher : `runAsUser: 0` (bootstrap), `runAsNonRoot` **non posé**,
    `allowPrivilegeEscalation: true` **[CHANGED #NEW-D LOT-2, P5' — était `false`]**, `seccompProfile: RuntimeDefault`, `capabilities.drop: [ALL]` puis
    `add: [CHOWN, DAC_OVERRIDE, FOWNER, SETUID, SETGID]` (paquets, `setpriv` ; justifiés), `privileged: false`. Ces
    capacités ne sont plus présentes dans le processus de session (permitted/effective vidées par le changement d'uid ; `sudo` les rend). **PSA requise : `baseline`** (qui admet
    `allowPrivilegeEscalation: true`)
    (le profil `restricted` refuse root) ; namespace en `restricted` → refus nommé « le namespace impose le profil
    restricted : le démarrage d'un projet exige baseline ».
    **[CHANGED v8.2.4, #436]** Le profil de droits de l'identité (`container-security.md` §5) ajoute ses capacités à `add`,
    pose `seccompProfile` et, si besoin, l'AppArmor `Unconfined` ; annotation `cl.sec`. PSA requise : `baseline` pour la base,
    `privileged` dès qu'une capacité ou un confinement le demande (`container-security.md` §2.3, §7.4).
  - **docker/podman** : `--cap-drop=ALL`, `--cap-add=CHOWN,DAC_OVERRIDE,FOWNER,SETUID,SETGID`,
    **sans** `--security-opt=no-new-privileges` **[CHANGED #NEW-D LOT-2, P5' — était posé]**, conteneur démarré en root
    pour le bootstrap ; `exec` avec `--user=<uid>:<gid>`.
    **[CHANGED v8.2.4, #436]** Profil de droits de l'identité : `--cap-add` en plus (liste blanche), `--security-opt=seccomp=unconfined`,
    `apparmor=unconfined`, `label=disable` selon le profil, label `cl.sec` (`container-security.md` §6).
  - `HOME=/space/.claude/home`, `CLAUDE_CONFIG_DIR=/space/.claude`, `XDG_CONFIG_HOME=/space/.claude/home/.config`.
  - **Stockage (P29, P30 tranchée)** : au premier démarrage, le **bootstrap, déjà root**, donne le stockage à l'uid du
    traitement : `chown -R <uid>:<gid>` de `/space` (docker/podman) ou du `subPath` monté (k8s), **une seule fois**. Aucune
    étape root ajoutée (pas d'initContainer de chown, pas de conteneur ponctuel `--user 0`).
    - Idempotence : marqueur `/space/.claude/.cl-owner` (dans le volume `.claude`, persistant sous k8s) (`<uid>:<gid>`, écrit après le chown). Marqueur présent → aucun `chown -R`
      (seul le dossier `/space` lui-même est re-donné, sans récursion, quand son propriétaire a changé : nouveau pod k8s) ; uid du projet changé (M4) → nouveau chown, marqueur mis à jour.
    - Le chown ne suit pas les liens symboliques (`chown -R -h` sans `-L`) et ne sort pas de `/space`.
    - **[NEW I1]** Jamais de `chown -R` sur un stockage **existant non vide d'un autre uid** : sans marqueur, s'il existe sous `/space` un fichier (hors dossiers et hors `.claude-launcher`) qui n'appartient pas à l'uid du traitement,
      le démarrage est **refusé** (refus nommé, `exit 1`, aucun changement de propriétaire) avec le remède `run_as: {uid: <propriétaire>, gid: <groupe>}` (partage avec un autre uid) ou le `chown` à faire soi-même (propriétaire root).
      Un stockage vide, déjà géré (marqueur) ou à l'uid du traitement n'est pas concerné.
    - **[BREAKING #313, v7.1.1 — P3 tranché au GATE 2 : refus strict]** Marqueur `.cl-owner` présent mais portant un **autre**
      `uid:gid` que celui du traitement (stockage partagé, ou `run_as` changé) : **refus nommé**, `exit 1`, **jamais de
      `chown -R`** — « Le stockage est géré pour l'utilisateur `<a>:<b>` (marqueur du launcher), pas pour `<u>:<g>` :
      déclare dans le backend `run_as: {uid: <a>, gid: <b>}` pour le partager, ou change le propriétaire toi-même
      (`chown -R <u>:<g> <dossier>`, puis supprime `.claude/.cl-owner`) ». Remplace « uid du projet changé (M4) →
      nouveau chown » ci-dessus. Marqueur illisible ou mal formé : traité comme absent (contrôle I1 complet).
    - **[CHANGED #314, v7.1.1 — P4 tranché au GATE 2]** Contrôle I1 **borné** : `find … -print -quit` (arrêt au
      premier fichier étranger) sous `timeout ${CL_FOREIGN_TIMEOUT:-60}` s (valeur non numérique ou vide → 60) ; le
      `chown -R` qui suit n'a lieu que si un élément n'appartient pas déjà à l'uid du traitement (second `find`), sous le
      même plafond. Deux dépassements distincts :
      - **`find` de contrôle expiré** : **aucun `chown -R`**, ligne nommée dans le journal (« vérification du stockage
        interrompue après 60 s (volume trop gros) : propriétaire inchangé ») ; le marqueur `.cl-owner` est posé
        **seulement dans ce cas**, et seulement si le dossier racine appartient déjà à l'uid du traitement (pas de
        nouveau parcours à chaque démarrage) ;
      - **`chown -R` interrompu** par `timeout` : ligne nommée « changement de propriétaire du stockage interrompu après
        60 s (volume trop gros) : propriétaire partiellement modifié, marqueur non posé » ; `.cl-owner` **n'est pas
        posé** (le démarrage suivant reprend le contrôle et le `chown`).
      Ces lignes ne commencent pas par « Le stockage » : elles ne sont jamais relues comme un refus (§5 bis étape 0).
      Puis le contrôle d'inscriptibilité décide (refus nommé ou démarrage). Le marqueur `ready` est donc posé dans le
      délai d'attente, quel que soit le nombre d'entrées du volume.
      - **Limite connue** : image sans commande `timeout` → ligne nommée « commande timeout absente de l'image :
        parcours du stockage non borné en durée » ; seul `-quit` borne le `find`, le `chown -R` conditionnel n'est pas
        borné en durée.
    - **[NEW #302] Pas de rollback destructif sur échec d'environnement** : si le démarrage du projet échoue pour une raison liée à l'environnement (bootstrap refusé, outils manquants, réseau/apt, droits du stockage), la création **conserve** le projet, son objet (StatefulSet / conteneur) et son dossier : l'objet est **arrêté** (k8s : 0 réplique ; docker/podman : stop — jamais de boucle de redémarrage), l'erreur nomme la cause (« outils manquants : … — le projet est conservé (arrêté) : change l'image ou rouvre-le pour réessayer »). « Ouvrir » relance le bootstrap (nouvel essai) ; un échec « outils manquants » ou « refus du bootstrap » à l'ouverture arrête aussi l'objet sans le supprimer. Seul l'abandon par l'utilisateur (annulation) ou un échec du clone / du `git init` annule et supprime ce que cet appel a créé.
    - **[NEW I2]** Un backend d'utilisateur qui désigne le PVC / volume / namespace d'un backend de l'administrateur n'est **pas refusé** : un avertissement nommé est ajouté à la déclaration (`warnings`) et au test du backend (étape « partage avec la plateforme », `warn`) ; le partage est sous la responsabilité du déclarant.
    - **Contrôle d'inscriptibilité** ensuite, sous l'uid du traitement : si `/space` n'est pas inscriptible (stockage qui
      refuse le chown, NFS `root_squash`, MooseFS sans droits…), **refus nommé** sans démarrer de session : « Le stockage
      n'est pas accessible en écriture à l'utilisateur 2000:2000 et le launcher n'a pas pu en changer le propriétaire.
      Exécute sur ton stockage : `chown -R 2000:2000 <dossier>` (procédure dans la documentation). »
- **Modification après création** :
  - k8s : patch du StatefulSet, appliqué au prochain démarrage du pod ;
  - docker/podman : `cpus`, `memory`, `pids_limit` changés **à chaud** par `docker update`, sans recréer. `shm_size` et
    `gpus` ne se changent pas sur un conteneur existant : le changement **recrée le conteneur après confirmation**
    (P27 tranché).
- **[NEW #NEW-C, CHANGED #328 LOT-4 — réalisé ainsi] Environnement du projet changé** (paquets, `setup`, `watch`,
  `timeouts` — §7 bis) : l'environnement n'est plus dans la définition du conteneur (transport par la phase `env`,
  étape 4 ci-dessus), donc **un redémarrage suffit toujours**, sans patch ni recréation. À l'ouverture, après
  l'approbation (§6 bis) et la fusion, le launcher compare l'empreinte effective (`UserEnvFingerprint`, forme
  canonique) au marqueur **`env-fp`** du conteneur (écrit par le script à la fin du `setup`). Le label ou l'annotation
  `cl.env` n'est qu'informatif (empreinte à la création) :
  - **conteneur en phase `env`** (il attend) : l'environnement lui est transmis, puis le launcher attend « prêt » dans le
    plafond calculé (§7 bis) ;
  - **conteneur prêt, `env-fp` égal** (ou absent avec un environnement vide) : rien ;
  - **conteneur prêt, `env-fp` différent ou absent** : redémarrage (k8s : suppression du pod, recréé par le StatefulSet ;
    docker/podman : `restart`), attente de la phase `env`, transmission, attente de « prêt » ;
  - **sans session** : appliqué sans question (« environnement modifié : conteneur redémarré ») ; **session existante**
    (ou illisible) : question `[o/N]` du terminal d'ouverture (§8, même forme que E2-B), défaut non ; « non » →
    ouverture sans changement, bandeau « environnement modifié non appliqué : Ferme puis Ouvre le projet » ;
  - **[NEW #328, GATE LOT-4 — décision de l'utilisateur du 2026-12-04, remplace O1] Paramétrage de l'environnement du
    projet** (réglages du projet, `env.yaml`). Décision : « démarrage sans bootstrap ni claude uniquement pour manipuler
    les fichiers » ; « le paramétrage du projet doit pouvoir être fait que projet démarré vu que le fichier doit y être
    écrit ». Même règle pour docker, podman et k8s, et pour l'admin :
    - **chemin de référence** : `<projet>/.claude-launcher/env.yaml` et `<projet>/.claude-launcher/env-template.yaml`.
      **Lecture** : `.claude-launcher/` d'abord, sinon **repli** sur la racine du projet (`<projet>/env.yaml`,
      `<projet>/env-template.yaml`, emplacement lu à tort par le code jusqu'à 7.1.1.6). **Écriture** : toujours dans
      `.claude-launcher/` ;
    - **migration à l'ouverture** : un `env.yaml` présent seulement à la racine est déplacé dans `.claude-launcher/` par
      exec sous l'uid (`mv` sans écrasement ; si les deux existent, celui de `.claude-launcher/` fait foi et la racine
      est signalée par une ligne « env.yaml à la racine ignoré : `.claude-launcher/env.yaml` fait foi »). Le contenu
      est inchangé, donc l'approbation reste valide (elle porte sur le condensé). `env-template.yaml` n'est jamais
      déplacé, car il appartient au template. Une ligne au terminal d'ouverture signale le déplacement ;
    - **éditable à tout moment, projet ouvert ou fermé** **[CHANGED v7.2.0, #363]** : lecture et écriture **par le
      compagnon de fichiers** du backend (§4 bis), par exec sous l'uid du projet (contenu par stdin, remplacement
      atomique, ≤ 64 Kio), jamais par `docker cp`. Il n'y a pas de verrou « projet ouvert » ni de lecture seule.
      Conflit de version par condensé : « env.yaml modifié depuis l'affichage : recharge », rien n'est écrit. Les
      entrées héritées du commun et du template sont montrées à part, en lecture seule (« hérité : … ») ;
    - **projet fermé** **[CHANGED v7.2.0, #363 — supersède #353, #350, #352]** :
      - **aucun démarrage** du conteneur du projet : la page Environnement lit `env.yaml` par le compagnon (« ⏳
        Lecture des fichiers du projet… » le temps d'un exec), « Enregistrer » l'écrit par le compagnon ; la ligne de
        l'arbre reste « fermé » ;
      - compagnon indisponible : cause nommée dans la boîte (« compagnon de fichiers du backend « `<b>` » : … ») avec
        un lien vers la fiche du backend, champs grisés, « Réessayer » ;
      - **image de base** (page Exécution) : éditable d'emblée, la valeur venant des labels de l'objet ;
      - **règle** (inchangée) : un projet fermé n'est **jamais démarré** par un réglage, un affichage, un sondage ou une
        lecture (P20). Le démarrage est **l'ouverture** (ou F5, §6) ;
    - **état transitoire « fichiers » [REMOVED v7.2.0, #363]** : le démarrage en mode `files` pour une action (cycle
      démarrer → lire/écrire → refermer), le signal du mode (`/etc/cl-files-only`, `CL_START_MODE=files`), le
      ramasse-miettes, l'état de ligne « ◐ lecture… / ◐ écriture… » (`filesOp`), les plafonds « une action par projet /
      2 par identité » et « Forcer la fermeture… pendant une action » sont **retirés**, remplacés par le compagnon
      (§4 bis). Migration : nettoyage unique au premier démarrage de v7.2.0 (§4 bis « Migration ») ;
    - **approbation** : un enregistrement par l'interface **re-scelle** l'approbation (§6 bis). Une modification hors de
      l'interface (terminal, git, fichier créé à la main) est soumise à l'approbation à l'ouverture suivante ;
    - **application** : à la prochaine ouverture, par les règles ci-dessus (redémarrage, `[o/N]` si une session existe).
      L'enregistrement ne redémarre rien et ne transmet rien ;
    - un fichier créé à la main (ex. `packages: [vim]` dans `.claude-launcher/env.yaml`, ou à la racine pendant la
      transition) est relu, affiché, approuvé à l'ouverture, puis appliqué ;
  - **conteneur à définition antérieure (`cl.boot` < `5`)** : il est d'abord mis à niveau par le flux #NEW-A (§8 :
    patch k8s / recréation docker). Si la mise à niveau est **refusée**, il n'y a **jamais** de seconde question ni
    de redémarrage, et le traitement dépend de la version **[CHANGED 20261204, revue addendum 5]** :
    - `cl.boot` < `4` : le script ne connaît pas la phase `env` ; l'environnement n'est **pas** appliqué. Bandeau
      « environnement du projet non appliqué : le conteneur doit d'abord être mis à niveau (Ferme puis Ouvre le
      projet) » ;
    - `cl.boot` = `4`, conteneur **en phase `env`** (il attend l'environnement, sans limite) : l'environnement est
      **déposé** comme pour un conteneur à jour (dépôt seul, ni redémarrage ni question). Le sauter laisserait le
      conteneur bloqué en phase `env`, jamais « prêt ». Bandeau de refus de la mise à niveau seulement (§8) ;
    - `cl.boot` = `4`, conteneur **déjà prêt** : rien n'est redémarré. Si l'environnement attendu diffère de celui
      appliqué (marqueur `env-fp`), bandeau « environnement modifié non appliqué : ouvre le projet après la mise à
      niveau du conteneur » ; sinon, rien. Un démarrage
    qui atteint « prêt » sans passer par la phase `env` alors qu'un environnement non vide est attendu donne ce même
    bandeau, **jamais un succès silencieux** ;
  - ce qui est perdu au redémarrage : docker/podman, rien (le système de fichiers du conteneur est gardé) ; k8s, tout
    ce qui est hors volume (pod neuf), y compris ce qu'un `sudo` de la session a installé. Le `setup` est rejoué, il
    doit être idempotent ;
  - **création** : le dépôt n'est cloné et approuvé qu'après le premier démarrage. Ce démarrage reçoit donc
    l'environnement **commun seul** ; un `env.yaml` du projet, une fois approuvé, est appliqué par un redémarrage sans
    question avant la première session ;
  - **démarrage hors ouverture** (pod replanifié par k8s, redémarrage du démon docker) : le conteneur reste en phase
    `env`, sans délai, et n'est **jamais** « prêt » sans environnement. La prochaine ouverture le trouve en phase `env` et lui transmet
    l'environnement ;
  - **conteneur créé avant #NEW-C** : `cl.boot` < `4`, donc mise à niveau #NEW-A (P7). L'ancien chemin « `setup` par
    exec à l'ouverture » est supprimé.
- **Recréation d'un conteneur (P27)** :
  - **Confirmation explicite** : la boîte de dialogue liste ce qui est **perdu** (tout ce qui a été installé ou modifié dans
    le conteneur hors du volume : paquets, fichiers hors `/space`) et ce qui est **gardé** (dossier du projet, `.claude`,
    état et approbation sous `.claude-launcher/`, tous dans le volume).
  - **Session claude en cours ou terminal ouvert** : la confirmation annonce que le projet sera d'abord fermé (comme
    « Fermer ») ; sans confirmation, rien ne change.
  - **Verrou par projet** (une seule recréation à la fois, la seconde est refusée nommément). La confirmation porte un
    jeton à usage unique lié au projet et aux options demandées.
  - **Déroulé, avec retour arrière** :
    1. arrêt du conteneur ;
    2. renommage en `<nom>-old-<ns>-<aléa>` et étiquetage `cl.recreate-of=<nom>`, `cl.state=old` ;
    3. création du nouveau conteneur (mêmes labels, nouvelles options, même volume) puis démarrage ;
    4. suppression de l'ancien seulement après démarrage **et** `inspect` du nouveau (labels, image, montage `/space`) ;
    5. échec → suppression du nouveau, ancien renommé et redémarré s'il tournait, erreur nommée.
  - La sauvegarde est **identifiée par ses labels, jamais par un motif de nom** ; la découverte exclut `cl.state=old`.
    Reprise après un arrêt brutal : ancienne présente et nominale absente → restaurée ; les deux présentes → rien n'est
    supprimé, « doublon » signalé.
  - Le volume n'est jamais touché : `docker rm` **sans `-v`**, aucune commande `volume`. Le sondage ne relance ni ne crée
    rien pendant une recréation. Audit `project.recreate` (options changées, résultat, sans contenu).
  - k8s : rien de tel. Un changement d'options patche le StatefulSet, et le pod est recréé à son prochain démarrage (un pod k8s ne garde
    jamais ses installations hors volume).

## 6. Projet arrêté **[NEW]** (P9, principe P18)

**Seul l'état est conservé, et il est conservé sur le backend**, jamais dans le launcher.

| Information | Projet arrêté | Projet en marche (exec, comme aujourd'hui) |
|---|---|---|
| Nom, catégorie, backend, état, image, dépôt, création | labels de l'objet | idem |
| Git (branche, modifié, en avance/retard, dernier commit), template, team | **dernier état connu + date**, lu **sans démarrer** : k8s → annotation `cl.meta` du StatefulSet (lisible à 0 réplique) ; docker/podman → fichier `.claude-launcher/state.json` du projet, dans le volume, lu **par le compagnon** (§4 bis, **[CHANGED v7.2.0]** ; auparavant `docker cp` du conteneur arrêté) | en direct, toutes les 30 s ; état réécrit à chaque lecture et avant l'arrêt |
| Milestones GitHub | API GitHub à partir de `cl.repo` | idem |
| Attention, sessions en attente | aucune | en direct |
| Consommation claude.ai du backend | inconnue | lue dans un conteneur en marche de ce backend |
| Réglages du projet (`env.yaml`), vérification et suppression (#344) **[CHANGED 20261204]** | **[CHANGED v7.2.0]** lus et écrits par le **compagnon de fichiers** du backend (§4 bis), **sans démarrer** le projet ; la ligne reste « fermé » | **par le compagnon** aussi (un seul chemin, P5) |
| `/files/<login>/<cat>/<proj>/…` (LOT-4, `web-server.md`) | **`404 projet arrêté`** (aucune lecture, aucun démarrage ; le compagnon ne sert jamais `/files`) | flux `exec cat` / `tar`, règles `sensitiveRel` appliquées par le launcher, liens résolus dans le conteneur (`realpath`) |

- **Où est écrit le dernier état** (par le launcher, jamais par le projet) :
  - k8s : annotation `cl.meta` du StatefulSet (patch par l'API ; le pod n'a pas de jeton de ServiceAccount, il ne peut
    pas l'écrire) ;
  - docker/podman : fichier `<projet>/.claude-launcher/state.json` **dans le volume** (survit à la recréation du
    conteneur), écrit à chaque lecture et avant l'arrêt, lu à l'arrêt. **[CHANGED v7.2.0, #363, P5]** écriture **et**
    lecture par le **compagnon de fichiers** (§4 bis), plus par exec dans le conteneur du projet ni par `docker cp` ;
    l'état git lui-même reste collecté dans le conteneur du projet en marche (lecture seule).
    Vérifié le 2026-11-26 sur docker 29.2.1 (srv1) : `inspect` et `cp` d'un conteneur arrêté lisent les labels, le
    système de fichiers et les volumes sans le démarrer. podman : `podman cp` et l'API archive compatible lisent aussi un
    conteneur arrêté (documentation ; à confirmer en QUALIF).
  - Pourquoi k8s diffère : un PVC ne se lit pas sans pod en marche ; l'annotation de l'objet, elle, reste lisible.
  - Le contenu est **affiché seulement**, jamais exécuté : JSON ≤ 4 Kio, schéma fixe, valeurs échappées. Le fichier
    étant dans le volume, le contenu du projet peut le modifier : au pire, un état affiché faux, sans autre effet.
- **Objet supprimé** : plus d'objet, donc plus d'état ; c'est le rôle de la **trace** (§2, §5) : projet visible en
  erreur avec « Purger ». **Backend injoignable** : ni inspect ni cp possibles, donc trace seulement (§10).
- **F5** sur un projet arrêté : démarrage (docker/podman `start` 1 à 3 s ; k8s `scale 0→1` 5 à 30 s, jusqu'à 2 min si
  l'image n'est pas en cache du nœud), relecture, le conteneur **reste en marche** (pas d'arrêt automatique).
- **Ressources d'un conteneur sans session** (image du projet au repos : `sh` + serveur tmux) : environ 5 à 20 Mio de
  mémoire, CPU nul ; en k8s, un emplacement de pod du nœud (110 par défaut) et les requêtes de `pod.resources` si
  l'utilisateur en déclare (réservées même au repos). C'est le calcul de l'utilisateur, pas de la plateforme (règle n°2).
- `cl.meta` : JSON ≤ 4 Kio (`branch`, `dirty`, `ahead`, `behind`, `head`, `tpl`, `team`, `seen`) ; jamais de contenu de
  fichier ni de secret. Exige le verbe `patch` sur `statefulsets` (déjà dans la Role requise).
- **[NEW #309, v7.1.1 — P2 (sur le backend) et M1 B tranchés au GATE 2] Cause d'un arrêt sur échec d'environnement** : champ
  `fail: {kind, msg, at}` de l'état du projet.
  - `kind` ∈ liste fermée `tools` (outils manquants), `storage` (stockage refusé : I1, `.cl-owner`, inscriptibilité),
    `privs` (abandon des privilèges), `timeout` (démarrage trop long), `other` ; `msg` = message déjà filtré
    (`ScrubMessage`) de la création / ouverture, 300 caractères au plus ; `at` = horodatage UTC.
  - Écrit par le launcher **au moment de l'arrêt** décidé par la règle #302 (création ou ouverture) : k8s → annotation
    `cl.meta` (patch, sans pod) ; docker/podman → `state.json` écrit par exec **avant** le `stop` quand le conteneur
    tourne encore (outils manquants, délai) ; conteneur déjà sorti sur un refus du bootstrap → cause relue, à
    l'affichage, dans le journal du conteneur arrêté (lignes après le dernier `cl-boot`, §5 bis étape 0 ; `docker logs`
    lit un conteneur arrêté sans le démarrer), mise en cache comme `state.json` (5 min). **[CHANGED #336, LOT-6.3]**
    cette cause relue est **datée** : `at` = `State.FinishedAt` du conteneur (`docker inspect`, même lecture bornée) ;
    date absente ou nulle → sans date, comme avant.
  - **[CHANGED #336, LOT-6.3] Filtrage** : `msg` est assaini par `SanitizeFailText` — contrôles C0, DEL, **C1
    (U+0080–U+009F)**, **bidi** (U+061C, U+200E, U+200F, U+202A–U+202E, U+2066–U+2069), **séparateurs U+2028/U+2029 et invisibles U+200B–U+200D, U+FEFF** (#365), `<`, `>` et retours remplacés par
    une espace, espaces réduites, 300 caractères au plus. La lecture de l'état (`ParseProjectState`) **refuse** les mêmes
    caractères dans toutes ses chaînes (`branch`, `head`, `tpl`, `team`, `fail.msg`) : état « illisible ».
  - **[CHANGED #336, LOT-6.3] Taille** : l'état écrit reste ≤ 4 Kio. S'il dépasse, le launcher le **réduit dans cet
    ordre** au lieu d'échouer (une cause n'est jamais perdue pour une question de taille) : `fail.msg` coupé à 120
    caractères, puis `team` vidé. Encore trop gros : écriture refusée comme avant (journal du launcher).
  - Effacé par le prochain « Ouvrir » **réussi** ; un nouvel échec le remplace. Conservé après F5 (F5 démarre le
    projet : un F5 réussi vaut ouverture réussie et l'efface) et après un redémarrage du launcher.
  - Snapshot web : la ligne du projet porte `failKind`, `failMsg`, `failAt` (affichage seulement, échappé) ; présentation
    selon la maquette M1 B (`project_tree__cause_arret`) : la ligne garde « ○ arrêté » (gris, daté) et ajoute une
    pastille orange « ⚠ <cause courte> » (forme de « ❓ en attente ») ; message complet en infobulle et sur la ligne
    « ⚠ dernier échec : … » de la carte ÉTAT. Libellés courts : `tools` « outils manquants », `storage` « stockage
    refusé », `privs` « privilèges », `timeout` « démarrage trop long », `other` « échec du démarrage ».

### « Voir le backend » : présélection du backend du projet **[CHANGED v7.2.0, #372]**

- Le lien « Voir le backend » (réglages d'un projet dont `env.yaml` est illisible, zone « Supprimer » quand le compagnon
  est indisponible, `project-delete.md` §2.2) ouvre **Mes paramètres › Backends** avec le backend **du projet**
  présélectionné.
- Identifiant : le **nom exact** du backend du projet (`envBackend` s'il est renseigné, sinon `backend`). Égalité
  stricte : ni préfixe, ni « premier de la liste ». Nom absent de la liste → aucune présélection (la sélection reste
  celle par défaut).
- La demande vaut pour **cette ouverture seulement** : elle est consommée à l'ouverture, jamais reportée sur une
  ouverture suivante, même si la fenêtre est fermée avant la fin du chargement de la liste.
- Vérifié par `ng2/ui/desktop/testdata/pj_tab343.js` (`nouveau-2` présélectionné, et non `nouveau`) et
  `pj_delete344.js` (#373, flux réel d'`openSettings`).

### Plafonds du launcher par utilisateur (D5)

- ≤ **40** processus d'exec simultanés (terminaux, lectures) et ≤ **4** flux `/files` par utilisateur ; au-delà, refus
  nommé ; compteurs libérés à la fermeture. Aucun plafond de CPU ni de mémoire sur ses backends (D6, risque accepté).

## 6 bis. Approbation de l'environnement d'un projet cloné (#215) **[CHANGED]** (P21)

- **Existant** : registre `trust.json` dans la config partagée du launcher (`core/envtrust.go:71`), hors projet. (L'annotation
  `cl.trust` de la révision 5 n'était qu'une proposition.) L'espace de l'admin et le mode poste **gardent** ce registre.
- **Utilisateurs en mode serveur** — règle : par projet, donc **dans le volume du projet**, pour k8s comme pour
  docker/podman (survit à la recréation du conteneur) : fichier `<projet>/.claude-launcher/trust.json`.
- **Sécurité : approbation scellée** — le fichier contient, pour chaque fichier d'environnement approuvé, son condensé
  SHA-256, la date, et `mac = HMAC-SHA256(clé d'approbation de l'utilisateur, uid ‖ liste triée des condensés)`.
  - La clé d'approbation (32 octets aléatoires, une par utilisateur, créée au premier besoin) est rangée dans le coffre de
    l'utilisateur **côté launcher** (`users/<uid>/vault/approval.key`) : réglage global de l'utilisateur, jamais
    envoyée au backend.
  - À l'ouverture, le launcher lit les fichiers d'environnement et `trust.json` dans le conteneur (exec), recalcule les
    condensés et le HMAC : approbation valide seulement si tout correspond ; sinon il redemande (#215 : redemandée si ces
    fichiers changent).
  - Un dépôt cloné qui embarque un `trust.json` ne peut pas le forger (pas de clé) ; du code déjà exécuté dans le conteneur
    non plus. Copier l'approbation d'un autre projet de l'utilisateur ne vaut que pour un contenu identique, donc déjà approuvé.
- **[NEW #328, GATE LOT-4] Enregistrement par l'interface = approbation** : quand l'utilisateur enregistre
  l'`env.yaml` du projet depuis les réglages du projet (§5 bis « Paramétrage de l'environnement du projet », projet
  ouvert ou fermé, par le compagnon de fichiers §4 bis), il vient d'en voir et d'en écrire le contenu. Le
  launcher **recalcule le sceau** avec le condensé du fichier **écrit** (exec distinct, juste après l'écriture) :
  - **seulement si l'ensemble lu à l'affichage était approuvé** (`env.yaml` et `env-template.yaml` : leurs condensés
    correspondent au sceau en vigueur). Sinon, `env.yaml` est écrit mais l'approbation reste **en attente** pour
    l'ensemble. Un enregistrement n'approuve donc jamais en silence un template, ni un `env.yaml` modifié hors de
    l'interface dont les réglages ne montrent pas toutes les clés. Message : « son approbation sera redemandée à la
    prochaine ouverture » ;
  - le condensé scellé est celui du contenu écrit par le launcher, jamais celui d'une relecture. Une modification
    concurrente entre l'écriture et le sceau, ou un échec du sceau, donne un sceau qui ne correspond pas : approbation
    redemandée (échec sûr) ;
  - une modification **hors de l'interface** (terminal, `git pull`, script du projet) change le condensé, donc
    l'approbation est redemandée à l'ouverture, comme avant ;
  - même règle chez l'admin (registre `trust.json` du launcher) : un enregistrement par ses réglages du projet vaut
    approbation, aux mêmes conditions ;
  - audit `env.approve` (projet, origine `ui-save`, condensés, sans contenu).
- **Limites** :
  - perte ou rotation de la clé → toutes les approbations sont redemandées (échec sûr) ;
  - le coffre étant en clair (P14 ; les jetons et `approval.key` sont chiffrés depuis la v8.1.0, §7 : une clé maîtresse hors racine est alors requise), qui lit la racine peut forger une approbation. Mais il a déjà les identifiants des
    backends ;
  - le fichier est versionnable par erreur : exclu de git (`.git/info/exclude`, comme le dossier d'attention).

### `env.yaml` d'un projet d'utilisateur (D4, T4, T5)

- **Approbation scellée** (ci-dessus), **et** l'`image` est obligatoirement autorisée :
  - LOT-3.2 : l'image d'`env.yaml` doit être **égale à l'image par défaut des projets de l'utilisateur**, sinon refus nommé
    « image non autorisée : seule l'image par défaut est admise (liste d'images : LOT-3.3) ». L'image par défaut est la
    première image proposée par la plateforme.
  - LOT-3.3 : elle doit figurer dans la liste `images:` de l'utilisateur.
  - Syntaxe de l'image validée avant tout usage (`<registre>/<nom>:<tag>` ou `@sha256:`, ≤ 255, jamais de `-` initial ni
    d'espace).
- **`env:`** **[NEW #285 cycle 3, Q3]** : table `NOM: valeur` de variables du projet, **pour l'admin comme pour
  l'utilisateur** (parité).
  - Fusion `env-template.yaml` → `env.yaml` du projet. Pour un même nom, le **projet l'emporte sur `EXTRA_ENVS`**
    (niveau projet > utilisateur > plateforme, §7 bis).
  - Validation d'`EXTRA_ENVS` : noms réservés refusés (`GH_*`, `GITHUB_*`, `GIT_CONFIG*`, `CL_*`, `HOME`, `PATH`…), `$`
    refusé, valeurs posées telles quelles.
  - Injection par le **canal unique** (§8 : `source-file` d'un fichier tmpfs `0600`), jamais dans un `argv`, le manifeste
    ou le `docker create -e`.
  - **Contenu non fiable** : un `env.yaml` ou un `env-template.yaml` vient du dépôt, parfois cloné. Pour **l'admin comme
    pour l'utilisateur** **[CHANGED, revue cycle 3]**, `env:` refuse :
    - les **noms réservés** (ci-dessus) ;
    - la **liste sensible** d'`EXTRA_ENVS` (`confDangerousEnv` : `ANTHROPIC_*`, `*_PROXY`, `LD_*`, `NODE_OPTIONS`,
      `BASH_ENV`, `PYTHON*`, `GIT_SSH*`…). Ces variables permettent d'exfiltrer des jetons ou d'exécuter du code.
    - **Seul l'`EXTRA_ENVS` de l'utilisateur** est exempté de la liste sensible : c'est son propre réglage, pas le contenu
      d'un dépôt.
  - **Valeurs qui ressemblent à un secret** → refus nommé, **sans jamais répéter la valeur**. Formes reconnues :
    `ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_`, `github_pat_`, `sk-ant-`, `AKIA` / `ASIA`, `xox…` (Slack), bloc PEM de clé
    privée, `Bearer …`.
  - **Effet d'un refus** : l'ouverture est **refusée nommément, sans démarrer de session** (« variable `<NOM>` de env.yaml :
    <raison> »). Rien n'est injecté.
  - **Approbation scellée** d'un dépôt cloné : le **résumé d'approbation** inclut les variables `env:` (nom, origine
    template ou projet, et le refus éventuel avec sa raison ; jamais la valeur d'un secret reconnu). Le **compteur de
    risque** compte les variables : jamais « 0 commande » en silence.
  - **Versionnée avec le dépôt : pas de secret.** L'aide de la ligne « Variables » le dit et renvoie vers `EXTRA_ENVS`
    pour un secret.
- `mounts` et `local` d'`env.yaml` sont **refusés** pour un utilisateur (pas de liaison hôte, pas de volume anonyme), et le
  launcher ne fait **aucun** `os.Stat` ni aucune lecture de son propre système de fichiers à partir d'une valeur du dépôt.
- MAC de l'approbation non ambigu (§6 bis) : `HMAC(clé, "cl-trust-v1" ‖ longueurs ‖ uid ‖ backend ‖ chemin du projet ‖
  pour chaque fichier trié : nom ‖ sha256)`, `hmac.Equal`, clé créée en `O_EXCL`, une seule lecture des octets hachés
  puis analysés.

## 7. Coffre de l'utilisateur **[NEW, CHANGED v8.1.0]** (P14 ; **jetons chiffrés au repos en v8.1.0**, #279)

- `users/<uid>/vault/<backend>/` **en clair**, `0700` / `0600`, comme le coffre actuel de l'admin (risque accepté
  v6.5.0) : lisible par les administrateurs du stockage partagé et dans les instantanés MooseFS.
- **[CHANGED v8.1.0]** ~~Dette assumée~~ : les **jetons** sont chiffrés au repos (ci-dessous). kubeconfig, certificats
  et clés TLS restent en clair (décision P6, risque accepté).
- **Création** : le coffre d'un nouveau backend est écrit **dans la même action** que sa déclaration (`userBackendAdd`, §3),
  tout ou rien ; ensuite, remplacement et suppression par `backendSecretSet` / `backendSecretDelete`. Un coffre orphelin
  (sans déclaration) est repris à la création ou purgé au retrait (§3) ; le retrait supprime déclaration et coffre
  ensemble.
- **Lecture du coffre** : un fichier du coffre qui est un lien symbolique, ou dont les droits dépassent `0600` (dossier
  `0700`), est **refusé** (le backend est signalé « coffre non conforme », rien n'est lancé).
- **Certificats** (CA, certificat client, certificat du kubeconfig) : avertissement s'ils sont expirés ou s'ils expirent dans
  moins de 30 jours (carte du backend et `backendTest`), sans refus.
- Écrit par l'interface (`backendSecretSet` / `backendSecretDelete`, **hors R1 pour l'utilisateur sur ses propres
  backends**, `auth.md` §4), aucune relecture sauf état et empreinte ; jamais journalisé, jamais rendu, jamais transmis au
  navigateur ; passé à `kubectl` (`--kubeconfig`) ou `docker` (`--tls*`) par **le chemin du fichier dans le coffre**, sans
  copie temporaire (décision security et revue LOT-3.1 : jamais de contenu dans `argv` ni dans l'environnement ; droits et
  absence de lien vérifiés à chaque usage).

### Chiffrement au repos des jetons **[NEW v8.1.0, #279]** (décisions P5, P6 ; maquette M6 A)

- **Liste fermée** des fichiers chiffrés, chemins relatifs à `users/<identité>/vault/` :
  - `_claude/token`, `_claude/meta.json` ;
  - `_claude/projects/<pid>/token`, `_claude/projects/<pid>/meta.json` ;
  - `_github/projects/<pid>/token`, `_github/projects/<pid>/meta.json` **[NEW v8.2.3]** ;
  - `_github/token`, `_github/meta.json` ;
  - `approval.key`.
  - Aucun autre fichier n'est chiffré ni interprété comme `CLV1`. Restent **en clair** (`0600`, inchangés) :
    `<backend>/kubeconfig`, `<backend>/{ca,cert,key}.pem` et tout secret de backend, que `kubectl` et `docker` lisent
    par chemin.
- **Clé maîtresse** : source, chemin, format et droits par mode dans `launcher-env.md` (section v8.1.0) : Secret
  Kubernetes, fichier hors racine sur le hub Linux, DPAPI sous Windows ; `CL_VAULT_KEY_FILE` prime.
- **Clé par identité** : `HKDF-SHA256(IKM = clé maîtresse, salt = "claude-launcher-ng2 vault v1", info = "identity:" +
  <identité>)` → 32 octets (`crypto/hkdf`). Un fichier copié dans le coffre d'une autre identité ne se déchiffre pas.
- **Format d'un fichier chiffré** (binaire) :

  | Octets | Contenu |
  |---|---|
  | 0–3 | `CLV1` (ASCII) |
  | 4–11 | `kid` : identifiant de la clé maîtresse (`launcher-env.md`) |
  | 12–23 | nonce de 12 octets, tiré de `crypto/rand` à **chaque** écriture |
  | 24– | texte chiffré AES-256-GCM, suivi de l'étiquette de 16 octets |

  - **AAD** = `CLV1` ‖ `kid` ‖ chemin relatif au coffre, séparateur `/` (ex. `_claude/token`). Un fichier déplacé
    dans le coffre ne se déchiffre pas.
  - Le texte clair fait 64 Kio au plus. Écriture par `WriteFileAtomic` en `0600`, sous le verrou existant du coffre.
- **Lecture** :
  - un fichier de la liste fermée qui commence par `CLV1` est déchiffré ;
  - échec (étiquette invalide, `kid` différent, clé absente) → erreur nommée « jeton illisible (clé du coffre changée
    ou fichier altéré) : ressaisis-le », jamais de repli sur le contenu brut ;
  - un fichier sans `CLV1` est lu en clair **seulement tant que le coffre n'est pas marqué chiffré** (migration en cours,
    coffre 8.0.0), puis chiffré à la migration ;
  - **coffre tenu pour chiffré** : marqueur présent **ou** un autre fichier de la liste fermée déjà `CLV1` (supprimer le
    marqueur ne rétrograde pas) ; un clair rencontré alors est refusé, avec audit `vault.plaintext.refused` (un par fichier
    et par processus, sans valeur) ; `migrate vault --encrypt` qui chiffre un tel clair avertit et audite
    `vault.plaintext.encrypted` ; la migration du démarrage ne se lance que tenant le verrou d'instance (jamais pendant
    `--decrypt`) ;
  - **marqueur** `users/<identité>/vault/.encrypted` : posé quand plus aucun fichier de la liste fermée n'est en clair
    (fin de migration, ou écriture d'un jeton), retiré par `migrate vault --decrypt`. **Marqueur présent**, un fichier de
    la liste fermée en clair est **refusé** (erreur nommée « fichier en clair dans un coffre chiffré (altéré ?) :
    ressaisis-le », audit `vault.plaintext.refused` à la migration) : sinon un écrivain du coffre remplacerait un jeton
    ou `approval.key` par un clair de son choix et l'intégrité de GCM serait neutralisée. Le démarrage ne chiffre pas un
    tel clair ; seul `migrate vault --encrypt` (décision explicite de l'administrateur) le fait. Limite : qui peut aussi
    supprimer le marqueur rétrograde le coffre ; la protection est celle des droits du coffre ;
  - **clé maîtresse absente** : la clé n'est créée (hub, poste) que **si aucun fichier chiffré n'existe** (création
    initiale) ; sinon refus nommé « clé du coffre introuvable », rien n'est écrit. Seule la **ressaisie explicite d'un
    jeton** par la personne peut remplacer une clé perdue (les jetons chiffrés par l'ancienne sont alors à ressaisir,
    avertissement journalisé). `approval.key` n'est **jamais** régénérée sans clé maîtresse ; avec une clé présente mais
    changée, elle est régénérée (les approbations se redemandent), audit `vault.approval.regenerated` ;
  - le chemin de la clé n'est jamais montré à l'utilisateur (journal du serveur seulement) ;
  - contrôles inchangés : pas de lien, droits au plus `0600`.
- **Migration** au démarrage du launcher, et par `migrate vault --encrypt` :
  - pour chaque coffre `users/*/vault/`, chaque fichier de la liste fermée encore en clair est chiffré en place, sous
    le verrou du coffre ;
  - idempotente, reprise possible après interruption, un fichier à la fois (écriture atomique) ;
  - un échec sur un fichier est journalisé et n'arrête pas le démarrage ;
  - audit `vault.migrate {identity, encrypted, failed}`, en nombres seulement.
  - **retour arrière** : `migrate vault --decrypt` n'a lieu que launcher arrêté : verrou d'instance `<config>/instance.lock`
    **et** preuve de vie `<config>/instance.alive` (réécrite toutes les 10 s, tenue pour récente 30 s) ; le verrou de
    fichier seul n'est pas fiable sur tous les stockages partagés (`flock` incohérent entre hôtes), d'où la seconde
    preuve ; verrou inutilisable = launcher tenu pour en marche.
  - la clé maîtresse est utilisée telle quelle comme entrée de HKDF (pas d'étirement) : fournir une clé **aléatoire d'au
    moins 32 caractères** (celle créée par le launcher fait 64 caractères alphanumériques).
- **Retour arrière** : `migrate vault --decrypt` (`launcher-env.md`). Une 8.0.0 qui lit un jeton chiffré le voit
  comme invalide (forme refusée) : **[BREAKING]**.
- **Perte de la clé** : les jetons sont perdus et l'utilisateur les ressaisit. Rien d'autre n'est perdu (projets,
  backends, kubeconfig). Procédure par mode dans `docs/` (doc-updater).
- **Non-objectifs** : pas de chiffrement des kubeconfig ni des certificats, pas de rotation de clé en v8.1.0 (le `kid`
  la prépare), pas de protection contre un administrateur du pod qui lit la clé montée.

## 7 bis. Configuration de l'utilisateur = configuration de l'admin filtrée **[NEW #281, cycle 2]**

- **Espaces de la fenêtre de réglages (#285, maquette M1 A retenue)** : deux onglets en tête de la fenêtre, « 👤 Mes
  paramètres » et « 🛡 Administration » (admin seul). Le rail ne montre que les pages de l'onglet actif ; le navigateur,
  l'en-tête et l'arbre ne changent pas.

  | Espace | Rôles | Pages | Fichiers lus et écrits |
  |---|---|---|---|
  | **Mes paramètres** | admin et utilisateur | Backends, Pools, Défauts, Launcher (clés communes ci-dessous), Conteneurs ; Projet sélectionné | ceux de **l'espace de la personne** : pour l'admin, la racine (`backends.yaml`, `config.conf`, `env.yaml` du launcher) ; pour l'utilisateur, `users/<uid>/` |
  | **Administration** | admin seul (onglet absent pour un utilisateur) | **Plateforme** (clés réservées de `config.conf` : Projets, Couleurs, `CLAUDE_CONFIG_DIR`, `GITHUB_TOKEN` de l'admin), Ce poste, Serveur de maquettes, Interface web | racine et `hubs.<machine>` (inchangés) |

  - **Q1 tranchée, « scinder »** : chez l'admin, « Mes paramètres › Launcher » montre **les mêmes clés communes** que chez
    l'utilisateur (liste ci-dessous), écrites dans son `config.conf`. Les clés réservées passent dans « Administration ›
    Plateforme », avec le même composant et les mêmes rubriques. Les valeurs ne bougent pas : seule la page change.
  - Clé `GITHUB_TOKEN` de l'admin : boîte GitHub de « Plateforme », comme avant. La boîte GitHub de « Mes paramètres »
    est celle de l'utilisateur (§8) et n'est pas rendue pour l'admin.
- **Règle de parité** : les pages **Launcher** et **Conteneurs** de l'utilisateur sont celles de l'admin, avec le même
  composant, la même disposition et les mêmes pastilles d'effet.
  - Le **filtre se fait par clé côté serveur** : `configModel` / `configOpen` ne renvoient à l'utilisateur que les clés de
    la liste ci-dessous.
  - Une rubrique sans clé n'est pas rendue, comme chez l'admin. Aucune nouvelle maquette.
- **Liste blanche** des clés de `config.conf` admises dans `config.json` › `conf`. Types, bornes, aides, défauts et effets
  sont ceux de `confmodel` (même validateur) :

| Rubrique | Clés | Particularités pour l'utilisateur |
|---|---|---|
| Mise en page des panes | `LAYOUT_MODE`, `LAYOUT_LEFT_LEADER_PCT` | — |
| Claude Code | `CLAUDE_OPTIONS`, `CLAUDE_DISABLE_MOUSE`, `CLAUDE_EXPERIMENTAL_TEAMS`, `EXTRA_ENVS`, `CLAUDE_MODEL` / `CLAUDE_EFFORT` (**[NEW v8.4.0 #451]**, liste fermée, `desktop-dispatch.md` « v8.4.0 — modèle et effort ») | **`CLAUDE_OPTIONS`** **[CHANGED, audit]** : seuls les lettres, chiffres, espaces, `- _ = . , : / @ +` et `${NOM}` sont admis ; `; \| & ' < > ( ) ! * ? ~ #` (et tout autre caractère) sont refusés nommément. **`EXTRA_ENVS`** : noms réservés refusés (`GH_TOKEN`, `GH_*`, `GITHUB_*`, `GIT_CONFIG*`, `CLAUDE_CONFIG_DIR`, `HOME`, `PATH`, `XDG_*`, `LANG`, `CL_*`, `TMUX*`) ; `$` refusé dans les valeurs, qui sont posées **telles quelles** (aucune expansion) ; valeurs injectées comme les jetons (canal unique, §8), jamais dans `argv`, l'URL de l'exec, le manifeste ou le `docker create -e` ; audit : noms seulement |
| GitHub | (aucune clé de `config.conf`) | la boîte GitHub de l'admin est rendue avec le choix PAT / connexion (§8) ; `GITHUB_TOKEN` de l'admin n'est jamais lu |
| Reprise de session | `RESUME_MODE`, `RESUME_MAX_AGE_H` | lecture par exec, voir « Reprise » ci-dessous |
| Teams et panes | `ATTENTION_NOTIFY`, `TEAM_HIDE_IDLE_ENABLED`, `TEAM_HIDE_IDLE`, `LAYOUT_2ROW_LEADER_PCT`, `LAYOUT_3ROW_LEADER_NUM`, `LAYOUT_3ROW_MID_NUM`, `LAYOUT_3ROW_DEN` | — |
| Conteneurs | `CTR_STOP_ON_EXIT` (défaut désactivé) | arrêt de **ses** conteneurs à la fin de claude, à sa demande, **seulement si l'absence de session tmux est certaine** (`SessionAbsentSure`) : une erreur d'exec, un délai dépassé ou une réponse ambiguë **ne ferment rien** ; **P17 précisé** : le launcher n'arrête jamais un conteneur d'utilisateur de lui-même ; relance sur Ouvrir ou F5 seulement (P20) |
| Consommation | `USAGE_REFRESH_SEC` | borne basse **300 s pour l'utilisateur** (défaut 300 s) **[CHANGED LOT-5, S0]**, parce que chaque lecture par jeton est une vraie requête : environ 1 jeton pris sur son quota (§4). **60 s pour l'admin** quand il lit avec les identifiants du hub (`/api/oauth/usage`, gratuit). Une lecture par jeton est toujours espacée d'au moins 300 s. Remplace la borne de 120 s du LOT-4 (audit m2), qui supposait un appel gratuit. Une valeur plus basse est refusée avec un message nommé. **[#286]** La rubrique porte aussi la boîte « Claude » (jeton `setup-token`, §4) |

- **Réservées à l'admin, jamais renvoyées** : `GITHUB_DIR`, `GITHUB_DIRS`, `SHARE_WRITE_TIMEOUT` (la rubrique Projets
  disparaît donc), `CLAUDE_CONFIG_DIR`, `GITHUB_TOKEN`, toute la rubrique Couleurs (`PANE_*`, `COLOR_PALETTE`). Les pages
  Pools, Poste, Maquettes et Web restent réservées.
- **Écriture** : `configSave {kind: "config.conf"}` dans l'espace d'un utilisateur écrit `config.json` › `conf`. Les autres
  champs de `config.json` sont conservés.
  - Écriture atomique, verrou, `0600`, conflit de version par `mtime` (§3).
  - Une clé hors liste blanche → refus nommé « `<clé>` : réservée à l'administrateur », rien n'est écrit.
  - Clé absente de `conf` = défaut de la plateforme (`↺ défaut` la retire).
  - L'ancien champ `claude_options` est lu comme `conf.CLAUDE_OPTIONS`, puis retiré à la première écriture.
- **Onglet Conteneurs** : `configSave {kind: "env.yaml"}` écrit `users/<uid>/env.yaml`. Il a les mêmes champs que
  l'`env.yaml` du launcher de l'admin (`packages`, `setup`, `on_start`) plus `timeouts` **[#328, LOT-4]**, et aucun
  autre : `image`, `mounts`, `env`, `watch` et toute autre clé sont refusés nommément. `packages_by_manager` est encore
  **lu** (obsolète, converti) mais n'est plus un champ de l'onglet. Taille ≤ 64 Kio, même analyseur. Détail : « Ordre de
  fusion et d'exécution » ci-dessous.
  - Fusion à l'ouverture : **commun de l'utilisateur → `env-template.yaml` → `env.yaml` du projet**, comme l'admin
    (commun du launcher → template → projet).
  - L'admin et son `env.yaml` ne sont jamais lus pour un utilisateur.
  - `setup` et `on_start` s'exécutent dans **ses** conteneurs, sous l'uid du traitement.
  - **[NEW #NEW-C — modèle de configuration décidé le 2026-12-02 ; LOT-4 v7.1.1 (P3)] Ce qui s'applique = la fusion**
    des trois sources, dans cet ordre (du plus général au plus précis) :
    1. **commun de l'utilisateur** `users/<uid>/env.yaml` (onglet Conteneurs, tous ses projets) : `packages`,
       `packages_by_manager`, `setup`, `on_start`, **`timeouts`** **[NEW #NEW-C, P6]** — et rien d'autre (refus nommé à
       l'enregistrement) ;
    2. **`env-template.yaml`** du projet (fourni par le template) ;
    3. **`env.yaml`** du projet : les mêmes clés **plus** `watch`, `env` (variables de la session) et `image`
       (`mounts`, `local` refusés, inchangé ; `prefer` admis seulement ici).
    Règles, par clé (fusion **additive** : un niveau plus précis ne retire jamais un élément d'un niveau plus général) :

    | Clé | Fusion | Doublons | Qui l'emporte |
    |-----|--------|----------|---------------|
    | `packages` | union des entrées `[gestionnaire:]nom`, ordre d'apparition (commun, puis template, puis projet) | retirés sur le couple (gestionnaire, nom) — `gh` et `apt:gh` restent deux entrées, résolues en un seul paquet à l'installation | — (additif) |
    | `packages_by_manager` | **obsolète** : converti en entrées préfixées de `packages` du même niveau (« Format des paquets ») | idem | — |
    | `setup` | concaténation commun → template → projet ; exécuté au démarrage sous l'uid, avant « prêt » | **gardés** (ordre des commandes significatif) | — |
    | `on_start` | concaténation commun → template → projet | gardés | — |
    | `watch` | union template ∪ projet | retirés | — |
    | `env` | dictionnaire | — | le **projet** sur le template, pour un même nom (le commun n'a pas `env`) |
    | `image` | valeur seule | — | le projet, sinon le template ; choisie à la création (pas de recréation sur changement, inchangé) |
    | `timeouts.<clé>` **[NEW P6]** | valeur seule, **clé par clé** | — | le plus précis : projet, sinon template, sinon commun, sinon défaut |

    **Ordre de fusion et d'exécution — confirmé le 2026-12-03 (remarque de l'utilisateur, #328 LOT-4)** :
    `packages` est fusionné **comme `setup`** : commun → template → projet. Ce n'est pas une liste globale seulement.
    Même règle chez l'admin : `env.yaml` du launcher → template → projet (`withLauncher`, `backend.go:290-308`).
    1. **Fusion, niveau par niveau.** Chaque niveau est d'abord analysé seul par `ParsePackages`, son
       `packages_by_manager` étant converti en entrées préfixées **à la suite des `packages` de ce même niveau**. Ensuite
       les niveaux sont réunis dans l'ordre commun → template → projet :
       - **`packages`** : union dans l'ordre d'apparition, doublons retirés sur la forme canonique (gestionnaire après
         alias, nom). `yum:x` et `dnf:x` font une seule entrée ; `gh` et `apt:gh` en font deux. Le plafond de 64 entrées
         vaut après la fusion ;
       - **`setup`** et **`on_start`** : concaténation commun → template → projet. Les doublons sont gardés : une ligne
         répétée est jouée deux fois ;
       - fusion **additive** : un niveau plus précis ajoute, il ne retire jamais une entrée ni une ligne d'un niveau
         plus général. Pour qu'un projet n'ait pas un paquet du commun, il faut le retirer du commun.
    2. **Exécution, phase par phase** (et non niveau par niveau) :
       1. **étape 4 bis, en root** : la liste fusionnée **entière** est installée **en une seule phase**, après la
          résolution des préfixes : entrée d'un autre gestionnaire ignorée (journal), puis doublons retirés sur le nom
          (`gh` + `apt:gh` → un seul `gh`). Délai `timeouts.packages` pour l'ensemble ;
       2. **étape 4 ter, sous l'uid** (`sudo` possible) : le `setup` fusionné **entier**, ligne par ligne dans l'ordre de
          la concaténation. Délais `timeouts.setup_command` par ligne et `timeouts.setup` pour l'ensemble. Il est
          rejoué en entier quand l'empreinte change (`setup` fusionné + fichiers `watch`) ;
       3. **« prêt »** ;
       4. **`on_start` fusionné** : par exec sous l'uid, à chaque nouvelle session.
       Conséquence : une ligne de `setup` du commun peut s'appuyer sur un paquet déclaré par le projet. Tous les paquets
       sont installés avant la première ligne de `setup`.
       **[CHANGED — BREAKING de comportement, #335 LOT-6.2, décision de l'utilisateur 2026-12-06]** : les points 1 et 2
       ci-dessus sont remplacés par l'exécution **par groupe** de §5 bis « Groupes Commun / Projet » : paquets puis setup
       du groupe commun, puis paquets puis setup du groupe projet. Le setup commun ne peut plus s'appuyer sur un paquet
       déclaré seulement par le projet (il doit le déclarer dans le commun) ; le setup du projet voit toujours tous les
       paquets. La fusion (point 1 : union des paquets, concaténation des setups) reste la même, à l'origine près.
    3. **Ce que chaque niveau peut définir** :

       | Clé | Commun (onglet Conteneurs) | `env-template.yaml` | `env.yaml` du projet | Raison de l'absence |
       |-----|:--:|:--:|:--:|-----|
       | `packages` | ✓ | ✓ | ✓ | — |
       | `packages_by_manager` | lu, obsolète (pas de champ) | lu, obsolète | lu, obsolète | remplacé par `packages` préfixé |
       | `setup` | ✓ | ✓ | ✓ | — |
       | `on_start` | ✓ | ✓ | ✓ | — |
       | `timeouts` | ✓ | ✓ | ✓ | — |
       | `watch` | ✗ refus nommé | ✓ | ✓ | chemins relatifs au dossier d'**un** projet ; le commun n'a pas de projet |
       | `env` (variables de session) | ✗ refus nommé | ✓ | ✓ (l'emporte sur le template) | variables communes à tous ses projets : `EXTRA_ENVS` (Mes paramètres › Launcher › Claude Code, canal unique §8) ; pour un même nom, le projet l'emporte sur `EXTRA_ENVS` (§6 bis) |
       | `image` | ✗ refus nommé | ✓ | ✓ | défaut des nouveaux projets : `defaults.image` (Défauts) |
       | `prefer` | ✗ | ✗ | ✓ | choix du backend, propre au projet |
       | `mounts`, `local` | ✗ | ✗ refus | ✗ refus | inchangé (§6 bis) |

       - **`timeouts` chez l'admin** : la clé est lue par l'analyseur commun (un `env-template.yaml` peut la porter) mais
         elle n'a **aucun effet sur les conteneurs de l'admin** (démarrage v7.0.0 inchangé). Dans l'`env.yaml` du
         launcher de l'admin, elle est refusée nommément : « `timeouts` : réservé aux conteneurs d'utilisateur »
         (`launcherEnvKeys` distingue l'espace). Le champ « Délais du démarrage » n'est rendu que dans l'espace d'un
         utilisateur.
    4. **Migration de `packages_by_manager`** :
       - **lecture**, à tous les niveaux et chez l'admin : chaque `clé: [noms]` devient `clé:nom`, à la suite des
         `packages` du même niveau. Clé `yum` ou `microdnf` → `dnf`. Clé inconnue : refus (utilisateur) ou
         avertissement (admin). Les mêmes contrôles de nom s'appliquent ensuite ;
       - **avertissement** « `packages_by_manager` est obsolète : utilise `packages: [apt:gh, apk:github-cli, …]` » : dans
         les réglages (onglet Conteneurs, réglages du projet, approbation) et au journal, **jamais en bandeau
         d'ouverture** ;
       - **interface** : le champ « Paquets par gestionnaire » disparaît (onglet Conteneurs de l'admin et de
         l'utilisateur, réglages du projet). À l'affichage, les entrées converties sont ajoutées dans « Paquets », avec la
         note « converti depuis packages_by_manager (obsolète) — enregistrer écrit la forme unique » ;
       - **écriture** : seul un enregistrement depuis l'interface réécrit **ce** fichier, en forme unique sans
         `packages_by_manager`. Aucune réécriture automatique ; `env-template.yaml` n'est jamais réécrit (ticket au dépôt
         du template) ;
       - **empreinte de l'utilisateur** (`UserEnvFingerprint`, comparée au marqueur `env-fp` du conteneur ; le label
         `cl.env` n'est qu'informatif) : calculée sur la forme canonique fusionnée, pas sur les octets des fichiers. Convertir `packages_by_manager: {apt: [gh]}` en `packages: [apt:gh]` ne la change donc pas : ni
         redémarrage ni re-jeu du `setup`. **Admin** : `hash()` (octets + `bootstrap.sh`, `backend.go:383-388`) est
         inchangé. Le nouveau `bootstrap.sh` relance déjà une fois le démarrage de chaque conteneur de l'admin ; une
         conversion n'ajoute rien de plus ;
       - **transport** : une seule variable `CL_PKGS` ; `CL_PKGS_APT/APK/DNF/ZYPPER` sont supprimées, chez l'admin
         (`ctr.go`, `bootstrap.sh`) comme chez l'utilisateur.

    - **Paquets** : la liste effective est **installée en root par le démarrage** (§5 bis, étape 4 bis) dans chaque
      conteneur de l'utilisateur, avant « prêt » ; un changement (dans n'importe laquelle des trois sources) est
      appliqué à la prochaine ouverture de chaque projet concerné (§5 bis « Environnement du projet changé »). L'ancien avertissement « packages : non
      installés dans ton conteneur… » est **retiré** (enregistrement et bandeau d'ouverture).
    - **[NEW #NEW-C — demande de l'utilisateur, rév. 3] Format des paquets : une seule liste `packages`**, chaque entrée
      `[gestionnaire:]<nom>` — `gh`, `apt:gh`, `apk:github-cli`, `dnf:gh`. Même format pour l'admin et l'utilisateur,
      **un seul analyseur** dans le launcher (`ParsePackages`, profil strict pour l'utilisateur, souple pour l'admin) :
      - **une entrée = un paquet** (élément de liste YAML). Le préfixe ne vaut que pour son entrée ;
      - **sans préfixe** : installé par le gestionnaire de l'image (détecté au démarrage : `apt-get`, `apk`, `dnf`) ;
      - **gestionnaires** : `apt`, `apk`, `dnf`, `zypper` ; alias `yum` et `microdnf` → `dnf` ; en minuscules ;
        préfixe inconnu → refus nommé « `<entrée>` : gestionnaire inconnu (apt, apk, dnf, yum, zypper) » ;
      - **préfixe d'un autre gestionnaire que celui de l'image** : entrée **ignorée sans erreur** (une même configuration
        sert à plusieurs images), ligne au journal du démarrage ;
      - `zypper:` est admis (configuration portable) mais aucune image d'utilisateur à `zypper` n'est prise en charge :
        l'entrée y est toujours ignorée ;
      - **nom (profil strict, utilisateur)** : `^[A-Za-z0-9]([A-Za-z0-9._+-]{0,98}[A-Za-z0-9+])?$` (identique dans `packages.go` et le script, `grep -E`), **jamais terminé par
        `.`, `_` ou `-`** (un `+` final est admis, ex. `libstdc++` : #426) ni par `.deb`, `.rpm`, `.apk` (fichier de paquet, refus
        nommé), sans `=` `:` `/` `*` `?` `@` `~` ni espace : aucune
        version, architecture, chemin, URL, groupe, motif ni option. 64 entrées au plus après fusion ;
      - **entrée avec une espace** (ex. la chaîne `apt:gh tot titi`) : **refusée** pour l'utilisateur, « `apt:gh tot
        titi` : une entrée = un paquet ; écris une ligne par paquet (apt:gh, tot, titi — le préfixe ne vaut que pour
        sa ligne) ». Raison : le script root découpe `CL_PKGS` sur les espaces. Une entrée à espaces ferait passer des
        mots que l'utilisateur n'a pas préfixés comme il le croit. Surtout, tout caractère hors de l'expression est un
        vecteur d'injection : par exemple `-o DPkg::Pre-Invoke::=<commande>` exécuterait une commande **en root** via
        `apt-get`. Seule l'expression stricte, appliquée au launcher **et** dans le script, l'exclut ;
      - **profil souple (admin, de confiance, compatibilité)** : le préfixe n'est reconnu que s'il est un gestionnaire
        connu. Sinon toute l'entrée est le nom (`libc6:i386`, `jq=1.6` restent possibles, comme aujourd'hui). Une entrée à
        espaces est **découpée** en mots, avec un avertissement, le préfixe ne valant que pour son mot. Aucun BREAKING
        pour l'admin ;
      - **`packages_by_manager` (obsolète, encore lu)** : chaque `clé: [noms]` devient `clé:nom` à la suite des
        `packages` du **même niveau**, puis passe par les mêmes contrôles. Clé `yum` → `dnf` ; clé inconnue → refus
        (utilisateur) ou avertissement (admin). Avertissement « `packages_by_manager` est obsolète : utilise
        `packages: [apt:gh, apk:github-cli, …]` », montré dans les réglages (onglet Conteneurs, réglages du projet,
        boîte d'approbation) et au journal, **jamais en bandeau d'ouverture** : `env-template.yaml` est réécrit par le
        template, l'utilisateur ne peut pas le corriger ;
      - **écriture** : un enregistrement depuis l'interface (onglet Conteneurs, réglages du projet, page de l'admin)
        écrit la forme unique et retire `packages_by_manager` de **ce** fichier. Un fichier n'est jamais réécrit sans
        enregistrement de l'utilisateur ; `env-template.yaml` ne l'est jamais. L'`env.yaml` du projet se lit et
        s'écrit dans `<projet>/.claude-launcher/` **dès que le conteneur tourne** (démarrage complet ou « fichiers
        seulement », §5 bis « Paramétrage de l'environnement du projet ») ; l'enregistrement re-scelle l'approbation
        (§6 bis) **[#328, GATE LOT-4]** ;
      - **aide du champ « Paquets »** (utilisateur ; onglet Conteneurs et réglages du projet) **[#328, GATE LOT-4]** : « un
        paquet par ligne — `gh`, ou préfixé pour une distribution : `apt:gh`, `apk:github-cli`, `dnf:gh`. Sans
        préfixe : toutes les images ; une ligne d'un autre gestionnaire que celui de l'image est ignorée. Installés en
        root au démarrage du conteneur, avant l'ouverture. `tmux`, `git`, `curl`, `gh` et `sudo` sont toujours
        installés : inutile de les déclarer. » (admin : sans « en root… ouverture » ni la dernière phrase) ;
      - **forme canonique** (transport et empreinte) : `gestionnaire:nom` après alias, ou `nom`, dans l'ordre de la
        fusion. Refus nommés à l'enregistrement (commun) et à l'ouverture (template, projet : ouverture refusée, comme
        `mounts`) ;
      - **pas de BREAKING de format** : l'ancienne syntaxe reste lue. Le BREAKING du profil strict (noms refusés pour
        l'utilisateur) est celui déjà noté pour #NEW-C.
    - **[NEW #NEW-C, P6 décidé] `timeouts`** (délais du démarrage, en **secondes entières**) :

      | Clé | Défaut | Minimum | Maximum | Borne |
      |-----|--------|---------|---------|-------|
      | `packages` | 300 | 30 | 1 800 | installation des paquets de l'utilisateur (4 bis), ensemble |
      | `setup_command` | 300 | 10 | 1 800 | chaque commande de `setup` (4 ter) |
      | `setup` | 900 | 30 | 3 600 | tout le `setup` (4 ter) ; doit être ≥ `setup_command` |

      - Exemple : `timeouts: {packages: 600, setup: 1200}` ; clé absente = niveau moins précis, puis défaut.
      - Validation (enregistrement du commun, ouverture pour template et projet) : entier, dans les bornes ; toute autre
        clé de `timeouts` → refus nommé « `timeouts.<clé>` : clé inconnue (packages, setup_command, setup) » ; hors
        bornes → « `timeouts.<clé>` : entre <min> et <max> secondes ». `setup` < `setup_command` effectif → refus.
      - Les délais **fixes** ne sont pas réglables : stockage 60 s, outils (gh inclus) 120 s.
      - Transmis au conteneur (`CL_TIMEOUT_*`, phase `env`, §5 bis) et compris dans l'empreinte (`env-fp`) : un
        changement s'applique comme tout changement d'environnement (redémarrage à l'ouverture, §5 bis).
      - **Attente du launcher** : plafond = 60 + 120 + 90 + `packages` + `setup` + 60, guidée par la phase (§5 bis
        étape 5) ; avec les défauts 1 530 s, au maximum 5 730 s. L'attente reste annulable (#319).
      - Le projet **peut** surcharger le commun dans les bornes de la plateforme. Un `env.yaml` cloné passe par
        l'approbation (§6 bis), qui montre ses `timeouts`.
    - **`setup`** **[CHANGED #NEW-C, amendement 2]** : exécuté **par le démarrage, sous l'uid du traitement, après les
      paquets et avant « prêt »** (§5 bis, étape 4 ter) — plus par exec à l'ouverture. Une fois par **conteneur** et par
      **empreinte** (`setup` fusionné + contenu des fichiers `watch`, comme chez l'admin, `setupHash`). Changer une ligne
      de n'importe quelle source rejoue **tout** le `setup` fusionné. Échec = refus nommé, projet conservé arrêté.
      **Root dans `setup` : `sudo <commande>`** (P5', §8 « Risque accepté : sudo »). « Paquets » reste la voie simple
      pour installer des paquets de la distribution, mais n'est plus la seule voie vers root.
      Avertissement à l'enregistrement si une ligne de `setup` / `on_start` **commence** par `apt`, `apt-get`, `apk`,
      `dnf` ou `yum` (sans `sudo`) : « `setup` s'exécute sous ton uid : écris `sudo <commande>` ou mets le paquet dans
      « Paquets » » **[#NEW-B, texte révisé par P5']**.
    - **`on_start`** : inchangé — par exec sous l'uid, à chaque **nouvelle session**, après « prêt ».
    - **Commun invalide** (YAML illisible, clé refusée) : aujourd'hui ignoré en silence (`userconf.go:503`) ; désormais
      bandeau à l'ouverture « env.yaml commun (Mes paramètres › Conteneurs) invalide : ignoré — `<erreur>` » **[#NEW-C]**.
    - **État du code à `d727a75`** : ordre et règles du tableau déjà appliqués (`MergeUserEnv` = `withProject`,
      `backend.go:201-248`, `userctr.go:112-136, 265-269`) ; **écarts** : `packages` jamais installés
      (`userenvhooks.go:82-86`), `watch` ignoré pour un utilisateur (l'empreinte du `setup` ne couvre que le texte,
      `userenvhooks.go:47`), commun invalide ignoré en silence. Comparaison admin : mêmes règles de fusion (commun du
      launcher → template → projet, `withLauncher`), paquets installés par `bootstrap.sh` en root via `CL_PKGS*` (désormais une seule liste `CL_PKGS` au format unique, même
      analyseur, profil souple)
      (`ctr.go:31-37`) sans validation de nom (admin de confiance) et avec `yum`, `microdnf`, `zypper` en plus ; `setup`
      de l'admin exécuté dans son bootstrap par `su` vers son utilisateur (`bootstrap.sh:110-119`, conteneur sans
      `no_new_privs`, utilisateur sudo NOPASSWD) — chemin de la v7.0.0, inchangé et propre à l'admin.
- **Effets** : ceux de `confmodel`, avec la même pastille.
  - **Immédiat** (dans l'instance de l'utilisateur) : mise en page, masquage, notifications, consommation.
  - **Sessions claude** (à la prochaine ouverture) : Claude Code, Reprise.
  - **Réouverture du projet** : Conteneurs, `CTR_STOP_ON_EXIT`.
  - Les chemins de l'utilisateur lisent la configuration de **son espace**, jamais `a.conf()` de l'admin (test d'isolement).
- **Reprise de session** : `lastSession` lu **dans le conteneur en marche**, à l'ouverture ou par la boucle de cartes,
  jamais en démarrant pour lire.
  - Exec fixe sous `AcquireExec`, 15 s, sortie ≤ 64 Kio, sur `/space/.claude/projects/<ProjectDirName(dossier)>/`.
  - Lignes émises :
    - dernier `.jsonl` non vide : identifiant validé `^[0-9a-f-]{36}$`, date ;
    - `E` si la marque `/end-session` est présente (`grep -qF` dans le conteneur) ;
    - teammates de `teams/session-<id8>/config.json` : noms ≤ 64 caractères, 50 au plus ;
    - leader vivant (`kill -0` dans le conteneur).
  - Mêmes règles que l'admin pour `ResumeShell` (`never` / `ask` / `always`, âge maximal, invite de respawn de la team).
    Commande tapée : `claude --resume <id>` (id validé). Icône « ↺ » de l'arbre : comme l'admin, d'après la dernière
    lecture.

### Cohérence des niveaux de réglage (projet, utilisateur, plateforme)

| Niveau (du plus faible au plus fort) | Où | Contenu |
|---|---|---|
| **P — plateforme** | chart (`users.*`), constantes du launcher, défauts de `confmodel`, image par défaut de la plateforme | **bornes** (`users.maxProjects`, `users.maxBackends`, `users.runAs`, `allowPrivateNetworks`, borne de 300 s, liste blanche des champs) et **valeurs par défaut** |
| **U — utilisateur** | `config.json` › `conf` (§7 bis), `users/<uid>/env.yaml`, `backends.yaml` (`images:`, `defaults:`, `pod:` / `container:` et `run_as` de chaque backend) | réglages de l'utilisateur et **défauts de création** de ses projets |
| **J — projet** | sur le backend : objet (options du pod ou du conteneur §5 bis, uid), `cl.meta` / `state.json` (couleur, mise en page, masquage), `.claude-launcher/env.yaml` (image, environnement) | exceptions propres au projet |

1. **Qui gagne** : valeur effective = **J si posée, sinon U si posée, sinon P**, champ par champ. Une **borne** de P
   n'est jamais une valeur par défaut : elle s'applique à tous les niveaux et ne se surcharge pas. Une valeur hors borne
   est refusée nommément, à l'enregistrement **et** à l'usage.
2. **Deux natures de réglage** :
   - **Hérités en direct** (mise en page, masquage, Claude Code, Reprise, Consommation, `CTR_STOP_ON_EXIT`, commun
     Conteneurs) : un projet sans exception suit la valeur actuelle de U ou P. Changer U change tous les projets qui
     n'ont pas d'exception.
   - **Copiés à la création** (backend, image, options du pod ou du conteneur, uid) : la valeur de U (`defaults:`,
     `pod:` / `container:`, `run_as`) est **recopiée sur l'objet** quand le projet est créé, car le projet doit être
     complet sur son backend (règle de rangement, P18). Changer ces défauts ensuite **ne modifie pas** les projets
     existants (point **PC1**).
3. **Affichage** : composants existants seulement, sans nouvel indicateur.
   - **Hérité** : « Comme le réglage global (`<valeur>`) » (mise en page, masquage d'un projet), ou « défaut : `<valeur>` »
     sous le champ (pages Launcher et Conteneurs).
   - **Surchargé** : la valeur est sélectionnée avec « ↺ défaut » ou « ↺ » pour revenir à l'héritage.
   - **Copiés** : le défaut actuel du backend est affiché **en regard** du champ du projet (M4). Un écart entre la valeur
     du projet et le défaut actuel n'est pas une erreur.
4. **Validation croisée** (même code à l'enregistrement et à l'usage) :
   - **Image** : la liste blanche est `images:` ∪ l'image de la plateforme.
     - Image du projet absente de la liste (retirée depuis) → refus à l'ouverture, nommé : « image `<x>` retirée de ta
       liste d'images : rajoute-la (Réglages › Défauts) ou choisis une autre image du projet ». La valeur est montrée
       hors liste (en rouge) dans les réglages du projet.
     - `defaults.image` doit être dans la liste (déjà en place).
     - L'`env.yaml` commun ne peut pas porter d'image.
   - **Backend par défaut** : `defaults.backend` doit être déclaré. Retirer ce backend sans changer le défaut → refus
     nommé « `defaults.backend` désigne ce backend : choisis-en un autre avant de le retirer ».
   - **Ressources** : `limits ≥ requests` ; quantités analysées strictement (§5 bis) ; aucun plafond CPU ni mémoire (P26) ;
     `users.maxProjects` vérifié à la création.
   - **uid** : non nul à tous les niveaux (D3) ; ordre Helm → backend → projet (§5 bis). **[CHANGED v8.2.4, #438]**
     Helm → Mes paramètres → backend propre, sur tous les backends (plateforme comprise) ; jamais par projet
     (`user-resources.md` §3.3).
   - **Consommation** : `USAGE_REFRESH_SEC ≥ 300`.
   - **`EXTRA_ENVS`** : noms réservés refusés ; collision avec une variable du launcher refusée.
5. **Aucun doublon d'écran** : chaque réglage n'a qu'**un** endroit par niveau.
   - Mise en page : Launcher (U), Projet (J).
   - Image : Défauts (U : liste et défaut), Projet (J : choix).
   - Ressources : Backends (U : défauts du backend), Projet (J). **[CHANGED v8.2.4, #438]** Ressources et utilisateur
     communs : Mes paramètres (U, page de la maquette M1 v8.2.4) ; surcharge d'un backend : sa fiche (B) ; Projet (J).
   - Paquets : Conteneurs (U, commun), `env.yaml` du projet (J).
   - Les rubriques « Conteneurs » de la page Launcher (comportement : `CTR_STOP_ON_EXIT`) et `container:` d'un backend
     (ressources par défaut) gardent leurs libellés distincts de l'admin. Aucune valeur n'est éditable à deux endroits du
     même niveau.

- **[CHANGED v8.2.4, #438] PC1 levé pour les ressources (options du pod ou du conteneur) et l'utilisateur** : ils
  deviennent **hérités en direct**, appliqués au prochain démarrage de chaque projet sans valeur propre, avec une
  notice « à redémarrer » sur les projets en marche concernés (`user-resources.md` §3, §5, §6). PC1 reste vrai pour le
  backend et l'image.
- **PC1 (à confirmer par l'utilisateur, recommandation retenue en attendant)** : un défaut copié qui change ne se propage
  pas aux projets existants. L'écart est visible dans les réglages du projet (défaut en regard), et « ↺ défauts du
  backend » l'aligne projet par projet.

## 8. Jeton GitHub de l'utilisateur **[NEW / CHANGED #281]** (P5 « les 2 », LOT-3.3)

| Choix (`config.json` › `github_token`) | Source | Usage |
|---|---|---|
| `pat` (défaut) | PAT collé par l'utilisateur, coffre `vault/_github/token` (§7 ; `_` hors DNS-1123 : aucun backend ne porte ce nom) | milestones (launcher), `GH_TOKEN` / `GITHUB_PERSONAL_ACCESS_TOKEN` et git des sessions |
| `oauth` | jeton de la connexion : en-tête `X-Forwarded-Access-Token`, lu selon `auth.md` §2 (chart `auth.passAccessToken`) | idem ; **en mémoire seulement** |

### PAT
- Envoi par `githubPatSet {token}` : 1 à 255 caractères `[A-Za-z0-9_]`. Avant toute écriture, le launcher le vérifie par
  `GET https://api.github.com/user` (`net/http`, 5 s, aucune redirection suivie). Il lit le login du compte et l'en-tête
  `github-authentication-token-expiration`.
  - Réponse `401` ou `403` → refus « PAT refusé par GitHub (401) : jeton invalide ou expiré — rien n'a été enregistré ».
  - GitHub injoignable → refus « GitHub injoignable : PAT non vérifié, rien n'a été enregistré ».
- **PAT d'un autre compte que le login de l'utilisateur (P2)** : accepté, avec l'avertissement « ce PAT appartient au compte
  `<login>`, pas à `<ton login>` : tes sessions agiront au nom de ce compte ».
- Écriture atomique `0600` dans le coffre (§7 : lien symbolique et droits trop larges refusés à la lecture). Le champ est vidé
  dans l'interface.
- Le PAT n'est **jamais renvoyé** au navigateur. État exposé : `{set, sha256 (8+4 caractères), login, expires}`.
  `githubPatDelete` supprime le fichier.
- Métadonnées du PAT (`login`, `expires`) dans `vault/_github/meta.json`. Elles sont lues avec `Lstat` : un lien symbolique ou
  des droits plus larges que `0600` → fichier ignoré (état sans login ni expiration), jamais suivi.
- La révélation (œil) est **refusée** dans l'espace d'un utilisateur, car l'accès est toujours web distant (`DECISIONS.md`
  config_ui H7).

### Jeton de la connexion (OAuth)
- Gardé **en mémoire** dans l'instance de l'espace (§9), en une seule valeur : la plus récente reçue. Il est effacé à la
  libération de l'instance (10 min sans client).
- `since` = heure de la première réception de cette valeur ; `expires` = `since + 8 h` (jetons d'utilisateur de GitHub App, sans
  renouvellement). Bandeau 30 min avant `expires`, puis bandeau « expiré » après.
- **Jeton de la connexion vieux de 8 h ou plus** (`expires` dépassé) : il n'est **pas injecté** à l'ouverture. Le projet
  s'ouvre comme sans jeton (P1), avec le bandeau « jeton de la connexion expiré (8 h) : reconnecte-toi ou utilise un PAT ».
- **Jamais écrit** : ni disque, ni `config.json`, ni `settings.json`, ni coffre, ni `audit.jsonl`, ni journal, ni message
  d'erreur. Jamais transmis au navigateur. Jamais dans `argv` ni dans l'URL d'un `kubectl` ou d'un `docker`, ni dans le
  manifeste (`env:`) ou le `docker create -e`.
- `oauth` impose une GitHub App avec les permissions dépôts (contents, issues, pull requests, metadata) et organisation en lecture,
  **installée** sur les dépôts de l'utilisateur. L'interface le rappelle et conseille un PAT pour les sessions longues.
- **Mode `oauth` sans jeton (P1)** : plateforme sans `passAccessToken`, ou jeton absent de la requête. Le projet **s'ouvre
  sans jeton** ; un bandeau nommé l'indique : « jeton de la connexion absent : `gh`, git et milestones sans accès GitHub —
  choisis un PAT ou demande l'activation à l'administrateur ». **Pas de repli** sur le PAT. Si la plateforme ne transmet pas
  le jeton, l'interface le dit dès le choix du mode (option grisée avec sa raison).

### Jeton GitHub propre à un projet et droits à sélectionner **[NEW v8.2.3]**

- **Jeton propre** : un projet peut avoir son PAT GitHub, qui remplace dans les sessions de CE projet celui de l'identité (mêmes variables : `GH_TOKEN`,
  `GITHUB_PERSONAL_ACCESS_TOKEN`, canal unique des variables de session). **Résolution** : jeton du projet > jeton de l'identité (PAT ou jeton de la
  connexion, selon le choix de l'utilisateur) > aucun. Un jeton de projet illisible (clé changée) n'est pas remplacé en silence : bandeau « jeton GitHub du
  projet illisible : ressaisis-le », puis repli sur l'identité.
- **Stockage** : `vault/_github/projects/<pid>/token` et `meta.json`, chiffrés (`CLV1`, §7) ; `<pid>` = identifiant du jeton claude du projet (16 hexadécimaux de
  SHA-256 de `<backend> "\x00" <catégorie>/<projet>`) ; `meta.json` : `{login, expires}`. Vérifié par `GET /user` avant écriture (comme le PAT de l'identité) ; un
  jeton d'un autre compte est admis sans avertissement (compte dédié).
- **Propagation** : `set-environment` (ou `-r`) dans la session du seul projet s'il est en marche ; le claude déjà lancé garde l'ancienne valeur, les nouveaux
  panes et la relance prennent la nouvelle.
- **Cycle de vie** : supprimé avec le projet et par `projectPurge` ; suit un déplacement ou un renommage (fichiers réécrits sous le verrou du coffre, y compris à la
  reprise d'un déplacement) ; jamais écrasé à destination.
- **Méthodes** (§11) : `projectGithubTokenStatus`, `projectGithubTokenSet`, `projectGithubTokenDelete` ; audit `user.vault.set|delete {kind: github-project, project}`.
- **Descriptif des droits** — affiché dans la saisie du jeton GitHub de l'utilisateur (Mes paramètres) ET dans celle du projet : jeton *fine-grained* (Resource owner
  = compte ou organisation du dépôt ; Repository access = les dépôts concernés) ; **Read and write** : Contents, Issues, Pull requests, Actions, Workflows (pour pousser
  `.github/workflows/**`) ; **Read-only** : Metadata (obligatoire), Commit statuses (facultatif, `gh pr checks`) ; facultatif : `read:org` (classique) / Members : Read
  (organisation) seulement si les agents listent une organisation avec `gh` ; lien https://github.com/settings/personal-access-tokens/new ; jeton classique : `repo` + `workflow`.

### Connexion de claude dans la session **[NEW #286, LOT-4]**

- **Jeton de l'utilisateur fourni aux projets (N1)** : `CLAUDE_CODE_OAUTH_TOKEN` posé dans l'environnement de la
  **session tmux du projet**, par le **canal unique** (§8 « Canal unique des variables de session » ; jamais un `argv`, l'URL,
  le disque hors tmpfs éphémère, le manifeste ni le `docker create -e`).
  - Il est pris à la prochaine ouverture ; un changement passe aux nouveaux panes par `set-environment` (P4).
  - Canari de test sur toutes les sorties.
- **[CHANGED v8.1.0, #287]** ~~Un seul jeton, global à l'utilisateur~~ : un projet peut avoir **son propre jeton**,
  prioritaire. Ordre : jeton du projet > jeton de l'utilisateur > identifiants du poste (mode poste). Voir « Jeton
  claude propre à un projet » ci-dessous.
- **Jeton absent ou refusé** : la session s'ouvre quand même, sans `CLAUDE_CODE_OAUTH_TOKEN`, et claude demandera
  `/login`. Bandeau (composant d'alertes, orange, non cliquable) :
  - absent → « claude sans jeton : colle un jeton (claude setup-token) dans Réglages › Launcher › Consommation » ;
  - refusé (`401` au dernier relevé de consommation) → « jeton claude refusé ou expiré : recrée-le » ;
  - 11 mois après le collage → « jeton claude créé il y a 11 mois : à renouveler ».
- Aucun écran de projet ne change : la source est le jeton de l'utilisateur, affiché dans sa boîte « Claude » (§4).

### Jeton claude propre à un projet **[NEW v8.1.0, #287]** (maquette M4 A)

- **Où** : boîte « Connexion claude » de l'onglet « Exécution » des réglages du projet. C'est le composant de la boîte
  « Claude » de « Mes paramètres » (§4), avec la même procédure affichée, la même vérification, les mêmes refus nommés
  et le même plafond des dépôts (60/min).
- **Stockage** : `vault/_claude/projects/<pid>/token` et `meta.json`, chiffrés (`CLV1`, §7).
  - `<pid>` = 16 premiers caractères hexadécimaux de `SHA-256(<backend> "\x00" <catégorie>/<projet>)` : aucun nom de
    projet en clair dans le coffre.
  - `meta.json` : `{since, sha256, backend, project}`, chiffré lui aussi.
- **Résolution** à l'ouverture d'une session du projet :
  1. jeton du projet, s'il est présent et lisible ;
  2. sinon, jeton de l'utilisateur (§4) ;
  3. sinon, en mode poste, identifiants du poste (`.credentials.json` du `.claude` de l'identité) ;
  4. sinon, aucun jeton (bandeau « claude sans jeton », ci-dessus).
  - Un jeton de projet illisible (clé changée, §7) n'est pas remplacé en silence par celui de l'utilisateur : bandeau
    « jeton du projet illisible : ressaisis-le », puis repli sur l'utilisateur.
- **Injection** : `CLAUDE_CODE_OAUTH_TOKEN` par le canal unique (§8). Jamais écrit sur le stockage du backend, dans le
  manifeste, le `docker create -e`, `argv` ou l'URL de l'exec.
- **Propagation** : `projectClaudeTokenSet` / `projectClaudeTokenDelete` posent ou retirent le jeton par
  `set-environment` (ou `-r`), seulement dans les sessions **de ce projet**. claude le prend à sa relance (pastille
  « sessions claude »).
- **Cycle de vie** :
  - supprimé avec le projet (`projectDelete`, étape idempotente) ;
  - suivi d'un déplacement ou d'un renommage : le dossier `<pid>` est renommé sous le verrou du coffre, dans la même
    action ;
  - trace « introuvable » purgée (`projectPurge`) → jeton supprimé : par la forme `{backend, catégorie, projet}`, ou par
    la forme `{backend, projet}` (catégorie inconnue) dont les catégories viennent des traces effacées — le jeton de
    chaque projet (backend, catégorie, nom) purgé, jamais celui d'un autre projet de même nom ;
  - le déplacement suit aussi la **reprise** d'un déplacement inachevé (`projectMoveResume`) : le jeton est déplacé à la
    dernière étape, comme au déplacement direct (opération idempotente, rejouable).
  - **[Limites acceptées]** la propagation en direct n'atteint que les sessions des projets de backends à conteneur ; les
    sessions tmux locales des projets de l'hôte (backend local) prennent le jeton **à la prochaine ouverture**, comme
    pour le jeton de l'utilisateur. Le jeton déposé par un administrateur dans l'App commune (`adminclaude.go`, hors
    espace d'identité) reste au niveau du compte : il n'est pas un jeton de projet.
- **Consommation** : la consommation affichée reste celle du jeton de l'utilisateur (§4). Le jeton du projet n'est lu
  qu'à sa vérification.
- **Méthodes** (§11) : `projectClaudeTokenStatus`, `projectClaudeTokenSet`, `projectClaudeTokenDelete`, `projectClaudeNoTokenSet` (v8.2.3).

#### Aucun jeton pour ce projet **[NEW v8.2.3]** (forcer `/login`)

- **But** : un projet dont claude doit se connecter par `/login` (ex. l'extension Chrome n'accepte pas un jeton). `CLAUDE_CODE_OAUTH_TOKEN`
  l'emporte sur `/login` quand il est présent ; le réglage garantit qu'il ne l'est pas.
- **Réglage** `claudeNoToken` par projet, défaut **faux** (comportement inchangé). Stockage : marqueur `vault/_claude/projects/<pid>/notoken`
  (vide, non secret, 0600, même dossier que le jeton du projet : suivi d'un déplacement/renommage, supprimé avec le projet et par `projectPurge`). Aucun réglage
  au niveau de l'utilisateur.
- **Résolution** (priorité sur toutes les autres, étape 0) : marqueur présent → **aucun jeton**, ni celui du projet ni celui de l'utilisateur, ni
  identifiants du poste ; aucun bandeau « claude sans jeton » (voulu). Même règle pour **toute identité** (l'admin est un utilisateur : règle unique) et
  tous les chemins d'ouverture (conteneur, projet de l'hôte), parce qu'ils passent par la même résolution.
- **Exclusion mutuelle** : activer le réglage **supprime** le jeton propre du projet ; poser un jeton propre (`projectClaudeTokenSet`) **retire** le réglage.
- **Propagation** : `set-environment -r` de `CLAUDE_CODE_OAUTH_TOKEN` dans la session du seul projet ; le claude déjà lancé garde sa valeur, la relance
  (`/exit`, puis `claude`, puis `/login`) prend l'effet. Les identifiants `/login` (`/space/.claude/.credentials.json`) sont conservés entre relances mais
  communs à tous les projets de l'identité.
- `projectClaudeNoTokenSet` : `{path, on: bool}` → `{ok, noToken}` ou `{ok:false, msg}` ; audit `user.vault.notoken-set|notoken-unset {kind: claude-project, project}`.
  `projectClaudeTokenStatus` ajoute `noToken: bool` (vrai : `source: "none"`).
- **Propagation du jeton de l'utilisateur** : un changement ou une suppression du jeton de l'utilisateur (§4) est propagé
  PAR projet avec le jeton effectif (projet > utilisateur) : la session d'un projet qui a son jeton propre n'est jamais
  écrasée ni privée du sien.
- **Empreinte** : l'empreinte courte du statut (comme celle du jeton de l'utilisateur) est un oracle de confirmation pour
  un jeton déjà connu ; non exploitable pour retrouver un jeton. Accepté.
- **Échec du suivi** (suppression, purge, déplacement) : dit (journal du launcher, avertissement du déplacement), sans
  valeur ; le jeton resté sous l'ancien identifiant se supprime ou se ressaisit dans les réglages du projet.
- **Audit** : `user.vault.set {kind: claude-project, project}` et `user.vault.delete {kind: claude-project, project}`.
  Jamais la valeur, empreinte courte seulement.

### Variables du navigateur dans la session **[NEW #284, LOT-4 — parité admin]**

- Les sessions des projets d'un **utilisateur** reçoivent, comme celles de l'admin, `CL_BROWSER_HINT` et
  `CL_BROWSER_PATH_MAP`, par le **canal unique** (§8).
  - La correspondance va de `/space/PROJETS/<cat>/<proj>` vers `<CL_WEB_URL>/files/<login>/<cat>/<proj>`
    (`web-server.md`, LOT-4).
  - Le hint annonce cette URL et l'appariement (`/files/__claude-launcher__/pair`), avec le texte de l'admin.
  - Pour l'admin : `<CL_WEB_URL>/files/_admin/<cat>/<proj>`.
  - L'URL est **recalculée à chaque lancement de session** : un login renommé reçoit la nouvelle.
  - **Le hint contient le jeton d'appariement du navigateur, traité comme un secret** : il passe par le canal unique,
    jamais par un `argv` (incident argv).
- **Hook SessionStart qui affiche le hint** **[NEW #284, LOT-4]** :
  - Le **template ne fournit aucun hook** : `TEMPLATE_claude/settings.json` = `{}`, et `/init-project` n'écrit dans le
    `.claude/settings.json` du projet que le modèle et l'effort. Rien n'est à changer côté template. Côté admin, c'est
    le launcher qui le pose dans le `settings.json` de `CLAUDE_CONFIG_DIR` (`SyncBrowserHook(ClaudeDir())`).
  - Pour un utilisateur, l'équivalent est posé **à chaque ouverture d'un projet** dans `/space/.claude/settings.json`
    du conteneur (son `CLAUDE_CONFIG_DIR`, commun aux projets du backend).
    - Idempotent : le hook est reconnu par son marqueur `browserHookMark`, jamais dupliqué, et les **autres hooks et
      réglages sont conservés** (même édition qu'`editBrowserHook`).
    - JSON illisible → **laissé tel quel**, rien n'est écrit. Bandeau nommé (composant d'alertes, orange) : « réglages
      de claude illisibles dans ton stockage : consigne du navigateur non installée ».
    - Lecture et écriture **par exec, sous l'uid du traitement**, en écriture sûre (`safeWrite` : temporaire puis
      renommage, aucun lien suivi), taille bornée (64 Kio en lecture comme en écriture ; au-delà, rien n'est écrit, avec
      le même bandeau).
    - La commande du hook est fixe, en `sh` pur, et n'affiche que `$CL_BROWSER_HINT` : **aucun jeton ni secret** dans
      `settings.json`.

### Canal unique des variables de session **[CHANGED — incident argv, `ab6b785`, `5a481d9`, `550e052` ; rapports `security-20261130-argv*.md`]**

1. **Règle** : **aucune valeur secrète, ou qui pourrait l'être, dans l'`argv` d'aucun processus**. Sont visés :
   `tmux new-session -e`, la valeur d'un `set-environment`, `send-keys`, et `-e` / `env` de `docker exec`,
   `podman exec` et `kubectl exec`.
   - Sont concernés : jetons GitHub (PAT, OAuth), `CLAUDE_CODE_OAUTH_TOKEN`, `EXTRA_ENVS`, `env:` du projet,
     `CL_BROWSER_HINT` et `CL_BROWSER_PATH_MAP`.
   - Le **jeton d'appariement du navigateur**, contenu dans le hint, est **traité comme un secret**.
   - Seules les variables fixes et non secrètes du launcher (`userEnvPairs` : `HOME`, `CLAUDE_CONFIG_DIR`,
     `XDG_CONFIG_HOME`…) restent en `-e` de l'exec.
2. **Canal unique** (admin et utilisateur, hub et conteneurs) :
   - la session tmux est créée **sans aucune variable** (`argv` constant) ;
   - les variables sont posées par **`tmux source-file`** d'un **fichier de commandes** `set-environment NOM "valeur"` :
     - fichier en **`0600`, sur tmpfs** (`/dev/shm` ou `$XDG_RUNTIME_DIR`), **vérifié** par `stat -f` (type `tmpfs`,
       sinon refus nommé, sans repli sur disque) ;
     - créé par `mktemp` (`O_EXCL`, nom `.cl-env.XXXXXX` imprévisible) sous `umask 077` ;
     - contenu écrit depuis le **stdin** de l'exec ;
     - supprimé par un `trap` sur **toutes** les sorties (`EXIT HUP INT TERM`) ;
     - les `.cl-env.*` de plus de 2 min sont **balayés** à chaque usage ;
   - puis le premier pane est relancé par **`respawn-pane -k`**, pour qu'il hérite des variables ;
   - **retrait** : `set-environment -r NOM`, sans valeur ;
   - **session existante** (P4) : même fichier. Les nouveaux panes et teammates héritent des variables ; le claude déjà
     lancé garde ses valeurs (pastille « sessions claude »).
   - Hub (admin, sans conteneur) : même principe dans le processus du launcher (fichier temporaire `0600` sur
     `/dev/shm`, `source-file`, suppression).
   - **[CHANGED #315, v7.1.1] Balayage du hub** : au **démarrage** de chaque point d'entrée du launcher qui pose des
     variables (interface web `RunWeb` **et** coque tmux du hub) et à son **arrêt propre**, les `.cl-env.*` orphelins de
     `/dev/shm` et `$XDG_RUNTIME_DIR` sont supprimés : fichier ordinaire (jamais un lien), de l'uid courant, droits
     `0600`, **âgé de plus de 2 min** — un fichier récent (autre processus du launcher en train de l'utiliser) n'est
     jamais touché.
3. **Échappement** : chaque valeur est entre guillemets doubles, avec `\`, `"` et `$` échappés. Un retour à la ligne, un
   `\r` ou un NUL → **refus nommé** (aucune seconde commande possible). Le nom est validé (`validEnvName`).
4. **Échec du canal** (pas de tmpfs, `source-file` en erreur) → l'ouverture continue **sans variables**, avec une note
   nommée (bandeau). Si `respawn-pane` échoue, seuls les nouveaux panes ont les variables, et la note le dit.
5. **Valeurs tapées dans le shell** (`send-keys` : exports du projet, `CLAUDE_OPTIONS`, souris, teams) :
   - uniquement des valeurs **non secrètes et validées** ;
   - `CLAUDE_OPTIONS` et `env:` du projet **refusent les motifs de secrets** (`ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_`,
     `github_pat_`, `sk-ant-`, `AKIA` / `ASIA`, `xox…`, PEM, `Bearer`), sans écho de la valeur ;
   - chez l'admin, sans recopie dans `settings.json`, aucun secret n'est tapé et un avertissement est affiché.
6. **Migration** : à l'ouverture d'une session **existante**, le launcher regarde l'`argv` du serveur tmux.
   - Tout `-e NOM=` hors de la liste blanche (`userEnvPairs`) donne une note qui ne cite **que les noms**, jamais une
     valeur.
   - **Opération obligatoire de mise à jour** (notes de version et procédure de déploiement) :
     1. fermer et rouvrir chaque projet, ou faire `tmux kill-server` dans les conteneurs de projet existants ;
     2. **rotation** des secrets qui ont pu être exposés : PAT GitHub, jeton claude, jeton d'appariement.
- Le jeton reste visible dans l'environnement des processus **du conteneur de l'utilisateur** (son propre conteneur,
  risque accepté). Il n'est jamais visible dans un `argv`, côté launcher, ni dans l'API du backend.

### git dans la session : `gh auth setup-git` (P3, choix de l'utilisateur)
- **Jeton non vide, `gh` présent dans l'image** : à chaque ouverture, le launcher exécute par exec, sous l'uid du traitement :
  `GH_TOKEN="$t" gh auth setup-git --hostname github.com`, avec le jeton lu sur stdin.
  - Cette commande écrit dans `$HOME/.gitconfig` (persistant dans `.claude/home`) `credential.https://github.com.helper` (une
    entrée vide, puis `!<chemin de gh> auth git-credential`) et la même chose pour `gist.github.com`.
  - Le helper **lit `GH_TOKEN` dans l'environnement** au moment de l'appel. La **valeur du jeton n'est jamais écrite** dans le
    `.gitconfig`. Test : canari absent du fichier.
- **Marqueur** : `/space/.claude/.cl-gh-helper-set` **[CHANGED #NEW-B — E5 : chemin réel du code, `userghinject.go:41` ; l'ancien texte disait `/space/.claude-launcher/gh-helper-set`]** est posé **seulement si** `setup-git` réussit. Le retrait décrit
  ci-dessous n'a lieu que si ce marqueur existe ; le marqueur est supprimé ensuite.
  - **Limite assumée** : un helper `gh` posé à la fois par l'utilisateur et par le launcher ne se distingue pas. Il est
    retiré au même titre.
- **Idempotent** : `setup-git` remplace ses propres entrées (`--replace-all`). Le rejouer à chaque ouverture remet le chemin
  de `gh` à jour si l'image change et ne crée pas de doublon. Les autres entrées du `.gitconfig` ne sont pas touchées.
- **Jeton changé** : rien à réécrire, puisque le helper lit l'environnement. Les nouvelles valeurs arrivent par
  `set-environment` (ci-dessus).
- **Jeton supprimé ou absent** : à l'ouverture suivante, et seulement si le marqueur existe, le launcher retire **seulement** les valeurs
  `!…gh auth git-credential` (le helper posé par `setup-git`) de `credential.https://github.com.helper` et
  `credential.https://gist.github.com.helper` (`git config --global --unset-all … '<regex>'`). **[CHANGED, audit security m2]**
  La valeur vide n'est **pas** retirée. Les helpers de l'utilisateur (`store`, `cache`…) et le reste du `.gitconfig`
  (`user.name`…) restent intacts.
- **Installation de `gh` par le bootstrap** **[BREAKING #304, LOT-2 v7.1.1 — P2]** : outil **requis** (§5 bis, étape 4),
  avant « prêt ». Échec → `tools-missing`, refus nommé, projet conservé arrêté ; « Ouvrir » relance le conteneur, donc
  un nouvel essai. **Remplace** « `gh` absent ne bloque jamais l'ouverture » et le marqueur `gh-install-tried` (15 min),
  **retirés**. Journal : `/var/log/cl-install.log` (lisible par l'uid, **[CHANGED #NEW-B]**). Images dont les dépôts
  n'ont pas gh : refus `gh:norepo` (§5 bis, étape 5), remède « image dont les dépôts proposent gh ».
- **[NEW #NEW-A — E2-B redéfini par P2, élargi par #NEW-D] Conteneur à définition antérieure** : avec gh et `sudo`
  requis, un conteneur ne tourne plus sans eux, sauf s'il a été **créé** par une version antérieure du démarrage
  (label `cl.boot` < `5` **[CHANGED #328 : 3 → 4 → 5, version courante `5`]**, ou annotation k8s `cl.boot` ≠ empreinte du script courant). Un redémarrage ne suffit pas :
  `no-new-privileges` (docker/podman) et `allowPrivilegeEscalation: false` (k8s) sont dans la définition. À « Ouvrir » :
  - **k8s, projet arrêté** : le gabarit du StatefulSet reçoit le script courant, le label `cl.boot=5` **et**
    `allowPrivilegeEscalation: true` avant le démarrage (aucun pod à tuer) ;
  - **aucune session** (`HasSession` faux) : mise à niveau sans question, ligne « conteneur créé par une version
    antérieure du démarrage : mise à niveau » ; k8s, patch du gabarit (nouveau pod) ; docker/podman, recréation
    (déroulé P27 : mêmes labels, même volume, retour arrière) ; puis attente de « prêt » ;
  - **session existante** : question du terminal d'ouverture, même forme que les questions du pool
    (`userpool.go:388-415`) : « Le conteneur a été créé par une version antérieure du démarrage (sans gh ni sudo). Le
    mettre à niveau maintenant ? La session en cours sera fermée. [o/N] » ; `o`/`y` → mise à niveau ; autre réponse, ou pas d'entrée
    interactive → ouverture sans gh, bandeau « gh absent : Ferme puis Ouvre le projet pour terminer son démarrage » ;
  - **[NEW LOT-2, cycle 2] jamais de rétrogradation** : un label `cl.boot` (gabarit k8s ou conteneur) **supérieur** à
    la version courante n'est pas « antérieur ». L'objet n'est pas touché, par exemple s'il a été créé par un launcher
    plus récent ;
  - **[NEW LOT-2, cycle 2] session illisible** (contrôle `HasSession` en échec) = session **possible** : question
    `[o/N]`, défaut non ;
  - **[NEW LOT-2, cycle 2] recréation docker/podman** :
    - image du conteneur illisible → recréation **abandonnée**, conteneur inchangé, bandeau ;
    - options illisibles (`cpus`, mémoire, `pids_limit`, `shm_size`, `gpus`…) → **défauts du backend**, avec une ligne
      `⚠` visible dans le terminal d'ouverture ;
  - **[CHANGED #328] texte selon la version** : la question et le bandeau ci-dessus (« sans gh ni sudo », « gh
    absent ») valent pour `cl.boot` < `3`. Pour `cl.boot` = `3` (gh et `sudo` présents, mais pas de phase `env`), ils
    deviennent : « Le conteneur a été créé par une version antérieure du démarrage (paquets et setup du projet non
    appliqués au démarrage). Le mettre à niveau maintenant ? La session en cours sera fermée. [o/N] » et le bandeau
    « environnement du projet non appliqué : le conteneur doit d'abord être mis à niveau (Ferme puis Ouvre le
    projet) ». Un refus n'est **jamais** suivi d'une seconde question sur l'environnement (§5 bis) ;
  - **[NEW #328, GATE LOT-4] `cl.boot` = `4` → `5`** (la v5 ajoute le mode `files` de l'état transitoire, **dormant
    depuis v7.2.0** : le script est inchangé, le launcher ne déclenche plus ce mode, §4 bis ; §5 bis
    « Paramétrage de l'environnement du projet » ; la v4 a déjà gh, `sudo`, la phase `env`, les paquets et le
    `setup`) :
    - question : « Le conteneur a été créé par une version antérieure du démarrage (sans le démarrage « fichiers
      seulement »). Le mettre à niveau maintenant ? La session en cours sera fermée. [o/N] » ;
    - bandeau sur refus : « mise à niveau du conteneur reportée : Ferme puis Ouvre le projet » (**[CHANGED v7.2.0]** les
      réglages d'un projet fermé ne dépendent plus de la définition du conteneur, §4 bis) ;
    - un refus n'empêche **pas** le dépôt de l'environnement quand le conteneur **attend** en phase `env` (dépôt
      seul) ; conteneur déjà prêt avec un environnement changé : pas de redémarrage ni de seconde question, bandeau
      « environnement modifié non appliqué : ouvre le projet après la mise à niveau du conteneur » (§5 bis)
      **[CHANGED 20261204, revue addendum 5 — remplace « un refus empêche »]** ;
  - **[REMOVED v7.2.0, #363] projet fermé et état transitoire « fichiers »** : plus de mise à niveau sans question
    d'un conteneur fermé pour un réglage ; un projet fermé n'est plus démarré pour lire ou écrire ses fichiers (§4 bis) ;
  - question analogue pour un **environnement du projet changé** sur un conteneur à jour (§5 bis : redémarrage
    seulement) **[NEW #NEW-C, CHANGED #328]** ;
  - seulement le conteneur de l'appelant (contrôle `cl.user`, §5), jamais un exec en root.
- **`gh` absent** (conteneur antérieur, redémarrage refusé) : `GH_TOKEN` injecté quand même, aucun `.gitconfig` modifié,
  bandeau ci-dessus.
- **Échec de `setup-git`** : bandeau « configuration git impossible : `<première ligne filtrée>` » (`ScrubMessage`), ouverture
  poursuivie.

### Risque accepté : `sudo` dans un conteneur d'utilisateur **[NEW — P5' tranché le 2026-12-02, #NEW-D LOT-2]**
- **Décision** : `sudo` sans mot de passe pour l'uid du traitement, **pendant le démarrage et dans la session**. claude,
  tmux et `on_start` tournent sous l'uid (jamais root par défaut) et peuvent lancer `sudo` au besoin. C'est le modèle du
  conteneur de l'admin v7.0.0 (pod root, `sudo NOPASSWD`, `bootstrap.sh:71`, pas de `no_new_privs`), appliqué aux
  utilisateurs.
- **Texte du risque accepté** (recopié mot pour mot dans l'ADR `docs/adr/0001-sudo-conteneur-utilisateur.md`, le
  `CHANGELOG` et la mémoire du projet) :
  « Dans le conteneur d'un projet d'utilisateur, l'uid du traitement dispose de `sudo` sans mot de passe, pendant le
  démarrage (`setup`) et dans toute la session (terminal, `on_start`, claude). claude et la session tournent sous l'uid,
  mais toute commande peut passer root par `sudo`, avec les capacités du conteneur (`CHOWN`, `DAC_OVERRIDE`, `FOWNER`,
  `SETUID`, `SETGID`). Root peut alors :
  - lire, modifier et changer le propriétaire de tout ce qui est monté : sous docker/podman, le volume entier du backend
    (tous ses projets et `.claude`) ; sous k8s, le projet et `.claude` ;
  - si le backend monte le stockage de l'admin (point C de #316), en faire autant des projets et du `.claude`
    (identifiants) de l'admin ;
  - contourner la garde du stockage (`.cl-owner`, I1, #313) ;
  - falsifier les marqueurs et les journaux de son conteneur ;
  - utiliser les binaires setuid ;
  - laisser des processus root actifs ;
  - en cas de faille du noyau, viser l'hôte en uid 0.
  Un `env.yaml` cloné que l'utilisateur approuve (`setup`, `on_start`) a les mêmes droits. Restent protégés :
  - le cloisonnement du conteneur (espaces de noms, cgroups, seccomp `RuntimeDefault`) ;
  - aucune capacité au-delà des cinq **[CHANGED v8.2.4]** et du profil de droits posé par l'administrateur pour l'identité (`container-security.md`) ;
  - aucun jeton ServiceAccount ;
  - aucun montage de l'hôte ni des volumes des autres utilisateurs (hors stockage partagé) ;
  - les jetons du hub, hors du conteneur ;
  - le sceau d'approbation (clé du hub) ;
  - le réseau, inchangé. »
  — **accepté explicitement par l'utilisateur le 2026-12-02** (P5' du GATE 2, rév. 3 : « sudo pendant le bootstrap
  accepté, claude tourne en tant que user mais aura la possibilité de lancer des commandes en sudo au besoin »).
- **Mise en œuvre** :
  - conteneur sans `no-new-privileges` (docker/podman : `--security-opt=no-new-privileges` retiré ; k8s :
    `allowPrivilegeEscalation: true`, admis par le profil PodSecurity `baseline`) ;
  - `setpriv` (pid 1 final, `setup`, execs de session, `on_start`) **sans** `--no-new-privs`, toujours avec
    `--reuid/--regid --clear-groups --inh-caps=-all` ;
  - `sudo` outil requis ; sudoers sur le **nom réel** de l'entrée `passwd` de l'uid (celle de l'image, sinon `cl`
    créée), par le démarrage root (§5 bis, étape 4, #330) ;
  - capacités inchangées (les cinq). Si `sudo` exige `AUDIT_WRITE` dans une image (`unable to send audit message`
    bloquant), c'est à constater en QUALIF ; ajouter cette capacité serait une décision nouvelle.
- **Ce que deviennent les gardes du stockage (I1, `.cl-owner`, #313, #314)** : elles ne protègent plus contre
  l'utilisateur lui-même, qui peut faire `sudo chown`. Elles restent utiles :
  - au **démarrage**, avant toute commande de l'utilisateur : un `run_as` changé, ou un stockage d'une autre identité,
    est refusé au lieu d'être repris silencieusement par le root du launcher ;
  - pour que le launcher lui-même ne change **jamais** la propriété des données d'un autre ;
  - comme diagnostic (refus nommé).
  Elles sont gardées telles quelles.
- **Ce qui reste fiable côté launcher** : il ne fait pas confiance au contenu du conteneur. Il lit les fichiers par
  exec, bornés (64 Kio) ; le sceau d'approbation est vérifié avec la clé du hub ; jetons par canal unique. Les marqueurs
  (`ready`, `setup-*`) sont falsifiables par l'utilisateur, mais seulement pour **son** conteneur.
- **Revues caduques** : l'audit `security` du LOT-1 (91/100) et l'analyse du point C de #316 supposaient une session
  sans root. **Audit `security` obligatoire au LOT-2** (modèle `sudo`, stockage partagé, gardes, execs), puis au LOT-4 (paquets,
  `setup`).

### Milestones d'un projet d'utilisateur
- Le dépôt vient de `remote.origin.url`, lu par l'exec de la carte (ligne `O`, 500 caractères au plus). Il est analysé par le
  launcher : `github.com` seulement, formes https et ssh, identifiants (userinfo) retirés. Sinon : pas de milestones.
- Le launcher fait 4 appels REST : milestones, issues ouvertes, PR ouvertes, dernière release. Ils partent en `net/http` vers
  `api.github.com`, avec le jeton en mémoire ; aucun processus `gh` du launcher.
  - Sémaphore dédié aux utilisateurs, `userMsSem` (2 en vol, tous utilisateurs confondus), distinct de `MsSem` de l'admin.
  - Clé du cache = projet + empreinte du jeton (4 premiers octets du SHA-256, jamais le jeton). Un changement de jeton
    donne donc une nouvelle lecture ; les entrées d'une autre empreinte sont purgées.
  - Le résultat est présenté par le composant de l'admin.
- Sans jeton : la carte affiche « milestones : jeton GitHub absent ». Un `401` donne « milestones : jeton refusé par GitHub ».
- **[CHANGED #325, v7.1.1] Milestone « en cours »** (carte Milestone et badge « ⚑ », admin et utilisateur — même code
  `milestoneState`) : règle du panneau milestone du template (v0.7.1, « règle stricte, sans repli ») — **en cours** =
  le milestone ouvert portant une `due_on`, le plus ancien daté ; **à publier** = ce milestone daté quand toutes ses
  issues sont fermées ; **sans aucune `due_on`** : jamais de milestone en cours ni « à publier », quels que soient les
  labels de phase → « aucun milestone en cours » et la liste des milestones en attente. Phases reconnues = celles du
  panneau : `PLANNING`, `PLAN A VALIDER`, `PRET`, `EN COURS`, `EN REVIEW`, `EN QA`, `LOT A VALIDER`, `VALIDE`,
  `A PUBLIER`, `DONE`.

- Audit : `user.github.mode {mode}`, `user.vault.set {kind: github, login}`, `user.vault.delete {kind: github}`,
  `auth.token.ignored {reason}`. Jamais de valeur ni d'empreinte complète.
- Hors périmètre (#281) : clone d'un dépôt privé avec ce jeton (issue de suivi).
- **Présentation** : les bandeaux de ce paragraphe passent par le composant d'alertes existant de l'admin (`alerts` du
  snapshot de l'utilisateur), en **orange**, **non cliquables** et non masquables.
  - Un bandeau par type : `github-gh` (`gh` absent), `github-tmux` (canal des variables en échec, ou `respawn-pane` en échec), `github-oauth` (jeton de la connexion
    absent), `github-expire` (échéance ou expiration), `github-setup` (échec de `setup-git`), `github-vault` (coffre non
    conforme), `github-misc` (autre).
  - Les notes de la dernière ouverture remplacent les précédentes.
  - Le choix du jeton (`github_token` de `config.json`) lu pour ces bandeaux est gardé en cache 5 s ; `githubTokenMode`
    invalide ce cache.
  - La boîte GitHub reprend la page Launcher de l'admin
  (maquette M1 A). L'organisation du navigateur n'est pas modifiée.

## 9. Routage par utilisateur (P1) — formes livrées en LOT-2

- Une identité → son espace : une instance d'état d'interface par utilisateur (créée à la première connexion, libérée
  10 min après le dernier client). SSE, terminaux et `/files` sont filtrés par identité : chaque client ne reçoit que
  les événements de son espace (`hello` et `ping` compris), plus de diffusion commune. Admin et modes sans identité :
  inchangés.
- **Instance d'un utilisateur** (LOT-2) : méthodes servies `clientInfo`, `init`, `setPrefs`, `setTheme`, `configFiles`,
  `configOpen`, `configValidate`, `configSave` (fichier `backends.yaml` de l'espace seulement). Méthodes R1 → refus R1 ;
  autres → `error` « … indisponible dans votre espace » (projets, coffre et tests de backend arrivent en LOT-3).
- `init` (utilisateur) : `{state: {rows: []}, cards: null, help, prefs (config.json › affichage), server, access, user, space}`.
- `clientInfo` : `{remote, access, user, space}`.
- `space` = `{admin: bool, login, backends: [{name, type}], empty: bool, error?}`. `empty` vrai → « Ajoute ton premier
  backend ». Jamais d'identifiant numérique ni de chemin serveur.
- `/files/…` pour un utilisateur : `404` en LOT-2 (aucun projet) ; servi par exec à partir de LOT-3.2 (§6).
- Un utilisateur ne voit que ses backends et projets. L'admin voit son espace (la racine) ; il ne voit pas les espaces
  des autres (méthode `userList` seulement, §11).

## 10. Backend injoignable **[NEW / CHANGED LOT-5]** (#259)

| État d'un backend | Condition | Interface |
|---|---|---|
| `ok` | dernier sondage réussi | normal |
| `unreachable` | **3 échecs consécutifs** du sondage (E3, attente croissante de 10 s à 5 min) de type réseau : refus de connexion, délai, DNS, TLS injoignable | projets de la **trace** affichés « ⊘ injoignable depuis … » (nom et catégorie seulement : l'état vit sur le backend), actions désactivées avec la raison, Purger disponible |
| `forbidden` | identifiants refusés : `401`, jeton révoqué, certificat client ou CA expiré, `Unauthorized` du moteur | « identifiants à renouveler » + lien vers la fiche du backend |
| `degraded` | `403` sur un verbe requis, PVC ou volume absent | message précis : verbe et ressource, ou « PVC <nom> absent » |
| `refused` | ssh en mode serveur (§3) ; **[NEW v7.2.0]** pool dont le volume n'est pas partagé (§3 « Pools », raison `shared`) | « ssh interdit en mode serveur » ; « backend refusé : le volume « `<v>` » n'est pas partagé entre les machines du pool « `<p>` » (`<m2>` ne voit pas le repère écrit sur `<m1>`) » + remède (ci-dessous) |
| `paused` **[NEW]** | backend mis **en pause** par l'utilisateur (`paused: true`, ci-dessous) | « ⏸ en pause » ; aucun sondage, aucune alerte, actions désactivées avec « backend en pause : reprends-le dans sa fiche » |

- **Classement** : sur le **code ou le type** d'erreur (code HTTP de l'API k8s ou du moteur, erreur réseau ou TLS typée), **jamais** sur un texte de sortie.
  - `forbidden`, `degraded` et `refused` sont posés **dès le premier** sondage qui les constate.
  - **[NEW v7.2.0] `refused` pour volume non partagé** (pool déjà enregistré) :
    - constaté au démarrage du launcher, à chaque `backendTest` et à l'enregistrement ;
    - remède affiché : « rends ce volume partagé sur chaque machine (NFS, MooseFS monté puis volume `local` en
      `o=bind`), regroupes-y les dossiers `PROJETS/` des machines, puis « Tester » » ;
    - projets affichés « backend refusé » (depuis la trace, comme pour ssh) ; **rien n'est arrêté ni supprimé**
      (conteneurs, dossiers et volumes intacts sur leurs machines) ;
    - refusés avec la raison : Ouvrir, F5, réglages, création, suppression, déplacement ; **seul « Fermer »** reste
      permis pour un conteneur en marche ;
    - aucun compagnon de fichiers (§4 bis) n'est créé ; levée au premier test qui voit le repère sur toutes les
      machines (une machine injoignable ne conclut rien).
  - `unreachable` est posé après 3 échecs réseau consécutifs.
  - Un seul succès → `ok`.
- **`since`** : date du **premier** échec de la série (pour `unreachable`), ou du constat (autres états). Elle est
  transmise dans `rowUnreach {backend, state, reason, since}` (arbre) et dans `backendStates` (fiche).
- **Page Backends** : la colonne « État » existante affiche `ok` / « injoignable depuis … » / « identifiants à
  renouveler » / « droits insuffisants : <verbe> » / « ⏸ en pause ». Pour un utilisateur, `backendStates` est
  alimenté par le sondeur, en plus des secrets manquants (`secret_missing`).
- **Terminaux** : un exec coupé (terminal d'un projet ouvert) donne :
  - une ligne dans le terminal : « ⊘ backend <nom> injoignable — nouvelle tentative dans N s (session tmux intacte sur
    le backend) » ;
  - l'onglet reste ouvert, **déconnecté**, et la saisie est refusée avec la raison ;
  - **nouvelle tentative au rythme du sondeur**, une seule en vol par onglet. Au retour, **rattachement automatique**
    à la **même** session tmux (`tmux -C attach`), avec la ligne « ✓ rattaché » ;
  - **même session seulement** : même objet (nom et date de création du conteneur ou du pod) et même session tmux.
    Sinon, la ligne « projet redémarré ou arrêté : Ouvrir pour le relancer », **sans démarrage** (P20) ;
  - fermer l'onglet arrête les tentatives ;
  - pas de tentative tant que le backend est `paused`.
- **Écritures** refusées hors ligne, avec la raison, **jamais mises en file** : actions de projet, `projectApply`,
  `configSave` d'un projet, terminal.
- **Alerte après 5 min** (décision utilisateur Q1) : **une alerte par backend** (`backend-<nom>`, composant d'alertes,
  orange) : « backend <nom> injoignable depuis 5 min ».
  - Elle est **non masquable** (pas de ✕) tant que le backend reste `unreachable`.
  - Elle est **retirée seule** au retour (`ok`) ou à la mise en pause.
  - Les états `forbidden` et `degraded` ont la même alerte (« identifiants à renouveler » / « droits insuffisants »),
    immédiate et non masquable.
- **Backend éteint volontairement : mise en pause** (contournement de l'alerte non masquable, sans la rendre masquable) :
  - case « En pause » dans la fiche du backend (Mes paramètres › Backends), écrite `paused: true` dans **son**
    `backends.yaml` (liste blanche §3) ;
  - effets : sondage, découverte, alertes et tentatives des terminaux **arrêtés** ; projets de la trace affichés « ⏸ en
    pause » ; rien n'est arrêté ni supprimé sur le backend ;
  - la reprise (case décochée) relance un sondage immédiat ;
  - audit `backend.paused` / `backend.resumed`.
- **Audit** (sans secret, sans message brut) :
  - `backend.unreachable {backend, state, since}` au passage dans un état autre que `ok` ;
  - `backend.ok {backend, duration}` au retour ;
  - `backend.paused`, `backend.resumed`.
- **Pools** : l'état est **par machine** (« injoignable (peut-être sur m1, m2) », §5). L'alerte de 5 min vise le backend
  quand **toutes** ses machines sont injoignables, sinon une alerte nomme les machines en cause.
- **Admin** : inchangé (diagnostics actuels de ses backends). L'alerte de 5 min pour ses backends distants est une
  proposition pour plus tard.

## 11. Méthodes web **[NEW / CHANGED]**

| Méthode | Rôle | Effet |
|---|---|---|
| (existantes) `configOpen/Save/Validate` sur `backends.yaml`, `secretSet/Delete/Status`, `backendTest`, `create`, `open`, `refresh`… | user | **portée = espace de l'identité** ; fichiers de l'admin réservés à l'admin (R1 inchangée) ; `refresh` démarre un projet arrêté (§5) |
| `userBackendAdd` | user | **création atomique** d'un backend avec ses secrets (§3 « Création ») ; validation complète, puis écriture tout ou rien ; réponse `{ok, backend, warnings}` ou `{ok:false, field, code, msg}` ; aucun test automatique |
| `userBackendRemove` | user | retire la déclaration **et** le coffre sous le même verrou (coffre orphelin purgé ; « backend inconnu » sans l'un ni l'autre ; échec de suppression du coffre → erreur « réessaie ») ; plafond des dépôts (60/min) ; ses projets disparaissent de l'arbre (traces purgées après confirmation), rien n'est supprimé chez l'utilisateur |
| `configModel` / `configOpen` / `configValidate` / `configSave` `{kind: "config.conf"}` | user | **[CHANGED #281]** espace de l'utilisateur → `config.json` › `conf`, modèle filtré par la liste blanche (§7 bis) ; clé hors liste → refus nommé ; audit `user.config.save {kind, keys}` (noms seulement) |
| `configOpen` / `configValidate` / `configSave` `{kind: "env.yaml"}` | user | **[NEW #281]** `users/<uid>/env.yaml` (champs de l'`env.yaml` du launcher seulement, §7 bis) ; audit `user.config.save` |
| `configSave` `{kind: "backends.yaml"}` avec `pools:` / `pool` | user | **[NEW #285]** sa propre rubrique `pools:` (§3 « Pools ») **hors R1** ; bornage de chaque adresse obtenue ; refus nommés ; audit `user.backend.pools {pools, hosts}` (noms seulement) |
| `backendTest` (backend sur un pool) | user | **[CHANGED #285]** un résultat par machine (`steps` préfixés par la machine) ; un jeton du plafond par minute **par machine**, `429` nommé si le reste est insuffisant |
| `claudeTokenStatus` | user **et admin** (par compte, §4) | **[NEW #286]** `{set, sha256, since, usage: {ok, err?}}` (§4) ; jamais de valeur. Utilisateur : + `source` (`token`\|`none`). Admin : + `source` (`token`\|`hub`\|`none`, source effective de l'injection), `tokenSet`, `usageSource` (`hub`\|`none`), `usageNote` (texte affiché dans la boîte) |
| `claudeTokenSet` / `claudeTokenDelete` | user **et admin** (coffre du compte) | **[NEW #286]** `{token}` → vérifié puis écrit dans `vault/_claude/` (§4) ; `{ok, since}` ou `{ok:false, msg}` ; plafond des dépôts (60/min) ; audit `user.vault.set {kind: claude}` / `user.vault.delete {kind: claude}` |
| `backendStates` | user | **[CHANGED #259]** par backend : `{state: ok\|unreachable\|forbidden\|degraded\|refused\|paused, since, reason, machines?}` (§10), plus `secret_missing` comme avant ; jamais de message brut. **[NEW v7.2.0]** `reason: shared` pour un pool non partagé ; champ `companion: {state, phase?, kind?, msg?, image, missing?, machine?, since?, retryAt?}` (§4 bis) — `since` : RFC3339, depuis quand l'état dure (vu par ce launcher, conservé tant que `state`/`kind` ne changent pas) ; `retryAt` : RFC3339, prochain nouvel essai des outils standard (seulement avec `missing`) ; pour `state: refused` (pool non partagé), `since` du backend = début du refus |
| `githubTokenStatus` | user | **[NEW #281]** `{mode, pat: {set, sha256, login, expires}, oauth: {available, present, since, expires}}` (§8) ; jamais de valeur de jeton |
| `githubTokenMode` | user | `{mode: pat\|oauth}` (§8) ; `oauth` refusé avec sa raison si `available` est faux ; effet à la prochaine ouverture (pastille « sessions claude ») |
| `githubPatSet` | user | **[NEW #281]** `{token}` → vérifié (`GET /user`), écrit dans le coffre ; réponse `{ok, login, expires, warning?}` ou `{ok:false, msg}` ; plafond des dépôts (60/min) |
| `githubPatDelete` | user | **[NEW #281]** supprime le PAT du coffre ; `{ok}` |
| `usage` (état d'interface) | user | **[NEW #281]** consommation et connexion du backend du projet sélectionné, dans les champs existants de l'admin (`usage`, `usageMsg`, `stale`, `login`, `loginBad`, §4) ; aucun champ ni composant nouveau |
| `projectPurge` | user | efface la trace d'un projet introuvable (§5) ; jamais de suppression sur le backend |
| `backendCompanionRecreate` **[NEW v7.2.0, #363]** | user (propriétaire du backend) | `{backend}` → drain puis recréation du compagnon de fichiers (§4 bis), sans toucher au stockage ; `{ok}` ou `{ok:false, msg}` (« attente de N opérations en cours » au-delà du drain) ; audit `backend.companion.recreate {backend}` |
| `projectStart` **[REMOVED 20261204, #353]** | — | retiré : plus de démarrage « fichiers seulement » sur choix de l'utilisateur (§5 bis) |
| `projectDeleteInfo` **[NEW #344, CHANGED v7.2.0]** | user, admin | état, **vérification git par le compagnon** (toute identité ; backend LOCAL : adaptateur local — **[CHANGED v8.0.0]**, v7 : « user ; admin : en local »), éléments supprimés et conservés, jeton ; **ne démarre jamais rien** ; compagnon ou git indisponible → `{ok:false, msg}` nommé (`project-delete.md` §2) |
| `projectDelete` **[CHANGED #344]** | user, admin | suppression à jeton, dossier sur option, étapes idempotentes, audit `project.delete` (`project-delete.md` §2) |
| `projectClaudeTokenStatus` **[NEW v8.1.0, #287]** | user, admin (projet de son espace) | `{path}` → `{set, sha256, since, source: "project"\|"user"\|"hub"\|"none", unreadable?: bool}` : `source` = source effective à la prochaine ouverture (§8 « Jeton claude propre à un projet ») ; jamais de valeur |
| `projectClaudeTokenSet` / `projectClaudeTokenDelete` **[NEW v8.1.0, #287]** | user, admin | `{path, token}` / `{path}` → vérifié comme `claudeTokenSet`, écrit chiffré, propagé aux sessions du seul projet ; `{ok, since}` ou `{ok:false, msg}` ; plafond des dépôts (60/min) ; audit `user.vault.set\|delete {kind: claude-project, project}` |
| `projectClaudeNoTokenSet` **[NEW v8.2.3]** | user, admin | `{path, on}` → `{ok, noToken}` ; pose/retire le marqueur « aucun jeton » (§8) ; coché : jeton propre supprimé ; session du projet : `set-environment -r` ; audit `user.vault.notoken-set\|notoken-unset` |
| `projectGithubTokenStatus` **[NEW v8.2.3]** | user, admin (projet de son espace) | `{path}` → `{set, sha256?, login?, expires?, source: "project"\|"user"\|"none", unreadable?, host?: true}` ; `host` = projet de l hôte : jeton propre sans effet (l interface le dit) ; jamais de valeur |
| `projectGithubTokenSet` / `projectGithubTokenDelete` **[NEW v8.2.3]** | user, admin | `{path, token}` / `{path}` → vérifié par `GET /user`, écrit chiffré, propagé à la session du seul projet ; `{ok, login, expires?}` ou `{ok:false, msg}` ; plafond des dépôts (60/min) ; audit `user.vault.set\|delete {kind: github-project, project}` |
| `userList` **[REMOVED v8.1.0]** | — | remplacée par `accountList` (`accounts.md` §5) |

- **[BREAKING v7.2.0]** ligne de `tree` : champ `filesOp` et état `files` retirés (`desktop-dispatch.md`).
- Audit : `user.backend.add/remove`, `user.vault.set`, `user.github.mode`, `auth.token.ignored`, `backend.unreachable/ok`, `backend.refused`, `backend.companion.recreate`, `project.refreshstart`,
  `project.purge`.

## 12. Sécurité — règles vérifiables

1. Le processus du launcher n'exécute **aucun** `git` ni lecture de fichier sur le stockage d'un utilisateur tiers (test :
   espace tiers simulé, traçage des appels `exec.Command` / `os.Open`).
2. Kubeconfig avec `exec` ou `auth-provider` → refus à l'enregistrement (test).
3. Compte k8s trop puissant → avertissement avec la Role minimale, enregistrement accepté (P19, faux `SelfSubjectAccessReview`). ssh (type, `ssh://`, pool ssh) en mode serveur : écarté au chargement avec diagnostic, refusé à l'enregistrement ;
   conservé en mode poste (tests des deux modes).
4. docker/podman sans TLS ou sans vérification : accepté avec l'avertissement « root sur l'hôte » (test du texte) ;
   `unix://` pour un utilisateur → refus.
5. Coffre : `0700`/`0600`, jamais journalisé ni rendu (test) ; chiffrement = dette.
6. Aucune donnée d'un utilisateur visible par un autre (SSE, terminaux, `/files`, état) — test d'isolement critique.
7. Jeton OAuth, jeton claude (`setup-token`, #286) : jamais écrits hors du coffre (le jeton claude) ni sur disque (le jeton OAuth), ni dans un journal. Test canari : recherche dans `audit.jsonl`, les journaux, `users/`,
   tout `settings.json`, le `.gitconfig` du conteneur (qui ne garde que le helper `gh` ; les helpers de l'utilisateur sont
   intacts après un retrait), l'`argv` et l'URL des `kubectl`/`docker` factices, et les réponses au
   navigateur. Il n'est présent que dans le stdin de l'exec. En-tête ignoré dans chacun des cas de `auth.md` §2 (test).
8. `/files` d'un projet arrêté → `404` sans démarrage ; F5 → démarrage sans session claude ; aucun arrêt automatique ;
   le sondage ne relance jamais un projet arrêté (P20 tranché).
10. **Aucune donnée projet dans le launcher** : `users/<uid>/` ne contient que `backends.yaml`, `vault/`, `config.json`,
   `env.yaml` (§7 bis), `traces.json` (champs de §2 seulement) — test de schéma. Purger n'émet aucune commande vers le backend.
11. Identifiants **collés** seulement : aucune API ne lit un chemin local ; contrôles PEM/YAML/taille (test).
13. **[NEW #281 cycle 2]** Config de l'utilisateur (§7 bis), tests de table :
   - `CLAUDE_OPTIONS` avec un caractère interdit → refus ;
   - `EXTRA_ENVS` avec un nom réservé (dont `GH_*`, `GIT_CONFIG*`) ou un `$` dans la valeur → refus ;
   - canari d'`EXTRA_ENVS` absent de l'`argv` et de l'URL de l'exec ;
   - `CTR_STOP_ON_EXIT` avec exec en erreur → aucun arrêt ;
   - repli tmux (`-e` en échec) → variables présentes après `respawn-pane`.
12. Approbation : un `trust.json` sans HMAC valide (forgé, copié pour un autre contenu, clé changée) est ignoré et
   l'approbation redemandée (tests) ; la clé d'approbation n'est jamais envoyée au backend.
9. Aucun PVC ni volume créé ou supprimé par le launcher (test : kubectl/docker factices, aucun `create pvc` / `volume create`).
14. **[NEW v7.2.0, #363] Compagnon de fichiers** (§4 bis), tests :
   - jamais vu comme un projet : absent de la découverte, des traces, du quota, de la charge d'un pool et de la purge
     (labels sans `cl.launcher=ng2`) ;
   - aucune commande en root sur le contenu : chaque exec d'opération passe à l'uid du projet (`exec -u` / `setpriv`) ;
   - aucune écriture hors `PROJETS/<cat>/<proj>/` (seule exception : le repère `PROJETS/.cl-companion/id` du test de
     pool) ; jamais de création d'un dossier de projet absent hors création du projet ;
   - `.claude` **jamais monté**, sauf **repli moteur ancien** docker/podman (§4 bis, risque accepté) : alors état exposé
     (`claudeVisible`, ligne « Compagnon »), audit `backend.companion.fallback`, et **garde de chemin** qui refuse
     `/space/.claude` et tout chemin hors `/space/PROJETS/<cat>/<proj>` (test : chemin piégé vers `.claude`, lien,
     `..` → refus sans commande émise) ;
   - aucun démarrage du conteneur d'un projet pour un réglage, un affichage ou une suppression (aucun `start`, `scale`
     ni `CL_START_MODE`) ;
   - `UserBootstrapScript` et son empreinte inchangés ; `UserToolsEssential` inclus à l'identique ; aucun sudoers dans
     le compagnon ;
   - pool non partagé : refusé à l'enregistrement, `refused` s'il est déjà enregistré, seul « Fermer » permis.
