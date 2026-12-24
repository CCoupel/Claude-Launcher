package core

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// Instantané d'un projet (v8.2.1, #398 ; contracts/companion-snapshot.md) : tout ce que le détail et la carte lisent — configuration du template, agents du registre, source du
// template, env.json (image) et carte git — en UN SEUL exec du compagnon, au lieu de 4 à 5 toutes les 3 s.

// ProjectSnapshot : l'instantané d'un projet. Un fichier absent, lien, ou de plus de 64 Kio est OMIS (nil), jamais tronqué.
type ProjectSnapshot struct {
	Card            UserCard
	Teammates       []Teammate
	Config          []byte      // .claude/project-config.json
	TemplateSource  []byte      // TEMPLATE_claude/.template-source.json, sinon .claude/.template-source.json
	EnvJSON         []byte      // .claude-launcher/env.json
	Milestones      []byte      // fichier brut des milestones du dépôt du projet (…/claude-launcher-cache/milestones/<owner>__<repo>.json du .claude du compagnon), lecture seule, ≤ 1 Mio ; nil si absent (P5, #446)
	MilestonesMtime int64       // son mtime (secondes Unix)
	Team            *TeamConfig // config de team du projet : jamais remplie par Snapshot (cache team 5 s, FindProjectTeam)
}

const (
	snapMagic     = "@@SNAP1"
	snapMaxAgents = 80
	snapMaxFile   = companionMaxFile // 64 Kio
)

// snapFixedRels : fichiers lus dans cet ordre ; les agents (.claude/agents/*.md) suivent.
var snapFixedRels = []string{".claude/project-config.json", "TEMPLATE_claude/.template-source.json", ".claude/.template-source.json", ".claude-launcher/env.json"}

// snapHeadSrc : lecture gardée d'un fichier du projet — mêmes gardes que CompanionReadFile (ordinaire, ni lien, realpath sous le projet, ≤ 64 Kio ; trop gros : omis). $p : projet (companionGuardSrc).
// Seuls des chemins fixes ou .claude/agents/<nom sûr>.md sont lus : jamais .claude/.credentials.json (le compagnon voit .claude du stockage, pas celui du projet).
const snapHeadSrc = `emit() { t="$p/$1"; [ -f "$t" ] && [ ! -L "$t" ] || return 0
rt=$(realpath -- "$t") || return 0; case "$rt" in "$p"/*) ;; *) return 0 ;; esac
sz=$(stat -c %s -- "$rt") || return 0; [ "$sz" -le 65536 ] || return 0
printf '@@F %s %s\n' "$1" "$sz"; head -c "$sz" -- "$rt"; printf '\n'; }
printf '@@SNAP1\n'
emit .claude/project-config.json; emit TEMPLATE_claude/.template-source.json; emit .claude/.template-source.json; emit .claude-launcher/env.json
n=0; for f in "$p"/.claude/agents/*.md; do b="${f##*/}"; case "$b" in *[!A-Za-z0-9._-]*|'*.md') continue ;; esac
n=$((n+1)); [ "$n" -le 80 ] || break; emit ".claude/agents/$b"; done
o=$(sed -n '/^\[remote "origin"\]/,/^\[/{s/^[[:space:]]*url[[:space:]]*=[[:space:]]*//p}' "$p/.git/config" 2>/dev/null | head -n 1)
r=${o#*github.com[:/]}; [ "$r" != "$o" ] && { r=${r%.git}; w=${r%%/*}; m=${r#*/}
case "$w$m" in ''|*[!A-Za-z0-9._/-]*|*/*/*) ;; *) m=${m%%/*}; f="/space/.claude/claude-launcher-cache/milestones/${w}__${m}.json"
if [ -f "$f" ] && [ ! -L "$f" ]; then rt=$(realpath -- "$f") && case "$rt" in /space/.claude/claude-launcher-cache/milestones/*) sz=$(stat -c %s -- "$rt") && [ "$sz" -le 1048576 ] && { printf '@@M %s %s\n' "$sz" "$(stat -c %Y -- "$rt")"; head -c "$sz" -- "$rt"; printf '\n'; } ;; esac; fi ;; esac; }
printf '@@CARD\n'
(
`

// snapScript : lecture groupée + carte git (userCardScript : git seulement sur un dépôt à configuration sûre, audit M1).
var snapScript = snapHeadSrc + userCardScript + "\n)\nprintf '\\n@@END\\n'\n"

// Snapshot : UN exec du compagnon. Noms invalides : refus sans exec. Sortie illisible : erreur, jamais un instantané inventé.
func (f companionFiles) Snapshot(ctx context.Context, cat, proj string) (ProjectSnapshot, error) {
	if ValidUserProjectName(cat) != "" || ValidUserProjectName(proj) != "" {
		return ProjectSnapshot{}, errors.New("nom de projet invalide")
	}
	if err := f.E.companionUsable(ctx); err != nil {
		return ProjectSnapshot{}, err
	}
	uid, gid, uerr := f.E.companionUID(cat, proj)
	if uerr != nil {
		return ProjectSnapshot{}, uerr
	}
	out, err := f.E.companionExecArgs(ctx, int(uid), int(gid), cat, proj, nil, snapScript)
	if err != nil {
		return ProjectSnapshot{}, errors.New("lecture du projet impossible")
	}
	return parseSnapshot(out)
}

