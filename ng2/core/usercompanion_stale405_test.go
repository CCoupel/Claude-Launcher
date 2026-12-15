package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// #405 — suppression sur l'ancien site : audit borné (une fois par site et cause), abandon après companionStaleMax, rétablissement.
func TestAncienSiteEchecRepeteUnSeulAudit405(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	var res []string
	CompanionAuditHook = func(uid, event, backend string, f map[string]string) {
		if event == "backend.companion.recreate" && f["cause"] == "site" {
			res = append(res, f["result"])
		}
	}
	defer func() { CompanionAuditHook = nil }()
	if err := os.WriteFile(filepath.Join(d, "down"), []byte(ccHost(e)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ { // 6 passes, ancien site toujours injoignable
		if err := e.RemoveSupersededCompanion(ccCtx(t)); err == nil {
			t.Fatal("ancien site injoignable : erreur attendue")
		}
	}
	if len(res) != 1 || res[0] != "failed" {
		t.Fatalf("1 seul audit « failed » pour 6 échecs identiques, vu %v", res)
	}
	defer func(v time.Duration) { companionStaleMax = v }(companionStaleMax)
	companionStaleMax = time.Nanosecond
	err := e.RemoveSupersededCompanion(ccCtx(t))
	if !errors.Is(err, ErrCompanionAbandoned) {
		t.Fatalf("abandon attendu après companionStaleMax : %v", err)
	}
	if len(res) != 2 || res[1] != "abandoned" {
		t.Fatalf("dernière entrée « abandoned » attendue : %v", res)
	}
	// rétablissement : le site répond, la suppression réussit (audit sans résultat d'échec) et la série est remise à zéro
	companionStaleMax = 24 * time.Hour
	if err := os.Remove(filepath.Join(d, "down")); err != nil {
		t.Fatal(err)
	}
	if err := e.RemoveSupersededCompanion(ccCtx(t)); err != nil {
		t.Fatalf("site rétabli : %v", err)
	}
	if len(res) != 3 || res[2] != "" {
		t.Fatalf("succès audité sans résultat d'échec : %v", res)
	}
}

// Un message d'erreur variable ne contourne pas le plafond : la clé de déduplication est la cause seule.
func TestEchecDeCreationCleParCause405(t *testing.T) {
	e := ccEngine(t)
	var n int
	CompanionAuditHook = func(uid, event, backend string, f map[string]string) {
		if event == "backend.companion.error" {
			n++
		}
	}
	defer func() { CompanionAuditHook = nil }()
	c := e.supervisor()
	for i := 0; i < 4; i++ {
		e.companionCreateFailed(c, errors.New("création du compagnon impossible : délai "+(time.Duration(i)*time.Second).String()), "img")
	}
	if n != 1 {
		t.Fatalf("1 audit pour une même cause à message variable, vu %d", n)
	}
}
