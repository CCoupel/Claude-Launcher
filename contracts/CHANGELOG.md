# Changelog des contrats

> Changements de contrats (API, schemas) : `BREAKING` | `CHANGED` | `ADDED`. Lu par le CDP au GATE 2.

## [20261229] — v8.5.0 : progression d'ouverture en liste à coches (#466)

- **[NEW]** `user-backends.md` §5 bis « Liste à coches » : paquets (sonde groupée par tour, `dpkg-query` « install ok installed » / `apk info -e` / `rpm -q`, sous l'uid, noms revalidés) et étapes de setup cochées ; script de démarrage et `cl.boot` inchangés.
- **[NEW]** `desktop-dispatch.md` `newJob.steps[].items` (étape `démarrage`) : `{g, k, n, st, note?}`. Additif : `phase` inchangé.
- **[CHANGED]** terminal d'ouverture (maquette M1 A) : plan complet coché, paquets en colonnes (autant que la largeur le permet), séquence `ESC[<n>A` ajoutée (bornée à la zone redessinée). Paquets d'un autre gestionnaire masqués dès la première sonde (affichés ○ avant, transitoire) ; filtrage aligné sur le script (`apt-get:` refusé). Aucun `BREAKING`.

## [20261227e] — v8.4.0 : `inRegistry`, leader réglable hors registre (#451)

- **[NEW]** `desktop-dispatch.md` `team[].inRegistry`. **[CHANGED]** le leader est réglable (`editable:true`) même si le registre ne déclare pas `teamleader`. Additif.

## [20261227d] — v8.4.0 : `editable` d'un teammate (#451)

- **[CHANGED]** `desktop-dispatch.md` `teamHead`/`team[].editable` : vrai pour tout agent du registre, y compris sans template ni dossier `.claude/agents/` (compagnon créé à la volée) ; faux pour `cdp` et hors registre. Un client qui grisait « sans template » voit désormais ces agents réglables.

## [20261227c] — v8.4.0 : `limits.unlisted` (#463)

- **[NEW]** `desktop-dispatch.md` `limits.unlisted` : projets en marche sans ligne dans l'arbre, pour que la somme des catégories (`rows[].running`) + `unlisted` = `limits.running`. Absent si 0 ; rien ne casse. Libellé client : « Hors liste » (plus « Sans catégorie » : un projet sans catégorie n'existe pas).

## [20261227b] — v8.4.0 : « Défaut de Claude Code » au niveau du projet (#451)

