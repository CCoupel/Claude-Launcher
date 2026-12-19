# Release v8.2.2 - Les paquets en « + » (libstdc++, g++) sont enfin acceptés

**Date** : 2026-12-19

La 8.2.2 est une correction ciblée : certains paquets système indispensables à la compilation ne pouvaient pas être
déclarés dans un projet.

## Corrections

- **Paquets dont le nom finit par `+`** : un nom comme `libstdc++` ou `g++` est désormais admis dans la liste des
  `packages` d'un projet. Auparavant il était refusé à tort, ce qui empêchait d'installer ces paquets au démarrage du
  conteneur. Les noms terminés par `.`, `_` ou `-` restent refusés, par prudence.

## À savoir

- Sous Debian et Ubuntu, le paquet de la bibliothèque standard C++ s'appelle `libstdc++6` (et non `libstdc++`) :
  utilisez ce nom pour l'installer.
- **Projets existants** : le script de démarrage est mis à jour à la réouverture du projet. Une question de mise à
  niveau (`cl.boot`) peut alors vous être posée pour chaque projet déjà créé : acceptez-la pour profiter de la
  correction.

## Comment mettre à jour

- **Poste** : installez la nouvelle version depuis la page des releases.
- **Cluster (Helm)** : mettez à jour l'image de la release. Aucune autre action n'est requise.

## Liens

- [Journal des changements](../../../CHANGELOG.md)
- [Release GitHub v8.2.2](https://github.com/CCoupel/Claude-Launcher/releases/tag/v8.2.2)
