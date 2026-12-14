package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Copie d'UN projet de la 7.2.0 vers la 8.1.0 tournant en parallèle (`migrate copy-project`, contrat v8 §8.5).
// Lecture seule côté source ; la cible reçoit : le dossier du projet, l'historique claude renommé, rien d'autre
// (jamais jeton, .credentials.json, coffre, settings.json global, config.conf, env.yaml, projects.json, trust.json :
// ces éléments vivent hors du dossier du projet et ne sont jamais lus).

// CopyOptions : paramètres d'une copie.
type CopyOptions struct {
	SrcRoot, Category, Project string   // racine 7.2.0 (contient PROJETS/ et .claude/)
	DstRoot, Identity          string   // racine 8.1.0 (contient <identité>/) et identité cible (github-<id> ou local-admin)
	Apply                      bool     // faux = à blanc, rien n'est écrit
	Chown                      string   // « uid:gid » appliqué à la cible ("" = aucun)
	OldPaths                   []string // chemins réels de l'ancien projet vus par claude (en plus du chemin hôte), historique à rapprocher
	K8sNamespace, K8sContext   string   // détection « en marche » côté k8s (kubectl)
	Kubeconfig                 string
	Engines                    []string                                                               // moteurs de conteneurs à interroger (podman, docker) ; vide = ceux du PATH
	AssumeStopped              bool                                                                   // seul moyen de copier sans détecteur disponible (responsabilité de l'opérateur)
	Run                        func(ctx context.Context, name string, args ...string) ([]byte, error) // remplaçant de test
}

// CopyReport : résultat (texte lisible via Text).
type CopyReport struct {
	Exit               int
	Apply              bool
	Src, Dst           string
	Files, Dirs, Links int
	Bytes              int64
	Unchanged          int
	Excluded           []string // éléments volontairement non copiés (secrets)
	Skipped            []string // fichiers spéciaux (sockets, fifos…)
	History            []string // « ancien → nouveau »
	Fixes              []string // chemins absolus de l'ancienne racine à corriger à la main
	Warnings, Errors   []string
	Detectors          []string
	ChownFail          int
	Notes              []string
}

const copyMarkerDir = ".copie-v8"

// cp8Secrets : noms jamais copiés où qu'ils soient dans le projet ou son historique.
var cp8Secrets = map[string]bool{".credentials.json": true}

func (r *CopyReport) fail(code int, f string, a ...any) *CopyReport {
	r.Exit = code
	r.Errors = append(r.Errors, fmt.Sprintf(f, a...))
	return r
}

