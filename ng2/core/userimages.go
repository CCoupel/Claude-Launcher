package core

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Socles de l'UTILISATEUR (LOT-3.2, conformité) : « images: » et « defaults: {backend, image} » dans SON backends.yaml, comme l'administrateur dans le sien.
// Liste blanche : une image n'est jamais admise (création, env.yaml) que si elle figure dans la liste de l'utilisateur ou est l'image par défaut de la plateforme.

const maxUserImages = 20

// userImageBlock : « images » et « defaults » du backends.yaml proposé, validés ; vrai si TOUT est admis (échec fermé sinon).
func userImageBlockOK(f map[string]any) bool {
	// Seule la FORME (liste, clés connues) relève de R1 ; nombre, syntaxe et cohérence des socles sont des problèmes NOMMÉS (userImageProblems), jamais
	// un « réservé à un administrateur » muet. Une valeur invalide n'est de toute façon jamais admise par ImageChoices.
	if v, has := f["images"]; has && v != nil {
		if _, ok := v.([]any); !ok {
			return false
		}
	}
	if v, has := f["defaults"]; has && v != nil {
		d, ok := v.(map[string]any)
		if !ok {
			return false
		}
		for k := range d {
			if k != "backend" && k != "image" && k != "resources" && k != "run_as" { // #438 : ressources et utilisateur hérités (niveau U)
				return false // browser_paths, browser_server, desktop_web… : rubriques de l'administrateur
			}
		}
	}
	return true
}

// userImageProblems : problèmes de « images: » / « defaults: » du contenu proposé, avec leur raison.
func userImageProblems(content []byte) []ConfigProblem {
	var f struct {
		Backends map[string]any `yaml:"backends"`
		Images   []any          `yaml:"images"`
		Defaults map[string]any `yaml:"defaults"`
	}
	if yaml.Unmarshal(content, &f) != nil {
		return nil
	}
	var ps []ConfigProblem
	bad := func(key, msg string) {
		ps = append(ps, ConfigProblem{Line: keyLine(content, key), Severity: SevError, Message: msg})
	}
	if len(f.Images) > maxUserImages {
		bad("images", fmt.Sprintf("images : %d socles, la limite est de %d", len(f.Images), maxUserImages))
	}
	for _, x := range f.Images {
		s, ok := x.(string)
		if !ok {
			bad("images", "images : une référence d'image (texte) par entrée")
			break
		}
		if err := CheckUserImage(s); err != nil {
			bad("images", "images : "+err.Error())
			break
		}
	}
	for k, x := range f.Defaults {
		if k == "resources" || k == "run_as" {
			continue // validés ci-dessus (ParseUserDefaultsRes)
		}
		s, isStr := x.(string)
		switch {
		case !isStr:
			bad("defaults", "defaults."+k+" : texte attendu")
		case k == "backend":
			if _, ok := f.Backends[s]; !ok {
				bad("defaults", "defaults.backend désigne un backend inexistant")
			}
		case k == "image":
			if err := CheckUserImage(s); err != nil {
				bad("defaults", "defaults.image : "+err.Error())
			} else if len(f.Images) == 0 && s != UserDefaultImage() {
				bad("defaults", "defaults.image doit figurer dans la liste images (ou être l'image par défaut de la plateforme)")
			} else if len(f.Images) > 0 {
				in := false
				for _, x := range f.Images {
					if str, ok := x.(string); ok && str == s {
						in = true
					}
				}
				if !in {
					bad("defaults", "defaults.image doit figurer dans la liste images")
				}
			}
		default:
			bad("defaults", "defaults."+k+" : rubrique réservée à l'administrateur (seuls backend et image)")
		}
	}
	return ps
}

// ImageChoices : socles proposés à l'utilisateur (ses « images: » d'abord, puis l'image par défaut de la plateforme si elle n'y est pas), index de celui
// présélectionné (defaults.image, ajouté en tête s'il n'est pas dans la liste, comme l'admin ; sinon le premier) et backend par défaut (« » si aucun).
func (s Identity) ImageChoices() (images []string, def int, backend string) {
	var f struct {
		Images   []any `yaml:"images"`
		Defaults struct {
			Backend string `yaml:"backend"`
			Image   string `yaml:"image"`
		} `yaml:"defaults"`
	}
	if b, err := readBackendsConf(s.BackendsPath()); err == nil && (s.IsAdmin() || !UserAdminFields(b)) {
		_ = yaml.Unmarshal(b, &f)
	}
	seen := map[string]bool{}
	add := func(im string) {
		if im != "" && !seen[im] && CheckUserImage(im) == nil {
			seen[im] = true
			images = append(images, im)
		}
	}
	for _, x := range f.Images {
		if str, ok := x.(string); ok && len(images) < maxUserImages {
			add(str)
		}
	}
	plat := UserDefaultImage()
	add(plat)
	def = 0
	if d := f.Defaults.Image; d != "" && CheckUserImage(d) == nil {
		if !seen[d] {
			images = append([]string{d}, images...)
			seen[d] = true
		} else {
			for i, im := range images {
				if im == d {
					def = i
				}
			}
		}
	}
	return images, def, f.Defaults.Backend
}

// UserDefaultImageOf : image présélectionnée de l'utilisateur.
func (s Identity) UserDefaultImageOf() string {
	im, def, _ := s.ImageChoices()
	if def < 0 || def >= len(im) {
		return UserDefaultImage() // liste vide ou index hors bornes : jamais de panique, image par défaut de la plateforme
	}
	return im[def]
}

