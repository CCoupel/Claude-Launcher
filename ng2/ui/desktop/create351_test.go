//go:build !windows

package desktop

// #351 (LOT-6.2) : `create` asynchrone pour TOUTES les sources (empty, template, git), espace admin — réponse immédiate {ok, job},
// newJob.steps (liste fermée, émise en entier dès le début), une création à la fois toutes sources confondues (code « busy »),
// refus d'arguments synchrones et sans job. Contrat : desktop-dispatch.md « v7.1.1 — LOT-6.2 », user-backends.md §5 bis.
// Faux git/claude/tmux isolés (fix215) : jamais de vrai projet. Les tests de l'ancienne forme synchrone (create214 : réponse {tab})
// sont remplacés par ceux-ci pour empty/template (CHANGELOG : BREAKING interne).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// jobMap351 : newJob de l'instantané, relu en JSON (les champs steps/source/tab/kept n'existent pas encore dans NewJob).
func jobMap351(t *testing.T, f *fix215) map[string]any {
	t.Helper()
	b, _ := json.Marshal(f.a.Snapshot())
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	j, _ := m["newJob"].(map[string]any)
	return j
}

func waitJob351(t *testing.T, f *fix215, state string) map[string]any {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		if j := jobMap351(t, f); j != nil && j["state"] == state {
			return j
		}
	}
	t.Fatalf("newJob n'atteint pas %q : %v", state, jobMap351(t, f))
	return nil
}

func stepNames351(t *testing.T, j map[string]any) []string {
	t.Helper()
	arr, _ := j["steps"].([]any)
	var out []string
	for _, x := range arr {
		m, _ := x.(map[string]any)
		out = append(out, m["name"].(string))
	}
	return out
}

func emptyArgs351(base, name string) map[string]any {
	return map[string]any{"base": base, "category": "TEST", "newCategory": true, "name": name, "source": "empty"}
}

// create empty : réponse immédiate {ok:true, job} (jamais {tab}) ; l'étape « préparation » puis « git init » sont annoncées dès le début ;
// le job finit « done » avec l'onglet ouvert (tab) et le dossier créé.
func TestCreateEmptyAsynchrone351(t *testing.T) {
	f := newFix215(t, "")
	v := f.create(t, emptyArgs351(f.base, "vide351"))
	id, _ := v["job"].(string)
	if v["ok"] != true || id == "" || v["tab"] != nil || v["path"] != nil {
		t.Fatalf("create empty = %v, attendu {ok:true, job} immédiat (aucun tab)", v)
	}
	j := jobMap351(t, f)
	if j == nil || j["id"] != id || j["source"] != "empty" {
		t.Fatalf("newJob = %v, attendu id=%s source=empty", j, id)
	}
	if names := stepNames351(t, j); len(names) < 2 || names[0] != "préparation" || names[len(names)-1] != "git init" {
		t.Errorf("étapes émises dès le début = %v, attendu préparation … git init", names)
	}
	done := waitJob351(t, f, "done")
	for _, x := range done["steps"].([]any) {
		if m := x.(map[string]any); m["state"] != "done" {
			t.Errorf("étape %v non terminée dans un job done", m)
		}
	}
	if tab, _ := done["tab"].(string); tab == "" {
		t.Errorf("job done sans onglet : %v", done)
	}
	if _, err := os.Stat(filepath.Join(f.base, "TEST", "vide351", ".git")); err != nil {
		t.Errorf("projet non initialisé : %v", err)
	}
}

// create template : même forme asynchrone, source annoncée « template ».
func TestCreateTemplateAsynchrone351(t *testing.T) {
	f := newFix215(t, "")
	a := emptyArgs351(f.base, "tpl351")
	a["source"] = "template"
	v := f.create(t, a)
	if v["ok"] != true || v["job"] == nil || v["tab"] != nil {
		t.Fatalf("create template = %v, attendu {ok:true, job}", v)
	}
	if j := jobMap351(t, f); j == nil || j["source"] != "template" {
		t.Errorf("newJob = %v, attendu source=template", j)
	}
	waitJob351(t, f, "done")
}

