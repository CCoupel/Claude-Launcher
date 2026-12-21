package core

import (
	"bytes"
	"encoding/json"
)

// teammateModeKey / teammateModeTmux : réglage Claude qui fait lancer chaque teammate dans son propre pane tmux (#433). Dans ce mode seulement, claude écrit
// `members[].isActive` dans le config.json de la team — l'unique source de l'état « actif » de la carte (v7.2 comme v8) ; en mode « in-process » (défaut
// récent de claude) il n'y a ni pane ni activité. Clé de settings.json (documentée par Claude, persistante, lue par tous les processus), plutôt que
// CLAUDE_CODE_SPAWN_BACKEND (variable non documentée, à poser à chaque session et à ne pas perdre dans un shell). Effet : à la prochaine création de team.
const (
	teammateModeKey  = "teammateMode"
	teammateModeTmux = "tmux"
)

// editLauncherSettings : editBrowserHook, puis teammateMode=tmux (posé quand on pose le hook, jamais retiré avec lui : c'est un réglage imposé du launcher).
func editLauncherSettings(cur []byte, remove bool) (out []byte, changed bool, err error) {
	out, changed, err = editBrowserHook(cur, remove)
	if err != nil || remove {
		return out, changed, err
	}
	out2, ch2, err := ensureTeammateMode(out)
	if err != nil {
		return nil, false, err
	}
	return out2, changed || ch2, nil
}

// ensureTeammateMode : le contenu de settings.json (vide : absent) avec teammateMode=tmux ; idempotent (déjà en place : cur rendu tel quel, changed faux),
// les autres clés conservées. JSON illisible : erreur, fichier laissé tel quel par l'appelant.
func ensureTeammateMode(cur []byte) (out []byte, changed bool, err error) {
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(cur)) > 0 {
		if err := json.Unmarshal(cur, &doc); err != nil {
			return nil, false, err
		}
	}
	var have string
	if raw, ok := doc[teammateModeKey]; ok {
		_ = json.Unmarshal(raw, &have)
	}
	if have == teammateModeTmux {
		return cur, false, nil
	}
	doc[teammateModeKey] = json.RawMessage(`"` + teammateModeTmux + `"`)
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(doc); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}
