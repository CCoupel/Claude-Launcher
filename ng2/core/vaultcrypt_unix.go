//go:build !windows

package core

import (
	"io/fs"
	"os"
	"syscall"
)

// ownedByUs : le fichier appartient à l'uid du processus.
func ownedByUs(st fs.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return !ok || int(s.Uid) == os.Getuid()
}
