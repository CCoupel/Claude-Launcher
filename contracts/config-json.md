# Configuration en JSON, repli YAML **[NEW v8.2.0, #408]**

> Plan `_work/reports/planner-plan-v8.2.0-r5.md`. Décisions du GATE 2 (2026-12-15) : P5 tous les fichiers ; P6
> conversion à la première **lecture**, le YAML étant **déplacé** en `<nom>.yaml.back_<AAAAMMJJ>` ; P7 le JSON fait
> foi, sans avertissement ; P8 éditeur en JSON ; P9 règle générique et globale, sans condition sur la version du
> template (l'utilisateur adapte le template).
> Ce contrat fait référence pour le format des fichiers. Les contrats qui citent `backends.yaml` ou `env.yaml`
> (`user-backends.md`, `launcher-env.md`, `backends-remote.md`, `desktop-dispatch.md`) désignent désormais le fichier
> logique, lu selon §2.

## 1. Fichiers concernés

| Fichier logique | JSON (écrit) | YAML (lu en repli) | Écrit par | Lu par |
|---|---|---|---|---|
| Backends de la plateforme | `<config>/backends.json` | `<config>/backends.yaml` | launcher (éditeur, `configApply`, réglages) | launcher, `migrate` |
| Backends d'une identité | `users/<id>/backends.json` | `users/<id>/backends.yaml` | launcher (`userBackendAdd`/`Remove`, éditeur, pause) | launcher (dont `companionIdentities`), `migrate` |
| Environnement du launcher | `<config>/env.json` | `<config>/env.yaml` | launcher (éditeur, réglages) | launcher (`desktop_web`, `hubs`, `browser_paths`…) |
| Environnement commun d'un utilisateur (#328) | `users/<id>/env.json` | `users/<id>/env.yaml` | launcher (`SaveUserEnv`) | launcher |
| Environnement d'un projet | `<projet>/.claude-launcher/env.json` | `<projet>/.claude-launcher/env.yaml` (et l'ancien `env.yaml` à la racine du projet, #338) | launcher (F2, réglages du projet, création `img`), **agent `infra` du template** (« Outil manquant »), l'utilisateur à la main ; **versionné dans le dépôt du projet** | launcher seulement (le conteneur reçoit `CL_SETUP`, il ne lit jamais ce fichier) |
| Modèle d'environnement d'un projet | `<projet>/.claude-launcher/env-template.json` | `<projet>/.claude-launcher/env-template.yaml` | **template seulement** (`/init-project`, réécrit à chaque synchronisation) ; le launcher ne l'écrit jamais, sauf par la conversion du §3 | launcher (lecture seule) |

**Hors périmètre** (formats externes ou non YAML) : `kubeconfig`, valeurs Helm, `docker-compose`, workflows GitHub,
`config.conf` (`CLE=valeur`), fichiers propres aux projets. Les fichiers déjà en JSON (`config.json`, `traces.json`,
`registry.json`, `trust.json`, `projects.json`) sont inchangés.

**Identifiants de l'API inchangés** : les types de configuration de `configModel` / `configSave` / `configApply`
(`kind` : `backends.yaml`, `env.yaml`, `project-env`, `config.conf`) restent les mêmes chaînes : ce sont des
identifiants logiques, sans rupture pour `auth.go` (R1/R2) ni `reveal.go`. Seuls `path` et `label` désignent le
fichier réel (`.json`, ou `.yaml` tant qu'il n'est pas converti).

## 2. Lecture

1. `<nom>.json` existe → il est lu. **Il fait foi** : un `<nom>.yaml` présent à côté est **ignoré**, sans alerte ni
   message à l'utilisateur (P7) ; détail au §5 « YAML qui réapparaît ». Un évènement d'audit discret `config.yaml.ignored` (fichier, sans contenu) peut être
   écrit une fois par démarrage et par fichier ; il n'est jamais montré.
2. Sinon, `<nom>.yaml` existe → **conversion** (§3), puis lecture du JSON. Si la conversion est impossible (§3.4), le
   YAML est lu **en mémoire** (repli) : le comportement est celui d'aujourd'hui.
3. Ni l'un ni l'autre → « absent », comme aujourd'hui.

La **validation est identique** quel que soit le format : liste blanche des clés, échec fermé, bornage des hôtes,
`run_as`, pools, profils de paquets, plafonds de taille (64 Kio pour l'environnement commun, etc.). Un champ inconnu
est refusé en JSON comme en YAML. Le décodage JSON des valeurs libres (`pod`, `env`) garde les entiers
(`UseNumber`) : aucune conversion en flottant.

## 3. Conversion à la première lecture (P6)

### 3.1 Déroulé

Quand le JSON est absent et le YAML présent, sous le **verrou de conversion** du fichier (§3.2) :

1. relire l'état (un autre processus a pu convertir entre-temps : JSON présent → le lire, fin) ;
2. analyser le YAML avec l'analyseur et la validation actuels. En cas d'erreur, rien n'est écrit (§3.4) ;
3. écrire `<nom>.json` : JSON indenté (2 espaces), clés dans l'ordre du modèle, fin de ligne `\n`, mêmes droits que
   le YAML (0600 pour les fichiers d'identité et du launcher), écriture **atomique** (temporaire puis renommage) ;
4. relire le JSON écrit et vérifier qu'il donne la **même configuration effective** que le YAML. Sinon, le JSON est
   supprimé, le YAML est gardé et l'erreur est journalisée (§3.4) ;
5. **déplacer** le YAML en `<nom>.yaml.back_<AAAAMMJJ>` (date locale du jour de la conversion, ex.
   `backends.yaml.back_20261215`). Si ce nom existe déjà, on ajoute un suffixe `-2`, `-3`… La sauvegarde n'est **jamais
   écrasée** et n'est plus jamais lue ;
6. audit `config.converted` (fichier logique, identité, sans contenu).

Il ne reste ainsi qu'un seul fichier lu. Les **commentaires** du YAML ne passent pas dans le JSON (JSON n'en a pas) :
ils restent dans la sauvegarde `.back_<date>`.

### 3.2 Concurrence

Plusieurs lecteurs peuvent agir en même temps : hub et cartes, coque tmux et fenêtre native, plusieurs launchers sur
la même racine (mode poste), compagnon de fichiers.

- **Verrou** : fichier `<nom>.json.lock` créé en exclusif (`O_EXCL`), écrit avec le pid, l'hôte et la date. Un verrou
  de plus de **30 s** est périmé et repris. Le verrou des fichiers d'environnement de projet existant
  (`env.yaml.lock`, `lockfile.go`) sert pour l'environnement de projet, afin de ne jamais croiser une écriture F2.
- **Verrou pris par un autre** → pas d'attente : le YAML est lu en mémoire pour cette lecture. Le processus qui
  convertit termine seul.
- **Idempotence** : JSON présent → aucune conversion. Rejouer la conversion après une interruption est sans danger :
  l'étape 5 n'a lieu qu'après les étapes 3 et 4 réussies, donc au pire le JSON et le YAML coexistent et le JSON fait
  foi (§2.1).

### 3.3 Projet d'un utilisateur (fichiers dans le volume, compagnon)

La lecture passe par le compagnon de fichiers (§4 bis de `user-backends.md`), et la conversion aussi :
`CompanionWriteFile` pour le JSON (sous l'uid du projet, atomique), puis un déplacement par exec sous l'uid. Compagnon
indisponible → lecture du YAML en mémoire, conversion à la lecture suivante.

### 3.4 Échecs : le YAML n'est jamais détruit

| Cas | Résultat |
|---|---|
| YAML invalide (syntaxe, clé inconnue, type faux) | Rien n'est écrit. L'erreur est celle d'aujourd'hui (fichier, ligne, cause) ; elle bloque comme aujourd'hui |
| Écriture impossible (système de fichiers en lecture seule, droits, dépôt sans droit d'écriture, quota) | YAML lu en mémoire, comportement inchangé. Journal une fois par démarrage ; conversion retentée au démarrage suivant |
| Vérification de l'étape 4 en échec | JSON supprimé, YAML gardé, journal et audit `config.convert.failed` |
| Déplacement du YAML impossible après un JSON réussi | JSON et YAML coexistent ; le JSON fait foi (§2.1) |

## 4. Écriture

- Toute écriture par le launcher produit `<nom>.json` : atomique, copie `.bak` du JSON précédent, refus d'écraser un
  fichier modifié depuis son ouverture (date et taille), droits conservés. **Plus aucune écriture YAML** par le
  launcher.
- Écriture alors que seul le YAML existe : conversion (§3) d'abord, puis écriture du JSON.
- L'accroche « backends modifiés » (#405, `user-backends.md` §4 bis) est appelée par l'écriture JSON du fichier des
  backends. La conversion **ne déclenche pas** l'accroche : la configuration effective est inchangée.
- **Éditeur texte** (#389, P8) : bouton « **Éditer en JSON** ». Le texte affiché est le JSON stocké ; une erreur de
  syntaxe ou de validation donne sa ligne. Tant que le fichier n'est pas converti, l'ouverture de l'éditeur
  déclenche la conversion (c'est une lecture). L'éditeur structuré écrit le JSON ; la réécriture par nœud YAML
  (commentaires conservés) disparaît.

## 5. Fichiers d'environnement des projets et template (P9 : règle générique)

- **Approbation des environnements clonés** (#215, `user-backends.md` §6 bis) : l'empreinte scellée porte sur les
  fichiers **lus** (JSON, ou YAML tant qu'il n'est pas converti), et le nom du fichier entre dans l'empreinte
  (`env-template.json\n…\nenv.json\n…`). La conversion d'un environnement :
  - **approuvé** (sceau valide pour le YAML au moment de la conversion) → le sceau est recalculé pour le JSON
    produit, dans le même verrou (`withTrustRefresh`), avec l'audit `env.trust.converted` ;
  - **en attente** ou **refusé** → la conversion a lieu, mais l'état reste en attente ou refusé. **Une conversion
    n'approuve jamais rien.**
  - Déplacement d'un projet (`movesealed.go`) : la liste des fichiers scellés comprend les noms JSON et YAML.
- **Règle générique (P9)** : les §2 à §4 s'appliquent à **tous** les projets, toujours, quelle que soit la version
  de leur template (aucune condition sur `ProjectTemplateTag`). `env.yaml` et `env-template.yaml` d'un projet sont
  convertis à leur première lecture, comme les fichiers du launcher ; toute écriture du launcher (F2, réglages,
  création `img`, `migrateUserEnv` #338) produit `env.json`.
- **YAML qui réapparaît à côté d'un JSON** (ex. un template encore en YAML réécrit `env-template.yaml` à sa
  synchronisation, l'agent `infra` édite `env.yaml`, ou une restauration à la main) — comportement exact :
  - le JSON fait foi ; le YAML est **ignoré** : il n'est ni lu, ni fusionné, ni converti, ni déplacé, ni supprimé ;
    le launcher n'y écrit jamais ;
  - **aucune alerte ni message** à l'utilisateur (P7) ; seul l'audit discret `config.yaml.ignored` (fichier, sans
    contenu) est écrit, au plus une fois par démarrage et par fichier ; `migrate --check` le liste à titre
    d'information ;
  - l'empreinte d'approbation #215 porte sur le JSON lu : un YAML ignoré ne change ni l'empreinte ni l'état
    d'approbation ;
  - pour reprendre le contenu du YAML, il faut retirer le JSON à la main (ou l'éditer) : la lecture suivante convertit
    alors le YAML (§3) ;
  - **risque accepté par l'utilisateur** (GATE 2, 2026-12-15) : tant que le template du projet écrit du YAML, ses
    mises à jour d'`env-template` et les ajouts d'`infra` sont ignorés en silence ; l'utilisateur adapte le template.
- **git du projet** : la conversion modifie des fichiers versionnés. `env.yaml` disparaît (déplacé), `env.json`
  apparaît, et la sauvegarde `env.yaml.back_<date>` n'est pas versionnée. Le launcher ne commite rien et ne modifie
  pas le `.gitignore` : le projet commite la conversion, et le modèle `.gitignore` du template ignore
  `.claude-launcher/*.back_*` (prérequis template).
- Le conteneur d'un projet ne lit jamais ces fichiers : le launcher lui transmet `CL_SETUP`, et aucune image ni
  aucun script de démarrage ne change.
- **Prérequis côté template** (autre dépôt, géré par l'utilisateur) : voir le plan, section « Prérequis template ».

## 6. Compatibilité et retour arrière **[BREAKING]**

- Un launcher **8.1.x ou plus ancien** ne lit que le YAML. Après la conversion par la 8.2.0 d'un fichier d'une racine
  partagée, l'ancien launcher **ne trouve plus** ce fichier (YAML déplacé en `.back_<date>`) : backends, environnement
  du launcher ou de l'utilisateur absents.
- Retour arrière vers 8.1.x : pour chaque fichier converti, recopier `<nom>.yaml.back_<date>` en `<nom>.yaml` et
  retirer `<nom>.json`. Les modifications faites en JSON après la conversion sont perdues, sauf report à la main.
  `migrate --check` liste les fichiers convertis et leurs sauvegardes. La procédure est documentée dans
  `docs/migration-v8.md`.
- Ne pas faire tourner une 8.1.x et une 8.2.0 sur la **même racine** de configuration.
