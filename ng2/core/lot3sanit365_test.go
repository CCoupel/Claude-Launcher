package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// LOT-3 (#365) — assainissements et état : points 31 (caractères invisibles), masquage des options courtes -u/-p, F1 (noms secrets), 32 (réduction à 4 Kio), 33 (nil vs [] du cache).

// 31 : U+2028/2029 (séparateurs), U+200B–U+200D (largeur nulle), U+FEFF (BOM) ne sont jamais affichés ni rangés dans une cause : remplacés par des espaces.
func TestInvisiblesFiltres365(t *testing.T) {
	for _, r := range []rune{0x2028, 0x2029, 0x200B, 0x200C, 0x200D, 0xFEFF} {
		in := "a" + string(r) + "b"
		if got := SanitizeFailText(in); strings.ContainsRune(got, r) || got != "a b" {
			t.Errorf("SanitizeFailText(U+%04X) = %q (« a b » attendu)", r, got)
		}
		if got := SafeJobMessage(in); strings.ContainsRune(got, r) {
			t.Errorf("SafeJobMessage(U+%04X) = %q : caractère invisible conservé", r, got)
		}
		if got := NewProjectFail(in, time.Now()).Msg; strings.ContainsRune(got, r) {
			t.Errorf("NewProjectFail(U+%04X) = %q", r, got)
		}
		if !badTextRune(r) {
			t.Errorf("badTextRune(U+%04X) = faux", r)
		}
	}
	for _, r := range []rune{'a', 'é', ' ', '中', 0x2027, 0x200A, 0x2030, 0xFEFE} { // voisins légitimes : jamais filtrés
		if badTextRune(r) {
			t.Errorf("badTextRune(U+%04X) vrai : caractère légitime filtré", r)
		}
	}
}

// Masquage : une valeur secrète ne figure jamais dans un message d'état (options courtes -u / -p comprises) ni dans le détail d'une phase.
func TestMasqueSecretsOptionsCourtesEtNoms365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for name, in := range map[string]string{
		"-u user:pass":      "curl -u alice:" + s + " https://example.org",
		"-p valeur":         "mysql -u root -p " + s + " db",
		"-p collé":          "mysql -p" + s + " db",
		"pass=":             "pass=" + s,
		"passphrase":        "passphrase: " + s,
		"passphrase=":       "ssh-add passphrase=" + s,
		"pat=":              "pat=" + s,
		"cred=":             "cred=" + s,
		"sshpass -p":        "sshpass -p " + s + " ssh host",
		"sshpass -p collé":  "sshpass -p" + s + " ssh host",
		"echo secret |":     "echo " + s + " | sudo -S apt-get update",
		"echo 'secret' |":   "echo '" + s + "' | docker login --password-stdin",
		"echo \"secret\" |": "echo \"" + s + "\" | gpg --passphrase-fd 0",
		"majuscules":        "PASS=" + s + " PAT=" + s,
	} {
		t.Run(name, func(t *testing.T) {
			if got := SafeJobMessage(in); strings.Contains(got, s) {
				t.Errorf("SafeJobMessage(%q) = %q : secret visible", in, got)
			}
			if got := phaseDetail(in); strings.Contains(got, s) {
				t.Errorf("phaseDetail(%q) = %q : secret visible", in, got)
			}
			if got := maskPhaseSecrets(in); strings.Contains(got, s) {
				t.Errorf("maskPhaseSecrets(%q) = %q : secret visible", in, got)
			}
		})
	}
	// un texte ordinaire reste lisible (le masque ne dévore pas tout)
	if got := SafeJobMessage("installation de git et curl terminée"); got != "installation de git et curl terminée" {
		t.Errorf("texte ordinaire altéré : %q", got)
	}
}

