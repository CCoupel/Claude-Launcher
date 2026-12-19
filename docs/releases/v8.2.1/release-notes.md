# Release v8.2.1 - Une carte projet plus fiable, moins de fausses alertes

**Date** : 2026-12-18

La 8.2.1 corrige plusieurs défauts de la 8.2.0 et rend la première installation plus prévisible.

## Nouveautés

### Première installation : le backend `host` seul
Sans fichier `backends.json`, docker et podman présents sur la machine ne sont plus détectés d'office. Seul le backend
`host` est disponible. Pour travailler dans un conteneur (docker, podman ou Kubernetes), déclarez le backend dans
`backends.json`. Les trois états des backends s'appliquent à tous les types.

### Carte projet « géré par template »
La carte indique qu'un projet est géré par le template, avec sa version quand elle est connue. Les cartes Team et
Projet affichent la même chose que l'administration, que le projet soit ouvert ou non.

### Lecture des fichiers plus rapide
Les fichiers d'un projet sont lus en un seul appel, gardé 60 secondes et renouvelé à chaque écriture. Si la lecture
échoue, le dernier état connu reste affiché, marqué comme périmé.

### Changement d'image d'un projet plus sûr
Une confirmation est demandée si la session est ouverte. Si le nouveau conteneur ne démarre pas, l'ancienne image est
rétablie automatiquement.

## Corrections

- Fausse alerte « claude sans jeton » : l'absence de jeton n'est annoncée que lorsqu'elle est vérifiée.
- Jeton GitHub : l'expiration n'est signalée que sur preuve de GitHub, contrôlée au plus une fois toutes les 30 minutes ;
  le libellé « non transmis par la plateforme » apparaît quand l'information manque.
- Version du template qui oscillait dans l'état de l'administration.
- Bandeau d'administration : préfixe de l'état personnalisé corrigé.
- Pod sans hôte déclaré : plus de backend `host` fantôme ; un hôte déclaré n'est plus écrasé.
- Sécurité : la carte projet n'exécute plus git dans un dépôt dont la configuration peut lancer un programme ; elle
  affiche alors seulement la liste des fichiers. Un fichier de configuration d'équipe en lien dur est refusé.

## Comment mettre à jour

- **Poste** : installez la nouvelle version depuis la page des releases.
- **Cluster (Helm)** : mettez à jour l'image de la release. Le compagnon de fichiers de chaque identité est recréé une
  seule fois, volumes et PVC conservés.
- Si vous comptiez sur la détection automatique de docker ou podman, ajoutez ce backend à `backends.json`.

## Limites connues

Sur la carte projet, un `.git` qui est un fichier (worktree, submodule), un dépôt LFS ou un `includeIf` n'affichent plus
la branche ni les révisions : la liste des fichiers reste affichée. C'est un choix de prudence.

## Liens

- [Journal des changements](../../../CHANGELOG.md)
- [Release GitHub v8.2.1](https://github.com/CCoupel/Claude-Launcher/releases/tag/v8.2.1)
