# Contrat — onglet « Projet » et suppression d'un projet (v7.1.1, LOT-5)

> Issues **#343** (onglet dédié « Projet ») et **#344** (suppression d'un projet). Décisions de l'utilisateur au GATE
> LOT-4 (2026-12-04) :
> - Q1 : vérification git sur le **dernier état connu, sans réseau ni jeton** ;
> - Q2 (**révisé le 2026-12-04**, GATE LOT-4A, #353) : un projet fermé dont le dossier n'est lisible qu'à travers son
>   conteneur est lu et supprimé dans l'**état interne transitoire « fichiers »** (`user-backends.md` §5 bis), une
>   action à la fois (démarrer → agir → refermer), **sans bouton ni choix** ;
> - Q3 : livré en **LOT-5 de v7.1.1** ;
> - Q4 : **admin et utilisateur**. Règle : « un admin est un utilisateur avec des droits de gestion supérieurs de
>   l'application ; ce que fait un utilisateur, l'admin peut le faire » ;
> - **une seule suppression** (retour de l'utilisateur sur M2, 2026-12-04) : mêmes écrans, mêmes vérifications, même
>   méthode, aucune variante selon le rôle ni selon le backend (`host` compris) ;
> - la suppression se fait **depuis la page de configuration du projet**, jamais depuis le menu contextuel.
>
> Références : `user-backends.md` §4 (stockage), §5 (actions, disparition), §5 bis (état transitoire « fichiers »),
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
  - état du conteneur (le bouton « Démarrer (fichiers seulement) » est retiré : état interne transitoire,
    `user-backends.md` §5 bis) ;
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
  affiche l'attente « ◐ écriture… » jusqu'à la réponse).
- Côté code, l'ancien `Space.DeleteProject` devient `Space.DeleteProjectObject` (objet seulement : ni démarrage, ni dossier).
- **Relance** après un échec sur l'objet d'exécution : le projet n'est plus listé, la relance répond « projet introuvable » et
  « Purger » nettoie la trace. Une relance après un échec sur le dossier saute les étapes déjà faites.

- **Autorisation** : seulement un projet **visible dans l'espace de l'appelant**, selon les droits d'accès existants
  (contrôle avant toute commande). Un projet hors de cet espace donne « projet introuvable ». Aucune autre règle.
- `projectDeleteInfo` n'est **pas** une simple lecture : sur un projet fermé dont le dossier n'est lisible qu'à travers
  son conteneur, elle fait **une action de lecture** de l'état transitoire « fichiers » (`user-backends.md` §5 bis :
  démarrer → vérifier → refermer ; la ligne affiche « ◐ lecture… ») ; classe « Projets et backends ».
- `projectDelete` sur un tel projet fait **une action d'écriture** : démarrer → re-vérifier → supprimer le dossier si
  demandé → supprimer l'objet, ce qui termine le cycle (la ligne affiche « ◐ écriture… » jusqu'à la disparition du
  projet). Sans `deleteStorage`, le cycle sert à la re-vérification git, puis l'objet est supprimé.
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
- **Dossier lisible seulement à travers un conteneur fermé** : au dépliage de la zone, une action de lecture
  (« ⏳ Lecture des fichiers du projet… », démarrer → vérifier → refermer) ; « ↻ Vérifier à nouveau » en refait une ;
  « Supprimer le projet » fait l'action d'écriture ci-dessus. **Aucun bouton** de démarrage, **jamais de démarrage
  complet**, rien n'est gardé démarré entre la vérification et la suppression : la re-vérification de l'étape 2
  (§2.6) se fait dans le cycle de la suppression.

### 2.3 Vérification « tout est poussé » — dernier état connu (Q1)

**Aucun réseau, aucun jeton.** Commandes fixes, sans shell construit avec des noms, dans le dossier du projet :

| Mesure | Commande | Rendu |
|---|---|---|
| fichiers modifiés ou non suivis | `git status --porcelain=v1 --untracked-files=normal --no-renames` | `dirty` (20 noms au plus) et `dirtyCount`, `untrackedCount` |
| branches en avance ou sans suivi | `git for-each-ref --format=%(refname:short)%09%(upstream:short)%09%(upstream:track) refs/heads` | `unpushed[{branch, ahead}]`, `noUpstream[branch]` |
| stash | `git stash list` (nombre de lignes) | `stash` |
| remote | `git remote` | `remote`: `ok` / `none` |
| date du dernier fetch | date de modification de `.git/FETCH_HEAD` (absent → `null`) | `fetchedAt` |

