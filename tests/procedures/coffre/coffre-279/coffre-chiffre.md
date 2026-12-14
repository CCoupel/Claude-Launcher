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
| 1 | `kubectl -n claude-qualif get secret claude-launcher-qualif-vault-key -o jsonpath='{.metadata.annotations}'` ; `kubectl -n claude-qualif get statefulset claude-launcher-qualif -o jsonpath='{.spec.template.spec.containers[?(@.name=="launcher")].volumeMounts}'` | Secret existant (annotation `helm.sh/resource-policy: keep`) ; montage `vault-key` en `readOnly: true` sur `/var/run/claude-launcher/vault`, présent dans le seul conteneur `launcher` | Secret `claude-launcher-qualif-vault-key` présent (1 clé, 88 car. base64, valeur non lue), annotation `helm.sh/resource-policy: keep` ; montage `vault-key` readOnly sur `/var/run/claude-launcher/vault` dans `launcher` seul (auth-proxy*: aucun). Nom réel : `claude-launcher-qualif-*` (release), pas `claude-qualif-*` | OK |
| 2 | `kubectl -n claude-qualif exec claude-launcher-qualif-0 -c launcher -- sh -c 'for f in $(find /data -path "*/vault/_claude/token" -o -path "*/vault/_github/token" -o -name approval.key 2>/dev/null); do printf "%s " "$(head -c 4 "$f")"; done'` (chemin racine selon `CL_ROOT_BASE`) | Chaque fichier de la liste fermée commence par `CLV1` ; aucune valeur affichée d'un jeton | `users/github-10201362` : `_claude/token` = CLV1, `approval.key` = CLV1. **Écart** : `.config/claude-launcher-ng2/admins/local-admin/vault/_claude/token` (ancien chemin v7, 30/11) commence par `sk-a` = en clair ; hors du coffre `users/` donc non vu par `migrate vault` (il sera chiffré après déplacement `admins/local-admin` → `users/<id>`) | OK avec réserve |
| 3 | Même `exec` sur `*/vault/*/kubeconfig` et `ca.pem`, `cert.pem`, `key.pem` : `head -c 4` | **Pas** `CLV1` (en clair, inchangés, P6) | `users/github-10201362/vault/nouveau-2/kubeconfig` commence par `# Ge` : en clair, inchangé ; pas de `ca/cert/key.pem` présents | OK |
| 4 | `kubectl -n claude-qualif exec claude-launcher-qualif-0 -c launcher -- claude-launcher-ng2 migrate --check --root "$CL_ROOT_BASE" --config "$CL_ROOT_BASE/.config/claude-launcher-ng2"` (`CL_CONFIG_DIR` est vide dans le pod : le `--config` explicite est obligatoire, sinon la section « coffre » est absente) | Section « coffre » : `0 en clair`, N chiffré(s), `clé du coffre : trouvée` ; aucune valeur de clé | `migrate --check --config <racine>/.config/claude-launcher-ng2` : « 0 en clair, 3 chiffré(s), 0 illisible(s) » ; « clé du coffre : trouvée » (sans `--config` correct, `CL_CONFIG_DIR` vide dans le pod : pas de section coffre) | OK |
| 5 | `kubectl -n claude-qualif rollout restart statefulset/claude-launcher-qualif`, attendre `rollout status`, relancer l'étape 4 | Même relevé (les jetons restent lisibles : `0 illisible`) | rollout restart + status OK ; même relevé après redémarrage : 0 en clair, 3 chiffré(s), 0 illisible(s), CLV1 sur `_claude/token` et `approval.key` | OK |
| 6 | Chercher un jeton en clair de l'ancien chemin v7 : `kubectl … exec … -- sh -c 'find "$CL_ROOT_BASE/.config/claude-launcher-ng2/admins" -path "*/vault/*" -type f 2>/dev/null | while read f; do printf "%s " "$f"; head -c 4 "$f"; echo; done'` (début seulement, jamais la valeur) puis relancer `migrate --check` (étape 4) | Un éventuel fichier de `admins/<x>/vault` en clair est **signalé à part** par `migrate --check` (« N fichier(s) du coffre EN CLAIR dans l'ancien chemin v7 admins/ … non lu par la 8.x », action « déplacer vers users/<identité>/vault/ puis migrate vault --encrypt, ou supprimer ») ; il n'est **pas** compté dans « N en clair » ; `migrate vault --encrypt` ne le touche pas et l'avertit sur stderr ; la 8.x ne le lit plus | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Migration d'un jeton existant (arbre factice local)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #279

