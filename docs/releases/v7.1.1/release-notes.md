# Release v7.1.1 - Validations pods neufs et finitions (brouillon)

**Statut** : brouillon LOT-2. Le README final et les notes définitives sont rédigés au dernier lot.

## Changements de comportement

- **`run_as` changé sur un stockage déjà géré** : refusé au démarrage, sans `chown -R` automatique. Remède : remettre le `run_as` d'origine, ou changer le propriétaire soi-même puis supprimer `/space/.claude/.cl-owner`.
- **`gh` requis** avant que le projet soit prêt (#304).
- **`sudo` sans mot de passe** pour l'uid du projet, au démarrage et dans la session (#330). Risque accepté : [ADR 0001](../../adr/0001-sudo-conteneur-utilisateur.md).
- **Mise à niveau automatique** des conteneurs créés avant cette version, à l'ouverture (#327).

## Corrections

- Faux refus « stockage non accessible » et arrêts de conteneurs sains au démarrage (#317).
- Contrôle de stockage borné dans le temps (`CL_FOREIGN_TIMEOUT`, 60 s par défaut) (#314).
- Balayage des fichiers `.cl-env.*` du hub (#315).
- Messages des hooks et du journal d'installation harmonisés (#329).
