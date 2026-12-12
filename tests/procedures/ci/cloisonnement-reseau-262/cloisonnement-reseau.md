# Procedure de Test — Cloisonnement réseau des pods entre identités (#262)

**Version** : 8.0.x — **Date** : 2026-12-12 — **Testeur** : QA

Référence : `contracts/helm-values.md` §v8.0.0 (`networkPolicy.projects.*`), `contracts/v8-regle-unique.md` §9.
Tests Go : `ng2/chart_networkpolicy262_test.go` (chart, exige `helm`), `ng2/core/netpol262_labels_test.go` (labels de pod).

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`, CNI Cilium : les NetworkPolicy y sont appliquées), version v8.0.x déployée avec `networkPolicy.projects.enabled: true`
- [ ] Donnees : deux identités A et B (comptes GitHub de test) avec un projet **factice** ouvert chacune sur le backend de la plateforme ; un second projet ouvert de A
- [ ] Acces : `kubectl -n claude-qualif` (lecture, `exec`), navigateur Chrome. Ne jamais utiliser un vrai projet.

## Scenarios

### Scenario 1 — Labels de pod et politiques du chart (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #262

Tests : `cd ng2 && go test . -run 'Netpol' -count=1 && go test ./core -run Netpol262 -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : politiques `<release>-projects*` en Ingress seul, sans règle d'entrée, ne visant jamais le pod du launcher ; désactivables ; Role sans droit `networkpolicies` par défaut, `create`/`delete` seulement avec `allowSameIdentity` ; pod de projet portant `cl.launcher=ng2` et `cl.user=<identité>` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Connexion croisée refusée entre identités, launcher et sondes intacts

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #262

**Objectif** : sur QUALIF, un pod de A ne joint pas un pod de B (ni un autre pod de A) ; le launcher continue de piloter les pods.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `kubectl -n claude-qualif get networkpolicy` et `get pods --show-labels` | Politiques `<release>-projects*` présentes ; chaque pod de projet porte `cl.launcher=ng2` et son `cl.user` (A ≠ B) | | |
| 2 | Relever l'IP du pod de B ; depuis le pod de A : `kubectl exec <pod A> -- sh -c 'timeout 5 bash -c "</dev/tcp/<IP B>/22" ; echo $?'` (ou tout port ouvert du pod B) | Connexion refusée ou expirée (code ≠ 0), jamais établie | | |
| 3 | Même essai depuis le pod de A vers l'autre pod de A | Refusée aussi (défaut `allowSameIdentity: false`) | | |
| 4 | Témoin : depuis le pod de A, joindre un nom ou une IP **extérieurs** (sortie non restreinte) | Réussit : seule l'entrée est cloisonnée | | |
| 5 | Dans l'interface, ouvrir un terminal sur le projet de A, taper une commande | Le terminal répond (l'`exec` passe par l'API, pas par le réseau des pods) ; pods `Ready` (sondes) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Option allowSameIdentity (une politique par identité)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #262

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `helm upgrade` avec `networkPolicy.projects.allowSameIdentity=true` ; `kubectl auth can-i create networkpolicies --as=system:serviceaccount:claude-qualif:<sa>` | `yes` ; sans l'option : `no` | | |
| 2 | Rouvrir les projets de A ; `kubectl get networkpolicy` | Une politique par identité apparaît (admet les pods de même `cl.user`) | | |
| 3 | Pod de A → autre pod de A ; pod de A → pod de B | Premier : accepté ; second : toujours refusé | | |
| 4 | Remettre `allowSameIdentity=false`, `helm upgrade` | Politiques par identité retirées, A → A de nouveau refusé ; Role sans droit `networkpolicies` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Interface inchangée avec le cloisonnement (projets, /files, compagnon)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #262

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Se connecter en A, ouvrir un projet factice, utiliser le terminal, le fermer | Ouverture, terminal et fermeture normaux, sans message réseau | | |
| 2 | Ouvrir `/files/<login A>/<cat>/<projet>/<fichier>` (projet ouvert puis fermé) | Fichier servi dans les deux cas | | |
| 3 | Réglages › Backends : état du compagnon | « en marche » | | |
| 4 | Consulter la console du navigateur | Aucune erreur réseau nouvelle | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Limite documentée : backends déclarés par une identité

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #262

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lire la documentation du chart / guide (NOTES, `values.yaml`, guide d'installation) | Dit clairement que les backends déclarés par une identité sont hors de portée (le launcher n'a pas de droit sur les NetworkPolicy chez eux) et que seul le backend de la plateforme est cloisonné | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Un pod de A ne joint ni un pod de B ni un autre pod de A (défaut) ; la sortie reste libre
- [ ] Le launcher, les sondes, le terminal et `/files` fonctionnent
- [ ] Aucun droit `networkpolicies` sans `allowSameIdentity`

## Notes QA

[Espace pour observations]
