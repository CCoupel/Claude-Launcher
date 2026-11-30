package core

import (
	"errors"
	"strings"
)

// Hook SessionStart du navigateur dans le conteneur d'un utilisateur (#284, parité avec l'admin) : sans lui, claude ne voit jamais CL_BROWSER_HINT (où lire les
// fichiers du projet dans Chrome). Fusion IDEMPOTENTE dans /space/.claude/settings.json : le reste du fichier est conservé, un fichier illisible n'est jamais
// écrasé (refus nommé), écriture atomique 0600 sans lien (safeWrite). Le hook n'affiche que CL_BROWSER_HINT : aucune valeur secrète, jamais le jeton.

const (
	userSettingsPath     = UserClaudeDir + "/settings.json"
	maxUserSettingsBytes = 64 << 10
)

// userSettingsReadScript : $1 = fichier. Première ligne : L (lien), X (ni fichier ordinaire ni absent), N (absent) ou F (suivie du contenu, 64 Kio + 1 au plus).
const userSettingsReadScript = `if [ -L "$1" ]; then echo L; elif [ -f "$1" ]; then echo F; head -c 65537 -- "$1"; elif [ -d "$1" ]; then echo X; else echo N; fi`

func (e Engine) readUserSettings(obj string) (cur []byte, err error) {
	out, xerr := e.execOut(obj, userReadTimeout, maxUserSettingsBytes+64, nil, "sh", "-c", userSettingsReadScript, "sh", userSettingsPath)
	if xerr != nil && !errors.Is(xerr, ErrOutputTooLarge) {
		return nil, errors.New("settings.json de claude illisible (conteneur injoignable)")
	}
	head, body, _ := strings.Cut(string(out), "\n")
	switch head {
	case "N":
		return nil, nil
	case "F":
		if len(body) > maxUserSettingsBytes {
			return nil, errors.New("settings.json de claude trop gros")
		}
		return []byte(body), nil
	}
	return nil, errors.New("settings.json de claude est un lien ou n'est pas un fichier ordinaire")
}

func (e Engine) editUserBrowserHook(obj string, remove bool) error {
	cur, err := e.readUserSettings(obj)
	if err != nil {
		return err
	}
	out, changed, err := editBrowserHook(cur, remove)
	if err != nil {
		return errors.New("settings.json de claude illisible (JSON invalide) : laissé tel quel")
	}
	if !changed {
		return nil
	}
	return e.safeWrite(obj, userSettingsPath, out, maxUserSettingsBytes)
}

// InstallUserBrowserHook : pose (ou met à jour) le hook dans le conteneur obj. Une note nommée si impossible ; la session s'ouvre toujours.
func (e Engine) InstallUserBrowserHook(obj string) (notes []string) {
	if err := e.editUserBrowserHook(obj, false); err != nil {
		return []string{"réglages de claude illisibles dans ton stockage : consigne du navigateur non installée (" + ScrubMessage(err.Error()) + ")"}
	}
	return nil
}

// RemoveUserBrowserHook : retire le hook du launcher (les autres hooks et réglages restent).
func (e Engine) RemoveUserBrowserHook(obj string) error { return e.editUserBrowserHook(obj, true) }
