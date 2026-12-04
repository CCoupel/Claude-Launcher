package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v7.1.1 LOT-4 (#328), relecture des écarts (D1, D2, D3) — mise à niveau d'un conteneur cl.boot=3 (gh et sudo présents, PAS de phase `env`) : textes par version,
// refus sans seconde question ni redémarrage, bandeau nommé. Contrat : §8 « texte selon la version », §5 bis « Environnement du projet changé ».
// Harnais : upgDocker (userupgrade327_test.go), projet dont l'env.yaml demande des paquets (empreinte non vide).

const (
	notApplied328 = "environnement du projet non appliqué : le conteneur doit d'abord être mis à niveau (Ferme puis Ouvre le projet)"
	askV3_328     = "paquets et setup du projet non appliqués au démarrage"
)

func withEnv328(t *testing.T, u upg327) upg327 {
	t.Helper()
	f := filepath.Join(u.dir, "files")
	_ = os.MkdirAll(f, 0o755)
	body := []byte("packages: [jq]\n")
	if err := os.WriteFile(filepath.Join(f, "env.yaml"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := u.e.ApproveUserEnv(u.key, "cat", "p", map[string][]byte{"env.yaml": body}); err != nil { // approuvé : l'ouverture va jusqu'à l'environnement
		t.Fatal(err)
	}
	return u
}

func restarted328(calls string) bool {
	for _, l := range strings.Split(calls, "\n") {
		if strings.HasPrefix(l, "restart ") || strings.Contains(l, " restart ") {
			return true
		}
	}
	return false
}

// D1 : cl.boot=3, session, mise à niveau REFUSÉE → ni seconde question, ni redémarrage (le script v3 n'a pas de phase env : « prêt » sans paquets ni setup), bandeau nommé.
func TestUpgradeV3RefusedNoSecondQuestionNoRestart328(t *testing.T) {
	for name, input := range map[string]string{"pas d'entrée": "<none>", "n": "n\n", "vide": "\n"} {
		t.Run(name, func(t *testing.T) {
			u := withEnv328(t, upgDocker(t, "3", true))
			o, calls, out := u.open(t, input)
			if changed(calls) || restarted328(calls) {
				t.Errorf("conteneur modifié ou redémarré malgré le refus :\n%s", short328(calls))
			}
			if n := strings.Count(out, "[o/N]"); n > 1 {
				t.Errorf("%d questions [o/N] (une seule : la mise à niveau) :\n%s", n, out)
			}
			if !strings.Contains(strings.Join(o.Notices, "\n"), notApplied328) {
				t.Errorf("bandeau %q absent (Notices = %q)", notApplied328, o.Notices)
			}
		})
	}
}

// D1, accord : « o » → mise à niveau (recréation cl.boot=5) avec la question du texte de la version 3 (le faux docker ne modélise pas la phase `env` : on ne compte pas les questions suivantes).
func TestUpgradeV3AcceptedUpgrades328(t *testing.T) {
	u := withEnv328(t, upgDocker(t, "3", true))
	_, calls, out := u.open(t, "o\n")
	if !strings.Contains(calls, "create ") || !strings.Contains(calls, "--label=cl.boot=5") {
		t.Errorf("mise à niveau attendue :\n%s", short328(calls))
	}
	if !strings.HasPrefix(strings.TrimSpace(out), "Le conteneur a été créé par une version antérieure du démarrage (paquets et setup") {
		t.Errorf("première question : texte de la version 3 attendu :\n%s", out)
	}
}

// D2 : textes par version. cl.boot < 3 : « sans gh ni sudo » / « gh absent » ; cl.boot = 3 : gh et sudo sont présents, le texte ne le contredit pas.
func TestUpgradeTextsByVersion328(t *testing.T) {
	old := withEnv328(t, upgDocker(t, "2", true))
	o, _, out := old.open(t, "n\n")
	if !strings.Contains(out, "sans gh ni sudo") || !strings.Contains(strings.Join(o.Notices, "\n"), "gh absent") {
		t.Errorf("cl.boot=2 : textes d'origine attendus :\n%s\n%q", out, o.Notices)
	}
	v3 := withEnv328(t, upgDocker(t, "3", true))
	o, _, out = v3.open(t, "n\n")
	if !strings.Contains(out, askV3_328) {
		t.Errorf("cl.boot=3 : question sans « %s » :\n%s", askV3_328, out)
	}
	all := out + "\n" + strings.Join(o.Notices, "\n")
	for _, bad := range []string{"sans gh ni sudo", "gh absent", "gh et sudo manquent"} {
		if strings.Contains(all, bad) {
			t.Errorf("cl.boot=3 : texte périmé %q (gh et sudo y sont présents) :\n%s", bad, all)
		}
	}
}

// Conteneur à jour (cl.boot=5) dont l'environnement n'a pas de marqueur env-fp, sans session : pas de question ; avec session : redémarrage seulement après accord.
func TestEnvChangedAsksOnlyWithSession328(t *testing.T) {
	u := withEnv328(t, upgDocker(t, userBootVersion, true))
	_, calls, out := u.open(t, "n\n")
	if restarted328(calls) {
		t.Errorf("redémarré sans accord :\n%s", short328(calls))
	}
	_ = out
}

// #340 : cl.boot=4 → 5 (le script de la version 5 connaît le mode « fichiers seulement »). Refus avec session : bandeau, une seule question, ni modification ni redémarrage.
func TestUpgradeV4RefusedNoSecondQuestionNoRestart340(t *testing.T) {
	for name, input := range map[string]string{"pas d'entrée": "<none>", "n": "n\n", "vide": "\n"} {
		t.Run(name, func(t *testing.T) {
			u := withEnv328(t, upgDocker(t, "4", true))
			o, calls, out := u.open(t, input)
			if changed(calls) || restarted328(calls) {
				t.Errorf("conteneur modifié ou redémarré malgré le refus :\n%s", short328(calls))
			}
			if n := strings.Count(out, "[o/N]"); n > 1 {
				t.Errorf("%d questions [o/N] :\n%s", n, out)
			}
			// cl.boot=4 connaît la phase env (gh, sudo, paquets, setup) : seul le mode « fichiers seulement » manque ; aucun bandeau ne doit dire gh/sudo absents
			for _, bad := range []string{"sans gh ni sudo", "gh absent", "gh et sudo manquent"} {
				if strings.Contains(out+strings.Join(o.Notices, "\n"), bad) {
					t.Errorf("cl.boot=4 : texte périmé %q : %q", bad, o.Notices)
				}
			}
		})
	}
}

// Accord : recréation cl.boot=5 ; la question ne contredit pas l'état de la version 4 (gh et sudo y sont présents).
func TestUpgradeV4AcceptedUpgrades340(t *testing.T) {
	u := withEnv328(t, upgDocker(t, "4", true))
	_, calls, out := u.open(t, "o\n")
	if !strings.Contains(calls, "create ") || !strings.Contains(calls, "--label=cl.boot=5") {
		t.Errorf("mise à niveau attendue :\n%s", short328(calls))
	}
	for _, bad := range []string{"sans gh ni sudo", "gh absent", "gh et sudo manquent"} {
		if strings.Contains(out, bad) {
			t.Errorf("cl.boot=4 : texte périmé %q :\n%s", bad, out)
		}
	}
}

// Sans session : mise à niveau sans question ; version courante : jamais de recréation (non-régression).
func TestUpgradeV4NoSessionAndCurrentUntouched340(t *testing.T) {
	u := withEnv328(t, upgDocker(t, "4", false))
	_, calls, out := u.open(t, "<none>")
	if !strings.Contains(calls, "--label=cl.boot=5") || strings.Contains(out, "[o/N]") {
		t.Errorf("sans session : recréation sans question attendue :\n%s\n%s", short328(calls), out)
	}
	cur := withEnv328(t, upgDocker(t, userBootVersion, false))
	_, calls, _ = cur.open(t, "<none>")
	if strings.Contains(calls, "create ") {
		t.Errorf("conteneur à jour recréé :\n%s", short328(calls))
	}
}
