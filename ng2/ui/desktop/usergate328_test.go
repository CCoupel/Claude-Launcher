package desktop

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// GATE LOT-4 (#328), retours de l'utilisateur sur QUALIF 7.1.1.6 — TDD, rouges avant correctif :
//  (2) l'édition de l'env.yaml du projet ne dépend ni de l'état arrêté/démarré ni d'une session : ni lecture seule, ni « doit être démarré » ;
//      un enregistrement par l'interface re-scelle l'approbation (pas de nouvelle question à l'ouverture) ;
//  (3) un `.claude-launcher/env.yaml` écrit à la main (`packages: [vim]`) apparaît dans le modèle de l'interface, est soumis à approbation,
//      puis `vim` est transmis au démarrage ; un fichier modifié hors interface redemande l'approbation.
// Faux docker à état (ut4) : le fichier du projet est `u.files/env.yaml` (le faux docker ne distingue pas `.claude-launcher/` du nom de base) ; le
// chemin lu ou écrit est vérifié dans le journal des appels.

const envDir328 = ".claude-launcher/env.yaml"

func envPkgs328(t *testing.T, ps map[string]any) []string {
	t.Helper()
	m, _ := ps["env"].(map[string]any)
	l, _ := m["packages"].([]any)
	var out []string
	for _, x := range l {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func has328(l []string, w string) bool {
	for _, x := range l {
		if x == w || strings.HasSuffix(x, ":"+w) {
			return true
		}
	}
	return false
}

func pkgChange328(mt any, pkgs ...any) map[string]any {
	return map[string]any{"mtime": mt, "changes": []any{map[string]any{"op": "set", "at": []string{"packages"}, "value": pkgs}}}
}

func envFile328(u *ut4) string {
	b, _ := os.ReadFile(filepath.Join(u.files, "env.yaml"))
	return string(b)
}

func trustState328(ps map[string]any) string {
	m, _ := ps["envTrust"].(map[string]any)
	s, _ := m["state"].(string)
	return s
}

func openReady328(t *testing.T, u *ut4) {
	t.Helper()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
}

func stopped328(t *testing.T, u *ut4) {
	t.Helper()
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true {
		t.Fatalf("close : %v", r)
	}
}

func sessions328(u *ut4) int { return strings.Count(u.calls(), "new-session") }

func noLock328(t *testing.T, when string, ps map[string]any) {
	t.Helper()
	if ps["envLocked"] == true || ps["envLockReason"] != "" && ps["envLockReason"] != nil {
		t.Errorf("%s : environnement verrouillé (envLocked=%v, raison %q)", when, ps["envLocked"], ps["envLockReason"])
	}
	if strings.Contains(strings.ToLower(fmt.Sprint(ps["envLockReason"])), "démarr") {
		t.Errorf("%s : raison « démarrer le projet » affichée : %v", when, ps["envLockReason"])
	}
}

// (#339, décision GATE) Projet ARRÊTÉ : rien n'est lu ni démarré à l'affichage ; UN SEUL message non contradictoire ; champs verrouillés ; aucun
// enregistrement n'est refusé « après coup » (le verrou est annoncé, pas découvert à la sauvegarde).
func TestGate328ProjetArreteMessageUniqueSansDemarrage(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [tree]\n"), 0o644)
	before := len(strings.Split(u.calls(), "\n"))
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	why := fmt.Sprint(ps["envLockReason"])
	if ps["envLocked"] != true || !strings.Contains(why, "Projet arrêté") || !strings.Contains(why, "Démarre-le pour le modifier") {
		t.Errorf("message unique attendu « Projet arrêté : l'environnement est un fichier du projet. Démarre-le pour le modifier. » : locked=%v %q", ps["envLocked"], why)
	}
	if ps["ctrState"] != "stopped" || !strings.Contains(fmt.Sprint(ps["envActions"]), "startFiles") || !strings.Contains(fmt.Sprint(ps["envActions"]), "open") {
		t.Errorf("projet arrêté : ctrState=%v envActions=%v (attendu stopped, [startFiles open])", ps["ctrState"], ps["envActions"])
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")}); r["ok"] == true || r["code"] != "stopped" {
		t.Errorf("enregistrement projet arrêté : refus code « stopped » attendu : %v", r)
	}
	for _, bad := range []string{"F5", "lecture seule", "doit être"} {
		if strings.Contains(why, bad) {
			t.Errorf("message contradictoire (%q) : %q", bad, why)
		}
	}
	for _, l := range strings.Split(u.calls(), "\n")[before-1:] {
		if strings.Contains(l, "ARGV: start ") || strings.Contains(l, "ARGV: restart ") || strings.Contains(l, "new-session") {
			t.Errorf("démarrage déclenché par l'affichage des réglages : %s", l)
		}
	}
}

// (2) Projet DÉMARRÉ (session ouverte) : ni lecture seule ni refus ; l'enregistrement réussit.
func TestGate328EditionEnvProjetDemarre(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	noLock328(t, "démarré", ps)
	if d := u.do(t, "alice", "configOpen", map[string]any{"kind": "project-env", "path": p4}); d["readOnly"] == true {
		t.Errorf("éditeur YAML en lecture seule (projet démarré) : %v", d)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || !strings.Contains(envFile328(u), "vim") {
		t.Fatalf("enregistrement projet démarré : %v\n%s", r, envFile328(u))
	}
}

// (2) Un enregistrement par l'interface re-scelle l'approbation : l'état reste « accepted », l'ouverture suivante ne pose AUCUNE question.
func TestGate328EnregistrementResceLApprobation(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	alice, ca := u.stream(t, "alice")
	defer ca()
	openReady328(t, u) // conteneur en marche : le paramétrage est possible
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true {
		t.Fatalf("enregistrement : %v", r)
	}
	if r["sealed"] != true {
		t.Errorf("réponse projectApply : sealed:true attendu (approbation re-scellée) : %v", r)
	}
	if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "accepted" {
		t.Errorf("approbation après enregistrement = %q, attendu accepted (re-scellée)", st)
	}
	if strings.Contains(fmt.Sprint(r["note"]), "redemandée") {
		t.Errorf("note « approbation redemandée » alors qu'elle est re-scellée : %v", r["note"])
	}
	// fermer puis rouvrir : aucune question d'approbation (le faux docker ne simule pas la phase « env » : on observe l'absence de question)
	stopped328(t, u)
	n := len(alice.named("envTrust"))
	u.do(t, "alice", "open", map[string]any{"path": p4})
	time.Sleep(4 * time.Second)
	if len(alice.named("envTrust")) != n {
		t.Error("nouvelle question d'approbation à l'ouverture après un enregistrement par l'interface")
	}
}

// (#339) Template non approuvé : l'enregistrement du projet re-scelle SON fichier mais l'approbation reste « en attente » (le sceau couvre aussi le template).
func TestGate328TemplateNonApprouveResteEnAttente(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	_ = os.WriteFile(filepath.Join(u.files, "env-template.yaml"), []byte("setup: [echo tpl]"+"\n"), 0o644) // template arrivé hors interface
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true {
		t.Fatalf("enregistrement : %v", r)
	}
	if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "pending" {
		t.Errorf("template non approuvé : approbation = %q, attendu pending", st)
	}
}

// (#339) Conflit par condensé : un env.yaml modifié depuis l'affichage n'est pas écrasé.
func TestGate328ConflitParCondense(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	mt := ps["envMtime"]
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [ailleurs]\n"), 0o644)
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(mt, "vim")})
	env, _ := r["env"].(map[string]any)
	if r["ok"] == true || env["conflict"] != true {
		t.Fatalf("conflit attendu : %v", r)
	}
	if f := envFile328(u); !strings.Contains(f, "ailleurs") || strings.Contains(f, "vim") {
		t.Errorf("fichier écrasé malgré le conflit : %q", f)
	}
}

// (3) env.yaml écrit à la main (jamais approuvé) : visible dans le modèle de l'interface (arrêté), état « pending », puis question à l'ouverture.
func TestGate328EnvEcritAlaMainRemonteEtApprobation(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u) // conteneur en marche : le fichier est lisible (projet arrêté : rien n'est lu à l'affichage)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [vim]\n"), 0o644)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if !has328(envPkgs328(t, ps), "vim") {
		t.Fatalf("packages [vim] écrits à la main non remontés dans le modèle : %v", ps["env"])
	}
	if st := trustState328(ps); st != "pending" {
		t.Errorf("fichier écrit hors interface : approbation = %q, attendu pending", st)
	}
	stopped328(t, u)
	alice, ca := u.stream(t, "alice")
	defer ca()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	evs := alice.wait("envTrust", 20*time.Second)
	if len(evs) == 0 {
		t.Fatalf("aucune question d'approbation pour un env.yaml écrit à la main :\n%s", u.calls())
	}
	data, _ := evs[0]["data"].(map[string]any)
	if !strings.Contains(fmt.Sprint(data), "vim") {
		t.Errorf("la question d'approbation ne montre pas les paquets : %v", data)
	}
}