// 32 : au-delà de 4 Kio, la cause est d'abord ramenée à 60 caractères AVANT de vider l'équipe : quand cela suffit, l'équipe est conservée.
func TestReductionMetaCauseA60AvantEquipe365(t *testing.T) {
	long := strings.Repeat("é", 300)
	mk := func(n int) ProjectMeta {
		team := make([]string, n)
		for i := range team {
			team[i] = fmt.Sprintf("membre-%04d", i)
		}
		f := ProjectFail{Kind: FailOther, Msg: long, At: time.Now().UTC()}
		return ProjectMeta{Team: team, Seen: time.Now().UTC(), Fail: &f}
	}
	size := func(m ProjectMeta, msgMax int) int { // taille avec la cause réduite à msgMax caractères
		f := *m.Fail
		if r := []rune(f.Msg); len(r) > msgMax {
			f.Msg = string(r[:msgMax-1]) + "…"
		}
		m.Fail = &f
		b, _ := json.Marshal(m)
		return len(b)
	}
	n := 0
	for ; n < 400; n++ { // plus petite équipe pour laquelle « cause à 120 » ne tient pas mais « cause à 60 » tient
		m := mk(n)
		if size(m, 120) > maxUserMeta && size(m, 60) <= maxUserMeta {
			break
		}
	}
	if n == 400 {
		t.Fatal("fixture : aucune taille d'équipe discriminante trouvée")
	}
	s, err := BuildClMeta(mk(n))
	if err != nil {
		t.Fatalf("BuildClMeta : %v", err)
	}
	var got ProjectMeta
	if err := json.Unmarshal([]byte(s), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Team) != n {
		t.Errorf("équipe vidée (%d → %d) alors que la cause à 60 caractères suffisait", n, len(got.Team))
	}
	if got.Fail == nil || len([]rune(got.Fail.Msg)) > 60 {
		t.Errorf("cause non ramenée à 60 caractères : %v", got.Fail)
	}
	if len(s) > maxUserMeta {
		t.Errorf("état de %d octets > 4 Kio", len(s))
	}
	// beaucoup plus grande équipe : la cause est réduite ET l'équipe vidée en dernier recours
	if s2, err := BuildClMeta(mk(n + 400)); err == nil && len(s2) > maxUserMeta {
		t.Errorf("état de %d octets accepté > 4 Kio", len(s2))
	}
}

// 33 : l'état d'un milestone relu depuis le cache JSON (nil) est égal à l'état en mémoire ([] vide) pour la comparaison de rafraîchissement — jamais de réécriture à chaque évènement.
func TestMsStateNilEtVideEgauxApresJSON365(t *testing.T) {
	mem := MsState{Kind: MsNone + 1, Phases: []MsPhase{}, Pending: []MsRow{}, At: time.Now()}
	b, err := json.Marshal(mem)
	if err != nil {
		t.Fatal(err)
	}
	var disk MsState
	if err := json.Unmarshal(b, &disk); err != nil {
		t.Fatal(err)
	}
	if !equalMsWithoutAt(mem, disk) {
		t.Errorf("états équivalents jugés différents (nil vs [] après JSON) :\nmémoire %#v\ndisque  %#v", mem.WithoutAt(), disk.WithoutAt())
	}
	disk.Blocked = 1
	if equalMsWithoutAt(mem, disk) {
		t.Error("états différents jugés égaux")
	}
}

func equalMsWithoutAt(a, b MsState) bool {
	return reflectDeepEqual(a.WithoutAt(), b.WithoutAt())
}

var reflectDeepEqual = reflect.DeepEqual

// 31 (lecture) : un état rangé contenant un de ces caractères est refusé à la lecture.
func TestParseProjectStateRefuseInvisibles365(t *testing.T) {
	for _, r := range []rune{0x2028, 0x2029, 0x200B, 0x200C, 0x200D, 0xFEFF} {
		raw := fmt.Sprintf(`{"branch":"ma%cin","dirty":false,"ahead":0,"behind":0,"head":"","tpl":"","team":[],"seen":"2026-12-08T10:00:00Z"}`, r)
		if _, err := ParseProjectState([]byte(raw)); err == nil {
			t.Errorf("U+%04X accepté dans un état lu", r)
		}
	}
	ok := `{"branch":"main","dirty":false,"ahead":0,"behind":0,"head":"","tpl":"","team":[],"seen":"2026-12-08T10:00:00Z"}`
	if _, err := ParseProjectState([]byte(ok)); err != nil {
		t.Errorf("état valide refusé : %v", err)
	}
}

