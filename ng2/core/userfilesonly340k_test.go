package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #340 k8s (F8, F9) — faux kubectl : jamais de cluster ; le journal des appels dit ce qui a été demandé.

func kubeFake340(t *testing.T, body string) (Engine, string) {
	t.Helper()
	unixOnly(t)
	e := k8sEngine281(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	own := "case \"$*\" in *'labels.cl\\.user'*) printf '" + e.B.uid + "'; exit 0 ;; esac\n" // l'objet appartient à l'utilisateur
	script := "#!/bin/sh\necho \"ARGV: $*\" >> \"" + log + "\"\n" + own + body + "\nexit 0\n"
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e, log
}

// F9 : sur k8s la décision « mode fichiers » se lit D'ABORD sur le gabarit (CL_START_MODE=files), même quand aucun pod ne répond ; sans la variable : pas de mode fichiers.
func TestK8sFilesOnlyDecidedOnTemplate340F9(t *testing.T) {
	e, _ := kubeFake340(t, `case "$*" in *"get statefulset"*CL_START_MODE*) printf files ;; *) exit 1 ;; esac`)
	if !e.UserFilesOnly(e.ObjectName("cat", "p")) {
		t.Error("gabarit CL_START_MODE=files ignoré : mode fichiers non reconnu sans pod")
	}
	e2, _ := kubeFake340(t, `case "$*" in *"get statefulset"*CL_START_MODE*) printf '' ;; *) exit 1 ;; esac`)
	if e2.UserFilesOnly(e2.ObjectName("cat", "p")) {
		t.Error("mode fichiers reconnu sans CL_START_MODE ni phase files")
	}
}

// k8s : le démarrage « fichiers seulement » patche le gabarit (CL_START_MODE=files) PUIS met une réplique ; la sortie retire la variable (« $patch: delete »).
func TestK8sFilesOnlyPatchThenScale340(t *testing.T) {
	e, log := kubeFake340(t, `case "$*" in *"get statefulset"*) printf 'x|0|99' ;; *) : ;; esac`)
	old := userExecReadyWait
	userExecReadyWait = 2 * 1000 * 1000 * 1000
	t.Cleanup(func() { userExecReadyWait = old })
	oldw := userFilesWait
	userFilesWait = 1000 * 1000 * 1000
	t.Cleanup(func() { userFilesWait = oldw })
	_ = e.StartUserFilesOnly("cat", "p") // délai attendu (faux sans pod) : l'ordre des appels est vérifié
	b, _ := os.ReadFile(log)
	c := string(b)
	ip, is := strings.Index(c, "patch statefulset"), strings.Index(c, "scale")
	if ip < 0 || !strings.Contains(c, "CL_START_MODE") || !strings.Contains(c, `"value":"files"`) {
		t.Fatalf("patch du gabarit CL_START_MODE=files absent :\n%s", c)
	}
	if is >= 0 && is < ip {
		t.Errorf("scale avant le patch :\n%s", c)
	}
	e3, log3 := kubeFake340(t, `:`)
	_ = e3.leaveFilesMode(e3.ObjectName("cat", "p"), os.Stderr)
	b3, _ := os.ReadFile(log3)
	if !strings.Contains(string(b3), `"$patch":"delete"`) || !strings.Contains(string(b3), "CL_START_MODE") {
		t.Errorf("la sortie du mode ne retire pas CL_START_MODE :\n%s", b3)
	}
}

// F8 : l'échec de kubectl ne laisse filtrer ni son texte, ni l'adresse du cluster, ni le namespace.
func TestK8sFilesOnlyFixedMessages340F8(t *testing.T) {
	e, _ := kubeFake340(t, `case "$*" in *"get statefulset"*) printf 'x|0|99' ;; *patch*) echo "Error from server (Forbidden): https://10.1.2.3:6443 namespace secret-ns-340" >&2; exit 1 ;; esac`)
	err := e.StartUserFilesOnly("cat", "p")
	if err == nil {
		t.Fatal("échec du patch sans erreur")
	}
	if strings.Contains(err.Error(), "appartient") {
		t.Fatalf("refus de propriété au lieu de l'échec du patch : %v", err)
	}
	for _, bad := range []string{"Forbidden", "10.1.2.3", "6443", "secret-ns-340"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("« %s » dans le message : %v", bad, err)
		}
	}
	e2, _ := kubeFake340(t, `case "$*" in *patch*) echo "Forbidden https://10.1.2.3:6443 secret-ns-340" >&2; exit 1 ;; esac`)
	lerr := e2.leaveFilesMode(e2.ObjectName("cat", "p"), os.Stderr)
	if lerr == nil {
		t.Fatal("échec du retrait sans erreur")
	}
	for _, bad := range []string{"Forbidden", "10.1.2.3", "6443", "secret-ns-340"} {
		if strings.Contains(lerr.Error(), bad) {
			t.Errorf("sortie du mode : « %s » dans le message : %v", bad, lerr)
		}
	}
}
