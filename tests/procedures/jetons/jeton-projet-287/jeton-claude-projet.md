# Procedure de Test — Jeton claude propre à un projet (#287)

**Version** : 8.1.0.x — **Date** : 2026-12-13 — **Testeur** : QA (agent) puis utilisateur pour la saisie d'un vrai jeton

Référence : `contracts/user-backends.md` §8 « Jeton claude propre à un projet » et §11, maquette M4 A (`docs/mockup/v8.1.0/ui/project_settings__jeton_claude.html`), décision P7.
Tests Go : `ng2/ui/desktop/projclaude287_test.go`.

> Types : `AUTO` = test Go ; `AGENT` = rejoué par `qa`/`deployer` (Chrome, kubectl, fichiers) ; `HUMAIN` = personne indispensable.

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`), version 8.1.0.x ; projets **factices** seulement
- [ ] Acces : session Chrome de B (utilisateur) ; `KUBECONFIG=PRIVATE/QUALIF/kubeconfig` pour le scénario 4 ; jamais d'affichage d'une valeur de jeton ni de clé

## Scenarios

### Scenario 1 — Stockage chiffré, résolution, propagation, isolation, audit (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #287

Tests : `cd ng2 && go test ./ui/desktop -run ProjClaude287 -race -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : jeton chiffré `CLV1` sous `_claude/projects/<pid>/` (pid = SHA-256 tronqué, aucun nom en clair), formes refusées, résolution projet > utilisateur, repli à la suppression, propagation limitée au projet, jeton illisible signalé sans remplacement silencieux, isolation entre identités, suppression avec le projet, audit `claude-project` sans valeur | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — La boîte « Connexion claude » du projet (M4 A), état sans jeton propre

**Validation** : AGENT — **QA Chrome** : oui — **Issues** : #287

**Objectif** : dans Réglages › espace du projet › Exécution, la boîte « Connexion claude » est conforme à la maquette, sans saisir de jeton.

> Rejeu requis depuis f17d691d (correction de deux écarts relevés par la QA agent en 8.1.0.7, déployer d'abord) : la pastille « ◆ sessions claude » (bulle au survol) est dans l'en-tête de la boîte ; pour la source « ton jeton (Mes paramètres) », l'empreinte tronquée et « collé le AAAA-MM-JJ » viennent de `claudeTokenStatus` (le statut du projet ne les expose pas) — jamais la valeur. Si cette lecture échoue, la ligne reste sans détail (accepté).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Session de B sur `https://coupel.net/claude-qualif/` : ouvrir un projet factice, Réglages › (projet) › Exécution | La boîte « Connexion claude » est présente, avec la pastille « sessions claude » | Boîte « Connexion claude » présente dans Réglages › projet `test` › Exécution (QUALIF 8.1.0.7, session ccoupel). **Écart** : pas de pastille « sessions claude » ; en-tête de boîte « claude setup-token · coffre » (capture `_work/test-plan/evidence/287-boite-connexion-claude-projet.jpg`) | OK avec réserve |
| 2 | Lire l'état | « aucun jeton propre : les sessions de ce projet utilisent ton jeton (Mes paramètres) » ; ligne « Jeton utilisé » avec la source et une empreinte tronquée ; ordre « ce projet › ton jeton › poste › aucun » | « aucun jeton propre : les sessions de ce projet utilisent ton jeton (Mes paramètres). » ; « Jeton utilisé » = « ton jeton (Mes paramètres) » (vert) ; ordre affiché « ce projet › ton jeton (Mes paramètres) › poste (identifiants du hub) › aucun ». **Écart** : pas d'empreinte tronquée (affichée seulement pour la source « ce projet », donc sans objet ici) | OK avec réserve |
| 3 | Examiner le champ | Champ masqué (œil), bouton « Enregistrer le jeton » ; aucun réaffichage d'une valeur ; texte « supprimé avec le projet, déplacé avec lui ; stocké chiffré » | Champ `password` (autocomplete off, valeur vide), œil désactivé, bouton « Enregistrer le jeton » ; texte « supprimé avec le projet, déplacé avec lui ; stocké chiffré dans ton coffre (#279) » ; aucune valeur réaffichée | OK |
| 4 | Console du navigateur | Aucune erreur JavaScript ; aucune valeur de jeton dans le DOM ni les requêtes réseau (`projectClaudeTokenStatus`) | Console : aucune erreur ; 8 POST `/api/call` tous 200 ; aucun `sk-ant-oat01-…` dans le DOM (regex sur innerHTML) ; corps réseau non exposés par l'outil, valeur non testable côté requête | OK |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Un VRAI jeton propre au projet

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #287

**Objectif** : seul ce que personne d'autre ne peut faire : coller un vrai jeton (`claude setup-token`, vérifié auprès d'Anthropic) propre à un projet, et vérifier qu'il prime sur le jeton de l'utilisateur.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Dans la boîte du projet factice `p1`, coller un jeton valide → « Enregistrer le jeton » | Enregistré tout de suite (date, empreinte), champ vidé, source « ce projet » ; jamais la valeur | | |
| 2 | Ouvrir une session claude dans `p1` (terminal du projet) | claude est connecté avec **ce** jeton (compte du jeton du projet) | | |
| 3 | Un second projet factice `p2` : même vérification | Source « ton jeton (Mes paramètres) » ; `p2` n'est pas affecté | | |
| 4 | Supprimer le jeton du projet `p1` | Source retombée sur « ton jeton » ; les sessions de `p1` reprennent le jeton de l'utilisateur à leur relance | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Chiffrement, cycle de vie sur QUALIF (après le scénario 3)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #287

