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
	for _, m := range []string{"configOpen", "configValidate", "configSave", "configModel", "configApply", "secretReveal"} {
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

// secretReveal : un admin qui lit une valeur masquée depuis sa page personnelle n'obtient jamais celle de la plateforme (GITHUB_TOKEN du config.conf) ; sans space, la coque.
// L'instance d'une identité ne révèle rien (son jeton GitHub est dans son coffre, §8) : refus, jamais une valeur.
func TestSecretRevealDUnAdminNeLitPasLaPlateforme450(t *testing.T) {
	adm, _ := core.NewIdentity("github-4242")
	adm = adm.WithCaps(core.CapServer)
	if instanceServes(adm, "secretReveal", scopeArgs(map[string]any{"kind": "backends.yaml", "key": "x"})) {
		t.Error("secretReveal backends.yaml sans space : reste à la coque (comportement inchangé)")
	}
	u := ub257Start(t)
	_, res, e := u.call(t, "alice", "secretReveal", map[string]any{"kind": "config.conf", "key": "GITHUB_TOKEN", "space": "me"})
	if res != nil && res["ok"] == true {
		t.Errorf("l'instance d'une identité a révélé une valeur : %v", res)
	}
	if res["value"] != nil {
		t.Errorf("valeur présente dans la réponse : %v (erreur %q)", res, e)
	}
}
