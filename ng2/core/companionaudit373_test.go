package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Audit sécurité LOT-2 (m1-m4, m6) — tests négatifs : écriture/lecture du compagnon limitées au dossier du projet, taille exacte, discardProject sans toucher l'objet d'un autre.

// m1 : un composant INTERMÉDIAIRE de rel qui est un lien (vers l'extérieur) ou un fichier ordinaire ⇒ refusé, aucun dossier créé hors du projet.
func TestCompanionWriteComposantIntermediaireLienRefuse373(t *testing.T) {
	e, uid, pd := ccFiles(t)
	d := os.Getenv("FAKE_CC")
	dehors := filepath.Join(d, "dehors")
	_ = os.MkdirAll(dehors, 0o755)
	if err := os.Symlink(dehors, filepath.Join(pd, "a")); err != nil {
		t.Fatal(err)
	}
	if err := ccWrite(t, e, uid, "a/b/env.yaml", "PIRATE", ""); err == nil {
		t.Error("rel a/b/env.yaml avec « a » lien vers l'extérieur : refus attendu")
	}
	if m, _ := filepath.Glob(filepath.Join(dehors, "*")); len(m) != 0 {
		t.Errorf("quelque chose a été créé hors du projet à travers le lien intermédiaire : %v", m)
	}
	// composant intermédiaire = fichier ordinaire
	_ = os.WriteFile(filepath.Join(pd, "f"), []byte("x"), 0o644)
	if err := ccWrite(t, e, uid, "f/x/env.yaml", "x", ""); err == nil {
		t.Error("composant intermédiaire qui est un fichier : refus attendu")
	}
	// sous-dossiers réguliers : toujours créés
	if err := ccWrite(t, e, uid, "r/s/env.yaml", "ok", ""); err != nil {
		t.Errorf("sous-dossiers réguliers : %v", err)
	}
}

