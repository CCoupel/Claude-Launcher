package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ── Accès authentifié du launcher de cluster (v7.0.0, contracts/auth.md) ─────
//
// Mode d'accès « proxy » : oauth2-proxy (sidecar du pod) authentifie et pose X-Forwarded-User ; le launcher n'écoute que
// sur la boucle locale du pod et ne lit l'identité que de ce proxy. Aucun jeton, aucune session ni cookie du launcher.

const (
	AccessProxy = "proxy" // identité posée par oauth2-proxy (X-Forwarded-User), launcher en boucle locale

	// LocalAdminLogin : compte local de secours (htpasswd d'oauth2-proxy) ; un login GitHub ne contient jamais « @ ».
	LocalAdminLogin = "admin@local"

	AuthAdminsVar     = "CL_AUTH_ADMINS"
	AuthUsersVar      = "CL_AUTH_USERS"
	AuthLocalHostsVar = "CL_AUTH_LOCAL_ADMIN_HOSTS"
	WebAltURLsVar     = "CL_WEB_ALT_URLS"

	RoleAdmin = "admin"
	RoleUser  = "user"
)

// Refus d'identité (en-tête X-Launcher-Refusal) et leurs corps.
const (
	RefusalIdentity = "identity"
	RefusalUser     = "user"
	MsgNoIdentity   = "identité absente : ouvrir l'adresse du launcher"
	MsgUserDenied   = "compte GitHub non autorisé"

	// RefusalRegistry : registre des comptes illisible (503, refus fermé) ; RefusalAccountPrefix + état : compte non actif (403).
	RefusalRegistry      = "registry"
	RefusalAccountPrefix = "account-"
	MsgRegistry          = "registre des comptes illisible : contacte l'administrateur"
)

// forme d'un login GitHub (contracts/auth.md §2)
var loginRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

// Principal : l'identité d'une requête en mode proxy.
type Principal struct {
	Login string // forme canonique (minuscules) ou « admin@local »
	Role  string // admin | user
}

// Local : compte local de secours.
func (i Principal) Local() bool { return i.Login == LocalAdminLogin }

// AuthConf : listes de logins et hôtes d'admission du compte local.
type AuthConf struct {
	Admins     map[string]bool
	Users      map[string]bool
	LocalHosts []string // hôtes (minuscules, sans port) où admin@local est admis ; vide : compte local refusé partout
}

// ParseLogins : logins séparés par des virgules (espaces ignorés), canoniques (minuscules). Une entrée invalide est refusée
// en la nommant.
func ParseLogins(name, s string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, e := range strings.Split(s, ",") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if !loginRE.MatchString(e) {
			return nil, fmt.Errorf("%s : login %q invalide (forme d'un login GitHub attendue)", name, e)
		}
		out[strings.ToLower(e)] = true
	}
	return out, nil
}

// ParseAuthConf : listes brutes (CL_AUTH_ADMINS, CL_AUTH_USERS) et hôtes du compte local (CL_AUTH_LOCAL_ADMIN_HOSTS).
func ParseAuthConf(admins, users, localHosts string) (AuthConf, error) {
	var c AuthConf
	var err error
	if c.Admins, err = ParseLogins(AuthAdminsVar, admins); err != nil {
		return AuthConf{}, err
	}
	if c.Users, err = ParseLogins(AuthUsersVar, users); err != nil {
		return AuthConf{}, err
	}
	for _, h := range strings.Split(localHosts, ",") {
		if h = strings.TrimSpace(h); h == "" {
			continue
		}
		n, ok := normHost(h)
		if !ok {
			return AuthConf{}, fmt.Errorf("%s : hôte %q invalide", AuthLocalHostsVar, h)
		}
		c.LocalHosts = append(c.LocalHosts, n)
	}
	return c, nil
}

// LoadAuthConf : lit les variables d'environnement.
func LoadAuthConf() (AuthConf, error) {
	return ParseAuthConf(os.Getenv(AuthAdminsVar), os.Getenv(AuthUsersVar), os.Getenv(AuthLocalHostsVar))
}

// LocalEnabled : le compte local est admis sur au moins un hôte.
func (c AuthConf) LocalEnabled() bool { return len(c.LocalHosts) > 0 }

var hostRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// normHost : hôte comparable (m2) — minuscules, port numérique retiré, UN point final retiré ; "" et false si illisible
// (espace, « @ », « # », « / », crochets, point final double, port non numérique).
func normHost(reqHost string) (string, bool) {
	h := reqHost
	if i := strings.LastIndex(h, ":"); i >= 0 {
		port := h[i+1:]
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", false
		}
		h = h[:i]
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if h == "" || strings.Contains(h, "..") || !hostRE.MatchString(h) {
		return "", false
	}
	return h, true
}

