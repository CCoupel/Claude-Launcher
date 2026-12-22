# ADR 0003 — Règle unique : une pile de gestion de projet, une identité, une arborescence

**Statut** : accepté (2026-12-10, GATE 2 v8.0.0, décisions Q1 à Q4 et P1 à P5)
**Révisé par** : ADR 0004 (accepté, GATE 2 v8.2.4 du 2026-12-22, #438) pour la décision 6 (uid 2000 devient le défaut, chaque identité choisit le sien).
**Périmètre** : v8.0.0 (#295 à #301, #262, #316, #381 ; absorbe #288, #289) ; contrat `contracts/v8-regle-unique.md`.
**Remplace** : `user-backends.md` §1 H1 « l'espace de l'admin = la racine actuelle, inchangée » (v7.1.0). **Complète** :
ADR 0002 (compagnon de fichiers), dont le repli « moteur ancien » est retiré.

## Contexte

Depuis la v7.1.0, le launcher a **deux piles** de gestion de projet :

- **l'admin** (`App`, `core/projects.go`, `launch.go`, `ctr*.go`, `k8s.go`/`placePod`) : un projet est un **dossier de la
  racine** MooseFS, lu et écrit directement par le processus du launcher. Les objets s'appellent `<cat>-<proj>` et
  l'annotation `cl.project` porte le chemin. Le `.claude` est commun, les pods tournent en root et l'uid est 1000 ;
- **l'utilisateur** (`userSpace`, `core/user*.go`) : un projet est un **objet de son backend** (`cl.user`), et le
  launcher ne lit jamais son stockage. Le compagnon de fichiers est réservé à cette pile (v7.2.0). Le constructeur est
  en liste blanche et l'uid est 2000.

Conséquences constatées :

- l'admin et un utilisateur sur un même stockage voient les mêmes dossiers, chacun par sa pile, sans lien (#316) ;
- les règles et les corrections divergent : jeton GitHub en clair chez l'admin (#288), options par projet absentes
  (#289) ;
- **aucun compagnon en PROD** : la boucle de réconciliation ne démarre que dans l'espace d'un utilisateur, et la PROD
  n'a qu'un admin (#381).

L'utilisateur a fixé la règle : **un admin est un utilisateur avec des droits de gestion du serveur en plus ; la gestion
de projet est identique, avec un code mutualisé** (2026-11-30, rappelée le 2026-12-10).

## Décision

1. **Une seule pile** : celle de l'utilisateur v7.2.0 (identité, objets labellisés, constructeur en liste blanche,
   compagnon). La pile admin est retirée comme source de projets. L'application ne garde que la coque : fenêtre native,
   hub, serveur web et méthodes « serveur ».
2. **Identité `<auth>-<id>`** pour tous : `github-<id>`, `local-admin` (compte local et ancien espace admin),
   `local-<utilisateur>` (poste). `_admin` est supprimé. Les droits admin sont des **capacités** qui autorisent des
   champs ou des méthodes, jamais une autre implémentation.
3. **Arborescence** `<stockage>/<identité>/PROJETS/<cat>/<proj>` et `<stockage>/<identité>/.claude` (Q1) : un dossier
   d'identité a la forme de la racine v7, un niveau plus bas. Le `.claude` est par identité.
4. **Un seul chemin de fichiers** :
   - le compagnon pour les backends conteneur, toutes identités, dont `/files`, le déplacement et la lecture des cartes ;
   - un **adaptateur local**, derrière la même interface et avec les mêmes gardes, pour le backend LOCAL (`host`, mode
     poste seulement).
   - Aucune lecture directe de la racine en mode serveur.
5. **`/space` dans tous les conteneurs** (Q3) ; `host` garde le chemin réel.
6. **uid 2000 pour toutes les identités** en mode serveur (Q2), avec `chown -R` à la migration. **[Révisé par l'ADR 0004]** : 2000 devient le défaut ; chaque identité peut choisir son uid dans Mes paramètres. Le pod launcher et le hub
   passent en 2000.
7. **Ancien format non lu** ; migration **manuelle et documentée**, vérifiée à blanc par `migrate --check` et répétée en
   QUALIF sur une copie sans identifiants (Q4). Les projets de l'ancien espace admin vont à `local-admin` (P1).
8. **Repli « moteur ancien » du compagnon supprimé** (P5) : docker ≥ 26 / podman ≥ 5 exigés.
9. **Launcher natif** sur la même pile, en deux configurations : A, dossier d'identité ; B, stockage + `IDENTITY`. Le hub
   de la racine partagée tourne en mode B, avec `IDENTITY=local-admin`, sous uid 2000.

## Options écartées

| Option | Pourquoi écartée |
|---|---|
| **Lecture commune** (une découverte qui lit les deux formats, v7.1 LOT-5, analyse option b) | garde deux piles et deux uid ; ne résout ni #381 ni la divergence du code ; refusée au profit de la règle unique (2026-12-01) |
| **Convergence progressive** (nouveaux objets admin au format commun, ancien format lu indéfiniment, révision 1) | deux formats à maintenir sans fin ; l'utilisateur a décidé « ancien format non lu » (révision 2) |
| **Correctif minimal #381** en 7.2.1 (boucle et état du compagnon pour l'admin, E/S admin directes) | contraire à l'exigence « code mutualisé » ; milestone v7.2.1 abandonné (2026-12-10) |
| **`<identité>/<cat>/<proj>` avec masquage de `.claude`** dans le compagnon (Q1-B) | garde fondée sur une superposition de montages, à auditer ; la forme « racine d'identité » réutilise le sous-chemin éprouvé de la 7.2.0 |
| **uid 1000 pour `local-admin`** sans `chown` (Q2, recommandation du planner) | refusé par l'utilisateur : uid uniforme ; le coût (bascule du hub et du pod launcher) est accepté |
| **Chemin réel dans les conteneurs** (Q3-B) | deux formes de chemin dans le constructeur ; l'historique est renommé à la migration de toute façon |
| **Outil de migration qui déplace** | les pièges (worktrees, historiques, chemins absolus) se repèrent mieux par un relevé que par un automate ; la PROD est sur un stockage partagé avec le hub |
| **Repli moteur ancien limité à un volume mono-identité** (P5, recommandation du planner) | refusé par l'utilisateur : plus aucun montage du volume entier |

## Conséquences

- **Positives** :
  - un seul code à corriger, tester et auditer ;
  - isolation par identité, y compris pour l'admin, et par stockage (#316) ;
  - #381 résolu par construction (réconciliation pour toutes les identités) ;
  - #288 et #289 obtenus sans code dédié ;
  - `/files` sert les projets arrêtés ;
  - plus de pod admin en root.
- **Négatives et risques** :
  - **[BREAKING]** majeur. Les objets sont recréés : sessions tmux et installations des conteneurs perdues, `env.yaml`
    rejoué. Les approbations sont perdues (P3) ; `/files/_admin` répond 404 (P4) ; `volumes:` n'est plus lu ; les
    backends docker/podman anciens n'ont plus de compagnon (P5).
  - **Migration de la PROD** sur un stockage partagé avec le hub. Il faut fermer toutes les sessions, arrêter le hub,
    prendre un instantané, faire les déplacements et le `chown -R` des 13 projets, puis relancer le hub sous uid 2000.
    La migration est répétée en QUALIF au préalable, avec un retour arrière testé.
  - L'admin connecté par GitHub ne voit plus les projets historiques, qui sont rangés sous `local-admin` (P1). Le
    rattachement est manuel et documenté.
  - Performance : lecture des cartes et `/files` par exec. Scope `perf` avec des seuils, mesuré en QUALIF.
  - Le mode poste n'authentifie pas l'identité : elle range et isole, elle n'est pas une frontière de sécurité. C'est
    documenté.
