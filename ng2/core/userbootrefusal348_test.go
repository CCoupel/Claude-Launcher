package core

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// #348 (K1/K2, GATE 4A) — le launcher doit RECONNAÎTRE chaque refus que le script de démarrage écrit sur sa sortie d'erreur ; sinon le conteneur redémarre en boucle sans que la
// raison n'atteigne la ligne du projet (paquet inexistant : « paquets introuvables dans les dépôts (nom exact) : … » n'était pas reconnu).

// Le message exact du paquet introuvable (K1).
func TestPickBootRefusalPackagesNotFoundExact348(t *testing.T) {
	msg := "paquets introuvables dans les dépôts (nom exact) : paquet-qui-nexiste-pas-328 — voir le journal /var/log/cl-install.log ; corrige la liste (Mes paramètres › Conteneurs ou env.yaml du projet)"
	got := pickBootRefusal("cl-boot 2026-12-04T10:00:00Z\n-- bruit\n" + msg + "\n")
	if got == "" || !strings.Contains(got, "paquet-qui-nexiste-pas-328") {
		t.Errorf("refus « paquets introuvables » non reconnu : %q", got)
	}
}

// Exhaustif : toute ligne de refus du script (écrite avec « >&2 » PUIS « exit » — les avertissements sans exit ne sont pas des refus) est reconnue par pickBootRefusal — le script est lu, pas recopié : un nouveau refus non déclaré fait échouer le test.
func TestPickBootRefusalRecognisesEveryScriptRefusal348(t *testing.T) {
	script := UserBootstrapScript(1000, 1000)
	var msgs []string
	for _, m := range regexp.MustCompile(`echo "([^"\n]+)"\s*>&2\s*;\s*exit`).FindAllStringSubmatch(script, -1) {
		msgs = append(msgs, m[1])
	}
	for _, m := range regexp.MustCompile(`\bm="([^"\n]+)"`).FindAllStringSubmatch(script, -1) { // refus construits dans $m puis « echo "$m" >&2 »
		msgs = append(msgs, m[1])
	}
	seen := 0
	for _, m := range msgs {
		if i := strings.IndexAny(m, "$`"); i >= 0 {
			m = m[:i]
		}
		m = strings.TrimSpace(m)
		if len(m) < 12 || strings.HasPrefix(m, "cl-boot") || strings.HasPrefix(m, "--") {
			continue
		}
		seen++
		if got := pickBootRefusal("cl-boot 2026-12-04T10:00:00Z\n" + m + "\n"); got == "" {
			t.Errorf("refus du script NON reconnu par pickBootRefusal (la raison n'atteindrait jamais la ligne du projet) : %q", m)
		}
	}
	if seen < 5 {
		t.Errorf("extraction trop pauvre (%d refus lus) : le test ne garde plus rien", seen)
	}
}

// Faux backend : le démarrage n'est jamais « prêt » et son journal porte le refus ; le launcher doit le rendre (erreur nommée), le ranger (recordFail), ARRÊTER le projet
// (jamais de boucle de relance) et ne rien redémarrer.
func refusalDock348(t *testing.T, line string) (e Engine, dir string) {
	t.Helper()
	unixOnly(t)
	e = Engine{rcBackend(t)}
	dir = t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "logs.out"), []byte("cl-boot 2026-12-04T10:00:00Z\nReading package lists...\n"+line+"\n"), 0o644)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
case "$1" in
  logs) cat "` + dir + `/logs.out" ;;
  inspect) case "$*" in *cl.boot*) echo 5 ;; *) echo true ;; esac ;;
  exec)
    case "$*" in
      *"test -f "*"/ready"*) exit 1 ;;
      *"cat "*"/phase") echo packages ;;
      *) : ;;
    esac ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e, dir
}

func TestBootRefusalNamedStoppedNoRelaunch348(t *testing.T) {
	for name, line := range map[string]string{
		"paquet inexistant":   "paquets introuvables dans les dépôts (nom exact) : paquet-qui-nexiste-pas-328 — voir le journal /var/log/cl-install.log ; corrige la liste (Mes paramètres › Conteneurs ou env.yaml du projet)",
		"paquet non installé": "paquets non installés : jq — voir le journal /var/log/cl-install.log ; corrige la liste (Mes paramètres › Conteneurs ou env.yaml du projet) ou rouvre le projet pour réessayer",
		"setup en échec":      "setup en échec : make (code 1) — voir le journal /var/log/cl-install.log ; le projet est conservé arrêté ; corrige le setup ou rouvre pour réessayer",
		"setup dépassé":       "setup en échec : sleep 999 (code 124) — voir le journal /var/log/cl-install.log ; le projet est conservé arrêté ; corrige le setup ou rouvre pour réessayer",
	} {
		t.Run(name, func(t *testing.T) {
			e, dir := refusalDock348(t, line)
			var recorded string
			ctx := withFailRecorder(context.Background(), func(m string) { recorded = m })
			_, err := e.waitUserReadyEnv(ctx, "cl-x", io.Discard, 20*time.Second, false)
			if err == nil || !strings.Contains(err.Error(), strings.Fields(line)[0]) {
				t.Fatalf("refus nommé attendu : %v", err)
			}
			if recorded == "" || !strings.Contains(recorded, strings.Fields(line)[0]) {
				t.Errorf("cause non rangée (recordFail) : %q", recorded)
			}
			b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
			c := string(b)
			if !strings.Contains(c, "stop cl-x") {
				t.Errorf("projet non arrêté après le refus :\n%s", short328(c))
			}
			if strings.Contains(c, "start ") || strings.Contains(c, "restart ") {
				t.Errorf("relance après un refus :\n%s", short328(c))
			}
		})
	}
}

// k8s : le refus arrête le projet (0 réplique) et ne supprime ni ne relance aucun pod.
func TestBootRefusalK8sScaleZeroNoRelaunch348(t *testing.T) {
	e, log := kubeFake340(t, `case "$*" in *"logs "*) printf 'cl-boot 2026-12-04T10:00:00Z\npaquets introuvables dans les dépôts (nom exact) : x — voir le journal\n' ;; *"get pod"*cl.boot*) printf 5 ;; *"get pod"*) printf Running ;; *exec*) case "$*" in *"test -f"*) exit 1 ;; *"/phase"*) echo packages ;; esac ;; esac`)
	var recorded string
	ctx := withFailRecorder(context.Background(), func(m string) { recorded = m })
	_, err := e.waitUserReadyEnv(ctx, e.ObjectName("cat", "p"), io.Discard, 20*time.Second, false)
	if err == nil || !strings.Contains(err.Error(), "paquets introuvables") {
		t.Fatalf("refus nommé attendu : %v", err)
	}
	if !strings.Contains(recorded, "paquets introuvables") {
		t.Errorf("cause non rangée : %q", recorded)
	}
	b, _ := os.ReadFile(log)
	c := string(b)
	if !strings.Contains(c, "--replicas=0") {
		t.Errorf("projet non arrêté (scale 0) :\n%s", c)
	}
	if strings.Contains(c, "delete pod") || strings.Contains(c, "--replicas=1") {
		t.Errorf("relance après un refus :\n%s", c)
	}
}
