package core

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	pm1 = "m1.example.net"
	pm2 = "m2.example.net"
)

// poolFake : un faux docker par machine — ps.<hôte> = lignes « nom|état|image|labels » ; absent = injoignable ; les appels sont journalisés.
type poolFake struct {
	dir string
	e   Engine
}

func poolLine(uid, cat, proj string, running bool) string {
	st := "exited"
	if running {
		st = "running"
	}
	return UserObjName(uid, cat, proj) + "|" + st + "|debian:12|cl.launcher=ng2,cl.user=" + uid + ",cl.backend=d,cl.category=" + cat + ",cl.project=" + proj + ",cl.image=debian:12\n"
}

func newPoolFake(t *testing.T, drain string, hosts map[string]string) *poolFake {
	t.Helper()
	unixOnly(t)
	sp := confSpace281(t)
	resolver285(t, nil)
	dir := t.TempDir()
	script := `#!/bin/sh
host=""; prev=""
for a in "$@"; do [ "$prev" = "-H" ] && host="${a#tcp://}"; host="${host%%:*}"; prev="$a"; done
echo "$host $*" >> "` + dir + `/calls.log"
case "$*" in
  *" ps "*|*" ps") f="` + dir + `/ps.$host"; [ -f "$f" ] && cat "$f" || exit 1 ;;
  *" inspect "*) echo "` + uid285 + `" ;;
  *" rm "*) echo "RM $host" >> "` + dir + `/removed.log" ;;
  *) : ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for h, content := range hosts {
		if content != "-" {
			_ = os.WriteFile(filepath.Join(dir, "ps."+h), []byte(content), 0o644)
		}
	}
	y := "pools:\n  dev: {hosts: [" + pm1 + ", " + pm2 + "], drain: [" + drain + "]}\nbackends:\n  d: {type: docker, pool: dev, host: 'tcp://{}:2376'}\n  d2: {type: docker, pool: dev, host: 'tcp://{}:2377'}\n"
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sp.BackendsPath(), []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) < 1 {
		t.Fatalf("backends : %v", err)
	}
	return &poolFake{dir: dir, e: Engine{bs[0]}}
}

func (f *poolFake) calls() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls.log"))
	return string(b)
}

func ask285(answer string) Asker {
	var out strings.Builder
	return Asker{Out: &out, In: bufio.NewReader(strings.NewReader(answer + "\n"))}
}

const uid285 = "github-77"

func TestPoolDecouverteParMachine285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: poolLine(uid285, "cat", "api", true), pm2: "-"}) // m2 injoignable
	ps, down, err := f.e.DiscoverUserProjectsPool()
	if err != nil || len(ps) != 1 || ps[0].Machine != pm1 || ps[0].Server != "tcp://"+pm1+":2376" {
		t.Fatalf("découverte : %+v %v", ps, err)
	}
	if _, ok := down[pm2]; !ok || len(down) != 1 {
		t.Errorf("machine injoignable : %v", down)
	}
	if strings.Contains(f.calls(), "cl.host") {
		t.Error("label cl.host posé : aucun label de machine (règle v6)")
	}
}

func TestPoolToutesInjoignables285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: "-", pm2: "-"})
	if _, _, err := f.e.DiscoverUserProjectsPool(); err == nil || !strings.Contains(err.Error(), "aucune machine") {
		t.Errorf("toutes injoignables : %v", err)
	}
}

// Placement v6 : le projet GARDE sa machine (même plus chargée) ; sinon la machine joignable, hors drain, la moins chargée ; l'ordre de hosts départage.
func TestPoolPlacementV6285(t *testing.T) {
	busy := poolLine(uid285, "cat", "a", true) + poolLine(uid285, "cat", "b", true)
	f := newPoolFake(t, "", map[string]string{pm1: busy + poolLine(uid285, "cat", "mine", false), pm2: ""})
	pe, unlock, err := f.e.PlaceUser("cat", "mine", Asker{})
	defer unlock()
	if err != nil || pe.B.Host != "tcp://"+pm1+":2376" {
		t.Fatalf("le projet doit garder sa machine : %v %q", err, pe.B.Host)
	}
	pe2, unlock2, err := f.e.PlaceUser("cat", "nouveau", Asker{})
	unlock2()
	if err != nil || pe2.B.Host != "tcp://"+pm2+":2376" {
		t.Fatalf("nouveau projet : la moins chargée (m2) attendue : %v %q", err, pe2.B.Host)
	}
	// égalité : l'ordre de hosts décide (m1)
	f2 := newPoolFake(t, "", map[string]string{pm1: "", pm2: ""})
	pe3, unlock3, err := f2.e.PlaceUser("cat", "x", Asker{})
	unlock3()
	if err != nil || pe3.B.Host != "tcp://"+pm1+":2376" {
		t.Fatalf("égalité : m1 attendue : %v %q", err, pe3.B.Host)
	}
}

func TestPoolDrainEtTousEnDrain285(t *testing.T) {
	f := newPoolFake(t, pm2, map[string]string{pm1: poolLine(uid285, "cat", "a", true), pm2: ""})
	pe, unlock, err := f.e.PlaceUser("cat", "nouveau", Asker{})
	unlock() // le verrou du projet est rendu tout de suite : les cas suivants réutilisent le même nom
	if err != nil || pe.B.Host != "tcp://"+pm1+":2376" {
		t.Fatalf("m2 en drain : m1 attendue malgré sa charge : %v %q", err, pe.B.Host)
	}
	f2 := newPoolFake(t, pm1+", "+pm2, map[string]string{pm1: "", pm2: ""})
	if _, _, err := f2.e.PlaceUser("cat", "nouveau", Asker{}); err == nil || !strings.Contains(err.Error(), "tous en drain") {
		t.Errorf("tous en drain : %v", err)
	}
	// un projet existant sur une machine en drain y reste
	f3 := newPoolFake(t, pm1, map[string]string{pm1: poolLine(uid285, "cat", "vieux", false), pm2: ""})
	pe3, unlock3, err := f3.e.PlaceUser("cat", "vieux", Asker{})
	defer unlock3()
	if err != nil || pe3.B.Host != "tcp://"+pm1+":2376" {
		t.Errorf("projet existant sur une machine en drain : %v %q", err, pe3.B.Host)
	}
}

// Machine injoignable pendant le choix : question « démarrer quand même ? » ; non (ou sans terminal) : ouverture annulée, rien n'est créé.
func TestPoolMachineInjoignableQuestion285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: "", pm2: "-"})
	if _, _, err := f.e.PlaceUser("cat", "nouveau", ask285("n")); err == nil || !strings.Contains(err.Error(), "injoignable") {
		t.Errorf("réponse non : %v", err)
	}
	if _, _, err := f.e.PlaceUser("cat", "nouveau", Asker{}); err == nil {
		t.Error("sans terminal : accepté")
	}
	pe, unlock, err := f.e.PlaceUser("cat", "nouveau", ask285("o"))
	unlock()
	if err != nil || pe.B.Host != "tcp://"+pm1+":2376" {
		t.Errorf("réponse oui : %v %q", err, pe.B.Host)
	}
}

// Doublon : le même projet sur deux machines — résolution par question ; l'autre conteneur est supprimé ; sans terminal : refus nommé, rien supprimé.
func TestPoolDoublon285(t *testing.T) {
	line := poolLine(uid285, "cat", "dup", true)
	f := newPoolFake(t, "", map[string]string{pm1: line, pm2: line})
	if _, _, err := f.e.PlaceUser("cat", "dup", Asker{}); err == nil || !strings.Contains(err.Error(), "plusieurs machines") {
		t.Errorf("sans terminal : %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.dir, "removed.log")); len(b) != 0 {
		t.Errorf("suppression sans réponse : %s", b)
	}
}

// Bornage avant CHAQUE appel : une machine dont le nom résout vers une adresse interdite n'est jamais appelée (traitée comme injoignable).
func TestPoolBornageAvantChaqueAppel285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: "", pm2: ""})
	resolver285(t, map[string]string{pm1: "93.184.216.34", pm2: "169.254.169.254"})
	resetResolveCache()
	_, down, err := f.e.DiscoverUserProjectsPool()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := down[pm2]; !ok {
		t.Errorf("machine interdite non écartée : %v", down)
	}
	if strings.Contains(f.calls(), pm2) {
		t.Errorf("appel vers une machine interdite :\n%s", f.calls())
	}
}

// Sans label ni registre : la création n'écrit aucune machine (cl.host) — la machine d'un projet est celle où son conteneur est trouvé.
func TestPoolAucunLabelDeMachine285(t *testing.T) {
	for _, f := range []string{"userproject.go", "usermanifest.go", "userpool.go", "userproject_api.go"} {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), `"cl.host"`) || strings.Contains(string(b), "cl.host=") {
			t.Errorf("%s : label cl.host", f)
		}
	}
}

// La charge d'une machine compte les conteneurs en marche de TOUS les backends du pool (Mates) : ici deux conteneurs d'un autre backend (d2) sur m1.
func TestPoolChargeCommuneDesBackends285(t *testing.T) {
	mate := func(proj string) string {
		return strings.Replace(poolLine(uid285, "cat", proj, true), "cl.backend=d,", "cl.backend=d2,", 1)
	}
	f := newPoolFake(t, "", map[string]string{pm1: mate("a") + mate("b"), pm2: poolLine(uid285, "cat", "c", true)})
	pe, unlock, err := f.e.PlaceUser("cat", "nouveau", Asker{})
	unlock()
	if err != nil || pe.B.Host != "tcp://"+pm2+":2376" {
		t.Fatalf("m1 porte 2 conteneurs de d2, m2 un seul : m2 attendue : %v %q", err, pe.B.Host)
	}
}

// backendTest d'un backend sur un pool : un diagnostic PAR MACHINE, étapes préfixées par la machine.
func TestPoolBackendTestParMachine285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: "", pm2: ""})
	sp := f.e.B.spaceForTest()
	steps := sp.TestBackend(BackendEntry{Name: "d", Type: "docker", Pool: "dev", Host: "tcp://{}:2376"})
	seen := map[string]bool{}
	for _, s := range steps {
		for _, m := range []string{pm1, pm2} {
			if strings.HasPrefix(s.Label, m+" : ") {
				seen[m] = true
			}
		}
	}
	if !seen[pm1] || !seen[pm2] {
		t.Errorf("diagnostic par machine absent : %+v", steps)
	}
}

func (b BackendConf) spaceForTest() Identity { sp, _ := NewIdentity(b.uid); return sp }
