package core

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Progression du démarrage d'un conteneur d'utilisateur (#335, maquette M1 retenue ; contrat user-backends.md §5 bis « Progression affichée ») : titres de groupe Commun / Projet, une ligne par phase
// réécrite sur place avec le temps écoulé, fermée par ✓ (vert) ou ✗ (rouge) et sa durée. Aucune autre séquence ANSI que SGR 0/1/2/31/32/33 et l'effacement de ligne.

// envGroups : l'environnement transmis au conteneur, par origine — commun (étapes du launcher et Mes paramètres › Conteneurs) et projet (env-template.yaml + env.yaml).
type envGroups struct{ Common, Project EnvSpec }

func (g envGroups) merged() EnvSpec { return MergeUserEnv(g.Common, g.Project) }

// projectPackages : paquets du groupe projet, sans ceux déjà dans le groupe commun (un paquet présent dans les deux reste dans le commun).
func (g envGroups) projectPackages() []string {
	in := map[string]bool{}
	for _, p := range g.Common.Packages {
		in[p] = true
	}
	var out []string
	for _, p := range g.Project.Packages {
		if !in[p] {
			out = append(out, p)
		}
	}
	return out
}

// userEnvDelivered : dernier environnement transmis à chaque conteneur (objet → envGroups) : il fournit les noms de paquets et les commandes de setup affichés pendant le démarrage (jamais lus dans le conteneur).
var userEnvDelivered sync.Map

const phaseDetailMax = 60

// withEllipsis : « … » de fin de ligne, sans doubler celui d'une coupe ou d'un masque (R2 de la QA 6.2).
func withEllipsis(s string) string {
	if strings.HasSuffix(s, "…") {
		return s
	}
	return s + "…"
}

var (
	phaseBearerRE  = regexp.MustCompile(`(?i)(\b(?:bearer|basic)\s+)\S+`)
	phaseURLCredRE = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^\s/@]+@`)                                                                                                      // https://user:pw@hôte → https://…@hôte
	phaseNameValRE = regexp.MustCompile(`(?i)(\b[\w.-]*(?:key|token|secret|passw(?:or)?d|pwd|credential|auth)[\w.-]*["']?\s*[=:]\s*)(?:"[^"]*"|'[^']*'|\\.|[^\s"'\\]|["'][^\n]*)+`) // NOM=valeur secret (nom éventuellement entre guillemets : JSON)
	// F1 (#365) : noms courts de secrets — pass, passphrase, pat, cred (seuls ou en composant : GH_PAT=, db_pass: ; jamais « path », « patch ») ; `echo <secret> |` ; options courtes -u / -p
	phaseShortKeyRE   = regexp.MustCompile(`(?i)((?:^|[^\w])(?:[\w.-]*[_.-])?(?:pat|pass|passphrase|cred)(?:[_.-][\w.-]*)?["']?\s*[=:]\s*)(?:"[^"]*"|'[^']*'|\\.|[^\s"'\\]|["'][^\n]*)+`)
	phaseEchoPipeRE   = regexp.MustCompile(`(?i)(\b(?:echo|printf)\s+(?:-[a-z]+\s+)*)(?:"[^"]*"|'[^']*'|[^\s|;&]+)(\s*\|)`)
	phasePrintfFmtRE  = regexp.MustCompile(`(?i)(\bprintf\s+(?:"[^"]*"|'[^']*')\s+)(?:"[^"]*"|'[^']*'|[^\s|;&]+)(\s*\|)`)
	phaseHereStringRE = regexp.MustCompile(`(<<<\s*)(?:"[^"]*"|'[^']*'|[^\s|;&]+)`)
	phaseTokRE        = regexp.MustCompile(`(?:[^\s"']|"[^"]*"|'[^']*'|["'].*)+|["']`) // un guillemet non fermé court jusqu'à la fin du segment
	// clé + espace + guillemet NON FERMÉ (aucun guillemet de même sorte ensuite) : `PASS "abc S` — le reste de la ligne est masqué
	phaseKeyOpenQuoteRE = regexp.MustCompile(`(?im)((?:^|[^\w])(?:[\w.-]*(?:key|token|secret|passw(?:or)?d|pwd|credential|auth)[\w.-]*|(?:[\w.-]*[_.-])?(?:pat|pass|passphrase|cred)(?:[_.-][\w.-]*)?)\s+)(?:"[^"\n]*|'[^'\n]*)$`)
	phaseSegmentRE      = regexp.MustCompile(`[^|;&\n]+`)
	phaseOptValRE       = regexp.MustCompile(`(?i)(--?[\w-]*(?:key|token|secret|passw(?:or)?d|pwd)[\w-]*[ =])(?:"[^"]*"|'[^']*'|\\.|[^\s"'\\]|["'][^\n]*)+`) // --password=… / --token …
)

// maskPhaseSecrets : identifiants d'URL, NOM=valeur et options secrètes, jetons et « Bearer » masqués AVANT toute troncature (une coupe ne doit jamais laisser un début de secret).
func maskPhaseSecrets(orig string) string {
	s := orig
	n := normalizeForMask(s)
	s = n // AVANT de masquer : un invisible, une espace exotique ou une lettre pleine chasse ne contourne jamais le masque (#365, audit M1)
	s = phaseBearerRE.ReplaceAllString(s, "${1}…")
	s = phaseURLCredRE.ReplaceAllString(s, "${1}…@")
	s = phaseNameValRE.ReplaceAllString(s, "${1}…")
	s = phaseOptValRE.ReplaceAllString(s, "${1}…")
	s = phaseShortKeyRE.ReplaceAllString(s, "${1}…")
	s = phaseKeyOpenQuoteRE.ReplaceAllString(s, "${1}…")
	s = phaseEchoPipeRE.ReplaceAllString(s, "${1}…${2}")
	s = phasePrintfFmtRE.ReplaceAllString(s, "${1}…${2}")
	s = phaseHereStringRE.ReplaceAllString(s, "${1}…")
	s = phaseSegmentRE.ReplaceAllStringFunc(s, maskShortOpts)
	sc := ScrubMessage(s) // sur la copie normalisée : un jeton coupé par un invisible ou un combinant est reconnu en entier
	if sc == n {          // ni le masque ni ScrubMessage n'ont rien changé : le texte ORIGINAL est rendu tel quel (accents décomposés, combinants et scripts intacts)
		return orig
	}
	return sc
}

// phaseOptOK : liste blanche par COUPLE commande + option (lettres de -u / -p dont la valeur n'est jamais un secret) ; toute autre commande, ou toute autre option, est masquée (en cas de doute, on masque).
// phaseSecretLong : options LONGUES dont la valeur est un secret (nom exact : « --password-stdin » est un drapeau, pas masqué), avec « = » ou valeur séparée.
var phaseSecretLong = map[string]bool{"--user": true, "--proxy-user": true, "--password": true, "--passwd": true, "--pass": true, "--token": true, "--secret": true, "--api-key": true, "--apikey": true, "--auth": true}

var phaseEnvPrefixRE = regexp.MustCompile(`^[A-Za-z_]\w*=`)

var phaseOptOK = map[string]string{"mkdir": "p", "ps": "pu", "ls": "p", "cp": "p", "install": "p", "tar": "p", "git": "pu", "find": "pu", "sort": "u", "python": "u", "python3": "u", "useradd": "u", "usermod": "u", "id": "u", "mktemp": "u", "pip": "U", "pip3": "U", "cd": "P"}

// phaseWrapper : enveloppes dont les options sont ignorées pour évaluer la commande ENVELOPPÉE ; valeur = options qui prennent un argument.
var phaseWrapper = map[string]string{"sudo": "-u -g -h -p -C -T -r -t -D -R -U", "doas": "-u -C", "env": "-u -C -S", "nohup": "", "exec": "-a", "time": "-f -o", "nice": "-n", "command": "", "stdbuf": "-i -o -e", "timeout": "-s -k", "setsid": "", "xargs": "-n -I -P -L -d -E -s", "ionice": "-c -n"}

// phaseShell : commandes dont l'argument de -c est lui-même une commande à analyser.
var phaseShell = map[string]bool{"sh": true, "bash": true, "dash": true, "zsh": true, "su": true, "ksh": true}

// maskShortOpts : masque la valeur de -u / -p dans un segment de commande (séparée, « = » ou collée), sauf couple commande+option de la liste blanche.
func maskShortOpts(seg string) string {
	idx := phaseTokRE.FindAllStringIndex(seg, -1)
	toks := make([]string, len(idx))
	for i, ix := range idx {
		toks[i] = seg[ix[0]:ix[1]]
	}
	r := maskCmdTokens(toks)
	var b strings.Builder
	last := 0
	for i, ix := range idx {
		b.WriteString(seg[last:ix[0]])
		b.WriteString(r[i])
		last = ix[1]
	}
	b.WriteString(seg[last:])
	return b.String()
}

func maskQuoted(tok string) string {
	if n := len(tok); n >= 2 && (tok[0] == '\'' || tok[0] == '"') && tok[n-1] == tok[0] {
		return tok[:1] + phaseSegmentRE.ReplaceAllStringFunc(tok[1:n-1], maskShortOpts) + tok[n-1:]
	}
	if len(tok) >= 1 && (tok[0] == '\'' || tok[0] == '"') { // guillemet non fermé : tout le reste est une commande à analyser
		return tok[:1] + phaseSegmentRE.ReplaceAllStringFunc(tok[1:], maskShortOpts)
	}
	return phaseSegmentRE.ReplaceAllStringFunc(tok, maskShortOpts)
}

func maskCmdTokens(t []string) []string {
	r := append([]string(nil), t...)
	i := 0
	for i < len(t) && phaseEnvPrefixRE.MatchString(t[i]) { // préfixes d'environnement
		i++
	}
	for i < len(t) {
		name := t[i]
		if k := strings.LastIndex(name, "/"); k >= 0 {
			name = name[k+1:]
		}
		valued, wrap := phaseWrapper[name]
		if !wrap {
			break
		}
		i++
		for i < len(t) && strings.HasPrefix(t[i], "-") && len(t[i]) > 1 {
			opt := t[i]
			i++
			for _, v := range strings.Fields(valued) {
				if v == opt && i < len(t) {
					i++
					break
				}
			}
		}
		for name == "env" && i < len(t) && phaseEnvPrefixRE.MatchString(t[i]) {
			i++
		}
		if name == "timeout" && i < len(t) { // durée
			i++
		}
	}
	if i >= len(t) {
		return r
	}
	name := t[i]
	if k := strings.LastIndex(name, "/"); k >= 0 {
		name = name[k+1:]
	}
	if phaseShell[name] {
		for j := i + 1; j+1 < len(t); j++ {
			if t[j] == "-c" || (len(t[j]) > 2 && t[j][0] == '-' && t[j][1] != '-' && strings.HasSuffix(t[j], "c")) {
				r[j+1] = maskQuoted(t[j+1])
			}
		}
		return r
	}
	allowed := phaseOptOK[name]
	start := i + 1
	if strings.HasPrefix(t[i], "-") { // pas de commande (segment qui commence par une option) : évalué comme option, jamais ignoré
		start, allowed = i, ""
	}
	for j := start; j < len(t); j++ {
		tok := t[j]
		if strings.HasPrefix(tok, "--") {
			nm, _, hasEq := strings.Cut(tok, "=")
			if phaseSecretLong[strings.ToLower(nm)] {
				if hasEq {
					r[j] = nm + "=…"
				} else if j+1 < len(t) {
					r[j+1] = "…"
					j++
				}
			}
			continue
		}
		if len(tok) < 2 || tok[0] != '-' || (tok[1] != 'u' && tok[1] != 'p' && tok[1] != 'U' && tok[1] != 'P') {
			continue
		}
		if strings.IndexByte(allowed, tok[1]) >= 0 {
			continue
		}
		switch rest := tok[2:]; {
		case rest == "":
			if j+1 < len(t) {
				r[j+1] = "…"
				j++
			}
		case rest[0] == '=':
			r[j] = tok[:2] + "=…"
		default:
			r[j] = tok[:2] + "…"
		}
	}
	return r
}

// phaseDetail : texte venant de l'environnement transmis, filtré comme une cause d'arrêt (contrôles C0/C1, bidi, balises) et coupé à 60 caractères.
func phaseDetail(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == 0x061C || r == 0x200E || r == 0x200F || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069):
			return ' '
		}
		return r
	}, s)
	s = maskPhaseSecrets(s)
	s = SanitizeFailText(s)
	for strings.Contains(s, "……") {
		s = strings.ReplaceAll(s, "……", "…") // plusieurs masques contigus : une seule ellipse
	}
	if r := []rune(s); len(r) > phaseDetailMax {
		r = r[:phaseDetailMax]
		r[phaseDetailMax-1] = '…'
		if r[phaseDetailMax-2] == '…' { // la coupe tombe sur un masque : pas de double ellipse
			r = r[:phaseDetailMax-1]
		}
		s = string(r)
	}
	return s
}