- **Où** : là où le dossier du projet est lisible, sous l'identité qui exécute le projet. Délai de 30 s, sortie de
  64 Kio au plus.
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
  - état transitoire « fichiers » impossible (refus des gardes du stockage, délai de 120 s, plafond par identité) ;
  - dossier sans `.git` (« pas un dépôt git ») ;
  - git absent (l'état transitoire ne joue pas l'installation des outils) ;
  - délai dépassé ;
  - configuration exécutable ;
  - dossier absent.

### 2.4 Validation (zone « Supprimer le projet »)

| Cas | Validation exigée |
|---|---|
| `clean` | case « Je confirme la suppression » |
| non poussé (`dirty`, `unpushed`, `noUpstream`, `stash`, `remote: none`) | détail affiché + `acceptUnverified: true` (« Je supprime malgré ce qui n'est pas poussé ») |
| vérification impossible | raison affichée + `acceptUnverified: true` (« Je supprime sans vérification ») |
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
  - refus si le dossier est une racine de projets, en contient une, ou contient le launcher ;
  - suppression récursive sans suivre les liens ni changer de système de fichiers : le CONTENU du dossier (dotfiles compris) est supprimé (`find <dossier> -xdev -mindepth 1 -delete`), puis le dossier lui-même (`rmdir`) s'il peut l'être. Sur k8s le dossier du projet est un POINT DE MONTAGE du pod (PVC en `subPath` sur `/space/PROJETS/<cat>/<nom>`) : `rm -rf <dossier>` y échoue en « Device or resource busy » (cause réelle constatée sur QUALIF 7.1.1.22). L'étape « dossier » est réussie quand le dossier est absent OU vide ; un dossier vide laissé par le point de montage reste dans le PVC (gardé, comme le stockage) ; **[CHANGED #361/#362, LOT-6.3 — décision de l'utilisateur 2026-12-06 : le dossier vide est GARDÉ]** l'étape `dossier` le dit : `steps[].msg` = « dossier vidé, conservé (point de montage) » quand le dossier reste vide, y compris quand `rmdir` échoue pour une autre raison (son erreur n'est plus avalée en silence : elle part au journal du launcher) ; un dossier vide sous une racine n'est **jamais** un projet pour les arbres (voir 2.6 bis) ;
  - refus nommé si une condition manque, et rien n'est supprimé.

### 2.6 Ordre, échec partiel, reprise

1. Verrou par projet (le même que déplacer et recréer).
2. Re-vérification : jeton, empreinte git recalculée (un changement depuis l'affichage → refus « l'état du projet a
   changé : vérifie à nouveau »), absence de session.
3. Si `deleteStorage` : garde du dossier, puis suppression du dossier.
4. Objet d'exécution, s'il existe.
5. Entrées du launcher.
6. Audit.

- Un échec à l'étape 3 **arrête** la suite : l'objet est gardé, et l'erreur nommée dit ce qui reste.
- Un échec à l'étape 4 laisse un projet « introuvable » ou en erreur, avec « Purger » disponible (§5 « Disparition »).
- **Relancer** « Supprimer » est sûr : les étapes déjà faites sont sautées (dossier absent, objet absent). Ce qui
  manque est signalé, pas une erreur.
- Progression par étapes (composant de « Déplacer »). L'interface ne propose rien tant que le job n'est pas fini.

### 2.6 bis Arbres et caches après suppression **[NEW #362, LOT-6.3]**

- Après une suppression réussie (espace admin ou utilisateur, même chemin `core.Delete`), le launcher relit l'arbre
  de l'espace concerné **et** l'arbre admin (scan des racines), puis réécrit le cache `desktop-tree.json` sans le
  projet. « Rafraîchir » et une relance du launcher ne font jamais réapparaître le projet (pas de fantôme).
- Le dossier vide gardé (2.5) n'est pas listé comme projet dans l'arbre admin tant qu'il est vide : il ne contient
  ni fichier ni `.claude-launcher/` (règle d'affichage, rien n'est écrit dans le PVC). Recréer un projet du même nom
  le réutilise (règle « orphelin »).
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

## 5. Hors périmètre (propositions notées)

- Suppression par l'admin du projet d'un **autre** utilisateur : méthode R1 distincte (« Administration ›
  Utilisateurs »), avec audit renforcé. Non livrée.
- Vérification contre le remote à jour (fetch avec jeton) : écartée (Q1).
- Suppression du PVC ou du volume : jamais (règle n°2).
