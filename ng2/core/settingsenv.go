package core

import (
	"bytes"
	"claude-launcher-ng2/platform"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Variables d'environnement du launcher pour toutes les sessions claude :
// recopiées dans le bloc « env » du settings.json utilisateur
// ($CLAUDE_CONFIG_DIR/settings.json). Claude le lit quel que soit son dossier
// de lancement — projet, worktree, teammate démarré dans un sous-dossier (dont
// le .claude/settings.local.json du projet n'est pas vu), hôte ou conteneur —
// au lieu de les taper dans le shell du premier pane, que les teammates (panes
// tmux créés par claude) n'héritent pas.
//
// Seules les clés du launcher sont touchées ; le reste du fichier est gardé.
// La liste des clés écrites est tenue dans claude-launcher/settings-env.json,
// pour retirer une variable enlevée de la config. Un settings.local.json de
// projet l'emporte toujours sur ces valeurs.

type envVar struct{ K, V string }

// githubTokenEnvNames : variables qui portent un jeton GitHub. v8 (#288) : jamais écrites en clair dans le settings.json commun — le jeton GitHub est celui de
// l'IDENTITÉ (coffre users/<id>/vault/_github, injection par stdin, user-backends.md §8).
var githubTokenEnvNames = map[string]bool{"GITHUB_TOKEN": true, "GH_TOKEN": true, "GITHUB_PERSONAL_ACCESS_TOKEN": true}

// GithubTokenResidual : message nommé quand config.conf porte encore un jeton GitHub (GITHUB_TOKEN ou EXTRA_ENVS) — il n'est jamais écrit dans le settings.json ; "" sinon.
func (c Config) GithubTokenResidual() string {
	bad := c.GithubToken != ""
	for _, e := range c.ExtraEnvs {
		if k, _, ok := strings.Cut(strings.TrimSpace(e), "="); ok && githubTokenEnvNames[k] {
			bad = true
		}
	}
	if !bad {
		return ""
	}
	return "config.conf : un jeton GitHub (GITHUB_TOKEN, GH_TOKEN ou GITHUB_PERSONAL_ACCESS_TOKEN) n'est plus écrit dans le settings.json — colle ton jeton dans Réglages › GitHub (coffre de l'identité)"
}

// EnvVars : CLAUDE_DISABLE_MOUSE, CLAUDE_EXPERIMENTAL_TEAMS, puis EXTRA_ENVS (« NOM=valeur »,
// une paire de guillemets autour de la valeur ôtée) ; la dernière l'emporte. Jamais de jeton GitHub (githubTokenEnvNames).
func (c Config) EnvVars() []envVar {
	var v []envVar
	if c.DisableMouse {
		v = append(v, envVar{"CLAUDE_CODE_DISABLE_MOUSE", "1"})
	}
	if c.ExpTeams {
		v = append(v, envVar{"CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS", "1"})
	}
	for _, e := range c.ExtraEnvs {
		k, val, ok := strings.Cut(strings.TrimSpace(e), "=")
		if !ok || !validEnvName(k) || githubTokenEnvNames[k] {
			continue
		}
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		}
		v = append(v, envVar{k, val})
	}
	return v
}

