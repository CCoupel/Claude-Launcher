package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"claude-launcher-ng2/core"
)

// Réglages d'un projet d'UTILISATEUR — MÊME FORME que ceux de l'admin (core.ProjectSettings : backend(s), image(s), couleur, mise en page, env, merged,
// problems…) ; l'env.yaml du projet est lu et écrit PAR EXEC dans son conteneur (approbation scellée existante), jamais le disque du launcher. Les options
// du pod / conteneur (§5 bis) s'y ajoutent sous `options` / `warnings`.

// projectSettings : {assigned, backend, backends, image, images, color…, env, envPath, envMtime, envExists, templatePath, hasTemplate, merged, problems,
// open, envLocked, envLockReason, envTrust?} + options + warnings. changes (facultatif) : aperçu d'un env.yaml modifié, sans rien écrire.
func (u *userSpace) projectSettings(a userProjArgs, raw json.RawMessage) (any, error) {
	var in struct {
		Changes []core.ConfigChange `json:"changes"`
	}
	_ = json.Unmarshal(raw, &in)
	e, p, b, found, err := u.findProject(a.Path)
	if err != nil || b == nil {
		return refusal("path", "invalid", "projet inconnu"), nil
	}
	if !found {
		return refusal("", "invalid", "projet introuvable sur le backend"), nil
	}
	opts, _ := u.optionsSettings(a)
	names := []string{}
	if _, bs, lerr := u.engines(); lerr == nil {
		for _, x := range bs {
			names = append(names, x.Name)
		}
	}
	images, defIdx := u.imageList()
	imageDefault := ""
	if defIdx >= 0 && defIdx < len(images) {
		imageDefault = images[defIdx]
	}
	outOfList := false
	if p.Image != "" {
		has := false
		for _, im := range images {
			has = has || im == p.Image
		}
		if !has {
			outOfList = true
			images = append([]string{p.Image}, images...)
		}
	}
	cfg := u.config() // palette par défaut + réglages ENREGISTRÉS du projet (état sur le backend, derniers connus si la relecture échoue) ; jamais la configuration de l'administrateur
	pid := core.UserProjectID(p.Backend, p.Category, p.Project)
	_, explicitColor := cfg.ProjectColors[pid]
	_, explicitLayout := cfg.ProjectLayouts[pid]
	s := core.ProjectSettings{Assigned: true, Backend: p.Backend, Backends: names, Image: p.Image, Images: images,
		Color: u.colorFor(pid, p.Project), ColorAuto: !explicitColor, Palette: cfg.Palette, Layout: cfg.LayoutOf(pid), LayoutAuto: !explicitLayout, Layouts: core.LayoutChoices(),
		HideIdle: cfg.HideIdleModeOf(pid), Problems: []core.ConfigProblem{}, Merged: []core.MergedLine{},
		EnvPath: core.UserEnvPathOf(p.Category, p.Project, "env.yaml"), TemplatePath: core.UserEnvPathOf(p.Category, p.Project, "env-template.yaml"),
		ImageOutOfList: outOfList, ImageDefault: imageDefault}
	if outOfList {
		s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevError, Message: "image « " + p.Image + " » retirée de ta liste d'images : rajoute-la (Réglages › Défauts) ou choisis une autre image du projet"})
	}
	out := map[string]any{}
	open := u.term(a.Path) != nil
	var proj, tpl []byte
	obj := e.ObjectName(p.Category, p.Project)
	// projet FERMÉ (arrêté, ou resté en mode « fichiers » sans action) : la lecture est une ACTION de l'état transitoire « fichiers » (#353) — le serveur démarre le projet, lit, le referme ; bloquante
	closed, certain := projectClosed(e, p, obj)
	readFiles := func(load func() ([]byte, []byte, bool, bool, error)) {
		var hasP bool
		var terr error
		if proj, tpl, hasP, s.HasTemplate, terr = load(); terr != nil {
			s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevError, Message: core.ScrubMessage(terr.Error())})
		}
		s.EnvExists, s.EnvMtime = hasP, core.UserEnvToken(proj, hasP)
		content := proj
		if len(in.Changes) > 0 {
			if o, cerr := core.ApplyConfigChanges(core.ConfProjectEnv, content, in.Changes); cerr != nil {
				s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevError, Message: cerr.Error()})
			} else {
				content = o
			}
		}
		var merr error
		if s.Env, merr = core.ReadEnvModel(content); merr != nil {
			s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevError, Message: merr.Error()})
		}
		common, commonNote := u.sp.UserEnvSpecNote() // commun de l'utilisateur : fait partie de la vue fusionnée (#347)
		if commonNote != "" {
			s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevWarning, Message: commonNote})
		}
		if m, merr := core.MergedUserEnvLines(content, tpl, common); merr == nil {
			s.Merged = m
		} else {
			s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevError, Message: merr.Error()})
		}
		if hasP || len(content) > 0 {
			allowed, _, _ := u.sp.ImageChoices()
			s.Problems = append(s.Problems, core.UserEnvProblems(content, tpl, allowed, p.Image)...)
		}
		if key, kerr := u.sp.ApprovalKey(); kerr == nil && (hasP || s.HasTemplate) {
			state := "accepted"
			cur := map[string][]byte{}
			if hasP {
				cur["env.yaml"] = proj
			}
			if s.HasTemplate {
				cur["env-template.yaml"] = tpl
			}
			if e.CheckUserEnvApproved(key, p.Category, p.Project, cur) != nil {
				state = "pending"
			}
			out["envTrust"] = map[string]any{"state": state, "source": "projet"}
		}
	}
	ctrState := "running"
	if !closed {
		readFiles(func() ([]byte, []byte, bool, bool, error) { return e.UserEnvText(p.Category, p.Project) })
	} else {
		ctrState = "stopped"
		if c, ok := u.closedEnvFresh(obj); ok && certain && len(in.Changes) > 0 { // cache réservé aux APERÇUS de saisie (changes : pas d'action par frappe, < 10 min) ; toute ouverture des réglages (sans changes) relit le fichier, édité à la main ou non (#358)
			readFiles(func() ([]byte, []byte, bool, bool, error) { return c.proj, c.tpl, c.hasP, c.hasT, nil })
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), filesActionLimit)
			defer cancel()
			var ioErr error
			aerr := e.WithFilesAction(ctx, p.Category, p.Project, core.FilesRead, func(context.Context) error {
				readFiles(func() ([]byte, []byte, bool, bool, error) {
					pr, tp, hp, ht, er := e.UserEnvText(p.Category, p.Project)
					ioErr = er
					if er == nil {
						u.closedEnv.Store(obj, closedEnvText{proj: pr, tpl: tp, hasP: hp, hasT: ht, at: time.Now()})
					}
					return pr, tp, hp, ht, er
				})
				return nil
			})
			if errors.Is(aerr, core.ErrFilesProjectOpen) { // ouvert entre-temps (découverte périmée) : lecture par le chemin du conteneur ouvert, rien n'est démarré ni fermé (F12)
				ctrState = "running"
				readFiles(func() ([]byte, []byte, bool, bool, error) { return e.UserEnvText(p.Category, p.Project) })
			} else if aerr != nil {
				return nil, errors.New(filesErrText(aerr))
			}
			_ = ioErr
		}
	}
	b2, _ := json.Marshal(s)
	_ = json.Unmarshal(b2, &out)
	out["open"], out["envLocked"], out["envLockReason"] = open, false, ""
	out["ctrState"] = ctrState
	if o := opts["options"]; o != nil {
		out["options"], out["warnings"] = o, opts["warnings"]
	}
	return out, nil
}

