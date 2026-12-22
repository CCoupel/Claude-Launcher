package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Droits des conteneurs de projets (#436, contracts/container-security.md) : profil (capacités en liste blanche, seccomp, AppArmor)
// posé par l'administrateur — défaut global et surcharge par identité, qui s'ajoute au défaut (union). Jamais `privileged`.

// Valeurs admises pour seccomp et apparmor.
const (
	SecRuntimeDefault = "RuntimeDefault"
	SecUnconfined     = "Unconfined"
)

// Niveaux PodSecurity requis par un profil.
const (
	PSABaseline   = "baseline"
	PSAPrivileged = "privileged"
)

// secBaseCaps : les cinq capacités du bootstrap, toujours posées (jamais retirées par un profil).
var secBaseCaps = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETUID", "SETGID"}

// SecBaseCaps : copie des capacités de la base.
func SecBaseCaps() []string { return append([]string(nil), secBaseCaps...) }

// secAllowedCaps : liste blanche fermée (contrat §2) ; la valeur dit si la PSA « baseline » admet la capacité.
var secAllowedCaps = map[string]bool{
	"SYS_ADMIN": false, "SYS_CHROOT": true, "SETFCAP": true, "MKNOD": true, "FSETID": true, "KILL": true,
	"NET_BIND_SERVICE": true, "SETPCAP": true, "NET_ADMIN": false, "NET_RAW": false,
}

// SecAllowedCaps : la liste blanche, triée.
func SecAllowedCaps() []string {
	out := make([]string, 0, len(secAllowedCaps))
	for c := range secAllowedCaps {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// SecProfile : profil de droits d'un conteneur de projet (contrat §2).
type SecProfile struct {
	Caps     []string `json:"caps"`
	Seccomp  string   `json:"seccomp"`
	AppArmor string   `json:"apparmor"`
}

// SecBase : le profil de base (comportement de la v8.2.3).
func SecBase() SecProfile {
	return SecProfile{Caps: []string{}, Seccomp: SecRuntimeDefault, AppArmor: SecRuntimeDefault}
}

// SecPreset : préréglage (commodité d'interface, jamais stocké).
type SecPreset struct {
	ID      string     `json:"id"`
	Label   string     `json:"label"`
	Profile SecProfile `json:"profile"`
	PSA     string     `json:"psa"`
}

// SecPresets : base et buildah (contrat §2.2).
func SecPresets() []SecPreset {
	b := SecProfile{Caps: []string{"FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "SETFCAP", "SETPCAP", "SYS_ADMIN", "SYS_CHROOT"}, Seccomp: SecUnconfined, AppArmor: SecUnconfined}
	return []SecPreset{
		{ID: "base", Label: "Base (comportement actuel)", Profile: SecBase(), PSA: PSABaseline},
		{ID: "buildah", Label: "Construction d'images (buildah)", Profile: b, PSA: b.PSA()},
	}
}

// SecPresetID : « base », « buildah » (égalité de profil) ou « custom ».
func SecPresetID(p SecProfile) string {
	f := p.Fingerprint()
	for _, pr := range SecPresets() {
		if pr.Profile.Fingerprint() == f {
			return pr.ID
		}
	}
	return "custom"
}

// SecError : refus nommé d'un profil ou d'une écriture (code : invalid, unknown, conflict, store, busy, mode).
type SecError struct {
	Code  string
	Field string
	Msg   string
}

func (e *SecError) Error() string { return e.Msg }

// Codes d'erreur des méthodes containerSecurity* (contrat §9).
const (
	SecErrInvalid  = "invalid"
	SecErrUnknown  = "unknown"
	SecErrConflict = "conflict"
	SecErrStore    = "store"
	SecErrBusy     = "busy"
	SecErrMode     = "mode"
)

// SecErrCode : code d'une erreur SecError ; "" pour une autre erreur.
func SecErrCode(err error) string {
	var se *SecError
	if errors.As(err, &se) {
		return se.Code
	}
	return ""
}

func secInvalid(field, format string, a ...any) error {
	return &SecError{Code: SecErrInvalid, Field: field, Msg: fmt.Sprintf(format, a...)}
}

// Validate : refus nommés (contrat §2), jamais de correction silencieuse. Un champ vide vaut sa valeur par défaut.
func (p SecProfile) Validate() error {
	seen := map[string]bool{}
	for _, c := range p.Caps {
		switch {
		case c == "":
			return secInvalid("caps", "capacité vide")
		case strings.EqualFold(c, "ALL"):
			return secInvalid("caps", "capacité non admise : %s (ALL est refusé ; admises : %s)", c, strings.Join(SecAllowedCaps(), ", "))
		case strings.HasPrefix(strings.ToUpper(c), "CAP_"):
			return secInvalid("caps", "capacité non admise : %s (sans le préfixe CAP_ ; admises : %s)", c, strings.Join(SecAllowedCaps(), ", "))
		}
		if _, ok := secAllowedCaps[c]; !ok {
			if _, up := secAllowedCaps[strings.ToUpper(c)]; up {
				return secInvalid("caps", "capacité non admise : %s (en majuscules : %s)", c, strings.ToUpper(c))
			}
			return secInvalid("caps", "capacité non admise : %s (admises : %s)", c, strings.Join(SecAllowedCaps(), ", "))
		}
		if seen[c] {
			return secInvalid("caps", "capacité en double : %s", c)
		}
		seen[c] = true
	}
	for _, f := range []struct{ name, v string }{{"seccomp", p.Seccomp}, {"apparmor", p.AppArmor}} {
		switch f.v {
		case "", SecRuntimeDefault, SecUnconfined:
		default:
			if strings.HasPrefix(f.v, "Localhost") || strings.Contains(f.v, "/") {
				return secInvalid(f.name, "%s : profil de fichier (Localhost) non admis ; admis : %s, %s", f.name, SecRuntimeDefault, SecUnconfined)
			}
			return secInvalid(f.name, "%s : valeur non admise : %s (admises : %s, %s)", f.name, f.v, SecRuntimeDefault, SecUnconfined)
		}
	}
	return nil
}

// Canon : profil complet — capacités triées sans doublon (jamais nil), valeurs par défaut posées.
func (p SecProfile) Canon() SecProfile {
	out := SecProfile{Caps: append([]string{}, p.Caps...), Seccomp: p.Seccomp, AppArmor: p.AppArmor}
	sort.Strings(out.Caps)
	j := 0
	for i, c := range out.Caps {
		if i == 0 || c != out.Caps[j-1] {
			out.Caps[j] = c
			j++
		}
	}
	out.Caps = out.Caps[:j]
	if out.Seccomp == "" {
		out.Seccomp = SecRuntimeDefault
	}
	if out.AppArmor == "" {
		out.AppArmor = SecRuntimeDefault
	}
	return out
}

// Canonical : forme canonique du contrat §2.3 (« caps=a,b;seccomp=X;apparmor=Y »).
func (p SecProfile) Canonical() string {
	c := p.Canon()
	return "caps=" + strings.Join(c.Caps, ",") + ";seccomp=" + c.Seccomp + ";apparmor=" + c.AppArmor
}

// Fingerprint : empreinte cl.sec — 12 premiers caractères hexadécimaux du SHA-256 de la forme canonique.
func (p SecProfile) Fingerprint() string {
	h := sha256.Sum256([]byte(p.Canonical()))
	return hex.EncodeToString(h[:])[:12]
}

// IsBase : le profil ne donne rien de plus que la base.
func (p SecProfile) IsBase() bool {
	c := p.Canon()
	return len(c.Caps) == 0 && c.Seccomp == SecRuntimeDefault && c.AppArmor == SecRuntimeDefault
}

// PSA : niveau PodSecurity requis (contrat §2.3).
func (p SecProfile) PSA() string {
	c := p.Canon()
	if c.Seccomp != SecRuntimeDefault || c.AppArmor != SecRuntimeDefault {
		return PSAPrivileged
	}
	for _, x := range c.Caps {
		if !secAllowedCaps[x] {
			return PSAPrivileged
		}
	}
	return PSABaseline
}

// SecUnion : union champ par champ (contrat §4) : capacités réunies, Unconfined l'emporte.
func SecUnion(a, b SecProfile) SecProfile {
	out := SecProfile{Caps: append(append([]string{}, a.Caps...), b.Caps...), Seccomp: SecRuntimeDefault, AppArmor: SecRuntimeDefault}
	if a.Seccomp == SecUnconfined || b.Seccomp == SecUnconfined {
		out.Seccomp = SecUnconfined
	}
	if a.AppArmor == SecUnconfined || b.AppArmor == SecUnconfined {
		out.AppArmor = SecUnconfined
	}
	return out.Canon()
}

// AllCaps : les cinq de la base puis celles du profil (ordre canonique).
func (p SecProfile) AllCaps() []string {
	return append(SecBaseCaps(), p.Canon().Caps...)
}

// Label : libellé court pour l'interface et les messages (« Base », « Construction d'images (buildah) », « personnalisé : … »).
func (p SecProfile) Label() string {
	switch SecPresetID(p) {
	case "base":
		return "Base"
	case "buildah":
		return "Construction d'images (buildah)"
	}
	c := p.Canon()
	parts := append([]string{}, c.Caps...)
	if c.Seccomp == SecUnconfined {
		parts = append(parts, "seccomp Unconfined")
	}
	if c.AppArmor == SecUnconfined {
		parts = append(parts, "AppArmor Unconfined")
	}
	return "personnalisé : " + strings.Join(parts, ", ")
}

// DecodeSecProfile : décodage strict d'un profil (clé inconnue refusée, casse exacte) puis validation. meta : le décodage admet aussi
// updatedAt et updatedBy (entrées du fichier).
func decodeSecProfile(raw []byte, meta bool) (SecProfile, secMeta, error) {
	var m map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&m); err != nil || m == nil {
		return SecProfile{}, secMeta{}, secInvalid("", "profil illisible")
	}
	var p SecProfile
	var mt secMeta
	for k, v := range m {
		var err error
		switch {
		case k == "caps":
			if string(bytes.TrimSpace(v)) == "null" {
				p.Caps = []string{}
			} else {
				err = json.Unmarshal(v, &p.Caps)
			}
		case k == "seccomp":
			err = json.Unmarshal(v, &p.Seccomp)
		case k == "apparmor":
			err = json.Unmarshal(v, &p.AppArmor)
		case meta && k == "updatedAt":
			err = json.Unmarshal(v, &mt.UpdatedAt)
		case meta && k == "updatedBy":
			err = json.Unmarshal(v, &mt.UpdatedBy)
		default:
			return SecProfile{}, secMeta{}, secInvalid(k, "clé inconnue : %s", k)
		}
		if err != nil {
			return SecProfile{}, secMeta{}, secInvalid(k, "%s : type invalide", k)
		}
	}
	if err := p.Validate(); err != nil {
		return SecProfile{}, secMeta{}, err
	}
	return p.Canon(), mt, nil
}

// DecodeSecProfile : profil reçu d'une méthode (clés caps, seccomp, apparmor seulement).
func DecodeSecProfile(raw []byte) (SecProfile, error) {
	p, _, err := decodeSecProfile(raw, false)
	return p, err
}

// ── stockage : <config>/container-security.json (contrat §3) ───────────────────────────────

const (
	secFileName     = "container-security.json"
	secFileVersion  = 1
	secMaxFileBytes = 64 << 10
)

type secMeta struct {
	UpdatedAt string `json:"updatedAt,omitempty"`
	UpdatedBy string `json:"updatedBy,omitempty"`
}

// SecEntry : un profil stocké avec son horodatage et son auteur.
type SecEntry struct {
	SecProfile
	secMeta
}

func (e SecEntry) MarshalJSON() ([]byte, error) {
	c := e.SecProfile.Canon()
	return json.Marshal(struct {
		Caps     []string `json:"caps"`
		Seccomp  string   `json:"seccomp"`
		AppArmor string   `json:"apparmor"`
		secMeta
	}{c.Caps, c.Seccomp, c.AppArmor, e.secMeta})
}

type secStoreFile struct {
	Version    int                 `json:"version"`
	Rev        int                 `json:"rev"`
	Default    SecEntry            `json:"default"`
	Identities map[string]SecEntry `json:"identities"`
}

// SecState : contenu lu du fichier (absent : base, rev 0).
type SecState struct {
	Rev        int
	Default    SecEntry
	Identities map[string]SecEntry
	Err        error // non nil : fichier illisible, tout est à la base
}

var secIDRE = regexp.MustCompile(`^(github-[0-9]{1,19}|local-[A-Za-z0-9._-]{1,64})$`)

// SecIdentityOK : forme d'une identité (v8-regle-unique §1.1).
func SecIdentityOK(id string) bool { return secIDRE.MatchString(id) }

// ContainerSecurityPath : le fichier d'état.
func ContainerSecurityPath() string { return filepath.Join(Ng2ConfigDir(), secFileName) }

func baseState() SecState {
	return SecState{Default: SecEntry{SecProfile: SecBase()}, Identities: map[string]SecEntry{}}
}

func secUnreadable(format string, a ...any) error {
	return &SecError{Code: SecErrStore, Msg: "droits des conteneurs illisibles : " + fmt.Sprintf(format, a...)}
}

// parseSecFile : valide le contenu (JSON strict, version, valeurs en liste blanche, identités bien formées).
func parseSecFile(b []byte) (SecState, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil || top == nil {
		return SecState{}, secUnreadable("JSON invalide")
	}
	st := baseState()
	for k, v := range top {
		switch k {
		case "version":
			var n int
			if json.Unmarshal(v, &n) != nil || n != secFileVersion {
				return SecState{}, secUnreadable("version inconnue")
			}
		case "rev":
			if json.Unmarshal(v, &st.Rev) != nil || st.Rev < 0 {
				return SecState{}, secUnreadable("rev invalide")
			}
		case "default":
			p, mt, err := decodeSecProfile(v, true)
			if err != nil {
				return SecState{}, secUnreadable("défaut : %v", err)
			}
			st.Default = SecEntry{SecProfile: p, secMeta: mt}
		case "identities":
			var ids map[string]json.RawMessage
			if json.Unmarshal(v, &ids) != nil {
				return SecState{}, secUnreadable("identities invalide")
			}
			for id, raw := range ids {
				if !secIDRE.MatchString(id) {
					return SecState{}, secUnreadable("identité mal formée")
				}
				p, mt, err := decodeSecProfile(raw, true)
				if err != nil {
					return SecState{}, secUnreadable("%s : %v", id, err)
				}
				st.Identities[id] = SecEntry{SecProfile: p, secMeta: mt}
			}
		default:
			return SecState{}, secUnreadable("clé inconnue : %s", k)
		}
	}
	if _, ok := top["version"]; !ok {
		return SecState{}, secUnreadable("version absente")
	}
	return st, nil
}

// readSecFile : lecture du fichier sur le disque. Absent : base. Illisible (lien symbolique, droits plus larges que 0600, taille, contenu) : erreur.
func readSecFile(path string) (SecState, string, error) {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return baseState(), "absent", nil
	}
	if err != nil {
		return baseState(), "", secUnreadable("lecture impossible")
	}
	sig := fileSigStat(st)
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		return baseState(), sig, secUnreadable("lien symbolique refusé")
	case !st.Mode().IsRegular():
		return baseState(), sig, secUnreadable("fichier irrégulier")
	case runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0:
		return baseState(), sig, secUnreadable("droits trop larges (%04o)", st.Mode().Perm())
	case st.Size() > secMaxFileBytes:
		return baseState(), sig, secUnreadable("fichier trop gros")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return baseState(), sig, secUnreadable("lecture impossible")
	}
	state, perr := parseSecFile(b)
	if perr != nil {
		return baseState(), sig, perr
	}
	return state, sig, nil
}

var (
	secMu        sync.Mutex
	secCache     SecState
	secCachePath string
	secCacheSig  string
	secCheckedAt time.Time
	secStatEvery = 2 * time.Second
	secWarnedAt  time.Time
	secAuditFn   func(AuditEntry)
)

// SetContainerSecurityAudit : écrivain des lignes d'audit système (container.security, containersecurity.unreadable).
func SetContainerSecurityAudit(fn func(AuditEntry)) {
	secMu.Lock()
	secAuditFn = fn
	secMu.Unlock()
}

func secAudit(e AuditEntry) {
	secMu.Lock()
	fn := secAuditFn
	secMu.Unlock()
	if fn != nil {
		fn(e)
	}
}

// secInvalidate : le prochain accès relit le fichier.
func secInvalidate() {
	secMu.Lock()
	secCachePath, secCacheSig = "", ""
	secMu.Unlock()
}

// ResetContainerSecurityForTest : oublie le cache (tests).
func ResetContainerSecurityForTest() {
	secMu.Lock()
	secCachePath, secCacheSig, secCheckedAt, secWarnedAt = "", "", time.Time{}, time.Time{}
	secMu.Unlock()
}

// LoadContainerSecurity : état courant (cache invalidé par chaque écriture, relu si date ou taille changent, contrôle au plus toutes les 2 s).
// Fichier illisible : État à la base avec Err (échec fermé vers moins de droits, contrat §3).
func LoadContainerSecurity() SecState {
	p := ContainerSecurityPath()
	secMu.Lock()
	now := time.Now()
	if secCachePath == p && secCacheSig != "" && now.Sub(secCheckedAt) < secStatEvery {
		s := secCache
		secMu.Unlock()
		return s
	}
	sig := "absent"
	if st, err := os.Lstat(p); err == nil {
		sig = fileSigStat(st)
	}
	if secCachePath == p && secCacheSig == sig {
		secCheckedAt = now
		s := secCache
		secMu.Unlock()
		return s
	}
	secMu.Unlock()
	state, sig2, err := readSecFile(p)
	state.Err = err
	secMu.Lock()
	secCache, secCachePath, secCacheSig, secCheckedAt = state, p, sig2, now
	warn := err != nil && now.Sub(secWarnedAt) >= time.Minute
	if warn {
		secWarnedAt = now
	}
	fn := secAuditFn
	secMu.Unlock()
	if warn && fn != nil {
		fn(AuditEntry{User: "plateforme", Method: "containersecurity.unreadable", OK: false, Err: "store", Reason: err.Error()})
	}
	return state
}

// EffectiveSecurity : profil effectif d'une identité — union du défaut et de sa surcharge (contrat §4) ; base si le fichier est illisible.
func EffectiveSecurity(uid string) SecProfile {
	st := LoadContainerSecurity()
	if st.Err != nil {
		return SecBase()
	}
	if o, ok := st.Identities[uid]; ok {
		return SecUnion(st.Default.SecProfile, o.SecProfile)
	}
	return st.Default.SecProfile.Canon()
}

// SecWrite : résultat d'une écriture.
type SecWrite struct {
	Changed  bool
	Rev      int
	From, To string // formes canoniques ; « default » pour une surcharge absente ou retirée
}

func secOverrideEmpty(p SecProfile) bool { return p.IsBase() }

// secMutate : écriture sous verrou — relit le fichier, contrôle rev, applique fn, sauvegarde .bak, écrit atomiquement (0600).
func secMutate(rev int, by string, fn func(st *SecState) (from, to string, changed bool)) (SecWrite, error) {
	path := ContainerSecurityPath()
	var res SecWrite
	err := WithFileLock(path, func() error {
		st, _, rerr := readSecFile(path)
		if rerr != nil {
			return rerr
		}
		if rev != st.Rev {
			return &SecError{Code: SecErrConflict, Msg: "les droits ont changé entre-temps : recharge la page"}
		}
		from, to, changed := fn(&st)
		res = SecWrite{Changed: changed, Rev: st.Rev, From: from, To: to}
		if !changed {
			return nil
		}
		st.Rev++
		res.Rev = st.Rev
		out := secStoreFile{Version: secFileVersion, Rev: st.Rev, Default: st.Default, Identities: st.Identities}
		b, merr := json.MarshalIndent(out, "", "  ")
		if merr != nil || len(b) > secMaxFileBytes {
			return secInvalid("", "fichier trop gros")
		}
		if old, oerr := os.ReadFile(path); oerr == nil {
			if werr := WriteFileAtomic(path+".bak", old, 0o600); werr != nil {
				return &SecError{Code: SecErrStore, Msg: "sauvegarde impossible"}
			}
		}
		if werr := WriteFileAtomic(path, append(b, '\n'), 0o600); werr != nil {
			return &SecError{Code: SecErrStore, Msg: "écriture impossible"}
		}
		return nil
	})
	if err != nil {
		var se *SecError
		if errors.As(err, &se) {
			return SecWrite{}, err
		}
		return SecWrite{}, &SecError{Code: SecErrBusy, Msg: "écriture en cours par un autre launcher : réessaie dans un instant"}
	}
	secInvalidate() // le cache est invalidé par chaque écriture du launcher
	return res, nil
}

func secStamp(by string) secMeta {
	return secMeta{UpdatedAt: time.Now().UTC().Format(time.RFC3339), UpdatedBy: by}
}

// SetContainerSecurityDefault : pose le défaut global. rev : celui lu par l'appelant (conflit sinon). Sans changement : rien n'est écrit.
func SetContainerSecurityDefault(p SecProfile, rev int, by string) (SecWrite, error) {
	if err := p.Validate(); err != nil {
		return SecWrite{}, err
	}
	p = p.Canon()
	return secMutate(rev, by, func(st *SecState) (string, string, bool) {
		from := st.Default.SecProfile.Canonical()
		if st.Default.SecProfile.Fingerprint() == p.Fingerprint() {
			return from, from, false
		}
		st.Default = SecEntry{SecProfile: p, secMeta: secStamp(by)}
		return from, p.Canonical(), true
	})
}

// SetContainerSecurityIdentity : pose (ou retire, p nil ou vide) la surcharge d'une identité — stockée telle que posée (contrat §4).
func SetContainerSecurityIdentity(id string, p *SecProfile, rev int, by string) (SecWrite, error) {
	if !SecIdentityOK(id) {
		return SecWrite{}, secInvalid("id", "identité invalide")
	}
	var np *SecProfile
	if p != nil {
		if err := p.Validate(); err != nil {
			return SecWrite{}, err
		}
		c := p.Canon()
		if !secOverrideEmpty(c) {
			np = &c
		}
	}
	return secMutate(rev, by, func(st *SecState) (string, string, bool) {
		from := "default"
		old, had := st.Identities[id]
		if had {
			from = old.SecProfile.Canonical()
		}
		switch {
		case np == nil && !had:
			return from, "default", false
		case np == nil:
			delete(st.Identities, id)
			return from, "default", true
		case had && old.SecProfile.Fingerprint() == np.Fingerprint():
			return from, from, false
		}
		if st.Identities == nil {
			st.Identities = map[string]SecEntry{}
		}
		st.Identities[id] = SecEntry{SecProfile: *np, secMeta: secStamp(by)}
		return from, np.Canonical(), true
	})
}

// ── injection dans les backends et constructeurs ─────────────────────────────────────────

// secProfile : profil effectif du backend (posé par Identity.LoadBackends) ; base sans injection.
func (b BackendConf) secProfile() SecProfile {
	if b.sec == nil {
		return SecBase()
	}
	return b.sec.Canon()
}

// SecurityProfile : profil effectif du backend.
func (b BackendConf) SecurityProfile() SecProfile { return b.secProfile() }

// applySecurity : pose le profil effectif de l'identité sur le backend (et ses semblables du pool).
func (s Identity) applySecurity(cs []BackendConf) {
	p := EffectiveSecurity(s.ID)
	for i := range cs {
		cs[i].sec = &p
		for j := range cs[i].Mates {
			cs[i].Mates[j].sec = &p
		}
	}
}
