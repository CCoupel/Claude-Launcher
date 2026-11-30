package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func poolYAML(pools, hosts int) string {
	var b strings.Builder
	b.WriteString("pools:\n")
	for p := 0; p < pools; p++ {
		fmt.Fprintf(&b, "  p%d: {hosts: [", p)
		for h := 0; h < hosts; h++ {
			if h > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "93.184.%d.%d", p, h+1)
		}
		b.WriteString("]}\n")
	}
	b.WriteString("backends:\n  d: {type: docker, pool: p0, host: 'tcp://{}:2376'}\n")
	return b.String()
}

// Audit sécurité cycle 3, M1 : 5 pools et 10 machines par pool par défaut — refus nommé à l'enregistrement, ET à l'usage (fichier écrit à la main).
func TestPoolsPlafondsParDefaut285(t *testing.T) {
	if UserMaxPools() != 5 || UserMaxPoolHosts() != 10 {
		t.Fatalf("défauts : %d pools, %d machines", UserMaxPools(), UserMaxPoolHosts())
	}
	sp := confSpace281(t)
	resolver285(t, nil)
	hasErr := func(y, want string) bool {
		for _, p := range sp.ValidateBackends([]byte(y)) {
			if p.Severity == SevError && strings.Contains(p.Message, want) {
				return true
			}
		}
		return false
	}
	if !hasErr(poolYAML(6, 1), "trop de pools : 6 déclarés, la limite est de 5") {
		t.Error("6 pools acceptés")
	}
	if !hasErr(poolYAML(1, 11), "11 machines, la limite est de 10") {
		t.Error("11 machines acceptées")
	}
	for _, p := range sp.ValidateBackends([]byte(poolYAML(5, 10))) {
		if p.Severity == SevError {
			t.Errorf("5 pools de 10 machines refusés : %v", p)
		}
	}
	if !UserAdminFields([]byte(poolYAML(6, 1))) || !UserAdminFields([]byte(poolYAML(1, 11))) {
		t.Error("la liste blanche accepte un dépassement")
	}
	// à l'usage : un backends.yaml posé hors de l'éditeur n'est jamais appliqué
	_ = sp.Ensure()
	if err := os.WriteFile(sp.BackendsPath(), []byte(poolYAML(1, 11)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sp.LoadBackends(); err == nil || !strings.Contains(err.Error(), "la limite est de 10 par pool") {
		t.Errorf("usage : fichier hors plafond appliqué : %v", err)
	}
	_ = os.WriteFile(sp.BackendsPath(), []byte(poolYAML(2, 2)), 0o600)
	if _, err := sp.LoadBackends(); err != nil {
		t.Errorf("fichier conforme refusé : %v", err)
	}
}

// Plafonds réglables par la plateforme (valeurs Helm → variables) ; valeur invalide : le défaut.
func TestPoolsPlafondsReglables285(t *testing.T) {
	t.Setenv(UsersMaxPoolsVar, "2")
	t.Setenv(UsersMaxPoolHostsVar, "3")
	if UserMaxPools() != 2 || UserMaxPoolHosts() != 3 {
		t.Fatalf("plafonds réglés : %d, %d", UserMaxPools(), UserMaxPoolHosts())
	}
	sp := confSpace281(t)
	resolver285(t, nil)
	found := 0
	for _, y := range []string{poolYAML(3, 1), poolYAML(1, 4)} {
		for _, p := range sp.ValidateBackends([]byte(y)) {
			if p.Severity == SevError && strings.Contains(p.Message, "la limite est de") {
				found++
			}
		}
	}
	if found != 2 {
		t.Errorf("refus nommés : %d, attendu 2", found)
	}
	t.Setenv(UsersMaxPoolsVar, "zéro")
	t.Setenv(UsersMaxPoolHostsVar, "0")
	if UserMaxPools() != 5 || UserMaxPoolHosts() != 10 {
		t.Errorf("valeurs invalides : défauts attendus (%d, %d)", UserMaxPools(), UserMaxPoolHosts())
	}
}

// poolCounterFake : un faux docker qui compte les appels SIMULTANÉS (max dans max.log).
func poolCounterFake(t *testing.T, machines int) *poolFake {
	t.Helper()
	unixOnly(t)
	sp := confSpace281(t)
	resolver285(t, nil)
	t.Setenv(UsersMaxPoolHostsVar, "40")
	dir := t.TempDir()
	script := `#!/bin/sh
touch "` + dir + `/act.$$"
n=$(ls "` + dir + `"/act.* 2>/dev/null | wc -l)
echo "$n" >> "` + dir + `/counts.log"
sleep 0.25
rm -f "` + dir + `/act.$$"
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	hosts := make([]string, machines)
	for i := range hosts {
		hosts[i] = fmt.Sprintf("93.184.216.%d", i+1)
	}
	y := "pools:\n  big: {hosts: [" + strings.Join(hosts, ", ") + "]}\nbackends:\n  d: {type: docker, pool: big, host: 'tcp://{}:2376'}\n"
	_ = sp.Ensure()
	if err := os.WriteFile(sp.BackendsPath(), []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("backends : %v", err)
	}
	return &poolFake{dir: dir, e: Engine{bs[0]}}
}

func maxCount(t *testing.T, dir string) int {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(dir, "counts.log"))
	max := 0
	for _, l := range strings.Fields(string(b)) {
		if n, _ := strconv.Atoi(l); n > max {
			max = n
		}
	}
	return max
}

// Concurrence bornée : 30 machines, jamais plus de poolProcPerUser processus docker en vol pour l'utilisateur.
func TestPoolDecouverteConcurrenceBornee285(t *testing.T) {
	f := poolCounterFake(t, 30)
	if _, _, err := f.e.DiscoverUserProjectsPool(); err != nil {
		t.Logf("découverte : %v", err) // un faux docker sans sortie : seules les mesures comptent
	}
	if m := maxCount(t, f.dir); m == 0 || m > poolProcPerUser {
		t.Errorf("appels simultanés : %d (plafond %d)", m, poolProcPerUser)
	}
}

// Plafond d'exec de l'utilisateur (40) : épuisé, aucune machine n'est appelée (refus, pas de file).
func TestPoolDecouverteSousLePlafondDExec285(t *testing.T) {
	f := poolCounterFake(t, 5)
	g := NewUserGate()
	var rels []func()
	for i := 0; i < 40; i++ {
		r, err := g.AcquireExec(f.e.B.uid)
		if err != nil {
			t.Fatalf("exec %d : %v", i, err)
		}
		rels = append(rels, r)
	}
	defer func() {
		for _, r := range rels {
			r()
		}
	}()
	e := Engine{f.e.B.WithGate(g)}
	if _, down, err := e.DiscoverUserProjectsPool(); err == nil || len(down) != 5 {
		t.Errorf("plafond épuisé : %v %v", err, down)
	}
	if b, _ := os.ReadFile(filepath.Join(f.dir, "counts.log")); len(b) != 0 {
		t.Errorf("docker appelé malgré le plafond d'exec : %s", b)
	}
}

// backendTest d'un pool : machines testées avec une concurrence bornée à 3 (un diagnostic par machine, chacune avec ses propres commandes).
func TestPoolBackendTestConcurrenceBornee285(t *testing.T) {
	f := poolCounterFake(t, 9)
	steps := f.e.B.spaceForTest().TestBackend(BackendEntry{Name: "d", Type: "docker", Pool: "big", Host: "tcp://{}:2376"})
	seen := map[string]bool{}
	for _, s := range steps {
		if i := strings.Index(s.Label, " : "); i > 0 {
			seen[s.Label[:i]] = true
		}
	}
	if len(seen) != 9 {
		t.Errorf("diagnostics par machine : %d, attendu 9", len(seen))
	}
	if m := maxCount(t, f.dir); m > 3 {
		t.Errorf("machines testées en parallèle : %d (3 au plus)", m)
	}
}

// Table des verrous de placement : jamais purgée avant — l'entrée disparaît quand plus personne ne la tient ni ne l'attend.
func TestPoolVerrousDePlacementPurges285(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			un := lockUserPlace(fmt.Sprintf("u|b|cat|p%d", i%7))
			un()
			un() // idempotent
		}(i)
	}
	wg.Wait()
	userPlaceLocks.Lock()
	n := len(userPlaceLocks.m)
	userPlaceLocks.Unlock()
	if n != 0 {
		t.Errorf("%d verrous restent dans la table", n)
	}
}
