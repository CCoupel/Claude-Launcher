package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// LOT-1.4 (#299, décision utilisateur) — page « Backends » : éditeur UNIQUE des backends de l'IDENTITÉ, pour l'admin comme pour tout utilisateur ; plus d'édition des backends
// de la PLATEFORME dans l'UI. L'admin édite SES backends comme alice les siens.

func TestBackends14AdminEditeSesBackendsPasCeuxDeLaPlateforme(t *testing.T) {
	s := sp255Server(t)
	plat := `{"backends": {"plateforme": {"type": "docker", "host": "tcp://93.184.216.34:2376", "volume": "pv"}}}`
	if err := os.WriteFile(core.BackendsPath(), []byte(plat), 0o600); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(core.UsersDir(), "github-3333", "backends.json")
	_ = os.MkdirAll(filepath.Dir(own), 0o700)
	if err := os.WriteFile(own, []byte(`{"backends": {"mien": {"type": "docker", "host": "tcp://93.184.216.35:2376", "volume": "v"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, errMsg, res := ed255Do(t, s, "ccoupel", "configModel", map[string]any{"kind": "backends.yaml"})
	if errMsg != "" || !strings.Contains(raw, "mien") || strings.Contains(raw, "plateforme") {
		t.Fatalf("modèle de l'admin : %.300s (err %q) — ses backends seuls, jamais le fichier de la plateforme", raw, errMsg)
	}
	mt, _ := res["mtime"].(string)
	ch := []any{map[string]any{"op": "set", "at": []string{"backends", "mien", "volume"}, "value": "v2"}}
	if raw, _, res = ed255Do(t, s, "ccoupel", "configApply", map[string]any{"kind": "backends.yaml", "path": "", "mtime": mt, "changes": ch}); res["ok"] == false {
		t.Fatalf("édition de ses backends refusée : %.300s", raw)
	}
	if b, _ := os.ReadFile(own); !strings.Contains(string(b), "v2") {
		t.Errorf("fichier de l'identité de l'admin non modifié : %s", b)
	}
	if b, _ := os.ReadFile(core.BackendsPath()); string(b) != plat {
		t.Errorf("le fichier de la plateforme a été modifié par l'éditeur : %s", b)
	}
}

// Aucune méthode d'édition de la plateforme : l'ancienne sauvegarde du fichier de la plateforme (configSave backends.yaml) ne l'écrit plus, pour personne.
func TestBackends14PasDEditeurPlateforme(t *testing.T) {
	s := sp255Server(t)
	plat := `{"backends": {"plateforme": {"type": "docker", "host": "tcp://93.184.216.34:2376", "volume": "pv"}}}`
	if err := os.WriteFile(core.BackendsPath(), []byte(plat), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"ccoupel", "alice"} {
		_, _, _ = ed255Do(t, s, who, "configSave", map[string]any{"kind": "backends.yaml", "content": "backends: {}\n"})
		if b, _ := os.ReadFile(core.BackendsPath()); string(b) != plat {
			t.Fatalf("%s : le fichier de la plateforme a été réécrit par configSave : %q", who, b)
		}
	}
	raw, _, _ := ed255Do(t, s, "ccoupel", "configFiles", map[string]any{})
	if strings.Contains(strings.ToLower(raw), "plateforme") && strings.Contains(raw, "backends.yaml") && strings.Contains(strings.ToLower(raw), "\"scope\":\"platform\"") {
		t.Errorf("configFiles propose encore un backends.yaml de la plateforme : %.300s", raw)
	}
}
