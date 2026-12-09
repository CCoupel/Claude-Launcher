package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QA Chrome 7.2.0.4 (#372) — env.yaml d'un projet FERMÉ : illisible (compagnon indisponible…) n'est JAMAIS « absent » : réglages verrouillés (envLocked, envLockReason
// nommant le compagnon, envUnreadable, envBackend), et l'enregistrement est REFUSÉ côté serveur sans toucher au vrai fichier. « Absent » (code 20) seulement avec preuve.

const envReel373g = "packages:\n  - tree\n"

// ferme373g : projet existant et FERMÉ (conteneur « exited »), compagnon en marche, env.yaml réel posé dans les fichiers du projet.
func ferme373g(t *testing.T) *ut4 {
	t.Helper()
	u := ut4StartOpt(t, "", true)
	line := "cl-4f3724e9-cat-proj|exited|img|cl.launcher=ng2,cl.boot=6,cl.backend=d,cl.user=github-1111,cl.category=cat,cl.project=proj,cl.image=docker.io/library/debian:12\n"
	if err := os.WriteFile(u.state, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte(envReel373g), 0o644); err != nil {
		t.Fatal(err)
	}
	return u
}

// execEchoue373g : tout exec du compagnon sort avec le code donné (le script « cexec » du faux est lu à chaque appel) — comme un compagnon dont l'exec échoue.
func execEchoue373g(t *testing.T, u *ut4, code int) {
	t.Helper()
	base := filepath.Join(u.dir, "cexec.base")
	if _, err := os.Stat(base); err != nil {
		if err := os.Rename(filepath.Join(u.dir, "cexec"), base); err != nil {
			t.Fatal(err)
		}
	}
	// la sonde de disponibilité (marqueurs « ready ») continue de répondre : le compagnon est « en marche », seules les opérations de fichiers échouent
	w := fmt.Sprintf("#!/bin/bash\ncase \"$*\" in *'[ -f \"$K/ready\" ]'*) exec bash %q \"$@\";; esac\necho 'erreur du compagnon (test)' >&2\nexit %d\n", base, code)
	if err := os.WriteFile(filepath.Join(u.dir, "cexec"), []byte(w), 0o755); err != nil {
		t.Fatal(err)
	}
}

// compagnonDisparu373g : le compagnon n'existe plus sur le backend (état « .co » du faux vidé) ET ses exec échouent (code 1) — la lecture/écriture ne peut plus aboutir.
func compagnonDisparu373g(t *testing.T, u *ut4) {
	t.Helper()
	if err := os.WriteFile(u.state+".co", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	execEchoue373g(t, u, 1)
}

// appel373g : le résultat de la méthode (enveloppe {result:…} ou refus {error:…} déjà à plat).
func appel373g(t *testing.T, u *ut4, method, args string) map[string]any {
	t.Helper()
	v, _ := u.s.call("alice", px172Ext, `{"method":"`+method+`","args":`+args+`}`)
	if r, ok := v["result"].(map[string]any); ok {
		return r
	}
	return v
}

func TestEnvProjetFermeLisibleNonVerrouille373(t *testing.T) {
	u := ferme373g(t)
	v := appel373g(t, u, "projectSettings", `{"path":"`+p4+`"}`)
	if v["envLocked"] != false || v["envExists"] != true {
		t.Errorf("env.yaml lisible : envLocked:false et env présent attendus, vu %v", v)
	}
	if got, _ := v["envUnreadable"].(bool); got {
		t.Errorf("envUnreadable à tort : %v", v)
	}
}

func TestEnvProjetFermeCompagnonIndisponibleVerrouilleNommeLeCompagnon373(t *testing.T) {
	u := ferme373g(t)
	compagnonDisparu373g(t, u)
	v := appel373g(t, u, "projectSettings", `{"path":"`+p4+`"}`)
	if v["envLocked"] != true {
		t.Fatalf("lecture impossible : envLocked:true attendu (jamais un formulaire vide « absent »), vu %v", v)
	}
	if v["envUnreadable"] != true {
		t.Errorf("envUnreadable:true attendu, vu %v", v["envUnreadable"])
	}
	if v["envBackend"] != "d" {
		t.Errorf("envBackend = %v (« d » attendu : l'interface renvoie à la fiche du backend)", v["envBackend"])
	}
	reason := strings.ToLower(fmt.Sprint(v["envLockReason"]))
	if !strings.Contains(reason, "compagnon") {
		t.Errorf("envLockReason doit nommer le compagnon, vu %q", reason)
	}
	if strings.Contains(reason, "exit status") {
		t.Errorf("« exit status N » seul : %q", reason)
	}
	if v["envExists"] == true {
		t.Errorf("env présent déclaré alors que la lecture a échoué : %v", v)
	}
}

func TestEnvProjetFermeEnregistrementRefuseSansEcraser373(t *testing.T) {
	u := ferme373g(t)
	compagnonDisparu373g(t, u)
	v := appel373g(t, u, "projectApply", `{"path":"`+p4+`","env":{"mtime":"","changes":[{"op":"set","at":["packages"],"value":["ECRASE"]}]}}`)
	if v["ok"] == true {
		t.Errorf("enregistrement accepté alors que env.yaml est illisible : %v", v)
	}
	if b, _ := os.ReadFile(filepath.Join(u.files, "env.yaml")); string(b) != envReel373g {
		t.Errorf("le vrai env.yaml a été écrasé : %q", b)
	}
}

// Compagnon utilisable mais exec refusé par le stockage (code 1) : cause traduite, formulaire verrouillé, jamais « absent ».
func TestEnvProjetFermeStockageRefuseVerrouille373(t *testing.T) {
	u := ferme373g(t)
	execEchoue373g(t, u, 1)
	v := appel373g(t, u, "projectSettings", `{"path":"`+p4+`"}`)
	if v["envLocked"] != true || v["envUnreadable"] != true {
		t.Fatalf("lecture refusée par le stockage : envLocked:true et envUnreadable:true attendus, vu %v", v)
	}
	reason := strings.ToLower(fmt.Sprint(v["envLockReason"]))
	if strings.Contains(reason, "exit status") || !strings.Contains(reason, "compagnon") || !strings.Contains(reason, "permission refusée") {
		t.Errorf("cause nommée (compagnon, « permission refusée… ») attendue, jamais « exit status N » : %q", reason)
	}
	if v["envExists"] == true {
		t.Errorf("env présent déclaré à tort : %v", v)
	}
}

// Fichier réellement absent (le compagnon répond : absent, code 20) : formulaire utilisable, pas verrouillé — « absent » vrai seulement avec preuve.
func TestEnvProjetFermeAbsentProuveNonVerrouille373(t *testing.T) {
	u := ferme373g(t)
	if err := os.Remove(filepath.Join(u.files, "env.yaml")); err != nil {
		t.Fatal(err)
	}
	v := appel373g(t, u, "projectSettings", `{"path":"`+p4+`"}`)
	if v["envLocked"] != false {
		t.Errorf("fichier absent prouvé : envLocked:false attendu, vu %v (%v)", v["envLocked"], v["envLockReason"])
	}
	if v["envExists"] == true {
		t.Errorf("envExists:false attendu : %v", v["envExists"])
	}
	if got, _ := v["envUnreadable"].(bool); got {
		t.Errorf("envUnreadable à tort : %v", v)
	}
}

// Enregistrement quand la lecture est impossible : REFUSÉ côté serveur (le formulaire n'est pas la seule garde), pour les deux causes (compagnon disparu, stockage refusé).
func TestEnvProjetFermeEnregistrementRefuseStockage373(t *testing.T) {
	u := ferme373g(t)
	execEchoue373g(t, u, 1)
	v := appel373g(t, u, "projectApply", `{"path":"`+p4+`","env":{"mtime":"","changes":[{"op":"set","at":["packages"],"value":["ECRASE"]}]}}`)
	if v["ok"] == true {
		t.Errorf("enregistrement accepté alors que la lecture a échoué : %v", v)
	}
	if b, _ := os.ReadFile(filepath.Join(u.files, "env.yaml")); string(b) != envReel373g {
		t.Errorf("le vrai env.yaml a été écrasé : %q", b)
	}
}
