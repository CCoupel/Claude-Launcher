package core

import "os"

// Aides de test sur les fonctions VIVANTES (v8 : les enveloppes par chemin ont disparu avec le code natif, #299).

// trustChanged : la question d'approbation revient parce que les fichiers ont changé depuis l'approbation.
func trustChanged(proj string) bool {
	_, _, ch, _ := effectiveTrust(proj)
	return ch
}

// createCat14 : crée la catégorie (et ses parents) par la fonction VIVANTE de création de projet (newCategory = true),
// puis défait ce que l'appel a créé pour le projet (le nom « p » ne reste pas). existed : la catégorie était déjà là.
// Remplace CreateCategoryIn (morte avec la création de catégorie par chemin du coque natif, #299).
func createCat14(roots []string, base, category string) (existed bool, err error) {
	if p, perr := ResolveCategoryPathIn(roots, base, category); perr == nil {
		if st, serr := os.Stat(p); serr == nil && st.IsDir() {
			existed = true
		}
	}
	dir, _, err := CreateProjectDir(roots, base, category, true, "p14cat")
	if err != nil {
		return false, err
	}
	_ = os.Remove(dir) // le seul dossier du projet factice ; la catégorie reste (ce que testait CreateCategoryIn)
	return existed, nil
}
