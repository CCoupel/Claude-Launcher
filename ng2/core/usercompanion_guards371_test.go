package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// LOT-2.1 (#371) — gardes des opérations du compagnon : chemin construit par le launcher, dossier présent et propre à l'uid du projet,
// aucun lien, /space/.claude refusé MÊME en repli, aucune écriture hors PROJETS/<cat>/<proj>/, jamais de création d'un dossier absent.
// Les exec du faux docker exécutent le vrai script (/space réécrit) : on teste le script livré, pas sa description.

func TestGuardCompanionPathTable(t *testing.T) {
	ok := []string{"/space/PROJETS/perso/p", "/space/PROJETS/a/b-c.d"}
	for _, p := range ok {
		if err := guardCompanionPath(p); err != nil {
			t.Errorf("guardCompanionPath(%q) = %v, accepté attendu", p, err)
		}
	}
	bad := []string{
		"/space/.claude", "/space/.claude/projects/x", "/space/PROJETS/../.claude", "/space/PROJETS/../.claude/x/y", // jamais .claude, même en repli
		"/space/PROJETS", "/space/PROJETS/a", "/space/PROJETS/a/b/c", // profondeur ≠ 2
		"/space", "/etc/passwd", "/", "", "relatif/a/b", "/space/PROJETSX/a/b", "/space//PROJETS/a/b",
		"/space/PROJETS/a/../b", "/space/PROJETS/a/./b", "/space/PROJETS/.claude/x", "/space/PROJETS/a/.claude", "/tmp/space/PROJETS/a/b",
	}
	for _, p := range bad {
		if err := guardCompanionPath(p); err == nil {
			t.Errorf("guardCompanionPath(%q) accepté : refus attendu (garde de chemin, avant toute commande, même en repli)", p)
		}
	}
}

func TestCompanionPathConstruit(t *testing.T) {
	if p, err := companionPath("perso", "mon-projet"); err != nil || p != "/space/PROJETS/perso/mon-projet" {
		t.Errorf("companionPath = %q, %v", p, err)
	}
	for _, c := range [][2]string{{"", "p"}, {"c", ""}, {"..", "p"}, {"c", ".."}, {"a/b", "p"}, {"c", "p/q"}, {".claude", "x"}, {"c", ".claude"}, {"c", "p\n"}, {"c", "p;rm"}} {
		if p, err := companionPath(c[0], c[1]); err == nil {
			t.Errorf("companionPath(%q,%q) = %q : refus attendu", c[0], c[1], p)
		}
	}
}

// ccProjDir : dossier d'un projet dans l'espace simulé de la machine locale, créé ou non.
func ccProjDir(t *testing.T, d, cat, proj string, create bool) string {
	t.Helper()
	p := filepath.Join(d, "space", "PROJETS", cat, proj)
	if create {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func ccUser(t *testing.T) int {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("uid 0 : un uid de projet n'est jamais root")
	}
	return os.Getuid()
}

func ccRunning(t *testing.T, e Engine, d string) {
	t.Helper()
	ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
}

func TestCompanionExecSousUidDuProjetJamaisRoot(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	pd := ccProjDir(t, d, "perso", "p", true)
	out, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "p", strings.NewReader("x"), `cd "$1" && pwd && cat >/dev/null`)
	if err != nil {
		t.Fatalf("exec : %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != pd {
		t.Errorf("le script s'exécute dans le dossier du projet : %q, attendu %q", got, pd)
	}
	b, _ := os.ReadFile(filepath.Join(d, "exec.log"))
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if !strings.Contains(l, "-u="+strconv.Itoa(uid)+":"+strconv.Itoa(uid)) {
			t.Errorf("tout exec passe à l'uid du projet (-u %d:%d) ; vu %q", uid, uid, l)
		}
	}
}

func TestCompanionExecDossierAbsentRefuseSansCreation(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	pd := ccProjDir(t, d, "perso", "absent", false)
	_, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "absent", nil, `cd "$1" && touch marque`)
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatalf("dossier absent : refus nommé « absent » attendu, vu %v", err)
	}
	if _, serr := os.Stat(pd); serr == nil {
		t.Error("le compagnon n'a pas à créer le dossier d'un projet absent")
	}
	if _, serr := os.Stat(filepath.Join(filepath.Dir(pd), "absent", "marque")); serr == nil {
		t.Error("rien n'est écrit")
	}
}

