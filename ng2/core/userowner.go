package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// #438 (P2, P3, P4) — l'uid/gid d'un projet est celui que porte son OBJET (étiquette cl.uid) ; un changement d'uid (Mes paramètres, backend) ne l'atteint qu'à l'arrêt, au démarrage suivant,
// où le script de démarrage donne les fichiers au nouvel uid (StorageOwnerMigrate). Jamais par projet : les projets d'un même backend partagent .claude (contrat §0, §7).

var ownerRE = regexp.MustCompile(`^[1-9][0-9]*:[1-9][0-9]*$`)

// legacyRunAs : l'uid que la résolution d'AVANT la v8.2.4 aurait donné (backend propre / plateforme, sinon chart ; Mes paramètres ignoré) — uid réputé d'un objet sans étiquette cl.uid.
func (b BackendConf) legacyRunAs() (uid, gid int64) {
	b.usr = nil
	return b.runAs()
}

func parseUIDLabel(s string) (uid, gid int64, ok bool) {
	a, b, found := strings.Cut(strings.TrimSpace(s), "-")
	if !found {
		return 0, 0, false
	}
	u, e1 := strconv.ParseInt(a, 10, 64)
	g, e2 := strconv.ParseInt(b, 10, 64)
	if e1 != nil || e2 != nil || !validID(u) || !validID(g) {
		return 0, 0, false
	}
	return u, g, true
}