**Objectif** : le jeton du projet est chiffré au repos, ne contient aucun nom de projet en clair, et disparaît avec le projet. Joué par `qa`/`deployer` (`KUBECONFIG=PRIVATE/QUALIF/kubeconfig`), jamais d'affichage de valeur. Refaire le scénario 3 étape 1 pour `p1` avant (ou joué juste après lui).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `kubectl -n claude-qualif exec claude-launcher-qualif-0 -c launcher -- sh -c 'find "$CL_ROOT_BASE/.config/claude-launcher-ng2/users" -path "*/vault/_claude/projects/*" -type f | while read f; do printf "%s " "$f"; head -c 4 "$f"; echo; done'` | Fichiers `token` et `meta.json` sous un dossier de 16 caractères hexadécimaux (le `<pid>`) ; chacun commence par `CLV1` ; aucun nom de projet dans les chemins | Aucun dossier `_claude/projects/` : aucun jeton de projet (scénario 3 HUMAIN non joué) ; seuls `users/github-10201362/vault/_claude/{meta.json,token}` (jeton utilisateur) | N/T |
| 2 | `kubectl … exec … -- grep -rl "sk-ant" "$CL_ROOT_BASE/.config/claude-launcher-ng2"` (sans afficher de contenu) | Aucun fichier ne contient `sk-ant` en clair | `grep -rl sk-ant` : `admins/local-admin/vault/_claude/token` (ancien chemin v7, déjà signalé #279), et `config.conf`/`.bak` = simple commentaire d'exemple (`ANTHROPIC_API_KEY=…sk-ant-...`), pas de jeton. Aucun fichier de `users/` en clair | OK avec réserve |
| 3 | Supprimer le projet factice `p1` (assistant « Supprimer », Chrome ou méthode `projectDelete`) puis relancer l'étape 1 | Le dossier `<pid>` de `p1` a disparu ; celui d'un autre projet éventuel est intact | Suppression d'un projet factice : non jouée (aucun jeton de projet à supprimer, action destructive sur QUALIF exclue) | N/T |
| 4 | `kubectl … exec … -- claude-launcher-ng2 migrate --check --root "$CL_ROOT_BASE" --config "$CL_ROOT_BASE/.config/claude-launcher-ng2"` | Les jetons de projet sont comptés avec ceux du coffre (chiffrés, 0 en clair) | `migrate --check` : « 0 en clair, 3 chiffré(s), 0 illisible(s) », clé trouvée ; + alerte `admins/` legacy (local-admin/_claude/meta.json et token en clair, déjà connu) | OK avec réserve |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénario 1 PASS
- [ ] Boîte du projet conforme à M4 A (2, AGENT, QA Chrome)
- [ ] Vrai jeton propre au projet prioritaire, sans effet sur les autres projets (3, HUMAIN)
- [ ] Jeton chiffré, sans nom de projet en clair, supprimé avec le projet (4, AGENT)
- [ ] Aucune valeur de jeton dans une sortie, un journal ou l'audit

## Notes QA

[Espace pour observations]
