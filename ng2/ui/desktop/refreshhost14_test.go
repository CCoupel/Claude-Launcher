//go:build !windows

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-1.4b — « Rafraîchir » (F5) d'un projet du poste (backend local « host ») par l'instance de l'identité. Réécrit depuis TestRefreshProjectAlwaysEndsWithDone,
// TestRefreshProjectEmitsFinalEvent, TestRefreshProjectUnknownPath, TestRefreshProjectSlowGitStillDoneAndSingleFlight et TestRefreshProjectRemovesTabOfKilledSession
// (coque native : six étapes ctr/session/git/github/tpl/usage, un évènement `refresh` par chemin). Contrat de l'instance (userprojects.go refreshProject) : évènements `refresh`
// {path: identifiant, steps:[{id,state}], done, msg}, done:true UNE fois en dernier, toutes étapes résolues (ok|err) ; un seul F5 par projet ; projet inconnu : refus nommé sans évènement.

type f5host14 struct {
	a   *App
	r   *recorder
	u   *userSpace
	id  string
	dir string
}

func f5Start14(t *testing.T) *f5host14 {
	t.Helper()
	dir := filepath.Join(base214(t), "TEST", "alpha")
	fakeClaudeSession214(t)
	f := &f5host14{r: &recorder{}, id: id214("TEST", "alpha"), dir: dir}
	f.a = newApp(t, f.r.emit)
	cleanupApp(t, f.a)
	f.u = f.a.local.get(core.StationIdentity(), "")
	return f
}

func (f *f5host14) refreshEvents() []map[string]any {
	var out []map[string]any
	for _, e := range f.r.all() {
		if e["_name"] == "refresh" && e["path"] == f.id {
			out = append(out, e)
		}
	}
	return out
}

func (f *f5host14) waitDone(t *testing.T, d time.Duration) map[string]any {
	t.Helper()
	return f.r.wait(t, d, "refresh done:true", func(e map[string]any) bool {
		return e["_name"] == "refresh" && e["path"] == f.id && e["done"] == true
	})
}

// SMOKE — F5 sur un projet du poste rend {ok:true} et se termine TOUJOURS par done:true (une seule fois, en dernier), étapes résolues, sans « refreshing » laissé dans les lignes.
func TestRefreshHoteSeTermineToujoursParDone14(t *testing.T) {
	f := f5Start14(t)
	res := dispatchJSON(t, f.a, "refreshProject", map[string]any{"path": f.id})
	if res["ok"] != true {
		t.Fatalf("refreshProject : %v, attendu {ok:true}", res)
	}
	last := f.waitDone(t, 35*time.Second)
	steps, _ := last["steps"].([]any)
	if len(steps) == 0 {
		t.Fatalf("dernier évènement sans étapes : %v", last)
	}
	for _, s := range steps {
		m := s.(map[string]any)
		if m["state"] != "ok" && m["state"] != "err" {
			t.Errorf("étape %v laissée à %q dans le dernier évènement", m["id"], m["state"])
		}
	}
	if _, ok := last["msg"]; !ok {
		t.Error("champ msg absent du dernier évènement")
	}
	evs := f.refreshEvents()
	for i, e := range evs {
		if e["done"] == true && i != len(evs)-1 {
			t.Errorf("évènement refresh après done:true (%d/%d)", i+1, len(evs))
		}
	}
	for _, row := range f.u.rows() {
		if row.Path == f.id && row.Refreshing {
			t.Error("refreshing:true encore présent après done:true")
		}
	}
}

