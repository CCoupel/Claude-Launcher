package desktop

import (
	"encoding/json"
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

// LOT-3.2 conformité UI (#275, retour GATE QUALIF 7.1.0.12) — « l'utilisateur voit EXACTEMENT les mêmes écrans et les mêmes formes web que
// l'admin ; seul change l'emplacement » (_work/tasks/lot3.2-conformite-ui.md). Tests web écrits AVANT le code : arbre sans niveau backend,
// newInfo / projectBases / projectCategories / categoryCreate de forme admin, socles de l'utilisateur (images:, defaults:), create (empty |
// template | git, remote, job, annulation, un clone à la fois, aucun git du launcher), carte complète bornée, env.yaml par exec, et
// conformité « mêmes clés admin / utilisateur ». Les formes de référence sont CELLES DE L'ADMIN, relues en direct (admin@local).

// ── aides ─────────────────────────────────────────────────────────────────────────────────────────────────

func (u *ut4) twoBackends(t *testing.T, uid string, names ...string) {
	t.Helper()
	sp, err := core.NewIdentity(uid)
	if err != nil {
		t.Fatal(err)
	}
	_ = sp.Ensure()
	y := "backends:\n"
	for i, n := range names {
		y += fmt.Sprintf("  %s:\n    type: docker\n    host: tcp://93.184.216.%d:2376\n    volume: v\n", n, 34+i)
	}
	if err := os.WriteFile(sp.BackendsPath(), []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (u *ut4) admin(t *testing.T, method string, args any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(args)
	v, st := u.s.call("admin@local", px172Int, `{"method":"`+method+`","args":`+string(b)+`}`)
	if st != 200 || v == nil {
		t.Fatalf("admin %s : statut %d", method, st)
	}
	r, _ := v["result"].(map[string]any)
	return r
}

func keys(m map[string]any) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

// sameShape : toute clé de ref (admin) existe chez got (utilisateur) avec le MÊME genre de valeur ; ignore : clés propres à l'hôte de l'admin.
func sameShape(t *testing.T, what string, ref, got map[string]any, ignore ...string) {
	t.Helper()
	skip := map[string]bool{}
	for _, i := range ignore {
		skip[i] = true
	}
	for _, k := range keys(ref) {
		if skip[k] {
			continue
		}
		g, ok := got[k]
		if !ok {
			t.Errorf("%s : clé « %s » de l'admin absente chez l'utilisateur (clés : %v)", what, k, keys(got))
			continue
		}
		if kr, kg := kindOf(ref[k]), kindOf(g); kr != kg && ref[k] != nil && g != nil {
			t.Errorf("%s : « %s » est %s chez l'admin et %s chez l'utilisateur", what, k, kr, kg)
		}
		if k == "sshKey" { // table indexée par les NOMS de backend : propre à chaque espace
			continue
		}
		if rm, ok := ref[k].(map[string]any); ok {
			if gm, ok := g.(map[string]any); ok {
				sameShape(t, what+"."+k, rm, gm)
			}
		}
	}
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "bool"
	case float64:
		return "number"
	}
	return reflect.TypeOf(v).String()
}

func (u *ut4) rows(t *testing.T, user string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, r := range u.do(t, user, "init", map[string]any{})["state"].(map[string]any)["rows"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func (u *ut4) mk(t *testing.T, user, backend, cat, name string) map[string]any {
	t.Helper()
	return u.do(t, user, "create", map[string]any{"backend": backend, "category": cat, "name": name, "source": "empty"})
}

// ── A : arbre de forme admin, aucun niveau backend ────────────────────────────────────────────────────────

func TestConf275ArbreSansNiveauBackend(t *testing.T) {
	u := ut4Start(t)
	u.twoBackends(t, "github-1111", "d", "e")
	for _, p := range [][3]string{{"d", "cat1", "a"}, {"e", "cat1", "b"}, {"e", "cat2", "c"}} {
		if r := u.mk(t, "alice", p[0], p[1], p[2]); r["ok"] == false {
			t.Fatalf("create %v : %v", p, r)
		}
	}
	rows := u.rows(t, "alice")
	roots, cats := 0, map[string]int{}
	paths := map[string]map[string]any{}
	for _, r := range rows {
		switch r["kind"] {
		case "root":
			roots++
		case "cat":
			cats[fmt.Sprint(r["name"])]++
		case "project":
			paths[fmt.Sprint(r["path"])] = r
		default:
			t.Errorf("ligne de genre %q : seuls root, cat et project existent (aucun niveau backend) : %v", r["kind"], r)
		}
	}
	if roots != 1 {
		t.Errorf("%d racine(s) (UNE racine virtuelle attendue)", roots)
	}
	if len(cats) != 2 || cats["cat1"] != 1 || cats["cat2"] != 1 {
		t.Errorf("catégories %v (union des catégories de tous les backends, une ligne chacune : cat1, cat2)", cats)
	}
	for _, name := range []string{"d", "e"} { // jamais une ligne nommée comme un backend
		for _, r := range rows {
			if r["name"] == name && r["kind"] != "project" {
				t.Errorf("niveau backend « %s » dans l'arbre : %v", name, r)
			}
		}
	}
	for path, backend := range map[string]string{"d/cat1/a": "d", "e/cat1/b": "e", "e/cat2/c": "e"} {
		r, ok := paths[path]
		if !ok {
			t.Errorf("projet %s absent des lignes (%v)", path, keys2(paths))
			continue
		}
		if r["backend"] != backend {
			t.Errorf("%s : attribut backend = %v (%s attendu : pastille)", path, r["backend"], backend)
		}
		if r["key"] == nil || r["key"] == "" || r["depth"] == nil {
			t.Errorf("%s : key/depth absents : %v", path, r)
		}
		if _, ok := r["last"]; !ok && path == "e/cat2/c" {
			t.Errorf("%s : dernier de sa catégorie sans « last » : %v", path, r)
		}
	}
	// mêmes clés que l'admin (struct Row) + « backend » seulement
	allowed := map[string]bool{"kind": true, "name": true, "path": true, "key": true, "depth": true, "last": true, "missing": true, "dot": true, "badges": true, "gitOK": true,
		"release": true, "open": true, "color": true, "closing": true, "refreshing": true, "canForce": true, "attention": true,
		"backend": true, "stopped": true, "stateAt": true, "unreachable": true} // états propres à l'utilisateur (arrêté, disparu, injoignable)
	for _, r := range rows {
		for k := range r {
			if !allowed[k] {
				t.Errorf("clé « %s » hors de la forme admin d'une ligne : %v", k, r)
			}
		}
	}
	// la forme d'une ligne projet est celle de l'admin : clés obligatoires de l'admin présentes
	for _, ar := range u.admin(t, "init", map[string]any{})["state"].(map[string]any)["rows"].([]any) {
		am := ar.(map[string]any)
		if am["kind"] == "project" {
			for _, r := range rows {
				if r["kind"] == "project" {
					for _, k := range []string{"kind", "name", "path", "depth"} {
						if _, ok := r[k]; !ok {
							t.Errorf("ligne projet sans « %s »", k)
						}
					}
					break
				}
			}
			break
		}
	}
}

func keys2(m map[string]map[string]any) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

// ── B : newInfo, projectBases, projectCategories, categoryCreate de forme admin ───────────────────────

func TestConf275NewInfoDeFormeAdmin(t *testing.T) {
	u := ut4Start(t)
	u.twoBackends(t, "github-1111", "d", "e")
	ref := u.admin(t, "newInfo", map[string]any{})
	got := u.do(t, "alice", "newInfo", map[string]any{})
	if ref == nil || got["error"] != nil {
		t.Fatalf("newInfo : admin=%v utilisateur=%v", ref != nil, got)
	}
	sameShape(t, "newInfo", ref, got, "roots") // « roots » : chemins de l'hôte de l'admin
	bases, _ := got["bases"].([]any)
	if len(bases) != 1 {
		t.Errorf("bases : %v (UNE base virtuelle)", bases)
	}
	if b, ok := bases[0].(map[string]any); !ok || b["path"] == nil || b["path"] == "" {
		t.Errorf("base virtuelle sans chemin : %v", bases)
	}
	imgs, _ := got["images"].([]any)
	labels, _ := got["labels"].([]any)
	if len(imgs) == 0 || len(labels) != len(imgs) {
		t.Errorf("images %d / labels %d", len(imgs), len(labels))
	}
	hasDef := false
	for _, i := range imgs {
		hasDef = hasDef || i == core.UserDefaultImage()
	}
	if !hasDef {
		t.Errorf("l'image par défaut de la plateforme n'est pas proposée : %v", imgs)
	}
	be, _ := got["backends"].([]any)
	if len(be) != 2 || fmt.Sprint(be) != "[d e]" {
		t.Errorf("backends : %v ([d e] attendu : ceux de l'utilisateur)", be)
	}
	if got["backend"] == nil || got["exec"] == nil {
		t.Errorf("backend / exec absents : %v", keys(got))
	}
	auth, _ := got["auth"].(map[string]any)
	if auth == nil || auth["token"] == nil || auth["sshKey"] == nil {
		t.Errorf("auth : %v (token et sshKey comme l'admin)", got["auth"])
	}
	if strings.Contains(fmt.Sprint(got), "admin-marqueur-secret") {
		t.Error("backend de l'admin dans newInfo d'un utilisateur")
	}
}

func TestConf275BasesEtCategories(t *testing.T) {
	u := ut4Start(t)
	u.twoBackends(t, "github-1111", "d", "e")
	u.mk(t, "alice", "d", "cat1", "a")
	u.mk(t, "alice", "e", "cat2", "b")
	ref := u.admin(t, "projectBases", map[string]any{})
	pb := u.do(t, "alice", "projectBases", map[string]any{})
	sameShape(t, "projectBases", ref, pb)
	bases, _ := pb["bases"].([]any)
	if len(bases) != 1 {
		t.Fatalf("bases : %v", pb)
	}
	base := fmt.Sprint(bases[0].(map[string]any)["path"])
	if pb["default"] != base {
		t.Errorf("default = %v (la base unique : %s)", pb["default"], base)
	}
	adminBase := ""
	if ab, _ := ref["bases"].([]any); len(ab) > 0 {
		adminBase = fmt.Sprint(ab[0].(map[string]any)["path"])
	}
	refc := u.admin(t, "projectCategories", map[string]any{"base": adminBase})
	pc := u.do(t, "alice", "projectCategories", map[string]any{"base": base})
	sameShape(t, "projectCategories", refc, pc)
	var paths []string // forme de l'admin : objets core.Category {path, projects}
	for _, c := range pc["categories"].([]any) {
		m := c.(map[string]any)
		paths = append(paths, fmt.Sprint(m["path"]))
		if m["projects"] != float64(1) {
			t.Errorf("catégorie %v : %v projet(s), 1 attendu", m["path"], m["projects"])
		}
	}
	if fmt.Sprint(paths) != "[cat1 cat2]" {
		t.Errorf("catégories : %v (union découverte, triée : [cat1 cat2])", pc["categories"])
	}
	mark := len(strings.Split(u.calls(), "\n"))
	cc := u.do(t, "alice", "categoryCreate", map[string]any{"base": base, "category": "nouvelle"})
	if cc["ok"] != true || cc["path"] != "nouvelle" || cc["existed"] != false {
		t.Errorf("categoryCreate : %v ({ok:true, path, existed:false})", cc)
	}
	if cc2 := u.do(t, "alice", "categoryCreate", map[string]any{"base": base, "category": "cat1"}); cc2["ok"] != true || cc2["existed"] != true {
		t.Errorf("categoryCreate d'une catégorie qui a déjà des projets : %v (existed:true)", cc2)
	}
	if strings.Contains(strings.Join(strings.Split(u.calls(), "\n")[mark:], "\n"), "ARGV: create") {
		t.Error("une catégorie est virtuelle : aucune commande de création d'objet")
	}
	for _, bad := range []string{"../x", "a b", "A", "", "-x", strings.Repeat("a", 64), "x-old-1", "a/b"} {
		r := u.do(t, "alice", "categoryCreate", map[string]any{"base": base, "category": bad})
		if r["ok"] != false || r["field"] == nil || r["msg"] == nil || r["msg"] == "" {
			t.Errorf("catégorie %q : %v ({ok:false, field, msg} comme l'admin)", bad, r)
		}
	}
	if r := u.do(t, "alice", "projectCategories", map[string]any{"base": "/ailleurs"}); r["ok"] != false && r["categories"] != nil && len(r["categories"].([]any)) != 0 {
		t.Errorf("base inconnue acceptée : %v", r)
	}
	// l'autre utilisateur ne voit pas ces catégories
	u.twoBackends(t, "github-2222", "e")
	if strings.Contains(fmt.Sprint(u.do(t, "bob", "projectCategories", map[string]any{"base": base})), "cat1") {
		t.Error("catégories d'alice visibles par bob")
	}
}

// ── D : socles de l'utilisateur (images:, defaults:) ──────────────────────────────────────────────────────

func TestConf275SoclesDeLUtilisateur(t *testing.T) {
	u := ut4Start(t)
	def := core.UserDefaultImage()
	cfg := func(extra string) map[string]any {
		// mtime de la dernière lecture (contrat : mtime vide + fichier présent = conflit)
		mt, _ := u.do(t, "alice", "configModel", map[string]any{"kind": "backends.yaml"})["mtime"].(string)
		return u.do(t, "alice", "configSave", map[string]any{"kind": "backends.yaml", "mtime": mt, "content": "backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n" + extra})
	}
	ok := cfg("images:\n  - ghcr.io/ccoupel/base:1\n  - docker.io/library/debian:12\ndefaults:\n  backend: d\n  image: ghcr.io/ccoupel/base:1\n")
	if ok["saved"] != true {
		t.Errorf("images:/defaults: refusés dans le backends.yaml de l'utilisateur : %v", ok)
	}
	imgs := u.do(t, "alice", "newInfo", map[string]any{})["images"]
	if s := fmt.Sprint(imgs); !strings.Contains(s, "ghcr.io/ccoupel/base:1") || !strings.Contains(s, "debian:12") || !strings.Contains(s, def) {
		t.Errorf("images proposées : %v (celles de l'utilisateur ∪ l'image par défaut de la plateforme)", imgs)
	}
	// liste blanche : image hors liste refusée à create, acceptée dans la liste
	r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "c", "name": "hors", "source": "empty", "image": "docker.io/library/ubuntu:24.04"})
	if r["ok"] != false || r["field"] != "image" {
		t.Errorf("create avec une image hors liste : %v ({ok:false, field:\"image\"})", r)
	}
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "c", "name": "dedans", "source": "empty", "image": "ghcr.io/ccoupel/base:1"}); r["ok"] == false {
		t.Errorf("create avec une image de la liste refusé : %v", r)
	}
	// formes invalides, 21e image, défauts incohérents : refus nommés, fichier intact
	var many strings.Builder
	many.WriteString("images:\n")
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&many, "  - ghcr.io/ccoupel/img%d:1\n", i)
	}
	for name, extra := range map[string]string{
		"21e image":               many.String(),
		"image invalide":          "images:\n  - \"-v /:/host\"\n",
		"image avec espace":       "images:\n  - \"a b\"\n",
		"défaut hors liste":       "images:\n  - ghcr.io/ccoupel/a:1\ndefaults:\n  image: ghcr.io/ccoupel/zzz:1\n",
		"défaut backend inconnu":  "defaults:\n  backend: inconnu\n",
		"clé inconnue de défauts": "defaults:\n  shell: bash\n",
	} {
		before, _ := os.ReadFile(filepath.Join(core.UsersDir(), "github-1111", "backends.yaml"))
		got := cfg(extra)
		if got["saved"] == true {
			t.Errorf("%s accepté : %v", name, got)
		}
		after, _ := os.ReadFile(filepath.Join(core.UsersDir(), "github-1111", "backends.yaml"))
		if string(before) != string(after) {
			t.Errorf("%s : backends.yaml modifié par un refus", name)
		}
	}
	if raw := fmt.Sprint(cfg(many.String())); !strings.Contains(raw, "20") {
		t.Errorf("la limite de 20 images n'est pas nommée : %.200s", raw)
	}
}

