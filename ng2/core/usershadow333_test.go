package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// v7.1.1 LOT-2 (#333) — l'uid du traitement doit avoir une ligne /etc/shadow, sinon PAM (pam_unix, common-account) refuse « sudo » : « Account validation failure, is your account locked? »
// (preuves : _work/handoff/deployer-lot2-sudo-evidence.md ; ubuntu:26.10, QUALIF 7.1.1.2). Le faux sudo du harnais bsRun reproduit ce refus (bsFakeSudo) : sans la ligne shadow, le script
// de démarrage échoue sur « sudo -n true ». Contrat : user-backends.md §5 bis (étape sudo) ; ligne attendue `<nom>:*:<jours>:0:99999:7:::`.

func putShadow(t *testing.T, b bs313, content string) string {
	t.Helper()
	p := filepath.Join(b.root, "etc", "shadow")
	if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(p, 0o640)
	return p
}

func shadowLine(r bs313Res, name string) string {
	for _, l := range strings.Split(etcFile(r, "shadow"), "\n") {
		if strings.HasPrefix(l, name+":") {
			return l
		}
	}
	return ""
}

var shadowFmt = regexp.MustCompile(`^[a-z_][a-z0-9_.-]*:[^:]+:[0-9]*:0:99999:7:::$`)

// (1) uid absent de passwd ET de shadow : après le script, passwd ET shadow ont une ligne au nom de l'uid ; sudo -n true (faux PAM) réussit.
func TestShadowEntryCreatedWithPasswdEntry333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
		putShadow(t, b, "root:*:20000:0:99999:7:::\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé (sudo -n true échoue sans ligne shadow ?) : %v\n%s", r.err, r.out)
	}
	pw := regexp.MustCompile(`(?m)^([^:]+):x:2000:2000:`).FindStringSubmatch(etcFile(r, "passwd"))
	if pw == nil {
		t.Fatalf("entrée passwd de l'uid 2000 absente :\n%s", etcFile(r, "passwd"))
	}
	l := shadowLine(r, pw[1])
	if l == "" {
		t.Fatalf("aucune ligne shadow pour %q :\n%s", pw[1], etcFile(r, "shadow"))
	}
	if !shadowFmt.MatchString(l) || strings.HasPrefix(l, pw[1]+"::") {
		t.Errorf("ligne shadow mal formée : %q (<nom>:*:<jours>:0:99999:7::: attendu, mot de passe jamais vide)", l)
	}
	if n := strings.Count(etcFile(r, "shadow"), pw[1]+":"); n != 1 {
		t.Errorf("%d lignes shadow pour %q", n, pw[1])
	}
	if !strings.Contains(etcFile(r, "shadow"), "root:*:20000:0:99999:7:::") {
		t.Errorf("ligne root perdue :\n%s", etcFile(r, "shadow"))
	}
}

