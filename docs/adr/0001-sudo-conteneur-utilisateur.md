# ADR 0001 — `sudo` sans mot de passe dans le conteneur d'un projet d'utilisateur

**Statut** : accepté (2026-12-02, GATE 2 v7.1.1, P5')
**Périmètre** : v7.1.1, LOT-2 (#NEW-D, #330) ; contrat `contracts/user-backends.md` §8 « Risque accepté : sudo ».

## Contexte

Jusqu'à la v7.1.0, le conteneur d'un projet d'utilisateur tournait sous un uid non privilégié (`2000:2000` par défaut),
sans `sudo`, avec `no-new-privileges`. Le bootstrap (root) installait les paquets système ; le `setup` de l'utilisateur
ne pouvait donc pas installer de paquet ni modifier le système sans passer par le launcher.

Ce modèle a deux effets en pratique :

- le `setup` d'un projet ne peut pas faire `apt-get install` ou `apk add` lui-même ; les paquets ont dû passer par
  `packages`, avec une liste fermée et un second chemin de traitement ;
- le conteneur de l'administrateur (v7.0.0) fonctionne déjà en pod root avec `sudo` NOPASSWD (`bootstrap.sh:71`, pas de
  `no_new_privs`) : deux modèles de sécurité coexistent sans justification propre à l'utilisateur.

## Décision

`sudo` sans mot de passe est donné à l'uid du traitement d'un conteneur d'utilisateur, **pendant le démarrage (`setup`)
et dans toute la session** (terminal, `on_start`, claude). Concrètement :

- `no-new-privileges` est retiré du conteneur (docker/podman : `--security-opt` supprimé ; k8s :
  `allowPrivilegeEscalation: true`, admis par le profil PodSecurity `baseline`) ;
- `setpriv` est appelé sans `--no-new-privs` partout (pid 1 final, `setup`, exécutions de session, `on_start`), toujours
  avec `--reuid/--regid --clear-groups --inh-caps=-all` ;
- `sudo` est un outil requis du démarrage (`tools-missing: sudo` sinon) ;
- le fichier `/etc/sudoers.d/cl-user` est posé par le démarrage root, sur le **nom réel** de l'entrée `passwd` de l'uid
  (celle de l'image, sinon une entrée `cl` est créée) ;
- les cinq capacités, le seccomp `RuntimeDefault`, `automountServiceAccountToken: false` et l'absence de montage de
  l'hôte sont inchangés.

L'uid reste l'identité par défaut de la session : root s'obtient par `sudo`, à la demande, jamais par défaut.

## Risque accepté

Texte du risque, recopié du contrat `contracts/user-backends.md` §8 (accepté explicitement par l'utilisateur le 2026-12-02) :

> Dans le conteneur d'un projet d'utilisateur, l'uid du traitement dispose de `sudo` sans mot de passe, pendant le
> démarrage (`setup`) et dans toute la session (terminal, `on_start`, claude). claude et la session tournent sous l'uid,
> mais toute commande peut passer root par `sudo`, avec les capacités du conteneur (`CHOWN`, `DAC_OVERRIDE`, `FOWNER`,
> `SETUID`, `SETGID`). Root peut alors :
> - lire, modifier et changer le propriétaire de tout ce qui est monté : sous docker/podman, le volume entier du backend
>   (tous ses projets et `.claude`) ; sous k8s, le projet et `.claude` ;
> - si le backend monte le stockage de l'admin (point C de #316), en faire autant des projets et du `.claude`
>   (identifiants) de l'admin ;
> - contourner la garde du stockage (`.cl-owner`, I1, #313) ;
> - falsifier les marqueurs et les journaux de son conteneur ;
> - utiliser les binaires setuid ;
> - laisser des processus root actifs ;
> - en cas de faille du noyau, viser l'hôte en uid 0.
> Un `env.yaml` cloné que l'utilisateur approuve (`setup`, `on_start`) a les mêmes droits. Restent protégés :
> - le cloisonnement du conteneur (espaces de noms, cgroups, seccomp `RuntimeDefault`) ;
> - aucune capacité au-delà des cinq ;
> - aucun jeton ServiceAccount ;
> - aucun montage de l'hôte ni des volumes des autres utilisateurs (hors stockage partagé) ;
> - les jetons du hub, hors du conteneur ;
> - le sceau d'approbation (clé du hub) ;
> - le réseau, inchangé.
>
> — **accepté explicitement par l'utilisateur le 2026-12-02** (P5' du GATE 2, rév. 3 : « sudo pendant le bootstrap
> accepté, claude tourne en tant que user mais aura la possibilité de lancer des commandes en sudo au besoin »).

## Conséquences

- **Gardes du stockage** : elles ne protègent plus contre l'utilisateur lui-même (il peut faire `sudo chown`). Elles restent
  utiles au **démarrage**, avant toute commande de l'utilisateur : refus d'un `run_as` changé ou d'un stockage d'une autre
  identité, au lieu d'une reprise silencieuse par le root du launcher. Le launcher ne change jamais la propriété des
  données d'un autre.
- **Approbation** : un `env.yaml` cloné et approuvé peut appeler `sudo` dans `setup` ou `on_start`. L'approbation
  (contrat §6 bis) devient la seule barrière, comme pour l'administrateur.
- **Re-jeu** : le `setup` (et ses `sudo`) est rejoué à chaque conteneur neuf, donc à chaque pod k8s. Il doit être
  idempotent.
- **Audit** : l'audit `security` du LOT-1 (91/100) reste valable pour le démarrage, mais il est caduc pour la session, comme
  le point C de #316. Un audit `security` est obligatoire au LOT-2 (`sudo`) et au LOT-4 (paquets, `setup`).
- **Image** : si `sudo` exige la capacité `AUDIT_WRITE` dans une image (« unable to send audit message » bloquant), c'est à
  constater en QUALIF. Ajouter cette capacité serait une décision nouvelle, non prise ici.
- **Mise à niveau** : les conteneurs créés avant cette version reçoivent le nouveau démarrage à l'ouverture suivante
  (patch k8s, recréation docker/podman, avec confirmation si une session est ouverte).

## Alternatives écartées

- **Ne donner que `packages`** (recommandé à l'origine) : pas de `sudo`, liste fermée de paquets, un second chemin de
  traitement à maintenir. Écartée : le besoin utilisateur (installer et configurer librement dans `setup`) n'est pas couvert.
- **Repousser `sudo` au LOT-4** (rév. 3 précédente) : écartée pour ne pas livrer le paquet et le `setup` sans le modèle
  d'élévation qui les accompagne ; `sudo` est désormais au LOT-2.

> Les alternatives « A » et « C » citées au plan de la rév. 3 n'ont pas de libellé retrouvable dans
> `.claude/workflow/plan-v7.1.1-rev3.md` : les deux options ci-dessus sont celles que le plan documente.

## Références

- Contrat : `contracts/user-backends.md` §5 bis (étape 4, #330), §8 « Risque accepté : sudo ».
- Plan : `.claude/workflow/plan-v7.1.1-rev3.md` (P5', tâche 3 bis, tâche 3 ter).
- Issues : #330 (modèle sudo), #304 (gh requis), #327 (mise à niveau), #329 (textes).
