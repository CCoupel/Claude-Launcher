# Procedure de Test — Compagnon de fichiers pour l'identité admin (#381)

**Version** : 8.0.x — **Testeur** : QA

## Prerequis

- [ ] Environnement : QUALIF (serveur, mode proxy)
- [ ] Donnees : une seule identité admin connectée, aucun utilisateur ; un backend de la plateforme portant au moins un projet
- [ ] Acces : compte admin

## Scenarios

### Scenario 1 — Réconciliation au démarrage sans requête de client

**Validation** : AUTO — **Issues** : #381

**Objectif** : le compagnon du backend existe sans qu'aucun client ne se soit connecté (contrat v8 §5.2). Test automatisé :
`cd ng2 && go test ./ui/desktop -run Reconcilie.*381` (rouge avant LOT-1.3, vert après).

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer le test ci-dessus | PASS : un `run` du compagnon `cl-<h8>--files-<backend>` est tracé | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 2 — L'admin voit l'état du compagnon dans Réglages › Backends

**Validation** : HUMAIN — **QA Chrome** : oui — **Issues** : #381

**Objectif** : après (re)démarrage du serveur, sans ouvrir de projet, l'état du compagnon du backend est « en marche ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Redémarrer le serveur (pod), attendre 1 min | | | |
| 2 | Ouvrir Réglages › Backends, backend portant un projet | État du compagnon « en marche » (pas absent) | | |
| 3 | Réglages d'un projet fermé | Lecture possible, aucun refus « compagnon » | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Compagnon présent pour l'admin sans utilisateur ni requête préalable
