package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// MoveSealed : déplace un projet par l'interface fichiers ET relie son sceau d'approbation au nouveau chemin (réserve de la revue LOT-1.2 : le sceau est lié au chemin du
// projet, un simple renommage l'invaliderait). Procédure : lire le sceau et les fichiers d'environnement de la source ; le sceau n'est relié QUE s'il était valide pour
// la source (un sceau absent reste absent, un sceau forgé ou périmé n'est jamais « réparé ») ; déplacer ; sceller à la destination LES OCTETS VÉRIFIÉS (jamais une relecture :
// un fichier modifié entre-temps reste non approuvé). Échec du scellement : le projet est remis à sa place. L'appelant déplace de la même manière pour un retour (undo).
func MoveSealed(ctx context.Context, pf ProjectFiles, key []byte, uid, backend, cat, proj, newCat, newProj string) error {
	files, raw, valid, err := sealedStateVia(ctx, pf, key, uid, backend, cat, proj)
	if err != nil {
		return err
	}
	if err := pf.Move(ctx, cat, proj, newCat, newProj); err != nil {
		return err
	}
	if !valid {
		return nil
	}
	tr, err := BuildTrust(key, uid, backend, UserProjectDir(newCat, newProj), files)
	if err == nil {
		err = pf.Write(ctx, newCat, newProj, userEnvDirName+"/trust.json", tr, digestHex(raw))
	}
	if err != nil {
		if berr := pf.Move(ctx, newCat, newProj, cat, proj); berr != nil {
			return fmt.Errorf("sceau non relié (%v) et retour impossible (%v) : déplacement à reprendre", err, berr)
		}
		return fmt.Errorf("approbation non reliée au nouveau chemin : %w", err)
	}
	return nil
}

// sealedStateVia : fichiers d'environnement du projet, sceau brut, et sa validité pour le chemin actuel.
func sealedStateVia(ctx context.Context, pf ProjectFiles, key []byte, uid, backend, cat, proj string) (files map[string][]byte, raw []byte, valid bool, err error) {
	files = map[string][]byte{}
	for _, base := range userEnvFiles {
		for _, f := range userEnvNames(base) { // noms JSON et YAML : le JSON fait foi
			b, rerr := pf.Read(ctx, cat, proj, userEnvDirName+"/"+f)
			if errors.Is(rerr, fs.ErrNotExist) && strings.HasSuffix(f, ".yaml") {
				b, rerr = pf.Read(ctx, cat, proj, f)
			}
			if errors.Is(rerr, fs.ErrNotExist) {
				continue
			}
			if rerr != nil {
				return nil, nil, false, rerr // illisible : jamais « non approuvé » à tort ni déplacement à l'aveugle
			}
			files[f] = b
			break
		}
	}
	raw, rerr := pf.Read(ctx, cat, proj, userEnvDirName+"/trust.json")
	if errors.Is(rerr, fs.ErrNotExist) {
		return files, nil, false, nil
	}
	if rerr != nil {
		return nil, nil, false, rerr
	}
	return files, raw, len(files) > 0 && VerifyTrust(key, uid, backend, UserProjectDir(cat, proj), files, raw), nil
}

func digestHex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
