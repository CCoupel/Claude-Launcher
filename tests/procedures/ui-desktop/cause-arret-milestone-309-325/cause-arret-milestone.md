# Procedure de Test — cause d'un arret visible, carte milestone alignee, nits (#309, #325, #320)

**Version** : 7.1.1
**Date** : 2026-12-02
**Testeur** : HUMAIN (utilisateur) — rejouee sur QUALIF apres le DEPLOY du LOT-3
**Contrat** : `contracts/user-backends.md` §6 [NEW #309] (champ `fail`), §8 [CHANGED #325] ; maquette `_work/mockup/v7.1.1/ui/project_tree__cause_arret.html` (M1 B, pastille de cause)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/`, connexion GitHub faite.
- [ ] Projets **factices uniquement**. Un backend k8s et un backend docker/podman.
- [ ] Pour provoquer un echec d'environnement : une image dont les depots n'ont pas `gh` (refus `gh:norepo`, deja utilisee au LOT-2) ou tout moyen de faire echouer l'ouverture sur « outils manquants ».
- [ ] #325 : acces au panneau milestone du template (ou a la liste des milestones du depot) pour comparer.

## Scenarios

### Scenario 1 — #309 : la cause d'un arret s'affiche sur la ligne du projet (k8s puis docker)

**Validation** : HUMAIN — **Issues** : #309

**Objectif** : apres un echec d'ouverture, la ligne reste « ○ arrete » (gris, date) et porte une pastille orange « ⚠ <cause courte> » ; le message complet est en infobulle ; la carte ETAT affiche « ⚠ dernier echec : … ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Backend k8s : creer `cat/cause1` avec l'image sans gh dans ses depots → l'ouverture echoue. | Refus nomme ; le projet est conserve **arrete**. | | |
| 2 | Regarder la ligne du projet dans l'arbre. | « ○ arrete » conserve ; pastille orange « ⚠ outils manquants » apres le libelle (forme de « ❓ en attente »), texte lisible sans la couleur. | | |
| 3 | Survoler la pastille. | Infobulle = message complet du refus (sans secret ni balise). | | |
| 4 | Selectionner le projet : carte ETAT. | Sous « ○ arrete · etat du … » : ligne « ⚠ dernier echec : <message complet> ». | | |
| 5 | Repeter 1 a 4 sur le backend docker/podman (`cat/cause2`). | Memes resultats. | | |
| 6 | Un projet jamais en echec. | Aucune pastille, aucune ligne « dernier echec ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — #309 : persistance et effacement de la cause

**Validation** : HUMAIN — **Issues** : #309

**Objectif** : la cause survit a un F5 rate et a un redemarrage du launcher ; une ouverture reussie l'efface.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cat/cause1` en echec : F5 (rafraichir) alors que l'echec persiste. | La pastille et la ligne « dernier echec » restent. | | |
| 2 | Redemarrer le launcher (menu « Relancer le launcher »), rouvrir l'interface. | La cause est toujours affichee (lue sur le backend). | | |
| 3 | Un echec different (autre cause) sur le meme projet. | La pastille est **remplacee** par la nouvelle cause. | | |
| 4 | Corriger (changer l'image pour l'image par defaut), ouvrir le projet : succes. | Pastille et ligne « dernier echec » **disparues** ; la ligne repasse a l'etat normal. | | |
| 5 | Un F5 reussi sur un projet arrete en echec (la cause est corrigee). | Equivaut a une ouverture reussie : la cause est effacee. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — #325 : la carte Milestone suit la regle du panneau

**Validation** : HUMAIN — **Issues** : #325

**Objectif** : « en cours » = milestone ouvert portant une `due_on` (le plus ancien) ; sans aucune `due_on` : « aucun milestone en cours » meme avec des issues `PRET` ; la carte et le badge « ⚑ » concordent avec le panneau du template.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet dont le depot a des milestones ouverts **sans due_on** mais des issues `PRET` / `EN COURS`. Ouvrir la carte Milestone. | « aucun milestone en cours » + liste des milestones en attente ; pas de badge « ⚑ » en cours. | | |
| 2 | Projet avec un milestone **date** (le plus ancien). | Il est « en cours » ; la barre et les phases correspondent a ses issues. | | |
| 3 | Comparer la carte au panneau milestone du template sur les 4 milestones actuels du depot. | Meme milestone en cours, memes phases (10 phases du panneau), memes compteurs. | | |
| 4 | Milestone date dont toutes les issues sont fermees. | « a publier ». | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Rappel automatique (joue par QA, aucune action utilisateur)

**Validation** : AUTO — **Issues** : #309 #325 #320

**Objectif** : controles automatises (`cd ng2 && go test ./core ./ui/desktop`).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | #309 : `Test…309` (core et ui/desktop, script `cause_arret309.js`). | Champ `fail` ecrit/lu/efface/borne, libelles courts, champs de snapshot, pastille et ligne ETAT, echappement. | | |
| 2 | #325 : `Test…325`, `TestMilestoneState`. | Regle stricte, 10 phases, plus de repli par label. | | |
| 3 | #320 : `Test…320`, tests sans reste d'ebauche ni seuil de duree. | aptupd, `pods "x" not found`, pas de rejeu sur stdout, projFlash. | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scenarios 1 a 3 : PASS sur un backend et une QUALIF reels
- [ ] Aucun secret dans les messages d'echec affiches
- [ ] Aucune regression : ouverture d'un projet sain, carte milestone d'un projet sans depot GitHub

## Notes QA

Le scenario 3 compare a un panneau externe (template) : jugement humain, non automatisable.
