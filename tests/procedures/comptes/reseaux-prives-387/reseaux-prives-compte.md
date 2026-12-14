# Procedure de Test — Option par compte « réseaux privés autorisés » (#387)

**Version** : 8.1.1.x — **Date** : 2026-12-14 — **Testeur** : QA (agent) puis utilisateur pour la page Comptes en admin@local

Référence : issue #387 ; règle effective « global (`users.allowPrivateNetworks`) OU option du compte » ; `contracts/accounts.md`, `contracts/user-backends.md` §3.
Tests Go : `ng2/ui/desktop/allowprivate387_test.go`.

> Types : `AUTO` = test Go ; `AGENT` = rejoué par `qa`/`deployer` (Chrome, kubectl) ; `HUMAIN` = personne indispensable.

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`), version 8.1.1.x, `users.allowPrivateNetworks` = **false** ; projets/backends **factices** seulement
- [ ] Acces : B (compte GitHub non admin) sur `https://coupel.net/claude-qualif/` ; A = `admin@local` sur `https://launcher-qualif.local` (mot de passe = Secret `local-admin`, saisi par l'utilisateur seul) ; `KUBECONFIG=PRIVATE/QUALIF/kubeconfig` pour le scénario 4
- [ ] Adresse de test : un hôte privé factice (ex. `tcp://10.0.0.5:2376`) — jamais joint, seule la validation est exercée

## Scenarios

### Scenario 1 — Règle effective, refus, droits, audit (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #387

Tests : `cd ng2 && go test ./ui/desktop -run AllowPrivate387 -race -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : refus sans option (message citant `users.allowPrivateNetworks` et l'option du compte) ; accepté avec l'option, pour ce compte seulement ; retrait relu à l'appel suivant ; loopback/link-local/métadonnées toujours refusés ; un utilisateur ne peut se l'attribuer (méthode admin, `backends.yaml`) ; global true inchangé (« global OU compte ») ; valeur exposée à l'admin et changement journalisé | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Utilisateur non admin : refus puis message (Chrome)

**Validation** : AGENT — **QA Chrome** : oui — **Issues** : #387

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | B : Réglages › Backends › ajouter un backend docker `tcp://10.0.0.5:2376` | Refus « adresse non autorisée pour un utilisateur … » ; le message cite `users.allowPrivateNetworks` **et** l'option du compte ; rien d'enregistré | QUALIF en 8.1.0.8 : correctif #387 (8.1.1) non déployé, scénario non jouable. Contrat couvert par TestAllowPrivate387* (refus, message sans oracle) | N/T |
| 2 | B : explorer Réglages et l'espace utilisateur | Aucune case ni aucun réglage « réseaux privés » modifiable par B ; pas de page Comptes | Idem (non déployé) | N/T |
| 3 | Console du navigateur | Aucune erreur JavaScript | Idem (non déployé) | N/T |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Administrateur : case à cocher par compte (admin@local)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #387

**Objectif** : l'administrateur (mot de passe `admin@local`, jugement visuel de la page Comptes identique aux autres colonnes) active l'option pour le compte B ; B peut alors ajouter l'adresse privée.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | A : Administration › Comptes, ligne de B | Case/réglage « réseaux privés » par compte, cohérent avec les composants existants (limites, rôle), décoché = « suit le global » | | |
| 2 | A : cocher pour B | Enregistré tout de suite ; la ligne reflète la valeur après rechargement | | |
| 3 | B : ajouter le backend `tcp://10.0.0.5:2376` (Réglages › Backends) | Accepté (validation d'adresse seule, hôte factice) | | |
| 4 | B : ajouter `tcp://127.0.0.1:2375` et `tcp://169.254.169.254:80` | Toujours refusés | | |
| 5 | A : décocher | B : l'adresse privée est refusée au prochain essai | | |
| 6 | Un second compte (ou la ligne de A) | Non affecté par l'option de B | | |
| 7 | **Restaurer** : option décochée, backend factice retiré | État initial | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Registre et journal sur QUALIF (kubectl)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #387

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Après le scénario 3 : `kubectl -n claude-qualif exec … cat users/registry.json` (champ du compte B, sans autre donnée) | La valeur de l'option figure sur le compte B seul (absente = suit le global) | Dépend du scénario 3 (HUMAIN, non joué) et du déploiement 8.1.1 | N/T |
| 2 | Journal d'audit du launcher | Lignes du changement : qui (admin), compte cible, ancienne et nouvelle valeur ; aucun jeton ni secret | Idem | N/T |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scénario 1 PASS
- [ ] Refus clair pour un non-admin ; message citant les deux réglages (2)
- [ ] Seul l'admin pose l'option ; effet immédiat et réversible ; réservées toujours refusées (3)
- [ ] Registre et journal justes, sans secret (4)

## Notes QA

[Espace pour observations]
