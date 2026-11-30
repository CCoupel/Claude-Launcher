package core

import (
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Injection du jeton GitHub dans la session d'un projet d'utilisateur (contracts/user-backends.md §8, #281). Le jeton est passé UNIQUEMENT par le stdin
// d'un exec fixe (jamais en argv, jamais dans l'URL d'un kubectl ou d'un docker, jamais sur disque) ; il atteint l'environnement de la session tmux
// du conteneur de l'utilisateur (-e ou set-environment) et le helper git de gh (qui le lit dans GH_TOKEN).

// ghEnvVars : variables posées dans la session.
var ghEnvVars = []string{"GH_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN"}

// tmuxVersionRE : « tmux 3.4 », « tmux 3.3a », « tmux next-3.5 ».
var tmuxVersionRE = regexp.MustCompile(`(\d+)\.(\d+)`)

// tmuxHasNewSessionEnv : tmux ≥ 3.2 (option -e de new-session) d'après la sortie de « tmux -V ».
func tmuxHasNewSessionEnv(v string) bool {
	m := tmuxVersionRE.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return maj > 3 || maj == 3 && min >= 2
}

// ghTokenExec : script fixe — le jeton est lu sur la première ligne du stdin ; le reste de la commande (tmux, gh) est passé en arguments positionnels.
const (
	ghReadExecScript   = `IFS= read -r t; if [ -n "$t" ]; then set -- "$@" -e "GH_TOKEN=$t" -e "GITHUB_PERSONAL_ACCESS_TOKEN=$t"; fi; while IFS= read -r l; do set -- "$@" -e "$l"; done; exec "$@"`
	ghSetEnvScript     = `IFS= read -r t; exec "$@" "$t"`
	ghSetupGitScript   = `IFS= read -r t; GH_TOKEN="$t" gh auth setup-git --hostname github.com && m="${CL_GH_MARKER:-/space/.claude-launcher/gh-helper-set}"; { mkdir -p "$(dirname "$m")" && : > "$m"; }`
	ghUnsetGitScript   = `m="${CL_GH_MARKER:-/space/.claude-launcher/gh-helper-set}"; [ -f "$m" ] || exit 0; git config --global --unset-all credential.https://github.com.helper '^!.*gh auth git-credential' >/dev/null 2>&1; git config --global --unset-all credential.https://gist.github.com.helper '^!.*gh auth git-credential' >/dev/null 2>&1; rm -f "$m"; exit 0`
	ghNoGitHubTokenMsg = "jeton GitHub absent"
)

// tokenStdin : le jeton suivi d'un saut de ligne (jamais ailleurs que dans le stdin de l'exec).
func tokenStdin(tok string) []byte { return []byte(tok + "\n") }

// userNewSession : crée la session tmux du projet. Jeton non vide : posé par -e sur les deux variables, lu sur le stdin ; sinon création ordinaire.
// env : variables NOM=valeur du launcher de l'utilisateur (souris, teams, EXTRA_ENVS) — passées elles aussi par le stdin, une par ligne après le jeton.
func (e Engine) userNewSession(obj string, out io.Writer, tok string, env []string, args ...string) error {
	if tok == "" && len(env) == 0 {
		return e.Exec(obj, false, nil, out, TmuxIn(args...)...)
	}
	argv := append([]string{"sh", "-c", ghReadExecScript, "sh"}, TmuxIn(args...)...)
	var in strings.Builder
	in.WriteString(tok + "\n") // ligne du jeton, vide si aucun
	for _, kv := range env {
		in.WriteString(kv + "\n")
	}
	return e.Exec(obj, false, strings.NewReader(in.String()), out, argv...)
}

// userSetSessionEnv : session déjà ouverte — set-environment des variables du launcher de l'utilisateur (valeur par le stdin, jamais en argv) ; elles
// atteignent les nouveaux panes et teammates, pas le claude déjà lancé.
func (e Engine) userSetSessionEnv(obj string, out io.Writer, env []string) error {
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		argv := append([]string{"sh", "-c", ghSetEnvScript, "sh"}, TmuxIn("set-environment", "-t", "="+CtrSession, k)...)
		if err := e.Exec(obj, false, strings.NewReader(v+"\n"), out, argv...); err != nil {
			return err
		}
	}
	return nil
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

// userSetSessionToken : session déjà ouverte (P4) — set-environment sur les deux variables ; jeton vide : variables retirées (-r). Le claude déjà lancé
// garde l'ancienne valeur, les nouveaux panes et teammates l'héritent.
func (e Engine) userSetSessionToken(obj string, out io.Writer, tok string) error {
	target := "=" + CtrSession
	for _, v := range ghEnvVars {
		if tok == "" {
			if err := e.Exec(obj, false, nil, io.Discard, TmuxIn("set-environment", "-r", "-t", target, v)...); err != nil {
				return err
			}
			continue
		}
		argv := append([]string{"sh", "-c", ghSetEnvScript, "sh"}, TmuxIn("set-environment", "-t", target, v)...)
		if err := e.Exec(obj, false, strings.NewReader(string(tokenStdin(tok))), out, argv...); err != nil {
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

// userOldTmux : le tmux du conteneur est connu et antérieur à 3.2 (pas de « new-session -e »). Version illisible : faux (on tente, avec repli si l'option échoue).
func (e Engine) userOldTmux(obj string) (old bool, version string) {
	v := e.userTmuxVersion(obj)
	return tmuxVersionRE.MatchString(v) && !tmuxHasNewSessionEnv(v), tmuxVersionOf(v)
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

// userNewSessionWithEnv : crée la session avec ses variables. tmux ≥ 3.2 : « new-session -e » (valeurs par le stdin). tmux plus ancien, ou « -e » refusé : session
// créée SANS, variables posées par set-environment (valeurs par le stdin), puis le shell du premier pane est relancé (respawn-pane) pour les recevoir. Jamais
// d'échec à cause des variables : l'ouverture continue, une note le dit.
func (e Engine) userNewSessionWithEnv(obj string, out io.Writer, tok string, env []string, oldTmux bool, image string, args ...string) (notes []string, err error) {
	if !oldTmux {
		if err = e.userNewSession(obj, out, tok, env, args...); err == nil {
			return nil, nil
		}
		if tok == "" && len(env) == 0 {
			return nil, err
		}
		_ = e.Exec(obj, false, nil, io.Discard, TmuxIn("kill-session", "-t", "="+CtrSession)...) // « -e » refusé : repli, la session n'a pu être créée qu'à moitié
	}
	if err = e.userNewSession(obj, out, "", nil, args...); err != nil {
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
		notes = append(notes, "variables posées par set-environment : disponibles pour les nouveaux panes seulement ("+imageOrDefault(image)+")")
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
