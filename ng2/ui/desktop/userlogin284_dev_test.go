package desktop

import (
	"sync"
	"testing"

	"claude-launcher-ng2/core"
)

// Le login d'un utilisateur est mis à jour par get() à chaque requête et lu par les ouvertures de projet : aucune course (go test -race).
func TestLoginDeLUtilisateurSansCourse284(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	_ = sp.Ensure()
	h := &spaceHub{}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				name := "alice"
				if (i+j)%2 == 0 {
					name = "alice-2"
				}
				h.get(sp, name)
			}
		}(i)
		go func() {
			defer wg.Done()
			u := h.get(sp, "alice")
			for j := 0; j < 200; j++ {
				_ = core.UserBrowserSessionEnv(u.loginName(), "cat", "proj")
				_ = u.info()
			}
		}()
	}
	wg.Wait()
	if n := h.get(sp, "alice-9").loginName(); n != "alice-9" {
		t.Errorf("login = %q", n)
	}
}
