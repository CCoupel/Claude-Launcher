# Passage à la v8

> Versions : **8.0.0** (règle unique, isolation par identité) puis **8.1.0** (comptes, inscription, limites, coffre chiffré,
> jeton claude par projet, état d'interface par navigateur). Changements complets : [`CHANGELOG.md`](../CHANGELOG.md)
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
   mener, `2` = bloquant ; sortie `--json` possible). Il ne lit ni `config.conf`, ni les réglages, ni `env.yaml`.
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

## Copie d'un projet 7.2.0 → 8.1.0 en parallèle

Quand la 8.1.0 tourne **à côté** de la 7.2.0 (racines distinctes), les projets passent **un à un** avec
`claude-launcher-ng2 migrate copy-project`. La source n'est jamais modifiée (lecture seule).

```bash
# 1. à blanc (par défaut) : liste ce qui serait copié, n'écrit rien
claude-launcher-ng2 migrate copy-project --from <racine 7.2.0> --project <catégorie>/<projet> \
  --to <racine 8.1.0> --identity <github-ID|local-admin> --namespace <ns 7.2.0>
# 2. copie réelle (projet FERMÉ côté 7.2.0), en root sur le stockage : chown 2000:2000 par défaut
claude-launcher-ng2 migrate copy-project … --apply
```

- Refuse si le projet tourne côté 7.2.0 (pod via `kubectl -n <ns>`, conteneur `podman`/`docker` du PATH) ; sans
  aucun détecteur utilisable, `--apply` exige `--assume-stopped` (l'opérateur en répond).
- Copie le dossier du projet (droits, liens, dates conservés) vers `<identité>/PROJETS/<cat>/<projet>`, puis
  l'historique `.claude/projects/<chemin encodé ancien>` renommé vers `<chemin encodé /space/PROJETS/<cat>/<projet>>`
  (`--old-path` ajoute un autre chemin réel vu par claude), puis `git worktree repair`.
- **Ne copie jamais** : jetons, `.credentials.json` (écarté partout), coffre, `settings.json` global, `config.conf`,
  `env.yaml`, `projects.json`, `trust.json` (hors du dossier du projet, jamais lus). Le jeton claude se ressaisit par
  projet dans la 8.1.0.
- Segments `^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`, profondeur exactement 2 (catégorie imbriquée : l'aplatir d'abord).
- Idempotent : une cible déjà copiée par l'outil (marque `<identité>/.copie-v8/`) est resynchronisée sans rien supprimer ;
  une cible existante créée autrement est refusée. Ne pas relancer après usage du projet dans la 8.1.0.
- Le rapport liste les fichiers `.claude/` qui citent l'ancienne racine (à corriger à la main). Codes : 0 ok, 2 refus,
  3 erreur d'E/S, 64 usage.
- **Retour arrière** : supprimer le dossier cible (et sa marque dans `<identité>/.copie-v8/`, l'historique renommé) ;
  rouvrir le projet côté 7.2.0.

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
  (`users/<id>/backends.yaml`). L'éditeur des backends plateforme n'existe plus dans l'interface : **régression assumée**.
- **Liens** : les adresses `/files/_admin/…` et leurs variantes (`/files/<catégorie>-<projet>/…`) répondent `404` ;
  utiliser la forme `/files/<identité>/<catégorie>/<projet>/…`.
- **Approbations** : à refaire pour les projets de l'ancien espace admin.
- **État d'interface** : la sélection, la carte rafraîchie et l'équipe sont propres à chaque navigateur (cookie
  `cl_client`) ; la fenêtre native est son propre client. Deux onglets d'un même navigateur partagent leur sélection.

## Points ouverts

- **Réserve connue** : `migrate --check` n'a été répété que sur une copie structurelle de PROD (accepté en l'état par
  l'utilisateur). Pas encore de répétition sur la copie réelle (snapshot, `users/`, `backends.yaml`).
- Constats d'audit LOT-1 (TOCTOU mineurs, non bloquants) : `security-lot1.md`.
