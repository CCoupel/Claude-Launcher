package desktop

import "testing"

// #451 (sécurité) — le cache de settings.json du lancement est indexé par identité ET projet : deux identités de même
// clé de projet ne partagent rien (fuite inter-comptes), une même identité garde deux projets distincts.
func TestLaunchCacheSameIdentityTwoProjects451(t *testing.T) {
	launchCachePut("github-9", "d/cat/p1", []byte(`{"model":"opus"}`))
	launchCachePut("github-9", "d/cat/p2", []byte(`{"model":"haiku"}`))
	for id, want := range map[string]string{"d/cat/p1": `{"model":"opus"}`, "d/cat/p2": `{"model":"haiku"}`} {
		if v, ok := launchCacheGet("github-9", id); !ok || string(v) != want {
			t.Errorf("%s : %q %v, attendu %q", id, v, ok, want)
		}
	}
	if _, ok := launchCacheGet("github-9", "d/cat/p3"); ok {
		t.Error("projet jamais écrit lu depuis le cache")
	}
	// les clés ne se confondent pas par concaténation (identité « a » + « b/c » ≠ identité « a/b » + « c »)
	launchCachePut("a", "b/c", []byte("x"))
	if _, ok := launchCacheGet("a/b", "c"); ok {
		t.Error("clés confondues par concaténation")
	}
}
