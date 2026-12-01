package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const rid281 = "0123abcd-4567-89ab-cdef-0123456789ab"

func TestParseLastSession281(t *testing.T) {
	now := time.Now().Unix()
	out := fmt.Sprintf("S %s %d\nE\nX %d\nT team-lead\nT dev-backend\nT session-xxx\nT qa\nL0\n", rid281, now-3600, now-60)
	r, ok := ParseLastSession(out)
	if !ok || r.ID != rid281 || !r.Ended || !r.Crashed || r.InUse || strings.Join(r.Teammates, ",") != "dev-backend,qa" {
		t.Fatalf("%+v %v", r, ok)
	}
	// sortie propre APRÈS la dernière écriture : close ; AVANT : la conversation a continué depuis, pas close
	if r, _ := ParseLastSession(fmt.Sprintf("S %s %d\nX %d\n", rid281, now-100, now-50)); !r.Ended {
		t.Error("sortie propre postérieure : close attendu")
	}
	if r, _ := ParseLastSession(fmt.Sprintf("S %s %d\nX %d\n", rid281, now-50, now-100)); r.Ended {
		t.Error("sortie propre antérieure : pas close")
	}
	if r, _ := ParseLastSession(fmt.Sprintf("S %s %d\nL1\n", rid281, now)); !r.InUse {
		t.Error("leader vivant : InUse attendu")
	}
	for _, bad := range []string{"", "S pas-un-uuid 100\n", "S " + rid281 + " abc\n", "S " + strings.ToUpper(rid281) + " 100\n", "S ../../etc/passwd 100\n", "T qa\n"} {
		if _, ok := ParseLastSession(bad); ok {
			t.Errorf("sortie %q acceptée", bad)
		}
	}
	long := "S " + rid281 + " 100\n"
	for i := 0; i < 80; i++ {
		long += fmt.Sprintf("T agent%d\n", i)
	}
	if r, _ := ParseLastSession(long); len(r.Teammates) != 50 {
		t.Errorf("%d teammates, 50 au plus", len(r.Teammates))
	}
}

func TestUserPending281(t *testing.T) {
	now := time.Now()
	cfg := Config{ResumeMode: "ask", ResumeMaxAgeH: 24}
	cases := []struct {
		name string
		r    Resumable
		want bool
	}{
		{"récente", Resumable{ID: rid281, Mod: now.Add(-time.Hour)}, true},
		{"trop ancienne", Resumable{ID: rid281, Mod: now.Add(-25 * time.Hour)}, false},
		{"close", Resumable{ID: rid281, Mod: now.Add(-time.Hour), Ended: true}, false},
		{"ouverte ailleurs", Resumable{ID: rid281, Mod: now.Add(-time.Hour), InUse: true}, false},
		{"crash", Resumable{ID: rid281, Mod: now.Add(-time.Hour), Crashed: true}, true},
	}
	for _, c := range cases {
		if _, ok := cfg.UserPending(c.r, true); ok != c.want {
			t.Errorf("%s : %v, attendu %v", c.name, ok, c.want)
		}
	}
	if _, ok := cfg.UserPending(Resumable{}, false); ok {
		t.Error("aucune conversation : rien à reprendre")
	}
	if _, ok := (Config{ResumeMaxAgeH: 2}).UserPending(Resumable{ID: rid281, Mod: now.Add(-3 * time.Hour)}, true); ok {
		t.Error("âge maximal de 2 h dépassé")
	}
}

