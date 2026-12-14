package core

import (
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pools de machines de l'UTILISATEUR (#285, LOT-3.3 cycle 3 ; contracts/user-backends.md §3 « Pools », §5 « règles de la v6 ») : même modèle que l'admin
// (core/pool.go : checkPools, usePool, Mates) pour les backends docker et podman seulement, avec le bornage de CHAQUE adresse obtenue.

// Rebinding DNS (audit m2) : le nom d'une machine est résolu et borné à l'enregistrement ET avant chaque appel (userHostGate, cache D1) — comportement identique à celui d'un
// « host » d'un backend ordinaire. Entre la résolution et la connexion docker, une fenêtre de rebinding subsiste, comme pour tout « host » (risque connu, documenté) ; elle est
// bornée par le cache court de résolution et par la liste blanche de schémas (tcp:// seulement).
//
// userMachineRE : nom d'une machine d'un pool (nom d'hôte DNS ou adresse IPv4) — jamais de port, de schéma, de chemin ni de crochets.
var userMachineRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// userPoolsOK : la rubrique « pools: » du fichier est dans la liste blanche — { <nom DNS-1123>: { hosts: [machine…], drain: [machine…] } }, clés hosts et drain
// seulement, machines au format sûr ; chaque « pool » cité par un backend existe. Échec fermé.
func userPoolsOK(f map[string]any) bool {
	if ps, _ := f["pools"].(map[string]any); len(ps) > UserMaxPools() {
		return false
	}
	raw, has := f["pools"]
	if !has || raw == nil {
		return userPoolRefsOK(f, nil)
	}
	ps, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	known := map[string]bool{}
	for name, v := range ps {
		if !dnsLabelRE.MatchString(name) {
			return false
		}
		p, isMap := v.(map[string]any)
		if !isMap {
			return false
		}
		for k := range p {
			if k != "hosts" && k != "drain" {
				return false
			}
		}
		hosts, okH := strList(p["hosts"])
		drain, okD := strList(p["drain"])
		if !okH || !okD || len(hosts) == 0 || len(hosts) > UserMaxPoolHosts() {
			return false
		}
		seen := map[string]bool{}
		for _, h := range hosts {
			if !userMachineRE.MatchString(h) || seen[h] {
				return false
			}
			seen[h] = true
		}
		dr := map[string]bool{}
		for _, h := range drain {
			if !seen[h] || dr[h] {
				return false
			}
			dr[h] = true
		}
		known[name] = true
	}
	return userPoolRefsOK(f, known)
}

// userPoolRefsOK : chaque backend qui cite « pool » cite un pool déclaré.
func userPoolRefsOK(f map[string]any, known map[string]bool) bool {
	bs, _ := f["backends"].(map[string]any)
	for _, v := range bs {
		be, _ := v.(map[string]any)
		if p, has := be["pool"]; has {
			name, _ := p.(string)
			if !known[name] {
				return false
			}
		}
	}
	return true
}

func strList(v any) ([]string, bool) {
	if v == nil {
		return nil, true
	}
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(l))
	for _, x := range l {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// userPoolProblems : problèmes NOMMÉS de « pools: » et des backends qui les citent, pour l'éditeur (la liste blanche, elle, refuse sans détail). machines : adresses
// obtenues à résoudre (bornage de chaque machine, avec le message uniforme du bornage des hôtes).
func userPoolProblems(content []byte, f struct {
	Pools    map[string]PoolConf       `yaml:"pools"`
	Backends map[string]map[string]any `yaml:"backends"`
}, bad func(n, msg string, cat ...string)) (addrs []string) {
	_ = content
	if err := checkPools(f.Pools); err != nil {
		bad("pools", strings.TrimPrefix(err.Error(), "backends.yaml : "))
	}
	for _, m := range userPoolLimitProblems(f.Pools) { // plafonds : refus nommé à l'enregistrement
		bad("pools", m)
	}
	for name := range f.Pools {
		if !dnsLabelRE.MatchString(name) {
			bad("pools", fmt.Sprintf("pool « %s » : un nom DNS-1123 (minuscules, chiffres, tirets, 63 caractères au plus)", shortName(name)))
		}
		for _, m := range f.Pools[name].Hosts {
			if !userMachineRE.MatchString(m) {
				bad("pools", fmt.Sprintf("pool « %s » : machine « %s » invalide (un nom d'hôte ou une adresse, sans port ni schéma)", shortName(name), shortName(m)))
			}
		}
	}
	names := make([]string, 0, len(f.Backends))
	for n := range f.Backends {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		be := f.Backends[n]
		pool, has := be["pool"].(string)
		_, anyPool := be["pool"]
		if !anyPool && be["hosts"] == nil {
			continue
		}
		t, _ := be["type"].(string)
		switch {
		case be["hosts"] != nil:
			bad(n, "« hosts » : utilise un pool nommé (pools: + pool:) ; la liste directe de machines est réservée à l'administrateur")
		case t == "k8s":
			bad(n, "« pool » : réservé aux backends docker et podman (un backend k8s n'a pas de pool de machines)")
		case t == "ssh":
			bad(n, "ssh est interdit en mode serveur ; utilise docker (TLS) ou k8s")
		case !has:
			bad(n, "« pool » : le nom d'un pool de « pools: » est attendu")
		default:
			p, ok := f.Pools[pool]
			if !ok {
				bad(n, fmt.Sprintf("pool « %s » inconnu (pools déclarés : %s)", shortName(pool), poolNames(f.Pools)))
				continue
			}
			host, _ := be["host"].(string)
			if !strings.Contains(host, "{}") {
				bad(n, "avec « pool », « host » est un modèle d'adresse où {} est la machine (ex. tcp://{}:2376)")
				continue
			}
			for _, m := range p.Hosts {
				addrs = append(addrs, strings.ReplaceAll(host, "{}", m))
			}
		}
	}
	return addrs
}

func poolNames(ps map[string]PoolConf) string {
	l := make([]string, 0, len(ps))
	for n := range ps {
		l = append(l, shortName(n))
	}
	sort.Strings(l)
	return strings.Join(l, ", ")
}

// ── découverte, routage et placement (règles de la v6, #61 / #64, reprises telles quelles) ─────────────────────────────────

// DiscoverUserProjectsPool : projets de l'utilisateur sur CHAQUE machine du pool, interrogées en parallèle (une seule commande docker par machine, bornage de l'adresse
// avant chaque appel). down : machines qui n'ont pas répondu ; erreur seulement si aucune ne répond. Aucun label ni registre : la machine d'un projet est celle où
// son conteneur est trouvé.
func (e Engine) DiscoverUserProjectsPool() (ps []UserProject, down map[string]error, err error) {
	down = map[string]error{}
	if !e.B.owned() || !e.B.IsPool() {
		return nil, down, errors.New("pool d'utilisateur attendu")
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, h := range e.B.Hosts {
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			rel, serr := e.B.poolSlot() // un appel par machine, sous les plafonds de l'utilisateur
			var l []UserProject
			derr := serr
			if serr == nil {
				l, derr = Engine{e.B.At(h)}.discoverDocker()
				rel()
			}
			mu.Lock()
			defer mu.Unlock()
			if derr != nil {
				down[e.B.machine(h)] = derr
				return
			}
			for i := range l {
				l[i].Server, l[i].Machine = h, e.B.machine(h)
			}
			ps = append(ps, l...)
		}(h)
	}
	wg.Wait()
	sort.Slice(ps, func(i, j int) bool { return ps[i].Machine+ps[i].Object < ps[j].Machine+ps[j].Object })
	if len(down) == len(e.B.Hosts) {
		return nil, down, errors.New("aucune machine du pool ne répond (" + DownText(down) + ")")
	}
	return ps, down, nil
}

// ForProject : moteur de la machine où se trouve le conteneur du projet p (le moteur lui-même hors pool). Un moteur de pool NON routé refuse tout appel (hôte vide).
func (e Engine) ForProject(p UserProject) Engine {
	if !e.B.IsPool() || p.Server == "" {
		return e
	}
	return Engine{e.B.At(p.Server)}
}

// userPlaceLocks : un verrou par projet (processus du launcher), AVEC compteur — l'entrée est retirée quand plus personne ne l'attend ni ne la tient (la table ne grossit pas).
var userPlaceLocks = struct {
	sync.Mutex
	m map[string]*placeLock
}{m: map[string]*placeLock{}}

type placeLock struct {
	mu   sync.Mutex
	refs int
}

func lockUserPlace(key string) func() {
	userPlaceLocks.Lock()
	l := userPlaceLocks.m[key]
	if l == nil {
		l = &placeLock{}
		userPlaceLocks.m[key] = l
	}
	l.refs++
	userPlaceLocks.Unlock()
	l.mu.Lock()
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Unlock()
			userPlaceLocks.Lock()
			if l.refs--; l.refs == 0 {
				delete(userPlaceLocks.m, key)
			}
			userPlaceLocks.Unlock()
		})
	}
}

