package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// GATE LOT-4 (#338) — chemin de l'env.yaml du projet : lu dans `.claude-launcher/` puis, à défaut, à la racine du projet ; écrit TOUJOURS dans
// `.claude-launcher/`. Faux docker « fidèle au chemin » : chaque `exec … sh -c <script> sh <args>` est exécuté localement, les chemins absolus
// `/space/…` des arguments étant ramenés sous la racine factice du conteneur (root), jamais sur le disque réel.

type fsDock338 struct {
	dir, root string
	e         Engine
	obj       string
}

func newFsDock338(t *testing.T) fsDock338 {
	t.Helper()
	unixOnly(t)
	e := Engine{rcBackend(t)}
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	_ = os.MkdirAll(root, 0o755)
	obj := e.ObjectName("cat", "p")
	_ = os.WriteFile(filepath.Join(dir, "ps.out"), []byte(obj+" cl.launcher=ng2 cl.user=github-9\n"), 0o644)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
D="` + dir + `"; R="` + root + `"
echo "$*" >> "$D/calls.log"
case "$1" in
  ps) cat "$D/ps.out" ;;
  inspect) case "$*" in *cl.boot*) echo "VER|false" ;; *) echo github-9 ;; esac ;;
  exec)
    shift
    while [ $# -gt 0 ]; do case "$1" in cl-*) shift; break ;; *) shift ;; esac; done
    # reste : sh -c SCRIPT sh ARGS…
    case "$1" in
      sh) sc="$3"; shift 4
        n=$#; i=0
        while [ $i -lt $n ]; do a="$1"; shift; case "$a" in /space*) a="$R$a" ;; esac; set -- "$@" "$a"; i=$((i+1)); done
        exec sh -c "$sc" sh "$@" ;;
      cat|test)
        n=$#; i=0
        while [ $i -lt $n ]; do a="$1"; shift; case "$a" in /space*) a="$R$a" ;; esac; set -- "$@" "$a"; i=$((i+1)); done
        exec "$@" ;;
      *) exit 0 ;;
    esac ;;
  cp) cat > "$D/cp.tar"; echo "cp-stdin" >> "$D/events.log"; mkdir -p "$R/space/.claude-launcher"; printf files > "$R/space/.claude-launcher/phase" ;;
  start) echo start >> "$D/events.log" ;;
  restart) echo restart >> "$D/events.log"; rm -f "$R/space/.claude-launcher/phase"; mkdir -p "$R/space/.claude-launcher"; : > "$R/space/.claude-launcher/ready" ;;
  *) : ;;
esac
exit 0
`
	script = strings.Replace(script, "VER", userBootVersion, 1)
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	coCompanion372(t, dir, e)
	return fsDock338{dir: dir, root: root, e: e, obj: obj}
}

func (f fsDock338) path(rel string) string {
	return filepath.Join(f.root, UserProjectDir("cat", "p"), rel)
}

func (f fsDock338) put(t *testing.T, rel, content string) {
	t.Helper()
	p := f.path(rel)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fsDock338) read(rel string) (string, bool) {
	b, err := os.ReadFile(f.path(rel))
	return string(b), err == nil
}

// Lecture : `.claude-launcher/` fait foi ; sinon repli sur la racine (emplacement lu à tort jusqu'à 7.1.1.6) ; ni l'un ni l'autre : fichier absent.
func TestUserEnvReadsDotDirThenRootFallback338(t *testing.T) {
	f := newFsDock338(t)
	files, err := f.e.UserEnvFiles("cat", "p")
	if err != nil || len(files) != 0 {
		t.Fatalf("aucun fichier : %v %v", files, err)
	}
	f.put(t, "env.yaml", "packages: [racine]\n")
	f.put(t, "env-template.yaml", "setup: [racine-tpl]\n")
	files, err = f.e.UserEnvFiles("cat", "p")
	if err != nil || string(files["env.yaml"]) != "packages: [racine]\n" || string(files["env-template.yaml"]) != "setup: [racine-tpl]\n" {
		t.Fatalf("repli sur la racine : %q %v", files, err)
	}
	f.put(t, ".claude-launcher/env.yaml", "packages: [vim]\n")
	files, _ = f.e.UserEnvFiles("cat", "p")
	if string(files["env.yaml"]) != "packages: [vim]\n" {
		t.Errorf(".claude-launcher/ doit faire foi sur la racine : %q", files["env.yaml"])
	}
	if string(files["env-template.yaml"]) != "setup: [racine-tpl]\n" { // chaque fichier se résout seul
		t.Errorf("env-template.yaml : repli racine attendu : %q", files["env-template.yaml"])
	}
}

// Écriture : toujours dans `.claude-launcher/`, jamais à la racine ; le contenu écrit est relu tel quel.
func TestUserEnvWritesInDotDirOnly338(t *testing.T) {
	f := newFsDock338(t)
	if err := f.e.WriteUserEnv("cat", "p", []byte("packages: [vim]\n")); err != nil {
		t.Fatalf("écriture : %v", err)
	}
	if b, ok := f.read(".claude-launcher/env.json"); !ok || !strings.Contains(b, `"vim"`) || !strings.HasPrefix(strings.TrimSpace(b), "{") { // #408 : le launcher n'écrit plus que du JSON
		t.Errorf(".claude-launcher/env.json = %q (présent %v)", b, ok)
	}
	if _, ok := f.read("env.yaml"); ok {
		t.Error("env.yaml écrit à la racine du projet")
	}
	// les deux existent : .claude-launcher/ fait foi, la racine n'est ni écrasée ni déplacée (migration sans écrasement)
	f.put(t, "env.yaml", "packages: [ancien]\n")
	if err := f.e.WriteUserEnv("cat", "p", []byte("packages: [neuf]\n")); err != nil {
		t.Fatal(err)
	}
	// #408 : migrateUserEnv ne connaît que .claude-launcher/env.yaml (pas env.json) : l'ancien fichier de la racine peut être déplacé à côté du JSON (qui fait foi) ; jamais perdu ni écrasé.
	if b, _ := f.read("env.yaml"); b != "packages: [ancien]\n" {
		if m, _ := f.read(".claude-launcher/env.yaml"); m != "packages: [ancien]\n" {
			t.Errorf("ancien env.yaml de la racine ni conservé ni déplacé sans perte : racine %q, .claude-launcher/env.yaml %q", b, m)
		}
	}
	if b, _ := f.read(".claude-launcher/env.json"); !strings.Contains(b, `"neuf"`) {
		t.Errorf(".claude-launcher/env.json = %q", b)
	}
	// le texte lu par l'interface suit la même règle (le JSON stocké)
	p, _, has, _, err := f.e.UserEnvText("cat", "p")
	if err != nil || !has || !strings.Contains(string(p), `"neuf"`) {
		t.Errorf("UserEnvText : %q %v %v", p, has, err)
	}
}
