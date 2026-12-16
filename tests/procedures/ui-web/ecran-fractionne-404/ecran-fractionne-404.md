# Procedure de Test — v8.2.0 LOT-3 : écran fractionné des onglets de projets (#404)

**Version** : 8.2.0
**Date** : 2026-12-15
**Testeur** : `qa`

Référence : plan-8.2.0 LOT-3 + « Tests Requis » #404 ; maquette M1 v2 (`docs/mockup/v8.2.0/ui/project_split__ecran_fractionne_v2.html`) ; `docs/mockup/DECISIONS.md` « project_split ».
Règles : 2 projets côte à côte (2 colonnes pleine hauteur) ; 3 = 2 en haut + 1 en bas pleine largeur ; 4 = 2 × 2 ; 4 au plus ; Teamleaders jamais dans un groupe ; minimums 420 px par colonne et 8 lignes par vue ; coque tmux hors périmètre.
Tests node : `ng2/ui/desktop/testdata/split404.js` + `split404_test.go`. Scénario `smoke` isolé : `tests/procedures/ui-web/ecran-fractionne-smoke-404/`. Fenêtre native Windows (HUMAIN) : `tests/procedures/ui-desktop/ecran-fractionne-natif-404/`.

## Prerequis

- [ ] AUTO : branche `milestone/v8.2.0`, `node` présent.
- [ ] AGENT : QUALIF 8.2.0.x ; `chrome` connecté au launcher (navigateur du hub), fenêtre 1600×900 (`resize_window`) ; **4 projets ouverts** A, B, C, D (+ Teamleaders) avec leader et au moins un teammate ; un projet E en plus pour le 5e refus (ou fermer/rouvrir) ; aucun projet « ouverture en cours ».
- [ ] Ne rien fermer de définitif : seulement détacher des onglets de test.

## Scenarios

### Scenario 1 — Fonctions pures (node)

**Execution** : AUTO — **Issues** : #404

