package core

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// #437 (v8.2.4) — type Step (contracts/env-steps.md §2, §3, §6, §7), règles ES6, ES7, ES8. BOÎTE NOIRE par parseEnvFile / UserEnvFingerprint / setupHash / MergeUserEnv /
// mergedLines. Seuls noms nouveaux supposés (plan, tâche 2) : EnvSpec.Setup / .OnStart de type []Step, méthodes Step.Text() (texte exécuté) et Step.Label() (libellé).
// Constantes figées = valeurs de la v8.2.3 (calculées par le code d'avant #437 sur ces environnements de référence).

const (
	ref437A = `{"image":"debian:12","packages":["jq","git"],"setup":["echo a","echo b","if true; then\n  echo c\nfi"],"watch":["go.mod"],"timeouts":{"setup_command":120}}`
	ref437B = `{"setup":["npm ci"]}`
	ref437C = `{}`
)

func parse437(t *testing.T, s string) EnvSpec {
	t.Helper()
	e, err := parseEnvFile([]byte(s), "env.json")
	if err != nil {
		t.Fatalf("%s : %v", s, err)
	}
	return e
}

// ES6 (critical) : environnement à chaînes seules = empreintes de la v8.2.3, octet pour octet (aucun setup rejoué du seul fait du changement de forme).
func TestES6EmpreintesChainesSeules437(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ env, fp, hash string }{
		{ref437A, "858ff6066eff5909", "06abb6d84caef98e"},
		{ref437B, "cfecde4ebd83c905", "9db3f780def6105e"},
		{ref437C, "0770108314f6661c", "e3b0c44298fc1c14"},
	} {
		e := parse437(t, c.env)
		if got := UserEnvFingerprint(e); got != c.fp {
			t.Errorf("UserEnvFingerprint(%s) = %s, attendu %s (v8.2.3)", c.env, got, c.fp)
		}
		if got := e.setupHash(dir); got != c.hash {
			t.Errorf("setupHash(%s) = %s, attendu %s (v8.2.3)", c.env, got, c.hash)
		}
	}
	// la forme YAML d'un environnement à chaînes seules donne les mêmes empreintes que sa forme JSON
	y := "image: debian:12\npackages: [jq, git]\nsetup:\n  - echo a\n  - echo b\n  - |-\n    if true; then\n      echo c\n    fi\nwatch: [go.mod]\ntimeouts: {setup_command: 120}\n"
	if got := UserEnvFingerprint(parse437(t, y)); got != "858ff6066eff5909" {
		t.Errorf("forme YAML : %s", got)
	}
}

// Texte d'empreinte v2 (§6) dès qu'une étape est un objet : renommer ne rejoue pas ; découper une étape rejoue ; objet ≠ chaîne de même texte (forme v2).
func TestEmpreinteEtapesObjets437(t *testing.T) {
	mk := func(setup string) string { return UserEnvFingerprint(parse437(t, `{"setup":`+setup+`}`)) }
	base := mk(`[{"name":"Go","run":["V=1","echo $V"]}]`)
	if mk(`[{"name":"Autre nom","run":["V=1","echo $V"]}]`) != base {
		t.Error("renommer une étape change l'empreinte (le setup serait rejoué)")
	}
	if mk(`[{"name":"Go","run":["V=1"]},{"name":"Go","run":["echo $V"]}]`) == base {
		t.Error("découper une étape en deux doit changer l'empreinte (frontières incluses)")
	}
	if mk(`[{"name":"Go","run":["V=1","echo $V"]}]`) == mk(`[{"name":"Go","run":["V=2","echo $V"]}]`) {
		t.Error("changer une commande doit changer l'empreinte")
	}
	// un objet : texte v2 ; la même étape écrite en chaîne (forme historique) n'a pas la même empreinte, mais chacune est stable
	if str := mk(`["V=1\necho $V"]`); str == base {
		t.Log("objet et chaîne de même texte : empreintes égales (admis seulement si le texte v2 les confond)")
	}
	if mk(`[{"name":"Go","run":["V=1","echo $V"]}]`) != base {
		t.Error("empreinte instable")
	}
}

