package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #328 (LOT-4) : format unique des paquets et délais du démarrage — le settings.js RÉEL est exécuté par node.
func TestClientPaquetsEtDelais328(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "packages_timeouts328.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #328 : défauts et bornes affichés par l'UI = ceux du backend (core.EnvTimeouts, source de vérité).
func TestClientDelaisAlignesSurBackend328(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "packages_timeouts328.js"), filepath.Join(wd, "frontend", "settings.js"), "fields").Output()
	if err != nil {
		t.Fatalf("simulation : %v", err)
	}
	var fields []struct {
		Key           string
		Def, Min, Max int
	}
	i := len(out) - 1
	for i > 0 && out[i-1] != '\n' {
		i--
	}
	if err := json.Unmarshal(out[i:], &fields); err != nil || len(fields) != 3 {
		t.Fatalf("champs illisibles : %v %q", err, out)
	}
	for _, f := range fields {
		if got := (core.EnvTimeouts{}).Effective(f.Key); got != f.Def {
			t.Errorf("%s : défaut UI %d, backend %d", f.Key, f.Def, got)
		}
		base := core.EnvTimeouts{}
		if f.Key == "setup" {
			base["setup_command"] = 10 // l'ordre setup ≥ setup_command ne doit pas masquer la borne
		} else if f.Key == "setup_command" {
			base["setup"] = 3600
		}
		with := func(v int) error {
			m := core.EnvTimeouts{}
			for k, x := range base {
				m[k] = x
			}
			m[f.Key] = v
			return m.Validate()
		}
		if with(f.Min) != nil || with(f.Max) != nil || with(f.Min-1) == nil || with(f.Max+1) == nil {
			t.Errorf("%s : bornes UI %d–%d différentes du backend", f.Key, f.Min, f.Max)
		}
	}
}

// #328 (cosmétique) : « Rafraîchir (F5) » en permanence dans l'en-tête de la carte projet ; l'ancien libellé « démarrer et rafraîchir » a disparu.
func TestClientBoutonRafraichir328(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "démarrer et rafraîchir") {
		t.Error("ancien libellé « démarrer et rafraîchir » encore présent")
	}
	if !strings.Contains(s, "rf.title = 'Rafraîchir (F5) — démarre le projet s\\'il est arrêté'") || !strings.Contains(s, "pk.firstChild.append(rf, mb)") {
		t.Error("bouton Rafraîchir permanent absent de l'en-tête de la carte Projet")
	}
}

// #342 : « Réglages du projet… » seul ouvre la page de config du projet ; plus d'entrées « Environnement du conteneur… » ni « Couleur… » dans le menu contextuel.
func TestClientMenuProjetSansDoublons342(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, bad := range []string{"it('Environnement du conteneur…'", "it('Couleur…'"} {
		if strings.Contains(s, bad) {
			t.Errorf("entrée de menu supprimée encore présente : %s", bad)
		}
	}
	if !strings.Contains(s, "it('⚙ Réglages du projet…'") {
		t.Error("« Réglages du projet… » absent du menu")
	}
}

// #342 : liste figée des entrées du menu contextuel du projet (identique admin / utilisateur, ouvert / arrêté) et du menu dégradé.
func TestClientMenuProjetListeFigee342(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "function showProjectMenu(")
	j := strings.Index(s, "$('tree').addEventListener('contextmenu'")
	if i < 0 || j < i {
		t.Fatal("showProjectMenu introuvable")
	}
	body := s[i:j]
	var got []string
	for _, l := range strings.Split(body, "\n") {
		for _, p := range strings.Split(l, "it('")[1:] {
			got = append(got, p[:strings.Index(p, "'")])
		}
	}
	want := []string{"Ouvrir", "⟳ Rafraîchir", "Purger…", "Ouvrir", "Fermer", "⟳ Rafraîchir", "Forcer la fermeture…", "⇄ Déplacer / renommer…", "⚙ Réglages du projet…"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("entrées du menu : %v, attendu %v", got, want)
	}
	if strings.Contains(body, "whoSpace") {
		t.Error("le menu ne doit plus dépendre de l'espace (admin / utilisateur identiques)")
	}
	if !strings.Contains(body, "!(r.open || (r.dot && r.dot.icon && r.dot.icon !== '○'))") {
		t.Error("« Fermer » doit rester grisé quand le projet n'est pas ouvert")
	}
}

// #337 : bandeau de rafraîchissement d'un projet d'utilisateur — étape en cours visible pendant l'appel, échec nommé conservé.
func TestClientBandeauRafraichir337(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, need := range []string{"['start', 'ctr', 'git']", "usr && i === 0 ? 'run'", "done: true, msg: r.msg || 'rafraîchissement impossible'"} {
		if !strings.Contains(s, need) {
			t.Errorf("bandeau #337 : %q absent", need)
		}
	}
}

// #353 (tâche 9) : la ligne de l'arbre affiche l'action en cours sur un projet fermé (filesOp read / write) ; plus aucune trace du mode « fichiers » choisi par l'utilisateur.
func TestClientLigneFilesOp353(t *testing.T) {
	app, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, need := range []string{"r.filesOp === 'read'", "r.filesOp === 'write'", "lecture…", "écriture…"} {
		if !strings.Contains(string(app), need) {
			t.Errorf("ligne de l'arbre : %q absent", need)
		}
	}
	set, err := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"pjStartFiles", "projectStart", "filesOnly", "PJ_STOPPED_IMG", "ctrState", "envActions", "Démarrer (fichiers seulement)"} {
		if strings.Contains(string(set), gone) || strings.Contains(string(app), gone) {
			t.Errorf("reste du mode « fichiers » à retirer : %q", gone)
		}
	}
}
