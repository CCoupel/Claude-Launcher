package core

// Vérification à blanc de la migration v7 → v8 (contracts/v8-regle-unique.md §8, #300) : `claude-launcher-ng2 migrate --check`.
// LECTURE SEULE, hors ligne : aucun déplacement, aucun chown, aucune écriture, aucun contenu de secret lu ni écrit. La migration est
// manuelle (docs/migration-v8.md) ; ce relevé nomme chaque projet concerné et l'action manuelle à faire.
// Périmètre : la PROD de l'utilisateur (racine admin, stockages d'utilisateurs 7.x déclarés, <config>).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Niveaux d'un élément du relevé.
const (
	MigAction  = "action"  // action manuelle à faire (code de sortie 1)
	MigBlocker = "blocker" // bloquant : à résoudre avant toute migration (code de sortie 2)
	MigInfo    = "info"    // information
)

// Sections du relevé (contrat §8.2).
const (
	MigMoves       = "deplacements"
	MigBlockers    = "bloquants"
	MigUID         = "uid"
	MigObjects     = "objets"
	MigRepairs     = "reparations"
	MigConfig      = "configuration"
	MigAssignments = "affectations"
)

// MigrateUID : uid/gid cibles de la bascule (décision Q2).
const MigrateUID = 2000

// MigItem : un constat. Project : identifiant lisible du projet concerné (« <catégorie>/<projet> », vide si global).
type MigItem struct {
	Section string `json:"section"`
	Level   string `json:"level"`
	Project string `json:"project,omitempty"`
	Msg     string `json:"msg"`
	Action  string `json:"action,omitempty"` // la commande ou l'opération manuelle
}

// MigUIDStat : état des propriétaires d'une cible.
type MigUIDStat struct {
	Target     string   `json:"target"`
	Files      int      `json:"files"`
	NotOwned   int      `json:"notOwned"`           // hors 2000:2000
	SetID      int      `json:"setid"`              // bits setuid/setgid perdus par le chown
	LinksOut   []string `json:"linksOut,omitempty"` // liens qui sortent de la cible (jamais suivis par --no-dereference)
	EstimateS  int      `json:"estimateSeconds"`
	Unreadable int      `json:"unreadable,omitempty"`
}

// MigReport : le relevé complet.
type MigReport struct {
	Root   string       `json:"root"`
	Config string       `json:"config"`
	Items  []MigItem    `json:"items"`
	UID    []MigUIDStat `json:"uid"`
	Exit   int          `json:"exit"` // 0 rien à faire, 1 actions listées, 2 bloquant
}

// MigStorage : stockage d'une identité d'utilisateur 7.x (« <stockage>/PROJETS », « <stockage>/.claude »), déclaré par l'appelant.
type MigStorage struct {
	Identity string `json:"identity"`
	Path     string `json:"path"`
}

// MigOptions : entrées du relevé. Les couplages au système sont injectables (tests sur arbres factices, jamais de vrai projet).
type MigOptions struct {
	Root     string       // racine de l'admin : <Root>/PROJETS, <Root>/.claude, <Root>/.config/claude-launcher-ng2
	Config   string       // dossier de configuration (défaut : <Root>/.config/claude-launcher-ng2)
	Storages []MigStorage // stockages d'utilisateurs 7.x
	// Owner : propriétaire d'un fichier (défaut : fileOwner du système).
	Owner func(fi os.FileInfo) (uid, gid int, ok bool)
	// FilesPerSecond : débit estimé du chown (défaut 20 000 fichiers/s).
	FilesPerSecond int
}

type migScan struct {
	assignCache map[string]string
	opts        MigOptions
	rep         *MigReport
}

func (s *migScan) add(sec, level, proj, msg, action string) {
	s.rep.Items = append(s.rep.Items, MigItem{Section: sec, Level: level, Project: proj, Msg: msg, Action: action})
}

