package core

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// Cause d'un arrêt sur échec d'environnement (#309, contrat user-backends.md §8) : champ « fail » de l'état du projet (annotation cl.meta k8s,
// state.json docker/podman), écrit par le launcher AU MOMENT de l'arrêt, effacé par le prochain « Ouvrir » réussi (ou un F5 réussi, qui réécrit l'état).

// Natures d'un échec (liste fermée) et message borné.
const (
	FailTools   = "tools"   // outils manquants
	FailStorage = "storage" // stockage refusé (I1, .cl-owner, inscriptibilité)
	FailPrivs   = "privs"   // abandon des privilèges refusé
	FailTimeout = "timeout" // démarrage trop long
	FailOther   = "other"
	failMsgMax  = 300
)

// ProjectFail : dernier échec d'environnement d'un projet arrêté. Affiché seulement, jamais exécuté.
type ProjectFail struct {
	Kind string    `json:"kind"`
	Msg  string    `json:"msg"`
	At   time.Time `json:"at"`
}

func validFailKind(k string) bool {
	switch k {
	case FailTools, FailStorage, FailPrivs, FailTimeout, FailOther:
		return true
	}
	return false
}

// valid : nature connue, message borné et sans balise ni caractère de contrôle.
func (f ProjectFail) valid() bool {
	return validFailKind(f.Kind) && utf8.RuneCountInString(f.Msg) <= failMsgMax && !badMetaStr(f.Msg, 4*failMsgMax)
}

// FailKindOf : nature d'un échec d'après son message (déjà filtré).
func FailKindOf(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "outils manquants") || strings.Contains(m, "tools-missing") || strings.Contains(m, "sudo inutilisable") || strings.Contains(m, "gh absent") || strings.Contains(m, "sans gh") || strings.Contains(m, "gh n'est pas disponible"):
		return FailTools
	case strings.Contains(m, "stockage") || strings.Contains(m, ".cl-owner") || strings.Contains(m, "inscriptible") || strings.Contains(m, "/space"):
		return FailStorage
	case strings.Contains(m, "privilège") || strings.Contains(m, "privilege") || strings.Contains(m, "setpriv"):
		return FailPrivs
	case strings.Contains(m, "démarrage trop long") || strings.Contains(m, "pas prêt"):
		return FailTimeout
	}
	return FailOther
}

// NewProjectFail : échec daté, message filtré (ScrubMessage), assaini (contrôles et balises remplacés) et borné à 300 caractères.
func NewProjectFail(msg string, at time.Time) ProjectFail {
	msg = SanitizeFailText(maskPhaseSecrets(ScrubMessage(msg))) // secrets masqués AVANT l'assainissement (#365, audit m1)
	return ProjectFail{Kind: FailKindOf(msg), Msg: msg, At: at.UTC()}
}

// SanitizeFailText : texte d'un échec rendu affichable — contrôles (C0, DEL, C1), balises et retours remplacés par des espaces, espaces réduits, 300 caractères au plus (la tête, où est la cause, est gardée).
func SanitizeFailText(msg string) string {
	msg = strings.Map(func(r rune) rune {
		if badTextRune(r) {
			return ' '
		}
		return r
	}, msg)
	msg = strings.Join(strings.Fields(msg), " ")
	if r := []rune(msg); len(r) > failMsgMax {
		msg = string(r[:failMsgMax-1]) + "…"
	}
	return msg
}

// badTextRune : caractère jamais affiché ni rangé dans une cause — contrôles C0 et DEL, contrôles C1 (U+0080–009F), balises, marques et isolats bidirectionnels (U+061C, U+200E/F, U+202A–202E, U+2066–2069 : ils réordonnent l'affichage), séparateurs de ligne/paragraphe U+2028/2029 et caractères invisibles U+200B–200D, U+FEFF (#365, point 31).
func badTextRune(r rune) bool {
	switch {
	case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == '<' || r == '>':
		return true
	case r == 0x061C || r == 0x200E || r == 0x200F || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069):
		return true
	case r == 0xAD || r == 0x034F || r == 0x180E || (r >= 0x2060 && r <= 0x2064) || (r >= 0xFFF9 && r <= 0xFFFB) || (r >= 0xE0001 && r <= 0xE007F): // césure conditionnelle, jonction de graphèmes, séparateur mongol, invisibles mathématiques, balises Unicode
		return true
	case r == 0x2028 || r == 0x2029 || (r >= 0x200B && r <= 0x200D) || r == 0xFEFF:
		return true
	}
	return false
}

// FailLabel : libellé court de la pastille.
func FailLabel(kind string) string {
	switch kind {
	case FailTools:
		return "outils manquants"
	case FailStorage:
		return "stockage refusé"
	case FailPrivs:
		return "privilèges"
	case FailTimeout:
		return "démarrage trop long"
	}
	return "échec du démarrage"
}

// writeFail : range la cause dans l'état du projet (le conteneur doit tourner pour docker/podman : appelé AVANT l'arrêt). Au mieux : un état illisible ou une
// écriture impossible ne change rien (la cause reste dans le message de l'échec).
func (e Engine) writeFail(cat, name, msg string) {
	obj := e.ObjectName(cat, name)
	defer lockMeta(obj)()
	cur, err := e.readMetaNow(cat, name)
	if err != nil {
		return
	}
	m := ProjectMeta{Seen: time.Now().UTC(), Team: []string{}}
	if cur != nil {
		m = *cur
	}
	f := NewProjectFail(msg, time.Now())
	m.Fail = &f
	_ = e.writeMeta(cat, name, m)
}

// ClearFail : efface la cause de l'état du projet (ouverture réussie), sans rien écrire quand il n'y en a pas.
func (e Engine) ClearFail(cat, name string) {
	obj := e.ObjectName(cat, name)
	defer lockMeta(obj)()
	cur, err := e.readMetaNow(cat, name)
	if err != nil || cur == nil || cur.Fail == nil {
		return
	}
	m := *cur
	m.Fail = nil
	_ = e.writeMeta(cat, name, m)
}

// StoppedFail : docker/podman, conteneur ARRÊTÉ sans cause rangée : le refus du bootstrap relu au journal du conteneur (lignes après le dernier « cl-boot »).
func (e Engine) StoppedFail(obj string) *ProjectFail {
	if e.B.K8s() {
		return nil
	}
	r := e.bootstrapRefusal(obj)
	if r == "" {
		return nil
	}
	f := NewProjectFail(r, e.exitedAt(obj))
	return &f
}

type failRecKey struct{}

// withFailRecorder : l'appelant (création, ouverture) reçoit la cause AU MOMENT où waitUserReady arrête le conteneur.
func withFailRecorder(ctx context.Context, f func(msg string)) context.Context {
	return context.WithValue(ctx, failRecKey{}, f)
}

func recordFail(ctx context.Context, msg string) {
	if f, ok := ctx.Value(failRecKey{}).(func(string)); ok {
		f(msg)
	}
}

// exitedAt : date de sortie du conteneur (State.FinishedAt) — la cause relue au journal est datée de l'arrêt, pas sans date. Zéro si illisible ou jamais arrêté.
func (e Engine) exitedAt(obj string) time.Time {
	out, err := e.output(e.cmdD(userReadTimeout, "inspect", "-f", "{{.State.FinishedAt}}", obj), 64)
	if err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(out)))
	if err != nil || t.Year() < 2000 { // « 0001-01-01T00:00:00Z » : jamais arrêté
		return time.Time{}
	}
	return t.UTC()
}
