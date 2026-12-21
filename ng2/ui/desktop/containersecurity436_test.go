package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #436 — méthodes R1 containerSecurityGet / SetDefault / SetIdentity (contracts/container-security.md §9, §11, desktop-dispatch.md v8.2.4).
// Mode serveur (proxy) : admin Helm « boss », utilisateur Helm « bob », comptes du registre.

const (
	csBuildahJSON = `{"caps":["FSETID","KILL","MKNOD","NET_BIND_SERVICE","SETFCAP","SETPCAP","SYS_ADMIN","SYS_CHROOT"],"seccomp":"Unconfined","apparmor":"Unconfined"}`
	csBaseJSON    = `{"caps":[],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}`
)

func csStrs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func csGet(t *testing.T, s *s261web, user string) map[string]any {
	t.Helper()
	return s.ok(user, "containerSecurityGet", `{}`)
}

// R1 : un utilisateur sans la capacité « server » est refusé (refus audité), rien n'est écrit ; l'admin lit le défaut, la liste blanche et les préréglages.
func TestCS436MethodesR1(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	for m, a := range map[string]string{
		"containerSecurityGet":         `{}`,
		"containerSecuritySetDefault":  `{"profile":` + csBuildahJSON + `,"rev":0}`,
		"containerSecuritySetIdentity": `{"id":"github-1","profile":` + csBuildahJSON + `,"rev":0}`,
	} {
		r, body := s.call("bob", m, a)
		if r != nil && r["ok"] == true {
			t.Errorf("%s : accepté pour un utilisateur : %.200s", m, body)
		}
		if strings.Contains(body, "SYS_ADMIN") && m == "containerSecurityGet" {
			t.Errorf("%s : la réponse d'un refus divulgue le profil : %.200s", m, body)
		}
	}
	if _, err := os.Stat(core.ContainerSecurityPath()); err == nil {
		t.Error("un refus R1 a écrit le fichier container-security.json")
	}
	found := map[string]bool{}
	for _, l := range s.auditRows() {
		if l["user"] == "bob" && l["ok"] == false {
			found[l["method"].(string)] = true
		}
	}
	for _, m := range []string{"containerSecurityGet", "containerSecuritySetDefault", "containerSecuritySetIdentity"} {
		if !found[m] {
			t.Errorf("refus de %s absent du journal d'audit", m)
		}
	}
}

func TestCS436GetPourLAdmin(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	r := csGet(t, s, "boss")
	if r["mode"] != "server" || r["rev"] != float64(0) {
		t.Errorf("mode/rev : %v %v", r["mode"], r["rev"])
	}
	al := r["allowed"].(map[string]any)
	want := []string{"FSETID", "KILL", "MKNOD", "NET_ADMIN", "NET_BIND_SERVICE", "NET_RAW", "SETFCAP", "SETPCAP", "SYS_ADMIN", "SYS_CHROOT"}
	got := csStrs(al["caps"])
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("allowed.caps = %v, attendu les 10 : %v", got, want)
	}
	if !reflect.DeepEqual(csStrs(al["seccomp"]), []string{"RuntimeDefault", "Unconfined"}) && !reflect.DeepEqual(csStrs(al["seccomp"]), []string{"Unconfined", "RuntimeDefault"}) {
		t.Errorf("allowed.seccomp = %v", al["seccomp"])
	}
	if len(csStrs(r["base"].(map[string]any)["caps"])) != 5 {
		t.Errorf("base.caps = %v (les cinq du bootstrap)", r["base"])
	}
	ids := map[string]string{}
	for _, p := range r["presets"].([]any) {
		pm := p.(map[string]any)
		ids[pm["id"].(string)], _ = pm["psa"].(string)
	}
	if ids["base"] != "baseline" || ids["buildah"] != "privileged" || len(ids) != 2 {
		t.Errorf("préréglages : %v", ids)
	}
	def := r["default"].(map[string]any)
	if len(csStrs(def["caps"])) != 0 || def["seccomp"] != "RuntimeDefault" || r["defaultPSA"] != "baseline" {
		t.Errorf("défaut initial : %v / %v", def, r["defaultPSA"])
	}
	if ov, _ := r["overrides"].([]any); len(ov) != 0 {
		t.Errorf("surcharges initiales : %v", ov)
	}
	// aucun signalement de projets en marche (P2)
	b, _ := json.Marshal(r)
	for _, bad := range []string{`"running"`, `"runningPartial"`, `"applied"`} {
		if strings.Contains(string(b), bad) {
			t.Errorf("la réponse contient %s (P2 : aucun signalement)", bad)
		}
	}
}

