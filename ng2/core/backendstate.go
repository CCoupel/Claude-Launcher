package core

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// États d'un backend d'utilisateur (ProbeState : BackendState désigne déjà l'état d'un backend de l'admin, poolstate.go) (contracts/user-backends.md §10, #259). Le classement se fait sur le TYPE ou le CODE d'une erreur, JAMAIS sur son texte : la raison rendue est celle
// du classement (nommée), jamais le message du moteur (qui peut citer une adresse, un chemin ou un jeton).

// ProbeState : état classé d'un backend.
type ProbeState string

const (
	StateOK          ProbeState = "ok"
	StateUnreachable ProbeState = "unreachable"
	StateForbidden   ProbeState = "forbidden"
	StateDegraded    ProbeState = "degraded"
	StateRefused     ProbeState = "refused"
	StatePaused      ProbeState = "paused"
)

// BackendHealth : état, depuis quand (premier échec de la série pour unreachable, constat pour les autres) et raison nommée.
type BackendHealth struct {
	State  ProbeState
	Since  time.Time
	Reason string
}

// BackendHTTPError : réponse d'erreur d'une API (k8s ou moteur) — code HTTP, verbe et ressource concernés.
type BackendHTTPError struct {
	Code           int
	Verb, Resource string
}

func (e *BackendHTTPError) Error() string { return fmt.Sprintf("réponse HTTP %d du backend", e.Code) }

// ClassifyBackendError : (état, raison) d'une erreur de sondage ; nil : ok. Types reconnus : *BackendHTTPError (401 identifiants, 403 droits, 404 ressource absente, 5xx injoignable),
// erreurs réseau (net.Error, *net.DNSError, délai, ECONNREFUSED…) : injoignable ; certificat expiré : identifiants. Une erreur d'un autre type (code de sortie d'une commande) :
// injoignable (échec de sondage), jamais un état d'identifiants ou de droits deviné d'après un texte.
func ClassifyBackendError(err error) (ProbeState, string) {
	if err == nil {
		return StateOK, ""
	}
	var he *BackendHTTPError
	if errors.As(err, &he) {
		switch {
		case he.Code == 401:
			return StateForbidden, "identifiants à renouveler"
		case he.Code == 403:
			return StateDegraded, "droits insuffisants : " + verbResource(he)
		case he.Code == 404:
			if rest, ok := strings.CutPrefix(he.Resource, "pvc/"); ok {
				return StateDegraded, "PVC " + safeName(rest) + " absent"
			}
			return StateDegraded, safeName(he.Resource) + " absent"
		default:
			return StateUnreachable, "le backend répond par une erreur"
		}
	}
	var ci x509.CertificateInvalidError
	if errors.As(err, &ci) && ci.Reason == x509.Expired {
		return StateForbidden, "certificat expiré : identifiants à renouveler"
	}
	var ua x509.UnknownAuthorityError
	if errors.As(err, &ua) {
		return StateForbidden, "certificat non reconnu : identifiants à renouveler"
	}
	var dns *net.DNSError
	var op *net.OpError
	var ne net.Error
	switch {
	case errors.As(err, &dns):
		return StateUnreachable, "nom du backend non résolu"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return StateUnreachable, "délai dépassé"
	case errors.Is(err, syscall.ECONNREFUSED):
		return StateUnreachable, "connexion refusée"
	case errors.As(err, &op), errors.As(err, &ne):
		return StateUnreachable, "backend injoignable"
	}
	return StateUnreachable, "échec du sondage"
}

var safeNameRE = regexp.MustCompile(`[^A-Za-z0-9._/-]`)

// safeName : un nom de ressource sans caractère qui permettrait d'y glisser autre chose (adresse, jeton).
func safeName(s string) string {
	s = safeNameRE.ReplaceAllString(s, "")
	if len(s) > 63 {
		s = s[:63]
	}
	return s
}

func verbResource(he *BackendHTTPError) string {
	v, r := safeName(he.Verb), safeName(he.Resource)
	return strings.TrimSpace(v + " " + r)
}