func TestUserStartCommandResume281(t *testing.T) {
	r := Resumable{ID: rid281, Mod: time.Now().Add(-time.Hour), Teammates: []string{"qa"}}
	ask := UserStartCommandResume("cat", "p", "--opt", Config{ResumeMode: "ask", ResumeMaxAgeH: 24}, r, true)
	if !strings.Contains(ask, "read -rp") || !strings.Contains(ask, "--resume '"+rid281+"'") || !strings.Contains(ask, "claude --opt --settings") || !strings.Contains(ask, "clean-exit") {
		t.Errorf("ask : %s", ask)
	}
	always := UserStartCommandResume("cat", "p", "", Config{ResumeMode: "always", ResumeMaxAgeH: 24}, r, true)
	if strings.Contains(always, "read -rp") || !strings.HasPrefix(always, "_rs=1; ") || !strings.Contains(always, "--resume") {
		t.Errorf("always : %s", always)
	}
	for name, c := range map[string]Config{"never": {ResumeMode: "never", ResumeMaxAgeH: 24}} {
		if cmd := UserStartCommandResume("cat", "p", "", c, r, true); strings.Contains(cmd, "--resume") || strings.Contains(cmd, "_rs") {
			t.Errorf("%s : reprise tapée : %s", name, cmd)
		}
	}
	for name, rr := range map[string]Resumable{
		"close": {ID: rid281, Mod: time.Now(), Ended: true}, "ancienne": {ID: rid281, Mod: time.Now().Add(-48 * time.Hour)},
		"ouverte": {ID: rid281, Mod: time.Now(), InUse: true}, "id invalide": {ID: "x; rm -rf /", Mod: time.Now()},
	} {
		if cmd := UserStartCommandResume("cat", "p", "", Config{ResumeMode: "always", ResumeMaxAgeH: 24}, rr, true); strings.Contains(cmd, "--resume") {
			t.Errorf("%s : reprise tapée : %s", name, cmd)
		}
	}
	if cmd := UserStartCommandResume("cat", "p", "", Config{ResumeMode: "always", ResumeMaxAgeH: 24}, r, false); strings.Contains(cmd, "--resume") {
		t.Error("aucune conversation lue : lancement neuf")
	}
}

// Le script fixe, joué pour de vrai sur un dossier .claude factice : id, date, marque /end-session, team, leader vivant ou disparu.
func TestUserLastSessionScript281(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	dir := "/space/PROJETS/cat/p"
	pd := filepath.Join(d, "projects", ProjectDirName(dir))
	_ = os.MkdirAll(pd, 0o755)
	old := filepath.Join(pd, "11111111-1111-1111-1111-111111111111.jsonl")
	cur := filepath.Join(pd, rid281+".jsonl")
	_ = os.WriteFile(old, []byte("{}\n"), 0o644)
	_ = os.WriteFile(cur, []byte("{\"type\":\"user\"}\n"), 0o644)
	_ = os.Chtimes(old, time.Now().Add(-5*time.Hour), time.Now().Add(-5*time.Hour))
	_ = os.WriteFile(filepath.Join(pd, "vide.jsonl"), nil, 0o644) // vide : ignorée, même récente
	run := func() Resumable {
		out, err := exec.Command("sh", "-c", userLastSessionScript, "sh", d, ProjectDirName(dir)).CombinedOutput()
		if err != nil {
			t.Fatalf("%v : %s", err, out)
		}
		r, ok := ParseLastSession(string(out))
		if !ok {
			t.Fatalf("aucune conversation : %q", out)
		}
		return r
	}
	if r := run(); r.ID != rid281 || r.Ended || len(r.Teammates) != 0 {
		t.Fatalf("base : %+v", r)
	}
	team := filepath.Join(d, "teams", "session-"+rid281[:8])
	_ = os.MkdirAll(team, 0o755)
	cfg := func(pid int) string {
		return fmt.Sprintf(`{"name": "session-%s", "leadSessionId": "%s", "leadProcess": {"pid": %d, "pidSpace": "x"}, "members": [{"name": "team-lead", "agentType": "team-lead"}, {"name": "dev-backend", "agentType": "dev"}, {"name": "qa", "agentType": "qa"}]}`, rid281[:8], rid281, pid)
	}
	_ = os.WriteFile(filepath.Join(team, "config.json"), []byte(cfg(os.Getpid())), 0o644)
	if r := run(); !r.InUse || strings.Join(r.Teammates, ",") != "dev-backend,qa" {
		t.Errorf("leader vivant : %+v", r)
	}
	_ = os.WriteFile(filepath.Join(team, "config.json"), []byte(cfg(2147483000)), 0o644)
	if r := run(); r.InUse || !r.Crashed {
		t.Errorf("leader disparu : %+v", r)
	}
	// team d'une AUTRE session : ignorée
	_ = os.WriteFile(filepath.Join(team, "config.json"), []byte(strings.ReplaceAll(cfg(os.Getpid()), rid281, "99999999-9999-9999-9999-999999999999")), 0o644)
	if r := run(); r.InUse || len(r.Teammates) != 0 {
		t.Errorf("team étrangère prise en compte : %+v", r)
	}
	_ = os.WriteFile(cur, []byte("<command-name>/end-session</command-name>\n"), 0o644)
	if r := run(); !r.Ended {
		t.Error("marque /end-session non vue")
	}
}
