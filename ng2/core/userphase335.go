package core

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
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
	phaseURLCredRE = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^\s/@]+@`)                                                                           // https://user:pw@hôte → https://…@hôte
	phaseNameValRE = regexp.MustCompile(`(?i)(\b[\w.-]*(?:key|token|secret|passw(?:or)?d|pwd|credential|auth)[\w.-]*\s*[=:]\s*)(?:"[^"]*"|'[^']*'|\S+)`) // NOM=valeur secret
	// F1 (#365) : noms courts de secrets — pass, passphrase, pat, cred (seuls ou en composant : GH_PAT=, db_pass: ; jamais « path », « patch ») ; `echo <secret> |` ; options courtes -u / -p
	phaseShortKeyRE = regexp.MustCompile(`(?i)((?:^|[^\w])(?:[\w.-]*[_.-])?(?:pat|pass|passphrase|cred)(?:[_.-][\w.-]*)?\s*[=:]\s*)(?:"[^"]*"|'[^']*'|\S+)`)
	phaseEchoPipeRE = regexp.MustCompile(`(?i)(\becho\s+(?:-[a-z]+\s+)*)(?:"[^"]*"|'[^']*'|[^\s|;&]+)(\s*\|)`)
	phaseShortOptRE = regexp.MustCompile(`(?i)(\s-[up](?:\s+|=))(?:"[^"]*"|'[^']*'|[^\s|;&]+)`)
	phaseGluedOptRE = regexp.MustCompile(`(?i)(\s-[up])[^\s=|;&-][^\s|;&]*`) // -pSECRET (valeur collée à l'option)
	phaseSegmentRE  = regexp.MustCompile(`[^|;&\n]+`)
	phaseOptValRE   = regexp.MustCompile(`(?i)(--?[\w-]*(?:key|token|secret|passw(?:or)?d|pwd)[\w-]*[ =])(?:"[^"]*"|'[^']*'|\S+)`) // --password=… / --token …
)

// maskPhaseSecrets : identifiants d'URL, NOM=valeur et options secrètes, jetons et « Bearer » masqués AVANT toute troncature (une coupe ne doit jamais laisser un début de secret).
func maskPhaseSecrets(s string) string {
	s = phaseBearerRE.ReplaceAllString(s, "${1}…")
	s = phaseURLCredRE.ReplaceAllString(s, "${1}…@")
	s = phaseNameValRE.ReplaceAllString(s, "${1}…")
	s = phaseOptValRE.ReplaceAllString(s, "${1}…")
	s = phaseShortKeyRE.ReplaceAllString(s, "${1}…")
	s = phaseEchoPipeRE.ReplaceAllString(s, "${1}…${2}")
	s = phaseSegmentRE.ReplaceAllStringFunc(s, maskShortOpts)
	return ScrubMessage(s)
}

// phaseNoSecretCmd : commandes dont -u / -p ne portent jamais un secret (liste blanche étroite ; en cas de doute on masque).
var phaseNoSecretCmd = map[string]bool{"mkdir": true, "sudo": true, "su": true, "cp": true, "mv": true, "ln": true, "install": true, "rm": true, "ls": true, "tar": true, "chown": true, "chmod": true, "mktemp": true, "useradd": true, "usermod": true, "ps": true, "id": true, "git": true}

