package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #388 — une ligne vue par une sonde ne disparaît plus parce que traces.json ne s'écrit ou ne se lit plus : l'échec est audité (catégorie seule) et la ligne reste.
func tr388Start(t *testing.T) *ub259 {
	t.Helper()
	h := ub259Start(t)
	es, _, err := h.u.engines()
	if err != nil {
		t.Fatal(err)
	}
	obj := es["d"].ObjectName("cat", "proj")
	line := obj + "|running|img|cl.launcher=ng2,cl.user=github-259,cl.backend=d,cl.category=cat,cl.project=proj\n"
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
case "$1" in
  ps) if [ -f "` + h.dir + `/psfail" ]; then echo boom >&2; exit 1; fi; printf '%s' '` + line + `' ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(h.dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *ub259) has388(t *testing.T) bool {
	t.Helper()
	for _, r := range h.u.rows() {
		if r.Name == "proj" {
			return true
		}
	}
	return false
}

func (h *ub259) traceErrors388() []string {
	var out []string
	for _, e := range h.auditAll() {
		if e.Method == "trace.error" {
			out = append(out, e.Err+"/"+e.Reason+"/"+e.Target)
		}
	}
	return out
}

// breakTraces388 : traces.json devient un DOSSIER (lecture et écriture en erreur, de façon déterministe) ou un JSON corrompu.
func breakTraces388(t *testing.T, h *ub259, how string) {
	t.Helper()
	p := h.u.sp.TracesPath()
	_ = os.Remove(p)
	if how == "dir" {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(p, []byte("{ceci n'est pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Lecture des traces en erreur (dossier / JSON corrompu) puis sonde en échec : la ligne reste (dernière liste valide), l'audit dit « illisible » une seule fois.
func TestTracesLectureEnErreurGardeLaLigne388(t *testing.T) {
	for _, how := range []string{"dir", "json"} {
		t.Run(how, func(t *testing.T) {
			h := tr388Start(t)
			h.read(time.Minute)
			if !h.has388(t) {
				t.Fatal("ligne absente d'une sonde réussie")
			}
			breakTraces388(t, h, how)
			h.fail(t, "x")
			h.read(time.Minute)
			if !h.has388(t) {
				t.Fatal("la ligne a DISPARU alors que seule la lecture de traces.json échoue et que la sonde échoue")
			}
			h.has388(t) // une seconde lecture : toujours un seul audit par fenêtre
			if got := h.traceErrors388(); len(got) == 0 || len(got) > 2 {
				t.Errorf("audit trace.error attendu une fois par (opération, catégorie) : %v", got)
			}
			for _, g := range h.traceErrors388() {
				if strings.Contains(g, h.u.sp.TracesPath()) || strings.Contains(g, "json:") {
					t.Errorf("audit avec chemin ou texte brut : %s", g)
				}
			}
		})
	}
}

// Écriture des traces en erreur dès la première sonde (traces.json = dossier) : la ligne vue est gardée en mémoire et reste quand la sonde échoue.
func TestTracesEcritureEnErreurGardeLaLigne388(t *testing.T) {
	h := tr388Start(t)
	breakTraces388(t, h, "dir")
	h.read(time.Minute)
	if !h.has388(t) {
		t.Fatal("ligne absente d'une sonde réussie")
	}
	h.fail(t, "x")
	h.read(time.Minute)
	if !h.has388(t) {
		t.Fatal("la ligne a DISPARU : trace jamais écrite (disque en erreur) et sonde en échec")
	}
	var rec bool
	for _, g := range h.traceErrors388() {
		rec = rec || strings.Contains(g, "op=record")
	}
	if !rec {
		t.Errorf("audit trace.error op=record attendu : %v", h.traceErrors388())
	}
	// le disque revient : la trace est écrite à la sonde suivante, plus de reste en mémoire
	_ = os.Remove(h.u.sp.TracesPath())
	h.heal()
	h.read(time.Minute)
	if ts, _ := h.u.sp.LoadTraces(); len(ts) != 1 {
		t.Errorf("trace non rangée après retour du disque : %v", ts)
	}
	h.u.proj.mu.Lock()
	n := len(h.u.proj.trFailed)
	h.u.proj.mu.Unlock()
	if n != 0 {
		t.Errorf("reste en mémoire après écriture réussie : %d", n)
	}
}

func (h *ub259) backendsErrors388() []string {
	var out []string
	for _, e := range h.auditAll() {
		if e.Method == "backends.error" {
			out = append(out, e.Err+"/"+e.Reason+"/"+e.Target)
		}
	}
	return out
}

// backends.yaml illisible un instant (ici : un dossier, lecture en erreur) après une lecture valide : l'arbre garde ses lignes (dernière liste valide), l'échec est audité une fois
// (catégorie seule). Le fichier REVENU (valide) : plus de reprise, plus d'audit.
func TestBackendsLectureEnErreurGardeLArbre388(t *testing.T) {
	h := tr388Start(t)
	h.read(time.Minute)
	if !h.has388(t) {
		t.Fatal("ligne absente d'une lecture valide")
	}
	p := h.u.sp.BackendsPath()
	good, _ := os.ReadFile(p)
	_ = os.Remove(p)
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	h.read(time.Minute)
	if !h.has388(t) {
		t.Fatal("l'arbre s'est VIDÉ sur une lecture transitoire en erreur de backends.yaml")
	}
	h.has388(t)
	got := h.backendsErrors388()
	if len(got) != 1 || !strings.HasPrefix(got[0], "es/") {
		t.Errorf("audit backends.error : une fois, catégorie « es » : %v", got)
	}
	_ = os.Remove(p)
	if err := os.WriteFile(p, good, 0o600); err != nil {
		t.Fatal(err)
	}
	h.read(time.Minute)
	if !h.has388(t) {
		t.Error("ligne absente après le retour du fichier")
	}
}

// Pas de fantôme : backends.yaml SUPPRIMÉ ou vidé par l'utilisateur est une liste vide VALIDE (aucune erreur, aucune reprise) — l'arbre se vide comme avant.
func TestBackendsSupprimesParLUtilisateurPasDeFantome388(t *testing.T) {
	for _, how := range []string{"absent", "vide"} {
		t.Run(how, func(t *testing.T) {
			h := tr388Start(t)
			h.read(time.Minute)
			if !h.has388(t) {
				t.Fatal("ligne absente d'une lecture valide")
			}
			p := h.u.sp.BackendsPath()
			if how == "absent" {
				_ = os.Remove(p)
			} else if err := os.WriteFile(p, []byte("backends: {}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			h.read(time.Minute)
			if h.has388(t) {
				t.Error("ligne fantôme : backends supprimés/vidés par l'utilisateur mais la dernière liste a servi")
			}
			if got := h.backendsErrors388(); len(got) != 0 {
				t.Errorf("audit backends.error pour une déclaration légitimement vide : %v", got)
			}
		})
	}
}

// Revue #388 (majeur) : le filet mémoire ne ressuscite JAMAIS une ligne que l'utilisateur a purgée / supprimée / dont la création a été défaite / dont le backend est retiré.
// État de départ commun : la sonde a vu le projet pendant que traces.json est en erreur (trFailed rempli), le projet a ensuite disparu du backend.
func ghost388(t *testing.T) *ub259 {
	t.Helper()
	h := tr388Start(t)
	breakTraces388(t, h, "dir")
	h.read(time.Minute) // sonde OK, écriture en échec : trace gardée en mémoire
	if !h.has388(t) {
		t.Fatal("ligne absente d'une sonde réussie")
	}
	h.u.proj.mu.Lock()
	n := len(h.u.proj.trFailed)
	h.u.proj.mu.Unlock()
	if n != 1 {
		t.Fatalf("trFailed attendu à 1 entrée : %d", n)
	}
	return h
}

func (h *ub259) ghostGone388(t *testing.T, why string) {
	t.Helper()
	h.u.proj.mu.Lock()
	nf, nl := len(h.u.proj.trFailed), len(h.u.proj.trLast)
	h.u.proj.mu.Unlock()
	if nf != 0 || nl != 0 {
		t.Errorf("%s : filet mémoire non vidé (trFailed=%d trLast=%d)", why, nf, nl)
	}
	for _, tr := range h.u.loadTraces() {
		if tr.Project == "proj" {
			t.Errorf("%s : fantôme dans loadTraces : %+v", why, tr)
		}
	}
}

func TestFiletTracesPurgerNeRessuscitePas388(t *testing.T) {
	h := ghost388(t)
	h.u.loadTraces() // trLast ne contient que le disque : ici vide ; l'autre cas est couvert plus bas
	if r, _ := h.u.projectPurge(userProjArgs{Backend: "d", Project: "proj"}); r == nil {
		t.Fatal("projectPurge sans réponse")
	}
	h.ghostGone388(t, "Purger")
}

func TestFiletTracesSuppressionEtDefaiteNeRessuscitentPas388(t *testing.T) {
	h := ghost388(t)
	h.u.forgetTrace("d", "cat", "proj") // chemins suppression (PurgeEntries) et création défaite : même nettoyage
	h.ghostGone388(t, "suppression / création défaite")
}

func TestFiletTracesRetraitDeBackendNeRessuscitePas388(t *testing.T) {
	h := ghost388(t)
	h.u.forgetBackendTraces("d")
	h.ghostGone388(t, "retrait de backend")
}

// trLast (dernière liste LUE) ne ressuscite pas non plus une ligne purgée pendant une lecture en échec.
func TestFiletTracesLastNeRessuscitePas388(t *testing.T) {
	h := tr388Start(t)
	h.read(time.Minute)
	if !h.has388(t) { // lecture valide : trLast alimenté
		t.Fatal("ligne absente d'une sonde réussie")
	}
	breakTraces388(t, h, "dir") // la lecture échoue désormais ; trLast garde la ligne
	h.u.forgetTrace("d", "cat", "proj")
	h.ghostGone388(t, "trLast")
}

// Reprise bornée : backends.yaml illisible au-delà de backendsStaleMax ⇒ liste vide (comme sans reprise), audit présent.
func TestBackendsRepriseBornee388(t *testing.T) {
	old := backendsStaleMax
	backendsStaleMax = -time.Second // borne déjà dépassée : aucune attente
	defer func() { backendsStaleMax = old }()
	h := tr388Start(t)
	h.read(time.Minute)
	if !h.has388(t) {
		t.Fatal("ligne absente d'une lecture valide")
	}
	p := h.u.sp.BackendsPath()
	_ = os.Remove(p)
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	h.read(time.Minute)
	if h.has388(t) {
		t.Error("reprise servie au-delà de la borne")
	}
	if len(h.backendsErrors388()) == 0 {
		t.Error("audit backends.error absent")
	}
}

// Plafond du filet mémoire : jamais de croissance sans borne (traces en échec).
func TestFiletTracesPlafonne388(t *testing.T) {
	h := tr388Start(t)
	breakTraces388(t, h, "dir")
	for i := 0; i < memFiletMax+50; i++ {
		h.u.recordTrace(core.Trace{Backend: "d", Kind: "docker", Object: "o", Project: "p" + strconv.Itoa(i), Category: "cat"})
	}
	h.u.proj.mu.Lock()
	n := len(h.u.proj.trFailed)
	h.u.proj.mu.Unlock()
	if n != memFiletMax {
		t.Errorf("trFailed : %d entrées (plafond %d)", n, memFiletMax)
	}
}