// (2) uid déjà dans passwd (ex. node) sans ligne shadow : la ligne est posée, au NOM de l'entrée existante, sans toucher passwd.
func TestShadowEntryAddedForExistingPasswdUser333(t *testing.T) {
	const pw = "root:x:0:0:root:/root:/bin/bash\nnode:x:2000:2000::/home/node:/bin/bash\n"
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", pw)
		putEtc(t, b, "group", "root:x:0:\nnode:x:2000:\n")
		putShadow(t, b, "root:*:20000:0:99999:7:::\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	l := shadowLine(r, "node")
	if l == "" || !shadowFmt.MatchString(l) {
		t.Errorf("ligne shadow de node absente ou mal formée : %q\n%s", l, etcFile(r, "shadow"))
	}
	if etcFile(r, "passwd") != pw {
		t.Errorf("passwd modifié alors que l'uid y était déjà :\n%s", etcFile(r, "passwd"))
	}
}

// (3) ligne shadow déjà présente (même verrouillée « ! » ou avec un vrai condensat) : inchangée, fichier identique, et 2e démarrage idempotent.
func TestShadowExistingLineUntouched333(t *testing.T) {
	for _, line := range []string{"node:*:19000:0:99999:7:::", "node:!:19000:0:99999:7:::", "node:$6$salt$hash:19000:0:99999:7:::"} {
		sh := "root:*:20000:0:99999:7:::\n" + line + "\n"
		r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
			putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\nnode:x:2000:2000::/home/node:/bin/bash\n")
			putEtc(t, b, "group", "root:x:0:\nnode:x:2000:\n")
			putShadow(t, b, sh)
		}})
		if r.err != nil {
			t.Fatalf("« %s » : démarrage refusé : %v\n%s", line, r.err, r.out)
		}
		if got := etcFile(r, "shadow"); got != sh {
			t.Errorf("« %s » : shadow modifié :\n%s", line, got)
		}
	}
	// idempotence : le script rejoué sur le résultat du premier passage ne duplique rien
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
		putShadow(t, b, "root:*:20000:0:99999:7:::\n")
	}})
	first := etcFile(r, "shadow")
	if r.err != nil || first == "" {
		t.Fatalf("1er passage : %v\n%s", r.err, r.out)
	}
	r2 := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", etcFileRaw(t, r, "passwd"))
		putEtc(t, b, "group", etcFileRaw(t, r, "group"))
		putShadow(t, b, first)
	}})
	if r2.err != nil || etcFile(r2, "shadow") != first {
		t.Errorf("2e démarrage : err=%v shadow=\n%s\n(attendu inchangé :\n%s)", r2.err, etcFile(r2, "shadow"), first)
	}
}

func etcFileRaw(t *testing.T, r bs313Res, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.root, "etc", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// (4) image SANS /etc/shadow (PAM ne l'exige pas) : aucune création, le démarrage aboutit.
func TestShadowNotCreatedWhenImageHasNone333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	if _, err := os.Stat(filepath.Join(r.root, "etc", "shadow")); err == nil {
		t.Errorf("/etc/shadow créé alors que l'image n'en a pas :\n%s", etcFile(r, "shadow"))
	}
	if _, err := os.Stat(filepath.Join(r.markDir(), "ready")); err != nil {
		t.Errorf("ready absent : %v", err)
	}
}

// (5) droits et intégrité de shadow : 0640 conservé, autres lignes intactes (ordre compris), pas de fichier temporaire résiduel dans /etc, dernière ligne sans saut de ligne gérée.
func TestShadowPermissionsAndIntegrityKept333(t *testing.T) {
	for name, sh := range map[string]string{"avec saut final": "root:*:20000:0:99999:7:::\ndaemon:*:20000:0:99999:7:::\n", "sans saut final": "root:*:20000:0:99999:7:::\ndaemon:*:20000:0:99999:7:::"} {
		var before os.FileInfo
		r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
			putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
			putEtc(t, b, "group", "root:x:0:\n")
			before = nil
			putShadow(t, b, sh)
			before, _ = os.Stat(filepath.Join(b.root, "etc", "shadow"))
		}})
		if r.err != nil {
			t.Fatalf("%s : %v\n%s", name, r.err, r.out)
		}
		fi, err := os.Stat(filepath.Join(r.root, "etc", "shadow"))
		if err != nil || fi.Mode().Perm() != 0o640 {
			t.Errorf("%s : droits de shadow = %v %v (0640 conservé)", name, fi, err)
		}
		_ = before
		got := strings.Split(strings.TrimRight(etcFile(r, "shadow"), "\n"), "\n")
		if len(got) != 3 || got[0] != "root:*:20000:0:99999:7:::" || got[1] != "daemon:*:20000:0:99999:7:::" || !shadowFmt.MatchString(got[2]) {
			t.Errorf("%s : lignes existantes altérées ou nouvelle ligne mal placée :\n%s", name, etcFile(r, "shadow"))
		}
		ents, _ := os.ReadDir(filepath.Join(r.root, "etc"))
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), "shadow") && e.Name() != "shadow" || strings.HasSuffix(e.Name(), ".tmp") && e.Name() != "cl-user.sudoers.tmp" {
				t.Errorf("%s : fichier résiduel dans /etc : %s", name, e.Name())
			}
			if e.Name() == "cl-user.sudoers.tmp" {
				t.Errorf("%s : fichier sudoers temporaire résiduel", name)
			}
		}
	}
}

