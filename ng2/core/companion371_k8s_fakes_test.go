package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LOT-2.1 (#371, cycle 2 : compagnon k8s OOMKilled en boucle sur la QUALIF) — faux kubectl du compagnon, en tête du PATH. État dans $FAKE_KC :
//
//	sts.json        réponse de `get statefulsets -l cl.companion=… -o json` (absent : {"items":[]})
//	pod.json        réponse de `get pod <nom>-0 -o json` (absent : le pod est illisible, code 1)
//	ready           (fichier) le script de démarrage a posé « ready » : `exec` lit le marqueur
//	calls.log       une ligne par appel (arguments après -n/--kubeconfig…)
//
// `create`, `apply`, `scale`, `delete`, `patch` sont journalisés et réussissent : les tests d'état vérifient qu'aucun n'est appelé.
const fakeCompanionKubectlScript = `#!/bin/sh
D="$FAKE_KC"
while [ "$1" = "-n" ] || [ "$1" = "--context" ] || [ "$1" = "--kubeconfig" ]; do shift 2; done
echo "$*" >> "$D/calls.log"
case "$1 $2" in
  "get statefulsets")
    case "$*" in *"-o name"*) echo "statefulset.apps/$(cat "$D/name" 2>/dev/null)"; exit 0;; esac
    if [ -f "$D/sts.json" ]; then cat "$D/sts.json"; else echo '{"items":[]}'; fi ;;
  "get pods")
    if [ -f "$D/pod.err" ]; then cat "$D/pod.err" >&2; exit 1; fi
    if [ -f "$D/pod.json" ]; then cat "$D/pod.json"; else echo '{"items":[]}'; fi ;;
  "exec -i") [ -f "$D/ready" ] && echo ready; exit 0 ;;
  "create -f"|"apply -f") cat > "$D/created.json" ;;
  *) exit 0 ;;
esac
`

// ccK8s : moteur d'un backend k8s d'utilisateur + faux kubectl ; rend le moteur et le dossier d'état.
func ccK8s(t *testing.T) (Engine, string) {
	t.Helper()
	unixOnly(t)
	bin, d := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(fakeCompanionKubectlScript), 0o755); err != nil {
		t.Fatal(err)
	}
	s15Setup(t)
	sp := s15Space(t, ccUID, "backends:\n  k:\n    type: k8s\n    kubeconfig: true\n    namespace: ns-a\n    pvc: pvc-a\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-companion")) // sans kubeconfig du coffre, kubectl n'est jamais lancé (S15)
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("backend k8s de test : %v", err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_KC", d)
	e := Engine{bs[0]}
	_ = os.WriteFile(filepath.Join(d, "name"), []byte(e.CompanionName()), 0o644)
	return e, d
}

// ccK8sSts : pose le StatefulSet du compagnon (1 réplique prête) ; def = valeur de cl.companion.def (vide : celle de la définition courante).
func ccK8sSts(t *testing.T, e Engine, d, def string) { ccK8sStsReady(t, e, d, def, 1) }

// ccK8sStsReady : idem avec le nombre de répliques prêtes (0 : le pod n'est pas encore prêt, juste après la création).
func ccK8sStsReady(t *testing.T, e Engine, d, def string, ready int) {
	t.Helper()
	if def == "" {
		def = e.companionDef(e.companionImage(), true)
	}
	it := map[string]any{
		"metadata": map[string]any{"name": e.CompanionName(),
			"labels":      map[string]string{CompanionLabel: "files", "cl.user": ccUID, "cl.backend": e.B.Name, "cl.companion.def": def},
			"annotations": map[string]string{"cl.image": e.companionImage()}},
		"spec": map[string]any{"replicas": 1}, "status": map[string]any{"readyReplicas": ready},
	}
	b, _ := json.Marshal(map[string]any{"items": []any{it}})
	if err := os.WriteFile(filepath.Join(d, "sts.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// ccK8sPod : pose l'état du conteneur « main » du pod du compagnon ; restarts, dernière fin (« OOMKilled », « Error », « Completed » ou ""), attente (« CrashLoopBackOff » ou "").
func ccK8sPod(t *testing.T, d string, restarts int, last, waiting string) {
	t.Helper()
	ccK8sPodAt(t, d, restarts, last, waiting, time.Now().Add(-time.Minute)) // dernier arrêt : il y a une minute (boucle en cours)
}

// ccK8sPodAt : comme ccK8sPod, avec la date de fin du dernier arrêt (lastState.terminated.finishedAt).
func ccK8sPodAt(t *testing.T, d string, restarts int, last, waiting string, finished time.Time) {
	t.Helper()
	cs := map[string]any{"name": "main", "restartCount": restarts, "state": map[string]any{}, "lastState": map[string]any{}}
	if waiting != "" {
		cs["state"] = map[string]any{"waiting": map[string]any{"reason": waiting}}
	}
	if last != "" {
		cs["lastState"] = map[string]any{"terminated": map[string]any{"reason": last, "exitCode": 137, "finishedAt": finished.UTC().Format(time.RFC3339)}}
	}
	pod := map[string]any{"metadata": map[string]any{"name": UserPodName(CompanionObjName(ccUID, "k"))}, "status": map[string]any{"containerStatuses": []any{cs}}}
	// un autre pod du même filtre (même étiquette) : jamais lu, quel que soit son état
	other := map[string]any{"metadata": map[string]any{"name": "autre-0"}, "status": map[string]any{"containerStatuses": []any{
		map[string]any{"name": "main", "restartCount": 99, "state": map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}}}}}}
	b, _ := json.Marshal(map[string]any{"items": []any{other, pod}})
	if err := os.WriteFile(filepath.Join(d, "pod.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ccK8sCalls(t *testing.T, d string) []string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(d, "calls.log"))
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func ccK8sNoWrite(t *testing.T, d string) {
	t.Helper()
	for _, l := range ccK8sCalls(t, d) {
		for _, v := range []string{"create", "apply", "scale", "delete", "patch", "replace"} {
			if f := strings.Fields(l); len(f) > 0 && f[0] == v {
				t.Errorf("la lecture de l'état ne modifie rien : %q", l)
			}
		}
	}
}

var _ = fmt.Sprint
