# Contrat — étapes `setup` et `on_start` : une étape = un shell **[NEW v8.2.4, #437]**

> Plan : `_work/reports/plan-437.md`. Issue #437 (proposition de l'utilisateur, règles 1 à 9, cas de test) suivie à la
> lettre. Tranché au GATE 2 (2026-12-21) : **P1** une étape = un shell partout, conteneurs de l'admin compris (un admin
> est un utilisateur standard avec des droits de gestion, `docs/adr/0003-regle-unique.md`) ; **P2** rejeu unique du `setup`
> à la remise à niveau `cl.boot` 6 → 7 accepté ; **P3** `name` obligatoire ; **P4** sous `sh`, libellé et code seulement.
>
> Révise : `user-backends.md` §5 bis étape 4 ter et §7 bis (« une commande par ligne, `sh -c` » → « une étape par
> élément, `bash -e`, repli `sh -e` ») ; `desktop-dispatch.md` (`projectSettings.env`, `kind: "env.yaml"`,
> `envTrustInfo.spec`, `merged`) ; `ng2/docs/configuration.md` (déjà conforme sur `bash -e`, complété).

## 1. Constat (à `98cae3f`)

- `encodeSetup` (`ng2/core/userenvdeliver.go`) et `bootstrapVars` (`ng2/core/ctr.go`) regroupent les étapes par
  `strings.Join(setup, "\n")` : la frontière entre étapes est perdue.
- `userEnvSetupTpl` (`ng2/core/userbootstrap.go`) relit ce texte **ligne par ligne** et exécute `sh -c "$line"`, avec le
  délai `setup_command` par ligne : variables perdues d'une ligne à l'autre, blocs `if/fi` coupés, `sh` (dash) au lieu de
  `bash -e`, une erreur au milieu d'une étape ne l'arrête plus.
- `on_start` : conteneur d'utilisateur (`userHooks`, `userenvhooks.go`) = un `sh -c` par élément (sans `-e`) ; conteneur
  de l'admin (`OnStartTo`, `ctr.go`) = toutes les étapes dans un seul `bash -e -s` (un `cd` déborde sur la suite).
- Le `setup` du conteneur de l'admin (`bootstrap.sh`) exécute tout le texte regroupé dans un seul `bash -e`.

## 2. Forme d'une étape

`setup` et `on_start` restent des **tableaux** (ordre = ordre d'exécution). Chaque élément est :

| Forme | Exemple | Texte exécuté | Libellé |
|---|---|---|---|
| **chaîne** (forme actuelle) | `"npm ci"`, ou une chaîne de plusieurs lignes | la chaîne | sa première ligne non vide |
| **objet** `{ "name", "run" }` | `{ "name": "Dépendances web", "run": ["cd server-go/web", "npm ci"] }` | les éléments de `run` mis bout à bout avec `\n` | `name` |

YAML : même forme (`- name: …` / `run: [...]` ou liste en blocs). Règles de validation (refus nommés, au chargement de
l'env et à l'enregistrement par l'interface) :

- objet : clés admises `name` et `run` seulement (clé inconnue → « `setup[<i>]` : clé inconnue « <clé> » (name, run) ») ;
- `name` : chaîne **obligatoire et non vide** (P3), 80 caractères au plus, sans caractère de contrôle ; jamais utilisé pour trier, fusionner
  ou dédoublonner ; deux étapes peuvent avoir le même nom ;
- `run` : tableau **non vide** de chaînes (chaîne seule, nombre, objet → refus « `setup[<i>].run` : liste de commandes
  attendue ») contenant au moins une commande non blanche (sinon « `setup[<i>].run` : aucune commande ») ; une commande
  vide `""` est admise (ligne vide du script, §7.1) ; une commande peut elle-même faire plusieurs lignes ;
- chaîne vide ou faite d'espaces : **ignorée** comme aujourd'hui (ni exécutée, ni comptée) — compatibilité ;
- tout autre type d'élément (nombre, liste, `null`) → refus « `setup[<i>]` : chaîne ou { name, run } attendu ».

**Lecture et réécriture** (règle 8) : partout où `setup` / `on_start` sont lus ou écrits, `[]string` devient `[]Step`.
Un `Step` accepte à la lecture une chaîne ou un objet et se **réécrit sous sa forme d'origine** (chaîne → chaîne, objet
→ objet `{name, run}` dans cet ordre de clés). Les éditions par chemin (`set` d'un tableau d'étapes, `yaml.v3` Node)
gardent l'ordre et la forme ; la conversion `env.yaml` → `env.json` (`ConfToJSON`, par nœuds) aussi.

## 3. Fusion (règle 3, inchangée)

Commun (launcher + Mes paramètres › Conteneurs) → template → projet, tableaux mis bout à bout, jamais dédoublonnés.
Groupes du démarrage inchangés (`user-backends.md` « Groupes Commun / Projet ») : groupe commun, groupe projet.

## 4. Exécution (règles 1, 5, 6, 9)

### 4.1 Une étape = un shell

- Le texte de l'étape forme **un seul script**, exécuté par `bash -e -c` si `bash` est trouvé dans le `PATH` de
  l'étape, sinon par `sh -e -c` (images sans `bash`, ex. Alpine : `bash` n'est pas un outil requis).
