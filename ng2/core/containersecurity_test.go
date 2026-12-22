package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// secTestDir : dossier de config isolé, cache vidé, relecture à chaque appel.
func secTestDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	t.Setenv("CL_CONFIG_DIR", d)
	old := secStatEvery
	secStatEvery = 0
	ResetContainerSecurityForTest()
	t.Cleanup(func() { secStatEvery = old; ResetContainerSecurityForTest() })
	return d
}

func TestSecValidate(t *testing.T) {
	ok := []SecProfile{
		SecBase(),
		{Caps: []string{"FSETID", "KILL", "MKNOD", "NET_ADMIN", "NET_BIND_SERVICE", "NET_RAW", "SETFCAP", "SETPCAP", "SYS_ADMIN", "SYS_CHROOT"}, Seccomp: SecUnconfined, AppArmor: SecUnconfined},
	}
	for _, p := range ok {
		if err := p.Validate(); err != nil {
			t.Errorf("%v : %v", p, err)
		}
	}
	bad := map[string]SecProfile{
		"SYS_PTRACE":  {Caps: []string{"SYS_PTRACE"}},
		"ALL":         {Caps: []string{"ALL"}},
		"minuscules":  {Caps: []string{"kill"}},
		"CAP_":        {Caps: []string{"CAP_KILL"}},
		"doublon":     {Caps: []string{"KILL", "KILL"}},
		"seccomp":     {Seccomp: "Localhost/x"},
		"apparmor":    {AppArmor: "runtime/default"},
		"seccomp bad": {Seccomp: "unconfined"},
	}
	for n, p := range bad {
		if err := p.Validate(); err == nil || SecErrCode(err) != SecErrInvalid {
			t.Errorf("%s : refus attendu, %v", n, err)
		}
	}
	if _, err := DecodeSecProfile([]byte(`{"caps":[],"privileged":true}`)); err == nil || !strings.Contains(err.Error(), "privileged") {
		t.Errorf("clé inconnue : %v", err)
	}
	if _, err := DecodeSecProfile([]byte(`{"caps":["add"]}`)); err == nil {
		t.Error("add refusé")
	}
}

func TestSecCanonicalFingerprintPSA(t *testing.T) {
	b := SecBase()
	if got := b.Canonical(); got != "caps=;seccomp=RuntimeDefault;apparmor=RuntimeDefault" {
		t.Fatalf("base : %q", got)
	}
	a := SecProfile{Caps: []string{"SYS_CHROOT", "KILL"}}
	c := SecProfile{Caps: []string{"KILL", "SYS_CHROOT"}, Seccomp: SecRuntimeDefault, AppArmor: SecRuntimeDefault}
	if a.Fingerprint() != c.Fingerprint() || len(a.Fingerprint()) != 12 {
		t.Fatalf("empreinte instable : %s %s", a.Fingerprint(), c.Fingerprint())
	}
	if a.PSA() != PSABaseline {
		t.Error("SYS_CHROOT + KILL : baseline")
	}
	for _, x := range []SecProfile{{Caps: []string{"SYS_ADMIN"}}, {Caps: []string{"NET_ADMIN"}}, {Caps: []string{"NET_RAW"}}, {Seccomp: SecUnconfined}, {AppArmor: SecUnconfined}} {
		if x.PSA() != PSAPrivileged {
			t.Errorf("%v : privileged attendu", x)
		}
	}
	for _, cp := range []string{"SYS_CHROOT", "SETFCAP", "MKNOD", "FSETID", "KILL", "NET_BIND_SERVICE", "SETPCAP"} {
		if (SecProfile{Caps: []string{cp}}).PSA() != PSABaseline {
			t.Errorf("%s : baseline attendu", cp)
		}
	}
	pr := SecPresets()
	if pr[1].ID != "buildah" || pr[1].PSA != PSAPrivileged || len(pr[1].Profile.Caps) != 8 {
		t.Fatalf("préréglage buildah : %+v", pr[1])
	}
	// buildah + base ⊇ jeu par défaut des RUN de buildah
	all := map[string]bool{}
	for _, x := range pr[1].Profile.AllCaps() {
		all[x] = true
	}
	for _, need := range []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "NET_BIND_SERVICE", "SETFCAP", "SETGID", "SETPCAP", "SETUID", "SYS_CHROOT", "SYS_ADMIN", "MKNOD"} {
		if !all[need] {
			t.Errorf("buildah sans %s", need)
		}
	}
	if len(pr[1].Profile.AllCaps()) != 13 || SecPresetID(pr[1].Profile) != "buildah" || SecPresetID(b) != "base" || SecPresetID(a) != "custom" {
		t.Error("préréglages reconnus par égalité")
	}
}

func TestSecUnion(t *testing.T) {
	d := SecProfile{Caps: []string{"SYS_CHROOT"}}
	o := SecProfile{Caps: []string{"SYS_ADMIN", "SYS_CHROOT"}, Seccomp: SecUnconfined}
	u := SecUnion(d, o)
	if u.Canonical() != "caps=SYS_ADMIN,SYS_CHROOT;seccomp=Unconfined;apparmor=RuntimeDefault" {
		t.Fatalf("union : %s", u.Canonical())
	}
	u2 := SecUnion(SecProfile{AppArmor: SecUnconfined}, SecBase())
	if u2.AppArmor != SecUnconfined || u2.Seccomp != SecRuntimeDefault {
		t.Fatalf("Unconfined d'un seul côté : %+v", u2)
	}
}

