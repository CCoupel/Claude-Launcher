# Procedure de Test — Backend de l'utilisateur injoignable (#259) et documentation du modele SaaS (#249)

**Version** : 7.1.0
**Date** : 2026-12-01
**Testeur** : HUMAIN (utilisateur) — rejouee sur QUALIF
**Contrat** : `contracts/user-backends.md` §10 (etats, `since`, terminaux, alerte de 5 min non masquable, pause, audit), §11 (`backendStates`)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif`, compte utilisateur (non admin) avec un backend de test **coupable** : le dind de test (docker) ET l'API du namespace de test (k8s).
- [ ] Un projet en marche sur chaque backend ; un projet **arrete** et un projet ancien (cree avant le lot).
- [ ] Pour les etats `forbidden` et `degraded` : un kubeconfig dont on peut revoquer le jeton, et un Role dont on peut retirer un verbe (`create statefulsets`) ou un PVC supprimable.
- [ ] Pour le pool : un pool de test de 2 machines (sinon le scenario 8 est N/T).
- [ ] Acces a `audit.jsonl` (admin) pour le scenario 9.

## Scenarios

### Scenario 1 — Backend coupe : `unreachable` apres 3 echecs, « depuis … »

**Validation** : HUMAIN — **Issues** : #259

**Objectif** : l'etat n'apparait qu'apres 3 echecs reseau consecutifs, avec la date du premier echec.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Couper le dind de test (arret du demon ou coupure reseau) et noter l'heure. | Pendant les ~30 premieres secondes l'arbre reste normal (1 puis 2 echecs : pas d'etat). | | |
| 2 | Attendre apres le 3e echec (attente croissante 10 s, 20 s…). | Les projets du backend passent en « ⊘ injoignable depuis HH:MM » (heure du **premier** echec), nom et categorie seulement. | | |
| 3 | Survoler la ligne ; essayer Ouvrir, Fermer, F5 sur ce projet. | Infobulle « backend … injoignable depuis … » ; actions desactivees avec la raison ; Purger disponible. | | |
| 4 | Page Backends : colonne « Etat ». | « injoignable depuis … » pour ce backend ; les autres « ok ». | | |
| 5 | Retablir le dind. | Au premier succes : retour a « ok », lignes normales, sans recharger. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Alerte de 5 minutes non masquable

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Couper le backend ; attendre **5 minutes** apres le premier echec. | Une alerte orange « backend <nom> injoignable depuis 5 min » dans le bandeau. | | |
| 2 | Chercher un ✕ ; essayer Ctrl+U ; recharger (F5). | **Aucun ✕**, Ctrl+U sans effet, l'alerte revient apres F5. | | |
| 3 | Couper un second backend. | Une alerte **par backend**. | | |
| 4 | Retablir un backend. | Son alerte disparait **seule** ; l'autre reste. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — `forbidden` : identifiants a renouveler

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Revoquer le jeton du kubeconfig du backend k8s de test (ou laisser expirer le certificat client). | Des le **premier** sondage (sans attendre 3 echecs) : etat « identifiants a renouveler » + lien vers la fiche du backend. | | |
| 2 | Cliquer le lien. | La fiche du backend s'ouvre (Mes parametres › Backends). | | |
| 3 | Alerte du bandeau. | Alerte immediate, non masquable, « identifiants a renouveler ». | | |
| 4 | Coller un nouveau kubeconfig valide. | Retour a « ok » au sondage suivant ; alerte retiree. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — `degraded` : droit manquant ou PVC absent

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Retirer du Role le verbe `create` sur `statefulsets` (ou supprimer le PVC du backend). | Des le premier sondage : « droits insuffisants : create statefulsets » (ou « PVC <nom> absent »), verbe et ressource **nommes**. | | |
| 2 | Colonne « Etat » et alerte. | Meme texte ; alerte immediate non masquable ; le reste du backend (projets en marche) reste utilisable. | | |
| 3 | Rendre le droit / recreer le PVC. | Retour a « ok ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Mise en pause et reprise

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Backend coupe volontairement : fiche du backend, case « En pause », enregistrer. | Plus de sondage, plus d'alerte (celle de 5 min est retiree), projets « ⏸ en pause ». Rien n'est arrete ni supprime sur le backend. | | |
| 2 | Essayer Ouvrir / F5 sur un projet du backend. | Desactive : « backend en pause : reprends-le dans sa fiche ». | | |
| 3 | Observer l'acces au backend (journal reseau du dind ou de l'API) pendant 2 minutes. | **Aucun appel** du launcher vers ce backend. | | |
| 4 | Decocher « En pause » (backend rallume). | Sondage **immediat** ; retour a « ok ». | | |
| 5 | Audit (admin). | `backend.paused` puis `backend.resumed` pour ce backend. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Terminal ouvert pendant la coupure

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Dans un projet en marche, lancer `sleep 600; echo FINI` ; couper le backend. | Ligne grise « ⊘ backend <nom> injoignable — nouvelle tentative dans N s (session tmux intacte sur le backend) » ; onglet **ouvert**, etat « deconnecte ». | | |
| 2 | Taper dans le terminal. | Saisie refusee avec la raison. | | |
| 3 | Retablir le backend. | Au rythme du sondeur : « ✓ rattache », meme session, la commande `sleep` est toujours la (`echo FINI` apparait a la fin). | | |
| 4 | Recommencer, mais supprimer le conteneur (ou le pod) du projet pendant la coupure puis retablir. | Pas de rattachement : « projet redemarre ou arrete : Ouvrir pour le relancer » ; **aucun demarrage automatique**. | | |
| 5 | Recommencer, puis fermer l'onglet pendant la coupure. | Les tentatives s'arretent (aucune reconnexion apres le retour). | | |
| 6 | Mettre le backend en pause pendant qu'un terminal est deconnecte. | Plus de tentative tant que « En pause ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Ecritures refusees hors ligne, jamais mises en file

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Backend coupe : Reglages du projet, changer la couleur / les options, enregistrer ; creer un projet ; fermer un projet. | Chaque ecriture est **refusee avec la raison** (backend injoignable), rien d'enregistre a moitie. | | |
| 2 | Retablir le backend, attendre 2 minutes. | **Rien** n'est applique tout seul (aucune file) ; refaire l'action fonctionne. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — Pool : machines coupees (si pool de test)

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Couper UNE machine du pool. | Projets de la trace : « injoignable (peut-etre sur m1) » ; pas d'alerte de backend ; une alerte nomme la machine en cause. | | |
| 2 | Couper TOUTES les machines. | Alerte du backend (« injoignable depuis 5 min » apres 5 min). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 9 — Audit sans secret ni message brut

**Validation** : HUMAIN — **Issues** : #259

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Admin : lire `audit.jsonl` apres les scenarios 1 a 5. | `backend.unreachable {backend, state, since}` au passage, `backend.ok {backend, duration}` au retour, `backend.paused` / `backend.resumed`. | | |
| 2 | Chercher dans ces lignes une adresse IP, un jeton, un chemin, un message du moteur. | **Aucun** : noms et etat seulement. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 10 — Relecture de la documentation du modele SaaS (#249)

**Validation** : HUMAIN — **Issues** : #249

**Objectif** : la documentation est le critere de validation de #249 : elle est lue par l'utilisateur.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lire `ng2/docs/saas.md` (reecrit) : modele sans agent, espaces, ce que le launcher garde, cycle de vie d'un projet (dont « injoignable » et la pause), jetons, `/files/<identite>/…`, niveaux de reglage, limites `users.*`, risques acceptes, tableau des versions. | Clair, complet, coherent avec ce qui a ete teste ; aucune erreur factuelle relevee. | | |
| 2 | Lire `ng2/docs/backends-utilisateur.md` : k8s (Role minimale en YAML, PVC RWX), docker (TLS officiel), podman, pools (modele `{}`, volume par machine, NFS), pause, depannage par etat. | Suffisant pour declarer un backend sans aide ; le depannage correspond aux etats du scenario 1 a 4. | | |
| 3 | Lire `kubernetes.md` (forme `/files`, `users.*`, `auth.passAccessToken`, duree de session), `secrets.md` (coffre, canal unique, migration), le paragraphe du `README.md`. | A jour, liens valides. | | |
| 4 | Ouvrir les 4 schemas Mermaid (flux, cycle de vie, niveaux de reglage, circulation des secrets) dans un rendu Markdown. | Les 4 s'affichent et sont exacts. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Etats `unreachable`, `forbidden`, `degraded`, `paused` conformes au contrat §10
- [ ] Alerte de 5 minutes non masquable, retiree seule au retour ou a la pause
- [ ] Terminal : deconnecte puis rattache a la meme session, jamais de demarrage
- [ ] Ecritures hors ligne refusees, jamais mises en file
- [ ] Audit sans secret ni message brut
- [ ] Documentation #249 relue et validee par l'utilisateur
- [ ] Aucune regression sur : diagnostics de l'admin, Purger, projet disparu

## Notes QA

[Espace pour observations]
