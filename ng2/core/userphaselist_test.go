package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

var devSgrRE466 = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func devPlain466(s string) string { return devSgrRE466.ReplaceAllString(s, "") }

func devNames466(n, size int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%0*d", size, i)
		out[i] = strings.Repeat("p", size-len(fmt.Sprint(i))) + fmt.Sprint(i)
	}
	return out
}

func devCells466(ns []string, st string) []pkgCell {
	c := make([]pkgCell, len(ns))
	for i, n := range ns {
		c[i] = pkgCell{st, n}
	}
	return c
}

// Colonnes (contrat) : noms de 20 caractères → 1, 3, 4 et 6 colonnes sur 40, 80, 100 et 160 colonnes ; sans plafond ; ordre par colonne.
func TestGrilleColonnes466(t *testing.T) {
	for _, tc := range []struct{ width, cols int }{{40, 1}, {80, 3}, {100, 4}, {160, 6}} {
		for _, n := range []int{4, 42} {
			lines := grid(devCells466(devNames466(n, 20), ItemDone), tc.width)
			rows := (n + tc.cols - 1) / tc.cols // les colonnes vides ne sont pas dessinées
			want := (n + rows - 1) / rows
			first := devPlain466(lines[0])
			if got := strings.Count(first, "✓"); got != want {
				t.Errorf("largeur %d, %d paquets : %d colonnes, attendu %d\n%q", tc.width, n, got, want, first)
			}
			for _, l := range lines {
				if w := len([]rune(devPlain466(l))); w > tc.width-1 {
					t.Errorf("largeur %d : ligne de %d caractères (jamais renvoyée à la ligne) : %q", tc.width, w, devPlain466(l))
				}
			}
		}
	}
	// ordre par colonne : 42 paquets sur 6 colonnes → 7 lignes, la 2e colonne commence au 8e paquet
	l := grid(devCells466(devNames466(42, 20), ItemDone), 160)
	if len(l) != 7 || !strings.Contains(devPlain466(l[0]), "ppppppppppppppppppp7") {
		t.Errorf("ordre par colonne : %d lignes\n%q", len(l), devPlain466(l[0]))
	}
	// large sans plafond : 300 colonnes → 12 colonnes pour des noms de 20
	if got := strings.Count(devPlain466(grid(devCells466(devNames466(42, 20), ItemDone), 300)[0]), "✓"); got != 11 {
		t.Errorf("300 colonnes : %d colonnes, attendu 11 (12 de large, 4 lignes, sans plafond)", got)
	}
	// nom trop long : coupé, jamais renvoyé à la ligne
	long := grid(devCells466([]string{strings.Repeat("x", 60)}, ItemRunning), 80)
	if len([]rune(devPlain466(long[0]))) > 79 || !strings.Contains(long[0], "…") {
		t.Errorf("nom long non coupé : %q", devPlain466(long[0]))
	}
}

func devView466(t *testing.T, g envGroups, boot int) *planView {
	t.Helper()
	v := newPlanView()
	v.sync(g, true, boot)
	return v
}

func devStOf466(v *planView, k, n string) string {
	for _, it := range v.items() {
		if it.K == k && it.N == n {
			return it.St
		}
	}
	return "?"
}

