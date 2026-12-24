package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	// companionKickDelay : regroupement des écritures de backends (v8.2.0, #405) — une passe au plus tard à ce délai après la première écriture d'une série.
	companionKickDelay = tun.Of(2 * time.Second)
)

type companionRun struct {
	mu    sync.Mutex
	known map[string]core.Engine // backends vus à la dernière passe (un backend disparu : compagnon supprimé après drain)
	stale map[string]core.Engine // ancienne configuration d'un backend dont le site a changé et dont l'ancien compagnon reste à supprimer (retenté à chaque passe)
	pass  int

	ctl     sync.Mutex // une passe à la fois par identité (minute ou déclenchée) : running / again / reset sous ce verrou
	running bool
	again   bool // un déclenchement est arrivé pendant une passe : elle est rejouée à sa fin, jamais en parallèle
	reset   bool // la passe à venir suit une modification de configuration (reprise des erreurs, cause « config »)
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
	timer map[string]*time.Timer   // déclenchements en attente (regroupés), par identité
	ctx   context.Context          // arrêté avec le serveur (bind) ; les passes déclenchées s'y arrêtent
	done  bool                     // serveur arrêté : plus aucun déclenchement
}

// knownIdentity : une identité à réconcilier (login : vide si inconnu — utilisé seulement par l'audit des actions du client).
type knownIdentity struct {
	sp    core.Identity
	login string
}

func newCompanionSup(h *spaceHub, ids func() []knownIdentity) *companionSup {
	return &companionSup{h: h, ids: ids, state: map[string]*companionRun{}, timer: map[string]*time.Timer{}, ctx: context.Background()}
}

// bind : les passes (minute et déclenchées) s'arrêtent avec stop (arrêt du serveur).
func (s *companionSup) bind(stop <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-stop
		cancel()
		s.mu.Lock()
		s.done = true
		for id, t := range s.timer { // déclenchements en attente abandonnés : le hook global peut survivre au serveur
			t.Stop()
			delete(s.timer, id)
		}
		s.mu.Unlock()
	}()
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
}