// appliedUID : uid:gid appliqué à l'objet (étiquette cl.uid) ; sans étiquette : résolution d'avant la v8.2.4. ok faux : objet illisible.
func (e Engine) appliedUID(obj string) (uid, gid int64, ok bool) {
	var out []byte
	var err error
	if e.B.K8s() {
		out, err = e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.metadata.labels.cl\.uid}`), 64)
	} else {
		out, err = e.output(e.cmdD(userReadTimeout, "inspect", "-f", `{{index .Config.Labels "`+userUIDLabel+`"}}`, obj), 64)
	}
	if err != nil {
		return 0, 0, false
	}
	if u, g, good := parseUIDLabel(string(out)); good {
		return u, g, true
	}
	u, g := e.B.legacyRunAs()
	return u, g, true
}

type uidCacheEntry struct {
	uid, gid int64
	exp      time.Time
}

var uidCache sync.Map // backend|uid|objet → uidCacheEntry (quelques secondes : un exec ne relit pas l'objet à chaque appel)

func (e Engine) uidCacheKey(obj string) string {
	u, g := e.B.runAs() // l'uid désiré fait partie de la clé : un réglage qui change ne réutilise pas une lecture faite avec un autre
	return fmt.Sprintf("%s|%s|%s|%d:%d", e.B.uid, e.B.Name, obj, u, g)
}

// invalidateUID : l'uid appliqué à l'objet vient de changer (patch, recréation).
func (e Engine) invalidateUID(obj string) { uidCache.Delete(e.uidCacheKey(obj)) }

// execUID : uid:gid d'exécution (exec, terminaux, opérations) d'un projet = celui APPLIQUÉ à son objet, jamais l'uid désiré (RS4). Illisible : ok faux (I1), jamais l'uid désiré.
func (e Engine) execUID(obj string) (uid, gid int64, ok bool) {
	if !e.B.owned() || obj == "" {
		u, g := e.B.runAs()
		return u, g, true
	}
	k := e.uidCacheKey(obj)
	if v, ok := uidCache.Load(k); ok {
		if c := v.(uidCacheEntry); time.Now().Before(c.exp) {
			return c.uid, c.gid, true
		}
	}
	u, g, ok := e.appliedUID(obj)
	if !ok {
		if execUIDFallbackForTests {
			u, g := e.B.runAs()
			return u, g, true
		}
		return -1, -1, false // jamais un repli sur l'uid désiré : l'appelant échoue de façon nommée (I1)
	}
	uidCache.Store(k, uidCacheEntry{u, g, time.Now().Add(5 * time.Second)})
	return u, g, true
}

// companionUID : uid:gid sous lequel le compagnon opère sur le dossier d'un projet (#444) = celui APPLIQUÉ à l'objet du projet (RS4), jamais l'uid désiré : un projet pas encore migré reste à
// l'ancien uid jusqu'à son ouverture, et la garde du compagnon exige que le dossier appartienne à l'uid d'exécution. Objet absent (dossier sans conteneur) : rien n'est appliqué, l'uid désiré.
// Lecture impossible : refus nommé (I1), jamais un repli sur l'uid désiré.
func (e Engine) companionUID(cat, proj string) (uid, gid int64, err error) {
	obj := e.ObjectName(cat, proj)
	if u, g, ok := e.execUID(obj); ok {
		return u, g, nil
	}
	if objs, lerr := e.listObjects(); lerr == nil {
		found := false
		for _, o := range objs {
			found = found || o.Name == obj
		}
		if !found {
			u, g := e.B.runAs()
			return u, g, nil
		}
	}
	return 0, 0, e.companionErr(errors.New(errUIDUnreadable))
}

// execUIDFallbackForTests : tests seulement (TestMain) — repli sur l'uid désiré quand aucun objet n'est lisible. Jamais vrai en production (I1).
var execUIDFallbackForTests bool

// errUIDUnreadable : l'uid appliqué à un projet n'a pas pu être lu (I1) — les commandes qui en dépendent échouent avec ce message plutôt que de s'exécuter sous l'uid désiré.
const errUIDUnreadable = "utilisateur appliqué au conteneur illisible : réessaie dans un instant (aucune commande n'est lancée sous un autre utilisateur)"

// ownerHolders : les projets EN MARCHE de cette identité sur ce backend (hors obj) dont l'uid appliqué diffère de (uid, gid). ok faux : lecture impossible.
func (e Engine) ownerHolders(obj string, uid, gid int64) (names []string, ok bool) {
	objs, err := e.listObjects()
	if err != nil {
		return nil, false
	}
	for _, o := range objs {
		if o.Name == obj || o.Labels["cl.user"] != e.B.uid {
			continue
		}
		ap, rok := e.readApplied(o.Name)
		if !rok {
			return nil, false
		}
		if !ap.Running {
			continue
		}
		u, g, good := parseUIDLabel(ap.UID)
		if !good {
			u, g = e.B.legacyRunAs()
		}
		if u != uid || g != gid {
			names = append(names, o.Labels["cl.category"]+"/"+o.Labels["cl.project"])
		}
	}
	sort.Strings(names)
	return names, true
}

// applyUserOwner : un projet ARRÊTÉ dont l'objet porte un autre uid que l'uid effectif le reçoit avant son démarrage (contrat §7). Refus nommé, rien modifié, tant qu'un autre projet du même backend tourne avec
// l'ancien uid. k8s : patch du gabarit (script du nouvel uid, étiquette cl.uid, CL_PREV_OWNER) ; docker/podman : recréation (CL_PREV_OWNER dans l'environnement). Lecture impossible : rien n'est changé.
func (e Engine) applyUserOwner(cat, name, obj string, running bool, log io.Writer) error {
	if running {
		return nil
	}
	au, ag, ok := e.appliedUID(obj)
	if !ok {
		return nil
	}
	wu, wg := e.B.runAs()
	if au == wu && ag == wg {
		return nil
	}
	holders, hok := e.ownerHolders(obj, wu, wg)
	if !hok {
		e.resAudit("project.owner", cat, name, map[string]string{"action": "deferred", "reason": "unreadable"}) // comme F1 (#436) : une trace, jamais seulement le journal
		fmt.Fprintf(log, "  utilisateur du conteneur : lecture des autres projets impossible, changement d'utilisateur reporté\n")
		return nil
	}
	if len(holders) > 0 {
		verb := "tourne"
		if len(holders) > 1 {
			verb = "tournent"
		}
		return fmt.Errorf("%s %s encore avec l'utilisateur %d:%d sur le backend %s ; les projets d'un même backend partagent .claude. Arrête-les, puis rouvre %s/%s.",
			strings.Join(holders, ", "), verb, au, ag, shortName(e.B.Name), cat, name)
	}
	prev := fmt.Sprintf("%d:%d", au, ag)
	fmt.Fprintf(log, "  utilisateur du conteneur : %s → %d:%d (les fichiers passent au nouvel utilisateur au démarrage)\n", prev, wu, wg)
	if e.B.K8s() {
		applied, err := e.patchUserOwner(obj, prev, wu, wg)
		if err != nil {
			return err
		}
		if !applied {
			return nil
		}
	} else {
		e2 := e
		e2.B.prevOwner = prev
		if err := e2.recreateUserCtr(cat, name, obj, false, log); err != nil {
			if errors.Is(err, errRecreateRunning) { // démarré ailleurs : rien n'est appliqué, ni invalidation ni audit
				return nil
			}
			return errors.New("utilisateur du conteneur non appliqué : " + ScrubMessage(err.Error()))
		}
	}
	e.invalidateUID(obj)
	e.resAudit("project.owner", cat, name, map[string]string{"action": "apply", "from": prev, "to": fmt.Sprintf("%d:%d", wu, wg)})
	return nil
}

// patchUserOwner (k8s) : gabarit du StatefulSet — script du nouvel uid, annotation cl.boot, étiquette cl.uid (objet et gabarit), CL_PREV_OWNER ; précondition resourceVersion.
func (e Engine) patchUserOwner(obj, prev string, uid, gid int64) (applied bool, err error) {
	rv, stopped, ok := e.k8sStoppedRV(obj)
	if !ok {
		return false, ErrSecUnverifiable
	}
	if !stopped { // démarré entre-temps : rien n'est modifié, rien n'est dit appliqué
		return false, nil
	}
	script := UserBootstrapScript(int(uid), int(gid))
	want := bootHash(script)
	uidLabel := fmt.Sprintf("%d-%d", uid, gid)
	patch, _ := json.Marshal(map[string]any{
		"metadata": map[string]any{"resourceVersion": rv, "annotations": map[string]string{"cl.boot": want}, "labels": map[string]string{userUIDLabel: uidLabel}},
		"spec": map[string]any{"template": map[string]any{
			"metadata": map[string]any{"annotations": map[string]string{"cl.boot": want}, "labels": map[string]string{userBootLabel: userBootVersion, userUIDLabel: uidLabel}},
			"spec": map[string]any{"containers": []map[string]any{{"name": "main", "command": []string{"sh", "-c", script},
				"env":             []map[string]string{{"name": "CL_PREV_OWNER", "value": prev}},
				"securityContext": map[string]any{"allowPrivilegeEscalation": true}}}},
		}},
	})
	if out, err := combinedOut(e.kcmd("patch", "statefulset", obj, "-p", string(patch))); err != nil {
		if strings.Contains(string(out), "the object has been modified") || strings.Contains(string(out), "Conflict") {
			return false, errors.New("utilisateur du conteneur non appliqué : le projet a changé pendant la mise à jour, réessaie")
		}
		return false, errors.New("utilisateur du conteneur non appliqué : le cluster a refusé la mise à jour du projet (" + ScrubMessage(firstLine(string(out), err)) + ")")
	}
	return true, nil
}
