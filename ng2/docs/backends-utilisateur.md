# Backends de l'utilisateur

> Guides liés : [Modèle multi-utilisateur (référence)](saas.md) · [Déploiement dans Kubernetes](kubernetes.md) ·
> [Coffre des secrets](secrets.md) · [Dépannage](depannage.md) · [README](../README.md).
> Contrat faisant foi : `contracts/user-backends.md` (§3, §4, §5, §10).

Un **backend** est l'endroit où tournent vos projets : un namespace Kubernetes, ou un moteur docker ou podman. Vous le
**déclarez avec vos propres accès**. La plateforme ne fournit ni stockage ni calcul : le launcher se connecte à votre backend,
crée les conteneurs de vos projets et n'écrit jamais dans votre stockage hors de ces conteneurs.

**Ce que fait le launcher**

- Il se connecte en sortie vers l'API de votre backend, avec les identifiants que vous avez collés.
- Il crée et démarre le conteneur d'un projet, le monte sur le **stockage que vous avez créé** (PVC ou volume).
- Il lit l'état des conteneurs (découverte, arrêté, en marche) et vous l'affiche.

**Ce qu'il ne fait pas**

- Il ne crée, ne nomme et ne supprime **aucun** PVC ni volume.
- Il n'installe rien chez vous et ne démarre jamais un projet pour lire ses données.
- Il n'accepte pas `ssh` en mode serveur.

---

## 1. Choisir un type