// maskShortOpts : masque la valeur de -u / -p dans un segment de commande, sauf pour une commande de la liste blanche (mkdir -p, sudo -u…).
func maskShortOpts(seg string) string {
	f := strings.Fields(seg)
	for len(f) > 0 && (strings.Contains(f[0], "=") && !strings.HasPrefix(f[0], "-")) { // préfixes d'environnement NOM=valeur
		f = f[1:]
	}
	if len(f) > 0 && phaseNoSecretCmd[strings.TrimPrefix(f[0], "/usr/bin/")] {
		return seg
	}
	seg = phaseShortOptRE.ReplaceAllString(seg, "${1}…")
	return phaseGluedOptRE.ReplaceAllString(seg, "${1}…")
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
	setup := func(label string, lines []string, rest string) string {
		i, ok := idx(rest)
		if !ok {
			return ""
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

// userPhaseText : texte d'une phase sans environnement connu (compatibilité des appelants).
func userPhaseText(ph string) string { _, t := phaseInfo(ph, false, envGroups{}, false); return t }

type phaseHookKey struct{}

// phaseState : titres et phases déjà dits pendant UNE ouverture — plusieurs attentes se suivent (jusqu'à la phase env, puis après le dépôt) : un seul titre par groupe, une seule ligne par phase.
type phaseState struct {
	group string
	said  map[string]bool
}

type phaseStateKey struct{}

func withPhaseState(ctx context.Context) context.Context {
	if _, ok := ctx.Value(phaseStateKey{}).(*phaseState); ok {
		return ctx
	}
	return context.WithValue(ctx, phaseStateKey{}, &phaseState{said: map[string]bool{}})
}

// withPhaseHook : l'appelant (création) reçoit « <groupe> : <texte> » à chaque phase affichée (newJob.steps[].phase, desktop-dispatch.md v7.1.1).
func withPhaseHook(ctx context.Context, f func(phase string)) context.Context {
	return context.WithValue(ctx, phaseHookKey{}, f)
}

// phaseLine : affichage d'une phase à la fois ; la ligne ouverte est TOUJOURS fermée avant tout autre texte écrit dans le terminal.
type phaseLine struct {
	out     io.Writer
	hook    func(string)
	st      *phaseState // groupe titré et phases dites (partagé entre les attentes d'une ouverture)
	text    string      // ligne ouverte (vide : aucune)
	started time.Time
}

func newPhaseLine(ctx context.Context, out io.Writer) *phaseLine {
	pl := &phaseLine{out: out, st: &phaseState{said: map[string]bool{}}}
	if st, ok := ctx.Value(phaseStateKey{}).(*phaseState); ok {
		pl.st = st
	}
	pl.hook, _ = ctx.Value(phaseHookKey{}).(func(string))
	return pl
}

func (p *phaseLine) title(group string) {
	if group == "" || group == p.st.group {
		return
	}
	p.st.group = group
	switch group {
	case "commun":
		fmt.Fprintf(p.out, "\033[1mCommun\033[0m \033[2m(socle et Mes paramètres › Conteneurs)\033[0m\r\n")
	case "projet":
		fmt.Fprintf(p.out, "\033[1mProjet\033[0m \033[2m(env-template.yaml + env.yaml)\033[0m\r\n")
	}
}

// begin : ferme la ligne ouverte par ✓, titre le groupe s'il change, ouvre la ligne de la phase.
func (p *phaseLine) begin(group, text string) {
	p.close(true)
	p.title(group)
	p.text, p.started = text, time.Now()
	p.draw()
	if p.hook != nil {
		if group != "" {
			p.hook(group + " : " + text)
		} else {
			p.hook(text)
		}
	}
}

func (p *phaseLine) draw() {
	fmt.Fprintf(p.out, "\r\033[K\033[33m◌\033[0m %s \033[2m%d s\033[0m", p.text, int(time.Since(p.started).Seconds()))
}

// tick : réécrit la ligne ouverte avec le temps écoulé.
func (p *phaseLine) tick() {
	if p.text != "" {
		p.draw()
	}
}

// close : ferme la ligne ouverte (✓ vert ou ✗ rouge, durée), sans rien faire s'il n'y en a pas.
func (p *phaseLine) close(ok bool) {
	if p.text == "" {
		return
	}
	mark, col := "✓", "32"
	if !ok {
		mark, col = "✗", "31"
	}
	fmt.Fprintf(p.out, "\r\033[K\033[%sm%s\033[0m %s \033[2m%d s\033[0m\r\n", col, mark, p.text, int(time.Since(p.started).Seconds()))
	p.text = ""
}

// SafeJobMessage : message d'état affiché à l'interface (newJob.msg) — mêmes masques que les phases (Bearer/Basic, identifiants d'URL, NOM=valeur, options secrètes, jetons connus), PUIS contrôles C0/C1, bidi et balises retirés et borne de 300 caractères : une coupe ne laisse jamais un début de secret (audit sécurité LOT-6, revue majeur 34).
func SafeJobMessage(s string) string { return SanitizeFailText(maskPhaseSecrets(s)) }
