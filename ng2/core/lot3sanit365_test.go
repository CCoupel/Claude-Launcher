package core

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// LOT-3 (#365) — assainissements et état : points 31 (caractères invisibles), masquage des options courtes -u/-p, F1 (noms secrets), 32 (réduction à 4 Kio), 33 (nil vs [] du cache).

// 31 : U+2028/2029 (séparateurs), U+200B–U+200D (largeur nulle), U+FEFF (BOM) ne sont jamais affichés ni rangés dans une cause : remplacés par des espaces.
func TestInvisiblesFiltres365(t *testing.T) {
	for _, r := range []rune{0x2028, 0x2029, 0x200B, 0x200C, 0x200D, 0xFEFF} {
		in := "a" + string(r) + "b"
		if got := SanitizeFailText(in); strings.ContainsRune(got, r) || got != "a b" {
			t.Errorf("SanitizeFailText(U+%04X) = %q (« a b » attendu)", r, got)
		}
		if got := SafeJobMessage(in); strings.ContainsRune(got, r) {
			t.Errorf("SafeJobMessage(U+%04X) = %q : caractère invisible conservé", r, got)
		}
		if got := NewProjectFail(in, time.Now()).Msg; strings.ContainsRune(got, r) {
			t.Errorf("NewProjectFail(U+%04X) = %q", r, got)
		}
		if !badTextRune(r) {
			t.Errorf("badTextRune(U+%04X) = faux", r)
		}
	}
	for _, r := range []rune{'a', 'é', ' ', '中', 0x2027, 0x200A, 0x2030, 0xFEFE} { // voisins légitimes : jamais filtrés
		if badTextRune(r) {
			t.Errorf("badTextRune(U+%04X) vrai : caractère légitime filtré", r)
		}
	}
}

// Masquage : une valeur secrète ne figure jamais dans un message d'état (options courtes -u / -p comprises) ni dans le détail d'une phase.
func TestMasqueSecretsOptionsCourtesEtNoms365(t *testing.T) {
	const s = "hunter2-S3CR3T"
	for name, in := range map[string]string{
		"-u user:pass":      "curl -u alice:" + s + " https://example.org",
		"-p valeur":         "mysql -u root -p " + s + " db",
		"-p collé":          "mysql -p" + s + " db",
		"pass=":             "pass=" + s,
		"passphrase":        "passphrase: " + s,
		"passphrase=":       "ssh-add passphrase=" + s,
		"pat=":              "pat=" + s,
		"cred=":             "cred=" + s,
		"sshpass -p":        "sshpass -p " + s + " ssh host",
		"sshpass -p collé":  "sshpass -p" + s + " ssh host",
		"echo secret |":     "echo " + s + " | sudo -S apt-get update",
		"echo 'secret' |":   "echo '" + s + "' | docker login --password-stdin",
		"echo \"secret\" |": "echo \"" + s + "\" | gpg --passphrase-fd 0",
		"majuscules":        "PASS=" + s + " PAT=" + s,
	} {
		t.Run(name, func(t *testing.T) {
			if got := SafeJobMessage(in); strings.Contains(got, s) {
				t.Errorf("SafeJobMessage(%q) = %q : secret visible", in, got)
			}
			if got := phaseDetail(in); strings.Contains(got, s) {
				t.Errorf("phaseDetail(%q) = %q : secret visible", in, got)
			}
			if got := maskPhaseSecrets(in); strings.Contains(got, s) {
				t.Errorf("maskPhaseSecrets(%q) = %q : secret visible", in, got)
			}
		})
	}
	// un texte ordinaire reste lisible (le masque ne dévore pas tout)
	if got := SafeJobMessage("installation de git et curl terminée"); got != "installation de git et curl terminée" {
		t.Errorf("texte ordinaire altéré : %q", got)
	}
}

// 32 : au-delà de 4 Kio, la cause est d'abord ramenée à 60 caractères AVANT de vider l'équipe : quand cela suffit, l'équipe est conservée.
func TestReductionMetaCauseA60AvantEquipe365(t *testing.T) {
	long := strings.Repeat("é", 300)
	mk := func(n int) ProjectMeta {
		team := make([]string, n)
		for i := range team {
			team[i] = fmt.Sprintf("membre-%04d", i)
		}
		f := ProjectFail{Kind: FailOther, Msg: long, At: time.Now().UTC()}
		return ProjectMeta{Team: team, Seen: time.Now().UTC(), Fail: &f}
	}
	size := func(m ProjectMeta, msgMax int) int { // taille avec la cause réduite à msgMax caractères
		f := *m.Fail
		if r := []rune(f.Msg); len(r) > msgMax {
			f.Msg = string(r[:msgMax-1]) + "…"
		}
		m.Fail = &f
		b, _ := json.Marshal(m)
		return len(b)
	}
	n := 0
	for ; n < 400; n++ { // plus petite équipe pour laquelle « cause à 120 » ne tient pas mais « cause à 60 » tient
		m := mk(n)
		if size(m, 120) > maxUserMeta && size(m, 60) <= maxUserMeta {
			break
		}
	}
	if n == 400 {
		t.Fatal("fixture : aucune taille d'équipe discriminante trouvée")
	}
	s, err := BuildClMeta(mk(n))
	if err != nil {
		t.Fatalf("BuildClMeta : %v", err)
	}
	var got ProjectMeta
	if err := json.Unmarshal([]byte(s), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Team) != n {
		t.Errorf("équipe vidée (%d → %d) alors que la cause à 60 caractères suffisait", n, len(got.Team))
	}
	if got.Fail == nil || len([]rune(got.Fail.Msg)) > 60 {
		t.Errorf("cause non ramenée à 60 caractères : %v", got.Fail)
	}
	if len(s) > maxUserMeta {
		t.Errorf("état de %d octets > 4 Kio", len(s))
	}
	// beaucoup plus grande équipe : la cause est réduite ET l'équipe vidée en dernier recours
	if s2, err := BuildClMeta(mk(n + 400)); err == nil && len(s2) > maxUserMeta {
		t.Errorf("état de %d octets accepté > 4 Kio", len(s2))
	}
}

// 33 : l'état d'un milestone relu depuis le cache JSON (nil) est égal à l'état en mémoire ([] vide) pour la comparaison de rafraîchissement — jamais de réécriture à chaque évènement.
func TestMsStateNilEtVideEgauxApresJSON365(t *testing.T) {
	mem := MsState{Kind: MsNone + 1, Phases: []MsPhase{}, Pending: []MsRow{}, At: time.Now()}
	b, err := json.Marshal(mem)
	if err != nil {
		t.Fatal(err)
	}
	var disk MsState
	if err := json.Unmarshal(b, &disk); err != nil {
		t.Fatal(err)
	}
	if !equalMsWithoutAt(mem, disk) {
		t.Errorf("états équivalents jugés différents (nil vs [] après JSON) :\nmémoire %#v\ndisque  %#v", mem.WithoutAt(), disk.WithoutAt())
	}
	disk.Blocked = 1
	if equalMsWithoutAt(mem, disk) {
		t.Error("états différents jugés égaux")
	}
}

func equalMsWithoutAt(a, b MsState) bool {
	return reflectDeepEqual(a.WithoutAt(), b.WithoutAt())
}

var reflectDeepEqual = reflect.DeepEqual
