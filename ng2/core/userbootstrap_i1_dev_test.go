package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// I1 : sur un vrai sh, le contrôle refuse un stockage non vide d'un autre uid (remède run_as nommé) et laisse passer vide / à nous / géré.
func TestStorageForeignCheckI1(t *testing.T) {
	unixOnly(t)
	me := os.Getuid()
	run := func(d string, u int, cur string) (string, error) {
		sc := "D=" + d + "; U=" + strconv.Itoa(u) + "; G=" + strconv.Itoa(u) + "; cur=" + cur + "\n" + StorageForeignCheck + "\n"
		out, err := exec.Command("sh", "-c", sc).CombinedOutput()
		return string(out), err
	}
	d := t.TempDir()
	_ = os.MkdirAll(filepath.Join(d, ".claude-launcher"), 0o755)
	_ = os.MkdirAll(filepath.Join(d, "PROJETS", "c", "p"), 0o755)
	if out, err := run(d, me+1, ""); err != nil { // vide (dossiers seuls)
		t.Errorf("stockage vide refusé : %s", out)
	}
	_ = os.WriteFile(filepath.Join(d, ".claude-launcher", "ready"), nil, 0o644)
	if out, err := run(d, me+1, ""); err != nil {
		t.Errorf(".claude-launcher compté comme données : %s", out)
	}
	_ = os.WriteFile(filepath.Join(d, "PROJETS", "c", "p", "f.txt"), []byte("x"), 0o644) // fichier de l'uid courant (« autre » pour U = me+1)
	out, err := run(d, me+1, "")
	if err == nil || !strings.Contains(out, "run_as: {uid: "+strconv.Itoa(me)+", gid: ") {
		t.Errorf("autre uid : refus nommé attendu avec run_as, obtenu err=%v %q", err, out)
	}
	if out, err := run(d, me, ""); err != nil { // fichiers à nous
		t.Errorf("fichiers de l'uid du traitement refusés : %s", out)
	}
	if out, err := run(d, me+1, strconv.Itoa(me+1)+":"+strconv.Itoa(me+1)); err != nil { // déjà géré par le launcher (marqueur) : le chown reste permis
		t.Errorf("stockage géré refusé : %s", out)
	}
	if strings.Contains(UserBootstrapScript(2000, 2000), "chown -R -h 2000:2000 /space") == false {
		t.Error("le chown du bootstrap a disparu")
	}
	if !strings.Contains(UserBootstrapScript(2000, 2000), "find \"$D\"") {
		t.Error("contrôle absent du script")
	}
}

// Le dossier de projet monté (root:root créé par le kubelet) et ses parents sont donnés à l'uid du traitement sans récursion, même marqueur présent ; un dossier d'un autre uid : jamais.
func TestStorageWorkdirFix(t *testing.T) {
	unixOnly(t)
	me := strconv.Itoa(os.Getuid())
	base := t.TempDir()
	space := filepath.Join(base, "space")
	w := filepath.Join(space, "PROJETS", "toto", "test2")
	_ = os.MkdirAll(w, 0o755)
	script := func(root string) string {
		// « /space » est remplacé par le dossier de test ; chown est une trace ; ROOTU = l'uid qui joue « root »
		snip := strings.ReplaceAll(StorageWorkdirFix, "/space", space)
		return "chown() { echo \"CHOWN $*\"; }; U=2000; G=2000; ROOTU=" + root + "; cd " + w + "\n" + snip + "\n"
	}
	out, err := exec.Command("sh", "-c", script(me)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	got := string(out)
	for _, d := range []string{w, filepath.Join(space, "PROJETS", "toto"), filepath.Join(space, "PROJETS")} {
		if !strings.Contains(got, "CHOWN -h 2000:2000 "+d+"\n") {
			t.Errorf("%s non donné à l'uid du traitement :\n%s", d, got)
		}
	}
	if strings.Contains(got, "-R") || strings.Contains(got, "CHOWN -h 2000:2000 "+space+"\n") {
		t.Errorf("récursion ou /space touché :\n%s", got)
	}
	// dossiers d'un autre uid que root : rien
	out, _ = exec.Command("sh", "-c", script("99999")).CombinedOutput()
	if strings.Contains(string(out), "CHOWN") {
		t.Errorf("dossier d'un autre uid repris :\n%s", out)
	}
	if !strings.Contains(UserBootstrapScript(2000, 2000), "stat -c %u \"$p\"") {
		t.Error("correctif absent du script")
	}
}

// Le dossier de travail doit être inscriptible à l'uid du traitement AVANT « ready » : sinon refus nommé (au lieu d'un pod « lancé » qui ne répond jamais).
func TestBootstrapChecksWorkdirWritable(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	if !strings.Contains(s, "test -w /space && test -w . &&") {
		t.Error("contrôle d'écriture du dossier de travail absent avant ready")
	}
	if !strings.Contains(s, "impossible (stockage sans droit de chown ?)") {
		t.Error("échec du chown du dossier de projet non dit")
	}
}

// Le .claude (sous-chemin commun) et le dossier de travail doivent être inscriptibles à l'uid du traitement AVANT ready ; un .claude root:root est redonné (non récursif) ; l'écriture dit l'errno.
func TestBootstrapClaudeDirWritableAndErrno(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	if !strings.Contains(s, "test -w /space/.claude'") || !strings.Contains(s, "for p in /space/.claude;") {
		t.Error("contrôle ou chown de /space/.claude absent du bootstrap")
	}
	if strings.Index(s, "for p in /space/.claude;") > strings.Index(s, "tools-missing") {
		t.Error("chown de .claude après l'installation des outils")
	}
}
