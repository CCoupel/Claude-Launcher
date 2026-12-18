package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v8.2.1 LOT-2.2 (#419) — changement d'image k8s avec un FAUX kubectl : patch du StatefulSet puis recréation du pod ; ImagePullBackOff → re-patch vers l'ancienne image.

func imageKubectl419(t *testing.T) (e Engine, dir string) {
	t.Helper()
	s15Setup(t)
	alice := s15Space(t, s15Alice, s15Yaml("k8s-prod"))
	s15Vault(t, alice, "k8s-prod", s15Kubeconfig("CANARY-alice"))
	b, ok := s15Backend(t, alice, "k8s-prod")
	if !ok {
		t.Skip("backend k8s non chargé")
	}
	e = Engine{b}
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "image"), []byte("docker.io/library/debian:12"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
D="` + dir + `"
echo "$*" >> "$D/calls.log"
while [ "$1" = "-n" ] || [ "$1" = "--context" ] || [ "$1" = "--kubeconfig" ]; do shift 2; done
case "$1 $2" in
  "get statefulset") case "$*" in *containers*) cat "$D/image" ;; *) echo "` + b.uid + `" ;; esac ;;
  "patch statefulset") i=$(printf %s "$5" | sed -n 's/.*"containers":\[{[^}]*"image":"\([^"]*\)".*/\1/p'); [ -n "$i" ] && { [ "$i" = "docker.io/library/debian:12" ] && [ -f "$D/failold" ] && exit 1; printf %s "$i" > "$D/image"; } ;;
  "get pod") i=$(cat "$D/image"); case "$i" in *introuvable*) echo "$i|ImagePullBackOff|false" ;; *lent*) echo "$i||false" ;; *) echo "$i||true" ;; esac ;;
  *) : ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	oldW, oldT := imagePodWait, imagePodTick
	imagePodWait, imagePodTick = 5*time.Second, 10*time.Millisecond
	t.Cleanup(func() { imagePodWait, imagePodTick = oldW, oldT })
	return e, dir
}

func calls419(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	return string(b)
}

