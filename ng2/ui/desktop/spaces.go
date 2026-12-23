package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/internal/tun"
)

// Routage par identité (contracts/user-backends.md §9, #255).
//
// Une identité = un espace. L'administrateur (compte local compris) garde l'App actuelle (la racine). Chaque autre
// utilisateur a SA propre instance d'état d'interface (userSpace), créée à sa première requête et libérée 10 minutes après
// son dernier client : ses évènements ne partent qu'à ses flux (emitTo), ses appels n'atteignent que son espace.
//
// L'instance d'un utilisateur n'a PAS de projets en v7.1.0 LOT-2 (ils viendront de ses backends, LOT-3.2) et n'appelle jamais
// les fonctions de core qui lisent l'espace de l'admin (backends.yaml, coffre, projects.json de la racine) : seules les
// méthodes de la liste userMethods existent, toutes limitées à users/<uid>/. Toute autre méthode est refusée.

// spaceIdle : durée sans client au-delà de laquelle l'instance d'un utilisateur est libérée.
var spaceIdle = tun.Of(10 * time.Minute)

// msgNoSpaceMethod : méthode absente de l'espace d'un utilisateur.
const msgNoSpaceMethod = "indisponible dans votre espace"

// userSpace : l'état d'interface d'un utilisateur.
type userSpace struct {
	// compte ADMIN (J3, #290) : l'instance « mandataire » d'un compte admin n'a ni backends ni projets, seulement la lecture de sa consommation avec SON jeton collé ; ces crochets la branchent
	storeFn   func() core.ClaudeStore // coffre du jeton du compte
	refreshFn func() int              // USAGE_REFRESH_SEC du launcher
	openFn    func() bool             // un projet est ouvert
	notifyFn  func()                  // l'état d'interface a changé
	acctKey   string                  // clé du cache partagé (le compte)
	audit     func(core.AuditEntry)   // audit des changements d'état des backends (#259)
	// limites par compte (#246) : posé par le serveur web en mode proxy (nil : mode poste, pas de limite de projets en marche)
	limitsFn func(uid string) (maxProjects, maxRunning int)
	limMu    sync.Mutex     // verrou de démarrage par identité (limites)
	limLast  *LimitsView    // derniers compteurs lus sur une découverte en cache
	startRes map[string]int // démarrages réservés (création, F5, ouverture) : comptés « en marche » jusqu'à leur fin
	sp       core.Identity
	refMu    sync.Mutex // dernière cause de refus des backends propres déjà auditée (#445)
	refCause string
	login    string // login à la création ; un renommage le remplace dans loginNow (lire par loginName)
	loginNow atomic.Pointer[string]
	// clients : flux d'évènements ouverts ; last : dernière activité (ns Unix) — la libération compte depuis le dernier de l'un ou de l'autre
	clients   atomic.Int32
	lastCards sync.Map // id de projet → dernière carte lue (renvoi immédiat de la carte Team)
	onSelect  func(id string)
	webUI     func() WebUIState // identité du poste : état de l interface web de la coque (nil ailleurs)
	last      atomic.Int64
	prefsMu   sync.Mutex
	// backendTest : 6 par minute (tmu, tests) et un seul à la fois (testing)
	tmu          sync.Mutex
	tests        []time.Time
	testing      atomic.Bool
	secrets      []time.Time // backendSecretSet : même plafond par minute que backendTest
	verifs       []time.Time // vérifications de jeton auprès d'un service externe (PAT GitHub, jeton claude) : plafond dédié, plus bas
	gate         *core.UserGate
	jobMu        sync.Mutex
	job          *createJob
	proposedMu   sync.Mutex
	proposed     map[string]bool
	attnOnce     sync.Once
	comp         companionRun // dernière passe de réconciliation du compagnon de fichiers (#363) ; la boucle est celle du serveur (companionSup, #381)
	cfgMu        sync.Mutex   // configuration de base de l'espace en cache (baseConfig)
	cfgBase      core.Config
	cfgAt        time.Time
	rowsMu       sync.Mutex
	rowsLast     []userRow  // dernières lignes de projets lues (état émis pendant une lecture lente)
	cfgMtime     time.Time  // date de config.json à la dernière lecture : une édition extérieure la change, la copie est relue aussitôt
	modeMu       sync.Mutex // choix du jeton lu en cache (githubModeCached)
	modeVal      string
	modeAt       time.Time
	ghNoticeProj map[string]string // kind → chemin du projet concerné (#311), sous tabs.mu
	ghNotices    map[string]string // bandeaux nommés de la dernière ouverture (kind github-… → texte), sous tabs.mu
	usageCache   userUsageCache    // consommation de l'utilisateur, lue par le launcher avec son jeton claude (#286)
	resumeCache  userResumeCache   // dernière conversation par projet (icône ↺, #281)
	msCache      userMsCache       // milestones par projet (REST GitHub, #281)
	refSt        refreshState      // fin du dernier ⟳ et dernière lecture de chaque étape, par projet (#448)
	snapMu       sync.Mutex        // snaps : instantané des projets par backend (#398)
	snaps        map[string]*snapCache
	teams        map[string]*snapCache // config de team par backend (TTL 5 s, #419)
	loginMu      sync.Mutex            // login : connexion /login vue par le compagnon, par backend (cache 60 s, #416)
	credLogin    map[string]claudeLoginEntry
	ghOAuth      core.MemToken // jeton de la connexion (X-Forwarded-Access-Token) : mémoire seulement, effacé à la libération de l'instance (#281)
	doneOnce     sync.Once
	done         chan struct{}               // fermé quand l'instance est libérée (arrête le relevé « teamleader en attente »)
	attn         map[string]core.Attention   // attentes en cours, par projet (mu : tabs.mu)
	tabs         userTabs                    // onglets (terminaux) de cette instance
	proj         userProjects                // découverte des projets par backend (cache 10 s)
	emit         func(name string, data any) // évènements de CETTE identité seulement (jamais une diffusion commune)
	// emitClient : évènement aux seuls flux d'UN client (navigateur ou fenêtre native) de cette identité — cards et team (#260) ; nil : repli sur emit (tests directs)
	emitClient func(client, name string, data any)
	cfgs       []time.Time // configOpen / Model / Validate / Save / Apply (analyse YAML et DNS) : plafond généreux (audit m9)
}

