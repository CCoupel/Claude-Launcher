package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// GATE LOT-3.2 (conformité) : l'arbre et le formulaire d'un utilisateur ont les MÊMES formes que ceux de l'admin.

func TestArbreConformeAdmin275(t *testing.T) {
	u := ub257Start(t)
	up275Docker(t, u.dir)
	sp, _ := core.NewIdentity("github-1111")
	_ = sp.Ensure()
	_ = os.WriteFile(sp.BackendsPath(), []byte("backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v1\n  d2:\n    type: docker\n    host: tcp://93.184.216.35:2376\n    volume: v2\n"), 0o600)
	call := func(m string, a any) map[string]any {
		t.Helper()
		_, res, e := u.call(t, "alice", m, a)
		if e != "" {
			t.Fatalf("%s : %s", m, e)
		}
		return res
	}
	for _, x := range [][3]string{{"d1", "alpha", "p1"}, {"d2", "alpha", "p2"}, {"d1", "beta", "p1"}} {
		if r := call("create", map[string]any{"backend": x[0], "category": x[1], "name": x[2]}); r["ok"] != true {
			t.Fatalf("create %v : %v", x, r)
		}
	}
	// Après « create » (job done), le projet est encore OUVERT en tâche de fond (remise à niveau du démarrage : le conteneur peut être retiré puis recréé quelques instants) : l'arbre n'a sa
	// forme finale qu'une fois ces opérations finies. Attente sur la CONDITION (3 projets, forme attendue), jamais un délai fixe ; plafond large, échec avec la dernière forme vue.
	shape := func() ([]any, string) {
		rs := call("init", map[string]any{})["state"].(map[string]any)["rows"].([]any)
		var ks []string
		for _, r := range rs {
			ks = append(ks, r.(map[string]any)["kind"].(string))
		}
		return rs, strings.Join(ks, ",")
	}
	rows, got := shape()
	for end := time.Now().Add(2 * time.Minute); got != "root,cat,project,project,cat,project" && time.Now().Before(end); rows, got = shape() {
		time.Sleep(200 * time.Millisecond)
	}
	var kinds, paths []string
	for _, r := range rows {
		m := r.(map[string]any)
		kinds = append(kinds, m["kind"].(string))
		paths = append(paths, m["path"].(string))
		if m["kind"] == "project" {
			if m["backend"] == nil || m["dot"] == nil || m["depth"] != float64(1) || m["key"] == nil {
				t.Errorf("projet sans attribut backend / dot / depth 1 / key : %v", m)
			}
		}
		if m["kind"] == "cat" && m["depth"] != nil && m["depth"] != float64(0) {
			t.Errorf("catégorie à depth %v", m["depth"])
		}
	}
	// racine, alpha, 2 projets, beta, 1 projet — jamais un niveau backend ; « alpha » réunit les projets des DEUX backends
	if got := strings.Join(kinds, ","); got != "root,cat,project,project,cat,project" {
		st, _ := os.ReadFile(filepath.Join(u.dir, "state"))
		t.Errorf("forme de l'arbre : %s (%v)\nÉTAT DU FAUX DOCKER :\n%s\nAPPELS :\n%s", got, paths, st, brief275(u.calls()))
	}
	for _, p := range paths {
		if p == "d1" || p == "d2" {
			t.Errorf("niveau backend dans l'arbre : %v", paths)
		}
	}
	// newInfo : mêmes clés que celles de l'admin (actions.go newInfo) + maxProjects/count
	ni := call("newInfo", map[string]any{})
	var keys []string
	for k := range ni {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, want := range []string{"roots", "bases", "default", "auth", "template", "exec", "images", "labels", "backends", "backend"} {
		if _, ok := ni[want]; !ok {
			t.Errorf("newInfo sans « %s » (clés : %v)", want, keys)
		}
	}
	if !reflect.DeepEqual(ni["backends"], []any{"d1", "d2"}) || ni["backend"] != "d1" || ni["default"] != userRootPath || ni["exec"] != float64(1) {
		t.Errorf("newInfo : %v", ni)
	}
	if b, _ := ni["bases"].([]any); len(b) != 1 || b[0].(map[string]any)["path"] != userRootPath || b[0].(map[string]any)["missing"] != false {
		t.Errorf("bases : %v", ni["bases"])
	}
	pb := call("projectBases", map[string]any{})
	if pb["default"] != userRootPath || pb["bases"] == nil {
		t.Errorf("projectBases : %v", pb)
	}
	wantCats := []any{map[string]any{"path": "alpha", "projects": float64(2)}, map[string]any{"path": "beta", "projects": float64(1)}}
	cats := call("projectCategories", map[string]any{"base": userRootPath})
	for end := time.Now().Add(2 * time.Minute); !reflect.DeepEqual(cats["categories"], wantCats) && time.Now().Before(end); cats = call("projectCategories", map[string]any{"base": userRootPath}) {
		time.Sleep(200 * time.Millisecond)
	}
	if !reflect.DeepEqual(cats["categories"], wantCats) {
		t.Errorf("projectCategories : %v", cats)
	}
	if c := call("projectCategories", map[string]any{"base": userRootPath, "backend": "d2"}); !reflect.DeepEqual(c["categories"], []any{map[string]any{"path": "alpha", "projects": float64(1)}}) {
		t.Errorf("catégories de d2 : %v", c)
	}
	if r := call("categoryCreate", map[string]any{"base": userRootPath, "category": "alpha"}); r["ok"] != true || r["existed"] != true || r["path"] != "alpha" {
		t.Errorf("categoryCreate existante : %v", r)
	}
	if r := call("categoryCreate", map[string]any{"base": userRootPath, "category": "nouveau"}); r["ok"] != true || r["existed"] != false {
		t.Errorf("categoryCreate neuve : %v", r)
	}
	if r := call("categoryCreate", map[string]any{"base": userRootPath, "category": "../x"}); r["ok"] != false || r["field"] != "category" {
		t.Errorf("categoryCreate invalide : %v", r)
	}
	if r := call("categoryCreate", map[string]any{"base": "/etc", "category": "x"}); r["ok"] != false || r["field"] != "base" {
		t.Errorf("base étrangère : %v", r)
	}
	u.scanLeaks(t)
	if b, err := os.ReadFile(filepath.Join(u.dir, "trace.log")); err == nil && os.Getenv("ARBRE275_TRACE") != "" {
		_ = os.WriteFile(os.Getenv("ARBRE275_TRACE"), b, 0o644)
	}
}

// Socles de l'utilisateur : « Défauts » (images:, defaults:{backend,image}) par configApply ; newInfo et create n'admettent que sa liste.
func TestSoclesUtilisateur275(t *testing.T) {
	u := ub257Start(t)
	up275Docker(t, u.dir)
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	call := func(m string, a any) map[string]any {
		t.Helper()
		_, res, e := u.call(t, "alice", m, a)
		if e != "" {
			t.Fatalf("%s : %s", m, e)
		}
		return res
	}
	if r := call("create", map[string]any{"backend": "d", "category": "c", "name": "p0", "image": "docker.io/library/alpine:3"}); r["ok"] != false || r["field"] != "image" || r["code"] != "forbidden" {
		t.Errorf("image hors liste : %v", r)
	}
	mt := call("configModel", map[string]any{"kind": "backends.yaml"})["mtime"]
	r := call("configApply", map[string]any{"kind": "backends.yaml", "mtime": mt, "changes": []any{
		map[string]any{"op": "set", "at": []string{"images"}, "value": []string{"docker.io/library/alpine:3", "ghcr.io/me/base:1"}},
		map[string]any{"op": "set", "at": []string{"defaults", "image"}, "value": "ghcr.io/me/base:1"},
		map[string]any{"op": "set", "at": []string{"defaults", "backend"}, "value": "d"}}})
	if r["saved"] != true {
		t.Fatalf("Défauts : %v", r)
	}
	ni := call("newInfo", map[string]any{})
	ims, _ := ni["images"].([]any)
	if len(ims) != 3 || ims[0] != "docker.io/library/alpine:3" || ni["exec"] != float64(2) || ni["backend"] != "d" || len(ni["labels"].([]any)) != 3 {
		t.Errorf("newInfo après Défauts : %v", ni)
	}
	if r := call("create", map[string]any{"backend": "d", "category": "c", "name": "p1", "image": "docker.io/library/alpine:3"}); r["ok"] != true {
		t.Errorf("image de la liste : %v", r)
	}
	// R1 : une rubrique d'admin dans le même fichier reste refusée
	mt = call("configModel", map[string]any{"kind": "backends.yaml"})["mtime"]
	r = call("configApply", map[string]any{"kind": "backends.yaml", "mtime": mt, "changes": []any{map[string]any{"op": "set", "at": []string{"defaults", "browser_paths"}, "value": []any{}}}})
	if r["saved"] == true {
		t.Errorf("browser_paths enregistré : %v", r)
	}
	u.scanLeaks(t)
}

// Parité admin : un projet porte un env.yaml avec son image (écrit à la création) ; sans fichier, projectApply le crée avec l'image courante du projet.
func TestEnvYamlImageCourante275(t *testing.T) {
	u := ut4StartWith(t, `      *"test -d"*) echo absent ;;`) // le dossier du projet n'existe pas encore
	u.twoBackends(t, "github-1111", "d")
	if r := u.mk(t, "alice", "d", "cat", "proj"); r["ok"] == false {
		t.Fatalf("create : %v", r)
	}
	b, _ := os.ReadFile(u.files + "/env.json")
	if !strings.Contains(string(b), `"image": "`+core.UserDefaultImage()+`"`) {
		t.Errorf("env.yaml non écrit à la création : %q", b)
	}
	_ = os.Remove(u.files + "/env.json")
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": "d/cat/proj"})
	if strings.Contains(fmt.Sprint(ps["problems"]), "image » manquante") {
		t.Errorf("« image manquante » affiché pour un projet sans env.yaml : %v", ps["problems"])
	}
	ap := u.do(t, "alice", "projectApply", map[string]any{"path": "d/cat/proj", "changes": []any{map[string]any{"op": "set", "at": []string{"setup"}, "value": []string{"echo a"}}}})
	if ap["ok"] != true {
		t.Fatalf("projectApply sans env.yaml : %v", ap)
	}
	b, _ = os.ReadFile(u.files + "/env.json")
	if !strings.Contains(string(b), `"image": "`+core.UserDefaultImage()+`"`) || !strings.Contains(string(b), "echo a") {
		t.Errorf("env.yaml créé : %q", b)
	}
}

// brief275 : une ligne courte par appel docker (les scripts multi-lignes passés à `create` sont tronqués).
func brief275(calls string) string {
	var out []string
	for _, l := range strings.Split(calls, "\n") {
		if strings.HasPrefix(l, "create ") || strings.HasPrefix(l, "rm ") || strings.HasPrefix(l, "stop ") || strings.HasPrefix(l, "start ") || strings.HasPrefix(l, "ps ") {
			if len(l) > 110 {
				l = l[:110]
			}
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
