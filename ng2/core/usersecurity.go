package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Prise en compte des droits des conteneurs par le constructeur dédié (#436, contracts/container-security.md §5-§7).

// apparmorAnnotation : annotation du gabarit de pod pour AppArmor (API < 1.30).
const apparmorAnnotation = "container.apparmor.security.beta.kubernetes.io/main"

// secOptArgs : options docker/podman du profil (hors capacités) puis l'étiquette cl.sec ; le profil base n'ajoute que l'étiquette.
func secOptArgs(p SecProfile) []string {
	c := p.Canon()
	var out []string
	if c.Seccomp == SecUnconfined {
		out = append(out, "--security-opt=seccomp=unconfined")
	}
	if c.AppArmor == SecUnconfined {
		out = append(out, "--security-opt=apparmor=unconfined", "--security-opt=label=disable")
	}
	return append(out, "--label=cl.sec="+c.Fingerprint())
}

// ── version de l'API k8s (champ appArmorProfile ou annotation) ────────────────────────────────────

var (
	apiMinorMu    sync.Mutex
	apiMinorCache = map[string]apiMinorEntry{}
)

type apiMinorEntry struct {
	minor int
	at    time.Time
}

// apparmorField : le serveur d'API accepte le champ securityContext.appArmorProfile (1.30 ou plus). Version illisible : faux (annotation, jamais les deux).
func (e Engine) apparmorField() bool {
	key := e.B.uid + "|" + e.B.Name + "|" + e.B.Namespace
	apiMinorMu.Lock()
	c, ok := apiMinorCache[key]
	apiMinorMu.Unlock()
	if ok && time.Since(c.at) < 10*time.Minute {
		return c.minor >= 30
	}
	minor := 0
	readOK := false
	out, err := e.output(e.kcmdD(userReadTimeout, "version", "-o", "json"), 8<<10)
	if err == nil {
		var v struct {
			Server struct {
				Major string `json:"major"`
				Minor string `json:"minor"`
			} `json:"serverVersion"`
		}
		if json.Unmarshal(out, &v) == nil && strings.TrimSpace(v.Server.Major) == "1" {
			digits := strings.TrimRight(strings.TrimSpace(v.Server.Minor), "+")
			if n, nerr := strconv.Atoi(digits); nerr == nil {
				minor = n
				readOK = true
			}
		}
	}
	if !readOK {
		return false // échec de lecture : jamais mis en cache, la prochaine demande relit
	}
	apiMinorMu.Lock()
	apiMinorCache[key] = apiMinorEntry{minor: minor, at: time.Now()}
	apiMinorMu.Unlock()
	return minor >= 30
}

// ── PSA ───────────────────────────────────────────────────────────────────────────────────────

var psaLevelRE = regexp.MustCompile(`violates PodSecurity "([a-z]+)`)

// secRightsList : « SYS_ADMIN, seccomp Unconfined… » — droits du profil au-delà de la base, pour les messages.
func secRightsList(p SecProfile) string {
	c := p.Canon()
	parts := append([]string{}, c.Caps...)
	if c.Seccomp == SecUnconfined {
		parts = append(parts, "seccomp Unconfined")
	}
	if c.AppArmor == SecUnconfined {
		parts = append(parts, "AppArmor Unconfined")
	}
	if len(parts) == 0 {
		return "base"
	}
	return strings.Join(parts, ", ")
}

// PSARefusalMessage : refus nommé d'un namespace dont le niveau PodSecurity est trop strict pour le profil (contrat §7.4).
func PSARefusalMessage(ns, level string, p SecProfile) string {
	if level == "restricted" {
		return fmt.Sprintf("le namespace %s applique le profil PodSecurity « restricted » : le démarrage d'un projet exige au moins « baseline » (démarrage en root du bootstrap).", ns)
	}
	if level == "" {
		level = "baseline"
	}
	need := p.PSA()
	return fmt.Sprintf("le namespace %s applique le profil PodSecurity « %s » : les droits accordés à ce compte (%s) exigent « %s ». "+
		"À faire par l'administrateur du cluster : kubectl label namespace %s pod-security.kubernetes.io/enforce=%s --overwrite ; "+
		"ou réduire les droits (Administration › Comptes, ou Plateforme en mode poste).", ns, level, secRightsList(p), need, ns, need)
}

// explainApply : refus d'admission rendu par kubectl, nommé d'après le profil du backend (ExplainApplyError pour « restricted »).
func (e Engine) explainApply(out string) error {
	if m := psaLevelRE.FindStringSubmatch(out); m != nil && (m[1] == "baseline" || m[1] == "restricted") {
		return errors.New(PSARefusalMessage(e.B.Namespace, m[1], e.B.secProfile()))
	}
	return ExplainApplyError(out)
}

// psaRefusalSince : un évènement FailedCreate « violates PodSecurity » du StatefulSet, daté d'après since. Droit « events list » absent ou lecture impossible : "" (jamais un refus sur un doute).
func (e Engine) psaRefusalSince(ctx context.Context, obj string, since time.Time) string {
	out, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.kubectl("get", "events", "--field-selector",
		"involvedObject.kind=StatefulSet,involvedObject.name="+obj+",reason=FailedCreate", "-o", "json")), maxListOut)
	if err != nil {
		return ""
	}
	var ev struct {
		Items []struct {
			Message        string `json:"message"`
			LastTimestamp  string `json:"lastTimestamp"`
			EventTime      string `json:"eventTime"`
			FirstTimestamp string `json:"firstTimestamp"`
		} `json:"items"`
	}
	if json.Unmarshal(out, &ev) != nil {
		return ""
	}
	for _, it := range ev.Items {
		m := psaLevelRE.FindStringSubmatch(it.Message)
		if m == nil {
			continue
		}
		var at time.Time
		for _, ts := range []string{it.LastTimestamp, it.EventTime, it.FirstTimestamp} {
			if t, perr := time.Parse(time.RFC3339Nano, ts); perr == nil {
				at = t
				break
			}
		}
		if at.IsZero() || at.Before(since.Add(-2*time.Second)) { // évènement d'une tentative précédente : ignoré
			continue
		}
		return PSARefusalMessage(e.B.Namespace, m[1], e.B.secProfile())
	}
	return ""
}

