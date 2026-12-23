package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Espace par utilisateur (contracts/user-backends.md §2, #255). Modèle sans agent : le launcher ne garde par utilisateur
// que ses backends et identifiants, ses réglages et une trace minimale des projets vus ; JAMAIS de donnée projet.
//
//	<config>/users/<uid>/        0700 ; <uid> = « github-<id numérique> »
//	├── backends.yaml            backends de l'utilisateur
//	├── vault/                   identifiants (en clair 0600 : décision P14, dette documentée)
//	├── config.json              réglages globaux (affichage, CLAUDE_OPTIONS, choix du jeton GitHub)
//	└── traces.json              projets vus (§5) : seul résidu lié aux projets
//
// L'espace de l'admin est l'espace actuel (config, backends.yaml, coffre de la racine) : aucune migration.

var uidRE = regexp.MustCompile(`^github-[1-9][0-9]{0,18}$`)

// NewIdentity : l'identité « github-<id> » ou « local-<nom> » (contrat v8 §1.1), sans capacité ; tout autre nom est refusé (jamais de « .. » ni de séparateur).
func NewIdentity(id string) (Identity, error) {
	if !ValidIdentity(id) {
		return Identity{}, fmt.Errorf("identité invalide : %q", id)
	}
	k := KindGitHub
	if strings.HasPrefix(id, "local-") {
		k = KindLocal
	}
	return Identity{ID: id, Kind: k}, nil
}

// AdminIdentity : TRANSITOIRE (LOT-1.2) — l'identité par défaut de l'App tant que les projets de l'admin n'ont pas leur instance (tâche 2) : « local-admin » avec les capacités admin.
func AdminIdentity() Identity {
	return Identity{ID: LocalAdminID, Kind: KindLocal, Caps: AdminCaps}
}

// LocalAdminID : identité de admin@local (contrat v8 §1.1).
const LocalAdminID = "local-admin"

// IdentityOf : identité d'un principal du mode proxy (contrat v8 §1.1). admin@local : « local-admin » ; tout autre compte (utilisateur ou admin) : « github-<id> »
// d'après l'identifiant numérique de son login (ResolveUID). Le rôle admin ajoute les capacités admin, jamais une autre pile.
// Erreur : ErrLoginReused, ErrLoginUnresolved.
func IdentityOf(p Principal) (Identity, error) {
	var caps Caps
	if p.Role == RoleAdmin {
		caps = AdminCaps
	}
	if p.Role == RoleAdmin && p.Local() {
		return Identity{ID: LocalAdminID, Kind: KindLocal, Caps: caps}, nil
	}
	uid, err := ResolveUID(p.Login)
	if err != nil {
		return Identity{}, err
	}
	id, err := NewIdentity(uid)
	if err != nil {
		return Identity{}, err
	}
	return id.WithCaps(caps), nil
}

// Dir : dossier d'état de l'identité, <config>/users/<identité> — le même pour toutes (admin comprise).
func (s Identity) Dir() string { return filepath.Join(UsersDir(), s.ID) }

// BackendsPath : backends.yaml de l'identité (ses propres backends ; ceux de la plateforme sont dans <config>/backends.yaml).
func (s Identity) BackendsPath() string { return filepath.Join(s.Dir(), "backends.json") }

// VaultDir : coffre de l'identité — un seul pour tous ses secrets (kubeconfig, TLS, PAT GitHub, jeton claude, clé d'approbation).
func (s Identity) VaultDir() string { return filepath.Join(s.Dir(), "vault") }

// SettingsPath : config.json de l'identité.
func (s Identity) SettingsPath() string { return filepath.Join(s.Dir(), "config.json") }

// TracesPath : traces.json de l'identité.
func (s Identity) TracesPath() string { return filepath.Join(s.Dir(), "traces.json") }

// Ensure crée le dossier d'état de l'identité (0700) et son coffre.
func (s Identity) Ensure() error {
	for _, d := range []string{UsersDir(), s.Dir(), s.VaultDir()} {
		if err := guardWrite(d); err != nil {
			return err
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("espace %s : %w", s.ID, err)
		}
		_ = os.Chmod(d, 0o700)
	}
	return nil
}

// LoadBackends : backends de l'identité, triés — ses propres backends (backends.yaml de l'identité : ni le « host » implicite, ni les moteurs
// locaux détectés, calcul sur la plateforme : règle n°2) ; avec la capacité platform-backends, ceux de la plateforme en plus (un nom
// de la plateforme l'emporte sur un backend propre de même nom).
func (s Identity) LoadBackends() ([]BackendConf, error) {
	bs, _, err := s.LoadBackendsDetailed()
	return bs, err
}

// OwnBackendsErr : la cause du refus en bloc des backends propres de l'identité (nil : fichier absent, valide ou illisible — ce dernier cas est l'erreur de LoadBackends). Une identité qui reçoit la plateforme
// la lit ici : LoadBackends lui rend alors la plateforme sans erreur (#445).
func (s Identity) OwnBackendsErr() error {
	var ref *OwnBackendsRefused
	if err := s.loadOwn().err; errors.As(err, &ref) {
		return err
	}
	return nil
}

// OwnBackendsRefused : le fichier des backends propres d'une identité est refusé EN BLOC (#445, P2) parce qu'un backend viole une règle de forme (nom, champ, plafond) ; le message nomme le backend
// et le champ. Distinct d'un fichier illisible (erreur simple) : les backends de la plateforme restent chargés pour une identité qui les voit.
type OwnBackendsRefused struct {
	Cause          error
	Backend, Field string // le backend et le champ fautifs quand la règle les nomme (sinon vides)
}

func (e *OwnBackendsRefused) Error() string { return e.Cause.Error() }
func (e *OwnBackendsRefused) Unwrap() error { return e.Cause }

// LoadBackendsDetailed : LoadBackends + la cause du refus en bloc des backends propres (ownErr, nil sinon) — le fichier est lu UNE seule fois. Fichier illisible : erreur (err), aucun backend.
// Refus en bloc : aucun backend propre chargé ; avec la capacité platform-backends, ceux de la plateforme sont rendus (err nil), sinon err = ownErr.
func (s Identity) LoadBackendsDetailed() (bs []BackendConf, ownErr, err error) {
	bs, _, ownErr, err = s.LoadBackendsWithRes()
	return bs, ownErr, err
}

// LoadBackendsWithRes : LoadBackendsDetailed + le niveau U (defaults) du MÊME contenu lu (lecture unique du fichier, #445). ur nil : aucun réglage, ou fichier illisible (err porte alors la cause).
func (s Identity) LoadBackendsWithRes() (bs []BackendConf, ur *UserRes, ownErr, err error) {
	o := s.loadOwn()
	ur = o.ur
	if o.err != nil {
		var ref *OwnBackendsRefused
		if !errors.As(o.err, &ref) {
			return nil, ur, nil, o.err
		}
		ownErr = o.err
		if !s.Caps.Has(CapPlatformBackends) {
			return nil, ur, ownErr, o.err
		}
	}
	own := o.backends
	if !s.Caps.Has(CapPlatformBackends) {
		return own, ur, nil, nil
	}
	plat, perr := LoadBackends()
	if perr != nil {
		return nil, ur, ownErr, perr
	}
	seen := map[string]bool{}
	for _, c := range plat {
		seen[c.Name] = true
	}
	out := append([]BackendConf(nil), plat...)
	s.applySecurity(out)      // droits des conteneurs (#436) : profil effectif de cette identité, après la copie de la plateforme
	s.applyUserRes(out, o.ur) // ressources et utilisateur (#438) : niveau U de l'identité (P4 : les backends de la plateforme aussi)
	for i := range out {      // backend de la plateforme vu par CETTE identité : ses projets, ses objets (cl.user), son compagnon ; le coffre reste celui du backend (pas de drapeau « utilisateur »)
		out[i].uid = s.ID
		for j := range out[i].Mates { // les autres backends du pool sont copiés à part : même identité
			out[i].Mates[j].uid = s.ID
		}
	}
	for _, c := range own {
		if !seen[c.Name] {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, ur, ownErr, nil
}

// BackendScope : où le backend name est déclaré — own : dans le backends.yaml de l'identité ; platform : dans celui de la plateforme (un nom de la plateforme l'emporte, comme dans
// LoadBackends). Aucun des deux : brouillon, pas encore déclaré.
func (s Identity) BackendScope(name string) (own, platform bool) {
	if bs, err := s.loadOwnBackends(); err == nil {
		for _, b := range bs {
			own = own || b.Name == name
		}
	}
	if bs, err := LoadBackends(); err == nil {
		for _, b := range bs {
			platform = platform || b.Name == name
		}
	}
	return own, platform
}

// PlatformBackend : ce backend vient de la PLATEFORME (l'identité a CapPlatformBackends et son propre fichier ne le déclare pas) — dit aux alertes et à l'audit d'où il vient.
func (s Identity) PlatformBackend(name string) bool {
	if !s.Caps.Has(CapPlatformBackends) {
		return false
	}
	own, err := s.loadOwnBackends()
	var ref *OwnBackendsRefused
	if err != nil && !errors.As(err, &ref) { // fichier illisible : origine inconnue ; refus en bloc : aucun backend propre, donc de la plateforme (#445)
		return false
	}
	for _, b := range own {
		if b.Name == name {
			return false
		}
	}
	return true
}

// loadOwnBackends : les backends déclarés par l'identité elle-même.
func (s Identity) loadOwnBackends() ([]BackendConf, error) {
	o := s.loadOwn()
	return o.backends, o.err
}

// ownLoad : une lecture du fichier des backends propres — les backends, le niveau U du même contenu, l'erreur (refus en bloc : *OwnBackendsRefused).
type ownLoad struct {
	backends []BackendConf
	ur       *UserRes
	err      error
}

// loadOwn : lit backends.json UNE fois (#445) ; backends et niveau U viennent du même contenu. Absent : rien, sans erreur. Illisible : erreur simple ; backend invalide : refus en bloc (*OwnBackendsRefused).
func (s Identity) loadOwn() ownLoad {
	b, err := readBackendsConf(s.BackendsPath())
	if errors.Is(err, os.ErrNotExist) {
		return ownLoad{}
	}
	if err == nil {
		if lerr := userPoolLimitsErr(b); lerr != nil { // plafonds de pools revérifiés à l'usage : le fichier entier est refusé (le niveau U du même contenu reste lisible)
			ur, _ := s.userResFrom(b)
			return ownLoad{ur: ur, err: &OwnBackendsRefused{Cause: lerr}}
		}
	}
	bs, err := loadBackendsData(b, err)
	if err != nil {
		return ownLoad{err: err}
	}
	ur, err := s.userResFrom(b)
	if err != nil {
		return ownLoad{err: err}
	}
	out := bs[:0:0]
	for _, c := range bs {
		if c.Type == "host" {
			continue
		}
		if c.Name == HostBackendName { // nom réservé au backend local implicite : ses projets gardent leurs noms de dossier (règle de nom propre à lui)
			return ownLoad{ur: ur, err: &OwnBackendsRefused{Cause: fmt.Errorf("backend %q : nom réservé au backend local", c.Name), Backend: c.Name}}
		}
		if err := CheckUserBackendName(c.Name); err != nil { // échec fermé : le fichier entier est refusé
			return ownLoad{ur: ur, err: &OwnBackendsRefused{Cause: err, Backend: c.Name}}
		}
		if err := k8sFieldsOK(c); err != nil { // #445 : namespace ET pvc pour toute identité, admin comprise
			return ownLoad{ur: ur, err: err}
		}
		if !s.IsAdmin() { // l'identité admin n'a pas les limites utilisateur (ssh, champs R1) : même règle qu'à la validation
			if err := userFieldsOK(c); err != nil { // défense en profondeur : le fichier a pu être posé hors de l'API (S14, S29)
				return ownLoad{ur: ur, err: &OwnBackendsRefused{Cause: err, Backend: c.Name}}
			}
		}
		c.CompanionImg = companionImageFrom(b)
		c.user, c.vault, c.uid = true, s.VaultDir(), s.ID // S15 / S16 : son coffre, jamais celui de l'admin ni le ServiceAccount
		out = append(out, c)
	}
	for i := range out { // pools (#285) : les autres backends du pool sont ceux de l'UTILISATEUR (son coffre, son uid), pas des copies sans identité
		out[i].Mates = nil
	}
	s.applySecurity(out)    // droits des conteneurs (#436) : profil effectif de l'identité, avant la liaison du pool (les semblables le portent aussi)
	s.applyUserRes(out, ur) // ressources et utilisateur (#438) : niveau U de l'identité
	linkMates(out)
	return ownLoad{backends: out, ur: ur}
}

// k8sFieldsOK : un backend k8s propre porte un namespace ET un pvc (#445, P2), pour toute identité. Le message nomme le backend et le champ.
func k8sFieldsOK(c BackendConf) *OwnBackendsRefused {
	if c.Type != "k8s" {
		return nil
	}
	for _, f := range []struct{ name, v string }{{"namespace", c.Namespace}, {"pvc", c.PVC}} {
		if f.v == "" {
			hint := ""
			if f.name == "pvc" && len(c.Volumes) > 0 { // « volumes » (liste de montages) ne tient pas lieu de pvc (précision utilisateur, #445) : dit seulement si le backend en déclare
				hint = " — « volumes » ne remplace pas pvc"
			}
			return &OwnBackendsRefused{Cause: fmt.Errorf("backend « %s » : %s obligatoire (backend k8s)%s — backends propres désactivés jusqu'à correction", shortName(c.Name), f.name, hint), Backend: c.Name, Field: f.name}
		}
	}
	return nil
}

// ── réglages globaux (config.json) ────────────────────────────────────────

// GithubTokenPAT, GithubTokenOAuth : choix du jeton GitHub de l'utilisateur (§8, tâche LOT-3.2).
const (
	GithubTokenPAT   = "pat"
	GithubTokenOAuth = "oauth"
)

// maxSettingsBytes : taille d'un config.json lu ou écrit (jamais de donnée projet : des réglages).
const maxSettingsBytes = 64 << 10

// UserSettings : réglages globaux de l'utilisateur (config.json). Aucun secret : les jetons vont dans le coffre.
type UserSettings struct {
	Display       map[string]any `json:"display,omitempty"`        // préférences d'affichage (thème, tailles…)
	ClaudeOptions string         `json:"claude_options,omitempty"` // ancien champ : lu comme conf.CLAUDE_OPTIONS, retiré à la première écriture de conf (userconf.go)
	Conf          map[string]any `json:"conf,omitempty"`           // réglages du launcher de l'utilisateur : liste blanche de clés de config.conf (userconf.go, §7 bis)
	GithubToken   string         `json:"github_token,omitempty"`   // « pat » | « oauth » : choix de la source du jeton
}

// LoadSettings : config.json de l'utilisateur (vide sans fichier). Admin : réglages vides (il garde config.conf).
func (s Identity) LoadSettings() (UserSettings, error) {
	var u UserSettings
	p := s.SettingsPath()
	if p == "" {
		return u, nil
	}
	b, err := readFileRetry(p)
	if errors.Is(err, os.ErrNotExist) {
		return u, nil
	}
	if err != nil {
		return u, err
	}
	if len(b) > maxSettingsBytes {
		return u, fmt.Errorf("config.json trop gros (%d octets)", len(b))
	}
	if err := json.Unmarshal(b, &u); err != nil {
		return UserSettings{}, fmt.Errorf("config.json : %w", err)
	}
	return u, nil
}

// SaveSettings : écrit config.json (atomique, verrou, 0600). Refusé pour l'admin. Remplace TOUT le fichier : pour changer un champ, UpdateSettings.
func (s Identity) SaveSettings(u UserSettings) error {
	return s.UpdateSettings(func(cur *UserSettings) error { *cur = u; return nil })
}

// UpdateSettings : lecture-modification-écriture de config.json sous le verrou du fichier — l'UNIQUE chemin d'écriture (préférences d'affichage, choix du jeton,
// conf du launcher) : aucune mise à jour perdue entre deux écritures simultanées, de ce processus ou d'un autre. fn modifie la copie lue ; son erreur annule l'écriture.
func (s Identity) UpdateSettings(fn func(*UserSettings) error) error {
	p := s.SettingsPath()
	if p == "" {
		return errors.New("réglages de l'admin : config.conf")
	}
	if err := s.Ensure(); err != nil {
		return err
	}
	return WithFileLock(p, func() error {
		st, err := s.LoadSettings()
		if err != nil {
			return err
		}
		if err := fn(&st); err != nil {
			return err
		}
		if st.GithubToken != "" && st.GithubToken != GithubTokenPAT && st.GithubToken != GithubTokenOAuth {
			return fmt.Errorf("choix du jeton GitHub invalide : %q", st.GithubToken)
		}
		b, merr := json.MarshalIndent(st, "", "  ")
		if merr != nil || len(b) > maxSettingsBytes {
			return errors.New("réglages trop gros")
		}
		return WriteFileAtomic(p, append(b, '\n'), 0o600)
	})
}

// ── trace des projets vus (traces.json) ───────────────────────────────────

// Trace : un projet vu à la dernière découverte réussie. RIEN d'autre (contrat §2) : ni branche, ni état git, ni
// chemin de fichier, ni dépôt.
type Trace struct {
	Backend   string    `json:"backend"`
	Kind      string    `json:"kind"`     // k8s | docker | podman
	Object    string    `json:"object"`   // nom du StatefulSet ou du conteneur
	Project   string    `json:"project"`  // cl.project
	Category  string    `json:"category"` // cl.category
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	DirID     string    `json:"dir_id,omitempty"` // identité du dossier (<périphérique>:<inode>) enregistrée avant une suppression : preuve de propriété de la reprise (project-delete.md §2.6)
}

type tracesFile struct {
	Traces []Trace `json:"traces"`
}

func (s Identity) loadTraces() (tracesFile, error) {
	var f tracesFile
	p := s.TracesPath()
	if p == "" {
		return f, nil
	}
	b, err := readFileRetry(p)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return tracesFile{}, fmt.Errorf("traces.json : %w", err)
	}
	return f, nil
}

// LoadTraces : traces de l'espace, triées (backend, catégorie, projet). Admin : aucune.
func (s Identity) LoadTraces() ([]Trace, error) {
	f, err := s.loadTraces()
	sort.Slice(f.Traces, func(i, j int) bool {
		a, b := f.Traces[i], f.Traces[j]
		if a.Backend != b.Backend {
			return a.Backend < b.Backend
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.Project < b.Project
	})
	return f.Traces, err
}

func sameTrace(a, b Trace) bool {
	return a.Backend == b.Backend && a.Project == b.Project && a.Category == b.Category
}

// RecordTrace : trace d'un projet vu (création ou mise à jour de last_seen). Les champs sont réduits au schéma du contrat.
func (s Identity) RecordTrace(t Trace) error {
	p := s.TracesPath()
	if p == "" {
		return errors.New("traces : espace d'un utilisateur seulement")
	}
	if err := s.Ensure(); err != nil {
		return err
	}
	now := time.Now().UTC()
	return WithFileLock(p, func() error {
		f, err := s.loadTraces()
		if err != nil {
			return err
		}
		t.LastSeen = now
		for i, o := range f.Traces {
			if sameTrace(o, t) {
				t.FirstSeen = o.FirstSeen
				if t.DirID == "" {
					t.DirID = o.DirID // la découverte ne perd jamais l'identité enregistrée
				}
				f.Traces[i] = t
				return s.writeTraces(p, f)
			}
		}
		t.FirstSeen = now
		f.Traces = append(f.Traces, t)
		return s.writeTraces(p, f)
	})
}

func (s Identity) writeTraces(p string, f tracesFile) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(p, append(b, '\n'), 0o600)
}

// PurgeTrace : efface la trace d'un projet (action « Purger »). Aucune commande vers le backend, rien de supprimé chez
// l'utilisateur. Rend le nombre de traces effacées.
func (s Identity) PurgeTrace(backend, project string) (int, error) {
	return s.purge(func(t Trace) bool { return t.Backend == backend && t.Project == project })
}

// PurgeBackendTraces : efface les traces d'un backend retiré de la déclaration (après confirmation de l'utilisateur).
func (s Identity) PurgeBackendTraces(backend string) (int, error) {
	return s.purge(func(t Trace) bool { return t.Backend == backend })
}

func (s Identity) purge(match func(Trace) bool) (int, error) {
	n, _, err := s.purgeMatched(match)
	return n, err
}

// PurgeTraceCategories : comme PurgeTrace (forme {backend, projet} sans catégorie), et rend les catégories des traces effacées — pour retirer le jeton claude de CHAQUE
// projet purgé (backend, catégorie, nom), jamais celui d'un autre projet (#287).
func (s Identity) PurgeTraceCategories(backend, project string) (int, []string, error) {
	n, ts, err := s.purgeMatched(func(t Trace) bool { return t.Backend == backend && t.Project == project })
	var cats []string
	for _, t := range ts {
		if t.Category != "" {
			cats = append(cats, t.Category)
		}
	}
	return n, cats, err
}

func (s Identity) purgeMatched(match func(Trace) bool) (int, []Trace, error) {
	p := s.TracesPath()
	if p == "" {
		return 0, nil, errors.New("traces : espace d'un utilisateur seulement")
	}
	n := 0
	var matched []Trace
	err := WithFileLock(p, func() error {
		f, err := s.loadTraces()
		if err != nil {
			return err
		}
		keep := f.Traces[:0:0]
		for _, t := range f.Traces {
			if match(t) {
				n++
				matched = append(matched, t)
				continue
			}
			keep = append(keep, t)
		}
		if n == 0 {
			return nil
		}
		f.Traces = keep
		return s.writeTraces(p, f)
	})
	return n, matched, err
}

// ── liste des utilisateurs (admin) ────────────────────────────────────────

// UserSummary : une ligne de userList — jamais d'identifiant numérique ni de contenu d'espace.
type UserSummary struct {
	Login    string `json:"login"`
	Backends int    `json:"backends"` // nombre de backends déclarés
	State    string `json:"state"`    // « ok » | « sans backend » | « illisible »
}

// ListUsers : les utilisateurs connus de users/index.json et leur état (pour la méthode admin userList).
func ListUsers() []UserSummary {
	out := []UserSummary{}
	for login, uid := range UserIndexLogins() {
		u := UserSummary{Login: login, State: "sans backend"}
		if sp, err := NewIdentity(uid); err == nil {
			switch bs, err := sp.LoadBackends(); {
			case err != nil:
				u.State = "illisible"
			case len(bs) > 0:
				u.Backends, u.State = len(bs), "ok"
			}
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return strings.Compare(out[i].Login, out[j].Login) < 0 })
	return out
}

// ── édition de backends.yaml de l'utilisateur ─────────────────────────────

// maxBackendsFileBytes : taille de backends.yaml d'un utilisateur (jamais d'identifiant dedans : coffre à part).
const maxBackendsFileBytes = 256 << 10

// BackendsFile : fichier de configuration backends.yaml de l'espace (modèle par défaut s'il est absent).
func (s Identity) BackendsFile() ConfigFile {
	return configFile(ConfBackends, "backends.yaml — vos backends", s.BackendsPath())
}

// ValidateBackends : problèmes du contenu proposé pour backends.yaml (mêmes règles de forme que l'éditeur actuel, plus celles d'un
// backend d'utilisateur : userBackendProblems).
func (s Identity) ValidateBackends(content []byte) []ConfigProblem {
	if len(content) > maxBackendsFileBytes {
		return []ConfigProblem{{Severity: SevError, Message: "backends.yaml trop gros"}}
	}
	ps := ValidateConfig(ConfBackends, content)
	ps = append(ps, s.platformNameCollisions(content)...)
	ps = append(ps, reservedHostName(content)...)
	ps = append(ps, s.userResProblems(content)...)   // #438 : defaults.resources / defaults.run_as (niveau U), pour toute identité
	ps = append(ps, k8sRequiredProblems(content)...) // #445 : namespace ET pvc d'un backend k8s, même message pour toute identité (l'admin comprise)
	if s.IsAdmin() {                                 // identité à capacités admin : mêmes règles de forme que l'éditeur, sans les limites d'un utilisateur (règle unique v8, même code)
		return ScrubProblems(ps)
	}
	return ScrubProblems(append(ps, userBackendProblemsP(content, AllowPrivateFor(s.ID))...)) // jamais une valeur de l'utilisateur dans un message (S25)
}

// k8sRequiredProblems : un backend k8s sans namespace ou sans pvc (#445) — refus nommé du document, même texte qu'à la lecture.
func k8sRequiredProblems(content []byte) []ConfigProblem {
	var f struct {
		Backends map[string]struct {
			Type      string         `yaml:"type"`
			Namespace string         `yaml:"namespace"`
			PVC       string         `yaml:"pvc"`
			Volumes   map[string]any `yaml:"volumes"`
		} `yaml:"backends"`
	}
	if yaml.Unmarshal(content, &f) != nil {
		return nil
	}
	names := make([]string, 0, len(f.Backends))
	for n := range f.Backends {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []ConfigProblem
	for _, n := range names {
		b := f.Backends[n]
		vols := map[string]string{}
		for k := range b.Volumes {
			vols[k] = ""
		}
		if err := k8sFieldsOK(BackendConf{Name: n, Type: b.Type, Namespace: b.Namespace, PVC: b.PVC, Volumes: vols}); err != nil {
			out = append(out, ConfigProblem{Severity: SevError, Message: err.Error()})
		}
	}
	return out
}

// reservedHostName : « host » est le backend local implicite — aucun backend déclaré ne peut porter ce nom (sauf de type host).
func reservedHostName(content []byte) []ConfigProblem {
	var f struct {
		Backends map[string]struct {
			Type string `yaml:"type"`
		} `yaml:"backends"`
	}
	if yaml.Unmarshal(content, &f) != nil {
		return nil
	}
	if b, ok := f.Backends[HostBackendName]; ok && b.Type != "host" {
		return []ConfigProblem{{Severity: SevError, Message: "backend « " + HostBackendName + " » : nom réservé au backend local — le choisir autrement"}}
	}
	return nil
}

// platformNameCollisions : un backend propre d'une identité qui voit ceux de la plateforme ne peut pas porter le nom de l'un d'eux (le backend de la plateforme l'emporte : le sien serait
// masqué sans avertissement). Refus nommé.
func (s Identity) platformNameCollisions(content []byte) []ConfigProblem {
	if !s.Caps.Has(CapPlatformBackends) {
		return nil
	}
	var f struct {
		Backends map[string]any `yaml:"backends"`
	}
	if yaml.Unmarshal(content, &f) != nil || len(f.Backends) == 0 {
		return nil
	}
	plat, err := LoadBackends()
	if err != nil {
		return nil
	}
	var out []ConfigProblem
	for _, b := range plat {
		if _, dup := f.Backends[b.Name]; dup {
			out = append(out, ConfigProblem{Severity: SevError, Message: "backend « " + b.Name + " » : ce nom est celui d'un backend de la plateforme (collision de nom) — le choisir autrement"})
		}
	}
	return out
}

// UserSSHRefused : le contenu déclare un backend ssh (type, host ou engine_host en ssh://) — refusé en mode serveur (P13).
func UserSSHRefused(content []byte) bool {
	var f struct {
		Backends map[string]map[string]any `yaml:"backends"`
	}
	if yaml.Unmarshal(content, &f) != nil {
		return false
	}
	for _, be := range f.Backends {
		if t, _ := be["type"].(string); t == "ssh" {
			return true
		}
		for _, k := range []string{"host", "engine_host"} {
			if h, _ := be[k].(string); strings.HasPrefix(strings.ToLower(strings.TrimSpace(h)), "ssh:") {
				return true
			}
		}
	}
	return false
}

// Variables d'environnement posées par le chart (users.maxBackends, users.backendTestsPerMinute).
const (
	UsersMaxBackendsVar = "CL_USERS_MAX_BACKENDS"
	UsersTestsPerMinVar = "CL_USERS_BACKEND_TESTS_PER_MINUTE"
)

func envInt(name string, def, lo, hi int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name))); err == nil && n >= lo && n <= hi {
		return n
	}
	return def
}

