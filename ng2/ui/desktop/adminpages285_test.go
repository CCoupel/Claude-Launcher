package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// #285 (QUALIF 7.1.0.22) : un VRAI admin derrière le proxy (rôle issu de auth.admins, source loopback) charge les pages d'Administration — configFiles, puis configModel et
// configOpen pour hub (Ce poste, Serveur de maquettes, Interface web), config.conf (Plateforme), env.yaml, backends.yaml : aucune réponse pendante au-delà de 5 s, aucune
// erreur, aucun refus R1 ou « réservé », une réponse JSON de taille raisonnable.
func TestPagesDAdministrationPourUnAdmin285(t *testing.T) {
	s := ed255Start(t)
	type call struct {
		m    string
		args map[string]any
	}
	calls := []call{{"configFiles", map[string]any{}}, {"clientInfo", map[string]any{}}, {"launcherInfo", map[string]any{}}, {"tools", map[string]any{}}}
	for _, k := range []string{"hub", "config.conf", "env.yaml", "backends.yaml"} {
		calls = append(calls, call{"configModel", map[string]any{"kind": k}})
		if k != "hub" { // la page « Ce poste » lit configModel (le front n'appelle pas configOpen pour hub)
			calls = append(calls, call{"configOpen", map[string]any{"kind": k}})
		}
	}
	for _, c := range calls {
		b, _ := json.Marshal(c.args)
		t0 := time.Now()
		done := make(chan struct{})
		var raw, errMsg string
		var res map[string]any
		go func() { raw, errMsg, res = ed255Do(t, s, "ccoupel", c.m, c.args); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Errorf("%s %s : réponse pendante après 5 s", c.m, b)
			continue
		}
		d := time.Since(t0)
		switch {
		case errMsg != "":
			t.Errorf("%s %s : erreur pour l'admin : %s", c.m, b, errMsg)
		case res != nil && (res["forbidden"] != nil || res["ok"] == false):
			t.Errorf("%s %s : refus pour l'admin : %.200s", c.m, b, raw)
		case strings.Contains(raw, "réservé"):
			t.Errorf("%s %s : « réservé » inattendu pour l'admin : %.200s", c.m, b, raw)
		case len(raw) > 2<<20:
			t.Errorf("%s %s : réponse énorme (%d octets)", c.m, b, len(raw))
		}
		t.Logf("%s %s : %v, %d octets", c.m, b, d, len(raw))
		if c.m == "configModel" && string(b) == `{"kind":"hub"}` {
			t.Logf("hub : %s", raw)
		}
	}
}

// L'admin derrière le proxy : rôle admin, access.deny sans clé de configuration, init et flux d'évènements répondent vite.
func TestAdminDerriereLeProxyEtatEtFlux285(t *testing.T) {
	s := ed255Start(t)
	raw, errMsg, res := ed255Do(t, s, "ccoupel", "clientInfo", map[string]any{})
	if errMsg != "" || res == nil {
		t.Fatalf("clientInfo : %s %s", errMsg, raw)
	}
	acc, _ := res["access"].(map[string]any)
	if acc == nil || acc["role"] != "admin" {
		t.Fatalf("rôle admin attendu : %s", raw)
	}
	for _, k := range []string{"configSave", "configApply", "hub", "relaunch", "userList", "backendSecretSet"} {
		if strings.Contains(raw, `"`+k) && strings.Contains(fmt.Sprint(acc["deny"]), k) {
			t.Errorf("%s refusé à l'admin (access.deny) : %s", k, fmt.Sprint(acc["deny"]))
		}
	}
	t0 := time.Now()
	if raw, errMsg, res := ed255Do(t, s, "ccoupel", "init", map[string]any{}); errMsg != "" || res["state"] == nil || time.Since(t0) > 5*time.Second {
		t.Errorf("init : %s %s (%v)", errMsg, raw[:min(len(raw), 200)], time.Since(t0))
	}
	ev, cancel := streamOf285(t, s, "ccoupel")
	defer cancel()
	if len(ev.wait("state", 5*time.Second)) == 0 {
		t.Errorf("flux d'évènements de l'admin : aucun état reçu en 5 s (évènements : %v)", ev.evs)
	}
}

// streamOf285 : flux SSE d'une identité derrière le proxy (comme ut4.stream, pour un serveur déjà démarré).
func streamOf285(t *testing.T, s *px172, user string) (*sse, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+fmt.Sprint(s.port)+"/api/events", nil)
	req.Host = px172Ext
	req.Header.Set("X-Forwarded-User", user)
	req.Header.Set("X-Forwarded-For", "192.168.1.20")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	ev := &sse{}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "data: ") {
				ev.mu.Lock()
				ev.evs = append(ev.evs, strings.TrimPrefix(l, "data: "))
				ev.mu.Unlock()
			}
		}
	}()
	return ev, cancel
}

// #360 : le flux d'un admin dont le compte GitHub n'est pas résolu (API indisponible ou login inconnu) reçoit QUAND MÊME l'état à l'ouverture — jamais seulement au prochain changement (qui,
// en CI, n'arrive pas dans les 5 s). Le compte non résolu est la cause : attachAdminSub sortait sans rien émettre. ccoupel est inconnu du faux GitHub de ed255Start.
func TestAdminStreamStateWithoutResolvedAccount360(t *testing.T) {
	s := ed255Start(t)
	if _, errMsg, res := ed255Do(t, s, "ccoupel", "clientInfo", map[string]any{}); errMsg != "" || res == nil {
		t.Fatalf("clientInfo : %s", errMsg)
	}
	time.Sleep(300 * time.Millisecond) // laisse passer l'éventuel état de démarrage : seul celui provoqué par l'OUVERTURE du flux compte
	ev, cancel := streamOf285(t, s, "ccoupel")
	defer cancel()
	if len(ev.wait("state", 1500*time.Millisecond)) == 0 {
		t.Errorf("aucun état dans les 1,5 s après l'ouverture du flux admin (évènements : %v)", ev.evs)
	}
}

// `init` ne dépend pas de la lenteur d'un backend : les lignes arrivent par l'évènement d'état (un kubectl qui ne répond pas ne retient pas l'interface).
func TestInitNAttendPasUnBackendLent285(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("faux kubectl POSIX")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte("#!/bin/sh\nsleep 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := ed255Start(t)
	t0 := time.Now()
	raw, errMsg, res := ed255Do(t, s, "ccoupel", "init", map[string]any{})
	if errMsg != "" || res["state"] == nil {
		t.Fatalf("init : %s %s", errMsg, raw[:min(len(raw), 200)])
	}
	if d := time.Since(t0); d > 2500*time.Millisecond {
		t.Errorf("init a attendu le backend lent : %v", d)
	}
}
