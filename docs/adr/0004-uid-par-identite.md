# ADR 0004 — uid des conteneurs choisi par identité (révise ADR 0003, décision 6 / Q2)

**Statut** : proposé, décisions validées (GATE 2 v8.2.4 du 2026-12-22, #438 : P4 « partout », P7 « uid de `local-admin` figé ») ; accepté au commit des contrats de LOT-3
**Périmètre** : v8.2.4 LOT-3 (#438) ; contrat `contracts/user-resources.md` §3.3, §3.4, §7.
**Révise** : ADR 0003, décision 6 (« uid 2000 pour toutes les identités en mode serveur », Q2). Le reste de l'ADR 0003
est inchangé.

## Contexte

L'ADR 0003 a fixé un uid uniforme, 2000:2000, pour toutes les identités en mode serveur, avec `chown -R` à la
migration. L'uid restait modifiable par backend (`run_as`), mais seulement sur les backends propres d'une identité ;
sur les backends de la plateforme, toutes les identités tournaient en 2000.

L'issue #438 demande de régler l'uid/gid dans les paramètres de l'utilisateur, avec héritage par les projets existants.
L'utilisateur a choisi (P4) que ce réglage s'applique **partout**, backends de la plateforme compris.

## Décision

1. `users.runAs` du chart devient le **défaut** de toutes les identités, et non plus leur uid commun.
2. Chaque identité règle son uid/gid dans Mes paramètres (`defaults.run_as`), puis éventuellement par backend propre
   (`run_as`). Ordre : chart → Mes paramètres → backend propre. Jamais par projet : les projets d'un backend partagent
   `.claude`. Jamais 0.
3. Un changement d'uid est appliqué au prochain démarrage de chaque projet. Le script de démarrage migre alors le
   propriétaire, `chown -R --from=<ancien>`, seulement pour les fichiers de l'ancien uid. Un projet en marche n'est
   jamais modifié ; il porte une notice « à redémarrer ».
4. Identité du hub de la racine partagée (`local-admin`, ADR 0003 décision 9) : son uid reste celui du chart en mode
   serveur (P7), puisque le hub lit ce stockage sous un compte fixe de l'hôte ; le changer est une procédure manuelle
   documentée. En plus, un launcher natif en mode B refuse de démarrer si `.claude` de son identité n'appartient pas à
   son uid.

## Options écartées

| Option | Pourquoi écartée |
|---|---|
| uid de Mes paramètres limité aux backends propres (uid de la plateforme imposé) | recommandée par le planner, refusée par l'utilisateur (P4) |
| uid par projet | `.claude` et son marqueur sont communs aux projets d'un backend (P2) |
| Migration par un Job ponctuel (k8s) ou un conteneur `--rm` | exige le droit `jobs create` (chart, kubeconfig des utilisateurs) ; écartée en P3 au profit du script de démarrage |

## Conséquences

- **Positives** : une identité peut aligner son uid sur celui d'un autre système (stockage partagé, NFS, hôte) sans
  passer par l'administrateur ; aucun nouvel objet ni droit RBAC.
- **Négatives et risques** :
  - sur un stockage commun visible depuis l'hôte (MooseFS de la PROD), un compte de l'hôte ayant l'uid choisi lit et
    écrit les fichiers de cette identité. L'isolation entre identités reste assurée par les sous-chemins montés, et
    l'hôte relève de l'administrateur ;
  - le `migrate-chown` de la migration v7 → v8 ne doit plus être rejoué sur une identité dont l'uid a changé ;
  - un stockage qui refuse le `chown` à root (NFS `root_squash`) rend le changement d'uid impossible (refus nommé) ;
  - la migration coûte un parcours des fichiers (plusieurs minutes pour des centaines de milliers de fichiers sur un
    stockage réseau), au démarrage de chaque projet.
- Chart : aucune valeur ajoutée ni modifiée ; `users.runAs` garde sa forme. PSA et `fsGroup` : sans effet (pods de
  projet démarrés en root sous PSA `baseline`, `fsGroup` jamais posé).
