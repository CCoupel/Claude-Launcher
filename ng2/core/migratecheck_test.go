package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// LOT-1.5 (#300) — `migrate --check` : contrat v8 §8.1 / §8.2 / §8.4. Arbres FACTICES (t.TempDir) : aucun vrai projet, aucun vrai dossier de
// configuration. Seam uid : MigOptions.Owner. Les bloquants se discriminent par Msg (pas de code stable : API de dev-backend).

// mig : arbre factice. Root absolu canonique.
type mig struct {
	t    *testing.T
	root string
	cfg  string
}

func migStart(t *testing.T) *mig {
	t.Helper()
	r, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &mig{t: t, root: r, cfg: filepath.Join(r, ".config", "claude-launcher-ng2")}
}

func (m *mig) proj(cat, name string) string {
	m.t.Helper()
	d := filepath.Join(m.root, "PROJETS", cat, name)
	m.mkdir(filepath.Join(d, ".git"))
	return d
}

func (m *mig) mkdir(p string) {
	m.t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		m.t.Fatal(err)
	}
}

func (m *mig) write(p, content string, mode os.FileMode) {
	m.t.Helper()
	m.mkdir(filepath.Dir(p))
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		m.t.Fatal(err)
	}
}

// owned : tout est déjà en 2000:2000 (seam), sauf mention contraire.
func owned(uid, gid int) func(os.FileInfo) (int, int, bool) {
	return func(os.FileInfo) (int, int, bool) { return uid, gid, true }
}

func (m *mig) check(storages ...MigStorage) MigReport {
	m.t.Helper()
	return CheckMigration(MigOptions{Root: m.root, Config: m.cfg, Storages: storages, Owner: owned(MigrateUID, MigrateUID)})
}

func items(r MigReport, section, level string) []MigItem {
	var out []MigItem
	for _, it := range r.Items {
		if it.Section == section && (level == "" || it.Level == level) {
			out = append(out, it)
		}
	}
	return out
}

func hasMsg(its []MigItem, sub string) bool {
	for _, it := range its {
		if strings.Contains(it.Msg, sub) || strings.Contains(it.Action, sub) {
			return true
		}
	}
	return false
}

func hasProject(its []MigItem, label string) bool {
	for _, it := range its {
		if it.Project == label {
			return true
		}
	}
	return false
}

// Déplacements : projet de l'ancien espace admin → <racine>/local-admin/PROJETS/…, .claude → local-admin/.claude ; commande nommée, code 1.
func TestMigrationDeplacementsAdminPROD300(t *testing.T) {
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	m.mkdir(filepath.Join(m.root, ".claude"))
	r := m.check()
	mv := items(r, MigMoves, MigAction)
	if !hasProject(mv, "INFRA/alpha") || !hasMsg(mv, "mv "+d+" "+filepath.Join(m.root, "local-admin", "PROJETS", "INFRA", "alpha")) {
		t.Errorf("déplacement du projet absent ou sans commande : %+v", mv)
	}
	if !hasMsg(mv, "mv "+filepath.Join(m.root, ".claude")+" "+filepath.Join(m.root, "local-admin", ".claude")) {
		t.Errorf("déplacement de .claude absent : %+v", mv)
	}
	if len(items(r, MigBlockers, "")) != 0 || r.Exit != 1 {
		t.Errorf("exit = %d, bloquants = %+v (attendu 1, aucun)", r.Exit, items(r, MigBlockers, ""))
	}
}

// Déjà migré (rien dans <racine>/PROJETS ni <racine>/.claude) : aucun déplacement, aucun bloquant ; idempotent — deux relevés identiques.
func TestMigrationDejaMigreIdempotent300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "local-admin", "PROJETS", "INFRA", "alpha", ".git"))
	r1 := m.check()
	if len(items(r1, MigMoves, MigAction)) != 0 || len(items(r1, MigBlockers, "")) != 0 {
		t.Errorf("projet déjà migré : déplacement ou bloquant relevé : %+v", r1.Items)
	}
	if r2 := m.check(); string(r2.JSON()) != string(r1.JSON()) {
		t.Error("deux relevés successifs différents")
	}
}

// Contrat §8.1 : code 0 = « rien à faire ». Un arbre entièrement migré, configuration saine : code 0 (les infos ne sont pas des actions).
func TestMigrationRienAFaireCode0300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "local-admin", "PROJETS", "INFRA", "alpha", ".git"))
	if r := m.check(); r.Exit != 0 {
		t.Errorf("exit = %d, attendu 0 (rien à faire)\n%s", r.Exit, r.Text())
	}
}