func TestSecStoreAbsentIsBase(t *testing.T) {
	secTestDir(t)
	if p := EffectiveSecurity("github-1"); !p.IsBase() {
		t.Fatalf("absent : base attendue, %v", p)
	}
	if st := LoadContainerSecurity(); st.Err != nil || st.Rev != 0 {
		t.Fatalf("état : %+v", st)
	}
}

func TestSecStoreWriteAndResolve(t *testing.T) {
	d := secTestDir(t)
	def := SecProfile{Caps: []string{"SYS_CHROOT"}}
	w, err := SetContainerSecurityDefault(def, 0, "local-admin")
	if err != nil || !w.Changed || w.Rev != 1 {
		t.Fatalf("défaut : %+v %v", w, err)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(filepath.Join(d, secFileName)); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("droits : %v %v", st, err)
		}
	}
	// rev périmé
	if _, err := SetContainerSecurityDefault(SecBase(), 0, "x"); SecErrCode(err) != SecErrConflict {
		t.Fatalf("conflit attendu : %v", err)
	}
	// sans changement : rien d'écrit
	if w, err := SetContainerSecurityDefault(def, 1, "x"); err != nil || w.Changed || w.Rev != 1 {
		t.Fatalf("sans changement : %+v %v", w, err)
	}
	// surcharge
	ov := SecProfile{Caps: []string{"SYS_ADMIN", "SYS_CHROOT"}, Seccomp: SecUnconfined}
	w, err = SetContainerSecurityIdentity("github-583201", &ov, 1, "github-1001")
	if err != nil || !w.Changed || w.Rev != 2 || w.From != "default" {
		t.Fatalf("surcharge : %+v %v", w, err)
	}
	if _, err := os.Stat(filepath.Join(d, secFileName+".bak")); err != nil {
		t.Fatalf(".bak : %v", err)
	}
	e := EffectiveSecurity("github-583201")
	if e.Canonical() != "caps=SYS_ADMIN,SYS_CHROOT;seccomp=Unconfined;apparmor=RuntimeDefault" {
		t.Fatalf("effectif : %s", e.Canonical())
	}
	if o := EffectiveSecurity("github-9"); o.Canonical() != def.Canonical() {
		t.Fatalf("autre compte = défaut : %s", o.Canonical())
	}
	// le défaut baisse : la surcharge redondante est gardée telle que posée
	if _, err := SetContainerSecurityDefault(SecBase(), 2, "x"); err != nil {
		t.Fatal(err)
	}
	if e := EffectiveSecurity("github-583201"); len(e.Caps) != 2 {
		t.Fatalf("surcharge redondante gardée : %v", e)
	}
	// surcharge vide ≡ null : entrée retirée
	w, err = SetContainerSecurityIdentity("github-583201", &SecProfile{}, 3, "x")
	if err != nil || !w.Changed || w.To != "default" {
		t.Fatalf("retrait : %+v %v", w, err)
	}
	if st := LoadContainerSecurity(); len(st.Identities) != 0 {
		t.Fatalf("entrée retirée : %v", st.Identities)
	}
	if w, err := SetContainerSecurityIdentity("github-583201", nil, 4, "x"); err != nil || w.Changed {
		t.Fatalf("null sur absent : %+v %v", w, err)
	}
	if _, err := SetContainerSecurityIdentity("../x", nil, 4, "x"); SecErrCode(err) != SecErrInvalid {
		t.Fatalf("identité invalide : %v", err)
	}
}

func TestSecStoreUnreadableFailsClosed(t *testing.T) {
	d := secTestDir(t)
	p := filepath.Join(d, secFileName)
	good := `{"version":1,"rev":1,"default":{"caps":["SYS_ADMIN"],"seccomp":"Unconfined","apparmor":"Unconfined"},"identities":{}}`
	cases := map[string]string{
		"json":    `{`,
		"version": `{"version":2,"rev":1,"default":{"caps":[]}}`,
		"liste":   `{"version":1,"rev":1,"default":{"caps":["SYS_PTRACE"]}}`,
		"clé":     `{"version":1,"rev":1,"default":{"caps":[],"privileged":true}}`,
		"racine":  `{"version":1,"rev":1,"extra":1}`,
		"id":      `{"version":1,"rev":1,"identities":{"x":{"caps":[]}}}`,
	}
	for n, c := range cases {
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
		ResetContainerSecurityForTest()
		if st := LoadContainerSecurity(); st.Err == nil || !EffectiveSecurity("github-1").IsBase() {
			t.Errorf("%s : échec fermé attendu", n)
		}
		if _, err := SetContainerSecurityDefault(SecBase(), 1, "x"); SecErrCode(err) != SecErrStore {
			t.Errorf("%s : écriture refusée code store : %v", n, err)
		}
	}
	if runtime.GOOS != "windows" {
		_ = os.WriteFile(p, []byte(good), 0o644)
		_ = os.Chmod(p, 0o644)
		ResetContainerSecurityForTest()
		if st := LoadContainerSecurity(); st.Err == nil {
			t.Error("droits 0644 : illisible")
		}
		_ = os.Remove(p)
		real := filepath.Join(d, "real.json")
		_ = os.WriteFile(real, []byte(good), 0o600)
		if os.Symlink(real, p) == nil {
			ResetContainerSecurityForTest()
			if st := LoadContainerSecurity(); st.Err == nil {
				t.Error("lien symbolique : illisible")
			}
			_ = os.Remove(p)
		}
	}
	_ = os.WriteFile(p, []byte(good), 0o600)
	ResetContainerSecurityForTest()
	if e := EffectiveSecurity("github-1"); e.Seccomp != SecUnconfined || len(e.Caps) != 1 {
		t.Fatalf("fichier valide : %v", e)
	}
}
