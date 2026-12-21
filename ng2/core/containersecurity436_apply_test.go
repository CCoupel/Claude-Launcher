package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// #436 — prise en compte au démarrage d'un projet ARRÊTÉ (contracts/container-security.md §7.2-§7.3), moteur simulé (faux kubectl / docker sur le PATH).
//
// API requise (proposée à dev-backend, à ajuster ICI seulement) :
//
//	func (e Engine) applyUserSecurity(cat, name, obj string, running bool, log io.Writer) error
//
// running = vrai : AUCUNE commande modifiante, nil, rien écrit dans log (P2 : ni patch, ni recréation, ni notice). Empreinte cl.sec de l'objet (absente = base) égale à celle du
// profil effectif : rien. k8s différente : un « kubectl patch statefulset <obj> » posant TOUS les champs (capabilities.add entier, seccompProfile, AppArmor, cl.sec ; AppArmor
// RuntimeDefault = retrait par null explicite). docker/podman différente : recréation (rename, create avec le nouvel argv et le label cl.sec, start, rm de l'ancien ; retour arrière sur échec).
// Patch ou recréation en échec : erreur non nil.

type csFake struct {
	dir, log string
}

func (f csFake) calls() string { b, _ := os.ReadFile(f.log); return string(b) }

// csFakeKubectl : faux kubectl ; « get statefulset -o jsonpath=… » est évalué pour {…cl\.sec}, {.spec.replicas} (les autres champs rendent vide) ; « patch » échoue si le fichier « failpatch » existe.
func csFakeKubectl(t *testing.T, sec, replicas string, failPatch bool) csFake {
	t.Helper()
	unixOnly(t)
	dir := t.TempDir()
	f := csFake{dir: dir, log: filepath.Join(dir, "calls.log")}
	_ = os.WriteFile(filepath.Join(dir, "sec"), []byte(sec), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "replicas"), []byte(replicas), 0o644)
	if failPatch {
		_ = os.WriteFile(filepath.Join(dir, "failpatch"), nil, 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "seccomp"), []byte("RuntimeDefault"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "caps"), []byte(`["CHOWN","DAC_OVERRIDE","FOWNER","SETUID","SETGID"]`), 0o644)
	script := `#!/bin/sh
D="` + dir + `"
echo "ARGV: $*" >> "$D/calls.log"
case "$*" in
  *"get statefulset"*)
    SEC=$(cat "$D/sec"); REP=$(cat "$D/replicas"); SCC=$(cat "$D/seccomp"); CAPS=$(cat "$D/caps")
    case "$*" in
      *jsonpath=*)
        jp=$(printf '%s' "$*" | sed 's/.*jsonpath=//')
        printf '%s' "$jp" | sed -e 's/{[^}]*seccompProfile\.type}/'"$SCC"'/g' -e 's/{[^}]*capabilities\.add}/'"$CAPS"'/g' -e 's/{[^}]*cl\\\.sec}/'"$SEC"'/g' -e 's/{\.metadata\.resourceVersion}/7/g' -e 's/{\.spec\.replicas}/'"$REP"'/g' -e 's/{[^}]*}//g'
        ;;
      *)
        printf '{"metadata":{"annotations":{"cl.sec":"%s"}},"spec":{"replicas":%s,"template":{"metadata":{"annotations":{"cl.sec":"%s"}}}}}' "$SEC" "${REP:-0}" "$SEC"
        ;;
    esac ;;
  *" patch statefulset "*)
    [ -f "$D/failpatch" ] && { echo "denied" >&2; exit 1; }
    for a; do P="$a"; done
    printf '%s' "$P" | sed -n 's/.*"cl\.sec":"\([0-9a-f]*\)".*/\1/p' | head -1 > "$D/sec"
    printf '%s' "$P" | sed -n 's/.*"seccompProfile":{"type":"\([A-Za-z]*\)".*/\1/p' > "$D/seccomp"
    printf '%s' "$P" | sed -n 's/.*"capabilities":{"add":\(\[[^]]*\]\).*/\1/p' > "$D/caps" ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

// csFakeDocker : faux docker ; « inspect » répond selon le format demandé (cl.sec, cl.user, image, état) ; « create » échoue si « failcreate » existe.
func csFakeDocker(t *testing.T, sec string, failCreate bool) csFake {
	t.Helper()
	unixOnly(t)
	dir := t.TempDir()
	f := csFake{dir: dir, log: filepath.Join(dir, "calls.log")}
	_ = os.WriteFile(filepath.Join(dir, "sec"), []byte(sec), 0o644)
	if failCreate {
		_ = os.WriteFile(filepath.Join(dir, "failcreate"), nil, 0o644)
	}
	script := `#!/bin/sh
