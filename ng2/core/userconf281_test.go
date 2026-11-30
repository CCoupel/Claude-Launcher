//go:build lot281c2

package core

// LOT-3.3 (#281) cycle 2, C4 — cohérence des niveaux plateforme < utilisateur < projet (contracts/user-backends.md §7 bis « Cohérence »).
// ROUGE ATTENDU tant que C2c n'est pas livré. BALISE `lot281c2` à retirer par dev-backend avec celle de ui/desktop/userconf281_test.go
// (lancer d'ici là : `go test -tags lot281c2 -run Coherence281 ./core`). Complété par core/userresume281_test.go (reprise) quand C2b est nommé.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Image du projet absente de la liste (retirée depuis) : refus NOMMÉ à l'ouverture, avec le texte du contrat, et aucune session créée.
func TestCoherence281ImageRetiredRefusedByName(t *testing.T) {
	dir, e := lotFake281(t)
	sp, _ := UserSpace("github-9")
	key, err := sp.ApprovalKey()
	if err != nil {
		t.Fatal(err)
	}
	const img = "docker.io/library/alpine:3.19"
	_ = os.WriteFile(filepath.Join(dir, "files", "env.yaml"), []byte("image: "+img+"\n"), 0o644)
	fs, _ := e.UserEnvFiles("cat", "p")
	_ = e.ApproveUserEnv(key, "cat", "p", fs)
	_, err = e.OpenUserProject(key, "cat", "p", CtrOpenIO{Start: func() []byte { return []byte("x") }})
	if err == nil {
		t.Fatal("image absente de la liste acceptée à l'ouverture")
	}
	msg := err.Error()
	for _, want := range []string{"image", img, "retirée de ta liste d'images", "Réglages › Défauts"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q : « %s » attendu (§7 bis, validation croisée)", msg, want)
		}
	}
	if _, serr := os.Stat(filepath.Join(dir, "session")); serr == nil {
		t.Error("session créée malgré l'image refusée")
	}
}

// Une borne de la plateforme n'est jamais une valeur par défaut surchargeable : USAGE_REFRESH_SEC et uid nul refusés à l'USAGE aussi (même code
// qu'à l'enregistrement) — ici l'uid : jamais 0, à aucun niveau (D3).
func TestCoherence281UidNeverZeroAtUse(t *testing.T) {
	_, e := lotFake281(t)
	sp, _ := UserSpace("github-9")
	key, _ := sp.ApprovalKey()
	if _, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{Start: func() []byte { return []byte("x") }}); err != nil {
		t.Fatalf("ouverture de référence : %v", err)
	}
	// 0:0 déclaré par l'utilisateur dans backends.yaml (run_as) : refusé par la validation commune
	if ps := userBackendProblems([]byte("backends:\n  b:\n    type: docker\n    run_as: \"0:0\"\n")); len(ps) == 0 {
		t.Error("run_as 0:0 accepté")
	}
}
