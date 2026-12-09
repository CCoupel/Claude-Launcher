package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// QA Chrome 7.2.0.4 (#372/#373) — un échec d'exec du compagnon est toujours une CAUSE NOMMÉE, jamais « exit status N » seul : compagnon devenu indisponible
// → refus nommant le compagnon et son état ; compagnon utilisable → code de sortie traduit ; codes propres aux scripts inchangés (traduits par leurs appelants).
// Suppression : codes 16 (contenu) et 17 (dossier parent) du script companionRemoveScript. Faux docker : exécute les vrais scripts (companion371_fakes_test.go).

// ccPret373g : moteur avec compagnon en marche ET prêt (repère « ready » posé : sinon l'état relu est « en démarrage », compagnon indisponible).
func ccPret373g(t *testing.T) (Engine, int) {
	t.Helper()
	e, uid, _ := ccFiles(t)
	m := filepath.Join(os.Getenv("FAKE_CC"), "marks")
	if err := os.MkdirAll(m, 0o755); err != nil {
		t.Fatal(err)
	}
	ccTouch(t, m, "ready")
	if st := e.RefreshCompanionState(ccCtx(t)); !st.Usable() {
		t.Fatalf("fixture : compagnon prêt attendu, état %+v", st)
	}
	return e, uid
}

// pret373g : le compagnon est relu « utilisable » avant le cas (attente bornée, sans sommeil fixe long) : un cas ne dépend jamais de l'état laissé par le précédent.
func pret373g(t *testing.T, e Engine) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if st := e.RefreshCompanionState(ccCtx(t)); st.Usable() {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("compagnon prêt attendu avant le cas, état %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func execCode373g(t *testing.T, e Engine, uid int, script string) error {
	t.Helper()
	pret373g(t, e)
	_, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "p", nil, script)
	if err == nil {
		t.Fatalf("« %s » : échec attendu", script)
	}
	return err
}

func jamaisExitStatus373g(t *testing.T, err error) {
	t.Helper()
	if strings.Contains(strings.ToLower(err.Error()), "exit status") {
		t.Errorf("« exit status N » seul : cause nommée attendue, vu %q", err)
	}
}

func TestCompanionExecCodesTraduitsCompagnonUtilisable373(t *testing.T) {
	e, uid := ccPret373g(t)
	for _, tc := range []struct {
		script string
		want   []string
	}{
		{"exit 1", []string{"compagnon de fichiers du backend « d » : opération refusée ou exécution impossible dans le compagnon (code 1) : permission refusée, dossier non vide, fichier verrouillé ou pod injoignable"}},
		{"exit 126", []string{"compagnon de fichiers du backend « d »", "outil absent", "126"}},
		{"exit 127", []string{"compagnon de fichiers du backend « d »", "outil absent", "127"}},
		{"exit 137", []string{"compagnon de fichiers du backend « d »", "interrompu"}},
		{"exit 9", []string{"compagnon de fichiers du backend « d »", "(code 9)"}},
	} {
		err := execCode373g(t, e, uid, tc.script)
		jamaisExitStatus373g(t, err)
		for _, w := range tc.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s : %q attendu dans %q", tc.script, w, err)
			}
		}
	}
}

func TestCompanionExecCodesPropresInchanges373(t *testing.T) {
	e, uid := ccPret373g(t)
	for _, code := range []string{"2", "4", "5", "6", "14", "15", "16", "17", "20"} {
		err := execCode373g(t, e, uid, "exit "+code)
		if strings.Contains(err.Error(), "compagnon de fichiers du backend") || strings.Contains(err.Error(), "ton stockage") {
			t.Errorf("code %s : traduit par son appelant, pas par companionRun : %q", code, err)
		}
		if !strings.Contains(err.Error(), "exit status "+code) {
			t.Errorf("code %s : erreur brute attendue (traduite plus haut), vue %q", code, err)
		}
	}
}