// (3) Après approbation, vim est TRANSMIS au démarrage (canal d'environnement du conteneur) ; modifié hors interface ensuite : approbation redemandée.
func TestGate328VimTransmisPuisModifieHorsInterface(t *testing.T) {
	// le faux conteneur annonce la phase « env » (stockage prêt) et capture le dépôt de l'environnement du projet (stdin → <marqueurs>/env)
	u := ut4StartWith(t, `      *"env.new"*) cat > "$F/delivered-env"; cat "$F/delivered-env" >> "$F/deposits.log"; echo "---" >> "$F/deposits.log" ;;
      *"test -f "*"/ready"*) [ -f "$F/delivered-env" ] ;;
      *"/phase"*) if [ -f "$F/delivered-env" ]; then echo ready; else echo env; fi ;;`)
	// un vrai conteneur repart en phase « env » après start/restart : le faux oublie le dépôt précédent
	if b, err := os.ReadFile(filepath.Join(u.dir, "docker")); err == nil {
		x := strings.Replace(string(b), "  start) lock;", "  restart) rm -f \"$F/delivered-env\" \"$F/env-fp\" ;;\n  start) rm -f \"$F/delivered-env\"; lock;", 1)
		if x == string(b) {
			t.Fatal("faux docker : branche start introuvable")
		}
		_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(x), 0o755)
	}
	u.create(t)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [vim]\n"), 0o644)
	alice, ca := u.stream(t, "alice")
	defer ca()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	evs := alice.wait("envTrust", 20*time.Second)
	if len(evs) == 0 {
		t.Fatalf("aucune question d'approbation :\n%s", u.calls())
	}
	data, _ := evs[0]["data"].(map[string]any)
	sha, _ := data["sha"].(string)
	if r := u.do(t, "alice", "envTrustAnswer", map[string]any{"path": p4, "choice": "accept", "sha": sha}); r["error"] != nil {
		t.Fatalf("accept : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if b, err := os.ReadFile(filepath.Join(u.files, "delivered-env")); err != nil || !strings.Contains(string(b), "vim") {
		dl, _ := os.ReadFile(filepath.Join(u.files, "deposits.log"))
		t.Errorf("vim non transmis au démarrage (dépôts : %q, %v) :\n%s", dl, err, short(u.calls()))
	}
	// modification hors interface (éditeur, git pull) pendant que le conteneur tourne → approbation redemandée à la réouverture
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [vim, tree]\n"), 0o644)
	if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "pending" {
		t.Errorf("fichier modifié hors interface : approbation = %q, attendu pending", st)
	}
	stopped328(t, u)
	n := len(alice.named("envTrust"))
	u.do(t, "alice", "open", map[string]any{"path": p4})
	deadline := time.Now().Add(15 * time.Second)
	for len(alice.named("envTrust")) == n && time.Now().Before(deadline) {
		time.Sleep(150 * time.Millisecond)
	}
	if len(alice.named("envTrust")) == n {
		t.Error("aucune nouvelle question d'approbation après modification hors interface")
	}
}

