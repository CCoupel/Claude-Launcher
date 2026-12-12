# Memoire projet — Claude-Launcher

> Source de verite unique au demarrage d'une session (/start-session). Mise a jour par /end-session.
> Historique des sessions anterieures : `git log` et `CHANGELOG.md` (sections 7.x et plus anciennes).

## Etat courant

- **Version** : **v8.0.0** « Règle unique et isolation par identité » — milestone livré (publié, CHANGELOG `[8.0.0] — 2026-12-12`).
  GATE 4 validé par l'utilisateur le 2026-12-12. **Pas de déploiement PROD** à ce stade.
- **PROD** : 7.2.0 (helm rév. 12, tag `b82c2041`).
- **Milestone** : aucun milestone actif ; prochain = à planifier (v8.1.0 / v8.2.0 planifiés, sans `due_on`).
- **Actions humaines en attente** (rapportées par le teamleader, non vérifiées par le doc-updater) :
  - snapshot MooseFS avant bascule ;
  - compte système uid 2000 ;
  - remplacement du binaire hub `claude-launcher-ng2` (contrôle SHA256) puis `pkill -f 'claude-launcher-ng2 mirror'` ;
  - fermeture de session PROD.
- **Réserves connues** :
  - `migrate --check` répété sur une copie structurelle de PROD seulement (accepté par l'utilisateur) ; pas de répétition sur la copie réelle (snapshot, `users/`, `backends.yaml`) ;
  - audit LOT-1 : 2 constats TOCTOU mineurs, non bloquants (`security-lot1.md`).
- **Issues / PR** : #262 (NetworkPolicy, `allowSameIdentity` reporté) ; #381 / #382 / #299 / #300 / #295 / #296 / #297 / #298 traités
  dans le milestone (voir CHANGELOG 8.0.0).

## Decisions v8.0.0 (stabilisees, voir docs)

- **Règle unique (ADR 0003, `contracts/v8-regle-unique.md`)** : identités `github-<id>`, `local-admin`, `local-<utilisateur>` ;
  admin = identité + capacités ; une instance par identité.
- **Backends option B (décision B1)** : la page Backends admin n'édite que les backends de l'identité ; plus d'éditeur
  plateforme dans l'UI. Régression assumée (`docs/migration-v8.md`).
- **uid 2000** pour toutes les identités en mode serveur ; bascule par Job `chown` idempotent (retour arrière).
- **NetworkPolicy projets** : statique `<release>-projects`, commandée par `networkPolicy.projects.enabled` ; prérequis CNI.
  `allowSameIdentity` : **non implémenté, reporté**.
- **Repli moteur ancien et `_admin` supprimés** ; `/files/_admin/…` → `404`.

## RETEX v8.0.0 (leçons)

- **Revue LOT-2 KO** : corrigée avant la suite ; la revue a été le point de blocage principal du lot.
- **Flakes CI #382** et **course dans `companion.go`** : corrigées ; les tests de course doivent rester déterministes (pas de `sleep` fixe).
- **QA Chrome** : non pré-jouée ; décision de l'utilisateur.
- **Plan de test GATE 4** : non rempli, mais validé explicitement par l'utilisateur.
- **Répétition de migration** : seulement sur copie structurelle ; à compléter avant toute bascule réelle.

## A trancher (proposé au teamleader, non migré)

- Process : « un seul ordre actif par agent » et « cas de masquage en contrat » (issus du RETEX v7.2.0) — permanence non confirmée.
- Process : « Ordres croisés après interruption : vérifier la file avant d'envoyer » — pertinence à confirmer.

## Points pour la prochaine session

- Confirmer les actions humaines ci-dessus avant toute PROD v8.
- Prévoir la répétition `migrate --check` sur la copie réelle si la bascule est proche.
- Dédier le backend docker de QUALIF (partagé jusqu'ici, cause de perturbations QA en v7.2.0).