// parseSnapshot : la sortie de snapScript (« @@SNAP1 », blocs « @@F <rel> <taille> » + octets + saut de ligne, « @@CARD », lignes de la carte, « @@END »).
func parseSnapshot(out []byte) (ProjectSnapshot, error) {
	bad := errors.New("lecture du projet impossible : réponse du compagnon illisible")
	rest, ok := bytes.CutPrefix(out, []byte(snapMagic+"\n"))
	if !ok {
		return ProjectSnapshot{}, bad
	}
	files := map[string][]byte{}
	var ms []byte
	var msMt int64
	for {
		if card, ok := bytes.CutPrefix(rest, []byte("@@CARD\n")); ok {
			card, ok = bytes.CutSuffix(card, []byte("\n@@END\n"))
			if !ok {
				return ProjectSnapshot{}, bad
			}
			s := snapshotOf(files, parseUserCard(card))
			s.Milestones, s.MilestonesMtime = ms, msMt
			return s, nil
		}
		line, tail, found := bytes.Cut(rest, []byte("\n"))
		if !found {
			return ProjectSnapshot{}, bad
		}
		f := strings.Fields(string(line))
		if len(f) == 3 && f[0] == "@@M" { // fichier des milestones (P5) : taille puis mtime ; irrégulier → champ omis, jamais une erreur de l'instantané
			n, err1 := strconv.Atoi(f[1])
			mt, err2 := strconv.ParseInt(f[2], 10, 64)
			if err1 == nil && err2 == nil && n >= 0 && n <= msRawMaxFile && len(tail) >= n+1 && tail[n] == '\n' && ms == nil {
				ms, msMt = append([]byte(nil), tail[:n]...), mt
				rest = tail[n+1:]
				continue
			}
			rest = skipToMarker(tail) // contenu inutilisable : sauté jusqu'au prochain marqueur « @@ », sans désynchroniser les blocs suivants
			continue
		}
		if len(f) != 3 || f[0] != "@@F" || !snapRelOK(f[1]) {
			return ProjectSnapshot{}, bad
		}
		n, err := strconv.Atoi(f[2])
		if err != nil || n < 0 || n > snapMaxFile || len(tail) < n+1 || tail[n] != '\n' {
			return ProjectSnapshot{}, bad
		}
		if _, dup := files[f[1]]; dup {
			return ProjectSnapshot{}, bad
		}
		files[f[1]] = append([]byte(nil), tail[:n]...)
		rest = tail[n+1:]
	}
}

// snapRelOK : un chemin que snapScript peut rendre (jamais autre chose).
func snapRelOK(rel string) bool {
	for _, r := range snapFixedRels {
		if rel == r {
			return true
		}
	}
	b, ok := strings.CutPrefix(rel, ".claude/agents/")
	return ok && strings.HasSuffix(b, ".md") && !strings.ContainsAny(b, "/\x00\n ") && b != ".md"
}

func snapshotOf(files map[string][]byte, card UserCard) ProjectSnapshot {
	s := ProjectSnapshot{Card: card, Config: files[".claude/project-config.json"], EnvJSON: files[".claude-launcher/env.json"]}
	s.TemplateSource = files["TEMPLATE_claude/.template-source.json"]
	if s.TemplateSource == nil {
		s.TemplateSource = files[".claude/.template-source.json"]
	}
	s.Teammates = teammatesFrom(snapAgentSrc{files})
	return s
}

// snapAgentSrc : le registre lu dans les fichiers de l'instantané (même logique que sur disque : teammatesFrom).
type snapAgentSrc struct{ files map[string][]byte }

func (s snapAgentSrc) file(rel string) ([]byte, bool) { b, ok := s.files[rel]; return b, ok }

func (s snapAgentSrc) names() []string {
	var out []string
	for rel := range s.files {
		if n, ok := strings.CutPrefix(rel, ".claude/agents/"); ok {
			if n, ok = strings.CutSuffix(n, ".template.md"); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

func (s snapAgentSrc) tag() string {
	for _, c := range []string{"TEMPLATE_claude/.template-source.json", ".claude/.template-source.json"} {
		if b, ok := s.files[c]; ok {
			return tagOf(b)
		}
	}
	return ""
}

// Snapshot (local) : mêmes données par lecture directe (mêmes gardes que Read), aucun exec compagnon.
func (l localFiles) Snapshot(ctx context.Context, cat, proj string) (ProjectSnapshot, error) {
	if !segsOK(cat, proj) {
		return ProjectSnapshot{}, errors.New("nom de projet invalide")
	}
	if err := l.Ready(ctx); err != nil {
		return ProjectSnapshot{}, err
	}
	card, err := l.ReadCard(ctx, cat, proj)
	if err != nil {
		return ProjectSnapshot{}, err
	}
	files := map[string][]byte{}
	rd := func(rel string) {
		if b, err := l.Read(ctx, cat, proj, rel); err == nil && len(b) <= snapMaxFile {
			files[rel] = b
		}
	}
	for _, r := range snapFixedRels {
		rd(r)
	}
	if es, err := l.ReadDir(ctx, cat, proj, ".claude/agents"); err == nil {
		n := 0
		for _, e := range es {
			if !e.Dir && snapRelOK(".claude/agents/"+e.Name) && n < snapMaxAgents {
				n++
				rd(".claude/agents/" + e.Name)
			}
		}
	}
	return snapshotOf(files, card), nil
}

// TemplateTag : la version du template du projet (champ tag du .template-source.json de l'instantané) ; "" si inconnue.
func (s ProjectSnapshot) TemplateTag() string { return tagOf(s.TemplateSource) }

// skipToMarker : saute les lignes jusqu'à la prochaine commençant par « @@ » (début de bloc ou fin).
func skipToMarker(b []byte) []byte {
	for len(b) > 0 && !bytes.HasPrefix(b, []byte("@@")) {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return nil
		}
		b = b[i+1:]
	}
	return b
}