// CopyProject exécute (ou simule) la copie. Codes : 0 ok, 2 refus, 3 erreur d'E/S.
func CopyProject(o CopyOptions) *CopyReport {
	r := &CopyReport{Apply: o.Apply}
	if o.Run == nil {
		o.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		}
	}
	// segments : profondeur exactement 2, jamais « .. »
	for _, s := range []string{o.Category, o.Project} {
		if !userSegRE.MatchString(s) || s == ".." {
			if strings.ContainsAny(s, "/\\") {
				return r.fail(2, "« %s » : un projet est <catégorie>/<projet> (profondeur exactement 2) ; une catégorie imbriquée est à aplatir côté 7.2.0 avant copie", s)
			}
			return r.fail(2, "segment invalide %q (attendu ^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$)", s)
		}
	}
	if !ValidIdentity(o.Identity) {
		return r.fail(2, "identité invalide %q (github-<id> ou local-admin)", o.Identity)
	}
	if o.Chown != "" {
		a, b, ok := strings.Cut(o.Chown, ":")
		if !ok || !cp8Digits(a) || !cp8Digits(b) {
			return r.fail(2, "--chown attend <uid>:<gid> numériques (reçu %q)", o.Chown)
		}
	}
	srcRoot, err := filepath.Abs(o.SrcRoot)
	if err != nil || o.SrcRoot == "" {
		return r.fail(2, "racine source obligatoire")
	}
	dstRoot, err := filepath.Abs(o.DstRoot)
	if err != nil || o.DstRoot == "" {
		return r.fail(2, "racine cible obligatoire")
	}
	if srcRoot == dstRoot || strings.HasPrefix(dstRoot+"/", srcRoot+"/") || strings.HasPrefix(srcRoot+"/", dstRoot+"/") {
		return r.fail(2, "racines source et cible imbriquées ou identiques : la 7.2.0 et la 8.1.0 ont des dossiers distincts")
	}
	src := filepath.Join(srcRoot, "PROJETS", o.Category, o.Project)
	idRoot := filepath.Join(dstRoot, o.Identity)
	dst := filepath.Join(idRoot, "PROJETS", o.Category, o.Project)
	r.Src, r.Dst = src, dst
	if fi, err := os.Lstat(src); err != nil || !fi.IsDir() {
		return r.fail(2, "projet source introuvable : %s", src)
	}
	if real, err := filepath.EvalSymlinks(src); err != nil || !cp8Within(filepath.Join(cp8Real(srcRoot), "PROJETS"), real) {
		return r.fail(2, "le dossier source sort de %s/PROJETS (lien symbolique) : refusé", srcRoot)
	}
	if fi, err := os.Stat(dstRoot); err != nil || !fi.IsDir() {
		return r.fail(2, "racine cible introuvable : %s", dstRoot)
	}

	// 1. refus si le projet tourne côté 7.2.0
	running, detected := cp8Running(o, CtrName(src), r)
	if running != "" {
		return r.fail(2, "le projet tourne côté 7.2.0 (%s) : le fermer d'abord (interface 7.2.0 ou scale 0 du StatefulSet), puis relancer", running)
	}
	if !detected && !o.AssumeStopped {
		r.Notes = append(r.Notes, "aucun détecteur « en marche » utilisable (kubectl/podman/docker absents ou --namespace non donné) : --apply sera refusé sans --assume-stopped")
		if o.Apply {
			return r.fail(2, "impossible de vérifier que le projet est arrêté côté 7.2.0 : donner --namespace (k8s) ou un moteur, ou confirmer l'arrêt avec --assume-stopped")
		}
	}

	// 2. cible : existante sans marque de copie = refus ; avec marque = resynchronisation sûre (idempotence)
	marker := filepath.Join(idRoot, copyMarkerDir, o.Category+"__"+o.Project)
	if fi, err := os.Lstat(dst); err == nil {
		if !fi.IsDir() {
			return r.fail(2, "la cible existe et n'est pas un dossier : %s", dst)
		}
		if _, merr := os.Lstat(marker); merr != nil {
			return r.fail(2, "la cible existe déjà et n'a pas été créée par cet outil : %s (rien n'est écrasé ; la supprimer à la main si c'est une copie abandonnée)", dst)
		}
		r.Notes = append(r.Notes, "cible déjà copiée par cet outil : resynchronisation (aucune suppression côté cible)")
	}

	// 3. dossier du projet
	if err := cp8Tree(src, dst, o, r, true); err != nil {
		return r.fail(3, "copie du projet : %v", err)
	}
	cp8Scan(src, srcRoot, o, r)

	// 4. historique claude : <ancien chemin encodé> → <chemin /space encodé>
	newDir := SpaceRoot + "/PROJETS/" + o.Category + "/" + o.Project
	olds := append([]string{src}, o.OldPaths...)
	seen := map[string]bool{}
	for _, old := range olds {
		enc := claudeEncodePath(old)
		if seen[enc] {
			continue
		}
		seen[enc] = true
		hs := filepath.Join(srcRoot, ".claude", "projects", enc)
		if fi, err := os.Lstat(hs); err != nil || !fi.IsDir() {
			continue
		}
		hd := filepath.Join(idRoot, ".claude", "projects", claudeEncodePath(newDir))
		r.History = append(r.History, enc+" → "+claudeEncodePath(newDir))
		if err := cp8Tree(hs, hd, o, r, false); err != nil {
			return r.fail(3, "copie de l'historique : %v", err)
		}
	}
	if len(r.History) == 0 {
		r.Notes = append(r.Notes, "aucun historique claude trouvé pour ce projet (rien à renommer)")
	}

	// 5. réparations git et marque
	if o.Apply {
		cp8Repair(dst, o, r)
		if _, e := os.Lstat(marker); e == nil { // relance : la marque d'origine est conservée
			return r
		}
		if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
			return r.fail(3, "marque de copie : %v", err)
		}
		body := fmt.Sprintf("source=%s\ndate=%s\n", src, time.Now().UTC().Format(time.RFC3339))
		if err := os.WriteFile(marker, []byte(body), 0o644); err != nil {
			return r.fail(3, "marque de copie : %v", err)
		}
		cp8Chown(filepath.Dir(marker), o, r)
		cp8Chown(marker, o, r)
	}
	return r
}