// phaseInfo : groupe d'une phase et texte affiché. legacy : conteneur cl.boot < 6 (phases packages / setup i/n sur l'environnement fusionné, sans titre de groupe). Texte vide : phase non affichée.
func phaseInfo(ph string, legacy bool, g envGroups, have bool) (group, text string) {
	if legacy {
		return phaseInfoBoot(ph, 5, g, have)
	}
	return phaseInfoBoot(ph, 7, g, have)
}

// phaseInfoBoot : phaseInfo selon la version du script de démarrage du conteneur — < 6 : phases sur l'environnement fusionné ; < 7 : 'setup i/n' compte des LIGNES (script d'avant #437) ; >= 7 : des ÉTAPES, avec leur libellé.
func phaseInfoBoot(ph string, boot int, g envGroups, have bool) (group, text string) {
	legacy := boot > 0 && boot < 6
	idx := func(rest string) (i int, ok bool) { // « <i>/<n> » : chiffres seulement
		a, b, found := strings.Cut(rest, "/")
		if !found || a == "" || b == "" || len(rest) > 12 || strings.Trim(a+b, "0123456789") != "" {
			return 0, false
		}
		for _, c := range a {
			i = i*10 + int(c-'0')
		}
		return i, true
	}
	pkgs := func(list []string, label string) string {
		if !have || len(list) == 0 {
			return label + "…"
		}
		return fmt.Sprintf("%s (%d) : %s", label, len(list), withEllipsis(phaseDetail(strings.Join(list, ", "))))
	}
	setup := func(label string, steps []Step, rest string) string {
		i, ok := idx(rest)
		if !ok {
			return ""
		}
		var lines []string
		if boot > 0 && boot < 7 {
			for _, s := range StepsFlatLines(steps) {
				lines = append(lines, s.Str)
			}
		} else {
			for _, s := range VisibleSteps(steps) {
				lines = append(lines, s.Label())
			}
		}
		t := label + " " + rest
		if have && i >= 1 && i <= len(lines) {
			return t + " : " + withEllipsis(phaseDetail(lines[i-1]))
		}
		return t + "…"
	}
	switch {
	case ph == "tools":
		return "commun", "installation des outils (tmux, git, curl, sudo, gh)…"
	case ph == "sudo":
		return "commun", "configuration de sudo…"
	case ph == "owner":
		return "commun", "changement de propriétaire des fichiers (utilisateur modifié ; peut durer plusieurs minutes)…"
	case ph == "env":
		return "commun", "transmission de l'environnement…"
	case ph == "pkgs-common":
		return "commun", pkgs(g.Common.Packages, "paquets communs")
	case ph == "packages" && legacy:
		return "", pkgs(g.merged().Packages, "paquets")
	case ph == "packages":
		return "projet", pkgs(g.projectPackages(), "paquets du projet")
	}
	if r, ok := strings.CutPrefix(ph, "setup-common "); ok {
		if t := setup("setup commun", g.Common.Setup, r); t != "" {
			return "commun", t
		}
	}
	if r, ok := strings.CutPrefix(ph, "setup "); ok {
		if legacy {
			if t := setup("setup", g.merged().Setup, r); t != "" {
				return "", t
			}
		} else if t := setup("setup du projet", g.Project.Setup, r); t != "" {
			return "projet", t
		}
	}
	return "", ""
}

