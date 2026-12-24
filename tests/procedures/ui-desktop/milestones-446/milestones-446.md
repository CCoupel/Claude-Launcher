# Procedure de Test — Carte Milestone sur une source mutualisée (#446)

**Version** : 8.3.0.x (QUALIF) — **Lot** : LOT-4 v8.3.0
**Testeur** : QA / utilisateur

## Prerequis

- [ ] Environnement : QUALIF (`https://coupel.net/claude-qualif/`), mode serveur ; mode poste : launcher natif local (binaire de test)
- [ ] Donnees : un projet `P` dont l'origine est un dépôt GitHub `<owner>/<repo>` avec un milestone « en cours » (ouvert, avec date d'échéance) et des issues ouvertes/fermées
- [ ] Acces : deux comptes UI `A` et `B` (identités distinctes) ; `kubectl` sur le contexte QUALIF pour écrire dans le `.claude` d'une identité
- [ ] Référence : maquette M1 `docs/mockup/v8.3.0/ui/milestone_card__milestones_issues.html` ; contrats `contracts/milestones-cache.md`, `contracts/companion-snapshot.md`
- [ ] Fichier partagé : `$CLAUDE_CONFIG_DIR/claude-launcher-cache/milestones/<owner>__<repo>.json` (`schema:1`, `repo`, `fetched_at`, `by:"launcher"|"panel"`, `milestones`, `issues_open`, `issues_closed_current`, `current`, `labels`, `prs_open`, `release`)

## Scenarios

### Scenario 1 — Carte Milestone en mode serveur, conforme à M1

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison à une maquette) — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Compte `A` : sélectionner `P`, regarder la carte Milestone | Carte conforme à M1 : seuls les milestones **ouverts**, le milestone en cours marqué ⚑ et placé en tête, avancement ; unité en cours (▶), lots à valider (⏸) dépliés d'office ; couleurs des labels de GitHub (repli sur le thème) ; « relu il y a N » = âge de la donnée retenue | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — Carte Milestone en mode poste (launcher natif)

**Execution** : HUMAIN — **Motif** : application native locale hors d'atteinte d'un agent + jugement visuel — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Lancer le launcher natif ; ouvrir `P` ; regarder la carte, la coque tmux (barre de statut) et le badge | Même donnée partout (un seul fichier brut par dépôt dans `claude-launcher-cache/`), carte conforme à M1 | | |
| 2 | Vérifier qu'aucun appel GitHub supplémentaire n'est fait par la coque ou le badge (fichier partagé relu) | Un seul relevé par dépôt dans la fenêtre de fraîcheur | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 3 — Fichier du panneau valide : repris par la carte de ce compte seulement (critique)

**Execution** : HUMAIN — **Motif** : deux comptes GitHub réels connectés (sessions Chrome `A` et `B`) — **Issues** : #446

*Préparation (agent, `kubectl` sur `claude-qualif`, lecture seule)* : localiser le `.claude` des identités `A` et `B` et, après l'étape 1, lire `claude-launcher-cache/milestones/<owner>__<repo>.json` pour vérifier `by:"panel"`, `repo` et `fetched_at`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Compte `A`, dans le panneau Claude du projet `P` : relire les milestones (le panneau écrit le fichier partagé, `by:"panel"`) | Fichier écrit dans le `.claude` de `A` (vérifié par l'agent) | | |
| 2 | Compte `A` : recharger la carte Milestone de `P` | La carte reprend la valeur du panneau (source « panneau », « relu il y a N » = âge du fichier), sans nouvel appel GitHub | | |
| 3 | Compte `B` (autre session Chrome, même dépôt) : afficher la carte de son projet | `B` ne voit **pas** la valeur de `A` (aucune lecture d'un autre compte) | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 4 — Fichiers invalides ignorés sans erreur

**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté en `A` ; `kubectl` sur le contexte QUALIF — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Déposer successivement, dans le `.claude` de `A` : JSON corrompu ; `schema` inconnu ; `fetched_at` périmé ; `repo` d'un autre dépôt ; fichier > 1 Mio | Pour chacun : la carte garde la valeur du launcher (relevé GitHub), **aucune erreur** affichée, l'instantané du projet reste sain | | |
| 2 | Retirer le fichier | Retour au comportement normal | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 5 — Deux instances d'un compte : une seule lecture ; deux comptes : isolés

**Execution** : AUTO — **Issues** : #446

Tests `*446*_test.go` (`sharedMilestones` : clé espace + dépôt + empreinte du jeton ; 2 instances d'un compte = 1 appel, 2 comptes = 2 lectures isolées).

### Scenario 6 — Repli `milestones-v2.json` puis effacement

**Execution** : AGENT — **Outils** : shell, fichiers — **Prerequis** : poste de test avec un ancien `milestones-v2.json` — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Placer un `milestones-v2.json` valide, démarrer la version, lire la carte | Lu en repli une seule fois | | |
| 2 | Relancer | `milestones-v2.json` effacé ; la source partagée prend le relais | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 7 — Écart à la maquette M1 : libellés des groupes d'état (décision E3)

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison à une maquette) — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Compte `A` : déplier un milestone dont les issues sont sans phase, fermées et « DONE » | Les groupes s'appellent « **SANS ÉTAT** » (ex-SANS PHASE), « **FERMÉE** » (conservé) et « **DONE** » (groupe distinct de FERMÉE) | | |
| 2 | Comparer à la maquette M1 | **Écart à M1 à valider ou refuser** : M1 dit « SANS ÉTAT » / « DONE » pour ces groupes, l'implémentation garde « FERMÉE » (violet) distinct de « DONE » | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 8 — ⟳ milestones : relecture forcée, valeur gardée en cas d'échec

**Execution** : HUMAIN — **Motif** : jugement visuel et dépôt GitHub réel (renommer un milestone, provoquer un échec) — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Renommer le milestone en cours sur GitHub, puis cliquer ⟳ sur `P` | Le nouveau titre apparaît **sans attendre** le cache de 5 min ; « relu il y a N » repart à zéro | | |
| 2 | Provoquer un échec de relecture (jeton cassé ou réseau coupé, N/T motivé sinon) puis ⟳ | L'étape `github` est en erreur ; la carte garde l'**ancienne valeur et son heure** ; en cas de quota GitHub : « nouvel essai possible vers HH:MM », aucun appel avant | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 9 — Rotation du jeton GitHub

**Execution** : HUMAIN — **Motif** : compte GitHub réel (jeton à renouveler) — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | « Mes paramètres » : remplacer le jeton GitHub de `A` par un autre jeton valide (N/T motivé si impossible) ; recharger la carte de `P` | La carte est relue avec le nouveau jeton ; aucune donnée lue avec l'ancien n'est plus servie | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 10 — Non-régression visible du bandeau ⟳ (LOT-3)

**Execution** : HUMAIN — **Motif** : jugement visuel — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Cliquer ⟳ sur `P` | Étapes dans l'ordre `start, ctr, git, github, resume, claude, display` ; bandeau conservé en cas d'erreur ; bouton ⟳ grisé avec décompte de 30 s ensuite | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scénarios 1, 2, 3, 7, 8, 9, 10 PASS (HUMAIN) ; 4, 6 PASS (AGENT) ; 5 vert (AUTO)
- [ ] Isolation des comptes vérifiée (scénarios 3 et 5)
- [ ] Aucune régression de la carte Milestone (règle « en cours = ouvert avec due date » inchangée)

## Notes QA

[Observations]