| Type | À choisir quand | Identifiants à fournir |
|---|---|---|
| `k8s` | vous avez un cluster Kubernetes avec un namespace dédié | un kubeconfig (jeton de ServiceAccount, ou certificat client) |
| `docker` | vous avez un hôte avec docker, joignable en réseau | `tcp://hôte:2376` avec TLS (CA, certificat, clé) |
| `podman` | vous avez un hôte avec podman | `tcp://hôte:port` derrière un proxy TLS (podman n'a pas de TLS natif) |
| `ssh` | — | **refusé** en mode serveur |

---

## 2. Kubernetes

### 2.1 Créer le stockage

Créez, dans votre namespace, un **PVC existant** en `ReadWriteMany` : plusieurs projets ouverts doivent pouvoir le monter en
même temps. Le launcher n'en crée aucun. Exemple, à adapter à votre `storageClassName` :

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: projets-alice
  namespace: claude-alice
spec:
  accessModes: ["ReadWriteMany"]
  storageClassName: <votre-classe-rwx>
  resources:
    requests:
      storage: 20Gi
```

Le projet est monté en `subPath` (`PROJETS/<catégorie>/<projet>`) et son `.claude` en `subPath` (`CLAUDE_CONFIG_DIR`). Aucun
autre dossier du PVC n'est visible par le conteneur.

### 2.2 Donner les droits minimaux

Le launcher n'a besoin que d'un **Role** dans votre namespace, lié à un **ServiceAccount** qui vous est propre. Évitez tout
`ClusterRole` : un compte trop puissant est signalé par un avertissement, et le coffre étant en clair (voir le [coffre des secrets](secrets.md)),
un compte limité au namespace limite les dégâts en cas de fuite.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: claude-launcher-user
  namespace: claude-alice
rules:
  - apiGroups: ["apps"]
    resources: ["statefulsets"]
    verbs: ["create", "get", "list", "patch", "delete"]
  - apiGroups: ["apps"]
    resources: ["statefulsets/scale"]
    verbs: ["update"]
  - apiGroups: [""]
    resources: ["pods"]
    verbs: ["get", "list", "watch", "delete"]
  - apiGroups: [""]
    resources: ["pods/exec"]
    verbs: ["create"]
  - apiGroups: [""]
    resources: ["pods/log"]
    verbs: ["get"]   # lecture seule : sans elle, le refus du démarrage reste générique (pas de cause nommée)
  - apiGroups: [""]
    resources: ["persistentvolumeclaims"]
    verbs: ["get"]
  - apiGroups: [""]
    resources: ["events"]
    verbs: ["list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: claude-launcher-user
  namespace: claude-alice
subjects:
  - kind: ServiceAccount
    name: claude-launcher
    namespace: claude-alice
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: claude-launcher-user
```

Le launcher vérifie ces droits à l'enregistrement (`SelfSubjectAccessReview`). S'il en manque, il refuse et affiche cette Role.
S'il en a **plus**, il accepte et affiche « compte plus puissant que nécessaire ».

### 2.3 Créer le kubeconfig

1. Créez le ServiceAccount `claude-launcher` dans le namespace.
2. Demandez-lui un jeton, par exemple : `kubectl create token claude-launcher -n claude-alice --duration=8760h`.
   Choisissez une durée raisonnable : un jeton expiré passe le backend en « identifiants à renouveler ».
3. Composez un kubeconfig qui contient l'URL de l'API, le certificat de l'autorité (`certificate-authority-data`) et ce jeton.

Points de vigilance :

- Un kubeconfig avec `exec:` ou `auth-provider:` est **refusé** : le launcher n'exécute pas de commande fournie par le fichier.
- `insecure-skip-tls-verify` est accepté, avec l'avertissement « certificat de l'API non vérifié ».
- Le kubeconfig est rangé dans votre coffre, en clair (voir le [coffre des secrets](secrets.md)).

### 2.4 Enregistrer le backend

Dans **Mes paramètres › Backends › + Ajouter** : nom (DNS-1123), type `k8s`, namespace, nom du PVC, puis collez le kubeconfig.
« Enregistrer » envoie une seule requête. Si un contrôle échoue, rien n'est écrit et le champ fautif s'affiche en rouge.

**v8.3.0 (#445)** : `namespace` **et** `pvc` sont obligatoires pour tout backend `k8s` propre, admin compris ; `volumes`
ne remplace pas `pvc`. Un `backends.json` existant qui ne respecte pas la règle est refusé en entier : les backends propres
sont désactivés (la plateforme reste disponible) jusqu'à correction, et le message nomme le backend et le champ.
Contrat : [`contracts/user-backends.md`](../../contracts/user-backends.md) §2.

---

## 3. Docker et podman

### 3.1 Docker en TLS

Le launcher ne se connecte à docker qu'en **`tcp://` avec TLS vérifié**. Mettez en place le TLS côté hôte en suivant la
procédure officielle : <https://docs.docker.com/engine/security/protect-access/>. En bref :

- créez une autorité (CA), un certificat serveur dont le nom correspond à l'hôte, et un certificat client ;
- lancez le démon avec `dockerd --tlsverify --tlscacert=ca.pem --tlscert=server-cert.pem --tlskey=server-key.pem -H=0.0.0.0:2376` ;
- créez le volume de vos projets : `docker volume create projets-alice`.

Dans le launcher, déclarez : `host: tcp://hôte:2376`, `volume: projets-alice`, `tls: {enabled: true, verify: true}`, puis collez
la CA, le certificat client et sa clé.

> Un accès docker distant donne l'équivalent de **root sur l'hôte**. Quiconque atteint ce port peut tout faire sur la machine.
> N'ouvrez ce port que sur un réseau de confiance, et ne désactivez jamais la vérification du certificat.

### 3.2 Podman

Podman n'a pas de TLS natif sur son API. Exposez le service (`podman system service`) derrière un **proxy TLS** et déclarez
l'adresse du proxy en `tcp://`, avec les mêmes règles de certificat qu'en §3.1. Le launcher n'accepte que `tcp://` avec TLS vérifié.

### 3.3 Volume

Le volume est **existant**, créé par vous (`docker volume create` ou `podman volume create`). Le projet est monté entier sur `/space`,
et son travail se fait dans `/space/PROJETS/<catégorie>/<projet>`.

---

## 4. Stockage, `.claude` et partage

| Backend | Paramètre | Ce que voit le conteneur |
|---|---|---|
| k8s | `pvc` | `PROJETS/<catégorie>/<projet>` et `.claude` en `subPath` |
| docker / podman | `volume` | le volume entier sur `/space` |

- **Un `.claude` par backend.** La connexion claude.ai se fait une fois pour tout le backend. Depuis v7.1.0, le jeton
  `claude setup-token` (voir le [coffre des secrets](secrets.md)) est fourni à la session et dispense du `/login`.
- **Ce que le launcher ne fait pas** : il ne déplace, ne copie et ne supprime aucun fichier du stockage.

### 4.1 Partager un backend avec l'administrateur

Vous pouvez déclarer un backend qui pointe sur **le même PVC ou le même volume** que celui de l'administrateur. Le launcher
**ne refuse pas** cette configuration : elle relève de votre responsabilité, en tant que déclarant. Il vous **avertit** à la
déclaration et lors du test du backend (« partage avec la plateforme »).

Le launcher ne change **jamais** le propriétaire d'un stockage déjà géré pour un autre uid : si vous ne déclarez pas le bon
`run_as`, le projet ne démarre pas et le message nomme l'uid:gid du propriétaire à reprendre.

> **Changement en 7.1.1 (rupture)** : un `run_as` modifié sur un stockage déjà géré est **refusé**. Le launcher ne lance
> plus de `chown -R` à votre place. Pour reprendre : remettez le `run_as` d'origine, ou changez le propriétaire vous-même
> (`chown -R <uid>:<gid> <dossier>`), puis supprimez `/space/.claude/.cl-owner` (volume `.claude` du projet).

> **Depuis la v8.2.4 (#438)** : vous réglez l'uid:gid de vos conteneurs dans **Mes paramètres › Défauts** (il s'applique à
> tous vos backends), ou par backend (`run_as`). Ordre : plateforme → Mes paramètres → backend propre. Un changement d'uid
> est migré au démarrage de chaque projet (`chown -R --from`, seulement les fichiers de l'ancien uid), avec une durée et une
> reprise décrites dans [configuration.md](configuration.md#changer-duid). Le refus d'un stockage géré pour un autre
> utilisateur (#313) reste entier pour tout signal qui ne vient pas de ce mécanisme.

Pour lire et écrire les mêmes fichiers, vos conteneurs doivent tourner avec **le même uid:gid** que ceux de
l'administrateur, soit l'uid de la plateforme (`users.runAs` du chart, `2000:2000` par défaut). Dans la déclaration du backend :

```yaml
backends:
  partage-admin:
    type: k8s
    namespace: claude-partage
    pvc: projets-partages
    run_as:
      uid: 1000
      gid: 1000
```

Risques, à connaître avant de partager :

- **Le dossier `.claude` est commun** : même configuration claude, mêmes conversations, même connexion. Un projet peut lire ce
  qu'un autre y a mis.
- **La propriété des fichiers** : un fichier créé par un uid peut être illisible ou non modifiable par l'autre. Le launcher ne
  corrige pas les droits.
- **Aucune isolation** entre les deux identités sur ce stockage. Elle viendra avec la v8, où chaque identité aura son propre
  espace.

---

## 4 bis. Créer et ouvrir un projet : le démarrage

Un projet n'est pas un simple conteneur : au premier démarrage, un **bootstrap** prépare l'environnement. Dans l'ordre :

1. **Stockage d'abord.** Le launcher contrôle le stockage (le dossier de travail doit être inscriptible par l'uid du traitement)
   et donne le dossier du projet à cet uid. Ces contrôles ont lieu **avant** toute installation réseau.
2. **Outils.** `tmux`, `git` et `curl` sont installés par le gestionnaire de paquets de l'image, avec un `apt-get update` **borné** :
   IPv4 seulement, délais de 10 s par tentative et 120 s au total, délai global.
3. **Prêt.** Le conteneur est dit prêt quand le bootstrap a fini. L'attente peut durer **jusqu'à 300 s**. Pendant l'attente, la
   fenêtre affiche « installation des outils… (N s) ».
4. **`gh` en arrière-plan.** `gh` s'installe **après** le « prêt », dans un processus à part, avec son journal
   `/var/log/cl-gh-install.log` (dans le conteneur, hors du volume). Un échec ne bloque pas le projet : après 15 min, une nouvelle tentative a lieu
   à l'ouverture suivante.

Les marqueurs du bootstrap (`ready`, `tools-missing`, `gh-install-tried`) sont propres au conteneur, dans
`/var/lib/claude-launcher` (hors du volume) ; les conteneurs d'avant la 7.1.1 sont encore lus à l'ancien chemin.
Les **hooks** `setup` sont rejoués à chaque recréation du conteneur : leurs scripts doivent donc être **idempotents**.

**Image générique.** Le launcher n'impose pas d'image préparée : le bootstrap installe `tmux`, `git`, `curl` (puis `gh`) avec le
gestionnaire de paquets de l'image. Si les dépôts de la distribution sont lents ou injoignables, le projet est conservé arrêté avec
un message nommé : rouvrez-le pour réessayer.

### En cas d'échec d'environnement

Si le démarrage échoue pour une raison d'environnement (outils manquants, bootstrap refusé, réseau ou `apt` en échec, droits
du stockage) :

- **le projet est conservé**, son objet (StatefulSet ou conteneur) est **arrêté** (0 réplique, ou `stop`), **sans suppression
  et sans boucle de redémarrage** ;
- l'erreur **nomme la cause** : « outils manquants : … — le projet est conservé (arrêté) : change l'image ou rouvre-le pour réessayer » ;
- **« Ouvrir » réessaie** le bootstrap ; vous pouvez entre-temps changer l'image ou les options du projet ;
- seuls l'**annulation** de la création et l'**échec du clone ou du `git init`** défont ce que l'appel a créé.

### Le stockage partagé entre projets

Le dossier `.claude` (configuration, conversations, teams) est **commun à tous les projets d'un même stockage**. Un projet voit
donc ce que les autres y ont mis. C'est accepté en v7.1.0 ; l'isolement par identité viendra en v8.

### Messages et remèdes

| Message | Cause | Remède |
|---|---|---|
| « configuration tmux impossible à écrire dans ton stockage : <cause> » | erreur d'exécution, permission ou disque plein | la cause est donnée ; corrigez-la sur le stockage puis rouvrez le projet |
| « Le stockage n'est pas accessible en écriture à l'utilisateur 2000:2000 … » | stockage refusant le `chown` (NFS `root_squash`, MooseFS sans droits…) | corrigez les droits, ou déclarez le `run_as` du propriétaire réel (§4.1) |
| « Le stockage est géré pour l'utilisateur `<a>:<b>` (marqueur du launcher), pas pour `<u>:<g>` » (7.1.1) | le marqueur `.cl-owner` porte un autre uid:gid que le `run_as` déclaré (`run_as` changé ou stockage partagé) | déclarez `run_as: {uid: <a>, gid: <b>}`, ou faites `chown -R <u>:<g> <dossier>` vous-même puis supprimez `/space/.claude/.cl-owner` |
| « vérification du stockage interrompue… » (7.1.1) | le contrôle dépasse 60 s (`CL_FOREIGN_TIMEOUT`) : aucun `chown -R` n'est lancé | réduisez le stockage ou augmentez `CL_FOREIGN_TIMEOUT` ; rouvrez le projet |
| « propriétaire partiellement modifié » (7.1.1) | `chown -R` interrompu par le délai | le stockage est mélangé : refaites le `chown` à la main, puis rouvrez le projet |
| « installation des outils… (N s) » | attente normale du bootstrap | rien à faire, jusqu'à 300 s |

---

## 5. Pools de machines (docker, podman)

Un pool répartit vos projets sur plusieurs hôtes docker ou podman, par exemple des machines de votre réseau :

```yaml
pools:
  ferme:
    hosts: [m1.lan, m2.lan]
    drain: [m2.lan]            # plus aucun nouveau projet ici ; les projets existants restent
backends:
  ferme-docker:
    type: docker
    host: tcp://{}:2376        # {} est remplacé par chaque machine du pool
    pool: ferme
    volume: projets-alice
    tls: {enabled: true, verify: true}
```

- **Mêmes certificats** pour toutes les machines, et un volume **du même nom** à créer sur **chacune**.
- **Limites** : 10 machines par pool, 5 pools par utilisateur (réglables par l'administrateur).
- **Le volume est local à chaque machine.** Si le conteneur d'un projet disparaît, il repart sur la machine la moins chargée,
  avec le dossier de **ce** volume-là, éventuellement **vide**. Les fichiers restent sur l'ancienne machine.
  **Utilisez un volume partagé** (NFS, par exemple, monté au même chemin sur chaque machine) pour éviter cette perte.
- **Placement** : un projet reste sur la machine où son conteneur est trouvé. À l'ouverture, la machine la moins chargée hors
  drain est choisie. Un conteneur trouvé sur plusieurs machines ne sera supprimé qu'après une seconde confirmation.
- **Coût** : chaque sondage interroge toutes les machines, en parallèle et de façon bornée.
- **Interdit** : ssh, et tout pool cité par un backend k8s.

---

## 6. Mettre un backend en pause

Quand un backend est éteint volontairement (maintenance, NAS arrêté, cluster coupé), **mettez-le en pause** plutôt que de
laisser le launcher le signaler en erreur :

1. Dans **Mes paramètres › Backends**, ouvrez la fiche du backend et cochez **« En pause »**.
2. Le launcher écrit `paused: true` dans votre `backends.yaml`.

Effets : le sondage, la découverte, les alertes et les tentatives de reconnexion des terminaux s'arrêtent. Vos projets
apparaissent « ⏸ en pause ». **Rien n'est arrêté ni supprimé** sur le backend. Décochez la case pour reprendre : un sondage
immédiat relance la surveillance.

---

## 7. Dépannage selon l'état

L'état s'affiche dans la colonne « État » de la page Backends. Le tableau suit les états du contrat §10.

| État affiché | Cause probable | Action |
|---|---|---|
| `injoignable depuis …` | réseau, DNS, pare-feu, port fermé, certificat TLS injoignable | vérifiez l'adresse et le port depuis le pod du launcher ; si le backend est éteint, mettez-le en pause |
| alerte « injoignable depuis 5 min » | le même, confirmé pendant 5 min | l'alerte est non masquable ; elle disparaît au retour |
| `identifiants à renouveler` | jeton expiré ou révoqué, certificat client expiré ou CA changée | recréez le jeton ou le certificat et collez-le dans la fiche |
| `droits insuffisants : <verbe>` | le Role ne couvre pas le verbe indiqué | appliquez la Role de la section 2.2 |
| `PVC <nom> absent` ou volume absent | le stockage n'existe pas dans ce namespace ou sur cet hôte | créez-le (le launcher ne le fait pas) |
| `ssh interdit en mode serveur` | backend déclaré en ssh | déclarez un backend docker, podman ou k8s |
| `coffre non conforme` | lien symbolique ou droits trop larges sur les identifiants | enregistrez à nouveau les identifiants depuis la fiche |
| « projet redémarré ou arrêté : Ouvrir pour le relancer » | le conteneur a été recréé ou arrêté pendant la coupure | cliquez sur Ouvrir ; le terminal ne redémarre rien tout seul |
| « projet introuvable (vu le …) » | l'objet a été supprimé hors du launcher | **Purger** efface la trace du launcher ; rien n'est supprimé sur le backend |
| stockage refusant le `chown` | NFS avec `root_squash`, MooseFS sans droits… | corrigez les droits du partage ; le projet ne démarre pas tant que le stockage n'est pas accessible |
| « aucun serveur disponible (tous en drain) » | toutes les machines du pool sont en drain | retirez une machine du drain |

---

## 7 bis. Construire une image avec buildah (v8.2.4, #436)

Si l'administrateur a accordé le préréglage « Construction d'images (buildah) » à votre compte, la session peut construire
des images sans configuration :

```bash
sudo buildah --storage-driver vfs --isolation chroot from scratch
```

Ces droits ne valent que pour le conteneur de votre projet. Le mode rootless (buildah sans `sudo`) n'est pas couvert.
Si buildah répond « Operation not permitted » ou « error setting capabilities », voir [Dépannage](depannage.md).

## 8. Limites connues

- Un conteneur recréé sur une autre machine d'un pool peut trouver un **dossier vide** (§5).
- Un backend partagé n'isole pas ses utilisateurs (§4.1).
- Le kubeconfig, le certificat client et le jeton `claude` sont **en clair** dans le coffre (#279).
- Le launcher ne vérifie pas la propriété des fichiers du stockage : c'est au déclarant de la contrôler.
