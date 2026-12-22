package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #436 — PodSecurity du namespace k8s (contracts/container-security.md §7.4, CS7) : message nommé, évènement FailedCreate, contrôle préalable « non vérifiable » jamais un refus.

func TestCS436PSAAdmits(t *testing.T) {
	for _, c := range []struct {
		enforce, need string
		ok            bool
	}{
		{"privileged", "privileged", true}, {"privileged", "baseline", true}, {"baseline", "baseline", true}, {"baseline", "privileged", false},
		{"restricted", "baseline", false}, {"restricted", "privileged", false}, {"", "privileged", false},
	} {
		if got := PSAAdmits(c.enforce, c.need); got != c.ok {
			t.Errorf("PSAAdmits(%q, %q) = %v, attendu %v", c.enforce, c.need, got, c.ok)
		}
	}
}

func TestCS436MessageRefusPSA(t *testing.T) {
	m := PSARefusalMessage("claude-qualif", "baseline", csBuildahSec())
	for _, w := range []string{"claude-qualif", "baseline", "privileged", "SYS_ADMIN", "seccomp Unconfined", "kubectl label namespace claude-qualif pod-security.kubernetes.io/enforce=privileged --overwrite", "Comptes"} {
		if !strings.Contains(m, w) {
			t.Errorf("le message nommé ne contient pas %q : %s", w, m)
		}
	}
}

func csBuildahSec() SecProfile { return SecPresets()[1].Profile }

func csEvents(msg, ts string) string {
	return `{"items":[{"message":"` + msg + `","lastTimestamp":"` + ts + `"}]}`
}

const csPSAMsg = `create Pod x-0 in StatefulSet x failed error: pods \"x-0\" is forbidden: violates PodSecurity \"baseline:latest\": non-default capabilities (container \"main\" must not include \"SYS_ADMIN\")`

// FailedCreate PodSecurity daté d'après le démarrage : message nommé ; évènement ancien ou autre cause ou lecture impossible : "" (jamais de refus sur un doute).
func TestCS436EvenementFailedCreate(t *testing.T) {
	unixOnly(t)
	now := time.Now().UTC()
	cases := []struct {
		name   string
		events string
		fail   bool
		want   bool
	}{
		{"évènement PSA récent", csEvents(csPSAMsg, now.Format(time.RFC3339)), false, true},
		{"évènement PSA d'une tentative précédente", csEvents(csPSAMsg, now.Add(-time.Hour).Format(time.RFC3339)), false, false},
		{"autre cause", csEvents(`create Pod failed: quota exceeded`, now.Format(time.RFC3339)), false, false},
		{"aucun évènement", `{"items":[]}`, false, false},
		{"droit « events list » absent", "", true, false},
	}
	for _, c := range cases {
		b := csK8s(t, csFile(csBuildahP, nil))
		e := Engine{b}
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "events.json"), []byte(c.events), 0o644)
		failLine := ":"
		if c.fail {
			failLine = `echo "forbidden" >&2; exit 1`
		}
		script := "#!/bin/sh\ncase \"$*\" in *\"get events\"*) " + failLine + "; cat \"" + dir + "/events.json\" ;; esac\nexit 0\n"
		if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		got := e.psaRefusalSince(context.Background(), "cl-x", now.Add(-30*time.Second))
		if (got != "") != c.want {
			t.Errorf("%s : message %q, attendu refus=%v", c.name, got, c.want)
		}
		if c.want && (!strings.Contains(got, "privileged") || !strings.Contains(got, "baseline") || !strings.Contains(got, b.Namespace)) {
			t.Errorf("%s : message non nommé : %q", c.name, got)
		}
	}
}

// Contrôle préalable (backendTest) : avertissement nommé si le namespace est en dessous du niveau requis ; « non vérifiable » (jamais un refus) si le label ou le droit manque.
func TestCS436EtapePSADeBackendTest(t *testing.T) {
	unixOnly(t)
	for _, c := range []struct {
		name    string
		file    []byte
		label   string
		fail    bool
		warn    bool
		contain string
	}{
		{"baseline + buildah : avertissement nommé", csFile(csBuildahP, nil), "baseline", false, true, "privileged"},
		{"privileged + buildah : conforme", csFile(csBuildahP, nil), "privileged", false, false, ""},
		{"baseline + base : conforme", nil, "baseline", false, false, ""},
		{"label absent : non vérifiable", csFile(csBuildahP, nil), "", false, true, "non vérifiable"},
		{"droit absent : non vérifiable", csFile(csBuildahP, nil), "", true, true, "non vérifiable"},
	} {
		b := csK8s(t, c.file)
		dir := t.TempDir()
		fail := ":"
		if c.fail {
			fail = `echo forbidden >&2; exit 1`
		}
		script := "#!/bin/sh\ncase \"$*\" in *\"get namespace\"*) " + fail + "; printf '%s' '" + c.label + "' ;; esac\nexit 0\n"
		if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		st := psaStep(b)
		if st.Warn != c.warn {
			t.Errorf("%s : Warn=%v (%q), attendu %v", c.name, st.Warn, st.Detail, c.warn)
		}
		if c.contain != "" && !strings.Contains(st.Detail, c.contain) {
			t.Errorf("%s : détail %q sans %q", c.name, st.Detail, c.contain)
		}
		if st.Label != "" && strings.Contains(strings.ToLower(st.Detail), "refus") && c.fail {
			t.Errorf("%s : droit absent présenté comme un refus : %q", c.name, st.Detail)
		}
	}
}
