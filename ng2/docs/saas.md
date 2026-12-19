# Launcher multi-utilisateur : modèle de référence (v7.1.0)

> Guides liés : [Backends de l'utilisateur](backends-utilisateur.md) · [Déploiement dans Kubernetes](kubernetes.md) ·
> [Coffre des secrets](secrets.md) · [Architecture](architecture.md) · [README](../README.md).
> Contrats faisant foi : `contracts/user-backends.md`, `contracts/web-server.md`, `contracts/auth.md`, `contracts/helm-values.md`.

Ce document décrit **le modèle tel qu'il est livré en v7.1.0** sur le launcher de cluster. Il se lit seul : une personne qui
déploie, administre ou utilise le launcher n'a pas besoin de l'étude d'origine. L'étude #184 et l'historique par lot sont
en annexes, en fin de document.

**Sommaire**

- [Résumé](#résumé)
- [1. Le modèle en une page](#1-le-modèle-en-une-page)
- [2. Identité et rôles](#2-identité-et-rôles)
- [3. Ce que le launcher garde, ce qui vit chez l'utilisateur](#3-ce-que-le-launcher-garde-ce-qui-vit-chez-lutilisateur)
- [4. Backends de l'utilisateur](#4-backends-de-lutilisateur)
- [5. Cycle de vie d'un projet](#5-cycle-de-vie-dun-projet)
- [6. Niveaux de réglage](#6-niveaux-de-réglage)
- [7. Jetons et secrets](#7-jetons-et-secrets)
- [8. Fichiers des projets (`/files`)](#8-fichiers-des-projets-files)
- [9. Backend injoignable, pause et terminaux](#9-backend-injoignable-pause-et-terminaux)
- [10. Exploitation](#10-exploitation)
- [11. Limites et risques acceptés en v7.1.0](#11-limites-et-risques-acceptés-en-v710)
- [12. Ce qui n'est pas livré](#12-ce-qui-nest-pas-livré)
- [Annexe A. Étude #184 (origine du modèle)](#annexe-a-étude-184-origine-du-modèle)
- [Annexe B. Historique par lot](#annexe-b-historique-par-lot)

---

## Résumé

- Un seul launcher de cluster sert **plusieurs personnes**. Chaque personne authentifiée (compte GitHub) a **son espace** :
  ses backends, son coffre, ses réglages et la trace de ses projets.
- **La plateforme ne fournit ni stockage ni calcul.** Chaque utilisateur déclare ses propres backends (un cluster Kubernetes
  ou un moteur docker / podman) avec ses propres accès, et ses projets tournent dans des conteneurs sur ces backends.
- Le launcher **ne lit jamais** le stockage d'un utilisateur et n'y exécute rien en dehors du conteneur de son projet.
- L'administrateur est un utilisateur comme les autres, avec en plus l'administration du serveur (rubrique « Administration »).
- Les secrets d'un utilisateur (PAT GitHub, jeton `claude setup-token`, identifiants de backend) sont rangés dans son coffre,
  **en clair** (dette suivie en #279), et transmis aux sessions par un canal qui n'expose aucune valeur dans une ligne de commande.

---

## 1. Le modèle en une page

Le chemin d'une requête, de la personne jusqu'au stockage de son projet :

```mermaid
flowchart LR
  N["Navigateur de la personne"] --> I["Ingress interne ou externe"]
  I --> O["oauth2-proxy (sidecar)<br/>authentifie GitHub"]
  O -->|"identité : login GitHub"| L["Launcher<br/>écoute en boucle locale seulement"]
  L -->|"exec fixe : kubectl, docker, podman"| B["Backend de l'utilisateur<br/>API k8s ou moteur"]
  B --> C["Conteneur du projet"]
  C --> S[("Stockage de l'utilisateur<br/>PVC ou volume, nommé par lui")]
```

Règles qui découlent de ce schéma :

- **Le launcher n'écoute qu'en boucle locale.** Seul le sidecar d'authentification le joint. Une requête qui n'en vient pas
  ne reçoit aucune identité.
- **Aucun processus du launcher ne lit le stockage d'un utilisateur** (ni `git status`, ni `.git/config`, ni hooks). Tout
  passe par le conteneur du projet, qui tourne **sur le backend de l'utilisateur**.
- **Le launcher ne crée, ne nomme et ne supprime aucun stockage** : il utilise le PVC ou le volume que l'utilisateur
  a déclaré et créé.
- **Pas de jeton de ServiceAccount dans les pods projets** : un pod ne voit que le dossier de son projet et son dossier
  `.claude` (montés en `subPath`).

---

## 2. Identité et rôles

- **Fournisseur** : GitHub, via oauth2-proxy. Le login (`X-Forwarded-User`) est la seule identité lue. Les autres en-têtes
  d'identité sont ignorés.
- **Identifiant de l'espace** : `github-<id numérique>`. Le login est résolu en identifiant numérique et mis en cache 24 h.
  Un login dont l'identifiant change est refusé jusqu'à action de l'administrateur. Le login sert à l'affichage et, depuis
  v7.1.0, dans l'adresse des fichiers (§8).
- **Deux rôles** : `admin` et `user`. Les listes `auth.admins` et `auth.users` du chart les désignent. Sans administrateur
  GitHub, `admin@local` (compte local, mot de passe généré par le chart) sert d'administrateur, **depuis l'hôte interne seul**.
- **L'administrateur est un utilisateur avec des droits en plus** : même boîte « Mes paramètres », mêmes jetons, même
  coffre (par compte), même injection dans ses sessions. Il ajoute l'onglet « Administration ».
- **Ce qu'un utilisateur ne peut jamais faire** : modifier la plateforme (ingress, image, ressources du serveur, comptes),
  voir les espaces des autres, ou écrire dans la racine de l'administrateur. Les méthodes d'administration (R1) répondent
  « réservé à l'administrateur ».
- **Login renommable** : avant de renommer ou de supprimer un compte GitHub, retirer son login de `auth.admins` et
  `auth.users`, sinon un autre compte peut reprendre le login et hériter de l'espace.

---

## 3. Ce que le launcher garde, ce qui vit chez l'utilisateur

Le launcher garde **l'état de l'espace**, pas les projets. L'espace d'un utilisateur est, sous la racine de l'administrateur :

```
users/<identifiant>/
├── backends.yaml     backends de l'utilisateur, images et défauts (§4)
├── vault/            identifiants : kubeconfig, certificats, PAT GitHub, jeton claude (§7)
├── config.json       réglages de l'utilisateur (affichage, jeton GitHub, section conf)
├── env.yaml          ajouts communs aux conteneurs de l'utilisateur
└── traces.json       trace des projets vus : backend, objet, nom, catégorie, dates
```

| Vit dans l'espace du launcher | Vit chez l'utilisateur, sur son backend |
|---|---|
| Ses backends et leurs identifiants | Le dossier du projet (fichiers, dépôt git) |
| Son coffre, ses réglages, ses pools | Le dossier `.claude` (connexion, teams, conversations) |
| La trace des projets vus (une ligne par projet) | Les conteneurs (pods ou moteur), leur état et leurs annotations |
| Son état d'affichage (sélection, préférences) | L'état git, les milestones lus, le clone |

La trace ne contient **que** : backend, nature (`k8s`, `docker`, `podman`), nom de l'objet, projet, catégorie, date de première
et de dernière vue. Aucun chemin, aucune branche, aucun état git. Elle sert à afficher un projet dont l'objet a disparu (§5).

Les rangements de ce modèle suivent une règle : **ce qui concerne un projet vit sur le backend, sur l'objet ou dans son
dossier ; ce qui concerne l'utilisateur vit dans son espace du launcher.** La seule exception est la trace.

---

## 4. Backends de l'utilisateur

Un backend est une **connexion sortante** du launcher vers l'API d'un backend que l'utilisateur possède.

| Type | Connexion | Identifiants (coffre) | Refusé |
|---|---|---|---|
| `k8s` | URL de l'API du kubeconfig, namespace obligatoire | kubeconfig à jeton (ServiceAccount) ou certificat client | `exec:` et `auth-provider:` dans le kubeconfig (une commande exécutée par le launcher) |
| `docker` | `host: tcp://hôte:port` | TLS : CA, certificat, clé (si activé) | `unix://`, moteur local, `ssh://` |
| `podman` | `tcp://` (API compatible docker, TLS via un proxy) | idem docker | idem docker |
| `ssh` | — | — | **Refusé pour tous** en mode serveur |

- **Stockage nommé par l'utilisateur** : `pvc` (k8s, PVC RWX **existant**) ou `volume` (docker/podman, volume **existant**).
  Le projet y est monté en `subPath` (k8s) ou en volume entier sur `/space` (docker/podman).
- **Pools** (docker/podman) : une liste de machines, avec la même adresse modèle `tcp://{}:2376`. Limites : 10 machines par
  pool, 5 pools (réglables par l'administrateur). Le volume est **local à chaque machine** : voir §11.
- **Création en une seule action** : un backend et ses identifiants s'enregistrent ensemble, ou rien n'est écrit.
- **Vérification** : `backendTest` contrôle la connexion, les droits (`SelfSubjectAccessReview` pour k8s) et le volume.
  Un compte trop puissant donne un **avertissement**, pas un refus.
- **Mise en pause** : un backend éteint volontairement se met en pause (§9). Rien n'y est arrêté ni supprimé.

Procédure pas à pas (Role minimale, TLS docker, pools, dépannage) : [Backends de l'utilisateur](backends-utilisateur.md).

---

## 5. Cycle de vie d'un projet

```mermaid
stateDiagram-v2
  [*] --> Decouvert: objet cl.user trouvé sur un backend
  Decouvert --> Arrete: conteneur à l'arrêt
  Arrete --> Ouvert: Ouvrir ou F5
  Ouvert --> Arrete: fin de claude ou Fermer
  Ouvert --> Injoignable: backend ne répond plus
  Injoignable --> Ouvert: retour, même session tmux
  Decouvert --> EnPause: backend mis en pause
  EnPause --> Decouvert: reprise du backend
  Arrete --> Introuvable: objet supprimé hors du launcher
  Introuvable --> [*]: Purger, efface la trace seulement
```

Règles :

- **Découverte** : un projet est un objet du backend qui porte le label `cl.user`. Rien n'est installé chez l'utilisateur.
- **Relance** : seuls **Ouvrir** et **F5** relancent un conteneur. Le launcher ne démarre jamais un projet pour lire ses données.
- **Pas d'arrêt automatique** (P17). Une option, `CTR_STOP_ON_EXIT`, arrête les conteneurs de l'utilisateur à la fin de claude,
  mais seulement si l'absence de session tmux est **certaine** ; une erreur ou un délai ne déclenche rien.
- **Purger** n'efface que la trace du launcher. Il ne supprime **rien** sur le backend.
- **Échec d'environnement** (outils manquants, bootstrap refusé, réseau) : le projet et son objet sont **conservés, arrêtés**,
  avec la cause nommée. Rien n'est supprimé, et « Ouvrir » réessaie. Seuls l'annulation et l'échec d'un clone ou d'un `git init`
  défont ce qu'ils ont créé. Détail : [backends-utilisateur.md](backends-utilisateur.md#4-bis-créer-et-ouvrir-un-projet--le-démarrage).
- **Reprise de session** : la dernière conversation est lue dans le conteneur en marche, selon `RESUME_MODE`
  (`never`, `ask`, `always`) et `RESUME_MAX_AGE_H`.
- **Pools** : le projet reste sur la machine où son conteneur est trouvé. Sinon il part sur la machine la moins chargée
  hors drain. Un conteneur trouvé sur plusieurs machines pose une question, et une seconde confirmation avant toute suppression.

---

## 6. Niveaux de réglage

```mermaid
flowchart TB
  P["Plateforme<br/>bornes du chart, défauts du launcher"] -->|"surcharge"| U["Utilisateur<br/>config.json conf, env.yaml, backends.yaml"]
  U -->|"surcharge"| J["Projet<br/>objet sur le backend, env.yaml du projet"]
  J --> V(["Valeur effective<br/>champ par champ"])
```

- **Valeur effective** : celle du projet si elle est posée, sinon celle de l'utilisateur, sinon celle de la plateforme.
  Décidé champ par champ.
- **Bornes** : une borne de la plateforme (par exemple `users.maxProjects`) ne se surcharge jamais. Une valeur hors borne est
  refusée nommément, à l'enregistrement **et** à l'usage.
- **Hérités en direct** : affichage, Claude Code, reprise, conteneurs communs. Changer la valeur de l'utilisateur change
  tous les projets qui n'ont pas d'exception.
- **Copiés à la création** : backend, image, ressources, uid. La valeur de l'utilisateur est recopiée **sur l'objet** quand
  le projet est créé, car le projet doit rester complet sur son backend. Changer ensuite le défaut **ne modifie pas** les
  projets existants (point PC1 : recommandation retenue, à confirmer). Un écart est visible dans les réglages du projet, et
  « ↺ défauts du backend » aligne un projet.
- **Pages** : « Mes paramètres » (espace de la personne) et, pour l'administrateur seul, « Administration » (plateforme). Un
  réglage n'a qu'un écran par niveau.

---

## 7. Jetons et secrets

### Qui détient quoi

| Secret | Où il est rangé | Qui le fournit | Transmis aux sessions |
|---|---|---|---|
| PAT GitHub | coffre de l'espace (`vault/_github/token`, `0600`, en clair) | l'utilisateur, vérifié auprès de GitHub avant enregistrement | `GH_TOKEN` et `GITHUB_PERSONAL_ACCESS_TOKEN`, pour `gh` et `git` |
| Jeton GitHub de connexion (mode `oauth`) | **mémoire seulement** | la connexion GitHub (en-tête de l'authentification) | idem, expiré seulement sur preuve (401 de GitHub, #418) |
| Jeton `claude setup-token` | coffre (`vault/_claude/token`, `0600`, en clair) | l'utilisateur, vérifié à l'enregistrement | `CLAUDE_CODE_OAUTH_TOKEN` |
| Identifiants des backends | coffre de l'espace (kubeconfig, TLS) | l'utilisateur | jamais aux sessions |
| Variables `EXTRA_ENVS` et `env:` | configuration de l'espace ; `env:` du projet dans son `env.yaml` | l'utilisateur ou le dépôt | oui, pour les noms autorisés |

### Le jeton `claude setup-token`

- Il se crée sur **votre poste** avec `claude setup-token`. Il commence par **`sk-ant-oat01-`** et vaut **environ un an**.
- **Régénérer un jeton révoque le précédent** : collez le nouveau dans la boîte « Claude ».
- Il est vérifié à l'enregistrement, puis n'est **jamais réaffiché**. Une alerte signale un jeton vieux de 11 mois.
- Une **clé API** (`sk-ant-api…`) est refusée : ce n'est pas le bon jeton.
- **Il est exposé à toutes les sessions de projet de l'utilisateur**, sur tous ses backends. Un dépôt cloné malveillant peut donc
  le lire. Ne le collez qu'en le sachant.
- La consommation est **lue par les en-têtes de limites** d'une requête minimale, une par lecture. Chaque lecture prend
  environ un jeton sur le quota. La cadence minimale est de **300 s** pour une lecture par jeton.

### Le canal unique

Les valeurs ne passent **jamais** dans une ligne de commande (`argv`), une URL, un journal ou un message d'erreur :

```mermaid
flowchart LR
  V["Coffre de l'espace<br/>0600, en clair"] -->|"lu par le launcher"| M["Mémoire du launcher"]
  M -->|"stdin d'une commande fixe"| F["Fichier tmpfs 0600<br/>supprimé aussitôt"]
  F -->|"tmux source-file"| S["Session tmux du projet"]
  S --> P["claude et ses teammates"]
  M -. "jamais" .-> X["argv, URL, journal, navigateur"]
```

- La session est créée **sans variable**. Les variables sont posées ensuite depuis le fichier, qui est créé en `0600`,
  sur tmpfs (`/dev/shm` ou `$XDG_RUNTIME_DIR`), puis supprimé.
- **Sans tmpfs**, les variables ne sont pas posées et une note le dit : rien n'est écrit sur disque.
- Les valeurs non secrètes (options de claude, variables du projet validées) restent tapées dans le terminal, après
  validation. Un nom sensible (`ANTHROPIC_*`, `*_PROXY`, `LD_*`, `NODE_OPTIONS`…) est refusé pour `EXTRA_ENVS` et `env:`.
- `env:` (fichier `env.yaml` du projet) est **versionné avec le dépôt** : il ne doit contenir **aucun secret**. Une valeur qui
  ressemble à un secret (jetons GitHub, `sk-ant-`, clés AWS, Slack, clé privée PEM, `Bearer`) est refusée, sans que la valeur soit
  répétée. Pour un secret, utilisez `EXTRA_ENVS` dans la configuration de l'espace.
- Un projet cloné passe par l'**approbation** de son `env.yaml` (empreinte HMAC liée à la clé de l'utilisateur) : le résumé
  liste les variables avec leur nom, leur valeur et leur origine.

### Ce qui reste visible

- Les valeurs sont lisibles dans l'environnement de la session et dans `/proc/<pid>/environ` des processus du **même uid**.
  C'est inhérent à une session : le conteneur de l'utilisateur est son propre périmètre.
- Un secret d'avant le correctif d'argv reste lisible dans l'`argv` du serveur tmux tant que la session existe : voir §10.

---

## 8. Fichiers des projets (`/files`)

- **Adresse** : `/files/<identité>/<catégorie>/<projet>/<chemin relatif>`, segments encodés.
  - `<identité>` : le login GitHub en minuscules pour un utilisateur ; `_admin` pour tous les administrateurs (ils partagent
    le même espace).
  - Exemple : `https://launcher.example/files/alice/guide/p1/README.md`.
- **Accès** : le segment `<identité>` doit être celui de la session. Un autre espace renvoie **`403`** sans rien révéler de
  l'existence du projet. Le partage entre espaces est prévu en v7.3.
- **Résolution** : noms exacts de l'arbre, puis repli sans casse s'il n'y a qu'un projet correspondant. Deux projets identiques
  dans le même espace donnent `404` (ambigu).
- **Anciennes formes** : `/files/<catégorie>-<projet>/…` (admin) et `/files/<catégorie>/<projet>/…` (utilisateur) sont
  redirigées en `301` vers la nouvelle forme, **jusqu'à v7.2.0**. La forme courte `/files/<projet>/…` de l'utilisateur est supprimée.
- **Renommage d'un login** : la nouvelle adresse est annoncée à **chaque session** par la consigne `CL_BROWSER_HINT`. Un lien
  écrit avec l'ancien login ne donne jamais le projet d'un autre.
- **Lecture seule**, traversée et liens symboliques sortants refusés, CSP `sandbox`, `nosniff`, `no-store`.
- **Consigne du navigateur** : un hook `SessionStart` posé par le launcher dans `/space/.claude/settings.json` des conteneurs
  d'utilisateur annonce cette adresse. Le template n'en fournit aucun.

---

## 9. Backend injoignable, pause et terminaux

| État d'un backend | Condition | Ce que voit la personne |
|---|---|---|
| `ok` | dernier sondage réussi | normal |
| `unreachable` | 3 échecs réseau consécutifs (attente croissante de 10 s à 5 min) | projets en « ⊘ injoignable depuis … » |
| `forbidden` | identifiants refusés (401, jeton révoqué, certificat expiré) | « identifiants à renouveler » |
| `degraded` | 403 sur un verbe requis, PVC ou volume absent | verbe ou ressource en cause |
| `refused` | ssh en mode serveur | « ssh interdit en mode serveur » |
| `paused` | mis en pause par l'utilisateur | « ⏸ en pause » |

- **Classement** : sur le code ou le type d'erreur, jamais sur un texte de sortie. Un seul succès ramène à `ok`.
- **Alerte** : après 5 min en `unreachable`, une alerte orange, **non masquable**, par backend. Elle disparaît seule au retour
  ou à la mise en pause. `forbidden` et `degraded` donnent une alerte immédiate, elle aussi non masquable.
- **Pause** : une case « En pause » dans la fiche du backend. Elle coupe le sondage, les alertes et les tentatives. Rien n'est
  arrêté ni supprimé sur le backend. La reprise relance un sondage immédiat.
- **Terminaux** : un terminal coupé reste ouvert, **déconnecté**, avec la saisie refusée et la raison. Il retente au rythme du
  sondeur, une seule tentative à la fois. Au retour, il se **rattache à la même session tmux**, à condition que l'objet
  (nom et date de création) et la session soient les mêmes. Sinon : « projet redémarré : Ouvrir pour le relancer », sans démarrage.
- **Écritures hors ligne** : refusées avec la raison, jamais mises en file.

---

## 10. Exploitation

### Mise à jour : opération obligatoire (incident argv)

Les sessions créées avant le correctif (`ab6b785`, `5a481d9`, `550e052`) gardent leurs valeurs dans l'`argv` du serveur tmux,
lisible par tous les processus de l'hôte. Après la mise à jour :

1. **Fermez puis rouvrez chaque projet en marche**, ou exécutez `tmux kill-server` dans son conteneur, ou recréez le conteneur.
   Un bandeau signale une session ancienne à la réouverture.
2. **Faites tourner** les secrets : le PAT GitHub, le jeton `claude setup-token`, les secrets de `EXTRA_ENVS` et de `env:`,
   et le jeton d'appariement du navigateur.
3. Vérifiez que le conteneur a un **tmpfs** (`/dev/shm` ou `$XDG_RUNTIME_DIR`). Sans lui, les variables ne sont pas posées.

La production n'a jamais reçu ces versions : la v7.0.0 ne contient pas ces mécanismes.

### Durées de session

| Réglage (`values-<env>.yaml`) | Effet | Défaut |
|---|---|---|
| `auth.sessionDuration` | durée du cookie oauth2-proxy | `8h` |
| `auth.sessionRefresh` | renouvellement du cookie | `1h` |
| `externalIngress.sessionDuration` | session de l'accès externe | voir `helm-values.md` |

Le jeton GitHub de connexion expire **8 h** après sa réception, quel que soit le cookie. Un PAT reste conseillé pour les
sessions longues.

### Quotas et bornes

- `users.maxProjects` (défaut 30), `users.maxBackends` (défaut 10), `users.backendTestsPerMinute` (défaut 6).
- `users.maxPools` (défaut 5) et `users.maxPoolHosts` (défaut 10).
- `users.runAs` (défaut `2000:2000`) : uid du traitement des conteneurs des utilisateurs, non root.
- Vérifications du jeton `claude setup-token` : 6 par minute et par compte, 30 par minute au total.
- `USAGE_REFRESH_SEC` : au moins 300 s pour une lecture par jeton.

---

## 11. Limites et risques acceptés en v7.1.0

- **Coffre en clair** (#279) : les identifiants de l'espace sont lisibles par quiconque lit la racine du stockage partagé.
- **Jeton `claude setup-token` exposé à tous les projets** de son propriétaire, dépôts clonés compris.
- **Volume local à chaque machine** (pools) : un conteneur disparu repart sur une autre machine, avec un dossier éventuellement
  **vide**. Un volume partagé (NFS, par exemple) est conseillé.
- **Dossier `.claude` commun** : tous les projets d'un même stockage partagent la même configuration claude et les mêmes conversations (accepté en v7.1.0, isolé par identité en v8).
- **Partage d'un backend** : un backend peut servir à plusieurs personnes. Ce partage est sous la responsabilité de celui qui le
  déclare. Les projets ne sont **pas isolés** entre eux sur ce backend (même uid, mêmes `.claude`). La v8 isolera chaque identité.
- **Comptes administrateurs non isolés** : même uid et mêmes sessions. Un administrateur qui s'attache à une session utilise le jeton de celui qui l'a ouverte.
- **Consommation affichée de l'administrateur** : celle des identifiants du hub (instantané commun à tous les clients). Le
  jeton collé sert à l'injection, pas à l'affichage (#290).
- **Injection sur l'hôte** : le jeton `claude` de l'administrateur n'est injecté que dans ses sessions en conteneur (#290).
- **Incident argv** : tant que les sessions anciennes ne sont pas recréées, les valeurs qu'elles portent restent lisibles (§10).
- **`GITHUB_TOKEN` de l'administrateur** est encore écrit dans le `settings.json` commun (#288).
- **Login GitHub renommable** (§2).

---

## 12. Ce qui n'est pas livré

| Élément | Où il est suivi |
|---|---|
| Partage d'un projet entre utilisateurs (lecture ou accès complet) | v7.2.0, #245 |
| Consommation de l'administrateur par son propre jeton, bandeaux `claude-*`, injection sur l'hôte | v7.2.0, #290 |
| Jeton par projet | #287 |
| Jeton GitHub de l'administrateur | #288 |
| Options de pod de l'administrateur | #289 |
| Limites par utilisateur (profil) | #246 |
| Demandes d'inscription et attribution de profil par l'administrateur | #247, #278 (v7.2.0) |
| Isolation par identité (chaque personne sur son propre namespace) | v8 |

**Modèle sans agent** : le cadrage de #184 prévoyait un agent d'espace sur le backend de chaque utilisateur (annexe A).
Le GATE 2 de la v7.1.0 (2026-11-26) a retenu le modèle **sans agent** : le launcher pilote lui-même les backends k8s, docker et podman, et ssh
est refusé. Le partage et l'isolation fine restent ouverts.

---
## Annexe A. Étude #184 (origine du modèle)

Étude d'architecture décidée pour #184, conservée telle quelle. Elle explique pourquoi le modèle a cette forme ; la section 1 du document ci-dessus en est la version à jour.

### 1. Ce qui est mono-pilote aujourd'hui

Le launcher identifie une instance par `hôte:uid:socket` (`core/owner.go`), et `CL_HUB_NAME` désigne le hub. Il n'a aucune
notion d'utilisateur humain, de rôle ni de quota (hors quota claude.ai du compte unique et limites techniques du web).

| Domaine | Aujourd'hui | Ce que le multi-utilisateur casse |
|---|---|---|
| tmux et hub | Sockets et sessions à nom fixe. En cluster, les sessions vivent dans les pods projets. | Qui peut s'attacher à quelle session (autorisation), mode lecture seule. |
| Pilote et présence | `@cl_owner` + TTL de 20 s désigne une instance, pas une personne. | Le partage « full » doit porter une identité utilisateur. |
| État du hub | `projects.json`, `trust.json`, `moves.json` et préférences partagés par tous les hubs. | À partitionner par utilisateur. |
| `config.conf` | Fichier bash sourcé : réglages plateforme et personnels mêlés. | Séparer réglages plateforme (admin) et utilisateur, en données (YAML ou JSON) : un script sourcé pour un compte tiers exécuterait du code. |
| Coffre | Un seul coffre en clair, par backend. | Secrets par utilisateur (clés ssh, kubeconfig, jeton git). |
| Jeton GitHub | `GITHUB_TOKEN` global, diffusé dans un unique `settings.json`. | Un jeton par utilisateur, injecté dans ses sessions seulement. |
| `CLAUDE_CONFIG_DIR` | Un dossier, une connexion claude.ai, des teams. | Un dossier par utilisateur. |
| Accès web | Un seul état d'interface (sélection, préférences) pour tous les clients. | Une identité par requête, une autorisation par méthode et par projet, un état par session. |
| Chart Helm | Un PVC RWX à la racine, un Role du namespace, pods projets sans label utilisateur. | Un volume par utilisateur, label `cl.user`, NetworkPolicy entre utilisateurs, aucun jeton de ServiceAccount dans les pods projets. |
| Backends | Un `backends.yaml` global, stockage supposé monté au même chemin partout. | Backends par utilisateur, avec ses identifiants. |
| Lectures directes | Le launcher lit lui-même `git status`, `.git/config`, milestones, `/files`. | Ces lectures se font dans l'agent de l'utilisateur, jamais dans le processus partagé. |

#### Constats de sécurité

- **F1 — coffre visible depuis tout pod projet** (préexistant). Le manifeste montait chaque volume à sa racine. Les pods
  voyaient donc les clés ssh, les kubeconfigs, `backends.yaml` et la config claude de tous. **Corrigé en v7.0.0** : seuls le
  dossier du projet et `CLAUDE_CONFIG_DIR` sont montés en `subPath` (`kubernetes.md` §8b).
- **F2 — exécution de code via les dépôts.** `git status` dans un dépôt dont un tiers contrôle `.git/config`
  (`core.fsmonitor`, filtres) exécute une commande dans le processus du launcher, avec ses secrets. Acceptable en
  mono-utilisateur, inacceptable en multi-locataire. Règle n°1 : **le plan de contrôle n'exécute rien dans le contenu d'un
  utilisateur**.
- **F3 — `/files` et liens symboliques.** Un lien posé par A vers l'espace de B serait servi par un service de fichiers
  commun. Même règle : le service de fichiers doit vivre dans l'agent.
- **F4 — `config.conf` est sourcé par bash.** Pour des réglages utilisateur, il faut un format de données.

---

### 2. Réponses aux questions de #184

#### Q1 — Modèle d'isolation

| Option | Principe | Verdict |
|---|---|---|
| A. Launcher par utilisateur provisionné | Un StatefulSet et un PVC par utilisateur ; portail et opérateur à construire | Isolation forte, mais partage difficile, #249 exige quand même un agent, ClusterRole nécessaire |
| B. Launcher unique multi-locataire, accès direct aux stockages | Un seul processus pour tous | Disqualifiée : F2 et F3 en plein, #249 impossible sans agent |
| **C. Plan de contrôle + agent par utilisateur** | Le plan de contrôle garde identité, comptes, limites et interface ; l'agent garde l'espace de l'utilisateur | **Recommandée** : isolation des données par construction, réponse native à #249 |
| D. Portail relais + launcher auto-hébergé | Chaque utilisateur héberge son launcher | Rien chez l'opérateur, mais pas de backends plateforme ; variante de C, ouverte plus tard |

Risques de C : un protocole plan de contrôle ↔ agent à versionner ; la latence des métadonnées (l'agent pousse ses
événements au lieu d'être interrogé) ; un composant de plus à déployer ; un jeton d'agent devenu secret critique.

#### Q2 — Identité

- **Fournisseur** : GitHub OAuth d'abord (tous les utilisateurs ont un compte GitHub). L'OIDC générique reste possible en
  changeant la configuration du proxy.
- **Où** : oauth2-proxy **en sidecar** du pod, le launcher n'écoutant qu'en boucle locale : l'usurpation d'en-tête est
  impossible par construction.
- **Clé** : cible de **v7.1.0** : l'identifiant numérique GitHub (stable), le login servant à l'affichage. **En v7.0.0, l'identité repose sur les logins** (`auth.admins`, `auth.users`) : un login renommable est donc un risque accepté (voir § 6). Pas d'utilisateur système par personne.
- **Rôles** : `admin` (réglages plateforme, comptes, limites) et `user`. Partage par projet (`owner`, `full`, `readonly`) en v7.2.0.

#### Q3 — Secrets par utilisateur

- Les secrets d'un utilisateur vivent **dans son espace**, côté agent (jeton git, clés ssh, kubeconfigs, connexion claude.ai),
  chiffrés au repos. Le plan de contrôle ne garde que l'identité, le registre et le jeton d'agent.
- La saisie passe par l'interface puis part à l'agent, qui écrit. Aucune relecture.
- Pour v7.1.0, un Secret Kubernetes par utilisateur est une alternative acceptable (D8).

#### Q4 — Montages

- Chaque utilisateur a un espace : `PROJETS/`, `.claude/`, `.config/` personnel. En v7.1.0 : `<racine>/users/<id>/`, monté en
  `subPath` dans ses seuls pods.
- Le quota de taille relève du stockage (quota par dossier), pas du launcher.
- Un projet commun n'est jamais monté deux fois : le partage passe par l'autorisation et le relais du plan de contrôle.

#### Q5 — Paramètres

| Plateforme (admin) | Utilisateur (son espace, YAML ou JSON) |
|---|---|
| Fournisseur d'identité, admins, inscription | Couleurs, dispositions, thème, `CLAUDE_OPTIONS` |
| Backends plateforme, ressources par pod | Ses backends (v7.3.0), ses secrets |
| Limites par défaut et par compte | Organisations, template préféré, variables de ses projets |
| Exposition (ingress, URL publique), image | — |

`config.conf` reste la configuration du mode poste et de l'espace de l'admin.

#### Q6 — Ressources et coûts

Les limites portent sur deux compteurs : projets créés (taille du registre) et projets ouverts en parallèle (pods en cours).
CPU et mémoire restent fixés par pod. Pas de ResourceQuota par utilisateur en namespace partagé (D9). L'agent hébergé peut
passer à zéro réplique sans session active.

#### Q7 — Sécurité

- Rien ne répond sans identité. Autorisation sur chaque méthode et chaque projet. Règle R1 : les écritures sensibles sont
  réservées aux administrateurs authentifiés.
- Réseau : NetworkPolicy en refus entre pods d'utilisateurs différents ; agents joignant seulement le plan de contrôle
  (connexion sortante) ; pas de jeton de ServiceAccount dans les pods projets.
- Audit : journal nominatif (login GitHub) des connexions, écritures, ouvertures et partages.
- Règle n°2 : les pods projets ne voient que l'espace de leur propriétaire.

#### Q8 — Compatibilité

Le mode poste (hub tmux Linux, exe Windows, fenêtre native) reste mono-utilisateur, sans identité, et inchangé. En cluster,
l'interface « espace de projets » a deux implémentations : locale (comportement actuel) et agent.

---

### 3. Architecture retenue pour #249

Le stockage fourni par l'utilisateur ne doit pas être monté chez le launcher. Quelqu'un côté stockage doit donc faire les
lectures : c'est un **agent d'espace**.

- **Quoi** : le binaire ng2 en sous-commande `agent`, qui réutilise `core` (projets, git, milestones, attention, fswatch,
  clone, fichiers bornés à l'espace, sessions sur les backends de l'utilisateur).
- **Où** : v7.1.0, un pod par utilisateur dans le namespace de la plateforme ; v7.3.0, sur le backend de l'utilisateur, à côté
  de son stockage.
- **Lien** : connexion **sortante** de l'agent vers le plan de contrôle (WebSocket sur HTTPS), authentifiée par un jeton
  d'agent révocable. Elle passe derrière NAT et pare-feu, sans port ouvert chez l'utilisateur.
- **Protocole** : requêtes (projets, fichiers, création, clone, ouverture de session), événements poussés (git, attention,
  état des sessions), flux de terminal (v7.3.0), négociation de version. Contrat à créer au plan de v7.1.0.
- **Terminaux** : backend joignable par la plateforme → attachement direct comme aujourd'hui ; backend privé → flux relayé
  par l'agent (v7.3.0).
- **Hors ligne** : l'agent absent donne des projets « injoignables », sans perte.

---

### 4. Découpage en milestones

| Milestone | Objectif | Issues et nouvelles issues |
|---|---|---|
| **v7.0.0** Accès authentifié | Le launcher de cluster n'accepte plus rien sans identité GitHub autorisée ; pods projets sans coffre ; ingress externe derrière l'authentification ; ce document | #172, #184, N1 (identité, audit), N2 (R1), N3 (pods projets, F1), N4 (ingress externe) |
| **v7.1.0** Comptes et espaces | Plusieurs comptes approuvés, chacun avec ses projets, sa connexion claude.ai, son jeton git, ses réglages, sur le backend k8s de la plateforme | N5 agent d'espace, N6 état d'interface par session, N7 registre des comptes, #247 demandes de compte, #244 liste par utilisateur, N8 cloisonnement des pods, #248 config par compte, N9 secrets par utilisateur, #246 limites, N10 mise en veille |
| **v7.2.0** Partage | A partage un projet avec B, en lecture seule ou en accès complet, révocable | #245, N11 lecture seule côté serveur, N12 pilote = utilisateur |
| **v7.3.0** Stockage utilisateur | L'utilisateur branche son stockage et ses backends ; la plateforme n'y accède jamais | #249, N13 agent auto-hébergé, N14 backends de l'utilisateur, N15 terminaux relayés, N16 agent hors ligne |

Dépendances : v7.1.0 dépend de v7.0.0 (identité, R1, pods sans coffre) ; v7.2.0 et v7.3.0 dépendent de v7.1.0. Ordre
v7.2.0 / v7.3.0 : à décider (D11).

Les estimations de chaque milestone (fichiers touchés, complexité) et les lots ont été faits au plan de chaque milestone,
pas ici.

---

### 5. Décisions

#### 5.1 Arbitrées pour v7.0.0 (décidé)

Ces points sont tranchés par l'utilisateur. Ils priment sur les recommandations du cadrage. Référence : `plan-v7.0.0` (P1 à P11).

| Point | Arbitrage retenu pour v7.0.0 |
|---|---|
| **P1** Authentification | Activée par défaut (`auth.enabled: true`). `false` reste permis : lecture seule des réglages depuis l'interface, ingress externe refusé. |
| **P2** Rôles | Deux listes : `auth.admins` et `auth.users` (rôles `admin` et `user`). |
| **P3** Audit | Une entrée par appel ; les méthodes fréquentes sont agrégées par minute. |
| **P4** R1 (recentrée, addendum 2) | `admin` = serveur et options globales. `user` libre sur ses projets et ses backends. Coffre, clés et `known_hosts` réservés à l'admin en v7.0.0 ; « ses secrets » viendront en v7.1.0. |
| **P5** Montages des pods projets | Dossier du projet et `.claude` seulement (`CLAUDE_CONFIG_DIR`). |
| **P6** Pods en marche | Les pods en marche à l'ancien modèle sont conservés et signalés (carte, diagnostic). |
| **P7** Adresse annoncée | L'hôte externe, quand il est activé. |
| **P8** Application GitHub | Une GitHub App à deux URL de retour (interne et externe). Sous réserve que GitHub accepte une URL en `.local` (vérification en QUALIF). |
| **P9** Compte local `admin@local` | Activé par défaut, sur l'hôte interne seul. |
| **P10** Compte local sur l'externe | Jamais, ni par le proxy ni par le launcher. |
| **P11** Mot de passe local | Généré par le chart ; un `existingSecret` bcrypt reste possible en option. |
| **P12** Origine publique partagée | QUALIF et PROD publiées sous `https://coupel.net/claude-qualif` (sous-chemin d'un hôte partagé avec d'autres applications). Le risque d'origine partagée (une XSS dans une autre application de `coupel.net` contrôle le launcher) est **accepté** par l'utilisateur. La recommandation contraire, un sous-domaine dédié, n'est pas retenue. |
| **P13** HSTS | Non posé quand un sous-chemin est utilisé (il s'appliquerait à tout `coupel.net`). |
| **Clés GitHub** | `auth.existingSecret` (recommandé), et valeurs Helm `auth.github.clientId` / `clientSecret` ajoutées en LOT-3 (dans `PRIVATE/<ENV>/values-local.yaml`, jamais commitées). |

#### 5.2 Recommandé ou à décider (v7.1 et au-delà)

Ce tableau donne la **recommandation** du cadrage pour les milestones suivants. Rien n'y est tranché.

| Décision | Recommandation | Alternatives écartées |
|---|---|---|
| **D1** Modèle d'isolation | C : plan de contrôle + agent par utilisateur | A (ClusterRole, partage difficile), B (F2, F3, #249 impossible), D (pas de backends plateforme) |
| **D2** Mise en œuvre de l'authentification | oauth2-proxy en sidecar, launcher en boucle locale | Proxy séparé + Traefik forwardAuth (identité par en-tête, NetworkPolicy à tenir), OIDC intégré (code à auditer) |
| **D3** Fournisseur d'identité en v7.0.0 | GitHub OAuth | OIDC générique (Keycloak, Dex), les deux |
| **D4** Jeton du launcher en mode serveur | Supprimé : identité vérifiée, `web.access` à `proxy` derrière le proxy | Second facteur par jeton (double saisie, gain faible derrière OAuth) |
| **D5** Contenu de v7.0.0 | Authentification mono-utilisateur seule | Authentification + comptes + espaces dans v7.0.0 (milestone de 70 à 100 fichiers) |
| **D6** Ingress externe en v7.0.0 | Oui, derrière l'authentification (N4) | Ingress interne seul jusqu'en v7.1.0 |
| **D7** Stockage des utilisateurs tiers | `<racine>/users/<id>`, servi par un agent hébergé | Pas d'utilisateur tiers avant le stockage fourni (#249 en v7.1.0) |
| **D8** Secrets des utilisateurs | Dans l'espace de l'utilisateur, côté agent, chiffrés au repos | Secret Kubernetes par utilisateur (à migrer en v7.3.0), coffre central (tous les secrets dans le processus partagé) |
| **D9** Cloisonnement k8s | Namespace partagé, label `cl.user`, subPath, NetworkPolicy, limites par pod | Namespace par utilisateur créé par le launcher (ClusterRole, escalade) ou pré-créé par l'admin (manuel) |
| **D10** Portée des limites #246 et inscription #247 | Compteurs sur les backends plateforme ; inscription ouverte, approbation par l'admin | Compteurs sur tous les backends ; inscription sur invitation ou organisation |
| **D11** Ordre après v7.1.0 | Partage (v7.2.0) puis stockage utilisateur (v7.3.0) | Stockage utilisateur d'abord |

Hypothèse **H1** : l'espace de l'admin reste la racine actuelle, et la cohabitation hub Linux / exe Windows / launcher de
cluster est conservée (voir [kubernetes.md](kubernetes.md) §7). Pas de migration de données.

---

## Annexe B. Historique par lot

Ajouts livrés lot par lot, conservés pour la traçabilité. Le modèle à jour est décrit au début du document.

### 6. État après v7.0.0

Livré : accès authentifié du launcher de cluster, **mono-utilisateur**. Les décisions arbitrées (P1 à P11) sont au § 5.1.
En résumé :

- **Identité** : oauth2-proxy en sidecar (P1 à P2) ; comptes `auth.admins` et `auth.users` ; identité par requête, pas de jeton.
- **Compte de secours** `admin@local` : mot de passe généré par le chart, hôte interne seulement, jamais sur l'hôte externe (P9 à P11).
- **Accès externe** : second sidecar sans compte local ; l'adresse annoncée aux sessions est l'hôte externe quand il est
  activé (P7) ; l'application GitHub accepte les deux URL de retour (P8).
- **Rôles et R1** : `admin` gère le serveur, les options globales, le coffre et les champs de `backends.yaml` qui touchent
  au pod ; `user` gère ses projets et ses backends (`contracts/auth.md` §4).
- **Journal** : `audit.jsonl` et sortie du conteneur, une ligne par appel (agrégation des méthodes fréquentes).
- **Pods projets** : dossier du projet et `CLAUDE_CONFIG_DIR` seulement, pas de jeton de ServiceAccount (`kubernetes.md` §8b).

#### Risques acceptés en v7.0.0

- **Login GitHub renommable** : avant de renommer ou de supprimer un compte, retirer son login de `auth.admins` et
  `auth.users`, sinon un autre compte peut reprendre le login.
- **Pas de locataire** : tous les utilisateurs authentifiés voient les mêmes projets et backends.
- **Pods projets en root** : les pods tournent encore en root avec les capacités par défaut. Durcissement en v7.1.0.
- **Pouvoir d'un `user`** : il exécute du code dans les pods de projets et y lit `GH_TOKEN` (`secrets.md`). Borné par
  l'interdiction des secrets du coffre et de `backends.yaml` dans les pods, mais non supprimé.
- **Stockage en clair** : le coffre reste en clair sur la racine partagée (`secrets.md`).

#### Suite

v7.1.0 apporte l'agent d'espace et les comptes utilisateur ; la première étape est le contrat `agent-protocol`, à écrire au
plan de v7.1.0.

### 7. Ajouts v7.1.0 — LOT-2 (espace par utilisateur, #255)

Ajouts factuels de LOT-2 ; la refonte du modèle (sans agent, P15, schéma M3) est au LOT-4. Contrat : `contracts/user-backends.md` §2, §9, §11.

- **Espace par utilisateur** : `<racine>/.config/claude-launcher-ng2/users/<uid>/` (0700), `<uid>` = `github-<id numérique>`.
  Il contient les backends de l'utilisateur, son coffre, ses réglages (`config.json`) et la trace des projets vus. Aucune
  donnée projet n'y est écrite.
- **Identité** : le login (`X-Forwarded-User`) est résolu en identifiant numérique GitHub, mis en cache 24 h. Un login dont
  l'identifiant change est refusé (`401` + audit) jusqu'à `ForgetUserLogin` par l'admin. API injoignable : dernier identifiant
  connu, sans identifiant connu `503`.
- **Routage** : une instance d'état par utilisateur, créée à la première connexion, libérée 10 min après le dernier client.
  SSE, terminaux et `/files` filtrés par identité. `/files` répond `404` à un utilisateur tant qu'il n'a pas de projet (LOT-3.2).
- **Instance utilisateur restreinte** : seules les méthodes listées au contrat §9 sont servies à un utilisateur. Le launcher
  lit encore les chemins globaux (backends, coffre, `projects.json` de la racine) ; une seconde application complète par
  utilisateur aurait lu l'espace de l'admin, d'où ce choix.
- **Admin** : son espace reste la racine actuelle (sans migration). `userList` (R1) liste les espaces sans identifiant numérique.
- **Éditeur de backends** (cycle 2) : « Mon espace › Backends » lit et écrit le seul `backends.yaml` de l'utilisateur
  (`configModel`, `configApply`, `backendStates`). La validation est en liste blanche (`contracts/user-backends.md` §3) : tout
  ce qui n'est pas listé est refusé sans rien écrire.
- **Administrateur de fait** : avec `auth.localAdmin.enabled`, `auth.admins` peut rester vide ; l'administration passe alors par
  `admin@local`, depuis l'hôte interne seul (`kubernetes.md` §4b, `contracts/helm-values.md`).
- **Backends de l'utilisateur** (LOT-3.1, #257) : déclaration de backends k8s et docker/podman, kubeconfig et certificats collés
  et rangés dans le coffre de l'espace (`secrets.md`), `backendTest` avec avertissements, limites `users.maxBackends` et
  `users.backendTestsPerMinute` (`kubernetes.md` §4bis), audit `backend.call`. `ssh` est refusé en mode serveur (P13).
  Contrat : `contracts/user-backends.md` §3, §7, §11.
- **Hôtes** : un utilisateur ne vise que l'Internet public ; un nom qui ne se résout pas est refusé (échec fermé). Le rebinding DNS
  entre la vérification et l'appel de l'outil reste un **risque accepté**.
- **Point ouvert avant LOT-3.2** : les plafonds de `pod.resources` / `affinity` / `nodeSelector` ne sont pas encore bornés
  (audit de sécurité M3). Le pod n'est créé qu'en LOT-3.2.
- **Création en une action** (cycle 2) : `userBackendAdd` écrit la déclaration et ses secrets tout ou rien ; `userBackendRemove`
  retire les deux ensemble. Les refus sont nommés par champ et par code (`contracts/user-backends.md` §3, §11).
- **Refus de forme** : les messages de forme d'adresse (schéma, port…) sont distincts de « adresse non autorisée », réservé
  à une plage interdite ou à un DNS en échec. L'audit `backend.refused` porte la raison (`form`, `range`, `dns`).
- **Dettes** : coffre en clair (#279) ; sondage des backends d'utilisateur (LOT-3.2 / LOT-4, non fait en LOT-3.1).

### 8. Ajouts v7.1.0 — LOT-3.3 (jeton GitHub, milestones, connexion, #281)

Contrat : `contracts/user-backends.md` §8, §4 (connexion et consommation), `contracts/auth.md` §2, `contracts/helm-values.md`.

- **Deux sources de jeton GitHub par utilisateur** : le **PAT** collé (recommandé, rangé dans son coffre, vérifié auprès de GitHub
  avant enregistrement) ou le **jeton de la connexion** (mode `oauth`). Ce dernier est gardé **en mémoire seulement**, expire
  8 h après sa première réception et n'est jamais écrit sur disque. Un PAT reste conseillé pour les sessions longues.
- **Mode `oauth` = GitHub App à installer** : l'application doit être installée sur les dépôts de l'utilisateur, avec les
  permissions dépôts et organisation en lecture. Sans cela, le jeton existe mais `gh` et les milestones n'ont accès à rien.
- **Chart `auth.passAccessToken`** (défaut `false`, `true` en QUALIF) : `--pass-access-token` sur les deux oauth2-proxy. Le
  launcher n'accepte l'en-tête `X-Forwarded-Access-Token` qu'en mode proxy, depuis le sidecar, drapeau activé, pour le rôle
  `user` ; un en-tête forgé par le client est ignoré. Valeur `true` à valider avec le vrai sidecar oauth2-proxy.
- **Injection dans la session** : `GH_TOKEN` et `GITHUB_PERSONAL_ACCESS_TOKEN` posés par stdin dans la session tmux du projet.
  Le jeton est visible dans le conteneur de l'utilisateur, jamais côté launcher ni dans l'API du backend.
- **`gh auth setup-git`** : rejoué à chaque ouverture (idempotent). Le helper lit `GH_TOKEN` ; la valeur n'est jamais écrite
  dans `.gitconfig`. Seul le helper posé par le launcher est retiré à la suppression du jeton, grâce à un **marqueur** dans le
  stockage (`gh-helper-set`, posé seulement si `setup-git` a réussi) : les `gh auth login` de l'utilisateur ne sont pas touchés.
- **Risques d'image** : `gh` absent → bandeau orange « `gh` absent de l'image », ouverture poursuivie, `.gitconfig` inchangé,
  git https demandera un mot de passe. tmux < 3.2 → le jeton n'est pas transmis (bandeau nommé). `debian:12` par défaut :
  `gh` à vérifier en QUALIF.
- **Milestones** : API REST GitHub (4 appels), sémaphore propre aux utilisateurs (`userMsSem`), cache par projet **lié à
  l'empreinte du jeton** : un changement de jeton ne sert pas l'ancien résultat.
- **Connexion et consommation par backend** : connexion testée par présence seulement (contenu de `.credentials.json` jamais
  lu) ; consommation relevée dans un conteneur **déjà en marche**, sous `AcquireExec`, au plus une fois par 5 min et par backend.
- **Page « Launcher » de l'utilisateur** : ouverte, mais limitée à la boîte GitHub ; les autres rubriques de la plateforme
  restent fermées. L'organisation du navigateur n'est pas modifiée.
- **Correction de course à l'ouverture** (c642de8) : l'état « en marche » est corrigé aussitôt dans le cache de découverte,
  la relecture se fait en fond ; la carte ne repasse plus « arrêtée » après une réouverture.
- **Dettes** : PAT en clair dans le coffre (#279) ; clone d'un dépôt privé avec le jeton hors périmètre (issue de suivi) ;
  `auth.passAccessToken` à valider en QUALIF avec le vrai sidecar.

### 9. Ajouts v7.1.0 — LOT-3.3 cycle 2 (configuration de l'utilisateur, #281)

Contrat : `contracts/user-backends.md` §7 bis, §8 (repli tmux), `contracts/auth.md` §4.

- **Parité sans nouvelle maquette** : les pages Launcher et Conteneurs de l'utilisateur sont celles de l'administrateur, filtrées
  **côté serveur** par liste blanche (17 clés). Projets, Couleurs, Pools, Poste, Maquettes et Web restent réservés. Le stockage est
  `users/<uid>/config.json` (`conf`) et `users/<uid>/env.yaml` ; aucune écriture dans `config.conf` ni dans l'`env.yaml` admin.
- **Cohérence à trois niveaux** (plateforme < utilisateur < projet) : hérités en direct pour l'affichage, Claude Code, la reprise
  et les conteneurs communs ; copiés à la création pour le backend, l'image, les ressources et l'uid (point **PC1** : un défaut
  modifié ne se propage pas aux projets existants, recommandation retenue à confirmer).
- **Reprise de session** : lue dans le conteneur en marche par exec fixe (15 s, 64 Kio), id validé, `never` / `ask` / `always`.
  Le launcher ne reçoit que l'id, la date, les noms des teammates et les drapeaux.
- **`CTR_STOP_ON_EXIT`** : désactivé par défaut ; **P17 précisé** : l'arrêt à la fin de claude n'a lieu que si l'absence de
  session tmux est certaine (`SessionAbsentSure`). Pas d'arrêt automatique ailleurs ; relance sur Ouvrir ou F5 seulement.
- **Injection de l'environnement** : `EXTRA_ENVS` par stdin (noms réservés et `$` refusés). Repli pour tmux < 3.2 par
  `set-environment` puis `respawn-pane -k` ; si le respawn échoue, seuls les nouveaux panes ont les variables.
- **Paquets sans root** : `packages` de `env.yaml` non installés dans un conteneur sans root. Installer ces paquets avec un `setup` dans `$HOME`.
- **Dette** : PC1 à confirmer par l'utilisateur ; README au dernier lot.

### 10. Ajouts v7.1.0 — LOT-3.3 cycle 3 (espaces, pools, `env:`, #281 et #285)

Contrat : `contracts/user-backends.md` §3 (pools), §5 (placement v6), §6 bis et `env:`, §7 bis (espaces), §8 (`gh` du bootstrap).

- **Espaces de réglages** : « Mes paramètres » (admin et utilisateur, chacun le sien) et « Administration » (admin seul, absent
  pour un utilisateur). Le Launcher de l'admin est scindé : clés communes d'un côté, plateforme de l'autre.
- **Pools de l'utilisateur** : `pools:` et `pool:` (docker/podman seulement, adresse `tcp://{}:2376`). Les règles de l'admin
  (`checkPools`, `usePool`) et de la v6 s'appliquent sans changement : aucun registre, aucun label `cl.host`.
  - **Plafonds** : 10 machines par pool, 5 pools ; paramétrables par l'administrateur (`users.maxPoolHosts`, `users.maxPools`),
    vérifiés à l'enregistrement et à la lecture (échec fermé).
  - **Concurrence** : `AcquireExec` (40), un appel en vol par machine, sémaphore par pool, attente croissante (10 s → 5 min) pour
    une machine injoignable. Pas de plafond propre au pool (Q2) ; le coût du sondage reste borné.
  - **Volume par machine** : local à chaque machine. Un conteneur disparu repart ailleurs avec un dossier peut-être vide.
    Le volume partagé (NFS) est conseillé.
  - **Test** : `backendTest` d'un pool teste chaque machine et consomme un jeton de `users.backendTestsPerMinute` par machine.
- **`env:` du projet** : priorité projet > `EXTRA_ENVS`, liste sensible et valeurs « secret » refusées sans écho, résumé
  d'approbation avec le nom, la valeur et l'origine. Même règle pour l'admin et l'utilisateur. `env.yaml` est versionné : pas de secret.
- **Bootstrap `gh`** : installé au mieux, idempotent, nouvel essai après 15 min en cas d'échec (#292), bandeau
  nommé en cas d'échec. Si la distribution de l'image ne fournit pas `gh`, le bandeau le signale.
- **Correctifs du cycle 2** : `access.deny` d'un utilisateur ne grise plus ses propres fichiers ; le bouton « config » garde le
  projet pointé.
- **Dette** : README au dernier lot ; PC1 à confirmer ; `backends-utilisateur.md` (cité au plan C10) n'existe pas encore.

### 11. Ajouts v7.1.0 — LOT-4 (#284 et #286)

Contrat : `contracts/web-server.md` (v7.1.0 LOT-4, `/files`), `contracts/user-backends.md` §4 (consommation, `setup-token`) et
§8 (connexion de claude), `contracts/auth.md` (durées de session).

- **Adresse des fichiers (BREAKING)** : `/files/<identité>/<catégorie>/<projet>/<chemin>`. `<identité>` = login GitHub canonique
  (minuscules) ou `_admin` pour tous les admins. Un autre espace → `403` ; la fusion des espaces (partage) est reportée à v7.3.
  Anciennes formes en `301` jusqu'à v7.2.0. Un login renommé ne donne plus accès à rien d'autre : la nouvelle URL est annoncée
  à chaque session. Le hook `SessionStart` (`CL_BROWSER_HINT`) est posé par le launcher dans `/space/.claude/settings.json`
  des conteneurs d'utilisateur ; le template n'en fournit aucun.
- **Consommation par utilisateur** : un seul relevé par utilisateur, par le code de l'admin (`fetchUsage`). Le relevé par backend
  de LOT-3.3 est retiré.
- **Jeton `setup-token` (#286)** : stocké **en clair** dans le coffre (#279), jamais réaffiché, alerte à 11 mois. Injecté dans
  toutes les sessions de l'utilisateur (`CLAUDE_CODE_OAUTH_TOKEN`), **donc exposé à tous ses projets, dépôts clonés compris** : risque
  à lire avant de coller. Limite : le jeton `setup-token` n'est pas forcément lisible par le point de consommation (portée à vérifier).
- **Durées de session** : cookie oauth2-proxy réglable (`auth.sessionDuration`, `auth.sessionRefresh`, et
  `externalIngress.sessionDuration` dans `values-<env>.yaml`). Instance d'interface : 10 min. Jeton GitHub de connexion : 8 h.
- **Hors périmètre** : le jeton par projet (#287) est reporté.
- **Parité admin (D6, #286)** : « l'admin est un utilisateur avec plus de droits ». Même boîte, même jeton `setup-token`, coffre par
  compte (`admins/<compte>/vault/_claude/`). Source : jeton collé, puis identifiants du hub, puis rien. Plafonds de vérification
  6/min par compte et 30/min au total. `USAGE_REFRESH_SEC` ≥ 60 s.
- **Limites v7.1.0** : la consommation affichée de l'admin reste celle du hub (instantané commun) ; pas d'injection sur l'hôte ;
  les comptes admin ne sont pas isolés en pratique (même uid, sessions partagées).
- **Incident argv (correctif obligatoire)** : jetons et variables sortaient dans l'argv du serveur tmux. Corrigé (`ab6b785`, `5a481d9`)
  par `source-file` depuis un fichier 0600 sur tmpfs. Opération à faire après mise à jour : recréer ou réouvrir les projets, puis
  faire tourner les secrets (PAT, `setup-token`, `EXTRA_ENVS`, `env:`, jeton d'appariement). PROD n'a jamais reçu ces versions.
  Reste ouvert : `GITHUB_TOKEN` de l'admin dans `settings.json` (#288) ; les tests vérifient maintenant un vrai tmux (`TestTmuxVraiSecretJamaisEnArgv284`).
- **Reporté** : #290 (consommation par jeton, bandeaux `claude-*` de l'admin, injection sur l'hôte, v7.2.0), #287 (jeton par projet),
  #288 (jeton GitHub admin), #289 (options de pod admin).
