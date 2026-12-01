//go:build !windows

package core

import (
	"os"
	"syscall"
)

// ownedByMe : le fichier appartient à l'uid courant.
func ownedByMe(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
