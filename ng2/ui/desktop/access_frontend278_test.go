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

// #278 (GATE LOT 1) : la ligne « aucun projet » d'un arbre vide ne doit plus recouvrir la bande haute (.empty = position:absolute; inset:0).
// Le banc applique la cascade réelle de style.css : la ligne doit être positionnée dans l'arbre (relative), pas en absolu.
func TestLigneAucunProjetNeRecouvrePasLaBandeHaute278(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	if !strings.Contains(css, ".empty { position: absolute; inset: 0;") {
		t.Skip(".empty n'est plus une couche pleine page : rien à neutraliser")
	}
	m := regexp.MustCompile(`#tree > \.row\.empty \{([^}]*)\}`).FindStringSubmatch(css)
	if m == nil {
		t.Fatal("style.css : la ligne « aucun projet » (.row.empty, position:absolute héritée de .empty) recouvre la bande haute : règle `#tree > .row.empty` manquante")
	}
	if !strings.Contains(m[1], "position: relative") || !strings.Contains(m[1], "inset: auto") {
		t.Errorf("#tree > .row.empty doit repasser en position: relative; inset: auto : %s", m[1])
	}
	// la ligne est bien rendue par app.js avec les classes row empty, dans #tree
	app, _ := os.ReadFile(filepath.Join("frontend", "app.js"))
	if !strings.Contains(string(app), "tree.appendChild(el('div', 'row empty dim'") {
		t.Error("app.js : la ligne « aucun projet » n'est plus 'row empty' dans #tree : adapter la règle CSS")
	}
}
