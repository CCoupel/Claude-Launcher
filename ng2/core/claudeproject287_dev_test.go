package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #287 (dev-backend) : jeton claude PROPRE à un projet — stockage chiffré par identifiant opaque, indépendant du jeton de l'utilisateur, suppression, déplacement.

const claudeProjTok287 = "sk-ant-oat01-CANARYPROJET287-abcdefghijklmnopqrstuvwxyz012345678"

func projSet287(t *testing.T, st ClaudeStore, tok string) {
	t.Helper()
	if _, err := st.ClaudeTokenSet(context.Background(), tok, SecretWrite{Source: "test"}); err != nil {
		t.Fatalf("ClaudeTokenSet : %v", err)
	}
}

func TestClaudeProject287StorageEncryptedByOpaqueID(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	st := sp.ClaudeProjectStore("d", "cat", "proj")
	pid := ProjectClaudeID("d", "cat", "proj")
	if len(pid) != 16 || pid == ProjectClaudeID("d", "cat", "autre") || pid == ProjectClaudeID("e", "cat", "proj") {
		t.Fatalf("identifiant de projet : %q", pid)
	}
	projSet287(t, st, claudeProjTok287)
	dir := filepath.Join(sp.VaultDir(), "_claude", "projects", pid)
	for _, n := range []string{"token", "meta.json"} {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || !strings.HasPrefix(string(b), "CLV1") || strings.Contains(string(b), "CANARY") {
			t.Errorf("%s : %v (chiffré CLV1 attendu)", n, err)
		}
	}
	// aucun nom de projet en clair dans le coffre
	_ = filepath.Walk(sp.VaultDir(), func(p string, i os.FileInfo, err error) error {
		if err == nil && strings.Contains(p, "proj") && !strings.Contains(p, "projects") {
			t.Errorf("nom de projet en clair dans le coffre : %s", p)
		}
		return nil
	})
	if got, err := st.ReadClaudeToken(); err != nil || got != claudeProjTok287 {
		t.Errorf("relecture : %q %v", got, err)
	}
	// le jeton de l'utilisateur est indépendant
	if got, _ := sp.ReadClaudeToken(); got != "" {
		t.Errorf("jeton utilisateur posé par erreur : %q", got)
	}
	if info, _ := st.ClaudeTokenStatus(); !info.Set || info.SHA256 == "" || strings.Contains(info.SHA256, "CANARY") {
		t.Errorf("statut : %+v", info)
	}
	// un autre projet n'a rien
	if got, _ := sp.ClaudeProjectStore("d", "cat", "autre").ReadClaudeToken(); got != "" {
		t.Errorf("jeton d'un autre projet : %q", got)
	}
}

func TestClaudeProject287DeleteIdempotent(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	projSet287(t, sp.ClaudeProjectStore("d", "cat", "proj"), claudeProjTok287)
	projSet287(t, sp.ClaudeStore(), claudeTok286)
	for i := 0; i < 2; i++ { // idempotent
		if err := sp.ClaudeProjectDelete("d", "cat", "proj", SecretWrite{Source: "test"}); err != nil {
			t.Fatalf("suppression %d : %v", i, err)
		}
	}
	if got, _ := sp.ClaudeProjectStore("d", "cat", "proj").ReadClaudeToken(); got != "" {
		t.Errorf("jeton du projet resté : %q", got)
	}
	if _, err := os.Stat(filepath.Join(sp.VaultDir(), "_claude", "projects")); err == nil {
		t.Error("dossier projects resté")
	}
	if got, _ := sp.ReadClaudeToken(); got != claudeTok286 {
		t.Error("le jeton de l'utilisateur a été touché")
	}
}

func TestClaudeProject287MoveFollowsProject(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	projSet287(t, sp.ClaudeProjectStore("d", "cat", "proj"), claudeProjTok287)
	if err := sp.ClaudeProjectMove("d", "cat", "proj", "d", "cat2", "neuf"); err != nil {
		t.Fatal(err)
	}
	if got, err := sp.ClaudeProjectStore("d", "cat2", "neuf").ReadClaudeToken(); err != nil || got != claudeProjTok287 {
		t.Errorf("après déplacement : %q %v (relisible sous le nouvel identifiant)", got, err)
	}
	if got, _ := sp.ClaudeProjectStore("d", "cat", "proj").ReadClaudeToken(); got != "" {
		t.Errorf("l'ancien identifiant porte encore le jeton")
	}
	// sans jeton : rien ; cible déjà pourvue : refus, rien écrasé
	if err := sp.ClaudeProjectMove("d", "x", "y", "d", "x", "z"); err != nil {
		t.Errorf("sans jeton : %v", err)
	}
	projSet287(t, sp.ClaudeProjectStore("d", "a", "b"), claudeProjTok287)
	if err := sp.ClaudeProjectMove("d", "a", "b", "d", "cat2", "neuf"); err == nil {
		t.Error("jeton de destination écrasé")
	}
}