// UsersEnabledVar : réglage SUPPRIMÉ en v8 (contrat v8 §1.3 : plus d'espace commun ni d'instance partagée de l'admin). Une valeur résiduelle fait échouer le démarrage.
const UsersEnabledVar = "CL_USERS_ENABLED"

// ValidateRemovedSettings : un réglage supprimé en v8 qui subsiste est refusé en clair, sans repli silencieux.
func ValidateRemovedSettings() error {
	v := strings.TrimSpace(os.Getenv(UsersEnabledVar))
	switch strings.ToLower(v) {
	case "false", "0", "no", "non": // « true » reste admis : le chart v7 le pose par défaut (il disparaît avec le chart v8)
		return fmt.Errorf("%s=%s : ce réglage n'existe plus en v8 (plus d'espace commun : chaque identité a son instance) — retire-le ; pour restreindre l'accès, utilise CL_AUTH_USERS (auth.users)", UsersEnabledVar, v)
	}
	return nil
}

// UserMaxBackends : nombre maximal de backends d'un utilisateur (défaut 10, 1 à 100).
func UserMaxBackends() int { return envInt(UsersMaxBackendsVar, 10, 1, 100) }

// UserTestsPerMinute : nombre maximal de backendTest par minute et par utilisateur (défaut 6, 1 à 60).
func UserTestsPerMinute() int { return envInt(UsersTestsPerMinVar, 6, 1, 60) }

