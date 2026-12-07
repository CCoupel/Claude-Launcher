# Procedure de Test — LOT-5A : onglet « 📁 projet » des reglages (#343)

**Version** : 7.1.1 (QUALIF a renseigner au deploiement)
**Date** : 2026-12-05
**Testeur** : `qa` dans Chrome (scenarios `QA Chrome : oui`), puis HUMAIN (utilisateur)

## Prerequis

- [ ] Environnement : QUALIF `https://coupel.net/claude-qualif/`, connexion GitHub faite.
- [ ] Projets **factices uniquement** (ex. `factice-343-a`, `factice-343-b`), un compte **admin** et un compte **utilisateur**.
- [ ] Contrat : `contracts/project-delete.md` §1 ; ancres `pjf-*` de `settings.js`.

## Scenarios

### Scenario 31 — Onglet « 📁 projet » : presence conditionnelle, rail, retrait de la rubrique

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #343

**Objectif** : le 3e espace n'existe que si un projet est selectionne, avec le rail Affichage · Exécution · Environnement.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Aucun projet selectionne, ouvrir les reglages | Seuls « Mes parametres » (et « Administration » pour l'admin) ; aucun onglet projet | | |
| 2 | Selectionner `factice-343-a`, menu contextuel › « ⚙ Reglages » | Onglet `📁 factice-343-a` present et actif, a cote des autres espaces | | |
| 3 | Lire le rail de l'onglet | Exactement trois pages : Affichage, Exécution, Environnement | | |
| 4 | Ouvrir « Mes parametres » | Plus de rubrique « PROJET SELECTIONNE » | | |
| 5 | Deselectionner le projet (ou en fermer l'onglet) | L'onglet projet disparait | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 32 — Contenu des pages et ancres `pjf-*`

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #343

**Objectif** : chaque champ est sur la bonne page, les ancres ciblent la bonne page.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Page Affichage | Couleur (`#pjf-color`) et mise en page (`#pjf-layout`) | | |
| 2 | Page Exécution (admin **et** utilisateur) | Backend (`#pjf-backend`, **lecture seule / grise**, affiche le backend du projet ; aide « Un projet garde son backend. Pour en changer, créez un nouveau projet puis supprimez l'ancien. »), image (`#pjf-image`), options, utilisateur, **zone repliee « 🗑 Supprimer le projet » en bas (#344)** ; **aucun champ « Backend prefere »** ; aucun bouton « Demarrer (fichiers seulement) » | | |
| 3 | Page Environnement | Approbation du depot (`#pjf-trustreview` « Revoir »), env.yaml (`#pjf-env`), apercu fusionne ; **aucune** zone « Supprimer le projet » sur cette page | | |
| 4 | Declencher un probleme d'approbation / un lien vers `pjf-image` depuis un bandeau ou une pastille | L'onglet bascule sur la page qui porte l'ancre (Exécution pour `pjf-image`, Environnement pour `pjf-env`) | | |
| 5 | Utilisateur (non admin) : page Exécution | Meme `#pjf-backend` **lecture seule / grise** que pour l'admin (admin = utilisateur), meme aide « Un projet garde son backend. Pour en changer, créez un nouveau projet puis supprimez l'ancien. » ; image et options comme avant | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 33 — « Éditer en YAML » et menu contextuel reduit

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #343

**Objectif** : le YAML s'edite depuis la page Environnement (admin) ; le menu contextuel est celui du contrat.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Admin : page Environnement › « Éditer en YAML » (`#pjf-yaml`) | La boite d'edition de l'env.yaml du projet s'ouvre (contenu = fichier) | | |
| 2 | Fermer la boite sans modifier | Retour sur l'onglet projet, page Environnement | | |
| 3 | Utilisateur (non admin) : meme page | Pas de bouton « Éditer en YAML » | | |
| 4 | Clic droit sur le projet (normal) | Entrees exactement : Ouvrir · Fermer · ⟳ Rafraichir · Forcer la fermeture… · ⇄ Deplacer / renommer… · ⚙ Reglages ; aucune entree « Supprimer », « Couleur… », « Changer de backend… », « Éditer env.yaml » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 34 — Cle `prefer` conservee a l'enregistrement

**Validation** : AUTO — **Issues** : #343

**Objectif** : la cle `prefer` de l'env.yaml, sans champ dans l'interface, est lue et conservee.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test ./core -run TestEnvPreferLueEtConservee343` | PASS | | |

Equivalent automatise : `ng2/core` (`TestEnvPreferLueEtConservee343`), gardes frontend `ng2/ui/desktop/testdata/pj_tab343.js`.

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 35 — Rendu et lisibilite de l'onglet (jugement visuel)

**Validation** : HUMAIN — **QA Chrome** : non — **Issues** : #343

**Objectif** : la disposition est coherente avec « Mes parametres » et « Administration ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Comparer l'onglet projet aux deux autres espaces (barre, rail, espacements) | Meme forme, aucune rupture visuelle ; libelles lisibles | | |
| 2 | Enregistrer une modification (ex. couleur) | Pastilles, bandeau apres enregistrement inchanges par rapport a avant | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Tous les scenarios passent
- [ ] Aucune regression du menu contextuel (#342)

## Notes QA

