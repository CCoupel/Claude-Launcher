# Passage à la v8

> Versions : **8.0.0** (règle unique, isolation par identité) puis **8.1.0** (comptes, inscription, limites, coffre chiffré,
> jeton claude par projet, état d'interface par navigateur) et **8.2.0** (configuration en JSON, compagnon relancé, écran fractionné). Changements complets : [`CHANGELOG.md`](../CHANGELOG.md)
> (sections 8.1.0 et 8.0.0). Contrats : [`contracts/v8-regle-unique.md`](../contracts/v8-regle-unique.md),
> [`contracts/accounts.md`](../contracts/accounts.md), [`contracts/user-backends.md`](../contracts/user-backends.md) §7,
> [`contracts/helm-values.md`](../contracts/helm-values.md) §v8.0.0 et §v8.1.0, [`contracts/launcher-env.md`](../contracts/launcher-env.md).

Ce guide couvre la montée **PROD 7.2.0 → 8.1.0**. Une installation en 8.0.0 suit la même séquence, sans les étapes
propres à la 8.1.0 (coffre, inscription).

## Résumé

- La v8 n'a qu'une seule pile de gestion de projet pour tous les utilisateurs. L'admin est une identité comme les
  autres, avec des capacités supplémentaires.
- La 8.1.0 ajoute les **comptes** (registre, demande d'accès, états), les **limites** de projets, un **coffre chiffré**
  pour les jetons, un **jeton claude par projet** et un **état d'interface par navigateur**.
- La migration ne se fait pas « à chaud ». Deux ruptures demandent une action : la clé du coffre (à sauvegarder hors
  cluster) et l'ouverture de l'inscription (à décider par environnement).

## Ruptures à connaître

| Sujet | Effet | Action |
|-------|-------|--------|
| Jetons du coffre chiffrés (`CLV1`) | Illisibles par une 8.0.0 | Retour arrière : `migrate vault --decrypt` **avant** de redescendre |
| `auth.registration.enabled: true` | Tout compte GitHub authentifié franchit oauth2-proxy ; le launcher filtre (registre, refus fermé) | Ne l'activer qu'en connaissance de cause ; la GitHub App doit admettre « Any account » |
| `X-Launcher-Refusal: user` remplacé par `account-<état>` | Un client qui lisait l'ancien refus doit lire le nouveau | Aucune pour l'utilisateur final |
| Clé du coffre (Secret `<release>-vault-key`) | Sa perte rend les jetons chiffrés illisibles (à ressaisir) | Sauvegarde hors cluster (étape 3 ci-dessous) |

## Avant la mise à jour

1. **Relevé à blanc** : lancer `migrate --check` (lecture seule ; codes de sortie `0` = rien à faire, `1` = actions à
   mener, `2` = bloquant ; sortie `--json` possible). Il ne lit ni `config.conf`, ni les réglages, ni `env.json` (ou `env.yaml` d'origine).
   Il relève aussi l'état du coffre (8.1.0) et les jetons en clair de l'ancien chemin `admins/`. Traiter chaque action
   signalée avant la bascule.
2. **Sauvegarde** : snapshot du stockage partagé (MooseFS) et de la configuration du launcher.
3. **Pools docker/podman** : vérifier que chaque pool a un volume partagé (exigence v7.2.0).
4. **Kubernetes** : un CNI qui applique les `NetworkPolicy` (prérequis de `networkPolicy.projects`, voir ci-dessous).
5. **Inscription, par environnement** : décider si elle est ouverte (`auth.registration.enabled`, défaut `false` =
   comportement 8.0). Si elle l'est, vérifier que la GitHub App admet tout compte.
6. **Limites** : valeurs par défaut `users.maxProjects: 30` et `users.maxRunningProjects: 5` (1 à 1000 chacune), à
   ajuster dans `PRIVATE/<ENV>/values-local.yaml` si besoin. Elles s'appliquent aussi aux admins et à `local-admin`.

## Mise à jour

1. Migrer les projets de l'ancien espace admin vers `local-admin` (déplacement sous `local-admin/PROJETS/…`, décidé par
   `migrate --check`).
2. Arrêter le launcher, lancer le Job `chown` (uid 2000, retour arrière prévu), puis mettre à jour le chart.
3. **Clé du coffre** : après le premier déploiement, sauvegarder la clé hors cluster, **sans jamais l'afficher**. La
   commande ci-dessous écrit directement le fichier, avec des droits restreints (`umask 077`, puis `600`). Remplacer
   `<ENV>` (`QUALIF` ou `PROD`) et `<ns>` (namespace du release) :

   ```bash
   (umask 077; kubectl --kubeconfig PRIVATE/<ENV>/kubeconfig -n <ns> get secret <release>-vault-key \
     -o jsonpath='{.data.vault-key}' | base64 -d > PRIVATE/<ENV>/vault-key)
   chmod 600 PRIVATE/<ENV>/vault-key
   ```

   Le fichier ne doit jamais être commité (`PRIVATE/` est ignoré). Ne pas recopier la valeur dans un ticket ni un chat.
4. **Jetons en clair** : au démarrage, les jetons en clair existants sont chiffrés (idempotent). Les anciens fichiers en
   clair des chemins `admins/local-admin/vault/_claude/token` (et équivalents de l'ancien espace admin) sont à
   **supprimer** une fois `migrate --check` vert ; `migrate --check` les signale tant qu'ils existent.
5. Vérifier : chaque identité voit ses projets, le compagnon de fichiers est `running`, `/files/` répond, la page
   Comptes affiche les comptes Helm (`auth.admins` → admin, `auth.users` → user, actifs d'office).

Retour arrière : le Job `chown` est idempotent et réversible. Pour revenir à une 8.0.0 **après** avoir écrit des jetons
chiffrés : `migrate vault --decrypt` d'abord, puis redescendre. Ne pas relancer la v8 sans avoir relu `migrate --check`.

## Configuration en JSON (8.2.0)

> **[BREAKING]** — détail : [`contracts/config-json.md`](../contracts/config-json.md) (§3 conversion, §5 règles, §6 retour arrière).

- **Fichiers concernés** : `backends.yaml` (plateforme et identités), `env.yaml` du launcher, `users/<id>/env.yaml` et
  `env.yaml` / `env-template.yaml` de **tous** les projets. Les identifiants de l'API ne changent pas.
- **Conversion à la première lecture** : le YAML est converti en JSON (vérification d'équivalence avant tout
  déplacement), puis déplacé en `<nom>.yaml.back_<AAAAMMJJ>` (suffixe `-2`… si le nom existe). Le YAML n'est jamais
  détruit ni écrasé ; en cas d'échec, il reste en place. `migrate --check` liste les fichiers convertis et leurs
  sauvegardes.
- **Le JSON fait foi** : un YAML qui réapparaît à côté d'un JSON est ignoré, sans message (seul un audit discret
  `config.yaml.ignored` est écrit). Conséquence : un template encore en YAML voit ses mises à jour ignorées en silence
  tant qu'il n'a pas été adapté (l'utilisateur adapte le template, release « JSON »).
- **Écriture** : toujours en JSON ; l'éditeur propose « Éditer en JSON ».
- **Empreinte du bootstrap** : le YAML d'origine est gardé dans `<config>/env-legacy/` pour que l'empreinte de
  bootstrap reste stable. Ces copies sont purgées après **180 jours** sans relecture. Un projet inutilisé 180 jours puis
  rouvert rejoue son setup une fois.

### Retour arrière (BREAKING)

Un launcher 8.1.x ou plus ancien ne lit que le YAML : sur une racine déjà convertie, il ne trouve plus ces fichiers.

1. Arrêter le launcher.
2. Pour chaque fichier converti (liste donnée par `migrate --check`) : recopier `<nom>.yaml.back_<date>` en `<nom>.yaml`,
   puis retirer `<nom>.json`.
3. Les modifications faites en JSON après la conversion sont perdues ; les reporter à la main si besoin.
4. **Ne jamais faire tourner une 8.1.x et une 8.2.0 sur la même racine de configuration.**

## Comptes et inscription (8.1.0)

- **Registre** : `<config>/users/registry.json`, états `pending`, `active`, `suspended`, `rejected`, `revoked`
  (`revoked` = trace). Un compte suspendu ou révoqué perd l'accès à la requête suivante et voit ses projets en marche
  arrêtés (résultat par projet, échecs signalés à l'admin). Rien n'est supprimé.
- **Comptes Helm prioritaires** : `auth.admins` et `auth.users` sont actifs d'office ; leur état et leur rôle ne sont
  pas modifiables depuis l'interface. Le registre ne gère que les comptes non listés.
- **Inscription fermée (défaut)** : le filtre du proxy reste la seule porte, comme en 8.0.
- **Inscription ouverte** (`auth.registration.enabled: true`) : `--github-user` est omis, une page `/access-request`
  reçoit les demandes (une par identité, plafond `auth.registration.maxPending`, défaut 20). L'admin accepte (rôle et
  limites), refuse, suspend, réactive, révoque ou efface une trace.
- **Registre illisible** : refus fermé ; seuls `admin@local` et les comptes des deux listes Helm passent, avec une alerte
  au journal.
- `admin@local` reste valide tant qu'aucun admin GitHub n'existe.

## Limites de projets (8.1.0)

- `users.maxProjects` (30) : compté sur **tous** les backends du compte (plateforme, backends, pools, `host`).
  Au-delà, refus à la création.
- `users.maxRunningProjects` (5) : projets en marche, tous backends confondus. Au-delà, refus à l'ouverture ou au
  démarrage (`limit-running`).
- Surcharge par compte possible depuis la page Comptes. Les compteurs s'affichent en tête de l'arbre ; « + Nouveau
  projet » est grisé à la limite.

## Coffre chiffré (8.1.0)

- Seuls les **jetons** sont chiffrés (AES-256-GCM, en-tête `CLV1`) : jetons claude (compte et projet), jeton GitHub,
  `approval.key`. Le kubeconfig et les certificats TLS restent en clair (`0600`), sans changement.
- Clé maîtresse par mode (`CL_VAULT_KEY_FILE` ou source par défaut) :
  - serveur : Secret Kubernetes `<release>-vault-key`, monté en lecture seule (conteneur `launcher` seul) ;
  - hub Linux : `~/.config/claude-launcher-ng2-key/vault.key` ;
  - exe Windows : `%LOCALAPPDATA%\claude-launcher-ng2-key\vault.key.dpapi` (protégé par DPAPI, portée utilisateur).
- Une clé absente alors que des jetons chiffrés existent est signalée comme « clé du coffre introuvable » ; elle n'est
  jamais recréée en silence.
- **Perte de la clé** : les jetons chiffrés sont illisibles ; chaque utilisateur les ressaisit. D'où la sauvegarde de
  l'étape 3.
- Sous-commandes : `migrate vault --encrypt` (chiffre les jetons en clair), `migrate vault --decrypt` (retour arrière).

## Jeton claude par projet (8.1.0)

- Saisi dans « Exécution » du projet ; prioritaire sur le jeton de l'utilisateur, qui lui-même passe avant les
  identifiants du poste (ordre projet > utilisateur > poste).
- Chiffré, supprimé avec le projet, suit un déplacement, n'est jamais transmis aux backends.

## NetworkPolicy des projets

- `networkPolicy.projects.enabled` commande les politiques `<release>-projects` et `<release>-projects-files`,
  indépendamment de `networkPolicy.enabled`.
- Elles refusent toute entrée vers les pods de projet et les compagnons.
- **Non implémenté en v8.0.0** : `networkPolicy.projects.allowSameIdentity` (politique par identité). La clé est retirée
  du chart et du schéma.

## Changements de comportement à connaître

- **Page Backends** (option B, décision B1) : la page Backends admin n'édite plus que les backends de l'identité
  (`users/<id>/backends.json`, converti depuis `backends.yaml`). L'éditeur des backends plateforme n'existe plus dans l'interface : **régression assumée**.
- **Liens** : les adresses `/files/_admin/…` et leurs variantes (`/files/<catégorie>-<projet>/…`) répondent `404` ;
  utiliser la forme `/files/<identité>/<catégorie>/<projet>/…`.
- **Approbations** : à refaire pour les projets de l'ancien espace admin.
- **État d'interface** : la sélection, la carte rafraîchie et l'équipe sont propres à chaque navigateur (cookie
  `cl_client`) ; la fenêtre native est son propre client. Deux onglets d'un même navigateur partagent leur sélection.

## Pièges relevés à l'installation (claude-prod)

- **GitHub App — permission e-mail** : la permission « Email addresses » doit être en **Read-only** (sinon l'identité
  de la connexion n'est pas complète). À vérifier dans Settings › Developer settings › GitHub Apps.
- **Dossier de données** : propriétaire **1000:1000** (uid du launcher dans le chart), sinon l'écriture échoue au démarrage.
- **Volume MooseFS statique** : `storageClassName: ""` et `volumeAttributes.mfsSubDir` renseigné. Sans cela, le compagnon
  de fichiers reste en `FailedAttachVolume`.
- **Backend k8s d'un utilisateur** : kubeconfig obligatoire, plus `namespace` et `pvc` (PVC RWX **créé par
  l'utilisateur**, le launcher ne le crée pas). Détail : `contracts/user-backends.md` §4 et §4 bis.
- **Réseaux privés** (v8.1.1) : `users.allowPrivateNetworks` ou la case « Réseaux privés » du compte, à décider
  explicitement (`contracts/accounts.md` §10).

## Points ouverts

- **Réserve connue** : `migrate --check` n'a été répété que sur une copie structurelle de PROD (accepté en l'état par
  l'utilisateur). Pas encore de répétition sur la copie réelle (snapshot, `users/`, `backends.yaml`).
- Constats d'audit LOT-1 (TOCTOU mineurs, non bloquants) : `security-lot1.md`.
- Flake #225 / #382 (test instable, non corrigé en 8.1.1).
- `confirm()` natifs restants (Réglages `settings.js`, éditeur YAML `app.js`).
- Message « verrou tenu ailleurs » trompeur quand l'écriture échoue en `EACCES`.