// volumeNameRE : un NOM de volume seulement (jamais un chemin ni une liste d'options) ; dnsLabelRE : namespace, PVC.
var (
	volumeNameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)
	dnsLabelRE   = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
)

// RootOnHostWarning : avertissement d'un accès docker sans TLS vérifié.
const RootOnHostWarning = "Accès docker sans TLS vérifié : quiconque atteint ce port est root sur l'hôte. À réserver à un réseau de confiance."

// userBackendProblems : règles propres aux backends d'un utilisateur — nom DNS-1123, ssh refusé (P13), kubeconfig « true » obligatoire
// pour un k8s (S15), hôte borné (S1–S7, D1), namespace / PVC / volume = noms (S14, S29), limite de backends (D5).
func userBackendProblems(content []byte) []ConfigProblem {
	return userBackendProblemsP(content, UsersAllowPrivate())
}

// userBackendProblemsP : userBackendProblems avec la valeur effective du compte (AllowPrivateFor).
func userBackendProblemsP(content []byte, priv bool) []ConfigProblem {
	var f struct {
		Pools    map[string]PoolConf       `yaml:"pools"`
		Backends map[string]map[string]any `yaml:"backends"`
	}
	if yaml.Unmarshal(content, &f) != nil {
		return nil // déjà signalé par ValidateConfig
	}
	names := make([]string, 0, len(f.Backends))
	for n := range f.Backends {
		names = append(names, n)
	}
	sort.Strings(names)
	var ps []ConfigProblem
	if yamlDupKeyCI(content) {
		ps = append(ps, ConfigProblem{Severity: SevError, Message: "clé en double dans backends.yaml (la casse ne distingue pas deux clés)"})
	}
	ps = append(ps, userImageProblems(content)...)
	if max := UserMaxBackends(); len(names) > max {
		ps = append(ps, ConfigProblem{Severity: SevError, Message: fmt.Sprintf("trop de backends : %d déclarés, la limite est de %d par utilisateur", len(names), max)})
	}
	// hôtes à résoudre : en parallèle et dans un délai total borné (un fichier de 10 backends ne bloque pas 40 s)
	var toResolve []string
	for _, n := range names {
		if t := f.Backends[n]["type"]; t == "docker" || t == "podman" {
			if _, isPool := f.Backends[n]["pool"]; isPool { // pool (#285) : chaque adresse obtenue (modèle + machine) est bornée, comme un « host »
				if p, ok := f.Pools[str0(f.Backends[n], "pool")]; ok {
					for _, m := range p.Hosts {
						if h, _, err := parseUserEndpointP(strings.ReplaceAll(str0(f.Backends[n], "host"), "{}", m), "tcp", priv); err == nil {
							toResolve = append(toResolve, h)
						}
					}
				}
				continue
			}
			if h, _, err := parseUserEndpointP(str0(f.Backends[n], "host"), "tcp", priv); err == nil {
				toResolve = append(toResolve, h)
			}
		}
	}
	resolved := checkResolvedAllP(toResolve, priv)
	bad := func(n, msg string, cat ...string) {
		p := ConfigProblem{Severity: SevError, Line: keyLine(content, n), Message: "backend « " + shortName(n) + " » : " + msg}
		if len(cat) > 0 {
			p.Cat = cat[0]
		}
		ps = append(ps, p)
	}
	poolBad := func(n, msg string, cat ...string) { // « pools » : pas un backend
		p := ConfigProblem{Severity: SevError, Line: keyLine(content, n), Message: msg}
		if n != "pools" {
			p.Message = "backend « " + shortName(n) + " » : " + msg
		}
		if len(cat) > 0 {
			p.Cat = cat[0]
		}
		ps = append(ps, p)
	}
	userPoolProblems(content, f, poolBad)
	str := func(be map[string]any, k string) string { v, _ := be[k].(string); return v }
	for _, n := range names {
		be := f.Backends[n]
		if err := CheckUserBackendName(n); err != nil {
			ps = append(ps, ConfigProblem{Severity: SevError, Line: keyLine(content, n), Message: err.Error()})
			continue
		}
		t := str(be, "type")
		if !runAsOK(be) {
			bad(n, "run_as : {uid, gid} — deux entiers de 1 à 4294967294 (jamais root)")
		}
		for _, k := range []string{"host", "engine_host"} {
			if h := strings.ToLower(strings.TrimSpace(str(be, k))); strings.HasPrefix(h, "ssh:") {
				bad(n, "ssh est interdit en mode serveur ; utilise docker (TLS) ou k8s")
			}
		}
		switch t {
		case "ssh":
			bad(n, "ssh est interdit en mode serveur ; utilise docker (TLS) ou k8s")
		case "k8s":
			if v, ok := be["kubeconfig"].(bool); !ok || !v {
				bad(n, "kubeconfig obligatoire pour un backend k8s : crée-le avec + Ajouter (enregistre le backend ET son kubeconfig en une fois) ; dans l'éditeur, ajoute kubeconfig: true puis colle le kubeconfig dans la carte du backend (jamais le compte du launcher)")
			}
			ns := str(be, "namespace")
			if ns != "" && !dnsLabelRE.MatchString(ns) { // vide : « obligatoire » (k8sRequiredProblems, même message pour toute identité, #445)
				bad(n, "« namespace » obligatoire : un nom DNS-1123 (minuscules, chiffres, tirets, 63 caractères au plus)")
			}
			if pvc := str(be, "pvc"); pvc != "" && !dnsLabelRE.MatchString(pvc) {
				bad(n, "« pvc » : un nom DNS-1123 (minuscules, chiffres, tirets, 63 caractères au plus)")
			}
		case "docker", "podman":
			if poolName, isPool := be["pool"].(string); isPool && poolName != "" {
				for _, m := range f.Pools[poolName].Hosts { // chaque machine : le même bornage, le même message uniforme
					if h, _, err := parseUserEndpointP(strings.ReplaceAll(str(be, "host"), "{}", m), "tcp", priv); err != nil {
						bad(n, HostMessage(err), HostRefusalCategory(err))
						break
					} else if rerr := resolved[h]; rerr != nil {
						bad(n, HostMessage(rerr), HostRefusalCategory(rerr))
						break
					}
				}
			} else if h, _, err := parseUserEndpointP(str(be, "host"), "tcp", priv); err != nil {
				bad(n, HostMessage(err), HostRefusalCategory(err))
			} else if rerr := resolved[h]; rerr != nil {
				bad(n, HostMessage(rerr), HostRefusalCategory(rerr))
			}
			if v, has := be["volume"]; has {
				if vs, ok := v.(string); !ok || !volumeNameRE.MatchString(vs) {
					bad(n, "« volume » : un nom de volume seulement (lettres, chiffres, « _ », « . », « - » ; jamais un chemin)")
				}
			}
			tlsOn, verify := false, true
			if tm, ok := be["tls"].(map[string]any); ok {
				tlsOn, _ = tm["enabled"].(bool)
				if v, has := tm["verify"].(bool); has {
					verify = v
				}
			}
			if t == "podman" && tlsOn {
				bad(n, "podman n'a pas de TLS : le placer derrière un proxy TLS et déclarer le backend docker")
			}
			if !tlsOn || !verify {
				ps = append(ps, ConfigProblem{Severity: SevWarning, Line: keyLine(content, n), Message: "backend « " + shortName(n) + " » : " + RootOnHostWarning})
			}
		}
	}
	return ps
}

