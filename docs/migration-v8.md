# Passage à la v8

> Version : **8.0.0** (milestone en cours, non publié). Changements complets : [`CHANGELOG.md`](../CHANGELOG.md) (section 8.0.0).
> Contrats : [`contracts/v8-regle-unique.md`](../contracts/v8-regle-unique.md), [`contracts/helm-values.md`](../contracts/helm-values.md) §v8.0.0.

## Résumé

La v8 n'a qu'une seule pile de gestion de projet pour tous les utilisateurs. L'admin devient une identité
comme les autres, avec des capacités supplémentaires. Les chemins, les noms d'objets et l'uid changent : la
migration ne se fait pas « à chaud ».

## Avant la mise à jour

1. **Relevé à blanc** : lancer `migrate --check` (lecture seule, codes de sortie `0` = rien à faire, `1` = actions
   à mener, `2` = bloquant ; sortie `--json` possible). Il ne lit ni `config.conf`, ni les réglages, ni `env.yaml`.
   Traiter chaque action signalée avant la bascule.
2. **Sauvegarde** : snapshot du stockage partagé (MooseFS) et de la configuration du launcher.
3. **Pools docker/podman** : vérifier que chaque pool a un volume partagé (exigence v7.2.0).
4. **Kubernetes** : un CNI qui applique les `NetworkPolicy` (prérequis de `networkPolicy.projects`, voir ci-dessous).

## Ce qui change

| Sujet | v7.x | v8.0.0 |
|-------|------|--------|
| Identités | espace admin `_admin` à part | `local-admin`, `github-<id>`, `local-<utilisateur>` ; admin = identité + capacités |
| Arborescence | variable selon l'espace | `<stockage>/<identité>/PROJETS/<cat>/<proj>` et `<identité>/.claude` |
| Objets Kubernetes | ancien format | `cl-<h8(identité)>-<cat>-<proj>` ; **l'ancien format n'est plus lu** |
| uid | variable | **2000** pour toutes les identités en mode serveur (Job `chown`, idempotent) |
| `/files/_admin/…` | page admin | `404` (sans redirection) ; segment = login GitHub ou `local-admin` |
| `users.enabled` / `CL_USERS_ENABLED` | activable | **supprimé** : valeur posée → échec du rendu Helm |
| Stockage Kubernetes | `volumes:` / `CL_K8S_VOLUMES` | `platformBackend` (`pvc:`) ; `path:` (bind) réservé à la capacité `host-path` |
| `trust.json` | commun | **scellé par projet** ; les approbations de l'ancien espace admin sont perdues |

## Mise à jour

1. Migrer les projets de l'ancien espace admin vers `local-admin` (déplacement sous `local-admin/PROJETS/…`, décidé par `migrate --check`).
2. Arrêter le launcher, lancer le Job `chown` (uid 2000, retour arrière prévu), puis mettre à jour le chart.
3. Vérifier : chaque identité voit ses projets, le compagnon de fichiers est `running`, `/files/` répond.

Retour arrière : le Job `chown` est idempotent et réversible ; ne pas relancer la v8 sans avoir relu `migrate --check`.

## NetworkPolicy des projets

- `networkPolicy.projects.enabled` commande les politiques `<release>-projects` et `<release>-projects-files`,
  indépendamment de `networkPolicy.enabled`.
- Elles refusent toute entrée vers les pods de projet et les compagnons.
- **Non implémenté en v8.0.0** : `networkPolicy.projects.allowSameIdentity` (politique par identité). La clé est retirée
  du chart et du schéma.

## Changements de comportement à connaître

- **Page Backends** (option B, décision B1) : la page Backends admin n'édite plus que les backends de l'identité
  (`users/<id>/backends.yaml`). L'éditeur des backends plateforme n'existe plus dans l'interface : **régression assumée**.
- **Liens** : les adresses `/files/_admin/…` et leurs variantes (`/files/<catégorie>-<projet>/…`) répondent `404` ;
  utiliser la forme `/files/<identité>/<catégorie>/<projet>/…`.
- **Approbations** : à refaire pour les projets de l'ancien espace admin.

## Points ouverts

- **Réserve connue** : `migrate --check` n'a été répété que sur une copie structurelle de PROD (accepté en l'état par
  l'utilisateur). Pas encore de répétition sur la copie réelle (snapshot, `users/`, `backends.yaml`).
- Constats d'audit LOT-1 (TOCTOU mineurs, non bloquants) : `security-lot1.md`.