func (u *userSpace) touch() { u.last.Store(time.Now().UnixNano()) }

func (u *userSpace) idleSince(now time.Time) time.Duration {
	if u.clients.Load() > 0 {
		return 0
	}
	return now.Sub(time.Unix(0, u.last.Load()))
}

// spaceHub : instances des utilisateurs, par espace.
type spaceHub struct {
	mu     sync.Mutex
	m      map[string]*userSpace
	emitTo func(uid, name string, data any) // évènements d'une identité (web.go)
	// emitToClient : évènements d'un seul client d'une identité (cards, team ; web.go)
	emitToClient func(uid, client, name string, data any)
	onSelect     func(id string)                                // sélection de l'identité du poste (client web compris) : la coque la suit
	webUI        func() WebUIState                              // état de l'interface web servie par la coque (fenêtre ou « desktop --web ») : seule l'identité du poste le reflète
	audit        func(core.AuditEntry)                          // journal d'audit du serveur (mode proxy) ; nil sans journal
	gate         *core.UserGate                                 // plafonds par utilisateur (40 exec, 4 flux) : ceux de CE serveur, jamais partagés entre deux serveurs (tests)
	limits       func(uid string) (maxProjects, maxRunning int) // limites effectives d'un compte (registre + défauts), mode proxy ; nil ailleurs
}

// get : l'instance de l'espace sp (créée à la première requête).
// gateOf : plafonds de l'utilisateur ; jamais nil (userSpace construit hors spaceHub.get).
func (u *userSpace) gateOf() *core.UserGate {
	if u.gate == nil {
		u.gate = core.NewUserGate()
	}
	return u.gate
}

func (h *spaceHub) get(sp core.Identity, login string) *userSpace {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.m == nil {
		h.m = map[string]*userSpace{}
	}
	u := h.m[sp.ID]
	if u == nil {
		if h.gate == nil {
			h.gate = core.NewUserGate()
		}
		u = &userSpace{sp: sp, login: login, gate: h.gate, audit: h.audit, limitsFn: h.limits, done: make(chan struct{})}
		spacesByUID.Store(sp.ID, u)
		if sp.ID == core.StationIdentity().ID {
			u.webUI, u.onSelect = h.webUI, h.onSelect
		}
		if h.emitTo != nil {
			emitTo, uid := h.emitTo, sp.ID
			u.emit = func(name string, data any) { emitTo(uid, name, data) }
		}
		if h.emitToClient != nil {
			emitToClient, uid := h.emitToClient, sp.ID
			u.emitClient = func(client, name string, data any) { emitToClient(uid, client, name, data) }
		}
		h.m[sp.ID] = u
	}
	if u.loginName() != login { // un login renommé garde son espace (même identifiant numérique) ; écrit seulement s'il change, lu partout par loginName
		u.loginNow.Store(&login)
	}
	u.touch()
	return u
}

// peek : l'instance vivante de l'identité, ou nil (jamais créée).
func (h *spaceHub) peek(uid string) *userSpace {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.m[uid]
}

// gateNow : les plafonds communs du hub (créés à la demande).
func (h *spaceHub) gateNow() *core.UserGate {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gate == nil {
		h.gate = core.NewUserGate()
	}
	return h.gate
}

// reap : libère les instances sans client depuis plus de spaceIdle ; rend le nombre libéré.
func (h *spaceHub) reap(now time.Time) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for uid, u := range h.m {
		if u.idleSince(now) > spaceIdle.Get() {
			delete(h.m, uid)
			spacesByUID.Delete(uid)
			u.ghOAuth.Clear() // le jeton de la connexion ne survit pas à l'instance
			go u.closeTerms() // sessions gardées dans les conteneurs ; seuls les clients tmux sont détachés
			n++
		}
	}
	return n
}

// release : libère l'instance de l'identité uid (changement de rôle ou d'état) ; rend vrai si elle existait.
func (h *spaceHub) release(uid string) bool {
	h.mu.Lock()
	u := h.m[uid]
	if u != nil {
		delete(h.m, uid)
		spacesByUID.Delete(uid)
		u.ghOAuth.Clear()
	}
	h.mu.Unlock()
	if u != nil {
		go u.closeTerms() // sessions gardées dans les conteneurs ; seuls les clients tmux sont détachés
	}
	return u != nil
}

// revokeIdentity : le rôle ou l'état de l'identité uid a changé — son instance est relâchée et tous ses flux /api/events
// sont fermés : le navigateur se ré-amorce et la requête suivante est jugée sur le nouvel état (accounts.md §2).
func (w *webBridge) revokeIdentity(uid string) {
	if uid == "" || uid == core.LocalAdminID {
		return
	}
	w.spaces.release(uid)
	w.dropUID(uid)
}

// releaseAll : à l'arrêt du serveur, toutes les instances sont libérées — clients tmux détachés, boucles de rattachement (#259) et de fond arrêtées ; les sessions des conteneurs continuent.
func (h *spaceHub) releaseAll() {
	h.mu.Lock()
	us := make([]*userSpace, 0, len(h.m))
	for uid, u := range h.m {
		delete(h.m, uid)
		spacesByUID.Delete(uid)
		u.ghOAuth.Clear()
		us = append(us, u)
	}
	h.mu.Unlock()
	deadline := time.Now().Add(10 * time.Second) // une seule échéance pour tous les utilisateurs (pas 10 s chacun, en séquence)
	for _, u := range us {
		u.closeTerms()
		// pas de Prober.Wait : son Add concurrent d'un Wait est une course ; les corps de sondage sont des probeOnce, comptés ci-dessous
		u.proj.probing.waitIdle(deadline) // lectures de backend en cours : finies avant de rendre la main
	}
}

// count : instances vivantes (tests).
func (h *spaceHub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.m)
}

// spacesByUID : uid → *userSpace (destinataires des notifications du hub).
var spacesByUID sync.Map

// reapEvery : cadence du balayage des instances inactives.
var reapEvery = tun.Of(time.Minute)

// runReaper : balaie jusqu'à ce que stop soit fermé.
func (h *spaceHub) runReaper(stop <-chan struct{}) {
	t := time.NewTicker(reapEvery.Get())
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			h.reap(now)
		}
	}
}