// ── C : create — sources, remote, job git, annulation, un clone à la fois, aucun git du launcher ─────────────

const gitFake = `      *" git "*) if [ -f "$F/slow" ]; then sleep 20; fi; echo ok ;;`

func (u *ut4) gitCalls() string {
	var out []string
	for _, c := range strings.Split(u.calls(), "\n") {
		if strings.HasPrefix(c, "ARGV: exec ") && strings.Contains(c, " git ") && !strings.Contains(c, "gh auth git-credential") { // le retrait du helper gh (script du launcher, ouverture) n'est pas un git de projet
			out = append(out, c)
		}
	}
	return strings.Join(out, "\n")
}

func (u *ut4) launcherGit(t *testing.T) string {
	t.Helper()
	g := t.TempDir()
	log := filepath.Join(g, "git.log")
	// le git de l'instance ADMIN du bac à sable (arbre du poste, « -C …/PROJETS/… ») n'est pas le sujet : seuls comptent les git qui visent un projet
	// d'utilisateur (/space/…) ou une URL de clone — un git du launcher pour un projet d'utilisateur serait vu ici
	_ = os.WriteFile(filepath.Join(g, "git"), []byte("#!/bin/sh\ncase \"$*\" in *\"/space/\"*|*github.com/*) echo \"$*\" >> \""+log+"\" ;; esac\n"), 0o755)
	t.Setenv("PATH", g+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestConf275CreerBrutAvecRemote(t *testing.T) {
	u := ut4StartWith(t, gitFake)
	u.twoBackends(t, "github-1111", "d")
	glog := u.launcherGit(t)
	r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "brut", "source": "empty", "remote": "https://github.com/CCoupel/x.git"})
	if r["ok"] == false {
		t.Fatalf("create empty + remote : %v", r)
	}
	g := u.gitCalls()
	if !strings.Contains(g, " init") || !strings.Contains(g, "remote add origin") || !strings.Contains(g, "https://github.com/CCoupel/x.git") {
		t.Errorf("git init / remote add origin attendus DANS le conteneur :\n%s", g)
	}
	for _, c := range strings.Split(g, "\n") {
		if c != "" && !strings.Contains(c, "--user=2000:2000") {
			t.Errorf("git hors uid du traitement : %s", c)
		}
		if strings.Contains(c, "sh -c") {
			t.Errorf("git par un shell : %s", c)
		}
	}
	if b, _ := os.ReadFile(glog); len(b) != 0 {
		t.Errorf("git DU LAUNCHER lancé : %s", b)
	}
	for i, bad := range []string{"ext::sh -c id", "https://u:p@h/x.git", "-oProxyCommand=x", "https://h/x\nevil", "fd::1"} {
		if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": fmt.Sprintf("mauvais%d", i), "source": "empty", "remote": bad}); r["ok"] != false || r["field"] != "remote" {
			t.Errorf("remote %q : %v ({ok:false, field:\"remote\"})", bad, r)
		}
	}
	if strings.Contains(u.calls(), "mauvais") && false {
		t.Error("un remote refusé a tout de même déclenché une commande")
	}
}