// ImageAllowed : l'image figure dans la liste blanche de l'utilisateur.
func (s Identity) ImageAllowed(img string) bool {
	if CheckUserImage(img) != nil {
		return false
	}
	ims, _, _ := s.ImageChoices()
	for _, im := range ims {
		if im == img {
			return true
		}
	}
	return false
}

// CheckUserEnvAllowed : env.yaml d'un projet d'utilisateur — image dans la liste blanche, ni « mounts » ni « local » (T5).
func CheckUserEnvAllowed(env EnvSpec, allowed []string) []OptionProblem {
	var ps []OptionProblem
	if env.Image != "" {
		ok := false
		for _, a := range allowed {
			ok = ok || a == env.Image
		}
		if err := CheckUserImage(env.Image); err != nil {
			ps = append(ps, prob("env.image", "", "invalid", err.Error()))
		} else if !ok {
			// §7 bis : image du projet absente de la liste (retirée depuis) — refus nommé, avec la façon d'en sortir
			msg := "image « " + env.Image + " » retirée de ta liste d'images : rajoute-la (Réglages › Défauts) ou choisis une autre image du projet"
			ps = append(ps, prob("env.image", "", "forbidden", msg))
		}
	}
	if len(env.Mounts) > 0 {
		ps = append(ps, prob("env.mounts", "", "forbidden", "« mounts » n'est pas admis sur un backend d'utilisateur"))
	}
	if len(env.Local) > 0 {
		ps = append(ps, prob("env.local", "", "forbidden", "« local » n'est pas admis sur un backend d'utilisateur"))
	}
	if len(env.Packages) > MaxUserPackages {
		ps = append(ps, prob("env.packages", "", "invalid", fmt.Sprintf("%d paquets après fusion, %d au plus", len(env.Packages), MaxUserPackages)))
	}
	if err := env.CheckTimeouts(); err != nil {
		ps = append(ps, prob("env.timeouts", "", "invalid", err.Error()))
	}
	if n := StepsBytes(env.Setup); n > maxSetupBytes {
		ps = append(ps, prob("env.setup", "", "invalid", "setup fusionné trop volumineux (32 Kio au plus)"))
	}
	for _, m := range CheckProjectEnvVars(env.Env, true) { // variables du projet (#285) : mêmes règles qu'EXTRA_ENVS
		ps = append(ps, prob("env.env", "", "forbidden", m))
	}
	return ps
}

// UserEnvProblems : problèmes de l'env.yaml proposé d'un projet d'utilisateur (template éventuel fusionné) : forme, image obligatoire, image dans la liste blanche,
// ni « mounts » ni « local » — sans jamais lire le disque du launcher ni ses backends.
func UserEnvProblems(project, template []byte, allowed []string, fallbackImage string) []ConfigProblem {
	files := map[string][]byte{"env.json": project}
	if len(strings.TrimSpace(string(template))) > 0 {
		files["env-template.json"] = template
	}
	if _, err := parseEnvFile(project, envFile); err != nil {
		return []ConfigProblem{problemFromErr(err, project, quotedNames(err.Error())...)}
	}
	e, err := userEnvFromFiles(files)
	if err != nil {
		return []ConfigProblem{{Severity: SevError, Message: err.Error()}}
	}
	var ps []ConfigProblem
	if e.Image == "" && fallbackImage != "" {
		e.Image = fallbackImage // sans image dans les fichiers : celle du projet (son conteneur) fait foi
	}
	if e.Image == "" {
		ps = append(ps, ConfigProblem{Severity: SevError, Message: "« image » manquante (ni dans env.yaml ni dans env-template.yaml)"})
	}
	for _, p := range CheckUserEnvAllowed(e, allowed) {
		ps = append(ps, ConfigProblem{Line: lineOf(project, "image"), Severity: SevError, Message: p.Msg})
	}
	sortProblems(ps)
	return ps
}

// userResProblems : « defaults.resources » et « defaults.run_as » du contenu proposé (#438, niveau U) — refus nommés par chemin (defaults.resources.pod.limits.cpu) ; pour tous les
// identités (l'admin est un utilisateur comme un autre, ADR 0003). Identité du hub (P7) : defaults.run_as refusé nommément (Cat « hub »).
func (s Identity) userResProblems(content []byte) []ConfigProblem {
	var f struct {
		Defaults map[string]any `yaml:"defaults"`
	}
	if yaml.Unmarshal(content, &f) != nil || f.Defaults == nil {
		return nil
	}
	u, ps := ParseUserDefaultsRes(f.Defaults)
	var out []ConfigProblem
	for _, p := range ps {
		out = append(out, ConfigProblem{Line: keyLine(content, "defaults"), Severity: SevError, Message: p.Field + " : " + p.Msg})
	}
	if s.HubRunAsLocked() {
		if _, has := f.Defaults["run_as"]; has && f.Defaults["run_as"] != nil {
			out = append(out, ConfigProblem{Line: keyLine(content, "run_as"), Severity: SevError, Cat: "hub",
				Message: "defaults.run_as : l'utilisateur de l'identité du hub de la racine partagée est celui du chart ; il ne se règle pas ici (procédure manuelle documentée)"})
		}
	}
	_ = u
	return out
}