**Objectif** : un jeton en clair posé comme par la 8.0.0 est chiffré sans perte ; le retour arrière restitue les octets d'origine. Joué par `qa` sur un **arbre factice jetable** (`mktemp -d -p _work/tmp`), jamais un vrai coffre.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Créer `$D/users/github-1/vault/_github/token` (valeur factice, 0600) et `be/kubeconfig` ; `K=$(mktemp -d /tmp/coffre279-XXXX)` puis `printf '%s\n' "$(head -c 40 /dev/urandom | base64 | tr -dc A-Za-z0-9)" > $K/key` ; `export CL_CONFIG_DIR=$D CL_VAULT_KEY_FILE=$K/key` — **la clé sur disque local (`/tmp`), jamais sous `_work/` ni la racine partagée** (MooseFS : le coffre la refuse, « la clé du coffre ne doit pas être sur le stockage partagé ») ; supprimer `$K` en fin de test | Arbre prêt | Arbre factice créé. **Écart procédure** : avec la clé dans `$D/key` (sous `_work/tmp`, MooseFS) le coffre refuse (« la clé du coffre ne doit pas être sur le stockage partagé ») : clé factice placée sur disque local `/tmp` | OK avec réserve |
| 2 | `claude-launcher-ng2 migrate --check --root $D --config $D` | `1 en clair` et l'action « migrate vault --encrypt » | `1 en clair, 0 chiffré` ; action « migrate vault --encrypt » proposée | OK |
| 3 | `claude-launcher-ng2 migrate vault --encrypt` puis `head -c 4 $D/users/github-1/vault/_github/token` | Code 0 ; `CLV1` ; `be/kubeconfig` inchangé ; marqueur `vault/.encrypted` présent | `1 fichier(s) chiffré(s), 0 en échec`, rc 0 ; `CLV1` ; `ghp_FAKE` absent (grep 0) ; kubeconfig identique (cmp) ; `vault/.encrypted` présent | OK |
| 4 | Relancer `migrate vault --encrypt` | Code 0 ; fichier **octet pour octet** identique à l'étape 3 (idempotent) | rc 0 ; sha256 du token identique (`sha256sum -c` OK) | OK |
| 5 | `claude-launcher-ng2 migrate vault --decrypt` | Code 0 ; `_github/token` identique à l'original (`cmp`) ; marqueur retiré | `1 fichier(s) déchiffré(s)`, `cmp` identique à l'original ; marqueur `.encrypted` retiré | OK |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Clé changée ou absente : refus d'écraser (arbre factice local)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #279

**Objectif** : une clé changée ou absente n'écrase rien et le message est clair. Joué par `qa` sur l'arbre factice du scénario 3 (jeton chiffré).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Chiffrer (scénario 3, étape 3), noter `sha256sum` du fichier, puis remplacer le contenu de `$K/key` par une autre clé valide | — | Chiffré, sha256 noté, clé remplacée par une autre clé valide | OK |
| 2 | `migrate vault --encrypt` et `migrate vault --decrypt` | Code 1 ; message « illisible (clé du coffre changée…) » ; `sha256sum` du fichier **inchangé** ; aucune valeur de clé ni de jeton dans la sortie | encrypt et decrypt : rc 1, « jeton illisible (clé du coffre changée ou fichier altéré) : ressaisis-le » ; sha256 inchangé ; aucune clé/jeton affiché | OK |
| 3 | `export CL_VAULT_KEY_FILE=$K/absente` puis `migrate vault --encrypt` | Code 1 ; fichiers inchangés ; `$K/absente` **non créée** ; message nommé « clé du coffre introuvable » (sans chemin) sur un coffre chiffré comme sur un arbre en clair ; « jeton illisible (clé du coffre changée…) » est réservé à une clé **présente mais différente** (étape 2) | clé absente sur coffre chiffré : rc 1, fichier inchangé, `absente` non créée ; message « jeton illisible… » (et non « clé introuvable ») ; « clé du coffre introuvable : <chemin> » s'affiche sur un arbre en clair (encrypt) et dans `migrate --check` | OK avec réserve |
| 4 | `migrate --check --root $D --config $D` (clé changée) | `1 illisible(s)` et action de ressaisie | `0 en clair, 0 chiffré, 1 illisible(s)` + « ressaisir les jetons concernés » | OK |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Vrai jeton saisi dans l'interface et sauvegarde de la clé

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #279

**Objectif** : seul ce que personne d'autre ne peut faire : un **vrai** jeton claude (compte réel) saisi dans l'interface reste utilisable, et la clé est sauvegardée hors cluster.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Compte B (ton compte GitHub) : Réglages › Mes paramètres › Connexion claude : saisir ton jeton `claude setup-token` | Statut « jeton enregistré » (date, empreinte), jamais la valeur | | |
| 2 | Redémarrer le launcher (ou laisser l'agent le faire) puis rouvrir la page | Statut toujours « enregistré » sans ressaisie ; la session claude d'un projet factice démarre avec ce jeton | | |
| 3 | Sauvegarder la clé : `kubectl … get secret claude-launcher-qualif-vault-key -o jsonpath='{.data.vault-key}' \| base64 -d > PRIVATE/QUALIF/vault-key && chmod 600 PRIVATE/QUALIF/vault-key` (sans l'afficher) | Fichier présent, 0600, ≥ 32 caractères | | |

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
