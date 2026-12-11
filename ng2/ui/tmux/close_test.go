package tmux

import (
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func TestSessionOf(t *testing.T) {
	me := core.OwnerInfo{Id: core.LauncherID(), At: time.Now()}
	other := core.OwnerInfo{Id: "srv1:1000:x", At: time.Now()}
	gone := core.OwnerInfo{Id: "srv1:1000:x", At: time.Now().Add(-time.Hour)}
	run := core.Found{Running: true}
	cases := []struct {
		name string
		p    projInfo
		want sessState
		why  string
	}{
		{"rien", projInfo{}, sessNone, "rien ne tourne"},
		{"conteneur arrêté", projInfo{ctrKnown: true}, sessNone, "arrêté"},
		{"conteneur vide", projInfo{ctrKnown: true, ctr: run}, sessReady, "sans claude"},
		{"tmux seul après /exit", projInfo{ctrKnown: true, ctr: run, hasLive: true, live: core.LiveSess{Owner: me}}, sessReady, "sans claude"},
		{"ouvert ici (hôte)", projInfo{open: true, hasSess: true}, sessHere, "a la main"},
		{"ouvert ici, piloté", projInfo{open: true, hasLive: true, live: core.LiveSess{Owner: me, Claude: true}}, sessHere, "a la main"},
		{"lecture seule", projInfo{open: true, hasLive: true, live: core.LiveSess{Owner: other, Claude: true}}, sessReadOnly, "lecture seule"},
		{"autre hub", projInfo{ctrKnown: true, ctr: run, hasLive: true, live: core.LiveSess{Owner: other, Claude: true}}, sessElse, "autre hub"},
		{"orphelin (à moi)", projInfo{hasLive: true, live: core.LiveSess{Owner: me, Claude: true}}, sessOrphan, "aucun launcher"},
		{"orphelin (parti)", projInfo{hasLive: true, live: core.LiveSess{Owner: gone, Claude: true}}, sessOrphan, "aucun launcher"},
		{"reprise", projInfo{hasSess: true, ctrKnown: true, ctr: run}, sessAnomaly, "↺"},
		{"backend ⚠", projInfo{backend: "k8s", problems: []core.Problem{{What: "x", Fix: "y"}}}, sessAnomaly, "inutilisable"},
		{"config invalide", projInfo{badCfg: "x"}, sessAnomaly, "invalide"},
		{"pod en échec", projInfo{ctrKnown: true, ctr: core.Found{Failed: true}}, sessAnomaly, "échec"},
	}
	for _, c := range cases {
		st, why := sessionOf(c.p)
		if st != c.want || !strings.Contains(why, c.why) {
			t.Errorf("%s : %v %q, attendu %v ~%q", c.name, st, why, c.want, c.why)
		}
	}
	icons := map[sessState]string{sessNone: "○", sessReady: "●", sessHere: "▲", sessReadOnly: "●", sessElse: "■", sessOrphan: "●", sessAnomaly: "✕"}
	for st, ic := range icons {
		if i := dotIndicator(projInfo{dot: st, dotWhy: "w"}); i.icon != ic || i.text != "w" {
			t.Errorf("dotIndicator(%v) : %+v", st, i)
		}
	}
	if i := dotIndicator(projInfo{open: true}); i.icon != "▲" {
		t.Errorf("dotIndicator sans état : %+v", i)
	}
}

func TestParseLive(t *testing.T) {
	l, ok := core.ParseLive("srv1:1:x|1700000000|3\n%7 claude\n%3 claude\n%12 node")
	if !ok || l.Panes != 3 || l.Owner.Id != "srv1:1:x" || !l.Claude {
		t.Errorf("claude en marche : %+v %v", l, ok)
	}
	if l, _ := core.ParseLive("|0|1\n%4 bash"); l.Claude || l.Owner.Id != "" {
		t.Errorf("tmux seul : %+v", l)
	}
	if _, ok := core.ParseLive(""); ok {
		t.Error("sortie vide acceptée")
	}
}

// fakeTmux : session simulée, le leader (%3) quitte claude après /exit.
type fakeTmux struct {
	cmd   map[string]string
	sent  []string
	exits bool
	kill  bool
}

func (f *fakeTmux) run(args ...string) (string, error) {
	switch args[0] {
	case "list-panes":
		var l []string
		for _, id := range []string{"%7", "%3", "%12"} {
			l = append(l, id+" "+f.cmd[id])
		}
		return strings.Join(l, "\n"), nil
	case "send-keys":
		k := args[len(args)-1]
		f.sent = append(f.sent, k)
		if k == "Enter" && f.exits && len(f.sent) >= 2 && f.sent[len(f.sent)-2] == "/exit" {
			f.cmd["%3"] = "bash"
		}
	case "display-message":
		return f.cmd[args[3]], nil
	case "kill-session":
		f.kill = true
	}
	return "", nil
}

func TestStopSession(t *testing.T) {
	const closeWait = 1500 * time.Millisecond

	f := &fakeTmux{cmd: map[string]string{"%3": "claude", "%7": "claude", "%12": "claude"}, exits: true}
	var steps []string
	_ = core.StopSession(f.run, "="+core.CtrSession+":", true, closeWait, func(s string) { steps = append(steps, s) })
	if strings.Join(f.sent, ",") != "Escape,/exit,Enter" {
		t.Errorf("touches : %v", f.sent)
	}
	if !f.kill || len(steps) != 2 || !strings.HasPrefix(steps[1], "sortie propre") {
		t.Errorf("sortie propre attendue : kill=%v %v", f.kill, steps)
	}

	// claude ne répond pas : arrêt forcé après closeWait
	f = &fakeTmux{cmd: map[string]string{"%3": "claude", "%7": "x", "%12": "x"}}
	steps = nil
	_ = core.StopSession(f.run, "="+core.CtrSession+":", true, closeWait, func(s string) { steps = append(steps, s) })
	if !f.kill || len(steps) != 2 || !strings.Contains(steps[1], "arrêt forcé") {
		t.Errorf("arrêt forcé attendu : kill=%v %v", f.kill, steps)
	}

	// claude déjà sorti (shell) : rien d'envoyé ; fenêtre du hub : pas de kill-session
	f = &fakeTmux{cmd: map[string]string{"%3": "bash", "%7": "x", "%12": "x"}}
	_ = core.StopSession(f.run, "=claude-hub-ng2:=p", false, closeWait, func(string) {})
	if len(f.sent) != 0 || f.kill {
		t.Errorf("shell : %v kill=%v", f.sent, f.kill)
	}
}

// Le hub ne ferme que des projets d'identité (l'instance fait le reste : TestFermetureDUnProjetDeLIdentiteParLInstance,
// TestFermetureForceeDUnProjetDeLIdentite) ; un chemin de projet hors identité est refusé, et une fermeture déjà en cours aussi.
func TestPlanCloseRefus(t *testing.T) {
	n := core.Node{Name: "p", Path: "/x/p", Key: "p", Project: true}
	m := model{windows: map[string]bool{n.Key: true}, git: map[string]core.GitInfo{}, tpl: map[string]core.TemplateState{}}
	if pl, why := m.planClose(n); why == "" || pl.question != "" {
		t.Errorf("projet hors identité : question=%q refus=%q", pl.question, why)
	}
	m.closing = map[string]string{n.Path: "x"}
	if _, why := m.planClose(n); !strings.Contains(why, "déjà en cours") {
		t.Errorf("en cours : %q", why)
	}
}