// Bloquant : catégorie imbriquée (profondeur ≠ 2) — un projet sous <cat>/<sous>/<projet>.
func TestMigrationBloquantCategorieImbriquee300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "PROJETS", "CAT", "sous", "proj", ".git"))
	r := m.check()
	if b := items(r, MigBlockers, MigBlocker); !hasMsg(b, "catégorie imbriquée") && !hasMsg(b, "imbriqué") {
		t.Errorf("catégorie imbriquée non bloquante : %+v", r.Items)
	}
	if r.Exit != 2 {
		t.Errorf("exit = %d, attendu 2", r.Exit)
	}
}

// Bloquant : projet à la racine de PROJETS (profondeur 1).
func TestMigrationBloquantProfondeur1300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "PROJETS", "seul", ".git"))
	r := m.check()
	if b := items(r, MigBlockers, MigBlocker); !hasMsg(b, "profondeur 1") || r.Exit != 2 {
		t.Errorf("profondeur 1 : exit %d, %+v", r.Exit, r.Items)
	}
}

// Bloquant : segment hors userSegRE (espace, accent, trop long) ; un projet valide voisin reste relevé.
func TestMigrationBloquantNomHorsRegle300(t *testing.T) {
	m := migStart(t)
	for _, bad := range []string{"mon projet", "projeté", strings.Repeat("x", 64), "-tiret", ".point"} {
		m.mkdir(filepath.Join(m.root, "PROJETS", "CAT", bad, ".git"))
	}
	m.proj("CAT", "ok")
	r := m.check()
	b := items(r, MigBlockers, MigBlocker)
	for _, bad := range []string{"mon projet", "projeté", strings.Repeat("x", 64), "-tiret", ".point"} {
		if !hasProject(b, "CAT/"+bad) {
			t.Errorf("nom %q non bloquant : %+v", bad, b)
		}
	}
	if !hasMsg(b, "nom hors règle") || r.Exit != 2 {
		t.Errorf("message ou code : exit %d %+v", r.Exit, b)
	}
	if !hasProject(items(r, MigMoves, MigAction), "CAT/ok") {
		t.Error("le projet valide voisin n'est plus relevé")
	}
}

// Bloquant : deux projets dont les noms d'objet (CtrName / dnsSlug) coïncident.
func TestMigrationBloquantCollisionDnsSlug300(t *testing.T) {
	m := migStart(t)
	a, b := m.proj("cat.x", "p"), m.proj("cat_x", "p")
	m.assign(map[string]string{a: "lab", b: "lab"}) // objet v8 seulement pour un backend conteneur
	r := m.check()
	if bl := items(r, MigBlockers, MigBlocker); !hasMsg(bl, "collision") || r.Exit != 2 {
		t.Errorf("collision non bloquante : exit %d %+v", r.Exit, r.Items)
	}
}

// Bloquant : cible déjà existante (projet, puis .claude) — code 2, jamais de déplacement proposé pour ce projet.
func TestMigrationBloquantCibleExistante300(t *testing.T) {
	m := migStart(t)
	m.proj("INFRA", "alpha")
	m.mkdir(filepath.Join(m.root, "local-admin", "PROJETS", "INFRA", "alpha"))
	m.mkdir(filepath.Join(m.root, ".claude"))
	m.mkdir(filepath.Join(m.root, "local-admin", ".claude"))
	r := m.check()
	b := items(r, MigBlockers, MigBlocker)
	if !hasMsg(b, "cible déjà existante : "+filepath.Join(m.root, "local-admin", "PROJETS", "INFRA", "alpha")) ||
		!hasMsg(b, "cible déjà existante : "+filepath.Join(m.root, "local-admin", ".claude")) || r.Exit != 2 {
		t.Errorf("cibles existantes : exit %d %+v", r.Exit, b)
	}
	if hasProject(items(r, MigMoves, MigAction), "INFRA/alpha") {
		t.Error("déplacement proposé vers une cible qui existe")
	}
}

