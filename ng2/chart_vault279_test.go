package main

import (
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

// #279 (v8.1.0, test-writer) — Secret de la clé du coffre <release>-vault-key (contracts/helm-values.md v8.1.0 « Secret de la clé du coffre »,
// launcher-env.md) : Secret généré (64 caractères [A-Za-z0-9]) en lookup + keep, monté en lecture seule dans le seul conteneur launcher,
// CL_VAULT_KEY_FILE réservée, jamais la valeur dans NOTES.txt.

const vaultMount279 = "/var/run/claude-launcher/vault"

func vaultSecret279(t *testing.T, o map[string][]m) m {
	t.Helper()
	for _, s := range o["Secret"] {
		if n, _ := get(s, "metadata", "name").(string); strings.HasSuffix(n, "-vault-key") {
			return s
		}
	}
	t.Fatal("Secret <release>-vault-key absent du rendu")
	return nil
}

func TestChartVault279SecretGenerated(t *testing.T) {
	needHelm(t)
	s := vaultSecret279(t, must(t, t254Values()))
	if n := get(s, "metadata", "name"); n != "rel-claude-launcher-vault-key" && !strings.HasPrefix(n.(string), "rel-") {
		t.Errorf("nom du Secret : %v", n)
	}
	enc, _ := get(s, "data", "vault-key").(string)
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || !regexp.MustCompile(`^[A-Za-z0-9]{64}$`).Match(raw) {
		t.Errorf("data.vault-key : %d octet(s), 64 caractères [A-Za-z0-9] attendus (erreur %v)", len(raw), err)
	}
	// conservé à un helm uninstall (comme secret-auth-cookie)
	if get(s, "metadata", "annotations", "helm.sh/resource-policy") != "keep" {
		t.Errorf("annotations : %v, helm.sh/resource-policy: keep attendu", get(s, "metadata", "annotations"))
	}
	// jamais la valeur dans NOTES.txt, mais la commande de sauvegarde y est rappelée
	n := t172Notes(t, t254Values())
	if strings.Contains(n, string(raw)) {
		t.Error("NOTES.txt affiche la valeur de la clé")
	}
	if !strings.Contains(n, "vault-key") {
		t.Error("NOTES.txt ne rappelle pas la sauvegarde du Secret vault-key")
	}
}

// Montage : volume secret (clé vault-key → chemin vault-key, 0444), lecture seule, dans le seul conteneur launcher ; variable posée.
func TestChartVault279MountReadOnlyOnlyInLauncher(t *testing.T) {
	needHelm(t)
	o := must(t, t254Values())
	var found bool
	for _, x := range pod(t, o)["volumes"].([]any) {
		v := x.(m)
		if get(v, "secret", "secretName") != nil && strings.HasSuffix(get(v, "secret", "secretName").(string), "-vault-key") {
			found = true
			if v["name"] != "vault-key" {
				t.Errorf("nom du volume : %v", v["name"])
			}
			if dm := get(v, "secret", "defaultMode"); dm != 0o444 && dm != 292 {
				t.Errorf("defaultMode %v, 0444 (292) attendu : pas de fsGroup, l'uid 2000 doit lire", dm)
			}
			items, _ := get(v, "secret", "items").([]any)
			if len(items) != 1 || get(items[0], "key") != "vault-key" || get(items[0], "path") != "vault-key" {
				t.Errorf("items : %v", items)
			}
		}
	}
	if !found {
		t.Fatal("volume du Secret vault-key absent du pod")
	}
	// parcourt TOUS les conteneurs (init compris) de tous les objets : seul « launcher » monte la clé
	check := func(where string, cs any) {
		list, _ := cs.([]any)
		for _, c := range list {
			cm := c.(m)
			mounts, _ := cm["volumeMounts"].([]any)
			for _, mt := range mounts {
				mm := mt.(m)
				if mm["name"] != "vault-key" {
					continue
				}
				if cm["name"] != "launcher" {
					t.Errorf("%s/%v monte la clé du coffre", where, cm["name"])
					continue
				}
				if mm["readOnly"] != true || mm["mountPath"] != vaultMount279 {
					t.Errorf("montage du launcher : %v (lecture seule sur %s attendue)", mm, vaultMount279)
				}
			}
		}
	}
	p := pod(t, o)
	check("StatefulSet", p["containers"])
	check("StatefulSet(init)", p["initContainers"])
	for kind, objs := range o {
		if kind == "StatefulSet" {
			continue
		}
		for _, ob := range objs {
			if sp, ok := get(ob, "spec", "template", "spec").(m); ok {
				check(kind, sp["containers"])
				check(kind+"(init)", sp["initContainers"])
			}
			if sp, ok := get(ob, "spec", "jobTemplate", "spec", "template", "spec").(m); ok {
				check(kind, sp["containers"])
			}
		}
	}
	if got := env(t, o)["CL_VAULT_KEY_FILE"]; got != vaultMount279+"/vault-key" {
		t.Errorf("CL_VAULT_KEY_FILE = %q", got)
	}
}

// Variable réservée : extraEnv ne peut pas la poser (ni la détourner vers un autre fichier).
func TestChartVault279EnvReserved(t *testing.T) {
	needHelm(t)
	w := t172Values()
	w["extraEnv"] = []any{m{"name": "CL_VAULT_KEY_FILE", "value": "/tmp/autre"}}
	t172Refused(t, w, "CL_VAULT_KEY_FILE")
}

// Pas d'existingSecret ni de valeur de clé dans les valeurs : la clé n'est jamais fournie par values.yaml.
func TestChartVault279NoKeyInValues(t *testing.T) {
	needHelm(t)
	v := t254Values()
	sub(v, "vault")["key"] = "0123456789012345678901234567890123456789"
	if o, out, err := render(t, v); err == nil {
		if strings.Contains(out, "0123456789012345678901234567890123456789") {
			t.Error("une clé fournie par les valeurs est rendue dans le Secret")
		}
		_ = o
	}
}