type phaseHookKey struct{}
type itemsHookKey struct{}
type termSizeKey struct{}

// phaseState : plan et phases déjà dits pendant UNE ouverture — plusieurs attentes se suivent (jusqu'à la phase env, puis après le dépôt) : un seul plan, une seule ligne par phase.
type phaseState struct {
	said map[string]bool
	view *planView
}

type phaseStateKey struct{}

func withPhaseState(ctx context.Context) context.Context {
	if _, ok := ctx.Value(phaseStateKey{}).(*phaseState); ok {
		return ctx
	}
	return context.WithValue(ctx, phaseStateKey{}, &phaseState{said: map[string]bool{}, view: newPlanView()})
}

// withPhaseHook : l'appelant (création) reçoit « <groupe> : <texte> » à chaque phase affichée (newJob.steps[].phase, desktop-dispatch.md v7.1.1).
func withPhaseHook(ctx context.Context, f func(phase string)) context.Context {
	return context.WithValue(ctx, phaseHookKey{}, f)
}

// withItemsHook : l'appelant (création) reçoit la liste à coches COMPLÈTE à chaque changement (newJob.steps[].items, desktop-dispatch.md v8.5.0).
func withItemsHook(ctx context.Context, f func([]PhaseItem)) context.Context {
	return context.WithValue(ctx, itemsHookKey{}, f)
}