// Réparations : worktrees (dépôt avec worktrees ; dossier qui est lui-même un worktree), historique de claude à renommer.
func TestMigrationReparationsWorktreeEtHistorique300(t *testing.T) {
	m := migStart(t)
	wt := m.proj("INFRA", "avec-wt")
	m.mkdir(filepath.Join(wt, ".git", "worktrees", "feature"))
	lien := filepath.Join(m.root, "PROJETS", "INFRA", "est-wt")
	m.write(filepath.Join(lien, ".git"), "gitdir: /ancien/depot/.git/worktrees/x\n", 0o644)
	h := m.proj("INFRA", "hist")
	m.mkdir(filepath.Join(m.root, ".claude", "projects", claudeEncodePath(h)))
	r := m.check()
	rep := items(r, MigRepairs, MigAction)
	if !hasProject(rep, "INFRA/avec-wt") || !hasMsg(rep, "worktree") {
		t.Errorf("worktrees d'un dépôt non relevés : %+v", rep)
	}
	if !hasProject(rep, "INFRA/est-wt") {
		t.Errorf("dossier-worktree non relevé : %+v", rep)
	}
	if !hasProject(rep, "INFRA/hist") || !hasMsg(rep, "/space/PROJETS/INFRA/hist") {
		t.Errorf("historique à renommer non relevé (nouveau chemin /space/PROJETS/INFRA/hist) : %+v", rep)
	}
	for _, it := range rep {
		if it.Project == "INFRA/alpha" {
			t.Errorf("réparation relevée pour un projet sans worktree ni historique : %+v", it)
		}
	}
}

// Objets de l'ancien format : relevé HORS LIGNE (aucun moteur interrogé) — nom attendu CtrName(dossier) par projet, volumes jamais supprimés.
func TestMigrationObjetsAncienFormat300(t *testing.T) {
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	r := m.check()
	o := items(r, MigObjects, MigAction)
	if !hasProject(o, "INFRA/alpha") || !hasMsg(o, CtrName(d)) {
		t.Errorf("objet attendu %s non nommé : %+v", CtrName(d), o)
	}
	for _, it := range o {
		if !strings.Contains(it.Action, "jamais le PVC") {
			t.Errorf("l'action ne dit pas que le PVC est gardé : %+v", it)
		}
	}
}

// Utilisateurs 7.x : stockage déclaré → déplacements vers <stockage>/<identité>/PROJETS, avec leur propre arbre ; identité invalide = bloquant nommé.
func TestMigrationUtilisateurs7x300(t *testing.T) {
	m := migStart(t)
	st := filepath.Join(m.root, "stockage-u")
	m.mkdir(filepath.Join(st, "PROJETS", "perso", "app", ".git"))
	m.mkdir(filepath.Join(st, ".claude"))
	r := m.check(MigStorage{Identity: "github-1234", Path: st})
	mv := items(r, MigMoves, MigAction)
	if !hasMsg(mv, "mv "+filepath.Join(st, "PROJETS", "perso", "app")+" "+filepath.Join(st, "github-1234", "PROJETS", "perso", "app")) ||
		!hasMsg(mv, "mv "+filepath.Join(st, ".claude")+" "+filepath.Join(st, "github-1234", ".claude")) {
		t.Errorf("déplacements de l'utilisateur 7.x : %+v", mv)
	}
	bad := m.check(MigStorage{Identity: "../x", Path: st})
	if b := items(bad, MigBlockers, MigBlocker); !hasMsg(b, "stockage d'utilisateur invalide") || bad.Exit != 2 {
		t.Errorf("identité invalide : exit %d %+v", bad.Exit, b)
	}
}

// uid : fichiers hors 2000:2000 comptés (seam Owner), durée estimée, setuid/setgid, lien sortant relevé ET jamais suivi.
func TestMigrationUIDFichiersSetidEtLiensSortants300(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes setuid et liens : unix")
	}
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	m.write(filepath.Join(d, "a.txt"), "a", 0o644)
	m.write(filepath.Join(d, "b.txt"), "b", 0o644)
	m.write(filepath.Join(d, "suid"), "x", 0o755)
	if err := os.Chmod(filepath.Join(d, "suid"), 0o755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	dehors := t.TempDir()
	m.write(filepath.Join(dehors, "secret.txt"), "SECRET-DEHORS", 0o644)
	if err := os.Symlink(dehors, filepath.Join(d, "sortie")); err != nil {
		t.Fatal(err)
	}
	// propriétaire : « b.txt » seul est en 2000:2000, le reste en 1000:1000
	owner := func(fi os.FileInfo) (int, int, bool) {
		if fi.Name() == "b.txt" {
			return 2000, 2000, true
		}
		return 1000, 1000, true
	}
	r := CheckMigration(MigOptions{Root: m.root, Config: m.cfg, Owner: owner, FilesPerSecond: 2})
	var st *MigUIDStat
	for i := range r.UID {
		if r.UID[i].Target == "local-admin (PROJETS)" {
			st = &r.UID[i]
		}
	}
	if st == nil {
		t.Fatalf("cible uid de PROJETS absente : %+v", r.UID)
	}
	if st.SetID != 1 || st.NotOwned < 3 || st.Files < 5 || st.EstimateS < 1 {
		t.Errorf("uid = %+v (setid 1, ≥3 hors 2000, ≥5 fichiers, durée estimée ≥ 1 s à 2 fichiers/s)", *st)
	}
	if len(st.LinksOut) != 1 || !strings.Contains(st.LinksOut[0], "sortie") {
		t.Errorf("lien sortant : %v", st.LinksOut)
	}
	if hasMsg(items(r, MigUID, ""), "secret.txt") {
		t.Error("le lien sortant a été suivi (fichier du dehors relevé)")
	}
	if !hasMsg(items(r, MigUID, MigAction), "chown -R --no-dereference 2000:2000 "+filepath.Join(m.root, "local-admin")) {
		t.Errorf("action chown (Job ponctuel) absente : %+v", items(r, MigUID, ""))
	}
}