// Déductions : paquets sondés ✓, groupes non commencés ○, phase suivante ⇒ ✓, setup i/n, refus.
func TestDeductionsCoches466(t *testing.T) {
	g := envGroups{Common: EnvSpec{Packages: []string{"jq", "apk:autre"}}, Project: EnvSpec{Packages: []string{"make", "gcc"}, Setup: []Step{StepStr("a"), StepStr("b"), StepStr("c")}}}
	v := devView466(t, g, 7)
	now := time.Now()
	for _, ph := range []string{"tools", "sudo", "env", "pkgs-common"} {
		v.observe(ph, now)
	}
	if devStOf466(v, "pkg", "jq") != ItemRunning || devStOf466(v, "pkg", "make") != ItemTodo {
		t.Errorf("entrée de phase : %+v", v.items())
	}
	// P2 : paquet d'un autre gestionnaire masqué dès que le gestionnaire est connu
	v.applyProbe("pkgs-common", probeResult{PM: "apt", Installed: map[string]bool{"jq": true}})
	if devStOf466(v, "pkg", "autre") != "?" {
		t.Error("paquet d'un autre gestionnaire encore affiché")
	}
	if st, note := v.pkgState(v.block("pkgs-common"), "jq"); st != ItemDone || note != "déjà présent" {
		t.Errorf("jq : %s %q", st, note)
	}
	v.observe("setup-common 1/1", now) // phase suivante ⇒ éléments antérieurs ✓
	v.observe("packages", now)
	v.applyProbe("packages", probeResult{PM: "apt", Installed: map[string]bool{"make": true}})
	if devStOf466(v, "pkg", "make") != ItemDone || devStOf466(v, "pkg", "gcc") != ItemRunning {
		t.Errorf("sonde : %+v", v.items())
	}
	v.observe("setup 2/3", now)
	if devStOf466(v, "pkg", "gcc") != ItemDone || devStOf466(v, "setup", "1/3 a") != ItemDone || devStOf466(v, "setup", "2/3 b") != ItemRunning || devStOf466(v, "setup", "3/3 c") != ItemTodo {
		t.Errorf("setup 2/3 : %+v", v.items())
	}
	v.finish(false, false, now) // refus pendant l'étape 2
	if devStOf466(v, "setup", "2/3 b") != ItemFailed || devStOf466(v, "setup", "3/3 c") != ItemTodo || devStOf466(v, "setup", "1/3 a") != ItemDone {
		t.Errorf("refus : %+v", v.items())
	}
}

func TestRefusPaquetsMarqueSeulementLesNomsAffichables466(t *testing.T) {
	g := envGroups{Project: EnvSpec{Packages: []string{"make", "gcc", "zlib"}}}
	v := devView466(t, g, 7)
	now := time.Now()
	for _, ph := range []string{"tools", "sudo", "env", "packages"} {
		v.observe(ph, now)
	}
	v.applyProbe("packages", probeResult{PM: "apt", Installed: map[string]bool{"make": true}})
	v.setRefusal("paquets non installés : gcc inconnu — voir le journal /var/log/cl-install.log")
	v.finish(false, false, now)
	if devStOf466(v, "pkg", "gcc") != ItemFailed || devStOf466(v, "pkg", "make") != ItemDone || devStOf466(v, "pkg", "zlib") != ItemTodo {
		t.Errorf("refus nommé : %+v", v.items())
	}
	// aucun nom reconnu : tout ce qui n'est pas installé après la dernière sonde est ✗
	v2 := devView466(t, g, 7)
	for _, ph := range []string{"tools", "sudo", "env", "packages"} {
		v2.observe(ph, now)
	}
	v2.applyProbe("packages", probeResult{PM: "apt", Installed: map[string]bool{"make": true}})
	v2.setRefusal("paquets non installés : ??? — voir")
	v2.finish(false, false, now)
	if devStOf466(v2, "pkg", "gcc") != ItemFailed || devStOf466(v2, "pkg", "zlib") != ItemFailed {
		t.Errorf("refus sans nom : %+v", v2.items())
	}
}

