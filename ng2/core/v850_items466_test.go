package core

// v8.5.0 (#466, T3) — modèle d'éléments et déduction des états (contracts/user-backends.md §5 bis « Liste à coches ») sur planView (core/userphaselist.go).
// Cycle d'une ouverture : sync (env transmis) → observe (phase lue) → applyProbe (sonde) → setRefusal + finish(false) (refus) | finish(true, true) (prêt).

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

var t0466 = time.Unix(1_700_000_000, 0)

func groups466() envGroups {
	return envGroups{
		Common: EnvSpec{Packages: []string{"jq", "curl"}, Setup: []Step{StepStr("git config --global pull.rebase true"), StepStr("echo deux")}},
		Project: EnvSpec{
			Packages: []string{"make", "imagemagick", "apk:foo", "bad;name", "x.deb", "jq"}, // jq déjà au commun ; apk:foo (autre gestionnaire), nom invalide et .deb masqués
			Setup:    []Step{{Obj: true, Name: "Dépendances", Run: []string{"npm ci"}}, StepStr("make build"), StepStr("make test")},
		},
	}
}

// view466 : plan d'une image apt dont le gestionnaire est déjà connu (v.pm) — avant la première sonde, un préfixe d'un autre gestionnaire courant est encore affiché (voir TestModeleGestionnaireConnuMasqueLesAutres466).
func view466(boot int) *planView {
	v := newPlanView()
	v.pm = "apt"
	v.sync(groups466(), true, boot)
	return v
}

func ofKind466(its []PhaseItem, g, k string) []PhaseItem {
	var out []PhaseItem
	for _, it := range its {
		if it.G == g && it.K == k {
			out = append(out, it)
		}
	}
	return out
}

func find466(its []PhaseItem, g, k, n string) *PhaseItem {
	for i := range its {
		if its[i].G == g && its[i].K == k && its[i].N == n {
			return &its[i]
		}
	}
	return nil
}

func states466(its []PhaseItem) string {
	var b []string
	for _, it := range its {
		b = append(b, map[string]string{"todo": "○", "running": "◌", "done": "✓", "failed": "✗"}[it.St])
	}
	return strings.Join(b, " ")
}

func TestModeleListeInitiale466(t *testing.T) {
	its := view466(8).items()
	if got := states466(ofKind466(its, "commun", "pkg")); got != "○ ○" {
		t.Errorf("paquets communs au départ : %s, attendu ○ ○", got)
	}
	pr := ofKind466(its, "projet", "pkg")
	if len(pr) != 2 || pr[0].N != "make" || pr[1].N != "imagemagick" {
		t.Errorf("paquets du projet affichables = %v : jq (déjà au commun) et les entrées refusées sont masqués", pr)
	}
	for _, it := range its {
		if it.St != "todo" {
			t.Errorf("rien ne commence avant la première phase : %+v", it)
		}
		if it.G != "commun" && it.G != "projet" {
			t.Errorf("cl.boot ≥ 6 : groupe commun|projet seulement, reçu %q", it.G)
		}
	}
	// plan COMPLET dès l'envoi : toutes les étapes de setup, « i/n libellé »
	if s := ofKind466(its, "projet", "setup"); len(s) != 3 || s[0].N != "1/3 Dépendances" || s[1].N != "2/3 make build" || s[2].N != "3/3 make test" {
		t.Errorf("setup du projet = %v, attendu 3 étapes « i/n libellé »", s)
	}
	if s := ofKind466(its, "commun", "setup"); len(s) != 2 || s[0].N != "1/2 git config --global pull.rebase true" {
		t.Errorf("setup commun = %v", s)
	}
	if len(ofKind466(its, "commun", "phase")) == 0 {
		t.Error("les phases (outils, sudo, env…) font partie du plan")
	}
}

