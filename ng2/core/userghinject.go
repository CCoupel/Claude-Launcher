package core

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Injection du jeton GitHub dans la session d'un projet d'utilisateur (contracts/user-backends.md §8, #281). Le jeton est passé UNIQUEMENT par le stdin
// d'un exec fixe (jamais en argv, jamais dans l'URL d'un kubectl ou d'un docker, jamais sur disque) ; il atteint l'environnement de la session tmux
// du conteneur de l'utilisateur (-e ou set-environment) et le helper git de gh (qui le lit dans GH_TOKEN).

// ghEnvVars : variables posées dans la session.
var ghEnvVars = []string{"GH_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN"}

// tmuxVersionRE : « tmux 3.4 », « tmux 3.3a », « tmux next-3.5 ».
var tmuxVersionRE = regexp.MustCompile(`(\d+)\.(\d+)`)

// Aucune valeur secrète n'est JAMAIS dans un argv (audit sécurité LOT-4 : /proc/<pid>/cmdline d'un serveur tmux est lisible par tout processus du conteneur) : ni « new-session -e
// NOM=valeur » (l'argv du premier client est celui du serveur tmux), ni « set-environment NOM valeur » (client éphémère). Les variables passent par un FICHIER de commandes tmux
// créé par mktemp (0600) dans un dossier VÉRIFIÉ tmpfs ou ramfs (/dev/shm, sinon $XDG_RUNTIME_DIR ; sinon rien n'est posé), rempli depuis le stdin d'un exec fixe, lu par « tmux … source-file <fichier> » ; il est supprimé par le trap de sortie du script, que la lecture ait réussi ou non (et les .cl-env.* de plus de 2 minutes sont balayés) : l'argv ne porte que le chemin du fichier.

const (
	// tmuxEnvFileScript : $@ = tmux … source-file ; stdin = commandes tmux. Fichier 0600 dans /dev/shm (tmpfs ; jamais sur disque : sans tmpfs inscriptible, rien n'est écrit), supprimé à la sortie.
	tmuxEnvFileScript = `umask 077
d=/dev/shm; if [ ! -d "$d" ] || [ ! -w "$d" ]; then d="${XDG_RUNTIME_DIR:-/nonexistent}"; fi
if [ ! -d "$d" ] || [ ! -w "$d" ]; then echo "aucun tmpfs inscriptible pour transmettre les variables" >&2; exit 9; fi
case "$(stat -f -c %T "$d" 2>/dev/null)" in tmpfs|ramfs) ;; *) echo "le dossier des variables n'est pas un tmpfs : rien n'est posé" >&2; exit 9 ;; esac
find "$d" -maxdepth 1 -name '.cl-env.*' -mmin +2 -exec rm -f -- {} \; 2>/dev/null
f=$(mktemp "$d/.cl-env.XXXXXX") || exit 9
trap 'rm -f "$f"' EXIT HUP INT TERM
cat > "$f" || exit 9
"$@" "$f"`
	// marqueur « helper gh posé » : dans /space/.claude (inscriptible par l'uid de traitement) ; l'ancien emplacement (/space/.claude-launcher, root) est reconnu au retrait. Un échec du SEUL
	// marqueur n'est pas une erreur : le helper est posé, le retrait retombe alors sur un nettoyage sans marqueur.
	ghSetupGitScript   = `IFS= read -r t; GH_TOKEN="$t" gh auth setup-git --hostname github.com || exit $?; m="${CL_GH_MARKER:-/space/.claude/.cl-gh-helper-set}"; { mkdir -p "$(dirname "$m")" && : > "$m"; } 2>/dev/null; exit 0`
	ghUnsetGitScript   = `m="${CL_GH_MARKER:-/space/.claude/.cl-gh-helper-set}"; o="${CL_GH_MARKER_OLD:-/space/.claude-launcher/gh-helper-set}"; [ -f "$m" ] || [ -f "$o" ] || exit 0; git config --global --unset-all credential.https://github.com.helper '^!.*gh auth git-credential' >/dev/null 2>&1; git config --global --unset-all credential.https://gist.github.com.helper '^!.*gh auth git-credential' >/dev/null 2>&1; rm -f "$m" "$o" 2>/dev/null; exit 0`
	ghNoGitHubTokenMsg = "jeton GitHub absent"
)

// tokenStdin : le jeton suivi d'un saut de ligne (jamais ailleurs que dans le stdin de l'exec).
func tokenStdin(tok string) []byte { return []byte(tok + "\n") }

// tmuxDQuote : une valeur entre guillemets doubles de tmux (\\, \", \$ échappés ; ni retour ligne ni NUL).
func tmuxDQuote(v string) (string, error) {
	if strings.ContainsAny(v, "\n\r\x00") {
		return "", errors.New("valeur de variable sur plusieurs lignes ou avec NUL refusée")
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(v) + `"`, nil
}

// userSetSessionEnv : pose des variables NOM=valeur dans l'environnement de la session tmux du projet par un fichier de commandes sur tmpfs (voir tmuxEnvFileScript) ; elles atteignent
// les nouveaux panes et teammates, pas le claude déjà lancé. Aucune valeur en argv.
func (e Engine) userSetSessionEnv(obj string, out io.Writer, env []string) error {
	if len(env) == 0 {
		return nil
	}
	in, err := tmuxEnvCommands(env, "-t =cl")
	if err != nil {
		return err
	}
	argv := append([]string{"sh", "-c", tmuxEnvFileScript, "sh"}, TmuxIn("source-file")...)
	return e.Exec(obj, false, strings.NewReader(in), out, argv...)
}

// tmuxEnvCommands : le fichier de commandes tmux (une ligne « set-environment <cible> NOM "valeur" » par variable ; cible « -t =cl » ou « -g »).
func tmuxEnvCommands(env []string, target string) (string, error) {
	var in strings.Builder
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if !validEnvName(k) {
			return "", errors.New("nom de variable invalide")
		}
		q, err := tmuxDQuote(v)
		if err != nil {
			return "", err
		}
		in.WriteString("set-environment " + target + " " + k + " " + q + "\n")
	}
	return in.String(), nil
}

// SetSessionClaudeToken : le jeton claude de l'utilisateur dans la session tmux DÉJÀ ouverte du projet obj — posé (stdin) ou retiré (tok vide) ; les nouveaux panes
// et teammates en héritent, le claude déjà lancé garde l'ancienne valeur (P4). Sans session : sans effet.
func (e Engine) SetSessionClaudeToken(obj, tok string) error {
	const name = "CLAUDE_CODE_OAUTH_TOKEN"
	if !e.HasSession(obj) {
		return nil
	}
	if tok == "" {
		return e.Exec(obj, false, nil, io.Discard, TmuxIn("set-environment", "-r", "-t", "="+CtrSession, name)...)
	}
	return e.userSetSessionEnv(obj, io.Discard, []string{name + "=" + tok})
}

// launcherSessionEnvNames : variables posées par le launcher selon des cases à cocher (souris, teams) : décochée, la variable n'est plus émise, mais une session tmux déjà ouverte
// la garde (set-environment ne retire jamais). #450 : « désactiver la souris » décochée sur une session ouverte case cochée → claude sans souris, à chaque réouverture.
var launcherSessionEnvNames = []string{"CLAUDE_CODE_DISABLE_MOUSE", "CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS"}

// userDropStaleSessionEnv : session déjà ouverte — retire (set-environment -r) de l'environnement tmux les variables du launcher qui n'y sont plus demandées (absentes de want) et qui y sont
// encore posées. Rend les noms retirés. Le claude déjà lancé garde sa valeur : à redémarrer ; les nouveaux panes et teammates ne l'héritent plus.
func (e Engine) userDropStaleSessionEnv(obj string, want []string) (dropped []string) {
	asked := map[string]bool{}
	for _, kv := range want {
		k, _, _ := strings.Cut(kv, "=")
		asked[k] = true
	}
	for _, name := range launcherSessionEnvNames {
		if asked[name] {
			continue
		}
		out, err := e.execOut(obj, userReadTimeout, 4<<10, nil, TmuxIn("show-environment", "-t", "="+CtrSession, name)...)
		if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), name+"=") { // absente (ou déjà marquée retirée « -NOM ») : rien à faire
			continue
		}
		if e.Exec(obj, false, nil, io.Discard, TmuxIn("set-environment", "-r", "-t", "="+CtrSession, name)...) == nil {
			dropped = append(dropped, name)
		}
	}
	return dropped
}

