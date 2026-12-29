# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Les changements de contrats (API, schémas) sont suivis à part dans `contracts/CHANGELOG.md`.

## [8.5.0] — non publiée (en développement)

Progression d'ouverture d'un projet en conteneur sous forme de liste à coches (#466). Le détail des changements de
contrats est dans `contracts/CHANGELOG.md` (entrées 20261229).

### Added

- **Liste à coches d'ouverture (#466)** : pendant l'ouverture d'un projet en conteneur, le terminal affiche le plan
  complet, groupé en « Commun » et « Projet ». Chaque groupe liste ses paquets (en colonnes, selon la largeur) et ses
  étapes de setup. Une case passe de `○` (en attente) à `◌` (en cours), puis `✓` (fait) ou `✗` (échec, nommé).
- **Sonde groupée des paquets (#466)** : pendant les phases de paquets, le launcher interroge l'état des paquets une
  fois par tour de lecture (toutes les 3 s), sous l'uid du projet, sans lancer de processus root. Les paquets d'un
  autre gestionnaire que celui de l'image sont masqués.
- **Boîte de création : progression du démarrage (#466)** : l'étape `démarrage` porte `newJob.steps[].items`
  (`{g, k, n, st, note?}`), affichée en liste à coches. Champ additif : sans `items`, la boîte affiche `phase` comme avant.

### Changed

- **Terminal d'ouverture (#466)** : la zone de progression se redessine sur place (séquence `ESC[<n>A`, bornée à la
  zone) et se replie en hauteur sur un petit terminal (80×24 à défaut). Le script de démarrage et `cl.boot` ne changent pas.

## [8.4.0] — non publiée (QUALIF 8.4.0.9)

Release unique regroupant huit lots : routage des pages personnelles d'un admin (#450), œil de visibilité forcée (#455),
modèle et effort par défaut + réglage des teammates en accès web (#451), compteurs « en marche » cohérents (#463), et
quatre corrections de tests et de démarrage (#439, #440, #452, #453).
Les changements de contrats sont détaillés dans `contracts/CHANGELOG.md` (entrées 20261226 à 20261227e).

### Added

- **Modèle et effort par défaut du compte (#451)** : « Mes paramètres › Launcher » (groupe « Claude Code ») et la page
  « Défauts » portent les clés `CLAUDE_MODEL` et `CLAUDE_EFFORT`. L'entrée vide s'affiche « Défaut de Claude Code ».
- **« Défaut de Claude Code » au niveau du projet (#451)** : les réglages d'un projet acceptent aussi cette valeur ; le
  projet n'impose alors rien et suit le réglage du compte.
- **Réglage des teammates en accès web (#451, #250)** : la cellule « modèle · effort » de la carte TEAM se règle depuis le
  navigateur, comme dans la fenêtre native. Le refus « réservé à la fenêtre native » est levé.
  - Tout agent du registre est réglable, même sans template : le compagnon `.claude/agents/<agent>.md` est créé à la volée.
  - Le teamleader se règle aussi quand il est hors registre ; le cdp et les agents hors registre ne le sont pas.
  - La ligne du leader affiche la valeur effective ; le menu indique « masqué par : … » quand le projet impose une valeur.
- **Œil de visibilité forcée (#455)** : sur la ligne d'un teammate, l'œil passe par trois états (cycle normal → forcé visible
  → normal). Un teammate forcé visible n'est jamais masqué, et la coque tmux le marque ◉.
- **Ligne « Hors liste » (#463)** : les projets en marche qui n'ont pas de ligne dans l'arbre sont comptés à part, pour que
  le total en marche égale la somme des lignes.

### Changed

- **Compteurs « en marche » (#463)** : chaque ligne projet de l'arbre porte `running`. Les décomptes par catégorie se font sur
  ce champ, avec le même ensemble que `limits.running`. Aucune rupture : `open` et `stopped` sont inchangés.
- **Pages personnelles d'un admin (#450)** : « Mes paramètres › Launcher » et les autres pages personnelles règlent
  l'identité de l'admin (`space:"me"`), et non la plateforme. La page Plateforme reste distincte et s'appuie sur
  `scope:platform`. Le libellé « Conteneurs » d'un admin désigne son espace.

### Fixed

- **Démarrage (#440)** : le marqueur de propriétaire est écrit dans un fichier temporaire puis renommé ; un échec d'écriture
  de phase est signalé sur stderr.
- **Tests (#439, #452, #453)** : `TestKubeconfigManquant275` n'attend plus 2 min (`-timeout 30m` dans `commands.test`) ;
  `TestCertify246HolderAdmitted` ne dépend plus de l'ordre (mémoire de certification isolée par test) ; procédure de
  validation du lot 1 rendue fiable. Les goldens `cs436` sont régénérés pour le script de démarrage.
- **Teammate forcé visible (#455)** : il n'est plus jamais masqué par le cycle d'inactivité.
- **Données de course (#463)** : `limits.unlisted` est calculé sur une copie (data race sur `limLast`).

### Problèmes connus

- Flakes de la NR hors lot, suivis en issues : #409, #411, #459, #460, #461, #462, #464.
- `TestConf408AuditYAMLIgnoreUneSeuleFois` dépend de l'ordre d'exécution (préexistant, ISSUE REQUISE du lot 4) : il échoue
  parfois à la NR complète.

## [8.3.0] — publié 2026-12-24

Release unique regroupant quatre lots : #444 (uid d'exécution), #445 (backends k8s), #448 (⟳ du projet), #446 (milestones).
Les changements de contrats sont détaillés dans `contracts/CHANGELOG.md` (entrées 20261223 et 20261224).

### Added

- **Carte Milestone en arbre (#446, maquette M1)** : la carte affiche les milestones, puis leurs lots et sous-lots, puis
  les issues par état, dépliables. Le groupe « SANS ÉTAT » (ex-« SANS PHASE ») regroupe les issues sans phase ; « FERMÉE »
  est conservé, et « DONE » est un groupe distinct. Les couleurs des labels viennent de GitHub.
- **Source partagée des milestones (#446)** : un seul relevé par dépôt, utilisé par la carte, la coque tmux et le badge.
  Sur le poste, il est écrit dans `claude-launcher-cache/milestones/<owner>__<repo>.json`. En mode serveur, il est mémorisé
  par compte : deux instances d'un même compte font une seule lecture, et deux comptes restent isolés.
- **Reprise du fichier du panneau en mode serveur (#446, P5)** : le launcher lit, en lecture seule, le fichier de
  milestones écrit par le panneau de l'identité, par l'instantané du compagnon. Il l'ignore s'il est absent, périmé,
  corrompu, de schéma inconnu ou d'un autre dépôt. Sans producteur côté template, ce fichier est sans effet.
- **Délai visible entre deux ⟳ (#448, P6)** : après un ⟳, le bouton et l'entrée de menu sont grisés pendant 30 s, avec le
  décompte (« relu il y a 12 s — à nouveau dans 18 s »). Le délai vaut par projet : un autre projet n'est pas bloqué.

### Changed

- **[BREAKING] Backends k8s propres (#445)** : un backend `k8s` défini par l'utilisateur ou l'administrateur exige désormais
  `namespace` **et** `pvc`, admin compris. `volumes` ne remplace pas `pvc`. Un fichier `backends.json` qui ne respecte pas
  cette règle est refusé **en entier** : aucun backend propre n'est chargé, la plateforme reste disponible, et le message
  nomme le backend et le champ (« backend « <nom> » : <namespace|pvc> obligatoire (backend k8s) — backends propres
  désactivés jusqu'à correction »). Ce refus est audité une fois par cause (`backend.file.refused`).
  **Action requise avant la mise en PROD** : corriger ou supprimer les backends k8s incomplets (voir la note de version).
- **`backends.json` lu une seule fois (#445)** : absent = aucun réglage propre ; illisible ou JSON invalide = erreur nommée
  et démarrage refusé, au lieu d'un repli silencieux.
- **⟳ relit toutes les méta-données du projet (#448)** : conteneur ou pod, instantané git et état git rangé, milestones,
  dernière conversation, connexion claude, réglages d'affichage et état du backend. Chaque étape finit `ok` (relue) ou
  `err` avec la cause et l'heure de la dernière lecture réussie ; une valeur en cache n'est jamais présentée comme `ok`.
  Les étapes `session`, `tpl` et `usage` sont retirées de ce bandeau ; la consommation du compte a son propre bouton.
- **Carte Milestone (#446)** : « SANS PHASE » devient « SANS ÉTAT » ; « FERMÉE » reste « FERMÉE ».

### Fixed

- **uid d'exécution (#444)** : un changement d'uid d'exécution ne recrée plus le compagnon du projet, et les projets pas
  encore migrés restent utilisables. Les opérations d'identité du compagnon s'exécutent sous l'uid réel du compagnon ; un
  uid illisible est refusé par un message nommé, sans repli. Plafond de 3 recréations automatiques du compagnon, sans
  fenêtre de temps : au-delà, l'état passe en erreur « boucle » et le compagnon reste utilisable.
- **Refus de backends.json (#445)** : un refus en bloc ne supprime plus les compagnons des backends propres existants.
  La mention de `volumes` n'apparaît que quand elle est pertinente.
- **⟳ et étapes en erreur (#448)** : une étape en erreur reste affichée avec sa cause et sa date, y compris quand le
  backend est injoignable ; le ⟳ ne peut plus produire d'événement après sa fin.
- **Quota GitHub (#446, #448)** : un délai imposé par GitHub (403/429) est respecté par le ⟳ et par la source partagée,
  et affiché avec l'heure du prochain essai possible.

### Removed

- **`milestones-v2.json` (#446)** : le cache par chemin de projet est lu en repli pendant une version (8.3.x), puis effacé.
- **Étapes `session`, `tpl` et `usage` du ⟳ (#448)**.

## [8.2.4] — publié 2026-12-22

Cette version inclut le contenu prévu pour 8.2.3, non publiée (#429, #430, #432, #433) : la 8.2.3 n'a jamais été livrée, son tag est supprimé.

### Added

- **Compteur de projets par catégorie (#435)** : après le nom de chaque catégorie de la carte des projets, un compteur grisé
  `(ouverts/total)`, par exemple « Perso (2/5) ». Le total compte les sous-catégories et les projets arrêtés. Replier une
  catégorie ou filtrer ne change pas le compteur ; une catégorie vide affiche `(0/0)`. Coque tmux inchangée.
- **Droits des conteneurs (#436)** : l'administrateur ajoute des capacités au conteneur d'un projet, par défaut pour tous
  les comptes (page Comptes, « Droits des conteneurs ») et par compte, en plus du défaut (union). Liste fermée de dix
  capacités, préréglage « Construction d'images (buildah) » pour `sudo buildah` dans la session, seccomp et AppArmor
  configurables. Appliqué au prochain démarrage du conteneur ; `privileged` n'est jamais posé. Sur Kubernetes, le préréglage
  exige un namespace en PSA `privileged`. Voir `ng2/docs/configuration.md` et `ng2/docs/kubernetes.md`.

- **Ressources et utilisateur hérités de Mes paramètres (#438)** : la boîte « Ressources et utilisateur des conteneurs »
  (Mes paramètres › Défauts) règle CPU, mémoire, PIDs, `/dev/shm`, GPU et uid:gid pour tous vos backends. Le projet hérite
  champ par champ ; un champ vide suit l'héritage. L'uid ne se règle jamais par projet (dossier `.claude` partagé). Un projet
  en marche affiche « ⟳ à redémarrer » tant qu'il garde d'anciennes valeurs. Un changement d'uid est migré au démarrage de
  chaque projet (`chown -R --from`, seulement les fichiers de l'ancien uid), reprenable après 15 min. L'uid de `local-admin`
  (hub de la racine partagée) reste celui du chart. Voir `ng2/docs/configuration.md` et `docs/adr/0004-uid-par-identite.md`.

- **Projet sans jeton claude (#429)** : case par projet « Ne pas transmettre de jeton claude », dans la boîte « Connexion
  claude » (onglet Exécution). Le projet ne reçoit alors aucun jeton, et claude propose `/login` (utile pour l'extension
  Chrome, qui exige une connexion claude.ai). Après avoir coché la case, relancez `claude` puis `/login` dans le projet.
  Les identifiants `/login` sont partagés par tous les projets de l'identité.
- **Jeton GitHub propre à un projet (#430)** : un jeton GitHub enregistré pour un projet est prioritaire sur celui de
  l'identité, pour ce projet seulement. Sans effet sur un projet de l'hôte. La boîte « Jeton GitHub » décrit les droits requis :
  - fine-grained : Contents, Issues, Pull requests, Actions en lecture/écriture, Metadata en lecture ; Commit statuses et
    `read:org` facultatifs ;
  - classique : `repo` et `workflow`.

### Changed

- **uid des conteneurs par identité (#438, ADR 0004)** : `users.runAs` du chart devient le défaut de toutes les identités
  (2000:2000), et non plus leur uid commun. Un stockage déjà géré pour un autre uid se migre au prochain démarrage du projet,
  sans `Job` ni intervention. Ne pas rejouer le `migrate-chown` de la migration v7 → v8 sur une identité dont l'uid a changé.
- **Étapes `setup` et `on_start` : une étape = un shell (#437)** : chaque élément est exécuté dans son propre shell
  (`bash -e`, repli `sh -e`), dans le dossier du projet ; les variables ne passent plus d'une étape à la suivante. Une étape
  peut être un objet `{name, run}` (`name` obligatoire, 80 caractères au plus). L'éditeur utilise des blocs « ## nom » ;
  un texte sans `##` forme une seule étape. Les délais `setup_command` et `timeouts.setup` s'appliquent par étape ou à
  l'ensemble, comme avant. Un projet dont les étapes sont toutes des chaînes ne rejoue pas son `setup`.
- **Pastilles d'état des teammates à trois états (#433)** : ○ gris = déclaré, ● plein = spawné, ● vert = actif (même
  source que la v7.2 : `isActive`). Le launcher impose `teammateMode` à `tmux` dans le `settings.json` de claude de chaque
  identité (les autres clés sont conservées). L'effet se voit à la prochaine création de team. Les teammates in-process ne
  passent jamais au vert.

### Fixed

- **Ligne « Données de … » fixe (#432)** : la ligne d'horodatage des consommations reste au-dessus des barres ; les cartes
  ne se décalent plus quand l'état change.

## [8.2.2] — publié 2026-12-19

### Fixed

- **Paquets dont le nom finit par `+` (#426)** : un nom comme `libstdc++` est admis dans `packages` ; les noms terminés par `.`, `_` ou `-` restent refusés.

## [8.2.1] — publié 2026-12-18

### Changed

- **Première installation sans `backends.json` (#421)** : docker et podman présents dans le PATH ne sont plus détectés
  comme backends automatiquement. Seul `host` est disponible ; pour un backend conteneur (docker, podman, k8s), il faut
  le déclarer dans `backends.json`. Règle des backends : tous types, trois états.
- **Carte Projet « géré par template » (#419)** : la carte indique qu'un projet est géré par le template, avec sa version
  quand elle est connue. La carte Team et la carte Projet sont à parité avec l'admin : la team est lue via le compagnon,
  projet ouvert ou non, avec un résultat identique.
- **Instantané du compagnon regroupé (#398)** : les lectures de fichiers d'un projet passent par un seul appel au
  compagnon, mis en cache 60 s par projet et invalidé à chaque écriture. En cas d'échec, le dernier instantané est
  affiché comme périmé (`stale`).
- **Changement d'image d'un projet (#419)** : une confirmation est demandée si la session est ouverte. L'image est lue
  depuis `env.json`. Si le nouveau conteneur ne démarre pas, l'ancienne image est rétablie automatiquement (états
  `image-rolled-back`, ou `image-restore-failed` si le retour arrière échoue).
- **Compagnon recréé une fois à la mise à jour** : le dossier `.claude` de chaque identité est monté en lecture seule
  dans le compagnon (lecture de l'état du jeton Claude, sans jamais exposer son contenu). Chaque compagnon existant est
  recréé une seule fois ; volumes et PVC conservés.
- **Contrats** : `contracts/auth.md`, `contracts/user-backends.md` et `contracts/CHANGELOG.md` mis à jour.

### Fixed

- **Fausse alerte « claude sans jeton » (#416)** : l'absence de jeton n'est plus affirmée tant que le compagnon ne peut
  pas lire `.claude` ; l'état est inconnu, pas « absent ».
- **Bandeau admin (#400)** : le préfixe de l'état personnalisé est corrigé.
- **Backend hôte fantôme en pod (#393)** : un pod sans hôte déclaré n'en reçoit plus d'implicite ; un hôte déclaré
  n'est plus écrasé.
- **Version du template qui vacille (#417)** : l'état admin sur un poste non concerné ne fait plus osciller la version
  affichée.
- **Jeton GitHub (#418)** : l'expiration n'est conclue que sur preuve (réponse 401 de GitHub), contrôlée au plus une
  fois toutes les 30 minutes par valeur. Le libellé indique « non transmis par la plateforme » quand l'information
  manque. Le jeton n'est envoyé qu'à l'API GitHub, jamais journalisé.
- **Sécurité — carte projet** : la carte n'exécute plus git dans un dépôt dont `.git/config` contient des sections ou
  clés pouvant lancer un programme (filtres, fsmonitor, sshCommand, include, worktree…). Dans ce cas, la carte affiche
  seulement la liste des fichiers, sans état git.
- **Carte projet, lien dur (#419)** : un fichier de configuration d'équipe en lien dur vers un autre fichier de `.claude`
  est refusé.

### Notes

- Carte projet : un `.git` fichier (worktree, submodule), un dépôt LFS ou un `includeIf` n'affichent plus la branche ni
  les révisions (liste des fichiers conservée) — échec fermé volontaire.

## [8.2.0] — publié 2026-12-16

### Added

- **Écran fractionné des onglets de projets (#404)** : `Ctrl`+clic (⌘+clic) sur un onglet le met dans un groupe
  encadré, affiché côte à côte : 2 projets côte à côte, 3 = 2 + 1, 4 = 2 × 2 (4 au plus). Les Teamleaders sont exclus.
  Le groupe se défait par « ⧉ Séparer » ; une même Ctrl+clic sur un membre l'en retire. Minimums : 420 px de large et
  8 lignes de terminal par vue. Les séparateurs glissés ne sont pas conservés. Aide : `F1`.

### Changed

- **[BREAKING] Configuration en JSON (#408)** : `backends.yaml` (plateforme et identités), `env.yaml` du launcher et
  de l'utilisateur, `env.yaml` / `env-template.yaml` des projets sont convertis en JSON à la première lecture ; le YAML
  est déplacé en `<nom>.yaml.back_<AAAAMMJJ>`. Le JSON fait foi (un YAML réapparu est ignoré sans message). L'éditeur
  propose « Éditer en JSON ». Retour arrière : `docs/migration-v8.md` (section 8.2.0) ; un launcher 8.1.x ne lit plus
  une racine convertie. Contrat : `contracts/config-json.md`.
- **Compagnon de fichiers relancé automatiquement (#405)** : toute modification d'un backend (ajout, suppression,
  pause, reprise, identifiants, known_hosts, configuration, placement) relance le compagnon de cette identité environ
  2 s après l'écriture, sans clic sur « Recréer ». Le compagnon est créé **dès l'ajout** du backend. Une seule passe
  par identité à la fois ; l'appel de l'utilisateur ne l'attend pas.
- **Placement** : `pod.nodeSelector` et `pod.affinity` entrent dans la définition du compagnon seulement quand ils sont
  renseignés ; un backend existant sans placement garde la même empreinte, donc **aucune recréation en masse** à la
  mise à jour.
- **Changement d'emplacement** : si le compagnon change de site (contexte, namespace, hôte, machines du pool, TLS…),
  l'ancien est supprimé par l'ancienne configuration, puis le compagnon est créé sur le nouveau site. Une machine retirée
  d'un pool voit son compagnon supprimé. Un échec de suppression (ancien site injoignable) est journalisé et n'empêche pas
  la création sur le nouveau site.
- **Erreur en cours** : une modification du backend remet à zéro l'attente entre deux essais ; un compagnon en
  `crashloop` dont la définition change est recréé.
- **Audit** : chaque recréation automatique est journalisée `backend.companion.recreate` avec sa `cause` (et l'ancien
  site, le cas échéant). Détail : `contracts/user-backends.md` §4 bis.

### Limites connues

- Pool : une machine retirée change le site, donc le compagnon est recréé même s'il se trouvait sur une machine conservée.
- Suppression de l'ancien compagnon en échec : le compagnon orphelin n'est plus retenté automatiquement (seul un
  journal d'avertissement le signale).
- Un kubeconfig remplacé dans le coffre par un autre cluster, avec `kubeconfig` inchangé, n'est pas vu comme un changement
  de site : l'ancien compagnon reste en place.
- `known_hosts` supprimé de la plateforme : la relance n'est pas déclenchée.

## [8.1.2] — publié 2026-12-15

### Fixed

- **État de la coque pour l'administrateur (#392)** : sur un hub en pod, l'administrateur reçoit désormais le snapshot
  de **son** espace, complété des champs de la coque, et non plus l'état du poste. Fin de l'alternance de l'arbre et du
  bandeau « backend host injoignable ».

### Limites connues

- Sélection et message du poste non repris pour les autres identités (#392).
- #393 : backend `host` implicite dans un hub en pod (`addImplicitHost` sans garde InCluster).
- #394 : `invalidateSoft` remplace `disc` sur échec de la sonde.
- #395 / #398 : rafales de `kubectl exec` (détail projet k8s, 4 à 5 exec toutes les 3 s) ; durée des sondes non journalisée.
- #396 : le client web applique un évènement `state` sans séquence ; un état ancien peut écraser un récent.
- #397 / #382 : test instable (`TestOuvertureRelitLaConfEditeeExterieurement225`, CI).
- #399 : sonde `k8s` implicite du pod (`get statefulsets`) sur des namespaces non déclarés par l'admin.
- #400 : `personalizeState` probablement inerte (tri des clés de map).
- #401 : le miroir de la coque diffuse `term`, `attention`, `initProposal`, `refresh` et `launch` à tous les flux admin,
  y compris ceux d'une autre identité que le poste (label `security`).
- #402 : data race sur le registre des comptes au démarrage (`AccountRegistry.flush()`).

## [8.1.1] — publié 2026-12-14

Détail des contrats : `contracts/CHANGELOG.md` (entrée `20261214`). Passage : [`docs/migration-v8.md`](docs/migration-v8.md).

### Added

- **Réseaux privés par compte (#387)** : option `allowPrivate` d'un compte, posée par l'admin seul (case « Réseaux
  privés » de Administration › Comptes). Règle effective : `users.allowPrivateNetworks` global **OU** option du compte.
  Un global vrai reste vrai pour tous ; `false` sur un compte n'écrase jamais un global vrai. Loopback, link-local et
  métadonnées restent toujours refusés. Message de refus uniforme, sans oracle. Journal `account.allowPrivate`.

### Fixed

- **Arbre qui perd ses lignes (#388)** : la trace d'un projet est rangée dès sa création (une sonde en échec ne la
  fait plus disparaître) ; si `backends.yaml` est illisible un instant, l'arbre garde la dernière liste valide (audit
  `backends.error`) ; un filet mémoire par identité, plafonné à 1000 entrées, couvre `traces.json` illisible
  (audit `trace.error`) ; la reprise des backends est bornée à 10 min. Une ligne purgée, supprimée ou retirée n'est pas
  ressuscitée.
- **Audit (#388)** : les évènements `backend.*`, `trace.error` et `backends.error` gardent leur nom ; le nom d'une
  méthode venu du client n'est journalisé que s'il est classé (liste fermée de 7 noms), sinon il est normalisé en `unknown`.
- **Éditer en YAML (#389)** : indisponible, le message est propre (plus d'exception) ; un échec de l'éditeur rouvre les Réglages.
- **Confirmations (#390)** : suppression de backend et de pool avec confirmation intégrée à la boîte ; échec d'une
  suppression affiché dans la boîte (plus de `confirm()` natif sur ces actions).

### Limites connues

- Flake #225 / #382 : test instable signalé, non corrigé dans cette version.
- `confirm()` natifs restants : Réglages (`settings.js`, `stText` / `stClose`) et éditeur YAML (`app.js`, « Abandonner »,
  « Recharger », retour aux Réglages, fermeture sans enregistrer).
- Message « verrou tenu ailleurs » trompeur quand l'écriture échoue en `EACCES` : la cause réelle n'est pas nommée
  (`ng2/main.go`, migration du coffre).

## [8.1.0] — publié 2026-12-14

Détail des contrats : `contracts/CHANGELOG.md` (entrée `20261212b`). Passage PROD : [`docs/migration-v8.md`](docs/migration-v8.md).

### Added

- **Comptes et inscription (#261, #278)** : registre `users/registry.json` (états `pending`, `active`, `suspended`,
  `rejected`, `revoked`), comptes `auth.admins` / `auth.users` prioritaires (état et rôle non modifiables), page
  `/access-request`, page Comptes de l'admin (accepter, refuser, suspendre, réactiver, révoquer, effacer une trace).
  Suspension et révocation arrêtent les projets en marche, avec un résultat par projet. Audit `account.*`.
- **Inscription ouverte (option)** : `auth.registration.enabled` (défaut `false`), `auth.registration.maxPending` (20).
  Avec `true`, `--github-user` est omis : tout compte GitHub authentifié franchit oauth2-proxy et le launcher filtre.
- **Limites de projets (#246)** : `users.maxRunningProjects` (5), surcharge par compte, `users.maxProjects` (30)
  compté sur tous les backends. S'appliquent aussi aux admins. Refus `limit-projects` / `limit-running`, compteurs
  dans l'arbre.
- **Coffre chiffré (#279)** : jetons chiffrés `CLV1` (AES-256-GCM) dans tous les modes ; clé maîtresse par Secret
  Kubernetes `<release>-vault-key`, fichier hors racine (hub Linux), DPAPI (exe Windows). `CL_VAULT_KEY_FILE`.
  Migration des jetons en clair au démarrage ; `migrate vault --encrypt|--decrypt`.
- **Jeton claude par projet (#287)** : saisi dans « Exécution » (projet > utilisateur > poste), chiffré, supprimé avec
  le projet, suit un déplacement. Méthodes `projectClaudeTokenStatus`, `projectClaudeTokenSet`, `projectClaudeTokenDelete`.
- **Interface par navigateur (#260)** : cookie `cl_client` ; sélection, carte rafraîchie et équipe tenues par client.
  Deux navigateurs d'une même identité ne s'influencent plus.
- **Création de projet visible (#310)** : démarrage, installation des outils et `git init` affichés pendant la création
  (vérifié, issue fermée).
- **Helm** : `auth.registration.*`, `users.maxRunningProjects`, Secret `<release>-vault-key` (lookup + keep, monté en
  lecture seule), NOTES.txt avec la commande de sauvegarde de la clé.
- **Variables** : `CL_AUTH_REGISTRATION`, `CL_AUTH_MAX_PENDING`, `CL_USERS_MAX_RUNNING_PROJECTS`, `CL_VAULT_KEY_FILE`.

### Changed

- **Identité certifiée** : le PAT GitHub est vérifié par `GET /user` ; l'identité d'une requête vient des listes Helm
  puis du registre. Refus `X-Launcher-Refusal: account-<état>` (remplace `user`), `registry` (503) si le registre est illisible.
- **Clé maîtresse** : jamais recréée en silence quand des jetons chiffrés existent ; `approval.key` jamais régénérée sans clé.
- **Rôle** : tiré des listes Helm ou du registre ; les capacités de l'admin sont inchangées.
- Méthode `userList` remplacée par `accountList`.
- Jeton claude : règle « un seul jeton, global à l'utilisateur » remplacée par l'ordre projet > utilisateur > poste.

### Security

- Jetons au repos chiffrés (AES-256-GCM, AAD = chemin relatif) ; clé hors de la racine des données.
- Identité GitHub certifiée par `GET /user` ; compte inconnu ou inactif refusé (refus fermé).
- kubeconfig et certificats TLS restent en clair (`0600`) : hors périmètre, décision P6.

### Breaking

- Jetons du coffre illisibles par une 8.0.0 : `migrate vault --decrypt` avant tout retour arrière.
- `auth.registration.enabled: true` : tout compte GitHub authentifié atteint le launcher (à décider par environnement ;
  la GitHub App doit admettre « Any account »).

## [8.0.0] — 2026-12-12

### Added

- **Règle unique de gestion de projet (#295, ADR 0003)** : une seule pile pour tous. Identités `github-<id>`,
  `local-admin`, `local-<utilisateur>` ; l'admin est une identité avec des capacités (`server`, `platform-backends`,
  `lan`, `host-path`). Détails : `contracts/v8-regle-unique.md`.
- **Isolation par identité (#295, #316, #381)** : stockage `<identité>/PROJETS/<cat>/<proj>` et `<identité>/.claude`,
  objets `cl-<h8(identité)>-<cat>-<proj>`, compagnon de fichiers pour toutes les identités, réconciliation au démarrage
  du serveur. `trust.json` scellé par projet.
- **Adaptateur local du compagnon (#381)** : backend `host` (mode poste) derrière la même interface fichiers, mêmes gardes.
- **`migrate --check` (#300)** : relevé à blanc de la migration v7 → v8, lecture seule, codes de sortie 0/1/2, sortie
  `--json`. N'ouvre ni `config.conf`, ni `settings`, ni `env.yaml`.
- **Bascule uid 2000 (#295)** : Job `chown` idempotent, avec retour arrière ; `migration.chown` dans le chart.
- **NetworkPolicy des projets (#262)** : politique statique `<release>-projects` (et `-projects-files`) qui refuse
  toute entrée vers les pods de projet et les compagnons. Commandée par `networkPolicy.projects.enabled`, indépendamment
  de `networkPolicy.enabled`. Prérequis : un CNI qui applique les NetworkPolicy.
- **Helm** : `volume.mount: state`, `platformBackend` (`pvc:`, remplace `CL_K8S_VOLUMES`), `networkPolicy.projects`.

### Changed

- **Chemins et uid** : uid 2000 pour toutes les identités en mode serveur ; `/space` dans tous les conteneurs.
- **Admin = utilisateur** : `_admin` supprimé ; les projets de l'ancien espace admin passent sous `local-admin`.
- **Fichiers et cartes** : `/files`, déplacement et lecture des cartes passent par le compagnon ; aucune lecture
  directe de la racine en mode serveur.
- **Interface native (#299)** : les projets du poste sont pilotés par l'instance ; le code natif par chemin est retiré.
- **Contrats** : `contracts/CHANGELOG.md` entrées `20261210c` (V0) et `20261212` (LOT-2).

### Removed

- **`users.enabled` / `CL_USERS_ENABLED`** : une valeur posée fait échouer le rendu Helm ; `CL_USERS_ENABLED=false`
  refuse de démarrer. L'accès reste restreint par `auth.users`.
- **`_admin`** : l'espace admin à part n'existe plus (`/files/_admin/…` répond `404`).
- **Repli « moteur ancien »** du compagnon (`error{kind: engine}`, `claudeVisible`, `backend.companion.fallback`).
- **`volumes:` et `CL_K8S_VOLUMES`** : non lus ; le stockage `path:` (bind) est réservé à la capacité `host-path`.
- **`projects.json`** et `trust.json` commun : non lus.
- **`allowSameIdentity`** : **non implémenté, reporté** (#262) — clé absente du chart et du schéma.

### Breaking

- Ancien format d'objets non lu : les projets de v7 doivent passer par `migrate --check` puis la migration avant la mise
  à jour. Voir [`docs/migration-v8.md`](docs/migration-v8.md).
- **Backends (option B, décision B1)** : la page Backends admin n'édite plus que les backends de l'identité
  (`users/<id>/backends.yaml`). L'éditeur des backends plateforme disparaît de l'interface : **régression assumée**.
  Détail dans `docs/migration-v8.md`.

### Known limitations

- Répétition de `migrate --check` faite sur une copie structurelle seulement (accepté en l'état par l'utilisateur) ;
  pas de répétition sur la copie réelle de PROD (snapshot, `users/`, `backends.yaml`).
- Audit LOT-1 (88/100) : 2 constats TOCTOU mineurs, non bloquants (`security-lot1.md`).

## [7.2.0] — 2026-12-10

### Added

- **Compagnon de fichiers (#363, #371, #372, #373)** : un conteneur permanent par utilisateur × backend (un par pool)
  lit et écrit les fichiers de tous les projets, ouverts ou fermés, et supprime leur dossier. Nom
  `cl-<h8>--files-<backend>`, 512 Mi sur Kubernetes, états `running`, `starting`, `error` (causes nommées),
  `paused`, `absent`. La création d'un projet attend le compagnon 2 min au plus. Détails : README « Compagnon de
  fichiers », `docs/adr/0002-conteneur-compagnon.md`, `contracts/user-backends.md` §4 bis.
- **Pools : volume partagé exigé (#363, BREAKING)** : vérifié par repère à l'enregistrement ; un pool non conforme
  passe `refused`.
- **Suppression par le compagnon (#373)** : ordre objet → dossier → entrées ; trace reprenable ; « Purger la trace »
  conserve le dossier ; refus avant toute action si le compagnon ou git est indisponible.

### Changed

- **Réglages d'un projet fermé** : plus de démarrage du conteneur pour lire ou enregistrer `env.yaml`, la couleur
  ou la mise en page ; tout passe par le compagnon (#372).
- **Mode « fichiers » retiré (#373, #363)** : plus de démarrage « fichiers », de `CL_START_MODE` ni de
  `/etc/cl-files-only`. Nettoyage idempotent des projets restés en mode fichiers au démarrage (arrêt seulement).
- **Suppression Kubernetes** : le dossier du projet est supprimé entièrement (la 7.1.1 le vidait).
- **Masquage des secrets (#365)** : `pass`, `passphrase`, `pat`, `cred`, `echo <secret> |`, options courtes `-u`/`-p`,
  options longues de mot de passe ou de jeton ; caractères invisibles filtrés (U+2028/2029, U+200B–D, U+FEFF…).
- **État du projet (#365)** : la cause d'arrêt est ramenée à 120 puis 60 caractères avant de vider l'équipe.
- **Suppression locale de l'admin (#365)** : revérification juste avant la suppression ; garde de profondeur exacte.

### Fixed

- Audit sécurité LOT-2 : configuration git lue par git lui-même sans exécution (refus des clés qui lancent une
  commande, échec fermé) ; identité du dossier vérifiée dans le même exec que la suppression ; écritures et lectures
  du compagnon limitées au dossier du projet ; taille exacte vérifiée avant `mv`.
- Tests instables : `TestUserProjectDelete344Refus` (#367), `TestCreateSuccesChemins214` (#270).
- Release : étape visible « Build exe Windows » (#368).
- **Corrections de la QA Chrome 7.2.0.4 (#372, #373)** :
  - `env.yaml` illisible (compagnon indisponible) n'est plus pris pour « absent » : réglages verrouillés, enregistrement
    refusé, cause nommée (le compagnon) ; « absent » n'est dit que sur preuve.
  - Le lien « Voir le backend » présélectionne le backend du projet par son nom, y compris depuis la zone « Supprimer ».
  - Échecs d'exécution du compagnon nommés par leur cause (jamais « exit status N » seul).
  - Suppression : codes 16 (contenu non supprimé) et 17 (dossier parent refusé) avec une cause lisible ; libellé neutre
    du code 1 (`kubectl exec` sort aussi en 1) ; les lectures de la suppression (git, `Lstat`, `DirID`, `ReadFile`,
    `Realpath`) traduites en causes nommées, codes 3 et 4 conservés.
- **Windows (#365, #373)** : `core.hooksPath` épinglé vers le fichier nul de Windows (`NUL`) dans la lecture de la
  configuration git ; chemin réel comparé sans distinction de casse. Fixtures de test : séparateurs natifs, racine
  temporaire canonisée (nom court 8.3 résolu).

### Removed

- **Repli des anciennes adresses `/files` (#284)** : `/files/<catégorie>-<projet>/…` (admin) et `/files/<catégorie>/<projet>/…`
  (utilisateur) ne sont plus redirigées en `301` vers `/files/<identité>/<catégorie>/<projet>/…` : elles répondent `404`
  (jamais `403`, rien n'est révélé), query comprise. La forme courante est inchangée, dont le `301` « sans `/` final ».
  Les liens ou signets écrits avec l'ancienne forme doivent être refaits.

### Security

- Limites connues de la suppression, acceptées à l'audit (`contracts/project-delete.md` §2.6, ADR 0002) : course
  lecture/`realpath`, deux exécutions git (configuration puis `status`), lien testé au dernier composant en repli de
  lecture, objet orphelin si `ownerOf` échoue, identité de dossier réduite à l'inode quand `%W` vaut 0 (MooseFS).
- Repli moteur ancien : sur docker < 26 / podman < 5, le volume entier est monté et `.claude` est visible (risque
  accepté par l'utilisateur, 2026-12-07 ; ligne d'état dans la fiche du backend).
- Limites connues du masquage des secrets (README « Masquage des secrets », #365) : sortie monoligne, guillemets
  non fermés masqués jusqu'à la fin de ligne, mots de passe positionnels non détectés ; sur-masquage cosmétique des
  guillemets à espaces et ligne suivante coupée suivis dans **#375** (ouvert).
- **#365 reste ouvert** : son point 24 est à confirmer par l'utilisateur avant la PROD.

### Migration depuis 7.1.1

- Pools à volume local refusés à la mise à jour ([BREAKING]) : inventaire avant la PROD.
- Suppressions interrompues avant la 7.2.0 : dossier restant à retirer à la main, puis « Purger la trace ».
- Détails : README « Passage à la v7.2.0 ».

## [7.1.1] — 2026-12-07

### Migration depuis 7.0.0

La 7.1.0 n'a pas été déployée en PROD : la mise à niveau se fait depuis la 7.0.0 et reprend les points de la
[7.1.0](#710--2026-12-01) (projets en marche à fermer/rouvrir, secrets à faire tourner). Points propres à la 7.1.1 :

- **Bootstrap** : `cl.boot` passe à `6`. Les paquets et le `setup` **communs** s'exécutent avant ceux du **projet**
  (changement d'ordre, voir LOT-6) ; la mise à niveau se fait sans question à la prochaine ouverture.
- **`gh` requis** : `gh` est installé au démarrage des conteneurs d'utilisateur, dans la même passe que `tmux`, `git`,
  `curl` et `sudo` ; absent des dépôts de l'image, il fait refuser le démarrage.
- **`sudo` sans mot de passe** : le conteneur d'utilisateur reçoit `sudo NOPASSWD` (`/etc/sudoers.d/cl-user`). Risque
  accepté explicitement, voir `contracts/user-backends.md`.
- **Droit Kubernetes** : la Role du launcher et celle d'un backend d'utilisateur reçoivent `pods/log` (lecture seule) ;
  sans ce droit, un refus de démarrage reste générique (LOT-4). Le chart le donne au `helm upgrade`.
- **Backend** : le backend d'un projet existant n'est pas modifiable (décision de l'utilisateur, 2026-12-06) ; pour en
  changer, créer un nouveau projet puis supprimer l'ancien (pas de transfert de dossier entre backends).
- **`auth.admins`** : toujours requis en mode serveur (v7.0.0, inchangé).

### Changed — LOT-6 (#351, #335, #336, #361, #362)

- **Création de projet en arrière-plan (#351)** : toutes les sources (`vide`, `modèle`, `git`) sont asynchrones et
  suivies par une progression ; une seule création à la fois par identité. Une session expirée pendant la création
  affiche un message clair (reconnexion) au lieu d'une erreur JSON brute.
- **Progression d'ouverture (#335)** : groupes titrés « Commun » / « Projet », une coche `✓` ou une croix `✗` et la
  durée par phase ; jamais de compteur mêlant setup global et setup projet.
- **Bootstrap `cl.boot` 6 (#335, BREAKING)** : ordre par groupe — paquets communs, setup commun, puis paquets du projet,
  setup du projet. Un setup commun ne voit plus un paquet déclaré seulement par le projet.
- **Cause d'arrêt (#336)** : texte filtré (caractères de contrôle et sens bidi retirés) ; cause Docker relue au journal
  datée ; un état trop long est réduit au lieu d'échouer.
- **Suppression de projet (#361, #362)** : après une suppression, les arbres sont relus et le cache est réécrit ; un
  dossier vide n'est plus pris pour un projet. Sur Kubernetes, le dossier du projet est un point de montage : « supprimer
  le dossier » le **vide** et le dossier vide est conservé.

### Changed — LOT-5 (#343, #344, #353)

- **Onglet « 📁 Projet »** dans la fenêtre de réglages (admin et utilisateur) ; le champ « Backend préféré » est retiré
  de la page (la clé `prefer` de `env.yaml` reste valide, modifiable en YAML pour l'admin).
- **Suppression d'un projet** depuis son onglet : vérification git (sans réseau), confirmation par le nom si le dossier
  est supprimé, puis retrait du StatefulSet et des entrées du launcher.
- **Mode « fichiers » (#353)** : plus de démarrage « fichiers seulement » au choix de l'utilisateur. Lire ou enregistrer
  démarre le projet en interne le temps de l'action, puis le referme (ligne `◐ lecture…` / `◐ écriture…`). Comptez
  10 à 60 s par action sur Kubernetes.

### Changed — LOT-4 (#328)
- Paquets de l'utilisateur : format unique `[gestionnaire:]nom`, fusion commun → template → projet ; `packages_by_manager` obsolète (converti, avertissement).
- `setup` terminé avant « prêt » ; délais réglables par la clé `timeouts` (bornes, défauts 300/300/900 s).
- Environnement du projet transmis au démarrage ; redémarrage `[o/N]` si l'environnement change.
- Détails et limites : README « Paquets, `setup` et délais d'un conteneur » ; `docs/releases/v7.1.1/release-notes.md`.

### ⚠️ Changement de comportement — `run_as` sur un stockage déjà géré

- Un backend dont le stockage est déjà géré (marqueur `.cl-owner`) pour un autre `uid:gid` que celui déclaré est
  **refusé** : le launcher ne fait plus de `chown -R` automatique. Le projet ne démarre pas et le message nomme
  l'uid:gid à reprendre. Remède : déclarer `run_as: {uid, gid}` avec le propriétaire réel, ou changer le propriétaire
  soi-même (`chown -R <uid>:<gid> <dossier>`, puis supprimer `/space/.claude/.cl-owner`). Voir `ng2/docs/backends-utilisateur.md` §4.1.

### Changed
- Démarrage des projets d'utilisateur (#317) : le refus du bootstrap n'est relu qu'après le dernier démarrage (marqueur
  `cl-boot`) ; plus de faux refus, plus d'arrêt d'un conteneur sain.
- Marqueurs du bootstrap (#318) : `ready`, `tools-missing` et `gh-install-tried` vivent dans `/var/lib/claude-launcher`
  (dans le conteneur, hors volume). Les conteneurs d'avant (sans label `cl.boot=2`) sont encore lus à l'ancien chemin.
  Journal de `gh` : `/var/log/cl-gh-install.log`.
- Contrôle de stockage borné (#314) : `find` et `chown -R` sous `timeout` (60 s par défaut, variable
  `CL_FOREIGN_TIMEOUT`). Au dépassement : aucun `chown -R`, ligne « vérification du stockage interrompue » dans le
  journal. Limite : une image sans la commande `timeout` laisse le parcours non borné (ligne nommée au journal).
- Attente de « prêt » annulable (#319), sans attendre la fin du délai de 300 s.
- Balayage des fichiers `.cl-env.*` du hub de plus de 2 min au démarrage et à l'arrêt propre (#315).
- Milestones (#325) : « en cours » seulement avec une échéance ; phases alignées sur le panneau du template v0.7.1.

### Fixed
- Faux refus « stockage non accessible » et arrêts de conteneurs sains au démarrage (#317).
- `chown -R` interrompu : le message dit « propriétaire partiellement modifié » et le marqueur `.cl-owner` n'est pas posé (#314).

## [7.1.0] — 2026-12-01

### ⚠️ Notes de mise à jour — opération obligatoire (incident argv)

Après la mise à jour, **fermez puis rouvrez chaque projet en marche** (ou `tmux kill-server` dans son conteneur, ou recréez
le conteneur). Les sessions créées avant le correctif gardent leurs valeurs dans l'argv du serveur tmux, lisible par tout
processus du même hôte ou de la même collecte. Un bandeau prévient à la réouverture d'une session ancienne.

Migration de la release 7.1.0 (à faire dans l'ordre) :
- **Projets utilisateur** : fermer puis rouvrir chaque projet en marche (le script de démarrage est mis à jour à l'ouverture, marqueur `cl.boot`).
- **Docker et podman** : recréer le conteneur des projets en marche.
- **Jeton claude** : régénérer `claude setup-token` et coller le nouveau jeton (l'ancien est révoqué) ; faire tourner le PAT GitHub et les secrets des variables d'environnement.
- **Outils du démarrage** : `tmux`, `git`, `curl` et `gh` sont installés au démarrage depuis les dépôts de la distribution de l'image ; si ces dépôts sont injoignables, le projet est conservé arrêté, « Ouvrir » réessaie, et l'image du projet peut être changée.

Puis **faites tourner** (révoquez et recréez) :
- le PAT GitHub (`GH_TOKEN`, `GITHUB_PERSONAL_ACCESS_TOKEN`) ;
- le jeton `claude setup-token` ;
- les secrets passés en variables d'environnement (`EXTRA_ENVS`, `env:` du projet) ;
- le jeton d'appariement du navigateur (`CL_BROWSER_HINT`).

Les versions de PROD (v7.0.0) n'ont jamais reçu ces mécanismes. Le correctif exige un **tmpfs** (`/dev/shm` ou
`$XDG_RUNTIME_DIR`) ; sans lui, la note « variables non posées » s'affiche et rien n'est écrit sur disque.

### Added
- Espace par utilisateur (#255) : chaque utilisateur GitHub a son propre espace (backends, coffre, réglages, trace des projets
  vus) sous `users/<uid>/` ; un utilisateur sans backend voit « Ajoute ton premier backend ». Identité GitHub numérique
  (résolue depuis le login, cache 24 h ; un login dont l'identifiant change est refusé jusqu'à action de l'admin)
- Routage par identité (#255) : SSE, terminaux et `/files` ne livrent que les événements de l'espace de l'utilisateur ; l'espace
  est libéré 10 min après le dernier client
- Méthode `userList` (admin, R1) : login, nombre de backends et état de chaque utilisateur, sans identifiant numérique
- Éditeur de backends de l'utilisateur (#255) : « Mon espace › Backends » ; méthodes `configModel`, `configApply` et
  `backendStates`, limitées à son seul `backends.yaml`. Repli sur l'éditeur YAML. Validation en liste blanche : rubrique
  `backends:` seule ; types `k8s`, `docker`, `podman` ; docker/podman en `tcp://` avec TLS ; `ssh`, `unix://` et toute autre clé refusés
- Backends de l'utilisateur (#257) : déclaration de backends `k8s` (namespace, PVC, options de pod) et `docker` / `podman`
  (`tcp://` avec TLS) ; kubeconfig et certificats TLS collés dans l'éditeur, rangés dans son coffre (`backendSecretSet`,
  `backendSecretGet`, `backendSecretDelete`) ; `backendTest` avec avertissements (root sur l'hôte, droits plus larges que
  nécessaire, certificat expiré). Limites `users.maxBackends` (défaut 10) et `users.backendTestsPerMinute` (défaut 6) ;
  audit `backend.call` de chaque appel sortant, sans secret
- Éditeur de backends de l'administrateur (#257) : champs TLS (docker/podman) et PVC (k8s), sans bornage d'hôte
- Création d'un backend d'utilisateur en une action (#257) : `userBackendAdd` écrit le backend et ses secrets (kubeconfig collé,
  ou certificats TLS collés) tout ou rien ; `userBackendRemove` retire la déclaration et son coffre ensemble. Refus nommés
  par champ et par code, le champ fautif s'affiche en rouge ; le brouillon reste sous les yeux après un refus ; les boutons
  grisés disent pourquoi
- Projets d'utilisateur sans agent (#275) : découverte des projets sur ses backends par les labels `cl.user` (StatefulSets
  k8s, conteneurs docker/podman arrêtés compris) ; états arrêté, introuvable (Purger, trace seulement) et injoignable ;
  dernier état connu conservé sur le backend (`cl.meta` pour k8s, `.claude-launcher/state.json` pour docker/podman) ; F5 démarre
  le projet sans session ; créer, déplacer dans le même backend, supprimer, Purger
- Options de pod ou de conteneur par projet (#275) : liste blanche fermée (CPU, mémoire, éphémère, PIDs, mémoire partagée, GPU ;
  zone JSON avancée pour k8s), défauts du backend, refus nommés par chemin ; une option qui exige une recréation demande
  confirmation (les données sont conservées, les sessions ouvertes coupées)
- Approbation scellée de `env.yaml` (#275) : `.claude-launcher/trust.json` dans le volume du projet, HMAC-SHA256 avec une clé
  par utilisateur (`users/<uid>/vault/approval.key`), vérifiée à chaque ouverture
- Ouvrir et terminal d'un projet d'utilisateur (#275) : réutilisent le terminal des projets (`termHost`), 40 exec par utilisateur
- Chart (#275) : `users.maxProjects` (défaut 30), `users.runAs.uid` / `gid` (défaut 2000:2000), `users.allowPrivateNetworks` (défaut `false`)
- Projets d'utilisateur (#275) : alerte « teamleader en attente » (badge, notification), carte Team (modèle et effort des teammates,
  `teamToggle`) et « Forcer fermer » (F5 non concurrent, fermeture forcée après question puis confirmation), comme sur l'admin
- Réglages d'affichage d'un projet d'utilisateur (#275) : couleur, mise en page et masquage des teammates inactifs indexés par
  backend, catégorie et projet (plus par nom seul) ; relus à l'ouverture, appliqués à chaud sur l'onglet ouvert, gardés hors du
  cache de découverte, derniers connus si la relecture échoue
- Images et défauts par utilisateur (#275, LOT-3.2) : `images:` et `defaults:` (backend, image) dans son `backends.yaml` ; une image
  hors `images:` est refusée à la création et dans `env.yaml`
- Jeton GitHub de l'utilisateur (#281) : PAT collé dans la page Launcher, vérifié auprès de GitHub (`GET /user`) avant
  enregistrement, rangé dans son coffre (`0600`), jamais renvoyé au navigateur, supprimable. Mode `oauth` : jeton de la connexion
  gardé **en mémoire** 8 h (bandeau 30 min avant l'échéance, puis « expiré »), jamais écrit sur disque
- Injection du jeton dans la session d'un projet d'utilisateur (#281) : `GH_TOKEN` et `GITHUB_PERSONAL_ACCESS_TOKEN` posés dans
  la session tmux par stdin (jamais dans `argv`, une URL, un manifeste, un journal) ; nouveaux panes et teammates l'héritent
- git dans la session (#281) : `gh auth setup-git` rejoué à chaque ouverture (le helper lit `GH_TOKEN`, la valeur n'est jamais
  écrite dans `.gitconfig`) ; ses entrées sont retirées quand le jeton est supprimé, les autres entrées restent intactes
- Milestones d'un projet d'utilisateur (#281) : API REST GitHub (milestones, issues ouvertes, PR ouvertes, dernière release) pour un
  dépôt `github.com`, cache lié au jeton ; sans jeton : « milestones : jeton GitHub absent »
- Connexion claude.ai et consommation par backend (#281) : « connecté » testé par la présence de `.credentials.json` dans un
  conteneur en marche (contenu jamais lu) ; consommation relevée dans un conteneur en marche (au plus un relevé par 5 min et par
  backend), composant de l'administrateur inchangé. Le launcher ne démarre jamais un projet pour lire
- Chart `auth.passAccessToken` (#281) : `--pass-access-token` sur les deux oauth2-proxy, défaut `false`, `true` en QUALIF (à valider
  avec le vrai oauth2-proxy). L'en-tête `X-Forwarded-Access-Token` n'est lu qu'en mode proxy, depuis le sidecar, drapeau activé,
  pour le rôle `user`
- Correctifs de review et de sécurité (#281) : retrait du seul helper `gh` posé par le launcher, sur marqueur `gh-helper-set`
  (jamais les `gh auth login` de l'utilisateur) ; cache des milestones lié à l'empreinte du jeton ; sémaphore dédié aux
  utilisateurs (`userMsSem`) ; relevé de consommation sous `AcquireExec` ; jeton de connexion expiré non injecté ; `meta.json`
  lu sans suivre de lien symbolique ; `ScrubMessage` étendu après `_`
- Course à l'ouverture d'un projet d'utilisateur (#281, c642de8) : l'état « en marche » est corrigé aussitôt dans le cache de
  découverte (la carte ne repasse plus « arrêtée » après une réouverture), relecture en fond
- Page Launcher de l'utilisateur (#281) : ouverte, limitée à la boîte GitHub ; les autres rubriques restent fermées (remplacé par le
  cycle 2 : pages Launcher et Conteneurs filtrées, voir ci-dessus)
- Bouton « config » d'un projet d'utilisateur (#281) : garde le projet pointé sélectionné (rubrique Projet), comme chez l'administrateur
- `access.deny` d'un utilisateur (#281) : ne grise plus `config.conf` ni `env.yaml` (ce sont ses fichiers) ; réglages Launcher,
  Conteneurs, reprise et GitHub de nouveau modifiables
- **[BREAKING] URL des fichiers (#284)** : `/files/<identité>/<catégorie>/<projet>/<chemin>` pour l'admin et l'utilisateur. `<identité>` =
  login GitHub en minuscules, ou `_admin` (espace partagé par tous les admins). Un autre espace → `403` (partage prévu en v7.3).
  Résolution exacte puis sans casse ; ambiguïté → `404`. Les anciennes formes (`/files/<catégorie>-<projet>/`, `/files/<catégorie>/<projet>/`)
  sont redirigées en `301` jusqu'à v7.2.0 ; la forme courte `/files/<projet>/` de l'utilisateur est supprimée. L'URL est annoncée à
  chaque session par `CL_BROWSER_HINT`, dont le hook `SessionStart` est posé par le launcher dans `/space/.claude/settings.json` des
  conteneurs d'utilisateur (le template n'en fournit aucun)
- Consommation par utilisateur (#286) : **une** consommation par utilisateur, lue par le launcher avec le code de l'admin. Remplace la
  consommation par backend du LOT-3.3 (#281), retirée
- Jeton claude de l'utilisateur (#286) : `claude setup-token` collé dans « Mes paramètres › Launcher › Consommation », vérifié, jamais
  réaffiché, rangé dans le coffre **en clair** (#279). Alerte à 11 mois. Injecté par stdin dans **toutes** les sessions de projet de
  l'utilisateur (`CLAUDE_CODE_OAUTH_TOKEN`, jamais aux backends) : il est donc **exposé à tous ses projets**, y compris un dépôt cloné
  malveillant. Ne le collez qu'en le sachant. L'administrateur garde les identifiants du hub
- Durées de session (#284) : `auth.sessionDuration` / `auth.sessionRefresh` (cookie oauth2-proxy), et `externalIngress.sessionDuration`,
  réglables dans `values-<env>.yaml`
- Parité admin du jeton claude (#286, D6) : l'admin a la même boîte « Claude (consommation) » et le même jeton `setup-token` que
  l'utilisateur (« l'admin est un utilisateur avec plus de droits »). Coffre **par compte admin** (`admins/<github-id | local-admin>/vault/_claude/`).
  Source de la consommation et de l'injection : jeton collé du compte, sinon identifiants du hub, sinon rien. Vérifications
  plafonnées à 6 par minute et par compte, 30 par minute au total. `USAGE_REFRESH_SEC` : minimum 60 s, comme l'admin.
  `CLAUDE_CODE_OAUTH_TOKEN` (jeton collé seulement) injecté par stdin dans les sessions **en conteneur** ouvertes par le compte
- Limites du jeton admin (#286, v7.1.0) : la consommation **affichée** reste celle des identifiants du hub (instantané commun à tous les
  clients). Les sessions sur l'hôte ne reçoivent pas le jeton. Un autre admin qui s'attache à une session utilise le jeton de celui
  qui l'a ouverte. Les comptes admin ne sont pas isolés en pratique (même uid, sessions partagées)
- Reporté : consommation par jeton, bandeaux `claude-*` de l'admin et injection sur l'hôte (#290, v7.2.0) ; jeton par projet (#287) ;
  jeton GitHub de l'admin (#288) ; options de pod de l'admin (#289)
- Bandeaux « github-… » (#281) : `gh` absent de l'image, tmux trop ancien (< 3.2), jeton de la connexion absent, échéance,
  échec de `setup-git` : orange, non cliquables, non masquables
- Configuration de l'utilisateur (#281, cycle 2) : les pages Launcher et Conteneurs de l'utilisateur sont celles de l'administrateur,
  filtrées par clé côté serveur (17 clés ouvertes ; Projets, Couleurs, Pools, Poste, Maquettes et Web restent fermés). Stockage dans
  `users/<uid>/config.json` (`conf`) et `users/<uid>/env.yaml` ; rien n'est écrit dans `config.conf` ni dans l'`env.yaml` de l'administrateur
- Reprise de session d'un projet d'utilisateur (#281) : dernière conversation lue dans son conteneur en marche (exec fixe, jamais de
  démarrage pour lire), règles `never` / `ask` / `always`, âge maximal, commande `claude --resume <id>`, icône « ↺ » de l'arbre
- `CTR_STOP_ON_EXIT` (#281) : désactivé par défaut ; arrêt des conteneurs de l'utilisateur à la fin de claude seulement si l'absence
  de session tmux est certaine (une erreur, un délai ou une réponse ambiguë ne suffit pas). Pas d'arrêt automatique (P17)
- Cohérence plateforme < utilisateur < projet (#281) : valeur effective = projet, sinon utilisateur, sinon plateforme, champ par
  champ ; les bornes de la plateforme ne se surchargent pas. Un défaut copié à la création (backend, image, ressources, uid) ne
  se propage pas aux projets existants (PC1, recommandation retenue, à confirmer)
- Validation croisée (#281) : image retirée de `images:` refusée à l'ouverture et nommée ; retrait du backend désigné par
  `defaults.backend` refusé ; `limits` ≥ `requests` ; `USAGE_REFRESH_SEC` ≥ 300 s
- `EXTRA_ENVS` (#281) : transmis par stdin seulement ; noms réservés (dont `GH_*` et `GIT_CONFIG*`) et `$` non développé refusés
- `CLAUDE_OPTIONS` (#281) : caractères admis restreints (lettres, chiffres, espaces, `- _ = . , : / @ +`, `${NOM}`) ; chaînage et redirections refusés
- Repli tmux < 3.2 (#281) : variables posées par `set-environment`, puis premier pane relancé par `respawn-pane -k` ; si cela échoue,
  seuls les nouveaux panes reçoivent les variables (bandeau nommé)
- Paquets de `env.yaml` d'un conteneur sans root (#281) : `packages` ne sont **pas** installés ; une note le dit dans la page Conteneurs.
  Utiliser `setup` dans `$HOME` pour les installer
- Séparation « Mes paramètres » / « Administration » (#285) : la fenêtre de réglages a deux espaces. « Mes paramètres » (admin et
  utilisateur) : Backends, Pools, Défauts, Launcher (clés communes), Conteneurs. « Administration » (admin seul) : Plateforme,
  Ce poste, Serveur de maquettes, Interface web. Le Launcher de l'admin est scindé en clés communes et Plateforme, sans changement de valeur
- Pools de machines de l'utilisateur (#285) : backend `docker` / `podman` sur un pool (adresse modèle `tcp://{}:2376`, pas de ssh),
  placement aux règles de la v6 (la machine du conteneur fait foi ; drain ; machine la moins chargée à l'ouverture) ; plafonds
  10 machines par pool et 5 pools, réglables par l'administrateur (`users.maxPoolHosts`, `users.maxPools`) ; concurrence bornée
- `env:` d'un projet (#285) : variables `NOM: valeur` dans `env.yaml` (projet > `EXTRA_ENVS` pour un même nom), injectées par stdin ;
  liste sensible et valeurs qui ressemblent à un secret refusées sans répéter la valeur ; résumé d'approbation d'un projet cloné
  listant les variables. **Pas de secret dans `env.yaml`** : il est versionné avec le dépôt
- Bootstrap du conteneur (#281) : `gh` est installé comme tmux, git et curl, au mieux ; après un échec, nouvel essai après 15 min (#292)
  (marqueur `gh-install-tried`), bandeau nommé. si la distribution de l'image ne fournit pas `gh`, le bandeau le signale
- Backend injoignable (#259) : états classés `ok`, « injoignable depuis … », « identifiants à renouveler », « droits insuffisants »,
  `degraded`, `refused` et « ⏸ en pause » dans la colonne État de la page Backends ; alerte orange non masquable après 5 min ;
  terminaux déconnectés, puis rattachés à la **même** session tmux (même objet, même date de création)
- Mise en pause d'un backend (#259) : case « En pause » dans la fiche (`paused: true` dans `backends.yaml`) ; sondage, alertes et
  tentatives arrêtés, rien n'est arrêté ni supprimé sur le backend ; la reprise relance un sondage immédiat
- Démarrage d'un projet utilisateur (#302) : contrôles du stockage et `chown` avant toute installation réseau ; `apt-get update`
  borné (IPv4, délais 10 s et 120 s, délai global) ; attente du démarrage jusqu'à 300 s, avec le message « installation des outils… (N s) »
- Échec d'environnement (#302) : outils manquants, refus du bootstrap, réseau ou apt, le projet et son objet sont **conservés**,
  arrêtés (0 réplique ou `stop`), sans boucle de redémarrage ; la cause est nommée ; « Ouvrir » réessaie ; l'image et les options
  restent modifiables. Seuls l'annulation et l'échec du clone ou du `git init` défont ce qu'ils ont créé
- `gh` (#292) : installé après le démarrage, en arrière-plan, journal `/var/log/cl-gh-install.log` (dans le conteneur, hors du volume) ; après un échec, nouvel essai après 15 min
  (`CL_GH_RETRY`, 900 s par défaut). Le marqueur d'échec est dans `/space/.claude`, inscriptible
- Carte Team d'un projet d'utilisateur (#303) : œil de masquage des teammates inactifs, même comportement que chez l'administrateur
- Consommation claude par en-têtes de limites (#291) : une requête minimale par lecture avec le jeton `setup-token` ; les en-têtes
  de limites sont lus aussi sur un 429 de limite atteinte

### Changed
- Utilisateur (#255) : instance restreinte. Ses méthodes servent l'état de son espace (`clientInfo`, `init`, `setPrefs`,
  `setTheme`, `configFiles/Open/Validate/Save` sur son seul `backends.yaml`) ; les autres répondent « indisponible dans votre
  espace ». Les refus R1 sont inchangés (`forbidden:admin`, audités)
- Chart (#255) : `auth.admins` peut être vide quand le compte local `admin@local` est actif (administrateur de fait, hôte
  interne seul). Sans aucune liste GitHub, `--github-user=-` (aucun login admis) ; `NOTES.txt` le signale
- Coffre des backends par espace (#257) : chaque utilisateur a son coffre (`users/<uid>/vault/`, 0700 / 0600, en clair) ;
  l'admin garde celui de la racine
- Utilisateur (#257) : un backend `k8s` exige un kubeconfig dans le coffre (plus de repli sur le ServiceAccount du pod) ;
  `ssh` refusé en mode serveur (message clair) ; hôtes d'utilisateur limités à Internet public (adresses privées, loopback et
  liens locaux refusés) ; serveur d'API avec chemin accepté après bornage de l'hôte (ex. Rancher)
- Chart (#257) : `users.enabled` (`CL_USERS_ENABLED`), `users.maxBackends`, `users.backendTestsPerMinute`. `users.enabled: false`
  rétablit un espace commun
- Refus de forme d'une adresse (#257) : schéma, port, caractère ou chemin refusés avec un message propre (« schéma
  obligatoire », « port obligatoire »…). « adresse non autorisée » ne reste que pour une plage interdite ou un DNS en échec.
  L'audit `backend.refused` porte `reason` (`form`, `range` ou `dns`), sans adresse, nom de backend ni secret
- Coffre orphelin (#257) : un coffre sans déclaration (retiré par l'éditeur YAML, ou arrêt entre deux étapes) est repris à la
  création d'un backend de même nom, ou purgé au retrait ; un lien symbolique au nom du coffre n'est jamais suivi
- Débit (#257) : plafond commun des dépôts et de `userBackendAdd` / `userBackendRemove` de 60 par minute et par utilisateur
- Conteneur d'un projet d'utilisateur non-root (#275) : un bootstrap root installe les paquets, rend le stockage inscriptible
  pour l'uid du traitement (2000:2000 par défaut), puis les sessions et `exec` passent à cet uid, capacités retirées
  (`setpriv`). PSA `baseline` requise
- Alerte « backend partagé » (#275) : si un backend sert à d'autres utilisateurs, les projets ne sont pas isolés (un autre
  compte peut créer un objet qui imite les vôtres) ; affichée dans les avertissements de `userBackendAdd` et de `backendTest`
- Menu d'un projet d'utilisateur (#275) : « Changer de backend… » n'y figure plus (déplacement hors de son périmètre) ; le menu de l'admin est inchangé
- `scripts/ci.sh` (#275) : charge bornée par `CI_GOMAXPROCS` (défaut 6), `GOMEMLIMIT` (défaut 2GiB) et `CI_TEST_P` (défaut 3, entier ≥ 1) pour
  ne pas dépasser la mémoire d'un pod de CI (OOM)
- Collage dans un projet d'utilisateur, navigateur (#275) : Ctrl+V et Maj+Inser passent par l'évènement natif `paste`, sans
  autorisation « presse-papiers » du site ; le clic droit demande toujours l'autorisation. Cause du collage KO sur certains profils
  Chrome supposée, non reproduite sur QUALIF (à confirmer)
- Fermeture d'un projet d'utilisateur (#275) : l'onglet disparaît à l'instant (×, Fermer, Forcer fermer, détachement) et ne
  réapparaît plus en sablier pendant la fin de la session ; relecture douce du cache de découverte (valeur servie aussitôt,
  mise à jour de fond) ; états poussés sérialisés (plus d'état ancien arrivé après le nouveau)
- Carte d'un projet d'utilisateur (#275) : relue toutes les 3 s et après chaque action ; le projet pointé est sélectionné dès
  l'ouverture de l'espace, la carte est tenue à jour sans clic

- Alerte de seuil de consommation retirée (#291) : la barre orange et son infobulle suffisent ; l'alerte rouge de limite atteinte reste
- Purger (#282, #283) : efface la trace seule, message nommé, disparition immédiate de la ligne ; rien n'est supprimé sur le backend
- Stockage partagé (#293) : le `.claude` commun d'un stockage est partagé par tous les projets de ce stockage (accepté en v7.1.0 ; isolé par identité en v8)

### Security
- **Incident argv (ab6b785, 5a481d9)** : depuis LOT-3.3, les jetons GitHub et claude, `EXTRA_ENVS`, `env:` du projet et le jeton
  d'appariement du navigateur étaient visibles en clair dans l'argv du serveur tmux (`/proc/<pid>/cmdline`, lisible par tous).
  Correction : la session est créée sans variable ; les variables sont posées par `tmux source-file` depuis un fichier `0600` sur
  tmpfs, supprimé aussitôt. Plus aucune valeur secrète en argv, ni tapée par `send-keys`. Les valeurs non secrètes (`ProjectEnvExports`,
  `ClaudeOptions`) restent tapées, validées. Le `GITHUB_TOKEN` de l'admin est encore écrit dans le `settings.json` commun (#288).
- Backends d'utilisateur (#257) : résolution DNS en échec fermé (aucune résolution = refus, non mis en cache) ; clés
  kubeconfig et backends.yaml en doublon à la casse près refusés ; environnement des commandes nettoyé (`DOCKER_CONFIG` sur un
  dossier vide privé) ; coffre refusé si lien symbolique ou droits > 0600 ; plafond des dépôts de secrets (60 par minute)
- Risque résiduel accepté (#257) : rebinding DNS entre le contrôle et l'appel de l'outil (`kubectl` / `docker` résolvent de nouveau) ;
  une redirection HTTP de l'API vers une adresse interne n'est pas bornée
- Projets d'utilisateur (#275) : toute commande sur un backend d'utilisateur a un délai (60 s opérations, 15 s lectures,
  5 min clone et installation) et ses sorties sont plafonnées ; `/files` suit les liens sur le chemin réel ; dépôts git lus
  sans fsmonitor ni hooks ; FIFO et périphériques refusés
- **Risque accepté** (#275) : `users.allowPrivateNetworks: true` permet à tout utilisateur authentifié de faire joindre par le
  pod du launcher des adresses privées ou internes (cartographie du réseau, requêtes aveugles). À ne jamais activer en
  production partagée ; une NetworkPolicy de sortie est recommandée
- **Restes déclarés** (#275) : recréation avec `VerifyOwner` strict (m2, à faire avant PROD) ; `install.sh` de Claude non épinglé
  (m6, épinglage en LOT-3.3) ; image libre à la création sans dépôt (m7) ; options de pod perdues par un déplacement ;
  TOCTOU entre `realpath` et lecture (le lecteur est le propriétaire du conteneur) ; `env -u` (environnement nettoyé) valable
  sous Linux seulement ; caches de création et de découverte d'un backend retiré non purgés
- **Dette** : coffre des backends en clair (#279)
- Bootstrap sans chown destructif (#293, I1) : jamais de `chown -R` sur un stockage non vide d'un autre uid ; refus nommé avec le remède `run_as`
- Partage avec la plateforme (#294, I2) : un backend qui désigne le stockage ou le namespace de la plateforme reçoit un avertissement nommé, sans refus
- Reconnexion des terminaux (#259) : fail-closed ; date de création inconnue ou propriétaire différent : aucun rattachement
- Fichiers de variables tmpfs (#302) : balayage des fichiers résiduels au démarrage, tmpfs vérifié avant toute écriture

### Fixed
- Fermeture des projets Kubernetes (#269) : un pod à l'ancien modèle de montage n'est plus un problème du backend mais un
  avertissement (« montages d'avant v7.0.0 ») ; le backend reste en état normal et la liste des pods s'affiche. « Fermer » et
  « Forcer fermer » arrêtent désormais aussi ce pod à l'ancien modèle (avant : laissé tel quel)
- Interface web : `_work/test-plan` est servi par le serveur de fichiers comme `_work/mockup` (#271) ; `_work/reports`,
  `_work/handoff`, `_work/tasks` et `_work/tmp` restent refusés (404) et masqués dans les listes
- Utilisateur (#255) : une rubrique réservée à l'administrateur (config.conf, env.yaml, réglages du hub) répond
  « réservée à l'administrateur » ; le genre demandé n'est plus réinjecté dans la réponse
- Éditeur de backends bloqué après un refus (#257) : un refus laissait ses erreurs dans l'éditeur, « Enregistrer » restait
  grisé après correction ; toute modification efface désormais l'erreur, et un échec d'appel s'affiche

- Erreur de configuration tmux (#302) : la vraie cause est dite (erreur d'exec, permission, disque…) ; « configuration tmux impossible à écrire dans ton stockage : <cause> »
- Message du stockage (#302) : « Le stockage n'est pas accessible en écriture à l'utilisateur <uid>:<gid> … » avec le remède `run_as`
- Création d'un projet utilisateur (#302) : le conteneur est attendu avant tout exec ; un exec sur un conteneur pas encore en marche est repris, borné à 90 s
- Dossier de projet monté en `root:root` (#302) : donné à l'uid du traitement à chaque démarrage, sans récursion

## [7.0.0] — 2026-11-26

### Changed
- **[BREAKING] Pods projets Kubernetes** : un pod projet ne monte plus la racine partagée, seulement son dossier et `CLAUDE_CONFIG_DIR` (`subPath`). Le coffre des secrets, `backends.yaml`, `.kube` et `.cache` ne sont plus visibles depuis un pod projet. Le jeton de ServiceAccount n'est plus monté, sauf `pod.automountServiceAccountToken: true` dans `backends.yaml` ; un dossier de projet ou `CLAUDE_CONFIG_DIR` égal à la racine d'un volume est refusé (« stockage partagé … racine »), deux racines identiques avec des PVC différents donnent une erreur « deux PVC » (#253)
- Pods projets en marche à l'ancien modèle : conservés jusqu'à la fermeture puis la réouverture du projet ; la carte et le diagnostic le signalent. Un pod arrêté est recréé au nouveau modèle (#253)
- **[BREAKING] Authentification du launcher de cluster** : `auth.enabled` vaut `true` par défaut. Un sidecar oauth2-proxy (connexion GitHub, listes `auth.admins` / `auth.users`) se place devant le launcher ; `web.access` est imposé à `proxy` et ne se règle plus à la main. Compte local de secours `admin@local` (hôte interne seulement, mot de passe généré dans un Secret) ; limite d'essais Traefik sur `/oauth2/` ; page `429` (#172)
- **[BREAKING] Rôles et règle R1** : `admin` gère le serveur et les options globales, le coffre des secrets des backends et les champs de `backends.yaml` qui touchent au pod ; `user` gère ses projets et ses backends. Une requête JSON à clés en double est refusée (#252)
- Journal d'audit des appels (`audit.jsonl` et sortie du conteneur `launcher`, phrase `audit `), avec une ligne d'intention avant chaque action admin (#251)
- Interface : identité et déconnexion dans le menu, grisage des actions réservées à l'admin, bandeau « session expirée » (#252)
- Quotas : le niveau estimé (projection sur peu de données) s'affiche en gris (#268)

### Fixed
- Authentification : les logins GitHub de `auth.admins` / `auth.users` sont transmis à oauth2-proxy avec leur casse
  (`--github-user` la compare en respectant la casse) ; le launcher les compare toujours sans casse. Une même identité sous
  deux casses est refusée au rendu. Sans cela, une casse différente de celle de GitHub donnait une erreur de connexion (#172)

## [6.9.0] — 2026-11-25

### Added
- Carte TEAM : le modèle et l'effort de chaque teammate se règlent depuis la carte (fenêtre native : clic → menu ; coque tmux : clic sur la colonne → `display-menu`). Le réglage écrit le compagnon projet `.claude/agents/<agent>.md` et prend effet au prochain spawn (⟳ tant qu'un teammate tourne avec une autre valeur). Entrée « Défaut (template) » pour retirer la surcharge ; effort non pris en charge par le modèle grisé ; teamleader : `.claude/settings.json` réécrit aussi (#250)
- API : méthode `teamAgentSet`, `clientInfo`, et `teamHead.modelEfforts` (table modèle → efforts) ; `cards` expose `model`/`effort` résolus, `modelSrc`/`effortSrc`, `tplModel`/`tplEffort`, `running`, `editable` (#250)

### Security
- Le réglage modèle/effort est refusé hors fenêtre native (accès web distant) ; le serveur reste seul juge (#250)

## [6.8.2] — 2026-11-24

### Fixed
- Sécurité : `golang.org/x/net` v0.56.0 → v0.57.0 (GO-2026-5026, appelée via `idna.Profile.ToASCII` dans `core.publicHost`) ; `crypto`, `sys` et `text` montés avec elle par `go mod tidy`
- Interface web : le clic dans un terminal tombe sur la ligne visée quand un bandeau (attente du teamleader, demande d'autorisation des notifications) réduit la zone des terminaux — la souris était décalée d'une ligne ou plus, aussi dans la vignette Teamleaders ; la zone des terminaux est recalculée dès que sa hauteur change (#242)

## [6.8.1] — 2026-11-23

### Added
- Quotas : le launcher écrit `usage-levels.json` (niveau d'épuisement de chaque fenêtre, dans le cache partagé à côté de `usage.json`) pour le panneau milestone des projets : une seule source du calcul, schéma `contracts/usage-levels.md` (#237)

### Changed
- Quotas : la marge de l'orange dépend de la fenêtre — moins de 1 h après le renouvellement pour la session (5 h), moins de 5 h pour les fenêtres hebdomadaires — au lieu de 6 h pour toutes (#237)

### Fixed
- Versions : vérification GitHub toutes les 2 min avec jeton (1 min si une release est attendue), 5 min sans jeton (2 min si attendue) au lieu de 10 min ; le résultat partagé du poste n'est plus réutilisé 10 min (il neutralisait le cycle accéléré) mais moins d'un cycle − 10 s, et la vérification suivante est calée sur son heure : une nouvelle version apparaît au plus un cycle après sa publication, sans `F5`. Sans jeton, plusieurs instances derrière la même adresse IP peuvent atteindre le quota anonyme GitHub (60/h) : régler `GITHUB_TOKEN` (#238)

## [6.8.0] — 2026-11-23

### Added
- Quotas : la date de renouvellement de chaque fenêtre (session 5 h, hebdomadaire 7 j) est colorée selon une projection linéaire de l'épuisement, comme le panneau milestone du template : rouge = épuisé avant le renouvellement (avec « ⚠ épuisé ~HH:MM »), orange = épuisé moins de 6 h après, vert au-delà ; aucune couleur si la projection n'est pas fiable (conso nulle, fenêtre entamée depuis moins de 10 min ou 5 %). Coque tmux, fenêtre native et `--web` (#235)

### Fixed
- Réglages du projet : la liste « Image de base » propose toutes les images (backends.yaml, défauts, image courante) au lieu de la seule image déjà configurée ; saisie libre via « Autre… » (#234)

## [6.7.0] — 2026-11-22

### Added
- Écriture bornée de `config.conf` : nouvelle option `SHARE_WRITE_TIMEOUT` (secondes, défaut 10, bornes 2–120). Un partage injoignable ne bloque plus l'interface : la réponse revient au bout du délai, l'organisation précédente est rétablie, l'écriture reprend seule au retour du partage (#220)
- Proposition de `/start-session` au lancement d'un projet géré (`start-session.md` présent) dont la team n'existe pas : question `session non démarrée — lancer /start-session ? [O/n]` juste avant claude, après la question `/init-project` ; une reprise ou une team existante ne pose pas la question (#231)
- Teamleader en attente (#223) : badge « ❓ en attente » sur la ligne du projet, l'onglet, la pastille Teamleaders et la vignette (bordure orange, bandeau de la question ou de la permission), dans la fenêtre native, `--web` et la coque tmux. Le signal vient de hooks posés par le launcher (`AskUserQuestion`, demande de permission) ; un teamleader qui attend ses teammates n'est pas signalé
- Notifications d'attente (#223) : notification système dans la fenêtre native (clic = onglet du projet au premier plan), notification du navigateur en `--web` (avec bandeau d'autorisation, titre de page préfixé « ❓ »). Option `ATTENTION_NOTIFY` (défaut 1) ; le badge reste affiché même désactivée

### Changed
- Arrêt de l'interface : échéance unique de 25 s. Les terminaux sont détachés puis attendus (flusher, watcher, client tmux) ; au bout de 5 s le processus client est arrêté de force ; après arrêt, aucune écriture vers un terminal n'est acceptée (#221)

### Fixed
- Message de repli « leader à gauche refusé par tmux — mise en page « leader en haut » appliquée » : affiché une fois par projet et par cause (et une fois par fenêtre dans la coque tmux), au lieu d'à chaque remise en page (#222)

## [6.6.0] — 2026-11-22

### Added
- Relance du launcher depuis l'interface après une mise à jour du binaire : bandeau « binaire changé → Relancer » avec confirmation ; coque tmux : `ctrl+r` quand l'annonce est affichée (sinon rescan), anciens `mirror` / `layout-watch` du même serveur tmux arrêtés puis relancés, sessions des projets conservées ; en cluster, le pod redémarre (#219)
- Sauvegarde avant mise à jour : le binaire remplacé est gardé en `<exe>.bak-v<version précédente>` (une seule sauvegarde). Retour arrière manuel documenté dans `ng2/docs/versions.md` (#218)
- Fenêtre `⚙ config` : chaque option porte une pastille d'effet (immédiat, prochaine ouverture du projet, relance des sessions claude, relance du launcher) avec une bulle expliquant quoi faire ; après enregistrement, un rappel ne propose que les options modifiées, sans action automatique (#226)
- Éléments cachés (mots de passe, jetons) : œil dans le champ pour afficher la valeur le temps de la consultation (masquage au clic, après 30 s, au changement de rubrique et à la fermeture) ; révélation refusée depuis un accès distant, limitée à 10 par minute, jamais journalisée (#227)
- « Nouveau projet » : la base et la catégorie se choisissent dans des listes (une nouvelle catégorie peut être créée), le chemin final est affiché avant validation ; le serveur refuse tout chemin hors des bases configurées ; les noms de ce qui est créé doivent être portables sous Windows (les catégories existantes sont acceptées telles quelles) ; web, fenêtre Windows et coque tmux (#214)
- « Nouveau projet » depuis un dépôt Git (https ou ssh, jeton GitHub ou clé ssh du backend, progression, annulation) ou depuis le template (`/init-project` proposé à la première ouverture, « Plus tard » possible) ; web, fenêtre Windows, coque tmux (#215)
- Déplacer / renommer un projet (#216) : menu clic droit de l'arbre et de la carte, touche `m` dans F2 (coque) ; le dialogue affiche ce qui change (dossier, affectation, réglages, historique, conteneur, approbation) avant validation. Un déplacement sur un autre système de fichiers copie, contrôle le contenu (SHA-256) puis supprime la source ; un déplacement inachevé se reprend ou s'annule (« Reprendre » / « Annuler »). L'approbation d'un dépôt cloné est conservée ; `config.conf` est rétabli à l'équivalent à l'annulation (#216)
- « Nouveau projet » : trois sources, « Projet brut » (`git init`, dépôt distant facultatif, sans `/init-project` ni CLAUDE.md minimal), « Template projet » et « Dépôt Git » ; l'URL du dépôt distant est validée (https, ssh ; refus des options, des espaces et des identifiants dans l'URL) (#215)
- Approbation de l'environnement d'un dépôt cloné (sécurité) : un projet cloné qui apporte `.claude-launcher/env.yaml` ou `env-template.yaml` doit être approuvé à sa première ouverture en conteneur (Accepter / Ouvrir sans / Annuler) ; la question revient si ces fichiers changent (ex. `git pull`) ; registre `trust.json` partagé sous `<CL_ROOT_BASE>/.config/claude-launcher-ng2/` (exe, hub, pod) (#215)

### Changed
- `create` (« Nouveau projet ») : `base` doit être une racine configurée, `category` et `name` passent par la même règle serveur ; l'ancien appel `{base: "<racine>/INFRA"}` est refusé (`base inconnue`) : l'interface et le backend sont livrés ensemble (#214)
- Les projets vides, template et git ne lancent plus `/init-project` d'office (#215)
- `config.conf` pris en compte à chaud (#225) : relu dès qu'il change (par date et contenu), avant toute recopie dans `settings.json` et à l'ouverture d'un projet ; un fichier invalide garde la dernière copie valide et le signale ; un fichier absent garde les réglages pendant 3 s, puis les valeurs par défaut. `Roots` et `CLAUDE_CONFIG_DIR` restent « relance du launcher » ; l'enregistrement indique l'effet de chaque option (#226)
- Après enregistrement de `backends.yaml`, du hub, de `env.yaml` et de `project-env`, la note de relecture reste affichée, en attendant leurs pastilles d'effet (#226)
- `env.yaml` d'un projet refusé tant que le projet est ouvert ici, ouvert par un autre launcher ou que son conteneur tourne (lecture seule dans l'interface, refus du serveur avec la raison). Si le backend ne répond pas, l'écriture reste permise avec un avertissement, sauf pour un changement de backend ou d'image (#216, #225)
- « Nouveau projet » : l'option « géré » est retirée de l'interface ; l'ancien champ `raw` est ignoré (#215)

### Fixed
- Écriture de `config.conf` atomique : écriture dans un `.config.conf.tmp-*` du même dossier, `0600`, `fsync`, `rename`, puis `fsync` du dossier (Unix) ; copie `.bak` écrite par le même chemin. Sous Windows, le `rename` est retenté (5 essais, attentes 50/100/200/400 ms) sur verrou (`ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION`), puis erreur explicite ; les `.config.conf(.bak).tmp-*` de plus de 10 min sont supprimés (#217)
- Tests instables sous Windows fiabilisés : attente active du flux SSE plus large, bac à sable vidé après l'arrêt de l'App (#224)
- Tests instables (verrou de présence, SSE, cookie) ; éviction des sessions web déterministe sous Windows (dates d'usage strictement croissantes) ; arrêt propre des serveurs tmux de test (#224)
- Course de données sur la préparation d'un hôte (`prepareHost`, `canForce`) : hôte lu et écrit de façon atomique, socket et session lus sous verrou (#153)
- Panic de l'arrangement des panes (`PlanArrange`) : bornée aux panes existants, division par zéro évitée, surveillants protégés par `recover` (#153)
- Écoute web à chaud : un port pris entre l'arrêt et la nouvelle écoute est réessayé avec attente croissante, borné, et l'état est affiché (#163)
- Tests : garde d'isolation — une écriture de config ou de secrets hors d'un dossier temporaire est refusée et fait échouer la suite ; `CLAUDE_CONFIG_DIR` du processus de test isolé ; jetons factices reconnaissables (#216)

## [6.5.0] — 2026-11-20

### Added
- Masquage des teammates inactifs **par projet** : clé `PROJECT_HIDE_IDLE` de `config.conf` (`["projet"]="auto|none"`, absente = suit `TEAM_HIDE_IDLE_ENABLED`), fonction unique `HideIdleOf` pour la règle de visibilité, la carte TEAM (`teamHead.hideIdle.mode` / `.global`, `enabled` = valeur effective du projet), `projectApply.hideIdle` et `projectSettings.hideIdle` ; `teamToggle` refusé en « no hide » ; titre de la carte TEAM de la coque Linux : « default (masqués 30 s) » ou « default (désactivé) » quand le projet suit le global, « auto hide ◆ » / « no hide ◆ » pour un choix propre au projet (#209)
- CI : `scripts/ci.sh` contrôle, sur une branche `milestone/vX.Y.Z`, que `Chart.yaml` porte déjà la version du milestone (même contrôle que « Version du chart = tag » de `release.yml`) ; le désaccord est détecté à la CI de branche, plus au tag (#204)
- Carte TEAM : œil à 3 états dans le titre (ouvert = no hide, fermé = auto hide, grisé = default, suit le réglage global #188) ; clic = défilement default → auto hide → no hide, clic droit = menu des 3 états, infobulle avec la valeur globale ; écriture par `projectApply {hideIdle}` (`PROJECT_HIDE_IDLE`) et carte rafraîchie aussitôt (#209)

### Changed
- **[BREAKING]** Chart : `CL_SECRETS_DIR` n'est plus posé, le PVC `<release>-secrets` n'est plus créé et l'init `secrets-perms` est supprimé (coffre commun sous `<rootBase>/.config/claude-launcher-ng2/secrets`) ; `secrets.legacy.enabled` (défaut `true`) monte l'ancien PVC en lecture seule s'il existe (`lookup`) et pose `CL_SECRETS_LEGACY_DIR` pour la migration ; PVC conservé (`keep`) ; `secrets.persistence.*` obsolète, ignoré (#201)
- **Coffre des secrets commun** au hub, à l'exe Windows et au pod : en clair, `0700`/`0600`, sous `<CL_ROOT_BASE>/.config/claude-launcher-ng2/secrets/` ; le refus « sous la racine partagée » est supprimé ; refus d'un coffre sous un dossier de projet ou dont le chemin résolu (liens symboliques, liens pendants compris) sort de l'emplacement attendu ; écritures sous verrou fichier, journal avec l'instance (`hub`, `pod`, `windows`) ; sans ACL Windows sur un chemin UNC (#201)
- Migration au démarrage des coffres v6.4.0 (emplacement local et `CL_SECRETS_LEGACY_DIR`) vers le coffre commun ; ancien coffre conservé, écart de contenu journalisé et gardé côté coffre commun (#201)
- Secrets de projet : `<projet>/PRIVATE/`, jamais écrits par le launcher ; `kubeconfig:` par chemin admis dans le coffre ou dans un `PRIVATE/` ; `/files` ne sert pas `.config/claude-launcher*` (#201)
- Guide `ng2/docs/secrets.md` (emplacement, portée projet, migration, risque du stockage en clair) (#201)

### Fixed
- Interface native : un rafraîchissement des cartes demandé pendant une relecture lente n'est plus perdu ; il est rejoué une fois à la fin (N demandes = une reprise), avec le projet sélectionné à ce moment, au lieu de laisser la carte ancienne jusqu'au signal suivant ; jamais deux relectures en même temps, arbre jamais retardé (#210)
- Arrêt de l'exe Windows : après l'échéance de fermeture d'un surveillant de fichiers, une goroutine de fond continue de vider ses évènements jusqu'au retour de `Close` (plus de lecteur bloqué ni de handles gardés) ; l'arrêt reste borné par `fsCloseLimit` (#206)
- Cache d'état : les `<hash>.json.<n>.tmp` de plus de 24 h (écritures interrompues) sont supprimés au démarrage du suivi d'état ; les plus récents sont gardés (#205)
- Tests : `TestSSEFrozenConnectionHasWriteDeadlineAndCountsInCap` attend l'inscription des deux gestionnaires de flux (condition bornée) au lieu d'une pause fixe de 200 ms ; échéance d'écriture portée à 5 s pour que les gestionnaires bloqués ne sortent pas avant la vérification du 503 sous `-race` (#203)
- Tests : simulation du flux SSE — le délai d'abandon d'init doit suivre 8000, 16000 puis 30000 répété (suite non décroissante, plafond 30 s) ; une suite non croissante ou un plafond dépassé échoue toujours (#207)
- Tests : `stopNative` attend la fin des tâches de fond de l'App (suivies par `App.bg`, `waitBackground`) au lieu d'une pause fixe de 300 ms ; suite `web184` nettement plus rapide et sans attente passive (#208)

## [6.4.0] — 2026-11-19

### Added
- Carte TEAM : le titre affiche la version du template du projet (« tpl vX ») et un `⚠` orange si une version publiée plus récente existe ; l'infobulle indique la version disponible et `/init-project` au lancement (#199)
- Vérification GitHub de la version du template : appels authentifiés quand un jeton est disponible (`GH_TOKEN`, `GITHUB_TOKEN`, ou `config.conf`), jamais journalisé ; requêtes conditionnelles par ETag (`304` réutilise la réponse mémorisée) ; résultat partagé par poste dans `update-check.json` (écriture atomique, réutilisé pendant 10 min) (#199)
- Alerte GitHub visible en continu, orange et non masquable : « vérification GitHub impossible (quota, reprise HH:MM) » sur quota dépassé (`403`/`429`), « GitHub injoignable » sur un autre échec, y compris en coque tmux (#199)
- Interface web : bandeau « Serveur mis à jour (vX) — Recharger » quand la version du serveur change ; après un simple redémarrage du serveur, les terminaux se rattachent automatiquement à leurs sessions tmux (appel `reattach {path}` en repli à 5 s, abandon à 20 s avec « N terminaux non rattachés — recharger ») (#198)
- Interface web : bandeau « connexion au serveur perdue » pendant une coupure ; l'état est redemandé à chaque reconnexion du flux, et l'évènement `hello` est traité à l'ouverture (#198)
- Interface web : « session introuvable — rouvrir le projet » quand la session d'un terminal n'existe plus ; le bandeau se ferme avec OK et disparaît à la réouverture du projet (#198)
- Onglets de l'interface native : ordre réglable par glisser-déposer, gardé par poste dans `cl.tabOrder` ; `Ctrl+Tab` suit l'ordre affiché (#191)
- Interface web en cluster : les fichiers des projets sont servis sous `/files` (CSP `sandbox`, origine opaque) ; les sessions utilisent `CL_WEB_URL/files` ; fichiers sensibles (`PRIVATE`, `.git`, `.claude`, `.env*`, clés, identifiants d'outils comme `.git-credentials`, `.npmrc`, `.docker`, `*.p12`, `*.pfx`, `*.jks`), dossiers d'état du launcher et `_work/tmp` jamais servis ni listés ; dans `_work`, seul `_work/mockup` est servi (#174)
- Chart Helm : NetworkPolicy activée par défaut, entrée limitée aux pods du contrôleur Traefik (`networkPolicy.ingressNamespaces`, `ingressPodSelector`, `ingressCIDRs`), sur le port nommé du conteneur ; l'ingress externe est préparé mais refusé au rendu tant qu'il n'y a pas d'authentification (v7.0.0) (#200)
- Backends ssh : clés ssh par backend saisies dans les Réglages (ou générées par le launcher, ed25519), rangées dans un coffre hors partage (`CL_SECRETS_DIR`, `0700`/`0600`) ; clé privée jamais relue ni affichée, phrase de passe refusée, empreinte de l'hôte relevée puis confirmée explicitement, journal des écritures sans contenu (`<CacheDir>/secrets-journal.jsonl`) (#194)
- Image du cluster : clients `ssh`, `docker` et `podman` distant (`openssh-client`, client docker statique, `podman-remote`) ; aucun démon ni `sshd` (#194)
- Backends k8s : kubeconfig par backend, déposé dans le coffre depuis les Réglages ou donné par un chemin ; contextes listés, contenu jamais affiché ; `--kubeconfig` prioritaire sur le ServiceAccount du pod (#193)
- Chart Helm : `rbac.extraNamespaces` (Role et RoleBinding dans d'autres namespaces du même cluster), `backends.kubeconfigs`, PVC du coffre `<release>-secrets` (`keep`), `backends.docker.secretName` pour un Secret TLS docker/podman (#193, #194)

### Changed
- **Changement hub et exe** : le serveur de maquettes local (hub `8765`, exe `8766`) ne sert plus `PRIVATE`, `.git`, `.claude`, les fichiers d'identifiants, ni `_work` hors `_work/mockup` ; `/files` refuse les requêtes cross-site, sauf les sous-ressources de maquette et la navigation de premier niveau (ouverture d'une maquette par l'extension ou un lien), acceptée de toute provenance (#174)
- La version du template est comparée dans l'ordre (`VersionNewer`) ; l'état « à mettre à jour » ne vaut que si la version adoptée est strictement plus récente que celle du projet (#199)
- La question au lancement ne propose plus de retour en arrière : une cible égale ou plus ancienne que la version du projet n'est jamais proposée (#199)
- La carte TEAM affiche la version du projet (et non plus la version adoptée) ; la version adoptée ne change qu'au clic sur l'annonce (#199)
- Kubeconfig contrôlé à chaque appel de kubectl : `exec` et `auth-provider` refusés (kubectl non lancé), fichiers lus sur le poste (`client-certificate`, `client-key`, `tokenFile`, `certificate-authority`) refusés, quelle que soit la casse des clés ; avertissements `insecure-skip-tls-verify` et `proxy-url` affichés en orange (#193)
- En cluster, l'annonce de release du launcher n'est plus cliquable : elle indique « mise à jour par helm upgrade » (#198)
- Durcissement de l'ouverture et de l'arrêt : l'installation du pod d'un projet (bootstrap du conteneur) est détachée du launcher ; à l'arrêt, le launcher attend les ouvertures en cours 20 s au plus ; un pod resté à moitié installé est réparé à l'ouverture suivante (#198)
- Chart : `terminationGracePeriodSeconds` vaut 30 s au minimum (schéma), pour laisser au launcher ses 20 s d'attente (#198)
- Onglets de l'interface native : les onglets non sélectionnés ont un liseré à la couleur de leur projet ; titre et largeur restent stables à la sélection, et « agent au travail » s'affiche dans un emplacement ⚙ fixe et dans l'infobulle (#189, #190)
- Un kubeconfig illisible met le backend en erreur, sans repli sur le ServiceAccount du pod (#193)

### Fixed
- Windows : interblocage du surveillant de fichiers corrigé (probablement présent en v6.3.0, non reproduit sur un exe publié) : la mise à jour d'état et de l'arbre, et l'arrêt, se figeaient lors de créations de dossiers en rafale
- Windows : nom de projet (`CtrName`) sans correspondance corrigé ; `/files` servi sous Windows
- Arrêt borné à 25 s au pire : 20 s d'attente des ouvertures en cours, puis détachement des terminaux, sous le délai de grâce de 30 s du pod (#198)
- Courses de données sous `-race` corrigées : variables globales de réglage (délais, crochets, URL de l'API, présence, verrous), `NgVersion` et `InitSynced` lues et écrites sous verrou (#174)
- Comparaisons de versions du template corrigées : seuls les 3 premiers champs `X.Y.Z` sont comparés (`5.11.1.3` → `5.11.1`) (#199)
- Les tests n'écrivent plus dans le vrai `~` : `CL_SCRIPT` pointe vers un dossier temporaire, et une garde fait échouer les tests si `~/.template-*` est touché (#199)

### Security
- Risques acceptés (v6.4.0) : une page tierce peut exécuter un fichier `.js` d'un projet servi sous `/files` et lire ses variables globales ; les scripts de maquette ne sont pas restreints en `connect-src` (CDN et API publiques) (#174)
- Risque accepté jusqu'à v7.0.0 : l'écriture des secrets (clés ssh, `known_hosts`, kubeconfig) est permise depuis le LAN par l'ingress interne sans authentification (`web.access: none`). Une machine admise peut redéclarer un backend ssh, y déposer sa clé et son empreinte, puis faire exécuter des commandes à un hôte qu'elle contrôle. Atténuations : liste d'adresses de l'ingress, NetworkPolicy, journal des écritures, relevé d'empreinte limité aux backends déclarés. Levée par la règle R1 de v7.0.0 (session authentifiée exigée) (#194, #193)

## [6.3.0] — 2026-11-17

### Added
- Commutateur « Cacher les teammates inactifs » (Réglages › Launcher, groupe « teams ») : clé `TEAM_HIDE_IDLE_ENABLED`, activée par défaut ; désactivée, tout teammate reste visible et le délai `TEAM_HIDE_IDLE` (en secondes) est conservé (#188)
- Guide « Installer le launcher dans Kubernetes par Helm (accès interne) » dans `ng2/docs/kubernetes.md` : prérequis, valeurs, installation par empreinte, accès sans jeton, vérifications de la liste d'adresses, mise à jour et retour arrière, limites de v6.3.0 (#185)
- Mode d'accès de l'interface web : `desktop_web.access` / `CL_WEB_ACCESS` (`token` par défaut, `none` sans jeton, réservé à la boucle locale ou à une adresse publique en https) ; chart `web.access: none` par défaut (#192)
- Release : l'image du launcher est publiée multi-architecture (`linux/amd64`, `linux/arm64`) sur ghcr, avec son empreinte jointe à la release, et le chart Helm est publié en OCI sur ghcr avec son archive. La release en brouillon n'est publiée qu'une fois l'image et le chart en place. La version candidate de QUALIF est poussée dans le registre interne (#177)
- `scripts/ci.sh` contrôle le chart Helm et construit l'image du launcher sous Linux ; `CL_CI_IMAGE=0` saute l'étape image (#177)
- Chart Helm `deploy/helm/claude-launcher` (#170, #173) : StatefulSet à une réplique (arrêt de l'ancien pod avant le démarrage du nouveau), Service `ClusterIP` seul, Role limité au namespace sans ClusterRole, Ingress interne Traefik ou nginx avec liste d'adresses admises obligatoire, non vide, et HTTPS obligatoire, racine du pod en lecture seule, valeurs réservées. Déploiement QUALIF dans le namespace `claude-qualif` sur la racine dédiée `/share/MFS/ROOT/CLAUDE-PROJECTS-QUALIF` ; PROD dans `claude-ng2`
- Image du launcher pour le cluster : `ghcr.io/ccoupel/claude-launcher` (uid 1000, `bash`, `git`, `gh`, `kubectl`, sans `claude` ni `tmux`), construite par `deploy/image/build.sh` ; `CL_ROOT_BASE` obligatoire au démarrage (#167)
- Mode serveur en cluster : ServiceAccount et namespace du pod, backend k8s implicite avec `CL_K8S_VOLUMES`, diagnostic des droits un par un, jeton conservé dans le cache et jamais imprimé, arrêt propre sur SIGTERM ; `CL_UPDATE_MODE=notify` (#168)
- Connexion claude.ai depuis un pod sans `claude` : elle se fait dans un projet ouvert (`/login` dans son leader) ; une sortie réseau bloquée est signalée dans l'erreur (#175)
- Identité et cache par launcher : `CL_HUB_NAME` (nom du launcher, clé `hubs.<nom>`, identité des sessions), `CL_CACHE_DIR` (dossier de cache utilisé tel quel), `CL_IN_CLUSTER` et `CL_ALLOW_HOST_BACKEND` (#169)
- Plusieurs launchers sur une même racine : garde de nom (`CL_HUB_NAME`), écritures partagées sous verrou puis écriture atomique (`projects.json`, `settings.json`, `env.yaml`), liste des clés de `settings.json` par launcher (#176)
- Racine de base : option `--root-base <dossier>` et variable `CL_ROOT_BASE` ; la configuration, la config de claude et les projets se placent sous cette racine (`CLAUDE_CONFIG_DIR` par défaut `<racine>/.claude`). Racine invalide ou option vide refusées sans rien créer ; section « Racine de base » dans `backends` (#165, #166)
- Adresse publique de l'interface web derrière un proxy inverse HTTPS : réglage `desktop_web.url`, option `--url`, variable `CL_WEB_URL` ; hôte public strict (punycode, port par défaut retiré) ; sondes `/healthz` et `/readyz` ; exemples nginx, Caddy et Traefik dans `ng2/README.md` (#171)
- Réglages › Ce poste : les rubriques « Serveur de maquettes » et « Interface web » sont séparées. Le commutateur `desktop_web.enabled` allume ou éteint l'interface web sans effacer son adresse, sans relance du launcher (#183)

### Changed
- En cluster, le `context` d'un backend k8s est ignoré : le pod agit sur le cluster de son ServiceAccount (#168)
- Interface web derrière un proxy : le flux se reconnecte avec un délai croissant (1,5 s à 15 s) ; une session expirée (`401`/`403` sur `/api/events` ou `/api/call`) est signalée comme telle, distincte d'un refus d'hôte ou d'origine (`X-Launcher-Refusal`). Après amorçage, la page est servie en `303` sans `t` dans l'URL ; le cookie prend le préfixe `__Host-` en https (#171)
- `desktop_web` et `browser_server` s'affichent et se modifient en valeur effective pour ce poste et ce système, avec la provenance de chaque réglage (`defaults`, `hubs.<machine>`, surcharge par système). « Retour au défaut » retire le champ de toutes les couches (#183)
- `scripts/ci.sh` tient en moins de 60 s hors étape image : 56 s en moyenne sur trois passes, contre 119 s. Les tests de `ui/desktop` attendent désormais des évènements au lieu de dormir ; la couverture et le nombre de tests sont inchangés (#179)

### Fixed
- Panique corrigée : une `NewRequest` en erreur ne fait plus paniquer le launcher ; `RawBase` est modifié sous verrou et le port d'écoute est repris correctement (#187)
- Tests : `TestRelayoutLeftZeroToTenTeammates` (ui/tmux) stabilisé en attendant le répertoire du leader ; `tmux -V` est affiché par `scripts/ci.sh`. Cause du flaky non établie, à confirmer par la CI ubuntu (#186)

## [6.2.0] — 2026-11-16

### Added
- Ctrl+molette sur l'arbre des projets et sur les cartes ◈ État : tailles de texte indépendantes par zone (8 à 28), mémorisées par poste et réglables dans Réglages › Ce poste › Affichage (#150)
- Menu du projet « ⟳ Rafraîchir » (`F5`) : relit tout le projet sans les caches (conteneur ou pod, session, git, GitHub, template, consommation), avec un bandeau d'étapes en tête des cartes ; une erreur reste affichée jusqu'à `×` (#158)
- Menu du projet « Forcer la fermeture… » : proposée quand un projet ouvert ou en erreur n'a plus de conteneur, de pod ni de session (pod k8s disparu) ; confirmation avec la raison et le détail du nettoyage local ; `projects.json` n'est jamais modifié (#158)
- Coque Linux : `F5` relit le projet sélectionné, `Suppr` propose la fermeture forcée (#158)
- Carte TEAM : titre « TEAM · N · TPL vX · CLAUDE Y » (versions une seule fois), `⚠` orange sur un teammate dont la version diffère (template ou claude ; détail en infobulle sous Windows) (#151)
- En-tête des panes de teammates : bandeau vert si actif, gris si inactif, neutre pour le leader ; suit l'état sans relance ; sous Linux, une ligne de titre tmux en tête de chaque pane (`pane-border-status top`) (#152)
- Onglet Teamleaders (interface native) isolé, épinglé à gauche, sans `×` ; réduit à son icône quand les onglets de projets débordent (#162)
- Interface web dans la fenêtre native : réglage `desktop_web` (désactivé par défaut, Réglages › Ce poste › Navigateur), écoute hors boucle locale refusée sans `allow_lan: true`, bannière, régénération du jeton, sessions par cookie (`cl_session_<port>`), lecture seule pour un client web (#163)
- Organisation « leader à gauche » des panes de projet (leader et `cdp` empilés à gauche, teammates à droite) : réglage global `LAYOUT_MODE` (`top` | `left`, défaut `top`), largeur `LAYOUT_LEFT_LEADER_PCT` (20–80), exception par projet `PROJECT_LAYOUTS` (champ « Mise en page » des Réglages du projet) ; bouton de bascule à droite de la barre d'onglets de l'interface native (enregistre l'exception du projet affiché) ; remise en page sans relance, repli sur `top` si tmux refuse (#153)

### Changed
- « Fermer » du menu projet est disponible dès que la ligne est ouverte ou que sa pastille n'est pas `○` (#158)
- `scripts/ci.sh` lance `go test -race ./...` sous Linux ; il exige gcc (cgo) et signale explicitement son absence (#164)
- Carte TEAM : les colonnes de version disparaissent des lignes, la carte est plus étroite (#151)

### Fixed
- Bascule de mise en page (#153) : la latence dépassait 15 s sur un partage réseau Windows ; elle est désormais immédiate dans l'interface native (`50101a7`, `d1bd4d2`). Sous Windows, la mise en page est appliquée avant la persistance de `config.conf`, les commandes tmux sont regroupées (deux allers-retours), et les clics rapides sont sérialisés par projet : le dernier clic gagne (`dd6642f`, `ac0e3a0`)
- Course de données sur `InitSynced` et `init-project.md` pendant les vérifications de mises à jour concurrentes : protégés par un verrou (`fa200eb`)
- Les lectures git du launcher ne prennent plus de verrou (`GIT_OPTIONAL_LOCKS=0`) et n'exécutent plus `git describe --dirty` : plus de `index.lock` laissé par le launcher (#154)
- Tests : les sockets tmux de test sont isolés dans un dossier dédié ; `scripts/ci.sh` échoue sur un socket de test résiduel ou sur un `index.lock` orphelin (#154)
- `scripts/ci.sh` échoue aussi sur un socket de test laissé dans `/tmp/tmux-<uid>` (préfixes des tests seulement) (#154)
- Backend injoignable : la fermeture forcée est proposée avec un avertissement, le nettoyage reste local et aucun arrêt du conteneur n'est demandé (#158)
- Rafraîchissement des conteneurs : plus de course entre la relecture et la lecture de l'état des conteneurs (#158)
- Rafraîchissement, étape GitHub : le milestone est relu sans attendre la relecture de masse ; `gh` absent, non connecté ou dépôt sans remote GitHub = étape verte avec la raison ; une panne réelle = étape rouge avec la cause renvoyée par `gh` (#158)
- Test `TestProjectApplyForeignOwnerTimeout` : race de test corrigée (la goroutine est attendue avant de restaurer `foreignOwner`) (#164)
- Windows, dépôt sur un partage : git refusait « dubious ownership » ; le launcher autorise désormais ce seul dossier de projet, pour ses appels `git` et `gh` (`safe.directory` par appel, configuration globale inchangée). Si git refuse encore, l'étape affiche la commande à exécuter pour vos propres dépôts (#158)

### Validation
Cinq lots (#150, #154 ; #158 ; #151, #152, #162 ; #163 ; #153) ont été validés en QUALIF, chacun après revue de code, QA et contrôle de sécurité quand le lot le demandait (audit de `--web`, 78/100 puis corrections M1 et M2). La CI passe avec `go test -race` sous Linux. La réserve restante est reportée à v6.3.0 : la durée de `scripts/ci.sh` (#179, au-dessus du budget indicatif de ~60 s).
