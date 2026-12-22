package core

import (
	"claude-launcher-ng2/internal/tun"
	_ "embed"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

//go:embed bootstrap.sh
var bootstrapSrc string

//go:embed pkgresolve.sh
var pkgResolveSh string

// bootstrapScript : bootstrap.sh, la fonction cl_pkgs_for (pkgresolve.sh, commune avec le démarrage des utilisateurs)
// insérée au repère #@PKGRESOLVE@.
var bootstrapScript = strings.Replace(bootstrapSrc, "#@PKGRESOLVE@\n", pkgResolveSh, 1)

// bootstrapVars : variables CL_* placées en tête du script de bootstrap.
func bootstrapVars(proj string, env EnvSpec) string {
	// identité et chemins vus du conteneur (pathmap.go ; Linux : ceux du launcher)
	u := CtrUser()
	home, name := u.Home, u.Name
	setup, _ := encodeSteps(env.Setup) // #437 : un jeton par étape (§5.3)
	skip := ""
	if os.Getenv("CL_CTR_SKIP_CLAUDE") == "1" { // tests : claude factice posé par setup
		skip = "1"
	}
	vars := [][2]string{
		{"CL_UID", strconv.Itoa(u.UID)}, {"CL_GID", strconv.Itoa(u.GID)},
		{"CL_USER", name}, {"CL_HOME", home}, {"CL_PROJ", RemotePath(proj)}, {"CL_HASH", env.hash()},
		{"CL_SKIP_CLAUDE", skip}, {"CLAUDE_CONFIG_DIR", RemotePath(ClaudeDir())},
		{"CL_PKGS", strings.Join(env.Packages, " ")},
		{"CL_SETUP", setup}, {"CL_SETUP_HASH", env.setupHash(proj)},
		{"CL_LOCAL", strings.Join(env.localPaths(proj), "\n")},
	}
	var b strings.Builder
	for _, v := range vars {
		fmt.Fprintf(&b, "%s=%s\n", v[0], Shq(v[1]))
	}
	return b.String()
}

// bootDir : dossier de l'état du bootstrap dans le conteneur (script, journal, pid, code de sortie, marqueur) ;
// remplacé dans les tests.
var bootDir = tun.Of("/var/lib/cl")

// bootstrapStarter : commande sh -c exécutée en root, UN seul exec (le script de bootstrap arrive par stdin).
// Le bootstrap lui-même tourne DÉTACHÉ du launcher (setsid + nohup, sortie dans boot.log, code dans boot.rc) : il va
// jusqu'au bout même si le launcher meurt (SIGTERM, coupure du kubectl exec) — sinon une installation interrompue
// laissait un pod sans utilisateur ni tmux (#198). Le launcher ne fait que suivre le journal. Un bootstrap déjà en cours
// (lancé par un launcher disparu, ou par un autre appel) n'est pas relancé : on le suit.
func bootstrapStarter(dir string) string {
	d := Shq(dir)
	return `umask 077; d=` + d + `
mkdir -p "$d" || exit 1
alive() { [ -f "$d/boot.pid" ] && [ ! -f "$d/boot.rc" ] && kill -0 "$(cat "$d/boot.pid" 2>/dev/null)" 2>/dev/null; }
# en cours ? un pid mort sans code de sortie est confirmé 1 s plus tard (le lanceur peut être mort juste avant que
# le bootstrap n'écrive son propre pid)
running() { alive && return 0; if [ -f "$d/boot.pid" ] && [ ! -f "$d/boot.rc" ]; then sleep 1; alive && return 0; fi; return 1; }
if running; then
  cat >/dev/null
  echo "  bootstrap déjà en cours dans le conteneur : suivi"
else
  cat > "$d/run.sh.new" && mv "$d/run.sh.new" "$d/run.sh" || exit 1
  rm -f "$d/boot.rc"; : > "$d/boot.log"
  echo $$ > "$d/boot.pid" # pid provisoire (ce shell reste vivant pendant le suivi) : jamais de fenêtre sans pid
  S=''; command -v setsid >/dev/null 2>&1 && S=setsid
  # les fichiers d'état restent en 0600 (umask 077) ; le bootstrap lui-même tourne en umask 022 (ses fichiers, ex.
  # /etc/cl-tmux.conf, doivent rester lisibles) ; run.sh (il peut contenir le setup d'env.yaml) est supprimé à la fin
  $S nohup sh -c 'echo $$ > "$1/boot.pid"; (umask 022; sh "$1/run.sh") > "$1/boot.log" 2>&1; rc=$?; rm -f "$1/run.sh"; echo $rc > "$1/boot.rc.new"; mv "$1/boot.rc.new" "$1/boot.rc"' sh "$d" >/dev/null 2>&1 </dev/null &
fi
tail -n +1 -f "$d/boot.log" 2>/dev/null &
T=$!
n=0
while [ ! -f "$d/boot.rc" ]; do
  if [ -f "$d/boot.pid" ] && ! kill -0 "$(cat "$d/boot.pid" 2>/dev/null)" 2>/dev/null && [ ! -f "$d/boot.rc" ]; then
    sleep 1
    [ -f "$d/boot.rc" ] && break
    kill -0 "$(cat "$d/boot.pid" 2>/dev/null)" 2>/dev/null && continue
    kill $T 2>/dev/null; echo "bootstrap interrompu dans le conteneur (reprise à la prochaine ouverture)" >&2; exit 1
  fi
  n=$((n+1)); [ $n -gt 20 ] && [ ! -f "$d/boot.pid" ] && { kill $T 2>/dev/null; echo "bootstrap non démarré" >&2; exit 1; }
  sleep 0.2 2>/dev/null || sleep 1
done
sleep 0.3 2>/dev/null || sleep 1
kill $T 2>/dev/null
exit "$(cat "$d/boot.rc")"
`
}

// Bootstrap : script exécuté en root dans le conteneur (idempotent, cf. bootstrap.sh), détaché du launcher.
func (e Engine) Bootstrap(name, proj string, env EnvSpec, log io.Writer) error {
	script := bootstrapVars(proj, env) + bootstrapScript
	if err := e.Exec(name, true, strings.NewReader(script), log, "sh", "-c", bootstrapStarter(bootDir.Get())); err != nil {
		return fmt.Errorf("bootstrap : %w", err)
	}
	return nil
}

// BootstrapIncomplete : le conteneur tourne mais son installation n'a jamais abouti (pas de marqueur de bootstrap :
// pod sans utilisateur ni tmux après un launcher coupé en pleine ouverture), et aucun bootstrap n'est en cours. Faux en
// cas de doute (conteneur injoignable).
func (e Engine) BootstrapIncomplete(name string) bool {
	d := Shq(bootDir.Get())
	probe := `d=` + d + `; [ -s "$d/bootstrap" ] && exit 1
if [ -f "$d/boot.pid" ] && [ ! -f "$d/boot.rc" ]; then
  kill -0 "$(cat "$d/boot.pid" 2>/dev/null)" 2>/dev/null && exit 1
  sleep 1; kill -0 "$(cat "$d/boot.pid" 2>/dev/null)" 2>/dev/null && exit 1
fi
exit 0`
	return e.Exec(name, true, nil, io.Discard, "sh", "-c", probe) == nil
}

// RepairBootstrap : termine l'installation d'un conteneur resté à moitié installé (reprise au démarrage du launcher
// ou à l'ouverture suivante) ; sans ouvrir de session.
func (e Engine) RepairBootstrap(name, proj string) error {
	env, err := LoadEnvFull(proj)
	if err != nil {
		return err
	}
	return e.Bootstrap(name, proj, env, io.Discard)
}

// OnStart : étapes on_start de env.yaml, en utilisateur dans le projet, à chaque
// démarrage d'une session (pas au rattachement à une session vivante).
func (e Engine) OnStart(name, proj string, env EnvSpec) error {
	return e.OnStartTo(name, proj, env, os.Stdout)
}

// OnStartTo : OnStart, sortie dans out (terminal de l'interface native).
func (e Engine) OnStartTo(name, proj string, env EnvSpec, out io.Writer) error {
	steps := VisibleSteps(env.OnStart)
	if len(steps) == 0 {
		return nil
	}
	fmt.Fprintf(out, "\n\033[1;36m▸ %s\033[0m\n", "étapes de démarrage (on_start : launcher, template, projet)")
	for i, s := range steps {
		fmt.Fprintf(out, "  on_start %d/%d : %s\n", i+1, len(steps), s.Label())
		if err := e.Exec(name, false, nil, out, "sh", "-c", `export PATH="$HOME/.local/bin:$PATH"; `+OnStartStepScript, "sh", RemotePath(proj), s.Text()); err != nil {
			return fmt.Errorf("on_start : %s%s", ScrubMessage(s.Label()), StepExitSuffix(err))
		}
	}
	return nil
}

// TmuxIn : commande tmux du projet, dans le conteneur, en utilisateur.
func TmuxIn(args ...string) []string {
	return append([]string{"tmux", "-u", "-L", ctrSocket, "-f", "/etc/cl-tmux.conf"}, args...)
}

// NewCtrSession : session tmux du projet dans le conteneur, avec les chemins vus
// par le navigateur (#104) dès le premier pane (claude). tmux < 3.0 n'a pas
// -e : session créée sans, seuls les panes suivants (teammates) auront la
// variable, posée par setCtrBrowserPaths.
func (e Engine) NewCtrSession(name, proj string, w, h int) error {
	return e.NewCtrSessionTo(name, proj, w, h, os.Stdout)
}

// NewCtrSessionTo : NewCtrSession, sortie d'erreur de tmux dans out.
func (e Engine) NewCtrSessionTo(name, proj string, w, h int, out io.Writer) error {
	_, err := e.NewCtrSessionWith(name, proj, w, h, out, nil)
	return err
}

// NewCtrSessionWith : crée la session SANS aucune variable dans l'argv (celui du client est celui du serveur tmux, lisible par tout processus du conteneur), puis y pose les chemins
// du navigateur (leur consigne porte le jeton d'appariement) et extra (NOM=valeur, ex. le jeton claude) par un fichier de commandes sur tmpfs, puis relance le shell du premier pane
// (respawn-pane) pour qu'il les reçoive avant le démarrage de claude. Un échec des variables n'empêche pas l'ouverture : une note le dit.
func (e Engine) NewCtrSessionWith(name, proj string, w, h int, out io.Writer, extra []string) (notes []string, err error) {
	ns := []string{"new-session", "-d", "-s", CtrSession, "-x", strconv.Itoa(w), "-y", strconv.Itoa(h), "-c", RemotePath(proj)}
	if err := e.Exec(name, false, nil, out, TmuxIn(ns...)...); err != nil {
		return nil, fmt.Errorf("tmux du projet : %w", err)
	}
	vars := browserVarsKV(proj)
	vars = append(vars, extra...)
	if len(vars) == 0 {
		return nil, nil
	}
	if serr := e.userSetSessionEnv(name, io.Discard, vars); serr != nil {
		return []string{"variables d'environnement non transmises à la session : " + ScrubMessage(serr.Error())}, nil
	}
	if rerr := e.Exec(name, false, nil, io.Discard, TmuxIn("respawn-pane", "-k", "-t", "="+CtrSession+":")...); rerr != nil {
		notes = append(notes, "variables posées dans la session : disponibles pour les nouveaux panes seulement")
	}
	return notes, nil
}

// browserVarsKV : les variables du navigateur du projet proj sous la forme NOM=valeur.
func browserVarsKV(proj string) []string {
	var out []string
	for _, v := range BrowserEnvVarsFor(proj) {
		out = append(out, v.K+"="+v.V)
	}
	return out
}

// SetCtrBrowserPaths : à chaque ouverture ou rattachement, correspondance à
// jour dans l'environnement de la session : les panes créés ensuite
// (teammates) la prennent, sans recréer le conteneur ni le pod (#104).
func (e Engine) SetCtrBrowserPaths(name string) { e.SetCtrBrowserPathsFor(name, "") }

// SetCtrBrowserPathsFor : SetCtrBrowserPaths avec la correspondance du projet proj (mode serveur, #174). Aucune valeur en argv : fichier de commandes sur tmpfs.
func (e Engine) SetCtrBrowserPathsFor(name, proj string) {
	_ = e.userSetSessionEnv(name, io.Discard, browserVarsKV(proj))
}

func (e Engine) HasSession(name string) bool {
	return e.Exec(name, false, nil, io.Discard, TmuxIn("has-session", "-t", "="+CtrSession)...) == nil
}

// ctrSessionGone : le projet tourne sur un backend à conteneurs dont le
// conteneur n'a plus de session tmux (ou n'existe plus). Faux si on ne sait pas
// (backend hôte, moteur injoignable) : dans le doute, pas de reprise.
func ctrSessionGone(proj string) bool {
	b := ProjectBackend(proj)
	e, ok := EngineOf(b)
	if !ok || len(DiagnoseCached(b)) > 0 {
		return false
	}
	fs, err := e.List()
	if err != nil {
		return false
	}
	for _, f := range fs {
		if f.Project == proj {
			return !f.Running || !e.Of(f).HasSession(f.Name)
		}
	}
	return true // plus de conteneur pour ce projet
}