// withTermSize : taille (colonnes, lignes) du terminal de l'onglet d'ouverture ; à défaut 80 × 24.
func withTermSize(ctx context.Context, f func() (int, int)) context.Context {
	if f == nil {
		return ctx
	}
	return context.WithValue(ctx, termSizeKey{}, f)
}

// phaseLine : affichage de la liste à coches ; la zone redessinée est TOUJOURS fermée avant tout autre texte écrit dans le terminal.
type phaseLine struct {
	out   io.Writer
	hook  func(string)
	items func([]PhaseItem)
	size  func() (int, int)
	st    *phaseState // plan et phases dites (partagé entre les attentes d'une ouverture)
	v     *planView
}

func newPhaseLine(ctx context.Context, out io.Writer) *phaseLine {
	pl := &phaseLine{out: out, st: &phaseState{said: map[string]bool{}, view: newPlanView()}}
	if st, ok := ctx.Value(phaseStateKey{}).(*phaseState); ok {
		pl.st = st
	}
	pl.v = pl.st.view
	pl.hook, _ = ctx.Value(phaseHookKey{}).(func(string))
	pl.items, _ = ctx.Value(itemsHookKey{}).(func([]PhaseItem))
	pl.size, _ = ctx.Value(termSizeKey{}).(func() (int, int))
	return pl
}

