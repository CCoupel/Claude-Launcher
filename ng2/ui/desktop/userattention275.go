package desktop

import (
	"path/filepath"
	"sync/atomic"
	"time"

	"claude-launcher-ng2/core"
)

// Teamleader en attente de réponse (#223) côté utilisateur : même évènements (« attention » / « attentionEnd »), mêmes champs Row.attention / TabInfo.attention
// que l'admin. La lecture est un exec borné dans le conteneur (core.ReadUserAttention), sous le plafond d'exec de l'utilisateur ; elle ne touche que les
// projets OUVERTS (chaque tour) et, plus rarement, ceux EN MARCHE (au plus userAttnRunMax).

var (
	userAttnEvery  atomic.Int64 // période du relevé des onglets ouverts (ns) : 3 s
	userAttnRunNth atomic.Int32 // les projets en marche non ouverts : un tour sur 5
)

func init() { userAttnEvery.Store(int64(3 * time.Second)); userAttnRunNth.Store(5) }

const userAttnRunMax = 8

func (u *userSpace) attnOf(id string) (core.Attention, bool) {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	a, ok := u.attn[id]
	return a, ok
}

func (u *userSpace) attentionLoop() {
	tk := time.NewTicker(time.Duration(userAttnEvery.Load()))
	defer tk.Stop()
	for n := 1; ; n++ {
		select {
		case <-u.done:
			return
		case <-tk.C:
			u.attentionTick(n%int(userAttnRunNth.Load()) == 0)
		}
	}
}

// attentionTick : un relevé ; émet « attention » (nouvelle attente, id nouveau) et « attentionEnd » (disparue).
func (u *userSpace) attentionTick(withRunning bool) {
	type target struct {
		id     string
		e      core.Engine
		cat    string
		name   string
		leader string
	}
	es, _, err := u.engines()
	if err != nil {
		return
	}
	type localTarget struct{ id, dir, leader string }
	var local []localTarget
	var targets []target
	seen := map[string]bool{}
	u.tabs.mu.Lock()
	ids := append([]string(nil), u.tabs.order...)
	u.tabs.mu.Unlock()
	for _, id := range ids {
		t := u.term(id)
		bn, cat, nm, perr := core.ParseUserProjectID(id)
		if t != nil && perr == nil && bn == core.HostBackendName && t.info().State == "ready" { // projet du poste : fichiers d'attention lus en local (pas de moteur)
			if dir, ok := u.hostProjectDir(bn, cat, nm); ok {
				seen[id] = true
				local = append(local, localTarget{id, dir, t.leaderPane()})
			}
			continue
		}
		if t == nil || perr != nil || t.info().State != "ready" || es[bn].B.Name == "" {
			continue
		}
		te, tok := u.engineFor(id) // pool : la machine du conteneur
		if !tok {
			continue
		}
		seen[id] = true
		targets = append(targets, target{id, te, cat, nm, t.leaderPane()})
	}
	if withRunning {
		u.proj.mu.Lock()
		for bn, d := range u.proj.disc {
			if d == nil || d.err != nil {
				continue
			}
			for _, p := range d.projects {
				id := core.UserProjectID(bn, p.Category, p.Project)
				if p.Running && !seen[id] && len(targets) < userAttnRunMax+len(ids) && es[bn].B.Name != "" {
					seen[id] = true
					targets = append(targets, target{id, es[bn].ForProject(p), p.Category, p.Project, ""})
				}
			}
		}
		u.proj.mu.Unlock()
	}
	now := map[string]core.Attention{}
	for _, tg := range targets {
		rel, gerr := u.gateOf().AcquireExec(u.sp.ID)
		if gerr != nil {
			continue // plafond atteint : ce tour saute ce projet
		}
		if at, ok := tg.e.ReadUserAttention(tg.cat, tg.name, tg.leader, time.Now()); ok {
			now[tg.id] = at
		}
		rel()
	}
	for _, lt := range local {
		if at, ok := core.ReadAttentionOf(lt.dir, lt.leader); ok {
			now[lt.id] = at
		}
	}
	type ev struct {
		name string
		data map[string]any
	}
	var evs []ev
	u.tabs.mu.Lock()
	for id, old := range u.attn {
		if !seen[id] && !withRunning { // projet non relevé ce tour (non ouvert, hors tour des projets en marche) : l'état précédent est gardé
			now[id] = old
			continue
		}
		if cur, ok := now[id]; !ok || cur.ID != old.ID {
			evs = append(evs, ev{"attentionEnd", map[string]any{"path": id, "id": old.ID}})
		}
	}
	for id, cur := range now {
		if old, ok := u.attn[id]; !ok || old.ID != cur.ID {
			evs = append(evs, ev{"attention", map[string]any{"path": id, "name": filepath.Base(id), "kind": cur.Kind, "text": cur.Text, "id": cur.ID}})
		}
	}
	u.attn = now
	u.tabs.mu.Unlock()
	if len(evs) == 0 {
		return
	}
	u.pushState() // l'instantané porte Row.attention / TabInfo.attention
	if u.emit != nil {
		for _, e := range evs {
			u.emit(e.name, e.data)
		}
	}
}
