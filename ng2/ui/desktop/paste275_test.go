package desktop

import (
	"strings"
	"testing"
)

// #275 cycle 2 : dans un navigateur, Ctrl+V / Maj+Inser laissent l'évènement natif « paste » à xterm (aucune autorisation
// de presse-papiers) ; le chemin readText n'est gardé que pour la fenêtre native et le clic droit.
func TestPasteKeyUsesNativePasteEventInBrowser275(t *testing.T) {
	js := asset(t, "app.js")
	i := strings.Index(js, "évènement natif « paste » (xterm")
	if i < 0 {
		t.Fatal("collage par l'évènement natif paste absent de terminalKey")
	}
	w := js[i : i+900]
	if !strings.Contains(w, "isWebClient() && !clip.readOnly()") || !strings.Contains(w, "return false") {
		t.Error("terminalKey doit rendre la main à l'évènement paste natif côté navigateur")
	}
	if strings.Index(w, "ev.preventDefault(); clipPaste(clip)") < strings.Index(w, "isWebClient()") {
		t.Error("le chemin clipPaste (fenêtre native) doit suivre le cas navigateur")
	}
}