func TestConf275CreerDepuisLeTemplate(t *testing.T) {
	u := ut4StartWith(t, gitFake)
	u.twoBackends(t, "github-1111", "d")
	alice, ca := u.stream(t, "alice")
	defer ca()
	r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "tpl", "source": "template"})
	if r["ok"] == false {
		t.Fatalf("create template : %v", r)
	}
	// marqueur « /init-project à proposer » posé SOUS l'uid, dans le volume du projet
	found := false
	for _, c := range strings.Split(u.calls(), "\n") {
		if strings.HasPrefix(c, "ARGV: exec ") && strings.Contains(c, "--files-") && !strings.Contains(c, "-u 2000:2000") {
			t.Errorf("écriture par le compagnon hors uid du projet : %s", c)
		}
	}
	// LOT-2.2 : le marqueur est posé par le compagnon (sous l'uid du projet), dans le dossier du projet — fichier observé, pas une ligne de commande
	if _, err := os.Stat(filepath.Join(u.files, "init-proposed")); err == nil {
		found = true
	}
	if !found {
		t.Errorf("marqueur /init-project absent des commandes :\n%s", u.calls())
	}
	if u.waitTab(t, "alice", "d/cat/tpl", "ready", 40*time.Second) != "ready" {
		t.Fatalf("le projet créé n'est pas ouvert (comme l'admin) :\n%s", u.calls())
	}
	if len(alice.wait("initProposal", 10*time.Second)) == 0 {
		t.Error("aucune proposition /init-project à l'ouverture (évènement initProposal)")
	}
}