func short(c string) string {
	var k []string
	for _, l := range strings.Split(c, "\n") {
		if strings.HasPrefix(l, "ARGV:") {
			if len(l) > 160 {
				l = l[:160]
			}
			k = append(k, l)
		}
	}
	return strings.Join(k, "\n")
}

// ── #340 : « Démarrer (fichiers seulement) » ──

// filesOnlyDock328 : démarre le faux docker d'ut4, apprend au « cp - ctr:/etc » à capturer le marqueur et à annoncer la phase « files » ensuite.
func filesOnlyDock328(t *testing.T) *ut4 {
	t.Helper()
	u := ut4StartWith(t, `      *"/phase"*) if [ -f "$F/cp.tar" ]; then echo files; else echo env; fi ;;
      *"test -f "*"/ready"*) [ ! -f "$F/cp.tar" ] ;;`)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "  cp) [ -f", `  cp) if [ "$2" = - ]; then cat > "$F/cp.tar"; echo "cp-marker" >> "$S.events"; else [ -f`, 1)
	s = strings.Replace(s, `tar -C "$F" -cf - state.json || exit 1 ;;`, `tar -C "$F" -cf - state.json || exit 1; fi ;;`, 1)
	// l'état « en marche » suit le fichier d'état (le faux répondait toujours « true » : le moteur relit désormais l'état sous verrou, F6)
	s = strings.Replace(s, `echo "$l|true" ;;`, `if grep -q "^$n|running|" "$S"; then echo "$l|true"; else echo "$l|false"; fi ;;`, 1)
	if s == string(b) || !strings.Contains(s, `|false"; fi ;;`) {
		t.Fatal("faux docker : branches cp / inspect introuvables")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	return u
}

