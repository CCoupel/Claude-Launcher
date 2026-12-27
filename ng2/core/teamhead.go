package core

import "cmp"

// ── En-tête de la carte TEAM (#151) ───────────────────────────────────────
// Calcul unique pour la coque Linux et l'interface native (contrat :
// contracts/desktop-dispatch.md, cards.teamHead et team[].odd).

// TeamHead : ce que montre le titre de la carte TEAM.
type TeamHead struct {
	Tpl string `json:"tpl"` // version du template du projet (#199) ; "" si inconnue
	// TplNewer : dernière version publiée connue, si strictement plus récente que Tpl ; "" sinon (⚠ après « tpl vX »)
	TplNewer string `json:"tplNewer"`
	Claude   string `json:"claude"` // version de claude du leader ; "" si le projet est fermé
	Odd      int    `json:"odd"`    // nombre de teammates non conformes
	// HideIdle : état du masquage des teammates inactifs (#188) : commutateur effectif et délai conservé ; renseigné par
	// l'appelant (la configuration n'est pas connue d'ApplyTeamHead)
	HideIdle HideIdleInfo `json:"hideIdle"`
	// ModelEfforts : table modèle → efforts acceptés (#250, P2), pour filtrer le menu sans aller-retour
	ModelEfforts map[string][]string `json:"modelEfforts"`
	// Launch : modèle et effort effectifs du lancement de claude (#451, M2 A) avec leur source ; nil : non calculé (coque tmux, projet inconnu)
	Launch *Launch `json:"launch,omitempty"`
}

// Odd* : sur quoi une ligne s'écarte de l'en-tête.
const (
	OddTpl    = "tpl"    // tag du teammate ≠ version cible du template
	OddClaude = "claude" // version de claude démarrée ≠ celle du leader
)

// ApplyTeamHead : en-tête de la carte et écarts de chaque ligne (TeamLine.Odd).
// tplTarget : version cible du template (TplInfo.Target) ; à défaut, celle qu'une
// ligne porte déjà (TplTarget). Une version inconnue d'un côté ne crée aucun écart.
func ApplyTeamHead(lines []TeamLine, tplTarget string) ([]TeamLine, TeamHead) {
	h := TeamHead{Tpl: tplTarget, ModelEfforts: ModelEffortsTable()}
	for _, l := range lines {
		h.Tpl = cmp.Or(h.Tpl, l.TplTarget)
		if l.Name == "leader" && l.Started && h.Claude == "" {
			h.Claude = l.Claude
		}
	}
	if latest := LatestTemplateKnown(); h.Tpl != "" && latest != "" && VersionNewer(h.Tpl, latest) {
		h.TplNewer = latest
	}
	for i := range lines {
		l := &lines[i]
		l.Odd = nil
		if h.Tpl != "" && l.Tag != "" && l.Tag != h.Tpl {
			l.Odd = append(l.Odd, OddTpl)
		}
		if h.Claude != "" && l.Started && l.Claude != "" && l.Claude != h.Claude {
			l.Odd = append(l.Odd, OddClaude)
		}
		if len(l.Odd) > 0 {
			h.Odd++
		}
	}
	return lines, h
}