// SaveBackends : enregistre backends.yaml de l'espace d'un utilisateur — validé d'abord (ErrConfigInvalid), refusé si le
// fichier a changé depuis l'ouverture (expectedMtime, ErrConfigConflict), copie .bak, écriture atomique 0600 sous verrou.
func (s Identity) SaveBackends(content []byte, expectedMtime time.Time) ([]ConfigProblem, error) {
	ps := s.ValidateBackends(content)
	if HasErrors(ps) {
		return ps, ErrConfigInvalid
	}
	if err := s.Ensure(); err != nil {
		return ps, err
	}
	path := s.BackendsPath()
	return ps, WithFileLock(path, func() error { return saveBackendsLocked(path, content, expectedMtime) })
}

// saveBackendsLocked : contrôle de la date, copie .bak, écriture atomique 0600 — sous le verrou du fichier (tenu par l'appelant).
func saveBackendsLocked(path string, content []byte, expectedMtime time.Time) error {
	path = ConfJSONPath(path)
	if _, jerr := os.Stat(path); jerr != nil && ConfExists(path) {
		EnsureConverted(path, nil) // seul le YAML existe : conversion d'abord (contrat §4), puis écriture du JSON
	}
	st, err := os.Stat(path)
	switch {
	case err == nil && (expectedMtime.IsZero() || !st.ModTime().Equal(expectedMtime)):
		return ErrConfigConflict
	case err != nil && !os.IsNotExist(err):
		return err
	case err != nil && !expectedMtime.IsZero():
		return ErrConfigConflict
	}
	if err == nil {
		old, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		if berr := WriteFileAtomic(path+".bak", old, 0o600); berr != nil {
			return fmt.Errorf("copie .bak : %w", berr)
		}
	}
	if err := WriteConfFile(path, content, 0o600); err != nil {
		return err
	}
	notifyBackendsFile(path)
	return nil
}

