package core

// LOT-3.3 (#281) — Batch 1, tests écrits depuis le contrat AVANT le code (J2) : injection du jeton GitHub dans la session du projet
// et `gh auth setup-git` (contracts/user-backends.md §8 « Injection », « git dans la session », §12.7).
//
// API supposée (core) :
//   CtrOpenIO.GithubToken string   // jeton résolu (PAT ou OAuth), "" si aucun — fourni par l'appelant, passé au conteneur par STDIN seulement
//   CtrOpen.Notices []string       // bandeaux nommés (gh absent, tmux trop ancien, setup-git en échec) ; l'ouverture réussit quand même
// Faux docker : journalise argv (calls.log) et le stdin de CHAQUE exec (stdin.log) ; « gh absent » et « session existante »
// pilotés par des fichiers témoins.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const tok281 = "gho_CANARYOAUTH0123456789abcdefABCDEF"

func lotFake281(t *testing.T) (dir string, e Engine) {
	t.Helper()
	unixOnly(t)
	dir = t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "files"), 0o755)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
F="` + dir + `/files"
prev=""; prev2=""
for a in "$@"; do prev2="$prev"; prev="$a"; done
case "$1" in
  ps) cat "` + dir + `/ps.out" ;;
  inspect) echo github-9 ;;
  cp) cat "` + dir + `/state.tar" ;;
  exec)
    # stdin de l'exec journalisé à part (jamais dans argv)
    case "$*" in *tee*) ;; *) if [ ! -t 0 ]; then cat >> "` + dir + `/stdin.log"; echo "---" >> "` + dir + `/stdin.log"; fi ;; esac
    case "$*" in
      *"command -v gh"*) [ -f "` + dir + `/gh_absent" ] && exit 1; exit 0 ;;
      *"head -c"*) f="$F/$(basename "$prev2")"; [ -f "$f" ] && cat "$f" || exit 1 ;;
      *tee*) cat > "$F/$(basename "$prev")" ;;
      *show-environment*) [ -f "` + dir + `/env_$prev" ] && cat "` + dir + `/env_$prev"; exit 0 ;;
      *has-session*) [ -f "` + dir + `/session" ] || exit 1 ;;
      *new-session*) : > "` + dir + `/session" ;;
      *) : ;;
    esac ;;
  *) : ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CL_CTR_SKIP_CLAUDE", "1")
	e = Engine{rcBackend(t)}
	_ = os.WriteFile(filepath.Join(dir, "ps.out"), []byte(e.ObjectName("cat", "p")+" cl.launcher=ng2 cl.user=github-9\n"), 0o644)
	coCompanion372(t, dir, e)
	return dir, e
}

// setEnvLineRE : une ligne du fichier de commandes tmux envoyé sur le stdin (audit LOT-4 : plus de « -e NOM=valeur » en argv) — « set-environment -t =cl NOM "valeur" ».
var setEnvLineRE = regexp.MustCompile(`(?m)^set-environment -t =cl ([A-Za-z_][A-Za-z0-9_]*) "(.*)"$`)

// lotRead281 : le fichier du faux docker ; le stdin.log est rendu en lignes NOM=valeur (les valeurs sont celles d'avant l'échappement tmux).
func lotRead281(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	if name == "stdin.log" {
		return setEnvLineRE.ReplaceAllString(string(b), "$1=$2")
	}
	return string(b)
}

func lotOpen281(t *testing.T, e Engine, token string) (CtrOpen, error) {
	t.Helper()
	sp, _ := NewIdentity("github-9")
	key, err := sp.ApprovalKey()
	if err != nil {
		t.Fatal(err)
	}
	return e.OpenUserProject(key, "cat", "p", CtrOpenIO{Out: os.Stderr, GithubToken: token,
		Start: func() []byte { return []byte(UserStartCommand("cat", "p")) }, Size: func() (int, int) { return 100, 30 }})
}

