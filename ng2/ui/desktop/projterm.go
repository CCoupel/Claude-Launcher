package desktop

import (
	"claude-launcher-ng2/internal/tun"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
)

// ── Onglet d'un projet ouvert ─────────────────────────────────────────────
//
// Ouverture : la sortie (conteneur, bootstrap, questions du groupe de serveurs
// ou du propriétaire) s'affiche dans un terminal d'ouverture, où l'on répond.
// Puis un client tmux en mode contrôle s'attache à la session du projet : un
// terminal xterm.js par pane, placé à la géométrie de tmux, que la mise en page
// de core (leader et cdp en haut, teammates dessous, ratios de TeamRows) règle
// comme dans la coque. Les questions /init-project et de reprise sont posées
// par le script de démarrage, dans le pane du leader, comme sous Linux.

type projTerm struct {
	a               *App
	h               termHost // hôte d'un projet d'UTILISATEUR (nil : l'App commune, a)
	user            *userOpen
	path, key, name string
	color           string                 // couleur tmux 256 du projet À L'OUVERTURE (lue par col())
	colorA          atomic.Pointer[string] // couleur courante : changée à chaud (réglage d'un projet utilisateur) sans verrou
	mode            core.LaunchMode
	host            atomic.Bool // projet sur l'hôte (Linux), tmux local dédié ; atomique : lu par Snapshot / canForce sans t.mu pendant que prepareHost l'écrit
	sock, sess, win string      // hôte : socket et session ; win : cible de la fenêtre
	e               core.Engine // conteneur : moteur…
	ctr             string      // … et conteneur (pod)
	lines           chan string // réponses tapées dans le terminal d'ouverture
	launchMu        sync.Mutex
	launchBuf       []byte
	line            string            // ligne en cours de saisie (terminal d'ouverture)
	pty             platform.Terminal // onglet « login » : pseudo-terminal local
	launchLog       strings.Builder   // sortie d'ouverture, rejouée à une resynchronisation
	mu              sync.Mutex
	state, errMsg   string
	readOnly        bool
	owner           string
	client          *tmuxClient
	cols, rows      int
	resized         bool
	layout          *LayoutMsg
	busy            bool
	seen            map[string]bool // panes déjà amorcés (contenu capturé)
	seeding         map[string]bool
	carry           map[string][]byte
	bracket         map[string]int8   // collage entre crochets suivi par pane (#137, seed.go)
	bracketTail     map[string]string // fin du dernier paquet (séquence coupée)
	out             []Chunk
	flushCh         chan struct{}
	stop            chan struct{}
	detaching       bool
	members         map[string]core.TeamMember
	leader          string
	watch           watchState
	reads, finds    int32           // list-panes et recherches de team (tests)
	infos           []core.PaneInfo // panes au dernier tour (carte Team, sans appel tmux)
	stopOnce        sync.Once
	prepDone        chan struct{} // onglet utilisateur : fermé quand prepare() a rendu la main (ouverture réussie ou non), Fermer l'attend avant d'arrêter le conteneur (#367) ; nil pour les onglets admin. Posé à la construction, jamais modifié ensuite
	prepOnce        sync.Once
	tasks           openGate          // goroutines du terminal (flusher, watcher…) : attendues par detach (#221)
	fbSaid          atomic.Bool       // repli « leader en haut » déjà annoncé (#222)
	tmuxVer         string            // version du tmux du projet (drapeaux de client : 3.2)
	flagged         map[string]bool   // clients mis en ignore-size par l'interface (#126)
	reseed          *time.Timer       // recapture des panes après un redimensionnement
	reseedSet       map[string]bool   // panes à recapturer à l'échéance (nil : tous)
	hdrSig          string            // en-têtes de panes (#152) : dernière signature posée…
	hdrAt           time.Time         // … et quand (relue de tmux toutes les 30 s)
	pubMu           sync.Mutex        // lecture de la fenêtre → publication (tours lent et rapide, #138)
	team            *core.TeamConfig  // config de team + activité des titres de panes (core.WithPaneActivity)
	teamRaw         *core.TeamConfig  // config de team telle que lue (isActive du fichier seul)
	zoomAt          time.Time         // dernier plein écran demandé (journal, #138)
	vis             []core.ProjPane   // panes du projet, cachés compris (carte Team, #136)
	visChoices      map[string]string // choix manuels (@cl_panevis)
	visSig          string            // état visible/caché/actif des panes : change → cartes renvoyées
	refusedAt       time.Time         // dernier refus de saisie dit en pied de volet…
	refusedWhy      string            // … et son motif
	reg             []core.Teammate   // registre du template (cache 60 s)
	teamPanes0      int               // nombre de panes à la dernière lecture de la team (conteneur)
	teamBusy        bool              // relecture de la team en cours (refreshTeamOnPaneCount)
	tpl             string            // version du template du projet de conteneur (lue avec le registre)
	regAt           time.Time
}

type watchState struct {
	prevSig, prevRelayout string
	layoutSig             string // organisation effective (et largeur du leader) à la dernière mise en page (#153)
	prevCount, beat, wait int
	prevW, prevH          int
}

// Chunk : sortie d'un pane pour l'interface (Reset : contenu capturé, l'écran
// est d'abord effacé).
type Chunk struct {
	Pane  string `json:"pane"`
	Data  string `json:"data"`
	Reset bool   `json:"reset,omitempty"`
	// Keep : recapture « légère » (taille changée, #138) : l'écran est
	// réécrit sans remettre le terminal à zéro (historique local gardé)
	Keep bool `json:"keep,omitempty"`
}