// uid : tout est déjà en 2000:2000 → aucune action chown.
func TestMigrationUIDDejaEn2000PasDeChown300(t *testing.T) {
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	m.write(filepath.Join(d, "f"), "x", 0o644)
	if r := m.check(); hasMsg(items(r, MigUID, MigAction), "chown") {
		t.Errorf("chown proposé alors que tout est en 2000:2000 : %+v", items(r, MigUID, ""))
	}
}

// Affectations : projects.json (<config>/projects.json) — un projet affecté à un backend conteneur est relevé « refusé tant que non recréé » ; « host » : rien.
func TestMigrationAffectationConteneurRelevee300(t *testing.T) {
	m := migStart(t)
	a, b := m.proj("INFRA", "alpha"), m.proj("INFRA", "beta")
	js, _ := json.Marshal(map[string]string{a: "lab", b: "host"})
	m.write(filepath.Join(m.cfg, "projects.json"), string(js), 0o644)
	r := m.check()
	as := items(r, MigAssignments, "")
	if !hasProject(as, "INFRA/alpha") || !hasMsg(as, "refusée par la v8 tant que le projet n'est pas recréé") || !hasMsg(as, "« lab »") {
		t.Errorf("affectation conteneur non relevée : %+v", as)
	}
	if hasProject(as, "INFRA/beta") {
		t.Errorf("affectation « host » relevée : %+v", as)
	}
	if !hasMsg(items(r, MigConfig, MigInfo), "projects.json : ignoré") {
		t.Errorf("projects.json non signalé comme ignoré : %+v", items(r, MigConfig, ""))
	}
}

// Configuration : backend nommé « host » de type docker = bloquant nommé ; volumes: → pvc: ; admins/<compte> → users/<identité>.
func TestMigrationConfigurationBackendsEtComptes300(t *testing.T) {
	m := migStart(t)
	m.write(filepath.Join(m.cfg, "backends.yaml"), "backends:\n  host: {type: docker}\n  lab:\n    type: k8s\n    volumes: {/a: pvc-a}\n", 0o644)
	m.mkdir(filepath.Join(m.cfg, "admins", "cyril"))
	r := m.check()
	c := items(r, MigConfig, "")
	if b := items(r, MigConfig, MigBlocker); !hasMsg(b, "le backend « host » est déclaré de type docker") || r.Exit != 2 {
		t.Errorf("backend host docker : exit %d %+v", r.Exit, c)
	}
	if !hasMsg(c, "backend « lab » : volumes:") || !hasMsg(c, "admins/<compte>/ devient") {
		t.Errorf("volumes→pvc / admins→users non relevés : %+v", c)
	}
	m2 := migStart(t)
	m2.write(filepath.Join(m2.cfg, "backends.yaml"), "backends:\n  host: {type: host}\n  d: {type: docker}\n", 0o644)
	if b := items(m2.check(), MigConfig, MigBlocker); len(b) != 0 {
		t.Errorf("backend « host » de type host refusé : %+v", b)
	}
}

// LECTURE SEULE (preuve) : empreinte de l'arbre (chemins, modes, tailles, dates, contenus) identique avant / après, y compris avec stockages et config.
func TestMigrationLectureSeuleEmpreinteIdentique300(t *testing.T) {
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	m.mkdir(filepath.Join(d, ".git", "worktrees", "w"))
	m.mkdir(filepath.Join(m.root, ".claude", "projects", claudeEncodePath(d)))
	m.write(filepath.Join(d, "f.txt"), "contenu", 0o644)
	m.write(filepath.Join(m.cfg, "projects.json"), `{}`, 0o644)
	m.write(filepath.Join(m.cfg, "backends.yaml"), "backends:\n  host: {type: docker}\n", 0o644)
	m.mkdir(filepath.Join(m.cfg, "admins", "x"))
	st := filepath.Join(m.root, "stockage")
	m.mkdir(filepath.Join(st, "PROJETS", "c", "p", ".git"))
	before := treePrint(t, m.root)
	_ = CheckMigration(MigOptions{Root: m.root, Config: m.cfg, Storages: []MigStorage{{Identity: "github-1", Path: st}}})
	_ = CheckMigration(MigOptions{Root: m.root}) // défaut de <config> : <root>/.config/claude-launcher-ng2
	if after := treePrint(t, m.root); after != before {
		t.Errorf("l'arbre a changé pendant le relevé :\n--- avant\n%s\n--- après\n%s", before, after)
	}
}

