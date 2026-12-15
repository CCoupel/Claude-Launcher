package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #275 (retour GATE) : l'arbre d'un utilisateur n'a aucun niveau « backend » ; celui de l'admin est inchangé — app.js RÉEL exécuté par node.
func TestClientArbreUtilisateurSansNiveauBackend275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_tree.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #275 : aucun substitut — l'utilisateur réutilise `newProject`, `renderCards` et `stPageProjet`, jamais une version réduite.
func TestAucunSubstitutUtilisateur275(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	sets, err := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"function newUserProject", "function renderUserCard", "function pjUserTail"} {
		if strings.Contains(string(b)+string(sets), sub) {
			t.Errorf("%s : substitut d'un composant de l'admin (réutiliser newProject, renderCards, stPageProjet)", sub)
		}
	}
}

// #275 (règle permanente) : le multiuser ne change PAS les écrans de l'admin. Gardes sur les composants partagés : la grille du
// dialogue « Nouveau projet » garde sa cellule vide d'origine, le style de la ligne « aucun projet » n'est pas touché, et les messages
// « aucun changement à enregistrer » valent pour toutes les identités (v8) ; les capacités de l'admin restent rendues.
func TestEcransAdminInchanges275(t *testing.T) {
	app, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	set, err := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join("frontend", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(app), "const w = el('div', 'fe err'); f.append(el('span', ''), w); return w; };") {
		t.Error("dialogue « Nouveau projet » : la cellule vide d'origine de la grille (span + .fe) doit rester pour l'admin")
	}
	if strings.Contains(string(css), ".row.empty { position: static") {
		t.Error("style.css : la ligne « aucun projet » de l'admin ne doit pas être restylée")
	}
	// v8 : « aucun changement à enregistrer » vaut pour TOUTES les identités (aucune garde d'identité sur ces lignes)
	for i, l := range strings.Split(string(set), "\n") {
		if strings.Contains(l, "aucun changement à enregistrer") && (strings.Contains(l, "stUserSpace()") || strings.Contains(l, "stAdmin()")) {
			t.Errorf("settings.js:%d : « aucun changement à enregistrer » ne doit dépendre d'aucune identité : %s", i+1, strings.TrimSpace(l))
		}
	}
	// les écrans de l'admin restent ceux de la v7 : ses capacités (réglées par `stAdmin()`) sont toujours rendues
	for _, want := range []string{
		"['Contexte', r1Adm(", "['Volumes', r1Adm(", "['Répartition', stCheck(", "['Stockage partagé', stArea(", "['Moteur', stSelect(", // fiche backend : champs de capacité
		"if (stAdmin()) { const txt = el('button', 'btn sm', 'Éditer en JSON')", // « Éditer en JSON » du projet (#408) (admin seul en v7.2.0)
		"admin: [['Administration 🛡', [['plateforme', 'Plateforme'], ['comptes', 'Comptes'], ['poste', 'Ce poste'], ['maquettes', 'Serveur de maquettes'], ['web', 'Interface web']]]]", // espace Administration
	} {
		if !strings.Contains(string(set), want) {
			t.Errorf("settings.js : écran de l'admin amputé, il manque : %s", want)
		}
	}
	for _, gone := range []string{"jamais chez l'admin"} {
		if strings.Contains(string(set), gone) {
			t.Errorf("settings.js : libellé périmé : %s", gone)
		}
	}
}

// #275 (GATE LOT-3.2) : aucune pastille de backend sur les projets de l'utilisateur — l'écran est celui de l'admin.
func TestAucunePastilleBackendSurLesProjets275(t *testing.T) {
	for _, f := range []string{"app.js", "style.css"} {
		b, err := os.ReadFile(filepath.Join("frontend", f))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "bepill") {
			t.Errorf("%s : pastille de backend (bepill) sur un projet — jamais demandée", f)
		}
	}
}

// #275 (GATE LOT-3.2) : copier-coller d'un terminal de projet d'utilisateur — app.js RÉEL exécuté par node, serveur « unavailable » ou en erreur.
func TestClientCopierCollerUtilisateur275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "clipboard_user.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #275 : menu contextuel d'un projet — pas de « Changer de backend… » pour l'utilisateur (déplacement entre backends hors périmètre), admin inchangé ; app.js RÉEL sous node.
func TestMenuProjetSansChangerDeBackendUtilisateur275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "project_menu.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #281 (J6a) : boîte GitHub de l'utilisateur (rendue dans la page Launcher de l'admin, groupe « github » sans clé) — settings.js RÉEL sous node.
func TestClientBoiteGithubUtilisateur281(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_github.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if !strings.Contains(string(b), "launcher: stPageConf, plateforme: stPageConf, comptes: stPageComptes, conteneurs: stPageEnv") {
		t.Error("les pages Launcher et Conteneurs de l'utilisateur sont celles de l'admin (stPageConf / stPageEnv), filtrées par le serveur (#281 cycle 2)")
	}
}

// #281 (J6b) : alertes, consommation (usage/usageMsg/stale) et connexion claude.ai rendues par le même renderHead pour l'admin et l'utilisateur.
func TestClientParitéEnTêteAdminUtilisateur281(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "head_parity.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #281 (J3) : carte Milestone d'un projet d'utilisateur — milestoneMsg affiché quand la lecture des milestones échoue.
func TestClientMilestoneMsgUtilisateur281(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "milestone_msg.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #281 (GATE cycle 2) : r1Lock ne verrouille pas les pages Launcher / Conteneurs d'un utilisateur dont le serveur sert ces kinds (access.deny sans eux).
func TestClientR1LockUtilisateur281(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "r1_lock_user.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #285 (C8, M1 A) : onglets d'espace et rail de la fenêtre de réglages par rôle, Launcher scindé (communs / Plateforme) — settings.js RÉEL sous node.
func TestClientEspacesReglages285(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "settings_spaces285.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #285 : boîte d'approbation — variables d'environnement (nom, valeur, origine, « refusée ») et compteur de risque, même composant pour l'admin et l'utilisateur.
func TestClientApprobationVariables285(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "env_trust_vars.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #285 (GATE cycle 3) : navigation de la fenêtre de réglages — onglets d'espace et rubriques, vrai openSettings et modèles RÉELS d'un launcher admin ; une page en exception
// ne fige ni le rail ni les onglets. settings.js RÉEL sous node.
func TestClientNavigationReglages285(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "settings_nav285.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #286 (LOT-4, D4) : boîte « Claude (consommation) » du jeton setup-token — settings.js RÉEL sous node, minuteries strictes ; admin sans boîte.
func TestClientBoiteClaudeUtilisateur286(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_claude286.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #259 (LOT-5, R3) : états d'un backend dans l'interface (colonne État, « En pause », arbre, onglet déconnecté, alerte non masquable) — settings.js et app.js RÉELS sous node.
func TestClientEtatsBackend259(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "backend_ui259.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// Œil du masquage (#188, #209) sur la carte Team d'un projet d'utilisateur : app.js RÉEL sous node, minuteries strictes (la carte serveur porte teamHead.hideIdle : userhideeye_test.go).
func TestClientOeilMasquageUtilisateur(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "hide_eye_user.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// Erreur liée à un projet (#259, retour QUALIF) : message « cat/proj : erreur » cliquable, projet signalé et visible dans l'arbre ; app.js RÉEL sous node, minuteries strictes.
func TestClientErreurNommeLeProjet(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "proj_error.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}
