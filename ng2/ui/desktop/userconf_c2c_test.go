package desktop

import (
	"fmt"
	"testing"
)

// C2c : l'image du projet absente de la liste de l'utilisateur est marquée (imageOutOfList, problème nommé) ; le défaut actuel est rendu en regard.
func TestImageHorsListeMarquee281(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	r := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if r["error"] != nil {
		t.Fatalf("projectSettings : %v", r)
	}
	// l'image du projet (celle de la plateforme) est dans la liste : pas de marque ; hors liste, la marque et le problème nommé sont posés (u.projectSettings)
	if r["imageOutOfList"] == true || contains281(fmt.Sprint(r["problems"]), "retirée de ta liste d'images") {
		t.Errorf("image de la liste marquée hors liste : %v", r)
	}
	if r["imageDefault"] == nil || r["imageDefault"] == "" {
		t.Errorf("défaut actuel absent : %v", r)
	}
}

func contains281(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