// CheckMigration : le relevé. Ne modifie rien.
func CheckMigration(o MigOptions) MigReport {
	if o.Owner == nil {
		o.Owner = fileOwner
	}
	if o.FilesPerSecond <= 0 {
		o.FilesPerSecond = 20000
	}
	if o.Config == "" {
		o.Config = filepath.Join(o.Root, ".config", "claude-launcher-ng2")
	}
	rep := MigReport{Root: o.Root, Config: o.Config, Items: []MigItem{}, UID: []MigUIDStat{}}
	s := &migScan{opts: o, rep: &rep}
	if !filepath.IsAbs(o.Root) {
		s.add(MigBlockers, MigBlocker, "", "racine : un chemin absolu est attendu ("+o.Root+")", "")
		rep.Exit = 2
		return rep
	}
	s.storage("local-admin", o.Root, true)
	for _, st := range o.Storages {
		if _, err := IdentitySub(st.Identity); err != nil || !filepath.IsAbs(st.Path) {
			s.add(MigBlockers, MigBlocker, "", "stockage d'utilisateur invalide : "+st.Identity+" "+st.Path, "")
			continue
		}
		s.storage(st.Identity, st.Path, false)
	}
	s.config()
	s.uidTargets()
	sort.SliceStable(rep.Items, func(i, j int) bool { return rep.Items[i].Section < rep.Items[j].Section })
	for _, it := range rep.Items {
		switch it.Level {
		case MigBlocker:
			rep.Exit = 2
		case MigAction:
			if rep.Exit < 1 {
				rep.Exit = 1
			}
		}
	}
	return rep
}

type migProject struct {
	cat, name string
	dir       string
	depth     int
	bad       string // motif de refus de profondeur / de nom
}

// storage : un stockage (racine de l'admin ou d'un utilisateur 7.x) : déplacements, bloquants, objets, réparations, affectations.
func (s *migScan) storage(id, base string, admin bool) {
	projDir := filepath.Join(base, "PROJETS")
	claudeDir := filepath.Join(base, ".claude")
	idDir := filepath.Join(base, id)
	_, perr := os.Lstat(projDir)
	_, cerr := os.Lstat(claudeDir)
	if perr != nil && cerr != nil {
		return // déjà migré ou rien à déplacer : idempotent
	}
	if cerr == nil {
		dst := filepath.Join(idDir, ".claude")
		if migExists(dst) {
			s.add(MigBlockers, MigBlocker, "", "cible déjà existante : "+dst, "")
		} else {
			s.add(MigMoves, MigAction, "", id+" : configuration claude à déplacer", "mv "+claudeDir+" "+dst)
		}
	}
	if perr != nil {
		return
	}
	projs := s.scanProjects(projDir)
	slugs := map[string]string{}
	for _, p := range projs {
		label := p.cat + "/" + p.name
		if p.bad != "" {
			s.add(MigBlockers, MigBlocker, label, p.bad, "")
			continue
		}
		slug := CtrName(p.dir)
		if prev, dup := slugs[slug]; dup {
			s.add(MigBlockers, MigBlocker, label, "nom d'objet en collision avec "+prev+" ("+slug+")", "")
			continue
		}
		slugs[slug] = label
		dst := filepath.Join(idDir, "PROJETS", p.cat, p.name)
		if migExists(dst) {
			s.add(MigBlockers, MigBlocker, label, "cible déjà existante : "+dst, "")
			continue
		}
		s.add(MigMoves, MigAction, label, id+" : projet à déplacer", "mv "+p.dir+" "+dst)
		s.objects(id, label, p)
		s.repairs(id, base, label, p)
		s.assignment(label, p)
	}
	s.add(MigMoves, MigInfo, "", id+" : le déplacement d'un même système de fichiers est un renommage immédiat ; mkdir -p "+filepath.Join(idDir, "PROJETS")+" avant les mv", "")
}

func migExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// scanProjects : les projets de <PROJETS> (dossier contenant .git, ou dossier de profondeur 2) ; profondeur ≠ 2 et noms invalides = bloquants. Ne suit jamais un lien.
func (s *migScan) scanProjects(projDir string) []migProject {
	var out []migProject
	var walk func(dir string, rel []string)
	walk = func(dir string, rel []string) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			s.add(MigBlockers, MigBlocker, strings.Join(rel, "/"), "dossier illisible : "+dir, "")
			return
		}
		for _, e := range ents {
			if !e.IsDir() { // fichier ou lien (jamais suivi)
				continue
			}
			sub := filepath.Join(dir, e.Name())
			r := append(append([]string{}, rel...), e.Name())
			isProj := migExists(filepath.Join(sub, ".git"))
			switch {
			case len(r) == 1 && !isProj: // catégorie
				walk(sub, r)
			case len(r) == 1 && isProj: // projet à la racine : profondeur 1
				out = append(out, migProject{cat: r[0], name: "", dir: sub, depth: 1, bad: "profondeur 1 (projet hors catégorie) : attendu <catégorie>/<projet>"})
			case len(r) == 2:
				p := migProject{cat: r[0], name: r[1], dir: sub, depth: 2}
				if !userSegRE.MatchString(r[0]) || !userSegRE.MatchString(r[1]) {
					p.bad = "nom hors règle (lettres, chiffres, . _ - ; 63 caractères au plus)"
				}
				if !isProj && s.hasProjectBelow(sub) { // catégorie imbriquée
					p.bad = "catégorie imbriquée : un projet existe sous " + sub + " (profondeur ≠ 2)"
				}
				out = append(out, p)
				if !isProj && s.hasProjectBelow(sub) {
					s.nested(sub, r, &out)
				}
			}
		}
	}
	walk(projDir, nil)
	sort.Slice(out, func(i, j int) bool { return out[i].dir < out[j].dir })
	return out
}

