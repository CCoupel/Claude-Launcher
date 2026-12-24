package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"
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
	uid, gid, uerr := e.companionUID(cat, name)
	if uerr != nil {
		return
	}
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
			confWarnOnce("uconv|"+e.B.uid+"|"+cat+"/"+name+"|"+base, "configuration : conversion en JSON impossible, YAML lu en mémoire", "fichier", cat+"/"+name+" : "+base+".yaml")
			continue
		}
		if h := confPreConvertHook; h != nil {
			h(UserEnvPathOf(cat, name, base+".yaml"))
		}
		// le YAML est relu juste avant : s'il a changé depuis la décision d'approbation, rien n'est converti (échec fermé, #215)
		if cur, ok, rerr := e.readUserFile(UserEnvPathOf(cat, name, base+".yaml"), maxUserEnvFile); rerr != nil || !ok || !bytes.Equal(cur, yb) {
			continue
		}
		if werr := e.writeProjectFile(UserEnvPathOf(cat, name, base+".json"), jb, maxUserEnvFile, CompanionExpectAbsent); werr != nil {
			continue
		}
		changed = true
		legacySave(userLegacyOwner(e, cat, name, base), yb, jb)
		sum := sha256.Sum256(yb)
		script := `d="$1/.claude-launcher"; f="$2"; j="${f%.yaml}.json"
[ -f "$d/$f" ] && [ ! -L "$d/$f" ] && [ -f "$d/$j" ] || exit 0
[ "$(sha256sum < "$d/$f" | cut -d' ' -f1)" = "$4" ] || exit 0
n="$d/$f.back_$3"; i=2; while [ -e "$n" ]; do n="$d/$f.back_$3-$i"; i=$((i+1)); done
mv -n "$d/$f" "$n"`
		if _, merr := e.companionExecArgs(ctx, int(uid), int(gid), cat, name, nil, script, base+".yaml", time.Now().Format("20060102"), hex.EncodeToString(sum[:])); merr != nil {
			slog.Warn("configuration : YAML converti mais non déplacé (le JSON fait foi)", "fichier", base+".yaml")
		}
		confAuditUser("config.converted", e.B.uid, cat, name, base)
	}
	if changed && approved {
		// fichiers relus UNE fois : convertis = équivalents à ceux de la décision, non convertis = identiques, sinon rien n'est approuvé (échec fermé)
		if nf, ferr := e.UserEnvFiles(cat, name); ferr == nil && userEnvSameDecision(files, nf) {
			if aerr := e.ApproveUserEnv(key, cat, name, nf); aerr == nil {
				confAuditUser("env.trust.converted", e.B.uid, cat, name, "env")
			}
		}
	}
}

// userLegacyOwner : propriétaire du YAML d'origine d'un fichier d'environnement de projet d'utilisateur (voir conflegacy.go).
func userLegacyOwner(e Engine, cat, name, base string) string {
	return "user|" + e.B.uid + "|" + e.B.Name + "|" + cat + "/" + name + "|" + base
}

// userHashFiles : files avec, pour chaque JSON converti, le YAML d'origine (même configuration) — pour l'empreinte du bootstrap seulement (jamais pour le sceau).
func (e Engine) userHashFiles(cat, name string, files map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(files))
	for n, b := range files {
		out[n] = b
	}
	for _, base := range userEnvFiles {
		if jb, ok := files[base+".json"]; ok {
			if yb := legacyLoad(userLegacyOwner(e, cat, name, base), jb); yb != nil {
				out[base+".json"] = yb
			}
		}
	}
	return out
}

// userEnvSameDecision : after porte sur les mêmes fichiers que before (décision), chaque YAML converti en JSON équivalent, les autres inchangés.
func userEnvSameDecision(before, after map[string][]byte) bool {
	if len(before) != len(after) {
		return false
	}
	for bn, bb := range before {
		if jn := strings.TrimSuffix(bn, ".yaml") + ".json"; bn != jn && after[jn] != nil {
			if !confEquivalent(bb, after[jn]) {
				return false
			}
			continue
		}
		if !bytes.Equal(after[bn], bb) {
			return false
		}
	}
	return true
}
