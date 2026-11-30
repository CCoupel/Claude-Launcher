package core

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hookFake284 : faux docker dont l'exec lit et écrit /space/.claude/settings.json dans files/settings.json ; writes.log compte les écritures.
func hookFake284(t *testing.T) (dir string, e Engine) {
	t.Helper()
	dir, e = lotFake281(t)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
F="` + dir + `/files"
case "$1" in
  inspect) echo github-9 ;;
  exec)
    case "$*" in
      *"echo L; elif"*) if [ -f "$F/link" ]; then echo L; elif [ -f "$F/settings.json" ]; then echo F; head -c 65537 "$F/settings.json"; else echo N; fi ;;
      *mktemp*) cat > "$F/settings.json.tmp" && mv "$F/settings.json.tmp" "$F/settings.json" && chmod 600 "$F/settings.json" && echo w >> "` + dir + `/writes.log" ;;
      *) cat >/dev/null ;;
    esac ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, e
}

func settings284(t *testing.T, dir string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "files", "settings.json"))
	if err != nil {
		t.Fatalf("settings.json absent : %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("settings.json invalide : %v\n%s", err, b)
	}
	return m
}

func writes284(dir string) int {
	b, _ := os.ReadFile(filepath.Join(dir, "writes.log"))
	return strings.Count(string(b), "w")
}

// Première installation : le hook est posé, il n'affiche que CL_BROWSER_HINT (jamais un jeton), droits 0600 ; une seconde installation n'écrit rien.
func TestHookNavigateurInstalleEtIdempotent284(t *testing.T) {
	dir, e := hookFake284(t)
	if n := e.InstallUserBrowserHook("obj"); len(n) != 0 {
		t.Fatalf("notes : %v", n)
	}
	m := settings284(t, dir)
	raw, _ := json.Marshal(m)
	if !strings.Contains(string(raw), "CL_BROWSER_HINT") || strings.Contains(string(raw), "TOKEN") {
		t.Errorf("hook : %s", raw)
	}
	if st, _ := os.Stat(filepath.Join(dir, "files", "settings.json")); st == nil || st.Mode().Perm() != 0o600 {
		t.Errorf("droits : %v", st)
	}
	if n := e.InstallUserBrowserHook("obj"); len(n) != 0 || writes284(dir) != 1 {
		t.Errorf("seconde installation : notes %v, écritures %d (1 attendue)", n, writes284(dir))
	}
	// la commande du hook affiche le hint, et lui seul
	hooks := m["hooks"].(map[string]any)["SessionStart"].([]any)
	cmd := hooks[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
	c := exec.Command("sh", "-c", cmd)
	c.Env = []string{"CL_BROWSER_HINT=voici le hint", "CLAUDE_CODE_OAUTH_TOKEN=SECRETJETON284", "GH_TOKEN=SECRETGH284"}
	out, _ := c.CombinedOutput()
	if strings.TrimSpace(string(out)) != "voici le hint" {
		t.Errorf("le hook affiche %q", out)
	}
}

// Les réglages existants de l'utilisateur (autres hooks, env, permissions) sont conservés ; une ancienne version de notre hook est remplacée ; le retrait est propre.
func TestHookNavigateurPreserveLeReste284(t *testing.T) {
	dir, e := hookFake284(t)
	old := `{"env":{"A":"1"},"permissions":{"allow":["Bash(ls)"]},"model":"x","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo pre"}]}],` +
		`"SessionStart":[{"hooks":[{"type":"command","command":"echo mien"}]},{"hooks":[{"type":"command","command":"printf old ` + browserHookMark + `"}]}]}}`
	_ = os.WriteFile(filepath.Join(dir, "files", "settings.json"), []byte(old), 0o644)
	if n := e.InstallUserBrowserHook("obj"); len(n) != 0 {
		t.Fatalf("notes : %v", n)
	}
	m := settings284(t, dir)
	if m["env"].(map[string]any)["A"] != "1" || m["model"] != "x" || m["permissions"] == nil {
		t.Errorf("réglages perdus : %v", m)
	}
	h := m["hooks"].(map[string]any)
	if h["PreToolUse"] == nil {
		t.Error("hook PreToolUse perdu")
	}
	ss := h["SessionStart"].([]any)
	raw, _ := json.Marshal(ss)
	if len(ss) != 2 || !strings.Contains(string(raw), "echo mien") || strings.Contains(string(raw), "printf old") || strings.Count(string(raw), browserHookMark) != 1 {
		t.Errorf("SessionStart : %s", raw)
	}
	if err := e.RemoveUserBrowserHook("obj"); err != nil {
		t.Fatal(err)
	}
	m = settings284(t, dir)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), browserHookMark) || !strings.Contains(string(raw), "echo mien") || !strings.Contains(string(raw), "echo pre") || m["model"] != "x" {
		t.Errorf("après retrait : %s", raw)
	}
}

// JSON invalide, lien : refus nommé, fichier laissé tel quel, aucune écriture.
func TestHookNavigateurRefusSansPerte284(t *testing.T) {
	dir, e := hookFake284(t)
	bad := "{ pas du json"
	f := filepath.Join(dir, "files", "settings.json")
	_ = os.WriteFile(f, []byte(bad), 0o644)
	n := e.InstallUserBrowserHook("obj")
	if len(n) != 1 || !strings.Contains(n[0], "consigne du navigateur non installée") || !strings.Contains(n[0], "JSON invalide") {
		t.Errorf("notes : %v", n)
	}
	if b, _ := os.ReadFile(f); string(b) != bad || writes284(dir) != 0 {
		t.Errorf("fichier modifié : %q (écritures %d)", b, writes284(dir))
	}
	_ = os.WriteFile(filepath.Join(dir, "files", "link"), nil, 0o644)
	if n := e.InstallUserBrowserHook("obj"); len(n) != 1 || !strings.Contains(n[0], "lien") || writes284(dir) != 0 {
		t.Errorf("lien : %v (écritures %d)", n, writes284(dir))
	}
}
