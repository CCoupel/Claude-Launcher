# Index des maquettes

> Tenu exclusivement par le CDP — convention : `context/COMMON.md` section 14.

## Actives
| Composant | Feature | Fichier | Version | Relation |
|-----------|---------|---------|---------|----------|
| project_open_progress | #466 progression d'ouverture en liste à coches (paquets et setup) — M1 `project_open__progression_coches` (validée 2026-12-29) | v8.5.0/ui/project_open__progression_coches.html | 8.5.0 | complète la progression par groupes Commun / Projet (#335) |
| team_card | #455 visibilité forcée d'un teammate — M1 B forcé visible seul, œil de ligne distinct de celui du titre (validée 2026-12-24) | v8.4.0/ui/team_card__visibilite_forcee.html | 8.4.0 | complète `v6.9.0/ui/team_card__modele_effort.html`, `v6.5.0/ui/team_card__masquage_par_projet_v2.html` |
| config_ui | #451 modèle et effort de Claude par défaut — M2 A deux listes, effectif sur la ligne leader (validée 2026-12-24) | v8.4.0/ui/config_ui__modele_effort_defaut.html | 8.4.0 | complète `v8.1.0/ui/project_settings__jeton_claude.html`, `v8.2.4/ui/user_resources__heritage_ressources_uid.html` |
| milestone_card | #446 carte Milestone : milestones, lots et issues par état — M1 A arbre dépliable avec lots (validée 2026-12-23) | v8.3.0/ui/milestone_card__milestones_issues.html | 8.3.0 | — |
| container_env | #437 étapes setup / on_start, une étape = un shell — B zone de texte à blocs « ## nom » (validée 2026-12-21) | v8.2.4/ui/container_env__etapes_setup.html | 8.2.4 | complète `v6.6.0/ui/clone_trust__approbation_env.html` |
| admin_container_rights | #436 droits des conteneurs de projets — B dans la page Comptes (validée 2026-12-21) | v8.2.4/ui/admin_container_rights__droits_conteneurs.html | 8.2.4 | complète `v8.1.0/ui/admin_accounts__gestion_comptes.html` |
| user_resources | #438 ressources et uid hérités de Mes paramètres — M1 A, boîte dans la page Défauts (validée 2026-12-22) | v8.2.4/ui/user_resources__heritage_ressources_uid.html | 8.2.4 | complète `v8.2.4/ui/admin_container_rights__droits_conteneurs.html` |
| project_split | #404 écran fractionné v2 — 2 côte à côte, 3 = 2+1, 4 = 2×2 (validée 2026-12-15) | v8.2.0/ui/project_split__ecran_fractionne_v2.html | 8.2.0 | complète `v6.2.0/ui/tab_bar__teamleaders_separe.html`, remplace `v8.2.0/ui/project_split__ecran_fractionne.html` |
| admin_accounts | #278/#246 gestion des comptes — C (validée 2026-12-12) | v8.1.0/ui/admin_accounts__gestion_comptes.html | 8.1.0 | — |
| access_request | #278 demande d'accès — B (validée 2026-12-12) | v8.1.0/ui/access_request__demande_acces.html | 8.1.0 | — |
| project_limits | #246 refus de limites — B (validée 2026-12-12) | v8.1.0/ui/project_limits__refus_limites.html | 8.1.0 | — |
| project_settings | #287 jeton claude par projet — A (validée 2026-12-12) | v8.1.0/ui/project_settings__jeton_claude.html | 8.1.0 | complète `v6.6.0/ui/config_ui__element_cache.html` |
| account_registry | #261/#278 états et filtrage du registre — C (validée 2026-12-12) | v8.1.0/conception/account_registry__etats_filtrage.html | 8.1.0 | — |
| user_vault | #279/#287 chiffrement du coffre — A (validée 2026-12-12) | v8.1.0/architecture/user_vault__chiffrement.html | 8.1.0 | — |
| backend_settings | #363 réglages du backend avec compagnon, version sans onglets (validée 2026-12-07) | v7.2.0/ui/backend_settings__compagnon.html | 7.2.0 | — |
| project_delete | #363 suppression d'un projet par le compagnon, version sans onglets (validée 2026-12-07) | v7.2.0/ui/project_delete__compagnon.html | 7.2.0 | — |
| user_backend | #363 compagnon de fichiers par utilisateur × backend (validée 2026-12-07) | v7.2.0/architecture/user_backend__compagnon_fichiers.html | 7.2.0 | — |
| project_tree | #309 cause d'un arrêt visible sur la ligne du projet — B pastille de cause (validée 2026-12-02) | v7.1.1/ui/project_tree__cause_arret.html | 7.1.1 | complète la ligne projet #275 M2 A (non versée à docs/mockup) |
| team_card | #250 modèle et effort d'un teammate — A menu sur « modèle · effort » + entrée Défaut, fenêtre native et web (validée 2026-11-25) | v6.9.0/ui/team_card__modele_effort.html | 6.9.0 | complète `v6.5.0/ui/team_card__masquage_par_projet_v2.html` |
| team_card | #250 modèle et effort d'un teammate — A menu tmux au clic + entrée Défaut, coque tmux (validée 2026-11-25) | v6.9.0/ui/team_card__modele_effort_coque.html | 6.9.0 | complète `v6.5.0/ui/team_card__masquage_par_projet_v2.html` |
| config_ui | #226 effet des options — A pastille + bulle explicative (validée 2026-11-21) | v6.6.0/ui/config_ui__effet_des_options.html | 6.6.0 | complète `v6.1.0/ui/config_ui__interface_structuree.html` |
| config_ui | #227 élément caché — A œil dans le champ, modèle de tous les éléments cachés (validée 2026-11-21) | v6.6.0/ui/config_ui__element_cache.html | 6.6.0 | complète `v6.1.0/ui/config_ui__interface_structuree.html` |
| clone_trust | #215 approbation de l'environnement d'un projet cloné — A résumé + fichiers bruts (validée 2026-11-20) | v6.6.0/ui/clone_trust__approbation_env.html | 6.6.0 | complète `v6.6.0/ui/new_project__base_categorie_source.html` |
| new_project | #214/#215 base, catégorie, source — B source en cartes (validée 2026-11-20) | v6.6.0/ui/new_project__base_categorie_source.html | 6.6.0 | — |
| project_move | #216 déplacer / renommer — B formulaire + ce qui change (validée 2026-11-20) | v6.6.0/ui/project_move__deplacer_renommer.html | 6.6.0 | — |
| launcher_update | #219 relance, bandeau étendu sans retour arrière (validée 2026-11-20) | v6.6.0/ui/launcher_update__relance.html | 6.6.0 | — |
| team_card | #209 v2 œil à droite, bouton enfoncé (validée 2026-11-20) | v6.5.0/ui/team_card__masquage_par_projet_v2.html | 6.5.0 | complète `v6.2.0/ui/team_card__versions_entete.html`, remplace `v6.5.0/ui/team_card__masquage_par_projet.html` |
| team_card | #151 versions en entête (validée 2026-11-15) | v6.2.0/ui/team_card__versions_entete.html | 6.2.0 | complète `v6.1.0/ui/team_card__panes_caches.html` |
| pane_header | #152 état d'activité (validée 2026-11-15) | v6.2.0/ui/pane_header__etat_activite.html | 6.2.0 | — |
| tab_bar | #162 Teamleaders séparé (validée 2026-11-15) | v6.2.0/ui/tab_bar__teamleaders_separe.html | 6.2.0 | — |
| project_menu | #158 rafraîchir / forcer (validée 2026-11-15) | v6.2.0/ui/project_menu__rafraichir_forcer.html | 6.2.0 | complète `v6.1.0/ui/config_ui__interface_structuree.html` |
| project_layout | #153 organisations (validée 2026-11-15) | v6.2.0/ui/project_layout__organisations.html | 6.2.0 | — |
| team_card | panes cachés (#136) | v6.1.0/ui/team_card__panes_caches.html | 6.1.0 | — |
| config_ui | interface structurée (#118) | v6.1.0/ui/config_ui__interface_structuree.html | 6.1.0 | — |

## Obsolètes
| Fichier | Remplacée par | Version |
|---------|---------------|---------|
| v6.5.0/ui/team_card__masquage_par_projet.html | v6.5.0/ui/team_card__masquage_par_projet_v2.html | 6.5.0 |
| v8.2.0/ui/project_split__ecran_fractionne.html | v8.2.0/ui/project_split__ecran_fractionne_v2.html | 8.2.0 |
