package core

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 401/403 du point de consommation : le jeton (setup-token : inférence seulement) est ENREGISTRÉ, marqué « consommation non lisible » ; les formes invalides restent refusées.
func TestClaudeTokenSetup401Enregistre286(t *testing.T) {
	for _, status := range []int{401, 403} {
		f := &fakeClaudeUsage286{status: status}
		f.serve(t)
		sp := claudeSpace286(t)
		if _, err := claudeSet286(sp); err != nil {
			t.Fatalf("HTTP %d : refusé à tort : %v", status, err)
		}
		info, err := sp.ClaudeTokenStatus()
		if err != nil || !info.Set || !info.UsageUnreadable {
			t.Errorf("HTTP %d : état %+v %v", status, info, err)
		}
		if tok, _ := sp.ReadClaudeToken(); tok != claudeTok286 {
			t.Errorf("HTTP %d : jeton non injectable", status)
		}
	}
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	if _, err := claudeSet286(sp); err != nil {
		t.Fatal(err)
	}
	if info, _ := sp.ClaudeTokenStatus(); info.UsageUnreadable {
		t.Error("un 200 marqué non lisible")
	}
}

// Un jeton supprimé est retiré des sessions ouvertes, un nouveau y est posé par le stdin (jamais argv).
func TestJetonClaudeDansLesSessionsOuvertes286(t *testing.T) {
	dir, e := lotFake281(t)
	_ = os.WriteFile(filepath.Join(dir, "session"), nil, 0o644)
	if err := e.SetSessionClaudeToken("obj", ""); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	if !strings.Contains(string(b), "set-environment -r -t =cl CLAUDE_CODE_OAUTH_TOKEN") {
		t.Errorf("retrait absent :\n%s", b)
	}
	if err := e.SetSessionClaudeToken("obj", "tok-NOUVEAU286"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, "calls.log"))
	in, _ := os.ReadFile(filepath.Join(dir, "stdin.log"))
	if strings.Contains(string(b), "NOUVEAU286") || !strings.Contains(string(in), "tok-NOUVEAU286") {
		t.Errorf("jeton dans argv ou absent du stdin :\n%s\n%s", b, in)
	}
	_ = os.Remove(filepath.Join(dir, "session")) // pas de session : sans effet
	if err := e.SetSessionClaudeToken("obj", ""); err != nil {
		t.Error(err)
	}
}

// Le script d'écriture du settings.json : écrit si le fichier est celui qui a été lu, sinon sortie 6 (relire et refusionner) ; le verrou est rendu.
func TestScriptEcritureSettingsConditionnelle284(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	f := filepath.Join(d, "settings.json")
	run := func(content, want string) int {
		c := exec.Command("sh", "-c", userSettingsWriteSrc, "sh", "65536", f, want)
		c.Stdin = strings.NewReader(content)
		err := c.Run()
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0
	}
	if rc := run(`{"a":1}`, ""); rc != 0 { // absent, attendu absent
		t.Fatalf("création : %d", rc)
	}
	if rc := run(`{"b":2}`, ""); rc != 6 { // existe maintenant : l'écrivain concurrent a gagné
		t.Errorf("fichier apparu entre-temps : %d, attendu 6", rc)
	}
	if b, _ := os.ReadFile(f); string(b) != `{"a":1}` {
		t.Errorf("fichier écrasé : %q", b)
	}
	sum := sha256.Sum256([]byte(`{"a":1}`))
	if rc := run(`{"a":1,"b":2}`, hex.EncodeToString(sum[:])); rc != 0 {
		t.Errorf("contenu inchangé : %d", rc)
	}
	if rc := run(`{"z":9}`, hex.EncodeToString(sum[:])); rc != 6 {
		t.Errorf("contenu changé : %d, attendu 6", rc)
	}
	if _, err := os.Stat(filepath.Join(d, ".cl-settings.lock")); err == nil {
		t.Error("verrou non rendu")
	}
	if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
		t.Errorf("droits %v", st.Mode().Perm())
	}
}

// Écriture concurrente pendant la fusion : sortie 6, relecture, nouvelle fusion — la mise à jour de l'autre écrivain est conservée, notre hook posé.
func TestHookNavigateurRelitSiModifie284(t *testing.T) {
	dir, e := hookFake284(t)
	fake, _ := os.ReadFile(filepath.Join(dir, "docker"))
	s := strings.Replace(string(fake), `*mktemp*) cat >`, `*mktemp*) if [ -f "`+dir+`/conflict" ]; then rm "`+dir+`/conflict"; echo '{"autre":1}' > "$F/settings.json"; exit 6; fi; cat >`, 1)
	if s == string(fake) {
		t.Fatal("faux docker non modifié")
	}
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(s), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "conflict"), nil, 0o644)
	if n := e.InstallUserBrowserHook("obj"); len(n) != 0 {
		t.Fatalf("notes : %v", n)
	}
	m := settings284(t, dir)
	if m["autre"] != float64(1) || m["hooks"] == nil || writes284(dir) != 1 {
		t.Errorf("fusion après conflit : %v (écritures %d)", m, writes284(dir))
	}
}

// 301 des anciennes formes et des dossiers : la query est conservée telle que reçue, sans changer l'hôte ni le chemin (aucune redirection ouverte).
func TestFilesRedirectionGardeLaQuery284(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "doc"), 0o755)
	h := NewFilesHandler(func() []FilesEntry {
		return []FilesEntry{{Cat: "TEST", Proj: "alpha", Root: root, Legacy: "test-alpha"}}
	})
	for _, c := range []struct{ path, want string }{
		{"/files/test-alpha/doc/x.html?v=1&a=%2F%2Fevil", "/files/_admin/TEST/alpha/doc/x.html?v=1&a=%2F%2Fevil"},
		{"/files/_admin/TEST/alpha?z=1", "/files/_admin/TEST/alpha/?z=1"},
		{"/files/_admin/TEST/alpha/doc?z=1", "/files/_admin/TEST/alpha/doc/?z=1"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != 301 || rec.Header().Get("Location") != c.want {
			t.Errorf("%s : %d %q, attendu 301 vers %q", c.path, rec.Code, rec.Header().Get("Location"), c.want)
		}
	}
}
