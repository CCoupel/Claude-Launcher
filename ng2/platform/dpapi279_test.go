package platform

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// #279 (test-writer) — DPAPI (launcher-env.md « Windows (DPAPI) ») : portée utilisateur, entropie fixe. Hors Windows : « non disponible », jamais
// une clé « protégée » en clair. Sous Windows : aller-retour, l'entropie fait partie de la protection, le protégé n'est pas le clair.
func TestDPAPI279Portable(t *testing.T) {
	data, ent := []byte("clé de test 0123456789abcdefghijklmnop"), []byte("claude-launcher-ng2 vault v1")
	if runtime.GOOS != "windows" {
		if DPAPIAvailable() {
			t.Error("DPAPI annoncée disponible hors Windows")
		}
		if _, err := DPAPIProtect(data, ent); err == nil || !strings.Contains(err.Error(), "non disponible") {
			t.Errorf("Protect hors Windows : %v", err)
		}
		if _, err := DPAPIUnprotect(data, ent); err == nil || !strings.Contains(err.Error(), "non disponible") {
			t.Errorf("Unprotect hors Windows : %v", err)
		}
		return
	}
	if !DPAPIAvailable() {
		t.Fatal("DPAPI indisponible sous Windows")
	}
	p, err := DPAPIProtect(data, ent)
	if err != nil || bytes.Contains(p, data) || len(p) == 0 {
		t.Fatalf("Protect : %v, clair visible=%v", err, bytes.Contains(p, data))
	}
	if got, err := DPAPIUnprotect(p, ent); err != nil || !bytes.Equal(got, data) {
		t.Errorf("aller-retour : %q %v", got, err)
	}
	if _, err := DPAPIUnprotect(p, []byte("autre entropie")); err == nil {
		t.Error("déprotégé avec une autre entropie")
	}
	p[len(p)-1] ^= 0xff
	if _, err := DPAPIUnprotect(p, ent); err == nil {
		t.Error("blob altéré accepté")
	}
}