// userSetSessionToken : session déjà ouverte (P4) — le jeton GitHub posé sur les deux variables (fichier sur tmpfs, voir userSetSessionEnv) ; jeton vide : variables retirées (-r, sans valeur).
// Le claude déjà lancé garde l'ancienne valeur, les nouveaux panes et teammates l'héritent.
func (e Engine) userSetSessionToken(obj string, out io.Writer, tok string) error {
	if tok != "" {
		var kv []string
		for _, v := range ghEnvVars {
			kv = append(kv, v+"="+tok)
		}
		return e.userSetSessionEnv(obj, out, kv)
	}
	for _, v := range ghEnvVars {
		if err := e.Exec(obj, false, nil, io.Discard, TmuxIn("set-environment", "-r", "-t", "="+CtrSession, v)...); err != nil {
			return err
		}
	}
	return nil
}

// UserGitSetup : git https dans la session (P3) — « gh auth setup-git » avec le jeton sur le stdin, rejoué à chaque ouverture (idempotent) ; jeton absent :
// seules les entrées du helper gh sont retirées. gh absent : rien n'est écrit et la note le dit. Rend les notes à afficher (jamais le jeton).
func (e Engine) UserGitSetup(obj, image, tok string) []string {
	if tok == "" {
		_, _ = e.execOut(obj, userReadTimeout, 4<<10, nil, "sh", "-c", ghUnsetGitScript)
		return nil
	}
	if _, err := e.execOut(obj, userReadTimeout, 4<<10, nil, "sh", "-c", "command -v gh"); err != nil {
		img := image
		if img == "" {
			img = UserDefaultImage()
		}
		// gh est un outil REQUIS du démarrage (#304) : absent = conteneur créé par une version antérieure et non mis à niveau (la question de mise à niveau a été refusée) ou installation réparée à la main
		return []string{"`gh` absent de l'image " + img + " : git https sans jeton (push/pull demanderont un mot de passe) — gh absent : Ferme puis Ouvre le projet pour terminer son démarrage (journal : /var/log/cl-install.log dans le conteneur)"}
	}
	if out, err := e.execOut(obj, userCmdTimeout, 4<<10, tokenStdin(tok), "sh", "-c", ghSetupGitScript); err != nil {
		first := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
		if first == "" {
			first = err.Error()
		}
		return []string{"configuration git impossible : " + ScrubMessage(strings.ReplaceAll(first, tok, "…"))}
	}
	return nil
}

