//go:build !windows

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// TryLockInstance : prend le verrou exclusif de path (flock non bloquant). held faux : un autre processus le tient. Le verrou tombe avec le processus ;
// release le rend plus tôt. Un système de fichiers sans verrous (erreur autre que « occupé ») : verrou non pris mais pas tenu non plus (held vrai, release inerte).
func TryLockInstance(path string) (release func(), held bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return func() {}, true, nil // pas de verrous sur ce système de fichiers : la preuve de vie horodatée (core) prend le relais
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, true, nil
}