func TestCS436SetDefaultEtRefus(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	r := s.ok("boss", "containerSecuritySetDefault", `{"profile":`+csBuildahJSON+`,"rev":0}`)
	if r["rev"] != float64(1) || r["defaultPSA"] != "privileged" {
		t.Errorf("pose du défaut : %v", r)
	}
	g := csGet(t, s, "boss")
	if len(csStrs(g["default"].(map[string]any)["caps"])) != 8 || g["defaultPSA"] != "privileged" {
		t.Errorf("relecture : %v", g["default"])
	}
	// effet immédiat dans le modèle effectif de l'identité (le constructeur lit le fichier)
	if got := core.EffectiveSecurity("github-123456"); len(got.Caps) != 8 {
		t.Errorf("profil effectif d'un compte sans surcharge : %v", got)
	}
	// refus nommés : code invalid avec le champ, rien n'est écrit
	for name, prof := range map[string]string{
		"hors liste":    `{"caps":["SYS_PTRACE"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}`,
		"ALL":           `{"caps":["ALL"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}`,
		"minuscules":    `{"caps":["sys_admin"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}`,
		"CAP_":          `{"caps":["CAP_KILL"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}`,
		"doublon":       `{"caps":["KILL","KILL"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}`,
		"seccomp":       `{"caps":[],"seccomp":"Localhost","apparmor":"RuntimeDefault"}`,
		"apparmor":      `{"caps":[],"seccomp":"RuntimeDefault","apparmor":"localhost/x"}`,
		"privileged":    `{"caps":[],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault","privileged":true}`,
		"clé add":       `{"add":["SYS_ADMIN"]}`,
		"profil absent": `null`,
	} {
		rr, body := s.call("boss", "containerSecuritySetDefault", `{"profile":`+prof+`,"rev":1}`)
		if rr == nil || rr["ok"] == true || rr["code"] != "invalid" {
			t.Errorf("%s : %.200s (code invalid attendu)", name, body)
		}
		if name != "profil absent" && name != "clé add" && name != "privileged" && rr != nil && rr["field"] == nil {
			t.Errorf("%s : le refus ne nomme pas le champ : %.200s", name, body)
		}
	}
	if g := csGet(t, s, "boss"); g["rev"] != float64(1) || len(csStrs(g["default"].(map[string]any)["caps"])) != 8 {
		t.Errorf("un refus a modifié le profil : %v", g["default"])
	}
	// rev périmé : conflict
	if got := s.code("boss", "containerSecuritySetDefault", `{"profile":`+csBaseJSON+`,"rev":0}`); got != "conflict" {
		t.Errorf("rev périmé : %q", got)
	}
	// une écriture sans changement ne réécrit rien et ne journalise rien
	n := len(csAuditRows(s, "containersecurity.default"))
	r = s.ok("boss", "containerSecuritySetDefault", `{"profile":`+csBuildahJSON+`,"rev":1}`)
	if r["rev"] != float64(1) || len(csAuditRows(s, "containersecurity.default")) != n {
		t.Errorf("écriture sans changement : rev %v, audit %d → %d", r["rev"], n, len(csAuditRows(s, "containersecurity.default")))
	}
}

func csAuditRows(s *s261web, method string) []string {
	var out []string
	for _, l := range s.auditRows() {
		if l["method"] == method {
			b, _ := json.Marshal(l)
			out = append(out, string(b))
		}
	}
	return out
}

