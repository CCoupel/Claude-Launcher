package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// #446 (LOT-4 v8.3.0) — source partagée des milestones d'un dépôt. Contrat : contracts/milestones-cache.md (§2 format, §3 fraîcheur, §4 écriture, §5 .err, §6 ⟳, §7 lecteurs).
// Isolé : CLAUDE_CONFIG_DIR et CL_CACHE_DIR temporaires.

func setup446(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", d)
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	return d
}

func strp(s string) *string { return &s }

// raw446 : un fichier brut valide du dépôt o/r, relevé à `at`.
func raw446(owner, repo string, at time.Time) RawMsData {
	due := "2026-12-20T00:00:00Z"
	due2 := "2027-02-01T00:00:00Z"
	return RawMsData{
		Schema: MsRawSchema, Repo: owner + "/" + repo, FetchedAt: NowMs(at), By: "launcher",
		Milestones: []RawMsMilestone{
			{Title: "v8.3.0", State: "open", OpenIssues: 2, ClosedIssues: 1, DueOn: &due},
			{Title: "v8.4.0", State: "open", OpenIssues: 1, DueOn: &due2},
			{Title: "v8.2.5", State: "closed", ClosedIssues: 4, ClosedAt: strp("2026-12-01T00:00:00Z")},
		},
		IssuesOpen: []RawMsIssue{
			{Number: 446, Title: "carte", Labels: []string{"LOT-4", "EN COURS"}, Milestone: strp("v8.3.0")},
			{Number: 448, Title: "refresh", Labels: []string{"LOT-3"}, Milestone: strp("v8.3.0")},
			{Number: 500, Title: "partage", Labels: []string{"LOT-1"}, Milestone: strp("v8.4.0")},
		},
		IssuesClosedCurrent: []RawMsIssue{{Number: 444, Title: "uid", Labels: []string{"LOT-1"}, Milestone: strp("v8.3.0")}},
		Current:             strp("v8.3.0"),
		Labels:              map[string]string{"LOT-4": "Carte Milestone mutualisée"},
		PRsOpen:             []RawMsPR{{Number: 12, Title: "pr", Draft: true}},
		Release:             &RawMsRelease{Tag: "v8.2.5", PublishedAt: "2026-12-23T18:00:00Z"},
	}
}

func mustJSON446(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ── §2 : validation — tout fichier irrégulier est IGNORÉ (erreur de parse, jamais une erreur affichée) ──────────────────────────────────────────────────

func TestParseMsRaw446Valide(t *testing.T) {
	d, err := ParseMsRaw(mustJSON446(t, raw446("CCoupel", "Claude-Launcher", time.Now())), "ccoupel", "claude-launcher")
	if err != nil {
		t.Fatalf("fichier valide refusé : %v (le dépôt se compare sans casse)", err)
	}
	if len(d.Milestones) != 3 || d.By != "launcher" {
		t.Errorf("contenu : %+v", d)
	}
}

func TestParseMsRaw446Irreguliers(t *testing.T) {
	now := time.Now()
	base := raw446("o", "r", now)
	mut := func(f func(*RawMsData)) []byte { d := base; f(&d); return mustJSON446(t, d) }
	many := make([]RawMsIssue, 501)
	for i := range many {
		many[i] = RawMsIssue{Number: i + 1, Title: "x"}
	}
	cases := map[string][]byte{
		"vide":                    nil,
		"JSON corrompu":           []byte(`{"schema":1,"repo":"o/r",`),
		"pas du JSON":             []byte("hello"),
		"schéma inconnu (2)":      mut(func(d *RawMsData) { d.Schema = 2 }),
		"schéma absent (0)":       mut(func(d *RawMsData) { d.Schema = 0 }),
		"autre dépôt":             mut(func(d *RawMsData) { d.Repo = "o/autre" }),
		"fetched_at illisible":    mut(func(d *RawMsData) { d.FetchedAt = "hier" }),
		"fetched_at absent":       mut(func(d *RawMsData) { d.FetchedAt = "" }),
		"501 issues ouvertes":     mut(func(d *RawMsData) { d.IssuesOpen = many }),
		"trop gros (> 1 Mio)":     append(mustJSON446(t, base), []byte(strings.Repeat(" ", 1<<20))...),
		"type inattendu (schema)": []byte(`{"schema":"1","repo":"o/r","fetched_at":"` + NowMs(now) + `"}`),
		"type inattendu (labels)": []byte(`{"schema":1,"repo":"o/r","fetched_at":"` + NowMs(now) + `","labels":[1,2]}`),
		"type inattendu (issues)": []byte(`{"schema":1,"repo":"o/r","fetched_at":"` + NowMs(now) + `","issues_open":"non"}`),
	}
	for name, b := range cases {
		if _, err := ParseMsRaw(b, "o", "r"); err == nil {
			t.Errorf("%s : accepté, attendu ignoré", name)
		}
	}
}

func TestParseMsRaw446TitresTronquesA200(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.Milestones[0].Title = strings.Repeat("é", 300)
	d.IssuesOpen[0].Title = strings.Repeat("x", 300)
	got, err := ParseMsRaw(mustJSON446(t, d), "o", "r")
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(got.Milestones[0].Title)); n > 200 {
		t.Errorf("titre de milestone de %d caractères, borne 200", n)
	}
	if n := len([]rune(got.IssuesOpen[0].Title)); n > 200 {
		t.Errorf("titre d'issue de %d caractères, borne 200", n)
	}
}

