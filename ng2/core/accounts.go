package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Registre des comptes (contracts/accounts.md, v8.1.0, #261) : <config>/users/registry.json.
// Mode serveur seulement ; en mode poste il n'y a ni registre ni décision par compte.

// États d'un compte (accounts.md §2). « unknown » n'est jamais écrit : c'est l'absence d'entrée.
const (
	AccountPending   = "pending"
	AccountActive    = "active"
	AccountSuspended = "suspended"
	AccountRejected  = "rejected"
	AccountRevoked   = "revoked"
	AccountUnknown   = "unknown"
)

// Codes d'erreur des opérations du registre (accounts.md §5).
const (
	AcctErrUnknown    = "unknown"
	AcctErrTransition = "transition"
	AcctErrSelf       = "self"
	AcctErrHelm       = "helm"
	AcctErrLastAdmin  = "last-admin"
	AcctErrInvalid    = "invalid"
	AcctErrRegistry   = "registry"
	AcctErrBusy       = "busy"
	AcctErrClosed     = "closed" // plafond de demandes en attente atteint (page de demande)
)

const (
	registryFileName   = "registry.json"
	registryVersion    = 1
	registryMaxSize    = 4 << 20
	registryHistoryMax = 20
	accountTextMax     = 280
	accountLimitMax    = 1000
	// managed : entrée qui ne porte que des limites (comptes Helm, compte local)
	managedHelm  = "helm"
	managedLocal = "local"
)

// registryStatEvery : période minimale entre deux contrôles de la date de modification du fichier.
var registryStatEvery = 2 * time.Second

// registryWarnEvery : au plus un audit « registry.unreadable » par période.
var registryWarnEvery = time.Minute

// AccountError : refus d'une opération du registre, avec son code (accounts.md §5).
type AccountError struct {
	Code string
	Msg  string
}

func (e *AccountError) Error() string { return e.Msg }

// AccountErrCode : code d'une erreur du registre ("" si l'erreur n'en est pas une).
func AccountErrCode(err error) string {
	var ae *AccountError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func acctErr(code, format string, a ...any) error {
	return &AccountError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// ErrRegistryUnreadable : le registre existe mais ne peut être lu (JSON invalide, version inconnue, lien symbolique, droits
// trop larges, trop gros). Refus fermé pour les comptes non listés.
var ErrRegistryUnreadable = errors.New("registre des comptes illisible")

// AccountLimits : limites propres à un compte ; nil = défaut global (accounts.md §9).
type AccountLimits struct {
	MaxProjects *int `json:"maxProjects,omitempty"`
	MaxRunning  *int `json:"maxRunning,omitempty"`
}

// AccountHistory : une ligne de l'historique d'un compte (20 au plus).
type AccountHistory struct {
	At     time.Time `json:"at"`
	By     string    `json:"by,omitempty"`
	Action string    `json:"action"`
	Reason string    `json:"reason,omitempty"`
}

// AccountEntry : un compte du registre.
type AccountEntry struct {
	Login        string           `json:"login,omitempty"`
	State        string           `json:"state,omitempty"`
	Role         string           `json:"role,omitempty"`
	Limits       AccountLimits    `json:"limits,omitzero"`
	AllowPrivate *bool            `json:"allowPrivate,omitempty"` // #387 : réseaux privés pour ce compte (posé par l'administrateur seul) ; nil = suit le global ; effectif = global OU compte
	RequestedAt  time.Time        `json:"requestedAt,omitzero"`
	Message      string           `json:"message,omitempty"`
	DecidedAt    time.Time        `json:"decidedAt,omitzero"`
	DecidedBy    string           `json:"decidedBy,omitempty"`
	Reason       string           `json:"reason,omitempty"`
	UpdatedAt    time.Time        `json:"updatedAt,omitzero"`
	History      []AccountHistory `json:"history,omitempty"`
	Managed      string           `json:"managed,omitempty"` // helm | local : entrée de limites seulement, état et rôle ignorés
}

// Known : le compte a un état (une entrée « managed » sans état équivaut à un compte inconnu).
func (e AccountEntry) Known() bool { return e.Managed == "" && e.State != "" }

type registryFile struct {
	Version  int                     `json:"version"`
	Accounts map[string]AccountEntry `json:"accounts"`
}

// AccountRegistry : accès au registre (cache, verrou, garde-fous). Une instance par serveur.
type AccountRegistry struct {
	conf AuthConf
	now  func() time.Time

	// OnChange : état ou rôle d'un compte modifié (par une écriture du launcher ou par un changement du fichier) — le
	// serveur relâche l'instance de l'identité et ferme ses flux (revokeIdentity). Appelé hors de tout verrou.
	OnChange func(uid string)
	// OnUnreadable : registre illisible (cause courte), au plus une fois par minute.
	OnUnreadable func(cause string)
	// OnLogin : login d'une identité renommé (ancien, nouveau).
	OnLogin func(uid, oldLogin, newLogin string)

	mu         sync.Mutex
	cachePath  string
	cache      *registryFile
	cacheErr   error
	cacheSig   string
	checkedAt  time.Time
	warnedAt   time.Time
	pendingEvt []string
}

// NewAccountRegistry : registre du dossier de configuration courant ; conf porte les listes Helm et le compte local.
func NewAccountRegistry(conf AuthConf) *AccountRegistry {
	return &AccountRegistry{conf: conf, now: time.Now}
}

// RegistryPath : <config>/users/registry.json.
func RegistryPath() string { return filepath.Join(UsersDir(), registryFileName) }

// ---- lecture ----

// fileSigStat : taille, date et mode (un chmod ne change ni la taille ni la date : il doit invalider le cache).
func fileSigStat(st os.FileInfo) string {
	return fmt.Sprintf("%d/%d/%o", st.Size(), st.ModTime().UnixNano(), uint32(st.Mode()))
}

// readRegistryFile : lit et valide le fichier. Absent : registre vide, sig "absent". Illisible : ErrRegistryUnreadable
// (erreur enveloppée, cause courte).
func readRegistryFile(path string) (*registryFile, []byte, string, error) {
	empty := &registryFile{Version: registryVersion, Accounts: map[string]AccountEntry{}}
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil, "absent", nil
	}
	if err != nil {
		return nil, nil, "", fmt.Errorf("%w : %v", ErrRegistryUnreadable, shortErr(err))
	}
	sig := fileSigStat(st)
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		return nil, nil, sig, fmt.Errorf("%w : lien symbolique", ErrRegistryUnreadable)
	case !st.Mode().IsRegular():
		return nil, nil, sig, fmt.Errorf("%w : fichier non ordinaire", ErrRegistryUnreadable)
	case runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0:
		return nil, nil, sig, fmt.Errorf("%w : droits trop larges (%04o)", ErrRegistryUnreadable, st.Mode().Perm())
	case st.Size() > registryMaxSize:
		return nil, nil, sig, fmt.Errorf("%w : plus de 4 Mio", ErrRegistryUnreadable)
	}
	b, err := readFileRetry(path)
	if err != nil {
		return nil, nil, sig, fmt.Errorf("%w : %v", ErrRegistryUnreadable, shortErr(err))
	}
	var f registryFile
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&f); err != nil {
		return nil, nil, sig, fmt.Errorf("%w : JSON invalide", ErrRegistryUnreadable)
	}
	if f.Version != registryVersion {
		return nil, nil, sig, fmt.Errorf("%w : version %d inconnue", ErrRegistryUnreadable, f.Version)
	}
	if f.Accounts == nil {
		f.Accounts = map[string]AccountEntry{}
	}
	return &f, b, sig, nil
}

