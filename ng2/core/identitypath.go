package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"time"
)

// Arborescence par identité (v8.0.0, #296 ; contracts/v8-regle-unique.md §2) :
//
//	<stockage>/<identité>/PROJETS/<catégorie>/<projet>
//	<stockage>/<identité>/.claude
//
// Profondeur fixe : <catégorie>/<projet>. Le stockage est un PVC, un volume ou un dossier de l'hôte ; chaque identité n'y voit que SON dossier
// (sous-chemin), jamais la racine ni celui d'une autre identité. Dans les conteneurs, la racine d'identité est vue en /space.

// identityRE : forme vérifiée d'une identité (contrat §1.1). « _admin » et tout autre nom sont refusés.
var identityRE = regexp.MustCompile(`^(github-[1-9][0-9]{0,18}|local-[a-z0-9][a-z0-9-]{0,40})$`)

// ErrIdentityInvalid : identité hors de la forme admise.
var ErrIdentityInvalid = errors.New("identité invalide : github-<id numérique> ou local-<nom> attendu")

// ValidIdentity : l'identité a la forme admise (jamais de séparateur, de « .. » ni de « _admin »).
func ValidIdentity(id string) bool { return identityRE.MatchString(id) }

const (
	identityProjectsDir = "PROJETS"
	identityClaudeDir   = ".claude"
	// SpaceRoot : racine d'identité vue depuis un conteneur.
	SpaceRoot = "/space"
)

// IdentitySub : sous-chemin de la racine d'identité dans le stockage (sans « / » initial).
func IdentitySub(id string) (string, error) {
	if !ValidIdentity(id) {
		return "", ErrIdentityInvalid
	}
	return id, nil
}

// ProjectsSub : sous-chemin de <identité>/PROJETS (montage du compagnon).
func ProjectsSub(id string) (string, error) {
	if _, err := IdentitySub(id); err != nil {
		return "", err
	}
	return id + "/" + identityProjectsDir, nil
}

// ProjectSub : sous-chemin de <identité>/PROJETS/<catégorie>/<projet> (montage d'un projet).
func ProjectSub(id, cat, proj string) (string, error) {
	p, err := ProjectsSub(id)
	if err != nil {
		return "", err
	}
	if !userSegRE.MatchString(cat) || !userSegRE.MatchString(proj) || cat == ".." || proj == ".." {
		return "", errors.New("projet : catégorie et nom simples attendus (lettres, chiffres, « . », « _ », « - »)")
	}
	return p + "/" + cat + "/" + proj, nil
}

// ClaudeSub : sous-chemin de <identité>/.claude (montage de la configuration claude de l'identité, jamais celle d'une autre).
func ClaudeSub(id string) (string, error) {
	if _, err := IdentitySub(id); err != nil {
		return "", err
	}
	return id + "/" + identityClaudeDir, nil
}

// IdentityDir : racine d'identité sous un stockage de l'hôte (« path: » ou poste) : <stockage>/<identité>.
func IdentityDir(storage, id string) (string, error) {
	sub, err := IdentitySub(id)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(storage) {
		return "", fmt.Errorf("stockage : un chemin absolu est attendu (%q)", storage)
	}
	return filepath.Join(storage, sub), nil
}

// IdentityProjectDir : <stockage>/<identité>/PROJETS/<catégorie>/<projet>.
func IdentityProjectDir(storage, id, cat, proj string) (string, error) {
	sub, err := ProjectSub(id, cat, proj)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(storage) {
		return "", fmt.Errorf("stockage : un chemin absolu est attendu (%q)", storage)
	}
	return filepath.Join(storage, filepath.FromSlash(sub)), nil
}

// IdentityClaudeDir : <stockage>/<identité>/.claude.
func IdentityClaudeDir(storage, id string) (string, error) {
	d, err := IdentityDir(storage, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, identityClaudeDir), nil
}

// identityDirsScript : crée (idempotent) le dossier d'identité, PROJETS/<catégorie>/<projet> et .claude sous /space, propriété uid:gid. Exécuté
// root et sans réseau dans un conteneur éphémère qui monte le stockage ENTIER : les sous-chemins de volume (docker ≥ 26, podman ≥ 5) exigent que le
// dossier existe déjà (k8s : kubelet le crée). Arguments : $1 identité, $2 catégorie (peut être vide), $3 projet (peut être vide), $4 uid, $5 gid.
const identityDirsScript = `set -e; cd /space; I="$1"; C="$2"; P="$3"; U="$4"; G="$5"
# jamais de lien symbolique sur le chemin : un lien posé dans le stockage ferait créer et chown (root) ailleurs
for d in "$I" "$I/PROJETS" "$I/.claude" ${C:+"$I/PROJETS/$C"} ${C:+${P:+"$I/PROJETS/$C/$P"}}; do [ ! -L "$d" ] || { echo "lien symbolique refusé : $d" >&2; exit 1; }; done
mkdir -p -- "$I/PROJETS" "$I/.claude"
[ -n "$C" ] && mkdir -p -- "$I/PROJETS/$C"
[ -n "$C" ] && [ -n "$P" ] && mkdir -p -- "$I/PROJETS/$C/$P"
[ "$(id -u)" = 0 ] || exit 0
for d in "$I" "$I/PROJETS" "$I/.claude"${C:+ "$I/PROJETS/$C"}${C:+${P:+ "$I/PROJETS/$C/$P"}}; do
  [ "$(stat -c %u "$d")" = "$U" ] || chown -h "$U:$G" "$d"
done`

// identityDirsArgv : « run --rm » qui prépare l'arborescence d'une identité sur un volume docker/podman.
func (e Engine) identityDirsArgv(image, cat, proj string) ([]string, error) {
	if _, err := IdentitySub(e.B.uid); err != nil {
		return nil, err
	}
	if !volumeNameRE.MatchString(e.B.Volume) {
		return nil, errors.New("backend docker d'utilisateur : volume obligatoire")
	}
	if cat != "" {
		if _, err := ProjectSub(e.B.uid, cat, proj); err != nil {
			return nil, err
		}
	}
	uid, gid := e.B.runAs()
	return []string{"run", "--rm", "--network", "none", "--user", "0:0", "--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER",
		"--mount", "type=volume,src=" + e.B.Volume + ",dst=/space", image, "sh", "-c", identityDirsScript, "sh",
		e.B.uid, cat, proj, fmt.Sprint(uid), fmt.Sprint(gid)}, nil
}

// ensureIdentityDirs : prépare <identité>/PROJETS[/<cat>/<projet>] et <identité>/.claude sur le volume (docker/podman ; k8s : le kubelet crée les sous-chemins).
func (e Engine) ensureIdentityDirs(ctx context.Context, image, cat, proj string) error {
	if e.B.K8s() {
		return nil
	}
	argv, err := e.identityDirsArgv(image, cat, proj)
	if err != nil {
		return err
	}
	if out, err := combinedOut(e.newCmdCtx(ctx, 5*time.Minute, e.cli(argv...))); err != nil { // 5 min : tirage de l'image
		return errors.New("préparation du stockage impossible : " + ScrubMessage(firstLine(string(out), err)))
	}
	return nil
}
