# Carte d'un projet de l'utilisateur — sources (v8.2.1, #419)

Réponse de `cardsFor` (et évènement `cards`) pour un projet de conteneur ; **une seule source par élément**.

| Élément | Source | Cache |
|---------|--------|-------|
| Registre des agents (`team[].name`, modèle, tag, compagnon), version du template (`teamHead.tpl`), image, git, fichiers | **compagnon** (instantané regroupé, `companion-snapshot.md`) | 60 s, invalidé par une écriture |
| Config de team (membres, `tmuxPaneId`) | **compagnon**, montage `.claude` en lecture seule (`teams/<team>/config.json`, ≤ 64 Kio, sans lien, sous `teams/`) | 5 s, relue tout de suite quand le nombre de panes change |
| Panes (démarré, actif, caché, version de claude) | **tmux du conteneur** (seulement si le projet est ouvert) | mémoire du watcher |

- **Fusion unique** : `TeamLinesFor(registre, LiveMembers(config de team, panes), panes, …)` puis `ApplyTeamHead(lignes, tag du template)`, pour un projet ouvert comme pour un projet en marche non ouvert (même lignes, même version).
- **Non ouvert** : aucun pane ; les membres de la config de team sont marqués démarrés « d'après la team » (`started:true`, sans pane) ; sans config, lignes du registre seules. La colonne « attente » par agent n'est pas affichée.
- **Image** (`image`, Réglages) : champ `image` de `.claude-launcher/env.json` ; repli sur l'objet du backend seulement si le fichier n'en dit pas.
- **`stale`** : instantané relu en échec, dernier bon instantané (< 5 min) rendu ; `staleUpd:true` sur la carte. Un échec de relecture est mémorisé 12 s (pas de tentative par lecteur).
- Le serveur n'ouvre jamais le `~/.claude` du serveur pour un projet de conteneur.

## Indicateur « template » de la carte Projet (légende, slot `tpl`)

Projet de conteneur : **géré** = `agents.registry` non vide dans `.claude/project-config.json` (même règle que l'admin, `core.RegistryManaged`) ; **version** = `tag` de `TEMPLATE_claude/.template-source.json`, sinon de `.claude/.template-source.json` — jamais `template_version` de `project-config.json`, jamais inventée. Sources : l'instantané du compagnon, donc identique ouvert ou non. États : sans registre → « non géré par template » ; registre + version → « template vX à jour » (ou « en retard » si le template adopté par le launcher est plus récent) ; registre sans version → **nouvel état** « géré par template (version inconnue) » (icône ◈, champ additionnel de la légende, pas de BREAKING).

## Pastille d'état d'un teammate (carte Team) **[CHANGED v8.2.3, #433]**

Trois états, sur les pastilles existantes (aucun libellé ni classe nouvelle) :

| Pastille | État | Détermination |
|---|---|---|
| ○ gris | **déclaré** | membre du registre / de la team sans pane tmux vivant et hors processus du leader |
| ● plein | **spawné** | pane tmux vivant apparié au membre, ou membre `in-process` (`tmuxPaneId`/`backendType` « in-process », aucun pane) ; au repos |
| ● plein vert | **actif** | spawné ET `isActive` du `config.json` de la team |

- **Mode tmux imposé** : `isActive` n’est écrit par claude que si les teammates sont lancés dans un pane tmux ; en mode `in-process` (défaut récent de claude) il n’y a ni pane ni activité. Le launcher écrit donc `"teammateMode": "tmux"` dans le `settings.json` de claude de chaque identité (hôte : `SyncLauncherEnv` ; conteneur d’un utilisateur : à l’ouverture, avec le hook navigateur), de façon idempotente, les autres clés conservées. Effet à la prochaine création de team. Même source qu’en v7.2. Le leader n’est pas dans la team : jamais « actif ».
- Un teammate `in-process` n'a ni pane ni `isActive` : il est « spawné », jamais « actif ». Un membre tmux dont le pane n'est plus vivant reste « déclaré ».
- La même valeur d'activité alimente la teinte du pane, l'en-tête de pane, l'ordre des panes et le masquage des inactifs.
