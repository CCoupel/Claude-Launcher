package desktop

import (
	"encoding/json"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// HOTFIX #387 (test-writer) — option PAR COMPTE « réseaux privés autorisés » : règle effective « global (users.allowPrivateNetworks) OU option du compte ».
// Modifiable par l'ADMINISTRATEUR seul (page Comptes), jamais par l'utilisateur lui-même. Le contrôle d'adresse existant reste le seul assouplissement :
// loopback, link-local et métadonnées restent refusés avec l'option. Écrits avant le code : rouges tant que la méthode admin n'existe pas.
//
// Hypothèses de nommage (contrat à confirmer par dev-backend, à ajuster ICI seulement) : méthode admin allowPrivateMethod387 {id, allow: true|false|null}
// (null = suit le global), champ allowPrivateField387 dans accountList[].

const (
	allowPrivateMethod387 = "accountSetAllowPrivate"
	allowPrivateField387  = "allowPrivate"
	private387            = "tcp://10.0.0.5:2376"
	privateName387        = "tcp://nas.lan:2376"
)

func backendChange387(host string) []core.ConfigChange {
	return []core.ConfigChange{{Op: "set", At: []string{"backends", "d"}, Value: map[string]any{"type": "docker", "host": host, "volume": "v"}}}
}

// applyFresh387 : configApply avec le mtime COURANT du backends.yaml de l'utilisateur (un 2e essai après une sauvegarde rend sinon {conflict:true}).
func applyFresh387(t *testing.T, s *px172, user string, ch []core.ConfigChange) (string, map[string]any, string) {
	t.Helper()
	_, _, m := ed255Do(t, s, user, "configModel", map[string]any{"kind": "backends.yaml"})
	mt, _ := m["mtime"].(string)
	raw, errMsg, res := ed255Do(t, s, user, "configApply", map[string]any{"kind": "backends.yaml", "path": "", "mtime": mt, "changes": ch})
	return raw, res, errMsg
}

// try387 : l'utilisateur écrit son backends.yaml avec cet hôte ; rend (accepté, texte du refus).
func try387(t *testing.T, s *px172, user, host string) (bool, string) {
	t.Helper()
	raw, res, e := applyFresh387(t, s, user, backendChange387(host))
	if msg, refused := refused285(raw, res, e); refused {
		return false, msg
	}
	return res["saved"] == true, raw
}

func setAllow387(t *testing.T, s *px172, by, id string, allow any) map[string]any {
	t.Helper()
	_, e, res := ed255Do(t, s, by, allowPrivateMethod387, map[string]any{"id": id, "allow": allow})
	if e != "" {
		return map[string]any{"error": e}
	}
	return res
}

// Sans option ni global : refusé avec le message uniforme, qui nomme aussi l'option du compte ; avec l'option : accepté pour CE compte seulement.
func TestAllowPrivate387PerAccountOption(t *testing.T) {
	t.Setenv("CL_USERS_ALLOW_PRIVATE", "")
	s := ed255Start(t)
	for _, h := range []string{private387, privateName387} {
		ok, msg := try387(t, s, "alice", h)
		if ok || !strings.Contains(msg, uRefus) {
			t.Fatalf("sans option, %s : accepté=%v msg=%q (refus uniforme attendu)", h, ok, msg)
		}
		if !strings.Contains(msg, "users.allowPrivateNetworks") || !strings.Contains(msg, "option du compte") {
			t.Errorf("le refus ne cite pas le réglage par compte : %q", msg)
		}
	}
	if r := setAllow387(t, s, "ccoupel", "github-1111", true); r["ok"] != true {
		t.Fatalf("l'admin n'a pas pu poser l'option : %v", r)
	}
	for _, h := range []string{private387, privateName387} {
		if ok, msg := try387(t, s, "alice", h); !ok {
			t.Errorf("avec l'option, %s refusé : %q", h, msg)
		}
	}
	if ok, msg := try387(t, s, "bob", private387); ok || !strings.Contains(msg, uRefus) {
		t.Errorf("l'option d'alice s'applique à bob : accepté=%v %q", ok, msg)
	}
	// l'option est lue à chaque appel : la retirer (false, puis null) refuse l'appel suivant
	for _, off := range []any{false, nil} {
		if r := setAllow387(t, s, "ccoupel", "github-1111", true); r["ok"] != true {
			t.Fatalf("pose : %v", r)
		}
		if r := setAllow387(t, s, "ccoupel", "github-1111", off); r["ok"] != true {
			t.Fatalf("retrait (%v) : %v", off, r)
		}
		if ok, _ := try387(t, s, "alice", private387); ok {
			t.Errorf("option retirée (%v) mais l'adresse privée est encore acceptée", off)
		}
	}
}

// L'option n'assouplit QUE les plages privées : loopback, link-local, métadonnées et réservées restent refusés pour le compte qui l'a.
func TestAllowPrivate387OptionKeepsReservedRefused(t *testing.T) {
	t.Setenv("CL_USERS_ALLOW_PRIVATE", "")
	s := ed255Start(t)
	try387(t, s, "alice", private387) // alice devient « connue » du registre (l'admin ne règle que les comptes connus)
	if r := setAllow387(t, s, "ccoupel", "github-1111", true); r["ok"] != true {
		t.Fatalf("pose de l'option : %v", r)
	}
	for _, h := range []string{"tcp://127.0.0.1:2375", "tcp://[::1]:2375", "tcp://localhost:2375", "tcp://169.254.169.254:80", "tcp://[fd00:ec2::254]:80",
		"tcp://100.100.100.200:80", "tcp://224.0.0.1:2375", "tcp://100.64.0.1:2375"} {
		if ok, msg := try387(t, s, "alice", h); ok || !strings.Contains(msg, uRefus) {
			t.Errorf("avec l'option, %s accepté=%v (toujours refusé) : %q", h, ok, msg)
		}
	}
}

// Seul un administrateur change l'option : un utilisateur ne se l'attribue pas (ni à un autre), l'état est inchangé, et son backends.yaml ne la porte pas.
func TestAllowPrivate387OnlyAdminSetsIt(t *testing.T) {
	t.Setenv("CL_USERS_ALLOW_PRIVATE", "")
	s := ed255Start(t)
	for _, target := range []string{"github-1111", "github-2222"} {
		raw, e, res := ed255Do(t, s, "alice", allowPrivateMethod387, map[string]any{"id": target, "allow": true})
		if _, refused := ed255Refusal(res, e); !refused || res["ok"] == true {
			t.Errorf("alice pose l'option sur %s : %s (refus attendu)", target, raw)
		} else if res["forbidden"] != "admin" { // règle R1 : refus d'un non-admin = {ok:false, forbidden:"admin"}, distinct d'une erreur de forme
			t.Errorf("alice sur %s : refus %s, « forbidden: admin » (R1) attendu", target, raw)
		}
	}
	if ok, _ := try387(t, s, "alice", private387); ok {
		t.Error("alice s'est attribué l'option par la méthode admin")
	}
	// par son propre backends.yaml : une clé d'option n'a aucun effet (refusée ou ignorée), l'adresse reste refusée
	for _, at := range [][]string{{"allowPrivateNetworks"}, {"allowPrivate"}, {"users", "allowPrivateNetworks"}} {
		ch := append(backendChange387(private387), core.ConfigChange{Op: "set", At: at, Value: true})
		raw, res, e := applyFresh387(t, s, "alice", ch)
		if res["saved"] == true && e == "" && !strings.Contains(raw, uRefus) {
			t.Errorf("backends.yaml avec %v : adresse privée acceptée : %s", at, raw)
		}
	}
	if ok, _ := try387(t, s, "alice", private387); ok {
		t.Error("alice s'est attribué l'option par son backends.yaml")
	}
	// une demande non authentifiée ou d'un compte inconnu ne change rien non plus
	if r := setAllow387(t, s, "ccoupel", "github-9999", true); r["ok"] == true {
		t.Errorf("option posée sur un compte inconnu : %v", r)
	}
	// valeur invalide
	if r := setAllow387(t, s, "ccoupel", "github-1111", "oui"); r["ok"] == true {
		t.Errorf("valeur non booléenne acceptée : %v", r)
	}
}

// Le réglage global true reste vrai pour tous, avec ou sans option de compte ; une option à false n'écrase PAS un global true (règle « global OU compte »).
func TestAllowPrivate387GlobalStillWorks(t *testing.T) {
	t.Setenv("CL_USERS_ALLOW_PRIVATE", "true")
	s := ed255Start(t)
	for _, u := range []string{"alice", "bob"} {
		if ok, msg := try387(t, s, u, private387); !ok {
			t.Errorf("global true : %s refusé : %q", u, msg)
		}
	}
	if r := setAllow387(t, s, "ccoupel", "github-1111", false); r["ok"] != true {
		t.Fatalf("pose false : %v", r)
	}
	if ok, msg := try387(t, s, "alice", private387); !ok {
		t.Errorf("global true, option du compte false : refusé (« global OU compte » attendu) : %q", msg)
	}
	if ok, _ := try387(t, s, "alice", "tcp://127.0.0.1:2375"); ok {
		t.Error("global true : loopback accepté")
	}
}

// accountList expose la valeur au seul administrateur ; le changement est journalisé (qui, quel compte, ancienne et nouvelle valeur) sans secret.
func TestAllowPrivate387ListAndAudit(t *testing.T) {
	t.Setenv("CL_USERS_ALLOW_PRIVATE", "")
	s := ed255Start(t)
	try387(t, s, "alice", private387) // alice connue du registre
	list := func() map[string]any {
		_, e, res := ed255Do(t, s, "ccoupel", "accountList", map[string]any{})
		if e != "" {
			t.Fatalf("accountList : %s", e)
		}
		b, _ := json.Marshal(res)
		var v struct{ Accounts []map[string]any }
		_ = json.Unmarshal(b, &v)
		for _, a := range v.Accounts {
			if a["id"] == "github-1111" {
				return a
			}
		}
		return nil
	}
	if a := list(); a == nil {
		t.Skip("alice absente de accountList avant toute demande : forme de la liste à confirmer")
	} else if v, has := a[allowPrivateField387]; has && v != nil {
		t.Errorf("valeur par défaut : %v, absente ou null (suit le global) attendu", v)
	}
	if r := setAllow387(t, s, "ccoupel", "github-1111", true); r["ok"] != true {
		t.Fatalf("pose : %v", r)
	}
	if a := list(); a == nil || a[allowPrivateField387] != true {
		t.Errorf("accountList après pose : %v", a)
	}
	// valeur globale exposée à l'admin (case « suit le global » de la page Comptes)
	_, _, lres := ed255Do(t, s, "ccoupel", "accountList", map[string]any{})
	if lres["allowPrivateGlobal"] != false {
		t.Errorf("accountList.allowPrivateGlobal = %v, false attendu (global désactivé)", lres["allowPrivateGlobal"])
	}
	// ligne d'audit dédiée : « ancienne → nouvelle », ici « global → true » (pas de valeur antérieure propre au compte)
	dedicated := false
	for _, l := range s.auditLines(t) {
		if r, _ := l["reason"].(string); l["method"] == "account.allowPrivate" && l["ok"] == true && strings.Contains(r, "global") && strings.Contains(r, "→") && strings.Contains(r, "true") {
			dedicated = l["target"] == "github-1111" && l["user"] == "ccoupel"
		}
	}
	n := 0 // une seule ligne `account.allowPrivate` par changement (pas de ligne générique redondante)
	for _, l := range s.auditLines(t) {
		if l["method"] == "account.allowPrivate" && l["target"] == "github-1111" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d lignes d'audit account.allowPrivate pour un seul changement, 1 attendue", n)
	}
	if !dedicated {
		t.Errorf("aucune ligne d'audit account.allowPrivate « global → true » (cible github-1111, auteur ccoupel) : %v", s.auditLines(t))
	}
	found := false
	for _, l := range s.auditLines(t) {
		if l["method"] == allowPrivateMethod387 && l["phase"] != "intent" {
			found = true
			b, _ := json.Marshal(l)
			js := string(b)
			if l["user"] != "ccoupel" || !strings.Contains(js, "github-1111") || !strings.Contains(js, "true") {
				t.Errorf("audit sans qui / quel compte / nouvelle valeur : %s", js)
			}
		}
	}
	if !found {
		t.Error("changement de l'option non journalisé")
	}
	// jamais lisible par l'utilisateur dans son propre état ou sa liste
	if _, e, _ := ed255Do(t, s, "alice", "accountList", map[string]any{}); e == "" {
		t.Log("accountList d'un utilisateur : refus attendu (vérifié par accounts.md §5, non redéfini ici)")
	}
}
