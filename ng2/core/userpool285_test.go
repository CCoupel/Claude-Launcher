package core

import (
	"net"
	"strings"
	"testing"
)

const poolYAML285 = `pools:
  dev: {hosts: [m1.example.net, m2.example.net], drain: [m2.example.net]}
backends:
  d:
    type: docker
    pool: dev
    host: "tcp://{}:2376"
    tls: {enabled: true, verify: true}
`

func resolver285(t *testing.T, m map[string]string) {
	t.Helper()
	restore := SetUserHostResolverForTest(func(h string) ([]net.IP, error) {
		if ip, ok := m[h]; ok {
			return []net.IP{net.ParseIP(ip)}, nil
		}
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	t.Cleanup(restore)
}

// #285 C6 : la liste blanche admet « pools: » et « pool: » (docker/podman), jamais hosts, ssh, ni un pool cité par k8s.
func TestPoolsListeBlanche285(t *testing.T) {
	if UserAdminFields([]byte(poolYAML285)) {
		t.Fatal("pools de l'utilisateur refusés par la liste blanche")
	}
	refused := map[string]string{
		"hosts":        "backends:\n  d: {type: docker, host: 'tcp://a.example.net:2376', hosts: [a, b]}\n",
		"ssh":          "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  s: {type: ssh, pool: p, host: 'u@{}'}\n",
		"k8s":          "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  k: {type: k8s, namespace: n, kubeconfig: true, pool: p}\n",
		"pool inconnu": "backends:\n  d: {type: docker, pool: nope, host: 'tcp://{}:2376'}\n",
		"sans modèle":  "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://a.example.net:2376'}\n",
		"modèle seul":  "backends:\n  d: {type: docker, host: 'tcp://{}:2376'}\n",
		"clé inconnue": "pools:\n  p: {hosts: [a.example.net], extra: 1}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"liste simple": "pools:\n  p: [a.example.net]\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"machine port": "pools:\n  p: {hosts: ['a.example.net:2376']}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"machine url":  "pools:\n  p: {hosts: ['tcp://a.example.net']}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"pool vide":    "pools:\n  p: {hosts: []}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"drain hors":   "pools:\n  p: {hosts: [a.example.net], drain: [b.example.net]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"doublon":      "pools:\n  p: {hosts: [a.example.net, a.example.net]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"nom pool":     "pools:\n  Mon_Pool: {hosts: [a.example.net]}\nbackends:\n  d: {type: docker, pool: Mon_Pool, host: 'tcp://{}:2376'}\n",
	}
	for name, y := range refused {
		if !UserAdminFields([]byte(y)) {
			t.Errorf("%s : accepté par la liste blanche", name)
		}
	}
}

// Bornage de CHAQUE machine à l'enregistrement : une machine qui résout vers une adresse interdite refuse le backend, message uniforme, sans nommer l'adresse.
func TestPoolsBornageDeChaqueMachine285(t *testing.T) {
	sp := confSpace281(t)
	resolver285(t, map[string]string{"m1.example.net": "93.184.216.34", "m2.example.net": "169.254.169.254"}) // la 2e : métadonnées
	ps := sp.ValidateBackends([]byte(poolYAML285))
	var msgs []string
	for _, p := range ps {
		if p.Severity == SevError {
			msgs = append(msgs, p.Message)
		}
	}
	if len(msgs) == 0 || !strings.Contains(strings.Join(msgs, "|"), "adresse non autorisée") {
		t.Fatalf("machine interdite acceptée : %v", ps)
	}
	if strings.Contains(strings.Join(msgs, "|"), "169.254") {
		t.Errorf("adresse nommée dans le refus : %v", msgs)
	}
	resolver285(t, map[string]string{"m1.example.net": "93.184.216.34", "m2.example.net": "93.184.216.35"})
	for _, p := range sp.ValidateBackends([]byte(poolYAML285)) {
		if p.Severity == SevError {
			t.Errorf("pool valide refusé : %v", p)
		}
	}
}

func TestPoolsRefusNommes285(t *testing.T) {
	sp := confSpace281(t)
	resolver285(t, nil)
	cases := map[string]string{
		"sans machine":     "pools:\n  p: {hosts: []}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"pool « nope »":    "backends:\n  d: {type: docker, pool: nope, host: 'tcp://{}:2376'}\n",
		"modèle d'adresse": "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://a.example.net:2376'}\n",
		"ssh est interdit": "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  s: {type: ssh, pool: p, host: 'u@{}'}\n",
		"backend k8s":      "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  k: {type: k8s, namespace: n, kubeconfig: true, pool: p}\n",
	}
	for want, y := range cases {
		found := false
		for _, p := range sp.ValidateBackends([]byte(y)) {
			found = found || p.Severity == SevError && strings.Contains(p.Message, want)
		}
		if !found {
			t.Errorf("refus nommé « %s » absent : %v", want, sp.ValidateBackends([]byte(y)))
		}
	}
}
