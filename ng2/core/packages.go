package core

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Format unique des paquets (#328, LOT-4) : `packages` est une liste d'entrées `[gestionnaire:]nom`. Un seul analyseur
// (ParsePackages) pour l'admin et pour l'utilisateur, deux profils :
//
//   - PkgStrict (utilisateur) : une entrée = un paquet (aucune espace), préfixe obligatoirement connu s'il y a un « : »,
//     nom selon une liste fermée de caractères (jamais d'option passée au gestionnaire : pas de « - » en tête, ni « = »,
//     ni « : »), 64 entrées au plus. Seule barrière avant le script root : la même expression existe côté sh.
//   - PkgLoose (admin, de confiance) : chaîne à espaces découpée (avertissement), préfixe reconnu seulement s'il s'agit
//     d'un gestionnaire connu — sinon toute l'entrée est le nom (`libc6:i386`, `jq=1.6`).
//
// Forme canonique : `nom` ou `gestionnaire:nom` (alias yum / microdnf → dnf).
type PkgProfile int

const (
	PkgStrict PkgProfile = iota
	PkgLoose
)

// MaxUserPackages : entrées au plus (profil strict), après fusion.
const MaxUserPackages = 64

// PkgManagers : gestionnaires admis comme préfixe, alias compris.
var pkgManagerAlias = map[string]string{"apt": "apt", "apk": "apk", "dnf": "dnf", "zypper": "zypper", "yum": "dnf", "microdnf": "dnf"}

// pkgNameStrict : nom de paquet d'un utilisateur — liste fermée.
var pkgNameStrict = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9+._-]{0,98}[A-Za-z0-9])?$`)

// PkgParsed : résultat de ParsePackages.
type PkgParsed struct {
	Entries   []string // formes canoniques, ordre gardé, sans doublon
	Warnings  []string
	Converted bool // packages_by_manager lu (obsolète) et converti
}

// ParsePackagesObsolete : texte de l'avertissement de migration.
const ParsePackagesObsolete = "`packages_by_manager` est obsolète : utilise `packages: [apt:gh, apk:github-cli, …]`"

// ParsePackages analyse les `packages` d'UN niveau (commun, template ou projet) et son `packages_by_manager` : chaque
// `clé: [noms]` devient `clé:nom`, à la suite des `packages` de ce niveau.
func ParsePackages(entries []string, byManager map[string][]string, profile PkgProfile) (PkgParsed, error) {
	var out PkgParsed
	seen := map[string]bool{}
	add := func(c string) {
		if !seen[c] {
			seen[c] = true
			out.Entries = append(out.Entries, c)
		}
	}
	one := func(raw string, forceMgr string) error {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return nil
		}
		if strings.ContainsAny(raw, " \t\r\n") {
			if profile == PkgStrict {
				return fmt.Errorf("packages : « %s » : une entrée = un paquet ; écris une ligne par paquet", clip(raw))
			}
			out.Warnings = append(out.Warnings, "packages : « "+clip(raw)+" » découpé en plusieurs paquets (une entrée = un paquet)")
			for _, w := range strings.Fields(raw) {
				if err := parseOnePkg(w, forceMgr, profile, add, &out.Warnings); err != nil {
					return err
				}
			}
			return nil
		}
		return parseOnePkg(raw, forceMgr, profile, add, &out.Warnings)
	}
	for _, e := range entries {
		if err := one(e, ""); err != nil {
			return out, err
		}
	}
	keys := make([]string, 0, len(byManager))
	for k := range byManager {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(byManager[k]) == 0 {
			continue
		}
		out.Converted = true
		m, ok := pkgManagerAlias[k]
		if !ok {
			if profile == PkgStrict {
				return out, fmt.Errorf("packages_by_manager : gestionnaire inconnu « %s » (admis : apt, apk, dnf, zypper)", clip(k))
			}
			out.Warnings = append(out.Warnings, "packages_by_manager : gestionnaire « "+clip(k)+" » inconnu, ignoré")
			continue
		}
		for _, n := range byManager[k] {
			if err := one(n, m); err != nil {
				return out, err
			}
		}
	}
	if out.Converted {
		out.Warnings = append(out.Warnings, ParsePackagesObsolete)
	}
	if profile == PkgStrict && len(out.Entries) > MaxUserPackages {
		return out, fmt.Errorf("packages : %d entrées, %d au plus", len(out.Entries), MaxUserPackages)
	}
	return out, nil
}

func clip(s string) string {
	if len(s) > 60 {
		return s[:60] + "…"
	}
	return s
}

// parseOnePkg : une entrée sans espace. forceMgr : gestionnaire imposé (packages_by_manager).
func parseOnePkg(w, forceMgr string, profile PkgProfile, add func(string), warns *[]string) error {
	mgr, name := forceMgr, w
	if i := strings.IndexByte(w, ':'); i >= 0 {
		if m, ok := pkgManagerAlias[w[:i]]; ok {
			if forceMgr != "" {
				return fmt.Errorf("packages_by_manager : « %s » : préfixe inutile", clip(w))
			}
			mgr, name = m, w[i+1:]
		} else if profile == PkgStrict && forceMgr == "" {
			return fmt.Errorf("packages : « %s » : gestionnaire inconnu « %s » (admis : apt, apk, dnf, zypper)", clip(w), clip(w[:i]))
		}
	}
	if name == "" {
		return fmt.Errorf("packages : « %s » : nom de paquet vide", clip(w))
	}
	if profile == PkgStrict && !pkgNameStrict.MatchString(name) {
		return fmt.Errorf("packages : « %s » : nom de paquet invalide (lettres, chiffres, + . _ - ; pas d'option, de version ni d'architecture)", clip(w))
	}
	if profile == PkgStrict {
		for _, x := range []string{".deb", ".rpm", ".apk"} {
			if strings.HasSuffix(strings.ToLower(name), x) {
				return fmt.Errorf("packages : « %s » : un nom de paquet ne se termine pas par %s (fichier de paquet)", clip(w), x)
			}
		}
	}
	if mgr != "" {
		add(mgr + ":" + name)
	} else {
		add(name)
	}
	return nil
}

// MergePackages : union ordonnée de niveaux déjà canoniques (commun → template → projet), doublons retirés sur la
// forme canonique ; plafond de 64 entrées après fusion (profil strict).
func MergePackages(profile PkgProfile, levels ...[]string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, l := range levels {
		for _, e := range l {
			if !seen[e] {
				seen[e] = true
				out = append(out, e)
			}
		}
	}
	if profile == PkgStrict && len(out) > MaxUserPackages {
		return out, fmt.Errorf("packages : %d entrées après fusion, %d au plus", len(out), MaxUserPackages)
	}
	return out, nil
}

// ResolvePackages : noms à installer pour le gestionnaire mgr (apt, apk, dnf, zypper) — entrées sans préfixe ou
// préfixées par ce gestionnaire ; doublons retirés sur le nom (`gh` + `apt:gh` → un seul `gh`). Même règle que
// cl_pkgs_for (pkgresolve.sh) : tout préfixe non connu fait partie du nom (profil souple de l'admin).
func ResolvePackages(entries []string, mgr string) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range entries {
		n := e
		if i := strings.IndexByte(e, ':'); i >= 0 {
			if m, ok := pkgManagerAlias[e[:i]]; ok {
				if m != mgr {
					continue
				}
				n = e[i+1:]
			}
		}
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