func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	return s
}

// load : registre en cache (relu quand la taille ou la date change, contrôlées au plus toutes les 2 s). r.mu tenu.
func (r *AccountRegistry) load() (*registryFile, error) {
	p := RegistryPath()
	now := r.now()
	if r.cachePath == p && r.cacheSig != "" && now.Sub(r.checkedAt) < registryStatEvery {
		return r.cache, r.cacheErr
	}
	sig := "absent"
	if st, err := os.Lstat(p); err == nil {
		sig = fileSigStat(st)
	}
	if r.cachePath == p && r.cacheSig == sig && r.cacheSig != "" {
		r.checkedAt = now
		return r.cache, r.cacheErr
	}
	f, _, sig2, err := readRegistryFile(p)
	r.setCache(p, f, err, sig2, now)
	return r.cache, r.cacheErr
}

// setCache : remplace le cache ; mémorise les changements d'état ou de rôle à signaler (r.mu tenu).
func (r *AccountRegistry) setCache(p string, f *registryFile, err error, sig string, now time.Time) {
	if r.cachePath == p && r.cache != nil && f != nil {
		for uid, na := range f.Accounts {
			oa, ok := r.cache.Accounts[uid]
			if !ok || oa.State != na.State || oa.Role != na.Role || oa.Managed != na.Managed {
				r.pendingEvt = append(r.pendingEvt, uid)
			}
		}
		for uid := range r.cache.Accounts {
			if _, ok := f.Accounts[uid]; !ok {
				r.pendingEvt = append(r.pendingEvt, uid)
			}
		}
	} else if r.cachePath == p && r.cache != nil && err != nil {
		for uid := range r.cache.Accounts { // devenu illisible : plus aucun compte ne passe tant que le registre l'est
			r.pendingEvt = append(r.pendingEvt, uid)
		}
	}
	r.cachePath, r.cache, r.cacheErr, r.cacheSig, r.checkedAt = p, f, err, sig, now
	if sig == "" {
		r.cacheSig = "absent"
	}
	if err != nil && (r.warnedAt.IsZero() || now.Sub(r.warnedAt) >= registryWarnEvery) {
		r.warnedAt = now
		r.pendingEvt = append(r.pendingEvt, "\x00"+shortErr(err))
	}
}