// nested : les projets plus profonds sous un dossier de profondeur 2 (chacun est un bloquant nommé).
func (s *migScan) nested(dir string, rel []string, out *[]migProject) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == dir {
			return nil
		}
		if migExists(filepath.Join(p, ".git")) {
			r, _ := filepath.Rel(dir, p)
			*out = append(*out, migProject{cat: rel[0], name: rel[1] + "/" + filepath.ToSlash(r), dir: p, depth: 3, bad: "profondeur ≠ 2 : projet imbriqué"})
			return filepath.SkipDir
		}
		return nil
	})
}

func (s *migScan) hasProjectBelow(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == dir {
			return nil
		}
		if migExists(filepath.Join(p, ".git")) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// objects : objets de l'ancien format (nommés d'après le chemin, sans cl.user) à supprimer ; ancien compagnon à recréer.
func (s *migScan) objects(id, label string, p migProject) {
	s.add(MigObjects, MigAction, label, "objet de l'ancien format à supprimer s'il existe (conteneur ou StatefulSet, volumes gardés) : "+CtrName(p.dir),
		"docker|podman rm -f "+CtrName(p.dir)+" ; kubectl delete statefulset "+CtrName(p.dir)+" (jamais le PVC)")
}

// repairs : worktrees git, historiques de claude, chemins absolus de l'ancienne racine.
func (s *migScan) repairs(id, base, label string, p migProject) {
	if ents, err := os.ReadDir(filepath.Join(p.dir, ".git", "worktrees")); err == nil && len(ents) > 0 {
		s.add(MigRepairs, MigAction, label, fmt.Sprintf("%d worktree(s) git : chemins à réparer après le déplacement", len(ents)), "git -C <nouveau dossier> worktree repair")
	} else if b, rerr := os.ReadFile(filepath.Join(p.dir, ".git")); rerr == nil && bytes.HasPrefix(b, []byte("gitdir:")) {
		s.add(MigRepairs, MigAction, label, "le dossier est lui-même un worktree git : son .git pointe l'ancien chemin", "git -C <dépôt principal> worktree repair <nouveau dossier>")
	}
	hist := filepath.Join(base, ".claude", "projects", claudeEncodePath(p.dir))
	if migExists(hist) {
		newDir := "/space/PROJETS/" + p.cat + "/" + p.name
		s.add(MigRepairs, MigAction, label, "historique de claude à renommer (ancien chemin réel → "+newDir+")",
			"mv "+hist+" "+filepath.Join(filepath.Dir(hist), claudeEncodePath(newDir)))
	}
	// chemins absolus de l'ancienne racine dans les fichiers de configuration du projet : recherche d'une chaîne, jamais de contenu restitué
	for _, f := range []string{".claude/settings.json", ".claude/settings.local.json", ".claude-launcher/env.yaml"} {
		fp := filepath.Join(p.dir, filepath.FromSlash(f))
		st, err := os.Lstat(fp)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 256<<10 {
			continue
		}
		if b, rerr := os.ReadFile(fp); rerr == nil && bytes.Contains(b, []byte(s.opts.Root)) {
			s.add(MigRepairs, MigAction, label, "chemin absolu de l'ancienne racine dans "+f+" : à corriger à la main", "")
		}
	}
}

// claudeEncodePath : nom du dossier d'historique de claude pour un chemin (« / » et « . » deviennent « - »).
func claudeEncodePath(p string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '.' || r == '\\' || r == ':' || r == ' ' {
			return '-'
		}
		return r
	}, p)
}

