package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Migration du nom : « cl-<h8>-files » (QUALIF 7.2.0.1) → « cl-<h8>--files-<backend> » — reconnu par ses étiquettes, remplacé à la réconciliation, jamais deux compagnons.
func TestCompanionAncienNomRemplaceALaReconciliation(t *testing.T) {
	e := ccEngine(t)
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	d := os.Getenv("FAKE_CC")
	old := legacyCompanionName(ccUID)
	ccPut(t, d, ccHost(e), old, "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def=1.aaaaaaaaaaaa")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(d, "h", sanitizeHost(ccHost(e)))
	if _, err := os.Stat(filepath.Join(dir, old)); err == nil {
		t.Errorf("l'ancien compagnon %s doit être supprimé", old)
	}
	if _, err := os.Stat(filepath.Join(dir, e.CompanionName())); err != nil {
		t.Errorf("le compagnon %s doit exister : %v", e.CompanionName(), err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "cl-*-files*")); len(m) != 1 {
		t.Errorf("un seul compagnon attendu pour cet utilisateur × backend : %v", m)
	}
}

// Un compagnon d'un AUTRE backend du même utilisateur (même moteur) n'est jamais touché.
func TestCompanionAutreBackendIntact(t *testing.T) {
	e := ccEngine(t)
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	d := os.Getenv("FAKE_CC")
	other := CompanionObjName(ccUID, "autre")
	ccPut(t, d, ccHost(e), other, "running", "cl.companion=files,cl.user="+ccUID+",cl.backend=autre,cl.companion.def=1.bbbbbbbbbbbb")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(d, "h", sanitizeHost(ccHost(e)))
	if _, err := os.Stat(filepath.Join(dir, other)); err != nil {
		t.Errorf("le compagnon de l'autre backend doit rester : %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, e.CompanionName())); err != nil {
		t.Errorf("le compagnon de ce backend doit être créé : %v", err)
	}
}
