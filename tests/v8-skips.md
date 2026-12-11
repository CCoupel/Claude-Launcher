# Tests mis en attente par la v8 (`v8-RIEN-A-PERDRE`)

Chaque test testait la pile projet de `App` (retirée, #297 tâche 2). Le comportement doit être re-testé sur l'instance d'identité au lot cible. Aucun `v8-RIEN-A-PERDRE` ne doit rester à la fin du LOT-1.5 (`grep -rn v8-RIEN-A-PERDRE ng2`).

| Test | Fichier | Lot cible |
|---|---|---|
| TestApprobationSuitLeProjet216 | core/projectmove216_test.go | LOT-1.4 |
| TestAucunScellementSiLeDepotAChangeAvantLEcriture | core/envtrust_test.go | LOT-1.4 |
| TestBackendEchecRapideContainerVsLocal216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestBackendImageNonVerifiableRefuse216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestBackendInjoignableBorneAutoriseAvecAvertissement216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestBackendTestAndStatesCalls | ui/desktop/config_struct_test.go | LOT-1.4 |
| TestCloneAvecEnvYamlEcritPending215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestCloneSansEnvAvecSocleResteNone | core/envtrust_test.go | LOT-1.4 |
| TestCloneSansEnvAvecSocleResteNone215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestCloneSansEnvAvecSocleResteNone215 | ui/tmux/source215_test.go | LOT-1.4 |
| TestCloneSansEnvEnregistreNone | core/envtrust_test.go | LOT-1.4 |
| TestCloneSansEnvYamlEnregistreNoneEtEnvApparuRedemande215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestConf275ReglagesEtEnvYAMLParExec | ui/desktop/userconf_test.go | LOT-1.4 |
| TestDeplacementsSimultanesDuMemeProjet216 | core/projectmove216_test.go | LOT-1.4 |
| TestDesktopWebOriginPerCall | ui/desktop/web163_test.go | LOT-1.4 |
| TestDesktopWebTwoClientsShareState | ui/desktop/web163_test.go | LOT-1.4 |
| TestEmpreinteSuitLesEcrituresDuLauncher | core/envtrust_test.go | LOT-1.4 |
| TestEntreePosAvantLeCloneEtRetireeSurEchec215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvLockedAffichage216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvLockedAffichageConteneurEtAutreLauncher216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvTrustAcceptEnvBrutApresRevoir215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvTrustAnswerAcceptIgnoreCancel215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvTrustInfoContenuEtRisque215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvTrustMarqueurDuDepotIgnore | core/envtrust_test.go | LOT-1.4 |
| TestEnvTrustPendingApresClone | core/envtrust_test.go | LOT-1.4 |
| TestEnvTrustRegistrePartageSousLaRacine215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvTrustReponses | core/envtrust_test.go | LOT-1.4 |
| TestEnvTrustScriptsDuDepotSignales215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvTrustTextesDuDepotNeSontJamaisDuHTML215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestEnvYamlBackendInjoignableAutoriseAvecAvertissement216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvYamlEditeurRefuseProjetOuvert216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvYamlRefuseProjetOuvertOuConteneurActif216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEtatInitialExactApresEchecAChaqueEtape216 | core/projectmove216_test.go | LOT-1.4 |
| TestExecApplyEtApprobationNonBloquees216 | ui/desktop/envedit216_unix_test.go | LOT-1.4 |
| TestFullInstallOnFakeRoot | rootbase_test.go | LOT-1.4 |
| TestGardeEstAbsentSurHoteEtProjetDeConfiance215 | ui/tmux/trustguard215_test.go | LOT-1.4 |
| TestGate353DecouvertePerimeeSansEffetSurLesFichiers | ui/desktop/usergate353_test.go | LOT-1.4 |
| TestHideIdlePrioriteProjetSurGlobal209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestIgnoreSansSocleEtF2ConteneurPrendLeSocleCourant | core/envtrust_test.go | LOT-1.4 |
| TestLayoutAppliedBeforeConfigIsWritten | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestLayoutRolledBackWhenConfigCannotBeWritten | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestLayoutToggleRelayoutsImmediately | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestMoveAppelsForgesWeb216 | ui/desktop/move216_test.go | LOT-1.4 |
| TestMoveApprobationSuitLeProjet216 | ui/desktop/move216_test.go | LOT-1.4 |
| TestMoveInfoDestination | core/projectmove_test.go | LOT-1.4 |
| TestMoveProjetOuvertRefuse216 | ui/desktop/move216_test.go | LOT-1.4 |
| TestMoveTrustEntry | core/projectmove_test.go | LOT-1.4 |
| TestNativeLayoutLeftAndSwitchWithoutRestart | ui/desktop/layout153_test.go | LOT-1.4 |
| TestNativeWatcherReappliesOnConfigChange | ui/desktop/layout153_unit_test.go | LOT-1.4 |
| TestOuvertureEnConteneurPendingDemandeAccord215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestOuvertureSurHotePasDeQuestion215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestOuvrirSansApprobation215 | ui/tmux/envtrust215_test.go | LOT-1.4 |
| TestProjectApplyBackendClosed | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestProjectApplyColor | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestProjectApplyEnvKeepsCommentsConflictInvalid | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestProjectApplyHideIdleCarteSansSelect209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestProjectApplyHideIdleEcritureRelecture209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestProjectApplyHideIdleImmediat209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestProjectApplyLayout | ui/desktop/layout153_test.go | LOT-1.4 |
| TestProjectApplyLayoutAllowedOnOpenProject | ui/desktop/layout153_test.go | LOT-1.4 |
| TestProjectApplyRefusedWhenOpen | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestProjectCallsKnownPathOpenElsewhereAndPartial | ui/desktop/config_struct_test.go | LOT-1.4 |
| TestProjectLayoutRoundTrip | ui/desktop/layout153_unit_test.go | LOT-1.4 |
| TestProjectMoveDispatch216 | ui/desktop/projectmove216_test.go | LOT-1.4 |
| TestProjectMoveInfoDestEtResumeAbort216 | ui/desktop/projectmove216_test.go | LOT-1.4 |
| TestProjectSettingsCalls | ui/desktop/config_struct_test.go | LOT-1.4 |
| TestProjectSettingsLayoutFields | ui/desktop/layout153_test.go | LOT-1.4 |
| TestProjectSettingsLivePreviewWritesNothing | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestProjectSettingsShapeAndProvenance | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestRapidTogglesLastClickWins | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestRefusEnvAppelForgeWeb216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestRefusEnvFormeEtListeDesRaisons216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestRegistreBakAvantEcriture | core/envtrust_test.go | LOT-1.4 |
| TestRegistreIllisibleCoque215 | ui/tmux/trustguard215_test.go | LOT-1.4 |
| TestRegistreIllisibleEchecFerme | core/envtrust_test.go | LOT-1.4 |
| TestRegistreIllisibleMessageDeReprise | core/envtrust_test.go | LOT-1.4 |
| TestRegistreIllisibleOuvertureRefusee215 | ui/desktop/envtrust215_test.go | LOT-1.4 |
| TestReglagesAChaudJamaisRefuses216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestRelayoutUsesOneConfigSnapshot | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestReponseReprendLOuverture215 | ui/tmux/trustguard215_test.go | LOT-1.4 |
| TestRetourArriereEnEchecReprendreOuAnnuler216 | core/projectmove216_test.go | LOT-1.4 |
| TestRevereificationRapideAttrapeCeQuiApparaitEntreLesDeuxControles216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestRevoirDepuisF2215 | ui/tmux/trustguard215_test.go | LOT-1.4 |
| TestRunWebServerModeStartsAndQuits | ui/desktop/web183_cov_test.go | LOT-1.4 |
| TestScellementSurLesOctetsEcrits | core/envtrust_test.go | LOT-1.4 |
| TestShareDeadOneAbandonedWritePerFile220 | ui/desktop/share220_test.go | LOT-1.4 |
| TestShareDeadResumesAutomatically220 | ui/desktop/share220_test.go | LOT-1.4 |
| TestShareDeadToggleErrorsWithinTimeout220 | ui/desktop/share220_test.go | LOT-1.4 |
| TestShareSlowButAliveIsNotAnError220 | ui/desktop/share220_test.go | LOT-1.4 |
| TestSuccesSansPerteRenameEtExdevIdentiques216 | core/projectmove216_test.go | LOT-1.4 |
| TestTeamAgentSetDefautSupprimeLeCompagnon250 | ui/desktop/team250_test.go | LOT-1.4 |
| TestTeamAgentSetEffortIncompatibleRefuse250 | ui/desktop/team250_test.go | LOT-1.4 |
| TestTeamAgentSetNativeEcritEtRelitLaCarte250 | ui/desktop/team250_test.go | LOT-1.4 |
| TestTeamAgentSetTeamleaderEcritSettings250 | ui/desktop/team250_test.go | LOT-1.4 |
| TestTeamAgentSetWebLocalAutorise250 | ui/desktop/team250_web_test.go | LOT-1.4 |
| TestTeamToggleRefuseEnNoHide209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestToggleDuringSlowTickLaysOutOnceAndKeepsNewOrganisation | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestToggleUsesAtMostTwoTmuxRoundTrips | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestToggleWithUnreadableWindowIsRetried | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestTransportFailureIsNotATmuxRefusal | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestTrustIllisibleNeBloquePasUnProjetSansEnv | core/projectmove216r_test.go | LOT-1.4 |
| TestUndoRetireLEntreeAvantClone | core/envtrust_test.go | LOT-1.4 |
| TestTeamAgentSetWebDistantRefuse250 | ui/desktop/team250_web_test.go | LOT-1.4 |
| TestTeamAgentSetWebProxyRefuse250 | ui/desktop/team250_web_test.go | LOT-1.4 |

## Déplacement : reclassés LOT-1.4 (justification, une ligne par test)

Le déplacement de l'IDENTITÉ (compagnon, journal `users/<id>/moves.json`, sceau relié) est couvert par `ng2/core/usermove_test.go`, `ng2/specs/move13`, `ng2/core/companionfiles13_test.go` et `ng2/ui/desktop/usermove13_test.go`. Les tests ci-dessous visent la pile NATIVE (App, chemins de l'hôte, journal et registre communs) retrouvée au LOT-1.4 :

