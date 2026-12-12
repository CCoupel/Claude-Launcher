package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
}

// companionSup : superviseur du compagnon de TOUTES les identités (v8, contrat §5.2, #381) — lancé au démarrage du serveur, jamais par une requête. Une passe
// par minute sur chaque identité connue (admin comprise) ; l'instance du hub sert si elle existe (états poussés à ses clients), sinon une instance
// provisoire (sans client, jamais enregistrée : elle ne retient aucune mémoire). Les backends vus à la passe précédente sont gardés ici (un backend retiré voit
// son compagnon supprimé même si l'instance a été libérée entre-temps).
type companionSup struct {
	h     *spaceHub
	ids   func() []knownIdentity
	mu    sync.Mutex
	state map[string]*companionRun // par identité
}

// knownIdentity : une identité à réconcilier (login : vide si inconnu — utilisé seulement par l'audit des actions du client).
type knownIdentity struct {
	sp    core.Identity
	login string
}

func newCompanionSup(h *spaceHub, ids func() []knownIdentity) *companionSup {
	return &companionSup{h: h, ids: ids, state: map[string]*companionRun{}}
}

// run : première passe après companionFirst, puis chaque companionEvery, jusqu'à l'arrêt.
func (s *companionSup) run(stop <-chan struct{}) {
	select {
	case <-stop:
		return
	case <-time.After(companionFirst.Get()):
	}
	s.passAll(context.Background())
	tk := time.NewTicker(companionEvery.Get())
	defer tk.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tk.C:
			s.passAll(context.Background())
		}
	}
}

// passAll : une passe sur toutes les identités connues, en parallèle (un backend lent ne retarde pas les autres identités).
func (s *companionSup) passAll(ctx context.Context) {
	var wg sync.WaitGroup
	for _, k := range s.ids() {
		wg.Add(1)
		go func(k knownIdentity) {
			defer wg.Done()
			s.passOne(ctx, k)
		}(k)
	}
	wg.Wait()
}

func (s *companionSup) passOne(ctx context.Context, k knownIdentity) {
	u := s.h.peek(k.sp.ID)
	if u == nil { // aucune instance : provisoire, sans émission ni enregistrement
		u = &userSpace{sp: k.sp, login: k.login, gate: s.h.gateNow(), audit: s.h.audit, done: make(chan struct{})}
		defer close(u.done)
	}
	s.mu.Lock()
	st := s.state[k.sp.ID]
	if st == nil {
		st = &companionRun{}
		s.state[k.sp.ID] = st
	}
	s.mu.Unlock()
	st.mu.Lock()
	u.comp.known, u.comp.pass = st.known, st.pass
	st.mu.Unlock()
	u.reconcileCompanions(ctx)
	u.comp.mu.Lock()
	known, pass := u.comp.known, u.comp.pass
	u.comp.mu.Unlock()
	st.mu.Lock()
	st.known, st.pass = known, pass
	st.mu.Unlock()
}

// reconcileCompanions : une passe sur les backends déclarés. Jamais bloquante pour l'interface : appelée depuis la boucle seulement.
func (u *userSpace) reconcileCompanions(ctx context.Context) {
	es, bs, err := u.engines()
	if err != nil {
		return
	}
	disc, _ := u.discover(false) // 1re lecture synchrone (identité sans instance vivante : rien en cache), ensuite le cache de l'instance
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

// companionIdentities : identités à réconcilier au démarrage du serveur (contrat v8 §5.2) — recalculées à chaque passe :
//   - local-admin (compte local / mode poste), avec les capacités admin ;
//   - chaque administrateur de CL_AUTH_ADMINS (identité github-<id> d'après l'index connu ; un login non résolu est ignoré, repris à la passe suivante) ;
//   - chaque dossier users/<identité> qui porte un backends.yaml (utilisateurs, sans capacité admin).
func companionIdentities(auth core.AuthConf) []knownIdentity {
	seen := map[string]bool{}
	var out []knownIdentity
	add := func(sp core.Identity, login string) {
		if !seen[sp.ID] {
			seen[sp.ID] = true
			out = append(out, knownIdentity{sp: sp, login: login})
		}
	}
	add(core.AdminIdentity(), "")
	for login := range auth.Admins {
		if id, err := core.IdentityOf(core.Principal{Login: login, Role: core.RoleAdmin}); err == nil {
			add(id, login)
		}
	}
	ents, _ := os.ReadDir(core.UsersDir())
	for _, e := range ents {
		if !e.IsDir() || !core.ValidIdentity(e.Name()) {
			continue
		}
		if st, err := os.Stat(filepath.Join(core.UsersDir(), e.Name(), "backends.yaml")); err != nil || !st.Mode().IsRegular() {
			continue
		}
		if id, err := core.NewIdentity(e.Name()); err == nil {
			add(id, "")
		}
	}
	return out
}
