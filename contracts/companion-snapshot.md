# Instantané d'un projet par le compagnon (v8.2.1, #398)

> **NEW**, non BREAKING. Code : `ng2/core/filesnapshot.go`, cache `ng2/ui/desktop/usersnapshot.go`. Plan : `.claude/workflow/plan-8.2.1.md` LOT-2.1.

## 1. Pourquoi
Le détail et la carte d'un projet de conteneur lisaient la configuration, les agents, la source du template, `env.json` et le git par 4 à 5 exec compagnon, toutes les 3 s. Un **instantané** les regroupe en **un seul exec**, gardé **60 s** par projet.

## 2. API (`core.ProjectFiles`)
`Snapshot(ctx, cat, proj) (ProjectSnapshot, error)` — compagnon : un exec ; local (host / poste) : lecture directe, mêmes gardes que `Read`, aucun exec.

`ProjectSnapshot { Card UserCard ; Teammates []Teammate ; Config, TemplateSource, EnvJSON []byte }`

| Champ | Source |
|-------|--------|
| `Config` | `.claude/project-config.json` |
| `TemplateSource` | `TEMPLATE_claude/.template-source.json`, sinon `.claude/.template-source.json` |
| `EnvJSON` | `.claude-launcher/env.json` |
| `Teammates` | registre de `Config` + `.claude/agents/*.md` (≤ 80 fichiers), même logique que sur disque (`teammatesFrom`) |
| `Card` | `userCardScript` (git, fichiers) |

## 3. Gardes
- `cat` / `proj` invalides : refus **sans exec**.
- Chaque fichier : ordinaire, **ni lien** (`! -L`), `realpath` sous le dossier du projet, **≤ 64 Kio** ; sinon **omis** (jamais tronqué ni suivi hors du projet). Seuls des chemins fixes et `.claude/agents/<nom sûr>.md` sont lus : **jamais** `.claude/.credentials.json` ni le reste de `.claude` du stockage.
- Git : uniquement `userCardScript` (LOT-1 : configuration du dépôt contrôlée en échec fermé, `GIT_CONFIG_NOSYSTEM`/`GLOBAL`) ; une configuration exécutable → carte sans git.
- Sortie : `@@SNAP1`, blocs `@@F <chemin> <taille>` + octets, `@@CARD` + lignes de carte, `@@END`. Toute irrégularité (en-tête, taille, chemin hors liste, doublon, fin absente) → **erreur**, jamais un instantané inventé.

## 4. Cache (`ui/desktop`)
- Par backend et projet ; TTL **60 s** (`snapFilesTTL`) ; un seul fetch à la fois par projet.
- **Invalidation** : écriture d'un compagnon d'agent (`teamAgentSet`), écriture de Réglages (`projectApply`), ouverture, fermeture, création, suppression (`invalidate()` de l'utilisateur).
- **Échec** : dernier instantané rendu avec `stale = true` ; jamais lu : l'erreur.
- Hors périmètre (LOT-2.2) : TTL team 5 s, config de team, fusion unique.
