# Procedure de Test — Interface par navigateur (#260) et progression de création (#310)

**Version** : 8.1.0.x — **Date** : 2026-12-13 — **Testeur** : QA (agent)

Référence : `contracts/desktop-dispatch.md` « v8.1.0 — Client = navigateur » (décision P9), `contracts/user-backends.md` §5 bis.
Tests Go : `ng2/ui/desktop/session260_test.go`, `ng2/ui/desktop/create310_test.go`.

> Types : `AUTO` = test Go ; `AGENT` = rejoué par `qa`/`deployer` (Chrome, kubectl) ; `HUMAIN` = personne indispensable (aucun ici).

## Prerequis

- [ ] Environnement : QUALIF (`claude-qualif`), version 8.1.0.x ; projets **factices** seulement (au moins 2 projets ouverts ou connus)
- [ ] Acces : Chrome apparié (session `ccoupel`) ; `KUBECONFIG=PRIVATE/QUALIF/kubeconfig` pour le scénario 4 ; jamais d'affichage de la valeur du cookie

## Scenarios

### Scenario 1 — Cookie, sélection et cartes par client (automatisé)

**Validation** : AUTO — **QA Chrome** : non — **Issues** : #260

Tests : `cd ng2 && go test ./ui/desktop -run 'Client260|Create310' -race -count=1 && GOOS=windows go vet ./...`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes | PASS : cookie `cl_client` (32 hex, HttpOnly, SameSite=Strict, session, Secure/préfixe cohérents), non réémis, valeur mal formée remplacée, aucun cookie sans authentification ; sélection propre à chaque navigateur ; cartes aux seuls flux du client ; cookie d'une autre identité sans effet ; sans cookie, jamais la sélection d'un autre navigateur |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Deux navigateurs, deux sélections (Chrome)

**Validation** : AGENT — **QA Chrome** : oui — **Issues** : #260

**Objectif** : deux navigateurs de la même identité gardent chacun leur projet sélectionné. Deux onglets d'un MÊME Chrome partagent le cookie, donc la sélection (voulu). Il faut donc un second profil/navigateur : s'il n'est pas disponible, marquer **N/T** avec cette raison (le scénario 1 couvre le contrat).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Navigateur A : ouvrir l'interface QUALIF, sélectionner le projet P1 | Carte et équipe de P1 affichées | Un seul navigateur apparié autorisé (d27c7107) ; un second Chrome est connecté (« Browser 2 ») mais hors périmètre de l'ordre : non utilisé | N/T |
| 2 | Navigateur B (autre profil, même identité) : ouvrir l'interface, sélectionner P2 | Carte de P2 ; A reste sur P1 | Idem : pas de second profil utilisable sans contourner la consigne | N/T |
| 3 | Dans A, recharger la page | P1 toujours sélectionné (pas P2) | Idem (dépend de l'étape 2) ; le contrat est couvert par le scénario 1 AUTO (TestClient260SelectionPerBrowser) | N/T |
| 4 | Dans A, ouvrir un second onglet de la même interface | Même sélection que le premier onglet de A (cookie partagé) | Second onglet du même Chrome ouvert sur la même interface : sélection identique au premier (`test`, panneau « ÉTAT · test ») = cookie partagé, comme attendu. Un seul projet de sélection testable sur ce hub (preuve faible) | OK avec réserve |
| 5 | Console et réseau de A | Cookie `cl_client`/`__Host-cl_client`/`__Secure-cl_client` : HttpOnly, Secure, SameSite=Strict (lu via les outils réseau, jamais sa valeur) ; aucune erreur console | Console : aucune erreur. `cl_client` absent de `document.cookie` (cohérent HttpOnly) ; les outils réseau n'exposent pas les en-têtes Set-Cookie : Secure/SameSite non observables ici (couverts par TestClient260CookieAttributes) | N/T partiel |

**Verdict** : [ ] PASS  [ ] FAIL  [ ] N/T

---

### Scenario 3 — Mode token : réutilisation du cookie de session (AGENT)

**Validation** : AGENT — **QA Chrome** : non — **Issues** : #260

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sur un hub en mode `token` (ou `--web` Windows), `curl -si` d'une page authentifiée par jeton | Aucun `Set-Cookie: …cl_client…` (le client dérive de `cl_session`) | Aucun hub en mode token disponible (QUALIF est en mode proxy) | N/T |
| 2 | Même requête en mode proxy (QUALIF) | `Set-Cookie` `cl_client` présent à la première requête authentifiée seulement | En-tête `Set-Cookie` non observable avec les outils Chrome ; un `curl` direct exigerait de forger l'identité du proxy : non fait. Couvert par TestClient260CookieAttributes / NoCookieNeverReadsAnotherSelection | N/T |

**Verdict** : [ ] PASS  [ ] FAIL  [ ] N/T

---

### Scenario 4 — #310 : progression « installation des outils… » pendant la création (QUALIF)

**Validation** : AGENT — **QA Chrome** : oui — **Issues** : #310

**Objectif** : à la création d'un projet factice, l'étape « démarrage » affiche la phase « commun : installation des outils (tmux, git, curl, sudo, gh)… » (et non plus un flux jeté). Le conteneur du backend doit démarrer à froid (outils non installés) pour que la phase soit visible ; sinon noter « phase trop brève » (N/T partiel) et se reporter au test Go `Create310`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Chrome : « + Nouveau projet », projet factice `t310-<n>`, source vide | La progression de création s'affiche avec ses étapes (préparation, démarrage, git init) | « + Nouveau projet », projet brut `t310-1` (catégorie toto, backend nouveau-2) : boîte « Création de t310-1… » avec préparation, création du conteneur, démarrage, git init | OK |
| 2 | Observer l'étape « démarrage » | Texte « commun : installation des outils… » visible pendant l'installation | Étape « démarrage — commun : installation des outils (tmux, git, curl, sudo, gh)… » observée par MutationObserver à ~2 s du début, avec compteur de secondes | OK |
| 3 | Attendre la fin | Toutes les étapes terminées ; onglet ouvert | Création terminée en ~30 s, boîte fermée, `t310-1` ouvert (onglet + claude démarré), aucune étape en erreur | OK |
| 4 | Supprimer le projet factice | Projet retiré ; aucune étape en erreur | Suppression par Réglages › Exécution › « Supprimer le projet » : il a fallu fermer le projet (conteneur arrêté après ~25 s) puis cocher la confirmation et « Je supprime sans vérification » (aucun remote, projet vide). Projet retiré de l'arbre. Dossier conservé (case « supprimer aussi le dossier » non cochée) | OK avec réserve |

**Verdict** : [ ] PASS  [ ] FAIL  [ ] N/T

## Criteres de Validation

- [ ] Scénario 1 vert ; 2 à 4 sans KO (N/T motivé accepté pour 2 et 4)
- [ ] Aucune valeur de cookie affichée

## Notes QA

(à remplir)
