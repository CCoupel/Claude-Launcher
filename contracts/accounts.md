# Contrat — comptes, inscription et limites (v8.1.0)

> Milestone v8.1.0 « Comptes, inscription et limites » : #261 (registre), #278 (inscription, gestion par l'admin),
> #246 (limites). Plan : `_work/reports/plan-v8.1.0.md` (GATE 2 du 2026-12-12, décisions P1–P4).
> Maquettes retenues : M1 C (page Comptes), M2 B (page de demande), M3 B (compteurs), M5 C (états et décision).
>
> Complète `contracts/auth.md` (§2 identité d'une requête, §5 audit, §6 oauth2-proxy), `contracts/v8-regle-unique.md`
> (§1.2 capacités), `contracts/helm-values.md` (section v8.1.0) et `contracts/launcher-env.md` (section v8.1.0).
> **Mode serveur seulement** (`CL_WEB_ACCESS=proxy`). En mode poste (hub, fenêtre native, exe Windows), il n'y a ni
> registre, ni page de demande, ni limites.

## 1. Registre `users/registry.json`

Fichier `<config>/users/registry.json` (`<config>` = `Ng2ConfigDir()`, dossier d'état du launcher, hors de `/files`).

```json
{
  "version": 1,
  "accounts": {
    "github-583201": {
      "login": "alice-dev",
      "state": "active",
      "role": "admin",
      "limits": { "maxProjects": 40 },
      "requestedAt": "2026-12-10T09:12:00Z",
      "message": "Je rejoins l'équipe Atlas.",
      "decidedAt": "2026-12-10T10:00:00Z",
      "decidedBy": "local-admin",
      "reason": "",
      "updatedAt": "2026-12-10T10:00:00Z",
      "history": [ { "at": "2026-12-10T10:00:00Z", "by": "local-admin", "action": "accept", "reason": "" } ]
    },
    "local-admin": { "managed": "local", "limits": { "maxRunning": 8 } }
  }
}
```

- **Clé** : identité `github-<id>` (id numérique GitHub, `v8-regle-unique.md` §1.1), ou `local-admin` pour une entrée de
  limites seulement. `login` sert à l'affichage ; il est mis à jour quand l'identité se présente sous un autre login
  (audit `account.login`).
- **Champs** :
  - `state` : `pending`, `active`, `suspended`, `rejected` ou `revoked` (§2) ;
  - `role` : `user` ou `admin`, significatif en `active` et `suspended` ;
  - `limits` : `maxProjects` et `maxRunning` (entiers de 1 à 1000), chacun facultatif ; absent = défaut global (§9) ;
  - `message` : message du demandeur, 280 caractères au plus après normalisation (caractères de contrôle retirés) ;
  - `reason` : motif de la dernière décision, mêmes règles ;
  - `history` : 20 entrées au plus (les plus anciennes sont retirées), `action` parmi `request`, `accept`, `reject`,
    `role`, `suspend`, `reactivate`, `revoke`, `limits` ;
  - `managed` : `helm` ou `local` pour une entrée qui ne porte que des `limits` (comptes du §3). `state` et `role`
    y sont ignorés.
- **Écriture** :
  - sous `WithFileLock(registry.json)`, avec `WriteFileAtomic`, en `0600` ;
  - copie de la version précédente dans `registry.json.bak` (`0600`) avant chaque écriture ;
  - 4 Mio au plus : au-delà, l'écriture est refusée (`code: invalid`) ;
  - verrou non obtenu dans le délai de `lockfile.go` → `code: busy`.
- **Lecture** : cache en mémoire, invalidé par chaque écriture du launcher. Il est relu quand la date de modification
  ou la taille du fichier change, contrôlées au plus toutes les 2 s.
- **Registre illisible** : JSON invalide, `version` inconnue, lien symbolique ou droits plus larges que `0600`.
  - Refus fermé pour les comptes non listés (§4).
  - Audit `registry.unreadable`, au plus une fois par minute.
  - Les méthodes du §5 répondent `code: registry`.
  - Aucune restauration automatique depuis `.bak` : la procédure manuelle est documentée.
- Registre absent : registre vide (aucun compte), créé à la première écriture.

## 2. États et transitions

| État | Sens | Accès |
|---|---|---|
| (inconnu) | aucune entrée | page de demande si l'inscription est ouverte, sinon refus |
| `pending` | demande déposée | page de demande, état « en attente » |
| `active` | compte accepté | espace de l'identité, avec le rôle du registre |
| `suspended` | compte suspendu | page de demande, état « suspendu » |
| `rejected` | demande refusée | page de demande, état « refusée » (motif) ; aucune nouvelle demande |
| `revoked` | accès révoqué (trace) | page de demande, état « révoqué » ; aucune nouvelle demande |

| De | Vers | Méthode (§5) | Effet en plus |
|---|---|---|---|
| (inconnu) | `pending` | `POST /access-request` (demandeur, §6) | — |
| `pending` | `active` | `accountDecide {decision: accept, role, limits}` | — |
| `pending` | `rejected` | `accountDecide {decision: reject, reason}` | — |
| `active` | `suspended` | `accountSetState {state: suspended}` | arrêt des projets en marche (§7) |
| `suspended` | `active` | `accountSetState {state: active}` | aucun projet redémarré |
| `active`, `suspended` | `revoked` | `accountRevoke` | arrêt des projets en marche (§7) ; projets et données conservés |
| `rejected`, `revoked` | (inconnu) | `accountForget` | entrée retirée : le login peut refaire une demande |
| `active` | `active` (autre rôle) | `accountSetRole {role}` | — |

- Toute autre transition est refusée : `{ok:false, code:"transition", msg}`.
- **Garde-fous** :
  - `self` : aucun changement d'état ni de rôle sur sa propre identité ; ses propres limites restent modifiables ;
  - `helm` : comptes du §3, ni état ni rôle modifiables, limites modifiables ;
  - `last-admin` : refus si l'action laisse **zéro administrateur effectif**. Administrateurs effectifs : comptes
    `active` de rôle `admin` du registre, logins de `CL_AUTH_ADMINS`, et `admin@local` s'il est activé.
- Un changement d'état ou de rôle s'applique **à la requête suivante** : l'instance de l'identité est relâchée et tous
  ses flux `/api/events` sont fermés (`revokeIdentity`). Les capacités suivent le rôle (`v8-regle-unique.md` §1.2).

## 3. Comptes gérés par Helm et compte local (P3)

- Un login de `CL_AUTH_ADMINS` est **admin**, un login de `CL_AUTH_USERS` est **user**. Ils sont **actifs d'office et
  prioritaires sur le registre** : une entrée du registre pour la même identité ne change ni leur état ni leur rôle.
- L'interface ne peut modifier ni leur état ni leur rôle (`code: helm`). Seules leurs limites se règlent, par une
  entrée `managed: helm`.
- Il n'y a **aucun import** des listes dans le registre. Retirer un login d'une liste le renvoie au registre : son
  entrée s'il en a une, sinon il redevient inconnu.
- `admin@local` (`auth.md` §8) est l'identité `local-admin`, admin sur les hôtes admis. Il n'est jamais dans le
  registre, sauf une entrée `managed: local` pour ses limites.
- Rappel (`auth.md` §2, MAJ-5) : les listes portent des **logins**, qui sont renommables ; le registre porte l'**id
  numérique**.

## 4. Décision par requête

Mode `proxy`, toutes routes sauf santé, `/signed-out` et `/too-many`. Les contrôles de source et d'identité de
`auth.md` §2 sont faits avant.

1. `admin@local` admis pour l'hôte → admin.
2. Login dans `CL_AUTH_ADMINS` → admin ; dans `CL_AUTH_USERS` → user.
3. Identité `github-<id>` résolue. Avec le jeton de connexion (`X-Forwarded-Access-Token`, `CL_AUTH_PASS_ACCESS_TOKEN=1`),
   l'identifiant vient de `GET /user` **avec ce jeton** (identité certifiée par GitHub, indépendante du nom ; mémoire
   10 min, clé = empreinte du jeton, un seul appel en vol par jeton) et son login doit être celui annoncé par le proxy,
   puis il est confronté à l'identifiant connu de `users/index.json` :
   - jeton refusé par GitHub (`401`), login différent, ou id différent de l'index (login recyclé) : `401` identité,
     **jamais de repli** (l'attaquant peut provoquer un `401`) ; id différent : login bloqué jusqu'à l'action de
     l'administrateur ;
   - panne de l'API (réseau, `5xx`, quota) : le login a une entrée d'index (un espace à hériter) → `503` « espace
     indisponible » (refus fermé) ; sans entrée → résolution par le nom (rien à hériter) ;
   - sans jeton (drapeau absent) : résolution par le nom (`ghid.go`, cache `users/index.json`, 24 h) — **risque résiduel
     accepté** : un login renommé puis repris peut hériter de l'espace de l'ancien titulaire pendant le cache ;
     activer `CL_AUTH_PASS_ACCESS_TOKEN` le supprime pour le chemin du registre (les logins des listes Helm restent
     résolus par le nom, comme en v7).
   Échec de résolution : `503` « espace indisponible », inchangé.
4. Registre :
   - entrée `active` → rôle de l'entrée ;
   - registre illisible → `503`, `X-Launcher-Refusal: registry`, corps « registre des comptes illisible : contacte
     l'administrateur » ;
   - sinon (inconnu, `pending`, `suspended`, `rejected`, `revoked`) :

| Inscription (`CL_AUTH_REGISTRATION=1`) | Route | Réponse |
|---|---|---|
| ouverte | `GET`/`POST <préfixe>/access-request` | page de demande (§6) |
| ouverte | navigation `GET` (`Sec-Fetch-Mode: navigate` ou `Accept: text/html`) | `303` vers `<préfixe>/access-request` |
| ouverte ou fermée | `/api/*`, `/files/*`, autres | `403`, `X-Launcher-Refusal: account-<état>` (`unknown`, `pending`, `suspended`, `rejected`, `revoked`), corps court |
| fermée | toute route | comme ci-dessus ; `/access-request` → `404` |

- Inscription fermée : oauth2-proxy ne laisse passer que les logins des deux listes (`auth.md` §6). Un compte accepté
  pendant que l'inscription était ouverte ne franchit plus le proxy. Le registre ne sert alors qu'aux limites (§9).
- Refus : agrégés dans l'audit `kind: "deny"` (`auth.md` §5), avec `code` 403 ou 503.

## 5. Méthodes (capacité `server`, R1)

Ajoutées à la liste R1 (`auth.md` §4) : jamais agrégées dans l'audit, ligne d'intention puis de résultat. Hors mode
serveur : `{ok:false, code:"mode"}`. Codes d'erreur communs : `unknown` (identité absente), `transition`, `self`,
`helm`, `last-admin`, `invalid` (argument), `registry`, `busy`, `mode`.

| Méthode | Arguments | Réponse |
|---|---|---|
| `accountList` | `{state?: "all"\|"pending"\|"active"\|"suspended"\|"rejected"\|"revoked"\|"helm"}` | `{accounts: [Account], counts: {pending, active, suspended, rejected, revoked, helm}, registration: bool, allowPrivateGlobal: bool, maxPending, defaults: {maxProjects, maxRunning}, error?}` |
| `accountDecide` | `{id, decision: "accept"\|"reject", role?: "user"\|"admin", limits?: {maxProjects?, maxRunning?}, reason?}` | `{ok, account}` |
| `accountSetRole` | `{id, role}` | `{ok, account}` |
| `accountSetState` | `{id, state: "suspended"\|"active", reason?}` | `{ok, account, stopped?: [Stop]}` (`stopped` à la suspension, §7) |
| `accountRevoke` | `{id, reason?}` | `{ok, account, stopped: [Stop]}` |
| `accountStopProjects` | `{id}` (compte `suspended` ou `revoked`) | `{ok, stopped: [Stop]}` : nouvel essai d'arrêt (§7) |
| `accountForget` | `{id}` (compte `rejected` ou `revoked`) | `{ok}` |
| `accountSetLimits` | `{id, maxProjects?: int\|null, maxRunning?: int\|null}` (`null` = défaut global) | `{ok, account}` ; admis pour `helm`, `local-admin` et soi-même |

| `accountSetAllowPrivate` | `{id, allow: true\|false\|null}` (`null` = suit le réglage global) | `{ok, account}` ; **administrateur seul** (R1), mêmes comptes que `accountSetLimits` ; journal `account.allowPrivate` (acteur, cible, `ancienne → nouvelle`) |

- `Account` : `{id, login, state, role, allowPrivate?: bool, managed?: "helm-admin"|"helm-user"|"local", limits: {maxProjects, maxRunning,
  custom: {maxProjects: bool, maxRunning: bool}}, usage?: {projects, running}, requestedAt?, message?, decidedAt?,
  decidedBy?, decidedByLogin?, reason?, history}`.
  - `usage` est absent s'il n'est pas connu (backends non encore lus).
  - Un compte Helm dont l'id n'est pas encore résolu a `id: ""` : ses limites ne sont pas réglables.
  - `message` et `reason` sont du texte brut, à rendre en `textContent`.
- `Stop` : `{project, backend, ok, err?}` (`project` = nom du projet, forme de `/files` ; `err` court).
- **[REMOVED]** `userList` est remplacée par `accountList`.

## 6. Page `/access-request` (maquette M2 B)

- Servie seulement en mode `proxy` avec `CL_AUTH_REGISTRATION=1`, à une identité GitHub valide et résolue dont le
  compte n'est pas actif. `admin@local`, un login listé ou un compte `active` → `303` vers `/`.
- `GET` : page rendue par le serveur, avec la coque du launcher grisée et une fiche d'état. États : `unknown`
  (formulaire), `pending`, `rejected` (motif), `suspended`, `revoked`, `closed` (plafond atteint).
  - Contenu : login, dates, message et motif échappés (HTML). Jamais de donnée d'un autre compte.
  - CSP `default-src 'self'; style-src 'self'; script-src 'self'`, aucun script inline (le compteur de caractères est
    un fichier statique facultatif). En-têtes de `auth.md` §6.
  - Fichiers statiques de la page : `GET <préfixe>/access-request/access.css` et `access.js` (servis comme la page, aux seuls comptes sans accès ;
    le script n'est inclus que dans l'état `unknown`). Remplace `<préfixe>/access/*` (précision LOT-1.2).
  - Un `POST` hors `application/x-www-form-urlencoded` → `415` ; origine ou `Sec-Fetch-Site` non conformes → `403` (`X-Launcher-Refusal: origin`).
- `POST` (`application/x-www-form-urlencoded`, champ `message`) :
  - contrôles des requêtes d'écriture du mode `none` : `Origin` admise, `Sec-Fetch-Site: same-origin` ;
  - compte inconnu et moins de `CL_AUTH_MAX_PENDING` demandes en attente → entrée `pending` créée, audit
    `account.request`, `303` vers le `GET` ;
  - plafond atteint → rien n'est écrit, état `closed` affiché, audit `account.request` avec `ok: false` et
    `reason: closed` ;
  - autre état → `303` vers le `GET`, rien ne change ;
  - plafonds : 5 `POST` par heure et par login, 30 par minute en tout. Au-delà : `429` (page « trop de demandes »).
- « Vérifier » recharge le `GET`.

## 7. Arrêt des projets à la suspension et à la révocation (P2)

Ordre, pour `accountSetState {state: suspended}`, `accountRevoke` et `accountStopProjects` :

1. Nouvel état écrit dans le registre, puis `revokeIdentity` : l'accès est coupé, quoi qu'il arrive ensuite.
2. Énumération des projets **en marche** de l'identité sur tous ses backends (même définition qu'au §9) : backend de la
   plateforme, backends et pools de l'utilisateur, `host` (session tmux).
3. Arrêt de chacun, comme l'action « Arrêter » de l'interface : k8s `replicas: 0`, docker et podman `stop`, `host` :
   fin de la session tmux. 4 arrêts en parallèle au plus, 60 s par projet.
4. Réponse `stopped: [Stop]`, plus une ligne d'audit `account.stop` par projet.

- Rien n'est supprimé (projets, dossiers, coffre, `users/<identité>/`). Les compagnons de fichiers ne sont pas arrêtés.
- Un échec (backend injoignable, délai) laisse le nouvel état en place. Il est montré à l'admin, qui peut relancer
  `accountStopProjects`.
- Une réactivation ne redémarre aucun projet.

## 8. Audit

Lignes de `audit.jsonl` (format de `auth.md` §5). `method` = action, `target` = identité cible, `reason` = motif
(128 caractères au plus, caractères de contrôle retirés). Le message du demandeur n'est **jamais** écrit dans
l'audit. Aucune de ces lignes n'est agrégée.

| `method` | Auteur (`user`) | Champs en plus |
|---|---|---|
| `account.request` | demandeur (`role: "none"`) | `ok`, `reason: closed` si plafond atteint |
| `account.accept`, `account.reject`, `account.role`, `account.suspend`, `account.reactivate`, `account.revoke`, `account.forget`, `account.limits` | admin | `reason` |
| `account.stop` | admin | `project`, `ok`, `err` |
| `account.login` | (système) | ancien et nouveau login |
| `registry.unreadable` | (système) | cause courte |

## 9. Limites (#246, P4)

- **Qui** : en mode serveur, **tout compte** : utilisateurs, admins du registre, comptes Helm et `local-admin`.
- **Défauts globaux** : `CL_USERS_MAX_PROJECTS` (existant, 1 à 1000, défaut 30) et `CL_USERS_MAX_RUNNING_PROJECTS`
  (nouveau, 1 à 1000, défaut 5). Valeur invalide → refus de démarrer avec un message nommé.
- **Surcharge par compte** : `limits` du registre, réglée à l'acceptation ou par `accountSetLimits`.
- **Projets créés** : projets de l'identité sur **tous** ses backends (plateforme, backends et pools de l'utilisateur,
  `host`), traces « introuvable » exclues.
  - Contrôle à la pré-vérification de la création, puis dans la création sous `lockUserCreate`.
  - Refus : `{ok:false, code:"limit-projects", msg:"limite de projets atteinte (30/30) : supprime un projet ou demande
    à l'administrateur", limit:{used, max}}`.
