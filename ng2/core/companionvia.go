package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// SetAgentOverrideVia : SetAgentOverride par l'interface fichiers (contrat v8 §11 : teamAgentSet est commune, aucun accès direct au disque) — pour toute identité. Même règles que
// SetAgentOverride ; les lectures et écritures de .claude/agents/<compagnon> et de .claude/settings.json (teamleader) passent par pf (verrou et condensé attendu : une
// modification concurrente est refusée puis recalculée, jamais écrasée). Un compagnon devenu vide est écrit vide (traité comme absent).
func SetAgentOverrideVia(ctx context.Context, pf ProjectFiles, cat, proj, agent string, model, effort *string) (AgentOverrideResult, error) {
	var res AgentOverrideResult
	fail := func(format string, a ...any) (AgentOverrideResult, error) {
		res.OK = false
		res.Msg = fmt.Sprintf(format, a...)
		return res, errors.New(res.Msg)
	}
	if !agentNameRe.MatchString(agent) || strings.Contains(agent, "..") {
		return fail("agent invalide : %q", agent)
	}
	if model != nil && *model != DefaultValue && !slices.Contains(Models, *model) {
		return fail("modèle invalide : %q", *model)
	}
	if effort != nil && *effort != DefaultValue && !slices.Contains(Efforts, *effort) {
		return fail("effort invalide : %q", *effort)
	}
	if model == nil && effort == nil {
		return fail("rien à changer")
	}
	tms, err := pf.ReadTeammates(ctx, cat, proj)
	if err != nil {
		return fail("%v", err)
	}
	var tm *Teammate
	for _, t := range tms {
		if t.Name == agent {
			t := t
			tm = &t
			break
		}
	}
	if tm == nil && agent == teamleaderAgent {
		l := leaderTeammate()
		tm = &l
	}
	if tm == nil {
		return fail("agent hors registre : %s", agent)
	}
	if !tm.Editable {
		return fail("%s : ni model ni effort dans son template, réglage impossible", agent)
	}
	if strings.HasSuffix(tm.CompFile, ".template.md") || strings.Contains(tm.CompFile, "/") {
		return fail("fichier refusé : %s", tm.CompFile)
	}
	compRel := ".claude/agents/" + tm.CompFile
	res.File = tm.CompFile

	if agent == teamleaderAgent { // settings.json illisible : refus AVANT toute écriture (le compagnon n'est pas touché)
		if cur, rerr := pf.Read(ctx, cat, proj, ".claude/settings.json"); rerr == nil {
			if _, serr := settingsSet(cur, []string{"model"}, map[string]string{"model": "x"}); serr != nil {
				return fail("settings.json illisible : %v", serr)
			}
		}
	}
	var final overridePlan
	for try := 0; ; try++ { // lecture, calcul, écriture conditionnelle : modifié entre-temps → on recommence
		cur, rerr := pf.Read(ctx, cat, proj, compRel)
		sum := CompanionExpectAbsent
		switch {
		case errors.Is(rerr, fs.ErrNotExist):
			cur = nil
		case rerr != nil:
			return fail("%s non lu : %v", tm.CompFile, rerr)
		default:
			sum = digestHex(cur)
		}
		curM, curE := frontKeysOf(cur)
		p, perr := planOverride(*tm, curM, curE, model, effort)
		if perr != nil {
			return fail("%v", perr)
		}
		out, rerr2 := rewriteFront(cur, p.ptrM(model), p.ptrE(effort))
		if rerr2 != nil {
			return fail("%s : %v", tm.CompFile, rerr2)
		}
		final = p
		if bytes.Equal(out, cur) || (cur == nil && len(bytes.TrimSpace(out)) == 0) {
			break
		}
		werr := pf.Write(ctx, cat, proj, compRel, out, sum)
		if errors.Is(werr, ErrCompanionStale) && try < 3 {
			continue
		}
		if werr != nil {
			res.Msg = fmt.Sprintf("%s non écrit : %v", tm.CompFile, werr)
			return res, errors.New(res.Msg)
		}
		res.Removed = len(bytes.TrimSpace(out)) == 0
		break
	}
	res.Model, res.Effort = final.resM, final.resE
	res.ModelSrc, res.EffortSrc = srcOf(final.newM), srcOf(final.newE)
	res.EffortAdjusted = final.effortAdjusted
	if agent != teamleaderAgent {
		res.Note = final.adjusted + "appliqué au prochain spawn"
		res.OK = true
		return res, nil
	}
	keys := []string{"model"}
	vals := map[string]string{"model": final.resM}
	if final.resE != "" {
		keys, vals["effortLevel"] = append(keys, "effortLevel"), final.resE
	}
	for try := 0; ; try++ {
		cur, rerr := pf.Read(ctx, cat, proj, ".claude/settings.json")
		sum := CompanionExpectAbsent
		switch {
		case errors.Is(rerr, fs.ErrNotExist):
			cur = nil
		case rerr != nil:
			res.Partial = "companion"
			res.Msg = fmt.Sprintf("settings.json non lu : %v", rerr)
			return res, errors.New(res.Msg)
		default:
			sum = digestHex(cur)
		}
		out, serr := settingsSet(cur, keys, vals)
		if serr != nil {
			res.Partial = "companion"
			res.Msg = fmt.Sprintf("settings.json illisible : %v", serr)
			return res, errors.New(res.Msg)
		}
		if bytes.Equal(out, cur) {
			break
		}
		werr := pf.Write(ctx, cat, proj, ".claude/settings.json", out, sum)
		if errors.Is(werr, ErrCompanionStale) && try < 3 {
			continue
		}
		if werr != nil {
			res.Partial = "companion"
			res.Msg = fmt.Sprintf("settings.json non écrit : %v", werr)
			return res, errors.New(res.Msg)
		}
		break
	}
	res.Settings = &SettingsWritten{File: ".claude/settings.json", Model: final.resM, EffortLevel: final.resE}
	res.Note = final.adjusted + "teamleader.md et settings.json écrits — la session en cours garde son modèle (/model, /effort)"
	res.OK = true
	return res, nil
}