// Une création à la fois, toutes sources confondues : un clonage lent occupe la place ; empty et template sont refusés « busy ».
func TestCreateUneALaFoisToutesSources351(t *testing.T) {
	f := newFix215(t, "sleep 120")
	f.create(t, gitArgs215(f.base))
	id, _ := jobMap351(t, f)["id"].(string)
	for _, src := range []string{"empty", "template"} {
		a := emptyArgs351(f.base, "autre-"+src)
		a["source"] = src
		v := f.create(t, a)
		if v["ok"] != false || v["code"] != "busy" || !strings.Contains(v["msg"].(string), "création en cours") {
			t.Errorf("create %s pendant un clonage = %v, attendu {ok:false, code:busy, msg « création en cours… »}", src, v)
		}
	}
	if _, err := os.Stat(filepath.Join(f.base, "TEST", "autre-empty")); err == nil {
		t.Error("projet créé malgré le refus busy")
	}
	dispatchJSON(t, f.a, "createCancel", map[string]any{"job": id})
	waitJob351(t, f, "failed")
}

// Refus d'arguments : synchrones, inchangés ({ok:false, field, code, msg}), sans job ni newJob, quelle que soit la source.
func TestCreateRefusSynchronesSansJob351(t *testing.T) {
	f := newFix215(t, "")
	for _, src := range []string{"empty", "template"} {
		a := emptyArgs351(f.base, "mauvais/nom")
		a["source"] = src
		v := f.create(t, a)
		if v["ok"] != false || v["job"] != nil || v["msg"] == nil {
			t.Errorf("create %s nom invalide = %v, attendu un refus synchrone sans job", src, v)
		}
		if jobMap351(t, f) != nil {
			t.Errorf("newJob présent après un refus (%s)", src)
		}
	}
}

// createCancel valable pour toutes les sources : un job « empty » inconnu ou déjà terminé ne fait rien d'autre qu'un refus nommé, sans effet.
func TestCreateCancelJobTermineOuInconnu351(t *testing.T) {
	f := newFix215(t, "")
	if v := dispatchJSON(t, f.a, "createCancel", map[string]any{"job": "inconnu"}); v["ok"] != false {
		t.Errorf("createCancel inconnu = %v", v)
	}
	f.create(t, emptyArgs351(f.base, "fini351"))
	waitJob351(t, f, "done")
	dispatchJSON(t, f.a, "createCancel", map[string]any{"job": jobMap351(t, f)["id"]})
	if _, err := os.Stat(filepath.Join(f.base, "TEST", "fini351")); err != nil {
		t.Errorf("annuler un job terminé a supprimé le projet : %v", err)
	}
}

// settle351 : une réponse de create. Forme asynchrone {ok, job} (#351) → attend la fin du job et rend {tab} (ou {ok:false, msg} s'il a échoué) ;
// forme synchrone {tab} ou refus → rendue telle quelle. Les tests antérieurs à #351 (create214/215) restent valables dans les deux formes.
func settle351(t *testing.T, a *App, v map[string]any) map[string]any {
	t.Helper()
	if v == nil || v["job"] == nil {
		return v
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		b, _ := json.Marshal(a.Snapshot())
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		j, _ := m["newJob"].(map[string]any)
		if j == nil || j["id"] != v["job"] {
			continue
		}
		switch j["state"] {
		case "done":
			return map[string]any{"ok": true, "tab": j["tab"], "path": j["path"], "job": v["job"]}
		case "failed":
			return map[string]any{"ok": false, "msg": j["msg"], "job": v["job"]}
		}
	}
	t.Fatalf("le job %v n'atteint ni done ni failed", v["job"])
	return nil
}
