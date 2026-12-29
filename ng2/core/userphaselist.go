package core

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Liste à coches de l'ouverture (#466 ; maquette M1 « progression_coches », rendu A retenu ; contrat user-backends.md §5 bis « Liste à coches » et desktop-dispatch.md v8.5.0).
// Le plan COMPLET (phases, paquets, étapes de setup des deux groupes) est affiché dès que l'environnement est transmis ; les coches se déduisent de la phase lue dans le conteneur, de la sonde des paquets et du
// marqueur « setup i/n ». Aucun état n'est stocké : il se calcule à chaque dessin depuis (phase observée, étape, paquets sondés, échec).

// Éléments de la liste (newJob.steps[].items) : états todo ○, running ◌, done ✓, failed ✗.
const (
	ItemTodo    = "todo"
	ItemRunning = "running"
	ItemDone    = "done"
	ItemFailed  = "failed"
)

// PhaseItem : un élément de la liste à coches. G : « commun », « projet » ou « » (conteneur cl.boot 5, sans groupe) ; K : « phase », « pkg » ou « setup » ; N et Note : textes déjà filtrés (phaseDetail).
type PhaseItem struct {
	G    string `json:"g"`
	K    string `json:"k"`
	N    string `json:"n"`
	St   string `json:"st"`
	Note string `json:"note,omitempty"`
}

// rangs des phases du script de démarrage (ordre d'exécution, §5 bis étape 4).
const (
	rkOwner = iota
	rkTools
	rkSudo
	rkEnv
	rkPkgsCommon
	rkSetupCommon
	rkPackages
	rkSetup
)

type planBlock struct {
	key    string
	rank   int
	group  string
	pkgs   []string // paquets de la liste affichable (noms bruts, déjà revalidés)
	steps  []string // libellés des étapes de setup, déjà filtrés (phaseDetail)
	mark   string   // « i/n » du marqueur, quand les étapes ne sont pas connues (environnement non transmis)
	t0, t1 time.Time
	st0    []time.Time
	dur    []time.Duration
	// paquets : sondés installés / installés dès la première sonde du bloc
	installed, pre map[string]bool
	probed         bool
	entries        []string // entrées brutes du groupe (la liste affichable se recalcule quand le gestionnaire de l'image est connu)
	hasList        bool
}

type planView struct {
	blocks   []*planBlock
	legacy   bool
	have     bool
	pm       string
	cur      int // rang de la phase en cours (-1 : aucune)
	curStep  int
	doneUpTo int // les blocs de rang ≤ doneUpTo sont terminés (fin d'une attente qui a réussi)
	failed   bool
	failedBy map[string]bool // noms cités par le refus (dans la liste affichable)
	ready    bool
	printed  int // lignes déjà écrites dans le terminal
	zoneFrom int // première ligne encore redessinable (les lignes avant sont figées)
	lastJSON string
}

func newPlanView() *planView { return &planView{cur: -1, doneUpTo: -1} }

func blockLabelBase(key string, legacy bool) string {
	switch key {
	case "owner":
		return "changement de propriétaire des fichiers (utilisateur modifié ; peut durer plusieurs minutes)"
	case "tools":
		return "installation des outils (tmux, git, curl, sudo, gh)"
	case "sudo":
		return "configuration de sudo"
	case "env":
		return "transmission de l'environnement"
	case "pkgs-common":
		return "paquets communs"
	case "setup-common":
		return "setup commun"
	case "packages":
		if legacy {
			return "paquets"
		}
		return "paquets du projet"
	}
	if legacy {
		return "setup"
	}
	return "setup du projet"
}

func rankOf(key string) int {
	switch key {
	case "owner":
		return rkOwner
	case "tools":
		return rkTools
	case "sudo":
		return rkSudo
	case "env":
		return rkEnv
	case "pkgs-common":
		return rkPkgsCommon
	case "setup-common":
		return rkSetupCommon
	case "packages":
		return rkPackages
	}
	return rkSetup
}

