package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #281 puis rév. 3 (#304, CHANGELOG [20261202] BREAKING) : gh est un outil REQUIS, installé avec tmux git curl avant « prêt » ; plus de passe « au mieux » après ready.
// Ces tests passent par le script COMPLET (harnais bsRun) : ils ne dépendent pas de la forme interne du script.

// mkTools : corps d'un faux gestionnaire de paquets qui « installe » les outils nommés dans l'argv (crée un faux exécutable à côté du faux gestionnaire), sauf ceux de failing.
func mkTools(name string, failing ...string) string {
	fail := ""
	for _, f := range failing {
		fail += ` case "$a" in ` + f + `) rc=100 ;; esac;`
	}
	return `echo "` + name + ` $*" >> "$(dirname "$0")/../pm.log"
rc=0
for a in "$@"; do ` + fail + ` case "$a" in tmux|git|curl|gh|sudo|github-cli) [ "$rc" = 0 ] && { n="$a"; [ "$a" = github-cli ] && n=gh; printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/$n"; chmod +x "$(dirname "$0")/$n"; } ;; esac; done
exit $rc`
}

func pmLog(r bs313Res) string {
	b, _ := os.ReadFile(filepath.Join(r.root, "pm.log"))
	return string(b)
}

var noTools = map[string]string{"tmux": "-", "git": "-", "curl": "-", "gh": "-", "sudo": "-"}

func withFake(base map[string]string, extra map[string]string) map[string]string {
	m := map[string]string{}
	for k, v := range base {
		m[k] = v
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// Tout manque, dépôts joignables : tmux git curl gh sudo installés, rien ne manque, un seul apt-get update (l'index est réutilisé pour gh).
func TestBootstrapInstallsAllRequiredTools281(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: withFake(noTools, map[string]string{"apt-get": mkTools("apt-get")}), Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	for _, c := range []string{"tmux", "git", "curl", "gh", "sudo"} {
		if _, err := os.Stat(filepath.Join(r.root, "bin", c)); err != nil {
			t.Errorf("%s non installé :\n%s", c, pmLog(r))
		}
	}
	if m := markerOf(r); m != "" {
		t.Errorf("tools-missing posé : %q", m)
	}
	if n := strings.Count(pmLog(r), " update "); n != 1 {
		t.Errorf("%d « apt-get update » (1 partagé attendu : l'index est réutilisé pour gh)\n%s", n, pmLog(r))
	}
}

// Dépôts injoignables : le script de démarrage ne PLANTE jamais (exit 0, le launcher refuse), tous les outils manquants sont nommés.
func TestBootstrapOfflineNeverFailsNamesMissingTools281(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: withFake(noTools, map[string]string{"apt-get": `echo "apt-get $*" >> "$(dirname "$0")/../pm.log"; exit 100`}), Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("le démarrage ne doit pas échouer pour un outil : %v\n%s", r.err, r.out)
	}
	m := markerOf(r)
	for _, c := range []string{"tmux", "git", "curl", "gh", "sudo"} {
		if !strings.Contains(m, c) {
			t.Errorf("%s non nommé dans tools-missing : %q", c, m)
		}
	}
	if !strings.Contains(pmLog(r), "update") {
		t.Errorf("rien tenté :\n%s", pmLog(r))
	}
}

// gh échoue seul : tmux, git, curl restent installés (traités indépendamment), seul gh est nommé manquant.
func TestBootstrapGhFailureDoesNotBlockOtherTools281(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: withFake(map[string]string{"tmux": "-", "git": "-", "curl": "-", "gh": "-"}, map[string]string{"apt-get": mkTools("apt-get", "gh")}), Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	for _, c := range []string{"tmux", "git", "curl"} {
		if _, err := os.Stat(filepath.Join(r.root, "bin", c)); err != nil {
			t.Errorf("%s non installé alors que seul gh a échoué", c)
		}
	}
	m := markerOf(r)
	if !strings.Contains(m, "gh") || strings.Contains(m, "tmux") || strings.Contains(m, "git ") || strings.Contains(m, "curl") {
		t.Errorf("tools-missing = %q (gh seul attendu)", m)
	}
}

// apk : paquet github-cli ; dnf : paquet gh.
func TestBootstrapGhApkAndDnf281(t *testing.T) {
	for _, tc := range []struct{ pm, want string }{{"apk", "github-cli"}, {"dnf", "gh"}} {
		r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: withFake(map[string]string{"apt-get": "-", "gh": "-"}, map[string]string{tc.pm: mkTools(tc.pm)}), Setup: ghSetup(nil)})
		if r.err != nil {
			t.Fatalf("%s : %v\n%s", tc.pm, r.err, r.out)
		}
		found := false
		for _, l := range strings.Split(pmLog(r), "\n") {
			if strings.Contains(l, "install") || strings.Contains(l, " add ") {
				for _, f := range strings.Fields(l) {
					found = found || f == tc.want
				}
			}
		}
		if !found {
			t.Errorf("%s : paquet %s attendu :\n%s", tc.pm, tc.want, pmLog(r))
		}
	}
}

// Le script de démarrage du conteneur embarque la chaîne d'outils, sans changer l'abandon des privilèges.
func TestBootstrapEmbarqueLesOutils281(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	if !strings.Contains(s, "command -v gh") || !strings.Contains(s, "github-cli") || strings.Contains(s, "%!") {
		t.Errorf("chaîne d'outils absente ou mal formatée du bootstrap")
	}
	if !strings.Contains(s, "setpriv --reuid=2000") {
		t.Error("abandon des privilèges absent")
	}
}
