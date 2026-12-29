package core

// v8.5.0 (#466, T5) — rendu terminal du plan à coches (contracts/user-backends.md §5 bis « rendu (proposition A retenue) ») : colonnes, replis en hauteur, ✗ jamais replié,
// liste blanche ANSI étendue (ESC[<n>A), zone toujours fermée. Cible : planView.render / draw (core/userphaselist.go) et phaseLine (core/userphase335.go).

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

var ansi466 = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func vis466(s string) string { return ansi466.ReplaceAllString(s, "") }

func names466(prefix string, n, size int) []string {
	var out []string
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("%s%d-", prefix, i) // des noms réalistes : une longue suite d'un même caractère serait masquée par phaseDetail
		for len(s) < size {
			s += "lib-"
		}
		out = append(out, s[:size-1]+"z")
	}
	return out
}

// planPkgs466 : plan à un seul groupe de paquets (le projet), la phase « packages » en cours.
func planPkgs466(pk []string, setup int) *planView {
	var st []Step
	for i := 0; i < setup; i++ {
		st = append(st, StepStr(fmt.Sprintf("étape numéro %d", i+1)))
	}
	v := newPlanView()
	v.pm = "apt"
	v.sync(envGroups{Project: EnvSpec{Packages: pk, Setup: st}}, true, 8)
	v.observe("packages", t0466)
	return v
}

