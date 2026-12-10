package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/internal/tun"
)

// Compagnon de fichiers (v7.2.0, #363) : réconciliation au démarrage du launcher puis chaque minute, état exposé (backendStates.companion), recréation à la demande.
// Contrat : contracts/user-backends.md §4 bis, contracts/desktop-dispatch.md « backendCompanionRecreate ».

// companionEvery : cadence de la réconciliation ; poolCheckEvery : une vérification du volume partagé d'un pool toutes les N passes (elle lance des conteneurs éphémères).
var (
	companionEvery = tun.Of(time.Minute)
	poolCheckEvery = 30
	companionFirst = tun.Of(5 * time.Second)
)

type companionRun struct {
	mu    sync.Mutex
	known map[string]core.Engine // backends vus à la dernière passe (un backend disparu : compagnon supprimé après drain)
	pass  int
	once  sync.Once
}

func (u *userSpace) startCompanionLoop() {
	u.comp.once.Do(func() { go u.companionLoop() })
}

func (u *userSpace) companionLoop() {
	select { // laisse la première découverte se faire (et l'interface s'ouvrir) avant de parler aux backends
	case <-u.done:
		return
	case <-time.After(companionFirst.Get()):
	}
	u.reconcileCompanions(context.Background())
	tk := time.NewTicker(companionEvery.Get())
	defer tk.Stop()
	for {
		select {
		case <-u.done:
			return
		case <-tk.C:
			u.reconcileCompanions(context.Background())
		}
	}
}

// reconcileCompanions : une passe sur les backends déclarés. Jamais bloquante pour l'interface : appelée depuis la boucle seulement.
func (u *userSpace) reconcileCompanions(ctx context.Context) {
	es, bs, err := u.engines()
	if err != nil {
		return
	}
	disc, _ := u.discoverCached()
	u.comp.mu.Lock()
	u.comp.pass++
	checkPool := u.comp.pass%poolCheckEvery == 1
	old := u.comp.known
	u.comp.known = map[string]core.Engine{}
	u.comp.mu.Unlock()
	var wg sync.WaitGroup
	for _, b := range bs {
		e, ok := es[b.Name]
		if !ok {
			continue
		}
		u.comp.mu.Lock()
		u.comp.known[b.Name] = e
		u.comp.mu.Unlock()
		has := false
		if d := disc[b.Name]; d != nil && len(d.projects) > 0 {
			has = true
		}
		wg.Add(1)
		go func(e core.Engine, b core.BackendConf, has bool) {
			defer wg.Done()
			if checkPool && has && e.B.IsPool() && !b.Paused {
				e.RefreshPoolShared(ctx)
			}
			u.reconcileOne(ctx, e, has, b.Paused, false)
		}(e, b, has)
	}
	for name, e := range old {
		if _, still := es[name]; !still {
			wg.Add(1)
			go func(e core.Engine) {
				defer wg.Done()
				u.reconcileOne(ctx, e, false, false, true)
			}(e)
		}
	}
	wg.Wait()
}

func (u *userSpace) reconcileOne(ctx context.Context, e core.Engine, has, paused, deleted bool) {
	if !has && !paused && !deleted { // sans projet : aucun compagnon à créer, aucune commande vers le backend
		return
	}
	err := e.ReconcileCompanion(ctx, has, paused, deleted)
	if err != nil && !errors.Is(err, core.ErrCompanionRefused) {
		u.pushState()
	}
}

// companionState : champ `companion` de backendStates (§4 bis) ; jamais un message brut.
func companionState(st core.CompanionState) map[string]any {
	m := map[string]any{"state": st.Kind, "image": st.Image}
	if st.Phase != "" {
		m["phase"] = st.Phase
	}
	if st.ErrKind != "" {
		m["kind"] = st.ErrKind
	}
	if st.Msg != "" {
		m["msg"] = core.ScrubMessage(st.Msg)
	}
	if len(st.Missing) > 0 {
		m["missing"] = st.Missing
	}
	if st.ClaudeVisible {
		m["claudeVisible"] = true
	}
	if st.Machine != "" {
		m["machine"] = st.Machine
	}
	if st.Since != "" {
		m["since"] = st.Since
	}
	if st.RetryAt != "" {
		m["retryAt"] = st.RetryAt
	}
	return m
}

// backendCompanionRecreate : drain puis recréation du compagnon d'un backend du propriétaire, sans toucher au stockage.
func (u *userSpace) backendCompanionRecreate(c webCall, raw json.RawMessage) (any, error) {
	var in struct {
		Backend string `json:"backend"`
	}
	if err := json.Unmarshal(raw, &in); err != nil || in.Backend == "" {
		return nil, fmt.Errorf("backendCompanionRecreate : arguments invalides")
	}
	es, _, err := u.engines()
	if err != nil {
		return nil, err
	}
	e, ok := es[in.Backend]
	if !ok {
		return map[string]any{"ok": false, "msg": "backend inconnu"}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := e.RecreateCompanion(ctx, false); err != nil {
		msg := err.Error()
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, core.ErrCompanionDrain) {
			msg = fmt.Sprintf("attente de %d opérations en cours", e.CompanionOps())
		}
		return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil
	}
	if u.audit != nil {
		u.audit(core.AuditEntry{User: u.login, Role: core.RoleUser, Method: "backend.companion.recreate", Target: in.Backend, OK: true})
	}
	u.pushState()
	return map[string]any{"ok": true}, nil
}