// userGithubNotes : jeton et git d'une ouverture ; notes affichables. tok « » : variables retirées d'une session existante, entrées du helper gh retirées.
func (e Engine) userGithubNotes(obj, image, tok string, existing bool, out io.Writer) (usedTok string, notes []string) {
	usedTok = tok
	if existing {
		if err := e.userSetSessionToken(obj, out, tok); err != nil {
			notes = append(notes, "jeton GitHub non transmis à la session ouverte : "+ScrubMessage(err.Error()))
		}
	}
	notes = append(notes, e.UserGitSetup(obj, image, usedTok)...)
	return usedTok, notes
}

func imageOrDefault(img string) string {
	if img == "" {
		return UserDefaultImage()
	}
	return img
}

// userSessionVars : variables à poser dans la session — jeton GitHub (si non vide) puis variables du launcher de l'utilisateur.
func userSessionVars(tok string, env []string) []string {
	var out []string
	if tok != "" {
		for _, v := range ghEnvVars {
			out = append(out, v+"="+tok)
		}
	}
	return append(out, env...)
}

// userNewSessionWithEnv : crée la session SANS aucune variable dans l'argv (celui du client est celui du serveur tmux), puis y pose les variables (fichier sur tmpfs) et relance le shell
// du premier pane (respawn-pane) pour qu'il les reçoive avant que claude démarre. Plus de dépendance à tmux ≥ 3.2 (« new-session -e »). Jamais d'échec à cause des variables :
// l'ouverture continue, une note le dit.
func (e Engine) userNewSessionWithEnv(obj string, out io.Writer, tok string, env []string, image string, args ...string) (notes []string, err error) {
	if err = e.Exec(obj, false, nil, out, TmuxIn(args...)...); err != nil {
		return nil, err
	}
	vars := userSessionVars(tok, env)
	if len(vars) == 0 {
		return nil, nil
	}
	if serr := e.userSetSessionEnv(obj, out, vars); serr != nil {
		return []string{"variables d'environnement non transmises à la session : " + ScrubMessage(serr.Error())}, nil
	}
	if rerr := e.Exec(obj, false, nil, io.Discard, TmuxIn("respawn-pane", "-k", "-t", "="+CtrSession+":")...); rerr != nil {
		notes = append(notes, "variables posées dans la session : disponibles pour les nouveaux panes seulement ("+imageOrDefault(image)+")")
	}
	return notes, nil
}

