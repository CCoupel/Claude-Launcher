package core

import (
	"regexp"
	"sort"
	"strings"
)

// Arbre de la carte Milestone (#446 ; contracts/desktop-dispatch.md « Carte Milestone ») : milestone → lot (LOT-N) → sous-lot → état → issues, selon les règles du
// panneau (skills/milestone-panel/hooks/lib.ts : buildView, buildLotTree, lotStatus, finishedCount).

// MsIssueOut : une issue de l'arbre.
type MsIssueOut struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Blocked bool   `json:"blocked"`
	Closed  bool   `json:"closed"`
}

// MsGroup : les issues d'un même état (phase).
type MsGroup struct {
	State  string       `json:"state"`
	N      int          `json:"n"`
	Issues []MsIssueOut `json:"issues"`
}

// MsBarSeg : part d'un état dans la barre d'un lot.
type MsBarSeg struct {
	State string `json:"state"`
	N     int    `json:"n"`
}

// MsLot : un lot (ou sous-lot, ou « SANS LOT »).
type MsLot struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Status  string     `json:"status"` // livré, à valider, en cours, à venir
	Done    int        `json:"done"`
	Total   int        `json:"total"`
	Current bool       `json:"current,omitempty"` // unité de livraison en cours (currentUnit du panneau) : dépliée d'office
	Human   bool       `json:"human"`
	Agent   bool       `json:"agent"`
	Bar     []MsBarSeg `json:"bar"`
	Subs    []MsLot    `json:"subs,omitempty"`
	Groups  []MsGroup  `json:"groups"`
}

// MsListRow : un milestone de la liste.
type MsListRow struct {
	Title     string    `json:"title"`
	Current   bool      `json:"current"`
	Releasing bool      `json:"releasing"`
	Open      int       `json:"open"`
	Closed    int       `json:"closed"`
	Blocked   bool      `json:"blocked"`
	Lots      []MsLot   `json:"lots"`
	Groups    []MsGroup `json:"groups"`
}

const (
	msClosedPhase = "FERMÉE"
	msMaxListRows = 100 // comme le panneau : tous les milestones ouverts (E5)
)

var msLotRE = regexp.MustCompile(`(?i)^LOT-\d+(\.\d+)?$`)
var msLotGenericRE = regexp.MustCompile(`(?i)^lot( [\d.]+)? du milestone$`)

type listIssue struct {
	RawMsIssue
	phase, lotLabel               string
	blocked, human, agent, closed bool
}

func hasLabel(ls []string, n string) bool {
	for _, l := range ls {
		if l == n {
			return true
		}
	}
	return false
}

func toListIssue(i RawMsIssue, closed bool) listIssue {
	li := listIssue{RawMsIssue: i, closed: closed, phase: msNoPhase}
	if closed {
		li.phase = msClosedPhase
	}
	for _, l := range i.Labels {
		if li.lotLabel == "" && msLotRE.MatchString(l) {
			li.lotLabel = strings.ToUpper(l)
		}
		if !closed && li.phase == msNoPhase {
			for _, p := range msPhases {
				if l == p {
					li.phase = p
				}
			}
		}
	}
	li.blocked = !closed && hasLabel(i.Labels, "BLOQUE")
	li.human = hasLabel(i.Labels, "VALID-HUMAINE")
	li.agent = hasLabel(i.Labels, "QA-AGENT") || hasLabel(i.Labels, "QA-CHROME")
	return li
}

func msFinished(i listIssue) bool {
	if i.closed {
		return true
	}
	switch i.phase {
	case "LOT A VALIDER", "VALIDE", "A PUBLIER", "DONE":
		return true
	}
	return false
}