// m2 : flux coupé (taille reçue ≠ taille annoncée) ⇒ erreur, fichier cible inchangé, aucun temporaire.
func TestCompanionWriteFluxCoupeCibleInchangee373(t *testing.T) {
	e, uid, pd := ccFiles(t)
	target := filepath.Join(pd, "env.yaml")
	_ = os.WriteFile(target, []byte("ANCIEN\n"), 0o644)
	bin := t.TempDir() // `head -qc N` du script rend 3 octets seulement : le flux est « coupé »
	if err := os.WriteFile(filepath.Join(bin, "head"), []byte("#!/bin/sh\ncat >/dev/null; printf abc\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := ccWrite(t, e, uid, "env.yaml", "NOUVEAU CONTENU COMPLET\n", ""); err == nil {
		t.Error("flux coupé : erreur attendue")
	}
	if b, _ := os.ReadFile(target); string(b) != "ANCIEN\n" {
		t.Errorf("fichier cible modifié par un flux coupé : %q", b)
	}
	if m, _ := filepath.Glob(filepath.Join(pd, ".cl-tmp.*")); len(m) != 0 {
		t.Errorf("temporaire laissé : %v", m)
	}
}

// m4 : projectRel refuse « .. », segments vides et « . » ; les chemins réguliers restent acceptés.
func TestProjectRelRefusFormesExotiques373(t *testing.T) {
	for _, abs := range []string{"/space/PROJETS/c/p/../x", "/space/PROJETS/c/p/a//b", "/space/PROJETS/c/p/./x", "/space/PROJETS/c/p/a/../../x", "/space/PROJETS/c/p/a/", "/space/PROJETS/c/../p/x", "/space/PROJETS/c/p"} {
		if _, _, rel, ok := projectRel(abs); ok {
			t.Errorf("projectRel(%q) accepté (rel=%q)", abs, rel)
		}
	}
	if c, p, rel, ok := projectRel("/space/PROJETS/c/p/a/b.yaml"); !ok || c != "c" || p != "p" || rel != "a/b.yaml" {
		t.Errorf("chemin régulier refusé : %q %q %q %v", c, p, rel, ok)
	}
}

// m4 (repli de lecture dans le conteneur du projet) : un lien est refusé (erreur, jamais « absent »), un fichier ordinaire est lu, un absent est « absent ».
func TestReadFileInContainerLienRefuse373(t *testing.T) {
	unixOnly(t)
	e := Engine{rcBackend(t)}
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "PROJETS/c/p"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "PROJETS/c/p/ok.yaml"), []byte("lu\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "secret"), []byte("SECRET"), 0o644)
	_ = os.Symlink(filepath.Join(root, "secret"), filepath.Join(root, "PROJETS/c/p/lien.yaml"))
	bin := t.TempDir()
	script := `#!/bin/bash
[ "$1" = "-H" ] && shift 2
case "$1" in
  inspect) echo "6|true" ;;
  exec) shift; while [ "$1" != "` + e.ObjectName("c", "p") + `" ]; do shift; done; shift; A=(); for x in "$@"; do A+=("${x/#\/space/` + root + `}"); done; "${A[@]}" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	obj := e.ObjectName("c", "p")
	if b, found, err := e.readFileInContainer(obj, "/space/PROJETS/c/p/ok.yaml", 100); err != nil || !found || string(b) != "lu\n" {
		t.Fatalf("fichier ordinaire : %q found=%v err=%v", b, found, err)
	}
	if b, found, err := e.readFileInContainer(obj, "/space/PROJETS/c/p/lien.yaml", 100); err == nil || found || strings.Contains(string(b), "SECRET") {
		t.Errorf("lien : erreur attendue, ni contenu ni « absent » : %q found=%v err=%v", b, found, err)
	}
	if _, found, err := e.readFileInContainer(obj, "/space/PROJETS/c/p/absent.yaml", 100); err != nil || found {
		t.Errorf("fichier absent : (nil,false,nil) attendu, vu found=%v err=%v", found, err)
	}
}

// m3 : lecture par le compagnon — `head` lit le CHEMIN RÉEL résolu (jamais le chemin d'origine) : un composant devenu lien entre la vérification et la lecture n'est pas suivi.
func TestCompanionReadHeadSurLeCheminReel373(t *testing.T) {
	e, uid, pd := ccFiles(t)
	_ = os.MkdirAll(filepath.Join(pd, "real"), 0o755)
	_ = os.WriteFile(filepath.Join(pd, "real", "f"), []byte("interne\n"), 0o644)
	if err := os.Symlink(filepath.Join(pd, "real"), filepath.Join(pd, "dir")); err != nil { // lien INTERNE au projet : permis, mais lu par son chemin réel
		t.Fatal(err)
	}
	bin := t.TempDir()
	spy := filepath.Join(bin, "head.args")
	real, err := exec.LookPath("head")
	if err != nil {
		t.Skip("head introuvable")
	}
	if err := os.WriteFile(filepath.Join(bin, "head"), []byte("#!/bin/sh\necho \"$*\" >> '"+spy+"'\nexec "+real+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	b, rerr := e.CompanionReadFile(ccCtx(t), uid, uid, "perso", "p", "dir/f")
	if rerr != nil || string(b) != "interne\n" {
		t.Fatalf("lecture = %q, %v", b, rerr)
	}
	s, _ := os.ReadFile(spy)
	if !strings.Contains(string(s), "/real/f") || strings.Contains(string(s), "/dir/f") {
		t.Errorf("head doit lire le chemin réel (…/real/f), jamais …/dir/f : %q", s)
	}
}

// m6 : discardProject ne retire ni l'objet ni le dossier d'un AUTRE utilisateur (propriété vérifiée avant tout rm) ; l'objet du bon utilisateur est bien retiré.
func TestDiscardProjectObjetDUnAutreNonRetire373(t *testing.T) {
	for name, owner := range map[string]string{"autre utilisateur": "github-AUTRE", "propriétaire": "github-9"} {
		t.Run(name, func(t *testing.T) {
			unixOnly(t)
			dir := t.TempDir()
			script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
` + compReadyDocker + `case "$1" in
  inspect) echo ` + owner + ` ;;
esac
exit 0
`
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			e := Engine{rcBackend(t)}
			e.DiscardProject("cat", "p")
			b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
			touched := strings.Contains(string(b), "rm -f cl-") || strings.Contains(string(b), "stop cl-") || strings.Contains(string(b), "-mindepth 1 -delete")
			if owner != "github-9" && touched {
				t.Errorf("objet/dossier d'un autre utilisateur touché :\n%s", b)
			}
			if owner == "github-9" && !strings.Contains(string(b), "rm -f cl-") {
				t.Errorf("l'objet du propriétaire doit être retiré :\n%s", b)
			}
		})
	}
}
