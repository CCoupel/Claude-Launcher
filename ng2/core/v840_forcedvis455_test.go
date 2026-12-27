package core

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// #455 (LOT-4, v8.4.0) — visibilité forcée d'un teammate. Écrit depuis contracts/desktop-dispatch.md
// « v8.4.0 — visibilité forcée » et contracts/tmux-options.md : cycle normal → forcé visible (s) → normal ;
// « h » n'est plus jamais posé, une entrée « h » existante est ignorée puis retirée ; TeamLine.Forced.

// setForced : pose TeamLine.Forced sans présumer son type (bool ou chaîne « visible »).
func setForced(t *testing.T, l *TeamLine) {
	t.Helper()
	f := reflect.ValueOf(l).Elem().FieldByName("Forced")
	if !f.IsValid() {
		t.Fatal("TeamLine.Forced absent")
	}
	switch f.Kind() {
	case reflect.Bool:
		f.SetBool(true)
	case reflect.String:
		f.SetString("visible")
	default:
		t.Fatalf("TeamLine.Forced : type %s inattendu", f.Kind())
	}
}

// isForced : lit TeamLine.Forced (bool vrai, ou chaîne « visible »).
func isForced(t *testing.T, l TeamLine) bool {
	t.Helper()
	f := reflect.ValueOf(l).FieldByName("Forced")
	if !f.IsValid() {
		t.Fatal("TeamLine.Forced absent")
	}
	switch f.Kind() {
	case reflect.Bool:
		return f.Bool()
	case reflect.String:
		if f.String() != "" && f.String() != "visible" {
			t.Fatalf("Forced = %q : « » ou « visible » attendu", f.String())
		}
		return f.String() == "visible"
	}
	t.Fatalf("TeamLine.Forced : type %s inattendu", f.Kind())
	return false
}

// Règle pure : une entrée « h » est ignorée (lue comme « pas d'entrée ») et n'est pas conservée.
func TestDecidePaneVis455HIgnored(t *testing.T) {
	const now = 1000
	// inactif récent + « h » : plus caché à la main, reste visible, entrée retirée
	d := DecidePaneVis([]VisPane{{ID: "%3", IdleAt: now - 5}}, map[string]string{"%3": "h"}, 30, now)
	if d.Hide["%3"] {
		t.Error("entrée h : pane caché à la main")
	}
	if _, ok := d.Choices["%3"]; ok {
		t.Errorf("entrée h conservée : %v", d.Choices)
	}
	// délai 0 (jamais) + « h » : visible
	d = DecidePaneVis([]VisPane{{ID: "%3", IdleAt: now}}, map[string]string{"%3": "h"}, 0, now)
	if d.Hide["%3"] || len(d.Choices) != 0 {
		t.Errorf("délai 0 : %+v", d)
	}
	// délai écoulé + « h » : la règle automatique s'applique comme sans entrée
	d = DecidePaneVis([]VisPane{{ID: "%3", IdleAt: now - 30}}, map[string]string{"%3": "h"}, 30, now)
	if !d.Hide["%3"] {
		t.Error("délai écoulé : le pane devrait être caché par la règle automatique")
	}
	// « s » : forcé visible, conservé, jamais caché même au-delà du délai
	d = DecidePaneVis([]VisPane{{ID: "%3", IdleAt: 1}}, map[string]string{"%3": "s"}, 30, now)
	if d.Hide["%3"] || d.Choices["%3"] != "s" {
		t.Errorf("forcé visible : %+v", d)
	}
	// forcé visible + masquage désactivé : l'entrée reste (#188)
	d = DecidePaneVis([]VisPane{{ID: "%3", IdleAt: 1}}, map[string]string{"%3": "s"}, -1, now)
	if d.Hide["%3"] || d.Choices["%3"] != "s" {
		t.Errorf("forcé visible, masquage désactivé : %+v", d)
	}
}

// TeamLines : « h » = pas d'entrée (délai restant normal, ni forcé ni fixé) ; « s » = forcé visible.
func TestTeamLines455Forced(t *testing.T) {
	unixOnly(t)
	root, proj := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	_ = os.MkdirAll(root+"/teams/s1", 0o755)
	_ = os.WriteFile(root+"/teams/s1/config.json", []byte(`{"members":[
		{"name":"team-lead","agentType":"team-lead","tmuxPaneId":"%1","cwd":`+jsonq(proj)+`},
		{"name":"dev-2","agentType":"dev-backend","tmuxPaneId":"%9"}]}`), 0o644)
	panes := []ProjPane{
		{PaneInfo: PaneInfo{ID: "%1", Cmd: "2.1.87"}},
		{PaneInfo: PaneInfo{ID: "%9", Cmd: "2.1.87"}, IdleAt: 100},
	}
	reg := []Teammate{{Name: "dev-backend", Tag: "v5"}}
	mate := func(choices map[string]string) TeamLine {
		return TeamLines(reg, proj, panes, choices, 30, 110)[1]
	}
	if l := mate(map[string]string{}); isForced(t, l) || l.Pinned || l.IdleLeft != 20 {
		t.Errorf("sans entrée : %+v", l)
	}
	if l := mate(map[string]string{"%9": "h"}); isForced(t, l) || l.Pinned || l.IdleLeft != 20 {
		t.Errorf("entrée h : lue comme « pas d'entrée » (délai restant 20) : %+v", l)
	}
	l := mate(map[string]string{"%9": "s"})
	if !isForced(t, l) || !l.Pinned || l.IdleLeft != 0 {
		t.Errorf("forcé visible : %+v", l)
	}
	if isForced(t, TeamLines(reg, proj, panes, map[string]string{"%9": "s"}, 30, 110)[0]) {
		t.Error("le leader n'est jamais forcé")
	}
	var z TeamLine
	setForced(t, &z)
	if !isForced(t, z) {
		t.Error("setForced/isForced incohérents")
	}
}

