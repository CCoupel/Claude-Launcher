package core

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// v7.1.1 LOT-1 (#317) — le refus du bootstrap n'est relu qu'APRÈS le dernier marqueur « cl-boot <horodatage> » du journal : un ancien refus
// suivi d'un démarrage réussi ne doit plus arrêter un conteneur sain. Journal sans marqueur → AUCUN refus rapporté. Contrat :
// contracts/user-backends.md §5 bis étape 0 ; CHANGELOG [20261202]. Tests `critical` : jamais d'arrêt d'un conteneur sain.

const (
	bootRefus317 = "Le stockage contient déjà des fichiers appartenant à un autre utilisateur (1000:1000) : le launcher ne change jamais le propriétaire. Pour le partager, déclare dans le backend run_as: {uid: 1000, gid: 1000}."
	bootMark317  = "cl-boot 2026-12-02T10:00:00Z"
)

// Unité (critical) : pickBootRefusal ne rend un refus que s'il suit le dernier marqueur.
func TestPickBootRefusalAfterLastMarker317(t *testing.T) {
	cases := []struct {
		name string
		log  string
		want bool // un refus est-il rapporté ?
	}{
		{"ancien refus puis démarrage réussi", bootRefus317 + "\n" + bootMark317 + "\nReading package lists...\n", false},
		{"refus après le marqueur", bootMark317 + "\nReading package lists...\n" + bootRefus317 + "\n", true},
		{"deux démarrages : refus du premier seulement", bootMark317 + "\n" + bootRefus317 + "\ncl-boot 2026-12-02T10:05:00Z\nok\n", false},
		{"deux démarrages : refus du second", bootMark317 + "\nok\ncl-boot 2026-12-02T10:05:00Z\n" + bootRefus317 + "\n", true},
		{"sans marqueur (conteneur d'avant la v7.1.1)", "bruit\n" + bootRefus317 + "\n", false},
		{"journal vide", "", false},
		{"marqueur seul", bootMark317 + "\n", false},
	}
	for _, c := range cases {
		got := pickBootRefusal(c.log)
		if c.want && !strings.Contains(got, "run_as: {uid: 1000, gid: 1000}") {
			t.Errorf("%s : refus attendu, obtenu %q", c.name, got)
		}
		if !c.want && got != "" {
			t.Errorf("%s : aucun refus attendu (conteneur sain), obtenu %q", c.name, got)
		}
	}
	// les autres préfixes de refus restent repris après le marqueur ; une ligne étrangère jamais
	if got := pickBootRefusal(bootMark317 + "\nidentité du traitement invalide (jamais root)\n"); got == "" {
		t.Error("« identité du traitement invalide » après le marqueur non repris")
	}
	if got := pickBootRefusal(bootMark317 + "\nsecret=hunter2\n"); got != "" {
		t.Errorf("ligne étrangère reprise : %q", got)
	}
}

// Le script écrit le marqueur sur la sortie d'erreur, avant tout refus possible (contrôles, chown, installation).
func TestBootstrapScriptWritesBootMarker317(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	i := strings.Index(s, "cl-boot")
	if i < 0 {
		t.Fatal("marqueur cl-boot absent du script du bootstrap")
	}
	line := s[i:]
	if j := strings.Index(line, "\n"); j >= 0 {
		line = line[:j]
	}
	if !strings.Contains(line, ">&2") {
		t.Errorf("le marqueur doit sortir sur la sortie d'erreur : %q", line)
	}
	for _, later := range []string{"chown", "find ", "apt-get", "Le stockage "} {
		if k := strings.Index(s, later); k >= 0 && k < i {
			t.Errorf("« %s » précède le marqueur cl-boot : un refus pourrait être attribué au démarrage précédent", later)
		}
	}
	// aucune valeur de l'utilisateur dans le marqueur (horodatage seulement)
	if strings.Contains(line, "$U") || strings.Contains(line, "$G") || strings.Contains(line, "$F") {
		t.Errorf("valeur du traitement dans le marqueur : %q", line)
	}
}

// ── faux docker : journal du conteneur (logs) ──────────────────────────────────────────────────────────────────────────

func bootLogsDocker(t *testing.T, logsOut string) (e Engine, calls func() string) {
	t.Helper()
	unixOnly(t)
	e = Engine{rcBackend(t)}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "logs.out"), []byte(logsOut), 0o644)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