// Sans filesOnly:true l'action est refusée (le démarrage complet est « Ouvrir ») ; projet démarré : sans effet.
func TestGate340ProjectStartExigeFilesOnly(t *testing.T) {
	u := filesOnlyDock328(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	if r := u.do(t, "alice", "projectStart", map[string]any{"path": p4}); r["ok"] == true {
		t.Errorf("projectStart sans filesOnly accepté (démarrage complet par un réglage) : %v", r)
	}
	if strings.Contains(u.calls(), "new-session") && sessions328(u) > 1 {
		t.Error("session créée par projectStart")
	}
}

// Sur action explicite : le projet arrêté démarre « fichiers seulement » (marqueur déposé, aucune session), puis l'environnement devient éditable.
func TestGate340DemarrerFichiersSeulementPuisEdition(t *testing.T) {
	u := filesOnlyDock328(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	before := sessions328(u)
	r := u.do(t, "alice", "projectStart", map[string]any{"path": p4, "filesOnly": true})
	if r["ok"] != true || r["ctrState"] != "files" {
		t.Fatalf("démarrage fichiers seulement : %v\n%s", r, short(u.calls()))
	}
	if b, _ := os.ReadFile(u.state + ".events"); !strings.Contains(string(b), "cp-marker") {
		t.Errorf("marqueur /etc/cl-files-only non déposé :\n%s", short(u.calls()))
	}
	if sessions328(u) != before {
		t.Error("session claude créée par le démarrage fichiers seulement")
	}
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	noLock328(t, "fichiers seulement", ps)
	if ps["ctrState"] != "files" {
		t.Errorf("ctrState après démarrage fichiers seulement = %v, attendu files", ps["ctrState"])
	}
	r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || !strings.Contains(envFile328(u), "vim") {
		t.Errorf("édition en mode fichiers seulement : %v", r)
	}
	if sessions328(u) != before {
		t.Error("session créée par l'enregistrement")
	}
}

// ── #337 : Rafraîchir un projet arrêté ──

// slowDock337 : les exec « true » (attente du conteneur) échouent les n premières fois — conteneur lent à répondre.
func slowDock337(t *testing.T, n int) *ut4 {
	t.Helper()
	u := ut4Start(t)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	patch := fmt.Sprintf(`  exec)
    case "$*" in *" true") c=$(cat "$F/tcount" 2>/dev/null || echo 0); echo $((c+1)) > "$F/tcount"; [ "$c" -ge %d ] || exit 1 ;; esac
    ctr=""`, n)
	s := strings.Replace(string(b), "  exec)\n    ctr=\"\"", patch, 1)
	if s == string(b) {
		t.Fatal("faux docker : branche exec introuvable")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	return u
}

// Le refresh d'un projet arrêté ne répond PAS avant que le conteneur réponde ; étapes dans l'ordre ; l'état est relu ensuite.
func TestRefresh337ArreteAttendLeConteneur(t *testing.T) {
	u := slowDock337(t, 2)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	alice, ca := u.stream(t, "alice")
	defer ca()
	start := time.Now()
	r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4})
	if d := time.Since(start); d < 2*time.Second {
		t.Errorf("réponse après %s : le conteneur lent n'a pas été attendu", d)
	}
	if r["ok"] != true || r["started"] != true || fmt.Sprint(r["steps"]) != "[start wait state]" {
		t.Fatalf("refresh projet arrêté : %v (attendu ok, started, steps [start wait state])", r)
	}
	evs := alice.named("refresh")
	if len(evs) == 0 {
		t.Fatal("aucun évènement d'avancement « refresh »")
	}
	for i, e := range evs[:len(evs)-1] {
		if d, _ := e["data"].(map[string]any); d["done"] == true {
			t.Errorf("évènement %d déjà terminé avant la fin : %v", i, d)
		}
	}
	last, _ := evs[len(evs)-1]["data"].(map[string]any)
	if last["done"] != true || strings.Contains(fmt.Sprint(last["steps"]), "err") {
		t.Errorf("dernier évènement : done:true sans erreur attendu : %v", last)
	}
	ids := []string{}
	if st, _ := last["steps"].([]any); true {
		for _, x := range st {
			ids = append(ids, fmt.Sprint(x.(map[string]any)["id"]))
		}
	}
	if fmt.Sprint(ids) != "[start ctr git]" {
		t.Errorf("étapes = %v, attendu [start ctr git]", ids)
	}
}

// Projet en marche : rafraîchissement simple et rapide (aucun démarrage, aucune attente d'exec).
func TestRefresh337EnMarcheRapide(t *testing.T) {
	u := slowDock337(t, 100) // tout exec « true » échouerait : il ne doit pas être tenté
	u.create(t)
	openReady328(t, u)
	before := strings.Count(u.calls(), "ARGV: start ")
	start := time.Now()
	r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4})
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("rafraîchissement d'un projet en marche : %s", d)
	}
	if r["ok"] != true || r["started"] == true || strings.Contains(fmt.Sprint(r["steps"]), "start") {
		t.Errorf("projet en marche : %v", r)
	}
	if strings.Count(u.calls(), "ARGV: start ") != before {
		t.Error("démarrage d'un projet déjà en marche")
	}
}

