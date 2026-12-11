package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"claude-launcher-ng2/core"
)

// runMigrate : `claude-launcher-ng2 migrate --check [--json] [--root DIR] [--config DIR] [--storage ID=DIR]…` — relevé à blanc de la migration v7 → v8
// (contrat v8 §8). Lecture seule, hors ligne : lancé AVANT toute initialisation du launcher (rien n'est créé ni écrit). Codes : 0 rien à faire, 1 actions listées, 2 bloquant,
// 64 usage.
func runMigrate(args []string, out, errw io.Writer) int {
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
