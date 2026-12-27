package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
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
	if bn, cat, name, perr := core.ParseUserProjectID(a.Path); perr == nil {
		if dir, isHost := u.hostProjectDir(bn, cat, name); isHost {
			return u.hostProjectSettings(a.Path, dir, raw)
		}
	}
	e, p, b, found, err := u.findProject(a.Path)
	if err != nil || b == nil {
		return refusal("path", "invalid", "projet inconnu"), nil
	}
	if !found {
		return refusal("", "invalid", "projet introuvable sur le backend"), nil
	}
	if len(in.Changes) == 0 { // lecture d'affichage (projet ouvert ou fermé) : première lecture = conversion (contrat §3.3) ; une conversion n'approuve jamais rien, un projet approuvé le reste
		if k, kerr := u.sp.ApprovalKey(); kerr == nil {
			e.ConvertUserEnv(k, p.Category, p.Project)
		}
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
		HideIdle: cfg.HideIdleModeOf(pid), Model: cmp.Or(cfg.ProjectModels[pid], core.DefaultInherit), Effort: cmp.Or(cfg.ProjectEfforts[pid], core.DefaultInherit), Problems: []core.ConfigProblem{}, Merged: []core.MergedLine{},
		EnvPath: core.UserEnvPathOf(p.Category, p.Project, "env.json"), TemplatePath: core.UserEnvPathOf(p.Category, p.Project, "env-template.json"),
		ImageOutOfList: outOfList, ImageDefault: imageDefault}
	if outOfList {
		s.Problems = append(s.Problems, core.ConfigProblem{Severity: core.SevError, Message: "image « " + p.Image + " » retirée de ta liste d'images : rajoute-la (Réglages › Défauts) ou choisis une autre image du projet"})
	}
	eff := core.EffectiveLaunch(cfg, pid, u.settingsJSONOf(p.Backend, e, p.Category, p.Project), cfg.ClaudeOptions) // même calcul que l'admin et que le lancement (#451)
	s.Effective = &eff
	out := map[string]any{}
	open := u.term(a.Path) != nil
	var proj, tpl []byte
	envReadErr := "" // lecture de env.yaml impossible (compagnon indisponible…) : JAMAIS « absent » — formulaire verrouillé, rien ne peut être écrit par-dessus le vrai fichier
	obj := e.ObjectName(p.Category, p.Project)
	closed, _ := projectClosed(e, p, obj)
	readFiles := func(load func() ([]byte, []byte, bool, bool, error)) {
		var hasP bool
		var terr error
		if proj, tpl, hasP, s.HasTemplate, terr = load(); terr != nil {
			envReadErr = core.ScrubMessage(terr.Error())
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
				cur["env.json"] = proj
			}
			if s.HasTemplate {
				cur["env-template.json"] = tpl
			}
			if e.CheckUserEnvApproved(key, p.Category, p.Project, cur) != nil {
				state = "pending"
			}
			out["envTrust"] = map[string]any{"state": state, "source": "projet"}
		}
	}
	ctrState := "running"
	if closed {
		ctrState = "stopped"
	}
	// LOT-2.2 : les fichiers du projet, ouvert OU fermé, sont lus par le compagnon — jamais de démarrage ; compagnon indisponible : cause nommée dans les problèmes
	readFiles(func() ([]byte, []byte, bool, bool, error) { return e.UserEnvText(p.Category, p.Project) })
	if im := envImageOf(proj, ""); im != "" && envReadErr == "" { // l'image affichée est celle d'env.json (une seule source, #419), jamais l'objet du backend
		s.Image = im
	}
	b2, _ := json.Marshal(s)
	_ = json.Unmarshal(b2, &out)
	out["containerSecurity"] = secView(core.EffectiveSecurity(u.sp.ID)) // droits du conteneur (#436) : profil effectif de l'identité, en lecture seule (aucun champ « à appliquer » : P2)
	out["open"], out["envLocked"], out["envLockReason"] = open, envReadErr != "", envReadErr
	out["envUnreadable"], out["envBackend"] = envReadErr != "", p.Backend // l'interface nomme le compagnon et renvoie à la fiche du backend
	out["ctrState"] = ctrState
	if o := opts["options"]; o != nil {
		out["options"], out["warnings"] = o, opts["warnings"]
		if r := opts["restart"]; r != nil { // #438 : notice « à redémarrer » du projet
			out["restart"] = r
		}
	}
	return out, nil
}

