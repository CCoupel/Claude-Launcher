package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
)

// runMigrate : `claude-launcher-ng2 migrate --check [--json] [--root DIR] [--config DIR] [--storage ID=DIR]…` — relevé à blanc de la migration v7 → v8
// (contrat v8 §8). Lecture seule, hors ligne : lancé AVANT toute initialisation du launcher (rien n'est créé ni écrit). Codes : 0 rien à faire, 1 actions listées, 2 bloquant,
// 64 usage.
func runMigrate(args []string, out, errw io.Writer) int {
	if len(args) > 0 && args[0] == "vault" {
		return runMigrateVault(args[1:], out, errw)
	}
	if len(args) > 0 && args[0] == "copy-project" {
		return runMigrateCopy(args[1:], out, errw)
	}
	var check, asJSON bool
	opts := core.MigOptions{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		switch {
		case a == "--check":
			check = true
		case a == "--json":
			asJSON = true
		case a == "--root", a == "--config", a == "--storage":
			v, ok := val()
			if !ok {
				fmt.Fprintf(errw, "migrate : %s attend une valeur\n", a)
				return 64
			}
			switch a {
			case "--root":
				opts.Root = v
			case "--config":
				opts.Config = v
			default:
				id, p, found := strings.Cut(v, "=")
				if !found {
					fmt.Fprintf(errw, "migrate : --storage attend <identité>=<dossier> (%q)\n", v)
					return 64
				}
				opts.Storages = append(opts.Storages, core.MigStorage{Identity: id, Path: p})
			}
		default:
			fmt.Fprintf(errw, "migrate : option inconnue %q\n", a)
			return 64
		}
	}
	if !check {
		fmt.Fprintln(errw, "migrate : seule la vérification à blanc existe (--check) ; la migration est manuelle, voir ng2/docs/migration-v8.md")
		return 64
	}
	if opts.Root == "" {
		opts.Root = strings.TrimSpace(os.Getenv(core.RootBaseVar))
	}
	if opts.Root == "" {
		fmt.Fprintln(errw, "migrate : --root <racine> (ou CL_ROOT_BASE) est obligatoire")
		return 64
	}
	opts.Root = filepath.Clean(opts.Root)
	rep := core.CheckMigration(opts)
	if asJSON {
		_, _ = out.Write(rep.JSON())
	} else {
		_, _ = io.WriteString(out, rep.Text())
	}
	return rep.Exit
}

