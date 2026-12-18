package core

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// v8.2.1 LOT-1 — tests de reproduction (RED avant le fix, verts après). Plan : .claude/workflow/plan-8.2.1.md.

// #393 : un hub dans un pod n'ajoute AUCUN backend « host » implicite (il était sondé puis « injoignable »).
func TestV821HostImplicitAbsentEnCluster393(t *testing.T) {
	t.Setenv(InClusterVar, "1")
	bs, err := backendsOf(backendsFile{})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Name == "host" {
			t.Fatalf("backend host implicite ajouté dans un pod : %+v", b)
		}
	}
}

// #393 : un « host » DÉCLARÉ n'est jamais écrasé par l'implicite.
func TestV821HostDeclareJamaisEcrase393(t *testing.T) {
	t.Setenv(InClusterVar, "0")
	bs, err := backendsOf(backendsFile{Backends: map[string]BackendConf{"host": {Type: "ssh", Host: "srv-declare"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Name == "host" {
			if b.Type != "ssh" || b.Host != "srv-declare" {
				t.Fatalf("host déclaré écrasé : %+v", b)
			}
			return
		}
	}
	t.Fatal("host déclaré disparu")
}

// #393 : poste (hors pod) inchangé — host implicite présent, de type host.
func TestV821HostPosteInchange393(t *testing.T) {
	t.Setenv(InClusterVar, "0")
	bs, err := backendsOf(backendsFile{})
	if err != nil {
		t.Fatal(err)
	}
	if len(bs) != 1 || bs[0].Name != "host" || bs[0].Type != "host" {
		t.Fatalf("poste : %+v", bs)
	}
}

// #418 : un jeton de connexion valide depuis plus de 8 h n'est PAS déclaré expiré sur la seule horloge (preuve : 401 de GET /user, jamais l'âge).
func TestV821JetonConnexionNonExpireSansPreuve418(t *testing.T) {
	var m MemToken
	if !m.Offer("gho_OAUTHCANARY", time.Now().Add(-9*time.Hour)) {
		t.Fatal("offre refusée")
	}
	st := m.State()
	if !st.Present {
		t.Fatal("jeton absent")
	}
	if !st.Expires.IsZero() && time.Until(st.Expires) <= 0 {
		t.Fatalf("jeton déclaré expiré sur le seul âge (échéance %v) : %+v", st.Expires, st)
	}
}

// #416 : le compagnon (k8s) monte <identité>/.claude en LECTURE SEULE sur /space/.claude (P1).
func TestV821CompagnonK8sMonteClaudeEnLectureSeule416(t *testing.T) {
	s15Setup(t)
	sp := s15Space(t, ccUID, "backends:\n  k:\n    type: k8s\n    kubeconfig: true\n    namespace: ns-a\n    pvc: pvc-a\n")
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Skipf("backend k8s de test indisponible : %v", err)
	}
	raw, err := Engine{bs[0]}.companionK8sManifest("debian:12")
	if err != nil {
		t.Fatal(err)
	}
	txt := strings.ReplaceAll(string(raw), " ", "")
	for _, want := range []string{`"subPath":"` + ccUID + `/.claude"`, `"mountPath":"/space/.claude"`, `"readOnly":true`} {
		if !strings.Contains(txt, want) {
			t.Errorf("manifeste k8s : %q attendu", want)
		}
	}
	if !strings.Contains(txt, `"subPath":"`+ccUID+`/PROJETS"`) {
		t.Error("le montage PROJETS doit rester")
	}
}

// #416 : le compagnon docker/podman monte <identité>/.claude en lecture seule sur /space/.claude.
func TestV821CompagnonDockerMonteClaudeEnLectureSeule416(t *testing.T) {
	e := ccEngine(t)
	argv, err := e.companionRunArgv("debian:12")
	if err != nil {
		t.Fatal(err)
	}
	s := ccHead(argv, "debian:12")
	if !strings.Contains(s, "subpath="+ccUID+"/.claude") || !strings.Contains(s, "dst=/space/.claude") {
		t.Fatalf("montage <id>/.claude sur /space/.claude attendu :\n%s", s)
	}
	for _, a := range argv {
		if strings.Contains(a, "dst=/space/.claude") {
			if !strings.Contains(a, "readonly") && !strings.Contains(a, ",ro") {
				t.Errorf("montage .claude non en lecture seule : %q", a)
			}
			return
		}
	}
	t.Error("argument de montage .claude introuvable")
}

// #416 (revue) : dans le manifeste k8s, le SEUL montage .claude est en lecture seule, sous-chemin <identité>/.claude.
func TestV821ManifesteK8sClaudeSeulementLectureSeule416(t *testing.T) {
	s15Setup(t)
	sp := s15Space(t, ccUID, "backends:\n  k:\n    type: k8s\n    kubeconfig: true\n    namespace: ns-a\n    pvc: pvc-a\n")
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Skipf("backend k8s de test indisponible : %v", err)
	}
	raw, err := Engine{bs[0]}.companionK8sManifest("debian:12")
	if err != nil {
		t.Fatal(err)
	}
	subs := iso316SubPaths(t, raw)
	var ro struct {
		Spec struct {
			Template struct {
				Spec struct {
					Containers []struct {
						VolumeMounts []struct {
							MountPath, SubPath string
							ReadOnly           bool `json:"readOnly"`
						} `json:"volumeMounts"`
					} `json:"containers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(raw, &ro); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range ro.Spec.Template.Spec.Containers {
		for _, v := range c.VolumeMounts {
			if strings.Contains(v.SubPath, ".claude") || strings.HasPrefix(v.MountPath, "/space/.claude") {
				n++
				if !v.ReadOnly || v.SubPath != ccUID+"/.claude" {
					t.Errorf("montage .claude : %+v (readOnly et %s/.claude attendus)", v, ccUID)
				}
			} else if v.ReadOnly {
				t.Errorf("seul .claude est en lecture seule : %+v", v)
			}
		}
	}
	if n != 1 || len(subs) != 2 {
		t.Errorf("un seul montage .claude attendu (vu %d, %d montages)", n, len(subs))
	}
}
