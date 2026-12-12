# Contrat — interface web en mode serveur : fichiers, version du serveur ; ingress externe préparé (v6.4.0)

> **[v8.0.0 — PRÉVAUT]** `contracts/v8-regle-unique.md` remplace toute distinction admin / utilisateur de ce contrat :
> une seule pile pour toutes les identités (`github-<id>`, `local-admin`, `local-<utilisateur>`), l'admin = identité +
> capacités, `_admin` supprimé. `/files` (§10 du contrat v8) : segment = login GitHub ou `local-admin`,
> `/files/_admin/…` → `404` sans redirection ; servi par le compagnon pour toute identité, projet ouvert ou fermé
> (plus d'exec dans le conteneur du projet ni de lecture directe de la racine).

> Révision GATE 2 n°2 (rev2, 2026-11-17) : **aucune authentification en v6.4.0**. L'authentification (#172) est
> déplacée en v7.0.0 (voir « Piste v7.0.0 » en fin de fichier). Le seul ingress actif est l'ingress interne (LAN,
> `web.access: none`, liste d'adresses, CA interne), comme en v6.3.0. Complète `contracts/desktop-web.md`, qui reste
> valable. Hub Linux et exe Windows sans réglage : comportement de la v6.3.0.

## Exposition en v6.4.0

- **Ingress interne** : inchangé depuis v6.3.0 (`ipAllowList` 192.168.1.0/24, `claude-launcher-ca`). Le Service
  Traefik est en `externalTrafficPolicy: Local` (adresse source conservée). Test critique en QUALIF : depuis Internet,
  `Host: launcher-qualif.local` vers l'IP publique → `403`.
- **NetworkPolicy** activée par défaut (#200, `contracts/helm-values.md`) : le pod n'est joignable que depuis les
  namespaces `networkPolicy.ingressNamespaces` (défaut `traefik`) et les CIDR `networkPolicy.ingressCIDRs` (vide par
  défaut ; adresses des nœuds si Traefik passe en réseau d'hôte). Plus aucun pod du cluster ne contourne l'Ingress.
- **Ingress externe : préparé, désactivé.** Le chart déclare `externalIngress.*`, mais `externalIngress.enabled: true`
  fait **échouer le rendu** (`fail` Helm) avec le message « ingress externe refusé : aucune authentification avant
  v7.0.0 (#172) ». Le launcher n'a qu'une adresse publique (`CL_WEB_URL`, v6.3.0).

## Fichiers des projets par l'interface **[NEW]** (#174)

- **Forme unique** (décision utilisateur, GATE LOT-4, 2026-11-18) : `GET /files/<projet>/<chemin relatif>`, segments
  encodés.
  - `<projet>` = **nom du projet dans le launcher**, unique (forme `<catégorie>-<projet>`, ex. `qualif-factice-1`, le
    même que celui des StatefulSet et de l'interface).
  - `<chemin relatif>` est relatif à la **racine de ce projet** ; `/files/<projet>/` liste la racine du projet.
  - Seuls les projets **connus de ce launcher** (arbre / `projects.json`) sont servis. `<projet>` inconnu → `404`.
- **Supprimé** : l'ancienne forme `/files/<chemin interne complet>` (ex. `/files/share/MFS/ROOT/…`) → `404`, comme un
  projet inconnu. Le chemin interne n'apparaît jamais dans une URL ni dans une liste.
- **Aucune liste à la racine** : `GET /files/` (et `/files`) → `404`, sans contenu, sans nom de projet.
- **Noms réservés** : tout premier segment qui commence par `__` est réservé au launcher (`__claude-launcher__` :
  appariement). Il n'est jamais résolu comme un projet, même si un projet portait ce nom (un tel projet n'est pas
  servi par `/files` : `404`).
- Règles inchangées : lecture seule, liste de dossier **à l'intérieur du projet**, rien hors de la racine du projet
  (`..` refusé), pas de lien symbolique qui en sort (vérifié après résolution, par rapport à la racine **du projet**,
  et non plus à une racine servie). En-têtes `Content-Security-Policy: sandbox allow-scripts allow-forms allow-modals allow-popups; frame-ancestors 'none'` (origine opaque : les scripts d'une maquette s'exécutent mais ne peuvent ni appeler `/api` ni lire un cookie de l'interface ; jamais `allow-same-origin`), `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`.
- **Jamais servi ni listé** (route `/files` ET serveur de maquettes local 8765, qui partagent `fileServer.allowed`), au
  chemin demandé comme après résolution des liens symboliques (un lien vers un élément exclu ne le contourne pas), 404 :
  tout segment `PRIVATE`, `.git`, `.claude`, `.ssh`, `.aws`, `.kube`, `.gnupg`, `.docker`, `.azure` ; les fichiers
  d'identifiants d'outils (`.netrc`, `.git-credentials`, `.gitconfig`, `.npmrc`, `.pypirc`, `.pgpass`, `.htpasswd`,
  `.terraformrc`, `.dockercfg`, `.s3cfg`, `.boto`, `.my.cnf`, `.vault-token`, `terraform.tfvars`, `credentials`,
  `credentials.json`) ; tout nom commençant par `.env`, `id_` ou `kubeconfig` ; tout nom en `.pem`, `.key`, `.p12`, `.pfx`,
  `.jks`, `.keystore`, `.pkcs12`, `.ppk`, `.kdbx`, `.tfstate` ou `.tfvars` ; **tout `_work` SAUF `_work/mockup`** (les maquettes y vivent ;
  rapports d'audit, handoff, tâches, tmp, journal : jamais servis) ; et tout ce qui tombe sous un **dossier d'état du
  launcher** — cache (`CL_CACHE_DIR` : jetons, `update-check.json`, journal des secrets, `projects.json`…), coffre
  (`CL_SECRETS_DIR`), configuration (`config.conf`, `backends.yaml`), configuration de claude (`CLAUDE_CONFIG_DIR`) —
  même sous une racine partagée (cas du cluster). Casse ignorée. **Ces exclusions sont nouvelles pour le serveur 8765 du
  hub et de l'exe** (comportement d'avant : tout sous les racines).
- Contrôles : `Host` comme une page. `Sec-Fetch-Site` : `cross-site` refusé (`same-site` aussi en mode `none`, aucun jeton
  ne le distingue) **sauf pour les sous-ressources d'une maquette** (`Sec-Fetch-Dest` = `style`, `script`, `image`, `font`,
  `audio`, `video`, `track`) : une maquette est servie en origine opaque (CSP `sandbox`), ses ressources relatives partent
  donc « cross-site ». **Une navigation de premier niveau** (`Sec-Fetch-Mode: navigate` avec `Sec-Fetch-Dest: document`) est acceptée
  quelle que soit sa provenance (`cross-site` compris) : l'utilisateur — ou l'extension de navigateur de claude, qui ouvre
  les maquettes dans un onglet — ouvre un lien, comme une URL tapée ; le contenu ne s'exécute qu'en origine opaque. Un
  cadre (`iframe`, `frame`), un objet (`embed`, `object`), un appel `fetch`/XHR (`empty`), un `document` hors navigation ou
  une requête sans en-têtes `Sec-Fetch-*` d'un autre site : 403. Les éléments sensibles ne sont jamais servis ; `nosniff` (un script ou une feuille de style ne se charge qu'avec un type
  MIME qui convient) et l'absence d'`Access-Control-*` (rien n'est lisible directement d'un autre site). **Risque résiduel
  (avis security, FAIBLE)** : un `<script src>` d'un site tiers sur un VRAI fichier `.js` d'un projet est exécuté **et
  lisible par effet** — les globales qu'il définit (`window.DATA = …`, JSON enrobé) sont accessibles à la page tierce ;
  image / style / police ne fuient que par canal auxiliaire (dimensions, durée). Un site tiers sans `Sec-Fetch-Dest`
  (navigateur ancien) reste refusé.
- **Risque accepté** : la CSP des fichiers ne pose pas `connect-src` (les maquettes chargent des CDN et des API publiques) ;
  une maquette peut donc envoyer ce qu'elle lit vers Internet. Elle ne peut ni lire un cookie de l'interface ni appeler
  `/api` (origine opaque).
- En mode `token` (hub, exe), session exigée ; en `none`, pas de session (la protection est l'ingress interne : liste
  d'adresses).
- **Correspondance par session** : en mode serveur dans un cluster, chaque session claude reçoit la correspondance de
  **son** projet seulement :
  `CL_BROWSER_PATH_MAP=[{"container":"<racine du projet vue par la session>","host":"<CL_WEB_URL>/files/<projet>","os":"url"}]`,
  et la consigne `CL_BROWSER_HINT` correspondante (exemple avec `<CL_WEB_URL>/files/<projet>/<chemin relatif>`).
  Un fichier hors du projet de la session n'a pas d'URL.
- **Appariement** : `GET /files/__claude-launcher__/pair?device=<id>&token=<jeton d'appariement>` (jeton d'appariement
  inchangé, v5.10.0). Ce chemin est réservé (règle des noms en `__`) : il ne peut pas désigner un projet.
  `CL_BROWSER_HINT` donne cette URL.
- Hub et exe : le serveur de maquettes local (`127.0.0.1:8765`) garde le chemin interne (v5.10.0, exclusions
  ci-dessus comprises). La route `/files` de l'interface web, elle, n'a que la forme `/files/<projet>/…` dans tous les
  modes.
- Le serveur de maquettes en boucle locale (`127.0.0.1:8765`) reste celui du hub et de l'exe ; en cluster, il n'est plus
  annoncé aux sessions (démarrage conservé ou retiré au choix du backend, à noter dans le CHANGELOG).

## Version du serveur **[NEW]** (#198)

- `init` et l'instantané portent `server = { "version": "v6.4.0", "boot": "<aléatoire par démarrage>" }`.
- **Évènement d'accueil du flux SSE** : dès l'ouverture de `/api/events` (après `: ok`), avant tout autre évènement, le
  serveur envoie `data: {"name":"hello","data":{"server":{"version":"…","boot":"…"}}}`. Le client le traite comme un
  `server` reçu : si son `init` a échoué pendant le redémarrage (502/503 de l'ingress), il compare quand même version et
  boot au premier `init` de la page (bandeau « Serveur mis à jour » ou « Serveur redémarré ») et rejoue `init`. Un
  client qui ne connaît pas `hello` l'ignore.
- **Évènement `ping`** : toutes les 15 s le serveur envoie `data: {"name":"ping"}` (précédé du commentaire `: ping`,
  conservé pour les proxys). Contrairement au commentaire, il atteint `onmessage` : le client s'en sert pour détecter un
  flux à moitié ouvert (aucun message — ni évènement ni `ping` — depuis plus de ~2 intervalles : fermer le flux et
  reconnecter, avec `init` rejoué).
- Client web : il garde le `server` du premier `init` de la page. Après une reconnexion du flux :
  - `version` différente → bandeau « Serveur mis à jour (vX) — Recharger » (rechargement de la page) ;
  - même `version`, `boot` différent → bandeau « Serveur redémarré — reconnexion des terminaux… », terminaux
    rattachés automatiquement à leurs sessions tmux, bandeau retiré à la fin.
- En `none`, il n'y a pas de session à conserver ; en `token` (hub), comportement de v6.3.0 (session en mémoire).
- En cluster (`CL_UPDATE_MODE=notify`), l'annonce d'une nouvelle release du launcher reste non cliquable
  (« mise à jour par helm upgrade »).

### Appel `reattach` **[NEW]** (#198, `ui/desktop/actions.go` `reattachPath`, commit 3c0b868)

`reattach {path}` → `{ "ok": true, "tab": "<path>" }` ou `{ "ok": false }`. Appel de `/api/call` et de la liaison
Wails ; il n'y a jamais d'erreur (`error` absent) : tout échec est `ok: false`, sans message.

- **Rôle** : après « Serveur redémarré » (même `version`, autre `boot`), le client web l'appelle pour chaque onglet
  qu'il avait ouvert, afin de rattacher l'onglet à la session tmux **qui a survécu** au redémarrage.
- **Ne crée jamais rien** : ni session tmux, ni conteneur, ni pod ; la commande du projet (claude) n'est pas relancée
  (aucun `send-keys`). Si la session existe, l'onglet est ouvert par le chemin normal (`open`, `LaunchNormal`) sur
  cette session.
- **Session vivante** :
  - backend `host` : `tmux -L <socket du launcher> has-session -t =<session du projet>` réussit (refus si le backend
    `host` est interdit, par exemple en cluster sans `CL_ALLOW_HOST_BACKEND`) ;
  - autre backend : le backend est trouvé et son diagnostic en cache est vide, un conteneur ou pod du projet tourne,
    sa session existe, et son propriétaire est **ce** launcher (ou n'est pas marqué).

| Situation | Résultat |
|-----------|----------|
| chemin inconnu ou pas un projet | `ok: false` |
| onglet déjà ouvert, en écriture, pas en erreur | `ok: true` (rien n'est refait) |
| onglet ouvert en lecture seule ou en erreur | `ok: false` (ni détaché ni rouvert : le client passe par `open`, qui pose la question « rejoindre ») |
| aucune session vivante (session tmux absente, conteneur arrêté, backend injoignable) | `ok: false`, rien n'est créé |
| session d'un autre launcher | `ok: false` |
| session vivante, ouverture réussie | `ok: true`, `tab` = chemin |
| session vivante, mais `open` échoue ou ne rend pas d'onglet | `ok: false` |

- **Côté client** (`app.js`, sur « restart ») :
  - les vues ouvertes sont mises en attente ; une vue dont l'onglet revient de lui-même (le serveur se rattache seul
    au démarrage, `App.reattach`) est resynchronisée par `termSync` ;
  - **repli au bout d'environ 5 s** : pour chaque vue encore en attente, le client appelle `reattach {path}` ; si la
    réponse est `ok: true`, il appelle `termSync` ;
  - **abandon à 20 s** (`REATTACH_MS`) : une vue encore en attente (`ok: false`, ou pas de retour) est retirée, et le
    bandeau affiche « N terminaux non rattachés — recharger » ;
  - un seul appel `reattach` par vue et par redémarrage, sans autre tentative ; le projet reste dans l'arbre et se
    rouvre par `open` (qui, lui, crée ce qu'il faut).
- Maquette : `_work/mockup/6.4.0/ui/web_client__maj_serveur.html` (versée dans `docs/mockup/` par le CDP) (bandeaux seuls).

## Arrêt du launcher et ouverture d'un projet **[NEW]** (#198)

- À l'arrêt (SIGTERM, pod supprimé ou `helm upgrade`), le launcher **attend la fin des ouvertures de projet en cours**
  (bootstrap du conteneur, création de la session) au plus 20 s (`terminationGracePeriodSeconds` du pod : 30 s), puis
  détache les terminaux. Les sessions tmux continuent dans leurs conteneurs.
- Le **bootstrap d'un conteneur est détaché du launcher** : un seul `exec` écrit le script dans `/var/lib/cl/run.sh`, le
  lance sous `setsid nohup` (journal `boot.log`, pid `boot.pid`, code `boot.rc`) et ne fait que suivre le journal. Il va
  au bout même si le launcher meurt ; un bootstrap déjà en cours est suivi, jamais relancé.
- Un conteneur **resté à moitié installé** (pas de marqueur `/var/lib/cl/bootstrap`, aucun bootstrap en cours) est
  réparé :
  - au démarrage du launcher, pendant le rattachement automatique (`App.reattach`) : bootstrap relancé en tâche de
    fond, **sans créer de session** ;
  - à la prochaine ouverture : `open` rejoue toujours le bootstrap (idempotent) avant la session.

  `reattach {path}` ne répare pas : sans session vivante, il répond `ok: false`.
- **États du bootstrap** (dossier `/var/lib/cl` du conteneur, `umask 077`) : `run.sh` (script reçu par stdin),
  `boot.log`, `boot.pid`, `boot.rc` (écrit de façon atomique à la fin), marqueur `bootstrap` (installation aboutie).
  Le suivi rend le code de `boot.rc`. Un bootstrap interrompu (processus mort sans `boot.rc`) donne une erreur
  « bootstrap interrompu dans le conteneur (reprise à la prochaine ouverture) » ; un bootstrap qui ne démarre pas en
  ~4 s donne « bootstrap non démarré ».
- Aucun changement d'API.

### Cohérence avec le délai de grâce du pod

| Élément | Valeur |
|---------|--------|
| `terminationGracePeriodSeconds` du chart (`values.yaml`) | `30` par défaut ; schéma : entier, **`minimum: 30`** |
| attente des ouvertures à l'arrêt (`shutdownOpenWait`, `ui/desktop/app.go`) | `20 s` au plus |
| détachement des terminaux (`detachWait`) | `5 s` au plus ; un détachement bloqué ne retient pas l'arrêt (sessions conservées dans leurs conteneurs) |
| **budget d'arrêt** | **25 s au pire**, sous le délai de grâce de 30 s |

L'écart signalé plus tôt (schéma à `minimum: 0` face à une attente fixe) est **résolu** : le schéma refuse un délai de
grâce inférieur à 30 s, et l'arrêt est borné à 25 s. Les valeurs QUALIF et PROD n'écrivent pas cette valeur : elles
ont le défaut de 30 s.

## v7.0.0 — authentification (#172) **[CHANGED]**

La piste Traefik `forwardAuth` étudiée en v6.4.0 est **remplacée** par oauth2-proxy en sidecar du pod, le launcher en
boucle locale (décision D2 du cadrage v7). Contrat : `contracts/auth.md` (mode `proxy`, identité, R1, audit, ingress
externe) et `contracts/helm-values.md` « v7.0.0 ». En mode `proxy`, `/files` exige l'identité comme les autres routes ;
le reste de ce contrat est inchangé.

**[addendum 4]** Accès par sous-chemin (`externalIngress.pathPrefix`) : toutes les routes de ce contrat (`/files/…`,
`/api/…`, `/healthz` excepté) sont servies sous `<base>` pour l'hôte externe ; le client web n'emploie que des chemins
relatifs avec `<base href>` injecté — `contracts/auth.md` §9.

## v7.1.0 — `/files` des projets d'un utilisateur, `_work/test-plan` **[CHANGED]** (#271, `contracts/user-backends.md` §6)

- **#271** : dossiers de `_work/` servis = `mockup` **et** `test-plan` (casse ignorée) ; `reports`, `handoff`, `tasks`, `tmp`
  et tout autre sous-dossier de `_work/` restent refusés (`404`) et absents des listes.
- Projet d'un utilisateur sur son backend : `/files/<projet>/<chemin>` lu **dans le conteneur du projet** (`exec`),
  règles `sensitiveRel` appliquées par le launcher au chemin, liens résolus dans le conteneur ; projet arrêté :
  `404 projet arrêté`, sans démarrage ni lecture (P9). Espace de l'admin : inchangé (lecture directe de la racine).

## v7.1.0 LOT-4 — `/files/<identité>/<catégorie>/<projet>/<chemin>` **[BREAKING]** (#284, décisions utilisateur du 2026-11-30)

- **Forme unique**, pour l'admin et l'utilisateur : `GET /files/<identité>/<catégorie>/<projet>/<chemin relatif>`,
  segments encodés. Elle remplace `/files/<catégorie>-<projet>/…` (admin, #174) et `/files/<catégorie>/<projet>/…` /
  `/files/<projet>/…` (utilisateur, LOT-3.2).
- **`<identité>`** :
  - utilisateur : son **login GitHub canonique** (minuscules, la forme validée par `auth.md` §2). GitHub garantit
    l'unicité d'un login, et le launcher refuse un login repris par un autre compte (§2 de `user-backends.md`) : aucune
    collision entre utilisateurs ;
  - **espace de l'admin** : **`_admin`**, partagé par tous les comptes admin (logins de `auth.admins` et `admin@local`),
    qui partagent le même espace. Le `_` n'existe dans aucun login GitHub (lettres, chiffres, tirets), donc aucun
    utilisateur ne peut porter ce nom. Choisi plutôt qu'un login d'admin, qui différerait d'un admin à l'autre pour le
    même espace.
  - Justification du login plutôt que l'uid `github-<id>` : lisible dans les liens et les rapports. Un renommage est
    absorbé par l'annonce de l'URL à chaque session (ci-dessous).
- **Accès** : le segment `<identité>` doit être **celui de la session** (login de l'utilisateur, ou `_admin` pour un
  admin). Sinon → **`403`** « fichiers d'un autre espace : partage non disponible (v7.3) », sans rien révéler de
  l'existence du projet. L'admin non plus n'ouvre pas les fichiers d'un utilisateur (§9 : il ne voit pas les autres
  espaces). Le login dans l'URL est une divulgation **volontaire** (décision utilisateur).
- **Résolution** dans l'espace de la session : noms exacts de l'arbre (catégorie, projet), puis repli **sans casse**
  s'il n'y a qu'un seul projet correspondant (Q2). Même catégorie et même projet à deux endroits **du même espace** (deux
  racines, deux backends) → `404` journalisé, sans chemin dans la réponse.
- `/files/<identité>/<cat>/<proj>` → `301` vers `…/` ; `/files/`, `/files/<identité>/`, `/files/<identité>/<cat>/` →
  `404`, sans liste.
- **Renommage d'un login** : la nouvelle URL est annoncée au **lancement de chaque session** de projet
  (`CL_BROWSER_HINT`, `CL_BROWSER_PATH_MAP`, admin **et** utilisateur, `user-backends.md` §8). Un lien écrit avec
  l'ancien login → `403`/`404`, jamais le projet d'un autre.
- **Anciennes formes (Q1bis) : retirées en v7.2.0.** `/files/<catégorie>-<projet>/…` (admin), `/files/<catégorie>/<projet>/…`
  et `/files/<projet>/…` (utilisateur) répondent `404`, sans redirection (la v7.1.x les redirigeait en `301`) ni `403` :
  la query n'a aucun effet. Le launcher n'expose que les projets de l'espace de la session, jamais ceux d'un autre :
  pour l'admin, un nom d'ancienne forme qui désigne un de SES projets répond `404`, un nom inconnu répond `403`
  (même réponse que le login d'un autre espace existe ou non) ; pour l'utilisateur, une catégorie de son espace
  répond `404`, un premier segment inconnu à au moins 3 segments répond `403`.
  - Le seul `301` restant est celui de la forme courante sans `/` final (`…/<proj>` ou dossier), cible construite par le
    launcher, query conservée telle que reçue.
  - Un premier segment égal au login de la session, ou `_admin` pour un admin, est lu comme la nouvelle forme.
- **Inchangés** :
  - `/files/__claude-launcher__/pair` (segment réservé) ; un segment d'identité qui commence par `__` est refusé ;
  - lecture seule, traversée refusée (`..` encodé ou non), liens symboliques sortants refusés ;
  - éléments sensibles, `_work` limité à `mockup` et `test-plan` ;
  - CSP `sandbox`, `Sec-Fetch-*`, `nosniff`, `no-store` ;
  - projet d'utilisateur arrêté → `404 projet arrêté`.
- Serveur 8765 du hub (poste de l'admin, hors cluster) : **inchangé**. Sa correspondance de chemins est celle de
  `browser_server` et non `/files`.