// localAdmitted : admin@local est admis pour l'hôte de la requête (en-tête Host) : égalité stricte après normalisation.
func (c AuthConf) localAdmitted(reqHost string) bool {
	h, ok := normHost(reqHost)
	if !ok {
		return false
	}
	for _, a := range c.LocalHosts {
		if a == h {
			return true
		}
	}
	return false
}

// Identify : identité d'une requête d'après les valeurs de l'en-tête X-Forwarded-User (toutes) et l'en-tête Host. Refus :
// kind = RefusalIdentity (401 : absent, vide, invalide, en plusieurs exemplaires) ou RefusalUser (403 : login connu d'aucune
// liste, ou compte local hors des hôtes admis).
func (c AuthConf) Identify(userHeader []string, reqHost string) (id Principal, refusal string) {
	if len(userHeader) != 1 {
		return Principal{}, RefusalIdentity
	}
	v := strings.TrimSpace(userHeader[0])
	switch {
	case v == LocalAdminLogin:
		if !c.localAdmitted(reqHost) {
			return Principal{}, RefusalUser
		}
		return Principal{Login: v, Role: RoleAdmin}, ""
	case !loginRE.MatchString(v):
		return Principal{}, RefusalIdentity
	}
	l := strings.ToLower(v)
	switch {
	case c.Admins[l]:
		return Principal{Login: l, Role: RoleAdmin}, ""
	case c.Users[l]:
		return Principal{Login: l, Role: RoleUser}, ""
	}
	return Principal{}, RefusalUser
}

// AccountCandidate : login d'une requête non listée à confier au registre (accounts.md §4) — exactement une valeur de
// forme GitHub valide, ni le compte local, ni un login des listes. ok faux : le refus d'Identify reste inchangé.
func (c AuthConf) AccountCandidate(userHeader []string) (login string, ok bool) {
	if len(userHeader) != 1 {
		return "", false
	}
	v := strings.TrimSpace(userHeader[0])
	if v == LocalAdminLogin || !loginRE.MatchString(v) {
		return "", false
	}
	l := strings.ToLower(v)
	if c.Admins[l] || c.Users[l] {
		return "", false
	}
	return l, true
}

// StartRefusal : refus de démarrer du mode proxy (contracts/auth.md §2) ; "" si admis. loopback : écoute en boucle locale ;
// pub : adresse publique (CL_WEB_URL / --url).
func (c AuthConf) StartRefusal(loopback bool, pub *PublicURL) string {
	switch {
	case !loopback:
		return "accès proxy : écoute en boucle locale exigée (le proxy d'authentification est le seul client)"
	case pub == nil || !pub.HTTPS():
		return "accès proxy : adresse publique https exigée (CL_WEB_URL)"
	case len(c.Admins) == 0 && !c.LocalEnabled():
		return "accès proxy : aucun administrateur (CL_AUTH_ADMINS ou compte local)"
	}
	return ""
}

// ParseAltURLs : CL_WEB_ALT_URLS — autres adresses publiques admises (virgules), mêmes règles que CL_WEB_URL.
func ParseAltURLs(raw string) ([]PublicURL, error) {
	var out []PublicURL
	for _, e := range strings.Split(raw, ",") {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		p, err := ParsePublicURL(e)
		if err != nil {
			return nil, fmt.Errorf("%s : %v", WebAltURLsVar, err)
		}
		if !p.HTTPS() {
			return nil, fmt.Errorf("%s : %q : https exigé", WebAltURLsVar, e)
		}
		out = append(out, p)
	}
	return out, nil
}

// ── Classement des méthodes d'appel (contracts/auth.md §4, addendum 2) ──────────────────────────────────────────────

// Class : classe d'une méthode d'appel de l'interface.
type Class int

const (
	ClassR1          Class = iota // serveur et options globales : admin seulement (méthode non classée : ici aussi, échec fermé)
	ClassProject                  // projets et backends : libre pour un user
	ClassRead                     // lecture
	ClassTerminal                 // terminaux
	ClassProxyDenied              // refusé en mode proxy, tous rôles
)

var methodClass = map[string]Class{}

// r1Methods : méthodes R1 par nature (configSave / configApply : R1 selon le fichier, ConfigKindR1 / AdminFieldsChanged).
var r1Methods = map[string]bool{"configSave": true, "configApply": true, "backendSecretSet": true, "backendSecretDelete": true,
	"backendKnownHostsSet": true, "relaunch": true, "login": true, "accountList": true, "accountDecide": true, "accountSetRole": true, "accountSetState": true,
	"accountRevoke": true, "accountStopProjects": true, "accountForget": true, "accountSetLimits": true, "accountSetAllowPrivate": true,
	"containerSecurityGet": true, "containerSecuritySetDefault": true, "containerSecuritySetIdentity": true}

