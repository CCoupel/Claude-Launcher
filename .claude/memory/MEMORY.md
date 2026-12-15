# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.
> Historique des sessions anterieures : `git log` et `CHANGELOG.md` (sections 7.x et plus anciennes).

## Etat courant

- **Version** : **v8.1.2** publiée 2026-12-15 (PR #403, merge `3fd797ce`, tag `v8.1.2`). Branche de travail : `main`.
  Aucune branche `milestone/*` active.
- **Publiés cette session** : v8.1.0 (2026-12-14, PR #386) ; hotfix v8.1.1 (PR #391 : #387 option « réseaux privés » par
  compte, admin seul ; #388 projet qui disparaît (trace dès création, filets mémoire, audit) ; #389 Éditer en YAML ;
  #390 confirmations intégrées) ; hotfix v8.1.2 (PR #403, #392 : l'admin recevait l'état de la coque du hub mêlé à son
  espace sur son flux SSE, arbre qui bagottait ; correctif = snapshot de son espace + champs coque).
- **PROD** : `claude-prod` (release `claude-launcher-prod`, ns `claude-prod`, helm rév. 6) en 8.1.2 ; QUALIF 8.1.2.1
  (rév. 145) ; `claude-ng2` PROD 7.2.0 (rév. 12) inchangée.
- **Tag d'archive** : `archive/copy-project-v8.1.0` (3 commits migrate copy-project jamais publiés, travail abandonné
  par l'utilisateur ; ne rien republier sans issue ni milestone).
- **Issues ouvertes (backlog, sans milestone)** : #382 (flake `TestProj275`) ; #393 (`host` implicite sans garde
  InCluster) ; #394 (`invalidateSoft` remplace `disc` sur échec) ; #395 (journal des durées de sonde) ; #396 (snapshot
  client sans séquence) ; #397 (flake `TestOuvertureRelitLaConfEditeeExterieurement225`, #225 déjà fermée) ; #398
  (rafales `kubectl exec`, ≈1,7/s) ; #399 (sonde k8s implicite du pod) ; #400 (`personalizeState` inerte) ; #401
  (security : term/attention… diffusés aux admins d'une autre identité) ; #402 (data race du registre au démarrage).
- **Autres points consignés (non issues)** : `confirm()` natifs restants (`settings.js` stText/stClose, `app.js` éditeur
  YAML) ; `CompanionAuditHook` jamais posé ; message « verrou tenu ailleurs » trompeur en `EACCES`.
- **Réserves connues** :
  - `migrate --check` répété sur une copie structurelle de PROD seulement (accepté par l'utilisateur) ;
  - audit LOT-1 : 2 constats TOCTOU mineurs, non bloquants (`security-lot1.md`).

## Décisions (stabilisées, voir docs)

- **Règle unique (ADR 0003, `contracts/v8-regle-unique.md`)** : identités `github-<id>`, `local-admin`, `local-<utilisateur>` ;
  admin = identité + capacités ; une instance par identité.
- **Backends option B (décision B1)** : la page Backends admin n'édite que les backends de l'identité ; plus d'éditeur
  plateforme dans l'UI. Régression assumée (`docs/migration-v8.md`).
- **uid 2000** pour toutes les identités en mode serveur ; bascule par Job `chown` idempotent (retour arrière).
- **NetworkPolicy projets** : statique `<release>-projects`, commandée par `networkPolicy.projects.enabled` ; prérequis CNI.
  `allowSameIdentity` : **non implémenté, reporté**.
- **Repli moteur ancien et `_admin` supprimés** ; `/files/_admin/…` → `404`.
- **Réseaux privés** : règle « global OU compte » (`users.allowPrivateNetworks` / `CL_USERS_ALLOW_PRIVATE` ; option
  `allowPrivate` par compte, `contracts/accounts.md` §10). Sur `claude-prod`, le global est posé via `--set` à chaque
  upgrade, pas dans `PRIVATE/PROD2/values-local.yaml` ; QUALIF : global `false` + case par compte.
- **Un hotfix = un problème.** Plus jamais de commit sur une branche après son tag de release.

## Pièges (installation et exploitation)

- Backend k8s d'utilisateur : kubeconfig obligatoire, `namespace` et `pvc` (RWX, créé par l'utilisateur).
- PV MooseFS statique : `storageClassName: ""` + `volumeAttributes.mfsSubDir`.
- GitHub App : permission « Email addresses » en Read-only.
- Dossier de données : propriétaire 1000:1000.
- L'audit est dans `<cache>/audit.jsonl` (pas sur stdout).
- Diagnostic d'une anomalie serveur : onglet Chrome du cluster + setter sur `S.snap` (état SSE).
- `claude-prod` n'a pas de `backends.yaml` plateforme ; le `host` implicite y est injoignable en pod (#393).

## RETEX v8.1.x (leçons)

- **Diagnostic** : l'audit n'allait pas sur stdout ; une mesure directe dans le Chrome du cluster (setter sur `S.snap`)
  a tranché entre course client et source serveur.
- **Hypothèses réfutées en route** (compagnon de fichiers, « host invalide l'arbre », course client) : mesurer avant de corriger.
- **Cause** : le flux SSE admin recevait deux sources d'état. La QUALIF ne le montrait pas : l'espace du poste y a des
  projets et un `backends.yaml` plateforme existe.
- **CI** : 2 flakes (#225, #382) et 1 vraie data race (#402) trouvés.
- **Incident** : le `qa` a fait un `git checkout` dans le checkout principal. Règle : worktrees détachés isolés.
- **Erreur de processus** : commits post-release sur `milestone/v8.1.0` (copy-project et CA claude.local). Plus jamais
  de commit après un tag de release.

## A trancher (proposé au teamleader, non migré)

- Process : « un seul ordre actif par agent » et « cas de masquage en contrat » (issus du RETEX v7.2.0) — permanence non confirmée.
- Process : « Ordres croisés après interruption : vérifier la file avant d'envoyer » — pertinence à confirmer.

## Points pour la prochaine session

- Choisir le milestone du backlog ; priorité suggérée : #398, #402, #401, #393.
- Actions utilisateur restantes (v8.1.0) : sauvegarde `PRIVATE/PROD2/vault-key`, snapshot MooseFS, test du refus de bout
  en bout avec un 2e compte GitHub non admin.
- Dédier le backend docker de QUALIF (partagé jusqu'ici, cause de perturbations QA).
