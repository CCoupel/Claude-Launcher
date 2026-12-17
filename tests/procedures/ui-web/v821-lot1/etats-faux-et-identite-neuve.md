# Procedure de Test — États faux de la prod 8.2.0 (#416 #400 #393 #417) et identité neuve (F1)

**Version** : 8.2.1 — **Date** : 2026-12-17 — **Testeur** : QA (AGENT), utilisateur (F1)

## Prerequis
- [ ] QUALIF 8.2.1.1 (`https://coupel.net/claude-qualif/`), compte admin et compte utilisateur de test
- [ ] Aucune action PROD

## Scenarios

### Scenario 1 — Pas de fausse alerte claude, projet ouvert et non ouvert (#416)
**Execution** : AGENT — **Outils** : chrome, kubectl — **Prerequis** : `chrome` connecté sur QUALIF, compte de test avec `/login` claude fait dans le conteneur — **QA Chrome** : oui — **Issues** : #416
| Etape | Action | Resultat Attendu | Resultat Obtenu | OK ? |
|---|---|---|---|---|
| 1 | Ouvrir un projet, lire les bandeaux | Aucun « claude sans jeton » | | |
| 2 | Carte d'un projet non ouvert | Pas de note `claude-absent` | | |
| 3 | Même test sans `.credentials.json` ni jeton | Note conservée | | |

### Scenario 2 — Bandeau admin (#400)
**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté en admin web — **QA Chrome** : oui — **Issues** : #400
| 1 | Admin sans jeton ni login : bandeaux | « claude sans jeton » affiché | | |
|---|---|---|---|---|
| 2 | Admin avec `/login` | Aucun bandeau claude-absent | | |

### Scenario 3 — Aucun « backend host injoignable » en pod (#393)
**Execution** : AGENT — **Outils** : chrome — **Prerequis** : `chrome` connecté en admin — **QA Chrome** : oui — **Issues** : #393
| 1 | Réglages › Backends, bandeaux, attendre 6 min | Pas de backend « host » implicite, pas d'alerte | | |
|---|---|---|---|---|

### Scenario 4 — Version du template stable (#417)
**Execution** : AGENT — **Outils** : chrome, javascript — **Prerequis** : `chrome` connecté en admin web (identité ≠ poste) — **QA Chrome** : oui — **Issues** : #417
| 1 | Relever l'en-tête de la carte Team toutes les 10 s pendant 2 min | Valeur constante | | |
|---|---|---|---|---|

### Scenario 5 — Identité neuve : première connexion GitHub (F1)
**Execution** : HUMAIN — **Motif** : compte réel GitHub (première connexion) — **QA Chrome** : non — **Issues** : #416
| 1 | Première connexion, ouvrir un projet | Aucune erreur, aucun bandeau faux | | |
|---|---|---|---|---|
| 2 | `kubectl exec` : `ls -ldn <id>/.claude` sur le volume | Propriétaire 2000:2000 ; monté en lecture seule dans le compagnon | | |

## Criteres de Validation
- [ ] Aucun faux bandeau (claude, host, version) ; identité neuve fonctionnelle