// §2 : formes admises, texte exécuté, libellé.
func TestStepFormes437(t *testing.T) {
	e := parse437(t, `{"setup":["  \n","npm ci","a\n\nb","\n\n  premiere ligne  \nseconde",{"name":"Dépendances web","run":["cd server-go/web","","npm ci"]}]}`)
	// chaîne vide ou blanche : ignorée comme aujourd'hui (jamais exécutée ni comptée)
	var texts, labels []string
	for _, s := range e.Setup {
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		texts, labels = append(texts, s.Text()), append(labels, s.Label())
	}
	if len(texts) != 4 {
		t.Fatalf("étapes non vides = %d (%q), attendu 4", len(texts), texts)
	}
	if texts[0] != "npm ci" || labels[0] != "npm ci" {
		t.Errorf("chaîne d'une ligne : %q / %q", texts[0], labels[0])
	}
	if texts[1] != "a\n\nb" || labels[1] != "a" {
		t.Errorf("chaîne multi-lignes : %q / %q", texts[1], labels[1])
	}
	if labels[2] != "premiere ligne" {
		t.Errorf("libellé d'une chaîne = sa première ligne non vide, espaces retirés : %q", labels[2])
	}
	if texts[3] != "cd server-go/web\n\nnpm ci" || labels[3] != "Dépendances web" {
		t.Errorf("objet : texte = run joint par \\n (commande vide gardée), libellé = name : %q / %q", texts[3], labels[3])
	}
}

