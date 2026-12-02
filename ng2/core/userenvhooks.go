package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Environnement du projet d'un utilisateur (#281 cycle 2, §7 bis) : fusion « commun de l'utilisateur → env-template.yaml → env.yaml du projet » et
// exécution de setup / on_start DANS son conteneur, sous l'uid du traitement (jamais root, jamais sur le launcher).

// MergeUserEnv : l'environnement effectif d'un projet — le commun de l'utilisateur d'abord, puis le template et le projet (déjà fusionnés dans project).
func MergeUserEnv(common, project EnvSpec) EnvSpec {
	return common.withProject(project)
}

// Dossier des marqueurs setup-<empreinte> et hooks.lock : celui du conteneur (usermarks.go, #318 P5) — résolu à chaque appel.

// userHooks : setup (une fois par contenu, marqueur d'empreinte dans le stockage) puis on_start (à chaque création de session) ; une commande en échec
// arrête la suite et est dite ; les paquets ne sont pas installés (pas de root dans le conteneur d'un utilisateur : à faire par setup).
func (e Engine) userHooks(obj, dir string, env EnvSpec, newSession bool, out io.Writer) (notes []string) {
	if len(env.Setup) == 0 && !(newSession && len(env.OnStart) > 0) {
		return e.userHooksNotes(env)
	}
	markDir := e.userMarkDir(obj)
	// une seule exécution à la fois par projet : verrou du processus, puis verrou dans le stockage (un autre launcher ou une autre ouverture)
	mu, _ := userHookLocks.LoadOrStore(obj, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	if out2, err := e.execOut(obj, userReadTimeout, 64, nil, "sh", "-c", userHooksLockScript, "sh", markDir); err != nil || strings.TrimSpace(string(out2)) != "OK" {
		return append(e.userHooksNotes(env), "setup / on_start déjà en cours pour ce projet (autre ouverture) : non rejoués")
	}
	defer func() { _, _ = e.execOut(obj, userReadTimeout, 64, nil, "rmdir", markDir+"/hooks.lock") }()
	notes = e.userHooksNotes(env)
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
		marker := markDir + "/setup-" + hex.EncodeToString(sum[:6])
		if _, err := e.execOut(obj, userReadTimeout, 64, nil, "test", "-f", marker); err != nil {
			ok := true
			for _, l := range env.Setup {
				if ok = run("setup", l); !ok {
					break
				}
			}
			if ok {
				_, _ = e.execOut(obj, userReadTimeout, 64, nil, "sh", "-c", `mkdir -p "$1" && : > "$2"`, "sh", markDir, marker)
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

// userHookLocks : un verrou par conteneur (processus du launcher).
var userHookLocks sync.Map

// userHooksLockScript : $1 = dossier de marqueurs. OK si le verrou « hooks.lock » du stockage est pris par cette exécution ; BUSY s'il l'est par une autre (périmé après 30 min).
const userHooksLockScript = `l="$1/hooks.lock"; mkdir -p "$1" 2>/dev/null
if mkdir "$l" 2>/dev/null; then echo OK
else age=$(( $(date +%s) - $(stat -c %Y "$l" 2>/dev/null || echo 0) ))
  if [ "$age" -gt 1800 ]; then rmdir "$l" 2>/dev/null; if mkdir "$l" 2>/dev/null; then echo OK; else echo BUSY; fi; else echo BUSY; fi
fi`

// userHooksNotes : notes de l'environnement (paquets non installés).
func (e Engine) userHooksNotes(env EnvSpec) (notes []string) {
	if len(env.Packages) > 0 || len(env.PackagesByManager) > 0 {
		notes = append(notes, "env.yaml : « packages » n'est pas installé dans ton conteneur (sans root) : utilise « setup » (ex. installation dans ton $HOME)")
	}
	return notes
}
