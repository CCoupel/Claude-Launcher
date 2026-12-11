//go:build !windows

package desktop

import (
	"claude-launcher-ng2/core"
	"strings"
	"testing"
)

// F2 (execApply) : moteur non vérifiable = refus fail-closed.
func TestExecApplyNonVerifableRefuse216(t *testing.T) {
	f := containerFix215(t, "")
	dir := pendingProject215(t, f, "host")
	setOwner216(t, "", core.UnverifiablePrefix+" : non vérifiable")
	if _, err := f.a.execApply(dir, "docker.io/library/debian:12", "srv1", false); err == nil || !strings.Contains(err.Error(), core.UnverifiablePrefix) {
		t.Fatalf("execApply moteur non vérifiable : %v", err)
	}
}