// parsePhaseKey : « tools », « pkgs-common », « setup-common 2/5 »… → clé du bloc et index d'étape (chiffres seulement).
func parsePhaseKey(ph string) (key string, step int, mark string, ok bool) {
	switch ph {
	case "owner", "tools", "sudo", "env", "pkgs-common", "packages":
		return ph, 0, "", true
	}
	for _, pre := range []string{"setup-common ", "setup "} {
		if r, found := strings.CutPrefix(ph, pre); found {
			a, b, f := strings.Cut(r, "/")
			if !f || a == "" || b == "" || len(r) > 12 || strings.Trim(a+b, "0123456789") != "" {
				return "", 0, "", false
			}
			for _, c := range a {
				step = step*10 + int(c-'0')
			}
			return strings.TrimSpace(pre), step, r, true
		}
	}
	return "", 0, "", false
}

func groupOf(key string, legacy bool) string {
	if legacy {
		return ""
	}
	switch key {
	case "packages", "setup":
		return "projet"
	}
	return "commun"
}

// setupLabels : libellés des étapes tels que phaseInfoBoot les calcule (lignes du texte pour cl.boot < 7, étapes sinon), filtrés.
func setupLabels(steps []Step, boot int) []string {
	var raw []string
	if boot > 0 && boot < 7 {
		for _, s := range StepsFlatLines(steps) {
			raw = append(raw, s.Str)
		}
	} else {
		for _, s := range VisibleSteps(steps) {
			raw = append(raw, s.Label())
		}
	}
	out := make([]string, len(raw))
	for i, r := range raw {
		out[i] = phaseDetail(r)
	}
	return out
}

// sync : reconstruit les blocs du plan depuis l'environnement transmis (have) — liste affichable, étapes — en gardant l'état déjà observé (sondes, durées).
func (v *planView) sync(g envGroups, have bool, boot int) {
	legacy := boot > 0 && boot < 6
	v.legacy, v.have = legacy, have
	old := map[string]*planBlock{}
	for _, b := range v.blocks {
		old[b.key] = b
	}
	mk := func(key string) *planBlock {
		b := &planBlock{key: key, rank: rankOf(key), group: groupOf(key, legacy)}
		if o := old[key]; o != nil {
			b.t0, b.t1, b.st0, b.dur, b.installed, b.pre, b.probed, b.mark = o.t0, o.t1, o.st0, o.dur, o.installed, o.pre, o.probed, o.mark
		}
		if b.installed == nil {
			b.installed, b.pre = map[string]bool{}, map[string]bool{}
		}
		return b
	}
	var want []*planBlock
	for _, k := range []string{"tools", "sudo", "env"} {
		want = append(want, mk(k))
	}
	if have {
		pk := func(key string, entries []string) {
			b := mk(key)
			b.entries, b.hasList = entries, true
			b.pkgs = DisplayPackages(entries, v.pm)
			if len(b.pkgs) > 0 {
				want = append(want, b)
			}
		}
		st := func(key string, steps []Step) {
			b := mk(key)
			b.steps = setupLabels(steps, boot)
			if len(b.steps) > 0 {
				want = append(want, b)
			}
		}
		if legacy {
			m := g.merged()
			pk("packages", m.Packages)
			st("setup", m.Setup)
		} else {
			pk("pkgs-common", g.Common.Packages)
			st("setup-common", g.Common.Setup)
			pk("packages", g.projectPackages())
			st("setup", g.Project.Setup)
		}
	}
	// blocs observés mais absents du plan (liste vide après filtrage, phase inattendue) : gardés, sans éléments
	have2 := map[string]bool{}
	for _, b := range want {
		have2[b.key] = true
	}
	for _, o := range v.blocks {
		if !have2[o.key] && (o.rank <= v.cur || o.rank <= v.doneUpTo) {
			want = append(want, mk(o.key))
		}
	}
	sortBlocks(want)
	for _, b := range want {
		if len(b.steps) > 0 && len(b.st0) < len(b.steps) {
			st0, dur := make([]time.Time, len(b.steps)), make([]time.Duration, len(b.steps))
			copy(st0, b.st0)
			copy(dur, b.dur)
			b.st0, b.dur = st0, dur
		}
	}
	v.blocks = want
}

func sortBlocks(bs []*planBlock) {
	for i := 1; i < len(bs); i++ {
		for j := i; j > 0 && bs[j].rank < bs[j-1].rank; j-- {
			bs[j], bs[j-1] = bs[j-1], bs[j]
		}
	}
}

func (v *planView) block(key string) *planBlock {
	for _, b := range v.blocks {
		if b.key == key {
			return b
		}
	}
	return nil
}

