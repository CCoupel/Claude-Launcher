package desktop

import "testing"

// #463 : le décompte « en marche » d'une catégorie (lignes `running`) est celui du total (`limits.running`) — un projet démarré non ouvert
// compte dans les deux, un projet arrêté dans aucun. Avant le correctif le champ `running` n'existait pas : les catégories comptaient `open`.
func TestRunningRowsMatchLimits463(t *testing.T) {
	l := newLim246(t, "30", "5", "d")
	for _, n := range []string{"a", "b", "c"} {
		if r := l.create("d", n); r["ok"] != true {
			t.Fatalf("%s : %v", n, r)
		}
	}
	l.closeIt(t, "d/cat/c") // c arrêté ; a et b démarrés
	res := l.call("alice", "init", map[string]any{})
	st, _ := res["state"].(map[string]any)
	rows, _ := st["rows"].([]any)
	lim, _ := st["limits"].(map[string]any)
	n, withField := 0, 0
	for _, x := range rows {
		r, _ := x.(map[string]any)
		if r["kind"] != "project" {
			continue
		}
		if v, ok := r["running"]; ok {
			withField++
			if v == true {
				n++
			}
		}
	}
	if withField != 3 {
		t.Fatalf("`running` absent de %d lignes de projet sur 3 : %v", 3-withField, rows)
	}
	if lim["running"] != float64(n) || n != 2 {
		t.Errorf("limits.running = %v, lignes running = %d, 2 attendu des deux côtés", lim["running"], n)
	}
}