func hasNotice281(r CtrOpen, sub string) bool {
	for _, n := range r.Notices {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}

// Canari : le jeton n'est JAMAIS dans l'argv des commandes docker/kubectl (ni dans `-e` de la création), seulement dans le stdin des exec.
func TestInject281TokenOnlyInStdin(t *testing.T) {
	dir, e := lotFake281(t)
	if _, err := lotOpen281(t, e, tok281); err != nil {
		t.Fatalf("ouverture : %v", err)
	}
	calls := lotRead281(dir, "calls.log")
	if strings.Contains(calls, "CANARYOAUTH") {
		t.Errorf("jeton dans l'argv des commandes :\n%s", calls)
	}
	if !strings.Contains(lotRead281(dir, "stdin.log"), tok281) {
		t.Errorf("jeton absent du stdin de l'exec (canal attendu) :\n%s", lotRead281(dir, "stdin.log"))
	}
	if !strings.Contains(calls, "new-session") || strings.Contains(calls, "new-session -e") || strings.Contains(calls, " -e GH_TOKEN") {
		t.Errorf("création de session sans variable en argv attendue :\n%s", calls)
	}
	for _, want := range []string{"GH_TOKEN=" + tok281, "GITHUB_PERSONAL_ACCESS_TOKEN=" + tok281} {
		if !strings.Contains(lotRead281(dir, "stdin.log"), want) {
			t.Errorf("« %s » absent du stdin (fichier de commandes tmux) :\n%s", want, lotRead281(dir, "stdin.log"))
		}
	}
	// la valeur est lue dans une variable du shell du conteneur, jamais écrite littéralement
	if strings.Contains(calls, "GH_TOKEN="+tok281) || strings.Contains(calls, "GH_TOKEN='"+tok281) {
		t.Error("GH_TOKEN porte la valeur littérale")
	}
}

// Session déjà ouverte (P4) : `set-environment` par le même canal, jamais de nouvelle session ; jeton vide : variables retirées.
func TestInject281ExistingSessionSetEnvironment(t *testing.T) {
	dir, e := lotFake281(t)
	_ = os.WriteFile(filepath.Join(dir, "session"), nil, 0o644)
	if _, err := lotOpen281(t, e, tok281); err != nil {
		t.Fatal(err)
	}
	calls := lotRead281(dir, "calls.log")
	if !strings.Contains(calls, "set-environment") || strings.Contains(calls, "new-session") {
		t.Errorf("session existante : set-environment attendu, pas de new-session :\n%s", calls)
	}
	if strings.Contains(calls, "CANARYOAUTH") || !strings.Contains(lotRead281(dir, "stdin.log"), tok281) {
		t.Error("jeton hors du stdin pour set-environment")
	}
	_ = os.Remove(filepath.Join(dir, "calls.log"))
	if _, err := lotOpen281(t, e, ""); err != nil {
		t.Fatal(err)
	}
	if c := lotRead281(dir, "calls.log"); !strings.Contains(c, "set-environment") || !strings.Contains(c, "-r") {
		t.Errorf("jeton vide : variables à retirer (set-environment -r) :\n%s", c)
	}
}

// P3 : `gh auth setup-git --hostname github.com` à CHAQUE ouverture (idempotent : deux ouvertures = deux appels identiques, sous 2000:2000),
// jeton sur stdin, aucune valeur dans argv.
func TestSetupGit281EveryOpenIdempotent(t *testing.T) {
	dir, e := lotFake281(t)
	for i := 0; i < 2; i++ {
		_ = os.Remove(filepath.Join(dir, "session"))
		if _, err := lotOpen281(t, e, tok281); err != nil {
			t.Fatal(err)
		}
	}
	var lines []string
	for _, l := range strings.Split(lotRead281(dir, "calls.log"), "\n") {
		if strings.Contains(l, "auth setup-git") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("gh auth setup-git : %d appel(s), attendu 2 (un par ouverture)", len(lines))
	}
	if lines[0] != lines[1] {
		t.Errorf("appels différents d'une ouverture à l'autre (idempotence) :\n%s\n%s", lines[0], lines[1])
	}
	if !strings.Contains(lines[0], "--hostname github.com") || !strings.Contains(lines[0], "--user=2000:2000") {
		t.Errorf("setup-git : hostname github.com et uid 2000:2000 attendus : %s", lines[0])
	}
	if strings.Contains(lines[0], "CANARYOAUTH") {
		t.Error("jeton dans l'argv de setup-git")
	}
	// jamais d'écriture directe du jeton dans un .gitconfig par le launcher
	for _, l := range strings.Split(lotRead281(dir, "calls.log"), "\n") {
		if strings.Contains(l, ".gitconfig") && (strings.Contains(l, "tee") || strings.Contains(l, ">")) {
			t.Errorf("écriture du .gitconfig par le launcher : %s", l)
		}
	}
}

// Jeton supprimé/absent : seules les entrées du helper gh (github.com, gist.github.com) sont retirées ; aucun setup-git ; jamais de
// retrait global du .gitconfig.
func TestSetupGit281UnsetOnlyGhHelperEntries(t *testing.T) {
	dir, e := lotFake281(t)
	if _, err := lotOpen281(t, e, ""); err != nil {
		t.Fatal(err)
	}
	calls := lotRead281(dir, "calls.log")
	if strings.Contains(calls, "auth setup-git") {
		t.Error("setup-git exécuté sans jeton")
	}
	if !strings.Contains(calls, "--unset-all") {
		t.Fatalf("entrées du helper gh non retirées sans jeton :\n%s", calls)
	}
	for _, k := range []string{"credential.https://github.com.helper", "credential.https://gist.github.com.helper"} {
		if !strings.Contains(calls, k) {
			t.Errorf("clé %s non traitée :\n%s", k, calls)
		}
	}
	if !strings.Contains(calls, "gh auth git-credential") {
		t.Error("le retrait doit cibler les valeurs « gh auth git-credential » (ou vides) seulement")
	}
	for _, l := range strings.Split(calls, "\n") {
		if strings.Contains(l, "--unset-all") && !strings.Contains(l, "credential.") {
			t.Errorf("retrait hors des entrées du helper gh : %s", l)
		}
		if strings.Contains(l, "rm ") && strings.Contains(l, ".gitconfig") {
			t.Errorf(".gitconfig supprimé : %s", l)
		}
	}
}

// `gh` absent de l'image : l'ouverture réussit, GH_TOKEN est quand même injecté, aucun setup-git, aucun .gitconfig touché,
// bandeau nommé « gh absent de l'image ».
func TestSetupGit281GhAbsentBanner(t *testing.T) {
	dir, e := lotFake281(t)
	_ = os.WriteFile(filepath.Join(dir, "gh_absent"), nil, 0o644)
	r, err := lotOpen281(t, e, tok281)
	if err != nil {
		t.Fatalf("ouverture refusée sans gh : %v (doit réussir)", err)
	}
	calls := lotRead281(dir, "calls.log")
	if strings.Contains(calls, "auth setup-git") || strings.Contains(calls, "--unset-all") || strings.Contains(calls, ".gitconfig") {
		t.Errorf("gh absent : le .gitconfig ne doit pas être touché :\n%s", calls)
	}
	if !strings.Contains(lotRead281(dir, "stdin.log"), "GH_TOKEN="+tok281) {
		t.Error("gh absent : GH_TOKEN doit être injecté quand même")
	}
	if !hasNotice281(r, "gh") || !hasNotice281(r, "absent") {
		t.Errorf("bandeau « gh absent de l'image » manquant : %v", r.Notices)
	}
	for _, n := range r.Notices {
		if strings.Contains(n, "CANARYOAUTH") {
			t.Errorf("jeton dans un bandeau : %s", n)
		}
	}
}

// Échec de setup-git : bandeau avec le message FILTRÉ (le jeton n'y figure jamais), ouverture poursuivie.
func TestSetupGit281FailureScrubbedAndOpens(t *testing.T) {
	dir, e := lotFake281(t)
	// faux docker : setup-git échoue en répétant le jeton dans son message d'erreur
	b, _ := os.ReadFile(filepath.Join(dir, "docker"))
	s := strings.Replace(string(b), `*"command -v gh"*)`, `*"auth setup-git"*) echo "erreur avec `+tok281+`" >&2; exit 1 ;;
      *"command -v gh"*)`, 1)
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(s), 0o755)
	r, err := lotOpen281(t, e, tok281)
	if err != nil {
		t.Fatalf("l'échec de setup-git a bloqué l'ouverture : %v", err)
	}
	if !hasNotice281(r, "configuration git impossible") {
		t.Errorf("bandeau « configuration git impossible » manquant : %v", r.Notices)
	}
	for _, n := range r.Notices {
		if strings.Contains(n, "CANARYOAUTH") {
			t.Errorf("jeton dans le bandeau (ScrubMessage) : %s", n)
		}
	}
}

// ScrubMessage étendu : ghp_, github_pat_, gho_, ghu_ (contrat J1).
func TestScrubMessage281GithubTokens(t *testing.T) {
	for _, tk := range []string{"ghp_ABCDEFGH0123456789", "github_pat_11ABCDEFG0_xyz0123456789", "gho_ABCDEFGH0123456789", "ghu_ABCDEFGH0123456789"} {
		got := ScrubMessage("échec avec " + tk + " fin")
		if strings.Contains(got, tk) || strings.Contains(got, tk[len(tk)-8:]) {
			t.Errorf("ScrubMessage laisse passer %s : %q", tk[:6], got)
		}
	}
}

// Mode oauth sans jeton (P1) : l'ouverture réussit sans jeton, aucun repli sur le PAT (l'appelant passe "" → aucune variable).
func TestInject281NoTokenOpensWithoutSecret(t *testing.T) {
	dir, e := lotFake281(t)
	if _, err := lotOpen281(t, e, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lotRead281(dir, "stdin.log"), "gh") && strings.Contains(lotRead281(dir, "stdin.log"), "CANARY") {
		t.Error("secret inattendu dans le stdin d'une ouverture sans jeton")
	}
}
