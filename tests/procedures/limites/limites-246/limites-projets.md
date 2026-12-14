# Procedure de Test — Limites de projets par compte (#246)

**Version** : 8.1.0.x — **Date** : 2026-12-13 — **Testeur** : QA puis utilisateur

Référence : `contracts/accounts.md` §9, `contracts/desktop-dispatch.md` (« Compteurs `limits` »), maquette `docs/mockup/v8.1.0/ui/project_limits__refus_limites.html` (M3 B).
Tests Go : `ng2/ui/desktop/limits246_test.go`, `access_csp246_test.go`, `ng2/chart_users_projects_test.go`.

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`), version 8.1.0.x ; limites par défaut abaissées pour le test : `users.maxProjects: 3`, `users.maxRunningProjects: 2` (valeurs du chart)
- [ ] Donnees : un compte actif B (compte GitHub de test) avec un backend ; **projets factices** seulement, jamais de vrai projet
- [ ] Acces : navigateur Chrome connecté en B ; session administrateur (`admin@local`, `https://launcher-qualif.local`) pour le scénario 4 ; `kubectl -n claude-qualif` (lecture) pour les scénarios 3 et 4

## Scenarios

### Scenario 1 — Limites, compte sur tous les backends, course, instantané (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #246

Tests : `cd ng2 && go test ./ui/desktop -run 'Limits246|AccessRequest246' -race -count=1 && go test . -run 'ChartUsersProjects|ChartRegistration' -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : bornes projets/en marche (n-1, n, n+1), compte sur tous les backends, refus `limit-projects`/`limit-running` avec liste, surcharge par compte, admins limités, limite abaissée sans arrêt, course de deux ouvertures (une seule réussit), instantané `limits`, CSP `form-action`/`base-uri` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Compteurs de l'arbre et bouton « + Nouveau projet » (M3 B)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #246

**Objectif** : les compteurs sont lisibles, passent en orange à la limite, et la création est grisée sans dialogue quand la limite de projets est atteinte.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Connecté en B sans projet, ouvrir l'arbre | En tête : « projets 0/3 · en marche 0/2 », compteurs en couleur normale ; « + Nouveau projet » actif | | |
| 2 | Créer le projet factice `p1` (il démarre) | Compteurs « projets 1/3 · en marche 1/2 » mis à jour sans rechargement | | |
| 3 | Créer `p2` | « projets 2/3 · en marche 2/2 » ; le compteur « en marche » passe en **orange** | | |
| 4 | Fermer `p2`, créer `p3` | « projets 3/3 · en marche 2/2 » ; le compteur « projets » passe en **orange** ; « + Nouveau projet » **grisé** (infobulle de la limite), aucune boîte de dialogue au clic | | |
| 5 | Supprimer `p3` (ou un projet arrêté) | « projets 2/3 » ; « + Nouveau projet » de nouveau actif | | |
| 6 | Console du navigateur | Aucune erreur JavaScript nouvelle | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Refus « limite de projets en marche » avec la liste et « Arrêter »

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #246

**Objectif** : à la limite des projets en marche, l'ouverture d'un projet arrêté est refusée en une ligne, avec la liste des projets en marche et un bouton « Arrêter » par projet.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | B a 2 projets en marche (`p1`, `p2`) et `p3` arrêté ; ouvrir `p3` | Bandeau de refus d'une ligne « limite de projets en marche atteinte (2/2) : arrête un projet » ; liste `p1`, `p2` avec un bouton « Arrêter » chacun ; **pas de boîte de dialogue** ; `p3` reste arrêté (`kubectl -n claude-qualif get statefulset`) | | |
| 2 | Cliquer « Arrêter » sur `p1` | `p1` s'arrête ; compteurs « en marche 1/2 » ; le bandeau disparaît | | |
| 3 | Rouvrir `p3` | Il démarre normalement ; « en marche 2/2 » | | |
| 4 | Ouvrir `p2` (déjà en marche) | S'ouvre sans contrôle ni refus ; les compteurs ne changent pas | | |
| 5 | Texte du bandeau | Lisible, sans texte technique du moteur ni identifiant interne | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Limites par compte et limite abaissée (administrateur)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #246

**Objectif** : l'administrateur règle les limites d'un compte ; abaisser une limite sous l'usage n'arrête rien ; l'administrateur est lui aussi limité.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Session `admin@local` : Réglages › Administration › Comptes › B › « Limites… », mettre « En marche » à 1 | Enregistré ; ligne de B affiche la limite personnalisée (hors défaut) | | |
| 2 | B avait 2 projets en marche : vérifier `kubectl -n claude-qualif get statefulset` | **Aucun projet arrêté** par l'abaissement ; B voit « en marche 2/1 » en orange | | |
| 3 | B ouvre un projet arrêté | Refusé (limite de projets en marche) tant que B reste au-dessus de la limite | | |
| 4 | B arrête ses deux projets, puis en ouvre un | Accepté (retour sous la limite) | | |
| 5 | Vider le champ « En marche » de B (retour au défaut) | Limite = défaut du chart (2) ; ligne non personnalisée | | |
| 6 | Session `admin@local` : ses propres compteurs en tête de l'arbre | Les compteurs de l'administrateur existent aussi (limites par défaut, `admin@local` compris) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénario 1 PASS
- [ ] Compteurs justes, orange à la limite, création grisée sans dialogue (2)
- [ ] Refus lisible avec la liste et « Arrêter » ; un projet déjà en marche ne compte pas deux fois (3)
- [ ] Limites réglables par compte, abaissement sans arrêt, administrateur limité (4)
- [ ] Aucune régression sur la création et l'ouverture de projets

## Notes QA

[Espace pour observations]
