package core

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-2 rév. 3 (#327 « #NEW-A », élargi par #330) — un conteneur CRÉÉ par une version antérieure du démarrage (label cl.boot ≠ 3 ; annotation k8s ≠ empreinte du
// script courant) est mis à niveau à l'ouverture : k8s patch du gabarit (script, label, allowPrivilegeEscalation: true), docker/podman recréation (volume et labels
// gardés) ; question [o/N] si une session existe, pas d'entrée = non (bandeau, rien ne change). Marqueurs lus au bon endroit pour cl.boot = 2 et 3 ; ancien chemin sans label.
// Contrat : user-backends.md §8 « Conteneur à définition antérieure » ; CHANGELOG [20261202] rév. 3.

func TestUserBootVersionIs3327(t *testing.T) {
	if userBootVersion != "6" {
		t.Errorf("userBootVersion = %q (6 : groupes Commun/Projet, #335)", userBootVersion)
	}
}

// Lecture des marqueurs : cl.boot ≥ 2 → dossier hors volume ; sans label → ancien chemin.
func TestMarkerPathByBootLabel327(t *testing.T) {
	for _, tc := range []struct {
		label string
		path  string
	}{{"2", markNew318}, {"3", markNew318}, {"", markOld318}} {
		b, a, _ := bootMarkDocker(t)
		if tc.label != "" {
			b.label(a, tc.label)
		}
		b.mark(a, tc.path+"/ready", "")
		if err := b.e.waitUserReady(t.Context(), a, io.Discard, 2*time.Second); err != nil {
			t.Errorf("label %q : marqueur lu à %s attendu : %v", tc.label, tc.path, err)
		}
		// un marqueur seulement à l'AUTRE endroit ne vaut pas « prêt »
		b2, a2, _ := bootMarkDocker(t)
		other := markOld318
		if tc.path == markOld318 {
			other = markNew318
		}
		if tc.label != "" {
			b2.label(a2, tc.label)
		}
		b2.mark(a2, other+"/ready", "")
		if tc.label != "" && b2.e.waitUserReady(t.Context(), a2, io.Discard, 2*time.Second) == nil {
			t.Errorf("label %q : prêt sur un marqueur de %s", tc.label, other)
		}
	}
}

// k8s arrêté d'une version antérieure : patch du gabarit — script courant, label cl.boot=6, allowPrivilegeEscalation: true — avant le démarrage ; à jour : rien.
func TestK8sStoppedUpgradePatchesSecurityContext327(t *testing.T) {
	e := k8sEngine281(t)
	uid, gid := e.B.runAs()
	want := bootHash(UserBootstrapScript(int(uid), int(gid)))
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	state := filepath.Join(bin, "state")
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + log + `"
case "$*" in
  *"get statefulset"*) cat "` + state + `" ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	obj := e.ObjectName("toto", "test")
	run := func(st string) string {
		_ = os.WriteFile(state, []byte(st), 0o644)
		_ = os.Remove(log)
		e.refreshUserBootstrap(obj, io.Discard)
		c, _ := os.ReadFile(log)
		return string(c)
	}
	calls := run("ancien|0")
	for _, w := range []string{"patch statefulset " + obj, want, `"cl.boot":"6"`, `"allowPrivilegeEscalation":true`} {
		if !strings.Contains(calls, w) {
			t.Errorf("« %s » absent du patch :\n%s", w, calls)
		}
	}
	if strings.Contains(calls, "gh-install-tried") {
		t.Error("le patch porte encore l'ancien script (gh-install-tried)")
	}
	if c := run(want + "|0"); strings.Contains(c, "patch") {
		t.Errorf("projet à jour patché :\n%s", c)
	}
}

// ── docker : flux d'ouverture ──────────────────────────────────────────────────────────────────────────────────────────

type upg327 struct {
	dir string
	e   Engine
	key []byte
	obj string
}

// upgDocker : faux docker à état (label cl.boot de l'objet, session tmux) ; « create » avec --label=cl.boot=N met le label à N.
func upgDocker(t *testing.T, label string, session bool) upg327 {
	t.Helper()
	unixOnly(t)
	e := Engine{rcBackend(t)}
	dir := t.TempDir()
	obj := e.ObjectName("cat", "p")
	_ = os.WriteFile(filepath.Join(dir, "label"), []byte(label), 0o644)
	if session {
		_ = os.WriteFile(filepath.Join(dir, "session"), nil, 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "ps.out"), []byte(obj+" cl.launcher=ng2 cl.user=github-9\n"), 0o644)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
D="` + dir + `"
echo "$*" >> "$D/calls.log"
mkdir -p "$D/files"; F="$D/files"
prev=""; prev2=""
for a in "$@"; do prev2="$prev"; prev="$a"; done
case "$1" in
  ps) cat "$D/ps.out" ;;
  inspect) case "$*" in *cl.boot*) cat "$D/label" ;; *) echo github-9 ;; esac ;;
  create) for a in "$@"; do case "$a" in --label=cl.boot=*) printf '%s' "${a#--label=cl.boot=}" > "$D/label" ;; esac; done; echo newid ;;
  exec)
    case "$*" in
      *"head -c"*) f="$F/$(basename "$prev2")"; [ -f "$f" ] && cat "$f" || exit 1 ;;
      *tee*) cat > "$F/$(basename "$prev")" ;;
      *has-session*) [ -f "$D/session" ] || exit 1 ;;
      *new-session*) : > "$D/session" ;;
      *) : ;;
    esac ;;
  *) : ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CL_CTR_SKIP_CLAUDE", "1")
	sp, _ := NewIdentity("github-9")
	key, err := sp.ApprovalKey()
	if err != nil {
		t.Fatal(err)
	}
	coCompanion372(t, dir, e)
	return upg327{dir: dir, e: e, key: key, obj: obj}
}

func (u upg327) open(t *testing.T, input string) (CtrOpen, string, string) {
	t.Helper()
	var out bytes.Buffer
	cio := CtrOpenIO{Out: &out, Start: func() []byte { return []byte(UserStartCommand("cat", "p")) }, Size: func() (int, int) { return 100, 30 }}
	if input != "<none>" {
		cio.In = bufio.NewReader(strings.NewReader(input))
	}
	o, err := u.e.OpenUserProject(u.key, "cat", "p", cio)
	if err != nil {
		t.Fatalf("ouverture : %v\n%s", err, out.String())
	}
	c, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	return o, string(c), out.String()
}

func changed(calls string) bool {
	for _, l := range strings.Split(calls, "\n") {
		for _, p := range []string{"create ", "rename ", "rm ", "stop "} {
			if strings.HasPrefix(l, p) {
				return true
			}
		}
	}
	return false
}

// Sans session : mise à niveau sans question — recréation (renommage de l'ancien, nouveau conteneur cl.boot=6, même volume, mêmes labels d'identité).
func TestDockerUpgradeWithoutSessionRecreates327(t *testing.T) {
	u := upgDocker(t, "2", false)
	_, calls, out := u.open(t, "<none>")
	if !strings.Contains(calls, "rename "+u.obj) {
		t.Errorf("ancien conteneur non renommé (recréation P27) :\n%s", calls)
	}
	var create string
	for _, l := range strings.Split(calls, "\n") {
		if strings.HasPrefix(l, "create ") {
			create = l
		}
	}
	for _, w := range []string{"--label=cl.boot=6", "--name=" + u.obj, "--mount=type=volume,src=vol,dst=/space", "--label=cl.user=github-9", "--label=cl.category=cat", "--label=cl.project=p"} {
		if !strings.Contains(create, w) {
			t.Errorf("« %s » absent du create :\n%s", w, create)
		}
	}
	if strings.Contains(create, "no-new-privileges") {
		t.Errorf("le conteneur recréé garde no-new-privileges : %s", create)
	}
	if !strings.Contains(out, "mise à niveau") {
		t.Errorf("ligne « conteneur créé par une version antérieure du démarrage : mise à niveau » absente :\n%s", out)
	}
	if strings.Contains(out, "[o/N]") {
		t.Errorf("question posée alors qu'aucune session n'existe :\n%s", out)
	}
}

// Avec session : la question [o/N] est posée ; pas d'entrée ou « n » → rien ne change, bandeau ; « o » → mise à niveau.
func TestDockerUpgradeWithSessionAsksFirst327(t *testing.T) {
	for name, input := range map[string]string{"pas d'entrée": "<none>", "réponse n": "n\n", "réponse vide": "\n", "autre réponse": "peut-être\n"} {
		t.Run(name, func(t *testing.T) {
			u := upgDocker(t, "2", true)
			o, calls, out := u.open(t, input)
			if changed(calls) {
				t.Errorf("le conteneur a été modifié sans accord :\n%s", calls)
			}
			if input != "<none>" && !strings.Contains(out, "[o/N]") {
				t.Errorf("question [o/N] absente :\n%s", out)
			}
			if !strings.Contains(strings.Join(o.Notices, "\n"), "gh absent") {
				t.Errorf("bandeau « gh absent… » attendu (Notices = %q)", o.Notices)
			}
		})
	}
	for _, yes := range []string{"o\n", "y\n"} {
		u := upgDocker(t, "2", true)
		_, calls, out := u.open(t, yes)
		if !strings.Contains(out, "[o/N]") || !strings.Contains(out, "mettre à niveau") {
			t.Errorf("question absente :\n%s", out)
		}
		if !strings.Contains(calls, "create ") || !strings.Contains(calls, "--label=cl.boot=6") {
			t.Errorf("réponse %q : recréation attendue :\n%s", strings.TrimSpace(yes), calls)
		}
	}
}

// Conteneur déjà à la définition courante : rien (ni question ni recréation).
func TestDockerCurrentDefinitionNotUpgraded327(t *testing.T) {
	u := upgDocker(t, userBootVersion, true)
	_, calls, out := u.open(t, "o\n")
	if changed(calls) || strings.Contains(out, "[o/N]") {
		t.Errorf("conteneur à jour modifié ou question posée :\n%s\n%s", calls, out)
	}
}