// Secrets : le relevé n'ouvre AUCUN settings*.json, env.yaml, config.conf ni .credentials.json ; leur contenu n'apparaît jamais dans les sorties,
// et rendus illisibles (000, hors root) le relevé est inchangé.
func TestMigrationNOuvreAucunSecret300(t *testing.T) {
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	secrets := []string{
		filepath.Join(d, ".claude", "settings.json"), filepath.Join(d, ".claude", "settings.local.json"),
		filepath.Join(d, ".claude-launcher", "env.yaml"), filepath.Join(m.cfg, "config.conf"),
		filepath.Join(m.root, ".claude", ".credentials.json"), filepath.Join(m.root, ".claude", "settings.json"),
	}
	for _, s := range secrets {
		m.write(s, "SECRET-"+filepath.Base(s)+" "+d+" prefer: lab\n", 0o644)
	}
	clair := m.check()
	for _, s := range secrets {
		if err := os.Chmod(s, 0); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, s := range secrets {
			_ = os.Chmod(s, 0o600)
		}
	})
	r := m.check()
	if string(r.JSON()) != string(clair.JSON()) {
		t.Error("le relevé dépend du contenu / des droits des fichiers secrets : ils ont été ouverts")
	}
	for _, out := range []string{r.Text(), string(r.JSON())} {
		if strings.Contains(out, "SECRET-") {
			t.Errorf("contenu d'un secret dans la sortie :\n%s", out)
		}
	}
	if !hasMsg(items(r, MigRepairs, MigInfo), "grep -rl") || !hasMsg(items(r, MigRepairs, MigInfo), "n'ouvre AUCUN") {
		t.Errorf("l'action manuelle fixe « grep -rl … » (sans lecture) manque : %+v", items(r, MigRepairs, ""))
	}
}

// Sorties : texte (sections, tags, commandes, code) et JSON (champs stables) — golden sur un arbre fixe, racine remplacée par <ROOT>.
func TestMigrationSortiesTexteEtJSONGolden300(t *testing.T) {
	m := migStart(t)
	m.proj("INFRA", "alpha")
	m.mkdir(filepath.Join(m.root, "PROJETS", "seul", ".git"))
	r := m.check()
	// chemins NATIFS dans le relevé (ce sont des commandes à exécuter sur la machine) : séparateurs normalisés pour comparer au golden (Windows)
	norm := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, "\\\\", "/"), "\\", "/"), strings.ReplaceAll(m.root, "\\", "/"), "<ROOT>")
	}
	txt := norm(r.Text())
	for _, want := range []string{
		"migrate --check — racine <ROOT>, configuration <ROOT>/.config/claude-launcher-ng2 (lecture seule)",
		"\n[bloquants]\n  BLOQUANT seul/ : profondeur 1",
		"\n[deplacements]\n  ACTION   INFRA/alpha : local-admin : projet à déplacer\n           → mv <ROOT>/PROJETS/INFRA/alpha <ROOT>/local-admin/PROJETS/INFRA/alpha\n",
		"\n[objets]\n",
		"code de sortie : 2 (0 rien à faire, 1 actions listées, 2 bloquant)\n",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("sortie texte sans %q :\n%s", want, txt)
		}
	}
	var doc struct {
		Root, Config string
		Items        []map[string]any
		UID          []map[string]any
		Exit         int
	}
	if err := json.Unmarshal([]byte(norm(string(r.JSON()))), &doc); err != nil {
		t.Fatalf("JSON invalide : %v", err)
	}
	if doc.Root != "<ROOT>" || doc.Exit != 2 || len(doc.Items) == 0 {
		t.Errorf("JSON : %+v", doc)
	}
	for _, it := range doc.Items {
		for _, k := range []string{"section", "level", "msg"} {
			if _, ok := it[k]; !ok {
				t.Errorf("champ %q absent : %v", k, it)
			}
		}
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(r.JSON(), &raw)
	for _, k := range []string{"root", "config", "items", "uid", "exit"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("clé JSON %q absente (items/uid ne doivent jamais être null)", k)
		}
	}
	if string(raw["items"]) == "null" || string(raw["uid"]) == "null" {
		t.Error("items / uid null au lieu de []")
	}
}