// userLoad : conteneurs de l'utilisateur en marche par machine (adresse du serveur de e), tous backends du même pool confondus (Mates, déjà dotés de l'identité de
// l'utilisateur).
func (e Engine) userLoad(ps []UserProject, down map[string]error) map[string]int {
	load := map[string]int{}
	for _, h := range e.B.Hosts {
		if _, ko := down[e.B.machine(h)]; !ko {
			load[h] = 0
		}
	}
	for _, p := range ps {
		if _, ok := load[p.Server]; ok && (p.Running || p.FilesMode) { // un pod en mode « fichiers » pèse sur la machine comme un projet ouvert
			load[p.Server]++
		}
	}
	own := map[string]string{} // machine → serveur de e
	for _, h := range e.B.Hosts {
		own[e.B.machine(h)] = h
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, m := range e.B.Mates {
		wg.Add(1)
		go func(m BackendConf) {
			defer wg.Done()
			mps, _, merr := Engine{m}.DiscoverUserProjectsPool()
			if merr != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, p := range mps {
				if h, ok := own[p.Machine]; ok && (p.Running || p.FilesMode) {
					if _, up := load[h]; up {
						load[h]++
					}
				}
			}
		}(m)
	}
	wg.Wait()
	return load
}

// PlaceUser : moteur de la machine du projet (cat, name) dans le pool, règles de la v6 :
//   - conteneur trouvé sur UNE machine : le projet la garde ;
//   - sur plusieurs : résolution des doublons (question) ;
//   - nulle part : sous verrou par projet, toutes les machines sont réinterrogées, puis machine joignable, hors drain, la moins chargée (ordre de hosts en cas d'égalité) ;
//     une machine injoignable : question « démarrer quand même ? » ; toutes en drain ou aucune ne répond : refus nommé.
//
// Hors pool : le moteur lui-même. L'appelant libère le verrou rendu une fois l'objet créé.
func (e Engine) PlaceUser(cat, name string, a Asker) (Engine, func(), error) {
	noop := func() {}
	if !e.B.IsPool() {
		return e, noop, nil
	}
	find := func() (mine, all []UserProject, down map[string]error, err error) {
		all, down, err = e.DiscoverUserProjectsPool()
		for _, p := range all {
			if p.Category == cat && p.Project == name {
				mine = append(mine, p)
			}
		}
		return mine, all, down, err
	}
	mine, _, _, ferr := find()
	if ferr != nil {
		return e, noop, fmt.Errorf("pool %s : %w", e.B.Pool, ferr)
	}
	if len(mine) == 0 {
		unlock := lockUserPlace(e.B.uid + "|" + e.B.Name + "|" + cat + "|" + name)
		mine2, all, down, err := find() // sous verrou : personne n'a créé le projet entre-temps
		if err != nil {
			unlock()
			return e, noop, fmt.Errorf("pool %s : %w", e.B.Pool, err)
		}
		if len(mine2) == 0 {
			load := e.userLoad(all, down)
			best := ""
			for _, h := range e.B.Hosts {
				if n, ok := load[h]; ok && !e.B.Drain[h] && (best == "" || n < load[best]) {
					best = h
				}
			}
			if best == "" {
				unlock()
				if len(load) > 0 {
					return e, noop, fmt.Errorf("pool %s : aucun serveur disponible (tous en drain)", e.B.Pool)
				}
				return e, noop, fmt.Errorf("pool %s : aucun serveur ne répond (%s)", e.B.Pool, DownText(down))
			}
			if len(down) > 0 {
				r := a.askSafe(fmt.Sprintf("⚠ %s injoignable(s) : le projet y est peut-être. Démarrer quand même sur %s ? [o/N] ", DownText(down), e.B.machine(best)))
				if r != "o" && r != "y" {
					unlock()
					return e, noop, fmt.Errorf("ouverture annulée : %s injoignable(s)", DownText(down))
				}
			}
			if a.Out != nil {
				fmt.Fprintf(a.Out, "  serveur choisi : %s (%d conteneur(s) en marche sur la machine, tous backends du pool)\n", e.B.machine(best), load[best])
			}
			return Engine{e.B.At(best)}, unlock, nil
		}
		unlock()
		mine = mine2
	}
	if len(mine) > 1 {
		return e.resolveUserDup(mine, a)
	}
	if a.Out != nil {
		fmt.Fprintf(a.Out, "  serveur : %s\n", mine[0].Machine)
	}
	return e.ForProject(mine[0]), noop, nil
}

// askSafe : ask sans terminal (Out ou In absents) = « non ».
func (a Asker) askSafe(q string) string {
	if a.Out == nil || a.In == nil {
		return "n"
	}
	return a.ask(q)
}

// resolveUserDup : le même projet sur plusieurs machines — demander laquelle garder ; les autres conteneurs sont supprimés (jamais sans réponse).
func (e Engine) resolveUserDup(mine []UserProject, a Asker) (Engine, func(), error) {
	noop := func() {}
	if a.Out == nil || a.In == nil {
		return e, noop, fmt.Errorf("projet présent sur plusieurs machines du pool (%s) : ouvre-le pour choisir lequel garder", dupMachines(mine))
	}
	fmt.Fprintf(a.Out, "\n⚠ conteneur en double pour ce projet :\n")
	for i, p := range mine {
		st := "arrêté"
		if p.Running {
			st = "en marche"
		}
		fmt.Fprintf(a.Out, "  %d  %s  (%s)\n", i+1, p.Machine, st)
	}
	k, err := strconv.Atoi(a.ask(fmt.Sprintf("garder lequel ? [1-%d, autre : annuler] ", len(mine))))
	if err != nil || k < 1 || k > len(mine) {
		return e, noop, errors.New("doublon non résolu : ouverture annulée")
	}
	var others []string
	for i, p := range mine {
		if i != k-1 {
			others = append(others, p.Machine)
		}
	}
	if r := a.ask(fmt.Sprintf("supprimer le conteneur de %s (le projet reste sur %s) ? [o/N] ", strings.Join(others, ", "), mine[k-1].Machine)); r != "o" && r != "y" {
		return e, noop, errors.New("doublon non résolu : rien n'a été supprimé, ouverture annulée") // jamais de suppression sans confirmation explicite
	}
	for i, p := range mine {
		if i == k-1 {
			continue
		}
		pe := e.ForProject(p)
		if err := pe.ownerOf(p.Object); err != nil || pe.removeObject(p.Object) != nil { // propriétaire vérifié (T10) avant toute suppression
			return e, noop, fmt.Errorf("suppression du doublon sur %s impossible", p.Machine)
		}
		fmt.Fprintf(a.Out, "  doublon supprimé sur %s\n", p.Machine)
	}
	return e.ForProject(mine[k-1]), noop, nil
}

func dupMachines(mine []UserProject) string {
	l := make([]string, 0, len(mine))
	for _, p := range mine {
		l = append(l, p.Machine)
	}
	return strings.Join(l, ", ")
}

// poolCreatePrecheck : avant de créer un projet sur un pool — le quota (users.maxProjects) et l'unicité du nom valent pour TOUTES les machines, pas pour celle qui sera choisie.
func (e Engine) poolCreatePrecheck(cat, name string) error {
	ps, _, err := e.DiscoverUserProjectsPool()
	if err != nil {
		return fmt.Errorf("pool %s : %w", e.B.Pool, err)
	}
	if p := CheckProjectLimitFor(e.B.uid, len(ps)); p != nil {
		return ErrProjectLimit{p.Msg, len(ps), UserProjectMax(e.B.uid)}
	}
	for _, p := range ps {
		if p.Category == cat && p.Project == name {
			return errors.New("un projet porte déjà ce nom")
		}
	}
	return nil
}

// ── plafonds (audit sécurité cycle 3, M1) ────────────────────────────────────────────────────────────────────────────────────

// Variables posées par le chart (users.maxPools, users.maxPoolHosts) : 5 pools par utilisateur et 10 machines par pool par défaut, réglables par l'administrateur (la plateforme
// seule : une clé par utilisateur viendra avec le profil, #246). Vérifiés à l'enregistrement ET à l'usage.
const (
	UsersMaxPoolsVar     = "CL_USERS_MAX_POOLS"
	UsersMaxPoolHostsVar = "CL_USERS_MAX_POOL_HOSTS"
)

// UserMaxPools : pools déclarables par un utilisateur (défaut 5, 1 à 50).
func UserMaxPools() int { return envInt(UsersMaxPoolsVar, 5, 1, 50) }

// UserMaxPoolHosts : machines par pool d'un utilisateur (défaut 10, 1 à 100).
func UserMaxPoolHosts() int { return envInt(UsersMaxPoolHostsVar, 10, 1, 100) }

// userPoolLimitProblems : un message nommé par plafond dépassé (nombre de pools, machines d'un pool).
func userPoolLimitProblems(pools map[string]PoolConf) []string {
	var out []string
	if n, max := len(pools), UserMaxPools(); n > max {
		out = append(out, fmt.Sprintf("trop de pools : %d déclarés, la limite est de %d par utilisateur", n, max))
	}
	names := make([]string, 0, len(pools))
	for n := range pools {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if h, max := len(pools[n].Hosts), UserMaxPoolHosts(); h > max {
			out = append(out, fmt.Sprintf("pool « %s » : %d machines, la limite est de %d par pool", shortName(n), h, max))
		}
	}
	return out
}

// userPoolLimitsErr : plafonds d'un backends.yaml LU (usage) — un fichier écrit hors de l'éditeur n'est jamais appliqué au-delà.
func userPoolLimitsErr(content []byte) error {
	var f struct {
		Pools map[string]PoolConf `yaml:"pools"`
	}
	if yaml.Unmarshal(content, &f) != nil {
		return nil // forme : déjà refusée ailleurs
	}
	if msgs := userPoolLimitProblems(f.Pools); len(msgs) > 0 {
		return errors.New("backends.yaml : " + msgs[0])
	}
	return nil
}

// ── concurrence bornée des appels de pool (audit sécurité cycle 3, M1) ───────────────────────────────────────────────────────

const (
	poolProcPerUser = 6  // processus docker de pool en vol, par utilisateur
	poolProcGlobal  = 48 // … pour toute la plateforme
)

var (
	poolGlobalSem = make(chan struct{}, poolProcGlobal)
	poolUserSems  sync.Map // uid → chan struct{} (poolProcPerUser)
)

func poolUserSem(uid string) chan struct{} {
	c, _ := poolUserSems.LoadOrStore(uid, make(chan struct{}, poolProcPerUser))
	return c.(chan struct{})
}

// WithGate : le plafond d'exec de l'utilisateur (UserGate, 40) qui borne aussi les appels de ses pools.
func (b BackendConf) WithGate(g *UserGate) BackendConf {
	b.gate = g
	for i := range b.Mates {
		b.Mates[i].gate = g
	}
	return b
}

// poolSlot : une place pour UN appel vers une machine — plafond d'exec de l'utilisateur (si connu), puis sémaphore par utilisateur, puis sémaphore global. L'attente est
// bornée par le délai du sondage : refus nommé plutôt qu'une file qui grossit. Rend de quoi libérer.
func (b BackendConf) poolSlot() (func(), error) {
	if b.uid == "" { // jamais un sémaphore commun : sans identité, les plafonds d'un utilisateur gêneraient ceux des autres
		return nil, errors.New("identité de l'utilisateur absente : appel de pool refusé")
	}
	var rel func()
	if b.gate != nil && b.uid != "" {
		r, err := b.gate.AcquireExec(b.uid)
		if err != nil {
			return nil, err
		}
		rel = r
	}
	release := func() {
		if rel != nil {
			rel()
		}
	}
	us := poolUserSem(b.uid)
	select {
	case us <- struct{}{}:
	case <-time.After(userReadTimeout):
		release()
		return nil, errors.New("trop d'appels simultanés vers tes machines : réessaie dans un instant")
	}
	select {
	case poolGlobalSem <- struct{}{}:
	case <-time.After(userReadTimeout):
		<-us
		release()
		return nil, errors.New("plateforme chargée : réessaie dans un instant")
	}
	return func() { <-poolGlobalSem; <-us; release() }, nil
}