func TestModeleEnvNonTransmisPasDePaquets466(t *testing.T) {
	v := newPlanView()
	v.sync(groups466(), false, 8) // environnement pas encore transmis : jamais lu dans le conteneur
	its := v.items()
	if len(ofKind466(its, "commun", "pkg"))+len(ofKind466(its, "projet", "pkg"))+len(ofKind466(its, "projet", "setup")) != 0 {
		t.Errorf("sans environnement transmis, ni paquets ni étapes : %v", its)
	}
}

func TestModelePaquetsCommuns466(t *testing.T) {
	v := view466(8)
	v.observe("pkgs-common", t0466)
	v.applyProbe("pkgs-common", probeResult{PM: "apt", Installed: map[string]bool{"jq": true}})
	its := v.items()
	if jq := find466(its, "commun", "pkg", "jq"); jq == nil || jq.St != "done" || jq.Note != "déjà présent" {
		t.Errorf("jq déjà installé à l'entrée de phase : %+v, attendu ✓ « déjà présent »", jq)
	}
	if curl := find466(its, "commun", "pkg", "curl"); curl == nil || curl.St != "running" {
		t.Errorf("curl : %+v, attendu ◌ (une seule transaction : tous en cours ensemble)", curl)
	}
	if got := states466(ofKind466(its, "projet", "pkg")); got != "○ ○" {
		t.Errorf("groupe non commencé : %s, attendu ○ ○", got)
	}
	v.applyProbe("pkgs-common", probeResult{PM: "apt", Installed: map[string]bool{"jq": true, "curl": true}})
	if curl := find466(v.items(), "commun", "pkg", "curl"); curl.St != "done" || curl.Note != "" {
		t.Errorf("curl installé par la transaction : %+v, attendu ✓ sans note (« déjà présent » seulement à l'entrée de phase)", curl)
	}
}

func TestModelePhaseSuivanteCocheLesAnterieurs466(t *testing.T) {
	v := view466(8)
	v.observe("pkgs-common", t0466)
	v.applyProbe("pkgs-common", probeResult{}) // sonde sans résultat : aucun état déduit
	if got := states466(ofKind466(v.items(), "commun", "pkg")); got != "◌ ◌" {
		t.Errorf("sonde sans résultat : %s, attendu ◌ ◌ jusqu'à la fin de la phase", got)
	}
	v.observe("setup-common 1/2", t0466) // ordre du script : pkgs-common → setup-common → packages → setup
	its := v.items()
	if got := states466(ofKind466(its, "commun", "pkg")); got != "✓ ✓" {
		t.Errorf("phase suivante observée : %s, attendu ✓ ✓ (le script n'avance qu'après succès)", got)
	}
	if got := states466(ofKind466(its, "commun", "setup")); got != "◌ ○" {
		t.Errorf("setup-common 1/2 : %s, attendu ◌ ○", got)
	}
	if got := states466(ofKind466(its, "projet", "pkg")); got != "○ ○" {
		t.Errorf("paquets du projet pas encore commencés : %s, attendu ○ ○", got)
	}
	v.observe("packages", t0466)
	its = v.items()
	if got := states466(ofKind466(its, "commun", "setup")); got != "✓ ✓" {
		t.Errorf("packages observé : setup commun %s, attendu ✓ ✓", got)
	}
	if got := states466(ofKind466(its, "projet", "pkg")); got != "◌ ◌" {
		t.Errorf("paquets du projet : %s, attendu ◌ ◌", got)
	}
	v.observe("setup 1/3", t0466)
	if got := states466(ofKind466(v.items(), "projet", "pkg")); got != "✓ ✓" {
		t.Errorf("setup du projet observé : paquets du projet %s, attendu ✓ ✓", got)
	}
}

