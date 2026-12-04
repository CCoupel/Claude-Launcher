package desktop

import (
	"fmt"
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

// (2) Projet ARRÊTÉ : le modèle, les paquets et l'état de l'environnement sont lus, pas de verrou, aucune session ouverte pour lire.
func TestGate328LectureEnvProjetArrete(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [tree]\n"), 0o644)
	before := sessions328(u)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	noLock328(t, "arrêté", ps)
	if !has328(envPkgs328(t, ps), "tree") || ps["envExists"] != true {
		t.Errorf("arrêté : paquets du projet non lus : %v (envExists=%v)", ps["env"], ps["envExists"])
	}
	if ps["envMtime"] == "" || ps["envMtime"] == nil {
		t.Error("arrêté : jeton d'édition (envMtime) absent")
	}
	if sessions328(u) != before {
		t.Error("une session claude a été créée pour lire l'environnement")
	}
	if !strings.Contains(u.calls(), envDir328) {
		t.Errorf("lecture ailleurs que dans %s :\n%s", envDir328, u.calls())
	}
	if d := u.do(t, "alice", "configOpen", map[string]any{"kind": "project-env", "path": p4}); d["readOnly"] == true {
		t.Errorf("éditeur YAML en lecture seule (projet arrêté) : %v", d)
	}
}

// (2) Projet ARRÊTÉ : l'enregistrement par le formulaire réussit sans message « doit être démarré », écrit à la place officielle, sans session.
func TestGate328EcritureEnvProjetArrete(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	before := sessions328(u)
	mt := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})["envMtime"]
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(mt, "vim", "tree")})
	msg := strings.ToLower(fmt.Sprint(r["msg"]))
	if r["ok"] != true || strings.Contains(msg, "démarr") || strings.Contains(msg, "arrêté") {
		t.Fatalf("enregistrement projet arrêté : %v", r)
	}
	if f := envFile328(u); !strings.Contains(f, "vim") || !strings.Contains(f, "tree") {
		t.Errorf("env.yaml non écrit : %q", f)
	}
	if !strings.Contains(u.calls(), envDir328) {
		t.Errorf("écriture ailleurs que dans %s", envDir328)
	}
	if sessions328(u) != before {
		t.Error("une session claude a été créée pour écrire l'environnement")
	}
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if !has328(envPkgs328(t, ps), "vim") {
		t.Errorf("paquets relus après enregistrement : %v", ps["env"])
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
	for _, state := range []string{"arrêté", "démarré"} {
		t.Run(state, func(t *testing.T) {
			u := ut4Start(t)
			u.create(t)
			alice, ca := u.stream(t, "alice")
			defer ca()
			openReady328(t, u)
			if state == "arrêté" {
				stopped328(t, u)
			}
			ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
			r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
			if r["ok"] != true {
				t.Fatalf("enregistrement : %v", r)
			}
			if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "accepted" {
				t.Errorf("approbation après enregistrement = %q, attendu accepted (re-scellée)", st)
			}
			if strings.Contains(fmt.Sprint(r["note"]), "redemandée") {
				t.Errorf("note « approbation redemandée » alors qu'elle est re-scellée : %v", r["note"])
			}
			if state == "arrêté" {
				n := len(alice.named("envTrust"))
				u.do(t, "alice", "open", map[string]any{"path": p4})
				time.Sleep(4 * time.Second) // le faux docker ne simule pas la phase « env » : on observe l'absence de question, pas « prêt »
				if len(alice.named("envTrust")) != n {
					t.Error("nouvelle question d'approbation à l'ouverture après un enregistrement par l'interface")
				}
			}
		})
	}
}

// (3) env.yaml écrit à la main (jamais approuvé) : visible dans le modèle de l'interface (arrêté), état « pending », puis question à l'ouverture.
func TestGate328EnvEcritAlaMainRemonteEtApprobation(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [vim]\n"), 0o644)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if !has328(envPkgs328(t, ps), "vim") {
		t.Fatalf("packages [vim] écrits à la main non remontés dans le modèle : %v", ps["env"])
	}
	if st := trustState328(ps); st != "pending" {
		t.Errorf("fichier écrit hors interface : approbation = %q, attendu pending", st)
	}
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
	u := ut4StartWith(t, `      *"env.new"*) cat > "$F/delivered-env" ;;
      *"test -f "*"/ready"*) [ -f "$F/delivered-env" ] ;;
      *"/phase"*) if [ -f "$F/delivered-env" ]; then echo ready; else echo env; fi ;;`)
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
		t.Errorf("vim non transmis au démarrage (dépôt <marqueurs>/env : %q, %v) :\n%s", b, err, short(u.calls()))
	}
	// modification hors interface (éditeur, git pull) → approbation redemandée à la réouverture
	stopped328(t, u)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [vim, tree]\n"), 0o644)
	if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "pending" {
		t.Errorf("fichier modifié hors interface : approbation = %q, attendu pending", st)
	}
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
