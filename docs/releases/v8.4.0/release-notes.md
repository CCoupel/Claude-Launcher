# Release v8.4.0 - Réglages modèle et effort des teammates, visibilité forcée, pages personnelles admin

**Date** : à publier (QUALIF 8.4.0.9)

La 8.4.0 regroupe huit lots : pages personnelles d'un admin (#450), visibilité forcée des teammates (#455), modèle et effort
par défaut avec réglage des teammates en accès web (#451), compteurs « en marche » (#463) et corrections de tests et de
démarrage (#439, #440, #452, #453).

## Nouveautés

### Modèle et effort par défaut (#451)
« Mes paramètres › Launcher » (groupe « Claude Code ») et la page « Défauts » règlent `CLAUDE_MODEL` et `CLAUDE_EFFORT`.
Au niveau d'un projet, « Défaut de Claude Code » signifie : le projet n'impose rien et suit le réglage du compte.

### Teammates réglables depuis le navigateur (#451)
La cellule « modèle · effort » de la carte TEAM se règle depuis le navigateur, comme dans la fenêtre native.
- Tout agent du registre est réglable, même sans template : le compagnon `.claude/agents/<agent>.md` est créé à la volée.
- Le teamleader se règle aussi quand il est hors registre. Le cdp et les agents hors registre ne sont pas réglables.
- La ligne du leader affiche la valeur effective. Le menu indique « masqué par : … » quand le projet impose une valeur.

### Œil de visibilité forcée (#455)
Sur la ligne d'un teammate, l'œil passe par trois états : cycle normal → forcé visible → normal. Un teammate forcé visible
n'est jamais masqué. La coque tmux le marque ◉.

### Ligne « Hors liste » (#463)
Les projets en marche qui n'ont pas de ligne dans l'arbre sont comptés à part. Le total en marche est la somme des lignes
par catégorie et de « Hors liste ».

## Changements de comportement

- **Pages personnelles d'un admin (#450)** : « Mes paramètres › Launcher » règle l'identité de l'admin, pas la plateforme.
  La page Plateforme reste distincte.
- **Décompte « en marche » (#463)** : les décomptes par catégorie se font sur `running`, avec le même ensemble que le total.
  `open` et `stopped` sont inchangés.

## Corrections

- Démarrage : le marqueur de propriétaire est écrit de façon atomique ; un échec d'écriture de phase est signalé (#440).
- Tests : suppression de l'attente de 2 min, indépendance à l'ordre pour la certification, procédure de validation fiable (#439, #452, #453).
- Un teammate forcé visible n'est plus jamais masqué (#455).

## Problèmes connus

- Flakes hors lot, suivis en issues : #409, #411, #459, #460, #461, #462, #464.
- `TestConf408AuditYAMLIgnoreUneSeuleFois` dépend de l'ordre d'exécution (préexistant) et peut échouer à la NR complète.

## Contrats

Changements listés dans `contracts/CHANGELOG.md`, entrées 20261226 à 20261227e. Tous sont additifs ; aucun n'est BREAKING.
