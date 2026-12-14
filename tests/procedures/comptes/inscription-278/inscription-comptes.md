# Procedure de Test — Inscription ouverte et gestion des comptes (#278)

**Version** : 8.1.0.x — **Date** : 2026-12-12 — **Testeur** : QA puis utilisateur

Référence : `contracts/accounts.md` §2, §4–§8, `contracts/auth.md` §10, maquettes `docs/mockup/v8.1.0/ui/access_request__demande_acces.html` (M2 B) et `admin_accounts__gestion_comptes.html` (M1 C).
Tests Go : `ng2/ui/desktop/accounts_spec278_web_test.go`, `accounts_spec278_access_test.go`, `accounts_spec261_web_test.go`, `ng2/core/accounts_spec261_test.go`, `ng2/chart_registration_test.go`.

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`), version 8.1.0.x déployée avec `auth.registration.enabled: true` (la GitHub App admet « Any account »)
- [ ] Donnees : un compte administrateur (A, listé dans `auth.admins`), un **second compte GitHub de test** (B, non listé, navigateur ou profil Chrome séparé) ; un projet **factice** pour B. Jamais de vrai projet.
- [ ] Acces : `kubectl -n claude-qualif` (lecture, `get statefulset`), Chrome connecté en A ; un second profil Chrome connecté en B
- [ ] Avertissement : `helm install --dry-run` ou NOTES.txt affiche l'avertissement « inscription ouverte »

## Scenarios

### Scenario 1 — Méthodes account*, page de demande, arrêt des projets (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #278

Tests : `cd ng2 && go test ./core ./ui/desktop -run 'Accounts|AccessRequest|Registry' -race -count=1 && go test . -run ChartRegistration -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : méthodes `account*` refusées à un `user`, transitions et codes d'erreur, `/access-request` (états, plafond, débit, échappement, CSP), arrêt des projets avec échec partiel, audit `account.*` sans le message du demandeur | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Inscription réelle d'un second compte GitHub (demande, attente, acceptation)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #278

**Objectif** : un compte GitHub inconnu atteint la page de demande (jamais le launcher), dépose une demande, l'administrateur l'accepte, l'accès s'ouvre. Le second compte exige une vraie connexion GitHub : le scénario n'est pas jouable par `qa` seule.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Profil Chrome B : ouvrir l'adresse QUALIF du launcher, se connecter avec GitHub en B | Arrivée sur « Accès à ce launcher — sans accès » : login de B affiché, formulaire « Message » (compteur n / 280), bouton « Demander un accès » ; coque du launcher grisée et inactive | | |
| 2 | Saisir un message de plus de 280 caractères | Compteur plafonné à 280, saisie bloquée ou coupée | | |
| 3 | Saisir `<b>test</b> Je rejoins l'équipe` puis « Demander un accès » | Page « Demande envoyée — en attente » : date d'envoi, message **affiché tel quel** (balises visibles en texte, pas de gras) | | |
| 4 | Recharger, puis « Vérifier » | Même page « en attente » ; aucun second formulaire | | |
| 5 | Profil B : tenter d'ouvrir `/api/events` ou `/files/` dans un onglet | Réponse « 403 » (accès refusé), jamais de contenu | | |
| 6 | Profil A : Réglages › Administration › Comptes | Une ligne « en attente » pour B avec son message (bulle ou historique) ; pastille « en attente » dans le rail | | |
| 7 | A : « Accepter… », rôle `user`, valider | B passe `actif` ; décision signée par A | | |
| 8 | B : « Vérifier » / recharger | Le launcher s'ouvre (coque active, sans projet) ; aucune page de demande | | |
| 9 | Contrôler le journal d'audit (`kubectl exec` ou page d'audit si disponible) | Lignes `account.request` (B) puis `account.accept` (A), **sans** le texte du message | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Page Administration › Comptes (tableau, dialogues, comptes Helm)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #278

**Objectif** : l'écran correspond à la maquette M1 C et respecte les décisions P3/P4.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Connecté en A (admin) : Réglages › Administration › Comptes | Tableau unique : colonnes Compte, État, Rôle, Projets, En marche, Demandé, Décidé par/le, Actions ; filtres Tous / En attente / Actifs / Suspendus / Refusés / Révoqués avec compteurs ; « plafond des demandes : n / 20 » | | |
| 2 | Repérer les comptes listés Helm (admins et users du chart) et `admin@local` | Marqués 🔒 « géré par Helm » ; boutons Rôle / Suspendre / Révoquer grisés avec infobulle ; **Limites… actif** | | |
| 3 | Cliquer sur une ligne | Boîte « Historique du compte » : actions, auteur, dates, motif | | |
| 4 | Ligne en attente : « Refuser… » avec un motif, valider | État `refusé` ; boutons « Motif » et « Oublier le refus » ; filtre « Refusés » +1 | | |
| 5 | « Oublier le refus » | La ligne disparaît (compte redevenu inconnu) | | |
| 6 | Compte actif : « Limites… », saisir 3 projets / 1 en marche, puis vider un champ | Valeurs enregistrées ; champ vidé = valeur par défaut globale (« par défaut ») | | |
| 7 | Se désigner soi-même (A) | Ligne « vous » : Rôle / Suspendre / Révoquer grisés ; Limites… actif | | |
| 8 | Seul administrateur actif non Helm (si applicable) : tenter de le suspendre | Bouton grisé, infobulle « Dernier administrateur : nommez d'abord un autre admin » | | |
| 9 | Ouvrir la console du navigateur | Aucune erreur JavaScript ni requête en échec nouvelle | | |
| 10 | Se connecter en compte `user` (Helm `auth.users`) : chercher l'espace Administration › Comptes | Page absente ; aucun appel `account*` n'aboutit | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Suspension d'un compte avec un projet en marche (arrêt automatique, données conservées)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #278

