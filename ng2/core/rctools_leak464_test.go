package core

import (
	"os/exec"
	"sync"
	"testing"
	"time"
)

// #464 : une tâche de fond d'un autre test (sonde, compagnon) lance « docker » par le PATH pendant la fin de CE test et recrée le journal du faux docker au moment du
// nettoyage (« TempDir RemoveAll cleanup : directory not empty »). rcTools doit neutraliser son faux docker AVANT le nettoyage du dossier.
func TestRcToolsFauxDockerNeutraliseAvantNettoyage464(t *testing.T) {
	for i := 0; i < 8; i++ {
		stop := make(chan struct{})
		var wg sync.WaitGroup
		ok := t.Run("inner", func(t *testing.T) {
			rcTools(t, true)
			for g := 0; g < 4; g++ { // sondes fuyardes : actives jusqu'à la fin du nettoyage
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						select {
						case <-stop:
							return
						default:
							_ = exec.Command("docker", "ps").Run()
						}
					}
				}()
			}
			time.Sleep(20 * time.Millisecond)
		})
		close(stop)
		wg.Wait()
		if !ok {
			t.Fatalf("itération %d : le nettoyage du dossier du faux docker a échoué", i)
		}
	}
}
