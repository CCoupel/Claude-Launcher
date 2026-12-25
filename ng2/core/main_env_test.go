package core

import (
	"claude-launcher-ng2/internal/testguard"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain : la config claude de la session (CLAUDE_CONFIG_DIR, souvent sur le
// stockage partagé) n'est jamais celle des tests — un test qui ne la redéfinit
// pas écrirait dans le vrai cache de consommation commun (usage.go).
func TestMain(m *testing.M) {
	companionCreateWait, companionPollEvery = 3*time.Second, 50*time.Millisecond // création : attente du compagnon courte par défaut (un faux sans compagnon échoue vite, jamais 2 min) ; les tests qui visent l'attente la règlent

	// Effet masquant (#440, I1) : tant que ce drapeau est vrai, tout test de core qui construit une commande sans moteur simulé
	// obtient le repli d'uid au lieu de lire l'objet : le refus I1 n'y est jamais exercé. Seuls les tests dédiés à I1 le remettent à faux
	// (et le restaurent). Le drapeau est global au processus : AUCUN t.Parallel() possible pour ces tests.
	execUIDFallbackForTests = true   // les tests qui construisent des commandes sans moteur simulé n'ont pas d'objet à lire (I1 : les tests dédiés le remettent à faux)
	NoExecSelf = true                // jamais « <binaire de test> version » (#219)
	DisableExternalNetworkForTests() // jamais le réseau réel (garde CI : netguard)
	TestIsolation = true             // écritures de config/secrets hors dossier temporaire refusées (isolation.go)
	os.Setenv(TestIsolationVar, "1") // … aussi dans les sous-processus lancés par les tests
	// résolution DNS des hôtes d'utilisateurs (échec fermé) : jamais le vrai DNS dans les tests — tout nom rend une IP publique
	userHostResolver.Set(func(string) ([]net.IP, error) { return []net.IP{net.ParseIP("93.184.216.34")}, nil })
	d, err := os.MkdirTemp("", "ng2-test-claude-")
	if err != nil {
		panic(err)
	}
	os.Setenv("CLAUDE_CONFIG_DIR", d)
	os.Setenv("CL_IN_CLUSTER", "0") // le conteneur de développement est lui-même un pod : jamais de refus du backend host (#169)
	// pas d'interrogation des vrais moteurs locaux depuis leaderAliveIn
	LocalCtrHosts.Set(func() map[string]bool { return nil })
	// jamais le VRAI podman / docker (#270) : « podman version » crée son stockage overlay (répertoires en mode 000, que le RemoveAll de
	// t.TempDir ne peut pas supprimer) sous le HOME temporaire d'un test — instable selon le runner. Faux moteurs en échec immédiat
	// en tête du PATH (comme ui/desktop et ui/tmux) ET stockage des conteneurs hors de tout dossier temporaire de test.
	if d := testguard.FakeEngines(); d != "" {
		defer os.RemoveAll(d)
	}
	if d := testguard.FakeClaude(); d != "" { // jamais le vrai claude du poste (réseau, #385)
		defer os.RemoveAll(d)
	}
	if os.Getenv("XDG_DATA_HOME") == "" || strings.HasPrefix(os.Getenv("XDG_DATA_HOME"), os.TempDir()+"/Test") {
		os.Setenv("XDG_DATA_HOME", filepath.Join(os.TempDir(), "cl-core-test-data"))
	}
	guard := testguard.Start()
	code := m.Run()
	if !guard() && code == 0 {
		code = 1
	}
	if v := IsolationViolations(); len(v) > 0 && code == 0 { // écriture refusée par la garde, même si l'appelant a ignoré l'erreur
		fmt.Fprintln(os.Stderr, "ISOLATION DES TESTS VIOLÉE :\n  "+strings.Join(v, "\n  "))
		code = 1
	}
	os.RemoveAll(d)
	RemoveTestVaultKey()
	os.Exit(code)
}
