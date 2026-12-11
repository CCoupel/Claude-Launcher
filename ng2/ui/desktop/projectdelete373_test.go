package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-2.3 (#373, #363-c) — suppression d'un projet d'utilisateur PAR LE COMPAGNON (contracts/project-delete.md §2.1, §2.2, §2.5, §2.6, §4 règle 8) :
// ordre vérification → objet → dossier ENTIER (par le compagnon, sous l'uid du projet) → entrées ; jamais de démarrage du projet ; compagnon ou git indisponible =
// refus AVANT toute suppression ; reprise sur la trace ; verrou par projet (suppression ⟂ opération de fichiers) ; aucune suppression hors du dossier du projet.
// Faux docker à état de ut4 + compagnon (cexec : les VRAIS scripts du compagnon exécutés sur $files) ; dépôt git factice ; aucun vrai projet.

const (
	del373UID = "github-1111"
	del373Cmp = "--files-" // marque du nom de l'objet du compagnon dans les commandes docker
)

// gitRepo373 : dépôt propre et poussé (remote local nu) dans le dossier du projet du faux ; les fichiers du launcher (flat : à la racine) sont exclus de git.
func gitRepo373(t *testing.T, dir string) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	run := func(d string, args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = d
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v\n%s", args, err, out)
		}
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	_ = os.MkdirAll(bare, 0o755)
	run(bare, "init", "--bare", "-q", "-b", "main")
	run(dir, "init", "-q", "-b", "main")
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("factice\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, ".git", "info"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "info", "exclude"), []byte("*\n!README.md\n"), 0o644) // état du launcher exclu, comme en vrai (.claude-launcher/)
	run(dir, "add", "-f", "README.md")
	run(dir, "commit", "-q", "-m", "init")
	run(dir, "remote", "add", "origin", bare)
	run(dir, "push", "-q", "-u", "origin", "main")
}

// del373 : projet FERMÉ (créé, ouvert, fermé), compagnon prêt, dépôt propre dans son dossier ; rend le faux et l'index des appels après la préparation.
func del373(t *testing.T) (*ut4, int) {
	t.Helper()
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	gitRepo373(t, u.files)
	return u, len(strings.Split(u.calls(), "\n"))
}

func info373(t *testing.T, u *ut4) map[string]any {
	t.Helper()
	return u.do(t, "alice", "projectDeleteInfo", map[string]any{"path": p4})
}

func delete373(t *testing.T, u *ut4, tok string, storage bool) map[string]any {
	t.Helper()
	return u.do(t, "alice", "projectDelete", map[string]any{"path": p4, "token": tok, "deleteStorage": storage})
}

// idx373 : position de la première ligne d'appels (depuis from) contenant sub (-1 si absente).
func idx373(calls []string, sub string) int {
	for i, l := range calls {
		if strings.Contains(l, sub) {
			return i
		}
	}
	return -1
}

// aucun démarrage ni mode fichiers, aucune commande destructive interdite : canaris du contrat §4 (règles 1 et 8).
func assertSafe373(t *testing.T, calls []string, what string) {
	t.Helper()
	for _, l := range calls {
		if !strings.HasPrefix(l, "ARGV: ") {
			continue
		}
		for _, bad := range []string{"ARGV: start ", "ARGV: restart ", "ARGV: cp ", "scale", "CL_START_MODE", "cl-files-only", "rm -v", "rm -f -v", "volume rm", "sudo "} {
			if strings.Contains(l, bad) && !strings.Contains(l, del373Cmp) {
				t.Errorf("%s : commande interdite (%s) : %s", what, bad, l)
			}
		}
		if strings.Contains(l, del373Cmp) && !strings.Contains(l, " -u 2000:2000 ") && strings.HasPrefix(l, "ARGV: exec ") {
			t.Errorf("%s : exec du compagnon hors uid du projet : %s", what, l)
		}
	}
}

func tree373(u *ut4) string { // état des conteneurs de PROJETS uniquement (le compagnon est à part, $S.co)
	b, _ := os.ReadFile(u.state)
	return string(b)
}

// ── ordre et complétude ──────────────────────────────────────────────────────────────────────────────

func TestSuppression373OrdreVerificationObjetDossierEntrees(t *testing.T) {
	u, from := del373(t)
	in := info373(t, u)
	if in["ok"] != true || in["token"] == nil || in["token"] == "" {
		t.Fatalf("info : %v", in)
	}
	if g, _ := in["git"].(map[string]any); g == nil || g["checked"] != true {
		t.Fatalf("git vérifié par le compagnon attendu : %v", in["git"])
	}
	r := delete373(t, u, in["token"].(string), true)
	if r["ok"] != true {
		t.Fatalf("suppression : %v", r)
	}
	var names []string
	steps, _ := r["steps"].([]any)
	if rs, ok := interface{}(r).(core.DeleteResult); ok {
		_ = rs
	}
	for _, s := range steps {
		if m, ok := s.(map[string]any); ok {
			names = append(names, fmt.Sprint(m["name"]))
		}
	}
	if len(names) == 0 {
		// la réponse peut être une core.DeleteResult sérialisée en JSON : relire par JSON
		names = stepNames373(r)
	}
	if got := strings.Join(names, ","); got != "verification,objet,dossier,entrees" {
		t.Errorf("ordre des étapes = %q, attendu verification,objet,dossier,entrees", got)
	}
	calls := strings.Split(u.calls(), "\n")[from:]
	assertSafe373(t, calls, "suppression")
	iObj := idx373(calls, "ARGV: rm -f cl-")
	iDel := -1
	for i, l := range calls { // le dossier est supprimé par un exec du COMPAGNON (-delete), après l'objet
		if strings.Contains(l, "-delete") && i > iObj { // le script du compagnon est multi-lignes : « -delete » est sur une ligne sans préfixe
			iDel = i
			break
		}
	}
	if iObj < 0 || iDel < 0 || iObj > iDel {
		t.Errorf("l'objet (rm) doit être supprimé AVANT le dossier (find -delete par le compagnon) : objet=%d dossier=%d\n%s", iObj, iDel, short(strings.Join(calls, "\n")))
	}
	if _, err := os.Stat(u.files); err == nil {
		t.Errorf("le dossier du projet doit être supprimé ENTIÈREMENT (plus de « dossier vidé, conservé ») : %s existe", u.files)
	}
	if strings.Contains(tree373(u), "-cat-proj|") {
		t.Errorf("l'objet du projet existe encore : %s", tree373(u))
	}
	if listed373(t, u) {
		t.Errorf("le projet est encore listé après la suppression")
	}
}

// listed373 : le projet figure-t-il encore dans les lignes (liste ou arbre) de l'état ? (le texte des alertes n'en fait pas partie)
func listed373(t *testing.T, u *ut4) bool {
	t.Helper()
	st, _ := u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)
	for _, k := range []string{"rows", "tree"} {
		if rs, ok := st[k].([]any); ok {
			for _, r := range rs {
				if m, ok := r.(map[string]any); ok && m["path"] == p4 {
					return true
				}
			}
		}
	}
	return false
}

