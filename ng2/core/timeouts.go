package core

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Délais du démarrage d'un conteneur d'utilisateur (#328, P6) : `timeouts` de env.yaml, en secondes entières.
// Les délais fixes (stockage 60 s, outils 120 s, gh 90 s) ne sont pas réglables.
type timeoutSpec struct{ Def, Min, Max int }

var timeoutSpecs = map[string]timeoutSpec{
	"packages":      {300, 30, 1800},
	"setup_command": {300, 10, 1800},
	"setup":         {900, 30, 3600},
}

// EnvTimeouts : clés présentes seulement (clé absente = niveau moins précis, puis défaut).
type EnvTimeouts map[string]int

// UnmarshalYAML : entiers seulement, clés connues seulement.
func (t *EnvTimeouts) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("`timeouts` : une table clé: secondes est attendue (clés : %s)", timeoutKeyList())
	}
	m := EnvTimeouts{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		if _, ok := timeoutSpecs[k]; !ok {
			return fmt.Errorf("`timeouts.%s` : clé inconnue (%s)", clip(k), timeoutKeyList())
		}
		var x int
		if v.Kind != yaml.ScalarNode || v.Tag != "!!int" || v.Decode(&x) != nil {
			return fmt.Errorf("`timeouts.%s` : un entier (secondes) est attendu", k)
		}
		m[k] = x
	}
	*t = m
	return nil
}

func timeoutKeyList() string {
	return strings.Join([]string{"packages", "setup_command", "setup"}, ", ")
}

// Validate : bornes de chaque clé présente, et setup ≥ setup_command quand les deux sont là.
func (t EnvTimeouts) Validate() error {
	for _, k := range []string{"packages", "setup_command", "setup"} {
		v, ok := t[k]
		if !ok {
			continue
		}
		s := timeoutSpecs[k]
		if v < s.Min || v > s.Max {
			return fmt.Errorf("`timeouts.%s` : entre %d et %d secondes", k, s.Min, s.Max)
		}
	}
	return t.checkOrder()
}

func (t EnvTimeouts) checkOrder() error {
	if t.Effective("setup") < t.Effective("setup_command") {
		return fmt.Errorf("`timeouts.setup` (%d s) : doit être au moins `timeouts.setup_command` (%d s)", t.Effective("setup"), t.Effective("setup_command"))
	}
	return nil
}

// Effective : valeur de la clé, ou son défaut.
func (t EnvTimeouts) Effective(k string) int {
	if v, ok := t[k]; ok {
		return v
	}
	return timeoutSpecs[k].Def
}

// over : t complété par p, clé par clé — p (le plus précis) l'emporte.
func (t EnvTimeouts) over(p EnvTimeouts) EnvTimeouts {
	if len(t) == 0 && len(p) == 0 {
		return nil
	}
	m := EnvTimeouts{}
	for k, v := range t {
		m[k] = v
	}
	for k, v := range p {
		m[k] = v
	}
	return m
}

// Validate sur l'environnement fusionné (setup effectif ≥ setup_command effectif, bornes déjà tenues par niveau).
func (e EnvSpec) CheckTimeouts() error { return e.Timeouts.checkOrder() }

// TimeoutsEffective : les trois délais effectifs, dans l'ordre packages, setup_command, setup.
func (e EnvSpec) TimeoutsEffective() (packages, setupCommand, setup int) {
	return e.Timeouts.Effective("packages"), e.Timeouts.Effective("setup_command"), e.Timeouts.Effective("setup")
}

// UserReadyCeiling : plafond d'attente du launcher, en secondes (contrat §5 bis, étape 5) : 60 + 120 + 90 + packages +
// setup + 60 — 1 530 s avec les défauts.
func (e EnvSpec) UserReadyCeiling() int {
	p, _, s := e.TimeoutsEffective()
	return 60 + 120 + 90 + p + s + 60
}

// TimeoutsUserOnly : refus de `timeouts` dans l'env.yaml du launcher de l'admin (sans effet sur ses conteneurs).
const TimeoutsUserOnly = "`timeouts` : réservé aux conteneurs d'utilisateur"