- **Dossier de départ** : chaque étape démarre dans le dossier du projet ; un `cd` ne touche pas les étapes suivantes.
- **Variables** : partagées d'une commande à l'autre **dans** l'étape, jamais d'une étape à la suivante.
- Le script de démarrage (root) ne lit **jamais** le texte d'une étape autrement que pour le transmettre au shell de
  l'étape, sous l'uid du traitement (`setpriv`, environnement propre `env -i`, stdin fermé, sortie au journal :
  inchangé, `user-backends.md` 4 ter).

### 4.2 Où

| Chemin | Avant | Après |
|---|---|---|
| `setup` d'un conteneur d'utilisateur (`userEnvSetupTpl`, `cl.boot` ≥ 7) | une ligne = un `sh -c` | une étape = un `bash -e -c` (repli `sh -e -c`) |
| `on_start` d'un conteneur d'utilisateur (`userHooks`) | un élément = un `sh -c` | une étape = un `bash -e -c` (repli `sh -e -c`), dans le dossier du projet |
| `setup` d'un conteneur de l'admin (`bootstrap.sh`) — P1, ADR 0003 | tout le texte dans un `bash -e` | une étape = un `bash -e` (repli `sh -e`), dans le dossier du projet |
| `on_start` d'un conteneur de l'admin (`OnStartTo`) | tout dans un `bash -e -s` | une étape = un `bash -e -c` (repli `sh -e -c`), dans le dossier du projet |

### 4.3 Délais (règle 6)

- `timeouts.setup_command` s'applique à **chaque étape** (le groupe de processus de l'étape est arrêté au-delà) ;
  `timeouts.setup` à l'ensemble (les deux groupes réunis), comme aujourd'hui. Valeurs et bornes inchangées
  (`user-backends.md` §7 bis) ; seul le libellé change : « Une commande de setup » → « Une étape de setup ».
- Délai dépassé : `setup en échec : <libellé> — délai de <n> s dépassé (code 124)`.
- `on_start` : délai de l'exec inchangé (`userLongTimeout`), par étape.

### 4.4 Progression et journal (règle 5)

