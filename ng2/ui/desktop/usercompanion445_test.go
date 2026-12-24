package desktop

import (
	"context"
	"os"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #445 (v8.3.0, LOT-2), test-writer — un backends.json qui devient REFUSÉ (backend k8s propre sans pvc) désactive les backends propres, il ne les SUPPRIME pas : le compagnon d'un backend propre
// existant n'est jamais retiré (aucun RemoveCompanion : ni « rm » du conteneur compagnon), aucun compagnon n'est tenté pour le fichier refusé, et à la correction rien n'est recréé inutilement.
// Deux cas : identité AVEC la capacité plateforme (LoadBackends rend la plateforme sans erreur : les backends propres « disparaissent » de la liste) et SANS (LoadBackends en erreur : passe abandonnée).
// Mesure : le journal du faux docker (ut4) et du faux kubectl (même journal) — passes de réconciliation appelées directement.

const (
	ownOK445     = "backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n"
	ownRefused   = ownOK445 + "  fautif:\n    type: k8s\n    namespace: ns\n    kubeconfig: true\n" // k8s sans pvc : fichier entier refusé
	platBackends = `{"backends": {"plat": {"type": "docker", "host": "tcp://93.184.216.34:2376", "volume": "pv"}}}`
)

// h445Pass : une passe de réconciliation du compagnon de l'identité (instance provisoire, comme la boucle du serveur) ; rend les appels faits pendant la passe.
func h445Pass(t *testing.T, u *ut4, us *userSpace) []string {
	t.Helper()
	from := len(strings.Split(u.calls(), "\n"))
	us.reconcileCompanions(context.Background(), false)
	return since372(u, from)
}

func h445Space(t *testing.T, platform bool) (*ut4, *userSpace, core.Identity) {
	t.Helper()
	u := ut4StartOpt(t, "", true)
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	if platform {
		sp = sp.WithCaps(core.CapPlatformBackends)
		if err := os.MkdirAll(dirOf445(core.BackendsPath()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(core.BackendsPath(), []byte(platBackends), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(sp.BackendsPath(), []byte(ownOK445), 0o600); err != nil {
		t.Fatal(err)
	}
	us := &userSpace{sp: sp, login: "alice", done: make(chan struct{})}
	t.Cleanup(func() { close(us.done) })
	return u, us, sp
}

func dirOf445(p string) string { return p[:strings.LastIndex(p, "/")] }

func has445(calls []string, subs ...string) []string {
	var out []string
	for _, l := range calls {
		ok := true
		for _, s := range subs {
			ok = ok && strings.Contains(l, s)
		}
		if ok {
			out = append(out, l)
		}
	}
	return out
}

func TestCompagnon445FichierRefuseNeSupprimePasLesCompagnons(t *testing.T) {
	for _, c := range []struct {
		nom      string
		platform bool
	}{{"avec la capacité plateforme", true}, {"sans la capacité plateforme", false}} {
		t.Run(c.nom, func(t *testing.T) {
			u, us, sp := h445Space(t, c.platform)
			h445Pass(t, u, us) // état de départ : fichier sain, compagnons connus et créés

			// le fichier devient refusé
			if err := os.WriteFile(sp.BackendsPath(), []byte(ownRefused), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := h445Pass(t, u, us)
			if rm := has445(calls, "ARGV: rm "); len(rm) > 0 {
				t.Errorf("fichier refusé : le compagnon d'un backend propre est supprimé (désactivé ≠ supprimé) : %v", rm)
			}
			if kc := has445(calls, "ARGV: ", "namespace"); len(kc) > 0 { // aucun appel kubectl vers le backend refusé « fautif »
				t.Errorf("aucun compagnon ne doit être tenté sur le backend k8s du fichier refusé : %v", kc)
			}
			for _, l := range calls {
				if strings.Contains(l, "kubectl") || strings.Contains(l, "ARGV: get statefulset") || strings.Contains(l, "--namespace") {
					t.Errorf("appel k8s pendant la passe d'un fichier refusé : %s", l)
				}
			}
			if run := has445(calls, "ARGV: run ", "--files-"); len(run) > 0 {
				t.Errorf("aucun compagnon ne doit être créé pendant un refus : %v", run)
			}
			// les compagnons existent toujours
			if co, _ := os.ReadFile(u.state + ".co"); strings.Count(string(co), "--files-") == 0 {
				t.Errorf("plus aucun compagnon après le refus : %q", co)
			}

			// le fichier est corrigé : pas de recréation inutile
			if err := os.WriteFile(sp.BackendsPath(), []byte(ownOK445), 0o600); err != nil {
				t.Fatal(err)
			}
			calls = h445Pass(t, u, us)
			if run := has445(calls, "ARGV: run ", "--files-"); len(run) > 0 {
				t.Errorf("fichier corrigé : le compagnon est recréé alors qu'il n'a jamais été supprimé : %v", run)
			}
			if rm := has445(calls, "ARGV: rm "); len(rm) > 0 {
				t.Errorf("fichier corrigé : suppression inattendue : %v", rm)
			}
		})
	}
}
