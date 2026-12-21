package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Mise en page des teams, commune aux interfaces (coque tmux : ui/tmux/layout.go,
// interface native : ui/desktop) : le teamleader et les agents « cdp » en haut,
// les autres teammates dessous (actifs d'abord, ordre MRU, puis inactifs par
// nom), sur une ligne jusqu'à 5 teammates, deux au-delà. Les teammates actifs
// sont éclaircis, les inactifs assombris (couleur du projet).

type TeamMember struct {
	Name      string `json:"name"`
	AgentType string `json:"agentType"`
	PaneID    string `json:"tmuxPaneId"`
	IsActive  bool   `json:"isActive"`
	Backend   string `json:"backendType,omitempty"` // « in-process » : teammate du processus du leader, sans pane tmux
	Model     string `json:"model"`
	Cwd       string `json:"cwd"`
}

type TeamConfig struct {
	Members []TeamMember `json:"members"`
}

// PaneBusyTitle : le titre d'un pane claude (son 1er caractère suffit) indique que claude TRAVAILLE : un spinner braille (U+2800-U+28FF) ; au repos le titre commence par « ✳ ».
// Source d'activité quand la config de team ne porte plus isActive (claude récent). Un titre vide ou inconnu : inactif.
func PaneBusyTitle(title string) bool {
	for _, r := range title {
		return r >= 0x2800 && r <= 0x28FF
	}
	return false
}

// PaneTitles : titre (1er caractère) de chaque pane recensé, par identifiant.
func PaneTitles(ps []ProjPane) map[string]string {
	m := make(map[string]string, len(ps))
	for _, p := range ps {
		m[p.ID] = p.Title
	}
	return m
}

// WithPaneActivity : copie de la team où IsActive vaut « isActive du fichier OU titre du pane qui travaille » (isActive reste prioritaire : claude plus ancien). tc nil : nil.
func WithPaneActivity(tc *TeamConfig, titles map[string]string) *TeamConfig {
	if tc == nil {
		return nil
	}
	out := &TeamConfig{Members: append([]TeamMember(nil), tc.Members...)}
	for i, m := range out.Members {
		if !m.IsActive && m.PaneID != "" && PaneBusyTitle(titles[m.PaneID]) {
			out.Members[i].IsActive = true
		}
	}
	return out
}

func ReadTeam(path string) (TeamConfig, error) {
	var tc TeamConfig
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &tc)
	}
	return tc, err
}

func (tc TeamConfig) LeaderCwd() string {
	for _, m := range tc.Members {
		if m.Name == "team-lead" {
			return m.Cwd
		}
	}
	return ""
}

func NormPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return strings.ToLower(strings.TrimRight(p, "/"))
}

// FindTeamConfig : config.json de la team du projet. Une session coupée laisse
// sa team quand la reprise en crée une autre : la plus récemment modifiée gagne.
func FindTeamConfig(projectDir string) string {
	files, _ := filepath.Glob(filepath.Join(ClaudeDir(), "teams", "*", "config.json"))
	want := NormPath(ClaudePath(projectDir)) // cwd vu par claude (conteneur : chemin des backends)
	best, bestT := "", time.Time{}
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		tc, err := ReadTeam(f)
		if err != nil {
			continue
		}
		if cwd := tc.LeaderCwd(); cwd == "" || NormPath(cwd) != want {
			continue
		}
		if best == "" || st.ModTime().After(bestT) {
			best, bestT = f, st.ModTime()
		}
	}
	return best
}

// BrightenColor / DarkenColor : variante plus claire / plus sombre d'une couleur
// tmux 256 en gardant sa teinte. Éclaircir n'allume pas un canal éteint (saut
// disproportionné) ; assombrir descend jusqu'à 0 (palette déjà proche du noir).
func BrightenColor(c string, step int) string { return ShiftColor(c, step, false) }
func DarkenColor(c string, step int) string   { return ShiftColor(c, -step, true) }

func ShiftColor(c string, step int, toZero bool) string {
	n, err := strconv.Atoi(c)
	if err != nil {
		return c
	}
	clamp := func(v, lo, hi int) int { return min(hi, max(lo, v)) }
	switch {
	case n >= 16 && n <= 231:
		i := n - 16
		rgb := []int{i / 36, i / 6 % 6, i % 6}
		for k, v := range rgb {
			if v > 0 {
				lo := 1
				if toZero {
					lo = 0
				}
				rgb[k] = clamp(v+step, lo, 5)
			}
		}
		return strconv.Itoa(16 + 36*rgb[0] + 6*rgb[1] + rgb[2])
	case n >= 232 && n <= 255:
		return strconv.Itoa(clamp(n+2*step, 232, 255))
	}
	return c
}

