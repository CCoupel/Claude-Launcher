package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// LOT-2.1 (#371) — définition du compagnon : nom, étiquettes, manifeste k8s, argv docker/podman (avec et sans sous-chemin),
// empreinte de définition, version de schéma. Contrat : contracts/user-backends.md §4 bis « Objet ».

func TestCompanionNomLisibleEtDisjointDesProjets(t *testing.T) {
	h := sha256.Sum256([]byte(ccUID))
	h8 := fmt.Sprintf("%x", h[:4])
	if got, want := CompanionObjName(ccUID, "maison"), "cl-"+h8+"--files-maison"; got != want {
		t.Fatalf("nom du compagnon = %q, attendu %q (utilisateur et backend lisibles)", got, want)
	}
	// aucun projet ne peut produire « cl-<h8>--… » : catégories et projets pièges, y compris « files » / le nom du backend
	for _, cat := range []string{"files", "-files", "--files", "projets", "a", "-"} {
		for _, proj := range []string{"files", "maison", "-maison", "x"} {
			for _, b := range []string{"maison", "files", "x"} {
				if UserObjName(ccUID, cat, proj) == CompanionObjName(ccUID, b) {
					t.Errorf("collision entre le projet %s/%s et le compagnon du backend %s", cat, proj, b)
				}
			}
		}
	}
	// un nom brut ne finit jamais par « -<6 hex> » (forme réservée aux noms réduits) : « x-abcdef » est réduit, donc distinct du réduit d'un autre nom
	if a, b := CompanionObjName(ccUID, "x-abcdef"), CompanionObjName(ccUID, "x"); a == b || a == "cl-"+fmt.Sprintf("%x", h[:4])+"--files-x-abcdef" {
		t.Errorf("nom brut ambigu : %q %q", a, b)
	}
	// noms de backend longs, majuscules, caractères spéciaux : DNS-1123, ≤ 63 avec « -0 », distincts entre eux
	seen := map[string]string{}
	for _, b := range []string{"Mon_K8s", "mon-k8s", "mon.k8s", strings.Repeat("a", 60), strings.Repeat("a", 61), "é-backend", "maison"} {
		n := CompanionObjName(ccUID, b)
		if !userCtrRE.MatchString(n) || len(n)+2 > 63 || strings.HasSuffix(n, "-") {
			t.Errorf("nom %q (backend %q) invalide : label DNS ≤ 63 attendu", n, b)
		}
		if o, dup := seen[n]; dup {
			t.Errorf("backends %q et %q : même nom %q", o, b, n)
		}
		seen[n] = b
	}
	if CompanionObjName(ccUID, "maison") != CompanionObjName(ccUID, "maison") || CompanionObjName(ccUID, "Mon_K8s") != CompanionObjName(ccUID, "Mon_K8s") {
		t.Error("nom stable attendu")
	}
}

func TestCompanionIsCompanionObject(t *testing.T) {
	if !IsCompanionObject("cl-12345678-files", map[string]string{"cl.companion": "files"}) {
		t.Error("l'objet étiqueté cl.companion=files est un compagnon")
	}
	if IsCompanionObject("cl-12345678-a-b", map[string]string{"cl.launcher": "ng2", "cl.user": ccUID}) {
		t.Error("un projet n'est pas un compagnon")
	}
}

func joined(a []string) string { return strings.Join(a, " ") }

// ccHead : l'argv sans le script de démarrage (qui contient légitimement « mkdir -p », etc.) : jusqu'à l'image incluse.
func ccHead(argv []string, image string) string {
	for i, a := range argv {
		if a == image {
			return strings.Join(argv[:i+1], " ")
		}
	}
	return strings.Join(argv, " ")
}

