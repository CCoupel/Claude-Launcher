package desktop

import (
	"claude-launcher-ng2/core"
)

// LOT-1.4b (E2) — état d'interface de la fenêtre native : UNE seule construction, celle de l'instance de l'identité du poste (rows, onglets, création, consommation, alertes des
// backends), complétée par ce qui n'appartient qu'à la coque (versions et mises à jour du launcher et du template, racines, interface web, relance, notifications d'attente).

// uiState : l'état envoyé à la fenêtre (évènement « state », init) ; même forme que celle d'un navigateur sur l'instance de la même identité.
func (a *App) uiState() userSnapshot {
	u := a.local.get(core.StationIdentity(), "")
	s := u.snapshotBounded(emitRowsWait) // d'abord : la lecture des projets peut être lente ; la coque est lue ensuite, sous son verrou
	a.mu.Lock()
	defer a.mu.Unlock()
	s.Selected = a.sel
	a.shellFieldsLocked(&s)
	if s.Msg == "" {
		s.Msg = a.msg
	}
	return s
}

// shellFieldsLocked : les champs qui n'appartiennent qu'à la coque (versions, racines, interface web, launcher, notifications d'attente, alertes de mise à jour) ; a.mu tenu.
func (a *App) shellFieldsLocked(s *userSnapshot) {
	s.Tpl = core.OrQ(a.tplVer)
	s.Roots, s.WebUI, s.Launcher, s.AttentionNotify = a.conf().Roots, a.WebUI(), a.launcherSnap(), a.conf().AttentionNotify
	s.Alerts = append(a.alerts(), s.Alerts...) // mises à jour de la coque d'abord, puis les alertes de l'identité (jeton GitHub, backends)
}

// shellOverlay : complète le snapshot de l'espace d'UNE AUTRE identité que celle du poste avec les champs de la coque (#392) ; ni sélection, ni message du poste.
func (a *App) shellOverlay(s *userSnapshot) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.shellFieldsLocked(s)
}

// bridgeInstanceEvents : les évènements de l'instance du poste (état, onglets, création…) vont à la fenêtre et aux navigateurs de la coque — comme ceux d'une identité sur un
// serveur, sans second chemin d'émission.
func (a *App) bridgeInstanceEvents() {
	a.local.webUI, a.local.onSelect = a.WebUI, a.noteSelect
	notify := func(name string, data any) { // notifications système de la fenêtre : l'attente vient de l'instance
		if d, ok := data.(map[string]any); ok {
			switch name {
			case "attention":
				a.notifyAttention(d)
			case "attentionEnd":
				a.notifyEnd(d)
			}
		}
	}
	a.local.emitTo = func(uid, name string, data any) {
		if uid != core.StationIdentity().ID || a.emit == nil {
			return
		}
		if name == "state" { // l'état est UN : celui de la coque (uiState = instance + champs de la coque), émis par son émetteur
			a.changed()
			return
		}
		a.emit(name, data)
		notify(name, data)
	}
	a.local.emitToClient = func(uid, client, name string, data any) { // cards / team d'UN client : la fenêtre (native) ou un navigateur de l'identité du poste (#260)
		if uid != core.StationIdentity().ID {
			return
		}
		if client == nativeClient {
			a.emit(name, data) // le miroir web ignore cards (webui.go) : la fenêtre seule les reçoit
			return
		}
		if m := a.mirrorClient.Load(); m != nil {
			(*m)(uid, client, name, data)
		}
	}
	// la fenêtre native est un client permanent de l'instance du poste : sa carte sélectionnée est relue et poussée (comme pour un flux ouvert) et l'instance n'est jamais libérée par inactivité
	nu := a.local.get(core.StationIdentity(), "")
	nu.clients.Add(1)
	nu.clientOpen(nativeClient)
}
