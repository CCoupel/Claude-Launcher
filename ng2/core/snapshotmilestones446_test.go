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
