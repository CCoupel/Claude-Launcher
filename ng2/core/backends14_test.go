package core

import (
	"os"
	"testing"
)

// LOT-1.4 (#299, décision utilisateur) — page « Backends » : l'éditeur est UNIQUE, celui des backends de l'IDENTITÉ ; la plateforme n'a plus d'éditeur dans l'UI.
// Non-régression : la DÉCOUVERTE (lecture) des backends de la plateforme par une identité admin reste en place.

func TestBackends14DecouvertePlateformeEnLectureParLAdmin(t *testing.T) {
	s15Setup(t)
	if err := os.WriteFile(BackendsPath(), []byte("backends:\n  plateforme:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: pv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sp := s15Space(t, ccUID, "backends:\n  mien:\n    type: docker\n    host: tcp://93.184.216.35:2376\n    volume: v\n")
	names := func(s Identity) map[string]bool {
		bs, err := s.LoadBackends()
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, b := range bs {
			m[b.Name] = true
		}
		return m
	}
	if got := names(sp); !got["mien"] || got["plateforme"] {
		t.Errorf("utilisateur : %v (ses backends seuls)", got)
	}
	adm := names(sp.WithCaps(AdminCaps))
	if !adm["mien"] || !adm["plateforme"] {
		t.Errorf("admin : %v (les siens ET ceux de la plateforme, en lecture)", adm)
	}
}

// Le chemin du fichier édité pour une identité (admin ou non) est le sien, jamais celui de la plateforme.
func TestBackends14FichierEditeEstCeluiDeLIdentite(t *testing.T) {
	s15Setup(t)
	sp := s15Space(t, ccUID, "backends: {}\n")
	for name, id := range map[string]Identity{"utilisateur": sp, "admin": sp.WithCaps(AdminCaps)} {
		if id.BackendsPath() == BackendsPath() {
			t.Errorf("%s : l'éditeur pointe sur le fichier de la plateforme", name)
		}
	}
}
