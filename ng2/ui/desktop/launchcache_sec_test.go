package desktop

import "testing"

// Audit security M1 (#451) : le cache de settings.json est propre à l'identité — même identifiant de projet, deux comptes, valeurs différentes.
func TestLaunchCacheIsPerIdentity(t *testing.T) {
	launchCachePut("github-1", "d/cat/p", []byte(`{"model":"opus"}`))
	launchCachePut("github-2", "d/cat/p", []byte(`{"model":"haiku"}`))
	if v, ok := launchCacheGet("github-1", "d/cat/p"); !ok || string(v) != `{"model":"opus"}` {
		t.Fatalf("github-1 : %q %v", v, ok)
	}
	if v, ok := launchCacheGet("github-2", "d/cat/p"); !ok || string(v) != `{"model":"haiku"}` {
		t.Fatalf("github-2 : %q %v", v, ok)
	}
	if _, ok := launchCacheGet("github-3", "d/cat/p"); ok {
		t.Fatal("une identité qui n'a rien écrit lit le cache d'une autre")
	}
}