// SessionAbsentSure : la session tmux du projet est CERTAINEMENT absente — la commande a tourné dans le conteneur et a répondu « absente ». Une erreur d'exec (conteneur
// injoignable, API en échec) n'est pas une absence : faux, rien ne doit être arrêté sur un doute (CTR_STOP_ON_EXIT, P17).
func (e Engine) SessionAbsentSure(obj string) bool {
	script := `if "$@" >/dev/null 2>&1; then echo PRESENT; else echo ABSENT; fi`
	out, err := e.execOut(obj, userReadTimeout, 64, nil, append([]string{"sh", "-c", script, "sh"}, TmuxIn("has-session", "-t", "="+CtrSession)...)...)
	return err == nil && strings.TrimSpace(string(out)) == "ABSENT"
}

// SessionEnvCommands : les commandes « set-environment -t <session> NOM "valeur" » d'une session tmux (valeurs échappées pour tmux).
func SessionEnvCommands(session string, env []string) (string, error) {
	return tmuxEnvCommands(env, "-t "+session)
}

// TmuxGlobalEnvCommands : les commandes « set-environment -g NOM "valeur" » du tmux du hub (valeurs échappées pour tmux).
func TmuxGlobalEnvCommands(env []string) (string, error) { return tmuxEnvCommands(env, "-g") }

// SourceEnvLocal : exécute des commandes tmux sensibles sur le tmux LOCAL du hub sans qu'aucune valeur ne passe en argv — fichier 0600 sur tmpfs (/dev/shm, sinon
// $XDG_RUNTIME_DIR ; jamais sur disque), « tmux source-file <fichier> », fichier supprimé aussitôt.
func SourceEnvLocal(tmux func(args ...string) *exec.Cmd, cmds string) error {
	dir := "/dev/shm"
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = os.Getenv("XDG_RUNTIME_DIR")
	}
	if dir == "" {
		return errors.New("aucun tmpfs pour transmettre les variables au tmux du hub")
	}
	if out, err := exec.Command("stat", "-f", "-c", "%T", dir).Output(); err != nil || (strings.TrimSpace(string(out)) != "tmpfs" && strings.TrimSpace(string(out)) != "ramfs") {
		return errors.New("le dossier des variables du tmux du hub n'est pas un tmpfs : rien n'est posé")
	}
	if ents, _ := os.ReadDir(dir); len(ents) > 0 { // fichiers résiduels d'un arrêt brutal (SIGKILL) : balayés après 2 min
		for _, de := range ents {
			if strings.HasPrefix(de.Name(), ".cl-env.") {
				if fi, ierr := de.Info(); ierr == nil && time.Since(fi.ModTime()) > 2*time.Minute {
					_ = os.Remove(filepath.Join(dir, de.Name()))
				}
			}
		}
	}
	f, err := os.CreateTemp(dir, ".cl-env.*") // 0600
	if err != nil {
		return errors.New("tmpfs inscriptible absent pour transmettre les variables au tmux du hub")
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(cmds); err != nil {
		f.Close()
		return errors.New("écriture des variables impossible")
	}
	f.Close()
	if out, err := tmux("source-file", f.Name()).CombinedOutput(); err != nil { // la raison de tmux (jamais le contenu du fichier : tmux ne le recopie pas), 1re ligne
		why, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		// liste blanche (jamais la ligne brute de tmux : chemin de socket, nom de session…)
		switch m := strings.ToLower(why); {
		case strings.Contains(m, "no server running"), strings.Contains(m, "server exited"), strings.Contains(m, "error connecting"):
			return errors.New("tmux source-file : serveur tmux absent")
		case strings.Contains(m, "can't find session"), strings.Contains(m, "no current session"), strings.Contains(m, "session not found"):
			return errors.New("tmux source-file : session tmux introuvable")
		case strings.Contains(m, "permission denied"):
			return errors.New("tmux source-file : Permission denied")
		case strings.Contains(m, "too long"):
			return errors.New("tmux source-file : chemin de socket trop long")
		case strings.Contains(m, "unknown option"), strings.Contains(m, "unknown command"), strings.Contains(m, "command not found"):
			return errors.New("tmux source-file : commande ou option tmux inconnue (version de tmux ?)")
		case strings.Contains(m, "no such file or directory"):
			return errors.New("tmux source-file : fichier ou socket introuvable")
		}
		return errors.New("tmux source-file : échec (cause non classée)")
	}
	return nil
}