func init() {
	for m := range r1Methods { // configSave / configApply : R1 ou projet selon le fichier ; classés « R1 » ici (échec fermé)
		methodClass[m] = ClassR1
	}
	for _, m := range []string{"create", "createCancel", "projectSettings", "projectApply", "envTrustAnswer",
		"initProposalAnswer", "projectMove", "projectMoveResume", "projectMoveAbort", "categoryCreate", "backendTest",
		"backendHostScan", "open", "reattach", "refreshProject", "forceClose", "forceCloseConfirm", "close", "closeConfirm",
		"detach", "refresh", "rescan", "teamToggle", "relayout", "select", "cardsFor", "setPrefs", "setTheme", "dismiss", "alert",
		"userBackendAdd", "userBackendRemove", "backendCompanionRecreate", "projectPurge", "projectDelete", "githubTokenMode", "githubPatSet", "githubPatDelete", "claudeTokenSet", "claudeTokenDelete", "claudeUsageRefresh", "projectClaudeTokenSet", "projectClaudeTokenDelete", "projectClaudeNoTokenSet", "projectGithubTokenSet", "projectGithubTokenDelete"} {
		methodClass[m] = ClassProject
	}
	for _, m := range []string{"init", "clientInfo", "diag", "tools", "newInfo", "projectMoveInfo", "projectDeleteInfo", "envTrustInfo", "projectBases",
		"projectCategories", "configFiles", "configOpen", "configValidate", "configModel", "backendStates", "userResourcesInfo", "launcherInfo", "backendSecretGet", "githubTokenStatus", "claudeTokenStatus", "projectClaudeTokenStatus", "projectGithubTokenStatus"} {
		methodClass[m] = ClassRead
	}
	for _, m := range []string{"termInput", "launchInput", "resizePane", "termResize", "termFocus", "termZoom", "termSync"} {
		methodClass[m] = ClassTerminal
	}
	for _, m := range []string{"quit", "webUIOpen", "webUIRegen", "clipboardRead", "clipboardWrite", "teamAgentSet", "secretReveal"} {
		methodClass[m] = ClassProxyDenied
	}
}

// ClassOf : classe d'une méthode ; known faux = méthode non classée (traitée comme R1, un test énumère le dispatch).
func ClassOf(method string) (c Class, known bool) {
	c, known = methodClass[method]
	if !known {
		return ClassR1, false
	}
	return c, true
}

// ClassifiedMethods : toutes les méthodes classées (tests).
func ClassifiedMethods() []string {
	out := make([]string, 0, len(methodClass))
	for m := range methodClass {
		out = append(out, m)
	}
	return out
}

// R1Method : l'appel est, au moins pour certains arguments, une écriture réservée à l'administrateur (configSave et
// configApply : voir ConfigR1 pour le fichier visé). Méthode non classée : R1.
func R1Method(method string) bool {
	c, _ := ClassOf(method)
	return c == ClassR1
}