D="` + dir + `"
[ "$1" = "-H" ] && shift 2
[ "$1" = "--url" ] && shift 2
echo "ARGV: $*" >> "$D/calls.log"
case "$1" in
  inspect)
    case "$*" in
      *cl.sec*) cat "$D/sec" ;;
      *cl.user*) echo ` + e2UID + ` ;;
      *Config.Image*) echo docker.io/library/debian:12 ;;
      *State.Running*) if [ -f "$D/runningfail" ]; then exit 1; elif [ -f "$D/running" ]; then echo true; else echo false; fi ;;
      *) echo ;;
    esac ;;
  create) [ -f "$D/failcreate" ] && { echo "boom" >&2; exit 1; } ;;
esac
exit 0
`
	for _, bin := range []string{"docker", "podman"} {
		if err := os.WriteFile(filepath.Join(dir, bin), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

func csModifying(calls string) []string {
	var out []string
	for _, l := range strings.Split(calls, "\n") {
		for _, v := range []string{" patch ", " scale ", " delete ", " rename ", " create ", " start ", " stop ", " rm ", " apply ", " replace "} {
			if strings.Contains(" "+strings.TrimPrefix(l, "ARGV: ")+" ", v) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

func csPatches(calls string) []string {
	var out []string
	for _, l := range strings.Split(calls, "\n") {
		if strings.Contains(l, "patch statefulset") {
			out = append(out, l)
		}
	}
	return out
}

func TestCS436K8sPriseEnCompte(t *testing.T) {
	buildahFile := csFile(csBuildahP, nil)
	cases := []struct {
		name     string
		file     []byte
		sec      string // cl.sec de l'objet (vide : absente = base)
		replicas string
		running  bool
		patch    bool
		check    func(t *testing.T, patch string)
	}{
		{name: "arrêté et périmé (objet sans cl.sec, profil buildah) : patch", file: buildahFile, sec: "", replicas: "0", patch: true, check: func(t *testing.T, p string) {
			for _, w := range append(csWant(csBuildah), "Unconfined", csFinger(csBuildahP), "seccompProfile", "capabilities") {
				if !strings.Contains(p, w) {
					t.Errorf("le patch ne pose pas %q (tous les champs, §7.2) : %s", w, p)
				}
			}
			if !strings.Contains(p, "appArmorProfile") && !strings.Contains(strings.ToLower(p), "container.apparmor.security.beta.kubernetes.io/main") {
				t.Errorf("le patch ne pose pas AppArmor : %s", p)
			}
			if strings.Contains(p, `"privileged":true`) {
				t.Errorf("privileged dans le patch : %s", p)
			}
		}},
		{name: "arrêté et périmé (autre profil) : patch", file: buildahFile, sec: csFinger(csP([]string{"KILL"}, "RuntimeDefault", "RuntimeDefault")), replicas: "0", patch: true},
		{name: "en marche : rien (P2, ni patch ni notice)", file: buildahFile, sec: "", replicas: "1", running: true, patch: false},
		{name: "arrêté et à jour : rien", file: buildahFile, sec: csFinger(csBuildahP), replicas: "0", patch: false},
		{name: "objet sans cl.sec et profil base : rien (migration)", file: nil, sec: "", replicas: "0", patch: false},
		{name: "objet sans cl.sec et fichier à la base : rien (migration)", file: csFile(csBaseP, nil), sec: "", replicas: "0", patch: false},
		{name: "retrait des droits : patch qui remet la base (AppArmor retiré par null)", file: nil, sec: csFinger(csBuildahP), replicas: "0", patch: true, check: func(t *testing.T, p string) {
			if strings.Contains(p, "SYS_ADMIN") || !strings.Contains(p, "RuntimeDefault") {
				t.Errorf("le patch doit remettre la base : %s", p)
			}
			if !strings.Contains(p, "null") {
				t.Errorf("AppArmor / annotation retiré sans null explicite : %s", p)
			}
		}},
	}
	for _, c := range cases {
		e := Engine{csK8s(t, c.file)}
		f := csFakeKubectl(t, c.sec, c.replicas, false)
		var out bytes.Buffer
		obj := e.ObjectName("toto", "test")
		if err := e.applyUserSecurity("toto", "test", obj, c.running, &out); err != nil {
			t.Errorf("%s : erreur %v", c.name, err)
		}
		ps := csPatches(f.calls())
		if c.patch != (len(ps) > 0) {
			t.Errorf("%s : patch=%v, attendu %v\n%s", c.name, len(ps) > 0, c.patch, f.calls())
			continue
		}
		if len(ps) > 1 {
			t.Errorf("%s : %d patchs (un seul attendu)", c.name, len(ps))
		}
		if !c.patch {
			if m := csModifying(f.calls()); len(m) > 0 {
				t.Errorf("%s : commande modifiante : %v", c.name, m)
			}
		}
		if c.running && out.Len() != 0 {
			t.Errorf("%s : notice écrite pour un projet en marche (P2) : %q", c.name, out.String())
		}
		if c.check != nil && len(ps) > 0 {
			c.check(t, ps[0])
		}
	}
}

// Patch refusé : le projet ne doit pas démarrer (erreur nommée), jamais d'échec silencieux (§7.2).
func TestCS436K8sPatchRefuse(t *testing.T) {
	e := Engine{csK8s(t, csFile(csBuildahP, nil))}
	csFakeKubectl(t, "", "0", true)
	var out bytes.Buffer
	if err := e.applyUserSecurity("toto", "test", e.ObjectName("toto", "test"), false, &out); err == nil {
		t.Error("patch refusé mais aucune erreur : le projet démarrerait avec d'anciens droits sans le dire")
	}
}

func TestCS436DockerPriseEnCompte(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		file := csFile(csBuildahP, nil)
		// arrêté et périmé : recréation avec le nouvel argv
		e := Engine{csDocker(t, typ, file)}
		f := csFakeDocker(t, "", false)
		obj := e.ObjectName("toto", "test")
		var out bytes.Buffer
		if err := e.applyUserSecurity("toto", "test", obj, false, &out); err != nil {
			t.Fatalf("%s : %v\n%s", typ, err, f.calls())
		}
		calls := f.calls()
		for _, w := range []string{" rename " + obj, " create ", "--cap-add=SYS_ADMIN", "--cap-add=SETPCAP", "--label=cl.sec=" + csFinger(csBuildahP), "--security-opt=seccomp=unconfined", " start " + obj, " rm "} {
			if !strings.Contains(calls, w) {
				t.Errorf("%s : %q absent des appels :\n%s", typ, w, calls)
			}
		}
		if strings.Contains(calls, " stop ") {
			t.Errorf("%s : arrêt d'un projet déjà arrêté", typ)
		}
		if strings.Contains(calls, "rm -v") || strings.Contains(calls, "--volumes") {
			t.Errorf("%s : le volume ne doit jamais être touché", typ)
		}
		// en marche : rien (P2)
		e = Engine{csDocker(t, typ, file)}
		f = csFakeDocker(t, "", false)
		out.Reset()
		if err := e.applyUserSecurity("toto", "test", obj, true, &out); err != nil {
			t.Errorf("%s en marche : %v", typ, err)
		}
		if m := csModifying(f.calls()); len(m) > 0 || out.Len() != 0 {
			t.Errorf("%s en marche : commandes %v, notice %q (rien attendu, P2)", typ, m, out.String())
		}
		// à jour : rien
		e = Engine{csDocker(t, typ, file)}
		f = csFakeDocker(t, csFinger(csBuildahP), false)
		if err := e.applyUserSecurity("toto", "test", obj, false, &out); err != nil || len(csModifying(f.calls())) > 0 {
			t.Errorf("%s à jour : %v %v", typ, err, csModifying(f.calls()))
		}
		// objet sans cl.sec + base : rien (migration)
		e = Engine{csDocker(t, typ, nil)}
		f = csFakeDocker(t, "", false)
		if err := e.applyUserSecurity("toto", "test", obj, false, &out); err != nil || len(csModifying(f.calls())) > 0 {
			t.Errorf("%s migration : %v %v", typ, err, csModifying(f.calls()))
		}
		// création en échec : retour arrière (l'ancien reprend son nom), erreur
		e = Engine{csDocker(t, typ, file)}
		f = csFakeDocker(t, "", true)
		if err := e.applyUserSecurity("toto", "test", obj, false, &out); err == nil {
			t.Errorf("%s : échec de création sans erreur", typ)
		}
		c := f.calls()
		if !strings.Contains(c, " rename ") || strings.Count(c, " rename ") < 2 {
			t.Errorf("%s : pas de retour arrière (rename de l'ancien attendu) :\n%s", typ, c)
		}
	}
}

// F1 : état illisible (get/inspect en échec) : démarrage refusé, nommément, jamais un « return nil » silencieux.
func TestCS436EtatIllisibleRefuse(t *testing.T) {
	secRetryDelay = 0
	defer func() { secRetryDelay = 300 * time.Millisecond }()
	unixOnly(t)
	dir := t.TempDir()
	bad := "#!/bin/sh\nexit 1\n"
	for _, b := range []string{"kubectl", "docker", "podman"} {
		_ = os.WriteFile(filepath.Join(dir, b), []byte(bad), 0o755)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var audited []AuditEntry
	for _, mk := range []func() Engine{func() Engine { return Engine{csK8s(t, csFile(csBuildahP, nil))} }, func() Engine { return Engine{csDocker(t, "docker", csFile(csBuildahP, nil))} }} {
		e := mk() // l'installation de l'environnement de test réinitialise l'écrivain d'audit : le poser après
		SetContainerSecurityAudit(func(a AuditEntry) { audited = append(audited, a) })
		defer SetContainerSecurityAudit(nil)
		var out bytes.Buffer
		err := e.applyUserSecurity("toto", "test", e.ObjectName("toto", "test"), false, &out)
		if !errors.Is(err, ErrSecUnverifiable) || !strings.Contains(err.Error(), "non vérifiables") {
			t.Errorf("état illisible : %v (refus nommé attendu)", err)
		}
	}
	if len(audited) != 2 || audited[0].OK || audited[0].Extra["action"] != "unreadable" {
		t.Errorf("audit attendu pour l'état illisible : %+v", audited)
	}
}

// F2 k8s : le patch porte la resourceVersion lue avec « arrêté » ; un projet démarré entre-temps n'est pas touché.
func TestCS436K8sPreconditionEtDemarrageConcurrent(t *testing.T) {
	e := Engine{csK8s(t, csFile(csBuildahP, nil))}
	f := csFakeKubectl(t, "", "0", false)
	var out bytes.Buffer
	if err := e.applyUserSecurity("toto", "test", e.ObjectName("toto", "test"), false, &out); err != nil {
		t.Fatal(err)
	}
	if ps := csPatches(f.calls()); len(ps) != 1 || !strings.Contains(ps[0], `"resourceVersion":"7"`) {
		t.Errorf("patch sans précondition resourceVersion : %v", ps)
	}
}

// F2 docker/podman : conteneur en marche à la relecture sous recreateBusy : ni renommage ni création.
func TestCS436DockerDemarreEntreTemps(t *testing.T) {
	e := Engine{csDocker(t, "docker", csFile(csBuildahP, nil))}
	f := csFakeDocker(t, "", false)
	_ = os.WriteFile(filepath.Join(f.dir, "running"), nil, 0o644)
	var out bytes.Buffer
	if err := e.applyUserSecurity("toto", "test", e.ObjectName("toto", "test"), false, &out); err != nil {
		t.Errorf("projet en marche à la relecture : pas d'erreur attendue (P2) : %v", err)
	}
	if m := csModifying(f.calls()); len(m) > 0 {
		t.Errorf("commande modifiante sur un conteneur en marche : %v", m)
	}
}

// F3 : le libellé d'étape ne porte ni C1 (CSI 0x9b, OSC 0x9d) ni caractère invisible/bidi.
func TestCS436LabelSansC1NiInvisibles(t *testing.T) {
	for _, st := range []Step{{Obj: true, Name: "a\u009b31mb\u009dc‮d​e"}, {Str: "\n  x\u009b31my⁦z"}} {
		l := st.Label()
		for _, r := range l {
			if (r >= 0x80 && r <= 0x9f) || invisibleRune(r) || r < 0x20 {
				t.Errorf("caractère %U conservé dans %q", r, l)
			}
		}
	}
}

// F4 : aucun « echo » dont l'argument commence par une variable, ni qui porte une variable de texte d'étape (lab, txt, m, sline), quelle que soit la forme (dash interprète les « \ »).
// Les messages fixes qui citent un nom déjà validé par liste de caractères ($w, $n, $PM…) ne sont pas concernés.
func TestCS436ScriptSansEchoVariable(t *testing.T) {
	re := regexp.MustCompile(`\becho\s+(-[a-zA-Z]+\s+)*("?\$|[^;&|>\n]*\$\{?(lab|txt|m|sline|stext)\b)`)
	for _, sc := range []struct{ n, s string }{{"UserEnvPhases", UserEnvPhases}, {"head", userEnvPhasesHead}, {"bootstrap", UserBootstrapScript(2000, 2000)}} {
		for _, l := range strings.Split(sc.s, "\n") {
			// exemptions : num() (valeurs numériques) et les entrées passwd/group/shadow (uid, gid et nom déjà validés), jamais un texte d'étape
			if exempt := strings.Contains(l, "num() {") || strings.Contains(l, `:x:`) || strings.Contains(l, `:*:20000`); !exempt && re.MatchString(l) {
				t.Errorf("%s : echo sur texte variable : %s", sc.n, strings.TrimSpace(l))
			}
		}
	}
}

