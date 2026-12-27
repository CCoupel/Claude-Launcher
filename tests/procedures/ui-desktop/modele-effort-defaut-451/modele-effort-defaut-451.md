# Procedure de Test — Modele et effort de Claude par defaut ; reglage des teammates en acces web ; decompte « en marche » (#451, T15, #463)

**Version** : 8.4.0
**Date** : 2026-12-27
**Testeur** : QA (AUTO/AGENT) ; utilisateur (HUMAIN)

Reference : `contracts/desktop-dispatch.md` « v8.4.0 — modele et effort de Claude par defaut » et « v8.4.0 — reglage modele/effort des teammates en acces web », `contracts/auth.md` §4, maquette retenue M2 A `docs/mockup/v8.4.0/ui/config_ui__modele_effort_defaut.html`.

## Prerequis

- [ ] Environnement : QUALIF, via `https://coupel.net/claude-qualif/` (mode proxy) et fenetre native/navigateur local
- [ ] Donnees : un projet ouvert avec leader et au moins un teammate du registre (`dev-backend`) ; un second compte non admin
- [ ] Acces : compte ADMIN et compte UTILISATEUR (comptes reels)

## Scenarios

### Scenario 1 — Priorite des sources et validation (modele et effort independants)

**Execution** : AUTO — **Issues** : #451

**Objectif** : `CLAUDE_OPTIONS` > surcharge projet > `.claude/settings.json` > compte > rien ; valeur hors liste refusee avant ecriture ; sans reglage, commande de claude inchangee (`critical`) ; `--model`/`--effort` ajoutes seulement pour les sources `project`/`account` (formes `--model x` et `--model=x` detectees). Tests `core` (`EffectiveLaunch`, construction de commande) a ecrire des que la signature Go est poussee (non fixee par le contrat).

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — teamAgentSet distant et deny du mode proxy

**Execution** : AUTO — **Issues** : #451

**Objectif** : `teamAgentSet` classe `ClassProject`, absent d'`access.deny`, ecriture a distance sans `remote:true`, confinement inchange. Tests : `core/v840_teamagentset451_test.go`, `ui/desktop/v840_teamagentset451_test.go`, `core/auth172_test.go`, `ui/desktop/auth172_web_test.go`.

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Commande de claude reellement lancee

**Execution** : AGENT — **Outils** : shell, kubectl — **Prerequis** : `kubectl` sur le contexte QUALIF, projet de test ouvrable — **Issues** : #451

**Objectif** : la ligne de commande de claude porte `--model`/`--effort` selon la source retenue.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Sans reglage compte ni projet : ouvrir le projet, lire la commande de claude (`ps` dans le pod/pane) | Aucun `--model` ni `--effort` ajoute | | |
| 2 | Regler le compte (`CLAUDE_MODEL=sonnet`), rouvrir | `--model sonnet` present | | |
| 3 | Surcharge projet `opus`, rouvrir | `--model opus` (le projet l'emporte) | | |
| 4 | `CLAUDE_OPTIONS` contenant `--model haiku`, rouvrir | Rien d'ajoute par le launcher ; claude lit `haiku` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Ecrans de reglage (maquette M2 A)

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison a la maquette) — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes parametres › Launcher | Deux listes « Modele » et « Effort » par defaut du compte (vide = defaut de Claude Code) | | |
| 2 | Reglages d'un projet | Deux listes avec « Heriter du compte » ; efforts incompatibles avec le modele grises (table #250) | | |
| 3 | Valeur effective | La valeur effective et sa source sont indiquees | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Ligne leader : valeur effective et « masque par »

**Execution** : HUMAIN — **Motif** : jugement visuel (maquette M2 A) — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Carte Team d'un projet avec reglage compte/projet | Ligne leader = modele · effort effectifs ; infobulle nomme la source | | |
| 2 | Surcharge projet active : ouvrir le menu du leader | Pied « masque par : surcharge du projet » | | |
| 3 | `--model` dans `CLAUDE_OPTIONS` | Pied « masque par : options de claude » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Teammate regle depuis le navigateur distant (admin et utilisateur)

**Execution** : HUMAIN — **Motif** : compte reel (admin et utilisateur sur `coupel.net`) — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Admin via `coupel.net` : cliquer « modele · effort » d'un teammate, choisir une valeur | Cellule cliquable, menu ouvert, ecriture sans refus, ⟳ affiche | | |
| 2 | Idem avec le compte utilisateur | Idem ; compagnon ecrit dans le projet de l'identite | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Decompte « en marche » de la card team (#463)

**Execution** : HUMAIN — **Motif** : jugement d'usage sur un compte reel — **Issues** : #463

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Demarrer deux projets d'une categorie dont un seul est ouvert, et un projet demarre sans categorie | Total et decompte par categorie utilisent la meme definition de « en marche » ; le projet sans categorie est compte | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Sans reglage, la commande de claude est inchangee
- [ ] Priorite P4 respectee pour le modele et l'effort
- [ ] Reglage des teammates possible a distance, confinement inchange
- [ ] Decompte « en marche » coherent

## Notes QA