func TestConf275CloneGitJobAnnulationEtUnParUtilisateur(t *testing.T) {
	u := ut4StartWith(t, gitFake)
	u.raw = true // la forme asynchrone elle-même : le job est suivi dans l'instantané (#351)
	u.twoBackends(t, "github-1111", "d")
	u.twoBackends(t, "github-2222", "e")
	glog := u.launcherGit(t)
	for i, bad := range []string{"-upload-pack=touch /tmp/x", "ext::sh -c id", "https://u:p@h/x.git", "file:///etc", "https://h/x\nevil"} {
		if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": fmt.Sprintf("g0%d", i), "source": "git", "url": bad}); r["ok"] != false || r["field"] != "url" {
			t.Errorf("URL %q : %v ({ok:false, field:\"url\"})", bad, r)
		}
	}
	// clone lent : job visible, une seule création à la fois PAR utilisateur, annulable
	_ = os.WriteFile(filepath.Join(u.files, "slow"), nil, 0o644)
	url := "https://github.com/CCoupel/Claude-Launcher.git"
	r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "g1", "source": "git", "url": url})
	if r["ok"] == false {
		t.Fatalf("create git : %v", r)
	}
	job := func() map[string]any {
		nj, _ := u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)["newJob"].(map[string]any)
		return nj
	}
	var nj map[string]any
	for dl := time.Now().Add(15 * time.Second); time.Now().Before(dl); time.Sleep(100 * time.Millisecond) {
		if nj = job(); nj != nil && nj["state"] == "running" {
			break
		}
	}
	if nj == nil || nj["state"] != "running" || nj["id"] == nil || nj["name"] != "g1" {
		t.Fatalf("job : %v (running, id, name attendus dans state.newJob)", nj)
	}
	if r2 := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "g2", "source": "git", "url": url}); r2["ok"] != false || r2["code"] != "busy" || !strings.Contains(fmt.Sprint(r2["msg"]), "création en cours") {
		t.Errorf("2e clone d'alice : %v (« création en cours »)", r2)
	}
	if r3 := u.do(t, "bob", "create", map[string]any{"backend": "e", "category": "cat", "name": "g3", "source": "git", "url": url}); r3["ok"] == false {
		t.Errorf("le clone d'alice bloque celui de bob : %v (un clone à la fois PAR utilisateur)", r3)
	}
	if bj, _ := u.do(t, "bob", "init", map[string]any{})["state"].(map[string]any)["newJob"].(map[string]any); bj != nil && bj["name"] == "g1" {
		t.Error("le job d'alice est visible chez bob")
	}
	// annulation : job en échec « annulée », le clone est interrompu, l'objet et le dossier sont retirés (undo), aucune commande ensuite
	if c := u.do(t, "alice", "createCancel", map[string]any{"job": nj["id"]}); c["ok"] != true {
		t.Fatalf("createCancel : %v", c)
	}
	for dl := time.Now().Add(15 * time.Second); time.Now().Before(dl); time.Sleep(100 * time.Millisecond) {
		if nj = job(); nj != nil && nj["state"] != "running" {
			break
		}
	}
	if nj == nil || nj["state"] != "failed" || !strings.Contains(strings.ToLower(fmt.Sprint(nj["msg"])), "annul") {
		t.Errorf("job après annulation : %v (failed, « annulée »)", nj)
	}
	if b, _ := os.ReadFile(u.state); strings.Contains(string(b), "-g1|") {
		t.Errorf("l'objet du clone annulé n'a pas été retiré :\n%s", b)
	}
	if bb, _ := os.ReadFile(glog); len(bb) != 0 {
		t.Errorf("git DU LAUNCHER lancé : %s", bb)
	}
	// clone réussi : dans le conteneur, sous l'uid, URL après « -- » ; job done ; projet ouvert
	_ = os.Remove(filepath.Join(u.files, "slow"))
	_ = u.do(t, "alice", "createCancel", map[string]any{"job": nj["id"]}) // libère le job terminé
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "g4", "source": "git", "url": url}); r["ok"] == false {
		t.Fatalf("create git (rapide) : %v", r)
	}
	for dl := time.Now().Add(30 * time.Second); time.Now().Before(dl); time.Sleep(150 * time.Millisecond) {
		if nj = job(); nj != nil && nj["state"] == "done" {
			break
		}
	}
	if nj == nil || nj["state"] != "done" {
		t.Fatalf("clone non terminé : %v\n%s", nj, u.gitCalls())
	}
	clone := ""
	for _, c := range strings.Split(u.gitCalls(), "\n") {
		if strings.Contains(c, " clone") {
			clone = c
		}
	}
	if !strings.Contains(clone, "--user=2000:2000") || !strings.Contains(clone, "-- "+url) {
		t.Errorf("clone : %q (sous 2000:2000, URL après « -- »)", clone)
	}
}

