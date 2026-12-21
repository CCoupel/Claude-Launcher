# Procedure de Test — Droits des conteneurs de projets (#436, v8.2.4 LOT-2)

**Version** : 8.2.4.x — **Date** : 2026-12-21 — **Testeur** : QA (agent), puis utilisateur pour le seul jugement visuel

Référence : `contracts/container-security.md` (§2 profil, §4 union, §7 prise en compte, §7.4 PSA, §10 interface), `contracts/desktop-dispatch.md` (v8.2.4).
Tests Go et JS : `cd ng2 && go test ./core ./ui/desktop -run CS436 -count=1` et `go test ./ui/desktop -run 'TestClientDroitsConteneurs436|TestCS436' -count=1`.

> Types : `AUTO` = test Go/node ; `AGENT` = rejoué par `qa` ; `HUMAIN` = personne indispensable.
> P4 : le namespace `claude-qualif` reste en PodSecurity **baseline**, il n'est jamais modifié. Le cas k8s privileged + buildah n'est pas rejoué en QUALIF (constat en PROD).

## Prerequis

- [ ] Environnement : QUALIF, version 8.2.4.x ; identité d'essai `qa-droits` (compte actif, rôle user) et un compte admin ; projets **factices** (`cat/proj-base`, `cat/proj-buildah`) sur un backend docker (docker 29), un backend podman (podman 5.7) et le backend k8s `claude-qualif` de l'identité d'essai
- [ ] Acces : Chrome connecté en administrateur ; `kubectl` sur le contexte QUALIF (lecture + évènements du namespace `claude-qualif`) ; shell avec `docker` et `podman` sur l'hôte des backends
- [ ] Jamais d'affichage d'une valeur de jeton ; le défaut global est remis à la base en fin de procédure (scénario 8)

Dockerfile de référence (`/tmp/dfcs/Dockerfile` dans le projet) :

```
FROM debian:12
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates
```

## Scenarios

### Scenario 1 — Modèle, stockage, union, instantanés, prise en compte, méthodes R1, interface (automatisé)

**Execution** : AUTO — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Lancer les commandes ci-dessus | PASS : 10 capacités admises et refus nommés ; forme canonique et empreinte `cl.sec` ; PSA ; préréglages ; union ; fichier absent ou illisible = base ; manifeste k8s et argv docker/podman de la base identiques à la v8.2.3 ; 13 capacités du préréglage buildah ; `checkCreateArgs` ; patch k8s / recréation docker ; refus PSA nommé ; méthodes R1 et audit ; interface (node) ; `projectSettings.containerSecurity` | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 2 — Défaut global buildah posé depuis la page Comptes (confirmation, audit)

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : `chrome` connecté en administrateur sur https://launcher-qualif.local ; `shell` pour lire `audit.jsonl` (ou la sortie du launcher) — **Issues** : #436

**Objectif** : l'administrateur pose le préréglage buildah comme défaut ; le dialogue demande confirmation, sans liste de projets en marche, et l'écriture est auditée.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Administration › Comptes : lire le bandeau « Droits des conteneurs — défaut pour tous les comptes » | Profil « Base », PSA baseline ; colonne « Conteneurs » = « défaut » pour chaque compte | | |
| 2 | « Modifier le défaut… », préréglage « Construction d'images (buildah) », « Enregistrer… » | Texte de risque (SYS_ADMIN, seccomp/AppArmor) et « s'applique à tous les comptes » ; confirmation avec avant → après, comptes concernés, mention « prochain démarrage de chaque conteneur » ; **aucune liste de projets en marche** | | |
| 3 | Confirmer | Bandeau : « Construction d'images (buildah) », PSA privileged ; avertissement du namespace `claude-qualif` (baseline) ; colonne « défaut » + PSA privileged | | |
| 4 | Lire l'audit | Ligne `containersecurity.default` avec `from` = `caps=;seccomp=RuntimeDefault;apparmor=RuntimeDefault`, `to` = forme canonique buildah (8 capacités, Unconfined x2), auteur admin | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 3 — Référence : base, buildah échoue comme aujourd'hui (docker 29 et podman 5.7)

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : défaut remis à la base (bandeau « Base ») ; projet `cat/proj-base` ouvert sur docker puis sur podman ; `shell` avec `docker`/`podman` — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | `docker exec <conteneur> grep -E 'CapBnd\|Seccomp' /proc/1/status` (puis `podman exec …`) | `CapBnd: 00000000000000cb` (les cinq), `Seccomp: 2` | | |
| 2 | Dans le projet : `sudo buildah --storage-driver vfs --isolation chroot bud -t cs /tmp/dfcs` | Échec (`unshare`/`mount` ou « Operation not permitted »), comme avant #436 | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 4 — Préréglage buildah appliqué au prochain démarrage ; `RUN apt-get` sans `containers.conf` (docker et podman)

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : scénario 2 fait (défaut buildah) ; projet `cat/proj-buildah` sur docker, puis sur podman — **Issues** : #436

