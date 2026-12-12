//go:build windows

package core

import "os"

// fileOwner : sous Windows le propriétaire n'est pas un uid (la migration v8 vise la PROD Linux).
func fileOwner(os.FileInfo) (uid, gid int, ok bool) { return 0, 0, false }