func stepNames373(r map[string]any) []string {
	var out []string
	if st, ok := r["steps"].([]map[string]any); ok {
		for _, m := range st {
			out = append(out, fmt.Sprint(m["name"]))
		}
	}
	return out
}

// Sans stockage : l'objet part, le dossier RESTE (réutilisé par un projet du même nom) ; le compagnon ne supprime rien.
func TestSuppression373SansStockageLeDossierReste(t *testing.T) {
	u, from := del373(t)
	in := info373(t, u)
	r := delete373(t, u, in["token"].(string), false)
	if r["ok"] != true {
		t.Fatalf("suppression sans stockage : %v", r)
	}
	if _, err := os.Stat(filepath.Join(u.files, "README.md")); err != nil {
		t.Errorf("le dossier du projet doit rester intact : %v", err)
	}
	calls := strings.Split(u.calls(), "\n")[from:]
	assertSafe373(t, calls, "sans stockage")
	for _, l := range calls {
		if strings.Contains(l, "-delete") {
			t.Errorf("suppression du dossier lancée sans deleteStorage : %s", l)
		}
	}
	if strings.Contains(tree373(u), "-cat-proj|") {
		t.Errorf("l'objet doit être supprimé : %s", tree373(u))
	}
}

// ── refus avant toute suppression ────────────────────────────────────────────────────────────────────

