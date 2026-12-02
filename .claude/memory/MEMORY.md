# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.

## Etat courant

- **Version** : **v7.1.0 PUBLIÉE** le 2026-12-01 (PR #323 mergée dans `main` = `b9b51fc`, tag `v7.1.0`, CI de release verte,
  release GitHub publique avec 9 assets, chart OCI 7.1.0, image `v7.1.0@sha256:…`). Milestone v7.1.0 clos (24 fermées).
  Notes de release GitHub = notes auto-générées (pas le CHANGELOG 7.1.0) : à éditer si l'utilisateur valide.
- **PROD : toujours en v7.0.0 (helm rév. 9)**. Aucune mise en production de la 7.1.0 : accord distinct de l'utilisateur,
  après le retour des dépôts Ubuntu (apt HS le 2026-12-01). Rollback prévu : `helm rollback claude-launcher 9 -n claude-ng2`.
- **QUALIF** : `claude-launcher-qualif` en 7.1.0.43 (rév. 98). Binaires de test `build/qualif_v7.1.0/` à nettoyer après PROD.
- **Branche** : `milestone/v7.1.0` conservée jusqu'à accord (non supprimée) ; `main` origin = `b9b51fc`, local en retard.
- **Travail en cours** : aucun. Milestone **v7.1.1** « Validations pods neufs et finitions » (11 issues, non démarré, aucun label
  de phase, sans `due_on`, GATE 2 à faire ; #325 bug carte milestone du launcher ajouté) : #304 (gh), #312 (changement d'image), #309 (cause d'un échec visible sur la ligne du projet arrêté),
  sécurité #313 #314 #315, revue #317 #318 #319 (bloquants avant PROD), #320 (nits et tests à seuils).
  Puis **v8.0.0** « Règle unique et isolation par identité » (11 issues), v8.1.0 (comptes, 7), v8.2.0 (partage, 3).
- **Issues** : fermées à la release (15) : #249 #259 #282 #283 #290 #291 #292 #293 #294 #302 #303 #305 #311 #321 #322.
  Sans milestone : #270 (test instable, PR #273 ouverte, non touchée) et #280.
- **Environnements** : PROD `claude-ng2` (v7.0.0, rév. 9 ; le plan de publication mentionnait la rév. 10, à vérifier) ;
  QUALIF `claude-launcher-qualif` (7.1.0.43, rév. 98) ; accès `https://coupel.net/claude-qualif` (QUALIF) et
  `https://coupel.net/claude` (PROD, sous-chemin P12).
- **Site gh-pages** : pas à jour pour 7.1.0 (maquette à proposer avant publication ; jamais de réseaux sociaux).
- **Template** : synchronisé **v5.17.2** (commit `054986f`, puis fin de session 2026-12-02). Mods redéployés à la sync (PR template #171).
- **Règle milestone « en cours »** : uniquement avec une `due_on`, sans repli par label de phase (panneau template 0.7.1).
  Aucun milestone n'a de `due_on` (v7.1.1, v8.0.0, v8.1.0, v8.2.0 : planifiés). Issue **#325** : `ng2/core/milestone.go`
  (`milestoneState`) garde l'ancien repli → à aligner sur la règle stricte.
- **Branche `fix/tests-attentes-270`** (commit `2a86aa5`, PR #273 ouverte) : conservée, à arbitrer (#270).
- **Git** : `main` local = `054986f`, 1 commit d'avance sur `origin/main`, non poussé (passage par PR `chore/init-sync`,
  `release.merge_mode=pr`). `.claude/settings.json` model sonnet = surcharge voulue (compagnon `teamleader.md`).
- **Hub** : binaires `claude-launcher-ng2` à remplacer après PROD (contrôle SHA256 à faire).

## Decisions de la session (v7.1.0)

- **Image** : pas d'image intégrant les outils (jamais définie). Image **générique**, outils (`tmux`, `git`, `curl`, `gh`)
  installés au démarrage (apt borné, un seul `update`). Aucune recommandation d'image de base dans la doc.
- **Échec d'environnement** (outils manquants, bootstrap refusé, réseau/apt) : projet et objet **conservés, arrêtés** ;
  « Ouvrir » réessaie ; seuls l'annulation et l'échec d'un clone ou d'un `git init` défont (#302).
- **Backend partagé** admin/utilisateur : accepté en 7.1 sous la responsabilité du déclarant ; reprise de propriété refusée
  (I1 #293) ; avertissement nommé (I2 #294). Risque haut accepté (point C) ; isolation par identité en v8 (#316).
- **Incident argv** (`ab6b785`, `5a481d9`, `550e052`) : aucune valeur secrète en argv ; canal unique `source-file` depuis un
  fichier 0600 sur tmpfs. Opération obligatoire après mise à jour : rouvrir les projets (`cl.boot`), recréer les conteneurs
  docker/podman, faire tourner PAT, jeton claude, secrets d'environnement, jeton d'appariement. PROD n'a jamais reçu ces versions.
- **Jeton claude** : `claude setup-token` (format `sk-ant-oat01-…`, ~1 an, régénérer révoque) ; lecture de la consommation par
  en-têtes de limites, cadence ≥ 300 s ; injecté dans toutes les sessions du compte. Un jeton a été **collé dans le chat** pendant
  la séance : **à régénérer par l'utilisateur** (valeur non recopiée ici).
- **gh** : installé après « prêt », journal `gh-install.log`, nouvel essai après 15 min (#292). Le contrat §8 disait 24 h : à corriger.
- **Espaces** : « Mes paramètres » (admin et utilisateur) / « Administration » (admin seul). Pools utilisateur : 10 machines,
  5 pools, volume local à chaque machine (NFS conseillé).
- **Adresse des fichiers** : `/files/<identité>/<catégorie>/<projet>/…` (BREAKING) ; `_admin` pour les admins ; anciennes formes
  en 301 jusqu'à v7.2.0.

## Retex v7.1.0 (leçons)

- **Dépôts Ubuntu lents ou HS** : le bootstrap doit être borné (IPv4, délais 10 s / 120 s, délai global), attente de « prêt »
  jusqu'à 300 s, `gh` après « prêt » en arrière-plan. Les tests du bootstrap doivent utiliser des faux outils, pas le réseau.
- **Tests** : aucun test ne doit atteindre un service externe réel (garde CI `DisableExternalNetworkForTests`). Les serveurs
  tmux de test sont tués et leur socket supprimé ; chemins de socket tmux courts.
- **Commits** : tout changement décidé avec l'utilisateur a son issue **avant** le commit. Ne jamais pousser avant le signal.
  CI verte sur `ubuntu` et `windows` sur le SHA exact avant la PR. Merge et tag sur accord explicite.
- **Tests Windows** : `unixOnly` pour les tests Unix ; pas de `git stash` pour les agents.
- **Docs** : vérifier les contrats et la doc contre le code avant de déclarer un comportement (le contrat §8 gh était périmé).
- **Agents** : `deployer` met à jour labels, milestone et état sans demande ; les ordres longs passent par `_work/tasks/`.

## Décisions de la session (v7.0.0)

Arbitrées par l'utilisateur (`ng2/docs/saas.md` § 5.1 ; plan `plan-v7.0.0` P1–P13) :

- **P1** authentification **activée par défaut** (`auth.enabled: true`) ; `false` permis (réglages en lecture seule, ingress externe refusé).
- **P2** deux rôles : `auth.admins` (admin) et `auth.users` (user).
- **P3** audit : une entrée par appel, méthodes fréquentes agrégées par minute (`audit.jsonl` + sortie du conteneur).
- **P4** R1 recentrée : `admin` = serveur et options globales ; `user` libre sur ses projets et backends ; coffre, clés et
  `known_hosts` = admin en v7.0.0 (« ses secrets » en v7.1.0).
- **P5** pods projets : dossier du projet + `.claude` seulement (`subPath`), pas de coffre ni de jeton ServiceAccount.
- **P6** pods en marche à l'ancien modèle : conservés et signalés (carte, diagnostic) ; recréés à l'arrêt.
- **P7** adresse annoncée aux sessions = hôte externe quand il est activé.
- **P8** GitHub App à **deux URL de retour** (interne et externe), **même application pour QUALIF et PROD**, sous réserve
  que GitHub accepte le `.local` (vérifié en QUALIF).
- **P9–P11** compte local `admin@local` **activé par défaut, hôte interne seul**, jamais sur l'externe (P10) ; mot de passe
  **généré** par le chart (`existingSecret` bcrypt en option).
- **Clés GitHub** : `auth.existingSecret` (recommandé) ou valeurs Helm `auth.github.clientId` / `clientSecret` (dans
  `PRIVATE/<ENV>/values-local.yaml`, jamais commitées ; `helm get values` les affiche). Redémarrage : `rollout restart`
  avec `existingSecret`, automatique avec les valeurs (checksum).
- **Accès public** : par **sous-chemin** `coupel.net/claude-qualif` (QUALIF) et `coupel.net/claude` (PROD). **Risque
  d'origine partagée accepté** (P12) ; sous-domaine dédié recommandé, non retenu. **Pas de HSTS** avec un sous-chemin (P13).
  Cookie externe : `__Secure-cl_auth_ext_<préfixe en tirets>` (QUALIF `__Secure-cl_auth_ext_claude-qualif`, PROD
  `__Secure-cl_auth_ext_claude`), `Path` = le sous-chemin, sans `Domain` ; sans sous-chemin `__Host-_cl_auth_ext`.
- **Login GitHub** : copier **avec sa casse exacte** (`--github-user` sensible à la casse) ; login renommable → le retirer
  avant de renommer ou supprimer le compte.

## Decisions de la session (v6.9.0)

- **#250** : réglage modèle/effort des teammates depuis la carte TEAM (menu natif / `display-menu`), compagnon
  `.claude/agents/<agent>.md`, effet au prochain spawn ; teamleader : compagnon + `.claude/settings.json`.
- Décisions GATE 2 : refus en accès distant ; efforts filtrés par modèle (`core.ModelEfforts`) ; entrée « Défaut (template) ».
- Revue : échappement `#` tmux et verrou des réglages concurrents corrigés. Outil `seed-factice-team.sh`.

## Decisions antérieures (condensées)

- **v6.8.2** : clic souris décalé d'une ligne avec un bandeau (#242) ; `fixScaledMouse()` ; `x/net` v0.57.0 (GO-2026-5026).
- **v6.4.0** « Backends distants » : clés ssh et kubeconfig par backend (#193/#194), NetworkPolicy par défaut (#200).
  Pas d'authentification en cluster (levée en v7.0.0).
- **v6.3.0** : accès web sans jeton en cluster (`web.access: none`) ; contexte k8s ignoré en cluster.
- **v6.2.0** : Ctrl+molette par zone ; `scripts/ci.sh` isole tmux sous `/tmp` ; `config.conf` (jeton GitHub jamais affiché).
- **Interfaces** : fenêtre native et `--web` ne tournent pas dans le même processus ; macOS = coque tmux + navigateur.
- **Outil** `chrome-headless-shell` dans `.claude-launcher/env.yaml`.

## RETEX v7.0.0 — leçons

- **Casse des logins GitHub** : oauth2-proxy compare `--github-user` **en respectant la casse** ; le launcher, lui, ignore
  la casse. Le chart transmet les logins tels que saisis ; une même identité sous deux casses est refusée au rendu (408a7ab).
  Symptôme : « Erreur de connexion », `500`, `missing github user` dans le sidecar.
- **`filepath` vs `path`** sur les chemins de pod (Linux/Windows) : `path` pour les chemins POSIX dans le pod ; CI Windows
  rouge tant que ce n'était pas le cas.
- **Tests instables traités (#270)** : `create214`, clipboard, `move216` ; `TestProxy172StartRefusals` stabilisé.
- **Garde `scripts/ci.sh` fail-closed avec canari** : un contrôle qui ne voit rien doit échouer, pas passer. Limites : ne voit
  pas les formes YAML en flux, ni `.json` / `.md`, ni les fichiers non suivis par git (confort, pas garantie).
- **`git stash` interdit aux agents** (perte de travail des teammates).
- **Plan de test HTML du GATE** : le commander au `test-writer` et l'**ouvrir dans Chrome** avant le GATE (oubli corrigé).
- **Serveur de fichiers** : `_work/test-plan/` renvoie `404` (#271) ; utiliser `_work/mockup/7.0.0/`.
- **Vérifier la méthode de test avant d'accuser** : le `KO` du client-id venait d'un séparateur `&` mal passé, pas de GitHub.

## Points pour la prochaine session

- **GATE 2 v7.1.1** : poser la `due_on` au démarrage du milestone ; corriger #325 dans le même lot.
- **Workflow-state** : 7.1.0 clos (`completed`) après release.
- **Accord PROD** : mise en production de la 7.1.0 (helm `upgrade` par empreinte, chart OCI 7.1.0) attend l'accord
  explicite de l'utilisateur, après le retour des dépôts Ubuntu. Rollback : rév. 9.
- **Notes de la release GitHub 7.1.0** : auto-générées ; y placer le CHANGELOG 7.1.0 si l'utilisateur valide.
- **Site gh-pages et template** : maquette du site 7.1.0 à proposer ; mise à jour du template (version et règles).
- **Nettoyage** : branche `milestone/v7.1.0` (à proposer), binaires `build/qualif_v7.1.0/`, `_work/mockup/` (via `/cleanup`).
- **v7.1.1** : démarrer au GATE 2 ; premier jalon = validations pods neufs (#304 gh, #312 changement d'image).
- **Jeton claude collé en séance** : confirmer avec l'utilisateur qu'il a été régénéré.
- **Ouverts hérités** : #270 (test instable, PR #273), #280 ; formes YAML exotiques non couvertes par la garde `ci.sh` ;
  `gitleaks` absent (fiche outil à traiter par `infra`).
- **Limites connues** : badge conservé jusqu'à 24 h si claude est mort mais son pane resté ; un outil parallèle terminé
  pendant une permission l'efface ; supprimer `trust.json` lève toutes les approbations.

## Regles critiques

- `Chart.yaml` doit suivre la version du milestone (contrôle automatisé #204 dans `scripts/ci.sh`).
- Tests de refus distant non rejoués sous Windows (leçon v6.9.0) : à rejouer sur l'exe Windows avant de déclarer le refus validé.
- Règles permanentes du projet (tests isolés, milestone non démarré, maquette, README, mesure Windows réelle, issue rouverte,
  concision) : `.claude/agents/context/COMMON.md`.
- Branches : `CLAUDE.md` « Conventions Git » ; fusion vers `main` par PR (`project-config.json` → `release.merge_mode`).
- `git stash` interdit aux agents.

## Corrections de comportement

- Réseaux sociaux : aucun post (`marketing.social` absent de `project-config.json`, opt-in du template).
