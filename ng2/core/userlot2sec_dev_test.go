package core

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Audit security LOT-2 (M1, F1, F2, F3) — tests de dev-backend.

// M1 : le marqueur tools-missing vient du conteneur : seuls les outils connus sont affichés (jamais ESC, \r, texte libre).
func TestToolsMissingRefusalWhitelistM1(t *testing.T) {
	e := Engine{rcBackend(t)}
	got := e.toolsMissingRefusal(context.Background(), "cl-x", "tmux \x1b[2J\r gh evil-text sudo")
	if strings.ContainsAny(got, "\x1b\r") || strings.Contains(got, "evil-text") {
		t.Errorf("texte du conteneur affiché : %q", got)
	}
	for _, w := range []string{"tmux", "gh", "sudo"} {
		if !strings.Contains(got, w) {
			t.Errorf("%s absent : %q", w, got)
		}
	}
	if g := e.toolsMissingRefusal(context.Background(), "cl-x", "\x1b[31mrouge"); strings.Contains(g, "\x1b") || strings.Contains(g, "rouge") {
		t.Errorf("rien de reconnu : texte libre affiché : %q", g)
	}
}

// F1 : le refus « sudo inutilisable dans l'image » remonte du journal du conteneur.
func TestSudoRefusalSurfacesF1(t *testing.T) {
	log := "cl-boot 20261202T000000Z\nsudo inutilisable dans l'image : /etc/sudoers.d/cl-user non écrit ou refusé par visudo (voir /var/log/cl-install.log)\n"
	if r := pickBootRefusal(log); !strings.Contains(r, "sudo inutilisable dans l'image") {
		t.Errorf("refus non remonté : %q", r)
	}
}

// F3 : les identifiants d'URL (user:pass@) sont masqués dans le journal, qui est ensuite lisible (0644).
func TestInstallLogMasksURLCredentialsF3(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"gh": "-", "apt-get": `echo "Get:1 https://bob:SECRETPW@repo.example/x amd64"; case "$*" in *install*gh*) printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/gh"; chmod +x "$(dirname "$0")/gh";; esac; exit 0`},
		Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	p := filepath.Join(r.root, "install.log")
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "SECRETPW") || !strings.Contains(string(b), "://***@repo.example") {
		t.Errorf("identifiants non masqués :\n%s", b)
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("droits : %v %v", fi, err)
	}
}

// F2 : k8s, projet en marche d'une définition antérieure, session ILLISIBLE (exec impossible) : la question est posée, rien n'est supprimé ni patché sans accord.
func TestK8sUpgradeUnreadableSessionAsksF2(t *testing.T) {
	unixOnly(t)
	e := k8sEngine281(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + log + `"
case "$*" in
  *'cl\.boot'*) printf 'ancien|1' ;;
  *exec*) exit 1 ;;
  *get*) printf '` + e.B.uid + `' ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out bytes.Buffer
	notes := e.upgradeUserBoot("toto", "test", Asker{Out: &out, In: bufio.NewReader(strings.NewReader("\n"))}, &out)
	c, _ := os.ReadFile(log)
	if strings.Contains(string(c), "patch") || strings.Contains(string(c), "delete") {
		t.Errorf("modifié sans accord :\n%s", c)
	}
	if !strings.Contains(out.String(), "[o/N]") || len(notes) == 0 {
		t.Errorf("question absente ou bandeau manquant : %q %v", out.String(), notes)
	}
}

// F3-bis : mot de passe d'URL contenant « / » ou « @ » : masqué jusqu'au dernier « @ » du mot ; une URL sans identifiants reste intacte.
func TestInstallLogMasksTrickyURLCredentials(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"gh": "-", "apt-get": `echo "A https://user:p/ss@h.example/x"; echo "B https://user:p@ss@h.example/x"; echo "C https://plain.example/path/x amd64"; case "$*" in *install*gh*) printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/gh"; chmod +x "$(dirname "$0")/gh";; esac; exit 0`},
		Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	b, _ := os.ReadFile(filepath.Join(r.root, "install.log"))
	s := string(b)
	for _, leak := range []string{"p/ss", "ss@h", ":p@"} {
		if strings.Contains(s, leak) {
			t.Errorf("fuite %q :\n%s", leak, s)
		}
	}
	if !strings.Contains(s, "https://plain.example/path/x amd64") {
		t.Errorf("URL sans identifiants modifiée :\n%s", s)
	}
}

// Masquage en échec (sed KO) : le journal non masqué reste en 0600, jamais lisible par l'uid.
func TestInstallLogStaysPrivateWhenMaskingFails(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"sed": `exit 1`, "gh": "-", "apt-get": `echo "Get https://u:SECRETPW@h.example/x"; case "$*" in *install*gh*) printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/gh"; chmod +x "$(dirname "$0")/gh";; esac; exit 0`},
		Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	fi, err := os.Stat(filepath.Join(r.root, "install.log"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("journal non masqué lisible : %v %v (0600 attendu)", fi, err)
	}
}

