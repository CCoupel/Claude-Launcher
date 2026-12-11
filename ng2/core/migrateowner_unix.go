//go:build !windows

package core

import (
	"os"
	"syscall"
)

// fileOwner : uid et gid du fichier (ok faux si le système ne les donne pas).
func fileOwner(fi os.FileInfo) (uid, gid int, ok bool) {
	st, k := fi.Sys().(*syscall.Stat_t)
	if !k {
		return 0, 0, false
	}
	return int(st.Uid), int(st.Gid), true
}
