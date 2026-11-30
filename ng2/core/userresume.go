package core

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Reprise de session d'un projet d'utilisateur (#281 cycle 2, C2b, contracts/user-backends.md §7 bis) : la dernière conversation est lue DANS le conteneur en marche
// par un exec fixe (sortie bornée, jamais de démarrage pour lire) ; le launcher ne reçoit que l'identifiant, la date, les noms des teammates et des drapeaux.
// Les règles (never / ask / always, âge maximal, /end-session, leader vivant) sont celles de l'admin (resume.go).

// sessionIDRE : identifiant de conversation accepté (UUID de claude) ; tout le reste est ignoré.
var sessionIDRE = regexp.MustCompile(`^[0-9a-f-]{36}$`)

// userLastSessionScript : $1 = dossier .claude, $2 = nom encodé du projet (ProjectDirName). Lignes émises : « S <id> <mtime> », « E » (marque /end-session),
// « X <mtime> » (sortie propre de claude), « T <nom> » (teammates), « L1 » / « L0 » (leader vivant / disparu). Aucune ligne : pas de conversation.
const userLastSessionScript = `d="$1/projects/$2"
[ -d "$d" ] || exit 0
f=$(ls -1t "$d"/*.jsonl 2>/dev/null | while read -r x; do [ -s "$x" ] && { echo "$x"; break; }; done)
[ -n "$f" ] || exit 0
id=$(basename "$f" .jsonl)
echo "S $id $(stat -c %Y "$f" 2>/dev/null)"
grep -qF '<command-name>/end-session</command-name>' "$f" 2>/dev/null && echo E
x="$1/claude-launcher-ng2/clean-exit/$2"; [ -f "$x" ] && echo "X $(stat -c %Y "$x" 2>/dev/null)"
t="$1/teams/session-$(printf %s "$id" | head -c 8)/config.json"
if [ -f "$t" ] && grep -qF "\"leadSessionId\": \"$id\"" "$t" 2>/dev/null; then
  grep -o '"name": *"[^"]\{1,64\}"' "$t" | head -n 52 | sed 's/^"name": *"\(.*\)"$/T \1/'
  pid=$(tr -d '\n' < "$t" | sed -n 's/.*"leadProcess" *: *{[^}]*"pid" *: *\([0-9]\{1,9\}\).*/\1/p')
  if [ -n "$pid" ]; then if kill -0 "$pid" 2>/dev/null; then echo L1; else echo L0; fi; fi
fi
exit 0`

// UserLastSession : dernière conversation du projet (dossier dir), lue dans le conteneur obj EN MARCHE ; ok faux s'il n'y en a pas. Le conteneur n'est jamais démarré.
func (e Engine) UserLastSession(obj, dir string) (Resumable, bool, error) {
	out, err := e.execOut(obj, userReadTimeout, 64<<10, nil, "sh", "-c", userLastSessionScript, "sh", UserClaudeDir, ProjectDirName(dir))
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return Resumable{}, false, errors.New("lecture de la dernière conversation impossible")
	}
	r, ok := ParseLastSession(string(out))
	return r, ok, nil
}

// ParseLastSession : sortie de userLastSessionScript. Identifiant invalide ou sans date : aucune conversation.
func ParseLastSession(out string) (Resumable, bool) {
	var r Resumable
	have := false
	var cleanAt time.Time
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "S "):
			f := strings.Fields(l[2:])
			if len(f) != 2 || !sessionIDRE.MatchString(f[0]) {
				return Resumable{}, false
			}
			n, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil || n <= 0 {
				return Resumable{}, false
			}
			r.ID, r.Mod, have = f[0], time.Unix(n, 0), true
		case l == "E":
			r.Ended = true
		case strings.HasPrefix(l, "X "):
			if n, err := strconv.ParseInt(strings.TrimSpace(l[2:]), 10, 64); err == nil && n > 0 {
				cleanAt = time.Unix(n, 0)
			}
		case strings.HasPrefix(l, "T "):
			name := strings.TrimSpace(cleanLine(l[2:], 64))
			if name != "" && name != "team-lead" && !strings.HasPrefix(name, "session-") && len(r.Teammates) < 50 {
				r.Teammates = append(r.Teammates, name)
			}
		case l == "L1":
			r.InUse = true
		case l == "L0":
			r.Crashed = true
		}
	}
	if !have {
		return Resumable{}, false
	}
	if !cleanAt.IsZero() && !r.Mod.After(cleanAt) { // claude s'est terminé proprement après la dernière écriture : close, comme /end-session
		r.Ended = true
	}
	return r, true
}

// UserPending : la conversation r est-elle à proposer ? — ni close, ni ouverte ailleurs (leader vivant), de moins de RESUME_MAX_AGE_H heures (24 h si la reprise
// est désactivée) : la même décision que PendingSession de l'admin ; c'est elle que signale l'icône « ↺ » de l'arbre.
func (c Config) UserPending(r Resumable, ok bool) (Resumable, bool) {
	maxAge := time.Duration(c.ResumeMaxAgeH) * time.Hour
	if maxAge <= 0 {
		maxAge = 24 * time.Hour
	}
	if !ok || r.InUse || r.Ended || time.Since(r.Mod) >= maxAge {
		return r, false
	}
	return r, true
}

// userCleanExitShell : suite bash de la commande claude — pose le marqueur de sortie propre du projet si claude s'est terminé lui-même (ou sur SIGINT) ;
// tué par un signal (OOM…), c'est un crash. Marqueur dans le stockage de l'utilisateur, lu par userLastSessionScript.
func userCleanExitShell(dir string) string {
	m := UserClaudeDir + "/claude-launcher-ng2/clean-exit/" + ProjectDirName(dir)
	return "_ce=$?; (( _ce < 128 || _ce == 130 )) && mkdir -p " + Shq(UserClaudeDir+"/claude-launcher-ng2/clean-exit") + " && touch " + Shq(m)
}

// UserStartCommandResume : UserStartCommandWith avec la reprise de la dernière conversation selon RESUME_MODE de l'utilisateur (never, ask, always) : « claude
// --resume <id> » (id validé) à la place d'un lancement neuf, la team perdue étant relancée par la consigne de ResumePrompt. ok faux : lancement ordinaire.
func UserStartCommandResume(cat, name, claudeOptions string, c Config, r Resumable, ok bool) string {
	dir := UserProjectDir(cat, name)
	fresh := UserStartCommandWith(cat, name, claudeOptions)
	r, pending := c.UserPending(r, ok)
	if !pending || c.ResumeMode == "never" || !sessionIDRE.MatchString(r.ID) {
		return fresh + "; " + userCleanExitShell(dir)
	}
	// fresh = « cd … && … && claude <options> --settings … » ; la reprise ajoute « --resume <id> » (et la consigne) à la même commande
	resume := fresh + " --resume " + Shq(r.ID)
	if p := ResumePrompt(r); p != "" {
		resume += " " + Shq(p)
	}
	return c.resumePre(r) + "if [[ -n $_rs ]]; then " + resume + "; else " + fresh + "; fi; " + userCleanExitShell(dir)
}
