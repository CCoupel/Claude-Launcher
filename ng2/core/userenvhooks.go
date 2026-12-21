package core

import (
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

// userHooks : on_start (à chaque création de session) ; une commande en échec arrête la suite et est dite. Les paquets (root) et le `setup` (uid) sont joués par le DÉMARRAGE du conteneur, avant « prêt »
// (#328, userbootstrap.go) : plus d'exécution du setup à l'ouverture.
func (e Engine) userHooks(obj, dir string, env EnvSpec, newSession bool, out io.Writer) (notes []string) {
	if !(newSession && len(VisibleSteps(env.OnStart)) > 0) {
		return e.userHooksNotes(env)
	}
	markDir := e.userMarkDir(obj)
	// une seule exécution à la fois par projet : verrou du processus, puis verrou dans le stockage (un autre launcher ou une autre ouverture)
	mu, _ := userHookLocks.LoadOrStore(obj, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	if out2, err := e.execOut(obj, userReadTimeout, 64, nil, "sh", "-c", userHooksLockScript, "sh", markDir); err != nil || strings.TrimSpace(string(out2)) != "OK" {
		return append(e.userHooksNotes(env), "on_start déjà en cours pour ce projet (autre ouverture) : non rejoué")
	}
	defer func() { _, _ = e.execOut(obj, userReadTimeout, 64, nil, "rmdir", markDir+"/hooks.lock") }()
	notes = e.userHooksNotes(env)
	run := func(label, lab, text string) bool {
		fmt.Fprintf(out, "  %s : %s\n", label, lab)
		if err := e.ExecD(userLongTimeout, obj, false, nil, out, "sh", "-c", OnStartStepScript, "sh", dir, text); err != nil {
			notes = append(notes, "on_start en échec : "+ScrubMessage(lab)+StepExitSuffix(err))
			return false
		}
		return true
	}
	if newSession {
		steps := VisibleSteps(env.OnStart)
		for i, s := range steps {
			if !run(fmt.Sprintf("on_start %d/%d", i+1, len(steps)), s.Label(), s.Text()) {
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

// userHooksNotes : notes de l'environnement à l'ouverture — aucune : `packages` est installé par le démarrage (#328) et l'avertissement « obsolète » vit dans les réglages.
func (e Engine) userHooksNotes(env EnvSpec) (notes []string) { return nil }