// flush : signale hors verrou les changements mémorisés.
func (r *AccountRegistry) flush() {
	r.mu.Lock()
	evt := r.pendingEvt
	r.pendingEvt = nil
	onChange, onUnr := r.OnChange, r.OnUnreadable
	r.mu.Unlock()
	seen := map[string]bool{}
	for _, e := range evt {
		if strings.HasPrefix(e, "\x00") {
			if onUnr != nil {
				onUnr(e[1:])
			}
			continue
		}
		if !seen[e] && onChange != nil {
			seen[e] = true
			onChange(e)
		}
	}
}

// Err : le registre est illisible ? (nil sinon).
func (r *AccountRegistry) Err() error {
	r.mu.Lock()
	_, err := r.load()
	r.mu.Unlock()
	r.flush()
	return err
}

// Lookup : l'entrée de l'identité (copie). ok faux : aucune entrée.
func (r *AccountRegistry) Lookup(uid string) (AccountEntry, bool, error) {
	r.mu.Lock()
	f, err := r.load()
	var e AccountEntry
	var ok bool
	if err == nil {
		e, ok = f.Accounts[uid]
		e = cloneEntry(e)
	}
	r.mu.Unlock()
	r.flush()
	return e, ok, err
}

// Snapshot : copie des comptes du registre.
func (r *AccountRegistry) Snapshot() (map[string]AccountEntry, error) {
	r.mu.Lock()
	f, err := r.load()
	var out map[string]AccountEntry
	if err == nil {
		out = make(map[string]AccountEntry, len(f.Accounts))
		for k, v := range f.Accounts {
			out[k] = cloneEntry(v)
		}
	}
	r.mu.Unlock()
	r.flush()
	return out, err
}

func cloneEntry(e AccountEntry) AccountEntry {
	e.History = append([]AccountHistory(nil), e.History...)
	if e.Limits.MaxProjects != nil {
		v := *e.Limits.MaxProjects
		e.Limits.MaxProjects = &v
	}
	if e.AllowPrivate != nil {
		v := *e.AllowPrivate
		e.AllowPrivate = &v
	}
	if e.Limits.MaxRunning != nil {
		v := *e.Limits.MaxRunning
		e.Limits.MaxRunning = &v
	}
	return e
}

