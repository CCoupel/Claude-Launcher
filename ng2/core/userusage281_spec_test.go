package core

// LOT-3.3 (#281) J4 — spécification complémentaire (connexion claude.ai et consommation par backend, contracts/user-backends.md §4), sans doublon avec
// userusage281_test.go (dev-backend) : les scripts fixes sont exécutés pour de vrai (sh) avec un faux curl ; le jeton du conteneur n'apparaît jamais
// dans argv ; les modes d'échec nommés ; verrou et recul ; sortie bornée ; aucune commande de démarrage vers le backend.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const usageCanary281 = "CANARYCLAUDE281TOKEN"

// usageEnv281 : dossier .claude factice + faux curl en tête du PATH (argv journalisé, code HTTP et corps pilotés par des fichiers).
func usageEnv281(t *testing.T, creds string) (d, cache string, fetch func() string) {
	t.Helper()
	unixOnly(t)
	d = t.TempDir()
	cache = filepath.Join(d, "claude-launcher-cache")
	if creds != "" {
		_ = os.WriteFile(filepath.Join(d, ".credentials.json"), []byte(creds), 0o600)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "curl.log")
	code := filepath.Join(bin, "code")
	_ = os.WriteFile(code, []byte("200"), 0o644)
	script := `#!/bin/sh
echo "$*" >> "` + log + `"
out=""; prev=""
for a in "$@"; do [ "$prev" = "-o" ] && out="$a"; prev="$a"; done
[ -n "$out" ] && printf '{"limits":[{"kind":"session","percent":7,"severity":"ok"}]}' > "$out"
printf '%s' "$(cat "` + code + `")"
`
	_ = os.WriteFile(filepath.Join(bin, "curl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CURL_LOG281", log)
	t.Setenv("CURL_CODE281", code)
	fetch = func() string {
		out, err := exec.Command("sh", "-c", userUsageFetchScript, "sh", d, userUsageURL).CombinedOutput()
		if err != nil {
			t.Fatalf("relevé : %v %s", err, out)
		}
		b, _ := os.ReadFile(log)
		return string(b)
	}
	return d, cache, fetch
}

func setCode281(t *testing.T, code string) {
	_ = os.WriteFile(os.Getenv("CURL_CODE281"), []byte(code), 0o644)
}

func curlCalls281() int {
	b, _ := os.ReadFile(os.Getenv("CURL_LOG281"))
	return strings.Count(string(b), "\n")
}

const creds281 = `{"claudeAiOauth":{"accessToken":"` + usageCanary281 + `","expiresAt":1}}`

// Le jeton du conteneur n'est jamais dans argv (curl lit l'en-tête dans un fichier privé), le fichier d'en-tête n'existe plus après le relevé.
func TestUsage281SpecTokenNeverInArgv(t *testing.T) {
	d, cache, fetch := usageEnv281(t, creds281)
	log := fetch()
	if !strings.Contains(log, userUsageURL) {
		t.Errorf("appel vers %s attendu : %q", userUsageURL, log)
	}
	if strings.Contains(log, usageCanary281) {
		t.Errorf("jeton dans l'argv de curl : %q", log)
	}
	if g, _ := filepath.Glob(filepath.Join(cache, ".usage.*")); len(g) != 0 {
		t.Errorf("fichier temporaire laissé : %v", g)
	}
	// le contenu du fichier d'identifiants n'est jamais copié ailleurs
	_ = filepath.Walk(cache, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), usageCanary281) {
				t.Errorf("jeton recopié dans %s", p)
			}
		}
		return nil
	})
	_ = d
}

// Échecs nommés dans usage.json.err : aucune connexion, 401/403, autre code.
func TestUsage281SpecNamedFailures(t *testing.T) {
	_, cache, fetch := usageEnv281(t, "")
	fetch()
	if b, _ := os.ReadFile(filepath.Join(cache, "usage.json.err")); !strings.Contains(string(b), "pas de connexion claude.ai") {
		t.Errorf("sans identifiants : %q", b)
	}
	if n := curlCalls281(); n != 0 {
		t.Errorf("%d appel(s) réseau sans identifiants", n)
	}
	for code, want := range map[string]string{"401": "non authentifié", "403": "non authentifié", "500": "HTTP 500"} {
		_, cache, fetch := usageEnv281(t, creds281)
		setCode281(t, code)
		fetch()
		if b, _ := os.ReadFile(filepath.Join(cache, "usage.json.err")); !strings.Contains(string(b), want) {
			t.Errorf("HTTP %s : .err = %q, attendu « %s »", code, b, want)
		}
		if _, err := os.Stat(filepath.Join(cache, "usage.json")); err == nil {
			t.Errorf("HTTP %s : usage.json écrit malgré l'échec", code)
		}
	}
}

// Un seul relevé à la fois : verrou récent → aucun appel ; verrou périmé (> 120 s) retiré (le relevé suivant peut alors partir).
func TestUsage281SpecLock(t *testing.T) {
	_, cache, fetch := usageEnv281(t, creds281)
	_ = os.MkdirAll(filepath.Join(cache, ".usage.lock"), 0o755)
	fetch()
	if curlCalls281() != 0 {
		t.Error("appel malgré un relevé déjà en cours (verrou frais)")
	}
	old := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(filepath.Join(cache, ".usage.lock"), old, old)
	fetch() // retire le verrou périmé
	fetch()
	if curlCalls281() != 1 {
		t.Errorf("%d appel(s) après un verrou périmé, attendu 1", curlCalls281())
	}
}