// UserAdminFields : le backends.yaml proposé sort de ce qu'un utilisateur peut déclarer (règle R1, contracts/auth.md §4 et
// user-backends.md §3). LISTE BLANCHE, échec fermé : seule la rubrique « backends: » ; chaque backend est k8s, docker ou podman ;
//   - k8s : type, namespace, pvc, spread, kubeconfig (true seulement), pod (resources, nodeSelector, affinity seulement) ;
//   - docker / podman : type, host OBLIGATOIRE en tcp://, volume, tls (enabled, verify) ;
//
// tout autre champ (kubeconfig, context, volumes, pool, hosts, engine, engine_host, shared…) est refusé jusqu'à ce que le LOT-3.1
// les ouvre avec leurs contrôles, comme tout backend ssh, tout socket local et tout moteur local sans host. YAML illisible : vrai.
func UserAdminFields(content []byte) bool {
	if len(strings.TrimSpace(string(content))) == 0 {
		return false
	}
	var f map[string]any
	if yaml.Unmarshal(content, &f) != nil || yamlDupKeyCI(content) { // clé en double (casse comprise) : échec fermé
		return true
	}
	for k := range f {
		if k != "backends" && k != "images" && k != "defaults" && k != "pools" {
			return true // hubs… : rubriques de l'administrateur (images:, defaults:{backend,image} et pools: sont les siennes, validés)
		}
	}
	if !userImageBlockOK(f) {
		return true
	}
	if !userPoolsOK(f) {
		return true
	}
	if f["backends"] == nil {
		return false
	}
	bs, ok := f["backends"].(map[string]any)
	if !ok {
		return true
	}
	for _, v := range bs {
		be, ok := v.(map[string]any)
		if !ok {
			return true
		}
		if !userBackendOK(be) {
			return true
		}
	}
	return false
}