// Surcharge (P3, union) : Override.effective, psa, retrait par null et par surcharge vide, comptes inconnu / rejeté / révoqué, comptes Helm.
func TestCS436SetIdentityUnion(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	alice := s.active("alice", core.RoleUser)
	s.ok("boss", "containerSecuritySetDefault", `{"profile":{"caps":["SYS_CHROOT"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"},"rev":0}`)
	r := s.ok("boss", "containerSecuritySetIdentity", `{"id":"`+alice+`","profile":{"caps":["SYS_ADMIN"],"seccomp":"Unconfined","apparmor":"RuntimeDefault"},"rev":1}`)
	ov, _ := r["override"].(map[string]any)
	if ov == nil || r["rev"] != float64(2) {
		t.Fatalf("surcharge : %v", r)
	}
	eff := ov["effective"].(map[string]any)
	got := csStrs(eff["caps"])
	sort.Strings(got)
	if !reflect.DeepEqual(got, []string{"SYS_ADMIN", "SYS_CHROOT"}) || eff["seccomp"] != "Unconfined" || eff["apparmor"] != "RuntimeDefault" || ov["psa"] != "privileged" {
		t.Errorf("effectif = %v psa=%v (union du défaut et de la surcharge, §4)", eff, ov["psa"])
	}
	if pc := csStrs(ov["profile"].(map[string]any)["caps"]); !reflect.DeepEqual(pc, []string{"SYS_ADMIN"}) {
		t.Errorf("profile = surcharge stockée telle que posée : %v", pc)
	}
	// seul le compte concerné est listé ; le profil effectif suit dans le constructeur
	g := csGet(t, s, "boss")
	if l := g["overrides"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != alice {
		t.Errorf("overrides : %v", g["overrides"])
	}
	if p := core.EffectiveSecurity(alice); len(p.Caps) != 2 || p.Seccomp != "Unconfined" {
		t.Errorf("effectif côté constructeur : %v", p)
	}
	// aucune clé « running » (P2)
	if b, _ := json.Marshal(r); strings.Contains(string(b), "running") {
		t.Errorf("clé running dans la réponse : %s", b)
	}
	// null et surcharge vide : le compte suit le défaut, entrée retirée
	for _, p := range []string{`null`, csBaseJSON} {
		rev := csGet(t, s, "boss")["rev"].(float64)
		s.ok("boss", "containerSecuritySetIdentity", `{"id":"`+alice+`","profile":{"caps":["KILL"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"},"rev":`+jsonNum(rev)+`}`)
		rev++
		r = s.ok("boss", "containerSecuritySetIdentity", `{"id":"`+alice+`","profile":`+p+`,"rev":`+jsonNum(rev)+`}`)
		if _, has := r["override"]; has && r["override"] != nil {
			t.Errorf("retrait (%s) : override encore rendu : %v", p, r["override"])
		}
		if l := csGet(t, s, "boss")["overrides"].([]any); len(l) != 0 {
			t.Errorf("retrait (%s) : overrides = %v", p, l)
		}
	}
	// comptes : inconnu, rejeté, révoqué → unknown ; invalide → invalid ; Helm et soi-même admis
	rev := jsonNum(csGet(t, s, "boss")["rev"].(float64))
	if got := s.code("boss", "containerSecuritySetIdentity", `{"id":"github-424242","profile":`+csBuildahJSON+`,"rev":`+rev+`}`); got != "unknown" {
		t.Errorf("compte inconnu : %q", got)
	}
	carol := s.pending("carol")
	if _, err := s.reg.DecideRequest("local-admin", carol, false, "", nil, "non"); err != nil {
		t.Fatal(err)
	}
	dave := s.active("dave", core.RoleUser)
	s.reg.Revoke("local-admin", dave, "")
	for name, id := range map[string]string{"rejeté": carol, "révoqué": dave} {
		if got := s.code("boss", "containerSecuritySetIdentity", `{"id":"`+id+`","profile":`+csBuildahJSON+`,"rev":`+rev+`}`); got != "unknown" {
			t.Errorf("compte %s : %q", name, got)
		}
	}
	if got := s.code("boss", "containerSecuritySetIdentity", `{"id":"../x","profile":`+csBuildahJSON+`,"rev":`+rev+`}`); got != "invalid" {
		t.Errorf("id invalide : %q", got)
	}
	if got := s.code("boss", "containerSecuritySetIdentity", `{"id":"`+alice+`","profile":{"caps":["ALL"]},"rev":`+rev+`}`); got != "invalid" {
		t.Errorf("profil invalide : %q", got)
	}
	for _, id := range []string{s.uid("bob"), s.uid("boss")} { // compte Helm et soi-même (comme les limites)
		rev := jsonNum(csGet(t, s, "boss")["rev"].(float64))
		if r := s.ok("boss", "containerSecuritySetIdentity", `{"id":"`+id+`","profile":`+csBuildahJSON+`,"rev":`+rev+`}`); r["ok"] != true {
			t.Errorf("compte %s : %v", id, r)
		}
	}
}

func jsonNum(f float64) string { b, _ := json.Marshal(f); return string(b) }

// Audit (§11) : containersecurity.default et .identity, avant → après (formes canoniques), auteur, cible, rev ; jamais agrégé.
func TestCS436Audit(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	alice := s.active("alice", core.RoleUser)
	s.ok("boss", "containerSecuritySetDefault", `{"profile":`+csBuildahJSON+`,"rev":0}`)
	s.ok("boss", "containerSecuritySetIdentity", `{"id":"`+alice+`","profile":{"caps":["KILL"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"},"rev":1}`)
	d := csAuditRows(s, "containersecurity.default")
	if len(d) != 1 || !strings.Contains(d[0], "caps=;seccomp=RuntimeDefault;apparmor=RuntimeDefault") ||
		!strings.Contains(d[0], "caps=FSETID,KILL,MKNOD,NET_BIND_SERVICE,SETFCAP,SETPCAP,SYS_ADMIN,SYS_CHROOT;seccomp=Unconfined;apparmor=Unconfined") || !strings.Contains(d[0], "boss") {
		t.Errorf("audit containersecurity.default : %v", d)
	}
	i := csAuditRows(s, "containersecurity.identity")
	if len(i) != 1 || !strings.Contains(i[0], alice) || !strings.Contains(i[0], "default") || !strings.Contains(i[0], "caps=KILL;seccomp=RuntimeDefault;apparmor=RuntimeDefault") {
		t.Errorf("audit containersecurity.identity : %v", i)
	}
	// ligne d'intention + ligne de résultat de la méthode, puis la ligne containersecurity.* (jamais agrégées)
	n := 0
	for _, l := range s.auditRows() {
		if l["method"] == "containerSecuritySetDefault" {
			n++
		}
	}
	if n < 1 {
		t.Error("ligne d'intention/résultat de containerSecuritySetDefault absente")
	}
}

// Interface (settings.js RÉEL sous node, testdata/cs436_ui.js) : colonne « Conteneurs », bandeau du défaut, éditeurs (union, droits acquis, « Suivre le défaut »), confirmation sans liste de projets, ligne Exécution statique.
func TestClientDroitsConteneurs436(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "cs436_ui.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// projectSettings d'un projet d'identité : containerSecurity = profil EFFECTIF en lecture seule (§8) ; aucun argument de projectApply ne le modifie ; aucun champ « appliqué / à appliquer » (P2).
func TestCS436ProjectSettingsProfilEffectif(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	core.ResetContainerSecurityForTest()
	t.Cleanup(core.ResetContainerSecurityForTest)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	cs, _ := ps["containerSecurity"].(map[string]any)
	if cs == nil || cs["preset"] != "base" || cs["psa"] != "baseline" || cs["seccomp"] != "RuntimeDefault" || len(csStrs(cs["caps"])) != 0 {
		t.Fatalf("sans fichier : containerSecurity = %v (base attendu)", ps["containerSecurity"])
	}
	b := core.SecPresets()[1].Profile
	if _, err := core.SetContainerSecurityDefault(b, 0, "local-admin"); err != nil {
		t.Fatal(err)
	}
	ps = u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	cs, _ = ps["containerSecurity"].(map[string]any)
	if cs == nil || cs["preset"] != "buildah" || cs["psa"] != "privileged" || cs["seccomp"] != "Unconfined" || cs["apparmor"] != "Unconfined" || len(csStrs(cs["caps"])) != 8 {
		t.Fatalf("avec le préréglage buildah : containerSecurity = %v", ps["containerSecurity"])
	}
	for _, bad := range []string{`"applied"`, `"pending"`, `"toApply"`, `"running"`} {
		raw, _ := json.Marshal(cs)
		if strings.Contains(string(raw), bad) {
			t.Errorf("containerSecurity contient %s (P2 : aucun signalement)", bad)
		}
	}
	// profil personnalisé reconnu « custom »
	if _, err := core.SetContainerSecurityDefault(core.SecProfile{Caps: []string{"KILL"}}, 1, "local-admin"); err != nil {
		t.Fatal(err)
	}
	if cs, _ = u.do(t, "alice", "projectSettings", map[string]any{"path": p4})["containerSecurity"].(map[string]any); cs == nil || cs["preset"] != "custom" || cs["psa"] != "baseline" {
		t.Errorf("profil personnalisé : %v", cs)
	}
	// jamais modifiable par l'utilisateur : une clé containerSecurity dans projectApply est refusée / sans effet
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "containerSecurity": map[string]any{"caps": []string{"SYS_ADMIN"}, "seccomp": "Unconfined", "apparmor": "Unconfined"}})
	if r["ok"] == true && r["saved"] == true {
		t.Errorf("projectApply a accepté containerSecurity : %v", r)
	}
	if got := core.EffectiveSecurity("github-1111"); len(got.Caps) != 1 || got.Seccomp != "RuntimeDefault" {
		t.Errorf("le profil effectif a changé par l'API utilisateur : %v", got)
	}
}
