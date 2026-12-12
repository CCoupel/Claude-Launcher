package desktop

import (
	"encoding/json"
	"fmt"

	"claude-launcher-ng2/core"
)

// platformConfig : écriture du backends.yaml de la PLATEFORME par la méthode interne de la coque (jamais par la page Backends, qui vise l'identité depuis le LOT-1.4) ; web : appel d'un
// client web — les garde-fous desktop_web / browser_* s'y appliquent. Sert aux tests de ces garde-fous : ils prouvent la validation de la plateforme, pas un conflit de fichier.
func platformConfig(a *App, web bool, method string, raw json.RawMessage) (any, error) {
	var in struct {
		Kind, Content, MTime string
		Changes              []core.ConfigChange
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	switch method {
	case "configSave":
		return a.configSaveAs(web, core.ConfBackends, "", in.Content, in.MTime)
	case "configApply":
		return a.configApplyAs(web, core.ConfBackends, "", in.MTime, in.Changes)
	}
	return nil, fmt.Errorf("méthode %s", method)
}