// EnvSweepAge : âge (mtime) au-delà duquel un « .cl-env.* » est jugé orphelin (#315) — un fichier plus récent peut servir à un autre processus du launcher.
const EnvSweepAge = 2 * time.Minute

// SweepEnvFiles : au démarrage du launcher (interface web ET coque tmux du hub) et à son arrêt propre, supprime les fichiers de variables « .cl-env.* » orphelins laissés par un arrêt brutal
// sur les tmpfs (/dev/shm, $XDG_RUNTIME_DIR) — seulement ceux qui sont à nous : fichiers ordinaires, de l'uid courant, droits 0600, jamais un lien, modifiés il y a plus de minAge
// (minAge <= 0 : tout fichier à nous, même récent).
func SweepEnvFiles(minAge time.Duration) (removed int) {
	now := time.Now()
	for _, dir := range []string{"/dev/shm", os.Getenv("XDG_RUNTIME_DIR")} {
		if dir == "" {
			continue
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range ents {
			if !strings.HasPrefix(de.Name(), ".cl-env.") {
				continue
			}
			p := filepath.Join(dir, de.Name())
			fi, err := os.Lstat(p)
			if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 || !ownedByMe(fi) {
				continue
			}
			if minAge > 0 && now.Sub(fi.ModTime()) <= minAge {
				continue
			}
			if os.Remove(p) == nil {
				removed++
			}
		}
	}
	return removed
}

// tmuxArgvLeakScript : $@ = tmux … ; sort « LEAK NOM » pour chaque « -e NOM=valeur » de l'argv du SERVEUR tmux de la session dont le NOM n'est pas un réglage non secret connu (session créée avant
// le correctif de sécurité : lisible par tout processus du conteneur — jetons, EXTRA_ENVS, env: du projet…). Lecture seule, jamais une valeur.
const tmuxArgvLeakScript = `pid=$("$@" display-message -p '#{pid}' 2>/dev/null) || exit 0
[ -n "$pid" ] && [ -r "/proc/$pid/cmdline" ] || exit 0
prev=""
tr '\0' '\n' < "/proc/$pid/cmdline" | while IFS= read -r l; do
  if [ "$prev" = "-e" ]; then
    case "$l" in *=*) n=${l%%=*}; case "$n" in LANG|HOME|CLAUDE_CONFIG_DIR|XDG_CONFIG_HOME|CLAUDE_CODE_DISABLE_MOUSE|CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS) ;; *) echo "LEAK $n" ;; esac ;; esac
  fi
  prev=$l
done
exit 0`

var leakNameRE = regexp.MustCompile(`^LEAK ([A-Za-z_][A-Za-z0-9_]{0,127})$`)

// legacyArgvNotice : la note à afficher à l'ouverture d'une session EXISTANTE créée avant le correctif (variables, dont des jetons, visibles dans l'argv du serveur tmux), sinon "". Elle ne
// dit que les NOMS des variables. Ni arrêt ni recréation : la session en cours n'est pas détruite ; fermer puis rouvrir le projet la recrée sans secret en argv.
func (e Engine) legacyArgvNotice(obj string) string {
	out, err := e.execOut(obj, userReadTimeout, 4<<10, nil, append([]string{"sh", "-c", tmuxArgvLeakScript, "sh"}, TmuxIn()...)...)
	if err != nil {
		return ""
	}
	var names []string
	seen := map[string]bool{}
	for _, l := range strings.Split(string(out), "\n") {
		if m := leakNameRE.FindStringSubmatch(strings.TrimSpace(l)); m != nil && !seen[m[1]] && len(names) < 12 {
			seen[m[1]] = true
			names = append(names, m[1])
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "session créée avant le correctif de sécurité : les valeurs de " + strings.Join(names, ", ") + " restent visibles dans l'argv de son serveur tmux jusqu'à sa fermeture — ferme puis rouvre le projet"
}

// SetSessionGithubToken : le jeton GitHub (GH_TOKEN, GITHUB_PERSONAL_ACCESS_TOKEN) dans la session tmux DÉJÀ ouverte du projet obj — posé (stdin) ou retiré (tok vide) ; les nouveaux
// panes et teammates en héritent, le claude déjà lancé garde l'ancienne valeur (P4). Sans session : sans effet. Le helper git (gh auth setup-git) lit la variable à chaque appel.
func (e Engine) SetSessionGithubToken(obj, tok string) error {
	if !e.HasSession(obj) {
		return nil
	}
	return e.userSetSessionToken(obj, io.Discard, tok)
}