// projectApply : MÊME forme d'appel que l'admin — {path, image?, backend?, color?, layout?, hideIdle?, envTrust?, env?:{mtime, changes}} (`changes` à la
// racine accepté) — plus `options` (pod / conteneur, §5 bis, inchangé). L'env.yaml est réécrit par exec sous l'uid ; une image hors de la liste de
// l'utilisateur est refusée ; le contenu modifié invalide l'approbation (redemandée à l'ouverture).
func (u *userSpace) projectApply(a userProjArgs, raw json.RawMessage) (any, error) {
	defer u.snapInvalidate("", "", "") // Réglages écrits : l'instantané des fichiers est relu (#398)
	if len(a.Options) > 0 && string(a.Options) != "null" {
		return u.optionsApply(a)
	}
	var in struct {
		Backend, Image, Color, Layout, HideIdle, EnvTrust *string
		Model, Effort                                     *string
		Changes                                           []core.ConfigChange
		Env                                               *struct {
			MTime   string
			Changes []core.ConfigChange
		}
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("projectApply : arguments invalides : %v", err)
	}
	if bn, cat, name, perr := core.ParseUserProjectID(a.Path); perr == nil {
		if dir, isHost := u.hostProjectDir(bn, cat, name); isHost {
			return u.hostProjectApply(a.Path, dir, raw)
		}
	}
	e, p, _, found, err := u.findProject(a.Path)
	if err != nil || !found {
		return refusal("path", "invalid", "projet introuvable sur le backend"), nil
	}
	if in.EnvTrust != nil && *in.EnvTrust != "review" {
		return nil, fmt.Errorf("projectApply : envTrust « %s » inconnu", *in.EnvTrust)
	}
	if in.Backend != nil && *in.Backend != p.Backend {
		return map[string]any{"ok": false, "field": "backend", "msg": msgBackendFixed}, nil
	}
	if in.Color != nil || in.Layout != nil || in.HideIdle != nil {
		if r := u.applyDisplay(e, p, in.Color, in.Layout, in.HideIdle); r["ok"] != true || (in.Image == nil && in.Env == nil && len(in.Changes) == 0) {
			return r, nil
		}
	}
	if in.Model != nil || in.Effort != nil { // modèle et effort du projet (#451) : liste fermée, écrits dans l'état du projet (cl.meta) ; pris en compte au prochain lancement
		if r := u.applyLaunch(e, p, in.Model, in.Effort); r["ok"] != true || (in.Image == nil && in.Env == nil && len(in.Changes) == 0) {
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
	// LOT-2.2 : écriture par le compagnon, projet ouvert ou fermé (jamais de démarrage) ; condensé attendu = celui du fichier lu juste avant
	write := func() map[string]any {
		// conflit contrôlé sur le fichier TEL QUE L'INTERFACE L'A LU (YAML non converti compris), avant la conversion (#408)
		pre, ferr := e.UserEnvFiles(p.Category, p.Project)
		if ferr != nil {
			return map[string]any{"ok": false, "msg": core.ScrubMessage(ferr.Error())}
		}
		proj0, _, hasP0 := core.UserEnvPick(pre, "env")
		cur0 := core.UserEnvToken(proj0, hasP0)
		if mtime != "" && mtime != cur0 || mtime == "" && hasP0 && in.Env != nil {
			return map[string]any{"ok": false, "env": map[string]any{"conflict": true, "mtime": cur0}, "msg": "le fichier env.yaml a été modifié ailleurs depuis son chargement : recharge les réglages"}
		}
		if k, kerr := u.sp.ApprovalKey(); kerr == nil {
			e.ConvertUserEnv(k, p.Category, p.Project) // YAML seul : converti d'abord, l'approbation suit (#408)
		}
		oldFiles, ferr := e.UserEnvFiles(p.Category, p.Project)
		if ferr != nil {
			return map[string]any{"ok": false, "msg": core.ScrubMessage(ferr.Error())}
		}
		proj, _, hasP := core.UserEnvPick(oldFiles, "env")
		tpl, tplName, _ := core.UserEnvPick(oldFiles, "env-template")
		var sealKey []byte
		if k, kerr := u.sp.ApprovalKey(); kerr == nil && e.CheckUserEnvApproved(k, p.Category, p.Project, oldFiles) == nil {
			sealKey = k // approuvé avant l'enregistrement : le nouveau contenu est celui que l'utilisateur vient d'écrire, il est re-scellé ; sinon (fichier modifié hors interface) l'approbation reste à donner
		}
		cur := core.UserEnvToken(proj, hasP)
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
		doWrite := func() map[string]any {
			werr := e.WriteUserEnvIf(p.Category, p.Project, out, core.UserFileSum(proj, hasP))
			if errors.Is(werr, core.ErrCompanionStale) { // changé entre la lecture et l'écriture : refus, rien n'est écrit
				return map[string]any{"ok": false, "env": map[string]any{"conflict": true, "mtime": cur}, "msg": "le fichier env.yaml a été modifié pendant l'enregistrement : recharge puis réessaie"}
			}
			if werr != nil {
				return map[string]any{"ok": false, "msg": core.ScrubMessage(errors.New("écriture de env.yaml : " + werr.Error()).Error())}
			}
			note := "env.yaml enregistré dans ton projet ; son approbation sera redemandée à la prochaine ouverture"
			sealed := false
			if sealKey != nil {
				if jout, jerr := core.EnvJSONForSeal(out); jerr != nil {
					note = "env.json enregistré dans ton projet ; son approbation est à redonner (contenu non scellable : " + core.ScrubMessage(jerr.Error()) + ")" // rien n'est scellé
				} else {
					nf := map[string][]byte{"env.json": jout}
					if t, tn, ok := core.UserEnvPick(oldFiles, "env-template"); ok {
						nf[tn] = t
					}
					if aerr := e.ApproveUserEnv(sealKey, p.Category, p.Project, nf); aerr == nil {
						sealed = true
						note = "env.yaml enregistré dans ton projet ; appliqué à la prochaine ouverture (redémarrage proposé si une session est ouverte)"
					}
				}
			}
			u.invalidate()
			userHost{u}.changed()
			return map[string]any{"ok": true, "env": map[string]any{"saved": true, "mtime": core.UserEnvToken(out, true)}, "note": note, "sealed": sealed}

		}
		oldImg, newImg := envImageOf(base, p.Image), envImageOf(out, p.Image)
		if newImg == "" || newImg == oldImg { // pas de changement d'image : l'enregistrement seul (env.json édité à la main ou réglage sans image : aucune recréation)
			return doWrite()
		}
		return u.imageChange(e, p, a.Confirm, oldImg, newImg, base, out, tpl, tplName, sealKey, doWrite)
	}
	return write(), nil
}

// projectClosed : le projet est FERMÉ (arrêté, ou resté en mode « fichiers » / en pleine action) — état RELU sur le backend, JAMAIS le p.Running de la découverte en cache (périmé juste après une action qui vient de
// refermer le conteneur). certain faux : état illisible → fermé par prudence.
func projectClosed(e core.Engine, p core.UserProject, obj string) (closed, certain bool) {
	_, running, ok := e.UserBootState(obj)
	if !ok {
		return true, false
	}
	if !running {
		return true, true
	}
	return e.UserFilesOnly(obj), true // reste du mode « fichiers » de v7.1.1 : refermé par la migration ; jamais « en marche »
}

// envImageOf : l'image dite par un env.json (champ image) ; vide ou illisible : fallback (l'image connue du projet). Une seule source : le fichier du projet, jamais l'objet du backend (#419).
func envImageOf(content []byte, fallback string) string {
	if m, err := core.ReadEnvModel(content); err == nil && m.Image != "" {
		return m.Image
	}
	return fallback
}

// imageChange : changement d'image depuis les Réglages (#419). Les contrôles bloquants (liste autorisée, conflit) sont déjà passés. Session ouverte : sans jeton, rien n'est écrit et la réponse
// demande la confirmation (recreate{token}) ; avec le jeton : écriture (+ re-scellement seulement si l'ancien env était approuvé), puis recréation. Un échec restaure l'ancien env.json et son sceau
// (écart signalé si la restauration échoue).
func (u *userSpace) imageChange(e core.Engine, p core.UserProject, confirm, oldImg, newImg string, base, out, tpl []byte, tplName string, sealKey []byte, doWrite func() map[string]any) map[string]any {
	obj := e.ObjectName(p.Category, p.Project)
	closed, certain := projectClosed(e, p, obj)
	sessionOpen := !(closed && certain)
	askConfirm := func() map[string]any {
		tok, terr := e.ImageChangeToken(p.Category, p.Project, newImg)
		if terr != nil {
			return map[string]any{"ok": false, "msg": core.ScrubMessage(terr.Error())}
		}
		return map[string]any{"ok": false, "recreate": map[string]any{"token": tok,
			"lost": []string{"les paquets et fichiers installés dans le conteneur hors du volume", "la session en cours"}, "kept": []string{"le dossier du projet", ".claude", "l'état et l'approbation sous .claude-launcher/"},
			"sessionOpen": true, "changes": []map[string]string{{"key": "image", "from": oldImg, "to": newImg}}}}
	}
	if sessionOpen && confirm == "" {
		return askConfirm()
	}
	_, running, _ := e.UserBootState(obj)
	var wres map[string]any
	errWrite := errors.New("écriture refusée")
	errReconfirm := errors.New("session ouverte depuis la demande")
	prepare := func() error {
		if imageRecheckHook != nil {
			imageRecheckHook()
		}
		if !sessionOpen { // sans jeton : une session ouverte depuis l'évaluation exige maintenant la confirmation (rien n'est écrit)
			if c, ok := projectClosed(e, p, obj); !(c && ok) {
				return errReconfirm
			}
		}
		if wres = doWrite(); wres["ok"] != true {
			return errWrite
		}
		return nil
	}
	var err error
	if imageApplyHook != nil { // test seulement
		err = imageApplyHook(prepare)
	} else {
		err = e.ApplyImageChange(p.Category, p.Project, oldImg, newImg, confirm, sessionOpen, running, prepare, io.Discard)
	}
	switch {
	case err == nil:
		wres["applied"] = "recreated"
		u.invalidate()
		u.pushState()
		return wres
	case errors.Is(err, errReconfirm):
		return askConfirm()
	case errors.Is(err, errWrite):
		return wres
	case errors.Is(err, core.ErrImageNotStopped): // l'image est changée : succès, avec l'écart dit
		wres["applied"], wres["warn"] = "recreated", core.ScrubMessage(err.Error())
		u.invalidate()
		u.pushState()
		return wres
	case errors.Is(err, core.ErrRecreateUnconfirmed):
		return refusal("", "invalid", err.Error())
	}
	res := map[string]any{"ok": false, "msg": core.ScrubMessage(err.Error())}
	if errors.Is(err, core.ErrImageRolledBack) {
		res["applied"] = "image-rolled-back"
	}
	if errors.Is(err, core.ErrImageNotRestored) {
		res["applied"], res["restoreFailed"] = "image-restore-failed", true // l'ancienne image n'a pas pu être rétablie : écart signalé
	}
	if wres != nil && wres["ok"] == true { // l'écriture est faite : retour à l'ancien contenu, et à son sceau seulement s'il l'avait
		if rerr := u.restoreEnv(e, p, base, out, tpl, tplName, sealKey); rerr != nil {
			res["restoreFailed"] = true
			res["msg"] = core.ScrubMessage(err.Error()) + " — l'ancien env.json n'a pas pu être restauré (" + core.ScrubMessage(rerr.Error()) + ") : vérifie le fichier dans Réglages"
		}
	}
	u.invalidate()
	u.pushState()
	return res
}

// restoreEnv : ré-écrit l'ancien contenu d'env.json (condensé attendu = celui qu'on vient d'écrire) ; le sceau n'est reposé que si l'ancien contenu était approuvé (sealKey), jamais sur un contenu non approuvé.
func (u *userSpace) restoreEnv(e core.Engine, p core.UserProject, base, written, tpl []byte, tplName string, sealKey []byte) error {
	if err := e.WriteUserEnvIf(p.Category, p.Project, base, core.UserFileSum(written, true)); err != nil {
		return err
	}
	if sealKey == nil {
		return nil
	}
	jout, jerr := core.EnvJSONForSeal(base)
	if jerr != nil {
		return jerr
	}
	nf := map[string][]byte{"env.json": jout}
	if len(tpl) > 0 && tplName != "" {
		nf[tplName] = tpl
	}
	return e.ApproveUserEnv(sealKey, p.Category, p.Project, nf)
}

// imageRecheckHook : point d'observation des tests (session ouverte entre l'évaluation et l'écriture) ; nil en production.
var imageRecheckHook func()

// imageApplyHook : test seulement — remplace ApplyImageChange (reçoit l'écriture `prepare` et rend l'erreur du moteur : ErrImageRolledBack, ErrImageNotRestored…) ; nil en production.
var imageApplyHook func(prepare func() error) error

// applyLaunch : projectApply model / effort d'un projet d'utilisateur (#451) — valeur de la liste fermée ou « inherit » (retire la surcharge) ; valeur inconnue refusée avant toute écriture.
func (u *userSpace) applyLaunch(e core.Engine, p core.UserProject, model, effort *string) map[string]any {
	ok := func(v *string, list []string) bool {
		return v == nil || *v == core.DefaultInherit || *v == core.LaunchDefault || slices.Contains(list, *v)
	}
	if !ok(model, core.Models) {
		return map[string]any{"ok": false, "field": "model", "msg": "modèle « " + *model + " » : " + strings.Join(core.Models, ", ") + ", default ou inherit attendu"}
	}
	if !ok(effort, core.Efforts) {
		return map[string]any{"ok": false, "field": "effort", "msg": "effort « " + *effort + " » : " + strings.Join(core.Efforts, ", ") + ", default ou inherit attendu"}
	}
	if err := e.SetUserLaunch(p.Category, p.Project, model, effort, time.Now()); err != nil {
		return map[string]any{"ok": false, "msg": core.ScrubMessage(err.Error())}
	}
	u.proj.mu.Lock()
	delete(u.proj.disp, p.Object)
	u.proj.mu.Unlock()
	u.invalidate()
	u.pushState()
	u.kickCard()
	return map[string]any{"ok": true}
}

// settingsJSONOf : .claude/settings.json du projet lu par l'interface fichiers (nil : absent, illisible ou compagnon indisponible — jamais bloquant, 5 s au plus).
func (u *userSpace) settingsJSONOf(backend string, e core.Engine, cat, name string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pf := u.filesOf(backend, e)
	if pf == nil || pf.Ready(ctx) != nil {
		return nil
	}
	b, err := pf.Read(ctx, cat, name, ".claude/settings.json")
	if err != nil {
		return nil
	}
	return b
}