func existing373(t *testing.T) (*ut4, int) {
	t.Helper()
	u, from := existing372(t) // projet existant, fermé, SANS compagnon (run refusé)
	return u, from
}

func TestSuppression373CompagnonAbsentRefusAvantToute(t *testing.T) {
	u, from := existing373(t)
	in := info373(t, u)
	if in["ok"] == true || in["token"] != nil && in["token"] != "" {
		t.Fatalf("sans compagnon : {ok:false, msg} sans jeton attendu : %v", in)
	}
	if m := strings.ToLower(fmt.Sprint(in["msg"], in["error"])); !strings.Contains(m, "compagnon") {
		t.Errorf("cause nommée (compagnon) attendue : %v", in)
	}
	// un jeton forgé ne passe pas : refus avant toute suppression, rien n'a été supprimé
	r := delete373(t, u, "0123456789abcdef", true)
	if r["ok"] == true {
		t.Fatalf("suppression acceptée sans compagnon : %v", r)
	}
	for _, l := range strings.Split(u.calls(), "\n")[from:] {
		for _, bad := range []string{"ARGV: stop ", "ARGV: rm ", "-delete", "rmdir"} {
			if strings.HasPrefix(l, "ARGV: ") && strings.Contains(l, bad) {
				t.Errorf("commande de suppression malgré le compagnon absent : %s", l)
			}
		}
	}
	if !strings.Contains(tree373(u), "cl-4f3724e9-cat-proj|") {
		t.Errorf("l'objet du projet a disparu : %s", tree373(u))
	}
	assertSafe373(t, strings.Split(u.calls(), "\n")[from:], "compagnon absent")
}

// nogit373 : git absent du compagnon (outils standard non installés) : PATH réduit sans git pour ses scripts + marqueur « tools-missing ».
func nogit373(t *testing.T, u *ut4) {
	t.Helper()
	bin := filepath.Join(u.dir, "nogitbin")
	_ = os.MkdirAll(bin, 0o755)
	for _, n := range strings.Fields("sh bash test head tee mktemp mv rm mkdir realpath find rmdir ls stat sha256sum cat sed grep date env printf chmod chown touch dirname basename tail wc sort tr cut readlink ln id sleep true false awk tar") {
		if p, err := exec.LookPath(n); err == nil {
			_ = os.Symlink(p, filepath.Join(bin, n))
		}
	}
	_ = os.MkdirAll(filepath.Join(u.dir, "marks"), 0o755)
	_ = os.WriteFile(filepath.Join(u.dir, "marks", "tools-missing"), []byte("tools-missing: git"), 0o644)
	_ = os.WriteFile(filepath.Join(u.dir, "nogit"), nil, 0o644)
	// le compagnon relit ses outils : état rafraîchi (comme la réconciliation périodique)
	if sp, err := core.NewIdentity(del373UID); err == nil {
		if bs, err := sp.LoadBackends(); err == nil && len(bs) > 0 {
			if e, ok := core.EngineOf(bs[0]); ok {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				e.RefreshCompanionState(ctx)
			}
		}
	}
}