// ---- décision par requête (accounts.md §4, étape 4) ----

// AccountVerdict : décision du registre pour une identité non listée.
type AccountVerdict struct {
	Role  string // admin | user si le compte est actif ; "" sinon
	State string // état du compte (unknown, pending, active, suspended, rejected, revoked)
}

// Decide : décision pour l'identité uid (login courant). Registre illisible : erreur (refus fermé, l'appelant répond 503).
// Un compte actif dont le login a changé est mis à jour (audit « account.login » par OnLogin).
func (r *AccountRegistry) Decide(uid, login string) (AccountVerdict, error) {
	e, ok, err := r.Lookup(uid)
	if err != nil {
		return AccountVerdict{State: AccountUnknown}, err
	}
	if !ok || !e.Known() {
		return AccountVerdict{State: AccountUnknown}, nil
	}
	if login = strings.ToLower(login); login != "" && e.Login != login {
		r.observeLogin(uid, login)
	}
	if e.State != AccountActive {
		return AccountVerdict{State: e.State}, nil
	}
	role := e.Role
	if role != RoleAdmin {
		role = RoleUser
	}
	return AccountVerdict{Role: role, State: e.State}, nil
}

func (r *AccountRegistry) observeLogin(uid, login string) {
	var old string
	err := r.update(func(f *registryFile) error {
		e, ok := f.Accounts[uid]
		if !ok || e.Login == login {
			return errNoWrite
		}
		old, e.Login = e.Login, login
		f.Accounts[uid] = e
		return nil
	})
	if err == nil && r.OnLogin != nil {
		r.OnLogin(uid, old, login)
	}
}

// ---- écriture ----

var errNoWrite = errors.New("aucune écriture")

// update : lit le fichier sous verrou, applique fn, écrit (.bak puis remplacement atomique), met le cache à jour.
// fn rend errNoWrite pour n'écrire rien (succès) ; toute autre erreur annule.
func (r *AccountRegistry) update(fn func(f *registryFile) error) error {
	p := RegistryPath()
	if err := os.MkdirAll(UsersDir(), 0o700); err != nil {
		return acctErr(AcctErrRegistry, "registre des comptes : %v", shortErr(err))
	}
	werr := WithFileLock(p, func() error {
		f, old, _, err := readRegistryFile(p)
		if err != nil {
			return acctErr(AcctErrRegistry, "%v", err)
		}
		before := make(map[string]AccountEntry, len(f.Accounts))
		for k, v := range f.Accounts {
			before[k] = v
		}
		if err := fn(f); err != nil {
			return err
		}
		var evt []string
		for uid, na := range f.Accounts {
			if oa, ok := before[uid]; !ok || oa.State != na.State || oa.Role != na.Role {
				evt = append(evt, uid)
			}
		}
		for uid := range before {
			if _, ok := f.Accounts[uid]; !ok {
				evt = append(evt, uid)
			}
		}
		f.Version = registryVersion
		b, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			return acctErr(AcctErrInvalid, "registre des comptes : %v", err)
		}
		if len(b) > registryMaxSize {
			return acctErr(AcctErrInvalid, "registre des comptes : plus de 4 Mio")
		}
		if old != nil {
			if err := WriteFileAtomic(p+".bak", old, 0o600); err != nil {
				return acctErr(AcctErrRegistry, "registre des comptes : copie .bak impossible : %v", shortErr(err))
			}
		}
		if err := WriteFileAtomic(p, b, 0o600); err != nil {
			return acctErr(AcctErrRegistry, "registre des comptes : écriture impossible : %v", shortErr(err))
		}
		r.mu.Lock()
		sig := "absent"
		if st, err := os.Lstat(p); err == nil {
			sig = fileSigStat(st)
		}
		r.setCache(p, f, nil, sig, r.now())
		r.pendingEvt = append(r.pendingEvt, evt...) // après l'écriture réussie seulement
		r.mu.Unlock()
		return nil
	})
	r.flush()
	switch {
	case werr == nil, errors.Is(werr, errNoWrite):
		return nil
	case AccountErrCode(werr) != "":
		return werr
	case errors.Is(werr, ErrLockTimeout):
		return acctErr(AcctErrBusy, "registre des comptes occupé : %v", shortErr(werr))
	}
	return acctErr(AcctErrRegistry, "registre des comptes : %v", shortErr(werr))
}

