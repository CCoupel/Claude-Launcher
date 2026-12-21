package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Jeton GitHub PROPRE à un projet (hotfix v8.2.3, contracts/user-backends.md §8 « Jeton GitHub propre à un projet ») : même mécanique que le jeton claude du projet (#287).
// Coffre : vault/_github/projects/<pid>/{token,meta.json} chiffrés (CLV1) ; <pid> = ProjectClaudeID (aucun nom de projet en clair). Prioritaire sur le jeton de l'identité
// pour les sessions de ce projet seulement.

const githubProjectsDir = "projects"

// githubProjectVault : dossier du jeton GitHub du projet (0700), créé si create ; lien symbolique refusé.
func (s Identity) githubProjectVault(backend, cat, name string, create bool) (string, error) {
	d := filepath.Join(s.VaultDir(), githubVaultDir, githubProjectsDir, ProjectClaudeID(backend, cat, name))
	if create {
		if err := s.Ensure(); err != nil {
			return "", err
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return "", fmt.Errorf("coffre : %w", err)
		}
		_ = os.Chmod(d, 0o700)
	}
	for _, p := range []string{filepath.Dir(d), d} {
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("coffre refusé : lien symbolique")
		}
	}
	return d, nil
}

// ProjectPat : le PAT propre au projet (""), ou erreur (« coffre non conforme », clé changée : ErrVaultUnreadable).
func (s Identity) ProjectPat(backend, cat, name string) (string, error) {
	d, err := s.githubProjectVault(backend, cat, name, false)
	if err != nil {
		return "", err
	}
	return s.readPatIn(d)
}

// ProjectPatStatus : état du PAT du projet, jamais la valeur.
func (s Identity) ProjectPatStatus(backend, cat, name string) (PatInfo, error) {
	d, err := s.githubProjectVault(backend, cat, name, false)
	if err != nil {
		return PatInfo{}, err
	}
	return s.patStatusIn(d)
}

// ProjectPatSet : vérifie le PAT (GET /user) PUIS l'écrit dans le coffre du projet. Un PAT d'un autre compte est normal ici (compte dédié, dépôt d'une organisation) : aucun avertissement.
func (s Identity) ProjectPatSet(ctx context.Context, backend, cat, name, token string, w SecretWrite) (PatSetResult, error) {
	if !ValidGithubToken(token) {
		return PatSetResult{}, errors.New("jeton GitHub invalide : 1 à 255 caractères parmi lettres, chiffres et « _ » — rien n'a été enregistré")
	}
	login, expires, err := githubIdentity(ctx, token)
	if err != nil {
		return PatSetResult{}, err
	}
	d, err := s.githubProjectVault(backend, cat, name, true)
	if err != nil {
		return PatSetResult{}, err
	}
	if err := journalSecret("_github", "project:"+ProjectClaudeID(backend, cat, name), "set", shortSHA(token), w.Source, w.User); err != nil {
		return PatSetResult{}, err
	}
	meta, _ := json.Marshal(patMeta{Login: login, Expires: expires})
	err = WithFileLock(filepath.Join(s.VaultDir(), vaultLockName), func() error {
		if err := vaultWriteFile(s.VaultDir(), filepath.Join(d, githubTokenFile), []byte(token+"\n"), true); err != nil {
			return err
		}
		return vaultWriteFile(s.VaultDir(), filepath.Join(d, githubMetaFile), meta, true)
	})
	if err != nil {
		return PatSetResult{}, vaultWriteErr(err, "écriture du jeton GitHub du projet impossible")
	}
	return PatSetResult{Login: login, Expires: expires}, nil
}

// ProjectPatDelete : supprime le jeton GitHub du projet (réglages, suppression ou purge du projet) ; sans jeton : rien. Idempotent.
func (s Identity) ProjectPatDelete(backend, cat, name string, w SecretWrite) error {
	d, err := s.githubProjectVault(backend, cat, name, false)
	if err != nil {
		return err
	}
	if _, serr := os.Lstat(d); serr != nil {
		return nil
	}
	if err := journalSecret("_github", "project:"+ProjectClaudeID(backend, cat, name), "delete", "", w.Source, w.User); err != nil {
		return err
	}
	for _, n := range []string{githubTokenFile, githubMetaFile} {
		if err := os.Remove(filepath.Join(d, n)); err != nil && !os.IsNotExist(err) {
			return errors.New("suppression impossible")
		}
	}
	if os.Remove(d) == nil {
		_ = os.Remove(filepath.Dir(d)) // « projects » : retiré avec le dernier jeton de projet
	}
	return nil
}

// ProjectPatMove : le jeton suit le projet déplacé ou renommé. Les fichiers sont réécrits (l'AAD du chiffré porte le chemin relatif, donc l'identifiant) ; un jeton déjà présent
// pour la destination n'est jamais écrasé (erreur nommée). Sans jeton : rien. Idempotent.
func (s Identity) ProjectPatMove(oldBackend, oldCat, oldName, newBackend, newCat, newName string) error {
	if ProjectClaudeID(oldBackend, oldCat, oldName) == ProjectClaudeID(newBackend, newCat, newName) {
		return nil
	}
	fd, err := s.githubProjectVault(oldBackend, oldCat, oldName, false)
	if err != nil {
		return err
	}
	if st, serr := os.Lstat(fd); serr != nil || !st.IsDir() {
		return nil
	}
	return WithFileLock(filepath.Join(s.VaultDir(), vaultLockName), func() error {
		tok, terr := s.readPatIn(fd)
		if terr != nil || tok == "" {
			return nil // illisible ou absent : rien à suivre
		}
		td, err := s.githubProjectVault(newBackend, newCat, newName, true)
		if err != nil {
			return err
		}
		if _, serr := os.Lstat(filepath.Join(td, githubTokenFile)); serr == nil {
			return errors.New("un jeton GitHub existe déjà pour le projet de destination")
		}
		var meta []byte
		if info, _ := s.patStatusIn(fd); info.Set {
			meta, _ = json.Marshal(patMeta{Login: info.Login, Expires: info.Expires})
		}
		if err := vaultWriteFile(s.VaultDir(), filepath.Join(td, githubTokenFile), []byte(tok+"\n"), true); err != nil {
			return err
		}
		if meta != nil {
			if err := vaultWriteFile(s.VaultDir(), filepath.Join(td, githubMetaFile), meta, true); err != nil {
				return err
			}
		}
		for _, n := range []string{githubTokenFile, githubMetaFile} {
			_ = os.Remove(filepath.Join(fd, n))
		}
		if os.Remove(fd) == nil {
			_ = os.Remove(filepath.Dir(fd))
		}
		return nil
	})
}
