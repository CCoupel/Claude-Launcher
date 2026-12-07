package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-1 (#315) — balayage des `.cl-env.*` orphelins du hub : seulement ceux de plus de minAge (2 min), fichiers ordinaires de l'uid courant en
// 0600, jamais un lien ; un fichier récent (autre processus du launcher qui s'en sert) n'est jamais touché. Appelé au démarrage de l'interface web ET
// de la coque tmux du hub, et à l'arrêt propre. Contrat : user-backends.md §8 « Balayage du hub » ; CHANGELOG [20261202].
// Signature attendue : core.SweepEnvFiles(minAge time.Duration) (removed int). Le test pose ses fichiers sous $XDG_RUNTIME_DIR (dossier temporaire).

const sweepMin315 = 2 * time.Minute

func sweepFile(t *testing.T, dir, name string, perm os.FileMode, age time.Duration) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("export X=1\n"), perm); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(p, perm)
	old := time.Now().Add(-age)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	return p
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// Fichier ancien supprimé ; fichier récent (< 2 min) intact.
func TestSweepEnvFilesRemovesOldKeepsRecent315(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	old := sweepFile(t, dir, ".cl-env.old315", 0o600, 10*time.Minute)
	limit := sweepFile(t, dir, ".cl-env.limite315", 0o600, 3*time.Minute)
	recent := sweepFile(t, dir, ".cl-env.recent315", 0o600, 5*time.Second)
	fresh := sweepFile(t, dir, ".cl-env.now315", 0o600, 0)
	n := SweepEnvFiles(sweepMin315)
	if exists(old) || exists(limit) {
		t.Error("fichier de plus de 2 min non supprimé")
	}
	if !exists(recent) || !exists(fresh) {
		t.Error("fichier récent supprimé (il peut servir à un autre processus du launcher)")
	}
	if n < 2 {
		t.Errorf("compteur = %d (au moins 2 attendus)", n)
	}
}

// Jamais un lien, un fichier aux droits larges, un autre nom — même anciens.
func TestSweepEnvFilesOnlyOurOrdinary0600Files315(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	target := sweepFile(t, dir, "cible315", 0o600, 10*time.Minute)
	link := filepath.Join(dir, ".cl-env.lien315")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	wide := sweepFile(t, dir, ".cl-env.large315", 0o644, 10*time.Minute)
	other := sweepFile(t, dir, "autre-fichier315", 0o600, 10*time.Minute)
	subdir := filepath.Join(dir, ".cl-env.dossier315")
	_ = os.Mkdir(subdir, 0o700)
	SweepEnvFiles(sweepMin315)
	for name, p := range map[string]string{"cible du lien": target, "droits larges": wide, "autre nom": other, "dossier": subdir} {
		if !exists(p) {
			t.Errorf("%s supprimé à tort", name)
		}
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("lien supprimé ou remplacé")
	}
}

// Seuil 0 : l'appelant qui le veut (arrêt propre du processus lui-même) supprime tout fichier à nous, même récent ; seuil négatif traité comme 0.
func TestSweepEnvFilesZeroAgeRemovesAll315(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	p := sweepFile(t, dir, ".cl-env.zero315", 0o600, 0)
	if n := SweepEnvFiles(0); n < 1 || exists(p) {
		t.Errorf("seuil 0 : fichier récent conservé (n=%d)", n)
	}
}

// Points d'entrée : l'interface web (RunWeb) ET la coque tmux du hub appellent le balayage (démarrage) ; l'interface web aussi à l'arrêt propre.
func TestSweepEnvFilesCalledByBothEntryPoints315(t *testing.T) {
	count := func(dir string) (files, calls int) {
		ents, _ := os.ReadDir(dir)
		for _, de := range ents {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".go") || strings.HasSuffix(de.Name(), "_test.go") {
				continue
			}
			b, _ := os.ReadFile(filepath.Join(dir, de.Name()))
			if n := strings.Count(string(b), "SweepEnvFiles("); n > 0 {
				files++
				calls += n
			}
		}
		return
	}
	if f, _ := count(filepath.Join("..", "ui", "tmux")); f == 0 {
		t.Error("la coque tmux du hub n'appelle pas SweepEnvFiles au démarrage (ng2/ui/tmux)")
	}
	if _, c := count(filepath.Join("..", "ui", "desktop")); c < 2 {
		t.Errorf("ng2/ui/desktop : %d appel(s) de SweepEnvFiles (démarrage de RunWeb et arrêt propre : 2 attendus)", c)
	}
	// aucun appel sans seuil d'âge : l'ancien appel `SweepEnvFiles()` ne doit plus exister
	for _, d := range []string{filepath.Join("..", "ui", "desktop"), filepath.Join("..", "ui", "tmux")} {
		ents, _ := os.ReadDir(d)
		for _, de := range ents {
			if strings.HasSuffix(de.Name(), ".go") && !strings.HasSuffix(de.Name(), "_test.go") {
				b, _ := os.ReadFile(filepath.Join(d, de.Name()))
				if strings.Contains(string(b), "SweepEnvFiles()") {
					t.Errorf("%s/%s : balayage sans seuil d'âge", d, de.Name())
				}
			}
		}
	}
}
