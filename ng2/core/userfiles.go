package core

import (
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// /files d'un projet, pour TOUTE identité (v8, #381, contrat §10) : le launcher ne lit rien du stockage lui-même, chaque lecture passe par l'interface fichiers
// (ProjectFiles.Open / ReadDir : le compagnon ; jamais un exec dans le conteneur du projet). Projet ouvert ou fermé. Mêmes refus que les maquettes (éléments sensibles, « .. »),
// plafonds par identité (4 flux, 40 exec), 64 Mio au plus, 60 s au plus, Range simple, refus nommé (503) si le compagnon est indisponible.

// stderrForLog : la sortie d'erreur d'une commande (200 octets au plus), sur une ligne, sans valeur entre guillemets ni jeton (ScrubMessage).
func stderrForLog(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "(vide)"
	}
	return ScrubMessage(s)
}

// userFilesWhy : pourquoi un /files a répondu 404 — au journal du launcher (jamais dans la réponse, jamais un chemin ni une valeur).
func userFilesWhy(why string) { log.Printf("/files d'un projet : 404 : %s", why) }

// parseRange : « bytes=a-b », « bytes=a- », « bytes=-n » (une seule plage) → (off, n) ; n < 0 : jusqu'à la fin. ok faux : plage invalide ou multiple.
func parseRange(h string, size int64) (off, n int64, ok bool) {
	spec, found := strings.CutPrefix(h, "bytes=")
	if !found || strings.Contains(spec, ",") {
		return 0, 0, false
	}
	a, b, cut := strings.Cut(spec, "-")
	if !cut {
		return 0, 0, false
	}
	switch {
	case a == "": // les n derniers octets
		k, err := strconv.ParseInt(b, 10, 64)
		if err != nil || k <= 0 {
			return 0, 0, false
		}
		if k > size {
			k = size
		}
		if k <= 0 { // fichier vide : aucune plage satisfaisable
			return 0, 0, false
		}
		return size - k, k, true
	}
	st, err := strconv.ParseInt(a, 10, 64)
	if err != nil || st < 0 || st >= size {
		return 0, 0, false
	}
	if b == "" {
		return st, size - st, true
	}
	en, err := strconv.ParseInt(b, 10, 64)
	if err != nil || en < st {
		return 0, 0, false
	}
	if en >= size {
		en = size - 1
	}
	return st, en - st + 1, true
}

