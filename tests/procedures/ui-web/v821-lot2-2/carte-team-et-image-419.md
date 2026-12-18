# Procedure de Test — Carte projet utilisateur : Team, version, image (#419)

**Version** : 8.2.1 — **Testeur** : QA (AGENT, Chrome)

## Prerequis
- [ ] QUALIF 8.2.1.x, compte utilisateur de test avec un projet conteneur (k8s puis docker) issu du template (registre d'agents, `.template-source.json`)
- [ ] Une 2e image autorisée dans les Réglages de l'utilisateur

## Scenarios

### Scenario 1 — Carte Team d'un projet ouvert
**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté en utilisateur de test, projet ouvert — **QA Chrome** : oui — **Issues** : #419
| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Sélectionner le projet ouvert, lire la carte Team | Tous les agents du registre, Démarré = pane d'un membre, Actif = actif ; en-tête « tpl vX.Y.Z » | | |

### Scenario 2 — Carte Team d'un projet en marche non ouvert
**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté ; projet démarré puis détaché — **QA Chrome** : oui — **Issues** : #419
| 1 | Détacher l'onglet, relire la carte | Mêmes lignes et même version que scénario 1 ; membres Démarrés « d'après la team » | | |
|---|---|---|---|---|

### Scenario 3 — Image lue depuis env.json
**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : idem — **QA Chrome** : oui — **Issues** : #419
| 1 | Comparer l'image de la carte, de Réglages et de `.claude-launcher/env.json` | Identiques (env.json fait foi) | | |
|---|---|---|---|---|

### Scenario 4 — Changement d'image avec session vivante
**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : projet ouvert (session vivante) — **QA Chrome** : oui — **Issues** : #419
| 1 | Réglages › image : choisir la 2e image, Enregistrer | Boîte de confirmation de recréation (jeton) ; env.json inchangé | | |
|---|---|---|---|---|
| 2 | Refuser | Rien écrit, aucune recréation | | |
| 3 | Recommencer et confirmer | Image appliquée, données du projet conservées, conteneur recréé avec la nouvelle image | | |

### Scenario 5 — Échec du pull : retour arrière
**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : image autorisée mais inexistante dans le registre — **QA Chrome** : oui — **Issues** : #419
| 1 | Appliquer cette image et confirmer | Message `image-rolled-back` ; ancienne image et ancien env.json (et sceau) restaurés ; projet utilisable (k8s et docker) | | |
|---|---|---|---|---|

### Scenario 6 — Cartes admin / host inchangées
**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté en admin — **QA Chrome** : oui — **Issues** : #419
| 1 | Comparer la carte Team admin/host avec la 8.2.1.1 | Visuellement identique | | |
|---|---|---|---|---|

## Criteres de Validation
- [ ] Carte ouverte = carte non ouverte ; image = env.json ; aucune perte de données au changement d'image