func TestCompanionArgvDockerSousChemin(t *testing.T) {
	e := ccEngine(t)
	argv := e.companionRunArgv("debian:12", true)
	s := ccHead(argv, "debian:12")
	for _, want := range []string{
		"--name " + CompanionObjName(ccUID, e.B.Name),
		"--restart unless-stopped",
		"cl.companion=files", "cl.user=" + ccUID, "cl.backend=" + e.B.Name,
		"cl.companion.def=",
		"volume-subpath=PROJETS", "dst=/space/PROJETS",
		"debian:12",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("l'argv du compagnon manque %q :\n%s", want, s)
		}
	}
	for _, bad := range []string{
		"cl.launcher=ng2",  // jamais vu comme un projet
		"-p ", "--publish", // aucun port publié
		"--network none", "--net none", // le réseau sert à installer les outils standard
		"--privileged", "--cap-add=ALL",
		"/space/.claude", "dst=/space ", ":/space ", // jamais .claude : seul /space/PROJETS est monté
	} {
		if strings.Contains(s, bad) {
			t.Errorf("l'argv du compagnon ne doit pas contenir %q :\n%s", bad, s)
		}
	}
	if !strings.Contains(s, "--cap-drop=ALL") && !strings.Contains(s, "--cap-drop ALL") {
		t.Errorf("capacités et options de sécurité des projets attendues (cap-drop ALL) :\n%s", s)
	}
}

func TestCompanionArgvRepliMoteurAncien(t *testing.T) {
	e := ccEngine(t)
	s := ccHead(e.companionRunArgv("debian:12", false), "debian:12")
	if strings.Contains(s, "volume-subpath") {
		t.Errorf("repli : aucun sous-chemin de volume attendu :\n%s", s)
	}
	if !strings.Contains(s, "dst=/space") && !strings.Contains(s, ":/space") {
		t.Errorf("repli : le volume entier est monté sur /space :\n%s", s)
	}
	for _, bad := range []string{"cl.launcher=ng2", "-p ", "--publish", "--privileged"} {
		if strings.Contains(s, bad) {
			t.Errorf("repli : %q interdit :\n%s", bad, s)
		}
	}
}

func TestCompanionManifestK8s(t *testing.T) {
	s15Setup(t)
	sp := s15Space(t, ccUID, "backends:\n  k:\n    type: k8s\n    kubeconfig: true\n    namespace: ns-a\n    pvc: pvc-a\n")
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Skipf("backend k8s de test indisponible : %v", err)
	}
	e := Engine{bs[0]}
	raw, err := e.companionK8sManifest("debian:12")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("manifeste non JSON : %v", err)
	}
	txt := string(raw)
	if m["kind"] != "StatefulSet" {
		t.Errorf("kind = %v, StatefulSet attendu", m["kind"])
	}
	for _, want := range []string{
		`"name":"` + CompanionObjName(ccUID, e.B.Name) + `"`,
		`"cl.companion":"files"`, `"cl.user":"` + ccUID + `"`, `"cl.backend":"k"`, `"cl.companion.def":`,
		`"subPath":"PROJETS"`, `"mountPath":"/space/PROJETS"`,
		`"runAsUser":0`, `"automountServiceAccountToken":false`,
		`"replicas":1`, `"privileged":false`,
		`"cpu":"10m"`, `"memory":"32Mi"`, `"cpu":"500m"`, `"memory":"512Mi"`,
	} {
		if !strings.Contains(strings.ReplaceAll(txt, " ", ""), want) {
			t.Errorf("manifeste k8s : %q attendu", want)
		}
	}
	for _, bad := range []string{`"cl.launcher"`, `"kind":"Service"`, `"containerPort"`, `.claude`, `"hostPort"`, `"privileged":true`} {
		if strings.Contains(strings.ReplaceAll(txt, " ", ""), bad) {
			t.Errorf("manifeste k8s : %q interdit", bad)
		}
	}
	if !strings.Contains(txt, "ALL") {
		t.Error("capacités : drop ALL attendu (comme les projets)")
	}
}