// projectApply : MÊME forme d'appel que l'admin — {path, image?, backend?, color?, layout?, hideIdle?, envTrust?, env?:{mtime, changes}} (`changes` à la
// racine accepté) — plus `options` (pod / conteneur, §5 bis, inchangé). L'env.yaml est réécrit par exec sous l'uid ; une image hors de la liste de
// l'utilisateur est refusée ; le contenu modifié invalide l'approbation (redemandée à l'ouverture).
func (u *userSpace) projectApply(a userProjArgs, raw json.RawMessage) (any, error) {
	if len(a.Options) > 0 && string(a.Options) != "null" {
		return u.optionsApply(a)
	}
	var in struct {
		Backend, Image, Color, Layout, HideIdle, EnvTrust *string
		Changes                                           []core.ConfigChange
		Env                                               *struct {
			MTime   string
			Changes []core.ConfigChange
		}
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("projectApply : arguments invalides : %v", err)
	}
	e, p, _, found, err := u.findProject(a.Path)
	if err != nil || !found {
		return refusal("path", "invalid", "projet introuvable sur le backend"), nil
	}
	if in.EnvTrust != nil && *in.EnvTrust != "review" {
		return nil, fmt.Errorf("projectApply : envTrust « %s » inconnu", *in.EnvTrust)
	}
	if in.Backend != nil && *in.Backend != p.Backend {
		return map[string]any{"ok": false, "field": "backend", "msg": "le backend d'un projet existant ne se change pas : crée le projet sur l'autre backend (ou déplace-le)"}, nil
	}
	if in.Color != nil || in.Layout != nil || in.HideIdle != nil {
		if r := u.applyDisplay(e, p, in.Color, in.Layout, in.HideIdle); r["ok"] != true || (in.Image == nil && in.Env == nil && len(in.Changes) == 0) {
			return r, nil
		}
	}
	changes := in.Changes
	mtime := ""
	if in.Env != nil {
		changes, mtime = append(append([]core.ConfigChange(nil), in.Env.Changes...), changes...), in.Env.MTime
	}
	if in.Image != nil { // le socle du projet : « image » de son env.yaml (liste blanche de l'utilisateur)
		changes = append(changes, core.ConfigChange{Op: "set", At: []string{"image"}, Value: *in.Image})
	}
	if len(changes) == 0 {
		return map[string]any{"ok": true}, nil
	}
	obj := e.ObjectName(p.Category, p.Project)
	// projet FERMÉ : l'écriture est une ACTION de l'état transitoire « fichiers » (#353) — démarrer, lire puis écrire, refermer ; jamais un démarrage complet
	closed, _ := projectClosed(e, p, obj)
	write := func() map[string]any {
		oldFiles, ferr := e.UserEnvFiles(p.Category, p.Project)
		if ferr != nil {
			return map[string]any{"ok": false, "msg": core.ScrubMessage(ferr.Error())}
		}
		proj, hasP := oldFiles["env.yaml"]
		tpl := oldFiles["env-template.yaml"]
		var sealKey []byte
		if k, kerr := u.sp.ApprovalKey(); kerr == nil && e.CheckUserEnvApproved(k, p.Category, p.Project, oldFiles) == nil {
			sealKey = k // approuvé avant l'enregistrement : le nouveau contenu est celui que l'utilisateur vient d'écrire, il est re-scellé ; sinon (fichier modifié hors interface) l'approbation reste à donner
		}
		cur := core.UserEnvToken(proj, hasP)
		if mtime != "" && mtime != cur || mtime == "" && hasP && in.Env != nil {
			return map[string]any{"ok": false, "env": map[string]any{"conflict": true, "mtime": cur}, "msg": "env.yaml modifié depuis son ouverture : rouvrir les réglages"}
		}
		base := proj
		if !hasP && p.Image != "" { // projet sans env.yaml : le fichier est créé avec l'image courante du projet (comme celui que l'admin écrit à la création)
			base = []byte("image: " + p.Image + "\n")
		}
		out, cerr := core.ApplyConfigChanges(core.ConfProjectEnv, base, changes)
		if cerr != nil {
			return map[string]any{"ok": false, "env": map[string]any{"invalid": true, "problems": []core.ConfigProblem{{Severity: core.SevError, Message: cerr.Error()}}}}
		}
		allowed, _, _ := u.sp.ImageChoices()
		if ps := core.UserEnvProblems(out, tpl, allowed, p.Image); core.HasErrors(ps) {
			return map[string]any{"ok": false, "msg": "environnement refusé", "env": map[string]any{"invalid": true, "problems": ps}}
		}
		if werr := e.WriteUserEnv(p.Category, p.Project, out); werr != nil {
			return map[string]any{"ok": false, "msg": core.ScrubMessage(errors.New("écriture de env.yaml : " + werr.Error()).Error())}
		}
		note := "env.yaml enregistré dans ton projet ; son approbation sera redemandée à la prochaine ouverture"
		sealed := false
		if sealKey != nil {
			nf := map[string][]byte{"env.yaml": out}
			if t, ok := oldFiles["env-template.yaml"]; ok {
				nf["env-template.yaml"] = t
			}
			if aerr := e.ApproveUserEnv(sealKey, p.Category, p.Project, nf); aerr == nil {
				sealed = true
				note = "env.yaml enregistré dans ton projet ; appliqué à la prochaine ouverture (redémarrage proposé si une session est ouverte)"
			}
		}
		u.invalidate()
		userHost{u}.changed()
		return map[string]any{"ok": true, "env": map[string]any{"saved": true, "mtime": core.UserEnvToken(out, true)}, "note": note, "sealed": sealed}
	}
	if !closed {
		u.closedEnv.Delete(obj)
		return write(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), filesActionLimit)
	defer cancel()
	var res map[string]any
	aerr := e.WithFilesAction(ctx, p.Category, p.Project, core.FilesWrite, func(context.Context) error { res = write(); return nil })
	u.closedEnv.Delete(obj)                        // le texte lu avant l'écriture (ou périmé par un conflit) ne sert plus
	if errors.Is(aerr, core.ErrFilesProjectOpen) { // ouvert entre-temps : écriture par le chemin du conteneur ouvert (F12)
		return write(), nil
	}
	switch {
	case aerr == nil:
		return res, nil
	case res != nil && res["ok"] == true: // écrit, mais le projet n'a pas pu être refermé : dit, jamais passé sous silence
		res["warning"] = filesErrText(aerr)
		return res, nil
	}
	return map[string]any{"ok": false, "saved": false, "field": "env", "msg": filesErrText(aerr)}, nil
}

