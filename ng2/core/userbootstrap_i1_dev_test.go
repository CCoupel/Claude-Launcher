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