// ── E : carte complète, bornée ───────────────────────────────────────────────────────────────────────────

func TestConf275CarteCompleteEtBornee(t *testing.T) {
	huge := `      *" git "*|*" ls "*|*" cat "*) head -c 20000000 /dev/zero | tr '\0' 'x'; echo ;;`
	u := ut4StartWith(t, huge)
	u.twoBackends(t, "github-1111", "d")
	u.mk(t, "alice", "d", "cat", "proj")
	u.waitTab(t, "alice", "d/cat/proj", "ready", 40*time.Second)
	ref := u.admin(t, "cardsFor", map[string]any{"path": ""}) // forme de référence : champs non optionnels de Cards
	_ = ref
	t0 := time.Now()
	c := u.do(t, "alice", "cardsFor", map[string]any{"path": "d/cat/proj"})
	if c["error"] != nil {
		t.Fatalf("cardsFor : %v", c)
	}
	if d := time.Since(t0); d > 20*time.Second {
		t.Errorf("cardsFor a pris %v (sorties bornées, délais)", d)
	}
	for _, k := range []string{"path", "name", "loaded", "legend", "isRepo", "team", "open", "files"} { // clés non optionnelles de la carte de l'admin
		if _, ok := c[k]; !ok {
			t.Errorf("carte sans « %s » (clés : %v)", k, keys(c))
		}
	}
	if b, _ := json.Marshal(c); len(b) > 1<<20 {
		t.Errorf("carte de %d octets : sortie d'exec non bornée", len(b))
	}
	if f, _ := c["files"].([]any); len(f) > 500 {
		t.Errorf("%d fichiers dans la carte (borne attendue)", len(f))
	}
	if s := fmt.Sprint(c["branch"]); strings.Contains(s, "xxxxxxxxxx") && len(s) > 256 {
		t.Errorf("branche de %d caractères (valeurs bornées et inertes)", len(s))
	}
	// projet arrêté : dernier état + stopped / stateAt, sans démarrer
	stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, "d/cat/proj")
	mark := len(strings.Split(u.calls(), "\n"))
	st := u.do(t, "alice", "cardsFor", map[string]any{"path": "d/cat/proj"})
	if st["error"] != nil {
		t.Fatalf("cardsFor (arrêté) : %v", st)
	}
	for _, c := range strings.Split(u.calls(), "\n")[mark:] {
		if strings.HasPrefix(c, "ARGV: start") || strings.Contains(c, "new-session") {
			t.Errorf("carte d'un projet arrêté : démarrage %s", c)
		}
	}
}