// Racine relative : refus bloquant nommé (code 2), rien n'est parcouru.
func TestMigrationRacineRelativeRefusee300(t *testing.T) {
	r := CheckMigration(MigOptions{Root: "relatif/racine"})
	if r.Exit != 2 || !hasMsg(items(r, MigBlockers, MigBlocker), "un chemin absolu est attendu") {
		t.Errorf("racine relative : exit %d %+v", r.Exit, r.Items)
	}
}

// treePrint : empreinte déterministe d'un arbre (sans suivre les liens) — chemin, mode, taille, date, hash du contenu.
func treePrint(t *testing.T, root string) string {
	t.Helper()
	var lines []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			lines = append(lines, p+" ERR")
			return nil
		}
		fi, _ := d.Info()
		h := ""
		if fi.Mode().IsRegular() {
			if b, rerr := os.ReadFile(p); rerr == nil {
				s := sha256.Sum256(b)
				h = hex.EncodeToString(s[:6])
			}
		}
		// dates des seuls fichiers réguliers : NTFS rafraîchit la date d'un DOSSIER à sa simple lecture (aucune écriture)
		mt := int64(0)
		if fi.Mode().IsRegular() {
			mt = fi.ModTime().UnixNano()
		}
		size := fi.Size()
		if fi.IsDir() {
			size = 0
		}
		lines = append(lines, fmt.Sprintf("%s %v %d %d %s", p, fi.Mode(), size, mt, h))
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func (m *mig) assign(by map[string]string) {
	m.t.Helper()
	js, _ := json.Marshal(by)
	m.write(filepath.Join(m.cfg, "projects.json"), string(js), 0o644)
}

// Revue LOT-1.5 — M1 : racine absente ou non-dossier = BLOQUANT (code 2), jamais « rien à faire » (faute de frappe, MooseFS non monté).
func TestMigrationRacineAbsenteOuFichierBloquante300(t *testing.T) {
	base := t.TempDir()
	fichier := filepath.Join(base, "fichier")
	if err := os.WriteFile(fichier, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, root := range map[string]string{"absente": filepath.Join(base, "inexistante"), "fichier": fichier} {
		r := CheckMigration(MigOptions{Root: root, Owner: owned(MigrateUID, MigrateUID)})
		if r.Exit != 2 || !hasMsg(items(r, MigBlockers, MigBlocker), "introuvable ou illisible") {
			t.Errorf("racine %s : exit %d, bloquants %+v (attendu 2, « introuvable ou illisible » : la racine elle-même, pas « mauvaise racine »)", name, r.Exit, items(r, MigBlockers, ""))
		}
	}
}

// M1 : un --storage inexistant est bloquant (le stockage d'un utilisateur 7.x oublié ne doit pas passer pour « déjà migré »).
func TestMigrationStorageAbsentBloquant300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "local-admin", "PROJETS", "INFRA", "alpha", ".git")) // l'admin est migré : seul le stockage manque
	r := m.check(MigStorage{Identity: "github-77", Path: filepath.Join(m.root, "stockage-absent")})
	if r.Exit != 2 || !hasMsg(items(r, MigBlockers, MigBlocker), "github-77") || !hasMsg(items(r, MigBlockers, MigBlocker), "introuvable ou illisible") {
		t.Errorf("stockage absent : exit %d %+v", r.Exit, r.Items)
	}
}

// M1 : « déjà migré » exige le marqueur positif <racine>/local-admin ; une racine EXISTANTE mais vide (rien, pas de local-admin) n'est pas « rien à faire ».
func TestMigrationRacineVideSansLocalAdminPasZero300(t *testing.T) {
	m := migStart(t)
	r := m.check()
	if r.Exit == 0 {
		t.Errorf("racine vide sans local-admin : exit 0 (migration non prouvée)\n%s", r.Text())
	}
	if !hasMsg(r.Items, "local-admin") {
		t.Errorf("le relevé ne nomme pas le marqueur manquant local-admin : %+v", r.Items)
	}
}

