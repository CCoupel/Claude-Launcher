package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-1.1 (#381) — REPRODUCTION ROUGE : un serveur avec UNE identité admin, aucun utilisateur et aucune requête de client, dont le backend porte un projet.
// Contrat v8 §5.2 : la réconciliation passe au démarrage du serveur sur toutes les identités connues (admin comprise), sans dépendre d'une requête.
// Aujourd'hui (7.2.0) elle n'existe que dans userSpace : l'admin n'a jamais de compagnon. Le test échoue sur l'assertion « compagnon créé », pas sur un blocage.
// Vert après LOT-1.3. Statut `regression` dans tests/INDEX.md.

const fake381Docker = `#!/bin/sh
[ "$1" = "-H" ] && shift 2
D="$FAKE381"
echo "ARGV: $*" >> "$D/calls.log"
case "$1" in
  version) echo 27.0.0 ;;
  ps) case "$*" in
        *cl.companion=files*) [ -f "$D/co" ] && cat "$D/co"; true ;;
        *) cat "$D/state" ;;
      esac ;;
  run) name=""; labels=""; a=""
       for x in "$@"; do case "$a" in --name) name="$x";; --label|-l) labels="$labels,$x";; esac; a="$x"; done
       case "$name" in *--files-*) echo "$name|running|fake-image|${labels#,}" >> "$D/co"; mkdir -p "$D/marks"; : > "$D/marks/ready" ;; esac
       echo abc123 ;;
  inspect) echo "true||local-admin|" ;;
  *) : ;;
esac
`

func TestAdminSansUtilisateurLeCompagnonDuBackendEstReconcilieAuDemarrage381(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	// le projet de l'admin GitHub du serveur (ccoupel = github-3333) ET celui de local-admin : chaque identité ne voit que le sien (étiquette cl.user)
	var state string
	for _, uid := range []string{"github-3333", "local-admin"} {
		obj := core.UserObjName(uid, "cat", "proj")
		state += obj + "|running|img|cl.launcher=ng2,cl.backend=d,cl.user=" + uid + ",cl.category=cat,cl.project=proj,cl.ctr=" + obj + "\n"
	}
	if err := os.WriteFile(filepath.Join(d, "state"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fake381Docker), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE381", d)
	defer companionFirst.Set(companionFirst.Set(20 * time.Millisecond)) // première passe tout de suite : aucune attente de 5 s
	defer companionEvery.Set(companionEvery.Set(50 * time.Millisecond)) // le backend est déclaré après le démarrage : la passe suivante le voit sans attendre la minute
	s := sp255Server(t)
	_ = s // aucun appel de client : seul le démarrage du serveur compte
	if err := os.WriteFile(core.BackendsPath(), []byte("backends:\n  d:\n    type: docker\n    volume: vol\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// chaque identité (l'admin GitHub github-3333 ET local-admin) a SON compagnon, au nom propre (CompanionObjName) et à l'étiquette cl.user propre : un seul compagnon, ou celui d'une autre identité, ne suffit pas
	want := map[string]string{}
	for _, uid := range []string{"github-3333", "local-admin"} {
		want[uid] = core.CompanionObjName(uid, "d")
	}
	var calls []string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(filepath.Join(d, "calls.log"))
		calls = strings.Split(string(b), "\n")
		missing := ""
		for uid, name := range want {
			ok := false
			for _, l := range calls {
				if strings.Contains(l, "run ") && strings.Contains(l, name) && strings.Contains(l, "cl.user="+uid) {
					ok = true
				}
			}
			if !ok {
				missing += uid + " "
			}
		}
		if missing == "" {
			return
		}
		time.Sleep(25 * time.Millisecond) // sondage borné d'une condition, pas une attente fixe
	}
	t.Fatalf("#381 : compagnon manquant pour une identité admin (attendus %v, projet présent, zéro requête de client). Appels docker : %q", want, strings.Join(calls, "\n"))
}