func TestCompanionDefEmpreinte(t *testing.T) {
	e := ccEngine(t)
	d := e.companionDef("debian:12", true)
	if d != e.companionDef("debian:12", true) {
		t.Error("l'empreinte doit être déterministe")
	}
	if d == e.companionDef("debian:13", true) {
		t.Error("une autre image change la définition")
	}
	if d == e.companionDef("debian:12", false) {
		t.Error("le mode de montage (sous-chemin / repli) est dans la définition : un moteur mis à jour repasse en sous-chemin à la recréation")
	}
	n, ok := companionDefSchema(d)
	if !ok || n != CompanionSchema {
		t.Errorf("version de schéma = %d (%v), attendu %d", n, ok, CompanionSchema)
	}
	if _, ok := companionDefSchema("n'importe quoi"); ok {
		t.Error("une définition illisible n'a pas de schéma")
	}
	if n, ok := companionDefSchema(fmt.Sprintf("%d.abcdef", CompanionSchema+1)); !ok || n != CompanionSchema+1 {
		t.Errorf("schéma plus récent : %d %v", n, ok)
	}
}

// Un nouveau projet ne change JAMAIS la définition (le compagnon monte PROJETS/ entier) : aucune dépendance à la liste des projets.
func TestCompanionDefIndependanteDesProjets(t *testing.T) {
	e := ccEngine(t)
	before := e.companionDef("debian:12", true)
	argvBefore := joined(e.companionRunArgv("debian:12", true))
	d := ccFake(t)
	ccPut(t, d, ccHost(e), UserObjName(ccUID, "perso", "nouveau"), "running", "cl.launcher=ng2,cl.user="+ccUID+",cl.category=perso,cl.project=nouveau,cl.backend="+e.B.Name)
	if after := e.companionDef("debian:12", true); after != before {
		t.Errorf("la définition change avec la liste des projets : %q → %q", before, after)
	}
	if joined(e.companionRunArgv("debian:12", true)) != argvBefore {
		t.Error("l'argv change avec la liste des projets : un montage par projet est interdit")
	}
}

// Test d'empreinte (P1) : le script de démarrage des projets n'est PAS modifié (cl.boot inchangé → aucune question de mise à niveau
// sur les projets existants) et le compagnon inclut UserToolsEssential À L'OCTET PRÈS.
func TestUserBootstrapScriptEmpreinteInchangee(t *testing.T) {
	want := map[[2]int]string{
		{1000, 1000}: "6b9f7f6ede1ac7073b4519359c49c051d14a41280c70a82a3381ce0f55745360",
		{4242, 4343}: "a69c030687909454d84da7ad74d38f268842aed50b4e4c51a4f8cda4fa48444b",
	}
	for k, w := range want {
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(UserBootstrapScript(k[0], k[1])))); got != w {
			t.Errorf("UserBootstrapScript(%d,%d) modifié (empreinte %s) : cl.boot changerait, des questions de mise à niveau seraient posées aux projets existants", k[0], k[1], got)
		}
	}
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(UserToolsEssential))); got != "37aedbfb0ddcdb7117ef629e3bcf2c1cce2518270e6d1b0af97691fe2aeaf40e" {
		t.Errorf("UserToolsEssential modifié (empreinte %s) : le compagnon et les projets doivent partager le même code", got)
	}
}

func TestCompanionScriptInclutOutilsStandardAIdentique(t *testing.T) {
	if !strings.Contains(companionScript, UserToolsEssential) {
		t.Error("companionScript doit inclure UserToolsEssential à l'octet près (même code que l'étape 4 des projets)")
	}
	for _, want := range []string{"setpriv", "tools-missing", "sleep"} {
		if !strings.Contains(companionScript, want) {
			t.Errorf("companionScript : %q attendu (vérification setpriv, marqueurs, pid 1 sleep sous l'uid du backend)", want)
		}
	}
	// rien d'autre de l'étape 4 : ni sudoers/NOPASSWD, ni gh auth, ni passwd, ni phase env, ni paquets/setup de l'utilisateur, ni session
	for _, bad := range []string{"NOPASSWD", "sudoers", "gh auth", "passwd", "CL_START_MODE", "on_start", "/etc/cl-files-only"} {
		if strings.Contains(companionScript, bad) && !strings.Contains(UserToolsEssential, bad) {
			t.Errorf("companionScript ne doit pas contenir %q (hors UserToolsEssential)", bad)
		}
	}
}
