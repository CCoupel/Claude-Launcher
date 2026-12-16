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
	MigVault       = "coffre"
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
	Unknown    int      `json:"ownerUnknown,omitempty"` // fichiers dont le propriétaire n'est pas lisible sur cette plateforme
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
	s.vault()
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
	if st, err := os.Stat(base); err != nil || !st.IsDir() {
		s.add(MigBlockers, MigBlocker, "", id+" : racine ou stockage introuvable ou illisible : "+base+" (faute de frappe, montage absent ?) : rien n'a pu être relevé", "")
		return
	}
	_, perr := os.Lstat(projDir)
	_, cerr := os.Lstat(claudeDir)
	if perr != nil && cerr != nil {
		if migExists(idDir) { // seul cas « déjà migré » : le dossier d'identité existe et plus rien d'ancien
			s.add(MigMoves, MigInfo, "", id+" : déjà migré ("+idDir+" existe, plus de PROJETS ni .claude à l'ancien emplacement)", "")
		} else {
			s.add(MigBlockers, MigBlocker, "", id+" : ni l'ancien emplacement (PROJETS, .claude) ni "+idDir+" sous "+base+" : mauvaise racine ou stockage vide ?", "")
		}
		return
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
		if bn := s.assigned(p.dir); !admin || (bn != "" && bn != HostBackendName) { // exemptés SEULEMENT les projets de l'admin prouvés host (affectation absente ou host : pas d'objet) ; tout stockage d'utilisateur est à objet conteneur : toujours contrôlé (échec fermé)
			slug := UserObjName(id, p.cat, p.name) // le nom que calculera le runtime (dnsSlug tronqués compris)
			if prev, dup := slugs[slug]; dup {
				s.add(MigBlockers, MigBlocker, label, "nom d'objet en collision avec "+prev+" ("+slug+")", "")
				continue
			}
			slugs[slug] = label
		}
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
	s.add(MigRepairs, MigInfo, "", id+" : chemins absolus de l'ancienne racine dans les settings et env des projets : --check n'ouvre AUCUN de ces fichiers (ils peuvent contenir des secrets)",
		"grep -rl '"+base+"' <projets>/*/*/.claude/settings*.json <projets>/*/*/.claude-launcher/env.yaml (sans afficher le contenu) ; vérifier aussi « prefer: » d'env.yaml (affectation v7 à un backend conteneur)")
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
			if e.Type()&os.ModeSymlink != 0 { // un lien dans PROJETS n'est ni suivi ni déplacé : à traiter à la main
				s.add(MigBlockers, MigBlocker, strings.Join(append(append([]string{}, rel...), e.Name()), "/"), "lien symbolique dans PROJETS ("+filepath.Join(dir, e.Name())+") : ni suivi ni déplacé par la migration", "traiter à la main : remplacer par un vrai dossier ou le sortir de PROJETS")
				continue
			}
			if !e.IsDir() { // fichier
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
				if !isProj {
					below, trunc := s.projectsBelow(sub)
					label := r[0] + "/" + r[1]
					if len(below) > 0 {
						p.bad = "catégorie imbriquée OU dépôt vendu : un .git existe sous " + sub + " (" + below[0] + ") — profondeur ≠ 2 ; si c'est un dépôt vendu, ajouter un .git au projet ou l'exclure, sinon aplatir la catégorie"
					} else if trunc {
						s.add(MigBlockers, MigInfo, label, "exploration bornée sous "+sub+" : relevé des projets imbriqués incomplet", "")
					}
					out = append(out, p)
					for _, rel2 := range below {
						out = append(out, migProject{cat: r[0], name: r[1] + "/" + rel2, dir: filepath.Join(sub, filepath.FromSlash(rel2)), depth: 3, bad: "profondeur ≠ 2 : projet (ou dépôt vendu) imbriqué"})
					}
					continue
				}
				out = append(out, p)
			}
		}
	}
	walk(projDir, nil)
	sort.Slice(out, func(i, j int) bool { return out[i].dir < out[j].dir })
	return out
}

