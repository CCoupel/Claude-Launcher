# Procedure de Test — Jeton claude et consommation par les en-tetes de limites (#291, #290)

**Version** : 7.1.0
**Date** : 2026-12-01
**Testeur** : HUMAIN (utilisateur) — rejouee sur QUALIF
**Contrat** : `contracts/user-backends.md` §4 (jeton `setup-token`, lecture par en-tetes `anthropic-ratelimit-unified-*`, cadence, alertes), §7 bis (`USAGE_REFRESH_SEC` ≥ 300 s)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif` (utilisateur) et `https://launcher-qualif.local` (admin@local).
- [ ] Un **vrai jeton** `claude setup-token` (poste de l'utilisateur) ; une **cle API** `sk-ant-api…` (pour le refus, jamais collee dans un commentaire) ; la possibilite de **regenerer** un jeton (ce qui revoque le precedent).
- [ ] Ne jamais coller un jeton, meme tronque, dans ce document.

## Scenarios

### Scenario 1 — Procedure affichee et saisie d'un nouveau jeton

**Validation** : HUMAIN — **Issues** : #291

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes parametres › Launcher › Consommation : lire la boite « Claude ». | Procedure affichee : « Sur ton poste : `claude setup-token`, puis colle le jeton (sk-ant-oat01-…). Il vaut environ 1 an. **Regenerer un jeton revoque le precedent** : colle alors le nouveau ici. » | | |
| 2 | Coller un jeton valide `sk-ant-oat01-…` ; valider. | Enregistre ; **premiere consommation affichee** aussitot dans l'en-tete (Session 5 h et Semaine 7 j). | | |
| 3 | Comparer les pourcentages avec l'affichage de claude (`/usage` dans une session). | Concordance a quelques points pres (meme semaine, meme session). | | |
| 4 | Recharger (F5). | Champ vide, valeur jamais reaffichee ; etat = empreinte + date. Consommation toujours affichee. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Refus d'une cle API et des formes invalides

**Validation** : HUMAIN — **Issues** : #291

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Coller une cle API `sk-ant-api…`. | Refus nomme : « c'est une cle API, pas un jeton `claude setup-token` » ; rien d'enregistre. | | |
| 2 | Coller `abc`, puis un jeton d'un autre prefixe. | Refus : « forme inattendue : attendu sk-ant-oat01-… ». | | |
| 3 | Observer l'etat de la boite apres ces refus. | Inchange (le jeton valide du scenario 1 reste). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Jeton revoque : « a renouveler »

**Validation** : HUMAIN — **Issues** : #291

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sur le poste : `claude setup-token` pour **regenerer** un jeton (revoque l'ancien enregistre dans le launcher). | — | | |
| 2 | Cliquer « Rafraichir » (ou attendre la lecture suivante). | La ligne de connexion devient « jeton claude refuse ou revoque (un nouveau jeton revoque l'ancien) : recree-le avec `claude setup-token` » (rouge) ; la boite affiche « a renouveler ». | | |
| 3 | Attendre 10 minutes. | **Plus aucune lecture** tant qu'un nouveau jeton n'est pas colle (l'etat ne change pas, aucune alerte de plus). | | |
| 4 | Coller le nouveau jeton. | Lecture immediate ; consommation de nouveau affichee ; ligne rouge disparue. | | |
| 5 | Dans un projet ouvert apres ce changement : `claude`. | demarre sans demander `/login` avec le nouveau jeton (nouveaux panes). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Affichage 5 h / 7 j identique admin et utilisateur

**Validation** : HUMAIN — **Issues** : #291, #290

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Utilisateur : en-tete (consommation). | Lignes « Session (5 h) » et « Semaine (7 j) » avec pourcentage, reinitialisation coloree. | | |
| 2 | Admin : coller un jeton dans SA boite (compte admin) ; observer l'en-tete admin. | Memes lignes, meme composant, meme rendu ; source affichee « jeton colle » (plus « identifiants du hub »). | | |
| 3 | Admin : supprimer son jeton. | Retour a la consommation du hub (`/api/oauth/usage`, identifiants du hub, bornee a 60 s) : comme avant le lot. | | |
| 4 | Deux comptes admin (admin@local et un login GitHub admin) avec chacun son jeton. | Chaque compte voit **sa** consommation (coffre par compte). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Barre de consommation, limite atteinte, jeton a renouveler

**Validation** : HUMAIN — **Issues** : #291

**Objectif** : la barre orange/rouge suffit au seuil d'avertissement ; **il n'y a plus d'alerte « seuil d'avertissement »** (contrat f5429b1). Restent l'alerte rouge « limite atteinte » et « jeton a renouveler ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Si un statut `allowed_warning` est observable (consommation elevee) : lire la ligne concernee et survoler la barre. | Barre/ligne en ton **orange** ; infobulle « seuil de 75 % depasse » ; **aucune ligne d'alerte** dans le bandeau (ne pas en attendre une). | | |
| 2 | Si la limite est atteinte (`rejected`) : lire le bandeau et la ligne. | Alerte **rouge** « limite claude atteinte jusqu'a <reinitialisation> » ; ligne en rouge. | | |
| 3 | Jeton revoque (scenario 3) : lire le bandeau et la boite. | « jeton claude refuse ou revoque… » (rouge) ; la boite affiche « a renouveler ». | | |
| 4 | Si ni le seuil ni la limite ne sont observables | **N/T** avec le motif (couvert par les tests automatiques avec faux serveur). | | |

**Verdict** : [ ] PASS  [ ] FAIL

-------|--------|-----------------|----------------|------|
| 1 | Si un statut `allowed_warning` est observable (consommation elevee) : lire le bandeau et la ligne concernee. | Alerte orange « consommation claude : seuil d'avertissement atteint (semaine) » ; ligne en ton orange ; non cliquable. | | |
| 2 | Si la limite est atteinte (`rejected`) : lire le bandeau. | Alerte rouge « limite claude atteinte jusqu'a <reinitialisation> » ; ligne en rouge. | | |
| 3 | Si aucun des deux n'est observable | **N/T** avec le motif (couvert par les tests automatiques avec faux serveur). | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Cadence, « Rafraichir » et cout

**Validation** : HUMAIN — **Issues** : #291

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Launcher › Consommation › « secondes entre deux lectures » : saisir `120`, puis `299`, puis `300`. | 120 et 299 refuses (minimum 300 s pour un utilisateur, message nomme) ; 300 accepte. | | |
| 2 | Cliquer « Rafraichir » plusieurs fois de suite en moins d'une minute. | Au plus **une** lecture par minute (les autres clics ne relancent rien). | | |
| 3 | Fermer tous les onglets du launcher pendant plus de 30 minutes puis revenir. | Aucune lecture en l'absence de client ; la derniere valeur est datee (« donnees de HH:MM ») puis rafraichie au retour. | | |
| 4 | Lire l'aide de la boite. | Mentionne que chaque lecture coute environ 1 jeton sur le quota de l'utilisateur. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Aucun `/login` ni relevé par backend ; jeton jamais expose

**Validation** : HUMAIN — **Issues** : #291, #290

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet d'un backend jamais utilise : en-tete. | Aucune ligne « connexion a faire pour ce backend » ; la consommation est celle du compte. | | |
| 2 | Dans un projet : `ps -eo pid,args | grep '[t]mux'` et `for p in $(pgrep tmux); do tr '\0' ' ' < /proc/$p/cmdline; echo; done | grep -Ei 'token|sk-ant|oauth'`. | Aucune valeur de jeton (sortie vide). | | |
| 3 | Admin : `audit.jsonl`. | Aucune valeur de jeton ni corps de reponse ; seuls des noms. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Jeton saisi : procedure claire, cle API refusee nommement, forme verifiee
- [ ] Consommation 5 h / 7 j affichee, identique pour admin et utilisateur
- [ ] Jeton revoque : « a renouveler », plus aucune lecture jusqu'a un nouveau jeton
- [ ] Cadence ≥ 300 s, « Rafraichir » ≤ 1/min, aucune lecture sans client connecte
- [ ] Aucune trace du jeton ni du corps de reponse
- [ ] Aucune regression sur : consommation de l'admin avec le hub, jeton dans les sessions, `/files`

## Notes QA

[Espace pour observations]
