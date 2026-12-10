# ADR 0002 — Conteneur compagnon de fichiers (un par utilisateur × backend)

**Statut** : accepté (2026-12-07, GATE 2 v7.2.0, décisions P1 à P5 et maquettes M1 B / M2 A / M3 D)
**Périmètre** : v7.2.0, LOT-2 (#363 ; supersède #353, #350, #352 ; #355 sans objet) ; contrats
`contracts/user-backends.md` §4 bis, §3 « Pools », §10, `contracts/project-delete.md` §2.

## Contexte

En v7.1.1, le launcher lit et écrit les fichiers d'un projet d'utilisateur **fermé** (réglages `env.yaml`,
vérification git et suppression du dossier, #344) en démarrant le conteneur du projet dans un **état transitoire
« fichiers »** : démarrer → agir → refermer, pour chaque action. Ce mécanisme coûte 10 à 60 s par action sur k8s, impose
un signal de mode (`CL_START_MODE`, `/etc/cl-files-only`), un ramasse-miettes, un état de ligne « ◐ lecture… », des
plafonds par identité, et il a produit plusieurs défauts (#350, #352, #355). Sur k8s, le dossier d'un projet est en
plus un **point de montage** de son pod : il ne peut pas être supprimé entièrement (« dossier vidé, conservé », #362).
Enfin, les écritures du launcher passent par des chemins différents selon que le projet est ouvert ou fermé, ce qui
ouvre des courses.

## Décision

1. **Un compagnon permanent par utilisateur × backend** (pool : un pour le pool), sans session, sans port, qui monte
   `PROJETS/` du stockage du backend (jamais `.claude`, sauf repli moteur ancien ci-dessous).
2. **Seul chemin** des fichiers des projets : le launcher lit et écrit les fichiers d'un projet **uniquement** par le
   compagnon, projet ouvert ou fermé (P5) ; un projet n'est plus jamais démarré pour un réglage, un affichage ou une
   suppression.
3. **Identité d'exécution** : pid 1 root le temps du démarrage, puis `sleep` sous l'uid du backend ; chaque opération
   entre en root et passe aussitôt à l'uid du projet (`exec -u` / `setpriv`). Aucune commande en root sur le contenu.
4. **Image** : l'image générique de l'utilisateur (`defaults.image`, sinon celle de la plateforme), jamais celle d'un
   projet. Au démarrage, le compagnon installe le **jeu d'outils standard** des projets (`tmux git curl sudo gh`) avec
   le **même code** que l'étape 4 du démarrage des projets (`UserToolsEssential`, inclus à l'identique), et rien
   d'autre (ni sudoers, ni `gh auth`, ni paquets ou `setup` de l'utilisateur). `setpriv` reste un prérequis d'image.
   Le script de démarrage des projets n'est pas modifié (`cl.boot` inchangé).
5. **git requis pour la suppression** : la vérification « tout est poussé » (#344) se fait par le compagnon. Git absent
   (installation en échec) → suppression **refusée avant toute action**, sans chemin « j'accepte » ; réglages possibles.
6. **Suppression** : vérification → objet → dossier (par le compagnon, entièrement) → entrées ; compagnon indisponible
   → refus avant toute suppression (M2 A) ; reprise sur la trace.
7. **Pools docker/podman** : le volume doit être **partagé** entre les machines (vérifié par repère) ; un pool non
   conforme est refusé à l'enregistrement et passe `refused` s'il était déjà enregistré (projets intacts, seul
   « Fermer » permis).
8. **Concurrence** : superviseur unique par utilisateur × backend, verrou de cycle de vie (opérations partagées,
   recréation exclusive avec drain borné), verrou par projet, écritures atomiques avec condensé attendu. La sûreté des
   données ne dépend pas des verrous.

## Nommage et ressources (cycle 2, QUALIF 7.2.0.1)

- Nom : `cl-<h8>--files-<backend>`. Lisible, un objet par utilisateur × backend (deux backends d'un même moteur ne
  partagent plus le même objet) ; le double tiret ne peut jamais être produit par un projet (`cl-<h8>-<cat>-<proj>`).
  Ancien nom `cl-<h8>-files` migré à la réconciliation.
- k8s : requests `10m/32Mi`, limites `500m/512Mi` (128 Mi : l'installation apt des outils standard était tuée,
  OOMKilled en boucle) ; les ressources sont dans l'empreinte de définition. État `error/crashloop` nommé au lieu d'un
  « démarrage… » sans fin.

## Granularité : pourquoi « utilisateur × backend » (P1)

| Granularité | Pour | Contre |
|---|---|---|
| **Par utilisateur × backend (retenu)** | un objet par stockage, monté une fois ; nouveau projet = sous-dossier visible sans nouveau montage ; coût fixe faible (10m/32Mi) ; identifiants déjà ceux du backend | un compagnon peut atteindre tous les projets du backend — mais l'accès au compagnon exige déjà les identifiants du backend, qui donnent ce même accès |
| Par projet | isolement par projet | N objets permanents, création/suppression liées au cycle du projet, retour des coûts de démarrage ; aucun gain de sécurité (mêmes identifiants) |
| Global (plateforme) | un seul objet | traverse les identifiants de plusieurs utilisateurs : contraire à l'isolation par identité (`user-backends.md` §12, règle 6) |

## Pools : pourquoi un volume partagé est exigé (P2, P3)

Le placement d'un projet de pool choisit **n'importe quelle machine** quand son conteneur a disparu. Avec des volumes
locaux, un projet pouvait déjà repartir sur un dossier vide ; un compagnon unique verrait en plus des dossiers
fantômes (ceux de sa machine seulement), laisserait des données orphelines et répondrait « déjà supprimé » à tort.
D'où l'exigence d'un volume partagé, vérifiée par repère, et le refus immédiat d'un pool non conforme, même déjà
enregistré (P3 : « refusé immédiatement », pas d'état dégradé).

## `.claude` hors du compagnon (P4)

Ce que le launcher écrit sous `.claude` (hook de `settings.json`, configuration git de `gh`, claude, `cl-tmux.conf`)
sert seulement aux sessions, à l'ouverture, dans le conteneur du projet ; rien n'en a besoin projet fermé. Le compagnon
ne monte donc jamais `.claude` (ni connexion claude, ni historique). `cl-tmux.conf` passe dans `/tmp` du conteneur du
projet, hors stockage. Un montage de `.claude` limité à quelques fichiers n'est pas viable (`rename` sur un point de
montage → `EBUSY` ; k8s crée un dossier si le fichier manque).

## Risque accepté : repli « moteur ancien » sur docker / podman (2026-12-07)

Décision de l'utilisateur (question Q1 du Batch 0, 2026-12-07) : si le moteur docker/podman ne gère pas les
sous-chemins de volume (docker < 26, podman < 5), le compagnon **monte le volume entier**, `.claude` compris, au lieu de
refuser de démarrer.

- **Risque** : `.claude` (connexion claude, historique des sessions) est visible dans le compagnon. Un processus sous
  l'uid du backend dans le compagnon pourrait le lire.
- **Pourquoi c'est acceptable** : le compagnon n'exécute que des commandes fixes du launcher (aucune session, aucun
  code de l'utilisateur, git durci) ; l'accès au compagnon exige les identifiants du backend, qui donnent déjà accès au
  même volume ; les opérations passent à l'uid du projet ; la garde de chemin refuse `/space/.claude` et tout chemin
  hors `/space/PROJETS/<cat>/<proj>`, même en repli.
- **Mesures** : détection par version puis essai ; état exposé (`claudeVisible`, ligne « ℹ `.claude` visible » dans la
  fiche du backend) ; audit `backend.companion.fallback` ; retour au sous-chemin à la recréation après mise à jour du
  moteur.
- **Audit** : ce repli est un point d'attention de l'audit `security` de fin de LOT-2 (garde de chemin, absence
  d'accès à `.claude` par les commandes du launcher, journalisation).

## Audit sécurité LOT-2 : état final et limites acceptées

Audit `security` (2026-12-08, rapports `security-20261208-190500` et `-201500`) : les majeurs M1 (configuration git) et
M2 (identité du dossier) sont **clos** ; les mineurs m1, m2, m4, m5, m6 sont clos et m3 est atténué. Résidus acceptés
(voir `contracts/project-delete.md` §2.6, « Limites connues ») :

1. **Configuration git** : lue puis `status` lancé dans un second exec ; un processus de même uid peut la modifier entre
   les deux (fenêtre étroite, sans élévation).
2. **Liste noire** : `trace2.*` et les suffixes `command` ne sont pas encore couverts (aucune commande concernée n'est
   lancée).
3. **Repli de lecture** dans le conteneur du projet : seul le dernier composant est testé `-L` (pas de `realpath`) ;
   lecture seule, sous l'uid du projet.
4. **Annulation d'une création** : si `ownerOf` échoue transitoirement, l'objet reste orphelin (échec journalisé, nettoyable) ;
   le dossier, créé par cet appel, est supprimé sans identité.

**Identité du dossier sur MooseFS** : `%W` vaut 0 (pas de date de naissance), l'identité se réduit à l'inode. Un inode
recyclé pour un dossier de même chemin, même uid, sur volume partagé, serait pris pour le même dossier : probabilité très
faible, égalité exacte exigée. Le remède « témoin » (un fichier posé à la création) est **écarté** : le projet, qui a
l'uid du backend, pourrait le falsifier ; il ne protège que contre l'accident. Le remède retenu est la comparaison
d'inode dans le **même exec** que la suppression (M2).

**Mise à jour (QA Chrome 7.2.0.4, 2026-12-08/09)** : un `env.yaml` illisible à cause du compagnon n'est plus traité
comme absent (réglages verrouillés, enregistrement refusé) ; les échecs d'exécution du compagnon et les codes 16/17 de
la suppression ont une cause nommée. Ces écarts ne changent pas le modèle ci-dessus. Les limites du masquage des
secrets (README, « Masquage des secrets dans les messages ») sont hors de cet ADR.

## Conséquences

- **Positives** : réglages et suppression d'un projet fermé immédiats (un exec au lieu d'un démarrage) ; un seul chemin
  d'écriture ; suppression complète du dossier sur k8s ; vérification git complète sur k8s comme sur docker ; retrait
  de l'état transitoire et de ses défauts.
- **Négatives / risques** : nouvelle dépendance (compagnon indisponible → réglages, création et suppression bloqués,
  avec cause nommée et « Recréer ») ; installation des outils standard dépendante des dépôts de l'image (une fois par
  compagnon) ; pools à volume local refusés à la mise à jour (inventaire QUALIF/PROD avant la PROD, **[BREAKING]**) ;
  docker/podman sans sous-chemin de volume → repli avec `.claude` visible (risque accepté ci-dessus).
- **v8** : nom et montage du compagnon à reprendre au jalon V0 (`contracts/v8-regle-unique.md`).

## Mise à jour v8.0.0 (2026-12-10, ADR 0003)

- **Toutes les identités** : compagnon par identité × backend, admin comprise (`local-admin`, `github-<id>`). La
  réconciliation passe au démarrage du serveur sur toutes les identités connues, et non plus dans la seule instance d'un
  utilisateur. La cause de #381 (PROD sans compagnon) disparaît par construction.
- **Montage** : `<identité>/PROJETS` du stockage (arborescence v8 `<stockage>/<identité>/PROJETS/<cat>/<proj>`), jamais
  `.claude`, jamais une autre identité. Le schéma de définition est relevé : les compagnons 7.2.0 sont recréés.
- **Repli « moteur ancien » SUPPRIMÉ** (P5) : le risque accepté du 2026-12-07 n'a plus d'objet. docker < 26 /
  podman < 5 donnent `error{kind: engine}` et un refus nommé ; `claudeVisible` et `backend.companion.fallback` sont
  retirés.
- **Chemin unique étendu** : `/files`, le déplacement et la lecture des cartes passent aussi par le compagnon. Le repli
  de lecture dans le conteneur du projet est supprimé.
- **Backend LOCAL** (`host`, mode poste) : adaptateur local derrière la même interface, avec les mêmes gardes.