// userBackendOK : un backend de l'utilisateur reste dans la liste blanche.
func userBackendOK(be map[string]any) bool {
	allowed := func(keys ...string) bool {
		for k := range be {
			ok := false
			for _, a := range keys {
				ok = ok || k == a
			}
			if !ok {
				return false
			}
		}
		return true
	}
	str := func(k string) string { s, _ := be[k].(string); return s }
	if v, has := be["paused"]; has { // mise en pause (#259) : un booléen, rien d'autre
		if _, isBool := v.(bool); !isBool {
			return false
		}
	}
	switch str("type") {
	case "k8s":
		if !allowed("type", "namespace", "pvc", "spread", "pod", "kubeconfig", "run_as", "paused") {
			return false
		}
		if !runAsOK(be) {
			return false
		}
		if v, has := be["kubeconfig"]; has && v != true { // seul « true » (coffre de l'utilisateur) : jamais un chemin du poste
			return false
		}
		if _, has := be["spread"]; has {
			if _, isBool := be["spread"].(bool); !isBool {
				return false
			}
		}
		for _, k := range []string{"namespace", "pvc"} {
			if _, has := be[k]; has {
				if _, isStr := be[k].(string); !isStr {
					return false
				}
			}
		}
		if p, has := be["pod"]; has && p != nil {
			pod, isMap := p.(map[string]any)
			if !isMap {
				return false
			}
			for k := range pod {
				if k != "resources" && k != "nodeSelector" && k != "affinity" {
					return false
				}
			}
		}
		return true
	case "docker", "podman":
		if !allowed("type", "host", "volume", "tls", "run_as", "pool", "paused") {
			return false
		}
		if !runAsOK(be) {
			return false
		}
		host := strings.TrimSpace(str("host"))
		_, hasPool := be["pool"]
		if len(host) <= len("tcp://") || !strings.EqualFold(host[:len("tcp://")], "tcp://") || strings.Contains(host, "{}") != hasPool {
			return false // host obligatoire, tcp:// seulement (ni unix, npipe, fd, ssh, https, chemin nu) ; modèle « {} » si et seulement si « pool » (#285)
		}
		if hasPool {
			if p, isStr := be["pool"].(string); !isStr || !dnsLabelRE.MatchString(p) {
				return false
			}
		}
		if _, has := be["volume"]; has {
			if _, isStr := be["volume"].(string); !isStr {
				return false
			}
		}
		if t, has := be["tls"]; has && t != nil {
			tls, isMap := t.(map[string]any)
			if !isMap {
				return false
			}
			for k, v := range tls {
				if _, isBool := v.(bool); (k != "enabled" && k != "verify") || !isBool {
					return false
				}
			}
		}
		return true
	}
	return false // host, ssh, type absent ou inconnu
}