func TestModeleSetupICourantN466(t *testing.T) {
	v := view466(8)
	v.observe("setup 2/3", t0466)
	its := v.items()
	if got := states466(ofKind466(its, "projet", "setup")); got != "✓ ◌ ○" {
		t.Errorf("setup 2/3 : %s, attendu ✓ ◌ ○ (avant i ✓, i ◌, après ○)", got)
	}
	if got := states466(ofKind466(its, "commun", "setup")); got != "✓ ✓" {
		t.Errorf("setup du projet observé ⇒ setup commun terminé : %s", got)
	}
	v.observe("setup 3/3", t0466)
	if got := states466(ofKind466(v.items(), "projet", "setup")); got != "✓ ✓ ◌" {
		t.Errorf("setup 3/3 : %s", got)
	}
	v.finish(true, true, t0466) // prêt
	for _, it := range v.items() {
		if it.St != "done" {
			t.Errorf("« prêt » : tout est ✓, reçu %+v", it)
		}
	}
}

func TestModeleGroupeSauteCoche466(t *testing.T) {
	// setup commun déjà fait (marqueur présent) : le script passe de pkgs-common à « setup 1/3 » ; rien ne reste ◌ / ○ derrière
	v := view466(8)
	v.observe("pkgs-common", t0466)
	v.observe("setup 1/3", t0466)
	its := v.items()
	if got := states466(ofKind466(its, "commun", "setup")); got != "✓ ✓" {
		t.Errorf("setup commun sauté : %s, attendu ✓ ✓", got)
	}
	if got := states466(ofKind466(its, "projet", "pkg")); got != "✓ ✓" {
		t.Errorf("paquets du projet sautés : %s, attendu ✓ ✓", got)
	}
}

func TestModeleRefusPaquetsAvecSonde466(t *testing.T) {
	v := view466(8)
	v.observe("packages", t0466)
	v.applyProbe("packages", probeResult{PM: "apt", Installed: map[string]bool{"make": true, "imagemagick": false}}) // dernière sonde
	v.setRefusal("paquets non installés : imagemagick — voir le journal /var/log/cl-install.log")
	v.finish(false, false, t0466)
	its := v.items()
	if im := find466(its, "projet", "pkg", "imagemagick"); im.St != "failed" || im.Note != "non installé" {
		t.Errorf("imagemagick : %+v, attendu ✗ « non installé »", im)
	}
	if mk := find466(its, "projet", "pkg", "make"); mk.St != "done" {
		t.Errorf("make installé selon la dernière sonde : %+v, attendu ✓", mk)
	}
	if got := states466(ofKind466(its, "projet", "setup")); got != "○ ○ ○" {
		t.Errorf("étapes après l'échec : %s, attendu ○ ○ ○", got)
	}
	if got := states466(ofKind466(its, "commun", "pkg")); got != "✓ ✓" {
		t.Errorf("paquets communs (phase antérieure) : %s", got)
	}
}

func TestModeleRefusNommeSeulementLesAffichables466(t *testing.T) {
	v := view466(8)
	v.observe("packages", t0466)
	v.setRefusal("paquets introuvables dans les dépôts (nom exact) : imagemagick fantome — corrige la liste")
	v.finish(false, false, t0466)
	its := v.items()
	if im := find466(its, "projet", "pkg", "imagemagick"); im.St != "failed" {
		t.Errorf("nom cité et affichable : %+v, attendu ✗", im)
	}
	if mk := find466(its, "projet", "pkg", "make"); mk.St == "failed" {
		t.Errorf("make non cité : jamais ✗ sans preuve (%+v)", mk)
	}
	if find466(its, "projet", "pkg", "fantome") != nil {
		t.Error("un nom cité hors liste affichable n'est jamais ajouté à la liste")
	}
	// un nom masqué (autre gestionnaire) cité par un refus n'apparaît pas non plus
	v = view466(8)
	v.observe("packages", t0466)
	v.setRefusal("paquets non installés : foo — voir")
	v.finish(false, false, t0466)
	if find466(v.items(), "projet", "pkg", "foo") != nil {
		t.Error("foo (apk:, masqué sous apt) ne doit pas réapparaître")
	}
}

