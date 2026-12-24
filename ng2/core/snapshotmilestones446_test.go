package core

import (
	"fmt"
	"strings"
	"testing"
)

// #446 / P5 — le champ `milestones` de l'instantané du compagnon (contracts/companion-snapshot.md §5) : contenu brut + mtime ; absent ou irrégulier : champ omis, JAMAIS une erreur
// de l'instantané du projet.

const snapCard446 = "@@CARD\n\n@@END\n"

func snapOut446(blocks ...string) []byte {
	return []byte(snapMagic + "\n" + strings.Join(blocks, "") + snapCard446)
}

func TestParseSnapshot446Milestones(t *testing.T) {
	body := `{"schema":1,"repo":"o/r"}`
	s, err := parseSnapshot(snapOut446(fmt.Sprintf("@@M %d 1800000000\n%s\n", len(body), body)))
	if err != nil {
		t.Fatalf("instantané avec @@M : %v", err)
	}
	if string(s.Milestones) != body || s.MilestonesMtime != 1800000000 {
		t.Errorf("Milestones = %q mtime %d", s.Milestones, s.MilestonesMtime)
	}
}

func TestParseSnapshot446SansMilestones(t *testing.T) {
	s, err := parseSnapshot(snapOut446())
	if err != nil || s.Milestones != nil || s.MilestonesMtime != 0 {
		t.Errorf("sans @@M : (%q, %d, %v), attendu champ omis, sans erreur", s.Milestones, s.MilestonesMtime, err)
	}
}

// Le bloc @@M ne perturbe pas les fichiers du projet (@@F) qui le précèdent ou le suivent.
func TestParseSnapshot446MilestonesEntreDesFichiers(t *testing.T) {
	body := `{"schema":1}`
	f := "@@F .claude-launcher/env.json 2\n{}\n"
	if _, err := parseSnapshot(snapOut446(f, fmt.Sprintf("@@M %d 5\n%s\n", len(body), body))); err != nil {
		t.Errorf("@@F puis @@M : %v", err)
	}
	if _, err := parseSnapshot(snapOut446(fmt.Sprintf("@@M %d 5\n%s\n", len(body), body), f)); err != nil {
		t.Errorf("@@M puis @@F : %v", err)
	}
}

// Contrat : « absent ou trop gros : champ omis, jamais une erreur de l'instantané ». Un bloc @@M irrégulier (taille > 1 Mio, taille ou mtime illisibles, octets manquants)
// ne doit pas faire échouer la lecture du projet entier (les fichiers du projet, la carte, restent servis).
func TestParseSnapshot446MilestonesIrregulierJamaisUneErreur(t *testing.T) {
	cases := map[string]string{
		"taille > 1 Mio":   fmt.Sprintf("@@M %d 5\n%s\n", (1<<20)+1, "{}"),
		"taille illisible": "@@M abc 5\n{}\n",
		"mtime illisible":  "@@M 2 hier\n{}\n",
		"octets manquants": "@@M 50 5\n{}\n",
	}
	for name, blk := range cases {
		s, err := parseSnapshot(snapOut446(blk))
		if err != nil {
			t.Errorf("%s : instantané en erreur (%v), attendu champ milestones omis", name, err)
			continue
		}
		if s.Milestones != nil {
			t.Errorf("%s : milestones = %q, attendu omis", name, s.Milestones)
		}
	}
}

// ── robustesse du saut de bloc : jamais de désynchronisation des blocs voisins ──────────────────────────────────────────────────────────────────────────

const env446 = "@@F .claude-launcher/env.json 7\n{\"a\":1}\n"

// Un contenu VALIDE qui porte « @@ » (au milieu d'un titre, voire un faux marqueur sur sa propre ligne) est lu par sa TAILLE : octets intacts, blocs suivants justes.
func TestParseSnapshot446ContenuValideContenantDesMarqueurs(t *testing.T) {
	bodies := map[string]string{
		"@@ dans un titre":                `{"schema":1,"repo":"o/r","milestones":[{"title":"v1 @@M 9 9 @@F x 1"}]}`,
		"faux marqueurs en tête de ligne": "{\"t\":\"a\n@@CARD\n@@END\n@@F .claude-launcher/env.json 1\nZ\n@@M 1 1\"}",
	}
	for name, body := range bodies {
		s, err := parseSnapshot(snapOut446(fmt.Sprintf("@@M %d 1800000000\n%s\n", len(body), body), env446))
		if err != nil {
			t.Errorf("%s : instantané en erreur : %v", name, err)
			continue
		}
		if string(s.Milestones) != body {
			t.Errorf("%s : contenu altéré : %q", name, s.Milestones)
		}
		if string(s.EnvJSON) != `{"a":1}` {
			t.Errorf("%s : fichier suivant désynchronisé : %q", name, s.EnvJSON)
		}
	}
}

// Un bloc IRRÉGULIER, suivi d'autres blocs : champ omis, et le reste de l'instantané (fichiers, carte) reste exact.
func TestParseSnapshot446BlocIrregulierSuiviDAutresBlocs(t *testing.T) {
	cases := map[string]string{
		"mtime illisible":              "@@M 2 hier\n{}\n",
		"taille illisible":             "@@M deux 5\n{}\n",
		"taille > 1 Mio":               fmt.Sprintf("@@M %d 5\n{}\n", (1<<20)+1),
		"taille mensongère (trop)":     "@@M 5000 5\n{}\n",
		"contenu sur plusieurs lignes": "@@M 12 5\n{}\nligne 2\nligne 3\n",
		"taille négative":              "@@M -3 5\n{}\n",
	}
	for name, blk := range cases {
		s, err := parseSnapshot(snapOut446(blk, env446))
		if err != nil {
			t.Errorf("%s : instantané en erreur : %v", name, err)
			continue
		}
		if s.Milestones != nil {
			t.Errorf("%s : milestones = %q, attendu omis", name, s.Milestones)
		}
		if string(s.EnvJSON) != `{"a":1}` {
			t.Errorf("%s : le bloc @@F suivant est perdu ou altéré : %q", name, s.EnvJSON)
		}
	}
}

// Un bloc irrégulier AVANT un bloc @@M valide : le valide est retenu ; un @@M valide puis un irrégulier : le valide reste.
func TestParseSnapshot446IrregulierPuisValideEtInversement(t *testing.T) {
	body := `{"schema":1,"repo":"o/r"}`
	ok := fmt.Sprintf("@@M %d 7\n%s\n", len(body), body)
	s, err := parseSnapshot(snapOut446("@@M 2 hier\n{}\n", ok, env446))
	if err != nil || string(s.Milestones) != body || s.MilestonesMtime != 7 || string(s.EnvJSON) != `{"a":1}` {
		t.Errorf("irrégulier puis valide : (%q, %d, %q, %v)", s.Milestones, s.MilestonesMtime, s.EnvJSON, err)
	}
	s, err = parseSnapshot(snapOut446(ok, "@@M 2 hier\n{}\n", env446))
	if err != nil || string(s.Milestones) != body || string(s.EnvJSON) != `{"a":1}` {
		t.Errorf("valide puis irrégulier : (%q, %q, %v)", s.Milestones, s.EnvJSON, err)
	}
}

// Un bloc irrégulier à la toute fin (juste avant la carte) : l'instantané reste lisible.
func TestParseSnapshot446BlocIrregulierJusteAvantLaCarte(t *testing.T) {
	if _, err := parseSnapshot(snapOut446(env446, "@@M 9 x\n{}\n")); err != nil {
		t.Errorf("bloc irrégulier avant @@CARD : %v", err)
	}
}
