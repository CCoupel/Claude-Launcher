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
| 1 | Compte `A` : sélectionner `P`, regarder la carte Milestone | Carte conforme à M1 : milestone en cours, avancement, liste des milestones et des issues (règles du panneau), « relu il y a N » = âge de la donnée retenue | | |
| 2 | Cliquer ⟳ sur `P` (au-delà de 30 s depuis le dernier) | L'étape `github` finit `ok` ; la carte change si le dépôt a changé | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — Carte Milestone en mode poste (launcher natif)

**Execution** : HUMAIN — **Motif** : application native locale hors d'atteinte d'un agent + jugement visuel — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Lancer le launcher natif ; ouvrir `P` ; regarder la carte, la coque tmux (barre de statut) et le badge | Même donnée partout (un seul fichier brut par dépôt dans `claude-launcher-cache/`), carte conforme à M1 | | |
| 2 | Vérifier qu'aucun appel GitHub supplémentaire n'est fait par la coque ou le badge (fichier partagé relu) | Un seul relevé par dépôt dans la fenêtre de fraîcheur | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 3 — Fichier du panneau valide : repris par la carte de ce compte seulement (critique)

**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté en `A` puis en `B` (deux sessions) ; `kubectl` sur le contexte QUALIF — **Issues** : #446

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Via `kubectl exec`, écrire dans le `.claude` de l'identité `A` un fichier `milestones/<owner>__<repo>.json` valide (`by:"panel"`, `fetched_at` récent, titre de milestone reconnaissable, `repo` = dépôt de `P`) | Fichier écrit | | |
| 2 | Compte `A` : ⟳ ou recharger la carte de `P` | La carte affiche le titre du fichier du panneau, **sans appel GitHub** ; `readAgo` = âge du fichier | | |
| 3 | Compte `B` (même dépôt) : afficher la carte de son projet | `B` ne voit **pas** le titre de `A` (aucune lecture d'un autre compte) | | |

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

## Criteres de Validation

- [ ] Scénarios 1 et 2 PASS (HUMAIN) ; 3, 4, 6 PASS (AGENT) ; 5 vert (AUTO)
- [ ] Isolation des comptes vérifiée (scénarios 3 et 5)
- [ ] Aucune régression de la carte Milestone (règle « en cours = ouvert avec due date » inchangée)

## Notes QA

[Observations]