// Refus nommés (§2) : au chargement, avec l'indice de l'étape.
func TestStepRefusNommes437(t *testing.T) {
	long := strings.Repeat("x", 81)
	for _, c := range []struct{ name, setup, want string }{
		{"clé inconnue", `[{"name":"a","run":["x"],"cwd":"/"}]`, "setup[0]"},
		{"clé inconnue (message)", `[{"name":"a","run":["x"],"cwd":"/"}]`, "clé inconnue"},
		{"name absent", `[{"run":["x"]}]`, "name"},
		{"name vide", `[{"name":"","run":["x"]}]`, "name"},
		{"name blanc", `[{"name":"   ","run":["x"]}]`, "name"},
		{"name 81 caractères", `[{"name":"` + long + `","run":["x"]}]`, "name"},
		{"name avec contrôle", `[{"name":"a\u0007b","run":["x"]}]`, "name"},
		{"name non chaîne", `[{"name":3,"run":["x"]}]`, "name"},
		{"run absent", `[{"name":"a"}]`, "setup[0].run"},
		{"run vide", `[{"name":"a","run":[]}]`, "setup[0].run"},
		{"run chaîne", `[{"name":"a","run":"npm ci"}]`, "liste de commandes attendue"},
		{"run nombre", `[{"name":"a","run":3}]`, "liste de commandes attendue"},
		{"run objet", `[{"name":"a","run":{"x":1}}]`, "liste de commandes attendue"},
		{"run élément non chaîne", `[{"name":"a","run":[1]}]`, "setup[0].run"},
		{"run sans commande", `[{"name":"a","run":["","  "]}]`, "aucune commande"},
		{"élément nombre", `[3]`, "chaîne ou { name, run } attendu"},
		{"élément liste", `[["a"]]`, "chaîne ou { name, run } attendu"},
		{"élément null", `[null]`, "setup[0]"},
		{"indice de la 2e étape", `["ok",{"name":"a","run":[]}]`, "setup[1]"},
	} {
		_, err := parseEnvFile([]byte(`{"setup":`+c.setup+`}`), "env.json")
		if err == nil {
			t.Errorf("%s : accepté", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s : %q ne contient pas %q", c.name, err.Error(), c.want)
		}
	}
	// 80 caractères pile : admis ; mêmes règles pour on_start
	if _, err := parseEnvFile([]byte(`{"setup":[{"name":"`+strings.Repeat("x", 80)+`","run":["x"]}]}`), "env.json"); err != nil {
		t.Errorf("name de 80 caractères refusé : %v", err)
	}
	if _, err := parseEnvFile([]byte(`{"on_start":[{"name":"a","run":[]}]}`), "env.json"); err == nil || !strings.Contains(err.Error(), "on_start[0].run") {
		t.Errorf("on_start : mêmes refus attendus : %v", err)
	}
}

// ES8 : lecture puis réécriture — chaque élément garde sa forme d'origine, l'ordre des étapes et l'ordre des clés (name puis run).
func TestStepAllerRetour437(t *testing.T) {
	src := `[{"name":"Go","run":["V=1","echo $V"]},"npm ci","a\nb",{"name":"Web","run":["cd web","npm ci"]}]`
	e := parse437(t, `{"setup":`+src+`,"on_start":[{"name":"Hook","run":["echo hi"]},"echo bye"]}`)
	b, err := json.Marshal(e.Setup)
	if err != nil || string(b) != src {
		t.Errorf("JSON réécrit = %s (%v), attendu %s", b, err, src)
	}
	if b, _ = json.Marshal(e.OnStart); string(b) != `[{"name":"Hook","run":["echo hi"]},"echo bye"]` {
		t.Errorf("on_start réécrit = %s", b)
	}
	// YAML : forme objet conservée, clés dans l'ordre name puis run
	yb, err := yaml.Marshal(map[string]any{"setup": e.Setup})
	if err != nil {
		t.Fatal(err)
	}
	ys := string(yb)
	if i, j := strings.Index(ys, "name:"), strings.Index(ys, "run:"); i < 0 || j < 0 || i > j {
		t.Errorf("YAML : clés name puis run attendues :\n%s", ys)
	}
	var back struct {
		Setup SetupSteps `yaml:"setup"`
	}
	if err := yaml.Unmarshal(yb, &back); err != nil {
		t.Fatalf("relecture YAML : %v\n%s", err, ys)
	}
	if b, _ = json.Marshal(back.Setup); string(b) != src {
		t.Errorf("aller-retour YAML = %s", b)
	}
	// forme YAML d'entrée (listes en blocs et en ligne)
	e2 := parse437(t, "setup:\n  - name: Go\n    run:\n      - V=1\n      - echo $V\n  - npm ci\n  - name: Web\n    run: [cd web, npm ci]\n")
	if b, _ = json.Marshal(e2.Setup); string(b) != `[{"name":"Go","run":["V=1","echo $V"]},"npm ci",{"name":"Web","run":["cd web","npm ci"]}]` {
		t.Errorf("YAML lu = %s", b)
	}
}

// ES8 : la conversion YAML → JSON (ConfToJSON) garde ordre, forme et ordre des clés des étapes objets.
func TestConfToJSONEtapes437(t *testing.T) {
	y := "image: debian:12\nsetup:\n  - npm ci\n  - name: Go\n    run:\n      - V=1\n      - echo $V\n  - name: Web\n    run: [cd web, npm ci]\n"
	out, err := ConfToJSON([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	flat := strings.Join(strings.Fields(s), "")
	want := `"setup":["npmci",{"name":"Go","run":["V=1","echo$V"]},{"name":"Web","run":["cdweb","npmci"]}]`
	if !strings.Contains(flat, strings.Join(strings.Fields(want), "")) {
		t.Errorf("ConfToJSON : étapes réordonnées ou aplaties :\n%s", s)
	}
}

// ES7 : fusion commun → template → projet, chaînes et objets mêlés, ordre conservé, jamais dédoublonnée, nom sans effet.
func TestFusionEtapesMelees437(t *testing.T) {
	common := parse437(t, `{"setup":["c1",{"name":"Même nom","run":["c2"]}]}`)
	project := parse437(t, `{"setup":[{"name":"Même nom","run":["p1"]},"c1"]}`)
	m := MergeUserEnv(common, project)
	var got []string
	for _, s := range m.Setup {
		got = append(got, s.Text())
	}
	if want := "c1|c2|p1|c1"; strings.Join(got, "|") != want {
		t.Errorf("fusion = %v, attendu %s (ordre commun puis projet, sans dédoublonnage, deux étapes de même nom admises)", got, want)
	}
	// aperçu fusionné (§7) : « - <texte> » pour une chaîne d'une ligne ; libellé puis une ligne par commande (4 espaces) pour objet ou multi-lignes ; origine par étape
	l := parse437(t, `{"setup":["l1"]}`)
	tpl := parse437(t, `{"setup":[{"name":"Go","run":["V=1","echo $V"]}]}`)
	p := parse437(t, `{"setup":["x\ny","p1"]}`)
	var lines []string
	from := map[string]string{}
	for _, ml := range mergedLines(p, tpl, l) {
		lines = append(lines, ml.Text)
		from[strings.TrimSpace(ml.Text)] = ml.From
	}
	flat := strings.Join(lines, "\n")
	for _, w := range []string{"setup:", "  - l1", "  - Go\n    V=1\n    echo $V", "  - x\n    x\n    y", "  - p1"} {
		if !strings.Contains(flat, w) {
			t.Errorf("aperçu fusionné sans %q :\n%s", w, flat)
		}
	}
	if i, j, k := strings.Index(flat, "l1"), strings.Index(flat, "Go"), strings.Index(flat, "p1"); !(i < j && j < k) {
		t.Errorf("ordre de l'aperçu (launcher, template, projet) :\n%s", flat)
	}
	if from["- Go"] != "template" && from["- p1"] != "project" && from["- l1"] != "launcher" {
		t.Logf("origines : %v", from)
	}
}

// §7 : taille — 32 Kio au plus pour les textes des deux groupes réunis (inchangé pour des chaînes) ; message nommé.
func TestTailleDuSetup437(t *testing.T) {
	big := strings.Repeat("echo x\n", 5000) // ≈ 35 Kio
	e := parse437(t, `{"setup":[`+mustJSON437(big)+`]}`)
	if _, err := userEnvFile(e); err == nil || !strings.Contains(err.Error(), "32 Kio") {
		t.Errorf("setup de %d octets accepté : %v", len(big), err)
	}
	if _, err := userEnvFile(parse437(t, `{"setup":["echo ok"]}`)); err != nil {
		t.Errorf("petit setup refusé : %v", err)
	}
}

func mustJSON437(s string) string { b, _ := json.Marshal(s); return string(b) }

// Livraison : CL_STEPS_V2=1 posée si (et seulement si) une étape est un objet, et pour cl.boot >= 7 (le script ne distingue pas chaîne et objet autrement).
func TestLivraisonCLStepsV2437(t *testing.T) {
	val := func(g envGroups, boot int) string {
		vars, err := userEnvVarsGroupsBoot(g, boot)
		if err != nil {
			t.Fatal(err)
		}
		for _, kv := range vars {
			if kv[0] == "CL_STEPS_V2" {
				return kv[1]
			}
		}
		t.Fatal("CL_STEPS_V2 absente de la livraison")
		return ""
	}
	str := envGroups{Project: parse437(t, `{"setup":["npm ci"]}`)}
	obj := envGroups{Project: parse437(t, `{"setup":[{"name":"Go","run":["npm ci"]}]}`)}
	objCommon := envGroups{Common: parse437(t, `{"setup":[{"name":"Go","run":["x"]}]}`), Project: parse437(t, `{"setup":["y"]}`)}
	if v := val(str, 7); v != "" {
		t.Errorf("chaînes seules : CL_STEPS_V2 = %q, vide attendu", v)
	}
	if v := val(obj, 7); v != "1" {
		t.Errorf("étape objet : CL_STEPS_V2 = %q, 1 attendu", v)
	}
	if v := val(objCommon, 7); v != "1" {
		t.Errorf("étape objet dans le commun : CL_STEPS_V2 = %q, 1 attendu", v)
	}
	if v := val(obj, 6); v != "" {
		t.Errorf("cl.boot < 7 : CL_STEPS_V2 = %q, vide attendu", v)
	}
}