// runMigrateVault : `migrate vault --encrypt|--decrypt [--identity <id>]` (#279, contrat launcher-env.md). 0 : fait ou rien à faire ; 1 : au moins un fichier en
// échec (listé par nom, jamais par valeur) ; 2 : refus (launcher en marche pour --decrypt, clé) ; 64 : usage.
func runMigrateVault(args []string, out, errw io.Writer) int {
	enc, dec, only := false, false, ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--encrypt":
			enc = true
		case "--decrypt":
			dec = true
		case "--identity":
			if i+1 >= len(args) {
				fmt.Fprintln(errw, "migrate vault : --identity attend une identité")
				return 64
			}
			i++
			only = args[i]
		default:
			fmt.Fprintf(errw, "migrate vault : option inconnue %q\n", a)
			return 64
		}
	}
	if enc == dec {
		fmt.Fprintln(errw, "migrate vault : exactement une action : --encrypt ou --decrypt")
		return 64
	}
	if only != "" {
		if _, err := core.IdentitySub(only); err != nil {
			fmt.Fprintf(errw, "migrate vault : identité invalide %q\n", only)
			return 64
		}
	}
	if dec { // retour arrière : launcher arrêté seulement
		if core.InstanceRunning() {
			fmt.Fprintln(errw, "migrate vault --decrypt : un launcher est en marche (verrou d'instance tenu) : arrête-le d'abord")
			return 2
		}
		rel, held, err := platform.TryLockInstance(core.InstanceLockPath())
		if err != nil || !held {
			fmt.Fprintln(errw, "migrate vault --decrypt : verrou d'instance indisponible : un launcher démarre ou tourne")
			return 2
		}
		defer rel()
	}
	// la clé n'est créée qu'au premier chiffrement d'un launcher (hub, poste) ; la commande, elle, ne la crée jamais en mode CL_VAULT_KEY_FILE
	failed, code := 0, 0
	if leg := core.LegacyAdminClear(core.Ng2ConfigDir()); enc && len(leg) > 0 {
		fmt.Fprintf(errw, "migrate vault : avertissement : %d fichier(s) en clair dans l'ancien chemin admins/ (non lu par la 8.x, non chiffré ici) : %s — les déplacer vers users/<identité>/vault/ puis relancer, ou les supprimer\n", len(leg), strings.Join(leg, ", "))
	}
	for _, c := range core.VaultMigrate(enc, only, core.KeyInitial(enc), true) {
		fmt.Fprintf(out, "%s : %d fichier(s) %s, %d en échec\n", c.Identity, c.Done, map[bool]string{true: "chiffré(s)", false: "déchiffré(s)"}[enc], c.Failed)
		if c.Warned > 0 {
			fmt.Fprintf(errw, "migrate vault : %s : avertissement : %d fichier(s) en clair trouvé(s) dans un coffre déjà chiffré (altération possible), chiffré(s) sur ton ordre\n", c.Identity, c.Warned)
		}
		if c.Failed > 0 {
			failed += c.Failed
			fmt.Fprintf(errw, "migrate vault : %s : %s\n", c.Identity, c.Err)
		}
	}
	if failed > 0 {
		code = 1
	}
	return code
}

// runMigrateCopy : `migrate copy-project --from <racine 7.2.0> --project <cat>/<projet> --to <racine 8.1.0> --identity <id> [--apply] …`
// Copie UN projet de la 7.2.0 vers la 8.1.0 parallèle. À blanc par défaut ; --apply écrit. Codes : 0, 2 refus, 3 erreur d'E/S, 64 usage.
func runMigrateCopy(args []string, out, errw io.Writer) int {
	o := core.CopyOptions{Chown: "2000:2000"}
	project := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--apply" {
			o.Apply = true
			continue
		}
		if a == "--dry-run" {
			o.Apply = false
			continue
		}
		if a == "--assume-stopped" {
			o.AssumeStopped = true
			continue
		}
		if i+1 >= len(args) {
			fmt.Fprintf(errw, "migrate copy-project : %s attend une valeur\n", a)
			return 64
		}
		i++
		v := args[i]
		switch a {
		case "--from":
			o.SrcRoot = v
		case "--to":
			o.DstRoot = v
		case "--project":
			project = v
		case "--identity":
			o.Identity = v
		case "--chown":
			o.Chown = v
		case "--old-path":
			o.OldPaths = append(o.OldPaths, v)
		case "--namespace":
			o.K8sNamespace = v
		case "--context":
			o.K8sContext = v
		case "--kubeconfig":
			o.Kubeconfig = v
		case "--engine":
			o.Engines = append(o.Engines, v)
		default:
			fmt.Fprintf(errw, "migrate copy-project : option inconnue %q\n", a)
			return 64
		}
	}
	cat, proj, ok := strings.Cut(project, "/")
	if !ok || o.SrcRoot == "" || o.DstRoot == "" || o.Identity == "" {
		fmt.Fprintln(errw, "usage : migrate copy-project --from <racine 7.2.0> --project <catégorie>/<projet> --to <racine 8.1.0> --identity <github-ID|local-admin> [--apply] [--chown 2000:2000] [--old-path P]… [--namespace NS [--context C] [--kubeconfig F]] [--engine podman|docker]… [--assume-stopped]")
		return 64
	}
	o.Category, o.Project = cat, proj
	rep := core.CopyProject(o)
	_, _ = io.WriteString(out, rep.Text())
	return rep.Exit
}