// podPresent : le pod du projet existe (k8s). Lecture impossible : vrai (jamais de refus sur un doute).
func (e Engine) podPresent(ctx context.Context, obj string) bool {
	_, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.kubectl("get", "pod/"+UserPodName(obj), "-o", "name")), 256)
	return err == nil
}

// NamespaceEnforce : niveau PodSecurity « enforce » du namespace du backend (k8s). readable faux : droit absent ou lecture impossible (« non vérifiable »).
// level vide avec readable vrai : aucun label (niveau par défaut du cluster, inconnu).
func NamespaceEnforce(b BackendConf) (level string, readable bool) {
	if !b.K8s() || b.Namespace == "" {
		return "", false
	}
	e := Engine{b}
	out, err := runQuiet(15*time.Second, e.kubectl("get", "namespace", b.Namespace, "-o", `jsonpath={.metadata.labels.pod-security\.kubernetes\.io/enforce}`)...)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(out), true
}

// PSAAdmits : le niveau enforce du namespace laisse passer un pod qui exige le niveau need (baseline | privileged).
func PSAAdmits(enforce, need string) bool {
	switch enforce {
	case PSAPrivileged:
		return true
	case PSABaseline:
		return need == PSABaseline
	}
	return false // restricted : refuse le démarrage root du bootstrap
}

// psaStep : étape « sécurité du namespace » de backendTest (k8s) — avertissement nommé, jamais un refus.
func psaStep(b BackendConf) TestStep {
	level, ok := NamespaceEnforce(b)
	p := b.secProfile()
	switch {
	case !ok:
		return TestStep{Label: "PodSecurity du namespace", Warn: true, Detail: "non vérifiable : le niveau PodSecurity de " + b.Namespace + " n'est pas lisible avec ce compte"}
	case level == "":
		return TestStep{Label: "PodSecurity du namespace", Warn: true, Detail: "non vérifiable : " + b.Namespace + " ne porte pas de label enforce (niveau par défaut du cluster)"}
	case !PSAAdmits(level, p.PSA()):
		return TestStep{Label: "PodSecurity du namespace", Warn: true, Detail: PSARefusalMessage(b.Namespace, level, p)}
	}
	return userStep("PodSecurity du namespace "+b.Namespace+" : "+level, true, "", "")
}

// ── prise en compte au démarrage (contrat §7.2) ───────────────────────────────────────────────

