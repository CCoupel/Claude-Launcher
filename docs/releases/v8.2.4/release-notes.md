# Release v8.2.4 - Droits des conteneurs, uid et ressources par identité, et jetons par projet

**Date** : à fixer à la publication en production

La 8.2.4 réunit deux versions : la 8.2.3, un hotfix jamais publié (son tag est supprimé), et les nouveautés de la 8.2.4.
Les points de la 8.2.3 sont repris ici.

## Nouveautés

### Ressources et uid hérités de Mes paramètres (#438)
La boîte « Ressources et utilisateur des conteneurs » (Mes paramètres › Défauts) règle CPU, mémoire, PIDs, `/dev/shm`, GPU
et uid:gid pour tous vos backends. Un projet hérite champ par champ : un champ vide suit l'héritage. L'uid ne se règle jamais
par projet, car les projets d'un backend partagent le dossier `.claude`.

Un projet en marche affiche « ⟳ à redémarrer » tant qu'il garde d'anciennes valeurs. Pour les appliquer : **Arrêter** puis
**Ouvrir le projet**.

### Droits des conteneurs (#436)
L'administrateur ajoute des capacités au conteneur d'un projet, par défaut pour tous les comptes ou par compte (page Comptes,
« Droits des conteneurs »). Le préréglage « Construction d'images (buildah) » permet `sudo buildah` dans la session. Les droits
s'appliquent au prochain démarrage du conteneur. `privileged` n'est jamais posé.

### Étapes `setup` et `on_start` à blocs (#437)
Chaque étape s'exécute dans son propre shell (`bash -e`, repli `sh -e`), dans le dossier du projet. Les variables ne passent
plus d'une étape à la suivante. Une étape peut être un objet `{name, run}`. Les projets dont les étapes sont toutes des
chaînes ne rejouent pas leur `setup`.

### Compteur par catégorie (#435)
Chaque catégorie de la carte des projets affiche `(ouverts/total)` en grisé, par exemple « Perso (2/5) ».

### Projet sans jeton claude (#429)
Case « Ne pas transmettre de jeton claude » par projet (boîte « Connexion claude », onglet Exécution). Le projet ne reçoit
alors aucun jeton, et claude propose `/login`, nécessaire pour l'extension Chrome. Après avoir coché la case, relancez
`claude` puis `/login` dans le projet. Les identifiants `/login` restent partagés par l'identité.

### Jeton GitHub propre à un projet (#430)
Un jeton GitHub enregistré pour un projet est prioritaire sur celui de l'identité, pour ce projet seulement. La boîte
« Jeton GitHub » décrit les droits requis.

## Corrections

- **Pastilles des teammates à trois états (#433)** : ○ déclaré, ● spawné, ● vert actif. Le launcher impose `teammateMode`
  à `tmux` dans les réglages claude de chaque identité. L'effet se voit à la prochaine création de team ; les teammates
  in-process ne passent jamais au vert.
- **Ligne « Données de … » fixe (#432)** : elle reste au-dessus des barres, et les cartes ne se décalent plus.

## À savoir (exploitation)

- **Changement d'uid** : après un changement d'uid, le launcher migre le propriétaire des fichiers **au démarrage de chaque
  projet** (`chown -R --from`, seulement les fichiers de l'ancien uid). Les fichiers d'un autre propriétaire ne sont pas touchés.
  La durée dépend du nombre de fichiers : quelques secondes, ou plusieurs minutes pour des centaines de milliers de fichiers
  sur un stockage réseau. Au-delà de 15 minutes, le démarrage s'interrompt et reprend au suivant. Un stockage qui refuse le
  `chown` (NFS `root_squash`) produit un refus nommé.
- **uid par identité (ADR 0004)** : `users.runAs` du chart devient le défaut de toutes les identités (2000:2000). L'uid de
  `local-admin`, le hub de la racine partagée, reste celui du chart ; le changer est une procédure manuelle. Ne pas rejouer le
  `migrate-chown` de la migration v7 → v8 sur une identité dont l'uid a changé.
- **Droits des conteneurs et PSA (Kubernetes)** : le préréglage buildah ajoute `SYS_ADMIN`. Il exige donc un namespace en Pod
  Security Admission `privileged` ; en `baseline`, le démarrage est refusé avec un message qui nomme `SYS_ADMIN`.
- **Plafonds (Kubernetes)** : le launcher ne pose aucun plafond CPU ou mémoire. Recommandé : un `ResourceQuota` et un
  `LimitRange` sur le namespace des backends d'utilisateur, qui sont les seuls plafonds. Évitez les uid `0` et système (`< 1000`),
  et `2000` si l'identité partage le stockage du hub.

## Comment mettre à jour

- **Poste** : installez la nouvelle version depuis la page des releases.
- **Cluster (Helm)** : mettez à jour l'image de la release, et appliquez les recommandations de la section « À savoir ».
  Un changement d'uid se fait ensuite sans autre action : la migration se joue au démarrage des projets.

## Liens

- [Journal des changements](../../../CHANGELOG.md)
- [Release GitHub v8.2.4](https://github.com/CCoupel/Claude-Launcher/releases/tag/v8.2.4)
