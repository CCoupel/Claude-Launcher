# Procedure de Test — Progression d'ouverture en liste à coches (#466, v8.5.0 LOT-1)

**Version** : 8.5.0.x — **Date** : 2026-12-29 — **Testeur** : QA (agent), puis utilisateur pour le seul jugement visuel

Référence : `contracts/user-backends.md` §5 bis « Liste à coches » (éléments, liste affichable, sonde, déduction, setup, cl.boot 5/6, rendu A), `contracts/desktop-dispatch.md` « v8.5.0 » (`newJob.steps[].items`). Maquette : `docs/mockup/v8.5.0/ui/project_open__progression_coches.html` (M1, proposition A).
Décisions GATE 2 : M1 A (plan complet coché), P2 paquet d'un autre gestionnaire masqué, P3 sonde toutes les 3 s, P1' colonnes sans plafond.
Tests Go et node : `cd ng2 && go test ./core -run '466' -count=1` et `go test ./ui/desktop -run '466' -count=1` (dont `new_job466.js`, qui joue `app.js` et `style.css` sous node).

> Types : `AUTO` = test Go/node ; `AGENT` = rejoué par `qa` ; `HUMAIN` = personne indispensable.

## Prerequis

- [ ] Environnement : QUALIF 8.5.0.x ; identité d'essai `qa-coches` (rôle user) ; backend docker propre à cette identité (hôte avec `docker`), image Debian (`debian:12`) et image Alpine (`alpine:3.20`) disponibles pour le projet
- [ ] Acces : Chrome connecté en `qa-coches` ; shell avec `docker` sur l'hôte du backend (et `kubectl` sur le contexte QUALIF pour le scénario 8)
- [ ] Environnement du projet d'essai (`env.yaml`) : `packages: [jq, make, tree]`, `setup: [{name: "Dépendances", run: ["echo ok"]}, "echo deux"]` ; supprimer les projets d'essai en fin de procédure

## Scenarios

### Scenario 1 — Liste affichable, sonde, déduction, rendu, `items` (automatisé)

**Execution** : AUTO — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes ci-dessus | PASS : `DisplayPackages` miroir de l'étape 4 bis (table commune Go / script `userEnvPkgsTpl`, P2 masqué, 64 au plus) ; script de sonde sur faux `dpkg-query` / `apk` / `rpm` (`install ok installed` ≠ `unpacked`, apt/apk/dnf/none, noms inertes) ; argv = script constant + noms revalidés, jamais root ; transitions (entrée de phase, sonde, phase suivante ⇒ ✓, refus ⇒ ✗, setup `i/n`, cl.boot 5/6) ; colonnes 1/3/4/6 sur 40/80/100/160 colonnes, replis en hauteur, ✗ jamais replié, liste blanche ANSI, zone fermée ; `items` JSON ; `jobSteps` / `jobItems` JS | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — CRITICAL : script de démarrage et `cl.boot` inchangés (automatisé)

**Execution** : AUTO — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `cd ng2 && go test ./core -run 'Critical.*466' -count=1` | PASS : empreinte SHA-256 de `UserBootstrapScript` (3 couples uid:gid) identique à la v8.4.0 ; `userBootVersion` = `8` ; argv de la sonde = `sh -c <script constant> cl-probe <noms validés>` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Image Debian (apt) : le plan se coche pendant la création d'un projet

