package core

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #284 (QUALIF) : un 404 de /files d'un projet en marche dit sa cause au journal du launcher (jamais dans la réponse, jamais un chemin) — résolution à sortie
// inattendue, ou refus de la commande.
func TestFiles404DitSaCauseAuJournal284(t *testing.T) {
	dir, e := hostileFake(t)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	g := NewUserGate()
	_ = os.WriteFile(filepath.Join(dir, "resolve.out"), []byte("d\n/space/PROJETS/cat/p\n"), 0o644) // 2 lignes au lieu de 3
	rec := serveOnce(e, g, "")
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "/space") {
		t.Errorf("réponse : %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "sortie inattendue") || strings.Contains(logs.String(), "/space/PROJETS") {
		t.Errorf("journal : %q", logs.String())
	}
}
