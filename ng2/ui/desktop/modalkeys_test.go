package desktop

import (
	"os"
	"strings"
	"testing"
)

// #modalbox est un élément unique réutilisé par toutes les boîtes : `box.textContent = ''` ne retire pas la
// propriété onkeydown posée par confirmBox / relaunchBox (O/Y confirment, N ferme). Sans remise à zéro dans
// openModal, « n » fermait la fenêtre de configuration ouverte après une confirmation (« o »/« y » y étaient avalés).
func TestOpenModalResetsKeyHandler(t *testing.T) {
	b, err := os.ReadFile("frontend/app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	i := strings.Index(src, "function openModal(")
	if i < 0 {
		t.Fatal("openModal introuvable")
	}
	fn := src[i:]
	if j := strings.Index(fn, "\n}\n"); j > 0 {
		fn = fn[:j]
	}
	r, bd := strings.Index(fn, "box.onkeydown = null"), strings.Index(fn, "build(box)")
	if r < 0 || bd < 0 || r > bd {
		t.Fatalf("openModal doit remettre box.onkeydown à null AVANT build(box) :\n%s", fn)
	}
}
