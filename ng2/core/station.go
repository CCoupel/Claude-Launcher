package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// Identité du mode poste (launcher natif : hub tmux, fenêtre native, exe Windows) — contrat v8 §7 (#299). Une seule identité par launcher natif, deux configurations :
//   - mode A : IDENTITY vide ; identité DÉDUITE du dossier racine de base (CL_ROOT_BASE) s'il s'appelle <auth>-<id> (forme §1.1), sinon local-<utilisateur du système> ;
//     racine d'identité = la racine de base, sinon le dossier personnel ;
//   - mode B : IDENTITY / CL_IDENTITY / --identity déclarée ; racine d'identité = <racine de base>/<identité> ; l'état du launcher reste hors du dossier d'identité.
// Priorité : --identity > CL_IDENTITY > IDENTITY (config.conf). Une valeur invalide bloque le démarrage avec un message qui nomme la valeur et sa source.

// IdentityVar : variable d'environnement de l'identité du poste.
const IdentityVar = "CL_IDENTITY"

// Station : identité résolue du poste.
type Station struct {
	Identity Identity // capacités admin : le poste est à son seul utilisateur (aucune authentification, l'identité range et isole, ce n'est pas une frontière de sécurité)
	Mode     string   // "A" ou "B"
	Root     string   // racine d'identité : contient PROJETS et .claude
	Source   string   // d'où vient l'identité : « --identity », « CL_IDENTITY », « IDENTITY », « dossier <nom> », « utilisateur <nom> »
}

var (
	identityOpt   string
	identityOptOn bool
)

// SetIdentityOption : identité donnée par --identity ; elle l'emporte sur la variable et sur config.conf.
func SetIdentityOption(v string) { identityOpt, identityOptOn = v, true }

var nonIDChar = regexp.MustCompile(`[^a-z0-9-]+`)

// localNameOf : « local-<nom> » d'un utilisateur du système (caractères hors [a-z0-9-] → « - », début alphanumérique, 41 caractères au plus).
func localNameOf(user string) string {
	n := nonIDChar.ReplaceAllString(strings.ToLower(user), "-")
	n = strings.TrimLeft(n, "-")
	if len(n) > 41 {
		n = strings.TrimRight(n[:41], "-")
	}
	if n == "" {
		n = "utilisateur"
	}
	return "local-" + n
}

// StationOf : résolution pure (testable) — opt (--identity, "" si absente), env (CL_IDENTITY), conf (IDENTITY de config.conf), rootBase (CL_ROOT_BASE ou ""), home et
// osUser (utilisateur du système).
func StationOf(opt, env, conf, rootBase, home, osUser string) (Station, error) {
	decl, src := "", ""
	switch {
	case strings.TrimSpace(opt) != "":
		decl, src = strings.TrimSpace(opt), "--identity"
	case strings.TrimSpace(env) != "":
		decl, src = strings.TrimSpace(env), IdentityVar
	case strings.TrimSpace(conf) != "":
		decl, src = strings.TrimSpace(conf), "IDENTITY (config.conf)"
	}
	if decl != "" { // mode B
		if !ValidIdentity(decl) {
			return Station{}, fmt.Errorf("identité invalide (%s) : %q — github-<id numérique> ou local-<nom> attendu", src, decl)
		}
		if rootBase == "" {
			return Station{}, fmt.Errorf("identité déclarée (%s : %q) sans racine de base : pose CL_ROOT_BASE (ou --root-base) — la racine d'identité est <racine de base>/%s", src, decl, decl)
		}
		id, _ := NewIdentity(decl)
		return Station{Identity: id.WithCaps(AdminCaps), Mode: "B", Root: filepath.Join(rootBase, decl), Source: src}, nil
	}
	// mode A
	root := rootBase
	if root == "" {
		root = home
	}
	if rootBase != "" {
		if b := filepath.Base(rootBase); ValidIdentity(b) {
			id, _ := NewIdentity(b)
			return Station{Identity: id.WithCaps(AdminCaps), Mode: "A", Root: root, Source: "dossier " + b}, nil
		}
	}
	id, err := NewIdentity(localNameOf(osUser))
	if err != nil {
		return Station{}, fmt.Errorf("identité du poste : utilisateur %q inutilisable (%v) — déclare IDENTITY", osUser, err)
	}
	return Station{Identity: id.WithCaps(AdminCaps), Mode: "A", Root: root, Source: "utilisateur " + osUser}, nil
}

var (
	stationMu  sync.Mutex
	stationVal *Station
)

