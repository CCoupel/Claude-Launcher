package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #336 (LOT-6.3) — compléments de spécification (contrat user-backends.md §6 « Filtrage », « Taille », cause relue datée) :
// chaque champ texte de l'état refuse C1/bidi, la réduction d'un état > 4 Kio suit l'ordre (cause à 120 caractères, PUIS équipe vidée),
// une date de sortie absente ou nulle donne une cause sans date.

func TestEtatRefuseC1EtBidiDansChaqueChamp336(t *testing.T) {
	for _, r := range []string{`\u0085`, `\u009b`, `؜`, `‎`, `‮`, `⁦`, `⁩`} {
		for field, raw := range map[string]string{
			"branch": `{"branch":"a` + r + `b"}`, "head": `{"head":"a` + r + `b"}`, "tpl": `{"tpl":"a` + r + `b"}`,
			"team": `{"team":["a` + r + `b"]}`, "fail.msg": `{"fail":{"kind":"other","msg":"a` + r + `b","at":"2026-12-01T00:00:00Z"}}`,
		} {
			if _, err := ParseProjectState([]byte(raw)); err == nil {
				t.Errorf("%s : %s accepté (état « illisible » attendu)", field, r)
			}
		}
	}
	if _, err := ParseProjectState([]byte(`{"branch":"feature/été","team":["léa"],"fail":{"kind":"other","msg":"démarrage trop long — journaux","at":"2026-12-01T00:00:00Z"}}`)); err != nil {
		t.Errorf("texte accentué ordinaire refusé : %v", err)
	}
}

// Ordre de la réduction : d'abord la cause à 120 caractères ; l'équipe n'est vidée que si cela ne suffit pas.
func TestReductionDabordLaCausePuisLEquipe336(t *testing.T) {
	back := func(team int, msgRunes int) ProjectMeta {
		tm := make([]string, team)
		for i := range tm {
			tm[i] = strings.Repeat(`\`, 64) // 64 caractères, écrits 128 octets (échappés) : fait grossir l'état sans être refusés
		}
		f := ProjectFail{Kind: "other", Msg: "cause-tete " + strings.Repeat("€", msgRunes-11), At: time.Now().UTC()}
		s, err := BuildClMeta(ProjectMeta{Seen: time.Now().UTC(), Team: tm, Fail: &f})
		if err != nil {
			t.Fatalf("BuildClMeta : %v", err)
		}
		if len(s) > maxUserMeta {
			t.Fatalf("%d octets > 4 Kio", len(s))
		}
		m, err := ParseProjectState([]byte(s))
		if err != nil || m.Fail == nil || !strings.HasPrefix(m.Fail.Msg, "cause-tete") {
			t.Fatalf("cause perdue : %+v %v", m.Fail, err)
		}
		return m
	}
	// la cause seule déborde : coupée à 120, l'équipe est gardée
	if m := back(24, 300); len(m.Team) != 24 || len([]rune(m.Fail.Msg)) > 121 {
		t.Errorf("équipe=%d cause=%d car. : attendu équipe gardée et cause ≤ 120", len(m.Team), len([]rune(m.Fail.Msg)))
	}
	// la cause à 120 ne suffit pas : l'équipe est vidée, la cause reste
	if m := back(31, 300); len(m.Team) != 0 {
		t.Errorf("équipe=%d : attendu vidée quand la cause à 120 caractères ne suffit pas", len(m.Team))
	}
	// un état qui tient n'est jamais réduit
	if m := back(2, 300); len(m.Team) != 2 || len([]rune(m.Fail.Msg)) != 300 {
		t.Errorf("état qui tient réduit : équipe=%d cause=%d", len(m.Team), len([]rune(m.Fail.Msg)))
	}
}

// Date de sortie absente (« 0001-01-01… », vide, illisible) : la cause relue est gardée, SANS date.
func TestStoppedFailSansDateSiSortieAbsente336(t *testing.T) {
	unixOnly(t)
	for name, fin := range map[string]string{"nulle": "0001-01-01T00:00:00Z", "vide": "", "illisible": "hier soir"} {
		dir := t.TempDir()
		script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
case "$1" in
  inspect) case "$*" in *FinishedAt*) echo "` + fin + `" ;; *) echo true ;; esac ;;
  logs) printf '` + bootMarker + `x\nsetup en échec : commande 1/1 (exit 1)\n' ;;
esac
exit 0
`
		_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755)
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		f := Engine{rcBackend(t)}.StoppedFail("cl-x")
		if f == nil || !strings.Contains(f.Msg, "setup en échec") {
			t.Errorf("%s : cause non relue : %+v", name, f)
			continue
		}
		if !f.At.IsZero() {
			t.Errorf("%s : date %v pour une sortie sans date lisible (attendu sans date)", name, f.At)
		}
	}
}
