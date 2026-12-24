# Contrat — ressources et utilisateur des conteneurs, hérités de l'utilisateur (v8.2.4, #438)

> Milestone v8.2.4, LOT-3. Plan : `_work/reports/plan-438.md`. GATE 2 du 2026-12-22 : P1 au redémarrage **avec
> notice**, P2 uid par Mes paramètres ou backend (jamais par projet), P3 migration du propriétaire au démarrage,
> P4 uid de Mes paramètres **partout** (plateforme comprise), P5 **aucun plafond**, P6 classement champ par champ,
> maquette M1 A, **P7 uid de `local-admin` figé au chart** (§3.4, validé avec le plan).
> Complète `user-backends.md` (§5 bis ; « Cohérence des niveaux de réglage » : PC1 **levé** pour les ressources et
> l'utilisateur), `v8-regle-unique.md` (uid 2000 devient le défaut) et ADR 0003 (Q2 révisée par l'ADR 0004, proposé).
> L'admin est un utilisateur comme un autre (ADR 0003) : tout ce qui suit vaut pour lui, dans son espace.

## 0. Écart à l'issue (P2)

L'issue #438 demande qu'« une surcharge par projet reste possible ». C'est tenu pour les **ressources**, pas pour
l'**uid/gid** : les projets d'une identité sur un même backend partagent `<identité>/.claude` (ADR 0003 §3) et son
marqueur de propriétaire `.cl-owner` ; deux uid sur un même stockage se bloqueraient l'un l'autre (refus #313). L'uid
se règle donc dans Mes paramètres, ou par backend (`run_as`, existant), jamais par projet. Un uid par projet
demanderait un `.claude` par projet (connexions claude et gh, historique) : hors de cette version.

## 1. Portée

- Projets d'une identité sur un backend conteneur : k8s, docker, podman ; backends **propres** de l'identité et
  backends **de la plateforme**.
- Hors périmètre :
  - backend `host` (mode poste) : ni ressources ni uid ;
  - compagnon de fichiers : ressources fixes (inchangé) ; son uid suit l'uid effectif du backend (§3.3), comme
    aujourd'hui ;
  - placement k8s (`nodeSelector`, `tolerations`, `affinity`, ressources étendues de la zone « Spécification du pod ») :
    reste propre au projet, avec le `pod:` du backend comme défaut (inchangé, `user-backends.md` §5 bis) ;
  - droits des conteneurs (#436) : règles de `container-security.md` inchangées (aucune notice, §7.3 de ce contrat-là) ;
  - plafonds de ressources par l'administrateur (P5) : aucun ; la décision P26 (« aucun plafond CPU ni mémoire »)
    reste entière.

## 2. Champs hérités

| Groupe | Champs | Forme (inchangée, `user-backends.md` §5 bis) |
|---|---|---|
| `pod` (k8s) | `requests.cpu`, `requests.memory`, `limits.cpu`, `limits.memory`, `limits.ephemeral-storage` | quantités k8s (`ParsePodOptions`) ; `limits ≥ requests` |
| `container` (docker/podman) | `cpus`, `memory`, `pids_limit`, `shm_size`, `gpus` | `ParseContainerOptionsFor` ; `gpus` sans effet sur podman (ligne au journal, jamais d'erreur à l'héritage) |
| `run_as` | `uid`, `gid` | entiers de 1 à 4294967294 (`ParseRunAs`), jamais 0 |

## 3. Niveaux et résolution

### 3.1 Niveaux (du plus faible au plus fort)

| Niveau | Où | Ressources | Utilisateur |
|---|---|---|---|
| **P — plateforme** | constantes du launcher, chart, backend de la plateforme | k8s : aucune valeur (comportement actuel), sauf `pod.resources` d'un backend **de la plateforme** ; docker/podman : `cpus 2`, `memory 4g`, `pids_limit 4096`, `shm_size 256m` (`DefaultContainerRaw`) | `users.runAs` du chart (2000:2000) |
| **U — Mes paramètres** **[NEW]** | `defaults.resources` et `defaults.run_as` du `backends.json` de l'identité (§4.1) | les deux groupes | `run_as` (tous les backends, P4) |
| **B — backend propre** | `backends.json` de l'identité, entrée du backend (existant) | k8s : `pod.resources` | `run_as` |
| **J — projet** | état du projet (§4.2) | les deux groupes | **jamais (P2)** |

- **Valeur effective = J, sinon B, sinon U, sinon P, champ par champ.** Un champ vide ou absent n'est pas posé à ce
  niveau.
- Les valeurs proposées de l'interface (`DefaultPodSimple` : 100m / 256Mi / 2 / 4Gi) restent des **exemples** de
  saisie : elles ne sont jamais appliquées (k8s P = aucune valeur, comme aujourd'hui).
- `pod.resources` d'un backend de la plateforme est un défaut de P, **sous** U : la valeur de l'utilisateur l'emporte.
  `pod.resources` et `run_as` d'un backend propre sont une surcharge (B), **sur** U.

### 3.2 Cohérence

k8s : `requests ≤ limits` sur le résultat. Incohérence venue de niveaux différents (ex. U `requests.cpu 4`,
J `limits.cpu 2`) : refus nommé à l'enregistrement du niveau modifié ; à l'usage (niveau changé depuis), la demande est
ramenée à la limite, avec une ligne au journal du démarrage.

### 3.3 Utilisateur (P2, P4)

- **Un seul utilisateur par backend et par identité** : il se règle au niveau U (tous les backends de l'identité) ou
  B (un backend propre), **jamais par projet** (§0).
- **Partout (P4)** : U s'applique aussi aux backends de la plateforme. Ordre : chart → U → B pour un backend propre ;
  chart → U pour un backend de la plateforme. `users.runAs` du chart devient le **défaut** de toutes les identités, et
  non plus leur uid commun (ADR 0003 Q2 révisée : ADR 0004, proposé). Exception : `local-admin`, §3.4.
- Isolation inchangée : sur un stockage commun, les identités restent séparées par leurs sous-chemins (aucun conteneur
  ne monte le dossier d'une autre identité) ; l'uid n'a jamais été la frontière (sudo, ADR 0001).
- **uid d'exécution = uid appliqué à l'objet**, jamais l'uid désiré : `exec`, terminaux et opérations sur un projet en
  marche utilisent l'uid lu sur l'objet (label `cl.uid`, §4.3). Un changement d'uid n'atteint donc jamais un projet en
  marche (sinon : fichiers écrits sous le nouvel uid dans un arbre de l'ancien).

### 3.4 Identité du hub (`local-admin`) — **P7 : uid figé au chart (décision)**

Le hub de la racine partagée tourne en mode B, `IDENTITY=local-admin`, sous un compte **uid 2000** de l'hôte, et lit
ce même stockage (ADR 0003 §9, `v8-regle-unique.md` §7.2). Si `local-admin` passait à un autre uid, la migration du
§7 donnerait `.claude` et ses projets au nouvel uid : le hub (2000) ne pourrait plus y écrire.

Décision (P7) :
- en mode serveur, l'uid de `local-admin` reste celui du chart. Mes paramètres de `local-admin` montre l'uid en
  lecture seule (« identité du hub de la racine partagée : uid du chart ») ; `configApply` refuse
  `defaults.run_as` pour cette identité (`code: hub`, message nommé) ; un backend propre de `local-admin` garde son
  `run_as` (stockage distinct) ;
- en plus, défense en profondeur : au démarrage, un launcher natif en mode B vérifie que le
  propriétaire de `<racine d'identité>/.claude` est son uid ; sinon il refuse de démarrer avec un message nommé
  (« .claude de <identité> appartient à <uid> : relance le hub sous ce compte, ou remets le propriétaire »).
- Changer l'uid du hub reste une opération manuelle, documentée : arrêter le hub, `chown`, relancer le hub sous le
  nouveau compte, puis changer `users.runAs` du chart. Cette dernière étape change aussi le défaut des identités qui
  n'ont pas posé leur propre uid.

## 4. Stockage

### 4.1 U — `defaults` du `backends.json` de l'identité

```json
{
  "defaults": {
    "backend": "k8s-lab",
    "image": "ghcr.io/acme/socle:24.04",
    "resources": {
      "pod":       { "requests": { "cpu": "500m", "memory": "1Gi" }, "limits": { "cpu": "4", "memory": "8Gi" } },
      "container": { "memory": "8g" }
    },
    "run_as": { "uid": 1000, "gid": 1000 }
  }
}
```

- Liste blanche de `defaults` pour un utilisateur : `backend`, `image`, **`resources`, `run_as`** (`userImageBlockOK`,
  `userImageProblems`). Toute autre clé reste « rubrique réservée à l'administrateur ».
- `resources.pod` : clés `requests` / `limits` et, dedans, les seuls champs du §2 ; `resources.container` : les cinq
  options ; `run_as` : exactement `uid` et `gid`. Toute autre clé → refus nommé. Mêmes validations qu'au §5 bis, refus
  nommés par chemin (`defaults.resources.pod.limits.cpu`).
- **[CHANGED v8.3.0 #445]** Lecture : `backends.json` **absent** = aucun réglage U (pas une erreur) ; **illisible ou JSON/YAML
  invalide** = erreur nommée (« backends.json illisible : … »), le démarrage des projets de l'identité est refusé, jamais un
  repli silencieux sur « aucun réglage ». `userResourcesInfo` rend alors `error` (texte nommé, absent sinon) en plus de ses
  champs. Un fichier dont les backends propres sont refusés (§2 de `user-backends.md`) garde ses `defaults` lisibles.
- Écrit par le chemin existant du document `backends` (`configApply`, `rev`, verrou, `.bak`) : un seul endroit pour
  le niveau U (« Aucun doublon d'écran »).

### 4.2 J — valeurs propres du projet, dans l'état du projet

- Champ `res` de `ProjectMeta` : annotation `cl.meta` (k8s), `.claude-launcher/state.json` (docker/podman, écrit par
  le compagnon quand le projet est arrêté) — même rangement que la couleur et la mise en page.
- Forme : `{"v":1,"pod":{…},"container":{…}}`, **seulement les champs propres au projet** ; `{"v":1}` = le projet hérite
  de tout. `res` est écrit **à la première valeur propre** seulement ; à la création, l'objet porte l'étiquette
  `cl.res=1` (« hérite de tout », étiquette de l'objet, jamais d'écriture dans l'état). `res` absent ET étiquette
  `cl.res` absente = projet **non classé** (créé avant la v8.2.4) : §8.
- Valeur lue validée à chaque usage (le fichier est inscriptible par la session, `sudo` compris) : champ invalide
  ignoré avec une ligne au journal. Aucun champ `run_as` (ignoré s'il est présent).

### 4.3 Valeurs appliquées (sur l'objet)

- k8s : `resources` du conteneur `main` du StatefulSet ; uid dans le script de démarrage (`cl.boot`) et label
  `cl.uid=<uid>-<gid>` **[NEW]** du gabarit et du StatefulSet.
- docker/podman : `HostConfig` lu par `inspect` (`NanoCpus`, `Memory`, `PidsLimit`, `ShmSize`, **`DeviceRequests`**
  pour `gpus` **[NEW : lu]**) ; label `cl.uid=<uid>-<gid>` **[NEW]** posé à la création.
- Objet sans `cl.uid` (créé avant la v8.2.4) : uid réputé = résolution d'avant la v8.2.4 (`run_as` du backend, sinon
  chart).

## 5. Notice « à redémarrer » (P1)

- **Déclenchement** : un projet **en marche** dont les valeurs appliquées (§4.3) diffèrent des valeurs effectives
  (§3) sur un champ du §2. Causes, affichées :
  - `user` : Mes paramètres modifié (ressources ou uid) ;
  - `backend` : `run_as` ou `pod.resources` d'un backend propre modifié ;
  - `project` : valeur propre d'un projet k8s enregistrée en marche (appliquée au prochain démarrage du pod) ;
  - `owner` : l'uid change (§7) — ses fichiers changeront de propriétaire au redémarrage.
- **Calcul** : rien n'est stocké. Au rythme de la découverte, pour les seuls projets en marche, une lecture groupée par
  backend (k8s : les StatefulSets de l'identité, déjà lus par la découverte ; docker/podman : un seul `inspect` des
  conteneurs en marche de l'identité, au plus `maxRunning`), puis la comparaison normalisée du §6.2. Lecture
  impossible → pas de notice (jamais de notice sur un doute).
- **Où** :
  1. **arbre des projets** (fenêtre native et interface web) : pastille « ⟳ à redémarrer » sur la ligne du projet,
     à côté de la pastille de cause (#309) ; infobulle : changements `champ ancien → nouveau` et causes ;
  2. **page du projet › Exécution** : bandeau en tête de « Ressources du conteneur » : changements, causes, « s'appliquent
     au prochain démarrage : Arrêter puis Ouvrir le projet » ; cause `owner` : « tant qu'il tourne, les autres projets
     de <backend> ne peuvent pas démarrer avec <nouvel uid> » ;
  3. **après l'enregistrement** de Mes paramètres ou d'un backend propre : le bandeau de résultat liste les projets en
     marche concernés (règle `config_ui` H6 : action proposée, jamais lancée d'office).
  - Coque tmux : hors périmètre.
- **Disparition** (automatique, aucun acquittement) : le projet est arrêté (ses valeurs s'appliqueront à son
  démarrage), ou il a redémarré avec les nouvelles valeurs, ou le réglage est revenu à la valeur appliquée.
- Aucun arrêt ni redémarrage automatique.

## 6. Prise en compte (P1 : au prochain démarrage)

### 6.1 Création

Le projet est créé avec la valeur effective (§3) et l'étiquette `cl.res=1` (il hérite de tout ; `res` n'est écrit qu'à
la première valeur propre, §3). Aucune saisie de ressources à
la création (inchangé).

### 6.2 Démarrage d'un projet arrêté

Avant le démarrage, dans `ensureUser`, après `refreshUserBootstrap` et avec `applyUserSecurity` (#436) :

1. lire `res` (k8s : annotation ; docker/podman : `state.json` par le compagnon). Lecture impossible (compagnon
   indisponible) → **rien n'est changé** (valeurs actuelles de l'objet gardées), ligne au journal ; le démarrage
   continue ;
2. calculer la valeur effective (§3) et la comparer aux valeurs appliquées (§4.3), après normalisation (octets,
   décimales, quantités ; `8g` docker = `8Gi`) ;
3. écart de ressources :
   - k8s : patch `resources` du conteneur `main` (champs posés explicitement, `null` pour retirer) **avant** la mise à
     1 réplique, avec la même précondition `resourceVersion` que #436 ;
   - docker/podman : `cpus`, `memory`, `pids_limit` seuls → `update` du conteneur arrêté (refusé par le moteur →
     recréation) ; `shm_size` ou `gpus` → recréation (déroulé P27, sans question, aucune session) ;
4. écart d'uid (objet `cl.uid` ≠ uid effectif) : §7 ;
5. docker/podman : une seule recréation si plusieurs causes (script, droits #436, ressources, uid) ;
   `recreateUserCtr` prend désormais les **valeurs effectives** (et non plus les valeurs lues sur l'ancien
   conteneur, qui perdaient `gpus`).

### 6.3 Projet en marche

Ses valeurs ne changent pas ; la notice du §5 le signale ; les nouvelles valeurs s'appliquent à son prochain démarrage.

### 6.4 Modification de J (page du projet)

Comportement actuel inchangé pour la valeur saisie (k8s : patch au prochain démarrage du pod ; docker/podman :
`cpus`/`memory`/`pids_limit` à chaud, `shm_size`/`gpus` par recréation confirmée). En plus : `res` est réécrit
(champ saisi = valeur propre, champ vidé = retiré, il hérite).

## 7. Changement d'uid et fichiers existants (P3)

- **Qui** : le script de démarrage du projet (bootstrap root), sans nouvel objet ni nouveau droit RBAC, identique
  k8s et docker/podman.
- **Signal** : le launcher passe `CL_PREV_OWNER=<uid>:<gid>` (uid appliqué jusque-là, §4.3) quand il applique un
  nouvel uid à l'objet (k8s : patch du gabarit avec le script, `cl.uid` et la variable ; docker/podman : recréation).
  Valeur produite par le launcher seulement, validée par le script (`^[1-9][0-9]*:[1-9][0-9]*$`, ≠ nouvel uid), jamais
  issue d'une saisie.
- **Déroulé** (phase « propriétaire » du groupe Commun, avec avancement) :
  1. marqueur `.cl-owner` = `CL_PREV_OWNER` → `chown -R -h --from=<ancien> <nouveau>` sur `/space/.claude` puis
     marqueur = nouvel uid (premier projet démarré du backend) ;
  2. marqueur = nouvel uid et dossier du projet non encore migré (marqueur de projet
     `.claude-launcher/owner` ≠ nouvel uid) → `chown -R -h --from=<ancien> <nouveau>` sur le dossier du projet, puis
     marqueur de projet = nouvel uid ;
  3. les fichiers d'un **autre** propriétaire (root, autre uid) ne sont jamais touchés (`--from`, I1 conservé) ; le
     refus « stockage géré pour un autre utilisateur » (#313) reste entier hors de ce signal.
- **Durée** : budget `CL_CHOWN_TIMEOUT` (900 s, 15 min), au lieu des 60 s du premier `chown`. Dépassement → arrêt,
  marqueur non posé, refus nommé « changement de propriétaire interrompu après 15 min : <n> fichiers traités ; rouvre
  le projet pour continuer » ; le démarrage suivant reprend (`--from` est idempotent). Le launcher prolonge son attente
  tant que la phase « propriétaire » avance.
- **Coût** : proportionnel au nombre de fichiers (opérations de métadonnées). Ordre de grandeur : quelques milliers à
  quelques dizaines de milliers de fichiers par seconde en local, quelques centaines à quelques milliers sur un
  stockage réseau (MooseFS, NFS) : un projet de 300 000 fichiers prend de 2 à 10 minutes sur stockage réseau.
- **Stockage qui refuse le `chown` à root** (NFS `root_squash`) : la migration échoue dès le premier fichier ; refus
  nommé « le stockage refuse le changement de propriétaire : remets l'ancien utilisateur ou change le propriétaire sur
  le serveur de fichiers », marqueur inchangé.
- **Concurrence** : avant d'appliquer un nouvel uid à un projet, le launcher vérifie qu'aucun autre projet de la même
  identité sur le même backend ne tourne avec un autre uid (`cl.uid` des objets en marche). Sinon refus nommé, sans
  rien modifier : « <projets> tourne(nt) encore avec l'utilisateur 2000:2000 sur le backend <b> ; les projets d'un
  même backend partagent .claude. Arrête-les, puis rouvre <projet>. » Ces projets portent la notice (§5, cause `owner`).
- **Projet arrêté non encore migré** : le compagnon lit l'uid sur le dossier du projet (`v8-regle-unique.md` §5.1) ;
  une différence avec l'uid du backend donne déjà un refus (code 13). Son message devient « fichiers de ce projet encore
  à l'utilisateur <ancien> : ouvre le projet une fois pour terminer le changement d'utilisateur ».
- **Compagnon** : sa définition porte l'uid ; il est recréé à la prochaine relance (règle existante, `user-backends.md`
  §4 bis « Cas de recréation »).
- **Job `migrate-chown` du chart** (`helm-values.md` v8.0.0) : réservé à la migration v7 → v8, jamais rejoué sur une
  identité dont l'uid a changé (il remettrait 2000:2000).
- **k8s : PSA et `fsGroup`** : sans effet. Les pods de projet démarrent en root (PSA `baseline`, déjà requise) et ne
  posent jamais `fsGroup` : le kubelet ne change aucun propriétaire ; aucun profil PSA ne borne `runAsUser` hors
  `restricted`, déjà incompatible.
- Audit `project.owner` (§10).

## 8. Migration des réglages existants (P6)

- Projet non classé (`res` absent) : les valeurs propres sont **déduites champ par champ** — valeur appliquée sur
  l'objet ≠ valeur qu'il aurait reçue à sa création selon la règle d'avant la v8.2.4 (B, sinon P ; U ignoré) → valeur
  propre du projet ; égale → héritée.
- La déduction ne dépend pas de U : un réglage U posé avant le premier démarrage d'un projet après la mise à jour
  s'applique quand même aux champs hérités.
- Elle est calculée à la lecture (page du projet, notice) et **écrite** (`res`) au premier démarrage ou au premier
  enregistrement des options du projet.
- uid : aucune migration (niveau projet inexistant). Les `run_as` et `pod.resources` existants des backends propres
  restent des surcharges B.
- **Sans action de l'utilisateur, aucun objet n'est modifié** par la mise à jour au titre de #438 : toutes les valeurs
  effectives égalent les valeurs appliquées (la remise à niveau du script `cl.boot` 7 → 8, commune au milestone, reste
  la seule).

## 9. Méthodes et champs

| Méthode / champ | Forme |
|---|---|
| `userResourcesInfo` **[NEW]** (lecture, classe utilisateur) | `{defaults: {resources, run_as}, platform: {pod: {requests, limits}, container: {…}, run_as: {uid, gid}}, runAsLocked?: "hub", backends: [{name, kind: "k8s"\|"container", platform: bool, effective: {values, from: {<champ>: "platform"\|"user"\|"backend"}}, runAs: {uid, gid, from}, override: {resources?, run_as?}, projects: n, running: [{project, uid, restart: bool}], overriding: [{project, fields: [...]}]}]}` |
| `configApply` (`kind: backends`) **[CHANGED]** | accepte `defaults.resources` et `defaults.run_as` (§4.1) ; `local-admin` en mode serveur : `defaults.run_as` refusé (`code: hub`, §3.4) ; réponse : `restart: [{project, backend}]` (projets en marche concernés, §5) |
| `projectSettings.options` **[CHANGED]** | `defaults` gardé (valeurs proposées de saisie, jamais appliquées) ; ajout de `inherited: {<clé de values>: {value, from}}` (clés `cpuRequest`, `cpus`… ; `from`: `platform`\|`user`\|`backend`) (valeur qu'aurait le champ vide) et `override: [<champ>]` ; `runAs: {uid, gid, from: "platform"\|"user"\|"backend"}` en lecture seule ; `runAsDefault` retiré |
| `projectSettings.restart` **[NEW]** | notice du §5 : `{causes: ["user"\|"backend"\|"project"\|"owner"], changes: [{field, from, to}], blocks?: [<projets du backend>]}` ; absent si rien à redémarrer |
| snapshot, ligne de projet **[NEW]** | `restart: {causes, changes}` (même forme, sans `blocks`), seulement pour un projet en marche concerné |
| `projectApply.options` **[CHANGED]** | `values.<champ>: ""` = retirer la valeur propre (il hérite) ; `runAs` → refus nommé `{field:"pod.run_as", code:"forbidden", msg:"l'utilisateur se règle dans Mes paramètres › Défauts ou dans la fiche du backend"}` |

- Interface : maquette M1 A retenue (`docs/mockup/v8.2.4/ui/user_resources__heritage_ressources_uid.html` une fois
  commitée) — boîte « Ressources et utilisateur des conteneurs » de Mes paramètres › Défauts.

## 10. Audit

| Évènement | Contenu |
|---|---|
| `user.resources` | identité ; avant → après de `defaults.resources` / `defaults.run_as` (écrit par `configApply`) |
| `project.resources` | projet, backend, valeurs propres avant → après (page du projet, ou classement du §8 : `action: classify`) |
| `project.owner` | projet, backend, `from` → `to`, fichiers traités, durée, `ok` / `partial` / `refused` |
| `container.resources` | création, patch, `update` ou recréation au titre des ressources : valeurs posées |

## 11. Règles vérifiables

- **RS1** Sans réglage U, objets existants : aucune différence de manifeste, d'argv ni d'objet au titre de #438
  (instantanés LOT-2 = instantanés LOT-3, au label `cl.uid` près à la création).
- **RS2** Résolution J > B > U > P champ par champ ; `pod.resources` d'un backend de la plateforme sous U.
- **RS3** Jamais d'uid 0 ; aucun uid par projet ; U appliqué aux backends de la plateforme (sauf `local-admin`, §3.4).
- **RS4** `exec` et terminaux sous l'uid appliqué à l'objet, jamais l'uid désiré.
- **RS5** Le `chown` de migration ne touche que les fichiers de l'ancien uid (`--from`) ; jamais sans `CL_PREV_OWNER`
  produit par le launcher ; jamais pendant qu'un autre projet du même backend tourne sous un autre uid.
- **RS6** Notice : seulement pour un projet en marche dont les valeurs appliquées diffèrent ; jamais sur un doute ;
  disparaît d'elle-même ; aucun arrêt automatique.
- **RS7** Projet en marche jamais modifié au titre de U ou B.
- **RS8** Valeurs lues de `res` et de `defaults` revalidées à l'usage (liste blanche, formes) ; aucune valeur recopiée
  telle quelle dans un manifeste ou un argv.

## 12. Hors périmètre

- uid propre à un projet (§0).
- Plafonds de ressources par l'administrateur (P5) ; bornes d'uid.
- Saisie des ressources dans le dialogue de création d'un projet ; notice dans la coque tmux.
