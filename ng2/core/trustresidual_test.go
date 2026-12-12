package core

import (
	"os"
	"path/filepath"
	"testing"
)

// trustPath : ancien registre commun (supprimé en v8) — emplacement résiduel pour les tests qui vérifient qu'il n'est plus lu ni écrit.
func trustPath() string { return filepath.Join(Ng2ConfigDir(), "trust.json") }

// approveEnvTest : scelle l'environnement actuel de proj (identité du poste) — les tests d'analyse d'env.yaml ne testent pas l'approbation ; elle a ses tests (trust297_test.go).
func approveEnvTest(t *testing.T, proj string) {
	t.Helper()
	if os.Getenv("CL_CONFIG_DIR") == "" {
		t.Setenv("CL_CONFIG_DIR", t.TempDir())
	}
	approveEnvHere(t, proj)
}

// approveEnvHere : comme approveEnvTest, sans toucher au dossier de config (le test a déjà isolé HOME).
func approveEnvHere(t *testing.T, proj string) {
	t.Helper()
	if err := setTrust(proj, &TrustEntry{State: TrustAccepted}); err != nil {
		t.Fatal(err)
	}
}
