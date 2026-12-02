package core

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// C2c : retirer le backend désigné par defaults.backend est refusé, nommément ; un autre backend se retire.
func TestRetraitBackendParDefautRefuse281(t *testing.T) {
	sp := confSpace281(t)
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	yml := "backends:\n  a: {type: docker, host: 'tcp://93.184.216.34:2376'}\n  b: {type: docker, host: 'tcp://93.184.216.35:2376'}\ndefaults:\n  backend: a\n"
	if err := os.WriteFile(sp.BackendsPath(), []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	e := sp.RemoveBackend("a", SecretWrite{Source: "test"})
	if e == nil || !strings.Contains(e.Msg, "defaults.backend désigne ce backend : choisis-en un autre avant de le retirer") {
		t.Fatalf("retrait du backend par défaut : %+v", e)
	}
	if b, _ := os.ReadFile(sp.BackendsPath()); string(b) != yml {
		t.Errorf("backends.yaml modifié malgré le refus :\n%s", b)
	}
	if e := sp.RemoveBackend("b", SecretWrite{Source: "test"}); e != nil {
		t.Errorf("retrait d'un autre backend refusé : %+v", e)
	}
}

// Bornes de la plateforme revérifiées à l'usage : un config.json écrit à la main hors borne n'est jamais appliqué.
func TestBornesRevérifiéesALUsage281(t *testing.T) {
	sp := confSpace281(t)
	if err := sp.SaveSettings(UserSettings{Conf: map[string]any{"USAGE_REFRESH_SEC": 5, "LAYOUT_LEFT_LEADER_PCT": 99, "RESUME_MAX_AGE_H": 0,
		"RESUME_MODE": "peut-être", "LAYOUT_3ROW_LEADER_NUM": 5, "LAYOUT_3ROW_MID_NUM": 5, "LAYOUT_3ROW_DEN": 6}}); err != nil {
		t.Fatal(err)
	}
	c, d := sp.UserConfig(), DefaultUserConfig()
	if c.UsageRefreshSec != MinUserUsageRefreshSec || c.LayoutLeftLeaderPct != d.LayoutLeftLeaderPct || c.ResumeMaxAgeH != d.ResumeMaxAgeH || c.ResumeMode != "ask" ||
		c.Layout3RowLeaderNum != d.Layout3RowLeaderNum || c.Layout3RowDen != d.Layout3RowDen {
		t.Errorf("valeurs hors borne appliquées : %+v", c)
	}
}

// Note nommée (rév. 3 #329, texte du contrat) : « packages » n’est pas encore installé par le démarrage (LOT-4) — avertissement, pas une erreur (l'enregistrement reste possible).
func TestNotePackagesNonInstalles281(t *testing.T) {
	ps := ValidateUserEnv([]byte("packages: [jq]\nsetup:\n  - echo ok\n"))
	found := false
	for _, p := range ps {
		found = found || (p.Severity == SevWarning && strings.Contains(p.Message, "packages") && strings.Contains(p.Message, "sudo") && !strings.Contains(p.Message, "sans root"))
	}
	if !found || HasErrors(ps) {
		t.Errorf("note attendue sans erreur : %+v", ps)
	}
	if ps := ValidateUserEnv([]byte("setup:\n  - echo ok\n")); len(ps) != 0 {
		t.Errorf("env sans packages : %+v", ps)
	}
}

// audit sécu cycle 2, m1 : « session absente » n'est vraie que si la commande a tourné et l'a dit ; une erreur d'exec ne ferme jamais rien.
func TestSessionAbsenteCertaine281(t *testing.T) {
	dir, e := lotFake281(t)
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in exec)\n  if [ -f " + dir + "/broken ]; then exit 3; fi\n  if [ -f " + dir + "/absent ]; then echo ABSENT; else echo PRESENT; fi ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	obj := e.ObjectName("cat", "p")
	if e.SessionAbsentSure(obj) {
		t.Error("session présente prise pour absente")
	}
	_ = os.WriteFile(filepath.Join(dir, "absent"), nil, 0o644)
	if !e.SessionAbsentSure(obj) {
		t.Error("absence certaine non reconnue")
	}
	_ = os.WriteFile(filepath.Join(dir, "broken"), nil, 0o644) // exec en échec : doute
	if e.SessionAbsentSure(obj) {
		t.Error("erreur d'exec prise pour une absence : le conteneur serait arrêté sur un doute")
	}
}

// revue cycle 2 : setup / on_start ne s'exécutent jamais deux fois en même temps pour un même projet (verrou du processus + verrou du stockage).
func TestHooksUneSeuleExecutionParProjet281(t *testing.T) {
	dir, e := lotFake281(t)
	log := filepath.Join(dir, "hooks.log")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$*\" in\n" +
		"  *CONCURRENT_HOOK*) echo start >> " + log + "; sleep 0.25; echo end >> " + log + " ;;\n" +
		"  *hooks.lock*mkdir*|*\"echo OK\"*) echo OK ;;\n" +
		"  *\"test -f\"*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	obj := e.ObjectName("cat", "p")
	env := EnvSpec{Setup: []string{"CONCURRENT_HOOK"}}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); e.userHooks(obj, "/space/PROJETS/cat/p", env, true, io.Discard) }()
	}
	wg.Wait()
	b, _ := os.ReadFile(log)
	lines := strings.Fields(string(b))
	if len(lines) != 6 {
		t.Fatalf("exécutions : %v", lines)
	}
	for i, l := range lines {
		if want := []string{"start", "end"}[i%2]; l != want {
			t.Fatalf("exécutions entremêlées : %v", lines)
		}
	}
}