```bash
cd ng2 && go test -count=1 -run 'TestSplit' ./ui/desktop/ && node ui/desktop/testdata/split404.js ui/desktop/frontend/app.js && node ui/desktop/testdata/tabs_bar.js ui/desktop/frontend/app.js
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer la commande | `ok`, `OK split404` en fin de sortie, 0 `KO` : `splitToggle` (ajout fin de groupe, retrait, Teamleaders refusé, 5e refusé « 4 projets au plus », retour vue seule à 1 vue, entrée jamais mutée) ; `splitRects` (2 côte à côte pleine hauteur égale, 3 = 2 + 1, 4 = 2 × 2, séparateurs 6 px, `null` si colonne < 420 px ou vue < 8 lignes, ratios) ; `splitPrune` ; `tabs_bar.js` toujours vert (non-régression #189-#191) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — 3 et 4 projets, ordre, 5e refusé, Teamleaders ignoré

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : fenêtre 1600×900, projets A B C D E ouverts — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Clic A, Ctrl+clic B | 2 vues côte à côte (A | B) | | |
| 2 | Ctrl+clic C ; mesurer les 3 vues (`getBoundingClientRect`) | Grille **2 en haut (A, B) + 1 en bas pleine largeur (C)** ; A et B gardent leur colonne et restent en haut ; C = largeur de la zone ; rangées égales (± 2 px) | | |
| 3 | Ctrl+clic D | Grille **2 × 2** : A B / C D (ordre des onglets : gauche → droite, haut → bas) | | |
| 4 | Ctrl+clic E (5e) | Refus, message « écran fractionné : 4 projets au plus » ; l'écran reste en 2 × 2 | | |
| 5 | Ctrl+clic sur l'onglet Teamleaders | Ignoré : ni groupe ni message d'erreur bloquant ; l'écran reste en 2 × 2 | | |
| 6 | Glisser l'onglet D avant B (#191), observer | L'ordre des vues suit l'ordre des onglets du groupe | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Retirer, séparer, clic hors groupe, clic sur un membre

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : groupe A B C D du scénario 2 — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ctrl+clic sur l'onglet B (membre) | B sort du groupe : 4 → 3 (A, C, D : 2 en haut + 1 en bas) ; B devient un onglet simple | | |
| 2 | Ctrl+clic sur D | 3 → 2 : A et C côte à côte | | |
| 3 | Ctrl+clic sur C | Il ne reste qu'un projet : **vue seule** (A) ; plus de cadre de groupe | | |
| 4 | Reconstituer A + B + C (Ctrl+clic), cliquer « ⧉ Séparer » | Onglets simples, vue seule | | |
| 5 | Reconstituer A + B, cliquer l'onglet C (hors groupe) | Vue seule de C ; le groupe A B reste dans la barre (cadre pointillé) | | |
| 6 | Cliquer l'onglet A (membre du groupe) | Écran fractionné A B réaffiché, focus sur A | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Chaque vue est un projet complet ; focus ; clavier

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : groupe A B (côte à côte) — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Capture : contenu des 2 vues | Chaque vue : panes du leader et des teammates, bandeaux d'état, bordures de panes redimensionnables ; terminaux lisibles, non coupés | | |
| 2 | Cliquer dans la vue B | Cadre de focus sur B, onglet B souligné ; la carte du panneau gauche et la ligne courante de l'arbre = B | | |
| 3 | Taper `echo test404` + Entrée dans B (focus) | L'écho apparaît dans le leader de B, pas dans A | | |
| 4 | Cliquer dans la vue A, puis Ctrl+Tab | Le focus passe à B (l'onglet suivant du groupe) puis aux autres onglets en circulant ; `Ctrl+Tab` sur un onglet du groupe déplace le focus dans le groupe | | |
| 5 | Focus sur A, bouton ▤ (mise en page) | La mise en page de **A** change (pas celle de B) | | |
| 6 | Focus sur B, Ctrl+Maj+W | Le projet **B** est détaché (celui qui a le focus) ; il sort du groupe → vue seule de A | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Séparateurs glissables, non conservés

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : fenêtre 1600×900 — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Groupe A B ; glisser le séparateur vertical de 200 px vers la droite | La colonne A grandit, B rétrécit ; ni l'une ni l'autre sous 420 px | | |
| 2 | Glisser le séparateur au-delà du minimum de B (420 px) | Il s'arrête au minimum (aucune colonne sous 420 px) | | |
| 3 | Ajouter C, D ; glisser le séparateur horizontal | Les rangées changent ; chaque vue garde ≥ 8 lignes | | |
| 4 | Séparer le groupe puis le reconstituer | Colonnes et rangées à nouveau **égales** (taille non conservée) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Taille tmux par vue (termResize)

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : fenêtre 1600×900, projets A B ouverts — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Vue seule de A : `read_network_requests` (filtre `termResize`) ; noter colonnes × lignes de A | Taille de la zone pleine | | |
| 2 | Ctrl+clic B ; relire les `termResize` | A : colonnes **réduites** (≈ moitié) ; B : colonnes ≈ moitié ; chaque projet envoie **sa** taille ; aucun terminal coupé (`getBoundingClientRect` du terminal ≤ sa vue) | | |
| 3 | Passer à 4 vues (C, D) | 4 tailles distinctes : colonnes ≈ moitié, lignes ≈ moitié | | |
| 4 | Séparer le groupe, vue seule de A ; relire | `termResize` de A revient à la **pleine taille** de l'étape 1 | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Fenêtre trop petite et rétrécie après coup

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : projets A B C ouverts, fenêtre 1600×900 — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `resize_window` 1000×900 ; vue seule de A ; Ctrl+clic B | Refus avec message « fenêtre trop petite pour 2 projets » (colonne < 420 px) ; vue seule conservée, **aucune réduction silencieuse** | | |
| 2 | `resize_window` 1600×500 ; vue seule A ; Ctrl+clic B, C | Refus du 3e ou du 2e si une vue ferait moins de 8 lignes, avec message ; jamais de vue sous 8 lignes sans avertissement | | |
| 3 | `resize_window` 1600×900 ; groupe A B ; puis `resize_window` 900×900 | Les 2 vues **restent** ; réduites à l'échelle ; avertissement une seule fois ; aucun projet retiré | | |
| 4 | `resize_window` 1600×900 | Retour à la taille normale ; avertissement levé | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — Sortie du fractionnement : × , fermeture, rechargement

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : groupe A B C — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Cliquer × sur l'onglet C | C détaché et sorti du groupe : A B côte à côte | | |
| 2 | Fermer (détacher) le projet B | Il ne reste que A : vue seule | | |
| 3 | Reconstituer A + B, recharger la page (F5) | Le groupe n'est **pas conservé** : onglets simples, vue seule | | |
| 4 | Groupe A B ; fermer B côté arbre (Ctrl+clic / Suppr sur la ligne) | B disparaît de l'instantané : sortie du groupe, vue seule de A, aucune vue vide | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 9 — États particuliers dans une vue fractionnée et lecture seule

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : groupe A B ; un projet en lecture seule et un projet déconnectable (QUALIF) — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mettre un projet en attente (« ❓ en attente », #223) dans le groupe | Pastille d'attente visible sur l'onglet et dans la vue | | |
| 2 | Projet en lecture seule dans une vue | Bandeau « lecture seule » dans **sa** vue ; la saisie y est refusée ; l'autre vue reste modifiable | | |
| 3 | Simuler la déconnexion d'un backend (#259) pour un projet du groupe | Bandeau de déconnexion dans sa vue seulement ; l'autre vue continue | | |
| 4 | Projet qui passe en erreur ou « ouverture en cours » | Bandeau d'état dans sa vue ; pas de vue vide ni de retrait silencieux | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 10 — Non-régression de la vue seule

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : QUALIF, 3 projets ouverts — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sans jamais Ctrl+cliquer : clic sur chaque onglet | Vue seule, pleine zone, comme en 8.1.x (aucun cadre de groupe, aucun séparateur) | | |
| 2 | Glisser un onglet (#191) ; relire l'ordre | Ordre conservé ; liseré de couleur (#189) ; titre stable (#190) | | |
| 3 | Onglet Teamleaders (#162) | Vue Teamleaders inchangée | | |
| 4 | Bouton ▤ (#153) en vue seule | Mise en page du projet affiché | | |
| 5 | Ctrl+Tab en vue seule | Parcours des onglets comme avant | | |
| 6 | `read_console_messages` pattern `error|Error` | Aucune erreur JS | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 11 — Aide F1 et infobulle

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : QUALIF — **QA Chrome** : oui — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Appuyer sur F1, `get_page_text` | L'aide mentionne « Ctrl+clic » sur un onglet = écran fractionné | | |
| 2 | Survoler un onglet de projet, lire l'infobulle (`find`/`read_page`) | « Ctrl+clic : écran fractionné » | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Scénario 1 en `PASS` sans test sauté ; `go test -race -count=1 ./...` complet et `GOOS=windows go vet ./...` (QA).
- [ ] Scénarios 2 à 11 joués par `qa` (`AGENT`, Chrome) avec captures ; `N/T` motivé remonté.
- [ ] Aucun projet ou terminal coupé ; aucune erreur console.

## Notes QA

Scénarios `AGENT` avec `chrome` : label `QA-CHROME` requis sur #404. Les scénarios `HUMAIN` (fenêtre native Windows) sont dans `tests/procedures/ui-desktop/ecran-fractionne-natif-404/`.