// Gate LOT-2 : la VRAIE sortie de « sudo -n true » est dans le refus (sans caractères de contrôle) et dans le journal.
func TestSudoCheckFailureShowsRealOutput(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"sudo": `printf 'sudo: unable to send audit message\033[31m\n' >&2; exit 1`}, Setup: ghSetup(nil)})
	if !r.exit1() || !strings.Contains(r.out, "unable to send audit message") || strings.Contains(r.out, "\x1b") {
		t.Errorf("sortie réelle absente ou brute : %v\n%q", r.err, r.out)
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "install.log")); !strings.Contains(string(b), "unable to send audit message") {
		t.Errorf("journal sans la sortie de sudo : %q", b)
	}
}

func shadowOf(r bs313Res) string {
	b, _ := os.ReadFile(filepath.Join(r.root, "etc", "shadow"))
	return string(b)
}

func shadowSetup(passwd, shadow string, haveShadow bool) func(b bs313) {
	return ghSetup(func(b bs313) {
		putEtc2(b, "passwd", passwd)
		if haveShadow {
			_ = os.WriteFile(filepath.Join(b.root, "etc", "shadow"), []byte(shadow), 0o640)
		}
	})
}

// #333 : uid créé dans passwd sans ligne shadow → ligne « * » ajoutée, droits gardés, aucune ligne existante perdue.
func TestShadowEntryAddedForCreatedUser333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: shadowSetup("root:x:0:0:root:/root:/bin/bash\n", "root:*:19000:0:99999:7:::\n", true)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	s := shadowOf(r)
	if !strings.Contains(s, "cl:*:20000:0:99999:7:::") || !strings.Contains(s, "root:*:19000") {
		t.Errorf("shadow : %q", s)
	}
	if fi, _ := os.Stat(filepath.Join(r.root, "etc", "shadow")); fi == nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("droits de shadow changés : %v", fi)
	}
	if _, e := os.Stat(filepath.Join(r.root, "etc", "shadow.cl-new")); e == nil {
		t.Error("fichier temporaire laissé")
	}
}

// #333 : uid déjà dans passwd (image avec « node »/2000) sans shadow → entrée au nom réel.
func TestShadowEntryForExistingPasswdUser333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: shadowSetup("root:x:0:0:r:/root:/bin/bash\nnode:x:2000:2000::/home/node:/bin/bash\n", "root:*:19000:0:99999:7:::", true)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if s := shadowOf(r); !strings.Contains(s, "node:*:20000:0:99999:7:::") || !strings.Contains(s, "root:*:19000:0:99999:7:::\nnode:") {
		t.Errorf("shadow : %q", s)
	}
}

// #333 : entrée déjà présente → pas de doublon ; shadow absent → jamais créé.
func TestShadowNoDuplicateAndNeverCreated333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: shadowSetup("root:x:0:0:r:/root:/bin/bash\n", "root:*:1:0:::::\ncl:!:1:0:::::\n", true)})
	if r.err != nil || strings.Count(shadowOf(r), "cl:") != 1 {
		t.Errorf("doublon ou refus : %v %q", r.err, shadowOf(r))
	}
	r = bsRun(t, bsOpts{U: 2000, G: 2000, Setup: shadowSetup("root:x:0:0:r:/root:/bin/bash\n", "", false)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if _, e := os.Stat(filepath.Join(r.root, "etc", "shadow")); e == nil {
		t.Error("shadow créé alors qu'il n'existait pas")
	}
}

// I4 : le nom est comparé tel quel (le « . » de a.b n'est pas un joker) : « axb » dans shadow ne vaut pas « a.b ».
func TestShadowExactNameMatch333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: shadowSetup("root:x:0:0:r:/root:/bin/bash\na.b:x:2000:2000::/home/ab:/bin/sh\n", "root:*:1:0:::::\naxb:*:1:0:::::\n", true)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if s := shadowOf(r); !strings.Contains(s, "a.b:*:20000:0:99999:7:::") {
		t.Errorf("entrée a.b non ajoutée (prise pour axb) : %q", s)
	}
}

// #320 nit 4 : « conteneur disparu » se juge sur stderr : une commande qui a tourné et affiche « no such container » sur sa SORTIE STANDARD n'est jamais rejouée.
func TestRunInNeverReplaysOnStdoutText320(t *testing.T) {
	r, _, e := ptools(t)
	count := filepath.Join(r.dir, "execs")
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
case "$1" in
  exec) echo x >> "` + count + `"; echo "no such container (texte de la commande)"; exit 1 ;;
  inspect) echo true ;;
esac
`
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	_ = e.runInCtx(t.Context(), 5*time.Second, "cl-x", "true")
	b, _ := os.ReadFile(count)
	if n := strings.Count(string(b), "x"); n != 1 {
		t.Errorf("%d exécution(s), attendu 1 (stdout n'est pas un signal de conteneur disparu)", n)
	}
}
