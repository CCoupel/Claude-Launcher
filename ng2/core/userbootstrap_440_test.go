package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #440 : tests de spécification du fragment StorageOwnerMigrate, joué sur un vrai sh.
// chown et hash sont des fonctions factices (aucun changement de propriétaire réel, pas de « timeout » externe) ;
// « /space » est remplacé par un dossier de test.

type mig440 struct {
	space, d, k, m string
}

func newMig440(t *testing.T) mig440 {
	t.Helper()
	unixOnly(t)
	space := t.TempDir()
	x := mig440{space: space, d: space, k: filepath.Join(space, "k")}
	x.m = filepath.Join(x.d, ".claude", ".cl-owner")
	for _, p := range []string{x.k, filepath.Join(x.d, ".claude")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return x
}

// run joue le fragment ; pre est du shell inséré avant (surcharges de fonctions), vars les variables d'entrée.
func (x mig440) run(t *testing.T, pre, vars string) (string, int) {
	t.Helper()
	snip := strings.ReplaceAll(StorageOwnerMigrate, "/space", x.space)
	sc := "chown() { return 0; }; hash() { return 1; }\n" + pre + "\n" +
		"D=" + x.d + "; K=" + x.k + "; M=" + x.m + "; U=2000; G=2000\n" + vars + "\ncd " + x.space + "\n" + snip + "\n"
	cmd := exec.Command("sh", "-c", sc)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("sh : %v", err)
		}
		code = ee.ExitCode()
	}
	return string(out), code
}

func readOr(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return "<absent: " + err.Error() + ">"
	}
	return string(b)
}

// Migration réussie : le marqueur porte le nouvel uid:gid et aucun temporaire ne traîne.
func TestOwnerMarkerMigrationWritesNewOwner440(t *testing.T) {
	x := newMig440(t)
	if err := os.WriteFile(x.m, []byte("1000:1000"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := x.run(t, "", `pv=1000:1000; cur=1000:1000; migrate=1`)
	if code != 0 {
		t.Fatalf("migration refusée (code %d) : %s", code, out)
	}
	if got := readOr(t, x.m); got != "2000:2000" {
		t.Errorf("marqueur = %q, attendu 2000:2000", got)
	}
	if _, err := os.Stat(x.m + ".tmp"); err == nil {
		t.Errorf("le temporaire %s.tmp subsiste après le mv", x.m)
	}
}

// Échec simulé du mv : le marqueur existant n'est ni perdu ni tronqué, le démarrage est refusé avec le message nommé.
func TestOwnerMarkerKeptWhenMoveFails440(t *testing.T) {
	x := newMig440(t)
	if err := os.WriteFile(x.m, []byte("1000:1000"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := x.run(t, `mv() { return 1; }`, `pv=1000:1000; cur=1000:1000; migrate=1`)
	if code == 0 {
		t.Errorf("sortie 0 alors que le marqueur n'a pas pu être posé : %s", out)
	}
	if got := readOr(t, x.m); got != "1000:1000" {
		t.Errorf("marqueur existant altéré : %q (attendu 1000:1000 intact)", got)
	}
	if !strings.Contains(out, "marqueur de propriétaire n'a pas pu être écrit") {
		t.Errorf("message de refus nommé absent : %q", out)
	}
}

// Échec de l'écriture du temporaire (disque plein simulé : « $M.tmp » est un dossier) : marqueur existant intact.
func TestOwnerMarkerKeptWhenTempWriteFails440(t *testing.T) {
	x := newMig440(t)
	if err := os.WriteFile(x.m, []byte("1000:1000"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(x.m+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := x.run(t, "", `pv=1000:1000; cur=1000:1000; migrate=1`)
	if code == 0 {
		t.Errorf("sortie 0 alors que l'écriture du temporaire a échoué : %s", out)
	}
	if got := readOr(t, x.m); got != "1000:1000" {
		t.Errorf("marqueur existant perdu ou tronqué : %q (attendu 1000:1000 intact)", got)
	}
}

// Échec d'écriture de « phase » (clphase) : une ligne sur stderr nomme le fichier, plus de silence.
// Échec simulé : rm neutralisé, « phase » préexiste, donc l'écriture en noclobber est refusée.
func TestClphaseFailureReportedOnStderr440(t *testing.T) {
	x := newMig440(t)
	pj := filepath.Join(x.space, "PROJETS", "p")
	if err := os.MkdirAll(pj, 0o755); err != nil {
		t.Fatal(err)
	}
	phase := filepath.Join(x.k, "phase")
	if err := os.WriteFile(phase, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	snip := strings.ReplaceAll(StorageOwnerMigrate, "/space", x.space)
	sc := "chown() { return 0; }; hash() { return 1; }; rm() { :; }\nD=" + x.d + "; K=" + x.k + "; M=" + x.m +
		"; U=2000; G=2000; pv=1000:1000; cur=2000:2000; migrate=\ncd " + pj + "\n" + snip + "\n"
	var stderr strings.Builder
	cmd := exec.Command("sh", "-c", sc)
	cmd.Stderr = &stderr
	_ = cmd.Run()
	if !strings.Contains(stderr.String(), phase) {
		t.Errorf("échec d'écriture de phase non signalé sur stderr (attendu une ligne nommant %s) : %q", phase, stderr.String())
	}
}

// Écriture de phase réussie : stderr reste vide (pas de bruit), et la phase vaut « owner ».
func TestClphaseSuccessIsQuiet440(t *testing.T) {
	x := newMig440(t)
	pj := filepath.Join(x.space, "PROJETS", "p")
	if err := os.MkdirAll(pj, 0o755); err != nil {
		t.Fatal(err)
	}
	snip := strings.ReplaceAll(StorageOwnerMigrate, "/space", x.space)
	sc := "chown() { return 0; }; hash() { return 1; }\nD=" + x.d + "; K=" + x.k + "; M=" + x.m +
		"; U=2000; G=2000; pv=1000:1000; cur=2000:2000; migrate=\ncd " + pj + "\n" + snip + "\n"
	var stderr strings.Builder
	cmd := exec.Command("sh", "-c", sc)
	cmd.Stderr = &stderr
	_ = cmd.Run()
	if s := stderr.String(); strings.Contains(s, "phase") {
		t.Errorf("bruit sur stderr alors que l'écriture a réussi : %q", s)
	}
	if got := readOr(t, filepath.Join(x.k, "phase")); got != "owner" {
		t.Errorf("phase = %q, attendu owner", got)
	}
}