func (s *companionSup) baseCtx() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// kick : une modification de backends.yaml ou d'un identifiant de backend vient d'être écrite (v8.2.0, #405) — passe de réconciliation de cette identité au plus tard
// companionKickDelay plus tard, en tâche de fond ; les écritures rapprochées donnent une seule passe. id vide : toutes les identités (fichier ou secret de la plateforme).
// Jamais bloquant, jamais d'appel au backend dans l'appelant.
func (s *companionSup) kick(id string) {
	if id == "" {
		for _, k := range s.ids() {
			s.kick(k.sp.ID)
		}
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done {
		return
	}
	if s.timer[id] != nil {
		return // une passe est déjà programmée : elle verra cette écriture
	}
	s.timer[id] = time.AfterFunc(companionKickDelay.Get(), func() {
		s.mu.Lock()
		delete(s.timer, id)
		s.mu.Unlock()
		for _, k := range s.ids() {
			if k.sp.ID == id {
				s.request(s.baseCtx(), k, true)
				return
			}
		}
	})
}

// run : première passe après companionFirst, puis chaque companionEvery, jusqu'à l'arrêt.
func (s *companionSup) run(stop <-chan struct{}) {
	select {
	case <-stop:
		return
	case <-time.After(companionFirst.Get()):
	}
	s.passAll(s.baseCtx())
	tk := time.NewTicker(companionEvery.Get())
	defer tk.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tk.C:
			s.passAll(s.baseCtx())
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

// passOne : passe de la minute — coalescée avec les déclenchements (request).
func (s *companionSup) passOne(ctx context.Context, k knownIdentity) { s.request(ctx, k, false) }

// request : une seule passe à la fois par identité. Une demande arrivée pendant une passe en cours la fait rejouer à sa fin (et rend la main tout de suite) ; reset : la passe suit une modification.
func (s *companionSup) request(ctx context.Context, k knownIdentity, reset bool) {
	s.mu.Lock()
	st := s.state[k.sp.ID]
	if st == nil {
		st = &companionRun{}
		s.state[k.sp.ID] = st
	}
	s.mu.Unlock()
	st.ctl.Lock()
	if reset {
		st.reset = true
	}
	if st.running {
		st.again = true
		st.ctl.Unlock()
		return
	}
	st.running = true
	defer func() { // une panique dans une passe ne bloque jamais les suivantes de cette identité
		if r := recover(); r != nil {
			slog.Error("compagnon : passe interrompue par une panique", "identité", k.sp.ID, "panic", fmt.Sprint(r))
			st.ctl.Lock()
			st.running, st.again = false, false
			st.ctl.Unlock()
		}
	}()
	for {
		st.again = false
		rs := st.reset
		st.reset = false
		st.ctl.Unlock()
		s.pass(ctx, k, rs)
		st.ctl.Lock()
		if !st.again {
			st.running = false
			st.ctl.Unlock()
			return
		}
	}
}

func (s *companionSup) pass(ctx context.Context, k knownIdentity, reset bool) {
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
	u.comp.known, u.comp.stale, u.comp.pass = st.known, st.stale, st.pass
	st.mu.Unlock()
	u.reconcileCompanions(ctx, reset)
	u.comp.mu.Lock()
	known, stale, pass := u.comp.known, u.comp.stale, u.comp.pass
	u.comp.mu.Unlock()
	st.mu.Lock()
	st.known, st.stale, st.pass = known, stale, pass
	st.mu.Unlock()
}

// reconcileCompanions : une passe sur les backends déclarés. Jamais bloquante pour l'interface : appelée depuis la boucle seulement.
// reset : la passe suit une modification de configuration — l'attente croissante repart de zéro. Chaque backend déclaré a son compagnon, avec ou sans projet (v8.2.0, #405, P1).
func (u *userSpace) reconcileCompanions(ctx context.Context, reset bool) {
	es, bs, ownErr, err := u.enginesDetailed()
	if err != nil {
		return
	}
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
		u.comp.mu.Lock()
		if u.comp.stale == nil {
			u.comp.stale = map[string]core.Engine{}
		}
		if prev, had := old[b.Name]; had && !prev.SameCompanionSite(e) {
			if _, pending := u.comp.stale[b.Name]; !pending { // l'ancien site déjà en attente reste celui à nettoyer
				u.comp.stale[b.Name] = prev
			}
		}
		stale, hasStale := u.comp.stale[b.Name]
		u.comp.mu.Unlock()
		wg.Add(1)
		go func(e core.Engine, b core.BackendConf) {
			defer wg.Done()
			defer recoverCompanion("reconcile", b.Name)
			if hasStale { // site changé : l'ancien compagnon est supprimé par l'ancienne configuration (jamais bloquant pour le nouveau) ; en échec il reste en attente et est retenté à la passe suivante
				var err error
				if !stale.SameCompanionSite(e) { // retour à l'ancien site entre-temps : rien à supprimer
					err = stale.RemoveSupersededCompanion(ctx)
				}
				if err == nil || errors.Is(err, core.ErrCompanionAbandoned) { // journal et audit sont posés par le cœur, une seule fois par cause
					u.comp.mu.Lock()
					delete(u.comp.stale, b.Name)
					u.comp.mu.Unlock()
				}
			}
			if reset {
				e.ResetCompanionRetry()
				defer e.EndCompanionKick()
			}
			if checkPool && e.B.IsPool() && !b.Paused { // volume partagé vérifié sans attendre un premier projet
				e.RefreshPoolShared(ctx)
			}
			u.reconcileOne(ctx, e, false, b.Paused, false)
		}(e, b)
	}
	for name, e := range old {
		if _, still := es[name]; !still {
			if ownErr != nil { // fichier des backends propres refusé (#445) : « désactivés jusqu'à correction », pas supprimés — leur compagnon reste, connu de la passe suivante
				u.comp.mu.Lock()
				u.comp.known[name] = e
				u.comp.mu.Unlock()
				continue
			}
			u.comp.mu.Lock()
			st, hasSt := u.comp.stale[name]
			u.comp.mu.Unlock()
			wg.Add(1)
			go func(e core.Engine, name string) {
				defer wg.Done()
				defer recoverCompanion("suppression", name)
				if hasSt { // backend supprimé alors qu'un ancien site restait à nettoyer
					if err := st.RemoveSupersededCompanion(ctx); err == nil || errors.Is(err, core.ErrCompanionAbandoned) {
						u.comp.mu.Lock()
						delete(u.comp.stale, name)
						u.comp.mu.Unlock()
					}
				}
				u.reconcileOne(ctx, e, false, false, true)
			}(e, name)
		}
	}
	wg.Wait()
}

func (u *userSpace) reconcileOne(ctx context.Context, e core.Engine, has, paused, deleted bool) {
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
//   - chaque compte ACTIF de rôle admin du registre des comptes (accounts.md) : les capacités admin (backends de la plateforme, hôtes internes) sont celles de l'identité, pas de la
//     liste CL_AUTH_ADMINS — sans elles, le backends.yaml d'un administrateur déclaré par le registre est refusé à la lecture et sa passe ne fait rien tant qu'il n'a pas ouvert l'interface ;
//   - chaque dossier users/<identité> qui porte un backends.yaml (utilisateurs, sans capacité admin).
func companionIdentities(auth core.AuthConf, reg *core.AccountRegistry) []knownIdentity {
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
	if reg != nil {
		if snap, err := reg.Snapshot(); err == nil {
			uids := make([]string, 0, len(snap))
			for uid := range snap {
				uids = append(uids, uid)
			}
			sort.Strings(uids)
			for _, uid := range uids {
				if e := snap[uid]; e.Known() && e.State == core.AccountActive && e.Role == core.RoleAdmin && core.ValidIdentity(uid) {
					if id, err := core.NewIdentity(uid); err == nil {
						add(id.WithCaps(core.AdminCaps), e.Login)
					}
				}
			}
		}
	}
	ents, _ := os.ReadDir(core.UsersDir())
	for _, e := range ents {
		if !e.IsDir() || !core.ValidIdentity(e.Name()) {
			continue
		}
		if !core.ConfExists(filepath.Join(core.UsersDir(), e.Name(), "backends.json")) { // JSON, ou YAML pas encore converti (#408)
			continue
		}
		if id, err := core.NewIdentity(e.Name()); err == nil {
			add(id, "")
		}
	}
	return out
}

// companionAuditReason : champs d'audit du compagnon en une ligne « cause=… old=… » (jamais un identifiant ni un chemin de coffre ; nettoyée comme tout message d'erreur).
func companionAuditReason(f map[string]string) string {
	var parts []string
	for _, k := range []string{"cause", "old", "new", "run_as", "src", "result", "why", "kind", "msg"} {
		if v := f[k]; v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	return core.ScrubMessage(strings.Join(parts, " "))
}

// recoverCompanion : une panique dans la passe d'un backend est journalisée et n'arrête ni le processus ni les autres backends (à poser par defer).
func recoverCompanion(op, backend string) {
	if r := recover(); r != nil {
		slog.Error("compagnon : panique dans une passe", "op", op, "backend", backend, "panic", fmt.Sprint(r))
	}
}