- **[CHANGED]** `desktop-dispatch.md` `projectApply` : `model` / `effort` acceptent aussi `"default"` (le projet n'impose rien et ignore le réglage du compte) ; `projectSettings.model/effort` le renvoient. Stockage : `PROJECT_MODELS[projet]=default`, `ProjectMeta.model="default"`. Non BREAKING (valeur ajoutée).

## [20261227] — v8.4.0 : décompte « en marche » cohérent (#463)

- **[NEW]** `desktop-dispatch.md` « v8.4.0 — décompte des projets en marche » : chaque ligne `kind:"project"` de l'arbre d'un espace serveur porte `running` (booléen), vrai quand le projet compte dans `limits.running`. Les décomptes par catégorie se font sur `running`, plus sur `open`. Aucune rupture : `open` et `stopped` inchangés.

## [20261226] — v8.4.0 : réglage modèle/effort des teammates en accès web (#451 T15, #250)

> Décisions du 2026-12-26 : P6 (refus distant levé partout), P7 (ligne leader = valeur effective, « masqué par » en
> pied de menu). Aucun changement BREAKING : un refus est levé, un champ est ajouté.

- **[CHANGED]** `desktop-dispatch.md` « v8.4.0 — réglage modèle/effort des teammates en accès web » : `teamAgentSet` n'est plus refusé à distance (proxy, `none`/`token` hors boucle locale) ; `{ok:false, remote:true}` n'est plus produit ; le client ne grise plus la cellule d'après `clientInfo.remote` (toujours servi) ; `teamHead.modelEfforts` complet pour un projet `host` ouvert ; ligne leader = `teamHead.launch`, menu #250 conservé avec « masqué par : … » en pied. Les sections v6.9.0 `clientInfo` / `teamAgentSet` sont annotées.
- **[NEW]** `teamAgentSet` sur `teamleader` : champ `masked: {model, effort}` (`options` | `project` | `""`) quand une source prioritaire du lancement rend le choix sans effet ; la `note` le dit.
- **[CHANGED]** `auth.md` §2 et §4 : `teamAgentSet` passe de « Refusé en mode `proxy` » à « Projets et backends » ; il n'est plus dans `access.deny`. `v8-regle-unique.md` §11 : « commune » veut dire aussi sans refus distant. Cela résout la contradiction entre les trois contrats depuis `0d734c71` (v8.0.0), où le serveur acceptait déjà la méthode à distance.

## [20261225] — v8.4.0 : réglages personnels d'un compte admin (#450)

- **[CHANGED]** `desktop-dispatch.md` « réglages personnels d'un compte admin » : `configOpen/Validate/Save/Model/Apply` acceptent `space: "me"` ; pour `kind` `config.conf` / `env.yaml`, un admin (hors identité du poste) est alors servi par l'instance de SON identité (`config.json › conf`), comme un utilisateur. Sans `space` : inchangé (page Plateforme, coque). `secretReveal` suit la même règle (avec `space:"me"`, jamais la valeur masquée de la plateforme). Pas de BREAKING : un client sans `space` garde l'ancien comportement ; l'écran « Mes paramètres › Launcher » du client web passe à `space: "me"` (écrit désormais dans le `conf` de l'identité, que lisent les projets, au lieu du `config.conf` de la plateforme).

## [20261224b] — v8.4.0 : visibilité forcée d'un teammate (#455), modèle et effort par défaut (#451)

> Validé au GATE 2 (2026-12-24) : M1 B, M2 A, P3, P4. Aucun changement BREAKING.

- **[CHANGED]** `desktop-dispatch.md` `teamToggle` (#455) : le double-clic pose « forcé visible » (`s`) ou **retire** le choix manuel (retour à l'état calculé) ; il ne pose plus « caché à la main » (`h`, ignoré s'il existe) ; `tmux-options.md` `@cl_panevis` aligné.
- **[NEW]** `desktop-dispatch.md` `cards.team[].forced` (`""|visible`) ; `pinned` conservé.
- **[NEW]** Clés de compte `CLAUDE_MODEL`, `CLAUDE_EFFORT` (liste fermée `core.Models` / `core.Efforts`, effet `project`) ; `user-backends.md` §7 bis : rangées dans « Claude Code » (héritées en direct).
- **[CHANGED]** `projectSettings` / `projectApply` : `model`, `effort` (`inherit` = hérite du compte), `effective` avec la source ; stockage `PROJECT_MODELS` / `PROJECT_EFFORTS` (poste), `ProjectMeta.model` / `.effort` (serveur).
- **[CHANGED]** Lancement de claude : `--model` / `--effort` ajoutés seulement si la source retenue est le projet ou le compte (priorité `CLAUDE_OPTIONS` > projet > `.claude/settings.json` > compte > rien) ; aucune écriture dans `settings.json`.
- **[NEW]** `cards.teamHead.launch` : modèle et effort effectifs du leader et leur source.

## [20261224] — v8.3.0 : backends k8s cohérents admin/utilisateur, lecture fiable de backends.json (#445)
- **[CHANGED]** `desktop-dispatch.md` `refreshProject` (#448) : règle « tout relire » (jamais `ok` sur un cache), étapes `start`/`ctr`/`git`/`github`/`resume`/`claude`/`display` (`session`, `tpl`, `usage` retirés), `readAt` par étape, 30 s par projet (`code:"recent"` + `retryIn`), `refreshedAt` sur la ligne du projet, quota GitHub nommé.
- **[CHANGED]** `helm-values.md` : racine QUALIF `/share/MFS/ROOT/CLAUDE/QUALIF` (PVC `claude-projects-qualif`, `mfsSubDir=/CLAUDE/QUALIF`, PV `claude-qualif-pv-2`) au lieu de `/share/MFS/ROOT/CLAUDE-QUALIF` ; valeurs et schéma du chart inchangés.
- **[CHANGED]** `desktop-dispatch.md` `refreshProject` (#448) : backend injoignable → évènement `refresh` avec `ctr` en `err` (`msg`, `readAt` si déjà relu), étapes suivantes `err`, `done:true` ; chaque étape finit `ok` ou `err`.
- **[CHANGED]** `desktop-dispatch.md` `refreshProject` (#448) : réponse `ok:true` + `warning` quand des étapes finissent `err` (le détail reste dans l'évènement `refresh`).
- **[ADDED]** `desktop-dispatch.md` : champ `retryIn` (secondes, durée relative, absent à 0) sur la ligne du projet, à côté de `refreshedAt` (#448).
- **[NEW]** `milestones-cache.md` (#446) : fichier brut partagé `$CLAUDE_CONFIG_DIR/claude-launcher-cache/milestones/<owner>__<repo>.json` (schéma 1, fraîcheur 1,5 × 5 min, écriture atomique, `.err` et délai GitHub, relecture forcée par ⟳) ; mode serveur : source en mémoire par compte (espace + dépôt + empreinte du jeton) et reprise du fichier du panneau (P5).
- **[CHANGED]** `companion-snapshot.md` §5 : champ `milestones` (contenu brut du fichier du dépôt du projet + mtime, lecture seule, ≤ 1 Mio, omis sinon).
- **[CHANGED]** `milestones-cache.md` : `label_colors` ; `desktop-dispatch.md` « Carte Milestone » : `colors` (MsCard), `current` sur le lot/sous-lot en cours, `list` = milestones ouverts seulement, ≤ 100 (écarts E1/E2/E4/E5 du planner vs M1).
- **[NEW]** `desktop-dispatch.md` « Carte Milestone » : `milestone.list` (arbre milestones → lots → sous-lots → états → issues, règles du panneau) ; **[CHANGED]** `readAgo` = âge de la donnée retenue, `source` ajouté.
- **[REMOVED]** `milestones-v2.json` : lu en repli une version (8.3.x), puis effacé.

- **[BREAKING]** `user-backends.md` §2 : un backend `k8s` propre exige `namespace` **et** `pvc` pour **toute** identité, **admin comprise** (avant : `pvc` facultatif, admin dispensé des contrôles de forme). Un fichier déjà posé qui ne les respecte pas est refusé **en bloc** (aucun backend propre chargé ; ceux de la plateforme restent) avec un message qui nomme le backend et le champ ; audit `backend.file.refused` une fois par cause. `volumes` ne remplace **pas** `pvc` (le message de `pvc` le dit quand le backend déclare `volumes`).
- **[CHANGED]** `user-resources.md` §4.1 : `backends.json` absent = aucun réglage ; illisible / invalide = erreur nommée, démarrage refusé ; `userResourcesInfo.error` (optionnel) porte le texte. Lecture unique du fichier (backends et `defaults`).

## [20261223] — v8.2.5 : changer l'uid d'exécution ne casse plus les projets (#444)

- **[CHANGED]** `user-backends.md` §4 bis : `cl.companion.def` ne contient plus l'uid/gid. Un changement d'uid (Mes paramètres, backend) ne recrée plus le compagnon. **Les compagnons existants sont recréés une fois** à la mise à jour 8.2.4 → 8.2.5 (l'empreinte change), puis restent stables.
- **[CHANGED]** Les opérations de fichiers du compagnon (lecture, écriture, cartes, instantané, ouverture, déplacement, conversion d'environnement) opèrent sous l'uid **appliqué à l'objet du projet** (`cl.uid`, RS4) et non l'uid désiré : un projet pas encore migré reste utilisable. Uid illisible : refus nommé (« utilisateur appliqué au conteneur illisible… »), jamais un repli. Objet absent : l'uid désiré.
- **[CHANGED]** Les opérations d'identité du compagnon (`ClaudeCredPresent`, `ReadTeamConfig`, `FindProjectTeamNamed`, `ListProjects`, marqueurs d'état, nouvel essai des outils) s'exécutent sous l'uid **réel** du compagnon — celui de sa création (`CL_UID`/`CL_GID`), relu sur l'objet (label `cl.companion.uid` `<uid>-<gid>`, hors de l'empreinte `cl.companion.def`) —, ni l'uid désiré actuel ni celui du chart. Objet absent : l'uid désiré ; illisible : refus nommé (« utilisateur appliqué au conteneur illisible… »). Le nouvel essai des outils (`CL_UID`/`CL_GID`) suit la même source : tant que `.claude` est à l'ancien uid, la présence du jeton Claude n'apparaît plus « absente ».
- **[ADDED]** Plafond de recréations automatiques `obsolete` : 3 par compagnon, **sans fenêtre de temps** (rien ne reprend seul) ; au-delà, état `error{kind: loop}` (compagnon en marche **utilisable**), audit `backend.companion.error` `kind=loop` une fois par série, plus aucune recréation automatique tant que la série dure ; « Recréer » ou une modification de configuration relance le décompte.
- **[ADDED]** Audit `backend.companion.recreate` `cause=obsolete` : champs `old` (empreinte relue), `new` (calculée), `run_as` (uid:gid), `src` (`backend` | `user` | `platform`).

## [20261222b] — v8.2.4 : ressources et uid/gid hérités de l'utilisateur (#438)

- **[CHANGED]** `user-resources.md` §3, §6.1 : un projet créé en 8.2.4 porte l'étiquette `cl.res=1` (hérite de tout) ; `res` n'est écrit qu'à la première valeur propre (et non `{"v":1}` à la création).
- **[NEW]** `user-resources.md` : niveaux plateforme → Mes paramètres → backend propre → projet, champ par champ, pour
  les ressources (k8s : demandes et limites CPU/mémoire, stockage éphémère ; docker/podman : cpus, memory, pids_limit,
  shm_size, gpus) et l'utilisateur (uid/gid : Mes paramètres ou backend, **jamais par projet** — écart à l'issue, §0 ;
  appliqué aussi aux backends de la plateforme ; `local-admin`, identité du hub, garde l'uid du chart : `defaults.run_as` refusé `code: hub`, P7).
  Un launcher natif en mode B refuse de démarrer si le `.claude` de son identité n'appartient pas à son uid. Hérités en direct, appliqués au prochain
  démarrage de chaque projet sans valeur propre. Stockage U : `defaults.resources` / `defaults.run_as` du
  `backends.json` de l'identité ; J : champ `res` de l'état du projet (`cl.meta` / `state.json`). Label `cl.uid`.
- **[NEW]** notice « à redémarrer » (§5) : `projectSettings.restart`, champ `restart` des lignes du snapshot ; réponse
  `restart` de `configApply`. Pastille dans l'arbre, bandeau dans la page du projet, liste après enregistrement.
- **[NEW]** `user-resources.md` §7 : changement d'uid = migration du propriétaire par le script de démarrage
  (`CL_PREV_OWNER`, `chown -R --from`, budget 15 min, reprise), refusée tant qu'un autre projet du même backend tourne
  sous l'ancien uid. `cl.boot` 7 → 8.
- **[NEW]** méthode `userResourcesInfo` ; audit `user.resources`, `project.resources`, `project.owner`,
  `container.resources`.
- **[CHANGED]** `users.runAs` du chart devient le défaut de toutes les identités, et non plus leur uid commun
  (`helm-values.md`, `v8-regle-unique.md` ; ADR 0003 Q2 révisée par l'ADR 0004, proposé). Aucune valeur de chart
  ajoutée.
- **[CHANGED]** `user-backends.md` : PC1 levé pour les ressources et l'uid ; ordre de l'uid (§5 bis) ; « Aucun doublon
  d'écran ». `projectSettings.options` (`inherited`, `override`, `runAs.from` ; `runAsDefault` retiré),
  `projectApply.options` (`""` = hériter ; `runAs` refusé nommément, il l'était déjà) ; `defaults` d'un utilisateur
  accepte `resources` et `run_as`.
- Aucun **[BREAKING]** : sans réglage de l'utilisateur, aucun objet n'est modifié (projets existants classés champ par
  champ, §8) ; `runAsDefault` n'était lu que par l'interface livrée avec le launcher. Changement de comportement
  assumé : un défaut de ressources ou d'uid modifié se propage désormais aux projets existants (PC1). Aucun plafond de
  ressources (P5).

## [20261222] — v8.2.4 : étapes setup / on_start, une étape = un shell (#437)

- **[NEW]** `env-steps.md` : un élément de `setup` / `on_start` est une chaîne (une ou plusieurs lignes) ou un objet `{ name, run: [...] }` ; une étape = un seul script `bash -e -c` (repli `sh -e -c`), démarré dans le dossier du projet ; `timeouts.setup_command` par étape ; progression et message d'échec par étape (`setup en échec : <libellé> — <commande> (code N)`).
- **[CHANGED]** `user-backends.md` 4 ter : `CL_SETUP` / `CL_SETUP_COMMON` transmettent une étape par jeton (`<b64 libellé>:<b64 texte>`, séparés par une espace) ; `cl.boot` `6` → `7` ; un conteneur de `cl.boot` < 7 reçoit l'ancienne forme. Conteneurs de l'admin : `bootstrap.sh` et `on_start` par étape, même règle (P1, ADR 0003).
- **[NEW]** `env-steps.md` §5.1 : variable `CL_STEPS_V2` (`1` si au moins une étape objet ; elle choisit le texte d'empreinte des marqueurs `setup-*` ; validée strictement et effacée en fin de script). §6 et ES6 : deux exceptions marginales au marqueur `H` (chaîne blanche ; chaîne multi-lignes finissant par `\n` qui n'est pas la dernière de son groupe). Le `setup` y est rejoué une fois ; `cl.env` et `CL_SETUP_HASH` ne changent pas.
- **[NEW]** `env-steps.md` §7.1 : éditeur texte à blocs (maquette M2 B) — seules les lignes `##` séparent les étapes : `## nom` (étape nommée), `##` (chaîne), texte sans `##` = une seule étape chaîne ; échappement `\##` et `\`.
- **[CHANGED]** `desktop-dispatch.md` : `setup` / `on_start` de `projectSettings.env`, `kind: "env.yaml"`, `envTrustInfo.spec` = tableaux `string | {name, run}` sous leur forme d'origine ; `merged` et `risk.exec` par étape.
- Aucun **[BREAKING]** : chaînes toujours acceptées, fichiers inchangés → empreintes (`cl.env`, `CL_SETUP_HASH`, marqueurs `setup-*`) et approbation inchangées. Seule la remise à niveau des scripts de démarrage rejoue le `setup` une fois (P1, P2 : accepté au GATE 2). Un launcher < 8.2.4 refuse une étape objet.

## [20261222] — v8.2.4 : droits des conteneurs de projets (#436)

- **[NEW]** `container-security.md` : profil de droits d'un conteneur de projet (capacités en liste blanche FSETID, KILL, MKNOD, NET_ADMIN, NET_BIND_SERVICE, NET_RAW, SETFCAP, SETPCAP, SYS_ADMIN, SYS_CHROOT ; préréglage buildah = jeu par défaut des `RUN` de buildah + SYS_ADMIN, MKNOD (§2.4) ; seccomp `RuntimeDefault` | `Unconfined` ; AppArmor `RuntimeDefault` | `Unconfined`), préréglages `base` et `buildah`, empreinte `cl.sec`, niveau PSA requis. Stockage `<config>/container-security.json` (défaut global + surcharge par identité qui **s'ajoute** au défaut : profil effectif = union, le plus permissif l'emporte pour seccomp et AppArmor), échec fermé vers la base. Profil appliqué au prochain démarrage d'un projet, sans signalement.
- **[NEW]** méthodes R1 `containerSecurityGet`, `containerSecuritySetDefault {profile, rev}`, `containerSecuritySetIdentity {id, profile|null, rev}` ; audit `containersecurity.default`, `containersecurity.identity`, `containersecurity.unreadable`, `container.security`.
- **[CHANGED]** `user-backends.md` §5 bis : le constructeur dédié pose le profil de l'identité (k8s : `capabilities.add`, `seccompProfile`, AppArmor, annotation `cl.sec` ; docker/podman : `--cap-add`, `--security-opt` restreint à `seccomp=unconfined`, `apparmor=unconfined`, `label=disable`, label `cl.sec`). La liste « Jamais » reste entière pour la saisie de l'utilisateur. Profil base : manifeste et argv identiques à la v8.2.3 (au label près).
- **[CHANGED]** `checkCreateArgs` : `--security-opt` n'accepte plus que trois valeurs (resserrement ; aucune valeur produite aujourd'hui n'est concernée).
- **[NEW]** `desktop-dispatch.md` : `projectSettings.containerSecurity` (lecture seule, profil effectif), refus PSA nommé au démarrage (`FailedCreate`).
- Aucun **[BREAKING]** : sans action de l'administrateur, aucun objet n'est recréé ni patché. Retour arrière vers 8.2.3 : les objets créés avec plus de droits les gardent jusqu'à leur recréation (procédure documentée).

## [20261221] — v8.2.4 : compteur de projets par catégorie (#435)

- **[CHANGED]** arbre des projets (rendu web, `app.js` `renderTree`) : « Nom (ouverts/total) » en grisé (`dim catcount`) après le nom de chaque catégorie. Calculé côté client depuis `rows[]` du snapshot (aucun champ ni méthode ajouté) : descendants de type `project` de la catégorie, ouvert = `open`, tous les projets du snapshot comptés (catégorie repliée ou filtre sans effet), catégorie vide « (0/0) ». Coque tmux inchangée.

## [20261221] — v8.2.3 : réglage par projet « aucun jeton claude » (hotfix)

- **[CHANGED]** `user-card.md` : pastille d’état des teammates à trois états (déclaré ○ gris, spawné ● plein, actif ● vert) ; actif = `isActive` du `config.json` de la team (même source qu’en v7.2). Aucun champ de contrat modifié (`TeamRow.active` existant).
- **[CHANGED]** `user-card.md` : le launcher impose `"teammateMode": "tmux"` dans le `settings.json` de claude de chaque identité (idempotent, autres clés conservées) : sans ce mode (`in-process`), claude n’écrit ni pane ni `isActive` (#433).
- **[NEW]** `desktop-dispatch.md` / `user-backends.md` §8, §11 : méthode `projectClaudeNoTokenSet {path, on}` (classe projet) ; `projectClaudeTokenStatus` gagne `noToken: bool`. Marqueur `_claude/projects/<pid>/notoken`. Défaut faux : aucun BREAKING, additif.
- **[NEW]** `user-backends.md` §8, §11 / `desktop-dispatch.md` : jeton GitHub propre à un projet — `projectGithubTokenStatus`, `projectGithubTokenSet {path, token}`, `projectGithubTokenDelete {path}` (coffre `_github/projects/<pid>/`, chiffré CLV1, liste fermée `vaultClosedRE` étendue). Résolution projet > identité > aucun. Additif.
- **[CHANGED]** `user-backends.md` §8 : descriptif des droits du jeton GitHub (fine-grained : Contents, Issues, Pull requests, Actions en lecture/écriture, Metadata en lecture ; classique : `repo` + `workflow`) affiché dans la saisie du jeton de l'utilisateur et du projet. Documentation / interface, aucun BREAKING.
- **[CHANGED]** `user-backends.md` §8 : résolution du jeton claude d'un projet, étape 0 « réglage `noToken` → aucun jeton » ; exclusion mutuelle avec le jeton propre du projet.

## [20261219b] — v8.2.2 : `+` final admis dans les noms de paquets (#426)

- **[CHANGED]** `user-backends.md` (nom de paquet, profil strict) : motif `^[A-Za-z0-9]([A-Za-z0-9._+-]{0,98}[A-Za-z0-9+])?$` ; un `+` final est admis (`libstdc++`), `.` `_` `-` finaux restent refusés. Assouplissement, aucun BREAKING.

## [20261218b] — v8.2.1 : détection automatique des backends supprimée (#421) — LOT-2.2

- **[CHANGED]** `backends.json` (`loadBackendsData`) : une première installation **sans** `backends.json` n'a plus de backend conteneur détecté dans le PATH (docker/podman) ; seul `host` est implicite. Un backend docker/podman/k8s doit être déclaré. Règle : tous types, trois états. Mode pod inchangé (k8s implicite). Changement de comportement visible à l'installation, pas de champ modifié : aucun BREAKING de schéma.

## [20261219] — v8.2.1 : parité de la carte utilisateur et changement d'image (#419) — LOT-2.2

- **[CHANGED]** `desktop-dispatch.md` `projectApply` (image, projets de l'utilisateur) : l'image est lue depuis `env.json` (jamais comparée à l'objet du backend). Si l'image change : contrôles bloquants avant toute écriture (liste d'images autorisée, conflit) ; **session ouverte** → réponse `{ok:false, recreate:{token, lost, kept, sessionOpen:true, changes:[{key:"image",from,to}]}}` sans rien écrire, jeton 10 min lié au projet et à l'image ; rappel avec `confirm:<token>` → écriture de `env.json` (re-scellée seulement si l'ancien contenu était approuvé, sinon écrite **sans sceau**, sans refus) puis recréation (k8s : patch image du StatefulSet + recréation du pod, `ImagePullBackOff` → retour à l'ancienne image ; docker/podman : recréation avec rétablissement de l'ancien conteneur) → `{ok:true, applied:"recreated"}`. Échec de l'image : `{ok:false, applied:"image-rolled-back", msg}`, ancien `env.json` et son sceau restaurés (`restoreFailed:true` si la restauration échoue). Projet fermé : pas de jeton. Hors changement d'image : aucune recréation (`env.json` édité à la main compris). Le refus `env.notApproved` n'existe plus. Aucun BREAKING (champs additionnels).
- **[CHANGED]** `user-card.md` (carte Projet d'un projet de conteneur) : l'indicateur « template » est calculé depuis l'instantané (géré = registre d'agents, version = `.template-source.json`) ; nouvel état « géré par template (version inconnue) ». Additif.
- **[NEW]** `user-card.md` : sources uniques de la carte d'un projet de conteneur (fichiers par le compagnon, panes par tmux), fusion unique ouvert / non ouvert, versions, image, caches (60 s fichiers, 5 s team), marque `stale`.
- **[CHANGED]** `user-backends.md` §4 bis : opérations nommées du compagnon sur `/space/.claude` (lecture seule) : `ReadTeamConfig(team)` et la recherche de la team d'un projet — `-f`/`! -L` à chaque segment, `realpath` sous `teams/`, ≤ 64 Kio, JSON valide, jamais `inboxes/` ni un autre fichier de `.claude`.

## [20261218] — v8.2.1 : instantané compagnon regroupé (#398) — LOT-2.1

- **[NEW]** `companion-snapshot.md` : `ProjectFiles.Snapshot` (un exec compagnon : configuration, agents, source du template, `env.json`, carte git), gardes de `Read`, cache 60 s par projet avec invalidation (agent, Réglages, ouverture/fermeture), dernier instantané `stale` en cas d'échec. Aucun changement de méthode du dispatch ni de champ existant : **aucun BREAKING**.

## [20261217] — v8.2.1 : correctifs prod 8.2.0, LOT-1 (#416 #400 #393 #417 #418) — plan `.claude/workflow/plan-8.2.1.md`, GATE 2 du 2026-12-17

- **[CHANGED]** `user-backends.md` §4 bis (P1, #416) : le compagnon monte aussi `<identité>/.claude` en **lecture seule** sur `/space/.claude` (k8s : 2e `volumeMount` `subPath` `readOnly` ; docker/podman : `--mount …,subpath=<id>/.claude,readonly`) — la règle « jamais `.claude` » est levée. Seules des opérations nommées y lisent : `ClaudeCredPresent` (présence et taille non nulle de `.credentials.json`, `! -L`, rend oui/non, **jamais le contenu**). Le montage entre dans `cl.companion.def` : **chaque compagnon est recréé une fois** à la mise à jour.
- **[CHANGED]** `user-backends.md` §8 (#416) : coffre sans jeton claude + connexion `/login` présente (constatée par le compagnon) → aucune note `claude-absent` ; compagnon indisponible → aucune alerte. Réponse `projectClaudeTokenStatus` : champ additionnel `login: true` quand `source` = `none` mais la connexion existe.
- **[CHANGED]** `auth.md` §2 (#418) : le jeton de connexion n'est **plus** déclaré expiré après 8 h ; expiré seulement sur preuve (401 de `GET /user`, au plus un contrôle par 30 min et par valeur, hors requête) ; oauth2-proxy ne transmet pas d'en-tête d'expiration. Réponse `githubTokenStatus.oauth` : `expires` retiré au profit de `expired` (booléen) ; `expires` présent seulement si GitHub l'annonce. `available:false` : « non transmis par la plateforme ». Aucun BREAKING (champ additionnel côté lecture).
- **[CHANGED]** (#393) `backends.json` : un hub dans un pod n'ajoute aucun backend `host` implicite ; un `host` déclaré n'est plus écrasé. Mode poste inchangé.
- Corrections sans changement de contrat : #400 (reconnaissance de l'évènement `state` sous ses deux formes de sérialisation), #417 (`tpl` stable entre les deux flux d'un abonné admin non-poste).

## [20261215b] — v8.2.0 : configuration en JSON, repli YAML (#408) — plan `_work/reports/planner-plan-v8.2.0-r5.md`, décisions P5-P8 du 2026-12-15

- **[BREAKING]** `config-json.md` §6 (retour arrière) : à la première lecture par la 8.2.0, `backends.yaml` (plateforme et identités), `env.yaml` du launcher, `users/<id>/env.yaml` et `env.yaml` / `env-template.yaml` de **tous** les projets (règle générique, P9) sont **convertis en JSON**, et le YAML est déplacé en `<nom>.yaml.back_<AAAAMMJJ>`. Un launcher 8.1.x ou plus ancien sur la même racine ne trouve plus ces fichiers. Retour arrière : recopier les `.back_<date>` et retirer les `.json` (procédure dans `docs/migration-v8.md`).
- **[NEW]** `config-json.md` : lecture JSON (fait foi, YAML ignoré sans avertissement), sinon conversion du YAML (verrou `O_EXCL`, écriture atomique, vérification d'équivalence, sauvegarde jamais écrasée), sinon repli YAML en mémoire ; YAML invalide ou écriture impossible → YAML jamais détruit ; écriture toujours en JSON ; éditeur texte « Éditer en JSON » ; sceau d'approbation #215 recalculé seulement pour un environnement déjà approuvé (une conversion n'approuve jamais) ; un YAML qui réapparaît à côté du JSON est ignoré (ni lu, ni converti, ni déplacé) — risque accepté : un template encore en YAML est ignoré en silence ; audits `config.converted`, `config.convert.failed`, `config.yaml.ignored` (discret), `env.trust.converted`.
- **[CHANGED]** `user-backends.md`, `launcher-env.md`, `backends-remote.md`, `desktop-dispatch.md` : `backends.yaml` / `env.yaml` y désignent le fichier logique, lu selon `config-json.md`. Les identifiants `kind` de l'API de configuration sont **inchangés** (`path` / `label` donnent le fichier réel).
- Adaptation du template (autre dépôt, faite par l'utilisateur, non bloquante) : `env-template.json`, agent `infra` sur `env.json`, `.gitignore` des `.back_*` ; voir le plan r6.

## [20261215] — v8.2.0 : relance automatique du compagnon de fichiers (#405) — plan `_work/reports/planner-plan-v8.2.0-r2.md`, GATE 2 du 2026-12-15

- **[CHANGED]** `user-backends.md` §4 bis (P1) : le compagnon est créé **dès l'ajout d'un backend**, même sans projet (avant : au premier projet). La règle « sans projet, aucun compagnon, aucune commande vers le backend » est supprimée : la réconciliation de chaque minute couvre chaque backend déclaré (hors pause et pool `refused`). Création en tâche de fond, jamais dans `userBackendAdd` ; backend mal configuré → état `error` visible, ajout jamais bloqué. À la mise à jour, les backends déjà déclarés sans projet reçoivent leur compagnon (création, pas de recréation).

- **[CHANGED]** `user-backends.md` §4 bis « Relance automatique après modification d'un backend » : toute écriture du `backends.yaml` d'une identité (ajout, suppression, modification, pause) ou d'un identifiant de backend déclenche une passe de réconciliation de cette identité dans les 2 s (avant : passe de chaque minute seulement, et « Recréer » obligatoire pour un changement hors définition). Le placement (`pod.nodeSelector` / `pod.affinity`, seulement quand ils sont renseignés) entre dans `cl.companion.def` ; un changement d'emplacement (contexte, kubeconfig, namespace, adresse, machines du pool, TLS) supprime l'ancien compagnon par l'ancienne configuration puis le recrée sur le nouveau site. Rétrocompatible : aucune méthode ni aucun champ nouveau ; empreinte inchangée sans placement (pas de recréation en masse) ; champ `cause` ajouté à l'audit `backend.companion.recreate`.
- Aucun changement de contrat pour #404 (écran fractionné) : frontal seul, méthodes existantes (`termResize` par projet, `select`).

## [20261214] — v8.1.1 : réseaux privés par compte (#387)

- **[ADDED]** `accounts.md` §10 : option `allowPrivate` par compte (registre) ; règle effective « `users.allowPrivateNetworks` global OU option du compte » ; méthode R1 `accountSetAllowPrivate {id, allow: true|false|null}` ; champ `allowPrivate?` de `Account` ; journal `account.allowPrivate`.
- **[CHANGED]** `user-backends.md` §3 : le message de refus d'une adresse privée cite aussi l'option du compte. Aucune plage supplémentaire n'est admise (loopback, link-local, métadonnées restent refusés).

## [20261212b] — v8.1.0 : comptes, inscription, limites, coffre chiffré, état par navigateur (#261 #278 #246 #279 #287 #260) — plan `_work/reports/plan-v8.1.0.md`, GATE 2 du 2026-12-12

- **[BREAKING]** `auth.md` §10, `helm-values.md` v8.1.0 : avec `auth.registration.enabled: true` (défaut `false`), `--github-user` est omis et **tout compte GitHub authentifié franchit oauth2-proxy** ; le launcher filtre seul (registre, refus fermé). La GitHub App doit admettre « Any account ».
- **[BREAKING]** `user-backends.md` §7 : les jetons du coffre (`_claude/*`, `_claude/projects/*`, `_github/*`, `approval.key`) sont **chiffrés au repos** (`CLV1`, AES-256-GCM) et migrés au démarrage : **illisibles par une 8.0.0**. Retour arrière : `migrate vault --decrypt` avant de redescendre.
- **[BREAKING]** `auth.md` §10 : `X-Launcher-Refusal: user` n'est plus émis ; il est remplacé par `account-<état>` (`unknown`, `pending`, `suspended`, `rejected`, `revoked`), et `registry` (`503`) quand le registre est illisible.
- **[BREAKING]** `user-backends.md` §11, `auth.md` §10 : méthode R1 `userList` **retirée**, remplacée par `accountList`.
- **[CHANGED]** `user-backends.md` §8 : la règle « un seul jeton claude, global à l'utilisateur » est remplacée par l'ordre jeton du projet > jeton de l'utilisateur > identifiants du poste.
- **[CHANGED]** `accounts.md` §7 : la suspension et la révocation d'un compte **arrêtent ses projets en marche** sur tous ses backends, en meilleur effort, avec un résultat par projet (`stopped`). Rien n'est supprimé.
- **[CHANGED]** `accounts.md` §9, `helm-values.md` : `users.maxProjects` est compté sur **tous** les backends du compte (plateforme, backends et pools de l'utilisateur, `host`), ce qui corrige le compte par backend. Il s'applique aussi aux admins et à `local-admin` (P4).
- **[CHANGED]** `desktop-dispatch.md` v8.1.0 : la sélection, la carte rafraîchie et l'équipe sont tenues **par client** (cookie `cl_client`, `native` pour la fenêtre), et non plus par identité. Les évènements `cards` / `team` ne vont qu'aux flux du client concerné.
- **[CHANGED]** `user-backends.md` §7 (revue LOT-3) : marqueur `.encrypted` (clair refusé une fois le coffre chiffré), clé maîtresse jamais recréée en silence quand des chiffrés existent, `approval.key` jamais régénérée sans clé, preuve de vie `instance.alive` pour `--decrypt`, audit `vault.approval.regenerated` / `vault.plaintext.refused`.
- **[NEW]** `accounts.md` : registre `<config>/users/registry.json` (états `pending`, `active`, `suspended`, `rejected`, `revoked`), comptes Helm prioritaires (état et rôle non modifiables), page `GET`/`POST /access-request`, méthodes R1 `accountList`, `accountDecide`, `accountSetRole`, `accountSetState`, `accountRevoke`, `accountStopProjects`, `accountForget`, `accountSetLimits`, audit `account.*`.
- **[NEW]** `accounts.md` §9 : limite des projets en marche (`users.maxRunningProjects`, défaut 5) et surcharge des deux limites par compte ; refus `limit-projects` / `limit-running` ; champ `limits` de l'instantané (`desktop-dispatch.md`).
- **[NEW]** `user-backends.md` §8, §11 : jeton claude propre à un projet, méthodes `projectClaudeTokenStatus`, `projectClaudeTokenSet`, `projectClaudeTokenDelete`.
- **[NEW]** `helm-values.md` v8.1.0 : valeurs `auth.registration.enabled`, `auth.registration.maxPending` (20), `users.maxRunningProjects` (5) ; Secret `<release>-vault-key` (clé `vault-key`, `randAlphaNum 64`, lookup + keep), monté en lecture seule sur `/var/run/claude-launcher/vault/vault-key` dans le seul conteneur `launcher`.
- **[NEW]** `launcher-env.md` v8.1.0 : variables réservées `CL_AUTH_REGISTRATION` (`1`), `CL_AUTH_MAX_PENDING`, `CL_USERS_MAX_RUNNING_PROJECTS`, `CL_VAULT_KEY_FILE` (et `CL_USERS_MAX_PROJECTS` désormais réservée). Clé maîtresse : format (ASCII imprimable, 32 à 1024 octets, entrée de HKDF) et source par mode (Secret, `~/.config/claude-launcher-ng2-key/vault.key`, `%LOCALAPPDATA%\claude-launcher-ng2-key\vault.key.dpapi`) ; sous-commandes `migrate vault --decrypt|--encrypt`.
- **[NEW]** `desktop-dispatch.md` v8.1.0 : `clientInfo.accounts.pending` et évènement `accounts` (pastille des demandes en attente, admins).
- **[CHANGED]** `v8-regle-unique.md` §12 : addendum (rôle tiré des listes puis du registre, limites pour toutes les identités, clé du coffre en mode poste et sur le hub, `migrate --check` étendu).
- Hors périmètre, décision P6 : kubeconfig et certificats TLS restent en clair ; pas de `emptyDir` ni de `CL_RUNTIME_DIR`.

## [20261212] — v8.0.0 LOT-2 (#262)

- **[CHANGED]** `helm-values.md` §v8.0.0 : `networkPolicy.projects.allowSameIdentity` **non implémenté, reporté** (clé retirée du chart et du schéma, aucun droit `networkpolicies` dans la Role). `networkPolicy.projects.enabled` commande seul les politiques `<release>-projects` et `<release>-projects-files`, indépendamment de `networkPolicy.enabled`.

## [20261210c] — v8.0.0 V0 : règle unique et isolation par identité (#295) — plan `.claude/workflow/plan-v8.0.0.md`, ADR 0003

- **[BREAKING]** `v8-regle-unique.md` §1 : une seule pile de gestion de projet ; identités `github-<id>`, `local-admin`, `local-<utilisateur>` ; l'admin = identité + capacités (`server`, `platform-backends`, `lan`, `host-path`) ; `_admin` supprimé ; une instance par identité, admin comprise.
- **[BREAKING]** §1.3 / `helm-values.md` : `users.enabled` / `CL_USERS_ENABLED` **supprimé** (plus d'espace commun) ; une valeur posée → échec du rendu Helm, `CL_USERS_ENABLED=false` → refus de démarrer ; accès restreint par `auth.users` (inchangé).
- **[BREAKING]** §2 : arborescence `<stockage>/<identité>/PROJETS/<cat>/<proj>` et `<identité>/.claude` (Q1) ; profondeur fixe 2 ; état par identité `<config>/users/<identité>/` pour tous (`admins/<compte>/` fusionné) ; `projects.json` et le `trust.json` commun ne sont plus lus.
- **[BREAKING]** §3 : objets `cl-<h8(identité)>-<cat>-<proj>`, `cl.user` pour tous ; **ancien format non lu** ; constructeur unique en liste blanche + capacités ; `/space` dans tous les conteneurs (Q3) ; uid **2000** pour toutes les identités en mode serveur (Q2).
- **[BREAKING]** §4 : backend de la plateforme `pvc:` ; `volumes:` et `CL_K8S_VOLUMES` ne sont plus lus ; stockage `path:` (bind) réservé à la capacité `host-path`.
- **[BREAKING]** §5 / `user-backends.md` §4 bis / ADR 0002 : compagnon pour toutes les identités, réconciliation au démarrage du serveur (#381) ; montage `<identité>/PROJETS` ; **repli « moteur ancien » supprimé** (P5) : `error{kind: engine}`, `claudeVisible` et `backend.companion.fallback` retirés.
- **[NEW]** §5.3 : adaptateur local (backend `host`, mode poste) derrière l'interface fichiers du compagnon, mêmes gardes.
- **[CHANGED]** §5.4 : `/files`, déplacement et lecture des cartes par le compagnon ; repli de lecture dans le conteneur du projet supprimé ; aucune lecture directe de la racine en mode serveur (#298).
- **[BREAKING]** §6 : `trust.json` scellé par projet pour tous ; approbations de l'ancien espace admin perdues (P3).
- **[CHANGED]** §7 (ex-V4) : modes A et B adaptés à la racine d'identité (`PROJETS/` + `.claude`) ; état du launcher hors du dossier d'identité en mode B ; hub de la racine partagée en mode B, `IDENTITY=local-admin`, uid 2000.
- **[NEW]** §8 : `migrate --check` (lecture seule, codes 0/1/2, `--json`) ; bascule uid 2000 par Job `chown` (idempotent, retour arrière) ; projets de l'ancien espace admin → `local-admin` (P1).
- **[NEW]** §9 : isolation du stockage (#316) ; NetworkPolicy statique `<release>-projects` (#262), qui refuse toute entrée vers les pods de projet et les compagnons, option par identité désactivée par défaut.
- **[BREAKING]** `helm-values.md` §v8.0.0 : `runAsUser/runAsGroup` 2000 (ordre launcher arrêté → Job `chown` → upgrade) ; `users.runAs` vaut pour toutes les identités ; **[NEW]** `volume.mount: state` (le pod ne monte plus que `.config`), `platformBackend` (`pvc:`, remplace `CL_K8S_VOLUMES`), `networkPolicy.projects`, `migration.chown` (Job ponctuel, cibles relatives, idempotent).
- **[BREAKING]** §10 / `web-server.md` : `/files/_admin/…` → `404` sans redirection (P4) ; segment = login GitHub ou `local-admin` ; servi par le compagnon, projet arrêté compris.
- **[CHANGED]** §11 / `desktop-dispatch.md` : méthodes de projet communes ; `teamAgentSet` commune (écriture par l'interface fichiers) ; **[REMOVED]** `execApply`, implémentations admin des méthodes de projet.
- **[CHANGED]** renvois v8 en tête de `user-backends.md`, `project-delete.md` (« admin : en local » retiré), `web-server.md`, `desktop-dispatch.md`, `launcher-env.md`, `auth.md`, `helm-values.md`.

## [20261210b] — v7.2.0 : retrait du repli des anciennes adresses `/files` (#284, Q1bis)

- **[BREAKING]** `web-server.md` §Q1bis : les anciennes formes `/files/<catégorie>-<projet>/…`, `/files/<catégorie>/<projet>/…` et `/files/<projet>/…` répondent `404` (plus de `301`, jamais `403`) ; la forme courante et son `301` « sans `/` final » sont inchangés.

## [20261210] — v7.2.0 : « Voir le backend » (correctif de la QA Chrome 7.2.0.5, #372)

- **[CHANGED]** `user-backends.md` §6 « Voir le backend » : présélection du backend du projet par nom exact (`envBackend` puis `backend`), égalité stricte, demande consommée à l'ouverture (jamais reportée) ; test `pj_tab343` (#372) et `pj_delete344` (#373).

## [20261208] — v7.2.0 LOT-3 : mineurs de la revue et de l'audit LOT-6 (#365)

- **[CHANGED]** `user-backends.md` §6 : `badTextRune` filtre aussi U+2028/2029, U+200B–200D, U+FEFF ; masquage des phases : `pass`/`passphrase`/`pat`/`cred`, `echo <secret> |`, options courtes `-u`/`-p` (liste blanche étroite) ; réduction de `cl.meta` : cause à 120 puis 60 caractères avant de vider l'équipe.
- **[CHANGED]** `user-backends.md` : limite connue du masquage des phases — mots de passe en argument POSITIONNEL (`htpasswd -b`, `mysqladmin password`…) non détectables ; à fournir par variable d'environnement ou fichier de secret (#365).
- **[CHANGED]** `user-backends.md` §6 : masquage des phases — normalisation (invisibles, espaces exotiques, pleine chasse) AVANT le masque, cause d'arrêt masquée, valeurs à guillemets mixtes/espace échappée (audit court LOT-3, #365). `project-delete.md` : garde admin = projet connu + protégé par ses projets imbriqués, `RemoveAll` local exige un chemin absolu nettoyé.
- **[CHANGED]** `user-backends.md` §6 : valeur à guillemet non fermé masquée jusqu'à la fin de ligne, marques combinantes retirées avant le masque ; limites connues : homoglyphes et secrets sans clé reconnaissable (vérification security LOT-3, #365).
- **[CHANGED]** `user-backends.md` §6 : guillemet non fermé masqué aussi sans `=` (`PASS "abc S`, `-p"abc S`), cause d'arrêt masquée avant le nettoyage de `ScrubMessage` (#365).
- **[CHANGED]** `user-backends.md` §6 : jeton coupé par un invisible/combinant reconnu en entier (ScrubMessage sur la copie normalisée, original rendu seulement si rien n'a changé) ; guillemet non fermé multi-ligne et `su -c 'cmd -pS` analysés (#365, #375).
- **[CHANGED]** `project-delete.md` : Windows — valeur épinglée de `core.hooksPath` = fichier nul du système (`NUL`), chemin réel comparé sans tenir compte de la casse (CI Windows #365/#373).
- **[CHANGED]** `user-backends.md` §6 : env.yaml illisible (compagnon indisponible) ≠ « absent » : `envLocked`/`envLockReason`/`envUnreadable`/`envBackend`, enregistrement refusé ; échecs d'exec du compagnon traduits en causes nommées (jamais « exit status N »). `project-delete.md` : codes 16/17 du script de suppression (QA Chrome 7.2.0.4, #372/#373).
- **[CHANGED]** `project-delete.md` §2.6 : suppression locale revérifiée avant `RemoveAll` (F2) ; `Depth` pour la garde de l'admin (I3).

## [20261207] — v7.2.0 LOT-2 : conteneur compagnon de fichiers (#363) — plan `plan-v7.2.0.md`, ADR 0002

- **[NEW]** `user-backends.md` §4 bis « Routage des fichiers d'un projet » (LOT-2.2, #372) — toute lecture/écriture de fichier du dossier d'un projet par le compagnon, ouvert ou fermé ; écriture de `env.yaml` avec condensé attendu (`conflict`) ; verrou d'écriture par projet ; `cl-tmux.conf` dans `/tmp` du conteneur du projet ; compagnon absent/pas prêt = refus nommé immédiat (création en tâche de fond) ; exception à valider : lecture seule de repli par exec si le conteneur du projet tourne, aucune écriture hors compagnon.
- **[CHANGED]** `user-backends.md` §5 bis : « Couleur », mise en page et « masquer inactif » d'un projet arrêté sont acceptés (écrits par le compagnon, aucun démarrage ; verrou par projet + condensé) (LOT-2.2, #372).
- **[CHANGED]** `user-backends.md` §4 bis « État et interface » : liste des `kind` d'erreur du compagnon complétée (`newer`, `crashloop`, alignée sur `desktop-dispatch.md` §11) (#372).
- **[NEW]** `user-backends.md` §4 bis « Suppression d'un projet par le compagnon » (LOT-2.3, #373) ; **[REMOVED]** mode « fichiers » (`filesOp`, `KeptEmpty`, `WithFilesAction`) ; `project-delete.md` §2.6 : ordre objet → dossier entier → entrées, reprise sur trace, verrou par projet partagé avec les écritures.
- **[NEW]** `projectDeleteInfo` : champ `blockKind` (`companion` | `git`) dans la réponse de blocage (`project-delete.md` §2.1, `desktop-dispatch.md`) (LOT-2.3, #373).
- **[CHANGED]** `project-delete.md` §2.6 (revue de l'audit) : sortie de `git config --list` vide ou sans les 4 `-c` épinglés refusée (échec fermé) ; `trace2.*` en liste noire ; `discardProject` borné par `deleteRemoveTimeout`, échec de `ownerOf` journalisé ; limites connues documentées.
- **[CHANGED]** `project-delete.md` §2.6 (audit sécurité LOT-2) : vérification git par `git config --list --no-includes -z` (liste noire de clés exécutables, `commondir`/`config.worktree`/`worktreeConfig` refusés, échec fermé) ; identité du dossier opposée dans le même exec que la suppression (code 15) ; `Run`/lectures du compagnon limités au dossier du projet, arguments fixes ; `discardProject` : propriété vérifiée + dossier par le compagnon ; écriture compagnon : composants contrôlés avant `mkdir`, taille exacte avant `mv` ; lecture : chemin réel ; repli de lecture durci.
- **[CHANGED]** `user-backends.md` §4 bis (LOT-2.3, revue 3) : création d'un projet = compagnon garanti prêt AVANT toute création (attente bornée 2 min, annulable, refus nommé, rien de créé en cas d'échec) ; compagnon identifié côté launcher par `cl.companion=files` + `cl.user` + `cl.backend` (jamais le seul filtre du moteur).
- **[CHANGED]** `project-delete.md` §2.6 (LOT-2.3, revue 2) : `dir_id` = `v2:<inode>[:<naissance>]` (sans périphérique ; ancien format `dev:inode` refusé, échec fermé) ; « absent » seulement si le plus proche ancêtre est traversable ; `Run` du compagnon = git durci de lecture épinglé ; message de refus de reprise : « Dossier conservé : Purger n'efface que la trace ».
- **[CHANGED]** `project-delete.md` §2.6 (LOT-2.3, revue) : « absent » seulement sur réponse définitive (code 3) ; identité du dossier (`dir_id`) enregistrée dans la trace avant la suppression de l'objet et exigée à la reprise ; suppression `cd` + `find .` (pas de suivi de lien intermédiaire) ; `traces.json` : champ `dir_id` ajouté (`Trace`).
- **[CHANGED]** `projectSettings` / `projectApply` (projet fermé) : plus d'état transitoire « fichiers » ni de démarrage ; refus nommé compagnon indisponible.
- **[CHANGED]** `user-backends.md` §4 bis « Nom » — compagnon nommé `cl-<h8>--files-<backend>` (double tiret impossible pour un projet) ; ancien nom `cl-<h8>-files` migré à la réconciliation (#371 cycle 2).
- **[CHANGED]** `user-backends.md` §4 bis — limites du compagnon k8s `500m/512Mi` (128 Mi : OOMKilled en boucle sur la QUALIF 7.2.0.1, #371) ; ressources dans l'empreinte de définition (recréation des compagnons existants) ; `backendStates.companion` : `state: error`, `kind: crashloop` (≥ 3 redémarrages ET CrashLoopBackOff en cours ou dernier arrêt OOMKilled/Error de ≤ 15 min) avec `msg` nommé et `since` — **sans `retryAt`** ; lecture du pod refusée : `starting` + `msg` nommant le droit `get pods`.
- **[ADDED]** `backendStates.companion.since` (RFC3339, ancienneté de l'état) et `retryAt` (RFC3339, prochain nouvel essai des outils) ; `since` aussi pour un backend `refused` — pour les bandeaux de la maquette M1 B (#371).
- **[ADDED]** `desktop-dispatch.md` `backendStates.companion.machine` (pool : machine qui porte le compagnon) — implémentation Batch 1 (#371).
- **[NEW]** `user-backends.md` §4 bis — compagnon de fichiers par utilisateur × backend (StatefulSet / conteneur
  permanent `cl-<h8>--files-<backend>` (nom revu au cycle 2 ci-dessous), sans port, `PROJETS/` monté, jamais `.claude` hors repli moteur ancien, labels sans `cl.launcher=ng2`) ; jeu
  d'outils standard installé par `UserToolsEssential` à l'identique (`cl.boot` des projets inchangé) ; `setpriv`
  prérequis d'image ; superviseur, drain, verrous et atomicité.
- **[BREAKING]** `user-backends.md` §3 « Pools » / §5 point 5 — le volume d'un pool docker/podman doit être **partagé**
  entre ses machines (vérifié par repère) ; refus à l'enregistrement.
- **[CHANGED]** `user-backends.md` §10 — état `refused`, nouvelle raison `shared` : pool non conforme **même déjà
  enregistré**, projets intacts, seul « Fermer » permis, levée au premier test réussi.
- **[BREAKING]** `user-backends.md` §5 bis — état transitoire « fichiers » **retiré** (`CL_START_MODE`,
  `/etc/cl-files-only`, ramasse-miettes, « ◐ lecture/écriture », plafonds d'actions) ; branche `files` du script
  dormante ; nettoyage unique à la migration.
- **[CHANGED]** `user-backends.md` §6 — réglages, `state.json` et suppression d'un projet (fermé ou ouvert) lus et
  écrits par le compagnon, sans démarrage.
- **[BREAKING]** `desktop-dispatch.md` v7.2.0 / `user-backends.md` §11 — champ `filesOp` et état `files` retirés de la
  ligne de `tree` (client et serveur à la même version).
- **[NEW]** `desktop-dispatch.md` / `user-backends.md` §11 — `backendCompanionRecreate {backend}` ; `backendStates` :
  champ `companion`, `reason: shared`.
- **[CHANGED]** `project-delete.md` §2 — ordre vérification → **objet** → **dossier (par le compagnon, entièrement)**
  → entrées ; « dossier vidé, conservé » **retiré** ; compagnon ou git indisponible → **refus avant toute
  suppression** (M2 A) ; reprise sur la trace.
- **[CHANGED]** `user-backends.md` §12 — règle 14 (compagnon jamais vu comme un projet, aucune commande root sur le
  contenu, aucune écriture hors du dossier du projet, aucun démarrage pour un réglage).
- **[ADDED]** `v8-regle-unique.md` — note : nom et montage du compagnon à reprendre au jalon V0.
- **[CHANGED]** `user-backends.md` §4 bis / §11 / §12, ADR 0002 (décisions Q1/Q2 du 2026-12-07) — **repli moteur
  ancien** docker/podman sans sous-chemin de volume : volume entier monté, **`.claude` visible** (risque accepté),
  détection par version puis essai, `backendStates.companion.claudeVisible`, audit `backend.companion.fallback`, garde
  de chemin refusant `/space/.claude` même en repli ; `state.json` lu et écrit par le compagnon (confirmé).

## [20261206] — LOT-6.3 v7.1.1 (#361, mineurs 21 et 22)

- **[CHANGED]** `user-backends.md` §5 bis : version `cl.boot` illisible ou absente = ancien conteneur (environnement livré
  fusionné dans `CL_PKGS` / `CL_SETUP`), au lieu d'être traitée comme le format à groupes (aucun setup perdu).
- **[ADDED]** `user-backends.md` §5 bis : limite documentée du masquage des phases (options courtes `-u` / `-p` non
  masquées).

## [20261206] — LOT-6 v7.1.1 (#351, #335, #336, #361, #362) — plan `plan-lot6-20261206-141505.md` rév. 2

- **[BREAKING — interne]** `desktop-dispatch.md` v7.1.1 `create` : **toutes les sources** (`empty`, `template`, `git`)
  sont asynchrones, dans les deux espaces : réponse `{ok:true, job}`, plus de `{tab}` ; une création à la fois par
  identité (utilisateur) / par launcher (admin), toutes sources confondues (`code: "busy"`). Interface et serveur livrés
  ensemble (LOT-6.2) ; le client accepte encore `{tab}` pendant un déploiement. Cause : création k8s synchrone > 30 s
  → 504 du proxy (#351).
- **[CHANGED]** instantané `newJob` : `path`, `source`, `steps[]` (liste fermée par source, `todo|running|done|failed`,
  `s`), `phase` (libellé de phase du démarrage, groupe `commun`/`projet`), `tab` (done), `kept` (failed : projet
  conservé arrêté, règle #302). `createCancel` vaut pour toutes les sources.
- **[NEW]** `desktop-dispatch.md` « Réponses de `/api/call` et erreurs de transport » : une réponse non JSON vient d'un
  intermédiaire ; le client classe redirection / HTML 200 (session perdue), 502-504 (« n'a pas répondu à temps »), autre ;
  jamais d'erreur d'analyse JSON affichée (#351).
- **[BREAKING — comportement]** `user-backends.md` §5 bis « Groupes Commun / Projet » et §7 bis : ordre du démarrage
  **par groupe** (paquets communs → setup commun → paquets du projet → setup du projet) au lieu de « tous les paquets
  puis tout le setup » ; un setup **commun** ne voit plus un paquet déclaré seulement par le projet. Variables
  `CL_PKGS_COMMON`, `CL_SETUP_COMMON` (+ `CL_PKGS`, `CL_SETUP` = groupe projet) ; phases `pkgs-common`,
  `setup-common i/n` ; marqueur de setup par groupe ; `cl.boot` `5` → `6`, mise à niveau sans question (#335, décision
  de l'utilisateur 2026-12-06, maquette M1 retenue).
- **[CHANGED]** `user-backends.md` §5 bis « Progression affichée » : titres `Commun` / `Projet`, une ligne par phase
  réécrite sur place, `✓`/`✗` + durée, commande et paquets filtrés et coupés à 60 caractères, lignes « démarrage du
  conteneur en cours (N s) » supprimées (#335).
- **[CHANGED]** `user-backends.md` §6 cause d'arrêt : filtrage C1 + bidi (`SanitizeFailText`, refus à la lecture de
  l'état), cause docker relue au journal datée par `State.FinishedAt`, état > 4 Kio réduit (`fail.msg` 120, puis `team`)
  au lieu d'échouer (#336).
- **[CHANGED]** `project-delete.md` §2.5 : dossier vide **gardé** (décision 2026-12-06), `steps[].msg` « dossier vidé,
  conservé (point de montage) », profondeur 2 imposée par la garde ; **[NEW]** §2.6 bis : arbres relus et
  `desktop-tree.json` réécrit après suppression, un dossier vide n'est pas un projet pour l'arbre admin (#361, #362).
- **[CHANGED]** (précision 2026-12-06) `newJob.steps[]` d'une création `git` dans l'espace utilisateur = étapes
  réellement émises par `CreateProjectFull` : `préparation`, `création du conteneur`, `démarrage`, `clonage` (et non
  les étapes du clonage local `réception` / `résolution des deltas` / `extraction`, réservées au projet hôte de l'admin).
- **[NOTE]** #355 (débit des cycles du mode fichiers) **différée** jusqu'au conteneur compagnon #363 (LOT-7) : aucun
  changement de contrat ; constat F13 de l'audit #353 ouvert (risque accepté).

## [20261205] — #359 : gh installé dans la même passe que les outils de base

- **[CHANGED]** `user-backends.md` §5 bis : une seule transaction `tmux git curl sudo gh` et un seul délai (`CL_PKG_TIMEOUT`, 120 s) ; plus de délai `CL_PKG_TIMEOUT_GH` (90 s) ni de phase `gh` (le marqueur `phase` reste `tools`). Repli paquet par paquet et refus `gh:norepo` inchangés ; attente « prêt » inchangée (360 s).

## [20261204-d] — droit k8s `get pods/log` (décision de l'utilisateur ; #328, #348)

- **[CHANGED]** Role du launcher (`helm-values.md`, `_rules.tpl` : release et `rbac.extraNamespaces`) et Role
  minimale d'un backend k8s d'utilisateur (`user-backends.md` §3, `MinimalRole`) : ajout de **`pods/log` (get, lecture
  seule)**. Sert au **refus nommé du démarrage sur k8s** (#328, #348) : journal du bootstrap lu par `kubectl logs`
  (courant, puis `--previous`), borné, `ScrubMessage`. Sans le droit : projet arrêté, message fixe « démarrage du
  conteneur refusé : voir le journal du conteneur sur ton backend (le droit de lire ses journaux n'est peut-être pas
  accordé au compte) ». Contrôle des sous-ressources par `auth can-i … --subresource=…` (d2d39c9, F16).
- **[CHANGED]** vérifications : `backendTest` (profil utilisateur) et contrôle de démarrage du launcher en cluster
  (`launcher-env.md` étape 3, profil du launcher) vérifient `get pods/log` et **`statefulsets/scale` en `patch` ET
  `update`** (avant : `update` seul côté utilisateur, `patch` seul côté launcher).
- **[NOTE]** QUALIF reçoit le droit au prochain déploiement ; **PROD le reçoit au déploiement de la release v7.1.1**
  (`helm upgrade`). Un backend d'utilisateur existant sans `pods/log` est refusé au prochain `backendTest` avec la Role
  à appliquer ; son enregistrement existant n'est pas invalidé, seul le message de refus du démarrage reste générique.

## [20261204-c] — #353 (GATE LOT-4A, révise #340 ; supersède #350, #352) : le mode « fichiers » devient un état interne transitoire

- **[CHANGED — BREAKING]** `user-backends.md` §5 bis, §6, §6 bis, §8 : plus de démarrage « fichiers seulement » au
  choix de l'utilisateur. Décisions de l'utilisateur (2026-12-04) :
  - **Q1 — une action = un cycle** : démarrer en mode `files` → **une** lecture ou **une** écriture → refermer. Pas
    de bail, pas de délai d'inactivité. Lecture : affichage de la page Environnement, vérification avant suppression.
    Écriture : « Enregistrer » (`env.yaml`, image de base), suppression (#344). Jamais `/files` ni le sondage ;
  - **Q2** : « Ouvrir » / F5 pendant une action, sans question, après la fin de l'action ;
  - **Q3** : ligne de l'arbre « ◐ lecture… » / « ◐ écriture… » pendant l'action (registre en mémoire, `dot` de la
    ligne et nouveau champ `filesOp`), retour à « fermé » dans tous les cas, échec compris.
- **[NEW]** concurrence : une action à la fois par projet (verrou), 2 actions au plus en cours par identité ;
  fermeture faite par le serveur dans la même requête, toujours ; ramasse-miettes au démarrage du launcher et chaque
  minute (mode `files` sans action en cours → refermé).
- **[CHANGED]** k8s : fermeture = **un seul patch** `replicas: 0` + retrait de `CL_START_MODE` (plus de retrait du
  mode sur un pod en marche : #352 résolu par conception) ; docker/podman : `stop`.
- **[NEW]** coût documenté : une attente de démarrage par action (k8s : 10 à 60 s, plafond 120 s) ; afficher puis
  enregistrer = deux attentes.
- **[CHANGED]** écran d'un projet fermé : bandeau « Démarre-le », bouton et verrou de l'image retirés ; page
  Environnement « ⏳ Lecture des fichiers du projet… » (champs grisés) puis éditable ; image de base éditable
  d'emblée ; Enregistrer → « ⏳ Écriture dans le projet… » puis « Enregistré : appliqué à la prochaine ouverture ».
- **[REMOVED]** bouton « Démarrer (fichiers seulement) » et son aide, état « démarré (fichiers seulement) — Ouvrir… »,
  `ctrState: "files"`, `envActions`, méthode `projectStart` (`auth.md` §4), passage « ouverture d'un conteneur en
  mode fichiers seulement » (redémarrage avec question), argument `start:"files"` de `projectDeleteInfo`.
- **[CHANGED]** `project-delete.md` : vérification = une action de lecture, suppression = une action d'écriture ;
  `projectDeleteInfo` passe de « Lecture » à « Projets et backends ».
- **[CHANGED]** §8 : bandeau de refus v4→5 « mise à niveau du conteneur reportée (réglages d'un projet fermé
  indisponibles) : Ferme puis Ouvre le projet ».

## [20261204-b] — v7.1.1 LOT-5 (#343, #344) : onglet « Projet » et suppression d'un projet

- **[NEW]** `project-delete.md` (nouveau contrat) :
  - onglet « 📁 Projet » dans la fenêtre de réglages (admin et utilisateur) ;
  - rubrique « PROJET SÉLECTIONNÉ » retirée de « Mes paramètres » ; rail Affichage · Exécution · Environnement (M1 A),
    zone de suppression repliée en bas de la page Environnement (M2 A) ;
  - **[CHANGED]** champ « Backend préféré » retiré de la page du projet : la clé `prefer` de l'`env.yaml` reste valide,
    modifiable en YAML (admin) ;
  - menu contextuel inchangé depuis #342 (Ouvrir, Fermer, Rafraîchir, Forcer la fermeture…, Déplacer, Réglages ;
    dégradé : Purger…) ; « Réglages » ouvre l'onglet ; backend (admin) et « Éditer en YAML » sont dans l'onglet ;
    aucune entrée « Supprimer ».
- **[NEW]** méthode `projectDeleteInfo` (classe Lecture) : état, vérification git **sans réseau ni jeton** (dernier
  état connu, date du dernier fetch), éléments supprimés et conservés, jeton à usage unique de 5 min.
  `start:"files"` sur clic seulement.
- **[CHANGED — BREAKING interne]** `projectDelete` :
  - jeton obligatoire ;
  - dossier du projet supprimé **seulement** si `deleteStorage` ;
  - `acceptUnverified` exigé si git n'est pas propre ou pas vérifié ; `confirmName` exigé si en plus le stockage est
    supprimé ;
  - refus si une session existe ;
  - plus de démarrage complet ;
  - **une seule suppression** pour tout projet (retour de l'utilisateur sur M2) : mêmes écrans, vérifications,
    validations et méthode, sans variante selon le rôle ni selon le backend (`host` compris) ; seule limite : les
    droits d'accès existants (on ne voit que les projets de son espace) ;
  - entrées du launcher purgées, celles qui existent : affectation, couleur, mise en page, `trust.json`, trace, caches.
  - L'ancien `projectDelete` (sans interface, absent de `auth.md`, dossier toujours supprimé, démarrage complet) est
    **remplacé** sous le même nom et désormais **déclaré** dans `auth.md` §4.
- **[NEW]** git durci (configuration du dépôt qui exécute une commande → vérification impossible) ; garde du dossier
  (`realpath` exact, aucun lien) ; audit `project.delete` ; jamais de PVC, volume ni `sudo`.
- **[NEW]** `auth.md` §4 : `projectDelete` (Projets et backends), `projectDeleteInfo` (Lecture). Un projet hors
  de l'espace de l'appelant n'est ni vu ni supprimé.

## [20261204] — v7.1.1 LOT-4 (#328) : transport réalisé, version du démarrage

- **[CHANGED — réalisation]** `user-backends.md` §5 bis : transport de `CL_PKGS`/`CL_SETUP`/`CL_WATCH`/`CL_TIMEOUT_*`/`CL_ENV_FP` par exec sous l'uid (stdin)
  vers `<marqueurs>/env`, lu sans exécution par le script (phase `env`) ; plus de `--env-file`, ni d'env dans le spec. Raison : les fichiers du
  projet ne sont lisibles qu'une fois le conteneur démarré ; ce canal est le seul valable avant « prêt » pour k8s comme pour docker/podman, sans exec root.
- **[CHANGED]** `userBootVersion` 3 → 4 (script avec phases) ; l'ouverture compare l'empreinte au marqueur `env-fp` : différent → redémarrage
  (question `[o/N]` s'il y a une session), au lieu de recréation/patch ; création : premier démarrage avec le commun seul, redémarrage éventuel avant la première session.
- **[REMOVED]** exécution du `setup` par exec à l'ouverture (`userHooks`) : seul `on_start` reste par session.
- **[CHANGED — relecture du planner]** §5 bis « Environnement du projet changé » réécrit pour le transport réalisé :
  - comparaison à `env-fp` ; `cl.env` est informatif ;
  - redémarrage seulement : k8s, suppression du pod ; docker/podman, `restart` ;
  - attente sans délai en phase `env` hors ouverture ;
  - ce qui est perdu au redémarrage (k8s : hors volume).
- **[CHANGED]** §5 bis, §8 : un conteneur à `cl.boot` < `4` (puis < `5`, voir plus bas) dont la mise à niveau est **refusée** ne reçoit pas
  l'environnement. Il n'y a ni seconde question ni redémarrage, et un bandeau nommé s'affiche. « Prêt » sans phase
  `env` avec un environnement attendu donne ce même bandeau, jamais un succès silencieux. Pour `cl.boot` = `3`, la
  question et le bandeau ne disent plus « sans gh ni sudo ».
- **[CHANGED — GATE LOT-4, décision de l'utilisateur du 2026-12-04 ; remplace O1]** §5 bis « Paramétrage de
  l'environnement du projet », §6 bis, §7 bis :
  - **chemin** `<projet>/.claude-launcher/env.yaml` (et `env-template.yaml`), avec repli de lecture sur la racine et
    écriture dans `.claude-launcher/`. À l'ouverture, un `env.yaml` présent seulement à la racine est déplacé ; son
    contenu est inchangé, donc l'approbation reste valide. Correction d'un écart du code, qui lisait la racine ;
  - **éditable dès que le conteneur tourne** (exec sous l'uid) : fin du verrou « projet ouvert » et de la lecture
    seule. Conflit par condensé ;
  - **projet arrêté** : un message unique et deux actions, « Démarrer (fichiers seulement) » ou « Ouvrir ». Rien
    n'est démarré à l'affichage ;
  - **[NEW] démarrage minimal « fichiers seulement »**, sur action explicite seulement :
    - il joue les étapes 0 à 3 (gardes du stockage comprises), puis la phase `files` ; jamais `ready` ;
    - pid 1 sous l'uid ; ni outils, ni gh, ni sudo, ni session, ni jeton ;
    - signal du mode : marqueur `/etc/cl-files-only` (docker/podman) ou `CL_START_MODE=files` (k8s, liste fermée) ;
    - l'ouverture redémarre complètement, sans question ;
  - **règle précisée** : un projet arrêté n'est jamais démarré complètement par un réglage ; seul le démarrage
    minimal, sur clic, est possible ;
  - **[NEW]** un enregistrement par l'interface re-scelle l'approbation, si le template est déjà approuvé. Une
    modification hors de l'interface reste soumise à l'approbation.
- **[CHANGED]** §8 : `userBootVersion` **4 → 5** (script avec le mode `files`). Un conteneur `cl.boot=4` est mis à
  niveau à l'ouverture, avec `[o/N]` si une session existe. Textes propres à la v4 → v5. Sur refus (bandeau « mise à niveau du
  conteneur reportée (démarrage « fichiers seulement » indisponible) : Ferme puis Ouvre le projet »), jamais de seconde
  question ni de redémarrage :
  - conteneur en phase `env` : l'environnement est **déposé** (sinon il resterait bloqué, jamais « prêt ») ;
  - conteneur déjà prêt avec un environnement changé : non appliqué, bandeau « environnement modifié non appliqué :
    ouvre le projet après la mise à niveau du conteneur » ;
  - le saut total (environnement non appliqué) reste réservé à `cl.boot` < `4`.
  (Corrige la version précédente de cette entrée, « un refus empêche », qui bloquait le conteneur — revue addendum 5.)
- **[NEW]** §8, §5 bis : avant un démarrage « fichiers seulement », un conteneur arrêté à `cl.boot` < `5` est mis à la
  définition courante sans question (k8s : patch du gabarit ; docker/podman : recréation P27). Le launcher attend la
  **phase `files`** (gardes du stockage passées, 120 s), pas seulement un exec qui répond.
- **[CHANGED — aligné sur le code, plus strict]** §6 bis : le re-scellement se fait dans un exec distinct, sur le
  condensé du contenu écrit, et seulement si **tout** l'ensemble lu à l'affichage était approuvé (template **et**
  `env.yaml`).
- **[NEW]** `auth.md` §4 : méthode `projectStart` (`filesOnly: true`), classe « Projets et backends » (vérifiée).
- **[CHANGED — doc]** §5 bis étape 4, §7 bis (aide du champ « Paquets ») : `tmux git curl gh sudo` sont **toujours
  installés** par le démarrage, inutile de les déclarer.
- **[CHANGED — précision]** §7 bis : expression des noms identique dans le code et le contrat (dernier caractère
  alphanumérique, jamais `-` ni `+`) ; noms terminés par `.deb`, `.rpm` ou `.apk` refusés nommément. Couplage `DISABLE_AUTOUPDATER=1` ↔ attente figé par un test.

## [20261203] — v7.1.1 LOT-4 (#328) : fusion et exécution de l'environnement, précisions

- **[CHANGED — précision, rétrocompatible]** `user-backends.md` §7 bis « Ordre de fusion et d'exécution » :
  - `packages` est fusionné comme `setup` : commun → template → projet (admin : launcher → template → projet) ;
  - doublons de `packages` retirés sur (gestionnaire après alias, nom) ; ceux de `setup` et `on_start` sont gardés ;
  - exécution **par phase** : tous les paquets en root, puis tout le `setup` sous l'uid, puis « prêt », puis
    `on_start` à chaque session.
- **[CHANGED]** §7 bis, onglet Conteneurs : `packages`, `setup`, `on_start`, `timeouts`. `watch`, `env` et `image`
  sont refusés nommément au niveau commun (variables communes : `EXTRA_ENVS`). Le champ « Paquets par gestionnaire »
  est retiré (admin et utilisateur).
- **[CHANGED]** §7 bis : `timeouts` est refusé dans l'`env.yaml` du launcher de l'**admin** (« réservé aux conteneurs
  d'utilisateur ») et ignoré dans le template et le projet d'un conteneur de l'admin.
- **[CHANGED]** §7 bis, migration de `packages_by_manager` :
  - empreinte `cl.env` sur la forme canonique : la conversion ne recrée rien ;
  - `CL_PKGS_APT/APK/DNF/ZYPPER` sont supprimées chez l'admin aussi.

## [20261202] — v7.1.1 révision 3 (réponses du GATE 2 rév. 2 : P1 P2 P3 P4 P6 P7 ; P5' tranché : sudo)

> Remplace, là où elles diffèrent, les entrées de la révision 2 ci-dessous. Lots : LOT-2 = #304 #NEW-A #NEW-B #NEW-D ;
> LOT-3 = #309 #325 #320 ; LOT-4 = #NEW-C.

- **[BREAKING]** `user-backends.md` §5 bis étape 4, §8 (#304, P2) : **`gh` devient un outil requis** (`tmux git curl
  gh`) ; absent → `tools-missing`, refus nommé, projet conservé arrêté. Inverse « `gh` absent ne bloque jamais
  l'ouverture ». Nouveau refus `gh:norepo` (dépôts de l'image sans gh : « choisis une image dont les dépôts proposent
  gh »). **[REMOVED]** marqueur `gh-install-tried` et règle des 900 s.
- **[CHANGED]** §8 (#NEW-A) : redémarrage à l'ouverture **redéfini** : il ne vise plus un échec de gh (désormais
  bloquant) mais un conteneur **en marche démarré par un ancien script** (sans gh) ; question `[o/N]` si une session
  existe.
- **[CHANGED — LOT-2, cycle 2]** §5 bis étapes 4 et 5, §8 :
  - journal `/var/log/cl-install.log` en `0600` pendant l'installation, identifiants d'URL masqués (`://***@`), puis
    `0644` ;
  - `sudo -n true` vérifié sous l'uid après l'écriture du sudoers ; échec → refus « sudo inutilisable dans l'image »,
    pas de `ready` ;
  - `tools-missing` : seuls `tmux git curl gh sudo` et `gh:norepo` sont affichés, le reste est ignoré ;
  - mise à niveau (#NEW-A) :
    - jamais de rétrogradation : `cl.boot` supérieur à la version courante = non antérieur ;
    - session illisible = possible → `[o/N]`, défaut non ;
    - image illisible à la recréation → abandon et bandeau ;
    - options illisibles → défauts du backend, avec une ligne `⚠`.
- **[CHANGED]** §8 (#NEW-A, élargi par #NEW-D) : un conteneur **créé** par une version antérieure du démarrage
  (`cl.boot` ≠ `3`) est **mis à niveau** à l'ouverture, plus seulement redémarré : k8s, patch du gabarit (script, label,
  `allowPrivilegeEscalation: true`) ; docker/podman, recréation (P27, volume gardé). Question `[o/N]` si une session
  existe.
- **[CHANGED]** §5 bis 4 bis (P4) : un paquet non installable est **bloquant** (décidé).
- **[NEW]** §7 bis, §5 bis (P6) : clé **`timeouts`** (`packages` 300 s [30-1 800], `setup_command` 300 s [10-1 800],
  `setup` 900 s [30-3 600]), réglable dans le commun, le template et le projet (le plus précis l'emporte, clé par clé),
  transmise par `CL_TIMEOUT_*`, comprise dans `cl.env` ; attente du launcher = 270 + `packages` + `setup` + 60 s.
- **[CHANGED]** §5 bis (P7) : conteneurs existants migrés à la prochaine ouverture ; `setup` par exec à l'ouverture
  supprimé (décidé).
- **[CHANGED — format, rétrocompatible]** §7 bis, §5 bis 4 bis (#NEW-C, demande de l'utilisateur) : `packages` et
  `packages_by_manager` fusionnés en **une seule liste `packages`** d'entrées `[gestionnaire:]nom` (`gh`, `apt:gh`,
  `apk:github-cli`) ; alias `yum`/`microdnf` → `dnf` ; entrée d'un autre gestionnaire que celui de l'image ignorée ;
  gestionnaire inconnu refusé ; dédoublonnage sur (gestionnaire, nom) ; **un seul analyseur** pour l'admin (profil
  souple, compatible) et l'utilisateur (profil strict : une entrée = un paquet, pas d'espace) ; transport par **une
  seule variable** `CL_PKGS` (fin de `CL_PKGS_APT/APK/DNF/ZYPPER`, admin compris). `packages_by_manager` reste lu
  (converti, avertissement « obsolète » dans les réglages, jamais en bandeau) : **pas de BREAKING de format**.
- **[CHANGED — sécurité, P5' tranché le 2026-12-02]** §5 bis D3, étape 4, 4 ter, §7 bis, §8 « Risque accepté : sudo »
  (**#NEW-D, LOT-2**, avancé à la demande de l'utilisateur) : **`sudo` sans mot de passe** pour l'uid du traitement, pendant le démarrage et dans la session
  (claude, tmux et `on_start` restent sous l'uid). D3 « session sans root » est **abandonnée pour les utilisateurs** ;
  `no_new_privs` est retiré du conteneur et des `setpriv` ; `sudo` devient un outil requis (sudoers sur le nom réel de l'entrée `passwd` de l'uid — celle de l'image, ex. `node`, sinon `cl` créée, #330 ; entrée `/etc/shadow` posée si absente, champ `*` non verrouillé, sans mot de passe utilisable, sinon PAM refuse `sudo`, #333) ; `setup` peut appeler `sudo`. Les gardes I1, `.cl-owner` et #313 restent, mais pour le
  démarrage seulement. L'audit `security` du LOT-1 est caduc : audit au LOT-2 (et au LOT-4 pour paquets/`setup`). Risque accepté (texte identique au
  §8, à l'ADR 0001 et à la mémoire) :
  « Dans le conteneur d'un projet d'utilisateur, l'uid du traitement dispose de `sudo` sans mot de passe, pendant le
  démarrage (`setup`) et dans toute la session (terminal, `on_start`, claude). claude et la session tournent sous l'uid,
  mais toute commande peut passer root par `sudo`, avec les capacités du conteneur (`CHOWN`, `DAC_OVERRIDE`, `FOWNER`,
  `SETUID`, `SETGID`). Root peut alors :
  - lire, modifier et changer le propriétaire de tout ce qui est monté : sous docker/podman, le volume entier du backend
    (tous ses projets et `.claude`) ; sous k8s, le projet et `.claude` ;
  - si le backend monte le stockage de l'admin (point C de #316), en faire autant des projets et du `.claude`
    (identifiants) de l'admin ;
  - contourner la garde du stockage (`.cl-owner`, I1, #313) ;
  - falsifier les marqueurs et les journaux de son conteneur ;
  - utiliser les binaires setuid ;
  - laisser des processus root actifs ;
  - en cas de faille du noyau, viser l'hôte en uid 0.
  Un `env.yaml` cloné que l'utilisateur approuve (`setup`, `on_start`) a les mêmes droits. Restent protégés :
  - le cloisonnement du conteneur (espaces de noms, cgroups, seccomp `RuntimeDefault`) ;
  - aucune capacité au-delà des cinq ;
  - aucun jeton ServiceAccount ;
  - aucun montage de l'hôte ni des volumes des autres utilisateurs (hors stockage partagé) ;
  - les jetons du hub, hors du conteneur ;
  - le sceau d'approbation (clé du hub) ;
  - le réseau, inchangé. »
  — **accepté explicitement par l'utilisateur le 2026-12-02** (P5' du GATE 2, rév. 3 : « sudo pendant le bootstrap
  accepté, claude tourne en tant que user mais aura la possibilité de lancer des commandes en sudo au besoin »).

## [20261202] — v7.1.1 révision 2 (Cas B du GATE LOT-1, refonte du bootstrap) — à valider au GATE 2

> Décisions de l'utilisateur du 2026-12-02 (E1, E2-B, E3-A, modèle de configuration). `#NEW-A/B/C` = issues à créer au
> GATE 2. Découpage recommandé (P1, P3) : LOT-3 = #304 / #NEW-A / #NEW-B (gh avant « prêt ») ; LOT-4 = #NEW-C
> (environnement du projet dans le démarrage), tous deux en v7.1.1.

- **[CHANGED]** `user-backends.md` §5 bis étape 4, §8 (#304, LOT-3) : `gh` est installé **dans la même passe que
  `tmux git curl`, avant « prêt »**, au mieux (non bloquant, P2) ; l'étape 6 (gh en arrière-plan après « prêt ») est
  **supprimée** ; `userReadyWait` 300 → 420 s ; bandeau « gh absent » réécrit (plus d'« installation en cours »).
- **[NEW]** §8 (#NEW-A, E2-B) : « Ouvrir » un projet dont le conteneur tourne et dont l'installation de gh a échoué
  depuis plus de 900 s **redémarre le conteneur** ; question `[o/N]` dans le terminal d'ouverture si une session existe.
- **[CHANGED]** §5 bis, §8 (#NEW-B) : journal unique `/var/log/cl-install.log` lisible par l'uid (remplace
  `/var/log/cl-gh-install.log`, root seul) ; variables `CL_*` du script déclarées **internes** (E6) ; marqueur du helper
  git corrigé en `/space/.claude/.cl-gh-helper-set` (E5) ; avertissement si `setup`/`on_start` appelle
  `apt`/`apk`/`dnf`/`yum`/`sudo` (E8).
- **[CHANGED — comportement]** §5 bis 4 bis / 4 ter / 5, §7 bis (#NEW-C, E3-A + amendement 2 du 2026-12-02) :
  l'**environnement du projet fait partie du démarrage** — « prêt » n'est posé qu'après outils, gh, **paquets (root)**
  puis **`setup` (sous l'uid)** ; `on_start` reste par session. Environnement effectif (fusion, après approbation)
  transmis par la définition du conteneur (`CL_PKGS*`, `CL_SETUP`, `CL_WATCH`, empreinte `cl.env`, `--env-file` ou
  stdin, jamais `argv`) ; noms revalidés dans le script ; `setup` une fois par conteneur et par empreinte (+ `watch`) ;
  échec de paquets (P4) ou de `setup` = refus nommé, projet conservé arrêté ; journal unique borné ; attente de « prêt »
  guidée par la phase (plafond 1 620 s) ; environnement changé → recréation / nouveau pod / redémarrage à l'ouverture.
  `setup` par exec à l'ouverture **supprimé** ; l'avertissement « packages : non installés » disparaît.
- **[BREAKING]** §7 bis (#NEW-C) : un nom de paquet hors de l'expression admise, ou une clé de `packages_by_manager`
  autre que `apt`/`apk`/`dnf`/`zypper`, est désormais **refusé** (enregistrement du commun ; ouverture d'un projet dont
  l'`env.yaml` / `env-template.yaml` en contient). Aujourd'hui ces valeurs sont acceptées puis ignorées.
- **[CHANGED]** §7 bis (#NEW-C) : sémantique de la **fusion** commun → template → projet écrite clé par clé ; `watch`
  désormais pris en compte pour un utilisateur (empreinte du `setup`) ; commun invalide signalé par un bandeau au lieu
  d'être ignoré en silence.

## [20261202] — v7.1.1 « Validations pods neufs et finitions » (GATE 2 validé le 2026-12-02 : P1–P5 recommandés, M1 = B)

- **[BREAKING]** `user-backends.md` §5 bis Stockage (#313) : un marqueur `.cl-owner` d'un **autre** `uid:gid` provoque
  un **refus nommé** au lieu d'un nouveau `chown -R`. Effet visible : un utilisateur qui change le `run_as` d'un backend
  dont le stockage est déjà géré doit désormais changer le propriétaire lui-même (remède dans le message). (P3 : refus strict)
- **[CHANGED]** §5 bis étape 0 (#317) : marqueur `cl-boot <horodatage>` en tête du journal du bootstrap ; un refus n'est
  relu qu'après le dernier marqueur (plus de faux refus, plus d'arrêt d'un conteneur sain) ; journal lu sur stdout+stderr
  fusionnés, fin de 32 Kio gardée (cycle 2).
- **[CHANGED]** §5 bis étapes 4-5, §8 (#318) : marqueurs `ready` / `tools-missing` / `gh-install-tried` propres au
  conteneur (`/var/lib/claude-launcher/`, hors volume) ; ancien chemin lu pour les conteneurs sans label `cl.boot=2`.
  Marqueurs des hooks (`setup-*`, `hooks.lock`) inclus. Journal gh documenté à son vrai chemin
  `/var/log/cl-gh-install.log`. (P1, P5)
- **[CHANGED]** §5 bis Stockage (#314) : contrôle I1 et `chown -R` bornés (`-quit`, `timeout 60` s,
  `CL_FOREIGN_TIMEOUT` non numérique → 60) ; `find` expiré : aucun `chown -R`, ligne nommée, `.cl-owner` posé si la
  racine est à l'uid ; `chown -R` interrompu : « propriétaire partiellement modifié », `.cl-owner` non posé ; `ready`
  dans le délai. Limite : image sans `timeout` → parcours non borné, ligne nommée. (P4, cycle 2)
- **[CHANGED]** §5 bis étape 5 (#319) : attente de « prêt » annulable (< 2 s).
- **[NEW]** §6 (#309) : champ `fail {kind, msg, at}` de l'état d'un projet arrêté sur échec d'environnement ; snapshot
  web `failKind` / `failMsg` / `failAt` ; cause conservée sur le backend ; pastille de cause (M1 B). (P2, M1)
- **[CHANGED]** §8 Canal unique (#315) : balayage des `.cl-env.*` du hub (> 2 min) au démarrage des deux points
  d'entrée et à l'arrêt propre.
- **[CHANGED]** §8 Milestones (#325) : « en cours » uniquement avec une `due_on`, sans repli par label de phase ;
  phases alignées sur le panneau du template v0.7.1.

## [20261201] — v7.1.0 LOT-5 (#302, #281) : image générique (#308 non retenue)

- **[CHANGED]** `user-backends.md` §5 bis (étape 5) : le refus « outils manquants » invite à **rouvrir le projet** (nouvel
  essai d'installation) et non plus à changer d'image. **Image générique** : aucune image avec les outils préinstallés
  n'est recommandée (décision de l'utilisateur, #308 non retenue).
- **[CHANGED]** §8 : bandeau « `gh` absent » : « l'installation de gh se refait à la prochaine ouverture ; rouvre le
  projet pour réessayer » (au lieu de « ajoute gh à ton image »).

## [20261201] — v7.1.0 LOT-5 (#302, #292, #281) : contrat aligné sur le bootstrap livré

- **[CHANGED]** `user-backends.md` §5 bis : ordre du bootstrap écrit tel que livré :
  - contrôles, puis `chown` une fois, puis `StorageWorkdirFix` (sans récursion, éléments de root seulement) ;
  - abandon des privilèges, puis inscriptibilité (`/space`, dossier de travail, `.claude`) ;
  - outils essentiels (`apt` en IPv4, délais de 10 s, `timeout 120`, marqueur `tools-missing`) ;
  - « prêt » (attente du launcher : 300 s), puis `gh` en arrière-plan (`timeout 90`, son propre `apt-get update`,
    `gh-install.log`).
- **[CHANGED]** §8 : nouvel essai de `gh` après **15 min** (`CL_GH_RETRY`, 900 s) au lieu de 24 h ; marqueur d'échec
  seulement ; journal ; bandeau « en cours / échouée ».
- Vérifié sans écart : §5 bis I1, I2 et #302 (projet conservé sur échec d'environnement) ; §4 (alerte « limite
  atteinte » gardée, aucune alerte de seuil).

## [20261201] — v7.1.0 LOT-5 (#286) : alerte de seuil retirée

- **[CHANGED]** `user-backends.md` §4 : plus d'alerte « seuil d'avertissement » (`allowed_warning`), redondante avec le
  ton de la barre (retour du GATE LOT-5). L'alerte « limite atteinte » (`rejected`) et l'état « à renouveler »
  (`401/403`) sont gardés.

## [20261201] — v8.0.0 (brouillon) : V4 launcher natif, deux configurations

- **[NEW, BREAKING v8]** `contracts/v8-regle-unique.md` (brouillon, à compléter en V0) : launcher natif en **mode A**
  (racine = dossier d'identité, `IDENTITY` vide, identité déduite) ou en **mode B** (racine = stockage,
  `IDENTITY=<auth>-<id>`, arborescence du SaaS).
  - Même comportement dans les deux modes : isolation, `.claude` par identité, consommation, `/files`, jetons.
  - Identité **déclarative** en mode poste (pas une frontière de sécurité).

## [20261201] — v7.1.0 LOT-5 (#286, #290) : consommation lue par les en-têtes de limites (essai S0)

- **[CHANGED]** `user-backends.md` §4 : consommation de l'utilisateur lue dans les en-têtes
  `anthropic-ratelimit-unified-*` d'un `POST /v1/messages` minimal (modèle le moins coûteux, `max_tokens: 1`, `system`
  exigé pour un jeton OAuth, corps de la réponse ignoré), au lieu de `/api/oauth/usage` qui refuse `setup-token`.
  - Vérification du jeton par la même lecture ; forme `sk-ant-oat01-` exigée (clé API refusée) ; procédure affichée
    (« regénérer révoque le précédent »).
  - Cadence : au moins 300 s, une lecture en vol, seulement si le compte est actif ; recul `retry-after` / 401 / 5xx ;
    cache par empreinte.
  - Correspondance : 5 h et 7 j (utilisation, réinitialisation, statut → ton) ; alertes `allowed_warning` et
    `rejected`.
- **[CHANGED]** §7 bis : `USAGE_REFRESH_SEC` ≥ 300 s pour l'utilisateur (au lieu de 120 s), car chaque lecture coûte un
  jeton. 60 s pour l'admin avec les identifiants du hub (repli `/api/oauth/usage` conservé).
- Pas de `/login`, pas de relevé par backend ; Q1 de l'analyse jeton sans objet.

## [20261201] — v7.1.0 LOT-5 (#259) : backend de l'utilisateur injoignable

- **[CHANGED]** `user-backends.md` §10 réécrit :
  - états `unreachable` (3 échecs réseau), `forbidden`, `degraded`, `refused`, `paused`, classés par code ou type
    d'erreur ;
  - `since` transmis à l'arbre (`rowUnreach`) et à `backendStates` ; colonne « État » de la page Backends ;
  - terminaux : ligne dans le terminal, onglet déconnecté, rattachement automatique à la même session tmux au rythme
    du sondeur, sans démarrage ;
  - écritures refusées hors ligne ;
  - alerte par backend après 5 min, **non masquable** et retirée seule ; même alerte immédiate pour `forbidden` et
    `degraded` ;
  - audit `backend.unreachable` / `backend.ok` (avec la durée).
- **[NEW]** Mise en pause d'un backend (`paused: true`, liste blanche §3) : contournement pour un backend éteint
  volontairement (plus de sondage, d'alerte ni de tentative) ; audit `backend.paused` / `backend.resumed`.
- **[CHANGED]** §11 : forme de `backendStates` pour l'utilisateur.

## [20261130] — v7.1.0 LOT-4 (#286, #284) : incident argv — canal unique des variables de session

- **[CHANGED]** `user-backends.md` §8 « Canal unique des variables de session » :
  - **règle** : aucune valeur secrète, ou qui pourrait l'être, dans l'`argv` d'un processus (`new-session -e`, valeur de
    `set-environment`, `send-keys`, `-e` d'un exec) ;
  - **canal** : session créée sans variable, puis `source-file` d'un fichier de commandes `0600` sur tmpfs (`stat -f`,
    `mktemp O_EXCL`, `trap` sur toutes les sorties, balayage des `.cl-env.*` de plus de 2 min), puis `respawn-pane -k` ;
    retrait par `set-environment -r` ;
  - **échappement** de `\`, `"` et `$` ; retour à la ligne et NUL refusés ;
  - **valeurs tapées** : non secrètes, validées ; `CLAUDE_OPTIONS` et `env:` refusent les motifs de secrets ;
  - le **jeton d'appariement** du navigateur est traité comme un secret ;
  - **migration** : détection des `-e NOM=` hors liste blanche dans l'`argv` du serveur tmux (note avec les noms
    seulement) ; opération obligatoire : fermer et rouvrir, ou `kill-server`, puis rotation des secrets.
- Remplace l'injection « stdin → `tmux -e` » et le repli « tmux < 3.2 » de LOT-3.3.

## [20261130] — v7.1.0 LOT-4 (#284, #286) : /files avec identité, hint pour les sessions de l'utilisateur, jeton claude de l'utilisateur

- **[BREAKING]** `web-server.md` : `/files/<identité>/<catégorie>/<projet>/<chemin>`.
  - L'identité est le login canonique de l'utilisateur, ou `_admin` pour l'espace de l'admin.
  - Un accès hors de son espace donne `403` (partage : v7.3).
  - Les anciennes formes sont redirigées en `301` vers l'espace de la session quand elles sont sans ambiguïté, `404`
    sinon. Retrait en v7.2.0.
- **[NEW]** `user-backends.md` §8 : `CL_BROWSER_HINT` / `CL_BROWSER_PATH_MAP` dans les sessions de l'utilisateur (parité
  admin), recalculés à chaque session.
  Hook SessionStart posé à chaque ouverture dans `/space/.claude/settings.json` (idempotent, autres hooks conservés,
  JSON illisible laissé tel quel avec bandeau, exec sous l'uid du traitement, 64 Kio, sans secret). Le template ne
  fournit aucun hook.
- **[CHANGED]** §4 : consommation **par utilisateur**, lue par le launcher avec le jeton `setup-token` du coffre (code de
  l'admin) ; relevé par backend du LOT-3.3 retiré.
- **[NEW]** §8 : `CLAUDE_CODE_OAUTH_TOKEN` (jeton global de l'utilisateur) fourni à **toutes** ses sessions de projet
  (stdin), jamais au backend ; bandeau si le jeton est absent, refusé ou vieux de 11 mois. Pas de réglage par projet
  (PJ1 annulée : jeton par projet reporté à une issue dédiée).
- **[NEW]** §11 : `claudeTokenStatus`, `claudeTokenSet`, `claudeTokenDelete`. `auth.md` §4 :
  hors R1 pour l'utilisateur ; segment d'identité de `/files`.
- **[CHANGED]** Parité admin (retour du GATE LOT-4, remplace Q6) : même boîte « Claude » et même jeton pour l'admin.
  - Coffre **par compte** (`admins/<compte>/vault/_claude/`, PA1).
  - Source : jeton collé, sinon identifiants du hub.
  - Consommation par compte connecté ; injection par stdin dans ses sessions, jamais dans `settings.json`.
  - `USAGE_REFRESH_SEC` : borne basse de **120 s pour l'utilisateur** (son défaut, au lieu de 300 s) et de **60 s pour
    l'admin** (audit m2 : le pod lit pour tous les utilisateurs ; un plafond global des lectures est la piste pour
    descendre à 60 s).
  - Ouvreur d'une session admin enregistré seulement à la création réelle, effacé à la fermeture, jamais pour un
    non-admin (`users.enabled=false`) ; propagation limitée aux sessions créées par le compte ; échec d'injection →
    avertissement nommé.
  - `auth.md` §4 : `claudeToken*` hors R1 pour tout compte.
  - **Livré en v7.1.0** (instantané de l'admin commun à ses clients) : la consommation affichée chez l'admin reste celle
    des identifiants du hub. Le jeton collé est injecté dans les sessions en conteneur. La lecture par jeton, les
    bandeaux de l'admin et l'injection sur l'hôte sont reportés en v7.2.0 (#290).
  - `claudeTokenStatus` porte `source`, plus `tokenSet`, `usageSource` et `usageNote` pour l'admin.

## [20261130] — v7.1.0 LOT-3.3 (#285) : plafonds des pools d'utilisateur, concurrence bornée, env: cloné

- **[CHANGED]** `user-backends.md` §3 : « pas de plafond propre aux pools » (Q2) est remplacé par 10 machines par pool et
  5 pools par utilisateur.
  - Ces plafonds sont paramétrables globalement (Helm `users.maxPoolHosts` / `users.maxPools`, env
    `CL_USERS_MAX_POOL_HOSTS` / `CL_USERS_MAX_POOLS`), et plus tard par utilisateur (#246, v7.2.0).
  - Concurrence : `AcquireExec` (40), sémaphore de pool, un appel par machine, E3.
  - `backendTest` consomme un jeton par machine (`429` nommé si le reste est insuffisant).
- **[NEW]** `helm-values.md` : `users.maxPools` (5, bornes 1–50) et `users.maxPoolHosts` (10, bornes 1–100), en variables réservées. Sémaphores de pool : 6 par utilisateur et 48 au total ; `backendTest` teste 3 machines à la fois ; DNS : 8 noms au plus en parallèle. Ce sont des constantes du code, non réglables, qui protègent le pod commun. Les plafonds sont vérifiés à trois niveaux : enregistrement, liste blanche, usage.
- **[CHANGED]** §6 bis `env:` (revue cycle 3) :
  - noms réservés et liste sensible refusés pour l'admin **et** l'utilisateur (seul l'`EXTRA_ENVS` de l'utilisateur est
    exempté) ;
  - valeurs ressemblant à un secret refusées sans écho ;
  - ouverture refusée nommément sans session ;
  - résumé d'approbation avec `env:` (nom, origine, refus) et compteur de risque.
- **[CHANGED]** §5 : seconde confirmation avant de supprimer un conteneur en doublon ; quota de création compté sur toutes
  les machines, non mutualisé. §8 : marqueur d'échec d'installation de `gh` (24 h).
- **[CHANGED]** §6 bis `env:` :
  - la liste sensible `confDangerousEnv` s'applique à l'utilisateur pour un `env.yaml` cloné ;
  - les variables apparaissent dans le résumé d'approbation (nom, valeur, origine) ;
  - une valeur qui ressemble à un secret est refusée.
- Aucun changement BREAKING.

## [20261130] — v7.1.0 LOT-3.3 (#281, #285) cycle 3 : espaces Mes paramètres / Administration, Pools de l'utilisateur, variables par projet

- **[NEW]** `user-backends.md` §3 « Pools de machines de l'utilisateur » :
  - `pools:` et `pool` admis pour docker/podman (règles de forme de l'admin) ;
  - chaque adresse obtenue est bornée (S1–S9) à l'enregistrement et avant chaque appel ;
  - pas de plafond propre (Q2) : le risque du sondage est documenté et borné par `AcquireExec`, un appel en vol par
    machine et E3 ;
  - `backendTest` par machine.
- **[NEW]** §5 « Projet d'un utilisateur sur un pool » : règles v6 reprises telles quelles (Q4).
  - Aucun registre ni label `cl.host` : la machine est celle où le conteneur est trouvé.
  - À l'ouverture, sous verrou : la machine du conteneur est gardée, sinon la moins chargée hors drain (charge commune du
    pool).
  - Question en cas de machine injoignable, résolution des doublons.
  - Volume local à chaque machine : le risque est signalé.
- **[NEW]** §6 bis : `env:` dans l'`env.yaml` du projet (admin et utilisateur). Le projet l'emporte sur `EXTRA_ENVS` ;
  même validation et même injection ; versionné, donc pas de secret (Q3).
- **[CHANGED]** §7 bis : onglets « Mes paramètres » (deux rôles, fichiers de l'espace de la personne) et
  « Administration » (admin seul : Plateforme, Ce poste, Maquettes, Web), maquette M1 A.
  - Chez l'admin, Launcher est scindé en clés communes et Plateforme (clés réservées), sans changement de valeur (Q1).
- **[CHANGED]** §11 : `configSave` (`backends.yaml`, `pools:` de l'utilisateur) hors R1, `backendTest` par machine.
  `auth.md` §4 : l'espace Administration est R1 et n'est pas rendu pour un `user`.
- Aucun changement BREAKING.

## [20261130] — v7.1.0 LOT-3.3 (#281) cycle 2 : configuration de l'utilisateur = configuration de l'admin filtrée, cohérence des niveaux

- **[NEW]** `user-backends.md` §7 bis : pages Launcher et Conteneurs de l'admin rouvertes à l'utilisateur, filtrées par clé
  côté serveur.
  - Clés admises : Mise en page, Claude Code (`EXTRA_ENVS` par stdin, noms réservés refusés), Reprise (lecture par exec),
    Teams et panes, `CTR_STOP_ON_EXIT` (P17 précisé), `USAGE_REFRESH_SEC` (≥ 300 s).
  - Rubriques Projets et Couleurs absentes.
  - Stockage : `users/<uid>/config.json` › `conf` et `users/<uid>/env.yaml` ; fusion commun → template → projet.
- **[NEW]** `user-backends.md` §7 bis « Cohérence » : niveaux plateforme < utilisateur < projet, champ par champ ; bornes
  non surchargeables ; réglages hérités en direct ou copiés à la création (PC1) ; affichage hérité / surchargé avec les
  composants existants ; validation croisée (image retirée de la liste, défaut de backend, ressources, uid,
  `EXTRA_ENVS`) ; un seul endroit par réglage et par niveau.
- **[CHANGED]** §2 et §12.10 : `env.yaml` dans `users/<uid>/`. §11 : `configModel/Open/Validate/Save` (`config.conf`,
  `env.yaml`) dans l'espace de l'utilisateur. `auth.md` §4 : ces écritures sont hors R1 pour l'utilisateur, sur ses propres
  fichiers.
- **[CHANGED]** `claude_options` de `config.json` est migré dans `conf.CLAUDE_OPTIONS` (lu, puis retiré à la première
  écriture). Aucun changement BREAKING.

## [20261129] — v7.1.0 LOT-3.3 (#281) : jeton GitHub PAT/OAuth, connexion claude.ai et consommation par backend

- **[NEW]** `user-backends.md` §11 : méthodes `githubTokenStatus`, `githubPatSet`, `githubPatDelete` ; consommation et connexion
  du backend du projet sélectionné, servies dans les champs existants de l'admin (présentation inchangée, aucune maquette).
- **[CHANGED]** `user-backends.md` §8 réécrit :
  - PAT vérifié par `GET /user`, accepté avec un avertissement s'il appartient à un autre compte (P2) ;
  - jeton OAuth en mémoire seulement, expiration 8 h ;
  - mode `oauth` sans jeton → ouverture sans jeton + bandeau, sans repli (P1) ;
  - injection par stdin → `tmux new-session -e` / `set-environment` (P4) ;
  - git par `gh auth setup-git` (P3) : helper qui lit l'environnement, idempotent, retiré quand le jeton est supprimé, bandeau
    nommé si `gh` est absent ;
  - milestones des projets d'utilisateur en REST.
- **[CHANGED]** `user-backends.md` §2 : PAT rangé dans `vault/_github/token`. §4 : connexion claude.ai (présence de
  `.credentials.json`) et consommation relevées par backend, sur le composant de l'admin sans changement. §12.7 : périmètre du test canari étendu.
- **[NEW]** `auth.md` §2 : `X-Forwarded-Access-Token`, lu seulement si mode proxy + boucle locale +
  `CL_AUTH_PASS_ACCESS_TOKEN=1` + rôle user + une seule valeur valide ; ignoré sinon (audit `auth.token.ignored`).
- **[NEW]** `helm-values.md` : `auth.passAccessToken` (défaut `false`) → `--pass-access-token` sur les deux instances
  d'oauth2-proxy + `CL_AUTH_PASS_ACCESS_TOKEN`.
- Aucun changement BREAKING : par défaut, le comportement reste celui de v7.0.0 (`pat`, `passAccessToken: false`).

## [20261128] — v7.1.0 LOT-3.2 (#275) : correctif QUALIF — `setpriv` sans `--bounding-set`
- **[CHANGED]** docker/podman : une option `--cap-add=<CAP>` PAR capacité (une liste est refusée par le moteur) ; marqueur de propriété du stockage déplacé
  en `/space/.claude/.cl-owner` (volume `.claude`, persistant : le `chown -R` n'est plus rejoué à chaque création de pod).
- **[CHANGED]** `user-backends.md` §3 : le port du `server:` d'un kubeconfig est facultatif (443 par défaut, comme kubectl) ; messages de refus du `server:`
  propres au kubeconfig (forme `https://hôte[:port]`, réseau privé / réservé), jamais la forme `tcp://` d'un hôte docker.

- **[CHANGED]** `user-backends.md` §5 bis : `--bounding-set=-all` retiré du passage à l'uid du traitement (exige `CAP_SETPCAP`, hors des
  cinq capacités → CrashLoopBackOff en QUALIF 7.1.0.7). Inchangé : `drop ALL` + cinq capacités, `--no-new-privs`,
  `--inh-caps=-all`, `--clear-groups`. Un échec de `setpriv` est dit « échec de l'abandon des privilèges », plus « stockage non inscriptible ».

## [20261127] — v7.1.0 LOT-3.2 (#275) : chown du stockage par le bootstrap (P30)

- **[CHANGED]** `user-backends.md` §5 bis : le bootstrap root fait **une fois** `chown -R <uid>:<gid>` de `/space` / du
  `subPath` (marqueur `.claude-launcher/owner`, liens non suivis), sans étape root ajoutée ; contrôle d'inscriptibilité
  ensuite, refus nommé avec la commande `chown -R 2000:2000` si le chown échoue.

## [20261127] — v7.1.0 LOT-3.2 (#275) : D3 révisée (P28, P29) — bootstrap root, traitement sans root

- **[CHANGED]** `user-backends.md` §5 bis : bootstrap en root (paquets système, sans `sudo`), puis passage définitif à
  l'uid du traitement (`setpriv … --no-new-privs --bounding-set=-all`) ; sessions, terminaux et exec toujours sous
  `2000:2000` (`setpriv` / `docker exec --user`) ; claude installé dans `$HOME` par l'utilisateur. k8s :
  `runAsUser: 0`, `runAsNonRoot` non posé, `allowPrivilegeEscalation: false`, `drop ALL` + `CHOWN, DAC_OVERRIDE, FOWNER,
  SETUID, SETGID`, PSA **baseline** (restricted refusé nommément) ; docker : mêmes capacités, `no-new-privileges`.
- **[CHANGED]** P29 : pas de chown par le launcher ; stockage non inscriptible par 2000 → refus nommé avec la commande
  `chown -R 2000:2000` (P30 ouverte : chown par le bootstrap déjà root).

## [20261127] — v7.1.0 LOT-3.2 (#275) : décisions D1–D4 de la revue de sécurité

- **[CHANGED]** D1 : `users.allowPrivateNetworks` reste un booléen seul ; texte de risque dans `values.yaml`, `NOTES.txt`,
  documentation ; NetworkPolicy de sortie recommandée.
- **[CHANGED]** D2 : noms d'objets `cl-<h8>-<cat>-<proj>` (condensé d'uid), vérification `cl.user` avant tout usage, alerte
  « backend partagé » dans les `warnings` et la documentation ; pas de `cl.sig`.
- **[NEW]** D3 : pods et conteneurs de projet **sans root** par défaut (`2000:2000`, surchargeable mais jamais 0) ;
  `securityContext` durci (non root, sans élévation, seccomp, capacités retirées) ; docker `--user`, `--cap-drop=ALL`,
  `no-new-privileges` ; Helm `users.runAs.uid/gid`, backend `run_as`.
- **[CHANGED]** D4 : image d'`env.yaml` = image par défaut (LOT-3.2), puis liste `images:` (LOT-3.3) ; `mounts`/`local`
  d'`env.yaml` refusés ; MAC d'approbation non ambigu.
- **[CHANGED]** §5 bis : constructeur dédié, liste « Jamais » complète (k8s, docker, podman `gpus` refusé), gabarit
  docker ; recréation identifiée par `cl.recreate-of` / `cl.state=old`, verrou par projet, jamais `rm -v`.
- **[NEW]** D5 : 40 exec et 4 flux `/files` par utilisateur ; D6 : pas de plafond CPU/mémoire (risque accepté).

## [20261127] — v7.1.0 LOT-3.2 (#275) : options du pod, champs simples + zone JSON (M4 retenue)

- **[CHANGED]** `user-backends.md` §5 bis : k8s = champs simples (CPU, mémoire, stockage éphémère) + zone JSON
  « Spécification du pod » (ressources étendues, `nodeSelector`, `tolerations`, `affinity`) validée contre la liste
  blanche, refus par chemin JSON (`path: "$.tolerations[1].effect"`, liste `problems`) ; docker/podman = cinq champs
  simples, sans zone JSON.

## [20261127] — v7.1.0 LOT-3.2 (#275) : recréation du conteneur après confirmation (P27)

- **[CHANGED]** `user-backends.md` §5 bis : `shm_size` / `gpus` modifiés après la création → conteneur **recréé après
  confirmation** (liste de ce qui est perdu ou gardé ; projet ouvert fermé d'abord), avec retour arrière (ancien conteneur
  renommé puis restauré si la recréation échoue) ; volume jamais touché ; audit `project.recreate`. `cpus`, `memory`,
  `pids_limit` restent modifiables à chaud.

## [20261127] — v7.1.0 LOT-3.2 (#275) : réseaux privés par paramètre, limite de projets, options par projet

- **[NEW]** Helm `users.allowPrivateNetworks` (défaut `false`, `CL_USERS_ALLOW_PRIVATE`) : plages privées et noms internes
  admis pour les backends des utilisateurs (QUALIF) ; loopback, link-local, métadonnées, multicast toujours refusés ;
  journalisé au démarrage.
- **[NEW]** Helm `users.maxProjects` (défaut 30).
- **[CHANGED]** `user-backends.md` §3, §5 bis : pas de plafond CPU ni mémoire (l'utilisateur est responsable) ; options du pod
  (k8s) et du conteneur (docker/podman) **par projet**, sur l'objet du projet, en liste blanche fermée avec des défauts ;
  `pod:` / `container:` du backend = défauts.

## [20261127] — v7.1.0 LOT-3.1 cycle 2 (#257) : reprise du coffre orphelin, plafonds

- **[CHANGED]** `user-backends.md` §3, §7 : à `userBackendAdd`, un coffre **non déclaré** (orphelin) est repris (supprimé
  puis recréé) ; un nom déclaré avec coffre existant reste `conflict`. `userBackendRemove` supprime déclaration et coffre
  sous le même verrou, purge un coffre orphelin, signale un échec de suppression du coffre (« réessaie ») ; lien
  symbolique jamais suivi.
- **[CHANGED]** `user-backends.md` §3, §11 : plafond commun de 60/min pour `backendSecretSet`/`Delete`, `userBackendAdd`,
  `userBackendRemove` ; `configOpen`/`Model`/`Validate`/`Save`/`Apply` d'un utilisateur plafonnés à 60/min (`429`,
  `code: "rate"`).

## [20261127] — v7.1.0 LOT-3.1 (#257, GATE refusé) : création atomique d'un backend utilisateur

- **[CHANGED]** `user-backends.md` §3, §7, §11 : `userBackendAdd` crée un backend **avec ses secrets dans le même envoi**
  (`backend` + `secrets: {kubeconfig | tls: {ca, cert, key}}` + `mtime`). Validation complète avant toute écriture, puis
  écriture tout ou rien (coffre, puis `backends.yaml`, coffre retiré si l'écriture échoue). Refus nommé :
  `{ok:false, field, code, msg}` (codes `required`, `invalid`, `forbidden_address`, `forbidden_field`, `too_large`,
  `conflict`, `limit`, `rate`), `429` pour le débit. Brouillon conservé après un refus, jamais de bouton grisé sans
  raison. Modification d'un backend existant : `configApply` + `backendSecretSet` séparés (inchangé) ; ajout par
  `configApply` d'un k8s sans kubeconfig → refusé avec le même message.

## [20261127] — v7.1.0 LOT-3.1 (#257) : TLS docker par chemins du coffre

- **[CHANGED]** `user-backends.md` §3 et §7 : certificats TLS et kubeconfig passés par **les chemins du coffre**
  (`--tls*`, `--kubeconfig`), sans copie temporaire ; droits et liens vérifiés à l'usage (remplace « fichier temporaire
  privé »).
- **[CHANGED]** `helm-values.md` : `users.enabled: false` (`CL_USERS_ENABLED=false`) = instance de l'admin pour tout
  compte authentifié, aucun dossier `users/` lu ni créé.

## [20261127] — v7.1.0 LOT-3.1 (#257) : `CL_USERS_ENABLED`, plafond des dépôts, DNS fermé

- **[NEW]** `helm-values.md` : `users.enabled` transmis par `CL_USERS_ENABLED` (`false` → espace commun v7.0.0).
- **[CHANGED]** `user-backends.md` : `backendSecretSet` plafonné à 10 × `users.backendTestsPerMinute` par minute (60,
  `429`) ; résolution DNS en erreur = refus uniforme, jamais mis en cache ; fichier du coffre en lien symbolique ou
  droits > `0600` refusé ; avertissement pour un certificat expiré ou à moins de 30 jours ; `DOCKER_CONFIG` = dossier
  vide privé.

## [20261127] — v7.1.0 LOT-3.1 (#257) : `backendSecret*` dans l'espace de l'utilisateur

- **[CHANGED]** `auth.md` §4 : `backendSecretSet` / `backendSecretDelete` **hors R1** pour un `user` sur les backends de son
  `backends.yaml`, limités à `users/<uid>/vault/<backend>/` ; coffre commun (admin), `backendKnownHostsSet` et
  `secretReveal` restent R1 / refusés. `user-backends.md` §7 aligné.

## [20261127] — v7.1.0 LOT-3.1 (#257) : bornage des hôtes, kubeconfig obligatoire, limites

- **[CHANGED]** `user-backends.md` §3 : backend d'un utilisateur = **Internet public seulement** (loopback, link-local,
  métadonnées, plages privées et réservées, noms internes refusés ; contrôle à l'enregistrement et avant chaque appel,
  cache DNS 30 s) ; admin sans contrainte. Backend k8s d'un utilisateur : `kubeconfig: true` obligatoire (jamais le
  ServiceAccount du launcher). Environnement des appels nettoyé, erreurs filtrées, `proxy-url` refusé, kubeconfig ≤ 64 Kio.
  `pod.affinity` admis. Audit `backend.call`.
- **[NEW]** Helm : `users.maxBackends` (défaut 10), `users.backendTestsPerMinute` (défaut 6).

## [20261127] — v7.1.0 LOT-2 (#255) : `backends.yaml` d'un utilisateur en liste blanche, conflit de version

- **[CHANGED]** `user-backends.md` §3 : validation en **liste blanche**, échec fermé : rubrique `backends:` seule ; `type` ∈
  {k8s, docker, podman} ; docker/podman : `host` obligatoire en `tcp://` (`https://` non admis), ni pool, hosts, engine,
  engine_host, shared, volumes, context ; k8s : `namespace` libre, pas de `host` ; ssh et host refusés. Remplace le
  refus par liste noire (contournable par un pool ou un `host` absent, revue LOT-2 cycle 2).
- **[CHANGED]** `user-backends.md` §3 : `mtime` absent avec un fichier existant = conflit (« rouvre l'éditeur »).

## [20261127] — v7.1.0 LOT-2 (#255) : `auth.admins` vide permis avec `admin@local`

- **[CHANGED]** `helm-values.md` : `auth.admins` peut être vide quand `auth.localAdmin.enabled` (admin de fait, hôte
  interne seul) ; refus conservé si GitHub activé + admins vide + compte local inactif ; `NOTES.txt` le signale.
- **[CHANGED]** `auth.md` §2 : sans administrateur GitHub, les actions R1 ne se font que depuis l'hôte interne par
  `admin@local` ; un login GitHub reste `user`. Enrôlement (demande, validation, profil) : v7.2.0 (#278, #261, #247).
- **[CHANGED]** `helm-values.md` : sans `auth.admins` ni `auth.users`, `--github-user=-` (login impossible) au lieu d'une
  valeur vide (= tout compte GitHub pour oauth2-proxy) ; l'ouverture à tout compte GitHub viendra en v7.2.0, avec le
  registre des comptes actif (#278).

## [20261126] — v7.1.0 LOT-2 (#255) : formes livrées, `userList` en R1

- **[CHANGED]** `auth.md` §4 : `userList` classée **R1** (admin). Instance d'un utilisateur : méthodes R1 → refus R1,
  méthodes non servies → « indisponible dans votre espace » ; champs R1 de son propre `backends.yaml` sans `namespace`
  (libre, #257), liste complète inchangée pour le `backends.yaml` de l'admin.
- **[CHANGED]** `user-backends.md` §9 : formes livrées de `init` / `clientInfo` (`space = {admin, login, backends[{name,
  type}], empty, error?}`), méthodes servies par l'instance d'un utilisateur, SSE par identité, `/files` → `404` pour
  un utilisateur en LOT-2 ; §11 : `userList → {users: [{login, backends, state}]}` ; §2 : cache login → id (24 h),
  repli sur le dernier id connu, `503` sans id connu.

## [20261126] — v7.1.0 (plan rév. 3, modèle sans agent, réponses GATE 2) : espace par utilisateur, backends de l'utilisateur

- **[NEW]** `contracts/user-backends.md` :
  - espace par utilisateur dans l'état du launcher (`users/<uid>/` : backends, coffre en clair, réglages globaux,
    trace minimale des projets vus) ; **aucune donnée projet côté launcher** ;
  - projets **découverts** sur les backends (labels `cl.user`) ; état d'un projet arrêté gardé sur le backend
    (annotation k8s `cl.meta`) ; F5 démarre si besoin ; pas d'arrêt automatique ; projet disparu visible en erreur avec
    « Purger » (trace seulement) ; docker/podman arrêté : état lu sans démarrer (fichier dans le volume, API archive) ;
  - approbation `env.yaml` par projet **dans le volume du projet**, scellée par HMAC (clé par utilisateur côté launcher) ;
  - identifiants **collés** dans l'éditeur de backends actuel (kubeconfig ; TLS docker/podman : CA du serveur, certificat
    et clé client), validation PEM, masqués après l'envoi ; jamais de fichier ni de chemin local ; compte k8s trop
    puissant = avertissement ;
  - backends `k8s` (kubeconfig, namespace, droits vérifiés) et `docker`/`podman` (`tcp://`, TLS activable, vérification
    désactivable, avertissement « root sur l'hôte ») ;
  - stockage = PVC / volume **nommé par l'utilisateur** (aucun stockage créé par le launcher) ;
  - jeton GitHub PAT ou OAuth ; routage par identité ; backend injoignable.
- **[CHANGED]** mode serveur : **ssh refusé pour tous** (écarté au chargement avec diagnostic, refusé à l'enregistrement) ;
  mode poste inchangé. Aucun backend ssh en QUALIF ni en PROD au 2026-11-26.
- **[NEW]** méthodes web `userBackendAdd`, `userBackendRemove`, `githubTokenMode`, `projectPurge`, `userList` ; méthodes existantes
  limitées à l'espace de l'identité.
- **[NEW]** Helm : `users.enabled`, `auth.passAccessToken`.
- **[CHANGED]** identité : clé = identifiant numérique GitHub (login résolu par l'API GitHub, login repris → refus).
- **[CHANGED]** client web : SSE, terminaux et `/files` limités à l'espace de l'identité ; `/files` d'un projet arrêté → `404`.
- **[CHANGED]** `/files` : `_work/test-plan/` servi comme `_work/mockup/` (#271).
- **[CHANGED]** diagnostic k8s : un pod projet en marche à l'ancien modèle (sans `cl.mounts`) est un **avertissement**,
  plus un problème bloquant du backend (#269) ; Fermer et Forcer fermer arrêtent ces pods.
- Aucun BREAKING de contrat : le pod launcher garde la racine, `users.enabled: false` rend le comportement v7.0.0.
  Comportement : un backend ssh de la config partagée n'est plus utilisé par le launcher de cluster (aucun en service).

## [20261125] — v7.0.0 (correctif cycle 1 LOT-2, audit sécurité final et revue)

- **[CHANGED]** audit `auth.md` §5 : toute action **R1** autorisée est précédée d'une ligne d'**intention** (`"phase":"intent"`,
  champs `ts`, `user`, `role`, `src`, `method`, `target`, `ok: true`), puis de sa ligne de résultat habituelle (sans `phase`) ;
  journal inaccessible : l'action est refusée. Refus R1 soumis à la rafale de 60/min ; `method` ≤ 64 (`unknown` si inconnue),
  `target` et `project` ≤ 128 ; `src` garde la queue du `X-Forwarded-For` ; flux `/api/events` fermé après
  `CL_AUTH_SESSION_REFRESH`.
- **[CHANGED]** `auth.md` §4 : arguments JSON à clés égales (casse comprise) refusés ; `backendTest` : backend déclaré tel
  quel ou nouveau sans champ R1, sinon R1 ; clés de pod R1 : + `tolerations`, `priorityClassName`, `schedulerName`,
  `imagePullSecrets`.
- **[CHANGED]** chart : aucune CSP sur la route `/` (préserve le `sandbox` de `/files`) ; `ingress.controller: nginx` refusé avec
  le compte local.

## [20261126] — v7.0.0 (addendum 4, LOT-3) : accès public par sous-chemin `coupel.net/claude-qualif`

- **[NEW]** `externalIngress.pathPrefix` (validé, vide = comportement précédent) ; `CL_WEB_URL` admet un chemin (base) ;
  le launcher retire et réinjecte la base (routes, `Location`, `user.logout`, `/files` des sessions) ; `<base href>`
  injecté dans `index.html`.
- **[CHANGED]** client web : chemins relatifs uniquement (plus de `/api/…` ni `location.href = '/'`).
- **[CHANGED]** oauth2-proxy externe : `--proxy-prefix`, `--cookie-path`, cookie `__Secure-cl_auth_ext_<préfixe en tirets>`, `--redirect-url`
  avec préfixe ; HSTS non posé avec un préfixe.
- **[ADDED]** risques de l'origine partagée (`contracts/auth.md` §9) : XSS d'une autre application de `coupel.net` =
  contrôle du launcher (P12), dépôt de cookie.

## [20261125] — v7.0.0 (addendum 3, LOT-3) : identifiants GitHub en valeurs Helm

- **[NEW]** `auth.github.clientId` / `auth.github.clientSecret` : le chart crée le Secret `<release>-github` ; exclusif
  avec `auth.existingSecret` (conservé, recommandé) ; GitHub activé sans aucun des deux → refus. Valeurs réservées à
  `PRIVATE/<ENV>/values-local.yaml` ; avertissement `helm get values` / `helm template` ; contrôle `scripts/ci.sh` contre
  un `clientSecret` dans un fichier suivi par git — `helm-values.md` « v7.0.0 ».

## [20261125] — v7.0.0 (addendum 2) : R1 recentrée sur le serveur, corrections de sécurité (revue du modèle de menace)

- **[BREAKING]** (par rapport au plan) R1 = **serveur et options globales** (décision utilisateur) : `config.conf`,
  `env.yaml` du launcher, `hub`, champs R1 de `backends.yaml` (rubriques globales ; `kubeconfig`, `context`, `volumes`,
  `namespace`, `type: host`, clés `pod.` de ServiceAccount, sécurité et placement d'hôte), écriture du coffre,
  `relaunch`, `login`. Un `user` garde `create`, `projectSettings`, `projectApply`, `execApply`, `envTrustAnswer`,
  `initProposalAnswer`, `projectMove*`, `categoryCreate`, `backendHostScan`, le reste de `backends.yaml`. `quit` refusé en
  mode `proxy`. Méthode non classée = R1 (test) — `contracts/auth.md` §4.
- **[CHANGED]** refus de démarrage et de rendu : mode `proxy` + `CL_ALLOW_HOST_BACKEND` ; `RemoteAddr` en boucle locale
  contrôlé à chaque requête ; comparaison d'hôtes normalisée (m2).
- **[CHANGED]** audit : doublé sur la sortie standard, 5 générations de 10 Mio, agrégation au-delà de 60 appels/min hors
  R1, entrées `deny` (401/403), `target` court, `src` borné à 256 octets, `encoding/json` seul — `auth.md` §5.
- **[CHANGED]** chart : middleware `headers` (retrait d'`Authorization`, en-têtes de sécurité), `ipStrategy` profondeur 0,
  cookies et Secrets distincts par instance (`__Host-_cl_auth_ext`, sans sous-chemin), Service/NetworkPolicy `http-ext`, `allowHostBackend`
  refusé avec l'auth, bcrypt `$2a|$2b|$2y$` ; arguments oauth2-proxy explicites (m4) — `helm-values.md` « v7.0.0 ».
- **[NEW]** `init.access` / `clientInfo.access` `{mode, role, deny[], backendsAdminFields}` (grisage reçu du serveur,
  plus de liste en dur), `configModel` `adminOnly`, `user.session {duration, refresh}`, `user.kind` ; routes Go
  embarquées `GET /signed-out` et `GET /too-many` ; chart : `sign_in.local-only.html` monté comme `sign_in.html` si
  GitHub désactivé, ConfigMap externe distincte, middleware `errors` 429 → `/too-many` (réserves dev-frontend 4421a97).
- **[ADDED]** risques acceptés écrits : login GitHub renommable (MAJ-5, `CL_AUTH_ADMIN_IDS` en v7.1.0), mot de passe local
  dans le Secret de release Helm, session non révocable avant expiration, pouvoir d'exécution d'un `user` (m9).

## [20261125] — v7.0.0 (addendum LOT-2) : estimation d'épuisement des quotas (#268, bugfix)

- **[CHANGED]** `contracts/usage-levels.md` « Calcul » : projection calculée à chaque mise à jour du compteur, session
  et hebdomadaires, sans délai d'attente ; garde-fous techniques seuls (`p` ≤ 0, temps écoulé ≤ 0, `resets_at`
  invalide/passé) ; échantillon court (< 30 min session, < 3 h hebdo, ou `p` < 3 %) → estimation **approximative** sans
  couleur (plus de rouge sur un échantillon court). `exhausts_at` n'est plus `null` sur un échantillon court.
- **[NEW]** champ `approx` (booléen) de `windows[]` (schéma reste `1` : ajout rétrocompatible, absent = `false`) ;
  `UsageRow.approx` et `UsageRow.estimate` (« ≈ épuisement ~HH:MM ») pour l'interface (`contracts/desktop-dispatch.md`).
- Consommateur (panneau du template #160) : un ancien panneau voit `exhausts_at` renseigné avec `level` = `null` ; il
  n'affiche pas de couleur (comportement inchangé).

## [20261125] — v7.0.0 (plan rev1, GATE 2) : compte local de secours, GitHub App, ingress externe sans compte local

- **[NEW]** compte `admin@local` (rôle admin) par le fichier htpasswd d'oauth2-proxy : `auth.localAdmin.enabled`
  (défaut vrai, P9), mot de passe généré (Secret `<release>-local-admin`, P11) ou `auth.localAdmin.existingSecret`
  (bcrypt), `auth.localAdmin.hosts` (hôte interne seul, P10) ; `CL_AUTH_LOCAL_ADMIN_HOSTS` ; page de connexion
  affichée (M7) — `contracts/auth.md` §8.
- **[NEW]** `auth.github.enabled` (false permis avec le compte local) ; `cookie-secret` généré par le chart
  (`auth.existingSecret` ne porte plus que `client-id` / `client-secret`).
- **[CHANGED]** P8 : GitHub App (plusieurs URL de retour) au lieu d'une OAuth App ; second sidecar `auth-proxy-ext`
  (port 8083, sans compte local) derrière l'ingress externe.
- **[CHANGED]** `auth.admins` obligatoire seulement si `auth.github.enabled`.

## [20261125] — v7.0.0 (plan) : accès authentifié du launcher de cluster (#172, #251, #252, #253, #254)

- **[BREAKING]** chart : `auth.enabled` **vrai par défaut** (P1) — `auth.existingSecret` (OAuth App GitHub) et
  `auth.admins` deviennent obligatoires ; une installation v6.x mise à jour sans eux échoue au rendu
  (`contracts/helm-values.md` « v7.0.0 »).
- **[BREAKING]** mode serveur authentifié : plus de jeton ni de cookie du launcher, identité par oauth2-proxy (sidecar),
  launcher en boucle locale `127.0.0.1:8081`, sondes sur `8082` ; nouveau mode `CL_WEB_ACCESS=proxy`
  (`contracts/auth.md` §2). `web.access` posé avec `auth.enabled` → refus.
- **[BREAKING]** règle R1 : 12 méthodes d'écriture refusées (`{ok:false, forbidden:"admin"}`) pour un client web
  `proxy` de rôle `user` et pour tout client web en `none` (cluster sans authentification = réglages en lecture seule
  depuis l'interface) ; la clé `kubeconfig` entre dans `WebExposureChanged` (`contracts/auth.md` §4,
  `contracts/backends-remote.md` « v7.0.0 »).
- **[BREAKING]** pods projets k8s : seuls le dossier du projet et `CLAUDE_CONFIG_DIR` montés (`subPath`), plus de jeton
  de ServiceAccount (`automountServiceAccountToken: false`) ; annotation `cl.mounts: "v2"` ; pod en marche conservé
  jusqu'à sa réouverture (P5, P6).
- **[CHANGED]** `externalIngress.enabled` activable (refusé si `auth.enabled: false`, émetteur interne refusé) ;
  `CL_WEB_URL` = hôte externe s'il est activé, `CL_WEB_ALT_URLS` = hôte interne (P7).
- **[NEW]** `init.user` / `clientInfo.user` `{login, role, logout}` ; réponse `401` de session expirée ; page
  `/signed-out` ; journal `<CacheDir>/audit.jsonl` (méthodes fréquentes agrégées par minute, P3) ; champ `user` du
  journal des secrets ; variables `CL_WEB_ADDR`, `CL_HEALTH_ADDR`, `CL_WEB_ALT_URLS`, `CL_AUTH_ADMINS`, `CL_AUTH_USERS` ;
  valeurs `auth.*`, ConfigMap des gabarits oauth2-proxy, `rateLimit` sur `/oauth2/`.
- Hub Linux, exe Windows, fenêtre native : **aucun changement**.

## [20261125] — v6.9.0 (plan, révisé GATE 2) : modèle et effort des teammates (#250)

- **[NEW]** méthode `teamAgentSet` `{path, agent, model, effort}` : surcharge écrite dans le frontmatter du compagnon
  `.claude/agents/<agent>.md` (clé retirée si égale au template, reste du fichier conservé octet pour octet, compagnon
  créé si absent, supprimé s'il devient vide) ; **refusée en accès distant** (`{ok:false, remote:true}`) ; effort
  contrôlé par la table de compatibilité ; teamleader : écrit aussi `model` / `effortLevel` de `.claude/settings.json`
  (valeurs résolues, réécriture textuelle minimale) — `contracts/desktop-dispatch.md` « v6.9.0 »
- **[NEW]** méthode `clientInfo` → `{remote}` ; **[NEW]** table `core.ModelEfforts`, exposée par `teamHead.modelEfforts`
  (P6 = table de la documentation de l'API) ; valeur `"default"` de `model` / `effort` = entrée « Défaut (template) »
  des menus (clé retirée, jamais grisée)
- **[CHANGED]** `TeamRow` : `model` / `effort` = valeur **résolue** pour tous les teammates (avant : modèle réel du spawn
  pour un teammate démarré) ; ajout de `agent`, `modelSrc`, `effortSrc`, `tplModel`, `tplEffort`, `running`, `editable`.
  Les clients qui affichaient `model` comme « modèle réel » affichent désormais la valeur résolue (`running` porte ce
  qui tourne) — rétrocompatible pour la forme, changement de sens assumé (décision P3).
- **[NEW]** sous-commande `claude-launcher-ng2 team-set <projet> <agent> [model=…] [effort=…]` (coque tmux, tests)
- Aucun BREAKING.

## [20261123] — v6.8.1 (plan) : quotas mutualisés, versions sans F5 (#237, #238)

- **[ADDED]** `contracts/usage-levels.md` (#237) : `$CLAUDE_CONFIG_DIR/claude-launcher-cache/usage-levels.json`, schéma 1
  (`computed_at`, `source_mtime`, `windows[]` : `kind`, `scope` brut, `resets_at`, `percent`, `exhausts_at`, `level`,
  `alert`), écrit atomiquement après chaque relevé et à la lecture si `source_mtime` ≠ mtime de `usage.json` ;
  consommé par le panneau milestone (template#160). `usage.json` inchangé.
- **[CHANGED]** seuil de l'orange (`resetLevel` = `yellow`) : épuisement prévu < **1 h** après le renouvellement pour la
  session 5 h, < **5 h** pour les hebdomadaires (`weekly_all`, `weekly_scoped`) — au lieu de 6 h pour toutes ; rouge,
  vert et « non fiable » inchangés. Même calcul pour la coque, la fenêtre native, `--web` et le fichier.
- **[CHANGED]** `contracts/template-version.md` §3 (#238) : cycle de vérification GitHub 2 min avec jeton (1 min tant
  qu'une release est attendue), **5 min sans jeton** (2 min si attendue ; décision GATE 2 : risque de 429 anonyme accepté) ; le résultat partagé n'est réutilisé que s'il
  a moins que le cycle de l'appelant − 10 s (au lieu de 10 min fixes) et la vérification suivante est calée sur son
  âge. Annonce poussée au client web par l'évènement `state` existant (pas de changement côté client).
- Aucun BREAKING.

## [20261123] — v6.8.0 : quotas colorés (#235)

- **[ADDED]** `Snapshot.usage[]` (`UsageRow`) : `resetLevel` (`red` | `yellow` | `green`, absent = projection non fiable ou données périmées) et `alert` (« ⚠ épuisé ~HH:MM », présent seulement si `resetLevel` = `red`) — à afficher sur `reset` (couleur de la date, texte d'alerte en rouge) ; calcul unique `core.ProjectExhaustion` (identique à `lib.ts` du template 0.6.0). Aucun BREAKING.

## [20261122] — v6.7.0 (plan) : fiabilisation, /start-session, teamleaders en attente (#220–#223, #231)

- **[NEW]** `contracts/attention.md` (#223) : hooks Claude Code `# cl-attention` dans `settings.json` (PreToolUse
  AskUserQuestion, Notification permission → attente ; PostToolUse, UserPromptSubmit, Stop, SessionEnd → fin),
  `CL_ATTENTION_DIR` exportée dans le script de démarrage, état `<projet>/.claude-launcher/attention/<pane>.json`
  (exclu de git), `Row.attention` / `TabInfo.attention`, évènements `attention` / `attentionEnd`, option
  `ATTENTION_NOTIFY`, notifications Windows (Wails) et navigateur ; instantané `attentionNotify` (absent = activé, suit
  le rechargement à chaud) lu par le client web ; évènement `attentionFocus` `{path, id}` (clic sur une notification
  Windows → onglet du projet sélectionné)
- **[CHANGED]** (65ca574, revue LOT-3) fin d'attente sur `PostToolUse` seulement pour une permission ou la fin de
  `AskUserQuestion` (limite : outil parallèle pendant une permission) ; coque : `ReadAttentionOf(leader de la fenêtre)`,
  leader introuvable → pas d'attente (limite : claude mort, pane resté → état jusqu'à Stop/UserPromptSubmit/SessionEnd ou 24 h)
- **[CHANGED]** (4b70f8f) boucle d'attention de la fenêtre native / `--web` : 1 s au lieu de 2 s (seuil ≤ 5 s inchangé)
- **[NEW]** option `SHARE_WRITE_TIMEOUT` (#220) ; `projectApply` / bascule d'organisation : `{ok:false, timeout:true, msg}`
  après le délai, une seule écriture abandonnée par fichier — `contracts/desktop-dispatch.md` « v6.7.0 »
- **[NEW]** question `/start-session` dans le script de démarrage d'un projet géré **sans team existante** (#231),
  toujours après `/init-project` (décision GATE 2) ; `core.TeamExists`
- Décisions GATE 2 : #220 retour à l'organisation précédente ; #223 question + permission, `ATTENTION_NOTIFY=1` par
  défaut, maquette A
- **[CHANGED]** message de repli « leader en haut » une fois par projet et par cause (#222)
- **[CHANGED]** `App.Stop` : échéance unique de 25 s, terminaux attendus (goroutines, processus), `termIn` refusé après
  l'arrêt (#221) ; arrêt forcé d'un terminal au bout de `detachWait` (5 s, plafonné à échéance − 1 s), écart
  accepté en revue
- Aucun BREAKING.

## [20261121] — v6.6.0 LOT-3 (complément #216) : env.yaml d'un projet refusé s'il tourne

- **[CHANGED]** écriture de l'`env.yaml` d'un projet (`projectApply.env`, `configSave` / `configApply` sur `project-env`, F2 coque) refusée tant qu'un blocker #216 s'applique (ouvert ici, autre launcher, conteneur actif), revérifié à l'écriture : `{ "ok": false, "field": "env", "msg", "blockers" }` ; `configValidate` permis — `contracts/desktop-dispatch.md` « env.yaml d'un projet refusé… »
- **[NEW]** `projectSettings.envLocked` / `envLockReason` (indicatifs, sans interroger les moteurs) ; `configOpen` (`project-env`) : `readOnly`, `readOnlyReason` — pas `configModel` (sans modèle structuré pour `project-env`, écart accepté)
- **[CHANGED]** (décision utilisateur) backend injoignable et projet non ouvert ici : écriture d'`env.yaml` **autorisée** avec `warn` (« état du conteneur inconnu… ») ; refus seulement sur blocker confirmé ; déplacement **et backend / image** restent fail-closed (refus) ; « non vérifiable » = délai dépassé **ou** échec rapide du backend (conteneur seulement : un projet sur l'hôte n'est jamais « non vérifiable ») ; contrôle complet hors verrou à l'écriture puis revérification rapide sous verrou sur l'état mémorisé (fenêtre courte non couverte, admise) — 60ae84f
- Exceptions : création (`create`), approbation (`envTrustAnswer`), étape `trust` de `projectMove` — jamais bloquées

## [20261121] — v6.6.0 LOT-4.2 : corrections de revue (#226, #227)

- **[CHANGED]** `note` de `configSave` / `configApply` par type : retiré pour `config.conf` (remplacé par `effect` / `apply`), **conservé** pour `backends.yaml`, `hub`, `env.yaml` (launcher) et `project-env` tant que leurs pastilles n'existent pas — `contracts/desktop-dispatch.md` « v6.6.0 — LOT-4 »
- **[CHANGED]** `configModel` : `reveal` toujours présent (`true|false`) pour une entrée secrète, `false` explicite en accès distant

## [20261121] — v6.6.0 LOT-4 (plan) : config à chaud, effet des options, éléments cachés (#225, #226, #227)

- **[CHANGED]** `config.conf` relu par date avant toute recopie dans `settings.json` et toute action qui en dépend ; `configApply` / `configSave` / `configReload` appellent `SyncLauncherEnv` (champ `sync`) ; coque : relecture à chaud sans relancer le nav — `contracts/desktop-dispatch.md` « v6.6.0 — LOT-4 »
- **[NEW]** `configModel.settings[].effect` (`immediate|project|claude|launcher`) et `effectHow` (bulle : `why`, `do`, `shell`, `action` — remplace `effectHelp`, maquette #226 A révisée) ; `configApply.apply` (`changed`, `relaunch`, `projects`) — **[CHANGED]** `ConfigReloadNote` retiré
- **[NEW]** `secretReveal {kind, key}` (maquette #227 A, H7/H8 validées) : clés `secret` seulement, jamais journalisée, refusée depuis un accès web distant, `no-store`, 10/min ; `configModel` : `reveal` par entrée secrète

## [20261120] — v6.6.0 (plan) : gestion des projets (#214 à #219)

- **[NEW]** `core.ResolveProjectPath` : base ∈ racines configurées, catégorie relative sans `..`, contrôle après liens symboliques — appliquée par `create`, `categoryCreate`, `projectMove` (et la coque tmux) — `contracts/desktop-dispatch.md` « v6.6.0 »
- **[NEW]** `projectBases`, `projectCategories`, `categoryCreate`, `createCancel`, instantané `newJob`, évènement `initProposal` / `initProposalAnswer`
- **[CHANGED]** `create` : `base` = racine configurée seulement (+ `category`, `newCategory`), `source` `empty|git|template`, `url`, asynchrone pour `git`, nettoyage complet sur échec — un appel v6.5.0 avec `base` = dossier de catégorie est refusé (interface et backend livrés ensemble, aucun client externe)
- **[CHANGED]** (amendement #215, 2026-11-21) `create` : l'interface n'émet plus `raw` (ignoré s'il est reçu) ; `source: empty` = « Projet brut » : `git init` + `remote` s'il est fourni, sans marqueur `init-proposed` ni `/init-project` ni CLAUDE.md minimal ; `template` = `git init` + `remote` facultatif + `/init-project` proposé
- **[CHANGED]** `newInfo` : `bases`, `default`, `auth` (présence du jeton / des clés, jamais leur valeur), `template` ; `roots` gardé (retrait en v7)
- **[CHANGED]** (#216, 3a36ba7) `projectMove` / reprise / annulation : verrou **par projet** (source et destination, `moves-locks/`) en plus du verrou du journal, refus « un déplacement est déjà en cours pour ce projet » ; blockers revérifiés avant `dir` et avant `ctr` ; copie entre systèmes de fichiers durable (fsync) et contrôlée par **SHA-256 par fichier** avant suppression de la source (au lieu de « nombre et taille »), dates et liens recopiés ; `moves.json` illisible → tout déplacement refusé, jamais réécrit ; `trust.json` illisible ne bloque que les projets à environnement ; `impacts[].label` aussi sur `conf` (clé partagée par deux projets de même nom)
- **[CHANGED]** (précision #216, revue LOT-3) annulation / retour arrière : `config.conf` rétabli à l'équivalent sémantique (mêmes clés et valeurs), pas à l'octet près (ordre, forme `["clé"]`, commentaire de fin de ligne)
- **[NEW]** (amendement #216, 2026-11-21, écart signalé ec0fd75) `projectMoveResume` / `projectMoveAbort {id}` (« Reprendre » / « Annuler » un déplacement inachevé de `moves.json`) ; **[CHANGED]** `projectMoveInfo` : destination facultative → `dest` (clé recalculée `key`, `keyChanged`, `crossDevice`, `exists`, `impacts` du tableau « ce qui change ») et `pending` (entrée du journal : `id`, `from`/`to`, `fromKey`/`toKey`, `step`, `done`, `msg`)
- **[NEW]** `projectMoveInfo`, `projectMove` (journal `moves.json`, retour arrière, état partiel repris)
- **[NEW]** `launcherInfo` (sans `stale` ni `backup`), `relaunch` ; coque : `ctrl+r` contextuel (relance si l'annonce est affichée, rescan sinon) ; `FindStaleProcs` filtré sur `argv[0]` = nom du binaire, `argv[1]` ∈ {mirror, layout-watch}, `CL_INNER_SOCKET` du launcher
- **[CHANGED]** sauvegarde `<exe>.bak-v<version>` avant mise à jour (une seule gardée) ; écriture atomique de `config.conf` (retentée sous Windows), balayage des `.config.conf.tmp-*`
- **[NEW]** (amendement #215, audit LOT-2.2) approbation de l'environnement d'un projet cloné : registre `trust.json` (dossier de config, jamais dans le projet), `core.EnvTrust`, `LoadEnv` refuse `pending` et réduit `ignored` au socle choisi, évènement `envTrust`, `envTrustInfo`, `envTrustAnswer` (sha contrôlé), `projectSettings.envTrust`, `projectApply.envTrust: "review"` — **[CHANGED]** `open` : `{needTrust}` pour un projet cloné non approuvé en conteneur ; choix **définitif** (pas de re-demande après un pull — H4), revu par « Revoir » des réglages
- **[RETIRÉ]** (révision GATE 2, jamais publié) `rollback`, `update-skip`, champ `stale` de l'instantané : retour arrière = procédure manuelle documentée

## [20261119] — v6.5.0 (plan rev2) : coffre partagé (#201), masquage par projet (#209)

- **[BREAKING]** coffre des secrets **commun** au hub, à l'exe Windows et au pod, en clair (`0700`/`0600`) sous `<CL_ROOT_BASE>/.config/claude-launcher-ng2/secrets/` ; refus « sous la racine partagée » **supprimé** ; secrets de projet = `<projet>/PRIVATE/` (jamais écrits par le launcher) ; migration automatique des coffres v6.4.0, ancien conservé — `contracts/backends-remote.md` « Coffre des secrets »
- **[BREAKING]** chart : `CL_SECRETS_DIR` n'est plus posé ; PVC `<release>-secrets` monté seulement pour la migration (`secrets.legacy.enabled`, `CL_SECRETS_LEGACY_DIR`) ; init `secrets-perms` supprimé — `contracts/helm-values.md` « v6.5.0 »
- **[CHANGED]** `kubeconfig.path` admis dans le coffre global ou un `PRIVATE/` de projet
- **[NEW]** `PROJECT_HIDE_IDLE` (`config.conf`), `projectApply.hideIdle` / `projectSettings.hideIdle` (`auto|default|none`), `teamHead.hideIdle.mode` et `.global` — **[CHANGED]** `teamHead.hideIdle.enabled` = valeur effective du projet (identique pour `default`) — `contracts/desktop-dispatch.md` « v6.5.0 »

## [20261118] — v6.4.0, LOT-5 : budget d'arrêt (#198)

- **[CHANGED]** arrêt du launcher borné à **25 s au pire** (ouvertures 20 s + détachements des terminaux 5 s) ; schéma du chart : `terminationGracePeriodSeconds` `minimum: 30` — l'écart signalé le 2026-11-18 est résolu — `contracts/web-server.md` « Cohérence avec le délai de grâce du pod »

## [20261118] — v6.4.0, LOT-4 : `/files/<projet>/<chemin relatif>` (#174, décision utilisateur au GATE LOT-4)

- **[BREAKING]** (interne au milestone, aucune version publiée) : `/files/<chemin interne complet>` **supprimé** ; forme unique `/files/<projet>/<chemin relatif>`, `<projet>` = nom du projet dans le launcher, projets connus seulement (inconnu → `404`) ; `/files/` sans liste (`404`) ; premiers segments en `__` réservés (appariement `/files/__claude-launcher__/pair`) — `contracts/web-server.md` « Fichiers des projets par l'interface »
- **[CHANGED]** `CL_BROWSER_PATH_MAP` / `CL_BROWSER_HINT` : une correspondance par session, racine du projet → `<CL_WEB_URL>/files/<projet>` ; serveur local 8765 du hub et de l'exe inchangé

## [20261118] — v6.4.0, LOT-4 : CSP de `/files`, sources de la NetworkPolicy (#174, #200)

- **[CHANGED]** `/files` : `Content-Security-Policy: sandbox allow-scripts allow-forms allow-modals allow-popups; frame-ancestors 'none'` au lieu de `sandbox` seul (scripts des maquettes exécutés dans une origine opaque, jamais `allow-same-origin`) — `contracts/web-server.md` (commit ffcfc72, dev-backend ; avis security en cours)
- **[NEW]** chart : `networkPolicy.ingressCIDRs` (sources `ipBlock` en plus des namespaces ; rendu refusé sans namespace ni CIDR) — `contracts/helm-values.md` « v6.4.0 » (commit 441f093, infra)

## [20261118] — v6.4.0 : appel `reattach` (#198)

- **[NEW]** `reattach {path}` → `{ok, tab}` : rattache l'onglet à une session tmux survivante après un redémarrage du serveur, sans rien créer ; appelé par le client en repli au bout d'environ 5 s (abandon à 20 s) ; `ok: false` sans erreur quand la session manque, appartient à un autre launcher, ou que l'onglet est en lecture seule ou en erreur — `contracts/web-server.md` « Appel reattach » (commit 3c0b868)
- **[CHANGED]** arrêt du launcher et ouverture d'un projet (aucun changement d'API, commit cb07c97) : bootstrap du conteneur détaché du launcher (`setsid nohup`, `/var/lib/cl/boot.{log,pid,rc}`, un seul exec, jamais relancé s'il tourne), arrêt qui attend les ouvertures en cours 20 s au plus, conteneur à moitié installé réparé au démarrage (sans session) ou à l'ouverture — `contracts/web-server.md` « Arrêt du launcher et ouverture d'un projet » ; écart signalé : `terminationGracePeriodSeconds` du schéma sans minimum face à l'attente fixe de 20 s

## [20261117] — v6.4.0 (plan, rev2 GATE 2) : fichiers et version du serveur, backends distants, coffre, NetworkPolicy, version du template

- **Retiré (rev2)** : toute authentification de v6.4.0 (#172 déplacée en v7.0.0) : oauth2-proxy, `forwardAuth`, `CL_WEB_AUTH_*`, identité transmise, adresses publiques multiples. `contracts/web-auth.md` renommé `contracts/web-server.md` ; la piste v7.0.0 y est notée.
- **[NEW]** route `/files/<chemin>`, `CL_BROWSER_PATH_MAP` des sessions vers l'adresse de l'ingress interne, appariement par `/files/__claude-launcher__/pair` (#174) — `contracts/web-server.md`
- **[NEW]** `server = {version, boot}` dans `init` et l'instantané ; bandeaux « Serveur mis à jour » / reconnexion (#198)
- **[NEW]** chart : `networkPolicy` **activée par défaut**, coffre `secrets.persistence`, `rbac.extraNamespaces`, `backends.{docker,kubeconfigs}` ; `externalIngress.*` **préparé mais refusé au rendu** — `contracts/helm-values.md` « v6.4.0 »
- **[NEW]** coffre des secrets `CL_SECRETS_DIR` ; clés ssh et `known_hosts` par backend saisies dans l'interface ; appels `backendSecretGet/Set/Delete`, `backendHostScan`, `backendKnownHostsSet` ; **règle d'écriture provisoire** (ingress interne et fenêtre native) jusqu'à v7.0.0 — `contracts/backends-remote.md` (#194)
- **[NEW]** `kubeconfig` d'un backend k8s : coffre (`kubeconfig: true`) ou chemin ; priorité sur le ServiceAccount (#193). **[CHANGED]** par rapport au texte de #193 : le champ est modifiable depuis l'interface (règle provisoire), hors de l'empreinte d'exposition en v6.4.0
- **[CHANGED]** image : clients ssh, docker (binaire statique), podman (`podman-remote`) (#194)
- **[CHANGED]** version du template : comparaisons ordonnées, titre de la carte TEAM = version du projet, `teamHead.tplNewer`, vérification GitHub authentifiée, conditionnelle, partagée par poste, quota visible — `contracts/template-version.md` (#199)
- **Aucun BREAKING.**

## [20261117] — v6.3.0, LOT-5 : commutateur du masquage des teammates inactifs (#188)

- **[NEW]** clé `TEAM_HIDE_IDLE_ENABLED` de `config.conf` (`1` par défaut) : désactive le masquage sans perdre le délai `TEAM_HIDE_IDLE` — `contracts/desktop-dispatch.md`
- **[NEW]** `cards.teamHead.hideIdle` (`enabled`, `delay`) : état du masquage sur la carte TEAM
- **[CHANGED]** règle de visibilité quand le masquage est désactivé : aucun teammate caché, entrées `h` de `@cl_panevis` retirées, panes de la réserve ramenés — `contracts/tmux-options.md` « Masquage désactivé »
- **[CHANGED]** `teamToggle` : la bascule qui cacherait un teammate est refusée quand le masquage est désactivé ; `cards.team[].hidden` faux et `idleLeft` à 0 dans ce cas
- Aucun `BREAKING` : sans la nouvelle clé, comportement de la v6.2.0 (`TEAM_HIDE_IDLE=0` compris).

## [20261117] — v6.3.0, LOT-4.4 : interface web accessible sans jeton (décision utilisateur)

- **[NEW]** `desktop_web.access` (`token` | `none`, défaut `token`), variable `CL_WEB_ACCESS`, champ `webUI.access`, clé `desktop_web.access` de `configModel` / `configApply` — `contracts/desktop-web.md` « Mode d'accès »
- **[NEW]** mode `none` : ni jeton, ni cookie, ni session ; `Host`, origine, méthode et corps JSON toujours contrôlés ; `GET /?t=…` redirigé vers `/` ; accepté seulement en boucle locale ou avec une adresse publique en `https`
- **[NEW]** chart : valeur `web.access`, variable `CL_WEB_ACCESS` du pod — `contracts/helm-values.md`
- **[CHANGED]** chart : accès **sans jeton par défaut** (`web.access: none`) ; `NOTES.txt` sans lien d'amorçage ; `none` sans Ingress refusé au rendu
- **[CHANGED]** `/api/call`, `/api/events` : `Sec-Fetch-Site: cross-site` refusé (`403`, `origin`), dans les deux modes
- **[CHANGED]** `webUIRegen` et `webUIOpen` en mode `none` : refus de la régénération, ouverture sans `?t=`
- Aucun `BREAKING` pour le hub Linux et l'exe Windows : sans réglage, le mode reste `token`. Le serveur de maquettes n'est pas concerné.
- Risques acceptés jusqu'à v6.4.0 (#172) : tout poste de la liste d'adresses de l'Ingress pilote les projets ; tout pod du cluster atteint le Service sans passer par l'Ingress (pas de NetworkPolicy).

## [20261116] — v6.3.0 : launcher dans Kubernetes (#165 à #171, #173, #175 à #177), réglages des serveurs web (#183)

- **[NEW]** `CL_ROOT_BASE` et `--root-base` : racine de base ; ordre `CL_CONFIG_DIR` > racine de base > dossier du binaire > dossier personnel (#165) — `contracts/launcher-env.md`
- **[NEW]** `CL_HUB_NAME`, `CL_CACHE_DIR` : nom et dossier d'état du launcher (#169)
- **[NEW]** `CL_IN_CLUSTER`, `CL_ALLOW_HOST_BACKEND`, `CL_K8S_VOLUMES` : launcher dans un cluster — backend k8s par le ServiceAccount du pod, namespace du pod, backend k8s implicite, backend `host` refusé (#168, #169)
- **[CHANGED]** diagnostic et « Tester » d'un backend k8s **en cluster** : contrôle de chaque droit, contrôle du montage du PVC, plus d'étape `get namespace` (#168) — hors cluster, inchangé
- **[NEW]** `CL_UPDATE_MODE` (`auto` | `notify`) : annonce de version sans installation (#167)
- **[CHANGED]** `desktop --web` **en cluster** : jeton conservé dans le cache au lieu d'un jeton neuf à chaque démarrage (#167) — hors cluster, inchangé
- **[CHANGED]** `desktop --web` : arrêt propre sur `SIGTERM` / `SIGINT` (#167)
- **[NEW]** image `ghcr.io/ccoupel/claude-launcher` (tags `vX.Y.Z`, `vX.Y.Z.a`) (#167)
- **[NEW]** `desktop_web.enabled` (commutateur) et `desktop_web.url` (adresse publique) ; option `--url`, variable `CL_WEB_URL` (#183, #171) — `contracts/desktop-web.md` ; sans `enabled`, comportement de la v6.2.0
- **[NEW]** routes `GET /healthz` et `GET /readyz`, sans session ni contrôle de `Host`, sans information (#167)
- **[CHANGED]** `GET /api/events` : en-têtes `X-Accel-Buffering: no` et `no-transform` ; reconnexion de l'interface à délai croissant ; session perdue signalée (#171)
- **[CHANGED]** cookie de session : attribut `Secure` quand l'adresse publique est en `https` (#171) — sans adresse publique, inchangé
- **[NEW]** instantané `webUI` : champs `enabled`, `url`, `server` ; `configModel` / `configApply` `kind: "hub"` : clés `desktop_web.enabled`, `desktop_web.url` (#183, #171)
- **[NEW]** chart Helm `deploy/helm/claude-launcher` et ses valeurs (#170, #173) — `contracts/helm-values.md`
- **[NEW]** chart : `volume.create` — le chart crée le PVC de la racine (et, en option, le PV statique : droits cluster), conservés à la désinstallation (`helm.sh/resource-policy: keep`) ; défaut inchangé (PVC existant) (#170)
- **[CHANGED]** chart (revue et audit LOT-4.2) : Role réduit aux appels réels (`pods/exec` create seul, `statefulsets` sans update, `events` list, PVC get) ; liste d'adresses validée entrée par entrée (/8 IPv4 et /16 IPv6 au minimum) ; `rootBase` normalisé ; `extraEnv` et `ingress.annotations` ne peuvent pas remplacer les variables et annotations posées par le chart ; `clusterIssuer: a-renseigner` refusé ; racine du conteneur en lecture seule ; QUALIF dans le namespace `claude-qualif` sur la racine dédiée `/share/MFS/ROOT/CLAUDE-QUALIF` (#170, #173)
- Aucun `BREAKING` : sans les nouvelles variables ni les nouveaux réglages, hub Linux et exe Windows se comportent comme en v6.2.0.

## [20261115] — v6.2.0 : tailles par zone (#150), carte TEAM (#151), en-têtes (#152), rafraîchir (#158), interface web (#163)

- **[NEW]** préférences par poste `treeFontSize`, `cardsFontSize` (#150) — rendues aussi par `configModel` `kind: "hub"`
- **[NEW]** `cards.teamHead` (`tpl`, `claude`, `odd`) et `cards.team[].odd` (#151) — champs existants conservés
- **[NEW]** `layout.panes[].state` (`lead` / `active` / `idle` / vide) (#152) — `role` et `active` inchangés
- **[NEW]** options tmux de pane `@cl_state`, `@cl_name` et options de fenêtre `pane-border-*` posées par le launcher qui a la main (#152) — `contracts/tmux-options.md` ; un launcher antérieur les ignore
- **[NEW]** `refreshProject` + évènement `refresh`, `forceClose`, `forceCloseConfirm` ; lignes de l'instantané : `refreshing`, `canForce` (#158)
- **[NEW]** réglage `desktop_web` de `backends.yaml` (`defaults` / `hubs.<machine>[.<système>]`), champ `webUI` de l'instantané, méthode `webUIOpen` (#163)
- **[CHANGED]** `clipboardRead` / `clipboardWrite` : `unavailable` décidé **par appel** (client web) et non plus par processus ; `quit`, `setTheme` refusés à un client web (#163) — rétrocompatible pour `desktop --web` seul
- **[CHANGED]** `desktop --web` sans `--addr` : utilise `desktop_web.listen` s'il est fixé (sinon port libre, inchangé) (#163)
- **[NEW]** clés `LAYOUT_MODE` (`top` | `left`, défaut `top`), `LAYOUT_LEFT_LEADER_PCT`, `PROJECT_LAYOUTS` de `config.conf` (#153) — sans réglage, la mise en page est inchangée
- **[NEW]** `projectSettings` : `layout`, `layoutAuto`, `layouts` ; `projectApply` : argument `layout` (#153)
- **[CHANGED]** `projectApply` : `colorSaved` vrai dès que `config.conf` est écrite, pour la couleur ou pour l'organisation (#153) — rétrocompatible
- Coque Linux (#152) : forme arrêtée — ligne de titre par pane (`pane-border-status top`), maquette A retenue
- Aucun `BREAKING`.

## [20261113] — v6.1.0 : panes cachés (#136) et configuration structurée (#118)

- **[CHANGED]** `cards.team` (interne à l'exe : frontend embarqué, aucun consommateur externe) — une ligne par teammate, champ `count` retiré, champs `pane`, `started`, `active`, `hidden`, `pinned`, `idleLeft` ajoutés (`contracts/desktop-dispatch.md`)
- **[NEW]** `clipboardWrite`, `clipboardRead` (LOT-4, #155) — presse-papiers du poste par le runtime Wails, « indisponible » en `--web` ; **[CHANGED]** `termInput` rend un refus (`readonly`, `toobig`) au lieu d'ignorer la saisie
- **[NEW]** `projectSettings`, `projectApply` (LOT-3.2, #148) — réglages d'un projet : backend, image, couleur, `env.yaml` structuré, aperçu fusionné avec provenance (`contracts/desktop-dispatch.md`)
- **[ADDED]** `cards.team[]` (cycle 4) — `tplState` (`ok`/`late`/vide), `tplTarget`, `companionFile` : état du template par teammate (`contracts/desktop-dispatch.md`)
- **[NEW]** `teamToggle` — bascule caché / visible d'un teammate inactif
- **[NEW]** options tmux `@cl_panevis` (fenêtre), `@cl_idle_at`, `@cl_home` (pane) et session de réserve `cl-hidden` — `contracts/tmux-options.md` ; un launcher antérieur les ignore (panes cachés laissés dans la réserve)
- **[NEW]** `configModel`, `configApply`, `backendTest`, `backendStates` — configuration structurée
- **[NEW]** `projectSettings`, `projectApply` — réglages d'un projet
- **[NEW]** clé `TEAM_HIDE_IDLE` de `config.conf` (défaut 30, 0 = jamais) ; préférence par poste `termFontSize`