// ensure : le bloc d'une phase observée, ajouté (sans éléments) s'il n'est pas dans le plan.
func (v *planView) ensure(key string) *planBlock {
	if b := v.block(key); b != nil {
		return b
	}
	b := &planBlock{key: key, rank: rankOf(key), group: groupOf(key, v.legacy), installed: map[string]bool{}, pre: map[string]bool{}}
	v.blocks = append(v.blocks, b)
	sortBlocks(v.blocks)
	return b
}

// observe : une phase lue dans le conteneur. Rend vrai si elle avance la liste. Une phase de rang inférieur à la courante (conteneur qui redémarre en boucle) n'efface rien.
func (v *planView) observe(ph string, now time.Time) bool {
	key, step, mark, ok := parsePhaseKey(ph)
	if !ok {
		return false
	}
	b := v.ensure(key)
	if b.mark != mark && len(b.steps) == 0 {
		b.mark = mark
	}
	switch {
	case b.rank > v.cur:
		for _, o := range v.blocks {
			if o.rank == v.cur && o.t1.IsZero() {
				o.t1 = now
				v.endStep(o, now)
			}
		}
		v.cur, v.curStep = b.rank, 0
		b.t0 = now
		v.startStep(b, step, now)
		return true
	case b.rank == v.cur && step != v.curStep:
		v.endStep(b, now)
		v.startStep(b, step, now)
		return true
	}
	return false
}

func (v *planView) startStep(b *planBlock, step int, now time.Time) {
	v.curStep = step
	if step >= 1 && step <= len(b.st0) && b.st0[step-1].IsZero() {
		b.st0[step-1] = now
	}
}

func (v *planView) endStep(b *planBlock, now time.Time) {
	if s := v.curStep; s >= 1 && s <= len(b.st0) && !b.st0[s-1].IsZero() && b.dur[s-1] == 0 {
		b.dur[s-1] = now.Sub(b.st0[s-1])
	}
}

// finish : fin d'une attente. ok : la phase en cours est terminée (✓) ; sinon elle est en échec (✗). ready : prêt — tout le plan est ✓.
func (v *planView) finish(ok, ready bool, now time.Time) {
	for _, b := range v.blocks {
		if b.rank == v.cur && b.t1.IsZero() && !b.t0.IsZero() {
			b.t1 = now
			v.endStep(b, now)
		}
	}
	switch {
	case ready:
		v.ready = true
	case ok:
		if v.cur > v.doneUpTo {
			v.doneUpTo = v.cur
		}
	default:
		v.failed = true
	}
}

func (v *planView) blockState(b *planBlock) string {
	switch {
	case v.ready || b.rank <= v.doneUpTo || b.rank < v.cur:
		return ItemDone
	case b.rank == v.cur && v.failed:
		return ItemFailed
	case b.rank == v.cur:
		return ItemRunning
	}
	return ItemTodo
}

func (v *planView) pkgState(b *planBlock, n string) (st, note string) {
	switch bs := v.blockState(b); bs {
	case ItemDone:
		if b.pre[n] {
			note = "déjà présent"
		}
		return ItemDone, note
	case ItemRunning:
		if b.installed[n] {
			if b.pre[n] {
				note = "déjà présent"
			}
			return ItemDone, note
		}
		return ItemRunning, ""
	case ItemFailed:
		switch {
		case b.installed[n]:
			return ItemDone, ""
		case v.failedBy[n] || (len(v.failedBy) == 0 && b.probed):
			return ItemFailed, "non installé"
		}
		return ItemTodo, ""
	}
	return ItemTodo, ""
}

func (v *planView) stepState(b *planBlock, i int) string { // i : 1..n
	switch bs := v.blockState(b); bs {
	case ItemDone, ItemTodo:
		return bs
	default:
		switch {
		case v.curStep < 1 || i > v.curStep:
			return ItemTodo
		case i < v.curStep:
			return ItemDone
		}
		return bs
	}
}

func (v *planView) doneCount(b *planBlock) int {
	n := 0
	for i := range b.steps {
		if v.stepState(b, i+1) == ItemDone {
			n++
		}
	}
	for _, p := range b.pkgs {
		if st, _ := v.pkgState(b, p); st == ItemDone {
			n++
		}
	}
	return n
}

