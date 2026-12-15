package core

import (
	"context"
	"log/slog"
	"time"
)

// Conversion de l'environnement d'un projet d'utilisateur (#408, contrat config-json.md §3.3, §5) : les fichiers sont dans le volume du projet, lus et écrits PAR LE COMPAGNON, sous l'uid du projet.
// Même déroulé que conffile.go (validation, JSON, équivalence, déplacement en .back_<date>), et une approbation valide pour le YAML suit pour le JSON (jamais l'inverse : une conversion n'approuve rien).

// ConvertUserEnv : convertit en JSON les fichiers env.yaml / env-template.yaml d'un projet d'utilisateur qui n'ont pas de JSON. key (peut être nil) : clé d'approbation de l'utilisateur ; une approbation
// valide pour les fichiers lus (YAML) est refaite pour le JSON produit. Compagnon indisponible ou échec : rien n'est changé (le YAML se lit en mémoire).
func (e Engine) ConvertUserEnv(key []byte, cat, name string) {
	files, err := e.UserEnvFiles(cat, name)
	if err != nil {
		return
	}
	todo := map[string][]byte{} // base → contenu YAML
	for _, base := range userEnvFiles {
		if _, n, ok := UserEnvPick(files, base); ok && n == base+".yaml" {
			todo[base] = files[n]
		}
	}
	if len(todo) == 0 {
		return
	}
	approved := key != nil && e.CheckUserEnvApproved(key, cat, name, files) == nil
	ctx, cancel := context.WithTimeout(context.Background(), userCmdTimeout+projectLockWait)
	defer cancel()
	if e.companionUsable(ctx) != nil {
		return
	}
	uid, gid := e.B.runAs()
	changed := false
	for base, yb := range todo {
		var verr error
		if base == "env" {
			_, verr = parseEnvFileStrict(yb, base+".json")
		} else {
			_, verr = parseEnvFile(yb, base+".json")
		}
		if verr != nil {
			continue // YAML invalide : rien n'est écrit
		}
		jb, jerr := ConfToJSON(yb)
		if jerr != nil || !confEquivalent(yb, jb) {
			slog.Warn("configuration : conversion en JSON impossible, YAML lu en mémoire", "fichier", base+".yaml")
			continue
		}
		if werr := e.writeProjectFile(UserEnvPathOf(cat, name, base+".json"), jb, maxUserEnvFile, CompanionExpectAbsent); werr != nil {
			continue
		}
		changed = true
		script := `d="$1/.claude-launcher"; f="$2"; j="${f%.yaml}.json"
[ -f "$d/$f" ] && [ ! -L "$d/$f" ] && [ -f "$d/$j" ] || exit 0
n="$d/$f.back_$3"; i=2; while [ -e "$n" ]; do n="$d/$f.back_$3-$i"; i=$((i+1)); done
mv -n "$d/$f" "$n"`
		if _, merr := e.companionExecArgs(ctx, int(uid), int(gid), cat, name, nil, script, base+".yaml", time.Now().Format("20060102")); merr != nil {
			slog.Warn("configuration : YAML converti mais non déplacé (le JSON fait foi)", "fichier", base+".yaml")
		}
		confAudit("config.converted", UserEnvPathOf(cat, name, base+".json"), false)
	}
	if changed && approved {
		if nf, ferr := e.UserEnvFiles(cat, name); ferr == nil {
			if aerr := e.ApproveUserEnv(key, cat, name, nf); aerr == nil {
				confAudit("env.trust.converted", UserEnvPathOf(cat, name, "env.json"), false)
			}
		}
	}
}
