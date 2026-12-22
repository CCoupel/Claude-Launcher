# Contrat — droits des conteneurs de projets **[NEW v8.2.4, #436]**

> Plan : `_work/reports/plan-caps.md`. Analyse : `_work/reports/caps-launcher.md`, `_work/reports/infra-buildah.md`.
> Décisions de l'utilisateur (clarification avant le plan) : liste blanche fermée avec un préréglage « construction
> d'images (buildah) » ; défaut global posé par l'administrateur et surcharge par identité ; backends k8s **et**
> docker/podman ; jamais `privileged`. Tranché au GATE 2 (2026-12-21) : **P1** axe AppArmor/SELinux inclus (§2.1) ;
> **P2** conteneur déjà lancé : nouveau profil au prochain démarrage, **sans signalement** (§7.3) ; **P3** la surcharge
> **s'ajoute** au défaut (union, §4) ; **P4** recette k8s sans toucher au namespace de QUALIF. Maquette retenue : M1 B
> (page Comptes, §10). **Amendement 2026-12-21** (§2.4) : préréglage buildah élargi au jeu par défaut des `RUN` de buildah
> (`FSETID`, `KILL`, `NET_BIND_SERVICE`, `SETPCAP` ajoutés à la liste blanche, tous admis par la PSA baseline).
>
> Révise : `user-backends.md` §5 bis (« Jamais » : `securityContext`, `--cap-add`, `--security-opt` restent refusés
> **venant de l'utilisateur** ; ils peuvent désormais être posés **par le launcher** d'après ce contrat) et §8 « Risque
> accepté : sudo » (« aucune capacité au-delà des cinq » devient « au-delà des cinq et du profil posé par
> l'administrateur »). Complète `v8-regle-unique.md` §1.2 (règle unique : c'est une action d'administrateur, capacité
> `server`), `auth.md` §4 (liste R1), `desktop-dispatch.md` (section v8.2.4).

## 1. Portée

- **Concerné** : le conteneur d'un projet construit par le **constructeur dédié** (`userManifestN`, `userRunArgsOpts`,
  `RecreateArgs`), c'est-à-dire tout projet d'identité (admin comprise, règle unique) sur un backend k8s, docker ou
  podman, en mode serveur et en mode poste.
- **Non concerné, inchangé** : le compagnon de fichiers (`usercompanion.go`), le Job de chown d'identité
  (`identitypath.go`), le pod du launcher et du proxy (chart), le backend `host`, le constructeur historique non
  « owned » (`k8sManifest`/`runArgs` hors identité).
- Les cinq capacités du bootstrap (`CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETUID`, `SETGID`), `drop ALL`,
  `runAsUser: 0`, `allowPrivilegeEscalation: true`, `privileged: false` restent posées **toujours**, quel que soit le
  profil. Un profil **ajoute** ; il ne retire jamais la base.

## 2. Profil de droits

```json
{ "caps": ["FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "SETFCAP", "SETPCAP", "SYS_ADMIN", "SYS_CHROOT"],
  "seccomp": "Unconfined", "apparmor": "Unconfined" }
```

| Champ | Valeurs admises | Défaut | Effet |
|---|---|---|---|
| `caps` | sous-ensemble de la **liste blanche** ci-dessous, sans doublon, 10 au plus | `[]` | capacités ajoutées aux cinq de la base |
| `seccomp` | `RuntimeDefault` \| `Unconfined` | `RuntimeDefault` | profil seccomp du conteneur |
| `apparmor` (P1) | `RuntimeDefault` \| `Unconfined` | `RuntimeDefault` | confinement LSM du conteneur (AppArmor ; SELinux sur docker/podman) |

**Liste blanche fermée des capacités** (10) :

