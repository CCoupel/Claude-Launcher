package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Revue LOT-2.3 (M-1, m-1) : le filtre du moteur n'est pas une preuve. Même quand le moteur IGNORE les filtres et rend tout, seul l'objet portant cl.companion=files + cl.user + cl.backend est le compagnon ;
// un objet de projet, sans étiquette, ou le compagnon d'un AUTRE utilisateur n'est jamais recréé ni supprimé.

func deletedNames373(log string) []string {
	b, _ := os.ReadFile(log)
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "ARGV: rm ") || strings.Contains(l, "ARGV: delete ") || strings.Contains(l, " delete statefulset") || strings.Contains(l, " delete pod") || strings.Contains(l, "ARGV: stop ") {
			out = append(out, l)
		}
	}
	return out
}

func TestCompagnonDockerFiltreIgnoreJamaisUnAutreObjet373(t *testing.T) {
	unixOnly(t)
	e := Engine{rcBackend(t)}
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\necho \"ARGV: $*\" >> '" + log + "'\ncase \"$1\" in ps) " +
		"echo 'cl-aaaaaaaa-cat-proj|running|img|cl.backend=d,cl.user=" + e.B.uid + ",cl.project=proj'; " +
		"echo 'cl-bbbbbbbb--files-d|running|img|cl.companion=files,cl.backend=d,cl.user=github-AUTRE'; " +
		"echo 'cl-cccccccc--files-d|running|img|cl.backend=d,cl.user=" + e.B.uid + "' ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := e.companionInspect(); err == nil {
		t.Fatal("aucun de ces objets n'est le compagnon de cet utilisateur : « absent » attendu")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = e.RecreateCompanion(ctx, true)
	_ = e.RemoveCompanion(ctx)
	if d := deletedNames373(log); len(d) != 0 {
		t.Errorf("objet(s) étranger(s) supprimé(s) alors que le moteur ignorait les filtres : %v", d)
	}
}

// Un inspect en ÉCHEC sur le chemin destructif est une erreur nommée : aucun repli par nom, rien de supprimé.
func TestRecreateInspectEnEchecNeSupprimeRien373(t *testing.T) {
	unixOnly(t)
	e := Engine{rcBackend(t)}
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\necho \"ARGV: $*\" >> '" + log + "'\ncase \"$1\" in ps) echo 'Cannot connect to the Docker daemon' >&2; exit 1 ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := e.RecreateCompanion(ctx, true); err == nil {
		t.Error("inspect en échec : erreur nommée attendue")
	}
	if d := deletedNames373(log); len(d) != 0 {
		t.Errorf("rm émis malgré un inspect en échec : %v", d)
	}
}

func TestCompagnonK8sFiltreIgnoreJamaisUnAutreObjet373(t *testing.T) {
	e := k8sEngine281(t)
	_, log := kubeFake340(t, "")
	json := `{"items":[` +
		`{"metadata":{"name":"cl-aaaaaaaa-cat-proj","labels":{"cl.backend":"` + e.B.Name + `","cl.user":"` + e.B.uid + `"}},"spec":{"replicas":1},"status":{"readyReplicas":1}},` +
		`{"metadata":{"name":"cl-bbbbbbbb--files-x","labels":{"cl.companion":"files","cl.backend":"` + e.B.Name + `","cl.user":"github-AUTRE"}},"spec":{"replicas":1},"status":{"readyReplicas":1}}]}`
	e, log = kubeFake340(t, `case "$*" in *"get statefulsets"*) cat <<'J'
`+json+`
J
exit 0 ;; esac`)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	if _, err := e.companionInspect(); err == nil {
		t.Fatal("ni le projet (sans étiquette compagnon) ni le compagnon d'un autre utilisateur ne sont « le compagnon » : « absent » attendu")
	}
	_ = e.RecreateCompanion(ctx, true)
	_ = e.RemoveCompanion(ctx)
	for _, d := range deletedNames373(log) {
		if strings.Contains(d, "cl-aaaaaaaa-cat-proj") || strings.Contains(d, "cl-bbbbbbbb--files-x") {
			t.Errorf("objet étranger supprimé : %s", d)
		}
	}
}

// Revue LOT-2.3 (re-revue, mineur) : compagnon VALIDE + compagnon d'un AUTRE utilisateur de même nom de backend, le moteur ignorant les filtres. Seul le valide est recréé/supprimé ; l'autre n'est
// JAMAIS touché (sans le contrôle cl.user, il passerait dans « Others » et serait supprimé). Test discriminant : le valide est bien visé (preuve que le chemin destructif s'exécute).

func TestCompagnonDockerValideEtCeluiDUnAutreUtilisateur373(t *testing.T) {
	unixOnly(t)
	e := Engine{rcBackend(t)}
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	valid, other := e.CompanionName(), "cl-bbbbbbbb--files-"+e.B.Name
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\necho \"ARGV: $*\" >> '" + log + "'\ncase \"$1\" in ps) " +
		"echo '" + other + "|running|img|cl.companion=files,cl.backend=" + e.B.Name + ",cl.user=github-AUTRE'; " +
		"echo '" + valid + "|running|img|cl.companion=files,cl.backend=" + e.B.Name + ",cl.user=" + e.B.uid + "' ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	obj, err := e.companionInspect()
	if err != nil || obj.Name != valid || len(obj.Others) != 0 {
		t.Fatalf("compagnon valide attendu seul : obj=%+v err=%v", obj, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = e.RecreateCompanion(ctx, true)
	_ = e.RemoveCompanion(ctx)
	hitValid := false
	for _, d := range deletedNames373(log) {
		if strings.Contains(d, other) {
			t.Errorf("compagnon d'un AUTRE utilisateur touché : %s", d)
		}
		if strings.Contains(d, valid) {
			hitValid = true
		}
	}
	if !hitValid {
		t.Errorf("le compagnon valide n'a jamais été visé : le test ne prouve rien (appels : %v)", deletedNames373(log))
	}
}

func TestCompagnonK8sValideEtCeluiDUnAutreUtilisateur373(t *testing.T) {
	e := k8sEngine281(t)
	valid, other := e.CompanionName(), "cl-bbbbbbbb--files-"+e.B.Name
	json := `{"items":[` +
		`{"metadata":{"name":"` + other + `","labels":{"cl.companion":"files","cl.backend":"` + e.B.Name + `","cl.user":"github-AUTRE"}},"spec":{"replicas":1},"status":{"readyReplicas":1}},` +
		`{"metadata":{"name":"` + valid + `","labels":{"cl.companion":"files","cl.backend":"` + e.B.Name + `","cl.user":"` + e.B.uid + `"}},"spec":{"replicas":1},"status":{"readyReplicas":1}}]}`
	e, log := kubeFake340(t, `case "$*" in *"get statefulsets"*) cat <<'J'
`+json+`
J
exit 0 ;; esac`)
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	obj, err := e.companionInspect()
	if err != nil || obj.Name != valid || len(obj.Others) != 0 {
		t.Fatalf("compagnon valide attendu seul : obj=%+v err=%v", obj, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = e.RecreateCompanion(ctx, true)
	_ = e.RemoveCompanion(ctx)
	hitValid := false
	for _, d := range deletedNames373(log) {
		if strings.Contains(d, other) {
			t.Errorf("compagnon d'un AUTRE utilisateur touché : %s", d)
		}
		if strings.Contains(d, valid) {
			hitValid = true
		}
	}
	if !hitValid {
		b, _ := os.ReadFile(log)
		t.Errorf("le compagnon valide n'a jamais été visé : le test ne prouve rien (journal : %s)", b)
	}
}
