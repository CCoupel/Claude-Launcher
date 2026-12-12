package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

// #365 → v8 (#299) : la cible de suppression d'un projet du poste vient de l'instance de l'identité (hostDeleteTarget) — plus de
// cible par chemin dans la coque. Reprend I3 / m3 / « hors racines » de lot3cache365_test.go (cibles admin par chemin, supprimées).
// « Projet contenant un autre projet connu » : sans objet — l'identifiant impose exactement <catégorie>/<projet> (Depth 2), un dossier
// qui en contient un autre n'a pas d'identifiant ; la profondeur est testée par core.TestGuardDeleteDirDepth361.
func TestCibleSuppressionHoteProfondeurEtGarde365(t *testing.T) {
	base := base214(t)
	_ = os.MkdirAll(filepath.Join(base, "cat", "proj"), 0o755)
	var r recorder
	a := newApp(t, r.emit)
	t.Cleanup(func() { a.Stop() })
	u := a.local.get(core.StationIdentity(), "")
	guard := func(tg core.DeleteTarget, dir string) error {
		return core.GuardDeleteDirDepth(context.Background(), core.LocalDeleteFS{}, dir, tg.Roots, tg.Protect, tg.Depth)
	}
	tg, _, _, _, ok := u.deleteTarget(id214("TEST", "alpha"))
	if !ok {
		t.Fatal("projet du poste sans cible")
	}
	if tg.Depth != 2 || tg.Dir != filepath.Join(base, "TEST", "alpha") {
		t.Errorf("cible = Dir %s Depth %d (attendu <base>/TEST/alpha, 2)", tg.Dir, tg.Depth)
	}
	if err := guard(tg, tg.Dir); err != nil {
		t.Errorf("projet connu refusé : %v", err)
	}
	for name, p := range map[string]string{"catégorie entière": filepath.Join(base, "TEST"), "racine PROJETS": base, "hors racines": t.TempDir()} {
		if err := guard(tg, p); err == nil {
			t.Errorf("%s (%s) : suppression acceptée", name, p)
		}
	}
	// pas de cible : projet inexistant, identifiant forgé (sortie de la racine, mauvaise forme)
	for _, id := range []string{id214("TEST", "inconnu"), "host/TEST/../../x", "host/TEST", "host/../x/y", "d/cat/proj", ""} {
		if _, _, _, _, ok := u.deleteTarget(id); ok {
			t.Errorf("%q : cible acceptée", id)
		}
	}
}