**Execution** : HUMAIN — **Motif** : acces reseau ou materiel qu'`qa` n'a pas (daemon docker / contexte kubectl indisponibles cote QA, requalifie au cycle QA QUALIF) — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Boîte « Nouveau projet » : source `template` portant l'environnement d'essai, image `debian:12`, créer ; lire le texte de la boîte (`.chk`) toutes les 3 s jusqu'à la fin | Sous l'étape « démarrage » : groupes « Commun » puis « Projet » ; paquets en grille (`ul.grid`), étapes de setup une par ligne ; les coches passent ○ → ◌ → ✓ ; compteurs « Paquets i/n » et « Setup i/n » propres à chaque groupe | | |
| 2 | À l'état final (`done`) | Tous les éléments ✓ ; `jq`, `make`, `tree` listés une seule fois ; setup « 1/2 Dépendances » et « 2/2 echo deux » ✓ | | |
| 3 | `docker exec <ctr> dpkg-query -W -f='${Status}' jq make tree` | `install ok installed` pour chacun (les ✓ ne précèdent jamais l'installation effective) | | |
| 4 | `docker inspect -f '{{index .Config.Labels "cl.boot"}}' <ctr>` | `8` (cl.boot inchangé) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Image Alpine (apk) : même plan, gestionnaire masqué (P2)

**Execution** : HUMAIN — **Motif** : acces reseau ou materiel qu'`qa` n'a pas (daemon docker / contexte kubectl indisponibles cote QA, requalifie au cycle QA QUALIF) — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ajouter à `packages` l'entrée `apt:vim` (autre gestionnaire) ; créer le projet comme au scénario 3 | Les paquets `jq`, `make`, `tree` se cochent ; `vim` n'est ni affiché ni compté dans « Paquets i/n » (masqué, P2) | | |
| 2 | `docker exec <ctr> apk info -e jq make tree` | Les trois sont installés ; `vim` absent | | |
| 3 | `docker exec <ctr> grep -c "autre gestionnaire" /var/log/cl-install.log` | ≥ 1 : le journal cite l'entrée ignorée | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Échec forcé : le ✗ nomme le paquet en défaut

**Execution** : HUMAIN — **Motif** : acces reseau ou materiel qu'`qa` n'a pas (daemon docker / contexte kubectl indisponibles cote QA, requalifie au cycle QA QUALIF) — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `packages: [jq, paquet-inexistant-466]` ; créer le projet (Debian) | La création échoue ; message nommé « paquets introuvables dans les dépôts (nom exact) : paquet-inexistant-466 » | | |
| 2 | Lire la boîte à l'échec | `paquet-inexistant-466` en ✗ (classe `failed`, rouge), « non installé » ; `jq` non ✗ ; aucune étape de setup cochée ✓ ; le projet est conservé arrêté (note « conservé ») | | |
| 3 | Répéter avec un paquet existant mais indisponible (dépôt coupé : `docker network disconnect` du conteneur avant la phase) | ✗ sur le ou les paquets non installés, ✓ sur ceux installés par la sonde finale ; jamais de ✗ sur un nom absent de la liste | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Ouverture d'un projet existant : la sonde tourne sous l'uid, hors phases de paquets elle ne tourne pas

**Execution** : HUMAIN — **Motif** : acces reseau ou materiel qu'`qa` n'a pas (daemon docker / contexte kubectl indisponibles cote QA, requalifie au cycle QA QUALIF) — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Pendant la réouverture : `docker events --filter event=exec_create --since 0s` | Les `exec` de la sonde (`sh -c … cl-probe …`) sont au plus un par 3 s et n'existent que pendant les phases de paquets ; aucun après « setup » | | |
| 2 | `docker events` : l'utilisateur de l'exec (`docker inspect` de l'exec ou `--format`) | Jamais `root` / uid 0 | | |
| 3 | Réouverture d'un conteneur déjà prêt | Tous les éléments ✓ aussitôt (« déjà présent » sur les paquets) ; aucun exec de sonde si aucune phase de paquets n'est observée | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — Rendu visuel : terminal « Ouvrir » (160 colonnes et terminal étroit) et boîte de création

**Execution** : HUMAIN — **Motif** : jugement visuel (rendu, lisibilité, comparaison à la maquette M1 A) — **Issues** : #466

**Objectif** : l'utilisateur vérifie que le plan à coches est lisible et conforme à `docs/mockup/v8.5.0/ui/project_open__progression_coches.html`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Créer un projet avec 40 paquets et 3 étapes de setup ; l'onglet « Ouvrir » plein écran (≥ 160 colonnes) | Plan complet (phases, paquets en colonnes, étapes de setup, titres Commun / Projet) ; la zone de la phase en cours se redessine sur place sans scintillement ni lignes parasites ; durée à droite des phases | | |
| 2 | Même projet, fenêtre réduite (~ 40 colonnes × 16 lignes) | 1 colonne ; repli en hauteur lisible (« ✓ N installés », « … et N autres ◌ ») ; un ✗ jamais replié ; aucun texte renvoyé à la ligne qui casserait le redessin | | |
| 3 | Forcer un échec (scénario 5) et regarder le terminal | ✗ rouge sur le paquet en défaut, la zone est fermée, le message de refus s'écrit en dessous sans écraser la liste | | |
| 4 | Boîte de création (étape « démarrage ») pendant et après une création | Grille de paquets en colonnes (≥ 150 px), étapes une par ligne, zone défilante de 320 px, couleurs ✓ vert / ◌ jaune / ✗ rouge ; conforme à la maquette | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — k8s : cadence d'exec acceptable

**Execution** : HUMAIN — **Motif** : acces reseau ou materiel qu'`qa` n'a pas (daemon docker / contexte kubectl indisponibles cote QA, requalifie au cycle QA QUALIF) — **Issues** : #466

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir un projet avec 40 paquets sur k8s ; compter les `kubectl exec` de la sonde (journal du launcher ou `kubectl get --raw` des audits, sinon horodatage des sorties) pendant les phases de paquets | Un exec de sonde par tour (≈ 3 s) au plus ; la durée totale de l'ouverture n'est pas allongée de plus de quelques secondes par rapport à v8.4.0 ; aucun exec hors phases de paquets | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

## Criteres de Validation

- [ ] Scénarios 1 et 2 (AUTO) : PASS ; le critical « script et cl.boot inchangés » ne se rafraîchit jamais sans nouveau cl.boot
- [ ] Les coches ✓ ne précèdent jamais l'installation effective (apt : `install ok installed`)
- [ ] Un ✗ nomme le paquet en défaut ; aucun ✗ sur un nom hors liste affichable
- [ ] Aucun changement du script de démarrage ni de `cl.boot` (8)
- [ ] Rendu conforme à M1 A (scénario 7, validé par l'utilisateur)

## Notes QA

[Espace pour observations]