// Projet inconnu : refus nommé (jamais d'écriture ni d'évènement) pour F5 comme pour la fermeture forcée.
func TestRefreshHoteInconnuRefuseSansEvenement14(t *testing.T) {
	f := f5Start14(t)
	unknown := id214("TEST", "inconnu")
	for _, m := range []string{"refreshProject", "forceClose", "forceCloseConfirm"} {
		if res := dispatchJSON(t, f.a, m, map[string]any{"path": unknown}); res["ok"] != false || res["msg"] == nil {
			t.Errorf("%s sur un projet inconnu : %v, attendu un refus {ok:false, msg}", m, res)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if n := len(f.r.all()); n > 0 {
		for _, e := range f.r.all() {
			if e["_name"] == "refresh" {
				t.Errorf("évènement refresh pour un projet inconnu : %v", e)
			}
		}
	}
}

// SMOKE — un git qui ne répond pas (stockage lent) ne bloque jamais F5 : done:true quand même, et un second F5 pendant l'opération est refusé ({ok:false, msg}).
func TestRefreshHoteGitLentTermineEtUnSeulALaFois14(t *testing.T) {
	if testing.Short() {
		t.Skip("≈ 5 à 30 s")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexec sleep 0.6\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := f5Start14(t)
	// v8.2.1 (#416, audit M1) : la carte n'appelle git que sur un dépôt à configuration sûre — un faux dépôt sain fait lancer le git lent
	if err := os.MkdirAll(filepath.Join(f.dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, ".git", "config"), []byte("[core]\n\trepositoryformatversion = 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t0 := time.Now()
	first := make(chan map[string]any, 1)
	go func() { first <- dispatchJSON(t, f.a, "refreshProject", map[string]any{"path": f.id}) }()
	until353(t, "F5 en cours", func() bool { return f.u.isRefreshing(f.id) })
	second := dispatchJSON(t, f.a, "refreshProject", map[string]any{"path": f.id})
	if second["ok"] != false || second["msg"] == nil {
		t.Errorf("second F5 pendant l'opération : %v, attendu {ok:false, msg}", second)
	}
	if r := <-first; r["ok"] != true {
		t.Errorf("premier F5 : %v", r)
	}
	f.waitDone(t, 40*time.Second)
	if d := time.Since(t0); d > 35*time.Second {
		t.Errorf("done après %v : F5 bloqué par un git lent", d.Round(time.Second))
	}
	// l'opération terminée, un nouveau F5 est accepté (le délai de 30 s entre deux ⟳, #448, est ramené à quelques ms)
	defer userRefreshMin.set(20 * time.Millisecond)()
	time.Sleep(50 * time.Millisecond)
	if res := dispatchJSON(t, f.a, "refreshProject", map[string]any{"path": f.id}); res["ok"] != true {
		t.Errorf("F5 refusé après la fin du précédent : %v", res)
	}
}

// Projet dont la session tmux a été tuée de l'extérieur : F5 le relit et retire son onglet ; la ligne n'est plus « ouverte » ; il se rouvre.
func TestRefreshHoteRetireLOngletDUneSessionTuee14(t *testing.T) {
	f := f5Start14(t)
	if res := dispatchJSON(t, f.a, "open", map[string]any{"path": f.id}); res["ok"] == false {
		t.Fatalf("open : %v", res)
	}
	until353(t, "onglet prêt", func() bool { tt := f.u.term(f.id); return tt != nil && tt.info().State == "ready" })
	until353(t, "session vivante", func() bool { return hostSessionAlive(deskSocket(), hostSession(f.dir)) })
	_ = exec.Command("tmux", "-L", deskSocket(), "kill-session", "-t", "="+hostSession(f.dir)).Run() // session disparue : onglet encore affiché
	res := dispatchJSON(t, f.a, "refreshProject", map[string]any{"path": f.id})
	if res["ok"] != true {
		t.Fatalf("refreshProject : %v", res)
	}
	f.waitDone(t, 35*time.Second)
	until353(t, "onglet retiré", func() bool { return f.u.term(f.id) == nil })
	for _, row := range f.u.rows() {
		if row.Path == f.id && row.Open {
			t.Error("la ligne du projet reste « ouverte » après le rafraîchissement")
		}
	}
	// rouvrable
	if res := dispatchJSON(t, f.a, "open", map[string]any{"path": f.id}); res["ok"] == false || res["tab"] != f.id {
		t.Errorf("réouverture : %v", res)
	}
	until353(t, "session rouverte", func() bool { return hostSessionAlive(deskSocket(), hostSession(f.dir)) })
}
