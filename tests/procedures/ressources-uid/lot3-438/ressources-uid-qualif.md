# Procedure de Test — Ressources et uid/gid hérités de l'utilisateur (#438, v8.2.4 LOT-3)

**Version** : 8.2.4.x — **Date** : 2026-12-22 — **Testeur** : QA (agent), puis utilisateur pour le seul jugement visuel

Référence : `contracts/user-resources.md` (§3 niveaux, §4 stockage, §5 notice, §6 prise en compte, §7 changement d'uid, §8 migration, §9 méthodes, RS1 à RS8), ADR 0004.
Décisions : P1 prochain démarrage + notice « ⟳ à redémarrer » ; P2 uid dans Mes paramètres ou par backend, jamais par projet ; P3 `chown -R --from` par le script (15 min, reprise) ; P4 uid partout ; P5 aucun plafond ; P6 classement champ par champ ; P7 uid de `local-admin` figé en mode serveur.
Tests Go et node : `cd ng2 && go test ./core -run '438|RS5|RS6|P7|ChownBudget|ChownRefuse|ProjetDejaMigre|SansChangement' -count=1` et `go test ./ui/desktop -run 'UR438|TestClientRessourcesUid438' -count=1` (dont `ur438_ui.js`, qui joue `settings.js` et `app.js` sous node).

> Types : `AUTO` = test Go/node ; `AGENT` = rejoué par `qa` ; `HUMAIN` = personne indispensable.

## Prerequis

- [ ] Environnement : QUALIF 8.2.4.x ; identité d'essai `qa-ressources` (rôle user) ; backend propre docker (et podman) de cette identité, backend k8s `claude-qualif` de la plateforme ; deux projets factices `cat/p1`, `cat/p2` sur le même backend docker, un projet `cat/p3` avec mémoire propre
- [ ] Acces : Chrome connecté en `qa-ressources` ; shell avec `docker` / `podman` sur l'hôte du backend ; `kubectl` sur le contexte QUALIF
- [ ] Remettre à vide « Mes paramètres › Défauts › Ressources et utilisateur » en fin de procédure (scénario 7)

## Scenarios

### Scenario 1 — Script de démarrage, résolution, notice, migration P6, méthodes (automatisé)

**Execution** : AUTO — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes ci-dessus | PASS : notice (causes `user`, `backend`, `project`, `owner`, jamais sur un doute) ; refus de concurrence nommé et patch/recréation avec `CL_PREV_OWNER` ; `local-admin` refusé (`hub`) ; `projectApply` (valeur propre écrite, `""` retire, uid refusé) ; interface (node) ; `chown -R` toujours avec `--from=<ancien>` et jamais sans `CL_PREV_OWNER` valide (RS5) ; refus nommés (budget dépassé, stockage qui refuse) ; marqueur non posé en cas d'échec ; `cl.boot` 8 ; sans changement aucun `chown -R` (RS1) ; `defaults.resources` / `run_as` validés par chemin ; `userResourcesInfo` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Ressources de Mes paramètres : projet arrêté appliqué au démarrage, projet en marche notifié

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en `qa-ressources` ; `shell` avec `docker` ; `cat/p1` (sans valeur propre) ouvert, `cat/p2` arrêté — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes paramètres › Défauts › « Ressources et utilisateur des conteneurs » : mémoire docker `8g` ; enregistrer | Bandeau de résultat listant `cat/p1` (en marche) comme à redémarrer ; aucune action lancée d'office | | |
| 2 | Arbre des projets | Pastille « ⟳ à redémarrer » sur `cat/p1` seulement ; infobulle `memory 4g → 8g`, cause « Mes paramètres » ; `cat/p1` : page Exécution avec bandeau de notice | | |
| 3 | `docker inspect -f '{{.HostConfig.Memory}}' <p1>` | Inchangé (4 Gio) : le projet en marche n'est pas modifié (RS7) | | |
| 4 | Arrêter puis Ouvrir `cat/p1` ; `docker inspect` ; arbre | 8 Gio ; la pastille a disparu ; aucun arrêt automatique n'a eu lieu avant | | |
| 5 | Ouvrir `cat/p2` (arrêté, jamais redémarré) ; `docker inspect` | 8 Gio appliqués au démarrage | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Valeur propre du projet : prioritaire, « ↺ » hérite, classement des projets existants (P6)

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : défaut Mes paramètres mémoire `8g` ; `cat/p3` créé avant la mise à jour avec mémoire `2g` (donc valeur propre) — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Page de `cat/p3` › Exécution | Mémoire `2g` affichée comme propre au projet, colonne « hérité (si vide) » = `8g` (source : Mes paramètres) ; les autres champs hérités, sources nommées | | |
| 2 | Arrêter puis Ouvrir `cat/p3` ; `docker inspect` | Toujours 2 Gio (la valeur propre l'emporte) ; aucune notice | | |
| 3 | « ↺ » sur la mémoire ; enregistrer ; Arrêter, Ouvrir | Le champ est vidé ; 8 Gio appliqués au démarrage suivant | | |
| 4 | `gpus` : projet docker créé avec `gpus` ; changer la mémoire ; Arrêter, Ouvrir (recréation) | `gpus` conservé (DeviceRequests inchangé après recréation) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Backend propre : `run_as` et `pod.resources` l'emportent sur Mes paramètres

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : uid de Mes paramètres = 1000 ; le backend docker propre déclare `run_as: {uid: 1500, gid: 1500}` — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Mes paramètres › Défauts › liste des exceptions | Le backend propre est listé comme exception (uid 1500) | | |
| 2 | Page d'un projet de ce backend | uid 1500 en lecture seule, source « backend » ; aucune saisie de l'uid (P2) | | |
| 3 | Console : `projectApply` avec `options.runAs` | Refus nommé « l'utilisateur se règle dans Mes paramètres › Défauts ou dans la fiche du backend » | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Changement d'uid 2000 → 1000 : refus tant qu'un autre projet tourne, puis migration

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : backend docker propre de `qa-ressources` en uid 2000 ; `cat/p1` et `cat/p2` ; un fichier appartenant à root dans `cat/p1` (`sudo touch /space/PROJETS/cat/p1/racine.txt`) — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cat/p1` et `cat/p2` ouverts ; Mes paramètres › uid 1000 / gid 1000 (via le backend propre) ; lire la confirmation | Confirmation : backends concernés, projets en marche, durée proportionnelle au nombre de fichiers | | |
| 2 | Arrêter `cat/p1` seulement ; Ouvrir `cat/p1` | **Refus nommé** : « cat/p2 tourne encore avec l'utilisateur 2000:2000 sur le backend … Arrête-les, puis rouvre cat/p1 » ; rien n'est modifié (`stat -c %u` de `.claude` inchangé) ; `cat/p2` porte la notice, cause `owner` | | |
| 3 | Arrêter `cat/p2` ; Ouvrir `cat/p1` | Phase « propriétaire » avec avancement ; `.claude` et le dossier du projet passent à 1000 ; `racine.txt` reste à root ; `id` dans la session = 1000 | | |
| 4 | Ouvrir `cat/p2` (dossier encore à 2000) | Migration de son dossier au démarrage ; ses fichiers passent à 1000 | | |
| 5 | Avant l'étape 4, lire l'opération du compagnon sur `cat/p2` (explorateur de fichiers) | Refus (code 13) dont le message se termine par « ouvre le projet une fois pour terminer le changement d'utilisateur » | | |
| 6 | Dans `cat/p1` en marche, ouvrir un terminal et un `exec` | Sous l'uid appliqué à l'objet (RS4) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — k8s `claude-qualif` (plateforme) : uid de Mes paramètres appliqué (P4), et `local-admin` figé (P7)

**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `kubectl` sur QUALIF ; identité d'essai sur le backend k8s de la plateforme ; compte admin pour `local-admin` — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Identité d'essai : uid 1000 ; Arrêter, Ouvrir un projet ; `kubectl -n claude-qualif get sts <obj> -o jsonpath='{.metadata.labels.cl\.uid}'` | `1000-1000` ; migration du PVC avec avancement | | |
| 2 | Remettre l'uid à vide (retour 2000) ; Arrêter, Ouvrir | Migration inverse ; label `2000-2000` | | |
| 3 | Connecté en admin (`local-admin`) : Mes paramètres › Défauts | uid en lecture seule « identité du hub de la racine partagée : uid du chart » ; tenter d'enregistrer un `run_as` : refus nommé (`code: hub`) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Sans réglage : aucun changement (RS1) ; retour à vide

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : Mes paramètres vide (remettre à vide les défauts du scénario 2) ; projets existants arrêtés — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Relever `docker inspect` (Memory, NanoCpus, PidsLimit, ShmSize) et l'uid d'un projet ; Arrêter, Ouvrir | Valeurs identiques à la v8.2.3 (4g, 2 cpus, 4096, 256m) ; aucune recréation (même identifiant de conteneur) ; aucune notice | | |
| 2 | Journal du launcher | Aucune ligne `container.resources` ni `project.owner` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — Rendu de la page Défauts et de la notice conformes à la maquette M1 A

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison à une maquette) — **Issues** : #438

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Comparer Mes paramètres › Défauts à `docs/mockup/v8.2.4/ui/user_resources__heritage_ressources_uid.html` (écrans 1 et 2) | Boîte, confirmation d'uid et bandeau de résultat conformes ; rien ne déborde | | |
| 2 | Arbre et page du projet (écrans 3 et 4) ; `local-admin` (écran 6) | Pastille « ⟳ à redémarrer », infobulle, bandeau, colonne « hérité (si vide) », « ↺ », uid en lecture seule lisibles et conformes | | |

**Verdict** : [ ] PASS  [ ] FAIL

### Scenario 9 — `chown` réel : `--from` effectif, lien symbolique non suivi, image busybox

**Execution** : AGENT — **Outils** : shell — **Prerequis** : shell avec `docker` sur l'hôte du backend ; projet factice `cat/p4` migré de 2000 vers 1000 comme au scénario 5 ; image `debian:12` puis `alpine:3` (busybox, sans `find -user` GNU) — **Issues** : #438

**Objectif** : les tests Go simulent `chown` (trace des arguments) ; ce scénario vérifie l'effet réel.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Avant la migration, dans le dossier du projet (hôte, en root) : `touch a.txt autre.txt racine.txt` ; `chown 2000:2000 a.txt` ; `chown 3000:3000 autre.txt` ; `chown 0:0 racine.txt` ; `ln -s /etc/hostname lien` ; `chown -h 2000:2000 lien` ; `ls -ln` | Propriétaires 2000, 3000, 0 ; lien (propriétaire 2000) vers un fichier hors périmètre (`/etc/hostname`, propriétaire root) | | |
| 2 | Changer l'uid 2000 → 1000 (scénario 5), arrêter les autres projets, Ouvrir `cat/p4` ; `ls -ln` sur les mêmes fichiers | `a.txt` = 1000:1000 ; `autre.txt` toujours 3000:3000 ; `racine.txt` toujours 0:0 (`--from` effectif) | | |
| 3 | `stat -c '%u:%g %N' lien` puis `stat -c %u /etc/hostname` | Le lien lui-même est passé à 1000 (`-h`) ; `/etc/hostname` reste à root : la cible hors périmètre n'est pas suivie | | |
| 4 | Journal de démarrage | Phase « propriétaire » avec avancement, sans erreur | | |
| 5 | Répéter 1 à 4 avec un projet sur image `alpine:3` | Mêmes résultats (branche busybox du script) | | |
| 6 | Rouvrir le projet (reprise) | Aucun fichier retouché (`ls -ln` identique) ; ouverture immédiate | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Sans réglage de l'utilisateur, aucun objet modifié ni recréé (RS1)
- [ ] `chown -R` toujours avec `--from` (effet réel vérifié : autres propriétaires et cibles de liens intacts), jamais pendant qu'un autre projet du backend tourne sous un autre uid (RS5)
- [ ] Projet en marche jamais modifié ; notice qui disparaît d'elle-même (RS6, RS7)
- [ ] `local-admin` : uid figé en mode serveur (P7)

## Notes QA

Le hub QUALIF en mode B (refus de démarrer si le `.claude` change de propriétaire) n'est pas rejoué ici faute de hub dédié : constat en PROD si applicable.