func TestModeleRefusPendantSetup466(t *testing.T) {
	v := view466(8)
	v.observe("setup 2/3", t0466)
	v.finish(false, false, t0466)
	if got := states466(ofKind466(v.items(), "projet", "setup")); got != "✓ ✗ ○" {
		t.Errorf("refus pendant l'étape 2 : %s, attendu ✓ ✗ ○", got)
	}
}

func TestModeleGestionnaireInconnuOuNone466(t *testing.T) {
	v := view466(8)
	v.observe("pkgs-common", t0466)
	v.applyProbe("pkgs-common", probeResult{PM: "none", Installed: map[string]bool{"jq": true}}) // « none » : aucune coche déduite de la sonde
	if got := states466(ofKind466(v.items(), "commun", "pkg")); got != "◌ ◌" {
		t.Errorf("gestionnaire none : %s, attendu ◌ ◌ jusqu'à la fin de la phase", got)
	}
	v.observe("packages", t0466)
	if got := states466(ofKind466(v.items(), "commun", "pkg")); got != "✓ ✓" {
		t.Errorf("fin de phase : %s, attendu ✓ ✓ (déduction)", got)
	}
}

func TestModeleGestionnaireConnuMasqueLesAutres466(t *testing.T) {
	g := envGroups{Project: EnvSpec{Packages: []string{"apt:aa", "apk:bb", "dnf:cc", "dd"}}}
	v := newPlanView()
	v.sync(g, true, 8)
	if n := len(ofKind466(v.items(), "projet", "pkg")); n != 4 {
		t.Errorf("gestionnaire de l'image encore inconnu : toutes les entrées d'un gestionnaire courant sont gardées (4), reçu %d", n)
	}
	v.observe("packages", t0466)
	v.applyProbe("packages", probeResult{PM: "apk"})
	var names []string
	for _, it := range ofKind466(v.items(), "projet", "pkg") {
		names = append(names, it.N)
	}
	if strings.Join(names, ",") != "bb,dd" {
		t.Errorf("image apk : paquets %v, attendu bb,dd (P2 : les autres gestionnaires disparaissent, ni affichés ni comptés)", names)
	}
}

func TestModeleSondeSeulementPendantLesPhasesDePaquets466(t *testing.T) {
	v := view466(8)
	if n := v.probeNames("pkgs-common"); n != nil {
		t.Errorf("avant la phase : aucune sonde, reçu %v", n)
	}
	v.observe("pkgs-common", t0466)
	if n := v.probeNames("pkgs-common"); strings.Join(n, ",") != "jq,curl" {
		t.Errorf("pkgs-common : %v, attendu jq,curl", n)
	}
	if n := v.probeNames("packages"); n != nil {
		t.Errorf("le groupe projet n'est pas la phase en cours : %v", n)
	}
	v.observe("setup-common 1/2", t0466)
	if n := v.probeNames("pkgs-common"); n != nil {
		t.Errorf("hors phase de paquets : aucun exec, reçu %v", n)
	}
	v.observe("setup 1/3", t0466)
	if n := v.probeNames("packages"); n != nil {
		t.Errorf("hors phase de paquets : aucun exec, reçu %v", n)
	}
}

// cl.boot 5 : un seul environnement fusionné, sans groupe ; cl.boot 6 : le setup compte des LIGNES (StepsFlatLines).
func TestModeleAnciensScripts466(t *testing.T) {
	g := envGroups{
		Common:  EnvSpec{Packages: []string{"jq"}, Setup: []Step{StepStr("a")}},
		Project: EnvSpec{Packages: []string{"make"}, Setup: []Step{StepStr("b\nc")}},
	}
	v := newPlanView()
	v.sync(g, true, 5)
	its := v.items()
	for _, it := range its {
		if it.G != "" {
			t.Errorf("cl.boot 5 : pas de groupe, reçu %+v", it)
		}
	}
	if len(ofKind466(its, "", "pkg")) != 2 || len(ofKind466(its, "", "setup")) != 3 {
		t.Errorf("cl.boot 5 : 2 paquets fusionnés et 3 lignes de setup, reçu %v", its)
	}
	v.observe("setup 2/3", t0466)
	if got := states466(ofKind466(v.items(), "", "setup")); got != "✓ ◌ ○" {
		t.Errorf("cl.boot 5, setup 2/3 : %s", got)
	}
	v6 := newPlanView()
	v6.sync(g, true, 6)
	if s := ofKind466(v6.items(), "projet", "setup"); len(s) != 2 || s[0].N != "1/2 b" || s[1].N != "2/2 c" {
		t.Errorf("cl.boot 6 : étape multiligne comptée en lignes : %v", s)
	}
	v7 := newPlanView()
	v7.sync(g, true, 7)
	if s := ofKind466(v7.items(), "projet", "setup"); len(s) != 1 {
		t.Errorf("cl.boot 7 : une étape = un shell, 1 élément : %v", s)
	}
}

