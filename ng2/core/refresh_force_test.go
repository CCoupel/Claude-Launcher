package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #158 (LOT-2, 2.1) — tests unitaires de core : lecture forcée, délai minimal de l'usage,
// conditions de la fermeture forcée, nettoyage. Complète refresh_test.go (cas de base).

func hashTree(t *testing.T, root string, skip ...string) map[string]string {
	t.Helper()
	sk := map[string]bool{}
	for _, s := range skip {
		sk[filepath.ToSlash(s)] = true
	}
	m := map[string]string{}
	_ = filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if sk[rel] {
			return nil
		}
		b, _ := os.ReadFile(p)
		h := sha256.Sum256(b)
		m[rel] = hex.EncodeToString(h[:])
		return nil
	})
	return m
}

// Conditions de la fermeture forcée : matrice complète des cas du contrat.
func TestForceCloseableMatrix(t *testing.T) {
	mine := LiveSess{Owner: OwnerInfo{Id: LauncherID(), At: time.Now()}, Claude: true}
	other := LiveSess{Owner: OwnerInfo{Id: "autre-hub:9:y", At: time.Now()}, Claude: true}
	stale := LiveSess{Owner: OwnerInfo{Id: "autre-hub:9:y", At: time.Now().Add(-24 * time.Hour)}, Claude: true}
	cases := []struct {
		name    string
		in      ForceInput
		ok      bool
		whyHas  string
		refused string // fragment attendu ; « - » : aucune raison de refus
	}{
		{"projet fermé sain", ForceInput{P: ProjInfo{Dot: SessNone}}, false, "", "-"},
		{"ouvert, backend en panne", ForceInput{P: ProjInfo{Open: true, HasEnv: true, Backend: "lab", Problems: []Problem{{}}, Dot: SessAnomaly}, Tab: true}, true, "backend injoignable", "-"},
		{"ouvert, conteneur arrêté", ForceInput{P: ProjInfo{Open: true, HasEnv: true, CtrKnown: true, Dot: SessHere}, Tab: true}, true, "conteneur est arrêté", "-"},
		{"ouvert, pod en échec", ForceInput{P: ProjInfo{HasEnv: true, CtrKnown: true, Ctr: Found{Failed: true}, Dot: SessAnomaly}, K8s: true}, true, "pod k8s est en échec", "-"},
		{"conteneur en marche, session perdue", ForceInput{P: ProjInfo{Open: true, HasEnv: true, CtrKnown: true, Ctr: Found{Running: true}, Dot: SessHere}, Tab: true}, true, "session tmux n'existe plus", "-"},
		{"reprise interrompue, hôte", ForceInput{P: ProjInfo{HasSess: true, Dot: SessAnomaly}}, true, "reprise est interrompue", "-"},
		{"launcher courant pilote la session vivante", ForceInput{P: ProjInfo{Open: true, HasEnv: true, HasLive: true, Live: mine, Dot: SessHere}, Tab: true}, false, "", "-"},
		// CRITICAL : jamais si un autre launcher vivant pilote
		{"autre launcher vivant (ouvert ailleurs)", ForceInput{P: ProjInfo{HasEnv: true, HasLive: true, Live: other, Dot: SessElse}}, false, "", "prendre la main"},
		{"autre launcher vivant (lecture seule ici)", ForceInput{P: ProjInfo{Open: true, HasEnv: true, HasLive: true, Live: other, Dot: SessReadOnly}, Tab: true}, false, "", "prendre la main"},
		{"autre launcher, pod disparu mais pilote vivant", ForceInput{P: ProjInfo{Open: true, HasEnv: true, HasLive: true, Live: other, Dot: SessReadOnly}, Tab: true, K8s: true}, false, "", "autre-hub"},
	}
	for _, c := range cases {
		ok, why, refused := ForceCloseable(c.in)
		if ok != c.ok {
			t.Errorf("%s : ok=%v (attendu %v), why=%q refused=%q", c.name, ok, c.ok, why, refused)
		}
		if c.whyHas != "" && !strings.Contains(why, c.whyHas) {
			t.Errorf("%s : why=%q, attendu %q", c.name, why, c.whyHas)
		}
		if c.ok && why == "" {
			t.Errorf("%s : proposée sans raison à afficher", c.name)
		}
		if c.refused == "-" && refused != "" {
			t.Errorf("%s : refus inattendu %q", c.name, refused)
		}
		if c.refused != "-" && !strings.Contains(refused, c.refused) {
			t.Errorf("%s : refused=%q, attendu %q", c.name, refused, c.refused)
		}
	}
	// un propriétaire périmé (launcher disparu) ne bloque pas
	if _, _, refused := ForceCloseable(ForceInput{P: ProjInfo{Open: true, HasEnv: true, HasLive: true, Live: stale, Dot: SessHere}, Tab: true}); refused != "" {
		t.Errorf("propriétaire périmé : refus %q", refused)
	}
}