case "$1" in
  logs) cat "` + dir + `/logs.out" ;;
  *) : ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e, func() string { b, _ := os.ReadFile(filepath.Join(dir, "calls.log")); return string(b) }
}

var tail50RE = regexp.MustCompile(`--tail[ =]50(\s|$)`)

// docker (critical) : « ancien refus puis démarrage réussi » → aucun refus, journal relu sur 50 lignes.
func TestBootstrapRefusalDockerStaleRefusalIgnored317(t *testing.T) {
	e, calls := bootLogsDocker(t, "Reading package lists...\n"+bootRefus317+"\n"+bootMark317+"\nReading package lists...\nok\n")
	if got := e.bootstrapRefusal("cl-x"); got != "" {
		t.Errorf("refus périmé rapporté sur un conteneur sain : %q", got)
	}
	if c := calls(); !tail50RE.MatchString(c) {
		t.Errorf("journal docker non lu avec --tail 50 :\n%s", c)
	}
}

func TestBootstrapRefusalDockerFreshRefusalReported317(t *testing.T) {
	e, _ := bootLogsDocker(t, bootMark317+"\n"+bootRefus317+"\n")
	if got := e.bootstrapRefusal("cl-x"); !strings.Contains(got, "run_as: {uid: 1000, gid: 1000}") {
		t.Errorf("refus du démarrage courant non rapporté : %q", got)
	}
}

func TestBootstrapRefusalDockerNoMarkerNoRefusal317(t *testing.T) {
	e, _ := bootLogsDocker(t, bootRefus317+"\n")
	if got := e.bootstrapRefusal("cl-x"); got != "" {
		t.Errorf("journal sans marqueur : aucun refus attendu, obtenu %q", got)
	}
}

// ── faux kubectl : journal courant / --previous ────────────────────────────────────────────────────────────────────────

func bootLogsKubectl(t *testing.T, cur, prev string) (e Engine, calls func() string) {
	t.Helper()
	env := s15Setup(t)
	sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-boot317"))
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("backend k8s : %v", err)
	}
	bin := filepath.Dir(env.log)
	_ = os.WriteFile(filepath.Join(bin, "cur.out"), []byte(cur), 0o644)
	_ = os.WriteFile(filepath.Join(bin, "prev.out"), []byte(prev), 0o644)
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + env.log + `"
case " $* " in
  *" logs "*)
    case " $* " in
      *" --previous "*) cat "` + filepath.Join(bin, "prev.out") + `" ;;
      *) cat "` + filepath.Join(bin, "cur.out") + `" ;;
    esac ;;
  *) echo "{}" ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return Engine{bs[0]}, env.calls
}

// kubectl (critical) : refus périmé dans le journal courant → aucun refus ; --tail=50 ; --previous non lu (journal courant non vide).
func TestBootstrapRefusalK8sStaleRefusalIgnored317(t *testing.T) {
	e, calls := bootLogsKubectl(t, bootRefus317+"\n"+bootMark317+"\nok\n", bootMark317+"\n"+bootRefus317+"\n")
	if got := e.bootstrapRefusal("cl-x"); got != "" {
		t.Errorf("refus périmé rapporté sur un pod sain : %q", got)
	}
	c := calls()
	if !strings.Contains(c, "--tail=50") {
		t.Errorf("journal kubectl non lu avec --tail=50 :\n%s", c)
	}
	if strings.Contains(c, "--previous") {
		t.Errorf("--previous lu alors que le journal courant n'est pas vide :\n%s", c)
	}
}

// k8s : journal courant vide (pod redémarré) → le journal --previous est lu, et le refus après son dernier marqueur rapporté.
func TestBootstrapRefusalK8sPreviousWhenCurrentEmpty317(t *testing.T) {
	e, calls := bootLogsKubectl(t, "", bootMark317+"\n"+bootRefus317+"\n")
	if got := e.bootstrapRefusal("cl-x"); !strings.Contains(got, "run_as: {uid: 1000, gid: 1000}") {
		t.Errorf("refus du journal précédent non rapporté : %q", got)
	}
	if !strings.Contains(calls(), "--previous") {
		t.Errorf("--previous non lu alors que le journal courant est vide :\n%s", calls())
	}
}

func TestBootstrapRefusalK8sNoMarkerNoRefusal317(t *testing.T) {
	e, _ := bootLogsKubectl(t, bootRefus317+"\n", "")
	if got := e.bootstrapRefusal("cl-x"); got != "" {
		t.Errorf("journal sans marqueur : aucun refus attendu, obtenu %q", got)
	}
}
