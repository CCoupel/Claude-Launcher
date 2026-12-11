package desktop

import (
	"testing"

)

const envEditMention216 = "fermez le projet pour modifier son environnement"

func envChange216(mt any, pkgs ...any) map[string]any {
	return map[string]any{"mtime": mt, "changes": []any{map[string]any{"op": "set", "at": []string{"packages"}, "value": pkgs}}}
}

func setOwner216(t *testing.T, foreign, running string) {
	t.Helper()
	of, or := foreignOwner.Get(), runningOwner.Get()
	foreignOwner.Set(func(string) string { return foreign })
	runningOwner.Set(func(string) string { return running })
	t.Cleanup(func() { foreignOwner.Set(of); runningOwner.Set(or) })
}
