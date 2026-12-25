package desktop

import (
	"testing"

	"claude-launcher-ng2/core"
)

// #450 : un compte admin (identité autre que celle du poste) règle sa souris, ses teams, etc. comme tout utilisateur — « Mes paramètres › Launcher » (space: "me")
// va à l'instance de son identité ; la page « Plateforme » (sans space) garde le config.conf de la plateforme par la coque.
func TestReglagesPersonnelsDUnAdminVontALIdentite450(t *testing.T) {
	station := core.StationIdentity()
	adm, _ := core.NewIdentity("github-4242")
	adm = adm.WithCaps(core.CapServer)
	if !adm.IsAdmin() || adm.ID == station.ID {
		t.Fatalf("préparation : admin=%v id=%s station=%s", adm.IsAdmin(), adm.ID, station.ID)
	}
	user, _ := core.NewIdentity("github-4343")
	for _, m := range []string{"configOpen", "configValidate", "configSave", "configModel", "configApply"} {
		for _, kind := range []string{"config.conf", "env.yaml"} {
			me := scopeArgs(map[string]any{"kind": kind, "space": "me"})
			plat := scopeArgs(map[string]any{"kind": kind})
			if !instanceServes(adm, m, me) {
				t.Errorf("%s %s space=me : l'admin doit être servi par l'instance de son identité", m, kind)
			}
			if instanceServes(adm, m, plat) {
				t.Errorf("%s %s sans space : la page Plateforme reste à la coque (config.conf de la plateforme)", m, kind)
			}
			if instanceServes(station, m, me) {
				t.Errorf("%s %s space=me : l'identité du poste garde la coque (ses projets natifs lisent config.conf)", m, kind)
			}
			if !instanceServes(user, m, plat) || !instanceServes(user, m, me) {
				t.Errorf("%s %s : un utilisateur est toujours servi par son instance", m, kind)
			}
		}
		if instanceServes(adm, m, scopeArgs(map[string]any{"kind": "registry.json", "space": "me"})) {
			t.Errorf("%s registry.json space=me : réservé à la coque", m)
		}
	}
}
