package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// LOT-1.1 (#316) — isolation du stockage : deux identités sur le MÊME PVC / volume. Chaque objet du launcher (projet, compagnon) ne monte QUE le sous-chemin
// de son identité ; `.claude` n'est jamais monté chez une autre identité ni dans un compagnon. Contrat v8 §3, §4, §5.1, §9.
// Les montages du compagnon sont ROUGES tant que le sous-chemin reste « PROJETS » (sans l'identité).

const (
	iso316A = "github-501"
	iso316B = "github-502"
)

func iso316K8s(uid string) Engine {
	return Engine{BackendConf{Name: "k", Type: "k8s", Namespace: "ns", PVC: "claude-projets", user: true, uid: uid}}
}

func iso316Docker(uid, typ string) Engine {
	return Engine{BackendConf{Name: "d", Type: typ, Volume: "vol", user: true, uid: uid}}
}

// iso316SubPaths : sous-chemins (subPath) de tous les montages du conteneur d'un StatefulSet k8s, par chemin de montage.
func iso316SubPaths(t *testing.T, manifest []byte) map[string]string {
	t.Helper()
	var m struct {
		Spec struct {
			Template struct {
				Spec struct {
					Containers []struct {
						VolumeMounts []struct{ MountPath, SubPath string } `json:"volumeMounts"`
					} `json:"containers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, c := range m.Spec.Template.Spec.Containers {
		for _, v := range c.VolumeMounts {
			out[v.MountPath] = v.SubPath
		}
	}
	if len(out) == 0 {
		t.Fatal("aucun montage dans le manifeste")
	}
	return out
}

func TestIsolation316ProjetK8sMonteSeulementSonIdentite(t *testing.T) {
	for _, id := range []string{iso316A, iso316B} {
		other := iso316A
		if id == iso316A {
			other = iso316B
		}
		m, err := iso316K8s(id).userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
		if err != nil {
			t.Fatal(err)
		}
		subs := iso316SubPaths(t, m)
		if got := subs["/space/PROJETS/cat/proj"]; got != id+"/PROJETS/cat/proj" {
			t.Errorf("%s : projet monté en %q (attendu %s/PROJETS/cat/proj)", id, got, id)
		}
		if got := subs["/space/.claude"]; got != id+"/.claude" {
			t.Errorf("%s : .claude monté en %q (attendu %s/.claude)", id, got, id)
		}
		for mp, sp := range subs {
			if !strings.HasPrefix(sp, id+"/") {
				t.Errorf("%s : montage %s hors du dossier de l'identité (subPath %q)", id, mp, sp)
			}
			if strings.Contains(sp, other) || strings.Contains(sp, "..") {
				t.Errorf("%s : montage %s atteint une autre identité (subPath %q)", id, mp, sp)
			}
		}
	}
}

// iso316Mounts : valeurs des montages d'un argv « create » docker/podman.
func iso316Mounts(args []string) []string {
	var out []string
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, "--mount="); ok {
			out = append(out, v)
		} else if a == "--mount" && i+1 < len(args) {
			out = append(out, args[i+1])
		}
	}
	return out
}

func TestIsolation316ProjetDockerPodmanMonteSeulementSonIdentite(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		key := map[string]string{"docker": "volume-subpath=", "podman": "subpath="}[typ]
		for _, id := range []string{iso316A, iso316B} {
			args, err := iso316Docker(id, typ).userRunArgs("cl-x", "/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
			if err != nil {
				t.Fatal(err)
			}
			ms := iso316Mounts(args)
			if len(ms) == 0 {
				t.Fatalf("%s %s : aucun --mount", typ, id)
			}
			joined := strings.Join(ms, " ")
			for _, want := range []string{key + id + "/PROJETS/cat/proj", key + id + "/.claude"} {
				if !strings.Contains(joined, want) {
					t.Errorf("%s %s : montage « %s » absent : %v", typ, id, want, ms)
				}
			}
			for _, m := range ms {
				if !strings.Contains(m, key+id+"/") {
					t.Errorf("%s %s : montage sans sous-chemin d'identité (volume entier ou racine) : %s", typ, id, m)
				}
			}
		}
	}
}

func TestIsolation316CompagnonK8sNeMonteQueProjetsDeSonIdentite(t *testing.T) {
	var seen []string
	for _, id := range []string{iso316A, iso316B} {
		m, err := iso316K8s(id).companionK8sManifest("debian:12")
		if err != nil {
			t.Fatal(err)
		}
		subs := iso316SubPaths(t, m)
		// v8.2.1 (#416, P1) : PROJETS et <identité>/.claude (lecture seule), jamais autre chose
		if len(subs) != 2 {
			t.Errorf("%s : le compagnon monte %d chemins (deux attendus : PROJETS et .claude) : %v", id, len(subs), subs)
		}
		for mp, sp := range subs {
			want := map[string]string{"/space/PROJETS": id + "/PROJETS", "/space/.claude": id + "/.claude"}[mp]
			if sp != want || want == "" {
				t.Errorf("%s : compagnon monté en subPath %q sur %s (attendu %q)", id, sp, mp, want)
			}
			if mp == "/space/PROJETS" {
				seen = append(seen, sp)
			}
		}
	}
	if len(seen) == 2 && seen[0] == seen[1] {
		t.Errorf("deux identités, même sous-chemin de compagnon : %v", seen)
	}
}

func TestIsolation316CompagnonDockerPodmanNeMonteQueProjetsDeSonIdentite(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		key := map[string]string{"docker": "volume-subpath=", "podman": "subpath="}[typ]
		for _, id := range []string{iso316A, iso316B} {
			argv, err := iso316Docker(id, typ).companionRunArgv("debian:12")
			if err != nil {
				t.Fatal(err)
			}
			ms := iso316Mounts(argv)
			if len(ms) != 2 { // v8.2.1 (#416) : PROJETS + .claude en lecture seule
				t.Fatalf("%s %s : %d montages (deux attendus) : %v", typ, id, len(ms), ms)
			}
			if !strings.Contains(ms[0], key+id+"/PROJETS") || strings.Contains(ms[0], ".claude") {
				t.Errorf("%s %s : montage du compagnon %q (attendu sous-chemin %s/PROJETS)", typ, id, ms[0], id)
			}
			if !strings.Contains(ms[1], key+id+"/.claude") || !strings.HasSuffix(ms[1], ",readonly") {
				t.Errorf("%s %s : montage .claude %q (attendu %s/.claude en lecture seule)", typ, id, ms[1], id)
			}
			if strings.HasSuffix(ms[0], key+"PROJETS") {
				t.Errorf("%s %s : sous-chemin sans identité : %s", typ, id, ms[0])
			}
		}
	}
}

// Le dossier d'une autre identité ne se désigne pas par un nom de catégorie ou de projet : les segments sont simples.
func TestIsolation316CategorieOuProjetNeSortentJamaisDeLIdentite(t *testing.T) {
	e := iso316K8s(iso316A)
	for _, proj := range []string{"/space/PROJETS/../github-502/PROJETS/x", "/space/PROJETS/cat/../../github-502/PROJETS/x", "/space/PROJETS/github-502/PROJETS/x/y", "/space/PROJETS/cat//proj"} {
		if _, err := e.userManifest(proj, EnvSpec{Image: "debian:12"}); err == nil {
			t.Errorf("chemin %q accepté", proj)
		}
	}
}