// Colour256Hex : « #rrggbb » d'une couleur tmux 256 (« 24 », « colour24 »),
// pour les interfaces hors terminal ; "" si la couleur n'est pas reconnue.
func Colour256Hex(c string) string {
	n, err := strconv.Atoi(strings.TrimPrefix(c, "colour"))
	if err != nil || n < 0 || n > 255 {
		return ""
	}
	var r, g, b int
	switch {
	case n < 16:
		base := [16][3]int{{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
			{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255}}
		r, g, b = base[n][0], base[n][1], base[n][2]
	case n < 232:
		lv := func(v int) int {
			if v == 0 {
				return 0
			}
			return 55 + 40*v
		}
		i := n - 16
		r, g, b = lv(i/36), lv(i/6%6), lv(i%6)
	default:
		v := 8 + 10*(n-232)
		r, g, b = v, v, v
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// Organisations de la fenêtre d'un projet (#153).
const (
	LayoutTop  = "top"  // leader en haut (défaut)
	LayoutLeft = "left" // leader à gauche, teammates à droite
)

// ValidLayout : valeur reconnue de LAYOUT_MODE / PROJECT_LAYOUTS.
func ValidLayout(m string) bool { return m == LayoutTop || m == LayoutLeft }

// NormLayout : la valeur, ou top si elle est inconnue.
func NormLayout(m string) string {
	if ValidLayout(m) {
		return m
	}
	return LayoutTop
}

// ── Géométrie ─────────────────────────────────────────────────────────────

// TeamRow : une ligne de la mise en page : N panes côte à côte, sur Num/Den de
// la hauteur (Den = 0 : le reste de la hauteur, après les autres lignes).
type TeamRow struct {
	N, Num, Den int
}

// TeamRows : lignes de la mise en page d'une team de nTop panes en haut (leader
// et cdp) et nBot teammates : ≤ 5 teammates, le haut sur Layout2RowLeaderPct %
// de la hauteur et les teammates sur une ligne ; au-delà, trois lignes
// (Layout3RowLeaderNum/Den, Layout3RowMidNum/Den, le reste), la ligne du milieu
// recevant ⌈n/2⌉ teammates. C'est la règle de la coque tmux (LayoutString) ;
// l'interface native l'applique aussi.
func TeamRows(cfg Config, nTop, nBot int) []TeamRow {
	switch {
	case nBot == 0:
		return []TeamRow{{N: nTop}}
	case nBot <= 5:
		return []TeamRow{{N: nTop, Num: cfg.Layout2RowLeaderPct, Den: 100}, {N: nBot}}
	}
	nMid := (nBot + 1) / 2
	return []TeamRow{{N: nTop, Num: cfg.Layout3RowLeaderNum, Den: cfg.Layout3RowDen},
		{N: nMid, Num: cfg.Layout3RowMidNum, Den: cfg.Layout3RowDen}, {N: nBot - nMid}}
}

// LayoutChecksum : somme de contrôle des chaînes de layout tmux (layout_checksum).
func LayoutChecksum(s string) string {
	csum := 0
	for i := 0; i < len(s); i++ {
		csum = ((csum >> 1) + ((csum & 1) << 15) + int(s[i])) & 0xFFFF
	}
	return fmt.Sprintf("%04x", csum)
}

// BuildRow : n panes côte à côte (chaque séparateur prend une colonne).
func BuildRow(w, h, x, y int, idxs []int) string {
	if len(idxs) == 1 {
		return fmt.Sprintf("%dx%d,%d,%d,%d", w, h, x, y, idxs[0])
	}
	n := len(idxs)
	colW := (w - n + 1) / n
	rem := w - colW*n - (n - 1)
	cells := make([]string, n)
	cx := x
	for i, idx := range idxs {
		pw := colW
		if i == n-1 {
			pw += rem
		}
		cells[i] = fmt.Sprintf("%dx%d,%d,%d,%d", pw, h, cx, y, idx)
		cx += pw + 1
	}
	return fmt.Sprintf("%dx%d,%d,%d{%s}", w, h, x, y, strings.Join(cells, ","))
}

// LayoutString : chaîne de layout tmux des lignes de TeamRows sur w×h cellules
// (chaque séparateur de lignes prend une ligne, la dernière reçoit le reliquat
// de hauteur) ; top et bot : index tmux des panes du haut et des teammates.
func LayoutString(cfg Config, w, h int, top, bot []int) string {
	if cfg.LayoutMode == LayoutLeft && len(bot) > 0 {
		return layoutLeft(cfg, w, h, top, bot)
	}
	rows := TeamRows(cfg, len(top), len(bot))
	var body string
	if len(rows) == 1 {
		body = BuildRow(w, h, 0, 0, top)
	} else {
		panes := append(append([]int{}, top...), bot...)
		cells := make([]string, len(rows))
		y, used := 0, 0
		for i, r := range rows {
			rh := h - used - (len(rows) - 1) // dernière ligne : le reste
			if r.Den > 0 {
				rh = h * r.Num / r.Den
			}
			cells[i] = BuildRow(w, rh, 0, y, panes[:r.N])
			panes = panes[r.N:]
			y += rh + 1
			used += rh
		}
		body = fmt.Sprintf("%dx%d,0,0[%s]", w, h, strings.Join(cells, ","))
	}
	return LayoutChecksum(body) + "," + body
}

// LeftColumns : nombre de colonnes de teammates de « leader à gauche » : une jusqu'à 4, deux à partir de 5.
func LeftColumns(nBot int) int {
	if nBot > 4 {
		return 2
	}
	return 1
}

// BuildCol : n panes empilés (chaque séparateur prend une ligne ; le dernier reçoit le reliquat).
func BuildCol(w, h, x, y int, idxs []int) string {
	if len(idxs) == 1 {
		return fmt.Sprintf("%dx%d,%d,%d,%d", w, h, x, y, idxs[0])
	}
	n := len(idxs)
	rowH := (h - n + 1) / n
	rem := h - rowH*n - (n - 1)
	cells := make([]string, n)
	cy := y
	for i, idx := range idxs {
		ph := rowH
		if i == n-1 {
			ph += rem
		}
		cells[i] = fmt.Sprintf("%dx%d,%d,%d,%d", w, ph, x, cy, idx)
		cy += ph + 1
	}
	return fmt.Sprintf("%dx%d,%d,%d[%s]", w, h, x, y, strings.Join(cells, ","))
}

// layoutLeft : leader (et cdp, empilés) à gauche sur toute la hauteur, largeur LayoutLeftLeaderPct %,
// puis une colonne de teammates (jusqu'à 4) ou deux colonnes égales (à partir de 5 : la première en reçoit ⌈n/2⌉).
func layoutLeft(cfg Config, w, h int, top, bot []int) string {
	pct := cfg.LayoutLeftLeaderPct
	if pct < 20 || pct > 80 {
		pct = 46
	}
	lw := w * pct / 100
	rw := w - lw - 1 // séparateur entre le leader et les teammates
	cells := []string{BuildCol(lw, h, 0, 0, top)}
	if LeftColumns(len(bot)) == 1 {
		cells = append(cells, BuildCol(rw, h, lw+1, 0, bot))
	} else {
		n1 := (len(bot) + 1) / 2
		w1 := (rw - 1) / 2
		w2 := rw - 1 - w1
		cells = append(cells, BuildCol(w1, h, lw+1, 0, bot[:n1]), BuildCol(w2, h, lw+1+w1+1, 0, bot[n1:]))
	}
	body := fmt.Sprintf("%dx%d,0,0{%s}", w, h, strings.Join(cells, ","))
	return LayoutChecksum(body) + "," + body
}

// ── Classement ────────────────────────────────────────────────────────────

// Classify : panes du haut (leader puis cdp) et du bas (teammates actifs en
// ordre MRU — un agent qui devient actif passe en tête —, inactifs par nom, puis
// panes sans agent). panes : identifiants des panes de la fenêtre, par index
// croissant. L'ordre MRU est conservé entre deux appels dans orderFile.
func Classify(panes []string, leader string, tc *TeamConfig, orderFile string) (top, bot []string) {
	has := map[string]bool{}
	for _, p := range panes {
		has[p] = true
	}
	top = []string{leader}
	seen := map[string]bool{leader: true}
	if tc != nil {
		var prev []string
		if b, err := os.ReadFile(orderFile); err == nil {
			prev = strings.Fields(string(b))
		}
		nameOf, activeOf := map[string]string{}, map[string]bool{}
		var bots []string
		for _, m := range tc.Members {
			if m.PaneID == "" || m.PaneID == leader || !has[m.PaneID] || seen[m.PaneID] {
				continue
			}
			seen[m.PaneID] = true
			if m.AgentType == "cdp" {
				top = append(top, m.PaneID)
				continue
			}
			bots = append(bots, m.PaneID)
			nameOf[m.PaneID], activeOf[m.PaneID] = m.Name, m.IsActive
		}
		byName := func(ids []string) {
			sort.SliceStable(ids, func(i, j int) bool {
				a, b := nameOf[ids[i]]+"|"+ids[i], nameOf[ids[j]]+"|"+ids[j]
				return a < b
			})
		}
		wasActive := map[string]bool{}
		var kept []string
		for _, p := range prev {
			wasActive[p] = true
			if activeOf[p] {
				kept = append(kept, p)
			}
		}
		var fresh, idle []string
		for _, p := range bots {
			switch {
			case !activeOf[p]:
				idle = append(idle, p)
			case !wasActive[p]:
				fresh = append(fresh, p)
			}
		}
		byName(fresh)
		byName(idle)
		active := append(fresh, kept...)
		_ = os.WriteFile(orderFile, []byte(strings.Join(active, "\n")), 0o644)
		bot = append(active, idle...)
		for _, p := range bot {
			seen[p] = true
		}
	}
	for _, p := range panes {
		if !seen[p] {
			bot = append(bot, p) // panes ouverts à la main
		}
	}
	return top, bot
}

// ActiveSignature : panes des agents qui travaillent (vide : aucun ; l'onglet
// du projet est allumé tant qu'elle n'est pas vide).
func ActiveSignature(tc TeamConfig) string {
	var ids []string
	for _, m := range tc.Members {
		if m.PaneID != "" && m.IsActive {
			ids = append(ids, m.PaneID)
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// PaneShade : couleur tmux 256 d'un pane de la team : couleur du projet pour le
// leader (et les panes sans agent), éclaircie pour un teammate actif, assombrie
// pour un inactif.
func PaneShade(cfg Config, color string, m *TeamMember, leader bool) string {
	switch {
	case leader || m == nil:
		return color
	case m.IsActive:
		return BrightenColor(color, cfg.BrightenStep)
	}
	return DarkenColor(color, cfg.DarkenStep)
}

// ── Application à un tmux ─────────────────────────────────────────────────

// WinPane : un pane d'une fenêtre de projet (identifiant, index tmux, option
// window-style), par index croissant.
type WinPane struct {
	ID    string
	Index int
	Style string
}

// SetPaneColor : ne réécrit que si l'état tmux réel diffère. set-option -p (et
// non select-pane -P) : colore le pane sans lui donner le focus.
func SetPaneColor(t Target, panes []WinPane, pane, color string) {
	want := "bg=colour" + color
	style := ""
	for _, p := range panes {
		if p.ID == pane {
			style = p.Style
		}
	}
	if style != want {
		_ = t.Run("set-option", "-p", "-t", pane, "window-style", want)
	}
}

// ArrangeTeamChecked : ArrangeTeam ; rend vrai si tmux a refusé la chaîne de « leader à gauche » et que la
// mise en page « leader en haut » a été appliquée à la place (#153).
func ArrangeTeamChecked(cfg Config, t Target, win string, panes []WinPane, w, h int, top, bot []string, color string) (fellBack bool) {
	return PlanArrange(cfg, win, panes, w, h, top, bot, color).Exec(t)
}

// Batcher : cible qui envoie plusieurs commandes indépendantes d'un coup et en attend les réponses
// ensemble (un seul aller-retour) ; errs[i] est l'erreur de cmds[i].
type Batcher interface {
	Batch(cmds [][]string) ([][]byte, []error)
}

// ArrangePlan : les commandes tmux d'une mise en page, calculées sans rien envoyer — échanges de panes,
// géométrie, couleur de base. LayoutAt : position de select-layout dans Cmds ; Fallback : la même mise
// en page en « leader en haut », pour le cas où tmux refuse la chaîne « leader à gauche ».
type ArrangePlan struct {
	Cmds     [][]string
	LayoutAt int
	Fallback [][]string // select-layout « top » ; nil hors « left »
}

// PlanArrange : plan de ArrangeTeam (mêmes échanges, même géométrie, mêmes couleurs).
func PlanArrange(cfg Config, win string, panes []WinPane, w, h int, top, bot []string, color string) ArrangePlan {
	// échanges : la position i de l'ordre voulu reçoit l'index physique i
	at := make([]string, len(panes)) // position -> pane
	pos := map[string]int{}
	idxs := make([]int, len(panes))
	for i, p := range panes {
		at[i], pos[p.ID], idxs[i] = p.ID, i, p.Index
	}
	// classement borné aux panes QUI EXISTENT : un pane classé a pu disparaître pendant le tour (teammate fermé), et le
	// classement peut en citer plus que la fenêtre n'en a ; sans ce filtre, idxs[len(top):len(want)] sortait des bornes
	// (panic) et un id inconnu était échangé avec la position 0 (pos[p] absent = 0).
	seen := map[string]bool{}
	keep := func(ids []string) []string {
		var out []string
		for _, id := range ids {
			if _, ok := pos[id]; ok && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out
	}
	top, bot = keep(top), keep(bot)
	if len(top) == 0 { // plus de ligne du haut (leader et cdp absents du tour) : tout passe en haut, jamais une ligne vide
		top, bot = bot, nil
	}
	want := append(append([]string{}, top...), bot...)
	if len(want) == 0 { // plus aucun pane classé : rien à ordonner (LayoutString diviserait par zéro sur une ligne vide)
		return ArrangePlan{}
	}
	var plan ArrangePlan
	for i, p := range want {
		if i >= len(at) || at[i] == p {
			continue
		}
		cur, j := at[i], pos[p]
		// -d : ne jamais déplacer le focus (seul le teamleader le garde)
		plan.Cmds = append(plan.Cmds, []string{"swap-pane", "-d", "-s", p, "-t", cur})
		at[i], at[j], pos[p], pos[cur] = p, cur, i, j
	}
	topIdx, botIdx := idxs[:len(top)], idxs[len(top):len(want)]
	plan.LayoutAt = len(plan.Cmds)
	plan.Cmds = append(plan.Cmds, []string{"select-layout", "-t", win, LayoutString(cfg, w, h, topIdx, botIdx)})
	if cfg.LayoutMode == LayoutLeft {
		tcfg := cfg
		tcfg.LayoutMode = LayoutTop // repli : la mise en page d'avant
		plan.Fallback = [][]string{{"select-layout", "-t", win, LayoutString(tcfg, w, h, topIdx, botIdx)}}
	}
	for _, p := range want {
		if c := paneColorCmd(panes, p, color); c != nil {
			plan.Cmds = append(plan.Cmds, c)
		}
	}
	return plan
}

// paneColorCmd : set-option de la couleur de base du pane, nil si elle est déjà posée.
func paneColorCmd(panes []WinPane, pane, color string) []string {
	want := "bg=colour" + color
	for _, p := range panes {
		if p.ID == pane && p.Style == want {
			return nil
		}
	}
	return []string{"set-option", "-p", "-t", pane, "window-style", want}
}

// Exec : envoie le plan (en un aller-retour si la cible le permet, sinon commande par commande) ; vrai si
// tmux a refusé la chaîne « leader à gauche » et que « leader en haut » a été appliqué à la place.
func (p ArrangePlan) Exec(t Target) (fellBack bool) {
	fellBack, _ = p.ExecChecked(t)
	return fellBack
}

// ExecChecked : Exec ; transport vrai si une commande a échoué par le transport (canal fermé, délai) et non
// par un refus de tmux : la mise en page n'est pas faite, à retenter (jamais de repli sur « top »).
func (p ArrangePlan) ExecChecked(t Target) (fellBack, transport bool) {
	if len(p.Cmds) == 0 { // plan vide (aucun pane classé) : rien à envoyer
		return false, false
	}
	errs := RunBatch(t, p.Cmds)
	for _, e := range errs {
		if IsTransportErr(e) {
			return false, true
		}
	}
	if p.Fallback != nil && p.LayoutAt < len(errs) && errs[p.LayoutAt] != nil {
		RunBatch(t, p.Fallback)
		return true, false
	}
	return false, false
}

// IsTransportErr : l'erreur vient du transport (canal fermé, délai, wsl.exe / kubectl exec) et non d'un refus de
// tmux : ce n'est pas la preuve que la chaîne de mise en page est invalide.
func IsTransportErr(err error) bool {
	var t interface{ Transport() bool }
	return errors.As(err, &t) && t.Transport()
}

// RunBatch : cmds envoyées d'un coup si t est un Batcher, sinon l'une après l'autre ; erreurs par commande.
func RunBatch(t Target, cmds [][]string) []error {
	if b, ok := t.(Batcher); ok {
		_, errs := b.Batch(cmds)
		return errs
	}
	errs := make([]error, len(cmds))
	for i, c := range cmds {
		errs[i] = t.Run(c...)
	}
	return errs
}
