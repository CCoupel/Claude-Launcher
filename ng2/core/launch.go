package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// scriptPath : ~/claude-launcher.sh, réduit depuis la v4 à une redirection de
// l'ancienne commande vers le NG (tenue à jour par la mise à jour automatique).
func scriptPath() string {
	if p := os.Getenv("CL_SCRIPT"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "claude-launcher.sh")
}

func Shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Exports : variables du launcher tapées dans le shell du projet avant claude — SEULEMENT les réglages fixes et non secrets (souris, teams). Jamais un jeton, jamais une valeur
// d'EXTRA_ENVS (potentiellement secrète) : ce que l'on tape finit dans l'argv, le scrollback tmux et l'historique du shell. Elles sont dans settings.json (settingsenv.go),
// qui seul atteint les teammates ; si cette recopie échoue (inline), les secrets sont ABSENTS de la session (SyncLauncherEnv le dit à l'appelant), jamais tapés.
func (c Config) Exports(inline bool) string {
	var e strings.Builder
	for _, v := range c.EnvVars() {
		if v.K != "CLAUDE_CODE_DISABLE_MOUSE" && v.K != "CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS" {
			continue
		}
		fmt.Fprintf(&e, "\nexport %s=%s", v.K, Shq(v.V))
	}
	return e.String()
}
