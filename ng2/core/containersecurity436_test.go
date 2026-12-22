package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// #436 (v8.2.4) — droits des conteneurs de projets (contracts/container-security.md). Écrits depuis le contrat, avant le code.
//
// BOÎTE NOIRE : le profil est posé par le fichier <config>/container-security.json (§3), lu par Identity.LoadBackends (§4), et observé par les constructeurs
// EXISTANTS (Engine.k8sManifest, Engine.runArgs, checkCreateArgs, ExplainApplyError). Aucun nom nouveau n'est requis ici — sauf dans
// containersecurity436_apply_test.go (voir son en-tête).
//
// Instantanés « profil base = v8.2.3 » (CS4) : testdata/cs436_base_k8s.golden.json et testdata/cs436_base_docker.golden.json ont été produits PAR LE CODE v8.2.3
// (avant #436). La comparaison retire seulement l'annotation / le label cl.sec et l'horodatage cl.created.

var csBase = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETUID", "SETGID"}
var csBuildah = []string{"FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "SETFCAP", "SETPCAP", "SYS_ADMIN", "SYS_CHROOT"}

type csProfile struct {
	Caps     []string `json:"caps"`
	Seccomp  string   `json:"seccomp"`
	Apparmor string   `json:"apparmor"`
}

func csP(caps []string, sec, aa string) csProfile {
	if caps == nil {
		caps = []string{}
	}
	return csProfile{caps, sec, aa}
}

var (
	csBaseP    = csP(nil, "RuntimeDefault", "RuntimeDefault")
	csBuildahP = csP(csBuildah, "Unconfined", "Unconfined")
)

// csFile : contenu de container-security.json (version 1) — défaut + surcharges par identité.
func csFile(def csProfile, ids map[string]csProfile) []byte {
	m := map[string]any{"version": 1, "rev": 1, "default": def}
	if ids != nil {
		m["identities"] = ids
	}
	b, _ := json.Marshal(m)
	return b
}

// csWrite : écrit le fichier dans le dossier de configuration du test (0600) ; à appeler APRÈS s15Setup et AVANT LoadBackends.
func csWrite(t *testing.T, content []byte, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(Ng2ConfigDir(), "container-security.json")
	if err := os.WriteFile(p, content, mode); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(p, mode)
	return p
}

// csK8s / csDocker : backend d'utilisateur (github-9) chargé APRÈS la pose du fichier (nil = fichier absent).
func csK8s(t *testing.T, file []byte) BackendConf {
	t.Helper()
	s15Setup(t)
	if file != nil {
		csWrite(t, file, 0o600)
	}
	sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-cs436"))
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("backend k8s non chargé : %v", err)
	}
	return bs[0]
}

func csDocker(t *testing.T, typ string, file []byte) BackendConf {
	t.Helper()
	s15Setup(t)
	if file != nil {
		csWrite(t, file, 0o600)
	}
	sp := s15Space(t, e2UID, "backends:\n  d:\n    type: "+typ+"\n    host: tcp://93.184.216.34:2376\n    volume: vol\n")
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("backend %s non chargé : %v", typ, err)
	}
	return bs[0]
}

// csFinger : empreinte cl.sec du contrat (§2.3), recalculée ici indépendamment du code : SHA-256 de la forme canonique, 12 premiers hexadécimaux.
func csFinger(p csProfile) string {
	c := append([]string{}, p.Caps...)
	sort.Strings(c)
	h := sha256.Sum256([]byte("caps=" + strings.Join(c, ",") + ";seccomp=" + p.Seccomp + ";apparmor=" + p.Apparmor))
	return hex.EncodeToString(h[:])[:12]
}

// csKube : ce que le manifeste k8s pose pour le profil.
type csKube struct {
	Add      []string
	Seccomp  string
	AAField  string // securityContext.appArmorProfile.type
	AAAnnot  string // annotation du gabarit container.apparmor.security.beta.kubernetes.io/main
	Fp       []string
	Priv     bool
	AnyPrivT bool // « privileged: true » n'importe où
}