// cleanText : texte brut du registre — caractères de contrôle retirés, espaces normalisés, 280 caractères au plus.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if rs := []rune(s); len(rs) > accountTextMax {
		s = string(rs[:accountTextMax])
	}
	return s
}

func (r *AccountRegistry) record(e *AccountEntry, by, action, reason string) {
	now := r.now().UTC()
	e.UpdatedAt = now
	e.History = append(e.History, AccountHistory{At: now, By: by, Action: action, Reason: reason})
	if n := len(e.History); n > registryHistoryMax {
		e.History = append([]AccountHistory(nil), e.History[n-registryHistoryMax:]...)
	}
}

// helmRole : rôle d'un login des listes Helm (prioritaires), ou "".
func (r *AccountRegistry) helmRole(login string) string {
	l := strings.ToLower(login)
	switch {
	case r.conf.Admins[l]:
		return RoleAdmin
	case r.conf.Users[l]:
		return RoleUser
	}
	return ""
}

// loginOf : login connu d'une identité (entrée du registre, sinon index des logins).
func loginOf(uid string, e AccountEntry) string {
	if e.Login != "" {
		return e.Login
	}
	for l, u := range UserIndexLogins() {
		if u == uid {
			return l
		}
	}
	return ""
}

// managedKind : "local", "helm" ou "" pour l'identité uid.
func (r *AccountRegistry) managedKind(uid string, e AccountEntry) string {
	if uid == LocalAdminID {
		return managedLocal
	}
	if r.helmRole(loginOf(uid, e)) != "" {
		return managedHelm
	}
	return ""
}

// ManagedKind : « helm-admin », « helm-user », « local » ou "" (compte du registre) — marque affichée à l'admin.
func (r *AccountRegistry) ManagedKind(uid, login string) string {
	if uid == LocalAdminID {
		return managedLocal
	}
	if login == "" {
		e, _, _ := r.Lookup(uid)
		login = loginOf(uid, e)
	}
	switch r.helmRole(login) {
	case RoleAdmin:
		return "helm-admin"
	case RoleUser:
		return "helm-user"
	}
	return ""
}

// otherAdmins : administrateurs effectifs hors uid (listes Helm, compte local, comptes actifs de rôle admin du registre).
func (r *AccountRegistry) otherAdmins(f *registryFile, uid string) int {
	n := len(r.conf.Admins)
	if r.conf.LocalEnabled() {
		n++
	}
	for id, e := range f.Accounts {
		if id != uid && e.Known() && e.State == AccountActive && e.Role == RoleAdmin {
			n++
		}
	}
	return n
}

// guard : garde-fous communs aux changements d'état et de rôle. self : acteur = cible. Les comptes Helm ne changent ni état ni rôle.
func (r *AccountRegistry) guard(f *registryFile, by, uid string) (AccountEntry, error) {
	if by != "" && by == uid {
		return AccountEntry{}, acctErr(AcctErrSelf, "aucun changement d'état ni de rôle sur sa propre identité")
	}
	e, ok := f.Accounts[uid]
	if r.managedKind(uid, e) != "" {
		return AccountEntry{}, acctErr(AcctErrHelm, "compte géré par la configuration (listes Helm ou compte local) : état et rôle non modifiables")
	}
	if !ok || !e.Known() {
		return AccountEntry{}, acctErr(AcctErrUnknown, "compte inconnu")
	}
	return e, nil
}

func validRole(role string) bool { return role == RoleUser || role == RoleAdmin }

func validLimit(p *int) bool { return p == nil || (*p >= 1 && *p <= accountLimitMax) }

func (l AccountLimits) valid() bool { return validLimit(l.MaxProjects) && validLimit(l.MaxRunning) }

