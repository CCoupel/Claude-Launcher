package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #438 — notice « à redémarrer » (contrat §5) et passage valeurs de la page ↔ valeurs propres.

func TestRestart438ValeursDeLaPage(t *testing.T) {
	cur := ResSet{Pod: PodSimple{MemLimit: "2Gi", CPULimit: "2"}}
	got := cur.ApplyUI(map[string]string{"memLimit": "", "cpuRequest": "500m", "inconnu": "x"})
	if got.Pod.MemLimit != "" || got.Pod.CPULimit != "2" || got.Pod.CPURequest != "500m" {
		t.Errorf("valeur vide = retirer, clé absente = inchangée : %+v", got.Pod)
	}
	if v := got.UIValues(); v["cpuLimit"] != "2" || v["cpuRequest"] != "500m" || len(v) != 2 {
		t.Errorf("UIValues = %v", v)
	}
}

func TestRestart438NoticeParCause(t *testing.T) {
	e := Engine{csK8s(t, nil)}
	// rien à dire : valeurs appliquées = effectives, uid inchangé
	ap := resApplied{UID: "", Classed: true}
	if n := e.restartNoticeOf(ap, ResSet{}, true); n != nil {
		t.Errorf("projet à jour : pas de notice, obtenu %+v", n)
	}
	// U posé après le démarrage : cause user
	e.B.usr = &UserRes{Set: ResSet{Pod: PodSimple{MemLimit: "8Gi"}}}
	n := e.restartNoticeOf(ap, ResSet{}, true)
	if n == nil || len(n.Causes) != 1 || n.Causes[0] != "user" || len(n.Changes) == 0 {
		t.Fatalf("cause user attendue : %+v", n)
	}
	// valeur propre au projet : le changement de U ne le concerne pas
	own := ResSet{Pod: PodSimple{MemLimit: "2Gi"}}
	ap2 := resApplied{Set: ResSet{Pod: PodSimple{MemLimit: "2Gi"}}, Classed: true}
	if n := e.restartNoticeOf(ap2, own, true); n != nil {
		t.Errorf("valeur propre déjà appliquée : pas de notice, obtenu %+v", n)
	}
	// uid : le pod tourne sous un autre uid que l'effectif
	e.B.usr = &UserRes{RunAs: &RunAsConf{UID: 3000, GID: 3000}}
	n = e.restartNoticeOf(resApplied{UID: "2000-2000", Classed: true}, ResSet{}, true)
	if n == nil || n.Causes[len(n.Causes)-1] != "owner" {
		t.Fatalf("cause owner attendue : %+v", n)
	}
	// lecture des valeurs propres impossible : seul l'uid peut être dit, jamais une notice sur un doute
	e.B.usr = nil
	if n := e.restartNoticeOf(resApplied{UID: "2000-2000"}, ResSet{}, false); n != nil && len(n.Changes) > 0 && n.Changes[0].Field != "run_as" {
		t.Errorf("doute sur les valeurs propres : aucune notice de ressource, obtenu %+v", n)
	}
}

// AttachRestartNotices k8s : une lecture groupée des StatefulSets et des pods ; seuls les projets EN MARCHE portent la notice.
func TestRestart438LectureGroupeeK8s(t *testing.T) {
	unixOnly(t)
	e := Engine{csK8s(t, nil)}
	obj := e.ObjectName("toto", "test")
	dir := t.TempDir()
	sts := `{"items":[{"metadata":{"name":"` + obj + `","labels":{"cl.user":"` + e2UID + `","cl.res":"1"},"annotations":{}},"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"main","resources":{"limits":{"memory":"4Gi"}}}]}}}}]}`
	pods := `{"items":[{"metadata":{"name":"` + obj + `-0","labels":{"cl.user":"` + e2UID + `"}},"spec":{"containers":[{"name":"main","resources":{"limits":{"memory":"4Gi"}}}]}}]}`
	_ = os.WriteFile(filepath.Join(dir, "sts.json"), []byte(sts), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "pods.json"), []byte(pods), 0o644)
	script := "#!/bin/sh\necho \"ARGV: $*\" >> \"" + dir + "/calls.log\"\ncase \"$*\" in\n *\"get pods\"*) cat \"" + dir + "/pods.json\" ;;\n *\"get statefulsets\"*) cat \"" + dir + "/sts.json\" ;;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e.B.usr = &UserRes{Set: ResSet{Pod: PodSimple{MemLimit: "8Gi"}}} // U posé après le démarrage
	ps := []UserProject{{Object: obj, Category: "toto", Project: "test", Running: true}, {Object: "autre", Category: "a", Project: "b", Running: false}}
	e.AttachRestartNotices(ps)
	if ps[0].Restart == nil || ps[0].Restart.Causes[0] != "user" {
		t.Fatalf("notice attendue sur le projet en marche : %+v", ps[0].Restart)
	}
	if ps[1].Restart != nil {
		t.Errorf("projet arrêté : jamais de notice")
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	if n := strings.Count(string(calls), "ARGV:"); n > 2 {
		t.Errorf("lecture groupée attendue (2 appels : StatefulSets, pods), obtenu %d :\n%s", n, calls)
	}
}
