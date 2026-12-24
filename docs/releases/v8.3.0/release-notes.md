# Release v8.3.0 - Backends k8s cohérents, ⟳ qui relit tout, milestones partagés

**Date** : 2026-12-24

La 8.3.0 regroupe quatre lots : changement d'uid d'exécution sans casser les projets (#444), backends k8s cohérents
entre admin et utilisateurs (#445), ⟳ qui relit toutes les méta-données du projet (#448) et carte Milestone sur une
source partagée (#446).

## ⚠️ Changement de comportement : backends k8s

Un backend `k8s` propre exige désormais `namespace` **et** `pvc`, pour toute identité, admin compris. `volumes` ne
remplace pas `pvc`.

- Un `backends.json` qui ne respecte pas cette règle est refusé **en entier** : ses backends propres ne sont pas chargés,
  la plateforme reste disponible, et le message nomme le backend et le champ manquant.
- `backends.json` illisible ou JSON invalide refuse le démarrage avec une erreur nommée. Absent, il n'ajoute aucun réglage.

**Avant la mise en PROD** : corrigez ou supprimez les backends k8s incomplets (« Mes paramètres › Backends »). Sinon, les
projets qui les utilisent perdent ce backend.

## Nouveautés

### ⟳ relit tout le projet (#448)
« ⟳ Rafraîchir » (ou `F5` sur le projet) relit conteneur ou pod, git, milestones, dernière conversation, connexion claude,
réglages d'affichage et état du backend. Chaque étape finit `ok` ou `err` avec sa cause et l'heure de la dernière lecture.
Entre deux ⟳ du même projet, il faut attendre 30 s : le bouton affiche le décompte. La consommation du compte a son
propre bouton.

### Carte Milestone en arbre (#446)
Milestones, lots, sous-lots et issues par état, dépliables. « SANS PHASE » devient « SANS ÉTAT » ; « FERMÉE » est conservé.

### Milestones partagés (#446)
Un seul relevé par dépôt sert la carte, la coque tmux et le badge. Sur le poste, il est dans
`claude-launcher-cache/milestones/`. En mode serveur, il est mémorisé par compte, et une instance ne voit jamais les
données d'un autre compte.

### uid d'exécution (#444)
Changer l'uid d'un backend ne recrée plus le compagnon des projets. Un compagnon recréé plus de 3 fois en automatique
passe en erreur « boucle » ; il reste utilisable jusqu'à une action manuelle.

## Corrections

- Un refus de `backends.json` ne supprime plus les compagnons des backends propres existants (#445).
- Une étape du ⟳ en erreur reste affichée avec sa cause et sa date, y compris quand le backend est injoignable (#448).
- Un délai imposé par GitHub (quota) est respecté et affiché avec l'heure du prochain essai (#446, #448).

## Migration

1. Avant la mise à jour : vérifiez vos backends `k8s` (namespace et pvc présents).
2. Helm : mettez à jour l'image de la release. Aucune autre action n'est requise si le point 1 est satisfait.
3. Poste : installez la nouvelle version. `milestones-v2.json` est lu une version en repli, puis effacé.

## Liens

- [Journal des changements](../../../CHANGELOG.md)
- [Changements de contrats](../../../contracts/CHANGELOG.md)
- [Règle des backends utilisateur](../../../ng2/docs/backends-utilisateur.md)