func TestCompanionExecCompagnonDevenuIndisponibleNommeLeCompagnon373(t *testing.T) {
	for name, hide := range map[string]func(t *testing.T, e Engine, d string){
		"arrêté": func(t *testing.T, e Engine, d string) {
			ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "exited", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
		},
		"serveur injoignable": func(t *testing.T, e Engine, d string) {
			if err := os.WriteFile(filepath.Join(d, "down"), []byte(ccHost(e)+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"supprimé": func(t *testing.T, e Engine, d string) {
			if err := os.Remove(filepath.Join(d, "h", strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
					return r
				}
				return '_'
			}, ccHost(e)), CompanionObjName(ccUID, e.B.Name))); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, uid := ccPret373g(t)
			hide(t, e, os.Getenv("FAKE_CC"))
			_, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "p", nil, `cat >/dev/null; echo ok`)
			if err == nil {
				t.Fatal("compagnon indisponible : échec attendu")
			}
			jamaisExitStatus373g(t, err)
			if !strings.Contains(err.Error(), "compagnon") || !strings.Contains(err.Error(), "« d »") {
				t.Errorf("refus nommant le compagnon et le backend attendu, vu %q", err)
			}
		})
	}
}

// Lecture et écriture de fichiers : même cause nommée quand le compagnon est tombé entre-temps.
func TestCompanionLectureEcritureCompagnonTombeNomme373(t *testing.T) {
	e, uid := ccPret373g(t)
	ccPut(t, os.Getenv("FAKE_CC"), ccHost(e), CompanionObjName(ccUID, e.B.Name), "exited", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
	_, rerr := e.CompanionReadFile(ccCtx(t), uid, uid, "perso", "p", "env.yaml")
	werr := e.CompanionWriteFile(ccCtx(t), uid, uid, "perso", "p", "env.yaml", []byte("x"), "")
	for name, err := range map[string]error{"lecture": rerr, "écriture": werr} {
		if err == nil {
			t.Errorf("%s : refus attendu", name)
			continue
		}
		jamaisExitStatus373g(t, err)
		if !strings.Contains(err.Error(), "compagnon") || !strings.Contains(err.Error(), "« d »") {
			t.Errorf("%s : refus nommant le compagnon attendu, vu %q", name, err)
		}
	}
}

// Suppression : contenu protégé (sous-dossier sans droit d'écriture) → code 16 ; dossier parent (catégorie) en lecture seule, projet vide → code 17.
func TestCompanionRemoveAllCausesNommees373(t *testing.T) {
	t.Run("contenu non supprimé (16)", func(t *testing.T) {
		fs, pd, _ := del373FS(t)
		verrou := filepath.Join(pd, "verrou")
		_ = os.MkdirAll(verrou, 0o755)
		_ = os.WriteFile(filepath.Join(verrou, "f"), []byte("x"), 0o644)
		_ = os.Chmod(verrou, 0o555)
		t.Cleanup(func() { _ = os.Chmod(verrou, 0o755) })
		err := fs.RemoveAll(ccCtx(t), "/space/PROJETS/perso/p")
		if err == nil {
			t.Fatal("contenu protégé : échec attendu")
		}
		jamaisExitStatus373g(t, err)
		if !strings.Contains(err.Error(), "contenu du projet non supprimé") || !strings.Contains(err.Error(), "permission refusée") {
			t.Errorf("cause « contenu du projet non supprimé : permission refusée… » attendue, vu %q", err)
		}
	})
	t.Run("dossier non supprimé (17)", func(t *testing.T) {
		fs, pd, _ := del373FS(t)
		if err := os.RemoveAll(pd); err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(pd, 0o755)
		cat := filepath.Dir(pd)
		_ = os.Chmod(cat, 0o555)
		t.Cleanup(func() { _ = os.Chmod(cat, 0o755) })
		err := fs.RemoveAll(ccCtx(t), "/space/PROJETS/perso/p")
		if err == nil {
			t.Fatal("catégorie en lecture seule : échec attendu")
		}
		jamaisExitStatus373g(t, err)
		if !strings.Contains(err.Error(), "dossier du projet non supprimé") || !strings.Contains(err.Error(), "dossier parent") {
			t.Errorf("cause « dossier du projet non supprimé : permission refusée sur le dossier parent » attendue, vu %q", err)
		}
	})
}

// ── lectures de la suppression (Lstat, DirID, ReadFile, Realpath) : cause nommée, codes 3/4 conservés (c291d327) ──

func execExit373g(t *testing.T, spec string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(os.Getenv("FAKE_CC"), "exec-exit"), []byte(spec+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fsLectures373g(t *testing.T) (CompanionDeleteFS, map[string]func(fs CompanionDeleteFS) error) {
	t.Helper()
	e, _ := ccPret373g(t)
	const pd = "/space/PROJETS/perso/p"
	return CompanionDeleteFS{E: e, Cat: "perso", Proj: "p"}, map[string]func(fs CompanionDeleteFS) error{
		"Lstat":    func(fs CompanionDeleteFS) error { _, _, err := fs.Lstat(ccCtx(t), pd); return err },
		"DirID":    func(fs CompanionDeleteFS) error { _, err := fs.DirID(ccCtx(t), pd); return err },
		"ReadFile": func(fs CompanionDeleteFS) error { _, err := fs.ReadFile(ccCtx(t), pd+"/.git/config", 1024); return err },
		"Realpath": func(fs CompanionDeleteFS) error { _, err := fs.Realpath(ccCtx(t), pd); return err },
	}
}

func TestLecturesSuppressionCompagnonIndisponibleNomme373(t *testing.T) {
	fs, lectures := fsLectures373g(t)
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(fs.E), CompanionObjName(ccUID, fs.E.B.Name), "exited", "cl.companion=files,cl.user="+ccUID+",cl.backend="+fs.E.B.Name)
	execExit373g(t, "1")
	for name, f := range lectures {
		err := f(fs)
		if err == nil {
			t.Errorf("%s : échec attendu", name)
			continue
		}
		jamaisExitStatus373g(t, err)
		if !strings.Contains(err.Error(), "compagnon de fichiers du backend « d »") {
			t.Errorf("%s : refus nommant le compagnon et son état attendu, vu %q", name, err)
		}
	}
	if err := lectures["Lstat"](fs); err == nil || !strings.Contains(err.Error(), "sondage du dossier impossible") {
		t.Errorf("Lstat : « sondage du dossier impossible : compagnon … » attendu, vu %v", err)
	}
}

func TestLecturesSuppressionCodeInconnuNomme373(t *testing.T) {
	fs, lectures := fsLectures373g(t)
	execExit373g(t, "9")
	for name, f := range lectures {
		err := f(fs)
		if err == nil {
			t.Errorf("%s : échec attendu", name)
			continue
		}
		jamaisExitStatus373g(t, err)
		if !strings.Contains(err.Error(), "compagnon de fichiers du backend « d »") || !strings.Contains(err.Error(), "(code 9)") {
			t.Errorf("%s : cause « … (code 9) » nommant le compagnon attendue, vu %q", name, err)
		}
	}
}

// Lstat : exit 3 + ABSENT = réponse DÉFINITIVE « absent » (nil), quel que soit l'état du compagnon ; exit 3 sans ABSENT, exit 4 : erreur NON traduite (preuve conservée).
func TestLstatAbsentProuveEtCodes3et4Conserves373(t *testing.T) {
	fs, lectures := fsLectures373g(t)
	d := os.Getenv("FAKE_CC")
	// absent réel : le dossier de la catégorie existe, pas le projet
	_ = os.MkdirAll(filepath.Join(d, "space", "PROJETS", "perso"), 0o755)
	abs := CompanionDeleteFS{E: fs.E, Cat: "perso", Proj: "absent"}
	if k, _, err := abs.Lstat(ccCtx(t), "/space/PROJETS/perso/absent"); err != nil || k != "" {
		t.Errorf("dossier absent (exit 3 + ABSENT) : (\"\", nil) attendu, vu (%q, %v)", k, err)
	}
	// absent forcé (sortie « ABSENT », code 3) : TOUJOURS « absent » (réponse définitive du script), jamais retraduit en cause du compagnon
	execExit373g(t, "3:ABSENT")
	if k, _, err := fs.Lstat(ccCtx(t), "/space/PROJETS/perso/p"); err != nil || k != "" {
		t.Errorf("exit 3 + ABSENT : toujours « absent » (nil), vu (%q, %v)", k, err)
	}
	// exit 3 sans ABSENT, exit 4 : erreurs brutes (jamais « absent », jamais traduites)
	for _, spec := range []string{"3", "4"} {
		execExit373g(t, spec)
		err := lectures["Lstat"](fs)
		if err == nil {
			t.Errorf("exit %s sans ABSENT : erreur attendue (jamais « absent »)", spec)
			continue
		}
		if !strings.Contains(err.Error(), "exit status "+spec) {
			t.Errorf("exit %s : erreur brute conservée attendue, vue %q", spec, err)
		}
	}
	// ReadFile : 3 et 4 inchangés (fichier absent / lien), eux aussi bruts
	for _, spec := range []string{"3", "4"} {
		execExit373g(t, spec)
		if err := lectures["ReadFile"](fs); err == nil || !strings.Contains(err.Error(), "exit status "+spec) {
			t.Errorf("ReadFile exit %s : erreur brute attendue, vue %v", spec, err)
		}
	}
}