// Masquage : formes exactes (la valeur disparaît, le reste de la commande est lisible) et faux positifs de la liste blanche (jamais masqués).
func TestMasqueFormesEtFauxPositifs365(t *testing.T) {
	for in, want := range map[string]string{
		"sshpass -p hunter2 ssh h":   "sshpass -p … ssh h",
		"curl -u bob:pw https://x/y": "curl -u … https://x/y",
		"echo s3cret | sudo tee /x":  "echo … | sudo tee /x",
	} {
		if got := SafeJobMessage(in); got != want {
			t.Errorf("SafeJobMessage(%q) = %q (%q attendu)", in, got, want)
		}
	}
	for _, in := range []string{"mkdir -p /opt/x", "sudo -u alice id", "PATH=/usr/bin ls", "echo hello", "ls -l path=/x", "cp -r a b"} {
		if got := SafeJobMessage(in); got != in {
			t.Errorf("faux positif : SafeJobMessage(%q) = %q (inchangé attendu)", in, got)
		}
	}
	for _, in := range []string{"mysql -u root -pXYZ db", "GH_PAT=ghp_xyz", "db_pass: s3", "passphrase=abc", "cred = zzz"} {
		got := SafeJobMessage(in)
		for _, sec := range []string{"XYZ", "ghp_xyz", "s3", "abc", "zzz"} {
			if strings.Contains(in, sec) && strings.Contains(got, sec) && sec != "s3" {
				t.Errorf("SafeJobMessage(%q) = %q : %q visible", in, got, sec)
			}
		}
		if strings.Contains(in, "s3") && strings.Contains(got, "s3") {
			t.Errorf("SafeJobMessage(%q) = %q : secret visible", in, got)
		}
	}
}

// 32 : cause ramenée à 120 d'abord ; si cela suffit, rien d'autre ne change (équipe conservée) ; si même 60 ne suffit pas, l'équipe est vidée en dernier recours.
func TestReductionMetaEtapes365(t *testing.T) {
	long := strings.Repeat("é", 300)
	build := func(n int) (ProjectMeta, string) {
		team := make([]string, n)
		for i := range team {
			team[i] = fmt.Sprintf("membre-%04d", i)
		}
		m := ProjectMeta{Team: team, Seen: time.Now().UTC(), Fail: &ProjectFail{Kind: FailOther, Msg: long, At: time.Now().UTC()}}
		s, err := BuildClMeta(m)
		if err != nil {
			t.Fatalf("n=%d : %v", n, err)
		}
		return m, s
	}
	n := 0
	for ; n < 400; n++ { // plus petite équipe pour laquelle la cause complète ne tient pas mais « cause à 120 » tient
		m := ProjectMeta{Team: make([]string, n), Seen: time.Now().UTC(), Fail: &ProjectFail{Kind: FailOther, Msg: long}}
		for i := range m.Team {
			m.Team[i] = fmt.Sprintf("membre-%04d", i)
		}
		full, _ := json.Marshal(m)
		m.Fail.Msg = string([]rune(long)[:119]) + "…"
		cut, _ := json.Marshal(m)
		if len(full) > maxUserMeta && len(cut) <= maxUserMeta {
			break
		}
	}
	if n == 400 {
		t.Fatal("fixture : aucune taille d'équipe discriminante")
	}
	_, s := build(n)
	var got ProjectMeta
	_ = json.Unmarshal([]byte(s), &got)
	if len(got.Team) != n || got.Fail == nil || len([]rune(got.Fail.Msg)) < 100 || len([]rune(got.Fail.Msg)) > 120 {
		t.Errorf("réduction à 120 : équipe=%d/%d cause=%d caractères", len(got.Team), n, len([]rune(got.Fail.Msg)))
	}
	// équipe (32 noms max à la lecture) : on force la taille avec des noms longs
	big := make([]string, 32)
	for i := range big {
		big[i] = strings.Repeat("x", 120) + fmt.Sprint(i)
	}
	m := ProjectMeta{Team: big, Seen: time.Now().UTC(), Fail: &ProjectFail{Kind: FailOther, Msg: long, At: time.Now().UTC()}}
	if s2, err := BuildClMeta(m); err != nil {
		t.Fatalf("grande équipe : %v", err)
	} else {
		var g2 ProjectMeta
		_ = json.Unmarshal([]byte(s2), &g2)
		if len(s2) > maxUserMeta || len(g2.Team) != 0 || g2.Fail == nil || len([]rune(g2.Fail.Msg)) > 60 {
			t.Errorf("dernier recours : %d octets, équipe=%d, cause=%v", len(s2), len(g2.Team), g2.Fail)
		}
	}
}