func (p *phaseLine) dims() (int, int) {
	if p.size != nil {
		if c, r := p.size(); c >= 20 && r >= 8 {
			return c, r
		}
	}
	return 80, 24
}

// sync : le plan suit l'environnement transmis (noms de paquets, étapes de setup) et la version du script du conteneur.
func (p *phaseLine) sync(g envGroups, have bool, boot int) { p.v.sync(g, have, boot) }

func (p *phaseLine) draw() {
	w, h := p.dims()
	p.v.draw(p.out, w, h, time.Now())
	if p.items != nil {
		if it, changed := p.v.changedItems(); changed {
			p.items(it)
		}
	}
}

// begin : la phase ph vient d'être lue — la liste avance (✓ pour ce qui précède, ◌ pour elle) ; hook de création : « <groupe> : <texte> ».
func (p *phaseLine) begin(ph, group, text string) {
	p.v.observe(ph, time.Now())
	p.draw()
	if p.hook != nil {
		if group != "" {
			p.hook(group + " : " + text)
		} else {
			p.hook(text)
		}
	}
}

// tick : réécrit la zone avec les temps écoulés.
func (p *phaseLine) tick() {
	if p.v.cur >= 0 {
		p.draw()
	}
}

// close : ferme la zone — la phase en cours terminée (ok) ou en échec (✗) ; rien d'écrit s'il n'y a pas de plan. Appelable plusieurs fois.
func (p *phaseLine) close(ok bool) {
	if p.v.cur < 0 {
		return
	}
	p.v.finish(ok, false, time.Now())
	p.draw()
	p.v.freeze()
}

// ready : le conteneur est prêt — tout le plan est ✓.
func (p *phaseLine) ready() {
	if p.v.cur < 0 {
		return
	}
	p.v.finish(true, true, time.Now())
	p.draw()
	p.v.freeze()
}

// SafeJobMessage : message d'état affiché à l'interface (newJob.msg) — mêmes masques que les phases (Bearer/Basic, identifiants d'URL, NOM=valeur, options secrètes, jetons connus), PUIS contrôles C0/C1, bidi et balises retirés et borne de 300 caractères : une coupe ne laisse jamais un début de secret (audit sécurité LOT-6, revue majeur 34).
func SafeJobMessage(s string) string { return SanitizeFailText(maskPhaseSecrets(s)) }

// normalizeForMask : texte replié pour le masquage — invisibles et bidi retirés, espaces exotiques (U+00A0, U+2000–200A, U+202F, U+205F, U+3000…) en espace, U+2028/2029 en retour à la ligne, ASCII pleine chasse (U+FF01–FF5E) ramené à l'ASCII, C1 en espace.
func normalizeForMask(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x80:
			return r
		case r >= 0x80 && r <= 0x9F, r == 0xA0, r == 0x1680, r >= 0x2000 && r <= 0x200A, r == 0x202F, r == 0x205F, r == 0x3000:
			return ' '
		case r == 0x2028 || r == 0x2029:
			return '\n'
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		case badTextRune(r), unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r): // invisibles, marques combinantes (PASS<U+0300>WORD)
			return -1
		}
		return r
	}, s)
}