func TestV821ImageK8sChangement419(t *testing.T) {
	e, dir := imageKubectl419(t)
	const oldI, newI = "docker.io/library/debian:12", "docker.io/library/ubuntu:24.04"
	tok, err := e.ImageChangeToken("cat", "proj", newI)
	if err != nil {
		t.Fatal(err)
	}
	// jeton d'une autre image : refusé, rien n'a bougé
	if bad, _ := e.ImageChangeToken("cat", "proj", "docker.io/library/alpine:3"); true {
		if err := e.ApplyImageChange("cat", "proj", oldI, newI, bad, true, true, nil, nil); !errors.Is(err, ErrRecreateUnconfirmed) {
			t.Fatalf("jeton d'une autre image accepté : %v", err)
		}
	}
	if strings.Contains(calls419(dir), "patch") {
		t.Fatal("patch avant confirmation valide")
	}
	wrote := false
	if err := e.ApplyImageChange("cat", "proj", oldI, newI, tok, true, true, func() error { wrote = true; return nil }, nil); err != nil {
		t.Fatalf("changement : %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "image"))
	if string(b) != newI || !wrote || strings.Count(calls419(dir), "delete pod") != 1 {
		t.Errorf("image %q, écriture %v, appels :\n%s", b, wrote, calls419(dir))
	}
	// le jeton est à usage unique
	if err := e.ApplyImageChange("cat", "proj", oldI, newI, tok, true, true, nil, nil); !errors.Is(err, ErrRecreateUnconfirmed) {
		t.Errorf("jeton réutilisé : %v", err)
	}
}

func TestV821ImageK8sRetourArriere419(t *testing.T) {
	e, dir := imageKubectl419(t)
	const oldI, newI = "docker.io/library/debian:12", "docker.io/library/introuvable:1"
	tok, err := e.ImageChangeToken("cat", "proj", newI)
	if err != nil {
		t.Fatal(err)
	}
	err = e.ApplyImageChange("cat", "proj", oldI, newI, tok, true, true, nil, nil)
	if !errors.Is(err, ErrImageRolledBack) {
		t.Fatalf("retour arrière attendu : %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "image"))
	if string(b) != oldI {
		t.Errorf("image après retour arrière : %q", b)
	}
	c := calls419(dir)
	if n := strings.Count(c, "patch statefulset"); n != 2 { // nouvelle image, puis re-patch vers l'ancienne
		t.Errorf("%d patchs (2 attendus) :\n%s", n, c)
	}
	if n := strings.Count(c, "delete pod"); n != 2 { // une seule recréation vers la nouvelle, une seule vers l'ancienne
		t.Errorf("%d recréations de pod (2 attendues : nouvelle puis ancienne) :\n%s", n, c)
	}
	if strings.Contains(c, "delete statefulset") || strings.Contains(c, "pvc") || strings.Contains(c, "delete pvc") {
		t.Errorf("effet hors image :\n%s", c)
	}
}

// Projet arrêté : seule l'image du StatefulSet change (aucun pod à recréer).
func TestV821ImageK8sArrete419(t *testing.T) {
	e, dir := imageKubectl419(t)
	const oldI, newI = "docker.io/library/debian:12", "docker.io/library/ubuntu:24.04"
	if err := e.ApplyImageChange("cat", "proj", oldI, newI, "", false, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(calls419(dir), "delete pod") {
		t.Errorf("pod recréé pour un projet arrêté :\n%s", calls419(dir))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "image")); string(b) != newI {
		t.Errorf("image %q", b)
	}
}

// Image actuelle du StatefulSet inconnue : refus AVANT tout patch, jeton non consommé, aucune écriture.
func TestV821ImageK8sImageActuelleInconnue419(t *testing.T) {
	e, dir := imageKubectl419(t)
	const newI = "docker.io/library/ubuntu:24.04"
	if err := os.WriteFile(filepath.Join(dir, "image"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tok, _ := e.ImageChangeToken("cat", "proj", newI)
	wrote := false
	err := e.ApplyImageChange("cat", "proj", "", newI, tok, true, true, func() error { wrote = true; return nil }, nil)
	if err == nil || errors.Is(err, ErrImageRolledBack) || wrote || strings.Contains(calls419(dir), "patch") {
		t.Fatalf("refus attendu sans effet : %v, écriture %v\n%s", err, wrote, calls419(dir))
	}
	// le jeton n'a pas été consommé : l'image actuelle redevenue lisible, le même jeton sert
	if werr := os.WriteFile(filepath.Join(dir, "image"), []byte("docker.io/library/debian:12"), 0o644); werr != nil {
		t.Fatal(werr)
	}
	if err := e.ApplyImageChange("cat", "proj", "", newI, tok, true, true, nil, nil); err != nil {
		t.Errorf("jeton consommé par le refus : %v", err)
	}
}

// Délai dépassé : retour arrière dit avec la borne ; double échec (re-patch refusé) : ErrImageNotRestored, jamais « rétablie ».
func TestV821ImageK8sDelaiEtDoubleEchec419(t *testing.T) {
	e, dir := imageKubectl419(t)
	const oldI, slow = "docker.io/library/debian:12", "docker.io/library/lent:1"
	imagePodWait = 100 * time.Millisecond
	tok, _ := e.ImageChangeToken("cat", "proj", slow)
	err := e.ApplyImageChange("cat", "proj", oldI, slow, tok, true, true, nil, nil)
	if !errors.Is(err, ErrImageRolledBack) || !strings.Contains(err.Error(), "délai") {
		t.Fatalf("retour arrière sur délai attendu : %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "image")); string(b) != oldI {
		t.Errorf("image après délai : %q", b)
	}
	// double échec : le re-patch vers l'ancienne image est refusé
	if err := os.WriteFile(filepath.Join(dir, "failold"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tok, _ = e.ImageChangeToken("cat", "proj", slow)
	err = e.ApplyImageChange("cat", "proj", oldI, slow, tok, true, true, nil, nil)
	if !errors.Is(err, ErrImageNotRestored) || errors.Is(err, ErrImageRolledBack) { // (le champ `applied` de la réponse est testé côté ui/desktop)
		t.Fatalf("écart « non rétablie » attendu : %v", err)
	}
}
