//go:build !windows

package platform

import "errors"

// ErrDPAPIUnavailable : DPAPI n'existe que sous Windows.
var ErrDPAPIUnavailable = errors.New("dpapi : non disponible sur ce système")

// DPAPIAvailable : faux hors Windows.
func DPAPIAvailable() bool { return false }

// DPAPIProtect : non disponible hors Windows.
func DPAPIProtect(data, entropy []byte) ([]byte, error) { return nil, ErrDPAPIUnavailable }

// DPAPIUnprotect : non disponible hors Windows.
func DPAPIUnprotect(data, entropy []byte) ([]byte, error) { return nil, ErrDPAPIUnavailable }