func lotStatusOf(is []listIssue) string {
	if len(is) > 0 {
		all := true
		for _, i := range is {
			all = all && i.closed
		}
		if all {
			return "livré"
		}
	}
	for _, i := range is {
		if i.phase == "LOT A VALIDER" || i.phase == "A PUBLIER" {
			return "à valider"
		}
	}
	for _, i := range is {
		if !i.closed && i.phase != msNoPhase && i.phase != "PLANNING" && i.phase != "PLAN A VALIDER" && i.phase != "PRET" {
			return "en cours"
		}
	}
	return "à venir"
}

func groupsOf(is []listIssue) []MsGroup {
	out := []MsGroup{}
	for _, ph := range append(append([]string{msNoPhase}, msPhases...), msClosedPhase) {
		var g MsGroup
		for _, i := range is {
			if i.phase == ph {
				g.Issues = append(g.Issues, MsIssueOut{Number: i.Number, Title: clipTitle(i.Title), Blocked: i.blocked, Closed: i.closed})
			}
		}
		if len(g.Issues) > 0 {
			g.State, g.N = ph, len(g.Issues)
			out = append(out, g)
		}
	}
	return out
}

func lotOf(id string, title string, is []listIssue) MsLot {
	l := MsLot{ID: id, Title: title, Status: lotStatusOf(is), Total: len(is), Bar: []MsBarSeg{}, Groups: groupsOf(is)}
	for _, i := range is {
		if msFinished(i) {
			l.Done++
		}
		l.Human = l.Human || i.human
		l.Agent = l.Agent || i.agent
	}
	for _, g := range l.Groups {
		l.Bar = append(l.Bar, MsBarSeg{State: g.State, N: g.N})
	}
	return l
}