- **Projets en marche** : un projet compte dès que son conteneur ou son pod est démarré.
  - Compte : k8s `replicas > 0` (démarrage en cours compris), docker et podman `running` ou `restarting`, `host` :
    session tmux présente. Le mode fichiers seul ne compte pas.
  - Contrôle avant tout démarrage : ouverture d'un projet arrêté, `refresh` qui démarre, création (elle démarre un
    conteneur). Ouvrir un projet déjà en marche ne contrôle rien.
  - Le contrôle et le démarrage sont faits sous un **verrou de démarrage par identité**, jusqu'à ce que l'objet soit
    démarré ou en échec.
  - Refus : `{ok:false, code:"limit-running", msg:"limite de projets en marche atteinte (2/2) : arrête un projet",
    limit:{used, max}, running:[{project, backend, since?}]}`.
- Un onglet ouvert (non lecture seule, hors erreur) compte « en marche » même si son conteneur vient de s'arrêter : l'ouverture
  d'un autre projet peut être refusée tant qu'il reste ouvert (le refus le liste, « Arrêter » le ferme).
- **Limite abaissée** sous l'usage : rien n'est arrêté ; les nouveaux démarrages sont refusés jusqu'au retour sous la
  limite.
- **Compteurs** : champ `limits` de l'instantané, `desktop-dispatch.md` v8.1.0. Affichés en tête de l'arbre, orange à
  la limite ; « + Nouveau projet » est grisé quand la limite de projets est atteinte (M3 B).

