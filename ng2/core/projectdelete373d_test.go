package core

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// Revue du test-writer sur la preuve de propriété (dir_id v2) : la LOGIQUE de Delete (enregistrement avant l'objet, égalité exigée à la reprise, échec fermé), indépendante du compagnon.

type idFS struct {
	LocalDeleteFS
	id string
}

func (f idFS) DirID(context.Context, string) (string, error) { return f.id, nil }

type resume373 struct {
	rec   *delRec
	dir   string
	tg    DeleteTarget
	saved []string
}

func newResume373(t *testing.T, current string, resumed bool, loaded string) *resume373 {
	t.Helper()
	root, dir := cleanRepo(t)
	rec := &delRec{}
	r := &resume373{rec: rec, dir: dir, tg: targetFor(t, dir, root, rec)}
	r.tg.With = func(c context.Context, write bool, fn func(context.Context, DeleteFS) error) error {
		return fn(c, idFS{id: current})
	}
	r.tg.Resumed = resumed
	r.tg.LoadDirID = func() string { return loaded }
	r.tg.SaveDirID = func(id string) error {
		rec.calls = append(rec.calls, "saveid:"+id)
		r.saved = append(r.saved, id)
		return nil
	}
	return r
}

func (r *resume373) run(t *testing.T) DeleteResult {
	t.Helper()
	info, _ := DeleteInfo(context.Background(), r.tg)
	return Delete(context.Background(), r.tg, DeleteRequest{Token: info.Token, DeleteStorage: true, AcceptUnverified: true, ConfirmName: "p1"})
}

// Premier passage : l'identité est enregistrée AVANT la suppression de l'objet.
func TestDeletePremierPassageEnregistreLIdentiteAvantLObjet373(t *testing.T) {
	r := newResume373(t, "v2:42:7", false, "")
	if res := r.run(t); !res.OK {
		t.Fatalf("suppression : %+v", res)
	}
	got := strings.Join(r.rec.calls, ",")
	if !strings.Contains(got, "saveid:v2:42:7") || strings.Index(got, "saveid") > strings.Index(got, "objet") {
		t.Errorf("l'identité doit être enregistrée avant l'objet : %s", got)
	}
}

// Échec d'enregistrement de l'identité : rien n'est supprimé (ni objet, ni dossier, ni trace).
func TestDeleteIdentiteNonEnregistreeRienNestSupprime373(t *testing.T) {
	r := newResume373(t, "v2:42:7", false, "")
	r.tg.SaveDirID = func(string) error { return errors.New("disque plein") }
	res := r.run(t)
	if res.OK {
		t.Fatalf("suppression acceptée sans identité enregistrée : %+v", res)
	}
	for _, c := range r.rec.calls {
		if c == "objet" || c == "entrees" {
			t.Errorf("suppression lancée malgré l'échec : %v", r.rec.calls)
		}
	}
	if _, err := os.Stat(r.dir); err != nil {
		t.Errorf("dossier touché : %v", err)
	}
}

// Reprise : identité égale = OK ; absente, différente, ancien format (dev:inode) ou de l'autre dossier = refus, dossier et trace intacts (échec fermé).
func TestDeleteRepriseExigeLIdentiteEgale373(t *testing.T) {
	ok := newResume373(t, "v2:42:7", true, "v2:42:7")
	if res := ok.run(t); !res.OK {
		t.Fatalf("identité égale : reprise attendue : %+v", res)
	}
	if _, err := os.Stat(ok.dir); !os.IsNotExist(err) {
		t.Error("identité égale : le dossier doit être supprimé")
	}
	for name, loaded := range map[string]string{"absente": "", "différente": "v2:99:7", "ancien format": "64768:42", "mêmes inode, autre naissance": "v2:42:8", "sans naissance": "v2:42"} {
		r := newResume373(t, "v2:42:7", true, loaded)
		res := r.run(t)
		if res.OK || !strings.Contains(res.Msg, "reprise impossible") {
			t.Errorf("%s : refus nommé attendu : %+v", name, res)
		}
		for _, c := range r.rec.calls {
			if c == "objet" || c == "entrees" {
				t.Errorf("%s : suppression lancée : %v", name, r.rec.calls)
			}
		}
		if _, err := os.Stat(r.dir); err != nil {
			t.Errorf("%s : dossier supprimé : %v", name, err)
		}
	}
}

// Sans deleteStorage, la reprise ne touche pas au dossier : aucune preuve exigée pour l'objet et la trace.
func TestDeleteRepriseSansStockageNeToucheAucunDossier373(t *testing.T) {
	r := newResume373(t, "v2:42:7", true, "v2:99:1")
	info, _ := DeleteInfo(context.Background(), r.tg)
	res := Delete(context.Background(), r.tg, DeleteRequest{Token: info.Token})
	if _, err := os.Stat(r.dir); err != nil {
		t.Errorf("dossier touché sans deleteStorage : %v (%+v)", err, res)
	}
}
