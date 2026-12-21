package core

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ── Appariement du navigateur du hub (#106) ──────────────────────────────
//
// L'extension Chrome peut être connectée à plusieurs navigateurs (autres PC) ;
// le bon est celui de la machine du launcher. Seul lui atteint le serveur web
// du hub (127.0.0.1) : la session claude essaie chaque navigateur connecté sur
// /__claude-launcher__/pair?device=<deviceId>&token=<jeton du hub>, et le
// serveur enregistre le deviceId qui y arrive avec le bon jeton. Le deviceId
// est stable d'un lancement de Chrome à l'autre (propre au profil Chrome et à
// l'installation de l'extension) ; les noms (« Browser 1 ») sont renumérotés.
//
// Les sessions reçoivent la consigne dans CL_BROWSER_HINT, affichée au
// démarrage de chaque session par un hook SessionStart du settings.json
// utilisateur : rien à faire côté template.

const (
	browserPairPath = browserHealthPath + "/pair"
	browserHintVar  = "CL_BROWSER_HINT"
	browserHookMark = "# claude-launcher:browser"
)

var deviceIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{6,80}$`)

func browserTokenPath() string  { return filepath.Join(CacheDir(), "browser-token") }
func browserDevicePath() string { return filepath.Join(CacheDir(), "browser-device") }

// browserToken : jeton du hub, tiré une fois et gardé (les sessions déjà
// ouvertes le connaissent).
func browserToken() string {
	if b, err := os.ReadFile(browserTokenPath()); err == nil {
		if t := strings.TrimSpace(string(b)); len(t) >= 16 {
			return t
		}
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	t := hex.EncodeToString(buf)
	_ = os.MkdirAll(CacheDir(), 0o755)
	if err := os.WriteFile(browserTokenPath(), []byte(t+"\n"), 0o600); err != nil {
		return ""
	}
	return t
}

// BrowserPairToken : jeton d'appariement du launcher (celui des consignes données aux sessions, valable sous
// /files/__claude-launcher__/pair du serveur web et sur le serveur de maquettes).
func BrowserPairToken() string { return browserToken() }

// browserDevice : deviceId du navigateur du hub et sa source ; hubs.<machine>
// .browser_device l'emporte sur l'appariement enregistré.
func browserDevice(f backendsFile, host string) (id, source string) {
	return browserDeviceFor(f, host, "")
}

// browserDeviceFor : browserDevice sur le système goos (surcharge
// hubs.<machine>.<goos>.browser_device comprise).
func browserDeviceFor(f backendsFile, host, goos string) (id, source string) {
	if id, src := pickHubOS(f.Hubs, host, goos).browserDevice(); id != "" {
		return id, src
	}
	if b, err := os.ReadFile(browserDevicePath()); err == nil {
		if id := strings.TrimSpace(string(b)); deviceIDRe.MatchString(id) {
			return id, "appariement"
		}
	}
	return "", ""
}

// servePair : enregistre le deviceId arrivé avec le bon jeton.
func (s fileServer) servePair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	dev, tok := r.URL.Query().Get("device"), r.URL.Query().Get("token")
	page := func(code int, title, msg string) {
		w.WriteHeader(code)
		fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>%s</title><style>body{font:16px system-ui,sans-serif;margin:24px}</style><h1>%s</h1><p>%s</p>",
			html.EscapeString(title), html.EscapeString(title), html.EscapeString(msg))
	}
	want := s.token()
	if want == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(want)) != 1 {
		page(http.StatusForbidden, "✗ autre launcher", "Ce navigateur atteint un launcher qui n'est pas celui de cette session : ce n'est pas le navigateur du hub.")
		return
	}
	if !deviceIDRe.MatchString(dev) {
		page(http.StatusBadRequest, "✗ deviceId invalide", "deviceId attendu : celui donné par list_connected_browsers.")
		return
	}
	_ = os.MkdirAll(CacheDir(), 0o755)
	if err := os.WriteFile(browserDevicePath(), []byte(dev+"\n"), 0o644); err != nil {
		page(http.StatusInternalServerError, "✗ enregistrement impossible", err.Error())
		return
	}
	page(http.StatusOK, "✓ navigateur du hub "+hubName(), "deviceId "+dev+" enregistré : les prochaines sessions claude le sélectionneront directement.")
}

// pairBase : base de l'URL d'appariement (<CL_WEB_URL>/files en mode serveur, hors du nom de projet), sinon Base.
func pairBase(c serverConf) string {
	if c.PairBase != "" {
		return c.PairBase
	}
	return c.Base
}

// browserHint : consigne donnée à chaque session claude (CL_BROWSER_HINT), en
// une ligne (environnement tmux).
func browserHint(c serverConf, device, devSource, token, machine string, ps []BrowserPath) string {
	var b strings.Builder
	b.WriteString("Claude-Launcher, navigateur (Chrome via claude-in-chrome). ")
	if c.Off || c.Base == "" {
		b.WriteString("Fichiers du projet dans Chrome : traduire leur chemin avec la correspondance CL_BROWSER_PATH_MAP=" + browserPathJSON(ps) + ". ")
	} else {
		if c.ProjectRoot != "" { // mode serveur (#174) : URL relative à la racine du projet, jamais le chemin interne
			b.WriteString("Fichiers du projet dans Chrome : toujours par l'URL " + c.Base + "/<chemin du fichier relatif à la racine du projet " + c.ProjectRoot +
				"> (segments encodés, ex. " + c.Base + "/_work/mockup/maquette.html pour " + c.ProjectRoot + "/_work/mockup/maquette.html), jamais en file:// (refusé par l'extension) ; " +
				"seuls les fichiers du projet ont une URL ; le serveur web du launcher les sert, un dossier en / affiche sa liste. ")
		} else {
			b.WriteString("Fichiers du projet dans Chrome : toujours par l'URL " + c.Base + "<chemin absolu du fichier> (segments encodés, ex. " +
				c.Base + "/<chemin interne>/maquette.html), jamais en file:// (refusé par l'extension) ; le serveur web du launcher les sert, un dossier en / affiche sa liste. ")
		}
	}
	switch {
	case device != "":
		b.WriteString("Navigateur du hub " + machine + " : deviceId " + device + " (choisi par l'utilisateur, source " + devSource + "). " +
			"Avant la première action Chrome de la session, appeler select_browser avec ce deviceId. " +
			"S'il est absent de list_connected_browsers, ne pas en prendre un autre : signaler à l'utilisateur que le Chrome de " + machine + " est fermé ou déconnecté")
		if !c.Off && c.Base != "" && token != "" {
			b.WriteString(" (extension réinstallée : refaire l'appariement, " + pairBase(c) + browserPairPath + "?device=<deviceId>&token=" + token + ")")
		}
		b.WriteString(".")
	case !c.Off && c.Base != "" && token != "":
		b.WriteString("Navigateur du hub " + machine + " pas encore identifié. Avant la première action Chrome, appariement : pour chaque navigateur de list_connected_browsers, " +
			"select_browser(deviceId) puis ouvrir dans un nouvel onglet " + pairBase(c) + browserPairPath + "?device=<son deviceId>&token=" + token + ". " +
			"La page « ✓ navigateur du hub » désigne le bon (deviceId enregistré pour les sessions suivantes) : le garder sélectionné et l'indiquer à l'utilisateur. " +
			"Plusieurs ✓ (plusieurs profils Chrome) : demander lequel à l'utilisateur (AskUserQuestion), puis rouvrir la page d'appariement dans celui choisi. Aucun ✓ : demander à l'utilisateur.")
	default:
		b.WriteString("Navigateur du hub non identifié : si plusieurs navigateurs sont connectés, demander à l'utilisateur lequel utiliser.")
	}
	return b.String()
}

// BrowserEnvVars : variables du navigateur pour les sessions (tmux du hub et
// des conteneurs).
func BrowserEnvVars() []envVar { return BrowserEnvVarsFor("") }

// BrowserEnvVarsFor : variables du navigateur pour la session du projet proj. En mode serveur dans un cluster (#174), la
// correspondance est celle de CE projet seulement : sa racine (vue par la session) → <CL_WEB_URL>/files/<projet>  (forme unique /files/<identité du poste>/<catégorie>/<projet>, v8) ; un fichier
// hors du projet n'a pas d'URL. proj "" : variables communes (hub, exe, coque tmux).
func BrowserEnvVarsFor(proj string) []envVar {
	if base := ServerFilesBase(); base != "" && proj != "" { // #284 : /files/_admin/<catégorie>/<projet>
		cat, name := FilesNames(proj)
		return browserEnvVarsAt(RemotePath(proj), base+strings.TrimPrefix(FilesURLPrefix(StationIdentity().ID, cat, name), FilesPrefix))
	}
	return browserEnvVarsAt("", "")
}

// BrowserEnvVarsForUser : variables du navigateur pour la session d'un projet d'UTILISATEUR (#284, parité avec l'admin) : l'URL
// /files/<login>/<catégorie>/<projet> et la racine du projet dans son conteneur. Recalculées à chaque ouverture (un login renommé est
// annoncé). Hors cluster (aucune adresse publique) : aucune variable.
func BrowserEnvVarsForUser(login, cat, name string) []envVar {
	base := ServerFilesBase()
	if base == "" || login == "" {
		return nil
	}
	// jamais le jeton d'appariement, le deviceId ni les réglages de l'admin : seulement où lire les fichiers de CE projet
	root, projBase := UserProjectDir(cat, name), base+strings.TrimPrefix(FilesURLPrefix(strings.ToLower(login), cat, name), FilesPrefix)
	ps := []BrowserPath{{Container: root, Host: projBase, OS: "url"}}
	return []envVar{{browserPathVar, browserPathJSON(ps)}, {browserHintVar, browserHint(serverConf{Base: projBase, ProjectRoot: root, PairBase: base}, "", "", "", "", ps)}}
}

// UserBrowserSessionEnv : BrowserEnvVarsForUser sous la forme « NOM=valeur » de l'environnement de session d'un projet d'utilisateur.
func UserBrowserSessionEnv(login, cat, name string) []string {
	var out []string
	for _, v := range BrowserEnvVarsForUser(login, cat, name) {
		out = append(out, v.K+"="+v.V)
	}
	return out
}

// browserEnvVarsAt : root/projBase vides : variables communes (hub, exe, coque tmux) ; sinon la correspondance du projet seul.
func browserEnvVarsAt(root, projBase string) []envVar {
	f := readBackendsFile()
	machine := hubName()
	// réglages du système de ce launcher : l'exe Windows et le hub Linux du
	// même poste ont chacun leur serveur, donc leur port et leur jeton
	ps, _, _ := resolveBrowserPathsFor(f, machine, knownRoots(), onWSL(), pathsGOOS.Get())
	c, err := resolveBrowserServerFor(f, machine, pathsGOOS.Get())
	if err != nil {
		c.Off = true
	}
	if base := ServerFilesBase(); base != "" { // cluster (#174) : l'interface web sert les fichiers et l'appariement sous /files
		c.Off, c.PairBase = false, base
		c.Base = base
		ps = []BrowserPath{}
		if root != "" {
			c.ProjectRoot = root
			c.Base = projBase
			ps = []BrowserPath{{Container: c.ProjectRoot, Host: c.Base, OS: "url"}}
		}
	}
	tok := ""
	if !c.Off {
		tok = browserToken()
	}
	dev, src := browserDeviceFor(f, machine, pathsGOOS.Get())
	return []envVar{
		{browserPathVar, browserPathJSON(ps)},
		{browserHintVar, browserHint(c, dev, src, tok, machine, ps)},
	}
}

// ── Hook SessionStart ─────────────────────────────────────────────────────

// browserHookCommand : affiche CL_BROWSER_HINT au démarrage de la session (et
// après /clear ou une compaction) ; rien hors launcher. Pur sh : marche aussi
// dans les conteneurs, sans le binaire du launcher.
const browserHookCommand = `[ -n "$CL_BROWSER_HINT" ] && printf '%s\n' "$CL_BROWSER_HINT"; true ` + browserHookMark

// SyncBrowserHook : hook SessionStart du launcher dans <dir>/settings.json,
// posé une fois ; les autres hooks sont gardés. JSON illisible : laissé tel quel.
func SyncBrowserHook(dir string) error {
	// même settings.json que SyncSettingsEnv : même verrou (#176)
	return WithFileLock(filepath.Join(dir, "settings.json"), func() error { return syncBrowserHook(dir) })
}

func syncBrowserHook(dir string) error {
	path := filepath.Join(dir, "settings.json")
	var cur []byte
	mode := os.FileMode(0o644)
	if b, err := os.ReadFile(path); err == nil {
		cur = b
		if fi, err := os.Stat(path); err == nil {
			mode = fi.Mode().Perm()
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	out, changed, err := editLauncherSettings(cur, false)
	if err != nil || !changed {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return WriteFileAtomic(path, out, mode)
}

// editBrowserHook : le contenu de settings.json (vide : fichier absent) avec le hook SessionStart du launcher posé (remove faux) ou retiré (remove vrai) ;
// tout le reste du document est conservé tel quel (autres hooks, env, permissions). changed faux : rien à écrire. JSON illisible : erreur, jamais de perte.
func editBrowserHook(cur []byte, remove bool) (out []byte, changed bool, err error) {
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(cur)) > 0 {
		if err := json.Unmarshal(cur, &doc); err != nil {
			return nil, false, err
		}
	}
	hooks := map[string]json.RawMessage{}
	if raw, ok := doc["hooks"]; ok {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return nil, false, err
		}
	}
	var groups []map[string]any
	if raw, ok := hooks["SessionStart"]; ok {
		if err := json.Unmarshal(raw, &groups); err != nil {
			return nil, false, err
		}
	}
	// groupes du launcher retirés (version précédente de la commande), puis le bon
	kept := groups[:0:0]
	found := false
	for _, g := range groups {
		mine, same := false, false
		if hs, ok := g["hooks"].([]any); ok {
			for _, h := range hs {
				if hm, ok := h.(map[string]any); ok {
					if cmd, _ := hm["command"].(string); strings.Contains(cmd, browserHookMark) {
						mine, same = true, cmd == browserHookCommand && len(hs) == 1
					}
				}
			}
		}
		if mine && same && !found && !remove {
			found = true
			kept = append(kept, g)
		} else if !mine {
			kept = append(kept, g)
		}
	}
	if !remove && found && len(kept) == len(groups) {
		return cur, false, nil // déjà en place
	}
	if remove && len(kept) == len(groups) {
		return cur, false, nil // rien à retirer
	}
	if !remove && !found {
		kept = append(kept, map[string]any{"hooks": []any{map[string]any{"type": "command", "command": browserHookCommand}}})
	}
	enc := func(v any) (json.RawMessage, error) {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if err := e.Encode(v); err != nil {
			return nil, err
		}
		return json.RawMessage(bytes.TrimSpace(b.Bytes())), nil
	}
	switch {
	case len(kept) > 0:
		if hooks["SessionStart"], err = enc(kept); err != nil {
			return nil, false, err
		}
	default:
		delete(hooks, "SessionStart")
	}
	if len(hooks) > 0 {
		if doc["hooks"], err = enc(hooks); err != nil {
			return nil, false, err
		}
	} else {
		delete(doc, "hooks")
	}
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(doc); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}

// PrintBrowserDevice : section de « claude-launcher-ng2 backends ».
func PrintBrowserDevice() {
	dev, src := browserDeviceFor(readBackendsFile(), hubName(), pathsGOOS.Get())
	fmt.Printf("\nNavigateur du hub (machine %s) :\n", hubName())
	if dev == "" {
		fmt.Println("  pas encore identifié : la première session claude qui utilise Chrome fait l'appariement")
		return
	}
	fmt.Printf("  deviceId %s (%s)\n", dev, src)
	if src == "appariement" {
		fmt.Println("  refaire l'appariement : rm " + browserDevicePath())
	}
}