func TestMsRawPath446NomsValides(t *testing.T) {
	setup446(t)
	if p := MsRawPath("o", "r"); !strings.HasSuffix(p, filepath.Join("claude-launcher-cache", "milestones", "o__r.json")) {
		t.Errorf("chemin = %q", p)
	}
	for _, bad := range [][2]string{{"", "r"}, {"o", ""}, {"..", "r"}, {"o", "."}, {"o/x", "r"}, {"o", "r/../x"}, {"o r", "r"}, {strings.Repeat("a", 101), "r"}} {
		if p := MsRawPath(bad[0], bad[1]); p != "" {
			t.Errorf("MsRawPath(%q, %q) = %q, attendu vide (aucun fichier)", bad[0], bad[1], p)
		}
	}
}

// ── §2 / §7 : lecture — fichier ordinaire seulement ─────────────────────────────────────────────────────────────────────────────────────────────────────

func TestReadMsRaw446LienEtTropGrosIgnores(t *testing.T) {
	setup446(t)
	if err := os.MkdirAll(MsRawDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(t.TempDir(), "autre.json")
	_ = os.WriteFile(real, mustJSON446(t, raw446("o", "r", time.Now())), 0o644)
	if err := os.Symlink(real, MsRawPath("o", "r")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if _, _, ok := ReadMsRaw("o", "r"); ok {
		t.Error("lien symbolique lu : seul un fichier ordinaire est lu")
	}
	_ = os.Remove(MsRawPath("o", "r"))
	big := append(mustJSON446(t, raw446("o", "r", time.Now())), []byte(strings.Repeat(" ", 1<<20))...)
	_ = os.WriteFile(MsRawPath("o", "r"), big, 0o644)
	if _, _, ok := ReadMsRaw("o", "r"); ok {
		t.Error("fichier > 1 Mio lu")
	}
}

// ── §4 : écriture atomique, le plus récent gagne ────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestWriteMsRaw446AllerRetourEtDroits(t *testing.T) {
	setup446(t)
	now := time.Now().Truncate(time.Millisecond)
	d := raw446("o", "r", now)
	if ok, err := WriteMsRaw(d); !ok || err != nil {
		t.Fatalf("WriteMsRaw = %v, %v", ok, err)
	}
	got, mt, ok := ReadMsRaw("o", "r")
	if !ok || got.FetchedAt != d.FetchedAt || len(got.IssuesOpen) != 3 || got.Schema != MsRawSchema {
		t.Fatalf("relu : ok=%v %+v", ok, got)
	}
	if time.Since(mt) > time.Minute {
		t.Errorf("mtime = %v", mt)
	}
	if fi, _ := os.Stat(MsRawPath("o", "r")); fi.Mode().Perm() != 0o644 {
		t.Errorf("droits %v, attendu 0644", fi.Mode().Perm())
	}
	ents, _ := os.ReadDir(MsRawDir())
	for _, e := range ents {
		if strings.Contains(e.Name(), "tmp") || strings.HasSuffix(e.Name(), "~") {
			t.Errorf("fichier temporaire laissé : %s", e.Name())
		}
	}
}

func TestWriteMsRaw446LePlusRecentGagne(t *testing.T) {
	setup446(t)
	now := time.Now().Truncate(time.Millisecond)
	recent := raw446("o", "r", now)
	recent.By = "panel"
	old := raw446("o", "r", now.Add(-time.Minute))
	if ok, _ := WriteMsRaw(recent); !ok {
		t.Fatal("écriture récente refusée")
	}
	if ok, err := WriteMsRaw(old); ok || err != nil {
		t.Errorf("un écrivain lent a remplacé un fichier plus récent (ok=%v err=%v)", ok, err)
	}
	if got, _, _ := ReadMsRaw("o", "r"); got.By != "panel" || got.FetchedAt != recent.FetchedAt {
		t.Errorf("fichier = %s / %s, attendu celui du panneau (plus récent)", got.By, got.FetchedAt)
	}
	newer := raw446("o", "r", now.Add(time.Minute))
	if ok, _ := WriteMsRaw(newer); !ok {
		t.Error("écriture plus récente refusée")
	}
}

// Écrivain concurrent `by:panel` + launcher : le fichier reste TOUJOURS lisible (atomique) et finit sur le fetched_at le plus récent. -race.
func TestWriteMsRaw446EcrivainsConcurrents(t *testing.T) {
	setup446(t)
	base := time.Now().Truncate(time.Millisecond)
	stop := make(chan struct{})
	var rd sync.WaitGroup
	rd.Add(1)
	go func() { // lecteur : jamais de fichier partiel
		defer rd.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := os.Stat(MsRawPath("o", "r")); err == nil {
				b, rerr := os.ReadFile(MsRawPath("o", "r"))
				if rerr == nil {
					if _, perr := ParseMsRaw(b, "o", "r"); perr != nil {
						t.Errorf("fichier illisible en cours d'écriture : %v", perr)
						return
					}
				}
			}
		}
	}()
	var wg sync.WaitGroup
	const n = 24
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			d := raw446("o", "r", base.Add(time.Duration(i)*time.Second))
			if i%2 == 0 {
				d.By = "panel"
			}
			_, _ = WriteMsRaw(d)
		}(i)
	}
	wg.Wait()
	close(stop)
	rd.Wait()
	got, _, ok := ReadMsRaw("o", "r")
	if !ok {
		t.Fatal("fichier absent ou illisible à la fin")
	}
	if want := NowMs(base.Add((n - 1) * time.Second)); got.FetchedAt != want {
		t.Errorf("fetched_at final = %s, attendu le plus récent %s", got.FetchedAt, want)
	}
}