// F2 k8s : replicas ≠ 0 à la relecture : aucun patch (P2).
func TestCS436K8sDemarreEntreTempsAucunPatch(t *testing.T) {
	e := Engine{csK8s(t, csFile(csBuildahP, nil))}
	f := csFakeKubectl(t, "", "1", false)
	var out bytes.Buffer
	if err := e.applyUserSecurity("toto", "test", e.ObjectName("toto", "test"), false, &out); err != nil {
		t.Fatal(err)
	}
	if ps := csPatches(f.calls()); len(ps) != 0 {
		t.Errorf("patch sur un projet en marche : %v", ps)
	}
}

// F2 docker : l'inspect de relecture échoue : la recréation est abandonnée (aucune commande modifiante).
func TestCS436DockerRelectureIllisibleAbandonne(t *testing.T) {
	e := Engine{csDocker(t, "docker", csFile(csBuildahP, nil))}
	f := csFakeDocker(t, "", false)
	_ = os.WriteFile(filepath.Join(f.dir, "runningfail"), nil, 0o644)
	var out bytes.Buffer
	if err := e.applyUserSecurity("toto", "test", e.ObjectName("toto", "test"), false, &out); err == nil {
		t.Error("relecture illisible : une erreur est attendue")
	}
	if m := csModifying(f.calls()); len(m) > 0 {
		t.Errorf("commande modifiante malgré l'état illisible : %v", m)
	}
}

