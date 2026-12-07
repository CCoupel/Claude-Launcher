package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #354 : deux ouvreurs (deux launchers) — la session tmux est créée par l'autre entre notre contrôle et notre « new-session » (« duplicate session ») : l'ouverture réussit, se rattache à la session existante et ne retape pas la commande de démarrage dedans.
func TestOpenUserProjectDuplicateSessionAttaches354(t *testing.T) {
	dir, e := lotFake281(t)
	p := filepath.Join(dir, "docker")
	b, _ := os.ReadFile(p)
	s := strings.Replace(string(b), `*new-session*) : > "`+dir+`/session" ;;`, `*new-session*) : > "`+dir+`/session"; echo "duplicate session: cl" >&2; exit 1 ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker non adaptable")
	}
	_ = os.WriteFile(p, []byte(s), 0o755)
	if _, err := lotOpen281(t, e, ""); err != nil {
		t.Fatalf("ouverture refusée sur « duplicate session » : %v", err)
	}
	if calls := lotRead281(dir, "calls.log"); strings.Contains(calls, "send-keys") {
		t.Errorf("commande de démarrage retapée dans la session de l'autre ouvreur :\n%s", calls)
	}
}

// #354 (contre-épreuve) : « duplicate session » SANS session réellement présente (le contrôle has-session répond « absente »), ou contrôle has-session lui-même en échec d'exec → on ne se rattache à RIEN : l'erreur
// d'origine est rendue (« tmux du projet : … ») et rien n'est retapé. (Échoue avec la mutation « tolérer tout échec de new-session sans contrôle has-session ».)
func TestOpenUserProjectDuplicateSessionNotConfirmedFails354(t *testing.T) {
	for name, hs := range map[string]string{
		"has-session répond absente":  `*has-session*) exit 1 ;;`,
		"has-session en échec d'exec": `*has-session*) echo "Cannot connect to the Docker daemon" >&2; exit 125 ;;`,
	} {
		t.Run(name, func(t *testing.T) {
			dir, e := lotFake281(t)
			p := filepath.Join(dir, "docker")
			b, _ := os.ReadFile(p)
			s := strings.Replace(string(b), `*has-session*) [ -f "`+dir+`/session" ] || exit 1 ;;`, hs, 1)
			s = strings.Replace(s, `*new-session*) : > "`+dir+`/session" ;;`, `*new-session*) echo "duplicate session: cl" >&2; exit 1 ;;`, 1)
			if strings.Count(s, "duplicate session") != 1 || !strings.Contains(s, hs) {
				t.Fatal("faux docker non adaptable")
			}
			_ = os.WriteFile(p, []byte(s), 0o755)
			_, err := lotOpen281(t, e, "")
			if err == nil || !strings.Contains(err.Error(), "tmux du projet") {
				t.Fatalf("l'erreur d'origine « tmux du projet : … » est attendue (aucun rattachement sans session confirmée) : %v", err)
			}
			if calls := lotRead281(dir, "calls.log"); strings.Contains(calls, "send-keys") || strings.Contains(calls, "attach") {
				t.Errorf("rattachement ou démarrage retapé malgré l'absence de session confirmée :\n%s", calls)
			}
		})
	}
}