// ResolveStation : identité du poste d'après l'option, l'environnement, config.conf et la racine de base. Le résultat est mémorisé (une seule identité par launcher natif).
func ResolveStation() (Station, error) {
	stationMu.Lock()
	defer stationMu.Unlock()
	if stationVal != nil {
		return *stationVal, nil
	}
	opt := ""
	if identityOptOn {
		opt = identityOpt
	}
	conf := ""
	if opt == "" && strings.TrimSpace(os.Getenv(IdentityVar)) == "" {
		conf = loadConfigAt(ConfigPath()).Identity
	}
	rb, _ := RootBase()
	home, _ := os.UserHomeDir()
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME")
	}
	st, err := StationOf(opt, os.Getenv(IdentityVar), conf, rb, home, user)
	if err != nil {
		return Station{}, err
	}
	stationVal = &st
	return st, nil
}

// StationIdentity : l'identité du poste ; si elle n'est pas résoluble (le démarrage l'a déjà refusé), repli sur AdminIdentity (tests, outils).
func StationIdentity() Identity {
	if st, err := ResolveStation(); err == nil {
		return st.Identity
	}
	return AdminIdentity()
}

// ResetStationForTest : oublie l'identité mémorisée (tests).
func ResetStationForTest() {
	stationMu.Lock()
	stationVal, identityOpt, identityOptOn = nil, "", false
	stationMu.Unlock()
}

// StationGithubToken : jeton GitHub du poste — le coffre de l'identité (Réglages › GitHub), JAMAIS GITHUB_TOKEN de config.conf (contrat v8 §7.1 « Jetons »). "" : aucun.
func StationGithubToken() string {
	t, _, _ := StationIdentity().ResolveGithubToken(nil)
	return t
}

// stationRoots : racines de projets du poste (GITHUB_DIRS). Mode B : la racine par défaut (<racine de base>/PROJETS) devient <racine d'identité>/PROJETS ; une autre racine hors de
// la racine d'identité est REFUSÉE (erreur nommée). Mode A : inchangées.
func stationRoots(st Station, roots []string, rootBase string) ([]string, error) {
	if st.Mode != "B" {
		return roots, nil
	}
	want := filepath.Join(st.Root, identityProjectsDir)
	def := filepath.Join(rootBase, identityProjectsDir)
	var out []string
	for _, r := range roots {
		switch {
		case samePath(filepath.Clean(r), def):
			r = want
		case !within(st.Root, r) || !within(realPathLoose(st.Root), realPathLoose(r)): // lexical ET réel : un lien sous la racine vers une autre identité est refusé
			return nil, fmt.Errorf("racine de projets %q hors de la racine d'identité %q : refusée en mode B (identité %s, source %s)", r, st.Root, st.Identity.ID, st.Source)
		}
		if !slicesContains(out, r) {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		out = []string{want}
	}
	return out, nil
}

// realPathLoose : chemin réel de p ; la partie qui n'existe pas encore est gardée telle quelle (EvalSymlinks du plus long préfixe existant).
func realPathLoose(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for cur := p; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func within(root, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func slicesContains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// ValidateStationRoots : refuse de démarrer si une racine de config.conf est hors de la racine d'identité (mode B).
func ValidateStationRoots() error {
	st, err := ResolveStation()
	if err != nil {
		return err
	}
	rb, _ := RootBase()
	if _, err = stationRoots(st, loadConfigAt(ConfigPath()).Roots, rb); err != nil {
		return err
	}
	return stationOwnerCheck(st)
}

// stationOwnerCheck : #438 — le lanceur natif du mode B ne migre PAS le propriétaire des fichiers d'une identité (contrat user-resources.md §7) : si le .claude de la racine d'identité appartient à un autre uid
// que celui du processus (identité dont l'uid a changé : fichiers migrés par un conteneur), il refuse de démarrer avec un message nommé plutôt que d'échouer plus loin. Absent ou illisible : rien à dire.
func stationOwnerCheck(st Station) error {
	if st.Mode != "B" || runtime.GOOS == "windows" { // Windows : pas de propriétaire POSIX
		return nil
	}
	dir := filepath.Join(st.Root, ".claude")
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() || ownedByMe(fi) {
		return nil
	}
	return fmt.Errorf("le dossier %q de l'identité %s appartient à un autre utilisateur que celui du lanceur : le lanceur natif ne change pas le propriétaire des fichiers — rends-le à l'utilisateur du lanceur (chown -R) ou lance-le sous l'utilisateur propriétaire", dir, st.Identity.ID)
}
