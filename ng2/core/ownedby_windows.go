//go:build windows

package core

import "os"

// ownedByMe : sous Windows les fichiers de variables sur tmpfs n'existent pas.
func ownedByMe(os.FileInfo) bool { return false }

// projectDirOwnedByMe : sous Windows le propriétaire (SID) n'est pas un uid : le dossier du poste est celui de l'utilisateur
// connecté (l'identité du poste), la garde d'appartenance POSIX n'a pas d'objet — les gardes de lien et de racine restent.
func projectDirOwnedByMe(os.FileInfo) bool { return true }
