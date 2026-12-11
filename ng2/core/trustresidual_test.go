package core

import "path/filepath"

// trustPath : ancien registre commun (supprimé en v8) — emplacement résiduel pour les tests qui vérifient qu'il n'est plus lu ni écrit.
func trustPath() string { return filepath.Join(Ng2ConfigDir(), "trust.json") }
