package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Teamleader en attente (#223) dans le conteneur d'un utilisateur : le hook y écrit <projet>/.claude-launcher/attention/<pane>.json ; le launcher le lit par UN
// exec borné (script constant ; le dossier est passé en argument, jamais dans le texte du script), revalide chaque charge (taille, âge, numéro de pane,
// forme JSON, texte nettoyé et tronqué) et n'écrit rien.

const (
	userAttnMaxFiles = 8
	userAttnFileMax  = 16 << 10 // une charge de hook peut porter plusieurs questions ; au-delà elle est ignorée (JSON tronqué = illisible)
	userAttnOutMax   = userAttnMaxFiles * (userAttnFileMax + 64)
)

// userAttnScript : pour chaque <n>.json du dossier ($1), une ligne « @@<n> <mtime> » puis son contenu (au plus userAttnFileMax+1 octets).
const userAttnScript = `cd -- "$1" 2>/dev/null || exit 0; n=0; for f in [0-9]*.json; do [ -f "$f" ] && [ ! -L "$f" ] || continue; ` +
	`n=$((n+1)); [ "$n" -le $2 ] || break; printf '@@%s %s\n' "$f" "$(stat -c %Y -- "$f" 2>/dev/null)"; head -c $3 -- "$f"; printf '\n'; done`

// UserAttentionHooksSettings : les hooks d'attente du launcher, en JSON pour « claude --settings » (rien n'est écrit dans les réglages de l'utilisateur).
func UserAttentionHooksSettings() string {
	hooks := map[string][]map[string]any{}
	for _, h := range attentionHooks {
		g := map[string]any{"hooks": []map[string]any{{"type": "command", "command": h.cmd}}}
		if h.matcher != "" {
			g["matcher"] = h.matcher
		}
		hooks[h.event] = append(hooks[h.event], g)
	}
	b, _ := json.Marshal(map[string]any{"hooks": hooks})
	return string(b)
}

// ReadUserAttention : l'attente en cours du projet (la charge valide la plus récente, ≤ 24 h) ; leader vide : pas de filtre de pane.
func (e Engine) ReadUserAttention(cat, name, leader string, now time.Time) (Attention, bool) {
	obj, dir := e.ObjectName(cat, name), UserProjectDir(cat, name)+"/.claude-launcher/attention"
	out, err := e.execOut(obj, userReadTimeout, userAttnOutMax, nil, "sh", "-c", userAttnScript, "sh", dir, strconv.Itoa(userAttnMaxFiles), strconv.Itoa(userAttnFileMax+1))
	if err != nil && len(out) == 0 {
		return Attention{}, false
	}
	return parseUserAttention(out, strings.TrimPrefix(leader, "%"), now)
}

func parseUserAttention(out []byte, leader string, now time.Time) (Attention, bool) {
	var best Attention
	found := false
	for _, sec := range bytes.Split(out, []byte("@@")) {
		head, body, ok := bytes.Cut(sec, []byte("\n"))
		if !ok {
			continue
		}
		var file string
		var mt int64
		if n, _ := fmt.Sscanf(string(head), "%s %d", &file, &mt); n != 2 || !strings.HasSuffix(file, ".json") {
			continue
		}
		pane := strings.TrimSuffix(file, ".json")
		if v, err := strconv.Atoi(pane); err != nil || v < 0 || strconv.Itoa(v) != pane || len(pane) > 9 {
			continue
		}
		if leader != "" && pane != leader {
			continue
		}
		since := time.Unix(mt, 0)
		if mt <= 0 || now.Sub(since) > attentionMaxAge || since.After(now.Add(time.Minute)) || len(body) > userAttnFileMax+1 {
			continue
		}
		kind, text, ok := parseAttention(bytes.TrimSpace(body))
		if !ok {
			continue
		}
		a := Attention{Kind: kind, Text: text, Since: since, Pane: pane, ID: fmt.Sprintf("%s-%d", pane, since.UnixMilli())}
		if !found || a.Since.After(best.Since) {
			best, found = a, true
		}
	}
	return best, found
}

// ParseUserAttentionForTest : exposé aux tests du paquet desktop (analyse de la sortie du script).
func ParseUserAttentionForTest(out []byte, leader string, now time.Time) (Attention, bool) {
	return parseUserAttention(out, leader, now)
}
