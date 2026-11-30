package core

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// secretLookingRE : valeurs qui ressemblent à des secrets connus — jetons GitHub (ghp_, gho_, ghu_, ghs_, ghr_, github_pat_), clés Anthropic (sk-ant-), clés d'accès AWS
// (AKIA…, ASIA…), jetons Slack (xox…), bloc de clé privée PEM, jeton « Bearer ». Un env.yaml est versionné avec le dépôt : jamais un secret.
var secretLookingRE = regexp.MustCompile(`(?i)(\bgh[pousr]_[A-Za-z0-9_]{8,}|\bgithub_pat_[A-Za-z0-9_]{8,}|\bsk-ant-[A-Za-z0-9_-]{8,}|\b(?:AKIA|ASIA)[A-Z0-9]{12,}|\bxox[abprs]-[A-Za-z0-9-]{8,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\bbearer\s+[A-Za-z0-9._~+/=-]{16,})`)

// SecretLooking : la valeur ressemble à un secret connu (jamais renvoyée ni répétée dans un message).
func SecretLooking(v string) bool { return secretLookingRE.MatchString(v) }

// Variables d'environnement du PROJET (#285, Q3 ; contracts/user-backends.md §6 bis) : `env:` de l'env.yaml du projet (ou du template). Mêmes règles qu'EXTRA_ENVS :
// noms valides et non réservés, aucune valeur avec « $ » (jamais développée), valeurs posées telles quelles dans la session (stdin → tmux -e pour l'utilisateur,
// export du shell de démarrage pour l'admin). Versionnées avec le dépôt : PAS de secret.

const (
	maxProjectEnvVars     = 64
	maxProjectEnvValueLen = 1024
)

// CheckProjectEnvVars : un message par variable refusée. Un env.yaml de projet est un contenu NON FIABLE (dépôt cloné) : pour l'admin comme pour l'utilisateur, noms
// réservés du contrat ET liste « sensible » d'EXTRA_ENVS (proxy, ANTHROPIC_*, LD_*, NODE_OPTIONS… : exfiltration de jetons, exécution de code) sont refusés. user : paramètre
// conservé (message identique) ; seul EXTRA_ENVS de l'utilisateur, qui est SA propre configuration, n'a pas cette liste.
func CheckProjectEnvVars(env map[string]string, user bool) []string {
	if len(env) == 0 {
		return nil
	}
	var out []string
	if len(env) > maxProjectEnvVars {
		out = append(out, fmt.Sprintf("env : %d variables, %d au plus", len(env), maxProjectEnvVars))
	}
	names := make([]string, 0, len(env))
	for k := range env {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v := env[k]
		switch {
		case !validEnvName(k):
			out = append(out, "env : « "+nameForMsg(k)+" » n'est pas un nom de variable valide (lettres, chiffres et _, sans chiffre initial)")
		case UserEnvNameReserved(k) || confDangerousEnv(k):
			out = append(out, "env : la variable « "+nameForMsg(k)+" » est réservée (jeton GitHub, git, chemins, locale, variables du launcher et variables sensibles)")
		case SecretLooking(v): // refus nommé, sans écho de la valeur
			out = append(out, "env : « "+nameForMsg(k)+" » : cette valeur ressemble à un secret : l'env.yaml est versionné avec le dépôt, utilise EXTRA_ENVS ou le coffre")
		case strings.Contains(v, "$"):
			out = append(out, "env : « "+nameForMsg(k)+" » : « $ » n'est pas développé (valeur littérale) — écris la valeur en clair")
		case strings.ContainsAny(v, "\n\r\x00") || len(v) > maxProjectEnvValueLen:
			out = append(out, "env : « "+nameForMsg(k)+" » : valeur sur une ligne, "+fmt.Sprint(maxProjectEnvValueLen)+" caractères au plus")
		}
	}
	return out
}

// MergeSessionEnv : variables NOM=valeur de la session — celles du launcher (EXTRA_ENVS, souris, teams) puis celles du projet ; pour un même nom le PROJET l'emporte
// (niveau projet > utilisateur > plateforme, §7 bis). Ordre stable.
func MergeSessionEnv(base []string, project map[string]string) []string {
	if len(project) == 0 {
		return base
	}
	idx := map[string]int{}
	out := make([]string, 0, len(base)+len(project))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if i, ok := idx[k]; ok {
			out[i] = kv
			continue
		}
		idx[k] = len(out)
		out = append(out, kv)
	}
	keys := make([]string, 0, len(project))
	for k := range project {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		kv := k + "=" + project[k]
		if i, ok := idx[k]; ok {
			out[i] = kv
			continue
		}
		idx[k] = len(out)
		out = append(out, kv)
	}
	return out
}

// ATTENTION : ce texte est TAPÉ dans le shell du projet (argv, scrollback, historique) — d'où la validation (CheckProjectEnvVars : pas de secret, pas de « $ », une ligne).
// ProjectEnvExports : « export NOM='valeur'; » pour le shell de démarrage d'un projet de l'ADMIN (valeurs entre apostrophes : jamais interprétées). Vide sans variable.
func ProjectEnvExports(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		if validEnvName(k) && len(CheckProjectEnvVars(map[string]string{k: env[k]}, false)) == 0 {
			b.WriteString("export " + k + "=" + Shq(env[k]) + "; ")
		}
	}
	return b.String()
}
