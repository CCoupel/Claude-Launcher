package core

import (
	"regexp"
	"strings"
	"testing"
)

// #348 : CHAQUE refus que le script de démarrage peut émettre (message écrit sur la sortie d'erreur suivi de « exit 1 », ou construit dans « m="…" » puis écrit) commence par un préfixe reconnu par
// pickBootRefusal — sinon le launcher ne voit jamais la raison de la sortie du conteneur (boucle de relance k8s silencieuse). Un nouveau refus du script sans entrée dans bootRefusalPrefixes fait échouer ce test.
func TestBootRefusalsRecognized348(t *testing.T) {
	script := UserBootstrapScript(1000, 1000)
	echoRe := regexp.MustCompile(`echo "([^"]*)" >&2`)
	mRe := regexp.MustCompile(`\bm="([^"]*)"`)
	n := 0
	check := func(where, msg string) {
		n++
		lit := msg
		if i := strings.IndexAny(lit, "$%"); i >= 0 {
			lit = lit[:i]
		}
		log := bootMarker + "x\n" + msg + "\n"
		if got := pickBootRefusal(log); got == "" {
			t.Errorf("refus du script non reconnu par pickBootRefusal (%s) : %q", where, clip(msg))
		}
	}
	for _, line := range strings.Split(script, "\n") {
		if !strings.Contains(line, "exit 1") && !mRe.MatchString(line) {
			continue
		}
		for _, m := range echoRe.FindAllStringSubmatchIndex(line, -1) {
			if line[m[2]:m[3]] == "$m" {
				continue // relais d'un message construit : vérifié via « m="…" »
			}
			if strings.Contains(line[m[1]:], "exit 1") { // message suivi d'une sortie : un refus
				check("echo >&2", line[m[2]:m[3]])
			}
		}
		for _, m := range mRe.FindAllStringSubmatch(line, -1) {
			check("m=", m[1])
		}
	}
	if n < 10 {
		t.Fatalf("seulement %d refus trouvés dans le script : l'analyse du test est cassée", n)
	}
}

// F11 (#348) : une ligne de refus forgée (ESC, CR, BEL, 32 Kio) rend un texte propre et borné ; préfixe de refus et nom du paquet fautif conservés.
func TestBootRefusalSanitized348F11(t *testing.T) {
	forged := "paquets introuvables dans les dépôts (nom exact) : zz-fautif \x1b[31m\a\r" + strings.Repeat("A", 32<<10)
	got := pickBootRefusal(bootMarker + "x\n" + forged + "\n")
	if !strings.HasPrefix(got, refusalPkgUnknown) || !strings.Contains(got, "zz-fautif") {
		t.Errorf("préfixe ou nom du paquet perdu : %.120q", got)
	}
	if len([]rune(got)) > 300 {
		t.Errorf("non borné : %d caractères", len([]rune(got)))
	}
	for _, r := range got {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			t.Fatalf("caractère de contrôle %U conservé : %.120q", r, got)
		}
	}
}
