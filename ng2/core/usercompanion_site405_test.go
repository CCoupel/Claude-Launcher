package core

import "testing"

// #405 — placement dans l'empreinte (seulement s'il est renseigné) et site canonique.

func TestCompanionDefPlacement405(t *testing.T) {
	base := Engine{B: BackendConf{Type: "k8s", Namespace: "ns", PVC: "pvc", uid: ccUID, Name: "b"}}
	def0 := base.companionDef("img")

	vide := base
	vide.B.Pod = map[string]any{"nodeSelector": map[string]any{}, "resources": map[string]any{"limits": "1"}, "affinity": nil}
	if got := vide.companionDef("img"); got != def0 {
		t.Errorf("sans placement renseigné l'empreinte doit rester celle de 8.1.x : %s ≠ %s", got, def0)
	}

	a := base
	a.B.Pod = map[string]any{"nodeSelector": map[string]any{"zone": "a", "disk": "ssd"}}
	b := base
	b.B.Pod = map[string]any{"nodeSelector": map[string]any{"disk": "ssd", "zone": "a"}}
	if a.companionDef("img") == def0 {
		t.Error("un nodeSelector renseigné change l'empreinte")
	}
	if a.companionDef("img") != b.companionDef("img") {
		t.Error("l'empreinte ne dépend pas de l'ordre des clés")
	}
	c := base
	c.B.Pod = map[string]any{"nodeSelector": map[string]any{"zone": "b"}}
	if a.companionDef("img") == c.companionDef("img") {
		t.Error("un autre nodeSelector, une autre empreinte")
	}
}

func TestCompanionSite405(t *testing.T) {
	a := Engine{B: BackendConf{Type: "docker", Host: "tcp://h1:2376", Hosts: nil}}
	if !a.SameCompanionSite(Engine{B: a.B}) {
		t.Error("même configuration, même site")
	}
	b := a
	b.B.Host = "tcp://h2:2376"
	if a.SameCompanionSite(b) {
		t.Error("adresse différente : site différent")
	}
	p1 := Engine{B: BackendConf{Type: "docker", Hosts: []string{"x", "y"}}}
	p2 := Engine{B: BackendConf{Type: "docker", Hosts: []string{"y", "x"}}}
	if !p1.SameCompanionSite(p2) {
		t.Error("l'ordre des machines d'un pool ne change pas le site")
	}
	p2.B.Hosts = []string{"x"}
	if p1.SameCompanionSite(p2) {
		t.Error("machine retirée : site différent")
	}
	s := a
	s.B.Paused, s.B.Spread, s.B.Pod = true, nil, map[string]any{"resources": 1}
	if !a.SameCompanionSite(s) {
		t.Error("pause, spread et ressources ne changent pas le site")
	}
}
