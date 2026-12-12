package desktop

import (
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// #278 : la page de demande d'accès (M2 B) respecte la CSP (aucun script ni style en ligne) et se rend en échappant le message.
func TestAccessPageCSPEtEchappement278(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "access.html"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, bad := range []string{" style=", "<style", "javascript:"} {
		if strings.Contains(src, bad) {
			t.Errorf("access.html : %q interdit (CSP style-src/script-src 'self')", bad)
		}
	}
	if regexp.MustCompile(`(?i)\son[a-z]+=`).MatchString(src) {
		t.Error("access.html : gestionnaire d'évènement en ligne interdit")
	}
	for _, m := range regexp.MustCompile(`(?is)<script[^>]*>`).FindAllString(src, -1) {
		if !strings.Contains(m, " src=") {
			t.Errorf("access.html : script en ligne interdit : %s", m)
		}
	}
	tpl, err := template.New("a").Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{"unknown", "pending", "rejected", "suspended", "revoked", "closed", "toomany"} {
		var sb strings.Builder
		err := tpl.Execute(&sb, map[string]any{"Base": "/claude", "State": st, "Login": "max", "Initials": "MA", "Date": "12/12/2026", "Version": "v8.1.0",
			"LogoutURL": "/claude/oauth2/sign_out", "Message": "<script>alert(1)</script>", "Reason": "<img src=x onerror=1>"})
		if err != nil {
			t.Fatalf("état %s : %v", st, err)
		}
		out := sb.String()
		if strings.Contains(out, "<script>alert") || strings.Contains(out, "<img src=x") {
			t.Errorf("état %s : message ou motif non échappé", st)
		}
	}
}

// #278 : la page Comptes est au rail de l'espace Administration, masquée hors mode proxy.
func TestPageComptesAuRail278(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"['comptes', 'Comptes']", "page !== 'comptes' || accProxy()", "comptes: stPageComptes", "'accountList'", "'accountSetLimits'", "'accountStopProjects'"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("settings.js : il manque %s", want)
		}
	}
}