// proxyDenied : méthodes du classement refusées en proxy (tous rôles), triées — source unique : methodClass.
func proxyDenied() []string {
	var out []string
	for m, c := range methodClass {
		if c == ClassProxyDenied {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

// r1Deny : méthodes R1 refusées à un client non administrateur, triées ; configSave / configApply par fichier de config R1
// (« méthode:kind ») — source unique : r1Methods et ConfigKindR1.
func r1Deny() []string {
	var out []string
	for m := range r1Methods {
		if m == "configSave" || m == "configApply" {
			for _, k := range configR1Kinds {
				out = append(out, m+":"+k)
			}
			continue
		}
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// configR1Kinds : fichiers de configuration dont l'écriture est R1 d'office.
var configR1Kinds = []string{string(ConfConf), string(ConfLauncherEnv), "hub"}

// R1 par fichier de configuration (kind → R1 pour configSave / configApply) : config.conf, env.yaml du launcher, hub : R1 ;
// project-env : projet ; backends.yaml : R1 seulement si un champ R1 change (AdminFieldsChanged) — décidé par l'appelant.
func ConfigKindR1(kind string) bool {
	for _, k := range configR1Kinds {
		if kind == k {
			return true
		}
	}
	return false
}

// R1Allowed : un client web de ce mode et de ce rôle peut-il appeler une méthode R1 ? (fenêtre native : toujours, sans appel)
func R1Allowed(access string, id *Principal) bool {
	switch access {
	case AccessProxy:
		return id != nil && id.Role == RoleAdmin
	case AccessNone:
		return false
	}
	return true // jeton : le jeton désigne le propriétaire du poste
}

// AccessInfo : champ « access » d'init et de clientInfo (contracts/auth.md §3) — seule source du grisage côté client.
type AccessInfo struct {
	Mode                string   `json:"mode"`
	Role                string   `json:"role,omitempty"`
	Deny                []string `json:"deny"`
	BackendsAdminFields bool     `json:"backendsAdminFields"`
}

// AccessFor : capacités d'un client web selon le mode d'accès et l'identité.
func AccessFor(mode string, id *Principal) AccessInfo {
	if mode == "" {
		mode = AccessToken
	}
	r1 := r1Deny()
	ai := AccessInfo{Mode: mode, Deny: []string{}}
	switch mode {
	case AccessProxy:
		if id != nil {
			ai.Role = id.Role
		}
		if !R1Allowed(mode, id) {
			ai.Deny = append(ai.Deny, r1...)
			ai.BackendsAdminFields = true
		}
		ai.Deny = append(ai.Deny, proxyDenied()...)
	case AccessNone:
		ai.Deny = append(ai.Deny, r1...)
		ai.BackendsAdminFields = true
	}
	return ai
}

// ── Arguments JSON : une seule lecture possible (CRIT-1) ─────────────────────────────────────────────────────────────

// StrictJSONArgs : refuse un document JSON dont un objet (à toute profondeur) porte deux clés égales — à la casse près, comme
// le décodeur de encoding/json qui les confond : la décision R1 et l'exécution ne peuvent lire des valeurs différentes.
func StrictJSONArgs(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := strictValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); err == nil {
		return fmt.Errorf("arguments invalides : données après la valeur")
	}
	return nil
}

// foldKey : clé pliée comme le fait encoding/json pour rapprocher une clé d'un champ (pliage simple de Unicode : « ſ » et
// « K » (Kelvin) se rapprochent de « s » et « k »). Chaque rune est ramenée au plus petit représentant de son orbite.
func foldKey(k string) string {
	var b strings.Builder
	for _, r := range k {
		min := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < min {
				min = f
			}
		}
		b.WriteRune(min)
	}
	return b.String()
}

func strictValue(dec *json.Decoder) error {
	t, err := dec.Token()
	if err != nil {
		return fmt.Errorf("arguments invalides : %v", err)
	}
	d, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	switch d {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return fmt.Errorf("arguments invalides : %v", err)
			}
			k, _ := kt.(string)
			lk := foldKey(k)
			if seen[lk] {
				return fmt.Errorf("arguments invalides : clé en double (« %s »)", k)
			}
			seen[lk] = true
			if err := strictValue(dec); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			if err := strictValue(dec); err != nil {
				return err
			}
		}
	}
	_, err = dec.Token() // } ou ]
	return err
}

// BackendTestNeedsAdmin : un backendTest d'un client non administrateur doit-il être refusé (R1) ? Un backend DÉJÀ déclaré ne
// se teste qu'avec ses champs de connexion et R1 tels que déclarés ; un backend nouveau ne porte aucun champ R1 (kubeconfig,
// context, namespace, volumes, type host, clés de pod sensibles) — sinon le test utiliserait, depuis le pod du launcher, un
// contexte, un hôte ou une clé du coffre d'un autre backend.
func BackendTestNeedsAdmin(declared []BackendEntry, in BackendEntry) bool {
	r1 := func(e BackendEntry) string {
		pod := map[string]any{}
		for _, k := range adminPodKeys {
			if v, ok := e.Pod[k]; ok {
				pod[k] = v
			}
		}
		var kc any = e.Kubeconfig
		if kc == nil || kc == "" || kc == false {
			kc = nil
		}
		var vols any
		if len(e.Volumes) > 0 {
			vols = e.Volumes
		}
		b, _ := json.Marshal([]any{kc, e.Context, e.Namespace, vols, e.Type == "host", pod})
		return string(b)
	}
	conn := func(e BackendEntry) string { // champs de connexion : choisis par l'utilisateur pour un nouveau backend seulement
		hs := e.Hosts
		if len(hs) == 0 {
			hs = nil
		}
		b, _ := json.Marshal([]any{e.Host, hs, e.Pool, e.Engine, e.EngineHost})
		return string(b)
	}
	var zero BackendEntry
	for _, d := range declared {
		if d.Name == in.Name {
			return r1(d) != r1(in) || conn(d) != conn(in)
		}
	}
	return r1(zero) != r1(in)
}