// F1, chemin ensureUser : l'état du projet existant est illisible (deux fois) : démarrage refusé, nommément, rien de modifiant.
func TestCS436EnsureUserEtatIllisible(t *testing.T) {
	old := secRetryDelay
	secRetryDelay = 0
	defer func() { secRetryDelay = old }()
	e := Engine{csDocker(t, "docker", nil)}
	obj := e.ObjectName("toto", "test")
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
D="` + dir + `"
[ "$1" = "-H" ] && shift 2
[ "$1" = "--url" ] && shift 2
echo "ARGV: $*" >> "$D/calls.log"
case "$1" in
  ps) echo "` + obj + ` cl.launcher=ng2,cl.user=` + e.B.uid + `" ;;
  inspect)
    case "$*" in
      *cl.user*) echo ` + e.B.uid + ` ;;
      *State.Running*) exit 1 ;;
      *) echo ;;
    esac ;;
esac
exit 0
`
	for _, bin := range []string{"docker", "podman"} {
		if err := os.WriteFile(filepath.Join(dir, bin), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out bytes.Buffer
	_, err := e.ensureUser("/space/PROJETS/toto/test", EnvSpec{}, &out)
	if !errors.Is(err, ErrSecUnverifiable) {
		t.Fatalf("ensureUser : %v (ErrSecUnverifiable attendu)\n%s", err, out.String())
	}
	b, _ := os.ReadFile(log)
	if m := csModifying(string(b)); len(m) > 0 {
		t.Errorf("commande modifiante : %v", m)
	}
}