// items : la liste à coches dans l'ordre d'exécution (newJob.steps[].items).
func (v *planView) items() []PhaseItem {
	var out []PhaseItem
	for _, b := range v.blocks {
		switch {
		case len(b.pkgs) > 0:
			for _, p := range b.pkgs {
				st, note := v.pkgState(b, p)
				out = append(out, PhaseItem{G: b.group, K: "pkg", N: phaseDetail(p), St: st, Note: note})
			}
		case len(b.steps) > 0:
			for i, s := range b.steps {
				out = append(out, PhaseItem{G: b.group, K: "setup", N: fmt.Sprintf("%d/%d %s", i+1, len(b.steps), s), St: v.stepState(b, i+1)})
			}
		default:
			n := blockLabelBase(b.key, v.legacy)
			if b.mark != "" {
				n += " " + b.mark
			}
			out = append(out, PhaseItem{G: b.group, K: "phase", N: n, St: v.blockState(b)})
		}
	}
	return out
}

// changedItems : la liste à envoyer à l'interface si elle a changé depuis le dernier envoi.
func (v *planView) changedItems() ([]PhaseItem, bool) {
	it := v.items()
	b, _ := json.Marshal(it)
	if string(b) == v.lastJSON {
		return nil, false
	}
	v.lastJSON = string(b)
	return it, true
}

// probeNames : les paquets à sonder — ceux du bloc de paquets en cours, s'il en a.
func (v *planView) probeNames(key string) []string {
	b := v.block(key)
	if b == nil || b.rank != v.cur || v.failed {
		return nil
	}
	return b.pkgs
}

// applyProbe : le résultat d'une sonde. Le gestionnaire connu, la liste affichable est recalculée (les entrées d'un autre gestionnaire disparaissent) ; les paquets installés passent à ✓.
func (v *planView) applyProbe(key string, r probeResult) {
	b := v.block(key)
	if b == nil {
		return
	}
	if r.PM != "" && r.PM != v.pm {
		v.pm = r.PM
		for _, o := range v.blocks {
			if o.hasList {
				o.pkgs = DisplayPackages(o.entries, v.pm)
			}
		}
	}
	first := !b.probed
	b.probed = true
	if r.PM == "none" {
		return // aucun gestionnaire : rien ne se coche avant la fin de la phase
	}
	for n, ok := range r.Installed {
		if ok {
			b.installed[n] = true
			if first {
				b.pre[n] = true
			}
		}
	}
}

// setRefusal : un refus pendant une phase de paquets — les noms cités par le message (« paquets non installés : a b — voir… ») qui sont dans la liste affichable.
func (v *planView) setRefusal(msg string) {
	rest := msg
	if i := strings.Index(rest, " : "); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.Index(rest, " — "); i >= 0 {
		rest = rest[:i]
	}
	named := map[string]bool{}
	for _, w := range strings.Fields(rest) {
		named[w] = true
	}
	for _, b := range v.blocks {
		if b.rank != v.cur {
			continue
		}
		for _, p := range b.pkgs {
			if named[p] {
				if v.failedBy == nil {
					v.failedBy = map[string]bool{}
				}
				v.failedBy[p] = true
			}
		}
	}
}

// ── rendu ──

const (
	colDim   = "\033[2m"
	colReset = "\033[0m"
)

func mark(st string) (sym, sgr string) {
	switch st {
	case ItemDone:
		return "✓", "32"
	case ItemFailed:
		return "✗", "31"
	case ItemRunning:
		return "◌", "33"
	}
	return "○", "2"
}