// #337 (ae36631) : le conteneur ne répond pas dans le délai → {ok:false, phase:"ctr"}, message fixe, cause au journal seulement.
func TestRefresh337ConteneurMuetPhaseCtrMessageFixe(t *testing.T) {
	u := slowDock337(t, 1000) // tout exec « true » échoue
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	defer core.SetExecReadyWaitForTest(1500 * time.Millisecond)()
	var jr bytes.Buffer
	log.SetOutput(&jr)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	alice, ca := u.stream(t, "alice")
	defer ca()
	r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4})
	if r["ok"] != false || r["phase"] != "ctr" {
		t.Fatalf("échec nommé phase ctr attendu : %v", r)
	}
	if r["msg"] != "le conteneur du projet ne répond pas encore : réessaie dans un instant" {
		t.Errorf("message fixe attendu : %v", r["msg"])
	}
	evs := alice.named("refresh")
	if len(evs) == 0 {
		t.Fatal("aucun évènement refresh")
	}
	last, _ := evs[len(evs)-1]["data"].(map[string]any)
	if last["done"] != true || !strings.Contains(fmt.Sprint(last["steps"]), "err") {
		t.Errorf("dernier évènement : done:true avec une étape en erreur attendu : %v", last)
	}
	if !strings.Contains(jr.String(), "conteneur non joignable") {
		t.Errorf("cause absente du journal : %q", jr.String())
	}
}

