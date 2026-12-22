package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #438 (v8.2.4, LOT-3) — changement d'uid : migration du propriétaire par le script de démarrage (contracts/user-resources.md §7, règles RS1, RS5).
// Écrits depuis le contrat avant le code (rouges tant que le script ne lit pas CL_PREV_OWNER). Le script COMPLET (UserBootstrapScript) est joué dans le harnais
// bsRun (userbootscript313_test.go) avec un faux chown qui trace ses arguments. Hypothèses signalées dans le handoff : variable CL_PREV_OWNER=<uid>:<gid>,
// CL_CHOWN_TIMEOUT en secondes, marqueur de projet « .claude-launcher/owner » dans le dossier du projet (/space), marqueur commun « .claude/.cl-owner ».

const (
	prevOwner438 = "CL_PREV_OWNER=2000:2000"
	newU438      = 1000
)

// fakeChown438 : trace « chown <args> » ; rc = code de sortie des seuls « chown -R » (0 : succès, 124 : dépassement du délai, 1 : refus du stockage).
func fakeChown438(b bs313, rc int, msg string) {
	body := "#!/bin/sh\necho \"chown $*\" >> \"" + b.chownLog + "\"\ncase \"$*\" in *-R*) "
	if msg != "" {
		body += "echo '" + msg + "' >&2; "
	}
	body += "exit " + itoa438(rc) + " ;; esac\nexit 0\n"
	_ = os.WriteFile(filepath.Join(b.root, "bin", "chown"), []byte(body), 0o755)
}

func itoa438(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// run438 : marqueur commun = ancien uid 2000:2000, traitement = 1000:1000, un projet non encore migré dans /space.
func run438(t *testing.T, env []string, rc int, msg string, extra func(b bs313)) bs313Res {
	t.Helper()
	return bsRun(t, bsOpts{U: newU438, G: newU438, Env: env, Setup: func(b bs313) {
		fakeChown438(b, rc, msg)
		putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), "2000:2000")
		putFile(t, filepath.Join(b.space, "f.txt"), "x")
		if extra != nil {
			extra(b)
		}
	}})
}

func rOnly438(log string) []string {
	var out []string
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, "-R") {
			out = append(out, l)
		}
	}
	return out
}

// RS5 (critical) : avec CL_PREV_OWNER produit par le launcher, tout « chown -R » porte --from=<ancien uid:gid> ; .claude puis le dossier du projet ; marqueurs posés au nouvel uid.
func TestRS5ChownFromSeulement438(t *testing.T) {
	r := run438(t, []string{prevOwner438}, 0, "", nil)
	if r.err != nil {
		t.Fatalf("migration refusée alors que CL_PREV_OWNER est valide : %v\n%s", r.err, r.out)
	}
	rs := rOnly438(r.chownLog)
	if len(rs) < 2 {
		t.Fatalf("deux chown -R attendus (.claude puis dossier du projet), obtenu :\n%s", r.chownLog)
	}
	for _, l := range rs {
		if !strings.Contains(l, "--from=2000:2000") {
			t.Errorf("chown -R sans --from=2000:2000 (toucherait les fichiers d'un autre propriétaire) : %s", l)
		}
		if !strings.Contains(l, "-h") {
			t.Errorf("chown -R sans -h (suivrait les liens symboliques) : %s", l)
		}
		if !strings.Contains(l, "1000:1000") {
			t.Errorf("chown -R vers un autre uid que le nouveau : %s", l)
		}
	}
	if !strings.Contains(rs[0], ".claude") {
		t.Errorf("premier chown -R attendu sur .claude : %s", rs[0])
	}
	if got, _ := os.ReadFile(filepath.Join(r.root, "space", ".claude", ".cl-owner")); strings.TrimSpace(string(got)) != "1000:1000" {
		t.Errorf("marqueur commun = %q, attendu 1000:1000", got)
	}
	if got, _ := os.ReadFile(filepath.Join(r.root, "space", ".claude-launcher", "owner")); !strings.Contains(string(got), "1000") {
		t.Errorf("marqueur de projet .claude-launcher/owner absent ou sans le nouvel uid : %q", got)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e != nil {
		t.Errorf("ready absent après la migration : %v\n%s", e, r.out)
	}
}

// RS5 (critical) : sans CL_PREV_OWNER, ou avec une valeur invalide / égale au nouvel uid, jamais de chown -R : refus #313 intact (marqueur d'un autre uid).
func TestRS5SansSignalValideJamaisDeChownR438(t *testing.T) {
	for name, env := range map[string][]string{
		"absente":          nil,
		"vide":             {"CL_PREV_OWNER="},
		"uid 0":            {"CL_PREV_OWNER=0:0"},
		"texte":            {"CL_PREV_OWNER=abc:def"},
		"injection":        {"CL_PREV_OWNER=2000:2000;touch /tmp/pwn438"},
		"option chown":     {"CL_PREV_OWNER=--reference=/etc:1"},
		"égale au nouvel":  {"CL_PREV_OWNER=1000:1000"},
		"un seul champ":    {"CL_PREV_OWNER=2000"},
		"trois champs":     {"CL_PREV_OWNER=2000:2000:2000"},
		"marqueur différe": {"CL_PREV_OWNER=3000:3000"}, // l'ancien uid annoncé n'est pas celui du marqueur : rien n'est migré
	} {
		t.Run(name, func(t *testing.T) {
			r := run438(t, env, 0, "", nil)
			if rs := rOnly438(r.chownLog); len(rs) != 0 {
				t.Errorf("chown -R lancé sans signal valide du launcher :\n%s", strings.Join(rs, "\n"))
			}
			if !r.exit1() || !strings.Contains(r.out, "run_as: {uid: 2000, gid: 2000}") {
				t.Errorf("refus #313 nommé attendu (exit 1, remède run_as) : err=%v\n%s", r.err, r.out)
			}
			if got, _ := os.ReadFile(filepath.Join(r.root, "space", ".claude", ".cl-owner")); strings.TrimSpace(string(got)) != "2000:2000" {
				t.Errorf("marqueur modifié malgré le refus : %q", got)
			}
		})
	}
}

// Dépassement du budget : arrêt, marqueur commun NON posé au nouvel uid (reprise au démarrage suivant), refus nommé avec « 15 min » et « rouvre le projet ».
func TestChownBudgetDepasseRefusNommeReprise438(t *testing.T) {
	r := run438(t, []string{prevOwner438, "CL_CHOWN_TIMEOUT=1"}, 124, "", nil)
	if !r.exit1() {
		t.Fatalf("refus attendu (exit 1) : err=%v\n%s", r.err, r.out)
	}
	for _, want := range []string{"changement de propriétaire interrompu", "rouvre le projet"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("refus sans %q :\n%s", want, r.out)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(r.root, "space", ".claude", ".cl-owner")); strings.TrimSpace(string(got)) == "1000:1000" {
		t.Errorf("marqueur posé au nouvel uid malgré l'interruption (la reprise ne se ferait plus) : %q", got)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e == nil {
		t.Error("ready posé alors que la migration est interrompue")
	}
	// reprise : le démarrage suivant (chown de nouveau disponible) termine, --from est idempotent
	r2 := bsRun(t, bsOpts{U: newU438, G: newU438, Env: []string{prevOwner438}, Setup: func(b bs313) {
		fakeChown438(b, 0, "")
		putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), "2000:2000")
	}})
	if r2.err != nil {
		t.Errorf("reprise refusée : %v\n%s", r2.err, r2.out)
	}
}

