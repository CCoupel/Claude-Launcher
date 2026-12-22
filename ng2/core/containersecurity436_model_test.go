package core

import (
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// #436 — modèle, validation, forme canonique, empreinte, PSA, préréglages, union, stockage (contracts/container-security.md §2 à §4).
// Contre l'API de ng2/core/containersecurity.go (SecProfile, SecUnion, SetContainerSecurity*, LoadContainerSecurity, EffectiveSecurity, SecErrCode).

var csAllowed = []string{"FSETID", "KILL", "MKNOD", "NET_ADMIN", "NET_BIND_SERVICE", "NET_RAW", "SETFCAP", "SETPCAP", "SYS_ADMIN", "SYS_CHROOT"}

func sp(caps []string, sec, aa string) SecProfile {
	return SecProfile{Caps: caps, Seccomp: sec, AppArmor: aa}
}

func TestCS436ListeBlancheDixCapacites(t *testing.T) {
	if got := SecAllowedCaps(); !reflect.DeepEqual(got, csAllowed) {
		t.Errorf("liste blanche = %v, attendu les 10 du contrat §2 : %v", got, csAllowed)
	}
	if got := SecBaseCaps(); !reflect.DeepEqual(got, csBase) {
		t.Errorf("base = %v, attendu %v", got, csBase)
	}
	for _, c := range csAllowed {
		if err := sp([]string{c}, "RuntimeDefault", "RuntimeDefault").Validate(); err != nil {
			t.Errorf("%s refusée : %v", c, err)
		}
	}
	if err := sp(csAllowed, "Unconfined", "Unconfined").Validate(); err != nil {
		t.Errorf("les 10 ensemble refusées : %v", err)
	}
}

func TestCS436ValidationRefusNommes(t *testing.T) {
	for _, c := range []struct {
		name  string
		p     SecProfile
		field string
		cite  string
	}{
		{"hors liste", sp([]string{"SYS_PTRACE"}, "", ""), "caps", "SYS_PTRACE"},
		{"ALL", sp([]string{"ALL"}, "", ""), "caps", "ALL"},
		{"minuscules", sp([]string{"sys_admin"}, "", ""), "caps", "sys_admin"},
		{"préfixe CAP_", sp([]string{"CAP_SYS_ADMIN"}, "", ""), "caps", "CAP_SYS_ADMIN"},
		{"doublon", sp([]string{"KILL", "KILL"}, "", ""), "caps", "KILL"},
		{"capacité de la base redemandée", sp([]string{"CHOWN"}, "", ""), "caps", "CHOWN"},
		{"vide", sp([]string{""}, "", ""), "caps", ""},
		{"seccomp Localhost", sp(nil, "Localhost", ""), "seccomp", "Localhost"},
		{"seccomp chemin", sp(nil, "/etc/seccomp.json", ""), "seccomp", "seccomp"},
		{"seccomp minuscules", sp(nil, "unconfined", ""), "seccomp", "unconfined"},
		{"apparmor Localhost", sp(nil, "", "Localhost"), "apparmor", "Localhost"},
		{"apparmor profil nommé", sp(nil, "", "localhost/mon-profil"), "apparmor", "apparmor"},
	} {
		err := c.p.Validate()
		if err == nil {
			t.Errorf("%s : accepté", c.name)
			continue
		}
		if SecErrCode(err) != "invalid" {
			t.Errorf("%s : code %q, attendu invalid", c.name, SecErrCode(err))
		}
		if se, ok := err.(*SecError); ok && se.Field != c.field {
			t.Errorf("%s : champ %q, attendu %q", c.name, se.Field, c.field)
		}
		if !strings.Contains(err.Error(), c.cite) {
			t.Errorf("%s : le refus ne nomme pas la valeur %q : %q", c.name, c.cite, err.Error())
		}
	}
	// le refus d'une capacité liste les capacités admises (contrat §2)
	err := sp([]string{"SYS_PTRACE"}, "", "").Validate()
	if err == nil || !strings.Contains(err.Error(), "SYS_ADMIN") || !strings.Contains(err.Error(), "NET_BIND_SERVICE") {
		t.Errorf("le refus doit lister les capacités admises : %v", err)
	}
	// valeurs vides = défauts, admises
	if err := sp(nil, "", "").Validate(); err != nil {
		t.Errorf("profil vide refusé : %v", err)
	}
}

func TestCS436DecodeStrict(t *testing.T) {
	ok := `{"caps":["KILL"],"seccomp":"Unconfined","apparmor":"RuntimeDefault"}`
	if p, err := DecodeSecProfile([]byte(ok)); err != nil || !reflect.DeepEqual(p.Caps, []string{"KILL"}) || p.Seccomp != "Unconfined" {
		t.Errorf("profil valide : %+v %v", p, err)
	}
	for name, raw := range map[string]string{
		"privileged":        `{"caps":[],"seccomp":"RuntimeDefault","apparmor":"RuntimeDefault","privileged":true}`,
		"add":               `{"add":["SYS_ADMIN"]}`,
		"drop":              `{"caps":[],"drop":["ALL"]}`,
		"seLinuxOptions":    `{"caps":[],"seLinuxOptions":{"type":"spc_t"}}`,
		"JSON invalide":     `{"caps":`,
		"caps non liste":    `{"caps":"SYS_ADMIN"}`,
		"capacité inconnue": `{"caps":["SYS_MODULE"]}`,
	} {
		if _, err := DecodeSecProfile([]byte(raw)); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
}

func TestCS436FormeCanoniqueEtEmpreinte(t *testing.T) {
	if got := SecBase().Canonical(); got != "caps=;seccomp=RuntimeDefault;apparmor=RuntimeDefault" {
		t.Errorf("forme canonique de la base : %q", got)
	}
	p := sp([]string{"SYS_ADMIN", "KILL", "MKNOD"}, "Unconfined", "RuntimeDefault")
	if got := p.Canonical(); got != "caps=KILL,MKNOD,SYS_ADMIN;seccomp=Unconfined;apparmor=RuntimeDefault" {
		t.Errorf("forme canonique : %q", got)
	}
	// l'ordre des capacités ne change ni la forme ni l'empreinte ; les champs vides valent les défauts
	q := sp([]string{"MKNOD", "SYS_ADMIN", "KILL"}, "Unconfined", "")
	if p.Fingerprint() != q.Fingerprint() || p.Canonical() != q.Canonical() {
		t.Errorf("empreinte dépendante de l'ordre ou des vides : %s / %s", p.Fingerprint(), q.Fingerprint())
	}
	// empreinte recalculée indépendamment : 12 hexadécimaux du SHA-256 de la forme canonique
	for _, x := range []SecProfile{SecBase(), p, sp(csBuildah, "Unconfined", "Unconfined")} {
		want := csFinger(csP(x.Canon().Caps, x.Canon().Seccomp, x.Canon().AppArmor))
		if x.Fingerprint() != want || len(want) != 12 {
			t.Errorf("empreinte %q, attendu %q", x.Fingerprint(), want)
		}
	}
	if SecBase().Fingerprint() == p.Fingerprint() {
		t.Error("deux profils différents, même empreinte")
	}
	// valeur de référence figée : toute dérive de la forme canonique ou du hachage casse la reconnaissance des objets existants (cl.sec)
	if got := SecBase().Fingerprint(); got != "22180d4de3c7" {
		t.Errorf("empreinte de la base = %s, figée à 22180d4de3c7 (forme canonique du §2.3)", got)
	}
}

func TestCS436NiveauPSA(t *testing.T) {
	baseline := []string{"SYS_CHROOT", "SETFCAP", "MKNOD", "FSETID", "KILL", "NET_BIND_SERVICE", "SETPCAP"}
	for _, c := range baseline {
		if got := sp([]string{c}, "RuntimeDefault", "RuntimeDefault").PSA(); got != "baseline" {
			t.Errorf("%s : PSA %q, attendu baseline", c, got)
		}
	}
	if got := sp(baseline, "RuntimeDefault", "RuntimeDefault").PSA(); got != "baseline" {
		t.Errorf("les 7 capacités baseline ensemble : %q", got)
	}
	for _, c := range []string{"SYS_ADMIN", "NET_ADMIN", "NET_RAW"} {
		if got := sp([]string{c}, "RuntimeDefault", "RuntimeDefault").PSA(); got != "privileged" {
			t.Errorf("%s : PSA %q, attendu privileged", c, got)
		}
	}
	if sp(nil, "Unconfined", "RuntimeDefault").PSA() != "privileged" || sp(nil, "RuntimeDefault", "Unconfined").PSA() != "privileged" {
		t.Error("un confinement désactivé exige privileged")
	}
	if SecBase().PSA() != "baseline" {
		t.Error("la base exige baseline")
	}
}

func TestCS436Prereglages(t *testing.T) {
	ps := SecPresets()
	if len(ps) != 2 || ps[0].ID != "base" || ps[1].ID != "buildah" {
		t.Fatalf("préréglages = %+v, attendu base puis buildah", ps)
	}
	if !ps[0].Profile.IsBase() || ps[0].PSA != "baseline" {
		t.Errorf("base : %+v", ps[0])
	}
	b := ps[1].Profile
	if !reflect.DeepEqual(b.Canon().Caps, csBuildah) || b.Seccomp != "Unconfined" || b.AppArmor != "Unconfined" || ps[1].PSA != "privileged" {
		t.Errorf("buildah : %+v (attendu %v, Unconfined x2, privileged)", ps[1], csBuildah)
	}
	// ⊇ jeu par défaut des RUN de buildah (§2.4), avec la base
	have := map[string]bool{}
	for _, c := range b.AllCaps() {
		have[c] = true
	}
	for _, c := range []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "NET_BIND_SERVICE", "SETFCAP", "SETGID", "SETPCAP", "SETUID", "SYS_CHROOT", "SYS_ADMIN", "MKNOD"} {
		if !have[c] {
			t.Errorf("le préréglage buildah ne couvre pas %s", c)
		}
	}
	if len(b.AllCaps()) != 13 {
		t.Errorf("buildah : %d capacités, attendu 13 (base + 8)", len(b.AllCaps()))
	}
	// reconnaissance par égalité, « custom » sinon
	if SecPresetID(SecBase()) != "base" || SecPresetID(b) != "buildah" || SecPresetID(sp([]string{"KILL"}, "", "")) != "custom" {
		t.Error("SecPresetID")
	}
	if SecPresetID(sp([]string{"SYS_CHROOT", "SYS_ADMIN", "SETPCAP", "SETFCAP", "NET_BIND_SERVICE", "MKNOD", "KILL", "FSETID"}, "Unconfined", "Unconfined")) != "buildah" {
		t.Error("l'ordre des capacités ne doit pas empêcher la reconnaissance du préréglage")
	}
}

func TestCS436Union(t *testing.T) {
	a := sp([]string{"SYS_CHROOT", "KILL"}, "RuntimeDefault", "RuntimeDefault")
	b := sp([]string{"KILL", "SYS_ADMIN"}, "Unconfined", "RuntimeDefault")
	u := SecUnion(a, b)
	if !reflect.DeepEqual(u.Caps, []string{"KILL", "SYS_ADMIN", "SYS_CHROOT"}) || u.Seccomp != "Unconfined" || u.AppArmor != "RuntimeDefault" {
		t.Errorf("union = %+v", u)
	}
	// commutative ; jamais moins que le défaut (CS9)
	if SecUnion(b, a).Fingerprint() != u.Fingerprint() {
		t.Error("union non commutative")
	}
	for _, x := range []SecProfile{a, b, SecBase()} {
		eff := SecUnion(a, x)
		have := map[string]bool{}
		for _, c := range eff.Caps {
			have[c] = true
		}
		for _, c := range a.Caps {
			if !have[c] {
				t.Errorf("l'union perd %s du défaut", c)
			}
		}
	}
	if SecUnion(SecBase(), SecBase()).Fingerprint() != SecBase().Fingerprint() {
		t.Error("union base + base ≠ base")
	}
}

// ── stockage ─────────────────────────────────────────────────────────────────

func csStore(t *testing.T) string {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	ResetContainerSecurityForTest()
	t.Cleanup(ResetContainerSecurityForTest)
	return ContainerSecurityPath()
}

func TestCS436StockageAbsentEgalBase(t *testing.T) {
	csStore(t)
	st := LoadContainerSecurity()
	if st.Err != nil || st.Rev != 0 || !st.Default.IsBase() || len(st.Identities) != 0 {
		t.Errorf("fichier absent : %+v", st)
	}
	if !EffectiveSecurity("github-9").IsBase() {
		t.Error("profil effectif d'une identité sans fichier ≠ base")
	}
}

func TestCS436StockageEcritureRevBakEtDroits(t *testing.T) {
	path := csStore(t)
	buildah := SecPresets()[1].Profile
	w, err := SetContainerSecurityDefault(buildah, 0, "local-admin")
	if err != nil || !w.Changed || w.Rev != 1 || w.To != buildah.Canonical() || w.From != SecBase().Canonical() {
		t.Fatalf("pose du défaut : %+v %v", w, err)
	}
	if fi, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) { // Windows : pas de bits POSIX (0666 rendu)
		t.Errorf("fichier : %v %v (0600 attendu)", fi, err)
	}
	if got := EffectiveSecurity("github-9"); got.Fingerprint() != buildah.Fingerprint() {
		t.Errorf("effectif = %s", got.Canonical())
	}
	// rev périmé : conflit, rien d'écrit
	if _, err := SetContainerSecurityDefault(SecBase(), 0, "local-admin"); SecErrCode(err) != "conflict" {
		t.Errorf("rev périmé : %v (code %q)", err, SecErrCode(err))
	}
	if EffectiveSecurity("github-9").Fingerprint() != buildah.Fingerprint() {
		t.Error("une écriture en conflit a modifié le fichier")
	}
	// .bak : copie de l'état précédent avant chaque écriture
	if _, err := SetContainerSecurityDefault(SecBase(), 1, "local-admin"); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(path + ".bak")
	if err != nil || !strings.Contains(string(bak), "SYS_ADMIN") {
		t.Errorf(".bak absent ou pas l'état précédent : %v %q", err, bak)
	}
	// une écriture qui ne change rien n'écrit pas : rev inchangé
	before, _ := os.ReadFile(path)
	w, err = SetContainerSecurityDefault(SecBase(), 2, "local-admin")
	if err != nil || w.Changed || w.Rev != 2 {
		t.Errorf("écriture sans changement : %+v %v", w, err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("le fichier a été réécrit sans changement")
	}
	// refus nommés : rien n'est écrit
	if _, err := SetContainerSecurityDefault(sp([]string{"ALL"}, "", ""), 2, "local-admin"); SecErrCode(err) != "invalid" {
		t.Errorf("ALL : %v", err)
	}
}

func TestCS436StockageSurchargeParIdentite(t *testing.T) {
	csStore(t)
	def := sp([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault")
	if _, err := SetContainerSecurityDefault(def, 0, "local-admin"); err != nil {
		t.Fatal(err)
	}
	over := sp([]string{"SYS_ADMIN"}, "Unconfined", "RuntimeDefault")
	w, err := SetContainerSecurityIdentity("github-9", &over, 1, "local-admin")
	if err != nil || !w.Changed || w.Rev != 2 || w.From != "default" {
		t.Fatalf("surcharge : %+v %v", w, err)
	}
	if got := EffectiveSecurity("github-9"); got.Canonical() != "caps=SYS_ADMIN,SYS_CHROOT;seccomp=Unconfined;apparmor=RuntimeDefault" {
		t.Errorf("effectif = %s", got.Canonical())
	}
	if got := EffectiveSecurity("github-77"); got.Canonical() != def.Canonical() {
		t.Errorf("autre compte = %s (suit le défaut)", got.Canonical())
	}
	// surcharge stockée telle que posée (§4) : redondante, gardée quand le défaut baisse
	red := sp([]string{"SYS_CHROOT"}, "RuntimeDefault", "RuntimeDefault")
	if _, err := SetContainerSecurityIdentity("github-12", &red, 2, "local-admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetContainerSecurityDefault(SecBase(), 3, "local-admin"); err != nil {
		t.Fatal(err)
	}
	if got := EffectiveSecurity("github-12"); got.Canonical() != red.Canonical() {
		t.Errorf("surcharge redondante perdue : %s", got.Canonical())
	}
	// nil et surcharge vide = retrait de l'entrée (jamais stockée vide)
	for name, p := range map[string]*SecProfile{"nil": nil, "vide": {Caps: []string{}, Seccomp: "RuntimeDefault", AppArmor: "RuntimeDefault"}} {
		rev := LoadContainerSecurity().Rev
		if _, err := SetContainerSecurityIdentity("github-9", &over, rev, "local-admin"); err != nil {
			t.Fatal(err)
		}
		w, err := SetContainerSecurityIdentity("github-9", p, LoadContainerSecurity().Rev, "local-admin")
		if err != nil || !w.Changed || w.To != "default" {
			t.Errorf("retrait (%s) : %+v %v", name, w, err)
		}
		if _, still := LoadContainerSecurity().Identities["github-9"]; still {
			t.Errorf("retrait (%s) : l'entrée est restée dans le fichier", name)
		}
	}
	// retirer une surcharge absente : sans écriture
	rev := LoadContainerSecurity().Rev
	if w, err := SetContainerSecurityIdentity("github-9", nil, rev, "local-admin"); err != nil || w.Changed || w.Rev != rev {
		t.Errorf("retrait d'une surcharge absente : %+v %v", w, err)
	}
	// identité mal formée
	if _, err := SetContainerSecurityIdentity("../etc", &over, rev, "local-admin"); SecErrCode(err) != "invalid" {
		t.Errorf("identité invalide : %v", err)
	}
}

func TestCS436StockageIllisibleEtAudit(t *testing.T) {
	path := csStore(t)
	var mu sync.Mutex
	var lines []AuditEntry
	SetContainerSecurityAudit(func(e AuditEntry) { mu.Lock(); lines = append(lines, e); mu.Unlock() })
	t.Cleanup(func() { SetContainerSecurityAudit(nil) })
	if err := os.WriteFile(path, []byte(`{"version":1,"rev":3,"default":{"caps":["SYS_ADMIN"],"seccomp":"Unconfined","apparmor":"Unconfined"},"identities":{"github-9":{"caps":["ALL"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ResetContainerSecurityForTest()
	for i := 0; i < 5; i++ {
		st := LoadContainerSecurity()
		if st.Err == nil || !st.Default.IsBase() || len(st.Identities) != 0 {
			t.Fatalf("fichier illisible : état %+v (base + Err attendus)", st)
		}
		if !EffectiveSecurity("github-9").IsBase() || !EffectiveSecurity("github-77").IsBase() {
			t.Fatal("fichier illisible : un compte garde des droits (échec fermé vers la base pour tous)")
		}
	}
	mu.Lock()
	n := 0
	for _, l := range lines {
		if l.Method == "containersecurity.unreadable" {
			n++
		}
	}
	mu.Unlock()
	if n != 1 {
		t.Errorf("audit containersecurity.unreadable : %d ligne(s), attendu 1 par minute", n)
	}
	// les méthodes d'écriture répondent store (jamais de réparation automatique depuis .bak)
	if _, err := SetContainerSecurityDefault(SecBase(), 3, "local-admin"); SecErrCode(err) != "store" {
		t.Errorf("écriture sur fichier illisible : %v (code %q), attendu store", err, SecErrCode(err))
	}
}
