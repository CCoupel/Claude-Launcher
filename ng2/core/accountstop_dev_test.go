package core

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// Tests du développeur (LOT-1.2) : arrêt multi-backend (découverte et arrêt injectés), résolution transitoire des logins.

func TestStopIdentityProjectsAllBackends(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	sp, err := NewIdentity("github-77")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	yaml := "backends:\n  dock:\n    type: docker\n    host: tcp://93.184.216.34:2376\n  pod:\n    type: docker\n    host: tcp://93.184.216.35:2376\n  down:\n    type: docker\n    host: tcp://93.184.216.36:2376\n"
	if err := os.WriteFile(sp.BackendsPath(), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	oldD, oldS := stopDiscover, stopOne
	t.Cleanup(func() { stopDiscover, stopOne = oldD, oldS })
	var stopped atomic.Int32
	stopDiscover = func(e Engine) ([]UserProject, error) {
		switch e.B.Name {
		case "down":
			return nil, errors.New("injoignable")
		case "dock":
			return []UserProject{{Backend: "dock", Category: "c", Project: "run", Running: true}, {Backend: "dock", Category: "c", Project: "idle"}}, nil
		}
		return []UserProject{{Backend: "pod", Category: "c", Project: "bad", Running: true}}, nil
	}
	stopOne = func(e Engine, p UserProject) error {
		stopped.Add(1)
		if p.Project == "bad" {
			return errors.New("refus")
		}
		return nil
	}
	res := StopIdentityProjects(sp, nil)
	if stopped.Load() != 2 {
		t.Fatalf("%d arrêts, 2 attendus (seuls les projets en marche) : %+v", stopped.Load(), res)
	}
	got := map[string]StopResult{}
	for _, r := range res {
		got[r.Backend+"/"+r.Project] = r
	}
	if !got["dock/c/run"].OK || got["pod/c/bad"].OK || got["pod/c/bad"].Err == "" || got["down/"].OK || got["down/"].Err == "" {
		t.Fatalf("résultats : %+v", res)
	}
}

func TestResolveUIDTransientWritesNothing(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	var calls atomic.Int32
	var auth atomic.Value
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		auth.Store(r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"id":4242,"login":"Newbie"}`))
	}))
	defer api.Close()
	old := GithubUsersURL
	GithubUsersURL = api.URL + "/"
	t.Cleanup(func() { GithubUsersURL = old })
	uid, err := ResolveUIDTransient("newbie", "tok123")
	if err != nil || uid != "github-4242" {
		t.Fatalf("%q %v", uid, err)
	}
	if auth.Load() != "Bearer tok123" {
		t.Fatalf("jeton de connexion non transmis : %v", auth.Load())
	}
	if _, err := ResolveUIDTransient("newbie", ""); err != nil || calls.Load() != 1 {
		t.Fatalf("seconde résolution : %v, %d appels (mémoire attendue)", err, calls.Load())
	}
	if _, err := os.Stat(UserIndexPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("users/index.json écrit pour un compte non actif : %v", err)
	}
}

func TestResolveUIDTransientGlobalLimit(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		login := r.URL.Path[1:]
		_, _ = w.Write([]byte(`{"id":` + strconv.Itoa(len(login)+100) + `,"login":"` + login + `"}`))
	}))
	defer api.Close()
	old := GithubUsersURL
	GithubUsersURL = api.URL + "/"
	oldMax := ghidGlobalMax.Set(2)
	ghidWin.Lock()
	ghidWin.n, ghidWin.start = 0, time.Time{}
	ghidWin.Unlock()
	t.Cleanup(func() { GithubUsersURL = old; ghidGlobalMax.Set(oldMax) })
	for i, l := range []string{"aa", "bbb", "cccc"} {
		_, err := ResolveUIDTransient(l, "")
		if (i < 2) != (err == nil) {
			t.Fatalf("%s : %v", l, err)
		}
	}
	if _, err := ResolveUIDTransient("dddd", "tok"); err != nil { // avec jeton : hors limite globale
		t.Fatalf("avec jeton : %v", err)
	}
}

// Revue LOT-1.2 (majeur) : une découverte qui ne répond jamais ne retient pas la requête de l'administrateur et ne laisse
// qu'UNE goroutine par (compte, backend), quel que soit le nombre de nouveaux essais.
func TestStopDiscoveryTimeoutAndNoGoroutineLeak(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	sp, _ := NewIdentity("github-78")
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	yaml := "backends:\n  hang:\n    type: docker\n    host: tcp://93.184.216.34:2376\n"
	if err := os.WriteFile(sp.BackendsPath(), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var calls atomic.Int32
	restore := SetStopHooksForTest(func(Engine) ([]UserProject, error) {
		calls.Add(1)
		<-release
		return nil, nil
	}, nil)
	oldT := stopTimeout
	stopTimeout = 50 * time.Millisecond
	t.Cleanup(func() { restore(); stopTimeout = oldT })
	for i := 0; i < 3; i++ {
		res := StopIdentityProjects(sp, nil)
		if len(res) != 1 || res[0].OK || res[0].Err == "" {
			t.Fatalf("essai %d : %+v", i, res)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("%d découvertes lancées, 1 attendue (essais suivants : opération précédente toujours en cours)", calls.Load())
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, busy := stopInflight.Load("d\x00github-78\x00hang"); !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("goroutine de découverte jamais libérée")
		}
		time.Sleep(time.Millisecond)
	}
}