func TestSuppression373GitAbsentDuCompagnonRefusSansCheminJAccepte(t *testing.T) {
	u, from := del373(t)
	nogit373(t, u)
	in := info373(t, u)
	if in["ok"] == true || in["token"] != nil && in["token"] != "" {
		t.Fatalf("git absent : {ok:false, msg} sans jeton attendu : %v", in)
	}
	if m := strings.ToLower(fmt.Sprint(in["msg"], in["error"])); !strings.Contains(m, "git") {
		t.Errorf("cause nommée (git) attendue : %v", in)
	}
	r := u.do(t, "alice", "projectDelete", map[string]any{"path": p4, "token": "0123456789abcdef", "deleteStorage": true, "acceptUnverified": true, "confirmName": "proj"})
	if r["ok"] == true {
		t.Fatalf("« j'accepte » ne doit pas contourner git absent : %v", r)
	}
	for _, l := range strings.Split(u.calls(), "\n")[from:] {
		for _, bad := range []string{"ARGV: stop ", "ARGV: rm ", "-delete", "rmdir"} {
			if strings.HasPrefix(l, "ARGV: ") && strings.Contains(l, bad) {
				t.Errorf("commande de suppression malgré git absent : %s", l)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(u.files, "README.md")); err != nil {
		t.Errorf("rien ne devait être supprimé : %v", err)
	}
}

// ── interruption et reprise ──────────────────────────────────────────────────────────────────────────

func TestSuppression373ExecInterrompuReprendSurLaTrace(t *testing.T) {
	u, from := del373(t)
	in := info373(t, u)
	_ = os.WriteFile(filepath.Join(u.dir, "failfind"), nil, 0o644) // le 1er `find -delete` du compagnon est tué au milieu
	r := delete373(t, u, in["token"].(string), true)
	if r["ok"] == true {
		t.Fatalf("suppression interrompue acceptée : %v", r)
	}
	if strings.Contains(tree373(u), "-cat-proj|") {
		t.Errorf("l'objet est supprimé AVANT le dossier : il ne doit plus exister : %s", tree373(u))
	}
	if _, err := os.Stat(u.files); err != nil {
		t.Fatalf("le dossier doit rester (suppression interrompue) : %v", err)
	}
	// la trace est gardée : le projet reste listé et propose encore « Supprimer » (relance sûre)
	if !listed373(t, u) {
		t.Errorf("le projet doit rester listé (trace) après l'échec sur le dossier")
	}
	in2 := info373(t, u)
	if in2["ok"] != true || in2["token"] == nil || in2["token"] == "" {
		t.Fatalf("relance : info attendue sur le dossier restant : %v", in2)
	}
	mark := len(strings.Split(u.calls(), "\n"))
	r2 := u.do(t, "alice", "projectDelete", map[string]any{"path": p4, "token": in2["token"], "deleteStorage": true, "acceptUnverified": true, "confirmName": "proj"})
	if r2["ok"] != true {
		t.Fatalf("reprise : %v", r2)
	}
	if _, err := os.Stat(u.files); err == nil {
		t.Error("le dossier doit être supprimé par la reprise")
	}
	for _, l := range strings.Split(u.calls(), "\n")[mark:] { // l'objet absent est sauté : plus aucun stop/rm du projet
		if strings.HasPrefix(l, "ARGV: stop cl-") || strings.HasPrefix(l, "ARGV: rm -f cl-") && !strings.Contains(l, del373Cmp) {
			t.Errorf("l'objet déjà supprimé ne doit pas être retraité : %s", l)
		}
	}
	assertSafe373(t, strings.Split(u.calls(), "\n")[from:], "reprise")
	if listed373(t, u) {
		t.Error("le projet est encore listé après la reprise")
	}
}

// ── verrou par projet ────────────────────────────────────────────────────────────────────────────────

func TestSuppression373VerrouFichiersTenuRefusNommeImmediat(t *testing.T) {
	u, from := del373(t)
	in := info373(t, u)
	unlock, err := core.TryLockProjectFiles(core.ProjectFileKey(del373UID, "d", "cat", "proj")) // une opération de fichiers du même projet est en cours
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(unlock) }
	defer release()
	t0 := time.Now()
	r := delete373(t, u, in["token"].(string), true)
	if d := time.Since(t0); d > 3*time.Second {
		t.Errorf("refus immédiat attendu (jamais d'attente) : %v", d)
	}
	if r["ok"] == true || !strings.Contains(strings.ToLower(fmt.Sprint(r["msg"])), "opération") {
		t.Fatalf("refus nommé « une opération sur les fichiers du projet est en cours » attendu : %v", r)
	}
	for _, l := range strings.Split(u.calls(), "\n")[from:] {
		for _, bad := range []string{"ARGV: stop ", "ARGV: rm ", "-delete"} {
			if strings.HasPrefix(l, "ARGV: ") && strings.Contains(l, bad) {
				t.Errorf("suppression lancée malgré le verrou : %s", l)
			}
		}
	}
	release() // libéré : la suppression passe (le jeton, lui, n'a pas été consommé par un refus de verrou — sinon nouvelle vérification)
	in = info373(t, u)
	if r := delete373(t, u, in["token"].(string), true); r["ok"] != true {
		t.Errorf("verrou libéré : suppression attendue : %v", r)
	}
}

// ── garde du chemin ──────────────────────────────────────────────────────────────────────────────────

// Un lien symbolique dans le projet n'est JAMAIS suivi : ce qu'il désigne (hors du projet) survit.
func TestSuppression373LienDansLeProjetNeSortPasDuDossier(t *testing.T) {
	u, _ := del373(t)
	outside := t.TempDir()
	canary := filepath.Join(outside, "canari.txt")
	if err := os.WriteFile(canary, []byte("ne jamais supprimer"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(u.files, "lien-vers-dehors")); err != nil {
		t.Fatal(err)
	}
	in := info373(t, u)
	if in["ok"] != true {
		t.Fatalf("info : %v", in)
	}
	r := delete373(t, u, in["token"].(string), true)
	if r["ok"] != true {
		t.Fatalf("suppression : %v", r)
	}
	if b, err := os.ReadFile(canary); err != nil || string(b) != "ne jamais supprimer" {
		t.Errorf("le compagnon a suivi un lien et supprimé hors du dossier du projet : %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("dossier désigné par le lien supprimé : %v", err)
	}
}

// Le dossier du projet lui-même est un lien (ou un de ses parents) : refus nommé, rien n'est supprimé, ni l'objet ni la cible du lien.
func TestSuppression373DossierDuProjetEstUnLienRefus(t *testing.T) {
	u, from := del373(t)
	in := info373(t, u)
	// le dossier du projet est remplacé par un lien vers un autre dossier, qui porte un canari
	target := t.TempDir()
	canary := filepath.Join(target, "canari.txt")
	_ = os.WriteFile(canary, []byte("ne jamais supprimer"), 0o644)
	moved := u.files + ".sauvegarde"
	if err := os.Rename(u.files, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, u.files); err != nil {
		t.Fatal(err)
	}
	r := delete373(t, u, in["token"].(string), true)
	if r["ok"] == true {
		t.Fatalf("suppression acceptée alors que le dossier du projet est un lien : %v", r)
	}
	if b, err := os.ReadFile(canary); err != nil || string(b) != "ne jamais supprimer" {
		t.Errorf("la cible du lien a été touchée : %v", err)
	}
	for _, l := range strings.Split(u.calls(), "\n")[from:] {
		if strings.HasPrefix(l, "ARGV: ") && strings.Contains(l, "-delete") {
			t.Errorf("find -delete lancé sur un lien : %s", l)
		}
	}
	if !strings.Contains(tree373(u), "cl-4f3724e9-cat-proj|") {
		t.Errorf("rien ne devait être supprimé (objet compris) : %s", tree373(u))
	}
}

// ── retrait de l'ancien mode « fichiers » (canaris de source) ────────────────────────────────────────

func TestRetraitModeFichiers373(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%s : %v", p, err)
		}
		return string(b)
	}
	for _, f := range []string{"userprojects.go", "web.go", "userparity275.go", "frontend/app.js", "frontend/settings.js"} {
		s := read(f)
		for _, bad := range []string{"filesOp", "FilesOp", "WithFilesAction", "ForceFilesAction", "FilesMode", "KeptEmpty", "dossier vidé, conservé"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s : « %s » devrait avoir disparu (mode fichiers retiré, #363-c)", f, bad)
			}
		}
	}
	core := []string{"../../core/projectdelete.go", "../../core/userctr.go", "../../core/userproject.go", "../../core/userrecreate.go", "../../core/userdiscover.go"}
	for _, f := range core {
		s := read(f)
		for _, bad := range []string{"KeptEmpty", "dossier vidé, conservé", "holdFilesSlot", "WaitFilesAction", "WithFilesAction"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s : « %s » devrait avoir disparu (#363-c)", f, bad)
			}
		}
	}
	for _, gone := range []string{"../../core/userfiles_action.go", "../../core/userfilesonly.go"} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s doit être supprimé avec le mode fichiers", gone)
		}
	}
}