// Request : dépose une demande (inconnu → pending). Compte déjà connu : rien ne change, l'entrée est rendue. maxPending
// atteint : AcctErrClosed. Compte des listes Helm ou compte local : AcctErrHelm.
func (r *AccountRegistry) Request(uid, login, message string, maxPending int) (AccountEntry, error) {
	login = strings.ToLower(login)
	var out AccountEntry
	err := r.update(func(f *registryFile) error {
		e := f.Accounts[uid]
		if r.managedKind(uid, AccountEntry{Login: login}) != "" {
			return acctErr(AcctErrHelm, "compte géré par la configuration")
		}
		if e.Known() {
			out = cloneEntry(e)
			return errNoWrite
		}
		if maxPending > 0 {
			n := 0
			for _, a := range f.Accounts {
				if a.Known() && a.State == AccountPending {
					n++
				}
			}
			if n >= maxPending {
				return acctErr(AcctErrClosed, "demandes fermées : trop de demandes en attente")
			}
		}
		now := r.now().UTC()
		e.Managed, e.Login, e.State, e.Role = "", login, AccountPending, ""
		e.Limits, e.AllowPrivate = AccountLimits{}, nil // nouvelle demande : jamais les limites ni l'option d'une ancienne entrée « managed » (octroi périmé, #387)
		e.Message, e.Reason, e.DecidedBy, e.DecidedAt = cleanText(message), "", "", time.Time{}
		e.RequestedAt = now
		r.record(&e, uid, "request", "")
		f.Accounts[uid] = e
		out = cloneEntry(e)
		return nil
	})
	return out, err
}

// Decide accepte ou refuse une demande en attente. Acceptation : rôle (user par défaut) et limites facultatives.
func (r *AccountRegistry) DecideRequest(by, uid string, accept bool, role string, limits *AccountLimits, reason string) (AccountEntry, error) {
	if accept && role == "" {
		role = RoleUser
	}
	if accept && !validRole(role) || limits != nil && !limits.valid() {
		return AccountEntry{}, acctErr(AcctErrInvalid, "rôle ou limites invalides")
	}
	var out AccountEntry
	err := r.update(func(f *registryFile) error {
		e, err := r.guard(f, by, uid)
		if err != nil {
			return err
		}
		if e.State != AccountPending {
			return acctErr(AcctErrTransition, "transition refusée : le compte n'est pas en attente (%s)", e.State)
		}
		e.DecidedAt, e.DecidedBy, e.Reason = r.now().UTC(), by, cleanText(reason)
		if accept {
			e.State, e.Role = AccountActive, role
			if limits != nil {
				e.Limits = *limits
			}
			r.record(&e, by, "accept", e.Reason)
		} else {
			e.State, e.Role = AccountRejected, ""
			r.record(&e, by, "reject", e.Reason)
		}
		f.Accounts[uid] = e
		out = cloneEntry(e)
		return nil
	})
	return out, err
}

// SetRole : change le rôle d'un compte actif.
func (r *AccountRegistry) SetRole(by, uid, role string) (AccountEntry, error) {
	if !validRole(role) {
		return AccountEntry{}, acctErr(AcctErrInvalid, "rôle invalide")
	}
	var out AccountEntry
	err := r.update(func(f *registryFile) error {
		e, err := r.guard(f, by, uid)
		if err != nil {
			return err
		}
		if e.State != AccountActive {
			return acctErr(AcctErrTransition, "transition refusée : le compte n'est pas actif (%s)", e.State)
		}
		if e.Role == role {
			out = cloneEntry(e)
			return errNoWrite
		}
		if e.Role == RoleAdmin && r.otherAdmins(f, uid) == 0 {
			return acctErr(AcctErrLastAdmin, "dernier administrateur : au moins un administrateur doit rester")
		}
		e.Role = role
		r.record(&e, by, "role", role)
		f.Accounts[uid] = e
		out = cloneEntry(e)
		return nil
	})
	return out, err
}

