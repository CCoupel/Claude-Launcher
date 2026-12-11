package core

import (
	"context"
	"errors"
	"io"
)

// Interface unique « fichiers d'un projet » (contrat v8 §5.4, #381) : TOUT accès du launcher au contenu d'un projet passe par elle, pour toute identité, projet ouvert ou fermé.
// Deux adaptateurs aux MÊMES gardes : le compagnon (backends conteneur ; companionFiles) et l'adaptateur local (backend LOCAL « host », mode poste ; LocalFiles).
// Chemins : toujours (catégorie, projet, chemin relatif) — jamais un chemin d'appelant ; l'adaptateur construit le chemin réel. Refus nommés, jamais d'écriture ni de lecture de repli.
type ProjectFiles interface {
	// Ready : lectures et écritures possibles maintenant ; sinon le refus nommé (compagnon en démarrage, absent, en pause…).
	Ready(ctx context.Context) error
	// Read : contenu de rel (64 Kio au plus). Absent : fs.ErrNotExist.
	Read(ctx context.Context, cat, proj, rel string) ([]byte, error)
	// Write : écriture atomique de rel, sous le verrou du projet ; le dossier du projet n'est jamais créé. expectSum : "" aucun, CompanionExpectAbsent, ou sha256 du contenu lu
	// (ErrCompanionStale si le fichier a changé depuis).
	Write(ctx context.Context, cat, proj, rel string, content []byte, expectSum string) error
	// Open : flux d'un fichier du projet (/files) à partir de off, n octets (n < 0 : jusqu'à la fin) ; size : taille du fichier. Jamais .git, .claude ni .claude-launcher, jamais un lien.
	Open(ctx context.Context, cat, proj, rel string, off, n int64) (rc io.ReadCloser, size int64, err error)
	// GitCheck : le dépôt peut être lu sans risque (durci : gitHardEnv, -c épinglés, liste noire de configuration — une configuration qui exécuterait une commande est refusée, jamais exécutée).
	GitCheck(ctx context.Context, cat, proj string) error
	// RemoveDir : supprime le dossier du projet (jamais un lien, jamais hors PROJETS ; gardes revérifiées juste avant). Projet absent : nil.
	RemoveDir(ctx context.Context, cat, proj string) error
	// Move : renomme le dossier du projet dans PROJETS (collision et traversée refusées) ; le dossier, donc le sceau trust.json, voyage.
	Move(ctx context.Context, cat, proj, newCat, newProj string) error

	// Pour le flux de suppression (project-delete) : refus nommé si git manque, système de fichiers du flux, clé du verrou d'opération du projet.
	DeleteReady(ctx context.Context) error
	DeleteFS(cat, proj string) DeleteFS
	LockKey(cat, proj string) string
}

// Files : l'interface fichiers du backend conteneur de ce moteur (le compagnon).
func (e Engine) Files() ProjectFiles { return companionFiles{E: e} }

// companionFiles : adaptateur « compagnon ».
type companionFiles struct{ E Engine }

func (f companionFiles) Ready(ctx context.Context) error { return f.E.companionUsable(ctx) }

func (f companionFiles) DeleteReady(ctx context.Context) error { return f.E.CompanionDeleteReady(ctx) }

func (f companionFiles) Read(ctx context.Context, cat, proj, rel string) ([]byte, error) {
	if err := f.E.companionUsable(ctx); err != nil {
		return nil, err // un compagnon indisponible : refus nommé, jamais de lecture de repli dans le conteneur du projet
	}
	uid, gid := f.E.B.runAs()
	return f.E.CompanionReadFile(ctx, int(uid), int(gid), cat, proj, rel)
}

func (f companionFiles) Write(ctx context.Context, cat, proj, rel string, content []byte, expectSum string) error {
	if err := f.E.companionUsable(ctx); err != nil {
		return err // jamais d'écriture hors compagnon : refus nommé
	}
	unlock, err := LockProjectFiles(ctx, f.LockKey(cat, proj), projectLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	uid, gid := f.E.B.runAs()
	return f.E.CompanionWriteFile(ctx, int(uid), int(gid), cat, proj, rel, content, expectSum)
}

// ErrFilesNotWired : opération de l'interface pas encore branchée sur le compagnon (LOT-1.3 lot 2 : /files et déplacement).
var ErrFilesNotWired = errors.New("opération de fichiers non disponible par le compagnon (LOT-1.3 lot 2)")

func (f companionFiles) Open(context.Context, string, string, string, int64, int64) (io.ReadCloser, int64, error) {
	return nil, 0, ErrFilesNotWired
}

func (f companionFiles) Move(context.Context, string, string, string, string) error {
	return ErrFilesNotWired
}

func (f companionFiles) GitCheck(ctx context.Context, cat, proj string) error {
	dir, err := companionPath(cat, proj)
	if err != nil {
		return err
	}
	return gitCheckErr(CheckGit(ctx, f.DeleteFS(cat, proj), dir))
}

// gitCheckErr : un contrôle git qui n'a pas pu se faire (configuration dangereuse, git absent, dépôt illisible) est une erreur nommée.
func gitCheckErr(g GitCheck) error {
	if g.Checked {
		return nil
	}
	if g.Reason == "" {
		return errors.New("vérification git impossible")
	}
	return errors.New("vérification git refusée : " + g.Reason)
}

func (f companionFiles) RemoveDir(ctx context.Context, cat, proj string) error {
	dir, err := companionPath(cat, proj)
	if err != nil {
		return err
	}
	return CompanionDeleteFS{E: f.E, Cat: cat, Proj: proj}.RemoveAll(ctx, dir)
}

func (f companionFiles) DeleteFS(cat, proj string) DeleteFS {
	return CompanionDeleteFS{E: f.E, Cat: cat, Proj: proj}
}

func (f companionFiles) LockKey(cat, proj string) string { return f.E.ProjectFilesKey(cat, proj) }