// rowsWith466 : lignes visibles du rendu qui contiennent au moins un nom de paquet.
func rowsWith466(lines []string, names []string) []string {
	var out []string
	for _, l := range lines {
		l = vis466(l)
		for _, n := range names {
			if strings.Contains(l, n) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

func TestRenduColonnesSelonLaLargeur466(t *testing.T) {
	// critère d'acceptation : noms de 20 caractères → 1, 3, 4 et 6 colonnes sur 40, 80, 100 et 160 colonnes
	pk := names466("p", 42, 20)
	for _, c := range []struct{ width, cols int }{{40, 1}, {80, 3}, {100, 4}, {160, 6}} {
		lines, _ := planPkgs466(pk, 0).render(c.width, 400, t0466)
		rows := rowsWith466(lines, pk)
		if len(rows) == 0 {
			t.Fatalf("largeur %d : aucune ligne de paquets", c.width)
		}
		first := 0
		for _, n := range pk {
			if strings.Contains(rows[0], n+" ") || strings.HasSuffix(rows[0], n) {
				first++
			}
		}
		if first != c.cols {
			t.Errorf("largeur %d : %d colonnes sur la première ligne, attendu %d\n%s", c.width, first, c.cols, rows[0])
		}
		if want := (42 + c.cols - 1) / c.cols; len(rows) != want {
			t.Errorf("largeur %d : %d lignes de paquets, attendu %d (42 paquets sur %d colonnes)", c.width, len(rows), want, c.cols)
		}
		for _, l := range lines {
			if v := vis466(l); !isTitle466(v) && utf8.RuneCountInString(v) > c.width {
				t.Errorf("largeur %d : ligne de %d caractères : %q", c.width, utf8.RuneCountInString(v), v)
			}
		}
	}
}

func isTitle466(v string) bool {
	return strings.HasPrefix(v, "Commun (") || strings.HasPrefix(v, "Projet (")
}

// Aucune ligne ne dépasse la largeur du terminal, titres de groupe compris : une ligne qui passe à la ligne fausse le nombre de lignes de la zone (ESC[<n>A).
func TestRenduTitresTiennentDansLaLargeur466(t *testing.T) {
	for _, w := range []int{20, 30, 40, 44, 80} {
		lines, _ := planPkgs466(names466("p", 3, 10), 2).render(w, 40, t0466)
		for _, l := range lines {
			if v := vis466(l); utf8.RuneCountInString(v) > w {
				t.Errorf("largeur %d : ligne de %d caractères : %q", w, utf8.RuneCountInString(v), v)
			}
		}
	}
}

func TestRendu42PaquetsSur160ColonnesSixColonnesSeptLignes466(t *testing.T) {
	pk := names466("p", 42, 20) // maquette M1 A : 42 paquets → 6 colonnes × 7 lignes
	lines, _ := planPkgs466(pk, 0).render(160, 40, t0466)
	if rows := rowsWith466(lines, pk); len(rows) != 7 {
		t.Errorf("%d lignes de paquets, attendu 7", len(rows))
	}
	all := vis466(strings.Join(lines, "\n"))
	for _, n := range pk {
		if !strings.Contains(all, n) {
			t.Errorf("paquet %s absent (hauteur suffisante : aucun repli)", n)
		}
	}
}

func TestRenduSansPlafondDeColonnes466(t *testing.T) {
	pk := names466("q", 40, 6) // w = 10 → (400−3)/10 = 39 colonnes (aucun plafond, P1') : 40 noms = 2 lignes de 20
	lines, _ := planPkgs466(pk, 0).render(400, 40, t0466)
	rows := rowsWith466(lines, pk)
	if len(rows) != 2 || strings.Count(rows[0], "◌") != 20 {
		t.Errorf("400 colonnes, 40 noms courts : %d lignes, %d noms sur la première ; attendu 2 lignes de 20 (≤ 39 colonnes, jamais plafonné à 6)", len(rows), strings.Count(rows[0], "◌"))
	}
	if lines, _ = planPkgs466(names466("q", 64, 6), 0).render(1000, 40, t0466); len(rowsWith466(lines, names466("q", 64, 6))) != 1 {
		t.Error("1000 colonnes, 64 noms courts (cellule de 10 : 99 colonnes possibles) : une seule ligne")
	}
}

func TestRenduOrdreParColonne466(t *testing.T) {
	pk := []string{"aaaa", "bbbb", "cccc", "dddd"}
	lines, _ := planPkgs466(pk, 0).render(19, 100, t0466) // w = 8 → (19−3)/8 = 2 colonnes
	rows := rowsWith466(lines, pk)
	if len(rows) != 2 || !(strings.Contains(rows[0], "aaaa") && strings.Contains(rows[0], "cccc")) || !(strings.Contains(rows[1], "bbbb") && strings.Contains(rows[1], "dddd")) {
		t.Errorf("ordre par colonne attendu (a c / b d) : %q", rows)
	}
}

func TestRenduTerminalEtroitCoupeLesNoms466(t *testing.T) {
	// 24 colonnes : une seule colonne possible, de la largeur du terminal ; les noms de 30 caractères sont coupés par « … », jamais renvoyés à la ligne
	pk := names466("n", 4, 30)
	lines, _ := planPkgs466(pk, 0).render(24, 100, t0466)
	for _, l := range lines {
		if v := vis466(l); !isTitle466(v) && utf8.RuneCountInString(v) > 24 {
			t.Errorf("24 colonnes : ligne de %d : %q", utf8.RuneCountInString(v), v)
		}
	}
	rows := rowsWith466(lines, []string{"n0", "n1", "n2", "n3"})
	if len(rows) != 4 {
		t.Fatalf("une colonne, 4 lignes : %d", len(rows))
	}
	for _, r := range rows {
		if !strings.Contains(r, "…") {
			t.Errorf("nom plus long que la colonne : coupé par « … » : %q", r)
		}
	}
}

func TestRenduReplisEnHauteur466(t *testing.T) {
	pk := names466("p", 30, 20)
	v := planPkgs466(append(pk, "pfail"), 12)
	inst := map[string]bool{}
	for _, n := range pk[:20] {
		inst[n] = true
	}
	v.applyProbe("packages", probeResult{PM: "apt", Installed: inst}) // 20 ✓, 10 ◌, 1 à venir en échec
	v.setRefusal("paquets non installés : pfail — voir le journal")
	v.finish(false, false, t0466)
	const w, h = 40, 16
	lines, start := v.render(w, h, t0466)
	if zone := len(lines) - start; zone > h-4 {
		t.Errorf("zone redessinée de %d lignes > lignes − 4 = %d", zone, h-4)
	}
	all := vis466(strings.Join(lines, "\n"))
	if !strings.Contains(all, "✗ pfail") {
		t.Errorf("un ✗ n'est jamais replié :\n%s", all)
	}
	if !regexp.MustCompile(`✓ \d+ installés`).MatchString(all) {
		t.Errorf("paquets ✓ de la phase en cours : repli « ✓ <N> installés » attendu :\n%s", all)
	}
	if !regexp.MustCompile(`○ setup du projet 0/12 \(12 étapes\)|… et \d+ autres ○`).MatchString(all) {
		t.Errorf("phases à venir sur une ligne « ○ <phase> 0/<n> (<n> étapes) » attendu :\n%s", all)
	}
	// assez de hauteur : plan complet, aucun repli
	lines, _ = v.render(160, 200, t0466)
	if all = vis466(strings.Join(lines, "\n")); regexp.MustCompile(`✓ \d+ installés|… et \d+ autres|\(\d+ étapes\)`).MatchString(all) {
		t.Errorf("assez de place : aucun repli attendu :\n%s", all)
	}
}

func TestRenduEchecsJamaisReplies466(t *testing.T) {
	pk := names466("f", 60, 20)
	v := planPkgs466(pk, 0)
	v.applyProbe("packages", probeResult{PM: "apt"})
	v.setRefusal("paquets non installés : " + strings.Join(pk, " ") + " — voir")
	v.finish(false, false, t0466)
	lines, _ := v.render(40, 10, t0466)
	if n := strings.Count(vis466(strings.Join(lines, "\n")), "✗ f"); n != 60 {
		t.Errorf("les 60 ✗ restent visibles, %d vus", n)
	}
}

func TestRenduTitresEtCouleurs466(t *testing.T) {
	v := view466(8)
	v.observe("pkgs-common", t0466)
	v.applyProbe("pkgs-common", probeResult{PM: "apt", Installed: map[string]bool{"jq": true}})
	lines, _ := v.render(100, 60, t0466)
	raw := strings.Join(lines, "\n")
	all := vis466(raw)
	for _, want := range []string{"Commun", "Projet", "✓ jq", "◌ curl", "○ make", "○ 1/3 Dépendances", "paquets communs 1/2"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q absent du rendu :\n%s", want, all)
		}
	}
	if strings.Index(all, "Commun") > strings.Index(all, "Projet") {
		t.Error("le groupe Commun précède le groupe Projet")
	}
	for mark, col := range map[string]string{"✓": "32", "◌": "33"} {
		if !strings.Contains(raw, "\x1b["+col+"m"+mark) {
			t.Errorf("%s doit être en SGR %s", mark, col)
		}
	}
	v.finish(false, false, t0466)
	lines, _ = v.render(100, 60, t0466)
	if !strings.Contains(strings.Join(lines, "\n"), "\x1b[31m✗") {
		t.Error("✗ en SGR 31 (rouge)")
	}
}

// Séquences émises par draw() : liste blanche SGR 0/1/2/31/32/33, effacement de ligne, ESC[<n>A ; zone fermée (curseur sous le plan) à chaque dessin.
func TestRenduSequencesAnsiEtZoneFermee466(t *testing.T) {
	var out bytes.Buffer
	v := view466(8)
	w, h := 80, 24
	cursor := 0 // ligne du curseur sous le plan (\r\n = +1, ESC[nA = −n)
	step := func(f func()) {
		out.Reset()
		f()
		s := out.String()
		for _, seq := range ansi466.FindAllString(s, -1) {
			if !regexp.MustCompile(`^\x1b\[(0|1|2|31|32|33)m$|^\x1b\[K$|^\x1b\[\d+A$`).MatchString(seq) {
				t.Errorf("séquence hors liste blanche : %q", seq)
			}
			if m := regexp.MustCompile(`^\x1b\[(\d+)A$`).FindStringSubmatch(seq); m != nil {
				if n, _ := strconv.Atoi(m[1]); n > h-4 {
					t.Errorf("ESC[%dA : n > hauteur de la zone (%d)", n, h-4)
				}
			}
		}
		cursor += strings.Count(s, "\r\n")
		for _, m := range regexp.MustCompile(`\x1b\[(\d+)A`).FindAllStringSubmatch(s, -1) {
			n, _ := strconv.Atoi(m[1])
			cursor -= n
		}
		if cursor != v.printed {
			t.Errorf("le curseur doit rester SOUS le plan (zone fermée) : ligne %d, plan de %d lignes\n%q", cursor, v.printed, s)
		}
	}
	step(func() { v.observe("tools", t0466); v.draw(&out, w, h, t0466) })
	step(func() { v.observe("pkgs-common", t0466); v.draw(&out, w, h, t0466) })
	step(func() {
		v.applyProbe("pkgs-common", probeResult{PM: "apt", Installed: map[string]bool{"jq": true}})
		v.draw(&out, w, h, t0466)
	})
	step(func() { v.observe("setup 2/3", t0466); v.draw(&out, w, h, t0466) })
	step(func() { v.finish(true, true, t0466); v.draw(&out, w, h, t0466); v.freeze() })
}

// Un libellé de setup ne fait JAMAIS émettre une séquence de plus : contrôles retirés (phaseDetail) avant l'affichage.
func TestRenduNeLaissePasPasserDeControle466(t *testing.T) {
	v := newPlanView()
	v.sync(envGroups{Project: EnvSpec{Setup: []Step{StepStr("echo \x1b[2J\x1b]0;titre\x07 fin"), {Obj: true, Name: "a\x1b[31mb", Run: []string{"x"}}}}}, true, 8)
	v.observe("setup 1/2", t0466)
	lines, _ := v.render(80, 24, t0466)
	for _, seq := range ansi466.FindAllString(strings.Join(lines, "\n"), -1) {
		if !regexp.MustCompile(`^\x1b\[(0|1|2|31|32|33)m$`).MatchString(seq) {
			t.Errorf("séquence injectée par un libellé : %q", seq)
		}
	}
	for _, bad := range []string{"\x1b[2J", "\x1b]0", "\x07"} {
		if strings.Contains(strings.Join(lines, "\n"), bad) {
			t.Errorf("%q injecté", bad)
		}
	}
}

// phaseLine : la zone est fermée avant tout autre texte ; taille du terminal (repli 80 × 24) ; hook items complet, seulement s'il change.
func TestPhaseLineTailleEtItems466(t *testing.T) {
	var out bytes.Buffer
	var got [][]PhaseItem
	ctx := withItemsHook(withPhaseState(context.Background()), func(it []PhaseItem) { got = append(got, it) })
	pl := newPhaseLine(ctx, &out)
	if c, r := pl.dims(); c != 80 || r != 24 {
		t.Errorf("sans taille connue : 80 × 24, reçu %d × %d", c, r)
	}
	pl2 := newPhaseLine(withTermSize(ctx, func() (int, int) { return 160, 50 }), &out)
	if c, r := pl2.dims(); c != 160 || r != 50 {
		t.Errorf("taille de l'onglet : 160 × 50, reçu %d × %d", c, r)
	}
	pl3 := newPhaseLine(withTermSize(ctx, func() (int, int) { return 5, 3 }), &out)
	if c, r := pl3.dims(); c != 80 || r != 24 {
		t.Errorf("taille absurde : repli 80 × 24, reçu %d × %d", c, r)
	}
	pl.sync(groups466(), true, 8)
	pl.begin("tools", "commun", "installation des outils")
	n := len(got)
	if n != 1 || len(got[0]) == 0 {
		t.Fatalf("1 envoi de la liste complète attendu, reçu %d", n)
	}
	pl.tick() // rien n'a changé (la durée seule n'est pas dans items) : aucun nouvel envoi
	if len(got) != n {
		t.Errorf("tick sans changement d'état : la liste n'est pas renvoyée (%d envois)", len(got))
	}
	pl.begin("pkgs-common", "commun", "paquets communs")
	if len(got) != n+1 {
		t.Errorf("changement de phase : un nouvel envoi attendu (%d)", len(got))
	}
	pl.ready()
	last := got[len(got)-1]
	for _, it := range last {
		if it.St != "done" {
			t.Errorf("prêt : tout ✓, reçu %+v", it)
		}
	}
	// zone fermée : le texte suivant part d'un début de ligne, sous le plan
	if s := out.String(); !strings.HasSuffix(s, "\r\n") {
		t.Errorf("la zone doit se terminer par un retour à la ligne (curseur sous le plan) : %q", s[max(0, len(s)-20):])
	}
}
