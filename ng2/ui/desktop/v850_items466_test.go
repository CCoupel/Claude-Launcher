package desktop

// v8.5.0 (#466, T6) — newJob.steps[].items (contracts/desktop-dispatch.md « v8.5.0 — progression d'ouverture en liste à coches ») : champ additif porté par l'étape « démarrage »,
// émis en entier à chaque changement, conservé à done / failed ; absent sans liste (ancien serveur, projet sans conteneur). Rendu client : testdata/new_job466.js (node).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

func job466() *createJob {
	return &createJob{NewJob: NewJob{ID: "j1", Name: "toto/demo", Source: "empty", State: "running", Steps: newSteps("préparation", "création du conteneur", "démarrage", "git init")}}
}

var items466 = []core.PhaseItem{
	{G: "commun", K: "phase", N: "installation des outils (tmux, git, curl, sudo, gh)", St: "done"},
	{G: "commun", K: "pkg", N: "jq", St: "done"},
	{G: "projet", K: "pkg", N: "make", St: "done", Note: "déjà présent"},
	{G: "projet", K: "pkg", N: "imagemagick", St: "running"},
	{G: "projet", K: "setup", N: "1/3 Dépendances", St: "todo"},
}

func TestItemsSurLEtapeDemarrageSeulement466(t *testing.T) {
	j := job466()
	j.setItems(items466)
	for _, s := range j.Steps {
		if s.Name == "démarrage" && len(s.Items) != len(items466) {
			t.Errorf("l'étape démarrage porte %d éléments, attendu %d", len(s.Items), len(items466))
		}
		if s.Name != "démarrage" && s.Items != nil {
			t.Errorf("étape %q : items hors de l'étape démarrage", s.Name)
		}
	}
}

func TestItemsJSONConforme466(t *testing.T) {
	j := job466()
	j.setItems(items466)
	b, err := json.Marshal(j.NewJob.frozen())
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Steps []map[string]any `json:"steps"`
	}
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	for _, s := range back.Steps {
		it, has := s["items"]
		if s["name"] != "démarrage" {
			if has {
				t.Errorf("étape %v : « items » ne figure que sur démarrage", s["name"])
			}
			continue
		}
		list, ok := it.([]any)
		if !has || !ok || len(list) != 5 {
			t.Fatalf("démarrage : items = %v", it)
		}
		third := list[2].(map[string]any)
		if third["g"] != "projet" || third["k"] != "pkg" || third["n"] != "make" || third["st"] != "done" || third["note"] != "déjà présent" {
			t.Errorf("élément {g,k,n,st,note} : %v", third)
		}
		if _, has := list[0].(map[string]any)["note"]; has {
			t.Error("note absente : clé omise (omitempty)")
		}
	}
	if strings.Contains(string(b), "skipped") {
		t.Error("« skipped » est retiré du contrat v8.5.0")
	}
}

func TestItemsAbsentsSansListe466(t *testing.T) {
	b, _ := json.Marshal(job466().NewJob.frozen())
	if strings.Contains(string(b), "items") {
		t.Errorf("aucune liste : le champ « items » est absent (additif, ancien client inchangé) : %s", b)
	}
}

func TestItemsConservesALaFin466(t *testing.T) {
	for _, ok := range []bool{true, false} {
		j := job466()
		j.stepTo("démarrage")
		j.setItems(items466)
		j.endSteps(ok)
		var st NewJobStep
		for _, s := range j.Steps {
			if s.Name == "démarrage" {
				st = s
			}
		}
		if len(st.Items) != len(items466) {
			t.Errorf("fin du job (ok=%v) : les éléments sont conservés avec leur dernier état (le ✗ nomme l'élément en échec), %d reçus", ok, len(st.Items))
		}
	}
}

// Chaque envoi remplace la liste ENTIÈRE ; l'instantané déjà pris n'est pas modifié par l'envoi suivant (jamais de tranche partagée).
func TestItemsRemplaceEtIsoleLesInstantanes466(t *testing.T) {
	j := job466()
	j.setItems(items466)
	snap := j.NewJob.frozen()
	next := append([]core.PhaseItem(nil), items466...)
	next[3].St = "done"
	j.setItems(next)
	var old, cur NewJobStep
	for _, s := range snap.Steps {
		if s.Name == "démarrage" {
			old = s
		}
	}
	for _, s := range j.Steps {
		if s.Name == "démarrage" {
			cur = s
		}
	}
	if old.Items[3].St != "running" || cur.Items[3].St != "done" {
		t.Errorf("instantané %q, courant %q : l'instantané pris avant l'envoi ne bouge pas", old.Items[3].St, cur.Items[3].St)
	}
	next[0].N = "modifié par l'appelant"
	if cur.Items[0].N == "modifié par l'appelant" {
		t.Error("la liste reçue est copiée : l'appelant peut réutiliser sa tranche")
	}
}

// Rendu client : jobSteps / jobItems / boîte de création (frontend/app.js RÉEL sous node).
func TestListeACochesBoiteDeCreation466(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "new_job466.js"), filepath.Join(wd, "frontend", "app.js"), filepath.Join(wd, "frontend", "style.css")).CombinedOutput()
	if err != nil {
		t.Fatalf("liste à coches : %v\n%s", err, out)
	}
}