- Phase : `setup <i>/<n>` et `setup-common <i>/<n>` où `<n>` = nombre d'**étapes** (étapes vides exclues). Le launcher
  affiche `setup 2/3 : Installation de Go 1.23.4` (libellé de l'étape, §2) ; pour un conteneur de `cl.boot` < 7
  (§5.2), l'indice reste celui d'une ligne et le libellé celui de la ligne (comme aujourd'hui).
- Journal `/var/log/cl-install.log` : `== setup : <n> étape(s)`, puis par étape `-- setup <i>/<n> : <libellé>` suivi de
  son texte, indenté (masquage des identifiants d'URL par `lmask`, inchangé).
- **Échec** (premier code non nul ; la suite n'est pas jouée, `ready` non posé, projet conservé arrêté) :
  `setup en échec : <libellé> — <commande> (code <n>) — voir le journal /var/log/cl-install.log ; le projet est conservé
  arrêté ; corrige le setup ou rouvre pour réessayer`. `<commande>` = la commande en échec, connue sous `bash` (piège
  `ERR`, `$BASH_COMMAND`) ; sous le repli `sh`, elle n'est pas connue et le message devient
  `setup en échec : <libellé> (code <n>) — …` (P4). Préfixe `setup en échec` inchangé (refus reconnu, #309).
- `on_start` : ligne `on_start <i>/<n> : <libellé>` dans le terminal de l'ouverture ; échec → note
  `on_start en échec : <libellé> (code <n>)`, la suite n'est pas jouée, l'ouverture continue (inchangé).

## 5. Transmission au conteneur (règle 4)

### 5.1 Conteneur d'utilisateur, `cl.boot` ≥ 7

- `CL_SETUP_COMMON` et `CL_SETUP` : **une suite de jetons séparés par une espace**, un jeton par étape non vide, dans
  l'ordre ; jeton = `<base64 du libellé>:<base64 du texte>` (base64 standard). Validation par le script avant tout
  décodage : `*[!A-Za-z0-9+/=: ]*` → « setup en échec : environnement du projet invalide (CL_SETUP) » (inchangé).
- Taille : 32 Kio au plus pour les **textes** des deux groupes réunis (mesure inchangée : textes joints par `\n`), avant
  encodage ; libellés comptés en plus (80 caractères chacun au plus).
- `CL_STEPS_V2` : choisit le texte d'empreinte que le script utilise pour calculer les marqueurs `H` (§6). Le launcher
  la pose à `1` dès qu'**au moins une étape objet** figure dans le `setup` commun ou dans celui du projet. Le texte v2
  vaut alors pour les **deux** groupes. Sinon (chaînes seules) elle est vide et le script reconstitue le texte
  historique. Elle n'est jamais envoyée à un conteneur de `cl.boot` < 7 (§5.2). Validation stricte par le script : toute
  valeur autre que `1` est vidée (`case`), donc ramenée au texte historique. Elle est effacée (`unset`) en fin de script
  avec les autres `CL_*`, et n'atteint jamais le shell des étapes.
- `userBootVersion` passe de `6` à `7` (« 7 : une étape = un shell (#437) »).

### 5.2 Conteneur d'utilisateur, `cl.boot` < 7 (script d'avant)

Le launcher transmet l'ancienne forme (texte regroupé, base64, comme aujourd'hui ; groupes fusionnés si `cl.boot` < 6) :
le script d'avant garde son comportement ligne par ligne jusqu'à la remise à niveau de son script de démarrage
(mécanisme existant : k8s → patch du gabarit au démarrage ; docker/podman → recréation d'un projet arrêté, déroulé P27).
Une étape objet y est transmise par son texte (§2).

### 5.3 Conteneur de l'admin (`bootstrapVars`, `bootstrap.sh`) — P1 : même règle que l'utilisateur (ADR 0003)

`CL_SETUP` prend la même forme que §5.1 (le script est fourni par le launcher à chaque bootstrap : aucun ancien script à
servir). `CL_SETUP_HASH` : §6.

## 6. Empreintes (règle 7)

Invariant : **un environnement dont les étapes sont toutes des chaînes garde exactement ses empreintes** (aucune
nouvelle exécution du `setup` due au changement de forme). Le marqueur `H` connaît deux exceptions marginales, détaillées
plus bas (« Exceptions au marqueur `H` »).

- **Texte d'empreinte d'une liste d'étapes** :
  - toutes des chaînes → le texte historique : les chaînes jointes par `\n` (octet pour octet celui d'avant) ;
  - au moins un objet → `cl.steps.v2` suivi, pour chaque étape, de `<longueur>:<texte>` (texte du §2 ; `name` exclu :
    renommer une étape ne la rejoue pas ; frontières d'étapes incluses : découper une étape en deux la rejoue).
- `UserEnvFingerprint` (`cl.env`, `env-fp`) et `setupHash` (admin, `CL_SETUP_HASH`) utilisent ce texte à la place de
  `strings.Join(env.Setup, "\n")`. `maxSetupBytes` mesure la taille des textes joints par `\n` (inchangé pour des chaînes).
- **Marqueurs du conteneur d'utilisateur** `setup-common-<H>` et `setup-<H>` : `H` doit rester celui d'avant pour un
  environnement à chaînes seules. Aujourd'hui `H = cksum` du texte regroupé décodé (`$(base64 -d)` retire les sauts de
  ligne finaux), concaténé au commun pour le groupe projet, plus les fichiers `watch`. Réalisation imposée : le script
  reconstitue ce texte **à l'identique** (textes décodés dans des fichiers du dossier des marqueurs, assemblés avec `\n`,
  puis même calcul `cksum`) pour des chaînes seules, et utilise le texte d'empreinte v2 dès qu'une étape est un objet. Test
  par instantané : `H` d'un environnement de référence identique entre le script v6 et le script v7. Le choix entre texte
  historique et texte v2 est porté par `CL_STEPS_V2` (§5.1).
- **Exceptions au marqueur `H`** (acceptées en revue de LOT-2, 2026-12-21). Seul le texte reconstitué par le script
  change, pas `cl.env` ni `CL_SETUP_HASH`, que le launcher calcule sur toutes les chaînes. Effet : le `setup` du groupe
  est rejoué une fois, puis le nouveau `H` est stable.
  - **Chaîne blanche** (vide ou faite d'espaces) : elle n'a pas de jeton (§5.1), donc elle est absente du texte
    reconstitué, alors que l'ancien texte la gardait entre deux `\n`.
  - **Chaîne multi-lignes finissant par `\n`** : le script retire les sauts de ligne finaux de **chaque** texte d'étape
    (`$(…)`), alors que l'ancien script ne retirait que ceux de la fin du texte regroupé. `H` est identique si cette
    chaîne est la dernière de son groupe, et peut différer sinon.
- **Hors invariant** (accepté au GATE 2, P1 et P2) : la remise à niveau du script de démarrage elle-même (`cl.boot` 6 → 7) recrée
  les conteneurs docker/podman arrêtés à leur prochain démarrage (P2) et change `CL_HASH` des conteneurs de l'admin (P1) :
  le `setup` y est rejoué **une fois**, comme à chaque évolution de ces scripts.
- **Approbation** (`trust.json`, `user-backends.md` §6 bis) : scellée sur les octets des fichiers ; fichiers inchangés →
  approbation inchangée.

## 7. Affichages et API

- `projectSettings.env.setup` / `.on_start`, `kind: "env.yaml"` (`model.setup` / `model.on_start`), modèle du launcher
  (`hubmodel`), `envTrustInfo.spec.setup` / `.onStart` : tableaux d'éléments `string | {name, run}`, sous leur forme
  d'origine. `configApply` / `projectApply` : `set` de `["setup"]` / `["on_start"]` avec un tel tableau (validation §2).
- `merged` (aperçu fusionné) : une ligne par étape, `  - <texte>` pour une chaîne d'une ligne ; pour une étape objet ou
  multi-lignes : `  - <libellé>` puis une ligne par commande, préfixée de quatre espaces ; `from` = origine de l'étape.
- `envTrustInfo.risk.exec` = nombre d'**étapes** `setup` + `on_start` ; `risk.scripts` analysé sur toutes les commandes.
- Avertissement « `apt` sans `sudo` » (`setupSudoWarnings`) : appliqué à chaque ligne de chaque étape.
- Coque tmux (`newproject.go`, résumé de l'approbation) : libellé de l'étape, puis ses commandes indentées.
- Interface native et web : maquette **M2 B retenue — zone de texte à blocs « ## nom »**
  (`_work/mockup/v8.2.4/ui/container_env__etapes_setup.html`, puis `docs/mockup/v8.2.4/ui/` une fois validée). Un seul
  éditeur, une zone de texte par liste (`setup`, `on_start`), dans Mes paramètres › Conteneurs, Administration ›
  Outillage du launcher et Projet › Environnement ; aperçu fusionné, approbation et progression selon la même maquette.

### 7.1 Éditeur texte à blocs (M2 B) — règles de lecture et d'écriture

Le texte n'est jamais stocké : l'interface le **construit** depuis le tableau d'étapes du fichier (écriture) et le
**relit** en tableau à l'enregistrement (lecture). Ce sont des fonctions pures, côté client, testées par aller-retour ;
le serveur revalide le tableau reçu (§2).

**Principe (décision de l'utilisateur, validation du plan du 2026-12-21)** : seules les lignes d'en-tête `##` séparent les
étapes. Un texte de plusieurs lignes sans `##` forme **une seule étape** (une chaîne de plusieurs lignes), exécutée dans
un seul shell. Les lignes vides ne séparent rien.

**Lecture (texte → tableau)** :

| Ligne | Rôle |
|---|---|
| **en-tête nommé** : `## ` suivi d'au moins un caractère non blanc | commence une étape **objet** ; `name` = le texte après `## `, sans les espaces de début et de fin |
| **en-tête sans nom** : `##` seul (éventuellement suivi d'espaces) | commence une étape **chaîne** |
| toute autre ligne (vide comprise) | appartient à l'étape en cours (après déséchappement) |

- **Découpage** : le texte est coupé aux en-têtes. Les lignes placées **avant le premier en-tête** forment, si elles ne
  sont pas toutes blanches, une première étape **chaîne** (sans nom). Chaque en-tête commence une étape qui va jusqu'à
  l'en-tête suivant ou jusqu'à la fin du texte.
- **Bords de l'étape** : les lignes blanches (vides ou faites d'espaces) en tête et en fin d'étape sont retirées ; les
  lignes blanches **intérieures** sont gardées.
- Étape chaîne (avant le premier en-tête, ou sous un `##` seul) → ses lignes jointes par `\n`. Une étape chaîne vide est
  ignorée.
- Étape objet (`## nom`) → `{ "name": <nom>, "run": [<une commande par ligne>] }` ; une ligne blanche intérieure donne une
  commande vide `""` (gardée : le texte de l'étape reste identique).
- Une ligne qui commence par `##` sans être un en-tête (ex. `##x`) est une ligne ordinaire.
- **Déséchappement** : une ligne qui, privée de ses barres obliques inverses initiales (`\`, une ou plusieurs), serait
  un en-tête ou une ligne blanche perd **une** barre oblique inverse initiale. Exemples : `\## titre` → la commande
  `## titre` ; `\##` → `##` ; `\` → une ligne vide gardée même en tête ou en fin d'étape ; `\\##` → `\##`. Toute autre
  ligne commençant par `\` reste telle quelle (`\rm -f x` reste `\rm -f x`). Une ligne déséchappée n'est jamais retirée
  comme bord blanc.
- **Refus nommés** (à l'enregistrement, avec le numéro de ligne de l'en-tête, rien n'est écrit) : étape nommée sans aucune
  commande non blanche (« setup, ligne <n> : l'étape « <nom> » n'a aucune commande ») ; nom de plus de 80 caractères ou
  contenant un caractère de contrôle (P3).
- **Indication** (sans avertissement ni blocage) : un résumé « Lecture : <n> étape(s) — 1 « <libellé> » (<n> lignes) … »
  s'affiche en direct sous la zone, avec le rappel « Pour séparer des étapes, écris « ## » ou « ## nom » au-dessus de
  chacune. »

**Écriture (tableau → texte)**, étape par étape, dans l'ordre :

- **première étape, si c'est une chaîne** : ses lignes, sans en-tête ;
- **toute autre étape chaîne** : `##`, puis ses lignes ;
- **étape objet** : `## <name>`, puis chaque élément de `run` (un élément qui contient des sauts de ligne donne
  plusieurs lignes) ;
- chaque ligne écrite est **échappée** : préfixe `\` pour une ligne qui est un en-tête (ou des `\` suivis d'un en-tête),
  et pour une ligne blanche placée en tête ou en fin d'étape ;
- une ligne vide est insérée avant chaque en-tête (sauf en tête du texte) pour la lisibilité : elle est retirée à la
  lecture comme bord blanc de l'étape précédente ;
- chaîne vide ou blanche (ignorée à l'exécution, §2) : non écrite.

Exemple : `["npm ci", "git pull", {"name": "Go", "run": ["V=1", "echo $V"]}]` s'écrit `npm ci` / *(ligne vide)* / `##` /
`git pull` / *(ligne vide)* / `## Go` / `V=1` / `echo $V`.

**Aller-retour** : lecture(écriture(tableau)) = tableau, sauf deux cas sans effet sur ce qui s'exécute : une chaîne
blanche disparaît ; un élément de `run` de plusieurs lignes revient découpé en plusieurs commandes (même texte d'étape,
donc même empreinte, §6). **Liste non modifiée** : si le texte relu redonne le tableau d'origine, aucun `set` n'est
envoyé pour cette liste, et le fichier reste intact octet pour octet.

**Conséquence pour un texte saisi « une commande par ligne »** (usage de l'ancienne zone de texte) : sans `##`, il forme
une seule étape. Les commandes s'exécutent dans l'ordre, dans un même shell `bash -e` ; la première en échec arrête
l'étape. Une variable posée sur une ligne reste visible aux lignes suivantes.

## 8. Compatibilité

- Chaînes d'une ou plusieurs lignes toujours acceptées ; fichiers inchangés → empreintes et approbation inchangées (§6).
- Un launcher antérieur à la v8.2.4 refuse un env contenant une étape objet (« env.json invalide ») : le template ne
  génère la forme objet qu'avec une version minimale du launcher relevée (hors de ce dépôt, `CCoupel/claude_project_template`).
- `ng2/docs/configuration.md` : la phrase « `bash -e` » devient exacte ; ajouter la forme objet, le repli `sh -e`, le
  dossier de départ par étape, le délai par étape.

## 9. Règles vérifiables

| # | Règle | Vérifiée par |
|---|---|---|
| ES1 | Une étape (chaîne multi-lignes ou objet) s'exécute dans un seul shell `bash -e` ; ses variables et ses blocs multi-lignes tiennent | test d'exécution (moteur réel ou script sous `bash`) |
| ES2 | Chaque étape démarre dans le dossier du projet ; un `cd` ou une variable ne déborde pas sur l'étape suivante | idem |
| ES3 | Une commande en échec arrête l'étape et la suite ; message `setup en échec : <libellé> — <commande> (code N)` | idem |
| ES4 | Sans `bash` : repli `sh -e`, étapes POSIX réussies | test sur image Alpine (ou `PATH` sans bash) |
| ES5 | `setup_command` borne chaque étape ; dépassement → message de délai | test de délai |
| ES6 | Environnement à chaînes seules : `cl.env` et `CL_SETUP_HASH` identiques à la v8.2.3. Le marqueur `H` l'est aussi, sauf dans deux cas marginaux (§6, « Exceptions au marqueur `H` »), où le `setup` est rejoué une seule fois : une chaîne blanche, ou une chaîne multi-lignes finissant par `\n` qui n'est pas la dernière de son groupe | instantanés d'empreintes |
| ES7 | Fusion commun + template + projet à chaînes et objets mêlés : ordre conservé | test de fusion |
| ES8 | Lecture puis réécriture (interface, `configApply`, conversion YAML → JSON) : ordre, forme et ordre des clés conservés | test aller-retour |
| ES10 | Éditeur à blocs (M2 B) : seules les lignes `##` séparent les étapes ; un texte de plusieurs lignes sans `##` donne **une** étape chaîne ; lecture(écriture(tableau)) = tableau (hors chaîne blanche et commande `run` multi-lignes) ; échappement `\##` et `\` ; liste non modifiée → aucun `set` | tests node purs (découpage, bords blancs, aller-retour, échappement, refus) |
| ES9 | Le script de démarrage root n'exécute jamais le texte d'une étape ; seul le shell de l'étape, sous l'uid, le fait | revue + instantané du script |