func csReadK8s(t *testing.T, m map[string]any) csKube {
	t.Helper()
	var k csKube
	spec := m["spec"].(map[string]any)
	tpl := spec["template"].(map[string]any)
	pod := tpl["spec"].(map[string]any)
	main := pod["containers"].([]any)[0].(map[string]any)
	sc := main["securityContext"].(map[string]any)
	for _, c := range sc["capabilities"].(map[string]any)["add"].([]any) {
		k.Add = append(k.Add, c.(string))
	}
	k.Seccomp, _ = sc["seccompProfile"].(map[string]any)["type"].(string)
	if aa, ok := sc["appArmorProfile"].(map[string]any); ok {
		k.AAField, _ = aa["type"].(string)
	}
	ann, _ := tpl["metadata"].(map[string]any)["annotations"].(map[string]any)
	k.AAAnnot, _ = ann["container.apparmor.security.beta.kubernetes.io/main"].(string)
	if v, ok := ann["cl.sec"].(string); ok {
		k.Fp = append(k.Fp, v)
	}
	if ann2, ok := m["metadata"].(map[string]any)["annotations"].(map[string]any); ok {
		if v, ok := ann2["cl.sec"].(string); ok {
			k.Fp = append(k.Fp, v)
		}
	}
	k.Priv, _ = sc["privileged"].(bool)
	walk(m, "", func(p string, v any) {
		if strings.HasSuffix(p, "privileged") && v == true {
			k.AnyPrivT = true
		}
	})
	return k
}

