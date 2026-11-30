package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// Environnement du projet d'un utilisateur (#281 cycle 2, §7 bis) : fusion « commun de l'utilisateur → env-template.yaml → env.yaml du projet » et
// exécution de setup / on_start DANS son conteneur, sous l'uid du traitement (jamais root, jamais sur le launcher).

// MergeUserEnv : l'environnement effectif d'un projet — le commun de l'utilisateur d'abord, puis le template et le projet (déjà fusionnés dans project).
func MergeUserEnv(common, project EnvSpec) EnvSpec {
	return common.withProject(project)
}

const userSetupMarkerDir = "/space/.claude-launcher"

// userHooks : setup (une fois par contenu, marqueur d'empreinte dans le stockage) puis on_start (à chaque création de session) ; une commande en échec
// arrête la suite et est dite ; les paquets ne sont pas installés (pas de root dans le conteneur d'un utilisateur : à faire par setup).
func (e Engine) userHooks(obj, dir string, env EnvSpec, newSession bool, out io.Writer) (notes []string) {
	if len(env.Packages) > 0 || len(env.PackagesByManager) > 0 {
		notes = append(notes, "env.yaml : « packages » n'est pas installé dans ton conteneur (sans root) : utilise « setup » (ex. installation dans ton $HOME)")
	}
	run := func(label, line string) bool {
		fmt.Fprintf(out, "  %s : %s\n", label, line)
		if err := e.ExecD(userLongTimeout, obj, false, nil, out, "sh", "-c", `cd "$1" 2>/dev/null; `+line, "sh", dir); err != nil {
			notes = append(notes, label+" en échec : "+ScrubMessage(err.Error()))
			return false
		}
		return true
	}
	if len(env.Setup) > 0 {
		sum := sha256.Sum256([]byte(strings.Join(env.Setup, "\n")))
		marker := userSetupMarkerDir + "/setup-" + hex.EncodeToString(sum[:6])
		if _, err := e.execOut(obj, userReadTimeout, 64, nil, "test", "-f", marker); err != nil {
			ok := true
			for _, l := range env.Setup {
				if ok = run("setup", l); !ok {
					break
				}
			}
			if ok {
				_, _ = e.execOut(obj, userReadTimeout, 64, nil, "sh", "-c", `mkdir -p "$1" && : > "$2"`, "sh", userSetupMarkerDir, marker)
			}
		}
	}
	if newSession {
		for _, l := range env.OnStart {
			if !run("on_start", l) {
				break
			}
		}
	}
	return notes
}