## 10. Risques résiduels (audit sécurité LOT-1)

- **Saturation de l'inscription** : `CL_AUTH_MAX_PENDING` demandes en attente (sans expiration) ou 30 POST/min de
  nouveaux comptes suffisent à fermer l'inscription aux suivants (disponibilité seulement, aucune fuite ni élévation) :
  l'administrateur rejette ou oublie (`accountForget`) les demandes. Risque accepté ; expiration des demandes = suite.
- **Retard de nouvel essai GitHub** (résolution par le nom) : un flot de logins distincts peut effacer une partie des
  délais mémorisés (purge partielle bornée à 1024 entrées) ; borné par le quota global de 20 appels/min.
- **Jeton CSRF de `/access-request`** : double envoi non signé (cookie + champ), nécessaire seulement pour `Origin: null` ;
  le cas nominal envoie l'origine réelle (`Referrer-Policy: same-origin`). Impact : une demande au nom d'un compte, 5/h.
- La page répond `form-action 'self'; base-uri 'none'` (CSP).

## 10. Réseaux privés par compte (#387, v8.1.1)

- **Option** `allowPrivate` du compte (registre `users/registry.json`, `accounts.<id>.allowPrivate`, booléen) : absente = le compte suit le réglage global.
- **Règle effective** (une seule, simple) : « `users.allowPrivateNetworks` global VRAI **OU** option du compte VRAIE ». Un global vrai reste vrai pour tous ;
  `allowPrivate: false` n'écrase jamais un global vrai.
- **Posée par l'administrateur seul** : méthode R1 `accountSetAllowPrivate` (page Comptes). Un utilisateur ne peut ni se l'attribuer, ni la lire par
  l'API user, ni la porter par son `backends.yaml` (rubrique et champ inconnus : réservés à l'administrateur).
- **Portée** : uniquement les plages privées déjà gouvernées par le réglage global (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`, noms internes). Loopback, link-local,
  métadonnées, multicast et plages réservées restent TOUJOURS refusés. Lue à chaque contrôle (ajout, enregistrement, test, revérification avant chaque appel) :
  la retirer refuse l'appel suivant.
- **Global exposé** : `accountList.allowPrivateGlobal` (racine) = `users.allowPrivateNetworks`. **Message** du refus (identique pour toutes les causes, aucun oracle) : texte uniforme + « sinon voir users.allowPrivateNetworks ou l'option du compte, auprès de l'administrateur ».
- **Journal** : `account.allowPrivate` (acteur, compte, `global|true|false → …`), sans secret.