// Ce que la fermeture forcée annonce : onglet seulement s'il y en a un, session tmux locale pour un
// projet sur l'hôte, pod/conteneur selon le backend ; toujours la marque de sortie propre.
func TestForceItems(t *testing.T) {
	has := func(items []string, frag string) bool {
		for _, i := range items {
			if strings.Contains(i, frag) {
				return true
			}
		}
		return false
	}
	host := ForceItems(ForceInput{P: ProjInfo{}, Tab: true})
	if !has(host, "onglet") || !has(host, "session tmux locale") || !has(host, "marque de sortie propre") || has(host, "conteneur") || has(host, "pod") {
		t.Errorf("hôte avec onglet : %v", host)
	}
	k8s := ForceItems(ForceInput{P: ProjInfo{HasEnv: true, CtrKnown: true}, K8s: true})
	if has(k8s, "onglet") || has(k8s, "session tmux locale") || !has(k8s, "pod k8s") {
		t.Errorf("pod sans onglet : %v", k8s)
	}
	ctr := ForceItems(ForceInput{P: ProjInfo{HasEnv: true, CtrKnown: true}, Tab: true})
	if !has(ctr, "conteneur") || has(ctr, "pod") {
		t.Errorf("conteneur : %v", ctr)
	}
}

// Le cache du diagnostic d'un backend (une minute) est ignoré par ForceDiagnose, et la valeur relue
// le remplace : DiagnoseCached la rend ensuite sans relire. Moteur absent (PATH vide) : aucun appel réel.
func TestForceDiagnoseReplacesCache(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	b := BackendConf{Name: "diag158", Type: "podman"}
	key := backendKey(b)
	diagCache.Lock()
	diagCache.m[key] = diagEntry{time.Now(), []Problem{{What: "sentinelle périmée"}}}
	diagCache.Unlock()
	t.Cleanup(func() { diagCache.Lock(); delete(diagCache.m, key); diagCache.Unlock() })

	if ps := DiagnoseCached(b); len(ps) != 1 || ps[0].What != "sentinelle périmée" {
		t.Fatalf("précondition : le cache frais doit être servi, obtenu %v", ps)
	}
	ps := ForceDiagnose(b)
	for _, p := range ps {
		if strings.Contains(p.What, "sentinelle") {
			t.Fatalf("ForceDiagnose a rendu la valeur du cache : %v", ps)
		}
	}
	if len(ps) == 0 {
		t.Error("moteur absent : un problème était attendu")
	}
	cached := DiagnoseCached(b)
	if len(cached) != len(ps) || (len(ps) > 0 && cached[0].What != ps[0].What) {
		t.Errorf("la valeur relue n'a pas remplacé le cache : %v / %v", cached, ps)
	}
}

// Backend qui ne répond pas (Problems) : fermeture proposée AVEC avertissement ; rien n'est annoncé
// comme arrêté côté conteneur ou pod (l'état réel est inconnu).
func TestForceCloseableWarnsWhenBackendDown(t *testing.T) {
	in := ForceInput{P: ProjInfo{Open: true, HasEnv: true, Backend: "lab", CtrKnown: true, Ctr: Found{Running: true},
		Problems: []Problem{{What: "daemon injoignable"}}, Dot: SessAnomaly}, Tab: true}
	ok, why, refused := ForceCloseable(in)
	if !ok || refused != "" {
		t.Fatalf("ok=%v refused=%q : proposée attendue", ok, refused)
	}
	if !strings.Contains(why, "backend injoignable") || !strings.Contains(why, "tourne peut-être encore") {
		t.Errorf("why = %q, attendu « backend injoignable : le projet tourne peut-être encore »", why)
	}
	for _, it := range ForceItems(in) {
		l := strings.ToLower(it)
		if strings.Contains(l, "conteneur") || strings.Contains(l, "pod") || strings.Contains(l, "arrêt") {
			t.Errorf("ForceItems annonce un arrêt côté backend : %q", it)
		}
	}
}