- `TestMoveTrustEntry` : registre commun trust.json supprimé : le sceau voyage avec le dossier (specs/move13 pour l'identité)
- `TestMoveInfoDestination` : dialogue « ce qui change » du natif (clé conteneur, conf partagée)
- `TestEtatInitialExactApresEchecAChaqueEtape216` : état initial exact après échec à chaque étape native (assign/conf/history/trust)
- `TestSuccesSansPerteRenameEtExdevIdentiques216` : équivalence rename/EXDEV de l'hôte
- `TestRetourArriereEnEchecReprendreOuAnnuler216` : retour arrière en échec du natif
- `TestApprobationSuitLeProjet216` : approbation du natif par le registre commun supprimé ; identité : specs/move13
- `TestDeplacementsSimultanesDuMemeProjet216` : exclusion de deux déplacements natifs (verrou fichier hôte)
- `TestBlockersRevérifiésAvantDirEtCtr` : revérification des blockers natifs (tmux, conteneur)
- `TestTrustIllisibleNeBloquePasUnProjetSansEnv` : registre commun trust.json illisible : supprimé en v8
- `TestProjectMoveDispatch216` : dispatch App.projectMove natif (containerFix215)
- `TestProjectMoveInfoDestEtResumeAbort216` : projectMoveInfo/Resume/Abort de l'App native
- `TestMoveProjetOuvertRefuse216` : projet natif ouvert dans tmux refusé
- `TestMoveAppelsForgesWeb216` : appels web forgés sur l'App native (bases hôte)
- `TestMoveApprobationSuitLeProjet216` : approbation native (registre commun supprimé) ; identité : specs/move13

## /files et teamAgentSet : reclassés LOT-1.4 (justification, une ligne par test)

Le service de projet est couvert par `ng2/specs/serve13` (en-têtes, plage 206/416, liste, traversée, 503 nommé) et `ui/desktop/files13_test.go` (/files/_admin → 404, segment local-admin). Les tests ci-dessous visent l'ancien espace `_admin` / `app.nodes` / chemins hôte :

- `TestTeamAgentSetWebDistantRefuse250` : refus distant sur chemin hôte de l'App native (l'identifiant v8 est <backend>/<cat>/<proj>)
- `TestTeamAgentSetWebProxyRefuse250` : refus derrière proxy sur chemin hôte de l'App native
