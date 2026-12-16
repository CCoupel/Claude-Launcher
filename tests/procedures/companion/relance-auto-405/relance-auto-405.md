# Procedure de Test — v8.2.0 LOT-1 : relance automatique du compagnon de fichiers, créé dès l'ajout (#405)

**Version** : 8.2.0 (scénarios `AGENT` sur QUALIF 8.2.0.x ; `AUTO` sans installation)
**Date** : 2026-12-15
**Testeur** : `qa`

Référence : `contracts/user-backends.md` §4 bis « Relance automatique après modification d'un backend » (décisions du GATE 2 : P1 compagnon dès l'ajout, P2 ancien compagnon supprimé) ;
`.claude/workflow/plan-8.2.0.md` (LOT-1, « Tests Requis »). Tests Go : `ng2/core/companion405_test.go`, `ng2/ui/desktop/companion405_test.go`
(faux docker par machine, aucun sommeil fixe, `-race`). Scénario critique isolé : `tests/procedures/companion/relance-critique-405/`.

## Prerequis

- [ ] Branche `milestone/v8.2.0`, arbre propre, `go` avec `-race` (gcc). Aucun vrai projet ni vrai `claude`.
- [ ] `AGENT` : QUALIF déployée en 8.2.0.x (URL et accès dans `.claude/agents/environments/qualif.env` / `PRIVATE/QUALIF/`), compte de test utilisateur (pas admin) dont les projets sont vides, `kubectl` sur le contexte QUALIF (backend k8s), accès au docker/podman de test (`docker -H <hôte>`).
- [ ] Limite connue du contrat : une modification faite launcher arrêté laisse l'ancien compagnon (non testée).

## Scenarios

### Scenario 1 — Empreinte 8.1.x inchangée sans placement ; placement dans l'empreinte (unitaire)

**Execution** : AUTO — **Issues** : #405

```bash
cd ng2 && go test -race -count=1 -run 'TestCompanionDef405|TestCompanionSite405|TestCompanion405MiseAJourAucuneRecreation|TestCompanion405ChangementSansEffetNeRecreePas' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok`, 0 échec : sans placement l'empreinte égale celle de 8.1.x (formule recopiée dans le test) ; `nodeSelector`/`affinity` la changent, ordre des clés sans effet ; spread/shared/ressources n'y touchent pas ; `companionSite` voit type, hôte, contexte, namespace, machines, TLS | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Compagnon dès l'ajout, sans projet ; pause et pool refusé sans compagnon ; reprise après erreur (core)

**Execution** : AUTO — **Issues** : #405

