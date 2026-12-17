package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// v8.2.1 LOT-1 (qa) : ClaudeCredPresent contre un faux compagnon, et recréation unique du compagnon à l'ajout du montage .claude (#416).

func TestV821ClaudeCredPresentFauxCompagnon416(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	const secret = "CANARYCRED821"
	dir := filepath.Join(d, "space", ".claude")
	cred := filepath.Join(dir, ".credentials.json")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ok, err := e.ClaudeCredPresent(ccCtx(t))
	if err != nil || ok {
		t.Fatalf("absent : (%v, %v), (false, nil) attendu", ok, err)
	}
	if err := os.WriteFile(cred, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err = e.ClaudeCredPresent(ccCtx(t)); err != nil || ok {
		t.Fatalf("vide : (%v, %v), (false, nil) attendu", ok, err)
	}
	if err := os.WriteFile(cred, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err = e.ClaudeCredPresent(ccCtx(t)); err != nil || !ok {
		t.Fatalf("présent : (%v, %v), (true, nil) attendu", ok, err)
	}
	// le contenu ne sort jamais, ni dans la sortie du faux, ni dans une erreur
	for _, l := range ccCalls(t, d, "") {
		if strings.Contains(l, secret) {
			t.Fatalf("contenu dans les appels : %q", l)
		}
	}
	// compagnon qui échoue : état inconnu = erreur, jamais « absent » ; l'erreur ne porte pas le contenu
	if err := os.WriteFile(filepath.Join(d, "exec-exit"), []byte("1:boom"), 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err = e.ClaudeCredPresent(ccCtx(t))
	if err == nil || ok {
		t.Fatalf("échec du compagnon : (%v, %v), erreur attendue", ok, err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("contenu dans l'erreur : %v", err)
	}
	// réponse illisible : erreur aussi
	if err := os.WriteFile(filepath.Join(d, "exec-exit"), []byte("0:peut-etre"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err = e.ClaudeCredPresent(ccCtx(t)); err == nil || ok {
		t.Fatalf("réponse illisible : (%v, %v), erreur attendue", ok, err)
	}
	// compagnon absent : erreur (inconnu), pas « non »
	e2 := ccEngine(t)
	if ok, err = e2.ClaudeCredPresent(ccCtx(t)); ok && err == nil {
		t.Errorf("sans compagnon en marche : oui ?")
	}
}

// def820 : l'empreinte telle que 8.2.0 la calculait (sans le montage .claude).
func def820(e Engine, image string) string {
	uid, gid := e.B.runAs()
	mount, _ := ProjectsSub(e.B.uid)
	src := strings.Join([]string{strconv.Itoa(CompanionSchema), image, strconv.FormatInt(uid, 10), strconv.FormatInt(gid, 10), mount,
		e.B.Volume, e.B.PVC, e.B.Namespace, e.B.Type, companionScript, companionResources}, "\x00")
	h := sha256.Sum256([]byte(src))
	return strconv.Itoa(CompanionSchema) + "." + hex.EncodeToString(h[:6])
}

// Un compagnon créé par 8.2.0 (sans .claude) est recréé UNE fois avec le montage .claude en lecture seule ; le passage suivant ne fait plus rien.
func TestV821CompagnonRecreeUneFoisPourLeMontageClaude416(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	im := e.companionImage()
	if def820(e, im) == e.companionDef(im) {
		t.Fatal("l'empreinte ne dépend pas du montage .claude : aucun compagnon existant ne serait recréé")
	}
	ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+def820(e, im))
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	if rm, run := ccVerb(t, d, "rm"), ccRuns(t, d); len(rm) != 1 || len(run) != 1 {
		t.Fatalf("rm=%d run=%d : une recréation attendue", len(rm), len(run))
	}
	if run := ccRuns(t, d)[0]; !strings.Contains(run, "dst=/space/.claude") || !strings.Contains(run, "readonly") && !strings.Contains(run, ",ro") {
		t.Errorf("recréation sans le montage .claude en lecture seule : %s", run)
	}
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	if rm, run := ccVerb(t, d, "rm"), ccRuns(t, d); len(rm) != 1 || len(run) != 1 {
		t.Errorf("second passage : rm=%d run=%d, aucune opération de plus attendue", len(rm), len(run))
	}
}