func cp8Digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func cp8Real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func cp8Within(base, p string) bool {
	return p == base || strings.HasPrefix(p, base+string(filepath.Separator))
}

// cp8Running : « » si arrêté ; sinon la description de ce qui tourne. detected = au moins un détecteur a répondu.
func cp8Running(o CopyOptions, ctr string, r *CopyReport) (running string, detected bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if o.K8sNamespace != "" {
		args := []string{}
		if o.Kubeconfig != "" {
			args = append(args, "--kubeconfig", o.Kubeconfig)
		}
		if o.K8sContext != "" {
			args = append(args, "--context", o.K8sContext)
		}
		args = append(args, "-n", o.K8sNamespace, "get", "pods", "-o", "name")
		out, err := o.Run(ctx, "kubectl", args...)
		if err != nil {
			r.Warnings = append(r.Warnings, "kubectl : "+cp8FirstLine(out, err))
		} else {
			detected = true
			r.Detectors = append(r.Detectors, "k8s "+o.K8sNamespace)
			for _, l := range strings.Split(string(out), "\n") {
				n := strings.TrimPrefix(strings.TrimSpace(l), "pod/")
				if n == ctr || n == ctr+"-0" {
					return "pod " + n + " dans " + o.K8sNamespace, true
				}
			}
		}
	}
	engines := o.Engines
	if len(engines) == 0 {
		for _, e := range []string{"podman", "docker"} {
			if _, err := exec.LookPath(e); err == nil {
				engines = append(engines, e)
			}
		}
	}
	for _, e := range engines {
		out, err := o.Run(ctx, e, "ps", "--filter", "name=^"+ctr+"$", "--format", "{{.Names}}")
		if err != nil {
			r.Warnings = append(r.Warnings, e+" : "+cp8FirstLine(out, err))
			continue
		}
		detected = true
		r.Detectors = append(r.Detectors, e)
		if strings.TrimSpace(string(out)) != "" {
			return "conteneur " + ctr + " (" + e + ")", true
		}
	}
	return "", detected
}

func cp8FirstLine(out []byte, err error) string {
	s := strings.TrimSpace(string(out))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		s = err.Error()
	}
	return s
}

// cp8Tree : copie récursive sans suivre les liens, droits et dates conservés, jamais de suppression côté cible ;
// un fichier de même taille et même date n'est pas recopié (idempotence). Écrit seulement si o.Apply.
func cp8Tree(src, dst string, o CopyOptions, r *CopyReport, countDirs bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if cp8Secrets[d.Name()] {
			r.Excluded = append(r.Excluded, p)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			r.Dirs++
			if o.Apply {
				if err := os.MkdirAll(to, 0o755); err != nil {
					return err
				}
				if err := os.Chmod(to, fi.Mode().Perm()|fi.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)); err != nil {
					return err
				}
				cp8Chown(to, o, r)
			}
		case fi.Mode()&os.ModeSymlink != 0:
			r.Links++
			if !o.Apply {
				return nil
			}
			tgt, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if cur, e := os.Readlink(to); e == nil && cur == tgt {
				r.Unchanged++
				return nil
			}
			_ = os.Remove(to)
			if err := os.Symlink(tgt, to); err != nil {
				return err
			}
			cp8Chown(to, o, r)
		case fi.Mode().IsRegular():
			if st, e := os.Lstat(to); e == nil && st.Mode().IsRegular() && st.Size() == fi.Size() && st.ModTime().Equal(fi.ModTime()) {
				r.Unchanged++
				return nil
			}
			r.Files++
			r.Bytes += fi.Size()
			if !o.Apply {
				return nil
			}
			if err := cp8File(p, to, fi); err != nil {
				return err
			}
			cp8Chown(to, o, r)
		default:
			r.Skipped = append(r.Skipped, p)
		}
		return nil
	})
}

func cp8File(src, dst string, fi fs.FileInfo) error {
	in, err := os.Open(src) // lecture seule
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".copie-v8.tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, fi.Mode().Perm()|fi.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chtimes(tmp, fi.ModTime(), fi.ModTime()); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func cp8Chown(p string, o CopyOptions, r *CopyReport) {
	if !o.Apply || o.Chown == "" {
		return
	}
	var u, g int
	a, b, _ := strings.Cut(o.Chown, ":")
	fmt.Sscan(a, &u)
	fmt.Sscan(b, &g)
	if err := os.Lchown(p, u, g); err != nil {
		r.ChownFail++
		if len(r.Warnings) < 5 {
			r.Warnings = append(r.Warnings, fmt.Sprintf("chown %s sur %s : %v", o.Chown, p, err))
		}
	}
}

