# Procedure de Test — v8.2.0 LOT-1 : modification de backend → compagnon à jour sans « Recréer » (#405) — scénario CRITIQUE

**Version** : 8.2.0
**Date** : 2026-12-15
**Testeur** : `qa`

Référence : `contracts/user-backends.md` §4 bis « Relance automatique après modification d'un backend ». Tests Go : `ng2/ui/desktop/companion405_test.go`, `ng2/core/companion405_test.go`.
Lot isolé (scénario `critical`, rejoué en hotfix).

## Prerequis

- [ ] Branche `milestone/v8.2.0`, `go` avec `-race` (gcc). Faux docker sur le PATH (fait par les tests) : aucun vrai backend.

## Scenarios

### Scenario 1 — Une modification de backend met le compagnon à jour sans cliquer sur « Recréer »

**Execution** : AUTO — **Issues** : #405

**Objectif** : l'écriture du `backends.yaml` (changement d'adresse) déclenche seule la passe : ancien compagnon supprimé, nouveau créé sur le nouveau site, sans minute d'attente ni `backendCompanionRecreate`.

```bash
cd ng2 && go test -race -count=1 -run 'TestChangementDAdresseSupprimeAncienSitePuisCreeSurLeNouveau405|TestCompanion405PlacementModifieRecreeLeCompagnon' ./ui/desktop/ ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer la commande | `ok` pour `ui/desktop` ET `core` ; 0 échec ; aucun test sauté (`-v` : les deux tests figurent en `PASS`) | | |

**Verdict** : [ ] PASS  [ ] FAIL