func csK8sManifest(t *testing.T, b BackendConf) map[string]any {
	t.Helper()
	m, err := e2Manifest(t, b, "docker.io/library/debian:12")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func csWant(extra []string) []string {
	c := append([]string{}, extra...)
	sort.Strings(c)
	return append(append([]string{}, csBase...), c...)
}

// ── Instantanés k8s ──────────────────────────────────────────────────────────

// CS4 : sans fichier, et avec un fichier à la base, le manifeste est celui de la v8.2.3 (instantané), cl.sec en plus (§5).
func TestCS436K8sBaseIdentiqueV823(t *testing.T) {
	for name, file := range map[string][]byte{"fichier absent": nil, "fichier à la base": csFile(csBaseP, nil)} {
		b := csK8s(t, file)
		m := csK8sManifest(t, b)
		k := csReadK8s(t, m)
		if !reflect.DeepEqual(k.Add, csBase) || k.Seccomp != "RuntimeDefault" || k.AAField != "" || k.AAAnnot != "" || k.AnyPrivT {
			t.Errorf("%s : base = %+v", name, k)
		}
		for _, fp := range k.Fp {
			if fp != csFinger(csBaseP) {
				t.Errorf("%s : cl.sec = %q, attendu %q", name, fp, csFinger(csBaseP))
			}
		}
		if len(k.Fp) != 2 {
			t.Errorf("%s : cl.sec attendu sur le StatefulSet ET sur le gabarit de pod (§5), trouvé %v", name, k.Fp)
		}
		csGoldenK8s(t, m)
	}
}

// Préréglage buildah par le défaut : 13 capacités (base + 8, ordre canonique), seccomp Unconfined, AppArmor Unconfined par le champ OU l'annotation (jamais les deux), jamais privileged.
func TestCS436K8sBuildah(t *testing.T) {
	b := csK8s(t, csFile(csBuildahP, nil))
	k := csReadK8s(t, csK8sManifest(t, b))
	if !reflect.DeepEqual(k.Add, csWant(csBuildah)) || len(k.Add) != 13 {
		t.Errorf("capacités = %v, attendu %v", k.Add, csWant(csBuildah))
	}
	if k.Seccomp != "Unconfined" || k.Priv || k.AnyPrivT {
		t.Errorf("seccomp=%q privileged=%v/%v", k.Seccomp, k.Priv, k.AnyPrivT)
	}
	field, annot := k.AAField == "Unconfined", strings.EqualFold(k.AAAnnot, "unconfined")
	if field == annot {
		t.Errorf("AppArmor : champ=%q annotation=%q — exactement l'un des deux (jamais les deux, §5)", k.AAField, k.AAAnnot)
	}
	for _, fp := range k.Fp {
		if fp != csFinger(csBuildahP) {
			t.Errorf("cl.sec = %q, attendu %q", fp, csFinger(csBuildahP))
		}
	}
}

// Seccomp seul à Unconfined : AppArmor non posé (champ ni annotation).
func TestCS436K8sSeccompSeul(t *testing.T) {
	b := csK8s(t, csFile(csP([]string{"SYS_CHROOT"}, "Unconfined", "RuntimeDefault"), nil))
	k := csReadK8s(t, csK8sManifest(t, b))
	if !reflect.DeepEqual(k.Add, csWant([]string{"SYS_CHROOT"})) || k.Seccomp != "Unconfined" || k.AAField != "" || k.AAAnnot != "" {
		t.Errorf("%+v", k)
	}
}

// ── Résolution par union (P3, §4) ───────────────────────────────────────────

func TestCS436ResolutionUnion(t *testing.T) {
	cases := []struct {
		name string
		def  csProfile
		over map[string]csProfile
		want csProfile
	}{
		{"défaut seul", csP([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault"), nil, csP([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault")},
		{"surcharge seule (défaut base)", csBaseP, map[string]csProfile{e2UID: csBuildahP}, csBuildahP},
		{"union des capacités (exemple du contrat)", csP([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault"),
			map[string]csProfile{e2UID: csP([]string{"SYS_ADMIN"}, "Unconfined", "RuntimeDefault")}, csP([]string{"SYS_ADMIN", "SYS_CHROOT"}, "Unconfined", "RuntimeDefault")},
		{"recouvrement : sans doublon", csP([]string{"KILL", "SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault"),
			map[string]csProfile{e2UID: csP([]string{"KILL", "MKNOD"}, "RuntimeDefault", "RuntimeDefault")}, csP([]string{"KILL", "MKNOD", "SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault")},
		{"seccomp Unconfined côté défaut seul", csP(nil, "Unconfined", "RuntimeDefault"),
			map[string]csProfile{e2UID: csP([]string{"MKNOD"}, "RuntimeDefault", "RuntimeDefault")}, csP([]string{"MKNOD"}, "Unconfined", "RuntimeDefault")},
		{"AppArmor Unconfined côté surcharge seule", csP([]string{"KILL"}, "RuntimeDefault", "RuntimeDefault"),
			map[string]csProfile{e2UID: csP(nil, "RuntimeDefault", "Unconfined")}, csP([]string{"KILL"}, "RuntimeDefault", "Unconfined")},
		{"surcharge d'un autre compte : sans effet", csP([]string{"KILL"}, "RuntimeDefault", "RuntimeDefault"),
			map[string]csProfile{"github-77": csBuildahP}, csP([]string{"KILL"}, "RuntimeDefault", "RuntimeDefault")},
		{"surcharge vide ≡ suit le défaut", csP([]string{"KILL"}, "RuntimeDefault", "RuntimeDefault"),
			map[string]csProfile{e2UID: csBaseP}, csP([]string{"KILL"}, "RuntimeDefault", "RuntimeDefault")},
		{"surcharge redondante gardée quand le défaut baisse (§4)", csBaseP,
			map[string]csProfile{e2UID: csP([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault")}, csP([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault")},
	}
	for _, c := range cases {
		file := csFile(c.def, c.over)
		k := csReadK8s(t, csK8sManifest(t, csK8s(t, file)))
		if !reflect.DeepEqual(k.Add, csWant(c.want.Caps)) || k.Seccomp != c.want.Seccomp || (c.want.Apparmor == "Unconfined") != (k.AAField == "Unconfined" || strings.EqualFold(k.AAAnnot, "unconfined")) {
			t.Errorf("%s (k8s) : capacités=%v seccomp=%q apparmor=%q/%q", c.name, k.Add, k.Seccomp, k.AAField, k.AAAnnot)
		}
		for _, fp := range k.Fp {
			if fp != csFinger(c.want) {
				t.Errorf("%s : cl.sec = %q, attendu %q (profil effectif)", c.name, fp, csFinger(c.want))
			}
		}
		a, err := e2Args(t, csDocker(t, "docker", file), "docker.io/library/debian:12")
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		if got := csCapAdds(a); !reflect.DeepEqual(got, csWant(c.want.Caps)) {
			t.Errorf("%s (docker) : --cap-add = %v, attendu %v", c.name, got, csWant(c.want.Caps))
		}
		if csHas(a, "--security-opt=seccomp=unconfined") != (c.want.Seccomp == "Unconfined") {
			t.Errorf("%s (docker) : seccomp unconfined = %v", c.name, csHas(a, "--security-opt=seccomp=unconfined"))
		}
		aa := csHas(a, "--security-opt=apparmor=unconfined")
		if aa != (c.want.Apparmor == "Unconfined") || aa != csHas(a, "--security-opt=label=disable") {
			t.Errorf("%s (docker) : apparmor=%v label=disable=%v (toujours ensemble, §6)", c.name, aa, csHas(a, "--security-opt=label=disable"))
		}
		if !csHas(a, "--label=cl.sec="+csFinger(c.want)) {
			t.Errorf("%s (docker) : label cl.sec=%s absent", c.name, csFinger(c.want))
		}
	}
}

// ── Échec fermé (CS3, §3) : fichier illisible → base pour TOUTES les identités, jamais plus de droits ──

func TestCS436FichierIllisibleEchecFerme(t *testing.T) {
	good := csFile(csBuildahP, map[string]csProfile{e2UID: csBuildahP})
	bad := map[string][]byte{
		"JSON invalide":               []byte(`{"version":1,"default":`),
		"version inconnue":            []byte(`{"version":2,"rev":1,"default":{"caps":["SYS_ADMIN"],"seccomp":"Unconfined","apparmor":"Unconfined"}}`),
		"capacité hors liste":         csFile(csP([]string{"SYS_PTRACE"}, "RuntimeDefault", "RuntimeDefault"), nil),
		"capacité en minuscules":      csFile(csP([]string{"sys_admin"}, "RuntimeDefault", "RuntimeDefault"), nil),
		"préfixe CAP_":                csFile(csP([]string{"CAP_SYS_ADMIN"}, "RuntimeDefault", "RuntimeDefault"), nil),
		"ALL":                         csFile(csP([]string{"ALL"}, "RuntimeDefault", "RuntimeDefault"), nil),
		"doublon":                     csFile(csP([]string{"KILL", "KILL"}, "RuntimeDefault", "RuntimeDefault"), nil),
		"seccomp Localhost":           csFile(csP(nil, "Localhost", "RuntimeDefault"), nil),
		"apparmor Localhost":          csFile(csP(nil, "RuntimeDefault", "localhost/profil"), nil),
		"clé inconnue privileged":     []byte(`{"version":1,"rev":1,"default":{"caps":["SYS_ADMIN"],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault","privileged":true}}`),
		"clé inconnue à la racine":    []byte(`{"version":1,"rev":1,"privileged":true,"default":{"caps":[],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault"}}`),
		"surcharge invalide":          csFile(csBuildahP, map[string]csProfile{e2UID: csP([]string{"SYS_MODULE"}, "RuntimeDefault", "RuntimeDefault")}),
		"surcharge d'un autre compte": csFile(csBuildahP, map[string]csProfile{"github-77": csP([]string{"ALL"}, "RuntimeDefault", "RuntimeDefault")}),
	}
	for name, content := range bad {
		k := csReadK8s(t, csK8sManifest(t, csK8s(t, content)))
		if !reflect.DeepEqual(k.Add, csBase) || k.Seccomp != "RuntimeDefault" || k.AAField != "" || k.AAAnnot != "" || k.AnyPrivT {
			t.Errorf("%s : k8s doit rester à la base (échec fermé) : %+v", name, k)
		}
		a, err := e2Args(t, csDocker(t, "docker", content), "docker.io/library/debian:12")
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		if got := csCapAdds(a); !reflect.DeepEqual(got, csBase) || csHas(a, "--security-opt=seccomp=unconfined") || csHas(a, "--security-opt=apparmor=unconfined") {
			t.Errorf("%s : docker doit rester à la base : %v", name, a)
		}
	}
	// droits plus larges que 0600
	s15Setup(t)
	csWrite(t, good, 0o644)
	sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-cs436"))
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("%v", err)
	}
	if k := csReadK8s(t, csK8sManifest(t, bs[0])); !reflect.DeepEqual(k.Add, csBase) {
		t.Errorf("fichier 0644 : base attendue, trouvé %v", k.Add)
	}
	// lien symbolique
	s15Setup(t)
	real := filepath.Join(t.TempDir(), "autre.json")
	if err := os.WriteFile(real, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(Ng2ConfigDir(), "container-security.json")); err != nil {
		if runtime.GOOS == "windows" { // création de lien symbolique soumise à privilège sous Windows
			t.Skip("lien symbolique non créable : " + err.Error())
		}
		t.Fatal(err)
	}
	sp = s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-cs436"))
	if bs, err = sp.LoadBackends(); err != nil || len(bs) == 0 {
		t.Fatalf("%v", err)
	}
	if k := csReadK8s(t, csK8sManifest(t, bs[0])); !reflect.DeepEqual(k.Add, csBase) {
		t.Errorf("lien symbolique : base attendue, trouvé %v", k.Add)
	}
	// contrôle : le même contenu valide, à 0600 régulier, est pris en compte (le test ne passe pas « par hasard »)
	if k := csReadK8s(t, csK8sManifest(t, csK8s(t, good))); len(k.Add) != 13 {
		t.Errorf("fichier valide non pris en compte : %v", k.Add)
	}
}

// Aucun profil ne vient de backends.json de l'utilisateur (CS2, §3) : « security » / « caps » refusés, jamais pris en compte.
func TestCS436BackendsJsonRefuseSecurity(t *testing.T) {
	for _, key := range []string{"security", "caps", "cap_add", "securityContext", "privileged", "seccomp", "apparmor"} {
		s15Setup(t)
		sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n    "+key+": [SYS_ADMIN]\n")
		s15Vault(t, sp, "k", s15Kubeconfig("CANARY-cs436"))
		bs, err := sp.LoadBackends()
		if err == nil && len(bs) > 0 {
			if k := csReadK8s(t, csK8sManifest(t, bs[0])); !reflect.DeepEqual(k.Add, csBase) || k.Seccomp != "RuntimeDefault" {
				t.Errorf("clé %q de backends.json prise en compte : %+v", key, k)
			}
		}
	}
}

// ── docker / podman : argv, checkCreateArgs (CS1, §6) ───────────────────────

func csCapAdds(args []string) []string {
	var out []string
	for i, a := range args {
		switch {
		case strings.HasPrefix(a, "--cap-add="):
			out = append(out, strings.TrimPrefix(a, "--cap-add="))
		case a == "--cap-add" && i+1 < len(args):
			out = append(out, args[i+1])
		}
	}
	return out
}

func csHas(args []string, a string) bool {
	for _, x := range args {
		if x == a {
			return true
		}
	}
	return false
}

func TestCS436DockerBaseIdentiqueV823(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		for name, file := range map[string][]byte{"fichier absent": nil, "fichier à la base": csFile(csBaseP, nil)} {
			args, err := e2Args(t, csDocker(t, typ, file), "docker.io/library/debian:12")
			if err != nil {
				t.Fatalf("%s %s : %v", typ, name, err)
			}
			if !csHas(args, "--label=cl.sec="+csFinger(csBaseP)) {
				t.Errorf("%s %s : label cl.sec=%s absent", typ, name, csFinger(csBaseP))
			}
			csGoldenDocker(t, typ, args)
			if err := checkCreateArgs(args); err != nil {
				t.Errorf("%s %s : argv de base refusé : %v", typ, name, err)
			}
		}
	}
}

func TestCS436DockerBuildah(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		args, err := e2Args(t, csDocker(t, typ, csFile(csBuildahP, nil)), "docker.io/library/debian:12")
		if err != nil {
			t.Fatalf("%s : %v", typ, err)
		}
		if got := csCapAdds(args); !reflect.DeepEqual(got, csWant(csBuildah)) || len(got) != 13 {
			t.Errorf("%s : --cap-add = %v, attendu %v (une option par capacité)", typ, got, csWant(csBuildah))
		}
		for _, w := range []string{"--cap-drop=ALL", "--security-opt=seccomp=unconfined", "--security-opt=apparmor=unconfined", "--security-opt=label=disable", "--label=cl.sec=" + csFinger(csBuildahP)} {
			if !csHas(args, w) {
				t.Errorf("%s : %s absent de %v", typ, w, args)
			}
		}
		if csHas(args, "--privileged") || strings.Contains(strings.Join(args, " "), "privileged") {
			t.Errorf("%s : privileged dans l'argv", typ)
		}
		// l'argv produit par le constructeur passe la défense en profondeur (T3, §6)
		if err := checkCreateArgs(args); err != nil {
			t.Errorf("%s : argv buildah refusé par checkCreateArgs : %v", typ, err)
		}
	}
}

func TestCS436CheckCreateArgsRefus(t *testing.T) {
	ok, err := e2Args(t, csDocker(t, "docker", nil), "docker.io/library/debian:12")
	if err != nil {
		t.Fatal(err)
	}
	// avant l'image : on insère l'option après « --cap-drop=ALL »
	with := func(extra ...string) []string {
		var out []string
		for _, a := range ok {
			out = append(out, a)
			if a == "--cap-drop=ALL" {
				out = append(out, extra...)
			}
		}
		return out
	}
	for _, c := range []struct {
		opts   []string
		accept bool
	}{
		// admis (liste blanche du §2 et trois valeurs de --security-opt)
		{[]string{"--cap-add=SYS_ADMIN"}, true}, {[]string{"--cap-add=SYS_CHROOT"}, true}, {[]string{"--cap-add=SETFCAP"}, true}, {[]string{"--cap-add=MKNOD"}, true},
		{[]string{"--cap-add=NET_ADMIN"}, true}, {[]string{"--cap-add=NET_RAW"}, true}, {[]string{"--cap-add=FSETID"}, true}, {[]string{"--cap-add=KILL"}, true},
		{[]string{"--cap-add=NET_BIND_SERVICE"}, true}, {[]string{"--cap-add=SETPCAP"}, true},
		{[]string{"--security-opt=seccomp=unconfined"}, true}, {[]string{"--security-opt=apparmor=unconfined"}, true}, {[]string{"--security-opt=label=disable"}, true},
		// refusés
		{[]string{"--cap-add=SYS_PTRACE"}, false}, {[]string{"--cap-add=ALL"}, false}, {[]string{"--cap-add=sys_admin"}, false}, {[]string{"--cap-add=CAP_SYS_ADMIN"}, false},
		{[]string{"--cap-add=SYS_MODULE"}, false}, {[]string{"--cap-add=SYS_ADMIN,SYS_PTRACE"}, false}, {[]string{"--cap-add", "ALL"}, false},
		{[]string{"--security-opt=seccomp=/x"}, false}, {[]string{"--security-opt=seccomp=/etc/passwd"}, false}, {[]string{"--security-opt=apparmor=localhost/x"}, false},
		{[]string{"--security-opt=systempaths=unconfined"}, false}, {[]string{"--security-opt=no-new-privileges"}, false}, {[]string{"--security-opt=label=type:spc_t"}, false},
		{[]string{"--security-opt", "seccomp=/x"}, false}, {[]string{"--privileged"}, false}, {[]string{"--privileged=true"}, false},
		{[]string{"--cap-add=SYS_ADMIN", "--privileged"}, false},
	} {
		err := checkCreateArgs(with(c.opts...))
		if c.accept && err != nil {
			t.Errorf("%v refusé : %v", c.opts, err)
		}
		if !c.accept && err == nil {
			t.Errorf("%v accepté (devrait être refusé)", c.opts)
		}
	}
}

// ── PSA (§7.4) : refus baseline rendu par kubectl apply, message nommé ──────

func TestCS436ExplainApplyErrorBaseline(t *testing.T) {
	stderr := `Error from server (Forbidden): error when creating "STDIN": statefulsets.apps "cl-ab12cd34-cat-proj" is forbidden: violates PodSecurity "baseline:latest": ` +
		`non-default capabilities (container "main" must not include "SYS_ADMIN" in securityContext.capabilities.add), unconfined seccomp profile (container "main" must not set securityContext.seccompProfile.type to "Unconfined")`
	err := ExplainApplyError(stderr)
	if err == nil {
		t.Fatal("refus baseline non expliqué (nil)")
	}
	m := err.Error()
	if !strings.Contains(m, "baseline") || !strings.Contains(m, "privileged") || !strings.Contains(m, "PodSecurity") {
		t.Errorf("le message doit nommer le profil du namespace (baseline), le niveau exigé (privileged) et PodSecurity : %q", m)
	}
	if strings.Contains(m, "exige baseline") {
		t.Errorf("refus baseline présenté comme le cas restricted : %q", m)
	}
}