**Objectif** : les droits arrivent au démarrage suivant (recréation), 13 capacités, et la construction d'une image avec un `RUN` aboutit sans configuration.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Projet **arrêté** : Ouvrir | Le conteneur est recréé avec le nouveau profil (volume intact, fichiers du projet présents) ; étiquette `cl.sec` = empreinte buildah (`docker inspect -f '{{index .Config.Labels "cl.sec"}}'`) | | |
| 2 | `docker exec <conteneur> grep -E 'CapBnd\|Seccomp' /proc/1/status` (puis podman) | `CapBnd` contient SYS_ADMIN, SYS_CHROOT, SETFCAP, MKNOD, FSETID, KILL, NET_BIND_SERVICE, SETPCAP en plus des cinq (13 capacités) ; `Seccomp: 0` | | |
| 3 | Dans le projet, sans `containers.conf` : `sudo buildah --storage-driver vfs --isolation chroot bud -t cs /tmp/dfcs` | `RUN apt-get` réussit ; image `cs` construite | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 5 — Profil personnalisé sans le jeu par défaut des `RUN` : échec nommé, puis repli documenté

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : accès admin ; projet `cat/proj-buildah` arrêté — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | « Modifier le défaut… » : décocher FSETID, KILL, NET_BIND_SERVICE, SETPCAP (garder SYS_ADMIN, SYS_CHROOT, SETFCAP, MKNOD, seccomp/AppArmor Unconfined) ; enregistrer ; Arrêter puis Ouvrir le projet | Profil « Personnalisé » ; conteneur recréé (9 capacités) | | |
| 2 | `sudo buildah --storage-driver vfs --isolation chroot bud -t cs /tmp/dfcs` | `RUN` en échec : « error setting capabilities for process: operation not permitted » | | |
| 3 | Même commande avec `printf '[containers]\ndefault_capabilities = ["CHOWN","DAC_OVERRIDE","FOWNER","SETGID","SETUID","SYS_CHROOT"]\n' > /tmp/cs.conf` puis `sudo env CONTAINERS_CONF=/tmp/cs.conf buildah …` | Construction réussie (repli documenté, §2.4) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 6 — Surcharge par compte : union avec le défaut, « Suivre le défaut »

