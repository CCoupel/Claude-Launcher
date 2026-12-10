# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.

## Etat courant

- **Version** : **v7.2.0** (milestone n° 43, « Conteneur compagnon de fichiers ») — QUALIF 7.2.0.7 validée le 2026-12-10,
  GATE 4 « oui » le 2026-12-10 ; **publication PROD à faire** (tag `v7.2.0`, déploiement par `deployer`). Précédemment :
  v7.1.1 en PROD depuis le 2026-12-07 (PR #366, tag `v7.1.1`, helm rév. 11).
- **Rollback PROD** : rév. 11 (7.1.1) à confirmer au déploiement 7.2.0 ; binaire hub `.bak-v7.0.0` (ancien).
- **PROD** : `claude-ng2`, 7.1.1 (rév. 11) jusqu'à la publication 7.2.0. Accès `https://coupel.net/claude` (sous-chemin P12).
- **QUALIF** : `claude-launcher-qualif`, 7.2.0.7. Backend docker « nouveau » **non dédié** (partagé) : à dédier avant tout nouveau cycle de QA.
- **Travail en cours** : RETEX v7.2.0 et finalisation docs (CHANGELOG 2026-12-10, README `VERSION=7.2.0`) commités, rien poussé.
  Hub : après PROD, l'utilisateur relance le hub (`pkill -f 'claude-launcher-ng2 mirror'`, Esc l).
- **Prochain milestone** : v8.0.0 « Règle unique et isolation par identité » (#316 notamment).
- **Issues** : v7.2.0 — #363, #371, #372, #373, #365 (point 24 à confirmer par l'utilisateur), #375 (ouvert : sur-masquage
  ScrubMessage). #367 corrigé en 7.2.0. #270 : PR #273 ouverte, non touchée. #280 hérité.
- **Site gh-pages** : pas à jour pour 7.1.0 (maquette à proposer avant publication ; jamais de réseaux sociaux).
- **Template** : synchronisé **v5.17.2** (commit `054986f`, puis fin de session 2026-12-02). Mods redéployés à la sync (PR template #171).
- **Règle milestone « en cours »** : uniquement avec une `due_on`, sans repli par label de phase (panneau template 0.7.1).
  Aucun milestone n'a de `due_on` (v7.1.1, v8.0.0, v8.1.0, v8.2.0 : planifiés). Issue **#325** : `ng2/core/milestone.go`
  (`milestoneState`) garde l'ancien repli → à aligner sur la règle stricte.
- **Branche `fix/tests-attentes-270`** (commit `2a86aa5`, PR #273 ouverte) : conservée, à arbitrer (#270).
- **Git** : `main` local = `054986f`, 1 commit d'avance sur `origin/main`, non poussé (passage par PR `chore/init-sync`,
  `release.merge_mode=pr`). `.claude/settings.json` model sonnet = surcharge voulue (compagnon `teamleader.md`).
- **Hub** : binaires `claude-launcher-ng2` à remplacer après PROD (contrôle SHA256 à faire).

## Decisions de la session (v7.2.0)

- **Compagnon de fichiers (#363, ADR 0002)** : un conteneur permanent par utilisateur × backend (un par pool) lit et écrit
  les fichiers de tous les projets, ouverts ou fermés (#371, #372). Suppression d'un projet par le compagnon (#373) : objet,
  dossier entier, entrées ; trace reprenable. Mode « fichiers » retiré (#363).
- **Pools : volume partagé exigé (BREAKING)** : repère vérifié depuis chaque machine ; un pool non conforme passe `refused`,
  projets intacts. Inventaire des pools à volume local avant la PROD (README « Passage à la v7.2.0 »).
- **« Voir le backend »** : présélection du backend du projet par nom exact, demande consommée à l'ouverture (#372,
  `contracts/user-backends.md` §6).
- **Repli `/files` (301) retiré en v7.2.0** : décidé tard (commits `b04b48ba`, `e46157d5`). Les anciennes adresses → `404`.
- **Masquage des secrets (#365)** : limites connues au contrat §6 et au README ; le sur-masquage cosmétique est suivi dans #375.

## Retex v7.2.0 (leçons)

- **Masquage des secrets (LOT-3)** : le poste le plus coûteux (une vingtaine de commits de revue et d'audit). Définir les
  cas de masquage comme classes testables dans le contrat, avant le code.
- **CI Windows invisible en local** : `GOOS=windows go vet` + `go test -race -count=1` avant tout DONE (migré dans `ng2/docs/tests.md`).
- **« Voir le backend » corrigé deux fois** (QA Chrome 7.2.0.4 puis 7.2.0.5) : état d'UI partagé entre deux ouvertures ; un test
  de non-report est désormais exigé.
- **Repli `/files` décidé tard** : toute URL publiée doit être tranchée avant le GATE 2, pas après la QA.
- **Correctif 7.2.0.7** et **QUALIF sur un backend docker non dédié** : les résultats QA ont été perturbés par un backend partagé.
- **Ordres croisés après interruption** : un ordre peut arriver à un agent déjà occupé. Vérifier la file avant d'envoyer.
- **Process** (propositions au teamleader, non tranchées) : cas de masquage en contrat ; un seul ordre actif par agent.

## Decisions de la session (v7.1.1)

- **Progression d'ouverture (#335)** : groupes « Commun » / « Projet », compteur par groupe, jamais de n/m mêlé. Bootstrap
  `cl.boot` 6 : paquets + setup communs, puis paquets + setup du projet (changement d'ordre, BREAKING).
- **Backend d'un projet existant non modifiable** (admin comme utilisateur) : pour en changer, nouveau projet puis suppression
  de l'ancien ; pas de transfert de dossier entre backends.
- **Suppression k8s** : le dossier projet est un point de montage (subPath du PVC) ; « dossier supprimé » = dossier **vidé**,
  dossier vide conservé et documenté (#362).
- **Conteneur compagnon (#363, v7.2.0)** : PVC en RWX ; le conteneur du projet écrit le projet, le compagnon écrit la
  configuration. Suppression validée → suppression du StatefulSet → dossier via le compagnon si coché → remontage ou
  suppression du compagnon. #355 différé jusqu'à lui.
- **Validation** : NR complète avant PROD. Règles : verrou LOT-N ; VALID-HUMAINE dès la livraison d'une procédure HUMAIN.
- **Client natif Windows** : `claude-launcher-ng2.exe`, compilé dans l'étape « Build Claude-Launcher-NG2 » de `release.yml`.
- **Site marketing** : non mis à jour (refusé par l'utilisateur).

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
- **Tests instables traités (#270)** : `create214`, clipboard, `move216` ; `TestProxy172StartRefusals` stabilisé.
- **`git stash` interdit aux agents** (perte de travail des teammates).
- **Plan de test HTML du GATE** : le commander au `test-writer` et l'**ouvrir dans Chrome** avant le GATE (oubli corrigé).
- **Serveur de fichiers** : `_work/test-plan/` renvoie `404` (#271) ; utiliser `_work/mockup/7.0.0/`.
- **Vérifier la méthode de test avant d'accuser** : le `KO` du client-id venait d'un séparateur `&` mal passé, pas de GitHub.

## Points pour la prochaine session

- **Publication PROD 7.2.0** : `/publish prod` puis `/deploy prod` (`deployer`) ; tag `v7.2.0` et asset digest par la CI.
  Avant : inventaire des pools à volume local (refusés, BREAKING). Après : `pkill -f 'claude-launcher-ng2 mirror'` sur le hub.
- **Après PROD** : milestone v7.2.0 à clore avec le tag ; site gh-pages 7.2.0 à proposer en maquette (règle feedback) ;
  branche `milestone/v7.2.0` à supprimer plus tard, sur accord.
- **Ouverts** : #365 (point 24 à confirmer par l'utilisateur, issue ouverte) ; #375 (sur-masquage ScrubMessage) ; #275 (flake
  signalé au RETEX, à vérifier) ; #280 hérité ; #270 (PR #273 ouverte, non touchée).
- **Infra** : backend docker « nouveau » de QUALIF non dédié, à dédier ; `gitleaks` absent (fiche outil à traiter par `infra`).
- **Jeton claude collé en séance (v7.1.0)** : confirmer avec l'utilisateur qu'il a été régénéré.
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