// ── corrections de revue (M-B) : preuve de propriété à la reprise sur trace ──────────────────────────

func repriseRefusee373(t *testing.T, u *ut4, r map[string]any, canary string, from int) {
	t.Helper()
	if r["ok"] == true {
		t.Fatalf("reprise acceptée sans preuve de propriété : %v", r)
	}
	if m := strings.ToLower(fmt.Sprint(r["msg"])); !strings.Contains(m, "reprise impossible") || !strings.Contains(m, "pas celui du projet") {
		t.Errorf("refus nommé « reprise impossible : le dossier n'est pas celui du projet supprimé » attendu : %v", r)
	}
	if _, err := os.Stat(canary); err != nil {
		t.Errorf("le dossier d'un autre projet / utilisateur a été supprimé : %v", err)
	}
	for _, l := range strings.Split(u.calls(), "\n")[from:] {
		if strings.HasPrefix(l, "ARGV: ") && strings.Contains(l, "-delete") {
			t.Errorf("find -delete lancé malgré le refus : %s", l)
		}
	}
	if !listed373(t, u) {
		t.Error("la trace doit être conservée (relance ou « Purger » possibles)")
	}
}

// Volume partagé : le dossier de même nom a été remplacé par celui d'un AUTRE (identité différente de celle de la trace) entre l'interruption et la reprise.
func TestSuppression373RepriseDossierDunAutreRefuse(t *testing.T) {
	u, from := del373(t)
	in := info373(t, u)
	_ = os.WriteFile(filepath.Join(u.dir, "failfind"), nil, 0o644)
	if r := delete373(t, u, in["token"].(string), true); r["ok"] == true {
		t.Fatalf("suppression interrompue acceptée : %v", r)
	}
	if err := os.Rename(u.files, u.files+".ancien"); err != nil { // le dossier du projet disparaît, un autre (autre inode) prend sa place
		t.Fatal(err)
	}
	if err := os.Mkdir(u.files, 0o755); err != nil {
		t.Fatal(err)
	}
	canary := filepath.Join(u.files, "dossier-dun-autre.txt")
	_ = os.WriteFile(canary, []byte("ne jamais supprimer"), 0o644)
	in2 := info373(t, u)
	tok, _ := in2["token"].(string)
	mark := len(strings.Split(u.calls(), "\n"))
	r := u.do(t, "alice", "projectDelete", map[string]any{"path": p4, "token": tok, "deleteStorage": true, "acceptUnverified": true, "confirmName": "proj"})
	repriseRefusee373(t, u, r, canary, mark)
	_ = from
}

// Trace sans identité (objet disparu HORS du launcher, jamais de suppression commencée par lui) : aucun dossier n'est supprimé sur la seule foi d'une trace.
func TestSuppression373RepriseTraceSansIdentiteRefusee(t *testing.T) {
	u, _ := del373(t)
	in := info373(t, u)
	b, _ := os.ReadFile(u.state)
	var keep []string
	for _, l := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(l, "cl-") { // l'objet du projet est supprimé directement sur le backend
			keep = append(keep, l)
		}
	}
	_ = os.WriteFile(u.state, []byte(strings.Join(keep, "\n")), 0o644)
	canary := filepath.Join(u.files, "README.md")
	mark := len(strings.Split(u.calls(), "\n"))
	r := u.do(t, "alice", "projectDelete", map[string]any{"path": p4, "token": in["token"], "deleteStorage": true, "acceptUnverified": true, "confirmName": "proj"})
	repriseRefusee373(t, u, r, canary, mark)
}