**Execution** : AGENT — **Outils** : chrome, shell — **Prerequis** : défaut = {SYS_CHROOT} (réglé par l'admin) ; compte d'essai `qa-droits` actif — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Page Comptes › ligne `qa-droits` › « Droits… » | SYS_CHROOT coché et grisé « acquis par le défaut » ; autres cases libres ; seccomp/AppArmor libres | | |
| 2 | Cocher SYS_ADMIN, seccomp Unconfined ; enregistrer (confirmer) | Droits effectifs = SYS_ADMIN + SYS_CHROOT, seccomp Unconfined, PSA privileged ; colonne « défaut + SYS_ADMIN, seccomp désactivé » | | |
| 3 | Rouvrir « Droits… » ; régler le défaut en {SYS_CHROOT, seccomp Unconfined} puis rouvrir | Seccomp verrouillé à Unconfined (acquis) | | |
| 4 | « Suivre le défaut » | Colonne revient à « défaut » ; entrée retirée ; audit `containersecurity.identity` (`to` = `default`) | | |
| 5 | Compte géré par Helm (ex. `bob` Helm) : « Droits… » | Bouton actif ; son état et son rôle ne changent pas | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 7 — k8s `claude-qualif` (baseline) : refus PSA nommé, projet remis à 0 réplique, sans boucle

**Execution** : AGENT — **Outils** : kubectl, chrome — **Prerequis** : `kubectl` sur le contexte QUALIF ; défaut buildah posé (scénario 2) ; projet `cat/proj-k8s` de `qa-droits` arrêté ; namespace `claude-qualif` **non modifié** (baseline) — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Réglages › backends › test du backend k8s | Étape « PodSecurity du namespace » : avertissement nommé (baseline < privileged), jamais un refus | | |
| 2 | Ouvrir `cat/proj-k8s` | Message nommé : « le namespace claude-qualif applique le profil PodSecurity « baseline » : les droits accordés à ce compte (…) exigent « privileged » … kubectl label namespace … » | | |
| 3 | `kubectl -n claude-qualif get statefulset <obj> -o jsonpath='{.spec.replicas}'` puis, 2 minutes plus tard, `kubectl -n claude-qualif get events --field-selector reason=FailedCreate \| wc -l` | `0` réplique ; pas de nouvelle tentative en boucle (nombre d'évènements stable) | | |
| 4 | Remettre le défaut à la base ; Ouvrir le projet | Le projet démarre (gabarit remis à la base : `capabilities.add` = les cinq, `seccompProfile` RuntimeDefault, annotation `cl.sec` = empreinte de la base) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 8 — Projet en marche lors d'un changement : aucune notice ; retour à la base

**Execution** : AGENT — **Outils** : shell, chrome — **Prerequis** : projet `cat/proj-buildah` OUVERT sur docker (profil base) — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Poser le défaut buildah pendant que le projet tourne | Aucune notice ni bandeau côté utilisateur, aucune liste de projets côté admin ; le conteneur n'est ni arrêté ni modifié (`CapBnd` inchangé = `…cb`) | | |
| 2 | Arrêter puis Ouvrir le projet | `CapBnd` contient désormais les 13 capacités (droits appliqués au démarrage suivant) ; audit `container.security` (`action: recreate`) | | |
| 3 | Remettre le défaut à la base ; Arrêter puis Ouvrir | `CapBnd: 00000000000000cb` ; aucune ligne `container.security` pour ce démarrage | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 9 — Utilisateur sans droit « server » : ni page, ni méthodes ; ligne Exécution statique

**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté en `qa-droits` (rôle user) — **Issues** : #436

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Ouvrir les Réglages | Pas de page Comptes ni bandeau des droits des conteneurs | | |
| 2 | Réglages d'un projet › Exécution | Ligne « Droits du conteneur : <libellé> — fixés par l'administrateur, appliqués au démarrage du projet » ; aucun contrôle de saisie ; aucun « à appliquer » | | |
| 3 | Console du navigateur : appel `containerSecuritySetDefault` | Refus R1 (aucune écriture) | | |

**Verdict** : [ ] PASS  [ ] FAIL

---

### Scenario 10 — Rendu de la page Comptes conforme à la maquette M1 B

**Execution** : HUMAIN — **Motif** : jugement visuel (comparaison à une maquette) — **Issues** : #436

**Objectif** : le bandeau du défaut, la colonne « Conteneurs », le dialogue « Droits… » et le texte de risque sont lisibles et conformes à `docs/mockup/v8.2.4/ui/admin_container_rights__droits_conteneurs.html`.

| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|-------|--------|-----------------|----------------|------|
| 1 | Page Comptes avec un défaut buildah et une surcharge : comparer à la maquette | Bandeau, colonne et pastilles PSA conformes ; rien ne déborde | | |
| 2 | Ouvrir « Modifier le défaut… » puis « Droits… » d'un compte | Droits acquis grisés et lisibles ; texte de risque et PSA en direct compréhensibles | | |

**Verdict** : [ ] PASS  [ ] FAIL

## Criteres de Validation

- [ ] Sans action de l'admin, aucun objet patché ni recréé et aucun changement de comportement
- [ ] `CapBnd` = cinq capacités (base) ou 13 (buildah) selon le profil, jamais `privileged`
- [ ] Aucune notice sur un projet en marche (P2) ; refus PSA nommé et projet à 0 réplique

## Notes QA

Le namespace `claude-qualif` n'est jamais modifié (P4). Le `RUN` sous k8s privileged se constate en PROD après la release.
