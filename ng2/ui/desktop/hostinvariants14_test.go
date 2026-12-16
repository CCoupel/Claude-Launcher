//go:build !windows

package desktop

// #299 / audit de couverture 1.4b : invariants de l'ancienne pile projet natif, vérifiés sur l'INSTANCE du poste (projet « host/<cat>/<nom> »).
// Mêmes assertions que les tests supprimés (envedit216, envguard216, move216, projectmove216, projsettings_contract, tree362, usergate353).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

const hostEnv14 = "# commentaire à garder\nimage: docker.io/library/debian:12\npackages:\n  - ripgrep\n"

type hostFix struct {
	a   *App
	id  string
	dir string
	r   *recorder
}

// hostFix14 : projet du poste host/TEST/alpha avec un env.yaml, App native (fenêtre) servie par l'instance de l'identité.
func hostFix14(t *testing.T) *hostFix {
	t.Helper()
	root := base214(t)
	dir := filepath.Join(root, "TEST", "alpha")
	if err := os.MkdirAll(filepath.Join(dir, ".claude-launcher"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.EnvPath(dir), []byte(hostEnv14), 0o644); err != nil {
		t.Fatal(err)
	}
	oldWait := closeWait // le faux claude ne sort pas sur /exit : l'arrêt forcé n'attend pas les 30 s de la production
	closeWait = 3 * time.Second
	t.Cleanup(func() { closeWait = oldWait })
	f := &hostFix{id: id214("TEST", "alpha"), dir: dir, r: &recorder{}}
	f.a = newApp(t, f.r.emit)
	t.Cleanup(func() { f.a.Stop() })
	setOwner216(t, "", "")
	return f
}

// call : appel de la fenêtre ; une erreur de transport/refus est rendue dans {"error": …} (jamais un Fatal : le refus est l'assertion).
func (f *hostFix) call(method string, args map[string]any) map[string]any {
	b, _ := json.Marshal(args)
	v, err := f.a.Dispatch(method, b)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	bb, _ := json.Marshal(v)
	var m map[string]any
	if json.Unmarshal(bb, &m) != nil {
		return map[string]any{"value": v}
	}
	return m
}

func (f *hostFix) open(t *testing.T) {
	t.Helper()
	fakeClaudeSession214(t)
	if r := f.call("open", map[string]any{"path": f.id}); r["error"] != nil || r["ok"] == false {
		t.Fatalf("open : %v", r)
	}
	// l'ouverture finit en tâche de fond : fermer avant que la session existe la laisserait naître après la fermeture
	f.r.wait(t, 30*time.Second, "projet prêt", isTerm(f.id, "status", func(e map[string]any) bool { return e["state"] == "ready" }))
}

func (f *hostFix) envMtime() any {
	return f.call("projectSettings", map[string]any{"path": f.id})["envMtime"]
}

func (f *hostFix) envFile() string { b, _ := os.ReadFile(core.EnvPath(f.dir)); return string(b) }

// envActual : le fichier réellement écrit (env.json depuis #408, ou env.yaml s'il n'a pas été converti).
func (f *hostFix) envActual() string {
	b, _ := os.ReadFile(core.ConfActualPath(core.EnvPath(f.dir)))
	return string(b)
}

func refused14(r map[string]any) (string, bool) {
	if e, ok := r["error"].(string); ok && e != "" {
		return e, true
	}
	if r["saved"] == true || r["ok"] == true {
		return "", false
	}
	m, _ := r["msg"].(string)
	return m, true
}

// Éditeur YAML (configOpen / configSave / configApply, kind project-env) : mêmes refus que le formulaire, revérifiés à l'écriture ; projet libre : écrit ;
// appel forgé (chemin hors des projets, identifiant d'un autre backend) refusé sans rien lire ni écrire.
func TestHostEnvEditeurYAMLRefuseProjetOuvert14(t *testing.T) {
	f := hostFix14(t)
	doc := f.call("configOpen", map[string]any{"kind": "project-env", "path": f.id})
	if doc["error"] != nil || !strings.Contains(fmt.Sprint(doc["content"]), "ripgrep") {
		t.Fatalf("configOpen d'un projet libre : %v", doc)
	}
	mt := f.envMtime()
	f.open(t)
	before := f.envFile()
	r := f.call("configSave", map[string]any{"kind": "project-env", "path": f.id, "content": "image: docker.io/library/debian:12\npackages: [x]\n", "mtime": mt})
	if _, bad := refused14(r); !bad || r["field"] != "env" || !strings.Contains(fmt.Sprint(r["msg"]), envEditMention216) {
		t.Fatalf("configSave sur projet ouvert : %v, attendu un refus {field:env} avec la consigne", r)
	}
	r = f.call("configApply", map[string]any{"kind": "project-env", "path": f.id, "mtime": mt,
		"changes": []any{map[string]any{"op": "set", "at": []string{"packages"}, "value": []any{"x"}}}})
	if _, bad := refused14(r); !bad || r["field"] != "env" {
		t.Fatalf("configApply sur projet ouvert : %v", r)
	}
	if f.envFile() != before {
		t.Error("env.yaml écrit malgré le refus")
	}
	// « close » pose la question quand la session vit, « closeConfirm » ferme (session sans onglet : « close » ferme seul)
	if r := f.call("close", map[string]any{"path": f.id}); r["question"] != nil {
		if r := f.call("closeConfirm", map[string]any{"path": f.id}); r["ok"] != true {
			t.Fatalf("closeConfirm : %v", r)
		}
	}
	until353(t, "onglet fermé", func() bool {
		return h188Term(f.a, f.id) == nil && !hostSessionAlive(deskSocket(), hostSession(f.dir))
	})
	// (« conteneur actif » / « autre launcher » : sans objet pour un projet du poste — aucun conteneur, un seul launcher ; couverts pour les identités par envferme373g / usergate328)
	setOwner216(t, "", "")
	if r := f.call("configSave", map[string]any{"kind": "project-env", "path": f.id, "content": "image: docker.io/library/debian:12\npackages: [x]\n", "mtime": mt}); r["saved"] != true {
		t.Fatalf("projet libre : %v", r)
	}
	if !strings.Contains(f.envActual(), `"x"`) && !strings.Contains(f.envActual(), "- x") && !strings.Contains(f.envActual(), "[x]") {
		t.Errorf("env.yaml non écrit : %s", f.envActual())
	}
}

func TestHostEnvEditeurYAMLAppelForge14(t *testing.T) {
	f := hostFix14(t)
	before := f.envFile()
	for _, p := range []string{"../x", "host/../../x", "host/TEST/inconnu", "d/cat/proj", "/etc", f.dir, ""} {
		for _, m := range []string{"configOpen", "configSave", "configApply", "configValidate"} {
			r := f.call(m, map[string]any{"kind": "project-env", "path": p, "content": "image: x\n", "mtime": "", "changes": []any{}})
			if _, bad := refused14(r); !bad || r["content"] != nil {
				t.Errorf("%s(path=%q) = %v, attendu un refus sans contenu", m, p, r)
			}
		}
	}
	if f.envFile() != before {
		t.Error("env.yaml modifié par un appel forgé")
	}
}

// Formulaire (projectApply) : raisons nommées (ouvert ici / autre launcher / conteneur actif), rien n'est écrit (ni env.yaml ni couleur) ; couleur seule à chaud ;
// projet libre : écrit.
func TestHostProjectApplyEnvListeDesRaisons14(t *testing.T) {
	for name, c := range map[string]struct {
		open         bool
		foreign, run string
		want         string
	}{
		"ouvert ici": {true, "", "", "projet ouvert dans ce launcher"},
		// « autre launcher » et « conteneur actif » : sans objet pour un projet du poste (aucun conteneur, un seul launcher)
	} {
		t.Run(name, func(t *testing.T) {
			f := hostFix14(t)
			setOwner216(t, c.foreign, c.run)
			if c.open {
				f.open(t)
			}
			before := f.envFile()
			col0 := fmt.Sprint(f.call("projectSettings", map[string]any{"path": f.id})["color"])
			r := f.call("projectApply", map[string]any{"path": f.id, "color": "52", "env": envChange216(f.envMtime(), "ripgrep", "fd")})
			msg, _ := r["msg"].(string)
			bl, _ := r["blockers"].([]any)
			if r["ok"] != false || r["field"] != "env" || !strings.Contains(msg, c.want) || !strings.Contains(msg, envEditMention216) || len(bl) == 0 || !strings.Contains(fmt.Sprint(bl[0]), c.want) {
				t.Fatalf("refus attendu (%s) : %v", c.want, r)
			}
			if f.envFile() != before {
				t.Error("env.yaml écrit malgré le refus")
			}
			if col := fmt.Sprint(f.call("projectSettings", map[string]any{"path": f.id})["color"]); col != col0 {
				t.Errorf("couleur écrite malgré le refus de l'env : %s → %s", col0, col)
			}
			if r := f.call("projectApply", map[string]any{"path": f.id, "color": "52"}); r["ok"] != true {
				t.Errorf("couleur seule refusée : %v", r)
			}
		})
	}
	f := hostFix14(t)
	if r := f.call("projectApply", map[string]any{"path": f.id, "env": envChange216(f.envMtime(), "ripgrep", "fd")}); r["ok"] != true {
		t.Fatalf("projet libre : %v", r)
	}
	if !strings.Contains(f.envFile(), "fd") {
		t.Errorf("env.yaml non écrit : %s", f.envFile())
	}
}

// Réglages à chaud (couleur, organisation, masquage) jamais refusés par la garde de l'env ; une demande mixte refusée n'écrit RIEN.
func TestHostReglagesAChaudJamaisRefuses14(t *testing.T) {
	f := hostFix14(t)
	f.open(t)
	setOwner216(t, "pod-x", "p-alpha sur srv1") // tout est bloqué pour l'env
	for _, c := range []struct { // ordre fixe : la couleur finale est celle de « les trois »
		name string
		args map[string]any
	}{
		{"couleur", map[string]any{"path": f.id, "color": "52"}},
		{"organisation", map[string]any{"path": f.id, "layout": "left"}},
		{"masquage", map[string]any{"path": f.id, "hideIdle": "none"}},
		{"les trois", map[string]any{"path": f.id, "color": "22", "layout": "top", "hideIdle": "auto"}},
	} {
		name, args := c.name, c.args
		if r := f.call("projectApply", args); r["ok"] != true || r["field"] != nil {
			t.Errorf("%s : %v, attendu un enregistrement à chaud", name, r)
		}
	}
	if s := f.call("projectSettings", map[string]any{"path": f.id}); fmt.Sprint(s["color"]) != "22" {
		t.Errorf("couleur = %v, attendu 22", s["color"])
	}
	mt := f.envMtime()
	r := f.call("projectApply", map[string]any{"path": f.id, "color": "100", "env": envChange216(mt, "x")})
	if r["ok"] == true || r["field"] != "env" {
		t.Fatalf("demande mixte = %v", r)
	}
	if s := f.call("projectSettings", map[string]any{"path": f.id}); fmt.Sprint(s["color"]) == "100" {
		t.Error("couleur écrite alors que l'env de la même demande est refusé (un refus n'écrit rien)")
	}
}

// Env : commentaires conservés, conflit de date (mtime périmé), YAML invalide ; aperçu (changes sans enregistrement) n'écrit rien.
func TestHostProjectApplyEnvCommentairesConflitInvalideEtApercu14(t *testing.T) {
	f := hostFix14(t)
	mt := f.envMtime()
	// aperçu : rien d'écrit
	st0, _ := os.Stat(core.EnvPath(f.dir))
	p := f.call("projectSettings", map[string]any{"path": f.id, "changes": []any{map[string]any{"op": "set", "at": []string{"packages"}, "value": []any{"ripgrep", "fd"}}}})
	if p["error"] != nil || !strings.Contains(fmt.Sprint(p["merged"]), "fd") && !strings.Contains(fmt.Sprint(p["env"]), "fd") {
		t.Fatalf("aperçu : %v", p)
	}
	if st1, _ := os.Stat(core.EnvPath(f.dir)); !st1.ModTime().Equal(st0.ModTime()) || f.envFile() != hostEnv14 {
		t.Error("l'aperçu a écrit env.yaml")
	}
	// conflit : une écriture extérieure change la date, le formulaire ouvert avant est refusé
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(core.EnvPath(f.dir), []byte(hostEnv14+"# externe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(core.EnvPath(f.dir), time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	ext := f.envFile()
	if r := f.call("projectApply", map[string]any{"path": f.id, "env": envChange216(mt, "x")}); r["ok"] != false || !hasConflict14(r) {
		t.Errorf("conflit : %v", r)
	}
	if f.envFile() != ext {
		t.Error("env.yaml écrit malgré le conflit")
	}
	// invalide : refus nommé, rien d'écrit
	mt = f.envMtime()
	if r := f.call("projectApply", map[string]any{"path": f.id, "env": map[string]any{"mtime": mt, "changes": []any{map[string]any{"op": "set", "at": []string{"packages"}, "value": "pas-une-liste"}}}}); r["ok"] != false {
		t.Errorf("env invalide accepté : %v", r)
	}
	if f.envFile() != ext {
		t.Error("env.yaml écrit malgré l'erreur de validation")
	}
	// valide : écrit (JSON, #408 : le commentaire YAML ne survit pas) ; les autres clés restent
	if r := f.call("projectApply", map[string]any{"path": f.id, "env": envChange216(mt, "ripgrep", "fd")}); r["ok"] != true {
		t.Fatalf("enregistrement : %v", r)
	}
	if got := f.envActual(); !strings.Contains(got, `"image": "docker.io/library/debian:12"`) || !strings.Contains(got, `"fd"`) {
		t.Errorf("image perdue ou paquet non écrit : %s", got)
	}
}

// Déplacement : arguments forgés refusés sans rien changer au monde ; info/reprise/annulation sur un projet du poste.
func TestHostDeplacementArgumentsForgesEtJournal14(t *testing.T) {
	f := hostFix14(t)
	root := filepath.Dir(filepath.Dir(f.dir))
	dehors := t.TempDir()
	_ = os.Symlink(dehors, filepath.Join(root, "SORTIE"))
	world := func() string {
		var out []string
		_ = filepath.Walk(root, func(p string, i os.FileInfo, err error) error {
			if err == nil && !strings.Contains(p, "/.claude") { // la session ouverte écrit sous .claude/ : hors du monde observé
				out = append(out, p)
			}
			return nil
		})
		return strings.Join(out, "\n")
	}
	before := world()
	for name, args := range map[string]map[string]any{
		"catégorie ..":          {"path": f.id, "category": "../..", "name": "x"},
		"catégorie absolue":     {"path": f.id, "category": "/etc", "name": "x"},
		"nom ..":                {"path": f.id, "category": "AUTRE", "name": "../x", "newCategory": true},
		"lien sortant":          {"path": f.id, "category": "SORTIE", "newCategory": true, "name": "x"},
		"destination = projet":  {"path": f.id, "category": "TEST", "name": "alpha"},
		"projet hors des bases": {"path": "/etc", "name": "x"},
		"projet d'un autre":     {"path": "d/cat/proj", "category": "AUTRE", "name": "x"},
	} {
		if r := f.call("projectMove", args); r["ok"] == true {
			t.Errorf("%s : accepté : %v", name, r)
		}
	}
	if after := world(); after != before {
		t.Errorf("le monde a changé :\n%s\n→\n%s", before, after)
	}
	if es, _ := os.ReadDir(dehors); len(es) != 0 {
		t.Errorf("écriture hors des bases : %v", es)
	}
	// info : projet libre, destination validée
	info := f.call("projectMoveInfo", map[string]any{"path": f.id, "category": "AUTRE", "name": "beta"})
	if info["ok"] != true || info["dest"] == nil {
		t.Fatalf("projectMoveInfo = %v", info)
	}
	if bl, _ := info["blockers"].([]any); len(bl) != 0 {
		t.Errorf("blockers d'un projet fermé : %v", bl)
	}
	if d, _ := f.call("projectMoveInfo", map[string]any{"path": f.id, "category": "TEST", "name": "alpha"})["dest"].(map[string]any); d["ok"] != false {
		t.Errorf("même emplacement accepté : %v", d)
	}
	// ouvert : blockers
	f.open(t)
	if bl, _ := f.call("projectMoveInfo", map[string]any{"path": f.id})["blockers"].([]any); len(bl) == 0 {
		t.Error("projet ouvert sans blocage dans projectMoveInfo")
	}
	// reprise / annulation sans déplacement inachevé : refus nommés, rien de changé
	for _, m := range []string{"projectMoveResume", "projectMoveAbort"} {
		if r := f.call(m, map[string]any{"path": f.id}); r["ok"] == true || r["msg"] == nil && r["error"] == nil {
			t.Errorf("%s sans déplacement inachevé : %v", m, r)
		}
	}
	if after := world(); after != before {
		t.Error("le monde a changé après info/reprise/annulation")
	}
}

// Suppression : le projet n'est plus cité ni par les lignes de la fenêtre ni par le cache ; F5 ne le fait pas réapparaître.
func TestHostSuppressionPurgeLignesEtCache14(t *testing.T) {
	f := hostFix14(t)
	_ = os.MkdirAll(filepath.Join(filepath.Dir(f.dir), "beta"), 0o755)
	f.call("rescan", map[string]any{})
	mentions := func(id string) bool {
		b, _ := json.Marshal(f.a.uiState())
		return strings.Contains(string(b), id)
	}
	until353(t, "projet cité avant la suppression", func() bool { return mentions(f.id) })
	info := f.call("projectDeleteInfo", map[string]any{"path": f.id})
	v := f.call("projectDelete", map[string]any{"path": f.id, "token": info["token"], "deleteStorage": true, "acceptUnverified": true, "confirmName": "alpha"})
	if v["ok"] != true {
		t.Fatalf("suppression : %v", v)
	}
	until353(t, "projet purgé des lignes", func() bool { return !mentions(f.id) })
	if b, _ := filepath.Glob(filepath.Join(filepath.Dir(core.ConfigPath()), "*tree*.json")); len(b) > 0 {
		for _, p := range b {
			if c, _ := os.ReadFile(p); strings.Contains(string(c), f.dir) {
				t.Errorf("%s cite encore le projet supprimé", p)
			}
		}
	}
	f.call("rescan", map[string]any{})
	f.call("manualRefresh", map[string]any{})
	time.Sleep(800 * time.Millisecond)
	if mentions(f.id) {
		t.Error("F5 a fait réapparaître le projet supprimé")
	}
}

// Un projet du poste n'a ni conteneur ni découverte : lire ses réglages, écrire son env et le fermer ne lancent JAMAIS de commande de moteur (docker/podman).
func TestHostReglagesEtEnvSansAucuneCommandeDeMoteur14(t *testing.T) {
	f := hostFix14(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	for _, n := range []string{"docker", "podman", "kubectl"} {
		_ = os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho \"$0 $*\" >> "+log+"\nexit 1\n"), 0o755)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := f.call("projectSettings", map[string]any{"path": f.id})
	if s["error"] != nil || !strings.Contains(fmt.Sprint(s["env"]), "ripgrep") {
		t.Fatalf("lecture : %v", s)
	}
	if r := f.call("projectApply", map[string]any{"path": f.id, "env": envChange216(s["envMtime"], "ripgrep", "vim")}); r["ok"] != true || !strings.Contains(f.envFile(), "vim") {
		t.Fatalf("écriture : %v", r)
	}
	f.call("configOpen", map[string]any{"kind": "project-env", "path": f.id})
	if b, _ := os.ReadFile(log); len(b) != 0 {
		t.Errorf("commande de moteur lancée pour un projet du poste :\n%s", b)
	}
}

func hasConflict14(r map[string]any) bool {
	if r["conflict"] == true {
		return true
	}
	e, _ := r["env"].(map[string]any)
	return e["conflict"] == true
}