// F2 : la suppression locale revérifie le dossier juste avant — un lien (ou un chemin passant par un lien) est refusé, la cible du lien reste intacte.
func TestLocalRemoveAllRefuseLiens365(t *testing.T) {
	root := canonDir365(t)
	cible := filepath.Join(root, "cible")
	_ = os.MkdirAll(cible, 0o755)
	_ = os.WriteFile(filepath.Join(cible, "precieux"), []byte("x"), 0o644)
	// 1. le dossier à supprimer est devenu un lien
	_ = os.MkdirAll(filepath.Join(root, "projets"), 0o755)
	if err := os.Symlink(cible, filepath.Join(root, "projets", "p")); err != nil {
		t.Skip("liens indisponibles")
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(root, "projets", "p")); err == nil {
		t.Error("dossier devenu lien : refus attendu")
	}
	// 2. un composant du chemin est un lien
	if err := os.Symlink(cible, filepath.Join(root, "lien")); err != nil {
		t.Fatal(err)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(root, "lien", "precieux")); err == nil {
		t.Error("chemin passant par un lien : refus attendu")
	}
	if _, err := os.Stat(cible + "/precieux"); err != nil {
		t.Errorf("la cible du lien a été supprimée : %v", err)
	}
	// témoin : un vrai dossier est supprimé, un dossier absent = succès
	_ = os.MkdirAll(filepath.Join(root, "vrai", "sous"), 0o755)
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(root, "vrai")); err != nil {
		t.Errorf("dossier ordinaire : %v", err)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(root, "absent")); err != nil {
		t.Errorf("dossier absent : succès attendu, vu %v", err)
	}
}

// I3 : la garde de suppression avec Depth refuse une catégorie entière (et tout chemin à une autre profondeur) ; le projet exact est accepté.
func TestGardeSuppressionDepthRefuseCategorie365(t *testing.T) {
	root := canonDir365(t)
	proj := filepath.Join(root, "A", "B", "proj")
	_ = os.MkdirAll(filepath.Join(proj, "sub"), 0o755)
	ctx := context.Background()
	if err := GuardDeleteDirDepth(ctx, LocalDeleteFS{}, proj, []string{root}, nil, 3); err != nil {
		t.Errorf("projet exact refusé : %v", err)
	}
	for _, d := range []string{filepath.Join(root, "A"), filepath.Join(root, "A", "B"), proj + "/sub"} {
		if err := GuardDeleteDirDepth(ctx, LocalDeleteFS{}, d, []string{root}, nil, 3); err == nil {
			t.Errorf("%s accepté avec Depth=3 (catégorie ou sous-dossier)", d)
		}
	}
}

// I1 : quelle que soit la sortie de l'attente (annulation, délai), l'entrée userEnvDelivered de l'objet est retirée.
func TestEnvLivreRetireeSurToutesLesSorties365(t *testing.T) {
	for name, run := range map[string]func(e Engine) error{
		"annulation": func(e Engine) error {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return e.waitUserReady(ctx, "cl-i1-annule", io.Discard, time.Minute)
		},
		"délai": func(e Engine) error {
			return e.waitUserReady(context.Background(), "cl-i1-delai", io.Discard, 300*time.Millisecond)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, _ := bootNeverReadyDocker(t, false)
			obj := "cl-i1-" + map[string]string{"annulation": "annule", "délai": "delai"}[name]
			userEnvDelivered.Store(obj, envGroups{})
			t.Cleanup(func() { userEnvDelivered.Delete(obj) })
			if err := run(e); err == nil {
				t.Fatal("erreur attendue (jamais prêt)")
			}
			if _, still := userEnvDelivered.Load(obj); still {
				t.Error("userEnvDelivered garde l'entrée après la sortie (fuite)")
			}
		})
	}
}

