//go:build lot285

package desktop

// LOT-3.3 cycle 3, C9 (#285) — pools de l'utilisateur et espace « Administration » vus du serveur web (contracts/user-backends.md §3, §11 ;
// auth.md §4). ROUGES ATTENDUS tant que C6/C8 ne sont pas livrés. BALISE `lot285` à retirer par dev-backend à la livraison de C6
// (`go test -tags lot285 -run 'UserPool285|Admin285' ./ui/desktop`). Adresses : IP publiques littérales (aucun DNS, aucun réseau).

import (
	"os"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

func pool285Changes(hosts ...string) []core.ConfigChange {
	hs := make([]any, len(hosts))
	for i, h := range hosts {
		hs[i] = h
	}
	return []core.ConfigChange{
		{Op: "set", At: []string{"pools", "p"}, Value: map[string]any{"hosts": hs}},
		{Op: "set", At: []string{"backends", "d"}, Value: map[string]any{"type": "docker", "host": "tcp://{}:2376", "pool": "p", "volume": "v"}},
	}
}

// refused285 : refus clair — error, {ok:false} ou {invalid:true, problems} (réponse de configApply) — avec le texte des problèmes.
func refused285(raw string, res map[string]any, e string) (string, bool) {
	if msg, ok := ed255Refusal(res, e); ok {
		return msg + raw, true
	}
	if res != nil && res["invalid"] == true {
		return raw, true
	}
	return "", false
}

func apply285(t *testing.T, s *px172, user string, ch []core.ConfigChange) (string, map[string]any, string) {
	t.Helper()
	raw, errMsg, res := ed255Do(t, s, user, "configApply", map[string]any{"kind": "backends.yaml", "path": "", "mtime": "", "changes": ch})
	return raw, res, errMsg
}

// L'utilisateur écrit SA rubrique pools hors R1 ; l'autre utilisateur et l'admin n'en voient rien ; le backends.yaml de l'admin est inchangé.
func TestUserPool285WriteIsolated(t *testing.T) {
	s := ed255Start(t)
	admBefore, _ := os.ReadFile(core.BackendsPath())
	raw, res, e := apply285(t, s, "alice", pool285Changes("93.184.216.34", "93.184.216.35"))
	if e != "" || res["saved"] != true {
		t.Fatalf("pool de l'utilisateur refusé (hors R1 attendu) : %s", raw)
	}
	raw, _, _ = ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "backends.yaml"})
	if !strings.Contains(raw, "93.184.216.35") || !strings.Contains(raw, `"pools"`) {
		t.Errorf("modèle relu sans le pool : %s", raw)
	}
	if raw, _, _ := ed255Do(t, s, "bob", "configModel", map[string]any{"kind": "backends.yaml"}); strings.Contains(raw, "93.184.216.35") {
		t.Errorf("bob voit le pool d'alice : %s", raw)
	}
	if adm, _ := os.ReadFile(core.BackendsPath()); string(adm) != string(admBefore) {
		t.Error("backends.yaml de l'admin modifié par l'écriture d'un utilisateur")
	}
}

// Chaque machine est bornée : loopback, métadonnées, privé (sans allowPrivateNetworks) refusés avec le message uniforme ; rien n'est écrit.
func TestUserPool285MachineBoundsOverHTTP(t *testing.T) {
	s := ed255Start(t)
	for _, bad := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.5", "192.168.1.9", "224.0.0.1"} {
		raw, res, e := apply285(t, s, "alice", pool285Changes("93.184.216.34", bad))
		msg, refused := refused285(raw, res, e)
		if !refused || res["saved"] == true || !strings.Contains(msg, "adresse non autorisée pour un utilisateur") {
			t.Errorf("machine %s : %s (refus uniforme attendu)", bad, raw)
		}
	}
	_, _, m := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "backends.yaml"})
	if m != nil && m["exists"] == true {
		t.Errorf("fichier écrit malgré les refus : %v", m)
	}
}

// Pool d'un backend k8s ou ssh : refusé (P13) ; backend citant un pool absent : refusé nommé.
func TestUserPool285KindsRefused(t *testing.T) {
	s := ed255Start(t)
	hosts := []any{"93.184.216.34"}
	for name, ch := range map[string][]core.ConfigChange{
		"k8s": {{Op: "set", At: []string{"pools", "p"}, Value: map[string]any{"hosts": hosts}},
			{Op: "set", At: []string{"backends", "k"}, Value: map[string]any{"type": "k8s", "namespace": "ns", "kubeconfig": true, "pool": "p"}}},
		"ssh": {{Op: "set", At: []string{"pools", "p"}, Value: map[string]any{"hosts": hosts}},
			{Op: "set", At: []string{"backends", "s"}, Value: map[string]any{"type": "ssh", "pool": "p"}}},
		"pool inconnu": {{Op: "set", At: []string{"backends", "d"}, Value: map[string]any{"type": "docker", "host": "tcp://{}:2376", "pool": "zz", "volume": "v"}}},
	} {
		raw, res, e := apply285(t, s, "alice", ch)
		if _, refused := refused285(raw, res, e); !refused || res["saved"] == true {
			t.Errorf("%s : accepté (%s)", name, raw)
		}
	}
}

// NR / R1 : les pools de l'ADMIN restent R1 (un utilisateur ne peut ni les lire ni les écrire via un autre fichier) et l'espace Administration
// (hub = Ce poste, serveur de maquettes, interface web) est refusé à un utilisateur.
func TestAdmin285SpaceRefusedToUser(t *testing.T) {
	s := ed255Start(t)
	for _, kind := range []string{"hub", "config.conf-platform", "platform"} {
		raw, errMsg, res := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": kind})
		if kind == "hub" {
			if _, refused := ed255Refusal(res, errMsg); !refused {
				t.Errorf("configModel hub pour un user : %s", raw)
			}
		}
	}
	for _, m := range []string{"webUIOpen", "webUIRegen", "relaunch", "launcherInfo"} {
		if _, errMsg, res := ed255Do(t, s, "alice", m, map[string]any{}); true {
			if _, refused := ed255Refusal(res, errMsg); !refused {
				t.Errorf("%s accepté pour un user : %v %v", m, res, errMsg)
			}
		}
	}
	// l'admin garde l'accès
	if _, errMsg, res := ed255Do(t, s, "ccoupel", "configModel", map[string]any{"kind": "hub"}); errMsg != "" || res == nil {
		t.Errorf("configModel hub refusé à l'admin : %q", errMsg)
	}
}
