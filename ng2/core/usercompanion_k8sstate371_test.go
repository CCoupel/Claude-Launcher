package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LOT-2.1 (#371, cycle 2) — état k8s du compagnon d'après le pod : un compagnon tué en boucle (OOMKilled) n'est JAMAIS « en démarrage » sans fin.

func TestCompanionK8sOOMKilledEnBoucleEstEnErreurNommee(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sSts(t, e, d, "")
	ccK8sPod(t, d, 5, "OOMKilled", "CrashLoopBackOff")
	st := e.RefreshCompanionState(ccCtx(t))
	if st.Kind != "error" || st.ErrKind != "crashloop" {
		t.Fatalf("5 redémarrages OOMKilled : error/crashloop attendu, vu %+v", st)
	}
	for _, want := range []string{"OOMKilled", "mémoire"} {
		if !strings.Contains(st.Msg, want) {
			t.Errorf("message de cause : %q attendu dans %q", want, st.Msg)
		}
	}
	if st.RetryAt != "" {
		t.Errorf("aucun « nouvel essai » n'est promis pour une boucle (aucune action automatique) : retryAt = %q", st.RetryAt)
	}
	if _, err := time.Parse(time.RFC3339, st.Since); err != nil {
		t.Errorf("since RFC3339 attendu, vu %q : %v", st.Since, err)
	}
	if st.Usable() {
		t.Error("un compagnon en boucle n'est pas utilisable")
	}
	if st.Refusal() == "" {
		t.Error("les opérations sont refusées avec une cause nommée")
	}
	ccK8sNoWrite(t, d)
}

func TestCompanionK8sSeuilsDeLaBoucle(t *testing.T) {
	cas := []struct {
		nom      string
		restarts int
		last     string
		waiting  string
		loop     bool
	}{
		{"2 redémarrages OOMKilled : pas encore une boucle", 2, "OOMKilled", "", false},
		{"3 redémarrages OOMKilled : boucle", 3, "OOMKilled", "", true},
		{"3 redémarrages et attente CrashLoopBackOff : boucle", 3, "", "CrashLoopBackOff", true},
		{"4 redémarrages, dernière fin Error : boucle sans mention de mémoire", 4, "Error", "", true},
		{"5 redémarrages mais fins normales (Completed) : pas une boucle", 5, "Completed", "", false},
		{"aucun redémarrage : démarrage normal", 0, "", "", false},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			e, d := ccK8s(t)
			ccK8sSts(t, e, d, "")
			ccK8sPod(t, d, c.restarts, c.last, c.waiting)
			st := e.RefreshCompanionState(ccCtx(t))
			if c.loop {
				if st.Kind != "error" || st.ErrKind != "crashloop" || st.Msg == "" {
					t.Fatalf("boucle attendue (error/crashloop avec cause), vu %+v", st)
				}
				if c.last != "OOMKilled" && strings.Contains(st.Msg, "mémoire") {
					t.Errorf("la mémoire n'est nommée que pour OOMKilled : %q", st.Msg)
				}
				if st.Kind == "starting" {
					t.Error("jamais « en démarrage » sans fin")
				}
				return
			}
			if st.Kind != "starting" {
				t.Errorf("hors boucle (marqueur « ready » absent) : starting attendu, vu %+v", st)
			}
		})
	}
}

// Pod illisible (kubectl échoue) : l'état reste « starting », pas d'erreur inventée.
func TestCompanionK8sPodIllisibleResteEnDemarrage(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sSts(t, e, d, "") // pas de pod.json : `get pod` échoue
	if st := e.RefreshCompanionState(ccCtx(t)); st.Kind != "starting" {
		t.Errorf("pod illisible : starting attendu, vu %+v", st)
	}
	ccK8sNoWrite(t, d)
}

// Sortie de la boucle : le pod ne redémarre plus et le marqueur est posé → en marche ; l'état d'erreur ne reste pas collé.
func TestCompanionK8sSortieDeBoucle(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sSts(t, e, d, "")
	ccK8sPod(t, d, 6, "OOMKilled", "CrashLoopBackOff")
	if st := e.RefreshCompanionState(ccCtx(t)); st.ErrKind != "crashloop" {
		t.Fatalf("boucle attendue d'abord : %+v", st)
	}
	ccK8sPod(t, d, 0, "", "")
	ccTouch(t, d, "ready")
	st := e.RefreshCompanionState(ccCtx(t))
	if st.Kind != "running" || st.ErrKind != "" {
		t.Errorf("après correction : running attendu, vu %+v", st)
	}
}

// Une définition posée avant la hausse des ressources est obsolète : la réconciliation la recrée (StatefulSet mis à jour, jamais le volume).
func TestCompanionK8sAncienneDefinitionObsolete(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sSts(t, e, d, "1.anciennedef")
	ccK8sPod(t, d, 0, "", "")
	ccTouch(t, d, "ready")
	if !e.companionObsolete("1.anciennedef", e.companionImage()) {
		t.Fatal("l'ancienne définition (ressources 200m/128Mi) doit être obsolète")
	}
	if e.companionObsolete(e.companionDef(e.companionImage(), true), e.companionImage()) {
		t.Error("la définition courante n'est pas obsolète")
	}
	for _, l := range ccK8sCalls(t, d) {
		if strings.Contains(l, "pvc") && (strings.HasPrefix(l, "delete") || strings.Contains(l, "delete pvc")) {
			t.Errorf("une recréation ne touche jamais le volume : %q", l)
		}
	}
}

