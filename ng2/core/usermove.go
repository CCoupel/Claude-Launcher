package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Déplacement d'un projet — le même pour TOUTE identité (v8, #381, contrat §10/§11) : le dossier voyage par le compagnon (ProjectFiles.Move, sceau relié par MoveSealed),
// l'objet du backend est recréé aux nouveaux labels. Un journal par identité (users/<id>/moves.json, même forme MoveEntry que celui de l'admin natif) permet une REPRISE
// réelle (projectMoveResume) ou l'annulation (projectMoveAbort) après un arrêt ou un échec en cours de route. Plus de « mv » dans le conteneur du projet (EBUSY).

const (
	userMoveDir = MoveStepDir // le dossier du projet (compagnon) + son sceau
	userMoveCtr = MoveStepCtr // l'objet du backend : nouveau créé, ancien retiré
)

var userMoveOrder = []string{userMoveDir, userMoveCtr}

func (s Identity) movesFile() string { return filepath.Join(s.Dir(), "moves.json") }

// UserMoveEngines : retrouve le moteur d'un backend par son nom (fourni par l'appelant, qui connaît les backends de l'identité).
type UserMoveEngines func(backend string) (Engine, bool)

func (s Identity) editMoves(fn func([]MoveEntry) []MoveEntry) error {
	p := s.movesFile()
	return WithFileLock(p, func() error {
		var m []MoveEntry
		raw, err := os.ReadFile(p)
		switch {
		case err == nil:
			if json.Unmarshal(raw, &m) != nil {
				return errors.New("journal des déplacements illisible : restaurez moves.json.bak ou supprimez moves.json")
			}
		case !os.IsNotExist(err):
			return fmt.Errorf("journal des déplacements inaccessible : %w", err)
		}
		m = fn(m)
		if len(m) == 0 {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return err
			}
			return nil
		}
		b, _ := json.MarshalIndent(m, "", "  ")
		return WriteFileAtomic(p, b, 0o600)
	})
}