// Stockage qui refuse le chown à root (NFS root_squash) : refus nommé, marqueur inchangé.
func TestChownRefuseParLeStockage438(t *testing.T) {
	r := run438(t, []string{prevOwner438}, 1, "chown: Operation not permitted", nil)
	if !r.exit1() {
		t.Fatalf("refus attendu (exit 1) : err=%v\n%s", r.err, r.out)
	}
	if !strings.Contains(r.out, "le stockage refuse le changement de propriétaire") {
		t.Errorf("refus nommé du stockage absent :\n%s", r.out)
	}
	if got, _ := os.ReadFile(filepath.Join(r.root, "space", ".claude", ".cl-owner")); strings.TrimSpace(string(got)) != "2000:2000" {
		t.Errorf("marqueur modifié malgré le refus du stockage : %q", got)
	}
}

// Projet déjà migré (marqueur de projet = nouvel uid) : seul .claude est traité, le dossier du projet n'est pas reparcouru.
func TestProjetDejaMigreNonReparcouru438(t *testing.T) {
	r := run438(t, []string{prevOwner438}, 0, "", func(b bs313) {
		putFile(t, filepath.Join(b.space, ".claude-launcher", "owner"), "1000:1000")
	})
	if r.err != nil {
		t.Fatalf("refus inattendu : %v\n%s", r.err, r.out)
	}
	if n := len(rOnly438(r.chownLog)); n != 1 {
		t.Errorf("un seul chown -R attendu (.claude) quand le projet est déjà migré, obtenu %d :\n%s", n, r.chownLog)
	}
}

// Sans signal et marqueur à nous (état normal) : aucun chown -R, aucune différence avec la v8.2.3 (RS1).
func TestSansChangementAucunChownR438(t *testing.T) {
	r := bsRun(t, bsOpts{U: newU438, G: newU438, Setup: func(b bs313) {
		fakeChown438(b, 0, "")
		putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), "1000:1000")
		putFile(t, filepath.Join(b.space, "f.txt"), "x")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	if rs := rOnly438(r.chownLog); len(rs) != 0 {
		t.Errorf("chown -R sans changement d'uid :\n%s", strings.Join(rs, "\n"))
	}
}

// cl.boot passe de 7 à 8 (rafraîchissement du script de tous les projets, contrat §8).
func TestBootVersion8_438(t *testing.T) {
	if userBootVersion != "8" {
		t.Errorf("userBootVersion = %q, attendu \"8\" (#438, user-resources.md §7)", userBootVersion)
	}
}