// canonDir365 : dossier temporaire sous sa forme canonique (EvalSymlinks) ; une erreur de résolution fait échouer le test (jamais de racine vide ni de saut silencieux).
func canonDir365(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil || d == "" {
		t.Fatalf("dossier temporaire non résolu par EvalSymlinks (%q) : %v", d, err)
	}
	return d
}

// Revue LOT-3 (masquage, fuites) : le secret ne doit apparaître nulle part — commandes enveloppées (sudo, su -c, env, nohup, bash -c), useradd/usermod -p, mot de passe par stdin, JSON/YAML.
func TestMasqueFuitesCommandesEnveloppees365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for name, in := range map[string]string{
		"sudo mysql":     "sudo mysql -u root -p" + s,
		"sudo sshpass":   "sudo sshpass -p " + s + " ssh h",
		"su -c":          "su -c 'mysql -p" + s + "' x",
		"useradd -p":     "useradd -p " + s + " bob",
		"usermod -p":     "usermod -p " + s + " bob",
		"printf | login": "printf " + s + " | docker login --password-stdin",
		"json pass":      `{"pass":"` + s + `"}`,
		"yaml pass":      `'pass': '` + s + `'`,
		"env FOO":        "env FOO=1 mysql -p" + s,
		"nohup mysql":    "nohup mysql -u r -p" + s,
		"bash -c":        "bash -c 'mysql -p" + s + "'",
	} {
		t.Run(name, func(t *testing.T) {
			if got := SafeJobMessage(in); strings.Contains(got, s) {
				t.Errorf("SafeJobMessage(%q) = %q : secret visible", in, got)
			}
			if got := phaseDetail(in); strings.Contains(got, s) {
				t.Errorf("phaseDetail(%q) = %q : secret visible", in, got)
			}
		})
	}
	// contre-cas : jamais masqués (option d'une commande connue pour NE PAS porter de secret)
	for _, in := range []string{"mkdir -p /x", "sudo -u bob ls", "useradd -u 1000 x", "/bin/mkdir -p /x", "sudo mkdir -p /opt/x", "cp -p a b", "/bin/mkdir -pv /x", "pip install -U pip", "cd -P /x", "ls -p", "ps -p 12"} {
		if got := SafeJobMessage(in); got != in {
			t.Errorf("faux positif : SafeJobMessage(%q) = %q (inchangé attendu)", in, got)
		}
	}
	// option inconnue : masquée par défaut (échec fermé)
	if got := SafeJobMessage("outil-inconnu -p " + s); strings.Contains(got, s) {
		t.Errorf("option -p d'une commande inconnue : secret visible : %q", got)
	}
}

// m-2 : autres caractères invisibles ou de formatage remplacés par des espaces.
func TestInvisiblesSupplementaires365(t *testing.T) {
	rs := []rune{0x2060, 0x2061, 0x2062, 0x2063, 0x2064, 0x00AD, 0x034F, 0x180E, 0xE0001, 0xE0020, 0xE007F}
	for _, r := range rs {
		in := "a" + string(r) + "b"
		if got := SanitizeFailText(in); strings.ContainsRune(got, r) || got != "a b" {
			t.Errorf("SanitizeFailText(U+%04X) = %q (« a b » attendu)", r, got)
		}
		if !badTextRune(r) {
			t.Errorf("badTextRune(U+%04X) = faux", r)
		}
		raw := fmt.Sprintf(`{"branch":"ma%cin","dirty":false,"ahead":0,"behind":0,"head":"","tpl":"","team":[],"seen":"2026-12-08T10:00:00Z"}`, r)
		if _, err := ParseProjectState([]byte(raw)); err == nil {
			t.Errorf("U+%04X accepté dans un état lu", r)
		}
	}
}