// Mineur : un lien symbolique (projet ou catégorie) dans PROJETS est nommé en bloquant « à traiter à la main », jamais ignoré ni suivi.
func TestMigrationLienDansProjetsNomme300(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("liens : unix")
	}
	m := migStart(t)
	m.proj("CAT", "ok")
	dehors := t.TempDir()
	m.mkdir(filepath.Join(dehors, ".git"))
	if err := os.Symlink(dehors, filepath.Join(m.root, "PROJETS", "CAT", "lnk")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dehors, filepath.Join(m.root, "PROJETS", "CATLNK")); err != nil {
		t.Fatal(err)
	}
	r := m.check()
	b := items(r, MigBlockers, MigBlocker)
	if !hasProject(b, "CAT/lnk") || !hasProject(b, "CATLNK") || !hasMsg(b, "lien") || r.Exit != 2 {
		t.Errorf("liens de PROJETS non nommés : exit %d %+v", r.Exit, b)
	}
	if hasProject(items(r, MigMoves, MigAction), "CAT/lnk") {
		t.Error("déplacement proposé pour un lien")
	}
}

// Mineur : un dépôt vendu SOUS un projet (vendor/x/.git) ne fait ni un projet imbriqué ni un bloquant ; le projet reste relevé seul.
func TestMigrationDepotVenduSousUnProjetIgnore300(t *testing.T) {
	m := migStart(t)
	d := m.proj("CAT", "app")
	m.mkdir(filepath.Join(d, "vendor", "lib", ".git"))
	r := m.check()
	if len(items(r, MigBlockers, "")) != 0 {
		t.Errorf("dépôt vendu pris pour un bloquant : %+v", items(r, MigBlockers, ""))
	}
	n := 0
	for _, it := range items(r, MigMoves, MigAction) {
		if it.Project != "" {
			n++
			if it.Project != "CAT/app" {
				t.Errorf("projet inattendu : %+v", it)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d projet(s) à déplacer, attendu 1", n)
	}
}

// Mineur : la collision est celle du nom d'objet v8 (UserObjName, catégorie tronquée à 20, projet à 30) : deux projets d'un backend conteneur dont les noms
// ne diffèrent qu'APRÈS les troncatures entrent en collision.
func TestMigrationCollisionApresTroncature300(t *testing.T) {
	long20 := strings.Repeat("c", 20)
	long30 := strings.Repeat("p", 30)
	for name, c := range map[string][2][2]string{
		"projet > 30":    {{"cat", long30 + "1"}, {"cat", long30 + "2"}},
		"catégorie > 20": {{long20 + "1", "p"}, {long20 + "2", "p"}},
	} {
		m := migStart(t)
		a, b := m.proj(c[0][0], c[0][1]), m.proj(c[1][0], c[1][1])
		m.assign(map[string]string{a: "lab", b: "lab"})
		r := m.check()
		if bl := items(r, MigBlockers, MigBlocker); !hasMsg(bl, "collision") || r.Exit != 2 {
			t.Errorf("%s : collision d'objet v8 non relevée : exit %d %+v", name, r.Exit, r.Items)
		}
	}
}

// Mineur : projets du backend « host » (aucune affectation) : aucun objet n'est créé en v8 → pas de collision, pas de faux bloquant.
func TestMigrationHostSansCollision300(t *testing.T) {
	m := migStart(t)
	m.proj("cat.x", "p")
	m.proj("cat_x", "p")
	m.mkdir(filepath.Join(m.root, "local-admin"))
	r := m.check()
	if bl := items(r, MigBlockers, ""); len(bl) != 0 || r.Exit == 2 {
		t.Errorf("faux bloquant de collision pour des projets host : exit %d %+v", r.Exit, bl)
	}
}

// Mineur Windows / propriétaire non lisible : seam Owner ok=false → info explicite « non vérifiables », jamais « 0 fichier hors 2000 » silencieux ni action chown.
func TestMigrationProprietairesNonVerifiablesInfo300(t *testing.T) {
	m := migStart(t)
	d := m.proj("INFRA", "alpha")
	m.write(filepath.Join(d, "f"), "x", 0o644)
	r := CheckMigration(MigOptions{Root: m.root, Config: m.cfg, Owner: func(os.FileInfo) (int, int, bool) { return 0, 0, false }})
	if !hasMsg(items(r, MigUID, MigInfo), "non vérifiable") {
		t.Errorf("info « propriétaires non vérifiables » absente : %+v", items(r, MigUID, ""))
	}
	if hasMsg(items(r, MigUID, MigAction), "chown") {
		t.Errorf("chown proposé sans propriétaire connu : %+v", items(r, MigUID, MigAction))
	}
}

// Mineur (revue) : vendor/ et node_modules/ sont ignorés dans l'exploration des projets imbriqués ; un vrai dépôt imbriqué (src/lib/.git) reste bloquant.
func TestMigrationVendorEtNodeModulesIgnoresSousDossierSansGit300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "PROJETS", "CAT", "avec-vendor", "vendor", "lib", ".git"))
	m.mkdir(filepath.Join(m.root, "PROJETS", "CAT", "avec-vendor", "node_modules", "x", ".git"))
	r := m.check()
	if bl := items(r, MigBlockers, MigBlocker); len(bl) != 0 {
		t.Errorf("vendor/ node_modules/ pris pour des projets imbriqués : %+v", bl)
	}
	m2 := migStart(t)
	m2.mkdir(filepath.Join(m2.root, "PROJETS", "CAT", "vraiment", "src", "lib", ".git"))
	if r2 := m2.check(); r2.Exit != 2 || !hasProject(items(r2, MigBlockers, MigBlocker), "CAT/vraiment") {
		t.Errorf("dépôt imbriqué réel non bloquant : exit %d %+v", r2.Exit, r2.Items)
	}
}

