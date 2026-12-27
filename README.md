# Claude Launcher

Launcher pour piloter plusieurs projets Claude Code en parallèle : coque tmux sous Linux et macOS,
application native sous Windows, ou launcher dans un cluster Kubernetes (Helm). Compagnon de
[`claude_project_template`](https://github.com/CCoupel/claude_project_template) — mais utilisable
avec n'importe quel projet Claude Code.

**Site** : https://ccoupel.github.io/Claude-Launcher/

Le launcher est **Claude-Launcher-NG2** (v6) : un binaire Go, réactif, avec deux interfaces sur un
même cœur.

| Système | Interface | Les projets tournent |
|---|---|---|
| **Linux, macOS** | la **coque tmux** : navigateur de projets à gauche, tmux à droite ([ci-dessous](#linux-et-macos--la-coque-tmux)) | sur l'hôte, ou dans un conteneur local ou distant |
| **Windows** (v6) | une **application native** (`claude-launcher-ng2.exe`) : arbre des projets, cartes, un terminal par agent ([ci-dessous](#windows--lapplication-native)) | dans un conteneur **distant** (docker/podman en `tcp://` ou `ssh://`, `ssh`, Kubernetes) |
| **Kubernetes** (Helm, v6.4) | l'**interface web** servie par un pod du cluster, derrière un Ingress interne ([ci-dessous](#kubernetes-helm--le-launcher-dans-le-cluster)) | dans des pods du même namespace, et sur d'autres namespaces ou clusters (backends `k8s`, ssh, docker, podman) |

Depuis la v5, un projet peut **s'exécuter dans un conteneur** (podman, docker, podman ou docker par
ssh, Kubernetes) : il n'installe plus rien sur votre OS, choisit sa distribution (Debian, Ubuntu,
Rocky, Alpine…), peut tourner sur une autre machine, et sa session survit à l'arrêt du launcher.
Sans configuration, un projet tourne sur l'hôte comme avant (Linux et macOS). La v6 ajoute le
launcher **Windows natif** ; sous Linux, la coque tmux ne change pas.

> **v4 (Claude-Launcher-NG, `claude-launcher-ng`) est dépréciée.** Elle reste installable
> (voir [Revenir à la v4](#revenir-à-la-v4)) mais ne reçoit plus d'évolutions.
> **Passer de la v4 à la v5/v6 (ou revenir) uniquement avec tous les projets fermés.**
> Le passage de la v5 à la v6 se fait tout seul : voir [Passage à la v6](#passage-à-la-v6).

**Ce qui est livré en v6.6** (détail dans [CHANGELOG.md](CHANGELOG.md)) :

- **Gestion des projets** : « Nouveau projet » choisit la base et la catégorie dans des listes, et crée le projet
  depuis un **projet brut** (`git init`), un **template** (`/init-project` proposé) ou un **dépôt Git** (https ou ssh,
  jeton ou clé du backend). **Déplacer / renommer** un projet (clic droit, ou `m` dans F2) montre ce qui change avant
  de valider ; un déplacement interrompu se reprend ou s'annule. Guides : [`ng2/docs/configuration.md`](ng2/docs/configuration.md#déplacer-ou-renommer-un-projet-v660-216).
- **Dépôt cloné non approuvé** : son `env.json` n'est appliqué qu'après accord (Accepter / Ouvrir sans / Annuler), redemandé
  s'il change après un `git pull`. Guide : [approbation d'un dépôt cloné](ng2/docs/configuration.md#approbation-dun-dépôt-cloné-v660-215).
- **Configuration à chaud** : `config.conf` est relu sans relancer le launcher ; chaque option indique son effet (pastille et
  bulle), et un rappel propose seulement les actions utiles après enregistrement. Les éléments cachés (jetons) s'affichent
  à l'œil, en local seulement. Guide : [`ng2/docs/configuration.md`](ng2/docs/configuration.md#modifier-la-configuration-à-chaud-v660-225).
- **Mise à jour** : le launcher peut être relancé depuis l'interface après une mise à jour du binaire ; l'ancien binaire
  est gardé en `<exe>.bak-v<version>` et le retour arrière se fait à la main. Guide : [`ng2/docs/versions.md`](ng2/docs/versions.md#retour-arrière-manuel-windows-et-hub).
- **Fiabilité** : écriture atomique de `config.conf` (avec réessai sous Windows), tests stabilisés, panic de l'arrangement
  des panes corrigée.

**Ce qui est livré en v6.5** (détail dans [CHANGELOG.md](CHANGELOG.md)) :

- **Coffre des secrets partagé** : les clés ssh, `known_hosts` et kubeconfig des backends sont rangés dans **un seul coffre**,
  commun au hub Linux, à l'exe Windows et au pod : `<racine>/.config/claude-launcher-ng2/secrets/`, **en clair** (droits `0700`/`0600`,
  risque accepté : le stockage partagé et ses instantanés peuvent les lire). Les secrets d'un projet restent dans son dossier
  `PRIVATE/`, que le launcher n'écrit jamais. Les coffres de la v6.4 sont migrés automatiquement au démarrage (l'ancien coffre est
  conservé). Guide : [`ng2/docs/secrets.md`](ng2/docs/secrets.md). **Changement incompatible côté chart** : `CL_SECRETS_DIR` n'est plus
  posé et le PVC `<release>-secrets` n'est plus créé (monté en lecture seule pour la migration s'il existe).
- **Modèle et effort par défaut** (v8.4.0) : « Mes paramètres › Launcher » (groupe « Claude Code ») et la page « Défauts »
  règlent `CLAUDE_MODEL` et `CLAUDE_EFFORT`. Au niveau d'un projet, « Défaut de Claude Code » suit le réglage du compte.
- **Visibilité forcée d'un teammate** (v8.4.0) : l'œil de sa ligne passe par trois états (normal → forcé visible → normal) ;
  un teammate forcé visible n'est jamais masqué.
- **Masquage des teammates inactifs par projet** : un œil à trois états dans le titre de la carte TEAM (fermé = *auto hide*, ouvert =
  *no hide*, grisé = *default*, qui suit le réglage global) ; clic pour changer, clic droit pour choisir. Réglage `PROJECT_HIDE_IDLE`
  de `config.conf`, appliqué sans relance.
- **Fiabilité** : arrêt de l'exe Windows sans surveillant de fichiers bloqué, nettoyage des fichiers temporaires d'état, tests
  stabilisés ; la CI vérifie que `Chart.yaml` porte déjà la version du milestone.

**Ce qui est livré en v6.4**

- **Template** : la carte TEAM affiche la version du template du projet, avec un `⚠` quand une version publiée
  plus récente existe. La comparaison suit l'ordre des versions, sans proposer de retour en arrière.
- **Onglets** de l'interface native : liseré à la couleur du projet, titre et largeur stables, ordre réglable par
  glisser-déposer (gardé par poste, `Ctrl+Tab` suit cet ordre).
- **Backends distants** : clés ssh par backend, saisies dans les Réglages et rangées dans un coffre hors partage ; kubeconfig
  par backend `k8s` (dépôt dans le coffre ou chemin), avec refus des kubeconfigs qui exécutent une commande.
- **Interface web** : bandeau quand le serveur change de version ; les terminaux se rattachent seuls après un
  redémarrage du serveur.
- **Launcher de cluster** : fichiers des projets sous `/files`, NetworkPolicy active par défaut, arrêt borné à 25 s.
- **Sécurité** : le serveur de maquettes du hub et de l'exe ne sert plus `PRIVATE`, `.git`, `.claude`, les identifiants
  ni `_work` hors `_work/mockup`. Le launcher de cluster n'a **pas d'authentification** en v6.4 (elle arrive en v7.0.0) :
  ne l'exposez que sur le réseau interne.

---

## Linux et macOS : la coque tmux

Un navigateur de projets à gauche, tmux à droite :

- **Navigateur** : vos projets en arbre par catégorie (les sous-dossiers de `GITHUB_DIRS`), filtre à la
  frappe, souris. Badges git **local** (`●` au repos sur main, `✎` en cours, `◆` tout commité, `!` modifié
  sur main) et **remote** (`○` jamais poussé, `↑N` non poussé, `⇡` non mergé, `✓` publié, `↓N` en retard),
  badge template (`✔` à jour, `⚠` en retard, `⊘` sans template), badge milestone GitHub (`⚑` jaune en
  cours, orange terminé mais à publier, gris aucun en cours, vert publié — même règle que le panneau
  milestone du projet), `⇄N` (violet) = N pull requests ouvertes, `↺` si une session Claude est restée
  en suspens (rouge si interrompue par un crash), **exécution** (`⬡` env.json / conteneur pas encore
  créé, `⬢` cyan conteneur en marche, `⬢` gris arrêté, `⚠` backend inutilisable ou configuration
  invalide), consommation du compte Claude en bas. Les dossiers ajoutés, renommés ou supprimés
  apparaissent ou disparaissent seuls ; une racine devenue inaccessible (stockage partagé démonté) est
  marquée `⚠ inaccessible` et ses projets reviennent seuls au remontage.
- **`◈ État`, sous le navigateur** : suit la sélection et détaille le projet sans l'ouvrir — légende des
  icônes de sa ligne, git, versions, template, composition de la team (version du template de chaque
  teammate, modèle, effort, version de claude), fichiers.
- **Modèle et effort des teammates** (v6.9.0, accès web en v8.4.0) : la colonne « modèle · effort » de la carte TEAM se règle au clic
  (fenêtre native, coque tmux ou navigateur). Tout agent du registre est réglable, même sans template ; le teamleader hors registre aussi. Le choix est écrit dans le compagnon `.claude/agents/<agent>.md` et prend effet au
  prochain spawn (`⟳` tant qu'un teammate tourne avec une autre valeur). L'entrée « Défaut (template) » retire la
  surcharge ; un effort non pris en charge par le modèle est grisé. Le teamleader écrit aussi `.claude/settings.json`
  (la session en cours garde son modèle : `/model`, `/effort`). Dans le menu tmux : `d` `o` `s` `h` `f` (modèle), `0` `1`–`5` (effort), `t` (tout par défaut).
- **Onglet `⌗ Teamleaders`** : une vignette interactive par projet ouvert, à la couleur du projet.
- **Un onglet par projet** : le teamleader et ses teammates, rangés automatiquement (voir
  [Mise en page des teams](#mise-en-page-des-teams)) — sur l'hôte ou dans le conteneur du projet.
- **Création de projet** : double-clic sur une catégorie (ou « ✦ Nouveau projet ») — nom, type
  (**géré** : `git init`, remote facultatif, claude démarre sur `/init-project` ; **brut** : dossier et
  `CLAUDE.md` minimal), puis **exécution** (hôte ou socle de conteneur).
- **Mises à jour** : au lancement, NG2 installe la dernière release (binaire vérifié contre
  `SHA256SUMS`) ; une version sortie pendant qu'il tourne est annoncée et s'installe d'un clic. Un
  nouveau template est annoncé (masquable).
- **Connexion claude.ai surveillée** : ligne jaune 3 jours avant son expiration, rouge une fois expirée ;
  un clic ouvre `claude /login`.

| Action | Effet |
|---|---|
| `↑` `↓` `PgUp` `PgDn`, molette, clic sur un projet | sélectionner → détail sous le navigateur (un clic sur un projet ouvert bascule sur sa fenêtre) |
| `Entrée`, double-clic sur un projet | ouvrir / rejoindre le projet (un projet jamais configuré demande d'abord où il tourne) |
| `F2` sur un projet fermé | reconfigurer son exécution : hôte, socle, backend |
| bouton `⟳ Rafraîchir` (en-tête de la carte) ou `F5` sur le projet | relire toutes les méta-données du projet (v8.3.0, #448) ; sur un conteneur, attend qu'il soit prêt, avec l'avancement (#337). Un second ⟳ du même projet dans les 30 s est refusé : le bouton affiche le décompte |
| menu du projet : `Ouvrir`, `Fermer`, `⟳ Rafraîchir`, `Forcer la fermeture…`, `⇄ Déplacer / renommer…`, `⚙ Réglages du projet…` | (#342 : l'édition du fichier de configuration est dans `⚙ Réglages du projet…`, « Éditer en JSON » ; « Changer de backend… » n'est plus dans le menu) |
| clic hors projet (catégorie, zone vide, en-tête) | onglet `⌗ Teamleaders` |
| double-clic sur une catégorie ou une racine | créer un projet dans ce dossier |
| frappe | filtrer |
| `Ctrl+←` `Ctrl+→` ou glisser la bordure | redimensionner le navigateur (mémorisé) |
| `Tab`, `Alt+←/→` | passer du navigateur à tmux |
| `Ctrl+B R` dans un projet | remettre en ordre les panes de la team |
| double-clic sur un pane d'une team | plein écran (comme `Ctrl+B z`) ; à nouveau pour revenir |
| dans un projet en conteneur | `Ctrl+B` + touche agit dans le conteneur ; `Ctrl+B Ctrl+B` + touche = préfixe du hub |
| clic sur `↑ NG … cliquer pour installer` (vert) | installer la nouvelle version, déjà téléchargée et contrôlée (projets conservés) |
| clic sur `↑ NG … réessayer` (jaune) | relancer tout de suite le téléchargement de la nouvelle version |
| clic sur `↑ tpl … cliquer pour installer` (vert) | adopter la nouvelle version du template |
| `Ctrl+U`, clic sur `✕` | masquer une annonce de mise à jour |
| clic sur `⚠ connexion claude.ai …` / `✗ … expirée` | fenêtre `login` qui lance `claude /login` |
| `F5` | rechercher les mises à jour, relire la consommation et la liste des projets maintenant |
| `F1` | aide : commandes et raccourcis |
| `Esc` | effacer le filtre ; sinon quitter : `l` launcher seul (projets conservés), `t` puis `o` tout fermer |

Guides détaillés (installation, configuration, Windows, cluster, interface, dépannage) : [`ng2/README.md`](ng2/README.md).

---

## Windows : l'application native

![Interface native : arbre des projets, cartes ◈ État, team d'un projet](ng2/docs/desktop.png)

`claude-launcher-ng2.exe` est une **application Windows** (Wails + WebView2) : un double-clic ouvre
une fenêtre, sans terminal ni tmux sur le poste. Elle s'adresse à ceux dont le poste de travail est
sous Windows et dont les projets tournent sur des serveurs Linux (docker, podman, ssh, Kubernetes) :
même arbre, mêmes badges et mêmes règles que la coque, puisque les deux interfaces partagent le même
code (`core`).

- **À gauche** : versions et annonces de mise à jour, consommation du compte Claude, filtre, **arbre
  des projets** par racine et catégorie (rendu d'un arbre Windows 11, compact, racines et catégories
  repliables), avec la pastille d'état et tous les badges de la coque ; dessous, les **cartes
  ◈ État** du projet sélectionné (Projet et légende, Milestone, Team, Fichiers), repliables.
- **À droite** : l'onglet **⌗ Teamleaders** (une vignette interactive du leader de chaque projet
  ouvert) et **un onglet par projet ouvert**, allumé tant qu'un agent travaille. Dans un onglet,
  chaque agent (leader, teammates) est un **terminal** (xterm.js) à la place que lui donne tmux :
  même mise en page des teams que la coque (leader et `cdp` en haut, actifs éclaircis en ordre MRU,
  inactifs assombris).
- **Ouverture** par double-clic ou `Entrée` : sortie et questions de l'ouverture dans un terminal,
  puis les questions du template (`/init-project`) et de reprise dans le pane du leader, comme sous
  Linux. Fermer la fenêtre **détache** l'interface : les sessions continuent dans leur conteneur et
  sont retrouvées au lancement suivant.
- **En-tête** : thème **Auto / Jour / Nuit** (Auto suit Windows) et **`⚙ config`** (`Ctrl+,`), un
  éditeur des fichiers de configuration (`config.conf`, `backends.json`, `env.json`) qui valide à la
  frappe et refuse d'enregistrer un fichier invalide.

| Action | Effet |
|---|---|
| `↑` `↓`, clic | sélectionner un projet (cartes ◈ État) ; clic sur un projet ouvert : son onglet |
| `Entrée`, double-clic | ouvrir / rejoindre le projet |
| `Ctrl`+clic, `Suppr` | fermer le projet (question o/N, `/exit`, arrêt du conteneur) |
| double-clic sur une catégorie, `✦ Nouveau projet` | créer un projet |
| frappe | filtrer ; `Échap` efface le filtre |
| `F1` / `F2` / `F5` | aide et légende / exécution du projet / mises à jour, conso et arbre maintenant |
| `Ctrl+D` / `Ctrl+,` | diagnostic des backends / fichiers de configuration |
| double-clic sur l'en-tête d'un pane, `Ctrl+B z` | plein écran du pane (aller-retour) |
| `Ctrl+B R` | remettre en ordre la team |
| `Ctrl+Maj+W`, `×` de l'onglet | détacher l'onglet (la session continue) |
| `Échap` (filtre vide) | quitter : `l` l'interface seule, `t` puis `o` tout fermer |

**Différences avec la coque Linux** : pas de projet « sur l'hôte » ni de moteur local (`host`,
Docker Desktop, socket locale : refusés avec un message) ; pas de tmux sur le poste, le tmux de
chaque projet tourne dans son conteneur ; les commandes utiles du préfixe `Ctrl+B` ont un
équivalent ; détacher / rattacher la coque d'un autre terminal n'a pas d'objet. Tableau complet des
raccourcis et fonctionnement : [`ng2/docs/windows.md` — Interface native](ng2/docs/windows.md#interface-native-desktop).

Sous Linux, `claude-launcher-ng2 desktop` sert la même interface dans le navigateur ; la coque tmux
reste le défaut.

---

## Kubernetes (Helm) : le launcher dans le cluster

Le launcher peut tourner **dans un pod Kubernetes** et servir son interface web à un réseau interne. Il pilote les
projets, qui tournent dans des pods du même namespace. Le chart Helm `claude-launcher` installe le tout : un
StatefulSet à une réplique, un Service `ClusterIP`, un ServiceAccount avec un Role limité au namespace, et un Ingress
Traefik ou nginx. L'image est publiée sur ghcr, avec son empreinte jointe à chaque release.

**Prérequis** : un cluster avec Traefik ou nginx et cert-manager ; un namespace dédié ; un volume RWX pour la racine
des projets (PVC existant, ou créé par le chart) ; un nom `.local` (mDNS) pour l'accès, par exemple `launcher.local` ;
une CA interne cert-manager dont le certificat public est installé sur les postes ; **une application GitHub**
(GitHub App) par environnement, avec son Secret (`client-id`, `client-secret`) dans le namespace, créé avant l'installation.

```bash
VERSION=8.1.0
TAG=v$VERSION
DIGEST=$(sed -nE 's/.*@(sha256:[0-9a-f]+).*/\1/p' claude-launcher-image-$TAG.digest)   # empreinte jointe à la release
CHART=oci://ghcr.io/ccoupel/charts/claude-launcher

helm upgrade --install claude-launcher "$CHART" --version "$VERSION" -n claude-ng2 \
  -f values.yaml --set image.tag="$TAG" --set image.digest="$DIGEST"
```

Valeurs clés (`values.yaml`) : `rootBase` (racine des projets, dans le pod), `hubName`, `volume.existingClaim`,
`ingress.controller` (`traefik` ou `nginx`), `ingress.className`, `ingress.host`, `ingress.allowedSourceRanges` (liste
d'adresses admises, non vide, jamais `/0`), `ingress.tls.clusterIssuer` ou `secretName`.

**Créer la GitHub App** (une seule App pour QUALIF et PROD, [procédure complète](ng2/docs/kubernetes.md#4c-créer-la-github-app)) :

1. github.com › Settings › Developer settings › GitHub Apps › **New GitHub App**.
2. **Callback URL** : une par adresse, interne `https://<hôte interne>/oauth2/callback` et externe `https://<hôte>[/<sous-chemin>]/oauth2/callback`.
3. Décocher **Expire user authorization tokens** et **Webhook (Active)** ; cocher **Request user authorization (OAuth) during installation**.
4. Permission **Account › Email addresses : Read-only** ; installable **Only on this account**.
5. Noter le **Client ID** (commence par `Iv`), générer un **client secret** (affiché une fois), puis **Install App**.
6. Déposer les deux valeurs hors git (`PRIVATE/<ENV>/github-client-id`, `github-client-secret`, sans retour à la ligne) et
   créer le Secret `kubectl -n <ns> create secret generic <nom> --from-file=client-id=… --from-file=client-secret=…` **avant** `helm upgrade`.
7. Logins `auth.admins` : copiés avec la **casse exacte** de GitHub (`https://api.github.com/users/<login>`).

**Authentification (v7.0.0)** : `auth.enabled: true` par défaut. Un sidecar oauth2-proxy place le launcher derrière une
connexion GitHub ; `web.access` est alors imposé à `proxy`. Les comptes se déclarent dans les valeurs, non secrètes :
`auth.admins` (rôle `admin`, obligatoire si GitHub est activé) et `auth.users` (rôle `user`). Les logins se copient
**avec leur casse exacte**, telle qu'affichée par GitHub. Les clés de l'application GitHub vont dans
`auth.existingSecret` (recommandé) ou dans `auth.github.clientId` / `clientSecret` (valeurs Helm, à garder hors git).
Un compte local de secours `admin@local` existe, sur l'hôte interne seulement : son mot de passe est généré par le chart
et se lit dans le Secret `<release>-local-admin`. `auth.enabled: false` rétablit le comportement de v6.9.0 (liste
d'adresses seule).

**Rôles et audit (v7.0.0)** : `admin` gère le serveur, les options globales, le coffre des secrets des backends et les
champs de `backends.json` qui touchent au pod ; `user` gère ses projets et ses backends. Chaque appel est journalisé
(`audit.jsonl` et sortie du conteneur `launcher`).

**Pods projets (v7.0.0)** : ils ne montent que leur dossier et `CLAUDE_CONFIG_DIR`, sans le coffre, sans `backends.json`,
sans `.kube` et sans jeton de ServiceAccount.

**Accès externe** : `externalIngress` expose le launcher hors du LAN, derrière l'authentification (il exige
`auth.enabled: true`). `externalIngress.pathPrefix` permet un sous-chemin d'un hôte partagé, par exemple
`coupel.net/claude-qualif` : le risque d'origine partagée est accepté par l'utilisateur pour QUALIF et PROD, et HSTS n'est
pas posé dans ce mode (voir le guide).

**Limites** (risques acceptés en v7.0.0) : pas de locataire (tous les utilisateurs voient les mêmes projets et backends) ;
pods projets encore en root (v7.1.0) ; un login GitHub renommable doit être retiré de `auth.admins` / `auth.users` avant
de renommer ou de supprimer son compte ; le coffre reste en clair sur la racine partagée. L'accès n'est plus seulement
réseau : la liste d'adresses reste une barrière en amont.

Le guide complet (schéma des zones de confiance, valeurs, vérifications de la liste d'adresses, mise à jour, retour arrière,
cohabitation avec le hub et l'exe Windows, backends distants) est dans
[`ng2/docs/kubernetes.md`](ng2/docs/kubernetes.md#installer-le-launcher-dans-kubernetes-par-helm-accès-interne). Le modèle multi-utilisateur (v7.1.0) est décrit dans la section suivante. Pour passer d'un hub à un
launcher de cluster sans perte : [`ng2/MIGRATION.md`](ng2/MIGRATION.md#14-passer-dun-hub-à-un-launcher-de-cluster-ou-en-ajouter-un-à-côté).

---

## Mode serveur multi-utilisateur (v7.1.0)

Le launcher de cluster sert plusieurs personnes, authentifiées par GitHub. Chacune a **son espace** : ses backends (un cluster
Kubernetes ou un moteur docker ou podman qu'elle possède), son coffre et ses réglages. **La plateforme ne fournit ni stockage
ni calcul** : vos projets tournent sur vos backends, avec vos accès. L'administrateur est un utilisateur comme les autres, avec
en plus l'administration du serveur.

- Modèle, schémas et règles : [`ng2/docs/saas.md`](ng2/docs/saas.md).
- Déclarer un backend (Role minimale, TLS docker, pools, mise en pause, dépannage) : [`ng2/docs/backends-utilisateur.md`](ng2/docs/backends-utilisateur.md).
- Secrets et jetons (PAT GitHub, `claude setup-token`) : [`ng2/docs/secrets.md`](ng2/docs/secrets.md).
- Installation dans le cluster et valeurs Helm : [`ng2/docs/kubernetes.md`](ng2/docs/kubernetes.md).
- Les fichiers d'un projet ont une nouvelle adresse : `/files/<identité>/<catégorie>/<projet>/…` (**v7.1.0, incompatible**).
  Les anciennes adresses (`/files/<catégorie>-<projet>/…`, `/files/<catégorie>/<projet>/…`) ne sont plus redirigées depuis la v7.2.0 : `404`.
- Un projet qui ne peut pas s'installer (outils manquants, bootstrap refusé, réseau) **reste**, arrêté, avec la cause nommée ;
  « Ouvrir » réessaie. Les outils (`tmux`, `git`, `curl`, `gh`) sont installés au démarrage depuis les dépôts de la distribution ; vous pouvez changer l'image du projet.
- **v7.1.1** : `gh` est requis avant que le projet soit prêt (sinon le projet reste arrêté, cause nommée). Dans le
  conteneur, `sudo` sans mot de passe est disponible pour votre uid, au démarrage (`setup`) et dans la session : voir
  [`docs/adr/0001-sudo-conteneur-utilisateur.md`](docs/adr/0001-sudo-conteneur-utilisateur.md) pour le risque accepté.
  Les conteneurs créés avant la v7.1.1 sont mis à niveau à leur prochaine ouverture (patch k8s, recréation docker/podman ;
  une session ouverte est fermée, après confirmation).
- **v8.2.4** : les étapes `setup` et `on_start` s'exécutent chacune dans leur propre shell, et peuvent être nommées
  (`{name, run}`, éditeur à blocs « ## nom ») ; l'administrateur peut accorder des droits de conteneur, dont le préréglage
  buildah. Voir [`ng2/docs/configuration.md`](ng2/docs/configuration.md).
- Procédure de déploiement et dépannage des backends : [`ng2/docs/backends-utilisateur.md`](ng2/docs/backends-utilisateur.md).

> **Avant de coller un jeton `claude setup-token`** : il est exposé à toutes vos sessions de projet, y compris à un dépôt cloné
> malveillant. Il est rangé en clair dans votre coffre.

> **Mise à jour vers v7.1.0 (opération obligatoire)** : fermez puis rouvrez chaque projet en marche (ou `tmux kill-server` dans
> son conteneur), puis faites tourner les secrets : PAT GitHub, jeton `claude setup-token`, variables d'environnement et jeton
> d'appariement du navigateur. Les sessions anciennes gardent leurs valeurs dans l'`argv` du serveur tmux jusqu'à ce qu'elles
> soient recréées. Le correctif exige un tmpfs (`/dev/shm` ou `$XDG_RUNTIME_DIR`).

### Comptes, inscription et limites (v8.1.0)

- **Comptes** : l'admin accepte, refuse, suspend, réactive ou révoque les comptes depuis la page Comptes. Les comptes
  listés dans `auth.admins` et `auth.users` sont toujours actifs. Suspendre ou révoquer arrête les projets en marche.
- **Inscription** : fermée par défaut. Avec `auth.registration.enabled: true`, un compte GitHub inconnu dépose une
  demande sur `/access-request`.
- **Limites** : `users.maxProjects` (30) et `users.maxRunningProjects` (5), par compte, admins compris.
- **Réseaux privés (v8.1.1)** : un backend d'utilisateur ne joint que l'Internet public, sauf si l'admin active
  `users.allowPrivateNetworks` (global, `CL_USERS_ALLOW_PRIVATE`) ou la case « Réseaux privés » d'un compte (option
  `allowPrivate`). Règle « global OU compte ». Loopback, link-local et métadonnées restent toujours refusés.
- **Coffre** : les jetons sont chiffrés au repos. Sauvegarder la clé `<release>-vault-key` hors cluster
  (voir `docs/migration-v8.md`).
- **Jeton claude par projet** : saisi dans « Exécution » ; prioritaire sur le jeton de l'utilisateur.

```bash
# Inscription ouverte (values-local.yaml)
auth:
  registration:
    enabled: true
```

## Installation

### Linux et macOS

**1. NG2** — un binaire statique par plateforme (linux et macOS, amd64 et arm64), publié avec chaque
release, accompagné d'un `SHA256SUMS` :

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m)
case "$arch" in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac
curl -fsSL "https://github.com/CCoupel/Claude-Launcher/releases/latest/download/claude-launcher-ng2-$os-$arch" \
  -o ~/.local/bin/claude-launcher-ng2 && chmod +x ~/.local/bin/claude-launcher-ng2
```

Prérequis : `tmux`, `git`, `bash` (lecture de la config) et `claude`. Pour les projets en conteneur,
selon le backend : `podman`, le client `docker`, `kubectl` ou `ssh` (rien à préinstaller dans les
images : le launcher y installe tmux, git, claude et les paquets du projet).

**2. Configuration** — au premier lancement, NG2 crée `~/.config/claude-launcher-ng2/config.conf`
(copie de la config v4 `~/.config/claude-launcher.conf` si elle existe). Pour un launcher portable
(binaire sur un stockage partagé), la config peut être posée **à côté du binaire**, dans
`.config/claude-launcher-ng2/` : elle est alors prioritaire.

```bash
claude-launcher-ng2 configure   # crée la config si besoin et l'ouvre dans $EDITOR (nano par défaut)
claude-launcher-ng2 backends    # backends d'exécution, conteneurs, diagnostic
claude-launcher-ng2 help        # commandes et raccourcis (F1 dans le launcher)
```

**3. Lancement** :

```bash
claude-launcher-ng2
```

### Windows

Prérequis : Windows 10 à jour ou Windows 11 (amd64), au moins un backend **distant** (docker ou
podman exposé en `tcp://` ou joint par `ssh://`, machine `ssh`, ou Kubernetes), et les projets sur
un **stockage partagé** que ces backends montent (NFS, MooseFS…) et que le poste voit (partage
réseau, lecteur réseau ou `\\wsl.localhost\…`).

**1. L'exécutable** — `claude-launcher-ng2.exe` est publié avec chaque release, dans le même
`SHA256SUMS` que les binaires Linux et macOS. Le poser dans un dossier **où vous pouvez écrire**
(la mise à jour automatique remplace l'exe en place : pas `C:\Program Files`). Dans PowerShell :

```powershell
$d = "$env:LOCALAPPDATA\Programs\claude-launcher-ng2"; New-Item -ItemType Directory -Force $d | Out-Null
$u = "https://github.com/CCoupel/Claude-Launcher/releases/latest/download"
Invoke-WebRequest "$u/claude-launcher-ng2.exe" -OutFile "$d\claude-launcher-ng2.exe"
Invoke-WebRequest "$u/SHA256SUMS" -OutFile "$d\SHA256SUMS"
(Get-FileHash "$d\claude-launcher-ng2.exe").Hash.ToLower()       # même somme que la ligne ci-dessous
Select-String -Path "$d\SHA256SUMS" -Pattern "claude-launcher-ng2.exe"
```

L'exe n'est pas signé : si SmartScreen bloque le premier lancement d'un fichier téléchargé par le
navigateur, « Informations complémentaires » → « Exécuter quand même ». Variante **portable** : poser
l'exe à côté d'un dossier `.config\claude-launcher-ng2\` qui contient un `config.conf` (par exemple
sur le stockage partagé, à côté du binaire Linux) ; il prend alors cette configuration, partagée avec
le hub Linux (étape 4).

**2. Runtime WebView2** — présent sur Windows 11 et Windows 10 à jour ; sinon :
`winget install --id Microsoft.EdgeWebView2Runtime -e`.

**3. Outils externes** — non embarqués. Le launcher pilote les backends par leurs clients en ligne
de commande ; il ne demande que ceux des backends **déclarés**, et l'écran « Premier lancement —
outils requis » liste ceux qui manquent avec leur commande :

| Outil | Requis par | Installation |
|---|---|---|
| `git` | le launcher (badges, template) | `winget install --id Git.Git -e` |
| `gh` | facultatif (sinon l'API GitHub) | `winget install --id GitHub.cli -e` |
| `ssh` | backend `ssh`, docker en `ssh://` | intégré à Windows 10/11 ; sinon `Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0` |
| `docker` | backends docker (client seul, sans Docker Desktop) | `winget install --id Docker.DockerCLI -e` |
| `podman` | backends podman | `winget install --id RedHat.Podman -e` |
| `kubectl` | backend `k8s` | `winget install --id Kubernetes.kubectl -e` |

`claude` n'est pas nécessaire sur le poste (il tourne dans les conteneurs), sauf pour lancer
`claude /login` depuis l'alerte de connexion ; sinon `/login` se tape dans le leader d'un projet.

**4. Configuration** — `config.conf`, `backends.json` et `projects.json` sont dans
`%AppData%\claude-launcher-ng2\` (ou le dossier portable), le cache dans
`%LocalAppData%\claude-launcher-ng2\`. Le plus simple est de **partager la configuration du hub
Linux** (mode portable) : elle reste écrite en chemins Linux, et il suffit d'ajouter au
`backends.json` un bloc pour la machine Windows (son nom d'hôte, que WSL reprend ; le fichier est en JSON depuis la
v8.2.0, un `backends.yaml` existant est converti à la première lecture) :

```json
{
  "hubs": {
    "MON-PC": {
      "paths": [
        { "local": "\\\\wsl.localhost\\Ubuntu\\share\\MFS", "remote": "/share/MFS" }
      ],
      "windows": {
        "browser_server": { "listen": "127.0.0.1:8766" },
        "hub_cache": "\\\\wsl.localhost\\Ubuntu\\home\\moi\\.cache\\claude-launcher-ng2"
      }
    }
  }
}
```

- `paths` : le launcher lit les projets par le chemin du poste, mais transmet **toujours** le chemin
  Linux aux backends (montages, noms, labels, `CLAUDE_CONFIG_DIR`, `projects.json`) : un projet
  ouvert de Windows ou du hub Linux est le même. Une entrée de forme Windows ne vaut que sous
  Windows : le hub Linux qui lit le même fichier n'en voit rien.
- `windows:` (comme `linux:` et `darwin:`) surcharge les réglages de la machine pour un seul
  système : `browser_server` (serveur web des fichiers ouverts dans Chrome : 8765 pour le hub Linux,
  8766 pour l'exe Windows par défaut, car WSL partage le `localhost` de Windows), `hub_cache` (cache
  d'état du hub Linux, lu sans y écrire, pour afficher l'arbre plus vite à travers
  `\\wsl.localhost`), `browser_paths`, `browser_device`, `paths`, `remote_user`.
- Une clé mal tapée sous `hubs:` n'est **jamais une erreur** (le fichier est partagé avec le hub de
  production) : elle est ignorée et signalée par un bandeau au démarrage et par le diagnostic.
- Sans configuration partagée : `claude-launcher-ng2.exe configure` (Bloc-notes) ou `⚙ config` dans
  l'interface. Dans `config.conf`, écrire un chemin Windows entre **guillemets simples** :
  `GITHUB_DIRS=('\\wsl.localhost\Ubuntu\share\MFS\ROOT\CLAUDE_PROJETS')`.
- **Racine de base** (v6.3.0) : les chemins `…/CLAUDE_PROJETS` ci-dessus sont des exemples. Pour placer la
  configuration, la config de claude et les projets sous un autre dossier, lancer le launcher avec
  `--root-base <dossier>` (ou `CL_ROOT_BASE=<dossier>`). Le détail de la priorité et de ce qui est créé est dans
  `ng2/docs/installation.md`, section « Config portable ».

**Avertissements**

- Seuls les backends **distants** sont acceptés : `host`, docker ou podman sans `host` (socket
  locale, Docker Desktop) sont refusés, avec un message dans le diagnostic et à l'ouverture.
- **kubectl** lit `%USERPROFILE%\.kube\config`, pas le `~/.kube/config` du hub Linux : le copier
  (depuis WSL : `cp ~/.kube/config /mnt/c/Users/<vous>/.kube/config`) ou définir `KUBECONFIG`.
- Le stockage partagé doit être visible **avant** le lancement : le launcher ne démarre pas WSL.
  Les projets lus par `\\wsl.localhost` (9P) ou un lecteur réseau sont relus périodiquement ; en
  cas de lenteur, joindre `%LocalAppData%\claude-launcher-ng2\desktop-perf.log` au signalement.
- Un `listen` déclaré pour les deux systèmes (`hubs.<machine>.browser_server`, `defaults`) vaut pour
  les deux : donner alors son propre port à l'exe, sous `windows:`.

**5. Lancement** — double-clic sur `claude-launcher-ng2.exe`. `Ctrl+D` (ou
`claude-launcher-ng2.exe backends` dans une invite) affiche le diagnostic : backends, outils,
correspondance des chemins, serveur web, réglages ignorés. L'exe se met à jour comme le hub Linux :
l'annonce orange → jaune → verte prépare la nouvelle version, un clic l'installe (l'ancien exe est
renommé en `.old`, supprimé au lancement suivant). Détails :
[`ng2/docs/windows.md` — Windows](ng2/docs/windows.md#windows-v6).

### Kubernetes (Helm)

Installation du launcher dans le cluster : voir
[Kubernetes (Helm) : le launcher dans le cluster](#kubernetes-helm--le-launcher-dans-le-cluster) ci-dessus.

### Configuration (`config.conf`)

`claude-launcher-ng2 configure` crée la configuration si besoin et l'ouvre ; sous Windows, `⚙ config`
l'édite aussi dans l'interface.

**Variables disponibles dans la config :**

| Variable | Rôle |
|----------|------|
| `GITHUB_DIR` | Répertoire contenant vos projets |
| `GITHUB_DIRS` | Plusieurs dossiers racine (remplace `GITHUB_DIR`) ; les projets sont rangés par catégorie |
| `GITHUB_TOKEN` | Token GitHub (gh CLI + MCP) |
| `CLAUDE_DISABLE_MOUSE` | `1` = désactive la souris dans Claude Code |
| `CLAUDE_EXPERIMENTAL_TEAMS` | `1` = active les agent teams |
| `CLAUDE_OPTIONS` | Options passées à `claude` |
| `RESUME_MODE` | Reprise de la dernière conversation à l'ouverture d'un projet : `ask` (question, défaut), `always`, `never` |
| `RESUME_MAX_AGE_H` | Reprise proposée seulement si la conversation a moins de N heures (défaut 24) |
| `EXTRA_ENVS` | Variables d'environnement supplémentaires |
| `COLOR_PALETTE`, `PROJECT_COLORS` | Couleurs de fond des projets (indices tmux 256) |
| `PANE_ACTIVE_BRIGHTEN_STEP`, `PANE_INACTIVE_DARKEN_STEP` | Teinte des teammates actifs (éclaircis) et inactifs (assombris), 1 = léger, 5 = fort (défaut 1) |
| `LAYOUT_2ROW_LEADER_PCT` | Hauteur du teamleader (%) quand la team tient sur 2 lignes (≤ 5 teammates, défaut 50) |
| `LAYOUT_3ROW_LEADER_NUM`, `LAYOUT_3ROW_MID_NUM`, `LAYOUT_3ROW_DEN` | Au-delà de 5 teammates : fractions leader / ligne du milieu (défaut 3/7 et 2/7) |
| `CLAUDE_CONFIG_DIR` | Config de claude (`~/.claude` par défaut) pour toutes les sessions du launcher, hôte et conteneurs ; relative au dossier de la config ; une variable déjà définie au lancement l'emporte |
| `SHARE_WRITE_TIMEOUT` | Délai (s, défaut 10, bornes 2–120) au-delà duquel une écriture de `config.conf` sur le partage est abandonnée (clic de bascule, œil, couleur) ; l'écriture reprend seule au retour du partage |
| `ATTENTION_NOTIFY` | `1` = notifications système (fenêtre native) ou du navigateur (`--web`) quand un teamleader attend une réponse (défaut 1) ; le badge « ❓ en attente » reste affiché dans tous les cas |
| `USAGE_REFRESH_SEC` | Secondes entre deux lectures de la consommation du compte (min. 60, défaut 120) ; après un échec (429…), pause de max(5 min, 2 × cette valeur) |

`EXTRA_ENVS` permet de passer n'importe quelle variable d'env à Claude Code :

```bash
EXTRA_ENVS=(
  "ANTHROPIC_API_KEY=sk-ant-..."
  "MY_API_URL=https://api.example.com"
)
```

**Comportements à l'ouverture d'un projet :**
- **Projet jamais configuré** : le launcher demande d'abord où il tourne (hôte, ou un socle de
  conteneur sur un backend) ; le choix est gardé. Un projet configuré se lance **uniquement** sur son
  backend (F2 pour le changer) ; si sa configuration n'est plus valable, il est marqué `⚠` et refusé,
  jamais lancé ailleurs.
- `init-project.md` est copié dans `.claude/commands/` du projet (depuis le cache, resynchronisé depuis
  GitHub) ; si le template du projet est en retard, `claude` démarre sur `/init-project` après
  confirmation.
- **Reprise après crash** : si le projet a une conversation de moins de `RESUME_MAX_AGE_H` heures
  restée en suspens, le launcher propose de la reprendre (`claude --resume <id>`) ; le teamleader
  repris reçoit une consigne pour respawner toute sa team. Rien n'est proposé si la conversation tourne
  encore (sur l'hôte ou dans un conteneur), ni si elle a été close par `/end-session` ou quittée
  proprement (`Ctrl+C`, `/exit`). Un projet non géré par le template reçoit un `/end-session` minimal.
- **Démarrer la session** : un projet géré (`start-session.md` présent) sans team lance claude avec une question
  `session non démarrée — lancer /start-session ? [O/n]`, après la question `/init-project` éventuelle. Une team
  existante, une reprise ou un projet non géré ne pose pas la question.
- NG2 se met à jour au lancement, puis vérifie GitHub toutes les 2 minutes avec un jeton GitHub, 5 minutes sans (ou sur `F5`) — sans jeton, plusieurs instances derrière la même adresse IP peuvent atteindre le quota anonyme de 60 requêtes/h (`429`) : régler `GITHUB_TOKEN` dans `config.conf` (voir `ng2/docs/versions.md`).

**Consommation du compte Claude :** sous la liste des projets, les fenêtres de quota du compte
(session, semaine, limites par modèle) — même source que la page « Utilisation » de claude.ai. Le cache
`~/.cache/claude-launcher/usage.json` est **partagé avec les panneaux milestone des projets** (et monté
dans les conteneurs locaux) : le launcher est le seul à appeler l'endpoint tant que ce cache est frais.
La **date de renouvellement** de chaque fenêtre (session 5 h, semaine 7 j) est colorée d'après une projection linéaire
de l'épuisement (rythme moyen depuis le début de la fenêtre, extrapolé à 100 %, identique au panneau milestone du
template) : **rouge** = épuisé avant le renouvellement (avec `⚠ épuisé ~HH:MM`), **orange** = épuisé peu après (moins de 1 h après pour la session, 5 h pour la semaine),
**vert** = au-delà. Sans couleur si la projection n'est pas fiable (conso nulle, fenêtre entamée depuis moins de
10 min ou 5 % de sa durée) ou si les données sont périmées. Coque tmux, fenêtre native et `--web`.

---

## Projets en conteneur

Quatre fichiers :

| Fichier | Contenu |
|---|---|
| `<projet>/.claude-launcher/env-template.json` (versionné, écrit par le template) | l'environnement de la stack, réécrit par `/init-project` (v5.5.0) |
| `<projet>/.claude-launcher/env.json` (versionné) | ce dont le projet a besoin en plus : `image` (le socle), `packages`, `setup`, `mounts`… — fusionné après le template, son `image` l'emporte |
| `~/.config/claude-launcher-ng2/backends.json` (machine) | où l'on peut l'exécuter, et les **défauts** présélectionnés (`defaults: { backend, image }`, `images:`) |
| `projects.json`, à côté de `backends.json` (dossier de config, partagé en mode portable) | l'affectation de chaque projet (hôte ou backend), choisie à la création, à la 1re ouverture ou par F2, commune à tous les hubs depuis la v5.4.3 (l'ancien `~/.local/state/claude-launcher-ng2/projects.json` est repris une fois) |

```json
{
  "backends": {
    "podman": { "type": "podman" },
    "srv1-docker": { "type": "docker", "host": "tcp://srv1:2375", "shared": ["/share/MFS/ROOT"] },
    "srv1": { "type": "ssh", "host": "srv1", "engine": "podman", "shared": ["/share/MFS/ROOT"] },
    "lab": { "type": "k8s", "context": "k8s", "namespace": "claude-ng2",
             "volumes": { "/share/MFS/ROOT": "claude-shared" } }
  },
  "defaults": { "backend": "podman", "image": "docker.io/library/debian:12" }
}
```

**Configuration en JSON (v8.2.0)** : les fichiers de configuration (backends, `env` du launcher, `env` commun d'un
utilisateur, `env` et `env-template` des projets) s'écrivent en **JSON**, et le launcher lit le JSON en premier. Un YAML
existant est **converti à la première lecture** : le fichier d'origine est déplacé en `<nom>.yaml.back_<AAAAMMJJ>` et
n'est jamais détruit. Un YAML qui réapparaît à côté d'un JSON est ignoré. Le retour arrière (un launcher 8.1.x ne lit
plus une racine convertie) est décrit dans [`docs/migration-v8.md`](docs/migration-v8.md#configuration-en-json-820).

- **Socles vérifiés** : Debian 12, Ubuntu 24.04, Rocky 9 (pour RHEL), Alpine 3.20. Il faut tmux ≥ 3.2
  dans les dépôts de l'image (pas UBI sans abonnement, ni RHEL 8).
- **À distance** (docker ou podman en direct, ssh, k8s) : `~/.claude` et les projets doivent être sur
  un **stockage partagé monté aux mêmes chemins** des deux côtés (NFS, MooseFS…) ; le launcher lit
  lui-même conversations, teams et projets.
- **Un backend inutilisable** est signalé `⚠`, et `claude-launcher-ng2 backends` dit quoi corriger
  (client absent, démon non exposé, ssh, podman absent, partage non monté, namespace, PVC…) ;
  elle liste aussi les outils externes (`ssh`, `git`, `docker`/`podman`, `kubectl`, `gh`) qu'exigent
  les backends déclarés.
- **Windows** : backends distants seulement ; le partage vu du poste est relié aux chemins Linux
  par `hubs.<machine>.paths` (voir [Installation — Windows](#windows)).
- **Réglages d'un projet fermé** (v7.2.0) : le launcher ne démarre plus aucun conteneur de projet pour lire ou
  enregistrer un réglage. Tout passe par le **compagnon de fichiers** de votre backend (voir ci-dessous) : lecture et
  écriture de `.claude-launcher/env.json`, couleur, mise en page, « masquer inactif ». Un projet ouvert est lu et écrit
  de la même façon. L'écriture de `env.json` vérifie le contenu lu à l'ouverture : si le fichier a changé entre-temps,
  rien n'est écrit et le launcher demande de recharger. Si `env.json` ne peut pas être lu (compagnon indisponible),
  il n'est pas dit « absent » : les réglages sont verrouillés et l'enregistrement refusé. `gh` est un outil requis du
  démarrage, pas un paquet.
- **Compagnon de fichiers** (v7.2.0) : un conteneur permanent, sans session, **un par utilisateur × backend** (pour un
  pool, un seul sur une des machines du pool). Il monte le dossier `PROJETS/` du stockage du backend, jamais `.claude`.
  Un nouveau projet apparaît dans ce dossier sans nouveau montage. Il se nomme `cl-<h8>--files-<backend>` (lisible : utilisateur
  et backend), a une limite de 512 Mi de mémoire sur Kubernetes, et installe au démarrage les outils
  standard des projets (`tmux git curl sudo gh`, même liste que les conteneurs de projet).
  - **Relance automatique** (v8.2.0) : toute modification d'un backend (ajout, suppression, pause, identifiants, placement,
    emplacement) relance le compagnon de cette identité environ 2 s plus tard, sans clic. Il est créé **dès l'ajout** du
    backend. Si son emplacement change, l'ancien compagnon est supprimé. Chaque recréation est journalisée
    (`backend.companion.recreate`, avec sa cause). Détail : [`contracts/user-backends.md`](contracts/user-backends.md) §4 bis.
  - États affichés dans la fiche du backend : `running` (prêt), `starting` (en cours de création ou de démarrage, avec sa
    phase), `error` avec une cause nommée (`tools`, `image`, `storage`, `shared`, `unreachable`, `newer`, `crashloop`),
    `paused`, `absent`. `crashloop` : le compagnon est tué en boucle (par exemple OOMKilled répété) ; le bouton
    « ↻ Recréer » est la seule action, sauf changement de la configuration du backend (relance automatique, v8.2.0).
  - **Création d'un projet** : le compagnon doit être prêt avant toute création ; le launcher l'attend jusqu'à **2 min**
    (annulable, progression « compagnon de fichiers »). Passé ce délai, ou sur un état terminal, la création est refusée
    par un message nommé : rien n'est créé, ni dossier ni objet.
  - Si le compagnon est indisponible, lectures, réglages, création et suppression sont refusés avec la cause et un lien
    vers la fiche du backend. Ouvrir, Fermer, F5 et les sessions n'en dépendent pas.
  - Si git manque dans le compagnon (installation des outils en échec), les réglages restent possibles, mais la
    **suppression du projet est refusée** avant toute action.
  - **Repli sur docker < 26 ou podman < 5** (moteur sans sous-chemin de volume) : le compagnon monte le volume entier,
    donc `.claude` (connexion claude, historique) est visible. Une ligne « ℹ `.claude` visible » s'affiche dans la fiche
    du backend ; mettre le moteur à jour supprime ce repli à la recréation suivante.
- **Launcher arrêté** : la session du conteneur (claude et ses teammates) continue ; au relancement,
  NG2 la retrouve et rattache sa fenêtre.
- **Plusieurs launchers sur un même projet** : un seul le pilote ; les autres peuvent le rejoindre en
  lecture seule ou en prendre la main (l'ancien propriétaire passe alors en lecture seule, et reprend
  la main par Entrée sur le projet).

### Pools : volume partagé (v7.2.0)

Un pool de machines (docker ou podman) peut placer un projet sur **n'importe laquelle** de ses machines. Le dossier
du projet doit donc être visible de toutes : **le volume du backend doit être partagé** (NFS, MooseFS…).

- **Vérification** : le launcher écrit un petit fichier repère et vérifie qu'il est vu depuis chaque machine ; rien
  d'autre n'est écrit hors de `PROJETS/<catégorie>/<projet>/`. Une machine injoignable est signalée injoignable, jamais
  « non partagée ».
- **Refus** : un pool dont le volume n'est pas partagé est refusé à l'enregistrement, sans rien écrire. Un pool déjà
  enregistré dans ce cas passe **`refused`** dès le premier constat : ses projets restent intacts, seul « Fermer » reste
  possible. La levée est automatique au premier test qui voit le repère partout.
- **Limites** : 10 machines par pool, 5 pools par utilisateur.
- **Migration** : un pool à volume local est refusé à la mise à jour (voir [Passage à la v7.2.0](#passage-à-la-v720)).

### Suppression d'un projet (v7.2.0)

Supprimer un projet d'utilisateur est fait par le **compagnon de fichiers**, projet fermé ou ouvert, sans démarrer le
conteneur du projet. L'ordre est : vérification (compagnon prêt, git présent, « tout est poussé », garde du dossier) →
**objet** du projet (conteneur ou StatefulSet, jamais le volume) → **dossier entier** supprimé par le compagnon (si le
dossier est demandé à la suppression) → entrées du launcher. La trace de la suppression est retirée en dernier.

- **Refus avant toute suppression** si le compagnon est indisponible ou si git est absent dans le compagnon.
- **Causes nommées** : un contenu non supprimé (permission refusée ou fichier verrouillé) et un dossier parent refusé
  (permission ou dossier non vide) sont signalés avec leur cause ; jamais « exit status N » seul.
- **Échec en cours de route** : si le dossier reste (interruption, délai), l'objet est déjà retiré, la **trace est
  gardée** et le projet reste listé avec l'erreur nommée. « Supprimer » peut être relancé : les étapes faites sont
  sautées.
- **Reprise sûre** : la reprise ne supprime le dossier que s'il est celui du projet supprimé (identité du dossier
  enregistrée dans la trace). Sinon elle est refusée et rien n'est supprimé.
- **« Purger la trace »** n'efface que la trace ; le dossier est alors conservé.
- **Hub Windows** : un hub Windows ne peut pas supprimer un projet de conteneur ; la suppression est refusée.
- **Annulation d'une création** (côté utilisateur) : `createCancel` arrête le clonage ou l'attente de démarrage et
  défait la création (objet, dossier créé par cet appel, entrée). Il n'est pas aligné sur l'annulation de l'admin, qui
  n'est possible que jusqu'au démarrage : côté utilisateur, le client peut afficher « annulée — projet défait » alors
  que le conteneur démarrait déjà (l'annulation défait le projet dans tous les cas, commit 597319b).

### Masquage des secrets dans les messages (v7.2.0)

Les mots de passe, jetons et secrets qui apparaissent dans les commandes affichées (clés `key`, `token`, `secret`,
`password`, `pass`, `pat`, `cred`, options `-u`/`-p` et options longues comme `--password` ou `--token`, `echo <secret> |`)
sont masqués par défaut. Les caractères invisibles (U+200B–U+200D, U+2028/2029, U+FEFF…) sont retirés des messages.

**Limites connues** (à retenir pour les secrets) :
- Les mots de passe passés en **argument positionnel** d'une commande de setup (ex. `htpasswd -b fichier user motdepasse`,
  `mysqladmin password X`) ne sont pas masqués dans l'affichage du démarrage.
- Un secret sans nom de clé reconnaissable (ex. `htpasswd -b f u S`, ni jeton connu ni 40 caractères et plus) ou écrit
  avec des homoglyphes (cyrillique, grec dans un nom de clé) n'est pas détecté.
- Un heredoc multi-lignes et `echo <secret> > fichier` ne sont pas détectés.
- La sortie est **monoligne** : la ligne suivant un retour à la ligne n'est jamais affichée.
- Une valeur entre guillemets qui n'est pas un simple nom est masquée en entier (`mkdir -p "/a b"` s'affiche `mkdir -p "…"`) ;
  un guillemet non fermé masque jusqu'à la fin de ligne.

**Fournissez donc les secrets par variable d'environnement ou par fichier de secret, jamais en argument de commande.**

### Paquets, `setup` et délais d'un conteneur (v7.1.1)

Dans `env.json` du projet (ou dans le commun / le template, fusionnés dans cet ordre : commun → template → projet) :

```json
{
  "packages": ["gh", "apt:jq", "apk:github-cli"],
  "setup": ["npm install -g @anthropic-ai/claude-code"],
  "timeouts": { "packages": 600, "setup": 1200 }
}
```

- **Déjà installés, inutile de les déclarer** : `tmux`, `git`, `curl`, `gh` et `sudo` sont toujours présents dans
  le conteneur d'utilisateur. `gh` n'est pas un « paquet » parce qu'il sert à la connexion git de chaque session
  (`gh auth setup-git`) : il doit exister avant l'approbation de l'environnement du projet, et un paquet pourrait
  être retiré d'une configuration et casser git. Il est installé dans la même passe que les outils de base (une seule transaction), pas par `packages`; absent des dépôts de l'image, il fait refuser le démarrage (« gh introuvable dans les dépôts de l'image »).
- **Paquets** : sans préfixe, le gestionnaire de l'image est utilisé (`apt`, `apk`, `dnf`, `zypper`). Un préfixe
  d'un autre gestionnaire que celui de l'image rend l'entrée **ignorée** (une même configuration sert à plusieurs
  images). `packages_by_manager` est **obsolète** : il est converti en entrées préfixées (avertissement affiché) ;
  enregistrer depuis l'interface écrit la forme unique.
- **Nom exact** : un paquet doit exister tel quel dans les dépôts de l'image ; les fichiers locaux (`.deb`, `.rpm`,
  `.apk`) sont refusés.
- **`setup` avant « prêt »** : le projet n'est prêt qu'une fois les paquets et le `setup` terminés.
- **Ordre au démarrage** (v7.1.1, `cl.boot` 6) : paquets et `setup` **communs** (commun → template), puis paquets et
  `setup` du **projet**. La progression affiche deux groupes, « Commun » et « Projet », chacun avec ses coches `✓` / `✗`.
- **Délais** : `timeouts` se règle à chaque niveau, clé par clé (projet, puis template, puis commun, puis défaut).
  Défauts : `packages` 300 s, `setup_command` 300 s par commande, `setup` 900 s.
- **Changement d'environnement** : à l'ouverture, un environnement modifié est transmis au conteneur. Si le
  conteneur tourne, le launcher propose un redémarrage `[o/N]` (défaut : non).
- **Résidus connus** : sur docker, un échec de contrôle de session peut encore être pris pour une session absente
  (question de redémarrage posée seulement si la session est certainement absente, sinon défaut non) ; sur
  Kubernetes, un ancien pod qui répond « prêt » pendant son remplacement peut faire afficher « doit être mis à
  niveau » à tort. Ces deux cas sont à vérifier sur cluster et démon réels.

Détails : [`ng2/docs/configuration.md` — Projets en conteneur](ng2/docs/configuration.md#projets-en-conteneur-v5).

---

Installation dans Kubernetes par Helm (accès interne, valeurs et vérifications) : voir le guide
[Installer le launcher dans Kubernetes par Helm (accès interne)](ng2/docs/kubernetes.md#installer-le-launcher-dans-kubernetes-par-helm-accès-interne).

## Écran fractionné des projets (v8.2.0)

Plusieurs projets peuvent s'afficher **côte à côte** dans un même écran, sans quitter leur onglet :

- **Ctrl+clic** (⌘+clic sous macOS) sur un onglet de projet : il entre dans le groupe, ou en sort s'il en fait partie.
- **Disposition** : 2 projets côte à côte ; 3 = 2 + 1 ; 4 = 2 × 2. **4 projets au plus** par groupe. Les Teamleaders
  ne peuvent pas entrer dans un groupe.
- Le groupe est encadré, avec un bouton **« ⧉ Séparer »** : chaque projet redevient un onglet simple.
- Chaque vue fait au moins **420 px de large et 8 lignes** de terminal : une disposition qui ne les respecte pas n'est pas proposée.
- **Clavier** : `Ctrl+Tab` change d'onglet comme d'habitude. L'aide (`F1`) rappelle le fonctionnement de l'écran fractionné.
- Les séparateurs glissés ne sont pas conservés d'une session à l'autre.

## Mise en page des teams

Dans l'onglet d'un projet (sur l'hôte ou dans son conteneur), NG2 range les panes à chaque arrivée ou
départ d'un teammate et à chaque changement d'activité (d'après `~/.claude/teams/*/config.json`) :

- **en haut** : le teamleader, et les agents de type `cdp` ;
- **dessous** : les teammates, les **actifs d'abord** (le dernier à s'être mis au travail en tête),
  puis les inactifs par nom ; sur une ligne jusqu'à 5 teammates, sur deux au-delà ;
- teammates actifs **éclaircis**, inactifs **assombris**, et le titre de l'onglet s'allume tant qu'un
  agent travaille.

Pour forcer une remise en ordre : `Ctrl+B R` dans l'onglet du projet, ou
`claude-launcher-ng2 relayout <window_id>`.

### Teamleader en attente

Un teamleader qui pose une question ou demande une permission fait passer son projet en « ❓ en attente » : badge orange
dans l'arbre, l'onglet et la vignette `⌗ Teamleaders`. La fenêtre native et `--web` envoient aussi une notification
(désactivable par `ATTENTION_NOTIFY`) ; le clic ouvre le projet. Détails : [`ng2/docs/interface.md`](ng2/docs/interface.md).

---

## Passage à la v7

La v7.0.0 active l'authentification du mode serveur (cluster). **Poste et hub Linux : rien ne change.**

1. **Cluster** : créez l'application GitHub et son Secret **avant** `helm upgrade`, et renseignez `auth.admins` (logins
   copiés avec leur casse exacte) ; sans cela le pod ne démarre pas. Pour garder le comportement de v6.9.0, posez
   `auth.enabled: false`.
2. **Pods projets** : les pods en marche à l'ancien modèle sont conservés et signalés sur la carte ; fermez puis rouvrez le
   projet pour les restreindre. Ils ne voient plus le coffre ni `backends.json`.
3. **Commandes** : `web.access` ne se règle plus à la main avec `auth.enabled: true`.

Détails : [`ng2/docs/kubernetes.md`](ng2/docs/kubernetes.md) §4b et §8b.

## Passage à la v7.1.0 (mode serveur multi-utilisateur)

**Poste et hub Linux : rien ne change.** Sur le cluster, les points à faire, dans l'ordre :

1. **Projets** : fermez puis rouvrez chaque projet en marche (ou `tmux kill-server`) ; sur docker et podman, recréez le conteneur.
2. **Secrets** : faites tourner le PAT GitHub, les variables d'environnement et le jeton d'appariement du navigateur ; régénérez
   le jeton `claude setup-token` (l'ancien est révoqué).
3. **Adresse des fichiers** : `/files/<projet>/<chemin relatif>`, où `<projet>` est le nom du projet dans le launcher (forme `<catégorie>-<projet>`). Les anciennes adresses (chemin interne complet) étaient redirigées (`301`) jusqu'à la 7.1.x ; ce repli est retiré en v7.2.0 : elles répondent `404`, sans redirection.
4. **tmpfs** : le conteneur doit avoir un tmpfs (`/dev/shm` ou `$XDG_RUNTIME_DIR`), sans lequel les variables de session ne sont pas posées.

Détails : [`ng2/docs/saas.md`](ng2/docs/saas.md) (modèle) et [`ng2/docs/backends-utilisateur.md`](ng2/docs/backends-utilisateur.md).

## Évolutions v8.3.0

- **Backends k8s propres exigent `namespace` et `pvc` (#445, changement de comportement)** : pour toute identité, admin
  compris, un backend `k8s` défini dans `backends.json` doit porter `namespace` **et** `pvc` (`volumes` ne suffit pas).
  Un fichier qui ne respecte pas cette règle est refusé **en entier** : ses backends propres ne sont pas chargés, la
  plateforme reste disponible, et le message nomme le backend et le champ. `backends.json` illisible ou JSON invalide
  refuse le démarrage ; absent, il n'ajoute aucun réglage. Détail : [`ng2/docs/backends-utilisateur.md`](ng2/docs/backends-utilisateur.md).
- **⟳ Rafraîchir relit tout le projet (#448)** : conteneur ou pod, git, milestones, dernière conversation, connexion
  claude, réglages d'affichage et état du backend. Chaque étape est `ok` (relue) ou `err` avec sa cause et l'heure de la
  dernière lecture ; une valeur en cache n'est jamais affichée comme relue. Entre deux ⟳ du même projet, 30 s minimum :
  le bouton affiche le décompte. La consommation du compte n'est plus une étape du ⟳.
- **Carte Milestone en arbre (#446, maquette M1)** : milestones, lots, sous-lots et issues par état, dépliables. « SANS PHASE »
  devient « SANS ÉTAT » ; « FERMÉE » est conservé.
- **Source partagée des milestones (#446)** : un relevé par dépôt pour la carte, la coque tmux et le badge
  (`claude-launcher-cache/milestones/<owner>__<repo>.json` sur le poste ; mémoire par compte en mode serveur).
  `milestones-v2.json` est lu en repli pendant une version, puis effacé.
- **uid d'exécution (#444)** : changer l'uid d'un backend ne recrée plus le compagnon des projets. Un compagnon recréé
  plus de 3 fois en automatique passe en erreur « boucle » (il reste utilisable) jusqu'à une action manuelle.

**Avant la mise en PROD (Kubernetes)** : un backend `k8s` propre sans `namespace` ou sans `pvc` est refusé en bloc en 8.3.0.
Corrigez-le (« Mes paramètres › Backends ») ou supprimez-le avant la mise à jour ; sinon ses projets perdent ce backend.

## Évolutions v8.2.4

La 8.2.4 inclut le contenu prévu pour la 8.2.3, non publiée (#429, #430, #432, #433) ; ces points sont listés ici.

- **Droits des conteneurs (#436)** : l'administrateur ajoute des capacités au conteneur d'un projet, par défaut ou par compte
  (page Comptes, « Droits des conteneurs »). Préréglage « Construction d'images (buildah) » pour `sudo buildah`. `privileged`
  n'est jamais posé. Sur Kubernetes, ce préréglage exige un namespace en Pod Security Admission `privileged` (`SYS_ADMIN`) ;
  en `baseline`, le démarrage est refusé avec un message qui le nomme. Détail : [`ng2/docs/configuration.md`](ng2/docs/configuration.md)
  et [`ng2/docs/kubernetes.md`](ng2/docs/kubernetes.md).
- **Étapes `setup` et `on_start` à blocs (#437)** : une étape = un shell (`bash -e`, repli `sh -e`) dans le dossier du projet ;
  les variables ne passent plus d'une étape à la suivante. Une étape peut être un objet `{name, run}`. Les projets dont les
  étapes sont toutes des chaînes ne rejouent pas leur `setup`.
- **Ressources et uid hérités de Mes paramètres (#438)** : la boîte « Ressources et utilisateur des conteneurs » (Mes paramètres ›
  Défauts) règle CPU, mémoire, PIDs, `/dev/shm`, GPU et uid:gid pour tous vos backends. Un projet hérite champ par champ ; l'uid
  ne se règle jamais par projet. Un projet en marche affiche « ⟳ à redémarrer » tant qu'il garde d'anciennes valeurs.
  Détail : [`ng2/docs/configuration.md`](ng2/docs/configuration.md#ressources-et-utilisateur-hérités-de-mes-paramètres-v824-438).
- **uid des conteneurs par identité (#438, [ADR 0004](docs/adr/0004-uid-par-identite.md))** : `users.runAs` du chart est le
  défaut de toutes les identités (2000:2000). Un changement d'uid est migré **au démarrage de chaque projet** (`chown -R --from`,
  seulement les fichiers de l'ancien uid). Durée : quelques secondes à plusieurs minutes selon le nombre de fichiers ; au-delà de
  15 minutes, le démarrage s'interrompt et reprend au suivant. L'uid de `local-admin` (hub) reste celui du chart.
- **Compteur par catégorie (#435)** : chaque catégorie de la carte des projets affiche `(ouverts/total)` en grisé, par exemple
  « Perso (2/5) ». Le total inclut les sous-catégories et les projets arrêtés ; replier ou filtrer ne le modifie pas.
- **Projet sans jeton claude (#429)** : case « Ne pas transmettre de jeton claude » par projet (boîte « Connexion claude », onglet
  Exécution). Relancez `claude` puis `/login` dans le projet. Les identifiants `/login` restent partagés par l'identité.
- **Jeton GitHub par projet (#430)** : prioritaire sur celui de l'identité, pour ce projet seulement (sans effet sur un projet de
  l'hôte). Droits requis décrits dans la boîte : [`ng2/docs/configuration.md`](ng2/docs/configuration.md).
- **Pastilles des teammates (#433)** : ○ déclaré, ● spawné, ● vert actif. Le launcher impose `teammateMode` à `tmux` dans les
  réglages claude de chaque identité ; l'effet se voit à la prochaine création de team (pas pour les teammates in-process).
- **Carte de consommation (#432)** : la ligne « Données de … » reste fixe au-dessus des barres.

**Exploitation (Kubernetes)** : recommandez un `ResourceQuota` et un `LimitRange` sur le namespace des backends d'utilisateur ;
ce sont les seuls plafonds (le launcher n'en pose pas). Évitez les uid `0` et système (`< 1000`), et `2000` si l'identité partage
le stockage du hub. Détail : [`ng2/docs/kubernetes.md`](ng2/docs/kubernetes.md).

## Évolutions v8.2.1

- **Carte Team et Projet « géré par template »** : même affichage projet ouvert ou fermé (version du template, à jour
  ou en retard).
- **Backends injoignables** : le bandeau ne signale que les backends déclarés dans votre identité. Un administrateur voit
  aussi les backends de la plateforme, marqués « (backend de la plateforme) ».
- **Jeton GitHub de connexion** : il n'est déclaré expiré que sur preuve (refus de GitHub, 401). Sinon le libellé indique
  « non transmis par la plateforme ».
- **Changement d'image d'un projet** : une confirmation est demandée si la session est ouverte. En cas d'échec, l'ancienne
  image est rétablie automatiquement.

- **Environnements** : QUALIF en 8.2.1.x ; claude-prod en 8.2.2 (rév. 9, 2026-12-19, `auth.passAccessToken=true`, 0 s de coupure) ;
  l'ancienne PROD (7.2) n'est pas touchée.

**Première installation sans `backends.json`** : seul le backend `host` est disponible. Les docker et podman présents dans
le PATH ne sont plus détectés automatiquement : déclarez le backend conteneur (docker, podman ou k8s) dans `backends.json`.

## Passage à la v8.2.0

Séquence complète et retour arrière : [`docs/migration-v8.md`](docs/migration-v8.md#configuration-en-json-820).

- **Configuration en JSON** : au premier démarrage, les YAML sont convertis en JSON et déplacés en `<nom>.yaml.back_<date>`.
  Le JSON fait foi ; un YAML réapparu est ignoré sans message. Un template encore en YAML voit ses mises à jour ignorées :
  l'adapter (release « JSON » du template).
- **Retour arrière** (BREAKING) : un launcher 8.1.x ne lit plus une racine convertie. Recopier les `.back_<date>`, retirer
  les `.json`, et ne jamais faire tourner 8.1.x et 8.2.0 sur la même racine.
- **Env d'un projet inutilisé** : les copies de l'ancien YAML (`env-legacy/`) sont purgées après 180 jours. Un projet
  inutilisé pendant plus de 180 jours puis rouvert rejoue son setup une fois.

## Passage à la v8.1.0

Séquence complète, ruptures et sauvegarde de la clé du coffre : [`docs/migration-v8.md`](docs/migration-v8.md).

- Relevé à blanc : `migrate --check` avant la bascule.
- Sauvegarder la clé `<release>-vault-key` hors cluster après le premier déploiement (ne jamais l'afficher).
- Retour arrière vers 8.0.0 : `migrate vault --decrypt` d'abord (les jetons chiffrés sont illisibles en 8.0.0).

## Passage à la v8

La v8 n'a qu'une pile de gestion de projet pour tous ; l'admin est une identité comme les autres. Chemins, noms
d'objets Kubernetes et uid (2000) changent : **relever d'abord avec `migrate --check`**, puis suivre le guide complet
[`docs/migration-v8.md`](docs/migration-v8.md).

1. **Relevé à blanc** : `migrate --check` (lecture seule) ; traiter les actions signalées avant la bascule.
2. **Ancien espace admin** : ses projets passent sous `local-admin` ; `_admin` n'existe plus (`/files/_admin/…` → `404`).
3. **Kubernetes** : `users.enabled` / `CL_USERS_ENABLED` supprimés ; `platformBackend` (`pvc:`) remplace `CL_K8S_VOLUMES` ;
   `networkPolicy.projects` exige un CNI qui applique les `NetworkPolicy` ; `allowSameIdentity` **reporté** (non implémenté).
4. **Trust** : approbations scellées par projet ; celles de l'ancien espace admin sont perdues.

Détails : [`CHANGELOG.md`](CHANGELOG.md) (section 8.0.0), `contracts/v8-regle-unique.md`.

## Passage à la v7.2.0

1. **Pools à volume local : refusés** ([BREAKING]) : un pool docker/podman dont le volume n'est pas partagé entre ses
   machines passe `refused` à la mise à jour, ses projets restent intacts (seul « Fermer » est permis). Avant la mise
   en PROD, inventorier ces pools et leur donner un volume partagé (NFS, MooseFS…).
2. **Compagnon de fichiers** : créé automatiquement pour chaque utilisateur × backend qui a des projets. La première
   création d'un projet attend qu'il soit prêt (2 min au plus).
3. **Mode « fichiers » retiré** : les projets restés dans ce mode sont arrêtés au premier démarrage de la 7.2.x (rien
   n'est supprimé ni vidé ; un projet ouvert n'est pas touché). Le nettoyage est rejoué à chaque démarrage tant que
   la 7.2.x est installée.
4. **Suppression sur Kubernetes** : le dossier du projet est supprimé **entièrement** par le compagnon (la 7.1.1 le
   vidait et conservait le dossier vide).
5. **Suppressions interrompues avant la 7.2.0** : leur trace n'a pas d'identité de dossier ; le launcher ne supprime
   pas le dossier restant. Il faut le retirer à la main, puis « Purger la trace ».

Détails : [`CHANGELOG.md`](CHANGELOG.md) (section 7.2.0), [`docs/adr/0002-conteneur-compagnon.md`](docs/adr/0002-conteneur-compagnon.md)
et `contracts/user-backends.md` §4 bis.

## Passage à la v7.1.1 (depuis la v7.0.0)

La 7.1.0 n'a pas été déployée en PROD : ce passage part de la v7.0.0. Il reprend les points de
[Passage à la v7.1.0](#passage-à-la-v710-mode-serveur-multi-utilisateur) (projets en marche à fermer et rouvrir, secrets
à faire tourner) et ajoute :

1. **Bootstrap** : `cl.boot` passe à `6`. Ordre du démarrage : paquets et `setup` **communs**, puis paquets et `setup`
   du **projet** (changement d'ordre, mise à niveau sans question à la prochaine ouverture).
2. **`gh`** : requis au démarrage des conteneurs d'utilisateur, installé dans la même passe que `tmux`, `git`, `curl`, `sudo`.
3. **`sudo` sans mot de passe** : le conteneur d'utilisateur reçoit `sudo NOPASSWD` (`/etc/sudoers.d/cl-user`). Risque
   accepté explicitement.
4. **Kubernetes** : la Role du launcher et celle des backends d'utilisateur reçoivent `pods/log` (lecture seule) ; à
   appliquer par le `helm upgrade`.
5. **Backend** : un projet existant ne change pas de backend. Pour en changer, créer un nouveau projet puis supprimer
   l'ancien (pas de transfert de dossier entre backends).
6. **Suppression sur Kubernetes** : le dossier du projet (point de montage du volume) est **vidé**, pas retiré ; le dossier
   vide est conservé.

Détails : [`CHANGELOG.md`](CHANGELOG.md) (section 7.1.1) et `contracts/user-backends.md`.

## Passage à la v6

La v6.0.0 ajoute le launcher Windows. **Sous Linux, rien ne change** : même coque, mêmes sessions
tmux (`claude-ui-ng2`, `claude-hub-ng2`), même configuration.

1. **Hub Linux** : un NG2 v5 se met à jour seul en v6, comme pour une version mineure (au lancement,
   ou par l'annonce verte) ; les projets ouverts sont conservés. Rien à modifier dans `config.conf`
   ni dans `backends.json`.
2. **Poste Windows** : installer l'exe (voir [Installation — Windows](#windows)) et ajouter le bloc
   `hubs.<machine>` au `backends.json`. Un hub v5 qui lirait ce fichier ignore ces clés.
3. **Template** : launcher et template partagent leur version majeure. Un template v6 ne sera
   proposé qu'à un launcher v6 : mettre à jour le launcher avant d'adopter un template v6.
4. **Revenir à la v5** (Linux) : installer la v5.10.0 et la lancer avec `--no-update` (ou
   `CL_NO_UPDATE=1`), sinon elle se remet à jour en v6 :

   ```bash
   curl -fsSL "https://github.com/CCoupel/Claude-Launcher/releases/download/v5.10.0/claude-launcher-ng2-$os-$arch" \
     -o ~/.local/bin/claude-launcher-ng2 && chmod +x ~/.local/bin/claude-launcher-ng2
   claude-launcher-ng2 --no-update
   ```

---

## Passage à la v5

1. **Fermer tous les projets** du launcher v4 (`Esc`, `t` puis `o`). v4 ne connaît pas les conteneurs :
   son nettoyage des teams et sa reprise pourraient prendre une session de conteneur pour morte.
2. Installer NG2 (ci-dessus) : il s'installe **à côté** de v4 (`claude-launcher-ng2`, ses propres
   sessions tmux, sa config et son cache), sans la modifier. La config v4 est copiée au premier
   lancement.
3. Lancer `claude-launcher-ng2`. Chaque projet demande une fois, à sa première ouverture, où il tourne
   (`0 hôte` pour garder le comportement de la v4).
4. Pour les conteneurs : les sessions en conteneur utilisent `CLAUDE_CONFIG_DIR=~/.claude`, donc
   `~/.claude/.claude.json`, **copié** une fois depuis `~/.claude.json` (jamais déplacé : les sessions
   de l'hôte gardent le leur). Pour un backend distant, `~/.claude` et les projets doivent passer sur
   le stockage partagé : suivre le guide pas à pas
   [**Passer ses projets et `~/.claude` sur un stockage partagé**](ng2/MIGRATION.md) (il ne suffit pas
   de copier les projets : conversations, mémoire, réglages par projet et historique sont indexés par
   leur chemin).

Le launcher v4 encore installé continue de chercher ses mises à jour : il affichera « mise à jour
incomplète » (il ne trouve pas de binaire v4 dans les releases v5) — sans conséquence ; le supprimer
(`rm ~/.local/bin/claude-launcher-ng`) une fois la v5 adoptée.

### Revenir à la v4

Avec tous les projets fermés :

```bash
curl -fsSL "https://github.com/CCoupel/Claude-Launcher/releases/download/v4.9.0/claude-launcher-ng-$os-$arch" \
  -o ~/.local/bin/claude-launcher-ng && chmod +x ~/.local/bin/claude-launcher-ng
```

---

## Migration depuis claude_project_template

Le launcher vivait auparavant dans `claude_project_template`. Un `~/claude-launcher.sh` installé
depuis là-bas cherche encore ses mises à jour dans ce repo-là : installer NG2 (étape 1 de
l'installation) et le lancer par `claude-launcher-ng2` ; l'ancien script peut être supprimé.

---

## Utiliser un autre template

Le launcher fetche `init-project.md` depuis `claude_project_template` par défaut. Pour pointer
vers un template différent, modifier la constante `TemplateRepo` de `ng2/core/update.go` et recompiler —
ce n'est pas exposé dans la config à ce jour.

---

## Relation avec claude_project_template

Ce repo ne contenait, jusqu'à récemment, que le launcher au sein de
[`claude_project_template`](https://github.com/CCoupel/claude_project_template) — il en a été
extrait pour permettre un cycle de release indépendant (le launcher est un outil tmux générique,
le template est du contenu Markdown pur : agents, commandes, contextes). L'historique complet des
commits touchant `claude-launcher.sh` a été préservé lors de la migration (le menu bash complet
reste consultable dans l'historique git, jusqu'à la v3.0.17 ; NG v4 dans `ng/`).

`claude_project_template` reste la seule source pour `TEMPLATE_claude/` et `/init-project`.

Le launcher est lui-même développé avec ce template (`/init-project`, v5.9.1) : agents et commandes
dans `.claude/`, milestones et labels de phase sur GitHub, environnements QUALIF (binaires de test
à côté de celui du hub) et PROD (tag, release, remplacement du binaire du hub).

---

## Développement

Une seule CI, `scripts/ci.sh`, identique en local et sur GitHub Actions : `go vet`, `go test`,
audit `govulncheck` et compilation de l'exe Windows sous Linux ; sous Windows (Git Bash), les couches communes, système et
l'interface native, puis l'exe lancé en `version`. Elle est appelée par `ng2-tests.yml` (push et PR
vers `main`), `ci-branch.yml` (pré-validation des branches `milestone/*`, sans publier) et
`release.yml` (avant de construire les binaires d'un tag).

La CI tient en moins de 60 s hors étape image (environ 56 s mesurées sur trois passes). Le détail par étape et la
procédure de mesure sont dans `ng2/docs/tests.md`.

Sous Linux, `scripts/ci.sh` contrôle aussi le chart Helm (`helm` requis) et construit l'image du launcher
(`deploy/image/build.sh ci`, buildah requis, root ou `sudo` sans mot de passe pour la couche d'outils). Sur un poste de
développement, l'image à chaud prend environ 15 s, et la CI complète environ 53 s. `CL_CI_IMAGE=0` saute l'étape image :
c'est le réglage de la barrière de `release.yml`, où l'image est construite et publiée par `release-ng2-cluster`.

## Licence

Copyright (C) 2026 ccoupel

Distribué sous licence GPL-3.0-or-later — voir [LICENSE](LICENSE).