// assignment : affectation v7 d'un projet à un backend conteneur (projects.json, `prefer` d'env.yaml) — refusée tant que le projet n'est pas recréé (§8.4).
func (s *migScan) assignment(label string, p migProject) {
	bn := s.assigned(p.dir)
	if bn == "" || bn == HostBackendName {
		return
	}
	s.add(MigAssignments, MigAction, label, "affectation v7 vers le backend « "+bn+" » : refusée par la v8 tant que le projet n'est pas recréé sur un backend de l'identité (dossier et données intacts)",
		"recréer le projet sur un backend de l'identité")
}

func (s *migScan) assigned(dir string) string {
	if m := s.assignments(); m != nil {
		if n, ok := m[dir]; ok {
			return n
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, envFile)); err == nil {
		var e struct {
			Prefer string `yaml:"prefer"`
		}
		if yaml.Unmarshal(b, &e) == nil {
			return e.Prefer
		}
	}
	return ""
}

func (s *migScan) assignments() map[string]string {
	if s.assignCache != nil {
		return s.assignCache
	}
	m := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(s.opts.Config, "projects.json")); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	s.assignCache = m
	return m
}

// config : backends.yaml (volumes: → pvc:, backend « host » d'un autre type), admins/ → users/, hub en mode B, fichiers ignorés.
func (s *migScan) config() {
	cfg := s.opts.Config
	if b, err := os.ReadFile(filepath.Join(cfg, "backends.yaml")); err == nil {
		var f backendsFile
		if yerr := yaml.Unmarshal(b, &f); yerr != nil {
			s.add(MigConfig, MigBlocker, "", "backends.yaml illisible : "+yerr.Error(), "")
		} else {
			names := make([]string, 0, len(f.Backends))
			for n := range f.Backends {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				bc := f.Backends[n]
				if n == HostBackendName && bc.Type != "" && bc.Type != "host" {
					s.add(MigConfig, MigBlocker, "", "le backend « host » est déclaré de type "+bc.Type+" : « host » est le backend local implicite de la v8", "renommer ce backend dans backends.yaml")
				}
				if len(bc.Volumes) > 0 && bc.PVC == "" {
					s.add(MigConfig, MigAction, "", "backend « "+n+" » : volumes: (racines → PVC) à remplacer par pvc: (un PVC par identité)", "éditer backends.yaml : pvc: <nom du PVC>")
				}
			}
		}
	}
	if ents, err := os.ReadDir(filepath.Join(cfg, "admins")); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				s.add(MigConfig, MigAction, "", "état du compte admin « "+e.Name()+" » : <config>/admins/<compte>/ devient <config>/users/<identité>/",
					"mv "+filepath.Join(cfg, "admins", e.Name())+" "+filepath.Join(cfg, "users", "<github-id>"))
			}
		}
	}
	for _, f := range []string{"projects.json", "trust.json"} {
		if migExists(filepath.Join(cfg, f)) {
			s.add(MigConfig, MigInfo, "", f+" : ignoré par la v8 (conservé tel quel, lecture seule pour les affectations)", "")
		}
	}
	if b, err := os.ReadFile(filepath.Join(cfg, "config.conf")); err == nil && !bytes.Contains(b, []byte(`IDENTITY="local-admin"`)) {
		s.add(MigConfig, MigAction, "", "hub serveur : mode B à poser (CL_ROOT_BASE=<racine>, IDENTITY=local-admin) ; sans identité le hub refuse de démarrer", "CL_ROOT_BASE="+s.opts.Root+" IDENTITY=local-admin")
	} else if err != nil {
		s.add(MigConfig, MigAction, "", "hub serveur : mode B à poser (CL_ROOT_BASE=<racine>, IDENTITY=local-admin)", "CL_ROOT_BASE="+s.opts.Root+" IDENTITY=local-admin")
	}
	s.add(MigConfig, MigInfo, "", "ordre : migrer les projets (#300) PUIS déployer le binaire v8 ; compagnons 7.2.0 à recréer par la v8 (labels cl.user)", "")
}

