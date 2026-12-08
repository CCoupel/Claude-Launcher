package core

import (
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
	if _, err := time.Parse(time.RFC3339, st.RetryAt); err != nil {
		t.Errorf("retryAt RFC3339 attendu (prochain constat), vu %q : %v", st.RetryAt, err)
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
