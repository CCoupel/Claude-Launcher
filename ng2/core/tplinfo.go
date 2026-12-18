package core

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// État du template par teammate (carte TEAM, #136) : version enregistrée de
// l'agent (agents.registry[].tag de .claude/project-config.json) comparée à la
// version du template du projet (#199),
// et compagnon projet. Même règle pour la coque Linux et l'interface native.

// Tpl* : TeamLine.TplState.
const (
	TplLineNone = ""     // projet sans registre, version ou cible inconnue : indicateur neutre
	TplLineOK   = "ok"   // copie à jour (version enregistrée = cible)
	TplLineLate = "late" // template de l'agent en retard
)

// TplInfo : ce que la carte sait du template du projet.
type TplInfo struct {
	Managed bool              // le projet porte un registre d'agents (agents.registry)
	Target  string            // version du template du projet (#199) ; "" si inconnue
	Files   map[string]string // nom d'agent → fichier compagnon existant (.claude/agents/…)
}

type tplEntry struct {
	at      time.Time
	managed bool
	target  string
	files   map[string]string
}

var tplCache = struct {
	sync.Mutex
	m map[string]tplEntry
}{m: map[string]tplEntry{}}

// ResetTplInfo : le projet est relu au prochain appel (compagnon créé, réécrit ou supprimé, #250).
func ResetTplInfo(proj string) {
	tplCache.Lock()
	delete(tplCache.m, proj)
	tplCache.Unlock()
}

// ReadTplInfo : état du template du projet. Les fichiers du projet (config,
// compagnons) sont relus au plus toutes les 60 s ; la version cible (petit
// fichier du cache du launcher) à chaque appel.
func ReadTplInfo(proj string) TplInfo {
	tplCache.Lock()
	e, ok := tplCache.m[proj]
	tplCache.Unlock()
	if !ok || time.Since(e.at) >= time.Minute {
		e = tplEntry{at: time.Now(), files: map[string]string{}}
		var cfg struct {
			Agents struct {
				Registry []struct{ Name string } `json:"registry"`
				Generic  []struct{ Name string } `json:"generic"`
			} `json:"agents"`
		}
		if b, err := os.ReadFile(filepath.Join(proj, ".claude", "project-config.json")); err == nil && json.Unmarshal(b, &cfg) == nil {
			e.managed = RegistryManaged(b)
		}
		agents := filepath.Join(proj, ".claude", "agents")
		has := func(f string) bool {
			st, err := os.Stat(filepath.Join(agents, f))
			return err == nil && st.Size() > 0
		}
		for _, r := range cfg.Agents.Registry {
			if r.Name == "generic" && len(cfg.Agents.Generic) > 0 {
				for _, g := range cfg.Agents.Generic {
					if f := "generic." + g.Name + ".md"; has(f) {
						e.files[g.Name] = f
					}
				}
				continue
			}
			if f := r.Name + ".md"; has(f) {
				e.files[r.Name] = f
			}
		}
		e.target = ProjectTemplateTag(proj)
		tplCache.Lock()
		tplCache.m[proj] = e
		tplCache.Unlock()
	}
	return TplInfo{Managed: e.managed, Target: e.target, Files: e.files}
}

// Apply complète les lignes de la carte : état du template, version cible et
// fichier compagnon. Sans registre, les lignes restent neutres.
func (ti TplInfo) Apply(lines []TeamLine) []TeamLine {
	for i := range lines {
		l := &lines[i]
		name := cmp.Or(l.Agent, registryName[l.Name], l.Name) // entrée du registre, pas le nom d'instance
		l.TplTarget = ti.Target
		l.CompanionFile = ti.Files[name]
		l.Companion = l.Companion || l.CompanionFile != ""
		switch {
		case !ti.Managed || l.Tag == "" || ti.Target == "":
			l.TplState = TplLineNone
		case l.Tag == ti.Target:
			l.TplState = TplLineOK
		case VersionNewer(l.Tag, ti.Target): // agent plus ancien que le projet
			l.TplState = TplLineLate
		default: // agent plus récent que le projet : neutre
			l.TplState = TplLineNone
		}
	}
	return lines
}

// RegistryManaged : le projet est géré par template quand sa configuration déclare un registre d'agents (agents.registry non vide) — règle UNIQUE de l'admin (ReadTplInfo) et des projets de conteneur (instantané du compagnon).
func RegistryManaged(config []byte) bool {
	var cfg struct {
		Agents struct {
			Registry []struct{ Name string } `json:"registry"`
		} `json:"agents"`
	}
	return json.Unmarshal(config, &cfg) == nil && len(cfg.Agents.Registry) > 0
}

// SnapshotTemplate : état et version du template d'un projet de conteneur, d'après son instantané (une seule source, ouvert ou non). Jamais de version inventée : tag absent → "".
// Sans registre : TplNone. Avec registre : version connue → à jour, ou en retard si le template adopté par ce launcher est strictement plus récent ; version inconnue → TplManaged.
func SnapshotTemplate(s ProjectSnapshot) (TemplateState, string) {
	if !RegistryManaged(s.Config) {
		return TplNone, ""
	}
	tag := s.TemplateTag()
	if tag == "" {
		return TplManaged, ""
	}
	if adopted := ReadTrim(TplVersionPath()); adopted != "" && VersionNewer(tag, adopted) {
		return TplOutdated, tag
	}
	return TplOK, tag
}
