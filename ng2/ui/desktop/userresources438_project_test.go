package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #438 (v8.2.4, LOT-3), test-writer — projectSettings / projectApply / userResourcesInfo sur une instance utilisateur (faux docker à état, helpers de userprojects275_dev_test.go).
// Contrat : user-resources.md §4.2, §9 ; refus nommé de run_as ; « ↺ » (valeur vide) retire la valeur propre.

func ur438Project(t *testing.T) (u *ub257, call func(string, any) map[string]any) {
	t.Helper()
	u = ub257Start(t)
	up275Docker(t, u.dir)
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	ub257Companion(t, u.dir, "github-1111")
	call = func(m string, args any) map[string]any {
		t.Helper()
		_, res, e := u.call(t, "alice", m, args)
		if e != "" {
			t.Fatalf("%s : %s", m, e)
		}
		return res
	}
	if r := call("create", map[string]any{"backend": "d", "category": "cat", "name": "proj"}); r["ok"] != true {
		t.Fatalf("create : %v", r)
	}
	return u, call
}

func strsOf438(v any) []string {
	var out []string
	if l, ok := v.([]any); ok {
		for _, x := range l {
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

func contains438(l []string, w string) bool {
	for _, x := range l {
		if x == w {
			return true
		}
	}
	return false
}

// uid jamais par projet (P2) : refus nommé, rien n'est écrit ; l'uid est rendu en lecture seule avec son origine.
func TestUR438ProjectApplyRefuseRunAs(t *testing.T) {
	_, call := ur438Project(t)
	set := call("projectSettings", map[string]any{"path": "d/cat/proj"})
	opts, _ := set["options"].(map[string]any)
	ra, _ := opts["runAs"].(map[string]any)
	if ra == nil || ra["uid"] == nil || ra["gid"] == nil || ra["from"] == nil {
		t.Fatalf("runAs {uid, gid, from} attendu en lecture seule : %v", opts)
	}
	if _, has := opts["runAsDefault"]; has {
		t.Error("runAsDefault doit être retiré (contrat §9)")
	}
	for _, a := range []map[string]any{
		{"runAs": map[string]any{"uid": "1500", "gid": "1500"}},
		{"runAs": map[string]any{"uid": "1500"}},
	} {
		r := call("projectApply", map[string]any{"path": "d/cat/proj", "options": a})
		if r["ok"] == true {
			t.Errorf("l'uid par projet est accepté (%v) : %v", a, r)
			continue
		}
		if !strings.Contains(fmt.Sprint(r), "forbidden") && !strings.Contains(fmt.Sprint(r), "Mes paramètres") {
			t.Errorf("refus non nommé : %v", r)
		}
	}
}

// Valeur propre : écrite par projectApply (override), vidée par « ↺ » (valeur vide) ; la valeur héritée est rendue (inherited).
func TestUR438ProjectApplyEcritEtRetireRes(t *testing.T) {
	_, call := ur438Project(t)
	ov := func() []string {
		set := call("projectSettings", map[string]any{"path": "d/cat/proj"})
		o, _ := set["options"].(map[string]any)
		if o["inherited"] == nil {
			t.Errorf("inherited absent : %v", o)
		}
		return strsOf438(o["override"])
	}
	if got := ov(); len(got) != 0 {
		t.Fatalf("un projet neuf hérite de tout : override = %v", got)
	}
	if r := call("projectApply", map[string]any{"path": "d/cat/proj", "options": map[string]any{"values": map[string]any{"memory": "2g"}}}); r["ok"] != true {
		t.Fatalf("valeur propre refusée : %v", r)
	}
	if got := ov(); !contains438(got, "memory") {
		t.Errorf("mémoire propre au projet attendue dans override : %v", got)
	}
	if r := call("projectApply", map[string]any{"path": "d/cat/proj", "options": map[string]any{"values": map[string]any{"memory": ""}}}); r["ok"] != true {
		t.Fatalf("« ↺ » refusé : %v", r)
	}
	if got := ov(); contains438(got, "memory") {
		t.Errorf("valeur vidée : le projet doit hériter, override = %v", got)
	}
	// valeur invalide : refus nommé par champ, rien d'écrit
	bad := call("projectApply", map[string]any{"path": "d/cat/proj", "dryRun": true, "options": map[string]any{"values": map[string]any{"memory": "huge"}}})
	if bad["ok"] != false || !strings.Contains(fmt.Sprint(bad["problems"]), "container.memory") {
		t.Errorf("refus nommé attendu : %v", bad)
	}
}

// userResourcesInfo : le projet à valeur propre est listé (overriding), la forme du contrat §9 est respectée.
func TestUR438UserResourcesInfoProjetsEtSources(t *testing.T) {
	_, call := ur438Project(t)
	if r := call("projectApply", map[string]any{"path": "d/cat/proj", "options": map[string]any{"values": map[string]any{"memory": "2g"}}}); r["ok"] != true {
		t.Fatalf("valeur propre : %v", r)
	}
	info := call("userResourcesInfo", map[string]any{})
	bs, _ := info["backends"].([]any)
	if len(bs) == 0 {
		t.Fatalf("aucun backend : %v", info)
	}
	b, _ := bs[0].(map[string]any)
	for _, k := range []string{"name", "kind", "effective", "runAs", "projects", "override", "running", "overriding"} {
		if _, ok := b[k]; !ok {
			t.Errorf("champ %q absent du backend (§9) : %v", k, b)
		}
	}
	// « overriding » vient de l'état rangé par le compagnon (state.json), absent du faux docker : seule la forme est vérifiée ici, le contenu l'est en QUALIF.
	if _, ok := b["overriding"].([]any); !ok {
		t.Errorf("overriding doit être une liste : %v", b["overriding"])
	}
	if info["runAsLocked"] != nil {
		t.Errorf("runAsLocked réservé à local-admin : %v", info["runAsLocked"])
	}
}

// Interface (node) : notice « ⟳ à redémarrer », bandeaux, validation locale de l'uid, détection du changement d'uid (settings.js et app.js RÉELS).
func TestClientRessourcesUid438(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "ur438_ui.js"), filepath.Join(wd, "frontend", "settings.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}