func validEnvName(k string) bool {
	if k == "" || (k[0] >= '0' && k[0] <= '9') {
		return false
	}
	for _, r := range k {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// secretEnv : nom d'une variable à ne jamais taper dans un shell (historique,
// scrollback tmux) : elle ne passe que par settings.json.
func secretEnv(k string) bool {
	u := strings.ToUpper(k)
	for _, s := range []string{"TOKEN", "KEY", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL"} {
		if strings.Contains(u, s) {
			return true
		}
	}
	return false
}

func settingsEnvKeysPath(dir string) string {
	// liste des clés posées PAR LAUNCHER : un launcher ne retire que ce qu'il a lui-même posé (#176) ; sans
	// CL_HUB_NAME, le fichier historique (v6.2.0)
	if os.Getenv(platform.HubNameVar) != "" {
		return filepath.Join(dir, "claude-launcher", "settings-env-"+HubNameSafe()+".json")
	}
	return filepath.Join(dir, "claude-launcher", "settings-env.json")
}

// SyncSettingsEnv : met le bloc env de <dir>/settings.json à jour avec vars ;
// n'écrit que si quelque chose change. Fichier illisible (JSON invalide) :
// laissé tel quel. Une valeur secrète présente : fichier en 0600.
func SyncSettingsEnv(dir string, vars []envVar) error {
	// settings.json est commun à tous les launchers de la racine : lire-modifier-écrire sous verrou (#176)
	return WithFileLock(filepath.Join(dir, "settings.json"), func() error { return syncSettingsEnv(dir, vars) })
}

func syncSettingsEnv(dir string, vars []envVar) error {
	path := filepath.Join(dir, "settings.json")
	if err := guardWrite(path); err != nil { // sous test : jamais le settings.json réel
		return err
	}
	doc := map[string]json.RawMessage{}
	mode := os.FileMode(0o644)
	if b, err := os.ReadFile(path); err == nil {
		if len(bytes.TrimSpace(b)) > 0 {
			if err := json.Unmarshal(b, &doc); err != nil {
				return err
			}
		}
		if fi, err := os.Stat(path); err == nil {
			mode = fi.Mode().Perm()
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	env := map[string]string{}
	if raw, ok := doc["env"]; ok {
		if err := json.Unmarshal(raw, &env); err != nil {
			return err
		}
	}
	var prev []string
	if b, err := os.ReadFile(settingsEnvKeysPath(dir)); err == nil {
		_ = json.Unmarshal(b, &prev)
	}

	before := map[string]string{} // valeurs avant écriture (jamais journalisées : empreintes seulement)
	for k, v := range env {
		before[k] = v
	}
	changed := false
	want := map[string]string{}
	for _, v := range vars {
		want[v.K] = v.V
	}
	for _, k := range prev { // variable retirée de la config du launcher
		if _, ok := want[k]; !ok {
			if _, ok := env[k]; ok {
				delete(env, k)
				changed = true
			}
		}
	}
	secret := false
	for k, v := range want {
		if env[k] != v {
			env[k] = v
			changed = true
		}
		secret = secret || secretEnv(k)
	}
	if secret && mode&0o077 != 0 {
		mode, changed = 0o600, true
	}
	if changed {
		var eb bytes.Buffer
		ee := json.NewEncoder(&eb)
		ee.SetEscapeHTML(false)
		if err := ee.Encode(env); err != nil {
			return err
		}
		doc["env"] = json.RawMessage(bytes.TrimSpace(eb.Bytes()))
		if len(env) == 0 {
			delete(doc, "env")
		}
		// sans échappement HTML (« 2>&1 » d'une commande reste lisible)
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(doc); err != nil {
			return err
		}
		out := bytes.TrimRight(buf.Bytes(), "\n")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := WriteFileAtomic(path, append(out, '\n'), mode); err != nil {
			return err
		}
		journalSecretWrites(dir, env, before, want)
	}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if !sameStrings(keys, prev) {
		b, _ := json.Marshal(keys)
		if err := os.MkdirAll(filepath.Dir(settingsEnvKeysPath(dir)), 0o755); err != nil {
			return err
		}
		return WriteFileAtomic(settingsEnvKeysPath(dir), b, 0o644)
	}
	return nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	s := append([]string{}, b...)
	sort.Strings(s)
	for i := range a {
		if a[i] != s[i] {
			return false
		}
	}
	return true
}

// ── Journal des écritures de secrets de settings.json ─────────────────────
//
// Attribution a posteriori d'une écriture (enquête GH_TOKEN) : qui (binaire, version, sous-commande, launcher, machine, pid),
// quand, quelle clé, longueur et empreinte sha256[:8] de la valeur écrite — JAMAIS la valeur. Un journal par dossier de
// config claude (partagé par les launchers de la racine), en ajout, 0600, tronqué au-delà de 256 Ko.

type secretWrite struct {
	At      string `json:"at"`
	Pid     int    `json:"pid"`
	Bin     string `json:"bin"`
	Version string `json:"version"`
	Cmd     string `json:"cmd"`
	Hub     string `json:"hub,omitempty"`
	Host    string `json:"host"`
	Key     string `json:"key"`
	Len     int    `json:"len"`
	Fp      string `json:"fp"`
	Prev    string `json:"prev,omitempty"` // empreinte de la valeur remplacée
}

func secretFp(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])[:8]
}

func settingsJournalPath(dir string) string {
	return filepath.Join(dir, "claude-launcher", "settings-env-journal.jsonl")
}

const settingsJournalMax = 256 << 10

// journalSecretWrites : une ligne par clé SECRÈTE dont la valeur vient de changer (erreurs ignorées : le journal ne doit
// jamais empêcher la synchronisation).
func journalSecretWrites(dir string, env, before, want map[string]string) {
	var lines []secretWrite
	cmd := "shell"
	if len(os.Args) > 1 {
		cmd = strings.TrimPrefix(os.Args[1], "--")
	}
	hub := ""
	if os.Getenv(platform.HubNameVar) != "" {
		hub = HubNameSafe()
	}
	for k := range want {
		if !secretEnv(k) || before[k] == env[k] {
			continue
		}
		w := secretWrite{At: time.Now().UTC().Format(time.RFC3339), Pid: os.Getpid(), Bin: filepath.Base(os.Args[0]), Version: Version(),
			Cmd: cmd, Hub: hub, Host: platform.RealHostName(), Key: k, Len: len(env[k]), Fp: secretFp(env[k])}
		if old, ok := before[k]; ok {
			w.Prev = secretFp(old)
		}
		lines = append(lines, w)
	}
	if len(lines) == 0 {
		return
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].Key < lines[j].Key })
	p := settingsJournalPath(dir)
	if guardWrite(p) != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if st, err := os.Stat(p); err == nil && st.Size() > settingsJournalMax {
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	for _, w := range lines {
		b, _ := json.Marshal(w)
		_, _ = f.Write(append(b, '\n'))
	}
}
