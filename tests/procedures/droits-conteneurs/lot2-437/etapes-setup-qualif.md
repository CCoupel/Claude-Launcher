# Procedure de Test — Étapes setup / on_start : une étape = un shell (#437, v8.2.4 LOT-2)

**Version** : 8.2.4.x — **Date** : 2026-12-21 — **Testeur** : QA (agent), puis utilisateur pour le seul jugement visuel

Référence : `contracts/env-steps.md` (§2 forme des éléments, §4 exécution, §5 transport, §6 empreintes, §7 API, §7.1 éditeur M2 B), règles ES1 à ES10.
Tests Go et JS : `cd ng2 && go test ./core ./ui/desktop -run '437' -count=1` (dont `TestClientEditeurEtapes437`, qui joue `settings.js` sous node).

> Types : `AUTO` = test Go/node ; `AGENT` = rejoué par `qa` ; `HUMAIN` = personne indispensable.
> Décisions : P1 les conteneurs de l'admin suivent la même règle ; P2 le `setup` est rejoué une fois à la montée `cl.boot` 6 → 7 ; P3 `name` obligatoire (80 caractères, sans contrôle) ; P4 sous `sh` seuls le libellé et le code sont dits, sous `bash` la commande aussi.

## Prerequis

- [ ] Environnement : QUALIF, version 8.2.4.x ; identité d'essai `qa-droits` (rôle user) et un compte admin ; backends docker, podman et k8s `claude-qualif`
- [ ] Projet factice `cat/proj-steps` (dépôt git quelconque avec un dossier `web/`), image `debian:12` ; un second projet `cat/proj-alpine` sur `alpine:3` (sans bash)
- [ ] Acces : Chrome connecté en `qa-droits` (et en admin pour le scénario 8) ; `kubectl` sur le contexte QUALIF ; shell avec `docker` et `podman` ; lecture du journal `/var/log/cl-install.log` du conteneur et du dossier des marqueurs
- [ ] Jamais d'affichage d'une valeur de jeton

`env.json` de référence du projet (`<projet>/.claude-launcher/env.json`) :

```json
{
  "image": "debian:12",
  "setup": [
    "V=1.23.4\nif [ -n \"$V\" ]; then\n  echo \"$V\" > /tmp/v437\nfi",
    { "name": "Dépendances web", "run": ["cd web", "echo ok > /tmp/web437"] },
    "pwd > /tmp/pwd437"
  ]
}
```

## Scenarios

### Scenario 1 — Types, fusion, empreintes, exécution du script, API, éditeur (automatisé)

