# Contrat — onglet « Projet » et suppression d'un projet (v7.1.1, LOT-5)

> Issues **#343** (onglet dédié « Projet ») et **#344** (suppression d'un projet). Décisions de l'utilisateur au GATE
> LOT-4 (2026-12-04) :
> - Q1 : vérification git sur le **dernier état connu, sans réseau ni jeton** ;
> - Q2 : un projet d'utilisateur arrêté se vérifie par un démarrage **« fichiers seulement »** sur clic ;
> - Q3 : livré en **LOT-5 de v7.1.1** ;
> - Q4 : **admin et utilisateur**. Règle : « un admin est un utilisateur avec des droits de gestion supérieurs de
>   l'application ; ce que fait un utilisateur, l'admin peut le faire » ;
> - la suppression se fait **depuis la page de configuration du projet**, jamais depuis le menu contextuel.
>
> Références : `user-backends.md` §4 (stockage), §5 (actions, disparition), §5 bis (démarrage « fichiers seulement »),
> §6 bis (approbation), §11 (méthodes web) ; `auth.md` §4 (classes) et §5 (audit).

## 1. Onglet « 📁 Projet » (#343)

- Troisième **espace** de la fenêtre de réglages, à côté de « 👤 Mes paramètres » et « 🛡 Administration » (même
  barre d'onglets, `#285` M1 A). Libellé : `📁 <nom du projet>`. Il est présent **seulement si un projet est
  sélectionné**, pour l'admin comme pour l'utilisateur. Il est ouvert par « ⚙ Réglages du projet… » du menu
  contextuel.
- La rubrique « PROJET SÉLECTIONNÉ » de « Mes paramètres » est **retirée**. Toutes les pages du projet passent dans cet
  onglet, sans changement de champ ni de règle ; la disposition est celle de la maquette M1 retenue :
  - affichage : couleur, mise en page des panes ;
  - exécution : **backend (admin ; remplace « Changer de backend… » du menu)**, image, backend préféré, options du pod
    ou du conteneur, utilisateur ;
  - état du conteneur et « Démarrer (fichiers seulement) » (`user-backends.md` §5 bis) ;
  - environnement : approbation du dépôt, `env.yaml` du projet, aperçu fusionné ; **bouton « Éditer en YAML » (admin ;
    remplace l'entrée du menu)** ;
  - **« Supprimer le projet »** (§2), seul point d'entrée de la suppression.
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

### 2.1 Méthodes (classe « Projets et backends », `auth.md` §4 ; jamais R1)

| Méthode | Arguments | Réponse |
|---|---|---|
| `projectDeleteInfo` | `{path, start?: "files"}` | `{state, session, kind, storage, git, keep[], remove[], token}` |
| `projectDelete` | `{path, token, deleteStorage: bool, acceptUnverified: bool, confirmName?: string}` | job à étapes `{ok, steps[], msg}` |

- **Autorisation** :
  - un projet de **son propre espace** seulement : l'utilisateur ses objets `cl.user` = son uid (contrôle avant toute
    commande, `owned`) ; l'admin ses projets (dossiers de `GITHUB_DIR(S)` et objets de ses backends) ;
  - **l'admin ne supprime jamais le projet d'un autre utilisateur** par ces méthodes : refus « projet introuvable »
    (son espace ne voit pas les objets des autres) ;
  - un pouvoir de l'admin sur les projets des utilisateurs relèverait d'une **méthode R1 distincte**, **non
    livrée** (proposition notée au §5).
- `projectDeleteInfo` est une **lecture** : elle n'a aucun effet, sauf le démarrage « fichiers seulement » demandé par
  `start: "files"`, sur clic explicite (Q2).
- `projectDelete` exige le `token` de la dernière `projectDeleteInfo` : à usage unique, valable 5 min, lié à
  (identité, projet, empreinte du résultat git, `kind`). Jeton absent, expiré, rejoué ou d'un autre projet → refus
  « vérifie à nouveau le projet ».
- La méthode existante `projectDelete` (utilisateur : suppression d'office du dossier, démarrage complet) est
  **remplacée** par celle-ci.

### 2.2 Préconditions

- **Session** : une session tmux ou claude du projet existe (projet ouvert, onglet attaché, session détachée) → refus
  « Ferme le projet avant de le supprimer ». Rien n'est fermé d'office.
- **Opération en cours** : déplacement, recréation, création ou mise à niveau du projet (verrous existants) → refus
  nommé.
- **Projet d'utilisateur arrêté** : la vérification exige un conteneur en marche.
  - `projectDeleteInfo` rend `state: "stopped"`, `git.checked: false`, `git.reason: "arrêté"` ;
  - la page propose « Démarrer (fichiers seulement) pour vérifier » (`start: "files"`, §5 bis) ;
  - **jamais de démarrage complet**.
- **Projet de l'admin** : la vérification se fait sur le hub (dossier du projet lisible), sans démarrer de conteneur.

### 2.3 Vérification « tout est poussé » — dernier état connu (Q1)

**Aucun réseau, aucun jeton.** Commandes fixes, sans shell construit avec des noms, dans le dossier du projet :

| Mesure | Commande | Rendu |
|---|---|---|
| fichiers modifiés ou non suivis | `git status --porcelain=v1 --untracked-files=normal --no-renames` | `dirty` (20 noms au plus) et `dirtyCount`, `untrackedCount` |
| branches en avance ou sans suivi | `git for-each-ref --format=%(refname:short)%09%(upstream:short)%09%(upstream:track) refs/heads` | `unpushed[{branch, ahead}]`, `noUpstream[branch]` |
| stash | `git stash list` (nombre de lignes) | `stash` |
| remote | `git remote` | `remote`: `ok` / `none` |
| date du dernier fetch | date de modification de `.git/FETCH_HEAD` (absent → `null`) | `fetchedAt` |

- **Où** :
  - projet d'utilisateur : exec dans son conteneur, **sous l'uid** ;
  - projet de l'admin : sur le hub, sous l'identité du launcher.
  - Dans les deux cas : délai de 30 s, sortie de 64 Kio au plus.
- **Durcissement de git** (le dépôt est du contenu non fiable) :
  - variables `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_TERMINAL_PROMPT=0`, `GIT_OPTIONAL_LOCKS=0` ;
  - options `-c core.fsmonitor=false -c core.hooksPath=/dev/null -c core.untrackedCache=false` ;
  - avant tout appel, la configuration du dépôt (`.git/config`, lue comme un fichier, sans `include`) est inspectée.
    Une clé qui exécute une commande (`filter.*.clean|smudge|process`, `core.fsmonitor`, `diff.*.textconv`,
    `core.sshCommand`, `include.*`, `includeIf.*`) donne `checked: false`, raison « configuration git du dépôt
    exécutable ».
  - Cela compte surtout **sur le hub** : un `git status` y exécuterait sinon une commande choisie par le contenu du
    projet.
- **Résultat** :
  - `clean` = `checked` et rien à signaler ;
  - toute réponse affiche **toujours** « comparaison avec le dernier état connu du remote (dernier fetch : <date> ou
    « jamais ») : un push fait ailleurs ou un remote changé depuis n'est pas vu » (Q1).
- **Vérification impossible** (`checked: false`, avec sa raison) :
  - projet arrêté (utilisateur, avant le démarrage « fichiers seulement ») ;
  - dossier sans `.git` (« pas un dépôt git ») ;
  - git absent de l'image (mode « fichiers seulement » sans outils) ;
  - délai dépassé ;
  - configuration exécutable ;
  - dossier absent.

### 2.4 Validation (page « Supprimer le projet »)

| Cas | Validation exigée |
|---|---|
| `clean` | case « Je confirme la suppression » |
| non poussé (`dirty`, `unpushed`, `noUpstream`, `stash`, `remote: none`) | détail affiché + `acceptUnverified: true` (« Je supprime malgré ce qui n'est pas poussé ») |
| vérification impossible | raison affichée + `acceptUnverified: true` |
| `deleteStorage: true` **et** (non poussé **ou** impossible) | en plus, `confirmName` = nom exact du projet |

- La page liste **ce qui est supprimé** et **ce qui est conservé** (règle `DECISIONS.md` project_menu : la confirmation
  liste ce qui sera nettoyé).
- `deleteStorage` est **non coché par défaut**.

### 2.5 Ce qui est supprimé

| Élément | Projet d'utilisateur (k8s / docker / podman) | Projet de l'admin |
|---|---|---|
| objet d'exécution | StatefulSet (`--wait`, pods compris) / conteneur (`stop`, `rm` **sans `-v`**) | conteneur ou StatefulSet du projet sur son backend (`RemoveProject`), aucun pour `host` |
| dossier du projet, **si `deleteStorage`** | `/space/PROJETS/<cat>/<proj>`, par exec **sous l'uid**, jamais `sudo` | `<racine GITHUB_DIR(S)>/<cat>/<proj>` sur le hub |
| entrées du launcher | trace (`traces.json`), caches, verrous, état des cartes | affectation `projects.json`, couleur et mise en page du projet, entrée `trust.json`, dossier d'attention, état des cartes |
| état et approbation dans le projet | `cl.meta` (avec l'objet) ; `state.json`, `trust.json`, marqueurs (avec le dossier) | avec le dossier |
| **jamais supprimé** | PVC / volume (règle n°2), `.claude` du backend (historique des sessions claude), coffre et jetons | racine `GITHUB_DIR(S)`, autres projets, `.claude` |

- **Stockage conservé** (`deleteStorage: false`) : le dossier reste. Recréer un projet du même nom le réutilise (règle
  « orphelin » de `user-backends.md` §5). La page le dit.
- **Garde du dossier** (avant tout `rm`) :
  - chemin construit par le launcher, jamais reçu du client ;
  - `realpath` égal **exactement** au chemin attendu ;
  - ni le dossier ni un de ses parents sous la racine n'est un lien ;
  - nom validé (`ValidUserProjectName`, ou les règles de nom des projets de l'admin) ;
  - `rm -rf --one-file-system --` (utilisateur, exec) ou suppression récursive sans suivre les liens (admin, hub) ;
  - refus nommé si une condition manque, et rien n'est supprimé.
  - **Admin** : refus aussi si le dossier est la racine, contient une racine `GITHUB_DIRS`, ou est le dossier du
    launcher lui-même.

### 2.6 Ordre, échec partiel, reprise

1. Verrou par projet (le même que déplacer et recréer).
2. Re-vérification : jeton, empreinte git recalculée (un changement depuis l'affichage → refus « l'état du projet a
   changé : vérifie à nouveau »), absence de session.
3. Si `deleteStorage` : garde du dossier, puis suppression du dossier.
4. Objet d'exécution.
5. Entrées du launcher.
6. Audit.

- Un échec à l'étape 3 **arrête** la suite : l'objet est gardé, et l'erreur nommée dit ce qui reste.
- Un échec à l'étape 4 laisse un projet « introuvable » ou en erreur, avec « Purger » disponible (§5 « Disparition »).
- **Relancer** « Supprimer » est sûr : les étapes déjà faites sont sautées (dossier absent, objet absent). Ce qui
  manque est signalé, pas une erreur.
- Progression par étapes (composant de « Déplacer »). L'interface ne propose rien tant que le job n'est pas fini.

### 2.7 Audit (`auth.md` §5)

- Entrée `project.delete` :
  - qui (identité, rôle, source) ;
  - projet (nom, forme de `/files`), backend, `kind` (`user` / `admin`) ;
  - options (`deleteStorage`) ;
  - résumé git (`clean` / `unverified` / `impossible:<raison>`, compteurs) ;
  - étapes réussies, résultat.
  - **Jamais** de nom de fichier, de branche ni de contenu.
- Refus : entrée `project.delete` avec `OK: false` et la raison courte.

## 3. Admin = utilisateur avec des droits de gestion supérieurs (Q4)

- L'onglet Projet et la suppression sont **identiques** dans les deux espaces : mêmes composants, même page, mêmes
  validations. Seuls changent le chemin (§2.5) et le lieu de la vérification git (§2.3).
- L'admin ne gagne **aucun** pouvoir sur les projets d'un autre utilisateur (§2.1).

## 4. Sécurité — règles vérifiables

1. Aucune commande `volume`, `pvc`, `rm -v` (utilisateur) ni `sudo` dans le chemin de suppression (canaris).
2. `rm` jamais exécuté si la garde du dossier échoue (tests : lien vers `/space`, `..`, parent lien, racine, nom piégé).
3. Git durci : un dépôt dont `.git/config` déclare `core.fsmonitor` ou un filtre ne fait exécuter **aucune** commande
   (test avec un faux `fsmonitor` qui écrit un témoin).
4. Jeton à usage unique, lié, 5 min ; rejeu → refus.
5. Aucun jeton GitHub ni claude utilisé ni injecté par la suppression (Q1).
6. Un utilisateur ne voit ni ne supprime le projet d'un autre ; l'admin non plus par ces méthodes.
7. Audit sans contenu.

## 5. Hors périmètre (propositions notées)

- Suppression par l'admin du projet d'un **autre** utilisateur : méthode R1 distincte (« Administration ›
  Utilisateurs »), avec audit renforcé. Non livrée.
- Vérification contre le remote à jour (fetch avec jeton) : écartée (Q1).
- Suppression du PVC ou du volume : jamais (règle n°2).
