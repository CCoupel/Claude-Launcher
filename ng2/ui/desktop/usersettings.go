package desktop

import (
	"encoding/json"
	"errors"
	"fmt"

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
	lockWhy := ""
	var proj, tpl []byte
	ctrState := "stopped"
	if !p.Running { // arrêté : rien n'est lu ni démarré à l'affichage (#339) ; démarrage « fichiers seulement » sur clic (projectStart)
		s.Env, _ = core.ReadEnvModel(nil)
		lockWhy = userStoppedMsg
	} else {
		ctrState = "running"
		if e.UserFilesOnly(e.ObjectName(p.Category, p.Project)) {
			ctrState = "files"
		}
		var hasP bool
		var terr error
		if proj, tpl, hasP, s.HasTemplate, terr = e.UserEnvText(p.Category, p.Project); terr != nil {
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
	b2, _ := json.Marshal(s)
	_ = json.Unmarshal(b2, &out)
	out["open"], out["envLocked"], out["envLockReason"] = open, lockWhy != "", lockWhy
	out["ctrState"] = ctrState
	if ctrState == "stopped" {
		out["envActions"] = []string{"startFiles", "open"}
	} else if ctrState == "files" {
		out["ctrNote"] = "démarré (fichiers seulement) — Ouvrir pour démarrer complètement"
	}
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
	if !p.Running { // le fichier est dans le conteneur : il doit tourner (démarrage complet ou « fichiers seulement ») ; jamais démarré par un enregistrement
		return map[string]any{"ok": false, "saved": false, "field": "env", "code": "stopped", "msg": userStoppedMsg}, nil
	}
	oldFiles, ferr := e.UserEnvFiles(p.Category, p.Project)
	if ferr != nil {
		return map[string]any{"ok": false, "msg": core.ScrubMessage(ferr.Error())}, nil
	}
	proj, hasP := oldFiles["env.yaml"]
	tpl := oldFiles["env-template.yaml"]
	var sealKey []byte
	if k, kerr := u.sp.ApprovalKey(); kerr == nil && e.CheckUserEnvApproved(k, p.Category, p.Project, oldFiles) == nil {
		sealKey = k // approuvé avant l'enregistrement : le nouveau contenu est celui que l'utilisateur vient d'écrire, il est re-scellé ; sinon (fichier modifié hors interface) l'approbation reste à donner
	}
	cur := core.UserEnvToken(proj, hasP)
	if mtime != "" && mtime != cur || mtime == "" && hasP && in.Env != nil {
		return map[string]any{"ok": false, "env": map[string]any{"conflict": true, "mtime": cur}, "msg": "env.yaml modifié depuis son ouverture : rouvrir les réglages"}, nil
	}
	base := proj
	if !hasP && p.Image != "" { // projet sans env.yaml : le fichier est créé avec l'image courante du projet (comme celui que l'admin écrit à la création)
		base = []byte("image: " + p.Image + "\n")
	}
	out, cerr := core.ApplyConfigChanges(core.ConfProjectEnv, base, changes)
	if cerr != nil {
		return map[string]any{"ok": false, "env": map[string]any{"invalid": true, "problems": []core.ConfigProblem{{Severity: core.SevError, Message: cerr.Error()}}}}, nil
	}
	allowed, _, _ := u.sp.ImageChoices()
	if ps := core.UserEnvProblems(out, tpl, allowed, p.Image); core.HasErrors(ps) {
		return map[string]any{"ok": false, "msg": "environnement refusé", "env": map[string]any{"invalid": true, "problems": ps}}, nil
	}
	if werr := e.WriteUserEnv(p.Category, p.Project, out); werr != nil {
		return map[string]any{"ok": false, "msg": core.ScrubMessage(errors.New("écriture de env.yaml : " + werr.Error()).Error())}, nil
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
	return map[string]any{"ok": true, "env": map[string]any{"saved": true, "mtime": core.UserEnvToken(out, true)}, "note": note, "sealed": sealed}, nil
}

// userStoppedMsg : message unique d'un projet arrêté (réglages : aucun champ éditable ; actions « Démarrer (fichiers seulement) » et « Ouvrir »).
const userStoppedMsg = "Projet arrêté : l'environnement est un fichier du projet. Démarre-le pour le modifier."

// projectStart : « Démarrer (fichiers seulement) » (#340) — démarrage minimal d'un projet arrêté, SANS bootstrap ni session, pour lire et écrire les fichiers de l'environnement. Bloquante.
func (u *userSpace) projectStart(a userProjArgs, raw json.RawMessage) (any, error) {
	var in struct{ FilesOnly bool }
	_ = json.Unmarshal(raw, &in)
	if !in.FilesOnly {
		return map[string]any{"ok": false, "msg": "projectStart : seul le démarrage « fichiers seulement » existe (filesOnly:true) ; Ouvrir démarre complètement"}, nil
	}
	e, p, _, found, err := u.findProject(a.Path)
	if err != nil || !found {
		return refusal("path", "invalid", "projet introuvable sur le backend"), nil
	}
	if p.Running {
		st := "running"
		if e.UserFilesOnly(e.ObjectName(p.Category, p.Project)) {
			st = "files"
		}
		return map[string]any{"ok": true, "ctrState": st}, nil
	}
	if err := e.StartUserFilesOnly(p.Category, p.Project); err != nil {
		return map[string]any{"ok": false, "msg": core.ScrubMessage(err.Error())}, nil
	}
	u.invalidate()
	userHost{u}.changed()
	st := "files"
	if !e.UserFilesOnly(e.ObjectName(p.Category, p.Project)) {
		st = "running" // définition antérieure du démarrage : le mode est ignoré (démarrage complet)
	}
	return map[string]any{"ok": true, "ctrState": st}, nil
}