**Execution** : AUTO — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes ci-dessus | PASS : empreintes `UserEnvFingerprint` / `setupHash` et marqueurs `setup-<H>` identiques à la v8.2.3 pour des chaînes seules (ES6) ; une étape = un shell, démarrée dans le dossier du projet, sans fuite de `cd` ni de variable (ES1, ES2) ; échec au milieu d'une étape nommé avec code ; repli `sh -e` ; délai par étape 124 ; progression `setup i/n` ; jeton invalide refusé ; refus nommés `setup[i]` / `.run` ; aller-retour des formes ; éditeur `##` (ES10) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — docker puis podman (Debian) : étapes mêlées chaîne multi-lignes et objet

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en `qa-droits` sur https://launcher-qualif.local ; `shell` avec `docker` et `podman` — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Poser l'`env.json` de référence dans `cat/proj-steps`, backend docker ; ouvrir le projet (Chrome) | Ouverture jusqu'à « prêt » ; progression `setup 1/3`, `2/3`, `3/3` visible | | |
| 2 | `docker exec <ctr> cat /tmp/v437 /tmp/web437 /tmp/pwd437` | `1.23.4`, `ok`, et le dossier du **projet** (pas `web/` : le `cd` de l'étape 2 n'a pas fuité) | | |
| 3 | Journal `/var/log/cl-install.log` | Lignes `== setup : 3 étape(s)`, `-- setup 1/3 : V=1.23.4`, `-- setup 2/3 : Dépendances web`, `-- setup 3/3 : pwd > /tmp/pwd437` | | |
| 4 | Répéter 1 à 3 avec le backend podman | Mêmes résultats | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Échec nommé au milieu d'une étape, et délai par étape

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en `qa-droits` ; `shell` avec `docker` — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Remplacer l'étape 2 par `{"name":"Installation de Go","run":["echo avant","test -f /absent437","echo apres"]}` ; ouvrir | Échec : message `setup en échec : Installation de Go — test -f /absent437 (code 1)` suivi du renvoi au journal ; le projet n'est pas « prêt » ; ni `echo apres` ni l'étape 3 n'ont été joués | | |
| 2 | Corriger l'étape ; poser `timeouts.setup_command: 2` et une étape `{"name":"Trop longue","run":["sleep 30"]}` ; ouvrir | Message `setup en échec : Trop longue — délai de 2 s dépassé (code 124)` ; ni blocage ni attente de 30 s | | |
| 3 | Retirer l'étape lente ; rouvrir | Prêt ; le setup est rejoué (il n'avait jamais abouti) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Image sans bash (alpine:3) : repli sh -e

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en `qa-droits` ; `shell` avec `docker` — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cat/proj-alpine` : `{"image":"alpine:3","setup":["V=1\nif [ \"$V\" = 1 ]; then echo ok > /tmp/a437; fi",{"name":"Étape objet","run":["cd /tmp","pwd > /tmp/b437"]}]}` ; ouvrir | Prêt ; `/tmp/a437` = `ok`, `/tmp/b437` = `/tmp` | | |
| 2 | Ajouter une étape `{"name":"Échec sous sh","run":["false","echo non"]}` ; ouvrir | Message `setup en échec : Échec sous sh (code 1)` (sans la commande, P4) ; `echo non` non joué | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — k8s claude-qualif, même projet Debian

**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté en `qa-droits` ; `kubectl` sur le contexte QUALIF (namespace `claude-qualif`) — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Le projet `cat/proj-steps` (`env.json` de référence) sur le backend k8s ; ouvrir | Prêt ; progression `setup 1/3` à `3/3` | | |
| 2 | `kubectl -n claude-qualif exec <pod> -- cat /tmp/v437 /tmp/web437 /tmp/pwd437` | `1.23.4`, `ok`, dossier du projet | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Projet existant à chaînes d'une ligne : rejoué une fois à la montée cl.boot 7, puis plus

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en `qa-droits` ; `shell` avec `docker` ; un projet docker créé AVANT la mise en QUALIF de 8.2.4 (setup de chaînes d'une ligne, marqueur `setup-<H>` déjà posé) — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Noter le marqueur `setup-<H>` ; ouvrir le projet une première fois après la mise à jour | Le démarrage monte `cl.boot` 6 → 7 ; le setup est rejoué **une seule fois** (P2) ; marqueur `setup-<H>` identique (H inchangé, ES6) | | |
| 2 | Arrêter puis rouvrir | Setup **non** rejoué (aucune ligne `-- setup` nouvelle au journal) ; marqueur inchangé | | |
| 3 | Renommer une étape objet (champ `name`) ; arrêter puis rouvrir | Setup non rejoué (le nom ne compte pas dans l'empreinte) | | |
| 4 | Scinder une étape en deux ; arrêter puis rouvrir | Setup rejoué (les frontières comptent) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Éditeur Projet › Environnement : texte, blocs, échappement, relecture de env.json

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en `qa-droits` ; `shell` pour relire `env.json` — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Réglages du projet › Environnement › setup : saisir plusieurs lignes SANS `##` (`V=1`, `echo $V`) ; enregistrer | Résumé « Lecture : 1 étape … un seul shell » ; `env.json` : `"setup": ["V=1\necho $V"]` (une chaîne) | | |
| 2 | Ajouter un bloc `## Dépendances web` + 2 commandes, un bloc `##` + 1 commande ; enregistrer | `env.json` : l'objet `{"name":"Dépendances web","run":[…]}` puis la chaîne ; ordre conservé | | |
| 3 | Ajouter une ligne `\## titre` dans une étape ; enregistrer ; relire `env.json` puis rouvrir l'éditeur | `env.json` contient la ligne `## titre` (sans le `\`) ; l'éditeur la réaffiche `\## titre` | | |
| 4 | Ouvrir puis enregistrer sans modifier | Aucune écriture (`env.json` inchangé, mtime identique) | | |
| 5 | Poser `## Vide` sans commande ; enregistrer | Refus nommé avec le numéro de ligne ; fichier inchangé | | |
| 6 | Nom de 81 caractères, puis nom contenant un caractère de contrôle | Refus nommés ; fichier inchangé | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — Conteneur de l'admin : même règle (P1)

**Execution** : AGENT — **Outils** : shell, kubectl — **Prerequis** : `shell` avec accès au launcher admin de QUALIF ; un projet de l'admin avec le `env.json` de référence — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir le projet en tant qu'admin (backend conteneur) | Prêt ; `/tmp/pwd437` = dossier du projet ; chaque étape dans son shell (`bootstrap.sh`) | | |
| 2 | Échec volontaire dans l'étape 2 | Message nommé avec code ; non prêt | | |
| 3 | `on_start` : `[{"name":"Hook","run":["echo hi > /tmp/h437","false","echo non"]}]`, ouvrir un projet | Note `on_start en échec : Hook (code 1)` ; `echo non` non joué | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 9 — Écran d'approbation d'un dépôt cloné avec des étapes objets (rendu M2 B)

**Execution** : HUMAIN — **Motif** : jugement visuel (rendu, lisibilité, comparaison à la maquette M2 B) — **Issues** : #437

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Cloner un dépôt dont `env.json` contient des étapes objets et des chaînes multi-lignes ; ouvrir l'écran d'approbation | Une ligne par étape, libellé lisible, commandes de l'étape visibles ; le total d'exécutions annoncé compte les ÉTAPES | | |
| 2 | Comparer à la maquette M2 B (`docs/mockup/`) | Conforme à la maquette retenue | | |
| 3 | Éditeur Projet › Environnement : lisibilité du résumé « Lecture : … » et de la règle « ## » | Compréhensible sans lire le contrat | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénario 1 PASS ; chaînes seules : aucune empreinte ni marqueur changé (ES6)
- [ ] Une étape = un shell ; `cd` et variables ne fuient pas (ES1, ES2)
- [ ] Échecs et délais nommés (code 1, 124) ; repli `sh -e` sans bash
- [ ] Éditeur et `env.json` conformes au §7.1 ; liste inchangée = aucune écriture
- [ ] Aucune régression : un projet de chaînes d'une ligne se comporte comme en v8.2.3 (hors rejeu unique P2)

## Notes QA

(observations)
