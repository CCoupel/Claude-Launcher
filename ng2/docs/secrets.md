# Coffre des secrets (v6.5.0)

Le launcher range les accès de ses **backends** (clés ssh, `known_hosts`, kubeconfig) dans un coffre. Depuis la v6.5.0, ce
coffre est **commun** au hub Linux, à l'exe Windows et au pod : la clé saisie dans une instance sert aux deux autres.

## Emplacement

| Situation | Coffre |
|-----------|--------|
| `CL_ROOT_BASE` posée (ou `--root-base`) | `<racine>/.config/claude-launcher-ng2/secrets/` |
| `CL_SECRETS_DIR` posée (chemin absolu) | ce dossier, prioritaire |
| ni l'une ni l'autre | local au poste, comme en v6.4.0 (`~/.config/claude-launcher/secrets`, `%APPDATA%\claude-launcher\secrets`) |

Un sous-dossier par backend (`<coffre>/<backend>/`) : `id`, `id.pub`, `known_hosts`, `kubeconfig`. Dossiers en `0700`,
fichiers en `0600`. Les écritures de plusieurs instances sont sérialisées par un verrou fichier (`.vault.lock`) et atomiques ;
la dernière l'emporte. Chaque écriture est journalisée dans `<CacheDir>/secrets-journal.jsonl` (backend, action,
empreinte, instance `hub` / `pod` / `windows`, jamais le contenu).

**Pour que l'exe Windows partage le coffre**, il lui faut la même racine : `CL_ROOT_BASE` (adresse UNC
`\\wsl.localhost\…`) ou `--root-base`. Sans elle, il garde son coffre local. Sur un chemin UNC il n'y a pas d'ACL Windows :
les droits sont ceux de l'uid WSL (les jonctions Windows ne sont pas concernées).

## Secrets d'un projet : `<projet>/PRIVATE/`

Le coffre ne contient que des secrets de **backend**. Les accès propres à un projet (kubeconfig d'un environnement, clés de
déploiement, comptes) vont dans `<projet>/PRIVATE/GLOBAL/` ou `<projet>/PRIVATE/<ENV>/`, convention du template. Le launcher
n'y écrit **jamais** ; il peut seulement les lire quand un backend les désigne : `kubeconfig: /chemin/…/PRIVATE/…/kubeconfig`
est admis, comme un fichier du coffre. Un kubeconfig désigné ailleurs sous la racine partagée est refusé.

## Contrôles

