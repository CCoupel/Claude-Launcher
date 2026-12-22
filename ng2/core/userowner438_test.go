package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #438 (P3) — le changement d'uid par le script de démarrage, exécuté pour de vrai (sh) sur un dossier temporaire avec un faux « chown » qui journalise ;
// /space est remplacé par le dossier de test.

type ownerRun struct {
	dir, log string
	out      string
	code     int
}

func runOwnerScript(t *testing.T, prev, marker, projMarker, chownRC string) ownerRun {
	t.Helper()
	return runOwnerScriptPre(t, prev, marker, projMarker, chownRC, nil)
}

// runOwnerScriptPre : comme runOwnerScript, pre(dir) prépare le dossier (liens, droits) avant l'exécution.
func runOwnerScriptPre(t *testing.T, prev, marker, projMarker, chownRC string, pre func(dir string)) ownerRun {
	t.Helper()
	unixOnly(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	_ = os.MkdirAll(bin, 0o755)
	logf := filepath.Join(dir, "chown.log")
	fake := `#!/bin/sh
if [ "$1" = "--help" ]; then echo "  --from=CURRENT_OWNER:CURRENT_GROUP"; exit 0; fi
echo "$*" >> "` + logf + `"
case "$*" in *" -R "*|"-R "*) exit ${FAKE_CHOWN_RC:-0} ;; esac
exit 0
`
	_ = os.WriteFile(filepath.Join(bin, "chown"), []byte(fake), 0o755)
	proj := filepath.Join(dir, "PROJETS", "cat", "p")
	_ = os.MkdirAll(filepath.Join(dir, ".claude"), 0o755)
	_ = os.MkdirAll(filepath.Join(proj, ".claude-launcher"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "mark"), 0o755)
	if marker != "" {
		_ = os.WriteFile(filepath.Join(dir, ".claude", ".cl-owner"), []byte(marker), 0o644)
	}
	if projMarker != "" {
		_ = os.WriteFile(filepath.Join(proj, ".claude-launcher", "owner"), []byte(projMarker), 0o644)
	}
	if pre != nil {
		pre(dir)
	}
	body := `D=` + dir + `; M=$D/.claude/.cl-owner; K=$D/mark; U=2000; G=2000
cur=$(cat "$M" 2>/dev/null); own=""
` + StorageForeignCheck + `
rm -f "$K/phase"
` + StorageOwnerMigrate + `
echo "cur=$cur"; echo FIN
`
	script := strings.ReplaceAll(body, "/space", dir)
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = proj
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "CL_PREV_OWNER="+prev, "FAKE_CHOWN_RC="+chownRC)
	out, err := cmd.CombinedOutput()
	r := ownerRun{dir: dir, log: logf, out: string(out)}
	if ee, ok := err.(*exec.ExitError); ok {
		r.code = ee.ExitCode()
	}
	return r
}

func (r ownerRun) chowns() string { b, _ := os.ReadFile(r.log); return string(b) }
func (r ownerRun) file(rel string) string {
	b, _ := os.ReadFile(filepath.Join(r.dir, rel))
	return string(b)
}

func TestOwner438MigrationNominale(t *testing.T) {
	r := runOwnerScript(t, "1000:1000", "1000:1000", "", "0")
	if r.code != 0 || !strings.Contains(r.out, "FIN") {
		t.Fatalf("code %d : %s", r.code, r.out)
	}
	c := r.chowns()
	if !strings.Contains(c, "-R -h --from=1000:1000 2000:2000 "+r.dir+"/.claude") || !strings.Contains(c, "-R -h --from=1000:1000 2000:2000 "+r.dir+"/PROJETS/cat/p") {
		t.Errorf(".claude puis le dossier du projet, --from seulement :\n%s", c)
	}
	if strings.Index(c, "/.claude") > strings.Index(c, "PROJETS/cat/p") {
		t.Errorf("ordre : .claude d'abord :\n%s", c)
	}
	if r.file(".claude/.cl-owner") != "2000:2000" || r.file("PROJETS/cat/p/.claude-launcher/owner") != "2000:2000" {
		t.Errorf("marqueurs : %q %q", r.file(".claude/.cl-owner"), r.file("PROJETS/cat/p/.claude-launcher/owner"))
	}
	if r.file("mark/phase") != "owner" {
		t.Errorf("phase : %q", r.file("mark/phase"))
	}
}

func TestOwner438ProjetSeulQuandClaudeDejaMigre(t *testing.T) {
	r := runOwnerScript(t, "1000:1000", "2000:2000", "", "0")
	c := r.chowns()
	if strings.Contains(c, r.dir+"/.claude") && strings.Contains(c, "-R -h --from=1000:1000 2000:2000 "+r.dir+"/.claude\n") {
		t.Errorf(".claude déjà migré : pas de second chown récursif :\n%s", c)
	}
	if !strings.Contains(c, "PROJETS/cat/p") || r.file("PROJETS/cat/p/.claude-launcher/owner") != "2000:2000" {
		t.Errorf("le projet doit être migré :\n%s", c)
	}
	// déjà migré : plus rien
	r2 := runOwnerScript(t, "1000:1000", "2000:2000", "2000:2000", "0")
	if strings.Contains(r2.chowns(), "-R") {
		t.Errorf("projet déjà migré : aucun chown récursif :\n%s", r2.chowns())
	}
}