// (5 bis) /etc/shadow non inscriptible (lecture seule) : refus nommé « sudo inutilisable dans l'image » (jamais un succès silencieux ni un démarrage qui plante plus tard).
func TestShadowNotWritableRefused333(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignore les droits de fichier")
	}
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
		p := putShadow(t, b, "root:*:20000:0:99999:7:::\n")
		_ = os.Chmod(p, 0o400)
		_ = os.Chmod(filepath.Dir(p), 0o555)
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(p), 0o755) })
	}})
	if r.err == nil || !strings.Contains(r.out, "sudo inutilisable dans l'image") {
		t.Errorf("refus nommé attendu (err=%v) :\n%s", r.err, r.out)
	}
}

// (6) le faux sudo du harnais échoue comme PAM sans ligne shadow (c'est ce qui manquait) : trois états.
func TestFakeSudoRefusesUidWithoutShadowLine333(t *testing.T) {
	unixOnly(t)
	run := func(passwd, shadow string, withShadow bool) (int, string) {
		root := t.TempDir()
		etc := filepath.Join(root, "etc")
		_ = os.MkdirAll(etc, 0o755)
		_ = os.WriteFile(filepath.Join(etc, "passwd"), []byte(passwd), 0o644)
		if withShadow {
			_ = os.WriteFile(filepath.Join(etc, "shadow"), []byte(shadow), 0o640)
		}
		sh, err := exec.LookPath("sh")
		if err != nil {
			t.Skip("sh")
		}
		cmd := exec.Command(sh, "-c", bsFakeSudo(root, 2000))
		cmd.Env = os.Environ()
		out, err := cmd.CombinedOutput()
		rc := 0
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		}
		return rc, string(out)
	}
	pw := "root:x:0:0::/root:/bin/sh\ncl:x:2000:2000::/space:/bin/sh\n"
	if rc, out := run(pw, "root:*:1:0:99999:7:::\n", true); rc == 0 || !strings.Contains(out, "Account validation failure") {
		t.Errorf("uid sans ligne shadow : rc=%d %q (échec « Account validation failure » attendu)", rc, out)
	}
	if rc, out := run(pw, "root:*:1:0:99999:7:::\ncl:*:1:0:99999:7:::\n", true); rc != 0 {
		t.Errorf("uid avec ligne shadow : rc=%d %q", rc, out)
	}
	if rc, out := run(pw, "", false); rc != 0 {
		t.Errorf("image sans /etc/shadow : rc=%d %q (PAM ne l'exige pas)", rc, out)
	}
}

// Nom d'utilisateur avec « . » : la recherche de sa ligne shadow est littérale (le point n'est pas un joker : « axb » n'est pas « a.b »).
func TestShadowDotInNameIsLiteral333(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\na.b:x:2000:2000::/home/ab:/bin/sh\n")
		putEtc(t, b, "group", "root:x:0:\na.b:x:2000:\n")
		putShadow(t, b, "root:*:20000:0:99999:7:::\naxb:*:19000:0:99999:7:::\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	if l := shadowLine(r, "a.b"); l == "" || !shadowFmt.MatchString(l) {
		t.Errorf("ligne shadow de a.b absente (prise pour celle de axb ?) :\n%s", etcFile(r, "shadow"))
	}
	if !strings.Contains(etcFile(r, "shadow"), "axb:*:19000:0:99999:7:::") {
		t.Errorf("ligne de axb altérée :\n%s", etcFile(r, "shadow"))
	}
}