// Cycle réel (tmux isolé) : sans entrée → s (que le pane soit visible ou caché) ; avec entrée → retrait ;
// « h » n'est jamais posé.
func TestTogglePane455Cycle(t *testing.T) {
	i, win, home, _, p, tc := visFixture(t)
	vis := func() string { return i.must(t, "show-options", "-wqv", "-t", win, optVis) }
	apply := func(now int64) ApplyResult {
		t.Helper()
		r, err := ApplyPaneVis(i.run, win, home, tc, 30, now, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	inWin := func() string { return i.must(t, "list-panes", "-t", win, "-F", "#{pane_id}") }
	b := p["b"]
	apply(1000) // début d'inactivité noté

	// visible (récent), sans entrée → forcé visible
	if r := TogglePane(i.run, win, home, tc, b, false); !r.OK || vis() != b+":s" {
		t.Fatalf("normal → forcé visible : %+v %q", r, vis())
	}
	// forcé visible : jamais masqué par le délai
	if r := apply(1100); slices.Contains(r.Hid, b) || !strings.Contains(inWin(), b) { // c (non forcé) peut être masqué
		t.Fatalf("forcé visible masqué : %+v", r)
	}
	// second double-clic : retrait, plus aucune entrée (jamais « h »)
	if r := TogglePane(i.run, win, home, tc, b, false); !r.OK || vis() != "" {
		t.Fatalf("forcé visible → normal : %+v %q", r, vis())
	}
	// état normal : la règle automatique reprend (délai écoulé → caché)
	if r := apply(1101); !slices.Contains(r.Hid, b) {
		t.Fatalf("retour à la règle automatique : %+v", r)
	}
	if strings.Contains(inWin(), b) {
		t.Fatal("b devrait être caché par le délai")
	}
	// caché par le délai, sans entrée → forcé visible, ramené
	if r := TogglePane(i.run, win, home, tc, b, false); !r.OK || vis() != b+":s" {
		t.Fatalf("caché → forcé visible : %+v %q", r, vis())
	}
	if r := apply(1102); len(r.Shown) != 1 || r.Shown[0] != b || !strings.Contains(inWin(), b) {
		t.Fatalf("retour de b : %+v", r)
	}
	// retrait : b est de nouveau soumis au délai (caché dès le tour suivant, inactif depuis longtemps)
	if r := TogglePane(i.run, win, home, tc, b, false); !r.OK || vis() != "" {
		t.Fatalf("retrait : %+v %q", r, vis())
	}
	if r := apply(1103); !slices.Contains(r.Hid, b) {
		t.Fatalf("masquage après retrait : %+v", r)
	}
	if vis() != "" {
		t.Fatalf("@cl_panevis non vide : %q", vis())
	}
	// les autres panes sont intacts (même %id, aucune entrée)
	if got := inWin(); !strings.Contains(got, p["a"]) {
		t.Fatalf("pane actif disparu : %q", got)
	}
}

// Refus conservés (pour poser « s ») : leader, cdp, actif, pane inconnu, projet fermé ; un refus n'écrit rien.
func TestTogglePane455Refusals(t *testing.T) {
	i, win, home, leader, p, tc := visFixture(t)
	for name, pane := range map[string]string{"cdp": p["d"], "leader": leader, "actif": p["a"], "inconnu": "%9999"} {
		if r := TogglePane(i.run, win, home, tc, pane, false); r.OK || r.Msg == "" {
			t.Errorf("bascule de %s permise : %+v", name, r)
		}
	}
	if r := TogglePane(i.run, "=hub:=disparue", home, tc, p["b"], false); r.OK || r.Msg == "" {
		t.Errorf("projet fermé : %+v", r)
	}
	if got := i.must(t, "show-options", "-wqv", "-t", win, optVis); got != "" {
		t.Fatalf("un refus a écrit @cl_panevis : %q", got)
	}
}

// Entrée « h » héritée (posée avant la mise à jour) : ignorée (pas de masquage manuel), retirée par le
// launcher qui a la main au tour suivant ; un double-clic la traite comme « pas d'entrée » → s.
func TestLegacyHEntry455(t *testing.T) {
	i, win, home, _, p, tc := visFixture(t)
	vis := func() string { return i.must(t, "show-options", "-wqv", "-t", win, optVis) }
	b, c := p["b"], p["c"]
	i.must(t, "set-option", "-w", "-t", win, optVis, b+":h "+c+":s")
	r, err := ApplyPaneVis(i.run, win, home, tc, 30, 1000, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Hid) != 0 {
		t.Fatalf("entrée h appliquée : %+v", r)
	}
	if got := vis(); got != c+":s" {
		t.Fatalf("entrée h non retirée, s conservée : %q", got)
	}
	// h posée à nouveau, puis double-clic : traité comme « pas d'entrée » → forcé visible
	i.must(t, "set-option", "-w", "-t", win, optVis, b+":h")
	if res := TogglePane(i.run, win, home, tc, b, false); !res.OK || !strings.Contains(" "+vis()+" ", " "+b+":s ") || strings.Contains(vis(), b+":h") {
		t.Fatalf("double-clic sur entrée h : %+v %q", res, vis())
	}
}
