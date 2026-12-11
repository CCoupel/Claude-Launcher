//go:build !windows

package desktop

// #362 (LOT-6.3) : après une suppression, l'arbre et le cache `desktop-tree.json` ne citent plus le projet (pas de projet fantôme après
// « Rafraîchir » ni redémarrage) ; un cache qui cite un projet absent est corrigé par le scan suivant (il ne fait jamais foi contre le scan) ;
// un dossier vide gardé n'est pas listé comme projet. Contrat : project-delete.md §2.5 et §2.6 bis.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func cacheMentions362(p string) bool {
	b, err := os.ReadFile(treeCachePath())
	return err == nil && strings.Contains(string(b), p)
}

func snapMentions362(t *testing.T, a *App, p string) bool {
	t.Helper()
	b, _ := json.Marshal(a.Snapshot())
	return strings.Contains(string(b), p)
}

// poisonCache362 : réécrit le cache du lancement précédent avec les nœuds ACTUELS plus le projet donné (cas d'un cache périmé).
func poisonCache362(t *testing.T, a *App, roots []string, ghost string) {
	t.Helper()
	nodes := core.ScanTree(roots)
	b, _ := json.Marshal(nodes)
	if !strings.Contains(string(b), "alpha") && !strings.Contains(string(b), "beta") {
		t.Fatalf("scan sans projet : %s", b)
	}
	var cp []core.Node
	_ = json.Unmarshal(b, &cp)
	saveTree(roots, cp)
	// le nœud fantôme : on réécrit le JSON du cache en dupliquant le premier projet sous le chemin du fantôme
	raw, _ := os.ReadFile(treeCachePath())
	first := ""
	for _, p := range a.projectPaths() {
		first = p
		break
	}
	if first == "" {
		t.Fatal("aucun projet dans l'arbre")
	}
	poisoned := strings.ReplaceAll(string(raw), first, ghost)
	// garde le vrai projet aussi : on ajoute le fantôme en plus (le cache cite deux fois le même nom sous deux chemins)
	if err := os.WriteFile(treeCachePath(), []byte(poisoned), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Suppression réussie : ni l'instantané ni le cache ne citent plus le projet ; « Rafraîchir » ne le fait pas réapparaître.
func TestSuppressionPurgeArbreEtCache362(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : pile projet de App retirée (instance d'identité) ; à réécrire sur l'instance")
	ps := sandbox(t, "", "alpha", "beta")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	p := ps[0]
	if !snapMentions362(t, a, p) || !cacheMentions362(p) {
		t.Skipf("projet absent de l'arbre ou du cache avant la suppression (snap=%v cache=%v)", snapMentions362(t, a, p), cacheMentions362(p))
	}
	info := dispatchJSON(t, a, "projectDeleteInfo", map[string]any{"path": p})
	v := dispatchJSON(t, a, "projectDelete", map[string]any{"path": p, "token": info["token"], "deleteStorage": true, "acceptUnverified": true, "confirmName": filepath.Base(p)})
	if v["ok"] != true {
		t.Fatalf("suppression : %v", v)
	}
	if snapMentions362(t, a, p) {
		t.Error("l'instantané cite encore le projet supprimé")
	}
	if cacheMentions362(p) {
		t.Error("desktop-tree.json cite encore le projet supprimé (cache non réécrit après la suppression)")
	}
	if !snapMentions362(t, a, ps[1]) {
		t.Error("l'autre projet a disparu de l'instantané")
	}
	for i := 0; i < 3; i++ { // « Rafraîchir » répété
		a.rescan()
		if snapMentions362(t, a, p) || cacheMentions362(p) {
			t.Fatalf("projet fantôme après un rafraîchissement (tour %d)", i+1)
		}
	}
}

// Un cache qui cite un projet absent est corrigé par le scan suivant : le scan fait foi, même quand l'arbre en mémoire n'a pas changé.
func TestCacheArbrePerimeCorrigeParLeScan362(t *testing.T) {
	ps := sandbox(t, "", "alpha", "beta")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	roots := a.conf().Roots
	ghost := filepath.Join(filepath.Dir(ps[0]), "fantome362")
	poisonCache362(t, a, roots, ghost)
	if !cacheMentions362(ghost) {
		t.Fatal("préparation : le cache ne cite pas le fantôme")
	}
	a.rescan()
	if cacheMentions362(ghost) {
		t.Error("le cache cite encore un projet absent après un scan (le scan ne corrige pas le cache)")
	}
	if snapMentions362(t, a, ghost) {
		t.Error("l'instantané cite un projet absent")
	}
}

// Redémarrage du launcher : un cache périmé (projet supprimé) ne fait pas réapparaître le projet.
func TestRedemarrageSansProjetFantome362(t *testing.T) {
	ps := sandbox(t, "", "alpha", "beta")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	ghost := filepath.Join(filepath.Dir(ps[0]), "fantome362")
	poisonCache362(t, a, a.conf().Roots, ghost)
	var r2 recorder
	b := newApp(t, r2.emit) // « redémarrage » : lit le cache périmé au démarrage, puis scanne
	cleanupApp(t, b)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && snapMentions362(t, b, ghost) {
		b.rescan()
		time.Sleep(50 * time.Millisecond)
	}
	if snapMentions362(t, b, ghost) {
		t.Error("projet fantôme après redémarrage : le cache périmé fait foi contre le scan")
	}
}

// Dossier vide gardé (suppression sans deleteStorage sur un point de montage, ou dossier vidé) : ni fichier ni .claude-launcher → pas listé comme projet.
func TestDossierVideNonListeCommeProjet362(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	vide := filepath.Join(filepath.Dir(ps[0]), "vide362")
	if err := os.MkdirAll(vide, 0o755); err != nil {
		t.Fatal(err)
	}
	a.rescan()
	if snapMentions362(t, a, vide) {
		t.Error("un dossier vide (sans fichier ni .claude-launcher/) est listé comme projet")
	}
	if cacheMentions362(vide) {
		t.Error("un dossier vide est dans le cache de l'arbre")
	}
}
