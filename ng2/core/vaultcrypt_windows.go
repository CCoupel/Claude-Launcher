//go:build windows

package core

import "io/fs"

// ownedByUs : sous Windows, la protection est celle de DPAPI et de l'ACL du profil.
func ownedByUs(fs.FileInfo) bool { return true }
