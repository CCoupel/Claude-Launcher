package desktop

import "testing"

// #463 (LOT-5, v8.4.0) — le total « en marche » (limits.running) et le décompte par catégorie (lignes `running`) sont une seule
// et même définition : démarré (conteneur découvert en marche), onglet ouvert ou démarrage réservé. Complète
// TestRunningRowsMatchLimits463 (dev) : projet démarré mais NON ouvert (détaché), projet démarré SANS catégorie.

func rows463(t *testing.T, l *lim246) (rows []map[string]any, limRunning float64) {
	t.Helper()
	res := l.call("alice", "init", map[string]any{})
	st, _ := res["state"].(map[string]any)
	lim, _ := st["limits"].(map[string]any)
	all, _ := st["rows"].([]any)
	for _, x := range all {
		if r, _ := x.(map[string]any); r != nil && r["kind"] == "project" {
			rows = append(rows, r)
		}
	}
	n, _ := lim["running"].(float64)
	return rows, n
}

func count463(rows []map[string]any, key string) (n int) {
	for _, r := range rows {
		if r[key] == true {
			n++
		}
	}
	return n
}

// Un projet démarré mais dont l'onglet est fermé (detach) compte « en marche » dans la catégorie comme dans le total,
// sans compter comme « ouvert » ; un projet arrêté ne compte nulle part.
func TestRunningStartedButNotOpen463(t *testing.T) {
	l := newLim246(t, "30", "5", "d")
	for _, n := range []string{"a", "b", "c"} {
		if r := l.create("d", n); r["ok"] != true {
			t.Fatalf("%s : %v", n, r)
		}
	}
	if r := l.call("alice", "detach", map[string]any{"path": "d/cat/b"}); r["ok"] == false {
		t.Fatalf("detach : %v", r)
	}
	l.closeIt(t, "d/cat/c")
	rows, lim := rows463(t, l)
	if len(rows) != 3 {
		t.Fatalf("%d lignes de projet : %v", len(rows), rows)
	}
	if run := count463(rows, "running"); float64(run) != lim || run != 2 {
		t.Errorf("lignes running = %d, limits.running = %v, 2 attendu des deux côtés (a ouvert, b démarré non ouvert)", run, lim)
	}
	if open := count463(rows, "open"); open > 1 {
		t.Errorf("%d projets ouverts : b (détaché) ne doit pas compter ouvert", open)
	}
	for _, r := range rows {
		if r["running"] != true && r["open"] == true {
			t.Errorf("projet ouvert mais pas « en marche » : %v", r)
		}
	}
}
