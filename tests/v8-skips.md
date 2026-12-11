# Tests mis en attente par la v8 (`v8-RIEN-A-PERDRE`)

Chaque test testait la pile projet de `App` (retirée, #297 tâche 2). Le comportement doit être re-testé sur l'instance d'identité au lot cible. Aucun `v8-RIEN-A-PERDRE` ne doit rester à la fin du LOT-1.5 (`grep -rn v8-RIEN-A-PERDRE ng2`).

| Test | Fichier | Lot cible |
|---|---|---|
| TestBackendTestAndStatesCalls | ui/desktop/config_struct_test.go | LOT-1.4 |
| TestProjectSettingsCalls | ui/desktop/config_struct_test.go | LOT-1.4 |
| TestProjectCallsKnownPathOpenElsewhereAndPartial | ui/desktop/config_struct_test.go | LOT-1.4 |
| TestEnvYamlRefuseProjetOuvertOuConteneurActif216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvYamlEditeurRefuseProjetOuvert216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvLockedAffichage216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvLockedAffichageConteneurEtAutreLauncher216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestEnvYamlBackendInjoignableAutoriseAvecAvertissement216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestBackendImageNonVerifiableRefuse216 | ui/desktop/envedit216_test.go | LOT-1.4 |
| TestExecApplyEtApprobationNonBloquees216 | ui/desktop/envedit216_unix_test.go | LOT-1.4 |
| TestRefusEnvFormeEtListeDesRaisons216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestBackendInjoignableBorneAutoriseAvecAvertissement216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestRefusEnvAppelForgeWeb216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestReglagesAChaudJamaisRefuses216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestRevereificationRapideAttrapeCeQuiApparaitEntreLesDeuxControles216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestBackendEchecRapideContainerVsLocal216 | ui/desktop/envguard216_test.go | LOT-1.4 |
| TestCloneSansEnvYamlEnregistreNoneEtEnvApparuRedemande215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestRegistreIllisibleOuvertureRefusee215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestOuvertureEnConteneurPendingDemandeAccord215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestOuvertureSurHotePasDeQuestion215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestEnvTrustInfoContenuEtRisque215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestEnvTrustAnswerAcceptIgnoreCancel215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestEnvTrustAcceptEnvBrutApresRevoir215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestEnvTrustTextesDuDepotNeSontJamaisDuHTML215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestEnvTrustScriptsDuDepotSignales215 | ui/desktop/envtrust215_test.go | LOT-1.2 tâche 4 |
| TestProjectApplyHideIdleEcritureRelecture209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestHideIdlePrioriteProjetSurGlobal209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestTeamToggleRefuseEnNoHide209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestProjectApplyHideIdleImmediat209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestProjectApplyHideIdleCarteSansSelect209 | ui/desktop/hideidle209_test.go | LOT-1.4 |
| TestLayoutToggleRelayoutsImmediately | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestToggleDuringSlowTickLaysOutOnceAndKeepsNewOrganisation | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestToggleWithUnreadableWindowIsRetried | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestToggleUsesAtMostTwoTmuxRoundTrips | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestLayoutAppliedBeforeConfigIsWritten | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestLayoutRolledBackWhenConfigCannotBeWritten | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestRapidTogglesLastClickWins | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestTransportFailureIsNotATmuxRefusal | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestRelayoutUsesOneConfigSnapshot | ui/desktop/layout153_latency_test.go | LOT-1.4 |
| TestProjectSettingsLayoutFields | ui/desktop/layout153_test.go | LOT-1.4 |
| TestProjectApplyLayout | ui/desktop/layout153_test.go | LOT-1.4 |
| TestProjectApplyLayoutAllowedOnOpenProject | ui/desktop/layout153_test.go | LOT-1.4 |
| TestNativeLayoutLeftAndSwitchWithoutRestart | ui/desktop/layout153_test.go | LOT-1.4 |
| TestProjectLayoutRoundTrip | ui/desktop/layout153_unit_test.go | LOT-1.4 |
| TestNativeWatcherReappliesOnConfigChange | ui/desktop/layout153_unit_test.go | LOT-1.4 |
| TestMoveProjetOuvertRefuse216 | ui/desktop/move216_test.go | LOT-1.3 |
| TestMoveAppelsForgesWeb216 | ui/desktop/move216_test.go | LOT-1.3 |
| TestMoveApprobationSuitLeProjet216 | ui/desktop/move216_test.go | LOT-1.3 |
| TestProjectMoveDispatch216 | ui/desktop/projectmove216_test.go | LOT-1.3 |
| TestProjectMoveInfoDestEtResumeAbort216 | ui/desktop/projectmove216_test.go | LOT-1.3 |
| TestProjectSettingsShapeAndProvenance | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
| TestProjectSettingsLivePreviewWritesNothing | ui/desktop/projsettings_contract_test.go | LOT-1.4 |