// userMethods : méthodes de l'espace d'un utilisateur (toutes limitées à son espace). Les autres sont refusées.
var userMethods = map[string]bool{
	"clientInfo": true, "init": true, "setPrefs": true, "setTheme": true,
	"configFiles": true, "configOpen": true, "configValidate": true, "configSave": true,
	"configModel": true, "configApply": true, "backendStates": true, "userResourcesInfo": true,
	"backendSecretSet": true, "backendSecretGet": true, "backendSecretDelete": true, "backendTest": true, "backendKnownHostsSet": true, "backendHostScan": true,
	"userBackendAdd": true, "userBackendRemove": true, "backendCompanionRecreate": true,
	"githubTokenStatus": true, "githubTokenMode": true, "githubPatSet": true, "githubPatDelete": true,
	"claudeTokenStatus": true, "claudeTokenSet": true, "claudeTokenDelete": true, "claudeUsageRefresh": true,
	"projectClaudeTokenStatus": true, "projectClaudeTokenSet": true, "projectClaudeTokenDelete": true, "projectClaudeNoTokenSet": true, "projectGithubTokenStatus": true, "projectGithubTokenSet": true, "projectGithubTokenDelete": true,
	"select": true, "cardsFor": true, "refresh": true, "refreshProject": true, "projectPurge": true, "open": true, "close": true, "detach": true, "forceClose": true, "closeConfirm": true, "forceCloseConfirm": true, "envTrustAnswer": true, "termInput": true, "termResize": true, "termFocus": true, "termZoom": true, "resizePane": true, "launchInput": true, "termSync": true, "projectMove": true, "projectDelete": true, "projectDeleteInfo": true, "newInfo": true, "projectBases": true, "projectCategories": true, "categoryCreate": true, "create": true, "createCancel": true, "initProposalAnswer": true,
	"projectSettings": true, "projectApply": true, "teamAgentSet": true,
	"tools": true, "teamToggle": true, "envTrustInfo": true, "projectMoveInfo": true, "projectMoveResume": true, "projectMoveAbort": true, "reattach": true, "rescan": true, "relayout": true,
}