// SetState : suspend (active → suspended) ou réactive (suspended → active).
func (r *AccountRegistry) SetState(by, uid, state, reason string) (AccountEntry, error) {
	if state != AccountSuspended && state != AccountActive {
		return AccountEntry{}, acctErr(AcctErrInvalid, "état invalide")
	}
	var out AccountEntry
	err := r.update(func(f *registryFile) error {
		e, err := r.guard(f, by, uid)
		if err != nil {
			return err
		}
		from := AccountActive
		action := "suspend"
		if state == AccountActive {
			from, action = AccountSuspended, "reactivate"
		}
		if e.State != from {
			return acctErr(AcctErrTransition, "transition refusée : %s → %s", e.State, state)
		}
		if state == AccountSuspended && e.Role == RoleAdmin && r.otherAdmins(f, uid) == 0 {
			return acctErr(AcctErrLastAdmin, "dernier administrateur : au moins un administrateur doit rester")
		}
		e.State = state
		e.DecidedAt, e.DecidedBy, e.Reason = r.now().UTC(), by, cleanText(reason)
		r.record(&e, by, action, e.Reason)
		f.Accounts[uid] = e
		out = cloneEntry(e)
		return nil
	})
	return out, err
}

// Revoke : révoque l'accès d'un compte actif ou suspendu (trace conservée ; projets et données restent).
func (r *AccountRegistry) Revoke(by, uid, reason string) (AccountEntry, error) {
	var out AccountEntry
	err := r.update(func(f *registryFile) error {
		e, err := r.guard(f, by, uid)
		if err != nil {
			return err
		}
		if e.State != AccountActive && e.State != AccountSuspended {
			return acctErr(AcctErrTransition, "transition refusée : %s → %s", e.State, AccountRevoked)
		}
		if e.State == AccountActive && e.Role == RoleAdmin && r.otherAdmins(f, uid) == 0 {
			return acctErr(AcctErrLastAdmin, "dernier administrateur : au moins un administrateur doit rester")
		}
		e.State = AccountRevoked
		e.DecidedAt, e.DecidedBy, e.Reason = r.now().UTC(), by, cleanText(reason)
		r.record(&e, by, "revoke", e.Reason)
		f.Accounts[uid] = e
		out = cloneEntry(e)
		return nil
	})
	return out, err
}

// Forget : efface la trace d'un compte refusé ou révoqué (le login peut refaire une demande).
func (r *AccountRegistry) Forget(by, uid string) error {
	return r.update(func(f *registryFile) error {
		e, err := r.guard(f, by, uid)
		if err != nil {
			return err
		}
		if e.State != AccountRejected && e.State != AccountRevoked {
			return acctErr(AcctErrTransition, "transition refusée : %s → inconnu", e.State)
		}
		delete(f.Accounts, uid)
		return nil
	})
}

// LimitPatch : changement d'une limite. Set faux : inchangée ; Set vrai et Val nil : retour au défaut global.
type LimitPatch struct {
	Set bool
	Val *int
}

// SetLimits : règle les limites d'un compte (admis pour les comptes Helm, local-admin et soi-même ; jamais l'état ni le rôle).
func (r *AccountRegistry) SetLimits(uid string, maxProjects, maxRunning LimitPatch) (AccountEntry, error) {
	if !validLimit(maxProjects.Val) || !validLimit(maxRunning.Val) {
		return AccountEntry{}, acctErr(AcctErrInvalid, "limite invalide (1 à %d)", accountLimitMax)
	}
	var out AccountEntry
	err := r.update(func(f *registryFile) error {
		e, ok := f.Accounts[uid]
		kind := r.managedKind(uid, e)
		if kind == "" && (!ok || !e.Known()) {
			return acctErr(AcctErrUnknown, "compte inconnu")
		}
		if !ok && kind != "" {
			e = AccountEntry{Managed: kind}
			if kind == managedHelm {
				e.Login = loginOf(uid, e)
			}
		}
		if kind != "" && e.Managed == "" && !e.Known() {
			e.Managed = kind
		}
		if maxProjects.Set {
			e.Limits.MaxProjects = maxProjects.Val
		}
		if maxRunning.Set {
			e.Limits.MaxRunning = maxRunning.Val
		}
		if e.Managed != "" && e.Limits == (AccountLimits{}) && e.AllowPrivate == nil { // entrée de limites vide : retirée
			delete(f.Accounts, uid)
		} else {
			r.record(&e, "", "limits", "")
			f.Accounts[uid] = e
		}
		out = cloneEntry(e)
		return nil
	})
	return out, err
}

