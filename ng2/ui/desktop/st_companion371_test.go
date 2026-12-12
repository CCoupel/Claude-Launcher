package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #363 / #371 (maquette M1 B) : ligne « Compagnon » de la fiche, pastille 📂, état « volume non partagé », bouton Recréer.
func TestInterfaceCompagnon371(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{
		"function stCompanionRow(b)", "'Compagnon', stCompanionRow(b)", "backendCompanionRecreate",
		"📂", "⚠ volume non partagé", "installation des outils standard…", "outils standard non installés",
		"— non créé (backend refusé)", "↻ Recréer", "suppression des projets refusée tant que git manque",
	} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
	if strings.Contains(st, ".claude visible") || strings.Contains(st, "claudeVisible") {
		t.Error("v8 (P5) : plus de repli « moteur ancien », donc plus de ligne « .claude visible »")
	}
	if strings.Contains(st, "innerHTML") && strings.Contains(st[strings.Index(st, "function stCompanionRow"):strings.Index(st, "function stStateCell")], "innerHTML") {
		t.Error("le compagnon ne doit jamais passer par innerHTML (messages du serveur)")
	}
}

// Revue cycle 1 : pas de libellé « outils » en doublon ni « ? », machine du compagnon affichée, actions refusées nommées.
func TestInterfaceCompagnon371Revue(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"(c.missing || []).length ? 'outils standard non installés : '", "' · machine ' + c.machine", "Ouvrir, réglages, création et suppression sont refusés."} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
	if strings.Contains(st, "|| '?') + (c.msg") {
		t.Error("libellé outils : doublon avec msg")
	}
}

// Champs since / retryAt de backendStates.companion (dev-backend, #371) : « depuis N j » et « nouvel essai dans N min ».
func TestInterfaceCompagnon371Duree(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"c.since && stDepuis(c.since)", "c.retryAt", "' · nouvel essai dans '", "'✗ Backend refusé' + (rs.since ? stDepuis(rs.since)"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

// kind « crashloop » (tué / redémarré en boucle) : pastille 📂 rouge, cause nommée, « ↻ Recréer » proposé.
func TestInterfaceCompagnon371Crashloop(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"s.companion.kind === 'crashloop'", "function stCompanionDot(s)", "'t-red', ' 📂'"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

// starting avec msg (pod illisible, droit « get pods ») : la cause est affichée ; retryAt seulement quand le serveur le fournit.
func TestInterfaceCompagnon371StartingMsg(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"if (c.msg) { tone = 't-yellow'; extra += ' · ' + c.msg; }", "c.retryAt ? Math.max"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

// Cosmétique LOT-2.1 reportée (#372) : « depuis » jamais pendu ni « à l'instant », cellule État jamais « ⚠ » vide.
func TestInterfaceCompagnon371Cosmetique(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"function stDepuis(iso)", "depuis moins de 2 min", "s.ok === true || s.state === 'ok'", "état inconnu"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
	if strings.Contains(st, "fmtAge(c.since).replace") || strings.Contains(st, "fmtAge(rs.since).replace") {
		t.Error("« depuis » doit passer par stDepuis")
	}
}

// Comportement réel (node) des cosmétiques reportées #372 : « depuis », « nouvel essai », cellule État.
func TestCompagnonCosmetique372Node(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "companion_cosmetic372.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("cosmétiques compagnon : %v\n%s", err, out)
	}
}