// Migration k8s : un StatefulSet à l'ancien nom « cl-<h8>-files » (QUALIF 7.2.0.1), reconnu par ses étiquettes, est supprimé et remplacé par le nouveau nom ;
// jamais deux compagnons, jamais le volume.
func TestCompanionK8sAncienNomRemplace(t *testing.T) {
	e, d := ccK8s(t)
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	old := legacyCompanionName(ccUID)
	if old == e.CompanionName() {
		t.Fatal("le nouveau nom doit différer de l'ancien")
	}
	it := map[string]any{
		"metadata": map[string]any{"name": old, "labels": map[string]string{CompanionLabel: "files", "cl.user": ccUID, "cl.backend": e.B.Name, "cl.companion.def": "1.aaaaaaaaaaaa"}},
		"spec":     map[string]any{"replicas": 1}, "status": map[string]any{"readyReplicas": 1},
	}
	b, _ := json.Marshal(map[string]any{"items": []any{it}})
	if err := os.WriteFile(filepath.Join(d, "sts.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	ccK8sPod(t, d, 0, "", "")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatalf("réconciliation : %v", err)
	}
	var deleted bool
	for _, l := range ccK8sCalls(t, d) {
		f := strings.Fields(l)
		if len(f) > 0 && f[0] == "delete" {
			if strings.Contains(l, "pvc") || strings.Contains(l, "persistentvolume") {
				t.Errorf("jamais le volume : %q", l)
			}
			if strings.Contains(l, old) {
				deleted = true
			}
		}
	}
	if !deleted {
		t.Errorf("l'ancien StatefulSet %s doit être supprimé : %v", old, ccK8sCalls(t, d))
	}
	m, err := os.ReadFile(filepath.Join(d, "created.json"))
	if err != nil || !strings.Contains(string(m), `"name":"`+e.CompanionName()+`"`) {
		t.Errorf("le compagnon au nouveau nom %s doit être créé (manifeste reçu : %q, %v)", e.CompanionName(), m, err)
	}
}

// Faux positif durable : restartCount ne redescend jamais ; un pod sain (prêt) dont le dernier arrêt est ANCIEN n'est pas une boucle.
func TestCompanionK8sPodSainAncienRedemarrageResteRunning(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sSts(t, e, d, "")
	ccK8sPodAt(t, d, 7, "OOMKilled", "", time.Now().Add(-3*time.Hour))
	ccTouch(t, d, "ready")
	st := e.RefreshCompanionState(ccCtx(t))
	if st.Kind != "running" || st.ErrKind != "" {
		t.Fatalf("pod sain, 7 redémarrages anciens : running attendu, vu %+v", st)
	}
	if !st.Usable() {
		t.Error("un pod sain est utilisable")
	}
	// récent (3 min) : la boucle est en cours, même sans CrashLoopBackOff affiché
	ccK8sPodAt(t, d, 7, "OOMKilled", "", time.Now().Add(-3*time.Minute))
	if st := e.RefreshCompanionState(ccCtx(t)); st.ErrKind != "crashloop" {
		t.Errorf("arrêt récent : crashloop attendu, vu %+v", st)
	}
	// CrashLoopBackOff en cours : boucle quelle que soit la date
	ccK8sPodAt(t, d, 7, "OOMKilled", "CrashLoopBackOff", time.Now().Add(-3*time.Hour))
	if st := e.RefreshCompanionState(ccCtx(t)); st.ErrKind != "crashloop" {
		t.Errorf("CrashLoopBackOff : crashloop attendu, vu %+v", st)
	}
}

// Lecture du pod refusée (droit « get pods » manquant, Forbidden) : « starting » avec la cause nommée, jamais silencieux.
func TestCompanionK8sPodIllisibleNommeLeDroit(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sSts(t, e, d, "")
	if err := os.WriteFile(filepath.Join(d, "pod.err"), []byte(`Error from server (Forbidden): pods is forbidden: User "u" cannot list resource "pods"`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := e.RefreshCompanionState(ccCtx(t))
	if st.Kind != "starting" || !strings.Contains(st.Msg, "get pods") {
		t.Errorf("starting + « get pods » nommé attendu, vu %+v", st)
	}
}

// #372 point 2 : juste après la création, le StatefulSet existe mais son pod pas encore (NotFound / liste vide) : « starting » SANS message de droit manquant.
func TestCompanionK8sPodPasEncoreCreeSansFauxMessageDeDroit(t *testing.T) {
	e, d := ccK8s(t)
	ccK8sStsReady(t, e, d, "", 0) // replicas 1, aucune réplique prête, aucun pod
	st := e.RefreshCompanionState(ccCtx(t))
	if st.Kind != "starting" {
		t.Fatalf("pod pas encore créé : starting attendu, vu %+v", st)
	}
	for _, bad := range []string{"get pods", "illisible", "droit"} {
		if strings.Contains(st.Msg, bad) {
			t.Errorf("message %q inventé pour un pod simplement pas encore créé : %q", bad, st.Msg)
		}
	}
	// le pod apparaît (pas encore prêt) : toujours « starting » sans message
	ccK8sPod(t, d, 0, "", "")
	if st := e.RefreshCompanionState(ccCtx(t)); st.Kind != "starting" || st.Msg != "" {
		t.Errorf("pod créé, pas prêt : starting sans message attendu, vu %+v", st)
	}
}
