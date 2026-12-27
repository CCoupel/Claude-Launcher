package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// panelScript : un faux Claude Code avec panneau latéral peint par effacement
// (fond colour235, EL), suivi de la souris (1002 + SGR) et curseur masqué,
// et de l'historique au-dessus de l'écran.
const panelScript = `#!/bin/sh
i=1; while [ $i -le 60 ]; do echo "historique $i"; i=$((i+1)); done
printf '\033[?1002h\033[?1006h\033[?25l\033[2J\033[H'
printf '\033[1;1H\033[1mClaude Code\033[0m v2'
r=1; while [ $r -le 12 ]; do printf '\033[%d;40H\033[48;5;235m\033[K' $r; r=$((r+1)); done
printf '\033[1;41H\033[38;5;220mSession\033[39m 87 %%\033[2;41HAucun milestone\033[0m'
printf '\033[14;1H\033[44m bandeau \033[0m fin\033[5;3Hprêt'
exec cat
`

// seededPane : ouvre un projet (tmux de test) dont le leader est panelScript,
// redemande l'amorçage et rejoue ce flux dans un pane tmux de référence de
// même taille (un autre serveur) : tmux sert d'émulateur de référence pour
// comparer cellule par cellule. Renvoie un appel tmux sur chaque serveur et
// la cible du pane d'origine.
func seededPane(t *testing.T) (orig, ref func(...string) string, leader string) {
	t.Helper()
	h := openPanel(t)
	pt, sock := h.pt, h.sock
	refSock := sock + "-ref"
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", refSock, "kill-server").Run() })
	leader = pt.lastLayout().Leader
	orig, ref = h.tm, func(args ...string) string {
		out, _ := exec.Command("tmux", append([]string{"-L", refSock}, args...)...).Output()
		return string(out)
	}
	// amorçage redemandé (comme une recapture après redimensionnement)
	seed := h.reseeded(t, leader, func() { pt.resync() })
	size := strings.Fields(orig("display", "-p", "-t", leader, "#{pane_width} #{pane_height}"))
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "seed"), []byte(seed), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "conf"), []byte("set -g status off\n"), 0o644)
	if out, err := exec.Command("tmux", "-L", refSock, "-f", filepath.Join(dir, "conf"), "new-session", "-d",
		"-x", size[0], "-y", size[1], "cat "+filepath.Join(dir, "seed")+"; exec sleep 600").CombinedOutput(); err != nil {
		t.Fatalf("pane de référence : %v %s", err, out)
	}
	time.Sleep(500 * time.Millisecond)
	return orig, ref, leader
}

// panelHost : projet ouvert sur l'hôte (tmux de test) avec panelScript pour leader.
type panelHost struct {
	a          *App
	r          *recorder
	pt         *projTerm
	path, sock string
	tm         func(...string) string
}

func openPanel(t *testing.T) *panelHost { t.Helper(); return openWith(t, panelScript) }

// openWith : idem avec un autre faux claude (script).
func openWith(t *testing.T, script string) *panelHost {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("pas de tmux sous Windows")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	base214(t) // v8 : le projet est celui du poste (host/TEST/alpha), ouvert par l'instance de l'identité ; la coque native ne sert que la fenêtre
	id := id214("TEST", "alpha")
	sock := "cl-desk-seed-" + strconv.Itoa(os.Getpid())
	t.Setenv("CL_DESK_SOCKET", sock)
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", sock, "kill-server").Run() })
	fake := filepath.Join(t.TempDir(), "claude")
	_ = os.WriteFile(fake, []byte(script), 0o755)
	t.Setenv("CL_CLAUDE_BIN", fake)
	var r recorder
	a := newApp(t, r.emit)
	if res := dispatchJSON(t, a, "open", map[string]any{"path": id}); res["ok"] == false {
		t.Fatalf("open : %v", res)
	}
	pt := a.local.get(core.StationIdentity(), "").term(id)
	if pt == nil {
		t.Fatal("onglet absent après open")
	}
	pt.resize(100, 30)
	r.wait(t, 20*time.Second, "ready", isTerm(id, "status", func(e map[string]any) bool { return e["state"] == "ready" }))
	r.wait(t, 10*time.Second, "layout", isTerm(id, "layout", nil))
	end := time.Now().Add(30 * time.Second)
	for !strings.Contains(r.output(id), "prêt") && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
	}
	h := &panelHost{a: a, r: &r, pt: pt, path: id, sock: sock}
	h.tm = func(args ...string) string {
		out, _ := exec.Command("tmux", append([]string{"-L", sock}, args...)...).Output()
		return string(out)
	}
	return h
}