// Recul après 429 : .wait double (300 → 600), plafonné à 3600 ; l'échéance est portée par la date de .err.
func TestUsage281SpecBackoffDoublesAndCaps(t *testing.T) {
	_, cache, fetch := usageEnv281(t, creds281)
	setCode281(t, "429")
	expire := func() {
		old := time.Now().Add(-2 * time.Hour)
		_ = os.Chtimes(filepath.Join(cache, "usage.json.err"), old, old)
	}
	wait := func() string {
		b, _ := os.ReadFile(filepath.Join(cache, "usage.json.wait"))
		return strings.TrimSpace(string(b))
	}
	fetch()
	if w := wait(); w != "300" {
		t.Fatalf("premier 429 : wait = %q, attendu 300", w)
	}
	expire()
	fetch()
	if w := wait(); w != "600" {
		t.Errorf("second 429 : wait = %q, attendu 600", w)
	}
	_ = os.WriteFile(filepath.Join(cache, "usage.json.wait"), []byte("2400"), 0o644)
	expire()
	fetch()
	if w := wait(); w != "3600" {
		t.Errorf("plafond : wait = %q, attendu 3600", w)
	}
	// un succès efface le recul
	setCode281(t, "200")
	expire()
	fetch()
	if _, err := os.Stat(filepath.Join(cache, "usage.json.wait")); err == nil {
		t.Error("recul conservé après un succès")
	}
	if _, err := os.Stat(filepath.Join(cache, "usage.json.err")); err == nil {
		t.Error(".err conservé après un succès")
	}
}

// Lecture : le contenu des identifiants n'est jamais émis (même mal formé), usage.json borné à 40 000 octets, présence = fichier non vide.
func TestUsage281SpecReadScriptNeverEmitsCredentials(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, ".credentials.json"), []byte("pas du json "+usageCanary281), 0o600)
	cache := filepath.Join(d, "claude-launcher-cache")
	_ = os.MkdirAll(cache, 0o755)
	_ = os.WriteFile(filepath.Join(cache, "usage.json"), []byte(strings.Repeat("x", 100000)), 0o644)
	_ = os.WriteFile(filepath.Join(cache, "usage.json.err"), []byte(strings.Repeat("e", 1000)+"\nsecond"), 0o644)
	out, err := exec.Command("sh", "-c", userUsageReadScript, "sh", d).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, usageCanary281) {
		t.Error("contenu des identifiants émis par le script de lecture")
	}
	if !strings.HasPrefix(s, "C1\n") {
		t.Errorf("fichier non vide : %q, attendu C1", s[:10])
	}
	_, body, _ := strings.Cut(s, "===J\n")
	if len(body) > 40000 {
		t.Errorf("usage.json émis sur %d octets, attendu ≤ 40000", len(body))
	}
	if i := strings.Index(s, "E "); i >= 0 {
		line, _, _ := strings.Cut(s[i:], "\n")
		if len(line) > 304 {
			t.Errorf("ligne d'échec de %d caractères, attendu ≤ 300 (+préfixe)", len(line))
		}
	}
}

// Côté moteur : lecture et relevé = un exec chacun dans un conteneur en marche ; jamais de commande de démarrage ni de création ; jamais de jeton en argv ;
// sortie plus grosse que 64 Kio tolérée (tronquée, pas d'erreur).
func TestUsage281SpecEngineNeverStartsAndBounds(t *testing.T) {
	dir, e := lotFake281(t)
	obj := e.ObjectName("cat", "p")
	// un exec bavard : 200 Kio sur la sortie standard
	b, _ := os.ReadFile(filepath.Join(dir, "docker"))
	s := strings.Replace(string(b), `case "$*" in
      *"command -v gh"*)`, `case "$*" in
      *"claude-launcher-cache"*) head -c 200000 /dev/zero | tr '\0' 'x'; exit 0 ;;
      *"command -v gh"*)`, 1)
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(s), 0o755)
	if _, err := e.ReadBackendUsage(obj); err != nil {
		t.Errorf("sortie > 64 Kio : %v, attendu tolérée", err)
	}
	if err := e.FetchBackendUsage(obj); err != nil {
		t.Errorf("relevé : %v", err)
	}
	calls := lotRead281(dir, "calls.log")
	for _, l := range strings.Split(calls, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "start", "run", "create", "restart", "unpause", "kill", "stop":
			t.Errorf("commande de gestion de conteneur lancée pour lire la consommation : %s", l)
		}
	}
	if strings.Contains(calls, "CANARY") {
		t.Errorf("jeton ou identifiants dans argv :\n%s", calls)
	}
	n := 0
	for _, l := range strings.Split(calls, "\n") {
		if strings.HasPrefix(l, "exec ") {
			n++
		}
	}
	if n < 2 {
		t.Errorf("%d exec, attendu au moins 2 (relevé puis lecture)\n%s", n, calls)
	}
	if !strings.Contains(calls, userUsageURL) {
		t.Error("URL fixe de l'endpoint absente de la commande de relevé")
	}
}