// userFieldsOK : namespace, PVC, volume et hôte d'un backend lu du fichier d'un utilisateur respectent les formats (comme à
// l'enregistrement) ; sans résolution DNS (revérifiée avant chaque appel).
func userFieldsOK(c BackendConf) error {
	bad := func(what string) error { return fmt.Errorf("backend « %s » : %s invalide", shortName(c.Name), what) }
	if r := c.RunAs; r != nil && (!validID(r.UID) || !validID(r.GID)) {
		return bad("run_as")
	}
	switch c.Type {
	case "k8s":
		if !dnsLabelRE.MatchString(c.Namespace) {
			return bad("namespace")
		}
		if c.PVC != "" && !dnsLabelRE.MatchString(c.PVC) {
			return bad("pvc")
		}
	case "docker", "podman":
		addrs := []string{c.Host}
		if c.IsPool() { // pool (#285) : chaque adresse obtenue (modèle + machine) est contrôlée
			addrs = c.Hosts
		}
		for _, a := range addrs {
			if _, _, err := parseUserEndpointP(a, "tcp", AllowPrivateFor(c.uid)); err != nil {
				return errors.New("backend « " + shortName(c.Name) + " » : " + HostRefusal)
			}
		}
		if c.Volume != "" && !volumeNameRE.MatchString(c.Volume) {
			return bad("volume")
		}
	default:
		return bad("type")
	}
	return nil
}

