# Contrat — suivi des milestones d'un dépôt : `milestones/<owner>__<repo>.json` (v8.3.0, #446)

> **NEW**. Modèle : `usage-levels.md` / `usage.json` (réponse brute partagée, fraîcheur et recul communs).
> Producteur : Claude-Launcher ≥ 8.3.0 (`ng2/core/milestonecache.go`). Consommateurs : carte Milestone, coque tmux et badge du launcher ;
> le panneau milestone du template (proposition, §8 — **pas encore adopté** : sans effet tant que le template ne l'est pas).
> Remplace `milestones-v2.json` (cache NG2 par chemin de projet) : **[REMOVED]**, lu en repli une version puis effacé (§7).

## 1. Emplacement (mode poste)
`$CLAUDE_CONFIG_DIR/claude-launcher-cache/milestones/<owner>__<repo>.json` — même dossier partagé que `usage.json` (monté au même chemin dans
tous les conteneurs, propre au compte). `<owner>` et `<repo>` : `^[A-Za-z0-9_.-]{1,100}$`, ni `.` ni `..` ; un nom invalide : aucun fichier.
Fichier voisin `<owner>__<repo>.json.err` : dernier échec de relevé (§5).

## 2. Format brut — schéma 1
```json
{ "schema": 1, "repo": "owner/repo", "fetched_at": "2026-12-24T09:12:03.512Z", "by": "launcher",
  "milestones": [ { "title": "v8.3.0", "state": "open", "open_issues": 3, "closed_issues": 2,
                    "due_on": "2026-12-20T00:00:00Z", "closed_at": null, "description": "…" } ],
  "issues_open": [ { "number": 446, "title": "…", "labels": ["LOT-4", "EN COURS"], "milestone": "v8.3.0" } ],
  "issues_closed_current": [ { "number": 444, "title": "…", "labels": ["LOT-1"], "milestone": "v8.3.0" } ],
  "current": "v8.3.0",
  "labels": { "LOT-1": "Changement d'uid d'exécution" },
  "label_colors": { "EN COURS": "0e8a16", "LOT-1": "5319e7" },
  "prs_open": [ { "number": 12, "title": "…", "draft": false } ],
  "release": { "tag": "v8.2.5", "published_at": "2026-12-23T18:00:00Z" } }
```
| Champ | Règle |
|-------|-------|
| `schema` | `1` ; toute autre valeur : fichier **ignoré** (jamais une erreur). |
| `repo` | `owner/repo` du fichier ; doit égaler le dépôt du projet (sans casse), sinon ignoré. |
| `fetched_at` | RFC3339 UTC, millisecondes : instant du relevé. Le plus récent gagne. |
| `by` | `"launcher"` \| `"panel"` : producteur. Information seulement. |
| `milestones` | **state=all**, tels que l'API GitHub les rend (`title`, `state`, `open_issues`, `closed_issues`, `due_on`, `closed_at`, `description`). ≤ 100. |
| `issues_open` | issues **ouvertes** de tous les milestones (sans les PR) : `number`, `title`, `labels` (noms), `milestone` (titre ou `null`). ≤ **500**. |
| `issues_closed_current` | issues **fermées** du milestone en cours seulement (un lot livré reste dans l'arbre). ≤ **500**. |
| `current` | titre du milestone en cours (règle du panneau : ouvert, avec due date, le plus anciennement démarré) ou `null`. Recalculable depuis `milestones`. |
| `labels` | description de chaque label `LOT-N[.M]` (objectif du lot) ; ≤ **200**. |
| `label_colors` | couleur GitHub `rrggbb` (6 hex) des labels de phase, `BLOQUE` et `LOT-N[.M]` ; ≤ **200** ; valeur non hexadécimale écartée. Absent : repli sur le thème côté interface. |
| `prs_open` | PR ouvertes ; ≤ 200. |
| `release` | dernière release publiée (ni brouillon ni pré-release) ou `null`. |
Bornes : titres tronqués à **200** caractères ; fichier ≤ **1 Mio** (au-delà : ignoré). Tout JSON invalide, champ de type inattendu ou borne dépassée : fichier ignoré.

## 3. Fraîcheur (relecture périodique)
Un relevé n'est fait que si le fichier est **absent** ou son mtime a plus de **1,5 × 5 min** (450 s). Même règle pour le launcher et, à l'adoption, le panneau.

## 4. Écriture
Atomique (fichier temporaire du même dossier, puis `rename`). Le `fetched_at` **le plus récent gagne** : un écrivain lent ne remplace pas un fichier plus récent. Droits 0644, dossier 0755.

## 5. Échec et recul commun (`.err`)
`<fichier>.err` : une ligne de texte (cause, sans secret) ; **sa date** est celle du dernier échec. Pas de relevé périodique si `.err` a moins de **5 min** (recul commun). Un **délai imposé par GitHub** (403/429 de quota, `Retry-After` / `X-RateLimit-Reset`) date `.err` dans le futur (heure d'un nouvel essai) : **personne** ne relève avant. Un relevé réussi supprime `.err`.

## 6. Relecture forcée (⟳)
Le ⟳ d'un projet (#448) **ignore** la fraîcheur (§3) et le recul de 5 min (§5) ; il ne respecte que le **délai imposé par GitHub**, qu'il affiche (« quota GitHub : nouvel essai possible vers HH:MM »). Sur échec, le fichier précédent est gardé.

## 7. Lecteurs du launcher
- Carte, coque tmux, badge : **même source** (un fichier par dépôt). La coque tmux et le badge lisent le fichier au lieu de `milestones-v2.json`.
- `milestones-v2.json` : lu **en repli** une version (8.3.x) si le fichier du dépôt est absent, puis **effacé** à la première écriture d'un fichier partagé.

## 8. Mode serveur (compte d'utilisateur)
- Le launcher **n'écrit rien** dans le `.claude` de l'utilisateur. Sa valeur vit **en mémoire**, partagée par les instances du **même compte** : clé = espace du compte + `owner/repo` + empreinte du jeton GitHub (4 octets de SHA-256). Une seule lecture en vol ; une lecture de moins de 2 s d'une autre instance est reprise. **Rien ne passe d'un compte à un autre.**
- **Fichier du panneau (P5)** : le launcher lit `milestones/<owner>__<repo>.json` du `.claude` **de l'identité** par l'**instantané du compagnon** (`companion-snapshot.md`, champ `milestones`), en lecture seule. Il le **retient** s'il est valide (§2), frais (§3) et **plus récent** que sa propre valeur ; sinon il l'**ignore**, sans erreur (absent, corrompu, schéma inconnu, périmé, autre `repo`, trop gros) et relève lui-même.
- Le fichier n'existera qu'une fois le template adapté (§9) : d'ici là, sans effet.

## 9. Proposition au template (`milestone-panel`)
1. Lire `…/claude-launcher-cache/milestones/<owner>__<repo>.json` s'il est frais (< 1,5 × 300 s) et de schéma 1 ; construire la vue depuis ses données brutes, sans appel `gh`.
2. Après `gh issue edit`, `SendMessage`, `Agent` ou `/panel-milestone` : relever comme aujourd'hui puis **réécrire** le fichier atomiquement (`by:"panel"`) ; le launcher le reprend (disque en mode poste, instantané en mode serveur).
3. Respecter `.err` et le délai GitHub ; fichier absent ou schéma inconnu : comportement actuel.