**Objectif** : suspendre ou révoquer coupe l'accès tout de suite et arrête les projets en marche du compte, sans rien supprimer (P2).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Profil B (compte accepté) : ouvrir le projet factice, vérifier que le terminal répond | Projet en marche ; `kubectl -n claude-qualif get statefulset` montre `replicas: 1` pour ce projet | | |
| 2 | Profil A : Comptes › B › « Suspendre… » avec un motif | Boîte de résultat : un projet arrêté `ok` ; état `suspendu` | | |
| 3 | `kubectl -n claude-qualif get statefulset` | Le projet de B est à `replicas: 0` ; PVC et données toujours présents | | |
| 4 | Profil B : recharger la page (flux et terminal ouverts) | Terminal et flux coupés ; page « Compte suspendu » (date, projets arrêtés et conservés) ; aucune action possible | | |
| 5 | A : « Réactiver » | B `actif` ; **aucun projet redémarré** automatiquement ; B retrouve ses projets arrêtés et ses données | | |
| 6 | B : rouvrir le projet | Démarre normalement (fichiers de l'étape 1 présents) | | |
| 7 | A : « Révoquer… » B avec un motif, projet de nouveau en marche | Projet arrêté ; état `révoqué` ; B voit « Accès révoqué » sans possibilité de redemander | | |
| 8 | Si un arrêt échoue (ex. backend hors service, à simuler) | L'état du compte change quand même ; l'échec est listé à A avec « Relancer l'arrêt » | | |
| 9 | A : « Effacer la trace… » de B | B peut refaire une demande (formulaire de nouveau affiché) | | |
| 10 | Audit | `account.suspend`, `account.stop` (une ligne par projet), `account.reactivate`, `account.revoke`, `account.forget` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Plafond de demandes et pages d'état (refusée, suspendue, fermée)

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #278

**Objectif** : les pages d'état de la maquette M2 B (états 3 à 6) s'affichent correctement. Les comptes de test sont posés par l'administrateur QUALIF (`accountDecide`, plafond abaissé à 1 via `auth.registration.maxPending`), ou reproduits avec le profil B.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Plafond à 1 demande en attente ; une demande déjà en attente ; B (compte neuf) ouvre la page | « Demandes fermées — trop de demandes attendent » ; bouton « Réessayer » ; **aucune** entrée créée pour B (liste des comptes inchangée) | | |
| 2 | Compte refusé avec motif | « Demande refusée » + ligne « Motif » ; sans motif : ligne absente ; pas de formulaire | | |
| 3 | Compte suspendu | « Compte suspendu » + date, mention des projets arrêtés et conservés | | |
| 4 | Compte révoqué | « Accès révoqué » + date, aucune nouvelle demande possible | | |
| 5 | Sur chaque page : activer « Se déconnecter » | Retour à la déconnexion GitHub, aucune erreur | | |
| 6 | Console du navigateur de chaque page | Aucune erreur CSP ni script bloqué | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Inscription fermée : un compte non listé n'atteint pas le launcher

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #278

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Redéployer QUALIF avec `auth.registration.enabled: false` (défaut) | `--github-user` présent sur les deux oauth2-proxy (`kubectl get pod -o yaml`) | | |
| 2 | Profil B (non listé) : ouvrir l'adresse du launcher | Refus par oauth2-proxy (« 403 », page de refus), jamais la page de demande ni le launcher | | |
| 3 | B : ouvrir `/access-request` | Refus identique (ou 404) | | |
| 4 | Profil A (admin listé) | Accès normal ; le tableau des Comptes affiche l'inscription comme **fermée** | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénario 1 PASS (tests automatiques)
- [ ] Une inscription réelle aboutit et se journalise sans le message du demandeur (2)
- [ ] Les décisions de l'administrateur s'appliquent à la requête suivante, l'arrêt des projets conserve les données (4)
- [ ] Les pages d'état correspondent à la maquette M2 B ; l'écran Comptes à la maquette M1 C (3, 5)
- [ ] Inscription fermée = comportement 8.0 (6)
- [ ] Aucune régression : accès des comptes listés Helm inchangé

## Notes QA

[Espace pour observations]
