package desktop

import (
	"errors"
	"sort"

	"claude-launcher-ng2/core"
)

// Façade MINCE du hub tmux sur l'instance de l'identité du poste (E5b) : le hub ne recode aucune règle (R1, sceau d'approbation, journal, backend
// inaccessible, reprise des anciens conteneurs) — il appelle les mêmes fonctions que la fenêtre et le web. Le hub est un PROCESSUS à part : il a sa
// propre instance (même identité, mêmes moteurs, même état dans les conteneurs), pas celle de la fenêtre.

// HubUser : l'instance du hub.
type HubUser struct{ u *userSpace }

// HubProject : un projet conteneur de l'identité (le backend `host` reste géré par le hub en tmux local).
type HubProject struct {
	ID       string // <backend>/<cat>/<proj>
	Backend  string
	Category string
	Name     string
	Running  bool
}

var hubSpaces spaceHub

// NewHubUser : l'instance de l'identité du poste. Refus nommé quand elle n'est pas résolue (jamais de repli path-based).
func NewHubUser() (*HubUser, error) {
	st, err := core.ResolveStation()
	if err != nil {
		return nil, errors.New("identité du poste non résolue : " + err.Error())
	}
	return &HubUser{u: hubSpaces.get(st.Identity, "")}, nil
}

// Projects : projets des backends conteneur de l'identité (découverte en cache), triés.
func (h *HubUser) Projects() []HubProject {
	disc, _ := h.u.discover(false)
	var out []HubProject
	for bn, d := range disc {
		if bn == core.HostBackendName || d == nil || d.err != nil {
			continue
		}
		for _, p := range d.projects {
			out = append(out, HubProject{ID: core.UserProjectID(bn, p.Category, p.Project), Backend: bn, Category: p.Category, Name: p.Project, Running: p.Running})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Open : ouvre (crée / démarre / amorce / attache) le projet d'identité id dans son conteneur — mêmes contrôles que la fenêtre (backend utilisable, projet
// existant, ancien conteneur v7, approbation scellée). io porte la sortie, l'entrée, la taille, le choix du propriétaire et l'annulation.
func (h *HubUser) Open(id string, io core.CtrOpenIO) (core.CtrOpen, error) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return core.CtrOpen{}, err
	}
	u := h.u
	es, _, _ := u.engines()
	e, ok := es[bn]
	if !ok {
		return core.CtrOpen{}, errors.New("backend inconnu dans vos réglages")
	}
	if g := u.secretGate(bn); g != nil {
		return core.CtrOpen{}, errors.New(refusalMsg(g))
	}
	if _, _, found := u.owned(id); !found {
		return core.CtrOpen{}, errors.New("projet introuvable")
	}
	if msg := u.legacyContainer(e, cat, name); msg != "" {
		return core.CtrOpen{}, errors.New(msg)
	}
	key, err := u.sp.ApprovalKey()
	if err != nil {
		return core.CtrOpen{}, errors.New("clé d'approbation indisponible")
	}
	rel, gerr := u.gateOf().AcquireExec(u.sp.ID)
	if gerr != nil {
		return core.CtrOpen{}, gerr
	}
	defer rel()
	oio, notes := u.userOpenIO(cat, name, io)
	for _, n := range notes {
		if io.Out != nil {
			_, _ = io.Out.Write([]byte("\033[33m⚠ " + n + "\033[0m\r\n"))
		}
	}
	op, err := e.OpenUserProject(key, cat, name, oio)
	oio.GithubToken, oio.ClaudeToken = "", ""
	return op, err
}

// refusalMsg : le message d'un refus {ok:false, msg}.
func refusalMsg(m map[string]any) string {
	if s, _ := m["msg"].(string); s != "" {
		return s
	}
	return "refusé"
}

// Live : le projet d'identité tourne avec une session claude de CE launcher (rattachement au démarrage du hub, jamais une session pilotée ailleurs).
func (h *HubUser) Live(id string) bool {
	e, p, ok := h.u.owned(id)
	return ok && p.Running && e.HasSession(p.Object) && e.OwnerOf(p.Object) == nil
}

// AskClose : « Fermer » — la question (claude + teammates · conteneur arrêté) ou, sans question, un message (rien à fermer / conteneur vide arrêté / refus).
func (h *HubUser) AskClose(id string) (question, msg string) {
	r, _ := h.u.askCloseUser(id)
	m, _ := r.(map[string]any)
	q, _ := m["question"].(string)
	if q != "" {
		return q, ""
	}
	if s, _ := m["msg"].(string); s != "" {
		return "", s
	}
	return "", refusalMsg(m)
}

// ConfirmClose : « o » — arrêt gracieux de la session puis du conteneur ; step reçoit les étapes. Retour : après la fin.
func (h *HubUser) ConfirmClose(id string, step func(string)) error {
	u := h.u
	u.tabs.mu.Lock()
	pl, ok := u.tabs.plans[id]
	delete(u.tabs.plans, id)
	u.tabs.mu.Unlock()
	if !ok {
		return errors.New("aucune fermeture en attente pour " + id)
	}
	err := u.runCloseUser(pl, step)
	if err == nil {
		stopped := false
		u.invalidateSoft(id, &stopped)
	} else {
		u.invalidateSoft(id, nil)
	}
	return err
}