// uidTargets : état des propriétaires des cibles du chown -R --no-dereference 2000:2000 (jamais la racine entière, ni PRIVATE/).
func (s *migScan) uidTargets() {
	type tgt struct{ name, src, dst string }
	var ts []tgt
	r := s.opts.Root
	ts = append(ts, tgt{"local-admin (PROJETS)", filepath.Join(r, "PROJETS"), filepath.Join(r, "local-admin")}, tgt{"local-admin (.claude)", filepath.Join(r, ".claude"), filepath.Join(r, "local-admin")}, tgt{"local-admin (déjà migré)", filepath.Join(r, "local-admin"), filepath.Join(r, "local-admin")})
	ts = append(ts, tgt{"<config> (état du launcher)", s.opts.Config, s.opts.Config})
	for _, st := range s.opts.Storages {
		ts = append(ts, tgt{st.Identity + " (PROJETS)", filepath.Join(st.Path, "PROJETS"), filepath.Join(st.Path, st.Identity)}, tgt{st.Identity + " (.claude)", filepath.Join(st.Path, ".claude"), filepath.Join(st.Path, st.Identity)}, tgt{st.Identity + " (déjà migré)", filepath.Join(st.Path, st.Identity), filepath.Join(st.Path, st.Identity)})
	}
	for _, t := range ts {
		if !migExists(t.src) {
			continue
		}
		stt := s.uidWalk(t.name, t.src)
		s.rep.UID = append(s.rep.UID, stt)
		if stt.NotOwned > 0 {
			s.add(MigUID, MigAction, "", fmt.Sprintf("%s : %d fichier(s) sur %d hors %d:%d, chown estimé %s", t.name, stt.NotOwned, stt.Files, MigrateUID, MigrateUID, (time.Duration(stt.EstimateS)*time.Second).String()),
				"chown -R --no-dereference 2000:2000 "+t.dst+" (Job ponctuel, APRÈS les déplacements ; une seule fois par dossier)")
		}
		if stt.SetID > 0 {
			s.add(MigUID, MigInfo, "", fmt.Sprintf("%s : %d fichier(s) setuid/setgid : ces bits seront perdus par le chown", t.name, stt.SetID), "")
		}
		for _, l := range stt.LinksOut {
			s.add(MigUID, MigInfo, "", t.name+" : lien qui sort de la cible, jamais suivi ni modifié : "+l, "")
		}
	}
	s.add(MigUID, MigInfo, "", "processus attendus en 2000 : pod launcher (runAsUser/runAsGroup 2000), hub (compte uid 2000, mode B)", "")
}

// uidWalk : parcours (Lstat, aucun lien suivi, aucun contenu lu) d'une cible.
func (s *migScan) uidWalk(name, root string) MigUIDStat {
	st := MigUIDStat{Target: name}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			st.Unreadable++
			return nil
		}
		if d.IsDir() && d.Name() == "PRIVATE" {
			return filepath.SkipDir
		}
		fi, ierr := d.Info()
		if ierr != nil {
			st.Unreadable++
			return nil
		}
		st.Files++
		if uid, gid, ok := s.opts.Owner(fi); ok && (uid != MigrateUID || gid != MigrateUID) {
			st.NotOwned++
		}
		if fi.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
			st.SetID++
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if tgt, lerr := os.Readlink(p); lerr == nil {
				abs := tgt
				if !filepath.IsAbs(abs) {
					abs = filepath.Join(filepath.Dir(p), tgt)
				}
				if rel, rerr := filepath.Rel(root, filepath.Clean(abs)); rerr != nil || strings.HasPrefix(rel, "..") {
					st.LinksOut = append(st.LinksOut, p+" → "+tgt)
				}
			}
		}
		return nil
	})
	st.EstimateS = (st.NotOwned + s.opts.FilesPerSecond - 1) / s.opts.FilesPerSecond
	return st
}

// Text : sortie lisible du relevé (aucun contenu de fichier, que des noms de projets et des actions).
func (r MigReport) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "migrate --check — racine %s, configuration %s (lecture seule)\n", r.Root, r.Config)
	cur := ""
	for _, it := range r.Items {
		if it.Section != cur {
			cur = it.Section
			fmt.Fprintf(&b, "\n[%s]\n", cur)
		}
		tag := map[string]string{MigAction: "ACTION", MigBlocker: "BLOQUANT", MigInfo: "info"}[it.Level]
		who := ""
		if it.Project != "" {
			who = it.Project + " : "
		}
		fmt.Fprintf(&b, "  %-8s %s%s\n", tag, who, it.Msg)
		if it.Action != "" {
			fmt.Fprintf(&b, "           → %s\n", it.Action)
		}
	}
	fmt.Fprintf(&b, "\ncode de sortie : %d (0 rien à faire, 1 actions listées, 2 bloquant)\n", r.Exit)
	return b.String()
}

// JSON : la même chose, lisible par un outil.
func (r MigReport) JSON() []byte {
	b, _ := json.MarshalIndent(r, "", "  ")
	return append(b, '\n')
}
