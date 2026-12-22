# Déploiement dans un cluster Kubernetes

> Autres guides : [Installation et lancement](installation.md) · [Configuration et projets en conteneur](configuration.md) · [Launcher Windows natif](windows.md) · [Interface](interface.md) · [Versions, mises à jour et template](versions.md) · [Architecture](architecture.md) · [Dépannage](depannage.md) · [Tests](tests.md). Vue d'ensemble : [README](../README.md).

**Sommaire**

- [Launcher dans un cluster (v6.3.0)](#launcher-dans-un-cluster-v630)
  - [Installer le launcher dans Kubernetes par Helm (accès interne)](#installer-le-launcher-dans-kubernetes-par-helm-accès-interne)
    - [1. Prérequis](#1-prérequis)
    - [2. Valeurs](#2-valeurs)
    - [3. Installation](#3-installation)
    - [4. Accès](#4-accès)
    - [4b. Authentification (v7.0.0)](#4b-authentification-v700) (application GitHub, rôles, compte local, ingress externe)
    - [4c. Créer la GitHub App](#4c-créer-la-github-app)
    - [5. Vérifications obligatoires](#5-vérifications-obligatoires)
    - [6. Mise à jour et retour arrière](#6-mise-à-jour-et-retour-arrière)
    - [7. Cohabitation : cluster, hub Linux et exe Windows sur la même racine](#7-cohabitation--cluster-hub-linux-et-exe-windows-sur-la-même-racine)
    - [8. Backends distants depuis le pod](#8-backends-distants-depuis-le-pod)
    - [8b. Pods projets (v7.0.0, breaking)](#8b-pods-projets-v700-breaking)
    - [9. Limites de v7.0.0 (risques acceptés)](#9-limites-de-v700-risques-acceptés)

---

## Launcher dans un cluster (v6.3.0)

Le launcher peut tourner dans un pod Kubernetes, comme **serveur** de l'interface web (`desktop --web`), à côté des
projets qu'il ouvre. Il se pilote depuis un navigateur, derrière un Ingress (adresse publique : réglage `desktop_web.url`,
voir « Interface web de la fenêtre native » plus haut).

**L'image** (#167) : `ghcr.io/ccoupel/claude-launcher` (paquet public), tags `vX.Y.Z` et `vX.Y.Z.a`. Elle contient le
binaire statique, `bash`, `git`, `gh` et `kubectl` (version fixée, somme vérifiée à la construction). **Ni `claude` ni
`tmux`** : les sessions des projets tournent dans leurs conteneurs ou leurs pods.

- Construction : `deploy/image/build.sh <vX.Y.Z[.a]>` (buildah). Le binaire est compilé avec la même commande que
  `release.yml`, puis mis dans l'image. `OCI_ARCHIVE=1` produit aussi une archive OCI et son `SHA256SUMS`.
- Utilisateur non root, uid:gid `1000:1000` (remplaçables par le chart). `HOME=/home/launcher` n'est **pas** persistant.
- Port `8080`. `CL_UPDATE_MODE=notify` : la nouvelle version est annoncée, mais le pod ne se met pas à jour seul, c'est
  l'image qui change.
- **`CL_ROOT_BASE` est obligatoire** : le point d'entrée (`entrypoint.sh`) refuse de démarrer sans elle (code `64`), et
  aussi si elle ne désigne pas un dossier, par exemple un volume non monté (code `66`). Le chart la pose (`rootBase`).
- Le point d'entrée lance `desktop --web --addr 0.0.0.0:8080 --no-open`, avec `--url` si `CL_WEB_URL` est posée. Il
  laisse passer `version`, `backends` et `help` pour le diagnostic.

**Config au démarrage** : si `config.conf` n'existe pas sous la racine, il est créé dans
`<racine>/.config/claude-launcher-ng2`, avec `GITHUB_DIR="${CL_ROOT_BASE}/PROJETS"` et
`CLAUDE_CONFIG_DIR="${CL_ROOT_BASE}/.claude"` (aucun chemin absolu écrit). Le fichier est partagé par le hub Linux, l'exe
Windows et le pod, chacun développe `${CL_ROOT_BASE}` avec sa propre forme de la racine. Si `CL_ROOT_BASE` n'est pas
dans l'environnement (exe Windows, mode portable), la racine est déduite de l'emplacement du fichier, pour cette lecture
seulement. Si elle ne correspond pas, les chemins qui en dérivent sont écartés et `backends` affiche « ⚠ config.conf
utilise ${CL_ROOT_BASE}, non résolue… », sans jamais retomber sur un `/PROJETS` silencieux.

**Détection et identité** :

- Le launcher se croit dans un cluster quand `KUBERNETES_SERVICE_HOST` est posé et que le jeton du ServiceAccount
  (`/var/run/secrets/kubernetes.io/serviceaccount/token`) est lisible. `CL_IN_CLUSTER=1` ou `0` force le choix.
- Un backend k8s **sans `context`** utilise le ServiceAccount du pod (`kubectl` sans `--context` ni `KUBECONFIG`). Un
  backend **sans `namespace`** prend celui du pod.
- En cluster, le `context` d'un backend k8s est **ignoré** (#168) : le pod n'agit que sur le cluster de son
  ServiceAccount. Un backend copié depuis un autre poste, qui vise un autre cluster, agirait donc sur celui du pod :
  retirez-le du `backends.yaml` du pod.
- Sans `backends.yaml`, un backend k8s implicite est proposé, avec les volumes de `CL_K8S_VOLUMES` au format
  `<racine>=<pvc>[,<racine>=<pvc>…]`.
- Le backend `host` est refusé dans le pod (claude n'y est pas installé), sauf `CL_ALLOW_HOST_BACKEND=1`.

**« Tester » un backend k8s** : les droits sont vérifiés un par un (`kubectl auth can-i`) : `statefulsets`, `pods`,
`pods/exec`, `events`, `persistentvolumeclaims`. Un droit absent affiche « droit manquant : verbe ressource » avec le
conseil de mettre à jour le Role du chart (`helm upgrade`). Si la vérification elle-même échoue, l'étape affiche
« droit non vérifiable » avec la cause renvoyée par `kubectl`. Les volumes déclarés doivent être présents, `Bound`,
`ReadWriteMany`, et montés dans le pod du launcher au chemin prévu.

**Jeton de l'interface** : en cluster, le jeton n'est **jamais imprimé** dans les journaux du pod. Le journal indique
seulement le fichier où le lire : `<cache>/desktop-web-token` (0600), créé au premier démarrage et conservé d'un
redémarrage à l'autre. `CL_DESKTOP_TOKEN` le remplace s'il est posé. Pour le lire, passer par `kubectl exec` sur le
pod, et placer `CL_CACHE_DIR` sur le volume de la racine (convention du chart) : sans cela, le jeton est perdu au
redémarrage du pod.

**Connexion claude.ai et GitHub** (#175) : le pod n'a pas `claude`. La connexion claude.ai ne se fait donc pas dans le
pod : elle se fait dans un projet ouvert depuis le launcher, en lançant `/login` dans son leader. Elle est partagée
par la config de claude commune (`CLAUDE_CONFIG_DIR`). Le pod doit pouvoir joindre `claude.ai` et GitHub : si une
sortie réseau est bloquée (NetworkPolicy, proxy, DNS du cluster), le launcher le signale dans le message d'erreur,
au lieu d'un simple « injoignable ».

**Arrêt** : `SIGTERM` (envoyé par le kubelet) et `SIGINT` ferment le serveur proprement, détachent les terminaux et
sortent avec le code 0. Les projets restent ouverts dans leurs pods.

**Mode d'accès `none`** (#192) : `desktop_web.access` (ou `CL_WEB_ACCESS`) vaut `token` par défaut, avec jeton. `none`
supprime le jeton : l'interface s'ouvre sans lien d'amorçage. Il n'est accepté qu'en boucle locale, ou avec une adresse
publique en `https` (`url`) ; une adresse en `http` est refusée, même en boucle locale. Au passage en `none`, le fichier
de jeton précédent est supprimé. **Risque accepté** : en `none` hors cluster, tout utilisateur ou processus de la
machine pilote le launcher ; en cluster, l'Ingress et sa liste d'adresses sont la seule barrière. Le chart pose
`web.access: none` par défaut et refuse `none` sans Ingress.

**Installer par Helm** (#170, #173) : le chart `deploy/helm/claude-launcher` déploie le launcher dans le namespace. Il crée
un StatefulSet à une réplique (la mise à jour supprime l'ancien pod avant de créer le nouveau), un Service `ClusterIP`
seul, un ServiceAccount avec un Role limité au namespace (aucun ClusterRole), et un Ingress interne Traefik ou nginx.
Les valeurs obligatoires (`rootBase`, `volume.existingClaim`, `ingress.controller`, `ingress.className`,
`ingress.host`, `ingress.allowedSourceRanges`, un moyen de TLS) font échouer `helm install` avec un message qui les
nomme. Le détail des valeurs et des objets est dans `contracts/helm-values.md` ; le guide d'installation complet viendra
avec #185.

- **Ingress** : une liste d'adresses admises, non vide (un `/0` est refusé), et HTTPS obligatoire, HTTP redirigé.
- **Racine** : le chart ne crée ni ne supprime le PVC des projets. Le pod a un système de fichiers racine en lecture
  seule : il n'écrit que dans `/home/launcher`, `/tmp` (emptyDir) et la racine partagée.
- **Variables du pod** : `CL_ROOT_BASE`, `CL_HUB_NAME`, `CL_CACHE_DIR`, `CL_K8S_VOLUMES`, `CL_WEB_URL` et
  `CL_ALLOW_HOST_BACKEND` sont posées par le chart. Les valeurs réservées ne peuvent pas être redéfinies par `extraEnv`.
- **Désinstallation** : `helm uninstall` retire les objets du chart, mais ne touche ni au PVC, ni aux StatefulSets des
  projets, ni aux fichiers de la racine.

### Installer le launcher dans Kubernetes par Helm (accès interne)

Ce guide installe le launcher dans un namespace Kubernetes, accessible **seulement depuis le réseau interne**, avec le
chart `deploy/helm/claude-launcher`. Les valeurs complètes sont dans `contracts/helm-values.md`. Le guide couvre l'état
livré en **v7.0.0** : **authentification** par GitHub (oauth2-proxy, §4b), avec un compte local `admin@local` de secours
interne. La liste d'adresses de l'Ingress interne reste une barrière en amont, pas la seule.

Le schéma ci-dessous montre les zones de confiance : le poste et le LAN, le cluster, et ce qui reste hors cluster.
Les flèches qui franchissent une frontière portent ce qui les protège. Le launcher du cluster ne remplace pas les
versions natives : le hub Linux et l'exe Windows peuvent tourner **en même temps** sur la même racine partagée.

<p align="center">
  <img src="docs/k8s-zones.svg" width="100%" alt="Zones de confiance : poste et LAN, cluster RKE2, hors cluster. Le hub Linux et l'exe Windows fonctionnent en même temps que le launcher du cluster, sur la même racine partagée.">
</p>

*Légende : bleu, launchers, cluster et pods ; vert, protection et arbitrage (NetworkPolicy, coffre, témoin de présence) ; ocre, hors cluster ; pointillé gris, v7.0.0 (préparé, refusé).*

#### 1. Prérequis

- Un cluster RKE2 (ou équivalent) avec un Ingress Traefik ou nginx, et cert-manager. Un namespace dédié : le Role du chart
  est limité à ce namespace, mais il équivaut à administrer le namespace. N'y mettez que le launcher et ses projets.
- Un volume RWX pour la racine des projets, sous l'une de ces formes : un PVC existant (`volume.existingClaim`) ; un PVC
  créé par le chart (`volume.create.enabled: true`) lié à un PV fourni par l'administrateur (`volume.create.persistentVolume.name`) ;
  ou un PV créé aussi par le chart (`volume.create.persistentVolume.enabled: true`, droits d'administrateur). Une
  StorageClass RWX convient pour un dossier neuf (`volume.create.storageClassName`).
- **Un PV créé par le chart** se déclare avec la **source du PV de production**, recopiée telle quelle (`source`, bloc `csi`,
  `nfs` ou `hostPath`) ; seul le chemin change. Exemple MooseFS :
  ```yaml
  persistentVolume:
    name: projets-pv
    enabled: true
    source:
      csi:
        driver: csi.moosefs.com
        volumeHandle: projets-pv            # identifiant unique du PV : celui du PV de PROD, adapté
        volumeAttributes:
          mfsSubDir: /projets               # dossier MooseFS de la racine
  ```
  **Le dossier doit exister avant `helm install`** (créé avec des droits sur la racine MooseFS, par exemple depuis un poste
  qui la monte). Sans lui, le pod reste en `Init:0/1` et l'événement affiche `bad mount point … No such file or directory`.
  Le guide ne crée aucun dossier à votre place. Si aucun poste ne monte la racine MooseFS, c'est l'administrateur du
  stockage qui crée (ou supprime) ce dossier : un PV temporaire `mfsSubDir: /` monté dans un pod d'administration, puis
  `mkdir` (ou `rm -rf`) d'un **seul** nom de dossier, puis suppression du PV temporaire. Ne montez jamais la racine entière
  dans un pod de l'application.
- Un nom d'accès en `.local` (mDNS), par exemple `launcher.local`. Les pods ne résolvent pas les noms `.local`.
- Une CA interne pour cert-manager, avec des contraintes de noms (`nameConstraints`) sur `launcher.local`. Le certificat
  **public** de cette CA s'installe une fois sur chaque poste qui y accède. La clé ne sort jamais du cluster. Un nom d'essai
  doit être un sous-domaine de `launcher.local` (ex. `guide-test.launcher.local`) : la CA refuse les autres.
- Une image publiée : l'empreinte est jointe à la release, dans `claude-launcher-image-vX.Y.Z.digest`, sous la forme
  `dépôt:tag@sha256:…`. Pour n'en garder que `sha256:…` : `sed -nE 's/.*@(sha256:[0-9a-f]+).*/\1/p' claude-launcher-image-vX.Y.Z.digest`.
- Le namespace doit exister avant l'installation (le guide n'utilise pas `--create-namespace`) : `kubectl create namespace claude-ng2`,
  avec le niveau de Pod Security que fixe l'administrateur (le pod ne demande aucun privilège).

#### 2. Valeurs

```yaml
# values.yaml — exemple complet, à adapter
rootBase: /data/projets                        # chemin absolu de la racine des projets, dans le pod
hubName: cluster                               # unique parmi les launchers de cette racine
image:
  repository: ghcr.io/ccoupel/claude-launcher  # défaut ; un miroir interne le remplace
  # tag et digest : posés à l'installation par --set (§3), jamais dans ce fichier
volume:
  existingClaim: projets                       # nom du PVC des projets (créé ci-dessous si create.enabled)
  create:
    enabled: true                              # false si le PVC existe déjà
    storage: 100Gi
    storageClassName: ""                       # "" = liaison statique au PV ci-dessous
    persistentVolume:
      name: projets-pv                         # obligatoire si storageClassName est ""
      enabled: true                            # false si le PV est fourni par l'administrateur
      source:                                  # obligatoire si enabled: true (voir §1)
        csi:
          driver: csi.moosefs.com
          volumeHandle: projets-pv
          volumeAttributes:
            mfsSubDir: /projets
ingress:
  controller: traefik                          # ou nginx
  className: traefik
  host: launcher.local                         # ou guide-test.launcher.local pour un essai
  allowedSourceRanges: ["192.0.2.0/24"]        # seules adresses admises, non vide ; minimum /8 (IPv4), /16 (IPv6)
  tls:
    clusterIssuer: claude-launcher-ca          # ou secretName, un des deux
  annotations: {}
auth:
  enabled: true                                # v7.0.0 : sidecar oauth2-proxy, web.access imposé à proxy (§4b)
  existingSecret: <nom-du-secret>              # Secret GitHub App : client-id, client-secret (§4b)
  admins: [<login-github>]                     # rôle admin ; liste non vide si auth.github.enabled
  users: []                                    # rôle user
networkPolicy:
  enabled: true                                # défaut : entrée au pod seulement depuis les pods Traefik
  ingressNamespaces: [traefik]
  ingressPodSelector: {app.kubernetes.io/name: traefik}
  ingressCIDRs: []                             # Traefik en réseau d'hôte : adresses des nœuds
secrets:
  legacy:
    enabled: true                              # v6.5 : ancien coffre v6.4 (PVC <release>-secrets, s'il existe) monté en lecture seule pour la migration
rbac:
  extraNamespaces: []                          # autres namespaces du même cluster (Role + RoleBinding, pas de ClusterRole)
backends:
  kubeconfigs: []                              # [{name, secretName, key}] : kubeconfig d'un autre cluster, en lecture seule
  docker:
    secretName: ""                             # Secret TLS docker/podman (ca.pem, cert.pem, key.pem)
terminationGracePeriodSeconds: 30              # minimum 30 : le launcher attend jusqu'à 20 s les ouvertures en cours
externalIngress:
  enabled: false                               # v7.0.0 : permis avec auth.enabled (§4b)
```

Valeurs obligatoires : `rootBase`, `volume.existingClaim`, `ingress.controller`, `ingress.className`, `ingress.host`,
`ingress.allowedSourceRanges`, et l'un de `ingress.tls.secretName` ou `ingress.tls.clusterIssuer`. Une absente fait échouer
`helm install` avec un message qui la nomme. `allowedSourceRanges` refuse tout `/0` et tout préfixe plus large.
`terminationGracePeriodSeconds` en dessous de 30 est refusé par le schéma. `externalIngress.enabled: true` exige `auth.enabled: true` (sinon échec du rendu).

**Droits** : un Role et un RoleBinding limités au namespace (et à chaque namespace de `rbac.extraNamespaces`), jamais de
ClusterRole. Le launcher n'a aucun droit sur les Secrets Kubernetes : son coffre est un dossier de la racine partagée (`<rootBase>/.config/claude-launcher-ng2/secrets/`, en clair, voir [secrets.md](secrets.md)).

#### 3. Installation

Installez l'image **par son empreinte** : le chart la référence `dépôt:tag@sha256:…`, telle qu'elle a été publiée.

> **Pré-version (QUALIF, essai)** : le chart OCI publié et le fichier `.digest` de release n'existent qu'après une release.
> Pour une pré-version, installez le chart local de la branche, avec l'image **de qualif** et l'empreinte relevée sur le
> déploiement QUALIF : `--set image.repository=ghcr.io/ccoupel/claude-launcher-qualif`. Sans cette valeur, le chart tire
> l'image de production (`ghcr.io/ccoupel/claude-launcher`) :
> `helm upgrade --install claude-launcher ./deploy/helm/claude-launcher -n <ns> -f values.yaml --set image.repository=ghcr.io/ccoupel/claude-launcher-qualif --set image.tag=<tag> --set image.digest=sha256:<empreinte>`.

```bash
VERSION=X.Y.Z                                  # version du chart et du launcher
TAG=v$VERSION
DIGEST=$(sed -nE 's/.*@(sha256:[0-9a-f]+).*/\1/p' claude-launcher-image-$TAG.digest)   # empreinte jointe à la release
[ -n "$DIGEST" ] || { echo "empreinte absente : arrêter" >&2; exit 1; }
CHART=oci://ghcr.io/ccoupel/charts/claude-launcher

helm template claude-launcher "$CHART" --version "$VERSION" -n claude-ng2 \
  -f values.yaml --set image.tag="$TAG" --set image.digest="$DIGEST" | grep 'image:'
# contrôle : ghcr.io/ccoupel/claude-launcher:$TAG@$DIGEST — sinon arrêter

helm upgrade --install claude-launcher "$CHART" --version "$VERSION" -n claude-ng2 \
  -f values.yaml --set image.tag="$TAG" --set image.digest="$DIGEST"
kubectl -n claude-ng2 rollout status statefulset/claude-launcher --timeout=5m
kubectl -n claude-ng2 get certificate                  # READY True
```

Le chart ne crée ni ne supprime aucun PVC existant. Les pods de projets sont créés par le launcher, pas par le chart.

#### 4. Accès

- **Avec `auth.enabled: true` (défaut v7.0.0)** : `web.access` vaut `proxy`. Connectez-vous avec GitHub (ou avec le compte
  local `admin@local` depuis l'hôte interne), voir §4b. Les puces suivantes décrivent `auth.enabled: false`.
- **`web.access: none`** (`auth.enabled: false`) : ouvrez `https://launcher.local/` depuis une adresse de la liste. Il n'y a pas de jeton
  ni de lien d'amorçage. Contrôle : `kubectl -n claude-ng2 exec statefulset/claude-launcher -- printenv CL_WEB_ACCESS` → `none`.
- **`web.access: token`** : le jeton ne s'affiche jamais dans les journaux du pod. Lisez-le dans le fichier
  `<rootBase>/.cache/claude-launcher-ng2/<hubName>/desktop-web-token` du pod, par `kubectl exec`, puis donnez-le à l'utilisateur
  par un canal sûr. Ne l'écrivez pas sur un partage.
- **Fichiers des projets** : `https://launcher.local/files/<identité>/<catégorie>/<projet>/<chemin relatif>` (**v7.1.0,
  BREAKING**). `<identité>` est le login GitHub en minuscules, ou `_admin` pour l'espace de l'administrateur. Un autre espace
  renvoie `403`. Les anciennes formes `/files/<catégorie>-<projet>/…` et `/files/<catégorie>/<projet>/…` sont redirigées en `301`
  jusqu'à la v7.2.0 ; `/files/<projet>/…` n'existe plus pour un utilisateur. Le projet doit figurer dans l'arbre du launcher :
  par exemple un dossier `<rootBase>/PROJETS/<catégorie>/<projet>` (un dépôt `git init` suffit pour un essai). Si deux projets
  identiques existent dans le même espace, rien n'est servi (`404`, journalisé côté serveur). Les sessions du cluster utilisent
  `CL_WEB_URL/files` ; le chemin interne du pod n'apparaît jamais. Les fichiers sont servis avec une CSP `sandbox` (origine
  opaque) et les fichiers sensibles sont exclus (voir §9). Détail : [Fichiers des projets](saas.md#8-fichiers-des-projets-files).
- La CA doit être installée sur le poste, sinon le navigateur refuse le certificat.

#### 4b. Authentification (v7.0.0)

Avec `auth.enabled: true` (défaut), un sidecar **oauth2-proxy** (`auth-proxy`, port 8080, seul port du Service) se place
devant le launcher. Le launcher écoute sur la boucle locale du pod (`CL_WEB_ACCESS=proxy`) et lit l'identité que le proxy
pose ; il n'a ni mot de passe ni session propre. Contrat complet : `contracts/auth.md`.

**1. Application GitHub** (une par environnement, créée avant le `helm upgrade` ; pas à pas : [4c](#4c-créer-la-github-app)) :

- URL de retour : `https://<hôte>/oauth2/callback`, où `<hôte>` est celui d'où l'on se connecte (ex. `https://launcher.local/oauth2/callback`).
- Permission « Email addresses : read-only ». Expiration des jetons utilisateur désactivée.
- Les identifiants vont dans un Secret du namespace, jamais dans les valeurs ni dans git. Depuis le dépôt, dans `PRIVATE/<ENV>/` :
  ```bash
  kubectl -n <ns> create secret generic <nom-du-secret> \
    --from-file=client-id=PRIVATE/<ENV>/client-id --from-file=client-secret=PRIVATE/<ENV>/client-secret
  ```
  puis `auth.existingSecret: <nom-du-secret>`. Sans ce Secret, le pod ne démarre pas, et `NOTES.txt` le nomme.
  Le Secret étant hors du chart, **un changement de sa valeur ne redémarre pas le pod** : lancez
  `kubectl -n <ns> rollout restart statefulset/<release>` après la mise à jour du Secret.
- **Autre façon (moins recommandée)** : `auth.github.clientId` et `auth.github.clientSecret` en valeurs Helm. Le chart crée
  alors le Secret `<release>-github`. Un changement de ces valeurs redémarre le pod automatiquement (checksum du Secret dans
  le modèle du pod). Ces valeurs se mettent **uniquement** dans `PRIVATE/<ENV>/values-local.yaml`, jamais
  commitées. **Attention** : `helm get values` et `helm template` les affichent en clair, et elles sont stockées dans le
  Secret de release Helm. `existingSecret` reste donc la voie recommandée. Les deux à la fois sont refusés au rendu, de même
  qu'une seule des deux valeurs.
  Un `clientId` purement numérique se passe avec `--set-string` (sinon le schéma le refuse).
  Le contrôle de `scripts/ci.sh` (un `clientSecret` non vide dans un fichier suivi par git) est une **protection de confort, pas une garantie** : il ne voit pas les formes en flux (`{clientSecret: x}`), ni les `.json` et `.md`, ni les fichiers pas encore suivis par git.

**2. Rôles et comptes GitHub** : les comptes se déclarent dans les valeurs Helm, pas dans un Secret : `auth.admins` (logins
GitHub, rôle `admin`, obligatoire et non vide si GitHub est activé) et `auth.users` (rôle `user`). Ce ne sont pas des secrets :
ils vont dans `PRIVATE/<ENV>/values-local.yaml` ou `values-<env>.yaml`, à passer avec `-f` à `helm upgrade`. Au démarrage, le
launcher journalise `Accès authentifié (oauth2-proxy, GitHub) : N administrateur(s), M utilisateur(s)`. En QUALIF, ces listes
sont vides car GitHub est coupé : seul le compte `admin@local` peut se connecter.

- **Login renommable** : avant de renommer ou de supprimer un compte GitHub, retirez son login de `auth.admins` et `auth.users`,
  et relancez `helm upgrade` ; sinon un autre compte pourrait reprendre le login et hériter de ses droits.

**Casse exacte du login GitHub.** Copiez chaque login **tel qu'affiché par GitHub, avec sa casse** :

- oauth2-proxy compare `--github-user` **en respectant la casse** ; le launcher, lui, compare sans casse. Un login saisi
  avec une autre casse que celle de GitHub ne correspond donc pas côté proxy.
- Erreur typique si la casse diffère : page « Erreur de connexion », réponse `500`, et dans le journal du sidecar
  `auth-proxy` la ligne `missing github user`.
- Vérifier la casse : `https://api.github.com/users/<login>` renvoie le champ `login` avec sa casse exacte (API publique).
- Vérifier ce que le chart a transmis au sidecar (login public, aucun secret) :
  `kubectl -n <ns> get pod <pod> -o jsonpath='{.spec.containers[?(@.name=="auth-proxy")].args}'`, puis lire la valeur de
  `--github-user=`.
- Une même identité saisie sous deux casses (dans une liste ou entre `auth.admins` et `auth.users`) est **refusée au rendu**.

Un login ne peut figurer dans les deux
listes (refus au rendu). Un login absent des deux listes reçoit `403`.

- `admin` : serveur et options globales (`config.conf`, `env.yaml`, hub), relance du launcher, coffre des secrets des backends
  (clés ssh, `known_hosts`, kubeconfig), et les champs de `backends.yaml` qui touchent au pod (contexte, namespace, volumes, options du pod, type `host`).
- `user` : projets, terminaux, backends (déclaration et test). Il ne peut pas modifier le serveur ni le coffre.

**3. Compte local `admin@local`** (secours, hôte interne seulement) :

- Le chart génère le mot de passe à la première installation, dans le Secret `<release>-local-admin` (clés `password` et `htpasswd`).
  Lecture, sans l'afficher dans les journaux :
  ```bash
  kubectl -n <ns> get secret <release>-local-admin -o jsonpath='{.data.password}' | base64 -d
  ```
- Rotation : supprimez les Secrets `<release>-local-admin` et `<release>-auth-cookie`, puis relancez `helm upgrade` (les sessions en cours sont invalidées).
- Variante sans mot de passe généré : `auth.localAdmin.existingSecret` (clé `htpasswd`, bcrypt `$2a$`, `$2b$` ou `$2y$`, coût ≥ 10, mot de passe ≥ 20 caractères aléatoires).
- Désactivation : `auth.localAdmin.enabled: false`. Le compte est refusé sur l'hôte externe, par construction et par le launcher.
- Force brute : `rateLimit` Traefik sur `/oauth2/` (10 essais par minute en moyenne, 20 en rafale, par adresse source), puis `429`.
- **Liste `auth.admins` vide (v7.1.0)** : permise seulement si `auth.localAdmin.enabled: true` ; `admin@local` devient alors
  l'administrateur de fait. Il n'est admis que sur l'hôte interne (refusé sur l'hôte externe, par construction et par le
  launcher). Sans aucune liste (`auth.admins` et `auth.users` vides), le chart émet `--github-user=-` : aucun compte GitHub ne
  passe, seul `admin@local` entre. Avec `auth.localAdmin.enabled: false`, un `auth.admins` vide reste refusé au rendu.
  `NOTES.txt` signale l'absence d'administrateur GitHub. Contrat : `contracts/helm-values.md` (`auth.admins`).

**Jeton de la connexion GitHub (`auth.passAccessToken`, v7.1.0, #281).** Défaut `false`. À `true`, oauth2-proxy transmet le
jeton de la connexion (`X-Forwarded-Access-Token`) aux deux instances, et le launcher l'accepte pour un utilisateur seulement.
Le mode `oauth` du jeton GitHub (`contracts/user-backends.md` §8) l'exige, avec une GitHub App **installée** sur les dépôts
de l'utilisateur. Depuis la v8.2.1 (#418), le jeton n'est déclaré expiré que sur preuve (refus 401 de GitHub) ; un PAT reste conseillé pour
les sessions longues. La valeur `true` est posée en QUALIF et en claude-prod (8.2.1, rév. 8).

**Pod Security Admission des projets d'utilisateur (v7.1.0).** Le bootstrap d'un projet démarre en root, puis passe à l'uid du
traitement (`users.runAs`, `2000:2000` par défaut). Depuis la v8.2.4 (#438), `users.runAs` est le **défaut** de toutes les
identités : chacune règle son uid dans Mes paramètres (ou par backend). `local-admin` (hub de la racine partagée) garde l'uid
du chart : le changer est une procédure manuelle (ADR 0004). Le namespace des backends d'utilisateur doit donc être en PSA `baseline` ;
en `restricted`, le démarrage est refusé avec un message nommé. Les capacités sont réduites à celles du bootstrap (`drop ALL`).

**Plafonds et uid des backends d'utilisateur (v8.2.4, F3).** Le launcher ne pose aucun plafond CPU ou mémoire (P5). Pour borner les backends de la plateforme, créez sur le namespace des backends d'utilisateur un `ResourceQuota` et un `LimitRange` : ce sont les seuls plafonds recommandés. Un utilisateur peut régler uid et ressources de ses backends, y compris ceux de la plateforme (P4, ADR 0004). Évitez de lui laisser choisir `0` (refusé par le launcher), les uids système (`< 1000`) et `2000`, l'uid du hub de la racine partagée, si l'identité partage son stockage.

Depuis la v8.2.4 (#436), le conteneur reçoit la base plus le profil de droits de l'administrateur (`contracts/container-security.md`).
Le préréglage « Construction d'images (buildah) » ajoute `SYS_ADMIN` et exige donc un namespace en PSA `privileged` : en
`baseline`, le démarrage est refusé avec un message qui nomme `SYS_ADMIN` (ou le confinement désactivé). `baseline` suffit tant
qu'aucun profil ne demande `SYS_ADMIN`, `NET_ADMIN`, `NET_RAW` ni un confinement désactivé. Le launcher ne pose jamais `privileged: true`.

**Consommation claude (v7.1.0, #290, #291).** Pas de paramètre chart. La consommation est lue par le launcher avec le jeton
`claude setup-token` des utilisateurs : une requête minimale par lecture, dont seuls les en-têtes de limites sont lus. Chaque
lecture prend environ un jeton sur le quota ; la cadence est d'au moins 300 s pour l'utilisateur (`USAGE_REFRESH_SEC`).

**Durées de session (v7.1.0, #284).** `auth.sessionDuration` et `auth.sessionRefresh` règlent le cookie oauth2-proxy ;
`externalIngress.sessionDuration` règle la session de l'accès externe. Ils se règlent dans `values-<env>.yaml`. L'instance
d'interface garde 10 min ; le jeton GitHub de connexion, lui, n'est déclaré expiré que sur preuve (401 de GitHub, #418).

**Pools de machines des utilisateurs (v7.1.0, #285).** Procédure pour l'utilisateur, Role minimale et dépannage :
[Backends de l'utilisateur](backends-utilisateur.md). `users.maxPools` (défaut 5, de 1 à 50) et `users.maxPoolHosts` (défaut 10,
de 1 à 100) fixent les plafonds des pools de chaque utilisateur (5 pools, 10 machines par pool). Une valeur hors bornes est refusée
par le launcher, à l'enregistrement et à l'usage. Transmises au launcher par `CL_USERS_MAX_POOLS` et `CL_USERS_MAX_POOL_HOSTS` ; au-delà, refus nommé à
l'enregistrement et à l'usage.

**4. Ingress externe** (`externalIngress.enabled: true`) : accès depuis Internet, derrière l'authentification.

- Prérequis : `auth.enabled: true` (sinon refus au rendu), un nom public (`externalIngress.host`), une classe d'ingress
  (`externalIngress.className`) et un émetteur public, par exemple `externalIngress.tls.clusterIssuer: letsencrypt-prod`
  (HTTP-01). L'émetteur interne `claude-launcher-ca` est refusé : il ne peut pas signer un nom public.
- Ports : 80 et 443 doivent atteindre Traefik depuis Internet (HTTP redirigé vers HTTPS).
- Une seconde instance d'oauth2-proxy (`auth-proxy-ext`, port 8083) sert l'hôte externe. Elle n'a **ni compte local ni
  formulaire** : `admin@local` n'existe pas sur Internet, et le launcher le refuse aussi sur cet hôte. Son cookie
  (`__Host-_cl_auth_ext` sans sous-chemin, voir ci-dessous) est distinct de celui de l'interne.
- Le launcher annonce l'hôte externe aux sessions (`CL_WEB_URL`) quand il est activé ; l'hôte interne reste admis
  (`CL_WEB_ALT_URLS`).
- L'application GitHub doit accepter les deux URL de retour, interne et externe (`https://<hôte>/oauth2/callback`).

**Accès public par sous-chemin** (`externalIngress.pathPrefix`, contrat `contracts/auth.md` §9) : l'accès externe peut
être publié sous un chemin d'un hôte déjà servi par d'autres applications, par exemple `coupel.net` avec le préfixe
`/claude-qualif`. C'est le choix retenu pour QUALIF et PROD, décidé par l'utilisateur.

```yaml
externalIngress:
  enabled: true
  className: traefik
  host: coupel.net                       # nom d'hôte seul, sans chemin
  pathPrefix: /claude-qualif             # vide = sous-domaine, chemin /
  tls:
    clusterIssuer: letsencrypt-prod
```

- Le préfixe est validé au rendu : segments `[a-z0-9-]`, pas de `/` final, de `//` ni de `..`.
- L'Ingress ne capture **que** `PathPrefix(/claude-qualif)` ; Traefik ne retire pas le préfixe. Le launcher et oauth2-proxy
  voient donc la même URL que le navigateur. Les autres applications de l'hôte restent inchangées (vérification en QUALIF :
  `/emby` ne doit pas répondre par le launcher).
- `CL_WEB_URL` devient `https://coupel.net/claude-qualif` (la base publique). L'URL interne `https://launcher.local/` ne change pas.
- **Cookie** : `__Secure-cl_auth_ext_claude-qualif` en QUALIF (`__Secure-cl_auth_ext_claude` en PROD), `Path=/claude-qualif`
  (ou `/claude`), `SameSite=Lax`, sans `Domain`. Le nom est dérivé du sous-chemin, tirets compris. Le préfixe `__Host-`
  est impossible avec un sous-chemin, car il impose `Path=/`. Sans sous-chemin : `__Host-_cl_auth_ext`.
- **GitHub App** : URL de retour `https://coupel.net/claude-qualif/oauth2/callback`, en plus de l'URL interne.
- **HSTS non posé** avec un préfixe : il s'appliquerait à tout `coupel.net`, donc aussi aux applications servies en `http`. Le
  chart ne pose donc pas `Strict-Transport-Security` sur l'ingress externe dans ce mode.
- **Risque d'origine partagée, accepté par l'utilisateur pour QUALIF et PROD** : toutes les applications de `coupel.net`
  partagent la même origine. Une faille de script dans une de ces applications (XSS) peut envoyer le cookie du launcher,
  lire ses réponses et piloter le launcher : terminaux, donc exécution de code dans les pods projets, et réglages si la
  victime est admin. Le chemin n'est pas une frontière de sécurité, et il n'existe pas de mitigation robuste côté navigateur.
  Un **sous-domaine dédié** isole l'origine : c'est la recommandation de la sécurité et d'`infra`. Ce choix n'a pas été retenu.
- Préfixe vide : comportement précédent (sous-domaine, chemin `/`, HSTS posé comme avant).

**5. Sessions** : `auth.sessionDuration` (8 h par défaut), renouvelée toutes les `auth.sessionRefresh` (1 h) : l'appartenance aux
listes est revérifiée à chaque renouvellement. Déconnexion : menu « Se déconnecter » (page `/signed-out`).

**6. Journal d'audit** : `<CacheDir>/audit.jsonl` (hors du coffre, `0600`), une ligne par appel (agrégée pour les méthodes
fréquentes), recopiée sur la sortie du conteneur `launcher` avec le préfixe `audit ` :
`kubectl -n <ns> logs statefulset/claude-launcher -c launcher | grep '^audit '`. Rotation à 10 Mio, 5 générations. Une action
admin est écrite avant son exécution (`phase: intent`). Aucun contenu, aucune valeur de secret n'est journalisé.

**7. Requêtes JSON à clés en double** (même à la casse près, à toute profondeur) : refusées (`400`), avant toute décision R1.

**8. Notes**

- **Tag oauth2-proxy surchargé** : `auth.proxy.image.tag` est figé par le chart (v7.15.6). Une version sans le champ `StatusCode`
  dans les données du gabarit `sign_in` ferait répondre `500` à la page de connexion. Ne surchargez le tag que vers une
  version testée en QUALIF (revue #172-3).
- **Backends** (`contracts/auth.md` §4) : un `user` peut tester un backend déjà déclaré tel quel. Il ne peut plus tester un
  backend dont il a modifié l'hôte ou le pool.

#### 4bis. Espaces et backends des utilisateurs (v7.1.0, chart `users.*`)

- **`users.enabled`** : supprimé en v8 (le rendu échoue si la valeur est posée ; restreindre l'accès par `auth.users`).
- **`users.maxBackends`** (1 à 100, défaut `10`) : backends déclarés par utilisateur ; au-delà, refus à l'enregistrement.
- **`users.backendTestsPerMinute`** (1 à 60, défaut `6`) : `backendTest` par utilisateur et par minute, un seul à la fois (`429` au-delà).
  Les dépôts de secrets sont plafonnés à 10 fois cette valeur par minute (`429` au-delà).
- **Hôtes des backends d'utilisateur** : Internet public seulement. Un nom qui ne se résout pas (ou se résout en adresse privée,
  loopback ou lien local) est refusé ; la résolution est revérifiée avant chaque appel, cache 30 s.
  **Risque accepté** : un DNS qui change entre la vérification et l'appel de `kubectl` ou `docker` (rebinding) n'est pas couvert.
- **Mode serveur** : `ssh` refusé pour tous (`contracts/user-backends.md` §3). Le `backendTest` d'un utilisateur est audité
  (`backend.call`), sans secret. Un refus de création ou d'adresse est audité (`backend.refused`, `reason` = `form`, `range` ou
  `dns`), sans adresse ni secret.
- **Création d'un backend** (`userBackendAdd`) : écrit le backend et ses secrets tout ou rien ; un refus de forme indique le champ
  fautif. Le plafond de débit des dépôts (60 par minute) couvre aussi `userBackendAdd` et `userBackendRemove`.
- **Sortie réseau du pod** : non restreinte par le chart (valeurs `networkPolicy`, voir §4b) ; les backends d'utilisateur s'appuient sur le bornage d'hôte ci-dessus.

#### 4c. Créer la GitHub App

Cette section suit la création pas à pas. La version courte est dans le [README](../../README.md#kubernetes-helm--le-launcher-dans-le-cluster).

**1. Pourquoi une GitHub App, et non une OAuth App.** Le launcher est joignable par deux adresses : l'interne
(`https://launcher.local`) et l'externe (`https://coupel.net/<sous-chemin>`). Une OAuth App n'accepte qu'une seule URL de
retour ; une GitHub App en accepte plusieurs. Une même App sert QUALIF et PROD : il suffit d'ajouter les URL de retour.

**2. Créer l'application** (compte GitHub de l'administrateur) :

1. Ouvrir `github.com` › photo de profil › **Settings** › **Developer settings** › **GitHub Apps** › **New GitHub App**.
2. **GitHub App name** : un nom unique sur GitHub, par exemple `Claude Launcher <ENV>` (ajouter un suffixe si pris).
3. **Homepage URL** : l'URL du dépôt ou `https://<hôte interne>`. Elle n'est pas appelée par le launcher.
4. **Callback URL** : une entrée par adresse, avec le bouton « Add Callback URL » pour la seconde (10 au maximum) :
   - interne : `https://<hôte interne>/oauth2/callback`, par exemple `https://launcher.local/oauth2/callback` ;
   - externe, si activée : `https://<hôte>[/<sous-chemin>]/oauth2/callback`, par exemple
     `https://coupel.net/claude/oauth2/callback` (PROD) ou `https://coupel.net/claude-qualif/oauth2/callback` (QUALIF).
   - Une URL en `.local` est acceptée : GitHub ne l'appelle jamais, c'est le navigateur qui y est redirigé.
5. **Expire user authorization tokens** : **décoché**. Coché, le jeton expire après 8 h et la session se coupe.
6. **Request user authorization (OAuth) during installation** : **coché**.
7. **Webhook** : **Active décoché**. Le launcher n'a pas besoin de webhook.
8. **Permissions** › **Account permissions** › **Email addresses** : **Read-only**. Sans cette permission, la connexion
   échoue. Aucune permission de dépôt ni d'organisation.
9. **Where can this GitHub App be installed?** : **Only on this account**.
10. Cliquer sur **Create GitHub App**.

**3. Récupérer le Client ID et le client secret.** Sur la page de l'App :

- **About** : noter le **Client ID** (il commence par `Iv`). Ce n'est pas l'**App ID**.
- **Client secrets** › **Generate a new client secret** : le secret n'est affiché **qu'une fois**. Le copier aussitôt.

**4. Installer l'App sur son compte** : page de l'App › **Install App** › installer sur le compte de l'administrateur
(« Install & Authorize »). Sans cette étape, la connexion n'aboutit pas.

**5. Stocker les deux valeurs hors git.** Un fichier par valeur, sans retour à la ligne final ni espace, en mode `600` :

```bash
cd <racine du projet>
read -rsp 'Client ID : ' v; printf '%s' "$v" > PRIVATE/<ENV>/github-client-id; echo
read -rsp 'Client secret : ' v; printf '%s' "$v" > PRIVATE/<ENV>/github-client-secret; echo; unset v
chmod 600 PRIVATE/<ENV>/github-client-id PRIVATE/<ENV>/github-client-secret
```

`PRIVATE/` est ignoré par git. Ne collez jamais ces valeurs dans un chat, un ticket ou un fichier suivi par git. Si un
secret a fuité, régénérez-le sur la page de l'App, puis remplacez-le (étape 7).

**6. Créer le Secret Kubernetes, avant le `helm upgrade`** :

```bash
kubectl -n <ns> create secret generic <nom-du-secret> \
  --from-file=client-id=PRIVATE/<ENV>/github-client-id \
  --from-file=client-secret=PRIVATE/<ENV>/github-client-secret
```

Dans `PRIVATE/<ENV>/values-local.yaml` :

```yaml
auth:
  existingSecret: <nom-du-secret>
  admins: [<login-github>]        # copié tel qu'affiché par GitHub, avec sa casse exacte
  users: []
```

Variante : `auth.github.clientId` et `auth.github.clientSecret` en valeurs Helm. Le chart crée alors le Secret lui-même.
**Attention** : `helm get values` et `helm template` affichent ces valeurs en clair, et elles sont stockées dans le Secret
de release. `existingSecret` reste la voie recommandée. Un `clientId` purement numérique se passe avec `--set-string`.

**7. Les logins GitHub.** Les listes `auth.admins` et `auth.users` reçoivent les logins **exactement comme GitHub les affiche**.
oauth2-proxy compare `--github-user` **en respectant la casse** : `<login>` et `<Login>` ne sont pas équivalents côté
proxy, même si le launcher les compare sans casse. Vérifier la casse exacte :

```bash
curl -s https://api.github.com/users/<login> | grep '"login"'
```

Une même identité saisie sous deux casses est refusée au rendu.

**8. Vérifier la paire Client ID / secret, sans se connecter.** Le fichier de test contient les deux valeurs : le
créer dans `_work/tmp`, puis le supprimer.

```bash
F=$(mktemp -p _work/tmp)
printf 'client_id=%s&client_secret=%s&code=invalid' \
  "$(cat PRIVATE/<ENV>/github-client-id)" "$(cat PRIVATE/<ENV>/github-client-secret)" > "$F"
curl -s -X POST https://github.com/login/oauth/access_token -H 'Accept: application/json' --data @"$F"
rm -f "$F"
```

Lire la réponse :

| Réponse | Signification |
|---------|---------------|
| `bad_verification_code` | paire valide (le code `invalid` est seul en cause) |
| `incorrect_client_credentials` | paire fausse : Client ID ou secret incorrect |
| `404` | Client ID inconnu, ou requête mal formée (ex. valeurs séparées par des retours à la ligne au lieu de `&`) |

**9. Dépannage.**

| Symptôme | Cause probable | Action |
|----------|----------------|--------|
| « Erreur de connexion », `500` | casse du login différente de celle de GitHub, ou secret périmé | vérifier la casse (étape 7) ; régénérer le secret si la paire est fausse (étape 8) |
| `missing github user` dans le sidecar | login absent de `auth.admins` / `auth.users` ou casse différente | corriger la liste, `helm upgrade` |
| `redirect_uri mismatch` | URL de retour absente ou différente de l'URL utilisée | ajouter l'URL exacte dans les Callback URL de l'App |
| connexion qui boucle | permission « Email addresses » absente, ou App non installée | étapes 2.8 et 4 |
| session coupée après 8 h | expiration des jetons utilisateurs active | décocher « Expire user authorization tokens » |

**Rotation du secret.** Régénérer le client secret sur la page de l'App, puis : avec `existingSecret`, mettre à jour le
Secret (étape 6) et **redémarrer le pod** : `kubectl -n <ns> rollout restart statefulset/<release>`. Avec les valeurs Helm,
un `helm upgrade` suffit : le pod redémarre seul.

**10. Une seule App pour plusieurs environnements.** Ajouter les URL de retour de chaque environnement dans la même App
(QUALIF et PROD), chacune avec son propre Secret Kubernetes dans son namespace.

#### 5. Vérifications obligatoires

Avant de déclarer l'accès « réservé au réseau interne », vérifiez la liste d'adresses :

1. Traefik doit garder l'adresse du client : `kubectl get svc -A -o custom-columns=NS:.metadata.namespace,NOM:.metadata.name,POLITIQUE:.spec.externalTrafficPolicy | grep -i traefik`
   → `Local`. Sur RKE2, Traefik est dans le namespace `traefik`. Avec `Cluster`, Traefik voit l'adresse d'un nœud, la liste ne sert à rien : ne pas valider.
2. Depuis une adresse de la liste : `curl -sk -o /dev/null -w '%{http_code}' https://launcher.local/healthz` → `200`.
   Si le LB Traefik n'est pas joignable depuis le poste d'essai, testez le NodePort de Traefik (`kubectl -n traefik get svc`) :
   `curl -sk --resolve "launcher.local:<port>:<IP d'un nœud>" -o /dev/null -w '%{http_code}' https://launcher.local:<port>/healthz`.
   Depuis un pod, la même commande que §5.4 (`--resolve`) sert de variante.
3. Depuis une adresse hors liste (autre réseau, VPN) : même commande → `403`.
4. Depuis un pod du cluster qui passe par l'Ingress. **Ce contrôle ne prouve la liste que si les nœuds du cluster n'en font
   pas partie.** Traefik voit l'adresse source : pour un pod, c'est l'adresse du nœud où il tourne. Si cette adresse est dans
   `allowedSourceRanges`, la réponse est `200` : la liste admet les nœuds, ce n'est pas une faille. Dans ce cas, n'en concluez
   rien, ou réduisez la liste pour exclure les nœuds. Les pods ne résolvent pas `.local` : passez `--resolve`.
   ```bash
   IP_LB=$(kubectl -n traefik get svc traefik -o jsonpath='{.status.loadBalancer.ingress[0].ip}')   # adresse du LB Traefik
   kubectl -n claude-ng2 run curl-test --rm -i --restart=Never --image=curlimages/curl -- \
     curl -sk -o /dev/null -w '%{http_code}\n' --resolve "launcher.local:443:$IP_LB" https://launcher.local/healthz
   ```
   Si Traefik est exposé autrement (NodePort), adaptez la commande à `kubectl -n traefik get svc`. En terminal, `-it` remplace `-i`.
5. Un en-tête `X-Forwarded-For` ne change rien : le contrôle porte sur l'adresse de la connexion. Depuis une adresse
   hors liste, contrôlez-le ainsi :
   ```bash
   curl -sk -o /dev/null -w '%{http_code}\n' -H 'X-Forwarded-For: 192.0.2.10' https://launcher.local/healthz   # → 403
   ```
6. **NetworkPolicy** : un pod qui n'est pas Traefik ne joint pas le launcher, même dans le namespace du launcher. Depuis un pod de test :
   `kubectl -n claude-ng2 run np-test --rm -i --restart=Never --image=curlimages/curl -- curl -s -m 5 http://claude-launcher.claude-ng2.svc:8080/healthz`
   → échec (délai). Une entrée par l'Ingress reste admise.

#### 6. Mise à jour et retour arrière

- **Mise à jour** : relancez `helm upgrade --install` avec le nouveau `image.tag` et le nouveau `image.digest`. Ne réutilisez
  jamais un tag déjà publié.
- **Jamais `--reuse-values` seul** : il ne reprend que les valeurs enregistrées et n'applique pas les défauts du chart de la
  nouvelle version (une clé ajoutée, comme `networkPolicy.*`, resterait absente). Utilisez `-f values.yaml` complet, comme
  à l'installation, ou `--reset-then-reuse-values` (même règle que `deploy.*.md`).
- **Retour arrière** : `helm rollback claude-launcher <révision> -n claude-ng2`. Les projets restent dans leurs pods.
- **Désinstallation** : `helm uninstall` retire les objets du chart. Il ne touche ni au PVC ni au PV créés par le chart
  (`keep`, purge : voir l'essai ci-dessus), ni à l'ancien PVC du coffre de la v6.4 (`<release>-secrets`, `keep`, conservé), ni au coffre commun de la racine, ni aux StatefulSets des projets, ni aux fichiers de la racine.
- **Essai sur une autre racine** : testez d'abord sur une racine dédiée (un autre `rootBase` et `volume`, un `hubName` et un
  namespace de test, par exemple `claude-guide-test`). N'ouvrez jamais un essai sur la racine de production. Créez le dossier
  de la racine d'essai sur MooseFS **avant** `helm install` (§1).
- **Purge d'un essai** : `helm uninstall` garde les volumes. Supprimez le PVC des projets et, s'il existe (installation venue de la v6.4), l'ancien PVC du coffre
  (`kubectl -n <ns> delete pvc <existingClaim> <release>-secrets`), puis les PV restés `Released` (`kubectl get pv` : celui du
  chart, et celui du coffre, dynamique, classe `retain`, retrouvé par `kubectl -n <ns> get pvc <release>-secrets -o jsonpath='{.spec.volumeName}'`).
  Le dossier du PV du coffre se trouve sur MooseFS sous `/pv_data/volumes/<nom du PV>` (provisionneur de la classe `retain` ;
  le nom du PV est celui donné par le `jsonpath` ci-dessus). Supprimez-le avec le dossier de la racine d'essai, dans le même
  cadre de droits que §1. Ne purgez jamais la racine de production.

#### 7. Cohabitation : cluster, hub Linux et exe Windows sur la même racine

Trois launchers peuvent partager la même racine : celui du cluster (interface web, `web.access: none`), le hub Linux (coque
tmux) et l'exe Windows (fenêtre native). Chacun a son cache et son nom (`hubName` ; `CL_HUB_NAME` sur le poste). Deux
launchers de même nom sont refusés.

- **Un seul launcher pilote un projet à la fois** : un témoin de présence indique qui pilote. Les autres affichent le projet
  « ouvert ailleurs » et proposent la **prise de main**.
- **Serveur de maquettes local** (hub et exe, pas le cluster) : `127.0.0.1:8765` par défaut pour le hub Linux, `127.0.0.1:8766`
  par défaut pour l'exe Windows. Le port se règle par `browser_server.listen` (par système : `hubs.<machine>.<système>.browser_server.listen`).
  Ce n'est pas « seul sur le poste » qui décide : l'exe reste sur 8766 tant qu'il n'a pas été réglé autrement.
- **`config.conf` créé par v6.3.0 sous une racine de base** : ses chemins sont écrits `${CL_ROOT_BASE}`, que chaque launcher
  développe avec sa propre forme de la racine. Un `config.conf` **existant** (la racine de PROD, par exemple) garde ses
  chemins tels quels : il n'est pas réécrit.
- **Limite** : ne partagez pas une racine **neuve** créée par v6.3.0 avec un launcher antérieur à v6.3.0. Il ne développe
  pas `${CL_ROOT_BASE}` et ne trouve donc pas ses projets.

#### 8. Backends distants depuis le pod

- **`k8s`** : fonctionne par défaut (ServiceAccount du pod, cluster du pod).
- **kubeconfig par backend** (`backends.<nom>.kubeconfig`) : un autre cluster se déclare avec son kubeconfig, déposé dans le
  coffre depuis les Réglages (`kubeconfig: true`) ou monté par le chart (`backends.kubeconfigs`, `kubeconfig: /chemin`). Sans
  repli sur le ServiceAccount si le fichier est illisible. Le launcher refuse les kubeconfigs qui exécutent une commande
  (`exec`, `auth-provider`) ou lisent un fichier du poste (`client-certificate`, `client-key`, `tokenFile`,
  `certificate-authority`). Il signale `insecure-skip-tls-verify` et `proxy-url`. Les contextes sont listés, le contenu jamais
  affiché.
- **ssh** : les clés et les empreintes se saisissent dans les Réglages du backend, par adresse **IP** plutôt que par nom
  court. Clé privée jamais relue ni affichée, phrase de passe refusée, empreinte confirmée explicitement, écritures journalisées
  sans contenu (`<CacheDir>/secrets-journal.jsonl`). Le client `ssh` est dans l'image.
- **podman et docker** : les clients sont dans l'image, mais ni démon ni service n'y tourne. Un `docker` en TLS se monte par
  `backends.docker.secretName` (`DOCKER_CERT_PATH`, `DOCKER_TLS_VERIFY=1`). Un `tcp://…:2375` sans TLS reste accepté.
- **« Tester »** : vérifie le client présent, la clé et l'empreinte (ssh), puis l'accès.

#### 8b. Pods projets (v7.0.0, breaking)

Un pod projet ne voit plus la racine partagée. Pour chaque volume du backend, seuls sont montés, en `subPath` et au même
chemin que dans le launcher :

- le **dossier du projet** ;
- **`CLAUDE_CONFIG_DIR`**.

Les dossiers « local » (emptyDir) restent montés par-dessus le dossier du projet. Sont **absents** du pod : `<racine>/.config`
(dont le coffre des secrets, voir [secrets.md](secrets.md)), `backends.yaml`, `.kube`, `.cache`, les binaires, les autres
projets et la racine elle-même. Un chemin hors de tout volume du backend est refusé (erreur « stockage partagé ») : aucun
repli sur la racine. Le dossier du projet ou `CLAUDE_CONFIG_DIR` égal à la racine d'un volume est refusé (erreur
« stockage partagé … racine » : monter un sous-dossier). Deux racines identiques déclarées avec des PVC différents sont
refusées (erreur « deux PVC »).

- **Jeton de ServiceAccount** : non monté (`automountServiceAccountToken: false`). Pour le remonter, poser
  `pod.automountServiceAccountToken: true` dans `backends.yaml` ; le diagnostic le signale (« jeton de ServiceAccount monté »).
- **Pods en marche à l'ancien modèle** (sans l'annotation `cl.mounts: "v2"`) : conservés, leur session continue. La carte
  affiche « Montages d'avant v7.0.0 : fermer puis rouvrir le projet pour les restreindre ». Le diagnostic le signale en
  **avertissement** (il ne bloque pas le backend). « Fermer » et « Forcer fermer » arrêtent ce pod ; la réouverture le
  recrée au nouveau modèle. Un pod arrêté, ou à recréer, est recréé au nouveau modèle.
- Docker, podman et ssh : inchangés (ils ne montent déjà que le projet et `CLAUDE_CONFIG_DIR`).
- Le coffre est hors des pods, mais **pas les jetons GitHub** : `GH_TOKEN` et `GITHUB_PERSONAL_ACCESS_TOKEN` figurent dans
  `.claude/settings.json` (`CLAUDE_CONFIG_DIR`, monté) et sont lisibles par les sessions du pod (voir [secrets.md](secrets.md)).

#### 9. Limites de v7.0.0 (risques acceptés)

Avec `auth.enabled: true` (défaut), l'accès est authentifié et les écritures sensibles sont réservées à l'admin (R1, §4b).
Les points ci-dessous restent vrais, sauf mention contraire.

- **Authentification désactivée (`auth.enabled: false`)** : comportement de v6.9.0. Seule la liste d'adresses de l'Ingress
  protège le launcher ; tout poste admis pilote les projets. Ne publiez jamais l'Ingress hors du réseau interne dans ce mode.
- **Écriture des secrets** (clés ssh, `known_hosts`, kubeconfig) : réservée à l'admin avec `auth.enabled: true`. Avec
  `auth.enabled: false`, une machine admise peut redéclarer un backend ssh, y déposer sa clé et son empreinte, puis lancer un
  projet qui exécute des commandes sur un hôte qu'elle contrôle. Atténuations : liste d'adresses, NetworkPolicy, journal des
  écritures, relevé d'empreinte limité aux backends déclarés (ni loopback, ni link-local, ni adresse du pod).
- **Pouvoir d'un `user`** : il exécute du code dans les pods de projets et y lit `GH_TOKEN` (voir [secrets.md](secrets.md)).
  Les pods projets tournent encore en root (capacités par défaut) : durcissement prévu en v7.1.0.
- **Pas de locataire** : tous les utilisateurs authentifiés voient les mêmes projets et backends ; « ses backends » arrive en v7.1.0.
- **Login GitHub renommable** : avant de renommer ou de supprimer un compte GitHub, retirez son login de `auth.admins` et
  `auth.users` ; un autre compte pourrait reprendre le login.
- **`/files` lisible depuis le LAN** : les fichiers des projets sont servis, sauf les éléments sensibles (`PRIVATE`, `.git`,
  `.claude`, `.env*`, clés, identifiants d'outils comme `.git-credentials`, `.npmrc`, `.docker`, `*.p12`, `*.pfx`, `*.jks`),
  les dossiers d'état du launcher et `_work/tmp`. Dans `_work`, seuls `_work/mockup` et `_work/test-plan` sont servis ;
  `_work/reports`, `_work/handoff` et `_work/tasks` sont refusés (404) et masqués dans les listes. Les requêtes cross-site sont
  refusées, sauf les sous-ressources de maquette et la navigation de premier niveau (ouverture d'une maquette par l'extension ou un lien), acceptée de toute provenance.
- **Script cross-site d'une maquette** : une page tierce peut exécuter un fichier `.js` d'un projet servi sous `/files` et lire
  ses variables globales. Les scripts de maquette ne sont pas restreints en `connect-src` (CDN et API publiques).
- **`web.access: token`** (`auth.enabled: false` seulement) : le jeton reste dans `<cache>/desktop-web-token`, sur le volume partagé de la racine : tout pod qui
  monte ce volume peut le lire. Les pods projets ne montent plus ce volume depuis v7.0.0 (§8b). Avec `web.access: none`, aucun jeton n'existe.
- **Saturation possible** : 32 flux `/api/events` au total, ouvrables par tout client qui atteint le port.
- **Contexte k8s** : sans `kubeconfig` du backend, le `context` d'un backend `k8s` est ignoré en cluster. Déclarez seulement
  des backends `k8s` du cluster où tourne le launcher.
- **Hors cluster, `web.access: none`** : tout processus local pilote le launcher. Hors cluster, `web.access` vaut `token` par défaut.
- **Tag mutable** : si `image.digest` n'est pas posé, `image.tag` peut désigner une image différente demain. Posez toujours
  l'empreinte. Le paquet ghcr de l'image est public : toute personne peut la tirer.
- **Types de Service** : le chart refuse `NodePort` et `LoadBalancer` ; seul `ClusterIP` est admis.
- **Arrêt** : le launcher attend au plus 20 s les ouvertures de projet en cours, puis détache les terminaux ; avec le délai de
  grâce de 30 s, l'arrêt tient en 25 s au pire. Les sessions tmux continuent dans leurs conteneurs.
