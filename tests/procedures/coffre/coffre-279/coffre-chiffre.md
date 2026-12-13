# Procedure de Test — Coffre chiffré des jetons (#279)

**Version** : 8.1.0.x — **Date** : 2026-12-13 — **Testeur** : QA puis utilisateur

Référence : `contracts/user-backends.md` §7 « Chiffrement au repos », `contracts/launcher-env.md` (clé maîtresse, `migrate vault`), `contracts/helm-values.md` (Secret `<release>-vault-key`), maquette M6 A (`docs/mockup/v8.1.0/architecture/user_vault__chiffrement.html`).
Tests Go : `ng2/core/vault279_test.go`, `ng2/migrate_vault279_test.go`, `ng2/chart_vault279_test.go`.

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`), version 8.1.0.x ; **jetons factices** seulement (jamais le vrai jeton claude ni le vrai PAT de production)
- [ ] Acces : navigateur Chrome connecté en B (compte GitHub de test) ; `kubectl -n claude-qualif` (lecture) pour les scénarios 2 et 3 ; sauvegarde de la clé : `PRIVATE/QUALIF/vault-key` (action humaine déjà faite après le premier déploiement)
- [ ] Ne jamais afficher la valeur de la clé (ni dans un terminal partagé, ni dans un commentaire)

## Scenarios

### Scenario 1 — Chiffrement, clé, migration, retour arrière (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #279

Tests : `cd ng2 && go test ./core -run Vault279 -race -count=1 && go test . -run 'MigrateVault279|ChartVault279' -race -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : format `CLV1` (kid, nonce, AAD, HKDF par identité), nonces distincts, fichier déplacé ou altéré refusé, clair toléré, clé changée = refus d'écraser, `CL_VAULT_KEY_FILE` prioritaire et validée, clé du hub créée une fois hors racine (0700/0600), `migrate vault --encrypt/--decrypt` idempotents, liste fermée seule (kubeconfig et TLS en clair), Secret et montage en lecture seule | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Un jeton saisi dans l'interface est chiffré au repos

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #279

**Objectif** : le jeton saisi dans l'interface reste utilisable et n'est jamais lisible en clair sur le stockage.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `kubectl -n claude-qualif get secret claude-qualif-vault-key` (sans afficher la valeur) puis `kubectl … describe pod` | Le Secret existe ; volume `vault-key` monté en **lecture seule** dans le seul conteneur `launcher` | | |
| 2 | B : Réglages › Mes paramètres › Connexion claude : saisir un jeton **factice** valide en forme | Statut « jeton enregistré » (date, empreinte), jamais la valeur | | |
| 3 | `kubectl -n claude-qualif exec claude-qualif-0 -c launcher -- sh -c 'head -c 4 /data/…/users/<uid>/vault/_claude/token'` | Les 4 premiers octets : `CLV1` ; aucune ligne du fichier ne contient le jeton factice (`grep` sans résultat) | | |
| 4 | Dans le même coffre, vérifier `<backend>/kubeconfig` et `ca.pem` (s'il y en a) | **En clair**, inchangés (P6) | | |
| 5 | Redémarrer le launcher (`kubectl rollout restart statefulset/claude-qualif`) puis rouvrir B | Statut du jeton toujours « enregistré » sans ressaisie | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Migration d'un jeton existant au démarrage (8.0.0 → 8.1.0)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #279

**Objectif** : un jeton posé en clair par la 8.0.0 est chiffré au démarrage sans perte, et le relevé le montre.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sur un coffre factice (copie jetable, jamais celui de B), déposer un jeton en clair `_github/token` (0600) puis démarrer le launcher | Au démarrage, le fichier commence par `CLV1` ; l'audit porte `vault.migrate` avec des **nombres** seulement | | |
| 2 | `claude-launcher-ng2 migrate --check` | Le relevé indique des jetons chiffrés (et 0 en clair) et la clé « trouvée » avec sa source ; **jamais** la valeur de la clé | | |
| 3 | Le jeton est toujours utilisable depuis l'interface (statut « enregistré ») | OK sans ressaisie | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Clé perdue ou changée : refus d'écraser et ressaisie guidée ; retour arrière

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #279

**Objectif** : une clé absente ou changée n'écrase rien, le message est clair et guide la ressaisie ; le retour arrière vers la 8.0.0 fonctionne.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sur un launcher **de test local** (hub Linux, `CL_VAULT_KEY_FILE` non posé), saisir un jeton factice puis remplacer le contenu de `~/.config/claude-launcher-ng2-key/vault.key` par une autre clé valide | Le statut du jeton affiche « jeton illisible (clé du coffre changée ou fichier altéré) : ressaisis-le » ; le fichier du jeton n'est **pas modifié** ; aucune nouvelle clé n'est créée | | |
| 2 | Ressaisir le jeton dans l'interface | Enregistré avec la nouvelle clé ; relecture OK | | |
| 3 | Arrêter le launcher puis `claude-launcher-ng2 migrate vault --decrypt` | Les fichiers de la liste redeviennent exactement ceux de la 8.0.0 (clair, 0600) ; un deuxième passage ne change rien ; commande refusée launcher en marche | | |
| 4 | Texte du message d'erreur | Lisible, nomme la cause, sans valeur de clé ni de jeton | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénario 1 PASS
- [ ] Jeton chiffré (`CLV1`), kubeconfig et TLS en clair (2)
- [ ] Migration au démarrage sans perte, relevé juste (3)
- [ ] Clé changée = refus d'écraser et message clair ; retour arrière complet (4)
- [ ] Aucune valeur de clé ou de jeton dans une sortie, un journal ou un audit

## Notes QA

[Espace pour observations]
