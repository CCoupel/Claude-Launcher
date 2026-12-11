package core

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"net"
	"regexp"
	"strings"
)

// Sonde TYPÉE d'un backend d'utilisateur (#259) : quand une découverte échoue, une commande minimale est rejouée avec sa sortie d'erreur capturée ; les motifs STRUCTURÉS que kubectl et
// docker impriment (« Error from server (Forbidden) », « Cannot connect to the Docker daemon »…) y sont convertis en erreurs TYPÉES (BackendHTTPError, net.OpError, x509…). C'est la
// seule frontière où un texte est lu ; le classement (ClassifyBackendError) ne lit jamais un message.

var (
	cliForbiddenRE = regexp.MustCompile(`cannot ([a-z]+) resource "([A-Za-z0-9.]+)"`)
	cliNotFoundRE  = regexp.MustCompile(`(persistentvolumeclaims|namespaces|volumes?) "([A-Za-z0-9._-]+)" not found`)
)

// cliBackendError : l'erreur typée d'une sortie d'erreur de kubectl ou de docker ; nil si le motif n'est pas reconnu.
func cliBackendError(stderr string) error {
	s := strings.ToLower(stderr)
	switch {
	case strings.Contains(s, "error from server (forbidden)"):
		he := &BackendHTTPError{Code: 403}
		if m := cliForbiddenRE.FindStringSubmatch(stderr); m != nil {
			he.Verb, he.Resource = m[1], m[2]
		}
		return he
	case strings.Contains(s, "error from server (unauthorized)"), strings.Contains(s, "you must be logged in"), strings.Contains(s, "tls: bad certificate"):
		return &BackendHTTPError{Code: 401}
	case strings.Contains(s, "error from server (notfound)"):
		he := &BackendHTTPError{Code: 404}
		if m := cliNotFoundRE.FindStringSubmatch(stderr); m != nil {
			res := m[2]
			if strings.HasPrefix(m[1], "persistentvolumeclaims") {
				res = "pvc/" + m[2]
			} else if strings.HasPrefix(m[1], "volume") {
				res = "volume/" + m[2]
			}
			he.Resource = res
		}
		return he
	case strings.Contains(s, "certificate has expired"), strings.Contains(s, "certificate is expired"):
		return x509.CertificateInvalidError{Reason: x509.Expired}
	case strings.Contains(s, "signed by unknown authority"):
		return x509.UnknownAuthorityError{}
	case strings.Contains(s, "connection refused"), strings.Contains(s, "unable to connect to the server"), strings.Contains(s, "cannot connect to the docker daemon"),
		strings.Contains(s, "no route to host"), strings.Contains(s, "network is unreachable"):
		return &net.OpError{Op: "dial", Err: errors.New("connexion impossible")}
	case strings.Contains(s, "i/o timeout"), strings.Contains(s, "context deadline exceeded"), strings.Contains(s, "tls handshake timeout"):
		return &net.OpError{Op: "dial", Err: context.DeadlineExceeded}
	case strings.Contains(s, "no such host"):
		return &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	return nil
}

// ProbeBackendError : rejoue une commande minimale du backend (k8s : liste des StatefulSets de l'utilisateur puis PVC déclaré ; docker/podman : liste des conteneurs) et rend l'erreur TYPÉE
// qui explique son échec ; fallback (erreur générique de la découverte) si la sonde réussit ou si le motif n'est pas reconnu. Une seule commande à la fois, bornée par le délai des commandes.
func (e Engine) ProbeBackendError(fallback error) error {
	if !e.B.owned() || e.B.IsPool() {
		return fallback
	}
	run := func(args []string) error {
		c := e.newCmd(userReadTimeout, args)
		eb := &cappedBuf{max: 2 << 10}
		c.Stderr = eb
		if _, err := readBounded(c, 64<<10); err != nil {
			if te := cliBackendError(bytes.NewBufferString(eb.b.String()).String()); te != nil {
				return te
			}
			return err
		}
		return nil
	}
	var err error
	if e.B.K8s() {
		if err = run(e.kubectl("get", "statefulsets", "-l", "cl.launcher=ng2,cl.user="+e.B.uid, "-o", "name")); err == nil && e.B.PVC != "" {
			err = run(e.kubectl("get", "pvc", e.B.PVC, "-o", "name"))
		}
	} else {
		err = run(e.cli("ps", "-q", "--filter", "label=cl.launcher=ng2"))
	}
	if err == nil {
		return fallback
	}
	return err
}

// ObjectCreated : la date de création de l'objet qui porte la session — le conteneur (docker, podman) ou le POD (k8s ; obj est le nom du pod, « …-0 »). Elle identifie l'objet : un pod ou un
// conteneur recréé a une autre date, une session retrouvée par un terminal déconnecté n'est « la même » que si la date est inchangée (#259, §10). Erreur typée (injoignable…) sinon.
func (e Engine) ObjectCreated(obj string) (string, error) {
	var args []string
	if e.B.K8s() {
		args = e.kubectl("get", "pod", UserPodName(obj), "-o", "jsonpath={.metadata.creationTimestamp}")
	} else {
		args = e.cli("inspect", "-f", "{{.Created}}", obj)
	}
	c := e.newCmd(userReadTimeout, args)
	eb := &cappedBuf{max: 2 << 10}
	c.Stderr = eb
	out, err := readBounded(c, 256)
	if err != nil {
		if te := cliBackendError(eb.b.String()); te != nil {
			return "", te
		}
		return "", err
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "", errors.New("date de création illisible")
	}
	return v, nil
}