// ── §3 / §5 : fraîcheur, `.err`, délai GitHub ───────────────────────────────────────────────────────────────────────────────────────────────────────────

func setMtime446(t *testing.T, p string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestMsRawNeedsFetch446Fraicheur(t *testing.T) {
	setup446(t)
	now := time.Now()
	if !MsRawNeedsFetch("o", "r", now) {
		t.Error("fichier absent : un relevé est dû")
	}
	_, _ = WriteMsRaw(raw446("o", "r", now))
	p := MsRawPath("o", "r")
	setMtime446(t, p, now.Add(-(MsRawFresh - 10*time.Second)))
	if MsRawNeedsFetch("o", "r", now) {
		t.Error("fichier de moins de 1,5 × 5 min : aucun relevé périodique")
	}
	setMtime446(t, p, now.Add(-(MsRawFresh + 10*time.Second)))
	if !MsRawNeedsFetch("o", "r", now) {
		t.Error("fichier de plus de 1,5 × 5 min : relevé dû")
	}
	if MsRawFresh != 450*time.Second {
		t.Errorf("MsRawFresh = %v, attendu 450 s (1,5 × 5 min)", MsRawFresh)
	}
}

func TestMsRawNeedsFetch446ErrRecentEtDelaiGithub(t *testing.T) {
	setup446(t)
	now := time.Now()
	_, _ = WriteMsRaw(raw446("o", "r", now))
	setMtime446(t, MsRawPath("o", "r"), now.Add(-time.Hour)) // périmé : un relevé serait dû
	WriteMsRawErr("o", "r", "réseau coupé", time.Time{})
	setMtime446(t, MsRawPath("o", "r")+".err", now.Add(-2*time.Minute))
	if MsRawNeedsFetch("o", "r", now) {
		t.Error(".err de 2 min : recul commun de 5 min, aucun relevé")
	}
	setMtime446(t, MsRawPath("o", "r")+".err", now.Add(-6*time.Minute))
	if !MsRawNeedsFetch("o", "r", now) {
		t.Error(".err de 6 min : le recul est écoulé, relevé dû")
	}
	WriteMsRawErr("o", "r", "quota", now.Add(40*time.Minute)) // délai imposé par GitHub : date dans le futur
	if MsRawNeedsFetch("o", "r", now) {
		t.Error("délai GitHub en cours : personne ne relève avant")
	}
	if msg, at := MsRawErr("o", "r"); msg != "quota" || !at.After(now) {
		t.Errorf("MsRawErr = (%q, %v), attendu la cause et l'heure de nouvel essai", msg, at)
	}
	if MsRawNeedsFetch("o", "inconnu", now) != true {
		t.Error("autre dépôt sans fichier ni .err : relevé dû")
	}
}

func TestWriteMsRaw446RetireErr(t *testing.T) {
	setup446(t)
	WriteMsRawErr("o", "r", "échec", time.Time{})
	if msg, _ := MsRawErr("o", "r"); msg == "" {
		t.Fatal(".err non écrit")
	}
	if ok, _ := WriteMsRaw(raw446("o", "r", time.Now())); !ok {
		t.Fatal("écriture refusée")
	}
	if msg, at := MsRawErr("o", "r"); msg != "" || !at.IsZero() {
		t.Errorf("un relevé réussi doit supprimer .err : (%q, %v)", msg, at)
	}
}

func TestWriteMsRawErr446SansSecret(t *testing.T) {
	setup446(t)
	WriteMsRawErr("o", "r", "401 avec ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789ab", time.Time{})
	b, _ := os.ReadFile(MsRawPath("o", "r") + ".err")
	if strings.Contains(string(b), "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") {
		t.Errorf(".err contient un jeton : %q", b)
	}
}

// ── §6 : relecture forcée (⟳) — ignore fraîcheur et recul, respecte le seul délai GitHub ──────────────────────────────────────────────────────────────────

func repoDir446(t *testing.T, owner, repo string) string {
	t.Helper()
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("[remote \"origin\"]\n\turl = https://github.com/%s/%s.git\n", owner, repo)
	if err := os.WriteFile(filepath.Join(d, ".git", "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRefreshMsDir446DelaiGithubJamaisContourneParLeForce(t *testing.T) {
	setup446(t)
	dir := repoDir446(t, "o", "r")
	now := time.Now()
	_, _ = WriteMsRaw(raw446("o", "r", now))
	until := now.Add(30 * time.Minute)
	WriteMsRawErr("o", "r", "quota", until)
	st, have, err := RefreshMsDir(dir, "tok", true, now)
	if err == nil || !strings.HasPrefix(err.Error(), "quota GitHub : nouvel essai possible vers ") {
		t.Fatalf("⟳ pendant le délai GitHub : err = %v, attendu « quota GitHub : nouvel essai possible vers HH:MM »", err)
	}
	if !have || st.Title != "v8.3.0" {
		t.Errorf("l'état connu doit rester rendu : have=%v %+v", have, st.MsRow)
	}
}

func TestRefreshMsDir446PeriodiqueFraisAucunRelevé(t *testing.T) {
	setup446(t)
	dir := repoDir446(t, "o", "r")
	now := time.Now()
	_, _ = WriteMsRaw(raw446("o", "r", now))
	st, have, err := RefreshMsDir(dir, "tok", false, now) // frais : ni gh ni erreur (un gh absent ou en échec ferait err)
	if err != nil || !have || st.Title != "v8.3.0" {
		t.Errorf("relevé périodique d'un fichier frais : have=%v err=%v %+v", have, err, st.MsRow)
	}
}

// ── §7 : lecteurs ───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestMsForDir446LitLeFichierPartage(t *testing.T) {
	setup446(t)
	dir := repoDir446(t, "o", "r")
	if _, ok := MsForDir(dir); ok {
		t.Fatal("rien de connu attendu")
	}
	_, _ = WriteMsRaw(raw446("o", "r", time.Now()))
	st, ok := MsForDir(dir)
	if !ok || st.Title != "v8.3.0" || st.Kind != MsWorking {
		t.Fatalf("MsForDir = %v %+v", ok, st)
	}
	if mt := MsMtimeForDir(dir); mt.IsZero() {
		t.Error("MsMtimeForDir vide alors que le fichier existe")
	}
	if mt := MsMtimeForDir(t.TempDir()); !mt.IsZero() {
		t.Errorf("MsMtimeForDir d'un dossier hors GitHub = %v", mt)
	}
}

func TestRetireMsCacheV2446EffaceQuandCouvert(t *testing.T) {
	setup446(t)
	dir := repoDir446(t, "o", "r")
	if err := os.MkdirAll(filepath.Dir(MsCachePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(MsCachePath(), []byte("{}"), 0o644)
	RetireMsCacheV2([]string{dir})
	if _, err := os.Stat(MsCachePath()); err != nil {
		t.Fatal("milestones-v2.json effacé alors qu'aucun fichier partagé ne couvre le projet (repli encore utile)")
	}
	_, _ = WriteMsRaw(raw446("o", "r", time.Now()))
	RetireMsCacheV2([]string{dir, t.TempDir()}) // le second projet n'est pas sur GitHub : sans objet
	if _, err := os.Stat(MsCachePath()); err == nil {
		t.Error("milestones-v2.json non effacé alors que chaque projet est couvert")
	}
}

// ── Parité avec le panneau : état et liste (règles du panneau) d'après le fichier brut ──────────────────────────────────────────────────────────────────

func TestMsStateFromRaw446ParitePanneau(t *testing.T) {
	d := raw446("o", "r", time.Now())
	st := MsStateFromRaw(d)
	if st.Kind != MsWorking || st.Title != "v8.3.0" {
		t.Fatalf("état = %v %q, attendu en cours « v8.3.0 » (ouvert, avec due date, le plus ancien)", st.Kind, st.Title)
	}
	if st.PRs != 1 || st.Drafts != 1 {
		t.Errorf("PR = %d dont %d brouillon(s), attendu 1 dont 1", st.PRs, st.Drafts)
	}
	if st.Release != "v8.2.5" || st.By != "launcher" || !st.At.Equal(d.FetchedTime()) {
		t.Errorf("release %q by %q at %v", st.Release, st.By, st.At)
	}
	if len(st.List) < 2 {
		t.Fatalf("liste = %d milestones, attendu au moins le courant et v8.4.0", len(st.List))
	}
	if first := st.List[0]; !first.Current || first.Title != "v8.3.0" {
		t.Errorf("1er de la liste = %+v : le milestone en cours d'abord", first)
	}
	for _, r := range st.List[1:] {
		if r.Current {
			t.Errorf("%q marqué en cours alors que seul v8.3.0 l'est", r.Title)
		}
	}
	if MsStateFromRawNoList(d).List != nil {
		t.Error("MsStateFromRawNoList ne doit pas construire la liste")
	}
}

// « En cours = ouvert avec due date » (règle inchangée) : sans due date, rien n'est en cours.
func TestMsStateFromRaw446SansDueDatePasEnCours(t *testing.T) {
	d := raw446("o", "r", time.Now())
	for i := range d.Milestones {
		d.Milestones[i].DueOn = nil
	}
	d.Current = nil
	if st := MsStateFromRaw(d); st.Kind == MsWorking {
		t.Errorf("milestone sans due date en cours (%q) : règle du panneau « ouvert avec due date »", st.Title)
	}
}

// ── ajouts LOT-4 : couleurs des labels, liste des milestones ouverts ────────────────────────────────────────────────────────────────────────────────────

// label_colors : seules des couleurs rrggbb valides (ramenées en minuscules) atteignent l'interface — jamais une chaîne libre ; l'état les porte (carte `colors`).
func TestParseMsRaw446CouleursDeLabels(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.LabelColors = map[string]string{
		"LOT-4": "A1B2C3", "EN COURS": "00ff00", "LOT-1": "#fff", "LOT-2": "red", "LOT-3": "12345", "X": "url(javascript:1)", "Y": "12345g", "Z": "",
	}
	got, err := ParseMsRaw(mustJSON446(t, d), "o", "r")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"LOT-4": "a1b2c3", "EN COURS": "00ff00"}
	if len(got.LabelColors) != len(want) {
		t.Errorf("couleurs = %v, attendu seulement %v", got.LabelColors, want)
	}
	for k, v := range want {
		if got.LabelColors[k] != v {
			t.Errorf("couleur de %q = %q, attendu %q", k, got.LabelColors[k], v)
		}
	}
	if st := MsStateFromRaw(got); st.Colors["LOT-4"] != "a1b2c3" {
		t.Errorf("l'état ne porte pas les couleurs : %v", st.Colors)
	}
}

func TestParseMsRaw446TropDeCouleursIgnore(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.LabelColors = map[string]string{}
	for i := 0; i < 201; i++ {
		d.LabelColors[fmt.Sprintf("L%d", i)] = "aabbcc"
	}
	if _, err := ParseMsRaw(mustJSON446(t, d), "o", "r"); err == nil {
		t.Error("201 couleurs acceptées, borne 200")
	}
}

// La liste de la carte ne garde que les milestones OUVERTS (le milestone livré, state=closed, n'y figure pas) ; le milestone en cours d'abord.
func TestBuildMsList446OuvertsSeulement(t *testing.T) {
	d := raw446("o", "r", time.Now())
	for _, r := range MsStateFromRaw(d).List {
		if r.Title == "v8.2.5" {
			t.Errorf("milestone fermé %q dans la liste", r.Title)
		}
	}
	if l := MsStateFromRaw(d).List; len(l) != 2 || l[0].Title != "v8.3.0" || l[1].Title != "v8.4.0" {
		var ts []string
		for _, r := range l {
			ts = append(ts, r.Title)
		}
		t.Errorf("liste = %v, attendu [v8.3.0 v8.4.0]", ts)
	}
}

// Borne de 100 milestones à la lecture : au-delà, fichier ignoré (le launcher relève lui-même).
func TestParseMsRaw446PlusDeCentMilestonesIgnore(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.Milestones = nil
	for i := 0; i < 101; i++ {
		d.Milestones = append(d.Milestones, RawMsMilestone{Title: fmt.Sprintf("m%d", i), State: "open"})
	}
	if _, err := ParseMsRaw(mustJSON446(t, d), "o", "r"); err == nil {
		t.Error("101 milestones acceptés, borne 100")
	}
}

// ── E4 : `current:true` — la SEULE unité en cours (sous-lot, sinon lot ; hors « SANS LOT ») du SEUL milestone en cours (currentUnit du panneau) ───────────────────────────────

func issue446(n int, labels ...string) RawMsIssue {
	return RawMsIssue{Number: n, Title: fmt.Sprintf("i%d", n), Labels: labels, Milestone: strp("v8.3.0")}
}

func currents446(row MsListRow) (ids []string) {
	for _, l := range row.Lots {
		if l.Current {
			ids = append(ids, l.ID)
		}
		for _, s := range l.Subs {
			if s.Current {
				ids = append(ids, s.ID)
			}
		}
	}
	return
}

func TestBuildMsList446UniteEnCoursUniqueSousLotPrioritaire(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.IssuesOpen = []RawMsIssue{
		issue446(1), // SANS LOT : jamais l'unité en cours, même ouverte et première
		issue446(22, "LOT-2.2", "EN COURS"),
		issue446(3, "LOT-3", "EN COURS"),
		{Number: 500, Title: "autre", Labels: []string{"LOT-1"}, Milestone: strp("v8.4.0")},
	}
	d.IssuesClosedCurrent = []RawMsIssue{issue446(10, "LOT-1"), issue446(21, "LOT-2.1")}
	list := MsStateFromRaw(d).List
	if len(list) != 2 || list[0].Title != "v8.3.0" {
		t.Fatalf("liste = %+v", list)
	}
	if got := currents446(list[0]); len(got) != 1 || got[0] != "LOT-2.2" {
		t.Errorf("unités en cours = %v, attendu seulement le sous-lot LOT-2.2 (LOT-1 et LOT-2.1 livrés, le parent LOT-2 non marqué, LOT-3 après)", got)
	}
	if got := currents446(list[1]); len(got) != 0 {
		t.Errorf("milestone v8.4.0 (pas en cours) : unités marquées %v, attendu aucune", got)
	}
}

func TestBuildMsList446UniteEnCoursLotSansSousLot(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.IssuesOpen = []RawMsIssue{issue446(2, "LOT-2", "EN COURS"), issue446(3, "LOT-3")}
	d.IssuesClosedCurrent = []RawMsIssue{issue446(10, "LOT-1")}
	if got := currents446(MsStateFromRaw(d).List[0]); len(got) != 1 || got[0] != "LOT-2" {
		t.Errorf("unités en cours = %v, attendu LOT-2 (premier lot non livré)", got)
	}
}

func TestBuildMsList446AucuneUniteEnCoursQuandToutEstLivre(t *testing.T) {
	d := raw446("o", "r", time.Now())
	d.IssuesOpen = nil
	d.IssuesClosedCurrent = []RawMsIssue{issue446(10, "LOT-1"), issue446(20, "LOT-2")}
	if got := currents446(MsStateFromRaw(d).List[0]); len(got) != 0 {
		t.Errorf("unités en cours = %v, attendu aucune (tout est livré)", got)
	}
}

// Le marqueur n'est pas un champ à tout faire : il part en JSON sous `current`, omis quand faux (le front déplie d'office l'unité marquée seulement).
func TestMsLot446CurrentOmisQuandFaux(t *testing.T) {
	b, _ := json.Marshal(MsLot{ID: "LOT-1", Bar: []MsBarSeg{}})
	if strings.Contains(string(b), `"current"`) {
		t.Errorf("current présent pour une unité non en cours : %s", b)
	}
	b, _ = json.Marshal(MsLot{ID: "LOT-1", Current: true, Bar: []MsBarSeg{}})
	if !strings.Contains(string(b), `"current":true`) {
		t.Errorf("current absent pour l'unité en cours : %s", b)
	}
}
