//go:build tdd309

// Tests #309 en attente de l'API de dev-backend (ProjectFail, ClassifyFail, FailLabel, SetUserFail, ClearUserFail) : `go test -tags tdd309 ./core` ; le tag est retiré quand l'API existe (le package
// ne doit pas cesser de compiler pour les autres tests pendant le TDD).

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-3 (#309) — cause d'un arrêt sur échec d'environnement : champ `fail: {kind, msg, at}` de l'état du projet, rangé SUR LE BACKEND (k8s : annotation cl.meta ; docker/podman :
// state.json). Contrat : user-backends.md §6 [NEW #309] ; maquette M1 B. kind ∈ {tools, storage, privs, timeout, other} ; msg filtré, 300 caractères au plus ; effacé par une ouverture
// réussie ; conservé après F5 raté et redémarrage du launcher ; jamais d'écriture inutile.

func TestFailParsedAndBounded309(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	m := ProjectMeta{Branch: "main", Seen: at, Team: []string{}, Fail: &ProjectFail{Kind: "tools", Msg: "outils manquants dans le conteneur : tmux git", At: at}}
	s, err := BuildClMeta(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, `"fail":{"kind":"tools","msg":"outils manquants dans le conteneur : tmux git","at":"2026-12-02T10:00:00Z"}`) {
		t.Errorf("forme du champ fail : %s", s)
	}
	back, err := ParseProjectState([]byte(s))
	if err != nil || back.Fail == nil || back.Fail.Kind != "tools" || !back.Fail.At.Equal(at) || back.Branch != "main" {
		t.Fatalf("aller-retour : %+v %v", back, err)
	}
	// ancien état (sans fail) : lu, Fail nil — aucune migration
	old, err := ParseProjectState([]byte(`{"branch":"main","dirty":false,"ahead":0,"behind":0,"head":"abc","tpl":"","team":[],"seen":"2026-12-01T00:00:00Z"}`))
	if err != nil || old.Fail != nil {
		t.Errorf("état sans fail : %+v %v", old, err)
	}
	// sans cause, la clé n'est pas écrite
	if s2, _ := BuildClMeta(ProjectMeta{Branch: "main", Seen: at}); strings.Contains(s2, `"fail"`) {
		t.Errorf("clé fail écrite sans cause : %s", s2)
	}
}

func TestFailRefusedWhenUnreliable309(t *testing.T) {
	long := strings.Repeat("é", 301) // 301 caractères
	for name, raw := range map[string]string{
		"kind inconnu":    `{"fail":{"kind":"rm -rf","msg":"x","at":"2026-12-02T10:00:00Z"}}`,
		"kind vide":       `{"fail":{"kind":"","msg":"x","at":"2026-12-02T10:00:00Z"}}`,
		"msg 301 car.":    `{"fail":{"kind":"tools","msg":"` + long + `","at":"2026-12-02T10:00:00Z"}}`,
		"msg avec balise": `{"fail":{"kind":"tools","msg":"<script>alert(1)</script>","at":"2026-12-02T10:00:00Z"}}`,
		"msg avec retour": `{"fail":{"kind":"tools","msg":"a\nb","at":"2026-12-02T10:00:00Z"}}`,
		"clé inconnue":    `{"fail":{"kind":"tools","msg":"x","at":"2026-12-02T10:00:00Z","cmd":"x"}}`,
		"fail non objet":  `{"fail":"oui"}`,
		"at illisible":    `{"fail":{"kind":"tools","msg":"x","at":"hier"}}`,
	} {
		if m, err := ParseProjectState([]byte(raw)); err == nil && m.Fail != nil {
			t.Errorf("%s : accepté : %+v", name, m.Fail)
		}
	}
	// 300 caractères exactement : accepté
	ok := strings.Repeat("é", 300)
	if m, err := ParseProjectState([]byte(`{"fail":{"kind":"other","msg":"` + ok + `","at":"2026-12-02T10:00:00Z"}}`)); err != nil || m.Fail == nil {
		t.Errorf("300 caractères refusés : %v", err)
	}
	// le tout reste dans 4 Kio (300 caractères multi-octets inclus)
	big := ProjectMeta{Fail: &ProjectFail{Kind: "other", Msg: ok, At: time.Now()}}
	if s, err := BuildClMeta(big); err != nil || len(s) > 4096 {
		t.Errorf("état de %d octets : %v", len(s), err)
	}
}

func TestClassifyFailAndLabels309(t *testing.T) {
	for msg, kind := range map[string]string{
		"outils manquants dans le conteneur : tmux git — installation échouée (dépôts de la distribution injoignables ?) ; rouvre-le pour réessayer": "tools",
		"gh n'est pas disponible dans les dépôts de l'image alpine : le projet ne peut pas s'ouvrir sans gh":                                         "tools",
		"Le stockage n'est pas accessible en écriture à l'utilisateur 2000:2000 : lance chown -R 2000:2000 /x":                                       "storage",
		"Le stockage contient déjà des fichiers appartenant à un autre utilisateur (1000:1000) : déclare run_as":                                     "storage",
		"le conteneur n'est pas prêt (démarrage trop long) : voir ses journaux sur ton backend":                                                      "timeout",
		"abandon des privilèges impossible (setpriv)":                                                                                                "privs",
		"quelque chose d'imprévu": "other",
		"":                        "other",
	} {
		if got := ClassifyFail(msg); got != kind {
			t.Errorf("ClassifyFail(%q) = %q, attendu %q", msg, got, kind)
		}
	}
	for kind, label := range map[string]string{"tools": "outils manquants", "storage": "stockage refusé", "privs": "privilèges", "timeout": "démarrage trop long", "other": "échec du démarrage", "inconnu": "échec du démarrage"} {
		if got := FailLabel(kind); got != label {
			t.Errorf("FailLabel(%q) = %q, attendu %q", kind, got, label)
		}
	}
}

// ── backend k8s : écriture sans pod (patch de l'annotation cl.meta) ───────────────────────────────────────────────────

type failK8s struct {
	dir string
	e   Engine
	obj string
}

// fakeKubectlMeta : faux kubectl à état — « get … cl.meta » rend le contenu du fichier meta ; « patch » met à jour ce fichier avec l'annotation cl.meta du patch (appel journalisé).
func fakeKubectlMeta(t *testing.T, initial string) failK8s {
	t.Helper()
	unixOnly(t)
	e := k8sEngine281(t)
	dir := t.TempDir()
	obj := e.ObjectName("cat", "p")
	_ = os.WriteFile(filepath.Join(dir, "meta"), []byte(initial), 0o644)
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + dir + `/calls.log"
case "$*" in
  *"get statefulset"*labels*user*) printf '%s' "` + e.B.uid + `" ;;
  *"get statefulset"*annotations*meta*) cat "` + dir + `/meta" ;;
  *"patch statefulset"*) for a in "$@"; do case "$a" in '{"metadata"'*) printf '%s' "$a" > "` + dir + `/patch.json" ;; esac; done ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return failK8s{dir: dir, e: e, obj: obj}
}

func (f failK8s) patched(t *testing.T) (ProjectMeta, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, "patch.json"))
	if err != nil {
		return ProjectMeta{}, false
	}
	var p struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("patch illisible : %v\n%s", err, b)
	}
	m, err := ParseProjectState([]byte(p.Metadata.Annotations["cl.meta"]))
	if err != nil {
		t.Fatalf("cl.meta écrit illisible : %v\n%s", err, b)
	}
	return m, true
}

const meta309 = `{"branch":"main","dirty":true,"ahead":1,"behind":0,"head":"abc1234","tpl":"v5.16.1","team":["leader"],"seen":"2026-12-01T09:00:00Z","color":"22"}`

// écrite : la cause est ajoutée à l'état existant sans rien perdre (branche, couleur…), par patch d'annotation (pas d'exec, pas de pod).
func TestSetUserFailK8sKeepsState309(t *testing.T) {
	f := fakeKubectlMeta(t, meta309)
	at := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	if err := f.e.SetUserFail("cat", "p", ProjectFail{Kind: "tools", Msg: "outils manquants dans le conteneur : tmux", At: at}); err != nil {
		t.Fatal(err)
	}
	m, ok := f.patched(t)
	if !ok {
		t.Fatal("aucun patch de cl.meta")
	}
	if m.Fail == nil || m.Fail.Kind != "tools" || !strings.Contains(m.Fail.Msg, "tmux") || !m.Fail.At.Equal(at) {
		t.Errorf("cause : %+v", m.Fail)
	}
	if m.Branch != "main" || m.Head != "abc1234" || m.Color != "22" || !m.Dirty || len(m.Team) != 1 {
		t.Errorf("état existant perdu : %+v", m)
	}
	calls, _ := os.ReadFile(filepath.Join(f.dir, "calls.log"))
	if strings.Contains(string(calls), "exec") {
		t.Errorf("exec vers le pod pour poser la cause :\n%s", calls)
	}
}

// un nouvel échec REMPLACE la cause précédente ; un message trop long est tronqué à 300 caractères (jamais refusé) ; un kind inconnu devient « other ».
func TestSetUserFailReplacesAndBounds309(t *testing.T) {
	prev := `{"branch":"main","team":[],"seen":"2026-12-01T09:00:00Z","fail":{"kind":"storage","msg":"ancien","at":"2026-12-01T10:00:00Z"}}`
	f := fakeKubectlMeta(t, prev)
	long := strings.Repeat("x", 500)
	if err := f.e.SetUserFail("cat", "p", ProjectFail{Kind: "n'importe quoi", Msg: long, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m, ok := f.patched(t)
	if !ok || m.Fail == nil {
		t.Fatal("pas de patch")
	}
	if m.Fail.Kind != "other" || len([]rune(m.Fail.Msg)) > 300 || strings.Contains(m.Fail.Msg, "ancien") {
		t.Errorf("remplacement : kind=%q msg=%d car.", m.Fail.Kind, len([]rune(m.Fail.Msg)))
	}
}

// effacée par l'ouverture réussie ; l'état hors cause est conservé ; SANS cause : aucune écriture (pas de patch à chaque ouverture).
func TestClearUserFailK8s309(t *testing.T) {
	f := fakeKubectlMeta(t, `{"branch":"main","team":[],"seen":"2026-12-01T09:00:00Z","color":"22","fail":{"kind":"tools","msg":"x","at":"2026-12-01T10:00:00Z"}}`)
	if err := f.e.ClearUserFail("cat", "p"); err != nil {
		t.Fatal(err)
	}
	m, ok := f.patched(t)
	if !ok || m.Fail != nil || m.Branch != "main" || m.Color != "22" {
		t.Errorf("effacement : %+v (patché=%v)", m, ok)
	}
	g := fakeKubectlMeta(t, meta309)
	if err := g.e.ClearUserFail("cat", "p"); err != nil {
		t.Fatal(err)
	}
	if _, wrote := g.patched(t); wrote {
		t.Error("patch écrit alors qu'il n'y a aucune cause à effacer")
	}
}

// la cause survit à un changement de réglage d'affichage (écriture de l'état par un autre chemin : couleur) — conservée tant qu'aucune ouverture n'a réussi.
func TestFailSurvivesDisplayChange309(t *testing.T) {
	f := fakeKubectlMeta(t, `{"branch":"main","team":[],"seen":"2026-12-01T09:00:00Z","fail":{"kind":"timeout","msg":"démarrage trop long","at":"2026-12-01T10:00:00Z"}}`)
	c := "33"
	if err := f.e.SetUserDisplay("cat", "p", &c, nil, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	m, ok := f.patched(t)
	if !ok || m.Fail == nil || m.Fail.Kind != "timeout" || m.Color != "33" {
		t.Errorf("la cause a été perdue par un changement de couleur : %+v", m)
	}
}