// PendingMoves : les déplacements inachevés de l'identité.
func (s Identity) PendingMoves() []MoveEntry {
	var out []MoveEntry
	if raw, err := os.ReadFile(s.movesFile()); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// PendingMoveOf : l'entrée du journal dont from ou to est cat/name (pour le dialogue), nil sinon.
func (s Identity) PendingMoveOf(backend, cat, name string) *MovePending {
	id := cat + "/" + name
	for _, e := range s.PendingMoves() {
		if e.Backend == backend && (e.From == id || e.To == id) {
			return pendingOfSteps(e, userMoveOrder)
		}
	}
	return nil
}

func pendingOfSteps(e MoveEntry, order []string) *MovePending {
	step := ""
	for _, st := range order {
		if !has(e.Done, st) {
			step = st
			break
		}
	}
	done := e.Done
	if done == nil {
		done = []string{}
	}
	return &MovePending{ID: e.ID, From: e.From, To: e.To, Step: step, Done: done, Msg: e.Msg, At: e.At}
}

func splitCatName(s string) (string, string) { c, n, _ := strings.Cut(s, "/"); return c, n }

// MoveProjectJournaled : déplace/renomme cat/name vers newCat/newName DANS LE MÊME backend. Échec : retour arrière des étapes faites ; s'il échoue aussi, l'entrée reste au
// journal (state « partial ») pour la reprise ou l'annulation. L'appelant a vérifié que le projet est fermé.
func (s Identity) MoveProjectJournaled(ctx context.Context, e Engine, cat, name, newCat, newName string) MoveResult {
	if ValidUserProjectName(newCat) != "" || ValidUserProjectName(newName) != "" {
		return MoveResult{Msg: "nouveau nom invalide"}
	}
	if cat == newCat && name == newName {
		return MoveResult{Msg: "même emplacement"}
	}
	obj := e.ObjectName(cat, name)
	if err := e.ownerOf(obj); err != nil {
		return MoveResult{Msg: err.Error()}
	}
	objs, lerr := e.listObjects()
	if lerr != nil && e.B.K8s() { // échec fermé (voir CreateUserProject)
		return MoveResult{Msg: "lecture des projets impossible : réessaie dans un instant"}
	}
	for _, o := range objs {
		if o.Name == e.ObjectName(newCat, newName) {
			return MoveResult{Msg: "un projet porte déjà ce nom"}
		}
	}
	image := e.objectImage(obj) // l'image du projet suit le déplacement (les options par projet ne suivent pas : à refaire)
	if image == "" {
		image = s.UserDefaultImageOf()
	}
	ent := &MoveEntry{ID: newMoveID(), From: cat + "/" + name, To: newCat + "/" + newName, Backend: e.B.Name, Done: []string{}, State: "running",
		Detail: map[string]string{"image": image}, At: time.Now().UTC().Format(time.RFC3339)}
	busy, err := s.claimMove(*ent)
	if err != nil {
		return MoveResult{Msg: err.Error()}
	}
	if busy != nil {
		return MoveResult{Msg: "un déplacement inachevé existe pour ce projet : reprenez-le ou annulez-le", Step: busy.Step}
	}
	return s.runMove(ctx, e, ent, false)
}

// runMove : exécute les étapes restantes ; échec → retour arrière (sauf reprise : l'entrée reste en « partial »).
func (s Identity) runMove(ctx context.Context, e Engine, ent *MoveEntry, resume bool) MoveResult {
	for _, st := range userMoveOrder {
		if has(ent.Done, st) {
			continue
		}
		if err := s.moveStep(ctx, e, ent, st, false); err != nil {
			ent.Failed, ent.Msg = st, err.Error()
			if resume {
				ent.State = "partial"
				_ = s.saveMove(ent)
				return MoveResult{Step: st, Msg: ent.Msg, State: "partial", Done: ent.Done}
			}
			return s.rollbackMove(ctx, e, ent, st)
		}
		ent.Done = append(ent.Done, st)
		ent.Failed, ent.Msg = "", ""
		_ = s.saveMove(ent)
	}
	nc, nn := splitCatName(ent.To)
	oc, on := splitCatName(ent.From)
	note := ""
	if err := s.ClaudeProjectMove(e.B.Name, oc, on, e.B.Name, nc, nn); err != nil { // le jeton claude du projet suit son déplacement, reprise comprise (#287) ; idempotent
		note = "le jeton claude du projet n'a pas suivi le déplacement (" + ScrubMessage(err.Error()) + ") : ressaisis-le dans les réglages du projet" // dit, jamais silencieux ; le déplacement lui-même est réussi
	}
	if err := s.ProjectPatMove(e.B.Name, oc, on, e.B.Name, nc, nn); err != nil { // le jeton GitHub du projet suit aussi (hotfix v8.2.3) ; idempotent
		if note != "" {
			note += " ; "
		}
		note += "le jeton GitHub du projet n'a pas suivi le déplacement (" + ScrubMessage(err.Error()) + ") : ressaisis-le dans les réglages du projet"
	}
	_ = s.dropMove(ent.ID)
	return MoveResult{OK: true, Path: UserProjectID(e.B.Name, nc, nn), Done: ent.Done, Msg: note}
}

func (s Identity) saveMove(ent *MoveEntry) error {
	return s.editMoves(func(m []MoveEntry) []MoveEntry {
		for i := range m {
			if m[i].ID == ent.ID {
				m[i] = *ent
				return m
			}
		}
		return append(m, *ent)
	})
}

func (s Identity) dropMove(id string) error {
	return s.editMoves(func(m []MoveEntry) []MoveEntry {
		out := m[:0:0]
		for _, x := range m {
			if x.ID != id {
				out = append(out, x)
			}
		}
		return out
	})
}

// rollbackMove : défait, en sens inverse, les étapes faites ; réussi : l'entrée disparaît (projet à son chemin d'origine) ; échec : « partial ».
func (s Identity) rollbackMove(ctx context.Context, e Engine, ent *MoveEntry, failed string) MoveResult {
	for i := len(ent.Done) - 1; i >= 0; i-- {
		if err := s.moveStep(ctx, e, ent, ent.Done[i], true); err != nil {
			ent.State, ent.Msg = "partial", fmt.Sprintf("%s ; retour arrière impossible à l'étape %s : %v", ent.Msg, ent.Done[i], err)
			_ = s.saveMove(ent)
			return MoveResult{Step: failed, Msg: ent.Msg, State: "partial", Done: ent.Done}
		}
		ent.Done = ent.Done[:i]
		_ = s.saveMove(ent)
	}
	// l'étape en échec a pu laisser un effet partiel (objet créé) : défaite aussi, sans erreur si rien à défaire
	_ = s.moveStep(ctx, e, ent, failed, true)
	msg := ent.Msg
	_ = s.dropMove(ent.ID)
	return MoveResult{Step: failed, Msg: msg, RolledBack: true}
}

// moveStep : une étape (undo : son inverse), idempotente — rejouable après un arrêt.
func (s Identity) moveStep(ctx context.Context, e Engine, ent *MoveEntry, step string, undo bool) error {
	cat, name := splitCatName(ent.From)
	nc, nn := splitCatName(ent.To)
	if undo {
		cat, name, nc, nn = nc, nn, cat, name // l'inverse : de la destination vers l'origine
	}
	switch step {
	case userMoveDir:
		pf := e.Files()
		_, derr := pf.ReadDir(ctx, nc, nn, "") // déjà à destination (reprise après arrêt) : rien à faire
		_, serr := pf.ReadDir(ctx, cat, name, "")
		switch {
		case derr == nil && errors.Is(serr, fs.ErrNotExist):
			return nil
		case serr != nil:
			return serr
		}
		key, err := s.ApprovalKey()
		if err != nil {
			return err
		}
		return MoveSealed(ctx, pf, key, e.B.uid, e.B.Name, cat, name, nc, nn)
	case userMoveCtr:
		// non-undo : nouvel objet (nc/nn) AVANT de retirer l'ancien (cat/name) ; undo : (après l'inversion) recrée l'origine (nc/nn), retire la destination (cat/name)
		return ctrStep(undo, func() error { return e.CreateUserProject(nc, nn, ent.Detail["image"]) },
			func() error { return e.ownerOf(e.ObjectName(nc, nn)) },
			func() error { return e.ownerOf(e.ObjectName(cat, name)) },
			func() error { return e.removeObject(e.ObjectName(cat, name)) })
	}
	return fmt.Errorf("étape inconnue : %s", step)
}

// ResumeMove : « Reprendre » — rejoue les étapes restantes de l'entrée id.
func (s Identity) ResumeMove(ctx context.Context, engines UserMoveEngines, id string) MoveResult {
	ent, ok := s.moveByID(id)
	if !ok {
		return MoveResult{Msg: "aucun déplacement inachevé"}
	}
	e, ok := engines(ent.Backend)
	if !ok {
		return MoveResult{Msg: "backend du projet introuvable"}
	}
	ent.State = "running"
	return s.runMove(ctx, e, &ent, true)
}

// AbortMove : « Annuler » — retour arrière des étapes faites ; réussi : projet à son chemin d'origine.
func (s Identity) AbortMove(ctx context.Context, engines UserMoveEngines, id string) MoveResult {
	ent, ok := s.moveByID(id)
	if !ok {
		return MoveResult{Msg: "aucun déplacement inachevé"}
	}
	e, ok := engines(ent.Backend)
	if !ok {
		return MoveResult{Msg: "backend du projet introuvable"}
	}
	ent.Msg = "annulé par l'utilisateur"
	r := s.rollbackMove(ctx, e, &ent, ent.Failed)
	if r.RolledBack {
		r.OK = true
	}
	return r
}

func (s Identity) moveByID(id string) (MoveEntry, bool) {
	for _, e := range s.PendingMoves() {
		if e.ID == id {
			return e, true
		}
	}
	return MoveEntry{}, false
}

// MoveProject : déplacement sans reprise interactive (l'appelant n'a que l'erreur) ; la reprise reste possible par le journal.
func (s Identity) MoveProject(e Engine, cat, name, newCat, newName string) error {
	r := s.MoveProjectJournaled(context.Background(), e, cat, name, newCat, newName)
	if r.OK {
		return nil
	}
	return errors.New(r.Msg)
}

// ctrStep : créer le nouvel objet, PUIS retirer l'ancien. Une vraie erreur de création n'avale jamais rien : l'ancien objet reste. « Nom déjà pris » n'est accepté (reprise
// après arrêt) que si l'objet existant est bien le nôtre (owner).
func ctrStep(undo bool, create, owner, ownsOld, remove func() error) error {
	if err := create(); err != nil {
		var taken *nameTakenError
		if !errors.As(err, &taken) {
			return err
		}
		if oerr := owner(); oerr != nil {
			return err
		}
	}
	if err := ownsOld(); err != nil { // jamais de suppression d'un objet qui n'est pas à nous (retour arrière après « nom pris » : l'objet de la destination peut être celui d'un autre)
		if undo {
			return nil // absent ou étranger : rien à retirer
		}
		return err
	}
	return remove()
}

// claimMove : contrôle ET ajout sous le même verrou du journal — deux déplacements simultanés d'un même projet ne créent qu'une entrée. busy : entrée déjà présente.
func (s Identity) claimMove(ent MoveEntry) (busy *MovePending, err error) {
	err = s.editMoves(func(m []MoveEntry) []MoveEntry {
		for _, x := range m {
			if x.Backend == ent.Backend && (x.From == ent.From || x.To == ent.From || x.From == ent.To || x.To == ent.To) {
				busy = pendingOfSteps(x, userMoveOrder)
				return m
			}
		}
		return append(m, ent)
	})
	return busy, err
}
