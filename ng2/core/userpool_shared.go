package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Volume partagé d'un pool docker/podman (v7.2.0, #363, décisions P2/P3 ; contracts/user-backends.md §3 « Pools ») : le compagnon est UN pour le pool et voit le stockage de n'importe quelle machine,
// le volume doit donc être partagé. Vérification par un REPÈRE (aucun démarrage de projet) : un conteneur éphémère écrit PROJETS/.cl-companion/id (jeton de 128 bits) sur la 1re machine joignable
// hors drain, un conteneur éphémère en lecture seule le lit sur chaque autre ; même jeton partout = partagé.

// PoolSharedResult : résultat de la vérification.
type PoolSharedResult struct {
	Kind   string // shared | single (une seule machine : conforme d'office) | refused | unreachable (une machine n'a pas répondu : jamais un faux refus)
	Msg    string
	Remedy string
}

// OK : le pool est conforme (partagé, ou une seule machine).
func (r PoolSharedResult) OK() bool { return r.Kind == "shared" || r.Kind == "single" }

var poolRefusals = struct {
	sync.Mutex
	m  map[string]string    // uid|backend → message du refus
	at map[string]time.Time // uid|backend → depuis quand le pool est refusé
}{m: map[string]string{}, at: map[string]time.Time{}}

// poolRefused : le pool de ce moteur est connu non conforme (dernier constat) : état `refused`, aucun compagnon, toutes les actions refusées sauf « Fermer ».
func poolRefused(e Engine) bool {
	if !e.B.IsPool() {
		return false
	}
	poolRefusals.Lock()
	defer poolRefusals.Unlock()
	_, ok := poolRefusals.m[e.B.uid+"|"+e.B.Name]
	return ok
}

// PoolRefusal : message et remède du refus enregistré ("" : pool conforme ou jamais vérifié).
func (e Engine) PoolRefusal() string {
	poolRefusals.Lock()
	defer poolRefusals.Unlock()
	return poolRefusals.m[e.B.uid+"|"+e.B.Name]
}

// PoolRefusedSince : depuis quand le pool est refusé (zéro : conforme).
func (e Engine) PoolRefusedSince() time.Time {
	poolRefusals.Lock()
	defer poolRefusals.Unlock()
	return poolRefusals.at[e.B.uid+"|"+e.B.Name]
}

// PoolRefusedReason : raison de l'état `refused` d'un pool non conforme.
const PoolRefusedReason = "volume non partagé"

// RefreshPoolShared : PoolShared puis mémorisation — refused enregistre le refus (levé au premier constat conforme) ; unreachable ne change rien.
func (e Engine) RefreshPoolShared(ctx context.Context) PoolSharedResult {
	r := e.PoolShared(ctx)
	poolRefusals.Lock()
	switch {
	case r.Kind == "refused":
		k := e.B.uid + "|" + e.B.Name
		if _, was := poolRefusals.m[k]; !was {
			poolRefusals.at[k] = time.Now()
		}
		poolRefusals.m[k] = r.Msg + " : " + r.Remedy
	case r.OK():
		delete(poolRefusals.m, e.B.uid+"|"+e.B.Name)
		delete(poolRefusals.at, e.B.uid+"|"+e.B.Name)
	}
	poolRefusals.Unlock()
	return r
}

// poolMarkWrite : écrit le repère s'il manque, puis le rend (sous l'uid du backend, dans le volume : jamais en root).
const poolMarkWrite = `d=/space/PROJETS/.cl-companion; f=$d/id
mkdir -p "$d" && { [ -s "$f" ] || printf %s "$1" > "$f"; } && head -c 64 "$f"`

// poolMarkRead : lit le repère (volume monté en lecture seule).
const poolMarkRead = `head -c 64 /space/PROJETS/.cl-companion/id 2>/dev/null; true` // repère absent : sortie vide, code 0 (une machine qui ne répond pas échoue au niveau du moteur)