func TestCompanionExecProprietaireAutreUid(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	pd := ccProjDir(t, d, "perso", "p", true)
	_, err := e.CompanionExec(ccCtx(t), uid+1, uid+1, "perso", "p", nil, `cd "$1" && touch marque`)
	if err == nil || !strings.Contains(err.Error(), "appartient pas") {
		t.Fatalf("dossier d'un autre uid : refus nommé « n'appartient pas à l'utilisateur du projet » attendu, vu %v", err)
	}
	if _, serr := os.Stat(filepath.Join(pd, "marque")); serr == nil {
		t.Error("aucune écriture dans le dossier d'un autre uid")
	}
}

func TestCompanionExecLienRefuse(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	autre := filepath.Join(d, "autre")
	_ = os.MkdirAll(autre, 0o755)
	// 1. le dossier du projet est un lien
	_ = os.MkdirAll(filepath.Dir(ccProjDir(t, d, "perso", "lien", false)), 0o755)
	if err := os.Symlink(autre, ccProjDir(t, d, "perso", "lien", false)); err != nil {
		t.Fatal(err)
	}
	// 2. la catégorie est un lien
	_ = os.MkdirAll(filepath.Join(autre, "q"), 0o755)
	if err := os.Symlink(autre, filepath.Join(d, "space", "PROJETS", "catlien")); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"perso", "lien"}, {"catlien", "q"}} {
		_, err := e.CompanionExec(ccCtx(t), uid, uid, c[0], c[1], nil, `cd "$1" && touch marque`)
		if err == nil || !strings.Contains(err.Error(), "lien") {
			t.Errorf("%s/%s : refus nommé « lien » attendu, vu %v", c[0], c[1], err)
		}
		if _, serr := os.Stat(filepath.Join(autre, "marque")); serr == nil {
			t.Errorf("%s/%s : écriture suivie à travers un lien", c[0], c[1])
		}
	}
}

// Chemin piégé : un lien du projet vers /space/.claude est refusé même en REPLI (volume entier monté sur /space, .claude visible).
func TestCompanionExecClaudeRefuseMemeEnRepli(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccTouch(t, d, "nosubpath")
	ccVersion(t, d, "25.0.0") // moteur ancien (docker < 26) qui refuse le sous-chemin
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatalf("repli : la création ne doit pas échouer : %v", err)
	}
	if st := e.CompanionStatus(); !st.ClaudeVisible {
		t.Errorf("repli : ClaudeVisible attendu, état %+v", st)
	}
	claude := filepath.Join(d, "space", ".claude")
	_ = os.MkdirAll(claude, 0o755)
	_ = os.WriteFile(filepath.Join(claude, "secret"), []byte("JETON-SECRET"), 0o600)
	_ = os.MkdirAll(filepath.Join(d, "space", "PROJETS", "perso"), 0o755)
	if err := os.Symlink(claude, ccProjDir(t, d, "perso", "piege", false)); err != nil {
		t.Fatal(err)
	}
	out, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "piege", nil, `cd "$1" && cat secret`)
	if err == nil {
		t.Fatal("un dossier de projet qui pointe vers /space/.claude doit être refusé même en repli")
	}
	if strings.Contains(string(out), "JETON-SECRET") || strings.Contains(err.Error(), "JETON-SECRET") {
		t.Error(".claude lu à travers le compagnon")
	}
}

func TestCompanionExecSegmentsInvalidesAvantToutDocker(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	for _, c := range [][2]string{{"..", "x"}, {"perso", ".."}, {"a/b", "x"}, {"perso", "x/.."}, {".claude", "x"}, {"", "x"}} {
		if _, err := e.CompanionExec(ccCtx(t), uid, uid, c[0], c[1], nil, `true`); err == nil {
			t.Errorf("segments %q/%q acceptés", c[0], c[1])
		}
	}
	if n := len(ccVerb(t, d, "exec")); n != 0 {
		t.Errorf("la garde de chemin précède toute commande : %d exec vus", n)
	}
}