| Capacité | Pourquoi elle est admise | Risque ajouté (la session est déjà root par `sudo`) | PSA `baseline` l'admet |
|---|---|---|---|
| `SYS_ADMIN` | buildah : `mount`, `unshare` des espaces de noms (sans elle, buildah se croit sans privilège et échoue sur `unshare(CLONE_NEWUSER)`) | **élevé** : montages, espaces de noms, large surface du noyau (texte de risque, §10) | non |
| `SYS_CHROOT` | buildah `--isolation chroot` (`RUN` du Dockerfile) | faible : `chroot` dans le système de fichiers du conteneur | oui |
| `SETFCAP` | extraction de couches dont des fichiers portent des capacités (`security.capability`, ex. `ping`) ; jeu par défaut de buildah | faible : poser des capacités de fichier, jamais au-delà du jeu borné du conteneur | oui |
| `MKNOD` | nœuds de périphériques présents dans des couches ou créés par un `RUN` | faible : créer un nœud ; son usage reste soumis au cgroup des périphériques | oui |
| `FSETID` **[amendement]** | jeu par défaut de buildah pour les `RUN` (§2.4) : garder les bits setuid/setgid d'un fichier modifié (installations de paquets) | faible : root peut déjà poser ces bits (`chmod u+s`) | oui |
| `KILL` **[amendement]** | jeu par défaut de buildah (§2.4) : signaler un processus d'un autre uid (arrêt des processus d'un `RUN`) | faible : limité à l'espace de noms de processus du conteneur (un seul projet, un seul utilisateur) | oui |
| `NET_BIND_SERVICE` **[amendement]** | jeu par défaut de buildah (§2.4) : ouvrir un port < 1024 (services lancés par un `RUN` ou par un test) | faible : limité à l'espace de noms réseau du conteneur ; aucune exposition hors du pod | oui |
| `SETPCAP` **[amendement]** | jeu par défaut de buildah (§2.4) : buildah ajuste les jeux de capacités des processus `RUN` | faible : ne peut que réduire le jeu borné ou transmettre une capacité **déjà** dans ce jeu ; jamais en gagner | oui |
| `NET_ADMIN` | outils réseau dans la session (`ip`, `iptables` de l'espace de noms du conteneur, réseau de `buildah run`) ; hors préréglage | moyen : reconfigurer le réseau du conteneur (pas celui du nœud) | non |
| `NET_RAW` | sockets brutes (`ping`, `tcpdump`) ; hors préréglage | moyen : usurpation sur le réseau du pod | non |

- Les quatre capacités de l'amendement font partie du jeu par défaut de Docker et de la liste admise par la PSA
  `baseline` : elles n'élèvent pas le niveau PSA requis. Seule `SYS_ADMIN` (avec seccomp et AppArmor désactivés) porte le
  risque principal du préréglage.
- Écartées (non demandées, à ajouter par une nouvelle décision et une révision de ce contrat) : `SYS_PTRACE`,
  `AUDIT_WRITE`, `SYS_RESOURCE`, `SYS_MODULE`, `SYS_RAWIO`, `SYS_TIME`, `DAC_READ_SEARCH`, `BPF`, `PERFMON`, `ALL`, et
  toute autre.
- **Refus nommés** (jamais de correction silencieuse) : valeur hors liste (`capacité non admise : SYS_PTRACE (admises :
  FSETID, KILL, MKNOD, NET_ADMIN, NET_BIND_SERVICE, NET_RAW, SETFCAP, SETPCAP, SYS_ADMIN, SYS_CHROOT)`), minuscules,
  préfixe `CAP_`, `ALL`, doublon, clé inconnue (`privileged`, `add`, `drop`, `seLinuxOptions`…), valeur de
  `seccomp`/`apparmor` hors des deux admises, profil seccomp ou AppArmor `Localhost`/chemin de fichier.

### 2.1 Axe `apparmor` (P1 : inclus)

Sans lui, buildah échoue encore sur docker et podman des hôtes à AppArmor (profil `docker-default` : `deny mount`) ou à
SELinux, même avec `SYS_ADMIN` et seccomp `Unconfined`. Il fait partie de la liste blanche et du préréglage buildah.

### 2.2 Préréglages (commodité de l'interface et de l'API, jamais stockés)

| `id` | Libellé | Profil |
|---|---|---|
| `base` | Base (comportement actuel) | `{caps: [], seccomp: RuntimeDefault, apparmor: RuntimeDefault}` |
| `buildah` | Construction d'images (buildah) | `{caps: [FSETID, KILL, MKNOD, NET_BIND_SERVICE, SETFCAP, SETPCAP, SYS_ADMIN, SYS_CHROOT], seccomp: Unconfined, apparmor: Unconfined}` |

- Le fichier stocke toujours le **profil explicite** ; l'interface reconnaît un préréglage par égalité et affiche
  « personnalisé » sinon. Un préréglage modifié dans une version future ne change donc aucun profil déjà posé.
- Usage dans la session : `sudo buildah --storage-driver vfs --isolation chroot …` (les capacités sont dans le jeu borné
  du conteneur ; la session, sous l'uid 2000, les retrouve par `sudo`), **sans configuration** : le préréglage couvre le
  jeu par défaut de buildah (§2.4). buildah sans `sudo` (mode rootless) reste hors périmètre (pas d'entrée
  `/etc/subuid` pour l'uid de traitement).

### 2.3 Forme canonique, empreinte, niveau PSA requis

- **Forme canonique** : `caps` trié (ordre ASCII), puis
  `caps=<c1>,<c2>…;seccomp=<v>;apparmor=<v>` (ex. base : `caps=;seccomp=RuntimeDefault;apparmor=RuntimeDefault`).
- **Empreinte** `cl.sec` : 12 premiers caractères hexadécimaux du SHA-256 de la forme canonique.
- **Objet sans `cl.sec`** (créé avant la v8.2.4) : réputé porter le profil **base**.
- **Niveau PSA requis** : `baseline` si `caps ⊆ {FSETID, KILL, MKNOD, NET_BIND_SERVICE, SETFCAP, SETPCAP, SYS_CHROOT}`
  et `seccomp = apparmor = RuntimeDefault` ; sinon `privileged` (`SYS_ADMIN`, `NET_ADMIN`, `NET_RAW`, ou un confinement
  désactivé). Le préréglage buildah exige `privileged`.

### 2.4 Jeu de capacités des `RUN` de buildah **[amendement 2026-12-21]**

- Constat (pod de PROD patché à la main : `SYS_ADMIN`, `SYS_CHROOT`, seccomp `Unconfined`, `CapBnd=00000000002400cb`) :
  `sudo buildah from scratch` passe, mais chaque `RUN` échoue sur « error setting capabilities for process: operation
  not permitted ». En isolation chroot, buildah pose aux processus `RUN` le jeu `default_capabilities` de
  `containers.conf` (containers-common récents : `CHOWN, DAC_OVERRIDE, FOWNER, FSETID, KILL, NET_BIND_SERVICE, SETFCAP,
  SETGID, SETPCAP, SETUID, SYS_CHROOT`) ; toute capacité absente du jeu borné du conteneur fait échouer le `RUN`.
- **Décision (option a)** : le préréglage buildah contient tout ce jeu (base + `FSETID`, `KILL`, `NET_BIND_SERVICE`,
  `SETFCAP`, `SETPCAP`, `SYS_CHROOT`), plus `SYS_ADMIN` et `MKNOD`. buildah marche sans fichier de configuration, avec
  n'importe quelle image de projet.
- **Repli documenté** (doc utilisateur, pas une fonction du launcher) : un profil personnalisé sans ces capacités, ou une
  version de buildah dont le jeu par défaut diffère (anciennes versions : `AUDIT_WRITE`, `MKNOD`, `NET_RAW`…), se règle
  dans la session par un `containers.conf` réduit au jeu borné effectif :
  `[containers]` / `default_capabilities = ["CHOWN","DAC_OVERRIDE","FOWNER","SETGID","SETUID","SYS_CHROOT"]`, passé par
  `sudo env CONTAINERS_CONF=<fichier> buildah …`. Le launcher n'écrit aucun fichier dans le conteneur.

## 3. Stockage — `<config>/container-security.json`

`<config>` = `Ng2ConfigDir()` (dossier d'état du launcher, hors de `/files`), dans les deux modes.

```json
{
  "version": 1,
  "rev": 7,
  "default": { "caps": [], "seccomp": "RuntimeDefault", "apparmor": "RuntimeDefault",
               "updatedAt": "2026-12-22T09:00:00Z", "updatedBy": "local-admin" },
  "identities": {
    "github-583201": { "caps": ["FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "SETFCAP", "SETPCAP", "SYS_ADMIN",
                                 "SYS_CHROOT"], "seccomp": "Unconfined",
                       "apparmor": "Unconfined", "updatedAt": "2026-12-22T09:05:00Z", "updatedBy": "github-1001" }
  }
}
```

- **Fichier absent** : défaut = base, aucune surcharge. C'est l'état de toute installation existante : **aucun
  changement de comportement sans action de l'administrateur** (migration nulle, §12).
- `rev` : entier incrémenté à chaque écriture (contrôle de conflit des méthodes, §9).
- Clé de `identities` : identité de forme `v8-regle-unique.md` §1.1 (`github-<id>`, `local-<nom>`).
- **Écriture** : `WithFileLock`, `WriteFileAtomic`, `0600`, copie `container-security.json.bak` avant chaque écriture,
  64 Kio au plus, verrou non obtenu → `code: busy`.
- **Lecture** : cache en mémoire invalidé par chaque écriture du launcher ; relu si date ou taille changent, contrôlées
  au plus toutes les 2 s (comme `users/registry.json`).
- **Fichier illisible** (JSON invalide, `version` inconnue, valeur hors liste blanche, clé inconnue, lien symbolique,
  droits plus larges que `0600`) : **échec fermé vers la base** pour toutes les identités (jamais vers plus de droits),
  audit `containersecurity.unreadable` au plus une fois par minute, champ `error` dans `containerSecurityGet`, les
  méthodes d'écriture répondent `code: store`. Aucune restauration automatique depuis `.bak`.
- Le fichier n'est **jamais** lu ni écrit depuis un conteneur, un `backends.json` ou un `env.json` : aucun utilisateur ne
  peut poser un profil par sa configuration (le champ est inconnu de la liste blanche de `backends.json` → refus nommé,
  inchangé).

## 4. Résolution du profil effectif

- **La surcharge s'ajoute au défaut** (P3) : le profil effectif d'une identité est l'**union** du défaut global et de sa
  surcharge, champ par champ :
  - `caps` = `default.caps ∪ surcharge.caps` (forme canonique : trié, sans doublon) ;
  - `seccomp` = `Unconfined` si l'un des deux vaut `Unconfined`, sinon `RuntimeDefault` ;
  - `apparmor` = `Unconfined` si l'un des deux vaut `Unconfined`, sinon `RuntimeDefault`.
- Sans surcharge : profil effectif = défaut. **Aucune surcharge ne peut donner moins que le défaut** : pour retirer un
  droit à un compte, il faut le retirer du défaut (donc à tous les comptes qui ne l'ont pas dans leur surcharge).
- **« Suivre le défaut » = surcharge vide.** Une surcharge vide (`caps: []`, `seccomp` et `apparmor` à `RuntimeDefault`)
  et `null` sont équivalentes : l'entrée est retirée du fichier (jamais stockée vide).
- La surcharge est **stockée telle que posée par l'administrateur**, sans être réduite par le défaut : une capacité
  présente à la fois dans le défaut et dans la surcharge y reste. Si le défaut perd ensuite cette capacité, le compte la
  garde. L'interface (§10) ne propose en saisie que les droits absents du défaut ; ceux du défaut sont affichés comme
  acquis.
- Exemple : défaut `{caps: [SYS_CHROOT], seccomp: RuntimeDefault, apparmor: RuntimeDefault}`, surcharge
  `{caps: [SYS_ADMIN], seccomp: Unconfined, apparmor: RuntimeDefault}` → effectif
  `{caps: [SYS_ADMIN, SYS_CHROOT], seccomp: Unconfined, apparmor: RuntimeDefault}`, PSA `privileged`.
- **Injection** : `Identity.LoadBackends` (`ng2/core/userspace.go:105`) pose le profil effectif sur chaque `BackendConf`
  de l'identité (propres et de la plateforme), dans un champ non sérialisé (`yaml:"-"`), au même endroit que `uid`. Les
  constructeurs ne lisent **que** ce champ ; ils ne lisent jamais le fichier eux-mêmes. Même chose pour les autres points
  où l'identité est posée (`usertest.go:158`).
- **Mode poste** : une seule identité ; le défaut global s'applique, et une surcharge pour l'identité du poste, si elle
  existe dans le fichier, s'y ajoute aussi (même union). L'interface du mode poste n'édite que le défaut (§10).

## 5. Application — k8s (`userManifestN`)

- `securityContext.capabilities.add` = les cinq de la base, puis `caps` du profil (ordre canonique) ; `drop: [ALL]`
  inchangé.
- `securityContext.seccompProfile.type` = `seccomp` du profil.
- `apparmor = Unconfined` : `securityContext.appArmorProfile: {type: Unconfined}` du conteneur `main` si le serveur
  d'API est en 1.30 ou plus, sinon l'annotation `container.apparmor.security.beta.kubernetes.io/main: unconfined` du
  gabarit de pod ; jamais les deux. `RuntimeDefault` : ni champ ni annotation (manifeste de base identique à la v8.2.3).
- Annotation `cl.sec: <empreinte>` sur le StatefulSet et sur le gabarit de pod.
- `privileged` reste `false` ; aucun autre champ ne change. **Profil base : manifeste octet pour octet identique** à
  celui de la v8.2.3, `cl.sec` en plus (test par instantané).

## 6. Application — docker / podman (`userRunArgsOpts`)

- `--cap-drop=ALL`, puis **une** option `--cap-add=<C>` par capacité (base puis profil, ordre canonique).
- `seccomp = Unconfined` → `--security-opt=seccomp=unconfined`.
- `apparmor = Unconfined` → `--security-opt=apparmor=unconfined` **et** `--security-opt=label=disable` (SELinux) ; ces
  options sont sans effet sur un hôte sans LSM.
- Label `--label=cl.sec=<empreinte>`.
- Profil base : argv identique à celui de la v8.2.3, label `cl.sec` en plus.
- **`checkCreateArgs`** (`ng2/core/userrecreate.go:86`, défense en profondeur T3) :
  - `--cap-add` : la base et la liste blanche du §2, rien d'autre (aujourd'hui : la base seule) ;
  - `--security-opt` : **seulement** `seccomp=unconfined`, `apparmor=unconfined`, `label=disable` (aujourd'hui : toute
    valeur passait, resserrement) ;
  - `--privileged`, `--cap-add=ALL`, `--security-opt=seccomp=<chemin>`, `systempaths=unconfined`, `no-new-privileges`
    restent refusés.
- La recréation (`recreateUserCtr`, changement d'image, mise à niveau du bootstrap) produit son argv par le même
  constructeur : le profil effectif du moment s'y applique ; le jeton de recréation, lié à l'argv, l'est donc aussi.

## 7. Prise en compte

### 7.1 Création

Le projet est créé avec le profil effectif du moment. Un profil autre que la base écrit l'audit `container.security`
(§11).

### 7.2 Démarrage d'un projet arrêté

Avant le démarrage, le launcher compare `cl.sec` de l'objet (absent = base) à l'empreinte du profil effectif :

- **égales** : rien ;
- **k8s** : patch du gabarit du StatefulSet (capacités, seccomp, AppArmor, annotation `cl.sec`) **avant** la mise à
  1 réplique, comme `refreshUserBootstrap` (`ng2/core/usermanifest.go:346`) ; patch refusé → le projet ne démarre pas,
  message nommé ;
- **docker/podman** : la définition d'un conteneur ne change pas : **recréation** selon le déroulé P27 (arrêt, renommage
  de l'ancien, création, démarrage, inspection, suppression de l'ancien ; retour arrière en cas d'échec), sans question
  puisqu'aucune session n'existe, comme pour un bootstrap périmé. Volume jamais touché.
- **Patch et recréation posent tous les champs du profil explicitement** : `capabilities.add` en entier (liste remplacée,
  pas fusionnée), `seccompProfile.type`, et l'AppArmor (`Unconfined` posé, ou champ/annotation retiré par `null` explicite
  pour `RuntimeDefault`). Un gabarit modifié à la main hors du launcher (cas d'un StatefulSet patché avec `SYS_ADMIN`,
  `SYS_CHROOT` et seccomp `Unconfined`, sans `cl.sec`) est **réputé base** : tant que le profil effectif reste la base,
  il n'est pas touché ; dès qu'un autre profil s'applique, il est remis exactement au profil effectif.

### 7.3 Projet en marche (P2 : au redémarrage, sans signalement)

- Les droits d'un conteneur en marche **ne changent pas** : le nouveau profil s'applique à son prochain démarrage (§7.2).
- **Aucun signalement** : ni notice à l'ouverture côté utilisateur, ni liste des projets en marche côté administrateur.
  Aucun arrêt automatique. Le texte de la page d'administration et de la confirmation dit seulement « s'applique au
  prochain démarrage de chaque conteneur » (§10).

### 7.4 PSA (k8s)

- **Démarrage refusé par le namespace** : l'évènement `FailedCreate` du StatefulSet contenant `violates PodSecurity`
  (droit `events list` déjà requis) interrompt l'attente du pod. Le launcher remet le projet à 0 réplique et rend le
  message nommé, sans attendre le délai :
  « le namespace <ns> applique le profil PodSecurity « <niveau> » : les droits accordés à ce compte (<liste : SYS_ADMIN,
  seccomp Unconfined…>) exigent « privileged ». À faire par l'administrateur du cluster : kubectl label namespace <ns>
  pod-security.kubernetes.io/enforce=privileged --overwrite ; ou réduire les droits (Administration › Comptes, ou
  Plateforme en mode poste). »
- `ExplainApplyError` (`ng2/core/userbootstrap.go:149`) traduit aussi les refus et avertissements `baseline` rendus par
  `kubectl apply` (namespace en mode `warn`/`enforce`).
- **Contrôle préalable** (`backendTest` k8s, et `containerSecurityGet` pour les backends de la plateforme) : lecture du
  label `pod-security.kubernetes.io/enforce` du namespace (`kubectl get namespace <ns>`).
  - Droit absent (cas courant d'un compte limité au namespace) : étape « non vérifiable », jamais un refus.
  - Niveau lu inférieur au niveau requis par le profil effectif : avertissement nommé (texte du point précédent).
  - Absence de label : le niveau par défaut du cluster s'applique (souvent `privileged`) ; étape « non vérifiable ».

## 8. Vue de l'utilisateur (lecture seule)

- `projectSettings` d'un projet d'identité gagne `containerSecurity: {preset: "base"|"buildah"|"custom", caps: [...],
  seccomp, apparmor, psa: "baseline"|"privileged"}` : profil **effectif** de son identité (union du §4). Aucun champ ne
  compare ce profil à celui de l'objet en marche (P2 : pas de signalement).
- Page du projet › Exécution : une ligne statique « Droits du conteneur : <libellé> — fixés par l'administrateur,
  appliqués au démarrage du projet ». Aucun contrôle de saisie : jamais modifiable par l'utilisateur, ni par l'API user,
  ni par son `backends.json`.

## 9. Méthodes (capacité `server`, R1)

Ajoutées à la liste R1 (`auth.md` §4) : refusées à toute identité sans la capacité `server` (refus R1 habituel), jamais
agrégées dans l'audit (ligne d'intention, ligne de résultat, puis une ligne `containersecurity.*` par écriture réussie).
Disponibles dans les deux modes. Codes d'erreur : `invalid` (avec `field` et `msg`), `unknown` (identité inconnue en
mode serveur), `conflict` (`rev` périmé), `store` (fichier illisible), `busy`, `mode` (surcharge en mode poste).

| Méthode | Arguments | Réponse |
|---|---|---|
| `containerSecurityGet` | `{}` | `{ok, mode: "server"\|"poste", rev, allowed: {caps: [...], seccomp: [...], apparmor: [...]}, base: {caps: [5]}, presets: [{id, label, profile, psa}], default: Profile, defaultPSA, overrides: [Override], namespaces?: [NsCheck], error?}` |
| `containerSecuritySetDefault` | `{profile: Profile, rev}` | `{ok, rev, default: Profile, defaultPSA}` |
| `containerSecuritySetIdentity` | `{id, profile: Profile\|null, rev}` (`null` ou surcharge vide = suit le défaut) | `{ok, rev, override?: Override}` ; mode poste → `code: mode` |

- `Profile` : `{caps: [string], seccomp: string, apparmor: string}` (champs du §2, clés inconnues refusées).
- `Override` : `{id, login?, profile, effective: Profile, psa, updatedAt, updatedBy, updatedByLogin?}` : `profile` =
  surcharge stockée (droits en plus du défaut), `effective` = union avec le défaut (§4), `psa` = niveau requis par
  `effective` ; `login` affiché seulement. `overrides` de `containerSecurityGet` ne liste que les identités ayant une
  surcharge ; les autres suivent le défaut.
- `NsCheck` : `{backend, namespace, enforce: "privileged"|"baseline"|"restricted"|"", readable: bool}` (backends k8s de la
  plateforme seulement).
- **Mode serveur** : `id` doit être un compte connu (registre, comptes Helm, `local-admin`) ; un compte `rejected` ou
  `revoked` est refusé (`code: unknown`). Sa propre identité est admise (comme ses limites).
- Une écriture qui ne change rien ne réécrit pas le fichier et n'écrit pas d'audit (`{ok, rev}` inchangé).

## 10. Interface d'administration

Maquette retenue au GATE 2 : **M1 B — Dans la page Comptes**
(`_work/mockup/v8.2.4/ui/admin_container_rights__droits_conteneurs.html`, puis `docs/mockup/v8.2.4/ui/` une fois
validée). Elle complète la page Comptes (`docs/mockup/v8.1.0/ui/admin_accounts__gestion_comptes.html`).

- visible seulement pour une identité admin (espace « Administration ») ; jamais rendue à un utilisateur ;
- **mode serveur — page Comptes** :
  - bandeau en tête « Droits des conteneurs — défaut pour tous les comptes » : libellé du profil, niveau PSA requis,
    état des namespaces k8s de la plateforme (`NsCheck`), bouton « Modifier le défaut… » ;
  - colonne « Conteneurs » du tableau : « défaut » si le compte n'a pas de surcharge, sinon « défaut + <droits en plus> »
    et le niveau PSA du profil effectif ;
  - bouton « Droits… » par compte (à côté de « Limites… ») : dialogue de la surcharge. Les droits du défaut y sont
    **affichés comme acquis** (cases cochées et grisées « par le défaut », radio seccomp/AppArmor verrouillé à
    `Unconfined` si le défaut l'a) ; l'administrateur coche seulement les droits **en plus du défaut**. Le profil
    effectif résultant et son niveau PSA sont affichés en direct. « Suivre le défaut » vide la surcharge
    (`containerSecuritySetIdentity` avec `profile: null`) ;
  - mêmes règles pour tous les comptes affichés (registre, comptes Helm, `local-admin`), conformément à `DECISIONS.md`
    (`admin_accounts`) : régler les droits d'un compte Helm ne modifie ni son état ni son rôle ;
- **mode poste — page Plateforme** : le même bandeau du défaut (pas de page Comptes, aucune surcharge éditable) ;
- éditeur du défaut : préréglages (base, buildah, « personnalisé »), une case par capacité de la liste blanche, seccomp
  et AppArmor en boutons radio, niveau PSA requis affiché en direct ;
- **texte de risque** affiché dès qu'un profil effectif dépasse la base : « SYS_ADMIN et un seccomp ou un AppArmor
  désactivés affaiblissent fortement l'isolation : avec sudo, une session peut monter des systèmes de fichiers, créer
  des espaces de noms et exploiter plus facilement une faille du noyau pour atteindre le nœud ou l'hôte. À réserver aux
  comptes de confiance. » ; sur le **défaut global**, ajout : « s'applique à tous les comptes » ;
- confirmation avant d'enregistrer un profil qui ajoute des droits (avant → après, comptes concernés, avertissement PSA
  si un namespace lu est en dessous du niveau requis), avec la mention « s'applique au prochain démarrage de chaque
  conteneur » ; **aucune liste de projets en marche** (P2).

## 11. Audit

Lignes de `audit.jsonl` (format `auth.md` §5), jamais agrégées :

| `method` | Auteur | Champs en plus |
|---|---|---|
| `containersecurity.default` | admin | `from`, `to` (formes canoniques), `rev` |
| `containersecurity.identity` | admin | `target` (identité), `from`, `to` (`default` si la surcharge est retirée ou absente), `rev` |
| `containersecurity.unreadable` | (système) | cause courte ; au plus une fois par minute |
| `container.security` | (système) | `target` (identité), `project`, `backend`, `to`, `action` : `create` \| `patch` \| `recreate` — seulement pour un profil autre que la base |

## 12. Migration et compatibilité

- Aucune action requise : sans fichier, tout reste à la base ; les objets sans `cl.sec` sont réputés base ; **aucune
  recréation, aucun patch** tant que l'administrateur ne pose rien.
- Retour arrière vers 8.2.3 : le fichier est ignoré ; les objets déjà créés avec plus de droits les **gardent** jusqu'à
  leur recréation (k8s : le gabarit patché reste). Procédure : remettre le défaut et les surcharges à la base avant le
  retour arrière, puis arrêter et ouvrir les projets concernés (documenté dans `ng2/docs/configuration.md`).
- Contrat `user-backends.md` §5 bis : la liste « Jamais » vaut toujours pour **la saisie de l'utilisateur**.

## 13. Sécurité — règles vérifiables

| # | Règle | Vérifiée par |
|---|---|---|
| CS1 | Jamais `privileged: true`, jamais `--privileged`, jamais `ALL`, jamais une capacité hors liste blanche, quel que soit le fichier | instantanés k8s/docker, `checkCreateArgs`, tests de validation |
| CS2 | Seul un appelant ayant la capacité `server` lit ou écrit un profil ; aucun champ de `backends.json`, `env.json` ou de l'API user ne le pose | tests R1, liste blanche `backends.json` |
| CS3 | Fichier illisible → base pour tous (échec fermé vers moins de droits) | test de stockage |
| CS4 | Le profil base produit le manifeste et l'argv de la v8.2.3, au label `cl.sec` près | instantanés |
| CS5 | Chaque changement de profil est journalisé (`from → to`, acteur, cible) ; chaque objet créé ou modifié avec plus que la base l'est aussi | tests d'audit |
| CS6 | Un conteneur en marche n'est jamais modifié ; le nouveau profil s'applique à son démarrage suivant (patch k8s, recréation docker/podman), sans signalement (P2) | tests de prise en compte |
| CS9 | Une surcharge ne donne jamais moins que le défaut : profil effectif = union (§4), le plus permissif l'emporte pour seccomp et AppArmor | tests de résolution |
| CS7 | Refus PSA rendu par un message nommé, projet remis à 0 réplique, sans boucle de redémarrage | test d'évènement `FailedCreate` |
| CS8 | Le compagnon, le Job de chown et le pod du launcher ne reçoivent jamais le profil | instantanés existants inchangés |

## 14. Hors périmètre

Profil par projet ; profil par backend ; capacités hors liste ; profils seccomp ou AppArmor personnalisés
(`Localhost`) ; buildah sans `sudo` (rootless, `subuid`) ; `/dev/fuse` et overlay ; plafond Helm des droits ; arrêt
automatique des projets en marche et tout signalement d'un profil à appliquer (P2) ; surcharge qui retire un droit du
défaut à un compte (P3).
