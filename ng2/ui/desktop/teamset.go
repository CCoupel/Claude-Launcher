package desktop

import (
	"encoding/json"

)

// optString : champ JSON absent → nil ; chaîne → sa valeur ; autre (null, nombre…) → erreur.
func optString(raw json.RawMessage) (*string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}
