# Procedure de Test — Coffre chiffré des jetons (#279)

**Version** : 8.1.0.x — **Date** : 2026-12-13 — **Testeur** : QA puis utilisateur

Référence : `contracts/user-backends.md` §7 « Chiffrement au repos », `contracts/launcher-env.md` (clé maîtresse, `migrate vault`), `contracts/helm-values.md` (Secret `<release>-vault-key`), maquette M6 A (`docs/mockup/v8.1.0/architecture/user_vault__chiffrement.html`).
Tests Go : `ng2/core/vault279_test.go`, `ng2/migrate_vault279_test.go`, `ng2/chart_vault279_test.go`.

> Types : `AUTO` = test Go ; `AGENT` = rejoué par `qa`/`deployer` (kubectl, fichiers, CLI) ; `HUMAIN` = personne indispensable.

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

### Scenario 2 — Secret, montage et fichiers chiffrés sur QUALIF

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #279

**Objectif** : sur QUALIF, la clé existe, est montée en lecture seule, les jetons déjà présents sont chiffrés, kubeconfig et TLS restent en clair. Joué par `qa` ou `deployer` avec `export KUBECONFIG=PRIVATE/QUALIF/kubeconfig` ; **jamais** d'affichage de la clé ni d'un jeton (tester la présence, `head -c 4`, `grep -c`).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `kubectl -n claude-qualif get secret claude-qualif-vault-key -o jsonpath='{.metadata.annotations}'` ; `kubectl -n claude-qualif get statefulset claude-qualif -o jsonpath='{.spec.template.spec.containers[?(@.name=="launcher")].volumeMounts}'` | Secret existant (annotation `helm.sh/resource-policy: keep`) ; montage `vault-key` en `readOnly: true` sur `/var/run/claude-launcher/vault`, présent dans le seul conteneur `launcher` | | |
| 2 | `kubectl -n claude-qualif exec claude-qualif-0 -c launcher -- sh -c 'for f in $(find /data -path "*/vault/_claude/token" -o -path "*/vault/_github/token" -o -name approval.key 2>/dev/null); do printf "%s " "$(head -c 4 "$f")"; done'` (chemin racine selon `CL_ROOT_BASE`) | Chaque fichier de la liste fermée commence par `CLV1` ; aucune valeur affichée d'un jeton | | |
| 3 | Même `exec` sur `*/vault/*/kubeconfig` et `ca.pem`, `cert.pem`, `key.pem` : `head -c 4` | **Pas** `CLV1` (en clair, inchangés, P6) | | |
| 4 | `kubectl -n claude-qualif exec claude-qualif-0 -c launcher -- claude-launcher-ng2 migrate --check --root "$CL_ROOT_BASE" --config "$CL_CONFIG_DIR"` | Section « coffre » : `0 en clair`, N chiffré(s), `clé du coffre : trouvée` ; aucune valeur de clé | | |
| 5 | `kubectl -n claude-qualif rollout restart statefulset/claude-qualif`, attendre `rollout status`, relancer l'étape 4 | Même relevé (les jetons restent lisibles : `0 illisible`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Migration d'un jeton existant (arbre factice local)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #279

**Objectif** : un jeton en clair posé comme par la 8.0.0 est chiffré sans perte ; le retour arrière restitue les octets d'origine. Joué par `qa` sur un **arbre factice jetable** (`mktemp -d -p _work/tmp`), jamais un vrai coffre.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Créer `$D/users/github-1/vault/_github/token` (valeur factice, 0600) et `be/kubeconfig` ; `printf '%s\n' "$(head -c 40 /dev/urandom | base64 | tr -dc A-Za-z0-9)" > $D/key` ; `export CL_CONFIG_DIR=$D CL_VAULT_KEY_FILE=$D/key` | Arbre prêt | | |
| 2 | `claude-launcher-ng2 migrate --check --root $D --config $D` | `1 en clair` et l'action « migrate vault --encrypt » | | |
| 3 | `claude-launcher-ng2 migrate vault --encrypt` puis `head -c 4 $D/users/github-1/vault/_github/token` | Code 0 ; `CLV1` ; `be/kubeconfig` inchangé ; marqueur `vault/.encrypted` présent | | |
| 4 | Relancer `migrate vault --encrypt` | Code 0 ; fichier **octet pour octet** identique à l'étape 3 (idempotent) | | |
| 5 | `claude-launcher-ng2 migrate vault --decrypt` | Code 0 ; `_github/token` identique à l'original (`cmp`) ; marqueur retiré | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Clé changée ou absente : refus d'écraser (arbre factice local)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #279

**Objectif** : une clé changée ou absente n'écrase rien et le message est clair. Joué par `qa` sur l'arbre factice du scénario 3 (jeton chiffré).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Chiffrer (scénario 3, étape 3), noter `sha256sum` du fichier, puis remplacer le contenu de `$D/key` par une autre clé valide | — | | |
| 2 | `migrate vault --encrypt` et `migrate vault --decrypt` | Code 1 ; message « illisible (clé du coffre changée…) » ; `sha256sum` du fichier **inchangé** ; aucune valeur de clé ni de jeton dans la sortie | | |
| 3 | `export CL_VAULT_KEY_FILE=$D/absente` puis `migrate vault --encrypt` | Code 1 ; « clé du coffre introuvable » ; `$D/absente` **non créée** ; fichiers inchangés | | |
| 4 | `migrate --check --root $D --config $D` (clé changée) | `1 illisible(s)` et action de ressaisie | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Vrai jeton saisi dans l'interface et sauvegarde de la clé

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #279

**Objectif** : seul ce que personne d'autre ne peut faire : un **vrai** jeton claude (compte réel) saisi dans l'interface reste utilisable, et la clé est sauvegardée hors cluster.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Compte B (ton compte GitHub) : Réglages › Mes paramètres › Connexion claude : saisir ton jeton `claude setup-token` | Statut « jeton enregistré » (date, empreinte), jamais la valeur | | |
| 2 | Redémarrer le launcher (ou laisser l'agent le faire) puis rouvrir la page | Statut toujours « enregistré » sans ressaisie ; la session claude d'un projet factice démarre avec ce jeton | | |
| 3 | Sauvegarder la clé : `kubectl … get secret claude-qualif-vault-key -o jsonpath='{.data.vault-key}' \| base64 -d > PRIVATE/QUALIF/vault-key && chmod 600 PRIVATE/QUALIF/vault-key` (sans l'afficher) | Fichier présent, 0600, ≥ 32 caractères | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénario 1 PASS
- [ ] Secret, montage, jetons `CLV1`, kubeconfig et TLS en clair (2, AGENT)
- [ ] Migration sans perte, relevé juste, retour arrière (3, AGENT)
- [ ] Clé changée ou absente = refus d'écraser et message clair (4, AGENT)
- [ ] Vrai jeton utilisable après redémarrage, clé sauvegardée (5, HUMAIN)
- [ ] Aucune valeur de clé ou de jeton dans une sortie, un journal ou un audit

## Notes QA

[Espace pour observations]
