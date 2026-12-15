package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// Empreinte du bootstrap et conversion (#408). EnvSpec.hash() porte sur les OCTETS du fichier d'environnement : après la conversion YAML → JSON ils changeraient et tous les conteneurs rejoueraient leur setup. Les octets
// YAML d'origine sont donc gardés dans le dossier de configuration du launcher, indexés par propriétaire (chemin du JSON, ou projet d'utilisateur) et par la valeur effective du JSON : tant que le JSON garde la même
// configuration, l'empreinte est celle de la 8.1.x, sans dépendre d'une sauvegarde .back_<date> (qu'on peut supprimer). Un JSON modifié a une autre valeur : pas d'entrée, ses octets comptent.

func legacyDir() string { return filepath.Join(Ng2ConfigDir(), "env-legacy") }

func legacyKey(owner string, jsonBytes []byte) string {
	v, err := confValue(jsonBytes)
	if err != nil {
		return ""
	}
	cb, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(append([]byte(owner+"\x00"), cb...))
	return hex.EncodeToString(h[:])
}

// legacySave : garde le YAML d'origine d'un fichier converti (échec silencieux : l'empreinte retombe sur la sauvegarde .back_).
func legacySave(owner string, yamlBytes, jsonBytes []byte) {
	k := legacyKey(owner, jsonBytes)
	if k == "" {
		return
	}
	_ = os.MkdirAll(legacyDir(), 0o700)
	_ = WriteFileAtomic(filepath.Join(legacyDir(), k), yamlBytes, 0o600)
}

// legacyLoad : le YAML d'origine pour ce JSON (même valeur effective), ou nil.
func legacyLoad(owner string, jsonBytes []byte) []byte {
	k := legacyKey(owner, jsonBytes)
	if k == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(legacyDir(), k))
	if err != nil || !confEquivalent(b, jsonBytes) {
		return nil
	}
	return b
}