// SetAllowPrivate : règle l'option « réseaux privés autorisés » d'un compte (#387). Même périmètre que SetLimits (jamais l'état ni le rôle). Rend l'ancienne valeur (nil = suivait le global).
func (r *AccountRegistry) SetAllowPrivate(uid string, v *bool) (old *bool, out AccountEntry, err error) {
	err = r.update(func(f *registryFile) error {
		e, ok := f.Accounts[uid]
		kind := r.managedKind(uid, e)
		if kind == "" && (!ok || !e.Known()) {
			return acctErr(AcctErrUnknown, "compte inconnu")
		}
		if !ok && kind != "" {
			e = AccountEntry{Managed: kind}
			if kind == managedHelm {
				e.Login = loginOf(uid, e)
			}
		}
		if kind != "" && e.Managed == "" && !e.Known() {
			e.Managed = kind
		}
		old = e.AllowPrivate
		e.AllowPrivate = v
		if e.Managed != "" && e.Limits == (AccountLimits{}) && e.AllowPrivate == nil {
			delete(f.Accounts, uid)
		} else {
			r.record(&e, "", "allowPrivate", "")
			f.Accounts[uid] = e
		}
		out = cloneEntry(e)
		return nil
	})
	return old, out, err
}

// AllowPrivateOf : option du compte (faux si inconnu ou registre illisible : échec fermé).
func (r *AccountRegistry) AllowPrivateOf(uid string) bool {
	e, ok, err := r.Lookup(uid)
	return err == nil && ok && e.AllowPrivate != nil && *e.AllowPrivate
}

// PendingCount : demandes en attente.
func (r *AccountRegistry) PendingCount() int {
	m, err := r.Snapshot()
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range m {
		if e.Known() && e.State == AccountPending {
			n++
		}
	}
	return n
}

// SortedIDs : identités du registre, triées (rendu stable).
func SortedIDs(m map[string]AccountEntry) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// SetRegistryStatEveryForTest : période de contrôle du fichier (tests : 0 = à chaque lecture) ; rend la restauration.
func SetRegistryStatEveryForTest(d time.Duration) func() {
	old := registryStatEvery
	registryStatEvery = d
	return func() { registryStatEvery = old }
}

// Réglages d'inscription (chart auth.registration.*, contracts/launcher-env.md v8.1.0).
const (
	AuthRegistrationVar = "CL_AUTH_REGISTRATION"
	AuthMaxPendingVar   = "CL_AUTH_MAX_PENDING"
	UsersMaxRunningVar  = "CL_USERS_MAX_RUNNING_PROJECTS"
)

// RegistrationOpen : l'inscription est ouverte (CL_AUTH_REGISTRATION=1) ; lu à chaque appel.
func RegistrationOpen() bool { return strings.TrimSpace(os.Getenv(AuthRegistrationVar)) == "1" }

// MaxPending : plafond de demandes en attente (défaut 20, 1 à 1000).
func MaxPending() int { return envInt(AuthMaxPendingVar, 20, 1, 1000) }

// UserMaxRunning : défaut global des projets en marche par compte (défaut 5, 1 à 1000).
func UserMaxRunning() int { return envInt(UsersMaxRunningVar, 5, 1, 1000) }

// LocalAdminEnabled : le compte local admin@local est admis sur au moins un hôte.
func (r *AccountRegistry) LocalAdminEnabled() bool { return r.conf.LocalEnabled() }

// HelmLogins : logins des listes Helm (admins puis users) avec leur rôle, triés.
func (r *AccountRegistry) HelmLogins() map[string]string {
	out := map[string]string{}
	for l := range r.conf.Users {
		out[l] = RoleUser
	}
	for l := range r.conf.Admins {
		out[l] = RoleAdmin
	}
	return out
}
