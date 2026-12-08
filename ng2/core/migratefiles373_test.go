package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LOT-2.3 (#363-c) — MigrateFilesMode : nettoyage UNIQUE, idempotent et NON destructif des restes du mode « fichiers » de v7.1.1 (contracts/project-delete.md, user-backends.md).
// Faux kubectl à état (aucun cluster) : le journal des appels dit ce qui a été demandé.

type mig373 struct {
	e     Engine
	log   string
	state string
	acts  []MigrationAction
}

// newMig373 : projets k8s factices {nom → (replicas, ready, variable CL_START_MODE présente)} ; session : code de sortie de `tmux has-session` (1 = absente, 0 = présente, 2 = illisible).
func newMig373(t *testing.T, session int, pods map[string][3]any) *mig373 {
	t.Helper()
	unixOnly(t)
	probe := k8sEngine281(t)
	uid, bname := probe.B.uid, probe.B.Name
	state := t.TempDir()
	var items []string
	for name, p := range pods {
		env := ""
		if p[2].(bool) {
			env = `{"name":"CL_START_MODE","value":"files"}`
			_ = os.WriteFile(filepath.Join(state, "var-"+UserObjName(uid, "cat", name)), nil, 0o644)
		}
		items = append(items, `{"metadata":{"name":"`+UserObjName(uid, "cat", name)+`","labels":{"cl.launcher":"ng2","cl.user":"`+uid+`","cl.project":"`+name+`","cl.category":"cat","cl.backend":"`+bname+`"},"annotations":{}},`+
			`"spec":{"replicas":`+itoa373(p[0].(int))+`,"template":{"spec":{"containers":[{"name":"main","env":[`+env+`]}]}}},"status":{"readyReplicas":`+itoa373(p[1].(int))+`}}`)
	}
	jf := filepath.Join(state, "sts.json")
	_ = os.WriteFile(jf, []byte(`{"items":[`+strings.Join(items, ",")+`]}`), 0o644)
	body := `S="` + state + `"
obj=""; for a in "$@"; do case "$a" in cl-*) obj="$a";; esac; done
case "$*" in
  *"get statefulsets -l"*) cat "$S/sts.json" ;;
  *"jsonpath={range"*) [ -e "$S/var-$obj" ] && echo CL_START_MODE ;;
  *"get statefulset"*CL_START_MODE*) [ -e "$S/var-$obj" ] && printf files ;;
  *patch*) echo "$*" | grep -q 'replicas' && : > "$S/closed-$obj"; rm -f "$S/var-$obj" ;;
  *scale*) : > "$S/closed-$obj" ;;
  *"sh -c"*has-session*) [ ` + itoa373(session) + ` = 1 ] && echo ABSENT || echo PRESENT ;;
  *has-session*) exit ` + itoa373(session) + ` ;;
esac`
	e, log := kubeFake340(t, body)
	return &mig373{e: e, log: log, state: state}
}

func itoa373(n int) string { return string(rune('0' + n)) }

func (m *mig373) run(t *testing.T) {
	t.Helper()
	old := filesCloseRetryDelay
	filesCloseRetryDelay = 0
	defer func() { filesCloseRetryDelay = old }()
	m.acts = nil
	m.e.MigrateFilesMode(context.Background(), func(a MigrationAction) { m.acts = append(m.acts, a) })
}

func (m *mig373) calls() string { b, _ := os.ReadFile(m.log); return string(b) }

func (m *mig373) obj(name string) string { return UserObjName(m.e.B.uid, "cat", name) }

func (m *mig373) closed(name string) bool {
	_, err := os.Stat(filepath.Join(m.state, "closed-"+m.obj(name)))
	return err == nil
}

func noDestructive373(t *testing.T, calls string) {
	t.Helper()
	for _, l := range strings.Split(calls, "\n") {
		for _, bad := range []string{" delete ", " rm ", "find ", "-delete", "pvc", "persistentvolume", "rmdir"} {
			if strings.Contains(" "+l+" ", bad) {
				t.Errorf("la migration ne supprime ni ne vide rien : %s", l)
			}
		}
	}
}

func TestMigrateFilesModePodEnModeFichiersRefermeEtIdempotent(t *testing.T) {
	m := newMig373(t, 1, map[string][3]any{"ouvert": {1, 1, false}, "orphelin": {1, 1, true}})
	m.run(t)
	if len(m.acts) != 1 || m.acts[0].Object != m.obj("orphelin") || m.acts[0].Action != "stop" {
		t.Fatalf("une seule action « stop » sur le pod en mode fichiers attendue : %+v\n%s", m.acts, m.calls())
	}
	if m.acts[0].UID != m.e.B.uid || m.acts[0].Backend != m.e.B.Name {
		t.Errorf("action sans identité (audit) : %+v", m.acts[0])
	}
	if !m.closed("orphelin") || m.closed("ouvert") {
		t.Errorf("orphelin refermé=%v, ouvert refermé=%v (jamais le projet ouvert)", m.closed("orphelin"), m.closed("ouvert"))
	}
	noDestructive373(t, m.calls())
	// 2e passe : le gabarit est nettoyé, plus aucune action (et le découvreur ne voit plus de mode fichiers)
	_ = os.WriteFile(filepath.Join(m.state, "sts.json"), []byte(strings.ReplaceAll(strings.ReplaceAll(readFile373(t, filepath.Join(m.state, "sts.json")), `"replicas":1`, `"replicas":0`), `{"name":"CL_START_MODE","value":"files"}`, ``)), 0o644)
	m.run(t)
	if len(m.acts) != 0 {
		t.Errorf("2e passe : aucune action attendue (idempotent) : %+v", m.acts)
	}
}

func readFile373(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMigrateFilesModeSessionPresenteOuIllisibleRienNeBouge(t *testing.T) {
	for name, code := range map[string]int{"session présente": 0, "état illisible": 2} {
		m := newMig373(t, code, map[string][3]any{"orphelin": {1, 1, true}})
		m.run(t)
		if len(m.acts) != 0 || m.closed("orphelin") {
			t.Errorf("%s : rien ne devait être touché : %+v\n%s", name, m.acts, m.calls())
		}
		for _, l := range strings.Split(m.calls(), "\n") {
			if strings.Contains(l, "patch") || strings.Contains(l, "scale") {
				t.Errorf("%s : modification malgré le doute : %s", name, l)
			}
		}
	}
}

func TestMigrateFilesModeGabaritDunPodEnMarcheJamaisPatche(t *testing.T) {
	// ouvert (phase ready) avec une variable restée dans le gabarit mais pas « files » en cours : pod en marche, jamais patché (le patch le redémarrerait)
	m := newMig373(t, 1, map[string][3]any{"ouvert": {1, 1, false}})
	m.run(t)
	for _, l := range strings.Split(m.calls(), "\n") {
		if strings.Contains(l, "patch") || strings.Contains(l, "scale") {
			t.Errorf("projet ouvert modifié : %s", l)
		}
	}
	if len(m.acts) != 0 {
		t.Errorf("aucune action sur un projet ouvert : %+v", m.acts)
	}
}

func TestMigrateFilesModeProjetFermeAvecVariableRestanteGabaritNettoye(t *testing.T) {
	m := newMig373(t, 1, map[string][3]any{"ferme": {0, 0, true}})
	m.run(t)
	if len(m.acts) != 1 || m.acts[0].Action != "template" || m.acts[0].Object != m.obj("ferme") {
		t.Fatalf("action « template » attendue : %+v\n%s", m.acts, m.calls())
	}
	if _, err := os.Stat(filepath.Join(m.state, "var-"+m.obj("ferme"))); !os.IsNotExist(err) {
		t.Error("CL_START_MODE doit être retirée du gabarit")
	}
	noDestructive373(t, m.calls())
}