// projectsBelow : les dossiers contenant un .git sous dir (chemins relatifs, au premier .git de chaque branche), exploration BORNÉE (profondeur 4, 5 000 entrées ; node_modules et vendor ignorés).
func (s *migScan) projectsBelow(dir string) (found []string, truncated bool) {
	visited := 0
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		if depth > 4 {
			truncated = true
			return
		}
		ents, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range ents {
			if !e.IsDir() || e.Name() == "node_modules" || e.Name() == "vendor" || e.Name() == ".git" {
				continue
			}
			if visited++; visited > 5000 {
				truncated = true
				return
			}
			sub := filepath.Join(d, e.Name())
			if migExists(filepath.Join(sub, ".git")) {
				r, _ := filepath.Rel(dir, sub)
				found = append(found, filepath.ToSlash(r))
				continue
			}
			walk(sub, depth+1)
		}
	}
	walk(dir, 1)
	return found, truncated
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
	if b, err := readConfNoConvert(filepath.Join(cfg, "backends.json")); err == nil { // lecture seule : aucune conversion (#408)
		var f backendsFile
		if yerr := yaml.Unmarshal(b, &f); yerr != nil {
			s.add(MigConfig, MigBlocker, "", "backends.yaml illisible : "+confErrNoValue(yerr), "")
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
	s.configFormats(cfg)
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
	// config.conf n'est PAS ouvert (il peut porter un jeton) : rappel fixe (info : il n'influe pas sur le code de sortie)
	s.add(MigConfig, MigInfo, "", "hub serveur : mode B à poser (CL_ROOT_BASE=<racine>, IDENTITY=local-admin) ; sans identité le hub refuse de démarrer", "CL_ROOT_BASE="+s.opts.Root+" IDENTITY=local-admin")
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
	unknown := 0
	for _, u := range s.rep.UID {
		unknown += u.Unknown
	}
	if unknown > 0 {
		s.add(MigUID, MigInfo, "", fmt.Sprintf("propriétaires non vérifiables sur cette plateforme (%d fichier(s)) : le chown nécessaire n'est PAS relevé, relancer --check depuis le serveur Linux", unknown), "")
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
		if uid, gid, ok := s.opts.Owner(fi); !ok {
			st.Unknown++
		} else if uid != MigrateUID || gid != MigrateUID {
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

// vault : état du chiffrement au repos des jetons du coffre (#279) : nombres seulement, jamais une valeur ; lecture seule (la clé n'est jamais créée).
func (s *migScan) vault() {
	counts, keyFound, keyDetail := VaultState(filepath.Join(s.opts.Config, "users"))
	if leg := LegacyAdminClear(s.opts.Config); len(leg) > 0 {
		s.add(MigVault, MigAction, "", fmt.Sprintf("%d fichier(s) du coffre EN CLAIR dans l'ancien chemin v7 admins/ (non lu par la 8.x) : %s", len(leg), strings.Join(leg, ", ")),
			"les déplacer vers users/<identité>/vault/ puis `migrate vault --encrypt`, ou les supprimer")
	}
	total, clear, enc, bad := 0, 0, 0, 0
	for _, c := range counts {
		total += c.Clear + c.Encrypted + c.Unreadable
		clear, enc, bad = clear+c.Clear, enc+c.Encrypted, bad+c.Unreadable
	}
	if total == 0 {
		return
	}
	s.add(MigVault, MigInfo, "", fmt.Sprintf("jetons du coffre : %d en clair, %d chiffré(s), %d illisible(s)", clear, enc, bad), "")
	if keyFound {
		s.add(MigVault, MigInfo, "", "clé du coffre : trouvée", "")
	} else {
		s.add(MigVault, MigAction, "", "clé du coffre : introuvable ("+keyDetail+")", "fournir la clé (CL_VAULT_KEY_FILE) ou ressaisir les jetons")
	}
	if clear > 0 {
		s.add(MigVault, MigAction, "", fmt.Sprintf("%d jeton(s) du coffre en clair", clear), "claude-launcher-ng2 migrate vault --encrypt (fait aussi au démarrage du launcher)")
	}
	if bad > 0 && !keyFound {
		s.add(MigVault, MigAction, "", fmt.Sprintf("%d jeton(s) du coffre illisible(s) : clé du coffre introuvable", bad), "restaurer la clé (CL_VAULT_KEY_FILE) ou ressaisir les jetons")
	} else if bad > 0 {
		s.add(MigVault, MigAction, "", fmt.Sprintf("%d jeton(s) du coffre illisible(s) (clé changée ou fichier altéré)", bad), "ressaisir les jetons concernés")
	}
}

// configFormats (#408) : fichiers de configuration convertis en JSON (avec leur sauvegarde .back_<date>, pour le retour arrière vers 8.1.x) et JSON + YAML côte à côte (le JSON fait foi, le YAML est ignoré) —
// information seulement, sans effet sur le code de sortie. Lecture seule : rien n'est converti ici.
func (s *migScan) configFormats(cfg string) {
	dirs := []string{cfg}
	if ents, err := os.ReadDir(filepath.Join(cfg, "users")); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(cfg, "users", e.Name()))
			}
		}
	}
	where := func(d string) string {
		if d == cfg {
			return ""
		}
		return " (users/" + filepath.Base(d) + ")"
	}
	for _, d := range dirs {
		for _, f := range []string{"backends", "env"} {
			p := filepath.Join(d, f+".json")
			for _, b := range ConfBackups(p) {
				s.add(MigConfig, MigInfo, "", f+".json"+where(d)+" : converti depuis "+f+".yaml, sauvegarde "+filepath.Base(b)+" (retour arrière : la recopier en "+f+".yaml et retirer le .json)", "")
			}
			if yp := filepath.Join(d, f+".yaml"); !migExists(p) && migExists(yp) { // pas encore converti : dit pourquoi, sans rien convertir
				if yb, rerr := os.ReadFile(yp); rerr == nil {
					if _, cerr := ConfToJSON(yb); cerr != nil {
						s.add(MigConfig, MigInfo, "", "non converti : "+f+".yaml"+where(d)+" ("+confErrNoValue(cerr)+") — il reste lu en YAML", "")
					}
				}
			}
			if migExists(p) && migExists(filepath.Join(d, f+".yaml")) {
				s.add(MigConfig, MigInfo, "", f+".yaml"+where(d)+" ignoré : "+f+".json fait foi", "")
			}
		}
	}
}