// Re-revue LOT-3 : options longues secrètes (avec = et séparées), contre-cas visibles, annotations interlinéaires.
func TestMasqueOptionsLonguesEtContreCas365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for _, in := range []string{
		"curl --user user:" + s + " x", "curl --proxy-user=u:" + s + " x", "curl --password=" + s + " x", "sudo curl --user a:" + s + " x",
		"tool --passwd " + s, "tool --passwd=" + s, "tool --pass " + s, "tool --pass=" + s, "tool --token " + s, "tool --token=" + s,
		"tool --secret " + s, "tool --secret=" + s, "tool --api-key " + s, "tool --api-key=" + s, "tool --apikey " + s, "tool --apikey=" + s,
		"tool --auth " + s, "tool --auth=" + s,
	} {
		if got := SafeJobMessage(in); strings.Contains(got, s) {
			t.Errorf("SafeJobMessage(%q) = %q : secret visible", in, got)
		}
		if got := phaseDetail(in); strings.Contains(got, s) {
			t.Errorf("phaseDetail(%q) = %q : secret visible", in, got)
		}
	}
	for _, in := range []string{"docker login --password-stdin", "git push -u origin main", "sort -u f", "python -u x.py", "find . -perm 600 -print"} {
		if got := SafeJobMessage(in); got != in {
			t.Errorf("faux positif : SafeJobMessage(%q) = %q (inchangé attendu)", in, got)
		}
	}
	for _, r := range []rune{0xFFF9, 0xFFFA, 0xFFFB} {
		if got := SanitizeFailText("a" + string(r) + "b"); strings.ContainsRune(got, r) || got != "a b" {
			t.Errorf("SanitizeFailText(U+%04X) = %q (« a b » attendu)", r, got)
		}
	}
}

// Audit court LOT-3 (M1, m1, m2) : le masque n'est pas contourné par des invisibles, espaces exotiques ou pleine chasse avant « = » ; NewProjectFail masque aussi ; valeurs à échappements.
func TestMasqueContournementsUnicodeEtFail365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for name, in := range map[string]string{
		"TOKEN+U+200B=":       "TOKEN​=" + s,
		"password+NBSP=":      "password =" + s,
		"pleine chasse":       "ＰＡＳＳＷＯＲＤ=" + s,
		"pass+U+3000=":        "pass　=" + s,
		"valeur échappée":     `PASS=a\ ` + s,
		"valeur 2 guillemets": `PASS="a"'` + s + ` b'`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := SafeJobMessage(in); strings.Contains(got, s) {
				t.Errorf("message d'état %q : secret visible", got)
			}
			if got := phaseDetail(in); strings.Contains(got, s) {
				t.Errorf("détail de phase %q : secret visible", got)
			}
			f := NewProjectFail(in, time.Now())
			if strings.Contains(f.Msg, s) {
				t.Errorf("NewProjectFail %q : secret visible", f.Msg)
			}
			m := ProjectMeta{Team: []string{}, Seen: time.Now().UTC(), Fail: &f}
			if js, err := BuildClMeta(m); err != nil || strings.Contains(js, s) {
				t.Errorf("cl.meta : secret visible ou erreur (%v) : %s", err, js)
			}
		})
	}
	// NewProjectFail masque un secret simple (F1) comme les messages d'état
	if f := NewProjectFail("démarrage refusé : PASS="+s+" sshpass -p "+s+" x", time.Now()); strings.Contains(f.Msg, s) {
		t.Errorf("NewProjectFail sans masque : %q", f.Msg)
	}
}

// m4 : la suppression locale exige un chemin absolu et nettoyé ; relatif, « . », « .. », vide, non nettoyé sont refusés sans rien supprimer.
func TestLocalRemoveAllCheminAbsoluEtNettoye365(t *testing.T) {
	base := canonDir365(t)
	_ = os.MkdirAll(filepath.Join(base, "proj", "sous"), 0o755)
	_ = os.WriteFile(filepath.Join(base, "proj", "sous", "f"), []byte("x"), 0o644)
	_ = os.MkdirAll(filepath.Join(base, "autre"), 0o755)
	t.Chdir(base)
	for name, p := range map[string]string{
		"relatif": "proj", ".": ".", "..": "..", "vide": "", "non nettoyé": base + string(filepath.Separator) + "autre" + string(filepath.Separator) + ".." + string(filepath.Separator) + "proj", "double séparateur": base + string(filepath.Separator) + string(filepath.Separator) + "proj", "séparateur final": filepath.Join(base, "proj") + string(filepath.Separator),
	} {
		if err := (LocalDeleteFS{}).RemoveAll(context.Background(), p); err == nil {
			t.Errorf("%s (%q) : refus attendu", name, p)
		}
	}
	if _, err := os.Stat(base + "/proj/sous/f"); err != nil {
		t.Errorf("un chemin refusé a supprimé quelque chose : %v", err)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(base, "proj")); err != nil {
		t.Errorf("chemin absolu et nettoyé : %v", err)
	}
}

