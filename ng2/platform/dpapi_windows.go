//go:build windows

package platform

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DPAPIAvailable : la protection des données de Windows (CryptProtectData) existe sur ce système.
func DPAPIAvailable() bool { return true }

// DPAPIProtect : data protégée pour l'utilisateur courant (portée utilisateur, sans CRYPTPROTECT_LOCAL_MACHINE, sans invite), avec l'entropie fournie.
func DPAPIProtect(data, entropy []byte) ([]byte, error) {
	return dpapi(data, entropy, true)
}

// DPAPIUnprotect : l'inverse de DPAPIProtect ; profil réinitialisé ou autre compte : erreur.
func DPAPIUnprotect(data, entropy []byte) ([]byte, error) {
	return dpapi(data, entropy, false)
}

func dpapi(data, entropy []byte, protect bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("dpapi : données vides")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var ent *windows.DataBlob
	if len(entropy) > 0 {
		ent = &windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]}
	}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&in, nil, ent, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, ent, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	res := make([]byte, out.Size)
	copy(res, unsafe.Slice(out.Data, out.Size))
	return res, nil
}
