# Contraintes de conception

> Contraintes durables issues des refus/corrections de l'utilisateur, par composant.
> Le planner les respecte, QA les vérifie. Tenu par le CDP.

## team_card
- Les versions (template, claude) ne s'affichent qu'une fois, dans le titre de la carte ; jamais sur chaque ligne. _(v6.2.0, versions_entete)_
- « modèle · effort » reste affiché sur chaque ligne : ne pas le reléguer à l'infobulle. _(v6.2.0, versions_entete — « noms seuls » écartée)_
- Un écart de version se signale par un ⚠ orange en bout de ligne, sans écrire la version sur la ligne. _(v6.2.0, versions_entete — « écart affiché sur la ligne » écartée)_
- Le masquage des inactifs par projet se règle par une icône œil à trois états au bout du titre : ouvert = no hide, fermé = auto hide, grisé = default (suit le réglage global). Pas de bandeau ni de ligne supplémentaire sous le titre, pas d'interrupteur, pas de puce cliquable. _(v6.5.0, masquage_par_projet — A, B, D, E, F écartées)_
- L'œil est le dernier élément de la ligne de titre, aligné à droite ; aucune puce « masquage N s » dans le titre (redondante avec l'œil, le délai est dans l'infobulle). Le mode default doit se distinguer d'un choix du projet au premier coup d'œil. _(v6.5.0, masquage_par_projet_v2)_
- Vocabulaire des trois états : « auto hide », « default », « no hide ». _(v6.5.0, masquage_par_projet)_
- Visibilité forcée d'un teammate (#455) : une seule icône « forcé visible » (bleu accent, sans fond), distincte de l'œil du titre (bouton plein) ; le double-clic force visible ou lève le forçage, il n'existe plus de « caché à la main » ; coque : marque texte, pas d'œil graphique. Refusé sur un projet au masquage désactivé. _(v8.4.0, visibilite_forcee — M1 B ; A, C écartées)_
- Réglage modèle/effort : menu sur la colonne `modèle · effort`, entrée `Défaut (template)` en tête de chaque rubrique ; teamleader : avertissement /model /effort. _(v6.9.0, modele_effort — #250)_
- Réglage modèle/effort accessible depuis tout navigateur, proxy compris, admin et utilisateur : plus de grisage « réglage réservé à la fenêtre native ». _(v8.4.0, #451 T15 — P6, remplace la règle d'accès distant de v6.9.0)_
- Ligne leader : elle affiche la valeur effective du lancement (M2 A), avec sa source en infobulle. Le menu modèle/effort du leader est conservé ; quand une source prioritaire (surcharge du projet, options de claude) rend le choix sans effet, son pied porte « masqué par : … ». _(v8.4.0, #451 T15 — P7)_


## pane_header
- L'état actif / inactif colore tout le bandeau (vert / gris sombre), pas seulement une pastille ou un liseré. _(v6.2.0, etat_activite)_
- La couleur d'état ne dépend pas de la couleur du projet. _(v6.2.0, etat_activite — « teinte du projet » écartée)_
- Coque Linux : une ligne de titre par pane (nom · état). _(v6.2.0, etat_activite)_

## tab_bar
- Teamleaders est isolé à gauche, séparé des onglets de projets, et ne défile pas avec eux. _(v6.2.0, teamleaders_separe)_
- Teamleaders garde son nom (pastille nommée) tant que les onglets de projets tiennent dans la barre ; il se réduit à son icône dès qu'ils débordent. Pas d'icône seule permanente, pas de compteur. _(v6.2.0, teamleaders_separe)_

## project_menu
- L'avancement d'un rafraîchissement s'affiche en bandeau d'étapes en tête des cartes du projet : pas d'indicateur limité à la ligne de l'arbre et au pied de volet, pas de notification flottante. _(v6.2.0, rafraichir_forcer)_
- La fermeture forcée se confirme dans une boîte de dialogue qui liste ce qui sera nettoyé, pas par une question en pied de volet. _(v6.2.0, rafraichir_forcer)_
- Coque Linux : pas de nouvelle touche ; F5 et Suppr sont étendus. _(v6.2.0, rafraichir_forcer)_

## project_layout
- Deux organisations seulement : leader en haut (bandeau de teammates) et leader à gauche (teammates en une puis deux colonnes). _(v6.2.0, organisations)_
- Le choix est un réglage global avec exception par projet ; pas de bascule à la volée par raccourci. _(v6.2.0, organisations)_
- Pas de mise en page libre : un redimensionnement à la main n'est pas conservé. _(v6.2.0, organisations)_

## project_split
- Répartition de l'écran fractionné : 2 projets côte à côte (2 colonnes pleine hauteur) ; 3 projets = 2 en haut + 1 en bas pleine largeur ; 4 projets = 2 × 2. Pas de vues empilées pour 2 projets. _(v8.2.0, ecran_fractionne — A retenue ; « 2 empilés » du GATE 2 remplacé par « 2 côte à côte » sur correction de l'utilisateur, 2026-12-15 ; B, C, D, E écartées)_
- Groupe fractionné encadré dans la barre d'onglets, gardé tant qu'il n'est pas séparé ; 4 projets au plus ; Teamleaders jamais dans un groupe ; coque tmux hors périmètre. _(v8.2.0, ecran_fractionne — P3, P4)_

## launcher_update
- Pas de retour arrière dans l'interface : l'exe garde `.bak-<version>`, le retour arrière est manuel et documenté. _(choix utilisateur 2026-11-20, #218)_

## clone_trust
- Approbation de l'`env.yaml` / `env-template.yaml` d'un dépôt cloné : **redemandée si ces fichiers changent** (ex. `git pull`), sans différences affichées (décision utilisateur 2026-11-20, après re-audit sécurité, remplace « approbation définitive ») ; registre partagé `trust.json` hors projet, état le plus restrictif en cas de désaccord entre registres. _(#215)_

## config_ui
- Chaque option affiche son effet par une pastille à droite du champ (immédiat / réouverture du projet / sessions claude / relance du launcher), pas une colonne dédiée, pas de regroupement des options par effet, pas d'icône en marge. _(v6.6.0, effet_des_options — B, C, D écartées)_
- Au survol, au focus ou à l'appui d'une pastille, une bulle dit précisément quoi relancer et comment (lien « Relancer le launcher » #219, « Rafraîchir » des projets ouverts, procédure de la coque). _(v6.6.0, effet_des_options — révision de A)_
- Après enregistrement, rappel en bandeau limité aux options modifiées ; les actions sont proposées, jamais lancées d'office. _(v6.6.0, H6)_
- Un élément de config caché (jeton…) est masqué par défaut avec un œil dans le champ ; révélé à la demande, re-masqué au clic ou après 30 s ; **même mise en page pour tous les éléments cachés**. Pas de barre d'actions, pas de bulle de valeur, pas d'appui maintenu. _(v6.6.0, element_cache — B, C, D écartées ; H8)_
- La révélation d'un élément caché est refusée depuis un accès web distant (œil grisé, message). _(v6.6.0, H7)_

## attente_teamleader
- L'attente se signale par une pastille texte « ❓ en attente » (arbre, coque, titre de vignette), pas par une couleur seule ni par un réordonnancement. _(v6.7.0, attente_teamleader — B, C écartées)_

## Décisions produit (2026-12-06)

> Décisions utilisateur hors maquette (fonctionnel / backend), consignées ici faute d'autre fichier `DECISIONS.md` du projet.

## project_open_progress
- Progression d'ouverture d'un projet (#335) : groupes titrés « Commun » / « Projet », un compteur par groupe ; jamais de compteur n/m mélangeant setup global et setup projet. Bootstrap : paquets + setup communs, puis paquets + setup du projet. _(2026-12-06, #335)_
- Liste à coches (#466) : un paquet d'un autre gestionnaire que celui de l'image est masqué (ni affiché, ni compté, ni sondé ; cité par le journal d'installation). _(2026-12-29, #466)_
- Liste à coches (#466) : les longues listes de paquets s'affichent en colonnes (autant que la largeur le permet, sans plafond), ni repliées ni masquées ; repli en hauteur seulement au-delà de lignes−4, ✗ jamais replié. _(2026-12-29, #466)_
- Liste à coches (#466) : l'état des paquets est sondé toutes les 3 s. _(2026-12-29, #466)_

## project_backend
- Le backend d'un projet existant n'est pas modifiable (admin comme utilisateur, mêmes règles). Pour en changer : créer un nouveau projet puis supprimer l'ancien ; pas de transfert de dossier entre backends. _(2026-12-06)_
- Suppression sur k8s : le dossier du projet est un point de montage (subPath du PVC) ; « dossier supprimé » = dossier vidé. Le dossier vide est conservé et documenté. Piste LOT-7 : conteneur compagnon de fichiers par utilisateur×backend (#363, à démontrer) ; #355 différé jusqu'à lui. _(2026-12-06, #355, #363)_
- Conteneur compagnon de fichiers (#363, LOT-7) : le PVC du projet est en lecture/écriture multi-nœuds (RWX) par définition. Écritures : le conteneur du projet écrit dans le projet, le compagnon écrit la configuration. Suppression d'un projet cible : suppression validée → suppression du StatefulSet → suppression du dossier projet via le compagnon si la case est cochée → remontage du compagnon sur le PVC du projet (ou suppression du compagnon si compagnon par projet). Le dossier vide actuel (#362, gardé en LOT-6) disparaît avec le compagnon. _(2026-12-06, #363, #362)_

## compagnon de fichiers (v7.2.0, 2026-12-07)

Maquettes retenues (version sans onglets) : `v7.2.0/ui/backend_settings__compagnon.html`, `v7.2.0/ui/project_delete__compagnon.html`, `v7.2.0/architecture/user_backend__compagnon_fichiers.html` ; brouillons `*.propositions.html` conservés dans `_work/mockup/v7.2.0/`.

Contrainte M1 (compagnon, écran 5 « .claude visible », décision utilisateur) : le repli « volume entier » est signalé par une ligne d'info ℹ.

## admin_accounts
- Un compte listé dans `auth.admins` / `auth.users` (Helm) ne peut pas être suspendu ni changé de rôle depuis l'interface ; ses limites restent modifiables. Suspension/révocation arrêtent automatiquement ses projets en marche. Les admins sont soumis aux limites comme tout compte. _(v8.1.0, M1 C, P2/P3/P4)_

## user_vault
- Seuls les jetons (claude, GitHub, `approval.key`) sont chiffrés ; kubeconfig et certificats TLS restent en clair (pas de volume mémoire ni copie éphémère). Windows : clé protégée par DPAPI. _(v8.1.0, M6 A, P5/P6)_