func TestModeleChangedItemsSeulementSiChange466(t *testing.T) {
	v := view466(8)
	if _, ch := v.changedItems(); !ch {
		t.Error("premier envoi : la liste complète part")
	}
	if _, ch := v.changedItems(); ch {
		t.Error("liste inchangée : rien n'est renvoyé")
	}
	v.observe("pkgs-common", t0466)
	if _, ch := v.changedItems(); !ch {
		t.Error("changement d'état : la liste part de nouveau, en entier")
	}
}

func TestModeleSerialisationEtFiltrage466(t *testing.T) {
	g := envGroups{Project: EnvSpec{
		Packages: []string{"make"},
		Setup:    []Step{StepStr("curl --password hunter2 https://x/y"), StepStr("echo " + strings.Repeat("z", 200)), StepStr("echo \x1b[2Jbonjour\x07")},
	}}
	v := newPlanView()
	v.sync(g, true, 8)
	its := v.items()
	b, _ := json.Marshal(its)
	s := string(b)
	for _, bad := range []string{"hunter2", "\x1b", "\\u001b", "\\u0007", "skipped"} {
		if strings.Contains(s, bad) {
			t.Errorf("items sérialisés contiennent %q (secret / contrôle / champ retiré) : %s", bad, s)
		}
	}
	for _, it := range its {
		if len([]rune(it.N)) > phaseDetailMax+8 { // « i/n » + 60 caractères
			t.Errorf("libellé trop long (%d) : %q", len([]rune(it.N)), it.N)
		}
	}
	var back []map[string]any
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	for _, o := range back {
		for k := range o {
			if k != "g" && k != "k" && k != "n" && k != "st" && k != "note" {
				t.Errorf("clé hors contrat %q (g,k,n,st,note)", k)
			}
		}
		if n, has := o["note"]; has && n == "" {
			t.Error("note vide : doit être omise (omitempty)")
		}
		if st := o["st"]; st != "todo" && st != "running" && st != "done" && st != "failed" {
			t.Errorf("st = %v hors todo|running|done|failed", st)
		}
		for _, k := range []string{"g", "k", "n", "st"} {
			if _, has := o[k]; !has {
				t.Errorf("clé %q obligatoire absente : %v", k, o)
			}
		}
	}
}

// Ordre = ordre d'exécution ; au plus 64 paquets par groupe.
func TestModeleOrdreEtPlafond466(t *testing.T) {
	var many []string
	for i := 0; i < 70; i++ {
		many = append(many, fmt.Sprintf("pkg%02d", i))
	}
	v := newPlanView()
	v.sync(envGroups{Common: EnvSpec{Packages: many[:5]}, Project: EnvSpec{Packages: many}}, true, 8)
	its := v.items()
	if n := len(ofKind466(its, "projet", "pkg")); n != 64 {
		t.Errorf("64 paquets au plus par groupe : %d", n)
	}
	rank := map[string]int{"commun": 0, "projet": 1}
	prev := -1
	for _, it := range its {
		if r := rank[it.G]; r < prev {
			t.Errorf("groupe projet avant commun dans l'ordre d'exécution : %+v", it)
		} else {
			prev = r
		}
	}
}
