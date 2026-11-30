package core

import (
	"os"
	"strings"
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

// Note nommée : « packages » n'est pas installé (conteneur sans root) — avertissement, pas une erreur (l'enregistrement reste possible).
func TestNotePackagesNonInstalles281(t *testing.T) {
	ps := ValidateUserEnv([]byte("packages: [jq]\nsetup:\n  - echo ok\n"))
	found := false
	for _, p := range ps {
		found = found || (p.Severity == SevWarning && strings.Contains(p.Message, "packages : non installés"))
	}
	if !found || HasErrors(ps) {
		t.Errorf("note attendue sans erreur : %+v", ps)
	}
	if ps := ValidateUserEnv([]byte("setup:\n  - echo ok\n")); len(ps) != 0 {
		t.Errorf("env sans packages : %+v", ps)
	}
}
