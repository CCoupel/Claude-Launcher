package core

type PaneInfo struct {
	ID, PID, Cmd string
	Title        string
} // Title : 1er caractère du titre du pane (indicateur d'activité de claude, PaneBusyTitle) ; "" si non relevé

func OrNone(s string) string {
	if s == "" {
		return Dim.Render("aucune")
	}
	return s
}
