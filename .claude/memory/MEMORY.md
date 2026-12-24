# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.
> Historique des sessions anterieures : `git log` et `CHANGELOG.md` (sections 7.x et plus anciennes).

## Etat courant

- **Version** : **v8.3.0 en PROD le 2026-12-24** — tag `v8.3.0`, PR #454 (merge `f699fddb`), CI release 51594477912,
  image `ghcr.io/ccoupel/claude-launcher:v8.3.0@sha256:cbb0c719…`. Milestone n°52 (ex-v8.2.5) fermé. Notes :
  `docs/releases/v8.3.0/release-notes.md` (date « à publier » à corriger en 2026-12-24 — voir points suivants).
- **Contenu** : LOT-1 #444 (uid d'exécution), LOT-2 #445 (backends k8s, **BREAKING**), LOT-3 #448 (⟳ relit tout le projet),
  LOT-4 #446 (carte Milestone en arbre, source partagée).
- **Environnements** :
  - PROD (`claude-prod`) : release `claude-launcher-prod` rév. 11 (rollback : `helm -n claude-prod rollback claude-launcher-prod 10`).
  - QUALIF (`claude-qualif`) : 8.3.0.4, helm rév. ≥ 167. Volume déplacé `/share/MFS/ROOT/CLAUDE-QUALIF` → `/share/MFS/ROOT/CLAUDE/QUALIF`
    (PV `claude-qualif-pv-2` Retain ; ancien PV `claude-qualif-pv` Released, conservé ; PR #456). 26 états de session
    d'anciens tests supprimés (sauvegarde `PRIVATE/QUALIF/backup-pre-volume-move/state-26.tar`).
- **Site gh-pages** : `b1595422` (v8.3.0 + v8.2.3 ; badges vieillis automatiquement).
- **Hors milestone** : partage de projets **abandonné** — #245 #265 #266 fermées (not planned), milestone v8.4.0 fermé.
- **Ancienne prod 7.2 (`claude-ng2`)** : jamais touchée.
- **Tag d'archive** : `archive/copy-project-v8.1.0` (travail abandonné ; ne rien republier sans issue ni milestone).
- **Réserves connues** : `go test ./core` a 2 échecs préexistants (uid 2000 : `TestShadowEntryCreatedWithPasswdEntry333`,
  `TestBootstrapCreatesPasswdGroupEntry330`) ; flakes #382 #397 #409 ; `migrate --check` sur copie PROD seulement (accepté).

## Décisions (stabilisées, voir docs)

- **Règle unique (ADR 0003, `contracts/v8-regle-unique.md`)** : identités `github-<id>`, `local-admin`, `local-<utilisateur>` ;
  admin = identité + capacités ; une instance par identité.
- **Backends option B (décision B1)** : la page Backends admin n'édite que les backends de l'identité ; plus d'éditeur
  plateforme dans l'UI. Régression assumée (`docs/migration-v8.md`).
- **#421 (v8.2.1)** : sonde, bandeau et audit limités aux backends déclarés **et** effectifs pour l'identité. Sans
  `backends.json`, seul `host` est disponible.
- **#445 (v8.3.0)** : backend `k8s` propre = `namespace` **et** `pvc` obligatoires, admin compris ; fichier non conforme refusé
  en bloc (plateforme conservée). Détail : `contracts/user-backends.md` §2, `contracts/CHANGELOG.md`.
- **#448 (v8.3.0)** : ⟳ relit les 8 sources, 30 s minimum par projet, consommation hors ⟳ (`contracts/desktop-dispatch.md`).
- **#446 (v8.3.0)** : milestones partagés par dépôt (`contracts/milestones-cache.md`) ; fichier du panneau repris en mode
  serveur (P5) ; sans effet tant que le template ne l'écrit pas.
- **uid 2000** pour toutes les identités en mode serveur ; bascule par Job `chown` idempotent (retour arrière).
- **NetworkPolicy projets** : statique `<release>-projects`, commandée par `networkPolicy.projects.enabled` ; prérequis CNI.
  `allowSameIdentity` : **non implémenté, reporté**.
- **Repli moteur ancien et `_admin` supprimés** ; `/files/_admin/…` → `404`.
- **Réseaux privés** : règle « global OU compte » (`users.allowPrivateNetworks` / `CL_USERS_ALLOW_PRIVATE` ; option
  `allowPrivate` par compte, `contracts/accounts.md` §10). Sur `claude-prod`, le global est posé via `--set` à chaque
  upgrade, pas dans `PRIVATE/PROD2/values-local.yaml` ; QUALIF : global `false` + case par compte.
- **Un hotfix = un problème.** Plus jamais de commit sur une branche après son tag de release.
- **Validation de lot** : une issue est VALIDE dès que l'utilisateur valide le GATE LOT (toutes les issues du lot).
- **CI** : `scripts/ci.sh` allégé (compilation + livraison, C12) ; la couverture de tests passe par la QA.
- **Secrets** : `deployer` masque désormais les Secrets dans les sorties de diff de manifests (incident v8.2.1 : valeurs
  affichées dans une session ; décision utilisateur : pas de rotation).
- **Règle PRIVATE (2026-12-24)** : élément absent ou inutilisable dans `PRIVATE/<ENV>/` → repli sur `PRIVATE/GLOBAL/`
  (kubeconfig PROD en 403 → `PRIVATE/GLOBAL/` pour `claude-prod` ; `claude-ng2` jamais touché).
- **Procédure PROD (f73a08be)** : alignée sur `claude-prod` / `claude-launcher-prod` ; `version_file` = `.claude/project-config.json` ;
  compagnon `publish.prod.md`.

## Pièges (installation et exploitation)

- Backend k8s d'utilisateur : kubeconfig obligatoire, `namespace` et `pvc` (RWX, créé par l'utilisateur) — règle #445.
- **Backend k8s admin QUALIF sans `pvc`** (il n'a que `volumes`) : refusé par la règle #445 → issue #453 (v8.3.1).
- PV MooseFS statique : `storageClassName: ""` + `volumeAttributes.mfsSubDir`.
- GitHub App : permission « Email addresses » en Read-only.
- Dossier de données : propriétaire 1000:1000.
- L'audit est dans `<cache>/audit.jsonl` (pas sur stdout).
- Diagnostic d'une anomalie serveur : onglet Chrome du cluster + setter sur `S.snap` (état SSE).
- `claude-prod` n'a pas de `backends.yaml` plateforme ; le `host` implicite y est injoignable en pod (#393).
- Deux `backends.json` coexistent (plateforme et identité) : vérifier lequel une lecture concerne avant de conclure.
- `PRIVATE/PROD/kubeconfig` renvoie 403 (mort) ; la PROD utilise `PRIVATE/GLOBAL/` (règle PRIVATE). Le kubeconfig QUALIF
  a été réutilisé avec accord de l'utilisateur.
- ghcr `claude-launcher-qualif` : `qualif-image.yml` refusé (`write_package`) ; publication QUALIF manuelle avec le PAT tant
  que l'accès Actions Write n'est pas donné.

## RETEX v8.3.0 (leçons)

- **Migrées** : règles CDP (validation humaine, fermeture des issues `close_on: ci`, QA après review) dans
  `.claude/agents/cdp.md` ; suite `ui/desktop` `-race` avec `-timeout ≥ 45m` dans `ng2/docs/tests.md`.
- **Test dépendant de l'ordre** : #452 (v8.3.1).

## A trancher (proposé au teamleader, non migré)

- Process : « un seul ordre actif par agent » et « cas de masquage en contrat » (issus du RETEX v7.2.0) — permanence non confirmée.
- Process : « Ordres croisés après interruption : vérifier la file avant d'envoyer » — pertinence à confirmer.
- Règle « tous types, 3 états » (#421, reprise de l'ordre sans précision) — à confirmer ou reformuler.

## Points pour la prochaine session

- **Issues ouvertes v8.3.1** : #439 #440 #450 (souris tmux) #451 (modèle/effort par défaut) #452 (test d'ordre Certify246)
  #453 (backend admin QUALIF sans pvc) #455 (carte Team : double-clic visibilité forcée, icône œil).
- **Dette technique et procédures** :
  - ghcr `claude-launcher-qualif` : donner l'accès Actions Write (publication QUALIF par CI) ;
  - `release.yml` : le job `ng` rejoue vet/test ;
  - noms d'étapes périmés dans `ng2-tests.yml` ;
  - commentaire d'en-tête de `deploy/helm/values-prod.yaml` (mentionne claude-ng2) ;
  - date « à publier » des release notes v8.3.0 (repo + release GitHub) ;
  - ancien PV `claude-qualif-pv` à supprimer un jour ;
  - `settings.json` modèle ≠ `teamleader.md`.
- **Poste de travail** : stash `end-session 2026-12-24` sur `chore/env-json` (env.json en cours, `docs/releases/v8.2.3/`) ;
  fichier `.claude-launcher/env.json.KO` en root:600, non lisible.
- **Actions utilisateur ouvertes** : test de connexion GitHub sur `claude-prod` (#418) ; `ccoupel` admin en QUALIF (podman de
  plateforme) ; binaire hub sur MooseFS à déposer ; suppression du projet de test `toto/qa-v821-tpl` ; migration 7.2 → 8.x
  par l'utilisateur ; corriger le backend k8s admin QUALIF (#453).
- Dédier le backend docker de QUALIF (partagé jusqu'ici, cause de perturbations QA).
- Proposition au template `milestone-panel` (`contracts/milestones-cache.md` §9) : à adopter pour activer le fichier du panneau.
