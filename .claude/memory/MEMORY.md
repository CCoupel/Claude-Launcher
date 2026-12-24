# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.
> Historique des sessions anterieures : `git log` et `CHANGELOG.md` (sections 7.x et plus anciennes).

## Etat courant

- **Version** : **v8.3.0** — milestone livré en QUALIF (8.3.0.4), **PROD à venir** dans ce cycle (`deploy-prod: pending`).
  Milestone n°52 (ex-v8.2.5, renommé v8.3.0). Branche de travail : `milestone/v8.3.0` (worktree `.claude/worktrees/v825`).
- **Contenu** : LOT-1 #444 (uid d'exécution), LOT-2 #445 (backends k8s, **BREAKING**), LOT-3 #448 (⟳ relit tout le projet),
  LOT-4 #446 (carte Milestone en arbre, source partagée). Notes : `docs/releases/v8.3.0/release-notes.md`.
- **Environnements** : QUALIF `claude-qualif` en 8.3.0.4 (image `ghcr.io/ccoupel/claude-launcher-qualif:v8.3.0.4`).
  PROD (`claude-prod`) : en 8.2.1, pas encore mise à jour.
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
- `PRIVATE/PROD/kubeconfig` renvoie 403 (mort) ; le kubeconfig QUALIF a été réutilisé avec accord de l'utilisateur.
- ghcr : `qualif-image.yml` refusé (`write_package`) : publication manuelle de l'image avec le PAT, tant que l'accès Actions
  n'est pas donné.

## RETEX v8.3.0 (leçons non migrées)

- **Process CDP** (`A trancher`) : réconcilier la ligne « Validation humaine » du test-writer avec les labels `VALID-HUMAINE`
  avant chaque GATE LOT ; après chaque GATE LOT, CI verte puis fermeture des issues du lot (`close_on: ci`) — oublié pour
  #444, #445 et #448.
- **QA séquentielle** après les correctifs de review : une QA lancée avant les correctifs teste des SHA périmés.
- **Tests** : suite `ui/desktop` sous `-race` > 10 min → `-timeout ≥ 45m` (migré dans `ng2/docs/tests.md`).
- **Test dépendant de l'ordre** : #452 (v8.3.1).

## A trancher (proposé au teamleader, non migré)

- Process : « un seul ordre actif par agent » et « cas de masquage en contrat » (issus du RETEX v7.2.0) — permanence non confirmée.
- Process : « Ordres croisés après interruption : vérifier la file avant d'envoyer » — pertinence à confirmer.
- Règle « tous types, 3 états » (#421, reprise de l'ordre sans précision) — à confirmer ou reformuler.
- CDP (RETEX v8.3.0) : les trois règles de process ci-dessus (validation humaine, fermeture des issues `close_on: ci`,
  QA séquentielle) — cible à décider (template `cdp.template.md` non modifiable directement, ou compagnon).

## Points pour la prochaine session

- **Avant la PROD v8.3.0** : vérifier les backends k8s propres (règle #445) ; l'admin QUALIF à corriger (#453) ; PUBLISH et
  DEPLOY PROD par `deployer` après GATE 4.
- Issues ouvertes pour v8.3.1 : #450 (souris tmux), #451 (modèle/effort par défaut), #452 (test dépendant de l'ordre),
  #453 (backend admin QUALIF refusé).
- Actions utilisateur ouvertes : test de connexion GitHub sur `claude-prod` (#418) ; `ccoupel` admin en QUALIF (podman de
  plateforme) ; binaire hub sur MooseFS à déposer ; suppression du projet de test `toto/qa-v821-tpl` ; migration 7.2 → 8.x
  par l'utilisateur.
- Dédier le backend docker de QUALIF (partagé jusqu'ici, cause de perturbations QA).
- Proposition au template `milestone-panel` (`contracts/milestones-cache.md` §9) : à adopter pour activer le fichier du panneau.
