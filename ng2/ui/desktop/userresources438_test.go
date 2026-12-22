package desktop

import (
	"os"
	"strings"
	"testing"
)

// #438 (v8.2.4, LOT-3) — niveau U : defaults.resources / defaults.run_as du backends.json de l'identité (contracts/user-resources.md §4.1, §9, RS3, RS8),
// méthode userResourcesInfo. Écrits depuis le contrat avant le code. Passent par le gestionnaire HTTP du mode proxy (helpers de conf408_test.go / spaces_editor255_test.go).
// Hypothèses signalées dans le handoff : le texte JSON est enregistré par configSave (kind backends.yaml) ; refus nommés par chemin « defaults.resources… ».

const bk438 = `"backends": {"mien": {"type": "docker", "host": "tcp://93.184.216.35:2376", "volume": "v"}}`

func save438(t *testing.T, s *px172, defaults string) (raw string, res map[string]any, stored string) {
	t.Helper()
	_, jp := aliceFiles408(t)
	if _, err := os.Stat(jp); err != nil {
		if err := os.WriteFile(jp, []byte("{"+bk438+"}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, _, o := ed255Do(t, s, "alice", "configOpen", map[string]any{"kind": "backends.yaml"})
	mt, _ := o["mtime"].(string)
	content := "{\n" + bk438 + ",\n\"defaults\": " + defaults + "\n}\n"
	raw, _, res = ed255Do(t, s, "alice", "configSave", map[string]any{"kind": "backends.yaml", "content": content, "mtime": mt})
	b, _ := os.ReadFile(jp)
	return raw, res, string(b)
}

// Valeurs valides : acceptées et écrites ; la réponse porte « restart » (liste des projets en marche concernés, vide ici).
func TestUR438DefautsValidesAcceptes(t *testing.T) {
	s := sp255Server(t)
	raw, res, stored := save438(t, s, `{"resources": {"pod": {"requests": {"cpu": "500m", "memory": "1Gi"}, "limits": {"cpu": "4", "memory": "8Gi", "ephemeral-storage": "10Gi"}}, "container": {"cpus": "2", "memory": "8g", "pids_limit": 2048, "shm_size": "512m"}}, "run_as": {"uid": 1000, "gid": 1000}}`)
	if res["saved"] != true {
		t.Fatalf("defaults.resources / run_as valides refusés : %.400s", raw)
	}
	for _, w := range []string{`"resources"`, `"8g"`, `"run_as"`, `1000`} {
		if !strings.Contains(stored, w) {
			t.Errorf("%s absent du backends.json écrit : %s", w, stored)
		}
	}
	if _, ok := res["restart"]; !ok {
		t.Errorf("la réponse de l'enregistrement porte « restart » (§9) : %.300s", raw)
	}
}

// Refus nommés par chemin ; rien n'est écrit (RS3 : jamais d'uid 0 ; RS8 : formes validées).
func TestUR438DefautsInvalidesRefusParChemin(t *testing.T) {
	cases := map[string]struct{ defaults, path string }{
		"uid 0":               {`{"run_as": {"uid": 0, "gid": 1000}}`, "defaults.run_as"},
		"gid 0":               {`{"run_as": {"uid": 1000, "gid": 0}}`, "defaults.run_as"},
		"uid négatif":         {`{"run_as": {"uid": -5, "gid": 1000}}`, "defaults.run_as"},
		"uid hors borne":      {`{"run_as": {"uid": 4294967295, "gid": 1000}}`, "defaults.run_as"},
		"uid texte":           {`{"run_as": {"uid": "abc", "gid": 1000}}`, "defaults.run_as"},
		"clé inconnue run_as": {`{"run_as": {"uid": 1000, "gid": 1000, "groups": [1]}}`, "defaults.run_as"},
		"cpu invalide":        {`{"resources": {"pod": {"limits": {"cpu": "beaucoup"}}}}`, "defaults.resources.pod.limits.cpu"},
		"requests > limits":   {`{"resources": {"pod": {"requests": {"cpu": "4"}, "limits": {"cpu": "2"}}}}`, "defaults.resources.pod"},
		"clé pod inconnue":    {`{"resources": {"pod": {"limits": {"gpu": "1"}}}}`, "defaults.resources.pod"},
		"mémoire docker":      {`{"resources": {"container": {"memory": "huit"}}}`, "defaults.resources.container.memory"},
		"clé container":       {`{"resources": {"container": {"privileged": true}}}`, "defaults.resources.container"},
		"groupe inconnu":      {`{"resources": {"node": {"cpu": "1"}}}`, "defaults.resources"},
		"rubrique admin":      {`{"shell": "bash"}`, "réservé à un administrateur"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := sp255Server(t)
			_, jp := aliceFiles408(t)
			before := "{" + bk438 + "}\n"
			if err := os.WriteFile(jp, []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}
			raw, res, stored := save438(t, s, c.defaults)
			if res["saved"] == true {
				t.Fatalf("accepté alors qu'il doit être refusé : %.300s", raw)
			}
			if !strings.Contains(raw, c.path) {
				t.Errorf("refus sans le chemin nommé %q : %.400s", c.path, raw)
			}
			if stored != before {
				t.Errorf("un refus a modifié le fichier : %s", stored)
			}
		})
	}
}

// userResourcesInfo (lecture, classe utilisateur) : défauts de l'identité, valeurs de la plateforme, un backend avec la source de chaque champ.
func TestUR438UserResourcesInfo(t *testing.T) {
	s := sp255Server(t)
	if _, res, _ := save438(t, s, `{"resources": {"container": {"memory": "8g"}}, "run_as": {"uid": 1000, "gid": 1000}}`); res["saved"] != true {
		t.Fatalf("préparation : %v", res)
	}
	raw, errMsg, res := ed255Do(t, s, "alice", "userResourcesInfo", map[string]any{})
	if errMsg != "" || res == nil {
		t.Fatalf("userResourcesInfo refusé pour un utilisateur : %s %.300s", errMsg, raw)
	}
	for _, k := range []string{"defaults", "platform", "backends"} {
		if _, ok := res[k]; !ok {
			t.Errorf("champ %q absent (§9) : %.400s", k, raw)
		}
	}
	if !strings.Contains(raw, `"8g"`) || !strings.Contains(raw, "1000") {
		t.Errorf("les défauts de l'identité ne sont pas rendus : %.400s", raw)
	}
	if !strings.Contains(raw, `"user"`) {
		t.Errorf("la source « user » du champ hérité de Mes paramètres est absente : %.600s", raw)
	}
	if !strings.Contains(raw, `"platform"`) {
		t.Errorf("la source « platform » des autres champs est absente : %.600s", raw)
	}
}

// Un utilisateur ne lit jamais les valeurs d'un autre (espace de l'identité, comme configModel) : bob ne voit pas le 8g d'alice.
func TestUR438UserResourcesInfoIsoleParIdentite(t *testing.T) {
	s := sp255Server(t)
	if _, res, _ := save438(t, s, `{"resources": {"container": {"memory": "7777m"}}}`); res["saved"] != true {
		t.Fatalf("préparation : %v", res)
	}
	raw, _, _ := ed255Do(t, s, "bob", "userResourcesInfo", map[string]any{})
	if strings.Contains(raw, "7777m") {
		t.Errorf("bob lit les défauts d'alice : %.300s", raw)
	}
}