// PaneView : un pane tel que l'interface le place (cellules) et le colore.
type PaneView struct {
	ID     string `json:"id"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	Bg     string `json:"bg"`     // fond (#rrggbb)
	Name   string `json:"name"`   // agent (team-lead, go-dev…) ou commande
	Role   string `json:"role"`   // leader, cdp, actif, inactif, ""
	Active bool   `json:"active"` // pane actif de tmux
	// State : lead (leader, agent cdp), active, idle, "" (pane sans agent) — contrat #152
	State string `json:"state"`
}

// LayoutMsg : géométrie de la fenêtre du projet.
type LayoutMsg struct {
	Cols   int        `json:"cols"`
	Rows   int        `json:"rows"`
	Zoomed bool       `json:"zoomed"`
	Leader string     `json:"leader"`
	Panes  []PaneView `json:"panes"`
}

func (t *projTerm) info() TabInfo {
	t.mu.Lock()
	defer t.mu.Unlock()
	ti := TabInfo{Path: t.path, Name: t.name, Color: core.Colour256Hex(t.col()), Busy: t.busy, State: t.state, ReadOnly: t.readOnly}
	if t.state == "disconnected" {
		ti.Reason = t.errMsg
	}
	return ti
}

func (t *projTerm) isReadOnly() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.readOnly
}

func (t *projTerm) ownerID() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.owner
}

func (t *projTerm) emit(kind string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["path"], data["kind"] = t.path, kind
	t.hs().Emit("term", data)
}

func (t *projTerm) setState(state, msg string) {
	t.mu.Lock()
	t.state, t.errMsg = state, msg
	ro := t.readOnly
	t.mu.Unlock()
	if t.user != nil && (state == "error" || state == "closed") { // onglet terminé : son plafond d'exec est rendu tout de suite (jamais gardé par un onglet mort)
		t.user.releaseGate()
	}
	t.emit("status", map[string]any{"state": state, "msg": msg, "readOnly": ro})
	t.hs().changed()
	if state == "ready" && !ro {
		t.hs().proposeInit(t.path) // #215 : projet créé depuis le template : /init-project proposé à la 1re ouverture
	}
}

// ── Terminal d'ouverture ──────────────────────────────────────────────────

// Write : sortie de l'ouverture (io.Writer), vers le terminal d'ouverture.
func (t *projTerm) Write(p []byte) (int, error) {
	t.launchMu.Lock()
	buf := append(t.launchBuf, p...)
	ok, rest := utf8Carry(buf)
	t.launchBuf = append([]byte(nil), rest...)
	t.launchLog.Write(ok)
	t.launchMu.Unlock()
	if len(ok) > 0 {
		t.emit("launch", map[string]any{"data": string(ok)})
	}
	return len(p), nil
}

// launchInput : frappe dans le terminal d'ouverture : écho et édition de ligne,
// la ligne part à Entrée (réponse aux questions de l'ouverture).
func (t *projTerm) launchInput(data string) {
	t.mu.Lock()
	pty := t.pty
	t.mu.Unlock()
	if pty != nil {
		_, _ = pty.Write([]byte(data))
		return
	}
	var echo strings.Builder
	t.launchMu.Lock()
	line := []rune(t.line)
	for _, r := range data {
		switch {
		case r == '\r' || r == '\n':
			echo.WriteString("\r\n")
			select {
			case t.lines <- string(line) + "\n":
			default:
			}
			line = nil
		case r == 0x7f || r == 0x08:
			if len(line) > 0 {
				line = line[:len(line)-1]
				echo.WriteString("\b \b")
			}
		case r == 0x03: // Ctrl+C : ligne abandonnée
			line = nil
			echo.WriteString("^C\r\n")
		case r >= 0x20:
			line = append(line, r)
			echo.WriteRune(r)
		}
	}
	t.line = string(line)
	t.launchMu.Unlock()
	if echo.Len() > 0 {
		t.emit("launch", map[string]any{"data": echo.String()})
	}
}

// lineReader : io.Reader des lignes tapées (pour bufio, core.Asker).
type lineReader struct {
	t   *projTerm
	cur string
}

func (r *lineReader) Read(p []byte) (int, error) {
	for r.cur == "" {
		select {
		case l := <-r.t.lines:
			r.cur = l
		case <-r.t.stop:
			return 0, io.EOF
		}
	}
	n := copy(p, r.cur)
	r.cur = r.cur[n:]
	return n, nil
}

// ── Ouverture ─────────────────────────────────────────────────────────────

func newProjTerm(a *App, n core.Node, mode core.LaunchMode) *projTerm {
	t := &projTerm{a: a, path: n.Path, key: n.Key, name: n.Name, color: a.conf().ProjectColor(n.Key), mode: mode,
		lines: make(chan string, 16), state: "opening", seen: map[string]bool{}, seeding: map[string]bool{},
		carry: map[string][]byte{}, flushCh: make(chan struct{}, 1), stop: make(chan struct{})}
	return t
}

// run : ouverture complète, puis attente de la fin du client.
func (t *projTerm) run() {
	t.spawn(t.flusher)
	// ouverture déjà inscrite par open() (openGate.begin) : l'arrêt du launcher l'attend (Stop, #198) ; terminée ici
	err := func() error {
		defer t.hs().endOpen()
		defer t.endPrep()
		return t.prepare()
	}()
	if err != nil {
		fmt.Fprintf(t, "\r\n\033[1;31m⚠ %v\033[0m\r\n", strings.ReplaceAll(err.Error(), "\n", "\r\n"))
		t.setState("error", err.Error())
		return
	}
	if t.state == "closed" {
		return
	}
	if err := t.attach(); err != nil {
		fmt.Fprintf(t, "\r\n\033[1;31m⚠ attache : %v\033[0m\r\n", err)
		t.setState("error", err.Error())
		return
	}
	t.setState("ready", "")
	t.spawn(t.watcher)
	for {
		<-t.client.Done()
		if t.user == nil || t.user.host || !t.userConnectionLost() { // hôte : tmux local, pas de backend qui disparaisse
			break
		}
		if !t.userReconnect() { // fermé, projet redémarré ou arrêté : la fin est déjà dite
			t.closeStop() // l'onglet est retiré : plus de flusher ni de watcher vivants derrière lui (fuite produit corrigée)
			return
		}
	}
	t.ended()
}

// prepare : backend, script de démarrage, conteneur ou session de l'hôte.
func (t *projTerm) prepare() error {
	if t.user != nil && t.user.host {
		return t.prepareHostUser()
	}
	if t.user != nil {
		return t.prepareUser()
	}
	return fmt.Errorf("%s : projet hors identité — ouvert seulement par l'instance de l'identité", t.path)
}

// deskSocket : serveur tmux local des projets sur l'hôte ouverts par
// l'interface native (Linux) ; CL_DESK_SOCKET le remplace (tests).
func deskSocket() string {
	if s := os.Getenv("CL_DESK_SOCKET"); s != "" {
		return s
	}
	return "claude-desk-ng2"
}

// hostSession : session tmux d'un projet sur l'hôte.
func hostSession(path string) string { return "p-" + core.CtrName(path) }

func (t *projTerm) localTmux(args ...string) *exec.Cmd {
	sock, _ := t.hostTarget() // lu sous t.mu : appelé depuis des goroutines autres que celle de l'ouverture
	c := platform.NoWindow(exec.Command("tmux", append([]string{"-L", sock}, args...)...))
	c.Env = core.EnvWithout("TMUX", "TMUX_PANE")
	return c
}

// prepareHost : session dans le tmux local dédié, créée si besoin, où le
// démarrage est tapé comme dans la coque.
func (t *projTerm) prepareHost(cfg core.Config, start, copyInit string, synced bool) error {
	if hostRefused() {
		return fmt.Errorf("exécution sur l'hôte impossible sous Windows : choisir un backend conteneur (F2)")
	}
	if who := core.ForeignOwner(t.fsPath()); who != "" {
		return fmt.Errorf("projet en cours dans un conteneur, piloté par %s — le fermer là-bas ou F2 pour le rejoindre sur ce backend", who)
	}
	t.mu.Lock()
	t.sock, t.sess = deskSocket(), hostSession(t.fsPath())
	t.win = "=" + t.sess + ":"
	t.host.Store(true) // en DERNIER : qui voit host voit déjà socket et session (lecteurs hors verrou)
	t.mu.Unlock()
	fmt.Fprintf(t, "\033[1m▲ %s — hôte (tmux %s)\033[0m\r\n", t.name, t.sock)
	if t.localTmux("has-session", "-t", "="+t.sess).Run() == nil {
		return nil
	}
	w, h := t.size()
	if out, err := t.localTmux("new-session", "-d", "-s", t.sess, "-x", strconv.Itoa(w), "-y", strconv.Itoa(h), "-c", t.fsPath()).CombinedOutput(); err != nil {
		// has-session puis new-session n'est pas atomique : un autre ouvreur du même projet (clic doublé, reprise après
		// « ignorer », autre fenêtre) a pu créer la session entre les deux. Elle existe : on s'y rattache — SANS retaper le
		// démarrage, que son créateur envoie. (new-session -A détacherait au contraire les clients déjà attachés.)
		if isDuplicateSession(string(out)) && t.localTmux("has-session", "-t", "="+t.sess).Run() == nil {
			return nil
		}
		return fmt.Errorf("tmux : %s", strings.TrimSpace(string(out)))
	}
	_ = t.localTmux("set-option", "-t", "="+t.sess, "status", "off").Run()
	_ = t.localTmux("set-option", "-p", "-t", t.win, "window-style", "bg=colour"+t.col()).Run()
	// jeton claude collé du compte qui ouvre (#290, parité avec le conteneur) : posé dans l'environnement de la session par fichier de commandes sur tmpfs (jamais en argv ni tapé),
	// puis le shell est relancé pour l'hériter ; sans jeton collé, les identifiants du hub restent ceux que claude lit
	if tok := t.hostClaudeToken(); tok != "" {
		if err := setHostClaudeToken(t.localTmux, "="+t.sess, tok); err != nil {
			fmt.Fprintf(t, "\033[33m⚠ %s\033[0m\r\n", "jeton claude non transmis à la session : "+core.ScrubMessage(err.Error()))
		} else {
			_ = t.localTmux("respawn-pane", "-k", "-t", t.win, "-c", t.fsPath()).Run()
		}
	}
	keys := core.HostStartKeys(cfg, t.fsPath(), start, copyInit, synced)
	if out, err := t.localTmux("send-keys", "-t", t.win, keys, "Enter").CombinedOutput(); err != nil {
		// session créée mais démarrage non envoyé : la laisser vivante ferait rattacher les ouvertures suivantes à un
		// terminal vide (has-session / « duplicate session » réussissent) — on la supprime, la prochaine ouverture repart de zéro
		_ = t.localTmux("kill-session", "-t", "="+t.sess).Run()
		return fmt.Errorf("send-keys : %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// fsPath : dossier réel du projet — son chemin pour la coque, le dossier de l'hôte du poste pour un projet de l'instance (dont l'identifiant n'est pas un chemin).
func (t *projTerm) fsPath() string {
	if t.user != nil && t.user.host {
		return t.user.dir
	}
	return t.path
}

// hostClaudeToken : jeton claude collé du compte qui ouvre un projet de l'HÔTE — celui de l'identité de l'instance (coffre), ou, pour un onglet de la coque, celui de l'admin connecté.
func (t *projTerm) hostClaudeToken() string {
	if t.user != nil {
		tok, _ := t.user.u.claudeForOpenProject(t.user.backend, t.user.cat, t.user.nm)
		return tok
	}
	return t.a.adminTokenForOpen(t.path)
}

// setHostClaudeToken : pose (tok) ou retire (tok vide) CLAUDE_CODE_OAUTH_TOKEN dans l'environnement de la session tmux de l'hôte — jamais dans l'argv.
func setHostClaudeToken(tmux func(args ...string) *exec.Cmd, session, tok string) error {
	const name = "CLAUDE_CODE_OAUTH_TOKEN"
	if tok == "" {
		return tmux("set-environment", "-r", "-t", session, name).Run()
	}
	cmds, err := core.SessionEnvCommands(session, []string{name + "=" + tok})
	if err != nil {
		return err
	}
	return core.SourceEnvLocal(tmux, cmds)
}

// isDuplicateSession : tmux refuse new-session parce que la session existe déjà.
func isDuplicateSession(out string) bool { return strings.Contains(out, "duplicate session") }

// size : taille demandée par l'interface (zone des terminaux), 200×50 à défaut.
func (t *projTerm) size() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cols > 0 && t.rows > 0 {
		return t.cols, t.rows
	}
	return 200, 50
}

// attach : client en mode contrôle sur la session du projet.
func (t *projTerm) attach() error {
	t.mu.Lock()
	ro := t.readOnly
	t.mu.Unlock()
	att := []string{"-C", "attach-session", "-t", "=" + t.sess}
	if ro {
		att = append(att, "-r")
	}
	var argv []string
	if t.host.Load() {
		argv = append([]string{"tmux", "-L", t.sock}, att...)
	} else {
		argv = t.e.ExecArgv(t.ctr, false, false, core.TmuxIn(att...)...)
	}
	c, err := startClient(argv, t.onNotif)
	if err != nil {
		return err
	}
	t.mu.Lock()
	if t.detaching || t.hs().stopped() { // arrêt pendant l'attache : aucun client ne survit à Stop (#221) ; test et affectation sous t.mu, comme detachBy
		t.mu.Unlock()
		c.CloseBy(time.Now().Add(time.Second), time.Now().Add(2*time.Second))
		return fmt.Errorf("interface arrêtée")
	}
	t.client = c
	w, h := t.cols, t.rows
	t.mu.Unlock()
	if w > 0 && h > 0 {
		_ = c.Send("refresh-client", "-C", clientSize(w, h))
	}
	if t.host.Load() {
		_ = c.Send("set-option", "-t", "="+t.sess, "status", "off")
	}
	if _, err := c.Output("display-message", "-p", "ok"); err != nil {
		return fmt.Errorf("%v (%s)", err, c.Why())
	}
	if b, err := c.Output("display-message", "-p", "#{version}"); err == nil {
		t.mu.Lock()
		t.tmuxVer = strings.TrimSpace(string(b))
		t.mu.Unlock()
	}
	t.govern() // un autre client attaché (hub Linux) ne dispute pas la taille (#126)
	t.resync()
	return nil
}

// ended : le client s'est arrêté (session terminée, conteneur arrêté, détaché).
func (t *projTerm) ended() {
	t.mu.Lock()
	detaching := t.detaching
	t.mu.Unlock()
	t.closeStop()
	if detaching {
		return
	}
	why := t.client.Why()
	if !t.host.Load() && t.hs().conf().CtrStopOnExit && !t.isReadOnly() && t.sessionGone() {
		fmt.Fprintf(t, "\r\n⏻ claude terminé : arrêt du conteneur (CTR_STOP_ON_EXIT)\r\n")
		if t.user != nil { // projet d'utilisateur : SON conteneur, à SA demande (P17 précisé : jamais de lui-même) ; relancé par Ouvrir ou F5 seulement
			_ = t.user.e.StopUserProject(t.user.cat, t.user.nm)
		} else {
			_ = t.e.Stop(t.path, t.ctr)
		}
	}
	t.setState("closed", why)
	t.hs().removeTab(t.path, t)
	t.hs().setMsg("✓ " + t.name + " : " + why)
	go t.hs().readCtr()
	go t.hs().readSessions()
}

// detach : l'interface se ferme ou l'onglet est retiré ; la session continue.
func (t *projTerm) detach() {
	now := time.Now()
	t.detachBy(now.Add(2*time.Second), now.Add(3*time.Second))
}

// detachBy : detach, puis ATTEND la fin du terminal (#221) : client tmux (arrêt forcé de son arbre de processus à force),
// goroutines de lecture, flusher et watcher — au plus jusqu'à end.
func (t *projTerm) detachBy(force, end time.Time) {
	t.releaseOthers() // les autres clients retrouvent leur rôle dans la taille
	t.mu.Lock()
	t.detaching = true
	c := t.client
	t.mu.Unlock()
	t.closeStop()
	if c != nil {
		if !c.CloseBy(force, end) {
			log.Printf("arrêt : le client tmux de %s ne s'est pas fermé à l'échéance", t.name)
		}
	}
	if d := time.Until(end); !t.tasks.wait(max(d, 0)) {
		log.Printf("arrêt : goroutines du terminal de %s toujours en cours à l'échéance", t.name)
	}
}

// spawn : goroutine du terminal, suivie par t.tasks ; rien n'est lancé si le terminal est déjà arrêté.
func (t *projTerm) spawn(f func()) {
	select {
	case <-t.stop:
		return
	default:
	}
	t.tasks.begin()
	go func() { defer t.tasks.end(); f() }()
}

// ── Notifications du mode contrôle (goroutine de lecture : jamais d'Output) ─

func (t *projTerm) onNotif(n Notif) {
	switch n.Name {
	case "output":
		t.mu.Lock()
		if t.bracket == nil {
			t.bracket, t.bracketTail = map[string]int8{}, map[string]string{}
		}
		t.bracket[n.Pane], t.bracketTail[n.Pane] = scanBracket(t.bracket[n.Pane], t.bracketTail[n.Pane], string(n.Data))
		if t.seeding[n.Pane] || !t.seen[n.Pane] {
			t.mu.Unlock()
			return // avant la capture de son contenu : déjà dedans
		}
		data, rest := utf8Carry(append(t.carry[n.Pane], n.Data...))
		t.carry[n.Pane] = append([]byte(nil), rest...)
		t.push(Chunk{Pane: n.Pane, Data: string(data)})
		t.mu.Unlock()
	case "layout-change", "window-pane-changed", "session-window-changed", "window-add", "window-close", "unlinked-window-close", "pane-mode-changed":
		t.poke()
	}
}

// push : sortie en attente d'envoi (t.mu tenu).
func (t *projTerm) push(c Chunk) {
	if c.Reset {
		// contenu capturé : la sortie antérieure du pane est déjà dedans
		kept := t.out[:0]
		for _, o := range t.out {
			if o.Pane != c.Pane {
				kept = append(kept, o)
			}
		}
		t.out = kept
	} else if k := len(t.out) - 1; k >= 0 && t.out[k].Pane == c.Pane {
		t.out[k].Data += c.Data
		goto signal
	}
	t.out = append(t.out, c)
signal:
	select {
	case t.flushCh <- struct{}{}:
	default:
	}
}

// flusher : sortie des panes envoyée par paquets (au plus ~60 par seconde).
func (t *projTerm) flusher() {
	for {
		select {
		case <-t.stop:
			return
		case <-t.flushCh:
		}
		time.Sleep(16 * time.Millisecond)
		t.mu.Lock()
		out := t.out
		t.out = nil
		t.mu.Unlock()
		if len(out) > 0 {
			t.emit("out", map[string]any{"chunks": out})
		}
	}
}

// poke : relecture rapide de la fenêtre (mise en page changée).
var pokeKey sync.Map

func (t *projTerm) poke() {
	if ch, ok := pokeKey.Load(t); ok {
		select {
		case ch.(chan struct{}) <- struct{}{}:
		default:
		}
	}
}

// seed : amorce un pane avec son contenu actuel (historique et écran tirés de
// la grille de tmux, modes du terminal : seed.go) ; sa sortie est ignorée
// jusque-là (elle est dans la capture).
func (t *projTerm) seed(pane string) { t.seedPane(pane, false) }

// seedPane : light (#138) : pane seulement redimensionné (plein écran,
// bordure, fenêtre) : écran seul, sans l'historique ni remise à zéro du
// terminal de l'interface (qui garde le sien) : deux commandes, une capture
// d'écran ; les commandes partent ensemble (un aller-retour).
func (t *projTerm) seedPane(pane string, light bool) {
	c := t.cl()
	if c == nil {
		return
	}
	t.mu.Lock()
	t.seeding[pane], t.seen[pane] = true, true
	t.mu.Unlock()
	t0 := time.Now()
	var m paneModes
	var hist string
	_ = c.sendCB([]string{"display-message", "-p", "-t", pane, modesFormat}, func(r Reply) {
		m = parseModes(string(r.Body))
		t.mu.Lock()
		m.bracket = bracketFor(t.bracket[pane], m.cmd)
		t.mu.Unlock()
	})
	if !light {
		_ = c.sendCB([]string{"capture-pane", "-p", "-e", "-t", pane, "-S", strconv.Itoa(-seedHistory), "-E", "-1"}, func(r Reply) {
			if !r.Err && m.hist > 0 && !m.alt { // sans historique, tmux renverrait la ligne 0
				hist = string(r.Body)
			}
		})
	}
	err := c.sendCB([]string{"capture-pane", "-p", "-e", "-N", "-t", pane}, func(r Reply) {
		data := seedData(m, hist, string(r.Body))
		if r.Err {
			data = ""
		}
		kind := "recapture complète"
		if light {
			kind = "recapture (taille)"
		}
		t.hs().trace(kind, t.name+" "+pane, time.Since(t0), fmt.Sprintf("%d octets", len(data)))
		t.mu.Lock()
		t.seeding[pane] = false
		t.carry[pane] = nil
		t.push(Chunk{Pane: pane, Data: data, Reset: true, Keep: light})
		t.mu.Unlock()
	})
	if err != nil {
		t.mu.Lock()
		t.seeding[pane] = false
		t.mu.Unlock()
	}
}

// resync : l'interface (re)construit l'onglet : sortie d'ouverture, mise en
// page et contenu de tous les panes.
func (t *projTerm) resync() {
	t.launchMu.Lock()
	log := t.launchLog.String()
	t.launchMu.Unlock()
	t.mu.Lock()
	st, msg, ro, c := t.state, t.errMsg, t.readOnly, t.client
	t.layout = nil
	t.seen = map[string]bool{}
	t.mu.Unlock()
	t.emit("status", map[string]any{"state": st, "msg": msg, "readOnly": ro, "replay": log})
	if c != nil {
		t.tick(true)
	}
}

// ── Saisie et commandes de l'interface ────────────────────────────────────

func (t *projTerm) input(pane, data string) (refused string) {
	t.mu.Lock()
	c, ro := t.client, t.readOnly
	t.mu.Unlock()
	switch {
	case c == nil || pane == "":
		return ""
	case ro:
		return "readonly"
	case len(data) > maxPaste:
		return "toobig"
	}
	// découpé en send-keys -H de 256 octets au plus (eachHexChunk), envoyés dans
	// l'ordre sur le même canal de contrôle : un collage de milliers de lignes
	// arrive entier et dans l'ordre
	eachHexChunk([]byte(data), func(hex []string) bool {
		_ = c.Send(append([]string{"send-keys", "-t", pane, "-H"}, hex...)...)
		return true
	})
	return ""
}

func binaryBytes(data string) string {
	b := make([]byte, 0, len(data))
	for _, r := range data {
		b = append(b, byte(r))
	}
	return string(b)
}

// resizePane : bordure entre deux panes glissée dans l'interface (#135),
// comme la souris dans la coque : nouvelle largeur (axis « x ») ou hauteur
// (« y ») du pane, en cellules.
func (t *projTerm) resizePane(pane, axis string, n int) {
	t.mu.Lock()
	c, ro := t.client, t.readOnly
	t.mu.Unlock()
	if c == nil || ro || pane == "" || n < 1 || (axis != "x" && axis != "y") {
		return
	}
	_ = c.Send("resize-pane", "-t", pane, "-"+axis, strconv.Itoa(n))
	t.poke()
}

func (t *projTerm) resize(cols, rows int) {
	if cols < 10 || rows < 4 {
		return
	}
	t.mu.Lock()
	changed := cols != t.cols || rows != t.rows
	t.cols, t.rows = cols, rows
	if t.pty != nil {
		_ = t.pty.Resize(cols, rows)
	}
	c := t.client
	if changed {
		t.resized = true
	}
	t.mu.Unlock()
	if c != nil && changed {
		_ = c.Send("refresh-client", "-C", clientSize(cols, rows))
		t.poke()
		t.reseedLater()
	}
}

// clientSize : taille d'un client de contrôle pour refresh-client -C, sous la
// forme « L,H » comprise par toutes les versions de tmux (« LxH » n'existe
// qu'à partir de la 3.1).
func clientSize(cols, rows int) string { return fmt.Sprintf("%d,%d", cols, rows) }

// reseedDelay : après le dernier redimensionnement (anti-rebond : une fenêtre
// glissée en envoie des dizaines), le contenu de chaque pane est recapturé :
// les applications redessinent à leur nouvelle taille, et un terminal resté
// sur l'ancienne géométrie (lignes repliées, maximiser / restaurer) repart
// d'un écran exact.
var reseedDelay = 400 * time.Millisecond

func (t *projTerm) reseedLater(panes ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.reseed != nil {
		t.reseed.Stop()
	}
	switch {
	case len(panes) == 0:
		t.reseedSet = nil // tous
	case t.reseed == nil || t.reseedSet != nil:
		if t.reseedSet == nil {
			t.reseedSet = map[string]bool{}
		}
		for _, p := range panes {
			t.reseedSet[p] = true
		}
	}
	t.reseed = time.AfterFunc(reseedDelay, func() {
		t.mu.Lock()
		set := t.reseedSet
		t.reseed, t.reseedSet = nil, nil
		var ids []string
		if t.layout != nil {
			for _, p := range t.layout.Panes {
				if set == nil || set[p.ID] {
					ids = append(ids, p.ID)
				}
			}
		}
		t.mu.Unlock()
		for _, p := range ids {
			t.seedPane(p, true)
		}
	})
}

func (t *projTerm) focus(pane string) {
	if c := t.cl(); c != nil && pane != "" {
		_ = c.Send("select-pane", "-t", pane)
	}
}

// zoom : plein écran d'un pane (aller-retour). L'interface a déjà basculé
// l'affichage ; le tour rapide qui suit publie la mise en page de tmux (sans
// lecture de fichier), et seul le pane redimensionné est recapturé, aussitôt
// (#138).
func (t *projTerm) zoom(pane string) {
	if c := t.cl(); c != nil && pane != "" {
		t.mu.Lock()
		t.zoomAt = time.Now()
		t.mu.Unlock()
		_ = c.Send("resize-pane", "-Z", "-t", pane)
		t.poke()
	}
}

func (t *projTerm) cl() *tmuxClient {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.client
}

// paneInfos : panes du projet, pour la carte Team (version de claude).
func (t *projTerm) paneInfos() []core.PaneInfo {
	// relevés par le watcher (readWin) : jamais d'appel tmux ici, les cartes
	// sont calculées sur la goroutine d'émission de l'interface
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]core.PaneInfo(nil), t.infos...)
}

// closeStop : fin de l'onglet (session terminée ou détachement), une seule fois.
func (t *projTerm) closeStop() {
	t.stopOnce.Do(func() {
		if t.stop != nil { // un terminal construit sans canal (tests) : rien à fermer
			close(t.stop)
		}
	})
}

// ── Mise en page (règles de core, comme le layout-watch de la coque) ──────

const paneFormat = "#{pane_id}|#{pane_index}|#{window-style}|#{window_width}|#{window_height}|#{window_zoomed_flag}|#{pane_active}|#{pane_pid}|#{window_visible_layout}|#{pane_top}|T=#{=1:pane_title}|#{pane_current_command}"

func (t *projTerm) orderFile() string {
	return orderFilePath(t.path)
}

// orderFilePath : fichier d'ordre des panes d'un projet (MRU).
func orderFilePath(path string) string {
	return filepath.Join(os.TempDir(), "claude_desk_"+core.CtrName(path)+".order")
}

// watcher : toutes les secondes (et à chaque changement de mise en page) :
// propriétaire, classement de la team, teintes, onglet allumé, géométrie.
func (t *projTerm) watcher() {
	poke := make(chan struct{}, 1)
	pokeKey.Store(t, poke)
	defer pokeKey.Delete(t)
	// tours rapides (notification, plein écran) à part : un tour lent qui
	// lit la team (CLAUDE_CONFIG_DIR, parfois par 9P) ne les retarde pas (#138)
	t.spawn(func() {
		for {
			select {
			case <-t.stop:
				return
			case <-poke:
				time.Sleep(15 * time.Millisecond) // regroupe les notifications d'un même changement
				t.safeTick(true)
			}
		}
	})
	tk := time.NewTicker(time.Duration(tickEvery.Load()))
	defer tk.Stop()
	for {
		select {
		case <-t.stop:
			return
		case <-tk.C:
			t.safeTick(false)
		}
	}
}

// safeTick : un tour du surveillant ; un panic (mise en page, lecture de la team…) est consigné et le tour suivant
// repart — il ne fait jamais tomber l'exe ni le hub.
func (t *projTerm) safeTick(fast bool) {
	defer core.RecoverLog("surveillance du projet " + t.path)
	t.tick(fast)
}

type winPaneFull struct {
	core.WinPane
	active bool
	cmd    string
	top    int // pane_top : première ligne du contenu du pane (1 pour un pane de la rangée du haut quand tmux porte une ligne de titre)
}

// infoTitles : titre (1er caractère) de chaque pane de la fenêtre, par identifiant.
func infoTitles(ps []core.PaneInfo) map[string]string {
	m := make(map[string]string, len(ps))
	for _, p := range ps {
		m[p.ID] = p.Title
	}
	return m
}

func (t *projTerm) readWin() (panes []winPaneFull, w, h int, zoomed bool, visible string, err error) {
	if readWinFail.Load() {
		return nil, 0, 0, false, "", errClientClosed
	}
	c := t.cl()
	if c == nil {
		return nil, 0, 0, false, "", errClientClosed
	}
	atomic.AddInt32(&t.reads, 1)
	b, err := c.Output("list-panes", "-t", t.win, "-F", paneFormat)
	if err != nil {
		return nil, 0, 0, false, "", err
	}
	return t.parseWin(b)
}

// parseWin : analyse la sortie de list-panes (paneFormat) de la fenêtre du projet.
func (t *projTerm) parseWin(b []byte) (panes []winPaneFull, w, h int, zoomed bool, visible string, err error) {
	var infos []core.PaneInfo
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.SplitN(l, "|", 12) // la commande en dernier (peut contenir « | »)
		title := ""
		if len(f) == 12 && strings.HasPrefix(f[10], "T=") { // titre (1er caractère) avant la commande ; absent d'un tmux factice
			title = strings.TrimPrefix(f[10], "T=")
			f = append(f[:10:10], f[11])
		} else if len(f) == 12 { // commande contenant « | » sans titre : recollée
			f = append(f[:10:10], strings.Join(f[10:], "|"))
		}
		if len(f) != 11 || f[0] == "" {
			continue
		}
		idx, _ := strconv.Atoi(f[1])
		w, _ = strconv.Atoi(f[3])
		h, _ = strconv.Atoi(f[4])
		zoomed = f[5] == "1"
		visible = f[8]
		top, _ := strconv.Atoi(f[9])
		panes = append(panes, winPaneFull{WinPane: core.WinPane{ID: f[0], Index: idx, Style: f[2]}, active: f[6] == "1", cmd: f[10], top: top})
		pid := f[7]
		if !t.host.Load() {
			pid = "" // conteneur : PID d'un autre espace
		}
		infos = append(infos, core.PaneInfo{ID: f[0], PID: pid, Cmd: f[10], Title: title})
	}
	sortPanes(panes)
	t.mu.Lock()
	t.infos = infos
	t.mu.Unlock()
	return panes, w, h, zoomed, visible, nil
}

func sortPanes(p []winPaneFull) {
	for i := 1; i < len(p); i++ {
		for j := i; j > 0 && p[j].Index < p[j-1].Index; j-- {
			p[j], p[j-1] = p[j-1], p[j]
		}
	}
}

// tick : un tour du watcher ; fast : sur notification (sans propriétaire ni team).
// arrangeCalls : mises en page demandées (tests : une bascule ne doit en provoquer qu'une) ; readWinFail : tests,
// lecture de la fenêtre en échec.
var (
	arrangeCalls atomic.Int64
	readWinFail  atomic.Bool
	// lastRelayoutRounds : allers-retours tmux de la dernière remise en page immédiate (tests : borne de coût)
	lastRelayoutRounds atomic.Int64
	// relayoutMid : tests, appelé entre le calcul de la signature et celui du plan
	relayoutMid = tun.Of[func()](nil)
)

// tickSlow : délai ajouté au tour lent du surveillant (tests : un projet sur un partage réseau, où la lecture
// de la team et de tmux prend plusieurs secondes) ; nul en production.
// tickEvery : période du tour lent du surveillant (ns) ; 1 s en production, réduite par les tests pour ne plus
// attendre des secondes ; tickDone compte les tours lents terminés (tests : attente sur évènement, pas sur délai fixe).
var (
	tickEvery atomic.Int64
	tickDone  atomic.Int64
	tickBegun atomic.Int64
)

func init() { tickEvery.Store(int64(time.Second)) }

var tickSlow atomic.Int64 // durée en ns ; atomique : lue par les surveillants pendant qu'un test la fixe

func (t *projTerm) tick(fast bool) {
	if !fast {
		tickBegun.Add(1)
		defer tickDone.Add(1)
	}
	if !fast { // config.conf modifié ailleurs : relu à chaud (#153), par le chemin unique (validation, copie valide gardée, #225)
		t.hs().confRefresh(true)
	}
	cfg := t.hs().conf()
	if d := time.Duration(tickSlow.Load()); !fast && d > 0 {
		time.Sleep(d) // simule la lecture lente de la team (après la lecture de cfg, comme en production)
	}
	// team du projet : lue par le tour lent seulement (fichiers, parfois par
	// 9P), avant la fenêtre ; le tour rapide reprend la dernière lue
	var tc *core.TeamConfig
	if !fast {
		t0 := time.Now()
		if t.user != nil && !t.user.host { // projet de conteneur : la config de team vient du compagnon (cache 5 s), jamais du ~/.claude du serveur (#419)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			tc = t.user.u.projectTeam(ctx, t.user.backend, t.user.e, t.user.cat, t.user.nm)
			cancel()
		} else if tp := t.findTeam(); tp != "" {
			if x, err := core.ReadTeam(tp); err == nil {
				tc = &x
			}
		}
		t.hs().trace("team (tour)", core.ClaudeDir(), time.Since(t0))
		t.mu.Lock()
		t.team, t.teamRaw = tc, tc
		t.mu.Unlock()
	} else {
		t.mu.Lock()
		tc = t.teamRaw // la config du fichier, sans l'activité des titres (recalculée à chaque tour)
		t.mu.Unlock()
	}
	t.pubMu.Lock()
	defer t.pubMu.Unlock()
	t0 := time.Now()
	panes, w, h, zoomed, visible, err := t.readWin()
	t.hs().trace("fenêtre (list-panes)", t.name, time.Since(t0))
	if err != nil || len(panes) == 0 {
		return
	}
	if tc != nil { // activité = isActive du fichier OU titre du pane qui travaille (claude récent n'écrit plus isActive) : une seule valeur pour la carte, la teinte, les en-têtes et le masquage
		tc = core.WithPaneActivity(tc, infoTitles(t.paneInfos()))
		t.mu.Lock()
		t.team = tc
		t.mu.Unlock()
	}
	var ids strings.Builder
	cps := corePanes(panes)
	for _, p := range panes {
		ids.WriteString(p.ID + "\n")
	}
	leader := leaderID(ids.String())
	t.refreshTeamOnPaneCount(len(panes))
	t.mu.Lock()
	ro := t.readOnly
	resized := false
	if !fast {
		// consommé par le seul tour lent, qui remet la team en page
		resized, t.resized = t.resized, false
	}
	t.mu.Unlock()

	arranged := false
	arrange := func() {
		t.arrange(cps, w, h, leader, tc)
		arranged = true
	}
	if !fast {
		// toutes les 5 s : propriétaire (conteneur) et règle de taille (#126)
		if t.watch.beat++; t.watch.beat%5 == 1 {
			if !t.host.Load() && !ro {
				t.heartbeat()
			}
			t.govern()
		}
	}
	if !fast && !t.host.Load() && !ro {
		// Ctrl+B R dans le tmux du conteneur incrémente @cl_relayout (bootstrap.sh)
		if b, err := t.cl().Output("show-options", "-wqv", "-t", t.win, "@cl_relayout"); err == nil {
			r := strings.TrimSpace(string(b))
			if r != t.watch.prevRelayout && (t.watch.prevRelayout != "" || r != "") && len(panes) > 1 && tc != nil {
				arrange()
			}
			t.watch.prevRelayout = r
		}
	}
	// organisation effective changée (réglage global ou du projet) : remise en page, sans relance (#153)
	// configuration relue SOUS pubMu : une bascule arrivée pendant un tour lent est déjà prise en compte par
	// relayoutNow (même signature), ce tour ne remet pas en page une seconde fois ni ne ramène l'ancienne valeur
	if cfgL := t.hs().conf(); !fast { // UNE photo de la configuration pour la signature et pour la mise en page
		sig := layoutSig(cfgL, t.key)
		if t.watch.layoutSig != "" && sig != t.watch.layoutSig && !ro && len(panes) > 1 {
			if !t.arrangeWith(cfgL, cps, w, h, leader, tc) { // échec de transport : signature inchangée, retenté au tour suivant
				sig = t.watch.layoutSig
			}
			arranged = true
		}
		t.watch.layoutSig = sig
	}
	busy := false
	if tc != nil {
		sig := core.ActiveSignature(*tc)
		busy = sig != ""
		if !ro && !fast && sig != t.watch.prevSig {
			t.watch.prevSig = sig
			arrange()
		}
	}
	// panes cachés (#136) : recensement unique (fenêtre + réserve) pour la carte
	// Team ; la règle n'est appliquée que par le launcher qui a la main
	if !fast {
		if t.refreshVis(tc, cfg, !ro) {
			// panes cachés ou ramenés : fenêtre relue, visibles remis en page ; la
			// variation du nombre de panes n'est pas un nouveau teammate
			if panes2, w2, h2, z2, v2, err := t.readWin(); err == nil && len(panes2) > 0 {
				panes, w, h, zoomed, visible = panes2, w2, h2, z2, v2
				cps = corePanes(panes)
			}
			t.watch.prevCount, t.watch.wait = len(panes), 0
			arrange()
		}
	}
	// un pane de plus : attendre que la team ait inscrit tous les agents (le
	// leader n'a pas de tmuxPaneId), au plus 10 tours, puis mise en page
	if n := len(panes); !fast && !ro {
		if n != t.watch.prevCount {
			t.watch.prevCount = n
			if n > 1 {
				t.watch.wait = 10
			}
		}
		if t.watch.wait > 0 {
			t.watch.wait--
			registered := 0
			if tc != nil {
				for _, m := range tc.Members {
					if m.PaneID != "" {
						registered++
					}
				}
			}
			if registered >= n-1 || t.watch.wait == 0 {
				t.watch.wait = 0
				arrange()
			}
		}
		// fenêtre redimensionnée : la géométrie de la team (TeamRows) est
		// réappliquée à la nouvelle taille
		if resized && n > 1 && (w != t.watch.prevW || h != t.watch.prevH) {
			arrange()
		}
		t.watch.prevW, t.watch.prevH = w, h
	}
	if arranged {
		// panes échangés et géométrie changée : relus une seule fois
		if panes2, w2, h2, z2, v2, err := t.readWin(); err == nil && len(panes2) > 0 {
			panes, w, h, zoomed, visible = panes2, w2, h2, z2, v2
			cps = corePanes(panes)
		}
	}
	// teintes : actifs éclaircis, inactifs assombris (après la mise en page,
	// qui remet la couleur de base) ; l'interface les reçoit tout de suite
	if !ro {
		t.shade(cfg, panes, cps, leader, tc)
		t.syncHeaders(panes, leader, tc)
	}
	t.publish(panes, w, h, zoomed, visible, leader, tc, busy)
}

// tmuxFn : le client de contrôle sous la forme attendue par core (panes cachés).
func (t *projTerm) tmuxFn() core.SessionTmux {
	return func(args ...string) (string, error) {
		c := t.cl()
		if c == nil {
			return "", errClientClosed
		}
		b, err := c.Output(args...)
		return string(b), err
	}
}

// refreshVis : relève les panes du projet (fenêtre et réserve), applique la
// règle si own (le launcher a la main) et dit si des panes ont bougé. Les cartes
// sont renvoyées quand l'état visible / caché / actif d'un pane change.
func (t *projTerm) refreshVis(tc *core.TeamConfig, cfg core.Config, own bool) bool {
	f, inCtr := t.tmuxFn(), !t.host.Load()
	home := core.ProjectHome(f, t.win, inCtr)
	panes, choices, err := core.ProjectPanes(f, t.win, home, inCtr)
	if err != nil {
		return false
	}
	tc = core.WithPaneActivity(tc, core.PaneTitles(panes)) // titres des panes de la fenêtre ET de la réserve
	moved := false
	if own && tc != nil {
		if res, err := core.ApplyPaneVisOn(f, t.win, home, panes, choices, tc, cfg.HideIdleArgOf(t.path), time.Now().Unix()); err == nil && res.Changed() {
			moved = true
			if p2, c2, err := core.ProjectPanes(f, t.win, home, inCtr); err == nil {
				panes, choices = p2, c2
			}
		}
	}
	var sig strings.Builder
	for _, p := range panes {
		fmt.Fprintf(&sig, "%s:%v:%s;", p.ID, p.Hidden, choices[p.ID])
	}
	if tc != nil {
		sig.WriteString(core.ActiveSignature(*tc))
	}
	t.mu.Lock()
	t.vis, t.visChoices = panes, choices
	changed := t.visSig != sig.String()
	t.visSig = sig.String()
	t.mu.Unlock()
	if changed {
		t.hs().pushTeam(t.path) // carte Team tout de suite, depuis la mémoire
	}
	return moved
}

// teamPanes : panes du projet cachés compris, relevés par le watcher (carte Team).
func (t *projTerm) teamPanes() ([]core.ProjPane, map[string]string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ch := map[string]string{}
	for k, v := range t.visChoices {
		ch[k] = v
	}
	return append([]core.ProjPane(nil), t.vis...), ch
}

// hiddenCount : panes cachés du projet (question de fermeture).
func (t *projTerm) hiddenCount() int {
	n := 0
	for _, p := range func() []core.ProjPane { ps, _ := t.teamPanes(); return ps }() {
		if p.Hidden {
			n++
		}
	}
	return n
}

// teamToggle : double-clic sur un teammate de la carte Team : bascule visible ↔
// caché d'un inactif ; refus (actif, leader, cdp, lecture seule, projet fermé)
// rendu en message. Appliqué tout de suite.
func (t *projTerm) teamToggle(pane string) (bool, string) {
	if t.isReadOnly() {
		return false, "lecture seule : un autre launcher a la main sur ce projet"
	}
	if t.cl() == nil {
		return false, "projet fermé"
	}
	if msg := t.hs().conf().HideIdleRefusal(t.path); msg != "" { // masquage désactivé (global #188, ou « no hide » du projet #209)
		return false, msg
	}
	t.mu.Lock()
	tc := t.team // team du dernier tour : pas de relecture des fichiers (parfois lents)
	t.mu.Unlock()
	if tc == nil {
		return false, "team en cours de lecture, réessayez"
	}
	f, inCtr := t.tmuxFn(), !t.host.Load()
	home := core.ProjectHome(f, t.win, inCtr)
	t.pubMu.Lock() // @cl_panevis écrit hors d'un tour du watcher
	r := core.TogglePane(f, t.win, home, tc, pane, inCtr)
	t.pubMu.Unlock()
	if !r.OK {
		return false, r.Msg
	}
	t.applyNow() // règle appliquée, visibles remis en page, géométrie et carte publiées
	return true, ""
}

// shade : teinte des panes de la team (actifs éclaircis, inactifs assombris).
func (t *projTerm) shade(cfg core.Config, panes []winPaneFull, cps []core.WinPane, leader string, tc *core.TeamConfig) {
	if tc == nil {
		return
	}
	for _, m := range tc.Members {
		if m.PaneID == "" || m.PaneID == leader || !hasPane(panes, m.PaneID) {
			continue
		}
		m := m
		shade := core.PaneShade(cfg, t.col(), &m, false)
		core.SetPaneColor(t.cl(), cps, m.PaneID, shade)
		for i := range panes {
			if panes[i].ID == m.PaneID {
				panes[i].Style = "bg=colour" + shade
			}
		}
	}
}

// syncHeaders : mêmes options tmux que la coque Linux quand l'interface native a la
// main (#152) — une ligne de titre par pane (options de fenêtre) et @cl_state /
// @cl_name de chaque pane, posés seulement quand l'état change (relu de tmux toutes
// les 30 s au cas où un pane aurait été recréé). Appelé sous pubMu.
func (t *projTerm) syncHeaders(panes []winPaneFull, leader string, tc *core.TeamConfig) {
	ids := make([]string, len(panes))
	for i, p := range panes {
		ids[i] = p.ID
	}
	hs := core.PaneHeaders(ids, leader, tc)
	sig := core.HeaderSignature(hs)
	if sig == t.hdrSig && time.Since(t.hdrAt) < 30*time.Second {
		return
	}
	cl := t.cl()
	core.SetWindowHeaders(cl, t.win)
	core.SyncPaneHeaders(cl, t.win, hs)
	t.hdrSig, t.hdrAt = sig, time.Now()
}

// layoutSig : organisation effective du projet key, avec la largeur du leader quand elle compte (« left »).
func layoutSig(cfg core.Config, key string) string {
	m := cfg.LayoutOf(key)
	if m == core.LayoutLeft {
		return fmt.Sprintf("%s/%d", m, cfg.LayoutLeftLeaderPct)
	}
	return m
}

// relayoutNow : remet le projet en page tout de suite si son organisation effective a changé depuis la
// dernière mise en page (bascule du bouton, LAYOUT_MODE enregistré) — sans attendre le tour du surveillant,
// qui peut durer plusieurs secondes sur un partage réseau (#153). Sous pubMu comme un tour. Coût : DEUX
// allers-retours sur le canal tmux (lecture de la fenêtre ; mise en page + relecture envoyées d'un coup) —
// sous Windows chacun traverse wsl.exe / kubectl exec : plusieurs centaines de ms. Mesuré dans la trace de
// performance (« bascule : … »).
func (t *projTerm) relayoutNow() {
	if t.isReadOnly() {
		return
	}
	t.pubMu.Lock()
	defer t.pubMu.Unlock()
	cfg := t.hs().conf() // UNE photo : signature et plan en sont tirés
	sig := layoutSig(cfg, t.key)
	if sig == t.watch.layoutSig { // rien de changé (jamais mise en page : la bascule s'applique quand même tout de suite — le tour, peut-être lent, ne la défait pas : même signature)
		return
	}
	if h := relayoutMid.Get(); h != nil {
		h()
	}
	c := t.cl()
	if c == nil {
		return
	}
	start, rounds0 := time.Now(), c.rounds.Load()
	panes, w, h, zoomed, visible, err := t.readWin()
	tRead := time.Since(start)
	if err != nil { // fenêtre illisible : la signature reste l'ancienne, le tour du surveillant retente
		return
	}
	if len(panes) <= 1 { // rien à disposer : la nouvelle organisation s'appliquera à l'arrivée des panes
		t.watch.layoutSig = sig
		return
	}
	var ids strings.Builder
	for _, p := range panes {
		ids.WriteString(p.ID + "\n")
	}
	leader := leaderID(ids.String())
	t.mu.Lock()
	tc := t.team
	t.mu.Unlock()
	arrangeCalls.Add(1)
	plan := t.planArrange(cfg, corePanes(panes), w, h, leader, tc)
	t1 := time.Now()
	list := []string{"list-panes", "-t", t.win, "-F", paneFormat}
	cmds := append(append([][]string{}, plan.Cmds...), list)
	outs, errs := c.Batch(cmds) // échanges, géométrie, couleurs ET relecture : un seul aller-retour
	last := len(cmds) - 1
	for _, e := range errs { // échec de transport (wsl.exe, kubectl exec) : pas un refus de tmux, signature inchangée, retenté au tour suivant
		if core.IsTransportErr(e) {
			return
		}
	}
	if plan.Fallback != nil && errs[plan.LayoutAt] != nil { // tmux refuse « leader à gauche » : repli sur « top »
		fb := append(append([][]string{}, plan.Fallback...), list)
		o2, e2 := c.Batch(fb)
		outs[last], errs[last] = o2[len(fb)-1], e2[len(fb)-1]
	}
	t.noteFallback(plan.Fallback != nil && errs[plan.LayoutAt] != nil)
	t.watch.layoutSig = sig // seulement après la mise en page
	tArrange := time.Since(t1)
	if errs[last] == nil {
		if p2, w2, h2, z2, v2, err := t.parseWin(outs[last]); err == nil && len(p2) > 0 {
			panes, w, h, zoomed, visible = p2, w2, h2, z2, v2
		}
	} else if p2, w2, h2, z2, v2, err := t.readWin(); err == nil && len(p2) > 0 {
		panes, w, h, zoomed, visible = p2, w2, h2, z2, v2
	}
	t2 := time.Now()
	t.publish(panes, w, h, zoomed, visible, leader, tc, tc != nil && core.ActiveSignature(*tc) != "")
	t.hs().trace("bascule : lecture", t.name, tRead, "1 aller-retour")
	t.hs().trace("bascule : mise en page", t.name, tArrange, fmt.Sprintf("%d commandes, 1 aller-retour", len(cmds)))
	t.hs().trace("bascule : publication", t.name, time.Since(t2))
	rounds := c.rounds.Load() - rounds0
	lastRelayoutRounds.Store(rounds)
	t.hs().trace("bascule : remise en page", t.name, time.Since(start), fmt.Sprintf("%d aller(s)-retour(s) tmux", rounds))
}

// relayoutOpen : relayoutNow de chaque projet ouvert (après un enregistrement de config.conf).
func (a *App) relayoutOpen() {
	a.mu.Lock()
	terms := make([]*projTerm, 0, len(a.terms))
	for _, t := range a.terms {
		terms = append(terms, t)
	}
	a.mu.Unlock()
	for _, t := range terms {
		go t.relayoutNow()
	}
}

// applyNow : applique la règle des panes cachés et publie tout de suite la
// géométrie et la carte Team, sans attendre le tour du watcher (bascule
// manuelle). Utilise la team déjà lue (pas de relecture des fichiers, parfois
// lents) ; sous pubMu comme un tour.
func (t *projTerm) applyNow() {
	t.pubMu.Lock()
	defer t.pubMu.Unlock()
	t.mu.Lock()
	tc, ro := t.team, t.readOnly
	t.mu.Unlock()
	panes, w, h, zoomed, visible, err := t.readWin()
	if err != nil || len(panes) == 0 {
		return
	}
	cfg := t.hs().conf()
	var ids strings.Builder
	for _, p := range panes {
		ids.WriteString(p.ID + "\n")
	}
	leader := leaderID(ids.String())
	if t.refreshVis(tc, cfg, !ro) {
		if p2, w2, h2, z2, v2, err := t.readWin(); err == nil && len(p2) > 0 {
			panes, w, h, zoomed, visible = p2, w2, h2, z2, v2
		}
		t.watch.prevCount, t.watch.wait = len(panes), 0
		t.arrange(corePanes(panes), w, h, leader, tc)
		if p2, w2, h2, z2, v2, err := t.readWin(); err == nil && len(p2) > 0 {
			panes, w, h, zoomed, visible = p2, w2, h2, z2, v2
		}
	}
	if !ro {
		t.shade(cfg, panes, corePanes(panes), leader, tc)
		t.syncHeaders(panes, leader, tc)
	}
	busy := tc != nil && core.ActiveSignature(*tc) != ""
	t.publish(panes, w, h, zoomed, visible, leader, tc, busy)
}

// registry : registre des teammates du template, relu au plus toutes les 60 s.
func (t *projTerm) registry() []core.Teammate {
	t.mu.Lock()
	if t.reg != nil && time.Since(t.regAt) < time.Minute {
		r := t.reg
		t.mu.Unlock()
		return r
	}
	t.mu.Unlock()
	var r []core.Teammate
	if t.user == nil || t.user.host { // l'hôte du poste est celui de l'identité : son ~/.claude est le sien
		r = core.ReadTeammates(t.fsPath())
	} else { // projet de conteneur : le registre vient de l'instantané du compagnon, comme la carte d'un projet non ouvert (une seule source, #419)
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		var tpl string
		r, tpl, _ = t.user.u.teamBase(ctx, t.user.backend, t.user.e, t.user.cat, t.user.nm)
		cancel()
		t.mu.Lock()
		t.tpl = tpl
		t.mu.Unlock()
	}
	t.mu.Lock()
	if len(r) == 0 && t.user != nil && !t.user.host { // registre vide (compagnon en échec ?) : jamais mis en cache 60 s
		t.mu.Unlock()
		return r
	}
	t.reg, t.regAt = r, time.Now()
	t.mu.Unlock()
	return r
}

// resetRegistry : le registre est relu au prochain appel (compagnon réécrit, #250).
func (t *projTerm) resetRegistry() {
	t.mu.Lock()
	t.reg = nil
	t.mu.Unlock()
}

// teamRows : lignes de la carte Team depuis la mémoire du watcher (panes, team,
// registre en cache) : aucun accès disque lent, utilisable à chaque changement.
func (t *projTerm) teamRows() []core.TeamLine {
	panes, choices := t.teamPanes()
	t.mu.Lock()
	tc := t.team
	t.mu.Unlock()
	return core.TeamLinesFor(t.registry(), core.LiveMembers(tc, panes), panes, choices, t.hs().conf().HideIdleArgOf(t.path), time.Now().Unix())
}

// refreshTeamOnPaneCount : projet de conteneur — quand le nombre de panes change (un teammate démarre ou s'arrête), la config de team est relue tout de suite (hors cache 5 s) en tâche de fond,
// puis la carte Team est renvoyée (pushTeamNow) ; sans cela, un membre ajouté attendrait le tour lent (#419). Un seul tour à la fois.
func (t *projTerm) refreshTeamOnPaneCount(n int) {
	if t.user == nil || t.user.host {
		return
	}
	t.mu.Lock()
	changed := t.teamPanes0 != n
	t.teamPanes0 = n
	if !changed || t.teamBusy {
		t.mu.Unlock()
		return
	}
	t.teamBusy = true
	t.mu.Unlock()
	go func() {
		o := t.user
		o.u.teamCacheOf(o.backend, o.e).Invalidate(o.cat, o.nm)
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		tc := o.u.projectTeam(ctx, o.backend, o.e, o.cat, o.nm)
		cancel()
		t.mu.Lock()
		if tc != nil {
			t.teamRaw = tc
			t.team = core.WithPaneActivity(tc, infoTitles(t.infos))
		}
		t.teamBusy = false
		t.mu.Unlock()
		o.u.pushTeamNow(t.path)
	}()
}

// teamCard : carte Team d'un projet de conteneur ouvert : MÊME fusion que le projet non ouvert (decorateTeam), panes en plus. Lignes et en-tête.
func (t *projTerm) teamCard() ([]core.TeamLine, core.TeamHead) {
	lines := t.teamRows()
	t.mu.Lock()
	tpl, tc := t.tpl, t.team
	t.mu.Unlock()
	return decorateTeam(lines, t.registry(), tpl, tc, true)
}

// findTeam : config.json de la team du projet (compté pour les tests : une
// recherche par tour).
func (t *projTerm) findTeam() string {
	if t.user != nil && !t.user.host { // jamais le ~/.claude du serveur pour un projet d'utilisateur
		return ""
	}
	atomic.AddInt32(&t.finds, 1)
	return core.FindTeamConfig(t.fsPath())
}

// heartbeat : propriétaire (#48) ; si un autre launcher a pris la main,
// l'onglet passe en lecture seule.
func (t *projTerm) heartbeat() {
	c := t.cl()
	b, err := c.Output("display-message", "-p", "-t", t.win, core.OwnerFormat)
	if err != nil {
		return
	}
	if o := core.ParseOwner(strings.TrimSpace(string(b))); o.Id != "" && o.Id != core.LauncherID() {
		t.mu.Lock()
		t.readOnly, t.owner = true, o.Id
		t.mu.Unlock()
		t.hs().setMsg("⬢ " + o.Id + " a pris la main sur " + t.name + " : lecture seule — Entrée sur le projet pour la reprendre")
		t.setState("ready", "")
		t.govern() // le pilote décide de la taille (#126)
		return
	}
	_ = c.Send("set-option", "-t", t.win, "@cl_owner_at", strconv.FormatInt(time.Now().Unix(), 10))
}

// relayout : mise en page forcée (Ctrl+B R de la coque).
func (t *projTerm) relayout(force bool) {
	panes, w, h, _, _, err := t.readWin()
	if err != nil || len(panes) <= 1 {
		t.hs().setMsg("Relayout : pas de team active (1 seul pane)")
		return
	}
	var ids strings.Builder
	for _, p := range panes {
		ids.WriteString(p.ID + "\n")
	}
	tp := ""
	if t.user == nil || t.user.host { // jamais le ~/.claude du serveur pour un projet d'utilisateur ; l'hôte du poste est celui de l'identité
		tp = core.FindTeamConfig(t.fsPath())
	}
	if tp == "" && force {
		t.hs().setMsg("Relayout : aucune team trouvée pour " + t.name)
	}
	var tc *core.TeamConfig
	if tp != "" {
		if x, err := core.ReadTeam(tp); err == nil {
			tc = &x
		}
	}
	t.arrange(corePanes(panes), w, h, leaderID(ids.String()), tc)
	t.poke()
}

// planArrange : commandes tmux de la mise en page du projet (classement, organisation effective PROJECT_LAYOUTS puis
// LAYOUT_MODE, #153), sans rien envoyer.
func (t *projTerm) planArrange(cfg core.Config, panes []core.WinPane, w, h int, leader string, tc *core.TeamConfig) core.ArrangePlan {
	ids := make([]string, len(panes))
	for i, p := range panes {
		ids[i] = p.ID
	}
	top, bot := core.Classify(ids, leader, tc, t.orderFile())
	cfg.LayoutMode = cfg.LayoutOf(t.key)
	return core.PlanArrange(cfg, t.win, panes, w, h, top, bot, t.col())
}

func (t *projTerm) arrange(panes []core.WinPane, w, h int, leader string, tc *core.TeamConfig) {
	_ = t.arrangeWith(t.hs().conf(), panes, w, h, leader, tc)
}

// arrangeWith : arrange avec la photo de configuration cfg (la même que celle dont la signature d'organisation
// est tirée : jamais deux lectures qui pourraient différer).
// Rend faux si la mise en page n'a pas pu être faite (échec de transport) : à retenter, sans fixer de signature.
func (t *projTerm) arrangeWith(cfg core.Config, panes []core.WinPane, w, h int, leader string, tc *core.TeamConfig) bool {
	if t.isReadOnly() || len(panes) <= 1 {
		return true
	}
	arrangeCalls.Add(1)
	fellBack, transport := t.planArrange(cfg, panes, w, h, leader, tc).ExecChecked(t.cl())
	if transport {
		return false
	}
	t.noteFallback(fellBack)
	return true
}

// fallbackMsg : message de pied de volet du repli « leader en haut » (#222).
func (t *projTerm) fallbackMsg() string {
	return "⚠ " + t.name + " : leader à gauche refusé par tmux — mise en page « leader en haut » appliquée"
}

// noteFallback : le repli « leader en haut » ne se dit qu'une fois par cause (#222). fell = « leader à gauche »
// refusé à cette mise en page ; faux (réussi, ou le projet ne demande plus « left ») remet l'état à zéro et efface
// le message s'il est encore celui-là.
func (t *projTerm) noteFallback(fell bool) {
	if fell {
		if !t.fbSaid.Swap(true) {
			t.hs().setMsgSoon(t.fallbackMsg())
		}
		return
	}
	if t.fbSaid.Swap(false) {
		t.hs().clearMsgIf(t.fallbackMsg())
	}
}

// publish : géométrie, couleurs et noms des panes pour l'interface ; panes
// nouveaux amorcés.
func (t *projTerm) publish(panes []winPaneFull, w, h int, zoomed bool, visible, leader string, tc *core.TeamConfig, busy bool) {
	geo := map[string]PaneGeom{}
	if _, _, g, err := parseLayout(visible); err == nil {
		for _, p := range g {
			geo[p.ID] = p
		}
	}
	members := map[string]core.TeamMember{}
	if tc != nil {
		for _, m := range tc.Members {
			if m.PaneID != "" {
				members[m.PaneID] = m
			}
		}
	}
	msg := &LayoutMsg{Cols: w, Rows: h, Zoomed: zoomed, Leader: leader}
	for _, p := range panes {
		g, ok := geo[p.ID]
		if !ok {
			continue // masqué (zoom d'un autre pane)
		}
		// ligne de titre (pane-border-status top, #152) : la cellule de la mise en page garde sa
		// hauteur, mais un pane de la rangée du haut perd sa première ligne (pane_top = Y+1) : le
		// terminal de l'interface a une ligne de moins, comme le pane tmux (sinon une ligne vide
		// en bas). Y reste la cellule : l'en-tête de l'interface prend la place du titre.
		if d := p.top - g.Y; d > 0 && d <= 1 && g.H > d {
			g.H -= d
		}
		v := PaneView{ID: p.ID, X: g.X, Y: g.Y, W: g.W, H: g.H, Active: p.active, Name: p.cmd,
			Bg: core.Colour256Hex(strings.TrimPrefix(styleBg(p.Style), "colour"))}
		if v.Bg == "" {
			v.Bg = core.Colour256Hex(t.col())
		}
		var mp *core.TeamMember
		if m, ok := members[p.ID]; ok {
			mp = &m
		}
		v.State = core.PaneState(mp, p.ID == leader) // même source que la teinte et la carte TEAM
		switch m, ok := members[p.ID]; {
		case p.ID == leader:
			v.Name, v.Role = "team-lead", "leader"
		case ok && m.AgentType == "cdp":
			v.Name, v.Role = m.Name, "cdp"
		case ok && m.IsActive:
			v.Name, v.Role = m.Name, "actif"
		case ok:
			v.Name, v.Role = m.Name, "inactif"
		}
		msg.Panes = append(msg.Panes, v)
	}
	t.mu.Lock()
	same := t.layout != nil && layoutEqual(*t.layout, *msg)
	// pane redimensionné par tmux (bordure glissée #135, zoom, autre client) :
	// le terminal de l'interface replie ses lignes autrement que tmux ; il est
	// recapturé une fois la taille stable
	// seuls les panes concernés, recapture légère ; plein écran (aller ou
	// retour) : tout de suite, sans anti-rebond (#138)
	var resizedPanes []string
	zoomToggled := t.layout != nil && t.layout.Zoomed != msg.Zoomed
	if t.layout != nil {
		old := map[string][2]int{}
		for _, p := range t.layout.Panes {
			old[p.ID] = [2]int{p.W, p.H}
		}
		for _, p := range msg.Panes {
			if o, ok := old[p.ID]; ok && o != [2]int{p.W, p.H} && t.seen[p.ID] {
				resizedPanes = append(resizedPanes, p.ID)
			}
		}
	}
	// pane qui quitte la fenêtre (caché, #136) : le client en mode contrôle ne
	// reçoit plus sa sortie ; oublié, il est recapturé à son retour
	if t.layout != nil {
		cur := map[string]bool{}
		for _, p := range panes {
			cur[p.ID] = true
		}
		for _, p := range t.layout.Panes {
			if !cur[p.ID] {
				delete(t.seen, p.ID)
			}
		}
	}
	zoomAt := t.zoomAt
	t.layout = msg
	busyChanged := t.busy != busy
	t.busy = busy
	var fresh []string
	for _, p := range panes {
		if !t.seen[p.ID] {
			fresh = append(fresh, p.ID)
		}
	}
	t.mu.Unlock()
	if !same {
		t.emit("layout", map[string]any{"layout": msg})
	}
	for _, p := range fresh {
		t.seed(p)
	}
	if zoomToggled && !zoomAt.IsZero() {
		t.hs().trace("plein écran : mise en page", t.name, time.Since(zoomAt), fmt.Sprintf("zoom=%v, %d pane(s) à recapturer", msg.Zoomed, len(resizedPanes)))
	}
	if zoomToggled {
		for _, p := range resizedPanes {
			t.seedPane(p, true)
		}
	} else if len(resizedPanes) > 0 {
		t.reseedLater(resizedPanes...)
	}
	if busyChanged {
		t.hs().changed()
	}
}

func layoutEqual(a, b LayoutMsg) bool {
	if a.Cols != b.Cols || a.Rows != b.Rows || a.Zoomed != b.Zoomed || a.Leader != b.Leader || len(a.Panes) != len(b.Panes) {
		return false
	}
	for i := range a.Panes {
		if a.Panes[i] != b.Panes[i] {
			return false
		}
	}
	return true
}

// styleBg : « colourN » de « bg=colourN » (window-style d'un pane).
func styleBg(style string) string {
	for _, f := range strings.Split(style, ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(f), "bg="); ok {
			return v
		}
	}
	return ""
}

func hasPane(panes []winPaneFull, id string) bool {
	for _, p := range panes {
		if p.ID == id {
			return true
		}
	}
	return false
}

func corePanes(panes []winPaneFull) []core.WinPane {
	out := make([]core.WinPane, len(panes))
	for i, p := range panes {
		out[i] = p.WinPane
	}
	return out
}

// leaderID : le teamleader est le premier pane créé (plus petit %id).
func leaderID(ids string) string {
	id, _ := core.LeaderOf(ids)
	return id
}

// hostTarget : socket et session tmux de l'hôte, lues sous t.mu — prepareHost les écrit sous ce verrou, pendant que Snapshot
// (canForce) et le rafraîchissement les lisent depuis d'autres goroutines.
func (t *projTerm) hostTarget() (sock, sess string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sock, t.sess
}

// leaderPane : pane du teamleader d'après la dernière mise en page publiée (« %5 »), vide si inconnu.
func (t *projTerm) leaderPane() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.layout == nil {
		return ""
	}
	return t.layout.Leader
}

// col : couleur tmux 256 courante du projet (changeable à chaud par setColor).
func (t *projTerm) col() string {
	if p := t.colorA.Load(); p != nil {
		return *p
	}
	return t.color
}

// setColor : nouvelle couleur de l'onglet ouvert (réglage du projet changé).
func (t *projTerm) setColor(c string) { t.colorA.Store(&c) }

// endPrep : ferme prepDone (une seule fois) — appelé quand prepare() rend la main, et en filet à la sortie de run().
func (t *projTerm) endPrep() {
	if t.prepDone != nil {
		t.prepOnce.Do(func() { close(t.prepDone) })
	}
}

// waitRun : attend que prepare() ait rendu la main — au plus d. Faux : ouverture toujours en cours à l'échéance. Onglet admin (prepDone nil) : rend aussitôt.
func (t *projTerm) waitRun(d time.Duration) bool {
	if t.prepDone == nil {
		return true
	}
	select {
	case <-t.prepDone:
		return true
	case <-time.After(d):
		return false
	}
}
