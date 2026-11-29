package desktop

import (
	"testing"

	"claude-launcher-ng2/core"
)

// #275 : deux projets de même nom sur des backends / catégories différents ne partagent ni couleur, ni organisation, ni masquage.
func TestUserConfigDisplayNoNameCollision(t *testing.T) {
	t.Parallel()
	u := &userSpace{}
	a := core.UserProject{Backend: "k1", Category: "web", Project: "api"}
	b := core.UserProject{Backend: "d1", Category: "web", Project: "api"}
	c := core.UserProject{Backend: "k1", Category: "ops", Project: "api"}
	rd := func(p core.UserProject, col, lay, hi string) {
		u.rememberDisplay(core.UserProjectID(p.Backend, p.Category, p.Project), &col, &lay, &hi)
	}
	rd(a, "10", "left", "auto")
	rd(b, "20", "top", "none")
	u.proj.mu.Lock()
	u.proj.disc = map[string]*userDisc{"k1": {projects: []core.UserProject{{Backend: "k1", Category: "ops", Project: "api", Color: "30"}}}}
	u.proj.mu.Unlock()

	if got := u.colorOf(a); got != "10" {
		t.Errorf("couleur a = %q, attendu 10", got)
	}
	if got := u.colorOf(b); got != "20" {
		t.Errorf("couleur b = %q, attendu 20", got)
	}
	if got := u.colorOf(c); got != "30" {
		t.Errorf("couleur c = %q, attendu 30", got)
	}
	cfg := u.config()
	ia, ib, ic := core.UserProjectID("k1", "web", "api"), core.UserProjectID("d1", "web", "api"), core.UserProjectID("k1", "ops", "api")
	if cfg.LayoutOf(ia) != "left" || cfg.LayoutOf(ib) != "top" {
		t.Errorf("organisation : a=%q b=%q", cfg.LayoutOf(ia), cfg.LayoutOf(ib))
	}
	if cfg.HideIdleModeOf(ia) != "auto" || cfg.HideIdleModeOf(ib) != "none" || cfg.HideIdleModeOf(ic) != core.HideIdleDefault {
		t.Errorf("masquage : a=%q b=%q c=%q", cfg.HideIdleModeOf(ia), cfg.HideIdleModeOf(ib), cfg.HideIdleModeOf(ic))
	}
	if cfg.ProjectColors["api"] != "" {
		t.Error("clé par nom seul présente")
	}
}
