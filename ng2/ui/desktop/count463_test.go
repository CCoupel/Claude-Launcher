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
	l.closeIt(t, "d/cat/c")                                      // c arrêté ; a et b démarrés
	l.call("alice", "detach", map[string]any{"path": "d/cat/a"}) // a : onglet retiré, conteneur toujours en marche (démarré, non ouvert)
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
		if r["path"] == "d/cat/a" && (r["open"] == true || r["running"] != true) {
			t.Errorf("a doit être démarré et non ouvert : open=%v running=%v", r["open"], r["running"])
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

// #463 : limits.running = lignes `running` + limits.unlisted (un projet en marche sans ligne ne fausse plus la somme).
func TestRunningTotalEqualsRowsPlusUnlisted463(t *testing.T) {
	l := newLim246(t, "30", "5", "d")
	for _, n := range []string{"a", "b"} {
		if r := l.create("d", n); r["ok"] != true {
			t.Fatalf("%s : %v", n, r)
		}
	}
	res := l.call("alice", "init", map[string]any{})
	st, _ := res["state"].(map[string]any)
	rows, _ := st["rows"].([]any)
	lim, _ := st["limits"].(map[string]any)
	n := 0
	for _, x := range rows {
		if r, _ := x.(map[string]any); r["kind"] == "project" && r["running"] == true {
			n++
		}
	}
	unl, _ := lim["unlisted"].(float64)
	if lim["running"] != float64(n)+unl {
		t.Errorf("limits.running = %v, lignes running = %d, unlisted = %v : somme différente du total", lim["running"], n, unl)
	}
}

// Revue du delta (#463) : withUnlisted ne modifie JAMAIS le LimitsView reçu (le même pointeur est rangé dans limLast et relu par d'autres snapshots) — sous -race,
// l'ancienne écriture sur le pointeur partagé était signalée.
func TestWithUnlistedDoesNotMutateSharedLimits463(t *testing.T) {
	h := ub259Start(t)
	u := h.u
	shared := &LimitsView{Projects: 1, MaxProjects: 5, Running: 1, MaxRunning: 5}
	u.limMu.Lock()
	u.limLast = shared
	u.startRes = map[string]int{"d/cat/ghost": 1} // projet réservé sans ligne : unlisted = 1, donc une écriture sur `shared` serait visible
	u.limMu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			u.limMu.Lock()
			c := *u.limLast // lecture d'un autre snapshot (limitsView)
			u.limMu.Unlock()
			_ = c
		}
	}()
	var got *LimitsView
	for i := 0; i < 200; i++ {
		got = u.withUnlisted(shared, nil)
	}
	<-done
	if got == shared {
		t.Fatal("withUnlisted a rendu le pointeur partagé")
	}
	if got.Unlisted != 1 {
		t.Fatalf("la copie doit porter unlisted = 1 : %+v", got)
	}
	if shared.Unlisted != 0 {
		t.Fatalf("le LimitsView partagé a été modifié : %+v", shared)
	}
}
