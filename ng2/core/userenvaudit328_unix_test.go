//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// F4 : SIGTERM pendant l'installation → policy-rc.d retiré ET le script SORT (le gestionnaire du trap ne laisse pas continuer jusqu'au SIGKILL).
func TestPolicyRcRemovedAndExitOnTerm328F4(t *testing.T) {
	unixOnly(t)
	apt := `exec >/dev/null 2>&1 </dev/null
echo "prc=$(test -e {ROOT}/policy-rc.d && echo yes || echo no)" >> {ROOT}/prc.log
p=$PPID
while [ -n "$p" ] && [ "$p" != 1 ] && [ "$p" != 0 ]; do
  if tr '\0' ' ' < /proc/$p/cmdline 2>/dev/null | grep -q 'cl-boot'; then echo $p > {ROOT}/script.pid; break; fi
  p=$(awk '{print $4}' /proc/$p/stat 2>/dev/null)
done
timeout 15 tail -f /dev/null`
	var root string
	start := time.Now()
	r := run328{pkgs: "jq", extra: []string{"CL_POLICY_RC_PATH={ROOT}/policy-rc.d"}, fakes: map[string]string{"apt-cache": repoFake328, "apt-get": apt}, onRoot: func(b bs313) {
		root = b.root
		go func() { // le conteneur reçoit SIGTERM (docker stop) pendant l'installation
			for i := 0; i < 300; i++ {
				if b, err := os.ReadFile(filepath.Join(root, "script.pid")); err == nil {
					if pid, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil {
						time.Sleep(200 * time.Millisecond)
						_ = syscall.Kill(pid, syscall.SIGTERM)
						return
					}
				}
				time.Sleep(50 * time.Millisecond)
			}
		}()
	}}.do(t)
	if _, err := os.Stat(prcPath328(r)); err == nil {
		t.Error("policy-rc.d resté après SIGTERM")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("le script n'est sorti qu'après %s : le trap TERM ne l'arrête pas", d)
	}
	if ready328(r) {
		t.Error("prêt posé après SIGTERM")
	}
}