Le coffre est refusé (rien n'est écrit, erreur claire) si : le chemin n'est pas absolu ; il est sous un dossier de projet ;
son chemin résolu sort de l'emplacement attendu (lien symbolique, **lien pendant compris**, boucle de liens) ; il existe avec
des droits plus larges que `0700` (Linux, y compris un partage vu depuis Linux). `/files` ne sert jamais le coffre ni `PRIVATE/`.

## Migration depuis la v6.4.0

Au démarrage de chaque instance, les backends de l'ancien coffre (emplacement local de la v6.4.0, et `CL_SECRETS_LEGACY_DIR`
posée par le chart sur l'ancien PVC) **absents** du coffre commun y sont copiés (`0600`, action `migrate` au journal). L'ancien
coffre est **conservé** : supprimez-le à la main quand vous êtes sûr. Un backend présent des deux côtés avec un contenu
différent garde la version du coffre commun ; l'écart est écrit une fois dans le journal et dans la sortie du launcher.

## Risque accepté : stockage en clair

Le coffre est **en clair** sur la racine partagée, protégé par les seuls droits du système de fichiers. Les instantanés du
stockage partagé et ses administrateurs peuvent lire les clés. Choix de l'utilisateur au GATE 2 de la v6.5.0 ; l'audit de
sécurité est reporté à la v7.0.0 (authentification). Pour un secret à ne jamais partager, utilisez un coffre local
(`CL_SECRETS_DIR` hors racine) sur le poste concerné.

## Coffre hors des pods projets (v7.0.0)

Un pod projet Kubernetes ne monte plus que son dossier et `CLAUDE_CONFIG_DIR` (voir [kubernetes.md](kubernetes.md), §8b).
Le dossier `<racine>/.config/claude-launcher-ng2/secrets/` lui est donc absent : une session claude ne peut pas lire les
clés ssh, les `known_hosts` ni les kubeconfigs du coffre. Le coffre reste accessible au hub Linux et à l'exe Windows, comme
avant.

**« Pas de coffre dans les pods » ne veut pas dire « pas de jeton ».** Le `.claude/settings.json` commun de l'administrateur
contient encore `GITHUB_TOKEN` (et `GH_TOKEN`), lisibles par les sessions du pod. Migration prévue en #288.

## Jetons et secrets des utilisateurs (v7.1.0)

### Où ils sont rangés

| Secret | Emplacement | Règle |
|---|---|---|
| PAT GitHub | `users/<uid>/vault/_github/token` | `0600`, en clair (#279). Vérifié auprès de GitHub avant enregistrement, jamais réaffiché |
| Jeton de connexion GitHub (mode `oauth`) | mémoire du launcher seulement | expire 8 h après sa réception ; jamais écrit sur disque |
| Jeton `claude setup-token` (utilisateur) | `users/<uid>/vault/_claude/token` | `0600`, en clair (#279). Format `sk-ant-oat01-…`, valable environ un an |
| Jeton `claude setup-token` (administrateur) | `admins/<compte>/vault/_claude/token` | même règle, un coffre **par compte** admin (`github-<id>` ou `local-admin`) |
| Identifiants des backends | `users/<uid>/vault/<backend>/` | kubeconfig, CA, certificat et clé TLS ; jamais renvoyés au navigateur |
| Clé d'approbation de `env.yaml` | `users/<uid>/vault/approval.key` | signe l'approbation des projets clonés (HMAC-SHA256) |
| `EXTRA_ENVS` | configuration de l'espace (`config.json`, ou `config.conf` pour l'administrateur) | noms sensibles refusés ; `$` refusé |
| `env:` d'un projet | `env.yaml` du projet, **versionné avec le dépôt** | **aucun secret** : une valeur qui ressemble à un secret est refusée |

### Qui reçoit quoi

- **Sessions d'un projet** : `GH_TOKEN` et `GITHUB_PERSONAL_ACCESS_TOKEN` (PAT ou jeton de connexion), `CLAUDE_CODE_OAUTH_TOKEN`
  (jeton `setup-token`), `EXTRA_ENVS` et `env:`.
- **Un utilisateur** : son jeton `setup-token` est fourni à **toutes** ses sessions, sur **tous** ses backends. Un dépôt cloné
  malveillant peut donc le lire. Collez-le en le sachant.
- **Un administrateur** : son jeton collé n'est injecté que dans ses sessions **en conteneur** (#290 pour l'hôte). Sans jeton
  collé, claude lit les identifiants du hub dans le `.claude` commun.
- **Les backends** (API Kubernetes, moteur docker ou podman) ne reçoivent **jamais** ces jetons.

Un jeton `setup-token` est **remplacé** à chaque nouvelle création : régénérer révoque le précédent, il faut coller le nouveau.
Une alerte signale un jeton vieux de 11 mois. La consommation est lue par les en-têtes de limites d'une requête minimale,
une par lecture (environ un jeton pris sur le quota), avec une cadence d'au moins 300 s.

### Le canal unique (incident argv, corrigé)

Une valeur secrète ne figure **jamais** dans une ligne de commande (`argv`), une URL, un journal, un message d'erreur ou le
navigateur. La session est créée sans variable ; les variables sont ensuite posées depuis un fichier `0600` sur tmpfs
(`/dev/shm` ou `$XDG_RUNTIME_DIR`), lu par `tmux source-file`, puis supprimé. Sans tmpfs, rien n'est écrit et une note le dit.

Les valeurs non secrètes (options de claude, variables validées) restent tapées dans le terminal, après validation.

### Opération obligatoire après mise à jour

Les sessions créées **avant** le correctif (`ab6b785`, `5a481d9`, `550e052`) gardent leurs valeurs dans l'`argv` du serveur tmux,
lisible par les processus de l'hôte. Il faut donc :

1. fermer puis rouvrir chaque projet en marche, ou `tmux kill-server`, ou recréer le conteneur ;
2. faire tourner le PAT GitHub, le jeton `setup-token`, les secrets de `EXTRA_ENVS` et de `env:`, et le jeton d'appariement
   du navigateur.

Un bandeau signale une session ancienne à la réouverture. La production (v7.0.0) n'a jamais reçu ces mécanismes.

### Ce qui reste lisible

Les valeurs sont dans l'environnement de la session, donc lisibles par `/proc/<pid>/environ` des processus du **même uid**.
C'est inhérent à une session. Le coffre lui-même est **en clair** : quiconque lit la racine du stockage partagé peut lire
les identifiants (#279). Chiffrement au repos suivi par #279.

## Qui écrit le coffre (v7.0.0)

Avec l'authentification activée (`auth.enabled: true`), **seul un administrateur** peut écrire dans le coffre : clé ssh,
`known_hosts`, kubeconfig (`backendSecretSet`, `backendSecretDelete`, `backendKnownHostsSet`). Un `user` peut utiliser les
secrets existants (déclarer ou tester un backend, sans les écrire) ; `backendSecretGet` ne renvoie jamais le contenu.
Contrat : `contracts/auth.md` §4.

Chaque écriture porte son auteur dans `<CacheDir>/secrets-journal.jsonl` : le champ `user` (login GitHub, ou `admin@local`
pour le compte de secours), à côté de l'instance, de l'action et de l'empreinte. Le journal ne contient jamais le contenu.
Les mêmes écritures apparaissent dans le journal d'audit (`audit.jsonl`, voir [kubernetes.md](kubernetes.md) §4b).

## Coffre de l'utilisateur (v7.1.0, LOT-2)

Un utilisateur a son coffre dans `users/<uid>/vault/` (dossier 0700, fichiers 0600, **en clair**), séparé de celui de l'admin.
Le coffre de la racine n'est pas modifié. Un nom de backend commun ne peut donc pas lire le coffre de l'admin.
Contrat : `contracts/user-backends.md` §7.

## Coffre par espace : backends de l'utilisateur (v7.1.0, LOT-3.1, #257)

- **Emplacement** : `users/<uid>/vault/<backend>/` (`<backend>` = nom DNS-1123). Dossiers `0700`, fichiers `0600`, **en clair**.
  Dette assumée : chiffrement au repos (clé hors racine) suivi par **#279**.
- **Contenu** : kubeconfig (k8s), ou CA, certificat client et clé (docker / podman en `tcp://` avec TLS). Jamais de ServiceAccount
  de remplacement : un backend k8s sans kubeconfig du coffre ne lance aucune commande.
- **Lecture** : un lien symbolique, un fichier non régulier ou des droits au-delà de `0600` (dossier `0700`) sont **refusés** ;
  le backend est signalé « coffre non conforme » et rien n'est lancé. Un certificat expiré ou qui expire dans moins de 30 jours
  produit un avertissement, sans refus.
- **Écriture** : `userBackendAdd` (création : déclaration et coffre ensemble, tout ou rien), `backendSecretSet` /
  `backendSecretDelete` (remplacement ou suppression des secrets), `userBackendRemove` (retrait des deux). Hors R1 pour l'utilisateur
  sur ses propres backends. Rien n'est écrit si un contrôle échoue (PEM : un seul bloc, clé non chiffrée, appariement
  certificat/clé vérifié). Le journal de dépôt ne contient pas de contenu ; le contenu n'est jamais rendu ni transmis au navigateur.
- **Coffre orphelin** : un dossier `vault/<nom>` sans déclaration (retrait fait à la main dans l'éditeur YAML, ou arrêt entre
  deux étapes) est **repris** à la création d'un backend de même nom (supprimé puis recréé), ou **purgé** à `userBackendRemove`.
  Si la suppression échoue, l'erreur demande de réessayer.
- **Liens symboliques** : jamais suivis, ni à la création, ni au retrait, ni à la lecture ; un lien au nom du coffre est refusé.
- **Passage à `kubectl` / `docker`** : les **chemins** des fichiers du coffre sont passés directement (`--tlscacert=…`, `--tlscert=…`,
  `--tlskey=…`), sans copie temporaire. Les chemins apparaissent dans la liste des processus (`ps`) ; ils ne révèlent ni valeur
  ni secret (identifiant GitHub numérique et nom de backend).
- **Environnement** : `DOCKER_CONFIG` pointe vers un dossier vide privé (`<cache>/docker-empty`, 0700) ; podman utilise un
  `REGISTRY_AUTH_FILE` isolé ; les autres variables héritées sont retirées.