// dispatch : un appel de l'utilisateur. L'identité (c.User) n'est jamais celle d'une autre instance : l'instance est choisie
// par le serveur d'après l'en-tête de la requête, jamais d'après les arguments.
func (u *userSpace) dispatch(c webCall, method string, raw json.RawMessage) (any, error) {
	u.touch()
	// règle R1 inchangée (v7.0.0) : une écriture réservée à l'admin répond « forbidden », jamais « indisponible ». Seule
	// exception : configSave et configApply du backends.yaml de SON espace
	forbidden := map[string]any{"ok": false, "forbidden": core.RoleAdmin, "msg": msgR1}
	if cls, _ := core.ClassOf(method); cls == core.ClassR1 && !(u.sp.IsAdmin() && core.R1Allowed(c.Access, c.User)) { // identité admin : R1 permise par le mode d'accès (R1Allowed), sinon règle de l'utilisateur
		if method == "configSave" || method == "configApply" {
			var in struct{ Kind, Content string }
			switch _ = json.Unmarshal(raw, &in); core.ConfigKind(in.Kind) {
			case core.ConfBackends: // son propre fichier : libre, sauf les champs R1 (configApply : vérifiés sur le contenu produit)
				if !u.sp.IsAdmin() && method == "configSave" && core.UserSSHRefused([]byte(in.Content)) { // ssh : refus clair (P13), pas un refus R1
					return map[string]any{"invalid": true, "problems": u.sp.ValidateBackends([]byte(in.Content))}, nil
				}
				if !u.sp.IsAdmin() && method == "configSave" && core.UserAdminFields([]byte(in.Content)) {
					return forbidden, nil
				}
				if method == "configSave" {
					if ps := core.JSONSyntaxProblems([]byte(in.Content)); ps != nil { // texte JSON invalide : sa ligne, rien n'est écrit (#408)
						return map[string]any{"invalid": true, "problems": ps}, nil
					}
				}
			case core.ConfConf, core.ConfLauncherEnv: // SES réglages (config.json › conf) et SON env.yaml commun : libres, les clés sont filtrées côté serveur (§7 bis)
			case core.ConfProjectEnv: // pas de projet dans son espace (LOT-3.2) : ni refus R1 ni écriture
				return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
			default:
				return forbidden, nil
			}
		} else if !secretUserOK(method, raw) { // kubeconfig / TLS de SON backend dans SON coffre : libre (clés ssh, known_hosts : admin)
			return forbidden, nil
		}
	}
	if method == "clipboardRead" || method == "clipboardWrite" { // comme l'admin en navigateur : jamais le presse-papiers du serveur, le navigateur prend le relais (#155)
		return clipboardUnavailable(), nil
	}
	if !userMethods[method] {
		return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
	}
	switch method {
	case "backendSecretSet", "backendSecretGet", "backendSecretDelete", "backendKnownHostsSet", "backendHostScan":
		return u.secretCall(c, method, raw)
	case "backendTest":
		return u.backendTest(c, raw)
	case "githubTokenStatus", "githubTokenMode", "githubPatSet", "githubPatDelete":
		return u.githubCall(c, method, raw)
	case "claudeTokenStatus", "claudeTokenSet", "claudeTokenDelete", "claudeUsageRefresh":
		return u.claudeCall(c, method, raw)
	case "projectClaudeTokenStatus", "projectClaudeTokenSet", "projectClaudeTokenDelete", "projectClaudeNoTokenSet":
		return u.projectClaudeCall(c, method, raw)
	case "projectGithubTokenStatus", "projectGithubTokenSet", "projectGithubTokenDelete":
		return u.projectGithubCall(c, method, raw)
	case "select", "cardsFor", "refresh", "refreshProject", "projectPurge", "open", "close", "detach", "forceClose", "closeConfirm", "forceCloseConfirm", "envTrustAnswer", "termInput", "termResize", "termFocus", "termZoom", "resizePane", "launchInput", "termSync", "projectMove", "projectDelete", "projectDeleteInfo", "newInfo", "projectBases", "projectCategories", "categoryCreate", "create", "createCancel", "initProposalAnswer", "projectSettings", "projectApply", "tools", "projectMoveInfo", "projectMoveResume", "projectMoveAbort", "reattach", "rescan", "relayout", "envTrustInfo", "teamToggle", "teamAgentSet":
		return u.projectCall(c, method, raw)
	case "userBackendAdd":
		return u.backendAdd(c, raw)
	case "userBackendRemove":
		return u.backendRemove(c, raw)
	case "backendCompanionRecreate":
		return u.backendCompanionRecreate(c, raw)
	case "userResourcesInfo": // #438 : boîte « Ressources et utilisateur des conteneurs » de Mes paramètres › Défauts
		return u.userResourcesInfo()
	case "backendStates": // pas de sondage des backends ici ; seuls les secrets manquants sont dits (code secret_missing)
		return map[string]any{"states": u.backendStatesUser(), "load": map[string]any{}}, nil
	case "clientInfo":
		out := map[string]any{"remote": c.Remote, "access": userAccess(c), "space": u.info()}
		if ui := c.userInfo(); ui != nil {
			out["user"] = ui
		}
		return out, nil
	case "init":
		st := u.snapshotBounded(initRowsWait)
		st.Selected = u.selOf(c.Client) // la sélection de CE client (navigateur) : jamais celle d'un autre (#260)
		out := map[string]any{"state": st, "cards": nil, "help": helpData(), "prefs": u.prefs(), "server": serverInfo(),
			"access": userAccess(c), "space": u.info()}
		if ui := c.userInfo(); ui != nil {
			out["user"] = ui
		}
		return out, nil
	case "setPrefs":
		var patch map[string]any
		if err := json.Unmarshal(raw, &patch); err != nil {
			return nil, fmt.Errorf("setPrefs : %v", err)
		}
		return u.setPrefs(patch)
	case "setTheme":
		return nil, nil // le thème d'une fenêtre native n'existe pas ici ; la préférence passe par setPrefs
	}
	var in struct {
		Kind    string              `json:"kind"`
		Path    string              `json:"path"`
		Content string              `json:"content"`
		MTime   string              `json:"mtime"`
		Changes []core.ConfigChange `json:"changes"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, fmt.Errorf("%s : arguments invalides : %v", method, err)
		}
	}
	if method != "configFiles" {
		if msg := u.admitCfg(time.Now()); msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
	}
	// éditeur de configuration : un seul fichier, le backends.yaml de l'espace ; aucun chemin venu du client
	kind := core.ConfigKind(in.Kind)
	if method != "configFiles" && kind != core.ConfBackends && !userKindServed(kind) {
		return nil, fmt.Errorf("%s : rubrique %s réservée à l'administrateur", method, shortKind(in.Kind))
	}
	if in.Path != "" {
		return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
	}
	if method != "configFiles" && userKindServed(kind) {
		return u.userKindCall(c, method, kind, in.Content, in.MTime, in.Changes)
	}
	switch method {
	case "configFiles":
		return []core.ConfigFile{u.backendsFile(), u.userConfFile(), u.userEnvFile()}, nil
	case "configOpen":
		return u.configOpen()
	case "configValidate":
		ps := u.sp.ValidateBackends([]byte(in.Content))
		c.noteRefusal(core.FirstProblemCat(ps))
		return map[string]any{"problems": ps, "merged": ""}, nil
	case "configSave":
		return u.configSave(c, in.Content, in.MTime)
	case "configModel":
		return u.configModel()
	case "configApply":
		return u.configApply(c, in.Changes, in.MTime)
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// backendsFile : fichier de l'espace, sans chemin du serveur (le client ne voit jamais l'identifiant de son espace).
func (u *userSpace) backendsFile() core.ConfigFile {
	f := u.sp.BackendsFile()
	f.Path = "backends.json"
	return f
}

func (u *userSpace) configOpen() (ConfigDoc, error) {
	f := u.backendsFile()
	d := ConfigDoc{ConfigFile: f, Problems: []core.ConfigProblem{}}
	if f.Exists {
		b, err := core.ReadBackendsConf(u.sp.BackendsPath())
		if err != nil {
			return d, err
		}
		d.Content, d.MTime = string(b), f.ModTime.Format(time.RFC3339Nano)
	} else {
		d.Content, d.FromTemp = core.ConfigTemplate(core.ConfBackends), true
	}
	if ps := u.sp.ValidateBackends([]byte(d.Content)); ps != nil {
		d.Problems = ps
	}
	return d, nil
}

// configModel : le modèle structuré de SON backends.yaml (éditeur de backends actuel) ; jamais le fichier de l'admin.
func (u *userSpace) configModel() (any, error) {
	d, err := u.configOpen()
	if err != nil {
		return nil, err
	}
	content := d.Content
	if d.FromTemp {
		content = "" // fichier absent : l'exemple commenté n'est pas une configuration
	}
	// problèmes de LECTURE du modèle : les erreurs seulement ; les avertissements (docker sans TLS vérifié…) restent affichés en permanence
	// sur la carte du backend (d'après `tls` du modèle), pas comme un défaut de lecture
	errs := []core.ConfigProblem{}
	for _, p := range d.Problems {
		if p.Severity == core.SevError {
			errs = append(errs, p)
		}
	}
	d.Problems = errs
	model, merr := core.ReadBackendsModel([]byte(content))
	if merr != nil && len(d.Problems) == 0 {
		d.Problems = core.ScrubProblems([]core.ConfigProblem{{Severity: core.SevError, Message: merr.Error()}})
	}
	return map[string]any{"path": d.Path, "mtime": d.MTime, "exists": d.Exists, "problems": d.Problems, "model": model, "secretsMissing": u.secretMessages()}, nil
}

// configApply : changements structurés appliqués à SON backends.yaml, puis enregistrés comme configSave. Un contenu qui touche un
// champ R1 est refusé (forbidden) ; un changement inapplicable donne {invalid, problems}.
func (u *userSpace) configApply(c webCall, changes []core.ConfigChange, mtime string) (any, error) {
	var cur []byte
	if b, err := core.ReadBackendsConf(u.sp.BackendsPath()); err == nil {
		cur = b
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	out, err := core.ApplyConfigChanges(core.ConfBackends, cur, changes)
	if err != nil {
		return map[string]any{"invalid": true, "problems": core.ScrubProblems([]core.ConfigProblem{{Severity: core.SevError, Message: err.Error()}})}, nil
	}
	if !u.sp.IsAdmin() && core.UserSSHRefused(out) {
		return map[string]any{"invalid": true, "problems": u.sp.ValidateBackends(out)}, nil
	}
	if !u.sp.IsAdmin() && core.UserAdminFields(out) {
		return map[string]any{"ok": false, "forbidden": core.RoleAdmin, "msg": msgR1}, nil
	}
	return u.configSave(c, string(out), mtime)
}

func (u *userSpace) configSave(c webCall, content, mtime string) (any, error) {
	var expected time.Time
	if mtime != "" {
		var err error
		if expected, err = time.Parse(time.RFC3339Nano, mtime); err != nil {
			return nil, fmt.Errorf("date d'ouverture invalide : %v", err)
		}
	}
	if msg := u.sp.PoolsSharedProblem(context.Background(), []byte(content)); msg != "" { // pool au volume non partagé : refusé à l'enregistrement (#363, P3)
		return map[string]any{"invalid": true, "problems": []core.ConfigProblem{{Severity: core.SevError, Message: msg}}, "mtime": u.currentMTime()}, nil
	}
	before := ""
	if b, rerr := core.ReadBackendsConf(u.sp.BackendsPath()); rerr == nil {
		before = core.UserResCanonical(b)
	}
	ps, err := u.sp.SaveBackends([]byte(content), expected)
	switch {
	case errors.Is(err, core.ErrConfigConflict):
		cur := ""
		if st, e := os.Stat(u.sp.BackendsPath()); e == nil {
			cur = st.ModTime().Format(time.RFC3339Nano)
		}
		return map[string]any{"conflict": true, "mtime": cur, "problems": ps}, nil
	case errors.Is(err, core.ErrConfigInvalid):
		c.noteRefusal(core.FirstProblemCat(ps))
		// un refus ne modifie RIEN (ni fichier, ni .bak) ; la date actuelle est rendue pour que l'éditeur reste synchronisé
		out := map[string]any{"invalid": true, "problems": ps, "mtime": u.currentMTime()}
		if core.FirstProblemCat(ps) == "hub" { // #438 (P7) : l'uid de l'identité du hub ne se règle pas ici
			out["code"] = "hub"
		}
		return out, nil
	case err != nil:
		return nil, err
	}
	out := map[string]any{"saved": true, "problems": ps, "note": core.ConfigReloadNote(core.ConfBackends)}
	if after := core.UserResCanonical([]byte(content)); after != before { // #438 : niveau U modifié — audit, projets en marche concernés (notice, jamais d'arrêt d'office)
		core.AuditUserResources(u.sp.ID, before, after)
	}
	out["restart"] = u.restartList()
	if st, e := os.Stat(u.sp.BackendsPath()); e == nil {
		out["mtime"] = st.ModTime().Format(time.RFC3339Nano)
	}
	return out, nil
}

// info : ce que l'interface sait de l'espace — jamais l'identifiant numérique ni un chemin du serveur.
func (u *userSpace) info() map[string]any {
	bs, err := u.loadBackends()
	rows := []map[string]any{}
	for _, b := range bs {
		rows = append(rows, map[string]any{"name": b.Name, "type": b.Type})
	}
	// « admin » (ancien champ) dérive de l'identité comme « administration » ; aucun type d'instance « admin » n'existe.
	// administration : la capacité Administration (écrans de la plateforme) est portée par l'identité, pas par un autre type d'instance (contrat v8 §1.3)
	out := map[string]any{"admin": u.sp.IsAdmin(), "administration": u.sp.IsAdmin(), "login": u.loginName(), "backends": rows, "empty": len(rows) == 0}
	if err != nil {
		out["error"] = "backends.yaml : " + err.Error()
	}
	return out
}

// snapshot : état d'interface d'un utilisateur — pas de projets (LOT-3.2), aucune donnée de la racine.
func (u *userSpace) snapshot() userSnapshot {
	return u.snapshotWith(u.rowsMemoized()) // d'abord : la lecture peut être lente ; onglets et message sont pris APRÈS, donc toujours à jour (#275)
}

// snapshotBounded : l'état de `init` n'attend jamais la découverte des backends au-delà de d (un backend qui ne répond pas ne retient pas l'interface) :
// au-delà, les lignes arrivent par l'évènement d'état dès que la lecture aboutit.
func (u *userSpace) snapshotBounded(d time.Duration) userSnapshot {
	ch := make(chan []userRow, 1)
	go func() { ch <- u.rowsMemoized() }()
	select {
	case rows := <-ch:
		return u.snapshotWith(rows)
	case <-time.After(d):
		go func() { <-ch; u.pushState() }()
		u.rowsMu.Lock()
		last := append([]userRow{}, u.rowsLast...) // dernières lignes connues : la liste ne se vide pas le temps d'une lecture lente
		u.rowsMu.Unlock()
		return u.snapshotWith(last)
	}
}

// rowsMemoized : rows(), dont le résultat est gardé pour les états émis pendant une lecture lente.
func (u *userSpace) rowsMemoized() []userRow {
	rows := u.rows()
	u.rowsMu.Lock()
	u.rowsLast = rows
	u.rowsMu.Unlock()
	return rows
}

func (u *userSpace) snapshotWith(rows []userRow) userSnapshot {
	snap := userSnapshot{Snapshot: Snapshot{Version: core.NgName + " " + core.Version(), Tpl: "—", Alerts: []Alert{}, Usage: []UsageRow{}, Rows: []Row{},
		Tabs: u.tabInfos(), Msg: u.tabMsg(), NewJob: u.jobSnap(), Roots: []string{}, OS: goos, Server: serverInfo(), WebUI: WebUIState{State: "on", Server: true, Enabled: true}}, Rows: rows, Limits: u.limitsView()}
	u.fillUserUsage(&snap.Snapshot)
	snap.Alerts = append(u.githubAlerts(), u.backendAlerts()...)
	if u.webUI != nil {
		snap.WebUI = u.webUI()
	}
	return snap
}

func (u *userSpace) prefs() map[string]any {
	st, err := u.sp.LoadSettings()
	if err != nil || st.Display == nil {
		return map[string]any{}
	}
	return st.Display
}

func (u *userSpace) setPrefs(patch map[string]any) (any, error) {
	var out map[string]any
	err := u.sp.UpdateSettings(func(st *core.UserSettings) error { // verrou de config.json : aucune mise à jour perdue face à conf ou au choix du jeton
		if st.Display == nil {
			st.Display = map[string]any{}
		}
		for k, v := range patch {
			if v == nil {
				delete(st.Display, k)
			} else {
				st.Display[k] = v
			}
		}
		out = st.Display
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// userTarget : identifiant court d'un appel R1 refusé pour le journal (kind de configuration ou nom de backend), jamais une valeur.
func userTarget(method string, raw json.RawMessage) string {
	var in struct {
		Kind    string
		Backend json.RawMessage
	}
	_ = json.Unmarshal(raw, &in)
	if method == "configSave" || method == "configApply" {
		return in.Kind
	}
	var name string
	_ = json.Unmarshal(in.Backend, &name)
	return name
}

// shortKind : kind d'une rubrique pour un message — jamais la valeur brute du client (tronquée, entre guillemets échappés).
func shortKind(k string) string {
	if r := []rune(k); len(r) > 24 {
		k = string(r[:24]) + "…"
	}
	return strconv.Quote(k)
}

// secretUserOK : l'appel de coffre vise un secret que l'utilisateur dépose pour son backend : kubeconfig (k8s) ou CA / certificat / clé
// TLS (docker, podman). Clés ssh et known_hosts : admin seulement.
func secretUserOK(method string, raw json.RawMessage) bool {
	var in struct {
		Kubeconfig, CA, Cert, Key, What string
	}
	_ = json.Unmarshal(raw, &in)
	switch method {
	case "backendSecretSet":
		return in.Kubeconfig != "" || in.CA != "" || in.Cert != "" || in.Key != ""
	case "backendSecretDelete":
		return in.What == "kubeconfig" || in.What == "tls"
	}
	return false
}

// secretCall : coffre de l'utilisateur — SON espace seulement (users/<uid>/vault/<backend>/), backend déclaré dans SON backends.yaml.
// Réponses sans contenu, sans chemin, sans identifiant.
func (u *userSpace) secretCall(c webCall, method string, raw json.RawMessage) (any, error) {
	var in struct {
		Backend    string `json:"backend"`
		Kubeconfig string `json:"kubeconfig"`
		CA         string `json:"ca"`
		Cert       string `json:"cert"`
		Key        string `json:"key"`
		What       string `json:"what"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("%s : arguments invalides", method)
	}
	fail := func(msg string) (any, error) { return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil }
	if err := core.CheckUserBackendName(in.Backend); err != nil {
		return fail(err.Error())
	}
	bs, err := u.loadBackends()
	if err != nil {
		return fail("backends.yaml illisible : corriger la déclaration d'abord")
	}
	kind := ""
	for _, b := range bs {
		if b.Name == in.Backend {
			kind = b.Type
		}
	}
	if kind == "ssh" { // backend ssh PROPRE d'une identité admin : clés et known_hosts par le coffre des backends ssh (jamais pour un utilisateur : ssh refusé, P13)
		if !u.sp.IsAdmin() {
			return fail("les backends ssh sont réservés à l'administrateur")
		}
		return u.sshSecretCall(c, method, raw)
	}
	tlsCall := in.CA != "" || in.Cert != "" || in.Key != "" || in.What == "tls"
	switch {
	case kind == "":
		return fail("backend inconnu dans vos réglages : crée-le avec + Ajouter (backend et secret enregistrés ensemble) ou enregistre d'abord sa déclaration (avec kubeconfig: true pour k8s), puis colle le secret")
	case tlsCall && kind != "docker" && kind != "podman":
		return fail("les certificats TLS ne concernent que les backends docker")
	case !tlsCall && method != "backendSecretGet" && kind != "k8s":
		return fail("le kubeconfig ne concerne que les backends k8s")
	}
	w := core.SecretWrite{Source: "navigateur", User: c.userLabel()}
	if method == "backendSecretSet" { // analyse YAML 64 Kio et DNS : même plafond que backendTest (audit m4)
		if msg := u.admitSecret(time.Now()); msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
	}
	switch method {
	case "backendSecretGet":
		return u.sp.SecretInfo(in.Backend)
	case "backendSecretDelete":
		var err error
		if tlsCall {
			err = u.sp.SecretDeleteTLS(in.Backend, w)
		} else {
			err = u.sp.SecretDeleteKubeconfig(in.Backend, w)
		}
		if err != nil {
			return fail(err.Error())
		}
		return map[string]any{"ok": true}, nil
	}
	if tlsCall {
		infos, err := u.sp.SecretSetTLS(in.Backend, in.CA, in.Cert, in.Key, w)
		if err != nil {
			return fail(err.Error())
		}
		warns := core.TLSExpiryWarnings(infos)
		if warns == nil {
			warns = []string{}
		}
		return map[string]any{"ok": true, "tls": infos, "warnings": warns, "msg": "certificats enregistrés"}, nil
	}
	ctxs, fp, warns, err := u.sp.SecretSetKubeconfig(in.Backend, in.Kubeconfig, w)
	if err != nil {
		return fail(err.Error())
	}
	if warns == nil {
		warns = []string{}
	}
	return map[string]any{"ok": true, "fingerprint": fp, "contexts": ctxs, "warnings": warns, "msg": "kubeconfig enregistré"}, nil
}

