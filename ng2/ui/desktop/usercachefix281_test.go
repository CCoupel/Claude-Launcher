package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

// revue LOT-3.3 : un autre jeton (PAT remplacé, mode changé) ne reprend jamais l'état lu avec l'ancien — clé du cache liée au jeton.
func TestCacheMilestonesLieAuJeton281(t *testing.T) {
	unixOnly(t)
	u, calls, _ := ms281Setup(t, core.GithubTokenPAT, true, true, ms281OK)
	ms281Wait(t, u, "cat/p", "https://github.com/o/r")
	if len(*calls) != 1 || (*calls)[0].token != ms281PAT {
		t.Fatalf("première lecture : %v", *calls)
	}
	// PAT remplacé par un autre : relu sans attendre l'expiration du cache (5 min)
	f := filepath.Join(u.sp.VaultDir(), "_github", "token")
	if err := core.VaultWriteForTest(u.sp.VaultDir(), f, []byte("ghp_AUTREPAT0123456789abcdef\n")); err != nil {
		t.Fatal(err)
	}
	ms281Wait(t, u, "cat/p", "https://github.com/o/r")
	if len(*calls) != 2 || (*calls)[1].token != "ghp_AUTREPAT0123456789abcdef" {
		t.Fatalf("PAT changé sans nouvelle lecture : %v", *calls)
	}
	// PAT supprimé : plus rien d'un ancien jeton n'est servi
	_ = os.Remove(f)
	if card, _, msg := u.milestonesFor("cat/p", "https://github.com/o/r", "v1"); card != nil || msg == "" {
		t.Errorf("carte servie sans jeton : %v %q", card, msg)
	}
}
