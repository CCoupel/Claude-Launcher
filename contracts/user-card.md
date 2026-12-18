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