// ServeProjectFile : sert <projet>/<sub> par l'interface fichiers pf. Annulé avec la requête ; 60 s au plus.
func ServeProjectFile(w http.ResponseWriter, r *http.Request, pf ProjectFiles, cat, name, sub string, g *UserGate, uid string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "méthode refusée", http.StatusMethodNotAllowed)
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+sub), "/")
	if sensitiveRel(clean) || openHidden(clean) || strings.Contains(sub, "\x00") {
		http.NotFound(w, r)
		return
	}
	if g != nil {
		relStream, err := g.AcquireStream(uid)
		if err != nil {
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		}
		defer relStream()
	}
	ctx := r.Context()
	if err := pf.Ready(ctx); err != nil { // refus nommé : jamais un 404 trompeur ni une lecture de repli
		w.Header().Set("Retry-After", "5")
		http.Error(w, "fichiers indisponibles : "+ScrubMessage(err.Error()), http.StatusServiceUnavailable)
		return
	}
	wantDir := strings.HasSuffix(sub, "/") || clean == ""
	if wantDir {
		serveProjectDir(w, r, pf, cat, name, clean)
		return
	}
	// taille d'abord (Open sans octet), puis la plage demandée
	rc0, size, err := pf.Open(ctx, cat, name, clean, 0, 0)
	if err != nil {
		if _, derr := pf.ReadDir(ctx, cat, name, clean); derr == nil { // un dossier sans « / » final : redirigé (les liens relatifs de sa liste en dépendent)
			loc := r.URL.Path + "/"
			if r.URL.RawQuery != "" {
				loc += "?" + r.URL.RawQuery
			}
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, loc, http.StatusMovedPermanently)
			return
		}
		openFailed(w, r, err)
		return
	}
	_ = rc0.Close()
	off, n, status := int64(0), int64(-1), http.StatusOK
	if rg := r.Header.Get("Range"); rg != "" {
		o, k, ok := parseRange(rg, size)
		if !ok {
			w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(size, 10))
			http.Error(w, "plage non satisfaisante", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		off, n, status = o, k, http.StatusPartialContent
	}
	length := size - off
	if n >= 0 {
		length = n
	}
	h := w.Header()
	ct := mime.TypeByExtension(path.Ext(clean))
	var rc io.ReadCloser
	if r.Method != http.MethodHead {
		if rc, _, err = pf.Open(ctx, cat, name, clean, off, n); err != nil {
			openFailed(w, r, err)
			return
		}
		defer rc.Close()
	}
	if ct == "" {
		ct = "application/octet-stream"
		if rc != nil && length > 0 { // type d'après le début : relu par un second flux borné (le premier sert le contenu)
			if hc, _, herr := pf.Open(ctx, cat, name, clean, off, min(length, 512)); herr == nil {
				head, _ := io.ReadAll(hc)
				_ = hc.Close()
				ct = http.DetectContentType(head)
			}
		}
	}
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", filesCSP)
	h.Set("Cache-Control", "private, max-age=5")
	h.Set("Accept-Ranges", "bytes")
	h.Set("Content-Length", strconv.FormatInt(length, 10))
	if status == http.StatusPartialContent {
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", off, off+length-1, size))
	}
	w.WriteHeader(status)
	if rc != nil {
		_, _ = io.Copy(w, rc)
	}
}

// openFailed : réponse d'un refus de l'interface : absent ou refusé = 404 (la cause au journal), trop gros = 413, indisponible = 503 nommé.
func openFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrFileTooBig):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, fs.ErrNotExist):
		http.NotFound(w, r)
	case isRefusal(err):
		userFilesWhy("refus : " + ScrubMessage(err.Error()))
		http.NotFound(w, r)
	default:
		w.Header().Set("Retry-After", "5")
		http.Error(w, "fichiers indisponibles : "+ScrubMessage(err.Error()), http.StatusServiceUnavailable)
	}
}

// isRefusal : un refus de garde (lien, fichier caché, hors plage, pas un fichier ordinaire) — pas une panne.
func isRefusal(err error) bool {
	m := err.Error()
	for _, k := range []string{"refusée", "refusé", "non servi", "invalide", "hors du fichier", "plage", "lien symbolique", "pas un dossier", "pas un fichier"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

func serveProjectDir(w http.ResponseWriter, r *http.Request, pf ProjectFiles, cat, name, clean string) {
	es, err := pf.ReadDir(r.Context(), cat, name, clean)
	if err != nil {
		openFailed(w, r, err)
		return
	}
	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=utf-8><title>" + html.EscapeString("/"+clean) + "</title><pre>")
	n := 0
	for _, e := range es {
		l := e.Name
		if e.Dir {
			l += "/"
		}
		if n >= 2000 || openHidden(e.Name) || sensitiveRel(path.Join(clean, e.Name)) {
			continue
		}
		n++
		fmt.Fprintf(&b, "<a href=\"%s\">%s</a>\n", html.EscapeString((&urlPath{l}).String()), html.EscapeString(l))
	}
	b.WriteString("</pre>")
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", filesCSP)
	h.Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, b.String())
}

type urlPath struct{ s string }

func (u *urlPath) String() string {
	r := strings.NewReplacer("%", "%25", " ", "%20", "#", "%23", "?", "%3F", "\"", "%22", "<", "%3C", ">", "%3E")
	return r.Replace(u.s)
}
