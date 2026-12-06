package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #336 (revue LOT-3) : filtre C1 + bidi, cause d'un conteneur docker déjà sorti datée, état > 4 Kio réduit sans perdre la cause.

func TestSanitizeFailTextFiltreC1EtBidi336(t *testing.T) {
	for _, r := range []rune{0x85, 0x9b, 0x061C, 0x200E, 0x200F, 0x202A, 0x202E, 0x2066, 0x2069} {
		in := "refus" + string(r) + "gh absent"
		if got := SanitizeFailText(in); strings.ContainsRune(got, r) {
			t.Errorf("U+%04X conservé : %q", r, got)
		}
		if !badMetaStr(in, 100) {
			t.Errorf("badMetaStr accepte U+%04X", r)
		}
	}
	if badMetaStr("démarrage trop long — voir les journaux", 100) {
		t.Error("badMetaStr refuse un texte ordinaire accentué")
	}
	if _, err := ParseProjectState([]byte(`{"branch":"","dirty":false,"ahead":0,"behind":0,"head":"","tpl":"","team":[],"seen":"2026-12-01T00:00:00Z","fail":{"kind":"other","msg":"a‮b","at":"2026-12-01T00:00:00Z"}}`)); err == nil {
		t.Error("un état dont la cause porte un caractère bidi est accepté")
	}
}

func TestEtatSuperieur4KioGardeLaCause336(t *testing.T) {
	team := make([]string, 0, 300)
	for i := 0; i < 300; i++ {
		team = append(team, strings.Repeat("m", 20))
	}
	f := NewProjectFail("outils manquants : "+strings.Repeat("x", 400), time.Now())
	m := ProjectMeta{Seen: time.Now().UTC(), Team: team, Fail: &f}
	s, err := BuildClMeta(m)
	if err != nil {
		t.Fatalf("BuildClMeta : %v (la cause ne doit pas faire échouer l'écriture)", err)
	}
	if len(s) > maxUserMeta {
		t.Errorf("%d octets > 4 Kio", len(s))
	}
	back, err := ParseProjectState([]byte(s))
	if err != nil || back.Fail == nil || !strings.HasPrefix(back.Fail.Msg, "outils manquants") {
		t.Fatalf("cause perdue : %+v %v", back.Fail, err)
	}
	if n := len([]rune(back.Fail.Msg)); n > 121 {
		t.Errorf("cause non réduite : %d caractères", n)
	}
	// sans cause, un état trop gros reste refusé
	if _, err := BuildClMeta(ProjectMeta{Seen: time.Now().UTC(), Team: team}); err == nil {
		t.Error("état trop gros sans cause accepté")
	}
}

// docker/podman : conteneur déjà sorti sans cause rangée — le refus est relu au journal ET daté (State.FinishedAt).
func TestStoppedFailDateeParFinishedAt336(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
case "$1" in
  inspect) case "$*" in *FinishedAt*) echo 2026-12-05T10:20:30.123456789Z ;; *) echo true ;; esac ;;
  logs) printf '` + bootMarker + `x\nsetup en échec : commande 1/1 (exit 1)\n' ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	f := Engine{rcBackend(t)}.StoppedFail("cl-x")
	if f == nil {
		t.Fatal("cause non relue au journal")
	}
	want := time.Date(2026, 12, 5, 10, 20, 30, 123456789, time.UTC)
	if !f.At.Equal(want) {
		t.Errorf("At = %v, attendu la date de sortie %v", f.At, want)
	}
}