func TestOwner438SansSignalRefusIntact(t *testing.T) {
	for _, prev := range []string{"", "0:0", "abc", "1000:1000:1", "2000:2000", "1:1; rm -rf /"} {
		r := runOwnerScript(t, prev, "1000:1000", "", "0")
		if r.code != 1 || !strings.Contains(r.out, "Le stockage est géré pour l'utilisateur 1000:1000") {
			t.Errorf("CL_PREV_OWNER=%q : refus #313 attendu, code %d :\n%s", prev, r.code, r.out)
		}
		if strings.Contains(r.chowns(), "-R") {
			t.Errorf("CL_PREV_OWNER=%q : aucun chown récursif attendu :\n%s", prev, r.chowns())
		}
	}
	// signal qui ne correspond pas au marqueur : refus aussi
	r := runOwnerScript(t, "3000:3000", "1000:1000", "", "0")
	if r.code != 1 || strings.Contains(r.chowns(), "-R") {
		t.Errorf("signal ≠ marqueur : refus attendu :\n%s", r.out)
	}
}

func TestOwner438StockageRefuseEtBudget(t *testing.T) {
	r := runOwnerScript(t, "1000:1000", "1000:1000", "", "1")
	if r.code != 1 || !strings.Contains(r.out, "le stockage refuse le changement de propriétaire") || r.file(".claude/.cl-owner") != "1000:1000" {
		t.Errorf("refus nommé et marqueur inchangé attendus (code %d, marqueur %q) :\n%s", r.code, r.file(".claude/.cl-owner"), r.out)
	}
	r = runOwnerScript(t, "1000:1000", "1000:1000", "", "124")
	if r.code != 1 || !strings.Contains(r.out, "interrompu après 15 min") || r.file(".claude/.cl-owner") != "1000:1000" {
		t.Errorf("budget dépassé : refus nommé, marqueur non posé (code %d) :\n%s", r.code, r.out)
	}
}

// M2 (revue LOT-3) : un projet k8s démarré entre-temps (réplicas ≠ 0 à la précondition) n'est pas modifié ; « appliqué » est faux : ni invalidation du cache, ni audit.
func TestOwner438K8sDemarreEntreTemps(t *testing.T) {
	unixOnly(t)
	e := Engine{csK8s(t, nil)}
	obj := e.ObjectName("toto", "test")
	dir := t.TempDir()
	script := "#!/bin/sh\necho \"ARGV: $*\" >> \"" + dir + "/calls.log\"\ncase \"$*\" in\n *\"jsonpath={.spec.replicas}|{.metadata.resourceVersion}\"*) printf '1|7' ;;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	applied, err := e.patchUserOwner(obj, "2000:2000", 1000, 1000)
	if err != nil || applied {
		t.Errorf("projet démarré : ni patch ni erreur attendus (appliqué=%v, err=%v)", applied, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "calls.log")); strings.Contains(string(b), " patch ") {
		t.Errorf("patch envoyé sur un projet démarré :\n%s", b)
	}
}

// M1 (revue LOT-3) : zéros en tête refusés dans CL_PREV_OWNER (0:5, 00:5, 5:0, 5:00) — aucun chown -R.
func TestOwner438ZerosEnTeteRefuses(t *testing.T) {
	for _, prev := range []string{"00:5", "0:5", "5:0", "5:00", "05:5", "5:05"} {
		r := runOwnerScript(t, prev, prev, "", "0")
		if strings.Contains(r.chowns(), "-R") {
			t.Errorf("CL_PREV_OWNER=%q : aucun chown -R attendu :\n%s", prev, r.chowns())
		}
	}
}

// F1 (sécurité LOT-3) : marqueur commun non inscriptible après la migration de .claude → refus nommé ; jamais de chown -R du projet sans --from.
func TestOwner438F1MarqueurNonInscriptible(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root : les droits du dossier ne bloquent pas l'écriture")
	}
	r := runOwnerScriptPre(t, "3000:3000", "3000:3000", "", "0", func(dir string) { _ = os.Chmod(filepath.Join(dir, ".claude"), 0o555) })
	defer os.Chmod(filepath.Join(r.dir, ".claude"), 0o755)
	if r.code != 1 || !strings.Contains(r.out, "Le stockage : le marqueur de propriétaire n'a pas pu être écrit") {
		t.Fatalf("refus nommé attendu (code %d) :\n%s", r.code, r.out)
	}
	for _, l := range strings.Split(r.chowns(), "\n") {
		if strings.Contains(l, "-R") && !strings.Contains(l, "--from=") {
			t.Errorf("chown -R sans --from : %s", l)
		}
	}
	if strings.Contains(r.out, "FIN") {
		t.Error("le script a continué après l'échec du marqueur")
	}
}

// F2 (sécurité LOT-3) : un lien symbolique posé à la place d'un fichier écrit en root (marqueur de projet, chown.err, phase) n'est jamais suivi : la cible reste intacte.
func TestOwner438F2LiensNonSuivis(t *testing.T) {
	var victim string
	r := runOwnerScriptPre(t, "3000:3000", "3000:3000", "", "0", func(dir string) {
		victim = filepath.Join(dir, "victime")
		_ = os.WriteFile(victim, []byte("intact"), 0o644)
		proj := filepath.Join(dir, "PROJETS", "cat", "p", ".claude-launcher", "owner")
		_ = os.Symlink(victim, proj)
		_ = os.Symlink(victim, filepath.Join(dir, "mark", "chown.err"))
		_ = os.Symlink(victim, filepath.Join(dir, "mark", "phase"))
	})
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf("cible d'un lien modifiée : %q\n%s", b, r.out)
	}
}
