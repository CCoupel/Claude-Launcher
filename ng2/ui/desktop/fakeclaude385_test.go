package desktop

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #385 : aucun test ne lance le VRAI claude du poste (il joint api.anthropic.com, platform.claude.com et raw.githubusercontent.com : garde réseau de la CI en échec en
// local). TestMain pose un faux claude par défaut (testguard.FakeClaude) : un test qui ouvre un projet de l'hôte sans poser le sien lance celui-là.
func TestNoRealClaudeByDefault385(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pas de tmux sous Windows")
	}
	bin := os.Getenv("CL_CLAUDE_BIN")
	if bin == "" || !strings.Contains(bin, "ng2-test-claude-bin-") && !strings.Contains(bin, "claude") {
		t.Fatalf("CL_CLAUDE_BIN = %q : un faux claude de test est attendu par défaut", bin)
	}
	if got := core.ClaudeBin(); got == "claude" {
		t.Errorf("ClaudeBin() = %q : le vrai claude du PATH serait lancé", got)
	}
}
