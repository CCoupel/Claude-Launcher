package core

import (
	"strings"
	"testing"
)

// GATE LOT-3.2 : « server: https://198.168.1.220 » (kubeconfig collé) — sans port : 443 par défaut ; refus avec la RAISON et la forme d'un kubeconfig
// (jamais « tcp://nom-public:port », qui est la forme d'un hôte DOCKER).

func kubeWith(server string) []byte {
	return []byte("apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n    server: " + server + "\nusers:\n- name: u\n  user:\n    token: x\ncontexts:\n- name: ctx\n  context:\n    cluster: c\n    user: u\ncurrent-context: ctx\n")
}

func TestKubeServeurMessages275(t *testing.T) {
	cases := []struct {
		server, priv string
		ok           bool
		want         []string // morceaux du message
	}{
		{"https://198.168.1.220", "", true, nil}, // 198.168/16 n'est PAS réservé (198.18/15 l'est) ; port absent : 443 par défaut
		{"https://198.168.1.220:6443", "", true, nil},
		{"https://k8s.example.org", "", true, nil}, // nom public sans port : 443
		{"https://k8s.example.org:6443", "", true, nil},
		{"https://192.168.1.220:6443", "true", true, nil}, // privé admis par l'administrateur
		{"https://192.168.1.220:6443", "", false, []string{"réseau privé non autorisé par l'administrateur", "users.allowPrivateNetworks"}},
		{"https://192.168.1.220", "", false, []string{"users.allowPrivateNetworks"}},
		{"https://192.168.1.220", "true", true, nil},
		{"https://[2606:4700::1]", "", true, nil},
		{"https://127.0.0.1", "true", false, []string{"adresse réservée"}},
		{"https://127.0.0.1:6443", "true", false, []string{"adresse réservée", "toujours refusée"}},
		{"https://169.254.169.254:443", "", false, []string{"adresse réservée"}},
		{"https://198.18.0.1:6443", "true", false, []string{"adresse réservée"}},
		{"http://k8s.example.org:6443", "", false, []string{"https://hôte[:port]", "443 par défaut"}},
		{"https://u:p@k8s.example.org:6443", "", false, []string{"https://hôte[:port]"}},
		{"k8s.example.org:6443", "", false, []string{"https://hôte[:port]"}},
	}
	for _, c := range cases {
		t.Setenv("CL_USERS_ALLOW_PRIVATE", c.priv)
		_, _, _, err := parseUserKubeconfig(kubeWith(c.server))
		if c.ok {
			if err != nil {
				t.Errorf("%s (privé=%q) refusé : %v", c.server, c.priv, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s (privé=%q) accepté", c.server, c.priv)
			continue
		}
		msg := HostMessage(err)
		if !strings.Contains(msg, HostRefusal) || strings.Contains(msg, "tcp://") {
			t.Errorf("%s : message %q (texte unique sans forme tcp:// attendu)", c.server, msg)
		}
		for _, w := range c.want {
			if !strings.Contains(msg, w) {
				t.Errorf("%s : « %s » absent de %q", c.server, w, msg)
			}
		}
		if !HostRefusalUniform(err) && HostRefusalCategory(err) != "form" {
			t.Errorf("%s : catégorie %q", c.server, HostRefusalCategory(err))
		}
	}
	// 198.168.1.220 n'est classé réservé par aucune plage
	if !ipAllowedStr("198.168.1.220") {
		t.Error("198.168.1.220 classé à tort comme réservé ou privé")
	}
}
