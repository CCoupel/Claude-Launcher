//go:build windows

package core

import "os"

// ownedByMe : sous Windows les fichiers de variables sur tmpfs n'existent pas.
func ownedByMe(os.FileInfo) bool { return false }