// backendTest : test d'un backend de l'utilisateur — 6 par minute au plus et un seul à la fois (S31, D5) ; diagnostic grossier.
func (u *userSpace) backendTest(c webCall, raw json.RawMessage) (any, error) {
	var in struct {
		Backend core.BackendEntry `json:"backend"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("backendTest : arguments invalides")
	}
	if msg := u.admitTest(time.Now()); msg != "" {
		return map[string]any{"ok": false, "status": 429, "msg": msg}, nil
	}
	defer u.testing.Store(false)
	steps := u.sp.TestBackend(in.Backend)
	for _, st := range steps {
		c.noteRefusal(st.Cat)
	}
	return map[string]any{"steps": steps}, nil
}

// admitTest : "" si le test peut partir ; sinon le message du refus 429. Réservé tant que le test tourne (testing).
func (u *userSpace) admitTest(now time.Time) string {
	if !u.testing.CompareAndSwap(false, true) {
		return "429 : un seul test à la fois — un test est déjà en cours"
	}
	u.tmu.Lock()
	defer u.tmu.Unlock()
	keep := u.tests[:0]
	for _, t := range u.tests {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	u.tests = keep
	if max := core.UserTestsPerMinute(); len(u.tests) >= max {
		u.testing.Store(false)
		return fmt.Sprintf("429 : limite atteinte (%d tests par minute)", max)
	}
	u.tests = append(u.tests, now)
	return ""
}

// userSpaceServed : méthodes R1 par nature que l'instance d'un utilisateur sert pourtant dans SON espace (kubeconfig et certificats de
// ses backends) : retirées de access.deny (source unique du grisage de l'interface). backendKnownHostsSet (ssh) reste refusé.
//
// Depuis #281 (cycle 2), config.conf et env.yaml sont SES fichiers (config.json › conf, users/<uid>/env.yaml) : les entrées « méthode:fichier » de configSave et
// configApply les concernant sont retirées aussi — sans quoi l'interface (r1Denied) grise Reprise, Conteneurs, Claude Code… comme « réservé à l'administrateur ».
var userSpaceServed = map[string]bool{"backendSecretSet": true, "backendSecretDelete": true,
	"configSave:config.conf": true, "configApply:config.conf": true, "configSave:env.yaml": true, "configApply:env.yaml": true}

// userAccess : access de l'utilisateur, sans les méthodes que son espace sert.
func userAccess(c webCall) core.AccessInfo {
	ai := c.accessInfo()
	deny := make([]string, 0, len(ai.Deny))
	for _, m := range ai.Deny {
		if !userSpaceServed[m] {
			deny = append(deny, m)
		}
	}
	ai.Deny = deny
	return ai
}

// admitSecret : "" si le dépôt de secret peut partir ; sinon le message 429 (10 fois le plafond de backendTest par minute : un
// collage s'essaie plusieurs fois, mais l'analyse YAML et le DNS ne sont pas illimités).
func (u *userSpace) admitSecret(now time.Time) string {
	u.tmu.Lock()
	defer u.tmu.Unlock()
	keep := u.secrets[:0]
	for _, t := range u.secrets {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	u.secrets = keep
	if max := 10 * core.UserTestsPerMinute(); len(u.secrets) >= max { // 60/min par défaut : les essais d'un collage restent possibles
		return fmt.Sprintf("429 : limite atteinte (%d dépôts de secret par minute)", max)
	}
	u.secrets = append(u.secrets, now)
	return ""
}

// Vérification d'un jeton auprès d'un service externe (GitHub, point de consommation de claude) : l'appel part de l'IP commune du launcher — plafond dédié par
// utilisateur et pour toute la plateforme, refus nommé au-delà SANS appel (limitation collatérale des autres utilisateurs évitée). Variables : réduites par les tests.
var (
	verifyPerUserPerMinute = atomicInt(6)
	verifyGlobalPerMinute  = atomicInt(30)
	verifyGlobalMu         sync.Mutex
	verifyGlobalStamps     []time.Time
)

// admitVerify : "" si la vérification peut partir ; sinon le message 429 nommé.
func (u *userSpace) admitVerify(now time.Time) string {
	u.tmu.Lock()
	defer u.tmu.Unlock()
	return admitVerifyList(&u.verifs, now)
}

// admitVerifyList : plafond par compte (le journal l, tenu par l'appelant) puis plafond global ; ajoute l'appel si admis.
func admitVerifyList(l *[]time.Time, now time.Time) string {
	prune := func(l []time.Time) []time.Time {
		keep := l[:0]
		for _, t := range l {
			if now.Sub(t) < time.Minute {
				keep = append(keep, t)
			}
		}
		return keep
	}
	*l = prune(*l)
	if n := int(verifyPerUserPerMinute.v.Load()); len(*l) >= n {
		return fmt.Sprintf("429 : limite atteinte (%d vérifications de jeton par minute) : réessaie dans un instant", n)
	}
	verifyGlobalMu.Lock()
	defer verifyGlobalMu.Unlock()
	verifyGlobalStamps = prune(verifyGlobalStamps)
	if n := int(verifyGlobalPerMinute.v.Load()); len(verifyGlobalStamps) >= n {
		return "429 : la plateforme vérifie déjà beaucoup de jetons : réessaie dans un instant"
	}
	*l = append(*l, now)
	verifyGlobalStamps = append(verifyGlobalStamps, now)
	return ""
}

type tunedInt struct{ v atomic.Int64 }

func atomicInt(n int) *tunedInt {
	t := &tunedInt{}
	t.v.Store(int64(n))
	return t
}

// noteRefusal : catégorie d'un refus d'hôte, pour l'audit serveur (jamais renvoyée à l'utilisateur).
func (c webCall) noteRefusal(cat string) {
	if c.Note != nil && cat != "" {
		c.Note(cat)
	}
}

// currentMTime : date actuelle du backends.yaml de l'espace ("" s'il n'existe pas).
func (u *userSpace) currentMTime() string {
	if st, err := os.Stat(u.sp.BackendsPath()); err == nil {
		return st.ModTime().Format(time.RFC3339Nano)
	}
	return ""
}

// refusalMap : refus de validation en {ok:false, field, code, msg} ; la raison interne d'un refus d'hôte part à l'audit, jamais à l'utilisateur.
func refusalMap(c webCall, e *core.AddError) map[string]any {
	c.noteRefusal(e.Reason)
	m := map[string]any{"ok": false, "code": e.Code, "msg": e.Msg}
	if e.Field != "" {
		m["field"] = e.Field
	}
	return m
}

// backendAdd : création atomique d'un backend avec ses secrets (contrat §3) ; compte dans le plafond de dépôts (60/min).
func (u *userSpace) backendAdd(c webCall, raw json.RawMessage) (any, error) {
	var in struct {
		Backend map[string]any `json:"backend"`
		Secrets struct {
			Kubeconfig string `json:"kubeconfig"`
			TLS        struct {
				CA   string `json:"ca"`
				Cert string `json:"cert"`
				Key  string `json:"key"`
			} `json:"tls"`
		} `json:"secrets"`
		MTime string `json:"mtime"`
	}
	if err := json.Unmarshal(raw, &in); err != nil || in.Backend == nil {
		return nil, fmt.Errorf("userBackendAdd : arguments invalides")
	}
	if msg := u.admitSecret(time.Now()); msg != "" {
		return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
	}
	var req core.AddRequest
	req.Backend, req.MTime = in.Backend, in.MTime
	req.Secrets.Kubeconfig = in.Secrets.Kubeconfig
	req.Secrets.TLS.CA, req.Secrets.TLS.Cert, req.Secrets.TLS.Key = in.Secrets.TLS.CA, in.Secrets.TLS.Cert, in.Secrets.TLS.Key
	res, e := u.sp.AddBackend(req, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
	if e != nil {
		return refusalMap(c, e), nil
	}
	warns := res.Warnings
	if warns == nil {
		warns = []string{}
	}
	return map[string]any{"ok": true, "backend": map[string]any{"name": res.Name, "type": res.Type}, "warnings": warns}, nil
}

// backendRemove : retire un backend de l'utilisateur (déclaration, coffre, traces).
func (u *userSpace) backendRemove(c webCall, raw json.RawMessage) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("userBackendRemove : arguments invalides")
	}
	if msg := u.admitSecret(time.Now()); msg != "" { // compté dans le plafond des dépôts (audit m10)
		return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
	}
	if e := u.sp.RemoveBackend(in.Name, core.SecretWrite{Source: "navigateur", User: c.userLabel()}); e != nil {
		return refusalMap(c, e), nil
	}
	u.forgetBackendTraces(in.Name)
	return map[string]any{"ok": true}, nil
}

// admitCfg : "" si l'appel d'éditeur peut partir ; sinon le message 429 (10 fois le plafond de backendTest par minute : l'analyse YAML et la
// résolution DNS ne sont pas illimitées, mais l'éditeur n'est jamais gêné).
func (u *userSpace) admitCfg(now time.Time) string {
	u.tmu.Lock()
	defer u.tmu.Unlock()
	keep := u.cfgs[:0]
	for _, t := range u.cfgs {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	u.cfgs = keep
	if max := 10 * core.UserTestsPerMinute(); len(u.cfgs) >= max {
		return fmt.Sprintf("429 : limite atteinte (%d appels d'éditeur par minute)", max)
	}
	u.cfgs = append(u.cfgs, now)
	return ""
}

// loginName : le login courant de l'utilisateur — seule lecture autorisée (get() le met à jour à chaque requête, depuis d'autres goroutines).
func (u *userSpace) loginName() string {
	if p := u.loginNow.Load(); p != nil {
		return *p
	}
	return u.login
}

// sshSecretCall : clés ssh, known_hosts et relevé d'hôte d'un backend ssh déclaré dans le backends.yaml de l'identité ADMIN — mêmes opérations que la coque pour un backend de la plateforme
// (secretCallWith), la déclaration étant celle de l'identité.
func (u *userSpace) sshSecretCall(c webCall, method string, raw json.RawMessage) (any, error) {
	own := func(name string) (core.BackendConf, bool) {
		bs, err := u.loadBackends()
		if err == nil {
			for _, b := range bs {
				if b.Name == name {
					return b, true
				}
			}
		}
		return core.BackendConf{}, false
	}
	declared := func(name string, kube bool) error {
		b, ok := own(name)
		switch {
		case !ok:
			return fmt.Errorf("backend %q inconnu : l'enregistrer dans les réglages avant d'y déposer une clé", name)
		case kube || b.Type != "ssh":
			return fmt.Errorf("backend %q : les clés ssh ne concernent que les backends ssh", name)
		}
		return nil
	}
	host := func(name string) string {
		if b, ok := own(name); ok && b.Type == "ssh" {
			return b.Host
		}
		return ""
	}
	src := "navigateur"
	if c.Src == nativeSource {
		src = nativeSource
	}
	return secretCallWith(src, c.userLabel(), method, raw, declared, host)
}

// initRowsWait : attente maximale des lignes de projets dans la réponse `init` (le reste arrive par l'évènement d'état).
const initRowsWait = 1500 * time.Millisecond

// emitRowsWait : idem pour l'état ÉMIS (évènement « state », ouverture d'un flux) : un backend lent ne retarde ni le premier état ni les suivants ; les lignes suivent par un état complet.
const emitRowsWait = 500 * time.Millisecond

// loadBackends : les backends de l'identité (LoadBackends), avec le refus en bloc de ses backends propres (#445) audité UNE fois par cause (`backend.file.refused`). Aucune autre surface ne retente un compagnon :
// un fichier refusé ne livre aucun backend propre (et, sans la plateforme, aucun backend du tout).
func (u *userSpace) loadBackends() ([]core.BackendConf, error) {
	bs, _, _, err := u.loadBackendsRes()
	return bs, err
}

// loadBackendsRes : loadBackends + le niveau U et la cause du refus en bloc, d'UNE seule lecture du fichier (#445).
func (u *userSpace) loadBackendsRes() ([]core.BackendConf, *core.UserRes, error, error) {
	bs, ur, ownErr, err := u.sp.LoadBackendsWithRes()
	cause := ""
	if ownErr != nil {
		cause = ownErr.Error()
	}
	u.refMu.Lock()
	first := cause != "" && cause != u.refCause
	u.refCause = cause
	u.refMu.Unlock()
	if first && u.audit != nil {
		x := map[string]string{}
		var ref *core.OwnBackendsRefused
		if errors.As(ownErr, &ref) {
			if ref.Backend != "" {
				x["backend"] = ref.Backend
			}
			if ref.Field != "" {
				x["field"] = ref.Field
			}
		}
		u.audit(core.AuditEntry{User: u.login, Role: core.RoleUser, Method: "backend.file.refused", Err: "invalid", Extra: x})
	}
	return bs, ur, ownErr, err
}
