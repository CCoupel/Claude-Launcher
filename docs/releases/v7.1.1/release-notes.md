# Release v7.1.1 - Validations pods neufs et finitions (brouillon)

**Statut** : brouillon (LOT-2 et LOT-4). Notes définitives à figer après la validation du dernier lot.

## Changements de comportement

- **Paquets de l'utilisateur** (#328) : un seul format `[gestionnaire:]nom` (`gh`, `apt:jq`, `apk:github-cli`), fusionné
  commun → template → projet. `packages_by_manager` est obsolète : converti automatiquement, avertissement affiché.
- **`setup` avant « prêt »** (#328) : le projet n'est déclaré prêt qu'après paquets et `setup`.
- **Délais réglables** (#328) : clé `timeouts` (`packages`, `setup_command`, `setup`), bornée, à chaque niveau.
- **Environnement transmis au démarrage** (#328) : un environnement modifié est pris en compte à l'ouverture ;
  redémarrage proposé `[o/N]` (défaut : non) si le conteneur tourne.

- **`run_as` changé sur un stockage déjà géré** : refusé au démarrage, sans `chown -R` automatique. Remède : remettre le `run_as` d'origine, ou changer le propriétaire soi-même puis supprimer `/space/.claude/.cl-owner`.
- **`gh` requis** avant que le projet soit prêt (#304).
- **`sudo` sans mot de passe** pour l'uid du projet, au démarrage et dans la session (#330). Risque accepté : [ADR 0001](../../adr/0001-sudo-conteneur-utilisateur.md).
- **Mise à niveau automatique** des conteneurs créés avant cette version, à l'ouverture (#327).

## Corrections

- Faux refus « stockage non accessible » et arrêts de conteneurs sains au démarrage (#317).
- Contrôle de stockage borné dans le temps (`CL_FOREIGN_TIMEOUT`, 60 s par défaut) (#314).
- Balayage des fichiers `.cl-env.*` du hub (#315).
- Messages des hooks et du journal d'installation harmonisés (#329).
- Paquets dont le nom contient un point : apt ne retombe plus en regex ; nom exact exigé, fichiers `.deb`/`.rpm`/`.apk` refusés (revue sécurité M1, #328).

## Limites connues

- Docker : un échec de contrôle de session peut encore être pris pour une session absente (rare) ; à valider sur démon réel.
- Kubernetes : un ancien pod peut répondre « prêt » pendant son remplacement ; à valider sur cluster réel.
- Dépôts dnf/apk : non testés sur images réelles.