```bash
cd ng2 && go test -race -count=1 -run 'TestCompanion405|TestCompanionReconciliation' ./core/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer le bloc | `ok` : sans projet, 1 création ; pause et pool `refused` : aucune ; placement modifié = 1 suppression + 1 création ; attente remise à zéro ; erreur `unreachable` puis correction = recréation immédiate ; audit `cause` ∈ {config, site, obsolete} sans secret ; 8 passes simultanées = 1 création (`-race`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Déclenchement à l'écriture, regroupement 2 s, une passe à la fois, ancien site (intégration)

**Execution** : AUTO — **Issues** : #405

```bash
cd ng2 && go test -race -count=1 -run '405' -v ./ui/desktop/
```

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Jouer la commande | 8 tests `PASS` (ajout sans projet en tâche de fond sans allonger la réponse ; backend mal configuré enregistré avec compagnon `error` nommé puis « Recréer » ; suppression sans attendre la minute ; changement d'adresse : ancien supprimé puis nouveau créé ; ancien site injoignable audité `cause site` ; `configApply` non allongé ; 10 écritures = 1 passe ; passe rejouée jamais en parallèle) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — QUALIF k8s : ajout sans projet puis modification du placement, sans « Recréer »

**Execution** : AGENT — **Outils** : kubectl, chrome, shell — **Prerequis** : `chrome` connecté au launcher QUALIF avec le compte de test (utilisateur) ; `kubectl` sur le contexte QUALIF, namespace de test de ce compte — **Issues** : #405

**Objectif** : sur un vrai cluster, le compagnon naît à l'ajout du backend (sans projet) et suit une modification de `pod.nodeSelector` sans clic sur « ↻ Recréer ».

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `chrome` : Réglages → Backends → ajouter un backend k8s `t405` (namespace et PVC de test), sans créer de projet. Relever l'heure H0 | La réponse d'ajout est immédiate, backend enregistré | | |
| 2 | `kubectl -n <ns> get statefulset -l cl.companion=files,cl.backend=t405` (relancer jusqu'à 10 s après H0) | Un StatefulSet `cl-<h8>--files-t405` existe dans les 10 s ; `kubectl ... get pod` : `Running` | | |
| 3 | `chrome` : fiche du backend `t405` (lecture texte) | Compagnon « démarrage… » puis « en marche » (capture) | | |
| 4 | `kubectl ... get statefulset <nom> -o jsonpath='{.metadata.labels.cl\.companion\.def}'` → D1, puis `chrome` : ajouter `pod: {nodeSelector: {kubernetes.io/os: linux}}` au backend et enregistrer | Enregistrement accepté | | |
| 5 | Dans les 10 s : même `kubectl` → D2 ; `kubectl get pod -w` | D2 ≠ D1 ; le pod est recréé (nouvel uid) **sans** clic sur « Recréer » ; `kubectl ... get statefulset -o yaml` contient le `nodeSelector` | | |
| 6 | `chrome` : modifier seulement `spread` (ou une limite de projet) et enregistrer ; relire D | D inchangée, pod non recréé (même uid) | | |
| 7 | `chrome` : supprimer le backend `t405` ; `kubectl ... get statefulset -l cl.backend=t405` | Le StatefulSet disparaît en moins de 30 s (drain), sans attendre la minute | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — QUALIF docker/podman : ajout, changement d'emplacement, ancien site

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : `chrome` connecté au launcher QUALIF avec le compte de test ; `docker -H <hôte A>` et `docker -H <hôte B>` joignables (deux machines de test) — **Issues** : #405

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `chrome` : ajouter un backend docker `t405d` sur l'hôte A, sans projet | Ajout immédiat | | |
| 2 | `docker -H <A> ps --filter label=cl.companion=files --filter label=cl.backend=t405d` (≤ 10 s) | 1 conteneur `cl-<h8>--files-t405d` en `Up` | | |
| 3 | `chrome` : changer l'adresse du backend vers l'hôte B, enregistrer | Enregistrement accepté | | |
| 4 | Mêmes `docker ps` sur A puis B (≤ 15 s) | A : aucun compagnon ; B : 1 compagnon `Up` (P2) ; aucun autre conteneur touché sur A (`docker -H <A> ps -a` : mêmes projets qu'avant) | | |
| 5 | Retour à l'hôte A, puis rendre A injoignable (pare-feu ou arrêt du démon) AVANT de repasser à B | Le compagnon de B est créé même si la suppression sur A échoue | | |
| 6 | Journal d'audit du launcher (`grep backend.companion.recreate` dans la sortie du serveur ou la page Audit) | Entrée `cause: site`, `old: <type>:<hôte>`, aucun identifiant ni chemin de coffre | | |
| 7 | Nettoyage : supprimer le backend `t405d`, rétablir A | Compagnons supprimés | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Mise à jour 8.1.x → 8.2.0 : aucun compagnon existant n'est recréé

**Execution** : AGENT — **Outils** : kubectl, shell — **Prerequis** : QUALIF encore en 8.1.x (ou tout backend de test avec compagnon déjà créé par 8.1.x) AVANT le `/deploy qualif` ; baseline relevée avant le déploiement — **Issues** : #405

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | AVANT le déploiement : relever pour chaque compagnon existant `kubectl -n <ns> get pod -l cl.companion=files -o jsonpath='{range .items[*]}{.metadata.name} {.metadata.uid}{"\n"}{end}'` et `docker ps --filter label=cl.companion=files --format '{{.Names}} {{.ID}}'` (baseline B0) | Liste B0 notée | | |
| 2 | Après `/deploy qualif` 8.2.0.x et 2 minutes : relever B1 de la même façon | B1 = B0 (mêmes uid et ID : aucune recréation) | | |
| 3 | Si un backend de test déclaré n'avait pas de compagnon (sans projet) : le relever | Un compagnon a été créé pour lui (création, pas recréation) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénarios 1 à 3 en `PASS` sans test sauté ; `go test -race -count=1 ./...` complet vert (QA).
- [ ] Scénarios 4 à 6 joués par `qa` (`AGENT`) avec captures ; un `N/T` motivé est remonté, jamais laissé en `HUMAIN`.
- [ ] Aucune régression de « ↻ Recréer » (étape 6 de l'ajout mal configuré, scénario 3).

## Notes QA

Aucun scénario `HUMAIN` : tout est jouable par un agent (aucun jugement visuel subjectif, aucun secret saisi).