// Audit court (cas de dev-backend) : texte ordinaire accentué/CJK inchangé ; cause d'arrêt masquée de bout en bout (NewProjectFail → cl.meta → relue).
func TestMasqueOrdinaireInchangeEtCauseDArret365(t *testing.T) {
	for _, in := range []string{"échec de l'installation : fichier introuvable", "项目 构建 失败 日本語のテキスト", "démarrage trop long (120 s)"} {
		if got := SafeJobMessage(in); got != in {
			t.Errorf("texte ordinaire altéré : %q → %q", in, got)
		}
	}
	f := NewProjectFail("mysql -u root -pSECRET9 failed", time.Now())
	if strings.Contains(f.Msg, "SECRET9") {
		t.Fatalf("cause d'arrêt non masquée : %q", f.Msg)
	}
	js, err := BuildClMeta(ProjectMeta{Team: []string{}, Seen: time.Now().UTC(), Fail: &f})
	if err != nil || strings.Contains(js, "SECRET9") {
		t.Errorf("cl.meta : %v %s", err, js)
	}
	back, perr := ParseProjectState([]byte(js))
	if perr != nil || back.Fail == nil || strings.Contains(back.Fail.Msg, "SECRET9") {
		t.Errorf("état relu : %v %+v", perr, back.Fail)
	}
}

// Vérification security LOT-3 : guillemet non fermé (masqué jusqu'à la fin de la ligne, jamais au-delà ni en deçà) et marques combinantes dans le nom ; phrases ordinaires à guillemets fermés intactes.
func TestMasqueGuillemetNonFermeEtMarquesCombinantes365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for name, in := range map[string]string{
		"guillemet non fermé":        `PASS="unterminated ` + s,
		"guillemet simple non fermé": `PASS='unterminated ` + s,
		"marque combinante":          "PASS̀WORD=" + s,
		"marque combinante TOKEN":    "TOḰEN=" + s,
		"milieu de ligne":            `x PASS="a b ` + s + ` autres mots`,
		"--password":                 `--password "unterm ` + s,
		"marque + deux-points":       "TOK\u0301EN: \"x " + s,
	} {
		t.Run(name, func(t *testing.T) {
			if got := SafeJobMessage(in); strings.Contains(got, s) {
				t.Errorf("message d'état %q : secret visible", got)
			}
			if got := phaseDetail(in); strings.Contains(got, s) {
				t.Errorf("détail de phase %q : secret visible", got)
			}
			f := NewProjectFail(in, time.Now())
			if strings.Contains(f.Msg, s) {
				t.Errorf("NewProjectFail %q : secret visible", f.Msg)
			}
			if js, err := BuildClMeta(ProjectMeta{Team: []string{}, Seen: time.Now().UTC(), Fail: &f}); err != nil || strings.Contains(js, s) {
				t.Errorf("cl.meta : %v %s", err, js)
			}
		})
	}
	// guillemet non fermé : la partie AVANT la clé reste lisible
	if got := SafeJobMessage(`échec de la tâche PASS="unterminated ` + s); !strings.HasPrefix(got, "échec de la tâche PASS=") {
		t.Errorf("le début de la phrase est perdu : %q", got)
	}
	// guillemet non fermé : la suite de la ligne est avalée (fail-closed, comportement verrouillé)
	if got := SafeJobMessage(`x PASS="unterminated ` + s + ` suite du message`); strings.Contains(got, "suite du message") || strings.Contains(got, s) {
		t.Errorf("guillemet non fermé : la suite de la ligne doit être masquée avec le secret : %q", got)
	}
	// phrases ordinaires avec guillemets FERMÉS : jamais défigurées
	for _, in := range []string{`le fichier "config.yaml" est introuvable`, `impossible de lire 'notes.txt' puis "a.log"`, `message : "bonjour" et 'au revoir'`} {
		if got := SafeJobMessage(in); got != in {
			t.Errorf("phrase ordinaire défigurée : %q → %q", in, got)
		}
	}
}

