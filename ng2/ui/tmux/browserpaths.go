package tmux

import (
	"claude-launcher-ng2/core"
)

// exportBrowserPathsHub : projets sur l'hôte — environnement global du tmux du
// hub, hérité par les fenêtres créées ensuite (teamleader et teammates) :
// CL_BROWSER_PATH_MAP et CL_BROWSER_HINT (#106). La consigne porte le jeton d'appariement du navigateur : aucune valeur
// en argv (lisible par tout processus) — fichier de commandes sur tmpfs (core.SourceEnvLocal).
func exportBrowserPathsHub() {
	var kv []string
	for _, v := range core.BrowserEnvVars() {
		kv = append(kv, v.K+"="+v.V)
	}
	cmds, err := core.TmuxGlobalEnvCommands(kv)
	if err != nil {
		return
	}
	_ = core.SourceEnvLocal(dtmux, cmds)
}
