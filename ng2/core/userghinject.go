package core

import (
	"errors"
	"io"
	"regexp"
	"strings"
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
// écrit sur tmpfs (0600) depuis le stdin d'un exec fixe, lu par « tmux source-file <fichier> » puis supprimé aussitôt : l'argv ne porte que le chemin du fichier.

const (
	// tmuxEnvFileScript : $@ = tmux … source-file ; stdin = commandes tmux. Fichier 0600 dans /dev/shm (tmpfs ; jamais sur disque : sans tmpfs inscriptible, rien n'est écrit), supprimé à la sortie.
	tmuxEnvFileScript = `umask 077
d=/dev/shm; if [ ! -d "$d" ] || [ ! -w "$d" ]; then d="${XDG_RUNTIME_DIR:-/nonexistent}"; fi
if [ ! -d "$d" ] || [ ! -w "$d" ]; then echo "aucun tmpfs inscriptible pour transmettre les variables" >&2; exit 9; fi
f=$(mktemp "$d/.cl-env.XXXXXX") || exit 9
trap 'rm -f "$f"' EXIT HUP INT TERM
cat > "$f" || exit 9
"$@" "$f"`
	ghSetupGitScript   = `IFS= read -r t; GH_TOKEN="$t" gh auth setup-git --hostname github.com && m="${CL_GH_MARKER:-/space/.claude-launcher/gh-helper-set}"; { mkdir -p "$(dirname "$m")" && : > "$m"; }`
	ghUnsetGitScript   = `m="${CL_GH_MARKER:-/space/.claude-launcher/gh-helper-set}"; [ -f "$m" ] || exit 0; git config --global --unset-all credential.https://github.com.helper '^!.*gh auth git-credential' >/dev/null 2>&1; git config --global --unset-all credential.https://gist.github.com.helper '^!.*gh auth git-credential' >/dev/null 2>&1; rm -f "$m"; exit 0`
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
	in, err := tmuxEnvCommands(env)
	if err != nil {
		return err
	}
	argv := append([]string{"sh", "-c", tmuxEnvFileScript, "sh"}, TmuxIn("source-file")...)
	return e.Exec(obj, false, strings.NewReader(in), out, argv...)
}

// tmuxEnvCommands : le fichier de commandes tmux (une ligne « set-environment -t =cl NOM "valeur" » par variable).
func tmuxEnvCommands(env []string) (string, error) {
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
		in.WriteString("set-environment -t =" + CtrSession + " " + k + " " + q + "\n")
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
		return []string{"`gh` absent de l'image " + img + " : git https sans jeton (push/pull demanderont un mot de passe) — ajoute `gh` à ton image ou utilise une image qui le contient"}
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

// userTmuxVersion : « tmux -V » du conteneur ("" si illisible).
func (e Engine) userTmuxVersion(obj string) string {
	out, err := e.execOut(obj, userReadTimeout, 256, nil, "tmux", "-V")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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

func tmuxVersionOf(v string) string {
	if m := tmuxVersionRE.FindString(v); m != "" {
		return m
	}
	return "?"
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
