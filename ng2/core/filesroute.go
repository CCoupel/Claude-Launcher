package core

import (
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// /files/<identité>/<catégorie>/<projet>/<chemin> (#284, LOT-4) : la résolution d'URL, commune à l'admin (fichiers du hub ou du pod)
// et à l'utilisateur (lecture par exec dans son conteneur). Pure : l'espace de la session fournit ses projets (FilesEntry).

// FilesAdminID : identité de l'espace de l'admin dans l'URL — le « _ » n'existe dans aucun login GitHub.
const FilesAdminID = "_admin"

// FilesEntry : un projet de l'espace de la session.
type FilesEntry struct {
	Cat, Proj string // noms exacts de l'arbre
	Root      string // admin : racine interne du projet ; utilisateur : vide
	Legacy    string // admin : ancien nom d'URL <catégorie>-<projet> (CtrName) ; utilisateur : vide
	Tag       any    // donnée de l'appelant (backend, état…), rendue telle quelle
}

// FilesTarget : décision de la résolution.
type FilesTarget struct {
	Status   int    // 0 : servir Entry/Sub ; sinon 301 (Location), 403 ou 404
	Location string // 301 : chemin absolu SANS la base publique (ajoutée par le serveur web)
	Msg      string
	Entry    FilesEntry
	Sub      string // chemin relatif au projet, « / » final conservé
}

var filesLoginRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

// FilesLocation : la cible d'un 301 de ResolveFiles avec la query de la requête (conservée telle que reçue, déjà encodée ; elle ne peut pas changer l'hôte ni le chemin :
// la cible est construite par le launcher, la query vient après « ? »).
func FilesLocation(t FilesTarget, r *http.Request) string {
	if r.URL.RawQuery == "" {
		return t.Location
	}
	return t.Location + "?" + r.URL.RawQuery
}

// FilesNames : (catégorie, projet) d'un projet de l'admin d'après son chemin.
func FilesNames(proj string) (cat, name string) {
	p := slashPath(RemotePath(proj))
	return path.Base(path.Dir(p)), path.Base(p)
}

// FilesURLPrefix : /files/<identité>/<catégorie>/<projet> (segments encodés).
func FilesURLPrefix(id, cat, proj string) string {
	return FilesPrefix + "/" + url.PathEscape(id) + "/" + url.PathEscape(cat) + "/" + url.PathEscape(proj)
}

func filesFind(es []FilesEntry, cat, proj string) (FilesEntry, int) {
	var hit []FilesEntry
	for _, e := range es {
		if e.Cat == cat && e.Proj == proj {
			hit = append(hit, e)
		}
	}
	if len(hit) == 0 { // repli sans casse (Q2) : un seul projet correspondant
		for _, e := range es {
			if strings.EqualFold(e.Cat, cat) && strings.EqualFold(e.Proj, proj) {
				hit = append(hit, e)
			}
		}
	}
	if len(hit) == 1 {
		return hit[0], 1
	}
	return FilesEntry{}, len(hit)
}

// ResolveFiles : décision pour l'URL urlPath (/files/…) de la session d'identité id (login de l'utilisateur, ou FilesAdminID).
// Forme unique /files/<id>/<cat>/<proj>/…; un autre espace : 403 ; anciennes formes (admin : <catégorie>-<projet> ; utilisateur :
// <catégorie>/<projet>) : 301 vers l'espace DE LA SESSION quand un seul projet y correspond (retrait en v7.2.0), sinon 404 ; la forme
// courte /files/<projet>/ de l'utilisateur n'existe plus. Une ambiguïté (même catégorie et même projet à deux endroits du même
// espace) est journalisée (sans chemin dans la réponse) et refusée.
func ResolveFiles(urlPath, id string, es []FilesEntry) FilesTarget {
	nf := FilesTarget{Status: 404, Msg: "not found"}
	rest := strings.TrimPrefix(strings.TrimPrefix(urlPath, FilesPrefix), "/")
	segs := strings.Split(rest, "/")
	for _, s := range segs {
		if s == ".." || s == "." || strings.HasPrefix(s, "__") || strings.Contains(s, "\x00") {
			return nf
		}
	}
	sub := func(from int) string { return strings.Join(segs[from:], "/") } // le « / » final (segment vide) est conservé
	own := segs[0] == id || id != FilesAdminID && strings.EqualFold(segs[0], id)
	if own {
		if len(segs) < 3 || segs[1] == "" || segs[2] == "" {
			return nf // /files/<id>/, /files/<id>/<cat>/ : aucune liste
		}
		e, n := filesFind(es, segs[1], segs[2])
		if n > 1 {
			log.Printf("/files : %s/%s désigne %d projets de l'espace : refusé (404) tant qu'il est ambigu", segs[1], segs[2], n)
		}
		if n != 1 {
			return nf
		}
		if len(segs) == 3 { // /files/<id>/<cat>/<proj> : forme avec « / »
			return FilesTarget{Status: 301, Location: FilesURLPrefix(id, e.Cat, e.Proj) + "/"}
		}
		return FilesTarget{Entry: e, Sub: sub(3)}
	}
	if segs[0] == FilesAdminID { // un utilisateur vers l'espace de l'admin
		return FilesTarget{Status: 403, Msg: "fichiers d'un autre espace : partage non disponible (v7.3)"}
	}
	// ancienne forme, dans l'espace de la session seulement
	var legacy []FilesEntry
	if id == FilesAdminID {
		for _, e := range es {
			if strings.EqualFold(e.Legacy, segs[0]) { // CtrName est en minuscules
				legacy = append(legacy, e)
			}
		}
	} else if len(segs) >= 2 {
		for _, e := range es {
			if e.Cat == segs[0] && e.Proj == segs[1] {
				legacy = append(legacy, e)
			}
		}
	}
	switch len(legacy) {
	case 0:
	case 1:
		e := legacy[0]
		skip := 1
		if id != FilesAdminID {
			skip = 2
		}
		loc := FilesURLPrefix(id, e.Cat, e.Proj) + "/"
		if len(segs) > skip {
			rest := make([]string, 0, len(segs)-skip)
			for _, x := range segs[skip:] {
				rest = append(rest, url.PathEscape(x))
			}
			loc += strings.Join(rest, "/")
		}
		return FilesTarget{Status: 301, Location: loc}
	default:
		log.Printf("/files : l'ancien nom %q désigne %d projets de l'espace : refusé (404) tant qu'il est ambigu", segs[0], len(legacy))
		return nf
	}
	for _, e := range es { // une catégorie de l'espace de la session n'est jamais prise pour le login de quelqu'un d'autre
		if strings.EqualFold(e.Cat, segs[0]) {
			return nf
		}
	}
	if len(segs) >= 3 && filesLoginRE.MatchString(segs[0]) { // /files/<login d'un autre utilisateur>/<cat>/<proj>/… : l'espace de quelqu'un d'autre
		return FilesTarget{Status: 403, Msg: "fichiers d'un autre espace : partage non disponible (v7.3)"} // même réponse que le login existe ou non : rien n'est révélé
	}
	return nf
}
