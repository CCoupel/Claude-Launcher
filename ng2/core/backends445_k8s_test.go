package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// #445 (v8.3.0, LOT-2), test-writer — backends k8s cohérents admin/utilisateur et lecture de backends.json fiable (contracts/user-backends.md §2, user-resources.md §4.1).
// Écrits depuis le plan AVANT le code (TDD). Règle : un backend k8s PROPRE sans namespace ou sans pvc fait refuser TOUT le fichier des backends propres de l'identité (admin compris),
// message `backend « <nom> » : <namespace|pvc> obligatoire (backend k8s) — backends propres désactivés jusqu'à correction` ; les backends de la PLATEFORME restent rendus.
//
// Hypothèse signalée (handoff) : l'erreur du fichier propre refusé est lisible par (a) l'erreur de LoadBackends (identité sans backends de plateforme) ou (b) la méthode
// Identity.OwnBackendsErr() error (identité qui reçoit la plateforme : LoadBackends rend alors la plateforme sans erreur). Appel par réflexion : aucune dépendance de compilation au futur code.

const (
	p445Admin = "github-4451"
	p445User  = "github-4452"
)

// h445Identity : identité (admin = AdminCaps, utilisateur = aucune capacité) dont le backends.json propre est `content`, config de la plateforme isolée.
func h445Identity(t *testing.T, id string, admin bool, content string) Identity {
	t.Helper()
	unixOnly(t)
	withHome(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv(SecretsDirVar, filepath.Join(t.TempDir(), "secrets"))
	sp, err := NewIdentity(id)
	if err != nil {
		t.Fatal(err)
	}
	if admin {
		sp = sp.WithCaps(AdminCaps)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	h445Platform(t) // la plateforme existe toujours (seule l'identité avec CapPlatformBackends la voit)
	if content != "" {
		if err := os.WriteFile(sp.BackendsPath(), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return sp
}

// h445Platform : backends.json de la PLATEFORME (docker « plat-dock » et k8s « plat-k8s » SANS pvc : un backend de plateforme n'est jamais soumis à la règle des backends propres).
func h445Platform(t *testing.T) {
	t.Helper()
	const plat = `{"backends": {` +
		`"plat-dock": {"type": "docker", "host": "tcp://93.184.216.34:2376", "volume": "pv"},` +
		`"plat-k8s": {"type": "k8s", "namespace": "ns-plat"}}}`
	if err := os.MkdirAll(filepath.Dir(BackendsPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(BackendsPath(), []byte(plat), 0o600); err != nil {
		t.Fatal(err)
	}
}

// h445OwnErr : erreur du fichier propre refusé — OwnBackendsErr() par réflexion (absente → échec lisible), sinon l'erreur de LoadBackends.
func h445OwnErr(t *testing.T, sp Identity, loadErr error) error {
	t.Helper()
	if loadErr != nil {
		return loadErr
	}
	m := reflect.ValueOf(sp).MethodByName("OwnBackendsErr")
	if !m.IsValid() {
		t.Errorf("LoadBackends ne signale aucune erreur et Identity.OwnBackendsErr() n'existe pas : le refus du fichier propre n'est visible nulle part")
		return nil
	}
	out := m.Call(nil)
	if len(out) == 0 {
		return nil
	}
	err, _ := out[0].Interface().(error)
	return err
}

func h445Names(bs []BackendConf) []string {
	var n []string
	for _, b := range bs {
		n = append(n, b.Name)
	}
	return n
}

// Deux backends propres : « bon » (docker, valide) et « fautif » (k8s) — le fautif entraîne le refus du fichier entier, « bon » compris.
func h445File(k8s string) string {
	return `{"backends": {"bon": {"type": "docker", "host": "tcp://93.184.216.35:2376", "volume": "v"}, "fautif": {` + k8s + `}}}`
}

// ── refus en bloc : admin et utilisateur × sans namespace / sans pvc ─────────────────────────────

func TestBackends445K8sIncompletRefusEnBloc(t *testing.T) {
	cas := []struct{ nom, k8s, champ string }{
		{"sans namespace", `"type": "k8s", "pvc": "pvc-1", "kubeconfig": true`, "namespace"},
		{"sans pvc", `"type": "k8s", "namespace": "ns", "kubeconfig": true`, "pvc"},
		{"volumes sans pvc (volumes ne remplace pas pvc)", `"type": "k8s", "namespace": "ns", "volumes": {"/space": "pvc-x"}, "kubeconfig": true`, "pvc"},
	}
	for _, role := range []struct {
		nom   string
		id    string
		admin bool
	}{{"admin", p445Admin, true}, {"utilisateur", p445User, false}} {
		for _, c := range cas {
			t.Run(role.nom+" "+c.nom, func(t *testing.T) {
				sp := h445Identity(t, role.id, role.admin, h445File(c.k8s))
				if !role.admin { // un utilisateur ne reçoit pas la plateforme : son refus est l'erreur de LoadBackends
					bs, err := sp.LoadBackends()
					assertRefus445(t, h445OwnErr(t, sp, err), c.champ)
					for _, n := range h445Names(bs) {
						if n == "bon" || n == "fautif" {
							t.Errorf("backend propre %q chargé malgré le refus en bloc : %v", n, h445Names(bs))
						}
					}
					return
				}
				bs, err := sp.LoadBackends()
				assertRefus445(t, h445OwnErr(t, sp, err), c.champ)
				got := map[string]bool{}
				for _, n := range h445Names(bs) {
					got[n] = true
				}
				if got["bon"] || got["fautif"] {
					t.Errorf("backends propres chargés malgré le refus en bloc (admin compris) : %v", h445Names(bs))
				}
				if !got["plat-dock"] || !got["plat-k8s"] {
					t.Errorf("les backends de la PLATEFORME doivent rester rendus quand le fichier propre est refusé : %v", h445Names(bs))
				}
			})
		}
	}
}

// Message : nomme le backend (court) et le champ ; « obligatoire (backend k8s) », « backends propres désactivés jusqu'à correction » ; jamais de chemin ni de contenu du fichier.
func assertRefus445(t *testing.T, err error, champ string) {
	t.Helper()
	if err == nil {
		t.Errorf("fichier propre refusé attendu (backend k8s sans %s), aucune erreur", champ)
		return
	}
	m := err.Error()
	for _, w := range []string{"fautif", champ, "obligatoire", "backends propres désactivés"} {
		if !strings.Contains(m, w) {
			t.Errorf("message sans %q : %s", w, m)
		}
	}
	if strings.Contains(m, "93.184.216") {
		t.Errorf("le message laisse passer le contenu du fichier : %s", m)
	}
}

// Un backend k8s COMPLET (namespace + pvc) est chargé, pour l'admin comme pour l'utilisateur : la règle ne refuse que l'incomplet.
func TestBackends445K8sCompletAccepte(t *testing.T) {
	for _, role := range []struct {
		nom   string
		id    string
		admin bool
	}{{"admin", p445Admin, true}, {"utilisateur", p445User, false}} {
		t.Run(role.nom, func(t *testing.T) {
			sp := h445Identity(t, role.id, role.admin, h445File(`"type": "k8s", "namespace": "ns", "pvc": "pvc-1", "kubeconfig": true`))
			bs, err := sp.LoadBackends()
			if err != nil {
				t.Fatalf("backend k8s complet refusé : %v", err)
			}
			got := map[string]bool{}
			for _, n := range h445Names(bs) {
				got[n] = true
			}
			if !got["bon"] || !got["fautif"] {
				t.Errorf("backends propres attendus (bon, fautif) : %v", h445Names(bs))
			}
		})
	}
}

// Risque du planner : un backend k8s de la PLATEFORME sans pvc, vu par une identité (admin ou utilisateur avec la plateforme), n'est ni refusé ni retiré — la règle ne vaut que pour les backends PROPRES.
func TestBackends445K8sPlateformeSansPvcResteVisible(t *testing.T) {
	for _, role := range []struct {
		nom   string
		id    string
		admin bool
	}{{"admin", p445Admin, true}, {"identité avec CapPlatformBackends", p445User, false}} {
		t.Run(role.nom, func(t *testing.T) {
			sp := h445Identity(t, role.id, role.admin, h445File(`"type": "k8s", "namespace": "ns", "pvc": "pvc-1", "kubeconfig": true`))
			if !role.admin {
				sp = sp.WithCaps(CapPlatformBackends)
			}
			bs, err := sp.LoadBackends()
			if err != nil {
				t.Fatalf("backend k8s de plateforme sans pvc : chargement refusé (%v)", err)
			}
			got := map[string]bool{}
			for _, n := range h445Names(bs) {
				got[n] = true
			}
			for _, n := range []string{"plat-k8s", "plat-dock", "bon", "fautif"} {
				if !got[n] {
					t.Errorf("backend %q absent (plateforme sans pvc : visible, propres complets : visibles) : %v", n, h445Names(bs))
				}
			}
			if m := reflect.ValueOf(sp).MethodByName("OwnBackendsErr"); m.IsValid() { // fichier propre complet : aucune erreur
				if err, _ := m.Call(nil)[0].Interface().(error); err != nil {
					t.Errorf("aucune erreur de fichier propre attendue : %v", err)
				}
			}
		})
	}
}

// ── ValidateBackends : mêmes messages pour l'admin et l'utilisateur ──────────────────────────────

func TestBackends445ValidateBackendsMemesMessages(t *testing.T) {
	cas := []struct{ nom, k8s, champ string }{
		{"sans namespace", `"type": "k8s", "pvc": "pvc-1", "kubeconfig": true`, "namespace"},
		{"sans pvc", `"type": "k8s", "namespace": "ns", "kubeconfig": true`, "pvc"},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			content := []byte(`{"backends": {"fautif": {` + c.k8s + `}}}`)
			admin := h445Identity(t, p445Admin, true, "")
			user := h445Identity(t, p445User, false, "")
			msgs := func(ps []ConfigProblem) []string {
				var out []string
				for _, p := range ps {
					if p.Severity == SevError {
						out = append(out, p.Message)
					}
				}
				return out
			}
			a, u := msgs(admin.ValidateBackends(content)), msgs(user.ValidateBackends(content))
			if len(a) == 0 || len(u) == 0 {
				t.Fatalf("refus attendu à l'enregistrement pour les deux rôles (admin : %v, utilisateur : %v)", a, u)
			}
			if !reflect.DeepEqual(a, u) {
				t.Errorf("messages différents entre admin et utilisateur :\n admin       %v\n utilisateur %v", a, u)
			}
			for _, w := range []string{"fautif", c.champ, "obligatoire"} {
				if !strings.Contains(strings.Join(a, " | "), w) {
					t.Errorf("message sans %q : %v", w, a)
				}
			}
		})
	}
}

// ── backends.json : absent, illisible, remplacé entre deux lectures ──────────────────────────────

// Absent : aucun réglage, aucune erreur — l'identité sans plateforme n'a aucun backend, l'admin garde la plateforme.
func TestBackends445FichierAbsentAucunReglage(t *testing.T) {
	user := h445Identity(t, p445User, false, "")
	if bs, err := user.LoadBackends(); err != nil || len(bs) != 0 {
		t.Errorf("backends.json absent (utilisateur) : %v, %v ; aucun backend et aucune erreur attendus", h445Names(bs), err)
	}
	admin := h445Identity(t, p445Admin, true, "")
	bs, err := admin.LoadBackends()
	if err != nil {
		t.Errorf("backends.json absent (admin) : erreur %v", err)
	}
	if len(bs) < 2 {
		t.Errorf("backends.json absent (admin) : la plateforme doit rester rendue : %v", h445Names(bs))
	}
	if bs := h445UserRes(t, user); bs != "" {
		t.Errorf("backends.json absent : aucun réglage U attendu, vu %s", bs)
	}
}

// h445UserRes : réglage U (run_as) lu par LoadBackends sur un backend de l'identité, « » sans réglage.
func h445UserRes(t *testing.T, sp Identity) string {
	t.Helper()
	bs, _ := sp.LoadBackends()
	for _, b := range bs {
		if b.usr != nil && b.usr.RunAs != nil {
			return strings.TrimSpace(strings.Join([]string{itoa445(b.usr.RunAs.UID), itoa445(b.usr.RunAs.GID)}, ":"))
		}
	}
	return ""
}

func itoa445(n int64) string { b, _ := json.Marshal(n); return string(b) }

// Illisible (JSON invalide ou droits) : erreur NOMMÉE (le fichier), démarrage refusé, jamais un repli (ni sur la plateforme seule, ni sur « aucun réglage »).
func TestBackends445FichierIllisibleErreurNommeeSansRepli(t *testing.T) {
	cas := []struct {
		nom  string
		pose func(t *testing.T, p string)
	}{
		{"JSON invalide", func(t *testing.T, p string) {
			if err := os.WriteFile(p, []byte(`{"backends": {"x": `), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"droits refusés", func(t *testing.T, p string) {
			if os.Geteuid() == 0 {
				t.Skip("root lit tout : refus de droits invérifiable")
			}
			if err := os.WriteFile(p, []byte(`{"backends": {}}`), 0o000); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, role := range []struct {
		nom   string
		id    string
		admin bool
	}{{"admin", p445Admin, true}, {"utilisateur", p445User, false}} {
		for _, c := range cas {
			t.Run(role.nom+" "+c.nom, func(t *testing.T) {
				unixOnly(t)
				sp := h445Identity(t, role.id, role.admin, "")
				c.pose(t, sp.BackendsPath())
				bs, err := sp.LoadBackends()
				if err == nil {
					t.Fatalf("fichier illisible : erreur nommée attendue, vu %v", h445Names(bs))
				}
				if !strings.Contains(err.Error(), "backends.json") {
					t.Errorf("l'erreur ne nomme pas le fichier : %v", err)
				}
				if len(bs) != 0 {
					t.Errorf("repli silencieux sur %v : démarrage refusé attendu", h445Names(bs))
				}
			})
		}
	}
}

// Lecture unique : backends.json est lu UNE fois par chargement — les backends propres et le niveau U (defaults.run_as) viennent du MÊME contenu.
// Le fichier est remplacé atomiquement en boucle entre A (backend « a », uid 1111) et B (backend « b », uid 2222) : une lecture double lirait parfois A pour les backends et B pour U.
func TestBackends445LectureUniqueRemplaceEntreDeuxLectures(t *testing.T) {
	unixOnly(t)
	sp := h445Identity(t, p445User, false, "")
	mk := func(name string, uid int) []byte {
		return []byte(`{"backends": {"` + name + `": {"type": "docker", "host": "tcp://93.184.216.35:2376", "volume": "v"}}, "defaults": {"run_as": {"uid": ` + itoa445(int64(uid)) + `, "gid": ` + itoa445(int64(uid)) + `}}}`)
	}
	A, B := mk("a", 1111), mk("b", 2222)
	if err := os.WriteFile(sp.BackendsPath(), A, 0o600); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tmp := sp.BackendsPath() + ".swap"
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			c := A
			if i%2 == 1 {
				c = B
			}
			if os.WriteFile(tmp, c, 0o600) == nil {
				_ = os.Rename(tmp, sp.BackendsPath())
			}
		}
	}()
	defer func() { close(stop); wg.Wait() }()
	want := map[string]int64{"a": 1111, "b": 2222}
	for i := 0; i < 1500; i++ {
		bs, err := sp.LoadBackends()
		if err != nil || len(bs) != 1 {
			continue // lecture d'un état transitoire : sans objet pour ce test
		}
		b := bs[0]
		if b.usr == nil || b.usr.RunAs == nil {
			t.Fatalf("itération %d : niveau U absent pour le backend %q", i, b.Name)
		}
		if b.usr.RunAs.UID != want[b.Name] {
			t.Fatalf("itération %d : backend %q (fichier %s) mais uid de U = %d : deux lectures de backends.json (lecture unique attendue)", i, b.Name, b.Name, b.usr.RunAs.UID)
		}
	}
}

// « volumes » ne remplace pas « pvc » : à l'enregistrement, un backend k8s avec namespace et volumes mais sans pvc est refusé, pvc nommé (admin ; l'utilisateur n'a pas « volumes » dans sa liste blanche : son refus peut aussi le citer).
func TestBackends445ValidateBackendsVolumesNeRemplacePasPvc(t *testing.T) {
	content := []byte(`{"backends": {"fautif": {"type": "k8s", "namespace": "ns", "volumes": {"/space": "pvc-x"}, "kubeconfig": true}}}`)
	for _, role := range []struct {
		nom   string
		id    string
		admin bool
	}{{"admin", p445Admin, true}, {"utilisateur", p445User, false}} {
		t.Run(role.nom, func(t *testing.T) {
			sp := h445Identity(t, role.id, role.admin, "")
			var msgs []string
			for _, p := range sp.ValidateBackends(content) {
				if p.Severity == SevError {
					msgs = append(msgs, p.Message)
				}
			}
			all := strings.Join(msgs, " | ")
			if !strings.Contains(all, "fautif") || !strings.Contains(all, "pvc") || !strings.Contains(all, "obligatoire") {
				t.Errorf("refus « pvc obligatoire » nommant le backend attendu, vu %v", msgs)
			}
		})
	}
}