// Mineur (revue) : l'exploration sous un dossier de profondeur 2 sans .git est BORNÉE ; au-delà de la borne le relevé le dit (info), il ne s'enfonce pas.
func TestMigrationExplorationBorneeLeDit300(t *testing.T) {
	m := migStart(t)
	deep := filepath.Join(m.root, "PROJETS", "CAT", "profond")
	for i := 0; i < 8; i++ {
		deep = filepath.Join(deep, fmt.Sprintf("n%d", i))
	}
	m.mkdir(filepath.Join(deep, ".git"))
	r := m.check()
	if !hasMsg(items(r, MigBlockers, MigInfo), "exploration bornée") {
		t.Errorf("borne d'exploration non signalée : %+v", r.Items)
	}
}

// Revue (régression de collision) : un stockage d'UTILISATEUR 7.x est toujours à objets conteneur (aucune affectation n'existe pour lui) :
// A_b/p et a-b/p (même nom d'objet v8) sont une collision BLOQUANTE même sans entrée projects.json.
func TestMigrationCollisionStockageUtilisateurSansAffectation300(t *testing.T) {
	m := migStart(t)
	m.mkdir(filepath.Join(m.root, "local-admin"))
	st := filepath.Join(m.root, "stockage-u")
	m.mkdir(filepath.Join(st, "PROJETS", "A_b", "p", ".git"))
	m.mkdir(filepath.Join(st, "PROJETS", "a-b", "p", ".git"))
	if CtrName(filepath.Join(st, "PROJETS", "A_b", "p")) != CtrName(filepath.Join(st, "PROJETS", "a-b", "p")) {
		t.Fatal("préconditions : les deux projets doivent avoir le même nom d'objet")
	}
	r := m.check(MigStorage{Identity: "github-42", Path: st})
	if b := items(r, MigBlockers, MigBlocker); !hasMsg(b, "collision") || r.Exit != 2 {
		t.Errorf("collision d'un stockage utilisateur non relevée : exit %d %+v", r.Exit, r.Items)
	}
}

// Admin (local-admin) : host sans affectation = pas de collision ; affecté à un backend conteneur = collision ; affectation à un backend INCONNU
// (nom absent de backends.yaml) = contrôlée comme un conteneur (jamais présumée « host »).
func TestMigrationCollisionAdminSelonAffectation300(t *testing.T) {
	m := migStart(t)
	a, b := m.proj("cat.x", "p"), m.proj("cat_x", "p")
	if r := m.check(); hasMsg(items(r, MigBlockers, MigBlocker), "collision") {
		t.Errorf("host sans affectation : faux bloquant %+v", items(r, MigBlockers, ""))
	}
	m.assign(map[string]string{a: "lab", b: "lab"})
	if r := m.check(); !hasMsg(items(r, MigBlockers, MigBlocker), "collision") || r.Exit != 2 {
		t.Errorf("conteneur affecté : collision non relevée : exit %d", r.Exit)
	}
	m.assign(map[string]string{a: "backend-qui-n-existe-pas", b: "backend-qui-n-existe-pas"})
	if r := m.check(); !hasMsg(items(r, MigBlockers, MigBlocker), "collision") || r.Exit != 2 {
		t.Errorf("affectation à un backend inconnu non contrôlée : exit %d", r.Exit)
	}
	m.assign(map[string]string{a: "host", b: "host"}) // « host » explicite : pas d'objet
	if r := m.check(); hasMsg(items(r, MigBlockers, MigBlocker), "collision") {
		t.Errorf("« host » explicite : faux bloquant %+v", items(r, MigBlockers, ""))
	}
}