func (e Engine) poolEphemeral(ctx context.Context, h string, readOnly bool, script string, args ...string) (string, error) {
	he := Engine{e.B.At(h)}
	rel, err := he.B.poolSlot()
	if err != nil {
		return "", err
	}
	defer rel()
	uid, gid := e.B.runAs()
	mnt := "type=volume,src=" + e.B.Volume + ",dst=/space"
	if readOnly {
		mnt += ",readonly"
	}
	argv := []string{"run", "--rm", "--network", "none", "--user", fmt.Sprintf("%d:%d", uid, gid), "--cap-drop=ALL", "--mount", mnt, e.companionImage(), "sh", "-c", script, "sh"}
	argv = append(argv, args...)
	b, rerr := readBounded(he.newCmdCtx(ctx, 3*time.Minute, he.cli(argv...)), 256) // 3 min : tirage de l'image
	return strings.TrimSpace(string(b)), rerr
}

// PoolShared : vérifie que le volume du pool est le même sur chaque machine (repère). Une machine : conforme d'office. Une machine qui ne répond pas : « unreachable », jamais « refused ».
func (e Engine) PoolShared(ctx context.Context) PoolSharedResult {
	if !e.B.IsPool() || len(e.B.Hosts) < 2 {
		return PoolSharedResult{Kind: "single"}
	}
	if !volumeNameRE.MatchString(e.B.Volume) {
		return PoolSharedResult{Kind: "unreachable", Msg: "volume du pool non déclaré : vérification impossible"} // la déclaration est validée ailleurs
	}
	var tok [16]byte
	if _, err := rand.Read(tok[:]); err != nil {
		return PoolSharedResult{Kind: "unreachable", Msg: "jeton indisponible"}
	}
	var (
		first, firstID string
		down           = map[string]error{}
		bad            string
	)
	for _, h := range e.B.Hosts {
		m := e.B.machine(h)
		if first == "" {
			if e.B.Drain[h] {
				continue
			}
			id, err := e.poolEphemeral(ctx, h, false, poolMarkWrite, hex.EncodeToString(tok[:]))
			if err != nil || id == "" {
				down[m] = errors.New("pas de réponse")
				continue
			}
			first, firstID = m, id
			continue
		}
		id, err := e.poolEphemeral(ctx, h, true, poolMarkRead)
		if err != nil {
			down[m] = err
			continue
		}
		if id != firstID && bad == "" {
			bad = m
		}
	}
	// les machines sautées (drain, ou répondues avant la 1re) sont relues si le repère a été posé après elles
	if first != "" {
		for _, h := range e.B.Hosts {
			m := e.B.machine(h)
			if m == first || down[m] != nil {
				continue
			}
			if e.B.Drain[h] || hostBefore(e.B.Hosts, h, first, e.B) {
				id, err := e.poolEphemeral(ctx, h, true, poolMarkRead)
				if err != nil {
					down[m] = err
				} else if id != firstID && bad == "" {
					bad = m
				}
			}
		}
	}
	switch {
	case first == "" && len(down) > 0:
		return PoolSharedResult{Kind: "unreachable", Msg: "aucune machine du pool ne répond (" + DownText(down) + ")"}
	case first == "":
		return PoolSharedResult{Kind: "unreachable", Msg: "aucune machine du pool disponible (en drain)"}
	case bad != "":
		return PoolSharedResult{Kind: "refused",
			Msg:    fmt.Sprintf("pool « %s » : le volume « %s » n'est pas partagé entre les machines (%s ne voit pas le repère écrit sur %s)", shortName(e.B.Name), e.B.Volume, bad, first),
			Remedy: "utilise un volume partagé (NFS, MooseFS…) visible à l'identique sur chaque machine"}
	case len(down) > 0:
		return PoolSharedResult{Kind: "unreachable", Msg: DownText(down) + " injoignable(s) : volume partagé non vérifié"}
	}
	return PoolSharedResult{Kind: "shared"}
}

// hostBefore : h précède first dans la liste des machines (déjà passée sans repère à lire).
func hostBefore(hosts []string, h, first string, b BackendConf) bool {
	for _, x := range hosts {
		if b.machine(x) == first {
			return false
		}
		if x == h {
			return true
		}
	}
	return false
}