func str0(be map[string]any, k string) string { v, _ := be[k].(string); return v }

// runAsOK : « run_as » absent, ou {uid, gid} — exactement ces deux clés, entiers de 1 à 4294967294 (root jamais).
func runAsOK(be map[string]any) bool {
	v, has := be["run_as"]
	if !has {
		return true
	}
	m, ok := v.(map[string]any)
	if !ok || len(m) != 2 {
		return false
	}
	for _, k := range []string{"uid", "gid"} {
		n, isInt := m[k].(int)
		if !isInt || !validID(int64(n)) {
			return false
		}
	}
	return true
}

// PurgeProjectTrace : efface la trace d'un projet précis (backend, catégorie, nom) — action « Purger » ; aucune commande vers le backend.
func (s Identity) PurgeProjectTrace(backend, cat, project string) (int, error) {
	return s.purge(func(t Trace) bool { return t.Backend == backend && t.Category == cat && t.Project == project })
}

// SetTraceDirID : enregistre l'identité du dossier dans la trace du projet (créée si absente) — preuve de propriété d'une reprise de suppression.
func (s Identity) SetTraceDirID(backend, kind, object, cat, project, id string) error {
	return s.RecordTrace(Trace{Backend: backend, Kind: kind, Object: object, Category: cat, Project: project, DirID: id})
}

// TraceDirID : identité du dossier enregistrée dans la trace du projet ("" : aucune trace ou aucune identité).
func (s Identity) TraceDirID(backend, cat, project string) string {
	ts, err := s.LoadTraces()
	if err != nil {
		return ""
	}
	for _, t := range ts {
		if t.Backend == backend && t.Category == cat && t.Project == project {
			return t.DirID
		}
	}
	return ""
}