// cp8Scan : relève (sans rien modifier) les fichiers de configuration du projet qui citent l'ancienne racine.
func cp8Scan(src, srcRoot string, o CopyOptions, r *CopyReport) {
	needles := []string{srcRoot}
	for _, p := range o.OldPaths {
		needles = append(needles, p)
	}
	_ = filepath.WalkDir(filepath.Join(src, ".claude"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || len(r.Fixes) >= 20 {
			return nil
		}
		if fi, e := d.Info(); e != nil || !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
			return nil
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return nil
		}
		for _, n := range needles {
			if n != "" && n != "/" && bytes.Contains(b, []byte(n)) {
				rel, _ := filepath.Rel(src, p)
				r.Fixes = append(r.Fixes, rel+" cite "+n)
				break
			}
		}
		return nil
	})
}

// cp8Repair : `git worktree repair` dans chaque dépôt de la cible, avec les worktrees (dossiers dont .git est un fichier) trouvés.
func cp8Repair(dst string, o CopyOptions, r *CopyReport) {
	var repos, trees []string
	_ = filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			if d.Name() == ".git" {
				repos = append(repos, filepath.Dir(p))
			}
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() == ".git" {
			trees = append(trees, filepath.Dir(p))
		}
		return nil
	})
	sort.Strings(repos)
	for _, repo := range repos {
		if _, err := os.Stat(filepath.Join(repo, ".git", "worktrees")); err != nil {
			continue
		}
		args := append([]string{"-c", "safe.directory=*", "-C", repo, "worktree", "repair"}, trees...)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		out, err := o.Run(ctx, "git", args...)
		cancel()
		if err != nil {
			r.Warnings = append(r.Warnings, "git worktree repair ("+repo+") : "+cp8FirstLine(out, err))
		} else {
			r.Notes = append(r.Notes, "git worktree repair : "+repo)
		}
	}
}

// Text : rapport lisible (aucune valeur secrète : seulement des chemins et des nombres).
func (r *CopyReport) Text() string {
	var b strings.Builder
	mode := "À BLANC (rien écrit ; --apply pour copier)"
	if r.Apply {
		mode = "APPLIQUÉ"
	}
	fmt.Fprintf(&b, "copy-project — %s\n", mode)
	if r.Src != "" {
		fmt.Fprintf(&b, "  source : %s (jamais modifiée)\n  cible  : %s\n", r.Src, r.Dst)
	}
	fmt.Fprintf(&b, "  dossiers %d · fichiers à copier %d (%d octets) · liens %d · inchangés %d\n", r.Dirs, r.Files, r.Bytes, r.Links, r.Unchanged)
	if len(r.Detectors) > 0 {
		fmt.Fprintf(&b, "  arrêt vérifié par : %s\n", strings.Join(r.Detectors, ", "))
	}
	for _, h := range r.History {
		fmt.Fprintf(&b, "  historique : .claude/projects/%s\n", h)
	}
	for _, x := range r.Excluded {
		fmt.Fprintf(&b, "  EXCLU (secret) : %s\n", x)
	}
	for _, x := range r.Skipped {
		fmt.Fprintf(&b, "  ignoré (fichier spécial) : %s\n", x)
	}
	for _, x := range r.Fixes {
		fmt.Fprintf(&b, "  À CORRIGER À LA MAIN : %s\n", x)
	}
	for _, x := range r.Notes {
		fmt.Fprintf(&b, "  note : %s\n", x)
	}
	for _, x := range r.Warnings {
		fmt.Fprintf(&b, "  AVERTISSEMENT : %s\n", x)
	}
	if r.ChownFail > 0 {
		fmt.Fprintf(&b, "  AVERTISSEMENT : %d chown refusés (lancer en root, ou sur le nœud du stockage) ; la cible doit être 2000:2000 avant l'ouverture dans la 8.1.0\n", r.ChownFail)
	}
	for _, x := range r.Errors {
		fmt.Fprintf(&b, "  REFUS/ERREUR : %s\n", x)
	}
	if r.Exit == 0 {
		if r.Apply {
			b.WriteString("  résultat : copie terminée (relance sûre). Retour arrière : supprimer le dossier cible et sa marque dans <identité>/" + copyMarkerDir + "/.\n")
		} else {
			b.WriteString("  résultat : à blanc terminé, aucun effet.\n")
		}
	}
	return b.String()
}
