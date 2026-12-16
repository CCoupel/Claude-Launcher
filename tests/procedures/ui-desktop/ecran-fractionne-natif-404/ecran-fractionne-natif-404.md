# Procedure de Test — v8.2.0 LOT-3 : écran fractionné dans la fenêtre native Windows (#404)

**Version** : 8.2.0
**Date** : 2026-12-15
**Testeur** : utilisateur (poste Windows)

Référence : maquette M1 v2 `docs/mockup/v8.2.0/ui/project_split__ecran_fractionne_v2.html` ; `docs/mockup/DECISIONS.md` « project_split ». Le comportement doit être le même que dans le navigateur (`tests/procedures/ui-web/ecran-fractionne-404/`, joué par `qa`).

## Prerequis

- [ ] Poste Windows avec le launcher 8.2.0.x (fenêtre native, pas le navigateur) connecté à QUALIF.
- [ ] 4 projets ouverts (onglets A, B, C, D) avec leader et teammates ; Teamleaders présent.
- [ ] La maquette M1 v2 ouverte à côté pour comparer (URL du serveur web du launcher).

## Scenarios

### Scenario 1 — Rendu : 2, 3 et 4 vues conformes à la maquette

**Execution** : HUMAIN — **Motif** : jugement visuel (rendu, comparaison à une maquette) dans une application native Windows — **Issues** : #404

**Objectif** : l'écran fractionné ressemble à la maquette M1 v2 et reste lisible.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Clic sur A, Ctrl+clic sur B | 2 vues **côte à côte**, pleine hauteur, largeurs égales ; groupe encadré ; « ⧉ Séparer » visible | | |
| 2 | Ctrl+clic sur C | 3 vues : A et B en haut, C en bas sur toute la largeur | | |
| 3 | Ctrl+clic sur D | 4 vues en 2 × 2 | | |
| 4 | Comparer chaque écran à la maquette | Cadre orange sur la vue qui a le focus, onglet du focus souligné ; en-têtes de vue lisibles ; aucun texte de terminal coupé ni chevauché | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Redimensionnement de la fenêtre native

**Execution** : HUMAIN — **Motif** : application native Windows et jugement visuel du redimensionnement — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Avec 2 vues, agrandir puis réduire la fenêtre à la souris | Les 2 vues suivent la fenêtre ; les terminaux se redessinent à la bonne taille, sans trait ni zone noire | | |
| 2 | Réduire la fenêtre jusqu'à environ 900 px de large avec 2 vues déjà affichées | Les vues restent ; texte réduit à l'échelle ; un avertissement apparaît (une seule fois) ; rien n'est retiré | | |
| 3 | Fenêtre étroite : séparer le groupe, puis Ctrl+clic sur B | Refus avec message « fenêtre trop petite pour 2 projets » | | |
| 4 | Remettre la fenêtre en grand | Retour à l'affichage normal | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Clavier, focus, Ctrl+Tab

**Execution** : HUMAIN — **Motif** : saisie clavier réelle dans l'application native Windows (focus Win32/WebView, non pilotable par un agent) — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Groupe A B ; cliquer dans B ; taper `echo ok404` + Entrée | Le texte apparaît dans B uniquement | | |
| 2 | Cliquer dans A ; taper `echo ok404a` | Il apparaît dans A uniquement ; le cadre orange est passé sur A | | |
| 3 | Ctrl+Tab plusieurs fois | Le focus passe de vue en vue puis aux autres onglets, sans bloquer le clavier | | |
| 4 | Ctrl+Maj+W avec le focus sur B | B est détaché ; il reste A en vue seule | | |
| 5 | Retaper `echo` dans A | Le clavier répond (aucun focus perdu) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Même session dans la fenêtre native et dans un navigateur

**Execution** : HUMAIN — **Motif** : deux clients réels (fenêtre native Windows + navigateur) sur le même poste, jugement d'usage — **Issues** : #404

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Fenêtre native : groupe A B ; ouvrir le même launcher dans un navigateur, projets A et B en vue seule | Les deux clients fonctionnent | | |
| 2 | Écrire dans A depuis la fenêtre native | Le texte apparaît aussi côté navigateur ; aucun terminal ne se coupe | | |
| 3 | Revenir à la vue seule dans la fenêtre native | La taille revient à la pleine taille ; aucun terminal coupé ni réduit sans raison | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Rendu conforme à la maquette ; aucun terminal coupé.
- [ ] Comportement identique à celui du navigateur.

## Notes

Labels : `VALID-HUMAINE` requis sur #404 (4 scénarios HUMAIN).