// reseeded : flux d'amorçage du pane qui suit l'action do.
func (h *panelHost) reseeded(t *testing.T, pane string, do func()) string {
	t.Helper()
	n := h.r.count()
	do()
	end := time.Now().Add(30 * time.Second)
	for time.Now().Before(end) {
		for _, e := range h.r.since(n) {
			if e["_name"] == "term" && e["kind"] == "out" && e["path"] == h.path {
				for _, c := range e["chunks"].([]any) {
					c := c.(map[string]any)
					if c["pane"] == pane && c["reset"] == true {
						return c["data"].(string)
					}
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("pas d'amorçage de %s", pane)
	return ""
}

// #134 : le pane amorcé a exactement les cellules (caractères et couleurs) de
// la grille de tmux, zones peintes par effacement comprises (panneau latéral
// de Claude Code), en écran comme en historique.
func TestSeedMatchesTmuxGrid(t *testing.T) {
	orig, ref, leader := seededPane(t)
	want := orig("capture-pane", "-p", "-e", "-N", "-t", leader)
	got := ref("capture-pane", "-p", "-e", "-N")
	if !strings.Contains(want, "\x1b[48;5;235m") {
		t.Fatalf("panneau absent de l'original :\n%q", want)
	}
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	if len(wl) != len(gl) {
		t.Fatalf("lignes : %d attendu %d", len(gl), len(wl))
	}
	for i := range wl {
		if wl[i] != gl[i] {
			t.Errorf("ligne %d :\n tmux    %q\n amorcé  %q", i, wl[i], gl[i])
		}
	}
	// historique rejoué au-dessus de l'écran (molette sans suivi de la souris)
	if h := ref("capture-pane", "-p", "-S", "-100", "-E", "-1"); !strings.Contains(h, "historique 60") || !strings.Contains(h, "historique 1\n") {
		t.Errorf("historique :\n%s", h)
	}
}

// #135 : les modes demandés par l'application (suivi de la souris en SGR,
// curseur masqué) survivent à l'amorçage : sans eux, xterm.js ne transmet
// plus la souris (redimensionnement du panneau de Claude Code impossible).
func TestSeedKeepsMouseModes(t *testing.T) {
	orig, ref, leader := seededPane(t)
	f := "#{mouse_standard_flag}#{mouse_button_flag}#{mouse_all_flag}#{mouse_sgr_flag} #{cursor_flag}"
	want := strings.TrimSpace(orig("display", "-p", "-t", leader, f))
	if want != "0101 0" {
		t.Fatalf("modes de l'original : %q", want)
	}
	if got := strings.TrimSpace(ref("display", "-p", f)); got != want {
		t.Errorf("modes après amorçage : %q, attendu %q", got, want)
	}
}

func TestSeedDataModes(t *testing.T) {
	m := parseModes("3 4 0 1 1 0 0 1 0 1 1 0 0 0 2 9 20")
	d := seedData(m, "ignoré", "a\x1b[44mb\nc")
	for _, w := range []string{"\x1b[?1049h", "\x1b[?1000h", "\x1b[?1006h", "\x1b[?1h", "\x1b=", "\x1b[?7l", "\x1b[?25l", "\x1b[3;10r", "\x1b[5;4H", "\x1b[0m\r\n\x1b[44mc"} {
		if !strings.Contains(d, w) {
			t.Errorf("%q absent de %q", w, d)
		}
	}
	if strings.Contains(d, "ignoré") {
		t.Error("historique rejoué en écran alternatif")
	}
	// vieux tmux sans ces formats : curseur visible, retour à la ligne
	if d := seedData(parseModes("0 0"), "", "x"); strings.Contains(d, "?25l") || strings.Contains(d, "?7l") {
		t.Errorf("vieux tmux : %q", d)
	}
}

// #135 : une bordure glissée dans l'interface redimensionne le pane dans tmux
// (resize-pane), et le pane redimensionné est recapturé (le terminal de
// l'interface replierait ses lignes autrement que tmux) ; la souris X10
// (onBinary) passe octet pour octet ; l'interface relaie bordures et souris.
//
// #450 : la bordure leader↔teammate se glisse dans les DEUX organisations
// (leader en haut = « top », leader à gauche = « left ») ; l'axe attendu est
// vérifié pour que chaque sous-test couvre bien son organisation.
func TestPaneBorderDragAndMouse(t *testing.T) {
	for _, c := range []struct{ layout, axis string }{{"top", "y"}, {"left", "x"}} {
		t.Run(c.layout, func(t *testing.T) { paneBorderDragAndMouse(t, c.layout, c.axis) })
	}
}

func paneBorderDragAndMouse(t *testing.T, layout, wantAxis string) {
	h := openPanel(t)
	if layout != "top" { // « top » est le défaut du poste de test
		if res := dispatchJSON(t, h.a, "projectApply", map[string]any{"path": h.path, "layout": layout}); res["ok"] != true {
			t.Fatalf("projectApply %s : %v", layout, res)
		}
	}
	leader := h.pt.lastLayout().Leader
	h.tm("split-window", "-h", "-d", "-t", leader, "exec cat")
	end := time.Now().Add(30 * time.Second)
	for len(h.pt.lastLayout().Panes) < 2 && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
	}
	if len(h.pt.lastLayout().Panes) < 2 {
		t.Fatal("second pane absent de la mise en page")
	}
	settle(t) // le surveillant a remis en page le nouveau pane : sa remise en page ne passe pas après le resize
	if got := strings.TrimSpace(h.tm("display", "-p", "-t", leader, "#{pane_at_right}")); (layout == "left") == (got == "1") {
		t.Fatalf("organisation %s non appliquée : pane_at_right du leader = %s", layout, got)
	}
	w0, _ := strconv.Atoi(strings.TrimSpace(h.tm("display", "-p", "-t", leader, "#{pane_width}")))
	axis := "x"
	if strings.TrimSpace(h.tm("display", "-p", "-t", leader, "#{pane_at_right}")) == "1" {
		axis = "y" // l'un sous l'autre (mise en page du launcher)
	}
	if axis != wantAxis {
		t.Fatalf("organisation %s : axe %s, attendu %s", layout, axis, wantAxis)
	}
	want := 20
	f := "#{pane_width}"
	if axis == "y" {
		f = "#{pane_height}"
	}
	seed := h.reseeded(t, leader, func() {
		if _, err := h.a.Dispatch("resizePane", []byte(`{"path":`+strconv.Quote(h.path)+`,"pane":"`+leader+`","kind":"`+axis+`","cols":20}`)); err != nil {
			t.Fatal(err)
		}
	})
	if got := strings.TrimSpace(h.tm("display", "-p", "-t", leader, f)); got != strconv.Itoa(want) {
		t.Errorf("%s du leader : %s, attendu %d (largeur avant %d)", axis, got, want, w0)
	}
	if !strings.Contains(seed, "\x1b[?1002h") {
		t.Errorf("recapture sans les modes : %q", seed)
	}
	// lecture seule : la bordure ne bouge pas
	h.pt.mu.Lock()
	h.pt.readOnly = true
	h.pt.mu.Unlock()
	h.pt.resizePane(leader, axis, 30)
	time.Sleep(300 * time.Millisecond)
	if got := strings.TrimSpace(h.tm("display", "-p", "-t", leader, f)); got != strconv.Itoa(want) {
		t.Errorf("lecture seule : %s", got)
	}
	if b := binaryBytes("\x1b[M \u00a1\u00ff"); b != "\x1b[M \xa1\xff" {
		t.Errorf("souris X10 : %q", b)
	}
	js := asset(t, "app.js")
	for _, w := range []string{"term.onBinary(", "call('resizePane'", "function paneBorder("} {
		if !strings.Contains(js, w) {
			t.Errorf("%s absent de app.js", w)
		}
	}
}

// #137 : le collage entre crochets (?2004, que tmux ne publie pas) est suivi
// dans la sortie du pane et rejoué après une recapture : xterm.js encadre
// alors un collage de plusieurs lignes, reçu par l'agent en une seule saisie.
func TestBracketedPasteAfterReseed(t *testing.T) {
	log := filepath.Join(t.TempDir(), "recu")
	h := openWith(t, "#!/bin/sh\nsleep 1\nprintf '\\033[?2004hprêt\\n'\nstty raw -echo\nexec cat > "+log+"\n")
	leader := h.pt.lastLayout().Leader
	seed := h.reseeded(t, leader, func() { h.pt.resync() })
	if !strings.Contains(seed, "\x1b[?2004h") {
		t.Fatalf("recapture sans le collage entre crochets : %q", seed)
	}
	// collage de 3 lignes tel que xterm.js l'envoie en mode ?2004
	paste := "\x1b[200~un\rdeux\rtrois\x1b[201~"
	h.pt.input(leader, paste)
	end := time.Now().Add(30 * time.Second)
	var got []byte
	for time.Now().Before(end) {
		got, _ = os.ReadFile(log)
		if len(got) >= len(paste) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if string(got) != paste {
		t.Errorf("reçu par l'agent : %q", got)
	}
	// l'application le désactive : plus rejoué
	h.pt.onNotif(Notif{Name: "output", Pane: leader, Data: []byte("\x1b[?20")})
	h.pt.onNotif(Notif{Name: "output", Pane: leader, Data: []byte("04l")}) // séquence coupée entre deux paquets
	if seed := h.reseeded(t, leader, func() { h.pt.resync() }); strings.Contains(seed, "?2004h") {
		t.Errorf("désactivé puis rejoué : %q", seed)
	}
}

func TestScanBracket(t *testing.T) {
	st, tail := scanBracket(0, "", "abc\x1b[?1004;2004hdef")
	if st != 1 {
		t.Errorf("activation (paramètres multiples) : %d", st)
	}
	if st, _ = scanBracket(st, tail, "x\x1bc"); st != -1 {
		t.Errorf("RIS : %d", st)
	}
	if st, _ = scanBracket(0, "", "\x1b[?25l"); st != 0 {
		t.Errorf("autre mode : %d", st)
	}
	// état inconnu (session ouverte avant l'interface) : actif pour claude seulement
	if !bracketFor(0, "claude") || bracketFor(0, "bash") || bracketFor(-1, "claude") || !bracketFor(1, "vim") {
		t.Error("bracketFor")
	}
	if m := parseModes("0 0 0 0 0 0 0 0 0 0 0 0 1 1 0 9 10 claude"); m.cmd != "claude" {
		t.Errorf("commande : %q", m.cmd)
	}
}

// #450 (H4) : une bordure glissée par l'utilisateur n'est pas défaite par la simple activité des teammates (le déclencheur d'activité ne remet pas en page tant que
// le drapeau est posé) ; toute mise en page voulue (organisation, pane en plus ou en moins, fenêtre, relayout) le remet à zéro. La signature d'activité n'est pas simulable
// ici (elle vient de l'état réel de la team) : le test vérifie donc le drapeau que le déclencheur lit, posé par resizePane et remis à faux par arrangeWith.
func TestResizePaneMemoriseLeRedimensionnementManuel450(t *testing.T) {
	h := openPanel(t)
	leader := h.pt.lastLayout().Leader
	h.tm("split-window", "-v", "-d", "-t", leader, "exec cat")
	end := time.Now().Add(30 * time.Second)
	for len(h.pt.lastLayout().Panes) < 2 && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
	}
	settle(t)
	if h.pt.userSized.Load() {
		t.Fatal("drapeau posé avant tout glissement")
	}
	h.pt.resizePane(leader, "y", 10)
	if !h.pt.userSized.Load() {
		t.Error("resizePane doit mémoriser le redimensionnement manuel")
	}
	panes, w, hh, _, _, err := h.pt.readWin()
	if err != nil {
		t.Fatal(err)
	}
	if !h.pt.arrangeWith(h.pt.hs().conf(), corePanes(panes), w, hh, leader, nil) {
		t.Fatal("mise en page refusée")
	}
	if h.pt.userSized.Load() {
		t.Error("une mise en page voulue doit remettre le drapeau à zéro")
	}
}

// #450 : la garde du tick d'activité — userSized posé : pas de mise en page ; à zéro : mise en page ; signature inchangée : jamais.
func TestActiviteRemetEnPageSaufBordureGlissee450(t *testing.T) {
	for _, c := range []struct {
		name      string
		sig, prev string
		userSized bool
		wantRearr bool
	}{
		{"activité changée, rien glissé", "a", "b", false, true},
		{"activité changée, bordure glissée", "a", "b", true, false},
		{"activité inchangée", "a", "a", false, false},
		{"activité inchangée, bordure glissée", "a", "a", true, false},
	} {
		if got := activityRearranges(c.sig, c.prev, c.userSized); got != c.wantRearr {
			t.Errorf("%s : %v, attendu %v", c.name, got, c.wantRearr)
		}
	}
}
