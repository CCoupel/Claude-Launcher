# Handoff test-writer — LOT-3 v7.1.1 (#309 #325 #320)

## Résumé
- #325 : `milestone325_test.go` (règle stricte : sans due_on jamais en cours / à publier ; daté ; 10 phases du panneau ; carte) + `milestone_test.go` mis à jour (CHANGED #325 documenté). VERT sur HEAD (8ed59f4 déjà livré).
- #320 : `usernits320_test.go` (nit 1 aptupd, nit 3 `pods "x" not found`, nit 4 pas de rejeu sur stdout) ; nit 6 projFlash : `ui/desktop/testdata/cause_arret309.js` (ROUGE tant que app.js n'échappe pas `\`) ; nits 7-8 corrigés dans les tests (`userproject_gone_dev_test.go`, `usertools_bounded_dev_test.go`, `config_struct_test.go` : plus de seuil de durée, preuve déterministe). Nit 2 couvert LOT-2 ; nit 5 (commentaire) non testable.
- #309 : `usercause309_test.go` (core) **aligné sur l'API réelle de dev-backend (userfail.go : FailKindOf, NewProjectFail, writeFail, ClearFail)**, sans build tag. **1 ROUGE légitime** : `FailKindOf("gh n'est pas disponible dans les dépôts de l'image … sans gh")` rend `other` ; le contrat §5 bis/§6 en fait un « outils manquants » (`tools`, variante norepo) → ajouter « gh n'est pas disponible » à la nature `tools`. `ui/desktop/usercause309_test.go` : champs json `failKind/failMsg/failAt` omitempty sur `userRow` + app.js réel (pastille, ligne « dernier échec », échappement) : ROUGE attendu.

## API #309 supposée (envoyée à dev-backend)
`ProjectFail{Kind,Msg,At}` json kind/msg/at ; `ProjectMeta.Fail *ProjectFail` `fail,omitempty` ; `ClassifyFail(msg) string` ; `FailLabel(kind) string` ; `Engine.SetUserFail(cat,name,ProjectFail)` (kind inconnu → other, msg tronqué à 300 car.) ; `Engine.ClearUserFail(cat,name)` (aucune écriture sans cause) ; k8s = patch annotation `cl.meta` sans exec ; la cause survit à `SetUserDisplay`. Classification supposée d'après les messages existants (« outils manquants » / « gh n'est pas disponible… » → tools ; « stockage… accessible en écriture / autre utilisateur » → storage ; « démarrage trop long » → timeout ; « privilèges » → privs).
Non couvert en auto : branche docker/podman (state.json avant `stop`, relecture du journal, cache 5 min), effacement par OpenUserProject réussi — fakes docker trop fragiles ; à ajouter avec l'API dev-backend si utile. Couverts par la procédure HUMAIN.

## Procédure HUMAIN
`tests/procedures/ui-desktop/cause-arret-milestone-309-325/` : scénarios 1-2 (#309), 3 (#325) HUMAIN ; 4 AUTO. Aucun QA-CHROME (jugement visuel / comparaison à un panneau externe). VALID-HUMAINE : #309 #325.
