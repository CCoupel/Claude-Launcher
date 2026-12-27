package desktop

import (
	"sync"
	"testing"
)

// Revue QA (#463) : snapshotWith ne doit JAMAIS écrire dans le LimitsView rendu par limitsView(), qui est le même pointeur que u.limLast (relu par les autres
// snapshots, sous limMu). Il passe par withUnlisted (copie). Test de non-régression de la mutation « setUnlisted(snap.Limits, rows) » : N snapshotWith en
// parallèle, un projet réservé sans ligne (unlisted = 1), un lecteur concurrent de limLast. Détection : valeur (limLast.Unlisted reste 0) et, sous -race,
// l'écriture non verrouillée.
func TestSnapshotWithDoesNotMutateSharedLimLast463(t *testing.T) {
	h := ub259Start(t)
	u := h.u
	u.limitsFn = func(string) (int, int) { return 30, 5 } // mode serveur : limitsView rend un LimitsView (sinon nil)
	u.proj.mu.Lock()
	if u.proj.disc == nil {
		u.proj.disc = map[string]*userDisc{} // découverte « chaude » : limitsView range son LimitsView dans limLast et le rend (même pointeur)
	}
	u.proj.mu.Unlock()
	u.limMu.Lock()
	u.startRes = map[string]int{"d/cat/ghost": 1} // projet réservé sans ligne dans rows : unlisted = 1
	u.limMu.Unlock()

	stop := make(chan struct{})
	var readers sync.WaitGroup
	readers.Add(1)
	go func() { // autre snapshot : relit limLast sous limMu (comme limitsView)
		defer readers.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			u.limMu.Lock()
			if u.limLast != nil {
				c := *u.limLast
				if c.Unlisted != 0 {
					t.Errorf("limLast partagé modifié : unlisted = %d", c.Unlisted)
					u.limMu.Unlock()
					return // une seule remontée
				}
			}
			u.limMu.Unlock()
		}
	}()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				snap := u.snapshotWith(nil)
				if snap.Limits == nil || snap.Limits.Unlisted != 1 {
					t.Errorf("snapshot : limits = %+v, attendu unlisted = 1", snap.Limits)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(stop)
	readers.Wait()
	u.limMu.Lock()
	last := u.limLast
	u.limMu.Unlock()
	if last == nil {
		t.Fatal("limLast jamais renseigné : la découverte chaude n'a pas été prise en compte")
	}
	if last.Unlisted != 0 {
		t.Errorf("limLast.Unlisted = %d, attendu 0 (le pointeur partagé ne porte jamais unlisted)", last.Unlisted)
	}
}