// secObjFP : empreinte cl.sec de l'objet (vide : absente, réputée base). ok faux : illisible (jamais d'action sur un doute).
func (e Engine) secObjFP(obj string) (fp string, ok bool) {
	var out []byte
	var err error
	if e.B.K8s() {
		out, err = e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.metadata.annotations.cl\.sec}`), 256)
	} else {
		out, err = e.output(e.cmdD(userReadTimeout, "inspect", "-f", `{{index .Config.Labels "cl.sec"}}`, obj), 256)
	}
	if err != nil {
		return "", false
	}
	fp = strings.TrimSpace(string(out))
	if !secFPRE.MatchString(fp) { // pas une empreinte (étiquette absente ou forme inattendue) : réputé base
		fp = ""
	}
	return fp, true
}

var secFPRE = regexp.MustCompile(`^[0-9a-f]{12}$`)

// ErrSecUnverifiable : les droits du conteneur ne peuvent pas être vérifiés (état illisible) : le démarrage est refusé plutôt que de garder d'éventuels droits retirés.
var ErrSecUnverifiable = errors.New("droits du conteneur non vérifiables : l'état du projet est illisible, réessaie dans un instant")

// secUnverifiable : audit (échec, action unreadable) + ligne de journal du démarrage ; rend le refus nommé.
func (e Engine) secUnverifiable(cat, name string, log io.Writer) error {
	secAudit(AuditEntry{User: e.B.uid, Method: "container.security", Target: e.B.uid, Project: cat + "/" + name, OK: false, Err: "error",
		Extra: map[string]string{"backend": e.B.Name, "action": "unreadable"}})
	if log != nil {
		fmt.Fprintf(log, "  droits du conteneur non vérifiables (état de l'objet illisible)\n")
	}
	return ErrSecUnverifiable
}

// k8sStoppedRV : réplique du StatefulSet (0 = arrêté) et resourceVersion lues d'un seul appel. ok faux : illisible.
func (e Engine) k8sStoppedRV(obj string) (rv string, stopped, ok bool) {
	out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", "jsonpath={.spec.replicas}|{.metadata.resourceVersion}"), 128)
	if err != nil {
		return "", false, false
	}
	rep, rv, found := strings.Cut(strings.TrimSpace(string(out)), "|")
	if !found || rv == "" || strings.ContainsAny(rv, " \"\\\n") {
		return "", false, false
	}
	return rv, rep == "0", true
}

// objRunningRetry : objRunning avec un nouvel essai ; ok faux : illisible deux fois.
func (e Engine) objRunningRetry(obj string) (running, ok bool) {
	if running, ok = e.objRunning(obj); ok {
		return running, true
	}
	time.Sleep(secRetryDelay)
	return e.objRunning(obj)
}

// secRetryDelay : attente avant le second essai d'une lecture d'état (erreur transitoire) ; variable pour les tests.
var secRetryDelay = 300 * time.Millisecond

// objRunning : l'objet a un pod ou un conteneur en marche (k8s : réplique ≠ 0 ; docker/podman : State.Running). ok faux : illisible.
func (e Engine) objRunning(obj string) (running, ok bool) {
	if e.B.K8s() {
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", "jsonpath={.spec.replicas}"), 64)
		if err != nil {
			return false, false
		}
		rep := strings.TrimSpace(string(out))
		return rep != "0" && rep != "", true
	}
	out, err := e.output(e.cmdD(userReadTimeout, "inspect", "-f", "{{.State.Running}}", obj), 64)
	if err != nil {
		return false, false
	}
	return strings.TrimSpace(string(out)) == "true", true
}

// secAuditProject : ligne container.security (profil autre que la base seulement).
func (e Engine) secAuditProject(cat, name, action string, p SecProfile) {
	if p.IsBase() {
		return
	}
	secAudit(AuditEntry{User: e.B.uid, Method: "container.security", Target: e.B.uid, Project: cat + "/" + name, OK: true,
		Extra: map[string]string{"backend": e.B.Name, "to": p.Canonical(), "action": action}})
}

// applyUserSecurity : un projet ARRÊTÉ dont l'objet porte un autre profil que le profil effectif le reçoit AVANT son démarrage — k8s : patch du gabarit ;
// docker/podman : recréation (déroulé P27). Un projet en marche n'est jamais touché (P2) ; objet sans cl.sec = base. Une erreur interdit le démarrage (message nommé).
func (e Engine) applyUserSecurity(cat, name, obj string, running bool, log io.Writer) error {
	if running { // P2 : un projet en marche n'est jamais touché, ni signalé
		return nil
	}
	want := e.B.secProfile()
	cur, ok := e.secObjFP(obj)
	if !ok {
		time.Sleep(secRetryDelay)
		cur, ok = e.secObjFP(obj) // un nouvel essai avant de renoncer
	}
	if !ok { // F1 : le doute ne se résout jamais vers d'anciens droits (peut-être retirés) : le démarrage est refusé, nommément
		return e.secUnverifiable(cat, name, log)
	}
	if cur == "" {
		cur = SecBase().Fingerprint()
	}
	if cur == want.Fingerprint() {
		return nil
	}
	if e.B.K8s() {
		rv, stopped, rok := e.k8sStoppedRV(obj) // F2 : relecture « arrêté » + version de l'objet, posée en précondition du patch (conflit si l'objet a bougé)
		if !rok {
			return e.secUnverifiable(cat, name, log)
		}
		if !stopped { // le projet vient d'être démarré ailleurs : P2, jamais touché
			return nil
		}
		fmt.Fprintf(log, "  droits du conteneur : %s\n", want.Label())
		if err := e.patchUserSecurity(obj, want, rv); err != nil {
			return err
		}
		e.secAuditProject(cat, name, "patch", want)
		return nil
	}
	fmt.Fprintf(log, "  droits du conteneur : %s (recréation)\n", want.Label())
	if err := e.recreateUserCtr(cat, name, obj, false, log); err != nil {
		if errors.Is(err, errRecreateRunning) { // F2 : démarré entre-temps ailleurs : P2, jamais touché
			return nil
		}
		return errors.New("droits du conteneur non appliqués : " + ScrubMessage(err.Error()))
	}
	e.secAuditProject(cat, name, "recreate", want)
	return nil
}

// secPatch : patch strategic du gabarit pour le profil p — tous les champs posés explicitement (capacités remplacées en entier, seccomp, AppArmor ; null retire).
func (e Engine) secPatch(p SecProfile) map[string]any {
	c := p.Canon()
	fp := c.Fingerprint()
	sc := map[string]any{
		"capabilities":   map[string]any{"add": c.AllCaps()},
		"seccompProfile": map[string]any{"type": c.Seccomp},
	}
	tmplAnn := map[string]any{"cl.sec": fp}
	field := e.apparmorField()
	switch {
	case c.AppArmor == SecUnconfined && field:
		sc["appArmorProfile"] = map[string]any{"type": SecUnconfined}
		tmplAnn[apparmorAnnotation] = nil
	case c.AppArmor == SecUnconfined:
		tmplAnn[apparmorAnnotation] = "unconfined"
	case field:
		sc["appArmorProfile"] = nil
		tmplAnn[apparmorAnnotation] = nil
	default:
		tmplAnn[apparmorAnnotation] = nil
	}
	return map[string]any{
		"metadata": map[string]any{"annotations": map[string]any{"cl.sec": fp}},
		"spec": map[string]any{"template": map[string]any{
			"metadata": map[string]any{"annotations": tmplAnn},
			"spec":     map[string]any{"containers": []map[string]any{{"name": "main", "securityContext": sc}}},
		}},
	}
}

// patchUserSecurity (k8s) : patch du gabarit (tous les champs posés explicitement ; un patch refusé interdit le démarrage).
func (e Engine) patchUserSecurity(obj string, p SecProfile, rv string) error {
	m := e.secPatch(p)
	if rv != "" { // précondition d'écriture : le patch échoue (conflit) si l'objet a changé depuis la lecture « arrêté »
		m["metadata"].(map[string]any)["resourceVersion"] = rv
	}
	patch, _ := json.Marshal(m)
	if out, err := combinedOut(e.kcmd("patch", "statefulset", obj, "--type=strategic", "-p", string(patch))); err != nil {
		if pe := e.explainApply(string(out)); pe != nil {
			return pe
		}
		if strings.Contains(string(out), "the object has been modified") || strings.Contains(string(out), "Conflict") {
			return errors.New("droits du conteneur non appliqués : le projet a changé pendant la mise à jour, réessaie")
		}
		return errors.New("droits du conteneur non appliqués : le cluster a refusé la mise à jour du projet (" + ScrubMessage(firstLine(string(out), err)) + ")")
	}
	return nil
}
