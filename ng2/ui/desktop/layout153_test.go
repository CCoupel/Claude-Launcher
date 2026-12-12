package desktop

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #153 (LOT-5) — organisations de la fenêtre d'un projet, interface native. Contrat :
// contracts/desktop-dispatch.md, section LOT-5 (projectSettings : layout, layoutAuto, layouts ; projectApply :
// layout « top » | « left » | « » = comme le réglage global ; mise en page du projet ouvert).

func l153Call(t *testing.T, a *App, method string, args map[string]any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(args)
	res, err := a.Dispatch(method, b)
	if err != nil {
		t.Fatalf("%s : %v", method, err)
	}
	out, _ := json.Marshal(res)
	var v map[string]any
	_ = json.Unmarshal(out, &v)
	return v
}

func confText(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(core.ConfigPath())
	return string(b)
}

// withoutLayoutEntries : config.conf sans les lignes qui citent PROJECT_LAYOUTS (pour vérifier que « seule cette
// clé est écrite »).
func withoutLayoutEntries(s string) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		if !strings.Contains(l, "PROJECT_LAYOUTS") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

func s0(t *testing.T, a *App, p string) map[string]any {
	return l153Call(t, a, "projectSettings", map[string]any{"path": p})
}

func entryLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, "PROJECT_LAYOUTS") {
			out = append(out, l)
		}
	}
	return out
}

// ── mise en page de la fenêtre native (tmux dédié, faux claude) ───────────

type nrect struct {
	id         string
	x, y, w, h int
}

func l153Rects(t *testing.T, e map[string]any) (cols, rows int, rs map[string]nrect) {
	t.Helper()
	l := e["layout"].(map[string]any)
	cols, rows = int(l["cols"].(float64)), int(l["rows"].(float64))
	rs = map[string]nrect{}
	for _, x := range l["panes"].([]any) {
		m := x.(map[string]any)
		id := m["id"].(string)
		rs[id] = nrect{id, int(m["x"].(float64)), int(m["y"].(float64)), int(m["w"].(float64)), int(m["h"].(float64))}
	}
	return
}

func l153IsLeft(rs map[string]nrect, leader string, cols int) bool {
	L := rs[leader]
	return L.x == 0 && L.w < cols && L.w > 0 && len(rs) > 1
}
