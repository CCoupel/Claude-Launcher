# Contrat — onglet « Projet » et suppression d'un projet (v7.1.1, LOT-5)

> **[v8.0.0 — PRÉVAUT]** `contracts/v8-regle-unique.md` remplace toute distinction admin / utilisateur de ce contrat :
> une seule pile pour toutes les identités (`github-<id>`, `local-admin`, `local-<utilisateur>`), l'admin = identité +
> capacités, `_admin` supprimé. « Projet de l'admin : en local » est **retiré** partout (§2.1, §2.3, §2.6) :
> la vérification git, la suppression du dossier et `Ready` passent par le compagnon du backend du projet, pour toute
> identité ; backend LOCAL (`host`, mode poste) : adaptateur local, mêmes gardes (§5.3 du contrat v8). La garde admin
> (projet connu, profondeur `Depth`, `LocalDeleteFS`) est absorbée par l'adaptateur local (profondeur fixe 2).

> Issues **#343** (onglet dédié « Projet ») et **#344** (suppression d'un projet). Décisions de l'utilisateur au GATE
> LOT-4 (2026-12-04) :
> - Q1 : vérification git sur le **dernier état connu, sans réseau ni jeton** ;
> - Q2 (**révisé le 2026-12-04**, GATE LOT-4A, #353) : un projet fermé dont le dossier n'est lisible qu'à travers son
>   conteneur est lu et supprimé dans l'**état interne transitoire « fichiers »** (`user-backends.md` §5 bis), une
>   action à la fois (démarrer → agir → refermer), **sans bouton ni choix** ;
> - **[CHANGED v7.2.0, #363 — décisions du 2026-12-07]** Q2 est remplacé : le dossier d'un projet d'utilisateur est lu,
>   vérifié (git) et supprimé par le **compagnon de fichiers** du backend (`user-backends.md` §4 bis), projet ouvert ou
>   fermé, **sans jamais démarrer le projet**. Ordre : vérification → **objet** → **dossier** → entrées ; plus de
>   « dossier vidé, conservé ». Compagnon ou git indisponible → **refus avant toute suppression** (maquette
>   `v7.2.0/ui/project_delete__compagnon.html`, M2 A) ;
> - Q3 : livré en **LOT-5 de v7.1.1** ;
> - Q4 : **admin et utilisateur**. Règle : « un admin est un utilisateur avec des droits de gestion supérieurs de
>   l'application ; ce que fait un utilisateur, l'admin peut le faire » ;
> - **une seule suppression** (retour de l'utilisateur sur M2, 2026-12-04) : mêmes écrans, mêmes vérifications, même
>   méthode, aucune variante selon le rôle ni selon le backend (`host` compris) ;
> - la suppression se fait **depuis la page de configuration du projet**, jamais depuis le menu contextuel.
>
> Références : `user-backends.md` §4 (stockage), §4 bis (compagnon de fichiers), §5 (actions, disparition),
> §6 bis (approbation), §11 (méthodes web) ; `auth.md` §4 (classes) et §5 (audit).

## 1. Onglet « 📁 Projet » (#343)

- Troisième **espace** de la fenêtre de réglages, à côté de « 👤 Mes paramètres » et « 🛡 Administration » (même
  barre d'onglets, `#285` M1 A). Libellé : `📁 <nom du projet>`. Il est présent **seulement si un projet est
  sélectionné**, pour l'admin comme pour l'utilisateur. Il est ouvert par « ⚙ Réglages du projet… » du menu
  contextuel.
- La rubrique « PROJET SÉLECTIONNÉ » de « Mes paramètres » est **retirée**. Toutes les pages du projet passent dans cet
  onglet, sans changement de règle ; disposition retenue (M1 A) : rail de pages Affichage · Exécution · Environnement,
  comme les deux autres espaces :
  - affichage : couleur, mise en page des panes ;
  - exécution : **backend (affiché, non modifiable pour un projet déjà affecté)**, image, options du pod ou du conteneur,
    utilisateur. **Décision de l'utilisateur (GATE LOT-5, 2026-12-05)** : le changement de backend d'un projet existant est
    **hors périmètre** (aucun transfert de dossier entre backends), pour l'admin comme pour l'utilisateur (même identité et
    mêmes règles pour les projets) : `projectApply` refuse `backend` s'il diffère du backend affecté
    (`{ok:false, field:"backend", msg:"le backend d'un projet existant ne se change pas : crée un nouveau projet sur l'autre
    backend, puis supprime l'ancien"}`). Seule une **première affectation** (projet sans entrée dans `projects.json`) reste
    possible côté admin. « Changer de backend… » du menu n'a donc **pas** de remplaçant ;
  - **pas de champ « Backend préféré »** (décision de l'utilisateur, 2026-12-04) : `prefer` est une clé de l'`env.yaml`
    versionné du dépôt, lue seulement par un poste qui n'a pas encore d'affectation pour ce projet (`ProjectBackend`,
    premier « Ouvrir » après un clone) ; elle n'a aucun effet sur un projet déjà affecté ni sur un projet d'utilisateur
    (créé sur son backend). La clé reste valide (lue, approuvée), modifiable par « Éditer en YAML » (admin) ; le choix
    global est « Backend par défaut » (Défauts) ;
  - état du conteneur (le bouton « Démarrer (fichiers seulement) » est retiré ; depuis v7.2.0 les fichiers d'un projet
    fermé passent par le compagnon, `user-backends.md` §4 bis) ;
  - environnement : approbation du dépôt, `env.yaml` du projet, aperçu fusionné ; **bouton « Éditer en YAML » (admin ;
    remplace l'entrée du menu)** ;
  - **« Supprimer le projet »** (§2), seul point d'entrée de la suppression : **zone repliée en bas de la page
    Environnement** (M2 A), qui se déplie pour vérifier et confirmer.
- **Menu contextuel du projet** (décision de l'utilisateur, 2026-12-04 ; déjà réduit par **#342, LOT-4** — LOT-5 ne
  change que la cible de « Réglages »), **exactement** :
  - normal : Ouvrir · Fermer (grisé si le projet n'est pas ouvert) · ⟳ Rafraîchir · Forcer la fermeture… (grisé sans
    `canForce`) · ⇄ Déplacer / renommer… · ⚙ Réglages (ouvre l'onglet « 📁 Projet ») ;
  - dégradé (projet disparu, backend injoignable) : Ouvrir et Rafraîchir grisés · Purger… ;
  - **retirés** (#342) : « Couleur… », « Environnement du conteneur… », « Changer de backend… », « Éditer env.yaml en
    YAML » (ces deux-là sont dans l'onglet) ; **aucune** entrée « Supprimer » (LOT-5 n'en ajoute pas) ;
  - le raccourci F2 (exécution du projet) reste inchangé.
- Effets, pastilles, enregistrement et bandeau après enregistrement : inchangés (`DECISIONS.md` config_ui).

## 2. Suppression d'un projet (#344)

> **Une seule suppression** pour tout projet, quel que soit le rôle de l'appelant ou le backend du projet. Ce
> paragraphe ne décrit aucune variante : quand un élément n'existe pas pour un projet (ex. pas d'objet d'exécution
> pour un projet `host`), l'étape correspondante est simplement sans objet et la liste « Supprimé » ne le montre pas.

### 2.1 Méthodes (classe « Projets et backends », `auth.md` §4 ; jamais R1)

| Méthode | Arguments | Réponse |
|---|---|---|
| `projectDeleteInfo` | `{path}` | `{ok, state, session, storage, git, keep[], remove[], token, note}` |
| `projectDelete` | `{path, token, deleteStorage: bool, acceptUnverified: bool, confirmName?: string}` | `{ok, steps[], msg?}` |

- **Formes** (précisées à l'implémentation, LOT-5) :
  - `keep[]` et `remove[]` : `{key, label, optional?}` ; `remove` contient `dir` avec `optional: true` (supprimé seulement si
    `deleteStorage`) et `object` seulement si l'objet d'exécution existe ; `note` = mention « dernier état connu du remote » ;
  - `git` : `{checked, reason, dirty[], dirtyCount, untrackedCount, unpushed[{branch, ahead}], noUpstream[], stash, remote, fetchedAt}` ;
    pas de champ `clean` (= `checked` et tous les compteurs à 0, `remote == "ok"`) ; `session: true` → ni `git` ni `token` ;
  - `steps[]` : `{name, ok, skipped?, msg?}`, noms `verification`, `dossier`, `objet`, `entrees` ; un refus : `ok: false` + `msg`.
- **Synchrone** : `projectDelete` rend sa réponse à la fin du travail ; il n'y a pas de progression intermédiaire (l'interface
  affiche l'attente dans la zone jusqu'à la réponse ; **[CHANGED v7.2.0]** la ligne de l'arbre n'affiche plus « ◐ … »).
- Côté code, l'ancien `Space.DeleteProject` devient `Space.DeleteProjectObject` (objet seulement : ni démarrage, ni dossier).
- **Relance** **[CHANGED v7.2.0]** : après un échec sur le **dossier** (objet déjà supprimé), le projet reste dans la
  **trace** et garde sa zone « Supprimer le projet » ; la relance saute l'objet absent et reprend le dossier (§2.6).
  Après un échec sur l'objet, rien d'autre n'a été supprimé : la relance refait tout.

- **Autorisation** : seulement un projet **visible dans l'espace de l'appelant**, selon les droits d'accès existants
  (contrôle avant toute commande). Un projet hors de cet espace donne « projet introuvable ». Aucune autre règle.
- **[CHANGED v7.2.0, #363]** `projectDeleteInfo` lit et vérifie le dossier **par le compagnon de fichiers** du backend
  (`user-backends.md` §4 bis), projet ouvert ou fermé ; elle **ne démarre jamais rien** (l'état transitoire « fichiers »
  est retiré). **[CHANGED v8.0.0]** Toute identité, admin comprise : par le compagnon ; backend LOCAL (`host`) : adaptateur local (v7 : « projet de l'admin : en local »). Classe « Projets et backends ».
- `projectDelete` passe aussi par le compagnon (re-vérification git, suppression du dossier sous l'uid du projet), dans
  l'ordre du §2.6. Sans `deleteStorage`, le compagnon sert à la re-vérification git, puis l'objet est supprimé.
- **`blockKind`** **[NEW LOT-2.3]** : la réponse de blocage porte `blockKind` ∈ `companion` (compagnon indisponible) | `git` (git absent du compagnon) ; l'interface choisit l'écran d'après ce champ, jamais d'après le texte.
- **Compagnon indisponible** (absent, en démarrage, en erreur, backend injoignable) **ou git absent du compagnon**
  (outils standard non installés) : `projectDeleteInfo` répond `{ok:false, msg}` avec la cause nommée, sans `token`, et
  `projectDelete` refuse **avant toute suppression** : « suppression impossible : <cause> — rien n'a été supprimé »
  (M2 A). Il n'existe **pas** de chemin « j'accepte » pour ces causes.
- `projectDelete` exige le `token` de la dernière `projectDeleteInfo` : à usage unique, valable 5 min, lié à
  (identité, projet, empreinte du résultat git). Jeton absent, expiré, rejoué ou d'un autre projet → refus « vérifie
  à nouveau le projet ».
- L'ancienne méthode `projectDelete` (non déclarée, suppression d'office du dossier, démarrage complet) est
  **remplacée** par celle-ci, sous le même nom.

### 2.2 Préconditions

- **Session** : une session tmux ou claude du projet existe (projet ouvert, onglet attaché, session détachée) → refus
  « Ferme le projet avant de le supprimer ». Rien n'est fermé d'office.
- **Opération en cours** : déplacement, recréation, création ou mise à niveau du projet (verrous existants) → refus
  nommé.
- **Compagnon de fichiers prêt et git présent** **[NEW v7.2.0]** (projet d'utilisateur) : sinon refus nommé, rien
  n'est supprimé, boutons « Voir le backend » et « ↻ Vérifier à nouveau ». Au dépliage de la zone, la vérification se
  fait par le compagnon, sans démarrer le projet ; **jamais de démarrage** du projet pour une suppression.
- **Opération de fichiers en cours** sur le projet (écriture d'un réglage) **[NEW v7.2.0]** : verrou par projet,
  refus immédiat « une opération sur les fichiers du projet est en cours ».

### 2.3 Vérification « tout est poussé » — dernier état connu (Q1)

**Aucun réseau, aucun jeton.** Commandes fixes, sans shell construit avec des noms, dans le dossier du projet :

| Mesure | Commande | Rendu |
|---|---|---|
| fichiers modifiés ou non suivis | `git status --porcelain=v1 --untracked-files=normal --no-renames` | `dirty` (20 noms au plus) et `dirtyCount`, `untrackedCount` |
| branches en avance ou sans suivi | `git for-each-ref --format=%(refname:short)%09%(upstream:short)%09%(upstream:track) refs/heads` | `unpushed[{branch, ahead}]`, `noUpstream[branch]` |
| stash | `git stash list` (nombre de lignes) | `stash` |
| remote | `git remote` | `remote`: `ok` / `none` |
| date du dernier fetch | date de modification de `.git/FETCH_HEAD` (absent → `null`) | `fetchedAt` |

- **Où** : projet d'utilisateur, **dans le compagnon de fichiers**, sous l'uid du projet (`user-backends.md` §4 bis) ;
  backend LOCAL (`host`, mode poste) : adaptateur local, mêmes gardes **[CHANGED v8.0.0]**. Délai de 30 s, sortie de 64 Kio au plus.
- **Durcissement de git**, toujours appliqué (le dépôt est du contenu non fiable) :
  - variables `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_TERMINAL_PROMPT=0`, `GIT_OPTIONAL_LOCKS=0` ;
  - options `-c core.fsmonitor=false -c core.hooksPath=/dev/null -c core.untrackedCache=false` ;
  - avant tout appel, la configuration du dépôt (`.git/config`, lue comme un fichier, sans `include`) est inspectée.
    Une clé qui exécute une commande (`filter.*.clean|smudge|process`, `core.fsmonitor`, `diff.*.textconv`,
    `core.sshCommand`, `include.*`, `includeIf.*`) donne `checked: false`, raison « configuration git du dépôt
    exécutable ». Sans cela, un `git status` exécuterait une commande choisie par le contenu du projet.
- **Résultat** :
  - `clean` = `checked` et rien à signaler ;
  - toute réponse affiche **toujours** « comparaison avec le dernier état connu du remote (dernier fetch : <date> ou
    « jamais ») : un push fait ailleurs ou un remote changé depuis n'est pas vu » (Q1).
- **Vérification impossible** (`checked: false`, avec sa raison) :
  - dossier sans `.git` (« pas un dépôt git ») ;
  - délai dépassé ;
  - configuration exécutable ;
  - dossier absent.
- **[CHANGED v7.2.0]** « git absent » et « compagnon indisponible » ne sont **plus** des vérifications impossibles
  acceptables : ce sont des **refus** (§2.1), car git fait partie du jeu d'outils standard du compagnon.

### 2.4 Validation (zone « Supprimer le projet »)

| Cas | Validation exigée |
|---|---|
| `clean` | case « Je confirme la suppression » |
| non poussé (`dirty`, `unpushed`, `noUpstream`, `stash`, `remote: none`) | détail affiché + `acceptUnverified: true` (« Je supprime malgré ce qui n'est pas poussé ») |
| vérification impossible | raison affichée + `acceptUnverified: true` (« Je supprime sans vérification ») |
| **[NEW v7.2.0]** compagnon indisponible ou git absent du compagnon | **aucune** : refus, rien n'est supprimé (§2.1) |
| `deleteStorage: true` **et** (non poussé **ou** impossible) | en plus, `confirmName` = nom exact du projet |

- La zone liste **ce qui est supprimé** et **ce qui est conservé** (règle `DECISIONS.md` project_menu : la
  confirmation liste ce qui sera nettoyé), à partir de `remove[]` et `keep[]`.
- `deleteStorage` est **non coché par défaut**.

### 2.5 Ce qui est supprimé

| Élément | Règle (identique pour tout projet) |
|---|---|
| objet d'exécution, s'il existe | StatefulSet (`--wait`, pods compris) ou conteneur (`stop`, puis `rm` **sans `-v`**) |
| dossier du projet, **seulement si `deleteStorage`** | sous l'identité qui exécute le projet, jamais `sudo` (garde ci-dessous) |
| entrées du launcher pour ce projet, celles qui existent | affectation (`projects.json`), couleur, mise en page, approbation (`trust.json`), trace (`traces.json`), caches, verrous, dossier d'attention, état des cartes ; `cl.meta` part avec l'objet ; `state.json` et marqueurs avec le dossier |
| **jamais supprimé** | PVC ou volume (règle n°2), racine des projets et autres projets, `.claude` (historique des sessions claude), coffre et jetons |

- **Stockage conservé** (`deleteStorage: false`) : le dossier reste. Recréer un projet du même nom le réutilise (règle
  « orphelin » de `user-backends.md` §5). La zone le dit.
- **Garde du dossier** (avant toute suppression) :
  - chemin construit par le launcher, jamais reçu du client ;
  - `realpath` égal **exactement** au chemin attendu ;
  - ni le dossier ni un de ses parents sous la racine des projets n'est un lien ;
  - nom validé par les règles de nom de projet ;
  - **[NEW #361, LOT-6.3]** profondeur imposée : le dossier est exactement `<racine des projets>/<catégorie>/<nom>`
    (deux niveaux sous la racine) ; tout autre chemin est refusé ;
  - refus si le dossier est une racine de projets, en contient une, ou contient un chemin protégé (launcher, configuration, autre projet connu) — message « il contient « <nom> » (launcher, configuration ou autre projet protégé) » ;
  - suppression récursive sans suivre les liens ni changer de système de fichiers, **sous l'uid du projet** : le
    contenu du dossier (dotfiles compris) est supprimé (`find <dossier> -xdev -mindepth 1 -delete`), puis le dossier
    lui-même (`rmdir`). **[CHANGED v7.2.0, #363]** Projet d'utilisateur : la suppression a lieu **dans le compagnon**,
    qui monte `PROJETS/` entier, **après** la suppression de l'objet (§2.6) : le dossier n'est plus un point de montage
    (cause de « Device or resource busy » sur k8s), il est donc **supprimé entièrement**. La règle « dossier vidé,
    conservé (point de montage) » (#361/#362) est **[REMOVED v7.2.0]** ; un `rmdir` en échec est une erreur nommée de
    l'étape `dossier`, avec reprise (§2.6) ;
  - refus nommé si une condition manque, et rien n'est supprimé.

### 2.6 Ordre, échec partiel, reprise

**[CHANGED v7.2.0, #363 — ordre objet → dossier]**

1. Verrou par projet (le même que déplacer et recréer, et que les opérations de fichiers du compagnon).
2. Re-vérification : jeton, **compagnon prêt et git présent** (projet d'utilisateur), empreinte git recalculée (un
   changement depuis l'affichage → refus « l'état du projet a changé : vérifie à nouveau »), absence de session.
   **Rien n'est supprimé avant la fin de cette étape.**
3. Objet d'exécution, s'il existe (le dossier n'est plus monté par le projet).
4. Si `deleteStorage` : garde du dossier, puis suppression **entière** du dossier par le compagnon (toute
   identité) ou par l'adaptateur local (backend `host`) **[CHANGED v8.0.0]**.
5. Entrées du launcher (la trace en dernier).
6. Audit.

- Un échec à l'étape 3 **arrête** la suite : rien d'autre n'est supprimé, l'erreur nommée le dit.
- Un échec à l'étape 4 : l'objet est supprimé, le dossier reste ; la **trace est gardée** (étape 5 non jouée), le
  projet reste listé avec sa zone « Supprimer le projet » et l'erreur nommée.
- **Relancer** « Supprimer » est sûr, y compris **sur une trace** : les étapes déjà faites sont sautées (objet absent,
  dossier absent). La vérification git de la relance porte sur le dossier restant ; un dossier déjà partiellement
  supprimé est signalé tel quel. Ce qui manque est signalé, pas une erreur.
- **Interruption** (compagnon recréé ou redémarré pendant l'étape 4) : même règle que l'échec de l'étape 4 ; la
  recréation attend la fin des opérations en cours (drain, `user-backends.md` §4 bis).
- **Réponse définitive exigée (LOT-2.3, revue M-A)** : « dossier absent » n'est retenu que sur une réponse DÉFINITIVE du
  compagnon (le script de sondage répond `ABSENT` avec le code de sortie 3). Toute autre issue (compagnon injoignable ou
  en recréation, délai, exec refusé, code inattendu) est une **erreur nommée** : l'étape `dossier` échoue, la **trace est
  conservée**, rien n'est purgé, la relance est possible. De même « objet absent » : réponse définitive de l'API (liste
  filtrée par nom vide, `NotFound`), jamais une recherche dans un texte d'erreur (« no such host » n'est pas un objet absent) ;
  toute autre erreur (réseau, autorisation) est une erreur nommée.
- **Preuve de propriété à la reprise (revue M-B)** : avant la suppression de l'objet, le launcher enregistre dans la trace
  l'**identité du dossier** (`dir_id` = `v2:<inode>[:<date de naissance>]`, **sans numéro de périphérique** — instable sur FUSE/MooseFS/NFS/k8s multi-nœuds ; aucun chemin ni contenu ; une trace d'un autre format est refusée, échec fermé). Une reprise sur trace (objet déjà
  absent) ne supprime le dossier que si son identité **égale** celle de la trace ; trace sans identité (jamais supprimée
  par le launcher) ou identité différente → refus nommé « reprise impossible : le dossier n'est pas celui du projet
  supprimé … Dossier conservé : « Purger » n'efface que la trace », rien n'est supprimé, aucun dossier d'un autre utilisateur (volume partagé) n'est jamais touché. « Purger » la
  trace reste possible (le dossier est alors conservé, règle « orphelin »).
- **« Absent » et ancêtres (revue 2)** : le sondage ne répond `ABSENT` que si le plus proche ancêtre existant du chemin est un
  dossier traversable ; un ancêtre non traversable (EACCES) est une erreur nommée, pas « absent ». Le canal d'exécution
  `Run` du compagnon n'admet que le git durci de la vérification (préfixe épinglé, sous-commandes `status`, `rev-parse
  --git-dir`, `for-each-ref`, `stash list`, `remote`) ; les autres lectures ont leur méthode dédiée.
- **Audit sécurité LOT-2 (M1)** : la vérification git ne lit plus la configuration à la main (un scanner à limite de ligne se
  laissait contourner) : le launcher demande à git sa configuration effective, **sans l'exécuter** (`git config --list
  --no-includes -z`, environnement durci), et refuse (refus nommé, `Checked:false`) : toute clé qui peut lancer une
  commande (`filter.*`, `alias.*`, `include*`, `core.fsmonitor|sshCommand|pager|editor|gitProxy|hooksPath|askPass`,
  `diff.*.textconv|command`, `diff.external`, `merge.*.driver`, `*.helper`, `*.program`, `remote.*.vcs`, `*.process`…),
  `extensions.worktreeConfig`, un `.git/commondir` ou `.git/config.worktree` ou `.git/gitdir`, **et toute lecture
  tronquée, trop longue ou en erreur (échec fermé)**. Le pré-scan du fichier est conservé en seconde barrière, lui aussi
  fermé sur erreur.
- **Audit sécurité LOT-2 (M2)** : l'identité du dossier est opposée **dans le même exec** que la suppression : après `cd` +
  `pwd -P` et AVANT `find -delete`, le script compare `stat -c '%i %W' .` à l'identité enregistrée (passée en argument),
  y compris au premier passage ; différente → refus nommé (code 15), rien n'est supprimé (un dossier substitué entre la
  vérification et la suppression n'est jamais vidé).
- **Audit sécurité LOT-2 (mineurs)** : `Run`, `Lstat`, `ReadFile`, `Realpath`, `DirID` du compagnon sont limités au dossier
  du projet exact (`/space/PROJETS/<cat>/<proj>`) et `Run` n'admet que des arguments fixes (liste blanche) ; `ReadFile` refuse
  un lien ; l'annulation d'une création (`discardProject`) vérifie la propriété de l'objet et supprime le dossier par le
  compagnon ; écriture du compagnon : aucun `mkdir -p` avant le contrôle de chaque composant, taille exacte vérifiée avant
  le `mv` (une écriture tronquée n'est jamais validée) ; lecture : le chemin réel est celui lu ; repli de lecture : chemin
  relatif validé, liens refusés.
- **Sortie de `git config --list` (revue de l'audit)** : elle contient TOUJOURS nos quatre `-c` épinglés (`core.fsmonitor=false`,
  `core.hookspath=/dev/null`, `core.untrackedcache=false`, `diff.ignoresubmodules=all`) ; une sortie vide ou sans ces clés est
  une erreur nommée (échec fermé : jamais lue « saine »). Liste noire complétée : `trace2.*` (écrit ou exécute une cible).
- **Limites connues (audit sécurité LOT-2, acceptées)** : (1) lecture : une course entre `realpath` et `head` (même uid, lecture
  seule) ; (2) la vérification git fait deux exec (`config` puis `status`) : la configuration peut changer entre les deux (même
  uid, sans élévation) ; (3) repli de lecture dans le conteneur du projet : le lien n'est testé que sur le dernier composant ;
  (4) annulation d'une création : si la propriété de l'objet ne peut pas être vérifiée (échec momentané), l'objet n'est pas
  retiré et reste orphelin — l'échec est journalisé (« objet orphelin »), pas silencieux.
- **Suppression locale de l'admin (#365, F2/I3)** : `LocalDeleteFS.RemoveAll` revérifie juste avant la suppression (ni lien, ni
  chemin passant par un lien) ; la garde du dossier de l'admin impose la profondeur exacte du projet connu (`Depth`, jamais
  une catégorie entière).
- **Causes nommées de l'échec du dossier (QA Chrome 7.2.0.4)** : le script de suppression du compagnon sort avec 16 (contenu non supprimé : « permission
  refusée ou fichier verrouillé dans ton stockage ») ou 17 (`rmdir` du dossier refusé : « permission refusée sur le dossier parent (catégorie) ou dossier
  non vide — le contenu est supprimé, relance la suppression après avoir corrigé les droits ») ; 14 et 15 inchangés. Jamais « exit status 1 » seul (journal et interface).
- **Windows (CI #365)** : la valeur épinglée de `core.hooksPath` attendue dans `git config --list` est le « fichier nul » du système où git s'exécute (`NUL` sous Windows, `/dev/null` ailleurs) ; la comparaison du chemin réel (`EvalSymlinks`) au chemin du dossier ignore la casse sous Windows.
- **Garde admin (#365, audit m3/m4)** : le dossier doit être un projet CONNU sous une racine configurée (échec fermé sinon) ; `Depth` = sa
  profondeur sous cette racine ; tout autre projet connu situé SOUS le dossier le protège (jamais un dossier qui en contient un autre). `LocalDeleteFS.RemoveAll`
  exige un chemin absolu et nettoyé, jamais une racine, ni un lien, ni un chemin passant par un lien.
- **Limite connue (identité du dossier)** : sur un système de fichiers qui ne donne pas de date de naissance (`%W` = 0, ex. MooseFS), l'identité se réduit à l'inode ; un inode recyclé pour un dossier de même chemin, même uid, sur volume partagé, serait pris pour le même dossier (probabilité très faible, égalité exacte exigée). Remède possible pour une version ultérieure : un témoin posé dans le dossier à la création du projet. Accepté pour ce lot, à l'audit security.
- Suppression du dossier : après les gardes, le compagnon se place dans le dossier (`cd`, `pwd -P` égal au chemin garanti)
  puis supprime son contenu (`find . -xdev -mindepth 1 -delete`) et le dossier (`rmdir`) : un composant du chemin remplacé
  par un lien entre la garde et la suppression n'est pas suivi.
- Progression par étapes (composant de « Déplacer »). L'interface ne propose rien tant que le job n'est pas fini.

### 2.6 bis Arbres et caches après suppression **[NEW #362, LOT-6.3]**

- Après une suppression réussie (espace admin ou utilisateur, même chemin `core.Delete`), le launcher relit l'arbre
  de l'espace concerné **et** l'arbre admin (scan des racines), puis réécrit le cache `desktop-tree.json` sans le
  projet. « Rafraîchir » et une relance du launcher ne font jamais réapparaître le projet (pas de fantôme).
- Un dossier vide (laissé par une suppression de v7.1.1, avant le compagnon) n'est pas listé comme projet dans l'arbre
  admin tant qu'il est vide : il ne contient ni fichier ni `.claude-launcher/` (règle d'affichage, rien n'est écrit
  dans le PVC). Recréer un projet du même nom le réutilise (règle « orphelin »).
- Un cache `desktop-tree.json` qui cite un projet absent au scan suivant est corrigé par ce scan (il ne fait jamais
  foi contre le scan).

### 2.7 Audit (`auth.md` §5)

- Entrée `project.delete` (écrite par la couche web, **commune** à l'espace admin et à l'espace utilisateur) :
  - qui (identité, rôle, source) ;
  - projet (nom, forme de `/files`), backend ;
  - options (`deleteStorage`) ;
  - résumé git (`clean` / `unverified` / `impossible:<raison>`, compteurs) ;
  - étapes réussies, résultat.
  - **Jamais** de nom de fichier, de branche ni de contenu.
- Refus : entrée `project.delete` avec `OK: false` et la raison courte.

## 3. Admin = utilisateur avec des droits de gestion supérieurs (Q4)

- L'onglet Projet et la suppression sont **les mêmes** pour tous : mêmes composants, même zone, mêmes vérifications,
  mêmes validations, même méthode. Aucun texte, champ ni comportement n'est propre à un rôle.
- La seule différence est celle des droits d'accès existants : chacun ne voit, donc ne supprime, que les projets de
  son espace (§2.1).

## 4. Sécurité — règles vérifiables

1. Aucune commande `volume`, `pvc`, `rm -v` ni `sudo` dans le chemin de suppression (canaris).
2. Aucune suppression si la garde du dossier échoue (tests : lien, `..`, parent lien, racine de projets, nom piégé).
3. Git durci : un dépôt dont `.git/config` déclare `core.fsmonitor` ou un filtre ne fait exécuter **aucune** commande
   (test avec un faux `fsmonitor` qui écrit un témoin).
4. Jeton à usage unique, lié, 5 min ; rejeu → refus.
5. Aucun jeton GitHub ni claude utilisé ni injecté par la suppression (Q1).
6. Un projet hors de l'espace de l'appelant n'est ni vu ni supprimé.
7. Audit sans contenu.
8. **[NEW v7.2.0]** Projet d'utilisateur : aucune suppression (objet compris) si le compagnon est indisponible ou si git
   y est absent (test : faux compagnon en erreur, aucune commande `delete`/`rm` émise) ; aucun démarrage du projet par
   `projectDeleteInfo` ni `projectDelete` (aucun `start`, `scale`, `CL_START_MODE`) ; `find`/`rmdir` et git exécutés
   **sous l'uid du projet** dans le compagnon (test de l'`argv` des exec).

## 5. Hors périmètre (propositions notées)

- Suppression par l'admin du projet d'un **autre** utilisateur : méthode R1 distincte (« Administration ›
  Utilisateurs »), avec audit renforcé. Non livrée.
- Vérification contre le remote à jour (fetch avec jeton) : écartée (Q1).
- Suppression du PVC ou du volume : jamais (règle n°2).
