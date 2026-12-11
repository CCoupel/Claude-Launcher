# Tests mis en attente par la v8 (`v8-RIEN-A-PERDRE`)

Chaque test testait la pile projet de `App` (retirée, #297 tâche 2). Le comportement doit être re-testé sur l'instance d'identité au lot cible. Aucun `v8-RIEN-A-PERDRE` ne doit rester à la fin du LOT-1.5 (`grep -rn v8-RIEN-A-PERDRE ng2`).

| Test | Fichier | Lot cible |
|---|---|---|

## Déplacement : reclassés LOT-1.4 (justification, une ligne par test)

Le déplacement de l'IDENTITÉ (compagnon, journal `users/<id>/moves.json`, sceau relié) est couvert par `ng2/core/usermove_test.go`, `ng2/specs/move13`, `ng2/core/companionfiles13_test.go` et `ng2/ui/desktop/usermove13_test.go`. Les tests ci-dessous visent la pile NATIVE (App, chemins de l'hôte, journal et registre communs) retrouvée au LOT-1.4 :

- `TestBlockersRevérifiésAvantDirEtCtr` : revérification des blockers natifs (tmux, conteneur)

## /files et teamAgentSet : reclassés LOT-1.4 (justification, une ligne par test)

Le service de projet est couvert par `ng2/specs/serve13` (en-têtes, plage 206/416, liste, traversée, 503 nommé) et `ui/desktop/files13_test.go` (/files/_admin → 404, segment local-admin). Les tests ci-dessous visent l'ancien espace `_admin` / `app.nodes` / chemins hôte :

