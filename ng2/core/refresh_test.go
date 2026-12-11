package core

import (
	"strings"
	"testing"
	"time"
)

func TestForceCloseable(t *testing.T) {
	other := LiveSess{Owner: OwnerInfo{Id: "autre:1:x", At: time.Now()}, Claude: true}
	cases := []struct {
		name    string
		in      ForceInput
		ok      bool
		whyHas  string
		refused bool
	}{
		{"pod disparu", ForceInput{P: ProjInfo{Open: true, HasEnv: true, Dot: SessHere}, Tab: true, K8s: true}, true, "pod k8s n'existe plus", false},
		{"conteneur disparu", ForceInput{P: ProjInfo{HasEnv: true, Dot: SessAnomaly}, Tab: true}, true, "conteneur n'existe plus", false},
		{"en échec", ForceInput{P: ProjInfo{HasEnv: true, CtrKnown: true, Ctr: Found{Failed: true}, Dot: SessAnomaly}}, true, "en échec", false},
		{"session hôte perdue", ForceInput{P: ProjInfo{Open: true, Dot: SessHere}, Tab: true, HostGone: true}, true, "session tmux locale", false},
		{"session vivante", ForceInput{P: ProjInfo{Open: true, HasEnv: true, HasLive: true, Live: LiveSess{Claude: true, Owner: OwnerInfo{Id: LauncherID(), At: time.Now()}}, Dot: SessHere}, Tab: true}, false, "", false},
		{"affiché fermé", ForceInput{P: ProjInfo{HasEnv: true, Dot: SessNone}}, false, "", false},
		{"autre launcher", ForceInput{P: ProjInfo{HasEnv: true, HasLive: true, Live: other, Dot: SessElse}, Tab: true}, false, "", true},
	}
	for _, c := range cases {
		ok, why, refused := ForceCloseable(c.in)
		if ok != c.ok || !strings.Contains(why, c.whyHas) || (refused != "") != c.refused {
			t.Errorf("%s : ok=%v why=%q refused=%q", c.name, ok, why, refused)
		}
	}
}
