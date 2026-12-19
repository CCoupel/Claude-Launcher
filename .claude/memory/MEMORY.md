# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.
> Historique des sessions anterieures : `git log` et `CHANGELOG.md` (sections 7.x et plus anciennes).

## Etat courant

- **Version** : **v8.2.1** publiée 2026-12-18 (tag `v8.2.1`, PR #422 squash `eecb5cda`, release GitHub verte ; issues
  #393 #398 #400 #416 #417 #418 #419 #421 fermées ; milestone n°48 clos). Branche de travail : `main`. Aucune branche
  `milestone/*` active (`milestone/v8.2.1` supprimée au release).
- **Déployée sur `claude-prod`** le 2026-12-19 : release `claude-launcher-prod` rév. 8, image `v8.2.1@sha256:cb47fd3c…`,
  `auth.passAccessToken=true`, ~15 s de coupure. QUALIF en 8.2.1.3.
- **Ancienne prod 7.2 (`claude-ng2`)** : jamais touchée.
- **Docs / marketing** : PR #423 (état des environnements, jeton GitHub « expiré sur preuve »), PR #424 (release notes),
  site gh-pages `ee81ec64` (v8.2.1, section feuille de route supprimée, aucun post réseau social).
- **Tag d'archive** : `archive/copy-project-v8.1.0` (travail abandonné ; ne rien republier sans issue ni milestone).
- **Backlog 8.2.2 (candidats, sans milestone)** : `DetectedEngines` (code mort) ; `PlatformBackend` relit le fichier à
  chaque alerte ; #401 (fuite d'état entre identités) ; image docker ≥ git 2.32 pour images custom ; flakes #382 #397 #409 ;
  crash runtime Windows `unsafe.Slice` ; assistant de premier backend ; restauration du scellé non vérifiée par les tests
  de mapping d'image ; H1/H2 jamais joués à la main. Autres issues ouvertes : #394 #395 #396 #399 #402 (état à revérifier).
- **Réserves connues** : `migrate --check` répété sur une copie structurelle de PROD seulement (accepté) ; audit LOT-1 :
  2 constats TOCTOU mineurs, non bloquants.

## Décisions (stabilisées, voir docs)

- **Règle unique (ADR 0003, `contracts/v8-regle-unique.md`)** : identités `github-<id>`, `local-admin`, `local-<utilisateur>` ;
  admin = identité + capacités ; une instance par identité.
- **Backends option B (décision B1)** : la page Backends admin n'édite que les backends de l'identité ; plus d'éditeur
  plateforme dans l'UI. Régression assumée (`docs/migration-v8.md`).
- **#421 (v8.2.1)** : sonde, bandeau et audit limités aux backends déclarés **et** effectifs pour l'identité (tous types
  via `core.BackendTypes`). Sans `backends.json`, seul `host` est disponible (acceptée, documentée).
- **uid 2000** pour toutes les identités en mode serveur ; bascule par Job `chown` idempotent (retour arrière).
- **NetworkPolicy projets** : statique `<release>-projects`, commandée par `networkPolicy.projects.enabled` ; prérequis CNI.
  `allowSameIdentity` : **non implémenté, reporté**.
- **Repli moteur ancien et `_admin` supprimés** ; `/files/_admin/…` → `404`.
- **Réseaux privés** : règle « global OU compte » (`users.allowPrivateNetworks` / `CL_USERS_ALLOW_PRIVATE` ; option
  `allowPrivate` par compte, `contracts/accounts.md` §10). Sur `claude-prod`, le global est posé via `--set` à chaque
  upgrade, pas dans `PRIVATE/PROD2/values-local.yaml` ; QUALIF : global `false` + case par compte.
- **Un hotfix = un problème.** Plus jamais de commit sur une branche après son tag de release.
- **Validation de lot** : une issue est VALIDE dès que l'utilisateur valide le GATE LOT (toutes les issues du lot).
- **CI** : QA et dev reproduisent `scripts/ci.sh` (le package racine n'est couvert que par lui) ; vérifier la CI de
  branche à chaque lot.
- **Secrets** : `deployer` masque désormais les Secrets dans les sorties de diff de manifests (incident v8.2.1 : valeurs
  affichées dans une session ; décision utilisateur : pas de rotation).

## Pièges (installation et exploitation)

- Backend k8s d'utilisateur : kubeconfig obligatoire, `namespace` et `pvc` (RWX, créé par l'utilisateur).
- PV MooseFS statique : `storageClassName: ""` + `volumeAttributes.mfsSubDir`.
- GitHub App : permission « Email addresses » en Read-only.
- Dossier de données : propriétaire 1000:1000.
- L'audit est dans `<cache>/audit.jsonl` (pas sur stdout).
- Diagnostic d'une anomalie serveur : onglet Chrome du cluster + setter sur `S.snap` (état SSE).
- `claude-prod` n'a pas de `backends.yaml` plateforme ; le `host` implicite y est injoignable en pod (#393).
- Deux `backends.json` coexistent (plateforme et identité) : vérifier lequel une lecture concerne avant de conclure.
- `PRIVATE/PROD/kubeconfig` renvoie 403 (mort) ; le kubeconfig QUALIF a été réutilisé avec accord de l'utilisateur.

## RETEX v8.2.1 (leçons)

- Diagnostic : un diagnostic initial a confondu les deux `backends.json` (plateforme et identité) en QUALIF.
- QA : QA Chrome N/T faute de projet template ; 8 scénarios AGENT du LOT-1 jamais joués ; tests sans RED séparé sur
  certains lots ; tests de sonde non discriminants (renforcés partiellement).
- Flakes : Layout153 / Limits246 (#382 #397 #409), préexistants.
- Le changement de comportement « sans backends.json » (#421) est visible à l'installation : documenté, à surveiller.

## RETEX v8.1.x (leçons)

- **Diagnostic** : l'audit n'allait pas sur stdout ; une mesure directe dans le Chrome du cluster (setter sur `S.snap`)
  a tranché entre course client et source serveur.
- **Cause** : le flux SSE admin recevait deux sources d'état. La QUALIF ne le montrait pas : l'espace du poste y a des
  projets et un `backends.yaml` plateforme existe.
- **Incident** : le `qa` a fait un `git checkout` dans le checkout principal. Règle : worktrees détachés isolés.
- **Erreur de processus** : commits post-release sur `milestone/v8.1.0`. Plus jamais de commit après un tag de release.

## A trancher (proposé au teamleader, non migré)

- Process : « un seul ordre actif par agent » et « cas de masquage en contrat » (issus du RETEX v7.2.0) — permanence non confirmée.
- Process : « Ordres croisés après interruption : vérifier la file avant d'envoyer » — pertinence à confirmer.
- Règle « tous types, 3 états » (#421, reprise de l'ordre sans précision) — à confirmer ou reformuler.

## Points pour la prochaine session

- Actions utilisateur ouvertes : test de connexion GitHub sur `claude-prod` (#418) ; backend k8s de `ccoupel/local-admin` à
  compléter (WARN namespace + pvc) ; `ccoupel` admin en QUALIF (podman de plateforme) ; binaire hub sur MooseFS à déposer ;
  suppression du projet de test `toto/qa-v821-tpl` ; migration 7.2 → 8.x par l'utilisateur.
- Choisir le milestone 8.2.2 ; priorité suggérée : #401, PlatformBackend (relecture), flakes.
- Dédier le backend docker de QUALIF (partagé jusqu'ici, cause de perturbations QA).
