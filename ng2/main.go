// Draft Go du menu de claude-launcher : même sources de données que le bash
// (conf, arbre de projets, badges git/template, consommation Claude, fenêtres
// tmux), mais rafraîchies en parallèle sans jamais bloquer l'affichage.
package main

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
	"claude-launcher-ng2/ui/desktop"
	"claude-launcher-ng2/ui/tmux"
)

// windowsUnsupported : sous-commandes de la coque tmux (sans objet sous Windows).
var windowsUnsupported = map[string]bool{"shell": true, "nav": true, "state": true, "fixwidth": true,
	"mirror": true, "layout-watch": true, "relayout": true, "ctr-attach": true, "team-set": true}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" { // relevé à blanc (contrat v8 §8) : avant toute initialisation, rien n'est créé ni écrit
		os.Exit(runMigrate(os.Args[2:], os.Stdout, os.Stderr))
	}
	if err := stripRootBaseOption(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := core.ValidateRootBase(); err != nil { // racine invalide : rien n'est créé nulle part
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := stripIdentityOption(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := core.ValidateRemovedSettings(); err != nil { // réglage supprimé en v8 : refus de démarrer, sans repli silencieux
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := platform.HubNameError(); err != nil { // CL_HUB_NAME invalide : erreur au démarrage, rien n'est créé
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := validateStation(); err != nil { // identité du poste invalide : refus de démarrer (contrat v8 §7.1), valeur et source nommées
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if w := core.LoadConfig().GithubTokenResidual(); w != "" { // #288 : jamais écrit en clair, dit nommément
		log.Print(w)
	}
	core.ApplyClaudeConfigDir()
	core.MarkLauncherStart() // identité du binaire au démarrage : « binaire remplacé » (#219)
	cmd := "shell"
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "--") {
		cmd = os.Args[1]
	}
	// options-commandes : ne jamais lancer le hub pour --version / --help
	// (avant : tout argument « --… » ouvrait le launcher)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "--help", "-h":
			cmd = os.Args[1]
		}
	}
	if cmd == "shell" || cmd == "desktop" { // instances longues (hub, exe, pod) : coffre commun, migration du coffre v6.4.0 (#201)
		if _, err := core.MigrateLegacySecrets(); err != nil {
			log.Printf("migration du coffre des secrets : %v", err)
		}
	}
	if cmd == "shell" || cmd == "desktop" { // chiffrement au repos du coffre (#279) : clé de CL_VAULT_KEY_FILE obligatoire si posée, verrou d'instance, migration des jetons en clair
		if err := core.ValidateVaultKey(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		// migration seulement en tenant le verrou d'instance : un démarrage pendant `migrate vault --decrypt` (qui le tient) ne doit pas annuler le retour arrière
		if core.AcquireInstance() {
			core.MigrateVaultAtStartup(log.Printf)
		} else {
			log.Printf("coffre : verrou d'instance tenu ailleurs (autre launcher ou retour arrière) : migration des jetons non lancée")
		}
	}
	platform.CleanupOldExe()  // Windows : .old laissé par une mise à jour (ailleurs : rien)
	platform.CleanupBackups() // une seule sauvegarde .bak-v* gardée (#218)
	if runtime.GOOS == "windows" && cmd == "shell" {
		cmd = "desktop" // Windows : sans argument, l'interface native (#111)
	}
	if runtime.GOOS == "windows" && !(cmd == "desktop" && !slices.Contains(os.Args, "--web")) {
		// exécutable graphique : en ligne de commande, la sortie va à la console
		// de l'invite (la fenêtre, elle, n'en a pas : outils lancés sans console,
		// platform.NoWindow)
		platform.AttachParentConsole()
	}
	if runtime.GOOS == "windows" && windowsUnsupported[cmd] {
		fmt.Fprintf(os.Stderr, "« %s » : coque tmux indisponible sous Windows (interface native : #111) — disponibles : backends, configure, help, version\n", cmd)
		os.Exit(1)
	}
	launch := false
	for _, a := range os.Args[1:] {
		if a == "--launch" {
			launch = true
		}
	}
	var err error
	hubUserSource() // projets conteneur de l'identité du poste (ouverts par l'instance) ; sans identité résolue : le hub reste sur ses dossiers
	switch cmd {
	case "shell":
		if startupUpdate(cmd) {
			core.SelfUpdate()
		}
		core.LinkUsageCache()
		core.ResetUsageBackoff()
		bar := core.StartProgress("Nettoyage des teams")
		core.TeamsProgress = bar.Step
		tmux.CleanupDeadTeams(core.LoadConfig().ResumeMaxAge())
		core.TeamsProgress = nil
		bar.Done()
		err = tmux.RunShell()
	case "nav":
		if os.Getenv("CL_SHELL") == "1" {
			// redémarré par une mise à jour : la coque peut dater d'avant le pane d'infos
			if exe, e := platform.SelfExe(); e == nil {
				_ = tmux.EnsureLayout(exe)
			}
		}
		_, err = tea.NewProgram(tmux.NewModel(launch), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
		if err != nil && os.Getenv("CL_SHELL") == "1" {
			tmux.RecordNavError(err) // le pane se ferme : garder la cause pour la relance
		}
	case "state":
		err = tmux.RunState()
	case "fixwidth":
		tmux.FixWidth()
	case "mirror": // vignette de l'onglet Teamleaders (lancée par tmux)
		if len(os.Args) != 4 {
			err = fmt.Errorf("usage : claude-launcher-ng2 mirror WIN_ID NOM")
		} else {
			err = tmux.RunMirror(os.Args[2], os.Args[3])
		}
	case "layout-watch": // mise en page d'une fenêtre projet (lancée par tmux)
		if len(os.Args) != 5 {
			err = fmt.Errorf("usage : claude-launcher-ng2 layout-watch WIN_ID LEADER_PANE DOSSIER")
		} else {
			tmux.RunLayoutWatch(os.Args[2], os.Args[3], os.Args[4])
		}
	case "relayout":
		if len(os.Args) != 3 {
			err = fmt.Errorf("usage : claude-launcher-ng2 relayout WIN_ID")
		} else {
			tmux.RunRelayout(os.Args[2])
		}
	case "ctr-attach": // fenêtre d'un projet en conteneur (lancée par tmux)
		err = tmux.CtrAttachMain(os.Args[2:])
	case "desktop": // interface native (Wails), ou web (--web) ; défaut sous Windows
		// pas de mise à jour bloquante avant la fenêtre : l'annonce du bandeau
		// (orange → jaune → vert) la prépare, un clic l'installe (startupUpdate)
		core.LinkUsageCache()
		core.ResetUsageBackoff()
		var args []string
		if len(os.Args) > 1 && os.Args[1] == "desktop" {
			args = os.Args[2:]
		} else {
			args = os.Args[1:]
		}
		err = desktop.Run(args)
	case "team-set": // modèle / effort d'un teammate (#250) : lancée par le menu de la carte TEAM
		os.Exit(tmux.RunTeamSet(os.Args[2:], os.Stdout, os.Stderr))
	case "backends":
		err = tmux.RunBackends()
	case "configure":
		err = core.RunConfigure()
	case "help", "--help", "-h":
		err = tmux.RunHelp(len(os.Args) > 2 && os.Args[2] == "--wait")
	case "version", "--version", "-v":
		fmt.Println(core.NgName, core.Version())
	default:
		err = fmt.Errorf("usage : claude-launcher-ng2 [shell|desktop|configure|relayout WIN_ID|help|version]")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// startupUpdate : mise à jour au lancement, avant l'interface (coque tmux :
// oui ; fenêtre native : non, elle passe par son bandeau sans faire attendre
// une fenêtre vide, console cachée).
func startupUpdate(cmd string) bool { return cmd != "desktop" }

// stripRootBaseOption : --root-base <dossier> / --root-base=<dossier>, à n'importe quelle position, est retiré des
// arguments puis reporté dans CL_ROOT_BASE (toute relance la conserve) ; l'option l'emporte sur la variable.
func stripRootBaseOption() error {
	var rest []string
	rest = append(rest, os.Args[0])
	val, set := "", false
	missing := fmt.Errorf("--root-base : valeur manquante (un dossier absolu est attendu : --root-base <dossier>)")
	for i := 1; i < len(os.Args); i++ {
		a := os.Args[i]
		switch {
		case a == "--root-base":
			if i+1 >= len(os.Args) || strings.TrimSpace(os.Args[i+1]) == "" {
				return missing
			}
			val, set = os.Args[i+1], true
			i++
		case strings.HasPrefix(a, "--root-base="):
			if strings.TrimSpace(strings.TrimPrefix(a, "--root-base=")) == "" {
				return missing
			}
			val, set = strings.TrimPrefix(a, "--root-base="), true
		default:
			rest = append(rest, a)
		}
	}
	if set {
		os.Args = rest
		core.SetRootBaseOption(val)
	}
	return nil
}

// stripIdentityOption : --identity <identité> / --identity=<identité>, à n'importe quelle position, est retiré des arguments ; l'option l'emporte sur CL_IDENTITY et IDENTITY.
func stripIdentityOption() error {
	var rest []string
	rest = append(rest, os.Args[0])
	val, set := "", false
	missing := fmt.Errorf("--identity : valeur manquante (github-<id numérique> ou local-<nom> attendu)")
	for i := 1; i < len(os.Args); i++ {
		a := os.Args[i]
		switch {
		case a == "--identity":
			if i+1 >= len(os.Args) || strings.TrimSpace(os.Args[i+1]) == "" {
				return missing
			}
			val, set = os.Args[i+1], true
			i++
		case strings.HasPrefix(a, "--identity="):
			if strings.TrimSpace(strings.TrimPrefix(a, "--identity=")) == "" {
				return missing
			}
			val, set = strings.TrimPrefix(a, "--identity="), true
		default:
			rest = append(rest, a)
		}
	}
	if set {
		os.Args = rest
		core.SetIdentityOption(val)
		_ = os.Setenv(core.IdentityVar, val) // toute relance (hub, mirror, fenêtre) garde la même identité
	}
	return nil
}

// validateStation : résout l'identité du poste ; refus nommé si elle est invalide.
func validateStation() error { return core.ValidateStationRoots() }

// hubSource : adaptateur de la façade de l'instance (ui/desktop) vers l'interface du hub (ui/tmux) — sans import croisé.
type hubSource struct{ h *desktop.HubUser }

func (s hubSource) Projects() []tmux.UserProject {
	var out []tmux.UserProject
	for _, p := range s.h.Projects() {
		out = append(out, tmux.UserProject{ID: p.ID, Backend: p.Backend, Category: p.Category, Name: p.Name, Running: p.Running})
	}
	return out
}

func (s hubSource) Live(id string) bool                 { return s.h.Live(id) }
func (s hubSource) AskClose(id string) (string, string) { return s.h.AskClose(id) }
func (s hubSource) ConfirmClose(id string, step func(string)) error {
	return s.h.ConfirmClose(id, step)
}

func (s hubSource) TrustPending(id string) bool                    { return s.h.TrustPending(id) }
func (s hubSource) TrustInfo(id string) (core.EnvTrustInfo, error) { return s.h.TrustInfo(id) }
func (s hubSource) TrustAnswer(id, c, sha string) (bool, error)    { return s.h.TrustAnswer(id, c, sha) }

func (s hubSource) Git(id string) core.GitInfo          { return s.h.Git(id) }
func (s hubSource) Teammates(id string) []core.Teammate { return s.h.Teammates(id) }

func (s hubSource) AskForce(id string) string    { return s.h.AskForce(id) }
func (s hubSource) ConfirmForce(id string) error { return s.h.ConfirmForce(id) }

func (s hubSource) State(ids []string) map[string]tmux.UserState {
	out := map[string]tmux.UserState{}
	for id, st := range s.h.State(ids) {
		out[id] = tmux.UserState{Found: st.Found, Live: st.Live, HasLive: st.HasLive}
	}
	return out
}

func (s hubSource) Open(id string, io core.CtrOpenIO) (core.CtrOpen, error) { return s.h.Open(id, io) }

// hubUserSource : active les projets conteneur de l'identité dans le hub, seulement pour les commandes du hub (nav, ctr-attach) en mode poste.
func hubUserSource() {
	if len(os.Args) < 2 || (os.Args[1] != "nav" && os.Args[1] != "ctr-attach" && os.Args[1] != "shell") {
		return
	}
	h, err := desktop.NewHubUser()
	if err != nil {
		// l'identité est obligatoire (serveur ET poste) — refus nommé, jamais de repli sur les conteneurs path-based
		fmt.Fprintln(os.Stderr, "hub : "+err.Error()+" — renseigner IDENTITY ou --identity (contracts/v8-regle-unique.md §7)")
		os.Exit(1)
	}
	tmux.SetUserSource(hubSource{h})
}