// Rendu complet : plan complet des deux groupes, repli en hauteur (lignes − 4), ✗ jamais replié, zone redessinée par ESC[<n>A (n ≤ hauteur de la zone), zone fermée.
func TestRenduZoneEtReplis466(t *testing.T) {
	g := envGroups{Common: EnvSpec{Packages: []string{"jq"}, Setup: StepsOf("echo c")}, Project: EnvSpec{Packages: devNames466(42, 20), Setup: []Step{StepStr("a"), StepStr("b"), StepStr("c")}}}
	v := devView466(t, g, 7)
	now := time.Now()
	for _, ph := range []string{"tools", "sudo", "env", "pkgs-common", "setup-common 1/1", "packages"} {
		v.observe(ph, now)
	}
	inst := map[string]bool{}
	for _, n := range devNames466(42, 20)[:17] {
		inst[n] = true
	}
	v.applyProbe("packages", probeResult{PM: "apt", Installed: inst})
	// terminal étroit 40 × 16 : zone ≤ 12 lignes
	lines, start := v.render(40, 16, now)
	if h := len(lines) - start; h > 12 {
		t.Errorf("zone de %d lignes, au plus 12 (lignes − 4)", h)
	}
	all := devPlain466(strings.Join(lines, "\n"))
	if !strings.Contains(all, "17 installés") || !strings.Contains(all, "autres ◌") {
		t.Errorf("replis absents :\n%s", all)
	}
	if !strings.Contains(all, "○ setup du projet 0/3 (3 étapes)") {
		t.Errorf("bloc à venir non replié sur une ligne :\n%s", all)
	}
	// terminal 160 × 40 : plan complet, 6 colonnes, aucun repli
	lines, _ = v.render(160, 40, now)
	all = devPlain466(strings.Join(lines, "\n"))
	for _, w := range []string{"Commun (socle", "Projet (env-template.yaml", "paquets du projet 17/42", "1/3 a", "3/3 c", "setup commun 1/1"} {
		if !strings.Contains(all, w) {
			t.Errorf("%q absent du plan complet :\n%s", w, all)
		}
	}
	if strings.Contains(all, "installés") {
		t.Error("repli inutile sur un grand terminal")
	}
	// ✗ jamais replié
	v.setRefusal("paquets non installés : " + devNames466(42, 20)[41] + " — voir")
	v.finish(false, false, now)
	lines, _ = v.render(40, 16, now)
	if all = devPlain466(strings.Join(lines, "\n")); !strings.Contains(all, "✗ "+devNames466(42, 20)[41]) {
		t.Errorf("le ✗ a été replié :\n%s", all)
	}
}

// La zone est redessinée sur place : ESC[<n>A avec n ≤ hauteur de la zone, plus aucune ligne figée touchée, et refermée par close().
func TestRedessinZone466(t *testing.T) {
	var out bytes.Buffer
	var got [][]PhaseItem
	ctx := withItemsHook(withPhaseState(t.Context()), func(it []PhaseItem) { got = append(got, it) })
	pl := newPhaseLine(ctx, &out)
	pl.size = func() (int, int) { return 80, 24 }
	g := envGroups{Project: EnvSpec{Packages: []string{"make", "gcc"}, Setup: StepsOf("a")}}
	pl.sync(g, true, 7)
	pl.begin("tools", "commun", "outils")
	pl.begin("packages", "projet", "paquets")
	pl.tick()
	pl.begin("setup 1/1", "projet", "setup")
	pl.ready()
	s := out.String()
	for _, m := range regexp.MustCompile(`\x1b\[(\d+)A`).FindAllStringSubmatch(s, -1) {
		var n int
		fmt.Sscan(m[1], &n)
		if n < 1 || n > 12 {
			t.Errorf("remontée de %d lignes hors de la zone", n)
		}
	}
	if !strings.Contains(devPlain466(s), "✓ setup du projet 1/1") || !strings.HasSuffix(s, "\r\n") {
		t.Errorf("zone non fermée par la liste complète cochée :\n%q", devPlain466(s))
	}
	if len(got) == 0 {
		t.Fatal("aucune liste émise")
	}
	last := got[len(got)-1]
	for _, it := range last {
		if it.St != ItemDone {
			t.Errorf("élément non coché à « prêt » : %+v", it)
		}
	}
	b, _ := json.Marshal(last)
	if !strings.Contains(string(b), `"g":"projet","k":"pkg","n":"make","st":"done"`) {
		t.Errorf("forme JSON : %s", b)
	}
}