// #337 (46c011e) : l'état git n'a pas pu être relu (exec en échec APRÈS que le conteneur a répondu) → ok:true + warning FIXE, étape git en erreur, cause au journal seulement.
func TestRefresh337EtatNonRelu(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	b, _ := os.ReadFile(filepath.Join(u.dir, "docker"))
	s := strings.Replace(string(b), "  exec)\n    ctr=\"\"", "  exec)\n    case \"$*\" in *state.json*|*git*) [ -f \"$F/failmeta\" ] && { echo \"CANARY-ENGINE tcp://10.7.7.7:2376\" >&2; exit 125; } ;; esac\n    ctr=\"\"", 1)
	if s == string(b) {
		t.Fatal("faux docker : branche exec introuvable")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	_ = os.WriteFile(filepath.Join(u.dir, "files", "failmeta"), nil, 0o644)
	var jr bytes.Buffer
	log.SetOutput(&jr)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	alice, ca := u.stream(t, "alice")
	defer ca()
	r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4})
	if r["ok"] != true || r["warning"] != "état du projet non relu (voir le journal du launcher)" {
		t.Fatalf("ok:true + warning fixe attendus : %v", r)
	}
	if strings.Contains(fmt.Sprint(r), "CANARY") || strings.Contains(fmt.Sprint(r), "10.7.7.7") {
		t.Errorf("texte du moteur dans la réponse : %v", r)
	}
	evs := alice.named("refresh")
	if len(evs) == 0 {
		t.Fatal("aucun évènement refresh")
	}
	last, _ := evs[len(evs)-1]["data"].(map[string]any)
	if last["done"] != true || strings.Contains(fmt.Sprint(last["msg"]), "CANARY") {
		t.Errorf("dernier évènement : %v", last)
	}
	if !strings.Contains(jr.String(), "état non relu") || strings.Contains(jr.String(), "10.7.7.7") {
		t.Errorf("cause absente du journal : %q", jr.String())
	}
}

// #345 : `delete` d'une clé ABSENTE (packages_by_manager) dans projectApply.env → refus nommé « introuvable », fichier inchangé, lot entier refusé (transactionnel : le set valide du même lot n'est pas écrit).
func TestGate345ProjectApplyDeleteCleAbsenteRefuseLotEntier(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	before := envFile328(u)
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": map[string]any{"mtime": ps["envMtime"], "changes": []any{
		map[string]any{"op": "set", "at": []string{"packages"}, "value": []any{"vim-345"}},
		map[string]any{"op": "delete", "at": []string{"packages_by_manager"}},
	}}})
	if r["ok"] == true {
		t.Fatalf("delete d'une clé absente accepté : %v", r)
	}
	if !strings.Contains(fmt.Sprint(r), "introuvable") {
		t.Errorf("refus nommé « introuvable » attendu : %v", r)
	}
	if after := envFile328(u); after != before || strings.Contains(after, "vim-345") {
		t.Errorf("fichier modifié par un lot refusé :\n%s\n--- avant ---\n%s", after, before)
	}
	// le même lot SANS le delete absent aboutit
	ps = u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim-345")}); r["ok"] != true || !strings.Contains(envFile328(u), "vim-345") {
		t.Errorf("enregistrement valide refusé : %v", r)
	}
}
