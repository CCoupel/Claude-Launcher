package desktop

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #136 — teammates cachés dans l'interface native : bascule par teamToggle,
// pane qui quitte la mise en page puis recapturé à son retour, carte Team par
// teammate, refus (actif, leader, lecture seule). Faux claude, tmux dédié.
func TestTeamToggleHidesPane(t *testing.T) {
	// v8 : projet du poste ouvert par l'instance de l'identité, team de deux teammates (panes réels) — même montage que le masquage (h188Project)
	a, r, ps0, mates, tm := h188Project(t, "TEAM_HIDE_IDLE=1\n") // #455 : masquage automatique rapide
	pt := h188Term(a, ps0)
	leader := pt.lastLayout().Leader
	actif, calme := mates[0], mates[1]
	panesIn := func(n int) func(map[string]any) bool {
		return func(e map[string]any) bool { return len(e["layout"].(map[string]any)["panes"].([]any)) == n }
	}

	toggle := func(pane string) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"path": ps0, "pane": pane})
		res, err := a.Dispatch("teamToggle", raw)
		if err != nil {
			t.Fatal(err)
		}
		return res.(map[string]any)
	}
	for _, p := range []string{actif, leader} {
		if res := toggle(p); res["ok"] != false || res["msg"] == "" {
			t.Fatalf("bascule permise sur %s : %v", p, res)
		}
	}
	// la carte Team du projet sélectionné est renvoyée tout de suite
	selRaw, _ := json.Marshal(map[string]string{"path": ps0})
	if _, err := a.Dispatch("select", selRaw); err != nil {
		t.Fatal(err)
	}
	// attendre un tour du watcher : team lue et recensement fait (condition, pas une durée)
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		pt.mu.Lock()
		ready := pt.team != nil && len(pt.vis) >= 3
		pt.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(end) {
			t.Fatal("team non lue par le watcher")
		}
	}
	cardHidden := func(from int, pane string, hidden bool) bool {
		for _, e := range r.since(from) {
			if e["_name"] != "cards" {
				continue
			}
			tm, _ := e["team"].([]any)
			for _, x := range tm {
				if m := x.(map[string]any); m["pane"] == pane && m["hidden"] == hidden {
					return true
				}
			}
		}
		return false
	}
	// #455 : l'inactif est caché par le délai (règle automatique) : il quitte la mise en page mais tourne toujours
	r.wait(t, 30*time.Second, "2 panes (masquage automatique)", isTerm(ps0, "layout", panesIn(2)))
	pid := tm("display-message", "-p", "-t", calme, "#{pane_pid}")
	var row *TeamRow
	for _, tr := range h188Team(t, a, ps0) {
		tr := tr
		if tr.Pane == calme {
			row = &tr
		}
	}
	if row == nil || !row.Hidden || !row.Started || row.Name != "dev-b" || row.Pinned || row.Forced != "" {
		t.Fatalf("ligne caché : %+v", row)
	}
	// double-clic sur un caché sans entrée : forcé visible, ramené, terminal recapturé (Reset) — sans attendre un tour du watcher
	nev := r.count()
	t1 := time.Now()
	if res := toggle(calme); res["ok"] != true {
		t.Fatalf("caché → forcé visible : %v", res)
	}
	if d := time.Since(t1); d > time.Second { // borne large : machine chargée (CI)
		t.Errorf("retour en %v : lent", d)
	}
	if l := pt.lastLayout(); l == nil || len(l.Panes) != 3 {
		t.Fatalf("géométrie non publiée au retour de l'appel : %+v", l)
	}
	if !cardHidden(nev, calme, false) {
		t.Fatal("carte Team non renvoyée (visible) au retour de l'appel")
	}
	r.wait(t, 10*time.Second, "3 panes au retour", isTerm(ps0, "layout", panesIn(3)))
	deadline := time.Now().Add(30 * time.Second)
	recaptured := false
	for !recaptured && time.Now().Before(deadline) {
		for _, e := range r.since(nev) {
			if e["_name"] == "term" && e["kind"] == "out" {
				for _, c := range e["chunks"].([]any) {
					if m := c.(map[string]any); m["pane"] == calme && m["reset"] == true {
						recaptured = true
					}
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !recaptured {
		t.Fatal("pane ramené non recapturé")
	}
	if exec.Command("kill", "-0", pid).Run() != nil {
		t.Fatal("processus du pane tué")
	}
	for _, tr := range h188Team(t, a, ps0) {
		if tr.Pane == calme && (tr.Hidden || !tr.Pinned || tr.Forced != "visible") {
			t.Fatalf("ligne après retour : %+v", tr)
		}
	}
	// forcé visible : jamais recaché par le délai (plusieurs tours du watcher)
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if l := pt.lastLayout(); l == nil || len(l.Panes) != 3 {
			t.Fatalf("pane forcé visible recaché : %+v", l)
		}
	}
	// second double-clic : retrait, retour à l'état normal → recaché par le délai (jamais « h »)
	if res := toggle(calme); res["ok"] != true {
		t.Fatalf("forcé visible → normal : %v", res)
	}
	r.wait(t, 30*time.Second, "2 panes après retrait", isTerm(ps0, "layout", panesIn(2)))
	if v := tm("show-options", "-wqv", "-t", leader, "@cl_panevis"); strings.Contains(v, ":h") {
		t.Fatalf("@cl_panevis = %q : « h » ne doit jamais être posé", v)
	}
	// lecture seule : refus
	pt.mu.Lock()
	pt.readOnly = true
	pt.mu.Unlock()
	if res := toggle(calme); res["ok"] != false || !strings.Contains(fmt.Sprint(res["msg"]), "lecture seule") {
		t.Fatalf("lecture seule : %v", res)
	}
}

// Champs du contrat (cycle 4) : état du template, cible et compagnon repris des
// lignes de la carte.
func TestTeamRowsTemplateFields(t *testing.T) {
	rows := teamRows([]core.TeamLine{
		{Name: "dev-b", Started: true, Tag: "v5.8.0", TplState: core.TplLineLate, TplTarget: "v5.9.2", Companion: true, CompanionFile: "dev-b.md"},
		{Name: "qa"},
	})
	if r := rows[0]; r.TplState != "late" || r.TplTarget != "v5.9.2" || r.CompanionFile != "dev-b.md" || !r.Companion {
		t.Fatalf("ligne : %+v", r)
	}
	b, _ := json.Marshal(rows[1])
	if !strings.Contains(string(b), `"tplState":""`) {
		t.Fatalf("tplState absent du JSON neutre : %s", b)
	}
}
