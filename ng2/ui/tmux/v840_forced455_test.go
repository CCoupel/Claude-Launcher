package tmux

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"claude-launcher-ng2/core"
)

// #455 (LOT-4, v8.4.0, maquette M1 B « forcé visible seul ») — coque tmux. Écrit depuis
// contracts/desktop-dispatch.md « v8.4.0 — visibilité forcée » : marque « ◉ » avant le nom et état
// « forcé visible » en fin de ligne ; plus de libellé « fixé ».

func TestTeamCardForcedVisible455(t *testing.T) {
	for _, w := range []int{100, 40} { // carte encadrée, puis pane étroit
		m := stateModel{cfg: visCfg(), w: w, h: 60, loaded: true, hasSel: true,
			sel: Selection{Name: "p", Key: "p", Path: t.TempDir()}}
		m.panes = paneData{path: m.sel.Path, open: true, lines: []core.TeamLine{
			{Name: "leader", Pane: "%1", Started: true},
			{Name: "dev-a", Pane: "%2", Started: true, Pinned: true, Forced: true},
			{Name: "dev-b", Pane: "%3", Started: true, Hidden: true},
			{Name: "dev-c", Pane: "%4", Started: true, Active: true},
			{Name: "qa"},
		}}
		rows := strings.Split(ansi.Strip(m.teamBody(min(w-2, 110))), "\n")
		if len(rows) != 5 {
			t.Fatalf("w=%d : lignes %q", w, rows)
		}
		if !strings.Contains(rows[1], "◉") || !strings.Contains(rows[1], "dev-a") || strings.Index(rows[1], "◉") > strings.Index(rows[1], "dev-a") {
			t.Errorf("w=%d : ◉ attendu avant le nom : %q", w, rows[1])
		}
		if w >= 100 && !strings.Contains(rows[1], "forcé visible") {
			t.Errorf("w=%d : état « forcé visible » absent : %q", w, rows[1])
		}
		if strings.Contains(rows[1], "fixé") {
			t.Errorf("w=%d : ancien libellé « fixé » : %q", w, rows[1])
		}
		for i, r := range rows {
			if i != 1 && strings.Contains(r, "◉") {
				t.Errorf("w=%d : ◉ sur la ligne %d non forcée : %q", w, i, r)
			}
		}
		if !strings.Contains(rows[2], "caché") || !strings.Contains(rows[3], "actif") {
			t.Errorf("w=%d : états caché / actif conservés : %q", w, rows)
		}
		// alignement : le nom commence à la même colonne avec ou sans la marque
		if ia, ib := strings.Index(rows[1], "dev-a"), strings.Index(rows[2], "dev-b"); ansi.StringWidth(rows[1][:ia]) != ansi.StringWidth(rows[2][:ib]) {
			t.Errorf("w=%d : noms désalignés : %q / %q", w, rows[1], rows[2])
		}
	}
}