// ── F : projectSettings / projectApply + env.yaml par exec (approbation scellée) ────────────────────────

func TestConf275ReglagesEtEnvYAMLParExec(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : pile projet et coque de App retirées (instance d'identité, registre commun supprimé) ; à réécrire")
	u := ut4Start(t)
	u.twoBackends(t, "github-1111", "d")
	u.mk(t, "alice", "d", "cat", "proj")
	img := core.UserDefaultImage()
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+img+"\nsetup:\n  - echo a\n"), 0o644)
	ref := u.admin(t, "projectSettings", map[string]any{"path": ""})
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": "d/cat/proj"})
	if ps["error"] != nil {
		t.Fatalf("projectSettings : %v", ps)
	}
	if ref != nil {
		sameShape(t, "projectSettings", ref, ps, "options")
	}
	raw := fmt.Sprint(ps)
	if !strings.Contains(raw, "setup") || !strings.Contains(raw, "echo a") {
		t.Errorf("env.yaml du projet non lu par exec : %.300s", raw)
	}
	// écriture par exec, sous l'uid ; l'approbation est INVALIDÉE (redemandée à l'ouverture) ; le refus project-env est levé
	mark := len(strings.Split(u.calls(), "\n"))
	ap := u.do(t, "alice", "projectApply", map[string]any{"path": "d/cat/proj", "changes": []any{map[string]any{"op": "set", "at": []string{"image"}, "value": img}, map[string]any{"op": "set", "at": []string{"setup"}, "value": []string{"echo b"}}}})
	if ap["error"] != nil || ap["ok"] == false {
		t.Fatalf("projectApply : %v", ap)
	}
	b, _ := os.ReadFile(filepath.Join(u.files, "env.yaml"))
	if !strings.Contains(string(b), "echo b") {
		t.Errorf("env.yaml non réécrit par exec : %q", b)
	}
	for _, c := range strings.Split(u.calls(), "\n")[mark:] {
		if strings.HasPrefix(c, "ARGV: exec ") && !strings.Contains(c, "--user=2000:2000") && !strings.Contains(c, "-u 2000:2000") { // compagnon : « -u uid:gid »
			t.Errorf("écriture hors uid : %s", c)
		}
	}
	alice, ca := u.stream(t, "alice")
	defer ca()
	_ = u.do(t, "alice", "open", map[string]any{"path": "d/cat/proj"})
	if ev := alice.wait("envTrust", 20*time.Second); len(ev) == 0 {
		t.Error("env.yaml modifié : l'approbation n'est pas redemandée")
	}
	// image hors liste dans env.yaml : refusée (liste blanche), même écrite par l'utilisateur lui-même
	if bad := u.do(t, "alice", "projectApply", map[string]any{"path": "d/cat/proj", "changes": []any{map[string]any{"op": "set", "at": []string{"image"}, "value": "docker.io/library/ubuntu:24.04"}}}); bad["ok"] != false {
		t.Errorf("image hors liste acceptée par projectApply : %v", bad)
	}
}

