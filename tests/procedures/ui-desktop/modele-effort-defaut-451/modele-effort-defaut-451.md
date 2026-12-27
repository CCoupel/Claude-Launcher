# Procedure de Test — Modele et effort de Claude par defaut ; reglage des teammates en acces web ; decompte « en marche » (#451, T15, #463)

**Version** : 8.4.0
**Date** : 2026-12-27 (cycle 2 passe 2 : S6, S6b, S7, S7b reecrits ; S4, S4b, S5, S8 a S10 OK en 8.4.0.8)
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

### Scenario 4 — Page « Defauts » : boite « Modele et effort par defaut » (cycle 2)

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison a la maquette) et compte reel — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes parametres › **Defauts** → boite « Modele et effort par defaut » : choisir un modele et un effort (« Defaut de Claude Code » en tete), « Enregistrer » | Valeur enregistree ; un echec d'enregistrement est **visible** (message), jamais silencieux | | |
| 2 | Recharger, puis Mes parametres › **Launcher › Claude Code** | **Meme valeur** (meme document `config.conf`) ; lien « Voir dans Launcher › Claude Code » | | |
| 3 | Changer la valeur dans Launcher › Claude Code, revenir dans « Defauts » | Meme valeur dans les deux sens | | |
| 4 | Pied « Defauts » | Enregistre `backends.json` **separement** de la boite | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4b — Reglages d'un projet › Affichage › « Modele et effort »

**Execution** : HUMAIN — **Motif** : jugement visuel (maquette M2 A) — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir les deux listes du projet | « Herite du compte », « Defaut de Claude Code » et les valeurs ; efforts incompatibles grises ; valeur effective et source affichees | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Ligne leader : valeur effective

**Execution** : HUMAIN — **Motif** : jugement visuel — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Card Team de `toto/qa-v821-tpl` : ligne leader, survoler | Modele · effort effectifs ; infobulle nomme la source | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Ligne leader : jamais « — · — », cliquable, ecrit (cycle 2, passe 2, 8.4.0.9)

**Execution** : HUMAIN — **Motif** : jugement visuel et compte reel — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Card Team de `toto/qa-v821-tpl` (puis d'un projet avec reglages) : ligne leader | « Defaut de Claude Code » (ou valeur effective + source), **jamais « — · — »** ; cellule cliquable (▾) | | |
| 2 | Choisir un modele et un effort | Ecrit `settings.json` et le compagnon `teamleader.md` du projet | | |
| 3 | Rouvrir le projet | Valeur conservee | | |
| 4 | Choisir « Defaut de Claude Code » | La surcharge est retiree | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6b — Priorite et « masque par » (OK en 8.4.0.8, rejeu rapide)

**Execution** : HUMAIN — **Motif** : jugement visuel — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Surcharge projet active : menu « modele · effort » du leader | Pied « masque par : surcharge du projet » | | |
| 2 | `--model` dans `CLAUDE_OPTIONS` | Pied « masque par : options de claude » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Teammates du registre (admin puis utilisateur, coupel.net)

**Execution** : HUMAIN — **Motif** : compte reel (admin et utilisateur) — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Card Team de `toto/qa-v821-tpl` : cellule de dev-backend, qa, code-reviewer (▾) : menu → valeur | Valeur affichee et conservee apres reouverture ; fichier `.claude/agents/<agent>.md` cree (model:/effort:) | | |
| 2 | Cellule de `cdp` | Non reglable, texte « n'est pas un teammate » | | |
| 3 | Idem avec un compte utilisateur | Idem | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7b — Agent lance hors registre

**Execution** : HUMAIN — **Motif** : action manuelle de spawn dans un vrai claude — **Issues** : #451

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Spawner un agent de type « claude » (ou type absent du registre), lire sa cellule | « non reglable : agent lance hors registre (type « claude ») » — **attendu** (le modele vient du spawn) ; ce n'est **pas** « n'est pas un teammate » | | |

Limite connue (pas un echec) : un agent hors registre ne se regle pas depuis la card.

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 a 10 — Decompte « en marche » de la card team (#463)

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

