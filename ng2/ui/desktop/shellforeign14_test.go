package desktop

import (
	"encoding/json"
	"testing"

	"claude-launcher-ng2/core"
)

// Isolation : la coque résout les projets `host/…` dans l'espace de l'identité du POSTE. Un 2e compte web à capacité admin (≠ poste) n'édite pas ces projets :
// refus nommé sur toutes les méthodes de la coque qui prennent un projet (configOpen/Save/Apply/Validate/Files/Model) ; l'identité du poste passe ; ses fichiers globaux (sans path) restent servis.
func TestCoqueRefuseLesProjetsDuPosteAUnAutreAdmin14(t *testing.T) {
	sandbox(t, "", "alpha")
	station := core.StationIdentity()
	other := core.Identity{ID: "github-2222", Caps: core.AdminCaps}
	if other.ID == station.ID || !other.IsAdmin() {
		t.Fatal("fixture : 2e identité admin attendue")
	}
	withPath := json.RawMessage(`{"kind":"project-env","path":"host/TEST/alpha"}`)
	noPath := json.RawMessage(`{"kind":"config.conf"}`)
	for m := range adminShellMethods {
		if instanceServes(other, m, withPath) {
			continue // servi par l'instance de l'appelant : jamais par la coque
		}
		if why := shellForeignProject(other, m, withPath); why == "" {
			t.Errorf("%s : projet du poste accepté d'un autre compte admin", m)
		}
		if why := shellForeignProject(station, m, withPath); why != "" {
			t.Errorf("%s : l'identité du poste est refusée (%s)", m, why)
		}
		if why := shellForeignProject(other, m, noPath); why != "" {
			t.Errorf("%s : fichier global refusé à un admin (%s)", m, why)
		}
	}
	for _, m := range []string{"configOpen", "configSave", "configApply", "configValidate", "configFiles", "configModel"} {
		if !adminShellMethods[m] {
			t.Errorf("%s : n'est plus une méthode de la coque, la garde ne la couvre plus", m)
		}
	}
}
