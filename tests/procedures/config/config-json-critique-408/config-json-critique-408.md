# Procedure de Test — v8.2.0 LOT-2 : une configuration 8.1.x est convertie sans perte et jamais détruite (#408) — scénario CRITIQUE

**Version** : 8.2.0
**Date** : 2026-12-15
**Testeur** : `qa`

Référence : `contracts/config-json.md` §3 et §3.4 (le YAML n'est jamais détruit). Tests Go : `ng2/core/conf408_test.go`. Lot isolé (scénario `critical`, rejoué en hotfix).

## Prerequis

- [ ] Branche `milestone/v8.2.0`, `go` avec `-race` (gcc). Aucun vrai backend.

## Scenarios

### Scenario 1 — Conversion fidèle, YAML conservé en `.back_<date>`, aucune destruction en cas d'échec

**Execution** : AUTO — **Issues** : #408

```bash
cd ng2 && go test -race -count=1 -run 'TestConf408(ConversionPremiereLecture|YAMLInvalideRienNEstEcrit|LectureSeuleRepliEnMemoire|EquivalenceBackendsDeLaPlateforme|ConcurrenceUnSeulJSONUneSauvegarde)' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer la commande | `ok` ; 0 échec ; aucun test sauté (`-v` : cinq tests en `PASS`) | | |

**Verdict** : [ ] PASS  [ ] FAIL