func lotKeyOf(id string) (int, int) {
	var a, b int
	parts := strings.Split(strings.TrimPrefix(strings.ToUpper(id), "LOT-"), ".")
	a = atoiSafe(parts[0])
	if len(parts) > 1 {
		b = atoiSafe(parts[1])
	}
	return a, b
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// buildLots : l'arbre des lots d'un milestone (buildLotTree du panneau) ; vide si aucune issue ne porte de label de lot.
func buildLots(is []listIssue, titles map[string]string) []MsLot {
	idset := map[string]bool{}
	for _, i := range is {
		if i.lotLabel != "" {
			idset[i.lotLabel] = true
		}
	}
	if len(idset) == 0 {
		return []MsLot{}
	}
	ids := make([]string, 0, len(idset))
	for id := range idset {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool {
		x1, x2 := lotKeyOf(ids[a])
		y1, y2 := lotKeyOf(ids[b])
		if x1 != y1 {
			return x1 < y1
		}
		return x2 < y2
	})
	var order []string
	parents := map[string][]string{}
	for _, id := range ids {
		par := id
		if k := strings.Index(id, "."); k > 0 {
			par = id[:k]
		}
		if _, ok := parents[par]; !ok {
			order = append(order, par)
		}
		parents[par] = append(parents[par], id)
	}
	var out []MsLot
	for _, par := range order {
		var all []listIssue
		var subs []MsLot
		for _, id := range parents[par] {
			var own []listIssue
			for _, i := range is {
				if i.lotLabel == id {
					own = append(own, i)
				}
			}
			all = append(all, own...)
			if id != par {
				subs = append(subs, lotOf(id, titles[id], own))
			}
		}
		n := lotOf(par, titles[par], all)
		n.Subs = subs
		out = append(out, n)
	}
	var rest []listIssue
	for _, i := range is {
		if i.lotLabel == "" {
			rest = append(rest, i)
		}
	}
	if len(rest) > 0 {
		out = append(out, lotOf("SANS LOT", "", rest))
	}
	return out
}

// BuildMsList : la liste de la carte — milestone en cours d'abord, puis les autres dans l'ordre du panneau. Le milestone en cours porte issues ouvertes ET fermées ; les autres, ouvertes.
func BuildMsList(d RawMsData) []MsListRow {
	if len(d.Milestones) == 0 {
		return nil
	}
	titles := map[string]string{}
	for n, desc := range d.Labels {
		if msLotRE.MatchString(n) {
			if t := strings.TrimSpace(desc); t != "" && !msLotGenericRE.MatchString(t) {
				titles[strings.ToUpper(n)] = clipTitle(t)
			}
		}
	}
	// milestone en cours : celui que dit le fichier, sinon la règle du panneau (ouvert, avec due date, le plus ancien)
	st := MsStateFromRawNoList(d)
	current, releasing := "", false
	if d.Current != nil && *d.Current != "" {
		current = *d.Current
		releasing = st.Kind == MsReleasing
	} else if st.Kind == MsWorking || st.Kind == MsReleasing {
		current, releasing = st.Title, st.Kind == MsReleasing
	}
	byMs := map[string][]listIssue{}
	for _, i := range d.IssuesOpen {
		if i.Milestone != nil {
			byMs[*i.Milestone] = append(byMs[*i.Milestone], toListIssue(i, false))
		}
	}
	if current != "" {
		for _, i := range d.IssuesClosedCurrent {
			byMs[current] = append(byMs[current], toListIssue(i, true))
		}
	}
	sorted := append([]RawMsMilestone(nil), d.Milestones...)
	sort.SliceStable(sorted, func(a, b int) bool {
		x, y := sorted[a], sorted[b]
		if ux, uy := unversioned(x.Title), unversioned(y.Title); ux != uy {
			return uy
		}
		rx, ry := Ratio(MsRow{Open: x.OpenIssues, Closed: x.ClosedIssues}), Ratio(MsRow{Open: y.OpenIssues, Closed: y.ClosedIssues})
		if rx != ry {
			return rx > ry
		}
		if c := compareTitles(x.Title, y.Title); c != 0 {
			return c < 0
		}
		return x.Title < y.Title
	})
	if current != "" { // le milestone en cours d'abord
		for i, m := range sorted {
			if m.Title == current {
				sorted = append([]RawMsMilestone{m}, append(sorted[:i:i], sorted[i+1:]...)...)
				break
			}
		}
	}
	var out []MsListRow
	for _, m := range sorted {
		if m.State != "open" {
			continue // comme le panneau : milestones ouverts seulement (E2)
		}
		if len(out) >= msMaxListRows {
			break
		}
		is := byMs[m.Title]
		if len(is) > msRawMaxIssues {
			is = is[:msRawMaxIssues]
		}
		row := MsListRow{Title: m.Title, Current: m.Title == current, Releasing: m.Title == current && releasing, Open: m.OpenIssues, Closed: m.ClosedIssues,
			Lots: buildLots(is, titles), Groups: []MsGroup{}}
		for _, i := range is {
			row.Blocked = row.Blocked || i.blocked
		}
		if row.Current {
			markCurrentUnit(row.Lots)
		}
		if len(row.Lots) == 0 {
			row.Groups = groupsOf(is)
		}
		out = append(out, row)
	}
	return out
}

// msColorLabel : un label dont la couleur sert à l'interface — phase, FERMÉE ou LOT-N[.M].
func msColorLabel(n string) bool {
	if msLotRE.MatchString(n) || n == "BLOQUE" {
		return true
	}
	for _, p := range msPhases {
		if n == p {
			return true
		}
	}
	return false
}

// markCurrentUnit : currentUnit du panneau — la première unité (sous-lot, sinon lot ; hors SANS LOT) non livrée.
func markCurrentUnit(lots []MsLot) {
	for i := range lots {
		if lots[i].ID == "SANS LOT" {
			continue
		}
		if len(lots[i].Subs) > 0 {
			for j := range lots[i].Subs {
				if lots[i].Subs[j].Status != "livré" {
					lots[i].Subs[j].Current = true
					return
				}
			}
			continue
		}
		if lots[i].Status != "livré" {
			lots[i].Current = true
			return
		}
	}
}
