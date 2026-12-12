package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LOT-1.4a (revue) — la page Backends (instance de l'identité admin) écrit l'INTENTION d'audit avant l'exécution : journal inaccessible = écriture refusée (échec fermé), le fichier n'est pas touché.
func TestPageBackendsRefuseeSansJournalDAudit(t *testing.T) {
	px172Env(t)
	s := px172Start(t, false)
	s.call("ccoupel", px172Ext, `{"method":"refresh","args":{}}`) // le journal existe
	p := filepath.Join(s.cache, "audit.jsonl")
	_ = os.Remove(p)
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"method":"configSave","args":{"kind":"backends.yaml","content":"backends: {}\n"}}`,
		`{"method":"configApply","args":{"kind":"backends.yaml","changes":[]}}`,
		`{"method":"backendSecretDelete","args":{"backend":"x","what":"kubeconfig"}}`,
	} {
		v, st := s.call("ccoupel", px172Ext, body)
		if st != 200 || d183Find(v, "ok") != false || !strings.Contains(fmt.Sprint(d183Find(v, "msg")), "journal d'audit inaccessible") {
			t.Errorf("%s : HTTP %d %v, attendu un refus « journal d'audit inaccessible »", body, st, v)
		}
	}
}