// Résidus du guillemet non fermé SANS « = » collé : option courte collée (-p"…), clé suivie d'un espace ou de « : » puis d'un guillemet non fermé.
// Rouge sur c88f0f83 tant que ces formes ne sont pas masquées (signalé à dev-backend).
func TestMasqueGuillemetNonFermeSansEgal365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for name, in := range map[string]string{
		"token deux-points": `token: "unterm ` + s,
		"-p collé":          `-p"unterm ` + s,
		"sans égal":         `PASS "unterm ` + s,
	} {
		t.Run(name, func(t *testing.T) {
			if got := SafeJobMessage(in); strings.Contains(got, s) {
				t.Errorf("message d'état %q : secret visible", got)
			}
			if got := phaseDetail(in); strings.Contains(got, s) {
				t.Errorf("détail de phase %q : secret visible", got)
			}
			f := NewProjectFail(in, time.Now())
			if strings.Contains(f.Msg, s) {
				t.Errorf("NewProjectFail %q : secret visible", f.Msg)
			}
		})
	}
}

// Texte à combinants légitimes (NFD, devanagari) : rendu octet pour octet sans secret ; avec un secret : masqué, secret absent.
func TestCombinantsLegitimesInchanges365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for _, in := range []string{"échec de l'installation", "हिन्दी में संदेश : विफल", "échec précomposé et 日本語"} {
		if got := SafeJobMessage(in); got != in {
			t.Errorf("texte à combinants altéré : %q → %q", in, got)
		}
		if got := phaseDetail(in); got != in {
			t.Errorf("phaseDetail altère %q → %q", in, got)
		}
	}
	in := "échec PASS=" + s
	for name, got := range map[string]string{"SafeJobMessage": SafeJobMessage(in), "phaseDetail": phaseDetail(in), "NewProjectFail": NewProjectFail(in, time.Now()).Msg} {
		if strings.Contains(got, s) {
			t.Errorf("%s : secret visible : %q", name, got)
		}
	}
}

// Revue M-2 / #375 : jetons longs coupés par un invisible ou une marque combinante, saut de ligne après un guillemet non fermé, su -c, contre-cas.
func TestMasqueJetonsCoupesEtSuC365(t *testing.T) {
	tok20 := "A1b2C3d4E5f6G7h8I9j0"
	long := strings.Repeat("Zx9", 14) // 42 car.
	check := func(t *testing.T, in string, secrets ...string) {
		t.Helper()
		f := NewProjectFail(in, time.Now())
		js, err := BuildClMeta(ProjectMeta{Team: []string{}, Seen: time.Now().UTC(), Fail: &f})
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]string{"état": SafeJobMessage(in), "phase": phaseDetail(in), "fail": f.Msg, "cl.meta": js} {
			for _, s := range secrets {
				if strings.Contains(got, s) {
					t.Errorf("%s : %q visible dans %q", name, s, got)
				}
			}
		}
	}
	t.Run("ghp coupé par U+200B", func(t *testing.T) { check(t, "ghp_"+tok20+"​"+tok20, tok20) })
	t.Run("long coupé par U+200B", func(t *testing.T) { check(t, long[:20]+"​"+long[20:], long[:20], long[20:]) })
	t.Run("long coupé par combinante", func(t *testing.T) { check(t, long[:20]+"́"+long[20:], long[:20], long[20:]) })
	t.Run("su -c quote ouverte", func(t *testing.T) { check(t, "su -c 'mysql -pS3CR3T9", "S3CR3T9") })
	t.Run("sudo su -c ZWSP", func(t *testing.T) { check(t, "sudo su -c \"mysql -p​'S3CR3T9", "S3CR3T9") })
	t.Run("guillemet non fermé + ligne suivante", func(t *testing.T) {
		in := "PASS \"S3CR3T9\nsuite du journal"
		check(t, in, "S3CR3T9")
	})
	if in := "journal : étape 3/5 terminée sans erreur, 42 fichiers copiés"; SafeJobMessage(in) != in {
		t.Errorf("texte ordinaire altéré : %q", SafeJobMessage(in))
	}
}