func fitText(s string, max int) string {
	if max < 1 {
		max = 1
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func fmtDur(d time.Duration) string { return fmt.Sprintf("%d s", int(d.Seconds())) }

func (v *planView) dur(b *planBlock, now time.Time) (time.Duration, bool) {
	if b.t0.IsZero() {
		return 0, false
	}
	if !b.t1.IsZero() {
		return b.t1.Sub(b.t0), true
	}
	if v.blockState(b) == ItemDone {
		return 0, false
	}
	return now.Sub(b.t0), true
}

// header : la ligne d'un bloc (« ◌ paquets du projet 17/42 34 s »).
func (v *planView) header(b *planBlock, width int, now time.Time, future bool, extra string) string {
	st := v.blockState(b)
	sym, sgr := mark(st)
	label := blockLabelBase(b.key, v.legacy)
	switch {
	case len(b.pkgs) > 0 || len(b.steps) > 0:
		label += fmt.Sprintf(" %d/%d", v.doneCount(b), len(b.pkgs)+len(b.steps))
	case b.mark != "":
		label += " " + b.mark
	}
	label += extra
	d, hasD := v.dur(b, now)
	tail := ""
	if hasD {
		tail = " " + colDim + fmtDur(d) + colReset
	}
	room := width - 1 - 2
	if hasD {
		room -= len(fmtDur(d)) + 1
	}
	label = fitText(label, room)
	if st == ItemTodo {
		return colDim + sym + " " + label + colReset
	}
	return "\033[" + sgr + "m" + sym + colReset + " " + label + tail
}

type pkgCell struct{ st, name string }

// grid : les paquets en colonnes (ordre par colonne), jamais renvoyés à la ligne : largeur de cellule = plus long nom (28 au plus) + 4, colonnes = (largeur − 3) / cellule, au moins 1, sans plafond.
func grid(cells []pkgCell, width int) []string {
	if len(cells) == 0 {
		return nil
	}
	maxn := 0
	for _, c := range cells {
		if n := len([]rune(c.name)); n > maxn {
			maxn = n
		}
	}
	if maxn > 28 {
		maxn = 28
	}
	w := maxn + 4
	cols := (width - 3) / w
	if cols < 1 {
		cols = 1
	}
	nameW := w - 2
	if lim := width - 1 - 3 - 2; nameW > lim { // une seule colonne possible : la largeur du terminal
		nameW = lim
	}
	rows := (len(cells) + cols - 1) / cols
	cols = (len(cells) + rows - 1) / rows
	var out []string
	for r := 0; r < rows; r++ {
		var b strings.Builder
		b.WriteString("   ")
		last := -1
		for c := 0; c < cols; c++ {
			if c*rows+r < len(cells) {
				last = c
			}
		}
		for c := 0; c <= last; c++ {
			i := c*rows + r
			if i >= len(cells) {
				b.WriteString(strings.Repeat(" ", w))
				continue
			}
			sym, sgr := mark(cells[i].st)
			nm := fitText(cells[i].name, nameW)
			b.WriteString("\033[" + sgr + "m" + sym + colReset + " " + nm)
			if c < last {
				b.WriteString(strings.Repeat(" ", w-2-len([]rune(nm))))
			}
		}
		out = append(out, b.String())
	}
	return out
}

// renderBlock : les lignes d'un bloc. fold : 0 plan complet, 1 blocs à venir sur une ligne, 2 paquets / étapes ✓ du bloc en cours résumés, 3 + éléments ◌ coupés après keepOpen.
func (v *planView) renderBlock(b *planBlock, width int, now time.Time, fold, keepOpen int) []string {
	total := len(b.pkgs) + len(b.steps)
	if fold >= 1 && b.rank > v.cur && !v.ready && b.rank > v.doneUpTo && total > 0 {
		unit := "paquets"
		if len(b.steps) > 0 {
			unit = "étapes"
		}
		return []string{v.header(b, width, now, true, fmt.Sprintf(" (%d %s)", total, unit))}
	}
	lines := []string{v.header(b, width, now, false, "")}
	cur := b.rank == v.cur && !v.ready && b.rank > v.doneUpTo
	switch {
	case len(b.pkgs) > 0:
		var cells []pkgCell
		ndone := 0
		for _, p := range b.pkgs {
			st, _ := v.pkgState(b, p)
			if cur && fold >= 2 && st == ItemDone {
				ndone++
				continue
			}
			cells = append(cells, pkgCell{st, phaseDetail(p)})
		}
		if ndone > 0 {
			lines = append(lines, fmt.Sprintf("   \033[32m✓\033[0m %d installés", ndone))
		}
		if cur && fold >= 3 {
			var kept []pkgCell
			open, cut := 0, 0
			for _, c := range cells {
				if c.st == ItemRunning || c.st == ItemTodo {
					if open >= keepOpen {
						cut++
						continue
					}
					open++
				}
				kept = append(kept, c)
			}
			cells = kept
			lines = append(lines, grid(cells, width)...)
			if cut > 0 {
				lines = append(lines, fmt.Sprintf("   … et %d autres \033[33m◌\033[0m", cut))
			}
			return lines
		}
		lines = append(lines, grid(cells, width)...)
	case len(b.steps) > 0:
		ndone, cut, open := 0, 0, 0
		for i, s := range b.steps {
			st := v.stepState(b, i+1)
			if cur && fold >= 2 && st == ItemDone {
				ndone++
				continue
			}
			if cur && fold >= 3 && st != ItemFailed && st != ItemRunning {
				if open >= keepOpen {
					cut++
					continue
				}
				open++
			}
			sym, sgr := mark(st)
			txt := fmt.Sprintf("%d/%d %s", i+1, len(b.steps), s)
			tail := ""
			if st != ItemTodo && !b.st0[i].IsZero() {
				d := b.dur[i]
				if d == 0 && st != ItemDone {
					d = now.Sub(b.st0[i])
				}
				tail = " " + colDim + fmtDur(d) + colReset
				txt = fitText(txt, width-1-5-len(fmtDur(d))-1)
			} else {
				txt = fitText(txt, width-1-5)
			}
			lines = append(lines, "   \033["+sgr+"m"+sym+colReset+" "+txt+tail)
		}
		if ndone > 0 {
			lines = append(lines, fmt.Sprintf("   \033[32m✓\033[0m %d faites", ndone))
		}
		if cut > 0 {
			lines = append(lines, fmt.Sprintf("   … et %d autres ○", cut))
		}
	}
	return lines
}

// render : toutes les lignes du plan et l'index de la première ligne du bloc en cours. La partie figée (avant le bloc en cours) n'est jamais repliée ; la zone redessinée (du bloc en cours à la fin) tient dans lignes − 4.
func (v *planView) render(width, rows int, now time.Time) (lines []string, curStart int) {
	limit := rows - 4
	if limit < 4 {
		limit = 4
	}
	build := func(fold, keep int) (out []string, start int) {
		titled := map[string]bool{}
		start = -1
		for _, b := range v.blocks {
			if b.group != "" && !titled[b.group] {
				titled[b.group] = true
				head, rest := "Projet", " (env-template.yaml + env.yaml)"
				if b.group == "commun" {
					head, rest = "Commun", " (socle et Mes paramètres › Conteneurs)"
				}
				out = append(out, "\033[1m"+head+colReset+colDim+fitText(rest, width-1-len(head))+colReset)
			}
			if start < 0 && b.rank >= v.cur {
				start = len(out)
			}
			f := fold
			if b.rank < v.cur || v.ready || b.rank <= v.doneUpTo {
				f = 0 // phases terminées : figées au-dessus, jamais repliées
			}
			out = append(out, v.renderBlock(b, width, now, f, keep)...)
		}
		if start < 0 {
			start = len(out)
		}
		return out, start
	}
	for fold := 0; fold <= 3; fold++ {
		keep := 1 << 30
		l, s := build(fold, keep)
		if len(l)-s <= limit {
			return l, s
		}
		if fold == 3 {
			l0, s0 := build(3, 0)
			room := limit - (len(l0) - s0)
			if room < 0 {
				room = 0
			}
			l, s = build(3, room)
			return l, s
		}
	}
	return nil, 0
}

// draw : écrit (ou réécrit sur place) la zone du plan. La zone redessinée va du bloc en cours à la fin ; les lignes avant sont figées. Remontée du curseur `ESC[<n>A`, n ≤ hauteur de la zone.
func (v *planView) draw(out io.Writer, width, rows int, now time.Time) {
	lines, start := v.render(width, rows, now)
	if v.zoneFrom > len(lines) {
		v.zoneFrom = len(lines)
	}
	if up := v.printed - v.zoneFrom; up > 0 {
		fmt.Fprintf(out, "\033[%dA", up)
	}
	for i := v.zoneFrom; i < len(lines); i++ {
		fmt.Fprintf(out, "\r\033[K%s\r\n", lines[i])
	}
	if extra := v.printed - len(lines); extra > 0 { // le plan est plus court que ce qui était écrit : lignes en trop effacées
		for k := 0; k < extra; k++ {
			fmt.Fprint(out, "\r\033[K\r\n")
		}
		fmt.Fprintf(out, "\033[%dA", extra)
	}
	v.printed = len(lines)
	if start > v.zoneFrom {
		v.zoneFrom = start
	}
}

// freeze : la zone est fermée — tout ce qui est écrit reste tel quel, le prochain texte (ou la prochaine attente) vient dessous.
func (v *planView) freeze() { v.zoneFrom = v.printed }
