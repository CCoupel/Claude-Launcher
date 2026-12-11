package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"claude-launcher-ng2/core"
)

func scopeArgs(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

// LOT-1.4a (revue) — portée des secrets / test / known_hosts d'un backend : un utilisateur est TOUJOURS jugé par l'instance ; l'admin garde la coque pour un backend de la plateforme.
func TestPorteeDesSecretsEtDuTestDUnBackend(t *testing.T) {
	_, _ = vault194(t) // plateforme : srv1, srv2 (ssh)
	admin := core.StationIdentity()
	user, _ := core.NewIdentity("github-4242")
	for _, m := range []string{"backendSecretSet", "backendSecretGet", "backendSecretDelete", "backendKnownHostsSet", "backendHostScan"} {
		if !instanceServes(user, m, scopeArgs(map[string]any{"backend": "srv1"})) {
			t.Errorf("%s : un utilisateur avec un nom de backend plateforme doit être jugé par l'instance (refus)", m)
		}
		if instanceServes(admin, m, scopeArgs(map[string]any{"backend": "srv1"})) {
			t.Errorf("%s : l'admin garde la coque pour un backend de la plateforme", m)
		}
		if !instanceServes(admin, m, scopeArgs(map[string]any{"backend": "brouillon-non-declare"})) {
			t.Errorf("%s : un brouillon non déclaré est traité par l'instance", m)
		}
		if instanceServes(admin, m, json.RawMessage(`{illisible`)) {
			t.Errorf("%s : arguments illisibles → coque (admin seulement, jamais d'élévation)", m)
		}
		if !instanceServes(user, m, json.RawMessage(`{illisible`)) {
			t.Errorf("%s : un utilisateur n'atteint jamais la coque, même avec des arguments illisibles", m)
		}
	}
	if instanceServes(admin, "backendTest", scopeArgs(map[string]any{"backend": map[string]any{"name": "srv1", "type": "ssh"}})) {
		t.Error("backendTest d'un backend plateforme : coque pour l'admin")
	}
	if !instanceServes(admin, "backendTest", scopeArgs(map[string]any{"backend": map[string]any{"name": "nouveau", "type": "k8s"}})) {
		t.Error("backendTest d'un brouillon : instance")
	}
	if !instanceServes(user, "backendTest", scopeArgs(map[string]any{"backend": map[string]any{"name": "srv1", "type": "ssh"}})) {
		t.Error("backendTest d'un utilisateur : toujours l'instance")
	}
}

// known_hosts d'un backend ssh PROPRE à l'admin : même cible que ses clés (instance, déclaration de l'identité), et un nom de la plateforme est refusé à l'enregistrement.
func TestKnownHostsDUnBackendSshPropreALAdmin(t *testing.T) {
	a, _ := vault194(t)
	admin := core.StationIdentity()
	if _, err := admin.SaveBackends([]byte("backends:\n  srv1: { type: ssh, host: 192.168.1.230 }\n"), time.Time{}); !errors.Is(err, core.ErrConfigInvalid) {
		t.Errorf("collision de nom avec un backend plateforme acceptée : %v", err)
	}
	if ps := admin.ValidateBackends([]byte("backends:\n  srv1: { type: ssh, host: 192.168.1.230 }\n")); !core.HasErrors(ps) || !strings.Contains(ps[len(ps)-1].Message, "collision de nom") {
		t.Errorf("collision non nommée : %v", ps)
	}
	if _, err := admin.SaveBackends([]byte("backends:\n  monssh: { type: ssh, host: 192.168.1.230 }\n"), time.Time{}); err != nil {
		t.Fatalf("backend propre refusé : %v", err)
	}
	k := mustPub194(t)
	line := "192.168.1.230 " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
	mustOK194(t, a, "backendKnownHostsSet", map[string]any{"backend": "monssh", "lines": line})
	res, _ := mustOK194(t, a, "backendSecretGet", map[string]any{"backend": "monssh"})
	if kh, _ := res["knownHosts"].([]any); len(kh) != 1 {
		t.Fatalf("knownHosts = %v", res["knownHosts"])
	}
	// un backend de la plateforme reste servi par la coque (déclaré dans le fichier plateforme)
	mustOK194(t, a, "backendKnownHostsSet", map[string]any{"backend": "srv2", "lines": "192.168.1.211 " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))})
	_ = os.Remove(admin.BackendsPath())
}