// filesActionLimit : durée maximale d'une action « fichiers » d'un projet fermé, démarrage et fermeture compris (la fermeture, elle, n'est jamais annulée).
const filesActionLimit = 5 * time.Minute

// closedEnvText : le texte de env.yaml / env-template.yaml lu par la dernière action d'affichage d'un projet fermé — sert aux aperçus de saisie (pas d'action par frappe).
type closedEnvText struct {
	proj, tpl  []byte
	hasP, hasT bool
	at         time.Time
}

// closedEnvFresh : le texte lu depuis moins de 10 minutes.
func (u *userSpace) closedEnvFresh(obj string) (closedEnvText, bool) {
	v, ok := u.closedEnv.Load(obj)
	if !ok {
		return closedEnvText{}, false
	}
	c := v.(closedEnvText)
	if time.Since(c.at) > 10*time.Minute {
		u.closedEnv.Delete(obj)
		return closedEnvText{}, false
	}
	return c, true
}

// filesErrText : texte d'une erreur d'action « fichiers » — les erreurs FIXES du launcher (« Forcer la fermeture… », plafond…) sont dites telles quelles (ScrubMessage masquerait les guillemets), les autres sont filtrées.
func filesErrText(err error) string {
	for _, fixed := range []error{core.ErrFilesCloseFailed, core.ErrFilesTooMany, core.ErrFilesBusy, core.ErrFilesProjectOpen, core.ErrFilesStateUnreadable} {
		if errors.Is(err, fixed) {
			return fixed.Error()
		}
	}
	return core.ScrubMessage(err.Error())
}

// projectClosed : le projet est FERMÉ (arrêté, ou resté en mode « fichiers » / en pleine action) — état RELU sur le backend, JAMAIS le p.Running de la découverte en cache (périmé juste après une action qui vient de
// refermer le conteneur). certain faux : état illisible → fermé par prudence (WithFilesAction relit et refuse proprement, ErrFilesStateUnreadable) et jamais de texte en cache.
func projectClosed(e core.Engine, p core.UserProject, obj string) (closed, certain bool) {
	_, running, ok := e.UserBootState(obj)
	if !ok {
		return true, false
	}
	if !running {
		return true, true
	}
	_, busy := core.FilesOpOf(obj)
	return busy || e.UserFilesOnly(obj), true
}