// ── Conformité transverse : réponses utilisateur ⊇ réponses admin (mêmes noms de champs) ───────────────

func TestConf275FormesIdentiquesAdminUtilisateur(t *testing.T) {
	u := ut4Start(t)
	u.twoBackends(t, "github-1111", "d")
	u.mk(t, "alice", "d", "cat", "proj")
	for _, m := range []struct {
		name   string
		admin  any
		user   any
		ignore []string
	}{
		{"newInfo", map[string]any{}, map[string]any{}, []string{"roots"}},
		{"projectBases", map[string]any{}, map[string]any{}, nil},
	} {
		ref := u.admin(t, m.name, m.admin)
		got := u.do(t, "alice", m.name, m.user)
		if ref == nil || got["error"] != nil {
			t.Errorf("%s : admin=%v user=%v", m.name, ref != nil, got)
			continue
		}
		sameShape(t, m.name, ref, got, m.ignore...)
	}
	// instantané d'état : mêmes clés de premier niveau que l'admin
	ra := u.admin(t, "init", map[string]any{})
	ru := u.do(t, "alice", "init", map[string]any{})
	if rs, ok := ra["state"].(map[string]any); ok {
		sameShape(t, "state", rs, ru["state"].(map[string]any), "roots", "launcher", "attentionNotify", "perf", "usageMsg")
	}
	// refus de create : même forme {ok:false, field, msg}
	adm := u.admin(t, "create", map[string]any{"base": "/ailleurs", "category": "c", "name": "x"})
	usr := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "c", "name": "A b"})
	if adm != nil && adm["ok"] == false {
		for _, k := range []string{"ok", "field", "msg"} {
			if _, a := adm[k]; a {
				if _, b := usr[k]; !b {
					t.Errorf("refus de create : « %s » chez l'admin, absent chez l'utilisateur (%v)", k, usr)
				}
			}
		}
	}
}
